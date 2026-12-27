# Debate Register: fix-listalerts-limit-cap

**State**: approved
**Mode**: quick
**Rounds run**: 1

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-27 | /sdd-design | 2 | 2 | 1 | 3 | 0 | yes |

## Settled Decisions

| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | Clamp to 200 in the handler: four times the UI's page | `internal/service/notify.go#ListAlerts` | settled |
| D-2 | 1 | The maximum is a constant: it protects the process, and nobody has a reason to tune it | `internal/service/notify.go#maxListLimit` | settled |

## Rejected Alternatives (locked)

| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Refuse a larger limit with INVALID_ARGUMENT | A caller that asks for "all" gets nothing instead of the newest alerts | locked |
| R-2 | 1 | Implement paging in the same change | It is a separate report and a new capability of the RPC | locked |

## Objections

| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | The cut is silent: `next_page_token` stays empty | no | accepted (stated in `CLAUDE.md`; paging report stays open) |
| O-2 | 1 | The cap bounds rows, not bytes: 200 very large alerts can still exceed the 4 MiB message limit | no | accepted (alerts are emitted from inside the network or through the agent, not by any user; design.md, Open Risks) |
| O-3 | 1 | `TestListAlertsRequest` pins 100,000 | yes | closed @ round 1 (now expects 200) |

## Reopen Petitions

None.
