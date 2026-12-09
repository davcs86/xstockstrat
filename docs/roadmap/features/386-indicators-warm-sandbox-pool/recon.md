# Recon: indicators-warm-sandbox-pool

**Created**: 2026-12-09
**From**: product-spec.md
**Tree**: feature/indicators-warm-sandbox-pool@f1044f8 ≡ origin/feature/indicators-warm-sandbox-pool
**Affected services**: xstockstrat-indicators, xstockstrat-analysis (+ xstockstrat-config for the seed migration)

---

## Objective

Serve each `ExecuteFormula` from a pre-started, single-use sandbox child that has already paid the
interpreter + numpy/pandas start, so a formula costs roughly its own run time on small DO instances,
without weakening any sandbox guard; behind a live kill switch `sandbox.warm_pool_enabled` (default
`false`). Separately, make analysis's `bounded_txn` handle a connection the peer already closed without
two spurious follow-up WARNs (FR-9, re-scoped 2026-12-09 — see Measurements M3).

## Measurements (read-only, 2026-12-09)

- **M1 — where the time goes on DO.** `indicators_sandbox_duration_seconds` 24 h buckets,
  `instance="digitalocean-indicators"` (7 534 runs): 0 ≤ 0.75 s, 0.5 % ≤ 1 s, 18.4 % ≤ 2.5 s, 22.8 % ≤ 5 s,
  **100 % ≤ 7.5 s** (77 % in 5–7.5 s). `instance="homelab-indicators"` (6 515 runs): 99.9 % ≤ 0.5 s. The
  same formula set therefore executes in < 0.5 s; on DO no run is faster than ~0.75 s and most land at
  5–7.5 s — a fixed per-run cost, inflated by contention at `max_concurrent=4` on one shared vCPU.
- **M2 — in-child split (local, `services/xstockstrat-indicators/.venv`, 4 vCPU):** bare interpreter
  ≈ 0.02 s; `import numpy, pandas` ≈ 0.28–0.33 s warm cache (1.13 s first, cold page cache). Against the
  homelab total of ~0.39 s, **interpreter + numeric import is ≈ 75–85 % of a run**; formula exec is the
  remainder. Pre-starting removes that share from the request path (OQ "Where the time goes" → proceed).
  **Caveat:** CPU cost per formula is unchanged (single use, FR-2); the gain is latency via overlap
  (refill runs while the caller waits on its other I/O), not throughput. A saturated vCPU stays saturated.
  No App Platform CPU metric is reachable (DO Insights `nyc` returns 404; Grafana has none).
- **M3 — FR-9 premise refuted.** Loki `{service_name="analysis"}`, DO, 12-08 session:
  `bounded_txn: rollback failed (InterfaceError: … released back to the pool)`,
  `bounded_txn: terminate failed (InterfaceError: …)`,
  `pipeline reap failed (ConnectionDoesNotExistError: connection was closed in the middle of operation)`
  all at **01:22:27.56Z**; the legacy compute's `TimeoutError` is at **01:22:49.08Z** (21.5 s later). In
  7 days: 5 compute timeouts, this WARN triple once, one `pipeline heartbeat failed (QueryCanceledError)`
  on 12-04. The compute holds no `bounded_txn` and no control-pool connection (below), so the cancel did
  not cause them. Mechanism: the reap's control connection was closed by the peer mid-query; asyncpg's
  `Connection._cleanup` (`asyncpg/connection.py:1579-1587`, 0.31.0) calls `holder._release_on_close()`
  (`asyncpg/pool.py:304-307`), detaching the proxy; `bounded_txn`'s error path then sends `ROLLBACK`
  (InterfaceError → WARN 1) and `terminate()` (InterfaceError → WARN 2) on the detached proxy. Why the peer
  closed it (PgBouncer/network/event-loop starvation on `basic-xxs`) is **unproven** → Risks.

## Codebase Map

