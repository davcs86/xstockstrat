# Feature: fix-identity-role-enum

**Type**: bug
**Development Branch**: `feature/fix-identity-role-enum`
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-29
**Last Updated**: 2026-11-29
**Committed to main**: f2ec333aa1bb6888af655faf03c1dee359627234
**Launched date**: 2026-11-30

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-29 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `2026-11-29-identity-role-enum-stringenums-mismatch-defect.md` |
| 2026-11-29 | `draft` → `design-approved` | /sdd-design | Design debated (4 rounds, full) and approved; recon.md + debate.md + design.md written |
| 2026-11-29 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 10 steps |
| 2026-11-29 | `implementation-ready` → `in-progress` | /sdd-execute (sequential) | Steps 1+2 done on `feature/fix-identity-role-enum` |
| 2026-11-29 | `in-progress` → `code-completed` | /sdd-execute (sequential) | Steps 1–10 done on `feature/fix-identity-role-enum`; integration PR to `main-dev` |

| 2026-11-30 | `code-completed` → `launched` | CI workflow | Promoted via PR #1648; committed f2ec333aa1bb6888af655faf03c1dee359627234 |
---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Recon](recon.md) — codebase dossier
- [Debate Register](debate.md) — D-1..D-26, R-1..R-9
- [Design](design.md) — approved architecture
- [Implementation Spec](implementation-spec.md)
- [Context Log](context.md) — session history, decisions, deviations

---

## Reviewers

Snapshot from `docs/runbooks/reviewer-registry.md` (written by /sdd-spec 2026-11-29; stable unless /sdd-spec re-runs).

| Reviewer | Focus | Steps |
|---|---|---|
| xstockstrat-identity owner | JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config) | 1, 2 |
| xstockstrat-agent owner | MCP tool contract stability (name, parameters, return shape) and `docs/runbooks/mcp-tools.md` parity; OAuth 2.1 edge-auth correctness and statelessness (no in-memory store — `instance_count > 1` must stay safe); admin `x-access-scope` forwarded only by the management tools; no secret values in tool output or the internal tool catalog | 4, 5, 6, 7, 8 |
| xstockstrat-ui owner | Connect-RPC call safety, config mutation safety, no secret values rendered in UI | 9 |

---

## Summary

Identity maps the proto `Role` enum as numbers, but its grpc-js codec is ts-proto with
`stringEnums=true`: every role it sends encodes as `-1` (agent SSO auth answers 503) and every
role it receives is dropped (`SetUserRoles` wipes roles, `CreateUser` ignores them). Found in the
homelab SSO P2 staging cutover.

## Next Action

`/sdd-review fix-identity-role-enum impl-spec` — validate implementation spec, then `/sdd-execute fix-identity-role-enum`
