// Package cache provides a key/value response cache (Redis in production) used
// by the API for cache-aside reads of hot, rarely-changing data.
package cache

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// --- Config: errors, key prefix, TTLs and pagination defaults ---

// ErrMiss is returned by Get when no value is stored under the key.
var ErrMiss = errors.New("cache: miss")

// Prefix namespaces every key written by the API. refresh-db deletes all keys
// under it after ingesting new data.
const Prefix = "poke:"

// Time-to-live for each cached resource.
const (
	SpeciesTTL   = 24 * time.Hour
	TypesTTL     = 7 * 24 * time.Hour
	EvolutionTTL = 24 * time.Hour
)

// Default pagination of GET /type (see models.GetPaginationQueryParams).
const (
	defaultTypesPage     = 1
	defaultTypesPageSize = 100
)

// --- Transport: the cache contract ---

// Cache is the minimal cache API used by the API server and refresh-db.
type Cache interface {
	// Get returns the value stored under key, or ErrMiss if there is none.
	Get(ctx context.Context, key string) ([]byte, error)
	// Set stores val under key for ttl.
	Set(ctx context.Context, key string, val []byte, ttl time.Duration) error
	// Delete removes the given keys. Missing keys are ignored.
	Delete(ctx context.Context, keys ...string) error
	// DeletePrefix removes every key that starts with prefix.
	DeletePrefix(ctx context.Context, prefix string) error
}

// --- Helpers: cache keys ---

// SpeciesKey is the key of GET /api/v1/pokemon/:id.
func SpeciesKey(id string) string { return Prefix + "species:" + id }

// TypesKey is the key of GET /api/v1/type. The default page (the full type
// damage matrix the frontend loads) is poke:types:matrix; other pages get a
// page/pageSize suffix.
func TypesKey(page, pageSize int) string {
	if page == defaultTypesPage && pageSize == defaultTypesPageSize {
		return Prefix + "types:matrix"
	}
	return fmt.Sprintf("%stypes:matrix:%d:%d", Prefix, page, pageSize)
}

// EvolutionKey is the key of GET /api/v1/evolution/:id.
func EvolutionKey(id string) string { return Prefix + "evolution:" + id }

// EvolutionLinkKey is the key of GET /api/v1/evolution/chain/:id.
func EvolutionLinkKey(id string) string { return Prefix + "evolution:chain:" + id }
