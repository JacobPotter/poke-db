package controllers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const stampedeRequests = 100

// stampede serves one cached endpoint and counts how often its load runs.
type stampede struct {
	router  *gin.Engine
	loads   atomic.Int64
	entered atomic.Int64
	// want is how many requests load waits for before returning, so that all
	// concurrent requests are in flight while the first load is running.
	want int64
}

func newStampede(store cache.Cache, key string, status int) *stampede {
	gin.SetMode(gin.TestMode)
	s := &stampede{router: gin.New()}
	s.router.GET("/item", func(c *gin.Context) {
		s.entered.Add(1)
		serveCached(c, store, key, time.Minute, func() (int, any) {
			s.loads.Add(1)
			deadline := time.Now().Add(2 * time.Second)
			for s.entered.Load() < s.want && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			// Let the last requests reach the singleflight call.
			time.Sleep(10 * time.Millisecond)
			if status != http.StatusOK {
				return status, gin.H{"error": "not found"}
			}
			return status, gin.H{"id": 25, "name": "pikachu"}
		})
	})
	return s
}

// fire sends n concurrent requests and returns their responses.
func (s *stampede) fire(n int) []*httptest.ResponseRecorder {
	s.entered.Store(0)
	s.want = int64(n)
	responses := make([]*httptest.ResponseRecorder, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			w := httptest.NewRecorder()
			s.router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/item", nil))
			responses[i] = w
		}()
	}
	close(start)
	wg.Wait()
	return responses
}

func TestServeCached_CoalescesExpiredKey(t *testing.T) {
	ctx := context.Background()
	store := cache.NewMemoryCache()
	key := cache.SpeciesKey("stampede-expired")
	require.NoError(t, store.Set(ctx, key, []byte(`{"stale":true}`), time.Nanosecond))
	time.Sleep(time.Millisecond)
	_, err := store.Get(ctx, key)
	require.ErrorIs(t, err, cache.ErrMiss, "key must be expired")

	s := newStampede(store, key, http.StatusOK)
	for _, w := range s.fire(stampedeRequests) {
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, CacheMiss, w.Header().Get(CacheHeader))
		assert.JSONEq(t, `{"id":25,"name":"pikachu"}`, w.Body.String())
	}
	assert.EqualValues(t, 1, s.loads.Load(), "concurrent misses must run exactly one load")

	got, err := store.Get(ctx, key)
	require.NoError(t, err)
	assert.JSONEq(t, `{"id":25,"name":"pikachu"}`, string(got))
}

func TestServeCached_CoalescesWithoutCache(t *testing.T) {
	s := newStampede(nil, cache.SpeciesKey("stampede-nil"), http.StatusOK)
	for _, w := range s.fire(stampedeRequests) {
		assert.Equal(t, http.StatusOK, w.Code)
		assert.JSONEq(t, `{"id":25,"name":"pikachu"}`, w.Body.String())
	}
	assert.EqualValues(t, 1, s.loads.Load())
}

func TestServeCached_ErrorNotCached(t *testing.T) {
	store := cache.NewMemoryCache()
	s := newStampede(store, cache.SpeciesKey("stampede-404"), http.StatusNotFound)
	for _, w := range s.fire(stampedeRequests) {
		assert.Equal(t, http.StatusNotFound, w.Code)
		assert.JSONEq(t, `{"error":"not found"}`, w.Body.String())
	}
	assert.EqualValues(t, 1, s.loads.Load())
	assert.Empty(t, store.Keys(), "error responses must not be cached")
}

// BenchmarkServeCachedStampede expires a key and sends 100 concurrent requests
// for it per iteration. loads/op is the number of loads (database queries) per
// stampede and must be 1.
func BenchmarkServeCachedStampede(b *testing.B) {
	ctx := context.Background()
	store := cache.NewMemoryCache()
	key := cache.SpeciesKey("stampede-bench")
	s := newStampede(store, key, http.StatusOK)
	b.ResetTimer()
	for range b.N {
		b.StopTimer()
		if err := store.Delete(ctx, key); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
		s.fire(stampedeRequests)
	}
	b.ReportMetric(float64(s.loads.Load())/float64(b.N), "loads/op")
}
