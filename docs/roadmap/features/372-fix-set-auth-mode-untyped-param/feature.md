# Feature: fix-set-auth-mode-untyped-param

**Type**: bug
**Development Branch**: `feature/fix-set-auth-mode-untyped-param`
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-29-set-auth-mode-untyped-param-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-29
**Last Updated**: 2026-11-29

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-29 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report |
| 2026-11-29 | `draft` → `spec-ready` | /sdd-review | Product spec approved (0 warnings, after 4 rounds) |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec fix-set-auth-mode-untyped-param`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

`manage-users.py set-auth-mode` fails on a real PostgreSQL with `IndeterminateDatatype` on `$4`,
the untyped `environment` argument of `json_build_object` in its `pg_notify` payload; the
break-glass `set-auth-mode local` fails the same way.

## Next Action

`/sdd-design fix-set-auth-mode-untyped-param quick` — quick design per the review rubric (features never `skip`); Track C triage recommended `skip` → `/sdd-spec fix-set-auth-mode-untyped-param` (owner's choice)
