# Feature: fix-analysis-virtual-time

**Type**: bug
**Development Branch**: `feature/fix-analysis-virtual-time`
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-30-analysis-virtual-time-float-start-flake-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-30
**Last Updated**: 2026-11-30

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-11-30 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report `docs/reports/2026-11-30-analysis-virtual-time-float-start-flake-defect.md` |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec fix-analysis-virtual-time`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

The analysis test fixture `VirtualTime` starts on the real, fractional `loop.time()`, so the 5-second
virtual steps accumulate float error and the feature-368 ensure test
`test_a_pending_pass_advances_only_after_the_spacing` fails about 1 run in 4.

## Next Action

`/sdd-spec fix-analysis-virtual-time` — recommended design depth (skip) from triage; see context.md
