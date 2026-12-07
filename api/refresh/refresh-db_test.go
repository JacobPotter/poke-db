package refresh

import (
	"context"
	"sync"
	"testing"

	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/storage"
	"github.com/stretchr/testify/suite"
)

// fakeAssetFetcher serves a fixed body for every URL except those in missing,
// and records every requested URL.
type fakeAssetFetcher struct {
	mu      sync.Mutex
	calls   []string
	missing map[string]bool
}

func (f *fakeAssetFetcher) Fetch(_ context.Context, url string) ([]byte, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, url)
	if f.missing[url] {
		return nil, "", ErrAssetNotFound
	}
	return []byte("asset:" + url), "application/octet-stream", nil
}

func (f *fakeAssetFetcher) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

// MockRefreshDbTestSuite runs the refresh against a PostgreSQL database and a
// MockPokeAPIClient. No internet connection is required.
type MockRefreshDbTestSuite struct {
	suite.Suite
}

func (s *MockRefreshDbTestSuite) SetupSuite() {
	models.ConnectDatabase()
	s.Require().NoError(models.MigrateAll(models.DB), "migrating all models including evolution graph")
}

func TestMockRefreshDBSuite(t *testing.T) {
	suite.Run(t, new(MockRefreshDbTestSuite))
}

func (s *MockRefreshDbTestSuite) TestRefreshDb() {
	s.resetMockPokemonAssets()

	store := storage.NewMemoryStore()
	fetcher := &fakeAssetFetcher{missing: map[string]bool{officialArtworkURL(4): true}}
	r := RefreshDB{
		DB:      models.DB,
		Test:    true,
		API:     NewMockPokeAPIClient(),
		Store:   store,
		Fetcher: fetcher,
	}
	s.Require().NoError(r.Run())

	var items []models.Item
	s.Require().NoError(models.DB.Find(&items).Error, "finding items")
	s.NotEmpty(items)

	var regions []models.Region
	s.Require().NoError(models.DB.Preload("Locations").Find(&regions).Error, "finding regions")
	s.Require().NotEmpty(regions)
	s.NotEmpty(regions[0].Locations)

	var species []models.PokemonSpecies
	s.Require().NoError(models.DB.Preload("Varieties").Find(&species).Error, "finding species")
	s.NotEmpty(species)

	var moves []models.Move
	s.Require().NoError(models.DB.Preload("LearnedByPokemon").Preload("MoveType").Find(&moves).Error, "finding moves")
	s.NotEmpty(moves)

	var triggers []models.EvolutionTrigger
	s.Require().NoError(models.DB.Find(&triggers).Error, "finding evolution triggers")
	s.NotEmpty(triggers)

	var chains []models.EvolutionChain
	s.Require().NoError(models.DB.Find(&chains).Error, "finding evolution chains")
	s.NotEmpty(chains)

	s.assertAssetsMirrored(store)

	var charmander models.Pokemon
	s.Require().NoError(models.DB.First(&charmander, 4).Error)
	s.Empty(charmander.ArtworkUrl, "artwork missing upstream should be cleared, not left pointing upstream")

	// A second full refresh restores upstream URLs; mirroring must reuse the
	// stored objects instead of downloading again, and must not retry assets
	// already known to be missing upstream.
	fetched := fetcher.callCount()
	s.Require().NoError(r.Run())
	s.Equal(fetched, fetcher.callCount(), "second run should not download anything")
	s.assertAssetsMirrored(store)
}

func (s *MockRefreshDbTestSuite) assertAssetsMirrored(store *storage.MemoryStore) {
	ctx := context.Background()

	var bulbasaur models.Pokemon
	s.Require().NoError(models.DB.First(&bulbasaur, 1).Error)
	s.Equal(storage.PublicURL(storage.PokemonSpriteKey(1)), bulbasaur.SpriteUrl)
	s.Equal(storage.PublicURL(storage.PokemonArtworkKey(1)), bulbasaur.ArtworkUrl)
	s.Equal(storage.PublicURL(storage.PokemonCryKey(1)), bulbasaur.Cry)

	var grass models.MoveType
	s.Require().NoError(models.DB.First(&grass, 12).Error)
	s.Equal(storage.PublicURL(storage.TypeIconKey(12)), grass.ImgUrl)

	var item models.Item
	s.Require().NoError(models.DB.First(&item, 1).Error)
	s.Equal(storage.PublicURL(storage.ItemSpriteKey(1)), item.SpriteUrl)

	for _, key := range []string{
		storage.PokemonSpriteKey(1),
		storage.PokemonArtworkKey(1),
		storage.PokemonCryKey(1),
		storage.TypeIconKey(12),
		storage.ItemSpriteKey(1),
	} {
		ok, err := store.Exists(ctx, key)
		s.Require().NoError(err)
		s.True(ok, "expected object %s", key)
	}

	rc, info, err := store.Get(ctx, storage.PokemonCryKey(1))
	s.Require().NoError(err)
	rc.Close()
	s.Equal("audio/ogg", info.ContentType)

	for _, table := range []struct {
		model  any
		column string
	}{
		{&models.Pokemon{}, "sprite_url"},
		{&models.Pokemon{}, "artwork_url"},
		{&models.Pokemon{}, "cry"},
		{&models.MoveType{}, "img_url"},
		{&models.Item{}, "sprite_url"},
	} {
		var upstream int64
		s.Require().NoError(models.DB.Model(table.model).Where(table.column + " LIKE 'http%'").Count(&upstream).Error)
		s.Zero(upstream, "%s still has upstream URLs", table.column)
	}
}

// resetMockPokemonAssets restores upstream asset URLs on the mock Pokémon rows.
// The test database persists between runs, and refreshPokemon does not overwrite
// existing pokemon rows (GORM upserts has-many associations with DO NOTHING), so
// without this a previous run's rewritten URLs would be left in place.
func (s *MockRefreshDbTestSuite) resetMockPokemonAssets() {
	for _, p := range mockPokemon() {
		s.Require().NoError(models.DB.Model(&models.Pokemon{}).Where("id = ?", p.ID).Updates(map[string]any{
			"sprite_url":  p.Sprites.FrontDefault,
			"cry":         p.Cries.Latest,
			"artwork_url": nil,
		}).Error)
	}
}
