package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	anthropicBaseURL = "https://api.anthropic.com"
	anthropicVersion = "2026-10-21"
	// anthropicMaxTokens leaves room for adaptive thinking before the answer;
	// the answer itself is a few hundred tokens.
	anthropicMaxTokens = 16000
)

// Anthropic calls Claude through the Messages API with structured output
// (output_config.format), which guarantees the reply matches the schema.
type Anthropic struct {
	BaseURL string
	APIKey  string
	Model   string
	HTTP    *http.Client
	retryPolicy
	// Effort sets how much the model thinks. A fact sheet is routine work,
	// so "low" keeps it fast and cheap. Leave it empty for models that don't
	// accept effort.
	Effort string
}

var _ Provider = (*Anthropic)(nil)

// NewAnthropic returns a client with the defaults used in production.
func NewAnthropic(apiKey, model string, timeout time.Duration) *Anthropic {
	return &Anthropic{
		BaseURL:     anthropicBaseURL,
		APIKey:      apiKey,
		Model:       model,
		HTTP:        newHTTPClient(timeout),
		retryPolicy: defaultRetryPolicy(),
		Effort:      "low",
	}
}

// Name reports the provider and model.
func (c *Anthropic) Name() string { return ProviderAnthropic + "/" + c.Model }

type anthropicMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type anthropicFormat struct {
	Type   string          `json:"type"`
	Schema json.RawMessage `json:"schema"`
}

type anthropicOutputConfig struct {
	Effort string          `json:"effort,omitempty"`
	Format anthropicFormat `json:"format"`
}

// anthropicRequest sends no sampling parameters: current models reject
// non-default temperature.
type anthropicRequest struct {
	Model        string                `json:"model"`
	MaxTokens    int                   `json:"max_tokens"`
	System       string                `json:"system,omitempty"`
	Messages     []anthropicMessage    `json:"messages"`
	OutputConfig anthropicOutputConfig `json:"output_config"`
}

type anthropicResponse struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	StopReason  string `json:"stop_reason"`
	StopDetails *struct {
		Category    string `json:"category"`
		Explanation string `json:"explanation"`
	} `json:"stop_details"`
}

// ChatJSON implements Provider.
func (c *Anthropic) ChatJSON(ctx context.Context, system, user string, schema json.RawMessage, out any) error {
	body, err := json.Marshal(anthropicRequest{
		Model:     c.Model,
		MaxTokens: anthropicMaxTokens,
		System:    system,
		Messages:  []anthropicMessage{{Role: "user", Content: user}},
		OutputConfig: anthropicOutputConfig{
			Effort: c.Effort,
			Format: anthropicFormat{Type: "json_schema", Schema: schema},
		},
	})
	if err != nil {
		return fmt.Errorf("anthropic: encode request: %w", err)
	}
	headers := map[string]string{
		"x-api-key":         c.APIKey,
		"anthropic-version": anthropicVersion,
	}
	return c.run(ctx, func() error {
		raw, err := postJSON(ctx, c.HTTP, ProviderAnthropic, c.BaseURL+"/v1/messages", headers, body, anthropicError)
		if err != nil {
			return err
		}
		var msg anthropicResponse
		if err := json.Unmarshal(raw, &msg); err != nil {
			return fmt.Errorf("anthropic: decode reply: %w", err)
		}
		switch msg.StopReason {
		case "refusal":
			category := "unspecified"
			if msg.StopDetails != nil && msg.StopDetails.Category != "" {
				category = msg.StopDetails.Category
			}
			return fmt.Errorf("%w (anthropic refusal, category %s)", ErrRefused, category)
		case "max_tokens":
			return fmt.Errorf("%w: output was cut off", errBadOutput)
		}
		// Thinking blocks come first; the answer is the text block.
		var text strings.Builder
		for _, block := range msg.Content {
			if block.Type == "text" {
				text.WriteString(block.Text)
			}
		}
		return decodeOutput(text.String(), out)
	})
}

func anthropicError(raw []byte) string {
	var apiErr struct {
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &apiErr) != nil || apiErr.Error.Message == "" {
		return ""
	}
	return apiErr.Error.Type + ": " + apiErr.Error.Message
}
