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
severity as its integer (an enum value outside 0–4 stored, streamed and read back as `-1`), `context` as the
JSON text Node writes (keys named `__proto__` dropped at every depth), empty `target_user_id` /
`correlation_id` as NULL; delivers the alert to every matching open stream before it answers; and
runs the side channels only after it has answered, so no side-channel failure changes the RPC
result. `StreamAlerts` requires `x-user-id` (INVALID_ARGUMENT `x-user-id header required`, no
subscriber registered), matches by target user, `categories` and `severities` (an enum value outside
0–4 in the filter is treated as `-1`, like the alert's, so any unknown filter value matches any
unknown alert severity), and ends a subscriber that has 1024 alerts queued when another matching
alert arrives — after delivering the queued ones — with RESOURCE_EXHAUSTED `slow consumer evicted`; a slow subscriber never
delays another subscriber or the emitting call.

FR-3. Read-side ownership is unchanged: `ListAlerts`, `GetAlert`, `AcknowledgeAlert`,
`StreamAlerts` and `RegisterPushSubscription` take the owner only from `x-user-id`
(INVALID_ARGUMENT when absent; a value with a leading or trailing space or a character outside
printable ASCII counts as absent, and repeated values are joined with `, `, as the Node runtime does); visibility is "targeted at the caller or untargeted";
`MarkAlertRead` is header-only over gRPC as well (its request message has no user field, so the
Node body fallback is unreachable on the wire and is not ported), is idempotent and keeps the first
`read_at`; timestamps read from the database are
returned truncated to the millisecond.

FR-4. Web Push is wire-compatible with the `web-push` 3.6.7 library as notify uses it: payload
`{"title","body","icon":"/icon-192.png","tag","url":"/accounts/notifications/<alert_id>"}` (`tag`
is the category, or `xstockstrat` when the category is empty) encrypted with `aes128gcm` (RFC 8291, record size 4096, no padding beyond the delimiter), VAPID
`Authorization: vapid t=<ES256 JWT {aud: endpoint scheme and host, exp: now + 12 h, sub}>, k=<public key>`,
headers `TTL: 3600`, `Urgency: normal`, `Content-Encoding: aes128gcm`,
`Content-Type: application/octet-stream`, and no `User-Agent` or `Accept-Encoding` header; a 10 s
socket-inactivity timeout; redirects are not followed; any non-2xx is a failure; 404 and 410 delete the subscription by endpoint. Gating (`push.min_severity`, read per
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
implementation's WHATWG `URL` parser (https only, ≤ 2048 UTF-16 code units, no code unit ≤ U+0020 and
no U+007F — other Unicode spaces and controls are left to the parser —, no userinfo, no trailing-dot host, host:port exactly equal to an entry of
`webhook.allowed_origins`), and runs on accept and before every attempt. The worker (5 s tick, at
most 4 in flight, no overlapping ticks, no database connection held across a request) POSTs the
body `{"event_name","payload":{"source_service","environment","occurred_at","data"}}` byte for
byte as Node serializes it, with `Content-Type: application/json` and `Idempotency-Key`, never
follows a redirect, gives up connecting (TCP and TLS) after 10 s like Node's `fetch` even when the
request timeout is longer (the commsgun, Slack and SendGrid requests likewise), classifies 2xx / 408, 429, 5xx, timeout, network error / anything else as
delivered / retry / dead, backs off `min(base·2^(n−1), max)` without jitter, writes every state
change with the `state = 'pending'` guard and raises exactly one dead-letter alert per dead row.

FR-6. External fan-out is unchanged: the severity and conviction gates (`Number()` coercion of
`context.conviction`), the content-hash dedup window, the Slack message text and JSON body, the
SendGrid v3 request, the fixed 3 s timeout of the Slack and SendGrid requests (redirects followed,
at most 20), the email renderer (subject ≤ 998 code points without CR/LF; text cut to the
JSON-escaped byte budget), the provider routing table (`auto` / `commsgun` / `sendgrid`), and the
commsgun outbox worker: one row per alert, body exactly `{"channel":"email","to":[…],"subject","text"}`
with `X-Commsgun-App`, `Authorization: Bearer` and `Idempotency-Key: alert:<uuid>`, a retry
byte-identical to the first attempt (also for rows queued by the Node service before the cutover),
`Retry-After` honoured up to the maximum backoff, the same retry/permanent status classes, the
terminal UPDATE deciding outcome and fallback before any alert or SendGrid send, the escalation
sweep, the drain alerts, the two standing-incident alerts (repeat every 24 h), the reserved
`commsgun` category never emailed, and the app key resolved through config `GetSecret`
(`x-internal-caller: notify`, 2 s deadline) at boot, on a snapshot update whose version differs
from the last resolved one, on any snapshot update after a failed resolve, and once more when an
update arrived while a resolve was running. Every
config key is read at the same moment as today (per dispatch, per tick or per attempt).

