# Implementation Spec: indicators-warm-sandbox-pool

**Status**: `complete`
**Created**: 2026-12-09
**Feature**: `docs/roadmap/features/386-indicators-warm-sandbox-pool/feature.md`
**Total Steps**: 15
**Feature Branch**: `feature/indicators-warm-sandbox-pool`

---

## Execution Summary

The feature is internal to the platform. Consumer surface is **None** (C-14, product spec): no UI or
Agent step is needed, by decision and not by omission. No proto change and no service schema
migration; one config seed (065). The order follows design.md § Chosen Approach and recon § Recommended Scope:

1. **Steps 1-3 (unit):** seed `indicators` / `sandbox.warm_pool_enabled` (config 065) with its
   reader `ConfigWatcher.sandbox_warm_pool_enabled()` and the seed and getter tests (C-05, C-18).
2. **Steps 4-5 (unit):** the `path` label on `indicators.sandbox.executions` only (D-5). Duration
   keeps `{exit_reason}` (380 @AC-4). The servicer passes `path="cold"` until Step 10.
3. **Steps 6-7 (unit):** the two-phase single-use child in `sandbox.py` (D-1, D-2, D-11, D-12).
   The cold path becomes `prestart` plus an immediate hand-off through the one `execute_formula`
   path. This step re-points the wrapper-order tests.
4. **Steps 8-9 (unit):** the new `app/services/warm_pool.py` (`CountingLimiter`, `HeldSlot`,
   `WarmPool`, reaper executor) and `tests/test_warm_pool.py`. The P-5 ordering tests and the
   R-9 / 11e / 11f race tests are written first (design § Open Risks).
5. **Steps 10-11 (unit):** wire the pool into `ExecuteFormula` (design § ExecuteFormula sequence,
   state table rows 1-16) and add the servicer-level acceptance tests.
6. **Steps 12-13 (unit):** analysis `bounded_txn` peer-closed-connection guards (FR-9, D-4, D-15)
   and the real-PG AC-10 test.
7. **Step 14:** docs (indicators `CLAUDE.md`, INDICATORS-16, the config-governance log).
8. **Step 15:** the final gate (065 re-check, config-wiring, stored baseline, `live_limits.py`
   byte-identity, the full suites, dry-reviewer).

**Design binding.** Chosen Approach, the state table (rows 1-16, 11a-11f, 13a-13c) and D-1..D-22
are followed as written. R-1..R-9 are not reopened. User rulings are recorded in `context.md`:
pool size 1 (O-19), switch default `false`, AC-7/8/9 amended in place, and FR-9 `CancelledError`
keeping the silent abort (O-20).

**Scenario coverage (C-15):**

| Scenario | Step(s) |
|---|---|
| AC-1 | 5 (label scope), 11 |
| AC-2 | 7 (cold), 11 (warm) |
| AC-3 | 7 (cold), 11 (warm) |
| AC-4 | 7 (phase A), 11 (ready child) |
| AC-5 | 11 |
| AC-6 | 9, 11 |
| AC-7 | 9, 11 |
| AC-8 | 9, 11 |
| AC-9 | 9, 11 |
| AC-10 | 13 |
| AC-11 | 3 (getter default), 11 |

Step 15 re-runs all of them.

**Cross-cutting constraints.**
- **Header propagation (§B):** no new outbound gRPC call, so not applicable.
- **Trading domain (§A):** no trading symbol is touched, so not applicable.
- **C-13 (test data):** the new tests use single-consumer inline literals: formula sources, the
  252-bar input of AC-1, and attack sources. `_fake_popen` keeps its existing home
  `tests/test_sandbox_isolation.py:65`, which three files already import (pre-existing; not moved).
  Formula input builders that gain a second consumer during execution move to
  `tests/conftest.py` in the same step.

### Assumptions (How to Act #1)

