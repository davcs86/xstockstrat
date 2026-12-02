# Feature: fix-config-ui-per-user

**Type**: bug
**Development Branch**: `feature/fix-config-ui-per-user`
**Defect Report**: `docs/reports/2026-12-01-config-ui-per-user-self-service-text-contradicts-readonly-defect.md`
**Severity**: SEV-3
**Created**: 2026-12-01
**Last Updated**: 2026-12-01
**Committed to main**: 962f355e499dc16dc7d7c44dd35a04b7ad6ad78a
**Launched date**: 2026-12-02

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-01 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report |
| 2026-12-01 | `draft` → `spec-ready` | /sdd-review | Product spec approved (round 2; 0 warnings) |
| 2026-12-01 | `spec-ready` → `design-approved` | /sdd-design | Design debated (4 rounds, quick) and approved; scope widened to non-native env by user sign-off; recon.md + debate.md + design.md written |
| 2026-12-01 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 2 steps |
| 2026-12-01 | `implementation-ready` → `in-progress` | /sdd-execute | Step 1 done (sequential) |
| 2026-12-01 | `in-progress` → `code-completed` | /sdd-execute | Steps 1-2 done; red→green captured; integration PR pending |

| 2026-12-02 | `code-completed` → `launched` | CI workflow | Promoted via PR #1684; committed 962f355e499dc16dc7d7c44dd35a04b7ad6ad78a |
---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Recon](recon.md) · [Debate register](debate.md) · [Design](design.md)
- [Implementation Spec](implementation-spec.md) — 2 steps (gate fix + e2e cases)
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

config-ui per-user view shows the "per-user config is self-service" paragraph to non-admins alongside "Admin only: read-only view"; the paragraph must render only when the viewer can edit.

## Reviewers

_(Snapshot finalized by /sdd-spec on 2026-12-01: the distinct `**Reviewers**` across the 2 steps of implementation-spec.md, per docs/runbooks/reviewer-registry.md.)_

| Role | Review Focus |
|---|---|
| `xstockstrat-ui` owner | Config mutation safety, environment (`production`/`staging`) scope correctness, analytics display accuracy, Connect-RPC call safety (Steps 1 to 2) |

## Next Action

Integration PR `feature/fix-config-ui-per-user` → `main-dev` (promote scenarios + close defect report first), then CI watch
