# Defect: a repeated order edit is answered from the stored result and never reaches the broker

**Recorded**: 2026-12-24
**Severity**: SEV-2
**Impact type**: order-not-sent
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-trading
**Config-only fix possible**: no

## Observed

`ReplaceOrder` identifies an edit by a hash of the request content alone (order id and the new
values). An edit that finished — completed or rejected by the broker — keeps its row for good, so
every later request with the same content is answered from that row. No broker call is made and
the reply is a success carrying the order as it was stored then.

Two ways a user reaches it:

- Changing an order back to earlier values. Quantity 10 → 7 → 10 → 7: the last edit is answered
  with the stored result of the first one. The reply shows quantity 7; the order stays at 10 at
  the broker and in xstockstrat's tracked order.
- Retrying an edit the broker rejected. After the cause is fixed (for example buying power), the
  same edit returns the stored, unchanged order with no error and is not sent again.

Added 2026-12-26: against a real database the stored result is never written
(`2026-12-26-trading-order-intent-outcome-never-stored-defect.md`), so today the repeated edit is
refused instead of falsely answered. Fixing that report alone would expose this one; fix both together.

## Expected

An edit the user makes again after the order has changed since reaches the broker. Only a retry of
the same call that is still in flight, or whose answer was lost, is answered from the stored
result.

## Reproduction

1. Place a LIMIT order for 10 on any broker account (paper is enough).
2. `ReplaceOrder` with quantity 7 — the broker is called, the order shows 7.
3. `ReplaceOrder` with quantity 10 — the broker is called, the order shows 10.
4. `ReplaceOrder` with quantity 7 again — no broker call; the reply shows 7; `GetOrder` and the
   broker both still show 10.

## Evidence

`services/xstockstrat-trading/internal/service/order_intent.go:44`
> // no client nonce needed, since a content-identical replace/cancel on the same order safely collapses.

`services/xstockstrat-trading/internal/service/order_intent.go:50`
> intentID = uuid.NewSHA1(uuid.NameSpaceOID, sum).String()

`services/xstockstrat-trading/internal/service/order_intent.go:80`
> case repository.IntentStateCompleted, repository.IntentStateRejected:
> 	return intentActionReturnStored, false

`services/xstockstrat-trading/internal/service/trading.go:1866`
> case intentActionReturnStored:

`services/xstockstrat-trading/internal/service/trading.go:1871`
> return &stored, nil

`services/xstockstrat-trading/internal/service/trading.go:1893`
> if fErr := s.orderIntentRepo.FinalizeIntent(context.WithoutCancel(ctx), intentID, req.OrderId, repository.IntentStateRejected, marshaled); fErr != nil {

## Root cause hypothesis

The edit's intent id has no per-attempt part and finished intents never expire, so "the same
content, later" cannot be told from "a retry of the same call". A fix changes durable rule
`@AC-3 @feature-349` ("an identical replace returns the stored result without a second broker
call") and belongs to follow-up feature 392 (`broker-account-adoption-baseline`).

## Confidence

high
