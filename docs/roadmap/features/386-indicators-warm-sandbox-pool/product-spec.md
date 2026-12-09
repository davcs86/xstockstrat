# Product Spec: indicators-warm-sandbox-pool

**Created**: 2026-12-09

---

## Problem Statement

Every `ExecuteFormula` spawns a fresh sandbox subprocess that starts an interpreter and imports
numpy/pandas before it runs the formula. On DO staging (`xstockstrat-indicators` on `basic-s`) one
sandbox run averages **4.59 s** (`indicators_sandbox_duration_seconds`, 24 h to 2026-12-09) plus
**1.72 s** of queue wait at `sandbox.max_concurrent=4`. On homelab it is **0.39 s** with no wait. The
385 legacy opportunity compute makes dozens of serial formula calls, so on DO it overruns its 300 s
budget (`PER_USER_COMPUTE_S`) in all 5 sessions from 12-02 to 12-08. Every DO opportunity parity report
is then `not_comparable.compute_failed` with `counts=false`, and the 381 cutover gate can never start
counting there. The live loop, readiness and backtests on DO pay the same per-call cost.

During that compute on 2026-12-09 at 01:22:27Z (21.5 s before its timeout), the job-graph reap's control
connection was closed by the peer mid-query and analysis logged `pipeline reap failed
(ConnectionDoesNotExistError)` plus two misleading follow-ups, `bounded_txn: rollback failed … released back
to the pool` and `bounded_txn: terminate failed`: `bounded_txn` retried both on a connection asyncpg had
already released (recon M3).

## User Story

As the platform operator running the 385/381 parity gate, I want formula execution to cost roughly
the formula's own run time rather than an interpreter-plus-numpy start, and a transaction whose
connection drops to fail with one accurate log line, so that DO staging produces countable opportunity parity
sessions and every formula consumer on small instances stops paying ~5 s per call.

## Functional Requirements

FR-1. `ExecuteFormula` runs the formula in a pooled sandbox child started before the request
arrived; when that child is still pre-starting, the request waits for it to finish its pre-lockdown setup: imports of the allowed numeric libraries,
the thread pinning (INDICATORS-1), the pre-cached temp dir (INDICATORS-11) and the `pyseccomp`
import (INDICATORS-10).

FR-2. **Single use.** A sandbox child runs at most one formula and then exits. No child, interpreter
state or module object is ever reused for a second formula, whoever the caller is.

FR-3. **The security model is unchanged.** Each child still runs under the distinct UID (INDICATORS-6),
the seccomp allowlist loaded after the numeric imports and immediately before the formula's `exec`
(INDICATORS-7, -8), the rlimits with `RLIMIT_DATA` (INDICATORS-2), the secret-free env, the import
whitelist and the restricted builtins (INDICATORS-4), its own process group with `killpg` termination
(INDICATORS-9), and the failure-class precedence (INDICATORS-14). The per-request limits
(`timeout_ms`, `memory_bytes`, `allowed_imports`, the caller's overrides) apply to the warm child
exactly as they apply to a cold child today.

FR-4. **Refill.** After a child is handed a formula, a replacement starts in the background once a slot is
free and no request is queued for one. A request that finds no ready child falls back to a cold spawn. It
is never refused and never waits longer than today's cold path, except that a request that claimed a
pre-starting child can wait up to `sandbox.startup_grace_ms` after that child's spawn before it falls back
to a cold run (worst case ≈ grace + cold) (design D-18).

FR-5. **Bounded resources.** The number of live sandbox children (pre-starting, ready and running) never exceeds
`sandbox.max_concurrent`, so the worst-case memory of feature 300's sizing formula
(`parent + max_concurrent × (baseline + memory_bytes)`) is unchanged.

FR-6. **Kill switch.** With `indicators.sandbox.warm_pool_enabled` set to `false`, no child is
pre-started and every request takes today's cold path. A config change takes effect without a
restart. Ready and pre-starting children are retired, never handed a formula; a request that already
claimed a pre-starting child runs cold in its slot.

FR-7. **Config changes that alter the child's pre-lockdown setup** (`sandbox.allowed_imports`,
`sandbox.memory_bytes`) retire every ready or pre-starting child started under the old value (a claimed child's request
runs cold in the same slot). No formula runs in a
child prepared for a different config.

FR-8. **Observability.** The existing `indicators.sandbox.duration` and `indicators.sandbox.queue_wait`
instruments (`app/telemetry.py:405-414`) are still recorded for every execution with their current
meaning. The existing `indicators.sandbox.executions` counter gains a label `path` ∈ {`warm`, `cold`},
so operators can verify FR-1 from metrics. On the claimed path `queue_wait` includes the wait for the
pre-starting child; `duration` starts at hand-off; the pre-start wait is logged as `claimed_wait_ms`; a
request refused before it claims or queues records no `queue_wait`.

FR-9. **Analysis `bounded_txn` peer-closed connection.** When a statement inside `bounded_txn`
(`services/xstockstrat-analysis/app/repositories/read_budget.py`) fails because the connection was closed
by the peer and asyncpg has already released it from the pool, the error path sends no `ROLLBACK` and no
`terminate()` to that connection. It logs exactly one WARN naming the original error, and the original
error still reaches the caller unchanged (e.g. `pipeline reap failed (ConnectionDoesNotExistError …)`),
with the `on_terminate` hook behaving as it does for a terminated connection today. Every other
`bounded_txn` outcome (commit, rollback, cancel → terminate, deadline expiry → `DbBudgetExceeded`) is
unchanged. *(Re-scoped 2026-12-09 by operator ruling after recon M3: the 12-08 WARNs preceded the legacy
compute timeout by 21.5 s and came from the job-graph reap, not from the `wait_for` cancel.)*

