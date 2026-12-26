# Feature: fix-go-otlp-debug-logs

**Type**: bug
**Development Branch**: `claude/friendly-newton-lgk1l3`
**GitHub Issue**: none (Issues disabled); defect report `docs/reports/2026-12-25-go-otlp-log-bridge-exports-debug-defect.md`
**Severity**: SEV-3
**Created**: 2026-12-25
**Last Updated**: 2026-12-25
**Committed to main**: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
**Launched date**: 2026-12-26

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-25 | `bug-reported` → `draft` | /sdd-triage | Track C, from the defect report |
| 2026-12-25 | `draft` → `code-completed` | direct fix | Operator: "fix the debug log export now"; see context.md for the skipped phases |

| 2026-12-26 | `code-completed` → `launched` | CI workflow | Promoted via PR #1749; committed f2021d3f2f2c17f9f60966067d5adf9bc11ff652 |
---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario (`@AC-*`, C-15)
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

The Go services exported DEBUG log records to Grafana Cloud although stdout drops them. The shared log
bridge now applies an INFO floor to the OTLP side.

## Next Action

Merge, then confirm on staging that DEBUG volume is zero.
