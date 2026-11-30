# Feature: fix-notify-streamalerts-and

**Type**: bug
**Development Branch**: `feature/fix-notify-streamalerts-and`
**GitHub Issue**: n/a (Issues disabled) — defect report [`docs/reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md`](../../../reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md)
**Severity**: SEV-3
**Created**: 2026-11-30
**Last Updated**: 2026-11-30

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-30 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `docs/reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md` |
| 2026-11-30 | `draft` → `spec-ready` | /sdd-review | Product spec approved (4 warnings) |
| 2026-11-30 | `spec-ready` → `design-approved` | /sdd-design | Design debated (2 rounds, full) and approved; recon.md + debate.md + design.md written (auto-approved under the operator's standing design-gate authorization) |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Recon](recon.md) — grounded codebase dossier (Phase 0)
- [Debate Register](debate.md) — settled decisions, locked rejected alternatives, objections
- [Design](design.md) — approved design (2 rounds, full)
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec fix-notify-streamalerts-and`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

`StreamAlerts` filters by the request-body `user_id` (empty = every user's targeted alerts) and `AcknowledgeAlert` updates any `alert_id` with no owner check and records `acknowledged_by` from the body; both must move to the header-only NOTIFY-5 model `ListAlerts` already uses (left out of feature 312 by design D-11).

## Next Action

`/sdd-spec fix-notify-streamalerts-and` — generate implementation spec from the approved design
