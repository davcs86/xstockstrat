# Recon: ledger-go-port

**Created**: 2026-12-25
**From**: product-spec.md
**Tree**: claude/friendly-newton-lgk1l3@ffb2628 (0 behind origin/main-dev)
**Affected services**: `xstockstrat-ledger`, `xstockstrat-ui` (test-only)

Paths: `L/` = `services/xstockstrat-ledger`, `P/` = `services/xstockstrat-portfolio`,
`T/` = `services/xstockstrat-trading`, `M/` = `services/xstockstrat-marketdata`.

---

## Objective

Replace the Node.js implementation of `xstockstrat-ledger` with a Go one in the same directory,
serving the unchanged proto on 50057 with the same behavior, so its idle resident memory (measured
~75 MiB) and homelab `mem_limit` (160m) fall to the Go class (~30 MiB, 96m). Everything outside the
service that keys on its language moves in the same change. No proto, schema or config-key change.

## Codebase Map

- **`xstockstrat-ledger`** (Node.js today; 1,610 non-test lines)
  - Entry point: `L/src/index.ts` (89) — telemetry → `resolveDbConnection` → config snapshot (90 s)
    → `Pool` (`DB_POOL_MAX` default 1) + `SELECT 1` → notifier start → bind; shutdown forces stop
    after 5 s. Registers only `LedgerService`; no gRPC health service.
  - Handler: `L/src/grpc/ledgerServiceImpl.ts` (476) — `appendEvent:70`, `queryEvents:166`,
    `streamEvents:246`, `getEvent:356`, `exportEvents:376`, `streamExportRows`, `toValidDate`,
    `callerUserId`, `rowToEvent`, `parseSequenceToken`, `toSeq`; constants
    `QUERY_EVENTS_DEFAULT_PAGE_SIZE=100`, `QUERY_EVENTS_MAX_PAGE_SIZE=1000`, `REPLAY_BATCH_SIZE=1000`,
    `EXPORT_BATCH_SIZE=1000`.
  - Listener: `L/src/services/eventNotifier.ts` (273) — one LISTEN client on `ledger_stream_all`,
    FIFO queue preserving NOTIFY order while a trimmed row resolves, generation counter, fixed
    2000 ms reconnect, failure log on the 1st and every 10th attempt, `onReconnect` / `onGap`.
  - Resolver: `L/src/services/eventRowResolver.ts` (53) — `SET statement_timeout` when the value
    changes, PK read `WHERE event_id=$1 AND recorded_at=$2::timestamptz` with the stub's original
    `recorded_at` text, 2× client-side timeout; a client-side timeout closes the listener.
  - Shared copies: `L/src/dbTls.ts` (37, rules at `:9-36`), `L/src/mtls.ts` (37),
    `L/src/services/configWatcher.ts` (232), `L/src/services/logger.ts` (41),
    `L/src/telemetry.ts` (366).
  - Last migration: `003_events_user_id` (`L/migrations/`); NOTIFY trigger
    `ledger.notify_event_inserted()` at `L/migrations/001_*.up.sql:63-89` (7000-char threshold, stub
    keys `event_id,event_type,stream_key,sequence,recorded_at`); `deny_mutation` triggers `:47-60`;
    `ledger.idempotency_keys` at `002:9-18`.
  - Config-read pattern: `this.config.getBool('export.enabled', true)` /
    `getInt('export.max_window_days', 365)` in `exportEvents`; `streamResolveTimeoutMs` in the resolver.
  - Telemetry: instruments `ledger.notify.listener_up` (observable gauge, `:355`) and
    `ledger.notify.listener_reconnects` (counter, `:356`), meter `xstockstrat.ledger` (`:247`);
    `rpc.server.duration` ms histogram with buckets at `:87`; resource attrs `:41-47`;
    `host.provider` `:29-32`.
  - Tests: 13 unit files (3,721 lines, ~149 cases) + `src/__tests__/db/` (2 files, 435 lines,
    `LEDGER_DB_TEST_URL`, throw when unset) + fixtures (`ledgerEvents.ts`, `streamCall.ts`,
    `collectingReader.ts`, `INVENTORY.md`). Largest: `ledgerServiceImpl.test.ts` 1289/57,
    `eventNotifier.test.ts` 608/22, `telemetry.export.test.ts` 467/12.
  - Docs: `L/CLAUDE.md` (sections Role, Docker Build Pattern, Ports, Critical Invariants, Live
    Streaming Architecture, Dependencies, Config Keys Consumed, Idempotent Append, Database, Stream
    Key Conventions, Observability, Environment Variables); `L/docs/context-constitution.md`
    LEDGER-1..9; `L/docs/context-constitution-findings.md`.
  - Dockerfile: `L/Dockerfile` (38 lines, `node:24-alpine`, `docker-entrypoint.sh` + `WAIT_FOR`).
