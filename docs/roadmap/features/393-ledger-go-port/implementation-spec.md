# Implementation Spec: ledger-go-port

**Status**: `pending`
**Created**: 2026-12-25
**Feature**: `docs/roadmap/features/393-ledger-go-port/feature.md`
**Total Steps**: 17
**Feature Branch**: `claude/friendly-newton-lgk1l3`

Paths: `L/` = `services/xstockstrat-ledger`, `P/` = `services/xstockstrat-portfolio`,
`T/` = `services/xstockstrat-trading`. Line numbers were read on
`Tree: claude/friendly-newton-lgk1l3@b16cfd1 (local-only branch; origin/main-dev@baf38f9 is an ancestor, 0 behind)`.
`BASE` = `baf38f93` (`git merge-base HEAD origin/main-dev`): the commit whose Node sources are the
reference implementation.

---

## Execution Summary

The port follows design.md's order D-23: the Go service is built bottom-up **beside** the Node sources
in the same directory (Steps 1–10: module and copied shared packages, `dbtls` + `event`, `repository`,
`notifier`, `service` + `cmd/server`), each `service` step followed by its `test` step. The Node
service stays the deployed implementation and keeps its CI jobs until the cutover, so Steps 1–13 run
the Go CI commands locally (§ Common commands). Step 11 records golden transcripts from the Node
service and replays them against Go (AC-14); Steps 12–13 write the ported-case ledger and select the
memory limit by measurement (D-18). Steps 14+15 are the atomic cutover (D-14): Node sources out,
Dockerfile, compose files, `.do`, CI, registries and the guards that key on the language. Step 16
updates the docs and files the reports; Step 17 is the live verification.

**Consumer surface (C-14): None — internal/platform-only** (product-spec § Consumer Surface(s)). The
gRPC contract is unchanged, so no UI or agent step exists; the one `xstockstrat-ui` file touched
(Step 15) is a platform guard test housed in the UI suite. This is a decision, not an omission.

No proto, migration or config-key change (C-05/C-07/C-09 not triggered). The three existing `ledger`
keys keep their per-use reads (F-07); their Go reader `path:symbol` is fixed in Steps 7 and 9.

### D-23 phase → spec steps

design.md, debate.md and context.md cite D-23's phase numbers ("step 7", "step 8", …). They map to:

| D-23 phase | Spec steps |
|---|---|
| (1) skeleton, copies, config | 1, 2 |
| (2) `dbtls`, `event` | 3, 4 |
| (3) `repository` | 5, 6 |
| (4) `notifier`, `stream.go` | 7, 8 |
| (5) `service`, `cmd/server` | 9, 10 |
| (6) golden transcripts | 11 |
| (7) ported-case ledger, memory measurement | 12, 13 |
| (8) atomic cutover | 14, 15 |
| (9) docs, constitution entries, reports | 16 |
| (10) keepalive run, UI export end to end | 17 |

### Scenario Coverage (C-15)

| Scenario | Covered by |
|---|---|
| AC-1 | Step 6 (one row per key, real DB), Step 10 (RPC response) |
| AC-2 | Step 4 (millisecond helper), Step 10 (owner precedence, `occurred_at` = `recorded_at`) |
| AC-3 | Step 4 (token), Step 6 (keyset walk), Step 10 (RPC, `invalid page_token`) |
| AC-4 | Step 6 (malformed id errors), Step 10 (NOT_FOUND text, INTERNAL) |
| AC-5 | Step 8 (state machine), Step 10 (over the wire) |
| AC-6 | Step 8 |
| AC-7 | Step 8 |
| AC-8 | Step 8 |
| AC-9 | Step 8 (fan-out), Step 10 (stalled gRPC client) |
| AC-10 | Step 10, Step 17 (through the UI BFF) |
| AC-11 | Step 2 (mTLS), Step 4 (DB TLS), Step 10 (boot order) |
| AC-12 | Step 10 (health service, keepalive policy), Step 15 (container healthcheck), Step 17 (3-minute ping run) |
| AC-13 | Step 15 |
| AC-14 | Step 11 |
| AC-15 | Step 2 (90 s gate, telemetry never fatal), Step 10 (no bind before the snapshot), Step 17 (live: 90 s exit, 2 connections) |
| AC-16 | Step 10, Step 17 |
| AC-17 | Step 6, Step 10 |
| AC-18 | Step 8 |

## Common commands

Run from the repo root. `GOWORK=off` is written on every `go` command (a prefix before a bare
assignment exports nothing — `docs/roadmap/ledger/fails.md` 2026-12-01 `fix-alert-event-targeting`).

```bash
# BUILD
(cd services/xstockstrat-ledger && GOWORK=off go build ./... && GOWORK=off go vet ./... && GOWORK=off go vet -tags dbtest ./...)

# LINT — the go-lint job's command (.github/workflows/ci.yml:356-363)
(cd services/xstockstrat-ledger && GOWORK=off golangci-lint run --modules-download-mode=mod)
git diff --stat -- services/xstockstrat-ledger/go.mod services/xstockstrat-ledger/go.sum   # lint may rewrite them; stage only with the step's own change

# COVERAGE — the go-lint job's commands (.github/workflows/ci.yml:365-399); total must be >= 40.0%
(cd services/xstockstrat-ledger \
  && COVERPKGS=$(GOWORK=off go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') \
  && GOWORK=off go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" \
  && GOWORK=off go tool cover -func=coverage.out | grep "^total:")

# DBTEST — needs a migrated TimescaleDB; CI=true turns an unset URL into a failure, never a skip
test -n "$LEDGER_DB_TEST_URL"
DBPKGS="./internal/repository/..."        # Steps 6 and 8; from Step 10 on: "./internal/repository/... ./internal/service/..."
(cd services/xstockstrat-ledger && CI=true GOWORK=off go test -tags dbtest -race -count=1 -p 1 $DBPKGS)

# NODE — the Node suite must stay green while both implementations share the directory (Steps 1-13)
(cd services/xstockstrat-ledger && pnpm run lint && pnpm run test:coverage)

# GATES
python3 scripts/check-watcher-copies.py && node scripts/check-config-wiring.mjs --final && python3 scripts/check-otel-produced-signals.py
```

**Local database for DBTEST** (Steps 6, 8, 10, 11, 13, 17): a TimescaleDB migrated the way the
`ledger-db-test` job does it (`.github/workflows/ci.yml:1058-1098`: image
`timescale/timescaledb:latest-pg16`, then `scripts/Dockerfile.migrate` with `DATABASE_URL` and
`SEED_USER_ID`), exported as `LEDGER_DB_TEST_URL=postgres://…?sslmode=disable`. Render migrations to a
file and check it is non-empty before applying (`fails.md` 2026-11-17: a missing `envsubst` made psql
apply nothing and exit 0). A dbtest run that skipped is not evidence (`fails.md` 2026-11-04 feature 255).

## Step Dependencies

- Step 2 [test] covers Step 1 [service]; Step 4 covers Step 3; Step 6 covers Step 5; Step 8 covers
  Step 7; Step 10 covers Step 9. Each `service` step passes its own Verification (BUILD + LINT) on a
  tree without its `test` step: every symbol a later step first calls is exported, so `unused` does
  not fire (`fails.md` 2026-11-10 `filter-otc-symbols`). An unexported helper must get its caller in
  the same step.
- Step 3 requires Step 1 (module). Step 5 requires Step 3 (`dbtls` configs, `event.Row`). Step 7
  requires Steps 1, 3, 5 (instruments, `event`, the repository package that hosts the listener
  connection). Step 9 requires Steps 1–8.
- Step 7 registers the `stream.resolve_timeout_ms` reader and Step 9 the two `export.*` readers in
  `scripts/config-wiring.json` in the same step that adds the read: an unregistered Go read fails
  `check-config-wiring.mjs --final` with `…:unattributed` (verified in a scratch copy of the tree,
  this session). The Node reader entries stay until Step 14; both sets coexisting passes.
- Step 11 requires Step 10 (the in-process Go server) and the Node sources unchanged since `BASE`.
- Step 12 requires Steps 2–11 (every Go test it names exists). Step 13 requires Step 9 (the binary).
- **Steps 14+15 land together**: Step 14 deletes `L/src`, which `dbTlsPlatformGuard.test.ts:100`
  reads with `readdirSync` and `:21,:29,:35,:40-44` name by path; it removes `xstockstrat-ledger` from
  `NODE_SERVICES`, which `scripts/tests/test_bootstrap.py:163` pins; and it changes
  `render-assert.jq`, whose mutation cases live in `scripts/tests/test_homelab_release_env.py`
  (§C trigger "deletes a referenced resource → the step that repoints its references"). The unit
  crosses into `services/xstockstrat-ui` for one guard test only; it is not a consumer-surface change
  (C-14 surface is None), so no split at a surface seam is possible or needed.
- Step 14 requires Step 13 (the selected `mem_limit`/`GOMEMLIMIT` pair) and Step 11 (parity shown
  before the Node sources go).
- Step 16 follows Step 14 so the docs describe the tree as it is. Step 17 requires Steps 14–15 (image).
- `ported-cases.tsv` non-`ported` rows are listed in context.md (design.md § Business Rules Touched,
  `@AC-5 @252`); debate D-22 says "in design.md" — design.md is the approved synthesis and is followed.
- Not edited by this feature: the durable suites `L/acceptance/*.feature` and
  `docs/sdd/business-rules/platform.feature` (CHANGE/EXTEND items are applied by promotion at
  integration, `docs/sdd/business-rules/CLAUDE.md`); `scripts/config-heal/catalog.tsv:101-103` and
  config migration `041` (frozen, F-01); `docs/launch-pdfs/*.md` (point-in-time sources of committed
  PDFs); the header comment of `watchcore.go:3`, which names three services and can only change in
  all copies at once (recorded as doc drift in Step 16).
- Rebase-only overlaps (design.md § Open Risks): features 297, 333 (`packages/otel/produced-signals.tsv`,
  `.github/workflows/ci.yml`), 357, 330 (`ci.yml`) — resolved at merge time, no step.

---

### Step 1 — service: Go module, byte-identical shared copies, config and telemetry core

**Status**: `pending`
**Service**: `xstockstrat-ledger`
**Files**:
- `services/xstockstrat-ledger/go.mod` — create
- `services/xstockstrat-ledger/go.sum` — create
- `services/xstockstrat-ledger/.golangci.yml` — create
- `services/xstockstrat-ledger/internal/mtls/mtls.go` — create (byte-identical copy)
- `services/xstockstrat-ledger/internal/config/watchcore.go` — create (byte-identical copy)
- `services/xstockstrat-ledger/internal/config/config.go` — create
- `services/xstockstrat-ledger/internal/telemetry/shutdown.go` — create (byte-identical copy)
- `services/xstockstrat-ledger/internal/telemetry/logbridge.go` — create (byte-identical copy)
- `services/xstockstrat-ledger/internal/telemetry/hostlabel.go` — create (byte-identical copy)
- `services/xstockstrat-ledger/internal/telemetry/otel.go` — create
- `go.work` — modify
- `go.work.sum` — modify (only if the workspace build changes it)
- `scripts/check-watcher-copies.py` — modify
- `.jscpd.json` — modify

**Reviewers**: Service owner — `xstockstrat-ledger` — Append-only invariant (no deletes or updates), event ordering, hypertable partition safety; Platform Lead — service registry consistency, inter-service dependency graph correctness

**Codebase Evidence**:
- `P/go.mod:1-24` — module `github.com/xstockstrat/portfolio`, `go 1.27.0`, grpc v1.83.2, pgx v5.9.2, pgxmock v4.9.0, otel v1.47.0, otelgrpc v0.52.0, uuid v1.6.0; `:47` `replace github.com/xstockstrat/contracts => ../../packages/proto`.
- `P/.golangci.yml:1-29` — govet, errcheck, staticcheck, ineffassign, unused, sloglint; gofmt + goimports (`local-prefixes: github.com/xstockstrat`); `build-tags: [dbtest]`.
- Byte-identical today across portfolio/trading/marketdata (sha256 compared this session): `internal/mtls/mtls.go`, `internal/config/watchcore.go`, `internal/telemetry/{shutdown,logbridge,hostlabel}.go`. `client.go` is identical too but is not copied (D-2: no outbound per-request calls).
- `P/internal/config/config.go:19-40` `Config` + `LoadFromEnv`; `:53-63` `NewWatcher` (`mtls.ClientConfig("xstockstrat-config")`, `watchKeepalive`); `:66-78` `newWatcher` with `ClientId: fmt.Sprintf("go-portfolio-%d", os.Getpid())` (`:71`); `:81-86` `resolveEnvironment`; `:90-99` `MustSnapshotWatcher`; `:117-122` `getEnv`. `:101-115` (`FactorMapKey`, `FactorMap`) is portfolio-specific.
- `P/internal/config/watchcore.go:48` `snapshotWaitTimeout = 90 * time.Second`; `:198` `WaitForSnapshot`; `:380,393,406,422` `GetString`/`GetInt`/`GetFloat`/`GetBool` (`GetInt(key string, def int64) int64`).
- `P/internal/telemetry/otel.go:37` `Init(ctx)`; `:97` `serverMetricViews`; `:115-120` `serviceName()` returning `"portfolio"` when `SERVICE_NAME` is empty; `:190,213,241,246` `NewCounter`/`NewHistogram`/`NewGauge`/`Gauge.Register`; `:279-307` `Loop`/`LogTickOK`/`TickThrottle`; `:309-352` portfolio label keys, loops and counters. Trading and marketdata differ from portfolio only in the fallback name and from `:309` on (diffed this session).
- Node counterparts: `L/src/index.ts:22-23` (`CONFIG_ENDPOINT` default `xstockstrat-config:50060`, `GRPC_PORT` default `50057`), `:27` namespace `'ledger'`; `L/src/telemetry.ts:40` (`SERVICE_NAME ?? 'ledger'`), `:355-356` (`ledger.notify.listener_up` gauge, `ledger.notify.listener_reconnects` counter), `:359-366` (`setNotifyListenerUp`, `recordNotifyListenerReconnect`), `:247` meter `xstockstrat.ledger`.
- `L/CLAUDE.md` § Observability: "No `loop tick ok`: `EventNotifier` is a reconnect loop, not a tick loop."
- `go.work:3-8` lists `./packages/proto` and the three Go services. `scripts/check-watcher-copies.py:14-18` group `"go"`; `scripts/tests/test_check_watcher_copies.py:37-42` indexes `COPIES["go"][0..2]`. `.jscpd.json:35-37` ignores the three `watchcore.go` copies.
- No `*.go` file exists under `L/node_modules` or `L/dist` (checked this session), so `./...` sees only the new packages.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Create `L/go.mod`: module `github.com/xstockstrat/ledger`, `go 1.27.0`, the `replace` line of `P/go.mod:47`; take versions from `P/go.mod` for every module this step imports. Run `GOWORK=off go mod tidy` inside `L/` (never at the repo root — `fails.md` line 1268-1270). Do not add `connectrpc.com/connect` (D-1: no Connect layer).
2. Copy `P/.golangci.yml` to `L/.golangci.yml` unchanged.
3. Copy byte-identical (`cp`, no edit): `P/internal/mtls/mtls.go`, `P/internal/config/watchcore.go`, `P/internal/telemetry/{shutdown,logbridge,hostlabel}.go` to the same paths under `L/`.
4. Create `L/internal/config/config.go` after `P/internal/config/config.go`, without `:101-115`:
   - `Config{GRPCPort, ConfigEndpoint, DatabaseURL, DatabaseCACert, ApplicationEnv}`; `LoadFromEnv` defaults `GRPC_PORT` `50057`, `CONFIG_ENDPOINT` `xstockstrat-config:50060`, `DATABASE_URL` `""`, `DATABASE_CA_CERT` `""`, `APPLICATION_ENV` `development`;
   - `Watcher`, `NewWatcher`, `newWatcher`, `resolveEnvironment`, `MustSnapshotWatcher`, `getEnv` as in portfolio, with `ClientId: fmt.Sprintf("go-ledger-%d", os.Getpid())` (FR-10(m)) and the panic text prefixed `ledger:`.
