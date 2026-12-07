// Package storage provides S3-compatible object storage for static assets
// (Pokémon sprites, artwork, cries, type icons and item sprites).
package storage

import (
	"context"
	"errors"
	"io"
	"time"
)

// ErrNotFound is returned when an object does not exist in the store.
var ErrNotFound = errors.New("storage: object not found")

// ObjectInfo describes a stored object.
type ObjectInfo struct {
	Size         int64
	ContentType  string
	ETag         string
	LastModified time.Time
}

// ObjectStore is the minimal object storage API used by the API server and refresh-db.
type ObjectStore interface {
	// EnsureBucket creates the configured bucket if it does not already exist.
	EnsureBucket(ctx context.Context) error
	// Exists reports whether an object is stored under key.
	Exists(ctx context.Context, key string) (bool, error)
	// Put stores r under key. size may be -1 when unknown.
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	// Get opens the object stored under key. It returns ErrNotFound if it does not exist.
	// The caller must close the returned reader.
	Get(ctx context.Context, key string) (io.ReadCloser, ObjectInfo, error)
}
