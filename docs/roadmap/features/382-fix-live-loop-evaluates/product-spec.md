# Product Spec: fix-live-loop-evaluates

**Type**: bug
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md`
**Severity**: SEV-2
**Created**: 2026-11-30

---

## Problem Statement

Persona: the trader who owns live-enabled strategies and relies on live entry/exit alerts (today the
single operator on staging).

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

## Functional Requirements

- **FR-1.** The live loop evaluates each live strategy with its stored components and entry/exit
  rules, as the other readers of `analysis.strategies` (readiness, opportunities, backtest) do.
- **FR-2.** The live loop applies the strategy's stored universe and gating fields: the
  `signal_params.symbols` allowlist, `denied_symbols`, `signal_eligible` and the cooldown fields.
- **FR-3.** A live strategy whose stored definition cannot be read is never evaluated as an empty
  definition: the live loop skips that strategy for the cycle with a WARN naming it, and still
  evaluates the other live strategies.
- **FR-4.** One live (strategy, symbol) pair whose computation does not finish within a bounded time is
  abandoned for that cycle with a WARN, and the cycle goes on to the next pair; the loop never stalls on
  a single hung dependency call.
- **FR-5.** The live loop decides on closed session bars only: a daily bar of a session that has not yet
  closed (per marketdata's last-closed-session answer) is never evaluated, and the last closed session's
  bar is used only once 369 would evaluate it (its data-stage run is done; with the data stage disabled,
  after the configured delay), so no alert or durable cooldown comes from a forming or incomplete bar.
  Each (strategy, symbol) pair is evaluated once per closed session unless its definition changes.

## Affected Services

xstockstrat-analysis

## Consumer Surface(s)

- [ ] UI — no change
- [ ] Agent tool — no change
- [x] None — internal/platform-only, justified: no RPC, response field or stored shape changes. The
  observable effect is that the existing live alert path (notify alerts and the
  `analysis.strategy.triggered` ledger event) starts firing again for live strategies.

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