5. Create `L/internal/telemetry/otel.go` from `P/internal/telemetry/otel.go:1-278` (through `Gauge.Register`), changing only the `serviceName()` fallback to `"ledger"`. Do not copy `:279-352` (no tick loop, no labels). Append the two ledger instruments (no attributes):
   - `ledger.notify.listener_up` — a `Gauge` whose observe function reports the last value set; `SetNotifyListenerUp(up bool)` stores 1/0 and calls `Register()` (as `L/src/telemetry.ts:359-362`);
   - `ledger.notify.listener_reconnects` — a `Counter`; `RecordNotifyListenerReconnect(ctx)` adds 1.
   The instrumentation scope follows the Go core (`p.Meter(serviceName())`), not Node's `xstockstrat.ledger`; no alert, dashboard or registry row reads the scope name (grep of `packages/otel`, this session). It is listed under FR-10(p) in Step 16's behavior note.
6. `go.work`: add `./services/xstockstrat-ledger` to the `use` block, keeping the list sorted.
7. `scripts/check-watcher-copies.py`: append `"services/xstockstrat-ledger/internal/config/watchcore.go"` as the **last** entry of group `"go"` (the test indexes entries 0–2).
8. `.jscpd.json`: add `"services/xstockstrat-ledger/internal/config/watchcore.go"` after the marketdata `watchcore.go` line.

**Verification**:
```bash
# BUILD and LINT (§ Common commands), then:
for f in internal/mtls/mtls.go internal/config/watchcore.go internal/telemetry/shutdown.go internal/telemetry/logbridge.go internal/telemetry/hostlabel.go; do
  cmp services/xstockstrat-portfolio/$f services/xstockstrat-ledger/$f || exit 1; done
go build ./services/xstockstrat-ledger/...          # workspace mode: go.work resolves the new module
python3 scripts/check-watcher-copies.py             # "all groups byte-identical"
(cd scripts && uv run --no-sync pytest tests/test_check_watcher_copies.py -q)
node scripts/check-config-wiring.mjs --final        # exit 0: the copied watchcore.go needs no registry entry
# NODE (§ Common commands) still passes
```

---

### Step 2 — test: config, mTLS and telemetry suites

**Status**: `pending`
**Service**: `xstockstrat-ledger`
**Files**:
- `services/xstockstrat-ledger/internal/config/config_test.go` — create
- `services/xstockstrat-ledger/internal/mtls/mtls_test.go` — create
- `services/xstockstrat-ledger/internal/telemetry/otel_test.go` — create
- `services/xstockstrat-ledger/internal/telemetry/hostlabel_test.go` — create
- `services/xstockstrat-ledger/internal/telemetry/shutdown_test.go` — create
- `services/xstockstrat-ledger/internal/telemetry/instruments_test.go` — create
- `services/xstockstrat-ledger/go.mod`, `services/xstockstrat-ledger/go.sum` — modify (only if `go mod tidy` changes them)

**Reviewers**: Service owner — `xstockstrat-ledger` — Append-only invariant (no deletes or updates), event ordering, hypertable partition safety

**Codebase Evidence**:
- `P/internal/config/config_test.go:16,36` (`TestLoadFromEnv_*`), `:101-169` (watcher getters), `:188` `TestResolveEnvironment`, `:217` `TestMustSnapshotWatcher_RejectsNamespacePrefixedKey`; `:207` `TestFactorMap_ReadsRelativeKey` is portfolio-specific.
- `P/internal/mtls/mtls_test.go:131-289` — eight tests (`TestFailClosedWhenEnvAbsent`, handshake, plaintext refused, wrong CA, wrong SAN, three `TestProbe*`); the file imports no `portfolio/internal/...` package (grep, this session).
- `P/internal/telemetry/otel_test.go:49-695` (resource, OTLP/HTTP export, host provider, `TestServerDurationRecordsStatusCode:414` reading `scripts/testdata/rpc-status-vectors.json` `bucket_boundaries_ms` at `:409-411,:488-497`, `TestInitLogsExportFailure:590`, `TestDisabledInstallsNothing:663`); `hostlabel_test.go:109-186`; `shutdown_test.go:12-54`; `instruments_test.go:90-247` (`:190-230` test `LogTickOK`/`TickThrottle`, which Step 1 does not copy).
- Node suites these replace: `L/src/__tests__/configWatcher.test.ts` (5 cases), `mtls.test.ts` (6), `telemetry.test.ts` (7), `telemetry.export.test.ts` (12), `telemetry.hostProvider.test.ts` (4), `telemetryAllowlist.test.ts` (4), `telemetryInstruments.test.ts` (4).
- `L/src/telemetry.ts:87-89` `RPC_DURATION_BUCKETS_MS` equals the vector file's list (design D-17).

**TDD**: `red-green required`

**Covers**: `AC-11, AC-15`

**Instructions**:
1. Port the portfolio test files named above into the same packages under `L/`, replacing the module path and the service name (`portfolio` → `ledger`, port `50052` → `50057`, SAN `xstockstrat-ledger`). Drop `TestFactorMap_ReadsRelativeKey` and the `LogTickOK`/`TickThrottle` tests (their subjects are not in the ledger).
2. Ledger-specific assertions, written first so they fail before Step 1's ledger-specific code is in place (RED), then pass:
   - `LoadFromEnv` defaults: `GRPCPort == "50057"`, `ConfigEndpoint == "xstockstrat-config:50060"`;
   - the `WatchConfig` request carries namespace `ledger` and a `client_id` starting `go-ledger-`;
   - `serviceName()` is `ledger` when `SERVICE_NAME` is unset;
   - `SetNotifyListenerUp(true/false)` exports `ledger.notify.listener_up` = 1/0 and `RecordNotifyListenerReconnect` increments `ledger.notify.listener_reconnects`, both with an empty attribute set; assert the gauge in the weak form "never a newer value than the last set" (`fails.md` 2026-11-10 `signal-map-instrumentation`);
   - `rpc.server.duration` bucket bounds equal `scripts/testdata/rpc-status-vectors.json` (the ported `TestServerDurationRecordsStatusCode`).
3. AC-15 (config gate): in the in-package config test assert `snapshotWaitTimeout == 90*time.Second` and that `WaitForSnapshot` returns an error when its context ends before a snapshot arrives. AC-15 (telemetry never blocks boot): the ported `TestInitLogsExportFailure` and `TestDisabledInstallsNothing`.
4. AC-11 (mTLS): the ported `TestFailClosedWhenEnvAbsent`.
5. The copied suites exercise byte-identical code: record "red N/A — characterization of copied code" for them in the PR body; the RED capture is item 2.
6. C-13: no domain literal is introduced; nothing goes to `internal/testdata`.

**Verification**:
```bash
# BUILD, LINT, COVERAGE (§ Common commands) — total >= 40.0%
(cd services/xstockstrat-ledger && GOWORK=off go test ./internal/config/... ./internal/mtls/... ./internal/telemetry/... -race -count=1 -v | grep -E "^(=== RUN|--- (PASS|FAIL))" | grep -c "^--- PASS")   # > 0, and no "--- FAIL"
```

---

### Step 3 — service: `dbtls` (fail-closed DB TLS) and `event` (pure conversions)

**Status**: `pending`
**Service**: `xstockstrat-ledger`
**Files**:
- `services/xstockstrat-ledger/internal/dbtls/dbtls.go` — create
- `services/xstockstrat-ledger/internal/event/row.go` — create
- `services/xstockstrat-ledger/internal/event/time.go` — create
- `services/xstockstrat-ledger/internal/event/token.go` — create
- `services/xstockstrat-ledger/internal/event/json.go` — create
- `services/xstockstrat-ledger/internal/event/notify.go` — create
- `services/xstockstrat-ledger/go.mod`, `services/xstockstrat-ledger/go.sum` — modify

**Reviewers**: Service owner — `xstockstrat-ledger` — Append-only invariant (no deletes or updates), event ordering, hypertable partition safety

**Codebase Evidence**:
- `L/src/dbTls.ts:9-14` invalid or unset URL → `db-tls: DATABASE_URL is unset or invalid`; `:15-18` more than one `sslmode` → `db-tls: DATABASE_URL sets sslmode more than once`; `:19-26` any key whose lower-case starts with `ssl` and is not exactly `sslmode`, or equals `uselibpqcompat` → `db-tls: DATABASE_URL parameter "<key>" is not allowed; TLS is configured by DATABASE_CA_CERT`; `:27-29` `sslmode=disable` → no TLS; `:30-34` empty CA → `db-tls: DATABASE_CA_CERT is required for a TLS database connection (fail-closed); set it or use sslmode=disable`; `:35-36` TLS with `rejectUnauthorized: true` and the CA.
- pgx v5.9.2 (module cache, read this session): `pgxpool/pool.go:222-226` `NewWithConfig` rejects a config not made by `pgxpool.ParseConfig` (`:361`); `conn.go:155` `pgx.ConnectConfig`; `pgconn/config.go:249-254` a changed `TLSConfig` does not affect `Fallbacks`; `:526-532` `PGSSLMODE`/`PGSSLROOTCERT`/… are read from the environment.
- `L/src/grpc/ledgerServiceImpl.ts:14-16` page-size constants; `:39-45` `parseSequenceToken` (`''` → first page; anything but 1–19 digits ≤ 9223372036854775807 → `invalid page_token`); `:214-218` limit; `:452-455` `toValidDate`; `:462-476` `rowToEvent` (`correlation_id ?? ''`, `metadata ?? {}`, `user_id ?? ''`); `:91-92` `JSON.stringify(req.payload ?? {})` / `(req.metadata ?? {})`; `:74,94-95` `now = new Date()` (millisecond precision) for `recorded_at` and the `occurred_at` fallback.
- `L/migrations/001_ledger_events_hypertable.up.sql:11-22` + `003_events_user_id.up.sql` — the 11 columns `event_id, event_type, source_service, correlation_id, stream_key, payload, metadata, occurred_at, recorded_at, sequence, user_id`; `001:63-84` the NOTIFY payload: `row_to_json(NEW)`, or over 7000 chars the stub `{event_id,event_type,stream_key,sequence,recorded_at}` (no `payload` key).
- `packages/proto/ledger/v1/ledger.proto` `LedgerEvent`: `payload` is `google.protobuf.Struct`, `metadata` is `map<string,string>`, `sequence` is `int64`.
- Design: D-9 (dbtls), D-10 (millisecond helper), D-11/D-19 (JSON walker, typed NOTIFY row, raw payload kept until Send).

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `internal/dbtls/dbtls.go` — the only place a DB connection config is built (D-9):
   - `ConnConfig(databaseURL, caPEM string) (*pgx.ConnConfig, error)` and `PoolConfig(databaseURL, caPEM string) (*pgxpool.Config, error)` (the latter via `pgxpool.ParseConfig`, required by `pool.go:225`), sharing one resolver;
   - apply the five rules in the order of `L/src/dbTls.ts:9-36` with the same error texts; require a `postgres://` or `postgresql://` URL (a keyword DSN is "unset or invalid"); never wrap or log the parse error (it contains the URL);
   - `sslmode=disable` → `TLSConfig == nil` and no fallbacks;
   - otherwise → `sslmode=verify-full` semantics: a `tls.Config` with `RootCAs` from `caPEM` and `ServerName` = the URL host, set on the config **and** on every fallback (or fail if any fallback remains without it); `AppendCertsFromPEM` returning false is an error; a `PGSSL*` environment variable must not change the result;
   - add `TLS(cfg) bool` (or return it) so `main` can log `db-tls: verifying server cert against DATABASE_CA_CERT` (`L/src/index.ts:19-21`).
