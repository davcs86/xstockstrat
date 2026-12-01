# Feature: fix-notify-stream-contract

**Type**: bug
**Development Branch**: `feature/fix-notify-stream-contract`
**GitHub Issue**: none (Issues disabled) — reports: docs/reports/2026-10-19-notify-severities-type-runtime-mismatch-defect.md (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-19-notify-severities-type-runtime-mismatch-defect.md`), docs/reports/2026-10-19-notify-stream-ignores-backpressure-defect.md (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-19-notify-stream-ignores-backpressure-defect.md`)
**Severity**: SEV-3
**Created**: 2026-11-10
**Last Updated**: 2026-11-27
**Committed to main**: 5eeca9c8d00bc549c14dcd852862574d806b0fd2
**Launched date**: 2026-11-27
**Archived**: 2026-12-01

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-10 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from 2 defect report(s) (clustered triage) |
| 2026-11-10 | `draft` → `spec-ready` | /sdd-review | Product spec approved (3 warnings) |
| 2026-11-20 | `spec-ready` → `design-approved` | /sdd-design | Design debated (5 rounds, full) and approved; recon.md + debate.md + design.md written |
| 2026-11-20 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 8 steps |
| 2026-11-26 | `implementation-ready` → `in-progress` | /sdd-execute | → in-progress (sdd-batch-execute setup) |
| 2026-11-27 | `in-progress` → `code-completed` | /sdd-execute | All 8 steps done (Step 8 last); `check-config-wiring.mjs --final` exit 0 |

| 2026-11-27 | `code-completed` → `launched` | CI workflow | Promoted via PR #1633; committed 5eeca9c8d00bc549c14dcd852862574d806b0fd2 |
| 2026-12-01 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(4)/fails(2); pruned 5 spec(s); pruned 2 defect report(s) |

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

notify's `StreamAlerts` fan-out has two contract gaps: the subscriber severity filter is typed `number[]` while
string enums arrive at runtime (tested only with numbers), and `call.write()` backpressure is ignored, so a stalled
client buffers every alert in notify's memory without bound.

## Reviewers

_(Snapshot from docs/runbooks/reviewer-registry.md, finalized at /sdd-spec time — re-run /sdd-spec if the
registry changes.)_

| Role | Review Focus |
|---|---|
| `xstockstrat-notify` owner | Stream delivery guarantees, backpressure handling, alert deduplication |

## Next Action

`/sdd-review fix-notify-stream-contract impl-spec` — validate implementation spec, then `/sdd-execute fix-notify-stream-contract`
