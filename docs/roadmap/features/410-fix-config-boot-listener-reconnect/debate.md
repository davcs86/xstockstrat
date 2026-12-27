# Debate Register: fix-config-boot-listener-reconnect

**State**: approved
**Mode**: quick
**Rounds run**: 1

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-27 | /sdd-design | 3 | 2 | 3 | 3 | 0 | yes |

## Settled Decisions

| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | `schedule` arms a reconnect whether or not a load has succeeded | `internal/feed/listener.go#schedule` | settled |
| D-2 | 1 | Only the first session holds the boot channel; later ones report to nil | `internal/feed/listener.go#runListener` | settled |
| D-3 | 1 | `Start` cancels the feed before it returns a boot error | `internal/feed/feed.go#Start` | settled |

## Rejected Alternatives (locked)

| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Fail the boot when the listener is lost during the load | The load succeeded and every service waits for config; a restart loop would delay all of them for a fault that heals in a second | locked |
| R-2 | 1 | Arm the reconnect when the first load completes | It leaves a second state to track, and a long load would delay the replacement for nothing | locked |

## Objections

| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | A failed boot would leave a reconnect armed in the background | yes | closed @ round 1 (D-3, AC-3) |
| O-2 | 1 | A replacement that fails during the load could be taken for the boot's outcome | yes | closed @ round 1 (D-2, AC-2) |
| O-3 | 1 | A replacement's reload could overtake the first load | no | closed @ round 1 (one ordered queue) |

## Reopen Petitions

None.
