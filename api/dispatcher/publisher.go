package dispatcher

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/JacobPotter/poke-db/api/queue"
	"github.com/JacobPotter/poke-db/api/refresh"
	"github.com/JacobPotter/poke-db/api/tasks"
	"github.com/JacobPotter/pokeapi-go/structs"
	"github.com/google/uuid"
)

// --- Wiring: publisher, summary and orchestrator ---

type MessagePublisher interface {
	PublishBatch(context.Context, []tasks.Message) ([]string, error)
}

type Summary struct {
	JobID      string         `json:"job_id"`
	Total      int            `json:"total"`
	ByEntity   map[Entity]int `json:"by_entity"`
	StreamIDs  []string       `json:"stream_ids,omitempty"`
	ChunkCount int            `json:"chunk_count"`
}

type Orchestrator struct {
	API       refresh.PokeAPIClient
	Publisher MessagePublisher
	ChunkSize int
}

func NewOrchestrator(api refresh.PokeAPIClient, publisher MessagePublisher) *Orchestrator {
	return &Orchestrator{API: api, Publisher: publisher, ChunkSize: queue.PublishBatchSize}
}

// --- Logic: build sync tasks and publish them ---

func (o *Orchestrator) Run(ctx context.Context, filter Filter) (Summary, error) {
	return o.run(ctx, filter, uuid.NewString())
}

func (o *Orchestrator) run(ctx context.Context, filter Filter, jobID string) (Summary, error) {
	if o.API == nil || o.Publisher == nil {
		return Summary{}, fmt.Errorf("dispatcher: API client and publisher are required")
	}
	if err := filter.Validate(); err != nil {
		return Summary{}, err
	}
	chunkSize := o.ChunkSize
	if chunkSize <= 0 {
		chunkSize = queue.PublishBatchSize
	}
	summary := Summary{JobID: jobID, ByEntity: make(map[Entity]int)}
	var messages []tasks.Message
	for _, entity := range filter.SelectedEntities() {
		endpoint, err := resourceEndpoint(entity)
		if err != nil {
			return Summary{}, err
		}
		resource, err := o.API.Resource(endpoint, 0, 10000)
		if err != nil {
			return Summary{}, fmt.Errorf("dispatcher: list %s: %w", entity, err)
		}
		results, err := o.applyFilter(filter, entity, resource.Results)
		if err != nil {
			return Summary{}, err
		}
		for _, result := range results {
			var payload tasks.Payload
			switch entity {
			case EntityPokemon:
				id, err := resourceID(result)
				if err != nil {
					id, err = resourceIDFromAPI(o.API, entity, result)
				}
				if err != nil {
					return Summary{}, err
				}
				payload = tasks.SyncPokemonTask{PokemonID: id, Name: result.Name, Generation: generationForID(id)}
			case EntityTypes:
				payload = tasks.SyncTypeTask{Name: result.Name}
			case EntityItems:
				payload = tasks.SyncItemTask{Name: result.Name}
			case EntityRegions:
				payload = tasks.SyncRegionTask{Name: result.Name}
			case EntityMoves:
				payload = tasks.SyncMoveTask{Name: result.Name}
			case EntityEvolution:
				id, err := resourceID(result)
				if err != nil {
					id, err = resourceIDFromAPI(o.API, entity, result)
				}
				if err != nil {
					return Summary{}, err
				}
				payload = tasks.SyncEvolutionTask{ChainID: id}
			}
			message, err := tasks.NewMessage(payload)
			if err != nil {
				return Summary{}, err
			}
			message.JobID = summary.JobID
			messages = append(messages, message)
			summary.ByEntity[entity]++
		}
	}
	if filter.Limit > 0 && len(messages) > filter.Limit {
		messages = messages[:filter.Limit]
		summary.ByEntity = make(map[Entity]int)
		for _, message := range messages {
			summary.ByEntity[entityForType(message.Type)]++
		}
	}

	// --- Transport: publish in batches ---
	chunks := ChunkMessages(messages, chunkSize)
	for _, chunk := range chunks {
		ids, err := o.Publisher.PublishBatch(ctx, chunk)
		if err != nil {
			return summary, err
		}
		summary.StreamIDs = append(summary.StreamIDs, ids...)
	}
	summary.Total = len(messages)
	summary.ChunkCount = len(chunks)
	slog.Info("dispatched PokeAPI sync tasks", "job_id", summary.JobID, "total", summary.Total, "chunks", summary.ChunkCount)
	return summary, nil
}

