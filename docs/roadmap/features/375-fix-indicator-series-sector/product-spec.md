# Product Spec: fix-indicator-series-sector

**Type**: bug
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-30

---

## Problem Statement

A **trader** who writes a strategy with per-sector component-param overrides (feature 217,
`StrategyDefinition.sector_param_overrides`) opens the symbol page chart (`xstockstrat-ui`, fed by
`AnalysisService.GetIndicatorSeries`, feature 125) to see why the strategy is or is not ready. The
chart computes every component with the component's stored `params`: it never resolves the overrides,
neither for the symbol's current sector nor per bar. So for a symbol in an overridden sector the
indicator lines the trader reads differ from the series the backtest and readiness compute for the
same symbol (and, after feature 374, the live loop).

Expected: the charted series of an overridden component use the params that the strategy's own
evaluation uses for that symbol. Whether the chart resolves the symbol's current sector (as the live
surfaces do) or the as-of sector of each bar (as the backtest does) is a design decision.

## Functional Requirements

- **FR-1.** For a strategy with `sector_param_overrides` and a symbol classified in a sector that has
  an override for a component param, `GetIndicatorSeries` computes that component's series with the
  override value.
- **FR-2.** When the symbol's sector has no override entry, the symbol is unclassified
  (`SECTOR_UNSPECIFIED`), or the classification lookup fails, the overridden component is computed
  with the override's `default_value`, and the RPC still succeeds (no component error is raised by
  the sector lookup itself).
- **FR-3.** A strategy without `sector_param_overrides` is charted exactly as today: same series,
  same `first_value_bars`, and no sector classification RPC is issued.
- **FR-4.** `ComponentSeries.first_value_bars` of an overridden component reflects the params the
  series was computed with.
- **FR-5.** Per-component fault isolation (feature 125) is kept: a component that fails to compute
  still yields `ComponentSeries.error` without failing the other components or the RPC.

## Reproduction Steps

1. Create a strategy with component `rsi` (`period` 14) and an override `rsi.period`:
   `default_value` 14, sector `TECHNOLOGY` → 10.
2. Request `GetIndicatorSeries` for that strategy on a symbol classified `TECHNOLOGY`.
3. The `rsi` series is computed with `period` 14 (the stored param), not 10.

## Root Cause Hypothesis

Feature 217 wired per-sector resolution into the backtest (per-bar `sector_by_bar`) and the
current-sector surfaces (`sector_params.apply_sector`), but not into the chart path:
`GetIndicatorSeries` (`services/xstockstrat-analysis/app/handlers/servicer.py`) builds each component
from `definition.components` directly and passes it unchanged to `_compute_component` /
`_assemble_component_series` and to `warmup.first_value_bars`.

## Affected Services

- xstockstrat-analysis

## Fix Scope

- [x] No proto changes anticipated
- [x] No database migrations anticipated
- [x] No config key changes anticipated

## Consumer Surface(s)

_Constitution **C-14**._

- [x] **UI** — no code change. The symbol page chart (`src/hooks/useIndicatorSeries.ts`,
  `src/lib/indicatorChart.ts`) renders the corrected series and warm-up for sector-override
  strategies (the user-visible change of this fix).
- [ ] **Agent** — none: no agent tool calls `GetIndicatorSeries`.
- [ ] **Notify** — none.

## Acceptance Criteria

See `acceptance.feature` — the regression scenario(s) that must fail on the buggy behavior and pass
after the fix (Constitution **C-15**). Plus: existing tests pass; affected service(s) smoke-tested on
dev.

## Out of Scope

- The live loop and the readiness / opportunity paths (feature 374 `fix-sector-override-reset`).
- Backtest sector resolution — already correct.
- Changing the sector classification source, the current-sector cache TTL, or the override schema.
- Refactoring unrelated to the bug; performance work unrelated to the fix.

## Open Questions

None. Current-sector vs per-bar resolution is settled at `/sdd-design`.
