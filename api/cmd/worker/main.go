package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/queue"
	"github.com/JacobPotter/poke-db/api/refresh"
	"github.com/JacobPotter/poke-db/api/storage"
	"github.com/JacobPotter/poke-db/api/telemetry"
	"github.com/JacobPotter/poke-db/api/worker"
)

func main() {
	// --- Setup: logging and telemetry ---
	telemetry.SetupLogging(os.Stdout)
	shutdownTelemetry, err := telemetry.Setup(context.Background(), os.Getenv)
	if err != nil {
		log.Fatalf("telemetry: %v", err)
	}
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		telemetry.Shutdown(flushCtx, shutdownTelemetry)
	}()

	// --- Wiring: config, database, Redis stream, asset store, cache and consumer ---
	config, err := configFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	models.ConnectDatabase()
	if err := models.MigrateAll(models.DB); err != nil {
		log.Fatalf("worker: migrating database: %v", err)
	}
	stream, err := queue.NewStreamFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	if stream == nil {
		log.Fatal("REDIS_ADDR is required for worker")
	}
	defer stream.Close()

	// A bucket check that fails at startup (MinIO restarting, say) is retried on
	// later asset tasks instead of disabling mirroring until the pod restarts.
	var store storage.ObjectStore
	minioStore, err := storage.NewMinioStoreFromEnv()
	if err != nil {
		log.Printf("asset storage disabled: %v", err)
	} else {
		lazyStore := storage.NewLazyStore(minioStore)
		if err := lazyStore.EnsureBucket(context.Background()); err != nil {
			log.Printf("asset storage not ready, retrying on later asset tasks: %v", err)
		}
		store = lazyStore
	}
	responseCache, err := cache.NewRedisCacheFromEnv()
	if err != nil {
		log.Printf("response cache disabled: %v", err)
	}
	refreshDB := &refresh.RefreshDB{
		DB: models.DB, API: worker.NewPokeAPIHTTPClient(), Store: store, Cache: responseCache,
	}
	router := worker.NewRouter(refreshDB, stream)
	consumer := &worker.Consumer{
		Queue: stream, Router: router, Config: config.Config,
		OnJobComplete: func(ctx context.Context, _ string) error {
			return refreshDB.FlushCache(ctx)
		},
	}

	// --- Setup: signals and the metrics server, then consume until stopped ---
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	metricsServer := &http.Server{
		Addr:              config.metricsAddr,
		Handler:           worker.NewHTTPHandler(stream),
		ReadHeaderTimeout: 5 * time.Second,
	}
	serverErr := make(chan error, 1)
	go func() {
		if err := metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()
	go func() {
		select {
		case err := <-serverErr:
			log.Printf("worker metrics server failed: %v", err)
			stop()
		case <-ctx.Done():
		}
	}()
	if err := consumer.Run(ctx); err != nil {
		log.Printf("worker stopped: %v", err)
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := metricsServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("worker metrics server shutdown: %v", err)
	}
}

// --- Config: worker settings from WORKER_* env ---

type workerConfig struct {
	worker.Config
	metricsAddr string
}

func configFromEnv() (workerConfig, error) {
	config := worker.DefaultConfig()
	intValue := func(key string, fallback int) (int, error) {
		value := os.Getenv(key)
		if value == "" {
			return fallback, nil
		}
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return 0, errors.New(key + " must be an integer")
		}
		return parsed, nil
	}
	durationValue := func(key string, fallback time.Duration) (time.Duration, error) {
		value := os.Getenv(key)
		if value == "" {
			return fallback, nil
		}
		parsed, err := time.ParseDuration(value)
		if err != nil {
			return 0, errors.New(key + " must be a duration")
		}
		return parsed, nil
	}
	var err error
	if config.Concurrency, err = intValue("WORKER_CONCURRENCY", config.Concurrency); err != nil {
		return workerConfig{}, err
	}
	if readCount, err := intValue("WORKER_READ_COUNT", int(config.ReadCount)); err != nil {
		return workerConfig{}, err
	} else {
		config.ReadCount = int64(readCount)
	}
	if config.MaxAttempts, err = intValue("WORKER_MAX_ATTEMPTS", config.MaxAttempts); err != nil {
		return workerConfig{}, err
	}
	if config.ReadBlock, err = durationValue("WORKER_READ_BLOCK", config.ReadBlock); err != nil {
		return workerConfig{}, err
	}
	if config.ReclaimIdle, err = durationValue("WORKER_RECLAIM_IDLE", config.ReclaimIdle); err != nil {
		return workerConfig{}, err
	}
	if config.ReclaimInterval, err = durationValue("WORKER_RECLAIM_INTERVAL", config.ReclaimInterval); err != nil {
		return workerConfig{}, err
	}
	if config.RetryBaseDelay, err = durationValue("WORKER_RETRY_BASE_DELAY", config.RetryBaseDelay); err != nil {
		return workerConfig{}, err
	}
	if config.DrainTimeout, err = durationValue("WORKER_DRAIN_TIMEOUT", config.DrainTimeout); err != nil {
		return workerConfig{}, err
	}
	metricsAddr := os.Getenv("WORKER_METRICS_ADDR")
	if metricsAddr == "" {
		metricsAddr = ":8082"
	}
	return workerConfig{Config: config, metricsAddr: metricsAddr}, nil
}
