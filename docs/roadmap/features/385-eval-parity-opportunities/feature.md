# Feature: eval-parity-opportunities

**Development Branch**: `feature/eval-parity-opportunities`
**Created**: 2026-12-01
**Last Updated**: 2026-12-01

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-01 | `idea` → `draft` | /sdd-story | Product spec generated |
| 2026-12-01 | `draft` → `spec-ready` | /sdd-review | Product spec approved (3 warnings) |
| 2026-12-02 | `spec-ready` → `design-approved` | /sdd-design | Design debated (full; 2 inline rounds + 5 independent adversary passes, revs 1–7) and approved by the user at rev 7; recon.md + debate.md + design.md written |

---

## Artifacts

- [Product Spec](product-spec.md) — requirements and governance
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- [Recon](recon.md) — grounded codebase dossier
- [Debate Register](debate.md) — settled decisions, locked alternatives, objections
- [Design](design.md) — approved architecture (rev 7)
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec eval-parity-opportunities`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Precursor to 381 `pipeline-cutover`: the data stage snapshots each session's signals and watchlist
bindings, a projection opportunity builder reads them, and two parity jobs compare the projection with
legacy (opportunities at evaluation close against an in-process legacy compute; readiness next morning),
producing the parity evidence 381's merge gate requires.

## Reviewers

_(Auto-populated from docs/runbooks/reviewer-registry.md based on affected services and
change types. Override as needed for this feature. Snapshot finalized at /sdd-spec time —
re-run /sdd-spec if the registry changes.)_

| Role | Review Focus |
|---|---|
| `xstockstrat-analysis` owner | Backtest reproducibility, strategy scoring determinism, no look-ahead bias |
| DBA | Migration NNN numbering (no gaps, no conflicts), up+down pair present, index correctness, run-order compliance with `scripts/db-migrate.sh` |
| Proto Reviewer + `packages/proto` owner | Field number uniqueness, backward compatibility, `buf lint` / `buf breaking` |

## Next Action

`/sdd-spec eval-parity-opportunities` — generate implementation spec from the approved design
