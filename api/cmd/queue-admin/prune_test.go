package main

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

// fakeGroup is an in-memory consumer group. dropOnDelete is the pending count
// DeleteConsumer reports, to simulate a consumer that picked up work between
// the listing and the delete.
type fakeGroup struct {
	consumers    []redis.XInfoConsumer
	deleted      []string
	dropOnDelete int64
}

func (f *fakeGroup) GroupName() string { return "test-group" }

func (f *fakeGroup) Consumers(context.Context) ([]redis.XInfoConsumer, error) {
	return slices.Clone(f.consumers), nil
}

func (f *fakeGroup) DeleteConsumer(_ context.Context, name string) (int64, error) {
	f.deleted = append(f.deleted, name)
	return f.dropOnDelete, nil
}

func newFakeGroup() *fakeGroup {
	return &fakeGroup{consumers: []redis.XInfoConsumer{
		{Name: "worker-old-a", Pending: 0, Idle: 91 * time.Hour},
		{Name: "worker-old-b", Pending: 0, Idle: 2 * time.Hour},
		{Name: "worker-live", Pending: 0, Idle: 2 * time.Second},
		{Name: "worker-killed", Pending: 3, Idle: 10 * time.Hour},
	}}
}

func TestPruneConsumersDeletesOnlyIdleWithNothingPending(t *testing.T) {
	g := newFakeGroup()
	var out strings.Builder
	require.NoError(t, pruneConsumers(context.Background(), g, &out, time.Hour, false))
	require.Equal(t, []string{"worker-old-a", "worker-old-b"}, g.deleted)
	require.Contains(t, out.String(), "deleted  worker-old-a  (idle 91h0m0s)")
	require.Contains(t, out.String(), "kept: active  worker-live  (idle 2s)")
	require.Contains(t, out.String(), "kept: 3 pending  worker-killed  (idle 10h0m0s)")
	require.Contains(t, out.String(), `deleted 2 of 4 consumers from group "test-group" (2 kept)`)
	require.NotContains(t, out.String(), "warning")
}

func TestPruneConsumersHonoursIdleThreshold(t *testing.T) {
	g := newFakeGroup()
	var out strings.Builder
	require.NoError(t, pruneConsumers(context.Background(), g, &out, 24*time.Hour, false))
	require.Equal(t, []string{"worker-old-a"}, g.deleted)
	require.Contains(t, out.String(), "kept: active  worker-old-b  (idle 2h0m0s)")
}

func TestPruneConsumersDryRunDeletesNothing(t *testing.T) {
	g := newFakeGroup()
	var out strings.Builder
	require.NoError(t, pruneConsumers(context.Background(), g, &out, time.Hour, true))
	require.Empty(t, g.deleted)
	require.Contains(t, out.String(), "would delete  worker-old-a  (idle 91h0m0s)")
	require.Contains(t, out.String(), `dry run: would delete 2 of 4 consumers from group "test-group" (2 kept)`)
}

func TestPruneConsumersEmptyGroup(t *testing.T) {
	var out strings.Builder
	require.NoError(t, pruneConsumers(context.Background(), &fakeGroup{}, &out, time.Hour, false))
	require.Equal(t, "deleted 0 of 0 consumers from group \"test-group\" (0 kept)\n", out.String())
}

func TestPruneConsumersWarnsWhenDeleteDroppedEntries(t *testing.T) {
	g := &fakeGroup{
		consumers:    []redis.XInfoConsumer{{Name: "worker-raced", Idle: 2 * time.Hour}},
		dropOnDelete: 1,
	}
	var out strings.Builder
	require.NoError(t, pruneConsumers(context.Background(), g, &out, time.Hour, false))
	require.Contains(t, out.String(), "warning: worker-raced had 1 pending entries when deleted; they were dropped")
}
