# Product Spec: ledger-go-port

**Created**: 2026-12-25

---

## Problem Statement

The homelab stack runs twelve containers inside a CI-enforced 3072 MiB budget on a 4 GiB VM
(`deploy/homelab/compose.yml`). Each Node.js backend holds a 160 MiB limit and idles at ~75 MiB
resident (measured, telemetry on), against ~30 MiB and a 96 MiB limit for the existing Go services.
`xstockstrat-ledger` needs nothing Node-specific, so its footprint is pure runtime overhead.

## User Story

As the platform operator, I want `xstockstrat-ledger` reimplemented in Go with behavior identical to
the Node.js implementation, so that its memory footprint and homelab memory limit drop without any
caller, operator runbook or stored row changing.

## Functional Requirements

FR-1. The Go service serves the unchanged `xstockstrat.ledger.v1.LedgerService` contract on gRPC
port 50057: `AppendEvent`, `QueryEvents`, `StreamEvents`, `GetEvent`, `ExportEvents`, with the same
status codes, messages, defaults, ordering and pagination as the Node service.

FR-2. `AppendEvent` keeps its write semantics: server-assigned UUIDv4 `event_id`, owner precedence
(request `user_id`, else `x-user-id`, else NULL), millisecond-precision `occurred_at`/`recorded_at`,
`occurred_at` defaulting to the server time when absent or invalid, and at-most-once append per
non-empty `idempotency_key` (a retry returns the stored event), safe at query-pool size 1.

FR-3. `StreamEvents` keeps its delivery semantics: subscribe before replay, bounded replay batches
of 1000 that release the pool between batches, deduplication by sequence across the replay→live
switch, `from_sequence` inclusive, a stream ended with OK when the listener reconnects, and a
non-OK end when a trimmed NOTIFY row cannot be resolved (INTERNAL when the row is not found,
UNAVAILABLE otherwise).

FR-4. Live tailing uses one dedicated LISTEN connection on `ledger_stream_all` with ordered fan-out;
trimmed (>7000 char) notifications are resolved on that connection by primary key using the
notification's original `recorded_at` text, under `ledger.stream.resolve_timeout_ms`. A slow
subscriber never blocks delivery to another subscriber or the listener.

FR-5. `ExportEvents` keeps its gate and scope: FAILED_PRECONDITION `ledger export is disabled` when
`ledger.export.enabled` is false, INVALID_ARGUMENT `window exceeds ledger.export.max_window_days`
when the window is too wide, rows scoped to the inbound `x-user-id` only, pages of 1000 events, read
on a connection that is not the query pool.

FR-6. Boot and platform contracts are unchanged: fail-closed mTLS from `MTLS_CERT`/`MTLS_KEY`/
`MTLS_CA_CERT`; the fail-closed DB TLS rules for `DATABASE_URL` + `DATABASE_CA_CERT`; config
snapshot for namespace `ledger` within 90 s before serving; `DB_POOL_MAX` default 1 plus the one
listener connection (direct route, budget row unchanged); OTel off unless `OTEL_ENABLED=true` and
never fatal; the produced metric and log signal names keep their registry entries.

FR-7. The container exposes readiness through an exec-form healthcheck (`/app/service healthcheck`,
gRPC health over mTLS) in every compose file, and accepts the 30 s keepalive pings existing clients
send without a stream.

FR-8. Every artifact outside the service that is coupled to its language is updated in the same
change so all CI gates stay green: CI job matrix (Go lint/test/coverage and a Go `ledger-db-test`),
`go.work`, the pnpm workspace lockfile, `docker-compose.yml`, `deploy/homelab/compose.yml` +
`render-assert.jq`, `scripts/check-watcher-copies.py`, `scripts/config-wiring.json`,
`packages/otel/produced-signals.tsv`, the UI `dbTlsPlatformGuard` test, `.jscpd.json`, and the docs
that describe the ledger as Node.js.

FR-9. The homelab memory limit for the ledger drops from 160 MiB, to the value the recorded load
measurement selects (design D-18): `mem_limit: 96m` with `GOMEMLIMIT: 72MiB` when the scenario peaks
at ≤ 80 MiB resident, otherwise `128m` with `96MiB` when it peaks at ≤ 108 MiB. The selected literal
pair is written here and into AC-13 once measured, is asserted by `render-assert.jq`, and the stack
total still holds. **Selected: `mem_limit: 128m`, `GOMEMLIMIT: 96MiB`** (measured 2026-12-25, context.md)

