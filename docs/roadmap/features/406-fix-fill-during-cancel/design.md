# Design: fix-fill-during-cancel

## Chosen approach

1. **Followed cancels.** The service keeps canceled orders whose end the broker has not reported in `followed`
   (guarded by `mu`). `CancelOrder` adds an order only when the broker confirmed the cancel, and only after
   its bracket orders were canceled, so a bracket opened for a late fill is never canceled by the same call.
2. **The fill poller** (5 s) reads open orders first, then at most 5 followed ones per account. Shares filled
   are recorded, whatever the working status; `canceled`, `filled`, `expired`, `rejected` or not found end it.
   So does the limit: 4 days (a long weekend), 10 minutes on IBKR, which stops listing a canceled order.
3. **Status.** An order that ended canceled, expired or rejected changes only to FILLED; otherwise it takes
   more filled shares and keeps its status. So `order.canceled` is not told twice.
4. **A complete fill recorded while the cancel is being saved** stays FILLED: no bracket order is canceled, and
   the answer is `success=false`, as for an order that was already filled.
5. **Restart.** `ListSubmittedOrders` also returns broker orders canceled in the last 4 days, by `updated_at`.
   They go to `followed`, never to `s.orders`: the bracket watchdog flattens a whole position for an order it
   finds there (`@AC-128`, `@AC-133 @feature-390` stay true).
6. **Two critical alerts to the owner**, once per order: shares of an auto-sized entry filled after the cancel
   (its stop may be gone, and the halt that used to show this no longer happens), and an order that still
   works a minute after a confirmed cancel.

## Rejected alternatives

- Keep the order NEW until the broker reports canceled: a confirmed cancel would no longer read CANCELED at
  once, which existing rules promise (`@AC-29 @feature-347`, `@AC-116 @feature-390`).
- Read the order once inside the cancel: the end is often not known yet, and the owner waits longer.
- Store the followed ids: the order row already has what is needed.
- Place a new stop for late shares: what Alpaca does with the bracket of a canceled entry has to be seen on
  the paper account first (`docs/reports/2026-12-26-trading-late-cancel-bracket-row-defect.md`).
- Send a second cancel for an order that still works: the page offers no Cancel for a canceled order, and the
  alert sends the owner to the broker's own site.

## Review round

One adversarial round, no Floor breach, 8 findings, all accepted. Changed from the first version: following
starts later, the status rule, the kept complete fill, IBKR's words and limit, `followed` apart from
`s.orders`, the cap, silence for a removed account, and the two alerts.

## Open risks

- Shares that fill after the cancel have no guaranteed stop; the owner is told and decides.
- An IBKR order that disappears from its list before it was read keeps its last known fills.
