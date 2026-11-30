# Design: fix-live-loop-evaluates

**Created**: 2026-11-30
**Rounds**: 2 (quick + operator-requested round 2; termination: awaiting approval — DRAFT)
**Approved by**: pending (operator gate; round 1 returned NEEDS WORK from an independent design-adversary; this revision answers it)
**Grounded in**: recon.md (incl. § Round-2 measurements, § Remaining D-2 reach)
**Debate register**: debate.md

---

## Chosen Approach

1. **Read decoded rows (D-1).** `LiveEvaluationLoop._run_cycle` replaces its raw
   `self._db.fetch("SELECT * FROM analysis.strategies WHERE … ORDER BY …")` (`live_loop.py:375-378`) with
   `await StrategiesRepository(self._db).list_live_enabled()` (`strategies.py:222`), as
   `entry_backfill.py:65` already does. Pair order is set by `records.sort` (`live_loop.py:459`).
2. **Reject a non-object definition (D-8).** `_row_to_strategy_definition` (`servicer.py:7963`) raises
   `json_format.ParseError` naming the strategy when the row carries `definition_json` and it is not a
   mapping, `None` (JSONB `null`) included. A row without the key still reads as `{}`.
3. **Validate once per row per cycle (D-10).** `_run_cycle` parses and validates each row in one `try`:
   `_row_to_strategy_definition` → `_validate_definition(definition)` (both rules `json.loads`-ed,
   `evaluator.py:837-909`) → at least one component. On `ParseError`/`ValueError`: WARN
   `live_loop: strategy <user>/<strategy> skipped — unreadable definition: <err>`, record
   `analysis.live_loop.pairs{outcome="unreadable"}` once, continue with the next row.
4. **Bound each pair's compute (D-11).** `_eval_pair` splits into a compute half (GetBars → fundamentals →
   `evaluate`) and an apply half (replay, transition, cooldown write, alert, ledger). `_run_cycle` wraps only
   the compute half in `asyncio.wait_for(…, _PAIR_COMPUTE_DEADLINE_S)` (60 s); on timeout it WARNs, records
   `outcome="timeout"` and moves to the next pair. The apply half is never cancelled.
5. **Telemetry (D-13).** `analysis.live_loop.pairs{outcome}` gains `unreadable` and `timeout`; the allowlist
   test and the analysis `CLAUDE.md` Observability line are updated.
6. **Tests on the real read shape (D-12).** `_run_cycle` on `real_live_loop` with `definition_json` as JSON
   text for @AC-1..@AC-5, units for D-8/D-10, and a `real_pg` test on `evaluation_pg` that creates the
   strategy through `StrategiesRepository.create`, marks it live and asserts the live loop's read path
   yields components > 0 and computes them.
7. **Load plan (D-7, D-9).** Post-fix pair counts are unchanged (homelab 1,124; digitalocean 1,171).
   Expected rotation ≈ 16 min homelab / ≈ 113 min digitalocean (serial loop; cycle ≈ 7 / 19 min).
   Levers: `engine.eval_interval_seconds`, `engine.max_strategies_per_cycle`. Acceptance and rollback
   thresholds are in Open Risks below.
8. **Merge order (D-6):** 382 before 381 `pipeline-cutover` (merge-order row at spec time).

Consumer surface (C-14): internal. No RPC or stored shape changes; the existing live alert path (notify
alerts, `analysis.strategy.triggered` ledger events) starts firing for live strategies again.

## Rejected Alternatives

- `R-1` Pool-wide JSONB codec — every raw JSONB read in the service would change type for a one-reader bug.
- `R-2` Decode text inside `_row_to_strategy_definition` — duplicates `_to_dict`; D-8 still needed.
- `R-3` Keep the raw query and wrap rows in `_to_dict` — keeps a second copy of the live-strategies query.
- `R-4` Repo-wide "no raw strategies SELECT" test — 368 reads raw correctly; D-8 already fails loudly.
- `R-5` Per-RPC gRPC timeouts in the shared evaluator — changes every evaluator caller for a live-loop stall.
- `R-6` One `wait_for` around the whole `_eval_pair` — could cancel between state/cooldown writes and the alert.
- `R-7` A config key for the per-pair deadline — no need beyond the existing levers (YAGNI).

