package cache

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/extra/redisotel/v9"
	"github.com/redis/go-redis/v9"
)

// --- Config: defaults and env settings ---

const (
	defaultPoolSize     = 10
	defaultMinIdleConns = 2
	defaultTimeout      = 250 * time.Millisecond
	scanBatch           = 500
)

// Config holds connection settings for RedisCache.
type Config struct {
	// Addr is host:port. Empty disables caching.
	Addr     string
	Password string
	DB       int
	// PoolSize is the maximum number of pooled connections.
	PoolSize int
	// MinIdleConns keeps this many connections open for fast first requests.
	MinIdleConns int
	// Timeout bounds dialing, reads and writes, so a slow Redis degrades to
	// database reads instead of slowing requests down.
	Timeout time.Duration
}

// ConfigFromEnv reads REDIS_ADDR, REDIS_PASSWORD, REDIS_DB, REDIS_POOL_SIZE,
// REDIS_MIN_IDLE_CONNS and REDIS_TIMEOUT (a Go duration such as "250ms").
// Unset or invalid values fall back to the defaults.
func ConfigFromEnv() Config {
	cfg := Config{
		Addr:         os.Getenv("REDIS_ADDR"),
		Password:     os.Getenv("REDIS_PASSWORD"),
		PoolSize:     defaultPoolSize,
		MinIdleConns: defaultMinIdleConns,
		Timeout:      defaultTimeout,
	}
	if v, err := strconv.Atoi(os.Getenv("REDIS_DB")); err == nil {
		cfg.DB = v
	}
	if v, err := strconv.Atoi(os.Getenv("REDIS_POOL_SIZE")); err == nil && v > 0 {
		cfg.PoolSize = v
	}
	if v, err := strconv.Atoi(os.Getenv("REDIS_MIN_IDLE_CONNS")); err == nil && v >= 0 {
		cfg.MinIdleConns = v
	}
	if v, err := time.ParseDuration(os.Getenv("REDIS_TIMEOUT")); err == nil && v > 0 {
		cfg.Timeout = v
	}
	return cfg
}

// --- Wiring: Redis client and pool ---

// RedisCache is a Cache backed by Redis.
type RedisCache struct {
	client *redis.Client
}

// NewRedisCache creates a RedisCache with a connection pool. It does not
// contact the server; call Ping to check connectivity.
func NewRedisCache(cfg Config) (*RedisCache, error) {
	if cfg.Addr == "" {
		return nil, errors.New("cache: redis address is empty")
	}
	client := redis.NewClient(&redis.Options{
		Addr:         cfg.Addr,
		Password:     cfg.Password,
		DB:           cfg.DB,
		PoolSize:     cfg.PoolSize,
		MinIdleConns: cfg.MinIdleConns,
		DialTimeout:  cfg.Timeout,
		ReadTimeout:  cfg.Timeout,
		WriteTimeout: cfg.Timeout,
		PoolTimeout:  cfg.Timeout,
		// Fail fast: a cache error falls back to the database, so retrying
		// commands or dials with backoff would only make requests slower
		// while Redis is down.
		MaxRetries:    -1,
		DialerRetries: 1,
	})
	// A client span per command (without values), under the request's span.
	if err := redisotel.InstrumentTracing(client, redisotel.WithDBStatement(false)); err != nil {
		return nil, fmt.Errorf("cache: instrument redis tracing: %w", err)
	}
	return &RedisCache{client: client}, nil
}

// NewRedisCacheFromEnv creates a RedisCache from ConfigFromEnv. It returns
// (nil, nil) when REDIS_ADDR is not set, meaning caching is disabled.
func NewRedisCacheFromEnv() (*RedisCache, error) {
	cfg := ConfigFromEnv()
	if cfg.Addr == "" {
		return nil, nil
	}
	return NewRedisCache(cfg)
}

// Ping checks that the Redis server is reachable.
func (r *RedisCache) Ping(ctx context.Context) error {
	if err := r.client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("cache: ping redis: %w", err)
	}
	return nil
}

// Close closes the connection pool.
func (r *RedisCache) Close() error { return r.client.Close() }

// --- Transport: cache reads, writes and deletes ---

func (r *RedisCache) Get(ctx context.Context, key string) ([]byte, error) {
	val, err := r.client.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrMiss
	}
	if err != nil {
		return nil, fmt.Errorf("cache: get %q: %w", key, err)
	}
	return val, nil
}

func (r *RedisCache) Set(ctx context.Context, key string, val []byte, ttl time.Duration) error {
	if err := r.client.Set(ctx, key, val, ttl).Err(); err != nil {
		return fmt.Errorf("cache: set %q: %w", key, err)
	}
	return nil
}

// Delete unlinks the given keys.
func (r *RedisCache) Delete(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	if err := r.client.Unlink(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("cache: unlink %q: %w", keys, err)
	}
	return nil
}

// DeletePrefix scans for keys under prefix and unlinks them in batches. SCAN
// does not block the server the way KEYS does.
func (r *RedisCache) DeletePrefix(ctx context.Context, prefix string) error {
	iter := r.client.Scan(ctx, 0, prefix+"*", scanBatch).Iterator()
	batch := make([]string, 0, scanBatch)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if err := r.client.Unlink(ctx, batch...).Err(); err != nil {
			return fmt.Errorf("cache: unlink keys under %q: %w", prefix, err)
		}
		batch = batch[:0]
		return nil
	}
	for iter.Next(ctx) {
		batch = append(batch, iter.Val())
		if len(batch) == scanBatch {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	if err := iter.Err(); err != nil {
		return fmt.Errorf("cache: scan keys under %q: %w", prefix, err)
	}
	return flush()
}
