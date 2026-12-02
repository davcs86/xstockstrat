# Feature: fix-edgar-fundamentals-have

**Type**: bug
**Development Branch**: `feature/fix-edgar-fundamentals-have`
**GitHub Issue**: n/a (Issues disabled) — defect report [`docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md` (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md`)](../../../reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md`))
**Severity**: SEV-3
**Created**: 2026-11-30
**Last Updated**: 2026-11-30
**Committed to main**: 095a942406b4f1011fb4f490b34be692cb669c7b
**Launched date**: 2026-12-01
**Archived**: 2026-12-02

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-30 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md` (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md`) |
| 2026-11-30 | `draft` → `spec-ready` | /sdd-review | Product spec approved (8 warnings) |
| 2026-11-30 | `spec-ready` → `design-approved` | /sdd-design | Design debated (3 rounds, full) and approved; recon.md + debate.md + design.md written |
| 2026-11-30 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 6 steps |
| 2026-11-30 | `implementation-ready` → `in-progress` | /sdd-execute | → in-progress (sdd-batch-execute setup) |
| 2026-11-30 | `in-progress` → `code-completed` | /sdd-execute | All 6 steps done (sequential; Step 6 runbook re-derive procedure) |

| 2026-12-01 | `code-completed` → `launched` | CI workflow | Promoted via PR #1674; committed 095a942406b4f1011fb4f490b34be692cb669c7b |
| 2026-12-02 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(1)/fails(1); pruned 5 spec(s); pruned 1 defect report(s) |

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

The EDGAR derivation maps one tag per quantity (`NetIncomeLoss`, `StockholdersEquity`), so filers that report under `ProfitLoss`, equity-including-NCI, or the `ifrs-full` taxonomy get no `net_income` / `stockholders_equity` / `roe` (24 symbols in the feature 340 homelab audit).

## Reviewers

| Role | Review Focus | Steps |
|---|---|---|
| xstockstrat-marketdata service owner | OHLCV ingestion integrity, TimescaleDB hypertable partitioning, Alpaca feed idempotency | 2, 3 |

Steps 1, 4, 5 and 6 are `docs` (no reviewer). No proto, migration or config step, so no Proto Reviewer, DBA or config-team role.

## Next Action

`/sdd-review fix-edgar-fundamentals-have impl-spec` — validate implementation spec, then `/sdd-execute fix-edgar-fundamentals-have`