## Open Risks

- [ ] **Indicators load after deploy (D-7/D-9).** Check over the first hour after the first full rotation on
  each host: rotation ≤ 30 min homelab / ≤ 150 min digitalocean; `indicators.sandbox.queue_wait` 1-hour
  mean ≤ 1 s (baselines 0.0003 s / 0.37 s); `EvaluateReadiness` and `ListOpportunities` p95 ≤ 2× the 7-day
  baseline. Breach → `engine.eval_interval_seconds` 600, then `engine.max_strategies_per_cycle` 50,
  re-check after 1 h; still breached → revert 382 — post-deploy verification step.
- [ ] **Intraday-bar exits (O-11, operator decision).** `decisions[-1]` is the newest, possibly unclosed,
  daily bar. An intraday exit now fires and writes a durable `last_exit_at` (`live_loop.py:810-814`) that
  blocks re-entry for `cooldown_days` (31) via `_apply_transition` (`:235`), even if the closed bar would
  not exit. Closed-bar volume from 369's shadow: about 5–10 transitions per session per host (D-14);
  intraday flapping adds to it (bounded per pair by `engine.alert_throttle_seconds` 300 s for alerts, not
  for cooldown writes). Default: accept and state it in the release note; alternative: restrict the live
  loop to closed bars in 382.
- [ ] **Fail-closed parse reach (O-8).** Per-call-site behaviour after D-8 is in recon.md § Remaining D-2
  reach (e.g. `ListStrategyDefinitions` fails for the owner instead of listing an empty definition; 369
  records `defect`). Measured precondition: no non-object definition is stored on either host (context.md).
- [ ] **Deadline vs indicators config (D-11).** 60 s assumes `sandbox.timeout_ms` + `startup_grace_ms`
  stay near 10 s per formula; raising them a lot would need the constant revisited — noted in the fix step.
- [ ] **381 parity baseline.** After deploy, staging produces real live transitions; 381's transition
  baseline is measured from then (5–10 sessions).

## Constitution Rules Touched

- `C-01` — honored by: every claim cites `path:line` or a measurement read this session (recon.md).
- `C-08` / `P-06` — honored by: @AC-1..@AC-5 and the `real_pg` test are RED on today's code before the fix.
- `C-13` — honored by: tests reuse `real_live_loop`, `eval_*_stub`, `daily_bars`, `snapshot_watcher`, `evaluation_pg`, `seed_strategy`/`StrategiesRepository` from `tests/conftest.py` and the repository.
- `C-14` — honored by: consumer surface is `None — internal`, justified in product-spec.
- `C-15` — honored by: FR-4 added with @AC-5; @AC-1 extended; @AC-4 added (amendment recorded in context.md).
- `C-16` — honored by: live-loop scenarios PRESERVE; @AC-3/@AC-5 EXTEND; no CHANGE.
- `C-18` — honored by: reuse of `list_live_enabled`; R-1/R-2/R-4/R-5/R-7 rejected for blast radius, duplication and YAGNI.
- `P-03` — honored by: unreadable definitions and abandoned pairs are WARNed and counted, never silent.
- `F-06` — honored by: no new pool or connection; the repository uses the same `self._db`.
- `F-07` — honored by: no new config; the deadline is a code bound derived from indicators' own config defaults, like `ENSURE_DB_BUDGET_S`.

## Business Rules Touched (C-16)

- PRESERVE all live-loop scenarios in `services/xstockstrat-analysis/acceptance/` (e.g. `fix-sector-override-reset.feature`
  @AC-1..@AC-7, `block-fundamentals-strategy-on-etf.feature`, `fix-analysis-held-position-drains.feature`) — not
  regressed by: the fix makes production evaluate the stored definition those scenarios already describe.
- EXTEND — new cases: an unreadable live strategy is skipped with a WARN (382 @AC-3); a pair whose compute
  exceeds the deadline is abandoned and the cycle continues (382 @AC-5).
