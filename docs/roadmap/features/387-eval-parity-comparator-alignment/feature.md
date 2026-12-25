# Feature: eval-parity-comparator-alignment

**Development Branch**: `feature/eval-parity-comparator-alignment`
**Created**: 2026-12-09
**Last Updated**: 2026-12-09
**Committed to main**: f0fa9bc601a770c74b1a0c087d41c0c384b79841
**Launched date**: 2026-12-25

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-09 | `idea` → `draft` | /sdd-story | Product spec generated; follow-up of 385 (false unexplained mismatches) |
| 2026-12-09 | `draft` → `spec-ready` | /sdd-review | Product spec approved (round 3; round-2 blocker FR-8 coverage fixed, verified mechanically) |
| 2026-12-09 | `spec-ready` → `design-approved` | /sdd-design | Design debated (5 rounds, full) and approved; recon.md + debate.md + design.md written |
| 2026-12-09 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 12 steps |
| 2026-12-09 | `implementation-ready` → `in-progress` | /sdd-execute | Sequential execution started (Step 1) |
| 2026-12-09 | `in-progress` → `code-completed` | /sdd-execute | All 12 steps done; full suite 2928 passed, 94.03% coverage |

| 2026-12-25 | `code-completed` → `launched` | CI workflow | Promoted via PR #1721; committed f0fa9bc601a770c74b1a0c087d41c0c384b79841 |
---

## Artifacts

- [Product Spec](product-spec.md) — requirements and governance
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- [Recon](recon.md) — grounded codebase dossier
- [Debate Register](debate.md) — D/R/O/P register (5 rounds)
- [Design](design.md) — approved architecture + 381 amendment appendix
- [Implementation Spec](implementation-spec.md)
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Stop the 385/369 parity comparators from reporting unexplained mismatches that are not
behaviour differences: pairs whose two sides read different bars, and float noise below the
comparison tolerance. One such row currently fails a whole gate session.

## Reviewers

Snapshot from `docs/runbooks/reviewer-registry.md` at /sdd-spec (2026-12-09); stable unless /sdd-spec re-runs.

| Role | Review Focus | Steps |
|---|---|---|
| Service owner — `xstockstrat-analysis` | Backtest reproducibility, strategy scoring determinism, no look-ahead bias | 1–10 (`service`/`test`) |
| — | none (`docs`) | 11, 12 |

## Next Action

`/sdd-review eval-parity-comparator-alignment impl-spec` — validate implementation spec, then `/sdd-execute eval-parity-comparator-alignment`
