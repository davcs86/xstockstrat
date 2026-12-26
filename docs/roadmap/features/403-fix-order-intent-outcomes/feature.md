# Feature: fix-order-intent-outcomes

**Type**: bug
**Development Branch**: `feature/fix-order-intent-outcomes`
**GitHub Issue**: none (Issues are disabled); reports `docs/reports/2026-12-26-trading-order-intent-outcome-never-saved-defect.md` and `docs/reports/2026-12-24-trading-repeated-edit-answered-from-stored-result-defect.md`
**Severity**: SEV-2
**Created**: 2026-12-26
**Last Updated**: 2026-12-26
**Committed to main**: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
**Launched date**: 2026-12-26

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-26 | `bug-reported` → `draft` | /sdd-triage | Two defect reports, one fix (owner's decision) |
| 2026-12-26 | `draft` → `code-completed` | /sdd-execute | Design reviewed in one round; fix and tests written |

| 2026-12-26 | `code-completed` → `launched` | CI workflow | Promoted via PR #1749; committed f2021d3f2f2c17f9f60966067d5adf9bc11ff652 |
---

## Artifacts

- [Product Spec](product-spec.md)
- [Acceptance Scenarios](acceptance.feature)
- [Design](design.md)
- [Context Log](context.md)

---

## Summary

The outcome of an order, edit or cancel is saved, and a request that the broker refused, or an edit the
order has moved on from, reaches the broker when it is sent again.
