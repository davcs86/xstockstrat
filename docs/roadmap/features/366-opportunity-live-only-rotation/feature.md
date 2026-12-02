# Feature: opportunity-live-only-rotation

**Development Branch**: `feature/opportunity-live-only-rotation`
**Created**: 2026-11-26
**Last Updated**: 2026-11-26
**Committed to main**: 5eeca9c8d00bc549c14dcd852862574d806b0fd2
**Launched date**: 2026-11-27
**Archived**: 2026-12-02

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-26 | `idea` → `draft` | /sdd-story | Product spec generated |
| 2026-11-26 | `draft` → `spec-ready` | /sdd-review | Product spec approved (4 warnings), round 2 after round-1 FAIL |
| 2026-11-26 | `spec-ready` → `design-approved` | /sdd-design | Design debated (5 rounds, full) and approved; recon.md + debate.md + design.md written |
| 2026-11-26 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 11 steps |
| 2026-11-26 | `implementation-ready` → `in-progress` | /sdd-execute | → in-progress (sdd-batch-execute setup) |
| 2026-11-26 | `in-progress` → `code-completed` | /sdd-execute | All 11 steps done (step 11 docs); `check-config-wiring.mjs --final` exit=0 |

| 2026-11-27 | `code-completed` → `launched` | CI workflow | Promoted via PR #1633; committed 5eeca9c8d00bc549c14dcd852862574d806b0fd2 |
| 2026-12-02 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(2)/fails(1); pruned 5 spec(s) |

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

Replace the opportunity compute's live-only truncation (only the top
`opportunity.max_live_only_symbols_per_compute` non-held signal symbols get live-strategy rows) with a
rotation across compute passes, so every live-covered signal symbol gets its strategy rows within a
bounded number of passes while per-compute cost stays capped.

## Reviewers

_(Auto-populated from docs/runbooks/reviewer-registry.md based on affected services and
change types. Override as needed for this feature. Snapshot finalized at /sdd-spec time —
re-run /sdd-spec if the registry changes.)_

| Role | Review Focus |
|---|---|
| xstockstrat-analysis owner | Backtest reproducibility, strategy scoring determinism, no look-ahead bias |
| DBA (analysis `030` cursor column; config `056` seed) | Migration NNN numbering (no gaps, no conflicts), up+down pair present, run-order compliance |
| xstockstrat-config owner (config `056` seed + SetConfig bounds) | Config key naming, environment / global-per-user scoping, WatchConfig stream stability |

## Next Action

`/sdd-review opportunity-live-only-rotation impl-spec` — validate implementation spec, then `/sdd-execute opportunity-live-only-rotation`
