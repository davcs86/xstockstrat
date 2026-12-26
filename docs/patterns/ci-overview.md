# CI/CD Overview

CI runs on every PR targeting `main-dev` or `main` (`.github/workflows/ci.yml`).

No PR skips CI, including the `main-dev` → `main` promotion PR. The `changes` job must stay unguarded:
skipping it skips every downstream job, and `CI Gate` treats skipped as passing, so the required check
would go green without any job having run. The `main-dev` push run is not a substitute — it can still
be queued or in progress when the promotion PR is merged (PR #1448).

A push to a PR cancels that PR's older CI run (`concurrency` in `ci.yml`), so only its newest commit is
tested in full. Runs on `main-dev` and `main` are never cancelled. Keep `CI Gate` on `if: always()`: with
`!cancelled()` a cancelled run would report it as skipped, which a required check counts as passing.

## CI Jobs

| Job | What it checks | Coverage threshold |
|---|---|---|
| `proto-lint` | `buf lint` on `packages/proto/` | — |
| `proto-freshness` | Regenerates stubs, fails on diff with committed stubs | — |
| `buf-push` | Publishes to BSR on push to `main` (production) | — |
| `buf-push-dev` | Publishes to BSR as draft on push to `main-dev` | — |
| `go-lint` (×7) | `golangci-lint` per Go service | — |
| `go-test` (×7) | `go test -race` + coverage (excludes cmd/handler/repository/telemetry/service packages) | 40% |
| `python-lint` (×3) | `ruff check` + `ruff format --check` + `uv lock --check` (lock/pyproject sync, added 2026-07-27) | — |
| `shell-freeze` | Every PR and push, no path filter: `scripts/check-shell-freeze.py` fails on a `*.sh` missing from `scripts/shell-allowlist.txt`, on an `r0` entry no Dockerfile `COPY` line names, and (PRs) on a `legacy` entry the base branch does not have. Pattern → `docs/patterns/script-tooling.md` | — |
| `scripts-python` | `scripts/`: `uv lock --check`, `ruff check` + `ruff format --check` over every Python script, installs postgresql for the `real_pg` tests, and `pytest scripts/tests` (on the `scripts` filter, `ci`). Pattern → `docs/patterns/script-tooling.md` | — |
| `python-test` (×3) | `pytest --cov` | 40% (indicators: 50%) |
| `node-lint` (×2) | `pnpm run lint` (the Node.js config service and the SvelteKit UI, whose lint is `prettier --check src e2e && eslint .`) | — |
| `node-test` (×2) | `pnpm run test:coverage`; a guard step fails the job if a leaf's `test:coverage` stops passing `--check-coverage` to c8. The `xstockstrat-ui` entry first runs `pnpm run typecheck` (`svelte-check`), then its Vitest suite | 40% lines, enforced by `c8 --check-coverage --lines 40` in each leaf's `test:coverage`; the UI's 40% floor is in its `vitest.config.ts` |
| `ledger-db-test` | Applies all migrations to TimescaleDB, runs the ledger's `go test -tags dbtest -p 1` over `internal/repository` and `internal/service` (append and idempotency at pool size 1, pagination, the real NOTIFY trigger and trimmed-row resolve, the golden-transcript replay) | — |
| `identity-db-test` | Applies all migrations to TimescaleDB, runs identity's `go test -tags dbtest -p 1 ./internal/...` (single-use rotation and code redemption, the last-admin guard, link collisions, the golden-transcript replay) | — |
| `ingest-db-test` | Applies all migrations to TimescaleDB, runs ingest's `go test -race -tags dbtest -p 1` over `internal/repository` and `cmd/server` (every statement, boot, reconcile, resume and shutdown, the golden-transcript replay); gated into `ci-gate` | — |
| `notify-db-test` | Runs notify's `go test -tags dbtest ./...` on plain PostgreSQL; each test creates its own database from the service's migrations (repository, workers, shutdown on the running process, the golden-transcript replay) | — |
| `portfolio-db-test` | Applies all migrations to TimescaleDB, runs portfolio Go real-Postgres tests (build tag `dbtest`): `go test -tags dbtest -race ./internal/repository/...` (signal-expiry add path, prune tick, backfill); gated into `ci-gate` | — |
| `marketdata-db-test` | Applies all migrations to TimescaleDB, runs marketdata Go real-Postgres tests (build tag `dbtest`): `go test -tags dbtest -race ./internal/repository/...` (historical-fundamentals transactional replace: pinned deletes, plain inserts, rollback, the audit counts); gated into `ci-gate` | — |
| `trading-db-test` | Applies all migrations to TimescaleDB, runs trading Go real-Postgres tests (build tag `dbtest`): `go test -tags dbtest -race ./internal/repository/...` (bracket-leg activation and its duplicate guard, the adoption candidate query, the `KnownBrokerOrderIDs` and `NetFilledQtyBySymbol` unions, the emit cursor); gated into `ci-gate` | — |
| `e2e-build` | Builds `Dockerfile.e2e` (the SvelteKit build inside) once and uploads the image for the shards | — |
| `frontend-e2e` (×2 shards) | Playwright E2E against the built server (`node build`), Chromium only (projects `chromium`, `no-js`, `chromium-sso`), sharded across 2 runners | — |
| `frontend-e2e-production` | Production-theme Playwright run of `e2e/palette.spec.ts` and `e2e/theme.spec.ts` (image built with `UI_THEME=production`) (on the `ui-theme` filter, `ci`) | — |
| `ui-prod-image-build` | Builds the production UI image without pushing, asserts its `io.xstockstrat.ui-theme` label is `production`, and re-runs `checkThemeBundle.cjs` on the CSS extracted from the image's `/app/build/client/_app/immutable/assets` (on the `ui-theme` filter, `ci`) | — |
| `homelab-render` | `scripts/tests/test_homelab_release_env.py` (pytest; also part of `scripts-python`): builds staging/production release `.env` files with the real scripts and checks the rendered `deploy/homelab/compose.yml` with `render-assert.jq` (on `deploy/homelab/**`, `scripts/homelab-*`, its test file, `gen-dev-certs.sh`, `deploy-homelab.yml`) | — |
| `sops-secrets` | `scripts/sops-secrets.test.sh` (hermetic, throwaway age keys): SOPS resolve/build/render (incl. the AC-8 reverse-substitution parity test on both real `.do/app*.yaml`), the static rules pinning every `LEGACY_*` fallback line in the deploy workflows, and the DB-cluster helper `scripts/do-db-cluster.sh` (VPC lookup, prod-up trust/redeploy and prod-down untrust, run against a stub `doctl`) (on the `sops` filter, `homelab`, `ci`) | — |
| `do-spec-validate` | `doctl apps spec validate --schema-only` on `.do/app.yaml` and `.do/app.dev.yaml` — offline, no token or secrets; catches unknown or mistyped spec fields (on the `sops` filter, which includes `.do/**`, and `ci`). The server-side check runs at deploy time: `deploy.yml` proposes the rendered spec to App Platform (`doctl apps propose --app`) before `doctl apps update` | — |
| `ledger-guard` | PRs only: `scripts/ledger-guard.py` fails when the PR's merge result deletes or alters another feature's entry in `docs/roadmap/ledger/{fails,insights}.md` (compared against the merge base, so a branch that is only behind passes; on `docs/roadmap/ledger/**`, `scripts/ledger-guard.py`) | — |
| `otel-signals` | `scripts/check-otel-produced-signals.py` + its pytest module: alert/dashboard queries and observability docs name only exported signals; the tagged `host.provider` query blocks in `docs/patterns/observability.md` stay valid (Part 6); no sampler or `OTEL_RESOURCE_ATTRIBUTES` in `.do/*`, `docker-compose.yml` or `deploy/homelab/compose.yml` | — |

## Branch Protection — CI Gate

Every CI job except `secret-scan` is **path-filtered**: when the relevant files don't change, the
job is skipped and GitHub never reports a status for it. A branch-protection rule that requires a
skipped check blocks the PR forever.

The `CI Gate` job solves this. It `needs:` every other job, always runs (`if: always()`), and fails
only when an upstream job truly **failed** or was **cancelled**. Skipped jobs (no relevant paths
changed) are treated as passing.

**Branch protection must require only `CI Gate`** — never the individual job names. This is the
single required status check for PR merges on both `main-dev` and `main`.

## Local guard rails (not CI jobs)

Some guard rails run **locally** (git hooks / Claude subagent), deliberately **not** as CI jobs:

| Guard rail | Where | What it does |
|---|---|---|
| DRY duplication rail | `.husky/pre-commit` + `scripts/check-duplication.py` (jscpd) + UI ESLint rules + `dry-reviewer` subagent | Blocks new duplicated constants/literals/types/helpers in `xstockstrat-ui` on commit; report-only elsewhere. Full pattern → `docs/patterns/dry-guard-rail.md`. |

## Deployment Pipelines

| Branch | Trigger | Target |
|---|---|---|
| `main-dev` | push | DigitalOcean App Platform **dev** (app `xstockstrat-staging`, resolved by name / `.do/app.dev.yaml`; secrets from `secrets/staging.enc.yaml`), unless the repository variable `DO_STAGING_ENABLED` is `false` (DO staging retired, `infra-cost-reduction.md` § Staging lifecycle) |
| `main` | push | DigitalOcean App Platform **prod** (app `xstockstrat-production`, resolved by name / `.do/app.yaml`; secrets from `secrets/production.enc.yaml`; `production` reviewer gate) |
| `main-dev` | push | Homelab **staging** VM (`deploy-homelab.yml`, GitHub environment `staging`) |
| `main` | push | Homelab **production** VM (`deploy-homelab.yml`, GitHub environment `production`, required reviewers, deployment branches `main` only) |

DO deployment waits up to 15 minutes for the App Platform phase to reach `ACTIVE`; a `SUPERSEDED` phase (a newer
deployment of the same app took over) ends the wait as success with a `::warning::`. Deploys to one app serialise on the
`deploy-<environment>` concurrency group in `deploy.yml`, and a deploy overtaken by a newer push while still queued ends
cancelled, not failed.

The homelab jobs run beside the DO deploy from the same `docker-build.yml` images: staging while the repository variable
`HOMELAB_STAGING_ENABLED` is `true`, production while `HOMELAB_PRODUCTION_ENABLED` is `true` (each switch also builds
`xstockstrat-db-migrator`; with both switches off, run the manual `homelab-images.yml` on a ref, then dispatch
`deploy-homelab.yml` with the `image_tag` it prints). The job checks out the images' own commit (a manual run of an older tag deploys that commit's
compose file and scripts) and refuses production from any ref but `main`. It also refuses an image commit whose trading
service does not read `LIVE_TRADING_ENABLED` (`scripts/check-live-trading-gate.py`), and the `validate` job fails when
`LIVE_TRADING_ENABLED` is set as a repository or organization variable instead of on the GitHub environment. Each tag is
resolved to a digest;
`scripts/homelab-release-env.py` builds the `.env` (it owns the database names, `APPLICATION_ENV` and `LIVE_TRADING_ENABLED`, the
digests and the per-deploy mTLS leaves; staging renders `APPLICATION_ENV=staging`; `LIVE_TRADING_ENABLED` is `true` or
`false`, `false` when the environment variable is unset), and `scripts/homelab-render-check.sh`
verifies it without printing a value. `deploy/homelab/compose.yml` fixes `OTEL_ENABLED: "true"` and `HOST_PROVIDER: homelab`
as literals and requires the two OTLP keys, which come from SOPS. The
release (`deploy/homelab/compose.yml` + `.env`) goes over the tailnet to homelab-edge's forced-command gate, and the VM
rolls back on its own if the release is not healthy. Setup and operation → homelab-edge `docs/runbooks/deploy-compose-app.md` § 4.1.

## Coverage notes

- Go: excludes `cmd/`, `handler/`, `repository/`, `telemetry/`, `service/` packages from threshold.
- Node.js leaf (config): tests run compiled (`tsc && c8 … node --test dist/__tests__/*.test.js`), and the c8 table has a non-zero row per impl module. `test:coverage` passes `--check-coverage --lines 40`, so a leaf below 40% lines fails locally and in `node-test`. c8 counts loaded files only, and an empty coverage map still passes, so check for non-zero impl rows when changing the harness.
