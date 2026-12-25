# Defect: cancelling a filled IBKR order records it as canceled and can cancel its protective legs

**Recorded**: 2026-12-24
**Severity**: SEV-3
**Impact type**: wrong-order-status
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-trading
**Config-only fix possible**: no

## Observed

`CancelOrder` does not check the order's own status. For a filled order on an IBKR account:

- IBKR refuses the cancel. The IBKR adapter reports that as an ordinary error, not as "not
  cancelable", so the service logs a WARN and carries on;
- the order is then written as CANCELED, although it filled. The fill stays in the ledger and in
  portfolio, so the order list and the position disagree;
- if the order has an ACTIVE bracket, its stop and take-profit are canceled at the broker and the
  bracket row is closed. The position is left without protection.

On Alpaca the same request is safe since feature 390: the refusal reads as "not cancelable", the
service re-reads the order and keeps the fill.

## Expected

A cancel of an order that has already filled changes nothing: the order keeps its filled status,
its bracket stays in place, and the caller is told the order can no longer be canceled.

## Reproduction

1. On an IBKR account, let an auto-sized entry fill and its bracket become ACTIVE.
2. Call `CancelOrder` for the entry order.
3. The order reads CANCELED, the bracket row reads CANCELED, and both legs were sent a cancel.

## Evidence

`services/xstockstrat-trading/internal/service/trading.go:1557`
> if err := entry.client.CancelOrder(ctx, order.BrokerOrderId); errors.Is(err, broker.ErrOrderNotCancelable) {

`services/xstockstrat-trading/internal/service/trading.go:1564`
> slog.WarnContext(ctx, "broker cancel failed", "order_id", req.OrderId, "broker_order_id", order.BrokerOrderId, "error", err)

`services/xstockstrat-trading/internal/service/trading.go:1574`
> o.Status = tradingv1.OrderStatus_ORDER_STATUS_CANCELED

`services/xstockstrat-trading/internal/service/trading.go:1591`
> } else if bracket != nil && bracket.Status == bracketStatusActive {

`services/xstockstrat-trading/internal/service/trading.go:1594`
> err := resolvedEntry.client.CancelOrder(legCtx, bracket.StopLegOrderID)

`services/xstockstrat-trading/internal/broker/ibkr.go:363`
> return fmt.Errorf("ibkr CancelOrder: status %d: %s", resp.StatusCode, body)

## Root cause hypothesis

The cancel path is fail-open for every broker error except the one the Alpaca adapter maps to "not
cancelable", and it has no guard on a finished order. The IBKR adapter maps no refusal to that error.

## Confidence

high
