package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/JacobPotter/poke-db/api/refresh"
	"github.com/JacobPotter/pokeapi-go/structs"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"golang.org/x/time/rate"
)

// --- Config: limits and the status error ---

const (
	defaultPokeAPIURL  = "https://pokeapi.co/api/v2"
	defaultMaxRetries  = 3
	maxPokeAPIResponse = 16 << 20
	maxLoggedBody      = 200
)

// HTTPStatusError is returned for non-success PokeAPI responses.
type HTTPStatusError struct {
	StatusCode int
	Endpoint   string
	Body       string
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("PokeAPI %s returned HTTP %d: %s", e.Endpoint, e.StatusCode, e.Body)
}

// --- Wiring: shared PokeAPI client ---

// PokeAPIHTTPClient avoids pokeapi-go's error-response cache and shares a
// bounded request rate across all worker goroutines.
type PokeAPIHTTPClient struct {
	Client     *http.Client
	Limiter    *rate.Limiter
	BaseURL    string
	MaxRetries int
	Context    context.Context
}

func NewPokeAPIHTTPClient() *PokeAPIHTTPClient {
	return &PokeAPIHTTPClient{
		// Client spans for PokeAPI calls, under the task's span.
		Client:     &http.Client{Timeout: 30 * time.Second, Transport: otelhttp.NewTransport(http.DefaultTransport)},
		Limiter:    rate.NewLimiter(rate.Limit(20), 5),
		BaseURL:    defaultPokeAPIURL,
		MaxRetries: defaultMaxRetries,
	}
}

// --- Transport: typed PokeAPI endpoints ---

func (c *PokeAPIHTTPClient) Resource(endpoint string, offset, limit int) (structs.Resource, error) {
	query := url.Values{"offset": {strconv.Itoa(offset)}, "limit": {strconv.Itoa(limit)}}
	return getResult[structs.Resource](c, endpoint, query)
}

func (c *PokeAPIHTTPClient) PokemonSpecies(name string) (structs.PokemonSpecies, error) {
	return getResult[structs.PokemonSpecies](c, "pokemon-species/"+url.PathEscape(name), nil)
}

func (c *PokeAPIHTTPClient) Pokemon(name string) (structs.Pokemon, error) {
	return getResult[structs.Pokemon](c, "pokemon/"+url.PathEscape(name), nil)
}

func (c *PokeAPIHTTPClient) Type(name string) (structs.Type, error) {
	return getResult[structs.Type](c, "type/"+url.PathEscape(name), nil)
}

func (c *PokeAPIHTTPClient) Item(name string) (structs.Item, error) {
	return getResult[structs.Item](c, "item/"+url.PathEscape(name), nil)
}

func (c *PokeAPIHTTPClient) Region(name string) (structs.Region, error) {
	return getResult[structs.Region](c, "region/"+url.PathEscape(name), nil)
}

func (c *PokeAPIHTTPClient) Location(name string) (structs.Location, error) {
	return getResult[structs.Location](c, "location/"+url.PathEscape(name), nil)
}

func (c *PokeAPIHTTPClient) Move(name string) (structs.Move, error) {
	return getResult[structs.Move](c, "move/"+url.PathEscape(name), nil)
}

func (c *PokeAPIHTTPClient) EvolutionTrigger(name string) (structs.EvolutionTrigger, error) {
	return getResult[structs.EvolutionTrigger](c, "evolution-trigger/"+url.PathEscape(name), nil)
}

func (c *PokeAPIHTTPClient) EvolutionChain(id string) (structs.EvolutionChain, error) {
	return getResult[structs.EvolutionChain](c, "evolution-chain/"+url.PathEscape(id), nil)
}

func getResult[T any](c *PokeAPIHTTPClient, endpoint string, query url.Values) (T, error) {
	var result T
	ctx := c.Context
	if ctx == nil {
		ctx = context.Background()
	}
	err := c.get(ctx, endpoint, query, &result)
	return result, err
}

// WithContext returns a shallow client copy whose requests use ctx. The limiter
// and HTTP connection pool remain shared across concurrent tasks.
func (c *PokeAPIHTTPClient) WithContext(ctx context.Context) *PokeAPIHTTPClient {
	copy := *c
	copy.Context = ctx
	return &copy
}

