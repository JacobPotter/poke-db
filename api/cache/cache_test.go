package cache

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKeys(t *testing.T) {
	assert.Equal(t, "poke:species:25", SpeciesKey("25"))
	assert.Equal(t, "poke:types:matrix", TypesKey(1, 100))
	assert.Equal(t, "poke:types:matrix:2:10", TypesKey(2, 10))
	assert.Equal(t, "poke:evolution:10", EvolutionKey("10"))
	assert.Equal(t, "poke:evolution:chain:10", EvolutionLinkKey("10"))
}

func TestMemoryCache(t *testing.T) {
	ctx := context.Background()
	c := NewMemoryCache()

	_, err := c.Get(ctx, "poke:a")
	assert.True(t, errors.Is(err, ErrMiss))

	require.NoError(t, c.Set(ctx, "poke:a", []byte("1"), time.Minute))
	require.NoError(t, c.Set(ctx, "other:b", []byte("2"), time.Minute))
	got, err := c.Get(ctx, "poke:a")
	require.NoError(t, err)
	assert.Equal(t, "1", string(got))

	require.NoError(t, c.Set(ctx, "poke:short", []byte("x"), time.Nanosecond))
	time.Sleep(time.Millisecond)
	_, err = c.Get(ctx, "poke:short")
	assert.True(t, errors.Is(err, ErrMiss))

	require.NoError(t, c.DeletePrefix(ctx, Prefix))
	assert.Equal(t, []string{"other:b"}, c.Keys())
}

func TestConfigFromEnv(t *testing.T) {
	t.Setenv("REDIS_ADDR", "redis:6379")
	t.Setenv("REDIS_DB", "2")
	t.Setenv("REDIS_POOL_SIZE", "20")
	t.Setenv("REDIS_MIN_IDLE_CONNS", "")
	t.Setenv("REDIS_TIMEOUT", "1s")
	cfg := ConfigFromEnv()
	assert.Equal(t, "redis:6379", cfg.Addr)
	assert.Equal(t, 2, cfg.DB)
	assert.Equal(t, 20, cfg.PoolSize)
	assert.Equal(t, defaultMinIdleConns, cfg.MinIdleConns)
	assert.Equal(t, time.Second, cfg.Timeout)

	t.Setenv("REDIS_ADDR", "")
	c, err := NewRedisCacheFromEnv()
	require.NoError(t, err)
	assert.Nil(t, c)
}
