# Feature: eval-parity-comparator-alignment

**Development Branch**: `feature/eval-parity-comparator-alignment`
**Created**: 2026-12-09
**Last Updated**: 2026-12-09

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-09 | `idea` → `draft` | /sdd-story | Product spec generated; follow-up of 385 (false unexplained mismatches) |
| 2026-12-09 | `draft` → `spec-ready` | /sdd-review | Product spec approved (round 3; round-2 blocker FR-8 coverage fixed, verified mechanically) |

---

## Artifacts

- [Product Spec](product-spec.md) — requirements and governance
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec eval-parity-comparator-alignment`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Stop the 385/369 parity comparators from reporting unexplained mismatches that are not
behaviour differences: pairs whose two sides read different bars, and float noise below the
comparison tolerance. One such row currently fails a whole gate session.

## Reviewers

_(Auto-populated from docs/runbooks/reviewer-registry.md based on affected services and
change types. Override as needed for this feature. Snapshot finalized at /sdd-spec time —
re-run /sdd-spec if the registry changes.)_

| Role | Review Focus |
|---|---|
| Service owner — `xstockstrat-analysis` | Backtest reproducibility, strategy scoring determinism, no look-ahead bias |

## Next Action

`/sdd-design eval-parity-comparator-alignment` — full design recommended (amends 381's binding gate contract; ledger same-instant trap)