// --- Transport: payload check and trailing-slash fallback ---

// get fetches endpoint and decodes it into target. PokeAPI's CDN can cache a
// junk 200 body for days, so repeating the same URL does not help. The URL with
// a trailing slash is the form PokeAPI links to and has its own cache entry.
func (c *PokeAPIHTTPClient) get(ctx context.Context, endpoint string, query url.Values, target any) error {
	if c.Client == nil {
		return errors.New("worker: PokeAPI HTTP client is nil")
	}
	baseURL := c.BaseURL
	if baseURL == "" {
		baseURL = defaultPokeAPIURL
	}
	resourceURL := strings.TrimRight(baseURL, "/") + "/" + strings.Trim(endpoint, "/")
	var suffix string
	if len(query) > 0 {
		suffix = "?" + query.Encode()
	}
	body, err := c.fetch(ctx, endpoint, resourceURL+suffix)
	if err != nil {
		return err
	}
	if !isPokeAPIPayload(body) {
		slog.WarnContext(ctx, "unexpected PokeAPI response, retrying with a trailing slash",
			"endpoint", endpoint, "body", truncateBody(body))
		if body, err = c.fetch(ctx, endpoint, resourceURL+"/"+suffix); err != nil {
			return err
		}
		if !isPokeAPIPayload(body) {
			return fmt.Errorf("worker: unexpected PokeAPI response %s: %q", endpoint, truncateBody(body))
		}
	}
	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("worker: decode PokeAPI response %s: %w", endpoint, err)
	}
	return nil
}

// isPokeAPIPayload reports whether body is a single record (non-zero id) or a
// resource list (results).
func isPokeAPIPayload(body []byte) bool {
	var payload struct {
		ID      int             `json:"id"`
		Results json.RawMessage `json:"results"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return false
	}
	return payload.ID != 0 || len(payload.Results) > 0
}

func truncateBody(body []byte) string {
	if len(body) > maxLoggedBody {
		body = body[:maxLoggedBody]
	}
	return strings.TrimSpace(string(body))
}

// --- Transport: one request with rate limiting and retries ---

// fetch returns the body of a successful response, retrying HTTP 429.
func (c *PokeAPIHTTPClient) fetch(ctx context.Context, endpoint, requestURL string) ([]byte, error) {
	retries := c.MaxRetries
	if retries < 0 {
		retries = 0
	}
	for attempt := 0; ; attempt++ {
		if c.Limiter != nil {
			if err := c.Limiter.Wait(ctx); err != nil {
				return nil, fmt.Errorf("worker: wait for PokeAPI rate limit: %w", err)
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
		if err != nil {
			return nil, fmt.Errorf("worker: create PokeAPI request: %w", err)
		}
		response, err := c.Client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("worker: request PokeAPI %s: %w", endpoint, err)
		}
		body, readErr := io.ReadAll(io.LimitReader(response.Body, maxPokeAPIResponse))
		closeErr := response.Body.Close()
		if readErr != nil {
			return nil, fmt.Errorf("worker: read PokeAPI response %s: %w", endpoint, readErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("worker: close PokeAPI response %s: %w", endpoint, closeErr)
		}
		if response.StatusCode == http.StatusTooManyRequests && attempt < retries {
			delay := retryAfter(response.Header.Get("Retry-After"), attempt)
			if err := waitContext(ctx, delay); err != nil {
				return nil, fmt.Errorf("worker: wait to retry PokeAPI %s: %w", endpoint, err)
			}
			continue
		}
		if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
			return nil, &HTTPStatusError{StatusCode: response.StatusCode, Endpoint: endpoint, Body: strings.TrimSpace(string(body))}
		}
		return body, nil
	}
}

func retryAfter(value string, attempt int) time.Duration {
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}
	if retryAt, err := http.ParseTime(value); err == nil {
		if delay := time.Until(retryAt); delay > 0 {
			return delay
		}
		return 0
	}
	delay := 500 * time.Millisecond * time.Duration(1<<attempt)
	if delay > 8*time.Second {
		return 8 * time.Second
	}
	return delay
}

func waitContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

var _ refresh.PokeAPIClient = (*PokeAPIHTTPClient)(nil)
