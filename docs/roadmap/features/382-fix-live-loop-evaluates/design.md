# Design: fix-live-loop-evaluates

**Created**: 2026-11-30
**Rounds**: 1 (quick; termination: awaiting approval — DRAFT)
**Approved by**: pending (operator gate; an independent design-adversary pass is pending)
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

1. **Read decoded rows (D-1).** `LiveEvaluationLoop._run_cycle` replaces its raw
   `self._db.fetch("SELECT * FROM analysis.strategies WHERE … ORDER BY …")` (`live_loop.py:375-378`) with
   `await StrategiesRepository(self._db).list_live_enabled()` (`strategies.py:222`), the call
   `entry_backfill.py:65` already makes. Rows arrive with `definition_json` decoded by `_to_dict`
   (`strategies.py:22-31`). Pair order is unchanged because `records.sort` (`live_loop.py:459`) orders pairs.
2. **Reject a non-object definition (D-2).** `_row_to_strategy_definition` (`servicer.py:7963`) raises
   `json_format.ParseError` when `definition_json` is neither `None` nor a mapping, naming the strategy;
   `None` still reads as `{}`. This closes the JSONB-string case that decoding alone would still parse
   to an empty definition (recon.md § Parser behaviour).
3. **Skip, don't abort (D-3).** `_run_cycle` parses each row in a `try`; on `json_format.ParseError` it
   WARNs `live_loop: strategy <user>/<strategy> skipped — unreadable definition: <err>` and continues, so
   one bad row cannot stop the cycle for every other strategy (today an array/number row aborts the
   cycle: the parse at `live_loop.py:401-402` sits outside any `try`).
4. **Tests on driver-shaped rows (D-4).** `_run_cycle` tests on `real_live_loop` (`tests/conftest.py:94`)
   with `definition_json` as JSON text: @AC-1 (component computed once, pair in position), @AC-2
   (`signal_params.symbols` AAPL+MSFT minus `denied_symbols` MSFT → bars fetched for AAPL only), @AC-3 (a
   JSONB string row WARNs and is skipped; the other strategy is evaluated). A unit test pins D-2. All are
   RED on today's code.
5. **No throttle change (D-5)**; post-deploy measurement on both staging hosts, with
   `engine.max_strategies_per_cycle` as the operator lever.
6. **Merge order (D-6):** 382 before 381 `pipeline-cutover`.

Consumer surface (C-14): internal. No RPC or stored shape changes; the existing live alert path (notify
alerts, `analysis.strategy.triggered` ledger events) starts firing for live strategies again.

## Rejected Alternatives

- `R-1` Pool-wide JSONB codec — rejected because it changes every raw JSONB read in the service for a one-reader bug.
- `R-2` Decode text inside `_row_to_strategy_definition` — rejected because it duplicates `_to_dict` and still needs D-2.
- `R-3` Keep the raw query and wrap rows in `_to_dict` — rejected because it keeps a second copy of the live-strategies query.
- `R-4` Repo-wide "no raw strategies SELECT" test — rejected because 368 reads raw correctly and D-2 already fails loudly (YAGNI).

## Open Risks

- [ ] **Indicators load after deploy (O-1).** The loop starts making its designed component calls (homelab
  ~500 pairs per cycle, 1–2 sandboxed formulas per pair). Measure `analysis.live_loop.cycle.duration`,
  indicators RPC rates and `indicators.sandbox.queue_wait` on both hosts after deploy; lower
  `engine.max_strategies_per_cycle` if needed — post-deploy verification step.
- [ ] **Fail-closed parse (O-3).** A JSONB-string `definition_json` now raises in servicer paths instead of
  reading as empty. No writer produces one; recorded so a future report of `ParseError` is read as a data
  defect, not a regression — documented in the fix step.
- [ ] **Intraday bar (O-5, out of scope).** `decisions[-1]` is the newest, possibly unclosed, daily bar —
  pre-existing; program D-2 moves alerting to closed bars (369/381).
- [ ] **381 parity baseline.** After deploy, staging produces real live transitions; 381's transition
  baseline is measured from then (5–10 sessions).

## Constitution Rules Touched

- `C-01` — honored by: every claim cites `path:line` read this session (recon.md).
- `C-08` / `P-06` — honored by: D-4 tests are RED on the current code (reproduced) before the fix.
- `C-13` — honored by: tests reuse `real_live_loop`, `eval_*_stub`, `daily_bars`, `snapshot_watcher` from `tests/conftest.py`.
- `C-14` — honored by: consumer surface is `None — internal`, justified in product-spec.
- `C-16` — honored by: live-loop scenarios PRESERVE; @AC-3 EXTENDs with the unreadable-row case; no CHANGE.
- `C-18` — honored by: reuse of `list_live_enabled`; R-1/R-2/R-4 rejected for blast radius, duplication and YAGNI.
- `P-03` — honored by: an unreadable definition is a WARN and a skip, never a silent empty evaluation.
- `F-06` — honored by: no new pool or connection; the repository uses the same `self._db`.
- `F-07` — honored by: no new config; the load lever is the existing `engine.max_strategies_per_cycle`.

## Business Rules Touched (C-16)

- PRESERVE all live-loop scenarios in `services/xstockstrat-analysis/acceptance/` (e.g. `fix-sector-override-reset.feature`
  @AC-1..@AC-7, `block-fundamentals-strategy-on-etf.feature`, `fix-analysis-held-position-drains.feature`) — not
  regressed by: the fix makes production evaluate the stored definition those scenarios already describe.
- EXTEND — new case: a live strategy with an unreadable definition is skipped with a WARN (382 @AC-3).
