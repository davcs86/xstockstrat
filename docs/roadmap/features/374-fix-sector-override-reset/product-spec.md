# Product Spec: fix-sector-override-reset

**Type**: bug
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-30-analysis-sector-override-reset-to-default-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-30

---

## Problem Statement

Observed: for a strategy with `sector_param_overrides` (feature 217), every current-sector
evaluation (the live loop and the servicer's `_sector_definition` callers: readiness, opportunities,
the readiness materializer) computes components with each override's `default_value`, not the value
for the symbol's current sector. Backtests, which pass a per-bar `sector_by_bar`, are correct, so
backtest/live parity is broken for these strategies.

Expected: a current-sector evaluation uses the override value for the symbol's current sector, the
same value a backtest uses for that sector.

## Reproduction Steps

1. A definition with component `sma` (`period` 20) and an override `sma.period` (`default_value` 20,
   sector 2 → 50).
2. `sector_params.apply_sector(definition, 2)` returns a copy with `period` 50 but with
   `sector_param_overrides` still set.
3. The evaluator, called with `sector_by_bar=None`, resolves every bar to `SECTOR_UNSPECIFIED` and
   `component_variants` overlays `default_value`: `period` 20 is computed.

## Root Cause Hypothesis

`apply_sector` (`app/services/sector_params.py`) keeps `sector_param_overrides` on its copy; the
evaluator's `sector_by_bar is None` branch (`app/services/evaluator.py:363`) then re-resolves them to
the default bucket. Measured on main-dev with a throwaway probe: applied 50.0, evaluated 20.0.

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
- Feature 369's evaluation job: it keeps parity with the live loop and inherits the fix through the shared path
