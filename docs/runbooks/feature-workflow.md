# Feature Development Workflow

## Overview

This runbook defines the canonical lifecycle for developing, testing, integrating, and
deploying new features across the xstockstrat platform.

**Before step 1 below:** every feature request runs the SDD pipeline first, at minimum
`/sdd-story` → `/sdd-design <slug> quick` → a ledger touch, regardless of how the request arrives
(issue, chat message, or a direct task instruction) — see root `CLAUDE.md` § Feature Roadmap
"Mandatory Entry Point" and Constitution **C-11** (`docs/sdd/constitution.md`). Confirmed bug
fixes use `docs/runbooks/bug-triage.md` instead.

**Key invariants enforced at the infrastructure level:**

| Environment | Branch  | Trading mode | Alpaca endpoint              |
|-------------|---------|--------------|------------------------------|
| Local (docker-compose) | any | per broker account; live trading off (`LIVE_TRADING_ENABLED` not set) | by account mode |
| Dev (DigitalOcean)     | `main-dev` | per broker account; live only with `LIVE_TRADING_ENABLED=true` | by account mode |
| Production (DigitalOcean) | `main`  | per broker account; live only with `LIVE_TRADING_ENABLED=true` | by account mode |

Paper or live is a property of each broker account, chosen when the account is registered
(`RegisterBrokerAccountRequest.trading_mode`, required) and never changed; neither the branch nor
`APPLICATION_ENV` decides it. The Alpaca broker endpoint follows the account's mode
(paper-api.alpaca.markets for a paper account, api.alpaca.markets for a live one). A deployment
trades live only when the boot variable `LIVE_TRADING_ENABLED` is exactly `true` for
`xstockstrat-trading`; it cannot be set or overridden by config service values. Turning it on or
off → `docs/runbooks/live-paper-accounts-rollout.md`.

---

## Branch Model

```
main          ← production deployments
  └─ main-dev ← dev deployments; base for all feature work
       └─ feature/<slug>           ← integration branch (PR target for step PRs)
            ├─ feature/<slug>/step-1   ← per-step sub-branch (sdd-execute)
            ├─ feature/<slug>/step-2
            └─ feature/<slug>/step-N
```

Rules:
- **Always branch from `main-dev`**, never from `main`.
- **Never push directly to `main-dev` or `main`** — all changes go through PRs.
  Direct pushes are blocked by branch protection (see Setup below).
- `main` only accepts PRs from `main-dev` (convention; enforced by the required review gate).
- Hotfixes that cannot wait for the `main-dev` → `main` cycle: branch from `main`,
  fix, PR to `main` with explicit lead approval, then immediately back-merge into `main-dev`.

### Per-step PR workflow (sdd-execute)

When using `/sdd-execute`, each implementation step runs on its own sub-branch and produces a PR targeting the feature integration branch — not `main-dev` directly.

```
feature/<slug>/step-N  →  PR →  feature/<slug>  →  final PR →  main-dev
```

**Flow per step:**
1. `sdd-execute` syncs `feature/<slug>` with `origin/main-dev` (a normal merge, conflicts resolved by hand, then `scripts/ledger-guard.py`).
2. Creates `feature/<slug>/step-N`, executes the step, runs verification.
3. On verification pass: commits, pushes, opens PR `feature/<slug>/step-N → feature/<slug>`, prints URL, stops.
4. Merge the PR, then run `/sdd-execute <slug> next` for the next step.

**Final integration:** after all steps are merged into `feature/<slug>`, open the normal PR from `feature/<slug>` to `main-dev` per step 3b below.

Step PRs never target `main-dev` or `main` directly — only the feature integration branch.

**Sequential mode is different — no per-step PRs.** `/sdd-execute <slug> sequential` commits **one
commit per step directly on `feature/<slug>`** (no step sub-branches, no step PRs), pauses at **smart
checkpoints** (consumer-surface boundaries and a cap of 5 steps) to report progress and let the
operator steer, and opens a **single integration PR** to `main-dev` at the end. The per-step-PR flow
above applies to the default modes (`next` / a step number / `all`). See
`.claude/skills/sdd-execute/reference/sequential-mode.md`.

