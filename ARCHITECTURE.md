# PokeDB System Architecture

This document provides a comprehensive technical overview of the **PokeDB** system architecture, data flow, database schema & migrations, external data ingestion, and GitOps CI/CD deployment model.

---

## 1. High-Level Architecture Overview

PokeDB is an online Pokédex application composed of a Go REST API, a React Single Page Application (SPA), a PostgreSQL relational database, and an ingestion subsystem that synchronizes data from PokeAPI.

```mermaid
graph TD
    subgraph External ["External Data Provider"]
        PokeAPI["PokeAPI (pokeapi.co)"]
        GitHubSprites["PokeAPI sprites & cries (raw.githubusercontent.com)"]
    end

    subgraph DataIngestion ["Data Ingestion Subsystem"]
        CronJob["dispatcher CronJob"]
        SeedHook["dispatcher PostSync seed hook"]
        Dispatcher["dispatcher (CLI / optional admin API)"]
        Worker["worker deployment (bounded consumers)"]
        CronJob --> Dispatcher
        SeedHook --> Dispatcher
        Dispatcher -->|batch task publish| TaskStream["Redis Stream"]
        TaskStream --> Worker
        PokeAPI -->|rate-limited entity sync| Worker
        GitHubSprites -->|asset download| Worker
    end

    subgraph DatabaseLayer ["Database Layer"]
        Postgres[("PostgreSQL 15+ (GORM / Tables / Indexes)")]
        Worker -->|Models & Evolutions Ingestion| Postgres
        MinIO[("MinIO bucket poke-assets")]
        Redis[("Redis response cache (poke:*)")]
        Worker -->|invalidate species / flush after job phase| Redis
        Worker -->|asset tasks| MinIO
        Worker -->|upsert entity rows| Postgres
        TaskStream -->|terminal failures| DLQ["Redis DLQ stream"]
    end

    subgraph BackendAPI ["Backend API (Go 1.26 / Gin)"]
        GinServer["Gin Web Framework (api/main.go)"]
        Routes["Route Handlers (pokemon, types, evolutions)"]
        GormORM["GORM ORM (AutoMigrate coreModels)"]
        
        GinServer --> Routes
        Routes --> GormORM
        GormORM <-->|SQL Queries / Connection Pool| Postgres
        Routes -->|GET /api/v1/assets/*| MinIO
        Routes <-->|Cache-aside: pokemon/:id, type, evolution| Redis
        Routes -->|newsletter confirmation email| SMTP["SMTP: Google Workspace relay (Mailpit locally)"]
    end

    subgraph Newsletter ["Weekly Newsletter"]
        NewsletterCron["newsletter CronJob (send-weekly)"]
        Model["Claude API claude-haiku-5-5 (production; LLM_PROVIDER also takes ollama or gemini)"]
        NewsletterCron -->|pick species, read facts, save issue & deliveries| Postgres
        NewsletterCron -->|JSON-schema prose| Model
        NewsletterCron -->|one email per subscriber| SMTP
    end

    subgraph Clients ["Client Layer"]
        BrowserDev["Browser (Local Dev :5173)"]
        ViteDev["Vite Dev Server (Proxy /api -> :8080)"]
        BrowserProd["Browser (Production)"]
        NginxProd["Nginx Reverse Proxy & Static Host"]
        ReactApp["React 18 + TanStack Query SPA"]

        BrowserDev --> ViteDev --> ReactApp
        ViteDev -->|Proxy /api| GinServer
        
        BrowserProd --> NginxProd --> ReactApp
        NginxProd -->|Proxy /api -> http://api:8080| GinServer
    end
```

---

## 2. Request Lifecycle & Routing Across Environments

### Local Development Environment
In local development, the frontend runs via Vite's development server (`http://localhost:5173`) and the API runs on `http://localhost:8080`.
- The frontend sends API requests to `/api/v1/...`.
- Vite's proxy configuration in `frontend/vite.config.ts` intercepts `/api` and proxies the requests directly to `http://localhost:8080`.

