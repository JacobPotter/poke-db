package worker

import (
	"context"
	"errors"
	"os"
	"slices"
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

func TestConsumerCompletesJobAfterFinalSuccessOrDeadLetter(t *testing.T) {
	if os.Getenv("REDIS_ADDR") == "" {
		t.Skip("REDIS_ADDR not set; skipping worker consumer integration tests")
	}
	stream, client := newTestWorkerStream(t)
	ctx := context.Background()
	jobID := uuid.NewString()
	defer client.Del(ctx, "stream:poke:job:"+jobID)
	var handled atomic.Int32
	var hooks atomic.Int32
	var hookJobID atomic.Value
	router := NewRouter(nil, stream)
	router.Register(tasks.TypeSyncPokemon, func(_ context.Context, message tasks.Message) error {
		handled.Add(1)
		task, err := tasks.Decode[tasks.SyncPokemonTask](message)
		if err != nil {
			return err
		}
		if task.Name == "last" {
			return Permanent(errors.New("permanent task failure"))
		}
		return nil
	})
	config := DefaultConfig()
	config.Concurrency = 1
	config.ReadCount = 2
	config.ReadBlock = 10 * time.Millisecond
	consumer := &Consumer{
		Queue: stream, Router: router, Config: config,
		OnJobComplete: func(_ context.Context, completedJob string) error {
			hooks.Add(1)
			hookJobID.Store(completedJob)
			return nil
		},
	}
	consumerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- consumer.Run(consumerCtx) }()
	messages := make([]tasks.Message, 0, 2)
	for _, name := range []string{"first", "last"} {
		message, err := tasks.NewMessage(tasks.SyncPokemonTask{Name: name})
		require.NoError(t, err)
		message.JobID = jobID
		messages = append(messages, message)
	}
	_, err := stream.PublishBatch(ctx, messages)
	require.NoError(t, err)
	waitFor(t, func() bool {
		status, err := stream.JobStatus(ctx, jobID)
		return err == nil && status.Pending == 0 && handled.Load() == 2 && hooks.Load() == 1
	})
	cancel()
	require.NoError(t, <-done)
	require.Equal(t, jobID, hookJobID.Load())
	status, err := stream.JobStatus(ctx, jobID)
	require.NoError(t, err)
	require.EqualValues(t, 2, status.Total)
	require.EqualValues(t, 1, status.Succeeded)
	require.EqualValues(t, 1, status.Failed)
	require.Zero(t, status.Pending)
}

func TestConsumerLeavesGroupOnShutdown(t *testing.T) {
	if os.Getenv("REDIS_ADDR") == "" {
		t.Skip("REDIS_ADDR not set; skipping worker consumer integration tests")
	}
	consumerNames := func(t *testing.T, stream *queue.Stream) []string {
		t.Helper()
		consumers, err := stream.Consumers(context.Background())
		require.NoError(t, err)
		names := make([]string, 0, len(consumers))
		for _, c := range consumers {
			names = append(names, c.Name)
		}
		return names
	}

	t.Run("removes its consumer when nothing is pending", func(t *testing.T) {
		stream, _ := newTestWorkerStream(t)
		router := NewRouter(nil, stream)
		cancel, done := startNamedTestConsumer(t, stream, router, "worker-a")
		waitFor(t, func() bool {
			// The group may not exist until Run has created it.
			consumers, err := stream.Consumers(context.Background())
			return err == nil && slices.ContainsFunc(consumers, func(c redis.XInfoConsumer) bool { return c.Name == "worker-a" })
		})
		cancel()
		require.NoError(t, <-done)
		require.NotContains(t, consumerNames(t, stream), "worker-a")
	})

	t.Run("keeps its consumer when entries are pending", func(t *testing.T) {
		stream, _ := newTestWorkerStream(t)
		ctx := context.Background()
		require.NoError(t, stream.EnsureGroup(ctx))
		message, err := tasks.NewMessage(tasks.SyncPokemonTask{Name: "pikachu"})
		require.NoError(t, err)
		_, err = stream.Publish(ctx, message)
		require.NoError(t, err)
		// A delivery from a previous life of this name, still unacknowledged.
		// Run only reads new entries and reclaims after ReclaimIdle (5m), so it
		// stays pending through shutdown.
		pending, err := stream.Read(ctx, "worker-b", 1, 50*time.Millisecond)
		require.NoError(t, err)
		require.Len(t, pending, 1)

		router := NewRouter(nil, stream)
		cancel, done := startNamedTestConsumer(t, stream, router, "worker-b")
		time.Sleep(100 * time.Millisecond)
		cancel()
		require.NoError(t, <-done)
		require.Contains(t, consumerNames(t, stream), "worker-b")
		n, err := stream.ConsumerPending(ctx, "worker-b")
		require.NoError(t, err)
		require.EqualValues(t, 1, n, "the pending entry was not dropped")
	})
}

func startNamedTestConsumer(t *testing.T, stream *queue.Stream, router *Router, name string) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	consumer := &Consumer{Queue: stream, Router: router, Config: DefaultConfig(), Name: name}
	done := make(chan error, 1)
	go func() { done <- consumer.Run(ctx) }()
	return cancel, done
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

func startTestConsumer(t *testing.T, stream *queue.Stream, router *Router, config Config, hooks ...func(context.Context, string) error) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	consumer := &Consumer{Queue: stream, Router: router, Config: config}
	if len(hooks) > 0 {
		consumer.OnJobComplete = hooks[0]
	}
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