## Out of Scope

- Resizing any DO instance (`.do/app*.yaml` `instance_size_slug`): rejected for this feature by the
  operator on 2026-12-09.
- Raising or chunking `PER_USER_COMPUTE_S` and the 470 s start rule (385 D-19 stands).
- Reusing a child across formulas or callers (FR-2 forbids it).
- The comparator semantics findings (bar alignment, near-equality) → feature 387
  `eval-parity-comparator-alignment`.
- The 369 transition parity mismatches (`live=neither new=entry`): not investigated here.

## Affected Services

- `xstockstrat-indicators` — sandbox execution engine (`app/services/sandbox.py`), servicer
  `ExecuteFormula`, config watcher, telemetry.
- `xstockstrat-analysis` — cancellation path of the 385 legacy compute
  (`app/jobs/evaluation_legacy_opportunity.py`, `app/engine/legacy_opportunity_port.py`,
  `app/repositories/read_budget.py#bounded_txn`).

## Consumer Surface(s)

_Constitution **C-14**._

- [ ] **UI**
- [ ] **Agent**
- [x] **None** — internal/platform-only. Formula results do not change; only latency and resilience
  do. Every existing consumer (UI symbol pages, agent `test_formula`, live loop, backtests, the parity
  jobs) benefits through the unchanged `ExecuteFormula` contract. The parity reports stay in Loki
  for the operator.

## Proto Contract Changes

- [x] No proto changes required

## Config Key Changes

- `indicators.sandbox.warm_pool_enabled` — namespace `indicators`, key `sandbox.warm_pool_enabled`,
  `value_type` `bool`, code default **`false`** (operator ruling 2026-12-09: opt in per environment
  after a soak), reader `services/xstockstrat-indicators/app/config/watcher.py:ConfigWatcher.sandbox_warm_pool_enabled`
  (new getter, `get_bool(…, default=False)`, presence-aware), seeded at `false` by config-service
  migration `services/xstockstrat-config/migrations/065_indicators_sandbox_warm_pool_key.{up,down}.sql`
  (NNN re-checked at `/sdd-spec`; 064 is held by 383 on its branch), with reader-catalog columns like
  the `sandbox.*` rows of `041_heal_config_keys_to_reader_catalog.up.sql:124-128`. Live mechanism:
  `WatchConfig` snapshot, read fresh by the pool before each pre-start and each hand-off (never cached
  at init, unlike `max_concurrent`'s `ResizableLimiter`).

## Database Changes

- [x] No schema changes (one config seed migration only, see above)

## Feature Workflow Notes

Branch to create: `feature/indicators-warm-sandbox-pool` (branch from `main-dev`)
Approval gates required (per docs/runbooks/feature-workflow.md):
- [x] 1 service owner approval (non-breaking proto or config change): indicators owner + config team
  for the new key; analysis owner for FR-9
- [ ] 2 service owners + platform lead (breaking proto change)
- [ ] DBA review + service owner (schema migration)

## Acceptance Criteria

See `acceptance.feature` (scenarios `@AC-*`), the single source of acceptance truth (Constitution
**C-15**). Each `FR-N` above is covered by ≥1 tagged scenario there.

## Open Questions

Resolved or **DEFERRED to `/sdd-design`** with a stated default (385 precedent; operator instruction
"All the sdd pipeline until fixing them", 2026-12-09).

- [x] **Kill-switch default.** RESOLVED by the operator, 2026-12-09: `false` ("opt in after soak").
- [x] **Pool size vs `max_concurrent`.** DEFERRED to `/sdd-design`. Default: no separate key. Up to
  `max_concurrent − running` ready children, so FR-5 holds. Recon measures a ready child's RSS on DO.
  **Resolved at design (D-8, O-19): at most one pooled child; revisit after soak.**
- [x] **Where the time goes on DO.** DEFERRED to recon (a measurement, not a ruling). Recon records an
  in-child timing split (spawn → import done → exec done) on DO before the design commits (ledger
  `fails.md:4456-4458`). If pre-starting would not remove most of the 4.6 s, the design returns to the
  operator.
- [x] **Child age / staleness.** DEFERRED to `/sdd-design`. Default: FR-7 retirement on any config
  change of `sandbox.*` plus a maximum ready age of 300 s. **Resolved at design (D-8, O-9): no maximum
  age; FR-7 retirement plus a `startup_grace_ms` bound on a claimed wait (D-18).**

### Known traps
- **Ledger `fails.md:4320-4332` (feature 310):** the boot self-test reused production `execute_formula`
  and latched once-flags. A warm pool adds a second path into the child; the self-test and the
  watchdog must be exercised on both warm and cold paths.
- **Ledger `fails.md:4276-4278` (feature 367):** asyncpg `release` ordering. FR-9's design must rely on
  asyncpg's read call sites (recon M3/R10: `Connection._cleanup` → `_release_on_close`; a detached proxy
  raises `InterfaceError` on every method) and pin them with a real-PG test.
- **AC-3 error-class names** must match INDICATORS-14's precedence exactly; re-checked at design.
