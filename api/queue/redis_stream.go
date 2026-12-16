// Package queue wraps a Redis Stream and its consumer group for publishing,
// consuming, recovering and inspecting ingestion tasks (see package tasks).
package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/tasks"
	"github.com/JacobPotter/poke-db/api/telemetry"
	"github.com/redis/go-redis/extra/redisotel/v9"
	"github.com/redis/go-redis/v9"
)

// --- Config: defaults and options ---

const (
	// DefaultMaxLen bounds the task stream while retaining recent history.
	DefaultMaxLen int64 = 5000
	// PublishBatchSize caps each Redis pipeline to limit memory use and latency.
	PublishBatchSize = 100
)

// Stream publishes to one Redis Stream and inspects its consumer group.
type Stream struct {
	client *redis.Client
	stream string
	group  string
	dlq    string
	maxLen int64
}

// Option customizes a Stream.
type Option func(*Stream)

// WithStreamName overrides tasks.StreamName (tests use a per-test stream).
func WithStreamName(name string) Option { return func(s *Stream) { s.stream = name } }

// WithGroupName overrides tasks.GroupName.
func WithGroupName(name string) Option { return func(s *Stream) { s.group = name } }

// WithDLQName overrides tasks.DLQStreamName (tests use a per-test DLQ).
func WithDLQName(name string) Option { return func(s *Stream) { s.dlq = name } }

// WithMaxLen trims the stream to approximately n entries on each publish.
// Passing 0 disables trimming.
func WithMaxLen(n int64) Option { return func(s *Stream) { s.maxLen = n } }

// --- Wiring: connect, trace and inspect the stream ---

// NewStream creates a Stream connected lazily to cfg.Addr. It does not contact
// the server; call Ping or EnsureGroup to do so.
func NewStream(cfg cache.Config, opts ...Option) (*Stream, error) {
	if cfg.Addr == "" {
		return nil, errors.New("queue: redis address is empty")
	}
	s := &Stream{stream: tasks.StreamName, group: tasks.GroupName, dlq: tasks.DLQStreamName, maxLen: DefaultMaxLen}
	for _, opt := range opts {
		opt(s)
	}
	s.client = redis.NewClient(&redis.Options{
		Addr:         cfg.Addr,
		Password:     cfg.Password,
		DB:           cfg.DB,
		PoolSize:     cfg.PoolSize,
		MinIdleConns: cfg.MinIdleConns,
		DialTimeout:  cfg.Timeout,
		ReadTimeout:  cfg.Timeout,
		WriteTimeout: cfg.Timeout,
		PoolTimeout:  cfg.Timeout,
		// Publishing is not idempotent and callers decide how to retry, so
		// the client does not retry commands on its own.
		MaxRetries:    -1,
		DialerRetries: 1,
	})
	// Command spans, except the worker's blocking XREADGROUP polls, which
	// would add an empty span every ReadBlock.
	if err := redisotel.InstrumentTracing(s.client,
		redisotel.WithDBStatement(false),
		redisotel.WithCommandFilter(skipTracing),
	); err != nil {
		return nil, fmt.Errorf("queue: instrument redis tracing: %w", err)
	}
	return s, nil
}

// skipTracing reports whether redisotel should leave cmd out of tracing (true
// means skip): the worker's blocking XREADGROUP polls, the PING behind every
// worker and dispatcher /healthz probe, plus what redisotel skips by default
// (AUTH, HELLO), since a custom filter replaces the default.
func skipTracing(cmd redis.Cmder) bool {
	switch cmd.Name() {
	case "xreadgroup", "ping":
		return true
	}
	return redisotel.DefaultCommandFilter(cmd)
}

// NewStreamFromEnv creates a Stream from cache.ConfigFromEnv. It returns
// (nil, nil) when REDIS_ADDR is not set.
func NewStreamFromEnv(opts ...Option) (*Stream, error) {
	cfg := cache.ConfigFromEnv()
	if cfg.Addr == "" {
		return nil, nil
	}
	return NewStream(cfg, opts...)
}

// StreamName returns the name of the stream this Stream operates on.
func (s *Stream) StreamName() string { return s.stream }

// GroupName returns the consumer group this Stream operates on.
func (s *Stream) GroupName() string { return s.group }

// DLQName returns the dead-letter stream name.
func (s *Stream) DLQName() string { return s.dlq }

// Ping checks that the Redis server is reachable.
func (s *Stream) Ping(ctx context.Context) error {
	if err := s.client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("queue: ping redis: %w", err)
	}
	return nil
}

// Close closes the connection pool.
func (s *Stream) Close() error { return s.client.Close() }

// --- Transport: group setup and publishing ---

