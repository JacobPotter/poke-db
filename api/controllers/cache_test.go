package controllers_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/controllers"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/routes"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/suite"
	"gorm.io/gorm"
)

const countQueriesCallback = "test:count_queries"

// CacheTestSuite checks cache-aside behaviour of the cached read endpoints
// against the seeded test database, with an in-memory cache.
type CacheTestSuite struct {
	suite.Suite
	db      *gorm.DB
	queries atomic.Int64
	cache   *cache.MemoryCache
	router  *gin.Engine
}

func TestCacheSuite(t *testing.T) {
	suite.Run(t, new(CacheTestSuite))
}

func (s *CacheTestSuite) SetupSuite() {
	models.ConnectDatabase()
	s.db = models.DB
	// Count every SELECT, so cache hits can be shown not to reach Postgres.
	s.Require().NoError(s.db.Callback().Query().After("gorm:query").
		Register(countQueriesCallback, func(*gorm.DB) { s.queries.Add(1) }))
}

func (s *CacheTestSuite) TearDownSuite() {
	if s.db != nil {
		s.NoError(s.db.Callback().Query().Remove(countQueriesCallback))
	}
}

func (s *CacheTestSuite) SetupTest() {
	s.cache = cache.NewMemoryCache()
	s.router = routes.SetupRouter(s.db, nil, s.cache)
}

func (s *CacheTestSuite) get(router *gin.Engine, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, path, nil)
	router.ServeHTTP(w, req)
	return w
}

func (s *CacheTestSuite) TestCachedEndpoints_MissThenHit() {
	cases := []struct {
		path string
		key  string
	}{
		{"/api/v1/pokemon/1", cache.SpeciesKey("1")},
		{"/api/v1/type", cache.TypesKey(1, 100)},
		{"/api/v1/type?page=1&pageSize=5", cache.TypesKey(1, 5)},
		{"/api/v1/evolution/1", cache.EvolutionKey("1")},
		{"/api/v1/evolution/chain/1", cache.EvolutionLinkKey("1")},
	}
	for _, tc := range cases {
		s.Run(tc.path, func() {
			start := s.queries.Load()
			miss := s.get(s.router, tc.path)
			s.Require().Equal(http.StatusOK, miss.Code, miss.Body.String())
			s.Equal(controllers.CacheMiss, miss.Header().Get(controllers.CacheHeader))
			s.True(slices.Contains(s.cache.Keys(), tc.key), "expected key %q in %v", tc.key, s.cache.Keys())
			s.Positive(s.queries.Load()-start, "a cache miss must query the database")

			before := s.queries.Load()
			hit := s.get(s.router, tc.path)
			s.Require().Equal(http.StatusOK, hit.Code)
			s.Equal(controllers.CacheHit, hit.Header().Get(controllers.CacheHeader))
			s.Equal("application/json; charset=utf-8", hit.Header().Get("Content-Type"))
			s.JSONEq(miss.Body.String(), hit.Body.String())
			s.Zero(s.queries.Load()-before, "a cache hit must not query the database")
		})
	}
}

func (s *CacheTestSuite) TestNotFound_IsNotCached() {
	for _, path := range []string{"/api/v1/pokemon/999999", "/api/v1/evolution/999999", "/api/v1/evolution/chain/999999"} {
		w := s.get(s.router, path)
		s.Equal(http.StatusNotFound, w.Code, path)
		s.Equal(controllers.CacheMiss, w.Header().Get(controllers.CacheHeader), path)
	}
	s.Empty(s.cache.Keys())
}

func (s *CacheTestSuite) TestNilCache_ServesFromDatabase() {
	router := routes.SetupRouter(s.db, nil, nil)
	for range 2 {
		w := s.get(router, "/api/v1/pokemon/1")
		s.Equal(http.StatusOK, w.Code)
		s.Equal(controllers.CacheMiss, w.Header().Get(controllers.CacheHeader))
	}
}

func (s *CacheTestSuite) TestCachedEndpoint_ConcurrentMissesQueryOnce() {
	const path = "/api/v1/pokemon/1"
	const requests = 100

	// Queries made by a single cold request.
	start := s.queries.Load()
	s.Require().Equal(http.StatusOK, s.get(s.router, path).Code)
	baseline := s.queries.Load() - start
	s.Require().Positive(baseline)

	router := routes.SetupRouter(s.db, nil, cache.NewMemoryCache())
	start = s.queries.Load()
	codes := make([]int, requests)
	ready := make(chan struct{})
	var wg sync.WaitGroup
	for i := range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-ready
			codes[i] = s.get(router, path).Code
		}()
	}
	close(ready)
	wg.Wait()

	for _, code := range codes {
		s.Equal(http.StatusOK, code)
	}
	s.Equal(baseline, s.queries.Load()-start, "concurrent cold requests must query the database once")
}
