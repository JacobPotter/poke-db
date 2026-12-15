package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// flakyStore is a MemoryStore whose EnsureBucket fails while down is set.
type flakyStore struct {
	*MemoryStore
	down   bool
	checks int
}

func (f *flakyStore) EnsureBucket(context.Context) error {
	f.checks++
	if f.down {
		return errors.New("dial tcp: connection refused")
	}
	return nil
}

func newLazyForTest(store ObjectStore, now *time.Time) *LazyStore {
	lazy := NewLazyStore(store)
	lazy.now = func() time.Time { return *now }
	return lazy
}

func TestLazyStoreRecoversAfterStartupFailure(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(0, 0)
	inner := &flakyStore{MemoryStore: NewMemoryStore(), down: true}
	lazy := newLazyForTest(inner, &now)

	// MinIO is down at startup: operations fail with ErrUnavailable.
	err := lazy.Put(ctx, "k", bytes.NewReader([]byte("v")), 1, "text/plain")
	require.ErrorIs(t, err, ErrUnavailable)
	require.False(t, lazy.Ready())
	require.Equal(t, 1, inner.checks)

	// Within the retry interval the failure is reused without another check.
	now = now.Add(5 * time.Second)
	_, err = lazy.Exists(ctx, "k")
	require.ErrorIs(t, err, ErrUnavailable)
	require.Equal(t, 1, inner.checks)

	// MinIO comes back: the next operation after the interval rechecks and succeeds.
	inner.down = false
	now = now.Add(10 * time.Second)
	require.NoError(t, lazy.Put(ctx, "k", bytes.NewReader([]byte("v")), 1, "text/plain"))
	require.True(t, lazy.Ready())
	require.Equal(t, 2, inner.checks)

	body, _, err := lazy.Get(ctx, "k")
	require.NoError(t, err)
	data, _ := io.ReadAll(body)
	require.NoError(t, body.Close())
	require.Equal(t, "v", string(data))

	// Once ready, the bucket is never checked again, even if it later fails.
	inner.down = true
	now = now.Add(time.Hour)
	exists, err := lazy.Exists(ctx, "k")
	require.NoError(t, err)
	require.True(t, exists)
	require.Equal(t, 2, inner.checks)
}

// ctxStore records the context its EnsureBucket was called with.
type ctxStore struct {
	*MemoryStore
	checkErr error
}

func (c *ctxStore) EnsureBucket(ctx context.Context) error {
	c.checkErr = ctx.Err()
	return ctx.Err()
}

func TestLazyStoreIgnoresCallerCancellation(t *testing.T) {
	now := time.Unix(0, 0)
	inner := &ctxStore{MemoryStore: NewMemoryStore()}
	lazy := newLazyForTest(inner, &now)

	// The caller's request is already cancelled (client disconnected). The
	// check must not see that, and must not cache a failure.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.NoError(t, lazy.EnsureBucket(ctx))
	require.NoError(t, inner.checkErr)
	require.True(t, lazy.Ready())
}

// blockingStore blocks EnsureBucket until release is closed.
type blockingStore struct {
	*MemoryStore
	started chan struct{}
	release chan struct{}
}

func (b *blockingStore) EnsureBucket(context.Context) error {
	close(b.started)
	<-b.release
	return nil
}

func TestLazyStoreDoesNotQueueBehindRunningCheck(t *testing.T) {
	now := time.Unix(0, 0)
	inner := &blockingStore{MemoryStore: NewMemoryStore(), started: make(chan struct{}), release: make(chan struct{})}
	lazy := newLazyForTest(inner, &now)

	first := make(chan error, 1)
	go func() { first <- lazy.EnsureBucket(context.Background()) }()
	<-inner.started

	// A second caller returns at once instead of waiting on the slow check.
	done := make(chan error, 1)
	go func() {
		_, err := lazy.Exists(context.Background(), "k")
		done <- err
	}()
	select {
	case err := <-done:
		require.ErrorIs(t, err, ErrUnavailable)
		require.ErrorContains(t, err, "bucket check in progress")
	case <-time.After(2 * time.Second):
		t.Fatal("Exists blocked behind the running bucket check")
	}

	close(inner.release)
	require.NoError(t, <-first)
	exists, err := lazy.Exists(context.Background(), "k")
	require.NoError(t, err)
	require.False(t, exists)
}

func TestLazyStorePassesThroughNotFound(t *testing.T) {
	now := time.Unix(0, 0)
	lazy := newLazyForTest(NewMemoryStore(), &now)
	_, _, err := lazy.Get(context.Background(), "missing")
	require.ErrorIs(t, err, ErrNotFound)
	require.NotErrorIs(t, err, ErrUnavailable)
}
