// Package refresh ingests data from the PokeAPI into the database.
// It is run as a standalone binary (cmd/refresh-db), scheduled by a Kubernetes CronJob.
package refresh

import (
	"context"
	"errors"
	"log"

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
}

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
		return nil
	}
	return r.MirrorAssets(context.Background())
}
