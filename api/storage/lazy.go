package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

// ErrUnavailable is returned by LazyStore while the bucket check has not yet
// succeeded. Callers should treat it as transient.
var ErrUnavailable = errors.New("storage: asset storage unavailable")

// LazyStore wraps an ObjectStore whose bucket may not be reachable yet. It
// calls EnsureBucket before the first operation and, after a failure, retries
// at most once per RetryInterval instead of giving up for the life of the
// process. Once the check succeeds, operations go straight to the wrapped store.
type LazyStore struct {
	store ObjectStore
	// RetryInterval is the minimum time between bucket checks after a failure.
	RetryInterval time.Duration
	// CheckTimeout bounds each bucket check.
	CheckTimeout time.Duration

	now         func() time.Time
	mu          sync.Mutex
	ready       bool
	lastAttempt time.Time
	lastErr     error
}

// NewLazyStore returns a LazyStore around store with a 10s retry interval and
// a 10s timeout per bucket check.
func NewLazyStore(store ObjectStore) *LazyStore {
	return &LazyStore{store: store, RetryInterval: 10 * time.Second, CheckTimeout: 10 * time.Second, now: time.Now}
}

// Ready reports whether the bucket check has succeeded.
func (l *LazyStore) Ready() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.ready
}

// EnsureBucket checks the bucket now, unless a check already succeeded or the
// last failed check is more recent than RetryInterval.
func (l *LazyStore) EnsureBucket(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ready {
		return nil
	}
	now := l.now()
	if l.lastErr != nil && now.Sub(l.lastAttempt) < l.RetryInterval {
		return fmt.Errorf("%w: %w", ErrUnavailable, l.lastErr)
	}
	l.lastAttempt = now
	checkCtx, cancel := context.WithTimeoutCause(ctx, l.CheckTimeout, errors.New("storage: timed out checking bucket"))
	defer cancel()
	if err := l.store.EnsureBucket(checkCtx); err != nil {
		l.lastErr = err
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	l.ready, l.lastErr = true, nil
	return nil
}

func (l *LazyStore) Exists(ctx context.Context, key string) (bool, error) {
	if err := l.EnsureBucket(ctx); err != nil {
		return false, err
	}
	return l.store.Exists(ctx, key)
}

func (l *LazyStore) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	if err := l.EnsureBucket(ctx); err != nil {
		return err
	}
	return l.store.Put(ctx, key, r, size, contentType)
}

func (l *LazyStore) Get(ctx context.Context, key string) (io.ReadCloser, ObjectInfo, error) {
	if err := l.EnsureBucket(ctx); err != nil {
		return nil, ObjectInfo{}, err
	}
	return l.store.Get(ctx, key)
}

var _ ObjectStore = (*LazyStore)(nil)
