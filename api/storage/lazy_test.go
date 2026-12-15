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

func TestLazyStorePassesThroughNotFound(t *testing.T) {
	now := time.Unix(0, 0)
	lazy := newLazyForTest(NewMemoryStore(), &now)
	_, _, err := lazy.Get(context.Background(), "missing")
	require.ErrorIs(t, err, ErrNotFound)
	require.NotErrorIs(t, err, ErrUnavailable)
}
