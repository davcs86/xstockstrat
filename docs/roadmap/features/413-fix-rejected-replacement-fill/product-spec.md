# Product Spec: fix-rejected-replacement-fill

**Type**: bug
**Severity**: SEV-2
**Created**: 2026-12-27

---

## Problem Statement

`docs/reports/2026-12-24-trading-rejected-replacement-loses-original-fill-defect.md`. An Alpaca edit creates a new broker order. When the
original fills first, Alpaca rejects the new one. xstockstrat followed only the new one: the order ended REJECTED, the fill was never recorded
and the account was halted for an unknown order.

## Functional Requirements

- FR-1. A rejected replacement sends the order back to its original, and the original's state and fill are recorded.
- FR-2. When the original was itself replaced or does not exist, the rejection stands, with the shares the original filled.
- FR-3. An original that cannot be read, or is not settled, changes nothing; the next poll tries again.
- FR-4. A rejected, unfilled replacement does not halt the account.
- FR-5. The owner gets one alert that states what is in force.
- FR-6. A fill of the original that is read while the edit is on its way is recorded once, for the full quantity.

## Affected Services

`xstockstrat-trading`. Consumers: portfolio and analysis read `order.filled` as before; the new event `order.replace_rejected` has no reader.

## Fix Scope

- [x] No proto changes
- [x] No database migrations
- [x] No config key changes

## Out of Scope

- Orders that were stored REJECTED before this fix. Their accounts are recovered as before: remove and register again.
- A replacement that ends `canceled` instead of `rejected`.
- The rest of feature 392 (`broker-account-adoption-baseline`); this fix delivers its requirement about rejected replacements.