2. `internal/event/row.go` — `Row` with the 11 columns (`Sequence int64`; `Payload`, `Metadata` as `json.RawMessage`; nullable `CorrelationID`, `UserID`); `Columns` = the 11 names in table order, for explicit `SELECT` lists (D-11, O-9); `ToProto(Row) (*ledgerv1.LedgerEvent, error)` reproducing `rowToEvent` (`:462-476`) with timestamps through the millisecond helper and `payload` via protojson into a `Struct` (a conversion error is returned, D-19).
3. `internal/event/time.go` — `Millis(time.Time) time.Time` (truncate to the millisecond, UTC) and `ValidTime(*timestamppb.Timestamp, fallback time.Time) time.Time` reproducing `toValidDate` (`:452-455`: absent or invalid → fallback), result truncated.
4. `internal/event/token.go` — `DefaultPageSize = 100`, `MaxPageSize = 1000`, `ReplayBatchSize = 1000`, `ExportBatchSize = 1000` (`:12-16`); `PageLimit(requested int32) int` (`:214-218`); `ParsePageToken(string) (seq int64, first bool, err error)` (`:39-45`); `ErrInvalidPageToken` with message `invalid page_token`.
5. `internal/event/json.go` — `StructJSON(*structpb.Struct) string` matching `JSON.stringify` (nil → `{}`; NaN/±Inf → `null`; `-0` → `0`; an unset `Value` kind is dropped inside objects and `null` inside lists) and `MetadataJSON(map[string]string) string` (nil → `{}`).
6. `internal/event/notify.go` — `DecodeNotification(payload string) (row Row, trimmed bool, recordedAtText string, err error)`: an integer-safe decode (`Sequence int64`), `trimmed` when the JSON has no `payload` key, `recordedAtText` = the stub's `recorded_at` string unchanged (it is the resolve's `$2::timestamptz`, `L/src/services/eventRowResolver.ts:32-33`).

**Verification**:
```bash
# BUILD and LINT (§ Common commands)
```

---

### Step 4 — test: `dbtls` rules and guard, `event` conversions, shared fixtures

**Status**: `pending`
**Service**: `xstockstrat-ledger`
**Files**:
- `services/xstockstrat-ledger/internal/dbtls/dbtls_test.go` — create
- `services/xstockstrat-ledger/internal/dbtls/guard_test.go` — create
- `services/xstockstrat-ledger/internal/event/row_test.go` — create
- `services/xstockstrat-ledger/internal/event/time_test.go` — create
- `services/xstockstrat-ledger/internal/event/token_test.go` — create
- `services/xstockstrat-ledger/internal/event/json_test.go` — create
- `services/xstockstrat-ledger/internal/event/notify_test.go` — create
- `services/xstockstrat-ledger/internal/testdata/events.go` — create
- `services/xstockstrat-ledger/go.mod`, `services/xstockstrat-ledger/go.sum` — modify (only if `go mod tidy` changes them)

**Reviewers**: Service owner — `xstockstrat-ledger` — Append-only invariant (no deletes or updates), event ordering, hypertable partition safety

**Codebase Evidence**:
- `L/src/__tests__/dbTls.test.ts` (9 cases) and the pure-helper cases of `L/src/__tests__/ledgerServiceImpl.test.ts` (`parseSequenceToken`, `toSeq`, `toValidDate`, `rowToEvent`).
- `L/src/__tests__/fixtures/ledgerEvents.ts` (`makeEventRow`, `LARGE_PAYLOAD` = 8000 chars serialized, `toTrimmedStub`, `TRIMMED_RECORDED_AT`) and its catalog `L/src/__tests__/fixtures/INVENTORY.md`.
- Go fixture home precedent: `P/internal/testdata/` (`ledger.go`, `marks.go`, `offline_pnl.go`; no catalog file); `docs/patterns/test-data-inventory.md:82` (Go row).
- `services/xstockstrat-ui/src/lib/dbTlsPlatformGuard.test.ts:186-207` — the guard the ledger leaves in Step 15 ("ledger wires the Pool and the LISTEN client from dbConn", the two `ssl:` allow-list entries); D-9 replaces it with a Go guard.

**TDD**: `red-green required`

**Covers**: `AC-2, AC-3, AC-11`

**Instructions**:
1. `dbtls_test.go` — table tests, one per rule of `L/src/dbTls.ts:9-36` with the exact error text, ported from `dbTls.test.ts`; plus D-9's hardening cases: keyword DSN rejected; `SSLMODE=require` (upper-case key) rejected by the `ssl*` rule; a multi-host URL has `RootCAs` on every fallback; a non-PEM CA fails; `t.Setenv("PGSSLMODE", "disable")` and `PGSSLROOTCERT` do not weaken a TLS URL; the error for a URL holding a password never contains the password. AC-11: TLS URL with an empty CA returns the fail-closed error.
2. `guard_test.go` — walks the non-test `.go` files of `L/` and fails on any `TLSConfig`, `InsecureSkipVerify`, `pgx.Connect(` or `pgxpool.New(` outside `internal/dbtls/` (D-9's list; none occurs in the files Step 1 copied — grep, this session). Include a self-test that the scanner flags a sample line (so an empty scan cannot pass).
3. `token_test.go` — AC-3: `""` → first page; `"11"` → 11; `"abc"`, `"-1"`, a 20-digit string and `9223372036854775808` → `ErrInvalidPageToken`; `PageLimit(0) = 100`, `PageLimit(2) = 2`, `PageLimit(5000) = 1000`.
4. `time_test.go` — AC-2: `Millis` zeroes everything below the millisecond; `ValidTime(nil, fb)` and an invalid timestamp return `fb` truncated.
5. `json_test.go` — the `JSON.stringify` cases of step 3.5; `row_test.go` — `ToProto` defaults (`correlation_id`, `metadata`, `user_id`), millisecond timestamps, `int64` sequence above 2^53 kept exact (FR-10(k)), an invalid payload returns an error; `notify_test.go` — full row vs trimmed stub, `recordedAtText` kept verbatim with microseconds, sequence above 2^53, malformed JSON → error.
6. C-13: `internal/testdata/events.go` ports `ledgerEvents.ts` (`MakeEventRow(overrides)`, `LargePayload`, `TrimmedStub(row)`, `TrimmedRecordedAt`); it has consumers in Steps 4, 6, 8 and 10, so it is created here rather than inline. No other domain literal is declared twice.

**Verification**:
```bash
# BUILD, LINT, COVERAGE (§ Common commands) — total >= 40.0%
(cd services/xstockstrat-ledger && GOWORK=off go test ./internal/dbtls/... ./internal/event/... -race -count=1 -v | grep -c "^--- PASS")   # > 0, no "--- FAIL"
grep -rn "func MakeEventRow\|LargePayload =" --include="*.go" services/xstockstrat-ledger | grep -v "internal/testdata/"   # no output: one declaration site
```

---

### Step 5 — service: `repository` (pool, append, query, get, replay, export)

**Status**: `pending`
**Service**: `xstockstrat-ledger`
**Files**:
- `services/xstockstrat-ledger/internal/repository/pool.go` — create
- `services/xstockstrat-ledger/internal/repository/events.go` — create
- `services/xstockstrat-ledger/internal/repository/export.go` — create
- `services/xstockstrat-ledger/go.mod`, `services/xstockstrat-ledger/go.sum` — modify

**Reviewers**: Service owner — `xstockstrat-ledger` — Append-only invariant (no deletes or updates), event ordering, hypertable partition safety

**Codebase Evidence**:
- `P/internal/repository/pool.go:15-35` — `defaultMaxConns`, `DB_POOL_MAX` parsed with `strconv.Atoi`, used only when `err == nil && n > 0`. `L/src/index.ts:31-38` — pool `max: parseInt(process.env.DB_POOL_MAX ?? '1', 10)`, then `SELECT 1`.
- `T/internal/repository/trading_repo.go:19,41` — `dbQuerier` interface and `NewTradingRepoWithDB(db dbQuerier)` (the pgxmock seam); `pgxmock.NewPool()` with `ExpectBegin`/`ExpectCommit` is the in-repo usage (`P/internal/repository/fill_apply_repo_test.go:64,80`).
- `L/src/grpc/ledgerServiceImpl.ts:80-97` insert SQL (10 columns, no `sequence` — LEDGER-4) and parameter order, `RETURNING sequence, recorded_at`; `:100-110` plain path; `:112-160` idempotent path (claim `:118-123`, `ROLLBACK` then lookup on the same connection `:125-134` — LEDGER-1, missing event `:135-137`, insert + `COMMIT` `:149-152`); `:179-211` query conditions in order (`stream_key`, `event_type`, `source_service`, `occurred_at >=`, `occurred_at <=`, `sequence >=` when `from_sequence` is non-zero, `user_id =` when `owner_only`, `sequence > $n::bigint` for the token); `:219-225` `ORDER BY sequence ASC LIMIT limit+1`; `:310-313` `SELECT COALESCE(MAX(sequence), 0)`; `:317-329` replay batch SQL; `:358-361` get by `event_id`; `:403-409` export SQL (`user_id = $1 AND occurred_at BETWEEN $2 AND $3`, optional `event_type = ANY($4)`, `ORDER BY sequence ASC`); `:431-444` export on a dedicated client, closed in `finally`.
- Design: D-3, D-5, D-11 (explicit columns), D-13, D-15 (`context.WithoutCancel`), F-06 (pool 1 + listener).
- `docs/roadmap/ledger/fails.md` 2026-11-04 `offline-account-full-pnl`: JSON bound as `[]byte` reaches a JSONB column as `bytea`; bind a `string`.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `pool.go` — `NewPool(ctx, cfg *pgxpool.Config) (*pgxpool.Pool, error)`: `MaxConns` = `DB_POOL_MAX` when it parses to an integer > 0, else **1** (FR-10(l): empty, `0` and unparsable yield 1); no `DB_PGBOUNCER` handling (the ledger is a direct service). `cfg` comes only from `dbtls.PoolConfig`.
2. `events.go` — `EventRepo` with `NewEventRepo(pool)` and `NewEventRepoWithDB(db)` over a small interface (the `T/…/trading_repo.go:19` pattern). Every `SELECT` lists `event.Columns`; JSON parameters are Go `string`s.
   - `Append(ctx, in) (eventID string, sequence int64, recordedAt time.Time, err error)` — plain insert (`:80-84`), acquire and execute under `context.WithoutCancel(ctx)` (D-15);
   - idempotent path when the key is non-empty — one acquired connection: `BEGIN` → claim → no row: `ROLLBACK`, lookup **on that connection**, missing → `ErrIdempotentEventMissing` (text `idempotency key present but its event was not found`); else insert → `COMMIT`; on error roll back. Write the statement sequence in a function that takes the connection as an interface so pgxmock can drive it. Under `WithoutCancel` (D-15);
   - `Query(ctx, filter) ([]event.Row, error)` — conditions and order of `:179-211`, `LIMIT limit+1`; `Get(ctx, eventID) (*event.Row, error)`; `MaxSequence(ctx) (int64, error)`; `ReplayBatch(ctx, streamKey, eventType string, after, bound int64, limit int) ([]event.Row, error)` (`:317-329`, rows fully read before return). These acquire under `ctx` and execute under `WithoutCancel` (D-13);
   - database error text: expose a helper returning `PgError.Message` for a server error, else `err.Error()` (D-12, FR-10(c)).
3. `export.go` — `Export(ctx, cfg *pgx.ConnConfig, q ExportQuery, emit func([]event.Row) error) error`: `pgx.ConnectConfig` (never the pool — LEDGER-5), the SQL of `:403-409`, iterate `pgx.Rows` and call `emit` per `event.ExportBatchSize` rows and for the final partial page; stop when `emit` fails or `ctx` ends (FR-10(d)); close the connection on every path. No `DECLARE CURSOR` (R-1).
4. `occurred_at`/`recorded_at` written by `Append` are the values the caller passes (already millisecond-truncated by `event`); the repository does not read the clock.

**Verification**:
```bash
# BUILD and LINT (§ Common commands)
grep -n "SELECT \*" services/xstockstrat-ledger/internal/repository/*.go    # no output
```

---

### Step 6 — test: `repository` unit suite and real-Postgres suite

**Status**: `pending`
**Service**: `xstockstrat-ledger`
**Files**:
- `services/xstockstrat-ledger/internal/repository/pool_test.go` — create
- `services/xstockstrat-ledger/internal/repository/events_test.go` — create
- `services/xstockstrat-ledger/internal/repository/dbtest_helpers_test.go` — create
- `services/xstockstrat-ledger/internal/repository/events_dbtest_test.go` — create
- `services/xstockstrat-ledger/internal/repository/export_dbtest_test.go` — create
- `services/xstockstrat-ledger/go.mod`, `services/xstockstrat-ledger/go.sum` — modify

**Reviewers**: Service owner — `xstockstrat-ledger` — Append-only invariant (no deletes or updates), event ordering, hypertable partition safety

**Codebase Evidence**:
- `T/internal/repository/dbtest_helpers_test.go:1` `//go:build dbtest`; `:26-34` `testPool` — `t.Fatal` when the URL env is unset under `CI=true`, else `t.Skip`; `:39` `lock_timeout`.
- `L/src/__tests__/db/queryPagination.db.test.ts:110` ("AC-1: the page-token walk returns every seeded row exactly once, ascending, ownerOnly-scoped"), `:143` ("AC-5: concurrent replays over a one-connection pool do not starve AppendEvent"); env `LEDGER_DB_TEST_URL` (`.github/workflows/ci.yml:1103`).
- `L/migrations/001_ledger_events_hypertable.up.sql:47-60` `deny_mutation` triggers: seeded `ledger.events` rows cannot be deleted.
- D-22: DB tests run with `-p 1`, never `t.Parallel()`.

**TDD**: `red-green required`

**Covers**: `AC-1, AC-3, AC-4, AC-17`

**Instructions**:
1. `pool_test.go` — `DB_POOL_MAX` unset, `""`, `"0"`, `"abc"`, `"-2"` → `MaxConns == 1`; `"3"` → 3.
2. `events_test.go` (pgxmock) — the emitted SQL and bind list for: the plain insert (10 columns, no `sequence`; payload and metadata bound as `string`, asserted by Go type); each `Query` filter combination incl. `owner_only` with an empty caller and the token as `$n::bigint`; `LIMIT limit+1`; `ReplayBatch`; and the idempotent sequence `BEGIN` → claim → `ROLLBACK` → lookup (duplicate) and `BEGIN` → claim → insert → `COMMIT` (first use); lookup miss → `ErrIdempotentEventMissing`.
3. `dbtest_helpers_test.go` (`//go:build dbtest`) — `testPool(t)` after the trading helper, reading `LEDGER_DB_TEST_URL` and building the pool through `dbtls.PoolConfig(url, "")`. No cleanup of `ledger.events` is possible: every test scopes its rows by a per-run unique `stream_key`/`user_id`/idempotency key.
4. `events_dbtest_test.go` —
   - AC-1: two `Append` calls with one idempotency key and different payloads return the same `event_id` and `sequence`; exactly 1 event row and 1 key row exist; run at pool size 1 with a 5 s guard so a second-connection lookup would fail the test (LEDGER-1);
   - AC-3: the keyset walk over 3+ seeded rows with page size 2 returns each row once, ascending, `owner_only`-scoped (port of `queryPagination.db.test.ts:110`);
   - AC-4: `Get` of an unknown UUID returns no row; `Get("not-a-uuid")` returns an error;
   - port of `:143`: concurrent `ReplayBatch` walks at pool size 1 do not starve an `Append` (bounded wait);
   - AC-17 (`TestAppend_AbandonedCallerStillStored`, RED first): hold the only pooled connection for 2 s, call `Append` with a context that expires after 500 ms, release; the row with `stream_key` `order:late-<run>` exists afterwards;
   - stored `occurred_at`/`recorded_at` round-trip with zero sub-millisecond digits; a payload with nested objects round-trips through JSONB to `event.ToProto`.
5. `export_dbtest_test.go` — `Export` returns only the caller's rows in sequence order, in pages of ≤ 1000, on a connection that is not the pool (the pool's single connection is held for the whole export); an `emit` error stops the read and closes the connection.
6. C-13: event rows come from `internal/testdata` (`MakeEventRow`, `LargePayload`); no second inline copy.

