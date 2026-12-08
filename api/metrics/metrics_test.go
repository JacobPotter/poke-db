package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMiddlewareRecordsTemplatedRouteAndMetricsEndpoint(t *testing.T) {
	requestsTotal.Reset()
	requestDuration.Reset()
	requestsInFlight.Reset()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(Middleware())
	router.GET("/api/v1/pokemon/:id", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	RegisterRoutes(router)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/pokemon/pikachu", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("expected route status %d, got %d", http.StatusOK, response.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/metrics", nil)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("expected metrics status %d, got %d", http.StatusOK, response.Code)
	}

	body := response.Body.String()
	for _, metric := range []string{
		`http_requests_total{method="GET",route="/api/v1/pokemon/:id",status="200"} 1`,
		`http_request_duration_seconds_count{method="GET",route="/api/v1/pokemon/:id"} 1`,
		`http_requests_in_flight{method="GET",route="/api/v1/pokemon/:id"} 0`,
	} {
		if !strings.Contains(body, metric) {
			t.Errorf("metrics output missing %q", metric)
		}
	}
}
