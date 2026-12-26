# Design: notify-go-port

**Created**: 2026-12-25
**Rounds**: 2 (full; termination: approved)
**Approved by**: session under the operator's autonomy grant (context.md § Standing operator instructions) @ 2026-12-25
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

Internal-only (C-14 "None"): the consumer surface is the unchanged gRPC contract and unchanged outbound
HTTP requests. `N/` = `services/xstockstrat-notify`. Every `D-n` is binding as worded in debate.md.

**Layout (D-1, D-47).** `N/cmd/server`; under `N/internal/`: copies `config/watchcore.go`, `mtls`,
`dbtls`, `telemetry` (recon § Patterns to REUSE) and the packages below. The coverage gate counts all but
`repository`, `service`, `telemetry` and `cmd` (`ci.yml:377`).

| Package | Responsibility | Decisions |
|---|---|---|
| `config` | watcher, `Version`, `Environment`, `ResolveSecret` | D-21, D-23 |
| `jscompat` | trim, UTF-16 length, coercion, JSON text, gRPC status names, millisecond time, header values | D-11, D-12, D-32, D-42, D-43 |
| `urlrule` | WHATWG parse, callback rule, allowlist, malformed-entries limiter | D-13, D-37 |
| `email` | renderer, provider and routing tables | FR-6 |
| `webpush` | RFC 8291 encryption, VAPID, endpoint rule | D-17, D-18, D-20 |
| `outbound` | `Fetch` and `Push` transports, redirects, error classes, backoff | D-10, D-14, D-15, D-19, D-28, D-40 |
| `hub` | stream subscribers, bounded queues, eviction | D-2, D-3, D-4 |
| `delivery` | fanout dispatcher, senders, commsgun secret, both workers and their runner, channels line | D-5, D-9, D-22, D-33–D-36, D-44, D-45 |
| `push` | push dispatcher, admin directory | D-5, D-19, D-42 |
| `repository` | all SQL; returns slices only | D-6, D-7, D-8, D-39 |
| `service` | the nine RPCs, `emitInternalAlert` | D-29–D-31, D-38 |

**Emit path.** Validate → normalise once (D-29, D-4) → insert → broadcast under the hub mutex → admit to
the fanout (gates and dedup only) → start the two side-channel goroutines → return (D-5).

**Streams.** The handler goroutine drains its own queue; an evicted subscriber gets its backlog, then
RESOURCE_EXHAUSTED (D-2). This replaces the grpc-js teardown chain NOTIFY-18 describes.

**Workers.** Only the POST is cancellable; SQL, alerts and fallbacks never are (D-9). The two workers
differ on purpose after a stop (D-34) and in what they log (D-39).

**Security-relevant ports.** The URL rule matches Node 24 on 19,877 probe inputs (recon) and is pinned by
Node-generated vectors; the dialed host is the validated host (D-13); no redirect is followed for webhook,
commsgun or push (D-15, D-19); no URL, recipient, subject or key reaches a log (D-16, D-39); the caller's
identity header gets Node's exact treatment (D-42).

**Server, boot, shutdown** — D-24, D-25, D-41. **Telemetry** — the three instruments at the same
transitions; `stream_error` has no producer (D-3).

**Verification** — D-26, D-27, D-46, D-47. **Cutover** — D-49; one PR; rollback is reverting the PR
(image and compose revert together).

## Memory measurement (D-48, fixed before measuring)

Native binary built with the Dockerfile's flags, `DB_POOL_MAX=1`, real PostgreSQL, telemetry on to a local
OTLP sink, TLS receivers on localhost. `api.sendgrid.com` is redirected by a hosts entry to a local receiver
whose CA is given through `SSL_CERT_FILE`; the run is refused if the name does not resolve to loopback.