**Verification**:
```bash
# BUILD, LINT, COVERAGE and DBTEST (§ Common commands) — coverage total >= 40.0%
(cd services/xstockstrat-ledger && CI=true GOWORK=off go test -tags dbtest -race -count=1 -p 1 -run 'TestAppend_AbandonedCallerStillStored' -v ./internal/repository/... | grep -c "^--- PASS")   # 1
grep -rn "t.Parallel()" services/xstockstrat-ledger/internal/repository/   # no output
```

---

### Step 7 — service: `notifier` (listener loop, fan-out, stream state machine) and its pgx connection

**Status**: `pending`
**Service**: `xstockstrat-ledger`
**Files**:
- `services/xstockstrat-ledger/internal/notifier/notifier.go` — create
- `services/xstockstrat-ledger/internal/notifier/stream.go` — create
- `services/xstockstrat-ledger/internal/repository/listenconn.go` — create
- `services/xstockstrat-ledger/internal/config/config.go` — modify
- `scripts/config-wiring.json` — modify
- `services/xstockstrat-ledger/go.mod`, `services/xstockstrat-ledger/go.sum` — modify (only if `go mod tidy` changes them)

**Reviewers**: Service owner — `xstockstrat-ledger` — Append-only invariant (no deletes or updates), event ordering, hypertable partition safety

**Codebase Evidence**:
- `L/src/services/eventNotifier.ts:8-10` log the 1st and every 10th failure; `:57-58` channel `ledger_stream_all`, reconnect delay 2000 ms; `:63-65` `start` never throws; `:96-153` connect: `LISTEN`, gauge up (`:120`), failures reset (`:121`), reconnect counter only when previously connected (`:122-124`), log `notify listener connected` (`:125`), queue emptied (`:127`), `onReconnect` broadcast only when `reconnected` (`:128-137`); failure log `notify listener connect failed, retrying` with `consecutive_failures` (`:139-145`); `:104-107` `notify listener error, reconnecting`; `:155-163` gauge down and one retry timer; `:165-180` dispatch (malformed JSON ignored; matching subscribers snapshotted at arrival, `:178`); `:182-190` filter by `stream_key`/`event_type`; `:202-272` ordered drain: full rows fan out, a trimmed row with no matching subscriber is dropped (`:217-220`), resolve on the listener client, not found → message `ledger event <id> not found while resolving trimmed notification`, error → `ledger event <id> could not be resolved: <text>` (`:238-240`), matching subscribers removed then signalled (`:241-248`), warn `trimmed row resolve failed` with `eventId, sequence, reason (not_found|timeout|error), elapsedMs, queueDepth` (`:249-257`), client-side timeout closes the listener (`:258-262`).
- `L/src/services/eventRowResolver.ts:6` key `stream.resolve_timeout_ms`; `:8,12-15` default 2000, `≤ 0`/non-finite → 2000; `:21-28` `SET statement_timeout = <ms>` only when the value changed, under a 2× client bound; `:29-37` `SELECT … WHERE event_id = $1 AND recorded_at = $2::timestamptz` with the stub's `recorded_at` text; `:40-47` the listener connection opens with `statement_timeout` already set.
- `L/src/grpc/ledgerServiceImpl.ts:254-255` `maxSeq` seeded `from_sequence - 1` (0 when `from_sequence` is 0); `:267-293` subscribe before replay; `:310-337` bound then 1000-row batches; `:349-353` flush deduped by sequence, then live; `:277-284` reconnect ends the call OK; `:285-292` gap ends it with code 13 (not found) or 14.
- `P/internal/config/config.go:105-115` — a typed getter on `*Watcher` reading with an inline default (`w.GetString(FactorMapKey, "{}")`), registered as `"services/xstockstrat-portfolio/internal/config/config.go:w": "portfolio"` (`scripts/config-wiring.json:126`).
- `scripts/config-wiring.json:108` — the Node reader `…/src/services/eventRowResolver.ts:config` → `ledger`. `scripts/check-config-wiring.mjs:266` `GETTER_RE.go`, `:462-463` scans `services/<svc>/**/*.go` minus `_test.go`.
- pgx v5.9.2: `conn.go:155` `ConnectConfig`; `conn.go:274-275` `OnNotification`; `conn.go:415` `WaitForNotification`.
- Step 1's `telemetry.SetNotifyListenerUp` / `RecordNotifyListenerReconnect`; Step 3's `event.DecodeNotification`, `event.Row`.
- Design: D-4, D-6, D-7, D-19, D-20, D-21 (the state machine lives in the counted package; `service` only maps results to statuses), R-2 (unbounded FIFO kept), R-3, R-4.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `internal/config/config.go` — add `StreamResolveTimeoutKey = "stream.resolve_timeout_ms"` and `func (w *Watcher) StreamResolveTimeoutMs() int`: `w.GetInt(StreamResolveTimeoutKey, 2000)`, `≤ 0` → 2000 (`eventRowResolver.ts:12-15`). Read on every call (F-07, PLAT-6). **Config-key contract (C-05, unchanged key):** namespace `ledger`, key `stream.resolve_timeout_ms`, `value_type` int, code default 2000, reader `services/xstockstrat-ledger/internal/config/config.go:StreamResolveTimeoutMs`, seed config migration `033_ledger_stream_resolve_timeout`, live mechanism: read per resolve and per listener connect.
2. `scripts/config-wiring.json` — add receiver `"services/xstockstrat-ledger/internal/config/config.go:w": "ledger"` (sorted position, before the `…/xstockstrat-ledger/src/…` entries). Leave the Node entries (`:48,:107,:108`) in place.
3. `internal/notifier/notifier.go` —
   - `Filter{StreamKey, EventType string}` (empty = any, `eventNotifier.ts:182-190`);
   - `Conn` interface: `Listen(ctx, channel)`, `Wait(ctx)` (blocks until the connection has delivered notifications or failed), `Resolve(ctx, eventID, recordedAtText string, timeoutMs int) (*event.Row, error)`, `Close(ctx)`; `Dial func(ctx, onNotify func(payload string)) (Conn, error)` — the connection calls `onNotify` at arrival, including while a resolve is running (D-4);
   - `Notifier` with `New(dial, resolveTimeoutMs func() int)`, `Start(ctx)` (one connect attempt; never returns an error for a failed connect — D-20), `Subscribe(Filter) *Subscription`, `Stop()`;
   - one goroutine owns the connection and the queue; `Subscribe`, matching and the reconnect broadcast share one mutex; reconnect after a fixed 2000 ms; log and instrument transitions exactly as the Node lines cited above (same message texts and field names); the reconnect broadcast only after a previous successful connect (the missing first-connect resync is preserved, D-20);
   - each `Subscription` has one unbounded FIFO (mutex + slice + wake channel) and one terminal value; the first terminal wins and later appends are dropped (D-6, D-7);
   - a trimmed row resolves inline through `Conn.Resolve` under a context of 2× the timeout: `nil, nil` → gap `NotFound`; SQLSTATE `57014` → gap unavailable, connection kept; expiry of the 2× context → gap unavailable and the connection is closed, which reconnects and ends every stream OK (LEDGER-8); on connection loss the queue is drained before sleeping — full rows fan out, every queued trimmed row gives its matching subscribers a gap `notify listener not connected` (D-20).
4. `internal/notifier/stream.go` (D-21) — `Replayer` interface (`MaxSequence(ctx)`, `ReplayBatch(ctx, Filter, after, bound int64, limit int)`), `GapError{NotFound bool, Message string}`, and `Stream(ctx, n *Notifier, r Replayer, f Filter, from int64, send func(event.Row) error) error`: subscribe → `MaxSequence` → batches of `event.ReplayBatchSize`, each fully returned before any `send` → drain the FIFO skipping `sequence <= last delivered` (seed `from - 1`, 0 when `from` is 0). Returns `nil` on reconnect, `*GapError`, the replay error, the `send` error or `ctx.Err()`. A terminal seen before replay reaches the bound returns at once and discards the FIFO; after replay a reconnect delivers the rows already queued then returns `nil`, a gap delivers the rows queued before it then returns the `GapError` (D-7, FR-10(e)). The request context is checked between batches. Always unsubscribes.
5. `internal/repository/listenconn.go` — `DialListener(cfg *pgx.ConnConfig, timeoutMs func() int) notifier.Dial`: `pgx.ConnectConfig` on a copy of `cfg` with `OnNotification` forwarding the payload and the session `statement_timeout` set at connect (`eventRowResolver.ts:40-47`); `Resolve` runs `SET statement_timeout = <ms>` only when the value changed, then the PK read of `:29-37` with `event.Columns` and the stub's `recorded_at` text. Single statements only — never a transaction (LEDGER-8). `cfg` comes only from `dbtls.ConnConfig`.

**Verification**:
```bash
# BUILD and LINT (§ Common commands), then:
node scripts/check-config-wiring.mjs --final      # exit 0, no ":unattributed" line for xstockstrat-ledger
grep -n '"services/xstockstrat-ledger/internal/config/config.go:w": "ledger"' scripts/config-wiring.json   # 1 hit
grep -rn "Begin(" services/xstockstrat-ledger/internal/repository/listenconn.go   # no output
```

---

### Step 8 — test: `notifier` and stream state machine

**Status**: `pending`
**Service**: `xstockstrat-ledger`
**Files**:
- `services/xstockstrat-ledger/internal/notifier/notifier_test.go` — create
- `services/xstockstrat-ledger/internal/notifier/stream_test.go` — create
- `services/xstockstrat-ledger/internal/notifier/fakes_test.go` — create
- `services/xstockstrat-ledger/internal/config/config_test.go` — modify
- `services/xstockstrat-ledger/internal/repository/listenconn_dbtest_test.go` — create

**Reviewers**: Service owner — `xstockstrat-ledger` — Append-only invariant (no deletes or updates), event ordering, hypertable partition safety

**Codebase Evidence**:
- Node suites ported here: `L/src/__tests__/eventNotifier.test.ts` (22 cases), `eventRowResolver.test.ts` (12), `streamResolveWired.test.ts` (4), `db/streamResolve.db.test.ts:99` ("AC-1: a trimmed live event round-trips to the full row and equals GetEvent; one chunk, one row"), `:165` ("an unresolved stub ends the stream non-OK and a replay from it recovers both rows full"), `:202` ("AC-9: a resolve past statement_timeout ends only the matching stream (code 14) within 2B").
- Durable rules these preserve: `L/acceptance/fix-ledger-trimmed-notify-payload.feature` (`@AC-1..9 @248`), `L/acceptance/signal-map-instrumentation.feature` (`@AC-27,40 @294`: gauge, counter, warn on 1st/10th/20th, 2000 ms retry).
- Debate O-1 / D-7: reconnect or gap during replay must not deliver a later queued row. D-22: a DB test terminates only its own listener's backend PID.

**TDD**: `red-green required`

**Covers**: `AC-5, AC-6, AC-7, AC-8, AC-9, AC-18`

**Instructions**:
1. `fakes_test.go` — a scripted `Conn`/`Dial` (connect failures, notifications, resolve results, drops) and a fake `Replayer`; a clock seam for the 2000 ms retry so tests do not sleep.
2. `stream_test.go` — RED first for the two O-1 cases:
   - AC-18 `TestStream_ReconnectDuringReplayEndsWithoutLaterRows`: 2500 rows, the subscriber has received 1000, a reconnect is broadcast and a new row is queued before the next batch → `Stream` returns `nil`, the new row is not delivered, and the last delivered sequence is lower than every undelivered one;
   - `TestStream_GapDuringReplayEndsAtOnce`: a gap before the bound returns the `GapError` and discards the FIFO;
   - AC-5: rows 1–5 exist, `from = 3`, row 6 arrives during replay and again live → delivered exactly `3,4,5,6`; `from = 0` tails live only;
   - AC-8: reconnect after replay delivers already-queued rows, then `nil`; a gap after replay delivers rows queued before it, then the `GapError`; a `send` error and a cancelled context end the stream and unsubscribe; `ReplayBatch` is never called while a `send` is in flight.
3. `notifier_test.go` — ports of the 22 + 12 + 4 Node cases, including:
   - AC-6: a trimmed notification is resolved and the subscriber receives the full row, in NOTIFY order relative to full rows around it;
   - AC-7: an unresolvable trimmed row for `order:big` gives S1 a `GapError{NotFound: true}` whose message contains `not found while resolving trimmed notification`, and S2 on `order:other` stays subscribed and keeps receiving;
   - SQLSTATE `57014` → unavailable gap, connection kept; expiry of the 2× bound → connection closed, every subscriber ends via reconnect; resolve receives the stub's `recorded_at` text and the current timeout;
   - AC-9: S1 never drains its FIFO, S2 does; 100 rows fan out and S2 has all 100 well inside 5 s;
   - first connect sends no reconnect broadcast; a later one does; the gauge and counter move at the Node transitions; failures are logged on the 1st, 10th and 20th; `Start` returns without error when the first dial fails; queued trimmed rows at connection loss give `notify listener not connected`.
