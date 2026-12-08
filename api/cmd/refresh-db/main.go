// Command refresh-db ingests PokeAPI data into the database and exits.
// It runs as a Kubernetes CronJob (nightly refresh) and as an Argo CD
// PostSync hook with -if-empty (initial seed of a fresh environment).
//
// After a successful run it flushes the API's Redis response cache (REDIS_*
// env vars; skipped when REDIS_ADDR is unset).
//
// After ingestion it mirrors sprites, official artwork, cries, type icons and
// item sprites into object storage (S3_* env vars) and rewrites their URLs to
// the API asset endpoint. -assets-only runs just that mirroring step, e.g. on a
// database loaded from a seed dump.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"time"

	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/refresh"
	"github.com/JacobPotter/poke-db/api/storage"
)

func main() {
	ifEmpty := flag.Bool("if-empty", false, "skip the refresh if the database already has move types and Pokémon species")
	assetsOnly := flag.Bool("assets-only", false, "only mirror assets already referenced in the database into object storage")
	flag.Parse()

	// ConnectDatabase loads .env (if present) and runs the core migrations.
	models.ConnectDatabase()

	if err := models.MigrateAll(models.DB); err != nil {
		log.Fatalf("refresh-db: migrating database: %v", err)
	}

	store := connectStore()
	r := refresh.RefreshDB{
		DB:      models.DB,
		Test:    os.Getenv("REFRESH_TEST_MODE") == "true",
		API:     &refresh.RealPokeAPIClient{},
		Store:   store,
		Fetcher: refresh.NewHTTPAssetFetcher(),
		Cache:   connectCache(),
	}

	if *assetsOnly {
		if err := r.MirrorAssets(context.Background()); err != nil {
			log.Fatalf("refresh-db: %v", err)
		}
		// Asset URLs were rewritten, so cached responses are stale.
		if err := r.FlushCache(context.Background()); err != nil {
			log.Fatalf("refresh-db: %v", err)
		}
		log.Print("refresh-db: asset mirroring completed")
		return
	}

	if *ifEmpty {
		// Move types are ingested first and Pokémon species later, so requiring
		// both means a seed that stopped part-way is retried instead of skipped.
		var types, species int64
		if err := models.DB.Model(&models.MoveType{}).Count(&types).Error; err != nil {
			log.Fatalf("refresh-db: checking existing data: %v", err)
		}
		if err := models.DB.Model(&models.PokemonSpecies{}).Count(&species).Error; err != nil {
			log.Fatalf("refresh-db: checking existing data: %v", err)
		}
		if types > 0 && species > 0 {
			log.Printf("refresh-db: already seeded (%d move types, %d species), skipping", types, species)
			return
		}
		log.Printf("refresh-db: not fully seeded (%d move types, %d species), refreshing", types, species)
	}

	if err := r.Run(); err != nil {
		log.Fatalf("refresh-db: %v", err)
	}

	log.Print("refresh-db: completed")
}

// connectStore connects to object storage and ensures the asset bucket exists.
// Without storage the job cannot mirror assets, so failures are fatal.
func connectStore() storage.ObjectStore {
	store, err := storage.NewMinioStoreFromEnv()
	if err != nil {
		log.Fatalf("refresh-db: %v", err)
	}
	ctx, cancel := context.WithTimeoutCause(context.Background(), 30*time.Second,
		errors.New("timed out ensuring asset bucket"))
	defer cancel()
	if err := store.EnsureBucket(ctx); err != nil {
		log.Fatalf("refresh-db: %v", err)
	}
	return store
}

// connectCache connects to the API's Redis response cache so it can be flushed
// after the refresh. It returns nil (no flush) when REDIS_ADDR is unset. An
// unreachable Redis only warns here, since the client reconnects; if the flush
// at the end of the run still fails, the job fails, because the API would
// otherwise serve stale data for up to the cache TTL.
func connectCache() cache.Cache {
	c, err := cache.NewRedisCacheFromEnv()
	if err != nil {
		log.Fatalf("refresh-db: %v", err)
	}
	if c == nil {
		log.Print("refresh-db: REDIS_ADDR not set, cached responses will not be flushed")
		return nil
	}
	ctx, cancel := context.WithTimeoutCause(context.Background(), 30*time.Second,
		errors.New("timed out connecting to redis"))
	defer cancel()
	if err := c.Ping(ctx); err != nil {
		log.Printf("refresh-db: warning: %v", err)
	}
	return c
}
