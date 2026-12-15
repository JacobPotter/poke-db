package queue

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/tasks"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

func TestDefaultNamesMatchTasksPackage(t *testing.T) {
	// NewStream does not contact the server, so this needs no Redis.
	st, err := NewStream(cache.Config{Addr: "localhost:0"})
	require.NoError(t, err)
	defer st.Close()
	require.Equal(t, tasks.StreamName, st.StreamName())
	require.Equal(t, tasks.GroupName, st.GroupName())
}

func TestNewStreamRequiresAddr(t *testing.T) {
	_, err := NewStream(cache.Config{})
	require.Error(t, err)
}

func TestDefaultMaxLen(t *testing.T) {
	st, err := NewStream(cache.Config{Addr: "localhost:0"})
	require.NoError(t, err)
	defer st.Close()
	require.Equal(t, DefaultMaxLen, st.maxLen)
}

// RedisStreamTestSuite runs against a real Redis server. It is skipped unless
// REDIS_ADDR is set (scripts/test-db.sh exports it for the test container).
// Each test uses its own stream so tests do not interfere with each other.
type RedisStreamTestSuite struct {
	suite.Suite
	stream *Stream
}

func TestRedisStreamSuite(t *testing.T) {
	suite.Run(t, new(RedisStreamTestSuite))
}

func (s *RedisStreamTestSuite) SetupTest() {
	if os.Getenv("REDIS_ADDR") == "" {
		s.T().Skip("REDIS_ADDR not set; skipping Redis stream integration tests")
	}
	name := "test:queue:" + uuid.NewString()
	st, err := NewStream(cache.ConfigFromEnv(), WithStreamName(name), WithGroupName("test-group"), WithDLQName(name+":dlq"))
	s.Require().NoError(err)
	s.stream = st // set first so TearDownTest closes the client if Ping fails
	s.Require().NoError(st.Ping(context.Background()))
}

func (s *RedisStreamTestSuite) TearDownTest() {
	if s.stream == nil {
		return
	}
	s.NoError(s.stream.client.Del(context.Background(), s.stream.StreamName(), s.stream.DLQName()).Err())
	s.NoError(s.stream.Close())
}

func (s *RedisStreamTestSuite) TestEnsureGroupIsIdempotent() {
	ctx := context.Background()
	s.Require().NoError(s.stream.EnsureGroup(ctx))
	s.Require().NoError(s.stream.EnsureGroup(ctx))

	g, err := s.stream.GroupInfo(ctx)
	s.Require().NoError(err)
	s.Equal("test-group", g.Name)
}

func (s *RedisStreamTestSuite) TestGroupInfoMissingGroup() {
	ctx := context.Background()
	// Create the stream with a different group, so XINFO GROUPS succeeds.
	other, err := NewStream(cache.ConfigFromEnv(),
		WithStreamName(s.stream.StreamName()), WithGroupName("other-group"))
	s.Require().NoError(err)
	defer other.Close()
	s.Require().NoError(other.EnsureGroup(ctx))

	_, err = s.stream.GroupInfo(ctx)
	s.ErrorContains(err, "not found")
}

func (s *RedisStreamTestSuite) TestPublishStoresDecodableMessage() {
	ctx := context.Background()
	want := tasks.SyncPokemonTask{PokemonID: 1, Name: "bulbasaur"}
	m, err := tasks.NewMessage(want)
	s.Require().NoError(err)

	id, err := s.stream.Publish(ctx, m)
	s.Require().NoError(err)
	s.NotEmpty(id)

	n, err := s.stream.Len(ctx)
	s.Require().NoError(err)
	s.EqualValues(1, n)

	entries, err := s.stream.client.XRange(ctx, s.stream.StreamName(), "-", "+").Result()
	s.Require().NoError(err)
	s.Require().Len(entries, 1)
	s.Equal(id, entries[0].ID)
	s.Equal(string(tasks.TypeSyncPokemon), entries[0].Values["type"])

	got, err := tasks.MessageFromStreamFields(entries[0].Values)
	s.Require().NoError(err)
	s.Equal(m.ID, got.ID)
	decoded, err := tasks.Decode[tasks.SyncPokemonTask](got)
	s.Require().NoError(err)
	s.Equal(want, decoded)
}

