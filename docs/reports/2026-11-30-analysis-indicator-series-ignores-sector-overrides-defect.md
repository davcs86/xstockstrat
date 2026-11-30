# Defect: GetIndicatorSeries charts a strategy's base params and ignores per-sector overrides

**Recorded**: 2026-11-30
**Severity**: SEV-3
**Impact type**: wrong-chart-series
**Environment**: dev (main-dev@a2d478d4)
**Affected service(s)**: xstockstrat-analysis
**Config-only fix possible**: no

## Observed

For a strategy with `sector_param_overrides` (feature 217), `GetIndicatorSeries` computes every
component with the component's stored `params`. It never resolves the overrides, neither for the
symbol's current sector nor per bar, so the chart's indicator lines can differ from the series the
backtest, readiness and (after feature 374) the live loop compute for the same symbol.

## Expected

The charted series of an overridden component use the same params the strategy's evaluation uses for
that symbol. Whether that is the current sector (as on the live surfaces) or the as-of sector per bar
(as in a backtest) is a design decision for the fix.

## Reproduction

1. Create a strategy with component `rsi` (`period` 14) and an override `rsi.period`:
   `default_value` 14, sector `TECHNOLOGY` → 10.
2. Request `GetIndicatorSeries` for that strategy on a symbol classified `TECHNOLOGY`.
3. The `rsi` series is computed with `period` 14 (the stored param), not 10.

## Evidence

`services/xstockstrat-analysis/app/handlers/servicer.py:4673` `GetIndicatorSeries`: no
`sector_params` call between `:4673` and `:4770`.

`services/xstockstrat-analysis/app/handlers/servicer.py:4765`
> series_map = await evaluator._compute_component(comp, closes)

The other branches (`:4740`, `:4747`, `:4756`) also pass the stored `comp` unchanged.

Found during the design of feature 374 (`fix-sector-override-reset`, rejected alternative R-3); the
operator chose to file it separately (2026-11-30).

## Root cause hypothesis

Feature 217 wired per-sector resolution into the backtest (per-bar `sector_by_bar`) and the
current-sector surfaces (`apply_sector`), but not into the chart path, which builds each component
from `definition.components` directly.

## Confidence

high
