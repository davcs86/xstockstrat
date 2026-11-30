# Feature: fix-indicator-series-sector

**Type**: bug
**Development Branch**: `feature/fix-indicator-series-sector`
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-30
**Last Updated**: 2026-11-30

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-30 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `docs/reports/2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect.md` |
| 2026-11-30 | `draft` → `spec-ready` | /sdd-review | Product spec approved (1 warning). Round 1 failed criteria 1, 2, 8, 11 on the triage template; fixed in place |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec fix-indicator-series-sector`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

`GetIndicatorSeries` (the strategy chart) computes every component with its stored params and never
resolves feature-217 per-sector overrides, so the chart can disagree with what the backtest,
readiness and (after feature 374) the live loop compute for the same symbol.

## Next Action

`/sdd-design fix-indicator-series-sector` — full design recommended (the xstockstrat-ui consumer surface counts as a second service; current-sector vs per-bar resolution is open)