```mermaid
sequenceDiagram
    autonumber
    actor User as Developer / Browser
    participant Vite as Vite Dev Server (:5173)
    participant API as Go Gin API (:8080)
    participant DB as PostgreSQL Database (:5432)

    User->>Vite: GET / (Load SPA)
    Vite-->>User: HTML + React + Tailwind JS/CSS
    User->>Vite: GET /api/v1/pokemon?page=1&pageSize=20
    Vite->>API: Proxy GET /api/v1/pokemon?page=1&pageSize=20
    API->>DB: GORM Query (pokemon_species, move_types)
    DB-->>API: Result rows
    API-->>Vite: JSON Response (models.ListPokemonResponse)
    Vite-->>User: 200 OK (Rendered by TanStack Query)
```

### Production Environment (Kubernetes & Nginx)
In production container environments:
- An Nginx web server serves the compiled React static assets (`/usr/share/nginx/html`).
- The `location /api` block in `frontend/nginx.conf` proxies backend requests to the internal Kubernetes API service (`http://api:8080`).
- The trailing slash on `proxy_pass http://api:8080;` preserves route resolution under `/api/v1`.
- Direct client-side page routing (e.g. `/pokemon/charizard`, `/types`) is supported via Nginx's `try_files $uri $uri/ /index.html;` fallback.

---

## 3. Database Architecture & Split Migration Strategy

PokeDB utilizes **PostgreSQL 15+** with **GORM**. The database schema is divided into core application models and complex evolution graph models.

### Split Migration Mechanism

To decouple API startup from heavy migration logic and ensure schema stability:

1. **API Server Core Migrations (`models.ConnectDatabase()`)**:
   When the API server starts or tests connect, `models.ConnectDatabase()` executes `AutoMigrate()` **only** on core models:
   - `PokemonSpecies`
   - `Pokemon`
   - `PokemonAbility`
   - `MoveType`
   - `Item`
   - `Move`
   - `Location`
   - `Region`
   - `EvolutionTrigger`
   - `Subscriber` (newsletter double opt-in; see below)

2. **Evolution Tables & Full Migration (`models.MigrateAll()`)**:
   The evolution subsystem represents multi-branch evolution trees:
   - `EvolutionChain`
   - `EvolutionChainLink`
   - `EvolutionDetails`

   > **PostgreSQL 15+ Requirement**: `EvolutionDetails` utilizes a unique index with `NULLS NOT DISTINCT` to support flexible branching criteria while enforcing uniqueness across nullable fields.

   `PokemonSpecies` stores the English genus, generation, habitat and up to 10 distinct English Pokédex entries
   (newest first). `Pokemon` stores its six base stats as `stat_*` columns, and `PokemonAbility` holds each variety's
   ability slots. `GET /pokemon/:id` returns all of it; `GET /pokemon` leaves out flavor texts and abilities.

   The worker runs `models.MigrateAll()` at startup, and refresh integration tests run it before syncing evolution data.
   Kubernetes waits for the healthy worker Deployment before running the PostSync dispatcher seed hook. The API server
   continues to run only the core migrations.

