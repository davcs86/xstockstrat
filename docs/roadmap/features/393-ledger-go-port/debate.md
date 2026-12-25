# Debate Register: ledger-go-port

**State**: in-debate
**Mode**: full
**Rounds run**: 1 (round numbers continue across runs; the mode's 2–5 / 1 bounds count this run only)

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-25 | /sdd-design | 14 | 7 | 0 | 11 | 0 | yes |

## Settled Decisions

<!-- Status: settled → superseded by D-m (only after a user-approved REOPEN) -->
| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | Layout: `cmd/server/main.go`; `internal/{config,mtls,telemetry,dbtls,event,notifier,repository,service}`. `service` implements `LedgerServiceServer` directly (no Connect/handler layer). Pure logic lives in packages the coverage gate counts (`dbtls`, `event`, `notifier`). | `.github/workflows/ci.yml:378`; recon § Patterns to REUSE | settled |
| D-2 | 1 | Byte-identical copies from portfolio: `internal/config/watchcore.go` (registered in `check-watcher-copies.py` group `go`), `internal/mtls/mtls.go`, `internal/telemetry/{shutdown,logbridge,hostlabel}.go`; `otel.go` core copied with service name + instruments replaced. Not copied: `telemetry/client.go`, `middleware/` (no outbound per-request calls). | `scripts/check-watcher-copies.py:13-43`; `services/xstockstrat-portfolio/internal/telemetry/otel.go:119,310-352` | settled |
| D-3 | 1 | Query pool = pgxpool, default max 1, `SELECT 1` at boot; idempotent append = one acquired connection, BEGIN → claim → insert → COMMIT, duplicate → ROLLBACK and lookup on the same connection (LEDGER-1). | `services/xstockstrat-ledger/src/grpc/ledgerServiceImpl.ts:111-160`; `src/index.ts:33-40` | settled |
| D-4 | 1 | Listener = one goroutine owning one `pgx.Conn`; `OnNotification` decodes, snapshots matching subscribers at arrival and appends to the notifier queue; the loop drains the queue in order then waits. Trimmed rows resolve inline on that connection: `SET statement_timeout` on change, PK read with the stub's original `recorded_at` text, context of 2×T. SQLSTATE 57014 → gap UNAVAILABLE, connection kept; 2×T expiry → connection closed, reconnect ends all streams OK (LEDGER-8). Reconnect after a fixed 2000 ms; log 1st and every 10th failure. | `src/services/eventNotifier.ts:163-265`; `src/services/eventRowResolver.ts:20-40` | settled |
| D-5 | 1 | Export reads on a dedicated non-pool connection built from the same config, iterating `pgx.Rows` and sending a message per 1000 rows; no `DECLARE CURSOR`. This is the reading of `@AC-7 @021` ("reads rows from a DB cursor"): rows are streamed incrementally and never buffered whole. | `src/grpc/ledgerServiceImpl.ts:424-446`; `docs/sdd/business-rules/platform.feature:96` | settled |
| D-6 | 1 | StreamEvents: the handler goroutine is the subscriber's sender; buffer and live queue are one unbounded FIFO (mutex + slice + wake channel + one terminal value). Subscribe → capture `MAX(sequence)` bound → replay in 1000-row batches, each fully read and the connection released before any Send → drain FIFO skipping `seq <= maxSeq`. `maxSeq` is the last *delivered* sequence, seeded `from_sequence - 1`. One decoded immutable event is shared across all subscriber FIFOs. | `src/grpc/ledgerServiceImpl.ts:246-352` | settled |
| D-7 | 1 | Terminal semantics: first terminal wins; appends after a terminal are dropped. A terminal (reconnect or gap) observed before replay reaches the bound returns immediately and discards the FIFO; after replay, a reconnect delivers rows already queued then returns OK, a gap delivers rows queued before it then returns INTERNAL (not found) / UNAVAILABLE. | adversary O-1; `services/xstockstrat-portfolio/internal/service/portfolio_service.go:350-375` | settled |
| D-8 | 1 | gRPC server: `keepalive.EnforcementPolicy{MinTime: 10s, PermitWithoutStream: true}`; `ServerParameters{Time: 30s, Timeout: 10s}` with no `MaxConnectionIdle`; gRPC health service registered, port bound only after config snapshot, DB check and the first listener start *attempt*; no reflection (Node has none); otelgrpc stats handler; shutdown via `StopServer` with 2 s flush + 3 s graceful (5 s total, as Node). | `src/index.ts:42-83`; `services/xstockstrat-trading/cmd/server/main.go:153-163` | settled |
| D-9 | 1 | DB TLS: `internal/dbtls` is the only constructor of DB configs (pool, listener, export). Rules in Node's order; scheme required; parse errors never wrapped (they contain the URL); TLS → force `sslmode=verify-full` and set `RootCAs` on the config and on every fallback (or assert there are none); `AppendCertsFromPEM` false fails boot; `PGSSL*` env must not weaken it. A Go test in `dbtls` asserts no other `TLSConfig`/`InsecureSkipVerify`/`pgx.Connect(`/`pgxpool.New(` in the service. | `src/dbTls.ts:9-36`; pgx `pgconn/config.go:249-253,412-423,742,913` | settled |
| D-10 | 1 | All inbound timestamps (append `occurred_at`, query `time_range`, export `start`/`end`, window span) and all outbound ones go through one millisecond-truncation helper that also reproduces `toValidDate`'s fallback; `recorded_at` is the server clock truncated to ms. | `src/grpc/ledgerServiceImpl.ts:95,192-199,384-391,449-453` | settled |
| D-11 | 1 | Payload/metadata JSON: a Struct→JSON walker matching `JSON.stringify` (NaN/±Inf → null; unset kind dropped in objects, null in lists); JSONB → Struct via protojson; NOTIFY payloads decode into a typed struct with `Sequence int64` and `Payload json.RawMessage` (nil = trimmed stub). SQL names its columns explicitly instead of `SELECT *`. | `src/grpc/ledgerServiceImpl.ts:88-89,455-470`; adversary O-9 | settled |
| D-12 | 1 | Error mapping: codes and messages per recon/product-spec FR-10(a); database error text is `PgError.Message` when the error is a server error, else `err.Error()`. | `src/grpc/ledgerServiceImpl.ts:107,146,236,366,416` | settled |
| D-13 | 1 | Cancellation: pool acquisition waits under the request context; once a connection is held, statements run under `context.WithoutCancel`; the replay loop checks the request context between batches; shutdown never blocks on `pgxpool.Close()`. | adversary O-7 | settled |
| D-14 | 1 | Cutover is one PR (sources, Dockerfile, compose, homelab, `.do`, CI, registries, docs); rollback is reverting it — image and compose revert together because the Node image has no `/app/service`. | `deploy/homelab/compose.yml:68-87`; `.github/workflows/deploy-homelab.yml:86,124,200` | settled |

## Rejected Alternatives (locked)

<!-- Status: locked → reopened @ round N (user, context.md <ISO>) -->
| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | `DECLARE CURSOR`/`FETCH` for export | Adds a transaction and round trips for no memory gain; pgx already streams rows incrementally. | locked |
| R-2 | 1 | Bounded subscriber FIFO with eviction | Adds a stream ending Node does not have (spec: no existing bug is fixed); revisit as a defect fix. | locked |
| R-3 | 1 | Separate replay buffer plus a `live` flag (mirror Node) | Needs an atomic switch that a single FIFO avoids. | locked |
| R-4 | 1 | Resolve trimmed rows on the query pool | Breaks `@AC-4 @248` / LEDGER-8 at pool size 1. | locked |
| R-5 | 1 | Copy the sibling Go services' `KeepaliveParams` verbatim (incl. `MaxConnectionIdle: 60s`) | Sends GOAWAYs to idle callers that the Node server never sent. | locked |
| R-6 | 1 | Keep Node and only tune its heap | Measured ~75 MiB idle is mostly runtime; misses the goal. | locked |
| R-7 | 1 | Shared Go module for mTLS/watcher/telemetry | Out of scope; rejected in feature 347 (`docs/roadmap/features/347-alpaca-adaptive-rate-limit/context.md:23`). | locked |

## Objections

<!-- Status: open → closed @ round N (<how>) | waived @ round N (user) | reopened @ round N (user) -->
| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | Reconnect/gap during replay could deliver a later queued row then OK, losing the unreplayed range for consumers that resume from last-received+1. | yes | closed @ round 1 (D-7; RED tests for reconnect-mid-replay and gap-mid-replay required) |
| O-2 | 1 | Sub-millisecond inbound timestamps would filter differently from Node (FR-1). | yes | closed @ round 1 (D-10) |
| O-3 | 1 | AC-14 has no repeatable test step if parity evidence is session-only (C-15). | yes | open — proposal: commit the request set + normalized golden responses recorded from Node at the base commit under `internal/testdata/`, replayed against Go in the `dbtest` job |
| O-4 | 1 | C-16 CHANGE sign-offs missing; FR-10 is a closed set but the design needs further deliberate differences (export backpressure + stop on cancel; connection-level error text; rows queued before a gap delivered first; invalid UTF-8 rejected; CN-only DB certs rejected; health service added; idle-connection errors no longer crash the process; server keepalive Time/Timeout). | yes | open — operator confirmed scope and gate delegation 2026-12-25 (context.md); FR-10 and AC-14 must be amended to enumerate the additions |
| O-5 | 1 | 96m is not shown to be safe: unbounded queues, restart-time concurrent from-0 replays, export. | yes | open — needs a numeric pass line and a fallback limit; FR-9/AC-13 to be amended |
| O-6 | 1 | With blocking Send, a vanished peer can hold a stream FIFO or an export's direct DB connection for grpc-go's default 2 h keepalive. | no | closed @ round 1 (D-8 `Time: 30s, Timeout: 10s`) |
| O-7 | 1 | Unbounded `WithoutCancel` at pool size 1. | no | closed @ round 1 (D-13) |
| O-8 | 1 | Listener start must not fail boot; Node sends no resync on the first successful connect; subscribe and reconnect broadcast must share one lock. | no | open — pin in design; the first-connect gap is preserved and reported as a defect |
| O-9 | 1 | `SELECT *` with pgx's statement cache breaks on a later `ADD COLUMN`. | no | closed @ round 1 (D-11 explicit columns) |
| O-10 | 1 | `dbtls` hardening: fallbacks, `PGSSL*` env, PEM parse failure; SAN on the DB cert is a cutover precondition. | no | closed @ round 1 (D-9; homelab generator issues the DB server cert with `subjectAltName=DNS:<host>` — `homelab-platform/scripts/init_secrets.py:361`) |
| O-11 | 1 | Coverage gate can pass on copied code while RPC logic counts for nothing (C-08; `fails.md:1941`). | no | open — per-stream FIFO/replay/terminal logic must live in a counted package; assert the ported case count |

## Reopen Petitions

<!-- Verdict: dropped (evidence not new — already on record at <ID>) | pending user | user reopened | user declined -->
| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