4. `config_test.go` — add `StreamResolveTimeoutMs`: stored 500 → 500; unset → 2000; `0` and `-5` → 2000; a changed snapshot is seen on the next call (no caching).
5. `listenconn_dbtest_test.go` (`//go:build dbtest`) — ports of the three `streamResolve.db.test.ts` cases against the real trigger: a `LargePayload` append arrives trimmed and resolves to the full row (one PK read); a stub whose row cannot be found ends the matching stream and a replay from that sequence recovers the rows; a resolve past `statement_timeout` ends only the matching stream within 2× the bound. Terminate only this test's own listener backend (`pg_terminate_backend` of the PID the connection reports) to exercise reconnect.
6. C-13: rows and stubs from `internal/testdata`.

**Verification**:
```bash
# BUILD, LINT, COVERAGE and DBTEST (§ Common commands) — coverage total >= 40.0%
(cd services/xstockstrat-ledger && GOWORK=off go test ./internal/notifier/... -race -count=1 -run 'TestStream_ReconnectDuringReplayEndsWithoutLaterRows|TestStream_GapDuringReplayEndsAtOnce' -v | grep -c "^--- PASS")   # 2
(cd services/xstockstrat-ledger && GOWORK=off go test ./internal/notifier/... -race -count=5)   # no flake across 5 runs
```

---

### Step 9 — service: gRPC `service` and `cmd/server`

**Status**: `pending`
**Service**: `xstockstrat-ledger`
**Files**:
- `services/xstockstrat-ledger/internal/service/ledger.go` — create
- `services/xstockstrat-ledger/internal/service/streams.go` — create
- `services/xstockstrat-ledger/cmd/server/main.go` — create
- `scripts/config-wiring.json` — modify
- `services/xstockstrat-ledger/go.mod`, `services/xstockstrat-ledger/go.sum` — modify

**Reviewers**: Service owner — `xstockstrat-ledger` — Append-only invariant (no deletes or updates), event ordering, hypertable partition safety

**Codebase Evidence**:
- `packages/proto/ledger/v1/ledger.proto` — `LedgerService` with `AppendEvent`, `QueryEvents`, `StreamEvents` (server stream of `LedgerEvent`), `GetEvent`, `ExportEvents` (server stream of `ExportEventsResponse`); `go_package … ledger/v1;ledgerv1`; Go stubs exist (`packages/proto/gen/go/ledger/v1/ledger_grpc.pb.go`).
- `L/src/grpc/ledgerServiceImpl.ts`: `:73-78` server UUIDv4 and owner precedence (request `user_id`, else `x-user-id`, else NULL); `:104` response `{eventId, sequence, recordedAt}`; `:106-107,:156-157` log `appendEvent failed` and code 13 `Internal error: <text>`; `:136` code 13 `idempotency key present but its event was not found`; `:140-144` log `appendEvent deduplicated`; `:169-174` code 3 `invalid page_token`; `:227-235` `hasMore`, `next_page_token` = last sequence as decimal, `total_count` = page length; `:238` code 13 with the bare error text; `:249-251` notifier absent; `:363` code 5 `Event <id> not found`; `:368` code 13; `:378-380` code 9 `ledger export is disabled`; `:384-392` window (`start` default epoch 0, `end` default now, span in days `>` max → code 3 `window exceeds ledger.export.max_window_days`); `:395` caller = `x-user-id` or `""`; `:398-401` comma-split, trimmed, non-empty types; `:413` one message per page; `:417-418` log `exportEvents failed`, code 13 `Internal error: <text>`.
- product-spec FR-10(a): stream failures are delivered as statuses — replay failure → INTERNAL with the database error text; notifier absent → INTERNAL `event notifier not configured`; gap → INTERNAL (not found) / UNAVAILABLE.
- `L/src/index.ts:17-65` boot order (DB TLS resolve `:18`, config snapshot `:27-28`, pool + `SELECT 1` `:31-38`, notifier `:43-46`, bind `:54-65`) and log texts (`Config snapshot received`, `Database connected`, `Event notifier started`, `Ledger gRPC service listening on port <n>`); `:67-81` shutdown: flush in parallel, force after 5000 ms.
- `P/cmd/server/main.go:31-33,129-137` `healthcheck` subcommand over `mtls.Probe(ctx, "127.0.0.1:"+port, "<SAN>")`; `:38-54` slog JSON + `telemetry.Init` (failure only warns) + `WrapLogHandler`; `:91-105` `mtls.ServerConfig`, `grpc.StatsHandler(otelgrpc.NewServerHandler())`, `KeepaliveParams{MaxConnectionIdle: 60s, Time: 30s, Timeout: 10s}`; `:107-109` health service and reflection; `:113-121` `hs.Shutdown()` then `telemetry.StopServer(forceFlush, GracefulStop, Stop, 2*time.Second, 3*time.Second)`.
- grpc-go v1.83.2 `keepalive/keepalive.go:91-99` `EnforcementPolicy{MinTime (default 5 min), PermitWithoutStream (default false)}`; clients ping every 30 s without a stream (`P/internal/config/watchcore.go:25-29`).
- `scripts/config-wiring.json:107` — the Node reader `…/src/grpc/ledgerServiceImpl.ts:this.config` → `ledger`; `:128` the shape `"…/portfolio_service.go:s.cfg": "portfolio"`.
- Design: D-1 (`service` implements `LedgerServiceServer` directly), D-8, D-12, D-13, D-15, D-19, R-5 (no `MaxConnectionIdle`).

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `internal/service/ledger.go` — `Server` embedding `ledgerv1.UnimplementedLedgerServiceServer`, built by `New(repo, export, cfg *config.Watcher, n *notifier.Notifier, now func() time.Time)`: `repo` is a small interface over the `EventRepo` methods it calls and `export` a function bound to `repository.Export` and the `dbtls` connection config (so tests inject pgxmock-backed or fake implementations).
   - `AppendEvent` — UUIDv4 `event_id`; `recorded_at = event.Millis(now())`; `occurred_at = event.ValidTime(req.OccurredAt, recorded_at)`; owner per `:76-78` reading `x-user-id` from incoming metadata; `event.StructJSON` / `event.MetadataJSON`; codes and texts of `:104-107,:136,:156-157`; logs `appendEvent failed` / `appendEvent deduplicated` with the Node field names. The handler does not abandon the write when the caller's context ends (D-15).
   - `QueryEvents` — `event.ParsePageToken` → code 3 `invalid page_token`; `event.PageLimit`; `owner_only` → caller from `x-user-id` (empty matches nothing, LEDGER-6); response per `:227-235`; failure → code 13 with the database error text.
   - `GetEvent` — `:356-369` codes and texts.
2. `internal/service/streams.go` —
   - `StreamEvents` — `notifier.Stream` on the handler goroutine with `send` = `event.ToProto` + `stream.Send` (a conversion error ends the stream INTERNAL, D-19); map the result: `nil` → OK; `*GapError` → INTERNAL when `NotFound`, else UNAVAILABLE, with its message; replay error → INTERNAL with the database error text; no notifier → INTERNAL `event notifier not configured`; context errors pass through.
   - `ExportEvents` — `s.cfg.GetBool("export.enabled", true)` false → FAILED_PRECONDITION `ledger export is disabled`; window per `:384-392` with `s.cfg.GetInt("export.max_window_days", 365)` → INVALID_ARGUMENT `window exceeds ledger.export.max_window_days`; caller and types per `:395-401`; the injected `export` function (`repository.Export`), one `ExportEventsResponse` per page; failure → log `exportEvents failed`, INTERNAL `Internal error: <text>`. Both keys are read on every call (F-07).
   - **Config-key contract (C-05, unchanged keys):** namespace `ledger`; `export.enabled` (bool, code default `true`, seed config migration `022_ledger_export_keys`) and `export.max_window_days` (int, code default `365`, same migration); reader `services/xstockstrat-ledger/internal/service/streams.go:ExportEvents`; live mechanism: read per call from the watcher.
3. `scripts/config-wiring.json` — add receiver `"services/xstockstrat-ledger/internal/service/streams.go:s.cfg": "ledger"`.
4. `cmd/server/main.go` —
   - `main`: `healthcheck` subcommand first (`mtls.Probe`, SAN `xstockstrat-ledger`, 3 s), else `os.Exit` on `run(ctx)`'s result;
   - `run(ctx context.Context) error`, in this order: slog JSON + `telemetry.Init` (failure warns, never returns) → `config.LoadFromEnv` → `dbtls.PoolConfig`/`ConnConfig` from `DATABASE_URL` + `DATABASE_CA_CERT` (error returned **before** anything connects; log `db-tls: verifying server cert against DATABASE_CA_CERT` when TLS) → `config.NewWatcher(endpoint, "ledger", env)` (mTLS material is loaded here; error returned) → `WaitForSnapshot` → `repository.NewPool` + `SELECT 1` → `notifier.New(repository.DialListener(connCfg, w.StreamResolveTimeoutMs), w.StreamResolveTimeoutMs)` and `Start` → `mtls.ServerConfig` → `net.Listen` on `GRPC_PORT` → serve. The port is bound only after the snapshot, the DB check and the first listener attempt (D-8);
   - server options: mTLS creds; `grpc.StatsHandler(otelgrpc.NewServerHandler())`; package-level `keepaliveEnforcement = keepalive.EnforcementPolicy{MinTime: 10 * time.Second, PermitWithoutStream: true}` and `keepaliveParams = keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 10 * time.Second}` (no `MaxConnectionIdle`, R-5); the gRPC health service; **no** reflection and no interceptor;
   - shutdown on SIGINT/SIGTERM: log `Shutting down ledger service...`, `hs.Shutdown()`, `telemetry.StopServer(forceFlush, GracefulStop, Stop, 2*time.Second, 3*time.Second)`, then stop the notifier and close the pool without blocking on it (D-13).
5. Header propagation (step-constraints §B): the ledger adds no outbound per-request gRPC call — its only client is the `WatchConfig` stream opened at boot by `config.NewWatcher` — so no propagation mechanism applies (PLAT-4; `docs/patterns/header-propagation.md:167`).

**Verification**:
```bash
# BUILD and LINT (§ Common commands), then:
node scripts/check-config-wiring.mjs --final      # exit 0, no ":unattributed" line for xstockstrat-ledger
grep -n '"services/xstockstrat-ledger/internal/service/streams.go:s.cfg": "ledger"' scripts/config-wiring.json   # 1 hit
grep -rn "reflection\|MaxConnectionIdle" services/xstockstrat-ledger/cmd services/xstockstrat-ledger/internal   # no output
grep -rn "grpc.NewClient\|grpc.Dial" --include="*.go" services/xstockstrat-ledger | grep -v "_test.go" | grep -v "internal/mtls/\|internal/config/"   # no output: no new outbound call
```

---

### Step 10 — test: RPC behavior over the wire and boot order

**Status**: `pending`
**Service**: `xstockstrat-ledger`
**Files**:
- `services/xstockstrat-ledger/internal/service/harness_test.go` — create
- `services/xstockstrat-ledger/internal/service/ledger_test.go` — create
- `services/xstockstrat-ledger/internal/service/streams_test.go` — create
- `services/xstockstrat-ledger/internal/service/service_dbtest_test.go` — create
- `services/xstockstrat-ledger/cmd/server/main_test.go` — create

**Reviewers**: Service owner — `xstockstrat-ledger` — Append-only invariant (no deletes or updates), event ordering, hypertable partition safety

**Codebase Evidence**:
- Node suites ported here: `L/src/__tests__/ledgerServiceImpl.test.ts` (57 cases, minus the pure-helper cases ported in Step 4 and the SQL-shape cases ported in Step 6), `dbTlsBoot.test.ts` (3).
- `docs/roadmap/ledger/insights.md:4985-4988` — prove a header-scoping scenario over bufconn through the production server, identity sent only as outgoing metadata, never by seeding the context.
- `T/internal/service/mtls_env_test.go:22-40` — `TestMain` minting a throwaway CA + leaf into `MTLS_*` for tests that build mTLS credentials.
- `P/internal/config/config.go:90-99` `MustSnapshotWatcher` (Step 1 copies it) for fixed config in tests.
- Durable rules preserved: `L/acceptance/ledger-event-export.feature` (`@AC-3,4,5,8,10,11 @021`), `fix-ledger-query-pagination.feature` (`@AC-1,2,5,7 @257`), `fix-config-stream-resilience.feature` (`@AC-5,10 @258`).

**TDD**: `red-green required`

**Covers**: `AC-1, AC-2, AC-3, AC-4, AC-5, AC-9, AC-10, AC-11, AC-12, AC-15, AC-16, AC-17`

**Instructions**:
1. `harness_test.go` — a bufconn gRPC server running the real `service.Server` with a real `LedgerServiceClient`; repos backed by pgxmock or fakes; `config.MustSnapshotWatcher("ledger", …)`; a `notifier.Notifier` over a scripted `Dial`. Identity is sent only as outgoing `x-user-id` metadata.
2. `ledger_test.go` —
   - AC-1: a second `AppendEvent` with the same key returns the first call's `event_id` and `sequence`;
   - AC-2: `user_id ""` + metadata `x-user-id: u-7` binds `u-7`; a request `user_id` wins over the header; neither → NULL; no `occurred_at` → the bound `occurred_at` equals `recorded_at`; both have zero sub-millisecond digits; an invalid `occurred_at` falls back the same way;
   - AC-3: page size 2 over sequences 10, 11, 12 → events 10, 11, `next_page_token "11"`, `total_count 2`; last page → token `""`; `page_token "abc"` → INVALID_ARGUMENT `invalid page_token`;
   - AC-4: unknown id → NOT_FOUND `Event 00000000-0000-4000-8000-000000000000 not found`; a repository error → INTERNAL;
   - database failure texts: `Internal error: <text>` for append, bare text for query/get; idempotent lookup miss → INTERNAL `idempotency key present but its event was not found`.
3. `streams_test.go` —
   - AC-10 / AC-16: `export.enabled = false` → FAILED_PRECONDITION `ledger export is disabled`; enabled, max 365, no `start`, 30 s client deadline → INVALID_ARGUMENT `window exceeds ledger.export.max_window_days` received in under 1 s; caller `u-7` → the repository is asked for `u-7` only and exactly its 2 events are returned; an empty caller asks for `""`; `event_type` `"a, b,,"` → `[a b]`; a read failure → INTERNAL `Internal error: <text>`; a cancelled client stops the read (FR-10(d));
   - AC-5: `from_sequence 3` over rows 1–5 plus a live row 6 → `3,4,5,6` once each over the wire;
   - AC-9: client S1 opens a stream and never calls `Recv`; client S2 receives 100 appended events within 5 s;
   - stream endings as statuses (FR-10(a)): reconnect → OK; gap not found → INTERNAL with the gap message; gap other → UNAVAILABLE; replay failure → INTERNAL with the database text; nil notifier → INTERNAL `event notifier not configured`.
