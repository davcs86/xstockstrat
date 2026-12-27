# Design: fix-bracket-legs-unknown

**Created**: 2026-12-27
**Rounds**: 1 (quick; termination: approved)
**Approved by**: the session, under the owner's autonomy grant (context.md)
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

`ListOrders` and `GetOrder` ask Alpaca for nested legs. The list returns each leg as its own row, as before, with the entry's id in
`ParentOrderID`. `reconcileTick` treats a leg without a record as known when its entry is known, neither has a fill, and the leg has no
`replaces` id. Nothing else about unknown orders changes.

## Rejected Alternatives

- `R-1` Create the bracket row at submission — the watchdog and the UI read a row as protection of filled shares.
- `R-2` Save the leg ids from the submit answer — misses an entry whose answer was lost, and needs a new place to store them.
- `R-3` Treat every leg of a known entry as known — hides a stop that was changed at the broker, and a filled leg nobody tracks.

## Open Risks

- [ ] The behaviour comes from Alpaca's documentation; the report's own check on the paper account was not made.
- [ ] If Alpaca listed a leg both nested and at the top level, the top-level row could hide its entry and the halt would return.
- [ ] An unfilled entry edited in xstockstrat may keep its legs under the old broker id. Then the legs still halt.
- [ ] A list of 500 rows is treated as possibly cut off. Legs count as rows here, so a list may be called cut off too early, which only delays a check.
      If Alpaca's limit counts legs as well, nothing changes.

## Constitution Rules Touched

- `C-08` — honored by: tests that fail before the change (context.md).
- `C-15` — honored by: `acceptance.feature`.
- `C-16` — honored by: no durable rule changes; new suite.

## Business Rules Touched (C-16)

- EXTEND — new suite `fix-bracket-legs-unknown.feature`.
