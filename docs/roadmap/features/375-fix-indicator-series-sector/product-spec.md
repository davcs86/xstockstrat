# Product Spec: fix-indicator-series-sector

**Type**: bug
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-30

---

## Problem Statement

Observed: for a strategy with `sector_param_overrides` (feature 217), `GetIndicatorSeries` computes
every component with the component's stored `params`. It resolves the overrides neither for the
symbol's current sector nor per bar, so the chart's indicator lines can differ from the series the
backtest, readiness and (after feature 374) the live loop compute for the same symbol.

Expected: the charted series of an overridden component use the same params the strategy's
evaluation uses for that symbol. Whether that is the symbol's current sector (the live surfaces) or
the as-of sector of each bar (the backtest) is a design decision.

## Reproduction Steps

1. Create a strategy with component `rsi` (`period` 14) and an override `rsi.period`:
   `default_value` 14, sector `TECHNOLOGY` → 10.
2. Request `GetIndicatorSeries` for that strategy on a symbol classified `TECHNOLOGY`.
3. The `rsi` series is computed with `period` 14 (the stored param), not 10.

## Root Cause Hypothesis

Feature 217 wired per-sector resolution into the backtest (per-bar `sector_by_bar`) and the
current-sector surfaces (`apply_sector`), but not into the chart path, which builds each component
from `definition.components` directly (`app/handlers/servicer.py` `GetIndicatorSeries`, the
`_compute_component(comp, closes)` call and its sibling branches).

## Affected Services

xstockstrat-analysis. Consumer surface (C-14): `xstockstrat-ui` charts the series
(`src/hooks/useIndicatorSeries.ts`, `src/lib/indicatorChart.ts`); no UI change is expected, only the
values it receives.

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
- The live loop and readiness paths (feature 374)
