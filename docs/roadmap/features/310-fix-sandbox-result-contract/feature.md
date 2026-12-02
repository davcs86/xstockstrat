# Feature: fix-sandbox-result-contract

**Type**: bug
**Development Branch**: `feature/fix-sandbox-result-contract`
**GitHub Issue**: none (Issues disabled) — reports: `docs/reports/2026-10-19-sandbox-exit-reason-stderr-substring-defect.md` (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-19-sandbox-exit-reason-stderr-substring-defect.md`), `docs/reports/2026-10-19-sandbox-memory-used-bytes-always-zero-defect.md` (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-19-sandbox-memory-used-bytes-always-zero-defect.md`), `docs/reports/2026-10-22-indicators-missing-result-silent-success-defect.md` (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-22-indicators-missing-result-silent-success-defect.md`)
**Severity**: SEV-2
**Created**: 2026-11-10
**Last Updated**: 2026-11-26
**Committed to main**: 5eeca9c8d00bc549c14dcd852862574d806b0fd2
**Launched date**: 2026-11-27
**Archived**: 2026-12-01

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-10 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from 3 defect report(s) (clustered triage) |
| 2026-11-10 | `draft` → `spec-ready` | /sdd-review | Product spec approved (3 warnings) |
| 2026-11-20 | `spec-ready` → `design-approved` | /sdd-design | Design debated (3 rounds, full) and approved; recon.md + debate.md + design.md written |
| 2026-11-20 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 8 steps |
| 2026-11-21 | `implementation-ready` → `in-progress` | /sdd-execute | → in-progress (sdd-batch-execute setup); steps 5,6,8 re-specced (line anchors only) |
| 2026-11-26 | `in-progress` → `code-completed` | /sdd-execute | All 8 steps done (sequential, sdd-batch-execute); `check-config-wiring.mjs --final` exit=0 |

| 2026-11-27 | `code-completed` → `launched` | CI workflow | Promoted via PR #1633; committed 5eeca9c8d00bc549c14dcd852862574d806b0fd2 |
| 2026-12-01 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(2)/fails(3); pruned 5 spec(s); pruned 3 defect report(s) |

---

## Artifacts

- Product Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- Recon — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Debate Register — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Design — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- Implementation Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

The indicators sandbox's result contract is unreliable: `exit_reason` is inferred from forgeable stderr
substrings, `memory_used_bytes` is always 0, and a formula that never assigns `result` reports success
with `{}`.

## Reviewers

Snapshot from `docs/runbooks/reviewer-registry.md`, finalized by `/sdd-spec` on 2026-11-20. Re-run
`/sdd-spec` to pick up registry changes.

| Role | Review Focus |
|---|---|
| `xstockstrat-indicators` owner | Formula sandboxing, timeout enforcement, no side-effects from formula execution (Steps 1-4) |
| `xstockstrat-agent` owner | MCP tool contract stability (name, parameters, return shape) and `docs/runbooks/mcp-tools.md` parity (Steps 5-6) |
| `xstockstrat-ui` owner | Analytics display accuracy, Connect-RPC call safety (Step 7) |

Step 8 (`docs`) has no reviewer.

## Next Action

`/sdd-review fix-sandbox-result-contract impl-spec` — validate implementation spec, then `/sdd-execute fix-sandbox-result-contract`
