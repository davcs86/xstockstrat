# Design: fix-link-recovered-order

## Chosen approach

1. **Link on match** (`resolveUnknownIntents`). The match is by the derived client order id, which only a
   placement has, so an edit's or cancel's intent never matches. The tracked order (memory, then database)
   with no broker order id and status NEW gets the listed id through `updateOrder`; the check is inside the
   update, and it comes before the broker status is judged: the identity is certain even when the status is
   not. Status and fills are not copied: the fill poller reads the linked order on its next tick and
   already handles fills, brackets, ledger events and terminal states.
2. **Save, then resolve.** The order is upserted while its broker order id is the matched one, also on a
   repeat, and only then does the intent leave UNKNOWN. A failed read or save leaves it for the next tick.
   The placement itself follows the same rule: when saving the accepted order fails, its intent is not
   finalized, so the sweeper and this resolver recover it.
3. **Resolve before compare.** `resolveUnknownIntents` runs right after `ListOrders`. The default grace is
   one tick (60 s) and a placement becomes UNKNOWN after about 35 s, so the second tick links the order
   instead of halting. A tick that newly linked an order compares nothing else for that account and drops
   its order and position candidates: the order's fill, position and bracket legs are known only after the
   fill poller's next tick (5 s). The unreachable run is neither reset nor advanced, and no block is lifted.
   One deadline bounds the ledger reads that now run before the comparison.
4. **Cancel asks first.** For an Alpaca order that is NEW with no broker order id, `CancelOrder` reads the
   placement intent and then asks Alpaca for the order by client order id, before the cancel intent is
   inserted. Found → link, then the normal cancel. Not found → refuse (FailedPrecondition) while the
   placement intent was PENDING, else cancel locally as today. Any other answer → Unavailable, with the
   cause. Nothing is recorded on a refusal, so the same cancel can be repeated. An account that no longer
   exists here keeps today's local cancel.
5. **The placement's late answer never overwrites a link.** Its success branch adopts id, status and fills
   only when the order has no broker order id; its uncertain branch saves the current order, not the copy
   made before the call.

The lookup is an optional interface (`broker.ClientOrderFinder`) that only the Alpaca client implements.

## Rejected alternatives

- Copy status and fills from the list: a second path for fills, brackets and events.
- Link while the placement is PENDING in reconciliation: races the placement's own answer.
- Look the order up in the order list on cancel: it holds 500 rows, so a miss does not prove absence.
- Refuse every cancel until reconciliation has run: up to two minutes with a working order.
- Reopen a canceled order when it appears later: its cancel intent is finished, so a second cancel would be
  answered from the saved result without reaching Alpaca. The halt and its alert are the safer outcome.

## Review round

One adversarial round, no Floor breach. Accepted: the late answer, absence from a full list, reading the
intent first, the failed save, dropping candidates, the ledger deadline, linking before the status check,
the account that is gone. Not taken: a second in-lock check for a link between Alpaca's "not found" and the
CANCELED write (it needs an order that Alpaca both lists and does not find). Filed apart: a cancel whose
outcome is uncertain shows CANCELED (`docs/reports/2026-12-26-trading-uncertain-cancel-shown-canceled-defect.md`)
and bracket legs that are not on record before the entry fills
(`docs/reports/2026-12-26-trading-bracket-legs-unknown-before-fill-defect.md`).

## Open risks

- With `reconciliation.grace_ticks` 0, a reconciliation interval under about 40 s, or a raised
  `broker.timeout_ms`/`order_intent.stale_multiplier`, the account can still halt before the placement is
  UNKNOWN.
- Alpaca's docs do not state the answer for an unknown client order id. Only a 404 counts as absent; with
  any other code the cancel of an order that Alpaca never received stays refused, never falsely done.
- IBKR keeps today's behaviour: a cancel of an order whose answer was lost is local only.
