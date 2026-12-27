# Design: fix-watchdog-restart-flatten

**Created**: 2026-12-27
**Rounds**: 2 (quick, extended because the first proposal was rejected; termination: approved)
**Approved by**: the session, under the owner's autonomy grant (context.md)
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

For an expired bracket whose entry is not in memory, the watchdog reads Alpaca's order list and positions. That one reading is the only proof.

- The entry must be in the list. As the list is newest first, it then also holds every later order.
- A working stop, or legs that closed the entry's shares, make the bracket `ACTIVE` again.
- No stop and shares still held: one market order for the smaller of the entry's fill and the shares held. Shares that another bracket protects
  do not count as held.
- A sale after the entry that explains why nothing is held ends the bracket as `CANCELED`.
- Everything else is an error. It is tried again up to `order.max_retries` times, each time with a new reading, and then halts the account.

The closing order's intent id is a UUID made from the bracket id. The intent table and Alpaca both refuse to use it twice, so no restart, lost
answer or failed write leads to a second order. The bracket stays expired until the closing order has filled.

Expired brackets of one account are handled one after another. An entry that a cancel or edit request loaded from the database counts as not in
memory. IBKR lists only the orders of its own session, so it cannot prove that a stop is missing and halts at once.

## Rejected Alternatives

- `R-1` Decide from the stored order and bracket rows — they do not show what works at the broker, and "closing" could last forever.
- `R-2` Load the entry into memory and use the old path — it sells the whole position and does not check for a stop.
- `R-3` A readable `close-<bracket id>` intent id — the column is a UUID, so no order could ever be sent.
- `R-4` End the bracket when the broker accepts the closing order — an order that ends without a fill would go unnoticed.

## Open Risks

- [ ] The behaviour comes from Alpaca's documentation; no check on the paper account was made.
- [ ] A closing order that waits (weekend, halted symbol) is reported once, when it is sent.
- [ ] A market order can fill between the reading of the positions and the closing order.
- [ ] An entry that is not among Alpaca's newest 500 orders halts the account.
- [ ] After a restart, a closing order of another bracket that already filled counts as a foreign sale and halts the account if shares are still held.
- [ ] A leg that filled while the service was down is recorded by the leg poll. The portfolio may count it twice until the next position sync.
- [ ] A halt after a refused attempt whose quantity changed, after a crash between saving and sending, or after the closing order was edited at
      Alpaca's site is stricter than needed. It is the safe side.

## Constitution Rules Touched

- `C-08` — honored by: tests that fail before the change (context.md).
- `C-15` — honored by: `acceptance.feature`.
- `C-16` — honored by: changed `@AC-128`..`@AC-133`; new suite.

## Business Rules Touched (C-16)

- CHANGE — `live-paper-any-environment.feature` `@AC-128`..`@AC-133`.
- EXTEND — new suite `fix-watchdog-restart-flatten.feature`.
