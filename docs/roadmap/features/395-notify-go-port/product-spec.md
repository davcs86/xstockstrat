# Product Spec: notify-go-port

**Created**: 2026-12-25

---

## Problem Statement

The homelab stack runs twelve containers inside a CI-enforced 3072 MiB budget on a 4 GiB VM
(`deploy/homelab/compose.yml`). `xstockstrat-notify` holds a 160 MiB limit and idles at ~77 MiB
resident (measured, telemetry on), against ~27–30 MiB for the Go services. It uses nothing that
needs Node.js, so that footprint is runtime overhead.

## User Story

As the platform operator, I want `xstockstrat-notify` reimplemented in Go with behavior identical to
the Node.js implementation, so that its memory footprint and homelab memory limit drop without any
caller, receiver, operator runbook or stored row changing.

## Functional Requirements

FR-1. The Go service serves the unchanged `xstockstrat.notify.v1.NotifyService` contract on gRPC
port 50059 — `EmitAlert`, `StreamAlerts`, `AcknowledgeAlert`, `ListAlerts`, `MarkAlertRead`,
`GetAlert`, `RegisterPushSubscription`, `UnregisterPushSubscription`, `FanoutWebhook` — with the
same status codes, messages, defaults and field population as the Node service, including its
recorded quirks: `ListAlerts` ignores `categories` and `page_token`, never sets `next_page_token`,
omits `context`, and reads `limit <= 0` as 50 with no upper cap; `AcknowledgeAlert` and `GetAlert`
answer one identical NOT_FOUND `alert not found` for a missing, not-visible or malformed id;
`MarkAlertRead` with a malformed id answers INTERNAL with the database's message.

FR-2. `EmitAlert` and `StreamAlerts` keep their semantics. `EmitAlert` rejects a title or body that
is empty after ECMAScript `trim()` with INVALID_ARGUMENT `title and body are required`; stores one
`notify.alerts` row with a server-assigned UUIDv4, a millisecond-precision `created_at`, the
severity as its integer (an enum value outside 0–4 stored and streamed as `-1`), `context` as the
JSON text Node writes (keys named `__proto__` dropped at every depth), empty `target_user_id` /
`correlation_id` as NULL; delivers the alert to every matching open stream before it answers; and
runs the side channels only after it has answered, so no side-channel failure changes the RPC
result. `StreamAlerts` requires `x-user-id` (INVALID_ARGUMENT `x-user-id header required`, no
subscriber registered), matches by target user, `categories` and `severities`, and ends a subscriber
that has 1024 alerts queued with RESOURCE_EXHAUSTED `slow consumer evicted`; a slow subscriber never
delays another subscriber or the emitting call.

FR-3. Read-side ownership is unchanged: `ListAlerts`, `GetAlert`, `AcknowledgeAlert`,
`StreamAlerts` and `RegisterPushSubscription` take the owner only from `x-user-id`
(INVALID_ARGUMENT when absent); visibility is "targeted at the caller or untargeted";
`MarkAlertRead` is idempotent and keeps the first `read_at`; timestamps read from the database are
returned truncated to the millisecond.

FR-4. Web Push is wire-compatible with the `web-push` 3.6.7 library as notify uses it: payload
`{"title","body","icon":"/icon-192.png","tag","url":"/accounts/notifications/<alert_id>"}`
encrypted with `aes128gcm` (RFC 8291, record size 4096, no padding beyond the delimiter), VAPID
`Authorization: vapid t=<ES256 JWT {aud: endpoint scheme and host, exp: now + 12 h, sub}>, k=<public key>`,
headers `TTL: 3600`, `Urgency: normal`, `Content-Encoding: aes128gcm`,
`Content-Type: application/octet-stream`; a 10 s socket-inactivity timeout; any non-2xx is a
failure; 404 and 410 delete the subscription by endpoint. Gating (`push.min_severity`, read per
dispatch), the audience (the target user's subscriptions, or for an untargeted alert the
subscriptions of the admins returned by a live, uncached, single-flight identity
`ListAdminUserIds` with a 2 s deadline and the forwarded header trio; a failed lookup skips the
push), the once-per-60 s lookup ERROR, the boot rules (all three VAPID values needed; a subject
that is not `mailto:`/`https:` disables push with one ERROR; malformed keys stop the boot) and the
subscription RPCs are unchanged.

