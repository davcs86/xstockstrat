# Feature: fix-link-recovered-order

**Type**: bug
**Development Branch**: `feature/fix-link-recovered-order`
**GitHub Issue**: none (Issues are disabled); report `docs/reports/2026-12-26-trading-recovered-placement-not-linked-defect.md`
**Severity**: SEV-2
**Created**: 2026-12-26
**Last Updated**: 2026-12-26

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-26 | `bug-reported` → `draft` | /sdd-triage | Owner asked for this fix before live trading |
| 2026-12-26 | `draft` → `code-completed` | /sdd-execute | Design reviewed in one round; fix and tests written |

---

## Artifacts

- [Product Spec](product-spec.md)
- [Acceptance Scenarios](acceptance.feature)
- [Design](design.md)
- [Context Log](context.md)

---

## Summary

An order Alpaca accepted, but whose answer was lost, is linked to Alpaca's order: its fills are tracked, a
cancel reaches Alpaca, and the account does not halt over its own order.