```mermaid
classDiagram
    class PokemonSpecies {
        +uint ID
        +string Name
        +int Order
        +int GenderRate
        +int CaptureRate
        +int BaseHappiness
        +bool IsBaby
        +bool IsLegendary
        +bool IsMythical
        +string Genus
        +string Generation
        +string Habitat
        +string[] FlavorTexts
        +uint EvolutionChainID
    }

    class Pokemon {
        +uint ID
        +string Name
        +int Height
        +int Weight
        +int BaseExperience
        +uint SpeciesID
        +BaseStats BaseStats
        +MoveType[] Types
        +Move[] Moves
    }

    class PokemonAbility {
        +uint PokemonID
        +int Slot
        +string Name
        +bool IsHidden
    }

    class MoveType {
        +uint ID
        +string Name
        +DamageRelation DoubleDamageTo
        +DamageRelation HalfDamageTo
        +DamageRelation NoDamageTo
    }

    class Move {
        +uint ID
        +string Name
        +int Accuracy
        +int Power
        +int PP
        +uint TypeID
    }

    class EvolutionChain {
        +uint ID
        +EvolutionChainLink BabyTriggerItem
    }

    class EvolutionChainLink {
        +uint ID
        +uint EvolutionChainID
        +uint SpeciesID
        +uint ParentLinkID
        +bool IsBaby
    }

    class EvolutionDetails {
        +uint ID
        +uint EvolutionChainLinkID
        +uint TriggerID
        +int MinLevel
        +uint ItemID
        +uint HeldItemID
        +string TimeOfDay
        +int MinHappiness
    }

    PokemonSpecies "1" <-- "1..*" Pokemon : has variations
    Pokemon "1" --> "0..*" PokemonAbility : has abilities
    PokemonSpecies "*" --> "1" EvolutionChain : belongs to
    EvolutionChain "1" --> "1..*" EvolutionChainLink : contains links
    EvolutionChainLink "1" --> "0..*" EvolutionDetails : triggered by
    Pokemon "*" --> "*" MoveType : typed as
    Move "*" --> "1" MoveType : belongs to
```

### Newsletter Subscriptions

`POST /api/v1/newsletter/subscribe` normalizes the address, inserts a `pending` `Subscriber` if none exists (an
`ON CONFLICT DO NOTHING` insert followed by a row lock, so concurrent sign-ups can't race), stores the SHA-256 of a new
256-bit confirmation token and emails the link `NEWSLETTER_BASE_URL/newsletter?confirm=<token>`. The response is the
same `202` for new, pending and already-confirmed addresses, so it doesn't reveal who is subscribed; an address is
mailed at most once per 10 minutes, and sign-ups are rate limited per client IP and globally. The client IP comes from
`X-Forwarded-For` only when the request arrives from a `TRUSTED_PROXIES` address, so clients can't choose their own.

The SPA's `/newsletter` page posts the token to `/newsletter/confirm` (links work for 48 hours), so link scanners that
fetch URLs in emails can't confirm or unsubscribe anyone. Every subscriber also has a stable unsubscribe token used by
the site's unsubscribe link and the RFC 8058 `List-Unsubscribe` one-click header.

The weekly `newsletter send-weekly` CronJob saves one `NewsletterIssue` per week (unique `week_start`) before sending,
with the facts and the model's write-up as JSON, so a retry reuses the same Pokémon and text. Each email is rendered
from it with the subscriber's own unsubscribe link, and a `NewsletterDelivery` row (primary key issue + subscriber)
is written once the mail server accepts it, so re-runs send only to subscribers still missing the issue.

### Accounts

Accounts (`api/accounts`, `/api/v1/account/...`) use email and password. `POST /account/register` inserts a `User`
without a password if none exists and emails `NEWSLETTER_BASE_URL/account?password=<token>`; an address that already
has an account gets a reset link instead, and the response is the same `202` either way. `POST /account/password-reset`
emails a reset link only to existing accounts. Each link's token is stored as a SHA-256, works once, and expires (24
hours for sign-up, 1 hour for reset); an address is mailed at most once per 10 minutes. `POST /account/password` sets
the password from the link: that is what verifies the address, so nobody can pre-register someone else's address with
a password they know. Setting a password signs out every other session.

Passwords are hashed with argon2id (19 MiB, 2 passes, 1 thread) in PHC format. Sign-in compares against a dummy hash
when there is no account, so timing doesn't reveal who is registered, and is rate limited per client IP and per
address. A session is a `Session` row holding the SHA-256 of a random token, valid for 30 days, sent as the
`pokedb_session` cookie: `HttpOnly`, `SameSite=Lax`, path `/api/`, and `Secure` on the public https
host (browsers refuse it on the plain HTTP LAN host). Account writes
must send `Content-Type: application/json`, which a cross-site form can't.

