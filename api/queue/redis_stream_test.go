package queue

import (
	"context"
	"os"
	"testing"

	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/tasks"
	"github.com/google/uuid"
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
	st, err := NewStream(cache.ConfigFromEnv(), WithStreamName(name), WithGroupName("test-group"))
	s.Require().NoError(err)
	s.stream = st // set first so TearDownTest closes the client if Ping fails
	s.Require().NoError(st.Ping(context.Background()))
}

func (s *RedisStreamTestSuite) TearDownTest() {
	if s.stream == nil {
		return
	}
	s.NoError(s.stream.client.Del(context.Background(), s.stream.StreamName()).Err())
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