4. `service_dbtest_test.go` (`//go:build dbtest`) — the real repository and listener on `LEDGER_DB_TEST_URL` (pool size 1) behind the bufconn server:
   - AC-17: hold the only pooled connection 2 s; `AppendEvent` with a 500 ms deadline returns DEADLINE_EXCEEDED to the client; after release `ledger.events` holds 1 row for the test's `order:late-<run>` key;
   - AC-1 end to end (1 row for the key); AC-5 end to end with real NOTIFY; an export of 2 own + 1 foreign row returns the 2.
5. `cmd/server/main_test.go` — with `t.Setenv` and a free `GRPC_PORT`:
   - AC-11: TLS `DATABASE_URL` + empty `DATABASE_CA_CERT` → `run` returns the `db-tls:` error; the URL points at a listener owned by the test, which records zero accepted connections; nothing listens on `GRPC_PORT`;
   - AC-11: `MTLS_CERT` empty (valid `sslmode=disable` URL) → `run` returns an mTLS error and nothing listens on `GRPC_PORT`;
   - AC-15: `CONFIG_ENDPOINT` at a closed port and a context cancelled after 1 s → `run` returns the snapshot error and `GRPC_PORT` was never bound (the 90 s constant is pinned in Step 2; the full 90 s run is Step 17);
   - AC-12: `keepaliveEnforcement == {MinTime: 10s, PermitWithoutStream: true}`, `keepaliveParams == {Time: 30s, Timeout: 10s}` with `MaxConnectionIdle == 0`; a server built from the same options answers `grpc.health.v1.Health/Check` with SERVING and has no reflection service.
6. C-13: rows from `internal/testdata`; the mTLS `TestMain` is local to `cmd/server` (one consumer).

**Verification**:
```bash
# BUILD, LINT, COVERAGE and DBTEST (§ Common commands) — coverage total >= 40.0%
(cd services/xstockstrat-ledger && GOWORK=off go test ./internal/service/... ./cmd/... -race -count=1 -v | grep -E "^--- (PASS|FAIL)" | sort | uniq -c)   # PASS only
BIN="$(mktemp -d)/ledger-service"
(cd services/xstockstrat-ledger && GOWORK=off go build -o "$BIN" ./cmd/server) && "$BIN" healthcheck; echo "exit=$?"   # exit=1 with no server: the subcommand is wired
# NODE (§ Common commands) still passes
```

---

### Step 11 — test: golden transcripts recorded from Node, replayed on Go

**Status**: `pending`
**Service**: `xstockstrat-ledger`
**Files**:
- `services/xstockstrat-ledger/internal/testdata/golden/main.json` — create
- `services/xstockstrat-ledger/internal/testdata/golden/export_disabled.json` — create
- `services/xstockstrat-ledger/internal/service/golden_compare_test.go` — create
- `services/xstockstrat-ledger/internal/service/golden_dbtest_test.go` — create

**Reviewers**: Service owner — `xstockstrat-ledger` — Append-only invariant (no deletes or updates), event ordering, hypertable partition safety

**Codebase Evidence**:
- Debate D-16: transcripts `internal/testdata/golden/{main,export_disabled}.json` recorded from the Node service at the base commit; each step stores Node's result; a `go` override needs an FR-10 letter, each letter bound to the fields it may change — (a): terminal code + message of a failed server stream; (c): message only, code equal; any other letter: an explicit field list; an override equal to Node's result fails. R-8: no recorder is committed.
- product-spec FR-10(a): verified 2026-12-25 — Node `ExportEvents` with no `start` and an 8 s deadline ends with code 4 after 8009 ms.
- `L/package.json` scripts `build`/`start`; the Node service needs a config service, a migrated database and mTLS material (`scripts/gen-dev-certs.sh:30` lists `xstockstrat-ledger`).
- `docs/roadmap/ledger/insights.md:3935` — commit known-answer vectors with the producing command, SHA and date in the header.

**TDD**: `red-green required`

**Covers**: `AC-14`

**Instructions**:
1. Confirm the Node reference is untouched: `git diff --quiet baf38f93 -- services/xstockstrat-ledger/src services/xstockstrat-ledger/package.json` exits 0.
2. Record with session tooling kept in the scratchpad (not committed, R-8): start the Node service against a freshly migrated database and a config service, drive it with a gRPC client, and write each file as `{"provenance": {…}, "steps": [{rpc, request, metadata, deadline_ms, node: {code, message, response | stream: [...]}}, …]}`. A Go override is a sibling key `go: {letter, fields, code, message, response | stream}` (D-16).
   - `main.json` (`export.enabled = true`, `export.max_window_days = 365`) must contain at least: plain append; append with `user_id`; append with only `x-user-id`; idempotent append and its retry with a different payload; append with a nested payload and with metadata; a payload over the 7000-char NOTIFY threshold; `QueryEvents` by `stream_key`, by `event_type`, by `time_range`, `owner_only`, a two-page walk, `page_token "abc"`; `GetEvent` found, unknown UUID, `"not-a-uuid"`; `StreamEvents` with `from_sequence` set and a live append (incl. the trimmed one), and with `from_sequence 0`; `ExportEvents` for a one-day window with two callers' rows, with an `event_type` subset, with no `start`.
   - `export_disabled.json` (`export.enabled = false`): `ExportEvents`.
3. `provenance` holds `base_sha`, Node version, PostgreSQL image, config values, recording date and the normalization rules.
4. `golden_compare_test.go` (untagged) — the comparator and its rule tests. Normalization: `event_id` → first-seen ordinal; timestamps → presence and millisecond precision only; `sequence`, `next_page_token` and `from_sequence` → offset from the transcript's first appended sequence (server-assigned like `event_id`; offsets keep order and gaps exact). Rule tests, written first (RED) against a comparator stub: an unlettered difference fails; an override without a letter fails; an override equal to `node` fails; letter (a) may change only a failed stream's terminal code + message; letter (c) may change only the message with the code equal; any other letter needs its explicit field list.
5. `golden_dbtest_test.go` (`//go:build dbtest`) — replay both transcripts against the in-process Go server of Step 10's dbtest harness and compare every step. Add `go` overrides only where the replay shows a difference, each with its FR-10 letter. A difference that fits no letter is a defect of this feature: fix the Go code, not the transcript.
6. The replay itself is a characterization of recorded behavior: record "red N/A — characterization" for it; the RED capture is item 4.

**Verification**:
```bash
git diff --quiet baf38f93 -- services/xstockstrat-ledger/src services/xstockstrat-ledger/package.json && echo "node reference unchanged"
# BUILD, LINT and DBTEST (§ Common commands), then:
(cd services/xstockstrat-ledger && GOWORK=off go test ./internal/service/... -race -count=1 -run 'TestGoldenCompare' -v | grep -c "^--- PASS")   # >= 6 rule tests
(cd services/xstockstrat-ledger && CI=true GOWORK=off go test -tags dbtest -race -count=1 -p 1 -run 'TestGolden' -v ./internal/service/... | grep -E "^--- (PASS|FAIL)")   # PASS for main and export_disabled
jq -e '.provenance.base_sha == "baf38f93" or (.provenance.base_sha | startswith("baf38f93"))' services/xstockstrat-ledger/internal/testdata/golden/main.json
jq -r '[.steps[] | select(has("go")) | .go.letter] | unique | join(",")' services/xstockstrat-ledger/internal/testdata/golden/*.json   # only letters a-q; list them in context.md
```

---

### Step 12 — docs: ported-case ledger

**Status**: `pending`
**Service**: `docs/roadmap/features/393-ledger-go-port/`
**Files**:
- `docs/roadmap/features/393-ledger-go-port/ported-cases.tsv` — create

**Reviewers**: none

**Codebase Evidence**:
- Debate D-22: columns `ts_file, ts_case, go_package, go_test, disposition`; disposition ∈ `ported` / `changed:<FR-10 letter>` / `not-applicable:<reason>`; one row per base-commit case.
- Case counts at `BASE`, counted this session with `grep -cE "^\s*(it|test)(\.each\([^)]*\))?\("`: `configWatcher.test.ts` 5, `dbTls.test.ts` 9, `dbTlsBoot.test.ts` 3, `eventNotifier.test.ts` 22, `eventRowResolver.test.ts` 12, `ledgerServiceImpl.test.ts` 57, `mtls.test.ts` 6, `streamResolveWired.test.ts` 4, `telemetry.export.test.ts` 12, `telemetry.hostProvider.test.ts` 4, `telemetry.test.ts` 7, `telemetryAllowlist.test.ts` 4, `telemetryInstruments.test.ts` 4, `db/queryPagination.db.test.ts` 2, `db/streamResolve.db.test.ts` 3 — 154 in all (149 unit + 5 DB).
- `docs/sdd/business-rules/platform.feature` `@AC-5 @252` ("no tests deleted or skipped"); design.md § Business Rules Touched: every non-`ported` disposition is listed in context.md.

**TDD**: `N/A (docs — a traceability table, checked by the commands below)`

**Covers**: —

**Instructions**:
1. Write one tab-separated row per Node case (header row first), `ts_case` = the case title as written in the `it(`/`test(` call. An `it.each` table is one row per table entry only if the count above counted it as one call — keep 154 rows.
2. `go_package`/`go_test` name the Go test that asserts the same behavior. Use `changed:<letter>` when the Go assertion differs by an FR-10 letter (e.g. `toSeq` cases → `changed:k`; winston-shape cases → `changed:b`), and `not-applicable:<reason>` only when the subject does not exist in Go (e.g. `waitForDrain`, the c8/ts harness), with the reason stated.
3. Append to context.md the list of every non-`ported` row (file, case, disposition).

**Verification**:
```bash
F=docs/roadmap/features/393-ledger-go-port/ported-cases.tsv
test "$(tail -n +2 "$F" | wc -l | tr -d ' ')" = "154"
tail -n +2 "$F" | cut -f1 | sort | uniq -c            # per-file counts equal the list in Codebase Evidence
tail -n +2 "$F" | cut -f5 | grep -Ev '^(ported|changed:[a-q]|not-applicable:.+)$'   # no output
(cd services/xstockstrat-ledger && GOWORK=off go test -tags dbtest -list '.*' ./... 2>/dev/null | grep '^Test' | sort -u) > /tmp/ledger-go-tests.txt
tail -n +2 "$F" | awk -F'\t' '$5 !~ /^not-applicable/ {print $4}' | sort -u | while read -r t; do grep -qx "${t%%/*}" /tmp/ledger-go-tests.txt || echo "missing: $t"; done   # no output
```

---

### Step 13 — docs: memory measurement and limit selection

**Status**: `pending`
**Service**: `docs/roadmap/features/393-ledger-go-port/`
**Files**:
- `docs/roadmap/features/393-ledger-go-port/product-spec.md` — modify
- `docs/roadmap/features/393-ledger-go-port/acceptance.feature` — modify

**Reviewers**: none

**Codebase Evidence**:
- Debate D-18 — the scenario and thresholds: 200,000 seeded events (99 % 1 KiB, 1 % 16 KiB payloads); six from-0 streams matching the real consumers, one 50,000-row export, one subscriber that never reads, 10,000 appends during and after replay; native binary, `DB_POOL_MAX=1`, OTel on. PASS at `GOMEMLIMIT=72MiB`: VmHWM ≤ 80 MiB, idle VmRSS ≤ 40 MiB, every reading stream received the last appended matching sequence, no append over 5 s → `96m`/`72MiB`. Else rerun at `96MiB`: VmHWM ≤ 108 MiB → `128m`/`96MiB`; above → back to design.
- `docs/roadmap/features/393-ledger-go-port/product-spec.md:64-68` FR-9 ends "**Selected: _pending step 7 measurement_.**"; `acceptance.feature:96-101` AC-13 ("the pair FR-9 names as selected").
- context.md: baseline idle RSS — Node ledger 75 MiB, portfolio (Go) 30 MiB.

**TDD**: `N/A (docs — records a measurement; no executable logic is added)`

**Covers**: —

**Instructions**:
1. Build the binary (`GOWORK=off go build -o <scratchpad>/ledger-service ./cmd/server`) and run D-18's scenario with a scratchpad load driver (not committed) against a local migrated database and a config service, `OTEL_ENABLED=true`. Read `VmHWM` and `VmRSS` from `/proc/<pid>/status`.
2. Apply D-18's decision rule. If neither pair passes, stop and return to design (do not pick a third value).
3. Record in context.md: the commands, seed sizes, each reading (VmHWM, idle VmRSS, slowest append, per-stream last sequence) and the selected pair; note that the result does not bound a longer subscriber stall (R-2).
4. `product-spec.md` FR-9: replace "**Selected: _pending step 7 measurement_.**" with "**Selected: `mem_limit: <96m|128m>`, `GOMEMLIMIT: <72MiB|96MiB>`** (measured <ISO date>, context.md)".
5. `acceptance.feature` AC-13: replace "to the pair FR-9 names as selected" with the literal values ("sets the ledger mem_limit to \"<…>\" and GOMEMLIMIT to \"<…>\""). The scenario ID and tags do not change (C-15: IDs are append-only).

**Verification**:
```bash
grep -n "Selected: \`mem_limit: \(96m\|128m\)\`, \`GOMEMLIMIT: \(72MiB\|96MiB\)\`" docs/roadmap/features/393-ledger-go-port/product-spec.md   # 1 hit
grep -n "pending step 7" docs/roadmap/features/393-ledger-go-port/product-spec.md    # no output
grep -n "GOMEMLIMIT to" docs/roadmap/features/393-ledger-go-port/acceptance.feature  # 1 hit with a literal value
grep -n "VmHWM" docs/roadmap/features/393-ledger-go-port/context.md                   # the readings are recorded
```

---

### Step 14 — service: atomic cutover (Node sources out; Dockerfile, compose, `.do`, CI, registries)

