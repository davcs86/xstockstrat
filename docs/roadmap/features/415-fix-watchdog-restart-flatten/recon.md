# Recon: fix-watchdog-restart-flatten

**Created**: 2026-12-27
**From**: product-spec.md
**Tree**: main-dev with features 413 and 414
**Affected services**: xstockstrat-trading

---

## Objective

Let the watchdog protect a position whose entry order is not in memory, without ever selling shares that are not the entry's.

## Codebase Map

- **`xstockstrat-trading`** (Go), `internal/service/trading.go`
- `checkBracketProtection` lists expired brackets on every tick and starts `flattenAndHalt`
- `flattenAndHalt` takes symbol, side and owner from `s.orders`, which boot fills with working orders only
- `submitOrder` saves an intent before it calls the broker; the broker gets `xss-<intent id>` as client order id
- `CancelOrder` and `ReplaceOrder` load a stored order into `s.orders`, a finished one too
- `migrations/006_order_intents.up.sql`: `intent_id` is a UUID column

## Alpaca's documentation (read 2026-12-27)

- The legs of a bracket become active only when the entry has filled completely; when one leg is canceled, so is the other.
- A client order id can be used once.
- The order list returns at most 500 orders, newest first.

## Patterns to REUSE

- `submitOrder` with a fixed intent id, `haltForLostEntryOrder`, `emitOrderAlert`, `ordersByID`, the leg ids of feature 414

## Existing Business Rules (preserve / extend / change)

- **CHANGE** `live-paper-any-environment.feature` `@AC-128`..`@AC-133`: the halt without an order now needs a broker that cannot be read
- **PRESERVE** the other rules of that suite: one account halts, the others go on; leg ids are kept; one alert
- **EXTEND** with `fix-watchdog-restart-flatten.feature`

## Dependencies

- Proto/RPC: none. Migration: none. Config keys: none new. Inter-service edges: none. New env vars / ports: none

## Risks / Not-found

- `fails.md` (2026-08-05): vendor behaviour inferred, and mocks that repeat the guess
- The behaviour was not observed on a paper account

## Recommended Scope

One step in the trading service.
