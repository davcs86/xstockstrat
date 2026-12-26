# Getting Started

Two tracks depending on your background:

- **[Track A — Quick Start](#track-a--quick-start)**: you know gRPC, protobuf, and monorepos. Get to a running local env in ~10 minutes.
- **[Track B — Deep Dive](#track-b--deep-dive)**: new to the stack or the architecture. Read this before Track A.

Both tracks end in the same place: all 13 services running locally via Docker Compose.

---

## Prerequisites

**Required to run the stack:**

| Tool | macOS (Homebrew) | Other |
|---|---|---|
| Git | pre-installed | https://git-scm.com |
| Docker with Compose v2 | `brew install --cask docker` | https://docs.docker.com/get-docker/ |

**Required to run tests and linters locally** (skip if you only need services running):

| Tool | Version | macOS (Homebrew) | Other |
|---|---|---|---|
| Go | 1.25 | `brew install go` | https://go.dev/dl/ |
| golangci-lint | v2.5.0 | `brew install golangci-lint` | `go install github.com/golangci/golangci-lint/cmd/golangci-lint@v2.5.0` |
| Python | 3.12 | `brew install python@3.12` | https://www.python.org/downloads/ |
| Node.js | 22 | `brew install node@22` | https://nodejs.org/ |
| pnpm | 9.15.0 | `brew install pnpm` | `npm install -g pnpm@9.15.0` |

`buf`, `migrate`, and `psql` are never required on the host — they run inside Docker containers.

---

## Track A — Quick Start

### Step 1 — Clone

```bash
git clone https://github.com/<your-org>/xstockstrat.git
cd xstockstrat
```

### Step 2 — Environment file (Interactive Setup)

**Three-file convention** — local dev uses three env files with different scopes:

| File | Committed? | Scope | Purpose |
|---|---|---|---|
| `.env` | **No** (secrets) | compose interpolation | Secrets and credential-linked vars: `POSTGRES_PASSWORD`, `ALPACA_*`, `JWT_SECRET`, `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS` |
| `.env.local` | Yes | all 13 containers | Structural non-secrets: `APPLICATION_ENV`, `NODE_ENV` |
| `.env.fe.local` | Yes | the `xstockstrat-ui` container only | Frontend-only non-secrets: `APP_URL` |

You only need to create and configure `.env`. The other two files are pre-populated and committed.

#### Automatic Interactive Setup

Run the interactive setup script, which will guide you through filling in each value:

```bash
python3 scripts/setup-env.py
```

The script will prompt you for:

| Variable | Notes |
|---|---|
| `POSTGRES_PASSWORD` | Suggested default: `devpassword` for local dev |
| `SEED_USER_ID` | Owner assigned to pre-existing strategies at migration time; the default is safe for a fresh DB |
| `JWT_SECRET` | Auto-generated securely or manually provided |
| `CONFIG_SECRETS_ENCRYPTION_KEY`, `BROKER_ACCOUNTS_ENCRYPTION_KEY` | Not prompted — generated (`openssl rand -hex 32`); a valid key already in `.env` is kept |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Optional; for OpenTelemetry / Grafana Cloud observability |
| `OTEL_EXPORTER_OTLP_HEADERS` | Optional; for OpenTelemetry / Grafana Cloud observability |

#### Manual Setup

If you prefer to configure `.env` manually:

```bash
cp .env.example .env
# Edit .env with your favorite editor
nano .env    # or vim, VS Code, etc.
```

For Alpaca API key details, see [`setup/alpaca.md`](alpaca.md).
For OpenTelemetry setup, see [`setup/grafana-cloud.md`](grafana-cloud.md).

### Step 3 — Bootstrap

```bash
python3 scripts/bootstrap.py
```

This script:
1. **Creates `.env` file** (if it doesn't exist) — calls `setup-env.py` interactively to collect secrets
2. Verifies Docker is installed and the daemon is running (exits on failure)
3. Generates proto stubs inside Docker via `localenv-setup.py` — skipped if stubs already exist
4. **If pnpm is installed:** installs Node.js dependencies for the Node.js services and the SvelteKit UI
5. **If python3 is installed:** installs Python dependencies for the `indicators` and `analysis` services

Steps 4 and 5 are optional — services run fine via Docker without them. Install the language toolchains and re-run `bootstrap.py` any time you want to enable local test and lint runs.

**Skip the interactive setup:** if `.env` already exists, bootstrap skips step 1. To reconfigure: `rm .env && python3 scripts/bootstrap.py`

### Step 4 — Start all services

```bash
docker compose up -d
```

On first run this builds all 13 service images plus the `db-migrator` image, which takes a few minutes. Docker Compose starts TimescaleDB first, runs `db-migrator` to apply all pending migrations, then starts all 13 application services.

### Step 5 — Verify

Check that the core services are up:

```bash
docker compose ps
```

All services should show `Up` or `healthy`. To spot-check specific services:

```bash
# Config service (must start first; all others depend on it)
curl -s http://localhost:8060/health

# Identity service
curl -s http://localhost:8058/health

# Ledger service
curl -s http://localhost:8057/health
```

If a service is not healthy, check its logs:

```bash
docker compose logs xstockstrat-config --tail=50
```

### Step 6 — Run tests and linters

Requires the language toolchains from the Prerequisites table. If `bootstrap.py` skipped the dep installs because the tools were absent at that time, install them and re-run `bootstrap.py` before proceeding.

#### Go (trading, portfolio, marketdata, ledger, identity, notify, ingest)

CI always uses `GOWORK=off` — match this locally:

```bash
cd services/xstockstrat-trading    && GOWORK=off go test -race ./...
cd services/xstockstrat-portfolio  && GOWORK=off go test -race ./...
cd services/xstockstrat-marketdata && GOWORK=off go test -race ./...
cd services/xstockstrat-ledger     && GOWORK=off go test -race ./...
cd services/xstockstrat-identity   && GOWORK=off go test -race ./...
cd services/xstockstrat-ingest     && GOWORK=off go test -race ./...
cd services/xstockstrat-notify     && GOWORK=off go test -race ./...

cd services/xstockstrat-trading    && golangci-lint run
cd services/xstockstrat-portfolio  && golangci-lint run
cd services/xstockstrat-marketdata && golangci-lint run
cd services/xstockstrat-ledger     && golangci-lint run
cd services/xstockstrat-identity   && golangci-lint run
cd services/xstockstrat-ingest     && golangci-lint run
cd services/xstockstrat-notify     && golangci-lint run
```

#### Python (indicators, analysis)

```bash
cd services/xstockstrat-indicators && pytest --cov && ruff check . && ruff format --check .
cd services/xstockstrat-analysis   && pytest --cov && ruff check . && ruff format --check .
```

#### Node.js (config)

```bash
cd services/xstockstrat-config   && pnpm run lint && pnpm run test:coverage
```

#### SvelteKit frontend — lint + E2E (xstockstrat-ui)

E2E tests build the app and run it against an in-process mock gRPC backend, so no service needs to be running.
Stop a running `xstockstrat-ui` container first: outside CI, Playwright reuses whatever already answers on port 3000.

```bash
cd services/xstockstrat-ui && pnpm run lint && pnpm test:e2e
```

### Step 7 — Next steps

- Read [CLAUDE.md](../../CLAUDE.md) for the full architecture reference (service registry, proto governance, CI/CD, branch strategy).
- To start feature work: run `/sdd-story <slug>` in Claude Code, or read [`docs/runbooks/feature-workflow.md`](../runbooks/feature-workflow.md) for the manual path.
- To fix a bug: run `/sdd-triage <issue-number>` or read [`docs/runbooks/bug-triage.md`](../runbooks/bug-triage.md).

---

## Track B — Deep Dive

### Architecture Overview

**xstockstrat** (Cross Stock Strategies) is a stock strategy platform with real-time data ingestion, indicator computation, backtesting, order execution, and a live trading UI. The backend is 10 gRPC services; the frontend is one SvelteKit app.

**This repo is the Spine.** It owns:

- `packages/proto/` — all `.proto` files and generated stubs (Go, Python, TypeScript)
- `docs/` — runbooks, setup guides, and this roadmap
- `scripts/` — bootstrap, codegen, and migration helpers
- `services/xstockstrat-<name>/` — each service as a sibling directory under `services/`

### Why Proto-First?

All inter-service contracts are defined in `.proto` files before any service code is written. This means:

1. Services cannot diverge on message shapes — the generated stubs are the contract.
2. Breaking changes (field removal, type change, service rename) require a PR to *this repo* with deprecation notice and migration notes — not a silent service-level change.
3. `buf lint` and `buf breaking` run on every PR. The CI `proto-freshness` job regenerates stubs and fails if committed stubs differ from what `buf generate` produces.

If you change a `.proto` file locally, always run `./scripts/buf-gen.sh` before committing.

### Why gRPC + Connect-RPC?

Services expose **two ports each**: a gRPC port (50051–50060) and an HTTP Connect-RPC port (8051–8060).

- **gRPC** (50XXX): used for internal service-to-service calls over HTTP/2. High throughput, binary encoding.
- **Connect-RPC** (80XX): used by browser clients (the UI) and n8n webhooks. Works over plain HTTP/1.1 with JSON, so no special proxy is needed.

Both ports speak the same proto-defined contracts. The Connect-RPC handler is thin wrapper around the same gRPC implementation.

### The Config Service is a Hard Dependency

`xstockstrat-config` (gRPC 50060 / HTTP 8060) streams live configuration to all other services via the `WatchConfig` RPC. **Every service blocks on this stream at startup** — they won't accept traffic until they receive their initial config snapshot.

In Docker Compose, `depends_on` enforces startup order. If the config service crashes, all services that depend on it will stop processing requests. Always check config service logs first when services appear unresponsive.

### Service Dependency Graph

```
xstockstrat-ui (UI, port 3000 — trader/insights/config-ui segments)
  ├── xstockstrat-trading (gRPC 50051)
  │     ├── xstockstrat-marketdata (gRPC 50053)
  │     ├── xstockstrat-portfolio (gRPC 50052)
  │     ├── xstockstrat-indicators (gRPC 50054)
  │     └── xstockstrat-ledger (gRPC 50057)
  └── xstockstrat-analysis (gRPC 50056)
        ├── xstockstrat-marketdata (gRPC 50053)
        ├── xstockstrat-indicators (gRPC 50054)
        └── xstockstrat-ledger (gRPC 50057)

All services → xstockstrat-config (WatchConfig stream, must start first)
All services → xstockstrat-ledger (event writes)
All services → xstockstrat-notify (alert emissions, gRPC 50059)
xstockstrat-ingest → xstockstrat-marketdata (raw data push)
xstockstrat-indicators → xstockstrat-ingest (QuerySignals)
xstockstrat-analysis → xstockstrat-ingest (QuerySignals)
```

Start order in migrations: `config → ledger → identity → marketdata → trading → portfolio → notify → ingest`

### Language Map

| Language | Services | Why |
|---|---|---|
| Go 1.27 | trading, portfolio, marketdata, ledger, identity, notify, ingest | High-throughput order execution and data ingestion; small-footprint event store, auth service and alert delivery |
| Python 3.13 | indicators, analysis | Formula sandboxing, numeric libraries (pandas, numpy) |
| Node.js 24 | config | Event-driven I/O, streaming |
| SvelteKit 3 (Svelte 5) | ui | The web frontend and its BFF (Node.js 24 runtime) |

### SDD Development Workflow

All feature work follows the **Spec-Driven Development (SDD)** loop:

```
/sdd-story <slug>          # Phase 1: generate product spec from a user story
/sdd-review <slug> product-spec   # AI review gate
/sdd-spec <slug>           # Phase 2: generate implementation spec (searches codebase for real file paths)
/sdd-review <slug> impl-spec      # Advisory review
/sdd-execute <slug> next   # Phase 3: execute one step at a time with confirmation gates
/sdd-status                # Check progress any time
```

Each feature lives in `docs/roadmap/features/NNN-<slug>/` with `feature.md`, `product-spec.md`, `implementation-spec.md`, and `context.md`. The `context.md` is an append-only session log — always read it before touching a feature.

For the manual (non-Claude Code) path, read [`docs/runbooks/feature-workflow.md`](../runbooks/feature-workflow.md).

### Key Reference Documents

| Topic | File |
|---|---|
| Full architecture, service registry, CI/CD | [`CLAUDE.md`](../../CLAUDE.md) |
| Runbooks index | [`docs/runbooks/CLAUDE.md`](../runbooks/CLAUDE.md) |
| External service setup (Alpaca, DO, Grafana, n8n) | [`docs/setup/`](.) |
| Implementation roadmap (7 phases) | [`docs/roadmap/implementation-roadmap.md`](../roadmap/implementation-roadmap.md) |
| Proto versioning and breaking changes | [`docs/runbooks/proto-versioning.md`](../runbooks/proto-versioning.md) |
| Config governance | [`CLAUDE.md` §Config Governance](../../CLAUDE.md) |
| Approval flow matrix | [`docs/runbooks/approval-flow.md`](../runbooks/approval-flow.md) |
| Bug triage and severity levels | [`docs/runbooks/bug-triage.md`](../runbooks/bug-triage.md) |

Now run [Track A](#track-a--quick-start) to get your local environment running.

---

## Troubleshooting

### Docker won't start / `docker info` fails
Start Docker Desktop. On Linux: `sudo systemctl start docker`.

### Port already in use
```bash
docker compose ps           # see which containers are running
lsof -i :8060               # find what's using a specific port
docker compose down         # stop all containers cleanly
```

### Proto gen fails (`localenv-setup.py` errors)
```bash
docker image ls | grep codegen      # check if image exists
python3 scripts/localenv-setup.py --no-cache   # force full rebuild
```

If the container exits immediately, check `Dockerfile.codegen` — the buf version pin may need updating.

### `bootstrap.py` exits with an error
The only hard requirement is Docker with its daemon running. Start Docker Desktop and re-run `bootstrap.py`. If Docker is running and it still fails, the error is from `localenv-setup.py` (proto gen) — check the output and see the Proto gen section above.

### Database migration fails
```bash
docker compose logs db-migrator --tail=50   # check migration output
docker compose logs timescaledb --tail=30   # check DB is healthy
docker exec xstockstrat-db pg_isready -U xstockstrat   # manual health check
```

To re-run migrations without restarting everything: `docker compose up db-migrator --wait`

### Service crashes on startup with "config stream unavailable"
The config service must be healthy before other services start. Check it first:
```bash
docker compose logs xstockstrat-config --tail=50
curl -s http://localhost:8060/health
```

### Changes to a `.proto` file are not reflected in services
Re-generate stubs and rebuild:
```bash
./scripts/buf-gen.sh        # regenerate stubs
docker compose build        # rebuild affected service images
docker compose up -d        # restart
```
