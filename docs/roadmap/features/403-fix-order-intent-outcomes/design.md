# Design: fix-order-intent-outcomes

## Chosen approach

1. **Saved response is JSON.** `encodeStoredOrder` uses `protojson`; `decodeStoredOrder` reads it with
   `DiscardUnknown`. The repository binds the bytes as a `string` (nil stays NULL): under
   `QueryExecModeExec` a `[]byte` is `bytea`. No migration: no row holds a response today.
2. **`ReopenFinishedIntent(id, orderID, fromState, seenUpdatedAt)`** — a compare-and-set
   `UPDATE … SET state = PENDING, order_id, updated_at = now() WHERE intent_id AND state = fromState AND
   updated_at = seen`. Of two callers one wins; the other gets "still pending". Nothing is deleted
   (TRADING-8 stands).
3. **REJECTED row, sent again:** edit → reopen and send, every broker (an edit sets absolute values, so a
   repeat cannot add quantity). Placement → reopen and send on every non-IBKR account with the same
   broker client order id, which Alpaca refuses if it already took it; on IBKR → FailedPrecondition:
   IBKR does not return the client order id when orders are listed, so a wrong resend cannot be verified.
   The message says to check the account at the broker and to place it as a new order.
4. **COMPLETED edit, sent again:** read the tracked order again *after* the intent row (a concurrent
   identical edit updates the order before it finalizes). Answer from the saved result only when broker
   order id, qty, limit price, stop price and time in force are equal *and* the order's intent state is
   COMPLETED (a later edit whose outcome was lost leaves it PENDING or UNKNOWN). Otherwise reopen and send.
5. **COMPLETED placement or cancel with nothing saved** → answer with the current order; an order found
   neither in memory nor in the database is an error, never an empty order.
6. After a refused edit the tracked order's intent state is REJECTED, not PENDING.
7. **Broker errors that do not prove a refusal become `ErrOutcomeUncertain`** on submit, replace and the
   IBKR confirmation: a transport failure after the connection opened, a 5xx, and a success answer that
   cannot be read. Such a row stays PENDING and then UNKNOWN, as after a timeout, and reconciliation can
   still complete it; REJECTED would be final now that it is saved. A connection that never opened, a
   4xx, a rate limit, a session failure and an IBKR answer with an `error` text stay definite.
8. The late-conflict branch of `resolveUnknownIntents` stores no response: its payload is not an order.

## Durable rules changed

- `@AC-3 @feature-349`: an identical replace returns the stored result "while the order has not changed
  since". The owner's decision to fix both defects together covers it; shown in the PR.
- TRADING-8 also names `ReopenFinishedIntent` as the only way out of a finished state.
- Service `CLAUDE.md`, rate-limit outcome (a): a reused client order id is sent again, not replayed.
- Feature 390 `@AC-109`: the note's line that an edit back to earlier values may not reach the broker is
  removed, because it is no longer true.

## Rejected alternatives

- Repair only the write: a refused order or edit sent again would answer success and never be sent.
- `proto.Marshal` into BYTEA: needs a migration and leaves the second defect.
- Put the order's version in the intent id: a retry whose first answer was lost would be sent twice.
- Delete the row on a refusal: widens the only delete path on the table (TRADING-8).

## Review round

One adversarial round. Accepted: the stale order copy, the lost later edit, the misclassified broker
errors, naming the changed rules, the IBKR reason, the two "current order" cases, the late-conflict
response. Changed: a connection that never opened stays definite, so the protective flatten still retries.
Not taken: matching Alpaca's duplicate-client-order-id text, whose wording could not be confirmed.

## Open risks

- A flatten answered with a 5xx or a dropped connection now halts the account after its retries instead
  of sending a second order with a new id. That is already the rule after a timeout.
- IBKR may answer 5xx to an order it did refuse; the order then reads "Uncertain — verify with broker".
- The web app keeps its nonce after a refusal, so on IBKR the same ticket stays refused until it changes.
- An edit or cancel left UNKNOWN before this fix stays so: cancel the order and place it again.
- A placement whose answer was lost is completed on its intent only; the local order keeps no broker id
  (`docs/reports/2026-12-26-trading-recovered-placement-not-linked-defect.md`).

- An IBKR trailing amount is not on the order, so 1 → 2 → 1 on IBKR is answered from the saved result.
  The IBKR client does not send `trail` at all, so no edit is lost by this.
