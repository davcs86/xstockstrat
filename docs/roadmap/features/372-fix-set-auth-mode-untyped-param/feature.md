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
| 2026-11-29 | `spec-ready` → `design-approved` | /sdd-design | Design debated (3 rounds, full) and approved; recon.md + debate.md + design.md written |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Recon](recon.md) — grounded codebase dossier
- [Debate Register](debate.md) — settled decisions, rejected alternatives, objections
- [Design](design.md) — approved approach
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec fix-set-auth-mode-untyped-param`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

`manage-users.py set-auth-mode` fails on a real PostgreSQL with `IndeterminateDatatype` on `$4`,
the untyped `environment` argument of `json_build_object` in its `pg_notify` payload; the
break-glass `set-auth-mode local` fails the same way.

## Next Action

`/sdd-spec fix-set-auth-mode-untyped-param` — generate implementation spec from the approved design
