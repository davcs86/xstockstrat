# Defect: the config service queues without bound for a subscriber that stops reading

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: memory-growth
**Environment**: all
**Affected service(s)**: xstockstrat-config
**Config-only fix possible**: no

## Observed

A `WatchConfig` client that keeps its connection open but stops reading still gets every change queued
in the service's memory. Only the 10 s re-send pauses for it. Keepalive does not end the connection,
because the client's transport still answers pings. Each queued message is a complete namespace; for
the largest one (`analysis` / staging, 85 keys) about 29 KB stay in memory per change. Several stalled
clients of one namespace share the same snapshot.

## Expected

The queue has a bound. Every message carries the full namespace, so only the newest one matters: a
stalled subscriber can be held at one pending message, or be disconnected so that it reconnects and
takes a new snapshot.

## Reproduction

1. Open a `WatchConfig` stream on a namespace and read only the first message, keeping the process alive.
2. Write a key of that namespace repeatedly.
3. The service's resident memory grows with the number of writes until the client disconnects.

Measured on 2026-12-25 (`docs/roadmap/features/396-config-go-port/context.md`, Step 18): two such
clients and one change a second for 120 s cost about 3.5 MB. At that rate the 96 MiB container limit is
about half an hour away; at the platform's normal rate of a few changes a day it is not reached.

## Evidence

`services/xstockstrat-config/internal/feed/subscriber.go#subscriber`
> // out is unbounded: a client that stops reading must not delay the queue or another subscriber.

Node.js at `1ca6918`: `services/xstockstrat-config/src/grpc/configServiceImpl.ts:398` calls `write`
whatever its result was before; the stream buffer grows the same way. The ledger has the same defect
(`2026-12-25-ledger-stream-subscriber-queue-unbounded-defect.md`).

## Root cause hypothesis

Backpressure is taken into account for the periodic re-send only, not for changes.

## Confidence

high
