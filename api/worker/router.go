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

// --- Wiring: task routing ---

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
	router.handlers[tasks.TypeSyncItem] = router.syncItem
	router.handlers[tasks.TypeSyncRegion] = router.syncRegion
	router.handlers[tasks.TypeSyncMove] = router.syncMove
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

// --- Logic: task handlers ---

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
	var species models.PokemonSpecies
	if err := refreshDB.DB.Select("id").Where("name = ?", task.Name).First(&species).Error; err != nil {
		return fmt.Errorf("worker: load synced species %q: %w", task.Name, err)
	}
	if err := (cache.Invalidator{Cache: refreshDB.Cache}).InvalidatePokemon(ctx, int(species.ID)); err != nil {
		return fmt.Errorf("worker: invalidate Pokemon species %d: %w", species.ID, err)
	}
	if refreshDB.Store == nil {
		return nil
	}
	var pokemon []models.Pokemon
	if err := refreshDB.DB.Where("pokemon_species_id = ?", species.ID).Find(&pokemon).Error; err != nil {
		return fmt.Errorf("worker: load synced Pokemon for species %q: %w", task.Name, err)
	}
	var assetTasks []tasks.DownloadAssetTask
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
			assetTasks = append(assetTasks, tasks.DownloadAssetTask{
				Kind: asset.kind, EntityID: row.ID, SourceURL: asset.url, Key: asset.key,
			})
		}
	}
	return r.enqueueAssets(ctx, message.JobID, assetTasks)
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
	if refreshDB.Store == nil {
		return nil
	}
	var moveType models.MoveType
	if err := refreshDB.DB.Where("name = ?", task.Name).First(&moveType).Error; err != nil {
		return fmt.Errorf("worker: load synced type %q: %w", task.Name, err)
	}
	if moveType.ImgUrl == "" {
		return nil
	}
	return r.enqueueAssets(ctx, message.JobID, []tasks.DownloadAssetTask{{
		Kind: tasks.AssetTypeIcon, EntityID: uint(moveType.GenericId), SourceURL: moveType.ImgUrl,
		Key: storage.TypeIconKey(uint(moveType.GenericId)),
	}})
}

func (r *Router) syncItem(ctx context.Context, message tasks.Message) error {
	task, err := tasks.Decode[tasks.SyncItemTask](message)
	if err != nil {
		return Permanent(err)
	}
	refreshDB, err := r.refreshForContext(ctx)
	if err != nil {
		return err
	}
	if err := refreshDB.SyncItem(task.Name); err != nil {
		return err
	}
	if refreshDB.Store == nil {
		return nil
	}
	var item models.Item
	if err := refreshDB.DB.Where("name = ?", task.Name).First(&item).Error; err != nil {
		return fmt.Errorf("worker: load synced item %q: %w", task.Name, err)
	}
	if item.SpriteUrl == "" {
		return nil
	}
	return r.enqueueAssets(ctx, message.JobID, []tasks.DownloadAssetTask{{
		Kind: tasks.AssetItemSprite, EntityID: uint(item.GenericId), SourceURL: item.SpriteUrl,
		Key: storage.ItemSpriteKey(uint(item.GenericId)),
	}})
}

func (r *Router) syncRegion(ctx context.Context, message tasks.Message) error {
	task, err := tasks.Decode[tasks.SyncRegionTask](message)
	if err != nil {
		return Permanent(err)
	}
	refreshDB, err := r.refreshForContext(ctx)
	if err != nil {
		return err
	}
	return refreshDB.SyncRegion(task.Name)
}

func (r *Router) syncMove(ctx context.Context, message tasks.Message) error {
	task, err := tasks.Decode[tasks.SyncMoveTask](message)
	if err != nil {
		return Permanent(err)
	}
	refreshDB, err := r.refreshForContext(ctx)
	if err != nil {
		return err
	}
	return refreshDB.SyncMove(task.Name)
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
	return nil
}

func (r *Router) enqueueAssets(ctx context.Context, jobID string, assets []tasks.DownloadAssetTask) error {
	if len(assets) == 0 || r.Refresh == nil || r.Refresh.Store == nil {
		return nil
	}
	if r.Publisher == nil {
		return errors.New("worker: queue publisher required to enqueue asset tasks")
	}
	messages := make([]tasks.Message, 0, len(assets))
	for _, asset := range assets {
		message, err := tasks.NewMessage(asset)
		if err != nil {
			return Permanent(err)
		}
		message.JobID = jobID
		messages = append(messages, message)
	}
	if _, err := r.Publisher.PublishBatch(ctx, messages); err != nil {
		return fmt.Errorf("worker: enqueue asset tasks: %w", err)
	}
	return nil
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

// --- Helpers: per-task refresh context ---

func (r *Router) refreshForContext(ctx context.Context) (refresh.RefreshDB, error) {
	if r.Refresh == nil || r.Refresh.DB == nil || r.Refresh.API == nil {
		return refresh.RefreshDB{}, errors.New("worker: refresh dependencies are not configured")
	}
	refreshDB := *r.Refresh
	// Database queries join the task's trace.
	refreshDB.DB = refreshDB.DB.WithContext(ctx)
	if apiClient, ok := refreshDB.API.(*PokeAPIHTTPClient); ok {
		refreshDB.API = apiClient.WithContext(ctx)
	}
	return refreshDB, nil
}
