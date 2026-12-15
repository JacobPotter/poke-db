// Package llm calls a local Ollama server for structured (JSON schema) output.
// It uses Ollama's REST API directly, so it needs no SDK.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// DefaultModel is small and fast: a fact sheet doesn't need a big model.
const DefaultModel = "llama3.2:1b"

// maxResponseBytes caps what is read from Ollama.
const maxResponseBytes = 1 << 20

// Client calls Ollama's /api/chat endpoint.
type Client struct {
	BaseURL string
	Model   string
	HTTP    *http.Client
	// MaxRetries is how many times a failed call is repeated: on a transport
	// error, a 5xx or 429, or a reply that isn't valid JSON for the target.
	MaxRetries int
	// RetryDelay is the wait before the first retry; it doubles each time.
	RetryDelay time.Duration
	// Temperature trades consistency for variety. Small models stick to the
	// facts they're given noticeably better below the usual 0.7-0.8.
	Temperature float64
}

// NewClient returns a client with the defaults used in production.
func NewClient(baseURL, model string, timeout time.Duration) *Client {
	return &Client{
		BaseURL:     strings.TrimRight(baseURL, "/"),
		Model:       model,
		HTTP:        &http.Client{Timeout: timeout, Transport: otelhttp.NewTransport(http.DefaultTransport)},
		MaxRetries:  2,
		RetryDelay:  2 * time.Second,
		Temperature: 0.4,
	}
}

// ClientFromEnv reads OLLAMA_URL, OLLAMA_MODEL and OLLAMA_TIMEOUT. It returns
// nil and no error when OLLAMA_URL is unset.
func ClientFromEnv(getenv func(string) string) (*Client, error) {
	base := strings.TrimSpace(getenv("OLLAMA_URL"))
	if base == "" {
		return nil, nil
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("OLLAMA_URL must be an absolute http(s) URL such as http://192.168.0.213:11434")
	}
	model := strings.TrimSpace(getenv("OLLAMA_MODEL"))
	if model == "" {
		model = DefaultModel
	}
	timeout := 3 * time.Minute
	if v := strings.TrimSpace(getenv("OLLAMA_TIMEOUT")); v != "" {
		timeout, err = time.ParseDuration(v)
		if err != nil || timeout < time.Second {
			return nil, errors.New("OLLAMA_TIMEOUT must be a duration of at least 1s, such as 3m")
		}
	}
	return NewClient(base, model, timeout), nil
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string          `json:"model"`
	Messages []chatMessage   `json:"messages"`
	Stream   bool            `json:"stream"`
	Think    bool            `json:"think"`
	Format   json.RawMessage `json:"format,omitempty"`
	Options  map[string]any  `json:"options,omitempty"`
}

type chatResponse struct {
	Message    chatMessage `json:"message"`
	Done       bool        `json:"done"`
	DoneReason string      `json:"done_reason"`
}

// StatusError is a non-2xx reply from Ollama.
type StatusError struct {
	StatusCode int
	Message    string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("ollama: HTTP %d: %s", e.StatusCode, e.Message)
}

func (e *StatusError) retryable() bool {
	return e.StatusCode >= 500 || e.StatusCode == http.StatusTooManyRequests
}

// errBadOutput marks a reply that didn't decode into the target.
var errBadOutput = errors.New("ollama: reply is not valid JSON for the schema")

// ChatJSON asks the model to answer user under system, constrained to schema
// (a JSON Schema object), and decodes the answer into out.
func (c *Client) ChatJSON(ctx context.Context, system, user string, schema json.RawMessage, out any) error {
	body, err := json.Marshal(chatRequest{
		Model: c.Model,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
		Stream:  false,
		Think:   false,
		Format:  schema,
		Options: map[string]any{"temperature": c.Temperature},
	})
	if err != nil {
		return fmt.Errorf("ollama: encode request: %w", err)
	}

	delay := c.RetryDelay
	for attempt := 0; ; attempt++ {
		err = c.chatOnce(ctx, body, out)
		if err == nil || attempt >= c.MaxRetries || !retryable(err) || ctx.Err() != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return errors.Join(err, context.Cause(ctx))
		case <-time.After(delay):
		}
		delay *= 2
	}
}

func retryable(err error) bool {
	if statusErr, ok := errors.AsType[*StatusError](err); ok {
		return statusErr.retryable()
	}
	// Transport errors and malformed output are worth another try.
	return true
}

func (c *Client) chatOnce(ctx context.Context, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("ollama: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("ollama: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("ollama: read reply: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var apiErr struct {
			Error string `json:"error"`
		}
		message := strings.TrimSpace(string(raw))
		if json.Unmarshal(raw, &apiErr) == nil && apiErr.Error != "" {
			message = apiErr.Error
		}
		return &StatusError{StatusCode: resp.StatusCode, Message: message}
	}
	var chat chatResponse
	if err := json.Unmarshal(raw, &chat); err != nil {
		return fmt.Errorf("ollama: decode reply: %w", err)
	}
	if chat.DoneReason == "length" {
		return fmt.Errorf("%w: output was cut off", errBadOutput)
	}
	if err := json.Unmarshal([]byte(chat.Message.Content), out); err != nil {
		return fmt.Errorf("%w: %v", errBadOutput, err)
	}
	return nil
}
