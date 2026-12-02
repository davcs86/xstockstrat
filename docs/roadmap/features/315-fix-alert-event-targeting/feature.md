# Feature: fix-alert-event-targeting

**Type**: bug
**Development Branch**: `feature/fix-alert-event-targeting`
**GitHub Issue**: none (Issues disabled) — reports: docs/reports/2026-10-21-trading-untargeted-per-account-alerts-defect.md (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-21-trading-untargeted-per-account-alerts-defect.md`), docs/reports/2026-10-19-portfolio-concentration-logged-as-drawdown-defect.md (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-19-portfolio-concentration-logged-as-drawdown-defect.md`)
**Severity**: SEV-2
**Created**: 2026-11-10
**Last Updated**: 2026-11-26
**Committed to main**: 5eeca9c8d00bc549c14dcd852862574d806b0fd2
**Launched date**: 2026-11-27
**Archived**: 2026-12-01

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-10 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from 2 defect report(s) (clustered triage) |
| 2026-11-10 | `draft` → `spec-ready` | /sdd-review | Product spec approved (4 warnings) |
| 2026-11-20 | `spec-ready` → `design-approved` | /sdd-design | Design debated (3 rounds, full) and approved; recon.md + debate.md + design.md written |
| 2026-11-20 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 6 steps |
| 2026-11-21 | `implementation-ready` → `in-progress` | /sdd-execute sequential | → in-progress (sdd-batch-execute setup); steps 1–6 re-specced (respec 315905b4) |
| 2026-11-26 | `in-progress` → `code-completed` | /sdd-execute sequential | All 6 steps done (Step 6 docs last); `check-config-wiring.mjs --final` exit=0 |

| 2026-11-27 | `code-completed` → `launched` | CI workflow | Promoted via PR #1633; committed 5eeca9c8d00bc549c14dcd852862574d806b0fd2 |
| 2026-12-01 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(2)/fails(2); pruned 5 spec(s); pruned 2 defect report(s) |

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

Per-account risk signals lose their owner: trading's per-account halt and reconciliation CRITICAL alerts carry no
`TargetUserId` (owner gets no Web Push after feature 242), and portfolio records concentration breaches as
`portfolio.risk.drawdown_breach` ledger events with no user/account/symbol attribution.

## Reviewers

_(Snapshot finalized by /sdd-spec on 2026-11-20 from the `**Reviewers**` lines of all 6 steps and
docs/runbooks/reviewer-registry.md. Re-run /sdd-spec if the registry changes.)_

| Role | Review Focus |
|---|---|
| `xstockstrat-trading` owner | Order execution correctness, broker API safety, fill detection, paper-only dev invariant, position limit enforcement |
| `xstockstrat-portfolio` owner | P&L calculation accuracy, position snapshot consistency, concurrent write safety |
| Platform Lead | Cross-service architecture — the `packages/otel` alert rule (Step 5); `packages/otel` has no registry row |

## Next Action

`/sdd-review fix-alert-event-targeting impl-spec` — validate implementation spec, then `/sdd-execute fix-alert-event-targeting`
