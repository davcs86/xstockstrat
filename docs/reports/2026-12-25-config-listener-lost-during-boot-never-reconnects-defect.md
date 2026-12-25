# Defect: a change listener lost during the config service's first load is never re-acquired

**Recorded**: 2026-12-25
**Severity**: SEV-2
**Impact type**: stale-config-served
**Environment**: all (reproduced locally on the Node.js service and on the Go service)
**Affected service(s)**: xstockstrat-config
**Config-only fix possible**: no

## Observed

If the database connection that carries `LISTEN config_changed` is lost while the service is still
doing its first load, and the load itself succeeds, the service starts, reports healthy and serves —
with no listener. It never tries to reconnect. A later `SetConfig` succeeds, but open subscribers keep
the old value until the 300 s backstop reload. This lasts until the process restarts. The kill switch
(`platform.trading_state`) travels the same way, so a halt can take up to five minutes to reach
trading.

## Expected

A lost listener is replaced with the normal backoff (1 s to 30 s) at any time in the process's life,
followed by a full reload and a re-send, as already happens after the first load.

## Reproduction

1. Lock the table from another session for a few seconds: `LOCK TABLE config.config_values IN ACCESS
   EXCLUSIVE MODE` in an open transaction.
2. Start the config service. Its listener connects; its first load waits on the lock.
3. End only the listener's database session with `pg_terminate_backend`.
4. Release the lock. The service logs `config LISTEN connection lost` once, then starts normally.
5. Open a `WatchConfig` stream and call `SetConfig` on a key of that namespace.

Measured on the Node.js service on 2026-12-25: no listening session 45 s after the start; the write was
accepted 12 s after the start and reached the subscriber 306 s after the start
(`docs/roadmap/features/396-config-go-port/context.md`, "D-18 on the Node service"). The Go service
behaves the same by design of the port and pins it in `TestAListenerLostDuringTheBootLoadIsNeverReplaced`.

## Evidence

`services/xstockstrat-config/internal/feed/listener.go#schedule`
> if !f.connectedOnce || !f.reconnectAt.IsZero() {

`services/xstockstrat-config/src/grpc/configServiceImpl.ts:424` at commit `1ca6918` (Node.js): the same
condition on `connectedOnce`.

## Root cause hypothesis

Reconnecting is armed only after the first successful load, so that a boot failure ends the process. A
listener lost during that load, with the load itself succeeding on another connection, falls between
the two rules. Either the boot should fail, or the reconnect should be armed once the load completes.
`config.listener_up` stays 0 in this state, so an alert on it would find the case.

## Confidence

high
