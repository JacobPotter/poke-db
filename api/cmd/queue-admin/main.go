// Command queue-admin manages the ingestion task stream (REDIS_* env vars).
//
//	queue-admin init            create the stream and poke-ingest-group (idempotent)
//	queue-admin info            print stream length, group state and pending count
//	queue-admin publish-sample  publish one sample sync_pokemon task
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/JacobPotter/poke-db/api/queue"
	"github.com/JacobPotter/poke-db/api/tasks"
)

const usage = `usage: queue-admin <init|info|publish-sample>`

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}

	ctx, cancel := context.WithTimeoutCause(context.Background(), 10*time.Second,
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

	switch os.Args[1] {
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
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
}

func info(ctx context.Context, s *queue.Stream) {
	n, err := s.Len(ctx)
	if err != nil {
		log.Fatalf("queue-admin: %v", err)
	}
	fmt.Printf("stream %q length: %d\n", s.StreamName(), n)

	g, err := s.GroupInfo(ctx)
	if err != nil {
		log.Fatalf("queue-admin: %v", err)
	}
	fmt.Printf("group %q: consumers=%d pending=%d last_delivered=%s lag=%d\n",
		g.Name, g.Consumers, g.Pending, g.LastDeliveredID, g.Lag)
}
