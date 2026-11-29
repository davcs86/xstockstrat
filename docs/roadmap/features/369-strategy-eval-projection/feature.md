# Feature: strategy-eval-projection

**Development Branch**: `feature/strategy-eval-projection`
**Created**: 2026-11-28
**Last Updated**: 2026-11-29

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-28 | `idea` → `draft` | /sdd-story | Product spec generated. Feature 3 of 9 in `docs/roadmap/program-job-graph-analysis-pipeline.md` |
| 2026-11-28 | `draft` → `spec-ready` | /sdd-review | Product spec approved (round 1 failed on criteria 6 and 8/9; round 2 passed with advisory warnings, fixed in the spec). Overlap clean |
| 2026-11-29 | `spec-ready` → `design-approved` | /sdd-design | Design debated (4 rounds, full; round cap lifted by the operator) and approved; recon.md + debate.md + design.md written. Product spec and scenarios amended during the debate with operator sign-off (FR-13 and `@AC-31` to `@AC-71` added; marketdata added to the affected services; two additive proto fields). Feature 368 amended for benchmark symbols (368 D-68) |

---

## Artifacts

- [Product Spec](product-spec.md) — requirements and governance
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- [Recon](recon.md) — grounded codebase dossier
- [Debate Register](debate.md) — 42 decisions, 20 rejected alternatives, 22 objections
- [Design](design.md) — approved architecture
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec strategy-eval-projection`_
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
| `xstockstrat-analysis` service owner | Backtest reproducibility, strategy scoring determinism, no look-ahead bias |
| `xstockstrat-config` service owner | Config key naming (`<service>.<category>.<key>`), environment (`production`/`staging`) / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability |
| `xstockstrat-marketdata` service owner | Additive `stored_only` flags on `GetBars` and `GetSectorAsOf`; unset behaviour unchanged |
| DBA | Migration NNN numbering (no gaps, no conflicts), up+down pair present, hypertable partitioning strategy, index correctness, run-order compliance with `scripts/db-migrate.sh` |

## Next Action

`/sdd-spec strategy-eval-projection` — generate the implementation spec (after feature 368 in merge order)
