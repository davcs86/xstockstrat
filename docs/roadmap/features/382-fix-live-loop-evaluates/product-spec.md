# Product Spec: fix-live-loop-evaluates

**Type**: bug
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md`
**Severity**: SEV-2
**Created**: 2026-11-30

---

## Problem Statement

Observed: the analysis live loop has produced no entry or exit transition for at least 90 days on
staging (homelab and digitalocean). `analysis_live_loop_triggers_total` has no series; no live alert
and no `analysis.strategy.triggered` ledger event was emitted. The loop evaluates about 687k
(homelab) and 225k (digitalocean) pairs a day, one `GetBars` each, but indicators receive only about
19k and 9k component calls a day from every caller combined, and a 500-pair cycle takes 1.3 s.

Expected: each live (strategy, symbol) pair is evaluated with the strategy's stored components,
entry/exit rules, signal params, deny list and cooldowns, and alerts on a transition.

## Reproduction Steps

1. A live `analysis.strategies` row as asyncpg returns it: `definition_json` is a JSON string.
2. `LiveEvaluationLoop._run_cycle()` with that row, a watchlist with AAPL and bars that cross the
   entry threshold.
3. Result: 1 `GetBars`, 0 `ComputeIndicator`, pair state `False`. The same row with a dict
   `definition_json` gives 1 `ComputeIndicator` and pair state `True`.

## Root Cause Hypothesis

`app/engine/live_loop.py:375` reads `analysis.strategies` with a raw `self._db.fetch`, unlike every
other reader, which goes through `StrategiesRepository._to_dict` (`app/repositories/strategies.py:20`)
and decodes the JSONB string. `_row_to_strategy_definition` (`app/handlers/servicer.py:7972-7974`)
passes the string to `json_format.ParseDict(..., ignore_unknown_fields=True)`, which iterates its
characters as field names and ignores all of them: the result is an empty definition, with no error.
Proven by the reproduction and by the `local_pg` probe (`asyncpg` returns JSONB as `str`).

Feature 369's evaluation job reads strategies through the repository and is not affected.

## Affected Services

xstockstrat-analysis

## Fix Scope

- [x] No proto changes anticipated
- [x] No database migrations anticipated
- [x] No config key changes anticipated

## Acceptance Criteria

See `acceptance.feature` — the regression scenario(s) that must fail on the buggy behavior and pass
after the fix (Constitution **C-15**). Plus: existing tests pass; affected service(s) smoke-tested on
dev.

## Out of Scope

- Refactoring unrelated to the bug
- Performance improvements unrelated to the fix
- Retiring the live loop (feature 381 `pipeline-cutover`)