**Status**: `pending`
**Service**: `xstockstrat-ledger`
**Files**:
- `services/xstockstrat-ledger/src/` (all 29 tracked files, incl. `__tests__/`) — delete
- `services/xstockstrat-ledger/package.json` — delete
- `services/xstockstrat-ledger/pnpm-lock.yaml` — delete
- `services/xstockstrat-ledger/tsconfig.json` — delete
- `services/xstockstrat-ledger/.eslintrc.json` — delete
- `services/xstockstrat-ledger/.prettierrc` — delete
- `services/xstockstrat-ledger/.pre-commit-config.yaml` — modify
- `services/xstockstrat-ledger/Dockerfile` — modify
- `pnpm-lock.yaml` — modify
- `docker-compose.yml` — modify
- `deploy/homelab/compose.yml` — modify
- `deploy/homelab/render-assert.jq` — modify
- `.do/app.yaml` — modify
- `.do/app.dev.yaml` — modify
- `.github/workflows/ci.yml` — modify
- `scripts/check-watcher-copies.py` — modify
- `.jscpd.json` — modify
- `scripts/config-wiring.json` — modify
- `packages/otel/produced-signals.tsv` — modify
- `scripts/bootstrap.py` — modify

**Reviewers**: Service owner — `xstockstrat-ledger` — Append-only invariant (no deletes or updates), event ordering, hypertable partition safety; Platform Lead — service registry consistency, inter-service dependency graph correctness

**Codebase Evidence**:
- `L/Dockerfile:1-38` (`node:24-alpine`, `pnpm deploy`, `docker-entrypoint.sh` + `wait-for-deps.sh`, `CMD ["node", "dist/index.js"]`). Template `P/Dockerfile:1-14` (`golang:1.27-alpine` → `gcr.io/distroless/static-debian12:latest`, `CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o service ./cmd/server`, `ENTRYPOINT ["/app/service"]`, `# hadolint ignore=DL3007`).
- `P/.pre-commit-config.yaml` (go-fmt, go-vet, go-imports, golangci-lint + the generic hooks).
- `docker-compose.yml:147-178` ledger block: `WAIT_FOR` at `:161`, healthcheck `["CMD", "nc", "-z", "localhost", "50057"]` at `:169-171`; eight services depend on it with `service_healthy`.
- `deploy/homelab/compose.yml:68-87`: `mem_limit: 160m` (`:71`), `WAIT_FOR` (`:78`), `NODE_OPTIONS: --max-old-space-size=96` (`:80`), `nc` healthcheck (`:84`); the portfolio block (`:159-178`) shows the Go form — `mem_limit: 96m`, `GOMEMLIMIT: 72MiB`, `test: ["CMD", "/app/service", "healthcheck"]`.
- `deploy/homelab/render-assert.jq:21` `mem`, `:23` the projected env keys (no `GOMEMLIMIT`), `:50-51` the indicators literal check, `:53-54` every app capped and the total ≤ 3221225472.
- `.do/app.yaml:438-439` and the same block in `.do/app.dev.yaml` (component at `:406`): `- key: WAIT_FOR` / `value: ${xstockstrat-config.PRIVATE_DOMAIN}:50060`; the portfolio component has no `WAIT_FOR`.
- `.github/workflows/ci.yml`: go-lint `if:` `:322-328` and matrix `:330-339`; node-lint `if:` `:537` and matrix `:550`; node-test `if:` `:777` and matrix `:790`; `ledger-db-test` `:1046-1104` (pnpm/node/proto-build steps `:1074-1088`, `pnpm run test:db` `:1100-1104`, `node-shared` at `:1055`); `portfolio-db-test` `:1106-1156` (the Go template); config-wiring filter `:197-200`; `ci-gate` `:1549,:1584` (job name unchanged).
- `scripts/check-watcher-copies.py:30-34` group `"node"` (ledger at `:31`); `.jscpd.json:46`; `scripts/config-wiring.json:48,:107,:108` (the Node entries).
- `packages/otel/produced-signals.tsv:18` `loki-service ledger services/xstockstrat-ledger/src/telemetry.ts ?? 'ledger'` (Go rows use `return "<name>"`, `:11-13`); `:2,:5,:8` list `…/xstockstrat-ledger/src/telemetry.ts` for `rpc.server.duration`; `:24,:25` list the ledger `configWatcher.ts`. `scripts/check-otel-produced-signals.py:191-195`: a row passes if any listed path exists and contains the literal.
- `scripts/bootstrap.py:21-22` `NODE_SERVICES` starts with `"xstockstrat-ledger"`; `:116-121` runs `pnpm install --frozen-lockfile` in each.
- `pnpm-lock.yaml:258` importer `services/xstockstrat-ledger`; `pg-cursor` is declared only by `L/package.json:35`.
- `.github/workflows/docker-build.yml:77-78` builds `services/xstockstrat-ledger/Dockerfile` with `context: .` — unchanged.
- Root `CLAUDE.md` § Dockerfile Update Workflow; PLAT-N2 (`docs/context-constitution.md:55`): Go services carry no `WAIT_FOR` and their only compose healthcheck is the exec form.
- Design D-14 (one PR; rollback = revert), D-18 (the oracle projects `GOMEMLIMIT` and asserts both values), D-23 (8).

**Lands with**: `Step 15`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Delete the Node sources and manifests listed in **Files** (`git rm -r services/xstockstrat-ledger/src` and the five files). Remove the local untracked `L/dist` and `L/node_modules`.
2. `L/Dockerfile` — replace with the portfolio template, paths and port for the ledger (`COPY services/xstockstrat-ledger/go.mod …`, `EXPOSE 50057`). `L/.pre-commit-config.yaml` — replace with `P/.pre-commit-config.yaml`.
3. `pnpm-lock.yaml` — regenerate with `pnpm install --lockfile-only` at the repo root; the diff must remove the `services/xstockstrat-ledger` importer and packages only it used, and touch no other importer.
4. `docker-compose.yml` ledger block — remove `WAIT_FOR`; healthcheck `test: ["CMD", "/app/service", "healthcheck"]`; keep `DB_POOL_MAX: "1"` and everything else.
5. `deploy/homelab/compose.yml` ledger block — `mem_limit` and a new `GOMEMLIMIT` set to the pair selected in Step 13 (product-spec FR-9); remove `WAIT_FOR` and `NODE_OPTIONS`; healthcheck `test: ["CMD", "/app/service", "healthcheck"]`; keep `DB_POOL_MAX: "1"`, `*db-direct`, `*db-ca`.
6. `deploy/homelab/render-assert.jq` — project `GOMEMLIMIT` in `env` (`:23`) and add one check, in the style of `:50-51`, that fails with `mem-limit:xstockstrat-ledger` unless the ledger's `mem` and `GOMEMLIMIT` equal the selected pair (`96m` = `100663296`, `128m` = `134217728`).
7. `.do/app.yaml`, `.do/app.dev.yaml` — remove the ledger component's `WAIT_FOR` key/value pair; nothing else.
8. `.github/workflows/ci.yml` —
   - go-lint: add `contains(fromJson(needs.changes.outputs.matched), 'xstockstrat-ledger') ||` to the `if:` and `- service: xstockstrat-ledger` / `coverage_threshold: 40` to the matrix;
   - node-lint and node-test: remove the ledger line from each `if:` and each matrix;
   - `ledger-db-test`: rewrite after `portfolio-db-test` — `setup-go` with `cache-dependency-path: services/xstockstrat-ledger/go.sum`; no pnpm/node/proto-build steps; `node-shared` → `go-shared` in the `if:`; final step `go test -tags dbtest -race -count=1 -p 1 ./internal/repository/... ./internal/service/...` in `services/xstockstrat-ledger` with `GOWORK: "off"`, `CI: "true"`, `LEDGER_DB_TEST_URL`; update the comment above the job;
   - config-wiring filter: add `'services/xstockstrat-ledger/internal/config/watchcore.go'` after the marketdata line.
