# Debate Register: fix-bracket-legs-unknown

**State**: approved
**Mode**: quick
**Rounds run**: 1

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-27 | /sdd-design | 3 | 3 | 7 | 7 | 0 | yes |

## Settled Decisions

| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | Ask Alpaca for nested legs and keep one row per leg, with its entry's id | `internal/broker/alpaca.go#ListOrders` | settled |
| D-2 | 1 | A leg is known through its entry only while neither has a fill and the leg was not changed | `internal/service/trading.go#reconcileTick` | settled |
| D-3 | 1 | The entry may be known from memory or from the database | `internal/service/trading.go#reconcileTick` | settled |

## Rejected Alternatives (locked)

| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Create the bracket row at submission | A row means protection of filled shares | locked |
| R-2 | 1 | Save the leg ids from the submit answer | Misses a lost answer; needs storage | locked |
| R-3 | 1 | Every leg of a known entry is known | Hides a changed or filled leg | locked |

## Objections

| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | A leg changed at Alpaca's site no longer halted | yes | closed @ round 1 (D-2, `@AC-3`) |
| O-2 | 1 | Legs of a filled entry without a bracket record no longer halted | yes | closed @ round 1 (D-2, `@AC-3`) |
| O-3 | 1 | The "list is complete" check rests on 500 rows; whether Alpaca counts legs is unknown | no | closed @ round 1 (recorded at `ListOrdersLimit` and in design.md) |
| O-4 | 1 | A leg listed twice could bring the halt back | no | closed @ round 1 (open risk; not described by Alpaca) |
| O-5 | 1 | An edited entry may keep its legs under the old id | no | closed @ round 1 (open risk) |
| O-6 | 1 | A partly filled entry now shows a stop that is not active yet | no | closed @ round 1 (new report, see product-spec.md) |
| O-7 | 1 | Documents and a comment describe the old list | no | closed @ round 1 |

## Reopen Petitions

- None.
