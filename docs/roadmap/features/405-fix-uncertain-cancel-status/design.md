# Design: fix-uncertain-cancel-status

## Chosen approach

1. **Every failed cancel re-reads the order.** `reconcileNotCancelable` (today only for Alpaca's 422) handles
   every cancel error except a rate limit, which keeps its own refusal, and is now called
   `reconcileFailedCancel`. One read, bounded by one broker timeout on every broker, then:
   - `canceled`, or `ErrOrderNotFound` (only Alpaca's 404): the normal CANCELED path, intent COMPLETED;
   - filled, expired, rejected: status and fill adopted, answered `success=false`, as today;
   - anything else: the intent is released, the order is unchanged, Unavailable "cancel again", as today;
   - read failed: after a 422 as today (`@AC-36 @feature-347`); after any other error the intent is released,
     the order is unchanged, Unavailable with the cause and "cancel again".
2. **A cancel with an UNKNOWN intent is sent again.** Such a row comes from the sweeper (a restart or a long
   wait in the middle of a cancel) or from the read that failed after a 422. `CancelOrder` reopens it with the
   same compare-and-set as a refused edit and goes on as for a new cancel. `ReopenFinishedIntent` takes the
   state seen instead of a fixed pair; edits and placements still never pass an UNKNOWN row. When such a
   repeat is not confirmed either, the order's intent state goes back to COMPLETED, not to UNKNOWN.
3. **An account without a connection.** When the order's account is not in the pool, its record decides,
   before `linkBeforeCancel` and the intent insert: active, or unreadable → FailedPrecondition/Unavailable
   and nothing recorded; inactive or absent → canceled here, as today. An order waiting for approval was never
   sent and skips the check.
4. **Fills.** `applyBrokerOrderStatus` decides "nothing new" on the current order inside the update, not on
   the caller's copy; an answer that is older than a finished order is ignored unless it shows more filled
   shares. Before an order ends as canceled, expired or rejected, the shares it filled are recorded as a
   partial fill. `order.canceled` is emitted only when the order was not canceled already.
5. IBKR's "Cancelled" and "Filled" are understood after a failed cancel.

Why repeating is safe: a cancel names one broker order and can only end it. Sent twice, the second answer is
"not cancelable" and the re-read settles it. That is not true of a placement or an edit.

## Rules changed

- `@AC-30 @feature-347`, last step: an identical cancel after an UNKNOWN outcome was refused without a broker
  call; now it is sent. Approved by the owner ("so that the order keeps its real status and can be cancelled
  again").
- TRADING-8 (context constitution): the release of a PENDING cancel intent no longer needs proof that the
  broker did not process it, and a finished cancel row can be reopened from UNKNOWN.

## Rejected alternatives

- Keep the intent as UNKNOWN after a 5xx: the reconciliation would look it up every minute without ever
  resolving it, and the order page would hide Cancel.
- Drop the cancel intent altogether: it still stops two cancels at once and answers a repeat of a finished one.
- Retry the cancel inside the request: the owner waits longer and still needs the refused path.

## Review round

One adversarial round, no Floor breach, 10 findings. Accepted in code: the double fill, the lost partial fill,
IBKR's words, the intent state after a repeat, the second event, the read's bound, the approval case. Changed:
the double fill is not decided by the current status alone, because a late "new" would then revive a canceled
order. Accepted as text: the rules named above and the two account cases. Filed apart: the three below.

## Open risks

- `docs/reports/2026-12-26-trading-fill-during-confirmed-cancel-defect.md`: shares filled just before a
  confirmed cancel are not recorded.
- `docs/reports/2026-12-26-trading-late-cancel-bracket-row-defect.md`: when the fill check finds the order
  canceled, its bracket row stays ACTIVE. The orders that protect the filled part are left alone on purpose.
- `docs/reports/2026-12-26-trading-credentials-of-other-account-defect.md`: a 404 proves absence only while the
  keys belong to the same broker account.
- IBKR's status words ("Filled", "Cancelled") are not mapped for an order (on record since feature 311,
  `services/xstockstrat-trading/docs/context-constitution-findings.md`). When an IBKR cancel fails and
  the order cannot be read either, it stays open here even if IBKR canceled it; once IBKR no longer lists it,
  the account halts.