9. `scripts/check-watcher-copies.py` — remove the ledger line from group `"node"`. `.jscpd.json` — remove the ledger `configWatcher.ts` line. `scripts/config-wiring.json` — remove the three Node entries (`dynamic` `…/configWatcher.ts:lookup`, receivers `…/ledgerServiceImpl.ts:this.config` and `…/eventRowResolver.ts:config`).
10. `packages/otel/produced-signals.tsv` — row 18 → path `services/xstockstrat-ledger/internal/telemetry/otel.go`, literal `return "ledger"`; rows 2, 5, 8 → replace the ledger `src/telemetry.ts` path with `…/internal/telemetry/otel.go`; rows 24, 25 → replace the ledger `configWatcher.ts` path with `…/internal/config/watchcore.go`. Run the checker — do not assume it passes (`fails.md` 2026-12-01 `fix-alert-event-targeting`).
11. `scripts/bootstrap.py` — remove `"xstockstrat-ledger"` from `NODE_SERVICES`.
12. Build and start the image, then run the healthcheck in the container (F-05: this step's own verification, before the commit).

**Verification**:
```bash
test ! -e services/xstockstrat-ledger/src && test ! -e services/xstockstrat-ledger/package.json
# BUILD, LINT, COVERAGE, DBTEST and GATES (§ Common commands) — coverage total >= 40.0%
git diff baf38f93 -- pnpm-lock.yaml | grep '^[-+]  services/' | sort -u     # only "-  services/xstockstrat-ledger:"
awk '/^  xstockstrat-ledger:/{f=1;next} /^  [a-z#]/{f=0} f && /WAIT_FOR|NODE_OPTIONS|"nc"/' docker-compose.yml deploy/homelab/compose.yml   # no output
python3 -c "
import yaml
for f in ('.do/app.yaml', '.do/app.dev.yaml'):
    c = next(s for s in yaml.safe_load(open(f))['services'] if s['name'] == 'xstockstrat-ledger')
    keys = [e['key'] for e in c['envs']]
    assert 'WAIT_FOR' not in keys and 'DATABASE_CA_CERT' in keys and 'DB_POOL_MAX' in keys, (f, keys)
print('do specs ok')"
awk '/^  xstockstrat-ledger:/{f=1;next} /^  [a-z#]/{f=0} f && /mem_limit|GOMEMLIMIT|test:/' deploy/homelab/compose.yml          # the Step 13 pair + the exec healthcheck
grep -n "xstockstrat-ledger" .github/workflows/ci.yml    # filter (:61), go-lint if + matrix, ledger-db-test, watchcore filter; none under node-lint/node-test
python3 -c "import yaml,sys; yaml.safe_load(open('.github/workflows/ci.yml')); [yaml.safe_load(open(f)) for f in ('.do/app.yaml','.do/app.dev.yaml','docker-compose.yml','deploy/homelab/compose.yml')]"
# needs .env.local and dev certs (docs/setup/getting-started.md)
docker compose build --no-cache xstockstrat-ledger
docker compose up -d --wait xstockstrat-ledger           # dependencies start; the ledger reports healthy
docker compose exec xstockstrat-ledger /app/service healthcheck; echo "exit=$?"    # exit=0
docker inspect --format '{{.State.Health.Status}}' xstockstrat-ledger              # healthy
docker run --rm --entrypoint /app/service "$(docker compose images -q xstockstrat-ledger)" healthcheck; echo "exit=$?"   # exit=1: no server, no shell needed
```

---

### Step 15 — test: cutover guards (UI platform guard, homelab oracle, bootstrap)

**Status**: `pending`
**Service**: `xstockstrat-ui` (guard test), `scripts/` (oracle and bootstrap tests)
**Files**:
- `services/xstockstrat-ui/src/lib/dbTlsPlatformGuard.test.ts` — modify
- `scripts/tests/test_homelab_release_env.py` — modify
- `scripts/tests/test_bootstrap.py` — modify

**Reviewers**: Service owner — `xstockstrat-ui` — no direct DB access (except audit log); Service owner — `xstockstrat-ledger` — Append-only invariant (no deletes or updates), event ordering, hypertable partition safety; Platform Lead — service registry consistency

**Codebase Evidence**:
- `services/xstockstrat-ui/src/lib/dbTlsPlatformGuard.test.ts`: header comment `:1-2` ("the five DB services' src/ trees"); `DB_SERVICES` `:11-17` (used by `missingCa` `:54` for the `.do` binding check and by `SCANNED` `:100`); `DBTLS_COPIES` `:20-26` (ledger `:21`); `ENTRY_FILES` `:28-34` (ledger `:29`); `LEDGER_ENTRY` `:35`; `ALLOWED_OTHER_SSL` `:39-45`; `.do` binding tests `:105-117`; hash test `:164-171` ("the five copies hash to one SHA-256"); `:186-192` "ledger wires the Pool and the LISTEN client from dbConn"; `:194-207` "the only other ssl: hits are the two ledger allow-list entries".
- Durable rule: `services/xstockstrat-ui/acceptance/fix-db-tls-fail-closed.feature` (`@AC-4,7,8 @266`, recon § Existing Business Rules) — editing this guard must not weaken the audit-route guard.
- `scripts/tests/test_homelab_release_env.py:638` `MUTATIONS` (label, jq filter), driven by the parametrized test at `:705-719`; `:660-663` the existing ledger healthcheck mutation; `:722-725` the indicators literal test.
- `scripts/tests/test_bootstrap.py:159-164` `test_pnpm_failure_propagates` asserts `stdout.endswith("  → xstockstrat-ledger\n9.15.9\n")`.
- `services/xstockstrat-ui/package.json:18` `"test:unit": "vitest run"`; CI job `homelab-render` runs `uv run --no-sync pytest tests/test_homelab_release_env.py` (`.github/workflows/ci.yml:1402-1404`).

**Lands with**: `Step 14`

**TDD**: `red-green required`

**Covers**: `AC-12, AC-13`

**Instructions**:
1. `dbTlsPlatformGuard.test.ts` —
   - keep `DB_SERVICES` (five names) for the `.do` `DATABASE_CA_CERT` binding tests (`:105-117`) unchanged — the Go ledger still binds the CA;
   - add `NODE_DB_SERVICES` = `DB_SERVICES` without `'xstockstrat-ledger'` and build `SCANNED` from it (`:100`);
   - remove the ledger entries from `DBTLS_COPIES` and `ENTRY_FILES`; remove `LEDGER_ENTRY` and the test at `:186-192` (its Go successor is `L/internal/dbtls/guard_test.go`, Step 4); set `ALLOWED_OTHER_SSL` to `[]` and retitle `:194` to say no other `ssl:` hit is allowed (the body already asserts `others.length === ALLOWED_OTHER_SSL.length`);
   - retitle the hash test to four copies and fix the header comment; leave `hasInlineTls`, `sslCaptures`, the per-entry assertions and the mutation test (`:209-213`) as they are so the audit-route guard is not weakened.
   - C-12: the file uses no domain fixtures (it reads repo files); nothing to import from `e2e/fixtures`.
2. `test_homelab_release_env.py` — add to `MUTATIONS` (RED first, against the unchanged oracle): `("mem-limit:xstockstrat-ledger", 'del(.services["xstockstrat-ledger"].mem_limit)')`, one that sets the ledger `mem_limit` to another positive value, one that deletes `environment.GOMEMLIMIT`, one that sets it to another value. AC-13: each must make the oracle print `mem-limit:xstockstrat-ledger`.
3. `test_bootstrap.py:163` — the expected tail becomes `"  → xstockstrat-identity\n9.15.9\n"` (first remaining entry of `NODE_SERVICES`).
4. AC-12 (container healthcheck) is proven by Step 14's `docker compose exec … /app/service healthcheck` in this same unit; record its output in the PR body next to these runs.

**Verification**:
```bash
(cd services/xstockstrat-ui && pnpm exec vitest run src/lib/dbTlsPlatformGuard.test.ts)      # all pass; no readdirSync error
(cd services/xstockstrat-ui && pnpm run lint)
(cd scripts && uv run --no-sync pytest tests/test_homelab_release_env.py tests/test_bootstrap.py tests/test_check_watcher_copies.py -q)
(cd scripts && uv run --no-sync pytest tests/test_homelab_release_env.py -q -k "mem-limit and ledger")   # 4 passed
grep -n "from '../fixtures'\|from './fixtures'\|helpers/auth" services/xstockstrat-ui/src/lib/dbTlsPlatformGuard.test.ts   # no output: no domain data (C-12 verdict: exempt)
```

---

### Step 16 — docs: service docs, platform docs, constitution entries and reports

**Status**: `pending`
**Service**: `docs/`, `services/xstockstrat-ledger/` docs, `.claude/`
**Files**:
- `CLAUDE.md` — modify
- `services/xstockstrat-ledger/CLAUDE.md` — modify
- `services/xstockstrat-ledger/docs/context-constitution.md` — modify
- `services/xstockstrat-ledger/docs/context-constitution-findings.md` — modify
- `docs/context-constitution.md` — modify
- `docs/context-constitution-findings.md` — modify
- `docs/patterns/docker-build.md` — modify
- `docs/patterns/database.md` — modify
- `docs/patterns/config-startup.md` — modify
- `docs/patterns/dry-guard-rail.md` — modify
- `docs/patterns/test-data-inventory.md` — modify
- `docs/patterns/ci-overview.md` — modify
- `docs/patterns/observability.md` — modify
- `docs/setup/getting-started.md` — modify
- `xstockstrat.code-workspace` — modify
- `.claude/agents/codebase-discovery.md` — modify
- `.claude/agents/qa-tester.md` — modify
- `.claude/skills/sdd-qa/SKILL.md` — modify
- `.claude/skills/sdd-qa/reference/lang-node.md` — modify
- `.claude/skills/sdd-spec/reference/step-constraints.md` — modify
- `.claude/skills/sdd-spec/reference/spec-template.md` — modify
- `.claude/skills/onboard/SKILL.md` — modify
- `docs/reports/<ISO-date>-ledger-go-port-behavior-differences.md` — create
- `docs/reports/<ISO-date>-ledger-stream-subscriber-queue-unbounded-defect.md` + `.status` — create
- `docs/reports/<ISO-date>-ledger-listener-first-connect-no-resync-defect.md` + `.status` — create

**Reviewers**: none

**Codebase Evidence**:
- Root `CLAUDE.md:105` (registry row "Node.js"), `:209` ("config, ledger, the other Node leaves"), `:222` (budget row "Node"); the row's values (direct, 2 = pool 1 + listener) do not change.
- `L/CLAUDE.md` — § Role ("Node.js gRPC service"), § Docker Build Pattern ("`pnpm deploy` approach"), § Ports (`src/index.ts`, `@grpc/grpc-js`), § Live Streaming Architecture (`src/services/eventNotifier.ts`, `call.end`), § Config Keys Consumed (`getBool`/`getInt`), § Environment Variables. Sibling form: `P/CLAUDE.md` § Docker Build Pattern.
- `L/docs/context-constitution.md` LEDGER-1..9 and § Pointers cite `src/grpc/ledgerServiceImpl.ts`, `src/services/eventNotifier.ts`, `src/index.ts`; `L/docs/context-constitution-findings.md` § Latent bugs (`exportEvents` backpressure/cancel; `toSeq(req.fromSequence)` unguarded) and § Open questions cite the same files.
- `docs/patterns/docker-build.md:11,22,443,560` (ledger under the Node pattern), `:567` (Go services' healthcheck row); `docs/patterns/database.md:156-164,182,199-201`; `docs/patterns/config-startup.md:140`; `docs/patterns/dry-guard-rail.md:81,83,92` (+ the Go `watchcore.go` list just below); `docs/patterns/test-data-inventory.md:73,82-83`; `docs/patterns/ci-overview.md:26,91`; `docs/patterns/observability.md:19,22,31,162`; `docs/context-constitution.md:19,27,28,30,54,55,65,73,92,94`; `docs/context-constitution-findings.md:61,72`; `docs/setup/getting-started.md:166,169,259`; `xstockstrat.code-workspace:36`; `.claude/agents/codebase-discovery.md:31`; `.claude/agents/qa-tester.md:44,47`; `.claude/skills/sdd-qa/SKILL.md:32`; `.claude/skills/sdd-qa/reference/lang-node.md:3`; `.claude/skills/sdd-spec/reference/step-constraints.md:37,39`; `.claude/skills/sdd-spec/reference/spec-template.md:160,163`; `.claude/skills/onboard/SKILL.md:165`.
- `.claude/skills/sdd-qa/reference/defect-filing.md` — report name `docs/reports/<ISO-date>-<slug>-defect.md`, sidecar `.status` holding `open`, load-bearing template headings.
- product-spec FR-10 (a)–(q) and "Each caller-visible item is reported as a behavior note or defect under `docs/reports/`"; debate R-2 (unbounded FIFO), D-20 (no resync on the first connect), design.md § Open Risks (DigitalOcean DB certificate SAN).
- `P/internal/config/watchcore.go:3` — "Byte-identical in xstockstrat-{trading,portfolio,marketdata}/internal/config; edit all three".

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. Re-grep each file for the cited lines before editing (line numbers move). Change only statements that this feature made false: the ledger's language, runtime, file paths, lint/test commands, healthcheck form and CI job description. Do not restate mechanism the code shows (root `CLAUDE.md` litmus).
2. Root `CLAUDE.md`: registry row → Go; `:209` wording; budget row language → Go (note: `pgxpool` max 1 + one dedicated `pgx.Conn` listener).
3. `L/CLAUDE.md`: Role, Docker Build Pattern (Go template sentence as in the Go siblings), Ports, Live Streaming Architecture and Config Keys reader names → the Go packages (`internal/notifier`, `internal/service`, `internal/config`); Environment Variables unchanged except removing nothing that is still read; add the `/app/service healthcheck` line. Keep invariants 1–5.
4. `L/docs/context-constitution.md`: re-point LEDGER-1..9 evidence to the Go files and symbols (`repository/events.go`, `notifier/notifier.go`, `notifier/stream.go`, `repository/listenconn.go`, `repository/export.go`, `event/token.go`); LEDGER-9's `toSeq` clause becomes "sequence is `int64` end to end". Add rules only for invariants an editor would otherwise miss: `dbtls` is the only DB-config constructor (guard test); statements run under `context.WithoutCancel` (D-13/D-15); first terminal wins / no rows after a mid-replay terminal (D-7).
5. `L/docs/context-constitution-findings.md`: move the `exportEvents` backpressure/cancel row and the `toSeq` row to Resolved (FR-10(d), (k)) with this feature as the reference; re-point the open questions to Go paths.
6. Platform docs listed in **Files**: move the ledger from the Node lists to the Go lists (Docker pattern, lint/coverage command tables, fixture-home table, DRY exemption lists incl. the new fourth `watchcore.go` and the four-copy `dbTls.ts` set, CI job description, runtime lists, workspace folder label). `docs/context-constitution-findings.md`: add one doc-drift row — the `watchcore.go:3` header names three services and now has four copies.
7. Reports (date = the day this step runs):
   - behavior note `…-ledger-go-port-behavior-differences.md`: FR-10 (a)–(q), each with what a caller or operator can observe; under (p) note the instrumentation scope name (`ledger`, was `xstockstrat.ledger`); under (g) the open check of the DigitalOcean managed-PostgreSQL certificate SAN before a DigitalOcean environment runs a Go ledger image;
   - defect `…-ledger-stream-subscriber-queue-unbounded-defect.md` + `.status` (`open`): a subscriber that stops reading grows its queue without bound (preserved from Node; R-2; Step 13's measurement does not bound it);
   - defect `…-ledger-listener-first-connect-no-resync-defect.md` + `.status` (`open`): streams opened while the listener has never connected get no resync signal on the first successful connect (preserved from Node; D-20).
   Use the template of `defect-filing.md` for the two defects.
8. Repeat the DigitalOcean SAN note in the PR description (design.md § Open Risks).

**Verification**:
```bash
python3 scripts/check-context-map.py                         # "OK - all context-map and doc references resolve."
node scripts/check-config-wiring.mjs --doc-check             # exit 0
python3 scripts/check-otel-produced-signals.py               # exit 0 (docs/** is in its path filter)
npx --yes markdownlint-cli2 --config .markdownlint.yaml "CLAUDE.md" "services/xstockstrat-ledger/CLAUDE.md"   # 0 issues
grep -rn "xstockstrat-ledger/src\|ledgerServiceImpl\|eventNotifier\.ts\|eventRowResolver" CLAUDE.md docs/patterns docs/setup docs/context-constitution.md .claude services/xstockstrat-ledger/CLAUDE.md services/xstockstrat-ledger/docs   # no output outside Resolved/history entries
grep -n "xstockstrat-ledger" CLAUDE.md | grep -i "node"     # no output
ls docs/reports/*ledger-go-port-behavior-differences.md docs/reports/*ledger-stream-subscriber-queue-unbounded-defect.status docs/reports/*ledger-listener-first-connect-no-resync-defect.status
head -1 docs/reports/*ledger-stream-subscriber-queue-unbounded-defect.status docs/reports/*ledger-listener-first-connect-no-resync-defect.status   # open
```

---

### Step 17 — test: live verification (keepalive, config gate, connection count, export through the UI)

**Status**: `pending`
**Service**: `xstockstrat-ledger`
**Files**:
- none (results are recorded in `docs/roadmap/features/393-ledger-go-port/context.md`)

**Reviewers**: Service owner — `xstockstrat-ledger` — Append-only invariant (no deletes or updates), event ordering, hypertable partition safety

**Codebase Evidence**:
- recon § Risks "Keepalive enforcement": clients ping every 30 s with `PermitWithoutStream` (`P/internal/config/watchcore.go:25-29`, `T/internal/service/trading.go:214`); grpc-go's default enforcement answers such pings with GOAWAY `too_many_pings` — "must be tested, not assumed".
- `services/xstockstrat-ui/src/app/trader/api/ledger/export/route.ts:71-75` maps FAILED_PRECONDITION → 403 and INVALID_ARGUMENT → 400; `:94-113` a request without `start` sends no `start`; `:114-122` the first page is pulled before the response so both errors map pre-stream. Until this feature the Node ledger never delivered those statuses (FR-10(a)).
- Debate D-18: one confirmation run inside the container at the chosen limit must see no OOM kill.
- `L/src/index.ts:31-46` — Node holds 1 pooled + 1 listener connection (F-06; root `CLAUDE.md` budget row).

**TDD**: `N/A (no code — live runs of the built image, recorded in context.md)`

**Covers**: `AC-10, AC-12, AC-15, AC-16`

**Instructions**:
1. AC-12 keepalive: against the running container, open a gRPC client with `keepalive.ClientParameters{Time: 30s, Timeout: 10s, PermitWithoutStream: true}` and no stream for 3 minutes (a scratchpad Go program using `L/internal/mtls`-style dev certs); the connection state never leaves READY and a `Health/Check` at the end succeeds on the same connection; the server log has no `too_many_pings`.
2. AC-15 config gate: start the image with `CONFIG_ENDPOINT` at a closed port; it exits non-zero between 90 s and 100 s and nothing ever listens on 50057.
3. AC-15 connections and telemetry: start the stack with `OTEL_ENABLED=true` and an unreachable OTLP endpoint for the ledger; it serves; `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid() AND client_addr = <ledger container address>` is 2 while idle and still 2 with one `StreamEvents` open.
4. AC-10 / AC-16 through the UI BFF: with `xstockstrat-ui`, `xstockstrat-identity`, `xstockstrat-config` and the ledger up (`docker compose`), log in and `GET /trader/api/ledger/export` without `start` → HTTP 400 with `window exceeds ledger.export.max_window_days`, returned in under 1 s; set `ledger`/`export.enabled` to `false` in the staging environment, repeat → HTTP 403 with `ledger export is disabled`; restore the key to `true`.
5. D-18 confirmation: run the image with `--memory` = the selected `mem_limit` and the selected `GOMEMLIMIT`, drive Step 13's scenario, then `docker inspect --format '{{.State.OOMKilled}}'` is `false`.
6. Record each command and its output in context.md and close the matching Open Threads.

**Verification**:
```bash
grep -n "too_many_pings" <captured ledger log>            # no output after the 3-minute run
# context.md holds, for this step: the 3-minute run result, the config-gate exit code and elapsed seconds (90-100),
# the pg_stat_activity counts (2 and 2), the two HTTP statuses (400, 403) with bodies, and OOMKilled=false
grep -n "OOMKilled=false\|HTTP 400\|HTTP 403\|pg_stat_activity" docs/roadmap/features/393-ledger-go-port/context.md
```

---

## Deviation Log

_Populated by /sdd-execute as implementation proceeds._
