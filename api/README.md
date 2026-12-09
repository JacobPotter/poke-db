# PokeDB Backend API

The **PokeDB API** is a high-performance RESTful API written in Go 1.23 using the [Gin Web Framework](https://github.com/gin-gonic/gin) and [GORM](https://gorm.io/) with PostgreSQL 15+. It provides structured endpoints for retrieving Pokémon, move types, moves, locations, and multi-branch evolution chains.

---

## 1. Architecture & Package Structure

The backend follows clean dependency injection principles: handlers receive database connections via constructor arguments rather than accessing global variables directly.

```
api/
├── cache/                 # Cache interface, Redis client (go-redis/v9), in-memory cache, keys & TTLs
├── cmd/
│   ├── queue-admin/       # Create/inspect the ingestion task stream (init, info, publish-sample)
│   │   └── main.go
│   ├── dispatcher/        # Build and publish batched sync jobs
│   │   └── main.go
│   ├── refresh-db/        # Standalone binary for PokeAPI data ingestion
│   │   └── main.go
│   └── worker/            # Bounded Redis Stream consumer pool
│       └── main.go
├── controllers/           # HTTP handlers & Testify integration test suites
│   ├── assets.go          # GET /assets/* — streams assets from MinIO
│   ├── assets_test.go
│   ├── cache.go           # serveCached: cache-aside helper (singleflight), X-Cache header
│   ├── cache_test.go
│   ├── evolution.go
│   ├── pokemon.go
│   ├── pokemon_test.go
│   ├── type.go
│   └── type_test.go
├── docs/                  # Swagger generated documentation (swag init)
│   ├── docs.go
│   ├── swagger.json
│   └── swagger.yaml
├── mocks/                 # Test mock fixtures and helpers
├── models/                # GORM database models & connection setup
│   ├── evolution.go
│   ├── item.go
│   ├── location.go
│   ├── move.go
│   ├── paginate.go
│   ├── pokemon.go
│   ├── setup.go
│   └── type.go
├── refresh/               # PokeAPI data ingestion logic and tests
│   ├── asset_fetcher.go   # Downloads upstream sprites / cries
│   ├── pokeapi_client.go  # PokeAPIClient interface + live implementation
│   ├── mock_pokeapi_client.go
│   ├── refresh-assets.go  # Mirrors assets into object storage
│   ├── refresh-db.go
│   ├── refresh-evolutions.go
│   ├── refresh-items.go
│   ├── refresh-locations.go
│   ├── refresh-moves.go
│   ├── refresh-pokemon.go
│   └── refresh-types.go
├── routes/                # Gin router setup & route registration
│   ├── assetroutes/
│   ├── evolutionroutes/
│   ├── pokemonroutes/
│   ├── typeroutes/
│   └── setup.go
├── queue/                 # Redis Stream client: publish tasks, create consumer group, inspect stream
├── dispatcher/            # Filters, index chunking, batch publisher and admin HTTP server
├── storage/               # ObjectStore interface, MinIO client, in-memory store, asset keys
├── tasks/                 # Typed ingestion task payloads and the stream message envelope
├── worker/                # Task routing, retry/DLQ, reclaim, rate-limited PokeAPI client
├── seed/                  # Offline pre-seeded database dump
│   └── mock-dump.sql
├── main.go                # API server entrypoint & Swagger annotations
└── go.mod                 # Go 1.23 module definition
```

---

## 2. Environment Configuration

The API automatically searches for `.env` files in `.env`, `../.env`, and `../../.env`.

Create `api/.env`:
```env
DB_HOST=localhost
DB_USER=postgres
DB_PASSWORD=your_password
DB_NAME=pokedb
PORT=8080
# DB_PORT=5432  (optional, defaults to 5432)
S3_ENDPOINT=localhost:9000
S3_ACCESS_KEY=minioadmin
S3_SECRET_KEY=minioadmin
REDIS_ADDR=localhost:6379
```

| Variable | Description | Default |
|---|---|---|
| `DB_HOST` | PostgreSQL hostname / IP | `localhost` |
| `DB_USER` | PostgreSQL username | `postgres` |
| `DB_PASSWORD` | PostgreSQL password | None |
| `DB_NAME` | PostgreSQL database name | `pokedb` |
| `DB_PORT` | PostgreSQL port | `5432` |
| `PORT` | API server listening port | `8080` |
| `S3_ENDPOINT` | MinIO / S3 endpoint (`host:port`, an `http://`/`https://` prefix is accepted) | `minio.minio.svc.cluster.local:9000` |
| `S3_ACCESS_KEY` | Object storage access key | None |
| `S3_SECRET_KEY` | Object storage secret key | None |
| `S3_BUCKET` | Asset bucket, created on startup if missing | `poke-assets` |
| `S3_USE_SSL` | Use TLS for the object storage connection | `false` |
| `S3_REGION` | Bucket region (optional; discovered via `GetBucketLocation` when unset) | None |
| `S3_PREFIX` | Prefix prepended to every object key, e.g. `previews/pr-12/` for preview environments sharing the bucket | None |
| `REDIS_ADDR` | Redis `host:port` for the response cache; unset disables caching | None |
| `REDIS_PASSWORD` | Redis password | None |
| `REDIS_DB` | Redis database number | `0` |
| `REDIS_POOL_SIZE` | Maximum pooled Redis connections | `10` |
| `REDIS_MIN_IDLE_CONNS` | Idle Redis connections kept open | `2` |
| `REDIS_TIMEOUT` | Dial/read/write timeout (Go duration) | `250ms` |
| `WORKER_CONCURRENCY` | Maximum concurrent task handlers | `5` |
| `WORKER_MAX_ATTEMPTS` | Attempts before a task is moved to the DLQ | `3` |
| `WORKER_READ_COUNT` | Maximum stream entries read per batch | `10` |
| `WORKER_READ_BLOCK` | Blocking read duration | `2s` |
| `WORKER_RECLAIM_IDLE` | Minimum pending idle duration before reclaim | `5m` |
| `WORKER_RECLAIM_INTERVAL` | Reclaim polling interval | `30s` |
| `WORKER_RETRY_BASE_DELAY` | Exponential retry delay base | `250ms` |
| `WORKER_DRAIN_TIMEOUT` | Per-task shutdown/drain deadline | `30s` |
| `WORKER_METRICS_ADDR` | Worker health/metrics listener | `:8082` |
| `DISPATCHER_BEARER_TOKEN` | Optional bearer token for dispatcher admin API | Unset (no auth) |

`docker compose up -d minio` starts a local MinIO on `:9000` (console on `:9001`, `minioadmin`/`minioadmin`).
If object storage is unreachable at startup the API logs the error and keeps serving; only `/api/v1/assets/*` returns `503`.

`docker compose up -d redis` starts a local Redis on `:6379`. If Redis is unreachable the API serves every request from
the database (`X-Cache: MISS`) and starts caching again once Redis is back.

---

## 3. Database Migrations (Two-Phase Model)

PokeDB splits database migrations into two distinct tiers:

1. **Core Application Migrations (`models.ConnectDatabase()`)**:
   Runs automatically on API server startup and standard controller test execution. It auto-migrates core models:
   - `PokemonSpecies`, `Pokemon`, `MoveType`, `Item`, `Move`, `Location`, `Region`, `EvolutionTrigger`.

2. **Full Schema & Evolution Migrations (`models.MigrateAll(db)`)**:
   Required for evolution graph tables:
   - `EvolutionChain`, `EvolutionChainLink`, `EvolutionDetails`.
   - `EvolutionDetails` utilizes a `NULLS NOT DISTINCT` unique index, requiring **PostgreSQL 15+**.
   - Invoked exclusively during offline dump restoration, the standalone ingestion binary (`cmd/refresh-db`), and refresh test suites.

---

## 4. Seeding & Ingestion

### Option A: Offline SQL Dump (Instant & Recommended)
Populate tables and sequences immediately without making network calls:

- **From repository root**:
  ```bash
  psql -h localhost -U postgres -d pokedb -f api/seed/mock-dump.sql
  ```
- **From `api/` directory**:
  ```bash
  psql -h localhost -U postgres -d pokedb -f seed/mock-dump.sql
  ```

### Option B: Live PokeAPI Ingestion (`api/refresh`)
The ingestion engine fetches live records from [PokeAPI](https://pokeapi.co/) in strict dependency order:
`Types -> Items -> Locations -> Pokemon -> Moves -> Evolution Triggers -> Evolution Chains -> Assets`.

The final **asset mirroring** step downloads every Pokémon sprite, official artwork, cry, type icon and item sprite
still referenced by an upstream URL, stores it in MinIO and rewrites the column to `/api/v1/assets/<key>`.
Objects already in the bucket are not downloaded again. Assets missing upstream (404) clear the column; other
failures keep the upstream URL so the next run retries. `refresh-db` requires object storage and exits if it is unreachable.

After a successful run (including `-assets-only`) `refresh-db` deletes every cached API response (`poke:*` keys) when
`REDIS_ADDR` is set, so clients see the new data immediately. A failed flush fails the job.

- **Refresh test against the mock PokeAPI client and an in-memory store (no internet)**:
  ```bash
  cd api
  go test -v ./refresh -run TestMockRefreshDBSuite
  ```
- **Run standalone binary in sample test mode**:
  ```bash
  cd api
  REFRESH_TEST_MODE=true go run ./cmd/refresh-db
  ```
- **Run standalone binary with `-if-empty` flag** (skips only when both move types and Pokémon species exist, so a partial seed is retried):
  ```bash
  cd api
  go run ./cmd/refresh-db -if-empty
  ```
- **Mirror assets only** (e.g. after restoring `seed/mock-dump.sql`, whose URLs still point upstream):
  ```bash
  cd api
  go run ./cmd/refresh-db -assets-only
  ```

### Option C: Asynchronous task dispatch

The legacy `refresh-db` binary remains the safe full-refresh path and is not replaced by task dispatch. The dispatcher
and worker are available for validating granular updates; the dispatcher CronJob is intended to remain suspended by
default until its behavior is verified in the cluster. The ArgoCD PostSync seed hook continues using `refresh-db -if-empty`.

```bash
cd api
go run ./cmd/queue-admin init
go run ./cmd/dispatcher --all
go run ./cmd/dispatcher --pokemon-only --gen 1
go run ./cmd/dispatcher --types-only --limit 5
go run ./cmd/dispatcher --serve # POST /api/v1/admin/sync, GET /healthz, GET /metrics
go run ./cmd/worker # GET /healthz and /metrics on WORKER_METRICS_ADDR (:8082 by default)
go run ./cmd/queue-admin info
```

Dispatcher filters accept `--gen` (1..9), `--ids` (comma-separated), `--range start-end`, entity-only switches and
`--limit`. Admin requests accept the same fields as JSON and can be protected with `DISPATCHER_BEARER_TOKEN`. Worker
PokeAPI calls use a shared 20 requests/second limiter with burst 5; transient errors are retried, abandoned deliveries
are reclaimed after five minutes, and terminal failures are written to `stream:poke:tasks:dlq`. Keep the task-stream
Redis deployment durable (`noeviction` and persistence); the stream is not the disposable response cache.

---

## 5. Running the API Server

```bash
cd api

# Compile all packages
go build -v ./...

# Run development server (serves on :8080 by default)
go run main.go
```

Base API route: `http://localhost:8080/api/v1`

Static assets are served from `GET /api/v1/assets/<key>` with `Cache-Control: public, max-age=604800` and an `ETag`.
Keys (see `storage/keys.go`): `pokemon/{id}/front_default.png`, `pokemon/{id}/official_artwork.png`,
`pokemon/{id}/cry.ogg`, `types/{id}/name_icon.png`, `items/{id}/default.png`.

### Response cache (Redis, cache-aside)

These read endpoints are cached in Redis (see `cache/cache.go`). Every response carries `X-Cache: HIT` (served from
Redis, no database query) or `X-Cache: MISS` (read from Postgres, then cached if `200 OK`). Errors such as `404` are not cached.

| Endpoint | Key | TTL |
|---|---|---|
| `GET /api/v1/pokemon/:id` | `poke:species:{id}` | 24h |
| `GET /api/v1/type` | `poke:types:matrix` (default page; other pages `poke:types:matrix:{page}:{pageSize}`) | 7d |
| `GET /api/v1/evolution/:id` | `poke:evolution:{id}` | 24h |
| `GET /api/v1/evolution/chain/:id` | `poke:evolution:chain:{id}` | 24h |

**Stampede protection:** concurrent misses on the same key are coalesced with `golang.org/x/sync/singleflight`
(`controllers/cache.go`), so when a hot key expires only one request queries Postgres and the rest share its result.
`go test -run '^$' -bench ServeCachedStampede ./controllers` reports `loads/op` (expected `1`) for 100 concurrent
requests on an expired key.

**Invalidation:** `cache.Invalidator` (`cache/invalidation.go`) provides `InvalidatePokemon(ctx, id)` (one species
key) and `InvalidateAll(ctx)` (every `poke:*` key). `refresh-db` calls `InvalidateAll` after each successful run.

---

## 6. Swagger API Documentation

API endpoint annotations are maintained in `main.go` and controller files.

To regenerate Swagger documentation:
```bash
cd api
swag init --parseDependency --parseInternal
```

- **Swagger UI**: `http://localhost:8080/swagger/index.html`
- Generated files live in `api/docs/` (`docs.go`, `swagger.json`, `swagger.yaml`).

---

## 7. Testing Guide

Backend tests require a real PostgreSQL instance; nothing is mocked at the database layer.

### Automated Test Database (Recommended)
Use `scripts/test-db.sh` from the repository root to launch and seed an isolated PostgreSQL test container on port 5433:

```bash
# Run all backend tests against test container
scripts/test-db.sh test

# Run a specific package
scripts/test-db.sh test ./controllers/...

# Export DB_* environment variables into current shell
eval "$(scripts/test-db.sh env)"

# Tear down test database container
scripts/test-db.sh down
```

### Manual Test Execution (Against Local DB)
With `api/.env` pointing to your local PostgreSQL 15+ instance:

```bash
cd api

# Run all tests
go test -v ./...

# Run controller handler integration tests
go test -v ./controllers

# Run a single test method
go test -v ./controllers -run TestPokemonSuite/TestPokemonHandler_ListPokemon_Basic
```

### Writing Controller Integration Tests
Controller suites use `github.com/stretchr/testify/suite` and initialize Gin routing against the test database:

```go
package controllers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/routes"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/suite"
)

type ExampleTestSuite struct {
	suite.Suite
	router *gin.Engine
}

func (s *ExampleTestSuite) SetupTest() {
	models.ConnectDatabase()
	s.router = routes.SetupRouter(models.DB, nil)
}

func TestExampleSuite(t *testing.T) {
	suite.Run(t, new(ExampleTestSuite))
}

func (s *ExampleTestSuite) TestGetPokemonList() {
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/pokemon?page=1&pageSize=5", nil)

	s.router.ServeHTTP(w, req)

	s.Equal(http.StatusOK, w.Code)
	var response models.ListPokemonResponse
	err := json.Unmarshal(w.Body.Bytes(), &response)
	s.Require().NoError(err)
	s.NotEmpty(response.Pokemon)
}
```

---

## 8. Go 1.23 Standards & Conventions

- Use `any` instead of `interface{}`.
- Use `errors.Is(err, target)` instead of direct equality `err == target`.
- Prefer standard library slice and map utilities (`slices.Contains`, `slices.IndexFunc`, `slices.Max`, `slices.Min`, `maps.Clone`, `maps.Keys`).
- Use range over integer syntax: `for i := range n`.
- Manage context cancellations and timeouts with `context.WithCancelCause` and `context.WithTimeoutCause`.

---

## Related Documentation

- [Project Overview & Quickstart](../README.md)
- [System Architecture](../ARCHITECTURE.md)
- [Contributing Guidelines](../CONTRIBUTING.md)
- [Frontend Development Guide](../frontend/README.md)
- [Kubernetes & GitOps Repository](https://github.com/JacobPotter/cluster-gitops)
