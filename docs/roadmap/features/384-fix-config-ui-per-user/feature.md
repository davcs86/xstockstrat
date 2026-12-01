# Feature: fix-config-ui-per-user

**Type**: bug
**Development Branch**: `feature/fix-config-ui-per-user`
**Defect Report**: `docs/reports/2026-12-01-config-ui-per-user-self-service-text-contradicts-readonly-defect.md`
**Severity**: SEV-3
**Created**: 2026-12-01
**Last Updated**: 2026-12-01

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-01 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report |
| 2026-12-01 | `draft` → `spec-ready` | /sdd-review | Product spec approved (round 2; 0 warnings) |
| 2026-12-01 | `spec-ready` → `design-approved` | /sdd-design | Design debated (4 rounds, quick) and approved; scope widened to non-native env by user sign-off; recon.md + debate.md + design.md written |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Recon](recon.md) · [Debate register](debate.md) · [Design](design.md)
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec fix-config-ui-per-user`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

config-ui per-user view shows the "per-user config is self-service" paragraph to non-admins alongside "Admin only: read-only view"; the paragraph must render only when the viewer can edit.

## Next Action

`/sdd-spec fix-config-ui-per-user` — generate implementation spec from the approved design
