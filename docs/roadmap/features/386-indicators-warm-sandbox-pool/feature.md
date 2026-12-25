# Feature: indicators-warm-sandbox-pool

**Development Branch**: `feature/indicators-warm-sandbox-pool`
**Created**: 2026-12-09
**Last Updated**: 2026-12-09
**Committed to main**: f0fa9bc601a770c74b1a0c087d41c0c384b79841
**Launched date**: 2026-12-25

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-09 | `idea` → `draft` | /sdd-story | Product spec generated; follow-up of 385 (parity gate blocked on DO) |
| 2026-12-09 | `draft` → `spec-ready` | /sdd-review | Product spec approved (round 2; 5 advisory warnings) |
| 2026-12-09 | `spec-ready` → `design-approved` | /sdd-design | Design debated (5 rounds, full) and approved; recon.md + debate.md + design.md written |
| 2026-12-09 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 15 steps |
| 2026-12-09 | `implementation-ready` → `in-progress` | /sdd-execute | Sequential execution started (Steps 1-3 done) |
| 2026-12-09 | `in-progress` → `code-completed` | /sdd-execute | All 15 steps done; `check-config-wiring --final` exit 0; integration PR #1687 |

| 2026-12-25 | `code-completed` → `launched` | CI workflow | Promoted via PR #1721; committed f0fa9bc601a770c74b1a0c087d41c0c384b79841 |
---

## Artifacts

- [Product Spec](product-spec.md) — requirements and governance
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- [Recon](recon.md) — grounded codebase dossier
- [Debate Register](debate.md) — D/R/O/P register (5 rounds)
- [Design](design.md) — approved architecture
- [Implementation Spec](implementation-spec.md)
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Cut `ExecuteFormula` latency on small instances by serving each formula from a pre-started,
single-use sandbox child that has already imported numpy/pandas, and make a timed-out 385 legacy
opportunity compute release its pooled connection cleanly. Unblocks the 385 opportunity parity gate
on DO staging, where every session times out.

## Reviewers

_(Auto-populated from docs/runbooks/reviewer-registry.md based on affected services and
change types. Override as needed for this feature. Snapshot finalized at /sdd-spec time —
re-run /sdd-spec if the registry changes.)_

| Role | Review Focus |
|---|---|
| Service owner — `xstockstrat-indicators` | Formula sandboxing, numeric precision, timeout enforcement (`indicators.sandbox.timeout_ms`), no side-effects from formula execution |
| Service owner — `xstockstrat-analysis` | Backtest reproducibility, strategy scoring determinism, no look-ahead bias |
| Service owner — `xstockstrat-config` | Config key naming, environment / global-per-user scoping, WatchConfig stream stability (seed 065, seed-migration test, final gate) |
| DBA | Migration NNN numbering (no gaps, no conflicts), up+down pair present, run-order compliance with `scripts/db-migrate.sh` (config 065) |

## Next Action

Merge integration PR #1687 into `main-dev` once CI is green; then soak `sandbox.warm_pool_enabled=true` on DO staging before enabling in production
