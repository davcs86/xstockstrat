# Feature: fix-homelab-notify-identity

**Type**: bug
**Development Branch**: `claude/fix-homelab-notify-identity`
**GitHub Issue**: none (Issues disabled); defect report `docs/reports/2026-12-25-notify-homelab-identity-endpoint-missing-defect.md`
**Severity**: SEV-2
**Created**: 2026-12-26
**Last Updated**: 2026-12-26
**Committed to main**: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
**Launched date**: 2026-12-26

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-26 | `bug-reported` → `draft` | /sdd-triage | Track C, from the defect report |
| 2026-12-26 | `draft` → `in-progress` | direct fix | Owner approved the fix; see context.md for the skipped phases |

| 2026-12-26 | `code-completed` → `launched` | CI workflow | Promoted via PR #1749; committed f2021d3f2f2c17f9f60966067d5adf9bc11ff652 |
---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenarios (`@AC-*`, C-15)
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

`deploy/homelab/compose.yml` gave notify no `IDENTITY_ENDPOINT`, so no alert without a target user was sent as Web Push on
homelab. The variable is set and the render check refuses a release without it.

## Next Action

Merge, then check that notify starts without the `IDENTITY_ENDPOINT unset` line.
