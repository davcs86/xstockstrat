# Debate Register: fix-rejected-replacement-fill

**State**: approved
**Mode**: quick
**Rounds run**: 1

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-27 | /sdd-design | 5 | 3 | 8 | 8 | 1 | yes |

## Settled Decisions

| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | Handle a rejected replacement automatically. Reopens feature 390 R-23 and D-57(c), which kept the halt until a follow-up | The owner asked for this report to be fixed (context.md); the rejected replacement no longer becomes unknown (D-3) | settled |
| D-2 | 1 | One read, `readBrokerOrder`, used by the fill poll, the followed cancel and the failed cancel | `internal/service/trading.go#readBrokerOrder` | settled |
| D-3 | 1 | Reconciliation ignores an order only when it is rejected, has a `replaces` id and no fill | `internal/service/trading.go#ignorableUnmatchedOrder` | settled |
| D-4 | 1 | A FILLED order keeps its broker id and quantity when the edit's answer arrives; the end of a broker order that is no longer followed is not adopted | `internal/service/trading.go#ReplaceOrder`, `#applyBrokerOrderStatus` | settled |
| D-5 | 1 | One CRITICAL alert to the owner, alert kind `replace` | `internal/service/trading.go#emitOrderAlert` | settled |

## Rejected Alternatives (locked)

| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Store the previous broker id on the order | Needs a migration; the broker already reports the link | locked |
| R-2 | 1 | Treat every id named in `replaces` as known (feature 390 R-19) | Hides a real fill | locked |
| R-3 | 1 | Revert the time in force too | `BrokerOrder` carries none; the alert says so | locked |

## Objections

| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | Reverses `@AC-157` and feature 390 R-23, and the original's status is unobserved | yes | closed @ round 1 (D-1; rule changed in this pull request; the unobserved status stays an open risk) |
| O-2 | 1 | A poll that overlaps the edit's answer records 7 of 10 shares and still halts | yes | closed @ round 1 (D-4, `@AC-8`; reproduced in both orders) |
| O-3 | 1 | The owner is not told that a confirmed edit was undone | yes | closed @ round 1 (D-5, `@AC-7`) |
| O-4 | 1 | Shares of an original that ends `replaced` are lost | yes | closed @ round 1 (`@AC-3`) |
| O-5 | 1 | The followed-cancel path had no test; `@AC-2` stopped before the fill | no | closed @ round 1 (`@AC-9`, `@AC-2`) |
| O-6 | 1 | `pending_replace` counts as a failed poll, so a tick with that order alone writes no `loop tick ok` | no | closed @ round 1 (accepted: short-lived, and the poll did not settle the order) |
| O-7 | 1 | A chain of rejected replacements is followed one step only | no | closed @ round 1 (accepted: Alpaca refuses a second edit while the first is unsettled) |
| O-8 | 1 | Documents behind the code; the event misses owner, account, symbol and mode | no | closed @ round 1 |

## Reopen Petitions

- Feature 390 R-23 and D-57(c): granted, see D-1.
