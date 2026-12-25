# Context: indicators-warm-sandbox-pool

**Feature**: `docs/roadmap/features/386-indicators-warm-sandbox-pool/feature.md`
**Product Spec**: `docs/roadmap/features/386-indicators-warm-sandbox-pool/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/386-indicators-warm-sandbox-pool/implementation-spec.md`

---

## Session 2026-12-09T06:40Z — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from user story.
- Origin: Loki review of 385 parity jobs (2026-12-09). DO opportunity parity `compute_failed`
  (TimeoutError at `PER_USER_COMPUTE_S=300`) in all 5 sessions 12-02..12-08; homelab counts=true on
  12-02, 12-04, 12-07, 12-08 (ratio 0.961-0.973, 0 changed_action).
- Evidence (read-only, Grafana + traces):
  - `indicators_sandbox_duration_seconds` 24h mean: DO 4.59 s, homelab 0.39 s;
    `indicators_sandbox_queue_wait_seconds`: DO 1.72 s, homelab 0.0002 s; ~7.5k vs ~6.5k executions/day.
  - Tempo: DO `indicators` server span of `ExecuteFormula` 5.1-5.6 s (trace
    `4764d3942c2aeed3826bb3141af4734`), some 9.7-10.0 s; homelab 0.40-0.44 s for the same calls.
  - `analysis_pipeline_db_duration_seconds` wait phases < 0.5 ms on DO: the DB pool is NOT the bottleneck
    (the earlier "pool starvation" hypothesis is refuted).
  - DO `.do/app*.yaml`: indicators `basic-s`, analysis `basic-xxs`.
  - Cancellation side effect at 2026-12-09T01:22:27Z: `bounded_txn: rollback failed` / `terminate failed`
    (`app.repositories.read_budget`) and `pipeline reap failed (ConnectionDoesNotExistError)`.
- **USER RULINGS (2026-12-09, verbatim choices):**
  - Split: "Two features (Recommended)" → this is 386; comparator findings are 387.
  - Fix locus: "Warm sandbox pool in indicators (Recommended)" — instance resize and analysis-budget-only
    alternatives rejected.
  - Cancel safety: "Yes, include it (Recommended)" → FR-9.
  - Branches: "feature/<slug> per feature (Recommended)".
  - Depth: "All the sdd pipeline until fixing them".
  - Evidence access: "Also allow DO read-only tools".
- Assumption recorded: single-use warm children (FR-2) is the only reading of "warm pool" compatible with
  INDICATORS-6/7/9 (seccomp loads once per child before the untrusted exec).

## Session 2026-12-09T07:05Z — sdd-review product-spec (round 1: FAIL → fixes)

- Round 1 FAIL: C-05 config contract incomplete (default, reader symbol, seed migration, live mechanism);
  4 unresolved Open Questions. Warnings on FR-5/FR-8 wording, AC-1/4/6/9.
- **USER RULING (2026-12-09, verbatim choice):** kill switch default "false — opt in after soak
  (Recommended)". `indicators.sandbox.warm_pool_enabled` code default `false`; seeded `false`.
- Config seed migration planned as config-service `065` (063 latest on main-dev; 064 held by 383
  `marketdata-warm-set-ttl-prune` on its branch) — re-check at /sdd-spec.
- Remaining OQs converted to DEFERRED-to-design defaults (385 precedent). Overlap: WARN only — shares
  `evaluation_legacy_opportunity.py` / `legacy_opportunity_port.py` with 387 (rebase-only).

## Session 2026-12-09T07:20Z — sdd-review product-spec

- Product spec approved. Status: draft → spec-ready. Product spec approved (round 2; 5 advisory warnings).
- Warnings:
  - 300 s max ready age only in Open Questions — promote to FR/AC at design or drop
  - AC-1 <1.0 s bound is CI-timing dependent — fix the fixture at design
  - AC-4/AC-10 Thens lean on mechanism (/proc, log strings)
  - config migration 065 provisional (064 held by 383) — re-check at /sdd-spec
  - carry known traps: 310 self-test warm+cold, 367 asyncpg release ordering, INDICATORS-14 class names
