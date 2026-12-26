# Feature: fix-identity-audit-delivery

**Type**: bug
**Development Branch**: `claude/friendly-newton-lgk1l3`
**GitHub Issue**: none (Issues disabled); defect report `docs/reports/2026-12-25-identity-audit-events-never-delivered-defect.md`, `docs/reports/2026-12-25-identity-audit-stalled-ledger-parks-handlers-defect.md`
**Severity**: SEV-2
**Created**: 2026-12-26
**Last Updated**: 2026-12-26

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-26 | `bug-reported` → `draft` | /sdd-triage | Track C, from the defect report |
| 2026-12-26 | `draft` → `in-progress` | direct fix | Owner approved the fix; see context.md for the skipped phases |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenarios (`@AC-*`, C-15)
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

identity never delivered an audit event: the Node.js encoder refused each one, and the Go port kept that on purpose. Delivery is
on, without e-mail addresses, with a 3-second limit and a log line of its own for a ledger that does not answer.

## Next Action

Merge once `xstockstrat-config` runs on Go on staging, then check the first `identity.user.*` event in the ledger.