func (s *RedisStreamTestSuite) TestPublishRejectsInvalidMessage() {
	ctx := context.Background()
	m, err := tasks.NewMessage(tasks.SyncEvolutionTask{ChainID: 1})
	s.Require().NoError(err)
	m.ID = ""

	_, err = s.stream.Publish(ctx, m)
	s.Require().Error(err)

	n, err := s.stream.Len(ctx)
	s.Require().NoError(err)
	s.EqualValues(0, n)
}

func (s *RedisStreamTestSuite) TestPendingIsZeroForNewGroup() {
	ctx := context.Background()
	s.Require().NoError(s.stream.EnsureGroup(ctx))

	p, err := s.stream.Pending(ctx)
	s.Require().NoError(err)
	s.EqualValues(0, p.Count)
}

func (s *RedisStreamTestSuite) TestGroupCreatedAfterPublishSeesEarlierTasks() {
	ctx := context.Background()
	m, err := tasks.NewMessage(tasks.GenerateVectorTask{PokemonID: 3, Model: "m"})
	s.Require().NoError(err)
	_, err = s.stream.Publish(ctx, m)
	s.Require().NoError(err)

	s.Require().NoError(s.stream.EnsureGroup(ctx))
	g, err := s.stream.GroupInfo(ctx)
	s.Require().NoError(err)
	s.EqualValues(1, g.Lag, "group starts at the beginning of the stream")
}

func (s *RedisStreamTestSuite) TestPublishBatch1000Messages() {
	ctx := context.Background()
	messages := make([]tasks.Message, 1000)
	for i := range messages {
		message, err := tasks.NewMessage(tasks.SyncPokemonTask{Name: "pokemon"})
		s.Require().NoError(err)
		messages[i] = message
	}
	start := time.Now()
	ids, err := s.stream.PublishBatch(ctx, messages)
	s.Require().NoError(err)
	s.Require().Len(ids, len(messages))
	s.Less(time.Since(start), 2*time.Second)
	n, err := s.stream.Len(ctx)
	s.Require().NoError(err)
	s.EqualValues(len(messages), n)
}

func (s *RedisStreamTestSuite) TestJobCountersAndDuplicateCompletion() {
	ctx := context.Background()
	jobID := uuid.NewString()
	defer s.stream.client.Del(ctx, jobKey(jobID))
	s.Require().NoError(s.stream.EnsureGroup(ctx))
	messages := make([]tasks.Message, 2)
	for i := range messages {
		message, err := tasks.NewMessage(tasks.SyncItemTask{Name: "fire-stone"})
		s.Require().NoError(err)
		message.JobID = jobID
		messages[i] = message
	}
	_, err := s.stream.PublishBatch(ctx, messages)
	s.Require().NoError(err)

	status, err := s.stream.JobStatus(ctx, jobID)
	s.Require().NoError(err)
	s.EqualValues(2, status.Total)
	s.EqualValues(2, status.Pending)

	deliveries, err := s.stream.Read(ctx, "job-consumer", 2, 50*time.Millisecond)
	s.Require().NoError(err)
	s.Require().Len(deliveries, 2)
	remaining, err := s.stream.Complete(ctx, deliveries[0], false)
	s.Require().NoError(err)
	s.EqualValues(1, remaining)
	remaining, err = s.stream.Complete(ctx, deliveries[0], false)
	s.Require().NoError(err)
	s.EqualValues(-1, remaining, "duplicate completion must not decrement job counters")
	remaining, err = s.stream.Complete(ctx, deliveries[1], true)
	s.Require().NoError(err)
	s.Zero(remaining)

	status, err = s.stream.JobStatus(ctx, jobID)
	s.Require().NoError(err)
	s.EqualValues(2, status.Total)
	s.Zero(status.Pending)
	s.EqualValues(1, status.Succeeded)
	s.EqualValues(1, status.Failed)
}