FR-7. Boot and platform contracts are unchanged: the boot order DB-TLS resolution → config snapshot
for namespace `notify` (90 s) → database check → dispatchers → bind → workers start after the bind;
fail-closed mTLS from `MTLS_CERT`/`MTLS_KEY`/`MTLS_CA_CERT`; the fail-closed DB TLS rules; direct
database route with `DB_POOL_MAX` default 1; OTel off unless `OTEL_ENABLED=true` and never fatal;
the `notify.delivery`, `notify.stream.evictions` and `notify.stream.subscribers` instruments with
the same attribute keys and values at the same transitions, plus the platform's
`rpc.server.duration` histogram and `host.provider` label as the other Go services emit them; the
load-bearing log lines keep their message text and field names. On SIGTERM/SIGINT the workers stop
ticking, in-flight webhook and commsgun requests are aborted with their rows left `pending` and the
attempt not counted, a commsgun terminal step already under way completes before the pool closes,
and open streams are cut after 5 s. The container exposes readiness through an exec-form healthcheck
(`/app/service healthcheck`, gRPC health over mTLS) in every compose file and accepts the 30 s
keepalive pings existing clients send without a stream.

FR-8. Every artifact outside the service that is coupled to its language is updated in the same
change so all CI gates stay green: CI job matrix (Go lint/test/coverage and a Go `notify-db-test`),
`go.work`, the pnpm workspace lockfile, `docker-compose.yml`, `deploy/homelab/compose.yml` +
`render-assert.jq`, `.do/app.yaml`, `.do/app.dev.yaml`, `scripts/check-watcher-copies.py`,
`scripts/config-wiring.json`, `packages/otel/produced-signals.tsv`, `scripts/bootstrap.py`, the UI
`dbTlsPlatformGuard` test, `.jscpd.json`, `xstockstrat.code-workspace`, `.gitleaks.toml` (paths of
deleted test files), `scripts/migration-assertions/` comments that cite the TypeScript workers, and
the docs that describe notify as Node.js (including NOTIFY-7's body-fallback wording).

FR-9. The homelab memory limit for notify drops from 160 MiB to the value a recorded load
measurement selects by a pass line fixed before measuring: `mem_limit: 96m` with
`GOMEMLIMIT: 72MiB` when the native process's peak resident size (VmHWM) under the worst-case load
scenario stays ≤ 80 MiB, otherwise `128m` with `96MiB` when it stays ≤ 108 MiB (the thresholds of
feature 393 D-18). The load scenario is fixed in `design.md` before any measurement and the choice
is confirmed once in a container at the chosen limit. A failed container run selects
the next tier. A peak above 108 MiB keeps `160m` (with
`GOMEMLIMIT: 128MiB`), is recorded as a finding and reported to the program before the cutover. The selected literal pair is written here and
into AC-17 once measured, is asserted by `render-assert.jq`, and the stack total still holds.
Selected: `mem_limit: 160m` with `GOMEMLIMIT: 128MiB` (measured peaks 109.4 MiB at 72 MiB and 112.0 MiB at 96 MiB; context.md, step 25).

FR-10. Deliberate differences are closed and enumerated; anything else that differs from Node is a
defect of this feature. (n) and (o) are choices made by the session under the operator's gate
delegation; the others follow from the runtime. The set:
  (a) **Log line shape** is slog JSON (`time`,`level`,`msg`) like the other Go services, not winston
  JSON (`timestamp`,`level`,`message`,`service`); message text and field names are kept. Lines of the
  shared Go cores (config watcher, telemetry) keep the Go siblings' form (`config.read_key` with
  `ns` and `key` as attributes instead of inside the message). `LOG_LEVEL` is not read.
  (b) **Database error text** in INTERNAL messages and logs: server-raised errors use the server's
  primary message (same text as Node); client-side encode failures and connection-level errors read
  `database unavailable` (pgx's own text can name the database user and host). Codes are unchanged. At boot an
  untrusted server certificate is still named in the log (`@AC-2 @feature-266`).
  (c) **Invalid UTF-8 in a string field** is rejected by the gRPC runtime, and statuses the gRPC
  runtime itself raises (oversize message, unimplemented method) are worded by Go.
  (d) **A database server certificate without a subjectAltName** is rejected (Go ignores the CN).
  (e) **The gRPC health service** is served (additive; used by the exec healthcheck).
  (f) **An idle database connection error** is recovered in-process instead of ending the process.
  (g) **Server keepalive** (30 s ping, 10 s timeout) closes connections to peers that vanished.
  (h) **`DB_POOL_MAX` empty, `0` or not a plain positive integer** yields 1.
  (i) **Config `client_id`** is `go-notify-<pid>` instead of `node-notify-<pid>`.
  (j) **The idle pooled connection stays open** instead of closing after ~10 s idle.
  (k) **Runtime metrics and SDK resource attributes** are Go's; registered signal names are unchanged.
  (l) **Shutdown edges**: the status text of streams cut at the deadline is the Go runtime's, and a
  SIGTERM during the boot wait ends the process at once (Node, as PID 1 with no handler yet, ignored it).
  The wait for a worker's step already past its first write is bounded (5 s, then 0.5 s to close); Node
  waited without a limit. A step that is slower than that loses its SendGrid fallback; its alert is re-raised.
  (m) _Withdrawn in design round 2: the Node treatment of malformed `x-user-id` values is reproduced (FR-3)._
  (n) **Default request headers of the fetch-based outbound calls** (webhook, commsgun, Slack,
  SendGrid) are Go's: `User-Agent: Go-http-client/1.1` and `Accept-Encoding: gzip` instead of
  `user-agent: node`, `accept: */*`, `accept-language: *`, `sec-fetch-mode: cors`,
  `accept-encoding: gzip, deflate`, and no `connection: keep-alive` header is sent on any outbound
  request (connections stay persistent). A request whose path starts with `//` is sent with an
  absolute-form request target (`https://host//…`) instead of the origin-form. Method, URL, the headers the service sets, and the body bytes
  are identical; HTTP/1.1 is kept; `HTTP(S)_PROXY` stays ignored.
  (o) **A push subscription endpoint that is not a normalized absolute `https` URL** — one that
  does not parse, has another scheme, differs from its own WHATWG serialization (upper-case host,
  explicit `:443`, userinfo, dot segments, …) or holds a character Node's legacy `url.parse` would
  escape — fails its send (WARN, outcome `error`, row kept). Node's legacy parser repairs such
  strings and connects with TLS whatever the scheme.
  (p) **Network error classes** stored in `last_error` and alert text are mapped from Go errors to
  the Node strings (`network: ECONNREFUSED`, `ECONNRESET`, `ENOTFOUND`, `EAI_AGAIN`, `ETIMEDOUT`,
  `EHOSTUNREACH`, `ENETUNREACH`, `EPIPE`, `UND_ERR_SOCKET` for a connection closed before the
  response, `UND_ERR_CONNECT_TIMEOUT` for the 10 s connect limit FR-5 keeps, `CERT_HAS_EXPIRED`, `ERR_TLS_CERT_ALTNAME_INVALID`); any other error, including the
  other certificate-verification failures, reads `network: error`. The same classes, `timeout`, `HTTP <n>` or a fixed
  phrase replace free-text client error messages in logs.
  (q) **Connection establishment and reuse** (DNS resolver, address-family order, TLS library and
  trust store, keep-alive pool timing) is the Go runtime's; the trust anchors are the image's
  system roots.
  (r) **`DATABASE_URL` lexical edges at boot**: `;` or a malformed `%` escape in the query and an
  upper-case scheme are rejected; a multi-host URL with ports is accepted (fully verified).
  (s) **Concurrent emits** are handled in parallel: the relative order in which two concurrent
  `EmitAlert` calls reach one stream may differ; each call still delivers before it answers.
  (t) **The stream queue bound** counts alerts not yet handed to the gRPC transport for that
  subscriber; Node counts alerts in the stream's write buffer. The threshold stays 1024.
  (u) **A request written to a kept-alive connection the peer had already closed** may be re-sent
  once by the Go transport on a fresh connection instead of counting a failed attempt (webhook and
  commsgun requests carry an `Idempotency-Key`).
  (v) **A push response cut off in the middle of its body** ends that send as `error` and the next
  subscription is sent; in Node the send never settles and the rest of that dispatch hangs.
  (w) **International host names** (DEV-6): about 800 of 6.7 million generated non-ASCII host spellings
  get another verdict than in Node 24, in both directions (e.g. Go accepts `aℵb.com`, refuses `a؝b.com`).
  Every host written in ASCII, `xn--` forms included, gets the same verdict, so no other host is reachable.
((u), the absolute-form sentence of (n) and the wording of (o) were added in design round 1; (v), the
withdrawal of (m) and the wording of (a), (b), (c), (l), (p) in round 2.)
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
migrations are in `services/xstockstrat-config/migrations/`:

| Stored key | Type | Code default | Seed migration | Reader today (`src/`) | Read moment / live mechanism |
|---|---|---|---|---|---|
| `fanout.min_severity` | int | `2` (clamped 0–4) | config `018` | `fanout/fanout.ts:dispatch` | per dispatch, from the watcher |
| `fanout.min_confidence_threshold` | float | `0.7` | config `018` | `fanout/fanout.ts:dispatch` | per dispatch, from the watcher |
| `fanout.dedup_window_seconds` | int | `300` | config `018` | `fanout/fanout.ts:dispatch` | per dispatch, from the watcher |
| `fanout.sendgrid_from_email` | string | `''` | config `018` | `fanout/sendgridSender.ts:target` | per SendGrid decision, from the watcher |
| `fanout.sendgrid_to_email` | string | `''` | config `018` | `fanout/sendgridSender.ts:target` | per SendGrid decision, from the watcher |
| `fanout.email_provider` | string | `auto` | config `049` | `fanout/emailProvider.ts:emailMode` | per dispatch and per worker tick, from the watcher |
| `push.min_severity` | int | `2` (clamped 0–4) | config `021` | `fanout/webPush.ts:dispatch` | per dispatch, from the watcher |
| `webhook.allowed_origins` | string | `''` | config `048` | `fanout/webhookUrlRule.ts:checkCallbackUrlAgainstConfig` | per accept and per attempt, from the watcher |
| `webhook.max_attempts` | int | `8` (≤ 0 → default) | config `048` | `fanout/webhookWorker.ts:maxAttempts` | per retry decision, from the watcher |
| `webhook.backoff_base_seconds` | int | `30` (≤ 0 → default) | config `048` | `fanout/webhookWorker.ts:backoffBaseSeconds` | per retry decision, from the watcher |
| `webhook.backoff_max_seconds` | int | `3600` (≤ 0 → default) | config `048` | `fanout/webhookWorker.ts:backoffMaxSeconds` | per retry decision, from the watcher |
| `webhook.request_timeout_seconds` | int | `10` (≤ 0 → default, clamped 1–60) | config `048` | `fanout/webhookWorker.ts:requestTimeoutMs` | per attempt, from the watcher |
| `commsgun.enqueue_url` | string | `''` | config `049` | `fanout/emailProvider.ts:commsgunSettings` | per dispatch, per tick and per attempt, from the watcher |
| `commsgun.app_id` | string | `''` | config `049` | `fanout/emailProvider.ts:commsgunSettings` | per dispatch, per tick and per attempt, from the watcher |
| `commsgun.to_email` | string | `''` | config `049` | `fanout/emailProvider.ts:commsgunSettings` | per dispatch and per tick, from the watcher |
| `commsgun.max_attempts` | int | `8` (≤ 0 → default) | config `049` | `fanout/commsgunWorker.ts:maxAttempts` | per retry decision, from the watcher |
| `commsgun.backoff_base_seconds` | int | `30` (≤ 0 → default) | config `049` | `fanout/commsgunWorker.ts:backoffBaseSeconds` | per retry decision, from the watcher |
| `commsgun.backoff_max_seconds` | int | `3600` (≤ 0 → default) | config `049` | `fanout/commsgunWorker.ts:backoffMaxSeconds` | per retry decision, from the watcher |
| `commsgun.request_timeout_seconds` | int | `10` (≤ 0 → default, clamped 1–60) | config `049` | `fanout/commsgunClient.ts:requestTimeoutMs` | per attempt, from the watcher |
| `commsgun.app_key` | string (secret) | — (unset = not ready) | config `049` (row without a value) | `services/commsgunSecret.ts:resolveCommsgunAppKey` | `GetSecret`, at the moments FR-6 lists; never in the snapshot |

The Go readers keep the same per-use read (PLAT-6, NOTIFY-3); their `path:symbol` is fixed in design.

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