// EnsureGroup creates the stream (if missing) and the consumer group. The group
// starts at the beginning of the stream, so tasks published before the group
// existed are still delivered. Calling it again is a no-op.
func (s *Stream) EnsureGroup(ctx context.Context) error {
	err := s.client.XGroupCreateMkStream(ctx, s.stream, s.group, "0").Err()
	if err != nil && !strings.HasPrefix(err.Error(), "BUSYGROUP") {
		return fmt.Errorf("queue: create group %q on %q: %w", s.group, s.stream, err)
	}
	return nil
}

// Publish appends m to the stream (XADD) and returns the stream entry ID.
func (s *Stream) Publish(ctx context.Context, m tasks.Message) (string, error) {
	ids, err := s.PublishBatch(ctx, []tasks.Message{m})
	if err != nil {
		return "", err
	}
	return ids[0], nil
}

// PublishBatch validates all messages before publishing them in pipelines of
// at most PublishBatchSize commands. It returns one stream entry ID per message.
func (s *Stream) PublishBatch(ctx context.Context, messages []tasks.Message) ([]string, error) {
	fields := make([]map[string]any, len(messages))
	traceparent := telemetry.Inject(ctx)
	for i, m := range messages {
		// Carry the publisher's trace to the worker that handles the task.
		if m.Traceparent == "" {
			m.Traceparent = traceparent
		}
		if err := m.Validate(); err != nil {
			return nil, fmt.Errorf("queue: validate batch message %d: %w", i, err)
		}
		var err error
		fields[i], err = m.StreamFields()
		if err != nil {
			return nil, err
		}
	}

	ids := make([]string, len(messages))
	for start := 0; start < len(messages); start += PublishBatchSize {
		end := min(start+PublishBatchSize, len(messages))
		pipe := s.client.TxPipeline()
		commands := make([]*redis.StringCmd, end-start)
		jobCounts := make(map[string]int64)
		for i := start; i < end; i++ {
			if messages[i].JobID != "" {
				jobCounts[messages[i].JobID]++
			}
		}
		for jobID, count := range jobCounts {
			key := jobKey(jobID)
			pipe.HIncrBy(ctx, key, "total", count)
			pipe.HIncrBy(ctx, key, "pending", count)
			pipe.HIncrBy(ctx, key, "succeeded", 0)
			pipe.HIncrBy(ctx, key, "failed", 0)
			pipe.Expire(ctx, key, JobTTL)
		}
		for i := start; i < end; i++ {
			args := &redis.XAddArgs{Stream: s.stream, Values: fields[i]}
			if s.maxLen > 0 {
				args.MaxLen = s.maxLen
				args.Approx = true
			}
			commands[i-start] = pipe.XAdd(ctx, args)
		}
		_, err := pipe.Exec(ctx)
		if err != nil {
			return ids[:start], fmt.Errorf("queue: publish batch to %q at message %d: %w", s.stream, start, err)
		}
		for i, command := range commands {
			id, err := command.Result()
			if err != nil {
				return ids[:start+i], fmt.Errorf("queue: publish batch to %q at message %d: %w", s.stream, start+i, err)
			}
			ids[start+i] = id
		}
	}
	slog.Info("published ingestion task batch", "stream", s.stream, "count", len(messages))
	return ids, nil
}

// --- Transport: read, acknowledge, reclaim and dead-letter ---

// Delivery is one stream entry. Err is set when its stored message is corrupt;
// the entry remains available for dead-lettering and acknowledgement.
type Delivery struct {
	ID      string
	Message tasks.Message
	Fields  map[string]any
	Err     error
}

// Read reads new group entries. Redis requires BLOCK to be positive here; a
// zero block would wait forever and prevent graceful worker shutdown.
func (s *Stream) Read(ctx context.Context, consumer string, count int64, block time.Duration) ([]Delivery, error) {
	if consumer == "" {
		return nil, errors.New("queue: consumer name is required")
	}
	if count <= 0 {
		return nil, errors.New("queue: read count must be positive")
	}
	if block <= 0 {
		return nil, errors.New("queue: read block duration must be positive")
	}
	streams, err := s.client.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group: s.group, Consumer: consumer, Streams: []string{s.stream, ">"}, Count: count, Block: block,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("queue: read from %q: %w", s.stream, err)
	}
	return deliveries(streams), nil
}

// Ack acknowledges entries after successful processing or dead-lettering.
func (s *Stream) Ack(ctx context.Context, ids ...string) error {
	if len(ids) == 0 {
		return nil
	}
	if err := s.client.XAck(ctx, s.stream, s.group, ids...).Err(); err != nil {
		return fmt.Errorf("queue: acknowledge entries on %q: %w", s.stream, err)
	}
	return nil
}

