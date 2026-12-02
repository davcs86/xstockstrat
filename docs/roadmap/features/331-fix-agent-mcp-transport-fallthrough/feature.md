# Feature: fix-agent-mcp-transport-fallthrough

**Type**: bug
**Development Branch**: `feature/fix-agent-mcp-transport-fallthrough`
**GitHub Issue**: none (Issues disabled) — reports: docs/reports/2026-10-19-agent-mcp-transport-stdio-fallthrough-defect.md (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-10-19-agent-mcp-transport-stdio-fallthrough-defect.md`)
**Severity**: SEV-3
**Created**: 2026-11-10
**Last Updated**: 2026-11-30
**Committed to main**: 095a942406b4f1011fb4f490b34be692cb669c7b
**Launched date**: 2026-12-01
**Archived**: 2026-12-02

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-10 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from 1 defect report(s) (clustered triage); converted from Track B to Track C by operator decision |
| 2026-11-10 | `draft` → `spec-ready` | /sdd-review | Product spec approved (2 warnings) |
| 2026-11-20 | `spec-ready` → `design-approved` | /sdd-design | Design debated (2 rounds, full) and approved; recon.md + debate.md + design.md written |
| 2026-11-20 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 3 steps |
| 2026-11-30 | `implementation-ready` → `in-progress` | /sdd-execute | → in-progress (sdd-batch-execute setup); steps 1,2,3 re-spec'd to the current codebase |
| 2026-11-30 | `in-progress` → `code-completed` | /sdd-execute | All 3 steps done (sequential); Step 3 docs landed |

| 2026-12-01 | `code-completed` → `launched` | CI workflow | Promoted via PR #1674; committed 095a942406b4f1011fb4f490b34be692cb669c7b |
| 2026-12-02 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(0)/fails(2); pruned 5 spec(s); pruned 1 defect report(s) |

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

## Reviewers

_Canonical snapshot from `/sdd-spec` (2026-11-20): the distinct `**Reviewers**` across all 3 steps of
implementation-spec.md, per docs/runbooks/reviewer-registry.md. Stable unless `/sdd-spec` re-runs._

| Role | Review Focus |
|---|---|
| `xstockstrat-agent` owner | MCP tool contract stability (name, parameters, return shape) and `docs/runbooks/mcp-tools.md` parity; OAuth 2.1 edge-auth correctness and statelessness (`instance_count > 1` stays safe) |

---

## Summary

With `MCP_TRANSPORT` unset or mistyped (e.g. `htp`), the agent silently starts the stdio transport — nothing listens on :9000 and no DO health check notices. The agent must fail closed in code instead of falling through to stdio.

## Next Action

`/sdd-review fix-agent-mcp-transport-fallthrough impl-spec` — validate implementation spec, then `/sdd-execute fix-agent-mcp-transport-fallthrough`
