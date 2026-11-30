# Design: fix-live-loop-evaluates

**Created**: 2026-11-30
**Rounds**: 4 (quick + operator-requested rounds 2 and 3; round 4 = operator approval with fixes; termination: approved)
**Approved by**: operator, 2026-11-30 — "APPROVE WITH FIXES + A" after the third independent design-adversary pass (verdict: approve-with-changes, no Floor breach). The fixes are folded in as D-23..D-31; Alternative A (once per closed session) adopted.
**Grounded in**: recon.md (incl. § Round-2 measurements, § Remaining D-2 reach)
**Debate register**: debate.md

---

## Chosen Approach

1. **Read decoded rows (D-1).** `_run_cycle` reads live strategies with
   `StrategiesRepository(self._db).list_live_enabled()` (`strategies.py:222`) instead of the raw `fetch`
   (`live_loop.py:375-378`), as `entry_backfill.py:65` does.
2. **Reject a non-object definition (D-8).** `_row_to_strategy_definition` (`servicer.py:7963`) raises
   `json_format.ParseError` naming the strategy when the row's `definition_json` is not a mapping, `None`
   included; a row without the key still reads `{}`.
3. **Per-row checks (D-21).** A non-mapping/`None` definition or a `_validate_definition` `ValueError` skips
   the row for the cycle and records `analysis.live_loop.pairs{outcome="unreadable"}`; the WARN for a
   validation error is logged once per (user, strategy) per process. A zero-component definition is
   evaluated as usual and WARNed once per row per process.
4. **Closed bars only, at 369's cutoff (D-15 → D-23, D-25, D-26).** A `ClosedBarCutoff` (new,
   `app/engine/live_loop.py`) is injected as the required `cutoff=` keyword. Once per cycle it asks
   marketdata `GetLastClosedSession(as_of=now)` (as 368's ensure does, `data_stage_ensure.py:200-224`:
   `SYSTEM_READ_META`, a trace id, `ASK_TIMEOUT_S` 2 s) for session S. When `pipeline.data_stage_enabled`
   is true it reads `DataStageRuns.read(S)` (one bounded transaction) and admits bar S only once that
   run's `done_at` is set; when false it admits S at `closed_at + pipeline.data_stage_delay_minutes`.
   Admitted → bars up to `day_end(S)`; not admitted → bars before `day_start(S)` (bar S dropped).
   Marketdata stamps a daily bar at the session date's 00:00 New York (`…T05:00:00Z`), so the cut is
   exact. A failed ask (or run read) reuses the last good cutoff and counts
   `drain_failures{source="calendar"}`; the cycle is skipped only if no cutoff was ever obtained.
   Benchmark bars are trimmed at the same cutoff.
5. **Pure compute half, bounded (D-16, D-17).** `_eval_pair` splits into a pure compute half (GetBars →
   trim → fundamentals → `evaluate`; returns `bars, decisions, avail, deny_entry, definition`) and an apply
   half (215 `_fund_unavailable` add/discard and its alert, replay, transition, cooldown write, alert,
   ledger). `_EVAL_NO_BARS` and `if not decisions: return` stay. The live loop's own `StrategyEvaluator`
   is built with `call_timeout_s=_LIVE_CALL_TIMEOUT_S` (30 s), sent as gRPC `timeout=` on
   `ComputeIndicator`/`ExecuteFormula`/`GetFormula` so indicators clamps the sandbox; every other caller
   keeps no timeout; `for_owner` carries it (D-31). The loop's own marketdata calls pass
   `timeout=_LIVE_MD_TIMEOUT_S` (10 s, D-28). `asyncio.wait_for(compute, _PAIR_COMPUTE_DEADLINE_S)`
   (120 s) is only the backstop. A pair is `timeout` on `asyncio.TimeoutError`, a `DEADLINE_EXCEEDED`/
   `UNAVAILABLE` `grpc.RpcError`, or a sandbox-timeout `FormulaExecutionError`; a refusal stays `error`
   (feature 289 @AC-11 PRESERVE); 5 consecutive timeouts end the cycle early (D-24 narrowed by D-32,
   operator decision during /sdd-execute). Under the live deadline a
   `GetFormula` `DEADLINE_EXCEEDED` in `declared_formula_fundamentals` re-raises instead of recording
   UNKNOWN (D-31). Bars trimmed to zero count `no_bars` (D-29). The rotation cursor is the last
   ATTEMPTED pair (`live_loop.py:497`). A per-strategy breaker is waived (D-28).