**Keeping main-dev spec files current:** Run `/sdd-sync [slug]` at any time to open a docs-only PR that copies the latest `feature.md`, `product-spec.md`, `implementation-spec.md`, and `context.md` from the feature branch into `main-dev`. This is optional but useful for visibility — it lets IDEs and GitHub browsing reflect current SDD progress without waiting for the final integration PR.

---

### One-time setup (run once after repo creation)

```bash
./scripts/setup-branch-protection.py
```

This configures the following rules on both `main-dev` and `main` via `gh api`:

| Rule | Value |
|---|---|
| Required status check | `CI / Proto lint and breaking check` |
| Require branch up-to-date before merge | yes (strict) |
| Required PR reviews | 1 approving review |
| Dismiss stale reviews on new commits | yes |
| Block direct pushes | yes |

The `CI / Proto lint and breaking check` check is produced by `.github/workflows/ci.yml`
(workflow name `CI`, job name `Proto lint and breaking check`). **PRs cannot be merged
until this check passes** — `buf lint` and `buf breaking` failures block the merge button.

---

## Feature Numbering

Feature directories are `docs/roadmap/features/NNN-<slug>/`, where `NNN` is a zero-padded ordinal.

- **The next number is reserved, not computed.** `/sdd-story` and `/sdd-triage` (Track C) run
  `scripts/sdd-allocate-feature-number.py`, which pushes an empty commit `sdd-cursor: <NNN> <slug>` onto
  the orphan `sdd/feature-cursor` ref on `origin`. The non-force push is a server-side compare-and-swap:
  a racing allocator is rejected, refetches and retries (bounded), so no two developers or sessions get
  the same number. The candidate is `max(cursor, highest NNN on origin/main-dev, local tree) + 1`; the
  first run, with no cursor yet, seeds from the highest NNN on any origin branch.
- **Fail closed.** If origin is unreachable, the push is refused, or the cursor tip is unparseable, the
  allocator exits non-zero and the skill stops. Never fall back to a local `max+1` — that reintroduces
  the race.
- **Never reuse a number and never backfill a gap.** A reservation whose story is abandoned is burned,
  and a deleted feature's number stays retired; gaps are expected.
- **Numbers are immutable once `launched`.** Before that, a number may be changed only to resolve a
  collision.
- **Cursor history is immutable.** Never force-push, amend, rebase, reset or delete `sdd/feature-cursor`,
  and never write to it by hand — only the allocator advances it. A rewind or deletion can re-issue
  numbers that are reserved but not yet in any branch tree. If it is damaged, an admin restores the last
  good tip from any clone that fetched it (`git push origin <sha>:refs/heads/sdd/feature-cursor`); a
  missing ref only re-seeds from the highest NNN already in a branch tree, so it cannot recover
  unmerged reservations.
- **Cursor operations.** Sessions can create and fast-forward `sdd/*` refs but cannot delete them (HTTP
  403), which suits an append-only cursor. A repo admin should protect `sdd/feature-cursor` against
  force-push and deletion so the rule above is enforced, not just stated. Migration `NNN` ordering is a
  separate, order-sensitive problem and is not covered by the cursor.
