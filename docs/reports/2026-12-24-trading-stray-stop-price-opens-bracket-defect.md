# Defect: a MARKET or LIMIT order with a stray stop price opens a bracket when it fills

**Recorded**: 2026-12-24
**Severity**: SEV-3
**Impact type**: latent-wrong-order
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-trading
**Config-only fix possible**: no

## Observed

A MARKET or LIMIT order placed with an explicit quantity (not auto-sized) keeps whatever
`stop_price` the request carried. When the fill poll sees it fill, the bracket hook treats that
stop price as the sign of an auto-sized entry:

- on Alpaca it writes a bracket row with empty leg ids and emits `order.bracket_updated`, although
  the order has no stop or take-profit at the broker;
- on IBKR the same hook would send opposite-side stop and take-profit orders. This is latent:
  IBKR fills are not recognised by the fill poll today.

Feature 390 closed the same gap for STOP, STOP_LIMIT and TRAILING_STOP orders only.

## Expected

A bracket is opened only for an order that was auto-sized. An order whose quantity the caller
chose gets no bracket row, no `order.bracket_updated` event and no extra broker orders, whatever
its stop price.

## Reproduction

1. With `trading.risk.bracket_orders_enabled` true, place a LIMIT order with quantity 10 and a
   `stop_price` of 95 on an Alpaca paper account.
2. Let it fill.
3. After the next fill poll `trading.order_brackets` holds an ACTIVE row for the order with empty
   leg ids, and the ledger holds an `order.bracket_updated` event for it.

## Evidence

`services/xstockstrat-trading/internal/service/trading.go:805`
> StopPrice:     req.StopPrice,

`services/xstockstrat-trading/internal/service/trading.go:2560`
> // Fill detected asynchronously — order.StopPrice is nonzero only for an auto-sized

`services/xstockstrat-trading/internal/service/trading.go:2562`
> s.maybeSubmitBracket(context.WithoutCancel(ctx), order, entry, brokerOrder, order.StopPrice, order.FilledAvgPrice,

`services/xstockstrat-trading/internal/service/trading.go:4529`
> if stopPrice <= 0 || !bracketOrdersEnabled {

`services/xstockstrat-trading/internal/service/trading.go:4592`
> resp, err := accountEntry.client.SubmitBracketLegs(ctx, order.BrokerOrderId, order.ClientOrderId, broker.BracketLegsRequest{

## Root cause hypothesis

Nothing stored on the order says it was auto-sized; the fill poll infers it from a non-zero stop
price. The clean rule needs a persisted flag (a migration) and belongs to follow-up feature 392
(`broker-account-adoption-baseline`).

## Confidence

high