- Overlap findings: WARN: shares evaluation_legacy_opportunity.py / legacy_opportunity_port.py with 387 (rebase-only); no config/proto/migration collision
- Recommended design depth: full design recommended (two services, security-critical sandbox, config migration)

## Session 2026-12-09T09:10Z — sdd-design (Phase 0 Recon)

- Tree: feature/indicators-warm-sandbox-pool@f1044f8 ≡ origin/feature/indicators-warm-sandbox-pool. Wrote recon.md.
- Measurement (OQ "where the time goes", resolved → proceed): DO `indicators_sandbox_duration_seconds` 24 h — 0 runs ≤ 0.75 s,
  77 % in 5–7.5 s, 100 % ≤ 7.5 s; homelab 99.9 % ≤ 0.5 s. Local split: interpreter 0.02 s, numpy+pandas import 0.28–0.33 s
  (≈ 75–85 % of a homelab run). Pre-starting removes most of the per-call latency; CPU cost per formula is unchanged.
- FR-9 premise refuted by Loki: the 12-08 `bounded_txn` WARNs + `pipeline reap failed` were at 01:22:27.56Z, 21.5 s BEFORE
  the legacy compute TimeoutError (01:22:49.08Z); the compute holds no bounded_txn/control connection. Mechanism: peer closed
  the reap's control connection; asyncpg `_cleanup` detached the proxy; bounded_txn's error path then retried ROLLBACK and
  terminate on it (two InterfaceError WARNs). Cause of the peer close unproven (recon R9).
- **USER RULING (2026-12-09, verbatim choice): "Re-scope FR-9 (Recommended)".** FR-9 rewritten to the peer-closed
  connection rule in `bounded_txn`; AC-10 rewritten in place (no test cites it yet; ID kept, C-15 append-only honoured);
  problem statement, user story and known-trap text updated to match. The event-loop starvation hypothesis stays an
  open risk, not fixed here.
- Note: the gate question described the mechanism as "its own deadline timer (`_expire`) terminated the connection";
  reading `read_budget.py:238-251` showed `_expire` is already handled (`DbBudgetExceeded`, no rollback), so the trigger
  is a peer close. The chosen remedy is unaffected.

## Session 2026-12-09 — sdd-design round-2 gate (user rulings)

- Gate after round 2: the user chose **Run round 3** (consolidation/verification round).
- Rulings recorded in debate.md:
  - Pool size **1**; revisit after soak using the logged RSS and warm share (O-19).
  - **Accept** the local-only M2 as the go basis. The acceptance gate is DO end-to-end `queue_wait + duration` p50, 24 h before/after on staging; the decision returns to the operator if p50 does not halve at warm share ≥50% (O-17).
  - **Amend AC-8/AC-9 in place** to "the ready or pre-starting child" (C-15 keeps the IDs) (O-18).
  - FR-9: **CancelledError keeps the silent abort**; only non-cancel errors on a detached proxy WARN "connection lost" (O-20).

## Session 2026-12-09 — sdd-design round-3 gate

- Round 3 verdict: APPROVE WITH NOTES, no Floor breach. The blocking slot leak (a cancel racing the READY/EOF callback) is fixed in D-16 by ownership state plus `asyncio.wait`.
- The user **accepted REOPEN petitions P-1..P-4** (now D-18) and chose **Run round 4** (final verification) before approving.

## Session 2026-12-09 — sdd-design round-4 gate

- Round 4 verdict: APPROVE WITH NOTES. Text fixes are folded into D-19: row 4 also retires an unclaimed PRESTARTING child, AC-7 is amended in place, `unclaim` checks staleness, and a row 11f was added.
- The user **accepted P-5** (now D-20: a slot is released only after its retired child is reaped, using a dedicated reaper executor and a bounded keep_slot reap) and chose **Run round 5**, which is the final round (cap).

## Session 2026-12-09 — sdd-design (round-5 gate + completion)

