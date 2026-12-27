# Design: fix-listalerts-limit-cap

**Created**: 2026-12-27
**Rounds**: 1 (quick; termination: approved)
**Approved by**: the session, under the owner's autonomy grant (context.md)
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

`ListAlerts` uses the smaller of the requested limit and 200. The query, the order (newest first) and the unread count do not change.

## Rejected Alternatives

- `R-1` Refusing a larger limit — the caller gets nothing instead of the newest alerts.
- `R-2` Paging — a separate report.

## Open Risks

- [ ] The cap bounds rows, not bytes. `EmitAlert` limits neither title nor body, so 200 very large alerts can still exceed the client's
      4 MiB message limit.
- [ ] Alerts older than the newest 200 cannot be read through `ListAlerts` until paging works.

## Constitution Rules Touched

- `C-08` — honored by: a test that fails before the change (context.md).
- `C-15` — honored by: `acceptance.feature`.
- `F-07` — honored by: a protective limit of the process, not a setting.

## Business Rules Touched (C-16)

- PRESERVE the existing `ListAlerts` scenarios; EXTEND — new suite `fix-listalerts-limit-cap.feature`.
