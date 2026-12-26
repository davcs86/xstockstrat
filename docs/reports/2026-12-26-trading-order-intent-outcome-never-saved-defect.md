# Defect: the outcome of an order, edit or cancel is never saved

**Recorded**: 2026-12-26
**Severity**: SEV-2
**Impact type**: order-not-sent
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-trading
**Config-only fix possible**: no

## Observed

`FinalizeIntent` binds `proto.Marshal` bytes to the JSONB columns `first_response` and
`latest_response` of `trading.order_intents`. PostgreSQL refuses the write (SQLSTATE 22P02), so the
row stays PENDING and the sweeper turns it UNKNOWN. Reconciliation completes a placement later, by
its client order id. A refused placement, an edit and a cancel stay UNKNOWN for good, and the same
request sent again is refused with "outcome is unknown".

## Expected

The outcome is saved when the broker answers. A request the broker refused can be sent again and
reaches the broker.

## Reproduction

1. With the US market closed, place a GTC limit order on an Alpaca paper account.
2. Edit its limit price. Alpaca answers 422 "cannot replace order in accepted status".
3. Read `trading.order_intents`: the edit's row is PENDING, a minute later UNKNOWN.
4. Send the same edit again: it is refused with "outcome is unknown".

## Evidence

Staging trading log, 2026-12-26 08:39:59 UTC:
> finalize replace intent (rejected) failed ... invalid input syntax for type json (SQLSTATE 22P02)

`services/xstockstrat-trading/internal/service/trading.go:1892`
> if marshaled, mErr := proto.Marshal(order); mErr == nil {

`services/xstockstrat-trading/migrations/006_order_intents.up.sql:11`
> first_response    JSONB,

## Root cause hypothesis

Binary protobuf is not JSON; the unit tests use an in-memory fake, so no test ever wrote the row to
PostgreSQL. In place since feature 101.

## Confidence

high
