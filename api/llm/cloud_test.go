package llm

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func newTestAnthropic(t *testing.T, f *fakeAPI) *Anthropic {
	c := NewAnthropic("sk-ant-test", DefaultAnthropicModel, 5*time.Second)
	c.BaseURL = f.start(t)
	c.retryPolicy = fastRetries()
	return c
}

func TestAnthropicSendsStructuredRequest(t *testing.T) {
	f := &fakeAPI{replies: []reply{{status: http.StatusOK, body: `{
		"content": [{"type": "thinking", "thinking": ""}, {"type": "text", "text": "{\"headline\":\"Meet Pikachu!\"}"}],
		"stop_reason": "end_turn", "stop_details": null}`}}}
	c := newTestAnthropic(t, f)
	var out answer
	require.NoError(t, c.ChatJSON(t.Context(), "be brief", "facts", schema, &out))
	require.Equal(t, "Meet Pikachu!", out.Headline, "the thinking block is skipped")
	require.Equal(t, "anthropic/claude-haiku-5-5", c.Name())

	req := f.requests[0]
	require.Equal(t, "/v1/messages", req.URL.Path)
	require.Equal(t, "sk-ant-test", req.Header.Get("x-api-key"))
	require.Equal(t, "2026-10-21", req.Header.Get("anthropic-version"))
	body := f.bodies[0]
	require.Equal(t, "claude-haiku-5-5", body["model"])
	require.Equal(t, "be brief", body["system"])
	require.EqualValues(t, 16000, body["max_tokens"])
	require.NotContains(t, body, "temperature", "current models reject sampling parameters")
	outputConfig := body["output_config"].(map[string]any)
	require.Equal(t, "low", outputConfig["effort"])
	format := outputConfig["format"].(map[string]any)
	require.Equal(t, "json_schema", format["type"])
	require.Equal(t, false, format["schema"].(map[string]any)["additionalProperties"])
	require.Equal(t, []any{map[string]any{"role": "user", "content": "facts"}}, body["messages"])
}

func TestAnthropicRetriesOverloadedHonoringRetryAfter(t *testing.T) {
	f := &fakeAPI{replies: []reply{
		{status: 529, body: `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`},
		{status: http.StatusTooManyRequests, body: `{"type":"error","error":{"type":"rate_limit_error","message":"slow down"}}`,
			headers: map[string]string{"Retry-After": "1"}},
		{status: http.StatusOK, body: `{"content":[{"type":"text","text":"{\"headline\":\"ok\"}"}],"stop_reason":"end_turn"}`},
	}}
	started := time.Now()
	var out answer
	require.NoError(t, newTestAnthropic(t, f).ChatJSON(t.Context(), "s", "u", schema, &out))
	require.Equal(t, 3, f.calls())
	require.GreaterOrEqual(t, time.Since(started), time.Second, "Retry-After wins over the short backoff")
}

func TestAnthropicErrors(t *testing.T) {
	f := &fakeAPI{replies: []reply{{status: http.StatusUnauthorized,
		body: `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`}}}
	err := newTestAnthropic(t, f).ChatJSON(t.Context(), "s", "u", schema, &answer{})
	require.EqualError(t, err, "anthropic: HTTP 401: authentication_error: invalid x-api-key")
	require.NotContains(t, err.Error(), "sk-ant-test")
	require.Equal(t, 1, f.calls())

	f = &fakeAPI{replies: []reply{{status: http.StatusOK,
		body: `{"content":[],"stop_reason":"refusal","stop_details":{"type":"refusal","category":"cyber"}}`}}}
	err = newTestAnthropic(t, f).ChatJSON(t.Context(), "s", "u", schema, &answer{})
	require.ErrorIs(t, err, ErrRefused)
	require.ErrorContains(t, err, "cyber")
	require.Equal(t, 1, f.calls(), "a refusal isn't retried")

	f = &fakeAPI{replies: []reply{{status: http.StatusOK,
		body: `{"content":[{"type":"text","text":"{\"headline\":"}],"stop_reason":"max_tokens"}`}}}
	c := newTestAnthropic(t, f)
	c.MaxRetries = 0
	require.ErrorIs(t, c.ChatJSON(t.Context(), "s", "u", schema, &answer{}), errBadOutput)
}

func newTestGemini(t *testing.T, f *fakeAPI) *Gemini {
	c := NewGemini("gemini-test-key", DefaultGeminiModel, 5*time.Second)
	c.BaseURL = f.start(t)
	c.retryPolicy = fastRetries()
	return c
}

