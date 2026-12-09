package dispatcher

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/JacobPotter/poke-db/api/queue"
	"github.com/JacobPotter/poke-db/api/refresh"
	"github.com/JacobPotter/poke-db/api/tasks"
	"github.com/JacobPotter/pokeapi-go/structs"
	"github.com/google/uuid"
)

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

func (o *Orchestrator) Run(ctx context.Context, filter Filter) (Summary, error) {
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
	summary := Summary{JobID: uuid.NewString(), ByEntity: make(map[Entity]int)}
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
		results, err := filter.Apply(entity, resource.Results)
		if err != nil {
			return Summary{}, err
		}
		for _, result := range results {
			id, err := resourceID(result)
			if err != nil {
				id, err = resourceIDFromAPI(o.API, entity, result)
			}
			if err != nil {
				return Summary{}, err
			}
			var payload tasks.Payload
			switch entity {
			case EntityPokemon:
				payload = tasks.SyncPokemonTask{PokemonID: id, Name: result.Name, Generation: generationForID(id)}
			case EntityTypes:
				payload = tasks.SyncTypeTask{Name: result.Name}
			case EntityEvolution:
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

func resourceEndpoint(entity Entity) (string, error) {
	switch entity {
	case EntityPokemon:
		return "pokemon-species", nil
	case EntityTypes:
		return "type", nil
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
	case tasks.TypeSyncEvolution:
		return EntityEvolution
	default:
		return Entity("")
	}
}

var _ MessagePublisher = (*queue.Stream)(nil)
