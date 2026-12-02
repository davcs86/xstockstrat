# Feature: fix-marketdata-doc-drift

**Type**: bug
**Development Branch**: `feature/fix-marketdata-doc-drift`
**GitHub Issue**: n/a (Issues disabled) — defect report [`docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md` (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md`)](../../../reports/2026-10-19-marketdata-claude-md-drift-defect.md (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md`))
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
| 2026-11-30 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md` (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md`) |
| 2026-11-30 | `draft` → `spec-ready` | /sdd-review | Product spec approved (5 warnings) |
| 2026-11-30 | `spec-ready` → `design-approved` | /sdd-design | Design debated (4 rounds, full) and approved; recon.md + debate.md + design.md written |
| 2026-11-30 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 1 step; @AC-1 narrowed to CLAUDE.md § Timeframe vocabulary (EXTEND, D-6/D-10) |
| 2026-11-30 | `implementation-ready` → `in-progress` | /sdd-execute | → in-progress (sdd-batch-execute setup); merged `origin/main-dev@7233c52`, step 1 line hints re-spec'd (conditional) |
| 2026-11-30 | `in-progress` → `code-completed` | /sdd-execute | Step 1 (docs) done: superseded note in CLAUDE.md § Timeframe vocabulary; findings row → § Resolved bullet; close-out checks pass |

| 2026-12-01 | `code-completed` → `launched` | CI workflow | Promoted via PR #1674; committed 095a942406b4f1011fb4f490b34be692cb669c7b |
| 2026-12-02 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(3)/fails(1); pruned 5 spec(s); pruned 1 defect report(s) |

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

## Reviewers

Snapshot from `docs/runbooks/reviewer-registry.md` (stable unless `/sdd-spec` re-runs).

| Step | Category | Reviewers |
|---|---|---|
| 1 | `docs` | None |

---

## Summary

Three marketdata doc/comment drifts: migration 001's `ohlcv.timeframe` comment lists the deprecated `1m`/`5m` set, `MarketDataHandler`'s comment still claims a Connect-RPC surface, and the CLAUDE.md `marketdata.fmp.enabled` row cites a drifted line number for `fundamentalsEnabled`.

## Next Action

`/sdd-review fix-marketdata-doc-drift impl-spec` — validate implementation spec, then `/sdd-execute fix-marketdata-doc-drift`