func (s *RedisStreamTestSuite) TestReadMalformedEntryAckAndDeadLetter() {
	ctx := context.Background()
	s.Require().NoError(s.stream.EnsureGroup(ctx))
	m, err := tasks.NewMessage(tasks.SyncPokemonTask{Name: "pikachu"})
	s.Require().NoError(err)
	_, err = s.stream.Publish(ctx, m)
	s.Require().NoError(err)
	_, err = s.stream.client.XAdd(ctx, &redis.XAddArgs{
		Stream: s.stream.StreamName(), Values: map[string]any{"message": "not-json", "type": "sync_pokemon"},
	}).Result()
	s.Require().NoError(err)

	deliveries, err := s.stream.Read(ctx, "consumer-a", 10, 50*time.Millisecond)
	s.Require().NoError(err)
	s.Require().Len(deliveries, 2)
	s.NoError(deliveries[0].Err)
	s.Error(deliveries[1].Err)

	_, err = s.stream.DeadLetter(ctx, deliveries[1], deliveries[1].Err.Error())
	s.Require().NoError(err)
	dlqLength, err := s.stream.client.XLen(ctx, s.stream.DLQName()).Result()
	s.Require().NoError(err)
	s.Positive(dlqLength)
	s.NoError(s.stream.Ack(ctx, deliveries[0].ID, deliveries[1].ID))
	pending, err := s.stream.Pending(ctx)
	s.Require().NoError(err)
	s.Zero(pending.Count)
}

func (s *RedisStreamTestSuite) TestAutoClaimAndPendingDetails() {
	ctx := context.Background()
	s.Require().NoError(s.stream.EnsureGroup(ctx))
	m, err := tasks.NewMessage(tasks.SyncEvolutionTask{ChainID: 1})
	s.Require().NoError(err)
	_, err = s.stream.Publish(ctx, m)
	s.Require().NoError(err)
	initial, err := s.stream.Read(ctx, "consumer-a", 1, 50*time.Millisecond)
	s.Require().NoError(err)
	s.Require().Len(initial, 1)

	entries, err := s.stream.PendingEntries(ctx, "", "", 10)
	s.Require().NoError(err)
	s.Require().Len(entries, 1)
	s.Equal(initial[0].ID, entries[0].ID)

	time.Sleep(10 * time.Millisecond)
	claimed, _, err := s.stream.AutoClaim(ctx, "consumer-b", time.Millisecond, "0-0", 10)
	s.Require().NoError(err)
	s.Require().Len(claimed, 1)
	s.Equal(initial[0].ID, claimed[0].ID)

	consumers, err := s.stream.Consumers(ctx)
	s.Require().NoError(err)
	s.Len(consumers, 2)
	s.NoError(s.stream.Ack(ctx, claimed[0].ID))
}

func (s *RedisStreamTestSuite) TestDeadLettersPageAndDelete() {
	ctx := context.Background()
	last, err := s.stream.LastDeadLetterID(ctx)
	s.Require().NoError(err)
	s.Empty(last, "empty DLQ")

	var ids []string
	for i := range 5 {
		m, err := tasks.NewMessage(tasks.SyncPokemonTask{Name: "pikachu"})
		s.Require().NoError(err)
		id, err := s.stream.DeadLetter(ctx, Delivery{ID: "0-" + strconv.Itoa(i+1), Message: m}, "boom")
		s.Require().NoError(err)
		ids = append(ids, id)
	}
	last, err = s.stream.LastDeadLetterID(ctx)
	s.Require().NoError(err)
	s.Equal(ids[4], last)

	page, err := s.stream.DeadLetters(ctx, "", "", 2)
	s.Require().NoError(err)
	s.Require().Len(page, 2)
	s.Equal(ids[0], page[0].ID)
	s.Equal("sync_pokemon", page[0].Type)
	s.Equal("boom", page[0].Reason)
	s.NotEmpty(page[0].MessageID)
	s.NotEmpty(page[0].FailedAt)

	// The cursor is exclusive and until is inclusive.
	page, err = s.stream.DeadLetters(ctx, ids[1], ids[3], 10)
	s.Require().NoError(err)
	s.Equal([]string{ids[2], ids[3]}, []string{page[0].ID, page[1].ID})

	n, err := s.stream.DeleteDeadLetters(ctx, ids[0], ids[1], "999999-0")
	s.Require().NoError(err)
	s.EqualValues(2, n, "a missing ID is not counted")
	stats, err := s.stream.client.XLen(ctx, s.stream.DLQName()).Result()
	s.Require().NoError(err)
	s.EqualValues(3, stats)

	n, err = s.stream.DeleteDeadLetters(ctx)
	s.Require().NoError(err)
	s.Zero(n)
}

