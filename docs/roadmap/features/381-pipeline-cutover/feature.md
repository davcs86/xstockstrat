# Feature: pipeline-cutover

**Development Branch**: `feature/pipeline-cutover`
**Created**: 2026-11-30
**Last Updated**: 2026-11-30

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-30 | `idea` → `draft` | /sdd-story | Product spec generated. Feature 4 of 9 in `docs/roadmap/program-job-graph-analysis-pipeline.md`. Paused for operator scope decisions (context.md) before `/sdd-review` |
| 2026-11-30 | `draft` → `spec-ready` | /sdd-review | Product spec approved after operator answers Q1–Q4 (round 1 inline; the independent spec-reviewer could not be spawned from this run). PASS WITH WARNINGS; overlaps with 325, 330, 333, 337 recorded |
| 2026-12-01 | `spec-ready` → `design-approved` | /sdd-design | Design debated (full; 25 adversary gate passes, revs 1–26; user approved with rev 26, D-64) and approved; recon.md + debate.md + design.md written |

---

## Artifacts

- [Product Spec](product-spec.md) — requirements and governance
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- [Recon](recon.md) — grounded codebase dossier (Phase 0)
- [Debate Register](debate.md) — settled decisions D-n, locked rejected alternatives R-n, gate rounds
- [Design](design.md) — approved architecture (rev 26)
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec pipeline-cutover`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Switch strategy alerts and the readiness and opportunity reads from the in-memory live loop and the
opportunity/readiness compute loops to the job-graph evaluation pipeline (features 367–369), after a
staging parity run, then retire the old loops, their caps and their config keys.

## Reviewers

_(Auto-populated from docs/runbooks/reviewer-registry.md based on affected services and
change types. Override as needed for this feature. Snapshot finalized at /sdd-spec time —
re-run /sdd-spec if the registry changes.)_

| Role | Review Focus |
|---|---|
| `xstockstrat-analysis` service owner | Backtest reproducibility, strategy scoring determinism, no look-ahead bias |
| `xstockstrat-config` service owner | Config key naming (`<service>.<category>.<key>`), environment (`production`/`staging`) / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability |
| `xstockstrat-ui` service owner | Trading UI correctness, analytics display accuracy, config mutation safety, Connect-RPC call safety, environment scope correctness, no secret values rendered in UI, no direct DB access (except audit log) |
| `xstockstrat-notify` service owner | Stream delivery guarantees, backpressure handling, alert deduplication |
| `xstockstrat-agent` service owner | MCP tool contract stability (name, parameters, return shape) and `docs/runbooks/mcp-tools.md` parity |
| DBA | Migration NNN numbering, up+down pair present, index correctness, run-order compliance with `scripts/db-migrate.sh` |

## Next Action

`/sdd-story eval-parity-opportunities` (precursor, gates AC-13 and the precursor-gated §8 rows), then `/sdd-spec pipeline-cutover`
