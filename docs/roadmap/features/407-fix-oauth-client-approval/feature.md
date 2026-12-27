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
| 2026-12-26 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 19 steps |
| 2026-12-26 | `implementation-ready` → `in-progress` | /sdd-execute | Step 1 done |
| 2026-12-26 | `in-progress` → `code-completed` | /sdd-execute | 18 steps done, Step 19 skipped (owner waiver); integration PR #1756 merged |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Recon](recon.md) — grounded codebase dossier
- [Debate Register](debate.md) — decisions, rejected alternatives, objections
- [Design](design.md) — approved architecture
- [Implementation Spec](implementation-spec.md)
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

In `auth.mode` `local` and `both`, the agent's built-in OAuth authorization server gives an application access to a
person's MCP tools without that person approving the application. The fix adds an approval step, ties an
authorization request to the browser that started it, gives it a lifetime, and closes the registration defaults.

## Reviewers

_(Snapshot finalized by /sdd-spec from docs/runbooks/reviewer-registry.md — re-run /sdd-spec if the
registry changes.)_

| Role | Review Focus |
|---|---|
| Service owner — `xstockstrat-agent` | OAuth 2.1 edge-auth correctness and statelessness (no in-memory store — `instance_count > 1` must stay safe); MCP tool contract unchanged; `docs/runbooks/mcp-tools.md` parity |
| Service owner — `xstockstrat-ui` | No secret values rendered in UI; Connect-RPC call safety; the approval page renders only what a verified `txn` holds |
| Service owner — `xstockstrat-config` | Config key naming (`<service>.<category>.<key>`), environment (`production`/`staging`) scoping — description-only migration |
| DBA | Migration NNN numbering (no gaps, no conflicts), up+down pair present, run-order compliance with `scripts/db-migrate.sh` |
| Security | JWT claims minimal, auth scope: the session rule on `POST /oauth/approve`, the browser binding, the origin check |
| Platform Lead | CI job matrix (path filters for the shared vector file); inter-service dependency graph unchanged |

## Next Action

`/promote` — the fix rides the next promotion to `main`. Before a deployment runs `auth.mode` `local` or `both`: set `agent` / `oauth.allowed_redirect_uris` and run the checks of the waived Step 19.
