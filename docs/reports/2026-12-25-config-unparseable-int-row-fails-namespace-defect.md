# Defect: one `int` config row whose text is not a number fails every read of its namespace

**Recorded**: 2026-12-25
**Severity**: SEV-2
**Impact type**: service-boot-blocked
**Environment**: all (measured on the Node.js service; reproduced by the Go port)
**Affected service(s)**: xstockstrat-config, and every service that subscribes to the namespace
**Config-only fix possible**: no

## Observed

A row with `value_type = 'int'` whose `value_data` does not start with a number (or lies beyond the
64-bit range) makes `GetConfig` and `WatchConfig` for that namespace and environment answer INTERNAL
`Error serializing response`. All other keys of the namespace become unreachable with it. A service
that reads the namespace does not start, because it waits for its first snapshot; an open stream ends
when the row turns bad, and each reconnect fails the same way.

`SetConfig` can create such a row: the stored type of an existing key is kept, so a string value
written to an existing `int` key with no registered bounds is stored as it is. A migration or a manual
`UPDATE` can as well.

## Expected

One bad row affects at most its own key: it is left out of the snapshot with an ERROR log that names
the key, so readers fall back to their default, and `SetConfig` refuses a value that does not fit the
stored type.

## Reproduction

1. `INSERT INTO config.config_values (namespace, key, value_type, value_data, environment) VALUES
   ('probe', 'a.good', 'string', 'x', 'staging'), ('probe', 'a.bad', 'int', 'abc', 'staging');` and
   notify or restart.
2. `GetConfig(namespace = "probe", environment = STAGING)` answers INTERNAL `Error serializing response`.

## Evidence

`services/xstockstrat-config/internal/value/namespace.go#proto`
> // proto reports false for an int that no int64 can carry.

Tests that pin the kept behavior: `TestUnserializableInt`, `TestAnUnserializableRowEndsTheWatch`
(`services/xstockstrat-config/internal/`).
Node.js at `1ca6918`: `services/xstockstrat-config/src/grpc/configServiceImpl.ts:1052` passes the result
of `parseInt` on unchecked, and the serializer throws on `NaN`.

## Root cause hypothesis

The snapshot is built from the rows without validating numbers, and one value that cannot be
serialized fails the whole message.

## Confidence

high
