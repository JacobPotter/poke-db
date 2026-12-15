package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/JacobPotter/poke-db/api/queue"
	"github.com/stretchr/testify/require"
)

// fakeDLQ is an in-memory dead-letter stream. onPage runs after each read, to
// simulate tasks dead-lettered while a drain is in progress.
type fakeDLQ struct {
	entries []queue.DeadLetterEntry
	nextID  int
	onPage  func(*fakeDLQ)
}

func (f *fakeDLQ) add(taskType, reason string) {
	f.nextID++
	f.entries = append(f.entries, queue.DeadLetterEntry{
		ID: fmt.Sprintf("%d-0", f.nextID), Type: taskType, Reason: reason,
		FailedAt: fmt.Sprintf("2026-12-15T00:00:%02dZ", f.nextID),
	})
}

func (f *fakeDLQ) DLQName() string { return "test:dlq" }

func (f *fakeDLQ) LastDeadLetterID(context.Context) (string, error) {
	if len(f.entries) == 0 {
		return "", nil
	}
	return f.entries[len(f.entries)-1].ID, nil
}

func (f *fakeDLQ) DeadLetters(_ context.Context, after, until string, count int64) ([]queue.DeadLetterEntry, error) {
	start := 0
	if after != "" {
		start = slices.IndexFunc(f.entries, func(e queue.DeadLetterEntry) bool { return e.ID == after }) + 1
		// A deleted cursor still sorts before every later ID.
		if start == 0 {
			start = slices.IndexFunc(f.entries, func(e queue.DeadLetterEntry) bool { return idNum(e.ID) > idNum(after) })
			if start < 0 {
				return nil, nil
			}
		}
	}
	end := min(start+int(count), len(f.entries))
	page := slices.Clone(f.entries[start:end])
	if until != "" {
		page = slices.DeleteFunc(page, func(e queue.DeadLetterEntry) bool { return idNum(e.ID) > idNum(until) })
	}
	if f.onPage != nil {
		f.onPage(f)
	}
	return page, nil
}

func (f *fakeDLQ) DeleteDeadLetters(_ context.Context, ids ...string) (int64, error) {
	before := len(f.entries)
	f.entries = slices.DeleteFunc(f.entries, func(e queue.DeadLetterEntry) bool { return slices.Contains(ids, e.ID) })
	return int64(before - len(f.entries)), nil
}

func idNum(id string) int {
	var n int
	_, _ = fmt.Sscanf(id, "%d-0", &n)
	return n
}

func TestDrainDLQDeletesEverythingAcrossPages(t *testing.T) {
	q := &fakeDLQ{}
	for range drainPageSize + 20 {
		q.add("download_asset", "refresh: asset store is nil")
	}
	q.add("sync_type", `refresh: dependency missing: type "fire"`)

	var out strings.Builder
	require.NoError(t, drainDLQ(context.Background(), q, &out, false))
	require.Empty(t, q.entries)
	require.Contains(t, out.String(), "   520  download_asset  refresh: asset store is nil")
	require.Contains(t, out.String(), `     1  sync_type  refresh: dependency missing: type "fire"`)
	require.Contains(t, out.String(), `deleted 521 of 521 entries from "test:dlq"`)
}

func TestDrainDLQDryRunDeletesNothing(t *testing.T) {
	q := &fakeDLQ{}
	q.add("download_asset", "boom")
	q.add("download_asset", "boom")

	var out strings.Builder
	require.NoError(t, drainDLQ(context.Background(), q, &out, true))
	require.Len(t, q.entries, 2)
	require.Contains(t, out.String(), "     2  download_asset  boom")
	require.Contains(t, out.String(), `dry run: 2 entries in "test:dlq", nothing deleted`)
}

func TestDrainDLQEmpty(t *testing.T) {
	var out strings.Builder
	require.NoError(t, drainDLQ(context.Background(), &fakeDLQ{}, &out, false))
	require.Equal(t, "deleted 0 of 0 entries from \"test:dlq\"\n", out.String())
}

func TestDrainDLQKeepsEntriesAddedDuringDrain(t *testing.T) {
	// A task dead-lettered while the drain runs is newer than the snapshot the
	// drain took at the start, so it stays for the next drain to report.
	q := &fakeDLQ{}
	q.add("sync_type", "old")
	added := false
	q.onPage = func(f *fakeDLQ) {
		if !added {
			added = true
			f.add("sync_type", "new")
		}
	}
	var out strings.Builder
	require.NoError(t, drainDLQ(context.Background(), q, &out, false))
	require.Len(t, q.entries, 1)
	require.Equal(t, "new", q.entries[0].Reason)
	require.Contains(t, out.String(), `deleted 1 of 1 entries`)
}
