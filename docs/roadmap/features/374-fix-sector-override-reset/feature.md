# Feature: fix-sector-override-reset

**Type**: bug
**Development Branch**: `feature/fix-sector-override-reset`
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-30-analysis-sector-override-reset-to-default-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-30
**Last Updated**: 2026-11-30

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-30 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `docs/reports/2026-11-30-analysis-sector-override-reset-to-default-defect.md` |
| 2026-11-30 | `draft` → `spec-ready` | /sdd-review | Product spec approved (1 warning: overlap with 369 on the shared evaluation path) |
| 2026-11-30 | `spec-ready` → `design-approved` | /sdd-design | Design debated (2 rounds, full, plus an independent design-adversary review) and approved with the adversary's four changes; recon.md + debate.md + design.md written |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Recon](recon.md) — grounded codebase dossier
- [Debate Register](debate.md) — decisions, rejected alternatives, objections
- [Design](design.md) — approved architecture
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec fix-sector-override-reset`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Live and readiness evaluation of a strategy with per-sector param overrides (feature 217) uses each
override's default value instead of the symbol's sector value, because `apply_sector` keeps the
overrides on its copy and the evaluator re-resolves them to the default bucket.

## Next Action

`/sdd-spec fix-sector-override-reset` — generate implementation spec from the approved design
