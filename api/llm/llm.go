// Package llm gets JSON that matches a schema from a language model. It
// supports a local Ollama server and two hosted APIs, Anthropic (Claude) and
// Google (Gemini), each through its own structured-output feature and plain
// net/http, so it needs no SDKs.
package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// Provider asks a model for JSON matching schema (a JSON Schema object) and
// decodes the answer into out.
type Provider interface {
	ChatJSON(ctx context.Context, system, user string, schema json.RawMessage, out any) error
	// Name identifies the provider and model, e.g. "anthropic/claude-haiku-5-5".
	Name() string
}

// Provider names for LLM_PROVIDER.
const (
	ProviderOllama    = "ollama"
	ProviderAnthropic = "anthropic"
	ProviderGemini    = "gemini"
)

// Default models: the fastest, cheapest model of each provider that follows a
// JSON schema well. A fact sheet doesn't need a big model.
const (
	DefaultOllamaModel    = "llama3.2:1b"
	DefaultAnthropicModel = "claude-haiku-5-5"
	DefaultGeminiModel    = "gemini-3.5-flash-lite"
)

const (
	defaultTimeout = 3 * time.Minute
	// maxResponseBytes caps what is read from any provider.
	maxResponseBytes = 1 << 20
	// maxRetryAfter caps how long a Retry-After header can make us wait.
	maxRetryAfter = time.Minute
)

// FromEnv builds the provider named by LLM_PROVIDER (default ollama):
//
//	ollama     OLLAMA_URL, e.g. http://localhost:11434
//	anthropic  ANTHROPIC_API_KEY
//	gemini     GEMINI_API_KEY
//
// LLM_MODEL overrides the provider's default model and LLM_TIMEOUT (default
// 3m) limits one call. For ollama, an unset OLLAMA_URL returns nil and no
// error, meaning no model is configured; a hosted provider without its key is
// an error. Errors name variables but never include their values.
func FromEnv(getenv func(string) string) (Provider, error) {
	get := func(name string) string { return strings.TrimSpace(getenv(name)) }

	timeout := defaultTimeout
	if v := get("LLM_TIMEOUT"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < time.Second {
			return nil, errors.New("LLM_TIMEOUT must be a duration of at least 1s, such as 3m")
		}
		timeout = d
	}
	model := get("LLM_MODEL")
	withDefault := func(fallback string) string {
		if model == "" {
			return fallback
		}
		return model
	}

	switch provider := strings.ToLower(get("LLM_PROVIDER")); provider {
	// Ollama is the default, so an unset LLM_PROVIDER keeps the behaviour from
	// before hosted providers existed.
	case "", ProviderOllama:
		base := get("OLLAMA_URL")
		// No URL is not an error: the newsletter command can still re-send an
		// issue that is already saved, and only fails if it must write one.
		if base == "" {
			return nil, nil
		}
		// Catch a bare host or a typo here, rather than on the first request.
		if u, err := url.Parse(base); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, errors.New("OLLAMA_URL must be an absolute http(s) URL such as http://localhost:11434")
		}
		return NewOllama(base, withDefault(DefaultOllamaModel), timeout), nil
	// Hosted providers: choosing one is an explicit request to use it, so a
	// missing key is a configuration error, not "no model".
	case ProviderAnthropic:
		key := get("ANTHROPIC_API_KEY")
		if key == "" {
			return nil, errors.New("LLM_PROVIDER is anthropic, so ANTHROPIC_API_KEY is required")
		}
		return NewAnthropic(key, withDefault(DefaultAnthropicModel), timeout), nil
	case ProviderGemini:
		key := get("GEMINI_API_KEY")
		if key == "" {
			return nil, errors.New("LLM_PROVIDER is gemini, so GEMINI_API_KEY is required")
		}
		return NewGemini(key, withDefault(DefaultGeminiModel), timeout), nil
	// Name the valid values, not the invalid one, which could be anything.
	default:
		return nil, fmt.Errorf("LLM_PROVIDER must be %s, %s or %s", ProviderOllama, ProviderAnthropic, ProviderGemini)
	}
}

// retryPolicy is shared by every provider.
type retryPolicy struct {
	// MaxRetries is how many times a failed call is repeated: on a transport
	// error, a 429 or 5xx (including Anthropic's 529), or a reply that isn't
	// valid JSON for the target.
	MaxRetries int
	// RetryDelay is the wait before the first retry; it doubles each time. A
	// Retry-After header, when longer, wins.
	RetryDelay time.Duration
}

func defaultRetryPolicy() retryPolicy {
	return retryPolicy{MaxRetries: 2, RetryDelay: 2 * time.Second}
}

func newHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: otelhttp.NewTransport(http.DefaultTransport)}
}

// run calls once until it succeeds, fails permanently or runs out of retries.
func (p retryPolicy) run(ctx context.Context, once func() error) error {
	delay := p.RetryDelay
	for attempt := 0; ; attempt++ {
		err := once()
		if err == nil || attempt >= p.MaxRetries || !retryable(err) || ctx.Err() != nil {
			return err
		}
		wait := delay
		if statusErr, ok := errors.AsType[*StatusError](err); ok && statusErr.RetryAfter > wait {
			wait = min(statusErr.RetryAfter, maxRetryAfter)
		}
		select {
		case <-ctx.Done():
			return errors.Join(err, context.Cause(ctx))
		case <-time.After(wait):
		}
		delay *= 2
	}
}

// StatusError is a non-2xx reply from a provider.
type StatusError struct {
	Provider   string
	StatusCode int
	Message    string
	RetryAfter time.Duration
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s: HTTP %d: %s", e.Provider, e.StatusCode, e.Message)
}

// errBadOutput marks a reply that didn't decode into the target, or was cut
// off. Another try may well succeed.
var errBadOutput = errors.New("llm: reply is not valid JSON for the schema")

// ErrRefused means the provider declined to answer (a safety refusal or a
// blocked prompt). Retrying the same request won't help.
var ErrRefused = errors.New("llm: the model declined to answer")

func retryable(err error) bool {
	if errors.Is(err, ErrRefused) {
		return false
	}
	if statusErr, ok := errors.AsType[*StatusError](err); ok {
		return statusErr.StatusCode >= 500 || statusErr.StatusCode == http.StatusTooManyRequests
	}
	// Transport errors and malformed output are worth another try.
	return true
}

// postJSON sends body and returns the reply body, or a *StatusError whose
// message comes from errorMessage (falling back to the raw reply).
func postJSON(ctx context.Context, client *http.Client, provider, endpoint string, headers map[string]string,
	body []byte, errorMessage func([]byte) string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(body)))
	if err != nil {
		return nil, fmt.Errorf("%s: build request: %w", provider, err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		// Don't wrap with the URL: Gemini's could carry a key in other setups.
		return nil, fmt.Errorf("%s: %w", provider, errors.Unwrap(err))
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("%s: read reply: %w", provider, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		message := strings.TrimSpace(errorMessage(raw))
		if message == "" {
			message = strings.TrimSpace(string(raw))
		}
		return nil, &StatusError{
			Provider:   provider,
			StatusCode: resp.StatusCode,
			Message:    truncate(message, 300),
			RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After")),
		}
	}
	return raw, nil
}

func parseRetryAfter(v string) time.Duration {
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return max(0, time.Until(t))
	}
	return 0
}

// decodeOutput unmarshals the model's text into out.
func decodeOutput(text string, out any) error {
	if err := json.Unmarshal([]byte(strings.TrimSpace(text)), out); err != nil {
		return fmt.Errorf("%w: %v", errBadOutput, err)
	}
	return nil
}

func truncate(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return s[:limit] + "…"
}