| # | Assumption | Basis |
|---|---|---|
| A-1 | `PooledChildLost` is defined in `sandbox.py`, not `warm_pool.py`. | `execute_formula` raises it and `warm_pool.py` imports `sandbox` (`prestart`, `_killpg`, `_parse_stat`). Defining it in `warm_pool.py` would create an import cycle. The design symbol list puts it under warm_pool; this changes placement only. |
| A-2 | `WarmPool.__init__(lim, cfg)` takes no loop. It captures `asyncio.get_running_loop()` on first use. | The design snippet shows `__init__(self, lim, cfg, loop)`. `IndicatorsServicer.__init__` is also built in sync tests (`tests/test_execute_formula_concurrency.py:132`). D-8 already forbids filling in `__init__`. |
| A-3 | The cold path (`child=None`) prestarts with no ready pipe. Only `pooled=True` creates the ready fd. | D-2 requires the cold path to be prestart plus an immediate hand-off. A ready byte nobody waits for adds an fd for nothing. `test_sandbox_watchdog.py:177-180` (memory_bytes=0) then still sees no `os.write(`. |
| A-4 | `claimed_wait_ms` is logged at DEBUG with `extra={"claimed_wait_ms": …}`. | FR-8 says "logged" but names no level. An INFO line on every claim would be per-request noise. |
| A-5 | No `scripts/config-heal/catalog.tsv` row is added for the new key. | design.md names `063:1-19` as the template, and 369's `pipeline.evaluation_enabled` (063) has no catalog row (`grep -c evaluation_enabled scripts/config-heal/catalog.tsv` → 0). The product spec's "reader-catalog columns like 041:124-128" is read as the column set of the seed rows. Step 15's config-wiring diff is the check. |
| A-6 | `_terminate` on a detached proxy skips only `self._con.terminate()`. It still sets `terminated` and fires `on_terminate`. `_expire` on a detached proxy is a full no-op. | D-15 (authoritative over design.md's shorter "no-op" wording); FR-9 says "the `on_terminate` hook behaving as it does for a terminated connection today". |
| A-7 | The DO staging soak (O-17) and the pool-size revisit (O-19) are post-merge operator gates, not execute steps. Step 14 documents them. | Neither can run before the integration PR merges and deploys. A blocking step would stall `/sdd-execute`'s integration PR. |

## Step Dependencies

- **Steps 1, 2 and 3 land together.** Trigger (§C): a seeded config key needs its reader step
  (Step 2) and the wiring/seed tests (Step 3) in the same unit. The unit stays on the backend
  surface; it spans `xstockstrat-config` (seed test) and `xstockstrat-indicators` (getter). Step 3
  [test] covers Steps 1-2.
- **Steps 4 and 5 land together.** Trigger: Step 4 changes the signature of
  `record_sandbox_execution` (a new required `path`, D-5). The existing callers are
  `tests/test_telemetry_allowlist.py:54` and `tests/test_telemetry_duration_buckets.py:36-64`, and
  the exact-attribute assertions in `tests/test_sandbox_telemetry.py:19-35` turn red until Step 5
  re-points them. Step 5 [test] covers Step 4.
- **Steps 6 and 7 land together.** Trigger: Step 6 moves the request out of the script and adds
  the `-c` argv. This turns the wrapper-text and order tests red until Step 7 re-points them:
  `test_sandbox_isolation.py:375-401,441-447`, `test_sandbox_primitives.py:128-155` and
  `test_sandbox_watchdog.py:128-143,176-180`. Step 7 [test] covers Step 6.
- **Steps 8 and 9 land together** (fails.md 2026-12-01, 310 "split service/test cannot show an
  honest RED"). Step 8 is a new module with no production caller yet, so its only behaviour
  assertions are Step 9's. Step 8 requires Step 6 (`sandbox.prestart`, `SandboxChild`).
- **Steps 10 and 11 land together** (same ledger rule). Step 10 requires Steps 2, 4, 6 and 8.
- **Steps 12 and 13 land together** (same ledger rule). They are independent of Steps 1-11 and
  may run in any position. They are placed after the indicators chain so the indicators work stays
  contiguous.
- Step 14 requires Steps 1-13 (it documents the final symbols).
- Step 15 requires Steps 1-14.
- **Post-merge, not steps (A-7):**
  - Enable `indicators.sandbox.warm_pool_enabled=true` on staging only after deploy.
  - O-17 gate: compare DO end-to-end `queue_wait + duration` p50 over 24 h before and after
    (Grafana). If p50 does not halve at a warm share of at least 50 %, the decision returns to
    the operator.
  - O-19: revisit the pool size from the logged ready-child RSS and the warm share.
  - Watch the FR-9 "connection lost" WARN after deploy (recon R9).
  - These stay in `context.md` § Open Threads.
- **Consumer surface: None** (internal/platform-only). Every `ExecuteFormula` caller benefits
  through the unchanged contract.

---

### Step 1 — migration: seed `indicators` / `sandbox.warm_pool_enabled` (config 065)

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/migrations/065_indicators_sandbox_warm_pool_key.up.sql` — create
- `services/xstockstrat-config/migrations/065_indicators_sandbox_warm_pool_key.down.sql` — create

**Reviewers**:
- DBA: migration NNN numbering (no gaps, no conflicts), the up+down pair, run-order compliance with `scripts/db-migrate.sh`.
- `xstockstrat-config` service owner: config key naming, environment / global-per-user scoping, WatchConfig stream stability.

**Codebase Evidence**:
- `ls services/xstockstrat-config/migrations | tail` → the last pair is `063_analysis_evaluation_keys.{up,down}.sql`.
- Checking `git ls-tree` on every `origin/feature/*` and `origin/main-dev` (this session, tree `7bdc139`) found exactly one `064_*`: `064_marketdata_warm_ttl.{up,down}.sql` on `origin/feature/marketdata-warm-set-ttl-prune` (383). No `065_*` exists anywhere, so **065 is free**. Step 15 re-checks it.
- Up template: `063_analysis_evaluation_keys.up.sql:1-19`.
  - Header `-- Stored keys are namespace-relative (045 CHECK).`
  - Columns `(namespace, key, value_type, value_data, description, default_value, consuming_service, updated_by, environment, user_id)`.
  - Bool rows `'bool', 'true' … 'true'`; one tuple each for `'staging'` and `'production'`, `user_id` NULL.
  - Ends `ON CONFLICT (namespace, key, environment, COALESCE(user_id, '')) DO NOTHING;`.
- Down template: `058_marketdata_bars_miss_backoff.down.sql`. It is a single `DELETE … WHERE namespace AND key AND environment IN (...) AND user_id IS NULL AND updated_by = '<actor>' AND value_data = '<seed>'`, which never deletes an operator-changed row.
- Code default `false` matches the seed (product spec § Config Key Changes; operator ruling 2026-12-09).

**Lands with**: `Step 2, Step 3`

**TDD**: `N/A (migration: non-code-bearing)`

**Covers**: —

**Instructions**:
1. Create `065_indicators_sandbox_warm_pool_key.up.sql`:
   - Header: two comment lines in the 063 shape, naming feature `indicators-warm-sandbox-pool`.
   - One `INSERT INTO config.config_values (...)` with two tuples. Each tuple uses:
     - namespace `'indicators'`
     - key `'sandbox.warm_pool_enabled'` (relative; never `indicators.sandbox.…`)
     - `value_type 'bool'`, `value_data 'false'`, `default_value 'false'`
     - `consuming_service 'xstockstrat-indicators'`
     - `updated_by 'system:config-migration-feature-indicators-warm-sandbox-pool'`
     - environments `staging` and `production`, `user_id NULL`
   - End with the `ON CONFLICT … DO NOTHING` line.
   - Description, identical in both tuples, with no single quotes inside. It must say:
     - this is the kill switch of the sandbox warm pool (feature 386);
     - when true, at most one single-use sandbox child is pre-started (numpy/pandas imported, UID dropped) and handed the next formula;
     - when false, or when the row is missing, every ExecuteFormula takes the cold path;
     - it is read fresh before each pre-start and hand-off;
     - turning it off retires ready and pre-starting children without a restart.
2. Create `065_indicators_sandbox_warm_pool_key.down.sql`, modelled on `058_…down.sql`. Include one comment line that the outer parentheses and `value_data` guard keep an operator-changed row. Then `DELETE FROM config.config_values WHERE namespace = 'indicators' AND key = 'sandbox.warm_pool_enabled' AND environment IN ('staging', 'production') AND user_id IS NULL AND updated_by = 'system:config-migration-feature-indicators-warm-sandbox-pool' AND value_data = 'false';`.
3. Do not add a `scripts/migration-assertions/` file. An insert-if-absent seed needs none; Step 15 reads the existing `config-*` assertions for absolute counts.

**Verification**:
```
ls services/xstockstrat-config/migrations/065_indicators_sandbox_warm_pool_key.up.sql services/xstockstrat-config/migrations/065_indicators_sandbox_warm_pool_key.down.sql
grep -c "'indicators.sandbox.warm_pool_enabled'" services/xstockstrat-config/migrations/065_indicators_sandbox_warm_pool_key.up.sql   # must print 0 (relative key only)
grep -c "'sandbox.warm_pool_enabled', 'bool', 'false'" services/xstockstrat-config/migrations/065_indicators_sandbox_warm_pool_key.up.sql   # must print 2
# read both: the down deletes exactly the seeded rows (namespace, key, envs, user_id IS NULL, updated_by, value_data)
```
Offline only; the real apply/rollback runs in CI.

---

### Step 2 — service: `ConfigWatcher.sandbox_warm_pool_enabled()`

**Status**: `done`
**Service**: `xstockstrat-indicators`
**Files**:
- `services/xstockstrat-indicators/app/config/watcher.py` — modify

**Reviewers**: `xstockstrat-indicators` service owner — formula sandboxing, numeric precision, timeout enforcement (`indicators.sandbox.timeout_ms`), no side-effects from formula execution

**Codebase Evidence**:
- Sandbox getters `app/config/watcher.py:76-94`. `sandbox_max_concurrent()` at `:90-91` and `sandbox_startup_grace_ms()` at `:93-94` are **methods** (read per call), while timeout/memory/allowed_imports are properties.
- `WatchCore.get_bool(key, default=False)` is at `app/config/watch_core.py:223-224` and returns `self._typed(key, default, "bool_val")`. That is presence-aware: a missing row or a type mismatch yields the default.
- `scripts/config-wiring.json:103` maps `services/xstockstrat-indicators/app/config/watcher.py:self` → `"indicators"`, so a `self.get_bool("sandbox.warm_pool_enabled", …)` read is attributed with no wiring-map edit.
- `tests/test_config_read_classification.py:18-21` scans only `get_int/get_float/get_str` (recon), so a `get_bool` read needs no classification entry.

**Config-key contract (C-05)**:
- namespace `indicators`, key `sandbox.warm_pool_enabled`, `value_type` `bool`, code default `False`.
- reader `app/config/watcher.py:ConfigWatcher.sandbox_warm_pool_enabled`.
- seed `services/xstockstrat-config/migrations/065_indicators_sandbox_warm_pool_key.up.sql` (Step 1).
- live mechanism: the `WatchConfig` snapshot, read fresh by `WarmPool` before each pre-start and each hand-off, and in `on_change`. Never cached at init.

**Lands with**: `Step 1, Step 3`

**TDD**: `red-green required` (RED = Step 3's getter tests fail with `AttributeError` / wrong value before this edit)

**Covers**: —

**Instructions**:
1. After `sandbox_startup_grace_ms` (`watcher.py:93-94`), add the method `def sandbox_warm_pool_enabled(self) -> bool: return self.get_bool("sandbox.warm_pool_enabled", default=False)`.
2. Make it a method, not a property: D-7, and callers test `is True`, so a `MagicMock` double never enables the pool.
3. Add no comment beyond what the Litmus allows. The key and default are visible in code.

**Verification**:
```
cd services/xstockstrat-indicators && ruff check . && ruff format --check .
grep -n "def sandbox_warm_pool_enabled" services/xstockstrat-indicators/app/config/watcher.py
```
(The behaviour run belongs to the unit with Step 3.)

---

### Step 3 — test: seed-migration shape + getter default/stored resolution

**Status**: `done`
**Service**: `xstockstrat-config`, `xstockstrat-indicators`
**Files**:
- `services/xstockstrat-config/src/__tests__/indicatorsWarmPoolSeedMigration.test.ts` — create
- `services/xstockstrat-indicators/tests/test_config_watcher.py` — modify

**Reviewers**:
- `xstockstrat-config` service owner: config key naming, environment / global-per-user scoping.
- `xstockstrat-indicators` service owner: formula sandboxing, timeout enforcement.

**Codebase Evidence**:
- Seed-test template: `services/xstockstrat-config/src/__tests__/analysisEvaluationKeysSeedMigration.test.ts:1-60`. It uses `findOne(SUFFIX, ext)` and `splitStatements` from `./migrationSql`, plus the `HEAD` / `CONFLICT` / `ROW` regex, the "one statement" check, the per-environment tuple check and the non-empty description check.
- Config test runner `services/xstockstrat-config/package.json:11-12`: `"test": "tsc && node --test dist/__tests__/*.test.js"`, and `test:coverage` uses c8 40 % lines.
- Getter test patterns: `tests/test_config_watcher.py:136-145` (parametrised `snapshot_watcher(**{key: stored})`) and `:148-166` (`test_sandbox_getters_resolve_relative_rows`). `snapshot_watcher` is imported from `tests/conftest.py`.
- C-13: the key and value literals are single-consumer per file, so they stay inline.

**Lands with**: `Step 1, Step 2`

**TDD**: `red-green required`

**Covers**: `AC-11` (getter leg: no stored row reads `False`)

**Instructions**:
1. `indicatorsWarmPoolSeedMigration.test.ts`, mirroring `analysisEvaluationKeysSeedMigration.test.ts`:
   - Constants: `SUFFIX = '_indicators_sandbox_warm_pool_key'`, `ACTOR = 'system:config-migration-feature-indicators-warm-sandbox-pool'`, and the same `HEAD` / `CONFLICT`.
   - The `ROW` regex uses namespace `'indicators'` and consuming service `'xstockstrat-indicators'`.
   - Assert that the up is exactly one INSERT and ends `ON CONFLICT … DO NOTHING`.
   - Assert exactly two tuples, `sandbox.warm_pool_enabled/bool/false/false`, for `production` and `staging`, each with a non-empty description.
   - Assert that the key does not start with `indicators.`.
   - Assert that the down is one DELETE whose text contains `updated_by = '<ACTOR>'` and `value_data = 'false'`.
2. `test_config_watcher.py`: add `test_warm_pool_switch_defaults_false_and_reads_stored_relative_row`, parametrised over:
   - no row → `False` (AC-11 getter leg)
   - stored `True` → `True`
   - stored `False` → `False`
   - a prefixed row `indicators.sandbox.warm_pool_enabled=True` → `False` (the relative key only)

   Build each case with `snapshot_watcher(**{key: stored})`.

**Verification**:
```
cd services/xstockstrat-config && pnpm run lint && pnpm run test:coverage
cd services/xstockstrat-indicators && pytest tests/test_config_watcher.py -q && pytest --cov=app --cov-fail-under=50 -q
cd services/xstockstrat-indicators && ruff check . && ruff format --check .
node scripts/check-config-wiring.mjs --declared-migration services/xstockstrat-config/migrations/065_indicators_sandbox_warm_pool_key.up.sql --json | grep -c '"fail": true'   # expect 0 except a STALE-STORED line, cleared in Step 15
```
C-13: the literals are single-consumer and inline (compliant), so no conftest addition. Confirm with `grep -n "conftest" services/xstockstrat-indicators/tests/test_config_watcher.py`, which shows only the existing `snapshot_watcher` import.

---

### Step 4 — service: `path` label on `indicators.sandbox.executions` only

**Status**: `done`
**Service**: `xstockstrat-indicators`
**Files**:
- `services/xstockstrat-indicators/app/telemetry.py` — modify
- `services/xstockstrat-indicators/app/handlers/servicer.py` — modify (the one call site)

**Reviewers**: `xstockstrat-indicators` service owner — formula sandboxing, numeric precision, timeout enforcement, no side-effects from formula execution

**Codebase Evidence**:
- `app/telemetry.py:400` `KEY_EXIT_REASON = "exit_reason"` (the attribute-key constant pattern).
- `app/telemetry.py:404-406` `_SANDBOX_EXECUTIONS` counter; `:407-412` `_SANDBOX_DURATION`.
- `app/telemetry.py:472-476`: `record_sandbox_execution(exit_reason, seconds)` builds one `attrs = {KEY_EXIT_REASON: exit_reason}` and passes it to **both** the counter and the duration (recon R8). A naive edit would therefore label the duration too and break 380 @AC-4.
- Sole production caller: `app/handlers/servicer.py:384` `record_sandbox_execution(exit_reason, run_seconds)`.
- Test callers: `tests/test_telemetry_allowlist.py:54`; `tests/test_telemetry_duration_buckets.py:36,42,43,51,57,64`; `tests/test_sandbox_telemetry.py:19-35` (exact-dict `_count`/`_samples`).

**Lands with**: `Step 5`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Add `KEY_PATH = "path"` next to `KEY_EXIT_REASON`.
2. Change the signature to `record_sandbox_execution(exit_reason: str, seconds: float, path: str) -> None`, with **no default** (D-5).
   - The counter gets `{KEY_EXIT_REASON: exit_reason, KEY_PATH: path}`.
   - The duration keeps `{KEY_EXIT_REASON: exit_reason}` exactly.
   - Extend the docstring with `path: warm | cold`.
3. `servicer.py:384`: pass `path="cold"`. Step 10 replaces it with the computed path.

**Verification**:
```
cd services/xstockstrat-indicators && ruff check . && ruff format --check .
grep -n "record_sandbox_execution(" services/xstockstrat-indicators/app/handlers/servicer.py   # one call, with path=
```
(The behaviour run belongs to the unit with Step 5.)

---

### Step 5 — test: executions carries `path`, duration stays `{exit_reason}`

**Status**: `done`
**Service**: `xstockstrat-indicators`
**Files**:
- `services/xstockstrat-indicators/tests/test_sandbox_telemetry.py` — modify
- `services/xstockstrat-indicators/tests/test_telemetry_allowlist.py` — modify (`:54`)
- `services/xstockstrat-indicators/tests/test_telemetry_duration_buckets.py` — modify (`:36-64`)

**Reviewers**: `xstockstrat-indicators` service owner — formula sandboxing, timeout enforcement

**Codebase Evidence**:
- `tests/test_sandbox_telemetry.py:19-35`: `_count`/`_samples` filter `dict(p.attributes) == attrs`; `test_ac37_timeout_counted_and_warned_with_rpc_ok` asserts `_count(…executions, exit_reason="timeout") == 1`. That turns red once the counter carries `path`.
- `tests/test_telemetry_allowlist.py:32-39` `MIN_INSTRUMENTS` and the forbidden-key set at `:20-31`. `path` is not forbidden.

**Lands with**: `Step 4`

**TDD**: `red-green required`

**Covers**: `AC-1` (label scope: `path` on executions, duration attributes exactly `{exit_reason}`)

**Instructions**:
1. `test_sandbox_telemetry.py`: update the existing executions assertions to include `path="cold"` (the servicer's cold path).
2. Add `test_path_labels_executions_but_never_duration`:
   - Call `telemetry.record_sandbox_execution("success", 0.2, "warm")` and assert the executions data point `{exit_reason: success, path: warm}` == 1.
   - Assert every `indicators.sandbox.duration` data point has attribute keys exactly `{"exit_reason"}` (380 @AC-4, design § Tests → AC-1).
3. `test_telemetry_allowlist.py:54` and `test_telemetry_duration_buckets.py`: pass `"cold"` as the third argument at each call. The bucket assertions are unchanged.

**Verification**:
```
cd services/xstockstrat-indicators && pytest tests/test_sandbox_telemetry.py tests/test_telemetry_allowlist.py tests/test_telemetry_duration_buckets.py tests/test_telemetry_instruments.py -q
cd services/xstockstrat-indicators && pytest --cov=app --cov-fail-under=50 -q && ruff check . && ruff format --check .
```
C-13: no domain fixture (metric literals only). Check with `grep -n "conftest" <touched tests>`, which shows no new import.

---

### Step 6 — service: two-phase single-use sandbox child (`prestart` + hand-off)

**Status**: `done`
**Service**: `xstockstrat-indicators`
**Files**:
- `services/xstockstrat-indicators/app/services/sandbox.py` — modify

**Reviewers**: `xstockstrat-indicators` service owner — formula sandboxing, numeric precision, timeout enforcement (`indicators.sandbox.timeout_ms`), no side-effects from formula execution

**Codebase Evidence** (recon § Codebase Map, re-confirmed this session at `7bdc139`; `git diff f1044f8 HEAD -- services/` is empty):
- `_SANDBOX_WRAPPER` `:549-685`, in phase order:
  - allow-set `:557-567` → eager import + lazy-attr pass `:572-583` → restricted builtins `:590-601`
  - → `gettempdir()` `:608-609` → `{drop_uid}` `:614` → NO_NEW_PRIVS `:617` → `import pyseccomp` `:620`
  - → VmData baseline + `/proc/self/status` fd `:624-625` → RLIMIT_DATA `:626-628` → `{handoff}` `:629`
  - → CPU/NPROC/FSIZE/NOFILE `:630-633` → `json.loads` `:636-637` → seccomp load `:641-647`
  - → `exec(source)` `:667` → `_status` `:649`, `:671-683`.
- `execute_formula` `:719-916`:
  - signature `:719-728` (`source, input_data, allowed_imports, timeout_ms, memory_bytes, params, max_concurrent, grace_ms`); rlimits `:737-739`
  - handoff pipe + `_HandoffReader(r, hr)` `:741-748`; `nonce` `:749`; `.format(...)` `:751-766`
  - `oom_before` `:770` and `start` `:771`
  - `Popen([sys.executable, "-"], stdin/stdout/stderr=PIPE, text=True, env=_sandbox_env(), start_new_session=True, pass_fds=(w,) …)` `:773-782`; `os.close(w)` `:783-785`
  - `_set_oom_score_adj` `:786`; deadline `:787`
  - `communicate(input=data, timeout=tick)` loop `:791-834`; `reader.poll()` **only** in the `TimeoutExpired` branch `:801-805` (D-12 gap)
  - classifier `:851-894` (INDICATORS-14); `finally: _killpg(proc)` `:913`; `reader.close()` `:915-916`.
- Reused unchanged: `_sandbox_env` `:162`, `_child_headroom` `:181`, `_parse_stat` `:205`, `_first_time` `:223`, `_HandoffReader` `:272` (states `_PENDING/_ARMED/_ABSENT/_MALFORMED` `:249`), `_set_oom_score_adj` `:476`, `_split_status` `:692`, `_killpg` `:705-716` (its `returncode is None` guard permits killing an unreaped idle child).
- `sandbox_probe.py:24-33` imports `_DROP_UID, _HANDOFF, _VMDATA_PROBE, _child_headroom, _parse_handoff, _parse_status, _sandbox_env, _warn_unobservable_once`. All must keep their names. `_self_test` (`sandbox_probe.py:327-335`) calls `execute_formula("result = {}", {}, [])`, which stays on the cold path (D-6).

**Lands with**: `Step 7`

**TDD**: `red-green required`

**Covers**: —

**Instructions** (D-1, D-2, D-11, D-12; R-4 forbids a stdout readiness marker):
1. **Split the wrapper.** The script holds only request-independent values: allow-set, safe builtins, `drop_uid`, the vmdata probe, the seccomp allow-set, and fd numbers. It holds no source, input, params, nonce or rlimit numbers. The script runs:
   - **Phase A:** the existing allow-set → eager import → restricted builtins → `gettempdir` → `{drop_uid}` → NO_NEW_PRIVS → `import pyseccomp`. Then `{ready}`, which writes one byte to the ready fd and closes it (an empty string when no ready fd). Then read all of stdin to EOF (`sys.stdin.read()`). Empty stdin → `os._exit(0)` without running anything.
   - **Phase B:** parse the first stdin line as the header JSON `{memory_bytes, hr, cpu, nproc, nonce}` and the rest as the payload JSON `{source, data, params}`. This happens **before** the VmData baseline probe (D-1). Then the existing VmData baseline → status fd → RLIMIT_DATA (from the header's `memory_bytes` + `hr`) → `{handoff}` H1 → CPU/NPROC/FSIZE/NOFILE (header values) → seccomp load → `exec` → `_status(nonce)`.
   - The existing order invariants stay: INDICATORS-7, -8, -10 and -11; `import pyseccomp` before RLIMIT_NPROC; H1 written before seccomp and closed before `exec`.
2. **Add `@dataclass class SandboxChild`** with fields: `proc: subprocess.Popen`, `handoff_r: int` (-1 when there is no cap), `ready_r: int` (-1 when not pooled), `allowed_imports: tuple`, `cfg_memory_bytes: int`.
3. **Add `prestart(allowed_imports, memory_bytes, *, pooled: bool) -> SandboxChild`.**
   - Create the H1 pipe when `memory_bytes > 0`, and the ready pipe only when `pooled` (A-3). Both read ends are non-blocking.
   - `Popen([sys.executable, "-c", script], stdin/stdout/stderr=PIPE, text=True, env=_sandbox_env(), start_new_session=True, pass_fds=<only this child's write ends>)`.
   - Close the parent's write ends immediately after `Popen`, as at `:783-785` (D-11).
   - Call `_set_oom_score_adj(proc.pid)`.
   - No `poll()` and no `wait()`: `communicate()` stays the only reaper (insight 4258).
4. **`execute_formula(..., child: SandboxChild | None = None)`.**
   - With `child=None`, call `prestart(allowed_imports, memory_bytes, pooled=False)` and hand off immediately. This is the one code path (D-2).
   - At hand-off:
     - compute `hr = _child_headroom(memory_bytes)` and the rlimits from the **request** values;
     - build `_HandoffReader(child.handoff_r, hr)` when `handoff_r >= 0`;
     - generate `nonce`;
     - anchor `oom_before`, `start` and the deadline **at hand-off**, not at `Popen` (R3);
     - send `header + "\n" + payload` as `communicate(input=…)`.
   - The watch loop, the classifier and the `finally` (killpg, reader close) are unchanged.
5. **D-12 drain.** After `communicate()` returns, drain `reader.poll()` until it leaves `_PENDING`. EOF is certain once the child is reaped.
6. **Add `class PooledChildLost(Exception)`** (A-1). `execute_formula` raises it only when it was given a pool child (`child is not None`), the reader state is `_ABSENT`, `status is None` and `returncode != 0`. That means the child died before H1 and no formula ran. The `finally` still runs `_killpg` and closes the reader. A cold run never raises it, so the retry cannot loop.
7. **Keep every exported name used by `sandbox_probe.py:24-33`.** Add no comment that narrates the mechanism. One ≤ 2-line comment is allowed on the header-before-baseline ordering, because it is load-bearing.

**Verification**:
```
cd services/xstockstrat-indicators && ruff check . && ruff format --check .
cd services/xstockstrat-indicators && python -c "from app.services import sandbox, sandbox_probe; assert sandbox.execute_formula('result = {\"v\": 1}', {}, ['math']).success"
```
(The full behaviour run belongs to the unit with Step 7.)

---

### Step 7 — test: two-phase child on the cold path; re-point wrapper-order tests

**Status**: `done`
**Service**: `xstockstrat-indicators`
**Files**:
- `services/xstockstrat-indicators/tests/test_sandbox_isolation.py` — modify (`_fake_popen` `:65-79`, `:375-401`, `:441-447`, new tests)
- `services/xstockstrat-indicators/tests/test_sandbox_primitives.py` — modify (`:128-155`)
- `services/xstockstrat-indicators/tests/test_sandbox_watchdog.py` — modify (`:128-143`, `:150`, `:176-180`)

**Reviewers**: `xstockstrat-indicators` service owner — formula sandboxing, timeout enforcement, no side-effects from formula execution

**Codebase Evidence**:
- `_fake_popen(captured, …)` `test_sandbox_isolation.py:65-79` records `captured["wrapped"]` from `communicate(input=…)` and `captured["kwargs"]`. It is imported by `test_sandbox_primitives.py:17` and `test_sandbox_watchdog.py:20`.
- The order assertions that move to the argv script are `test_sandbox_isolation.py:392-401`, `test_sandbox_primitives.py:146-155` and `test_sandbox_watchdog.py:132-143`.
- `test_sandbox_watchdog.py:177-180` asserts `not captured["kwargs"].get("pass_fds")` for `memory_bytes=0`. D-17 re-points it to "no H1 fd".
- The root-only distinct-UID tests are `skipif(os.geteuid() != 0)` (`test_sandbox_isolation.py:160,167`). CI runs non-root (fails.md 2026-10-07 indicators-sandbox-os-isolation).
- The real-sandbox helper is `_run(...)` in `test_sandbox_isolation.py` (`:83-95` usage). The conftest `_reset_sandbox_once_flags` (`tests/conftest.py:230-236`) is autouse.

**Lands with**: `Step 6`

**TDD**: `red-green required`

**Covers**: `AC-2` (cold leg), `AC-3` (cold leg), `AC-4` (phase A)

**Instructions**:
1. `_fake_popen`:
   - Also record `captured["script"]` from argv (`args[0][2]` when `args[0][1] == "-c"`).
   - Keep `captured["wrapped"]` as the stdin input (now header + payload).
   - Re-point the order and format assertions to read from `captured["script"]`, plus the header JSON for the rlimit numbers. For example, CPU and NPROC are now header values, so assert `json.loads(header)["nproc"] == 48` in place of the old `setrlimit(…, (48, 48))` literal.
   - Add `"sys.stdin.read()"` to each order list after `import pyseccomp` and before `VmData:`.
2. `test_sandbox_watchdog.py:176-180`: assert no H1 write end is passed and `"H1 "` is absent from the script. Do not assert that `pass_fds` is empty.
3. New real-sandbox tests in `test_sandbox_isolation.py`:
   - `test_cold_child_is_single_use` (AC-2 cold leg): F1 sets `LEAK = 42`; F2 reads `LEAK` and fails `runtime_error` with `LEAK` in stderr. F1's pid, captured by wrapping `sandbox.prestart`, has no `/proc/<pid>` when F2 starts.
   - `test_cold_attack_matrix` (AC-3 cold leg), parametrised over the 4 rows of the AC-3 outline:
     - `/proc/1/environ` → `runtime_error`
     - `import socket` → `import_blocked`
     - 512 MiB at `memory_bytes=134217728` → `memory_exceeded`
     - infinite loop at `timeout_ms=1000` → `timeout`
   - `test_prestarted_child_has_dropped_uid_before_handoff` (AC-4 phase A; `skipif` non-root):
     - `prestart(["numpy","pandas"], 128 MiB, pooled=True)`, wait for the ready byte, then read `/proc/<pid>/status` `Uid:`.
     - Real and effective uid must be 65534.
     - Then retire it: `_killpg` + `communicate()`.
   - `test_header_parsed_before_baseline`: in the script text, `json.loads(` of the header comes before `VmData:`.
   - `test_empty_stdin_runs_nothing`: `prestart(..., pooled=True)` then `communicate()` with no input → exit 0, no `__STATUS__` line.
   - `test_pooled_child_holds_only_its_own_fds` (300 @AC-12): with two prestarted children A and B, `/proc/<A>/fd` resolves no pipe inode of B's H1 or ready write end.
4. Keep all existing assertions not named above byte-identical.

**Verification**:
```
cd services/xstockstrat-indicators && pytest tests/test_sandbox_isolation.py tests/test_sandbox_primitives.py tests/test_sandbox_watchdog.py tests/test_sandbox.py tests/test_sandbox_deadline.py tests/test_sandbox_probe.py tests/test_fundamentals_formula.py -q -rs
cd services/xstockstrat-indicators && pytest --cov=app --cov-fail-under=50 -q && ruff check . && ruff format --check .
```
`-rs` lists the root-only skips. Under CI (non-root) the AC-4 test is skipped and recorded; Step 11 runs it as root where the executor is root (`id -u` = 0 in the spec session).

C-13: the attack and formula sources are single-consumer inline literals. `_fake_popen` keeps its existing home; it is extended there and not duplicated. Check with `grep -n "def _fake_popen" services/xstockstrat-indicators/tests/*.py`, which shows exactly 1 hit.

---

### Step 8 — service: `app/services/warm_pool.py` (CountingLimiter, HeldSlot, WarmPool, reaper)

**Status**: `done`
**Service**: `xstockstrat-indicators`
**Files**:
- `services/xstockstrat-indicators/app/services/warm_pool.py` — create

**Reviewers**: `xstockstrat-indicators` service owner — formula sandboxing, numeric precision, timeout enforcement, no side-effects from formula execution

**Codebase Evidence**:
- `app/config/live_limits.py:12-73` has `ResizableLimiter`:
  - `__init__(limit_fn)`, `limit` property, `in_use`, `_waiters` deque;
  - `acquire()` loops while `in_use >= limit_fn()` on waiter futures;
  - `release()` → `in_use -= 1; wake()`.

  `run_bounded(lim, executor, fn)` calls `await lim.acquire()`, submits to the executor, and its `_done` does `loop.is_closed() or loop.call_soon_threadsafe(lim.release)` (`:67-70`) behind `asyncio.shield`.
- `live_limits.py` is guarded byte-identical across three services (`scripts/check-watcher-copies.py:25-28` group `py-limits`), so subclassing is the only allowed extension (R-2, D-10).
- `sandbox.prestart` / `SandboxChild` / `_killpg` / `_parse_stat` / `_first_time` come from Step 6 and `sandbox.py:205,223,705`.
- No pool, prefork or forkserver precedent exists in indicators (recon § Not found), so the module is new.
- `WatchCore.on_change` (`watch_core.py:92-94`) fires callbacks on the event loop, on version change, with no key diff (recon), and logs a callback exception (`:111`).

**Lands with**: `Step 9`

**TDD**: `red-green required`

**Covers**: —

**Instructions**: implement exactly design.md § Pool, § State table rows 1-16 / 11a-11f / 13a-13c, § Reap ownership, and the quoted `_retire` / `_reap_then_release` / `_cold_job` snippet (D-16, D-20..D-22).

1. **`CountingLimiter(ResizableLimiter)`** (D-10):
   - `_queued` counts callers inside `super().acquire()` (incremented around the await in `try/finally`).
   - `try_take()`: `in_use < limit and _queued == 0` → `in_use += 1`, return True.
   - `release()`: `super().release()`, then `on_release()` behind a re-entrancy guard that suppresses only the nested hook, never the decrement.
   - `on_release` defaults to a no-op.
2. **`HeldSlot(lim)`**: `async acquire()` is a no-op and `release()` calls `lim.release()`. Pass it to `run_bounded` so the slot already held is not re-acquired (R-7).
3. **`_Child` record**: `sandbox: SandboxChild`, `state ∈ {PRESTARTING, READY, CLAIMED, HANDED, RETIRED}`, `slot_owner ∈ {POOL, CLAIMER}`, `ready_fut` (an `asyncio.Future`), `spawned_at` (monotonic), `key = (frozenset(allowed_imports), cfg memory_bytes)` (D-13), `stdout_watched`.
4. **`WarmPool(lim, cfg)`** (A-2: the loop is captured on first use).
   - `_reaper = ThreadPoolExecutor(max_workers=1, thread_name_prefix="warm-reaper")`.
   - At most one pooled child (D-8, O-19). It exists only while `cfg.sandbox_warm_pool_enabled() is True`.
   - Methods: `on_request()` (clears backoff), `take_ready()`, `claim_pending()`, `unclaim()` (runs `_stale`; if stale → `_retire(release)`), `hand_off(child)`, `maybe_refill()`, `_retire(child, keep_slot)`, `_reap_then_release(child)`, `_detach(child)`, `_stale(child)`, `on_change(*_)`.
   - **`hand_off`:**
     - `/proc/<pid>/stat` state ∉ {T,t,Z,X} via `_parse_stat` (D-11; on failure → row 14 `_retire(keep_slot)`);
     - `remove_reader(stdout)`;
     - remove the child from the pool set **before** returning (D-16).
   - **`maybe_refill()`** runs on hand-off, on slot release (via `lim.on_release`) and when `_queued` drops to 0.
     - It does nothing unless: the switch `is True`, the pool is empty, there is no backoff, and `lim.try_take()` succeeds.
     - It calls `sandbox.prestart(allowed_imports, cfg.sandbox_memory_bytes, pooled=True)` on the loop thread.
     - It registers `add_reader(ready_r)`: 1 byte → READY (row 3); EOF → row 5 with backoff.
     - On READY it registers `add_reader(stdout)`: readable → row 5 without backoff.
     - If `Popen` raises: release the `try_take` slot, set backoff, and log one WARN (row 2). This also applies inside `on_release`, where no exception may reach `run_bounded._done`.
   - **`_stale`** = switch not `is True` ∨ key changed ∨ (unclaimed only) `lim.in_use > lim.limit` (D-13, P-3).
   - **`on_change`** retires every PRESTARTING or READY child that is stale:
     - unclaimed → `_retire(release)` (rows 4 and D-19);
     - claimed → `_retire(keep_slot)` (row 9), never on shrink.
     - Then `maybe_refill()`.
   - **`_retire` / `_detach` / `_reap_then_release`** follow the design snippet verbatim, including:
     - `remove_reader` before `close` on the ready fd;
     - closing `handoff_r`;
     - `_killpg`;
     - a no-input `communicate()` as the only reaper;
     - `log.exception("warm_pool: reap failed pid=%d")`;
     - release via `loop.call_soon_threadsafe` guarded by `loop.is_closed()`.
     
     The invariant is that a slot is released only after its child's `communicate()` has returned (D-20).
   - Every `ready_fut.set_result` is guarded by `if not fut.done()` (D-16).
5. **Logging** (D-14):
   - The first ready child logs `prestart_ms` and RSS (RssAnon + RssShmem from `/proc/<pid>/status`) once at INFO through `sandbox._first_time("warm_pool_prestart")`, then at DEBUG.
   - A spawn failure or pre-ready death logs one WARN.
   - Open Risk "single-reaper head-of-line": `_reap` logs one WARN when a reap took longer than `cfg.sandbox_startup_grace_ms()`.
6. **Expose the keep_slot cold-run helper** `reap_retiree(retiree, grace_ms)`. It runs on the executor thread and does `communicate(timeout=grace_ms/1000)`. On `TimeoutExpired` it logs the D-state WARN text from the design snippet and calls `self._reaper.submit(retiree.sandbox.proc.communicate)`: reap only, no release (P-8). Step 10's cold job uses it.
7. No change to `live_limits.py`. No `poll()` and no `wait()` anywhere.

**Verification**:
```
cd services/xstockstrat-indicators && ruff check . && ruff format --check .
python3 scripts/check-watcher-copies.py   # from repo root; py-limits stays byte-identical
grep -nE "\.poll\(\)|\.wait\(\)" services/xstockstrat-indicators/app/services/warm_pool.py; test $? -eq 1
```
(The behaviour run belongs to the unit with Step 9.)

---

### Step 9 — test: `tests/test_warm_pool.py` (ordering and race tests first)

**Status**: `done`
**Service**: `xstockstrat-indicators`
**Files**:
- `services/xstockstrat-indicators/tests/test_warm_pool.py` — create

**Reviewers**: `xstockstrat-indicators` service owner — formula sandboxing, timeout enforcement, no side-effects from formula execution

**Codebase Evidence**:
- design.md § Tests → AC (its "Added in the new file `tests/test_warm_pool.py`" list), plus § Open Risks: write the P-5 ordering tests (a)-(c) and the R-9 / 11e / 11f race tests first.
- Async test mode: `services/xstockstrat-indicators/pyproject.toml:36` `asyncio_mode = "auto"`.
- Real children come from `sandbox.prestart` (Step 6). The config double is `snapshot_watcher(...)` (`tests/conftest.py`), or a `MagicMock` whose `sandbox_warm_pool_enabled.return_value = True`.

**Lands with**: `Step 8`

**TDD**: `red-green required`

**Covers**: `AC-6`, `AC-7` (pool-level), `AC-8` (pool-level), `AC-9` (pool-level)

**Instructions**: write these in this order (ordering and race tests first).
1. **P-5 ordering:**
   - (a) on retire, `lim.release` is observed only after `/proc/<pid>` is gone;
   - (b) a keep_slot cold `Popen` happens only after the retiree's `returncode` is set (`reap_retiree`);
   - (c) a SIGSTOPped retiree is reaped on both the release and keep_slot paths.
2. **Races:**
   - Row 11e: `call_soon` both the claimer cancel and the READY/EOF callback, then run one loop iteration. Do it once with `_queued == 0` and once with `_queued > 0`. Release happens exactly once and `in_use` returns to baseline.
   - Row 11f: cancel during AWAIT C. The formula completes and `_done` releases once.
3. **State rows:**
   - Row 4: a SIGSTOPped PRESTARTING child, then the switch goes off → retired, reaped, released.
   - Row 4: a READY child on key change.
   - Row 5: stdout output after READY → retired with no backoff.
   - Row 5: pre-ready EOF → backoff.
   - Row 9: one test per cause (pre-ready EOF, switch off, key change). Each asserts keep_slot, `in_use` unchanged and the claimer reference sees `RETIRED`.
   - Row 9: shrink while claimed → not retired.
   - Row 10 (grace expiry): keep_slot and backoff set; nothing spawns until `on_request`.
   - 11c: exactly one release, after `/proc/<pid>` is gone.
   - 11d: admitted → one release; not admitted → no release and `_queued` back to 0.
   - 13a and 13b as in the table.
   - Row 14: the T and Z cases.
4. **Infrastructure:**
   - `CountingLimiter` behaves like the base on acquire, release and wake (holders never exceed the limit; a shrink cancels nothing).
   - A Popen failure inside `on_release`: the decrement still happens, the nested hook is suppressed, backoff is set, there is one WARN, and no exception reaches `_done`.
   - Reaper: jobs run serially on the single worker and never on the default executor. A release after `loop.close()` is a no-op.
   - D-state WARN: a `TimeoutExpired` stub produces one WARN, then the cold run proceeds and `in_use` is unchanged (no double release).
   - fd hygiene:
     - no write end is held by the parent after `Popen`;
     - `remove_reader` happens before `close`;
     - the open-fd count (`len(os.listdir('/proc/self/fd'))`) is back to baseline after 20 retires.
5. **Acceptance (pool level):**
   - `test_refill_after_hand_off_within_10s` (AC-6): 1 ready child, 0 running; `hand_off`; a new READY child exists within 10 s.
   - `test_live_children_never_exceed_limit` (AC-7 pool leg): drive `take_ready` / `claim_pending` / retire cycles at `limit=4`. A sampler thread counts the session leaders whose `PPid` is `os.getpid()`, state Z included (D-21), and never sees more than 4.
   - `test_switch_off_retires_ready_and_prestarting` (AC-8 pool leg): both variants exit without running a formula.
   - `test_allowed_imports_change_retires_old_child` (AC-9 pool leg): the old-key child exits, and the next prestarted child carries key `frozenset({"numpy","math"})`.

**Verification**:
```
cd services/xstockstrat-indicators && pytest tests/test_warm_pool.py -q && pytest tests/test_warm_pool.py -q   # twice in a row, both green (race-test flake guard)
cd services/xstockstrat-indicators && pytest --cov=app --cov-fail-under=50 -q && ruff check . && ruff format --check .
```
C-13: no domain fixture. Formula sources are single-consumer inline. Check with `grep -n "conftest" tests/test_warm_pool.py`, which shows only `snapshot_watcher`/`ctx` helpers, if any.

---

### Step 10 — service: wire the warm pool into `ExecuteFormula`

**Status**: `done`
**Service**: `xstockstrat-indicators`
**Files**:
- `services/xstockstrat-indicators/app/handlers/servicer.py` — modify

**Reviewers**: `xstockstrat-indicators` service owner — formula sandboxing, numeric precision, timeout enforcement (`indicators.sandbox.timeout_ms`), no side-effects from formula execution

**Codebase Evidence**:
- `servicer.py:116-117`: `self._sandbox_sem = ResizableLimiter(config_watcher.sandbox_max_concurrent)`; `config_watcher.on_change(self._sandbox_sem.wake)`.
- `ExecuteFormula` per-request values `:292-296`:
  - `timeout_ms` / `memory_bytes` via `_clamp_override` (an override can only lower);
  - `allowed_imports = self._cfg.sandbox_allowed_imports` `:296`;
  - `grace_ms` `:314`.
- `_run()` `:317-348`:
  - `record_sandbox_queue_wait` `:319`;
  - deadline clamp `:321-335`, including the `_MIN_SANDBOX_TIMEOUT_MS` refusal `:326-328` and the clamp WARN `:329-335`;
  - `max_concurrent=max(lim.limit, lim.in_use)` `:346`;
  - `result = await run_bounded(lim, None, _run)` `:350`.
- Refusal response `:351-360`; exit-reason map `:363-383`; `record_sandbox_execution` `:384` (`path="cold"` after Step 4).
- Existing doubles replace `sandbox.execute_formula` with `_fn(**_kwargs)` (`tests/test_execute_formula_concurrency.py:42-60`). A `child=` kwarg is absorbed, so the cold path stays compatible.
- `tests/test_execute_formula_concurrency.py:132` reads `servicer._sandbox_sem.limit`. `CountingLimiter` is a subclass, so this is unchanged.

**Lands with**: `Step 11`

**TDD**: `red-green required`

**Covers**: —

**Instructions**: implement design.md § ExecuteFormula sequence (D-17, D-18, P-1, P-6, P-7).
1. **`__init__`:**
   - `self._sandbox_sem = CountingLimiter(config_watcher.sandbox_max_concurrent)`.
   - `self._warm_pool = WarmPool(self._sandbox_sem, config_watcher)`.
   - Keep `config_watcher.on_change(self._sandbox_sem.wake)` and add `config_watcher.on_change(self._warm_pool.on_change)`.
2. **Extract `_effective_timeout(timeout_ms, grace_ms, context) -> int | None`** from `:321-335`. It returns `None` on refusal and records `remaining_ms` for the refusal message. The clamp WARN is unchanged.
3. **Tick 1** (synchronous):
   - `_effective_timeout` refusal → the existing refusal response `:351-360`. Nothing has been claimed and **no queue_wait** is recorded (row 13c, FR-8).
   - Then `pool.on_request()`, then `pool.take_ready()`, else `pool.claim_pending()`, else AWAIT A `lim.acquire()`.
4. **AWAIT B** (claimed path): `asyncio.wait({child.ready_fut}, timeout=grace_s - (now - child.spawned_at))`, never bare `await` or `wait_for` (R-9). Expiry → row 10.
5. **Tick 2:**
   - re-clamp via `_effective_timeout` (P-1); a refusal follows rows 13a / 13b, P-6;
   - `pool.hand_off(child)`; a stat failure → row 14 keep_slot → cold;
   - `pool.maybe_refill()`;
   - `run_bounded(HeldSlot(lim), None, _run)`, submitted in the same tick.
   - Cancellation in AWAIT A or B follows rows 11a-11d. AWAIT C (`shield`) follows row 11f.
6. **`_run` (thread):**
   - Record one queue_wait sample. On the claimed path it includes the pre-start wait.
   - Log `claimed_wait_ms` at DEBUG with `extra` (A-4).
   - Keep_slot cold job: `pool.reap_retiree(retiree, grace_ms)`, then re-clamp (P-7; a refusal takes the D-12 in-thread refusal path), then `execute_formula(..., child=None)`.
   - Warm: `execute_formula(..., child=child.sandbox)`. On `sandbox.PooledChildLost`, re-clamp, reset `run_start`, and retry once cold in the same slot (row 15).
   - `max_concurrent=max(lim.limit, lim.in_use)` is unchanged.
7. **`record_sandbox_execution(exit_reason, run_seconds, path)`**: `path="warm"` only when the formula ran in a pooled child. A `PooledChildLost` retry, a keep_slot cold run or an acquire path gives `"cold"`. `duration` starts at hand-off.
8. **The switch** is read through `self._cfg.sandbox_warm_pool_enabled()` only inside `WarmPool` (`is True`). A `MagicMock` cfg therefore stays cold (AC-11).

**Verification**:
```
cd services/xstockstrat-indicators && ruff check . && ruff format --check .
cd services/xstockstrat-indicators && pytest tests/test_execute_formula_concurrency.py tests/test_execute_formula_override_clamp.py tests/test_sandbox_deadline.py tests/test_sandbox_telemetry.py -q
grep -n "wait_for(.*ready_fut\|await .*ready_fut" services/xstockstrat-indicators/app/handlers/servicer.py; test $? -eq 1   # R-9
```
(The acceptance run belongs to the unit with Step 11.)

---

### Step 11 — test: servicer-level warm-path acceptance (AC-1..AC-9, AC-11)

**Status**: `done`
**Service**: `xstockstrat-indicators`
**Files**:
- `services/xstockstrat-indicators/tests/test_execute_formula_warm_pool.py` — create
- `services/xstockstrat-indicators/tests/test_execute_formula_concurrency.py` — modify (`_cfg` `:32-39`: explicit `sandbox_warm_pool_enabled.return_value = False`)
- `services/xstockstrat-indicators/tests/test_sandbox_telemetry.py` — modify (its servicer `_cfg`: explicit `False`)

**Reviewers**: `xstockstrat-indicators` service owner — formula sandboxing, numeric precision, timeout enforcement, no side-effects from formula execution

**Codebase Evidence**:
- AC-1 formula: `app/formulas/fundamentals_value_quality.py:90` `SOURCE`. Its sandbox invocation pattern is `tests/test_fundamentals_formula.py:22-30` (`execute_formula(source=SOURCE, input_data=…, allowed_imports=["math"], …)`).
- Servicer test harness: `ctx_with(OWNER_HEADERS)`, `snapshot_watcher` (`tests/conftest.py`), `_exec_req()` / metric readers (`tests/test_sandbox_telemetry.py:15-35`), `metric_reader` (`test_telemetry.metric_reader`).
- Design § Tests → AC lists AC-1..AC-11 and the "re-point existing tests: the servicer `_cfg` must return False" item.
- fails.md 2026-12-01 (310 self-test latch): the probe and self-test must be exercised on the cold path while the pool is active.

**Lands with**: `Step 10`

**TDD**: `red-green required`

**Covers**: `AC-1`, `AC-2`, `AC-3`, `AC-4`, `AC-5`, `AC-6`, `AC-7`, `AC-8`, `AC-9`, `AC-11`

**Instructions** (real sandbox children; the switch is on through `snapshot_watcher(**{"sandbox.warm_pool_enabled": True, "sandbox.max_concurrent": 4})` unless stated):
1. **AC-1** `test_ready_child_serves_formula_with_cold_equal_result`:
   - Wait for a ready child, then run `fvq.SOURCE` with a 252-daily-bar input (inline, single consumer).
   - The result equals the same call with the switch off.
   - Executions `{exit_reason: success, path: warm}` == 1, and the duration sample is < 1.0 s.
   - Exactly one queue_wait sample.
   - `claimed_wait_ms` appears in a DEBUG record on the claimed variant.
   - A tick-1 refusal (deadline below the minimum) records **no** queue_wait.
2. **AC-2** `test_warm_child_is_single_use_across_users`: F1 for `u-1` sets `LEAK = 42`; F2 for `u-2` fails `runtime_error` naming `LEAK`; F1's pid is gone when F2 starts.
3. **AC-3** `test_warm_attack_matrix`: the 4 outline rows on the warm path. The classes are identical to Step 7's cold leg.
4. **AC-4** `test_ready_child_uid_is_65534` (`skipif` non-root): the ready child's `/proc/P/status` real and effective uid are 65534 before the hand-off.
5. **AC-5** `test_fifth_request_waits_and_runs_cold`: 4 slots hold running formulas and no ready child; the 5th request queues (AWAIT A), then succeeds with `path=cold`.
6. **AC-6** `test_replacement_ready_within_10s`: after one warm hand-off with 0 running, a new READY child exists within 10 s.
7. **AC-7** `test_50_requests_never_exceed_four_live_children`: 50 `ExecuteFormula` within 1 s. A sampler thread counts session leaders with `PPid == os.getpid()`, Z included, and the count stays ≤ 4. `lim.in_use` stays ≤ 4 throughout.
8. **AC-8** `test_switch_off_returns_to_cold_without_restart`: for a ready variant and a pre-starting variant, flip the snapshot to `False` and fire `on_change`. The child exits without a formula, and the next 10 calls all count `path=cold`. A claimed variant runs cold in the same slot.
9. **AC-9** `test_allowed_imports_change_retires_and_binds_next_run`: the child started under `numpy,pandas,math,statistics` exits; the next ready child was started with `numpy,math`; a formula importing `pandas` fails `import_blocked`.
10. **AC-11** `test_default_switch_starts_no_child`: a `snapshot_watcher()` with no row, then 5 calls. Between calls no child with `PPid == os.getpid()` exists, and all 5 count `path=cold`.
11. **310 trap:** `test_startup_probe_stays_cold_and_latches_nothing_with_pool_on`. While a pool child is READY, `run_startup_probe()` leaves the `_first_time` keys of the pool and `telemetry._memory_watchdog_observable` as they were.
12. **Re-point** the two `_cfg` doubles to an explicit `sandbox_warm_pool_enabled.return_value = False`.

**Verification**:
```
cd services/xstockstrat-indicators && pytest tests/test_execute_formula_warm_pool.py -q -rs
cd services/xstockstrat-indicators && pytest --cov=app --cov-fail-under=50 -q && ruff check . && ruff format --check .
```
C-13: the AC-1 252-bar input, the attack sources and the LEAK formulas are single-consumer and inline. If Step 7's attack-row table is imported here too, that makes a second consumer, so move it to `tests/conftest.py` in this step. Check with `grep -n "conftest\|_ATTACK" tests/test_execute_formula_warm_pool.py tests/test_sandbox_isolation.py`, which must show at most one declaration site.

---

### Step 12 — service: analysis `bounded_txn` peer-closed (detached) connection

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/repositories/read_budget.py` — modify

**Reviewers**: `xstockstrat-analysis` service owner — backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `read_budget.py:3-8` imports `asyncio, logging, time, asynccontextmanager, asyncpg.exceptions as apg`. `PoolConnectionProxy` is not imported yet.
- `BoundedTxn` `:152-206`:
  - `_terminate` `:171-182`: sets `terminated`, `self._con.terminate()` with the WARN "bounded_txn: terminate failed", then the `on_terminate` hook.
  - `_expire` `:184-187`; `abort` `:189-190`.
- `bounded_txn` `:209-256`, error path `:238-251`:
  - `expired` → `DbBudgetExceeded`;
  - not terminated and (`CancelledError` or commit) → `abort`, else `_rollback_or_terminate`;
  - `_release_bounded` if not terminated.
- `_rollback_or_terminate` `:259-271` has the WARN "bounded_txn: rollback failed".
- asyncpg 0.31.0 (`uv.lock:44-45`; recon M3/R10): `Connection._cleanup` → `holder._release_on_close()` detaches the proxy (`asyncpg/pool.py:304-307`). Every proxy method then raises `InterfaceError` (`pool.py:58-66`), so detection must read `con._con is None` (a `__slots__` read) and call no proxy method (D-4).
- asyncpg is not installed in the spec session; the evidence is recon's (D-4 cites `pool.py:61-67,82,921`). Step 13's real-PG test pins it (fails.md 2026-11-28 pipeline-job-graph "read the library call site or pin it").

**Lands with**: `Step 13`

**TDD**: `red-green required`

**Covers**: —

**Instructions** (D-4, D-15, A-6, O-20):
1. Add `from asyncpg.pool import PoolConnectionProxy` and a module helper `_detached(con) -> bool: return isinstance(con, PoolConnectionProxy) and con._con is None`. A ≤ 2-line comment states the constraint: no proxy method may be called on a detached proxy.
2. `_terminate`: keep `terminated = True` and the `on_terminate` hook. Skip only the `self._con.terminate()` call when `_detached(self._con)`.
3. `_expire`: return without action when `_detached(self._con)`.
4. Error path: after the first `if txn.expired` check and before the existing `if not txn.terminated` branch, add the detached branch. The condition is `_detached(con) and not txn.terminated and not isinstance(e, asyncio.CancelledError)`. It does three things and adds no `_release_bounded`:
   - `log.warning("bounded_txn: connection lost (%s: %s)", type(e).__name__, e)`;
   - `txn.abort()`, which with the step-2 guard fires only the hook;
   - `raise`.
5. A `CancelledError` on a detached proxy keeps today's silent `txn.abort()` path (O-20). That path is now hook-only through the guard.
6. Commit, rollback, cancel → terminate, and deadline → `DbBudgetExceeded` are unchanged when the proxy is attached. Pool-acquire behaviour is unchanged (227 @AC-4).

**Verification**:
```
cd services/xstockstrat-analysis && ruff check . && ruff format --check .
cd services/xstockstrat-analysis && pytest tests/test_bounded_txn.py -q
```
(The real-PG behaviour run belongs to the unit with Step 13.)

---

### Step 13 — test: AC-10 real-PG peer-closed connection + guard units

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_bounded_txn_real_pg.py` — modify (new test)
- `services/xstockstrat-analysis/tests/test_bounded_txn.py` — modify (guard unit tests)

**Reviewers**: `xstockstrat-analysis` service owner — backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `tests/test_bounded_txn_real_pg.py:1-48`:
  - `pytestmark = pytest.mark.real_pg`, `_pool(dsn, size)`, `_pid(pool)`, `_HANG_GUARD_S = 10`;
  - the `sent` spy fixture over `execute/fetch/fetchrow/fetchval`.
- Template `:91-112` `test_cancel_inside_an_open_transaction_terminates_without_rollback` (`inside` event, `task`, `sent.clear()`).
- `tests/test_bounded_txn.py:11-60` fakes `_Clock`, `_Con`, `_Pool`.
- The `real_pg` marker is `pyproject.toml:34`. CI installs postgresql and real_pg fails rather than skips (`.github/workflows/ci.yml:511-515`).
- D-4: `pg_terminate_backend` on an **active** statement yields `ConnectionDoesNotExistError` with a detached proxy, so wait for `pg_stat_activity.state = 'active'`.

**Lands with**: `Step 12`

**TDD**: `red-green required`

**Covers**: `AC-10`

**Instructions**:
1. Add `test_peer_closed_connection_logs_one_warn_and_reraises_the_original(local_pg, caplog)` to `test_bounded_txn_real_pg.py`:
   1. Create a pool of size 1 and record `P = await _pid(pool)`.
   2. In a task, `async with bounded_txn(pool, 5.0, on_terminate=hook) as tx: await tx.fetch("SELECT pg_sleep(5)")`.
   3. From a second plain `asyncpg.connect(local_pg)`, poll `pg_stat_activity` until `pid = P AND state = 'active'`, then `SELECT pg_terminate_backend(P)`.
   4. Assert the task raises `asyncpg.exceptions.ConnectionDoesNotExistError`, the same object the statement raised, not wrapped.
   5. Assert there are no `bounded_txn: rollback failed` and no `bounded_txn: terminate failed` records.
   6. Assert exactly one WARN from logger `app.repositories.read_budget` that contains `ConnectionDoesNotExistError` and `connection lost`.
   7. Assert `hook` ran once.
   8. Assert `await asyncio.wait_for(_pid(pool), _HANG_GUARD_S)` returns a working pid.
2. Add a real-PG cancel-on-detached variant (O-20). After the detach, a `CancelledError` raises `CancelledError` with no WARN.
3. Add to `test_bounded_txn.py`:
   - `_detached` is False for the `_Con` fake.
   - `_terminate` on a detached proxy (an `asyncpg.pool.PoolConnectionProxy.__new__` instance with `_con = None`, built without touching the network) does not call `terminate`, sets `terminated`, and fires `on_terminate` once.
   - `_expire` on a detached proxy leaves `expired` False.
4. Every existing test stays unchanged and green.

**Verification**:
```
cd services/xstockstrat-analysis && pytest tests/test_bounded_txn.py tests/test_bounded_txn_real_pg.py -q -rs
cd services/xstockstrat-analysis && pytest --cov=app --cov-fail-under=40 -q && ruff check . && ruff format --check .
```
`/usr/lib/postgresql/16/bin/initdb` is present in the spec session, so the real_pg tests can run locally.

C-13: no domain fixture (SQL and log literals only). Check with `grep -n "conftest" tests/test_bounded_txn*.py`, which shows no new import.

---

### Step 14 — docs: indicators `CLAUDE.md`, INDICATORS-16, config-governance log

**Status**: `done`
**Service**: `docs/`
**Files**:
- `services/xstockstrat-indicators/CLAUDE.md` — modify (§ Config Keys Consumed row; § Observability instruments line `:194`; one line under § Sandbox Security Model)
- `services/xstockstrat-indicators/docs/context-constitution.md` — modify (new INDICATORS-16 row)
- `docs/patterns/config-governance.md` — modify (§ Per-Feature Registered Keys entry)

**Reviewers**: none

**Codebase Evidence**:
- `services/xstockstrat-indicators/CLAUDE.md`:
  - `## Config Keys Consumed` `:75`, with `sandbox.startup_grace_ms` as the last row at `:86`;
  - `## Sandbox Security Model` `:104`;
  - the Observability instruments line `:194` (`indicators.sandbox.executions{exit_reason}`).
- `services/xstockstrat-indicators/docs/context-constitution.md`: the last row is **INDICATORS-15** (`:29`), so the next ID is INDICATORS-16. Rows use the `| **INDICATORS-N** | **rule** | why |` shape.
- `docs/patterns/config-governance.md:149` `## Per-Feature Registered Keys`. The newest entry is `:155` `### feature 369 — strategy-eval-projection (…)`, with a key table row `:168` (`| ns | key | type | default | reader | bounds | notes |`).
- `check-config-wiring.mjs --doc-check` (`:867-885`) bans phrases in every `services/*/CLAUDE.md` (`DOC_BANNED` `:862`).

**Lands with**: —

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. `services/xstockstrat-indicators/CLAUDE.md`:
   - Add a `sandbox.warm_pool_enabled` row after `:86`: bool, `false`. Feature 386. When true, at most one single-use sandbox child is pre-started (imports done, UID dropped) and handed the next `ExecuteFormula`. Read fresh before each pre-start and hand-off. False or a missing row means every call is cold. Turning it off, or changing `allowed_imports` / `memory_bytes`, retires ready and pre-starting children without a restart. Seeded `false` by config migration `065`. Opt in per environment after the DO staging soak.
   - On `:194`, change the instrument to `indicators.sandbox.executions{exit_reason, path}` with `path` warm|cold. Duration stays `{exit_reason}`.
   - Add one line under Sandbox Security Model: a pooled child runs phase A (imports through the UID drop and the `pyseccomp` import) before the request. Lockdown and exec stay per request. The child is single use. See INDICATORS-16.
2. `docs/context-constitution.md`, INDICATORS-16. Rule: a sandbox child is single-use and every live child (pre-starting, ready, running) holds one `sandbox.max_concurrent` slot until `communicate()` has reaped it. Pool bookkeeping never calls `poll()`/`wait()` and never edits `live_limits.py`. Why, and the recorded residuals:
   - an escaped formula can SIGSTOP the child between the stat check and the stdin write, which surfaces as a timeout;
   - D-state: during a keep_slot reap expiry, live children = holders + 1 until that child exits;
   - one reaper worker means a stuck reap delays later releases, and a non-daemon reaper can stall shutdown;
   - FR-4 worst case ≈ `startup_grace_ms` + a cold run;
   - the probe and self-test stay cold (fails.md 310 latch).
3. `docs/patterns/config-governance.md`: add a `### feature 386 — indicators-warm-sandbox-pool (`xstockstrat-config` / `xstockstrat-indicators`)` entry above the feature 369 entry. It states:
   - the seed `065_indicators_sandbox_warm_pool_key` (staging + production, global, bool `false`, relative key);
   - no bounds entry (bool);
   - no `scripts/config-wiring.json` edit (`watcher.py:self` is already mapped);
   - the key table row, with reader `app/config/watcher.py:ConfigWatcher.sandbox_warm_pool_enabled`;
   - the rollout gate (A-7): staging first, then the 24 h before/after p50 of `queue_wait + duration`, with operator review if p50 does not halve at a warm share of at least 50 %.
4. Do not edit root `CLAUDE.md`.

**Verification**:
```
grep -n "sandbox.warm_pool_enabled" services/xstockstrat-indicators/CLAUDE.md docs/patterns/config-governance.md
grep -n "INDICATORS-16" services/xstockstrat-indicators/docs/context-constitution.md
node scripts/check-config-wiring.mjs --doc-check
```

---

### Step 15 — test: final gate (065 re-check, config-wiring, stored baseline, byte-identity, suites, DRY)

**Status**: `done`
**Service**: `xstockstrat-config`, `xstockstrat-indicators`, `xstockstrat-analysis`
**Files**:
- `scripts/config-wiring-stored.json` — modify (regenerated by the generator; never hand-edited)

**Reviewers**:
- `xstockstrat-config` service owner: config key naming, WatchConfig stream stability.
- `xstockstrat-indicators` service owner: formula sandboxing, timeout enforcement.
- `xstockstrat-analysis` service owner: backtest reproducibility.

**Codebase Evidence**:
- `scripts/check-config-wiring.mjs:716` emits `STALE-STORED: … regenerate it with DATABASE_URL=<scratch postgres> python3 scripts/config-wiring-stored.py` whenever the migration hash differs. A new `065` file always causes this. `inputs_sha256` is at `scripts/config-wiring-stored.json:5692`. The sibling `sandbox.startup_grace_ms` rows are at `:2428-2450`.
- Generator `scripts/config-wiring-stored.py:1-6` ("Needs DATABASE_URL …, psql, migrate"). In the spec session `psql` is present and `migrate` is **absent**, so regeneration may need the operator. CI job `config-wiring-stored` (`.github/workflows/ci.yml:200-204`) is authoritative, and CI runs `check-config-wiring.mjs --final` (`:1453`) and `--doc-check` (`:1456`).
- Baseline: `node scripts/check-config-wiring.mjs --final --json` on this tree has no failing result (2 non-failing results).
- `scripts/check-watcher-copies.py:25-28` group `py-limits`.

**Lands with**: —

**TDD**: `N/A (gate: no production code; the regenerated baseline is data)`

**Covers**: `AC-1`..`AC-11` (regression re-run of Steps 3, 5, 7, 9, 11, 13)

**Instructions**:
1. **Re-check 065:**
   - Run `git fetch origin`, then `git ls-tree --name-only` over `origin/main-dev` and every `origin/feature/*` for `services/xstockstrat-config/migrations/065_*`.
   - Only this branch may hold it.
   - If another `065_` has landed, renumber Step 1's files, Step 3's `SUFFIX` and every doc reference, then re-run.
2. **Config-wiring, branch vs merge-base:**
   - Run `node scripts/check-config-wiring.mjs --final --json` on the branch.
   - Run it on `git archive $(git merge-base HEAD origin/main-dev) | tar -x -C <scratch>` (`--root <scratch>`).
   - Diff the two `results[].line` lists. The only allowed delta is the (cleared) `STALE-STORED`.
   - Any finding that names `sandbox.warm_pool_enabled` is a defect to fix in Steps 1-2.
3. **Regenerate the stored baseline:**
   - Run `DATABASE_URL=<scratch postgres> python3 scripts/config-wiring-stored.py scripts/config-wiring-stored.json`.
   - The expected diff is a new `inputs_sha256` plus two rows (`sandbox.warm_pool_enabled`, namespace `indicators`, `file` `065_indicators_sandbox_warm_pool_key.up.sql`, `value_type` `bool`, `default_value` `false`, production and staging).
   - If `migrate` or a scratch Postgres is unavailable, stop at an operator checkpoint and record in the Deviation Log that CI's `config-wiring-stored` job is the proof. Never hand-edit the JSON.
4. Read `scripts/migration-assertions/config-*.sql` for any absolute `count(*)` over `config.config_values` that 065 would break.
5. Run `python3 scripts/check-watcher-copies.py`; `live_limits.py` must be byte-identical (R-2).
6. Run the `dry-reviewer` subagent over `git diff origin/main-dev...HEAD` and resolve its findings.

**Verification**:
```
git ls-tree --name-only HEAD services/xstockstrat-config/migrations/ | grep -c "065_indicators_sandbox_warm_pool_key"   # expect 2
node scripts/check-config-wiring.mjs --final --json | grep -c '"fail": true'   # expect 0
node scripts/check-config-wiring.mjs --doc-check
python3 scripts/check-watcher-copies.py
cd services/xstockstrat-config && pnpm run lint && pnpm run test:coverage
cd services/xstockstrat-indicators && pytest --cov=app --cov-fail-under=50 -q -rs && ruff check . && ruff format --check .
cd services/xstockstrat-analysis && pytest --cov=app --cov-fail-under=40 -q && ruff check . && ruff format --check .
```

---

## Deviation Log

_Populated by /sdd-execute as implementation proceeds._

### DEV-1 — Step 3: prefixed-key getter case
- **Spec said**: parametrise the prefixed row `indicators.sandbox.warm_pool_enabled=True` → `False` through `snapshot_watcher(**{key: stored})`.
- **Actual**: `snapshot_watcher` raises `ValueError` on a namespace-prefixed key (`tests/conftest.py:175-179`, feature 296 guard). The case is a separate test, `test_warm_pool_switch_ignores_a_namespace_prefixed_row`, which writes the prefixed row directly into the snapshot.
- **Disposition**: same assertion, different construction; within step scope.

### DEV-2 — Step 8: pool helpers outside the design symbol list
- **Spec said**: WarmPool methods `on_request`, `take_ready`, `claim_pending`, `unclaim`, `hand_off`, `maybe_refill`, `_retire`, `_reap_then_release`, `_detach`, `_stale`, `on_change`, plus `reap_retiree` (Step 8 instr. 6). The design § Symbols list does not include `reap_retiree`.
- **Actual**: `reap_retiree` is added as specified by Step 8. Two thin public helpers are also added so the servicer (Step 10) never calls private members:
  - `abandon(child)` covers rows 11a/11b/11c/13a/13b: a retiree → `_reap_then_release`; `_queued == 0` → `unclaim`; otherwise `_retire(release)`.
  - `expire(child)` covers row 10: set backoff, then `_retire(keep_slot)`.
- **Disposition**: no new behaviour. Each helper is a dispatch over state-table rows already specified. Within step scope.

### DEV-3 — Steps 10/11: `_effective_timeout` shape, the tick-2 refusal, and the telemetry `_cfg`
- **Spec said**:
  - `_effective_timeout(timeout_ms, grace_ms, context) -> int | None`, which "records remaining_ms" and leaves the clamp WARN unchanged.
  - Step 11 modifies `test_sandbox_telemetry.py`'s servicer `_cfg`.
- **Actual**:
  - The function is module-level: `_effective_timeout(timeout_ms, grace_ms, context, refused, warn=True)`. `refused` is the list the refusal message reads. Tick 1 and tick 2 pass `warn=False`, so a clamped request logs the clamp WARN exactly once, from the in-thread clamp, as before.
  - A tick-2 refusal records no queue_wait.
  - `test_sandbox_telemetry.py` has no `_cfg` of its own: it imports `_cfg` from `test_execute_formula_concurrency.py`, which now returns an explicit `False`, so that file needed no edit.
  - The R-9 grep (`await .*ready_fut`) also matched the mandated `asyncio.wait({child.ready_fut}, …)` form. The set is now bound to a local first; the semantics are unchanged and the grep now exits 1.
- **Disposition**: within step scope. No behaviour change outside the design's sequence.

### DEV-4 — Step 15: stored baseline regenerated by CI, not locally
- **Spec said**: regenerate `scripts/config-wiring-stored.json` with `DATABASE_URL=<scratch postgres> python3 scripts/config-wiring-stored.py` (needs `migrate` and a scratch database).
- **Actual**: `migrate` is absent and no database may be started to verify a step. CI's `Config stored-set freshness` job (run 48269850914, head `5457ebc1`) applied every config migration, regenerated the file and uploaded it as the `config-wiring-stored` artifact. That file is committed byte-for-byte. Its diff is only the two `sandbox.warm_pool_enabled` rows from `065` and the new `inputs_sha256` (`3298bbe4…`). Afterwards `node scripts/check-config-wiring.mjs --final` exits 0 and `scripts/tests/test_config_wiring_stored.py` passes 3/3.
- **Disposition**: the operator approved this at the per-feature confirm ("Step 15's stored-baseline regeneration is left to CI"). The live 065 apply is CI's migration job.
