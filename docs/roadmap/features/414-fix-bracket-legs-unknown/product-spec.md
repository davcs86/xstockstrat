# Product Spec: fix-bracket-legs-unknown

**Type**: bug
**Severity**: SEV-2
**Created**: 2026-12-27

---

## Problem Statement

`docs/reports/2026-12-26-trading-bracket-legs-unknown-before-fill-defect.md`. An auto-sized Alpaca entry carries a stop-loss and a take-profit
order. Their ids are recorded at the entry's first fill, but Alpaca lists them at once. While a limit entry waited, reconciliation saw two
unknown orders and halted the account.

## Functional Requirements

- FR-1. The legs of an unfilled entry that xstockstrat knows never halt its account.
- FR-2. A leg of an unknown entry, with a fill, changed at the broker's own site, or of a filled entry still halts when it has no record.
- FR-3. Reading a bracket entry returns the ids of its legs.

## Affected Services

`xstockstrat-trading`. No consumer changes.

## Fix Scope

- [x] No proto changes
- [x] No database migrations
- [x] No config key changes

## Out of Scope

- Recording the bracket at submission.
- The bracket shown for a partly filled entry: `docs/reports/2026-12-27-trading-partial-entry-shows-inactive-stop-defect.md`.
