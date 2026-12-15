package refresh

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/storage"
	"github.com/JacobPotter/pokeapi-go/structs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type fakeAssetFetcher struct {
	missing map[string]bool
	mu      sync.Mutex
	calls   []string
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

func TestSyncEntitiesAreIdempotentAndAssetsAreTaskDriven(t *testing.T) {
	db := isolatedDB(t)
	store := storage.NewMemoryStore()
	fetcher := &fakeAssetFetcher{missing: map[string]bool{officialArtworkURL(4): true}}
	r := RefreshDB{DB: db, API: NewMockPokeAPIClient(), Store: store, Fetcher: fetcher}

	require.NoError(t, syncAllEntities(t, r))
	before := rowCounts(t, db)
	require.NoError(t, syncAllEntities(t, r))
	require.Equal(t, before, rowCounts(t, db), "repeated per-entity syncs must upsert rather than duplicate")

	assetTasks, err := r.AssetTasks()
	require.NoError(t, err)
	require.NotEmpty(t, assetTasks)
	for _, asset := range assetTasks {
		require.NoError(t, r.MirrorAssetTask(context.Background(), asset))
	}
	assetTasks, err = r.AssetTasks()
	require.NoError(t, err)
	require.Empty(t, assetTasks, "mirrored and known-missing URLs should not be redispatched")

	var bulbasaur models.Pokemon
	require.NoError(t, db.First(&bulbasaur, 1).Error)
	require.Equal(t, storage.PublicURL(storage.PokemonSpriteKey(1)), bulbasaur.SpriteUrl)
	var charmander models.Pokemon
	require.NoError(t, db.First(&charmander, 4).Error)
	require.Empty(t, charmander.ArtworkUrl, "missing upstream artwork should be cleared")
	var item models.Item
	require.NoError(t, db.First(&item, 1).Error)
	require.Equal(t, storage.PublicURL(storage.ItemSpriteKey(1)), item.SpriteUrl)
	var moveType models.MoveType
	require.NoError(t, db.First(&moveType, 12).Error)
	require.Equal(t, storage.PublicURL(storage.TypeIconKey(12)), moveType.ImgUrl)
	for _, key := range []string{storage.PokemonSpriteKey(1), storage.ItemSpriteKey(1), storage.TypeIconKey(12)} {
		exists, err := store.Exists(context.Background(), key)
		require.NoError(t, err)
		require.True(t, exists, "expected mirrored asset %s", key)
	}
}

func TestPerEntityFetchFailuresDoNotDropOtherRecords(t *testing.T) {
	db := isolatedDB(t)
	api := failingPokeAPIClient{
		MockPokeAPIClient: NewMockPokeAPIClient(),
		fail: map[string]bool{
			"item:thunder-stone": true,
			"species:ivysaur":    true,
			"pokemon:venusaur":   true,
		},
	}
	r := RefreshDB{DB: db, API: api}
	require.NoError(t, syncTypes(t, r))

	require.NoError(t, r.SyncItem("fire-stone"))
	require.ErrorIs(t, r.SyncItem("thunder-stone"), errFetch)
	require.NoError(t, r.SyncPokemon("bulbasaur"))
	require.ErrorIs(t, r.SyncPokemon("ivysaur"), errFetch)
	require.ErrorIs(t, r.SyncPokemon("venusaur"), errFetch)
	require.NoError(t, r.SyncPokemon("charmander"))

	require.Equal(t, []string{"fire-stone"}, names(t, db, &models.Item{}))
	require.Equal(t, []string{"bulbasaur", "charmander"}, names(t, db, &models.PokemonSpecies{}))
	require.Equal(t, []string{"bulbasaur", "charmander"}, names(t, db, &models.Pokemon{}))
}

func TestSyncPokemonReturnsDependencyErrorWhenTypeIsMissing(t *testing.T) {
	r := RefreshDB{DB: isolatedDB(t), API: NewMockPokeAPIClient()}
	err := r.SyncPokemon("bulbasaur")
	require.ErrorIs(t, err, ErrDependencyMissing)
}

