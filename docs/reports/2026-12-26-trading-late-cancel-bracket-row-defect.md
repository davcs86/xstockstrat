# Defect: a bracket stays active on record when its order is found canceled later

**Recorded**: 2026-12-26
**Severity**: SEV-3
**Impact type**: wrong-order-state
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-trading
**Config-only fix possible**: no

## Observed

When the fill check, not the cancel itself, finds a partly filled order canceled, the bracket row stays
ACTIVE and no bracket event is sent. If the broker dropped the stop-loss and take-profit with the order, the
position still shows a stop that no longer exists.

## Expected

The bracket row follows what the broker still holds for the filled shares.

## Reproduction

1. Let an auto-sized entry fill in part, so that its bracket is ACTIVE.
2. Cancel it at the broker's own site.
3. The order reads CANCELED; the bracket row is still ACTIVE.

Found by reading the code; not reproduced against a broker.

## Evidence

`services/xstockstrat-trading/internal/service/trading.go` (`applyBrokerOrderStatus`)
> case tradingv1.OrderStatus_ORDER_STATUS_CANCELED:

## Root cause hypothesis

The canceled case of the fill check sends one event and does not look at the bracket. What Alpaca does with
the legs of a partly filled, canceled entry has to be checked on the paper account first.

## Confidence

medium
