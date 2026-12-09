// Package queue wraps a Redis Stream and its consumer group for publishing
// ingestion tasks and inspecting the stream (see package tasks). Consuming
// (XREADGROUP, acks, redelivery) is not implemented yet.
package queue

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/tasks"
	"github.com/redis/go-redis/v9"
)

// Stream publishes to one Redis Stream and inspects its consumer group.
type Stream struct {
	client *redis.Client
	stream string
	group  string
	maxLen int64
}

// Option customizes a Stream.
type Option func(*Stream)

// WithStreamName overrides tasks.StreamName (tests use a per-test stream).
func WithStreamName(name string) Option { return func(s *Stream) { s.stream = name } }

// WithGroupName overrides tasks.GroupName.
func WithGroupName(name string) Option { return func(s *Stream) { s.group = name } }

// WithMaxLen trims the stream to approximately n entries on each Publish.
// 0 (the default) keeps every entry.
func WithMaxLen(n int64) Option { return func(s *Stream) { s.maxLen = n } }

// NewStream creates a Stream connected lazily to cfg.Addr. It does not contact
// the server; call Ping or EnsureGroup to do so.
func NewStream(cfg cache.Config, opts ...Option) (*Stream, error) {
	if cfg.Addr == "" {
		return nil, errors.New("queue: redis address is empty")
	}
	s := &Stream{stream: tasks.StreamName, group: tasks.GroupName}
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
	return s, nil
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

// Ping checks that the Redis server is reachable.
func (s *Stream) Ping(ctx context.Context) error {
	if err := s.client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("queue: ping redis: %w", err)
	}
	return nil
}

// Close closes the connection pool.
func (s *Stream) Close() error { return s.client.Close() }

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
	if err := m.Validate(); err != nil {
		return "", err
	}
	fields, err := m.StreamFields()
	if err != nil {
		return "", err
	}
	args := &redis.XAddArgs{Stream: s.stream, Values: fields}
	if s.maxLen > 0 {
		args.MaxLen = s.maxLen
		args.Approx = true
	}
	id, err := s.client.XAdd(ctx, args).Result()
	if err != nil {
		return "", fmt.Errorf("queue: publish to %q: %w", s.stream, err)
	}
	return id, nil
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
