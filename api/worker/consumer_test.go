package worker

import (
	"context"
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/queue"
	"github.com/JacobPotter/poke-db/api/tasks"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestConsumerRedisScenarios(t *testing.T) {
	if os.Getenv("REDIS_ADDR") == "" {
		t.Skip("REDIS_ADDR not set; skipping worker consumer integration tests")
	}
	t.Run("success acknowledges", func(t *testing.T) {
		stream, _ := newTestWorkerStream(t)
		var handled atomic.Int32
		router := NewRouter(nil, stream)
		router.Register(tasks.TypeSyncPokemon, func(context.Context, tasks.Message) error {
			handled.Add(1)
			return nil
		})
		cancel, done := startTestConsumer(t, stream, router, DefaultConfig())
		message, err := tasks.NewMessage(tasks.SyncPokemonTask{Name: "pikachu"})
		require.NoError(t, err)
		_, err = stream.Publish(context.Background(), message)
		require.NoError(t, err)
		waitFor(t, func() bool {
			pending, err := stream.Pending(context.Background())
			return err == nil && handled.Load() == 1 && pending.Count == 0
		})
		cancel()
		require.NoError(t, <-done)
	})

	t.Run("three failures dead letter", func(t *testing.T) {
		stream, client := newTestWorkerStream(t)
		var attempts atomic.Int32
		before, err := client.XLen(context.Background(), tasks.DLQStreamName).Result()
		require.NoError(t, err)
		router := NewRouter(nil, stream)
		router.Register(tasks.TypeSyncPokemon, func(context.Context, tasks.Message) error {
			attempts.Add(1)
			return errors.New("temporary failure")
		})
		config := DefaultConfig()
		config.RetryBaseDelay = 0
		cancel, done := startTestConsumer(t, stream, router, config)
		message, err := tasks.NewMessage(tasks.SyncPokemonTask{Name: "pikachu"})
		require.NoError(t, err)
		_, err = stream.Publish(context.Background(), message)
		require.NoError(t, err)
		waitFor(t, func() bool {
			pending, pendingErr := stream.Pending(context.Background())
			dlq, dlqErr := client.XLen(context.Background(), tasks.DLQStreamName).Result()
			return pendingErr == nil && dlqErr == nil && attempts.Load() == 3 && pending.Count == 0 && dlq > before
		})
		cancel()
		require.NoError(t, <-done)
	})

	t.Run("reclaims abandoned delivery", func(t *testing.T) {
		stream, _ := newTestWorkerStream(t)
		ctx := context.Background()
		require.NoError(t, stream.EnsureGroup(ctx))
		message, err := tasks.NewMessage(tasks.SyncPokemonTask{Name: "pikachu"})
		require.NoError(t, err)
		_, err = stream.Publish(ctx, message)
		require.NoError(t, err)
		abandoned, err := stream.Read(ctx, "abandoned-consumer", 1, 50*time.Millisecond)
		require.NoError(t, err)
		require.Len(t, abandoned, 1)

		var handled atomic.Int32
		router := NewRouter(nil, stream)
		router.Register(tasks.TypeSyncPokemon, func(context.Context, tasks.Message) error {
			handled.Add(1)
			return nil
		})
		config := DefaultConfig()
		config.ReclaimIdle = time.Millisecond
		config.ReclaimInterval = 10 * time.Millisecond
		cancel, done := startTestConsumer(t, stream, router, config)
		waitFor(t, func() bool {
			pending, err := stream.Pending(ctx)
			return err == nil && handled.Load() == 1 && pending.Count == 0
		})
		cancel()
		require.NoError(t, <-done)
	})
}

func newTestWorkerStream(t *testing.T) (*queue.Stream, *redis.Client) {
	t.Helper()
	name := "test:worker:" + uuid.NewString()
	cfg := cache.ConfigFromEnv()
	stream, err := queue.NewStream(cfg, queue.WithStreamName(name), queue.WithGroupName(name+":group"))
	require.NoError(t, err)
	require.NoError(t, stream.Ping(context.Background()))
	client := redis.NewClient(&redis.Options{
		Addr: cfg.Addr, Password: cfg.Password, DB: cfg.DB, PoolSize: cfg.PoolSize,
		MinIdleConns: cfg.MinIdleConns, DialTimeout: cfg.Timeout, ReadTimeout: cfg.Timeout,
		WriteTimeout: cfg.Timeout, PoolTimeout: cfg.Timeout,
	})
	t.Cleanup(func() {
		_ = client.Del(context.Background(), name).Err()
		_ = client.Close()
		_ = stream.Close()
	})
	return stream, client
}

func startTestConsumer(t *testing.T, stream *queue.Stream, router *Router, config Config) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	consumer := &Consumer{Queue: stream, Router: router, Config: config}
	done := make(chan error, 1)
	go func() { done <- consumer.Run(ctx) }()
	return cancel, done
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	require.FailNow(t, "condition did not become true before deadline")
}
