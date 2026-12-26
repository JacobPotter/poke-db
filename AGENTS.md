# AI Agent & Developer Guide: PokeDB

This guide provides technical specifications, architecture overviews, build instructions, testing strategies, and development conventions for AI coding assistants (GitHub Copilot, Claude Code, Junie, Cursor, etc.) and human developers working in the **PokeDB** repository.

---

## 1. Repository Layout & Tech Stack

PokeDB is organized as two independent applications. Kubernetes deployment manifests and ArgoCD configurations are
maintained in the dedicated [`cluster-gitops`](https://github.com/JacobPotter/cluster-gitops) repository. There is no
root-level build tool; commands are run from `api/`, `frontend/`, or the repository root.

- **Backend (`/api`)**:
  - **Runtime & Language**: Go 1.26 (`go.mod` specifies Go 1.26, module `github.com/JacobPotter/poke-db/api`).
  - **Frameworks & Libraries**: Gin Web Framework (`github.com/gin-gonic/gin`), GORM (`gorm.io/gorm`, `gorm.io/driver/postgres`), Swaggo (`github.com/swaggo/gin-swagger`), Testify (`github.com/stretchr/testify`).
  - **Database**: PostgreSQL 15+ with GORM auto-migrations and seed dump support.
  - **Object Storage**: MinIO (`github.com/minio/minio-go/v7`) bucket `poke-assets` for sprites, artwork, cries, type
    icons and item sprites (`api/storage`), served by `GET /api/v1/assets/*`.
  - **Response Cache**: Redis 7 via `github.com/redis/go-redis/v9` (`api/cache`), cache-aside for
    `GET /pokemon/:id`, `GET /type`, `GET /evolution/:id` and `GET /evolution/chain/:id` with an `X-Cache: HIT|MISS`
    header. Configured by `REDIS_*` env vars; unset `REDIS_ADDR` disables caching.
  - **Task Stream**: Redis Stream `stream:poke:tasks` (consumer group `poke-ingest-group`) for granular ingestion
    tasks (`api/tasks`, `api/queue`, `api/dispatcher`, `api/worker`). The dispatcher publishes typed work in batches;
    the worker pool consumes, retries, reclaims abandoned entries and writes terminal failures to
    `stream:poke:tasks:dlq`. The stream defaults to a 5,000-entry approximate max length and requires `noeviction`
    plus persistence, unlike the disposable response cache.
  - **External Ingestion**: The dispatcher publishes dependency-ordered PokeAPI tasks to Redis; the worker pool syncs
    entities, mirrors assets and flushes the response cache after each job phase. `cluster-gitops` runs the dispatcher
    nightly and as an Argo CD PostSync seed hook.
  - **Newsletter**: Double opt-in sign-up for a weekly "Pokémon of the Week" email (`api/newsletter`,
    `POST /api/v1/newsletter/{subscribe,confirm,unsubscribe}`). Email goes over SMTP via `github.com/wneessen/go-mail`
    (`api/mail`): the Google Workspace SMTP relay in production, Mailpit (`:8025`) in Docker Compose. Unset
    `SMTP_HOST` disables it (endpoints return `503`). Tests use `mail.MemorySender`. A weekly CronJob runs
    `cmd/newsletter send-weekly`, which picks a random species and has a model write prose around facts read from the
    database. `api/llm` talks to Ollama (`llama3.2:1b`, default), Claude (`claude-haiku-5-5`) or Gemini
    (`gemini-3.5-flash-lite`), picked by `LLM_PROVIDER`, each through its structured-output feature over plain
    net/http (no SDKs), and records each delivery so re-runs are
    safe. Tests fake the model with a `newsletter.Writer`. Email templates live in
    `api/newsletter/templates/` and `api/accounts/templates/` (embedded with `go:embed`): each HTML email defines
    `title`, `card` and optionally `width`/`preheader` for the shared `api/mail/templates/layout.html.tmpl` shell
    (parsed with `mail.HTMLTemplate`), with a plain-text `.txt.tmpl` alongside.
  - **Accounts**: Email and password accounts, plus Google and GitHub sign-in (`api/accounts`, `/api/v1/account/...`). Sign-up and password reset both
    email a single-use link to `/account?password=<token>`, and the password is set from that link, so an address is
    proved before it gets a password. Passwords are argon2id (`golang.org/x/crypto/argon2`). Sessions are Postgres rows
    holding the token's SHA-256, sent as the `pokedb_session` cookie (`HttpOnly`, `SameSite=Lax`, path `/api/`, `Secure`
    when `NEWSLETTER_BASE_URL` is https and the request is for its host). Account writes need a JSON body. Link emails
    go out after the response (`Service.Wait` waits for them). An account owns the `Subscriber` row with its address. Uses the same SMTP settings as the newsletter, and returns `503` without them. Provider sign-in
    (`accounts/oauth.go`) is the authorization code flow with PKCE over plain net/http; each provider turns on when its
    `OAUTH_GOOGLE_CLIENT_ID`/`_SECRET` or `OAUTH_GITHUB_CLIENT_ID`/`_SECRET` pair is set. It creates
    accounts from the provider's verified email, so an account can have no password, but joins an existing account only
    for addresses the provider still vouches for (Gmail and Workspace). Tests point `accounts.Provider` URLs at an `httptest` server.
    `accounts/settings.go` has the profile (display name, avatar and favorite Pokémon), password and email changes,
    unlinking and the JSON export; anything new stored about a person belongs in `models.AccountExport` too.
