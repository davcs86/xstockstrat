# Feature: ledger-go-port

**Development Branch**: `claude/friendly-newton-lgk1l3`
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
| 2026-12-25 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated (17 steps); revised after advisory impl-spec review |
| 2026-12-25 | `implementation-ready` → `in-progress` | /sdd-execute | Sequential execution started (one commit per step on the development branch) |
| 2026-12-25 | `in-progress` → `code-completed` | /sdd-execute | All 17 steps done; scenarios promoted; integration PR #1718 |
| 2026-12-25 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 17 steps |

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

Reimplement `xstockstrat-ledger` in Go, in place, with behavior identical to the Node.js service, to
cut its resident memory (measured idle ~75 MiB → ~30 MiB class) and its homelab `mem_limit`. First of
the per-service Go ports; it also establishes the port template for the other direct-DB services.

## Reviewers

_(Snapshot finalized by /sdd-spec from docs/runbooks/reviewer-registry.md — re-run /sdd-spec if the
registry changes.)_

| Role | Review Focus |
|---|---|
| Service owner — `xstockstrat-ledger` | Append-only invariant (no deletes or updates), event ordering, hypertable partition safety |
| Service owner — `xstockstrat-ui` | No direct DB access (except audit log) — the `dbTlsPlatformGuard` test edit (Step 15) |
| Platform Lead | Service registry consistency (language column), inter-service dependency graph unchanged, CI job matrix |

## Next Action

`/sdd-review ledger-go-port impl-spec` — validate implementation spec, then `/sdd-execute ledger-go-port`
