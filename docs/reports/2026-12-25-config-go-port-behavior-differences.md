# Config Go port — behavior differences from the Node.js service

**Recorded**: 2026-12-25
**Feature**: 396 `config-go-port` (`docs/roadmap/features/396-config-go-port/`)
**Applies to**: `xstockstrat-config` from the merge of feature 396 on; compared with the Node.js
service at `1ca6918`.

`xstockstrat-config` was reimplemented in Go with the gRPC contract, the schema, the migrations and
the stored configuration unchanged. The port's rule (product-spec FR-13) was a **closed list** of
differences: anything that differs from the Node.js service and is not in the list below is a defect
of the port. This note is that list, with what a caller or an operator can observe for each item.
`S/` stands for `services/xstockstrat-config/`.

## How parity was checked

- **Golden transcripts.** Requests to all five RPCs were recorded against the running Node.js service
  on a real database and are replayed against the Go service by `TestGoldenReplay`
  (`S/internal/testdata/golden/`): replies, statuses, message texts, snapshot versions, the number and
  order of stream messages, stored rows and notifications. Every accepted difference is an override
  that names its letter. No difference outside the list was found.
- **Ported tests.** The disposition of all 487 cases of the Node.js suite (482 plus five of feature 390) is in `ported-cases.tsv` in
  the feature directory; the 129 migration checks run unchanged on Node (`S/migration-checks/`).
- **Memory** (the reason for the port). Idle resident memory 60 s after boot: 23 MiB (Node.js:
  76 MiB). With 24 subscribers, one change a second for 120 s and a forced listener loss, the peak was
  39.1 and 38.6 MiB natively and 38.8 MiB in a container limited to 96 MiB. The homelab limit is
  `mem_limit: 96m` with `GOMEMLIMIT: 72MiB`.

## The differences

"Basis" says how the item is established: **golden** (the transcript replay), **test** (a committed Go
test pins it), **probe** (a run against the Node.js service, recorded in the feature's `context.md` or
`recon.md`), or **spec** (stated from how the Go runtime works; no committed test exercises it).

