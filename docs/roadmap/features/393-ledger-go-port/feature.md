# Feature: ledger-go-port

**Development Branch**: `claude/friendly-newton-lgk1l3`
**Created**: 2026-12-25
**Last Updated**: 2026-12-25

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-25 | `idea` → `draft` | /sdd-story | Product spec generated |
| 2026-12-25 | `draft` → `spec-ready` | /sdd-review | Product spec approved (3 warnings, addressed in the spec) |
| 2026-12-25 | `spec-ready` → `design-approved` | /sdd-design | Design debated (2 rounds, full) and approved; recon.md + debate.md + design.md written |

---

## Artifacts

- [Product Spec](product-spec.md) — requirements and governance
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- [Recon](recon.md) — grounded codebase dossier
- [Debate Register](debate.md) — settled decisions, rejected alternatives, objections
- [Design](design.md) — approved architecture
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec <slug>`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Reimplement `xstockstrat-ledger` in Go, in place, with behavior identical to the Node.js service, to
cut its resident memory (measured idle ~75 MiB → ~30 MiB class) and its homelab `mem_limit`. First of
the per-service Go ports; it also establishes the port template for the other direct-DB services.

## Reviewers

_(Auto-populated from docs/runbooks/reviewer-registry.md based on affected services and
change types. Override as needed for this feature. Snapshot finalized at /sdd-spec time —
re-run /sdd-spec if the registry changes.)_

| Role | Review Focus |
|---|---|
| Service owner — `xstockstrat-ledger` | Append-only invariant (no deletes or updates), event ordering, hypertable partition safety |
| Platform Lead | Service registry consistency (language column), inter-service dependency graph unchanged, CI job matrix |

## Next Action

`/sdd-spec ledger-go-port` — generate implementation spec from the approved design
