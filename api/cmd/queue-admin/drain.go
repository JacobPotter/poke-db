package main

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/JacobPotter/poke-db/api/queue"
)

// --- Config: page size and the queue methods used ---

// drainPageSize is how many dead-letter entries are read and deleted at a time.
const drainPageSize = 500

// deadLetterQueue is the part of *queue.Stream that drainDLQ uses.
type deadLetterQueue interface {
	DLQName() string
	LastDeadLetterID(ctx context.Context) (string, error)
	DeadLetters(ctx context.Context, after, until string, count int64) ([]queue.DeadLetterEntry, error)
	DeleteDeadLetters(ctx context.Context, ids ...string) (int64, error)
}

type drainGroup struct {
	taskType, reason string
	count            int
	first, last      string
}

// --- Logic: summarize and delete dead letters ---

// drainDLQ prints a summary of the dead-letter entries grouped by task type and
// reason, then deletes them unless dryRun is set. It stops at the newest
// entry that existed when it started and deletes only the entries it listed,
// so tasks dead-lettered while it runs are kept.
func drainDLQ(ctx context.Context, q deadLetterQueue, w io.Writer, dryRun bool) error {
	until, err := q.LastDeadLetterID(ctx)
	if err != nil {
		return err
	}
	groups := map[[2]string]*drainGroup{}
	var total, deleted int64
	after := ""
	for until != "" {
		entries, err := q.DeadLetters(ctx, after, until, drainPageSize)
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			break
		}
		ids := make([]string, 0, len(entries))
		for _, e := range entries {
			key := [2]string{e.Type, e.Reason}
			g := groups[key]
			if g == nil {
				g = &drainGroup{taskType: e.Type, reason: e.Reason, first: e.FailedAt}
				groups[key] = g
			}
			g.count++
			g.last = e.FailedAt
			ids = append(ids, e.ID)
		}
		total += int64(len(entries))
		after = entries[len(entries)-1].ID
		last := after == until
		if !dryRun {
			n, err := q.DeleteDeadLetters(ctx, ids...)
			if err != nil {
				return fmt.Errorf("deleted %d of %d entries before failing: %w", deleted, total, err)
			}
			deleted += n
		}
		if last {
			break
		}
	}

	sorted := slices.SortedFunc(maps.Values(groups), func(a, b *drainGroup) int {
		return cmp.Or(b.count-a.count, cmp.Compare(a.taskType, b.taskType), cmp.Compare(a.reason, b.reason))
	})
	for _, g := range sorted {
		fmt.Fprintf(w, "%6d  %s  %s  (failed %s .. %s)\n", g.count, g.taskType, g.reason, g.first, g.last)
	}
	if dryRun {
		fmt.Fprintf(w, "dry run: %d entries in %q, nothing deleted\n", total, q.DLQName())
		return nil
	}
	fmt.Fprintf(w, "deleted %d of %d entries from %q\n", deleted, total, q.DLQName())
	return nil
}