FR-5. Outbound webhooks are unchanged. `FanoutWebhook` is authorized only by the mTLS peer DNS SAN
`xstockstrat-ingest` (PERMISSION_DENIED otherwise) and checks, in order: the URL rule, `validate_only`
(stores nothing), names (non-empty, ≤ 256 UTF-16 code units), payload (≤ 65536 bytes of its JSON
text), then `INSERT … ON CONFLICT (idempotency_key) DO NOTHING` (INTERNAL
`webhook delivery could not be stored` on failure). The URL rule gives, for every input string,
the same verdict, reason class, canonical origin and normalized request URL as the Node
implementation's WHATWG `URL` parser (https only, ≤ 2048 UTF-16 code units, no whitespace or
control characters, no userinfo, no trailing-dot host, host:port exactly equal to an entry of
`webhook.allowed_origins`), and runs on accept and before every attempt. The worker (5 s tick, at
most 4 in flight, no overlapping ticks, no database connection held across a request) POSTs the
body `{"event_name","payload":{"source_service","environment","occurred_at","data"}}` byte for
byte as Node serializes it, with `Content-Type: application/json` and `Idempotency-Key`, never
follows a redirect, classifies 2xx / 408, 429, 5xx, timeout, network error / anything else as
delivered / retry / dead, backs off `min(base·2^(n−1), max)` without jitter, writes every state
change with the `state = 'pending'` guard and raises exactly one dead-letter alert per dead row.

FR-6. External fan-out is unchanged: the severity and conviction gates (`Number()` coercion of
`context.conviction`), the content-hash dedup window, the Slack message text and JSON body, the
SendGrid v3 request, the email renderer (subject ≤ 998 code points without CR/LF; text cut to the
JSON-escaped byte budget), the provider routing table (`auto` / `commsgun` / `sendgrid`), and the
commsgun outbox worker: one row per alert, body exactly `{"channel":"email","to":[…],"subject","text"}`
with `X-Commsgun-App`, `Authorization: Bearer` and `Idempotency-Key: alert:<uuid>`, a retry
byte-identical to the first attempt (also for rows queued by the Node service before the cutover),
`Retry-After` honoured up to the maximum backoff, the same retry/permanent status classes, the
terminal UPDATE deciding outcome and fallback before any alert or SendGrid send, the escalation
sweep, the drain alerts, the two standing-incident alerts (repeat every 24 h), the reserved
`commsgun` category never emailed, and the app key resolved through config `GetSecret`
(`x-internal-caller: notify`, 2 s deadline) at boot and when the snapshot version changes. Every
config key is read at the same moment as today (per dispatch, per tick or per attempt).

FR-7. Boot and platform contracts are unchanged: the boot order DB-TLS resolution → config snapshot
for namespace `notify` (90 s) → database check → dispatchers → bind → workers start after the bind;
fail-closed mTLS from `MTLS_CERT`/`MTLS_KEY`/`MTLS_CA_CERT`; the fail-closed DB TLS rules; direct
database route with `DB_POOL_MAX` default 1; OTel off unless `OTEL_ENABLED=true` and never fatal;
the `notify.delivery`, `notify.stream.evictions` and `notify.stream.subscribers` instruments with
the same attribute keys and values at the same transitions; the load-bearing log lines keep their
message text and field names. The container exposes readiness through an exec-form healthcheck
(`/app/service healthcheck`, gRPC health over mTLS) in every compose file and accepts the 30 s
keepalive pings existing clients send without a stream.

FR-8. Every artifact outside the service that is coupled to its language is updated in the same
change so all CI gates stay green: CI job matrix (Go lint/test/coverage and a Go `notify-db-test`),
`go.work`, the pnpm workspace lockfile, `docker-compose.yml`, `deploy/homelab/compose.yml` +
`render-assert.jq`, `.do/app.yaml`, `.do/app.dev.yaml`, `scripts/check-watcher-copies.py`,
`scripts/config-wiring.json`, `packages/otel/produced-signals.tsv`, `scripts/bootstrap.py`, the UI
`dbTlsPlatformGuard` test, `.jscpd.json`, `scripts/migration-assertions/` comments that cite the
TypeScript workers, and the docs that describe notify as Node.js.

FR-9. The homelab memory limit for notify drops from 160 MiB to the value a recorded load
measurement selects by a pass line fixed in design before measuring: `mem_limit: 96m` with
`GOMEMLIMIT: 72MiB`, otherwise `128m` with `96MiB`. The selected literal pair is written here and
into AC-17 once measured, is asserted by `render-assert.jq`, and the stack total still holds.

