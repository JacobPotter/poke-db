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
)

// CacheHeader reports whether a response was served from the cache.
const (
	CacheHeader = "X-Cache"
	CacheHit    = "HIT"
	CacheMiss   = "MISS"
)

// cacheWriteTimeout bounds the cache write that follows a miss.
const cacheWriteTimeout = 500 * time.Millisecond

// serveCached implements cache-aside for a read endpoint. On a hit it writes
// the stored JSON without touching the database. On a miss (or any cache
// error, or when store is nil) it calls load, writes its result and, if the
// status is 200 OK, stores the encoded body under key for ttl. Cache failures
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
	status, body := load()
	if store == nil || status != http.StatusOK {
		c.JSON(status, body)
		return
	}

	b, err := json.Marshal(body)
	if err != nil {
		log.Printf("cache: encoding %q: %v", key, err)
		c.JSON(status, body)
		return
	}
	ctx, cancel := context.WithTimeoutCause(context.WithoutCancel(c.Request.Context()), cacheWriteTimeout,
		errors.New("timed out writing cache"))
	defer cancel()
	if err := store.Set(ctx, key, b, ttl); err != nil {
		log.Print(err)
	}
	c.Data(status, "application/json; charset=utf-8", b)
}
