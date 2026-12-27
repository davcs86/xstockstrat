# Design: fix-config-boot-listener-reconnect

**Created**: 2026-12-27
**Rounds**: 1 (quick; termination: approved)
**Approved by**: the session, under the owner's autonomy grant (context.md)
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

The condition that kept a reconnect from being armed before the first load is removed. What it protected, that a failed boot ends the
process instead of retrying, is now stated where it belongs: only the first session may report the boot's outcome, and `Start` stops
the feed when that outcome is an error. Everything after the loss is the reconnect that exists already.

## Rejected Alternatives

- `R-1` Failing the boot — a restart loop for a fault that heals in a second.
- `R-2` Arming at the end of the load — one more state, and slower.

## Open Risks

- None found.

## Constitution Rules Touched

- `C-08` — honored by: tests that fail before the change (context.md).
- `C-15` — honored by: `acceptance.feature`.

## Business Rules Touched (C-16)

- PRESERVE `@AC-9 @feature-396`; EXTEND it to the boot — new suite `fix-config-boot-listener-reconnect.feature`.
