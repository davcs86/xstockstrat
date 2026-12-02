# Feature: fix-histogram-buckets-wrong

**Type**: bug
**Development Branch**: `feature/fix-histogram-buckets-wrong`
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-30-histogram-buckets-wrong-for-seconds-unit-metrics-defect.md` (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-30-histogram-buckets-wrong-for-seconds-unit-metrics-defect.md`)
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
| 2026-11-30 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `docs/reports/2026-11-30-histogram-buckets-wrong-for-seconds-unit-metrics-defect.md` (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-30-histogram-buckets-wrong-for-seconds-unit-metrics-defect.md`) |
| 2026-11-30 | `draft` → `spec-ready` | /sdd-review | Product spec approved (1 warning: file overlap with in-flight 337) |
| 2026-11-30 | `spec-ready` → `design-approved` | /sdd-design | Design approved by the operator with four changes after an independent design-adversary pass (SOUND); recon.md, debate.md, design.md |
| 2026-11-30 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 11 steps |
| 2026-11-30 | `implementation-ready` → `in-progress` | /sdd-execute | First unit (Steps 1+2) done |
| 2026-11-30 | `in-progress` → `code-completed` | /sdd-execute | All 11 steps done; scenarios promoted (C-16) |

| 2026-11-30 | `code-completed` → `launched` | CI workflow | Promoted via PR #1657; committed 9ac340dc863dfac94df6e956f0390c1046dfcdf0 |
| 2026-12-02 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(1)/fails(2); pruned 5 spec(s); pruned 1 defect report(s) |

---

## Artifacts

- Product Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- Implementation Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Six seconds-unit histograms across five services are exported on the OTel SDK default bucket
boundaries, which are millisecond-scale, so their p50/p95 are interpolations inside one bucket.

## Next Action

`/sdd-execute fix-histogram-buckets-wrong sequential`
