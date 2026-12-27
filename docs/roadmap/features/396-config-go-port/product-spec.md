# Product Spec: config-go-port

**Created**: 2026-12-25

---

## Problem Statement

The homelab stack runs twelve containers inside a CI-enforced 3072 MiB budget on a 4 GiB VM
(`deploy/homelab/compose.yml`). `xstockstrat-config` holds a 160 MiB limit and idles at 76 MiB
resident (measured, telemetry on) against ~30 MiB for the Go services. It needs nothing
Node-specific, so that footprint is runtime overhead — on the one service every other service
blocks on at boot.

## User Story

As the platform operator, I want `xstockstrat-config` reimplemented in Go with behavior identical to
the Node.js implementation, so that its memory footprint and homelab memory limit drop while every
dependent service keeps booting and receiving configuration unchanged.

## Functional Requirements

FR-1. The Go service serves the unchanged `xstockstrat.config.v1.ConfigService` contract on gRPC
port 50060 — `WatchConfig`, `GetConfig`, `GetSecret`, `SetConfig`, `ListKeys` — with the same status
codes, messages, defaults and field population as the Node service. Environment resolution is
unchanged: only `ENVIRONMENT_PRODUCTION` selects `production`; every other value selects `staging`.

FR-2. Value semantics are unchanged in both directions. Read side: an `int` row yields `int_val`
from JavaScript `parseInt(value_data, 10)` prefix parsing, a `float` row `float_val` from
`parseFloat`, a `bool` row `bool_val` true only for exactly `true`, every other type (`string`,
`json`, unknown) `string_val`; a secret row yields `string_val` `[redacted]` with `is_secret` true;
stored `0`, `0.0` and the empty string are sent as set oneof members; snapshot values never carry
`description` or `default_value`, and snapshots never carry `updated_at`. Write side: the stored
`value_data` is the JavaScript `String(x)` text of the scalar (`5.0` → `5`, `1e21` → `1e+21`) or the
`JSON.stringify` text of `json_val`; `value_type` is inferred from the set oneof member.

FR-3. The snapshot `version` is byte-identical to the Node service's for the same rows: the first
16 hex characters of SHA-256 over the per-key lines (keys sorted by UTF-16 code unit) followed by
the per-secret `secret_updated_at` lines. A client connected across the cutover sees no version
change caused by the port. `changed_keys` lists every key on SNAPSHOT and DELTA messages (row order)
and is empty on `GetConfig`.

FR-4. `WatchConfig` keeps its delivery semantics: the subscriber is registered before its snapshot
is read; the first message is a SNAPSHOT; a change that lands during that read is delivered as a
DELTA right after it; every DELTA carries the full namespace; a per-user subscriber receives the
global values overlaid with its own rows; a notification- or backstop-driven broadcast is skipped
for a subscriber whose version is unchanged, a reconnect resync is never skipped; a snapshot or
broadcast failure ends only that subscriber, with INTERNAL `Internal error: <cause>`.

FR-5. The change feed and liveness contract (PLAT-20) is unchanged: one LISTEN connection on
`config_changed` and `config_heartbeat`, issued before the boot reload; reloads and broadcasts
strictly ordered; every 10 s a heartbeat NOTIFY on the listener connection and a re-send of each
subscriber's last payload as a DELTA (skipped for a pending or backpressured subscriber, and for
every subscriber from the moment the head of the ordered reload/broadcast queue has been running for
more than 30 s until that queue is empty again, so that clients redial a wedged server); a listener
whose own heartbeat has not returned for 30 s is dropped; reconnect backoff 1 s doubling to 30 s
without jitter, followed by a full reload and an unconditional re-broadcast; a full backstop reload
every 300 s; a malformed notification or one without a namespace is ignored; a notification
without `environment` means `staging`.

