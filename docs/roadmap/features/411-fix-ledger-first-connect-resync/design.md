# Design: fix-ledger-first-connect-resync

**Created**: 2026-12-27
**Rounds**: 1 (quick; termination: approved)
**Approved by**: the session, under the owner's autonomy grant (context.md)
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

A NOTIFY reaches only sessions that listen when the insert commits. Whoever subscribed before a `LISTEN` may therefore have missed
rows, whether that `LISTEN` is the first or a later one. `connect` now ends all subscribers in both cases; clients replay the gap.

## Rejected Alternatives

- `R-1` Refusing streams until connected — it also refuses the replay, which works.
- `R-2` Failing the boot — appends do not need the listener.

## Open Risks

- [ ] Events are late, not lost, until the listener connects; `ledger.notify.listener_up` is 0 in that time.

## Constitution Rules Touched

- `C-08` — honored by: a test that fails before the change (context.md).
- `C-15` — honored by: `acceptance.feature`.

## Business Rules Touched (C-16)

- EXTEND `@AC-8 @feature-393`, PRESERVE `@AC-18 @feature-393` — new suite `fix-ledger-first-connect-resync.feature`.
