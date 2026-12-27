# Design: fix-rejected-replacement-fill

**Created**: 2026-12-27
**Rounds**: 1 (quick; termination: approved)
**Approved by**: the session, under the owner's autonomy grant (context.md)
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

`readBrokerOrder` reads the order. When it is `rejected` and names an order in `replaces`, it reads that original:

| Original | Result |
|---|---|
| `replaced` | The rejection stands, with the original's filled shares |
| not found | The rejection stands |
| unreadable, `pending_replace` | Error: nothing changes, the next poll tries again |
| anything else | The order goes back to the original with its quantity and prices; event and alert; the original's state is applied |

`ReplaceOrder` leaves a FILLED order on its own broker id, and `applyBrokerOrderStatus` does not adopt the end of a broker order that the order
no longer follows. Reconciliation ignores a rejected, unfilled replacement.

## Rejected Alternatives

- `R-1` Storing the previous broker id — a migration for what the broker already reports.
- `R-2` Knowing every id named in `replaces` — hides a real fill.
- `R-3` Reverting the time in force — not carried by `BrokerOrder`.

## Open Risks

- [ ] The behaviour comes from Alpaca's documentation. The original's status after a rejection was never observed. If Alpaca leaves out `replaces`,
      the old outcome remains: REJECTED and a halt.
- [ ] After an undone change of the time in force, xstockstrat shows the time in force that was asked for. The alert says that it did not take effect.
- [ ] Orders stored REJECTED before the fix are not repaired.

## Constitution Rules Touched

- `C-08` — honored by: tests that fail before the change (context.md).
- `C-15` — honored by: `acceptance.feature`.
- `C-16` — honored by: `@AC-157 @feature-390` changed in the same pull request.

## Business Rules Touched (C-16)

- CHANGE `live-paper-any-environment.feature` `@AC-157`; EXTEND — new suite `fix-rejected-replacement-fill.feature`.
