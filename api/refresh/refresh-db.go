// Package refresh ingests data from the PokeAPI into the database.
// It is run as a standalone binary (cmd/refresh-db), scheduled by a Kubernetes CronJob.
package refresh

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/storage"
	"gorm.io/gorm"
)

type RefreshDB struct {
	DB *gorm.DB
	// Test limits the number of records fetched from the PokeAPI.
	Test bool
	// API provides the PokeAPI data source. Inject a mock for unit tests.
	API PokeAPIClient
	// Store receives mirrored assets. When nil, asset mirroring is skipped.
	Store storage.ObjectStore
	// Fetcher downloads upstream assets. Defaults to NewHTTPAssetFetcher().
	Fetcher AssetFetcher
	// Cache holds the API's cached responses, which are flushed after a
	// successful run so clients see the new data. When nil, nothing is flushed.
	Cache cache.Cache
}

// cacheFlushTimeout bounds FlushCache.
const cacheFlushTimeout = 30 * time.Second

// ErrDependencyMissing indicates that a task depends on a row not yet ingested.
// Workers retry this error because upstream tasks may still be in flight.
var ErrDependencyMissing = errors.New("refresh: dependency missing")

type DamageLink struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Run executes every refresh step in dependency order.
// Types are a hard dependency for later steps, so a failure there aborts the run.
func (r RefreshDB) Run() error {
	if r.DB == nil {
		return errors.New("refresh: DB is nil")
	}
	if r.API == nil {
		return errors.New("refresh: API client is nil")
	}
	if err := r.refreshTypes(); err != nil {
		return err
	}
	r.refreshItems()
	r.refreshLocations()
	r.refreshPokemon()
	r.refreshMoves()
	r.refreshEvolutionTriggers()
	r.refreshEvolutionsChains()

	if r.Store == nil {
		log.Print("refresh: no asset store configured, skipping asset mirroring")
	} else if err := r.MirrorAssets(context.Background()); err != nil {
		return err
	}
	return r.FlushCache(context.Background())
}

// FlushCache deletes every cached API response (keys under cache.Prefix).
// It does nothing when Cache is nil.
func (r RefreshDB) FlushCache(ctx context.Context) error {
	if r.Cache == nil {
		log.Print("refresh: no cache configured, skipping cache flush")
		return nil
	}
	ctx, cancel := context.WithTimeoutCause(ctx, cacheFlushTimeout, errors.New("timed out flushing cache"))
	defer cancel()
	if err := (cache.Invalidator{Cache: r.Cache}).InvalidateAll(ctx); err != nil {
		return fmt.Errorf("refresh: flushing cache: %w", err)
	}
	log.Printf("refresh: flushed cached responses under %q", cache.Prefix)
	return nil
}
