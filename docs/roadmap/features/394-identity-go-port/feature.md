# Feature: identity-go-port

**Development Branch**: `claude/identity-go-port`
**Created**: 2026-12-25
**Last Updated**: 2026-12-25
**Committed to main**: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
**Launched date**: 2026-12-26

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-25 | `idea` → `draft` | /sdd-story | Product spec generated |
| 2026-12-25 | `draft` → `spec-ready` | /sdd-review | Product spec approved (3 warnings) — approved by session under the operator's autonomy grant |
| 2026-12-25 | `spec-ready` → `design-approved` | /sdd-design | Design debated (2 rounds, full) and approved by session under the operator's autonomy grant; recon.md + debate.md + design.md written |
| 2026-12-25 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 17 steps |
| 2026-12-25 | `implementation-ready` → `in-progress` | /sdd-execute | Sequential execution started (one commit per step on the development branch) |
| 2026-12-25 | `in-progress` → `code-completed` | /sdd-execute | All 17 steps done; acceptance scenarios promoted (C-16) |

| 2026-12-26 | `code-completed` → `launched` | CI workflow | Promoted via PR #1749; committed f2021d3f2f2c17f9f60966067d5adf9bc11ff652 |
---

## Artifacts

- [Product Spec](product-spec.md) — requirements and governance
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- [Recon](recon.md) — grounded codebase dossier
- [Debate Register](debate.md) — settled decisions, rejected alternatives, objections
- [Design](design.md) — approved architecture and behavior tables
- [Implementation Spec](implementation-spec.md) — numbered steps with codebase evidence
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Reimplement `xstockstrat-identity` in Go, in place, with behavior identical to the Node.js service
(same gRPC contract, port, schema, config keys, JWT/bcrypt/token formats), to cut its resident memory
(measured idle ~78 MiB → ~30 MiB class) and its homelab `mem_limit`. Second of the per-service Go
ports; template is feature 393 `ledger-go-port`.

## Reviewers

_(Auto-populated from docs/runbooks/reviewer-registry.md based on affected services and
change types. Snapshot finalized at /sdd-spec time — re-run /sdd-spec if the registry changes.)_

| Role | Review Focus |
|---|---|
| Service owner — `xstockstrat-identity` | JWT expiry and rotation, secret store integration (never plaintext secrets in config) |
| Security | JWT claims minimal and wire-compatible with the UI (`jose`) and agent verifiers; password hashes interoperable with `scripts/manage-users.py`; SAN gates unchanged |
| Service owner — `xstockstrat-ui` | Test-only: the `dbTlsPlatformGuard` test stops expecting identity's Node `dbTls.ts` |
| Platform Lead | Service registry consistency (language column), inter-service dependency graph unchanged, CI job matrix |

## Next Action

Integration PR into `main-dev`, then verify the homelab staging rollout. Promotion to `main` is the owner's call.
