# Ledger Go port — behavior differences from the Node.js service

**Recorded**: 2026-12-25
**Feature**: 393 `ledger-go-port` (`docs/roadmap/features/393-ledger-go-port/`)
**Applies to**: `xstockstrat-ledger` from the cutover commit `8f2a4e9` on; compared with the Node.js
service at `baf38f9`.

`xstockstrat-ledger` was reimplemented in Go with the gRPC contract, the schema, the migrations and
the config keys unchanged. The port's rule (product-spec FR-10) was a **closed list** of
differences: anything that differs from the Node.js service and is not in the list below is a
defect of the port. This note is that list, with what a caller or an operator can observe for each
item. `L/` stands for `services/xstockstrat-ledger/`.

## How parity was checked

- **Golden transcripts.** 36 requests (AppendEvent, GetEvent, QueryEvents, StreamEvents,
  ExportEvents) were recorded against the running Node.js service and are replayed against the Go
  service by `TestGoldenReplay_Main` and `TestGoldenReplay_ExportDisabled`
  (`L/internal/testdata/golden/`). Every step matches the recording except two, both item (a):
  `export-without-start` (Node: code 4 `Deadline exceeded`; Go: code 3
  `window exceeds ledger.export.max_window_days`) and `export-while-disabled` (Node: code 4; Go:
  code 9 `ledger export is disabled`). No difference outside the list was found
  (`docs/roadmap/features/393-ledger-go-port/context.md:239-249`).
- **Ported tests.** The disposition of each test case of the Node.js suite (ported, changed under a
  letter of this list, or not applicable) is recorded in
  `docs/roadmap/features/393-ledger-go-port/ported-cases.tsv`.
- **Memory** (the reason for the port; `context.md:257-290`, `:315-318`). Idle resident memory 60 s
  after boot: 27.2 MiB (Node.js: 75 MiB). Under the load scenario (200,000 seeded events, six
  replaying streams, a 50,000-row export, one subscriber that never reads, 10,000 appends) the peak
  was 79.7–81.4 MiB natively; in a container limited to 128 MiB the run finished twice without an
  out-of-memory kill (cgroup peak 61.3 MiB). The homelab limit went from `mem_limit: 160m` to
  `128m` with `GOMEMLIMIT: 96MiB`.

## The differences

"Basis" says how the item is established: **test** (a committed Go test pins it), **golden** (the
transcript replay), **probe** (a run against the Node.js service recorded in `context.md` or the
Deviation Log), **code** (read from the cited lines), or **spec** (stated by FR-10 from how the Go
runtime works; no committed test exercises it).

