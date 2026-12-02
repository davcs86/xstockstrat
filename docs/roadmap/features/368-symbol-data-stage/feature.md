# Feature: symbol-data-stage

**Development Branch**: `feature/symbol-data-stage`
**Created**: 2026-11-28
**Last Updated**: 2026-11-30
**Committed to main**: f30804db44454e4960fe34218f3e06cfcd815082
**Launched date**: 2026-11-30
**Archived**: 2026-12-02

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-28 | `idea` → `draft` | /sdd-story | Product spec generated. Feature 2 of 9 in `docs/roadmap/program-job-graph-analysis-pipeline.md` |
| 2026-11-28 | `draft` → `spec-ready` | /sdd-review | Product spec approved (round 1 failed on criteria 6 and 8/9; round 2 passed with advisory warnings, fixed in the spec). Overlap clean |
| 2026-11-28 | `spec-ready` → `design-approved` | /sdd-design | Design debated (5 rounds, full; round cap lifted by the operator) and approved; recon.md + debate.md + design.md written. Product spec and scenarios amended during the debate with operator sign-off (FR-13, FR-14 and `@AC-24` to `@AC-66` added) |
| 2026-11-28 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 30 steps |
| 2026-11-28 | `implementation-ready` → `implementation-ready` | /sdd-spec | Implementation spec regenerated (revision 2) with 40 steps, answering the advisory impl-spec review round 1; status unchanged |
| 2026-11-29 | `implementation-ready` → `implementation-ready` | operator (369 design gate) | Design and spec amended in place: the snapshot also lists active strategies' benchmark symbols (D-68; `@AC-67`, `@AC-68`); no step renumbered; status unchanged |
| 2026-11-30 | `implementation-ready` → `in-progress` | /sdd-execute (sequential) | Steps 1+2 (proto unit) done on `feature/symbol-data-stage` |
| 2026-11-30 | `in-progress` → `code-completed` | /sdd-execute (sequential) | All 40 steps done on `feature/symbol-data-stage`; `check-config-wiring --final` exit 0 |

| 2026-11-30 | `code-completed` → `launched` | CI workflow | Promoted via PR #1651; committed f30804db44454e4960fe34218f3e06cfcd815082 |
| 2026-12-02 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(2)/fails(2); pruned 5 spec(s) |

---

## Artifacts

- Product Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- Recon — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Debate Register — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Design — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Implementation Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

A daily stage on the analysis job graph that snapshots the symbol universe after the close and
runs one data job per symbol: a post-close fetch of the session's daily bar and of unconfirmed
history from marketdata, filings refreshed on a schedule, retry passes after an outage, an
automated vendor-finality check, and a durable coverage verdict and bar record per symbol that
program feature 3 evaluates from. EDGAR becomes the default fundamentals source.

## Reviewers

_(Snapshot finalized by `/sdd-spec` on 2026-11-28 from `docs/runbooks/reviewer-registry.md` and the
`**Reviewers**` lines of the implementation spec's 40 steps (revision 2: the same five roles).
Stable unless `/sdd-spec` re-runs.)_

| Role | Review Focus |
|---|---|
| `xstockstrat-analysis` service owner | Backtest reproducibility, strategy scoring determinism, no look-ahead bias |
| `xstockstrat-marketdata` service owner | OHLCV ingestion integrity, TimescaleDB hypertable partitioning, Alpaca feed idempotency |
| `xstockstrat-config` service owner | Config key naming (`<service>.<category>.<key>`), environment (`production`/`staging`) / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability |
| DBA | Migration NNN numbering (no gaps, no conflicts), up+down pair present, hypertable partitioning strategy, index correctness, run-order compliance with `scripts/db-migrate.sh` |
| Proto Reviewer | Field number uniqueness per message, no breaking changes without deprecation comment, `buf lint` passes, `buf breaking` passes against dev trunk, BSR publication readiness |

## Next Action

`/sdd-review symbol-data-stage impl-spec` — validate implementation spec, then `/sdd-execute symbol-data-stage`
