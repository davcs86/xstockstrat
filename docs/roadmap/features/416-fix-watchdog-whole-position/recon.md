# Recon: fix-watchdog-whole-position

**Created**: 2026-12-28
**From**: product-spec.md
**Tree**: main-dev with feature 415
**Affected services**: xstockstrat-trading

---

## Objective

Use the broker check of feature 415 for every expired Alpaca bracket, and make the IBKR path unable to sell what the entry did not buy.

## Codebase Map

- **`xstockstrat-trading`** (Go), `internal/service/trading.go`
- `flattenAndHalt` sized its order from `portfolio.GetPosition` and ended the bracket on the broker's first answer
- `protectLostEntry` (415) reads Alpaca's orders and positions; it was used only for an entry that is not in memory
- `submitOrder` keeps the intent open after a timeout, so a repeat with the same client order id is not sent again
- `ListExpiredProtection` returns a row on every tick until it is ACTIVE, CANCELED or FAILED
- The fill poller does not know IBKR's words (`Filled`, `Cancelled`): an IBKR closing order never reads FILLED
- `LoadInflightOrders` put stored open orders into `s.orders`, which looked like entries of this run

## Patterns to REUSE

- The whole 415 path, `haltForExpiredBracket` (415: `haltForLostEntryOrder`), `settleExpiredEntry`

## Existing Business Rules (preserve / extend / change)

- **CHANGE** `alpaca-adaptive-rate-limit.feature` `@AC-28`: one fixed client order id instead of four, and later ticks go on trying
- **CHANGE** `signal-map-instrumentation.feature` `@AC-1`, `@AC-2`, `@AC-57`: the portfolio lookup now exists on IBKR only, and a flat
  position halts instead of being looked up on every tick forever
- **EXTEND** `fix-watchdog-restart-flatten.feature` with `@AC-13`: a rate-limited read does not end the bracket
- **PRESERVE** `fix-watchdog-restart-flatten.feature` `@AC-1`..`@AC-12`; `live-paper-any-environment.feature` `@AC-77`, `@AC-101`, `@AC-102`, `@AC-108`;
  `fix-trading-config-plumbing.feature` `@AC-2`
- **EXTEND** with `fix-watchdog-whole-position.feature`

## Dependencies

- Proto/RPC: none. Migration: none. Config keys: none new. Inter-service edges: none. New env vars / ports: none

## Risks / Not-found

- `fails.md` (2026-08-05): vendor behaviour inferred, and mocks that repeat the guess. Nothing was observed on a paper account.

## Recommended Scope

One step in the trading service.
