# Defect: Ledger listener sends no resync on its first connect, so streams opened before it miss events

**Recorded**: 2026-12-25
**Severity**: SEV-2
**Impact type**: silent-event-loss
**Environment**: dev (claude/friendly-newton-lgk1l3 @ 8f2a4e9; the Node.js service on main-dev @ baf38f9 behaves the same)
**Affected service(s)**: xstockstrat-ledger
**Config-only fix possible**: no

## Observed

The ledger serves `StreamEvents` as soon as it has booted, even when the first connect of its
NOTIFY listener failed (the listener then retries every 2 s in the background). A stream opened
in that state replays history up to the highest sequence it saw and then waits for live rows.
Events appended before the listener's first successful `LISTEN` are never delivered to that stream:
PostgreSQL delivers a NOTIFY only to sessions that are listening when the insert commits.

When the listener then connects, the ledger ends no stream. After a *re*connect it ends every
stream with OK so that each client replays the gap; after the *first* connect it does not. The
stream stays open and delivers later events normally, so the client never learns that it missed
rows, and its resume position moves past them with the next live row.

What a consumer loses depends on where it keeps its position:

- xstockstrat-portfolio's five consumers keep it in memory (`lastSeq`, starting at 0), so they skip
  the missed events until the portfolio process next restarts and replays everything.
- xstockstrat-analysis's P&L pattern consumer keeps it in `analysis.ledger_stream_cursor` and drops
  every event at or below it, so it never sees the missed events.

The condition is narrow: the query pool connected (boot requires it) and the listener's own
connection, opened right after, failed. It has not been observed in a deployed environment; the
behavior is established from the code and from the unit test that pins it, not from a live run.
The Go port kept it on purpose from the Node.js service (feature 393 debate `D-20`).

## Expected

A stream opened while the listener has never been connected is not left believing it is live:
either such streams are ended with OK when the listener first connects (the clients replay, as
after a reconnect), or `StreamEvents` is refused with UNAVAILABLE until the listener is connected.

## Reproduction

1. Start the ledger so that the query pool connects and the listener's first connect fails, and
   leave the cause in place (one way, not tried: a connection limit on the ledger's database role
   that admits the pool's connection and refuses the next). The log has `notify listener connect failed, retrying` and then
   `Ledger gRPC service listening on port 50057`.
2. Open a `StreamEvents` stream with `from_sequence` set to the current highest sequence + 1.
3. Append event A. The stream receives nothing.
4. Remove the cause. Within 2 s the log has `notify listener connected` with `reconnected=false`.
   The stream is still open and has not received A.
5. Append event B. The stream receives B, and only B.

Not run end to end in the session that recorded this. The pinned unit-level form:
`cd services/xstockstrat-ledger && GOWORK=off go test ./internal/notifier/ -run TestNotifier_StartDoesNotFailWhenFirstDialFails -count=1`
passes; it subscribes while the first dial has failed, lets the retry connect, and asserts that the
subscriber was not ended.

## Evidence

`services/xstockstrat-ledger/internal/notifier/notifier.go:203`
> 	reconnected := n.connectedOnce

`services/xstockstrat-ledger/internal/notifier/notifier.go:211`
> 	// NOTIFYs sent while disconnected are lost. Only a reconnect is broadcast, never the first connect.

`services/xstockstrat-ledger/internal/notifier/notifier.go:125`
> // Start makes one connect attempt under ctx and never fails: a failed attempt is retried in the

`services/xstockstrat-ledger/cmd/server/main.go:107`
> 	events.Start(ctx)

`services/xstockstrat-ledger/internal/notifier/notifier_test.go:151` (`TestNotifier_StartDoesNotFailWhenFirstDialFails`)
> 		t.Error("the first successful connect ended a subscriber: only a reconnect is broadcast")

`services/xstockstrat-portfolio/internal/service/portfolio_service.go:298`
> 	var lastSeq int64

`services/xstockstrat-analysis/app/engine/pnl_pattern_consumer.py:7`
>   1. short-circuit any event whose sequence <= the committed cursor (kills replay phantom-opens);

`docs/roadmap/features/393-ledger-go-port/debate.md:38` (D-20)
> The missing first-connect resync is preserved and reported as a defect.

The Node.js origin, at `baf38f9` (`git show baf38f9:services/xstockstrat-ledger/src/services/eventNotifier.ts`), line 128:
> if (reconnected) {

## Root cause hypothesis

The resync broadcast is tied to "this is a reconnect" (`connectedOnce`), not to "subscribers exist
that were added while no connection was listening".

## Confidence

high