FR-10. Deliberate differences are closed and enumerated; anything else that differs from Node is a
defect of this feature. (m), (n) and (o) are choices made by the session under the operator's gate
delegation; the others follow from the runtime. The set:
  (a) **Log line shape** is slog JSON (`time`,`level`,`msg`) like the other Go services, not winston
  JSON (`timestamp`,`level`,`message`,`service`); message text and field names are kept.
  (b) **Database error text** in INTERNAL messages and logs: server-raised errors use the server's
  primary message (same text as Node); client-side encode failures and connection-level errors are
  worded by pgx. Codes are unchanged.
  (c) **Invalid UTF-8 in a string field** is rejected by the gRPC runtime.
  (d) **A database server certificate without a subjectAltName** is rejected (Go ignores the CN).
  (e) **The gRPC health service** is served (additive; used by the exec healthcheck).
  (f) **An idle database connection error** is recovered in-process instead of ending the process.
  (g) **Server keepalive** (30 s ping, 10 s timeout) closes connections to peers that vanished.
  (h) **`DB_POOL_MAX` empty, `0` or not a plain positive integer** yields 1.
  (i) **Config `client_id`** is `go-notify-<pid>` instead of `node-notify-<pid>`.
  (j) **The idle pooled connection stays open** instead of closing after ~10 s idle.
  (k) **Runtime metrics and SDK resource attributes** are Go's; registered signal names are unchanged.
  (l) **Status text of streams cut at the shutdown deadline** is the Go runtime's.
  (m) **An `x-user-id` header with a leading or trailing space** is used as sent; the Node runtime
  drops it (INVALID_ARGUMENT).
  (n) **Default request headers of the fetch-based outbound calls** (webhook, commsgun, Slack,
  SendGrid) are Go's: `User-Agent: Go-http-client/1.1` and `Accept-Encoding: gzip` instead of
  `user-agent: node`, `accept: */*`, `accept-language: *`, `sec-fetch-mode: cors`,
  `accept-encoding: gzip, deflate`. Method, URL, the headers the service sets, and the body bytes
  are identical; HTTP/1.1 is kept; `HTTP(S)_PROXY` stays ignored.
  (o) **A push subscription endpoint that is not a well-formed absolute URL** fails its send (WARN,
  outcome `error`); Node's legacy `url.parse` repairs some such strings before connecting.
  (p) **Network error classes** stored in `last_error` and alert text are mapped from Go errors to
  the Node strings (`network: ECONNREFUSED`, `ECONNRESET`, `ENOTFOUND`, `EAI_AGAIN`, `ETIMEDOUT`,
  `EHOSTUNREACH`, `ENETUNREACH`, `EPIPE`, `UND_ERR_SOCKET`, the certificate classes design lists);
  an error with no mapping reads `network: error`. Free-text client error messages in WARN logs
  are worded by Go.
  (q) **Connection establishment** (DNS resolver, address-family order, TLS library and trust
  store) is the Go runtime's; the trust anchors are the image's system roots.
  (r) **`DATABASE_URL` lexical edges at boot**: `;` or a malformed `%` escape in the query and an
  upper-case scheme are rejected; a multi-host URL with ports is accepted (fully verified).
  (s) **Concurrent emits** are handled in parallel: the relative order in which two concurrent
  `EmitAlert` calls reach one stream may differ; each call still delivers before it answers.
  (t) **The stream queue bound** counts alerts not yet handed to the gRPC transport for that
  subscriber; Node counts alerts in the stream's write buffer. The threshold stays 1024.
Each caller-visible item is reported as a behavior note under `docs/reports/`; no existing bug is
fixed.

FR-11. Parity is evidenced before the Node sources are deleted: golden transcripts recorded from
the running Node service for all nine RPCs and replayed against the Go service on a real database;
vector files generated by running the Node code for the URL rule, JSON text, coercions, email
rendering, timestamps and the Web Push encoding; captured request bytes for each outbound channel;
and a ported-case ledger giving each Node test case a disposition (`ported`,
`changed:<letter>`, `not-applicable:<reason>`).

## Out of Scope

- Any proto, schema, migration or config-key change.
- Fixing known notify defects (`ListAlerts` pagination and filter gaps, unbounded `limit`,
  last-writer-wins acknowledgement, single-instance in-flight claims, the unvalidated push
  endpoint) beyond what the Go runtime makes unavoidable (FR-10); they are reported, not fixed.
- Extracting shared Go packages (mTLS, config watcher, telemetry, DB TLS) out of the per-service copies.
- The other services (separate features: ledger 393, identity, config, ingest).
- Resizing the homelab VM.

## Affected Services

