# Design: fix-inactive-bracket-stop

**Created**: 2026-12-28
**Rounds**: 1 (quick; termination: approved after corrections)
**Approved by**: the session, under the owner's autonomy grant (context.md)
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

- An Alpaca bracket is recorded only when its entry has filled completely, by status or by quantity. Until then no stop is shown.
- Reconciliation accepts the unfilled, unchanged legs of a known entry until that entry reads `filled`. This replaces D-2 of feature 414, which
  accepted them only while the entry had no fill: they are now recorded later.
- When an auto-sized entry ends partly filled, the owner gets one CRITICAL alert. The fill check sends it for an end it reads, `CancelOrder` for an
  own cancel, and the follow-up of a cancel for shares that fill later (feature 406). That follow-up now compares with the fill at the time of the
  cancel, so shares that the fill check records in between are reported too.

## Rejected Alternatives

- `R-1` Record the row at the first fill with a "waiting" status — every reader needs the new state, and the watchdog would act on such rows.
- `R-2` Alert only when the broker reports the end — needs a stored "already told" flag to survive restarts.
- `R-3` Sell the shares or place a stop automatically — a new trading decision, not a bug fix.

## Open Risks

- [ ] Alpaca's behaviour comes from its documentation. The alert therefore says "may" and sends the owner to Alpaca.
- [ ] `CancelOrder` no longer cancels the legs of a partly filled entry itself, because it does not know them. Alpaca documents that it cancels the
      group. If a leg goes on working, its account halts only once that leg fills.
- [ ] A bracket row that the previous release recorded at a partial fill stays as it is. `alpaca-adaptive-rate-limit.feature` `@AC-35` describes
      such a row.
- [ ] If the bracket setting is turned off while an entry works, its end is not reported.
- [ ] No alert while a partly filled entry still works; its position shows no stop.

## Constitution Rules Touched

- `C-08` — honored by: tests that fail before the change (context.md).
- `C-15` — honored by: `acceptance.feature`.
- `C-16` — honored by: the extended rules below; new suite.

## Business Rules Touched (C-16)

- EXTEND — `fix-bracket-legs-unknown.feature` (when the legs are recorded); new suite `fix-inactive-bracket-stop.feature`.
