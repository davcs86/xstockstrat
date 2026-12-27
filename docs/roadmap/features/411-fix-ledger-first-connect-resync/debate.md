# Debate Register: fix-ledger-first-connect-resync

**State**: approved
**Mode**: quick
**Rounds run**: 1

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-27 | /sdd-design | 2 | 2 | 1 | 2 | 0 | yes |

## Settled Decisions

| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | `connect` ends all subscribers on every success. This replaces the "only if previously connected" part of feature 393's `D-20` | `internal/notifier/notifier.go#connect` | settled |
| D-2 | 1 | The `reconnected` log field and the reconnect counter keep their meaning | `internal/notifier/notifier.go#connect` | settled |

## Rejected Alternatives (locked)

| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Refuse `StreamEvents` with UNAVAILABLE until the listener is connected | It also refuses the replay of history, which works without a listener, and adds a state to the RPC | locked |
| R-2 | 1 | Fail the boot when the first connect fails | Appends work without the listener, and every service writes to the ledger | locked |

## Objections

| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | Clients could treat the extra OK as the end of the data | yes | closed @ round 1 (all six consumers resume after OK, LEDGER-3) |
| O-2 | 1 | Until the connect, a stream looks live but delivers nothing new | no | accepted (`ledger.notify.listener_up` = 0 shows it) |

## Reopen Petitions

None.
