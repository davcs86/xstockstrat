---
name: onboard
description: Interactive local-development setup for xstockstrat — prerequisite check, .env creation, Docker-based proto codegen, bootstrap (deps + TimescaleDB + migrations), docker compose up with per-service health checks, and the local test/lint commands for each language. Usage — /onboard. Use this whenever someone is starting on this repo for the first time or on a new machine, or says the local stack won't come up, containers are unhealthy, proto stubs are missing from packages/proto/gen, .env is absent, bootstrap or migrations failed, or asks "how do I run this locally" / "how do I run the tests". Cloud and production setup belongs to digitalocean-setup instead.
argument-hint: (no arguments)
allowed-tools: Read Bash(ls *) Bash(find *) Bash(cat *) Bash(docker *) Bash(openssl *) Bash(command -v *) Bash(python3 scripts/check-prereqs.py) Bash(python3 scripts/setup-env.py) Bash(python3 scripts/localenv-setup.py) Bash(python3 scripts/bootstrap.py) Bash(docker compose *)
effort: medium
---

# /onboard — New Developer Environment Setup

Walk the developer through every setup step, detecting what's already done to avoid repeating work. Never skip a phase — always report status even when a phase is already complete.

## Boot Sequence

Resolve repo root:

```bash
git rev-parse --show-toplevel
```

Store as `REPO_ROOT`. All file checks and script invocations use this absolute path.

---

## Phase 1: Prerequisite Check

Run the prereq check script and show its output verbatim:

```bash
cd "$REPO_ROOT" && python3 scripts/check-prereqs.py
```

The script checks two tiers:

**Hard (exits 1 if missing):** `docker` with daemon running. All services, proto codegen, and migrations run in containers.

**Soft (warns, never blocks):** `go`, `golangci-lint`, `python3`, `node`, `pnpm`. These are only needed for local test and lint runs; their absence does not affect the running stack.

**If the script exits 1:** Docker is missing or not running. Tell the user to install Docker / start Docker Desktop (Linux: `sudo systemctl start docker`) and re-run `/onboard`. Do NOT proceed to Phase 2.

**If the script exits 0 with soft warnings:** note which language toolchains are missing and that local tests/linters for those languages won't work. Proceed to Phase 2.

---

## Phase 2: Environment File Setup

Check whether `.env` exists:

```bash
ls "$REPO_ROOT/.env" 2>/dev/null
```

**If missing:**

1. Show: "`.env` not found. Starting interactive setup..."
2. Explain that the setup script will guide them through configuring:
   - `POSTGRES_PASSWORD` — local database password (default: `devpassword`)
   - `ALPACA_API_KEY` — paper trading key from alpaca.markets (see `docs/setup/alpaca.md`)
   - `ALPACA_API_SECRET` — matching secret
   - `JWT_SECRET` — auto-generated or manually provided
   - `OTEL_EXPORTER_OTLP_ENDPOINT` — optional, Grafana Cloud OTLP gateway URL (see `docs/setup/grafana-cloud.md`)
   - `OTEL_EXPORTER_OTLP_HEADERS` — optional, Grafana Cloud auth header value (see `docs/setup/grafana-cloud.md`)
3. Run the interactive setup:

```bash
cd "$REPO_ROOT" && python3 scripts/setup-env.py
```

4. The script will prompt for each variable with context and helpful links. Passwords are hidden from terminal output.

**If present:** Report "`.env` exists — skipping setup." Do not read or display its contents.

---

## Phase 3: Bootstrap

Summarise what `bootstrap.py` will do:
- If `.env` is missing: run `setup-env.py` interactively to create it (already done if Phase 2 was completed)
- Re-run `check-prereqs.py` (confirms Docker is running)
- If proto stubs are absent in `packages/proto/gen/`, run `localenv-setup.py` automatically to generate them inside a Docker container (takes a few minutes on first run)
- If `pnpm` is installed: install Node.js deps for the Node.js services and the SvelteKit UI (enables local test/lint)
- If `python3` is installed: install Python deps for the `indicators` and `analysis` services (enables local test/lint)

Language dep installs are conditional — bootstrap succeeds without them. TimescaleDB and DB migrations run automatically in Phase 4 via `docker compose`.

Ask the user to confirm before running (proto gen triggers a Docker build if stubs are absent).