People can also sign in with Google or GitHub. `GET /account/oauth/{provider}/start` stores a random state and PKCE
verifier in the `pokedb_oauth` cookie (10 minutes, `HttpOnly`, `SameSite=Lax`) and redirects to the provider;
`GET /account/oauth/{provider}/callback` checks the state, swaps the code for tokens, reads the person's
identity and redirects to `/account`, with `?oauthError=<code>` if it failed. The token is used once and not stored.
An `Identity` row maps the provider's permanent user ID to an account, so a login keeps its account if its address
changes. A login not seen before creates an account with its verified address and no password; logins with no verified
address are refused. If that address already has an account, the login joins it only when the provider vouches that the
person still owns the address, which Google does for Gmail and Workspace. Other addresses were checked once and may have
a new owner since, so those logins get `exists` and the person signs in as usual, then links
the provider in settings. `GET /account/providers` lists the providers that are configured.

A signed-in account can also link a login directly, with `POST /account/identities/{provider}`, which needs the password
if the account has one and returns the provider's address to open. The login's address may then differ from the
account's, since the session proves who is asking. The account is emailed about the new login.
`DELETE /account/identities/{provider}` unlinks one, unless that would leave no way to sign in.

`PUT /account/profile` sets a display name and an avatar and favorite Pokémon, stored as species IDs without foreign keys
so accounts never block reseeding Pokémon data. `PUT /account/password` needs the current password, if there is one, and
signs out the other sessions. `POST /account/email` emails a link to the new address, and `POST /account/email/confirm`
switches to it. Confirming needs a session of the same account, so clicking someone else's link does nothing. The
subscriber row then moves along, other sessions end, links sent to the old address stop working, and the old address is
told. Changing or resetting the password, or `DELETE /account/email`, drops a pending change. An address that already has
a verified account is refused at confirmation, not earlier, so the request doesn't reveal who has an account.
`GET /account/export` downloads everything stored about the account, without secrets.

An account owns the `Subscriber` row with its address, so signing up with a subscribed address adopts the
subscription. `PUT /account/newsletter` subscribes without a confirmation email, since the address is verified.
`DELETE /account` asks for the password again, or for the email address if the account has no password, then deletes the
account, its sessions, its identities, its subscriber row and that row's delivery records in one transaction.

---

## 4. Ingestion Subsystem (`api/refresh`)

The data ingestion engine fetches relational entity data from PokeAPI and transforms it into PostgreSQL records.

### Execution Dependency Order

Relational foreign keys and associations are handled by dispatcher phases; `--wait` waits for each phase's tracked tasks
to reach a terminal state before publishing the next:

```mermaid
flowchart TD
    Start([Dispatcher]) --> Types[Types]
    Types --> Wait1[Wait for job pending = 0]
    Wait1 --> ItemsRegions[Items + Regions/Locations]
    ItemsRegions --> Wait2[Wait for job pending = 0]
    Wait2 --> Pokemon[Pokemon + Species]
    Pokemon --> Wait3[Wait for job pending = 0]
    Wait3 --> MovesEvolution[Moves + Evolution Chains]
    MovesEvolution --> Wait4[Wait for job pending = 0]
    Wait4 --> Complete([Ingestion Complete])
```

1. **Move Types**: Rows are upserted before damage relations so simultaneous type tasks can resolve cyclic references.
2. **Items and Locations/Regions**: Item sprites are enqueued by workers; each region sync fetches its locations.
3. **Pokémon and Species**: Requires move types and syncs each species with all of its varieties.
4. **Moves and Evolution Chains**: Moves link learned-by Pokémon already present; chains require species and upsert any
   missing evolution triggers.

Each task increments its job's Redis counters before publication. Workers atomically acknowledge and decrement on
success or after DLQ publication; the dispatcher treats a phase with terminal failures as an error. When object storage
is configured, Pokémon, type and item syncs enqueue asset mirror tasks with the same `JobID`, so the phase cannot finish
before its dependent assets. `--assets-only` publishes tasks for upstream URLs currently stored in the database.
Workers reuse existing MinIO objects, rewrite mirrored URLs to `/api/v1/assets/<key>`, clear URLs for upstream 404s,
and retry other failures. The last task in each phase flushes `poke:*` response cache keys.

