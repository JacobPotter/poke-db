package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/redis/go-redis/v9"
)

// --- Config: minimum idle time and the queue methods used ---

// minPruneIdle is the smallest -idle accepted. Live workers block on reads
// for about 2s at a time, so they are never idle for anywhere near this long.
const minPruneIdle = time.Minute

// consumerGroup is the part of *queue.Stream that pruneConsumers uses.
type consumerGroup interface {
	GroupName() string
	Consumers(ctx context.Context) ([]redis.XInfoConsumer, error)
	DeleteConsumer(ctx context.Context, consumer string) (int64, error)
}

// --- Logic: delete idle consumers with nothing pending ---

// pruneConsumers deletes consumers that have nothing pending and have been
// idle for at least idle, printing one line per consumer and a summary.
// Consumers with pending entries are always kept, because deleting a consumer
// drops its pending entries; live workers reclaim those first.
func pruneConsumers(ctx context.Context, q consumerGroup, w io.Writer, idle time.Duration, dryRun bool) error {
	consumers, err := q.Consumers(ctx)
	if err != nil {
		return err
	}
	var deleted int
	for _, c := range consumers {
		switch {
		case c.Pending > 0:
			fmt.Fprintf(w, "kept: %d pending  %s  (idle %s)\n", c.Pending, c.Name, c.Idle)
		case c.Idle < idle:
			fmt.Fprintf(w, "kept: active  %s  (idle %s)\n", c.Name, c.Idle)
		case dryRun:
			fmt.Fprintf(w, "would delete  %s  (idle %s)\n", c.Name, c.Idle)
			deleted++
		default:
			dropped, err := q.DeleteConsumer(ctx, c.Name)
			if err != nil {
				return fmt.Errorf("deleted %d consumers before failing: %w", deleted, err)
			}
			fmt.Fprintf(w, "deleted  %s  (idle %s)\n", c.Name, c.Idle)
			if dropped > 0 {
				fmt.Fprintf(w, "warning: %s had %d pending entries when deleted; they were dropped\n", c.Name, dropped)
			}
			deleted++
		}
	}
	verb := "deleted"
	if dryRun {
		verb = "dry run: would delete"
	}
	fmt.Fprintf(w, "%s %d of %d consumers from group %q (%d kept)\n",
		verb, deleted, len(consumers), q.GroupName(), len(consumers)-deleted)
	return nil
}