| Phase | Load |
|---|---|
| 1 | 60 s idle after boot → idle `VmRSS` |
| 2 | 50 reading streams over 25 users; 5 stalled streams of 5 other users, filtered to category `mem-stall` |
| 3 | 1,000 targeted INFO alerts of 4 KiB per stalled user, category `mem-stall` (INFO is below both channel gates: no Slack or push) |
| 4 | 3 minutes, together: (a) at 0, 60 and 120 s, 500 unique WARNING emits at a fixed 50/s, category `mem-live`, targeted at one user with 5 push subscriptions; Slack never answers (3 s abort), each push answers after 2 s; (b) 60 due webhook rows of 64 KiB, the receiver answers after 9 s; (c) 100 due outbox rows at the text cap on their last attempt, commsgun answers 500 after 2 s, SendGrid fallback answers 202; (d) 8 clients looping `ListAlerts(limit=500)` over 4 KiB rows |
| 5 | the stalled clients resume and drain |
| 6 | 60 s idle |

500 is `portfolio.watchlist.max_symbols_per_list`: one alert per symbol from the analysis live loop
(`live_loop.py:1039`), which emits one at a time — 50/s is an upper bound for it.

- **Measured**: `VmHWM` (decides), idle `VmRSS`, peak goroutines and sockets.
- **Valid run**: no eviction; every reader gets every matching alert; each stalled client gets 1,000; 4
  webhook requests in flight throughout phase 4; every outbox row terminal; no unexpected ERROR line.
- **Decision**: the highest `VmHWM` of three runs at `GOMEMLIMIT=72MiB` against FR-9; above 80 MiB, three
  runs at `96MiB` against 108 MiB. Every run is recorded. A run made invalid by eviction, OOM or timeout
  counts as a failure of its tier; a run made invalid by the harness is repeated at most twice.
- **Container run**: the full scenario once at the chosen limit, in a local image holding the binary and
  the CA roots. It passes with no OOM kill and a valid run; a failure selects the next tier.
- No load element changes after the first measurement.
- **Excluded**: `ListAlerts` over rows near the 4 MiB message cap (its limit is uncapped, so no memory
  limit is safe — reported as a defect); near-4 MiB `context` values (no producer); bursts of 64 KiB
  `FanoutWebhook` calls (one ingest caller, one call per job).

## Log contract

Message text and field names are kept verbatim (FR-10(a) covers the shape). Checked against every log call
in `N/src` on 2026-12-25.

