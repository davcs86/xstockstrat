# Defect: live and readiness evaluation reset per-sector param overrides to their defaults

**Recorded**: 2026-11-30
**Severity**: SEV-3
**Impact type**: wrong-strategy-evaluation
**Environment**: production (main) and dev (main-dev@a2d478d4)
**Affected service(s)**: xstockstrat-analysis
**Config-only fix possible**: no

## Observed

For a strategy with `sector_param_overrides` (feature 217), every current-sector evaluation path
uses each override's `default_value`, never the value for the symbol's sector: the live loop, and
the servicer's `_sector_definition` callers (readiness, opportunities, the readiness materializer and
the other sites listed under Evidence). Backtests, which pass a per-bar `sector_by_bar`, are correct.

## Expected

A live or readiness evaluation of a symbol whose current sector has an override uses that override's
value (feature 217: "current sector live"), matching what a backtest uses for the same sector.

## Reproduction

1. Build a definition with one component `sma` (`period` 20) and an override `sma.period`:
   `default_value` 20, sector 2 → 50.
2. `definition = sector_params.apply_sector(definition, 2)` → `sma.period` is 50.
3. Call the evaluator with `sector_by_bar=None`, as both paths do. It resolves every bar to
   `SECTOR_UNSPECIFIED` because the overrides are still on the copied definition, and
   `component_variants` overlays `default_value`: the component is computed with `period` 20.

## Evidence

`services/xstockstrat-analysis/app/services/sector_params.py` `apply_sector`: copies the definition,
writes the resolved params, and keeps `sector_param_overrides`.

`services/xstockstrat-analysis/app/services/evaluator.py:363`
> if sector_by_bar is None or not sector_params.has_overrides(definition):

`services/xstockstrat-analysis/app/engine/live_loop.py:744`
> definition = sector_params.apply_sector(definition, sector)

`services/xstockstrat-analysis/app/handlers/servicer.py:1484` `_sector_definition` → `apply_sector`;
callers at `:4205`, `:4486`, `:5386`, `:5524`, `:6153`, `:6548`.

Probe on main-dev (throwaway test, not committed): `apply_sector` → 50.0, `has_overrides` → True,
`component_variants(..., [UNSPECIFIED]*3)` → [20.0].

Feature 369's evaluation job (`app/jobs/evaluation_strategy.py:239`, unmerged) follows the same path
on purpose, to keep parity with the live loop; the operator chose to fix the shared path separately.

## Root cause hypothesis

`apply_sector` leaves `sector_param_overrides` on the copy, so the evaluator's `sector_by_bar is None`
branch re-resolves them to the default bucket and overwrites the applied values. Likely fix:
`apply_sector` clears `sector_param_overrides` on the copy (as `variant_definitions` already does),
or the current-sector callers pass `sector_by_bar=[sector] * n`.

## Confidence

high
