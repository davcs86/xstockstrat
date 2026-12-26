# Defect: the outcome of an order, edit or cancel is never stored on its order intent

**Recorded**: 2026-12-26
**Severity**: SEV-2
**Impact type**: retry-refused
**Environment**: dev (main-dev @ 9e9d7cb2), staging; the same code is on `main`
**Affected service(s)**: xstockstrat-trading
**Config-only fix possible**: no

## Observed

`FinalizeIntent` fails for every order placement, edit and cancel that reaches it. The service logs a
warning and answers the caller normally, so nothing is visible at the time. On staging on 2026-12-26
all four calls failed (08:33:51, 08:39:59, 08:40:18, 08:42:54 UTC): one placement, two edits the
broker refused, one cancel:

```text
finalize order intent (completed) failed    ERROR: invalid input syntax for type json (SQLSTATE 22P02)
finalize replace intent (rejected) failed   ERROR: invalid input syntax for type json (SQLSTATE 22P02)
finalize cancel intent failed               ERROR: invalid input syntax for type json (SQLSTATE 22P02)
```

The order itself is placed, edited or canceled correctly, and no duplicate order is sent. What
follows, by reading the code (not exercised end to end):

- The intent stays PENDING until the sweeper marks it UNKNOWN, although the outcome was known.
- The same edit sent again, for example after the broker refused it, is refused with
  "still pending" and then "outcome is unknown; verify with the broker before retrying". Nothing
  moves such an intent on: reconciliation matches the broker's orders by a client order id derived
  from the intent, which only a placement carries.
- A retried placement gets the same refusals instead of the order that was placed. If
  reconciliation has marked the intent COMPLETED, it does so without a response, and the retry is
  answered with an empty order and no error.

## Expected

The outcome and the order are stored on the intent, and a retry of the same call gets that order.

## Reproduction

1. Apply `services/xstockstrat-trading/migrations/006_order_intents.up.sql` to a PostgreSQL database.
2. Insert a PENDING intent, then call `FinalizeIntent` with `proto.Marshal(order)` as the response,
   as the service does.
3. It fails in both pgx modes: `22021` (invalid byte sequence) in the default mode, `22P02` in the
   exec mode that `DB_PGBOUNCER` selects.

Even a valid JSON `[]byte` fails in exec mode, because it is sent as `bytea` text. So
`ResolveUnknownIntent` with a response fails there too; with a nil response it works.

## Evidence

`services/xstockstrat-trading/internal/service/trading.go:885`
> 			if marshaled, mErr := proto.Marshal(order); mErr == nil {

`services/xstockstrat-trading/internal/repository/order_intent_repo.go:133`
>     first_response = COALESCE(first_response, $3), latest_response = $3, updated_at = now()

`services/xstockstrat-trading/migrations/006_order_intents.up.sql:12`
>     latest_response   JSONB,

`services/xstockstrat-trading/internal/service/trading.go:774`
> 				if err := proto.Unmarshal(existing.LatestResponse, &stored); err != nil {

`services/xstockstrat-trading/internal/service/trading.go:1532`
> 				"cancel intent for order %s outcome is unknown; verify with the broker before retrying", req.OrderId)

`services/xstockstrat-trading/internal/service/trading.go:3193`
> 		resolved, rerr := s.orderIntentRepo.ResolveUnknownIntent(ctx, intent.IntentID, newState, nil)

The service tests replace the repository with in-memory fakes, and no database test calls
`FinalizeIntent`.

## Root cause hypothesis

Binary protobuf bytes are written to JSONB columns and read back with `proto.Unmarshal`. The columns
or the encoding must change; a fix that writes JSON must also pass it as text or `json.RawMessage`
checked in exec mode, and must read it back with the matching decoder.

Fix it together with `2026-12-24-trading-repeated-edit-answered-from-stored-result-defect.md`: that
defect needs a stored outcome, so this one hides it today, and fixing only this one exposes it.

## Confidence

high (the failed save); by code reading only (its effect on retries)
