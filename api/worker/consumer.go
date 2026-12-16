package worker

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/JacobPotter/poke-db/api/queue"
	"github.com/JacobPotter/poke-db/api/telemetry"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// --- Config: consumer settings and defaults ---

type Config struct {
	Concurrency     int
	ReadCount       int64
	ReadBlock       time.Duration
	ReclaimIdle     time.Duration
	ReclaimInterval time.Duration
	MaxAttempts     int
	RetryBaseDelay  time.Duration
	DrainTimeout    time.Duration
}

func DefaultConfig() Config {
	return Config{
		Concurrency:     5,
		ReadCount:       10,
		ReadBlock:       2 * time.Second,
		ReclaimIdle:     5 * time.Minute,
		ReclaimInterval: 30 * time.Second,
		MaxAttempts:     3,
		RetryBaseDelay:  250 * time.Millisecond,
		DrainTimeout:    30 * time.Second,
	}
}

// --- Wiring: consumer dependencies and shutdown bound ---

type Consumer struct {
	Queue         *queue.Stream
	Router        *Router
	Config        Config
	Logger        *slog.Logger
	OnJobComplete func(context.Context, string) error
	// Name is the consumer name in the group. Empty means the hostname, which
	// is the pod name in Kubernetes.
	Name string
}

// leaveTimeout bounds the consumer-group cleanup after a graceful shutdown.
const leaveTimeout = 5 * time.Second

// --- Logic: run the consumer ---

func (c *Consumer) Run(ctx context.Context) error {
	if c.Queue == nil || c.Router == nil {
		return errors.New("worker: queue and router are required")
	}

	// --- Config: fill in defaults ---
	config := c.Config
	defaults := DefaultConfig()
	if config.Concurrency <= 0 {
		config.Concurrency = defaults.Concurrency
	}
	if config.ReadCount <= 0 {
		config.ReadCount = defaults.ReadCount
	}
	if config.ReadBlock <= 0 {
		config.ReadBlock = defaults.ReadBlock
	}
	if config.ReclaimIdle <= 0 {
		config.ReclaimIdle = defaults.ReclaimIdle
	}
	if config.ReclaimInterval <= 0 {
		config.ReclaimInterval = defaults.ReclaimInterval
	}
	if config.MaxAttempts <= 0 {
		config.MaxAttempts = defaults.MaxAttempts
	}
	if config.RetryBaseDelay < 0 {
		config.RetryBaseDelay = defaults.RetryBaseDelay
	}
	if config.DrainTimeout <= 0 {
		config.DrainTimeout = defaults.DrainTimeout
	}
	logger := c.Logger
	if logger == nil {
		logger = slog.Default()
	}

	// --- Wiring: consumer group, workers and reclaim loop ---
	if err := c.Queue.EnsureGroup(ctx); err != nil {
		return err
	}
	consumerID := c.Name
	if consumerID == "" {
		hostname, err := os.Hostname()
		if err != nil || hostname == "" {
			hostname = "worker"
		}
		consumerID = hostname
	}
	jobs := make(chan queue.Delivery, config.Concurrency*int(config.ReadCount))
	var workers sync.WaitGroup
	for range config.Concurrency {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for delivery := range jobs {
				c.process(ctx, config, delivery, logger)
			}
		}()
	}

	var reclaim sync.WaitGroup
	reclaim.Add(1)
	go func() {
		defer reclaim.Done()
		c.reclaimLoop(ctx, consumerID, config, jobs, logger)
	}()

	// --- Logic: read new tasks and hand them to workers until stopped ---
	for ctx.Err() == nil {
		if len(jobs) == cap(jobs) {
			select {
			case <-ctx.Done():
				break
			case <-time.After(25 * time.Millisecond):
			}
			continue
		}
		deliveries, err := c.Queue.Read(ctx, consumerID, min(config.ReadCount, int64(cap(jobs)-len(jobs))), config.ReadBlock)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			logger.Error("read ingestion tasks failed", "error", err)
			if !sleepContext(ctx, time.Second) {
				break
			}
			continue
		}
	dispatch:
		for _, delivery := range deliveries {
			select {
			case jobs <- delivery:
			case <-ctx.Done():
				break dispatch
			}
		}
	}

	// --- Setup: drain workers and leave the group ---
	reclaim.Wait()
	close(jobs)
	workers.Wait()
	c.leaveGroup(ctx, consumerID, logger)
	return nil
}

// --- Setup: leave the group on shutdown ---