| Message | Level | Fields |
|---|---|---|
| `db-tls: verifying server cert against DATABASE_CA_CERT` (TLS only) | INFO | — |
| `Config snapshot received`, `Database connected`, `Notify gRPC service listening on port <n>` | INFO | — |
| `delivery channels` | INFO | enabled, disabled |
| `Bind failed`; `Fatal:` | ERROR | error |
| `emitAlert failed`; `registerPushSubscription failed` | ERROR | error |
| `Alert emitted` | INFO | alertId, category, severity, delivered |
| `New StreamAlerts subscriber` | INFO | subId, userId, categories |
| `StreamAlerts subscriber disconnected` | INFO | subId |
| `StreamAlerts subscriber evicted` | WARN | reason |
| `fanoutWebhook failed` | ERROR | error, origin |
| `fanout dispatch error` | WARN | alertId, error |
| `fanout channel error` | WARN | alertId, channel, error |
| `VAPID_SUBJECT must be a mailto: or https: URL — Web Push disabled until corrected` | ERROR | subject |
| `Web Push channel enabled` | INFO | — |
| `push dispatch error` | WARN | alertId, channel, error |
| `push admin lookup failed — untargeted push skipped` | ERROR | alertId, channel, code, error |
| `pruned expired push subscription` | INFO | alertId, subscriptionId, status |
| `failed to prune push subscription` | WARN | alertId, subscriptionId, error |
| `push channel error` | WARN | alertId, channel, subscriptionId, error |
| `IDENTITY_ENDPOINT unset — untargeted Web Push disabled` | ERROR | — |
| `commsgun app key resolved` | INFO | found |
| `commsgun app key resolve failed` | WARN | status, failures |
| `webhook.allowed_origins has malformed entries — they match nothing` | WARN | malformed |
| `webhook tick failed`; `commsgun tick failed`; `commsgun incident alert failed` | ERROR | error |
| `webhook attempt failed`; `webhook retry could not be recorded`; `webhook dead-letter alert failed` | ERROR | idempotencyKey, error |
| `webhook delivery dead` | ERROR | eventName, origin, idempotencyKey, attempts, lastError |
| `commsgun app id changed while emails are queued` | WARN | pending |
| `commsgun attempt failed` | ERROR | alertId, outboxId, error (no alertId from a tick's reroute, D-35) |
| `commsgun escalation alert failed`; `commsgun retry could not be recorded`; `commsgun fallback could not be recorded` | ERROR | alertId, outboxId, error |
| `commsgun reroute alert failed` | ERROR | reason, rows, error |
| `commsgun email rerouted` | WARN | alertId, outboxId, reason, fallback |
| `commsgun delivery undelivered` | WARN | alertId, outboxId, attempts, errorClass |

No Go producer (ledger `not-applicable`): `fanout dispatch rejected`, `push dispatch rejected`,
`StreamAlerts eviction teardown failed`.

## Rejected Alternatives

- `R-1` A third-party Go Web Push library — pads to the record size and sets other headers.
- `R-2` `net/url` for callback URLs — not WHATWG; reopens the SSRF differential.
- `R-3` `http.Client` with `CheckRedirect` — adds `Referer`, keeps `Authorization` by domain, quotes URLs in errors.
- `R-4` Emulating legacy `url.parse` for push endpoints — a second URL parser for strings no push service issues.
- `R-5` A `middleware` package with interceptors — one propagated call; the sibling form also sends empty headers.
- `R-6` One dispatcher goroutine with a queue — a hung Slack would delay every later alert.
- `R-7` Side channels from a `stats.Handler` End event — couples delivery to transport internals.
- `R-8` A letter for deleted config rows — D-21 reproduces Node.
- `R-9` Suppressing Go's transport replay — depends on internals; accepted as FR-10(u).
- `R-10` Widening FR-10(m) — withdrawn; D-42 reproduces Node.
- `R-11` pgx's own connection error text — can name the database user and host.
- `R-12` Two separate memory scenarios — understates the combined peak.

## Open Risks

- [ ] Hung-Slack bursts hold about 150 TLS connections and may select `128m` — decided by the measurement step.
- [ ] The dev sandbox cannot build the unmodified Dockerfile; its first build is the post-merge
      `Deploy dev` run — watched at the live-check step.
- [ ] A real push service and the tailnet commsgun hub are reachable only after deployment — live-check step.
- [ ] Feature 393 and the identity, ingest and config ports edit the same shared files — D-49 re-verification
      after every merge of `main-dev`.

## Constitution Rules Touched

- `C-01`/`F-04` — honored: claims cite recon or code; runtime claims were probed on Node 24 or Go 1.27.5.
- `C-03` — honored: the identity call forwards the trio (D-42); internal alerts have none to forward (D-38).
- `C-05`/`F-07` — honored: no key added; the 20 readers keep their read moments (D-23).
- `C-08`/`P-06` — honored: each code step pairs with tests; uncounted packages map to named tests (D-47).
- `C-10` — honored: every language-coupled surface in recon § Dependencies is in the cutover or docs step (D-49).
- `C-13` — honored: D-47. `C-14` — internal-only. `C-15` — AC-1..AC-21 each map to a test or a recorded check.
- `C-16` — see below. `C-18` — honored: R-4, R-5 and R-6 record the trade-offs.
- `P-04` — gates approved by the session under the recorded grant.
- `F-01` — honored: no migration edited. `F-05` — honored: every step passes its own verification.
- `F-06` — honored: the direct pool stays at 1. `F-08` — honored: registry edits sit in the step that needs them.

## Business Rules Touched (C-16)

Sign-off for every CHANGE: the operator's confirmation recorded in context.md § Standing operator
instructions (changes that follow necessarily from replacing the Node runtime).

- PRESERVE — all 94 scenarios of the ten notify suites, and the UI and platform rows recon lists.
- EXTEND `@AC-6,7,21 @279`, `@AC-15 @337`, `@AC-17 @304` (`platform.feature`) — notify joins the Go outlines.
- CHANGE `@AC-2,3 @175` (`platform.feature`) — notify leaves the Node leaf lists.
- CHANGE `@AC-1 @324` (`platform.feature`) — the coverage example moves to a service that is still Node.
- CHANGE `@AC-5,13 @337` (`platform.feature`, notify rows) — the Go telemetry seam replaces the Node one.
