# Feature: notify-go-port

**Development Branch**: `claude/notify-go-port-n7k2`
**Created**: 2026-12-25
**Last Updated**: 2026-12-25
**Committed to main**: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
**Launched date**: 2026-12-26

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-25 | `idea` → `draft` | /sdd-story | Product spec generated |
| 2026-12-25 | `draft` → `spec-ready` | /sdd-review | Product spec approved (3 warnings, addressed in the spec) |
| 2026-12-25 | `spec-ready` → `design-approved` | /sdd-design | Design debated (2 rounds, full) and approved; recon.md + debate.md + design.md written |
| 2026-12-25 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 29 steps |
| 2026-12-25 | `implementation-ready` → `in-progress` | /sdd-execute | Sequential execution started (one commit per step on the development branch) |
| 2026-12-25 | `in-progress` → `code-completed` | /sdd-execute | All 29 steps done; scenarios promoted; integration PR #1727 |

| 2026-12-26 | `code-completed` → `launched` | CI workflow | Promoted via PR #1749; committed f2021d3f2f2c17f9f60966067d5adf9bc11ff652 |
---

## Artifacts

- [Product Spec](product-spec.md) — requirements and governance
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- [Recon](recon.md) — grounded codebase dossier
- [Debate Register](debate.md) — settled decisions, rejected alternatives, objections
- [Design](design.md) — approved architecture
- [Implementation Spec](implementation-spec.md) — numbered steps with codebase evidence
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Reimplement `xstockstrat-notify` in Go, in place, with behavior identical to the Node.js service, to
cut its resident memory (measured idle ~77 MiB) and its homelab `mem_limit`. Third of the per-service
Go ports; it follows the template of feature 393 (`ledger-go-port`).

## Reviewers

_(Auto-populated from docs/runbooks/reviewer-registry.md based on affected services and
change types. Override as needed for this feature. Snapshot finalized at /sdd-spec time —
re-run /sdd-spec if the registry changes.)_

| Role | Review Focus |
|---|---|
| Service owner — `xstockstrat-notify` | Stream delivery guarantees, backpressure handling, alert deduplication |
| Service owner — `xstockstrat-ui` | No direct DB access (except audit log) — the `dbTlsPlatformGuard` test edit |
| Platform Lead | Service registry consistency (language column), inter-service dependency graph unchanged, CI job matrix |

## Next Action

Merge PR #1727 into `main-dev`, then verify the homelab staging rollout (open threads in context.md)
