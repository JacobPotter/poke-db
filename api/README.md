# PokeDB Backend API

The **PokeDB API** is a high-performance RESTful API written in Go 1.26 using the [Gin Web Framework](https://github.com/gin-gonic/gin) and [GORM](https://gorm.io/) with PostgreSQL 15+. It provides structured endpoints for retrieving Pokémon, move types, moves, locations, and multi-branch evolution chains.

---

## 1. Architecture & Package Structure

The backend follows clean dependency injection principles: handlers receive database connections via constructor arguments rather than accessing global variables directly.

```
api/
├── cache/                 # Cache interface, Redis client (go-redis/v9), in-memory cache, keys & TTLs
├── cmd/
│   ├── queue-admin/       # Create/inspect the task stream, drain the DLQ, prune consumers
│   │   └── main.go
│   ├── dispatcher/        # Build and publish batched sync jobs
│   │   └── main.go
│   ├── newsletter/        # Weekly Pokémon of the Week job (send-weekly), run by a CronJob
│   │   └── main.go
│   └── worker/            # Bounded Redis Stream consumer pool
│       └── main.go
├── controllers/           # HTTP handlers & Testify integration test suites
│   ├── assets.go          # GET /assets/* — streams assets from MinIO
│   ├── assets_test.go
│   ├── cache.go           # serveCached: cache-aside helper (singleflight), X-Cache header
│   ├── cache_test.go
│   ├── evolution.go
│   ├── newsletter.go      # POST /newsletter/{subscribe,confirm,unsubscribe}
│   ├── pokemon.go
│   ├── pokemon_test.go
│   ├── type.go
│   └── type_test.go
├── docs/                  # Swagger generated documentation (swag init)
│   ├── docs.go
│   ├── swagger.json
│   └── swagger.yaml
├── llm/                   # Structured-JSON clients for Ollama, Anthropic (Claude) and Google (Gemini), chosen by LLM_PROVIDER
├── mail/                  # SMTP Sender (go-mail), env config and an in-memory sender for tests
├── mocks/                 # Test mock fixtures and helpers
├── models/                # GORM database models & connection setup
│   ├── evolution.go
│   ├── item.go
│   ├── location.go
│   ├── move.go
│   ├── account.go         # User, Session, Identity and account request/response types
│   ├── newsletter.go      # Subscriber and newsletter request/response types
│   ├── paginate.go
│   ├── pokemon.go
│   ├── setup.go
│   └── type.go
├── accounts/              # Accounts: passwords, Google/GitHub sign-in, sessions and account emails (templates/)
├── newsletter/            # Subscriptions, weekly issue picking/writing/rendering and sending
│   └── templates/         # Email templates (embedded): one .html/.txt pair per email; the layout.html.tmpl shell is in mail/templates
├── refresh/               # PokeAPI data ingestion logic and tests
│   ├── asset_fetcher.go   # Downloads upstream sprites / cries
│   ├── pokeapi_client.go  # PokeAPIClient interface + live implementation
│   ├── mock_pokeapi_client.go
│   ├── refresh-assets.go  # Mirrors assets into object storage
│   ├── refresh-evolutions.go # Evolution detail conversion helpers
│   └── sync.go             # Per-entity idempotent sync and asset task discovery
├── routes/                # Gin router setup & route registration
│   ├── accountroutes/
│   ├── assetroutes/
│   ├── evolutionroutes/
│   ├── newsletterroutes/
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
└── go.mod                 # Go 1.26 module definition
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
| `SMTP_HOST` | Mail server for newsletter and account email; unset disables the newsletter and accounts (their endpoints return `503`). Production: `smtp-relay.gmail.com` | None |
| `SMTP_PORT` | Mail server port | `587` |
| `SMTP_TLS_MODE` | `starttls` requires TLS with a trusted certificate; `none` is only for a local mail catcher and refuses credentials | `starttls` |
| `SMTP_USERNAME`, `SMTP_PASSWORD` | Optional, but set both or neither. The Google Workspace SMTP relay can authenticate by egress IP instead | None |
| `SMTP_TIMEOUT` | Limit for one whole delivery (Go duration, 1s–5m) | `30s` |
| `MAIL_FROM` | Sender, e.g. `PokeDB <newsletter@example.com>`. Its domain is the HELO name, which the Workspace relay checks | Required with `SMTP_HOST` |
| `NEWSLETTER_BASE_URL` | Public site URL that newsletter and account email links and images point to, e.g. `https://poke.example.com`. When it is https, account cookies are `Secure` on its host; other hosts, such as an HTTP LAN name, get cookies without it | Required with `SMTP_HOST` |
| `OAUTH_GOOGLE_CLIENT_ID`, `OAUTH_GOOGLE_CLIENT_SECRET` | Google OAuth client; both turn on Google sign-in. Register the redirect URI `<NEWSLETTER_BASE_URL>/api/v1/account/oauth/google/callback` | None |
| `OAUTH_GITHUB_CLIENT_ID`, `OAUTH_GITHUB_CLIENT_SECRET` | GitHub OAuth app; both turn on GitHub sign-in. Its callback URL is `<NEWSLETTER_BASE_URL>/api/v1/account/oauth/github/callback` | None |
| `LLM_PROVIDER` | Model provider for `cmd/newsletter`: `ollama`, `anthropic` or `gemini` (production uses `anthropic`). A model is only needed when a week's issue hasn't been written yet | `ollama` |
| `LLM_MODEL` | Model that writes the fact sheet | `llama3.2:1b` (ollama), `claude-haiku-5-5` (anthropic), `gemini-3.5-flash-lite` (gemini) |
| `LLM_TIMEOUT` | Limit for one model call, including loading a local model (Go duration) | `3m` |
| `OLLAMA_URL` | Ollama server, e.g. `http://localhost:11434`. With `LLM_PROVIDER=ollama` and no URL, no model is configured | None |
| `ANTHROPIC_API_KEY` | Claude API key; required with `LLM_PROVIDER=anthropic` | None |
| `GEMINI_API_KEY` | Gemini API key; required with `LLM_PROVIDER=gemini` | None |
| `TRUSTED_PROXIES` | Comma-separated IP addresses or CIDR ranges whose `X-Forwarded-For` gives the client IP (per-IP rate limits, request logs). In the cluster, the pod network `10.42.0.0/16`, where Envoy and the frontend's nginx run. An invalid entry stops the API | None: the client IP is the connection's address |

`docker compose up -d s3` starts a local SeaweedFS S3 gateway on `:9000` (`minioadmin`/`minioadmin`). MinIO community
images are no longer published; any S3-compatible store works through `minio-go`.
If object storage is unreachable at startup the API logs the error and keeps serving; only `/api/v1/assets/*` returns `503`.

### Upgrading from the MinIO dev stack

The SeaweedFS `s3-data` volume is separate from the old `minio-data` volume. An old `minio` container may still be
holding host port `9000`, so from the repository root remove the old Compose containers and orphans before starting the
new service:

```bash
docker compose down --remove-orphans
docker compose up -d s3
```

The old named volume is left in place by `docker compose down`. If you are sure you no longer need its contents, remove
it separately (the default project name for this checkout is `poke-db`; use your Compose project name if different):

```bash
docker volume rm poke-db_minio-data
```

Assets mirrored before the switch remain in that old volume, while their database URLs point to `/api/v1/assets/...`;
those requests will return `404` until the assets are mirrored into `s3-data`. With the worker running and the database
available, run a full re-seed from `api/` to restore upstream URLs and enqueue all asset mirrors:

```bash
go run ./cmd/dispatcher --all --wait
```

`--assets-only` only dispatches records that still have upstream HTTP URLs in the database, so it does not restore
objects whose URLs were already rewritten to `/api/v1/assets/...`. The SeaweedFS filer UI is available at
`http://localhost:8888`.

`docker compose up -d mail` starts Mailpit, which accepts SMTP on `:1025` and shows every email at
`http://localhost:8025`; set `SMTP_HOST=localhost SMTP_PORT=1025 SMTP_TLS_MODE=none` to use it from `go run`.

`docker compose up -d redis` starts a local Redis on `:6379`. If Redis is unreachable the API serves every request from
the database (`X-Cache: MISS`) and starts caching again once Redis is back.


### Weekly newsletter (`cmd/newsletter`)

`newsletter send-weekly` runs once a week from a Kubernetes CronJob:

1. It loads this week's issue (week = Monday UTC), or picks a random species that has synced details and wasn't in the
   last 52 issues, and saves a new one. The fact file, stats, Pokédex entry and artwork come from the database.
   The model writes only the headline, intro, three fun facts and a battle tip, using the provider's structured
   output (a JSON schema): `llama3.2:1b` on Ollama by default, or Claude (`claude-haiku-5-5`, effort `low`) or
   Gemini (`gemini-3.5-flash-lite`) with `LLM_PROVIDER`. The issue records which model wrote it. The fun facts are rewordings of three sentences built from the data, and any fun fact, tip or
   intro that cites a number not in the data falls back to the data sentence, is dropped, or is regenerated.
2. It emails every confirmed subscriber who has no `newsletter_deliveries` row for the issue, about one per second,
   with RFC 8058 one-click unsubscribe headers. A failed recipient doesn't stop the run; the job exits non-zero and a
   re-run (or the CronJob's retry) sends only to the people still missing it.

```bash
go run ./cmd/newsletter send-weekly -dry-run -html /tmp/issue.html   # write a fresh issue and print it; no DB writes, no email
go run ./cmd/newsletter send-weekly -to you@example.com              # this week's issue to one address, no delivery recorded
go run ./cmd/newsletter send-weekly                                  # the real weekly send
docker compose exec api /app/newsletter send-weekly                   # same, inside Compose; emails land in Mailpit
```

`-dry-run` needs no SMTP settings. For Ollama, pull the model first with `ollama pull llama3.2:1b`; for a hosted
model, run e.g. `LLM_PROVIDER=anthropic ANTHROPIC_API_KEY=... go run ./cmd/newsletter send-weekly -dry-run`. Every
provider retries 429s and 5xx (Claude's 529 too), honoring `Retry-After`, up to twice; a safety refusal isn't
retried and fails the run.

---

## 3. Database Migrations (Two-Phase Model)

PokeDB splits database migrations into two distinct tiers:

1. **Core Application Migrations (`models.ConnectDatabase()`)**:
   Runs automatically on API server startup and standard controller test execution. It auto-migrates core models:
   - `PokemonSpecies`, `Pokemon`, `PokemonAbility`, `MoveType`, `Item`, `Move`, `Location`, `Region`, `EvolutionTrigger`.

2. **Full Schema & Evolution Migrations (`models.MigrateAll(db)`)**:
   Required for evolution graph tables:
   - `EvolutionChain`, `EvolutionChainLink`, `EvolutionDetails`.
   - `EvolutionDetails` utilizes a `NULLS NOT DISTINCT` unique index, requiring **PostgreSQL 15+**.
   - Invoked by the worker at startup and by refresh integration tests. Kubernetes waits for the healthy worker Deployment before running the PostSync dispatcher seed hook.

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

The dump loads into the default `public` schema of an empty database, which is how both compose files seed Postgres
on first start (`docker-entrypoint-initdb.d`). Asset URLs in it point upstream; run `--assets-only` to mirror them.

**Regenerating the dump** after a schema change: load the current dump into a scratch database, run a worker with
`DB_NAME` pointing at it, re-sync the changed entities (for example `go run ./cmd/dispatcher --pokemon-only --wait`),
then dump it with the `postgres:17` image's `pg_dump` and delete the `\restrict` / `\unrestrict` lines, which older
`psql` clients reject:

```bash
docker exec poke-db-postgres-1 pg_dump -U postgres -d pokedb_seed > api/seed/mock-dump.sql
sed -i '' -e '/^\\restrict /d' -e '/^\\unrestrict /d' api/seed/mock-dump.sql
```

### Option B: Live PokeAPI Ingestion

Live ingestion uses the Redis task dispatcher and worker pool. The dispatcher publishes four dependency phases:
`Types -> Items + Regions -> Pokemon -> Moves + Evolutions`. With `--wait`, it waits for each phase's pending task count
to reach zero before publishing dependent work. Workers sync individual entities with idempotent upserts; type rows are
saved before damage links to allow cyclic type references to resolve across retries.

Workers enqueue assets for synced Pokémon, types and items while preserving their parent job ID. `--assets-only` scans
the database for remaining upstream URLs and dispatches mirror tasks, for example after restoring the SQL dump. Existing
MinIO objects are reused; 404 assets clear their database URL, and other failures are retried. After the last task in a
job phase completes (successfully or through DLQ), the worker flushes `poke:*` response cache keys. Configure MinIO and
Redis in the worker environment for asset mirroring and cache invalidation.

```bash
cd api
go run ./cmd/queue-admin init
```

Start the worker pool in a separate terminal before dispatching jobs (or use the Kubernetes worker Deployment):
```bash
cd api
go run ./cmd/worker
```

In another terminal, dispatch and inspect jobs:
```bash
cd api
go run ./cmd/dispatcher --all --wait
go run ./cmd/dispatcher --all --wait --if-empty
go run ./cmd/dispatcher --assets-only --wait
go run ./cmd/dispatcher --pokemon-only --gen 1
go run ./cmd/dispatcher --types-only --limit 5
go run ./cmd/dispatcher --serve # POST /api/v1/admin/sync, GET /healthz, GET /metrics
go run ./cmd/queue-admin info
go run ./cmd/queue-admin drain-dlq -dry-run # summarize dead-lettered tasks by type and reason
go run ./cmd/queue-admin drain-dlq          # same summary, then delete those entries
go run ./cmd/queue-admin prune-consumers -dry-run # list consumers idle 1h+ with nothing pending
go run ./cmd/queue-admin prune-consumers -idle 6h # delete consumers idle 6h+ with nothing pending
```

`drain-dlq` only deletes entries that existed when it started, so tasks dead-lettered during the drain stay for the next
run. It does not replay tasks: once the cause is fixed, re-run the dispatcher instead. In Kubernetes the image ships the
binary, so `kubectl -n poke-db exec deploy/worker -- /app/queue-admin drain-dlq -dry-run` works with the worker's Redis
settings.

Each worker joins the group under its hostname (the pod name in Kubernetes) and removes that consumer when it shuts down
gracefully, unless it still has pending entries; Redis never expires consumers on its own. A worker that is killed
(OOM, `SIGKILL`, node loss) leaves its consumer behind: live workers reclaim its pending entries after
`WORKER_RECLAIM_IDLE`, and `prune-consumers` then removes the empty name. `prune-consumers` never deletes a consumer with
pending entries, because Redis would drop them, and rejects `-idle` below `1m`.

Dispatcher filters accept `--gen` (1..9), `--ids` (comma-separated), `--range start-end`, entity-only switches for
types, items, regions, moves, Pokémon and evolutions, plus `--limit`. `--if-empty` connects to Postgres and skips only
when move types and Pokémon species are both already present. Admin requests accept the same filters as JSON and can be
protected with `DISPATCHER_BEARER_TOKEN`. Worker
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
key) and `InvalidateAll(ctx)` (every `poke:*` key). Pokémon tasks invalidate the species key immediately; the worker
flushes all `poke:*` keys when the final task in a dispatched phase completes.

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

## 8. Go 1.26 Standards & Conventions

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
