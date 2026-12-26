# Defect: a cancel whose outcome is uncertain shows the order as canceled

**Recorded**: 2026-12-26
**Severity**: SEV-2
**Impact type**: wrong-order-state
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-trading
**Config-only fix possible**: no

## Observed

When the broker answers a cancel with a 5xx, a timeout or a dropped connection, the order is marked
CANCELED although it may still work at the broker. The fill poller skips CANCELED orders, a second cancel
is refused as "outcome is unknown", and a later fill is never recorded: it halts the account.

## Expected

After an uncertain cancel the order keeps its status, the poller reads its real one, and the cancel can be
sent again.

## Reproduction

1. Place a limit order on an Alpaca account.
2. Cancel it while the broker answers DELETE with 503.
3. The order reads CANCELED; at the broker it still works.

Found by reading the code; not reproduced against a broker.

## Evidence

`services/xstockstrat-trading/internal/service/trading.go` (`CancelOrder`)
> // Cancel at broker if we have a broker order ID. Fail-open: the order is marked canceled
> // locally regardless of the broker response (a deliberate, pre-existing decision).

## Root cause hypothesis

A deliberate fail-open rule that predates live accounts. Changing it is the owner's decision.

## Confidence

high
