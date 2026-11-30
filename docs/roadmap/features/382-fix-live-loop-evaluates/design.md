# Design: fix-live-loop-evaluates

**Created**: 2026-11-30
**Rounds**: 3 (quick + operator-requested rounds 2 and 3; termination: awaiting approval — DRAFT)
**Approved by**: pending (operator gate; rounds 1 and 2 returned NEEDS WORK from independent design-adversaries; this revision answers round 2 and applies the operator's closed-bars decision)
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
4. **Closed bars only (D-15, operator decision).** Once per cycle the loop asks marketdata
   `GetLastClosedSession(as_of=now)` (the source 368's ensure uses, `data_stage_ensure.py:200-224`, with
   `SYSTEM_READ_META`, a trace id and the 2 s `ASK_TIMEOUT_S`). Each pair drops bars after that session's
   `day_end` before `evaluate`, so the decision and `_replay_state(bars[:-1], …)` use closed bars only —
   the same cutoff 369 evaluates at. A failed ask skips the cycle with a WARN.
5. **Pure compute half, bounded (D-16, D-17).** `_eval_pair` splits into a pure compute half (GetBars →
   trim → fundamentals → `evaluate`; returns `bars, decisions, avail, deny_entry, definition`) and an apply
   half (215 `_fund_unavailable` add/discard and its alert, replay, transition, cooldown write, alert,
   ledger). `_EVAL_NO_BARS` and `if not decisions: return` stay. The live loop's own `StrategyEvaluator`
   is built with `call_timeout_s=_LIVE_CALL_TIMEOUT_S` (30 s), sent as gRPC `timeout=` on
   `ComputeIndicator`/`ExecuteFormula`/`GetFormula` so indicators clamps the sandbox; every other caller
   keeps no timeout. `asyncio.wait_for(compute, _PAIR_COMPUTE_DEADLINE_S)` (120 s) is the outer guard; on
   timeout the pair records `outcome="timeout"`, and 5 consecutive timeouts end the cycle early (D-20).
6. **Bounded apply half (D-18).** `EmitAlert` and `AppendEvent` pass `timeout=` 5 s; an `EmitAlert`
   timeout takes the existing `alert_failed` path (no state commit, retry next cycle; a duplicate alert is
   possible if notify had delivered). Cooldown upserts run inside `bounded_txn(…, 5 s)`.
7. **Telemetry (D-13).** `analysis.live_loop.pairs{outcome}` gains `unreadable` and `timeout`.
8. **Tests on the real read shape (D-22).** @AC-1..@AC-6 on `real_live_loop` with JSON-text definitions
   (@AC-5 monkeypatches the deadline), units for D-8/D-16/D-17/D-18/D-20/D-21, and a `real_pg` test that
   drives `_run_cycle` on the `evaluation_pg` pool.
9. **Load plan (D-7, D-19)** — see Open Risks. **Merge order (D-6):** 382 before 381.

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

- [ ] **Load (D-19).** Expected rotation = Σ latency + ⌈P/cap⌉ × interval: homelab ≈ 19 min, digitalocean
  ≈ 119 min. Checks over the first hour after the first full rotation, every query filtered by
  `deployment_environment="staging"` and `host_provider`:
  - rotation from the `live_loop: evaluated %d/%d pairs` log (LogQL on `service_name="analysis"`);
  - `analysis_live_loop_pairs_total{outcome="timeout"}` rate;
  - `indicators_sandbox_queue_wait_seconds` 1-h mean ≤ 1 s (baselines 0.0003 s / 0.37 s);
  - analysis `rpc_server_duration` p95 for `EvaluateReadiness`/`ListOpportunities` ≤ 2× the 7-day baseline.
  Indicators-pressure breach → `engine.eval_interval_seconds` 600, then `engine.max_strategies_per_cycle`
  50, and the rotation threshold moves to the formula's value; rotation breach at default levers
  (> 30 min homelab, > 150 min digitalocean) → revert 382 or the operator accepts a new threshold.
- [ ] **Deadlines vs indicators config (D-17).** 30 s per call is derived from staging's measured
  `sandbox.timeout_ms` (10000 homelab / 15000 digitalocean) + `startup_grace_ms` 5000 + 500 ms margin and
  queue headroom; a later raise of those keys needs the constant revisited.
- [ ] **Duplicate alert on `EmitAlert` timeout (D-18).** Possible when notify delivered but replied late.
- [ ] **Fail-closed parse reach (O-8).** See recon.md § Remaining D-2 reach; precondition measured.
- [ ] **Closed-bar latency.** A transition now alerts after the session closes (not intraday), and only
  once the closed bar is stored; same cutoff as 369.
- [ ] **381 parity baseline.** Real live transitions on staging start at deploy; 381's transition
  baseline is measured from then (5–10 sessions).

## Constitution Rules Touched

- `C-01` — honored by: claims cite `path:line` or measurements from this session.
- `C-08` / `P-06` — honored by: @AC-1..@AC-6 and the `real_pg` test are RED today.
- `C-13` — honored by: tests reuse `tests/conftest.py` fixtures (`real_live_loop`, `eval_*_stub`, `daily_bars`, `snapshot_watcher`, `evaluation_pg`).
- `C-14` — honored by: consumer surface `None — internal`, justified in product-spec.
- `C-15` — honored by: FR-4/@AC-5 (round 2) and FR-5/@AC-6 (round 3) recorded as amendments in context.md.
- `C-16` — honored by: live-loop scenarios PRESERVE (incl. `fundamentals-formula-inputs.feature:29`, now on the latest closed bar); no `@AC` pins intraday firing (grep in context.md); @AC-3/@AC-5/@AC-6 EXTEND; no CHANGE.
- `C-18` — honored by: reuse of `list_live_enabled`, `bounded_txn`, `GetLastClosedSession`; R-1..R-8.
- `P-03` — honored by: unreadable rows, timeouts and failed calendar asks are WARNed and counted.
- `F-06` — honored by: no new pool; the budgeted cooldown writes use the same pool.
- `F-07` — honored by: no new config; deadlines are code bounds derived from measured indicators config.

## Business Rules Touched (C-16)

- PRESERVE all live-loop scenarios in `services/xstockstrat-analysis/acceptance/` (e.g. `fix-sector-override-reset.feature`
  @AC-1..@AC-7, `block-fundamentals-strategy-on-etf.feature`, `fix-analysis-held-position-drains.feature`,
  `fundamentals-formula-inputs.feature:29` "the live loop evaluates the latest bar" — now the latest closed bar).
- EXTEND — new cases: unreadable live strategy skipped (382 @AC-3); hung pair abandoned (382 @AC-5); closed
  bars only (382 @AC-6). Feature 048's intraday firing was never pinned by a durable `@AC`, so no CHANGE row.