- **`xstockstrat-indicators`** (Python) — paths under `services/xstockstrat-indicators/`
  - Entry point: `app/main.py:43-98` — `init_telemetry()` :44 → `asyncio.to_thread(run_startup_probe)` :46
    → `ConfigWatcher` :50 → `wait_for_snapshot` :51 → `IndicatorsServicer` :72 → gRPC start :88 →
    `handle_shutdown` :90-93 (stops gRPC, closes DB pool; **no sandbox drain**).
  - Handler: `app/handlers/servicer.py` — limiter `:116` `ResizableLimiter(config_watcher.sandbox_max_concurrent)`,
    `:117` `on_change(self._sandbox_sem.wake)`; ExecuteFormula per-request values `:292-300`
    (`timeout_ms`/`memory_bytes` via `_clamp_override` — overrides can only lower), `grace_ms` `:314`,
    `_run()` `:317-348` (queue-wait record `:319`, deadline clamp, `_MIN_SANDBOX_TIMEOUT_MS` refusal
    `:326-328`, NPROC from `max(lim.limit, lim.in_use)` `:346`), refusal response `:351-360`, exit-reason
    map `:363-383`, `record_sandbox_execution` `:384`.
  - Engine: `app/services/sandbox.py` — module functions, no class. `execute_formula` `:719-916`: rlimits
    derived `:737-739`; handoff pipe + `_HandoffReader` `:745-748`; per-run `nonce` `:749`; **whole
    request baked into one script** `_SANDBOX_WRAPPER.format(...)` `:751-766` sent on stdin to
    `[sys.executable, "-"]` `:773-782` (`env=_sandbox_env()`, `start_new_session=True`, `pass_fds=(w,)`);
    `_set_oom_score_adj` `:786`; deadline anchored at Popen `:771,:787`; `communicate(timeout=tick)` loop
    `:791-834`; classifier (INDICATORS-14) `:851-894`; `finally` killpg `:913`.
  - Wrapper phases `_SANDBOX_WRAPPER` `:549-685`: allow-set `:557-567` → eager import + lazy-attr pass
    `:572-583` (**the slow step**) → restricted builtins `:590-601` → `gettempdir()` `:608-609` → `{drop_uid}`
    `:614` → NO_NEW_PRIVS `:617` → `import pyseccomp` `:620` → VmData baseline + `/proc/self/status` fd
    `:624-625` → RLIMIT_DATA `:626-628` → `{handoff}` H1 line `:629` → CPU/NPROC/FSIZE/NOFILE `:630-633` →
    `json.loads` input/params `:636-637` → seccomp load `:641-647` → `exec(source)` `:667` → `__OUTPUT__` +
    `_status(...)` `:671-683`.
  - Watchdog: `_TICK_S=0.05` `:245`; `_HANDOFF` `:86-99`; `_HandoffReader` `:272-328`; `_arm_from_handoff`
    `:260-269`; `_GroupState` `:338-345`; `_sample_group` `:368-420`; `_watch` `:435-455`;
    `_child_headroom` seam `:181-187`; once-flags `_ONCE_SEEN`/`_ONCE_LOCK` `:219-241`.
  - Probe: `app/services/sandbox_probe.py` — `run_startup_probe` `:354-360`; `_self_test` `:327-335`
    drives production `execute_formula`; `_self_test_isolated` `:338-351`; imports `_DROP_UID, _HANDOFF,
    _VMDATA_PROBE, _child_headroom, _parse_handoff, _parse_status, _sandbox_env, _warn_unobservable_once`
    from sandbox `:24-33`. Runs **before** `ConfigWatcher` exists (`tests/test_sandbox_probe.py:99-101`).
  - Config: `app/config/watcher.py:30` `ConfigWatcher(WatchCore)`; sandbox getters `:76-94`;
    `WatchCore.get_bool(key, default=False)` `app/config/watch_core.py:223-224`; `on_change(callback)`
    `watch_core.py:92-94` (fires on version change, on the event loop, no key diff).
  - Telemetry: `app/telemetry.py` — `_SANDBOX_EXECUTIONS` `:404-406`, `_SANDBOX_DURATION` `:407-412`,
    `_SANDBOX_QUEUE_WAIT` `:413-418`; `record_sandbox_execution` `:472-476` uses **one attrs dict for both
    counter and duration**; `record_sandbox_queue_wait` `:479-480`.
  - Last migration: n/a (no indicators schema change).