### Response Cache

The API caches hot, rarely-changing reads in Redis using cache-aside (`controllers/cache.go`, `api/cache`):
`GET /pokemon/:id` → `poke:species:{id}` (24h), `GET /type` → `poke:types:matrix` (7d),
`GET /evolution/:id` → `poke:evolution:{id}` (24h) and `GET /evolution/chain/:id` → `poke:evolution:chain:{id}` (24h).
A hit is written straight from Redis without querying Postgres; responses carry `X-Cache: HIT` or `X-Cache: MISS`.
Redis errors fall back to the database and never fail a request.

### Ingestion Task Stream

Granular ingestion work is described by typed payloads in `api/tasks` (`SyncPokemonTask`, `SyncEvolutionTask`,
`SyncTypeTask`, `SyncItemTask`, `SyncRegionTask`, `SyncMoveTask`, `DownloadAssetTask`, `GenerateVectorTask`) wrapped in a
`tasks.Message` envelope with a job correlation ID.
`api/dispatcher` filters PokeAPI indexes by entity, generation, explicit IDs or inclusive ID range, then publishes
in chunks of at most 100 messages to `stream:poke:tasks`. The optional admin service accepts `POST /api/v1/admin/sync`
and can require `DISPATCHER_BEARER_TOKEN`; `/healthz` and `/metrics` expose service and queue state.

`api/worker` runs a bounded consumer pool (`COUNT 10`, blocking reads, hostname consumer IDs), limits upstream PokeAPI
requests to 20/s with burst 5, retries transient failures with exponential backoff, reclaims deliveries idle for five
minutes, and acknowledges only after processing or successful DLQ publication. Permanent errors and exhausted retries
are copied to `stream:poke:tasks:dlq`. Per-item syncs are ID-based upserts; Pokémon sync invalidates its species key,
and each phase's completion hook flushes all response cache entries. Job counters live at `stream:poke:job:<id>` for
seven days and track total, pending, succeeded and failed tasks; `XACK` and counter updates are atomic, so reclaimed or
duplicate deliveries cannot complete a job twice.

Unlike the response cache, the stream is not disposable: the Redis instance holding it must use `maxmemory-policy
noeviction` (or be separate from the cache) and have persistence enabled. `go run ./cmd/queue-admin init|info|publish-sample`
creates the group and inspects stream length, consumers, pending entries and DLQ length; `queue-admin drain-dlq
[-dry-run]` summarizes dead-lettered tasks by type and reason and deletes the entries present when it starts; `queue-admin
prune-consumers [-idle 1h] [-dry-run]` deletes consumers left by killed workers (idle, nothing pending; workers remove
their own consumer on graceful shutdown); `redis-cli XINFO GROUPS
stream:poke:tasks` shows the group. Stream publishing defaults to an approximate max length of 5,000.

---

## 5. Frontend Architecture & State Management

The frontend is built with React 18, TypeScript, Tailwind CSS, and TanStack Query.

```mermaid
graph TD
    subgraph UIComponents ["UI Component Hierarchy (src/components/)"]
        Layout["Layout & Navbar (layout/)"]
        Pages["Page Views (pages/): PokemonPage, TypesPage, EvolutionsPage"]
        PokemonDomain["Pokemon Components (pokemon/): List, Details, EvolutionSummary"]
        MoveTypeDomain["Type Components (moveTypes/): TypesChart, TypesSummary"]
        UIPrimitives["UI Primitives (ui/): Pokedex, DarkModeButton, Skeletons"]
    end

    subgraph StateManagement ["State & Data Management"]
        ReactContext["React Contexts (src/context/): DarkModeContext, MoveTypeContext"]
        TanStackQuery["TanStack Query Hooks (src/query/hooks/)"]
        QueryClient["QueryClient (10-minute staleTime, no window refetch)"]
        KeyFactories["Query Key Factories (src/query/keyFactories.ts)"]
        APIClient["API Layer (src/query/api/): Axios Fetchers"]
    end

    Pages --> PokemonDomain
    Pages --> MoveTypeDomain
    Layout --> UIPrimitives
    PokemonDomain --> TanStackQuery
    MoveTypeDomain --> TanStackQuery
    UIPrimitives --> ReactContext
    TanStackQuery --> KeyFactories
    TanStackQuery --> QueryClient
    TanStackQuery --> APIClient
```

