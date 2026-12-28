# Recon: fix-inactive-bracket-stop

**Created**: 2026-12-28
**From**: product-spec.md
**Tree**: main-dev with feature 416
**Affected services**: xstockstrat-trading

---

## Objective

Record an Alpaca bracket when its legs start to work, and tell the owner when they never will.

## Codebase Map

- **`xstockstrat-trading`** (Go), `internal/service/trading.go`
- `maybeSubmitBracket` runs at every fill, from `submitOrder` and `applyBrokerOrderStatus`; `createBracket` marks an Alpaca row ACTIVE at once
- `reconcileTick` accepts a leg without a record only while its entry has no fill (feature 414)
- `applyBrokerOrderStatus` is the only place that reads the end of an order, except the CANCELED write of `CancelOrder`
- `pollFollowedCancel` alerts for shares that fill after a cancel (feature 406)
- Readers of the row: `CancelOrder` (cancels the legs of an ACTIVE row), the watchdog, leg polling, and the portfolio service through
  `order.bracket_updated`

## Patterns to REUSE

- `emitOrderAlert` with the title "Check the stop" (feature 406), `unfilledEnd`, `recordFillBeforeEnd`

## Existing Business Rules (preserve / extend / change)

- **EXTEND** `fix-bracket-legs-unknown.feature`: the legs are recorded at the complete fill, so more legs count as known; `@AC-1`..`@AC-4` hold
- **PRESERVE** `fix-fill-during-cancel.feature` `@AC-7`; `alpaca-adaptive-rate-limit.feature` (cancel with an ACTIVE row);
  `live-paper-any-environment.feature` `@AC-160`
- **EXTEND** with `fix-inactive-bracket-stop.feature`

## Dependencies

- Proto/RPC: none. Migration: none. Config keys: none new. Inter-service edges: none. New env vars / ports: none

## Risks / Not-found

- `fails.md` (2026-08-05): vendor behaviour inferred. Nothing was observed on a paper account.

## Recommended Scope

One step in the trading service.
