# Defect: a partly filled entry shows a stop that is not active yet

**Recorded**: 2026-12-27
**Severity**: SEV-3
**Impact type**: wrong-order-state
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-trading
**Config-only fix possible**: no

## Observed

When an auto-sized Alpaca entry fills in part, its bracket is recorded as ACTIVE. Alpaca activates the stop-loss only once the
entry is completely filled, so the shares bought so far have no working stop.

## Expected

The bracket shows as active only when the stop works, or the owner is told that the shares have no stop.

## Reproduction

1. Place an auto-sized limit entry that fills in part.
2. The order shows a bracket stop; at Alpaca the stop is held.

Found by reading the code and Alpaca's documentation; not reproduced against a broker.

## Evidence

`services/xstockstrat-trading/internal/service/trading.go` (`createBracket`)
> // Bracket already attached atomically at entry SubmitOrder

https://docs.alpaca.markets/docs/orders-at-alpaca
> The second and third orders won't be active until the first order is completely filled.

## Root cause hypothesis

`createBracket` marks the row ACTIVE at the first fill and does not look at the state of the legs. If the entry then ends without
filling completely, nothing corrects the row; see `2026-12-26-trading-late-cancel-bracket-row-defect.md`.

## Confidence

medium