Exact service names from CLAUDE.md Service Registry:
- `xstockstrat-notify` — reimplemented in Go.
- `xstockstrat-ui` — test-only: `src/lib/server/dbTlsPlatformGuard.test.ts` enumerates the Node
  `dbTls.ts` copies and must stop expecting notify's.

## Consumer Surface(s)

- [ ] **UI** — none.
- [ ] **Agent** — none.
- [x] **None** — internal/platform-only. Notify is consumed by backend services, the agent and the
  UI BFF over the unchanged gRPC contract, and by external receivers over unchanged HTTP requests;
  a successful port is one no consumer can observe.

## Proto Contract Changes

- [x] No proto changes required

## Config Key Changes

- [x] No new config keys

The existing keys are unchanged (namespace `notify`, stored key namespace-relative, C-05). Seed
migrations are in `services/xstockstrat-config/migrations/`; the Go reader `path:symbol` of each is
fixed in design, with the same read moment as today:

| Stored key | Type | Code default | Read moment today |
|---|---|---|---|
| `fanout.min_severity` | int | `2` (clamped 0–4) | per dispatch |
| `fanout.min_confidence_threshold` | float | `0.7` | per dispatch |
| `fanout.dedup_window_seconds` | int | `300` | per dispatch |
| `fanout.sendgrid_from_email`, `fanout.sendgrid_to_email` | string | `''` | per SendGrid decision |
| `fanout.email_provider` | string | `auto` | per dispatch and per worker tick |
| `push.min_severity` | int | `2` (clamped 0–4) | per dispatch |
| `webhook.allowed_origins` | string | `''` | per accept and per attempt |
| `webhook.max_attempts`, `webhook.backoff_base_seconds`, `webhook.backoff_max_seconds` | int | `8`, `30`, `3600` (≤ 0 → default) | per retry decision |
| `webhook.request_timeout_seconds` | int | `10` (≤ 0 → default, clamped 1–60) | per attempt |
| `commsgun.enqueue_url`, `commsgun.app_id`, `commsgun.to_email` | string | `''` | per dispatch, per tick and per attempt |
| `commsgun.max_attempts`, `commsgun.backoff_base_seconds`, `commsgun.backoff_max_seconds` | int | `8`, `30`, `3600` (≤ 0 → default) | per retry decision |
| `commsgun.request_timeout_seconds` | int | `10` (≤ 0 → default, clamped 1–60) | per attempt |
| `commsgun.app_key` | string (secret) | — | `GetSecret` at boot and on a snapshot version change |

`scripts/config-wiring.json` holds per-file receiver entries for notify's TypeScript readers; they
move to the Go files in the step that adds each read. `scripts/config-heal/catalog.tsv` and applied
config migrations cite the TypeScript reader paths and stay as they are (F-01).

## Database Changes

- [x] No schema changes

## Feature Workflow Notes

Branch to create: `claude/notify-go-port-n7k2` (session branch, based on `main-dev`, PR into
`main-dev`; used instead of `feature/notify-go-port` under the program's branch convention).
Approval gates required (per docs/runbooks/feature-workflow.md):
- [x] 1 service owner approval (no proto or config change; language change of one service)
- [ ] 2 service owners + platform lead (breaking proto change)
- [ ] DBA review + service owner (schema migration)

## Acceptance Criteria

See `acceptance.feature` (scenarios `@AC-*`) — the single source of acceptance truth (Constitution
**C-15**). Each `FR-N` above is covered by ≥1 tagged scenario there.

## Open Questions

- [x] Known trap (`docs/roadmap/ledger/fails.md` 2026-08-19, 020-notify-external-fanout): gating on
  an alert `context` key no producer writes. Not re-decided here: the gates are ported as they are
  (`conviction` only when present and numeric).
- [x] Known trap (`fails.md`, feature 229): an outbound gRPC call without a deadline. The two
  outbound calls keep their 2 s deadlines (FR-4, FR-6).
- [x] WHATWG URL parsing in Go — decided: FR-5 requires verdict-for-verdict equality with Node,
  proven by Node-generated vectors; a divergence is a security defect of the port, never an FR-10
  letter. The parser choice (library or in-tree) is a design decision.
- [x] Web Push implementation — decided: FR-4 fixes the wire format; library or in-tree is a
  design decision, verified against the Node library's output where it is deterministic.
- [x] Default outbound request headers — decided: FR-10(n).
- [x] Source of shared Go files — decided: byte-identical per-service copies, as in feature 393
  (a shared module was rejected in feature 347).
