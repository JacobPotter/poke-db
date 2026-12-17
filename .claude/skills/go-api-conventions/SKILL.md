---
name: go-api-conventions
description: Use when adding or modifying Go backend code in the PokeDB API. Enforces constructor-injected controllers, feature-based route registration, two-tier migrations, modern Go idioms, Swagger annotations, and testing patterns.
---
# Go API Conventions Protocol

## Context
- **Module**: `github.com/JacobPotter/poke-db/api`
- **Runtime**: Go 1.26 (`go.mod`)
- **Frameworks**: Gin (web), GORM (ORM), Swaggo (Swagger docs), Testify (tests)
- **Database**: PostgreSQL 15+ (required for `NULLS NOT DISTINCT` indexes on evolution tables)
- **Optional dependencies**: Redis response cache (`cache.Cache`, nil disables it), S3 object store (`storage.ObjectStore`), newsletter (`*newsletter.Service`)

---

## Execution Steps

### 1. Controller Pattern — Constructor Injection

Controllers receive their dependencies (`*gorm.DB`, and `cache.Cache` where responses are cached) via a constructor function, never via the global `models.DB`. This enables testing and keeps dependencies explicit.

```go
// controllers/pokemon.go
type PokemonHandler struct {
	db    *gorm.DB
	cache cache.Cache
}

// c may be nil to disable caching.
func NewPokemonHandler(db *gorm.DB, c cache.Cache) *PokemonHandler {
	return &PokemonHandler{db: db, cache: c}
}
```

Cached handlers wrap their query in `serveCached(c, cache, key, ttl, load)` (`controllers/cache.go`), which sets `X-Cache: HIT|MISS` and coalesces concurrent misses. Keys and TTLs live in `api/cache/cache.go` under the `poke:` prefix.

**When adding a new controller:**
- Create the handler struct with a `db *gorm.DB` field (plus `cache cache.Cache` if it caches).
- Provide a `New<Name>Handler(db *gorm.DB, ...) *<Name>Handler` constructor.
- Place the file in `../../../api/controllers`.
- Annotate handler methods with Swaggo comments (`@Summary`, `@Tags`, `@Param`, `@Success`, `@Router`).

### 2. Route Registration — Feature-Based

Each feature domain has its own package under `../../../api/routes` with a `RegisterRoutes` function:

```go
// routes/pokemonroutes/routes.go
func RegisterRoutes(router *gin.RouterGroup, db *gorm.DB, c cache.Cache) {
	handler := controllers.NewPokemonHandler(db, c)
	// Define routes
}
```

Routes are registered in `../../../api/routes/setup.go`. Optional features are passed as `Option`s (`WithNewsletter`, `WithTrustedProxies`):

```go
func SetupRouter(db *gorm.DB, store storage.ObjectStore, c cache.Cache, opts ...Option) *gin.Engine {
	// gin.New, not gin.Default: requests are logged as JSON by requestLogger.
	router := gin.New()
	// SetTrustedProxies, Recovery, otelgin, requestLogger, metrics middleware ...
	v1 := router.Group("/api/v1")
	{
		pokemonroutes.RegisterRoutes(v1, db, c)
		typeroutes.RegisterRoutes(v1, db, c)
		evolutionroutes.RegisterRoutes(v1, db, c)
		assetroutes.RegisterRoutes(v1, store)
		newsletterroutes.RegisterRoutes(v1, o.newsletter)
		healthroutes.RegisterRoutes(v1, db)
	}
	return router
}
```

**When adding a new feature domain:**
- Create `api/routes/<feature>routes/routes.go` with a `RegisterRoutes(router *gin.RouterGroup, ...)` taking the dependencies it needs.
- Register it in `../../../api/routes/setup.go` inside the `/api/v1` group.
- If the feature is optional, add a `With<Feature>` option instead of a new `SetupRouter` parameter.
- Keep `gin.New()`; don't switch to `gin.Default()` (it adds gin's text logger).

### 3. Migrations — Two-Tier Strategy

**Critical**: The API server and the ingestion worker use different migration scopes.

- `models.ConnectDatabase()` — called by the API server and tests. Only auto-migrates `coreModels()`:
  - `PokemonSpecies`, `Pokemon`, `PokemonAbility`, `MoveType`, `Item`, `Move`, `Location`, `Region`, `EvolutionTrigger`, `Subscriber`, `NewsletterIssue`, `NewsletterDelivery`
- `models.MigrateAll(db)` — run by the worker at startup and the PostSync dispatcher hook. Migrates everything, adding:
  - `EvolutionChain`, `EvolutionChainLink`, `EvolutionDetails`
- Both take a Postgres advisory lock, so concurrent processes migrate in turn.

**Consequence**: A database started only by the API server will lack evolution tables. The worker or the SQL seed dump must run first.

**When adding a new model:**
- If the model is needed by the API server, add it to `coreModels()` in `../../../api/models/setup.go`.
- If the model is only populated by the worker, add it to `MigrateAll()` only.
- `EvolutionDetails` requires PostgreSQL 15+ for its `NULLS NOT DISTINCT` unique index.

### 4. Model Definitions