- **Collision resolution (manual bypass only).** A collision can now arise only from a number created
  without the allocator (hand-made directory, or a pre-cursor branch). Renumber the later one to the
  next free number with `git mv`, then update: the moved dir's own `**Feature**`/`**Product
  Spec**`/`**Implementation Spec**` path lines and any self-referential `NNN` in its `context.md`;
  `CHANGELOG.md` and `merge-order.md` only if they cite the moved feature by number (both key off the
  slug, so usually no change). Branches use the slug, so no branch rename is needed.

The historical `020-`/`052-` duplicates were resolved this way (`order-snapshots-pnl-patterns` → `042`,
`formula-parameters` → `058`).

## Step-by-step Lifecycle

### 1. Start a feature

```bash
git checkout main-dev
git pull origin main-dev
git checkout -b feature/<short-description>
```

For proto contract changes, review `docs/runbooks/approval-flow.md` before starting — breaking
changes require sign-off before the first commit.

### 2. Develop locally

Start the full stack:

```bash
docker compose up
```

`docker-compose.yml` does not set `LIVE_TRADING_ENABLED`, so live trading is off locally:
register paper broker accounts. The config UI is available at `http://localhost:3002`.

If your change involves `.proto` files:

```bash
cd packages/proto
buf lint
buf breaking --against '.git#branch=main-dev'
buf generate
```

Run this before committing. The pre-commit hooks in `.pre-commit-config.yaml` enforce
`buf lint` and `buf breaking` automatically on every commit.

### 3a. Per-step PRs → feature integration branch (sdd-execute)

When developing via `/sdd-execute`, step PRs are created automatically targeting `feature/<slug>`.
See the **Per-step PR workflow** subsection above. No manual action needed — `sdd-execute` handles
branch creation, commits, and `gh pr create`.

After merging each step PR, run `/sdd-execute <slug> next` to continue.

### 3b. Final integration PR → `main-dev`

After all steps are merged into `feature/<slug>` and the feature is `code-completed`, open the integration PR:

```bash
git push -u origin feature/<slug>
gh pr create --base main-dev --head feature/<slug>
```

The **CI workflow** (`.github/workflows/ci.yml`) runs automatically. Its
`CI / Proto lint and breaking check` status check is **required** — GitHub blocks
the merge button until it passes:
- `buf lint packages/proto/`
- `buf breaking packages/proto/ --against '.git#branch=origin/main'`

Required for merge:
- `CI / Proto lint and breaking check` green (enforced by branch protection)
- At least 1 service owner approval (2 for breaking proto changes — see `docs/runbooks/approval-flow.md`)

### 4. Merge to `main-dev` → deploys to dev

On merge, the **Deploy dev** workflow (`.github/workflows/deploy-dev.yml`) fires:

```
push to main-dev
  → doctl apps update <xstockstrat-staging app, resolved by name> --spec <rendered .do/app.dev.yaml>
    → DigitalOcean redeploys all affected services
      APPLICATION_ENV=staging
```

Verify the deployment:
- Check DigitalOcean App Platform dashboard for deploy status.
- Smoke-test on the dev endpoints (ports 80XX for gRPC/Connect-RPC, 300X for UIs).
- Monitor trades through the xstockstrat-ui trader segment at the dev app URL.
- Review ledger events and config state via the xstockstrat-ui config-ui segment.

Config changes needed for the feature (new keys, updated defaults):
follow `docs/runbooks/config-rollout.md` against the dev config service.

### 5. Open a PR from `main-dev` to `main`

After validating the feature on dev:

```bash
gh pr create --base main --head main-dev --title "<feature summary>"
```

Required for merge:
- `CI / Proto lint and breaking check` green (enforced by branch protection)
- At least 1 reviewer approval (enforced by branch protection)
- Confirmation that the feature has been validated on the dev environment
- For config key additions: key registered and documented per `docs/runbooks/config-rollout.md`
- For proto changes: migration note in `docs/runbooks/config-rollout.md` if needed

### 6. Merge to `main` → deploys to production

On merge, the **Deploy prod** workflow (`.github/workflows/deploy-prod.yml`) fires:

```
push to main
  → doctl apps update <xstockstrat-production app, resolved by name> --spec <rendered .do/app.yaml>
    → DigitalOcean redeploys all affected services
      APPLICATION_ENV=production
```

Without an `xstockstrat-production` app the DigitalOcean deploy is skipped and the run is green with a warning:
nothing reached production unless the homelab production job ran.

