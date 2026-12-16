// Package tasks defines the strongly typed payloads published to the ingestion
// task stream (see package queue). Each payload type maps to one Type and
// validates itself before it is published or after it is decoded.
package tasks

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// --- Config: stream names and task types ---

// StreamName is the Redis Stream that carries ingestion tasks.
const StreamName = "stream:poke:tasks"

// DLQStreamName stores tasks that cannot be processed after retrying.
const DLQStreamName = "stream:poke:tasks:dlq"

// GroupName is the consumer group that reads StreamName.
const GroupName = "poke-ingest-group"

// Type identifies the payload carried by a Message.
type Type string

const (
	TypeSyncPokemon    Type = "sync_pokemon"
	TypeSyncType       Type = "sync_type"
	TypeSyncItem       Type = "sync_item"
	TypeSyncRegion     Type = "sync_region"
	TypeSyncMove       Type = "sync_move"
	TypeSyncEvolution  Type = "sync_evolution"
	TypeDownloadAsset  Type = "download_asset"
	TypeGenerateVector Type = "generate_vector"
)

// --- Logic: task payloads and their validation ---

// Payload is implemented by every task body.
type Payload interface {
	// TaskType returns the Type that identifies this payload.
	TaskType() Type
	// Validate reports whether the payload has the fields its task needs.
	Validate() error
}

// SyncPokemonTask refreshes one Pokémon (and its species) from PokeAPI.
type SyncPokemonTask struct {
	PokemonID  uint   `json:"pokemon_id,omitempty"`
	Name       string `json:"name"`
	Generation int    `json:"generation,omitempty"`
}

func (SyncPokemonTask) TaskType() Type { return TypeSyncPokemon }

func (t SyncPokemonTask) Validate() error {
	if t.Name == "" {
		return errors.New("tasks: sync_pokemon: name is required")
	}
	return nil
}

// SyncTypeTask refreshes one move type and its damage relations from PokeAPI.
type SyncTypeTask struct {
	Name string `json:"name"`
}

func (SyncTypeTask) TaskType() Type { return TypeSyncType }

func (t SyncTypeTask) Validate() error {
	if t.Name == "" {
		return errors.New("tasks: sync_type: name is required")
	}
	return nil
}

// SyncItemTask refreshes one item from PokeAPI.
type SyncItemTask struct {
	Name string `json:"name"`
}

func (SyncItemTask) TaskType() Type { return TypeSyncItem }

func (t SyncItemTask) Validate() error {
	if t.Name == "" {
		return errors.New("tasks: sync_item: name is required")
	}
	return nil
}

// SyncRegionTask refreshes one region and its locations from PokeAPI.
type SyncRegionTask struct {
	Name string `json:"name"`
}

func (SyncRegionTask) TaskType() Type { return TypeSyncRegion }

func (t SyncRegionTask) Validate() error {
	if t.Name == "" {
		return errors.New("tasks: sync_region: name is required")
	}
	return nil
}

// SyncMoveTask refreshes one move and its learned-by Pokémon relations.
type SyncMoveTask struct {
	Name string `json:"name"`
}

func (SyncMoveTask) TaskType() Type { return TypeSyncMove }

func (t SyncMoveTask) Validate() error {
	if t.Name == "" {
		return errors.New("tasks: sync_move: name is required")
	}
	return nil
}

// SyncEvolutionTask refreshes one evolution chain and its details.
type SyncEvolutionTask struct {
	ChainID uint `json:"chain_id"`
}

func (SyncEvolutionTask) TaskType() Type { return TypeSyncEvolution }

func (t SyncEvolutionTask) Validate() error {
	if t.ChainID == 0 {
		return errors.New("tasks: sync_evolution: chain_id is required")
	}
	return nil
}

// AssetKind is the kind of upstream asset mirrored into object storage.
type AssetKind string

const (
	AssetSprite     AssetKind = "sprite"
	AssetArtwork    AssetKind = "artwork"
	AssetCry        AssetKind = "cry"
	AssetTypeIcon   AssetKind = "type_icon"
	AssetItemSprite AssetKind = "item_sprite"
)

// DownloadAssetTask copies one upstream asset into object storage under Key
// (keys are built in package storage).
type DownloadAssetTask struct {
	Kind      AssetKind `json:"kind"`
	EntityID  uint      `json:"entity_id"`
	SourceURL string    `json:"source_url"`
	Key       string    `json:"key"`
}

func (DownloadAssetTask) TaskType() Type { return TypeDownloadAsset }