| | Difference | What a caller or operator can observe | Basis |
|---|---|---|---|
| (a) | **A `WatchConfig` stream that the server fails ends with its status.** Node.js destroyed the call without one. | The subscriber gets INTERNAL `Internal error: <cause>` at once and reconnects, instead of waiting for its own silence timeout. One that has stopped reading is ended when its transport drains or closes. | golden, test `TestAFailedWatchEndsWithAStatus`, probe |
| (b) | **Log lines are `slog` JSON** (`time`, `level`, `msg`), not winston JSON (`timestamp`, `level`, `message`). Message texts and field names are kept, except: `Broadcast config update` carries `namespace`, `env` and `subscribers` as fields instead of inside the text; the re-send line likewise carries `subscribers`; the boot failure reads `Fatal error`; and the two telemetry warnings (failed init, failed `host_provider` labelling) have the wording of the other Go services. | A query on the config service's `message` or `timestamp` field, or on a lower-case level text, no longer matches; filter on `detected_level`. | code `S/cmd/server/main.go#main` |
| (c) | **Database error text** in INTERNAL messages: errors the server raised keep the server's primary message; client-side, timeout and connection errors are worded by the Go driver. Codes are unchanged. | Only a caller matching on the text of a connection failure sees it. | test `TestErrorsReadAsTheServersMessage`, `TestDB_Errors` |
| (d) | **The gRPC health service is served** (`grpc.health.v1.Health`). | Additive; the container healthcheck uses it, so `docker ps` shows the service healthy only once it serves. It adds its own `rpc.server.duration` series. | test `TestServer_ServesHealthAndOnlyTheConfigService` |
| (e) | **Server keepalive**: a ping every 30 s; a peer that does not answer within 10 s is disconnected. | The subscription of a client that vanished without closing is released within about 40 s. Clients that ping every 10 s or slower are accepted, with or without a stream. | test `TestKeepalive_AcceptsIdlePingsAndSetsNoIdleLimit` |
| (f) | **Invalid UTF-8 in a request string field is rejected** by the gRPC runtime. | Such a request fails with INTERNAL; Node.js replaced the bytes with U+FFFD and went on. | golden |
| (g) | **A database server certificate without a subjectAltName is rejected** (Go ignores the common name). | The service does not boot against such a server, and no other service boots without it. **Open check — see the note on (g).** | spec |
| (h) | **`DATABASE_URL` lexical edges at boot.** `;` or a malformed `%` escape in the query, and an upper-case scheme, are rejected; a multi-host URL with ports is accepted and every host is verified. | A URL in a rejected form fails the boot with `db-tls: DATABASE_URL is unset or invalid`. | test `TestResolve_Errors`, `TestResolve_MultiHostVerifiesEveryHost` |
| (i) | **`DB_POOL_MAX` empty, `0` or not a plain positive integer gives 2.** Node.js then used the driver's default of 10, and accepted a numeric prefix. | The service never opens more than 2 connections unless the variable is a plain positive integer. | test `TestNewPoolSettings` |
| (j) | **Runtime metrics and SDK resource attributes are Go's.** The registered signal names are unchanged. | Node.js runtime series of this service stop; Go ones start. | test `TestExportedMetricsCarryResource` |
| (k) | **Status text of streams cut at the shutdown deadline** is the Go runtime's. | A subscriber still connected when the service stops sees the Go wording and reconnects as before. | spec |
| (l) | **Every subscription has its own identity.** Node.js keyed a subscriber by scope and millisecond, so two of the same scope in one millisecond collided and the first never received a snapshot. | That collision is gone. Logs carry the real `client_id` (Node.js always logged none) and a `subId` with a different last part. | test `TestSubscribersOfOneInstantBothGetASnapshot`, probe |
| (m) | **Malformed request bytes**: still INTERNAL, with the Go runtime's text instead of `Error deserializing request`. | Only a client that sends invalid protobuf. An `int_val` beyond ±(2^53−1) keeps the Node.js code and text. | golden |
| (n) | **Key order of a stored `json_val` object**: integer-like keys first, then sorted; Node.js kept the request's order after the integer-like keys. | The stored text of such a value can differ. No first-party caller sends `json_val`. | golden, test `TestStructJSON` |
| (o) | **A `ConfigValue` that carries two alternatives on the wire**: the last one wins (the protobuf rule); Node.js took string, int, float, bool in that order. | Only hand-made protobuf. | golden |
| (p) | **An error on an idle database connection is recovered in-process.** | No process restart for it. | spec |
| (q) | **A key named `__proto__` is served and stored.** Node.js lost it. | Such a key now appears in snapshots. | golden |
| (r) | **The point at which the 10 s re-send pauses for a client that is not reading** is set by the Go transport's buffers (about 64 KiB, then 16 queued messages). | Close to the Node.js point, not byte-identical. Changes are still queued for such a client in both. | test `TestResendsPauseForABackloggedSubscriber`, `TestAClientThatStopsReadingDelaysNobody` |
| (s) | **A database connection attempt is abandoned after 2 minutes**, and an idle connection that no longer answers is detected within 15 s. Node.js waited for the operating system. | After a network failure towards the database the service recovers sooner. | test `TestDB_AVanishedPeerDoesNotBlockAReload`, `TestNewPoolSettings` |
| (t) | **`LOG_LEVEL` is ignored**; the service logs at INFO. | No deployment file sets the variable. The Node.js DEBUG line of the 10 s re-send does not exist in Go: at INFO it would never be written. | test `TestTheLastPayloadIsSentAgainEveryTick` |

Session choices, not consequences of the runtime: (l), (r), (s) and (t).

### Note on (g) — open check before a DigitalOcean environment runs the Go image

The homelab database certificate is issued with a subjectAltName, and the Go services already run
against it. **The DigitalOcean managed-PostgreSQL certificate was not inspected.** Every service waits
for the config service at boot, so this check decides whether that whole environment starts. Before a
DigitalOcean environment is brought up on a Go config image, check that the cluster's server
certificate has a subjectAltName matching the host in `DATABASE_URL`; the command is in
`2026-12-25-ledger-go-port-behavior-differences.md`, note on (g).

## Defects found during the port (reported, not fixed)

Each exists in the Node.js service and was kept on purpose: a fix would be a behavior change, not a
port.

| Report | Status at recording |
|---|---|
| `docs/reports/2026-12-25-config-listener-lost-during-boot-never-reconnects-defect.md` | open (fixed by feature 410) |
| `docs/reports/2026-12-25-config-unparseable-int-row-fails-namespace-defect.md` | open (fixed by feature 409) |
| `docs/reports/2026-12-25-config-watch-subscriber-queue-unbounded-defect.md` | open |
| `docs/reports/2026-12-25-config-watch-terminated-double-count-defect.md` | open |
| `docs/reports/2026-12-25-config-snapshot-trading-mode-minus-one-defect.md` | open |

## Pre-existing observations (not changed by the port)

- **A namespace whose rows are all deleted keeps its last snapshot** until the service restarts: a full
  reload replaces only the namespaces it finds (`S/internal/feed/queue.go#loadAll`,
  `TestAnEmptiedNamespace`).
- **`SetConfigResponse.version` is not a snapshot version.** It is the wall clock in milliseconds; a
  snapshot's `version` is a content hash. A client that compares the two never finds them equal
  (`S/internal/service/write.go#SetConfig`).
- **`DB_POOL_MAX=1` never finishes booting**: the listener holds the only connection and the first load
  waits for a second one (`TestDB_APoolOfOneNeverFinishesBooting`).