- **`xstockstrat-ui`** (Next.js) — `src/lib/dbTlsPlatformGuard.test.ts`: `DB_SERVICES` `:11-17`,
  `DBTLS_COPIES` `:20-26` (ledger `:21`), `ENTRY_FILES` `:28-34` (ledger `:29`, `LEDGER_ENTRY` `:35`),
  `ALLOWED_OTHER_SSL` `:39-45` (exactly the two ledger lines), `readdirSync` of `services/<svc>/src`
  `:100` (throws when `src` is gone), `.do` `DATABASE_CA_CERT` binding check `:105-108` (keep),
  hash equality `:164-170`, per-entry assertions `:178-206`.

## Patterns to REUSE

- Go service layout → `cmd/server/main.go` + `internal/{config,handler,middleware,mtls,repository,service,telemetry,testdata}` as in `P/`.
- mTLS → copy `P/internal/mtls/mtls.go` byte-identical (`load:24`, `ServerConfig:44`,
  `ClientConfig:61`, `Probe:75`); identical in all three Go services.
- Config watcher → copy `P/internal/config/watchcore.go` byte-identical (CI-enforced group `go` in
  `scripts/check-watcher-copies.py:13-43`; `WaitForSnapshot:198`, `GetString:380`, `GetInt:393`,
  `GetFloat:406`, `GetBool:422`, `OnChange:143`) + a service `config.go` after `P/internal/config/config.go`
  (`NewWatcher:53`, `resolveEnvironment:81`, `MustSnapshotWatcher:90`, `LoadFromEnv:30`, ClientId `:71`).
- Telemetry → copy `P/internal/telemetry/{client,shutdown,logbridge,hostlabel}.go` byte-identical;
  `otel.go` core with the service-specific parts replaced (`serviceName()` fallback `:119`,
  instruments `:310-352`); `Init(ctx)` signature `:37`; `StopServer` (`shutdown.go:13`).
- Healthcheck → `healthcheck()` subcommand over `mtls.Probe` (`P/cmd/server/main.go:31,129`) and the
  compose form `["CMD", "/app/service", "healthcheck"]` (`deploy/homelab/compose.yml` portfolio block).
- Header propagation → `P/internal/middleware/propagation.go` (the ledger makes no outbound
  per-request calls; only `FromContext` for `x-user-id` is needed).
- Pool → `P/internal/repository/pool.go:15-34` (default differs: ledger 1; ledger stays direct, so
  `DB_PGBOUNCER` handling is irrelevant but harmless).
- Internal-caller/SAN authz model (not needed by the ledger) → `M/internal/service/authz.go:27-67`.
- DB integration tests → `//go:build dbtest` + `T/internal/repository/dbtest_helpers_test.go`
  (`testPool:26`: Fatal under `CI=true` when the URL env is unset, else Skip; `execModes:71`); CI job
  template `portfolio-db-test` (`.github/workflows/ci.yml:1106-1155`).
- Unit test style → standard `testing`, table tests, hand-written fakes, `pgxmock/v4`, `bufconn`;
  repos expose `New…RepoWithDB(dbQuerier)`; mTLS env minted in `TestMain` (`T/internal/service/mtls_env_test.go`).
- Handler shape → Connect handler interface + `GRPCHandler()` adapter (`T/internal/handler/trading.go:142`), or a direct gRPC server implementation; only the gRPC server is started.
- Dockerfile → `T/Dockerfile` template (`golang:1.27-alpine` → `gcr.io/distroless/static-debian12`,
  `CGO_ENABLED=0`, `-ldflags="-s -w"`, `ENTRYPOINT ["/app/service"]`).
- Lint → `P/.golangci.yml` (govet, errcheck, staticcheck, ineffassign, unused, sloglint; gofmt,
  goimports; build-tags `[dbtest]`). Versions → `P/go.mod` (grpc v1.83.2, pgx v5.9.2, pgxmock v4.9.0,
  otel v1.47.0, uuid v1.6.0).
- Shared wire vectors → `scripts/testdata/rpc-status-vectors.json` (already read by Go telemetry tests).

## Existing Business Rules (preserve / extend)

