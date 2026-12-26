# Defect: Ledger append fails for a stream_key longer than 49 characters

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: append-rejected
**Environment**: dev (claude/friendly-newton-lgk1l3 @ 8f2a4e9; language-independent — the cause is a migration, so the Node.js service on main-dev @ baf38f9 behaves the same)
**Affected service(s)**: xstockstrat-ledger, xstockstrat-ui, xstockstrat-analysis
**Config-only fix possible**: no

## Observed

An insert into `ledger.events` whose `stream_key` is longer than 49 characters is rejected by the
database, so `AppendEvent` fails for it. A key of exactly 49 characters is stored.

Reproduced on 2026-12-25 against the local TimescaleDB (PostgreSQL 16.16, the repository's
migrations applied), with a 50-character key and with the copilot key, each inside a transaction
that was rolled back:

```text
ERROR:  22023: channel name too long
CONTEXT:  SQL statement "SELECT pg_notify(channel, payload)"
PL/pgSQL function ledger.notify_event_inserted() line 18 at PERFORM
LOCATION:  Async_Notify, async.c:649
```

The insert trigger sends each row on two NOTIFY channels: `ledger_stream_all`, and a per-key
channel named `ledger_stream_` (14 characters) followed by the key with every non-alphanumeric
character replaced by `_`. PostgreSQL refuses a channel name of more than 63 characters, the
trigger function fails, and the insert fails with it. Nothing in the tree listens on the per-key
channel: the ledger's listener uses `ledger_stream_all` only.

By the service code the caller gets INTERNAL with the message
`Internal error: channel name too long` (the RPC was not called in this session; the database
error above was reproduced directly).

Known producer over the limit: the trader BFF's copilot note thread. Its key is
`copilot:{user_id}:default`, which is 52 characters for a 36-character UUID user id
(`identity.users.user_id` is a `UUID` column), so a copilot note is not stored. The local database holds no row with a `copilot:` key, and no row with a key longer than
49 characters, out of 218,220.

Second known producer, seen on staging on 2026-12-26 at 08:42:54 UTC: xstockstrat-analysis's
`analysis.snapshot.captured` / `.degraded`. Its key is `snapshot:{user}:{account}:{symbol}:{mode}`,
over 60 characters for any event with a UUID user id, so none of those audit events is stored. The
RPC answered INTERNAL as described above. The snapshot itself is saved.

Most producers emit ledger events best-effort (root PLAT-N1), so for them a key over the limit
means the event is dropped with a log line, not a failed request. The patterns listed in the
ledger's `CLAUDE.md` are at most 46 characters when their id is a 36-character UUID; a key built
from free-form parts, such as xstockstrat-ingest's `signal:{source}:{symbol}`, depends on the length
of those parts.

Found while writing the Go port's database tests (feature 393, Deviation Log DEV-2); not caused by
the port and not fixed by it (the fix is a migration).

## Expected

`AppendEvent` stores an event whatever the length of its `stream_key` (the column is `TEXT`), or
rejects a key it cannot accept with INVALID_ARGUMENT naming the limit. A copilot note is saved.

## Reproduction

1. Connect to a database with the ledger migrations applied:
   `psql 'postgres://xstockstrat:devpassword@localhost:5432/xstockstrat?sslmode=disable' -v VERBOSITY=verbose`
2. Run, and note that the first insert succeeds (channel name of 63 characters) and the second
   fails with `ERROR:  22023: channel name too long`:

```sql
BEGIN;
INSERT INTO ledger.events (event_id, event_type, source_service, stream_key, payload, metadata, occurred_at, recorded_at)
VALUES (gen_random_uuid(), 'defect.repro', 'repro', repeat('k', 49), '{}', '{}', now(), now());
ROLLBACK;
BEGIN;
INSERT INTO ledger.events (event_id, event_type, source_service, stream_key, payload, metadata, occurred_at, recorded_at)
VALUES (gen_random_uuid(), 'defect.repro', 'repro', repeat('k', 50), '{}', '{}', now(), now());
ROLLBACK;
```

3. The same failure with the copilot key: replace `repeat('k', 50)` by
   `'copilot:00000000-0000-4000-8000-0000000000c1:default'` (52 characters).

Each `ROLLBACK` leaves no row behind (the two inserts still consume sequence values, which the
ledger's sequence allows).

## Evidence

`services/xstockstrat-ledger/migrations/001_ledger_events_hypertable.up.sql:69`
>     channel := 'ledger_stream_' || regexp_replace(NEW.stream_key, '[^a-zA-Z0-9]', '_', 'g');

`services/xstockstrat-ledger/migrations/001_ledger_events_hypertable.up.sql:81`
>     PERFORM pg_notify(channel, payload);

`services/xstockstrat-ledger/internal/notifier/notifier.go:17`
> 	channel        = "ledger_stream_all"

`services/xstockstrat-ledger/internal/service/ledger.go:110`
> 		return nil, status.Error(codes.Internal, "Internal error: "+text)

`services/xstockstrat-ui/src/lib/copilot.ts:28`
>   return `${COPILOT_STREAM_PREFIX}${userId}:${COPILOT_THREAD}`;

`services/xstockstrat-ui/src/lib/server/traderBff.ts:159`
>         streamKey: copilotStreamKey(claims.user_id),

`services/xstockstrat-ingest/app/handlers/servicer.py:1513`
>                         stream_key=f"signal:{signal.source}:{signal.symbol}",

`services/xstockstrat-analysis/app/engine/pnl_pattern_consumer.py:410`
>             f"snapshot:{position_id}",

`services/xstockstrat-identity/migrations/001_identity_tables.up.sql:7`
>     user_id         UUID            PRIMARY KEY DEFAULT gen_random_uuid(),

`services/xstockstrat-ledger/internal/repository/dbtest_helpers_test.go:63`
> // runID stays short: a stream_key over 49 characters fails the insert, because the NOTIFY

## Root cause hypothesis

The trigger builds an unused per-key NOTIFY channel from the unbounded `stream_key`, and
`pg_notify` limits a channel name to 63 characters; the error aborts the insert.

## Confidence

high
