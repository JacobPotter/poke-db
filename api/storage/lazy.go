package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

// --- Config: errors ---

// ErrUnavailable is returned by LazyStore while the bucket check has not yet
// succeeded. Callers should treat it as transient.
var ErrUnavailable = errors.New("storage: asset storage unavailable")

var errCheckInProgress = errors.New("bucket check in progress")

// --- Wiring: wrapper and constructor ---

// LazyStore wraps an ObjectStore whose bucket may not be reachable yet. It
// calls EnsureBucket before the first operation and, after a failure, retries
// at most once per RetryInterval instead of giving up for the life of the
// process. Once the check succeeds, operations go straight to the wrapped store.
//
// Only one bucket check runs at a time. Callers that arrive while it runs get
// ErrUnavailable at once instead of waiting for it, and the check runs on a
// context detached from the caller's, so a cancelled request can't fail it.
type LazyStore struct {
	store ObjectStore
	// RetryInterval is the minimum time between bucket checks after a failure.
	RetryInterval time.Duration
	// CheckTimeout bounds each bucket check.
	CheckTimeout time.Duration

	now     func() time.Time
	ready   atomic.Bool
	checkMu sync.Mutex // held for the duration of a bucket check

	mu          sync.Mutex // guards lastAttempt and lastErr
	lastAttempt time.Time
	lastErr     error
}

// NewLazyStore returns a LazyStore around store with a 10s retry interval and
// a 10s timeout per bucket check.
func NewLazyStore(store ObjectStore) *LazyStore {
	return &LazyStore{store: store, RetryInterval: 10 * time.Second, CheckTimeout: 10 * time.Second, now: time.Now}
}

// Ready reports whether the bucket check has succeeded.
func (l *LazyStore) Ready() bool { return l.ready.Load() }

// --- Logic: retry the bucket check ---

// EnsureBucket checks the bucket now, unless a check already succeeded, another
// check is running, or the last failed check is more recent than RetryInterval.
func (l *LazyStore) EnsureBucket(ctx context.Context) error {
	if l.ready.Load() {
		return nil
	}
	if !l.checkMu.TryLock() {
		return l.unavailable(errCheckInProgress)
	}
	defer l.checkMu.Unlock()
	if l.ready.Load() {
		return nil
	}

	now := l.now()
	l.mu.Lock()
	lastAttempt, lastErr := l.lastAttempt, l.lastErr
	l.mu.Unlock()
	if lastErr != nil && now.Sub(lastAttempt) < l.RetryInterval {
		return fmt.Errorf("%w: %w", ErrUnavailable, lastErr)
	}

	// Detached from the caller: its cancellation must not be cached as a
	// storage failure. Values (trace context) are kept.
	checkCtx, cancel := context.WithTimeoutCause(context.WithoutCancel(ctx), l.CheckTimeout,
		errors.New("storage: timed out checking bucket"))
	defer cancel()
	err := l.store.EnsureBucket(checkCtx)

	l.mu.Lock()
	l.lastAttempt, l.lastErr = now, err
	l.mu.Unlock()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	l.ready.Store(true)
	return nil
}

// unavailable returns ErrUnavailable with the last check's error, or fallback
// when no check has failed yet.
func (l *LazyStore) unavailable(fallback error) error {
	l.mu.Lock()
	lastErr := l.lastErr
	l.mu.Unlock()
	if lastErr == nil {
		lastErr = fallback
	}
	return fmt.Errorf("%w: %w", ErrUnavailable, lastErr)
}

// --- Transport: guarded store calls ---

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
