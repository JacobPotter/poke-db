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
	"github.com/JacobPotter/poke-db/api/queue"
	"github.com/JacobPotter/poke-db/api/refresh"
)

func main() {
	all := flag.Bool("all", false, "dispatch all types, Pokemon species and evolution chains")
	gen := flag.String("gen", "", "comma-separated Pokemon generation numbers 1..9")
	ids := flag.String("ids", "", "comma-separated resource IDs")
	rangeArg := flag.String("range", "", "inclusive ID range start-end")
	typesOnly := flag.Bool("types-only", false, "dispatch only move types")
	evolutionOnly := flag.Bool("evolution-only", false, "dispatch only evolution chains")
	pokemonOnly := flag.Bool("pokemon-only", false, "dispatch only Pokemon species")
	limit := flag.Int("limit", 0, "maximum number of tasks to dispatch (0 means no limit)")
	serve := flag.Bool("serve", false, "run the authenticated admin HTTP server")
	addr := flag.String("addr", ":8081", "HTTP server address when --serve is set")
	flag.Parse()

	stream, err := queue.NewStreamFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	if stream == nil {
		log.Fatal("REDIS_ADDR is required for dispatcher")
	}
	defer stream.Close()
	orchestrator := dispatcher.NewOrchestrator(&refresh.RealPokeAPIClient{}, stream)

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
	if *pokemonOnly {
		filter.Entities = append(filter.Entities, dispatcher.EntityPokemon)
	}
	if *evolutionOnly {
		filter.Entities = append(filter.Entities, dispatcher.EntityEvolution)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	summary, err := orchestrator.Run(ctx, filter)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("job=%s tasks=%d chunks=%d by_entity=%v\n", summary.JobID, summary.Total, summary.ChunkCount, summary.ByEntity)
}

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
