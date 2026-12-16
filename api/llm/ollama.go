package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Ollama calls a local Ollama server's /api/chat with a JSON schema as the
// response format.
type Ollama struct {
	BaseURL string
	Model   string
	HTTP    *http.Client
	retryPolicy
	// Temperature trades consistency for variety. Small models stick to the
	// facts they're given noticeably better below the usual 0.7-0.8.
	Temperature float64
}

var _ Provider = (*Ollama)(nil)

// NewOllama returns a client with the defaults used in production.
func NewOllama(baseURL, model string, timeout time.Duration) *Ollama {
	return &Ollama{
		BaseURL:     strings.TrimRight(baseURL, "/"),
		Model:       model,
		HTTP:        newHTTPClient(timeout),
		retryPolicy: defaultRetryPolicy(),
		Temperature: 0.4,
	}
}

// Name reports the provider and model.
func (c *Ollama) Name() string { return ProviderOllama + "/" + c.Model }

type ollamaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaRequest struct {
	Model    string          `json:"model"`
	Messages []ollamaMessage `json:"messages"`
	Stream   bool            `json:"stream"`
	Think    bool            `json:"think"`
	Format   json.RawMessage `json:"format,omitempty"`
	Options  map[string]any  `json:"options,omitempty"`
}

type ollamaResponse struct {
	Message    ollamaMessage `json:"message"`
	Done       bool          `json:"done"`
	DoneReason string        `json:"done_reason"`
}

// ChatJSON implements Provider.
func (c *Ollama) ChatJSON(ctx context.Context, system, user string, schema json.RawMessage, out any) error {
	body, err := json.Marshal(ollamaRequest{
		Model: c.Model,
		Messages: []ollamaMessage{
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
	return c.run(ctx, func() error {
		raw, err := postJSON(ctx, c.HTTP, ProviderOllama, c.BaseURL+"/api/chat", nil, body, ollamaError)
		if err != nil {
			return err
		}
		var chat ollamaResponse
		if err := json.Unmarshal(raw, &chat); err != nil {
			return fmt.Errorf("ollama: decode reply: %w", err)
		}
		if chat.DoneReason == "length" {
			return fmt.Errorf("%w: output was cut off", errBadOutput)
		}
		return decodeOutput(chat.Message.Content, out)
	})
}

func ollamaError(raw []byte) string {
	var apiErr struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(raw, &apiErr)
	return apiErr.Error
}
