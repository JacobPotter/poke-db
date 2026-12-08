package cache

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
)

// RedisCacheTestSuite runs against a real Redis server. It is skipped unless
// REDIS_ADDR is set (scripts/test-db.sh exports it for the test container).
type RedisCacheTestSuite struct {
	suite.Suite
	cache *RedisCache
}

func TestRedisCacheSuite(t *testing.T) {
	suite.Run(t, new(RedisCacheTestSuite))
}

const testPrefix = "test:redis-suite:"

func (s *RedisCacheTestSuite) SetupSuite() {
	if os.Getenv("REDIS_ADDR") == "" {
		s.T().Skip("REDIS_ADDR not set; skipping Redis integration tests")
	}
	c, err := NewRedisCacheFromEnv()
	s.Require().NoError(err)
	s.Require().NoError(c.Ping(context.Background()))
	s.cache = c
}

func (s *RedisCacheTestSuite) TearDownTest() {
	s.Require().NoError(s.cache.DeletePrefix(context.Background(), testPrefix))
}

func (s *RedisCacheTestSuite) TearDownSuite() {
	if s.cache != nil {
		s.NoError(s.cache.Close())
	}
}

func (s *RedisCacheTestSuite) TestSetGet() {
	ctx := context.Background()
	s.Require().NoError(s.cache.Set(ctx, testPrefix+"a", []byte(`{"id":1}`), time.Minute))
	got, err := s.cache.Get(ctx, testPrefix+"a")
	s.Require().NoError(err)
	s.Equal(`{"id":1}`, string(got))
}

func (s *RedisCacheTestSuite) TestGetMissing() {
	_, err := s.cache.Get(context.Background(), testPrefix+"missing")
	s.True(errors.Is(err, ErrMiss))
}

func (s *RedisCacheTestSuite) TestTTLExpires() {
	ctx := context.Background()
	s.Require().NoError(s.cache.Set(ctx, testPrefix+"short", []byte("x"), 50*time.Millisecond))
	time.Sleep(150 * time.Millisecond)
	_, err := s.cache.Get(ctx, testPrefix+"short")
	s.True(errors.Is(err, ErrMiss))
}

func (s *RedisCacheTestSuite) TestDeletePrefix() {
	ctx := context.Background()
	// More keys than one SCAN batch, to exercise batching.
	for i := range scanBatch + 10 {
		s.Require().NoError(s.cache.Set(ctx, fmt.Sprintf("%sdel:%d", testPrefix, i), []byte("x"), time.Minute))
	}
	s.Require().NoError(s.cache.Set(ctx, testPrefix+"keep", []byte("y"), time.Minute))

	s.Require().NoError(s.cache.DeletePrefix(ctx, testPrefix+"del:"))

	_, err := s.cache.Get(ctx, testPrefix+"del:0")
	s.True(errors.Is(err, ErrMiss))
	got, err := s.cache.Get(ctx, testPrefix+"keep")
	s.Require().NoError(err)
	s.Equal("y", string(got))
}

func (s *RedisCacheTestSuite) TestDelete() {
	ctx := context.Background()
	s.Require().NoError(s.cache.Set(ctx, testPrefix+"a", []byte("1"), time.Minute))
	s.Require().NoError(s.cache.Set(ctx, testPrefix+"b", []byte("2"), time.Minute))

	s.Require().NoError(s.cache.Delete(ctx, testPrefix+"a", testPrefix+"missing"))
	s.Require().NoError(s.cache.Delete(ctx))

	_, err := s.cache.Get(ctx, testPrefix+"a")
	s.True(errors.Is(err, ErrMiss))
	got, err := s.cache.Get(ctx, testPrefix+"b")
	s.Require().NoError(err)
	s.Equal("2", string(got))
}