Source: `scenario-recon` digest. `L/acceptance/` = ledger suite (12 files), `P.f` =
`docs/sdd/business-rules/platform.feature`, `U/` = UI suite. `@N` = `@feature-N`.

- **CHANGE** `@AC-4 @274` (`L/acceptance/otel-metrics-logs-export.feature`) — stdout identical with
  OTel on/off "through winston": the on/off parity is kept, the format becomes slog (FR-10(b)).
- **CHANGE** `@AC-2 @252` (`L/acceptance/fix-identity-ledger-test-suites.feature`) — "pnpm suite runs
  the real TS impl and notifier": replaced by the Go suite driving the real Go impl and notifier.
- **CHANGE** `@AC-3,4,5,6 @252` (`P.f`) — Node test-harness rules (unloadable subject fails, c8 40 %,
  no tests deleted or skipped, compiled JS subject present): the ledger leaves these lists; its
  cases are re-expressed in Go, none dropped.
- **CHANGE** `@AC-2,3 @175` (`P.f`) — Node source-tree rules (`propagation.ts` absent, `@types/node`):
  the ledger leaves both lists.
- **CHANGE** `@AC-5 @337`, `@AC-13 @337` (`P.f`) — per-runtime telemetry seams (label failure never
  loses a batch; one `host.provider` key): the ledger moves from the Node row to the Go row.
- **EXTEND** `@AC-6,7,21 @279` (`P.f`) — Go `service healthcheck` rules gain the ledger (:50057).
- **EXTEND** `@AC-15 @337` (`P.f`) — Go label wrapper covers every metric type: gains the ledger.
- **PRESERVE (needs a delivered status; Node cannot deliver it today)** `@AC-5,10 @021`
  (`L/acceptance/ledger-event-export.feature`: INVALID_ARGUMENT window / export disabled → BFF 400/403);
  `@AC-6,7,9 @248` (`L/acceptance/fix-ledger-trimmed-notify-payload.feature`: matching streams end
  non-OK, AC-9 within 400 ms; other filters stay open). No durable rule asserts the missing status.
- **PRESERVE (ledger behavior)** `@AC-1..5,8 @248`; `@AC-1,2,5,7 @257`
  (`fix-ledger-query-pagination`: exactly-once tokens, cap 1000, default 100, replay does not starve
  append at pool 1); `@AC-12,13 @251`; `@AC-5,10 @258` (failure returns an error status and releases
  the connection); `@AC-3,4,8,11 @021`; `@AC-12 @304`, `@AC-15 @295` (relative keys, one
  `config.read_key` record, coverage re-emit); `@AC-27,40 @294` (listener gauge, reconnect counter,
  warn on 1st/10th/20th, 2000 ms retry); `@AC-10 @163`.
- **PRESERVE (platform)** DB TLS fail-closed `@AC-1,2 @266` (`P.f`), `@AC-6 @266` (`L/`); mTLS
  `@AC-1,2,4,5,6 @210`; config stream redial ≤30 s `@AC-10,11 @295`; homelab compose shape
  `@AC-3,4,13,22,36,43 @279` (healthcheck present, direct :5432 without `DB_PGBOUNCER`, pool budget);
  telemetry `@AC-1,2 @171`, `@AC-1,3 @226`, `@AC-2,19 @274`, `@AC-42 @294`, `@AC-1,4,19 @332`,
  `@AC-2,4,14,18,21 @337` (**AC-14: verify the Go exporter honors the temporality env var**);
  config-wiring gate `@AC-2,5,8 @278`, `@AC-19 @295`, `@AC-6,22,23,24 @296`, `@AC-2 @304`;
  `@AC-1 @322`; `@AC-2 @323`; export streaming `@AC-1,2,7 @021` (1M rows from a cursor, unbuffered).
- **PRESERVE (UI)** `@AC-6,9 @021`, `@AC-7,11 @270`, `@AC-1,2,3,7 @263`, `@AC-3,19,21,22 @251`,
  `@AC-65 @345`, `@AC-4,7,8 @266` (`U/`: editing `dbTlsPlatformGuard` must not weaken the audit-route guard).

## Dependencies

- Proto/RPC: `packages/proto/ledger/v1/ledger.proto` unchanged (5 RPCs; `go_package`
  `github.com/xstockstrat/contracts/gen/go/ledger/v1;ledgerv1`); Go stubs already generated.
- Migration: none (last `003`).
- Config keys: existing `ledger` namespace keys `export.enabled`, `export.max_window_days`,
  `stream.resolve_timeout_ms`.
