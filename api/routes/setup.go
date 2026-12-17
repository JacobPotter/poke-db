package routes

import (
	"fmt"

	"github.com/JacobPotter/poke-db/api/accounts"
	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/metrics"
	"github.com/JacobPotter/poke-db/api/newsletter"
	"github.com/JacobPotter/poke-db/api/routes/accountroutes"
	"github.com/JacobPotter/poke-db/api/routes/assetroutes"
	"github.com/JacobPotter/poke-db/api/routes/evolutionroutes"
	"github.com/JacobPotter/poke-db/api/routes/healthroutes"
	"github.com/JacobPotter/poke-db/api/routes/newsletterroutes"
	"github.com/JacobPotter/poke-db/api/routes/pokemonroutes"
	"github.com/JacobPotter/poke-db/api/routes/typeroutes"
	"github.com/JacobPotter/poke-db/api/storage"
	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"gorm.io/gorm"
)

// --- Config: router options ---

// Option configures optional features of the router.
type Option func(*options)

type options struct {
	newsletter     *newsletter.Service
	accounts       *accounts.Service
	trustedProxies []string
}

// WithNewsletter enables the newsletter endpoints. Without it (or with a nil
// service) they return 503.
func WithNewsletter(svc *newsletter.Service) Option {
	return func(o *options) { o.newsletter = svc }
}

// WithAccounts enables the account endpoints. Without it (or with a nil
// service) they return 503.
func WithAccounts(svc *accounts.Service) Option {
	return func(o *options) { o.accounts = svc }
}

// WithTrustedProxies sets the IP addresses and CIDR ranges (see
// ParseTrustedProxies) whose X-Forwarded-For header gives the client IP.
// Without it no proxy is trusted, and the client IP is the remote address.
func WithTrustedProxies(proxies []string) Option {
	return func(o *options) { o.trustedProxies = proxies }
}

// serviceName names the otelgin server spans when OTEL_SERVICE_NAME is unset.
const serviceName = "poke-db-api"

// --- Wiring: build the router ---

// SetupRouter initializes and configures a new gin.Engine instance with default middleware.
// It registers various routes for handling Pokemon, Evolution, Move, and Type related operations.
// The provided db parameter is used to create instances of the corresponding handlers.
// store serves static assets; it may be nil, in which case asset requests return 503.
// c caches hot read endpoints (cache-aside); it may be nil to read straight from db.
// Returns the configured gin.Engine instance.
func SetupRouter(db *gorm.DB, store storage.ObjectStore, c cache.Cache, opts ...Option) *gin.Engine {
	var o options
	for _, opt := range opts {
		opt(&o)
	}

	// --- Observability: recovery, tracing, request logs and metrics middleware ---
	// gin.New, not gin.Default: requests are logged by requestLogger (JSON
	// with trace_id) instead of gin's text logger.
	router := gin.New()
	// Gin trusts X-Forwarded-For from any client by default, which lets anyone
	// choose their own ClientIP and get around per-IP rate limits.
	if err := router.SetTrustedProxies(o.trustedProxies); err != nil {
		panic(fmt.Sprintf("routes: invalid trusted proxies (use ParseTrustedProxies): %v", err))
	}
	router.Use(gin.Recovery())
	// Server spans continue Envoy's trace (W3C traceparent). Health checks and
	// metrics scrapes are neither traced nor logged.
	router.Use(otelgin.Middleware(serviceName, otelgin.WithGinFilter(observed)))
	// After otelgin, so the request context carries the server span.
	router.Use(requestLogger(observed))
	router.Use(metrics.Middleware())
	metrics.RegisterRoutes(router)

	// --- Wiring: routes ---
	healthroutes.RegisterRoutes(router, db)

	v1 := router.Group("/api/v1")
	{
		pokemonroutes.RegisterRoutes(v1, db, c)
		typeroutes.RegisterRoutes(v1, db, c)
		evolutionroutes.RegisterRoutes(v1, db, c)
		assetroutes.RegisterRoutes(v1, store)
		newsletterroutes.RegisterRoutes(v1, o.newsletter)
		accountroutes.RegisterRoutes(v1, o.accounts)
		healthroutes.RegisterRoutes(v1, db)
	}
	return router
}

// --- Observability: which requests are traced and logged ---

// observed reports whether a request is traced and logged: everything except
// health checks and metrics scrapes.
func observed(c *gin.Context) bool {
	switch c.FullPath() {
	case "/healthz", "/api/v1/healthz", "/metrics":
		return false
	}
	return true
}
