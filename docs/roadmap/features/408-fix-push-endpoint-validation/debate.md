# Debate Register: fix-push-endpoint-validation

**State**: approved
**Mode**: quick
**Rounds run**: 1

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-27 | /sdd-design | 5 | 3 | 5 | 6 | 0 | yes |

## Settled Decisions

| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | `CheckEndpoint` stays the only rule: `urlrule.CheckHTTPS`, plus normalized text, port 443 and a host that is a name. Registration calls it too | `internal/webpush/endpoint.go` | settled |
| D-2 | 1 | The address check is the dialer's `Control` hook: it sees the address about to be connected, so DNS rebinding has no window | `internal/outbound/publicaddr.go` | settled |
| D-3 | 1 | Refuse the IANA special-purpose ranges; for IPv6 allow only 2000::/3 minus its special ranges, IPv4-mapped unmapped first | `internal/outbound/publicaddr.go` | settled |
| D-4 | 1 | Production has `NewPush` (always guarded); tests with a local receiver use `NewPushVia`. No switch turns the check off | `internal/outbound/push.go` | settled |
| D-5 | 1 | The Node.js recording is not edited: the replay expects the refusal at `sub-not-a-url` and then stores that row directly | `internal/service/golden_dbtest_test.go` | settled |

## Rejected Alternatives (locked)

| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | A fixed list of push service hosts | A browser whose service is missing from the list silently loses notifications, and the list needs a release to change. Private addresses, the harm in the report, are covered without it | locked |
| R-2 | 1 | Resolve the name at registration and refuse a private result | The answer can change before the send, so the check at the dial is needed anyway; it would also make the RPC wait for DNS | locked |
| R-3 | 1 | Delete stored rows that break the rule | The send already refuses them; a migration that deletes user rows is a larger change than the defect needs | locked |

## Objections

| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | The golden replay registers "not a url" and later ids count that row | yes | closed @ round 1 (D-5) |
| O-2 | 1 | Dispatcher and wire tests use loopback receivers | yes | closed @ round 1 (D-4) |
| O-3 | 1 | `netip`'s `IsPrivate` omits 100.64/10, `IsGlobalUnicast` accepts private ranges, and `URL.Host` brackets IPv6 | yes | closed @ round 1 (D-3, every range has a test row) |
| O-4 | 1 | A refusal would log as `network: error` | no | closed @ round 1 (own error text) |
| O-5 | 1 | No durable rule covers the new behavior (C-16) | no | closed @ round 1 (suite `fix-push-endpoint-validation.feature`) |
| O-6 | 1 | A public host can still hold a goroutine with an endless answer | no | open (separate report, SEV-3) |

## Reopen Petitions

None.