6. **Bounded apply half (D-18, D-29, D-30).** `EmitAlert` and `AppendEvent` pass `timeout=` 5 s; an
   `EmitAlert` timeout takes the existing `alert_failed` path (no state commit; the retry lands on the
   next ROTATION; a duplicate is possible if notify had delivered). The cooldown upserts gain an optional
   `budget_s` and run inside `bounded_txn(…, _COOLDOWN_WRITE_BUDGET_S = 5)` (new;
   `strategy_cooldowns.py:27-57` uses a raw `execute` today, and only the live loop calls them). The
   215 add/discard and alert run even when `decisions` is empty. An entry whose bar time equals the
   persisted (hydrated) `last_entry_at` commits state without a second alert or ledger event (restart
   re-alert, D-29); exits are already safe via `initial_last_exit_at`.
6a. **Once per closed session (Alternative A, D-27).** The loop remembers, per key, the cutoff and
   the definition fingerprint (`_definition_fingerprint`, ANALYSIS-3) of its last committed evaluation
   and skips the pair's compute while both are unchanged. Not remembered: an `alert_failed`, an error or
   timeout, `no_bars`, or a key in `_fund_unavailable` (re-checked every visit). Invalidation: a
   definition edit, a cutoff advance (including the run-done flip), a 215 flip; a universe change is a
   new key. In memory only; a restart re-evaluates once.
7. **Telemetry (D-13, D-25).** `analysis.live_loop.pairs{outcome}` gains `unreadable` and `timeout`;
   `analysis.live_loop.drain_failures{source}` gains `calendar` (allowlist test + analysis `CLAUDE.md`).
8. **Tests on the real read shape (D-22).** @AC-1..@AC-6 on `real_live_loop` with JSON-text definitions
   (@AC-5 monkeypatches the deadline), units for D-8/D-16/D-17/D-18/D-20/D-21, and a `real_pg` test that
   drives `_run_cycle` on the `evaluation_pg` pool.
9. **Load plan (D-7, D-27)** — see Open Risks. **Merge order (D-6):** 382 before 381.

Consumer surface (C-14): internal. No RPC or stored shape changes; the existing live alert path starts
firing again, on closed session bars only.

## Rejected Alternatives

- `R-1` Pool-wide JSONB codec — every raw JSONB read in the service would change type.
- `R-2` Decode text inside the parser — duplicates `_to_dict`; D-8 still needed.
- `R-3` Keep the raw query and wrap rows — second copy of the live-strategies query.
- `R-4` Repo-wide "no raw strategies SELECT" test — 368 reads raw correctly; D-8 fails loudly.
- `R-5` Per-call timeouts for every evaluator caller — narrowed by D-17 to the live loop's evaluator only.
- `R-6` One `wait_for` over compute and apply — could cut between state writes and the alert.
- `R-7` A config key for the deadlines — no need beyond the existing levers.
- `R-8` Evaluate the forming bar but suppress only exits — operator chose closed bars; diverges from 369.

## Open Risks

- [ ] **Load (D-27).** One full rotation of compute per closed session, starting when the data-stage run
  is done: ≈ 16 min (homelab) / ≈ 113 min (digitalocean) of work, ≈ 19 / ≈ 119 min wall clock; afterwards a
  cycle costs one calendar ask and cursor bookkeeping. Checks over the first hour after the run is done
  (homelab MCP was 502 at approval — measurement pending, not blocking), every query filtered by
  `deployment_environment="staging"` and `host_provider`:
  - rotation from the `live_loop: evaluated %d/%d pairs` log (LogQL on `service_name="analysis"`);
  - `analysis_live_loop_pairs_total{outcome="timeout"}` rate;
  - `indicators_sandbox_queue_wait_seconds` 1-h mean ≤ 1 s (baselines 0.0003 s / 0.37 s);
  - analysis `rpc_server_duration` p95 for `EvaluateReadiness`/`ListOpportunities` ≤ 2× the 7-day baseline.
  Indicators-pressure breach → `engine.eval_interval_seconds` 600, then `engine.max_strategies_per_cycle`
  50, and the rotation threshold moves to the formula's value; rotation breach at default levers
  (> 30 min homelab, > 150 min digitalocean, post-close rotation) → revert 382 or the operator accepts a
  new threshold.
