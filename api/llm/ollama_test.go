package llm

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type answer struct {
	Headline string `json:"headline"`
}

var schema = json.RawMessage(`{"type":"object","properties":{"headline":{"type":"string"}},"required":["headline"]}`)

// fakeOllama replies with each of replies in turn (status, body), repeating
// the last one, and records every request body.
func fakeOllama(t *testing.T, replies ...[2]any) (*Client, *atomic.Int32, *[]chatRequest) {
	t.Helper()
	var calls atomic.Int32
	var requests []chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api/chat", r.URL.Path)
		raw, _ := io.ReadAll(r.Body)
		var req chatRequest
		require.NoError(t, json.Unmarshal(raw, &req))
		requests = append(requests, req)
		i := int(calls.Add(1)) - 1
		reply := replies[min(i, len(replies)-1)]
		w.WriteHeader(reply[0].(int))
		_, _ = io.WriteString(w, reply[1].(string))
	}))
	t.Cleanup(srv.Close)
	c := NewClient(srv.URL+"/", "tiny:1b", 5*time.Second)
	c.RetryDelay = time.Millisecond
	return c, &calls, &requests
}

func ok(content string) [2]any {
	raw, _ := json.Marshal(chatResponse{Message: chatMessage{Role: "assistant", Content: content}, Done: true, DoneReason: "stop"})
	return [2]any{http.StatusOK, string(raw)}
}

func TestChatJSONSendsStructuredRequest(t *testing.T) {
	c, calls, requests := fakeOllama(t, ok(`{"headline":"Meet Bulbasaur!"}`))
	var out answer
	require.NoError(t, c.ChatJSON(t.Context(), "be brief", "facts", schema, &out))
	require.Equal(t, "Meet Bulbasaur!", out.Headline)
	require.EqualValues(t, 1, calls.Load())

	req := (*requests)[0]
	require.Equal(t, "tiny:1b", req.Model)
	require.False(t, req.Stream)
	require.False(t, req.Think)
	require.JSONEq(t, string(schema), string(req.Format))
	require.Equal(t, []chatMessage{{Role: "system", Content: "be brief"}, {Role: "user", Content: "facts"}}, req.Messages)
	require.InDelta(t, 0.4, req.Options["temperature"], 0.001)
}

func TestChatJSONRetriesServerErrorsAndBadOutput(t *testing.T) {
	c, calls, _ := fakeOllama(t,
		[2]any{http.StatusInternalServerError, `{"error":"llama runner process has terminated"}`},
		ok(`{"headline": "unterminated`),
		ok(`{"headline":"Third time lucky"}`),
	)
	var out answer
	require.NoError(t, c.ChatJSON(t.Context(), "s", "u", schema, &out))
	require.Equal(t, "Third time lucky", out.Headline)
	require.EqualValues(t, 3, calls.Load())
}

func TestChatJSONGivesUpAfterMaxRetries(t *testing.T) {
	c, calls, _ := fakeOllama(t, [2]any{http.StatusServiceUnavailable, `{"error":"busy"}`})
	err := c.ChatJSON(t.Context(), "s", "u", schema, &answer{})
	var statusErr *StatusError
	require.ErrorAs(t, err, &statusErr)
	require.Equal(t, "busy", statusErr.Message)
	require.EqualValues(t, 3, calls.Load(), "one call plus two retries")
}

func TestChatJSONDoesNotRetryClientErrors(t *testing.T) {
	c, calls, _ := fakeOllama(t, [2]any{http.StatusNotFound, `{"error":"model \"tiny:1b\" not found, try pulling it first"}`})
	err := c.ChatJSON(t.Context(), "s", "u", schema, &answer{})
	require.ErrorContains(t, err, "try pulling it first")
	require.EqualValues(t, 1, calls.Load())
}

func TestChatJSONRejectsTruncatedOutput(t *testing.T) {
	raw, _ := json.Marshal(chatResponse{Message: chatMessage{Content: `{"headline":"x"}`}, DoneReason: "length"})
	c, _, _ := fakeOllama(t, [2]any{http.StatusOK, string(raw)})
	c.MaxRetries = 0
	require.ErrorIs(t, c.ChatJSON(t.Context(), "s", "u", schema, &answer{}), errBadOutput)
}

func TestClientFromEnv(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(name string) string { return vars[name] }
	}
	c, err := ClientFromEnv(env(nil))
	require.NoError(t, err)
	require.Nil(t, c)

	c, err = ClientFromEnv(env(map[string]string{"OLLAMA_URL": "http://192.168.0.213:11434/"}))
	require.NoError(t, err)
	require.Equal(t, "http://192.168.0.213:11434", c.BaseURL)
	require.Equal(t, DefaultModel, c.Model)
	require.Equal(t, 3*time.Minute, c.HTTP.Timeout)

	c, err = ClientFromEnv(env(map[string]string{"OLLAMA_URL": "http://ollama:11434", "OLLAMA_MODEL": "qwen2.5:0.5b", "OLLAMA_TIMEOUT": "90s"}))
	require.NoError(t, err)
	require.Equal(t, "qwen2.5:0.5b", c.Model)
	require.Equal(t, 90*time.Second, c.HTTP.Timeout)

	for _, bad := range []map[string]string{
		{"OLLAMA_URL": "webwizards-lab-1:11434"},
		{"OLLAMA_URL": "http://ollama:11434", "OLLAMA_TIMEOUT": "soon"},
	} {
		_, err := ClientFromEnv(env(bad))
		require.Error(t, err)
	}
}