// AutoClaim reassigns pending entries idle for at least idle to consumer. The
// returned cursor should be passed back on the next call; use "0-0" initially.
func (s *Stream) AutoClaim(ctx context.Context, consumer string, idle time.Duration, start string, count int64) ([]Delivery, string, error) {
	if consumer == "" {
		return nil, "", errors.New("queue: consumer name is required")
	}
	if idle <= 0 || count <= 0 {
		return nil, "", errors.New("queue: auto-claim idle duration and count must be positive")
	}
	if start == "" {
		start = "0-0"
	}
	entries, next, err := s.client.XAutoClaim(ctx, &redis.XAutoClaimArgs{
		Stream: s.stream, Group: s.group, Consumer: consumer, MinIdle: idle, Start: start, Count: count,
	}).Result()
	if err != nil {
		return nil, "", fmt.Errorf("queue: claim pending entries on %q: %w", s.stream, err)
	}
	return deliveries([]redis.XStream{{Messages: entries}}), next, nil
}

func deliveries(streams []redis.XStream) []Delivery {
	var result []Delivery
	for _, stream := range streams {
		for _, entry := range stream.Messages {
			fields := make(map[string]any, len(entry.Values))
			for key, value := range entry.Values {
				fields[key] = value
			}
			delivery := Delivery{ID: entry.ID, Fields: fields}
			message, err := tasks.MessageFromStreamFields(fields)
			if err == nil {
				err = message.Validate()
			}
			delivery.Message, delivery.Err = message, err
			result = append(result, delivery)
		}
	}
	return result
}

// DeadLetter copies a failed delivery to the dedicated DLQ stream.
func (s *Stream) DeadLetter(ctx context.Context, delivery Delivery, reason string) (string, error) {
	raw, err := json.Marshal(delivery.Fields)
	if err != nil {
		return "", fmt.Errorf("queue: encode dead-letter fields: %w", err)
	}
	id, err := s.client.XAdd(ctx, &redis.XAddArgs{
		Stream: s.dlq,
		Values: map[string]any{
			"source_stream": s.stream,
			"source_id":     delivery.ID,
			"message_id":    delivery.Message.ID,
			"type":          string(delivery.Message.Type),
			"reason":        reason,
			"failed_at":     time.Now().UTC().Format(time.RFC3339Nano),
			"fields":        string(raw),
		},
	}).Result()
	if err != nil {
		return "", fmt.Errorf("queue: dead-letter entry %s: %w", delivery.ID, err)
	}
	return id, nil
}

// --- Observability: pending entries, consumers and stats ---

// PendingEntries returns detailed pending records (XPENDING extended).
func (s *Stream) PendingEntries(ctx context.Context, start, end string, count int64) ([]redis.XPendingExt, error) {
	if start == "" {
		start = "-"
	}
	if end == "" {
		end = "+"
	}
	if count <= 0 {
		return nil, errors.New("queue: pending entry count must be positive")
	}
	entries, err := s.client.XPendingExt(ctx, &redis.XPendingExtArgs{
		Stream: s.stream, Group: s.group, Start: start, End: end, Count: count,
	}).Result()
	if err != nil {
		return nil, fmt.Errorf("queue: extended pending entries on %q: %w", s.stream, err)
	}
	return entries, nil
}

// Consumers returns the consumer list for this stream group.
func (s *Stream) Consumers(ctx context.Context) ([]redis.XInfoConsumer, error) {
	consumers, err := s.client.XInfoConsumers(ctx, s.stream, s.group).Result()
	if err != nil {
		return nil, fmt.Errorf("queue: consumers on %q: %w", s.stream, err)
	}
	return consumers, nil
}

// Stats is the queue's current stream and consumer-group state.
type Stats struct {
	StreamLength int64
	Pending      int64
	Lag          int64
	Consumers    int64
	DLQLength    int64
}

// Stats returns the stream, group and DLQ counters used by /metrics and admin.
func (s *Stream) Stats(ctx context.Context) (Stats, error) {
	length, err := s.Len(ctx)
	if err != nil {
		return Stats{}, err
	}
	group, err := s.GroupInfo(ctx)
	if err != nil {
		return Stats{}, err
	}
	dlqLength, err := s.client.XLen(ctx, s.dlq).Result()
	if err != nil {
		return Stats{}, fmt.Errorf("queue: length of DLQ %q: %w", s.dlq, err)
	}
	return Stats{StreamLength: length, Pending: group.Pending, Lag: group.Lag, Consumers: group.Consumers, DLQLength: dlqLength}, nil
}