- **`xstockstrat-analysis`** (Python) — paths under `services/xstockstrat-analysis/`
  - Legacy handler: `app/jobs/evaluation_legacy_opportunity.py:34` `PER_USER_COMPUTE_S=300`;
    `:471-482` `wait_for(port.compute_legacy(...))` / `except Exception` → `compute_failed`; DB blocks
    `job.db(HANDLER_BLOCK_CAP_S)` at `:443`, `:485`, `:520` — **none open during the compute**.
  - Compute: `app/engine/legacy_opportunity_port.py:34` → `app/handlers/servicer.py:5702`
    `_compute_opportunities` (plain service-pool repo calls `:5776,:5899,:5909`; gather fan-outs
    `:5724,:6161,:6379`; no shield/TaskGroup).
  - `app/repositories/read_budget.py`: `BoundedTxn` `:152-206` (`_terminate` `:171-182` → WARN
    "terminate failed" `:177`; `_expire` `:184-187` sets `expired`); `bounded_txn` `:209-256` (error path
    `:238-251`: `expired` → `DbBudgetExceeded`; else `CancelledError`/commit → `abort`, otherwise
    `_rollback_or_terminate`); `_rollback_or_terminate` `:259-271` (WARN "rollback failed" + `abort`);
    `_release_bounded` `:274-282`.
  - Job graph: `app/engine/job_graph.py` `ClaimedJob.db` `:313-374` (service pool, ANALYSIS-22),
    `maintenance_tick` `:727-733`, `_guarded` `:745-750` ("pipeline %s failed"), `_reap` `:752-757`;
    `app/repositories/pipeline_jobs.py` `_txn` `:251-284` (lane lock + `bounded_txn` on the control pool),
    `reap` `:317-322`; control pool `app/main.py:54` (`max_size=2`, `reset=control_pool_reset`).
  - asyncpg `0.31.0` (`uv.lock:44-45`).
- **`xstockstrat-config`** (Node): last migration `063_analysis_evaluation_keys`; 064 held by 383 on its
  branch → this feature's seed is **065** (re-check at `/sdd-spec`).

## Patterns to REUSE

- Live concurrency bound → `ResizableLimiter`/`run_bounded` `app/config/live_limits.py:12-73` (byte-identical
  across three services, guarded by `scripts/check-watcher-copies.py` — **do not edit**; wrap or consult it).
- Kill-switch getter → `WatchCore.get_bool` `watch_core.py:223-224` (presence-aware fallback + rate-limited warn).
- Config-change reaction → `config_watcher.on_change(...)` (precedent `servicer.py:117`); compare old/new
  `allowed_imports`/`memory_bytes` inside the hook.
- Child env/UID/handoff → reuse `_sandbox_env`, `_DROP_UID`, `_HANDOFF`, `_VMDATA_PROBE`, `_HandoffReader`,
  `_split_status`, the classifier — the warm path must share them, never fork a second copy (DRY, C-18).
- Process-group termination → `_killpg` `sandbox.py:705-716` (its `returncode is None` guard permits it for an
  unreaped idle child).
- Self-test isolation → `_self_test_isolated` `sandbox_probe.py:338-351` (ledger fails.md:4320-4332).
- Kill-switch seed → mirror `063_analysis_evaluation_keys.up.sql:1-19` (bool, `'false'`/`'false'` text) and the
  single-key shape of `058_marketdata_bars_miss_backoff.{up,down}.sql`; sentinel
  `system:config-migration-feature-indicators-warm-sandbox-pool`; down deletes only an unchanged seeded row.
- Key registries → `docs/patterns/config-governance.md` per-feature log (section format ~:150-169),
  `services/xstockstrat-indicators/CLAUDE.md` Config Keys table, `scripts/config-wiring-stored.json`
  (seed baseline, sandbox rows ~:2380-2450).
- Real-PG bounded_txn tests → `tests/test_bounded_txn_real_pg.py` (`local_pg`, `_pool`, `sent` spy;
  `:91` cancel test as template).