FR-10. Deliberate differences are closed and enumerated; anything else that differs from Node is a
defect of this feature. (d), (e) and (l) are choices made by the session under the operator's gate
delegation; the others follow from the runtime. The set:
  (a) **Stream error status is delivered.** Node ends a failed server stream with `call.destroy(err)`,
  which sends no status: the client waits for its own deadline and sees DEADLINE_EXCEEDED (verified
  2026-12-25 against the running Node service: ExportEvents with no `start`, 8 s deadline → code 4
  after 8009 ms). The Go service returns a status immediately. Where the Node code names one it is
  kept: ExportEvents disabled (9), window too wide (3), read failure (13); StreamEvents trimmed-row
  gap (13 not found / 14 otherwise). Where Node passes a bare Error the Go service chooses INTERNAL
  (13): StreamEvents replay failure (message = the database error text) and notifier absent
  (`event notifier not configured`). FR-1/FR-3/FR-5 name these codes.
  (b) **Log line shape** is slog JSON (`time`,`level`,`msg`) like the other Go services, not winston
  JSON (`timestamp`,`level`,`message`,`service`).
  (c) **Database error text** in INTERNAL and UNAVAILABLE messages: server-raised errors use the server's primary
  message (same text as Node); client-side encode failures and connection-level errors are worded
  by pgx. Codes are unchanged.
  (d) **Export applies backpressure and stops when the client cancels**; Node ignores both.
  (e) **Stream endings are ordered**: rows already queued for a subscriber before a gap or a
  reconnect are delivered before the ending; a reconnect or gap during replay ends the stream at
  once without delivering later rows.
  (f) **Invalid UTF-8 in a string field** is rejected by the gRPC runtime.
  (g) **A database server certificate without a subjectAltName** is rejected (Go ignores the CN).
  (h) **The gRPC health service** is served (additive; used by the exec healthcheck).
  (i) **An idle database connection error** is recovered in-process instead of ending the process.
  (j) **Server keepalive** (30 s ping, 10 s timeout) closes connections to peers that vanished.
  (k) **int64 values above 2^53** are handled exactly instead of failing decode.
  (l) **`DB_POOL_MAX` empty, `0` or not a plain positive integer** yields 1 (node-pg would fall
  back to 10; Node's `parseInt` would also accept a numeric prefix such as `3abc`).
  (m) **Config `client_id`** is `go-ledger-<pid>` instead of `node-ledger-<pid>`.
  (n) **Concurrent un-awaited appends** from one client may be sequenced in a different order.
  (o) **The idle pooled connection stays open** instead of closing after ~10 s idle.
  (p) **Runtime metrics and SDK resource attributes** are Go's; registered signal names are unchanged.
  (q) **Status text of streams cut at the shutdown deadline** is the Go runtime's.
  (r) **A payload or metadata key named `__proto__`** is stored; the Node decoder drops it.
  (s) **Timestamp edges**: `seconds` beyond ±2^53 falls back to the server time instead of failing
  the call; pre-1970 timestamps are emitted in normalized form (non-negative `nanos`).
  (t) **`DATABASE_URL` lexical edges at boot**: `;` or a malformed `%` escape in the query and an
  upper-case scheme are rejected; a multi-host URL with ports is accepted (fully verified).
  (u) **A trimmed-row read interrupted by the loss of the listener connection** ends its subscriber
  with UNAVAILABLE instead of OK; the client replays from its last sequence either way.
  (v) **An `x-user-id` header with a leading or trailing space** is used as sent; the Node runtime
  drops it (owner NULL).
  (w) **A panic inside a gauge's observe callback** is not contained by the telemetry accessors
  (Node contained a throwing callback); instrument creation and registration errors are still dropped.
  (x) **DEBUG log records are exported over OTLP** (about 8,700 lines a day instead of about 100);
  found on staging after the merge and removed by feature 399.
  ((r)–(t) were added during execution — implementation-spec.md § Deviation Log DEV-1; (u) — DEV-3; (v) — DEV-4; (w) — DEV-6.)
Each caller-visible item is reported as a behavior note or defect under `docs/reports/`; no other
existing bug is fixed.

## Out of Scope

- Any proto, schema, migration or config-key change.
- Fixing known ledger defects (export backpressure/cancel, `from_sequence = 0` semantics, missing
  stream status on error) beyond what the Go runtime makes unavoidable (FR-10).
- Extracting shared Go packages (mTLS, config watcher, telemetry) out of the per-service copies.
- The other Node/Python services (separate features: identity, notify, config, ingest, analysis).
- Resizing the homelab VM (owner value in the instance config repository).

## Affected Services

Exact service names from CLAUDE.md Service Registry:
- `xstockstrat-ledger` — reimplemented in Go.
- `xstockstrat-ui` — test-only: `src/lib/dbTlsPlatformGuard.test.ts` enumerates the Node `dbTls.ts`
  copies and must stop expecting the ledger's.

## Consumer Surface(s)

- [ ] **UI** — none.
- [ ] **Agent** — none.
- [x] **None** — internal/platform-only. The ledger is consumed only by other backend services and
  the UI BFF over the unchanged gRPC contract; a successful port is one no consumer can observe.

## Proto Contract Changes

- [x] No proto changes required

## Config Key Changes

- [x] No new config keys

The three existing keys are unchanged (namespace `ledger`, stored key namespace-relative, C-05):

| Stored key | Type | Code default | Seed migration | Reader today | Live mechanism |
|---|---|---|---|---|---|
| `export.enabled` | bool | `true` | config `022` | `src/grpc/ledgerServiceImpl.ts:exportEvents` | read per call from the watcher |
| `export.max_window_days` | int | `365` | config `022` | `src/grpc/ledgerServiceImpl.ts:exportEvents` | read per call from the watcher |
| `stream.resolve_timeout_ms` | int | `2000` (≤0 → 2000) | config `033` | `src/services/eventRowResolver.ts:streamResolveTimeoutMs` | read per resolve and per listener connect |

The Go readers keep the same per-use read (PLAT-6); their `path:symbol` is fixed in design.

`scripts/config-wiring.json` holds per-file receiver entries for the ledger's TypeScript readers;
those entries (and the `dynamic` entry for `configWatcher.ts:lookup`) move to the Go files or are removed. `scripts/config-heal/catalog.tsv` and applied config migration
`041` cite the TypeScript reader paths and stay as they are (frozen catalog; F-01).

## Database Changes

- [x] No schema changes

## Feature Workflow Notes

Branch to create: `claude/friendly-newton-lgk1l3` (harness-assigned session branch, based on
`main-dev`, PR into `main-dev`; used instead of `feature/ledger-go-port` because the session may push
to that branch only).
Approval gates required (per docs/runbooks/feature-workflow.md):
- [x] 1 service owner approval (no proto or config change; language change of one service)
- [ ] 2 service owners + platform lead (breaking proto change)
- [ ] DBA review + service owner (schema migration)

## Acceptance Criteria

See `acceptance.feature` (scenarios `@AC-*`) — the single source of acceptance truth (Constitution
**C-15**). Each `FR-N` above is covered by ≥1 tagged scenario there.

## Open Questions

- [x] Fan-out queue bound (known trap, `docs/roadmap/ledger/fails.md`: grpc-js stream ignoring
  `write()`'s false return, "RSS 59 → 476 MB"). Decision rule for design: Node queues live events per
  stream without bound; the Go service keeps that (an unbounded per-subscriber FIFO drained by its own
  sender), because a bound would add an eviction behavior Node does not have. The unbounded growth is
  reported as a defect, not fixed.
- [x] Missing stream status — decided: FR-10(a).
- [x] Log shape — decided: FR-10(b). Design must list every log-based alert/query that matches a
  ledger line and show it still matches or is updated in this change.
- [x] Source of shared Go files — decided: byte-identical per-service copies of the existing Go
  services' `mtls.go`, `watchcore.go` and telemetry core, as the three Go services
  already do (a shared module was rejected in feature 347). Only `watchcore.go` is registered in
  `scripts/check-watcher-copies.py` today; the ledger copy joins that group, and `mtls.go`/telemetry
  stay unregistered copies like their siblings.