### Caching Strategy
- **Query Cache (`src/query/queryClient.ts`)**: Configured with a default `staleTime` of 10 minutes (`1000 * 60 * 10`) and `gcTime` of 15 minutes.
- **Window Focus Refetching**: Disabled (`refetchOnWindowFocus: false`) to avoid redundant requests against static data.
- **Loaders**: `src/loaders/` provides prefetching routines for Pokémon detail and evolution chain screens.

---

## 6. CI/CD & GitOps Promotion Model

PokeDB uses GitHub Actions in this repository for continuous integration and container image publishing, combined with a
dedicated GitOps repository ([`cluster-gitops`](https://github.com/JacobPotter/cluster-gitops)) and ArgoCD for
deployments.

```mermaid
sequenceDiagram
    autonumber
    actor Dev as Developer
    participant GH as GitHub (JacobPotter/poke-db)
    participant CI as GitHub Actions CI
    participant GHCR as GitHub Container Registry (ghcr.io)
   participant GitOps as GitOps Repo (cluster-gitops)
    participant Argo as ArgoCD Controller
    participant K8s as Kubernetes Cluster

    Dev->>GH: Push commit to PR #123
    GH->>CI: Trigger CI Workflow (.github/workflows/ci.yml)
    CI->>CI: Run Go tests, Vitest browser tests, Lint, Typecheck
    CI->>GHCR: Push images :pr-123
    
    opt PR has "preview" label
        Dev->>GH: Add label "preview"
        Argo->>GH: ApplicationSet detects label "preview" on PR #123
       Argo ->> GitOps: Fetch apps/poke-db/overlays/preview
        Argo->>K8s: Deploy to namespace poke-db-pr-123 (images :pr-123)
        K8s->>K8s: PostSync hook seeds DB if empty
        Argo->>GH: Post commit status check (continuous-delivery/poke-db-pr-123)
    end

    Dev->>GH: Merge PR #123 to main
    GH->>CI: Trigger CI on main branch
    CI->>GHCR: Push images :latest and :sha-abc1234
    CI->>GitOps: repository_dispatch (promote-prod)
   GitOps ->> GitOps: promote.yml updates apps/poke-db/overlays/prod/kustomization.yaml
    Argo->>GitOps: Detects commit on main
   Argo ->> K8s: Sync apps/poke-db/overlays/prod to namespace poke-db
    Argo->>GH: Post commit status check (continuous-delivery/poke-db-prod)
```

### Production Release Pipeline
1. Pull requests run backend and frontend test suites and publish preview container images (`ghcr.io/jacobpotter/poke-db-api:pr-<N>` and `ghcr.io/jacobpotter/poke-db-frontend:pr-<N>`).
2. When merged to `main`, CI tags images with `:latest` and `:sha-<short>`.
3. The `deploy-prod` GitHub Actions job sends a `repository_dispatch` event (`promote-prod`) with image tags and commit
   metadata to `JacobPotter/cluster-gitops`.
4. The promotion workflow in `cluster-gitops` updates `apps/poke-db/overlays/prod/kustomization.yaml` with the new short
   SHA tag and commits the change.
5. ArgoCD detects the change on `cluster-gitops` `main`, synchronizes manifests, and performs a rolling update of the
   `poke-db` production namespace.
6. ArgoCD notifications report sync status and pod health back to GitHub commit statuses.

---

## Related Documentation

- [Project Overview & Quickstart](README.md)
- [Contributing Guidelines](CONTRIBUTING.md)
- [Backend Development Guide](api/README.md)
- [Frontend Development Guide](frontend/README.md)
- [Kubernetes & GitOps Repository](https://github.com/JacobPotter/cluster-gitops)