func (o *Orchestrator) applyFilter(filter Filter, entity Entity, results []structs.Result) ([]structs.Result, error) {
	if len(filter.IDs) == 0 && filter.Range == nil && len(filter.Generations) == 0 {
		return filter.Apply(entity, results)
	}
	normalized := make([]structs.Result, len(results))
	copy(normalized, results)
	for i := range normalized {
		id, err := resourceID(normalized[i])
		if err != nil {
			id, err = resourceIDFromAPI(o.API, entity, normalized[i])
		}
		if err != nil {
			return nil, err
		}
		normalized[i].URL = fmt.Sprintf("https://pokeapi.co/api/v2/%s/%d/", entityEndpoint(entity), id)
	}
	return filter.Apply(entity, normalized)
}

// --- Helpers: endpoints, IDs and entity mapping ---

func entityEndpoint(entity Entity) string {
	endpoint, _ := resourceEndpoint(entity)
	return endpoint
}

func resourceEndpoint(entity Entity) (string, error) {
	switch entity {
	case EntityPokemon:
		return "pokemon-species", nil
	case EntityTypes:
		return "type", nil
	case EntityItems:
		return "item", nil
	case EntityRegions:
		return "region", nil
	case EntityMoves:
		return "move", nil
	case EntityEvolution:
		return "evolution-chain", nil
	default:
		return "", fmt.Errorf("dispatcher: unknown entity %q", entity)
	}
}

func resourceIDFromAPI(api refresh.PokeAPIClient, entity Entity, result structs.Result) (uint, error) {
	switch entity {
	case EntityPokemon:
		species, err := api.PokemonSpecies(result.Name)
		if err != nil {
			return 0, fmt.Errorf("dispatcher: resolve species ID for %q: %w", result.Name, err)
		}
		if species.ID == 0 {
			return 0, fmt.Errorf("dispatcher: species %q has no ID", result.Name)
		}
		return uint(species.ID), nil
	case EntityTypes:
		moveType, err := api.Type(result.Name)
		if err != nil {
			return 0, fmt.Errorf("dispatcher: resolve type ID for %q: %w", result.Name, err)
		}
		if moveType.ID == 0 {
			return 0, fmt.Errorf("dispatcher: type %q has no ID", result.Name)
		}
		return uint(moveType.ID), nil
	case EntityItems:
		item, err := api.Item(result.Name)
		if err != nil {
			return 0, fmt.Errorf("dispatcher: resolve item ID for %q: %w", result.Name, err)
		}
		if item.ID == 0 {
			return 0, fmt.Errorf("dispatcher: item %q has no ID", result.Name)
		}
		return uint(item.ID), nil
	case EntityRegions:
		region, err := api.Region(result.Name)
		if err != nil {
			return 0, fmt.Errorf("dispatcher: resolve region ID for %q: %w", result.Name, err)
		}
		if region.ID == 0 {
			return 0, fmt.Errorf("dispatcher: region %q has no ID", result.Name)
		}
		return uint(region.ID), nil
	case EntityMoves:
		move, err := api.Move(result.Name)
		if err != nil {
			return 0, fmt.Errorf("dispatcher: resolve move ID for %q: %w", result.Name, err)
		}
		if move.ID == 0 {
			return 0, fmt.Errorf("dispatcher: move %q has no ID", result.Name)
		}
		return uint(move.ID), nil
	default:
		return 0, fmt.Errorf("dispatcher: resource %q has no numeric ID", result.Name)
	}
}

func generationForID(id uint) int {
	for generation, r := range generationRanges {
		if id >= r.Start && id <= r.End {
			return generation
		}
	}
	return 0
}

func entityForType(taskType tasks.Type) Entity {
	switch taskType {
	case tasks.TypeSyncPokemon:
		return EntityPokemon
	case tasks.TypeSyncType:
		return EntityTypes
	case tasks.TypeSyncItem:
		return EntityItems
	case tasks.TypeSyncRegion:
		return EntityRegions
	case tasks.TypeSyncMove:
		return EntityMoves
	case tasks.TypeSyncEvolution:
		return EntityEvolution
	default:
		return Entity("")
	}
}

// --- Logic: dispatch in dependency phases and wait for each ---

var _ MessagePublisher = (*queue.Stream)(nil)

type JobTracker interface {
	JobStatus(context.Context, string) (queue.JobStatus, error)
}