func TestSyncPokemonStoresSpeciesAndVarietyDetails(t *testing.T) {
	db := isolatedDB(t)
	mock := NewMockPokeAPIClient()
	r := RefreshDB{DB: db, API: mock}
	require.NoError(t, syncTypes(t, r))
	require.NoError(t, r.SyncPokemon("bulbasaur"))

	var species models.PokemonSpecies
	require.NoError(t, db.Preload("Varieties.Abilities", func(db *gorm.DB) *gorm.DB {
		return db.Order("slot")
	}).First(&species, 1).Error)
	require.Equal(t, "Seed Pokémon", species.Genus)
	require.Equal(t, "generation-i", species.Generation)
	require.Equal(t, "grassland", species.Habitat)
	require.Len(t, species.FlavorTexts, 2)
	require.Len(t, species.Varieties, 1)
	bulbasaur := species.Varieties[0]
	require.Equal(t, models.BaseStats{HP: 45, Attack: 49, Defense: 49, SpecialAttack: 65, SpecialDefense: 65, Speed: 45}, bulbasaur.BaseStats)
	require.Equal(t, []models.PokemonAbility{
		{PokemonID: 1, Slot: 1, Name: "overgrow"},
		{PokemonID: 1, Slot: 3, Name: "chlorophyll", IsHidden: true},
	}, bulbasaur.Abilities)

	// A re-sync replaces abilities instead of keeping ones PokeAPI dropped.
	for i := range mock.pokemon {
		if mock.pokemon[i].Name == "bulbasaur" {
			mock.pokemon[i].Abilities = mock.pokemon[i].Abilities[:1]
			mock.pokemon[i].Stats[0].BaseStat = 50
		}
	}
	require.NoError(t, r.SyncPokemon("bulbasaur"))
	var abilities []models.PokemonAbility
	require.NoError(t, db.Where("pokemon_id = ?", 1).Find(&abilities).Error)
	require.Equal(t, []models.PokemonAbility{{PokemonID: 1, Slot: 1, Name: "overgrow"}}, abilities)
	var resynced models.Pokemon
	require.NoError(t, db.First(&resynced, 1).Error)
	require.Equal(t, 50, resynced.BaseStats.HP)
}

type failingPokeAPIClient struct {
	*MockPokeAPIClient
	fail map[string]bool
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

func syncAllEntities(t *testing.T, r RefreshDB) error {
	t.Helper()
	if err := syncTypes(t, r); err != nil {
		return err
	}
	for _, entity := range []struct {
		endpoint string
		sync     func(string) error
	}{
		{"item", r.SyncItem},
		{"region", r.SyncRegion},
		{"pokemon-species", r.SyncPokemon},
		{"move", r.SyncMove},
	} {
		resource, err := r.API.Resource(entity.endpoint, 0, 10000)
		if err != nil {
			return err
		}
		for _, result := range resource.Results {
			if err := entity.sync(result.Name); err != nil {
				return fmt.Errorf("sync %s %q: %w", entity.endpoint, result.Name, err)
			}
		}
	}
	chains, err := r.API.Resource("evolution-chain", 0, 10000)
	if err != nil {
		return err
	}
	for _, result := range chains.Results {
		id := strings.TrimRight(result.URL, "/")
		id = id[strings.LastIndex(id, "/")+1:]
		if err := r.SyncEvolutionChain(id); err != nil {
			return fmt.Errorf("sync evolution chain %q: %w", id, err)
		}
	}
	return nil
}

func syncTypes(t *testing.T, r RefreshDB) error {
	t.Helper()
	resource, err := r.API.Resource("type", 0, 10000)
	if err != nil {
		return err
	}
	pending := make([]string, len(resource.Results))
	for i, result := range resource.Results {
		pending[i] = result.Name
	}
	for range len(pending) + 1 {
		var next []string
		for _, name := range pending {
			err := r.SyncType(name)
			if errors.Is(err, ErrDependencyMissing) {
				next = append(next, name)
			} else if err != nil {
				return err
			}
		}
		if len(next) == 0 {
			return nil
		}
		if len(next) == len(pending) && len(pending) == 0 {
			return fmt.Errorf("no move types were synced")
		}
		pending = next
	}
	return fmt.Errorf("move type dependencies did not resolve: %v", pending)
}

func rowCounts(t *testing.T, db *gorm.DB) map[string]int64 {
	t.Helper()
	counts := make(map[string]int64)
	for name, model := range map[string]any{
		"types": &models.MoveType{}, "items": &models.Item{}, "regions": &models.Region{},
		"locations": &models.Location{}, "species": &models.PokemonSpecies{}, "pokemon": &models.Pokemon{},
		"moves": &models.Move{}, "evolutions": &models.EvolutionChain{}, "abilities": &models.PokemonAbility{},
	} {
		var count int64
		require.NoError(t, db.Model(model).Count(&count).Error)
		counts[name] = count
	}
	return counts
}

func names(t *testing.T, db *gorm.DB, model any) []string {
	t.Helper()
	var result []string
	require.NoError(t, db.Model(model).Order("name").Pluck("name", &result).Error)
	return result
}

func isolatedDB(t *testing.T) *gorm.DB {
	t.Helper()
	models.ConnectDatabase()
	require.NoError(t, models.MigrateAll(models.DB))
	name := os.Getenv("DB_NAME") + "_refresh_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	quoted := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	require.NoError(t, models.DB.Exec("CREATE DATABASE "+quoted).Error)
	port := os.Getenv("DB_PORT")
	if port == "" {
		port = "5432"
	}
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=disable TimeZone=UTC",
		os.Getenv("DB_HOST"), os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD"), name, port)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, models.MigrateAll(db))
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		_ = models.DB.Exec("DROP DATABASE IF EXISTS " + quoted + " WITH (FORCE)").Error
	})
	return db
}
