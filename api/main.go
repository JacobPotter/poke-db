package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/JacobPotter/poke-db/api/accounts"
	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/docs"
	"github.com/JacobPotter/poke-db/api/mail"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/newsletter"
	"github.com/JacobPotter/poke-db/api/routes"
	"github.com/JacobPotter/poke-db/api/storage"
	"github.com/JacobPotter/poke-db/api/telemetry"
	"github.com/joho/godotenv"
	cors "github.com/rs/cors/wrapper/gin"
	swaggerfiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

//

// @title           PokeDB API
// @version         1.0
// @description     Pokemon Database API.

// @contact.name   Jacob Potter
// @contact.email  pttr.jcb@gmail.com

// @license.name  Apache 2.0
// @license.url   http://www.apache.org/licenses/LICENSE-2.0.html

// @host      localhost:8080
// @BasePath  /api/v1

// main is the entry point of the application.
// It connects to the database, sets up the router, and starts the server.
// If an error occurs during the connection or server startup, a fatal log is generated.
func main() {
	// --- Setup: logging, .env, signals, telemetry ---
	telemetry.SetupLogging(os.Stdout)

	err := godotenv.Load()
	if err != nil {
		slog.Info("no .env file loaded")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	shutdownTelemetry, err := telemetry.Setup(ctx, os.Getenv)
	if err != nil {
		log.Fatalf("telemetry: %v", err)
	}

	// --- Wiring: database, asset store, cache, newsletter, accounts, router, Swagger and CORS ---
	docs.SwaggerInfo.BasePath = "/api/v1"
	models.ConnectDatabase()

	// Resource to return the JSON data

	trustedProxies, err := routes.ParseTrustedProxies(os.Getenv("TRUSTED_PROXIES"))
	if err != nil {
		log.Fatal(err)
	}
	slog.Info("trusted proxies", "cidrs", trustedProxies)

	sender := connectMail()
	accountService := connectAccounts(sender)
	router := routes.SetupRouter(models.DB, connectAssetStore(), connectCache(),
		routes.WithNewsletter(connectNewsletter(sender)), routes.WithAccounts(accountService),
		routes.WithTrustedProxies(trustedProxies))

	router.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerfiles.Handler))

	router.Use(cors.Default())

	// --- Setup: serve on PORT until a signal, then shut down gracefully ---
	port := os.Getenv("PORT")

	if port == "" {
		port = "8080"
	}

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%s", port),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.ListenAndServe() }()
	slog.Info("listening", "addr", srv.Addr)

	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server stopped", "error", err)
		}
	case <-ctx.Done():
		slog.Info("shutting down")
	}

	// Let requests in progress finish, then flush the remaining spans.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Warn("requests were still in progress at shutdown", "error", err)
	}
	if accountService != nil {
		// Sign-up and reset emails are sent after their request is answered.
		sent := make(chan struct{})
		go func() { accountService.Wait(); close(sent) }()
		select {
		case <-sent:
		case <-shutdownCtx.Done():
			slog.Warn("account emails were still being sent at shutdown")
		}
	}
	telemetry.Shutdown(shutdownCtx, shutdownTelemetry)
}

// --- Wiring: dependencies that degrade when their backend is missing ---

// connectAssetStore connects to MinIO and ensures the asset bucket exists.
// If the client can't be built, nil is returned and asset requests return 503.
// If the bucket check fails, the store is kept and rechecked on later asset
// requests (503 until it succeeds), so a MinIO restart doesn't disable assets
// until the API restarts.
func connectAssetStore() storage.ObjectStore {
	store, err := storage.NewMinioStoreFromEnv()
	if err != nil {
		slog.Warn("asset storage disabled", "error", err)
		return nil
	}
	lazyStore := storage.NewLazyStore(store)
	if err := lazyStore.EnsureBucket(context.Background()); err != nil {
		slog.Warn("asset storage not ready; retrying on later asset requests", "error", err)
	}
	return lazyStore
}

// connectCache connects to Redis (REDIS_* env vars) for cache-aside reads.
// When REDIS_ADDR is unset it returns nil and the API reads straight from the
// database. If Redis is unreachable at startup the client is kept anyway: it
// reconnects on its own, and until then every request falls back to the database.
func connectCache() cache.Cache {
	c, err := cache.NewRedisCacheFromEnv()
	if err != nil {
		slog.Warn("response cache disabled", "error", err)
		return nil
	}
	if c == nil {
		slog.Info("response cache disabled: REDIS_ADDR not set")
		return nil
	}

	ctx, cancel := context.WithTimeoutCause(context.Background(), 5*time.Second,
		errors.New("timed out connecting to redis"))
	defer cancel()

	if err := c.Ping(ctx); err != nil {
		slog.Warn("response cache unavailable, serving from the database until redis is reachable", "error", err)
	}
	return c
}

// connectMail builds the SMTP sender from SMTP_* and MAIL_FROM. When
// SMTP_HOST is unset or the settings are invalid it returns nil, and the
// newsletter and account endpoints return 503.
func connectMail() mail.Sender {
	cfg, err := mail.ConfigFromEnv(os.Getenv)
	if err != nil {
		slog.Warn("email disabled: invalid mail settings", "error", err)
		return nil
	}
	if cfg == nil {
		slog.Info("email disabled: SMTP_HOST not set")
		return nil
	}
	sender, err := mail.NewSMTPSender(*cfg)
	if err != nil {
		slog.Warn("email disabled", "error", err)
		return nil
	}
	slog.Info("email enabled", "smtp_host", cfg.Host)
	return sender
}

// connectNewsletter builds the newsletter service, with links to
// NEWSLETTER_BASE_URL. It returns nil when sender is nil or the URL is invalid.
func connectNewsletter(sender mail.Sender) *newsletter.Service {
	if sender == nil {
		return nil
	}
	svc, err := newsletter.NewService(models.DB, sender, os.Getenv("NEWSLETTER_BASE_URL"))
	if err != nil {
		slog.Warn("newsletter disabled", "error", err)
		return nil
	}
	return svc
}

// connectAccounts builds the account service. Its emails link to
// NEWSLETTER_BASE_URL, the public site address, which also decides whether
// its cookies are Secure. Google and GitHub sign-in turn on when their
// OAUTH_* client ID and secret are set. It returns nil when sender is nil or the URL is
// invalid.
func connectAccounts(sender mail.Sender) *accounts.Service {
	if sender == nil {
		return nil
	}
	svc, err := accounts.NewService(models.DB, sender, os.Getenv("NEWSLETTER_BASE_URL"),
		accounts.WithProviders(accounts.ProvidersFromEnv(os.Getenv)...))
	if err != nil {
		slog.Warn("accounts disabled", "error", err)
		return nil
	}
	slog.Info("accounts enabled", "providers", svc.Providers())
	return svc
}
