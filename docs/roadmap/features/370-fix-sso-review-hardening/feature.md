# Feature: fix-sso-review-hardening

**Type**: bug
**Development Branch**: `claude/345-sso-security-nits`
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-28-sso-review-hardening-nits-defect.md` (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-28-sso-review-hardening-nits-defect.md`)
**Severity**: SEV-3
**Created**: 2026-11-28
**Last Updated**: 2026-11-28
**Committed to main**: f2ec333aa1bb6888af655faf03c1dee359627234
**Launched date**: 2026-11-30
**Archived**: 2026-12-02

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-28 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `2026-11-28-sso-review-hardening-nits-defect.md` (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-28-sso-review-hardening-nits-defect.md`) |
| 2026-11-28 | `draft` → `implementation-ready` | /sdd-spec | Implementation spec generated with 6 steps (design optional for Track C; not run) |
| 2026-11-28 | `implementation-ready` → `code-completed` | /sdd-execute (sequential) | Steps 1–6 done on `claude/345-sso-security-nits`; integration PR to `main-dev` |

| 2026-11-30 | `code-completed` → `launched` | CI workflow | Promoted via PR #1648; committed f2ec333aa1bb6888af655faf03c1dee359627234 |
| 2026-12-02 | `launched` | /sdd-archiver | Archived: synthesis → context.md + Ledger insights(1)/fails(1); pruned 2 spec(s); pruned 1 defect report(s) |

---

## Artifacts

- Product Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- Implementation Spec — pruned by /sdd-archiver; see [Context Log](context.md) Archive Synthesis
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Five defense-in-depth fixes from the independent security review of feature 345 (PR #1637): UI
middleware identity-header stripping, identity SSO RPCs refusing in `auth.mode` `local`, link
transaction bound to the session's refresh-token hash, SSO cookie hygiene, agent JWKS `use` filter.

## Reviewers

| Role | Focus |
|---|---|
| ui owner | auth edge |
| identity owner | auth RPCs |
| agent owner | MCP auth |

## Next Action

Integration PR review + merge by the coordinating session; the fix rides the next `/promote`
