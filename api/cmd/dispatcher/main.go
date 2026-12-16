package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/JacobPotter/poke-db/api/dispatcher"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/queue"
	"github.com/JacobPotter/poke-db/api/refresh"
	"github.com/JacobPotter/poke-db/api/telemetry"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

func main() {
	// --- Config: flags ---
	all := flag.Bool("all", false, "dispatch all supported data entities")
	gen := flag.String("gen", "", "comma-separated Pokemon generation numbers 1..9")
	ids := flag.String("ids", "", "comma-separated resource IDs")
	rangeArg := flag.String("range", "", "inclusive ID range start-end")
	typesOnly := flag.Bool("types-only", false, "dispatch only move types")
	itemsOnly := flag.Bool("items-only", false, "dispatch only items")
	regionsOnly := flag.Bool("regions-only", false, "dispatch only regions and locations")
	movesOnly := flag.Bool("moves-only", false, "dispatch only moves")
	evolutionOnly := flag.Bool("evolution-only", false, "dispatch only evolution chains")
	pokemonOnly := flag.Bool("pokemon-only", false, "dispatch only Pokemon species")
	limit := flag.Int("limit", 0, "maximum number of tasks to dispatch (0 means no limit)")
	wait := flag.Bool("wait", false, "wait for each dependency phase to finish before publishing the next")
	waitTimeout := flag.Duration("wait-timeout", 30*time.Minute, "maximum duration to wait for a dispatched job")
	pollInterval := flag.Duration("poll-interval", time.Second, "interval between job status checks")
	ifEmpty := flag.Bool("if-empty", false, "skip ingestion if move types and Pokemon species are already present")
	assetsOnly := flag.Bool("assets-only", false, "dispatch tasks for upstream assets already referenced in the database")
	serve := flag.Bool("serve", false, "run the authenticated admin HTTP server")
	addr := flag.String("addr", ":8081", "HTTP server address when --serve is set")
	flag.Parse()
	if *ifEmpty && *assetsOnly {
		log.Fatal("--if-empty and --assets-only cannot be combined")
	}

	// --- Setup: logging and telemetry ---
	telemetry.SetupLogging(os.Stdout)
	shutdownTelemetry, err := telemetry.Setup(context.Background(), os.Getenv)
	if err != nil {
		log.Fatalf("telemetry: %v", err)
	}
	// log.Fatal skips deferred calls, so a failed run may lose its last spans.
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		telemetry.Shutdown(flushCtx, shutdownTelemetry)
	}()

	// --- Wiring: Redis stream, orchestrator and signals ---
	stream, err := queue.NewStreamFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	if stream == nil {
		log.Fatal("REDIS_ADDR is required for dispatcher")
	}
	defer stream.Close()
	orchestrator := dispatcher.NewOrchestrator(&refresh.RealPokeAPIClient{}, stream)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	// --- Observability: one trace per CLI run ---
	if !*serve {
		// One root span per CLI run; every task it publishes carries this
		// trace to the worker.
		var span trace.Span
		ctx, span = otel.Tracer("github.com/JacobPotter/poke-db/api/cmd/dispatcher").Start(ctx, "dispatch")
		defer span.End()
	}

	// --- Setup: --serve runs the admin HTTP server instead ---
	if *serve {
		server := &http.Server{Addr: *addr, Handler: dispatcher.NewServer(orchestrator, stream, os.Getenv("DISPATCHER_BEARER_TOKEN")), ReadHeaderTimeout: 5 * time.Second}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		go func() {
			<-ctx.Done()
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = server.Shutdown(shutdownCtx)
		}()
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
		return
	}

	// --- Logic: choose what to dispatch, then publish it ---
	if *assetsOnly {
		models.ConnectDatabase()
		summary, err := orchestrator.DispatchAssets(ctx, refresh.RefreshDB{DB: models.DB})
		if err != nil {
			log.Fatal(err)
		}
		if *wait && summary.Total > 0 {
			if err := orchestrator.WaitForJob(ctx, stream, summary.JobID, *pollInterval, *waitTimeout); err != nil {
				log.Fatal(err)
			}
		}
		printSummary(summary)
		return
	}
	if *ifEmpty {
		models.ConnectDatabase()
		var types, species int64
		if err := models.DB.Model(&models.MoveType{}).Count(&types).Error; err != nil {
			log.Fatalf("dispatcher: checking move types: %v", err)
		}
		if err := models.DB.Model(&models.PokemonSpecies{}).Count(&species).Error; err != nil {
			log.Fatalf("dispatcher: checking Pokemon species: %v", err)
		}
		if types > 0 && species > 0 {
			log.Printf("dispatcher: database already seeded (%d types, %d species), skipping", types, species)
			return
		}
		log.Printf("dispatcher: database not fully seeded (%d types, %d species), dispatching", types, species)
	}

	filter := dispatcher.Filter{All: *all, Limit: *limit}
	if *gen != "" {
		filter.Generations, err = parseInts(*gen)
		if err != nil {
			log.Fatal(err)
		}
	}
	if *ids != "" {
		filter.IDs, err = parseIDs(*ids)
		if err != nil {
			log.Fatal(err)
		}
	}
	if *rangeArg != "" {
		filter.Range, err = parseRange(*rangeArg)
		if err != nil {
			log.Fatal(err)
		}
	}
	if *typesOnly {
		filter.Entities = append(filter.Entities, dispatcher.EntityTypes)
	}
	if *itemsOnly {
		filter.Entities = append(filter.Entities, dispatcher.EntityItems)
	}
	if *regionsOnly {
		filter.Entities = append(filter.Entities, dispatcher.EntityRegions)
	}
	if *movesOnly {
		filter.Entities = append(filter.Entities, dispatcher.EntityMoves)
	}
	if *pokemonOnly {
		filter.Entities = append(filter.Entities, dispatcher.EntityPokemon)
	}
	if *evolutionOnly {
		filter.Entities = append(filter.Entities, dispatcher.EntityEvolution)
	}
	var summary dispatcher.Summary
	if *wait {
		summary, err = orchestrator.RunAndWait(ctx, filter, stream, *pollInterval, *waitTimeout)
	} else {
		summary, err = orchestrator.Run(ctx, filter)
	}
	if err != nil {
		log.Fatal(err)
	}
	printSummary(summary)
}

