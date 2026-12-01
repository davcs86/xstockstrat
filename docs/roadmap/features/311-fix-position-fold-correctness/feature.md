# Feature: fix-position-fold-correctness

**Type**: bug
**Development Branch**: `feature/fix-position-fold-correctness`
**GitHub Issue**: none (Issues disabled) — reports: `docs/reports/2026-10-06-portfolio-fill-fold-not-exactly-once-defect.md` (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-06-portfolio-fill-fold-not-exactly-once-defect.md`), `docs/reports/2026-10-21-portfolio-live-fold-sell-sign-loss-defect.md` (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-21-portfolio-live-fold-sell-sign-loss-defect.md`), `docs/reports/2026-10-21-trading-bracket-leg-fills-missing-from-realized-pnl-defect.md` (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-21-trading-bracket-leg-fills-missing-from-realized-pnl-defect.md`)
**Severity**: SEV-2
**Created**: 2026-11-10
**Last Updated**: 2026-11-27
**Committed to main**: 5eeca9c8d00bc549c14dcd852862574d806b0fd2
**Launched date**: 2026-11-27
**Archived**: 2026-12-01

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-10 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from 3 defect report(s) (clustered triage) |
| 2026-11-10 | `draft` → `spec-ready` | /sdd-review | Product spec approved (2 warnings) |
| 2026-11-20 | `spec-ready` → `design-approved` | /sdd-design | Design debated (11 rounds, full) and approved under the operator's standing authorisation (context.md:1522-1524); recon.md + debate.md + design.md written |
| 2026-11-20 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 27 steps |
| 2026-11-26 | `implementation-ready` → `implementation-ready` | /sdd-spec (re-spec) | Operator ruling 2026-11-21 added a real-Postgres trading test job: spec now 29 steps (new Steps 21-22; old 21-27 are now 23-29) |
| 2026-11-26 | `implementation-ready` → `in-progress` | /sdd-execute (sdd-batch-execute setup) | → in-progress (sdd-batch-execute setup); merged main-dev f802b184 and re-specced steps 3,5,7,9,14,16,19,23,25,26,28,29 against it |
| 2026-11-27 | `in-progress` → `code-completed` | /sdd-execute (sdd-batch-execute) | All 29 steps done (Step 29: service docs, findings and the `trading-db-test` CI row); `check-config-wiring.mjs --final` exit 0 |

| 2026-11-27 | `code-completed` → `launched` | CI workflow | Promoted via PR #1633; committed 5eeca9c8d00bc549c14dcd852862574d806b0fd2 |
| 2026-12-01 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(3)/fails(3); pruned 5 spec(s); pruned 3 defect report(s) |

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

Snapshot from the implementation spec's per-step `**Reviewers**` lines (stable unless `/sdd-spec` re-runs).

| Reviewer | Focus | Steps |
|---|---|---|
| DBA | Migration NNN numbering, up+down pair, index correctness | 1, 2 |
| xstockstrat-portfolio owner | P&L calculation accuracy, position snapshot consistency, concurrent write safety | 1, 3-13 |
| xstockstrat-trading owner | Order execution correctness, broker API safety, fill detection | 2, 14-27 |
| none (docs) | — | 28, 29 |

---

## Summary

The portfolio live position fold is wrong three ways: it re-applies the whole `order.filled` history on
every restart (and double-applies across overlapping processes), it folds every sell as a buy, and it
never sees bracket-leg exit fills because trading emits no ledger event for them.

## Next Action

Open the integration PR `feature/fix-position-fold-correctness` → `main-dev` (check `merge-order.md`). Its body carries the unenforced checklist item (portfolio stopped on every enabled staging target, `T_stop` recorded, `main-dev` frozen), quotes the first green `trading-db-test` run with 0 `--- SKIP`, and the operator answers the O-61 lines in `docs/runbooks/position-fold-cutover.md` §1 before the cutover.
