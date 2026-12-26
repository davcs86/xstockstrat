# Defect: a replacement Alpaca rejects after the original order filled loses the fill and halts the account

**Recorded**: 2026-12-24
**Severity**: SEV-2
**Impact type**: missing-fill-record
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-trading
**Config-only fix possible**: no

## Observed

On an Alpaca account an edit replaces the order with a new broker order, and xstockstrat follows
the new one (feature 390). If the original fills before the replacement takes effect, Alpaca
rejects the replacement. xstockstrat then:

- marks its order REJECTED, because the fill poll reads only the replacement;
- never records the original's fill on the order — no `order.filled` event, so that trade's
  realized P&L is missing;
- sees the filled original as an order it does not know and halts the account with the CRITICAL
  alert `unknown_broker_order`.

Positions stay correct, because the position sync reads them from the broker.

Recovery today: remove the account and register it again. The history filter of feature 390 then
ignores the finished original.

## Expected

The fill of the original is recorded on the order (FILLED, with its quantity and price, and an
`order.filled` event), the rejected replacement is noted, and the account is not halted.

## Reproduction

1. On an Alpaca account place a LIMIT order for 10 (broker order "b-1").
2. Edit it to quantity 7; Alpaca answers with the replacement "b-2".
3. Before the replacement takes effect, "b-1" fills for 10 and Alpaca rejects "b-2".
4. After the next fill poll the order is REJECTED with no fill; after two reconciliation runs the
   account is halted with reason `unknown_broker_order: b-1`.

The unit test `TestReconcileTick_RejectedReplacementOfAFilledOriginalHalts_F390_AC157` pins this
outcome.

## Evidence

`services/xstockstrat-trading/internal/service/trading.go:1906`
> o.BrokerOrderId = replaced.BrokerOrderID

`services/xstockstrat-trading/internal/service/trading.go:2177`
> brokerOrder, err := entry.client.GetOrder(pollCtx, order.BrokerOrderId)

`services/xstockstrat-trading/internal/service/trading.go:3007`
> unmatchedBrokerIDs = append(unmatchedBrokerIDs, boID)

## Root cause hypothesis

Once the replacement's id is adopted nothing reads the original again, and a rejected replacement
is not traced back to the order it was meant to replace. Automatic handling belongs to follow-up
feature 392 (`broker-account-adoption-baseline`).

## Confidence

high