Monitor after deploy:
- Watch ledger events for `order.created`, `order.filled`, and error events.
- Check xstockstrat-notify for any alert spikes.
- Set `platform.maintenance_mode=true` via config-ui to halt all trading if something
  goes wrong (takes effect within one WatchConfig stream cycle, no restart needed).

---

## Hotfix Procedure

For urgent production fixes that cannot go through the standard `main-dev` → `main` cycle:

```bash
git checkout main
git pull origin main
git checkout -b hotfix/<short-description>

# fix, commit, push
git push -u origin hotfix/<short-description>
gh pr create --base main --head hotfix/<short-description> --title "Hotfix: <description>"
```

Requires explicit approval from the platform lead. After merging to `main`, the back-merge into `main-dev` is automatic (`.github/workflows/sync-main-to-maindev.yml`; on a
conflict it opens a `sync/main-into-main-dev` PR, merged with a merge commit). Then run
`/sdd-triage <issue-number | --from-report <path>> backmerge` to confirm it and close out the hotfix log.

---

## Config Changes During a Feature

New config keys introduced by a feature must be:
1. Named following `<service-short-name>.<category>.<key>` convention
2. Documented in the service's `CLAUDE.md` under "Config Keys" with type and default
3. Rolled out to dev config service before testing on dev
4. Rolled out to prod config service as part of the production deploy step

Follow `docs/runbooks/config-rollout.md` for the full rollout and rollback procedure.

---

## Database Schema Changes

When a feature requires a new table, column, index, or any other schema change:

1. **Create the migration files** in the relevant service's `migrations/` directory:
   ```
   services/<service>/migrations/NNN_description.up.sql
   services/<service>/migrations/NNN_description.down.sql
   ```
   NNN continues from the last number in that directory (e.g., if `002_` exists, use `003_`).
   The `.down.sql` file should contain the rollback SQL, or a stub comment if rollback is not supported.

2. **Test locally:**
   ```bash
   ./scripts/db-migrate.sh          # apply all pending migrations
   ./scripts/db-migrate.sh version  # verify version advanced in the right service schema
   ```

3. **On DigitalOcean**, migrations run automatically — the `db-migrator` PRE_DEPLOY job
   in `.do/app.dev.yaml` / `.do/app.yaml` runs `db-migrate.sh` before any service restarts
   on every deploy. No manual step needed.

4. **Migration tracking**: golang-migrate records applied versions in `<schema>.schema_migrations`.
   Re-running `db-migrate.sh` is safe — already-applied migrations are skipped.

> **Do not modify existing `.up.sql` files after they have been merged to `main-dev`.** Instead,
> add a new numbered migration. Editing an applied migration breaks the version hash and will
> cause `migrate` to report a dirty state on all deployed databases.

---

## Proto Contract Changes

All `.proto` changes must:
1. Be made in `packages/proto/` in this spine repo
2. Pass `buf lint` and `buf breaking --against '.git#branch=main-dev'`
3. Follow the approval matrix in `docs/runbooks/approval-flow.md`
4. Regenerate stubs via `./scripts/buf-gen.sh` with generated output committed to
   `packages/proto/gen/`

Breaking changes additionally require:
- Deprecation comment in `.proto` for one release cycle
- Migration note in `docs/runbooks/config-rollout.md`

---

## Environment Variable Reference

| Variable | Dev value | Prod value | Set in |
|---|---|---|---|
| `LIVE_TRADING_ENABLED` | `true` or `false` (unset = `false`) | `true` or `false` (unset = `false`) | GitHub environment variable, written into the release `.env` by `scripts/homelab-release-env.py`; read by `xstockstrat-trading` only |
| `ALPACA_BASE_URL` | `https://paper-api.alpaca.markets` (code default) | `https://paper-api.alpaca.markets` (code default) | `docker-compose.yml` (marketdata only: Alpaca asset list, not order routing) |
| `GO_ENV` / `PYTHON_ENV` / `NODE_ENV` | `development` | _(implicit production)_ | app spec (per language) |
