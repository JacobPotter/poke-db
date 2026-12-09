package worker

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/queue"
	"github.com/JacobPotter/poke-db/api/refresh"
	"github.com/JacobPotter/poke-db/api/storage"
	"github.com/JacobPotter/poke-db/api/tasks"
)

type TaskHandler func(context.Context, tasks.Message) error

type Router struct {
	Refresh   *refresh.RefreshDB
	Publisher *queue.Stream
	handlers  map[tasks.Type]TaskHandler
}

func NewRouter(refreshDB *refresh.RefreshDB, publisher *queue.Stream) *Router {
	router := &Router{Refresh: refreshDB, Publisher: publisher, handlers: make(map[tasks.Type]TaskHandler)}
	router.handlers[tasks.TypeSyncPokemon] = router.syncPokemon
	router.handlers[tasks.TypeSyncType] = router.syncType
	router.handlers[tasks.TypeSyncEvolution] = router.syncEvolution
	router.handlers[tasks.TypeDownloadAsset] = router.downloadAsset
	return router
}

func (r *Router) Register(taskType tasks.Type, handler TaskHandler) {
	r.handlers[taskType] = handler
}

func (r *Router) Handle(ctx context.Context, message tasks.Message) error {
	if err := message.Validate(); err != nil {
		return Permanent(err)
	}
	handler, ok := r.handlers[message.Type]
	if !ok {
		return Permanent(fmt.Errorf("worker: unsupported task type %q", message.Type))
	}
	if handler == nil {
		return Permanent(fmt.Errorf("worker: no handler for task type %q", message.Type))
	}
	return handler(ctx, message)
}

func (r *Router) syncPokemon(ctx context.Context, message tasks.Message) error {
	task, err := tasks.Decode[tasks.SyncPokemonTask](message)
	if err != nil {
		return Permanent(err)
	}
	refreshDB, err := r.refreshForContext(ctx)
	if err != nil {
		return err
	}
	if err := refreshDB.SyncPokemon(task.Name); err != nil {
		return err
	}
	species, err := refreshDB.API.PokemonSpecies(task.Name)
	if err != nil {
		return err
	}
	if species.ID == 0 {
		return fmt.Errorf("worker: species %q has no ID after sync", task.Name)
	}
	var pokemon []models.Pokemon
	if err := refreshDB.DB.Where("pokemon_species_id = ?", species.ID).Find(&pokemon).Error; err != nil {
		return fmt.Errorf("worker: load synced Pokemon for species %q: %w", task.Name, err)
	}
	invalidator := cache.Invalidator{Cache: refreshDB.Cache}
	if err := invalidator.InvalidatePokemon(ctx, species.ID); err != nil {
		return fmt.Errorf("worker: invalidate Pokemon species %d: %w", species.ID, err)
	}
	if refreshDB.Store == nil {
		return nil
	}
	if r.Publisher == nil {
		return errors.New("worker: queue publisher required to enqueue asset tasks")
	}
	var assetMessages []tasks.Message
	for _, row := range pokemon {
		assets := []struct {
			kind tasks.AssetKind
			url  string
			key  string
		}{
			{tasks.AssetSprite, row.SpriteUrl, storage.PokemonSpriteKey(row.ID)},
			{tasks.AssetArtwork, row.ArtworkUrl, storage.PokemonArtworkKey(row.ID)},
			{tasks.AssetCry, row.Cry, storage.PokemonCryKey(row.ID)},
		}
		for _, asset := range assets {
			if asset.url == "" {
				continue
			}
			assetMessage, err := tasks.NewMessage(tasks.DownloadAssetTask{
				Kind: asset.kind, EntityID: row.ID, SourceURL: asset.url, Key: asset.key,
			})
			if err != nil {
				return Permanent(err)
			}
			assetMessage.JobID = message.JobID
			assetMessages = append(assetMessages, assetMessage)
		}
	}
	if len(assetMessages) > 0 {
		if _, err := r.Publisher.PublishBatch(ctx, assetMessages); err != nil {
			return fmt.Errorf("worker: enqueue asset tasks for species %q: %w", task.Name, err)
		}
	}
	return nil
}

func (r *Router) syncType(ctx context.Context, message tasks.Message) error {
	task, err := tasks.Decode[tasks.SyncTypeTask](message)
	if err != nil {
		return Permanent(err)
	}
	refreshDB, err := r.refreshForContext(ctx)
	if err != nil {
		return err
	}
	if err := refreshDB.SyncType(task.Name); err != nil {
		return err
	}
	return (cache.Invalidator{Cache: refreshDB.Cache}).InvalidateAll(ctx)
}

func (r *Router) syncEvolution(ctx context.Context, message tasks.Message) error {
	task, err := tasks.Decode[tasks.SyncEvolutionTask](message)
	if err != nil {
		return Permanent(err)
	}
	refreshDB, err := r.refreshForContext(ctx)
	if err != nil {
		return err
	}
	if err := refreshDB.SyncEvolutionChain(strconv.FormatUint(uint64(task.ChainID), 10)); err != nil {
		return err
	}
	return (cache.Invalidator{Cache: refreshDB.Cache}).InvalidateAll(ctx)
}

func (r *Router) downloadAsset(ctx context.Context, message tasks.Message) error {
	task, err := tasks.Decode[tasks.DownloadAssetTask](message)
	if err != nil {
		return Permanent(err)
	}
	refreshDB, err := r.refreshForContext(ctx)
	if err != nil {
		return err
	}
	return refreshDB.MirrorAssetTask(ctx, task)
}

func (r *Router) refreshForContext(ctx context.Context) (refresh.RefreshDB, error) {
	if r.Refresh == nil || r.Refresh.DB == nil || r.Refresh.API == nil {
		return refresh.RefreshDB{}, errors.New("worker: refresh dependencies are not configured")
	}
	refreshDB := *r.Refresh
	if apiClient, ok := refreshDB.API.(*PokeAPIHTTPClient); ok {
		refreshDB.API = apiClient.WithContext(ctx)
	}
	return refreshDB, nil
}
