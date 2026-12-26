# Recon: notify-go-port

**Created**: 2026-12-25
**From**: product-spec.md
**Tree**: `claude/notify-go-port-n7k2@0ec19fd` (parent `origin/main-dev@0db7a79`; only this feature's docs differ)
**Affected services**: `xstockstrat-notify` (reimplemented), `xstockstrat-ui` (one guard test)

`N/` = `services/xstockstrat-notify`. `P/` = `services/xstockstrat-portfolio`. `L@393` = the Go ledger
on `origin/claude/friendly-newton-lgk1l3` (feature 393, PR #1718, open at recon time).

---

## Objective

Reimplement `xstockstrat-notify` in Go in place — same port, proto, schema, config keys, HTTP wire
formats — with behavior identical to the Node service apart from the closed list FR-10, so its idle
resident memory (~77 MiB) and homelab limit (160 MiB) drop to the Go services' class.

## Codebase Map

- **`xstockstrat-notify`** (Node.js, 3.1k source lines, 21 test files / 377 `it(`/`test(` call sites,
  6 fixtures in `N/src/__tests__/fixtures/`: `collectingReader`, `withLogs`, `fakeCommsgun`,
  `stubFetch`, `fakeConfig`, `scriptedPool`)
  - Entry point: `N/src/index.ts:24` `main` — boot order `resolveDbConnection` (:25) → `ConfigWatcher`
    + `waitForSnapshot(90_000)` (:32-33) → `Pool` max `parseInt(DB_POOL_MAX ?? '1')` + `SELECT 1`
    (:36-43) → `SendgridSender`, `createCommsgunSecret().start()` awaited (:46-49) → workers and
    dispatchers constructed (:50-57) → `bindAsync` with `mtls.serverCredentials()`; both workers
    `start()` inside the bind callback (:62-71). Shutdown (:74-86): stop workers, flush telemetry,
    `tryShutdown`, `forceShutdown` at 5 s, `pool.end()` after the commsgun terminal steps.
  - Servicer: `N/src/grpc/notifyServiceImpl.ts:38` `NotifyServiceImpl` — `emitAlert` :52,
    `emitInternalAlert` :75, `persistAndBroadcast` :81 (insert, then the synchronous subscriber loop
    with the `writableLength >= 1024` eviction :126-137), `dispatchSideChannels` :154
    (`queueMicrotask` ×2), `streamAlerts` :169, `acknowledgeAlert` :202, `markAlertRead` :231,
    `listAlerts` :255, `getAlert` :298, `registerPushSubscription` :330,
    `unregisterPushSubscription` :360, `fanoutWebhook` :376, `matchesSubscriber` :416,
    `rowToAlert` :433. Constants: `FANOUT_WEBHOOK_PEER_SANS` :14, `WEBHOOK_NAME_MAX_CHARS` 256 :15,
    `WEBHOOK_PAYLOAD_MAX_BYTES` 65536 :16, `ALERT_ID_RE` :17, `MAX_QUEUED_ALERTS` 1024 :19.
  - Fan-out: `N/src/fanout/fanout.ts` (`FanoutDispatcher.dispatch` :58, `sendEmail` :118, `dedupKey`
    :144, `sendSlack` :153); `emailRender.ts` (`renderEmail` :48, subject 998 code points, text
    budget `256 KiB − 8 KiB` JSON-escaped bytes); `emailProvider.ts` (`emailMode` :21,
    `commsgunSettings` :27, `dispatchAction` :40, `workerRoute` :48); `sendgridSender.ts`
    (`FANOUT_HTTP_TIMEOUT_MS` 3000 :8, `send` :31); `commsgunClient.ts` (`commsgunBody` :28,
    `classifyStatus` :33, `parseRetryAfter` :47, `send` :56); `commsgunWorker.ts` (`TICK_MS` 5000,
    `MAX_IN_FLIGHT` 4, `SWEEP_BATCH` 100, `INCIDENT_REPEAT_MS` 24 h; `tick` :135, `sweep` :183,
    `standingIncidents` :240, `deliver` :320, `retry` :358, `runRerouted` :401, `runUndelivered`
    :416, `sendFallback` :455, four alert builders :475-560); `webhookUrlRule.ts` (`checkHttpsUrl`
    :74, `checkCallbackUrl` :86, `parseAllowedOrigins` :48, `checkCallbackUrlAgainstConfig` :99 with
    the 60 s malformed WARN); `webhookWorker.ts` (`backoffDelaySeconds` :40, `networkErrorClass`
    :54, `tick` :88, `deliver` :159, `retry` :220, `markDead` :242); `webPush.ts`
    (`WEBPUSH_TTL_SECONDS` 3600, `WEBPUSH_SEND_TIMEOUT_MS` 10000, ctor VAPID rules :63-82,
    `dispatch` :89, `sendOne` :186); `deliveryChannels.ts:5`.
  - Outbound gRPC: `N/src/services/commsgunSecret.ts` (`resolveCommsgunAppKey` :36 — `GetSecret`
    namespace `notify`, key `commsgun.app_key`, `x-internal-caller: notify`, 2 s deadline;
    `createCommsgunSecret` :54 — state machine `unknown`/`absent`/`key`, `failures()`),
    `N/src/services/adminDirectory.ts:20` (`ListAdminUserIds`, 2 s, single-flight, header trio).
  - Telemetry: `N/src/telemetry.ts:354-406` — `notify.delivery{channel,outcome}`,
    `notify.stream.evictions{reason}`, gauge `notify.stream.subscribers`.
  - Last migration: `005_email_outbox.up.sql` (`N/migrations/`); unchanged.
  - Config-read pattern: live reads through `ConfigWatcher.getInt/getFloat/getString`
    (`N/src/services/configWatcher.ts:204-221`); readers per key in product-spec § Config Key Changes.
  - Non-source files to remove or replace: `.eslintrc.json`, `.prettierrc`, `.pre-commit-config.yaml`
    (pnpm hooks), `package.json`, `tsconfig.json`, per-service `pnpm-lock.yaml`, `Dockerfile`.
- **`xstockstrat-ui`** (SvelteKit) — `services/xstockstrat-ui/src/lib/server/dbTlsPlatformGuard.test.ts`:
  `DB_SERVICES` :11-17, `DBTLS_COPIES` :20-26, `ENTRY_FILES` :28-34, `SCANNED` :100 (`readdirSync`
  of every `DB_SERVICES` `src/` — throws once notify's `src/` is gone), title "all five services"
  :106, `missingCa` DO-spec check :50-60 (still applies to a Go notify).

## Patterns to REUSE

- Go service skeleton, boot, shutdown, healthcheck subcommand → `L@393:cmd/server/main.go` (`run`,
  `newServer`, `healthcheck`; `keepaliveEnforcement{MinTime 10 s, PermitWithoutStream}`,
  `keepaliveParams{30 s, 10 s}`, no `MaxConnectionIdle`, no reflection; `telemetry.StopServer(flush,
  GracefulStop, Stop, 2 s, 3 s)`). `P/cmd/server/main.go:96-109` is the older sibling form (it sets
  `MaxConnectionIdle: 60s` and no enforcement policy — not to be copied, 393 R-5).
- Config watcher → byte-identical `P/internal/config/watchcore.go` (`GetString/GetInt/GetFloat`
  :380-419, `OnChange(fn(ns, version))` :143, `ApplyUpdate` :150, `WaitForSnapshot` 90 s :198) +
  a service `config.go` like `P/internal/config/config.go:44-78` (`Watcher{watchCore; …}`,
  `NewWatcher(endpoint, namespace, applicationEnv)`, client id `go-<svc>-<pid>`, `resolveEnvironment`
  :81, `MustSnapshotWatcher` test seam :90). `GetSecret` with `x-internal-caller` →
  `services/xstockstrat-marketdata/internal/config/config.go:104` `ResolveSecret`.
- mTLS → byte-identical `P/internal/mtls/mtls.go` (`ServerConfig` :44, `ClientConfig(target)` :61,
  `Probe` :75).
- Telemetry → byte-identical `P/internal/telemetry/{shutdown,logbridge,hostlabel,client}.go`;
  `otel.go` core (`Init` :37, `NewCounter` :190, `NewGauge` :241, `serviceName` :115) with notify's
  name and three instruments; `rpc.server.duration` comes from `otelgrpc.NewServerHandler()`.
- Header propagation for the identity call → `P/internal/middleware/propagation.go`
  (`UnaryServerInterceptor` :27, `UnaryClientInterceptor` :39); the stream variant exists only in
  `services/xstockstrat-trading/internal/middleware/propagation.go:39`.
- Outbound client dial → `P/internal/service/portfolio_service.go:123-158` (mTLS creds, 30 s/10 s
  client keepalive, `middleware.UnaryClientInterceptor`, `telemetry.ClientStatsHandler()`); per-call
  deadline + metadata → `P/internal/service/delisting_sync.go:87-91`.
- DB TLS (direct route, `DATABASE_CA_CERT`) → byte-identical `L@393:internal/dbtls/dbtls.go`
  (`PoolConfig`, `ConnConfig`, `TLS`) and its guard test; pool default 1 →
  `L@393:internal/repository/pool.go` `NewPool`.
- `JSON.stringify`-equivalent Struct writer (JS number and string escaping) →
  `L@393:internal/event/json.go` (`appendValue`, `appendNumber`, `appendString`); it sorts keys,
  which is right for text bound to a JSONB column but not for the webhook body (see Risks).
- Millisecond time helper → `L@393:internal/event/time.go`.
- Real-database tests → `//go:build dbtest`, `testPool(t)` reading `<SVC>_DB_TEST_URL`, Fatal when
  `CI=true` (`P/internal/repository/dbtest_helpers_test.go:22`); CI job shape
  `.github/workflows/ci.yml:1105-1154` (`portfolio-db-test`).
- Golden transcripts → `L@393:internal/service/golden_{compare,dbtest}_test.go`,
  `internal/testdata/golden/*.json`; ported-case ledger → `393/ported-cases.tsv` convention.
- Go lint/coverage gate → `ci.yml:318-406` (matrix rows with `coverage_threshold: 40`; coverage
  excludes packages named `cmd|handler|repository|telemetry|service`, :377).
- Go Dockerfile → `L@393:Dockerfile` (golang:1.27-alpine → distroless static, `ENTRYPOINT`).
- WHATWG URL parsing → `github.com/nationallibraryofnorway/whatwg-url` v0.9.2 (Go ≥ 1.27, passes the
  bundled WPT URL/IDNA suites of 2026-09-19, Unicode 17 like Node 24.24's ICU): session probe —
  19,877 inputs (WPT `urltestdata.json` + `toascii.json` inputs, a 40,000-draw host/port/path
  mutation grammar, per-code-unit sweeps U+0000–U+024F at seven URL positions, percent-encoded byte
  sweeps) give **0 differences** against Node v24.24.0 across protocol, username, password,
  hostname, port, pathname, search, hash and href. Node v22.24.0 (the sandbox runtime) differs from
  v24 on 318 of them, so vectors must be generated with the `node:24-alpine` image.

## Existing Business Rules (preserve / extend)

Folded from the `scenario-recon` digest (all 10 notify suites read in full, 94 scenarios).
`NS/` = `N/acceptance`, `US/` = `services/xstockstrat-ui/acceptance`, `PF` =
`docs/sdd/business-rules/platform.feature`.

- **PRESERVE** — every scenario of the notify suites (no notify rule needs CHANGE):
  `@AC-1..5 @203` (`NS/alert-read-unread-persistence.feature`); `@AC-3 @312`
  (`NS/fix-read-path-owner-trust.feature`); `@AC-1..6 @378` (`NS/fix-notify-streamalerts-and.feature`);
  `@AC-1,2 @316` (`NS/fix-notify-stream-contract.feature` — AC-1 "matched by the string enum form":
  Go compares enum numbers, same behavior; AC-2 "1024 alerts queued and unwritten": FR-10(t) states
  what is counted); `@AC-31,32,49 @294` (`NS/signal-map-instrumentation.feature` — AC-32 "a write
  to subscriber throws" → a failed `Send` must still count `write_error`); `@AC-2..8 @165`
  (`NS/pwa-notifications.feature`); `@AC-1,2,5,8,11 @242` (`NS/fix-push-untargeted-broadcast.feature`);
  `@AC-1..9 @020` (`NS/notify-external-fanout.feature`); `@AC-5..16,23,24,27,28 @334`
  (`NS/webhook-fanout-callback.feature`); `@AC-1..13,15,17..42 @338`
  (`NS/notify-commsgun-channel.feature` — AC-36: SIGTERM leaves the row `pending` with 0 attempts
  and "no UPDATE is issued after the pool closes"; AC-18: no enqueue URL in logs).
- **PRESERVE** (UI consumers of notify, code unchanged): `@AC-4,7,8 @266`
  (`US/fix-db-tls-fail-closed.feature`); `@AC-1..7,9,10 @344` (`US/alert-detail-page.feature`);
  `@AC-6 @203`; `@AC-5 @271` (`US/fix-ui-transport-hardening.feature` — an idle `StreamAlerts`
  stream stays open past the unary deadline: relevant to server keepalive, FR-10(g)); `@AC-9 @165`;
  `@AC-16 @338`.
- **PRESERVE** (platform, notify rows): `@AC-1,2,5 @266`; `@AC-1,2,4,5,6 @210` (AC-5 names "Node
  AsyncLocalStorage"; notify moves to the Go interceptor form); `@AC-1,2 @171`; `@AC-1,3 @226`;
  `@AC-2,9,10,11,14,15,19 @274`; `@AC-1,2 @250`; `@AC-5 @380`; `@AC-41,42 @294`;
  `@AC-1,5,6,15,19,20,22 @332`; `@AC-2,4,8,10,18,21 @337`; `@AC-11,19,20,27 @295` (AC-27: an int at
  `fanout.min_confidence_threshold` reads through the float getter without a WARN); `@AC-6 @296`;
  `@AC-2,7 @304`; `@AC-1 @322`; `@AC-2 @323`; `@AC-1,2,3,4,9,13,36,43 @279`; `@AC-36 @224`;
  `@AC-8 @147`; `@AC-24 @286`.
- **EXTEND** `@AC-6,7,21 @279` (PF) — the Go healthcheck outlines gain notify on :50059.
- **EXTEND** `@AC-15 @337` (PF) — "the Go wrapper labels every data type" gains notify.
- **EXTEND** `@AC-17 @304` (PF) — a Go notify config double rejects namespace-prefixed keys.
- **CHANGE** `@AC-2 @175`, `@AC-3 @175` (PF) — notify leaves the Node leaf source-tree / Node 24 lists.
- **CHANGE** `@AC-1 @324` (PF) — the coverage-threshold example is written against notify's
  `pnpm run test:coverage`; the guarantee carries to the Go coverage gate, the example moves.
- **CHANGE** `@AC-5 @337`, `@AC-13 @337` (PF, notify rows) — the notify row moves from the Node
  telemetry seam to the Go one (label wrapper failure seam; "input after" `x` → `homelab`).
- Contract counterparts outside the affected suites the port must keep satisfying: identity
  `@AC-9,10 @242` (`ListAdminUserIds` admits only SAN `xstockstrat-notify`); config `@AC-14 @338`
  (`GetSecret` with `x-internal-caller: notify`); ingest `@AC-18..20,26 @334` (relies on
  `FanoutWebhook` OK / INVALID_ARGUMENT / other).

## Dependencies

- Proto/RPC: none changed. `packages/proto/notify/v1/notify.proto:12-44` (9 RPCs). Callers: agent
  `app/client.py:317`; analysis `app/engine/{fundsignal_loop.py:793,live_loop.py:1039,1057}`; ingest
  `app/handlers/servicer.py:624,673`, `app/engine/webhook_handoff_loop.py:69,98`; marketdata
  `internal/service/{delisting.go:83,marketdata_service.go:1832}`; portfolio
  `internal/service/{delisting_sync.go:66,portfolio_service.go:1462}`; trading
  `internal/service/trading.go:2423…4476`; UI BFF `src/lib/server/traderBff.ts:99-117`. No non-test
  caller of `AcknowledgeAlert`. Error-dependent callers: ingest `servicer.py:630-636` and
  `webhook_handoff_loop.py:102-114` (INVALID_ARGUMENT text passed through / permanent);
  `services/xstockstrat-ui/src/lib/streamBackoff.ts:13-22` (retry set includes ResourceExhausted).
- Migration: none. Config keys: none new (20 existing, product-spec table).
- Inter-service edges: unchanged — config (`WatchConfig`, `GetSecret`), identity (`ListAdminUserIds`).
- Env vars / ports: none new. `WAIT_FOR` and `NODE_OPTIONS` are removed. `IDENTITY_ENDPOINT` is set
  in `docker-compose.yml:232`, `.do/app.yaml:532`, `.do/app.dev.yaml:530` and **absent** from
  `deploy/homelab/compose.yml:112-136` (existing state: untargeted push is disabled on the homelab).
- Language-coupled surfaces (C-10 — every instance):
  - CI `.github/workflows/ci.yml`: path filter :63; config-wiring watchcore filter :197-199;
    `go-lint` `if:` :322-327 and matrix :333-338; `node-lint` `if:` :538, matrix :551; `node-test`
    `if:` :778, matrix :791 (c8 flag guard :819-830); `portfolio-db-test` :1105-1154 as the shape
    for `notify-db-test`; `ci-gate` needs :1533-1563 + summary ~:1584. `docker-build.yml:83-84`
    names the Dockerfile path only (unchanged).
  - Compose: `docker-compose.yml:217-258` (healthcheck `nc -z` :247-249, `WAIT_FOR`; dependents use
    `service_healthy` :294-295, :480-481, :596-597 — the healthcheck must stay; `:39` comment "Go
    (distroless): no healthcheck" — 393 changes that convention for the ledger);
    `deploy/homelab/compose.yml:112-136` (`mem_limit: 160m` :115, `NODE_OPTIONS` :124, `nc`
    healthcheck :133); `deploy/homelab/render-assert.jq` (`direct` list :7-8, pool sum ≤ 7 :48,
    mem total ≤ 3 GiB :54; no GOMEMLIMIT assertion on `main-dev` — 393 adds one for the ledger);
    `.do/app.yaml:502-565`, `.do/app.dev.yaml:500-563` (`WAIT_FOR` only).
  - Registries: `scripts/check-watcher-copies.py:14-18` (go), `:30-34` (node);
    `.jscpd.json:39-41,52`; `scripts/config-wiring.json:62,117-124` (9 notify entries; Go shape
    `:125,127`; `check-config-wiring.mjs:267,425,463` keys a Go read by `<file>:<receiver>`);
    `packages/otel/produced-signals.tsv:20,24,25` (validator
    `scripts/check-otel-produced-signals.py:181-195`: the literal must occur in a listed existing
    file; no notify metric rows exist); `scripts/bootstrap.py:21-29` +
    `scripts/tests/test_bootstrap.py:163,181`; `scripts/tests/test_homelab_release_env.py:503,632,684`;
    `go.work:5-7`; `pnpm-lock.yaml:367` (importer; `web-push` only there, packages :4048, :7591);
    `xstockstrat.code-workspace:44-45,120`; `.gitleaks.toml:48-51` (allowlist cites the deleted test
    files; scoped to key literals); `scripts/migration-assertions/webhook-fanout-callback.sql:7,14`,
    `notify-commsgun-channel.sql:7,33,54`; `scripts/config-heal/catalog.tsv` (6 rows, frozen, F-01).
  - Docs naming notify as Node or citing `src/` paths: root `CLAUDE.md:107,226,297`;
    `docs/context-constitution.md:18,19,26,28,54,94`; `docs/context-constitution-findings.md`;
    `docs/patterns/{ci-overview.md:91,config-governance.md:27…980,config-startup.md:140,database.md:199,docker-build.md:22,537,559,header-propagation.md:132,181,184,inter-service-mtls.md:63,72,76}`;
    `docs/runbooks/{infra-cost-reduction.md:17,ohlcv-lock-budget-tuning.md:90,…}`;
    `docs/setup/getting-started.md:166,171,246`; `.claude/{agents/qa-tester.md:44,skills/onboard/SKILL.md:167,skills/sdd-qa/reference/lang-node.md:3,skills/sdd-spec/reference/spec-template.md:163,…}`;
    other services' constitutions citing notify `src` (ingest :26, trading :24, proto findings :46);
    `N/CLAUDE.md`, `N/docs/*.md`. `docs/roadmap/features/*` and `docs/launch-pdfs/*` are historical.
- Observability: no Grafana alert, dashboard or LogQL query in the repo matches a notify log line,
  a winston field or a `notify.*` metric (only prose in `packages/otel/alerts/`), so FR-10(a) breaks
  no stored query.

## Risks / Not-found

- **Not found**: `LOG_LEVEL` support in the Go services (Node reads it, `N/src/services/logger.ts:35`);
  a stream-capable propagation interceptor in portfolio; a GOMEMLIMIT assertion in `render-assert.jq`
  on `main-dev`; any Go web-push or WHATWG URL code in the repo.
- **Session probes** (Node 24.24.0 / undici 7.30.4 unless noted; tooling not committed):
  - `fetch` refuses 82 "bad ports" (1, 7, 9 … 6697, 10080 — full list recorded by the session)
    before connecting (`cause.message` `bad port`, no code → `network: error`); Go has no such list.
  - `fetch` connect limit is 10 s (`timeout == null ? 1e4`), code `UND_ERR_CONNECT_TIMEOUT`.
  - A connection closed before the response → `UND_ERR_SOCKET`; refused → `ECONNREFUSED`; unknown
    host → `ENOTFOUND`.
  - Go's `net/http` treats a request carrying `Idempotency-Key` as replayable and silently resends
    it on a dead reused connection; its `*url.Error` text embeds the request URL (a callback URL,
    the Slack webhook and the enqueue URL are capabilities that must not reach a log).
  - Node's JSON round trip of a JSONB payload (`JSON.parse` → `JSON.stringify`) reorders
    integer-like keys first (`"9","10"` before `"a"`), prints numbers as doubles and escapes only
    `"`, `\` and C0 controls — the webhook `data` member depends on it.
  - `web-push` 3.6.7 parses the endpoint with legacy `url.parse` and always connects with TLS.
- **Traps** (`docs/roadmap/ledger/fails.md`): 2026-08-19 020 (gating on a context key no producer
  writes); feature 229 (outbound gRPC call without a deadline); 2026-11-04 248 (a degrade branch with
  no test crossing it); 203 (a guard justified by a constraint that does not exist — `MarkAlertRead`
  still throws on a non-UUID id); the split-step entry (a signature change and its test edits in
  separate steps).
- pgx `nil` slice binds NULL: `NOT (id = ANY(NULL))` selects nothing — the worker selects must bind
  an empty, non-nil array.
- The dev sandbox cannot build images whose `RUN` steps need the network (393 DEV-5); the first
  build of the unmodified Dockerfile is the post-merge `Deploy dev` run.
- Feature 393 is not merged; the byte-identical sources (`dbtls`, watcher-copies group edits, CI
  rows) will conflict textually with it and with the identity/ingest/config ports.

## Recommended Scope

Bottom-up beside the Node sources, one package pair (code + tests) per step, then one atomic cutover:
1. Module skeleton + byte-identical copies (`mtls`, `watchcore`, telemetry core, `dbtls`) + registries.
2. Pure logic in coverage-counted packages: JS-compatibility helpers (trim, UTF-16 length, `Number`/
   `String` coercion, JSON text), URL rule, email render/provider tables, classification, backoff,
   Web Push encoding + VAPID.
3. Repository (SQL) with pgxmock + dbtest.
4. Stream hub (subscribers, bounded queue, eviction).
5. Outbound clients: HTTP senders, commsgun secret, admin directory.
6. Workers (webhook, commsgun) and dispatchers (fanout, push).
7. gRPC service + `cmd/server`.
8. Golden transcripts + wire captures recorded from Node; ported-case ledger.
9. Memory measurement → limit pair.
10. Cutover (delete Node, Dockerfile, compose, CI, registries, guards) → docs + defect reports → live checks.
