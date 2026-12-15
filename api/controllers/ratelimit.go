package controllers

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// keyedLimiter is a token bucket per key (a client IP) plus one shared bucket,
// so spoofed or rotating IPs still can't exceed the global rate.
type keyedLimiter struct {
	mu      sync.Mutex
	every   time.Duration
	burst   int
	buckets map[string]*bucket
	global  *rate.Limiter
	now     func() time.Time
}

type bucket struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// maxTrackedKeys bounds memory; idle buckets are dropped first.
const maxTrackedKeys = 10_000

func newKeyedLimiter(every time.Duration, burst int, globalEvery time.Duration, globalBurst int) *keyedLimiter {
	return &keyedLimiter{
		every:   every,
		burst:   burst,
		buckets: make(map[string]*bucket),
		global:  rate.NewLimiter(rate.Every(globalEvery), globalBurst),
		now:     time.Now,
	}
}

// Allow reports whether key may make another request now.
func (l *keyedLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= maxTrackedKeys {
			l.prune(now)
		}
		b = &bucket{limiter: rate.NewLimiter(rate.Every(l.every), l.burst)}
		l.buckets[key] = b
	}
	b.lastSeen = now
	// Check the key first so one noisy client doesn't drain the global bucket.
	return b.limiter.AllowN(now, 1) && l.global.AllowN(now, 1)
}

// prune drops buckets idle long enough to have refilled completely.
func (l *keyedLimiter) prune(now time.Time) {
	full := l.every * time.Duration(l.burst)
	for key, b := range l.buckets {
		if now.Sub(b.lastSeen) > full {
			delete(l.buckets, key)
		}
	}
}
