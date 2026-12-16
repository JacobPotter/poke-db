// Command queue-admin manages the ingestion task stream (REDIS_* env vars).
//
//	queue-admin init                  create the stream and poke-ingest-group (idempotent)
//	queue-admin info                  print stream length, group state and pending count
//	queue-admin publish-sample        publish one sample sync_pokemon task
//	queue-admin drain-dlq [-dry-run]  summarize and delete every dead-letter entry
//	queue-admin prune-consumers [-idle 1h] [-dry-run]
//	                                  delete idle consumers with nothing pending
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/JacobPotter/poke-db/api/queue"
	"github.com/JacobPotter/poke-db/api/tasks"
)

const usage = `usage: queue-admin <init|info|publish-sample|drain-dlq [-dry-run]|prune-consumers [-idle 1h] [-dry-run]>`

func main() {
	// --- Config: parse the command and its flags ---
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	command, args := os.Args[1], os.Args[2:]

	var dryRun bool
	var idle time.Duration
	timeout := 10 * time.Second
	switch command {
	case "drain-dlq":
		flags := flag.NewFlagSet(command, flag.ExitOnError)
		flags.BoolVar(&dryRun, "dry-run", false, "print the summary without deleting anything")
		_ = flags.Parse(args)
		if flags.NArg() != 0 {
			fmt.Fprintln(os.Stderr, usage)
			os.Exit(2)
		}
		// Paging through a large DLQ takes longer than the other commands.
		timeout = 2 * time.Minute
	case "prune-consumers":
		flags := flag.NewFlagSet(command, flag.ExitOnError)
		flags.DurationVar(&idle, "idle", time.Hour, "delete consumers idle at least this long (minimum 1m)")
		flags.BoolVar(&dryRun, "dry-run", false, "list what would be deleted without deleting anything")
		_ = flags.Parse(args)
		if flags.NArg() != 0 {
			fmt.Fprintln(os.Stderr, usage)
			os.Exit(2)
		}
		if idle < minPruneIdle {
			fmt.Fprintf(os.Stderr, "queue-admin: -idle must be at least %s\n", minPruneIdle)
			os.Exit(2)
		}
	case "init", "info", "publish-sample":
		if len(args) != 0 {
			fmt.Fprintln(os.Stderr, usage)
			os.Exit(2)
		}
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}

	// --- Wiring: timeout and Redis stream ---
	ctx, cancel := context.WithTimeoutCause(context.Background(), timeout,
		errors.New("queue-admin: timed out"))
	defer cancel()

	s, err := queue.NewStreamFromEnv()
	if err != nil {
		log.Fatalf("queue-admin: %v", err)
	}
	if s == nil {
		log.Fatal("queue-admin: REDIS_ADDR is not set")
	}
	defer s.Close()

	if err := s.Ping(ctx); err != nil {
		log.Fatalf("queue-admin: %v", err)
	}

	// --- Logic: run the command ---
	switch command {
	case "init":
		if err := s.EnsureGroup(ctx); err != nil {
			log.Fatalf("queue-admin: %v", err)
		}
		fmt.Printf("group %q ready on stream %q\n", s.GroupName(), s.StreamName())
	case "info":
		info(ctx, s)
	case "publish-sample":
		m, err := tasks.NewMessage(tasks.SyncPokemonTask{PokemonID: 1, Name: "bulbasaur"})
		if err != nil {
			log.Fatalf("queue-admin: %v", err)
		}
		id, err := s.Publish(ctx, m)
		if err != nil {
			log.Fatalf("queue-admin: %v", err)
		}
		fmt.Printf("published %s as entry %s\n", m.ID, id)
	case "drain-dlq":
		if err := drainDLQ(ctx, s, os.Stdout, dryRun); err != nil {
			log.Fatalf("queue-admin: %v", err)
		}
	case "prune-consumers":
		if err := pruneConsumers(ctx, s, os.Stdout, idle, dryRun); err != nil {
			log.Fatalf("queue-admin: %v", err)
		}
	}
}

// --- Output: stream summary ---

func info(ctx context.Context, s *queue.Stream) {
	stats, err := s.Stats(ctx)
	if err != nil {
		log.Fatalf("queue-admin: %v", err)
	}
	g, err := s.GroupInfo(ctx)
	if err != nil {
		log.Fatalf("queue-admin: %v", err)
	}
	fmt.Printf("stream %q length=%d dlq_length=%d\n", s.StreamName(), stats.StreamLength, stats.DLQLength)
	fmt.Printf("group %q: consumers=%d pending=%d last_delivered=%s lag=%d\n",
		g.Name, stats.Consumers, stats.Pending, g.LastDeliveredID, stats.Lag)

	consumers, err := s.Consumers(ctx)
	if err != nil {
		log.Fatalf("queue-admin: %v", err)
	}
	for _, consumer := range consumers {
		fmt.Printf("consumer %q: pending=%d idle=%s\n", consumer.Name, consumer.Pending, consumer.Idle)
	}
	pending, err := s.PendingEntries(ctx, "", "", 100)
	if err != nil {
		log.Fatalf("queue-admin: %v", err)
	}
	for _, entry := range pending {
		fmt.Printf("pending %s: consumer=%q deliveries=%d idle=%s\n", entry.ID, entry.Consumer, entry.RetryCount, entry.Idle)
	}
}