func TestDLQNameDefault(t *testing.T) {
	st, err := NewStream(cache.Config{Addr: "localhost:0"})
	require.NoError(t, err)
	defer st.Close()
	require.Equal(t, tasks.DLQStreamName, st.DLQName())
}

func (s *RedisStreamTestSuite) TestDeleteConsumer() {
	ctx := context.Background()
	s.Require().NoError(s.stream.EnsureGroup(ctx))
	for _, name := range []string{"keep", "drop"} {
		s.Require().NoError(s.stream.client.XGroupCreateConsumer(ctx, s.stream.StreamName(), s.stream.GroupName(), name).Err())
	}
	n, err := s.stream.DeleteConsumer(ctx, "drop")
	s.Require().NoError(err)
	s.Zero(n)
	consumers, err := s.stream.Consumers(ctx)
	s.Require().NoError(err)
	s.Require().Len(consumers, 1)
	s.Equal("keep", consumers[0].Name)

	n, err = s.stream.DeleteConsumer(ctx, "missing")
	s.Require().NoError(err)
	s.Zero(n)
}

func (s *RedisStreamTestSuite) TestConsumerPending() {
	ctx := context.Background()
	s.Require().NoError(s.stream.EnsureGroup(ctx))
	n, err := s.stream.ConsumerPending(ctx, "consumer-a")
	s.Require().NoError(err)
	s.Zero(n, "unknown consumer")

	for range 2 {
		m, err := tasks.NewMessage(tasks.SyncPokemonTask{Name: "pikachu"})
		s.Require().NoError(err)
		_, err = s.stream.Publish(ctx, m)
		s.Require().NoError(err)
	}
	deliveries, err := s.stream.Read(ctx, "consumer-a", 2, 50*time.Millisecond)
	s.Require().NoError(err)
	s.Require().Len(deliveries, 2)
	n, err = s.stream.ConsumerPending(ctx, "consumer-a")
	s.Require().NoError(err)
	s.EqualValues(1, n, "capped at 1")
	n, err = s.stream.ConsumerPending(ctx, "consumer-b")
	s.Require().NoError(err)
	s.Zero(n, "other consumers are not counted")

	s.Require().NoError(s.stream.Ack(ctx, deliveries[0].ID, deliveries[1].ID))
	n, err = s.stream.ConsumerPending(ctx, "consumer-a")
	s.Require().NoError(err)
	s.Zero(n)
}

func TestSkipTracing(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		cmd  redis.Cmder
		skip bool
	}{
		{redis.NewXStreamSliceCmd(ctx, "XREADGROUP", "GROUP", "g", "c", "STREAMS", "s", ">"), true},
		{redis.NewStatusCmd(ctx, "ping"), true},
		{redis.NewStatusCmd(ctx, "PING"), true},
		{redis.NewStatusCmd(ctx, "auth", "secret"), true},
		{redis.NewStringCmd(ctx, "xadd", "s", "*", "k", "v"), false},
		{redis.NewIntCmd(ctx, "xack", "s", "g", "1-0"), false},
	} {
		require.Equal(t, tc.skip, skipTracing(tc.cmd), tc.cmd.Name())
	}
}