// leaveGroup removes this worker's consumer from the group once it has stopped,
// so rollouts don't leave a dead consumer per pod behind. It runs after the
// reads, the reclaim loop and every in-flight task have finished, so nothing
// can add entries under this name between the check and the delete; other
// workers' XAUTOCLAIM only moves entries away from it. A consumer that still
// has pending entries is kept: deleting it would drop them, while keeping it
// lets live workers reclaim them after ReclaimIdle. Errors are only logged.
func (c *Consumer) leaveGroup(ctx context.Context, consumerID string, logger *slog.Logger) {
	ctx, cancel := context.WithTimeoutCause(context.WithoutCancel(ctx), leaveTimeout,
		errors.New("worker: timed out leaving consumer group"))
	defer cancel()
	pending, err := c.Queue.ConsumerPending(ctx, consumerID)
	if err != nil {
		logger.Error("check stream consumer before removal failed", "consumer", consumerID, "error", err)
		return
	}
	if pending > 0 {
		logger.Warn("kept stream consumer with pending tasks", "consumer", consumerID)
		return
	}
	if _, err := c.Queue.DeleteConsumer(ctx, consumerID); err != nil {
		logger.Error("remove stream consumer failed", "consumer", consumerID, "error", err)
		return
	}
	logger.Info("removed stream consumer", "consumer", consumerID)
}

// --- Logic: process, retry, dead-letter, complete and reclaim tasks ---

func (c *Consumer) process(runCtx context.Context, config Config, delivery queue.Delivery, logger *slog.Logger) {
	ctx, cancel := context.WithTimeoutCause(context.WithoutCancel(runCtx), config.DrainTimeout, errors.New("worker: task drain deadline exceeded"))
	defer cancel()
	// One consumer span per task, in the trace of whoever published it.
	ctx, span := otel.Tracer("github.com/JacobPotter/poke-db/api/worker").Start(
		telemetry.Extract(ctx, delivery.Message.Traceparent),
		"process "+string(delivery.Message.Type),
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String("messaging.system", "redis"),
			attribute.String("messaging.destination.name", c.Queue.StreamName()),
			attribute.String("messaging.message.id", delivery.Message.ID),
		),
	)
	defer span.End()
	pending, err := c.Queue.PendingEntries(ctx, delivery.ID, delivery.ID, 1)
	if err != nil {
		logger.Error("inspect task delivery failed", "entry_id", delivery.ID, "error", err)
		return
	}
	if len(pending) > 0 && pending[0].RetryCount > int64(config.MaxAttempts) {
		c.deadLetter(ctx, delivery, "delivery exceeded maximum attempts", logger)
		return
	}
	if delivery.Err != nil {
		c.deadLetter(ctx, delivery, delivery.Err.Error(), logger)
		return
	}
	err = Retry(ctx, config.MaxAttempts, config.RetryBaseDelay, func() error {
		return c.Router.Handle(ctx, delivery.Message)
	})
	if err == nil {
		c.complete(ctx, delivery, false, logger)
		return
	}
	span.RecordError(err)
	span.SetStatus(codes.Error, "task failed")
	c.deadLetter(ctx, delivery, err.Error(), logger)
}

func (c *Consumer) deadLetter(ctx context.Context, delivery queue.Delivery, reason string, logger *slog.Logger) {
	if _, err := c.Queue.DeadLetter(ctx, delivery, reason); err != nil {
		logger.Error("write task to dead-letter stream failed", "entry_id", delivery.ID, "error", err)
		return
	}
	c.complete(ctx, delivery, true, logger)
	logger.Warn("task moved to dead-letter stream", "entry_id", delivery.ID, "message_id", delivery.Message.ID, "reason", reason)
}

func (c *Consumer) complete(ctx context.Context, delivery queue.Delivery, failed bool, logger *slog.Logger) {
	remaining, err := c.Queue.Complete(ctx, delivery, failed)
	if err != nil {
		logger.Error("complete task failed", "entry_id", delivery.ID, "error", err)
		return
	}
	if remaining == 0 && delivery.Message.JobID != "" && c.OnJobComplete != nil {
		if err := c.OnJobComplete(ctx, delivery.Message.JobID); err != nil {
			logger.Error("job completion hook failed", "job_id", delivery.Message.JobID, "error", err)
		}
	}
}

func (c *Consumer) reclaimLoop(ctx context.Context, consumerID string, config Config, jobs chan<- queue.Delivery, logger *slog.Logger) {
	ticker := time.NewTicker(config.ReclaimInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		cursor := "0-0"
		for ctx.Err() == nil {
			deliveries, next, err := c.Queue.AutoClaim(ctx, consumerID, config.ReclaimIdle, cursor, config.ReadCount)
			if err != nil {
				if ctx.Err() == nil {
					logger.Error("reclaim pending tasks failed", "error", err)
				}
				break
			}
			for _, delivery := range deliveries {
				select {
				case jobs <- delivery:
				case <-ctx.Done():
					return
				}
			}
			if next == "0-0" || next == cursor || len(deliveries) == 0 {
				break
			}
			cursor = next
		}
	}
}

// --- Helpers: cancellable sleep ---

func sleepContext(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
