# Feature: fix-set-auth-mode-untyped-param

**Type**: bug
**Development Branch**: `feature/fix-set-auth-mode-untyped-param`
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-29-set-auth-mode-untyped-param-defect.md` (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-29-set-auth-mode-untyped-param-defect.md`)
**Severity**: SEV-3
**Created**: 2026-11-29
**Last Updated**: 2026-11-29
**Committed to main**: f2ec333aa1bb6888af655faf03c1dee359627234
**Launched date**: 2026-11-30
**Archived**: 2026-12-02

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-29 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report |
| 2026-11-29 | `draft` → `spec-ready` | /sdd-review | Product spec approved (0 warnings, after 4 rounds) |
| 2026-11-29 | `spec-ready` → `design-approved` | /sdd-design | Design debated (3 rounds, full) and approved; recon.md + debate.md + design.md written |
| 2026-11-29 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 3 steps |
| 2026-11-29 | `implementation-ready` → `implementation-ready` | /sdd-spec | Re-spec (owner, impl-spec gate): Step 2 Verification states no coverage threshold for `scripts/`; still 3 steps |
| 2026-11-29 | `implementation-ready` → `implementation-ready` | /sdd-spec | Re-spec (owner, impl-spec re-review gate): Step 3 grep defect, Step 2 skip reason, Step 1 cases 5/6 off pytest summary text, exact @AC-1 Outline Gherkin; still 3 steps |
| 2026-11-29 | `implementation-ready` → `implementation-ready` | /sdd-spec | Re-spec 3 (narrow, final re-review): Step 1 stale-pointer grep now catches the backticked `CLAUDE.md:340` pointer, Step 2 acceptance check counts each Examples row, D-25 cited by ID; still 3 steps |
| 2026-11-29 | `implementation-ready` → `in-progress` | /sdd-execute | Step 1 done (sequential mode) |
| 2026-11-29 | `in-progress` → `code-completed` | /sdd-execute | Steps 1–3 done (sequential); config-wiring --final exit 0 |

| 2026-11-30 | `code-completed` → `launched` | CI workflow | Promoted via PR #1648; committed f2ec333aa1bb6888af655faf03c1dee359627234 |
| 2026-12-02 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(2)/fails(2); pruned 5 spec(s); pruned 1 defect report(s) |

---

## Artifacts

- Product Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Recon — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Debate Register — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Design — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- Implementation Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

`manage-users.py set-auth-mode` fails on a real PostgreSQL with `IndeterminateDatatype` on `$4`,
the untyped `environment` argument of `json_build_object` in its `pg_notify` payload; the
break-glass `set-auth-mode local` fails the same way.

## Reviewers

_(Snapshot finalized by /sdd-spec on 2026-11-29 from docs/runbooks/reviewer-registry.md and the
per-step `**Reviewers**` lines. The registry has no `scripts/` owner row; reviewers follow the services
whose harness or data the steps touch. Re-run /sdd-spec if the registry changes.)_

| Role | Review Focus |
|---|---|
| `xstockstrat-analysis` owner | Backtest reproducibility, strategy scoring determinism, no look-ahead bias (here: the shared `local_pg` real_pg harness its suite runs on) |
| `xstockstrat-config` owner | Config key naming (`<service>.<category>.<key>`), environment (`production`/`staging`) / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability (here: `config_changed` payload shape) |
| Platform Lead | Port uniqueness, service registry consistency, inter-service dependency graph correctness (here: CI gate parity — paths-filters, Postgres in `scripts-python`) |

## Next Action

`/sdd-review fix-set-auth-mode-untyped-param impl-spec` — validate implementation spec, then `/sdd-execute fix-set-auth-mode-untyped-param`
