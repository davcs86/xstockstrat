# Defect: the bracket watchdog sells the whole position instead of the entry's shares

**Recorded**: 2026-12-27
**Severity**: SEV-2
**Impact type**: wrong-order
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-trading
**Config-only fix possible**: no

## Observed

When a bracket expires and its entry order is in memory, the watchdog sells everything the account holds of the symbol, not what the
entry bought. It takes the quantity from the portfolio service, which can still show shares that a closing order sold seconds ago. Two
expired brackets of one symbol can then sell the same shares twice and open a short position. It also marks the bracket CANCELED when the
broker takes the order, so an order that ends without a fill is not noticed, and it does not check whether a stop works.

## Expected

The watchdog treats an entry in memory like one that is not (feature 415): it proves at the broker that no stop works, closes at most the
entry's shares, and is done when the closing order has filled.

## Reproduction

1. Hold 100 shares of a symbol, then let an auto-sized entry for 10 more fill while its bracket cannot be activated.
2. After `trading.risk.max_unprotected_seconds` the watchdog sends an order for 110 shares.

Found by reading the code; not reproduced against a broker.

## Evidence

`services/xstockstrat-trading/internal/service/trading.go` (`flattenAndHalt`)
> qty := position.Qty

## Root cause hypothesis

`flattenAndHalt` sizes the order from `portfolio.GetPosition` and finishes the bracket on the broker's first answer.

## Confidence

high
