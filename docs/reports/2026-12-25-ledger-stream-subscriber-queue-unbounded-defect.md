# Defect: Ledger stream subscriber queue grows without bound when the client stops reading

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: unbounded-memory-growth
**Environment**: dev (claude/friendly-newton-lgk1l3 @ 8f2a4e9; the Node.js service on main-dev @ baf38f9 behaves the same)
**Affected service(s)**: xstockstrat-ledger
**Config-only fix possible**: no

## Observed

A `StreamEvents` client that stays connected but stops reading makes the ledger hold every later
matching event in memory, with no limit. The listener appends each row to the subscriber's queue
and never waits for the subscriber; the stream's own goroutine is blocked in `stream.Send` by gRPC
flow control, so nothing drains the queue. Nothing ends the stream: server keepalive only closes a
peer that stopped answering pings, and a stalled reader still answers them.

Measured during the feature 393 load run (Go binary, `DB_POOL_MAX=1`, one subscriber that never
reads, 10,000 appends of 1 KiB each): the ledger's resident memory rose from 50 MiB to 70 MiB over
the 10,000 appends, about 3.3 KiB of resident memory per queued 1 KiB event, while a control run
without the stalled subscriber stayed flat at 37 MiB. The growth is linear and was still rising
when the run ended.

Other subscribers and appends are not slowed (that part works as designed). The cost is memory
only, until the container limit: on homelab the ledger runs with `mem_limit: 128m`, and
`GOMEMLIMIT` is a soft target that does not cap live memory, so a long enough stall ends in an
out-of-memory kill of the ledger. Not measured: how long a real stall takes to get there (it
depends on the event rate and on which filter the stalled stream uses).

The Node.js service this one replaced had the same defect in another place: its live path called
`call.write` without checking the result, so the rows accumulated in the HTTP/2 write buffer. The
Go port kept the behavior on purpose (feature 393 debate `R-2`: bounding the queue adds a stream
ending the Node service did not have, which is a fix, not a port).

## Expected

Memory held for one subscriber is bounded. A subscriber that falls further behind than the bound
has its stream ended with a status, so it reconnects and replays from its last sequence — the
recovery path every consumer already has for a listener reconnect — instead of the ledger growing
until it is killed.

## Reproduction

1. Start the ledger against a database and note its resident memory (`VmRSS`) when idle.
2. Open a `StreamEvents` stream with a gRPC client that receives the stream's headers and then
   never calls receive again (keep the connection open).
3. Append 10,000 events of about 1 KiB that match the stream's filter.
4. Read `VmRSS` again: it has grown by roughly 3.3 KiB per appended event and does not come back
   while the stream stays open. Repeat step 3: it keeps growing.

The in-process form of the same thing, without a database:
`cd services/xstockstrat-ledger && GOWORK=off go test ./internal/notifier/ -run TestNotifier_StalledSubscriberDoesNotBlockOthers -count=1`
passes, and what it asserts is that the stalled subscriber still holds all 100 rows.

The load driver used for the measurement was session tooling and is not in the tree.

## Evidence

`services/xstockstrat-ledger/internal/notifier/notifier.go:44`
> // Subscription is one subscriber's FIFO. It must stay unbounded and append-only for the listener:

`services/xstockstrat-ledger/internal/notifier/notifier.go:59`
> 		s.rows = append(s.rows, row)

`services/xstockstrat-ledger/internal/service/streams.go:37`
> 		sendErr = stream.Send(ev)

`services/xstockstrat-ledger/internal/notifier/notifier_test.go:102` (`TestNotifier_StalledSubscriberDoesNotBlockOthers`)
> 	if len(rows) != n || ended {

`docs/roadmap/features/393-ledger-go-port/context.md:286`
> - **The measurement does not bound a longer subscriber stall (R-2)**: the never-reading

`docs/roadmap/features/393-ledger-go-port/context.md:287`
>     subscriber's queue grows linearly, ≈3.3 KiB of RSS per queued 1 KiB event (RSS 50 → 70 MiB over

`docs/roadmap/features/393-ledger-go-port/debate.md` (Rejected Alternatives)
> | R-2 | 1 | Bounded subscriber FIFO with eviction | Adds a stream ending Node does not have (spec: no existing bug is fixed); revisit as a defect fix. | locked |

`deploy/homelab/compose.yml:71`
>     mem_limit: 128m

The Node.js origin, at `baf38f9` (`git show baf38f9:services/xstockstrat-ledger/src/grpc/ledgerServiceImpl.ts`), line 275:
> if (toSeq(row.sequence) > maxSeq) writeRow(row);

## Root cause hypothesis

The per-subscriber queue has no size limit and no rule that ends a subscriber that is too far
behind; the unbounded queue is what keeps a slow subscriber from stalling the listener.

## Confidence

high
