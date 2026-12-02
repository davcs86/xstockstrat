# Feature: fix-indicator-series-sector

**Type**: bug
**Development Branch**: `feature/fix-indicator-series-sector`
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect.md` (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect.md`)
**Severity**: SEV-3
**Created**: 2026-11-30
**Last Updated**: 2026-11-30
**Committed to main**: 9ac340dc863dfac94df6e956f0390c1046dfcdf0
**Launched date**: 2026-11-30
**Archived**: 2026-12-02

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-30 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `docs/reports/2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect.md` (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect.md`) |
| 2026-11-30 | `draft` → `spec-ready` | /sdd-review | Product spec approved (1 warning). Round 1 failed criteria 1, 2, 8, 11 on the triage template; fixed in place |
| 2026-11-30 | `spec-ready` → `design-approved` | /sdd-design | Design debated (2 rounds, full) plus an independent adversary pass; approved by the operator with the adversary's four changes; recon.md + debate.md + design.md written |
| 2026-11-30 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 3 steps (Steps 1+2 one unit, Step 3 docs) |
| 2026-11-30 | `implementation-ready` → `in-progress` | /sdd-execute | Steps 1+2 done (sequential) |
| 2026-11-30 | `in-progress` → `code-completed` | /sdd-execute | All 3 steps done; `check-config-wiring --final` exit 0 |

| 2026-11-30 | `code-completed` → `launched` | CI workflow | Promoted via PR #1657; committed 9ac340dc863dfac94df6e956f0390c1046dfcdf0 |
| 2026-12-02 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(1)/fails(2); pruned 5 spec(s); pruned 1 defect report(s) |

---

## Artifacts

- Product Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- Recon — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Debate Register — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Design — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Implementation Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

`GetIndicatorSeries` (the strategy chart) computes every component with its stored params and never
resolves feature-217 per-sector overrides, so the chart can disagree with what the backtest,
readiness and (after feature 374) the live loop compute for the same symbol.

## Next Action

`/sdd-execute fix-indicator-series-sector sequential` — execute the 3 steps
