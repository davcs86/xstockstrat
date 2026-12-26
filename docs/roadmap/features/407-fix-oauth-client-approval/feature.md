# Feature: fix-oauth-client-approval

**Type**: bug
**Development Branch**: `feature/fix-oauth-client-approval`
**GitHub Issue**: none — reported through a private security advisory (Issues are disabled; no report file under `docs/reports/`, see context.md)
**Severity**: SEV-2
**Created**: 2026-12-26
**Last Updated**: 2026-12-26

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-26 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from the code review finding |
| 2026-12-26 | `draft` → `design-approved` | /sdd-design | Design debated (3 rounds, full) and approved; recon.md + debate.md + design.md written |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Recon](recon.md) — grounded codebase dossier
- [Debate Register](debate.md) — decisions, rejected alternatives, objections
- [Design](design.md) — approved architecture
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec fix-oauth-client-approval`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

In `auth.mode` `local` and `both`, the agent's built-in OAuth authorization server gives an application access to a
person's MCP tools without that person approving the application. The fix adds an approval step, ties an
authorization request to the browser that started it, gives it a lifetime, and closes the registration defaults.

## Next Action

`/sdd-spec fix-oauth-client-approval` — generate implementation spec from the approved design
