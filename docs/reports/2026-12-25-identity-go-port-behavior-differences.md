# Identity Go port — behavior differences from the Node.js service

**Recorded**: 2026-12-25
**Feature**: 394 `identity-go-port` (`docs/roadmap/features/394-identity-go-port/`)
**Applies to**: `xstockstrat-identity` from the merge of feature 394 on; compared with the Node.js service at
`0db7a791`.

`xstockstrat-identity` was reimplemented in Go with the gRPC contract, the schema, the migrations, the config
keys, and the token and password formats unchanged. The port's rule (product-spec FR-12) was a **closed list**
of differences: anything that differs from the Node.js service and is not listed here is a defect of the port.
`I/` stands for `services/xstockstrat-identity/`.

**Two items need an operator's attention: (u), audit events now reach the ledger, and (n), the `docker exec`
path for `manage-users.py` is gone.**

## How parity was checked

- **Golden transcripts.** 376 calls in ten transcripts were recorded from the running Node.js service and are
  replayed against the Go service by `TestGoldenReplay_*` in the `identity-db-test` CI job. Status, message,
  reply, database rows, log lines, counters and audit requests are compared. Every difference falls under
  (b), (p), (q) or (u).
- **Both implementations side by side.** A token minted by either one validates on the other, `jsonwebtoken`
  accepts the Go token, and Go, Node.js and Python verify a `$2b$10$` hash written by Go.
- **Ported tests.** 228 cases of the Node.js suite: 206 ported, 1 changed under (a), 21 not applicable
  (`docs/roadmap/features/394-identity-go-port/ported-cases.tsv`).
