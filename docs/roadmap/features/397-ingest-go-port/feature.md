# Feature: ingest-go-port

**Development Branch**: `claude/ingest-go-port-1798181445`
**Created**: 2026-12-25
**Last Updated**: 2026-12-25
**Committed to main**: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
**Launched date**: 2026-12-26

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-25 | `idea` → `draft` | /sdd-story | Product spec generated |
| 2026-12-25 | `draft` → `spec-ready` | /sdd-review | Product spec approved (5 warnings, addressed in the spec) |
| 2026-12-25 | `spec-ready` → `design-approved` | /sdd-design | Design debated (3 rounds, full) and approved; recon.md + debate.md + design.md written |
| 2026-12-25 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 21 steps |
| 2026-12-25 | `implementation-ready` → `in-progress` | /sdd-execute | Sequential execution started (one commit per step pair on the development branch) |
| 2026-12-25 | `in-progress` → `code-completed` | /sdd-execute | All 21 steps done; scenarios promoted; one integration PR into `main-dev` |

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

Reimplement `xstockstrat-ingest` in Go, in place, with behavior identical to the Python service
apart from a closed lettered list of runtime-level differences, to cut its resident memory (measured
idle 68 MiB, homelab cap 192m) to the Go sibling class. Template: feature 393 `ledger-go-port`.

## Reviewers

_(Snapshot finalized by /sdd-spec from docs/runbooks/reviewer-registry.md — re-run /sdd-spec if the
registry changes.)_

| Role | Review Focus |
|---|---|
| Service owner — `xstockstrat-ingest` | Signal normalization correctness, idempotent ingestion, newsletter source schema stability |
| Service owner — `xstockstrat-agent` | MCP tool contract stability — the `test_tool_errors.py` / `test_peer_identity_parity.py` source pins repointed at the Go files |
| Service owner — `xstockstrat-ui` | The `self_serve_denial.json` fixture consumer keeps reading the same wire contract |
| Platform Lead | Service registry consistency (language column), inter-service dependency graph unchanged, CI job matrix |

## Next Action

Merge the integration PR, then verify the homelab staging rollout
