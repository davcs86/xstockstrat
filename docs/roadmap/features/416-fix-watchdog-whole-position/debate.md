# Debate Register: fix-watchdog-whole-position

**State**: approved
**Mode**: quick
**Rounds run**: 1

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-28 | /sdd-design | 5 | 4 | 11 | 11 | 0 | yes |

No second review round was run. The rework removed the part that was attacked, and its replacement is covered by tests and a mutation check.

## Settled Decisions

| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | Every expired Alpaca bracket is decided by the broker's orders and positions | `internal/service/trading.go#checkExpiredEntry` | settled |
| D-2 | 1 | IBKR sends one capped closing order and does not wait for its fill | `internal/service/trading.go#flattenAndHalt` | settled |
| D-3 | 1 | IBKR halts for anything it cannot know | `internal/service/trading.go#settleKnownIBKRBracket` | settled |
| D-4 | 1 | An entry that start-up loaded counts as from before the restart | `internal/service/trading.go#LoadInflightOrders` | settled |
| D-5 | 1 | A rate limit halts and does not end the bracket | `internal/service/trading.go#haltRateLimitedFlatten` | settled |

## Rejected Alternatives (locked)

| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | IBKR waits for the fill | The fill check does not know IBKR's words | locked |
| R-2 | 1 | Recognise IBKR fills here | Switches on IBKR brackets; own decision | locked |
| R-3 | 1 | Always halt on IBKR | Reverses rules the owner signed | locked |
| R-4 | 1 | Keep a bracket without shares expired | Would sell shares bought later | locked |

## Objections

| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | On IBKR the closing order never reads FILLED, so the bracket never ends | yes | closed @ round 1 (D-2) |
| O-2 | 1 | An IBKR entry loaded at start-up was not halted | yes | closed @ round 1 (D-4) |
| O-3 | 1 | Two IBKR brackets could still sell the same shares | yes | closed @ round 1 (D-3) |
| O-4 | 1 | A flat IBKR bracket never ends and can sell shares bought later | no | closed @ round 1 (D-3) |
| O-5 | 1 | IBKR sold while a stop it had placed itself worked | no | closed @ round 1 (D-3) |
| O-6 | 1 | The second IBKR bracket waited and nobody was told | no | closed @ round 1 (D-3) |
| O-7 | 1 | A rate-limited read broke a rule of feature 415, and the text said too little | no | closed @ round 1 (D-5) |
| O-8 | 1 | An edited IBKR closing order counted as complete | no | closed @ round 1 (D-2; the owner is asked to check) |
| O-9 | 1 | Outdated texts | no | closed @ round 1 |
| O-10 | 1 | An Alpaca entry that still works now halts | no | closed @ round 1 (open risk) |
| O-11 | 1 | The fixed id across a long rate limit | no | closed @ round 1 (open risk) |

## Reopen Petitions

- None.
