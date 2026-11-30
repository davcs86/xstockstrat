# Feature: fix-edgar-fundamentals-have

**Type**: bug
**Development Branch**: `feature/fix-edgar-fundamentals-have`
**GitHub Issue**: n/a (Issues disabled) — defect report [`docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md`](../../../reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md)
**Severity**: SEV-3
**Created**: 2026-11-30
**Last Updated**: 2026-11-30

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-30 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md` |
| 2026-11-30 | `draft` → `spec-ready` | /sdd-review | Product spec approved (8 warnings) |
| 2026-11-30 | `spec-ready` → `design-approved` | /sdd-design | Design debated (3 rounds, full) and approved; recon.md + debate.md + design.md written |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Recon](recon.md) — Phase 0 codebase dossier
- [Debate Register](debate.md) — D-1..D-14, R-1..R-8, O-1..O-5
- [Design](design.md) — approved architecture, rejected alternatives, open risks
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec fix-edgar-fundamentals-have`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

The EDGAR derivation maps one tag per quantity (`NetIncomeLoss`, `StockholdersEquity`), so filers that report under `ProfitLoss`, equity-including-NCI, or the `ifrs-full` taxonomy get no `net_income` / `stockholders_equity` / `roe` (24 symbols in the feature 340 homelab audit).

## Next Action

`/sdd-spec fix-edgar-fundamentals-have` — generate implementation spec from the approved design