- **Frontend (`/frontend`)**:
  - **Runtime & Build**: Node.js 18+ (tested with Node 23 & npm 10), Vite 5, TypeScript 5.5, Tailwind CSS 3.4.
  - **State & Data Fetching**: `@tanstack/react-query` v5, `axios-hooks`.
  - **UI & Testing Tools**: React 18, Storybook 8, Vitest 2.1 (Playwright Chromium browser mode), `@testing-library/react`, Mock Service Worker (MSW).
- **Deployment & Infra**:
  - Maintained in the separate [JacobPotter/cluster-gitops](https://github.com/JacobPotter/cluster-gitops) repository
    (Kustomize base & overlays, ArgoCD Application configurations, and promotion workflows).

---

## 2. Quick Commands Reference

### Backend (run from `api/`)

```bash
go build -v ./...                       # Compile all backend packages
go run main.go                          # Start API server on :8080 (base path /api/v1)
go run ./cmd/dispatcher --all --wait    # Sync types, items/regions, Pokemon, moves/evolutions and assets in phases
go run ./cmd/dispatcher --assets-only   # Dispatch mirror tasks for upstream assets already referenced in the DB
go run ./cmd/dispatcher --all --wait --if-empty # Seed only when types or species are missing
go run ./cmd/dispatcher --pokemon-only --gen 1
go run ./cmd/dispatcher --serve         # Admin API on :8081; set DISPATCHER_BEARER_TOKEN in production
go run ./cmd/worker                    # Consume tasks; metrics and health on :8082
go run ./cmd/queue-admin info          # Inspect stream, consumers, pending entries and DLQ
go run ./cmd/queue-admin drain-dlq -dry-run # Summarize the DLQ; without -dry-run, delete those entries
go run ./cmd/queue-admin prune-consumers -dry-run # Consumers idle 1h+ with nothing pending; without -dry-run, delete them
go run ./cmd/newsletter send-weekly -dry-run    # Write and print a fresh issue (OLLAMA_URL, or LLM_PROVIDER=anthropic|gemini + API key); sends nothing
go run ./cmd/newsletter send-weekly -to a@b.com # Send this week's issue to one address
swag init --parseDependency --parseInternal  # Regenerate Swagger API docs (in docs/)
```

### Backend Testing

Tests connect to a real PostgreSQL 15+ database. The refresh suite uses `MockPokeAPIClient`, `storage.MemoryStore` and
`cache.MemoryCache` (no internet). `scripts/test-db.sh` manages local test containers: Postgres on port 5433, SeaweedFS
S3 on port 9002 and Redis on port 6380 (the `storage` and `cache` integration suites are skipped unless `S3_ENDPOINT` /
`REDIS_ADDR` are set). MinIO community images are no longer published, so the compose files use SeaweedFS as the
S3-compatible store:

```bash
# Run tests using the test-db script from repo root
scripts/test-db.sh test                # Run all backend tests
scripts/test-db.sh test ./controllers  # Run controller tests only

# Or export DB environment variables to run go test directly
eval "$(scripts/test-db.sh env)"
cd api
go test -v ./...                                                    # Run all backend tests
go test -v ./controllers                                            # Run handler test suites
go test -v ./controllers -run TestPokemonSuite/TestPokemonHandler_ListPokemon_Basic # Specific test method
go test -v ./refresh                                                # Per-entity sync, Postgres + mock PokeAPI tests
go test -v ./dispatcher ./worker                                    # Dispatcher/worker tests; Redis tests skip without REDIS_ADDR
```

Worker configuration uses `WORKER_CONCURRENCY`, `WORKER_MAX_ATTEMPTS`, `WORKER_READ_COUNT`, `WORKER_READ_BLOCK`,
`WORKER_RECLAIM_IDLE`, `WORKER_RECLAIM_INTERVAL`, `WORKER_RETRY_BASE_DELAY`, `WORKER_DRAIN_TIMEOUT` and
`WORKER_METRICS_ADDR`. PokeAPI requests are limited to 20/s with burst 5; worker retries use exponential backoff and
move permanent or exhausted tasks to the DLQ.

### Frontend (run from `frontend/`)

```bash
npm run dev            # Start Vite dev server on :5173 (proxies /api to localhost:8080)
npm run build          # Typecheck & build production bundle (tsc -b && vite build)
npm run lint           # Run ESLint
npm run storybook      # Start Storybook component explorer on :6006
npx vitest run         # Run unit and component tests once in headless Chromium
npx vitest run src/components/ui/tests/DarkModeButton.test.tsx     # Run single test file
npx vitest run -t "DarkModeButton"                                  # Run tests matching regex
```

> **Note on Vitest**: Vitest runs tests in real Chromium using Playwright browser mode. Ensure Playwright browsers are installed (`npx playwright install`) before running tests.

### Database Seeding

```bash
# Offline seed from repo root (fast & recommended)
psql -h localhost -U postgres -d pokedb -f api/seed/mock-dump.sql
```

---

## 3. Backend Architecture & Conventions

### Startup & Router Configuration
- `api/main.go` loads environment variables from `.env`, initializes database connection via `models.ConnectDatabase()`, connects to MinIO (`S3_*` env vars) and ensures the bucket exists, connects to Redis (`REDIS_*` env vars), builds the router with `routes.SetupRouter(models.DB, store, cache)`, and registers Swagger (`/swagger/*any`) and CORS middleware. The store is wrapped in `storage.LazyStore`: if MinIO is unreachable at startup, only `/api/v1/assets/*` fails (503), and the bucket check is retried on later asset requests (at most every 10s) until it succeeds. The worker wraps its store the same way, so asset tasks recover without a pod restart. If `REDIS_ADDR` is unset the cache is nil; if Redis is unreachable requests fall back to the database.
- `routes/setup.go` establishes the `/api/v1` route group and delegates to feature-specific route packages (`routes/pokemonroutes`, `routes/typeroutes`, `routes/evolutionroutes`, `routes/assetroutes`, `routes/newsletterroutes`, `routes/accountroutes`). Optional features are passed as options, e.g. `routes.SetupRouter(db, store, cache, routes.WithNewsletter(svc), routes.WithAccounts(accounts))`.
- **Constructor Injection**: Controllers in `controllers/` receive their `*gorm.DB` instance (and `cache.Cache`, which may be nil) via constructor functions (e.g. `NewPokemonHandler(db, cache)`), avoiding reliance on global state.
- **Cache-Aside**: Cached handlers wrap their query in `serveCached(c, cache, key, ttl, load)` (`controllers/cache.go`), which coalesces concurrent misses per key with `singleflight` so an expired hot key costs one DB query. Keys and TTLs live in `api/cache/cache.go` under the `poke:` prefix. Pokémon sync invalidates each species; the worker flushes `poke:*` when the last task in a job phase completes.

### Split Migration Architecture
Database migrations are split into two stages:
1. **Core Models (`models.ConnectDatabase()`)**: Executed on API server startup and integration test initialization. Runs `AutoMigrate` for `PokemonSpecies`, `Pokemon`, `PokemonAbility`, `MoveType`, `Item`, `Move`, `Location`, `Region`, `EvolutionTrigger`, `Subscriber`, `NewsletterIssue`, `NewsletterDelivery`, `User`, `Session` and `Identity`.
2. **Evolution Graph Models (`models.MigrateAll()`)**: Creates `EvolutionChain`, `EvolutionChainLink`, and `EvolutionDetails`. `EvolutionDetails` requires a `NULLS NOT DISTINCT` unique index (PostgreSQL 15+). The worker runs this migration at startup; the PostSync dispatcher hook runs before it consumes seed tasks.

### Ingestion Subsystem (`api/refresh`)
The dispatcher publishes tasks in four dependency phases and `--wait` does not continue until every task in the phase
is acknowledged or dead-lettered:
1. Move types (rows are upserted before damage relations so concurrent type tasks can resolve cyclic references).
2. Items and regions/locations.
3. Pokémon species and varieties, with genus, flavor text, habitat, generation, base stats and abilities (requires types).
4. Moves and evolution chains (moves link any learned-by Pokémon already present; chains require species).

Workers enqueue asset tasks for Pokémon sprites/artwork/cries, type icons and item sprites while preserving the parent
`JobID`. `--assets-only` scans the database for upstream URLs and dispatches mirror tasks. Assets are copied into MinIO
and database URLs are rewritten to `/api/v1/assets/<key>`; missing upstream assets clear the URL, while other failures
are retried by the worker. The worker flushes `poke:*` response cache keys when a job phase's final task completes.

### Go Coding Standards (Go 1.26)
- Use `any` instead of `interface{}`.
- Use `errors.Is(err, target)` instead of `err == target`.
- Prefer stdlib slice/map packages: `slices.Contains`, `slices.IndexFunc`, `slices.Max`, `slices.Min`, `maps.Clone`, `maps.Keys`.
- Use integer range loops: `for i := range n`.
- Handle context cancellation with `context.WithCancelCause` and `context.WithTimeoutCause`.
- Document endpoints with Swaggo annotations on handlers and run `swag init` when modifying routes or response types.
- Mark sections of a file that mixes kinds of code with one-line banners, `// --- Label: what's here ---`. Labels:
  `Setup` (process lifecycle), `Config` (flags, env, constants), `Wiring` (building dependencies), `Observability`,
  `Transport` (wire types and I/O), `Output` (rendering), `Logic` (domain decisions) and `Helpers`. Leave a blank line
  after a top-level banner so godoc doesn't fold it into the next doc comment.

---

## 4. Frontend Architecture & Conventions

### Data Flow & Server State
- Server state is managed exclusively via **TanStack Query v5**. Writes use `useMutation` hooks (see
  `src/query/hooks/useNewsletter.ts`).
- `src/query/api/` contains raw Axios request functions.
- `src/query/hooks/` provides custom React hooks wrapping queries.
- `src/query/keyFactories.ts` centralizes query key definitions.
- Default caching in `src/query/queryClient.ts` uses `staleTime: 10 * 60 * 1000` (10 minutes) and `refetchOnWindowFocus: false`.
- `src/loaders/` contains route prefetching loaders.

### Global UI State & Components
- Global UI state lives in React Contexts under `src/context/` (`DarkModeContext`, `MoveTypeContext`), never in Redux.
- Component structure under `src/components/`:
  - `layout/` — Shell, navigation, footer.
  - `pages/` — Top-level views (`PokemonPage`, `TypesPage`, `EvolutionsPage`, `NewsletterPage`). `NewsletterPage`
    (`/newsletter`) signs people up and handles the `?confirm=` / `?unsubscribe=` links from emails; the envelope
    button in the Pokédex header (`ui/NewsletterButton.tsx`) links to it. `AccountPage` (`/account`) signs people
    up (`?mode=register`), in and out, resets passwords (`?mode=forgot`), handles `?password=` links from account
    emails and `?oauthError=` from a failed provider sign-in, and shows the account in three tabs
    (`?tab=settings`, `?tab=data`), whose state lives in `account/useAccountPanels.ts`; the person button in the header (`ui/AccountButton.tsx`) links to it.
  - `pokemon/` — Domain components for Pokémon listing, details, and evolution summaries.
  - `moveTypes/` — Type charts and effectiveness summaries.
  - `ui/` — Base UI primitives, Pokédex frame, buttons, skeletons.
- Storybook 8 is configured in `package.json`, but no stories exist yet. Tests live in `tests/` folders next to components.
- The Pokédex frame renders one layout, picked by `useIsDesktop()` (`src/hooks/useMediaQuery.ts`): the two-screen
  desktop grid when the `md` screen matches (at least 768px wide and 501px tall), otherwise the mobile clamshell,
  which lays its halves side by side in phone landscape (`short`). Screens remount when the layout swaps, so keep
  state and side effects such as mutations in the page, not in screen content. Tests pick the layout with
  `page.viewport(...)`.

### Frontend Coding Standards
- Strict TypeScript: do not use `any`; use shared models from `src/models/`.
- Styling: Use Tailwind CSS utility classes; avoid inline styles.

---

## 5. Request Flow Across Environments

- **Local Development**: Browser → Vite Dev Server (`:5173`) → Proxy `/api` → Go API Server (`:8080`).
- **Production (Kubernetes)**: Browser → Nginx (serves static SPA bundle) → `location /api/` proxies to `http://api:8080/`. The trailing slash on `proxy_pass` preserves route resolution under `/api/v1`.

---

## 6. Testing Patterns & Examples

### Backend Test Pattern (Testify Suite)
Backend handler tests run against a real PostgreSQL database instance:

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

type PokemonTestSuite struct {
	suite.Suite
	router *gin.Engine
}

func (s *PokemonTestSuite) SetupTest() {
	models.ConnectDatabase()
	s.router = routes.SetupRouter(models.DB, nil, nil)
}

func TestPokemonSuite(t *testing.T) {
	suite.Run(t, new(PokemonTestSuite))
}

func (s *PokemonTestSuite) TestGetPokemonList() {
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

### Frontend Test Pattern (Vitest + Testing Library + MSW)
Component tests run in Chromium with MSW intercepting API calls (`src/test/mocks/handlers.ts`):

```tsx
import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import React from 'react';
import DarkModeButton from '../DarkModeButton';
import { DarkModeProvider } from '../../../../context/DarkModeContext';

describe('DarkModeButton', () => {
  it('renders theme toggle button', () => {
    render(
      <DarkModeProvider>
        <DarkModeButton />
      </DarkModeProvider>
    );
    const button = screen.getByRole('button');
    expect(button).toBeInTheDocument();
  });
});
```

---

## 7. Related Documentation

- [Project Overview & Quickstart](README.md)
- [System Architecture](ARCHITECTURE.md)
- [Contributing Guidelines](CONTRIBUTING.md)
- [Backend Development Guide](api/README.md)
- [Frontend Development Guide](frontend/README.md)
- [Kubernetes & GitOps Repository](https://github.com/JacobPotter/cluster-gitops)
