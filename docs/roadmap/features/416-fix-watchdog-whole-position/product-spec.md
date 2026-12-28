# Product Spec: fix-watchdog-whole-position

**Type**: bug
**Severity**: SEV-2
**Created**: 2026-12-28

---

## Problem Statement

`docs/reports/2026-12-27-trading-watchdog-sells-whole-position-defect.md`. When a bracket expired and its entry order was in memory, the
watchdog sold everything the account held of the symbol. It could sell the same shares twice, did not check for a working stop, and ended the
bracket as soon as the broker took the order. Feature 415 had solved this only for entries that are not in memory.

## Functional Requirements

- FR-1. The watchdog closes at most what the entry bought, and at most what is still held on the entry's side.
- FR-2. On Alpaca it always checks the orders and positions at the broker first, whether or not the entry is in memory.
- FR-3. On Alpaca a bracket ends when its closing order has filled. On IBKR it ends when the broker takes the order, because IBKR fills are not
  recognised yet; the alert asks the owner to check the fill.
- FR-4. It never sells the same shares for two brackets, and never sends a second closing order when the first has no clear answer.
- FR-5. After a rate limit it halts the account at once and keeps trying until the position is closed.
- FR-6. The owner is told when a closing order is sent.
- FR-7. IBKR after a restart still only halts (owner's ruling in feature 390).
- FR-8. On IBKR, a stop that this service placed itself is never answered with a closing order.

## Affected Services

`xstockstrat-trading`. No consumer changes.

## Fix Scope

- [x] No proto changes
- [x] No database migrations
- [x] No config key changes

## Out of Scope

- Recognising IBKR fills in the fill check (`services/xstockstrat-trading/docs/context-constitution-findings.md`). Until then automatic brackets
  practically never open on IBKR.
- The bracket of a partly filled entry: `docs/reports/2026-12-27-trading-partial-entry-shows-inactive-stop-defect.md`.
