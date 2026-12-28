# Product Spec: fix-inactive-bracket-stop

**Type**: bug
**Severity**: SEV-3
**Created**: 2026-12-28

---

## Problem Statement

`docs/reports/2026-12-27-trading-partial-entry-shows-inactive-stop-defect.md`. At the first partial fill of an Alpaca entry, xstockstrat records
its bracket as ACTIVE and shows a stop. According to Alpaca's documentation that stop works only once the entry has filled completely. If the entry
ends before that, the shares have no stop, the record keeps showing one, and nobody is told
(`docs/reports/2026-12-26-trading-late-cancel-bracket-row-defect.md`).

## Functional Requirements

- FR-1. An Alpaca bracket is recorded and shown only once its entry has filled completely.
- FR-2. The legs of an entry that has not filled completely do not halt the account.
- FR-3. When an auto-sized Alpaca entry ends partly filled, its owner gets one CRITICAL alert, also after an own cancel. Not when the account
  is no longer registered: nothing about the order is known then.
- FR-5. "Completely" is decided by the quantity as well as by the status.
- FR-4. IBKR brackets are unchanged: their legs are sent for the filled shares.

## Affected Services

`xstockstrat-trading`. No consumer changes.

## Fix Scope

- [x] No proto changes
- [x] No database migrations
- [x] No config key changes

## Out of Scope

- Selling the shares of an entry that ended partly filled, or placing a stop for them.
- An alert while a partly filled entry still works. Its position shows no stop.
- Bracket rows that the previous release recorded at a partial fill.
