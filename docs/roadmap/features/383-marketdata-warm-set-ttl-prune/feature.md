# Feature: marketdata-warm-set-ttl-prune

**Development Branch**: `feature/marketdata-warm-set-ttl-prune`
**Created**: 2026-12-01
**Last Updated**: 2026-12-01

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-01 | `idea` → `draft` | /sdd-story | Product spec generated (follow-up from feature 325, O-5) |
| 2026-12-01 | `draft` → `spec-ready` | /sdd-review | Product spec approved (5 warnings) |
| 2026-12-01 | `spec-ready` → `design-approved` | /sdd-design | Design debated (4 rounds, full) and approved; recon.md + debate.md + design.md written |

---

## Artifacts

- [Product Spec](product-spec.md) — requirements and governance
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- [Recon](recon.md) — grounded codebase dossier
- [Debate Register](debate.md) — settled decisions, locked rejections, objections
- [Design](design.md) — approved architecture, rejected alternatives, open risks
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec marketdata-warm-set-ttl-prune`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Marketdata's warm-symbol set only ever grows until the process restarts. Prune symbols no request has marked within a TTL so the quote poller, bar ingester and classification refresh stop doing work for symbols nobody reads.

## Reviewers

_(Auto-populated from docs/runbooks/reviewer-registry.md based on affected services and
change types. Override as needed for this feature. Snapshot finalized at /sdd-spec time —
re-run /sdd-spec if the registry changes.)_

| Role | Review Focus |
|---|---|
| `xstockstrat-marketdata` service owner | OHLCV ingestion integrity, TimescaleDB hypertable partitioning, Alpaca feed idempotency |
| `xstockstrat-config` service owner (new key seed) | Config key naming (`<service>.<category>.<key>`), environment / global-per-user scoping |

## Next Action

`/sdd-spec marketdata-warm-set-ttl-prune` — generate implementation spec from the approved design
