# Feature: strategy-eval-projection

**Development Branch**: `feature/strategy-eval-projection`
**Created**: 2026-11-28
**Last Updated**: 2026-11-30
**Committed to main**: 9ac340dc863dfac94df6e956f0390c1046dfcdf0
**Launched date**: 2026-11-30
**Archived**: 2026-12-02

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-28 | `idea` → `draft` | /sdd-story | Product spec generated. Feature 3 of 9 in `docs/roadmap/program-job-graph-analysis-pipeline.md` |
| 2026-11-28 | `draft` → `spec-ready` | /sdd-review | Product spec approved (round 1 failed on criteria 6 and 8/9; round 2 passed with advisory warnings, fixed in the spec). Overlap clean |
| 2026-11-29 | `spec-ready` → `design-approved` | /sdd-design | Design debated (4 rounds, full; round cap lifted by the operator) and approved; recon.md + debate.md + design.md written. Product spec and scenarios amended during the debate with operator sign-off (FR-13 and `@AC-31` to `@AC-71` added; marketdata added to the affected services; two additive proto fields). Feature 368 amended for benchmark symbols (368 D-68) |
| 2026-11-29 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 39 steps (test-first atomic units). Feature 368's code is not on the tree yet: its symbols are cited from its implementation spec and re-grounded at `/sdd-execute` |
| 2026-11-30 | `implementation-ready` → `in-progress` | /sdd-execute (sequential) | First step done (Steps 1+2); feature 368 merged to `main-dev` (#1649) before the branch was cut |
| 2026-11-30 | `in-progress` → `code-completed` | /sdd-execute (sequential) | All 39 steps done; `check-config-wiring --final` exit 0. Integration PR waits on feature 374 (hard merge-before-369, operator decision 2026-11-30) and the O-1 launch gate |

| 2026-11-30 | `code-completed` → `launched` | CI workflow | Promoted via PR #1657; committed 9ac340dc863dfac94df6e956f0390c1046dfcdf0 |
| 2026-12-02 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(1)/fails(2); pruned 5 spec(s) |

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

Evaluation jobs on the analysis job graph, one per symbol and closed daily bar, that evaluate every
snapshotted user's active strategies in isolation, write one result row per strategy and send state
transitions through an outbox with a dry-run dispatcher. Runs have retry passes and a closing job.
A projection read path for the two readiness RPCs is built behind a switch that stays on legacy.
The whole path runs in shadow beside the live loop and logs a parity report.

## Reviewers

_(Auto-populated from docs/runbooks/reviewer-registry.md based on affected services and
change types. Override as needed for this feature. Snapshot finalized at /sdd-spec time —
re-run /sdd-spec if the registry changes.)_

| Role | Review Focus |
|---|---|
| Proto Reviewer | Field number uniqueness per message, no breaking changes without deprecation comment, `buf lint` passes, `buf breaking` passes against dev trunk, BSR publication readiness |
| `xstockstrat-marketdata` service owner | OHLCV ingestion integrity, TimescaleDB hypertable partitioning, Alpaca feed idempotency |
| `xstockstrat-analysis` service owner | Backtest reproducibility, strategy scoring determinism, no look-ahead bias |
| `xstockstrat-config` service owner | Config key naming (`<service>.<category>.<key>`), environment (`production`/`staging`) / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability |
| DBA | Migration NNN numbering (no gaps, no conflicts), up+down pair present, hypertable partitioning strategy, index correctness, run-order compliance with `scripts/db-migrate.sh` |

## Next Action

`/sdd-review strategy-eval-projection impl-spec` — validate implementation spec, then `/sdd-execute strategy-eval-projection` (after feature 368 is on `main-dev`)