| | Difference | What a caller or operator can observe | Basis |
|---|---|---|---|
| (a) | **A failed server stream ends with its status.** Node.js destroyed the call without one. | A caller of `ExportEvents` or `StreamEvents` gets the error at once instead of waiting for its own deadline and seeing DEADLINE_EXCEEDED. See the note on (a). | golden, test, probe |
| (b) | **Log lines are `slog` JSON** (`time`, `level`, `msg`), not winston JSON (`timestamp`, `level`, `message`, `service`). | A log query on the ledger's `message` or `timestamp` field, or on a lower-case level text, no longer matches. See the note on (b). | code `L/cmd/server/main.go:59` |
| (c) | **Database error text** in INTERNAL and UNAVAILABLE messages: errors the server raised keep the server's primary message (as before); encode failures and connection-level errors are worded by the Go driver. Codes are unchanged. | A caller matching on message text sees, for example, `context deadline exceeded` where Node.js said `Query read timeout` in a stream's gap status. `GetEvent "not-a-uuid"` returns the same text as before. | golden, code `L/internal/repository/events.go:245-253` |
| (d) | **`ExportEvents` applies backpressure and stops when the client cancels.** | A cancelled export ends with CANCELLED, stops reading and closes its database connection; a slow client slows the read instead of filling the ledger's memory. | test `TestExportEvents_CancelledClientStopsTheRead`, `TestExport_StopsWhenTheContextEnds` |
| (e) | **Stream endings are ordered.** | Rows queued for a stream before a reconnect or a gap arrive before the ending; a reconnect or gap during the replay ends the stream at once, with no later row. | test `TestStream_ReconnectAfterReplayDeliversQueuedRowsThenEnds`, `TestStream_GapAfterReplayDeliversRowsQueuedBeforeIt`, `TestStream_ReconnectDuringReplayEndsWithoutLaterRows`, `TestStream_GapDuringReplayEndsAtOnce` |
| (f) | **Invalid UTF-8 in a string field is rejected** by the gRPC runtime. | A request carrying one fails before the handler runs; Node.js accepted it. | spec |
| (g) | **A database server certificate without a subjectAltName is rejected** (Go ignores the common name). | The ledger does not boot against such a server: the database check fails with a certificate error. **Open check — see the note on (g).** | spec |
| (h) | **The gRPC health service is served** (`grpc.health.v1.Health`). | Additive. The container healthcheck `/app/service healthcheck` uses it; `docker ps` shows the ledger as healthy only once it serves. | test `TestServer_ServesHealthOverMTLSAndOnlyTheLedgerService` |
| (i) | **An error on an idle database connection is recovered in-process.** | No process restart for it. (That Node.js exited on one was inferred at recon, not tested.) | spec; `docs/roadmap/features/393-ledger-go-port/recon.md:214-215` |
| (j) | **Server keepalive**: the ledger pings every 30 s and closes a connection whose peer does not answer within 10 s. | A stream or export whose client vanished without closing is released within about 40 s instead of staying open. Clients that ping every 30 s without a stream are accepted, as before. | test `TestKeepalive_AcceptsIdlePingsAndSetsNoIdleLimit` (values); the live ping run is the feature's Step 17 |
| (k) | **`int64` values above 2^53 are exact.** | A `sequence`, `from_sequence` or page token above 9,007,199,254,740,992 works; Node.js failed to decode it. | test `L/internal/event/notify_test.go` (`9007199254740993`) |
| (l) | **`DB_POOL_MAX` empty, `0` or not a plain positive integer gives 1.** In the Node.js service such a value made the driver fall back to 10, and a numeric prefix was accepted (`3abc` → 3). | The ledger never opens more than 1 query connection unless the variable is a plain positive integer. Set it to an integer and nothing changes. | test `TestNewPool_MaxConnsFromEnv` |
| (m) | **Config `client_id`** is `go-ledger-<pid>` (was `node-ledger-<pid>`). | Visible only where the config service reports a watcher's `client_id`. | test `L/internal/config/config_test.go:286` |
| (n) | **Concurrent appends that one client sends without waiting** may be sequenced in a different order. | Only a client that sends appends concurrently on one connection and relied on their relative `sequence`. A client that waits for each response is unaffected. | spec |
| (o) | **The idle query connection stays open** for minutes (the driver's default idle and lifetime limits) instead of closing after about 10 s. | `pg_stat_activity` shows the ledger at 2 connections steadily, not 1–2. The budget row (2) is unchanged. | code `L/internal/repository/pool.go:16-22` (no idle limit set) |
| (p) | **Runtime metrics and SDK resource attributes are Go's.** The registered signal names are unchanged. | Any runtime series and the SDK resource attributes of the ledger are the Go SDK's; the instrumentation scope of the ledger's own instruments is `ledger` (was `xstockstrat.ledger`). See the note on (p). | code `L/internal/telemetry/otel.go:113-118` |
| (q) | **Status text of streams cut at the shutdown deadline** is the Go runtime's. | A client whose stream is still open when the ledger stops (3 s after SIGTERM) sees the Go runtime's status for the forced stop; it reconnects and resumes as before. | spec |
| (r) | **A payload or metadata key named `__proto__` is stored.** The Node.js decoder dropped it silently. | An event with such a key now keeps it. See the note on (r). | probe (Deviation Log DEV-1) |
| (s) | **Timestamp edges.** `seconds` beyond ±2^53 falls back to the server time instead of failing the call; pre-1970 timestamps are returned in normalized form (non-negative `nanos`). | Only for timestamps outside any real event time. | probe (DEV-1); test `TestFromProto_MatchesTheNodeDecoder`, `TestValidTime` |
| (t) | **`DATABASE_URL` lexical edges at boot.** `;` or a malformed `%` escape in the query, and an upper-case scheme, are rejected; a multi-host URL with ports is accepted and every host is verified. | A deployment whose URL uses one of the rejected forms fails at boot with `db-tls: DATABASE_URL is unset or invalid`. All forms either fail closed or connect with full verification. | probe (DEV-1); test `TestResolve_Errors`, `TestResolve_MultiHostVerifiesEveryHost` |
| (u) | **A trimmed-row read interrupted by the loss of the listener connection** ends its subscriber with UNAVAILABLE instead of OK. | The client replays from its last sequence either way; only the status differs. | test `TestNotifier_ConnectionLossDuringResolveGapsItsSubscribers` |
| (v) | **An `x-user-id` header with a leading or trailing space is used as sent.** The Node.js runtime dropped the header, leaving the owner NULL. | Such an event is owned by the id including the space. The platform's edge sets the header from the verified session, so no known caller sends one. | probe (DEV-4) |
| (w) | **A panic inside a gauge's observe callback is not contained by the telemetry accessors.** Node contained a throwing callback; instrument-creation and registration errors are still dropped in Go. | None today: the ledger's only gauge callback reads an atomic value and cannot panic. A future gauge whose callback panics would surface in the metric reader instead of being swallowed. | `internal/telemetry/instruments_test.go` `TestAccessorsDropAnInstrumentWhoseMeterErrors` (DEV-6) |
| (x) | **DEBUG log records are exported to Grafana Cloud.** The Node.js service exported INFO and above. | About 8,700 log lines a day instead of about 100, nearly all "config snapshot received". Stdout is unaffected. The other Go services did the same. **Fixed by feature 399.** | staging Loki, 2026-12-25; `2026-12-25-go-otlp-log-bridge-exports-debug-defect.md` |

Session choices, not consequences of the runtime: (d), (e) and (l). (r)–(x) were found while
porting and added to the list (implementation-spec.md § Deviation Log DEV-1, DEV-3, DEV-4, DEV-6; (x) after the staging rollout, context.md).

### Note on (a) — statuses that are now delivered

| RPC | Condition | Status |
|---|---|---|
| `ExportEvents` | `ledger.export.enabled` is false | FAILED_PRECONDITION `ledger export is disabled` |
| `ExportEvents` | window wider than `ledger.export.max_window_days` | INVALID_ARGUMENT `window exceeds ledger.export.max_window_days` |
| `ExportEvents` | read failure | INTERNAL `Internal error: <database text>` |
| `StreamEvents` | trimmed row not found | INTERNAL |
| `StreamEvents` | trimmed row unreadable for another reason | UNAVAILABLE |
| `StreamEvents` | replay failure | INTERNAL `<database text>` (Node.js passed a bare error; INTERNAL is the port's choice) |
| `StreamEvents` | notifier absent | INTERNAL `event notifier not configured` (same choice) |

Measured against the Node.js service on 2026-12-25: `ExportEvents` with no `start` and an 8 s
deadline returned DEADLINE_EXCEEDED after 8009 ms (`context.md:36-37`); the Go binary returns
INVALID_ARGUMENT in 10 ms (`context.md:234`).

For the UI this makes two branches reachable for the first time: the trader BFF's export route maps
FAILED_PRECONDITION to HTTP 403 and INVALID_ARGUMENT to HTTP 400
(`services/xstockstrat-ui/src/routes/trader/api/ledger/export/+server.ts:72-76`). The end-to-end
check of both is the feature's Step 17.

### Note on (b) — what changes for log queries

- Keys: `msg` (was `message`), `time` (was `timestamp`); there is no `service` key in the line (the
  Loki stream label `service_name="ledger"` is unchanged). The level text in the line is upper-case
  (`INFO`, `WARN`, `ERROR`); filter on `detected_level`, as `docs/patterns/observability.md` says.
- `config.read_key` / `config.read_coverage` lines are structured (message `config.read_key` with
  `ns` and `key` attributes), like the other Go services, instead of the flat text
  `config.read_key ns=ledger key=…` (`docs/context-constitution.md`, "two spellings").
- A failed port bind is logged as `Fatal error` with `bind gRPC server: …` instead of
  `Failed to bind gRPC server` (DEV-4).
- No alert rule or dashboard expression specific to the ledger's log lines was found at recon
  (`docs/roadmap/features/393-ledger-go-port/recon.md:223`).

### Note on (g) — open check before a DigitalOcean environment runs the Go image

The homelab database certificate is issued with a subjectAltName
(`homelab-platform/scripts/init_secrets.py:361`), and homelab is where the Go ledger runs first.
**The DigitalOcean managed-PostgreSQL certificate was not inspected.** Before a DigitalOcean
environment is brought up on a Go ledger image, check that the cluster's server certificate has a
subjectAltName matching the host in `DATABASE_URL`. One way (not run against the cluster in this
feature; needs OpenSSL 1.1.1 or later — `brew install openssl@3` on macOS, whose system `openssl`
is LibreSSL):

```bash
openssl s_client -starttls postgres -connect <db-host>:25060 </dev/null 2>/dev/null \
  | openssl x509 -noout -text | grep -A1 'Subject Alternative Name'
```

If the certificate has none, the Go ledger will not boot there.

### Note on (p) — instrumentation scope

`ledger.notify.listener_up` and `ledger.notify.listener_reconnects` keep their names and their
entries in `packages/otel/produced-signals.tsv`. Their meter (instrumentation scope) is now named
`ledger`, the service name, as in the other Go services; the Node.js service used
`xstockstrat.ledger` (`git show baf38f9:services/xstockstrat-ledger/src/telemetry.ts`, line 247).
Nothing in the tree reads the scope name (`context.md:92-93`). `rpc.server.duration` keeps its
bucket boundaries: the Go SDK defaults equal the list the Node.js service set (debate `D-17`).

### Note on (r) — `__proto__` keys in the remaining Node.js services

The drop was seen by running the Node.js ledger's own decode path while generating test vectors
(DEV-1). The Deviation Log records it as a latent data loss in the Node.js services that share that
decoder; which of identity, notify and config accept a `Struct` or map from a caller was **not**
checked in this feature, and no defect report was filed for them. The Go ledger stores the key.

## Defects found during the port (reported, not fixed)

| Report | Status at recording |
|---|---|
| `docs/reports/2026-12-25-ledger-stream-subscriber-queue-unbounded-defect.md` — a subscriber that stops reading grows its queue without bound | open |
| `docs/reports/2026-12-25-ledger-listener-first-connect-no-resync-defect.md` — streams opened before the listener's first connect get no resync | open (fixed by feature 411) |
| `docs/reports/2026-12-25-ledger-stream-key-over-49-chars-append-fails-defect.md` — an append with a `stream_key` over 49 characters fails | open |

All three exist in the Node.js service too; the first two were kept on purpose (a fix would be a
behavior change, not a port), the third is a migration.

## Pre-existing observations (not changed by the port)

Each of these behaves in the Go service as it did in the Node.js one.

- **`from_sequence = 0` replays everything; the proto comment says "0 = live tail".**
  `packages/proto/ledger/v1/ledger.proto:80` (`StreamEventsRequest`) vs
  `L/internal/notifier/stream.go:40-43` and `TestStream_FromZeroReplaysEverythingThenTails`
  (Node.js: `ledgerServiceImpl.ts:255` at `baf38f9`). The comment is wrong, not the code: the
  consumers rely on the replay.
- **A live row whose sequence is below one already delivered is skipped for good**
  (`L/internal/notifier/stream.go:78-80`). Sequence order is not commit order, so a row that commits
  late can be missed by a stream that is already past it; the Node.js source named this "operator
  sign-off (a)" with a `pg_snapshot_xmin` bound as the follow-up (`ledgerServiceImpl.ts:308-309` at
  `baf38f9`; LEDGER-9).
- **`Stop` drops the subscribers without ending their streams** (`L/internal/notifier/notifier.go:134-145`;
  Node.js `eventNotifier.ts:76-84` at `baf38f9`). At shutdown the streams are ended by the server's
  forced stop, not by the notifier.
- **A stream ended by a reconnect stays in the fan-out set until its handler returns**
  (`L/internal/notifier/notifier.go:212-216` ends the subscription without removing it, where the gap
  path at `:330` removes it). Rows pushed to it afterwards are dropped (`:58`), so no caller sees a
  difference; the cost is one filter match per row until the handler unsubscribes (DEV-3).
- **The NOTIFY-body test helper exists twice**: `L/internal/service/harness_test.go` (`notifyBody`)
  and `L/internal/notifier/fakes_test.go` (`fullBody`) have the same body. Moving it to
  `L/internal/testdata/` was outside the step that added the second copy (DEV-4); it is a C-13
  second-consumer case for a follow-up.
