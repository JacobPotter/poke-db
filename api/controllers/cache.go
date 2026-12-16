package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/gin-gonic/gin"
	"golang.org/x/sync/singleflight"
)

// --- Config: cache header, write timeout and load coalescing ---

// CacheHeader reports whether a response was served from the cache.
const (
	CacheHeader = "X-Cache"
	CacheHit    = "HIT"
	CacheMiss   = "MISS"
)

// cacheWriteTimeout bounds the cache write that follows a miss.
const cacheWriteTimeout = 500 * time.Millisecond

// loadGroup coalesces concurrent cache-miss loads of the same key, so a hot key
// expiring triggers one database query instead of one per waiting request.
var loadGroup singleflight.Group

// loadResult is the outcome of one coalesced load, shared by every caller.
type loadResult struct {
	status int
	body   any
	// encoded is the JSON body when status is 200 OK and encoding succeeded.
	encoded []byte
}

// --- Logic: cache-aside reads ---

// serveCached implements cache-aside for a read endpoint. On a hit it writes
// the stored JSON without touching the database. On a miss (or any cache
// error, or when store is nil) concurrent requests for the same key are
// coalesced: one of them calls load, and if the status is 200 OK stores the
// encoded body under key for ttl; all of them write that result. Cache failures
// are logged and never fail the request.
func serveCached(c *gin.Context, store cache.Cache, key string, ttl time.Duration,
	load func() (status int, body any)) {
	if store != nil {
		b, err := store.Get(c.Request.Context(), key)
		if err == nil {
			c.Header(CacheHeader, CacheHit)
			c.Data(http.StatusOK, "application/json; charset=utf-8", b)
			return
		}
		if !errors.Is(err, cache.ErrMiss) {
			log.Print(err)
		}
	}

	c.Header(CacheHeader, CacheMiss)
	v, _, _ := loadGroup.Do(key, func() (any, error) {
		return loadAndStore(c.Request.Context(), store, key, ttl, load), nil
	})
	res := v.(loadResult)
	if res.encoded == nil {
		c.JSON(res.status, res.body)
		return
	}
	c.Data(res.status, "application/json; charset=utf-8", res.encoded)
}

// loadAndStore runs inside a singleflight call. It re-checks the cache first:
// a request that missed just before another flight for key completed would
// otherwise query the database again.
func loadAndStore(ctx context.Context, store cache.Cache, key string, ttl time.Duration,
	load func() (int, any)) loadResult {
	if store != nil {
		if b, err := store.Get(ctx, key); err == nil {
			return loadResult{status: http.StatusOK, encoded: b}
		}
	}

	status, body := load()
	if store == nil || status != http.StatusOK {
		return loadResult{status: status, body: body}
	}

	b, err := json.Marshal(body)
	if err != nil {
		log.Printf("cache: encoding %q: %v", key, err)
		return loadResult{status: status, body: body}
	}
	ctx, cancel := context.WithTimeoutCause(context.WithoutCancel(ctx), cacheWriteTimeout,
		errors.New("timed out writing cache"))
	defer cancel()
	if err := store.Set(ctx, key, b, ttl); err != nil {
		log.Print(err)
	}
	return loadResult{status: status, body: body, encoded: b}
}
