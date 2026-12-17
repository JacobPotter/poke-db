---
name: pokeapi-data-ingestion
description: Use when working with the PokeAPI data ingestion pipeline (api/dispatcher, api/worker, api/tasks, api/queue, api/refresh). Covers dispatch phases, task types, retries and the DLQ, adding new entity types, seeding (--if-empty, the offline dump), and debugging partial syncs.
---
# PokeAPI Data Ingestion Protocol

## Context
- **Dispatcher**: `../../../api/cmd/dispatcher` + `../../../api/dispatcher` — lists PokeAPI resources and publishes typed tasks.
- **Worker**: `../../../api/cmd/worker` + `../../../api/worker` — consumes tasks, syncs one entity per task, retries, dead-letters.
- **Tasks & stream**: `../../../api/tasks` (payload types) and `../../../api/queue` (Redis Stream client).
  - Stream `stream:poke:tasks`, consumer group `poke-ingest-group`, DLQ `stream:poke:tasks:dlq`.
- **Per-entity sync**: `../../../api/refresh` (`RefreshDB.SyncPokemon`, `SyncType`, `SyncItem`, `SyncRegion`, `SyncMove`, `SyncEvolutionChain`, `MirrorAssetTask`).
- **API client**: `github.com/JacobPotter/pokeapi-go`, behind the `refresh.PokeAPIClient` interface (`MockPokeAPIClient` in tests). Requests are limited to 20/s, burst 5.
- **Database**: PostgreSQL 15+ (evolution tables need `NULLS NOT DISTINCT`).
- The API server does not ingest data.

---

## Execution Steps

### 1. Dispatch Phases

`Orchestrator.RunAndWait` (`../../../api/dispatcher/publisher.go`) publishes in dependency phases. With `--wait`, each phase must be acknowledged or dead-lettered before the next one starts:

```
1. Move types                  (upserted before damage relations, so concurrent type tasks resolve cyclic references)
2. Items, regions/locations
3. Pokémon species + varieties (genus, flavor text, habitat, generation, stats, abilities; needs types)
4. Moves, evolution chains     (moves link learned-by Pokémon already present; chains need species)
```

Workers enqueue `download_asset` tasks (sprites, artwork, cries, type icons, item sprites) with the parent `JobID`. Assets are copied into the S3 bucket and DB URLs are rewritten to `/api/v1/assets/<key>`. A missing upstream asset clears the URL; other failures retry.

The worker flushes the `poke:*` response cache when the last task of a job phase completes.

### 2. Task Types

Defined in `../../../api/tasks/schemas.go`: `sync_type`, `sync_item`, `sync_region`, `sync_pokemon`, `sync_move`, `sync_evolution` and `download_asset`. Their handlers are registered in `NewRouter` in `../../../api/worker/router.go`.

### 3. Retries and the DLQ

- Failed tasks retry with exponential backoff up to `WORKER_MAX_ATTEMPTS`.
- Wrap an error with `worker.Permanent(err)` when retrying can't help; it goes straight to the DLQ.
- Entries idle longer than `WORKER_RECLAIM_IDLE` are reclaimed from dead consumers.
- Failed fetches are skipped, never stored as nil/zero entries: one transient PokeAPI error must not drop a whole entity type.

### 4. Running Ingestion

```bash
cd api
go run ./cmd/worker                              # Consume tasks; metrics and health on :8082
go run ./cmd/dispatcher --all --wait             # Full sync, phase by phase
go run ./cmd/dispatcher --all --wait --if-empty  # Seed only when move types or species are missing
go run ./cmd/dispatcher --pokemon-only --gen 1   # Subset: also --types-only, --items-only, --regions-only, --moves-only, --evolution-only, --ids, --range, --limit
go run ./cmd/dispatcher --assets-only            # Mirror upstream assets already referenced in the DB
go run ./cmd/dispatcher --serve                  # Admin API on :8081 (set DISPATCHER_BEARER_TOKEN in production)
go run ./cmd/queue-admin info                    # Stream, consumers, pending entries, DLQ
go run ./cmd/queue-admin drain-dlq -dry-run      # Summarize the DLQ; without -dry-run, delete it
go run ./cmd/queue-admin prune-consumers -dry-run
```

