# Product Spec: fix-watchdog-restart-flatten

**Type**: bug
**Severity**: SEV-2
**Created**: 2026-12-27

---

## Problem Statement

`docs/reports/2026-12-24-trading-watchdog-restart-flatten-defect.md`. When a bracket expires without protection, the watchdog closes the
position. After a restart the entry order is no longer in memory. The watchdog then only halted the account, and the position stayed open
without a stop. That was the stopgap of feature 390; the owner asked for this long-term fix.

## Functional Requirements

- FR-1. After a restart, the watchdog closes an Alpaca position when the broker proves that no stop works for it.
- FR-2. It closes at most what the entry bought, and at most what is still held and not protected by another bracket.
- FR-3. It never has a second closing order for the same bracket at the broker, and it sends no closing order for an account and symbol while
  another one works.
- FR-4. A position that turns out to be protected or already closed is not touched, and the account is not halted.
- FR-5. When something cannot be proved, or the closing order fails, the account is halted and the owner alerted, as before.
- FR-6. The owner is told when a closing order is sent.
- FR-7. IBKR accounts are halted, as before (owner's ruling in feature 390).

## Affected Services

`xstockstrat-trading`. No consumer changes.

## Fix Scope

- [x] No proto changes
- [x] No database migrations
- [x] No config key changes

## Out of Scope

- The path for an entry that is still in memory: `docs/reports/2026-12-27-trading-watchdog-sells-whole-position-defect.md`.
- A second alert for a closing order that waits, for example over a weekend.
