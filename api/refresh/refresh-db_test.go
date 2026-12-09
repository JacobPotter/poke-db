package refresh

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/storage"
	"github.com/JacobPotter/pokeapi-go/structs"
	"github.com/stretchr/testify/suite"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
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
	respCache := cache.NewMemoryCache()
	ctx := context.Background()
	s.Require().NoError(respCache.Set(ctx, cache.SpeciesKey("1"), []byte(`{"stale":true}`), cache.SpeciesTTL))
	s.Require().NoError(respCache.Set(ctx, cache.TypesKey(1, 100), []byte(`{"stale":true}`), cache.TypesTTL))
	s.Require().NoError(respCache.Set(ctx, "unrelated:key", []byte("keep"), 0))
	r := RefreshDB{
		DB:      models.DB,
		Test:    true,
		API:     NewMockPokeAPIClient(),
		Store:   store,
		Fetcher: fetcher,
		Cache:   respCache,
	}
	s.Require().NoError(r.Run())
	s.Equal([]string{"unrelated:key"}, respCache.Keys(), "refresh must flush cached poke:* responses")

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

func (s *MockRefreshDbTestSuite) TestPerItemSyncsAreIdempotent() {
	r := RefreshDB{DB: models.DB, Test: true, API: NewMockPokeAPIClient()}
	s.Require().NoError(r.Run(), "seed dependencies before item syncs")

	for _, operation := range []struct {
		name string
		run  func() error
	}{
		{name: "pokemon", run: func() error { return r.SyncPokemon("bulbasaur") }},
		{name: "type", run: func() error { return r.SyncType("grass") }},
		{name: "evolution", run: func() error { return r.SyncEvolutionChain("1") }},
	} {
		s.Run(operation.name, func() {
			s.Require().NoError(operation.run())
			before := s.countRows(operation.name)
			s.Require().NoError(operation.run())
			s.Equal(before, s.countRows(operation.name), "repeated sync should update, not duplicate")
		})
	}
}

func (s *MockRefreshDbTestSuite) countRows(kind string) int64 {
	var model any
	switch kind {
	case "pokemon":
		model = &models.PokemonSpecies{}
	case "type":
		model = &models.MoveType{}
	case "evolution":
		model = &models.EvolutionChain{}
	}
	var count int64
	s.Require().NoError(models.DB.Model(model).Count(&count).Error)
	return count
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

// failingPokeAPIClient wraps MockPokeAPIClient and fails selected lookups,
// simulating transient PokeAPI errors during a refresh.
type failingPokeAPIClient struct {
	*MockPokeAPIClient
	fail map[string]bool // "<kind>:<name>", e.g. "species:ivysaur"
}

var errFetch = errors.New("simulated PokeAPI failure")

func (f failingPokeAPIClient) PokemonSpecies(name string) (structs.PokemonSpecies, error) {
	if f.fail["species:"+name] {
		return structs.PokemonSpecies{}, errFetch
	}
	return f.MockPokeAPIClient.PokemonSpecies(name)
}

func (f failingPokeAPIClient) Pokemon(name string) (structs.Pokemon, error) {
	if f.fail["pokemon:"+name] {
		return structs.Pokemon{}, errFetch
	}
	return f.MockPokeAPIClient.Pokemon(name)
}

func (f failingPokeAPIClient) Item(name string) (structs.Item, error) {
	if f.fail["item:"+name] {
		return structs.Item{}, errFetch
	}
	return f.MockPokeAPIClient.Item(name)
}

func (f failingPokeAPIClient) Location(name string) (structs.Location, error) {
	if f.fail["location:"+name] {
		return structs.Location{}, errFetch
	}
	return f.MockPokeAPIClient.Location(name)
}

func (f failingPokeAPIClient) Type(name string) (structs.Type, error) {
	if f.fail["type:"+name] {
		return structs.Type{}, errFetch
	}
	return f.MockPokeAPIClient.Type(name)
}

// TestRefreshDb_SkipsFailedFetches checks that one failed fetch skips only that
// record. Previously it left a nil (or zero-value) entry in the batch, and GORM
// rejected the whole insert: a single PokeAPI error dropped every species.
//
// It runs against a fresh, throwaway database so the expected counts are exact
// and the shared test database is untouched. Asset mirroring is skipped (Store is nil).
func (s *MockRefreshDbTestSuite) TestRefreshDb_SkipsFailedFetches() {
	db := s.isolatedDB()

	r := RefreshDB{
		DB:   db,
		Test: true,
		API: failingPokeAPIClient{MockPokeAPIClient: NewMockPokeAPIClient(), fail: map[string]bool{
			"species:ivysaur":        true, // whole species fails
			"pokemon:venusaur":       true, // species ok, its only variety fails
			"item:thunder-stone":     true,
			"location:viridian-city": true,
			"type:poison":            true, // bulbasaur's secondary type is missing
		}},
	}
	s.Require().NoError(r.Run())

	names := func(model any) []string {
		var out []string
		s.Require().NoError(db.Model(model).Order("name").Pluck("name", &out).Error)
		return out
	}

	s.Equal([]string{"bulbasaur", "charmander", "venusaur"}, names(&models.PokemonSpecies{}),
		"only the failed species should be missing")
	s.Equal([]string{"bulbasaur", "charmander"}, names(&models.Pokemon{}),
		"failed varieties must be skipped, not stored as empty rows")
	s.Equal([]string{"fire-stone"}, names(&models.Item{}))
	s.Equal([]string{"celadon-city"}, names(&models.Location{}))
	s.Equal([]string{"fire", "grass"}, names(&models.MoveType{}))

	var bulbasaur models.Pokemon
	s.Require().NoError(db.First(&bulbasaur, 1).Error)
	s.Require().NotNil(bulbasaur.PrimaryTypeId)
	s.Nil(bulbasaur.SecondaryTypeId, "a missing type should be stored as NULL, not 0")
}

// isolatedDB creates an empty, fully migrated database next to the test
// database (<DB_NAME>_refresh_isolated) and drops it when the test ends.
func (s *MockRefreshDbTestSuite) isolatedDB() *gorm.DB {
	name := os.Getenv("DB_NAME") + "_refresh_isolated"
	quoted := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	s.Require().NoError(models.DB.Exec("DROP DATABASE IF EXISTS " + quoted).Error)
	s.Require().NoError(models.DB.Exec("CREATE DATABASE " + quoted).Error)

	port := os.Getenv("DB_PORT")
	if port == "" {
		port = "5432"
	}
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=disable TimeZone=UTC",
		os.Getenv("DB_HOST"), os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD"), name, port)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	s.Require().NoError(err)
	s.Require().NoError(models.MigrateAll(db))

	s.T().Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		_ = models.DB.Exec("DROP DATABASE IF EXISTS " + quoted + " WITH (FORCE)").Error
	})
	return db
}