- Inter-service edges: unchanged (ledger → config `WatchConfig`).
- New env vars / ports: none new. Removed from the ledger's blocks: `WAIT_FOR`
  (`docker-compose.yml:155-166`, `deploy/homelab/compose.yml:68-87`, `.do/app.yaml:408-451`,
  `.do/app.dev.yaml:406-449`), `NODE_OPTIONS` (`deploy/homelab/compose.yml:80`). Added in homelab:
  `GOMEMLIMIT`.
- Out-of-service coupling to update (each a CI gate unless noted):
  - `.github/workflows/ci.yml`: go-lint `if:` `:322-328` + matrix `:334-339` (threshold 40, coverage
    excludes `cmd|handler|repository|telemetry|service` `:378`); node-lint matrix `:550`; node-test
    matrix `:790`; `ledger-db-test` `:1046-1104` (Node, `pnpm run test:db`) → Go form; `ci-gate`
    `:1549,:1584`; config-wiring watchcore filter `:198-200`.
  - `go.work:3-8`; `pnpm-lock.yaml:258` importer (regenerate); `L/package.json`, `L/pnpm-lock.yaml`,
    `L/tsconfig.json`, `L/.eslintrc.json`, `L/.prettierrc`, `L/.pre-commit-config.yaml` (remove/replace).
  - `scripts/check-watcher-copies.py:13-43`: remove ledger from `node` (`:31`), append to `go`;
    `scripts/tests/test_check_watcher_copies.py` indexes `COPIES["go"][0..2]` (append at the end);
    `.jscpd.json:35-48` (`:46`).
  - `scripts/config-wiring.json:48,107,108` → Go `<file>:<receiver>` keys (shape `:126,:128`);
    Go reads are detected by `GETTER_RE` `scripts/check-config-wiring.mjs:266` across
    `services/<svc>/**/*.go` (`:462-463`), attribution `:547-552`.
  - `packages/otel/produced-signals.tsv:18` (`loki-service ledger … ?? 'ledger'` — hard fail when
    the file goes) and stale-but-passing paths at `:2,5,8,24,25`; checker
    `scripts/check-otel-produced-signals.py:181-195` (row passes if any listed path contains the literal).
  - `services/xstockstrat-ui/src/lib/dbTlsPlatformGuard.test.ts` (see Codebase Map).
  - `docker-compose.yml:147-178` (healthcheck `nc` `:169-171`; eight dependents use
    `service_healthy`); `deploy/homelab/compose.yml:68-87`; `deploy/homelab/render-assert.jq`
    (`direct` list `:7-8`, DSN/CA `:45-46`, pool sum ≤7 `:47-48`, healthcheck `:37`, mem total `:52-54`).
  - Docs: `CLAUDE.md:105,209,222`; `docs/patterns/docker-build.md:11,22,424-425,443,560`;
    `database.md:156-201`; `config-startup.md:140`; `dry-guard-rail.md:81,83,92`;
    `test-data-inventory.md:83`; `ci-overview.md:26,91`; `docs/context-constitution.md:19,27,30,39,60,65`;
    `docs/context-constitution-findings.md:19,48,49`; `docs/setup/getting-started.md:165-169,259`;
    `xstockstrat.code-workspace:36-37,118`; `.claude/agents/{codebase-discovery.md:31,qa-tester.md:44,47}`;
    `.claude/skills/sdd-qa/SKILL.md:32`; `.claude/skills/sdd-spec/reference/step-constraints.md:39`;
    `scripts/bootstrap.py:21-22`.
  - Frozen, left stale by decision: `scripts/config-heal/catalog.tsv:101-103`, config migration `041`
    (applied — F-01). No checker verifies catalog reader paths.
  - `docs/sdd/business-rules/platform.feature:562-570,597-598,181,2814` name ledger TS test paths
    (durable suite; curated at promotion, not hand-edited here).

## Risks / Not-found

- **Missing stream status under Node** — verified live (ExportEvents, no start, 8 s deadline →
  DEADLINE_EXCEEDED after 8009 ms). Go will deliver the status (FR-10(a)); the UI BFF mapping for
  export 400/403 (`@AC-5,10 @021`) becomes reachable for the first time — verify end to end.
