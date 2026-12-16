package dispatcher

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"

	"github.com/JacobPotter/poke-db/api/queue"
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func NewServer(orchestrator *Orchestrator, stream *queue.Stream, bearerToken string) *gin.Engine {
	// --- Observability: request logs, recovery, health and metrics ---
	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())
	var metrics http.Handler
	if stream != nil {
		registry := prometheus.NewRegistry()
		registry.MustRegister(queue.NewMetricsCollector(stream))
		metrics = promhttp.HandlerFor(registry, promhttp.HandlerOpts{})
	}
	router.GET("/healthz", func(c *gin.Context) {
		if stream == nil || stream.Ping(c.Request.Context()) != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	router.GET("/metrics", func(c *gin.Context) {
		if metrics == nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		metrics.ServeHTTP(c.Writer, c.Request)
	})

	// --- Logic: authenticated sync trigger ---
	router.POST("/api/v1/admin/sync", func(c *gin.Context) {
		// --- Transport: check the bearer token and decode one filter ---
		if bearerToken != "" {
			provided := c.GetHeader("Authorization")
			if len(provided) < len("Bearer ") || provided[:len("Bearer ")] != "Bearer " ||
				subtle.ConstantTimeCompare([]byte(provided[len("Bearer "):]), []byte(bearerToken)) != 1 {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
				return
			}
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
		decoder := json.NewDecoder(c.Request.Body)
		decoder.DisallowUnknownFields()
		var filter Filter
		if err := decoder.Decode(&filter); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if err := decoder.Decode(&struct{}{}); err != io.EOF {
			c.JSON(http.StatusBadRequest, gin.H{"error": "request body must contain one JSON object"})
			return
		}

		// --- Logic: validate and dispatch ---
		if err := filter.Validate(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		summary, err := orchestrator.Run(c.Request.Context(), filter)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusAccepted, summary)
	})
	return router
}
