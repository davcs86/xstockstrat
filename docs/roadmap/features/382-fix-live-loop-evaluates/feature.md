# Feature: fix-live-loop-evaluates

**Type**: bug
**Development Branch**: `feature/fix-live-loop-evaluates`
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md` (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md`)
**Severity**: SEV-2
**Created**: 2026-11-30
**Last Updated**: 2026-11-30
**Committed to main**: 095a942406b4f1011fb4f490b34be692cb669c7b
**Launched date**: 2026-12-01
**Archived**: 2026-12-02

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-30 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md` (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md`) |
| 2026-11-30 | `draft` → `spec-ready` | /sdd-review | Product spec approved after one in-place fix round (persona, FR-1..FR-3, consumer surface, `@FR` tags); 1 overlap warning |
| 2026-11-30 | `spec-ready` → `design-approved` | /sdd-design | Operator "APPROVE WITH FIXES + A" after the third independent adversary pass (approve-with-changes, no Floor breach); fixes D-23..D-31, once per closed session |
| 2026-11-30 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 13 steps |
| 2026-11-30 | `implementation-ready` → `in-progress` | /sdd-execute | Sequential mode; Steps 1–8 committed |
| 2026-11-30 | `in-progress` → `code-completed` | /sdd-execute | All 13 steps done; integration PR to `main-dev` |

| 2026-12-01 | `code-completed` → `launched` | CI workflow | Promoted via PR #1674; committed 095a942406b4f1011fb4f490b34be692cb669c7b |
| 2026-12-02 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(2)/fails(3); pruned 5 spec(s); pruned 1 defect report(s) |

---

## Artifacts

- Product Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- Implementation Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Recon — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Design — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

The analysis live loop reads `analysis.strategies` with a raw `fetch`, so `definition_json` arrives
as a JSONB string; `_row_to_strategy_definition` silently parses it into an empty definition. Every
live strategy has been evaluated with no components and empty rules, so no live alert has fired on
staging for at least 90 days.

## Reviewers

_Snapshot finalized by /sdd-spec on 2026-11-30 from the per-step **Reviewers** (docs/runbooks/reviewer-registry.md). Re-run /sdd-spec if the registry changes._

| Role | Review Focus |
|---|---|
| Service owner `xstockstrat-analysis` | Backtest reproducibility, strategy scoring determinism, no look-ahead bias (steps 1-12; step 13 docs: none) |

---

## Next Action

`/sdd-review fix-live-loop-evaluates impl-spec` — validate implementation spec, then `/sdd-execute fix-live-loop-evaluates`
