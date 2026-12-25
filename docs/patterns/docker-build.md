# Docker Build Patterns

This guide documents the optimized Dockerfile patterns used across the xstockstrat platform,
including the two toolchain containers (`Dockerfile.codegen`, `Dockerfile.e2e`) that are NOT part
of `docker-compose.yml` but provide hermetic CI/local environments.

## Overview

| Pattern | Language | Services | Use Case |
|---|---|---|---|
| [Node.js Backend](#nodejs-backend-pattern) | Node.js | identity, config | gRPC services with `pnpm deploy` |
| [SvelteKit Frontend](#sveltekit-frontend-pattern) | SvelteKit | ui | The web app: `adapter-node` build + `pnpm deploy --prod` |
| [Python](#python-pattern) | Python | indicators, ingest, analysis, agent | gRPC services with `uv` |
| [Go](#go-pattern) | Go | trading, portfolio, marketdata, ledger, notify | gRPC services with distroless |
| [Codegen](#codegen-container) | Multi-lang | `Dockerfile.codegen` | Proto stub generation (buf + all language plugins) |
| [E2E Tests](#e2e-test-container) | Node.js | `Dockerfile.e2e` | Playwright E2E suite with baked Chromium |

---

## Node.js Backend Pattern

**Services:** xstockstrat-identity, xstockstrat-notify, xstockstrat-config

**Characteristics:**
- Multi-stage: `base` → `builder` → `runner`
- Uses `pnpm deploy --prod` to strip dev dependencies
- `--frozen-lockfile` for reproducibility in Docker
- Compact production bundle (only runtime code)

### Template

```dockerfile
FROM node:24-alpine AS base
RUN corepack enable && corepack prepare pnpm@9.15.9 --activate

FROM base AS builder
WORKDIR /workspace

# Copy workspace root manifests and proto stubs BEFORE pnpm install
COPY pnpm-workspace.yaml package.json pnpm-lock.yaml ./
COPY packages/proto/gen/ts/ ./packages/proto/gen/ts/
COPY services/xstockstrat-<service>/package.json ./services/xstockstrat-<service>/
# Install all workspace deps
RUN pnpm install --frozen-lockfile

# Compile proto stubs
RUN pnpm --filter @xstockstrat/proto run build

# Build service
COPY services/xstockstrat-<service>/ ./services/xstockstrat-<service>/
RUN pnpm --filter xstockstrat-<service> run build

# Create self-contained deployment bundle (resolves workspace symlinks)
RUN pnpm deploy --filter xstockstrat-<service> --prod /deploy

FROM node:24-alpine AS runner
WORKDIR /app
ENV NODE_ENV=production
COPY --from=builder /deploy ./
EXPOSE 50XXX
CMD ["node", "dist/index.js"]
```

### Key Points

1. **Shared `base` stage**: Pnpm setup is identical across all backends — DRY principle
2. **Proto stubs before install**: `packages/proto/gen/ts/` must be copied before `pnpm install` so that `tsconfig.json` exists when the `@xstockstrat/proto` prepare script runs (critical — see Gotchas)
3. **`pnpm deploy --prod`**: Creates a minimal production bundle by:
   - Resolving all workspace symlinks
   - Stripping dev dependencies
   - Including only runtime code needed in `/deploy`
4. **`--frozen-lockfile`**: Ensures reproducible builds; `pnpm-lock.yaml` must be committed
5. **Final `runner` stage**: Copies only the `/deploy` output — no build tools or source code in production image

### Size Comparison

```
With dev deps (pnpm install): ~500MB
After pnpm deploy --prod:     ~100MB (80% reduction)
```

---

## SvelteKit Frontend Pattern

**Services:** xstockstrat-ui

**Characteristics:**
- Multi-stage: `base` → `deps` → `builder` → `runner`
- Separates dependency installation from build (layer caching optimization)
- Uses `--filter xstockstrat-ui...` so only the UI and its workspace dependencies are installed
- `@sveltejs/adapter-node` writes a self-contained server to `build/`; `pnpm deploy --prod` gives the runner its production `node_modules`

### Template

The real file is `services/xstockstrat-ui/Dockerfile`:

```dockerfile
ARG UI_THEME=staging

FROM node:24-alpine AS base
RUN corepack enable && corepack prepare pnpm@9.15.9 --activate

FROM base AS deps
WORKDIR /workspace
COPY pnpm-workspace.yaml package.json pnpm-lock.yaml .npmrc ./
COPY packages/proto/gen/ts/ ./packages/proto/gen/ts/
COPY services/xstockstrat-ui/package.json ./services/xstockstrat-ui/
RUN pnpm install --frozen-lockfile --filter xstockstrat-ui...

FROM base AS builder
WORKDIR /workspace
COPY --from=deps /workspace ./
COPY services/xstockstrat-ui/ ./services/xstockstrat-ui/
ARG UI_THEME
RUN pnpm --filter xstockstrat-ui run build
RUN pnpm --filter xstockstrat-ui deploy --prod /runtime

FROM node:24-alpine AS runner
ARG UI_THEME
LABEL io.xstockstrat.ui-theme=$UI_THEME
WORKDIR /app
ENV NODE_ENV=production HOST=0.0.0.0 PORT=3000 SHUTDOWN_TIMEOUT=8 BODY_SIZE_LIMIT=4M
COPY --from=builder /runtime/node_modules ./node_modules
COPY --from=builder /runtime/package.json ./package.json
COPY --from=builder /workspace/services/xstockstrat-ui/build ./build
USER node
EXPOSE 3000
CMD ["node", "build"]
```

### Key Points

1. **Shared `base` stage**: Reduces redundant pnpm setup (and carries the npm retry settings — see npm Network Resilience)
2. **Proto stubs early**: Copied in `deps` stage before any pnpm install; the build bundles the proto package's TypeScript sources through the `@xstockstrat/proto` alias in `vite.config.ts`
3. **`--filter xstockstrat-ui...`**: Installs the UI and the workspace packages it depends on, not the whole workspace
4. **Workspace structure preserved in builder**: `COPY --from=deps /workspace ./` copies the full workspace including the root `node_modules/.pnpm/` virtual store AND the service's own `node_modules/`, where pnpm places its binaries (`vite`, `svelte-kit`)
5. **`pnpm --filter xstockstrat-ui run build`**: Runs `vite build`, then `src/styles/themes/checkThemeBundle.cjs` — a theme mismatch fails the image build
6. **Build output**: `adapter-node` writes `/workspace/services/xstockstrat-ui/build/`; the runner copies it to `/app/build` and starts it with `node build`
7. **Runtime dependencies stay external**: the server bundle does not inline its dependencies, so `pnpm --filter xstockstrat-ui deploy --prod /runtime` ships them, and only them
8. **Runner environment**: `NODE_ENV=production` also makes the session cookies `Secure`; `HOST`/`PORT` bind the adapter's server; `SHUTDOWN_TIMEOUT` stays under the orchestrator's stop grace (an alert stream is open on every page); `BODY_SIZE_LIMIT` is above the largest Connect request. No `ORIGIN` is set: nothing reads the adapter's origin — the origin checks use `APP_URL`
9. **Non-root**: the runner runs as `node`
10. **Build-time UI theme (features 307 and 391)**: a global `ARG UI_THEME=staging` is re-declared in `builder` (consumed by `vite build`) and `runner`, which sets `LABEL io.xstockstrat.ui-theme=$UI_THEME`. The image is themed for one environment; deploy paths refuse a mismatched label (`scripts/ui-theme-label.sh`).

---

## Python Pattern

**Services:** xstockstrat-indicators, xstockstrat-ingest, xstockstrat-analysis, xstockstrat-agent

**Characteristics:**
- Single-stage Dockerfile (no builder needed — Python doesn't require separate build phase)
- Uses `uv` (Astral's fast Python package manager) for dependency resolution
- `--frozen` lock flag ensures reproducible builds
- `--no-dev` strips dev dependencies in production
- Proto stubs installed as editable packages with namespace package symlink

### Template

```dockerfile
FROM python:3.13-slim
COPY --from=ghcr.io/astral-sh/uv:latest /uv /usr/local/bin/uv

WORKDIR /app
COPY services/xstockstrat-<service>/pyproject.toml services/xstockstrat-<service>/uv.lock ./
RUN uv sync --frozen --no-dev

COPY packages/proto/gen/python /proto/gen/python
RUN uv pip install -e /proto/gen/python

# Expose gen/ as a Python namespace package so "from gen.xxx.v1 import" works
RUN ln -s /proto/gen/python /app/gen

COPY services/xstockstrat-<service>/ .
EXPOSE 50XXX
ENV PATH="/app/.venv/bin:$PATH"
CMD ["python", "-m", "app.main"]
```

### Key Points

1. **`python:3.13-slim`**: Lean base image (no dev tools, no pip)
2. **Copy uv binary**: `COPY --from=ghcr.io/astral-sh/uv:latest` installs uv once at build time
3. **`uv sync --frozen --no-dev`**: Creates `.venv` at `/app/.venv` and installs all `pyproject.toml` deps (including grpcio) from lock file, stripping dev deps
4. **`uv pip install -e /proto/gen/python`**: Installs proto stubs as an editable package into the same `.venv` — no `--system` flag
5. **`ENV PATH="/app/.venv/bin:$PATH"`**: Makes the venv `python` the default so `CMD ["python", ...]` uses the venv that has all deps (see Gotcha below)
6. **Namespace symlink**: `ln -s /proto/gen/python /app/gen` exposes proto stubs to the app
7. **Single stage**: No separate build phase needed — Python is interpreted

### Size Comparison

```
Base python:3.13-slim:       100 MB
After uv sync + proto:       250-300 MB (small deps)
Production image:            ~300 MB
```

---

## Go Pattern

**Services:** xstockstrat-trading, xstockstrat-portfolio, xstockstrat-marketdata, xstockstrat-ledger, xstockstrat-notify

**Characteristics:**
- Multi-stage: `builder` (golang:1.27-alpine) → `final` (gcr.io/distroless/static-debian12)
- Static binary compilation (`CGO_ENABLED=0`) for portability
- Distroless final image (no shell, no package manager, no libc)
- Minimal attack surface and image size
- Optimized linker flags (`-s -w` strip debug symbols and DWARF)

### Template

```dockerfile
FROM golang:1.27-alpine AS builder
WORKDIR /app
COPY packages/proto/ ../../packages/proto/
COPY services/xstockstrat-<service>/go.mod services/xstockstrat-<service>/go.sum ./
RUN go mod download
COPY services/xstockstrat-<service>/ .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o service ./cmd/server

FROM gcr.io/distroless/static-debian12
WORKDIR /app
COPY --from=builder /app/service .
EXPOSE 50XXX
ENTRYPOINT ["/app/service"]
```

### Key Points

1. **`golang:1.27-alpine`**: Lean build base (no unnecessary tools)
2. **Copy proto/ before go.mod**: Proto stubs must be available for `go mod download` (they're referenced in `go.mod` via `require`)
3. **`go mod download`**: Pre-download dependencies (layer caching) before copying source
4. **`CGO_ENABLED=0 GOOS=linux`**: Static binary, no C dependencies, Linux target
5. **`-ldflags="-s -w"`**: Strip debug/DWARF info to reduce binary size (~40% reduction)
6. **Distroless final stage**: `gcr.io/distroless/static-debian12` has only libc and CA certs, no shell or package manager
7. **No source in final image**: Binary only — no source code, build tools, or dependency trees

### Size Comparison

```
golang:1.27-alpine builder:  300 MB
Compiled binary:             15-30 MB (depending on codebase)
distroless base:             ~5 MB
Final image:                 ~30-40 MB (95% reduction from builder)
```

---

## Critical Gotcha: Proto Stubs Timing

**Problem:** If `packages/proto/gen/ts/` is not copied before `pnpm install`, the `@xstockstrat/proto` prepare script fails because `tsconfig.json` doesn't exist yet.

**Error:**
```
packages/proto/gen/ts prepare$ tsc
tsc: Failed (exit code 1)
```

**Solution:** Always copy the full `packages/proto/gen/ts/` directory (not just `package.json`) **before** running `pnpm install`:

```dockerfile
# ✅ CORRECT
COPY packages/proto/gen/ts/ ./packages/proto/gen/ts/
RUN pnpm install --frozen-lockfile

# ❌ WRONG (tsconfig.json doesn't exist yet)
COPY packages/proto/gen/ts/package.json ./packages/proto/gen/ts/
RUN pnpm install --frozen-lockfile
COPY packages/proto/gen/ts/ ./packages/proto/gen/ts/  # Too late!
```

---

## Critical Gotcha: Python uv Venv vs System Python

**Problem:** `uv sync` always creates a `.venv` virtual environment at the working directory. `UV_SYSTEM_PYTHON=1` only affects `uv pip` commands — it has no effect on `uv sync`. Without activating the venv, `CMD ["python", ...]` resolves to the bare system Python, which has none of the installed packages.

**Error:**
```
ModuleNotFoundError: No module named 'grpc'
```
(or any other package from `pyproject.toml`)

**Solution:** Do **not** set `UV_SYSTEM_PYTHON=1`. Install the proto stub into the venv (no `--system`), and add `ENV PATH` to activate the venv before CMD:

```dockerfile
# ✅ CORRECT — proto lands in .venv, CMD uses venv python
RUN uv sync --frozen --no-dev
RUN uv pip install -e /proto/gen/python
ENV PATH="/app/.venv/bin:$PATH"
CMD ["python", "-m", "app.main"]

# ❌ WRONG — uv sync ignores UV_SYSTEM_PYTHON; CMD uses system python (no packages)
ENV UV_SYSTEM_PYTHON=1
RUN uv sync --frozen --no-dev
RUN uv pip install --system -e /proto/gen/python
CMD ["python", "-m", "app.main"]
```

---

## Dependency Installation Flags & Strategies

| Tool | Flag/Strategy | Pattern | Reason |
|---|---|---|---|
| **pnpm** | `--frozen-lockfile` | Node.js Backend, Frontend | Ensures reproducible builds; `pnpm-lock.yaml` must be valid and committed |
| **pnpm** | `--filter <service>...` | SvelteKit Frontend only | Installs only the service and its workspace dependencies (faster); node services need full workspace |
| **pnpm** | `--no-frozen-lockfile` | ❌ (deprecated) | Allows mutations; unsafe in Docker |
| **uv** | `--frozen` | Python | Ensures reproducible builds; `uv.lock` must be valid and committed |
| **uv** | `--no-dev` | Python | Strips dev dependencies (smaller production image) |
| **go mod** | `download` | Go | Pre-downloads deps (layer caching); run before copying source |

**Lock File Discipline:**
- **pnpm**: After any `package.json` change, run `pnpm install && pnpm lock` and commit `pnpm-lock.yaml`
- **uv**: After any `pyproject.toml` change, run `uv lock` in the service directory and commit `uv.lock`
- **go**: After any `go.mod` change, run `go mod tidy && go mod vendor` and commit `go.sum`
- CI enforces: `pnpm lock --check`, `uv lock --check`, `go mod tidy --check`

---

## npm Network Resilience (Node.js Only)

When Docker builds encounter npm registry timeouts or network instability, configure the npm client in the base stage to retry failed requests with longer timeouts:

```dockerfile
FROM node:24-alpine AS base
RUN corepack enable && corepack prepare pnpm@9.15.9 --activate
# Configure npm to retry failed requests and use longer timeouts
RUN npm config set fetch-timeout 120000 && \
    npm config set fetch-retry-mintimeout 20000 && \
    npm config set fetch-retry-maxtimeout 120000 && \
    npm config set fetch-retries 5
```

**Configuration breakdown:**
- `fetch-timeout`: 120 seconds (default) — time to wait for a single request
- `fetch-retry-mintimeout`: 20 seconds — minimum delay between retries
- `fetch-retry-maxtimeout`: 120 seconds — maximum delay between retries (exponential backoff capped here)
- `fetch-retries`: 5 — number of retry attempts before giving up

This is especially important in Docker environments where:
- Container networking may have latency to external registries
- npm registry may be temporarily slow or rate-limiting
- Network proxies may introduce additional delays

All Node.js backend and frontend services in the platform already include this configuration in their base stages.

---

## When Adding a New Service

### Node.js Backend (gRPC)
Use the **Node.js Backend Pattern**:
1. Create `services/xstockstrat-<service>/Dockerfile` from the template above
2. Replace `xstockstrat-<service>` placeholder
3. Update EXPOSE port (gRPC 50XXX)
4. Ensure `pnpm-lock.yaml` is committed (enforced by CI)
5. Reference `docs/patterns/docker-build.md` in service CLAUDE.md

### SvelteKit Frontend
There is one frontend, `xstockstrat-ui`; a new segment is a directory of routes in it, not a new image.
If a second SvelteKit service is ever added, start from the **SvelteKit Frontend Pattern**:
1. Create `services/xstockstrat-<service>/Dockerfile` from `services/xstockstrat-ui/Dockerfile`
2. Replace `xstockstrat-ui` in the `deps`, `builder` and `runner` stages
3. Set `PORT` and EXPOSE to the service's port
4. Ensure `pnpm-lock.yaml` is committed (enforced by CI)
5. Reference `docs/patterns/docker-build.md` in service CLAUDE.md

### Python Backend (gRPC)
Use the **Python Pattern**:
1. Create `services/xstockstrat-<service>/Dockerfile` from the template above
2. Replace `xstockstrat-<service>` placeholder
3. Update EXPOSE port (gRPC 50XXX)
4. Ensure `uv.lock` is committed (enforced by `uv lock --check` in CI)
5. Reference `docs/patterns/docker-build.md` in service CLAUDE.md

### Go Backend (gRPC)
Use the **Go Pattern**:
1. Create `services/xstockstrat-<service>/Dockerfile` from the template above
2. Replace `xstockstrat-<service>` placeholder
3. Update EXPOSE port (gRPC 50XXX)
4. Verify `go.mod` and `go.sum` are committed
5. Ensure `./cmd/server` is the binary entry point (or adjust the build path)
6. Reference `docs/patterns/docker-build.md` in service CLAUDE.md

---

## Digital Ocean Compatibility

Both patterns work in Digital Ocean App Platform:
- DO reads the Dockerfile path from `.do/app.yaml` and `.do/app.dev.yaml`
- DO builds images using the exact Dockerfiles in the repository
- No local-only patterns (all COPY paths are repo-relative)

Verify your DO app specs include correct Dockerfile paths:
```yaml
services:
  - name: xstockstrat-ledger
    dockerfile_path: services/xstockstrat-ledger/Dockerfile
    github:
      repo: your-github-url
      branch: main
```

---

## Service CLAUDE.md References

Each service's CLAUDE.md should include a "Docker Build Pattern" section referencing this doc:

```
## Docker Build Pattern
[Node.js Backend|SvelteKit Frontend|Python|Go] pattern — see `docs/patterns/docker-build.md` for [relevant context].
```

Examples:
- **identity** (Node.js): "Backend pattern — see `docs/patterns/docker-build.md` for the base stage, proto stub timing, and `pnpm deploy` approach."
- **ui** (SvelteKit): "Frontend pattern — see `docs/patterns/docker-build.md` for the base + deps + builder + runner stages, `--filter` usage, and the `adapter-node` build with `pnpm deploy --prod`."
- **indicators** (Python): "Python pattern — see `docs/patterns/docker-build.md` for single-stage `uv` builds and proto namespace package setup."
- **trading** (Go): "Go pattern — see `docs/patterns/docker-build.md` for multi-stage builder, static binary compilation, and distroless final images."

---

## References & Prerequisites

### Root Governance
- **Language versions**: `CLAUDE.md` § Language Versions & Tooling — pinned versions and when to bump them

### Proto Stubs
- **Generation**: Always run `./scripts/buf-gen.sh` after `.proto` changes to ensure all `packages/proto/gen/{ts,python,go}/` are up-to-date before building Docker images
- **Timing**: Proto stubs must be copied **before** any package manager install (`pnpm install`, `uv sync`, `go mod download`) — see Critical Gotcha

### Lock Files
- **pnpm-lock.yaml**: Must be committed after any `package.json` change; CI enforces via `pnpm lock --check`
- **uv.lock**: Must be committed after any `pyproject.toml` change (per-service); CI enforces via `uv lock --check`
- **go.sum**: Auto-generated by `go mod download`; commit whenever `go.mod` changes

### Docker Image Registries
- **Node.js base**: `node:24-alpine` (pinned in root CLAUDE.md)
- **Python base**: `python:3.13-slim` (pinned in root CLAUDE.md)
- **Go base**: `golang:1.27-alpine` (pinned in root CLAUDE.md)
- **Go final**: `gcr.io/distroless/static-debian12` (fixed — no version needed, uses latest immutable digest)

### CI & CD
- **Docker builds**: All services build during `docker compose build` and in `git push` to GitHub Actions
- **Digital Ocean**: DO App Platform reads `.do/app.yaml` and `.do/app.dev.yaml`, builds images using the Dockerfiles in the repo
- **Layer caching**: Docker layer cache is effective only when lock files match the build context exactly

---

## Service Readiness and Healthchecks

### The Problem

`condition: service_started` (the docker-compose default) only waits for the container process to start — it does not wait for the service to bind its TCP port. Services that call `WatchConfig()` or `LedgerWrite()` at startup can hit connection-refused errors during the race window between container start and port binding.

The fix is two-layered:
- **Local dev** (`docker-compose.yml`): proper `healthcheck` blocks + `condition: service_healthy`
- **DO App Platform** (`.do/app.yaml`, `.do/app.dev.yaml`): `WAIT_FOR` env var read by `scripts/docker-entrypoint.sh` at container startup (DO has no `depends_on`)

### `scripts/wait-for-deps.sh`

Standalone TCP probe script. Bash 3.2-compatible (macOS + Linux).

```bash
# Usage
./scripts/wait-for-deps.sh HOST:PORT [HOST:PORT ...] [-- COMMAND [ARGS...]]

# Examples
./scripts/wait-for-deps.sh xstockstrat-config:50060
./scripts/wait-for-deps.sh localhost:50060 localhost:50057 -- echo "both ready"

# Env vars
WAIT_TIMEOUT=60    # seconds before giving up per endpoint (default 60)
WAIT_INTERVAL=2    # seconds between retries (default 2)
WAIT_FOR="localhost:50060 localhost:50057"  # alternative to positional args
```

Probe strategy by environment:
| Image | Tool | Notes |
|---|---|---|
| Alpine (Node.js) | `nc -z` | Busybox nc — supports `-z` |
| Debian slim (Python) | bash `/dev/tcp` | No `nc` in base image |
| macOS host | `nc -z` | BSD nc — supports `-z` |
| Distroless (Go) | `/app/service healthcheck` | No shell or nc; the binary itself calls `grpc.health.v1/Check` on its own port over mTLS (`internal/mtls.Probe`) |

### `scripts/docker-entrypoint.sh`

Generic container entrypoint used by all Node.js and Python services. Reads `WAIT_FOR` (space-separated `HOST:PORT` list), probes all endpoints, then `exec`s the CMD.

```sh
# Set WAIT_FOR in docker-compose.yml or the DO app spec per service:
WAIT_FOR: "xstockstrat-config:50060 xstockstrat-ledger:50057"
```

When `WAIT_FOR` is unset or empty, it skips probing and starts immediately. This makes it safe to use as a universal entrypoint — services that have no deps to probe behave identically to before.

### Docker Compose Healthcheck Patterns

**Node.js / Alpine** — busybox `nc -z`:
```yaml
    healthcheck:
      <<: *hc-defaults
      test: ["CMD", "nc", "-z", "localhost", "50058"]
```

**Python / Debian slim** — bash `/dev/tcp` (no `nc` in base image):
```yaml
    healthcheck:
      <<: *hc-defaults
      test: ["CMD", "bash", "-c", "echo > /dev/tcp/localhost/50054"]
```

**Go / distroless** — no shell, so the binary probes itself: `service healthcheck` calls `grpc.health.v1/Check` on `127.0.0.1:$GRPC_PORT`, presenting its own mTLS leaf and pinning its own SAN. The health service is registered only once config, DB and broker init have finished, so SERVING means ready. `deploy/homelab/compose.yml` uses it (the gate's `up --wait` rollback needs every service health-checked); local `docker-compose.yml` uses it for the ledger only — trading, portfolio and marketdata have no local healthcheck and rely on upstream `service_healthy` deps instead:
```yaml
    healthcheck:
      test: ["CMD", "/app/service", "healthcheck"]
```

The shared timing anchor in `docker-compose.yml`:
```yaml
x-hc-defaults: &hc-defaults
  interval: 5s
  timeout: 3s
  retries: 12      # up to 60s total before marking unhealthy
  start_period: 5s
```

### `depends_on` Condition Summary

| Service | Has healthcheck | Upstream deps use `service_healthy` |
|---|---|---|
| `xstockstrat-config` | ✅ (Node.js, port 50060) | timescaledb |
| `xstockstrat-ledger` | ✅ (Go, `/app/service healthcheck`, port 50057) | config |
| `xstockstrat-identity` | ✅ (Node.js, port 50058) | config, ledger |
| `xstockstrat-notify` | ✅ (Go, `/app/service healthcheck`, port 50059) | config, ledger |
| `xstockstrat-indicators` | ✅ (Python, port 50054) | config, ledger |
| `xstockstrat-ingest` | ✅ (Python, port 50055) | config, ledger, identity |
| `xstockstrat-analysis` | ✅ (Python, port 50056) | config, ledger, indicators |
| `xstockstrat-agent` | ✅ (Python, port 9000) | config, identity, ingest, notify, analysis |
| `xstockstrat-marketdata` | ❌ locally (✅ `/app/service healthcheck` in `deploy/homelab/compose.yml`) | config, ledger, notify via `service_healthy` |
| `xstockstrat-portfolio` | ❌ locally (✅ `/app/service healthcheck` in `deploy/homelab/compose.yml`) | config, ledger via `service_healthy` |
| `xstockstrat-trading` | ❌ locally (✅ `/app/service healthcheck` in `deploy/homelab/compose.yml`) | config, ledger, notify, indicators via `service_healthy` |

### Which Deps Belong in `WAIT_FOR`

**Rule: only probe services the container calls synchronously during `main()` init — not services it calls reactively during normal operation.**

| Startup-time dep (probe it) | Why |
|---|---|
| `xstockstrat-config:50060` | Every service opens a `WatchConfig` gRPC stream before its own server starts. Connection-refused here aborts startup. |
| `xstockstrat-ledger:50057` | Most services write a startup lifecycle event (`service.started`) early in `main()`. |
| `xstockstrat-identity:50058` | Services that validate inbound tokens at init (e.g. ingest webhook auth wiring). |
| `xstockstrat-indicators:50054` | analysis calls `ComputeIndicator` immediately when a backtest is triggered, making indicators a hard dependency of analysis's serving path — but since analysis doesn't call it in `main()` init, this is borderline. It's included to avoid cascading restarts during fresh-stack startup. |

| Operational dep (do NOT probe) | Why |
|---|---|
| `xstockstrat-notify:50059` | Alerts are emitted reactively (sandbox breach, backfill failure, etc.), never in `main()` init. A transient notify failure should produce a logged error, not block startup. |
| `xstockstrat-marketdata:50053` | Queried on-demand; never called at init. |
| `xstockstrat-ingest:50055` | Same — signal queries happen per-request. |

**Decision rationale (2026-05-28):** Probing operational deps at startup would make boot order stricter than the application actually requires, increase cold-start time, and create cascading failures (if notify is slow, everything that lists it in WAIT_FOR stalls). The correct failure mode for a missing operational dep is a per-call error with application-level retry, not a startup timeout.

If a new service's `main()` calls an endpoint before returning (e.g. a one-time seed fetch, a schema sync, a token pre-warm), add that endpoint to `WAIT_FOR`. If the call only happens after the service is serving RPCs, leave it out.


### Adding a New Service

1. **Node.js / Python**: Add the entrypoint lines to the Dockerfile's final stage (after copying service files):
   ```dockerfile
   COPY scripts/wait-for-deps.sh /usr/local/bin/wait-for-deps.sh
   COPY scripts/docker-entrypoint.sh /docker-entrypoint.sh
   RUN chmod +x /usr/local/bin/wait-for-deps.sh /docker-entrypoint.sh
   ENTRYPOINT ["/docker-entrypoint.sh"]
   CMD ["<your start command>"]
   ```
2. **docker-compose.yml**: Add `healthcheck` block (using the appropriate probe method for the language), add `WAIT_FOR` env var with only startup-time deps (see table above), and upgrade `depends_on` conditions to `service_healthy`.
3. **`.do/app.dev.yaml` / `.do/app.yaml`**: Add a `WAIT_FOR` entry to the service's `envs:` list using `${svc.PRIVATE_DOMAIN}:PORT` syntax.

---

## Codegen Container

**File:** `Dockerfile.codegen` (repo root)

Proto-generation toolchain — installs buf + all language plugins (Go, Python, TypeScript) and runs
`scripts/buf-gen.sh`. Used by `scripts/localenv-setup.py` so proto stubs can be generated without
Go/Python/Node installed on the host. See `docs/runbooks/codegen-toolchain-host-setup.md` for
manual alternatives. NOT part of `docker-compose.yml`.

---

## E2E Test Container

**File:** `Dockerfile.e2e` (repo root)

Hermetic Playwright E2E test environment — bakes Chromium, the SvelteKit build, all `node_modules`,
and the in-process mock gRPC backend into a single image. No real backend services, database, or
browser install required on the host or CI runner.

**Characteristics:**
- Multi-stage: `base` (Debian bookworm-slim) → `deps` (pnpm install + Playwright Chromium) → `builder` (`pnpm --filter xstockstrat-ui run build`) → `runner` (system libs + everything needed to execute tests)
- `node:24-bookworm-slim` base — Debian, not Alpine — because Playwright's Chromium requires glibc and X11 system libraries
- Chromium + system dependencies installed in `deps` stage so the layer is cached when `package.json` is unchanged
- The image is built once and holds the built server: `E2E_PREBUILT=1` makes the Playwright `webServer` run `pnpm start` (`node build`) instead of building again
- `ARG UI_THEME=staging` selects the build theme, as in the service image, and is exported as `ENV UI_THEME` so the palette and theme specs assert against the theme the image was built with
- The `runner` installs the `openssl` CLI: `e2e/helpers/devCerts.ts` mints the mutual-TLS dev certificates when `playwright.config.ts` loads
- `ENTRYPOINT ["pnpm", "test:e2e"]` — pass Playwright args (e.g. `--shard=1/2`, `--grep "auth"`) directly as `docker run` arguments

### Usage

**Local:**
```bash
# Full suite
python3 scripts/run-e2e.py

# Sharded
python3 scripts/run-e2e.py --shard=1/2

# Filter by test name
python3 scripts/run-e2e.py --grep "auth"

# Force clean rebuild
python3 scripts/run-e2e.py --no-cache
```

The wrapper script (`scripts/run-e2e.py`) builds the image, runs the tests, extracts the Playwright
HTML report to `services/xstockstrat-ui/playwright-report/`, and cleans up the container. It follows
the same egress-proxy CA passthrough pattern as `scripts/localenv-setup.py`.

**CI (`.github/workflows/ci.yml`):**
The `e2e-build` job builds the Docker image once (with GitHub Actions layer cache) and uploads it as an
artifact; `frontend-e2e` loads it, runs 2 shards in parallel, extracts the Playwright report via
`docker cp`, and uploads it. `frontend-e2e-production` builds the same file with `UI_THEME=production`
and runs `e2e/palette.spec.ts` and `e2e/theme.spec.ts`. The app is built inside the image — no job
builds it on the runner.

### Key Points

- **No Docker Compose** — the mock gRPC backend is an in-process Node.js `http2` server started by
  Playwright's `globalSetup`, not a container. The E2E container is fully self-contained.
- **Layer caching** — the expensive layers (Chromium install, `pnpm install`, the app build) are
  separate stages, so a code-only change rebuilds only the `builder` and `runner` stages.
- **Report extraction** — Playwright writes its HTML report inside the container; `docker cp` or a
  bind-mount extracts it after the run.
- **Version pins** — Node, pnpm, and Playwright versions are pinned in the Dockerfile via the base
  image tag, `corepack prepare`, and the lockfile respectively. Bump them per the root CLAUDE.md
  §Version Bump Workflow.
