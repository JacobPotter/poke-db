package dispatcher

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/JacobPotter/poke-db/api/queue"
	"github.com/JacobPotter/poke-db/api/refresh"
	"github.com/JacobPotter/poke-db/api/tasks"
	"github.com/JacobPotter/pokeapi-go/structs"
	"github.com/stretchr/testify/require"
)

type fakePublisher struct {
	messages []tasks.Message
	batches  [][]tasks.Message
	events   *[]string
}

func (p *fakePublisher) PublishBatch(_ context.Context, messages []tasks.Message) ([]string, error) {
	p.messages = append(p.messages, messages...)
	p.batches = append(p.batches, append([]tasks.Message(nil), messages...))
	if p.events != nil && len(messages) > 0 {
		*p.events = append(*p.events, "publish:"+string(messages[0].Type))
	}
	ids := make([]string, len(messages))
	for i := range messages {
		ids[i] = "1-0"
	}
	return ids, nil
}

type fakeJobTracker struct {
	events *[]string
	calls  int
	total  int64
}

func (t *fakeJobTracker) JobStatus(_ context.Context, _ string) (queue.JobStatus, error) {
	t.calls++
	if t.events != nil {
		*t.events = append(*t.events, "wait")
	}
	return queue.JobStatus{Total: t.total, Pending: 0}, nil
}

func TestFilterValidateAndApply(t *testing.T) {
	results := []structs.Result{
		{Name: "one", URL: "https://pokeapi.co/api/v2/pokemon-species/1/"},
		{Name: "two", URL: "https://pokeapi.co/api/v2/pokemon-species/152/"},
		{Name: "three", URL: "https://pokeapi.co/api/v2/pokemon-species/252/"},
	}
	filter := Filter{Generations: []int{2}, Range: &IDRange{Start: 152, End: 251}}
	got, err := filter.Apply(EntityPokemon, results)
	require.NoError(t, err)
	require.Equal(t, []structs.Result{results[1]}, got)

	_, err = (Filter{Generations: []int{10}}).Apply(EntityPokemon, results)
	require.ErrorContains(t, err, "outside 1..9")
	_, err = (Filter{Range: &IDRange{Start: 20, End: 10}}).Apply(EntityPokemon, results)
	require.ErrorContains(t, err, "range")
}

func TestChunkMessages(t *testing.T) {
	messages := make([]tasks.Message, 5)
	chunks := ChunkMessages(messages, 2)
	require.Len(t, chunks, 3)
	require.Len(t, chunks[0], 2)
	require.Len(t, chunks[1], 2)
	require.Len(t, chunks[2], 1)
	require.Nil(t, ChunkMessages(messages, 0))
}

func TestOrchestratorPublishesCorrelatedBatches(t *testing.T) {
	publisher := &fakePublisher{}
	orchestrator := NewOrchestrator(refresh.NewMockPokeAPIClient(), publisher)
	orchestrator.ChunkSize = 2
	summary, err := orchestrator.Run(context.Background(), Filter{Entities: []Entity{EntityPokemon}, Limit: 3})
	require.NoError(t, err)
	require.Equal(t, 3, summary.Total)
	require.Equal(t, 2, summary.ChunkCount)
	require.Equal(t, 3, summary.ByEntity[EntityPokemon])
	require.Len(t, publisher.messages, 3)
	for _, message := range publisher.messages {
		require.Equal(t, summary.JobID, message.JobID)
		require.Equal(t, tasks.TypeSyncPokemon, message.Type)
	}
}

func TestOrchestratorDispatchesNewEntitiesAndResolvesIDFilters(t *testing.T) {
	publisher := &fakePublisher{}
	orchestrator := NewOrchestrator(refresh.NewMockPokeAPIClient(), publisher)
	summary, err := orchestrator.Run(context.Background(), Filter{Entities: []Entity{EntityItems, EntityRegions, EntityMoves}})
	require.NoError(t, err)
	require.Equal(t, 5, summary.Total)
	require.Equal(t, 2, summary.ByEntity[EntityItems])
	require.Equal(t, 1, summary.ByEntity[EntityRegions])
	require.Equal(t, 2, summary.ByEntity[EntityMoves])
	require.Equal(t, []tasks.Type{tasks.TypeSyncItem, tasks.TypeSyncItem, tasks.TypeSyncRegion, tasks.TypeSyncMove, tasks.TypeSyncMove}, messageTypes(publisher.messages))

	publisher = &fakePublisher{}
	orchestrator.Publisher = publisher
	summary, err = orchestrator.Run(context.Background(), Filter{Entities: []Entity{EntityItems}, IDs: []uint{1}})
	require.NoError(t, err)
	require.Equal(t, 1, summary.Total)
	item, err := tasks.Decode[tasks.SyncItemTask](publisher.messages[0])
	require.NoError(t, err)
	require.Equal(t, "fire-stone", item.Name)
}

func TestRunAndWaitPublishesAndDrainsDependencyPhases(t *testing.T) {
	var events []string
	publisher := &fakePublisher{events: &events}
	orchestrator := NewOrchestrator(refresh.NewMockPokeAPIClient(), publisher)
	tracker := &fakeJobTracker{events: &events, total: 1}
	summary, err := orchestrator.RunAndWait(context.Background(), Filter{All: true}, tracker, time.Millisecond, time.Second)
	require.NoError(t, err)
	require.Equal(t, 4, tracker.calls)
	require.Equal(t, []string{
		"publish:sync_type", "wait",
		"publish:sync_item", "wait",
		"publish:sync_pokemon", "wait",
		"publish:sync_move", "wait",
	}, events)
	require.Equal(t, 4, summary.ChunkCount)
	require.Equal(t, []tasks.Type{tasks.TypeSyncItem, tasks.TypeSyncItem, tasks.TypeSyncRegion}, messageTypes(publisher.batches[1]))
	require.Contains(t, messageTypes(publisher.batches[3]), tasks.TypeSyncEvolution)
	for _, message := range publisher.messages {
		require.Equal(t, summary.JobID, message.JobID)
	}
}

func TestWaitForJobRejectsMissingCounters(t *testing.T) {
	orchestrator := NewOrchestrator(refresh.NewMockPokeAPIClient(), &fakePublisher{})
	err := orchestrator.WaitForJob(context.Background(), &fakeJobTracker{}, "missing", time.Millisecond, time.Second)
	require.ErrorContains(t, err, "no tracked tasks")
}

func messageTypes(messages []tasks.Message) []tasks.Type {
	result := make([]tasks.Type, len(messages))
	for i, message := range messages {
		result[i] = message.Type
	}
	return result
}

func TestAdminServerAuthorizationAndPublish(t *testing.T) {
	publisher := &fakePublisher{}
	orchestrator := NewOrchestrator(refresh.NewMockPokeAPIClient(), publisher)
	server := NewServer(orchestrator, nil, "secret")

	unauthorized := httptest.NewRecorder()
	server.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodPost, "/api/v1/admin/sync", strings.NewReader(`{"entities":["pokemon"],"limit":1}`)))
	require.Equal(t, http.StatusUnauthorized, unauthorized.Code)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/sync", strings.NewReader(`{"entities":["pokemon"],"limit":1}`))
	request.Header.Set("Authorization", "Bearer secret")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	require.Equal(t, http.StatusAccepted, response.Code)
	var summary Summary
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &summary))
	require.Equal(t, 1, summary.Total)
	require.Len(t, publisher.messages, 1)
}