- **Keepalive enforcement** — no Go server sets `keepalive.EnforcementPolicy` (`T/cmd/server/main.go:153-163`
  sets only `KeepaliveParams`, incl. `MaxConnectionIdle 60s`); clients ping every 30 s with
  `PermitWithoutStream` (`T/internal/service/trading.go:214`, `watchcore.go:25-29`, the Node/Python
  watchers). grpc-go's default enforcement (MinTime 5 m, no pings without a stream) can answer with
  GOAWAY `too_many_pings`. The Node ledger server is a bare `new grpc.Server()`. Unverified against
  the existing Go servers — must be tested, not assumed.
- **DB TLS in Go** — no Go equivalent of `dbTls.ts` exists; the five rules need a Go port and the UI
  guard test's hash group loses a member.
- **Node `URL` vs Go `net/url`** in `dbTls` (duplicate `sslmode`, case of keys, re-serialization of
  the URL after deleting `sslmode`).
- **Timestamps** — Node writes/reads millisecond precision (`new Date()`, pg→Date). Go must truncate
  on write and on response. The trimmed-stub resolve must keep the µs `recorded_at` text.
- **JSON payloads** — Node stores `JSON.stringify(req.payload ?? {})` from a `Struct`; NaN/Infinity →
  null, -0 → 0. Go `structpb` → JSON differs on NaN (error) and -0. Key order in JSONB is
  PostgreSQL's, so storage order is not at risk.
- **`sequence`** — string from node-pg, JSON number in NOTIFY; int64 in Go removes the hazard, but
  NOTIFY JSON decoding must use an integer-safe decoder.
- **Fan-out backpressure** — Node queues live events per call without bound (`fails.md`: "299,937
  messages queued, RSS 59 → 476 MB" on a comparable push stream). Decided in the spec: preserve
  (unbounded per-subscriber queue), report as a defect.
- **Go telemetry parity** — `P/internal/telemetry/otel.go` `serverMetricViews:97` drops four
  instruments and sets no explicit duration buckets/unit, yet `produced-signals.tsv:2,5,8` lists
  trading's `otel.go` for `rpc_server_duration_milliseconds_*`. The ledger's Node buckets (`:87`)
  vs what otelgrpc v0.52.0 emits must be compared; a bucket change would alter dashboards/alerts
  (`packages/otel/alerts/alert-rules.yaml:51-52,97` exclude `ExportEvents|StreamEvents`).
- **Log shape** — winston `{level,message,service,timestamp}` → slog `{time,level,msg}`;
  `docs/patterns/observability.md:31` notes `severity_text` casing differs per runtime; dashboards
  use `detected_level` (`service-detail.json:230,256`, `service-health.json:225`). The
  `config.read_key` family differs between Go (attributes) and Node (text); the historical
  config-heal queries (`scripts/config-heal/signoff.md:75-79`) are scoped to analysis/marketdata.
- **Idle-connection errors** — Node has no `pool.on('error')`, so an idle client error likely
  crashes and restarts the process (inferred, untested); pgx reconnects quietly.
- **Resolve timeout handling** — Node's client-side `Query read timeout` closes the listener and
  resyncs every stream (LEDGER-8); pgx context cancellation semantics differ.
- **Tests that are white-box against TS** — 149 unit cases + 5 DB cases must be re-expressed in Go
  (`@AC-5 @252`: none dropped). Go coverage gate excludes `handler|repository|service|telemetry`, so
  the 40 % gate is carried by `config`, `mtls`, `middleware` and any new pure package.
- **`fails.md` traps**: unverified SDK claims stated as fact (line 636-638) — every runtime claim in
  design must cite a test or a probe; step files outside `**Files**` (F-08) on a change this wide.
- **Not found**: a ledger-specific alert or dashboard expression; any test asserting the ledger's
  `mem_limit` value or `NODE_OPTIONS`; a checker for catalog reader paths; a ledger HEALTHCHECK in
  the Dockerfile.

## Recommended Scope

1. Go module skeleton + copied shared packages (mtls, watchcore, telemetry core) + `dbtls` + config.
2. Repository (pool, append incl. idempotent txn, query, get, export cursor on a dedicated conn).
3. Notifier (LISTEN conn, ordered queue, trimmed-row resolve, reconnect, gap) + its instruments.
4. gRPC service (5 RPCs, per-subscriber queues) + main (boot order, health, keepalive, shutdown).
5. Unit tests ported 1:1 from the TS suites; `dbtest` suite ported from `src/__tests__/db/`.
6. Remove the Node sources; Dockerfile; compose/homelab/`.do`; CI; registries; UI guard test.
7. Docs + service CLAUDE.md + context-constitution entries; defect reports.
8. Side-by-side parity run (Node vs Go, AC-14) and RSS measurement recorded in `context.md`.
