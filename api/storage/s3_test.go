package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/suite"
)

// MinioStoreTestSuite runs against a real S3-compatible server. It is skipped unless
// S3_ENDPOINT is set (scripts/test-db.sh exports it for the test container).
type MinioStoreTestSuite struct {
	suite.Suite
	store *MinioStore
}

func TestMinioStoreSuite(t *testing.T) {
	suite.Run(t, new(MinioStoreTestSuite))
}

func (s *MinioStoreTestSuite) SetupSuite() {
	if os.Getenv("S3_ENDPOINT") == "" {
		s.T().Skip("S3_ENDPOINT not set; skipping S3 integration tests")
	}
	store, err := NewMinioStoreFromEnv()
	s.Require().NoError(err)
	s.Require().NoError(store.EnsureBucket(context.Background()))
	s.Require().NoError(store.EnsureBucket(context.Background()), "EnsureBucket must be idempotent")
	s.store = store
}

func (s *MinioStoreTestSuite) TestPutGetExists() {
	ctx := context.Background()
	key := "test/put-get.txt"
	body := []byte("hello minio")

	s.Require().NoError(s.store.Put(ctx, key, bytes.NewReader(body), int64(len(body)), "text/plain"))

	ok, err := s.store.Exists(ctx, key)
	s.Require().NoError(err)
	s.True(ok)

	rc, info, err := s.store.Get(ctx, key)
	s.Require().NoError(err)
	defer rc.Close()
	got, err := io.ReadAll(rc)
	s.Require().NoError(err)
	s.Equal(body, got)
	s.Equal("text/plain", info.ContentType)
	s.Equal(int64(len(body)), info.Size)
	s.NotEmpty(info.ETag)
}

func (s *MinioStoreTestSuite) TestPrefixIsolatesKeys() {
	ctx := context.Background()
	cfg := ConfigFromEnv()
	cfg.Prefix = "/previews/pr-test/"
	prefixed, err := NewMinioStore(cfg)
	s.Require().NoError(err)

	key := "test/prefixed.txt"
	body := []byte("preview asset")
	s.Require().NoError(prefixed.Put(ctx, key, bytes.NewReader(body), int64(len(body)), "text/plain"))

	ok, err := prefixed.Exists(ctx, key)
	s.Require().NoError(err)
	s.True(ok)

	ok, err = s.store.Exists(ctx, key)
	s.Require().NoError(err)
	s.False(ok, "prefixed object must not be visible at the unprefixed key")

	ok, err = s.store.Exists(ctx, "previews/pr-test/"+key)
	s.Require().NoError(err)
	s.True(ok)
}

func (s *MinioStoreTestSuite) TestMissingKey() {
	ctx := context.Background()
	ok, err := s.store.Exists(ctx, "test/does-not-exist")
	s.Require().NoError(err)
	s.False(ok)

	_, _, err = s.store.Get(ctx, "test/does-not-exist")
	s.True(errors.Is(err, ErrNotFound))
}

func TestNormalizePrefix(t *testing.T) {
	for in, want := range map[string]string{
		"":                "",
		"/":               "",
		"previews/pr-1":   "previews/pr-1/",
		"/previews/pr-1/": "previews/pr-1/",
		"previews/pr-1//": "previews/pr-1/",
	} {
		if got := normalizePrefix(in); got != want {
			t.Errorf("normalizePrefix(%q) = %q, want %q", in, got, want)
		}
	}
}
