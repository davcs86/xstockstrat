# DRY Guard Rail — don't repeat constants, string literals, types, or helper functions

This repo guards against copy-paste of **constants, string literals, types, and helper
functions**. Enforcement is **local** (a git pre-commit hook) plus an **on-demand Claude
subagent** — there is intentionally **no GitHub Actions CI job** for this.

## The three layers

| Layer | Tool | Catches | Where it runs |
|---|---|---|---|
| A — structural clones | **jscpd** (`.jscpd.json`, `scripts/check-duplication.py`) | copy-pasted *blocks*: helper functions, type blocks, constant blocks, near-identical hooks. Language-agnostic (TS/JS, Go, Python, …). | pre-commit hook + by hand + subagent |
| B — scattered literals | **ESLint** (`services/xstockstrat-ui/eslint.config.js`, `no-restricted-syntax`) | the *same short literal/number* spread across files: header names, the `0x04` admin bit. Points each violation at the canonical constant. UI only (`.ts` and `.svelte` under `src/`; `e2e/` is not linted). | pre-commit hook (`pnpm --filter xstockstrat-ui run lint`) |
| C — semantic near-duplicates | **`dry-reviewer` Claude subagent** (`.claude/agents/dry-reviewer.md`) | renamed-but-equivalent helpers, parallel type shapes, the same value under different names, cross-language repetition — what token tools miss. Advisory. | on demand (e.g. before opening a PR) |

## Enforcement surfaces

### Pre-commit hook (`.husky/pre-commit`, husky v9)

`pnpm install` provisions the hook (root `package.json` → `"prepare": "husky"`). On commit:

1. `lint-staged` formats staged UI files (`*.{ts,svelte,css,json,cjs,js}`) with Prettier.
2. **If staged changes touch `services/xstockstrat-ui/`** → **hard block** on
   `pnpm --filter xstockstrat-ui run lint` (`prettier --check src e2e && eslint .`, Layer B) and
   `scripts/check-duplication.py services/xstockstrat-ui/src` (Layer A, `--threshold 0`).
3. The rest of the repo runs `DUP_REPORT_ONLY=1 scripts/check-duplication.py` — a
   **report-only** warning that never blocks (rollout Phase 2).

Emergency bypass: `git commit --no-verify`.

### Language-agnostic tool (`scripts/check-duplication.py`)

```bash
./scripts/check-duplication.py services/xstockstrat-ui/src   # fail on any clone (enforced)
DUP_REPORT_ONLY=1 ./scripts/check-duplication.py             # whole-repo advisory report
pnpm check:dup            # = scripts/check-duplication.py services packages
pnpm check:dup:report     # = report-only variant
```

It wraps jscpd with the repo's ignore globs (generated proto, migrations, tests, lockfiles).
`DUP_REPORT_ONLY=1` makes it always exit 0.

### `dry-reviewer` subagent (semantic)

Run it before a PR for repetition the deterministic tools can't see:

> Use the `dry-reviewer` subagent to review the staged changes for repeated constants,
> string literals, types, and helper functions.

It is read-only and returns file:line findings with a suggested canonical home — it never
edits.

## Canonical homes (UI)

When the rail flags a duplicate, consolidate into the existing home instead of re-declaring:

| Repeated thing | Canonical home |
|---|---|
| Propagation header names (`x-user-id`, `x-access-scope`, `x-trace-id`) | `services/xstockstrat-ui/src/lib/headers.ts` (`HEADER_*`) |
| Admin scope bit (`0x04`) | `services/xstockstrat-ui/src/lib/server/auth.ts` (`ADMIN_SCOPE`, `hasAdminScope`, and `requireAdminScope` in `bffShared.ts`) |
| Segment base paths (`/trader`, `/insights`, `/config-ui`) | `services/xstockstrat-ui/src/lib/basepath.ts` (`BASE_PATH_*`) |
| BFF session/header/dispatch plumbing | `services/xstockstrat-ui/src/lib/server/bffShared.ts` |
| "call RPC then invalidate query keys" mutations | `services/xstockstrat-ui/src/lib/client/useInvalidatingMutation.ts` |

## Rollout

- **Phase 1 (now):** UI enforced (hook hard-blocks); refactored so it starts green.
- **Phase 2 (now):** rest of repo report-only via `DUP_REPORT_ONLY=1`.
- **Phase 3 (future):** a language owner fixes/baselines their area's debt, then drops the
  `DUP_REPORT_ONLY` toggle (or adds the area's path to the enforced step) so the hook blocks
  on it too.

## Exemptions

- Generated code: `packages/proto/gen/**`, `*_pb.*`, `*.pb.go` (ignored in `.jscpd.json`).
- Tests, fixtures, migrations, lockfiles (ignored in `.jscpd.json`).
- Framework idioms that must be literal exports — e.g. a `+server.ts` route's
  `export const GET: RequestHandler = ({ request }) => _GET(request)` — are not "fixable" duplication.
- ESLint literal bans are turned off for the canonical source files (`src/lib/headers.ts`,
  `src/lib/server/auth.ts`) by a `files` block of the flat config.
- Per-service security copies (feature 266): the three `dbTls.ts` files
  (`services/xstockstrat-{config,notify}/src/dbTls.ts`,
  `services/xstockstrat-ui/src/lib/server/dbTls.ts`) and the two `src/mtls.ts` copies
  (`services/xstockstrat-{config,notify}/src/mtls.ts`). They stay per-service
  because each service has its own Docker build context. `dbTls.ts` byte-identity is enforced by the
  hash check in `services/xstockstrat-ui/src/lib/server/dbTlsPlatformGuard.test.ts`. The two Go `internal/dbtls/dbtls.go` files (ledger, identity)
  are guarded by group `go-dbtls` of `scripts/check-watcher-copies.py`. This exemption names
  only these files — it is **not** general permission to copy security code.
- Per-service config watcher cores (feature 295): the five Go `watchcore.go` files
  (`services/xstockstrat-{trading,portfolio,marketdata,ledger,identity}/internal/config/watchcore.go`) and the
  three Python `watch_core.py` files
  (`services/xstockstrat-{indicators,ingest,analysis}/app/config/watch_core.py`), and the one
  remaining Node `configWatcher.ts`
  (`services/xstockstrat-notify/src/services/configWatcher.ts`), plus the three
  Python live concurrency-limit modules
  (`services/xstockstrat-{indicators,ingest,analysis}/app/config/live_limits.py`, group
  `py-limits`), all ignored in `.jscpd.json`. They stay per-service because each Go module and
  each Python and Node service's Docker build context builds on its own; byte-identity within
  each group is enforced by
  `scripts/check-watcher-copies.py` in the CI `config-wiring` job. The shared watcher
  library is a named follow-up. This exemption names only these files.
- Alpaca pacing core (feature 347): `internal/alpacapace/pace.go` and its `pace_test.go` in
  `services/xstockstrat-marketdata/` and `services/xstockstrat-trading/` (the two `pace.go` files are
  ignored in `.jscpd.json`; `*_test.go` already is). They stay per-service because each Go module
  builds on its own (`GOWORK=off`) and a shared module was rejected at design (347 `R-1`; see its context.md).
  Byte-identity is enforced by `scripts/check-watcher-copies.py`, groups `go-alpacapace` and
  `go-alpacapace-test`. This exemption names only these files.