- Models live in `../../../api/models`.
- Use `GenericId` (uint alias) for primary keys that correspond to PokeAPI IDs.
- Use GORM tags for column names and relationships (`gorm:"foreignKey:..."`, `gorm:"constraint:..."`).
- For PostgreSQL array columns (e.g., damage type relationships), use `github.com/lib/pq` types (`pq.Int64Array`).
- Response structs (e.g., `ListPokemonResponse`) are also defined in `../../../api/models`.

### 5. Modern Go Language Idioms

Enforce these modern Go patterns in all new code:

| Use | Instead of |
|-----|------------|
| `any` | `interface{}` |
| `errors.Is(err, target)` | `err == target` |
| `slices.Contains(slice, item)` | manual loop |
| `slices.IndexFunc(slice, fn)` | manual loop |
| `maps.Clone(m)` / `maps.Keys(m)` | manual iteration |
| `for i := range n` | `for i := 0; i < n; i++` |
| `context.WithCancelCause` | `context.WithCancel` |
| `context.WithTimeoutCause` | `context.WithTimeout` |

### 6. Swagger Documentation & API Synchronization

- API-level annotations (`@BasePath`, `@title`, `@version`) live in `../../../api/main.go`.
- Handler-level annotations live in controller method comments (`@Summary`, `@Tags`, `@Param`, `@Success`, `@Failure`, `@Router`).
- `../../../api/docs` is generated by `swag init` — **do not hand-edit files in `docs/`**.
- After changing annotations or response models, regenerate: `cd api && swag init --parseDependency --parseInternal`.
- Swagger UI is served at `http://localhost:8080/swagger/index.html`.

### 7. Database & Schema Inspection via Postgres MCP

During backend development, leverage the PostgreSQL MCP server (`postgres` toolset) or `psql` to inspect schema state and verify queries:
- **Inspect table schemas and constraints**:
  - Check auto-migrated column types and nullability against Go model definitions in `../../../api/models`.
  - Validate foreign keys (`pokemon_species_id`, `move_type_id`).
- **Verify index creation**:
  - Confirm the `NULLS NOT DISTINCT` unique index on `evolution_details` exists when connected to PostgreSQL 15+.
- **Query verification**:
  - Test complex joins or aggregation queries with read-only SQL before embedding them in GORM queries.

### 8. Error Handling in Handlers

- Return structured JSON error payloads: `gin.H{"error": "Readable message"}`.
- Use appropriate HTTP status codes: `400` for validation, `404` for not found, `500` for server errors.
- Wrap errors with context using `fmt.Errorf("operation: %w", err)`.

### 9. Testing Patterns

Handler tests use `github.com/stretchr/testify/suite` with a real PostgreSQL database. Other dependencies have in-memory fakes: `cache.MemoryCache`, `storage.MemoryStore`, `mail.MemorySender`, `refresh.MockPokeAPIClient`.

```go
type ExampleTestSuite struct {
	suite.Suite
	router *gin.Engine
}

func (s *ExampleTestSuite) SetupTest() {
	models.ConnectDatabase()
	s.router = routes.SetupRouter(models.DB, nil, nil) // no store, no cache
}

func TestExampleSuite(t *testing.T) {
	suite.Run(t, new(ExampleTestSuite))
}
```

**Running tests:**
- Tests require a reachable PostgreSQL 15+ database.
- Use `scripts/test-db.sh test` from the repo root: it starts Postgres (5433), SeaweedFS S3 (9002) and Redis (6380) from `compose.test.yaml` and runs the suite. `storage` and `cache` integration tests skip unless `S3_ENDPOINT` / `REDIS_ADDR` are set.
- Or `eval "$(scripts/test-db.sh env)"`, then `cd api && go test -v ./...`.

**When writing new tests:**
- Place test files next to the code as `*_test.go` (e.g. `api/controllers/pokemon_test.go`), usually in the external `controllers_test` package.
- Use `httptest.NewRecorder()` and `http.NewRequest` to simulate requests.
- Test against the real Gin router with real database data.

### 10. Environment Configuration

- `models.ConnectDatabase()` loads the first of `.env`, `../.env` and `../../.env` that exists.
- Database variables: `DB_HOST`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_PORT` (optional, defaults to `5432`).
- Other features read `S3_*`, `REDIS_*`, `SMTP_*`, `LLM_*`, `TRUSTED_PROXIES` and `OTEL_*`; see the env table in `../../../api/README.md`.
- In Kubernetes, these are injected via the `api-config` ConfigMap and Vault-synced Secrets (Helm chart in cluster-gitops `apps/poke-db`).

---

## Key Constraints

- **No global DB in controllers** — always use constructor-injected `*gorm.DB`.
- **No direct `models.DB` access in handler methods** — use `h.db`.
- **Do not hand-edit `../../../api/docs`** — regenerate with `swag init`.
- **Evolution tables require `MigrateAll`** (the worker, the seed hook or the SQL dump) — `ConnectDatabase()` does not create them.
- **PostgreSQL 15+ is required** — evolution details use `NULLS NOT DISTINCT`.
- **Base path is `/api/v1`** — all routes are registered under this group.
