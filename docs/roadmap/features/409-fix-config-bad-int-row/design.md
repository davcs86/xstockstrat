# Design: fix-config-bad-int-row

**Created**: 2026-12-27
**Rounds**: 1 (quick; termination: approved)
**Approved by**: the session, under the owner's autonomy grant (context.md)
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

Read side: `value.assemble` skips an `int` row without an int64 form and logs it. Everything built on it (global reload, boot load,
per-user overlay) gets the rule from that one place, and a namespace can no longer fail to serialize.

Write side: `rules.Resolve`, the last check of `SetConfig`, receives the stored row's `value_type` beside its `is_secret` flag and
asks `value.Fits`. The two queries it relies on already exist and return one more column.

## Rejected Alternatives

- `R-1` Refusing only unreadable ints — it leaves the silent replacements.
- `R-2` Serving 0 — 0 is a real setting.
- `R-3` A table constraint — existing rows would fail it.

## Open Risks

- [ ] The skipped row is logged at every build of its snapshot: each reload (at least every 300 s) and, for a user's row, each read of
      that user. The repetition is accepted: the row needs an operator.
- [ ] A client that already runs keeps the last good value of a key that turns bad, until its next SNAPSHOT.
- [ ] A caller that relied on `12abc` or `yes` being accepted now gets INVALID_ARGUMENT. No first-party caller sends either: the agent
      converts the value before it calls, and the config UI shows the refusal to the person who typed it.

## Constitution Rules Touched

- `C-08` — honored by: tests that fail before the change (context.md).
- `C-15` — honored by: `acceptance.feature`.

## Business Rules Touched (C-16)

- PRESERVE `@AC-2`, `@AC-11`, `@AC-14` of feature 396.
- EXTEND — new suite `fix-config-bad-int-row.feature`.
