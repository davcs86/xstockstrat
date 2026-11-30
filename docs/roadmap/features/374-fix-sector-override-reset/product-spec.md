# Product Spec: fix-sector-override-reset

**Type**: bug
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-30-analysis-sector-override-reset-to-default-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-30

---

## Problem Statement

A **trader** who writes a strategy with per-sector component-param overrides (feature 217,
`StrategyDefinition.sector_param_overrides`) gets the sector's value in a backtest but each
override's `default_value` everywhere the strategy is evaluated against a symbol's **current**
sector:

- the live loop (`app/engine/live_loop.py`, entry/exit alerts),
- `EvaluateReadiness`, the readiness refresh kick, the readiness materializer, the opportunity
  compute and its unavailable-symbol retry (every `AnalysisServicer._sector_definition` caller).

So the alerts, readiness verdicts and opportunity rows the trader acts on are computed with different
params than the backtest that graded the strategy. That breaks feature 217's durable guarantee
`@feature-217 @AC-14` ("the same override applies on the live-snapshot surfaces (readiness,
opportunities, live loop)",
`services/xstockstrat-analysis/acceptance/sector-classification-strategy-params.feature`) and the
backtest/live parity the shared evaluator exists for.

Expected: a current-sector evaluation computes every overridden component with the value of the
symbol's current sector, exactly as a backtest does for a bar in that sector.

## Functional Requirements

- **FR-1.** A live-loop evaluation of a strategy with `sector_param_overrides` computes each
  overridden component with the override value of the symbol's current sector; when that sector has
  no override entry, or the sector is unknown (`SECTOR_UNSPECIFIED`, including a classification
  lookup failure), it uses the override's `default_value`.
- **FR-2.** The same holds for every current-sector evaluation in `xstockstrat-analysis`'s servicer
  path: `EvaluateReadiness`, the readiness refresh kick, the readiness materializer, the opportunity
  compute and its unavailable-symbol retry.
- **FR-3.** For one symbol and one sector, the params a current-sector evaluation uses equal the
  params a backtest uses for a bar classified in that sector (parity).
- **FR-4.** Strategies without `sector_param_overrides`, and backtests (which resolve a sector per
  bar), are unchanged: same params, same decisions.

## Reproduction Steps

1. A definition with component `sma` (`period` 20) and an override `sma.period` (`default_value` 20,
   sector 2 → 50).
2. `sector_params.apply_sector(definition, 2)` returns a copy with `period` 50 but with
   `sector_param_overrides` still set.
3. The evaluator, called with `sector_by_bar=None` (as every current-sector caller does), resolves
   every bar to `SECTOR_UNSPECIFIED`, and `component_variants` overlays `default_value`: `period` 20
   is computed.

## Root Cause Hypothesis

`apply_sector` (`app/services/sector_params.py`) keeps `sector_param_overrides` on its copy; the
evaluator's `sector_by_bar is None` branch (`app/services/evaluator.py:363`) then re-resolves them to
the default bucket. Measured on main-dev@a2d478d4 with a throwaway probe: applied 50.0, evaluated
20.0. The fix approach is a design decision (`/sdd-design`).

## Affected Services

- xstockstrat-analysis

## Fix Scope

- [x] No proto changes anticipated
- [x] No database migrations anticipated
- [x] No config key changes anticipated

## Consumer Surface(s)

_Constitution **C-14**._

- [x] **UI** — no code change. `xstockstrat-ui` shows the corrected values through its existing
  readiness and opportunity views (`/insights/opportunities`, the watchlist and symbol readiness
  views): rows for sector-override strategies change from default-param results to sector-param
  results.
- [x] **Agent** — no code change. The existing `list_opportunities` MCP tool returns the corrected
  rows.
- [x] **Notify** — no code change. Live-loop entry/exit alerts for sector-override strategies fire on
  the corrected transitions.

## Acceptance Criteria

See `acceptance.feature` — the regression scenario(s) that must fail on the buggy behavior and pass
after the fix (Constitution **C-15**). Plus: existing tests pass; affected service(s) smoke-tested on
dev.

## Out of Scope

- Backtest sector resolution (`sector_by_bar` per bar) — already correct.
- Feature 369's evaluation job (`app/jobs/evaluation_strategy.py`, unmerged): it calls the same shared
  path on purpose to keep parity with the live loop and inherits the fix.
- Changing the sector classification source, the current-sector cache TTL, or the override schema.
- Refactoring unrelated to the bug; performance work unrelated to the fix.

## Open Questions

None.