// RunAndWait dispatches selected entities in dependency order and waits for
// every phase to finish before publishing tasks that depend on it.
func (o *Orchestrator) RunAndWait(ctx context.Context, filter Filter, tracker JobTracker, pollInterval, timeout time.Duration) (Summary, error) {
	if tracker == nil {
		return Summary{}, fmt.Errorf("dispatcher: job tracker is required")
	}
	if err := filter.Validate(); err != nil {
		return Summary{}, err
	}
	if pollInterval <= 0 {
		pollInterval = time.Second
	}
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeoutCause(ctx, timeout, fmt.Errorf("dispatcher: job wait timed out"))
	defer cancel()
	selected := make(map[Entity]bool)
	for _, entity := range filter.SelectedEntities() {
		selected[entity] = true
	}
	phases := [][]Entity{
		{EntityTypes},
		{EntityItems, EntityRegions},
		{EntityPokemon},
		{EntityMoves, EntityEvolution},
	}
	jobID := uuid.NewString()
	summary := Summary{JobID: jobID, ByEntity: make(map[Entity]int)}
	remaining := filter.Limit
	for _, phase := range phases {
		entities := make([]Entity, 0, len(phase))
		for _, entity := range phase {
			if selected[entity] {
				entities = append(entities, entity)
			}
		}
		if len(entities) == 0 || (filter.Limit > 0 && remaining == 0) {
			continue
		}
		phaseFilter := filter
		phaseFilter.All = false
		phaseFilter.Entities = entities
		if filter.Limit > 0 {
			phaseFilter.Limit = remaining
		}
		phaseSummary, err := o.run(ctx, phaseFilter, jobID)
		mergeSummary(&summary, phaseSummary)
		if err != nil {
			return summary, err
		}
		if filter.Limit > 0 {
			remaining -= phaseSummary.Total
		}
		if phaseSummary.Total == 0 {
			continue
		}
		if err := waitForJob(ctx, tracker, jobID, pollInterval); err != nil {
			return summary, err
		}
	}
	return summary, nil
}

func waitForJob(ctx context.Context, tracker JobTracker, jobID string, pollInterval time.Duration) error {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		status, err := tracker.JobStatus(ctx, jobID)
		if err != nil {
			return fmt.Errorf("dispatcher: inspect job %q: %w", jobID, err)
		}
		if status.Total == 0 {
			return fmt.Errorf("dispatcher: job %q has no tracked tasks", jobID)
		}
		if status.Pending == 0 {
			if status.Failed > 0 {
				return fmt.Errorf("dispatcher: job %q completed with %d failed tasks", jobID, status.Failed)
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("dispatcher: wait for job %q: %w", jobID, ctx.Err())
		case <-ticker.C:
		}
	}
}

func (o *Orchestrator) WaitForJob(ctx context.Context, tracker JobTracker, jobID string, pollInterval, timeout time.Duration) error {
	if tracker == nil {
		return fmt.Errorf("dispatcher: job tracker is required")
	}
	if pollInterval <= 0 {
		pollInterval = time.Second
	}
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeoutCause(ctx, timeout, fmt.Errorf("dispatcher: job %q timed out", jobID))
	defer cancel()
	return waitForJob(ctx, tracker, jobID, pollInterval)
}

func mergeSummary(summary *Summary, phase Summary) {
	summary.Total += phase.Total
	summary.ChunkCount += phase.ChunkCount
	summary.StreamIDs = append(summary.StreamIDs, phase.StreamIDs...)
	for entity, count := range phase.ByEntity {
		summary.ByEntity[entity] += count
	}
}

// --- Logic: dispatch asset mirror tasks ---

// DispatchAssets publishes tasks for all upstream asset URLs still in the DB.
func (o *Orchestrator) DispatchAssets(ctx context.Context, refreshDB refresh.RefreshDB) (Summary, error) {
	if o.Publisher == nil {
		return Summary{}, fmt.Errorf("dispatcher: publisher is required")
	}
	assets, err := refreshDB.AssetTasks()
	if err != nil {
		return Summary{}, err
	}
	jobID := uuid.NewString()
	summary := Summary{JobID: jobID, ByEntity: map[Entity]int{EntityAssets: len(assets)}}
	messages := make([]tasks.Message, 0, len(assets))
	for _, asset := range assets {
		message, err := tasks.NewMessage(asset)
		if err != nil {
			return Summary{}, err
		}
		message.JobID = jobID
		messages = append(messages, message)
	}
	chunkSize := o.ChunkSize
	if chunkSize <= 0 {
		chunkSize = queue.PublishBatchSize
	}
	for _, chunk := range ChunkMessages(messages, chunkSize) {
		ids, err := o.Publisher.PublishBatch(ctx, chunk)
		if err != nil {
			return summary, err
		}
		summary.StreamIDs = append(summary.StreamIDs, ids...)
	}
	summary.Total = len(messages)
	summary.ChunkCount = len(ChunkMessages(messages, chunkSize))
	slog.Info("dispatched asset mirror tasks", "job_id", summary.JobID, "total", summary.Total, "chunks", summary.ChunkCount)
	return summary, nil
}
