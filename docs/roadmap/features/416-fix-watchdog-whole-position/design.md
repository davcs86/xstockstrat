# Design: fix-watchdog-whole-position

**Created**: 2026-12-28
**Rounds**: 1 (quick; termination: approved after rework)
**Approved by**: the session, under the owner's autonomy grant (context.md)
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

**Alpaca**: every expired bracket takes the path of feature 415, whether or not its entry is in memory. The broker's orders and positions decide.

**IBKR**: its API cannot prove which stops work, and its fills are not recognised. So the watchdog sends one closing order for the smaller of the
entry's fill and the position on record, on the entry's side only, and ends the bracket when IBKR takes the order. It halts the account instead

- when the entry comes from before a restart, also when start-up loaded it;
- when no shares of the entry are on record;
- when a closing order for the same symbol was already sent for another bracket, because the position on record may still show those shares;
- when the closing order was refused or got no clear answer. No later tick sends another one.

If this service placed the stop itself and only the record failed, it writes the record again and sends nothing.

**Rate limit**, both brokers: the request was not processed. The account halts at once, and the bracket stays expired, so later ticks go on trying.

## Rejected Alternatives

- `R-1` On IBKR, wait until the closing order reads FILLED — it never does, so the bracket would wait forever and tell nobody.
- `R-2` Recognise IBKR fills in the same change — it switches on automatic IBKR brackets, with their own open defect; that needs its own decision.
- `R-3` Halt on every expired IBKR bracket — simplest, but it reverses rules the owner signed (`@AC-101`, `@AC-102` of feature 390).
- `R-4` Leave a bracket without shares on record expired — it would sell shares the owner buys later.

## Open Risks

- [ ] Alpaca's behaviour comes from its documentation; no check on the paper account was made.
- [ ] An Alpaca entry that is partly filled and still works when its bracket expires now halts the account. Before, its shares were sold.
- [ ] On IBKR a second bracket of a symbol halts until the next restart, even long after the first closing order.
- [ ] On IBKR a failed position lookup is repeated on every tick with an ERROR log line only, as before.
- [ ] If the shares held change during a long rate limit, the fixed client order id is refused for the new quantity. The account stays halted and
      the owner is told.
- [ ] A long rate limit on IBKR stores 4 REJECTED closing orders per tick, as before.

## Constitution Rules Touched

- `C-08` — honored by: tests that fail before the change (context.md).
- `C-15` — honored by: `acceptance.feature`.
- `C-16` — honored by: the changed rules below; new suite.

## Business Rules Touched (C-16)

- CHANGE — `alpaca-adaptive-rate-limit.feature` `@AC-28`; `signal-map-instrumentation.feature` `@AC-1`, `@AC-2`, `@AC-57`.
- EXTEND — `fix-watchdog-restart-flatten.feature` `@AC-13`; new suite `fix-watchdog-whole-position.feature`.