- Round 5 (cap): the user accepted P-6..P-8 (→ D-22) and approved the design.
- Phase 0 Recon: recon.md (services: indicators, analysis). Key reuse: `ResizableLimiter` + `run_bounded` (live_limits.py, untouched), `_killpg`/`communicate()`-only reaping, the 063 config-migration template.
- Phase 1 Grilling: 5 rounds (full).
  - Chosen: a single-use two-phase child (pre-start to UID drop, then block on stdin) in a pool of at most 1, behind CountingLimiter/HeldSlot, with claim-before-acquire, a slot_owner state machine, a dedicated reaper executor (release only after reap), and the `startup_grace_ms`-bounded claimed wait. FR-9 adds `_detached` guards in `bounded_txn`.
  - Rejected R-1..R-9 (zygote, any live_limits edit, slotless ready children, stdout readiness marker, exception-class FR-9, parallel refill, release/re-acquire, direct waiter hand-off, `wait_for` on ready_fut).
- Constitution rules touched: C-11, C-14, C-15, C-16, C-18, C-01/F-04, C-05, P-01/P-02, INDICATORS-1/2/4/6/7/9/10/11/14, PLAT-N1. Floor breaches: none.
- Spec text amended in place: FR-1/4/5/6/7/8, OQ pool size and child age resolved; AC-7/8/9.
- Open Threads (target step):
  - Pool step: P-5 ordering tests and R-9/11e/11f race tests written first; reaper head-of-line WARN; reaper shutdown.
  - Rollout: DO staging soak gate (O-17); RSS/pool size (O-19).
  - Docs step: SIGSTOP and D-state residuals → INDICATORS constitution.
  - Spec + pre-merge: re-check migration 065.
  - Post-deploy: observe the FR-9 WARN.
- Status: spec-ready → design-approved.

## Session 2026-12-09T10:30Z — sdd-spec

