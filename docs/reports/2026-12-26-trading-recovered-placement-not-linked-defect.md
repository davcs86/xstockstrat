# Defect: an order whose broker answer was lost is never linked to its broker order

**Recorded**: 2026-12-26
**Severity**: SEV-2
**Impact type**: wrong-order-state
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-trading
**Config-only fix possible**: no

## Observed

When Alpaca accepts an order but its answer is lost (timeout, dropped connection, 5xx),
`resolveUnknownIntents` later finds the order by its client order id and marks the intent COMPLETED. It
does not write the broker order id to the local order. The order stays NEW, its fills are not polled, and
a cancel marks it CANCELED without calling the broker. Reconciliation also sees the broker order as
unknown, which halts the account.

## Expected

The recovered order gets the broker order id and status it was matched with, so fills and cancels work and
the account does not halt.

## Reproduction

1. Place an order on an Alpaca account and drop the answer after Alpaca accepted it.
2. Wait for the sweeper and one reconciliation tick: the intent is COMPLETED.
3. Read the order: `broker_order_id` is empty. Cancel it: Alpaca receives nothing.

Found by reading the code; not reproduced against a broker.

## Evidence

`services/xstockstrat-trading/internal/service/trading.go` (`resolveUnknownIntents`)
> resolved, rerr := s.orderIntentRepo.ResolveUnknownIntent(ctx, intent.IntentID, newState, nil)

`services/xstockstrat-trading/internal/service/trading.go` (`pollFills`)
> if o.BrokerOrderId == "" || unroutable[o.AccountId] {

`services/xstockstrat-trading/internal/service/trading.go` (`CancelOrder`)
> if order.BrokerOrderId != "" {

## Root cause hypothesis

The match updates only the intent row; the broker order in hand is discarded.

## Confidence

high