- [ ] **Deadlines vs indicators config (D-17).** 30 s per call is derived from staging's measured
  `sandbox.timeout_ms` (10000 homelab / 15000 digitalocean) + `startup_grace_ms` 5000 + 500 ms margin and
  queue headroom; a later raise of those keys needs the constant revisited.
- [ ] **Duplicate alert on `EmitAlert` timeout (D-18, D-30).** Possible when notify delivered but replied
  late; the retry lands on the next rotation.
- [ ] **Fail-closed parse reach (O-8).** See recon.md § Remaining D-2 reach; precondition measured.
- [ ] **Closed-bar latency.** A transition alerts only after the session's data-stage run is done
  (D-23) — the cutoff 369 evaluates at; with the data stage disabled, at close + the delay.
- [ ] **Sector-override freshness (D-27).** A current-sector change mid-session is picked up at the next
  closed session (or restart), not on the next visit.
- [ ] **381 parity baseline.** Real live transitions on staging start at deploy; 381's transition
  baseline is measured from then (5–10 sessions).

## Items 381 Must Retire

381 (`pipeline-cutover`) deletes the live loop; with it, remove: `StrategyEvaluator(call_timeout_s=…)`
and its `for_owner`/`GetFormula` handling, `_LIVE_CALL_TIMEOUT_S`, `_LIVE_MD_TIMEOUT_S`,
`_LIVE_EMIT_TIMEOUT_S`, `_COOLDOWN_WRITE_BUDGET_S` and the cooldown `budget_s` argument,
`_PAIR_COMPUTE_DEADLINE_S`, `ClosedBarCutoff`, `analysis.live_loop.pairs{outcome="unreadable"|"timeout"}`
and `analysis.live_loop.drain_failures{source="calendar"}` (allowlist test, analysis `CLAUDE.md`).

## Constitution Rules Touched

- `C-01` — honored by: claims cite `path:line` or measurements from this session.
- `C-08` / `P-06` — honored by: @AC-1..@AC-6 and the `real_pg` test are RED today.
- `C-13` — honored by: tests reuse `tests/conftest.py` fixtures (`real_live_loop`, `eval_*_stub`, `daily_bars`, `snapshot_watcher`, `evaluation_pg`).
- `C-14` — honored by: consumer surface `None — internal`, justified in product-spec.
- `C-15` — honored by: FR-4/@AC-5 (round 2) and FR-5/@AC-6 (round 3) recorded as amendments in context.md.
- `C-16` — honored by: live-loop scenarios PRESERVE (incl. `fundamentals-formula-inputs.feature:29`, now on the latest closed bar); no `@AC` pins intraday firing (grep in context.md); @AC-3/@AC-5/@AC-6 EXTEND; no CHANGE.
- `C-18` — honored by: reuse of `list_live_enabled`, `bounded_txn`, `GetLastClosedSession`, `DataStageRuns.read`, `_is_transient_formula_error`, `_definition_fingerprint`; R-1..R-8.
- `P-03` — honored by: unreadable rows, timeouts and failed calendar asks are WARNed and counted.
- `F-06` — honored by: no new pool; the budgeted cooldown writes use the same pool.
- `F-07` — honored by: no new config; deadlines are code bounds derived from measured indicators config.

## Business Rules Touched (C-16)

- PRESERVE all live-loop scenarios in `services/xstockstrat-analysis/acceptance/` (e.g. `fix-sector-override-reset.feature`
  @AC-1..@AC-7, `block-fundamentals-strategy-on-etf.feature`, `fix-analysis-held-position-drains.feature`,
  `fundamentals-formula-inputs.feature:29` "the live loop evaluates the latest bar" — now the latest closed bar).
- EXTEND — new cases: unreadable live strategy skipped (382 @AC-3); hung pair abandoned (382 @AC-5); closed
  bars only (382 @AC-6). Feature 048's intraday firing was never pinned by a durable `@AC`, so no CHANGE row.
