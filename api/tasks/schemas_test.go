package tasks

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewMessageAndDecodeRoundTrip(t *testing.T) {
	cases := []Payload{
		SyncPokemonTask{PokemonID: 25, Name: "pikachu"},
		SyncTypeTask{Name: "electric"},
		SyncItemTask{Name: "master-ball"},
		SyncRegionTask{Name: "kanto"},
		SyncMoveTask{Name: "thunderbolt"},
		SyncEvolutionTask{ChainID: 10},
		DownloadAssetTask{Kind: AssetArtwork, EntityID: 25, SourceURL: "https://example.test/25.png", Key: "pokemon/25/official_artwork.png"},
		GenerateVectorTask{PokemonID: 25, Model: "text-embedding"},
	}
	for _, p := range cases {
		t.Run(string(p.TaskType()), func(t *testing.T) {
			m, err := NewMessage(p)
			require.NoError(t, err)
			require.NotEmpty(t, m.ID)
			require.Equal(t, p.TaskType(), m.Type)
			require.False(t, m.CreatedAt.IsZero())

			fields, err := m.StreamFields()
			require.NoError(t, err)
			require.Equal(t, string(p.TaskType()), fields["type"])

			got, err := MessageFromStreamFields(fields)
			require.NoError(t, err)
			require.Equal(t, m.ID, got.ID)
			require.Equal(t, m.Type, got.Type)
		})
	}
}

func TestDecodeReturnsTypedPayload(t *testing.T) {
	want := SyncPokemonTask{PokemonID: 25, Name: "pikachu"}
	m, err := NewMessage(want)
	require.NoError(t, err)

	got, err := Decode[SyncPokemonTask](m)
	require.NoError(t, err)
	require.Equal(t, want, got)
}

func TestSyncTypeTaskValidation(t *testing.T) {
	_, err := NewMessage(SyncTypeTask{})
	require.ErrorContains(t, err, "name is required")

	want := SyncTypeTask{Name: "electric"}
	m, err := NewMessage(want)
	require.NoError(t, err)
	got, err := Decode[SyncTypeTask](m)
	require.NoError(t, err)
	require.Equal(t, want, got)
}

func TestNewSyncTasksRequireNames(t *testing.T) {
	for name, payload := range map[string]Payload{
		"item":   SyncItemTask{},
		"region": SyncRegionTask{},
		"move":   SyncMoveTask{},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewMessage(payload)
			require.ErrorContains(t, err, "name is required")
		})
	}
}

func TestMessageJobIDRoundTrip(t *testing.T) {
	m, err := NewMessage(SyncPokemonTask{Name: "pikachu", Generation: 1})
	require.NoError(t, err)
	m.JobID = "job-123"

	fields, err := m.StreamFields()
	require.NoError(t, err)
	got, err := MessageFromStreamFields(fields)
	require.NoError(t, err)
	require.Equal(t, m.JobID, got.JobID)
	require.Equal(t, m.Payload, got.Payload)
}

func TestDecodeRejectsTypeMismatch(t *testing.T) {
	m, err := NewMessage(SyncEvolutionTask{ChainID: 1})
	require.NoError(t, err)

	_, err = Decode[SyncPokemonTask](m)
	require.ErrorContains(t, err, "is not")
}

func TestNewMessageRejectsInvalidPayload(t *testing.T) {
	cases := map[string]Payload{
		"sync_pokemon missing name":     SyncPokemonTask{PokemonID: 1},
		"sync_evolution missing chain":  SyncEvolutionTask{},
		"download_asset unknown kind":   DownloadAssetTask{Kind: "video", SourceURL: "u", Key: "k"},
		"download_asset missing url":    DownloadAssetTask{Kind: AssetCry, Key: "k"},
		"download_asset missing key":    DownloadAssetTask{Kind: AssetCry, SourceURL: "u"},
		"generate_vector missing id":    GenerateVectorTask{Model: "m"},
		"generate_vector missing model": GenerateVectorTask{PokemonID: 1},
	}
	for name, p := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := NewMessage(p)
			require.Error(t, err)
		})
	}
}

func TestDecodeValidatesPayload(t *testing.T) {
	m := Message{ID: "x", Type: TypeSyncEvolution, Payload: []byte(`{"chain_id":0}`)}
	_, err := Decode[SyncEvolutionTask](m)
	require.ErrorContains(t, err, "chain_id is required")
}

func TestMessageFromStreamFieldsRequiresMessage(t *testing.T) {
	_, err := MessageFromStreamFields(map[string]any{"type": "sync_pokemon"})
	require.Error(t, err)
}

func TestMessageValidate(t *testing.T) {
	good, err := NewMessage(SyncEvolutionTask{ChainID: 1})
	require.NoError(t, err)
	require.NoError(t, good.Validate())

	noID := good
	noID.ID = ""
	require.Error(t, noID.Validate())

	unknown := good
	unknown.Type = "bogus"
	require.ErrorContains(t, unknown.Validate(), "unknown message type")

	mismatch := good
	mismatch.Type = TypeSyncPokemon
	require.Error(t, mismatch.Validate())

	badPayload := good
	badPayload.Payload = []byte(`{"chain_id":0}`)
	require.ErrorContains(t, badPayload.Validate(), "chain_id is required")
}
