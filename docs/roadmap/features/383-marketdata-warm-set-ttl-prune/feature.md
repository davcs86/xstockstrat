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
| 2026-12-01 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 10 steps |
| 2026-12-01 | `implementation-ready` → `in-progress` | /sdd-execute | Steps 1-3 done (sequential, atomic unit) |
| 2026-12-01 | `in-progress` | /sdd-execute | Steps 4-5 done (sequential, atomic unit) |
| 2026-12-01 | `in-progress` | /sdd-execute | Steps 6-7 done (sequential) |

---

## Artifacts

- [Product Spec](product-spec.md) — requirements and governance
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- [Recon](recon.md) — grounded codebase dossier
- [Debate Register](debate.md) — settled decisions, locked rejections, objections
- [Design](design.md) — approved architecture, rejected alternatives, open risks
- [Implementation Spec](implementation-spec.md) — 10 numbered steps, three atomic units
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
| `xstockstrat-config` service owner | Config key naming, environment / global-per-user scoping, WatchConfig stream stability |
| DBA | Migration NNN numbering (no gaps, no conflicts), up+down pair present, run-order compliance with `scripts/db-migrate.sh` (migration 064) |

## Next Action

`/sdd-review marketdata-warm-set-ttl-prune impl-spec` — validate implementation spec, then `/sdd-execute marketdata-warm-set-ttl-prune`
