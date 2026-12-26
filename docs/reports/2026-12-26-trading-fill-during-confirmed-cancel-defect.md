# Defect: shares filled just before a confirmed cancel are not recorded

**Recorded**: 2026-12-26
**Severity**: SEV-2
**Impact type**: wrong-order-state
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-trading
**Config-only fix possible**: no

## Observed

When the broker accepts a cancel, the order is marked CANCELED at once and is not read again. Shares that
filled after the last fill check (every 5 s) and before the cancel took effect are not recorded. The position
at the broker then differs, and reconciliation halts the account after two checks.

## Expected

The filled shares are recorded, also when the order ends as canceled.

## Reproduction

1. Place a limit order for 10 that fills in parts.
2. Cancel it within seconds after a part filled.
3. The order reads CANCELED without the filled shares; two checks later the account is halted.

Found by reading the code; not reproduced against a broker.

## Evidence

`services/xstockstrat-trading/internal/service/trading.go` (`CancelOrder`)
> o.Status = tradingv1.OrderStatus_ORDER_STATUS_CANCELED

`services/xstockstrat-trading/internal/service/trading.go` (`pollFills`)
> o.Status == tradingv1.OrderStatus_ORDER_STATUS_CANCELED ||

## Root cause hypothesis

A confirmed cancel is taken as "canceled with nothing more filled". The broker confirms only that it
received the request; the end state follows later.

## Confidence

high
