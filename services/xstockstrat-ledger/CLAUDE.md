# xstockstrat-ledger — CLAUDE.md

<!-- context-forge:constitution-pointer:start -->
> **Constitution:** non-obvious local invariants (dedup lookup reuses the held connection at pool=1, `StreamEvents` subscribe→replay→live ordering and its endings, resume-from-sequence, global_sequence default, `dbtls` as the only DB-config constructor, statements detached from caller cancellation, the keepalive policy) live in [`docs/context-constitution.md`](docs/context-constitution.md); defects (unbounded subscriber queue, no resync on the listener's first connect, `stream_key` over 49 characters) in [`docs/context-constitution-findings.md`](docs/context-constitution-findings.md). Inherits the root [`PLAT-*` constitution](../../docs/context-constitution.md).
<!-- context-forge:constitution-pointer:end -->

## Role

Go gRPC service implementing an **append-only event store**. Every service in the platform writes domain events here. Events are **immutable** — no UPDATE or DELETE is permitted at the database level (enforced via PostgreSQL **triggers**, `deny_mutation`; rules aren't supported on hypertables). Supports live streaming via PostgreSQL LISTEN/NOTIFY.

## Docker Build Pattern

Go pattern — see `docs/patterns/docker-build.md` for multi-stage builder, static binary compilation (`CGO_ENABLED=0`), and distroless final images.

The image has no shell, so the compose healthcheck is the exec form `["CMD", "/app/service", "healthcheck"]` (gRPC health over mTLS on `127.0.0.1:$GRPC_PORT`) in both `docker-compose.yml` and `deploy/homelab/compose.yml`, and the service takes no `WAIT_FOR` (root PLAT-N2).

## Ports

| Protocol | Port | Purpose |
|---|---|---|
| gRPC | `50057` | Internal service-to-service (protobuf) |

This service is **gRPC-only** (`cmd/server/main.go` runs a single `grpc-go` server exposing
`AppendEvent`, `QueryEvents`, `GetEvent`, `StreamEvents`, the server-streaming `ExportEvents` and
`grpc.health.v1.Health`; no reflection). All callers connect over gRPC `50057`.

## Layout

| Package | Holds | Constraint |
|---|---|---|
| `cmd/server` | Boot order, server options, the `healthcheck` subcommand | The port is bound only after the config snapshot, the database check and the listener start |
| `internal/service` | The five RPCs | Only maps repository/notifier results to statuses and messages |
| `internal/notifier` | Listener loop, fan-out, `Stream` (the per-stream state machine) | No pgx import; counted by the coverage gate |
| `internal/repository` | Query pool, append/query/get/replay, export, the pgx listener connection | Takes its configs from `internal/dbtls` only |
| `internal/event` | Pure row, timestamp, page-token and JSON conversions | Counted by the coverage gate |
| `internal/dbtls` | Every database connection config (fail-closed TLS) | LEDGER-10 |
| `internal/config`, `internal/mtls`, `internal/telemetry` | `watchcore.go`, `mtls.go`, `shutdown.go`, `logbridge.go`, `hostlabel.go` are byte-identical to xstockstrat-portfolio's | Edit every Go service's copy or none (`scripts/check-watcher-copies.py` guards `watchcore.go`) |

The `go-lint` coverage gate (40%) does not count `cmd`, `repository`, `telemetry` or `service`: logic
that must be covered belongs in `notifier`, `event`, `dbtls` or `config`.

## Critical Invariants

1. **Events are immutable.** The database enforces `NO UPDATE`, `NO DELETE` via `deny_mutation` **triggers** on `ledger.events` (`migrations/001_ledger_events_hypertable.up.sql:47,54,58`).
2. **All services write here.** The ledger is the system's audit trail and event replay source.
3. **stream_key** is the logical partition for event replay (bare `{order_id}` for trading `order.*`, `order:{id}` for `order_intent.*`, `portfolio:{user_id}`, etc.)
4. **sequence** is globally monotonic and may gap (`nextval`; rolled-back inserts burn values) — never decreasing.
5. **`QueryEvents.owner_only` scopes the read to `user_id = x-user-id`** (feature 263); NULL-owned rows are never returned under it. Every user-facing edge MUST set it (the trader BFF does, except on the copilot key it forces and on `account:` keys it ownership-checks); internal callers leave it false. The field defaults to false, so an edge that forgets it fails **open**.

## Live Streaming Architecture (connection budget)

`StreamEvents` does **not** hold a pooled DB connection for the stream's lifetime. Instead a
single dedicated LISTEN connection — owned by the listener goroutine of `internal/notifier`
(`Notifier`) and opened outside the query pool by `repository.DialListener` — tails the
`ledger_stream_all` channel (the DB trigger emits every insert there in addition to the
per-`stream_key` channel) and fans each row out to in-process subscribers, filtered per subscriber by
`stream_key`/`event_type`. Each stream (`notifier.Stream`, on its handler goroutine) subscribes to
the notifier first, then replays history in bounded pool batches (`event.ReplayBatchSize`, up to a
`MAX(sequence)` bound captured after subscribing, the connection released before any send), then
drains its queue, skipping every sequence it already delivered.

Never hold a pooled connection for a stream's lifetime: query pool = 1 + 1 dedicated LISTEN connection (the old
per-stream design froze every `AppendEvent`; consumers: LEDGER-3). A stream unsubscribes when its
handler returns, whatever the cause. On a listener reconnect the stream ends with OK; when a trimmed
row cannot be read it ends with INTERNAL (row not found) or UNAVAILABLE. In every case the client
reconnects and replays from its last sequence (ending rules: LEDGER-12).

## Dependencies

| Dependency | Type | Reason |
|---|---|---|
| xstockstrat-config | gRPC WatchConfig | Live config at startup |
| TimescaleDB | DB (schema: `ledger`) | Append-only events hypertable |

## Config Keys Consumed

Namespace: `ledger`. Every key is read per use from `config.Watcher`, never cached (root PLAT-6).

| Key | Type | Default | Description |
|---|---|---|---|
| `export.enabled` | bool | `true` | Master on/off switch for `ExportEvents` (feature 021). When `false`, the RPC rejects with `FAILED_PRECONDITION` (BFF → HTTP 403). Read via `GetBool` in `internal/service/streams.go` — seeded `value_type` `bool` (never `string`). |
| `export.max_window_days` | int | `365` | Maximum `ExportEvents` window span in days (feature 021). A wider start..end is rejected with `INVALID_ARGUMENT` (BFF → HTTP 400). Read via `GetInt` in `internal/service/streams.go` — seeded `value_type` `int`. |
| `stream.resolve_timeout_ms` | int | `2000` | Bound on the LISTEN-connection trimmed-row resolve (statement_timeout; 2× client backstop). ≤0 → 2000. Read via `Watcher.StreamResolveTimeoutMs` (`internal/config/config.go`) and applied per session via SET-on-change. Seeded `value_type` `int` (config migration 033). |

A new config read needs its receiver registered in `scripts/config-wiring.json` (`check-config-wiring.mjs --final` fails with `unattributed` otherwise).

## Idempotent Append

`AppendEvent` accepts an optional `idempotency_key`. When set, the event is appended **at
most once** for that key: a retried call (e.g. a caller re-sending after a transient
transport failure such as a ledger-restart GOAWAY) returns the originally-stored event
instead of inserting a duplicate. An empty key preserves the prior behavior (every call
inserts). Dedup is backed by the `ledger.idempotency_keys` table — claim-key and event
insert happen in one transaction, so a key is only recorded if its event was stored.

## Database

- Compression / retention: **not implemented** — no migration or script adds a Timescale compression or
  retention policy, and no config key controls either
- Live streaming: `pg_notify('ledger_stream_{stream_key}', ...)` fires on every insert

## Stream Key Conventions

A `stream_key` longer than 49 characters cannot be appended: the insert trigger's per-key NOTIFY
channel exceeds PostgreSQL's 63-character limit (open defect, `docs/context-constitution-findings.md`).

| Pattern | Used By |
|---|---|
| `{order_id}` (bare; `order.*`) / `order:{order_id}` (`order_intent.*`) | xstockstrat-trading |
| `portfolio:{user_id}` | xstockstrat-portfolio |
| `portfolio:risk` | xstockstrat-portfolio `portfolio.risk.*` events (a fixed global key, not a user id; the owner is in `AppendEventRequest.user_id` and in the payload) |
| `backfill:{job_id}` | xstockstrat-ingest |
| `formula:{formula_id}` | xstockstrat-indicators |
| `alert:{alert_id}` | xstockstrat-notify |
| `config:{namespace}` | xstockstrat-config |
| `account:{account_id}` | xstockstrat-trading (reconciliation rows are NULL-owned) |
| `copilot:{user_id}:default` | xstockstrat-ui trader BFF (copilot note thread) |

## Observability (feature 294-signal-map-instrumentation)

- No `loop tick ok`: the notifier's listener is a reconnect loop, not a tick loop.
- Instruments (no labels): `ledger.notify.listener_up` (1 when connected, 0 from the start of a reconnect) and `ledger.notify.listener_reconnects`. Reconnect failures log at the 1st and every 10th consecutive attempt (N=10).
- Logs are `slog` JSON on stdout (`time`, `level`, `msg`), bridged to OTLP when `OTEL_ENABLED=true`.

## Testing

```bash
cd services/xstockstrat-ledger
GOWORK=off go test ./... -race -count=1                      # unit suites, no database
GOWORK=off golangci-lint run --modules-download-mode=mod

# Real-PostgreSQL suites (//go:build dbtest) — need a migrated TimescaleDB
LEDGER_DB_TEST_URL='postgres://xstockstrat:devpassword@localhost:5432/xstockstrat?sslmode=disable' \
  GOWORK=off go test -tags dbtest -race -count=1 -p 1 ./internal/repository/... ./internal/service/...
```

- **`-p 1` is required** for the dbtest run: the packages share one database and its database-wide
  NOTIFY channel. For the same reason no test calls `t.Parallel()`, and a test terminates only its own
  listener's backend.
- With `LEDGER_DB_TEST_URL` unset the dbtest suites **skip**; under `CI=true` they fail instead. A run
  that skipped is not evidence — check the output for `SKIP`.
- **Golden transcripts** (`internal/testdata/golden/*.json`, replayed by `TestGoldenReplay_*` in the
  dbtest run) hold what the Node.js ledger answered at the commit named in their `provenance`. The
  `node` results are a recording that can no longer be re-made: never edit them. A failing replay means
  the service's caller-visible behavior changed — fix the code, or, for a deliberate change, add a `go`
  override naming the fields it changes and the letter of a listed difference
  (`docs/reports/2026-12-25-ledger-go-port-behavior-differences.md`).

## Environment Variables

> mTLS: requires `MTLS_CERT`/`MTLS_KEY`/`MTLS_CA_CERT` (fail-closed) — see root `CLAUDE.md` § Environment Variable Naming Convention.

```text
GRPC_PORT=50057
CONFIG_ENDPOINT=xstockstrat-config:50060
DATABASE_CA_CERT=<PEM>                 # required unless sslmode=disable — docs/patterns/database.md
DB_POOL_MAX=1                          # query pool size (anything but a plain positive integer → 1); live streaming uses a separate dedicated LISTEN connection (1 + 1 = 2 total, see Live Streaming Architecture)
APPLICATION_ENV=development         # development | production
GOMEMLIMIT=96MiB                       # homelab only (deploy/homelab/compose.yml, paired with mem_limit: 128m; both asserted by render-assert.jq)
```
