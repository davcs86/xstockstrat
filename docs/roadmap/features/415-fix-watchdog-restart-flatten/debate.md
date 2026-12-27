# Debate Register: fix-watchdog-restart-flatten

**State**: approved
**Mode**: quick
**Rounds run**: 2

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-27 | /sdd-design | 4 | 3 | 8 | 10 | 0 | yes |
| 2 | 2026-12-27 | /sdd-design | 4 | 1 | 8 | 6 | 0 | yes |

No third review round was run. The corrections of round 2 are covered by tests and a mutation check.

## Settled Decisions

| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | One reading of the broker is the only proof | `internal/service/trading.go#checkLostEntry` | settled |
| D-2 | 1 | A fixed client order id per bracket | `internal/service/trading.go#lostEntryCloseID` | settled |
| D-3 | 1 | The bracket ends when the closing order has filled | `internal/service/trading.go#settleLostEntry` | settled |
| D-4 | 1 | One bracket at a time per account | `internal/service/trading.go#checkBracketProtection` | settled |
| D-5 | 2 | The fixed id is a UUID | `migrations/006_order_intents.up.sql` | settled |
| D-6 | 2 | Shares that another bracket protects are not counted as held | `internal/service/trading.go#checkLostEntry` | settled |
| D-7 | 2 | An entry loaded by a cancel or edit request counts as lost | `internal/service/trading.go#flattenAndHalt` | settled |
| D-8 | 2 | The owner is told when the closing order is sent; a working one is checked again every minute | `internal/service/trading.go#closeLostEntry` | settled |

## Rejected Alternatives (locked)

| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Decide from stored rows | They do not show what works at the broker | locked |
| R-2 | 1 | Load the entry and use the old path | Sells the whole position, checks no stop | locked |
| R-4 | 1 | End the bracket on acceptance | An order without a fill goes unnoticed | locked |
| R-3 | 2 | A readable intent id | The column is a UUID | locked |

## Objections

| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | A bracket could stay "closing" forever | yes | closed @ round 1 (D-1) |
| O-2 | 1 | The fixed id did not reach the broker | yes | closed @ round 1 (D-2) |
| O-3 | 1 | A repeat used an old quantity and could open a short position | yes | closed @ round 1 (D-1) |
| O-4 | 1 | The bracket ended on acceptance | yes | closed @ round 1 (D-3) |
| O-5 | 1 | A cancel request moved a lost bracket to the old path | yes | closed @ round 2 (D-7) |
| O-6 | 1 | Shares the entry did not buy could be sold | yes | closed @ round 1 (D-1) |
| O-7 | 1 | A symbol that did not match was read as "nothing held" | yes | closed @ round 1 (D-1) |
| O-8 | 1 | One 5 s limit for all database calls | no | closed @ round 1 |
| O-9 | 1 | Durable rules and documents described the old behaviour | no | closed @ round 2 |
| O-10 | 1 | Test gaps | no | closed @ round 1 |
| O-11 | 2 | The id did not fit the UUID column, so no order could be sent | yes | closed @ round 2 (D-5) |
| O-12 | 2 | A healthy second bracket on the symbol halted the account | yes | closed @ round 2 (D-6) |
| O-13 | 2 | A cancel or edit before the first tick still led to the old path | yes | closed @ round 2 (D-7) |
| O-14 | 2 | Waiting had no limit and told nobody | yes | closed @ round 2 (D-8); no second alert, see design.md |
| O-15 | 2 | Some tests proved less than their names | no | closed @ round 2 |
| O-16 | 2 | Some halts are avoidable, and one label for all | no | closed @ round 2 (failed orders are counted as `halted`; the halts are open risks) |

## Reopen Petitions

- None. Feature 390 chose the stopgap and asked for this fix.
