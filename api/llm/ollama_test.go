package llm

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type answer struct {
	Headline string `json:"headline"`
}

var schema = json.RawMessage(`{"type":"object","properties":{"headline":{"type":"string"}},"required":["headline"],"additionalProperties":false}`)

// reply is one scripted HTTP response.
type reply struct {
	status  int
	body    string
	headers map[string]string
}

// fakeAPI serves each reply in turn, repeating the last, and records requests.
type fakeAPI struct {
	mu       sync.Mutex
	replies  []reply
	requests []*http.Request
	bodies   []map[string]any
}

func (f *fakeAPI) start(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		f.mu.Lock()
		f.requests = append(f.requests, r)
		f.bodies = append(f.bodies, body)
		rep := f.replies[min(len(f.requests), len(f.replies))-1]
		f.mu.Unlock()
		for k, v := range rep.headers {
			w.Header().Set(k, v)
		}
		w.WriteHeader(rep.status)
		_, _ = io.WriteString(w, rep.body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func (f *fakeAPI) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func fastRetries() retryPolicy { return retryPolicy{MaxRetries: 2, RetryDelay: time.Millisecond} }

func ollamaOK(content string) reply {
	raw, _ := json.Marshal(ollamaResponse{Message: ollamaMessage{Role: "assistant", Content: content}, Done: true, DoneReason: "stop"})
	return reply{status: http.StatusOK, body: string(raw)}
}

func newTestOllama(t *testing.T, f *fakeAPI) *Ollama {
	c := NewOllama(f.start(t)+"/", "tiny:1b", 5*time.Second)
	c.retryPolicy = fastRetries()
	return c
}

func TestOllamaSendsStructuredRequest(t *testing.T) {
	f := &fakeAPI{replies: []reply{ollamaOK(`{"headline":"Meet Bulbasaur!"}`)}}
	c := newTestOllama(t, f)
	var out answer
	require.NoError(t, c.ChatJSON(t.Context(), "be brief", "facts", schema, &out))
	require.Equal(t, "Meet Bulbasaur!", out.Headline)
	require.Equal(t, "ollama/tiny:1b", c.Name())

	require.Equal(t, "/api/chat", f.requests[0].URL.Path)
	body := f.bodies[0]
	require.Equal(t, "tiny:1b", body["model"])
	require.Equal(t, false, body["stream"])
	require.Equal(t, false, body["think"])
	require.Equal(t, "object", body["format"].(map[string]any)["type"])
	require.InDelta(t, 0.4, body["options"].(map[string]any)["temperature"], 0.001)
	require.Len(t, body["messages"], 2)
}

func TestOllamaRetriesServerErrorsAndBadOutput(t *testing.T) {
	f := &fakeAPI{replies: []reply{
		{status: http.StatusInternalServerError, body: `{"error":"llama runner process has terminated"}`},
		ollamaOK(`{"headline": "unterminated`),
		ollamaOK(`{"headline":"Third time lucky"}`),
	}}
	var out answer
	require.NoError(t, newTestOllama(t, f).ChatJSON(t.Context(), "s", "u", schema, &out))
	require.Equal(t, "Third time lucky", out.Headline)
	require.Equal(t, 3, f.calls())
}

func TestOllamaGivesUpAfterMaxRetries(t *testing.T) {
	f := &fakeAPI{replies: []reply{{status: http.StatusServiceUnavailable, body: `{"error":"busy"}`}}}
	err := newTestOllama(t, f).ChatJSON(t.Context(), "s", "u", schema, &answer{})
	var statusErr *StatusError
	require.ErrorAs(t, err, &statusErr)
	require.Equal(t, "busy", statusErr.Message)
	require.Equal(t, 3, f.calls(), "one call plus two retries")
}

func TestOllamaDoesNotRetryClientErrors(t *testing.T) {
	f := &fakeAPI{replies: []reply{{status: http.StatusNotFound, body: `{"error":"model \"tiny:1b\" not found, try pulling it first"}`}}}
	err := newTestOllama(t, f).ChatJSON(t.Context(), "s", "u", schema, &answer{})
	require.ErrorContains(t, err, "try pulling it first")
	require.Equal(t, 1, f.calls())
}

func TestOllamaRejectsTruncatedOutput(t *testing.T) {
	raw, _ := json.Marshal(ollamaResponse{Message: ollamaMessage{Content: `{"headline":"x"}`}, DoneReason: "length"})
	f := &fakeAPI{replies: []reply{{status: http.StatusOK, body: string(raw)}}}
	c := newTestOllama(t, f)
	c.MaxRetries = 0
	require.ErrorIs(t, c.ChatJSON(t.Context(), "s", "u", schema, &answer{}), errBadOutput)
}
