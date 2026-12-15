package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const geminiBaseURL = "https://generativelanguage.googleapis.com"

// Gemini calls generateContent with a JSON schema as the response format.
// It sends no thinking or sampling settings, so each model uses its own
// defaults (Flash-Lite thinks minimally).
type Gemini struct {
	BaseURL string
	APIKey  string
	Model   string
	HTTP    *http.Client
	retryPolicy
}

var _ Provider = (*Gemini)(nil)

// NewGemini returns a client with the defaults used in production.
func NewGemini(apiKey, model string, timeout time.Duration) *Gemini {
	return &Gemini{
		BaseURL:     geminiBaseURL,
		APIKey:      apiKey,
		Model:       model,
		HTTP:        newHTTPClient(timeout),
		retryPolicy: defaultRetryPolicy(),
	}
}

// Name reports the provider and model.
func (c *Gemini) Name() string { return ProviderGemini + "/" + c.Model }

type geminiPart struct {
	Text    string `json:"text,omitempty"`
	Thought bool   `json:"thought,omitempty"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiRequest struct {
	SystemInstruction geminiContent   `json:"systemInstruction"`
	Contents          []geminiContent `json:"contents"`
	GenerationConfig  struct {
		ResponseMimeType   string          `json:"responseMimeType"`
		ResponseJSONSchema json.RawMessage `json:"responseJsonSchema"`
	} `json:"generationConfig"`
}

type geminiResponse struct {
	Candidates []struct {
		Content      geminiContent `json:"content"`
		FinishReason string        `json:"finishReason"`
	} `json:"candidates"`
	PromptFeedback *struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
}

// ChatJSON implements Provider.
func (c *Gemini) ChatJSON(ctx context.Context, system, user string, schema json.RawMessage, out any) error {
	req := geminiRequest{
		SystemInstruction: geminiContent{Parts: []geminiPart{{Text: system}}},
		Contents:          []geminiContent{{Role: "user", Parts: []geminiPart{{Text: user}}}},
	}
	req.GenerationConfig.ResponseMimeType = "application/json"
	req.GenerationConfig.ResponseJSONSchema = schema
	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("gemini: encode request: %w", err)
	}
	endpoint := c.BaseURL + "/v1beta/models/" + url.PathEscape(c.Model) + ":generateContent"
	// The key goes in a header, never the URL, so it can't reach logs or traces.
	headers := map[string]string{"x-goog-api-key": c.APIKey}
	return c.run(ctx, func() error {
		raw, err := postJSON(ctx, c.HTTP, ProviderGemini, endpoint, headers, body, geminiError)
		if err != nil {
			return err
		}
		var resp geminiResponse
		if err := json.Unmarshal(raw, &resp); err != nil {
			return fmt.Errorf("gemini: decode reply: %w", err)
		}
		if resp.PromptFeedback != nil && resp.PromptFeedback.BlockReason != "" {
			return fmt.Errorf("%w (gemini blocked the prompt: %s)", ErrRefused, resp.PromptFeedback.BlockReason)
		}
		if len(resp.Candidates) == 0 {
			return fmt.Errorf("%w: no candidates", errBadOutput)
		}
		candidate := resp.Candidates[0]
		switch candidate.FinishReason {
		case "", "STOP":
		case "MAX_TOKENS":
			return fmt.Errorf("%w: output was cut off", errBadOutput)
		case "SAFETY", "RECITATION", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII":
			return fmt.Errorf("%w (gemini finish reason %s)", ErrRefused, candidate.FinishReason)
		default:
			return fmt.Errorf("%w: finish reason %s", errBadOutput, candidate.FinishReason)
		}
		var text strings.Builder
		for _, part := range candidate.Content.Parts {
			if !part.Thought {
				text.WriteString(part.Text)
			}
		}
		return decodeOutput(text.String(), out)
	})
}

func geminiError(raw []byte) string {
	var apiErr struct {
		Error struct {
			Status  string `json:"status"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &apiErr) != nil || apiErr.Error.Message == "" {
		return ""
	}
	return apiErr.Error.Status + ": " + apiErr.Error.Message
}
