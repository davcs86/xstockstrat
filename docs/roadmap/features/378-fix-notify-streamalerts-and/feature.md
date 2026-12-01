# Feature: fix-notify-streamalerts-and

**Type**: bug
**Development Branch**: `feature/fix-notify-streamalerts-and`
**GitHub Issue**: n/a (Issues disabled) — defect report [`docs/reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md`](../../../reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md)
**Severity**: SEV-3
**Created**: 2026-11-30
**Last Updated**: 2026-11-30
**Committed to main**: 095a942406b4f1011fb4f490b34be692cb669c7b
**Launched date**: 2026-12-01

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-30 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `docs/reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md` |
| 2026-11-30 | `draft` → `spec-ready` | /sdd-review | Product spec approved (4 warnings) |
| 2026-11-30 | `spec-ready` → `design-approved` | /sdd-design | Design debated (2 rounds, full) and approved; recon.md + debate.md + design.md written (auto-approved under the operator's standing design-gate authorization) |
| 2026-11-30 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 6 steps |
| 2026-11-30 | `implementation-ready` → `in-progress` | /sdd-execute | → in-progress (sdd-batch-execute setup) |
| 2026-11-30 | `in-progress` → `code-completed` | /sdd-execute | All 6 steps done (sequential, sdd-batch-execute) |

| 2026-12-01 | `code-completed` → `launched` | CI workflow | Promoted via PR #1674; committed 095a942406b4f1011fb4f490b34be692cb669c7b |
---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Recon](recon.md) — grounded codebase dossier (Phase 0)
- [Debate Register](debate.md) — settled decisions, locked rejected alternatives, objections
- [Design](design.md) — approved design (2 rounds, full)
- [Implementation Spec](implementation-spec.md) — 6 steps (proto + proto-gen unit; notify service + test unit; /trader BFF header pin; docs)
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

`StreamAlerts` filters by the request-body `user_id` (empty = every user's targeted alerts) and `AcknowledgeAlert` updates any `alert_id` with no owner check and records `acknowledged_by` from the body; both must move to the header-only NOTIFY-5 model `ListAlerts` already uses (left out of feature 312 by design D-11).

## Reviewers

| Reviewer | Focus | Steps |
|---|---|---|
| Proto Reviewer | Field number uniqueness, no breaking change without deprecation comment, `buf lint` / `buf breaking` pass | 1, 2 |
| xstockstrat-notify owner | Stream delivery guarantees, backpressure handling, alert deduplication | 1, 2, 3, 4 |
| xstockstrat-ui owner | Connect-RPC call safety, trading UI correctness | 5 |

---

## Next Action

`/sdd-review fix-notify-streamalerts-and impl-spec` — validate implementation spec, then `/sdd-execute fix-notify-streamalerts-and`
