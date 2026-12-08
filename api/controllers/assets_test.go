package controllers_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/JacobPotter/poke-db/api/controllers"
	"github.com/JacobPotter/poke-db/api/routes"
	"github.com/JacobPotter/poke-db/api/storage"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/suite"
)

// AssetTestSuite exercises GET /api/v1/assets/* against an in-memory object store.
// It needs no database.
type AssetTestSuite struct {
	suite.Suite
	store  *storage.MemoryStore
	router *gin.Engine
}

var pngBody = []byte("\x89PNG\r\n\x1a\nfake-png")

func TestAssetSuite(t *testing.T) {
	suite.Run(t, new(AssetTestSuite))
}

func (s *AssetTestSuite) SetupTest() {
	gin.SetMode(gin.TestMode)
	s.store = storage.NewMemoryStore()
	s.Require().NoError(s.store.Put(context.Background(), storage.PokemonSpriteKey(1),
		bytes.NewReader(pngBody), int64(len(pngBody)), "image/png"))
	s.router = routes.SetupRouter(nil, s.store, nil)
}

func (s *AssetTestSuite) get(path string, headers map[string]string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req, err := http.NewRequest(http.MethodGet, path, nil)
	s.Require().NoError(err)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	s.router.ServeHTTP(w, req)
	return w
}

func (s *AssetTestSuite) TestGetAsset_OK() {
	w := s.get("/api/v1/assets/pokemon/1/front_default.png", nil)

	s.Equal(http.StatusOK, w.Code)
	s.Equal(pngBody, w.Body.Bytes())
	s.Equal("image/png", w.Header().Get("Content-Type"))
	s.Equal(controllers.AssetCacheControl, w.Header().Get("Cache-Control"))
	s.Equal("public, max-age=604800", w.Header().Get("Cache-Control"))
	s.NotEmpty(w.Header().Get("ETag"))
}

func (s *AssetTestSuite) TestGetAsset_NotModified() {
	etag := s.get("/api/v1/assets/pokemon/1/front_default.png", nil).Header().Get("ETag")
	s.Require().NotEmpty(etag)

	w := s.get("/api/v1/assets/pokemon/1/front_default.png", map[string]string{"If-None-Match": etag})

	s.Equal(http.StatusNotModified, w.Code)
	s.Empty(w.Body.Bytes())
}

func (s *AssetTestSuite) TestGetAsset_NotFound() {
	w := s.get("/api/v1/assets/pokemon/999/front_default.png", nil)
	s.Equal(http.StatusNotFound, w.Code)
}

func (s *AssetTestSuite) TestGetAsset_InvalidKey() {
	handler := controllers.NewAssetHandler(s.store)
	for _, key := range []string{"/", "/../secret", "/pokemon/../../etc/passwd"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/assets"+key, nil)
		c.Params = gin.Params{{Key: "key", Value: key}}

		handler.GetAsset(c)

		s.Equal(http.StatusBadRequest, w.Code, "key %q", key)
	}
}

func (s *AssetTestSuite) TestGetAsset_StoreUnavailable() {
	router := routes.SetupRouter(nil, nil, nil)
	w := httptest.NewRecorder()
	req, err := http.NewRequest(http.MethodGet, "/api/v1/assets/pokemon/1/front_default.png", nil)
	s.Require().NoError(err)

	router.ServeHTTP(w, req)

	s.Equal(http.StatusServiceUnavailable, w.Code)
}
