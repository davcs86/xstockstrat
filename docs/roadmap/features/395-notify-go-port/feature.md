# Feature: notify-go-port

**Development Branch**: `claude/notify-go-port-n7k2`
**Created**: 2026-12-25
**Last Updated**: 2026-12-25

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-25 | `idea` → `draft` | /sdd-story | Product spec generated |

---

## Artifacts

- [Product Spec](product-spec.md) — requirements and governance
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec notify-go-port`_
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

`/sdd-review notify-go-port product-spec` — AI review of product spec before running /sdd-spec