func (t DownloadAssetTask) Validate() error {
	switch t.Kind {
	case AssetSprite, AssetArtwork, AssetCry, AssetTypeIcon, AssetItemSprite:
	default:
		return fmt.Errorf("tasks: download_asset: unknown kind %q", t.Kind)
	}
	if t.SourceURL == "" {
		return errors.New("tasks: download_asset: source_url is required")
	}
	if t.Key == "" {
		return errors.New("tasks: download_asset: key is required")
	}
	return nil
}

// GenerateVectorTask computes an embedding for one Pokémon.
type GenerateVectorTask struct {
	PokemonID uint   `json:"pokemon_id"`
	Model     string `json:"model"`
}

func (GenerateVectorTask) TaskType() Type { return TypeGenerateVector }

func (t GenerateVectorTask) Validate() error {
	if t.PokemonID == 0 {
		return errors.New("tasks: generate_vector: pokemon_id is required")
	}
	if t.Model == "" {
		return errors.New("tasks: generate_vector: model is required")
	}
	return nil
}

// --- Transport: the message envelope and its stream encoding ---

// Message is the envelope stored on the stream. Payload holds the JSON of one
// of the *Task types above. Traceparent is the W3C trace context of the
// publisher, so the worker's span joins the dispatcher's trace.
type Message struct {
	ID          string          `json:"id"`
	JobID       string          `json:"job_id,omitempty"`
	Type        Type            `json:"type"`
	Attempt     int             `json:"attempt"`
	CreatedAt   time.Time       `json:"created_at"`
	Traceparent string          `json:"traceparent,omitempty"`
	Payload     json.RawMessage `json:"payload"`
}

// NewMessage validates p and wraps it in a Message with a new ID. Attempt
// starts at 0 (the number of deliveries so far).
func NewMessage(p Payload) (Message, error) {
	if err := p.Validate(); err != nil {
		return Message{}, err
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return Message{}, fmt.Errorf("tasks: encode %s payload: %w", p.TaskType(), err)
	}
	return Message{
		ID:        uuid.NewString(),
		Type:      p.TaskType(),
		CreatedAt: time.Now().UTC(),
		Payload:   raw,
	}, nil
}

// Decode returns the payload of m as T. It fails if m carries a different
// Type or if the payload does not validate.
func Decode[T Payload](m Message) (T, error) {
	var out T
	if m.Type != out.TaskType() {
		return out, fmt.Errorf("tasks: message type %q is not %q", m.Type, out.TaskType())
	}
	if err := json.Unmarshal(m.Payload, &out); err != nil {
		return out, fmt.Errorf("tasks: decode %s payload: %w", m.Type, err)
	}
	if err := out.Validate(); err != nil {
		return out, err
	}
	return out, nil
}

// Validate checks that m has an ID, a known Type, and a payload that decodes
// and validates as that Type. Publishers call it so malformed messages fail at
// the source instead of in a consumer.
func (m Message) Validate() error {
	if m.ID == "" {
		return errors.New("tasks: message id is required")
	}
	var err error
	switch m.Type {
	case TypeSyncPokemon:
		_, err = Decode[SyncPokemonTask](m)
	case TypeSyncType:
		_, err = Decode[SyncTypeTask](m)
	case TypeSyncItem:
		_, err = Decode[SyncItemTask](m)
	case TypeSyncRegion:
		_, err = Decode[SyncRegionTask](m)
	case TypeSyncMove:
		_, err = Decode[SyncMoveTask](m)
	case TypeSyncEvolution:
		_, err = Decode[SyncEvolutionTask](m)
	case TypeDownloadAsset:
		_, err = Decode[DownloadAssetTask](m)
	case TypeGenerateVector:
		_, err = Decode[GenerateVectorTask](m)
	default:
		err = fmt.Errorf("tasks: unknown message type %q", m.Type)
	}
	return err
}

// StreamFields encodes m as the field/value pairs of a stream entry: "type"
// (for filtering and inspection) and "message" (the whole envelope as JSON).
func (m Message) StreamFields() (map[string]any, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("tasks: encode message %s: %w", m.ID, err)
	}
	return map[string]any{
		"type":    string(m.Type),
		"message": string(raw),
	}, nil
}

// MessageFromStreamFields is the inverse of StreamFields.
func MessageFromStreamFields(fields map[string]any) (Message, error) {
	raw, ok := fields["message"].(string)
	if !ok {
		return Message{}, errors.New("tasks: stream entry has no message field")
	}
	var m Message
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return Message{}, fmt.Errorf("tasks: decode stream entry: %w", err)
	}
	return m, nil
}