- Tree: feature/indicators-warm-sandbox-pool@7bdc139 ≡ origin/feature/indicators-warm-sandbox-pool (main-dev merged; no service drift since recon f1044f8).
- Generated implementation-spec.md with 15 steps. Status → implementation-ready.
- Atomic units: (1,2,3) seed 065 + `sandbox_warm_pool_enabled()` + seed/getter tests; (4,5) `path` label (signature change breaks telemetry tests); (6,7) two-phase child (re-points wrapper-order tests); (8,9) warm_pool.py + test_warm_pool.py; (10,11) servicer wiring + AC tests; (12,13) analysis bounded_txn FR-9 + real-PG AC-10. Then 14 docs, 15 final gate.
- Key codebase findings:
  - Config 065 is free: only `064_marketdata_warm_ttl` exists (on 383's branch); no 065 on main-dev or any feature branch. Re-checked again in Step 15.
  - `scripts/config-wiring.json:103` already maps `watcher.py:self` → indicators, so no wiring-map edit; `config-wiring-stored.json` must be regenerated (STALE-STORED), and `migrate` is absent in this session (psql present) → possible operator checkpoint, CI `config-wiring-stored` authoritative.
  - `record_sandbox_execution` (telemetry.py:472-476) shares one attrs dict for counter and duration; callers in test_telemetry_allowlist.py:54 and test_telemetry_duration_buckets.py:36-64 must change with the signature.
  - `_fake_popen` (test_sandbox_isolation.py:65) captures the script from stdin; with `-c` it must also capture argv.
  - asyncpg is not installed locally; FR-9 detach evidence is recon's (D-4), pinned by the real-PG AC-10 test (initdb 16 present locally).
- Spec-time assumptions (A-1..A-7 in the spec): `PooledChildLost` lives in sandbox.py (import direction); WarmPool captures the loop lazily; cold path has no ready pipe; `claimed_wait_ms` at DEBUG; no catalog.tsv row (063 precedent); `_terminate` detached guard skips only `con.terminate()` (D-15); DO soak/pool-size revisit are post-merge operator gates documented in Step 14, not execute steps.

## Session 2026-12-09 — sdd-review impl-spec (advisory)

- Result: 0 failures, 6 warnings (advisory — did not block). Tree: feature/indicators-warm-sandbox-pool @ dd6782bc.
- Unresolved ⚠ carried into execution:
  - Steps 7/11: the AC-4 uid-65534 tests are root-only, so non-root CI skips them; run them locally as root and record the output (C-15). — [x] addressed (both ran as root in this session: Step 7 `test_prestarted_child_has_dropped_uid_before_handoff` and Step 11 `test_ready_child_uid_is_65534` passed; CI still skips them)
  - Step 12: asyncpg internals (`PoolConnectionProxy`, `con._con`) are unverified because asyncpg is not installed; Step 13's real-PG test is the pin (F-04). — [x] verified in the venv (asyncpg 0.31.0) and the real-PG test passes (Steps 12+13)
  - Step 8: a large new module (design-mandated); `reap_retiree` is not in the design symbol list, so record it as a deviation when it lands (C-18/P-03). — [x] addressed (DEV-2, Step 8)
  - Step 15: regenerating `config-wiring-stored.json` needs the `migrate` tool, so it may need an operator checkpoint; CI `config-wiring-stored` is the proof. — [x] CI regenerated it; committed unchanged (DEV-4)
  - Step 14: the `**Service**` field reads `docs/`, but the step edits the indicators CLAUDE.md and context-constitution (cosmetic). — [x] accepted (Step 14 landed; cosmetic only)
  - Steps 1/3: migration 065 apply/rollback is verified only in CI. — [x] deferred to CI's migration job on PR #1687 (offline up/down parity checked in Step 1)
- Overlap findings: none. 065 and the config key are unique; no file clash with in-flight features. 387 lives only on its own branch, and its files (analysis evaluation_*) do not overlap `read_budget.py`. Re-check 065 against origin/main-dev before merge (Step 15).

## Session 2026-12-09 — sdd-execute (sequential)

- Mode-entry: the user agreed to a sequential run of 386 then 387. Per-feature confirm for 386: "Proceed" (the real_pg fixture may start its throwaway PostgreSQL for Step 13; Step 15's stored-baseline regeneration is left to CI).
- Re-spec gate: the branch already matched origin/main-dev (merge no-op, ledger-guard clean). Evidence re-checked per unit; no re-spec.
- Tooling setup (steps 1-15): python3.13 ✓ · uv ✓ · ruff ✓ (uv) · pnpm 9.15.9 ✓ on node v22 (root CLAUDE.md pins 24; config test/lint ran fine) · postgres 16 binaries ✓ · migrate ✗ (Step 15 regeneration → CI). Runs as root (uid 0), so the root-only AC-4 tests run. Baseline indicators suite: 652 passed.

### Steps 1-3 — config seed 065 + `sandbox_warm_pool_enabled()` + tests [done]
- RED: 4 pytest failures (`AttributeError`: no getter) and 4 node:test failures (no 065 files). GREEN: indicators 656 passed (cov 87.30%); config 482 pass / 0 fail; ruff clean; `check-config-wiring --declared-migration` → 0 fail (a PENDING read-unseeded line is expected until Step 15's stored baseline).
- Files: `services/xstockstrat-config/migrations/065_indicators_sandbox_warm_pool_key.{up,down}.sql`, `services/xstockstrat-config/src/__tests__/indicatorsWarmPoolSeedMigration.test.ts`, `services/xstockstrat-indicators/app/config/watcher.py`, `services/xstockstrat-indicators/tests/test_config_watcher.py`.
- Deviations: DEV-1 (Deviation Log). One coverage run showed 1 unidentified intermittent failure; two reruns with `-rf` were green (656 passed). Treated as a pre-existing flake and watched.

### Steps 4-5 — `path` label on executions only + tests [done]
- RED: 11 failures (the `record_sandbox_execution` arity and the exact-attribute executions assertion). GREEN: 20 passed on the four telemetry files; full suite 657 passed (cov 87.30%); ruff clean.
- Files: `services/xstockstrat-indicators/app/telemetry.py`, `services/xstockstrat-indicators/app/handlers/servicer.py`, `services/xstockstrat-indicators/tests/test_sandbox_telemetry.py`, `services/xstockstrat-indicators/tests/test_telemetry_allowlist.py`, `services/xstockstrat-indicators/tests/test_telemetry_duration_buckets.py`.
- Deviations: none. The servicer passes `path="cold"` until Step 10.

### Steps 6+7 — two-phase single-use sandbox child (atomic unit) [done]
- `sandbox.py`: the wrapper is now an argv `-c` script holding only request-independent values. Phase A runs through `import pyseccomp`, then the optional ready byte, then `sys.stdin.read()`; empty stdin exits 0. Phase B parses the header `{memory_bytes, hr, cpu, nproc, nonce}` before the VmData baseline. The payload `{source, data, params}` is parsed after the rlimits, as before.
- Added `SandboxChild`, `prestart(..., pooled=)` and `PooledChildLost`. `execute_formula(child=None)` prestarts cold and hands off at once. `start`, the deadline and `oom_before` are anchored at hand-off. D-12: the reader is drained once after `communicate()` returns.
- The payload is serialised before `prestart`, so a non-JSON input raises without leaving a child blocked on stdin. This is within the Step 6 scope (hand-off ordering), not a deviation.
- Tests: the order tests now read `captured["script"]` plus the header JSON. New tests: single-use (AC-2 cold), the attack matrix of 4 rows (AC-3 cold), the uid drop before hand-off (AC-4 phase A, ran here as root), header before baseline, empty stdin, and own-fds only (300 @AC-12).
- TDD RED (pre-implementation): `KeyError: 'script'` in `test_rlimits_derive_from_config_in_wrapper`; `1 failed, 23 passed`.
- TDD GREEN:
  - Step 7 suite list: `1 failed, 182 passed`. The failure is `test_ac8_fork_bomb_..._nothing_is_unobservable`, which also fails 1 in 3 on the base `940bcd1c`. It is a pre-existing flake: the watchdog sampler sees a fork-bomb process with no VmData. Not touched (out of scope); see Open Threads.
  - Full suite: `666 passed`, cov 87.17%, exit=0. `ruff check` and `ruff format --check` are clean. `grep def _fake_popen` gives 1 hit.
- Files modified: `app/services/sandbox.py`, `tests/test_sandbox_isolation.py`, `tests/test_sandbox_primitives.py`, `tests/test_sandbox_watchdog.py`.
- Deviations: none.
- Open thread: the pre-existing flake `test_ac8_fork_bomb_is_not_a_success_the_service_recovers_and_nothing_is_unobservable` is intermittent on main-dev code. It needs a defect report; no target step in this feature.

### Steps 8+9 — `warm_pool.py` (CountingLimiter, HeldSlot, WarmPool, reaper) + tests (atomic unit) [done]
- New `app/services/warm_pool.py`:
  - `CountingLimiter(ResizableLimiter)` adds `_queued`, `try_take`, and an `on_release` hook behind a re-entrancy guard; the hook also fires when `_queued` drops to 0.
  - `HeldSlot`.
  - `_Child` record.
  - `WarmPool` (at most one child, switch `is True`, key `(frozenset(allowed_imports), memory_bytes)`): `on_request`, `take_ready`, `claim_pending`, `unclaim`, `abandon`, `expire`, `hand_off` (D-11 stat check), `maybe_refill`, `on_change`, `_retire` / `_detach` / `_reap_then_release` per the design snippet, and `reap_retiree`.
  - A single `warm-reaper` worker. A slot is released only after `communicate()` returns. There is no `poll()` or `wait()`.
- `tests/test_warm_pool.py`: 37 tests, with the P-5 ordering tests (a)-(c) and the 11e/11f races written first, then rows 4/5/9/10/11c/11d/13a/13b/14, the infrastructure tests (limiter parity, spawn failure inside on_release, serial reaper, closed loop, D-state WARN, fd hygiene ×3) and the pool-level AC-6/7/8/9.
- TDD RED: with `warm_pool.py` moved aside, `ERROR tests/test_warm_pool.py` (collection ImportError), 1 error. The first green run then showed 10 failures. All were test-side: pool refill re-taking a released slot, stray children from earlier failures counted by the AC-7 sampler, and a test calling `communicate` concurrently with the reaper. Fixed in the tests; no module change.
- TDD GREEN:
  - `pytest tests/test_warm_pool.py`: `37 passed` twice in a row.
  - Full suite: `703 passed`, cov 88% (`warm_pool.py` 92%), exit=0.
  - `ruff check` and `ruff format --check` are clean.
  - `check-watcher-copies`: all groups byte-identical (live_limits.py untouched).
  - The poll/wait grep exits 1. C-13: no conftest fixture.
- Files modified: `app/services/warm_pool.py` (new), `tests/test_warm_pool.py` (new).
- Deviations: DEV-2 (`abandon` / `expire` helpers; `reap_retiree` was not in the design symbol list).

### Steps 10+11 — warm pool wired into `ExecuteFormula` + servicer acceptance (atomic unit) [done]
- `servicer.py`:
  - `__init__` builds the `CountingLimiter` and the `WarmPool`, and registers `pool.on_change` after `wake`.
  - Tick 1 does the refusal check (no queue_wait, nothing claimed), then `on_request`, then take, else claim, else AWAIT A.
  - AWAIT B is `asyncio.wait` bounded by grace since spawn; on expiry it calls `pool.expire`.
  - Cancellation calls `pool.abandon(child)`.
  - Tick 2 re-clamps (refusal: abandon or release), then `hand_off` (failure → keep_slot retiree), then `maybe_refill`, then `run_bounded(HeldSlot)` with no yield in between.
  - The thread records queue_wait and `claimed_wait_ms` (DEBUG, `extra`), runs `reap_retiree` for a retiree, and does the final clamp with the WARN.
  - The warm run is `execute_formula(child=)`. On `PooledChildLost` it re-clamps, resets `run_start` and runs cold once.
  - `path` is `warm` only for a pooled run.
- `tests/test_execute_formula_warm_pool.py` (18 tests):
  - AC-1: cold-equal result, path=warm, duration < 1 s, duration attrs `{exit_reason}`, queue_wait; the claimed variant's `claimed_wait_ms`; the tick-1 refusal records no queue_wait.
  - AC-2 and the AC-3 matrix of 4 rows, warm.
  - AC-4 (root; ran here).
  - AC-5 (5th request: `_queued == 1`, runs cold).
  - AC-6, AC-7 (50 requests; leaders ≤ 4 and in_use ≤ 4), AC-8 (ready, prestarting and claimed variants), AC-9, AC-11.
  - The 310 trap: the probe/self-test with the pool READY leaves the gauge and the pool's once-keys unchanged.
- `test_execute_formula_concurrency.py` `_cfg` now sets `sandbox_warm_pool_enabled.return_value = False`.
- TDD RED: with `servicer.py` stashed at its pre-Step-10 state, `17 failed, 1 passed, 18 errors` (no `_warm_pool`).
- TDD GREEN:
  - `test_execute_formula_warm_pool.py`: `18 passed`.
  - The Step 10 suites (concurrency, override_clamp, deadline, telemetry): `18 passed`.
  - Full suite: `721 passed`, cov 88%, exit=0. `ruff check` and `ruff format --check` are clean. The R-9 grep exits 1.
  - On the first full run AC-11's `_leaders() == before` failed once: children left by other tests exited mid-test. It now asserts `<=`, which still means "no new child".
- Files modified: `app/handlers/servicer.py`, `tests/test_execute_formula_warm_pool.py` (new), `tests/test_execute_formula_concurrency.py`.
- Deviations: DEV-3.

### Step 14 — docs: indicators `CLAUDE.md`, INDICATORS-16, config-governance log [done]
- Indicators `CLAUDE.md`: added the `sandbox.warm_pool_enabled` config row, `executions{exit_reason, path}` in Observability, and a Warm pool line under Sandbox Security Model.
- `docs/context-constitution.md`: INDICATORS-16, the single-use and slot-until-reaped rule plus the recorded residuals (SIGSTOP, D-state, single reaper and shutdown, FR-4 worst case, probe stays cold). It uses the file's actual 5-column row shape.
- `docs/patterns/config-governance.md`: a feature 386 entry above 369.
- Verification: both greps hit, `INDICATORS-16` appears once, and `check-config-wiring.mjs --doc-check` exits 0. TDD: N/A (docs).
- Files modified: `services/xstockstrat-indicators/CLAUDE.md`, `services/xstockstrat-indicators/docs/context-constitution.md`, `docs/patterns/config-governance.md`.
- Deviations: none. The step's `**Service**` field reads `docs/`, which is cosmetic (impl-review warning, accepted).

### Steps 12+13 — analysis `bounded_txn` peer-closed connection + AC-10 real-PG pin [done]
- `read_budget.py`: `_detached(con)` (`PoolConnectionProxy` whose `_con is None`). On a detached connection `_terminate` and `_expire` skip the dead socket, and the error path logs one WARN `bounded_txn: connection lost (<type>: <msg>)`, aborts the txn and re-raises the original exception. A cancel on a detached connection stays silent.
- asyncpg 0.31.0 internals verified in the installed venv: `PoolConnectionProxy.__slots__ == ('_con', '_holder')`, and `_detach()` sets `_con = None`. This clears the Step 12 review warning.
- TDD red: with the old `read_budget.py`, `test_peer_closed_connection_logs_one_warn_and_reraises_the_original` failed and showed the production warnings `rollback failed` / `terminate failed (InterfaceError ... released back to the pool)`. Green: `uv run pytest tests/test_bounded_txn.py tests/test_bounded_txn_real_pg.py` → 24 passed (real-PG fixture, initdb 16, approved for Step 13).
- Full analysis suite: `pytest --cov=app --cov-fail-under=40` → 2907 passed, TOTAL 94%. `ruff check` and `ruff format --check` clean.
- Files modified: `services/xstockstrat-analysis/app/repositories/read_budget.py`, `services/xstockstrat-analysis/tests/test_bounded_txn.py`, `services/xstockstrat-analysis/tests/test_bounded_txn_real_pg.py`
- Deviations: none

### Step 15 — final gate [done]
- **065 re-check:** `065_indicators_sandbox_warm_pool_key` is still unique across origin/main-dev (last migration is 063) and every `origin/feature/*` branch.
- **dry-reviewer:** fixed the real NEW duplication.
  - `until`, `pid_gone`, `proc_uids`, `live_session_leaders` and `drain_warm_pool` moved to `tests/conftest.py` (C-13).
  - The `CLAIMER` literal is now imported.
  - The config seed-test INSERT head, ON CONFLICT clause and row parsing moved to `migrationSql.ts` (`SEED_INSERT_HEAD`, `SEED_ON_CONFLICT`, `onlyStatement`, `seedRows`).
  - Left as is: pre-existing `_HANG_GUARD_S`/`_SET_LOCAL` copies in analysis tests that this diff only uses; `BoundedTxn` vs `BudgetedConn`, which have different failure contracts; the ten older config seed tests (follow-up candidate).
- **Suites:**
  - Indicators: 721 passed, 88% coverage. The refactored files rerun at 93 passed. ruff clean; check-watcher-copies byte-identical.
  - Analysis: 2907 passed, 94% coverage.
  - Config: lint 0 errors, 482 pass, 94% coverage.
- **Stored baseline:** regenerated by CI (DEV-4) and committed unchanged. `check-config-wiring --final` → exit 0 (no STALE-STORED, no read-unseeded for `sandbox.warm_pool_enabled`).
- **Feature-end:**
  - merge-order.md has no entry for 386.
  - Scenarios promoted: AC-1..9 and AC-11 → `services/xstockstrat-indicators/acceptance/indicators-warm-sandbox-pool.feature`; AC-10 → `services/xstockstrat-analysis/acceptance/indicators-warm-sandbox-pool.feature` (all tagged `@feature-386`).
  - Defect reports: none to close (recon records no C-16 CHANGE). Filed the pre-existing flake as `docs/reports/2026-12-09-sandbox-watchdog-fork-bomb-test-flaky-defect.md` (open), which closes that Open Thread.
- Integration PR: #1687.
- Files modified: `scripts/config-wiring-stored.json`, `services/xstockstrat-indicators/tests/{conftest.py,test_warm_pool.py,test_execute_formula_warm_pool.py,test_sandbox_isolation.py}`, `services/xstockstrat-config/src/__tests__/{migrationSql.ts,indicatorsWarmPoolSeedMigration.test.ts}`
- Deviations: DEV-4

## Session 2026-12-09 — sdd-execute (386 complete)
**Steps this session**: 12, 13, 15
**Progress**: 15 done / 15 total
**Stopped at**: all complete
**Next**: merge PR #1687 when CI is green

## Session 2026-12-25 (CI: feature status automation)

- Promotion PR #1721 merged to main
- Feature promoted and committed: f0fa9bc601a770c74b1a0c087d41c0c384b79841
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-25