// Len returns the number of entries in the stream (XLEN).
func (s *Stream) Len(ctx context.Context) (int64, error) {
	n, err := s.client.XLen(ctx, s.stream).Result()
	if err != nil {
		return 0, fmt.Errorf("queue: length of %q: %w", s.stream, err)
	}
	return n, nil
}

// GroupInfo returns the state of this Stream's consumer group (XINFO GROUPS).
func (s *Stream) GroupInfo(ctx context.Context) (redis.XInfoGroup, error) {
	groups, err := s.client.XInfoGroups(ctx, s.stream).Result()
	if err != nil {
		return redis.XInfoGroup{}, fmt.Errorf("queue: info groups on %q: %w", s.stream, err)
	}
	for _, g := range groups {
		if g.Name == s.group {
			return g, nil
		}
	}
	return redis.XInfoGroup{}, fmt.Errorf("queue: group %q not found on %q", s.group, s.stream)
}

// Pending summarizes entries delivered but not yet acknowledged (XPENDING).
func (s *Stream) Pending(ctx context.Context) (*redis.XPending, error) {
	p, err := s.client.XPending(ctx, s.stream, s.group).Result()
	if err != nil {
		return nil, fmt.Errorf("queue: pending on %q: %w", s.stream, err)
	}
	return p, nil
}

// --- Transport: dead-letter paging and deletion ---

// DeadLetterEntry is one entry of the dead-letter stream, as written by DeadLetter.
type DeadLetterEntry struct {
	ID        string
	MessageID string
	Type      string
	Reason    string
	FailedAt  string
}

// LastDeadLetterID returns the ID of the newest dead-letter entry, or "" when
// the dead-letter stream is empty.
func (s *Stream) LastDeadLetterID(ctx context.Context) (string, error) {
	messages, err := s.client.XRevRangeN(ctx, s.dlq, "+", "-", 1).Result()
	if err != nil {
		return "", fmt.Errorf("queue: newest DLQ entry in %q: %w", s.dlq, err)
	}
	if len(messages) == 0 {
		return "", nil
	}
	return messages[0].ID, nil
}

// DeadLetters returns up to count dead-letter entries, oldest first, with IDs
// after the exclusive cursor after ("" starts from the beginning) and up to
// and including until ("" means no upper bound).
func (s *Stream) DeadLetters(ctx context.Context, after, until string, count int64) ([]DeadLetterEntry, error) {
	start, end := "-", "+"
	if after != "" {
		start = "(" + after
	}
	if until != "" {
		end = until
	}
	messages, err := s.client.XRangeN(ctx, s.dlq, start, end, count).Result()
	if err != nil {
		return nil, fmt.Errorf("queue: range DLQ %q: %w", s.dlq, err)
	}
	entries := make([]DeadLetterEntry, 0, len(messages))
	for _, m := range messages {
		field := func(name string) string {
			v, _ := m.Values[name].(string)
			return v
		}
		entries = append(entries, DeadLetterEntry{
			ID: m.ID, MessageID: field("message_id"), Type: field("type"),
			Reason: field("reason"), FailedAt: field("failed_at"),
		})
	}
	return entries, nil
}

// DeleteDeadLetters removes the given entries from the dead-letter stream
// (XDEL) and returns how many existed.
func (s *Stream) DeleteDeadLetters(ctx context.Context, ids ...string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	n, err := s.client.XDel(ctx, s.dlq, ids...).Result()
	if err != nil {
		return 0, fmt.Errorf("queue: delete from DLQ %q: %w", s.dlq, err)
	}
	return n, nil
}

// --- Transport: consumer cleanup ---

// ConsumerPending returns 1 if the named consumer has at least one pending
// (delivered but unacknowledged) entry, otherwise 0.
func (s *Stream) ConsumerPending(ctx context.Context, consumer string) (int64, error) {
	entries, err := s.client.XPendingExt(ctx, &redis.XPendingExtArgs{
		Stream: s.stream, Group: s.group, Start: "-", End: "+", Count: 1, Consumer: consumer,
	}).Result()
	if err != nil {
		return 0, fmt.Errorf("queue: pending for consumer %q on %q: %w", consumer, s.stream, err)
	}
	return int64(len(entries)), nil
}

// DeleteConsumer removes a consumer from the group (XGROUP DELCONSUMER) and
// returns how many pending entries it had. Redis drops those entries, so
// callers must only delete consumers with nothing pending.
func (s *Stream) DeleteConsumer(ctx context.Context, consumer string) (int64, error) {
	n, err := s.client.XGroupDelConsumer(ctx, s.stream, s.group, consumer).Result()
	if err != nil {
		return 0, fmt.Errorf("queue: delete consumer %q on %q: %w", consumer, s.stream, err)
	}
	return n, nil
}
