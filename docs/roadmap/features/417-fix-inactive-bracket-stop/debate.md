# Debate Register: fix-inactive-bracket-stop

**State**: approved
**Mode**: quick
**Rounds run**: 1

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-28 | /sdd-design | 4 | 3 | 8 | 8 | 0 | yes |

No second round: each blocking objection became a test that failed first and passes after the correction.

## Settled Decisions

| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | An Alpaca bracket is recorded at the complete fill | `internal/service/trading.go#maybeSubmitBracket` | settled |
| D-2 | 1 | "Complete" is decided by quantity as well as by status | `internal/service/trading.go#filledCompletely` | settled |
| D-3 | 1 | Legs are known until their entry reads `filled` (replaces D-2 of feature 414) | `internal/service/trading.go#reconcileTick` | settled |
| D-4 | 1 | One alert when an entry ends partly filled, worded as a possibility | `internal/service/trading.go#alertPartFillWithoutStop` | settled |

## Rejected Alternatives (locked)

| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | A row with a "waiting" status | Every reader changes; the watchdog would act on it | locked |
| R-2 | 1 | Alert only at the broker's reported end | Needs a stored flag | locked |
| R-3 | 1 | Sell the shares or place a stop | New trading decision | locked |

## Objections

| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | Shares recorded between a cancel and its follow-up were never reported | yes | closed @ round 1 (`@AC-4`) |
| O-2 | 1 | A complete fill under the status "calculated" lost its bracket and raised a false alert | yes | closed @ round 1 (D-2, `@AC-7`) |
| O-3 | 1 | The alert claimed an end and a missing stop that are not proven | yes | closed @ round 1 (D-4) |
| O-4 | 1 | After a late complete fill, "may have no stop" can arrive although the bracket is active | no | closed @ round 1 (as before; feature 406 `@AC-7`) |
| O-5 | 1 | A leg that still works after its entry ended is accepted | no | closed @ round 1 (open risk) |
| O-6 | 1 | D-2 of feature 414 is replaced | no | closed @ round 1 (D-3) |
| O-7 | 1 | An account that is no longer registered gets no alert | no | closed @ round 1 (FR-3) |
| O-8 | 1 | The bracket setting is read at the end, not at placement | no | closed @ round 1 (open risk) |

## Reopen Petitions

- None.
