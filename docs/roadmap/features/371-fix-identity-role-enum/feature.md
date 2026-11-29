# Feature: fix-identity-role-enum

**Type**: bug
**Development Branch**: `feature/fix-identity-role-enum`
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-29
**Last Updated**: 2026-11-29

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-29 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `2026-11-29-identity-role-enum-stringenums-mismatch-defect.md` |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec fix-identity-role-enum`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Identity maps the proto `Role` enum as numbers, but its grpc-js codec is ts-proto with
`stringEnums=true`: every role it sends encodes as `-1` (agent SSO auth answers 503) and every
role it receives is dropped (`SetUserRoles` wipes roles, `CreateUser` ignores them). Found in the
homelab SSO P2 staging cutover.

## Next Action

`/sdd-design fix-identity-role-enum` — recommended design depth **full** from triage; see context.md