On confirmation:

```bash
cd "$REPO_ROOT" && python3 scripts/bootstrap.py
```

If bootstrap exits non-zero, display the last 20 lines of output and suggest:
- Docker not running → start Docker Desktop, re-run `/onboard`
- Proto gen failure → re-run `python3 scripts/localenv-setup.py` manually to see full error output

---

## Phase 4: Services Up + Health Checks

Tell the user you'll now start all services with Docker Compose (14 application services including nginx, plus infrastructure: `timescaledb` and `otel-collector`).

Ask confirmation (this builds Docker images on first run — can take several minutes).

On confirmation:

```bash
cd "$REPO_ROOT" && docker compose up -d
```

After the command returns, check service health:

```bash
docker compose ps
```

Look for services showing `Exit` or `unhealthy` state. If any are unhealthy:
- Show: `docker compose logs <service-name> --tail=30`
- Point to the Troubleshooting section in `docs/setup/getting-started.md`

Spot-check the three most critical services with curl:

```bash
curl -s --max-time 5 http://localhost:8060/health   # config
curl -s --max-time 5 http://localhost:8058/health   # identity
curl -s --max-time 5 http://localhost:8057/health   # ledger
```

Report each as ✓ (200 response) or ✗ (error/timeout). If config is ✗, highlight that all other services depend on it and check its logs first.

---

## Phase 5: Local Tests & Linters

Check which language toolchains are available:

```bash
command -v go && command -v golangci-lint && command -v python3 && command -v node && command -v pnpm
```

For each toolchain that is **present**, show the user the exact commands to run for that language group. Do not execute them (tests can be slow); just display and explain.

**Go** (if `go` and `golangci-lint` are present):
```bash
# Run from each service directory. GOWORK=off is required — matches CI.
cd services/xstockstrat-trading    && GOWORK=off go test -race ./...
cd services/xstockstrat-portfolio  && GOWORK=off go test -race ./...
cd services/xstockstrat-marketdata && GOWORK=off go test -race ./...
cd services/xstockstrat-ledger     && GOWORK=off go test -race ./...
cd services/xstockstrat-ingest     && GOWORK=off go test -race ./...
cd services/xstockstrat-notify     && GOWORK=off go test -race ./...

cd services/xstockstrat-trading    && golangci-lint run
cd services/xstockstrat-portfolio  && golangci-lint run
cd services/xstockstrat-marketdata && golangci-lint run
cd services/xstockstrat-ledger     && golangci-lint run
cd services/xstockstrat-ingest     && golangci-lint run
cd services/xstockstrat-notify     && golangci-lint run
```

**Python** (if `python3` is present):
```bash
cd services/xstockstrat-indicators && pytest --cov && ruff check . && ruff format --check .
cd services/xstockstrat-analysis   && pytest --cov && ruff check . && ruff format --check .
```

**Node.js** (if `pnpm` is present):
```bash
cd services/xstockstrat-config   && pnpm run lint && pnpm run test:coverage
cd services/xstockstrat-config   && pnpm run lint && pnpm run test:coverage
```

**UI lint + E2E** (if `pnpm` is present; the suite builds the app and runs it against an in-process mock backend, so no service needs to be running — stop a running `xstockstrat-ui` container first, Playwright reuses whatever answers on port 3000):
```bash
cd services/xstockstrat-ui && pnpm run lint && pnpm test:e2e
```

For any toolchain that is **absent**, note which services' tests/linters cannot run locally and remind the user to install that toolchain and re-run `python3 scripts/bootstrap.py` to get the deps installed.

---

## Phase 6: Next Steps Routing

All services are running. Ask the user what they want to do next (present numbered options):

1. **Start a new feature** → run `/sdd-story <slug>` (explain: Phase 1 of the SDD loop — generates a product spec)
2. **Fix a reported bug** → run `/sdd-triage <issue-number>` (classifies severity and routes to the correct fix track)
3. **Explore the codebase** → read `CLAUDE.md` for the full architecture reference, then `docs/roadmap/implementation-roadmap.md` to understand what was built and what's pending
4. **Change a config value** → read `docs/runbooks/config-rollout.md` for the safe rollout procedure

Print the exact command or file path for the chosen option. If the user says "all done" or similar, confirm that their environment is set up and wish them well.
