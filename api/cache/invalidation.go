package cache

import (
	"context"
	"strconv"
)

// Invalidator removes cached API responses after the underlying data changes.
// Its methods do nothing when Cache is nil.
type Invalidator struct {
	Cache Cache
}

// InvalidatePokemon removes the cached GET /api/v1/pokemon/:id response for id.
func (i Invalidator) InvalidatePokemon(ctx context.Context, id int) error {
	if i.Cache == nil {
		return nil
	}
	return i.Cache.Delete(ctx, SpeciesKey(strconv.Itoa(id)))
}

// InvalidateAll removes every cached API response (all keys under Prefix).
func (i Invalidator) InvalidateAll(ctx context.Context) error {
	if i.Cache == nil {
		return nil
	}
	return i.Cache.DeletePrefix(ctx, Prefix)
}
