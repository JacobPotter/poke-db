package storage

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// --- Config: defaults, store, settings and env ---

const (
	defaultEndpoint = "minio.minio.svc.cluster.local:9000"
	defaultBucket   = "poke-assets"
)

// MinioStore is an ObjectStore backed by MinIO (or any S3-compatible service).
type MinioStore struct {
	client *minio.Client
	bucket string
	prefix string
}

// Config holds connection settings for MinioStore.
type Config struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	UseSSL    bool
	// Region is optional; when empty minio-go discovers it with GetBucketLocation.
	Region string
	// Prefix is prepended to every object key (e.g. "previews/pr-12/"), so
	// several environments can share one bucket without overwriting each other.
	Prefix string
}

// ConfigFromEnv reads S3_ENDPOINT, S3_ACCESS_KEY, S3_SECRET_KEY, S3_BUCKET,
// S3_USE_SSL, S3_REGION and S3_PREFIX.
func ConfigFromEnv() Config {
	cfg := Config{
		Endpoint:  os.Getenv("S3_ENDPOINT"),
		AccessKey: os.Getenv("S3_ACCESS_KEY"),
		SecretKey: os.Getenv("S3_SECRET_KEY"),
		Bucket:    os.Getenv("S3_BUCKET"),
		Region:    os.Getenv("S3_REGION"),
		Prefix:    os.Getenv("S3_PREFIX"),
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = defaultEndpoint
	}
	// minio-go expects host:port without a scheme.
	if after, ok := strings.CutPrefix(cfg.Endpoint, "https://"); ok {
		cfg.Endpoint, cfg.UseSSL = after, true
	} else {
		cfg.Endpoint = strings.TrimPrefix(cfg.Endpoint, "http://")
	}
	if cfg.Bucket == "" {
		cfg.Bucket = defaultBucket
	}
	if v, err := strconv.ParseBool(os.Getenv("S3_USE_SSL")); err == nil {
		cfg.UseSSL = v
	}
	return cfg
}

// --- Wiring: client construction and key prefix ---

// NewMinioStore creates a MinioStore. It does not contact the server.
func NewMinioStore(cfg Config) (*MinioStore, error) {
	client, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: cfg.UseSSL,
		Region: cfg.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("storage: creating minio client: %w", err)
	}
	return &MinioStore{client: client, bucket: cfg.Bucket, prefix: normalizePrefix(cfg.Prefix)}, nil
}

// normalizePrefix trims slashes and adds a single trailing "/" to a non-empty prefix.
func normalizePrefix(prefix string) string {
	prefix = strings.Trim(prefix, "/")
	if prefix == "" {
		return ""
	}
	return prefix + "/"
}

func (s *MinioStore) object(key string) string { return s.prefix + key }

// NewMinioStoreFromEnv creates a MinioStore from ConfigFromEnv.
func NewMinioStoreFromEnv() (*MinioStore, error) {
	return NewMinioStore(ConfigFromEnv())
}

// --- Transport: bucket and object calls ---

func (s *MinioStore) EnsureBucket(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("storage: checking bucket %q: %w", s.bucket, err)
	}
	if exists {
		return nil
	}
	if err := s.client.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{}); err != nil {
		// Another process may have created it concurrently.
		if exists, errExists := s.client.BucketExists(ctx, s.bucket); errExists == nil && exists {
			return nil
		}
		return fmt.Errorf("storage: creating bucket %q: %w", s.bucket, err)
	}
	return nil
}

func isNotFound(err error) bool {
	code := minio.ToErrorResponse(err).Code
	return code == "NoSuchKey" || code == "NotFound"
}

func (s *MinioStore) Exists(ctx context.Context, key string) (bool, error) {
	_, err := s.client.StatObject(ctx, s.bucket, s.object(key), minio.StatObjectOptions{})
	if err != nil {
		if isNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("storage: stat %q: %w", key, err)
	}
	return true, nil
}

func (s *MinioStore) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	_, err := s.client.PutObject(ctx, s.bucket, s.object(key), r, size, minio.PutObjectOptions{ContentType: contentType})
	if err != nil {
		return fmt.Errorf("storage: put %q: %w", key, err)
	}
	return nil
}

func (s *MinioStore) Get(ctx context.Context, key string) (io.ReadCloser, ObjectInfo, error) {
	// GetObject is lazy; Stat performs the request and surfaces missing keys.
	obj, err := s.client.GetObject(ctx, s.bucket, s.object(key), minio.GetObjectOptions{})
	if err != nil {
		return nil, ObjectInfo{}, fmt.Errorf("storage: get %q: %w", key, err)
	}
	stat, err := obj.Stat()
	if err != nil {
		_ = obj.Close()
		if isNotFound(err) {
			return nil, ObjectInfo{}, ErrNotFound
		}
		return nil, ObjectInfo{}, fmt.Errorf("storage: get %q: %w", key, err)
	}
	return obj, ObjectInfo{
		Size:         stat.Size,
		ContentType:  stat.ContentType,
		ETag:         stat.ETag,
		LastModified: stat.LastModified,
	}, nil
}

var _ ObjectStore = (*MinioStore)(nil)
var _ ObjectStore = (*MemoryStore)(nil)
