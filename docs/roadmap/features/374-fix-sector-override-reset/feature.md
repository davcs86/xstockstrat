# Feature: fix-sector-override-reset

**Type**: bug
**Development Branch**: `feature/fix-sector-override-reset`
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-30-analysis-sector-override-reset-to-default-defect.md` (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-30-analysis-sector-override-reset-to-default-defect.md`)
**Severity**: SEV-3
**Created**: 2026-11-30
**Last Updated**: 2026-11-30
**Committed to main**: f30804db44454e4960fe34218f3e06cfcd815082
**Launched date**: 2026-11-30
**Archived**: 2026-12-02

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-30 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `docs/reports/2026-11-30-analysis-sector-override-reset-to-default-defect.md` (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-30-analysis-sector-override-reset-to-default-defect.md`) |
| 2026-11-30 | `draft` → `spec-ready` | /sdd-review | Product spec approved (1 warning: overlap with 369 on the shared evaluation path) |
| 2026-11-30 | `spec-ready` → `design-approved` | /sdd-design | Design debated (2 rounds, full, plus an independent design-adversary review) and approved with the adversary's four changes; recon.md + debate.md + design.md written |
| 2026-11-30 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 3 steps |
| 2026-11-30 | `implementation-ready` → `in-progress` | /sdd-execute | Steps 1+2 (one unit) done: `apply_sector` clears overrides on its copy; regression tests at each scenario's layer |
| 2026-11-30 | `in-progress` → `code-completed` | /sdd-execute | All 3 steps done; `check-config-wiring --final` exit 0; scenarios promoted (C-16) |

| 2026-11-30 | `code-completed` → `launched` | CI workflow | Promoted via PR #1651; committed f30804db44454e4960fe34218f3e06cfcd815082 |
| 2026-12-02 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(2)/fails(1); pruned 5 spec(s); pruned 1 defect report(s) |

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

Live and readiness evaluation of a strategy with per-sector param overrides (feature 217) uses each
override's default value instead of the symbol's sector value, because `apply_sector` keeps the
overrides on its copy and the evaluator re-resolves them to the default bucket.

## Reviewers

Snapshot from `docs/runbooks/reviewer-registry.md` at `/sdd-spec` time (stable unless `/sdd-spec` re-runs).

| Reviewer | Review Focus | Steps |
|---|---|---|
| xstockstrat-analysis service owner | Backtest reproducibility, strategy scoring determinism, no look-ahead bias | 1 (service), 2 (test) |

Step 3 (docs) has no reviewer.

## Next Action

`/sdd-review fix-sector-override-reset impl-spec` — validate implementation spec, then `/sdd-execute fix-sector-override-reset`