FR-6. `SetConfig` keeps its checks, their order and their texts: prefixed key (INVALID_ARGUMENT) →
scope gate (PERMISSION_DENIED; global needs the ADMIN bit `0x04` of `x-access-scope` parsed like
`parseInt`, or an allow-listed internal caller whose mTLS peer carries the grant's DNS SAN; per-user
is owner-only, admin or not) → missing author (INVALID_ARGUMENT) → `platform.trading_state` enum →
scalar bounds (JavaScript `Number()` coercion, raw value in the message) → cross-key ordering (global
writes only) → existence gate (NOT_FOUND unless `create_key`) → encrypt when the stored row (exact,
else global, else the request on create) is secret → upsert that never changes an existing row's
`value_type` → `pg_notify('config_changed', {namespace,key,environment,user_id})` as a separate
statement. SQLSTATE 23514 and 23505 map to INVALID_ARGUMENT, any other failure to INTERNAL. The
response `version` is the server's epoch milliseconds as text. `caller_identity` is stored only for
an authorized internal-caller write.

FR-7. Read scoping is unchanged: on `GetConfig` and `ListKeys` a non-admin caller that propagates
`x-user-id` and asks for another non-empty `user_id` is read at its own id; `WatchConfig` and
`GetSecret` are not bound. `ListKeys` returns one entry per key (the caller's per-user row wins),
with `current_value` redacted for secret rows and a `FLOAT_SCALAR` validation rule for keys in the
bounds registry. The bounds registry and the cross-key rules hold the same keys and numbers.

FR-8. Secrets are unchanged: AES-256-GCM, stored blob `nonce(12) || ciphertext || tag(16)`, no
additional data, key from `CONFIG_SECRETS_ENCRYPTION_KEY` read at each use; every blob written by the
Node service decrypts, and every blob the Go service writes would decrypt in the Node code; the
service refuses to boot without a key that decodes to 32 bytes under the Node decoder's rules;
`value_data` of a secret row is `[redacted]`; plaintext leaves only through `GetSecret`, for a caller
whose `x-internal-caller` is on the secret allow-list for that namespace and key and whose mTLS peer
certificate carries the grant's exact DNS SAN; an unset secret answers `found=false`, a decrypt
failure INTERNAL `secret decrypt failed`. A prefixed key is refused INVALID_ARGUMENT before the
allow-list is consulted; `user_id` selects an exact scope (empty = the global row only, never a
fallback from a user's row to the global one). No secret value is ever logged.

FR-9. Boot and platform contracts are unchanged: fail-closed mTLS from `MTLS_CERT`/`MTLS_KEY`/
`MTLS_CA_CERT`; the fail-closed DB TLS rules for `DATABASE_URL` + `DATABASE_CA_CERT`; no
self-subscription; `DB_POOL_MAX` default 2 on the direct route with one of the two connections
permanently the listener (budget row unchanged); 15 s statement timeout; OTel off unless
`OTEL_ENABLED=true` and never fatal; the produced metric and log signal names keep their registry
entries (`config.watch.terminated`, `config.listener_up`, `config.listener_reconnects`,
`config.last_reload_timestamp`).

FR-10. The container exposes readiness through an exec-form healthcheck (`/app/service healthcheck`,
gRPC health over mTLS) in every compose file, reports SERVING only after the boot reload, and
accepts the 30 s keepalive pings existing clients send without a stream.

FR-11. Every artifact outside the service that is coupled to its language is updated in the same
change so all CI gates stay green: CI job matrix (Go lint/test/coverage and a Go `config-db-test`),
`go.work`, the pnpm workspace lockfile, `docker-compose.yml`, `deploy/homelab/compose.yml` +
`render-assert.jq`, `.do/app.yaml` + `.do/app.dev.yaml`, `packages/otel/produced-signals.tsv`,
`scripts/bootstrap.py`, the UI `dbTlsPlatformGuard` test, `.jscpd.json`, the tests in other services
that read this service's TypeScript by path, and the docs that describe the service as Node.js. The
migration-SQL checks that live in this service's Node test suite today keep running in CI.

FR-12. The homelab memory limit for the service drops from 160 MiB to the value a recorded load
measurement selects, by a rule fixed before measuring: `mem_limit: 96m` with `GOMEMLIMIT: 72MiB` when
the worst-case scenario peaks at ≤ 80 MiB resident, otherwise `128m` with `96MiB` when it peaks at
≤ 108 MiB; a peak above 108 MiB selects nothing — the limit stays 160 MiB, the cause is
investigated and the result recorded as a failed objective; in that case `GOMEMLIMIT` is not set and
AC-19 asserts `160m`. The scenario is fixed in design before
any run (subscribers × namespace size × change rate × stalled readers, plus the idle figure).
`GOMEMLIMIT` is set only in `deploy/homelab/compose.yml`, the one deployment with a container memory
limit (as for the other Go services); local compose and the DigitalOcean specs do not set it. The
selected pair is written here and into AC-19 once measured, is asserted by
`render-assert.jq`, and the 3072 MiB stack total still holds. **Selected: `mem_limit: 96m`, `GOMEMLIMIT: 72MiB`**
(measured 2026-12-25: peak 39.1 MiB, idle 23.2 MiB; readings in context.md, Step 18).

FR-13. Deliberate differences are closed and enumerated; anything else that differs from Node is a
defect of this feature. (l), (r), (s) and (t) contain session choices made under the operator's gate
delegation; the others follow from the runtime. The set (design D-17, D-24):
  (a) **Stream error status is delivered.** Node ends a failed `WatchConfig` subscriber with
  `call.destroy`, which sends no status (measured 2026-12-25: the client saw only its own deadline).
  The Go service returns INTERNAL `Internal error: <cause>` to a subscriber that is reading; one that
  has stopped reading is ended when its transport drains or closes.
  (b) **Log line shape** is slog JSON (`time`,`level`,`msg`) like the other Go services, not winston
  JSON; message texts and field names are kept.
  (c) **Database error text** in INTERNAL messages: server-raised errors keep the server's primary
  message; client-side, timeout and connection-level errors are worded by pgx. Codes are unchanged.
  (d) **The gRPC health service** is served (additive; used by the exec healthcheck; it adds its own
  `rpc.server.duration` series).
  (e) **Server keepalive** (30 s ping, 10 s timeout) closes connections to peers that vanished.
  (f) **Invalid UTF-8 in a request string field** is rejected by the gRPC runtime; Node replaced the
  bytes with U+FFFD and went on.
  (g) **A database server certificate without a subjectAltName** is rejected (Go ignores the CN).
  (h) **`DATABASE_URL` lexical edges at boot** follow feature 393 (t).
  (i) **`DB_POOL_MAX` empty, `0` or not a plain positive integer** yields 2 (node-pg would fall back
  to 10, and `parseInt` accepts a numeric prefix).
  (j) **Runtime metrics and SDK resource attributes** are Go's; registered signal names are unchanged.
  (k) **Status text of streams cut at the shutdown deadline** is the Go runtime's.
  (l) **Subscriber identity is unique.** Node keys a subscriber by
  `namespace:env:user:undefined:<epoch ms>` (it reads a field the decoder never sets), so two
  subscribers with the same scope in the same millisecond collide and the first never receives a
  snapshot. The Go service gives every subscription its own identity; logs carry the real `client_id`.
  (m) **Malformed request bytes**: still INTERNAL; the text is the Go runtime's, not
  `Error deserializing request`. (An `int_val` beyond ±(2^53−1) keeps Node's code and text.)
  (n) **Key order of a stored `json_val` object**: integer-like keys first, then sorted; Node kept
  the request's wire order after the integer-like keys. No first-party caller sends `json_val`.
  (o) **A `ConfigValue` carrying two oneof members on the wire**: the last one wins (protobuf rule);
  Node took string, int, float, bool in that order.
  (p) **An idle pooled-connection error** is recovered in-process instead of ending the process.
  (q) **A key named `__proto__`** is served and stored; Node's object assignment loses it.
  (r) **The point at which the 10 s re-send pauses for a subscriber that is not reading** is set by
  the Go transport's buffers (about 64 KiB, then 16 queued messages); close to Node's, not
  byte-identical.
  (s) **A database connection attempt that does not complete within 2 minutes is abandoned** (the
  Go pool's default) and an idle connection that no longer answers is detected within 15 s; Node
  waits for the operating system.
  (t) **`LOG_LEVEL` is ignored**; the service logs at INFO like the other Go services. No deployment
  file sets the variable.
The list is extended only through the implementation spec's Deviation Log. Each caller-visible item
and every existing bug found is reported under `docs/reports/`; no existing bug is fixed.

## Out of Scope

- Any proto, schema, migration or config-key change; `services/xstockstrat-config/migrations/` stays
  where it is.
- Fixing known config defects (see `services/xstockstrat-config/docs/context-constitution-findings.md`).
- Extracting shared Go packages out of the per-service copies (rejected in feature 347).
- The clients' config watchers in the other services.
- Promotion to `main`.

## Affected Services

Exact service names from CLAUDE.md Service Registry:
- `xstockstrat-config` — reimplemented in Go.
- `xstockstrat-ui` — test-only: `src/lib/server/dbTlsPlatformGuard.test.ts` enumerates the Node
  `dbTls.ts` copies.
- `xstockstrat-agent` — test-only: tests that parse `configServiceImpl.ts` by path
  (`tests/test_list_opportunities_deadline.py`, `tests/test_tool_deadlines.py`).

## Consumer Surface(s)

- [ ] **UI** — none.
- [ ] **Agent** — none.
- [x] **None** — internal/platform-only. The service is consumed by the other services, the UI BFF
  and the agent over the unchanged gRPC contract; a successful port is one no consumer can observe.

## Proto Contract Changes

- [x] No proto changes required

## Config Key Changes

- [x] No new config keys

The service reads no config keys (it is the source and never subscribes to itself); its tuning
values are code constants. `scripts/config-wiring.json` therefore gains no Go reader for this
service; entries that name this service's TypeScript files, if any, are moved or removed in design.

## Database Changes

- [x] No schema changes

## Feature Workflow Notes

Branch to create: `claude/config-go-port-k7m2q9` (harness session branch, based on `main-dev`, one PR
into `main-dev`; used instead of `feature/config-go-port`).
Approval gates required (per docs/runbooks/feature-workflow.md):
- [x] 1 service owner approval (no proto or config change; language change of one service)
- [ ] 2 service owners + platform lead (breaking proto change)
- [ ] DBA review + service owner (schema migration)

Rollout note: this service is the hub. The PR merges after the identity, notify and ingest ports,
and the staging rollout check includes that every other service stayed healthy and received a
snapshot from the Go service.

## Acceptance Criteria

See `acceptance.feature` (scenarios `@AC-*`) — the single source of acceptance truth (Constitution
**C-15**). Each `FR-N` above is covered by ≥1 tagged scenario there.

## Open Questions

Each item is closed here or handed to `/sdd-design` with its decision rule; none is left undecided.

- [x] `int` rows whose `value_data` does not parse (`parseInt` → NaN) and values beyond 2^53 —
  deferred to design (owner: this session). Rule: the Node service is run against such rows and what
  it puts on the wire (or how the call ends) is recorded; the Go service reproduces that outcome, and
  only where the Go runtime cannot does the case take an FR-13 letter through the Deviation Log.
- [x] Backpressure — deferred to design. Rule: Node buffers writes without bound and skips only the
  10 s re-send while a write is undrained; the Go design must keep "a slow subscriber never blocks
  the ordered queue or another subscriber" and "the re-send is skipped while undelivered data is
  queued for that subscriber"; any bound that Node does not have needs a letter. Unbounded growth, if
  kept, is reported as a defect, not fixed.
- [x] Home of the ~21 migration-SQL text checks — deferred to design. Rule: they keep running in CI
  on every change to `services/xstockstrat-config/migrations/**`, with the same assertions; the
  runner may change, the checks may not be dropped (ported-case ledger rows).
- [x] Source of truth for the bounds registry read by the agent tests — deferred to design. Rule:
  one registry (the Go source), and the agent tests keep failing when a bound they depend on changes.
- [x] Known trap (`docs/roadmap/ledger/fails.md`, 074-fix-config-write-authz: tests that never
  execute their cases) — decided: every ported case is shown RED against a naive implementation
  before GREEN, recorded in context.md, and the ported-case ledger accounts for every old case.
- [x] Lenient hex key decoding — decided: reproduced, not lettered (context.md assumption 3).
- [x] Shared Go files — decided: byte-identical per-service copies of `mtls.go`, the telemetry core
  and the ledger's `internal/dbtls`; no `watchcore.go` (no self-subscription).
