---
name: docker-container-builds
description: Use when working with Docker images, the CI build-and-push workflow, image tagging strategy, or production promotion. Covers the API and frontend Dockerfiles, GHCR publishing, PR-specific image tags and the cluster-gitops Helm promotion.
---
# Docker Container Builds Protocol

## Context
- **API image**: `../../../api/Dockerfile` — multi-stage Go build → Debian slim runtime, five binaries.
- **Frontend image**: `../../../frontend/Dockerfile` — multi-stage Node build → nginx runtime.
- **Registry**: GitHub Container Registry (GHCR) — `ghcr.io/jacobpotter/poke-db-{api,frontend}`.
- **Tagging**: `:pr-<N>` and `:sha-<short>` on PRs; `:sha-<short>`, `:<short>` and `:latest` on merge to `main`.
- **Deployment**: the Helm chart `apps/poke-db` in [cluster-gitops](https://github.com/JacobPotter/cluster-gitops), synced by Argo CD to k3s.

---

## Execution Steps

### 1. API Dockerfile — Multi-Stage Build

**File**: `../../../api/Dockerfile`

```dockerfile
FROM golang:1.26-bookworm AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .

# Reported as the service.version trace attribute; CI passes the image tag.
ARG VERSION=dev
ENV LDFLAGS="-X github.com/JacobPotter/poke-db/api/telemetry.Version=${VERSION}"

# Build into /out: /app/dispatcher and /app/worker are source package directories.
RUN go build -buildvcs=false -ldflags="$LDFLAGS" -o /out/poke-api ./main.go \
    && go build -buildvcs=false -ldflags="$LDFLAGS" -o /out/dispatcher ./cmd/dispatcher \
    && go build -buildvcs=false -ldflags="$LDFLAGS" -o /out/worker ./cmd/worker \
    && go build -buildvcs=false -ldflags="$LDFLAGS" -o /out/queue-admin ./cmd/queue-admin \
    && go build -buildvcs=false -ldflags="$LDFLAGS" -o /out/newsletter ./cmd/newsletter

FROM debian:bookworm-slim
WORKDIR /app
RUN apt-get update && apt-get install -y ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=builder /out/poke-api /out/dispatcher /out/worker /out/queue-admin /out/newsletter /app/
EXPOSE 8080
CMD ["/app/poke-api"]
```

**Key points:**
- **Five binaries in one image**, each run by a different Kubernetes workload:
  - `poke-api`: the API Deployment (default `CMD`).
  - `dispatcher`: the nightly CronJob and the Argo CD PostSync seed hook.
  - `worker`: the task consumer Deployment.
  - `queue-admin`: run by hand with `kubectl exec` to inspect or drain the stream.
  - `newsletter`: the weekly CronJob.
- **Build into `/out`**: `/app/dispatcher` and `/app/worker` are source directories, so binaries can't be written there.
- **`VERSION` build arg** sets `telemetry.Version` (trace `service.version`); CI passes the image tag.
- **`-buildvcs=false`**: disables VCS stamping, which fails in CI.
- **Runtime image**: `debian:bookworm-slim` with only `ca-certificates` (HTTPS to PokeAPI, SMTP, LLM providers).

### 2. Frontend Dockerfile — Multi-Stage Build

**File**: `../../../frontend/Dockerfile`

```dockerfile
FROM node:18-bookworm AS builder
WORKDIR /app
COPY package*.json ./
RUN npm ci
COPY . .
# The image tag (CI build arg), reported as Faro app.version.
ARG VERSION=dev
ENV VITE_APP_VERSION=$VERSION
RUN npm run build

FROM nginx:1.27-alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=builder /app/dist /usr/share/nginx/html
EXPOSE 80
CMD ["nginx", "-g", "daemon off;"]
```

**Key points:**
- **Build stage**: `npm run build` includes the `tsc -b` typecheck.
- **`VERSION`** becomes `VITE_APP_VERSION` (Faro `app.version`).
- **nginx.conf** (`../../../frontend/nginx.conf`): `location /api/` proxies to `http://api:8080/`. The trailing slash on `proxy_pass` preserves route resolution under `/api/v1`.

### 3. CI Image Tagging

**Workflow**: `../../../.github/workflows/_publish-image.yml` (called from `ci.yml` for `api` and `frontend`)

| Event | Tags pushed | Used by |
|---|---|---|
| **Pull request** | `:pr-<N>`, `:sha-<short>` | Preview environments |
| **Push to main** | `:sha-<short>`, `:<short>`, `:latest` | Production (`sha-<short>`); `latest` for local/manual use |

Builds use the GHA cache and pull through `mirror.gcr.io` (BuildKit image and a `docker.io` registry mirror) to avoid Docker Hub's anonymous pull limit.

### 4. CI Pipeline and Promotion

```
PR or push to main
  → changes (path filter)
    → backend tests (if api/ changed, always on push)
    → frontend tests (if frontend/ changed, always on push)
  → publish (both images; skipped if a test suite failed)
    → deploy-prod (push to main only, _deploy-prod.yml)
      → repository_dispatch "promote-prod" to cluster-gitops
      → promote.yml sets api.image.tag / frontend.image.tag in apps/poke-db/values-prod.yaml
      → Argo CD syncs poke-db-prod
```

Production never deploys `:latest`. The image tags in `values-prod.yaml` are managed by `promote.yml`; don't edit them by hand.

**Reusable workflows**: job bodies are in `_*.yml` files (`_test-backend.yml`, `_test-frontend.yml`, `_publish-image.yml`, `_deploy-prod.yml`). `ci.yml` only defines the job graph and triggers.

### 5. Local Image Building

```bash
docker compose up --build    # Builds local images and starts the full stack

docker build -t ghcr.io/jacobpotter/poke-db-api:latest ./api
docker build -t ghcr.io/jacobpotter/poke-db-frontend:latest ./frontend
```

Test dependencies for the backend suite run from `../../../compose.test.yaml` via `scripts/test-db.sh` (Postgres 5433, SeaweedFS 9002, Redis 6380).

### 6. Modifying Dockerfiles

**API Dockerfile:**
- Keep all five binaries: the cluster's Deployments and CronJobs run them by path (`/app/<name>`).
- When adding a new `cmd/<name>`, add a build line and include it in the `COPY`.
- Keep `-buildvcs=false` and the `VERSION` ldflags.

**Frontend Dockerfile:**
- `npm run build` typechecks; broken types fail the image build.
- The nginx config must keep proxying `/api/` to the Go API.
- Keep the nginx version pinned (currently `1.27-alpine`).

---

## Key Constraints

- **All five binaries ship in the API image**: `poke-api`, `dispatcher`, `worker`, `queue-admin`, `newsletter`.
- **Production uses `sha-<short>` tags only**, committed to `values-prod.yaml` by cluster-gitops' `promote.yml`.
- **`:latest` is for local/manual use**: pushed by CI but never deployed.
- **Frontend build includes typecheck**: `npm run build` runs `tsc -b` first.
- **nginx `proxy_pass` trailing slash** keeps Go routes resolving under `/api/v1`.
- **`-buildvcs=false` is required** in CI builds.
