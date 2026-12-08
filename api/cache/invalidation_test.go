package cache

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInvalidator(t *testing.T) {
	ctx := context.Background()
	c := NewMemoryCache()
	seed := func() {
		require.NoError(t, c.Set(ctx, SpeciesKey("25"), []byte("pikachu"), time.Minute))
		require.NoError(t, c.Set(ctx, SpeciesKey("1"), []byte("bulbasaur"), time.Minute))
		require.NoError(t, c.Set(ctx, TypesKey(1, 100), []byte("types"), time.Minute))
		require.NoError(t, c.Set(ctx, "other:key", []byte("keep"), time.Minute))
	}
	inv := Invalidator{Cache: c}

	seed()
	require.NoError(t, inv.InvalidatePokemon(ctx, 25))
	assert.ElementsMatch(t, []string{SpeciesKey("1"), TypesKey(1, 100), "other:key"}, c.Keys())

	seed()
	require.NoError(t, inv.InvalidateAll(ctx))
	assert.Equal(t, []string{"other:key"}, c.Keys())
}

func TestInvalidator_NilCache(t *testing.T) {
	ctx := context.Background()
	var inv Invalidator
	assert.NoError(t, inv.InvalidatePokemon(ctx, 1))
	assert.NoError(t, inv.InvalidateAll(ctx))
}

func TestMemoryCache_Delete(t *testing.T) {
	ctx := context.Background()
	c := NewMemoryCache()
	require.NoError(t, c.Set(ctx, "poke:a", []byte("1"), time.Minute))
	require.NoError(t, c.Set(ctx, "poke:b", []byte("2"), time.Minute))
	require.NoError(t, c.Delete(ctx, "poke:a", "poke:missing"))
	assert.Equal(t, []string{"poke:b"}, c.Keys())
	require.NoError(t, c.Delete(ctx))
}