Redis needs `noeviction` and persistence for the stream (unlike the disposable response cache).

### 5. Ingestion in Kubernetes (cluster-gitops `apps/poke-db`, Helm)

| Resource | Template | Schedule | Command |
|---|---|---|---|
| **CronJob** `dispatcher` | `templates/dispatcher-cronjob.yaml` | `dispatcher.schedule` (00:00 UTC) | `/app/dispatcher --all --wait` |
| **PostSync hook** `dispatcher-seed` | `templates/dispatcher-seed-hook.yaml` | After every Argo CD sync | `/app/dispatcher --all --wait --if-empty` |
| **Deployment** `worker` | `templates/worker.yaml` | Always on | `/app/worker` |

All three use the API image, which ships `poke-api`, `dispatcher`, `worker`, `queue-admin` and `newsletter`.

```bash
kubectl create job --from=cronjob/dispatcher dispatcher-manual -n poke-db
kubectl logs -n poke-db deploy/worker --tail=100
kubectl exec -n poke-db deploy/worker -- /app/queue-admin info
```

### 6. Adding a New Entity Type

1. **Model** in `../../../api/models`; add it to `coreModels()` in `../../../api/models/setup.go` (API runtime), or to `MigrateAll()` if only the worker needs it.
2. **Sync method** on `RefreshDB` in `../../../api/refresh/sync.go`: fetch one resource, transform, upsert idempotently.
3. **Task type** and payload in `../../../api/tasks/schemas.go`.
4. **Worker handler** registered in `NewRouter` in `../../../api/worker/router.go`. Return `worker.Permanent` for errors retrying can't fix.
5. **Dispatcher**: add the `Entity`, its endpoint and a `--<entity>-only` flag; place it in the right phase in `RunAndWait`, after its dependencies.
6. **Tests** with `MockPokeAPIClient`, `storage.MemoryStore` and `cache.MemoryCache` (no internet).
7. **API endpoint and frontend** if it should be queryable (controller, `routes/<entity>routes`, `src/query/{api,hooks}`).

### 7. Tests

```bash
scripts/test-db.sh test ./refresh ./dispatcher ./worker   # Postgres 5433, Redis 6380, SeaweedFS 9002
```

- `api/refresh/refresh_test.go`: per-entity sync against Postgres + mock PokeAPI.
- `api/dispatcher/dispatcher_test.go`, `api/worker/*_test.go`: Redis tests skip unless `REDIS_ADDR` is set.

### 8. Debugging with SQL

Use `psql` or a Postgres MCP server:

```sql
SELECT 'move_types', count(*) FROM move_types
UNION ALL SELECT 'items', count(*) FROM items
UNION ALL SELECT 'locations', count(*) FROM locations
UNION ALL SELECT 'pokemon_species', count(*) FROM pokemon_species
UNION ALL SELECT 'moves', count(*) FROM moves
UNION ALL SELECT 'evolution_chains', count(*) FROM evolution_chains;
```

| Symptom | Likely cause |
|---|---|
| Phase never finishes with `--wait` | Worker not running or crash-looping; check `queue-admin info` for pending entries |
| Entities missing after a run | Tasks dead-lettered; `queue-admin drain-dlq -dry-run` summarizes why |
| Evolution chains fail | PostgreSQL < 15, or species not synced yet |
| Stale API responses | Cache not flushed; the worker flushes `poke:*` at the end of each phase |

### 9. Offline Seed Alternative

```bash
psql -h localhost -U postgres -d pokedb -f api/seed/mock-dump.sql   # from repo root
```

Instant, and doesn't depend on PokeAPI.

---

## Key Constraints

- **Phase order matters**: types → items/regions → Pokémon → moves/evolutions.
- **One entity per task, idempotent upserts**: a task may run more than once.
- **Permanent errors go to the DLQ**; transient ones retry with backoff.
- **`--if-empty` checks `move_types` and `pokemon_species`**: it skips only when both have rows, so a partial seed is retried.
- **The stream Redis needs `noeviction` + persistence.**
- **PostgreSQL 15+ is required** for `NULLS NOT DISTINCT`.
- **The API server does not ingest data**: only the dispatcher and worker do.
