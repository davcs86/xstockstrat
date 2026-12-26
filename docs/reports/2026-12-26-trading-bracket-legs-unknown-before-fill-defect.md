# Defect: bracket legs are not on record before their entry fills

**Recorded**: 2026-12-26
**Severity**: SEV-2
**Impact type**: false-halt
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-trading
**Config-only fix possible**: no

## Observed

An auto-sized entry on Alpaca carries a stop-loss and a take-profit order. xstockstrat stores their ids only
when the entry fills. Alpaca's documentation says every order of the group is listed on its own, so
reconciliation can see two unknown orders and halt the account while a limit entry waits for its fill.
The single-order read also does not ask for nested legs, so their ids may be missing after the fill too.

## Expected

The legs of an xstockstrat entry never halt its account.

## Reproduction

Not reproduced. To confirm on the paper account: place an auto-sized limit order that does not fill, and
wait for two reconciliation checks (two minutes).

## Evidence

`services/xstockstrat-trading/internal/service/trading.go` (`placeOrder`, after the broker answer)
> if order.FilledQty > 0 {

`services/xstockstrat-trading/internal/broker/alpaca.go` (`GetOrder`)
> fmt.Sprintf("%s/v2/orders/%s", c.baseURL(), brokerOrderID),

https://docs.alpaca.markets/docs/orders-at-alpaca
> Each order of the group is reported as an independent order in GET /v2/orders endpoint.

## Root cause hypothesis

The bracket row, which makes the legs known, is created by the fill, not by the submission.

## Confidence

medium