func TestGeminiSendsStructuredRequest(t *testing.T) {
	f := &fakeAPI{replies: []reply{{status: http.StatusOK, body: `{"candidates":[{"content":{"role":"model","parts":[
		{"text":"thinking...","thought":true},{"text":"{\"headline\":"},{"text":"\"Meet Eevee!\"}"}]},"finishReason":"STOP"}]}`}}}
	c := newTestGemini(t, f)
	var out answer
	require.NoError(t, c.ChatJSON(t.Context(), "be brief", "facts", schema, &out))
	require.Equal(t, "Meet Eevee!", out.Headline, "thought parts are skipped and text parts joined")
	require.Equal(t, "gemini/gemini-3.5-flash-lite", c.Name())

	req := f.requests[0]
	require.Equal(t, "/v1beta/models/gemini-3.5-flash-lite:generateContent", req.URL.Path)
	require.Empty(t, req.URL.RawQuery, "the key never goes in the URL")
	require.Equal(t, "gemini-test-key", req.Header.Get("x-goog-api-key"))
	body := f.bodies[0]
	require.Equal(t, map[string]any{"parts": []any{map[string]any{"text": "be brief"}}}, body["systemInstruction"])
	config := body["generationConfig"].(map[string]any)
	require.Equal(t, "application/json", config["responseMimeType"])
	require.Equal(t, "object", config["responseJsonSchema"].(map[string]any)["type"])
}

func TestGeminiErrors(t *testing.T) {
	f := &fakeAPI{replies: []reply{
		{status: http.StatusServiceUnavailable, body: `{"error":{"code":503,"message":"The model is overloaded.","status":"UNAVAILABLE"}}`},
		{status: http.StatusOK, body: `{"candidates":[{"content":{"parts":[{"text":"{\"headline\":\"ok\"}"}]},"finishReason":"STOP"}]}`},
	}}
	require.NoError(t, newTestGemini(t, f).ChatJSON(t.Context(), "s", "u", schema, &answer{}))
	require.Equal(t, 2, f.calls())

	f = &fakeAPI{replies: []reply{{status: http.StatusBadRequest,
		body: `{"error":{"code":400,"message":"API key not valid.","status":"INVALID_ARGUMENT"}}`}}}
	err := newTestGemini(t, f).ChatJSON(t.Context(), "s", "u", schema, &answer{})
	require.EqualError(t, err, "gemini: HTTP 400: INVALID_ARGUMENT: API key not valid.")
	require.Equal(t, 1, f.calls())

	for _, body := range []string{
		`{"promptFeedback":{"blockReason":"SAFETY"}}`,
		`{"candidates":[{"content":{"parts":[]},"finishReason":"SAFETY"}]}`,
	} {
		f = &fakeAPI{replies: []reply{{status: http.StatusOK, body: body}}}
		require.ErrorIs(t, newTestGemini(t, f).ChatJSON(t.Context(), "s", "u", schema, &answer{}), ErrRefused, body)
		require.Equal(t, 1, f.calls())
	}

	f = &fakeAPI{replies: []reply{{status: http.StatusOK, body: `{"candidates":[{"content":{"parts":[{"text":"{"}]},"finishReason":"MAX_TOKENS"}]}`}}}
	c := newTestGemini(t, f)
	c.MaxRetries = 0
	require.ErrorIs(t, c.ChatJSON(t.Context(), "s", "u", schema, &answer{}), errBadOutput)
}

func TestFromEnv(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(name string) string { return vars[name] }
	}

	p, err := FromEnv(env(nil))
	require.NoError(t, err)
	require.Nil(t, p, "no provider configured")

	p, err = FromEnv(env(map[string]string{"OLLAMA_URL": "http://192.168.0.213:11434/"}))
	require.NoError(t, err)
	require.Equal(t, "ollama/llama3.2:1b", p.Name())
	require.Equal(t, "http://192.168.0.213:11434", p.(*Ollama).BaseURL)
	require.Equal(t, 3*time.Minute, p.(*Ollama).HTTP.Timeout)

	p, err = FromEnv(env(map[string]string{"LLM_PROVIDER": "Anthropic", "ANTHROPIC_API_KEY": "k"}))
	require.NoError(t, err)
	require.Equal(t, "anthropic/claude-haiku-5-5", p.Name())

	p, err = FromEnv(env(map[string]string{
		"LLM_PROVIDER": "gemini", "GEMINI_API_KEY": "k", "LLM_MODEL": "gemini-3.6-flash", "LLM_TIMEOUT": "90s",
	}))
	require.NoError(t, err)
	require.Equal(t, "gemini/gemini-3.6-flash", p.Name())
	require.Equal(t, 90*time.Second, p.(*Gemini).HTTP.Timeout)

	for _, bad := range []map[string]string{
		{"OLLAMA_URL": "webwizards-lab-1:11434"},
		{"OLLAMA_URL": "http://ollama:11434", "LLM_TIMEOUT": "soon"},
		{"LLM_PROVIDER": "anthropic"},
		{"LLM_PROVIDER": "gemini", "ANTHROPIC_API_KEY": "k"},
		{"LLM_PROVIDER": "openai"},
	} {
		_, err := FromEnv(env(bad))
		require.Error(t, err, bad)
	}
}
