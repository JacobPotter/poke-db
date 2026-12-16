package refresh

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// --- Config: errors, size cap and fetcher contract ---

// ErrAssetNotFound is returned by an AssetFetcher when the upstream asset does not exist.
var ErrAssetNotFound = errors.New("refresh: upstream asset not found")

// maxAssetBytes caps a single downloaded asset. Sprites and cries are a few KiB to a few hundred KiB.
const maxAssetBytes = 10 << 20

// AssetFetcher downloads upstream assets (sprites, artwork, cries).
type AssetFetcher interface {
	// Fetch returns the body and Content-Type of url, or ErrAssetNotFound on a 404.
	Fetch(ctx context.Context, url string) (body []byte, contentType string, err error)
}

// --- Transport: HTTP asset downloads ---

// HTTPAssetFetcher fetches assets over HTTP.
type HTTPAssetFetcher struct {
	Client *http.Client
}

// NewHTTPAssetFetcher returns an HTTPAssetFetcher with a 30s per-request timeout.
func NewHTTPAssetFetcher() *HTTPAssetFetcher {
	return &HTTPAssetFetcher{Client: &http.Client{Timeout: 30 * time.Second}}
}

func (f *HTTPAssetFetcher) Fetch(ctx context.Context, url string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := f.Client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, "", ErrAssetNotFound
	case resp.StatusCode != http.StatusOK:
		return nil, "", fmt.Errorf("fetching %s: unexpected status %s", url, resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAssetBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("reading %s: %w", url, err)
	}
	if len(body) > maxAssetBytes {
		return nil, "", fmt.Errorf("fetching %s: asset larger than %d bytes", url, maxAssetBytes)
	}
	return body, resp.Header.Get("Content-Type"), nil
}
