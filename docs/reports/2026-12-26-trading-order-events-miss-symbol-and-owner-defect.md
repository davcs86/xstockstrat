# Defect: order.created and order.canceled events miss fields the snapshot consumer needs

**Recorded**: 2026-12-26
**Severity**: SEV-3
**Impact type**: incomplete-analytics
**Environment**: dev (main-dev @ 9e9d7cb2), staging
**Affected service(s)**: xstockstrat-trading, xstockstrat-analysis
**Config-only fix possible**: no

## Observed

xstockstrat-analysis builds an order snapshot from each `order.*` event and identifies the position
by owner, account, symbol and trading mode, all read from the event's payload. Several payloads lack
some of them:

- `order.canceled` from `CancelOrder` has only the order id and user id. The snapshot is taken for an
  empty symbol. Staging, 2026-12-26 08:42:54 UTC: `snapshot GetBars failed for :` (INVALID_ARGUMENT,
  "symbol required"), with the position id `<user>:alpaca-default::`.
- `order.canceled` and `order.rejected` from the fill poller have only the order id and symbol.
- `order.created` from `PlaceOrder` has no user id and no account id. Staging, 08:33:51 UTC:
  `snapshot for AAPL has no owner — indicators/signals skipped`.

A missing account becomes `alpaca-default`. These snapshots therefore carry a position id that no
real position has. Fill events carry all the fields, so positions still open and close correctly.

## Expected

Every `order.*` event the consumer reads carries `user_id`, `account_id`, `symbol` and
`trading_mode`, so its snapshot belongs to the right position.

## Reproduction

1. Place a paper order and cancel it before it fills.
2. In the xstockstrat-analysis log, find the two warnings above.

## Evidence

`services/xstockstrat-trading/internal/service/trading.go:1616`
> 		"order_id": req.OrderId, "user_id": middleware.FromContext(ctx).UserID,

`services/xstockstrat-trading/internal/service/trading.go:832`
> 		"status": orderStatus.String(), "trading_mode": mode.String(),

`services/xstockstrat-analysis/app/engine/pnl_pattern_consumer.py:571`
>         return f"{user_id}:{account_id}:{symbol}:{trading_mode}"

## Root cause hypothesis

Each emit site builds its payload by hand, with no shared set of required fields.

## Confidence

high
