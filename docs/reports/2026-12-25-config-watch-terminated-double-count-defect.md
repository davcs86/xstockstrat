# Defect: `config.watch.terminated` counts one server failure under both reasons

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: misleading-metric
**Environment**: all
**Affected service(s)**: xstockstrat-config
**Config-only fix possible**: no

## Observed

When the service ends a `WatchConfig` stream because its own read failed, the counter
`config.watch.terminated` goes up by one for `reason=server_error` and by one for
`reason=client_error`, and two log lines are written: ERROR `WatchConfig subscriber terminated` and
WARN `WatchConfig subscriber error`.

## Expected

One ended stream counts once, as `server_error`. As it is, every server failure also looks like a
client failure, and the sum over both reasons is twice the number of ended streams.

## Reproduction

1. Open a `WatchConfig` stream with a `user_id` that contains a NUL character, so that the database
   refuses the per-user read.
2. Read the counter: both reasons have increased by one.

## Evidence

`services/xstockstrat-config/internal/feed/subscriber.go#fail`
> telemetry.RecordWatchTerminated(context.Background(), telemetry.ReasonClientError)

Kept by `TestAFailedReadEndsTheStreamOnce`.
Node.js at `1ca6918`: `services/xstockstrat-config/src/grpc/configServiceImpl.ts:599` counts
`server_error` and then destroys the call at `:607`, whose `error` handler counts `client_error` at
`:631`.

## Root cause hypothesis

In the Node.js service, destroying the call re-entered the handler meant for client errors. The Go port
reproduces the result on purpose.

## Confidence

high