// --- Output: run summary ---

func printSummary(summary dispatcher.Summary) {
	fmt.Printf("job=%s tasks=%d chunks=%d by_entity=%v\n", summary.JobID, summary.Total, summary.ChunkCount, summary.ByEntity)
}

// --- Config: parse filter flags ---

func parseInts(raw string) ([]int, error) {
	parts := strings.Split(raw, ",")
	values := make([]int, 0, len(parts))
	for _, part := range parts {
		value, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return nil, fmt.Errorf("invalid integer %q: %w", part, err)
		}
		values = append(values, value)
	}
	return values, nil
}

func parseIDs(raw string) ([]uint, error) {
	parts := strings.Split(raw, ",")
	values := make([]uint, 0, len(parts))
	for _, part := range parts {
		value, err := strconv.ParseUint(strings.TrimSpace(part), 10, 64)
		if err != nil || value == 0 {
			return nil, fmt.Errorf("invalid positive resource ID %q", part)
		}
		values = append(values, uint(value))
	}
	return values, nil
}

func parseRange(raw string) (*dispatcher.IDRange, error) {
	parts := strings.Split(raw, "-")
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid range %q: expected start-end", raw)
	}
	values, err := parseIDs(strings.Join(parts, ","))
	if err != nil || values[1] < values[0] {
		return nil, fmt.Errorf("invalid inclusive range %q", raw)
	}
	return &dispatcher.IDRange{Start: values[0], End: values[1]}, nil
}