- Sandbox test seams → `_child_headroom` → `2**40`, `_monotonic` patch, `captured["wrapped"]` script-text
  hook, conftest `_reset_sandbox_once_flags` `tests/conftest.py:230-236`.

## Existing Business Rules (preserve / extend)

Folded from `scenario-recon` (I/ = `services/xstockstrat-indicators/acceptance/`, A/ = `services/xstockstrat-analysis/acceptance/`, P = `docs/sdd/business-rules/platform.feature`).

- **PRESERVE** 209 `@AC-1`..`@AC-6` sandbox isolation (no network, no secrets/fs, deterministic termination, identical result, fork-bomb, configured limits) — `I/indicators-sandbox-os-isolation.feature`. @AC-6: a config change binds the **next** evaluation — warm children must not pin stale limits.
- **PRESERVE** 300 `@AC-1..8, @AC-11..14` memory watchdog + probe — `I/fix-sandbox-memory-cap.feature`. **@AC-12 "The arming handoff cannot be forged or inherited by a concurrent run"** is the closest tension: a pre-started child's handoff fd must stay scoped to that one child.
- **PRESERVE** 228 `@AC-1..5` headroom above a per-child measured baseline; failed baseline never runs the formula — `I/fix-indicators-sandbox-matrix.feature`.
- **PRESERVE** 310 `@AC-1..4` result contract + per-run `memory_used_bytes` — `I/fix-sandbox-result-contract.feature`.
- **PRESERVE** 173 `@AC-4` empty `allowed_imports` denies all imports, live — `I/fix-python-config-zero-trap.feature`.
- **PRESERVE** 176 `@AC-5` concurrency bounded by `sandbox.max_concurrent` — `I/analysis-concurrency-offload.feature`.
- **PRESERVE** 295 `@AC-6` live shrink of `max_concurrent` cancels nothing; `@AC-18` timeout + grace; `@AC-38` deadline clamp, < 100 ms spawns nothing (on the warm path: claims no child) — `I/fix-config-keys-drift.feature`.
- **PRESERVE** 380 `@AC-1..4` duration histogram buckets/name/unit/labels — `I/fix-histogram-buckets-wrong.feature` → `path` must **not** reach `duration` (shared attrs dict, `telemetry.py:474-476`).
- **EXTEND** 294 `@AC-37` executions counter gains `path` beside `exit_reason` — `I/signal-map-instrumentation.feature`.
- **EXTEND** 243 `@AC-2`, 304 `@AC-2`, 244 `@AC-1` stored-value-wins getter for the new relative key.
- **PRESERVE** 244 `@AC-6`, 300 `@AC-9` (homelab `mem_limit` 805306368 unchanged — idle ready children must fit), 224 `@AC-6`, 337 `@AC-18`/`@AC-2`, 250 `@AC-1` — P.
- **PRESERVE** 274 `@AC-22` deadline → status 4, cancel → status 1 — `I/otel-metrics-logs-export.feature`.
- **PRESERVE** analysis 185 `@AC-1,4..10`, 176 `@AC-1,4`, 227 `@AC-4`, 367 `@AC-3..7,14,16,17` + boot-task rules, 259 `@AC-4`, 369 `@AC-5,9,16,18,19,30,50` — A/. 227 @AC-4: `bounded_txn` change must not alter pool-acquire behaviour.
- **Stale (not this feature's)**: 369 `@AC-29` "no opportunity section" is contradicted by 385; 386 must not cite it.

## Dependencies

- Proto/RPC: none (ExecuteFormula contract unchanged).
- Migration: config `065_indicators_sandbox_warm_pool_key.{up,down}.sql` (next free on this tree is 064; 064 reserved by 383).
- Config keys: new `indicators.sandbox.warm_pool_enabled` (bool, default `false`); existing `sandbox.timeout_ms`, `memory_bytes`, `allowed_imports`, `max_concurrent`, `startup_grace_ms` read unchanged.
- Inter-service edges: none new.
- New env vars / ports: none.

## Risks / Not-found

- **R1 — no request channel into a running child.** Today every per-request value (source, input, params, allowed_imports, rlimits incl. NPROC from live `max_concurrent`, nonce, headroom, handoff fd) is formatted into the script before Popen. A warm child needs a two-phase wrapper (phase A pre-lockdown at pre-start; phase B reads one request, then locks down and execs). Tests that assert wrapper text order (`test_sandbox_isolation.py:392-401,441-447`, `test_sandbox_primitives.py:128-155`, `test_sandbox_watchdog.py:132-143`) will need re-pointing, not deletion.
- **R2 — security ordering.** Phase A currently runs `setuid` (`:614`) before the RLIMIT_DATA/handoff; for a warm child the UID drop / NO_NEW_PRIVS / pyseccomp import can happen at pre-start, but the request-dependent steps (RLIMIT_DATA from per-request `memory_bytes` (an override can only lower it), CPU/NPROC, payload parse, seccomp load) must happen after the request is read, and the request read happens while the child is **already** the distinct UID (so an attacker-controlled payload is parsed by an unprivileged process, as today).
- **R3 — deadline/accounting anchors.** `start`/`deadline` (`:771,:787`) and `oom_before` (`:770`) must re-anchor at hand-off, or `execution_ms`, the timeout and OOM attribution include idle pool time.
- **R4 — watchdog arming.** `hr` and the H1 handoff are per run; a warm child must write H1 after the per-request cap is applied, on a pipe created at its pre-start and owned only by it (300 @AC-12).
- **R5 — limiter/threads.** `ResizableLimiter` is single-event-loop; `execute_formula` runs on default-executor threads. Pool bookkeeping crosses that boundary.
- **R6 — lifecycle.** No shutdown drain hook exists; idle ready children (own session) would orphan on exit. Probe/self-test run before `ConfigWatcher` exists → keep them on the cold path (fails.md:4320-4332).
- **R7 — memory.** Each idle ready child holds a numpy/pandas RSS (not measured on DO; local unknown) within the homelab 768 MiB limit and DO `basic-s`; FR-5 caps the count at `max_concurrent`.
- **R8 — `path` label scope.** Shared attrs dict means a naive edit labels `duration` too (380 @AC-4). Telemetry guards `tests/test_telemetry_allowlist.py`, `test_telemetry_instruments.py`, `test_sandbox_telemetry.py` were not read — read before adding the key.
- **R9 — FR-9 cause unknown.** Why the peer closed the control connection mid-reap is unproven (PgBouncer/network/event-loop starvation on analysis `basic-xxs`). 386 fixes only the misleading double-WARN; the cause stays an open observation.
- **R10 — detached proxy API.** After `_release_on_close` every proxy method raises `InterfaceError` (`asyncpg/pool.py:58-66`), including `is_closed()`; detection must not call the proxy.
- `get_bool` reads are not scanned by `tests/test_config_read_classification.py:18-21`.
- Ledger traps: fails.md:4320-4332 (self-test latches, both paths), :4276-4278 (asyncpg release ordering — read the call site; done for `_cleanup` above), :2828-2833 (runtime-image validation of setuid/seccomp never landed — CI is non-root), :3897-3905 (trace the exact path before claiming a change closes a finding).
- Not found: any prefork/pool/forkserver precedent in indicators; any sandbox shutdown hook; a test that cancels a compute holding a real pooled connection.

## Recommended Scope

1. Config seed migration 065 + registries (config-governance log, indicators CLAUDE.md, wiring baseline) + `ConfigWatcher.sandbox_warm_pool_enabled`.
2. Sandbox refactor: split the wrapper into a pre-start phase and a request phase sharing every existing helper; cold path = pre-start + immediate request (one code path), with the order tests re-pointed.
3. Warm pool (servicer-owned): pre-start/refill bounded by the limiter, hand-off, retirement on config change and max age, drain on kill switch and shutdown; `path` on the executions counter only.
4. Analysis `bounded_txn`: recognize a peer-closed (detached) connection in the error path — one accurate WARN, no ROLLBACK/terminate on the detached proxy; real-PG test.
5. Docs: indicators context-constitution (new INDICATORS rule for the pool), CLAUDE.md, acceptance suite promotion at integration.