- **Memory** (the reason for the port), native processes, 2026-12-25. Idle resident memory 60 s after boot:
  24.4–25.1 MiB (Node.js: 77.5 MiB). Highest peak of three load runs: 73.8 MiB (Node.js, one run without the
  homelab's heap cap: 210.6 MiB). After a burst of large `ListUsers` replies Go stays at about 70 MiB, so idle
  memory is not always 25 MiB. The homelab limit is now `mem_limit: 96m` with `GOMEMLIMIT: 72MiB`.

## The differences

"Basis": **test** (a committed Go test), **golden** (the transcript replay), **code** (read from the cited
file), or **spec** (stated from how the Go runtime works; no committed test exercises it).

| | Difference | What a caller or operator can observe | Basis |
|---|---|---|---|
| (a) | **Log lines are `slog` JSON** (`time`, `level`, `msg`), not winston JSON (`timestamp`, `level`, `message`, `service`). Lines of the shared config watcher and telemetry copies take the Go services' wording. | A log query on identity's `message` or `timestamp` field, or on a lower-case level text, no longer matches. Filter on `detected_level`. | code `I/cmd/server/main.go`; test `TestGoldenReplay_*` (messages and fields) |
| (b) | **Database and transport error text.** Server-raised database errors keep PostgreSQL's primary message; client-side and connection errors are worded by the Go drivers. The audit failure log keeps its `<code> <NAME>:` prefix. Codes are unchanged. | A caller matching the text of a connection-level INTERNAL sees other words. | golden `errors.json`, `ledger_down.json`; test `TestMalformedUserID_AnswersTheServerText` |
| (c) | **Invalid UTF-8 in a string field is rejected** by the gRPC runtime. | The request fails before the handler runs; Node.js accepted it. | spec |
| (d) | **A database server certificate without a subjectAltName is rejected.** | The service does not boot against such a server. **Open check, see the note on (d).** | spec |
| (e) | **The gRPC health service is served.** | Additive; the container healthcheck uses it. | test `TestServer_ServesHealthOverMTLSAndOnlyTheIdentityService` |
| (f) | **An error on an idle database connection is recovered in-process.** | No process restart for it. | spec |
| (g) | **Keepalive**: the server pings every 30 s and closes a connection whose peer does not answer within 10 s; the audit client pings too. | A vanished client is released within about 40 s, and a vanished ledger host fails an audit call after about 40 s instead of at the TCP timeout. | test `TestKeepalive_AcceptsIdlePingsAndSetsNoIdleLimit` (values) |
| (h) | **`DB_POOL_MAX` empty, `0` or not a plain positive integer gives 2.** The Node.js driver fell back to 10, or read `3abc` as 3. | Identity never opens more than 2 connections unless told to. | test `TestNewPool_MaxConns` |
| (i) | **Config `client_id`** is `go-identity-<pid>` (was `node-identity-<pid>`). | Visible only where the config service reports its watchers. | test `TestWatcher_SubscribesToIdentityNamespaceWithGoIdentityClientID` |
| (j) | **Idle pooled connections stay open** instead of closing after about 10 s. | `pg_stat_activity` shows identity at up to 2 connections steadily. The budget row (2) is unchanged. | code `I/internal/repository/pool.go` |
| (k) | **Runtime metrics and SDK resource attributes are Go's.** Registered signal names are unchanged; the instrumentation scope is `identity` (was `xstockstrat.identity`). | Dashboards on Node.js runtime series of identity go empty. Nothing in the tree reads the scope name. | code `I/internal/telemetry/otel.go`; test `TestIdentityInstruments_NamesAndLabels` |
| (l) | **A metadata key named `__proto__` is stored.** The Node.js decoder dropped it. | Such a key in `UpdateUserMetadata` is kept. | code `I/internal/wire/json.go` |
| (m) | **`DATABASE_URL` lexical edges at boot.** `;` or a malformed `%` escape in the query, and an upper-case scheme, are rejected; a multi-host URL with ports is accepted and fully verified. | A URL in a rejected form fails the boot with `db-tls: …`. | test `TestResolve_Errors`, `TestResolve_MultiHostVerifiesEveryHost` |
| (n) | **The image ships only the service binary.** Python and `/app/scripts/manage-users.py` are gone. | `docker exec <identity> … manage-users.py` no longer works. See the note on (n). | container: `ls` is not found in the image |
| (o) | **Status text of calls cut at the shutdown deadline** is the Go runtime's. | Only the wording differs. | spec |
| (p) | **Correctly signed tokens whose claims have a type identity never mints** are refused: `ValidateToken` answers UNAUTHENTICATED `invalid or expired token`; `RevokeToken` with a non-string `user_id` answers INTERNAL `invalid user_id claim`. | None known: no signer in the platform makes such a token. | golden `session.json`; test `TestValidateClaims_Refusals` |
| (q) | **Stored values no RPC can write** (hand-written SQL only): a `users.metadata` that is not an object reads as `{}`; a NULL inside `roles` or `redirect_uris` is dropped. | Only for rows edited by hand. | golden `metadata.json`; test `TestRoles` |
| (r) | **Compression**: deflate requests are refused; replies to gzip requests are gzip-compressed. | No platform client compresses. | test `TestServer_AcceptsACompressedRequest` (gzip); deflate: spec |
| (s) | **Runtime-worded statuses** for an unknown method or undecodable bytes: same codes, Go wording. | Only the wording differs. | spec |
| (t) | **A `$2a$` hash checked against a password of 255 bytes or more**: Go cuts at 72 bytes; Node.js wrapped the length at 8 bits. | Only for a very long password on a hash neither identity nor `manage-users.py` writes. | spec |
| (u) | **Audit events reach the ledger.** The Node.js service never delivered one. | See the note on (u). | golden (all (u) overrides); test `TestAppend_RequestAndHeaders`; observed end to end |
| (v) | **DEBUG log records are exported to Grafana Cloud.** The Node.js service exported INFO and above. | About 8,700 more log lines a day, nearly all `config snapshot received`. Stdout is unaffected. | code `I/internal/telemetry/logbridge.go`; volume from the ledger's port; `2026-12-25-go-otlp-log-bridge-exports-debug-defect.md` |

(p)–(t) come from the design debate, (u) and (v) were found while porting (implementation-spec.md § Deviation
Log, DEV-7 and DEV-9).

### Note on (u) — audit events now arrive

The Node.js client left a required map out of its request, so its encoder refused every event before sending
it. The Go service sends the event Node.js built. After the rollout:

- Seven event types appear in `ledger.events` under `user:<id>`: the six `identity.user.*` types and
  `identity.external.linked`. **All `identity.user.*` payloads except `metadata_updated` carry the target's
  e-mail address**, as the Node.js code intended. They are visible to anyone who can read the ledger.
- `identity.audit.failures` stops counting successful mutations. An alert or panel that treated its old level
  as normal should be re-read: any increase is now a real failure.
- An admin reply waits for a ledger round trip. A ledger that is down only costs a failed call; one that
  accepts and never answers holds the reply until the caller's deadline
  (`2026-12-25-identity-audit-stalled-ledger-parks-handlers-defect.md`).
- Admin changes made before the rollout have no event in the ledger, and none can be reconstructed there.

### Note on (n) — user management

Run the script from a checkout: `uv run scripts/manage-users.py …` with `DATABASE_URL` pointing at the
database (`I/docs/operations.md`). There is no in-container fallback any more.

### Note on (d) — open check before a DigitalOcean environment runs the Go image

The homelab database certificate has a subjectAltName. **The DigitalOcean managed-PostgreSQL certificate was
not inspected.** The check is described in `2026-12-25-ledger-go-port-behavior-differences.md`, note on (g);
it applies to identity in the same way.

## Defects found during the port

| Report | Status at recording |
|---|---|
| `2026-12-25-identity-audit-events-never-delivered-defect.md` | resolved by (u) |
| `2026-12-25-identity-audit-stalled-ledger-parks-handlers-defect.md` | open; became real with (u) |
| `2026-12-25-identity-auth-code-redeemable-after-deactivation-defect.md` | open; preserved |
| `2026-12-25-identity-refresh-oauth-empty-audience-defect.md` | open; preserved |
| `2026-12-25-identity-update-password-revoke-failure-unaudited-defect.md` | open; preserved |
| `2026-12-25-identity-link-owner-raw-text-comparison-defect.md` | open; preserved |
