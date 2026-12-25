# Implementation Spec: identity-go-port

**Status**: `pending`
**Created**: 2026-12-25
**Feature**: `docs/roadmap/features/394-identity-go-port/feature.md`
**Total Steps**: 17
**Feature Branch**: `claude/identity-go-port`

Paths: `I/` = `services/xstockstrat-identity`, `impl` = `I/src/grpc/identityServiceImpl.ts`,
`P/` = `services/xstockstrat-portfolio`, `T/` = `services/xstockstrat-trading`,
`M/` = `services/xstockstrat-marketdata`, `UI/` = `services/xstockstrat-ui`,
`L@` = `services/xstockstrat-ledger` (feature 393). PR #1718 merged as `a2fca281` after this spec was
drafted and `main-dev` is merged into the branch: `L@` is the in-tree directory, and every remark
marked "after #1718" now describes the current tree.
Line numbers were read on `Tree: claude/identity-go-port@44322c3 ≡ origin/main-dev +5 unpushed`
(before that merge: re-grep a cited line in a shared registry file before editing it).
`BASE` = `0db7a791` (`git merge-base HEAD origin/main-dev`): the commit whose Node sources are the
reference implementation. D-n / R-n / O-n are `debate.md` IDs; "design § Per-RPC n" is the numbered
handler entry of `design.md` § Behavior tables.

---

## Execution Summary

The port follows design.md § Order and cutover (D-33): the Go service is built bottom-up **beside**
the Node sources in the same directory (Steps 1–10: module and copied shared packages, pure logic
with Node-generated vectors, `repository`, `audit`, `service` + `cmd/server`), each `service` step
followed by its `test` step. Unlike feature 393, the Go module is a CI citizen from Step 1 (R-7): its
`go-lint` row, `go.work` entry and registry rows land with the skeleton and `identity-db-test` with
the repository tests, while the Node service stays the deployed implementation and keeps its CI rows
until the cutover. Step 11 records golden transcripts from the Node service and replays them on Go;
Step 12 closes the ported-case ledger that Steps 2–11 fill package by package; Step 13 selects the
memory limit by measurement. Steps 14+15 are the atomic cutover (precondition D-35). Step 16 updates
the docs and files the reports; Step 17 is the live verification.

**Consumer surface (C-14): None — internal/platform-only** (product-spec § Consumer Surface(s)). The
gRPC contract is unchanged, so no UI or agent step exists; the `xstockstrat-ui` files touched are a
platform guard test (Step 15) and one source comment (Step 16). This is a decision, not an omission.

No proto, migration or config-key change (C-07/C-09 not triggered; C-05: no new key). The three
existing `identity` keys keep their per-use reads (F-07, PLAT-6); their Go reader is fixed in Step 1.

### Design phase → spec steps

design.md, debate.md and context.md cite the design's phase numbers ("step 7", "step 9", …):

| Design phase (§ Order and cutover) | Spec steps |
|---|---|
| (1) skeleton, shared copies, config, telemetry, registry rows | 1, 2 |
| (2) `token`, `credential`, `caller`, `wire`, `dbtls` with vectors | 3, 4 |
| (3) `repository`, dbtests, `identity-db-test` | 5, 6 |
| (4) `audit` | 7, 8 |
| (5) `service`, `cmd/server` | 9, 10 |
| (6) golden transcripts | 11 |
| (7) ported-case ledger closed, memory measurement | 12, 13 |
| (8) atomic cutover | 14, 15 |
| (9) docs, constitution entries, behavior note, defect reports | 16 |
| D-24 container run at the chosen limit, AC-19 live healthcheck and keepalive | 17 |

### Scenario Coverage (C-15)

| Scenario | Covered by |
|---|---|
| AC-1 | Step 4 (header, payload key order, no `aud`), Step 6 (refresh-token row: SHA-256 hex, `client_id` NULL), Step 10 (RPC reply at a fixed clock) |
| AC-2 | Step 10, Step 11 (`session`, `external`) |
| AC-3 | Step 4 (Node-minted tokens verify; Go mint is byte-equal to jsonwebtoken's output), Step 11 (jsonwebtoken verifies a token the Go server minted), Step 17 (UI `jose` session) |
| AC-4 | Step 4 (verify rules), Step 10 (RPC codes) |
| AC-5 | Step 4 (expiry ignored, signature never), Step 6 (revoke UPDATE), Step 10 (RPC) |
| AC-6 | Step 4 (format, Node and Python hashes verify, 72-byte rule), Step 11 (Node bcrypt and Python bcrypt verify a hash the Go server stored), Step 17 (a `manage-users.py` hash logs in) |
| AC-7 | Step 4 (seed-hash rule), Step 10 (RPC, WARN line), Step 11 (`production`) |
| AC-8 | Step 6 (8-way race on a real database), Step 10 (through the RPC) |
| AC-9 | Step 4 (id, code and PKCE formats), Step 6 (stored code hash), Step 10 (flow) |
| AC-10 | Step 6, Step 10 |
| AC-11 | Step 6 (`client_id` carried, `last_used_at` set), Step 10 (`aud ""`, replay refused) |
| AC-12 | Step 4 (scope parsing vectors), Step 10 (gate before validation over the wire) |
| AC-13 | Step 4 (role mapping), Step 6 (last-admin guard, 23505), Step 10 |
| AC-14 | Step 4 (Struct JSON), Step 6 (presence SQL, 8 KiB CHECK), Step 10 |
| AC-15 | Step 4 (verified-leaf SAN reader), Step 10 (peer certificates over mutual TLS) |
| AC-16 | Step 6 (constraint mapping), Step 10 |
| AC-17 | Step 8, Step 10 |
| AC-18 | Step 2 (per-use reads, `auth_mode_invalid` once), Step 10 (TTL change mid-run), Step 11 (`live_config`) |
| AC-19 | Step 2 (mTLS fail-closed, 90 s gate), Step 4 (DB TLS fail-closed), Step 10 (boot order, `healthcheck` subcommand, keepalive policy), Step 17 (live healthcheck, 180 s ping run) |
| AC-20 | Step 15 (render oracle), Step 17 (container at the selected limit) |
| AC-21 | Step 15 |
| AC-22 | Step 11 (golden replay), Step 12 (228-row ledger) |
| AC-23 | Step 2 (instrument names, label keys), Step 10 (counters and log-once through the RPCs), Step 11 (per-file counter totals) |

## Common commands

Run from the repo root. `GOWORK=off` is written on every `go` command (a prefix before a bare
assignment exports nothing — `docs/roadmap/ledger/fails.md:4386-4388`).

```bash
# BUILD
(cd services/xstockstrat-identity && GOWORK=off go build ./... && GOWORK=off go vet ./... && GOWORK=off go vet -tags dbtest ./...)

# LINT — the go-lint job's command (.github/workflows/ci.yml:355-362)
(cd services/xstockstrat-identity && GOWORK=off golangci-lint run --modules-download-mode=mod)
git diff --stat -- services/xstockstrat-identity/go.mod services/xstockstrat-identity/go.sum   # lint may rewrite them; stage only with the step's own change

# COVERAGE — the go-lint job's commands (.github/workflows/ci.yml:364-399); total must be >= 40.0%
(cd services/xstockstrat-identity \
  && COVERPKGS=$(GOWORK=off go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') \
  && GOWORK=off go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" \
  && GOWORK=off go tool cover -func=coverage.out | grep "^total:")

# DBTEST — needs a PostgreSQL whose user may CREATE DATABASE; CI=true turns an unset URL into a failure, never a skip
test -n "$IDENTITY_DB_TEST_URL"
(cd services/xstockstrat-identity && CI=true GOWORK=off go test -tags dbtest -race -count=1 -p 1 ./internal/...)

# NODE — the Node suite must stay green while both implementations share the directory (Steps 1-13)
(cd services/xstockstrat-identity && pnpm run lint && pnpm run test:coverage)

# GATES
python3 scripts/check-watcher-copies.py && node scripts/check-config-wiring.mjs --final && python3 scripts/check-otel-produced-signals.py
```

**Local database for DBTEST** (Steps 6, 10, 11, 13, 17): the compose `timescaledb` service
(`docker-compose.yml:73-81`, user and database `xstockstrat`, port 5432), exported as
`IDENTITY_DB_TEST_URL=postgres://xstockstrat:<POSTGRES_PASSWORD>@localhost:5432/xstockstrat?sslmode=disable`.
The suites never touch that database's own tables: every test creates and drops its own database
(D-29). A dbtest run that skipped is not evidence (`fails.md` 2026-11-04 `offline-account-full-pnl`).

**Source of the files copied from feature 393** (`dbtls`, some test files; D-2): when
`services/xstockstrat-ledger/internal/` exists in the working tree (PR #1718 merged and `main-dev`
merged into the branch), copy from the tree; otherwise `git fetch origin claude/friendly-newton-lgk1l3`
and `git show origin/claude/friendly-newton-lgk1l3:<path> > <dest>`. Record the source commit in
context.md. The copies are compared with the in-tree ledger files again in Step 14.

## Step Dependencies

- Step 2 [test] covers Step 1 [service]; Step 4 covers Step 3; Step 6 covers Step 5; Step 8 covers
  Step 7; Step 10 covers Step 9. Each `service` step passes its own Verification (BUILD + LINT) on a
  tree without its `test` step: every symbol a later step first calls is exported, so `unused` does
  not fire (`fails.md:3777`, 2026-11-10 `filter-otc-symbols`). An unexported helper gets its caller
  in the same step.
- RED protocol (P-06; design § Constitution Rules Touched, C-08): each `test` step names its RED
  cases. They are captured against a naive implementation of the named function, or with the named
  rule removed, kept uncommitted; suites copied unchanged from a byte-identical sibling are
  characterization ("red N/A").
- Step 3 requires Step 1 (module). Step 5 requires Step 3 (`dbtls`, `wire`). Step 7 requires Steps
  1 and 3 (instruments, `caller`). Step 9 requires Steps 1–8.
- Steps 1–13 leave every Node file and every Node CI row untouched; the NODE command must stay
  green. Go and TypeScript config readers coexist with identical literal defaults (D-33); both
  receiver sets in `scripts/config-wiring.json` pass together (feature 393 Step 9 ran this state).
- Step 6 adds the `identity-db-test` job and its `ci-gate` entries (D-33: "land with the repository
  commit"); the job's command covers `./internal/...`, so Steps 10 and 11 need no further CI edit.
- Step 11 requires Step 10 (the in-process Go server) and the Node sources unchanged since `BASE`.
- Step 12 requires Steps 2–11 (every Go test it names exists). Step 13 requires Step 9 (the binary).
- **Precondition of Step 14 (D-35):** PR #1718 is merged into `main-dev`, its homelab staging
  rollout succeeded (run URL recorded in context.md), and `origin/main-dev` is merged into this
  branch. Steps 14–16 cite line numbers of two trees: the current one and, marked "after #1718",
  `L@`. Edit by key, not by line.
- **Steps 14+15 land together**: Step 14 deletes `I/src`, which
  `UI/src/lib/server/dbTlsPlatformGuard.test.ts` walks (`SCANNED`, `:100`) and names by path
  (`:22`, `:30`); it removes `xstockstrat-identity` from `NODE_SERVICES`, which
  `scripts/tests/test_bootstrap.py:69,163,181` pins; and it changes `render-assert.jq`, whose
  mutation cases live in `scripts/tests/test_homelab_release_env.py` (§C trigger "deletes a
  referenced resource → the step that repoints its references"). The unit crosses into
  `services/xstockstrat-ui` for one guard test only; the consumer surface is None (C-14), so there
  is no surface seam to split at.
- Step 14 requires Step 13 (the selected `mem_limit`/`GOMEMLIMIT` pair) and Step 11 (parity shown
  before the Node sources go). Under Step 14's **Verification fallback** the PR merges only on form
  2a evidence; the unmodified Dockerfile's first build is the post-merge `deploy-dev.yml` run,
  watched and recorded by the session.
- Step 16 follows Step 14 so the docs describe the tree as it is. Step 17 requires Steps 14–15.
- Not edited by this feature: the durable suites `I/acceptance/*.feature` and
  `docs/sdd/business-rules/platform.feature` (design § Business Rules Touched: CHANGE/EXTEND items
  are applied by promotion at integration, `docs/sdd/business-rules/CLAUDE.md`);
  `scripts/config-heal/catalog.tsv:84-85` and config migration `041` (frozen, F-01); dated findings
  and reports that name identity as Node (`context-scrubber-findings.md`, `docs/repo-surveyor/*`,
  `docs/reports/2026-0*`, `docs/roadmap/implementation-roadmap.md`); `scripts/integration-test.sh`
  and `scripts/tests/localenv_stubs.py:11` (not language-coupled); the header comment of
  `watchcore.go:3`, which names three services and can only change in all copies at once (doc-drift
  row in Step 16).
- Sibling ports (ledger 393, notify, ingest, config) edit the same registry files (design § Open
  Risks): resolved by merging `main-dev` before Step 14 and before the PR merge, no step.
- **Decisions this spec adds to the design** (each stated where it applies; raised for
  `/sdd-review impl-spec`):
  1. Step 14 adds a `go-dbtls` group to `scripts/check-watcher-copies.py`. D-2 makes the two Go
     `dbtls.go` files byte-identical copies and `docs/patterns/dry-guard-rail.md:80-86` allows a
     per-service security copy only when it is named and its identity is enforced; the Node
     enforcement (the hash test of the UI guard) stops covering identity at the cutover.
  2. `identity-db-test` uses the image of the other db-test jobs (`timescale/timescaledb:latest-pg16`)
     without the migrator steps; D-29 says "a bare PostgreSQL service" and names no image.
  3. FR-11 names the pairs but not the `GOMEMLIMIT` of the measuring run: each threshold is measured
     under its own pair's `GOMEMLIMIT` (as feature 393 D-18 did).
  4. Vector generators and the golden recorder are session tooling, not committed (design § C-18 "no
     recorder committed"); each vector and golden file carries a `provenance` block instead.

---

### Step 1 — service: Go module, byte-identical shared copies, config readers, telemetry core, registry rows

**Status**: `done`
**Service**: `xstockstrat-identity`
**Files**:
- `services/xstockstrat-identity/go.mod` — create
- `services/xstockstrat-identity/go.sum` — create
- `services/xstockstrat-identity/.golangci.yml` — create
- `services/xstockstrat-identity/internal/mtls/mtls.go` — create (byte-identical copy)
- `services/xstockstrat-identity/internal/config/watchcore.go` — create (byte-identical copy)
- `services/xstockstrat-identity/internal/config/config.go` — create
- `services/xstockstrat-identity/internal/telemetry/shutdown.go` — create (byte-identical copy)
- `services/xstockstrat-identity/internal/telemetry/logbridge.go` — create (byte-identical copy)
- `services/xstockstrat-identity/internal/telemetry/hostlabel.go` — create (byte-identical copy)
- `services/xstockstrat-identity/internal/telemetry/client.go` — create (byte-identical copy)
- `services/xstockstrat-identity/internal/telemetry/otel.go` — create
- `go.work` — modify
- `go.work.sum` — modify (only if the workspace build changes it)
- `scripts/check-watcher-copies.py` — modify
- `.jscpd.json` — modify
- `scripts/config-wiring.json` — modify
- `.github/workflows/ci.yml` — modify

**Reviewers**: Service owner — `xstockstrat-identity` — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config); Platform Lead — service registry consistency, inter-service dependency graph correctness

**Codebase Evidence**:
- `P/go.mod:1-24` — module `github.com/xstockstrat/portfolio`, `go 1.27.0`, grpc v1.83.2, pgx v5.9.2, pgxmock v4.9.0, otel v1.47.0, otelgrpc v0.52.0, uuid v1.6.0; `:47` `replace github.com/xstockstrat/contracts => ../../packages/proto`. `connectrpc.com/connect` (`:6`) is not used by identity (D-1: `service` implements `IdentityServiceServer` directly).
- `P/.golangci.yml` — govet, errcheck, staticcheck, ineffassign, unused, sloglint (`context: scope`); gofmt + goimports (`local-prefixes: github.com/xstockstrat`); `build-tags: [dbtest]`.
- Byte-identical across portfolio/trading/marketdata (sha256 compared this session, six files × three services, six distinct hashes): `internal/mtls/mtls.go`, `internal/config/watchcore.go`, `internal/telemetry/{shutdown,logbridge,hostlabel,client}.go`.
- `P/internal/config/config.go:19-40` `Config` + `LoadFromEnv`; `:53-63` `NewWatcher` (`mtls.ClientConfig("xstockstrat-config")`, `watchKeepalive`); `:66-78` `newWatcher` with `ClientId: fmt.Sprintf("go-portfolio-%d", os.Getpid())` (`:71`); `:81-86` `resolveEnvironment`; `:90-99` `MustSnapshotWatcher`; `:117-122` `getEnv`. `:101-115` (`FactorMapKey`, `FactorMap`) is portfolio-specific.
- `P/internal/config/watchcore.go:48` `snapshotWaitTimeout = 90 * time.Second`; `:143` `OnChange(fn func(ns, version string))`; `:150` `ApplyUpdate`; `:198` `WaitForSnapshot`; `:380` `GetString(key, def string) string`; `:393` `GetInt(key string, def int64) int64`.
- `P/internal/telemetry/otel.go:3-24` imports (`log/slog` at `:6`, first used at `:287` `LogTickOK`); `:37` `Init`; `:97` `serverMetricViews`; `:115-120` `serviceName()`; `:184-227` `Counter`/`NewCounter`/`Histogram`/`NewHistogram`; `:230-278` `Gauge`/`NewGauge`/`Register`; `:281-352` loops and portfolio instruments. `P/internal/telemetry/client.go:11-13` `ClientStatsHandler()`.
- `M/internal/telemetry/otel.go:213-218` `DurationBucketsS` (23 bounds, 0.0005 … 1800) and `:392` the unit-`s` histogram form `NewHistogram(name, metric.WithUnit("s"), metric.WithExplicitBucketBoundaries(DurationBucketsS...))`.
- Node counterparts: `I/src/index.ts:22-23` (`GRPC_PORT` default `50058`, `CONFIG_ENDPOINT` default `xstockstrat-config:50060`), `:25` namespace `'identity'`; `I/src/grpc/ledgerAudit.ts:34` (`LEDGER_ENDPOINT` default `xstockstrat-ledger:50057`); `I/src/services/configWatcher.ts:81-82` (`APPLICATION_ENV` → production, else staging), `:87` (`clientId: node-<ns>-<pid>`); `impl:186` `getInt('jwt.access_ttl_seconds', 900)`, `:190` `getInt('jwt.refresh_ttl_seconds', 2592000)`; `I/src/authMode.ts:5` `AUTH_MODES = ['local','both','oidc']`, `:14-18` `parseAuthMode` (exact match; undefined → `local`, not invalid), `:21-29` `readAuthMode` (WARN `auth_mode_invalid` `{value}` once per value), `:31-36` `watchAuthMode` (one read, then one per watcher update).
- `I/src/telemetry.ts:40` (`SERVICE_NAME ?? 'identity'`), `:92-95` `DURATION_BUCKETS_S` (the same 23 bounds as `M/…:215-218`), `:368-370` label keys `reason`, `kind`, `event_type`, `:372-401` the closed label values, `:404-412` `AUDIT_EVENT_TYPES` (seven), `:414-440` the eight instruments, `:466-470` `recordAuditFailure` (`other` outside the allow-list).
- `go.work:3-8` lists `./packages/proto` and three Go services (after #1718: four, `L@` adds `./services/xstockstrat-ledger`). `scripts/check-watcher-copies.py:14-18` group `"go"`; `scripts/tests/test_check_watcher_copies.py:37-42` indexes `COPIES["go"][0..2]`. `.jscpd.json:39-41` ignores the Go `watchcore.go` copies.
- `scripts/config-wiring.json:99-100` — the Node receivers `…/src/authMode.ts:config` and `…/src/grpc/identityServiceImpl.ts:this.config` → `identity`; `:125` the Go form `"services/xstockstrat-portfolio/internal/config/config.go:w": "portfolio"`. `scripts/check-config-wiring.mjs` `GETTER_RE.go` (`\.(Get(?:String|Int|Float|Bool))\s*\(`) and `argKey`: a Go read is attributed when it is `<receiver>.GetInt("literal", …)`.
- `.github/workflows/ci.yml:62` identity path filter (already lists `services/xstockstrat-identity/**` and the two shared vector files); go-lint `if:` `:321-327`, matrix `:331-338`; config-wiring filter `:196-199` (the three `watchcore.go` lines `:197-199`).
- No `*.go` file exists under `I/` today, `node_modules` and `dist` included (`find services/xstockstrat-identity -name '*.go'` → 0, this session), so `./...` sees only the new packages.
- Config-key contract (C-05, unchanged keys; product-spec § Config Key Changes): namespace `identity`; `jwt.access_ttl_seconds` (int, 900) and `jwt.refresh_ttl_seconds` (int, 2592000), seed config migration `041` (made namespace-relative by `044`/`045`); `auth.mode` (string, `local`), seed config migration `060`.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Create `I/go.mod`: module `github.com/xstockstrat/identity`, `go 1.27.0`, the `replace` line of `P/go.mod:47`; take versions from `P/go.mod` for every module this step imports. Run `GOWORK=off go mod tidy` inside `I/` (never at the repo root — `fails.md:1268-1270`). Do not add `connectrpc.com/connect`.
2. Copy `P/.golangci.yml` to `I/.golangci.yml` unchanged.
3. Copy byte-identical (`cp`, no edit): `P/internal/mtls/mtls.go`, `P/internal/config/watchcore.go`, `P/internal/telemetry/{shutdown,logbridge,hostlabel,client}.go` to the same paths under `I/`.
4. Create `I/internal/config/config.go` after `P/internal/config/config.go`, without `:101-115`:
   - `Config{GRPCPort, ConfigEndpoint, LedgerEndpoint, DatabaseURL, DatabaseCACert, ApplicationEnv}`; `LoadFromEnv` defaults `GRPC_PORT` `50058`, `CONFIG_ENDPOINT` `xstockstrat-config:50060`, `LEDGER_ENDPOINT` `xstockstrat-ledger:50057`, `DATABASE_URL` `""`, `DATABASE_CA_CERT` `""`, `APPLICATION_ENV` `development`. `JWT_SECRET` is not a field: it is read from the environment per call (D-3, IDENTITY-1);
   - `Watcher`, `NewWatcher`, `newWatcher`, `resolveEnvironment`, `MustSnapshotWatcher`, `getEnv` as in portfolio, with `ClientId: fmt.Sprintf("go-identity-%d", os.Getpid())` (FR-12(i)) and the panic text prefixed `identity:`;
   - the three readers on receiver `w` (D-18), each one watcher read per call, never cached (F-07):
     `func (w *Watcher) AccessTTLSeconds() int64 { return w.GetInt("jwt.access_ttl_seconds", 900) }`,
     `func (w *Watcher) RefreshTTLSeconds() int64 { return w.GetInt("jwt.refresh_ttl_seconds", 2592000) }` (no clamping: Node passes zero and negative values on, recon § Observed, JWT mint),
     `func (w *Watcher) AuthMode(ctx context.Context) string` — `w.GetString("auth.mode", "local")`; exactly `local`, `both` or `oidc` is returned as it is; any other value returns `local` and logs `slog.WarnContext(ctx, "auth_mode_invalid", "value", v)` once per distinct value for the life of the process (`authMode.ts:12,24-27`). Export `AuthModeLocal`, `AuthModeBoth`, `AuthModeOIDC`;
   - `func (w *Watcher) WatchAuthMode(ctx context.Context)` — one `AuthMode` call, then one from `OnChange` on every update (`authMode.ts:31-36`).
   - **Config-key contract (C-05):** reader `path:symbol` = `services/xstockstrat-identity/internal/config/config.go:AccessTTLSeconds`, `:RefreshTTLSeconds`, `:AuthMode`; live mechanism: read per use from the watcher (per mint, per refresh-token insert, per login / link / SSO call and on every watcher update).
5. Create `I/internal/telemetry/otel.go` from `P/internal/telemetry/otel.go:1-278` (through `Gauge.Register`), changing the `serviceName()` fallback to `"identity"` and deleting the `"log/slog"` import if nothing in the kept range uses it (an unused import does not compile). Do not copy `:279-352`. Append:
   - `DurationBucketsS` with the 23 bounds of `I/src/telemetry.ts:92-95`;
   - label keys `KeyReason = "reason"`, `KeyKind = "kind"`, `KeyEventType = "event_type"`;
   - the eight instruments with Node's names — counters `identity.login.failures`, `identity.token.validate_failures`, `identity.oauth.exchange_failures`, `identity.refresh.rejections`, `identity.revoke.unverifiable`, `identity.link.failures`, `identity.audit.failures`; histogram `identity.audit.append.duration` (unit `s`, `DurationBucketsS`);
   - `AuditEventTypes` (the seven of `telemetry.ts:404-412`) and the record functions `RecordLoginFailure(ctx, reason)`, `RecordValidateFailure(ctx, reason)`, `RecordExchangeFailure(ctx, reason)`, `RecordRefreshRejection(ctx, kind)`, `RecordRevokeUnverifiable(ctx)`, `RecordLinkFailure(ctx, reason)`, `RecordAuditFailure(ctx, eventType)` (label `other` outside the allow-list), `RecordAuditAppendDuration(ctx, seconds float64)`.
   The instrumentation scope follows the Go core (`p.Meter(serviceName())`), not Node's `xstockstrat.identity` (`telemetry.ts:253`); it is listed under FR-12(k) in Step 16's behavior note.
6. `go.work`: add `./services/xstockstrat-identity` to the `use` block, keeping the list sorted.
7. `scripts/check-watcher-copies.py`: append `"services/xstockstrat-identity/internal/config/watchcore.go"` as the **last** entry of group `"go"` (the test indexes entries 0–2).
8. `.jscpd.json`: add `"services/xstockstrat-identity/internal/config/watchcore.go"` after the last Go `watchcore.go` line.
9. `scripts/config-wiring.json`: add receiver `"services/xstockstrat-identity/internal/config/config.go:w": "identity"` in key order (before the two `…/src/…` identity receivers, which stay until Step 14).
10. `.github/workflows/ci.yml`: go-lint — add `contains(fromJson(needs.changes.outputs.matched), 'xstockstrat-identity') ||` to the `if:` and `- service: xstockstrat-identity` / `coverage_threshold: 40` to the matrix; config-wiring filter — add `'services/xstockstrat-identity/internal/config/watchcore.go'` after the last `watchcore.go` line. Leave the node-lint and node-test identity rows (`:537,:550,:777,:790`).

**Verification**:
```bash
# BUILD and LINT (§ Common commands), then:
for f in internal/mtls/mtls.go internal/config/watchcore.go internal/telemetry/shutdown.go internal/telemetry/logbridge.go internal/telemetry/hostlabel.go internal/telemetry/client.go; do
  cmp services/xstockstrat-portfolio/$f services/xstockstrat-identity/$f || exit 1; done
go build ./services/xstockstrat-identity/...          # workspace mode: go.work resolves the new module
python3 scripts/check-watcher-copies.py               # "all groups byte-identical"
(cd scripts && uv run --no-sync pytest tests/test_check_watcher_copies.py -q)
node scripts/check-config-wiring.mjs --final          # exit 0, no ":unattributed" line for xstockstrat-identity
grep -n '"services/xstockstrat-identity/internal/config/config.go:w": "identity"' scripts/config-wiring.json   # 1 hit
grep -n "xstockstrat-identity" .github/workflows/ci.yml   # filter, go-lint if + matrix, node-lint if + matrix, node-test if + matrix, watchcore filter
python3 -c "import yaml; yaml.safe_load(open('.github/workflows/ci.yml'))"
# NODE (§ Common commands) still passes
```

---

### Step 2 — test: config, mTLS and telemetry suites

**Status**: `done`
**Service**: `xstockstrat-identity`
**Files**:
- `services/xstockstrat-identity/internal/config/config_test.go` — create
- `services/xstockstrat-identity/internal/config/watchcore_test.go` — create
- `services/xstockstrat-identity/internal/config/dial_test.go` — create
- `services/xstockstrat-identity/internal/mtls/mtls_test.go` — create
- `services/xstockstrat-identity/internal/telemetry/otel_test.go` — create
- `services/xstockstrat-identity/internal/telemetry/hostlabel_test.go` — create
- `services/xstockstrat-identity/internal/telemetry/shutdown_test.go` — create
- `services/xstockstrat-identity/internal/telemetry/client_test.go` — create
- `services/xstockstrat-identity/internal/telemetry/instruments_test.go` — create
- `services/xstockstrat-identity/go.mod`, `services/xstockstrat-identity/go.sum` — modify (only if `go mod tidy` changes them)
- `docs/roadmap/features/394-identity-go-port/ported-cases.tsv` — create

**Reviewers**: Service owner — `xstockstrat-identity` — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config)

**Codebase Evidence**:
- `P/internal/config/config_test.go:16,36` (`TestLoadFromEnv_*`), `:101-169` (watcher getters), `:188` `TestResolveEnvironment`, `:217` `TestMustSnapshotWatcher_RejectsNamespacePrefixedKey`; `:207` `TestFactorMap_ReadsRelativeKey` is portfolio-specific.
- `P/internal/mtls/mtls_test.go:131-289` — eight tests; `P/internal/telemetry/otel_test.go:49-695`, `hostlabel_test.go:109-186`, `shutdown_test.go:12-54`, `client_test.go:21`, `instruments_test.go:90-289` (its `:161-163,:190-245` use `Loop`/`LogTickOK`/`TickThrottle`, which Step 1 does not copy).
- Feature 393 DEV-6 (`L@` implementation-spec § Deviation Log): 11 Node cases of the shared suites had no Go test in the sibling copies and were added there — `L@/internal/config/watchcore_test.go` (`:314` liveness redial, `:352` clean-EOF backoff, `:380` read-key evidence and coverage tick), `L@/internal/config/dial_test.go:113` (keepalive + server-name pin), `L@/internal/config/config_test.go:277,305` (namespace and client id; `WaitForSnapshot` ends with its context), `L@/internal/mtls/mtls_test.go:246` (rotated leaf), `L@/internal/telemetry/otel_test.go:47,722,772,849` (service-name default, stdout unchanged by the log bridge, temporality, host provider on `rpc.server.duration`), `L@/internal/telemetry/instruments_test.go:305` (an instrument whose meter errors is dropped). `L@/internal/telemetry/instruments_test.go` is already without the loop symbols.
- Node suites these replace, with their case counts by `node --test` at `BASE` (run per file this session; total 228): `configWatcher.test.ts` 7, `mtls.test.ts` 7, `telemetry.test.ts` 14, `telemetry.export.test.ts` 12, `telemetry.hostProvider.test.ts` 4, `telemetryAllowlist.test.ts` 5, `telemetryInstruments.test.ts` 5, `authMode.test.ts` 5.
- `I/src/telemetry.ts:87-89` `RPC_DURATION_BUCKETS_MS` equals `scripts/testdata/rpc-status-vectors.json` `bucket_boundaries_ms` (comment `:86`).
- Debate D-22/D-28 and design § Verification: `ported-cases.tsv` is "kept up to date package by package". Columns as feature 393 D-22: `ts_file, ts_case, go_package, go_test, disposition`; disposition ∈ `ported` / `changed:<FR-12 letter>` / `not-applicable:<reason>`.
- `fails.md:2222-2224` (2026-09-06) and `:2991` (2026-10-20): identity's Node suite once ran zero assertions behind a skip guard. A Go test binary that cannot load its subject does not compile; no skip guard is ported.

**TDD**: `red-green required`

**Covers**: `AC-18, AC-19, AC-23`

**Instructions**:
1. Port the portfolio test files named above into the same packages under `I/`, replacing the module path and the service name (`portfolio` → `identity`, port `50052` → `50058`, SAN `xstockstrat-identity`). Drop `TestFactorMap_ReadsRelativeKey`. For `instruments_test.go` start from `L@`'s copy (§ Common commands, source of the files copied from feature 393) and delete its two ledger-instrument tests (`:217`, `:240`). Add the feature-393 DEV-6 tests listed in Codebase Evidence, adapted the same way (`ledger` → `identity`), so the Node cases they stand for are covered from this step on.
2. Identity-specific assertions, written first (RED against a `config.go`/`otel.go` whose identity-specific lines are stubbed), then GREEN:
   - `LoadFromEnv` defaults: `GRPCPort == "50058"`, `ConfigEndpoint == "xstockstrat-config:50060"`, `LedgerEndpoint == "xstockstrat-ledger:50057"`;
   - the `WatchConfig` request carries namespace `identity` and a `client_id` starting `go-identity-`;
   - `serviceName()` is `identity` when `SERVICE_NAME` is unset;
   - AC-18: `AccessTTLSeconds()` is 900 and `RefreshTTLSeconds()` 2592000 on an empty snapshot; after `ApplyUpdate` sets `jwt.access_ttl_seconds` to 60 the next call returns 60 (no caching); a value of the wrong type returns the default; 0 and −5 are returned as they are;
   - AC-18 (port of `authMode.test.ts`, 5 cases): `local`, `both`, `oidc` are returned; an unset key returns `local` with no log; `sso-only` returns `local` and logs WARN `auth_mode_invalid` with `value="sso-only"` exactly once over three calls; a second invalid value logs once more; `WatchAuthMode` reads once and again on each `ApplyUpdate`;
   - AC-23: after one call of each record function, a `ManualReader` (pattern `P/internal/telemetry/instruments_test.go:27-49`) holds exactly the eight instrument names of Step 1 with label keys `reason` / `kind` / `event_type` and none on `identity.revoke.unverifiable`; `RecordAuditFailure(ctx, "identity.user.created")` is labelled with that type and `RecordAuditFailure(ctx, "x")` with `other`; `identity.audit.append.duration` has unit `s` and the 23 `DurationBucketsS` bounds; the record functions are no-ops under a noop provider;
   - `rpc.server.duration` bucket bounds equal `scripts/testdata/rpc-status-vectors.json` (the ported `TestServerDurationRecordsStatusCode`).
3. AC-19 (config gate): `snapshotWaitTimeout == 90*time.Second`; `WaitForSnapshot` returns an error when its context ends before a snapshot. AC-19 (telemetry never blocks boot): the ported `TestInitLogsExportFailure` and `TestDisabledInstallsNothing`. AC-19 (mTLS): the ported `TestFailClosedWhenEnvAbsent`.
4. The copied suites exercise byte-identical code: record "red N/A — characterization of copied code" for them in the PR body; the RED capture is item 2.
5. Create `ported-cases.tsv` (header row, tab-separated, columns of Codebase Evidence) and write one row per Node case of the eight suites this step replaces (59 rows), `ts_case` = the full test name `node --test` prints (suite path included). Winston-shape and c8/`tsc` harness cases are `changed:a` or `not-applicable:<reason>`, never silently dropped.
6. C-13: no domain literal is introduced; nothing goes to `internal/testdata`.

**Verification**:
```bash
# BUILD, LINT, COVERAGE (§ Common commands) — total >= 40.0%
(cd services/xstockstrat-identity && GOWORK=off go test ./internal/config/... ./internal/mtls/... ./internal/telemetry/... -race -count=1 -v | grep -E "^--- (PASS|FAIL)" | sort | uniq -c)   # PASS only, count > 0
F=docs/roadmap/features/394-identity-go-port/ported-cases.tsv
tail -n +2 "$F" | cut -f1 | sort | uniq -c     # configWatcher 7, mtls 7, telemetry 14, telemetry.export 12, telemetry.hostProvider 4, telemetryAllowlist 5, telemetryInstruments 5, authMode 5
tail -n +2 "$F" | cut -f5 | grep -Ev '^(ported|changed:[a-t]|not-applicable:.+)$'   # no output
# NODE (§ Common commands) still passes
```

---

### Step 3 — service: `token`, `credential`, `caller`, `wire` (pure logic) and `dbtls`

**Status**: `done`
**Service**: `xstockstrat-identity`
**Files**:
- `services/xstockstrat-identity/internal/token/token.go` — create
- `services/xstockstrat-identity/internal/token/claims.go` — create
- `services/xstockstrat-identity/internal/credential/password.go` — create
- `services/xstockstrat-identity/internal/credential/secrets.go` — create
- `services/xstockstrat-identity/internal/caller/caller.go` — create
- `services/xstockstrat-identity/internal/wire/roles.go` — create
- `services/xstockstrat-identity/internal/wire/time.go` — create
- `services/xstockstrat-identity/internal/wire/json.go` — create
- `services/xstockstrat-identity/internal/dbtls/dbtls.go` — create (byte-identical copy)
- `services/xstockstrat-identity/go.mod`, `services/xstockstrat-identity/go.sum` — modify

**Reviewers**: Service owner — `xstockstrat-identity` — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config); Security — JWT claims minimal, API key scoping correct

**Codebase Evidence**:
- Mint: `impl:348-368` — `now = floor(Date.now()/1000)`, claims `user_id, email, roles ?? [], issued_at, expires_at`, `aud` only when the audience argument is not `undefined` (`:363`), `jwt.sign(payload, secret, {expiresIn})`. Recon § Observed (JWT mint): header `{"alg":"HS256","typ":"JWT"}`; payload = `JSON.stringify` of `user_id,email,roles,issued_at,expires_at[,aud],iat,exp`, no HTML escaping, U+2028 raw; `exp = iat + ttl`; TTL 0 or negative accepted.
- Secret: `impl:176-183` — `process.env.JWT_SECRET`, read per call; empty or unset throws `JWT_SECRET environment variable is required but not set. See .env.example.`
- Verify: `impl:265` (`algorithms: ['HS256']`), `:323` (`ignoreExpiration: true`); the order and classes are D-4 and D-5; `impl:35-40` maps the class to the metric label.
- Validate reply: `impl:266-273` (`?? ''`, `?? []`, `issued_at ?? now`, `expires_at ?? exp ?? 0`), `:118-120` `secondsToDate`; D-6 (types, millisecond truncation, ±8.64e15 ms → INTERNAL `Error serializing response`, non-minted JSON types → refused, FR-12(p)).
- Passwords: `impl:64-65` `SEED_ADMIN_PASSWORD_HASH`, `:70-72` `isBlockedDefaultAdmin` (`(appEnv ?? 'development') === 'production'` and exact string equality), `:209` `bcrypt.compare`, `:854,:912` `bcrypt.hash(password, 10)`; D-9; recon § Observed (bcrypt) and § Risks (Go `x/crypto/bcrypt` emits `$2a$`, rejects passwords over 72 bytes on hash, accepts any minor-version character on compare).
- Secrets at rest: `impl:292,:380,:537,:562` SHA-256 hex; `:379` `uuidv4()`; `:473` `oauthc_` + `randomBytes(16)` hex; `:536` `randomBytes(32)` hex; `:590` `createHash('sha256').update(codeVerifier).digest('base64url')`.
- Headers: `I/src/grpc/authz.ts:15-18` `first`, `:29-33` `hasAdminAccessScope` (`parseInt(v || '0', 10)`, NaN denies, `& 0x04`); recon § Observed (Inbound metadata) and D-16 — lines with surrounding space dropped, the rest joined with `", "`; grants `7abc`, `+4`, `-4`, `4294967300`, `4,0`; denials `0x4`, `abc`, `0,4`, `""`, absent.
- Peer SAN: `I/src/grpc/adminDirectory.ts:12-24` (exact DNS SAN membership); the Go reader to reuse is `M/internal/service/authz.go:33-44` `verifiedPeerDNSNames` (verified chain leaf `DNSNames`).
- Roles: `impl:44-57` (`ROLE_ADMIN`↔`admin`, `ROLE_TRADER`↔`trader`, `ROLE_VIEWER`↔`viewer`; an unknown stored string → `ROLE_UNSPECIFIED`; an enum outside the three is never written); D-27 (NULL array elements).
- Timestamps: D-13 and recon § Observed (Timestamps from the database) — node-pg builds `ms = 1000 * parseFloat("0.<fraction>")`, truncated. `L@/internal/event/time.go:13-27` shows the Go form of a JavaScript float sum kept from fusing.
- Struct → JSON: `L@/internal/event/json.go:15-84` `StructJSON` (nil → `{}`, NaN/±Inf → `null`, `-0` → `0`); `impl:135,:156` (`JSON.stringify(req.metadata)`; a stored non-object reads as `{}`, D-14, FR-12(q)).
- DB TLS: `L@/internal/dbtls/dbtls.go` (102 lines; `:27` `PoolConfig`, `:94` `ConnConfig`, `:102` `TLS`) imports only pgx and the standard library (no module-local import — grep, this session), so it copies byte-identically. Its rules port `I/src/dbTls.ts` (37 lines; byte-identical to the ledger's Node copy, which the UI hash guard enforces — `UI/src/lib/server/dbTlsPlatformGuard.test.ts:164-171`).
- `golang.org/x/crypto` is in no Go module of the repo (grep of `services/*/go.mod`, this session); `go list -m golang.org/x/crypto@latest` resolves `v0.62.0` through the module proxy from this sandbox.
- Not found (recon § Risks): any Go JWT or bcrypt helper in the repo — these packages are created from scratch.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `internal/token` (hand-rolled HS256 with `crypto/hmac`; no JWT library — R-1):
   - `Secret() (string, error)` — `os.Getenv("JWT_SECRET")` per call; empty → `ErrSecretMissing` whose text is the Node getter's message (`impl:180`).
   - `Mint(secret string, c MintClaims, now time.Time, ttlSeconds int64) (token string, issuedAt, expiresAt int64)` — `MintClaims{UserID, Email string; Roles []string; Audience *string}`; one clock value (D-3): `issuedAt = now.Unix()`, `expiresAt = issuedAt + ttlSeconds`; header segment = base64url of exactly `{"alg":"HS256","typ":"JWT"}`; payload text written by hand in the order `user_id,email,roles,issued_at,expires_at[,aud],iat,exp` with a `JSON.stringify`-compatible string quoter (no HTML escaping; `encoding/json` escapes `<`, `>`, `&`, U+2028/2029 — recon § Risks); `roles` always an array (`[]` for nil); `aud` written only when `Audience != nil` (an empty string is written).
   - `Verify(token, secret string, now time.Time, ignoreExpiry bool) (Raw, *Failure)` in the order of D-4: (1) three-segment regex `^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*$`; (2) header: lenient base64, must be a JSON object; (3) when the header's `typ` is `"JWT"` the payload must parse as JSON, else class `SyntaxError`; (4) empty signature, then `alg` exactly `HS256`, then the signature compared as base64url **text** in constant time; (5) a `null` payload → class `TypeError`; (6) `nbf` then `exp`, each a JSON number when present, `now >= exp` expired, `exp` skipped when `ignoreExpiry`. No claim is read before the MAC passes. The payload value follows `jsonwebtoken/decode.js:13-20`: a payload that is still text after step (3) — no `typ`, or a JSON string — is parsed once more and used when it is an object; any other non-object payload gives empty claims, and a `null` payload without `typ` stays text (accepted, empty claims). A number outside float64 range reads as ±Infinity. `Failure.Class` is one of `TokenExpiredError`, `JsonWebTokenError`, `NotBeforeError`, `SyntaxError`, `TypeError` (the `errorName` log field of RevokeToken).
   - `Reason(class string) string` — D-5 for a present secret: `TokenExpiredError` → `expired`; `JsonWebTokenError`/`NotBeforeError` → `invalid`; anything else → `other` (the `secret_missing` label is the caller's, read from the environment before parsing).
   - `claims.go`: `ValidateClaims(raw Raw, now time.Time) (Claims, error)` (ValidateToken only, D-6) — missing or `null` claims take Node's defaults (`impl:267-272`); `user_id`/`email`/`aud` strings, `roles` an array of strings, `issued_at`/`expires_at` numbers; another JSON type → `ErrClaimType` (the handler answers 16, FR-12(p)); a number beyond ±8.64e15 ms or NaN → `ErrSerialize` (text `Error serializing response`). `UserID(raw Raw) (id string, present bool, err error)` for RevokeToken (D-7): missing/`null`/`""`/`0`/`false` → not present; a string → it; any other truthy value → an error whose text is `invalid user_id claim`.
2. `internal/credential`:
   - `password.go`: `Hash(password string) (string, error)` — truncate to 72 bytes, bcrypt cost 10, rewrite the `$2a$` prefix to `$2b$` (D-9); `Verify(password, hash string) bool` — false unless the hash is 60 characters and starts with `$2a$` or `$2b$`; truncate to 72 bytes; every library error is false; `SeedAdminHash` (the literal of `impl:65`) and `BlockedDefaultAdmin(hash, appEnv string) bool` (`appEnv == "production" && hash == SeedAdminHash`; an empty `appEnv` is `development`). Add `golang.org/x/crypto` with `GOWORK=off go get golang.org/x/crypto@latest` inside `I/`.
   - `secrets.go`: `SHA256Hex(s string) string`; `NewRefreshToken() string` (UUIDv4, `github.com/google/uuid`); `NewAuthCode() string` (32 random bytes, hex); `NewClientID() string` (`oauthc_` + 16 random bytes, hex); `PKCEChallenge(verifier string) string` (unpadded base64url of the SHA-256).
3. `internal/caller`: `First(md metadata.MD, key string) string` (drop values with a leading or trailing space, join the rest with `", "`; none → `""`); `UserID(md)`; `HasAdminScope(md metadata.MD) bool` (`First` of `x-access-scope`, `""` → `"0"`, JavaScript `parseInt` base-10 prefix semantics, then int32 wrap, `& 0x04`; no digits or a non-finite value denies — D-16); `PeerDNSNames(ctx) []string` (as `M/internal/service/authz.go:33-44`) and `HasPeerSAN(ctx context.Context, allowed ...string) bool` (exact match). Header name constants `x-user-id`, `x-access-scope`, `x-trace-id`.
4. `internal/wire`:
   - `roles.go`: `RolesToStrings([]identityv1.Role) []string` (the three known roles, in request order, never nil — O-5); `StringsToRoles([]*string) []identityv1.Role` (unknown and NULL → `ROLE_UNSPECIFIED`, D-27); `ClaimRoles([]*string) []string` (NULL elements dropped, never nil — FR-12(q)).
   - `time.go`: `NodePgTime(t time.Time) time.Time` (D-13: the microsecond fraction as node-pg reads it, `1000 * parseFloat("0.<fraction>")` in float64 without fused multiply-add, truncated to the millisecond); `SecondsToTimestamp(seconds float64) (*timestamppb.Timestamp, error)` (`new Date(seconds*1000)` truncated toward zero to the millisecond; out of range or NaN → `ErrSerialize`); `Millis(t time.Time) time.Time`.
   - `json.go`: `StructJSON(*structpb.Struct) string` — a copy of `L@/internal/event/json.go` `StructJSON` and its unexported helpers (D-14; without `MetadataJSON`); `MetadataStruct(raw []byte) *structpb.Struct` (a stored JSON object → Struct; anything else, NULL included → an empty non-nil Struct — FR-12(q)).
5. `internal/dbtls/dbtls.go` — copy `dbtls.go` byte-identically from the feature-393 source (§ Common commands). It is the only place a database connection config is built.

**Verification**:
```bash
# BUILD and LINT (§ Common commands), then:
grep -rnE "golang-jwt|json\.(Marshal|NewEncoder)" services/xstockstrat-identity/internal/token/   # no output: no JWT library; the payload is never marshalled by encoding/json
# dbtls.go equals its source (in-tree ledger copy, else the feature-393 ref):
SRC=services/xstockstrat-ledger/internal/dbtls/dbtls.go
if test -f "$SRC"; then cmp "$SRC" services/xstockstrat-identity/internal/dbtls/dbtls.go
else git show origin/claude/friendly-newton-lgk1l3:"$SRC" | cmp - services/xstockstrat-identity/internal/dbtls/dbtls.go; fi
# NODE (§ Common commands) still passes
```

---

### Step 4 — test: Node-generated vectors for `token`, `credential`, `caller`, `wire`; `dbtls` rules and guard

**Status**: `done`
**Service**: `xstockstrat-identity`
**Files**:
- `services/xstockstrat-identity/internal/testdata/vectors.go` — create
- `services/xstockstrat-identity/internal/testdata/vectors/jwt_mint.json` — create
- `services/xstockstrat-identity/internal/testdata/vectors/jwt_verify.json` — create
- `services/xstockstrat-identity/internal/testdata/vectors/bcrypt.json` — create
- `services/xstockstrat-identity/internal/testdata/vectors/caller.json` — create
- `services/xstockstrat-identity/internal/testdata/vectors/wire.json` — create
- `services/xstockstrat-identity/internal/token/token_test.go` — create
- `services/xstockstrat-identity/internal/token/claims_test.go` — create
- `services/xstockstrat-identity/internal/credential/password_test.go` — create
- `services/xstockstrat-identity/internal/credential/secrets_test.go` — create
- `services/xstockstrat-identity/internal/caller/caller_test.go` — create
- `services/xstockstrat-identity/internal/wire/roles_test.go` — create
- `services/xstockstrat-identity/internal/wire/time_test.go` — create
- `services/xstockstrat-identity/internal/wire/json_test.go` — create
- `services/xstockstrat-identity/internal/dbtls/dbtls_test.go` — create (byte-identical copy)
- `services/xstockstrat-identity/internal/dbtls/guard_test.go` — create (byte-identical copy)
- `services/xstockstrat-identity/go.mod`, `services/xstockstrat-identity/go.sum` — modify (only if `go mod tidy` changes them)
- `docs/roadmap/features/394-identity-go-port/ported-cases.tsv` — modify

**Reviewers**: Service owner — `xstockstrat-identity` — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config); Security — JWT claims minimal, API key scoping correct

**Codebase Evidence**:
- Debate D-21: vectors are generated by running the Node code and committed as test data in the service (`internal/testdata/vectors/`): JWT mint, JWT verify (result, class, clock), bcrypt (Node and Python hashes; 71/72/73/80 bytes; NUL; malformed), access scope, header join, node-pg milliseconds, Struct JSON. D-5: the exact class per input is pinned by vectors crossing {bad payload, null payload} × {good, bad, empty signature, alg none}. Design § Open Risks: the verify vectors include mutated valid tokens.
- `docs/roadmap/ledger/insights.md:3933-3937` — known-answer vectors come from a reference outside the code under test; the fixture header records SHA, date and how it was produced.
- `I/package.json:32-33` — `jsonwebtoken ^9.0.2`, `bcrypt ^5.1.1` (lockfile: `jsonwebtoken@9.0.3`, `bcrypt@5.1.1`, root `pnpm-lock.yaml:2096,2896`); `I/node_modules` is installed in this session and `node --test` runs (228 cases, this session). `scripts/pyproject.toml:9-15` — the `dev` extra carries Python `bcrypt>=4.2`.
- The two shared files stay consumed (PLAT-23, D-21): `scripts/testdata/identity-role-wire-vectors.json` (hex goldens of four messages; today read by `I/src/__tests__/roleWire.test.ts`, 6 cases) and `scripts/testdata/oidc-issuer-vectors.json` (`mode`, `refusals`); both are in identity's CI path filter (`.github/workflows/ci.yml:62`).
- `L@/internal/dbtls/dbtls_test.go` (330 lines, 8 tests, `:140-308`) and `guard_test.go` (75 lines: `guardedTokens` = `TLSConfig`, `InsecureSkipVerify`, `pgx.Connect(`, `pgxpool.New(`; walks every non-test `.go` file of the service outside `internal/dbtls`; self-test `:62`). Neither imports a module-local package.
- Node suites replaced here: `dbTls.test.ts` (14 cases), `roleWire.test.ts` (6), and the pure-helper cases of `identityServiceImpl.test.ts` (`isBlockedDefaultAdmin`, `sessionResponse`, role maps) and `revokeToken.test.ts` (verification outcomes).
- Go fixture home (C-13): `internal/testdata/` (`docs/patterns/test-data-inventory.md:82`); precedent `P/internal/testdata/`.

**TDD**: `red-green required`

**Covers**: `AC-1, AC-3, AC-4, AC-5, AC-6, AC-7, AC-9, AC-12, AC-13, AC-14, AC-15, AC-19`

**Instructions**:
1. Generate the vector files with session tooling kept in the scratchpad (not committed): Node scripts run with `I/node_modules` at `BASE` (`jsonwebtoken`, `bcrypt`, grpc-js `Metadata`, the `pg` date parser, `JSON.stringify`) and, for the Python hashes, `bcrypt` from the `scripts` dev environment. Each file is `{"provenance": {base_sha, node_version, package versions, generated_on, how}, "cases": [...]}`. Contents:
   - `jwt_mint.json` — `{secret, claims, now, ttl} → token` for: first-party (no `aud`), `aud` present, `aud ""`, empty roles, `roles` with three entries, an email holding `<`, `&`, `"`, `\`, U+2028 and a non-ASCII letter, TTL 0 and −5;
   - `jwt_verify.json` — `{token, secret, now, ignore_expiry} → {ok, class, claims}`: valid tokens; `now == exp` and `now == exp − 1`; `nbf` in the future; no `exp`; `exp`/`nbf` as string, null, bool; wrong secret; `alg` `none`, `HS512`, `hs256`; no `typ`; padded, `+`/`/` and space-wrapped tokens; a non-canonical last signature character; empty signature; the D-5 cross {bad payload, `null` payload, number/array/string payload} × {good, bad, empty signature, `alg none`}; duplicate keys; each valid token mutated by one character in each segment;
   - `bcrypt.json` — `{password_b64, hash, expect}` with Node and Python hashes: ASCII, `pässword`, empty, 71/72/73/80 bytes, embedded NUL, a `$2a$` hash, `$2y$`/`$2x$`/`$2$`, truncated and over-long hashes, garbage;
   - `caller.json` — access-scope inputs → grant/deny (recon § Observed list plus `"4 "`, `" 4"`, `4.9`, `1e2`, `-0`, `2147483652`, `99999999999999999999`) and header-line lists → the value Node's `first` sees (duplicates, lines with surrounding space or tab, empty lines);
   - `wire.json` — timestamp texts → node-pg milliseconds (fractions `.57`, `.115`, `.999999`, `.000001`, none); `seconds → Date` (1.9995, −1.5, 0, 8.64e12, 8.64e12 + 1, NaN); Struct JSON cases (nested, `-0`, large integers, unicode, empty object).
2. `internal/testdata/vectors.go` — one loader (`Load[T](t, name)`) used by the four packages (more than one consumer, so it is central, C-13). No other fixture is created in this step.
3. Tests, RED first against naive stubs (`Mint` built with `encoding/json` and a map; `Verify` checking the signature before the payload; `Hash` without the prefix rewrite; `HasAdminScope` with `strconv.Atoi`; `NodePgTime` as `Truncate(time.Millisecond)`), then GREEN:
   - AC-1, AC-3: every `jwt_mint.json` token is reproduced byte for byte (so jsonwebtoken accepts what Go mints); the decoded header is `{"alg":"HS256","typ":"JWT"}`; payload keys in the stated order; no `aud` key for a nil audience;
   - AC-3, AC-4, AC-5: every `jwt_verify.json` case returns the recorded outcome and class; `Reason` maps the classes per D-5; `ignoreExpiry` accepts an expired token and still refuses a wrong signature; `ValidateClaims` defaults, truncation, `ErrSerialize` and `ErrClaimType` (D-6); `UserID` per D-7;
   - AC-6, AC-7: `Hash` returns 60 characters starting `$2b$10$`; a hash of an 80-byte password verifies its first 72 bytes and not its first 71; every `bcrypt.json` case; `BlockedDefaultAdmin` is true only for the exact seed hash with `production`; `Verify("admin", SeedAdminHash)` is true (the block is a policy, not a broken hash);
   - AC-9: `NewClientID` matches `^oauthc_[0-9a-f]{32}$`, `NewAuthCode` `^[0-9a-f]{64}$`, `NewRefreshToken` parses as UUID version 4; `PKCEChallenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk") == "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"`; `SHA256Hex` against a known answer;
   - AC-12: every `caller.json` scope and header case; AC-15: `PeerDNSNames`/`HasPeerSAN` with the fake of `M/internal/service/authz_test.go:16-29` — verified leaf matches exactly, an unverified chain or no peer yields nothing, a prefix does not match;
   - AC-13: role maps both ways incl. an unknown string, `ROLE_UNSPECIFIED` in a request, a NULL element; the four records of `scripts/testdata/identity-role-wire-vectors.json` decode and re-encode to the same bytes with the Go stubs (port of `roleWire.test.ts`); `oidc-issuer-vectors.json` `mode` values equal the three `AuthMode*` constants of Step 1;
   - AC-14: `StructJSON` and `MetadataStruct` cases of `wire.json`; `NodePgTime` and `SecondsToTimestamp` cases.
4. `dbtls_test.go`, `guard_test.go` — copy byte-identically from the feature-393 source (AC-19: a TLS URL with an empty CA returns the fail-closed error). The guard walks every non-test file of `I/`, `internal/testdata/*.go` included: none may contain `TLSConfig`, `InsecureSkipVerify`, `pgx.Connect(` or `pgxpool.New(`.
5. `ported-cases.tsv`: add the rows of `dbTls.test.ts` (14), `roleWire.test.ts` (6) and of each `identityServiceImpl.test.ts` / `revokeToken.test.ts` case whose assertion now lives in these packages.
6. C-13 verdict: vectors are data files read through the one loader; no domain literal is declared twice.

**Verification**:
```bash
# BUILD, LINT, COVERAGE (§ Common commands) — total >= 40.0%
(cd services/xstockstrat-identity && GOWORK=off go test ./internal/token/... ./internal/credential/... ./internal/caller/... ./internal/wire/... ./internal/dbtls/... -race -count=1 -v | grep -E "^--- (PASS|FAIL)" | sort | uniq -c)   # PASS only
V=services/xstockstrat-identity/internal/testdata/vectors
for f in jwt_mint jwt_verify bcrypt caller wire; do jq -e '.provenance.base_sha | startswith("0db7a791")' "$V/$f.json" >/dev/null && jq -e '.cases | length > 0' "$V/$f.json" >/dev/null || echo "bad: $f"; done   # no output
for f in dbtls_test.go guard_test.go; do S=services/xstockstrat-ledger/internal/dbtls/$f
  if test -f "$S"; then cmp "$S" services/xstockstrat-identity/internal/dbtls/$f
  else git show origin/claude/friendly-newton-lgk1l3:"$S" | cmp - services/xstockstrat-identity/internal/dbtls/$f; fi; done
grep -rn "func Load\[" --include="*.go" services/xstockstrat-identity | grep -v "internal/testdata/"   # no output: one loader
# NODE (§ Common commands) still passes
```

---

### Step 5 — service: `repository` (pool, every SQL statement, the two transactions, link insert)

**Status**: `done`
**Service**: `xstockstrat-identity`
**Files**:
- `services/xstockstrat-identity/internal/repository/pool.go` — create
- `services/xstockstrat-identity/internal/repository/repo.go` — create
- `services/xstockstrat-identity/internal/repository/sessions.go` — create
- `services/xstockstrat-identity/internal/repository/oauth.go` — create
- `services/xstockstrat-identity/internal/repository/users.go` — create
- `services/xstockstrat-identity/internal/repository/links.go` — create
- `services/xstockstrat-identity/go.mod`, `services/xstockstrat-identity/go.sum` — modify

**Reviewers**: Service owner — `xstockstrat-identity` — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config)

**Codebase Evidence**:
- `L@/internal/repository/pool.go:13-22` — `NewPool(ctx, cfg *pgxpool.Config)`; `DB_POOL_MAX` applied only when `strconv.ParseInt(…, 10, 32)` succeeds with `n > 0`. `I/src/index.ts:30-36` — pool `max: parseInt(DB_POOL_MAX ?? '2')`, then `SELECT 1`. Root `CLAUDE.md:224` — identity is a direct service with pool 2 (F-06).
- `T/internal/repository/trading_repo.go:19,41` — `dbQuerier` interface and `NewTradingRepoWithDB(db dbQuerier)` (the pgxmock seam).
- SQL, all in `impl`: password user `:199-202`; refresh-token insert `:381-385` (`NOW() + ($3 || ' seconds')::interval`, `client_id` `$4`); rotation `:399-419` (claim `:400-411` with optional `, last_used_at = NOW()`, `RETURNING rt.user_id, rt.client_id, u.email, u.roles`; `ROLLBACK` on no row `:412-415`; successor insert `:418`; `COMMIT` `:419`; best-effort `ROLLBACK` on error `:421-423`); redemption `:434-455` (claim `:437-442`); revoke-all `:330-333` (same statement at `:919-922`, `:1008-1011`); client insert `:475-479` (`client_name` `|| null`); client read `:500-503`; redirect URIs `:527-530`; code insert `:538-543` (`resource || null`, `interval '60 seconds'`); code read `:564-571`; authorized apps `:651-665`; app revoke `:691-695`; metadata select `:125,:141-144`; metadata update `:150-158,:743-747` (SET order phone, display_name, metadata, then `metadata_updated_at = NOW()`); user insert `:855-860`; list `:878-880`; get `:893-896`; password update `:913-916`; roles `:944-955`, existence `:957-960`; active `:986-997`; resolve `:1056-1060`; session user `:1077-1080`; link insert `:1143-1146`, owner lookup `:1152-1155`, retry `:1156-1159`; issuers `:1169-1172`. Admin directory: `I/src/grpc/adminDirectory.ts:47-49`.
- Constraint names (`I/src/grpc/externalIdentity.ts:17-18`, `I/migrations/007_external_identities.up.sql:8-9`): `external_identities_pkey`, `external_identities_issuer_user_key`. `I/migrations/006_user_metadata.up.sql:8` CHECK `users_metadata_size`.
- Design: D-10 (pgx default execution mode; every uuid, text, interval and jsonb argument a Go `string`, TTL through `strconv`; `[]string` never nil for `text[]`; columns named; uuid columns read as strings), D-11 (one acquired connection per transaction; `insertLink` maps 23505 by `ConstraintName` with one retry), D-12 (`PgError.Message` for server errors, never `err.Error()`), D-13 (`wire.NodePgTime` on every timestamp read), D-27 (arrays scanned as `[]*string`), R-4 (no exec/simple mode).
- Recon § Observed (Database errors): an `int64` argument to `($3 || ' seconds')::interval` fails to encode in the default mode — it must be a string. `fails.md:3199` (2026-11-04 `offline-account-full-pnl`): JSON bound as `[]byte` reaches a JSONB column as `bytea`; bind a `string`.
- `impl:418,:447` — the successor token and the TTL read happen after the claim succeeded (`issueRefreshToken` reads `this.refreshTtlSeconds` at `:384`).

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `pool.go` — `NewPool(ctx, cfg *pgxpool.Config) (*pgxpool.Pool, error)`: `MaxConns` = `DB_POOL_MAX` when it parses to an integer > 0, else **2** (FR-12(h)); no `DB_PGBOUNCER` handling. `cfg` comes only from `dbtls.PoolConfig`. pgxpool's default idle and lifetime limits are not overridden (FR-12(j)).
2. `repo.go` — `Repo` with `New(pool)` and `NewWithDB(db)` over a small interface (the `T/…/trading_repo.go:19` pattern, with `Begin`); row types (`PasswordUser`, `UserRow`, `MetadataRow`, `ClientRow`, `AuthCodeRow`, `AppRow`, `RotatedRow`); `ErrorText(err) string` returning `PgError.Message` for a server error, else `err.Error()` (D-12), and `SQLState(err) string`, `Constraint(err) string`. Every statement keeps the SQL text of its `impl` line (whitespace aside), names its columns, binds uuid/text/interval/jsonb as Go `string`, `text[]` as a non-nil `[]string`, and reads uuid columns as `string`, arrays as `[]*string`, timestamps through `wire.NodePgTime`.
3. `sessions.go` — `PasswordUserByEmail`, `PasswordUserByID` (`:199-202`); `InsertRefreshToken(ctx, userID, tokenHash string, ttlSeconds int64, clientID *string)` (`:381-385`; TTL bound as `strconv.FormatInt`); `RevokeRefreshTokens(ctx, userID)` (`:330-333`);
   `RotateRefreshToken(ctx, tokenHash string, touchLastUsed bool, successor func() (tokenHash string, ttlSeconds int64)) (*RotatedRow, error)` — `Begin` → the claim of `:400-411` → no row: `Rollback`, return `(nil, nil)` → else call `successor` (so a refused rotation reads no config key and draws no randomness, `:418`), insert with the claimed row's `client_id` → `Commit`; any error rolls back best-effort and is returned;
   `RedeemAuthCode(ctx, codeHash, userID, clientID string, successor func() (string, int64)) (redeemed bool, err error)` — the same shape with the claim of `:437-442`.
4. `oauth.go` — `InsertOAuthClient` (`client_name ""` → NULL), `OAuthClient`, `ClientRedirectURIs`, `InsertAuthCode` (`resource ""` → NULL), `AuthCode`, `AuthorizedApps`, `RevokeAuthorizedApp`.
5. `users.go` — `UserMetadata`; `UpdateUserMetadata(ctx, userID string, phone, displayName, metadataJSON *string)` building the SET list in the order of `:154-156` from the non-nil arguments; `InsertUser`; `ListUsers`; `User`; `UpdatePasswordHash` (returns the email, or not found); `SetUserRoles(ctx, userID string, roles []string, hasAdmin bool)` and `SetUserActive(ctx, userID string, active bool)` with the guarded UPDATE verbatim (`:944-955`, `:986-997`); `UserExists`; `AdminUserIDs` (`adminDirectory.ts:47-49`).
6. `links.go` — `ResolveExternalIdentity`, `SessionUser`, `LinkIssuers`; `InsertLink(ctx, issuer, subject, userID string) (refusal string, err error)` reproducing `:1136-1162`: a 23505 on `external_identities_issuer_user_key` → `already linked to this issuer`; on `external_identities_pkey` → owner lookup: the owner equal to `userID` **as raw text** → `already linked to this issuer`, another owner → `account already linked`, no owner → one retry, then the error; any other error or constraint is returned.
7. No method reads the clock, a config key or the environment; none logs. Request cancellation is not this package's concern (the service detaches the context, D-15).

**Verification**:
```bash
# BUILD and LINT (§ Common commands), then:
grep -n "SELECT \*" services/xstockstrat-identity/internal/repository/*.go          # no output
grep -rn "QueryExecMode" services/xstockstrat-identity/internal/repository/*.go                      # no output: no exec-mode override
grep -rn "err.Error()" services/xstockstrat-identity/internal/repository/*.go | grep -v "_test.go"   # exactly 1 hit, inside ErrorText
# NODE (§ Common commands) still passes
```

---

### Step 6 — test: `repository` unit suite, real-Postgres suite, `identity-db-test`

**Status**: `done`
**Service**: `xstockstrat-identity`
**Files**:
- `services/xstockstrat-identity/internal/testdata/db.go` — create (`//go:build dbtest`)
- `services/xstockstrat-identity/internal/testdata/users.go` — create
- `services/xstockstrat-identity/internal/repository/pool_test.go` — create
- `services/xstockstrat-identity/internal/repository/repo_test.go` — create
- `services/xstockstrat-identity/internal/repository/sessions_dbtest_test.go` — create
- `services/xstockstrat-identity/internal/repository/oauth_dbtest_test.go` — create
- `services/xstockstrat-identity/internal/repository/users_dbtest_test.go` — create
- `services/xstockstrat-identity/internal/repository/links_dbtest_test.go` — create
- `services/xstockstrat-identity/go.mod`, `services/xstockstrat-identity/go.sum` — modify
- `.github/workflows/ci.yml` — modify
- `docs/roadmap/features/394-identity-go-port/ported-cases.tsv` — modify

**Reviewers**: Service owner — `xstockstrat-identity` — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config)

**Codebase Evidence**:
- Debate D-29: a uniquely named database per test, created from `I/migrations/*.up.sql` in order, dropped on cleanup (`internal/testdata/db.go`, `//go:build dbtest`); the helper removes the row seeded by migration 002 unless the test asks for it; URL env `IDENTITY_DB_TEST_URL`; unset is fatal when `CI=true`, a skip otherwise; CI job `identity-db-test` runs `go test -tags dbtest -race -count=1 -p 1 ./internal/...` against a bare PostgreSQL service (no migrator).
- `I/migrations/` — `000_schema` … `007_external_identities` (8 `.up.sql` files); plain SQL, no `${…}` placeholder and no extension (`grep`, this session); `002_seed_admin.up.sql` inserts `admin@localhost` with roles `{admin,trader}` (`ON CONFLICT (email) DO NOTHING`).
- `L@/internal/repository/dbtest_helpers_test.go:22-31` — `t.Fatal` when the URL env is unset under `CI=true`, else `t.Skip`; `:36-45` the pool is built through `dbtls.PoolConfig(url, "")`.
- `.github/workflows/ci.yml:1105-1154` `portfolio-db-test` (the Go template: `if:` `:1109-1114`, the `timescaledb` service `:1116-1129`, `setup-go` `:1133-1136`, migrator steps `:1138-1146`, the test step `:1148-1154` with `GOWORK: "off"`, `CI: "true"`); `ci-gate` `needs` `:1548-1551` and echo lines `:1583-1586`. The `migrations` path filter (`:89-90`) is `services/*/migrations/**`.
- `P/internal/repository/fill_apply_repo_test.go:64,80` — `pgxmock.NewPool()` with `ExpectBegin`/`ExpectCommit`.
- Node cases replaced: the SQL-shape cases of `identityServiceImpl.test.ts` (rotation and redemption statements, last-admin UPDATE text, metadata SET builder, link constraint mapping in `externalIdentity.test.ts:352`). `fails.md:3514` — the Node suite asserted SQL text only and missed a non-atomic rotation; the atomicity proof must run on a real database.
- Durable rules this step keeps: `I/acceptance/fix-identity-auth-code-race.feature` (`@AC-1..6 @265`), `I/acceptance/fix-identity-ledger-test-suites.feature` (`@AC-1 @252`: removing single-use revocation on OAuth refresh must fail a test — design § Business Rules Touched).
- `I/src/__tests__/fixtures/users.ts` (`USER_ROW`) and its catalog `INVENTORY.md`.

**TDD**: `red-green required`

**Covers**: `AC-1, AC-5, AC-8, AC-9, AC-10, AC-11, AC-13, AC-14, AC-16`

**Instructions**:
1. `internal/testdata/db.go` (`//go:build dbtest`) — `NewDatabase(t, opts ...Option) (url string)`: read `IDENTITY_DB_TEST_URL` (fatal under `CI=true`, skip otherwise); connect through `dbtls.ConnConfig(url, "")` + `pgx.ConnectConfig` (the guard forbids `pgx.Connect(`); `CREATE DATABASE identity_test_<random>`; apply `I/migrations/*.up.sql` in lexical order, located relative to this source file (`runtime.Caller`), failing on an empty file list; delete the migration-002 row unless `WithSeedAdmin()`; `t.Cleanup` drops the database `WITH (FORCE)`. Tests build the production pool from that URL themselves (`dbtls.PoolConfig` + `repository.NewPool`): **no file of `internal/testdata` imports `internal/repository`, `internal/service`, `internal/audit` or `internal/wire`** — `wire`'s own tests import `testdata`, so such an import is a cycle. Tests never call `t.Parallel()` and run with `-p 1`.
2. `internal/testdata/users.go` — port of `fixtures/users.ts` (`UserRow(overrides ...)`), consumed by this step's pgxmock tests and by Steps 10 and 11 (second consumer in sight, so it is central — C-13). It is a plain struct of column values (no `repository` type — the cycle rule of item 1); each consumer maps it to its own row type.
3. `pool_test.go` — `DB_POOL_MAX` unset, `""`, `"0"`, `"abc"`, `"-2"`, `"3abc"` → `MaxConns == 2`; `"3"` → 3.
4. `repo_test.go` (pgxmock) — the emitted SQL and bind list of every statement of Step 5, asserted with the Go type of each argument (uuid/text/interval/jsonb as `string`; `text[]` as a non-nil `[]string` even for an empty role list — O-5); the two transaction sequences `Begin` → claim → `Rollback` (no row; `successor` not called) and `Begin` → claim → insert → `Commit`; an insert error → `Rollback` and the error; `InsertLink` for each 23505 constraint, the retry and its second miss; `ErrorText` returns `PgError.Message` for a server error and the driver text otherwise; NULL array elements scan.
5. Real-Postgres suites (`//go:build dbtest`), RED first for the two races and the failed insert (against a `RotateRefreshToken`/`RedeemAuthCode` that claims and inserts on two pool connections without a transaction):
   - AC-1, AC-9: an inserted refresh token row holds the given SHA-256 hex with `client_id` NULL; an auth code row stores the hash, `resource ""` as NULL, and expires 60 s after `NOW()`;
   - AC-8: 8 goroutines call `RotateRefreshToken` with one hash at pool size 2 → exactly 1 returns a row, 7 return none; exactly 1 unrevoked row remains for the user; AC-11: with `touchLastUsed` the old row has `revoked_at` and `last_used_at` set and the successor carries the old row's `client_id`; an expired or revoked token and an inactive user claim nothing;
   - AC-10: 8 goroutines call `RedeemAuthCode` with one code → exactly 1 redeems; exactly 1 refresh-token row exists for that client and user;
   - a failed successor insert (a `successor` returning a `token_hash` that already exists) leaves the presented token unrevoked and the code unconsumed (FR-5);
   - AC-5: `RevokeRefreshTokens` sets `revoked_at` on every unrevoked row of the user and on none of another user's; zero rows is not an error;
   - AC-13: `InsertUser` twice with one email → SQLSTATE 23505; the last-admin guard: with exactly one active admin, `SetUserRoles` without `admin` and `SetUserActive(false)` change nothing; with two active admins, two concurrent demotions of each other end with at least one active admin; `SetUserRoles` with an empty list stores `{}`; a stored `{admin,auditor}` reads back with both strings;
   - AC-14: `UpdateUserMetadata` with only `displayName = ""` stores `""` and leaves `phone`; a 9000-byte metadata object → SQLSTATE 23514; `MetadataStruct` of the stored value round-trips;
   - AC-16: `InsertLink` — same `(issuer, subject)` for another user → `account already linked`; a second subject of the same issuer for one user → `already linked to this issuer`; the same link again → `already linked to this issuer`; an upper-case form of the owner's UUID → `account already linked` (raw-text comparison, design § Per-RPC 25 trap);
   - a malformed UUID in each uuid parameter position returns an error whose `ErrorText` is the server's `invalid input syntax for type uuid: "…"` (FR-12(b) keeps this text);
   - timestamps read back with millisecond precision per `NodePgTime`; `AdminUserIDs` lists active admins only.
6. `.github/workflows/ci.yml` — add job `identity-db-test` after `portfolio-db-test`, modeled on it: the same `timescaledb` service block; `if:` on `xstockstrat-identity`, `migrations`, `proto`, `ci`, `go-shared`; `setup-go` with `cache-dependency-path: services/xstockstrat-identity/go.sum`; **no** migrator steps (D-29); final step in `services/xstockstrat-identity` with `GOWORK: "off"`, `CI: "true"`, `IDENTITY_DB_TEST_URL: postgres://xstockstrat:ci-only@localhost:5432/xstockstrat?sslmode=disable`, command `go test -tags dbtest -race -count=1 -p 1 ./internal/...`. Add `- identity-db-test` to `ci-gate` `needs` and an `echo "identity-db-test: ${{ needs.identity-db-test.result }}"` line beside the other db-test lines.
7. `ported-cases.tsv`: add the rows of the Node cases whose assertion now lives in this package.

**Verification**:
```bash
# BUILD, LINT, COVERAGE and DBTEST (§ Common commands) — coverage total >= 40.0%
(cd services/xstockstrat-identity && CI=true GOWORK=off go test -tags dbtest -race -count=3 -p 1 -run 'Rotate|Redeem' -v ./internal/repository/... | grep -E "^--- (PASS|FAIL|SKIP)" | cut -d' ' -f2 | sort | uniq -c)   # "PASS:" only, a non-zero multiple of 3
grep -rn "internal/repository\|internal/service\|internal/audit\|internal/wire" services/xstockstrat-identity/internal/testdata/*.go   # no output: the cycle rule
grep -rn "t.Parallel()" services/xstockstrat-identity/internal/repository/ services/xstockstrat-identity/internal/testdata/   # no output
psql "$IDENTITY_DB_TEST_URL" -Atc "SELECT count(*) FROM pg_database WHERE datname LIKE 'identity_test_%'"   # 0: every test database was dropped
python3 -c "
import yaml
j = yaml.safe_load(open('.github/workflows/ci.yml'))['jobs']
t = j['identity-db-test']
assert 'identity-db-test' in j['ci-gate']['needs']
assert not any('migrat' in (s.get('name') or '').lower() for s in t['steps'])
assert t['steps'][-1]['run'].strip() == 'go test -tags dbtest -race -count=1 -p 1 ./internal/...'
assert t['steps'][-1]['env']['CI'] == 'true' and 'IDENTITY_DB_TEST_URL' in t['steps'][-1]['env']
print('identity-db-test ok')"
grep -rn "func UserRow" --include="*.go" services/xstockstrat-identity | grep -v "internal/testdata/"   # no output: one declaration site
# NODE (§ Common commands) still passes
```

---

### Step 7 — service: `audit` (best-effort ledger `AppendEvent` client)

**Status**: `done`
**Service**: `xstockstrat-identity`
**Files**:
- `services/xstockstrat-identity/internal/audit/audit.go` — create
- `services/xstockstrat-identity/go.mod`, `services/xstockstrat-identity/go.sum` — modify (only if `go mod tidy` changes them)

**Reviewers**: Service owner — `xstockstrat-identity` — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config)

**Codebase Evidence**:
- `I/src/grpc/ledgerAudit.ts:15` `PROPAGATED_HEADERS`; `:33-36` client with mTLS pinned to `xstockstrat-ledger`; `:40-45` only non-empty headers are forwarded, values from `first`; `:46-55` request (`eventType`, `sourceService: 'xstockstrat-identity'`, `streamKey: user:<target>`, `correlationId: traceId`, `payload`, `idempotencyKey` = `type:target:trace` or `''`); `:56-65` duration recorded in a `finally` (seconds); `:66-72` failure: `recordAuditFailure(eventType)` and ERROR `ledger audit append failed (best-effort)` with `eventType` and `error` (the grpc-js message `<code> <NAME>: <details>`); no deadline is set on the call.
- Design § Audit payloads (table) and D-17 (explicit per-call metadata, no deadline, client keepalive 30 s/10 s/PermitWithoutStream, `ClientStatsHandler`, lists as `[]any`), D-32 (the `error` field reproduces `<code> <NAME>: <details>` from the Go status), R-3 (not the generic propagation interceptor: it forwards the first raw value and empty headers — `P/internal/middleware/propagation.go:27-49`).
- Header propagation (step-constraints §B; `docs/patterns/header-propagation.md:130` names this call site): this is identity's one outbound per-request gRPC call. The mechanism is the explicit per-call metadata of `ledgerAudit.ts:40-45`, kept as it is (C-03, PLAT-4).
- Client dial pattern: `T/internal/service/trading.go:214-218` `clientKeepAlive` (30 s / 10 s / `PermitWithoutStream`), `:233-237` `mtls.ClientConfig("xstockstrat-ledger")` + `grpc.NewClient(…, telemetry.ClientStatsHandler())`.
- Durable rule: `I/acceptance/signal-map-instrumentation.feature` `@AC-52 @294` — AppendEvent has no deadline (design § Business Rules Touched: PRESERVE).
- `packages/proto/ledger/v1/ledger.proto` — `AppendEventRequest` fields `event_type`, `source_service`, `stream_key`, `correlation_id`, `payload` (`google.protobuf.Struct`), `idempotency_key`, `user_id`, `occurred_at`, `metadata`; Go stubs exist under `packages/proto/gen/go/ledger/v1/`.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `audit.Client` with `New(endpoint string) (*Client, error)` — `mtls.ClientConfig("xstockstrat-ledger")`, a package-level `clientKeepalive keepalive.ClientParameters` with the values of `T/…/trading.go:214-218`, `telemetry.ClientStatsHandler()`, **no** interceptor (R-3); `grpc.NewClient` does not connect at construction. `NewWithClient(ledgerv1.LedgerServiceClient)` for tests. Export the interface the service depends on, `Appender { Append(ctx context.Context, eventType, targetUserID string, md metadata.MD, payload map[string]any) }`, and `Noop`.
2. `Append` (never returns an error, never panics):
   - `trace = caller.First(md, "x-trace-id")`; outgoing metadata holds `x-user-id`, `x-access-scope`, `x-trace-id` each only when its `caller.First` value is non-empty (new outbound call path: all three headers are forwarded — C-03);
   - request: `EventType`, `SourceService: "xstockstrat-identity"`, `StreamKey: "user:" + targetUserID`, `CorrelationId: trace`, `Payload` from `structpb.NewStruct(payload)` (callers pass lists as `[]any`), `IdempotencyKey` = `eventType + ":" + targetUserID + ":" + trace` or `""` without a trace; `UserId`, `OccurredAt`, `Metadata` unset;
   - the call uses a context without deadline and without the caller's cancellation (`context.WithoutCancel`), so a slow ledger is waited for as in Node (`@AC-52 @294`);
   - `telemetry.RecordAuditAppendDuration` on every attempt, success or failure, in seconds;
   - failure (payload conversion included): `telemetry.RecordAuditFailure(ctx, eventType)` and `slog.ErrorContext(ctx, "ledger audit append failed (best-effort)", "eventType", eventType, "error", text)` with `text` = `<code number> <CODE NAME>: <status message>` for a gRPC status (D-32), the error text otherwise.

**Verification**:
```bash
# BUILD and LINT (§ Common commands), then:
grep -n "x-user-id\|x-access-scope\|x-trace-id\|caller.Header" services/xstockstrat-identity/internal/audit/audit.go   # the three headers are set on the outgoing call
grep -n "WithTimeout\|WithDeadline\|UnaryClientInterceptor" services/xstockstrat-identity/internal/audit/audit.go    # no output
# NODE (§ Common commands) still passes
```

---

### Step 8 — test: `audit` against a fake ledger

**Status**: `done`
**Service**: `xstockstrat-identity`
**Files**:
- `services/xstockstrat-identity/internal/testdata/ledger.go` — create
- `services/xstockstrat-identity/internal/audit/audit_test.go` — create
- `docs/roadmap/features/394-identity-go-port/ported-cases.tsv` — modify

**Reviewers**: Service owner — `xstockstrat-identity` — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config)

**Codebase Evidence**:
- `P/internal/testdata/ledger.go` — a fake ledger in the Go fixture home (precedent for the file name and place).
- `I/src/__tests__/fixtures/collectingReader.ts`, `otlpReceiver.ts`; `P/internal/telemetry/instruments_test.go:27-88` (`newReaderProvider`, `collect`, `counterSum`, `histogramCount`).
- Node cases replaced: the `ledgerAudit` cases of `identityServiceImpl.test.ts` (headers forwarded, idempotency key, failure counted, `:1353` no secret key in a payload) and `identityServiceImpl.otlp.test.ts` (2 cases: the failure line and counter reach the exporter).
- acceptance.feature AC-17: `event_type "identity.user.deactivated"`, `stream_key "user:u-1"`, `correlation_id "t-9"`, `idempotency_key "identity.user.deactivated:u-1:t-9"`, headers `x-user-id "a-1"`, `x-access-scope "4"`, `x-trace-id "t-9"`, payload `{"acting_admin_user_id":"a-1","target_user_id":"u-1","target_email":"ada@example.com","active":false}`.

**TDD**: `red-green required`

**Covers**: `AC-17`

**Instructions**:
1. `internal/testdata/ledger.go` — `FakeLedger`: an in-process `LedgerServiceServer` over bufconn that records each `AppendEventRequest` with its incoming metadata, can be told to fail with a status, to stall until released, or to be unreachable; returns a `ledgerv1.LedgerServiceClient` (never an `audit` type — the cycle rule of Step 6). Consumers: this step, Step 10 and Step 11 (C-13: central).
2. `audit_test.go`, RED first for the header and failure cases (against an `Append` that forwards all three headers unconditionally and returns the error):
   - AC-17: the request and outgoing metadata equal the scenario's values exactly; `user_id`, `occurred_at`, `metadata` unset;
   - no `x-trace-id` → `correlation_id ""`, `idempotency_key ""`, and the header is absent (not empty); an absent `x-user-id` is not sent; a duplicated inbound header is forwarded as the `", "`-joined value;
   - `updated_fields: []any{"phone","displayName"}` arrives as a list; a payload holding `[]string` is counted as a failure, not a panic;
   - ledger failing with `UNAVAILABLE` "down" → `identity.audit.failures{event_type}` +1, ERROR `ledger audit append failed (best-effort)` with `eventType` and `error == "14 UNAVAILABLE: down"`; `Append` returns normally; an unlisted event type is labelled `other`;
   - `identity.audit.append.duration` count +1 on success and on failure;
   - a caller context cancelled before the fake answers does not abort the call; the outgoing context has no deadline (assert in the fake);
   - the client is built with keepalive `{30 s, 10 s, PermitWithoutStream}` (assert the package variable `clientKeepalive`; `audit_test.go` is an in-package test).
3. `ported-cases.tsv`: add the rows of the audit cases and of `identityServiceImpl.otlp.test.ts` (2).

**Verification**:
```bash
# BUILD, LINT, COVERAGE (§ Common commands) — total >= 40.0%
(cd services/xstockstrat-identity && GOWORK=off go test ./internal/audit/... -race -count=1 -v | grep -E "^--- (PASS|FAIL)" | sort | uniq -c)   # PASS only
grep -rn "type FakeLedger" --include="*.go" services/xstockstrat-identity | grep -v "internal/testdata/"   # no output
# NODE (§ Common commands) still passes
```

---

### Step 9 — service: gRPC `service` (26 handlers) and `cmd/server`

**Status**: `done`
**Service**: `xstockstrat-identity`
**Files**:
- `services/xstockstrat-identity/internal/service/server.go` — create
- `services/xstockstrat-identity/internal/service/tokens.go` — create
- `services/xstockstrat-identity/internal/service/oauth.go` — create
- `services/xstockstrat-identity/internal/service/metadata.go` — create
- `services/xstockstrat-identity/internal/service/admin.go` — create
- `services/xstockstrat-identity/internal/service/external.go` — create
- `services/xstockstrat-identity/cmd/server/main.go` — create
- `services/xstockstrat-identity/go.mod`, `services/xstockstrat-identity/go.sum` — modify

**Reviewers**: Service owner — `xstockstrat-identity` — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config); Security — JWT claims minimal, API key scoping correct

**Codebase Evidence**:
- `packages/proto/identity/v1/identity.proto:10-62` — `IdentityService`, 26 RPCs; `:5` `go_package … identity/v1;identityv1`; `optional` on `phone`, `display_name`, `metadata` (`:155-156,:163-165,:175-177`); Go stubs exist (`packages/proto/gen/go/identity/v1/identity_grpc.pb.go`).
- **design.md § Per-RPC behavior, entries 1–26, and § Audit payloads are the coding source (D-26)**; each entry cites its `impl` lines. Read this session and confirmed against the code: `impl:216-253` AuthenticateUser, `:258-283` ValidateToken, `:288-310` RefreshToken, `:315-340` RevokeToken, `:461-491` RegisterOAuthClient, `:496-515` GetOAuthClient, `:521-550` IssueAuthCode, `:556-611` ExchangeAuthCode, `:617-639` RefreshOAuthToken, `:647-679` ListAuthorizedApps, `:685-702` RevokeAuthorizedApp, `:708-724` GetUserMetadata, `:730-756` UpdateUserMetadata, `:762-774` AdminGetUserMetadata, `:781-811` AdminUpdateUserMetadata, `:835-845` `adminGate`, `:847-873` CreateUser, `:875-886` ListUsers, `:888-903` GetUser, `:905-933` UpdatePassword, `:935-976` SetUserRoles, `:978-1030` SetUserActive, `:1037-1048` `peerGate`/`ssoDisabled`, `:1050-1069` ResolveExternalIdentity, `:1071-1094` IssueSessionForUser, `:1096-1132` LinkExternalIdentity, `:1164-1178` GetExternalIdentityLinks; `I/src/grpc/adminDirectory.ts:37-54` ListAdminUserIds; `I/src/grpc/externalIdentity.ts:20-25` the peer SAN table, `:29-31` `peer not authorized for <Rpc>`.
- `impl:87-104` `sessionResponse` (reply shape of AuthenticateUser, RefreshToken, IssueSessionForUser); `:106-114` `toUserView`; `:129-138` `rowToUserMetadata`; `:162-166` `mapDbError`; `:32,:277-280` the process-wide log-once flag for `ValidateToken: JWT secret missing`.
- Debate: D-8 (missing `JWT_SECRET` per RPC), D-11 (mint placement: before the insert in login and exchange, after rotation in both refresh RPCs), D-12 (status mapping and logging per handler), D-15 (one unary interceptor detaches handlers with `context.WithoutCancel`), D-16 (gate order), D-19 (boot order, server options, shutdown), D-25 (the service's own log lines keep Node's messages and field names through `slog.*Context`; no `service` field).
- `I/src/index.ts:17-58` boot order and log texts (`db-tls: verifying server cert against DATABASE_CA_CERT`, `Config snapshot received`, `Database connected`, `Identity gRPC service listening on port <n>`); `:60-70` shutdown (flush in parallel, forced after 5000 ms).
- `L@/cmd/server/main.go:31-37` `keepaliveEnforcement` / `keepaliveParams`; `:42-54` `main` with the `healthcheck` subcommand; `:58-144` `run`; `:147-158` `newServer` (health service, no reflection); `:160-168` `healthcheck()` over `mtls.Probe`. `P/cmd/server/main.go:100-104` uses `MaxConnectionIdle: 60s` and `:109` reflection — neither is taken (D-19).
- grpc-go v1.83.2: the gzip codec registers when `google.golang.org/grpc/encoding/gzip` is imported (D-19, R-6).
- Config readers: `I/internal/config/config.go` `AccessTTLSeconds`, `RefreshTTLSeconds`, `AuthMode` (Step 1) — the only config reads of the service (D-18), so `scripts/config-wiring.json` needs no further receiver.
- Header propagation (step-constraints §B): the only outbound per-request call is `audit.Append` (Step 7), which forwards the three headers itself; this step adds no other client.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `server.go` — `Server` embedding `identityv1.UnimplementedIdentityServiceServer`, built by `New(repo Store, cfg *config.Watcher, audit audit.Appender, now func() time.Time)`; `Store` is the interface over the `repository.Repo` methods the handlers call (tests inject fakes). Helpers shared by the handlers:
   - `Detach` — the unary server interceptor `func(ctx, req, info, handler) { return handler(context.WithoutCancel(ctx), req) }` (D-15);
   - `adminGate(ctx)` → `status.Error(codes.PermissionDenied, "admin scope required")` unless `caller.HasAdminScope` (runs first in the eight admin RPCs, reads included — design § Per-RPC "Admin");
   - `peerGate(ctx, rpc)` → 7 `peer not authorized for <Rpc>` unless `caller.HasPeerSAN` with the table of `externalIdentity.ts:20-25` (ListAdminUserIds: `xstockstrat-notify`), before any header, config or database access;
   - `db13(ctx, name, err)` — `slog.ErrorContext(ctx, name+" failed", "error", text)` and `status.Error(codes.Internal, text)` with `text = repository.ErrorText(err)` (design notation DB13); `mapDB(err)` for CreateUser and the four metadata RPCs only (23505 → 6 `user already exists`, 23514 → 3 `metadata exceeds 8KB limit`, else 13 — D-12);
   - `mint(...)` and `session(...)` (the `sessionResponse` shape) using `token.Secret`, `token.Mint`, `cfg.AccessTTLSeconds()` read per mint, `wire.SecondsToTimestamp`.
2. `tokens.go`, `oauth.go`, `metadata.go`, `admin.go`, `external.go` — the 26 handlers, each implementing its design § Per-RPC entry line by line: check order, codes and messages, counters (labels of that entry), log lines with Node's message and field names (the traps the entries name: WARN field `user_id` vs INFO field `userId`; `refreshToken required` vs `refresh_token required`; no log on database errors in RevokeToken, GetOAuthClient, ListAdminUserIds; `updateUserMetadata failed` logged for code 3 too; `createUser failed` only for code 13; RefreshToken's internal path records no metric; `Tokens revoked` logged with 0 rows; no success log in IssueSessionForUser), every string test `== ""` with no trimming. Additionally:
   - `JWT_SECRET` missing per D-8 (Validate: read the environment before parsing; label `secret_missing`; ERROR `ValidateToken: JWT secret missing` once per process — a package-level `sync.Once`);
   - mint placement per D-11; rotation and redemption pass a `successor` closure that draws the new token (`credential.NewRefreshToken`) and reads `cfg.RefreshTTLSeconds()`;
   - ExchangeAuthCode: expiry compares `wire.NodePgTime(expires_at).UnixMilli() <= now().UnixMilli()` (D-13); `aud` = first non-empty of request `resource`, stored `resource`, `""` — always present; RefreshOAuthToken: `aud` = `resource`, `""` written (preserved finding); both reply `token_type: "Bearer"` and `expires_in` = the access TTL read at the mint;
   - RegisterOAuthClient replies `created_at = wire.Millis(now())` and echoes `client_name` as sent;
   - metadata RPCs: field presence from the generated `optional` pointers; `metadata` JSON through `wire.StructJSON`; replies always carry a non-nil `metadata` Struct, `phone`/`display_name`/`metadata_updated_at` unset only when NULL (D-14);
   - admin mutations call `audit.Append` and wait for it before replying, with the payload keys of design § Audit payloads ("request" = the raw request text; CreateUser's target is the **row** `user_id`; `roles` = the filtered strings written; `updated_fields` an ordered `[]any` of `phone`, `displayName`, `metadata`); `acting_admin_user_id` = `caller.UserID(md)`, present even when `""`;
   - LinkExternalIdentity: the handler returns its reply and the audit runs in a goroutine started after the handler's own work (D-17), with payload `{user_id, issuer, outcome: "linked"}`; the unknown/bad-password/blocked-seed cases all answer 9 `invalid credentials` with no WARN;
   - AuthenticateUser and LinkExternalIdentity take the application environment from `os.Getenv("APPLICATION_ENV")` at the call (`impl:206`).
3. `cmd/server/main.go` —
   - `main`: `healthcheck` subcommand first — `healthcheck() int` as `L@/cmd/server/main.go:160-168` (`mtls.Probe` on `127.0.0.1:<GRPC_PORT>`, SAN `xstockstrat-identity`, 3 s) — else `os.Exit` on `run(ctx)`'s result;
   - `run(ctx context.Context) error`, in this order (D-19): slog JSON + `telemetry.Init` (failure warns, never returns) → `config.LoadFromEnv` → `dbtls.PoolConfig` (error returned **before** anything connects; log `db-tls: verifying server cert against DATABASE_CA_CERT` when TLS) → `config.NewWatcher(endpoint, "identity", env)` → `WaitForSnapshot` → log `Config snapshot received` → `watcher.WatchAuthMode(ctx)` → `repository.NewPool` + `SELECT 1` → log `Database connected` → `audit.New(cfg.LedgerEndpoint)` → `mtls.ServerConfig` → `net.Listen` on `GRPC_PORT` → log `Identity gRPC service listening on port <n>` → serve. Boot does not require `JWT_SECRET` (D-8);
   - it serves the server built by `service.NewGRPCServer(creds, srv) (*grpc.Server, *health.Server)`, defined in `server.go` (D-1: the server options live in `service`, so the Step 10 harness and the Step 11 replay run the production server): mTLS creds; `grpc.StatsHandler(otelgrpc.NewServerHandler())`; `grpc.UnaryInterceptor(Detach)`; package-level `keepaliveEnforcement = keepalive.EnforcementPolicy{MinTime: 10 * time.Second, PermitWithoutStream: true}` and `keepaliveParams = keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 10 * time.Second}` (no `MaxConnectionIdle`); the gRPC health service; **no** reflection; a blank import of `google.golang.org/grpc/encoding/gzip`;
   - shutdown on SIGINT/SIGTERM: `healthServer.Shutdown()`, `telemetry.StopServer(forceFlush, GracefulStop, Stop, 2*time.Second, 3*time.Second)`, then close the pool waiting at most 1 s (`L@/cmd/server/main.go:39-40,:134-142`).

**Verification**:
```bash
# BUILD and LINT (§ Common commands), then:
node scripts/check-config-wiring.mjs --final      # exit 0, no ":unattributed" line for xstockstrat-identity
grep -rn "\.Get\(String\|Int\|Float\|Bool\)(" --include="*.go" services/xstockstrat-identity/internal services/xstockstrat-identity/cmd | grep -v "_test.go" | grep -v "internal/config/"   # no output: config.go is the only reader
grep -rn "reflection\|MaxConnectionIdle" services/xstockstrat-identity/cmd services/xstockstrat-identity/internal   # no output
grep -n "encoding/gzip\|grpc.UnaryInterceptor(Detach)" services/xstockstrat-identity/internal/service/server.go        # 2 hits
grep -rn "grpc.NewServer(" --include="*.go" services/xstockstrat-identity | grep -v "_test.go\|internal/testdata/"     # 1 hit: service.NewGRPCServer
grep -rn "grpc.NewClient\|grpc.Dial" --include="*.go" services/xstockstrat-identity | grep -v "_test.go" | grep -v "internal/mtls/\|internal/config/\|internal/audit/\|internal/testdata/"   # no output: no outbound client beyond config and audit
grep -c "func (s \*Server) [A-Z][A-Za-z]*(ctx context.Context, req \*identityv1\." services/xstockstrat-identity/internal/service/*.go | awk -F: '{n+=$2} END{print n}'   # 26
# NODE (§ Common commands) still passes
```

---

### Step 10 — test: RPC behavior over mutual TLS, service dbtests, boot order

**Status**: `done`
**Service**: `xstockstrat-identity`
**Files**:
- `services/xstockstrat-identity/internal/testdata/certs.go` — create
- `services/xstockstrat-identity/internal/service/harness_test.go` — create
- `services/xstockstrat-identity/internal/service/tokens_test.go` — create
- `services/xstockstrat-identity/internal/service/oauth_test.go` — create
- `services/xstockstrat-identity/internal/service/metadata_test.go` — create
- `services/xstockstrat-identity/internal/service/admin_test.go` — create
- `services/xstockstrat-identity/internal/service/external_test.go` — create
- `services/xstockstrat-identity/internal/service/service_dbtest_test.go` — create
- `services/xstockstrat-identity/cmd/server/main_test.go` — create
- `docs/roadmap/features/394-identity-go-port/ported-cases.tsv` — modify

**Reviewers**: Service owner — `xstockstrat-identity` — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config); Security — JWT claims minimal, API key scoping correct

**Codebase Evidence**:
- Node suites ported here (case counts at `BASE`): `identityServiceImpl.test.ts` (87, minus the cases already placed in Steps 4, 6, 8), `externalIdentity.test.ts` (39), `adminDirectory.test.ts` (9), `revokeToken.test.ts` (8), `identityTelemetry.test.ts` (1), `dbTlsBoot.test.ts` (3); fixtures `I/src/__tests__/fixtures/{adminRpc,fakeConfig,sanCall,users}.ts`.
- `docs/roadmap/ledger/insights.md:4985-4988` — prove a header- or peer-scoping scenario over bufconn through the production server and interceptor chain, identity sent only as outgoing metadata, never by seeding the context.
- `P/internal/mtls/mtls_test.go:32-90` (`newCA`, `leaf(dnsName)`, `setEnv`) and `:92-128` (bufconn server with `ServerConfig()` credentials); `L@/cmd/server/main_test.go:40-89` (`mintCA`, `leaf`, `TestMain`), `:169-234` (boot-order tests), `:290,:300` (keepalive and health tests), `:336-374` (TLS database stub).
- `I/internal/config/config.go` `MustSnapshotWatcher` (Step 1) and `watchcore.go:150` `ApplyUpdate` for config changes mid-test.
- Durable rules preserved (recon § Existing Business Rules): `I/acceptance/authelia-sso.feature` (`@345`), `fix-auth-trust-hardening` (`@AC-2 @319`), `signal-map-instrumentation` (`@AC-22,23,24 @294`: reason labels, log-once), `fix-identity-role-enum` (`@AC-1..4 @371`), `fix-push-untargeted-broadcast` (`@AC-9,10 @242`), `fix-sso-review-hardening` (`@AC-4 @370`), `otel-metrics-logs-export` (`@AC-13,20 @274`: no secret in logs; the seed refusal logs the user id, not the email), `user-management-ui` (`@AC-1..8,10,11 @043`), `mcp-user-profile-roles` (`@AC-10 @183`).
- The UI and agent match on these strings (recon § Dependencies): login 7/16 mapping, the SSO refusal strings, `user not found`, `cannot remove last admin`; the agent uses `HasField` on `phone`/`display_name`/`metadata_updated_at`/`created_at`.

**TDD**: `red-green required`

**Covers**: `AC-1, AC-2, AC-4, AC-5, AC-7, AC-8, AC-9, AC-10, AC-11, AC-12, AC-13, AC-14, AC-15, AC-16, AC-17, AC-18, AC-19, AC-23`

**Instructions**:
1. `internal/testdata/certs.go` — a throwaway CA and `Leaf(dnsName)` minting, plus client transport credentials for a given leaf (port of `P/internal/mtls/mtls_test.go:32-79`; consumers: this step's service harness and `cmd/server` tests, Step 11 — central, C-13). It must not contain the tokens the `dbtls` guard forbids.
2. `harness_test.go` — a bufconn gRPC server built by the production `NewGRPCServer` (mTLS credentials from `mtls.ServerConfig()` with `t.Setenv`), running the real `service.Server` with a real `IdentityServiceClient`; a fake `Store` (in-memory, scriptable errors), `config.MustSnapshotWatcher("identity", …)`, `testdata.FakeLedger`, a fixed `now`, a slog capture and a `ManualReader`. Callers are chosen per test by client leaf (`xstockstrat-ui`, `xstockstrat-agent`, `xstockstrat-notify`, another name) and send identity only as outgoing metadata. The package has **no** `TestMain` that replaces `MTLS_*` (Step 17's live tests read them from the shell).
3. Handler tests — one table per design § Per-RPC entry, asserting code, message, reply fields (presence included), counter label, log lines and the `Store` calls made. RED first for: gate-before-validation (a naive handler that validates first), the `aud` rules, the audit-before-reply order, the log-once flag, and the detach interceptor. They must include:
   - AC-1: login at Unix 1798000000 with TTL 900 → `issued_at` 1798000000, `expires_at` 1798000900, reply claims equal the token's claims, payload key order, no `aud`, a refresh-token insert with the SHA-256 hex of the returned token and a nil client id;
   - AC-2: the five refusals with their codes, messages and `identity.login.failures` reasons; `oidc` → 7 `password login disabled` before any `Store` call;
   - AC-4: `now == exp` → 16 `invalid or expired token` (`expired`); `alg` `none`/`HS512` → 16 (`invalid`); `""` → 3 `token required` (`missing_token`);
   - AC-5: an expired, correctly signed token revokes both tokens of `u-1` and logs `Tokens revoked`; a token signed with another secret → `success: true`, no `Store` call, `identity.revoke.unverifiable` +1, WARN `RevokeToken: unverifiable token ignored` with `errorName`; a falsy `user_id` → success with no call and no log (D-7); missing secret → 13 with the getter's text;
   - AC-7: `APPLICATION_ENV=production` + the seed hash → 16 `invalid credentials`, `blocked_default_admin`, WARN `Refused default seed-admin login in production; rotate its password via scripts/manage-users.py reset-password` with field `user_id` and no email; the same row outside production logs in;
   - AC-9, AC-11: the OAuth flow of the scenarios (https rule, exact redirect match, PKCE, `token_type`, `expires_in` 900, `aud` request > stored > `""`; RefreshOAuthToken `aud ""`; replay → 16 `invalid_grant` with the right `identity.oauth.exchange_failures` / `identity.refresh.rejections` label);
   - AC-12: `GetUser{user_id:""}` with scope `3` → 7; with `4` → 3 `user_id required`; `ListUsers` with `7abc` succeeds; `abc` or no header → 7; the gate precedes validation on all eight admin RPCs;
   - AC-13: `ROLE_UNSPECIFIED` only → stored `{trader}`; duplicate email → 6 `user already exists`; last admin → 9 `cannot remove last admin` on both RPCs; stored `{admin,auditor}` → `[ROLE_ADMIN, ROLE_UNSPECIFIED]`; `SetUserRoles` with no valid role writes an empty list;
   - AC-14: presence semantics, `at least one field required`, the 23514 mapping, `x-user-id header required`, a header line with surrounding space treated as absent;
   - AC-15: the four peer refusals of the scenario over real mutual TLS, with `x-access-scope: 4` sent and ignored; `xstockstrat-notify` without headers gets the admin ids; no `Store`, config or header access before a peer refusal;
   - AC-16: the six fixed code-9 strings, `sso disabled` / `link disabled` by `auth.mode`, `identity.link.failures` reasons; the upper-case UUID trap;
   - AC-17: `SetUserActive(false)` — the fake ledger holds the AC-17 request and headers **before** the client receives the reply; with the ledger unreachable `SetUserActive(true)` succeeds and `identity.audit.failures{event_type="identity.user.activated"}` is 1; each of the six admin event types and `identity.external.linked` (sent after the reply; wait for it) carries the key set of design § Audit payloads and none of `password`, `password_hash`, `token`, `subject`;
   - AC-18: `ApplyUpdate` sets `jwt.access_ttl_seconds` to 60 between two logins → the second token lives 60 s; `auth.mode = "sso-only"` → login succeeds, WARN `auth_mode_invalid` once over three calls;
   - AC-23: wrong password → `identity.login.failures{reason="bad_password"}` +1; expired token → `identity.token.validate_failures{reason="expired"}` +1; refused OAuth refresh → `identity.refresh.rejections{kind="oauth"}` +1; `JWT_SECRET` unset and two ValidateToken calls → ERROR `ValidateToken: JWT secret missing` exactly once and `secret_missing` twice;
   - D-8 for each minting RPC; D-12 logging rules per handler (a `Store` error in RevokeToken, GetOAuthClient and ListAdminUserIds logs nothing); D-15: a client that cancels during a `Store` call still gets the mutation and the audit completed.
4. `service_dbtest_test.go` (`//go:build dbtest`) — the real repository on a `testdata.NewDatabase` database behind the same harness: AC-8 (8 concurrent `RefreshToken` RPCs: 1 success with a UUIDv4 token, 7 × 16 `invalid or expired refresh token`, 1 unrevoked row); AC-10 (8 concurrent `ExchangeAuthCode`: 1 success, 7 × 16 `invalid_grant`, the `redeem_race` label recorded at least once across `-count=3` or the losers split between `replay` and `redeem_race` — assert the sum is 7, D-30); the mutation check of `@AC-1 @252` (single-use holds on OAuth refresh); a client cancelled while the pool is held still commits (D-15); a malformed UUID in `GetUser`, `IssueAuthCode` (after the client checks) and `SetUserRoles` → 13 with the server's uuid text; `WithSeedAdmin()` + production → the AC-7 refusal against the real row.
5. `cmd/server/main_test.go` — with `t.Setenv`, a free `GRPC_PORT` and a `TestMain` minting `MTLS_*` (local to `cmd/server`):
   - AC-19: TLS `DATABASE_URL` + empty `DATABASE_CA_CERT` → `run` returns the `db-tls:` error; a listener owned by the test at the URL's host records zero connections; nothing listens on `GRPC_PORT`;
   - AC-19: `MTLS_CERT` empty → `run` returns an mTLS error and nothing listens on `GRPC_PORT`;
   - AC-19: `CONFIG_ENDPOINT` at a closed port and a context cancelled after 1 s → `run` returns the snapshot error, `GRPC_PORT` was never bound, and `healthcheck()` returned 1 throughout;
   - AC-19: (in `internal/service`: `keepaliveEnforcement == {MinTime: 10s, PermitWithoutStream: true}`, `keepaliveParams == {Time: 30s, Timeout: 10s}`); a server built by `service.NewGRPCServer` answers `grpc.health.v1.Health/Check` with SERVING over mTLS, serves no reflection, accepts a gzip-compressed ValidateToken, and `healthcheck()` returns 0 against it and 1 after it stops;
   - a failed telemetry init does not stop boot (port of `L@/cmd/server/main_test.go:234`); boot succeeds with `JWT_SECRET` unset (D-8).
6. `ported-cases.tsv`: add the rows of the six suites named in Codebase Evidence. The c8/compiled-JS harness cases of `identityServiceImpl.test.ts` are `not-applicable:<reason>`; the unreachable `13 "missing metadata"` cases are `not-applicable` (design § Per-RPC notation).
7. C-13: user rows from `testdata.UserRow`, certificates from `testdata` (Step 10 file), the ledger from `testdata.FakeLedger`; scenario one-offs (error statuses, single claims) stay inline.

**Verification**:
```bash
# BUILD, LINT, COVERAGE and DBTEST (§ Common commands) — coverage total >= 40.0%
(cd services/xstockstrat-identity && GOWORK=off go test ./internal/service/... ./cmd/... -race -count=1 -v | grep -E "^--- (PASS|FAIL)" | sort | uniq -c)   # PASS only
(cd services/xstockstrat-identity && CI=true GOWORK=off go test -tags dbtest -race -count=3 -p 1 -run 'Concurrent|Race' -v ./internal/service/... | grep -E "^--- (PASS|FAIL|SKIP)" | cut -d' ' -f2 | sort | uniq -c)   # "PASS:" only, a non-zero multiple of 3
BIN="$(mktemp -d)/identity-service"
(cd services/xstockstrat-identity && GOWORK=off go build -o "$BIN" ./cmd/server) && "$BIN" healthcheck; echo "exit=$?"   # exit=1 with no server: the subcommand is wired
grep -n "func TestMain" services/xstockstrat-identity/internal/service/*_test.go   # no output
grep -rn "func Leaf\|type FakeLedger\|func UserRow" --include="*.go" services/xstockstrat-identity | grep -v "internal/testdata/"   # no output: one declaration site each
# NODE (§ Common commands) still passes
```

---

### Step 11 — test: golden transcripts recorded from Node, replayed on Go

**Status**: `done`
**Service**: `xstockstrat-identity`
**Files**:
- `services/xstockstrat-identity/internal/testdata/golden/session.json` — create
- `services/xstockstrat-identity/internal/testdata/golden/oauth.json` — create
- `services/xstockstrat-identity/internal/testdata/golden/metadata.json` — create
- `services/xstockstrat-identity/internal/testdata/golden/admin.json` — create
- `services/xstockstrat-identity/internal/testdata/golden/external.json` — create
- `services/xstockstrat-identity/internal/testdata/golden/errors.json` — create
- `services/xstockstrat-identity/internal/testdata/golden/secret_unset.json` — create
- `services/xstockstrat-identity/internal/testdata/golden/production.json` — create
- `services/xstockstrat-identity/internal/testdata/golden/ledger_down.json` — create
- `services/xstockstrat-identity/internal/testdata/golden/live_config.json` — create
- `services/xstockstrat-identity/internal/service/golden_compare_test.go` — create
- `services/xstockstrat-identity/internal/service/golden_dbtest_test.go` — create
- `docs/roadmap/features/394-identity-go-port/context.md` — modify (the cross-implementation run)
- `docs/roadmap/features/394-identity-go-port/ported-cases.tsv` — modify

**Reviewers**: Service owner — `xstockstrat-identity` — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config); Security — JWT claims minimal, API key scoping correct

**Codebase Evidence**:
- Debate D-22 (what a step captures; profiles), D-23 (normalization rules), D-28 (file format: `{provenance, env, steps[], counters}`; step kinds `exec {sql}`, `config {values}`, `rows {sql, node}`, `call {rpc, peer, request, metadata, bind, node:{code,message,response}, logs[], audits[]}`; declared log and audit counts as the barrier for the post-reply Link audit; logs compared per step), D-30 (forced error paths, unordered comparisons), D-31 (log exclusions; Node counters read through `OTEL_ENABLED=true` with the recorder as OTLP/HTTP receiver, export interval 3,600,000 ms, flushed by SIGTERM; `rpc.*` and runtime metrics excluded; histograms by count), D-36 (recorded twice; the normalized files must be byte-identical), R-8 (logs never compared as one list per transcript).
- design.md § Golden scenario files — the ten files and what each must contain.
- Mechanism to reuse: `L@/internal/service/golden_compare_test.go` (1220 lines: `parseTranscript` `:90`, `expand`/`collapse` `:227,:277`, `bind` `:337`, `expectedGo` `:362` — the letter-bound override, `compareResult` `:485`, `firstDifference` `:496`, `protoTree` `:538`) and `golden_dbtest_test.go:18-41`. Its RPC switch and letter table are the ledger's (O-11): the identity comparator is written for identity, with each FR-12 letter bound to the fields it may change.
- `I/package.json:8-9` scripts `build`/`start`; the Node service needs a config service, a database, mTLS material and `JWT_SECRET` (`scripts/gen-dev-certs.sh:30` issues the `xstockstrat-identity` leaf; `scripts/mtls-dev-env.sh:32` exports the per-service leaves incl. `UI`, `AGENT`, `NOTIFY`). `I/src/services/logger.ts:10,37` — JSON log lines only when `NODE_ENV=production`.
- `I/src/services/logger.ts:36` (`defaultMeta: { service }`) and `I/src/services/configWatcher.ts:146,167,170,185,191` — the shared-watcher lines D-31 excludes; `P/internal/config/watchcore.go:221,301,323,348,376` — their Go forms.
- product-spec FR-12 (a)–(t) and "anything else that differs from Node is a defect of this feature".
- acceptance.feature AC-3 ("jsonwebtoken 9 verifies it with algorithms [\"HS256\"]"), AC-6 ("Node bcrypt 5.1.1 and Python bcrypt both verify"). `scripts/pyproject.toml:9-15` — Python `bcrypt` in the `scripts` dev environment.

**TDD**: `red-green required`

**Covers**: `AC-2, AC-3, AC-6, AC-7, AC-18, AC-22, AC-23`

**Instructions**:
1. Confirm the Node reference is untouched: `git diff --quiet 0db7a791 -- services/xstockstrat-identity/src services/xstockstrat-identity/package.json` exits 0.
2. Transcript format (D-28), one file per area, each recorded from its own Node process:
   - `provenance` (`base_sha`, Node, PostgreSQL and package versions, recording date, the rules below), `env` (the process environment that matters: `APPLICATION_ENV`, whether `JWT_SECRET` is set, the starting config values, whether the ledger is reachable), `steps`, `counters` (per file: instrument name + labels → total; histograms by count);
   - a `call` step names its `peer` (the client leaf's DNS SAN), `request` (protojson with proto field names), `metadata`, optional `bind`, `node: {code, message, response}`, `logs: [{level, msg, fields}]` and `audits: [{request, headers}]` with their expected counts; an optional `go: {letter, fields, …}` override;
   - **Symbols (D-23):** ids, tokens and codes are format-checked, then bound (`$user.N`, `$access.N`, `$refresh.N`, `$code.N`, `$client.N`) and referred to by later steps; an access token is compared structurally — raw header segment, payload key order, `iat == issued_at`, `exp == expires_at == iat + ttl`, reply claims equal token claims; a stored `token_hash` must equal `sha256(returned token)`; password hashes in `rows` are symbols with a format check; every password write is followed by a login step; timestamps must be millisecond-precise and compare as symbols unless seeded with an explicit literal;
   - `rows` steps use a deterministic `ORDER BY` on seeded columns (never a random id); seeds use distinct explicit `created_at`; `ListAdminUserIds` and `ListAuthorizedApps` compare unordered (D-30);
   - every database is a fresh one (Node: created by the recorder from `I/migrations`; Go: `testdata.NewDatabase`), so no step depends on another run.
3. Record with session tooling kept in the scratchpad (not committed): start the Node service (`NODE_ENV=production`, `OTEL_ENABLED=true` with the recorder as OTLP/HTTP receiver per D-31) against a fresh database, a config source the recorder controls (so a `config` step is a pushed update) and a recorder-owned fake ledger; drive it over mutual TLS with the dev leaves; wait per `call` for the declared log and audit counts, then a short quiet window (D-28). Record every file **twice** and require the normalized results to be byte-identical (D-36). The ten files hold at least the content design.md § Golden scenario files lists for them, and the forced error paths of D-30 (an `exec` that renames a table and restores it for the ListUsers, ListAdminUserIds, ResolveExternalIdentity, login and GetOAuthClient error paths; a NUL byte in `client_id`, `client_name`, `email`; a malformed UUID in every uuid position).
4. `golden_compare_test.go` (untagged) — the loader, symbol table, normalizer and comparator, with their rule tests written first (RED) against a stub:
   - loader: a `call` without declared log/audit counts fails; a `rows` step without `ORDER BY` fails; a literal token, uuid or hash in an expected position fails;
   - symbols: an unbound reference, a rebound symbol, a sub-millisecond timestamp, a `token_hash` that is not the SHA-256 of its token and a token whose `iat`/`exp` break D-23 each fail;
   - logs: Node lines with `service == "config:watcher"` and boot lines are dropped; the Go side drops an explicit message list for the watcher copy; `auth_mode_invalid` is compared; an extra, missing or reordered line within a step fails (R-8);
   - overrides (D-22, D-32): a difference with no `go` override fails; an override without an FR-12 letter fails; an override equal to `node` fails; each letter may change only its bound fields — (a): nothing in a compared field (shape only); (b): `message` with `code` equal, and the `error` field of the audit-failure log after its `<code> <NAME>: ` prefix; (p), (q), (s): the fields their FR-12 text names; any other letter needs an explicit field list; everything outside the binding still compares to `node`.
5. `golden_dbtest_test.go` (`//go:build dbtest`) — one test per file replaying it against the Step 10 harness with the real repository on a fresh `testdata.NewDatabase` database, `testdata.FakeLedger`, test-minted peer leaves and `ApplyUpdate` for `config` steps; compare every step (status or reply, per-step logs, audits with headers, `rows`) and the per-file counter totals. Add `go` overrides only where the replay shows a difference, each with its letter. A difference that fits no letter is a defect of this feature: fix the Go code, not the transcript; a difference that needs a new letter goes to the Deviation Log and product-spec FR-12 first (FR-12: "extended only through the implementation spec's Deviation Log").
6. Cross-implementation run (AC-3, AC-6), while the Node tree still exists; paste commands and output into context.md:
   - start the Go binary against a fresh database with a known `JWT_SECRET`; create a user with password `pässword` through `CreateUser`; log in;
   - `node -e` with `I/node_modules/jsonwebtoken`: `verify(token, secret, {algorithms: ['HS256']})` succeeds and the decoded payload equals the reply's claims; a token minted by the Node service for the same secret validates on the Go `ValidateToken` with `aud ""`;
   - read the stored `password_hash`: it starts `$2b$10$` and is 60 characters; `node -e` with `I/node_modules/bcrypt` `compareSync('pässword', hash)` → `true`; `(cd scripts && uv run --no-sync python -c "import bcrypt,sys; print(bcrypt.checkpw('pässword'.encode(), sys.argv[1].encode()))" "$HASH")` → `True`.
7. The replay is a characterization of recorded behavior: record "red N/A — characterization" for it; the RED capture is item 4. `ported-cases.tsv`: point rows at `TestGoldenReplay_*` where a golden step is the Go assertion of a Node case.

**Verification**:
```bash
git diff --quiet 0db7a791 -- services/xstockstrat-identity/src services/xstockstrat-identity/package.json && echo "node reference unchanged"
# BUILD, LINT, COVERAGE and DBTEST (§ Common commands) — coverage total >= 40.0%, then:
(cd services/xstockstrat-identity && GOWORK=off go test ./internal/service/... -race -count=1 -run 'TestGoldenCompare' -v | grep -E -- "--- (PASS|FAIL)" | sort | uniq -c)   # no FAIL; one test or subtest per rule of item 4
(cd services/xstockstrat-identity && CI=true GOWORK=off go test -tags dbtest -race -count=2 -p 1 -run 'TestGoldenReplay' -v ./internal/service/... | grep -E "^--- (PASS|FAIL|SKIP)" | sort | uniq -c)   # 20 PASS (10 files, twice), no FAIL, no SKIP
G=services/xstockstrat-identity/internal/testdata/golden
ls "$G" | sort | tr '\n' ' '   # admin.json errors.json external.json ledger_down.json live_config.json metadata.json oauth.json production.json secret_unset.json session.json
for f in "$G"/*.json; do jq -e '.provenance.base_sha | startswith("0db7a791")' "$f" >/dev/null || echo "provenance: $f"; done   # no output
jq -e '[.steps[] | select(.kind == "call") | select((has("logs") and has("audits")) | not)] | length == 0' "$G"/*.json   # true ×10: every call declares its logs and audits
jq -r '[.steps[] | select(has("go")) | .go.letter] | unique | join(",")' "$G"/*.json | sort -u   # only letters a-t (or a letter added through the Deviation Log); list them in context.md
grep -c "jsonwebtoken verify: ok\|bcrypt node: true\|bcrypt python: True" docs/roadmap/features/394-identity-go-port/context.md   # >= 3: the cross-implementation run is recorded
# NODE (§ Common commands) still passes
```

---

### Step 12 — test: ported-case ledger closed

**Status**: `done`
**Service**: `xstockstrat-identity`, `docs/roadmap/features/394-identity-go-port/`
**Files**:
- `docs/roadmap/features/394-identity-go-port/ported-cases.tsv` — modify
- `docs/roadmap/features/394-identity-go-port/context.md` — modify (new section `## Ported-case dispositions`)
- `docs/roadmap/features/394-identity-go-port/design.md` — modify (one pointer line; no other change)
- a test the ledger shows missing is added to one of the test files Steps 2, 4, 6, 8, 10 and 11 created; a new test file, if one is needed, is added to this list through the Deviation Log

**Reviewers**: Service owner — `xstockstrat-identity` — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config)

**Codebase Evidence**:
- acceptance.feature AC-22: N rows, each `ported`, `changed:<letter>` or `not-applicable:<reason>`; every letter exists in FR-12. recon § Codebase Map: N = **228** (`node --test`, 55 suites, 0 skipped).
- Per-file counts at `BASE`, run this session with `node --test dist/__tests__/<file>.test.js` after `tsc`: `adminDirectory` 9, `authMode` 5, `configWatcher` 7, `dbTls` 14, `dbTlsBoot` 3, `externalIdentity` 39, `identityServiceImpl.otlp` 2, `identityServiceImpl` 87, `identityTelemetry` 1, `mtls` 7, `revokeToken` 8, `roleWire` 6, `telemetry.export` 12, `telemetry.hostProvider` 4, `telemetry` 14, `telemetryAllowlist` 5, `telemetryInstruments` 5 — 228. (A `grep` of `it(`/`test(` calls gives 198: loops expand at run time, so the unit is the runner's case — product-spec § Open Questions, last item.)
- `docs/sdd/business-rules/platform.feature:551-600` (`@AC-3,4,5,6 @252`: "no existing test is deleted") — design § Business Rules Touched: honored by `ported-cases.tsv`.
- Feature 393 DEV-6: closing the ledger found 11 Node cases without a Go test; the tests were added in that step. Here Steps 2–11 fill the file as they go, so this step is the closing check.

**TDD**: `red-green required` for any test this step adds (it asserts behavior Steps 1–9 implement: capture RED by removing the rule under test); `N/A` for the table itself

**Covers**: `AC-22`

**Instructions**:
1. Regenerate the list of Node cases from the `BASE` sources (`node --test` with a reporter that prints full names) and diff it against column 2 of `ported-cases.tsv`: every one of the 228 cases has exactly one row.
2. For a case with no Go test: write the test (in the package that owns the behavior) and fill the row; `not-applicable:<reason>` only when the subject does not exist in Go (the c8/`tsc`/strip-types harness, the winston transport, the unreachable `missing metadata` guard), with the reason stated; `changed:<letter>` when the Go assertion differs by an FR-12 letter. List every test file this step edits in the Deviation Log.
3. Append to context.md a section `## Ported-case dispositions` listing every non-`ported` row (file, case, disposition), or the sentence "all 228 rows are `ported`".
4. design.md is approved and its content is not rewritten. Add exactly one line under the `CHANGE @AC-3,4,5,6 @252` entry of § Business Rules Touched: "Non-`ported` dispositions: context.md § Ported-case dispositions." Change nothing else in the file.

**Verification**:
```bash
F=docs/roadmap/features/394-identity-go-port/ported-cases.tsv
test "$(tail -n +2 "$F" | wc -l | tr -d ' ')" = "228"
tail -n +2 "$F" | cut -f1 | sort | uniq -c            # per-file counts equal the list in Codebase Evidence
tail -n +2 "$F" | cut -f1,2 | sort | uniq -d          # no output: no case listed twice
tail -n +2 "$F" | cut -f5 | grep -Ev '^(ported|changed:[a-z]|not-applicable:.+)$'   # no output
for l in $(tail -n +2 "$F" | cut -f5 | grep -o '^changed:[a-z]' | cut -d: -f2 | sort -u); do grep -q "  ($l) " docs/roadmap/features/394-identity-go-port/product-spec.md || echo "letter not in FR-12: $l"; done   # no output
(cd services/xstockstrat-identity && GOWORK=off go test -tags dbtest -list '.*' ./... 2>/dev/null | grep '^Test' | sort -u) > /tmp/identity-go-tests.txt
tail -n +2 "$F" | awk -F'\t' '$5 !~ /^not-applicable/ {print $4}' | sort -u | while read -r t; do grep -qx "${t%%/*}" /tmp/identity-go-tests.txt || echo "missing: $t"; done   # no output
D=docs/roadmap/features/394-identity-go-port
grep -c "^## Ported-case dispositions" "$D/context.md"                                   # 1
git diff --numstat 44322c3 -- "$D/design.md"                                             # "1<TAB>0<TAB>…": one line added to the approved text, none changed
# BUILD, LINT, COVERAGE and DBTEST (§ Common commands) when a test was added; NODE still passes
```

---

### Step 13 — docs: memory measurement and limit selection

**Status**: `done`
**Service**: `docs/roadmap/features/394-identity-go-port/`
**Files**:
- `docs/roadmap/features/394-identity-go-port/product-spec.md` — modify
- `docs/roadmap/features/394-identity-go-port/acceptance.feature` — modify
- `docs/roadmap/features/394-identity-go-port/context.md` — modify

**Reviewers**: none

**Codebase Evidence**:
- product-spec FR-11 (`product-spec.md:79-84`): `mem_limit: 96m` with `GOMEMLIMIT: 72MiB` when the scenario peaks at ≤ 80 MiB resident, otherwise `128m` with `96MiB` when it peaks at ≤ 108 MiB; above that the limit stays `160m` (with `GOMEMLIMIT: 120MiB`) and the excess is reported as a defect; ends "**Selected: _pending measurement_**".
- Debate D-24: the rule applies to the **maximum VmHWM of three runs**; scenario (native binary, OTel on, pool 2, 1,000 users with 8 KiB metadata): 60 s idle; 64 concurrent Validate/Refresh × 20,000; 16 concurrent logins × 500; 16 concurrent ListUsers × 500; 200 admin mutations with the ledger down; 64 concurrent admin mutations against a ledger that accepts and never answers. The container repetition at the chosen limit is Step 17.
- acceptance.feature AC-20 (`acceptance.feature:208-213`): "has the mem_limit and GOMEMLIMIT pair FR-11 selected".
- context.md (sdd-design session): Node idle RSS with OTel off 72 MiB (VmHWM 74.6 MiB); product-spec: ~78 MiB with telemetry on. Feature 393 selected `128m`/`96MiB` for the ledger (`L@` `deploy/homelab/compose.yml:71,79`).
- design.md § Open Risks: a stalled ledger accumulates detached handlers (existing behavior, `@AC-52 @294`) — "measured at step 7".

**TDD**: `N/A (docs — records a measurement; no executable logic is added)`

**Covers**: —

**Instructions**:
1. Build the binary (`GOWORK=off go build -o <scratchpad>/identity-service ./cmd/server`) and run D-24's scenario three times with a scratchpad load driver (not committed) against a fresh database, a config source, and `OTEL_ENABLED=true`, with `GOMEMLIMIT=72MiB`. Read `VmHWM` and `VmRSS` from `/proc/<pid>/status` after each phase.
2. Apply FR-11 to the maximum VmHWM of the three runs: ≤ 80 MiB → `96m`/`72MiB`. Otherwise repeat the three runs with `GOMEMLIMIT=96MiB`: maximum ≤ 108 MiB → `128m`/`96MiB`. Otherwise `160m`/`120MiB`, and add an Open Thread for the defect report Step 16 files (FR-11: "reported as a defect of this feature").
3. Record in context.md: the commands, seed sizes, each run's VmHWM and idle VmRSS per phase, the selected pair, and separately the stalled-ledger phase (number of parked handlers, memory held) for the existing-defect report of Step 16.
4. `product-spec.md` FR-11: replace "**Selected: _pending measurement_**" with "**Selected: `mem_limit: <96m|128m|160m>`, `GOMEMLIMIT: <72MiB|96MiB|120MiB>`** (measured <ISO date>, context.md)".
5. `acceptance.feature` AC-20: replace "has the mem_limit and GOMEMLIMIT pair FR-11 selected" with the literal values ("has mem_limit \"<…>\" and GOMEMLIMIT \"<…>\""). The scenario ID and tags do not change (C-15: IDs are append-only).

**Verification**:
```bash
D=docs/roadmap/features/394-identity-go-port
grep -n "Selected: \`mem_limit: \(96m\|128m\|160m\)\`, \`GOMEMLIMIT: \(72MiB\|96MiB\|120MiB\)\`" "$D/product-spec.md"   # 1 hit, a pair FR-11 allows
grep -n "pending measurement" "$D/product-spec.md"       # no output
grep -n "GOMEMLIMIT \"" "$D/acceptance.feature"           # 1 hit with a literal value
grep -c "VmHWM" "$D/context.md"                           # >= 3: three runs are recorded
```

---

### Step 14 — service: atomic cutover (Node sources out; Dockerfile, compose, `.do`, CI, registries)

**Status**: `done`
**Service**: `xstockstrat-identity`
**Files**:
- `services/xstockstrat-identity/src/__tests__/adminDirectory.test.ts` — delete
- `services/xstockstrat-identity/src/__tests__/authMode.test.ts` — delete
- `services/xstockstrat-identity/src/__tests__/configWatcher.test.ts` — delete
- `services/xstockstrat-identity/src/__tests__/dbTls.test.ts` — delete
- `services/xstockstrat-identity/src/__tests__/dbTlsBoot.test.ts` — delete
- `services/xstockstrat-identity/src/__tests__/externalIdentity.test.ts` — delete
- `services/xstockstrat-identity/src/__tests__/fixtures/INVENTORY.md` — delete
- `services/xstockstrat-identity/src/__tests__/fixtures/adminRpc.ts` — delete
- `services/xstockstrat-identity/src/__tests__/fixtures/collectingReader.ts` — delete
- `services/xstockstrat-identity/src/__tests__/fixtures/fakeConfig.ts` — delete
- `services/xstockstrat-identity/src/__tests__/fixtures/otlpReceiver.ts` — delete
- `services/xstockstrat-identity/src/__tests__/fixtures/sanCall.ts` — delete
- `services/xstockstrat-identity/src/__tests__/fixtures/users.ts` — delete
- `services/xstockstrat-identity/src/__tests__/identityServiceImpl.otlp.test.ts` — delete
- `services/xstockstrat-identity/src/__tests__/identityServiceImpl.test.ts` — delete
- `services/xstockstrat-identity/src/__tests__/identityTelemetry.test.ts` — delete
- `services/xstockstrat-identity/src/__tests__/mtls.test.ts` — delete
- `services/xstockstrat-identity/src/__tests__/revokeToken.test.ts` — delete
- `services/xstockstrat-identity/src/__tests__/roleWire.test.ts` — delete
- `services/xstockstrat-identity/src/__tests__/telemetry.export.test.ts` — delete
- `services/xstockstrat-identity/src/__tests__/telemetry.hostProvider.test.ts` — delete
- `services/xstockstrat-identity/src/__tests__/telemetry.test.ts` — delete
- `services/xstockstrat-identity/src/__tests__/telemetryAllowlist.test.ts` — delete
- `services/xstockstrat-identity/src/__tests__/telemetryInstruments.test.ts` — delete
- `services/xstockstrat-identity/src/authMode.ts` — delete
- `services/xstockstrat-identity/src/dbTls.ts` — delete
- `services/xstockstrat-identity/src/grpc/adminDirectory.ts` — delete
- `services/xstockstrat-identity/src/grpc/authz.ts` — delete
- `services/xstockstrat-identity/src/grpc/externalIdentity.ts` — delete
- `services/xstockstrat-identity/src/grpc/identityServiceImpl.ts` — delete
- `services/xstockstrat-identity/src/grpc/ledgerAudit.ts` — delete
- `services/xstockstrat-identity/src/index.ts` — delete
- `services/xstockstrat-identity/src/mtls.ts` — delete
- `services/xstockstrat-identity/src/services/configWatcher.ts` — delete
- `services/xstockstrat-identity/src/services/logger.ts` — delete
- `services/xstockstrat-identity/src/telemetry.ts` — delete
- `services/xstockstrat-identity/package.json` — delete
- `services/xstockstrat-identity/pnpm-lock.yaml` — delete
- `services/xstockstrat-identity/tsconfig.json` — delete
- `services/xstockstrat-identity/.eslintrc.json` — delete
- `services/xstockstrat-identity/.prettierrc` — delete
- `services/xstockstrat-identity/.pre-commit-config.yaml` — modify (replaced by the Go hook set)
- `services/xstockstrat-identity/Dockerfile` — modify
- `scripts/requirements-manage-users.txt` — delete
- `scripts/pyproject.toml` — modify (comment `:9`)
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
- `xstockstrat.code-workspace` — modify
- `services/xstockstrat-notify/src/services/configWatcher.ts` — modify (header comment `:2-3` only)

**Reviewers**: Service owner — `xstockstrat-identity` — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config); Platform Lead — service registry consistency, inter-service dependency graph correctness

**Codebase Evidence**:
- Tracked Node-only files of the service (`git ls-files services/xstockstrat-identity`, this session): the 36 files under `src/` listed in **Files**, `package.json`, `pnpm-lock.yaml`, `tsconfig.json`, `.eslintrc.json`, `.prettierrc` — all exist. `dist/` and `node_modules/` are untracked. What stays: `CLAUDE.md`, `Dockerfile`, `acceptance/` (11 files), `docs/` (3 files), `migrations/` (16 files), `.pre-commit-config.yaml`, and the Go tree of Steps 1–12.
- `I/Dockerfile:1-45` (`node:24-alpine`, `pnpm deploy`, `wait-for-deps.sh` + `docker-entrypoint.sh` `:33-34`, python3 + `scripts/requirements-manage-users.txt` + `/app/scripts/manage-users.py` `:35-42`, `CMD ["node", "dist/index.js"]`). Template `P/Dockerfile:1-14` (`golang:1.27-alpine` → `gcr.io/distroless/static-debian12:latest`, `CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o service ./cmd/server`, `ENTRYPOINT ["/app/service"]`, `# hadolint ignore=DL3007`).
- `scripts/requirements-manage-users.txt` (4 lines) — its only consumers are `I/Dockerfile:38-40` and the comment at `scripts/pyproject.toml:9` (repo grep, this session; D-34). `scripts/manage-users.py` stays (product-spec § Out of Scope).
- `I/.pre-commit-config.yaml` runs `pnpm run lint` / `pnpm run format:check` + `check-json`; `P/.pre-commit-config.yaml` is the Go hook set (go-fmt, go-vet, go-imports, golangci-lint + generic hooks with `check-yaml`).
- `docker-compose.yml:181-214` identity block: `WAIT_FOR` `:196`; healthcheck `["CMD", "nc", "-z", "localhost", "50058"]` `:203-205`; `DB_POOL_MAX: "2"` `:199`; ingest (`:366`), ui (`:542`) and agent (`:592`) depend on it with `service_healthy`. Other services' own `WAIT_FOR` lists name `xstockstrat-identity:50058` (`:352,:575`) — a port wait from their entrypoints, unchanged.
- `deploy/homelab/compose.yml:89-110`: `mem_limit: 160m` (`:92`), `WAIT_FOR` (`:100`), `NODE_OPTIONS: --max-old-space-size=96` (`:103`), `DB_POOL_MAX: "2"` (`:104`), `nc` healthcheck (`:107`); the portfolio block (`:159-178`) shows the Go form (`GOMEMLIMIT: 72MiB`, `test: ["CMD", "/app/service", "healthcheck"]`).
- `deploy/homelab/render-assert.jq:7` `direct` list (keeps identity), `:21` `mem`, `:23` the projected env keys, `:48` pool budget, `:50-51` the indicators literal check, `:53-54` every app capped and the total ≤ 3221225472. After #1718 (`L@`): `:23` already projects `GOMEMLIMIT` and `:52-53` hold the ledger check `mem-limit:xstockstrat-ledger` (`134217728`, `96MiB`).
- `.do/app.yaml` (after #1718 `:483-484`, component at `:451`) and `.do/app.dev.yaml:483-484` (component at `:451`): `- key: WAIT_FOR` / `value: ${xstockstrat-config.PRIVATE_DOMAIN}:50060 ${xstockstrat-ledger.PRIVATE_DOMAIN}:50057`; `DATABASE_CA_CERT` `:490-492` / `:488-490`; `DB_POOL_MAX` `:497-498` / `:495-496`.
- `.github/workflows/ci.yml`: node-lint `if:` identity line `:537` and matrix line `:550`; node-test `if:` `:777` and matrix `:790` (each one line lower numbers after #1718); the go-lint row, watchcore filter and `identity-db-test` were added in Steps 1 and 6.
- `scripts/check-watcher-copies.py:30-34` group `"node"` (identity at `:32`; after #1718 the group holds identity and notify); `:35-42` the two-file groups `go-alpacapace`, `go-alpacapace-test` (the form of a new group). `scripts/tests/test_check_watcher_copies.py:45-47` reads `COPIES["node"]` (any length), `:54-59` pins only the pacing groups.
- `.jscpd.json:51` (the identity `configWatcher.ts` line); `scripts/config-wiring.json:45` (`dynamic` entry `…/src/services/configWatcher.ts:lookup`), `:99-100` the two Node receivers.
- `packages/otel/produced-signals.tsv:19` `loki-service identity services/xstockstrat-identity/src/telemetry.ts ?? 'identity'` (Go rows use `return "<name>"`, `:11-13`); `:24,:25` list `services/xstockstrat-identity/src/services/configWatcher.ts`. Rows 2, 5, 8 (`rpc.server.duration`) do not list identity. A row passes if any listed path exists and contains the literal — a stale path passes silently (recon § Dependencies).
- `scripts/bootstrap.py:21-23` `NODE_SERVICES` (identity at `:23`; first entry after #1718); `:116-121` runs `pnpm install --frozen-lockfile` in each.
- `pnpm-lock.yaml:149` importer `services/xstockstrat-identity` (through `:260`); `jsonwebtoken` and `bcrypt` are declared only by `I/package.json:32-33`.
- `xstockstrat.code-workspace:40-41` (`"name": "xstockstrat-identity (Node.js)"`), `:119` (the `eslint.workingDirectories` entry) — D-34.
- `services/xstockstrat-notify/src/services/configWatcher.ts:2-3` — "byte-identical in xstockstrat-{ledger,identity,notify}; edit all three together (scripts/check-watcher-copies.py fails CI on drift)" (D-34: the remaining copies' header is edited together; after #1718 and this step notify's is the only Node copy).
- `.github/workflows/docker-build.yml:81-82` builds `services/xstockstrat-identity/Dockerfile`; the workflow is `workflow_call` only (`:4`), so no pull-request job builds a service image (the Dockerfile is only linted on a PR).
- `docs/patterns/dry-guard-rail.md:80-86` — per-service security copies are allowed only when named, with `dbTls.ts` byte-identity enforced by a check; "not general permission to copy security code".
- Root `CLAUDE.md` § Dockerfile Update Workflow; PLAT-N2 (`docs/context-constitution.md:55`): Go services carry no `WAIT_FOR` and their only compose healthcheck is the exec form.
- Debate D-33, D-34 (cutover list), D-35 (precondition), FR-11 and Step 13 (the selected pair), FR-12(n) (the image ships only the binary).

**Lands with**: `Step 15`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
0. Check the precondition (D-35) and stop if it does not hold: `services/xstockstrat-ledger/go.mod` exists and `services/xstockstrat-ledger/package.json` does not (PR #1718 is in the tree); context.md records the URL of the green homelab staging rollout of that merge. Re-sync the shared copies: `cmp` identity's `internal/dbtls/dbtls.go` with `services/xstockstrat-ledger/internal/dbtls/dbtls.go`, and the six Step 1 copies with portfolio's; a difference is fixed by copying again, never by editing.
1. Delete the Node sources and manifests listed in **Files**: `git rm -r services/xstockstrat-identity/src` (36 files) and `git rm` of `package.json`, `pnpm-lock.yaml`, `tsconfig.json`, `.eslintrc.json`, `.prettierrc`. Remove the local untracked `I/dist`, `I/node_modules`, `I/coverage`. Afterwards `git ls-files services/xstockstrat-identity | grep -E '\.ts$|/(package|tsconfig|\.eslintrc)\.json$|pnpm-lock|\.prettierrc'` prints nothing (the vector and golden `*.json` files stay).
2. `I/Dockerfile` — replace with the portfolio template, paths and port for identity (`COPY services/xstockstrat-identity/go.mod …`, `EXPOSE 50058`). `I/.pre-commit-config.yaml` — replace with `P/.pre-commit-config.yaml`. `git rm scripts/requirements-manage-users.txt`; `scripts/pyproject.toml:9` — reword the comment so it no longer names the deleted file (the `dev` extra's own package list is unchanged).
3. `pnpm-lock.yaml` — regenerate with `pnpm install --lockfile-only` at the repo root; the diff must remove the `services/xstockstrat-identity` importer and packages only it used, and touch no other importer.
4. `docker-compose.yml` identity block — remove `WAIT_FOR`; healthcheck `test: ["CMD", "/app/service", "healthcheck"]`; keep `DB_POOL_MAX: "2"`, `JWT_SECRET`, `LEDGER_ENDPOINT` and everything else.
5. `deploy/homelab/compose.yml` identity block — `mem_limit` and a new `GOMEMLIMIT` set to the pair selected in Step 13; remove `WAIT_FOR` and `NODE_OPTIONS`; healthcheck `test: ["CMD", "/app/service", "healthcheck"]`; keep `DB_POOL_MAX: "2"`, `*db-direct`, `*db-ca`, `JWT_SECRET`.
6. `deploy/homelab/render-assert.jq` — make sure `GOMEMLIMIT` is projected in `env` (`:23`; present after #1718) and add one check beside the ledger's that fails with `mem-limit:xstockstrat-identity` unless identity's `mem` and `GOMEMLIMIT` equal the selected pair (`96m` = `100663296`, `128m` = `134217728`, `160m` = `167772160`).
7. `.do/app.yaml`, `.do/app.dev.yaml` — remove the identity component's `WAIT_FOR` key/value pair; nothing else. `GOMEMLIMIT` is set only in `deploy/homelab/compose.yml`, as for the other Go services: `docker-compose.yml` and `.do/*` set no memory limit for it to pair with.
8. `.github/workflows/ci.yml` — node-lint and node-test: remove the identity line from each `if:` and each matrix. The config-wiring filter: add the two `dbtls.go` paths of item 9.
9. `scripts/check-watcher-copies.py` — remove the identity line from group `"node"` (notify's stays); add group `"go-dbtls"` with `services/xstockstrat-ledger/internal/dbtls/dbtls.go` and `services/xstockstrat-identity/internal/dbtls/dbtls.go` (decision 1 of § Step Dependencies) and name `dbtls` in the module docstring's list. `.jscpd.json` — remove the identity `configWatcher.ts` line. `scripts/config-wiring.json` — remove the three Node entries (`dynamic` `…/configWatcher.ts:lookup`, receivers `…/authMode.ts:config` and `…/identityServiceImpl.ts:this.config`).
10. `packages/otel/produced-signals.tsv` — row 19 → path `services/xstockstrat-identity/internal/telemetry/otel.go`, literal `return "identity"`; rows 24, 25 → replace the identity `configWatcher.ts` path with `services/xstockstrat-identity/internal/config/watchcore.go`. Run the checker — do not assume it passes.
11. `scripts/bootstrap.py` — remove `"xstockstrat-identity"` from `NODE_SERVICES`. `xstockstrat.code-workspace` — the folder label becomes `xstockstrat-identity (Go)` and the identity entry leaves `eslint.workingDirectories`.
12. `services/xstockstrat-notify/src/services/configWatcher.ts:2-3` — reword the header comment so it no longer claims copies in ledger and identity (comment only; no code change; notify's lint and tests must stay green).
13. Build and start the image, then run the healthcheck in the container (F-05: this step's own verification, before the commit). Where the session cannot build images, follow **Verification fallback** below.

**Verification**:
```bash
test -f services/xstockstrat-ledger/go.mod && test ! -e services/xstockstrat-ledger/package.json && echo "precondition: ledger port in tree"
test ! -e services/xstockstrat-identity/src && test ! -e services/xstockstrat-identity/package.json && test ! -e scripts/requirements-manage-users.txt
# BUILD, LINT, COVERAGE, DBTEST and GATES (§ Common commands) — coverage total >= 40.0%
git diff HEAD -- pnpm-lock.yaml | grep '^[-+]  services/' | sort -u     # before the commit: only "-  services/xstockstrat-identity:"
awk '/^  xstockstrat-identity:/{f=1;next} /^  [a-z#]/{f=0} f && /WAIT_FOR|NODE_OPTIONS|"nc"/' docker-compose.yml deploy/homelab/compose.yml   # no output
python3 -c "
import yaml
for f in ('.do/app.yaml', '.do/app.dev.yaml'):
    c = next(s for s in yaml.safe_load(open(f))['services'] if s['name'] == 'xstockstrat-identity')
    keys = [e['key'] for e in c['envs']]
    assert 'WAIT_FOR' not in keys and {'DATABASE_CA_CERT', 'DB_POOL_MAX', 'JWT_SECRET', 'LEDGER_ENDPOINT'} <= set(keys), (f, keys)
print('do specs ok')"
awk '/^  xstockstrat-identity:/{f=1;next} /^  [a-z#]/{f=0} f && /mem_limit|GOMEMLIMIT|DB_POOL_MAX|test:/' deploy/homelab/compose.yml   # the Step 13 pair, DB_POOL_MAX "2", the exec healthcheck
grep -n "xstockstrat-identity" .github/workflows/ci.yml    # filter, go-lint if + matrix, identity-db-test, watchcore + dbtls filter lines; none under node-lint/node-test
python3 -c "import yaml; [yaml.safe_load(open(f)) for f in ('.github/workflows/ci.yml','.do/app.yaml','.do/app.dev.yaml','docker-compose.yml','deploy/homelab/compose.yml')]"
git ls-files services/xstockstrat-identity | grep -E '\.ts$|/(package|tsconfig|\.eslintrc)\.json$|pnpm-lock|\.prettierrc'      # no output
cmp services/xstockstrat-portfolio/.pre-commit-config.yaml services/xstockstrat-identity/.pre-commit-config.yaml
python3 scripts/check-watcher-copies.py && (cd scripts && uv run --no-sync pytest tests/test_check_watcher_copies.py -q)        # incl. group go-dbtls
grep -c "xstockstrat-identity/src" packages/otel/produced-signals.tsv scripts/config-wiring.json .jscpd.json scripts/check-watcher-copies.py   # 0 for each
(cd services/xstockstrat-notify && pnpm run lint && pnpm run test:coverage)                                                    # the comment edit broke nothing
(cd scripts && uv run --no-sync ruff check . && uv run --no-sync ruff format --check .)
# The docker commands need: a Docker daemon that can pull golang:1.27-alpine and gcr.io/distroless/static-debian12
# and reach the Go module proxy; .env (POSTGRES_PASSWORD, CONFIG_SECRETS_ENCRYPTION_KEY, JWT_SECRET) next to the
# committed .env.local; dev certs in THIS shell: scripts/gen-dev-certs.sh (once), then:
source scripts/mtls-dev-env.sh
docker compose build --no-cache xstockstrat-identity
docker compose up -d --wait xstockstrat-identity          # dependencies start; identity reports healthy
docker compose exec xstockstrat-identity /app/service healthcheck; echo "exit=$?"    # exit=0
docker inspect --format '{{.State.Health.Status}}' xstockstrat-identity              # healthy
docker compose exec xstockstrat-identity ls /app 2>&1 | head -1                       # fails: no shell, no ls — the image holds only the binary (FR-12(n))
```

**Verification fallback** — only when `docker compose build` fails in the session because the build cannot reach a base-image registry or the Go module proxy (a sandbox limit, not a Dockerfile error; feature 393 DEV-5 hit it). Everything above the docker commands still runs. Then:

1. Build the binary natively with the Dockerfile's exact flags:
   `(cd services/xstockstrat-identity && CGO_ENABLED=0 GOOS=linux GOWORK=off go build -ldflags="-s -w" -o "$OUT/service" ./cmd/server)`.
2. Prove the healthcheck one of two ways, in this order of preference:
   - **2a, image from a local equivalent build** — when both base images are present locally: build with a scratchpad copy of `I/Dockerfile` (not committed) that differs only in `COPY --from=modcache . /go/pkg/mod` replacing `RUN go mod download` plus `ENV GOPROXY=off` (the two lines feature 393 DEV-5 needed); tag it with the compose image name and run the same `up -d --wait`, `exec … /app/service healthcheck` (exit=0) and `inspect` (healthy) commands against it.
   - **2b, no image** — run `"$OUT/service"` as the service (`MTLS_CERT="$IDENTITY_MTLS_CERT"`, `MTLS_KEY="$IDENTITY_MTLS_KEY"`, `MTLS_CA_CERT`, `DATABASE_URL`, `CONFIG_ENDPOINT`, `LEDGER_ENDPOINT`, `JWT_SECRET`, `GRPC_PORT=50058`, `SERVICE_NAME=identity`) against a running config service and database, and run `"$OUT/service" healthcheck` with the same environment: exit 0 while it serves; exit 1 with certificates against the closed port after it stops (`connection refused` — not the missing-certificate exit, DEV-5).
3. Record in context.md which form ran, its commands and outputs, and the limitation in one sentence; add an Open Thread for the container start and in-container healthcheck that were not run.
4. Under this fallback the pre-merge evidence is form 2a plus the PR's hadolint job on `I/Dockerfile`; the first build of the unmodified Dockerfile is the `docker-build.yml` matrix job for `xstockstrat-identity` in the post-merge `deploy-dev.yml` run, which the session watches to completion and records. Form 2b is no commit evidence either (F-05; design § Constitution Rules Touched): under 2b alone Steps 14+15 stay uncommitted.

---

### Step 15 — test: cutover guards (UI platform guard, homelab oracle, bootstrap)

**Status**: `done`
**Service**: `xstockstrat-ui` (guard test), `scripts/` (oracle and bootstrap tests)
**Files**:
- `services/xstockstrat-ui/src/lib/server/dbTlsPlatformGuard.test.ts` — modify
- `scripts/tests/test_homelab_release_env.py` — modify
- `scripts/tests/test_bootstrap.py` — modify

**Reviewers**: Service owner — `xstockstrat-ui` — no direct DB access (except audit log); Service owner — `xstockstrat-identity` — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config); Platform Lead — service registry consistency

**Codebase Evidence**:
- `UI/src/lib/server/dbTlsPlatformGuard.test.ts` on the current tree: header `:1-2` ("the five DB services' src/ trees"); `DB_SERVICES` `:11-17` (identity `:13`), used by `missingCa` (`:54`) for the `.do` CA-binding check; `DBTLS_COPIES` identity entry `:22`; `ENTRY_FILES` identity entry `:30`; `ALLOWED_OTHER_SSL` `:39`; `SCANNED` `:100` (walks `services/<svc>/src` for every `DB_SERVICES` entry at module load — a missing `services/xstockstrat-identity/src` fails the whole file); `.do` binding tests `:105-117` ("all five services"); hash test `:164-171` ("the five copies hash to one SHA-256"); per-entry assertions `:178-184` (`it.each(ENTRY_FILES)`).
- The same file after #1718 (`L@`, read this session): header `:1-2` "the four Node DB services' src/ trees"; `DB_SERVICES` `:11-17` unchanged (five names); `:18` `const NODE_DB_SERVICES = DB_SERVICES.filter((svc) => svc !== 'xstockstrat-ledger');`; `DBTLS_COPIES` `:21-26` (identity `:22`); `ENTRY_FILES` `:28-33` (identity `:29`); `:37` `const ALLOWED_OTHER_SSL: { file: string; text: string }[] = [];`; `SCANNED` `:92-94` built from `NODE_DB_SERVICES`; `.do` tests `:97-109` ("all five services" kept); hash test `:156-163` ("the four copies hash to one SHA-256"); `:170-176` `it.each(ENTRY_FILES)`; 17 tests.
- Recon § Existing Business Rules trap: removing identity from `DB_SERVICES` silently drops platform `@AC-5 @266` coverage for identity (the Go service still binds the CA) — split the lists (D-34: keep `DB_SERVICES`, use a Node-only list for the source scan). Durable rule: `UI/acceptance/fix-db-tls-fail-closed.feature` (`@AC-4,7,8 @266`) — the audit-route guard must not weaken.
- `scripts/tests/test_homelab_release_env.py:630-633` path constants (`UI`, `IND`, `NTF`, `ANA`; after #1718 also `LED` `:634`); `:638` `MUTATIONS`; `:688-690` the indicators mutations (after #1718 followed by three `mem-limit:xstockstrat-ledger` entries: another positive limit, another `GOMEMLIMIT`, no `GOMEMLIMIT`). `deploy/homelab/render-assert.jq:53` already reports a missing `mem_limit`, so deleting it is no RED for a new check. CI job `homelab-render` runs `uv run --no-sync pytest tests/test_homelab_release_env.py` (`.github/workflows/ci.yml:1403`); the render tests need `docker compose` and `jq` and fail under `CI=true` without them.
- `scripts/tests/test_bootstrap.py:69` (`pnpm install --frozen-lockfile` × 7; after #1718 × 6), `:163` (tail `"  → xstockstrat-ledger\n9.15.9\n"`; after #1718 `xstockstrat-identity`), `:181` (count 4; after #1718 3). Feature 393 DEV-5: removing a service from `NODE_SERVICES` changes all three assertions.
- How the UI suite runs (feature 393 Step 15, re-read this session in `L@`): `pnpm run test:unit <file>` (runs `svelte-kit sync` first — a bare `vitest run` fails on `$app/tsconfig`), `pnpm run typecheck`, `pnpm run test:coverage` (the `node-test` job's command).
- acceptance.feature AC-20 (the selected pair; total ≤ 3072 MiB = 3221225472 bytes) and AC-21 (each gate exits 0; CI runs go lint, go test with coverage ≥ 40 % and `identity-db-test`).

**Lands with**: `Step 14`

**TDD**: `red-green required`

**Covers**: `AC-20, AC-21`

**Instructions**:
1. `UI/src/lib/server/dbTlsPlatformGuard.test.ts` (on the tree after #1718) —
   - keep `DB_SERVICES` (five names), `missingCa` and the `.do` `DATABASE_CA_CERT` binding tests unchanged — the Go identity still binds the CA;
   - `NODE_DB_SERVICES` excludes both Go services (`xstockstrat-ledger`, `xstockstrat-identity`), so `sourceFiles` no longer opens `services/xstockstrat-identity/src`;
   - remove the identity entries from `DBTLS_COPIES` and `ENTRY_FILES`, leaving notify, config and the UI; retitle the hash test to three copies and the header comment to three Node DB services; leave `hasInlineTls`, `sslCaptures`, the per-entry assertions, `ALLOWED_OTHER_SSL` and the mutation test as they are (the Go successor of the identity entry check is `I/internal/dbtls/guard_test.go`, Step 4);
   - result: one test fewer than before the edit (the identity row of the `ENTRY_FILES` table; 17 → 16 after #1718);
   - C-12: the file uses no domain fixtures (it reads repo files); nothing to import from `e2e/fixtures`.
2. `test_homelab_release_env.py` — add `IDN = '.services["xstockstrat-identity"]'` beside the other path constants and three entries to `MUTATIONS`, each a change only Step 14's new oracle check can see (AC-20):
   - `("mem-limit:xstockstrat-identity", f'{IDN}.mem_limit = "67108864"')` — another positive limit (64 MiB; the total stays under the budget);
   - `("mem-limit:xstockstrat-identity", f'{IDN}.environment.GOMEMLIMIT = "64MiB"')`;
   - `("mem-limit:xstockstrat-identity", f"del({IDN}.environment.GOMEMLIMIT)")`.
   Do not add `del({IDN}.mem_limit)` (the old oracle already reports it). RED capture: Steps 14 and 15 share one working tree, so take the RED run with Step 14's oracle change set aside — copy the edited `deploy/homelab/render-assert.jq` to the scratchpad, restore the pre-edit oracle with `git show HEAD:deploy/homelab/render-assert.jq > deploy/homelab/render-assert.jq`, run the three cases (3 failed), copy the edited oracle back and run them again (3 passed).
3. `test_bootstrap.py` — three assertions follow the removal of identity from `NODE_SERVICES`: the install count at `:69` drops by one, the expected tail at `:163` names the first remaining entry (`xstockstrat-notify`), and the count at `:181` drops by one.
4. AC-21 is this step's run of the gates on the cutover tree (**Verification**), plus the CI configuration check.

**Verification**:
```bash
(cd services/xstockstrat-ui && pnpm run test:unit src/lib/server/dbTlsPlatformGuard.test.ts)  # "Tests  16 passed (16)"; no ENOENT from readdirSync
(cd services/xstockstrat-ui && pnpm run lint && pnpm run typecheck)
(cd services/xstockstrat-ui && pnpm run test:coverage)                                       # the node-test job's command; the thresholds of vitest.config.ts hold (exit 0)
grep -n "xstockstrat-identity/" services/xstockstrat-ui/src/lib/server/dbTlsPlatformGuard.test.ts   # no output: no path under the identity tree (the bare name stays in DB_SERVICES)
grep -n "e2e/fixtures\|helpers/auth" services/xstockstrat-ui/src/lib/server/dbTlsPlatformGuard.test.ts   # no output (C-12 verdict: exempt)
# RED then GREEN for the three oracle mutations (needs docker compose + jq; CI=true turns a skip into a failure)
KEEP="$(mktemp)"; cp deploy/homelab/render-assert.jq "$KEEP"
git show HEAD:deploy/homelab/render-assert.jq > deploy/homelab/render-assert.jq
(cd scripts && CI=true uv run --no-sync pytest tests/test_homelab_release_env.py -q -k "mem-limit and identity")   # RED: 3 failed
cp "$KEEP" deploy/homelab/render-assert.jq && git diff --stat HEAD -- deploy/homelab/render-assert.jq               # Step 14's oracle change is back
(cd scripts && CI=true uv run --no-sync pytest tests/test_homelab_release_env.py -q -k "mem-limit and identity")   # GREEN: 3 passed
(cd scripts && CI=true uv run --no-sync pytest tests/test_homelab_release_env.py tests/test_bootstrap.py tests/test_check_watcher_copies.py -q)   # incl. the memory total <= 3072 MiB
# AC-21 — every language-coupled gate on the cutover tree
python3 scripts/check-watcher-copies.py && node scripts/check-config-wiring.mjs --final && python3 scripts/check-otel-produced-signals.py && echo "gates ok"
python3 -c "
import yaml
j = yaml.safe_load(open('.github/workflows/ci.yml'))['jobs']
rows = {r['service']: r['coverage_threshold'] for r in j['go-lint']['strategy']['matrix']['include']}
assert rows.get('xstockstrat-identity') == 40, rows
assert 'xstockstrat-identity' not in j['node-lint']['strategy']['matrix']['service']
assert all(r['service'] != 'xstockstrat-identity' for r in j['node-test']['strategy']['matrix']['include'])
assert 'identity-db-test' in j and 'identity-db-test' in j['ci-gate']['needs']
print('ci rows ok')"
# COVERAGE and DBTEST (§ Common commands): total >= 40.0%, no SKIP
```

---

### Step 16 — docs: service docs, platform docs, constitution entries and reports

**Status**: `done`
**Service**: `docs/`, `services/xstockstrat-identity/` docs, `.claude/`
**Files**:
- `CLAUDE.md` — modify
- `services/xstockstrat-identity/CLAUDE.md` — modify
- `services/xstockstrat-identity/docs/context-constitution.md` — modify
- `services/xstockstrat-identity/docs/context-constitution-findings.md` — modify
- `services/xstockstrat-identity/docs/operations.md` — modify
- `docs/context-constitution.md` — modify
- `docs/context-constitution-findings.md` — modify
- `docs/patterns/docker-build.md` — modify
- `docs/patterns/database.md` — modify
- `docs/patterns/config-startup.md` — modify
- `docs/patterns/config-governance.md` — modify
- `docs/patterns/dry-guard-rail.md` — modify
- `docs/patterns/test-data-inventory.md` — modify
- `docs/patterns/ci-overview.md` — modify
- `docs/patterns/header-propagation.md` — modify
- `docs/patterns/inter-service-mtls.md` — modify
- `docs/setup/getting-started.md` — modify
- `docs/setup/digitalocean.md` — modify
- `docs/runbooks/add-data-source.md` — modify
- `docs/runbooks/infra-cost-reduction.md` — modify
- `docs/runbooks/ohlcv-lock-budget-tuning.md` — modify
- `services/xstockstrat-config/docs/context-constitution.md` — modify
- `services/xstockstrat-agent/docs/context-constitution.md` — modify
- `services/xstockstrat-agent/docs/context-constitution-findings.md` — modify
- `services/xstockstrat-ui/docs/context-constitution.md` — modify
- `services/xstockstrat-notify/docs/context-constitution-findings.md` — modify
- `services/xstockstrat-ui/src/lib/server/oidcConfig.ts` — modify (comment `:25` only)
- `.claude/agents/codebase-discovery.md` — modify
- `.claude/agents/qa-tester.md` — modify
- `.claude/skills/sdd-qa/SKILL.md` — modify
- `.claude/skills/sdd-qa/reference/lang-node.md` — modify
- `.claude/skills/sdd-spec/reference/step-constraints.md` — modify
- `.claude/skills/sdd-spec/reference/spec-template.md` — modify
- `.claude/skills/sdd-execute/reference/tooling-setup.md` — modify
- `.claude/skills/onboard/SKILL.md` — modify
- `docs/reports/<ISO-date>-identity-go-port-behavior-differences.md` — create
- `docs/reports/<ISO-date>-identity-auth-code-redeemable-after-deactivation-defect.md` + `.status` — create
- `docs/reports/<ISO-date>-identity-refresh-oauth-empty-audience-defect.md` + `.status` — create
- `docs/reports/<ISO-date>-identity-update-password-revoke-failure-unaudited-defect.md` + `.status` — create
- `docs/reports/<ISO-date>-identity-link-owner-raw-text-comparison-defect.md` + `.status` — create
- `docs/reports/<ISO-date>-identity-audit-stalled-ledger-parks-handlers-defect.md` + `.status` — create

**Reviewers**: none

**Codebase Evidence**:
- Lines below were read on the current tree; feature 393's docs step (`L@`) edits most of the same files (`git diff origin/main-dev origin/claude/friendly-newton-lgk1l3 --stat`: 48 files), so re-grep before editing.
- Root `CLAUDE.md:106` (registry row "Node.js"), `:210` ("config, ledger, the other Node leaves"), `:224` (budget row "Node"); the row's values (direct, pool 2) do not change (F-06).
- `I/CLAUDE.md` — § Role ("Node.js gRPC service"), § Docker Build Pattern ("`pnpm deploy` approach"), § Ports (`src/grpc/externalIdentity.ts`), § Dependencies (`src/grpc/ledgerAudit.ts`), § Config Keys (`src/authMode.ts`), § Observability, § Environment Variables. Sibling form: `P/CLAUDE.md` § Docker Build Pattern.
- `I/docs/context-constitution.md:14-29` IDENTITY-1..17 cite `process.env`, `identityServiceImpl.ts`, `adminGate(call, callback)`, ts-proto string enums (IDENTITY-3, IDENTITY-9); `I/docs/context-constitution-findings.md:18-19` (the two latent bugs the product spec preserves), `:12` (the CLAUDE.md env-var drift row); `I/docs/operations.md:24` ("copied into the identity Docker image at `/app/scripts/manage-users.py` … run via `docker exec`") — FR-12(n).
- Exact citations of identity's TypeScript paths outside the service (grep this session for `xstockstrat-identity/src`, `identityServiceImpl`, `src/authMode`, the brace form `xstockstrat-{…identity…}`): `docs/context-constitution.md:25,28,33,35,45,47,73`; `docs/context-constitution-findings.md:29,52,61,66,72,84,88,92`; `docs/patterns/config-governance.md:110,133,246`; `docs/patterns/config-startup.md:140`; `docs/patterns/database.md:201`; `docs/patterns/dry-guard-rail.md:81,83,92`; `docs/patterns/header-propagation.md:30,130,184`; `docs/patterns/inter-service-mtls.md:59,69,73`; `docs/runbooks/add-data-source.md:59,129`; `services/xstockstrat-agent/docs/context-constitution.md:29,36`; `services/xstockstrat-agent/docs/context-constitution-findings.md:62`; `services/xstockstrat-config/docs/context-constitution.md:14,15,32,47`; `services/xstockstrat-notify/docs/context-constitution-findings.md:59`; `services/xstockstrat-ui/docs/context-constitution.md:34`; `UI/src/lib/server/oidcConfig.ts:25` ("identity's parseAuthMode (src/authMode.ts)"); `.claude/skills/sdd-execute/reference/tooling-setup.md:30`.
- Identity named in a Node/pnpm list: `docs/patterns/docker-build.md:11,22,536` (Go lists `:14`); `docs/patterns/database.md:199`; `docs/patterns/test-data-inventory.md:83`; `docs/patterns/ci-overview.md:18,24,25,91` (`go-lint (×3)`, `node-lint (×5)`, `node-test (×5)`, the Node-leaves coverage note; the db-test rows `:26-29` gain `identity-db-test`); `docs/setup/getting-started.md:166,170,260`; `docs/setup/digitalocean.md:436`; `docs/runbooks/infra-cost-reduction.md:17`; `docs/runbooks/ohlcv-lock-budget-tuning.md:90`; `.claude/agents/codebase-discovery.md:31`; `.claude/agents/qa-tester.md:44`; `.claude/skills/sdd-qa/SKILL.md:32`; `.claude/skills/sdd-qa/reference/lang-node.md:3,24`; `.claude/skills/sdd-spec/reference/step-constraints.md:37,39`; `.claude/skills/sdd-spec/reference/spec-template.md:160,163`; `.claude/skills/onboard/SKILL.md:166`.
- Named but not language-coupled, left alone: `docs/runbooks/reviewer-registry.md:20`, `docs/runbooks/authelia-sso-cutover.md` (already runs `manage-users.py` with `uv run` from a checkout, `:78-147`), `docs/setup/digitalocean.md:251` ("Go/Node services" stays true), `.claude/skills/sdd-spec/SKILL.md:98`, the other services' `CLAUDE.md` dependency rows, `.do/app*.yaml` section comments (`:406` / `:404` "Node.js services" above the identity component — drift feature 393 DEV-5 already recorded).
- `docs/patterns/dry-guard-rail.md:80-86` (security copies: the `dbTls.ts` and `src/mtls.ts` sets), `:87-98` (watcher cores). `P/internal/config/watchcore.go:3` — "Byte-identical in xstockstrat-{trading,portfolio,marketdata}/internal/config; edit all three".
- `.claude/skills/sdd-qa/reference/defect-filing.md` — report name `docs/reports/<ISO-date>-<slug>-defect.md`, sidecar `.status` holding `open`, load-bearing template headings.
- product-spec FR-12 (a)–(t) and "Each caller-visible item is reported as a behavior note under `docs/reports/`; no existing bug is fixed"; the preserved findings (product-spec `:129-131`; context.md § Open Threads, last item; design § Per-RPC 8, 9, 19, 25); design.md § Open Risks (DigitalOcean certificate SAN; stalled ledger; cached pgx plan after a column-type migration).

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. Re-grep each file for the cited lines before editing (line numbers move, and feature 393 edited the same lists). Change only statements this feature made false: identity's language, runtime, file paths, lint/test commands, healthcheck form and CI job description. Do not restate mechanism the code shows (root `CLAUDE.md` litmus).
2. Root `CLAUDE.md`: registry row → Go; `:210` wording; budget row language → Go.
3. `I/CLAUDE.md`: Role, Docker Build Pattern (the Go template sentence of the Go siblings), reader and file names → the Go packages (`internal/service`, `internal/audit`, `internal/config`, `internal/caller`); add the `/app/service healthcheck` line; Environment Variables: fix the row the findings file names (`LEDGER_ENDPOINT`, `DB_POOL_MAX` listed) only if it is still wrong after the rewrite of that section; § Operations: `manage-users.py` runs from a checkout with `uv run` (FR-12(n)).
4. `I/docs/context-constitution.md`: re-point IDENTITY-1..17 evidence to the Go files and symbols (`token.Secret`, `credential`, `service.adminGate`, `repository` transactions, `caller.HasPeerSAN`, `repository.InsertLink`); IDENTITY-3 ("raw numeric codes, untyped handlers") and IDENTITY-9 ("ts-proto string enum") are rewritten for the Go forms (`codes.*`, generated enum). Add rules only for invariants an editor would otherwise miss: the JWT payload is written by hand in a fixed key order (never `encoding/json`); verification order is jsonwebtoken's (D-4); `dbtls` is the only DB-config constructor (guard test); handlers run detached from request cancellation (D-15); the audit call has no deadline and sets its headers itself, not through an interceptor (R-3); a cached pgx plan can fail once after a column-type migration (R-4).
5. `I/docs/context-constitution-findings.md`: re-point paths; the two latent bugs stay open and link the defect reports of item 8. `I/docs/operations.md:24`: drop the in-image copy and the `docker exec` path.
6. Platform docs listed in **Files**: move identity from the Node lists to the Go lists (Docker pattern incl. the `depends_on` summary row; lint/coverage command tables; fixture-home table — Go `internal/testdata/` now materialized in identity; the CI job rows and their `×N` counts plus the `identity-db-test` row; the toolchain row of `tooling-setup.md:30`; the instance-size row; runtime lists; workspace-independent lists). `docs/patterns/dry-guard-rail.md`: the `dbTls.ts` set is three copies and `src/mtls.ts` two (after #1718: counts follow the tree), the Go `watchcore.go` set gains identity, the Node `configWatcher.ts` exemption names notify only, and a new entry names the two Go `dbtls.go` copies with their `go-dbtls` check (`scripts/check-watcher-copies.py`). `docs/patterns/header-propagation.md:130`: the identity → ledger call site becomes `services/xstockstrat-identity/internal/audit/audit.go` (explicit per-call metadata). `docs/patterns/inter-service-mtls.md:59,69,73`: the SAN tables live in `internal/service` / `internal/caller`. `docs/patterns/config-governance.md:110,133,246` and `docs/runbooks/add-data-source.md:59,129`: reader paths → `internal/config/config.go`. `services/xstockstrat-config/docs/context-constitution.md:47`: identity leaves the Node brace path; the Go gate is `internal/config/watchcore.go` `snapshotWaitTimeout`. `docs/context-constitution-findings.md`: update the doc-drift row for the `watchcore.go:3` header (five copies, header names three).
7. `UI/src/lib/server/oidcConfig.ts:25` — the comment cites identity's `internal/config/config.go` `AuthMode` instead of `src/authMode.ts` (comment only).
8. Reports (date = the day this step runs), the defects with the template of `defect-filing.md` and a `.status` of `open`:
   - behavior note `…-identity-go-port-behavior-differences.md`: FR-12 (a)–(t) plus any letter the Deviation Log added, each with what a caller or operator can observe; under (k) the instrumentation scope name (`identity`, was `xstockstrat.identity`); under (d) the open check of the DigitalOcean managed-PostgreSQL certificate SAN before a DigitalOcean environment runs the Go image; under (n) the removed `docker exec` path;
   - `…-identity-auth-code-redeemable-after-deactivation-defect.md` — a user deactivated inside the 60 s window can still redeem an auth code (design § Per-RPC 8 trap; preserved);
   - `…-identity-refresh-oauth-empty-audience-defect.md` — `RefreshOAuthToken` mints `aud: ""` when `resource` is omitted (§ Per-RPC 9; preserved);
   - `…-identity-update-password-revoke-failure-unaudited-defect.md` — a failed token revocation leaves the password changed and unaudited (§ Per-RPC 19; preserved);
   - `…-identity-link-owner-raw-text-comparison-defect.md` — the owner comparison is raw text, so an upper-case UUID that owns the subject is answered `account already linked` (§ Per-RPC 25; preserved);
   - `…-identity-audit-stalled-ledger-parks-handlers-defect.md` — a ledger that accepts and never answers parks admin handlers without bound (no deadline, `@AC-52 @294`; preserved), with Step 13's measurement;
   - when Step 13 selected `160m`: the FR-11 excess as a sixth defect of this feature (add its files to the Deviation Log).
   Before filing, check `docs/reports/` and `I/docs/context-constitution-findings.md:51-63` for an existing open report of the same defect; extend it instead of filing a duplicate.
9. Repeat the DigitalOcean SAN note in the PR description (design § Open Risks).

**Verification**:
```bash
python3 scripts/check-context-map.py                         # "OK - all context-map and doc references resolve."
node scripts/check-config-wiring.mjs --doc-check             # exit 0
python3 scripts/check-otel-produced-signals.py               # exit 0
npx --yes markdownlint-cli2 --config .markdownlint.yaml "CLAUDE.md" "services/xstockstrat-identity/CLAUDE.md" "services/xstockstrat-identity/docs/*.md"   # 0 issues
grep -rnE "xstockstrat-identity/src|identityServiceImpl|src/authMode" CLAUDE.md docs/patterns docs/setup docs/runbooks/add-data-source.md docs/context-constitution.md .claude services/xstockstrat-identity/CLAUDE.md services/xstockstrat-identity/docs services/xstockstrat-{config,agent,ui,notify}/docs services/xstockstrat-ui/src/lib/server/oidcConfig.ts   # no output outside Resolved/history entries
grep -n "xstockstrat-identity" CLAUDE.md | grep -i "node"   # no output
grep -rnE "xstockstrat-\{[^}]*identity[^}]*\}/(src|package\.json|pnpm-lock)" docs/patterns docs/setup docs/runbooks docs/context-constitution.md .claude services/xstockstrat-config/docs   # no output
grep -n "docker exec" services/xstockstrat-identity/docs/operations.md   # no output
(cd services/xstockstrat-ui && pnpm run lint)                # the comment edit
ls docs/reports/*identity-go-port-behavior-differences.md docs/reports/*identity-*-defect.status | wc -l     # >= 6
head -1 docs/reports/*identity-auth-code-redeemable-after-deactivation-defect.status docs/reports/*identity-refresh-oauth-empty-audience-defect.status docs/reports/*identity-update-password-revoke-failure-unaudited-defect.status docs/reports/*identity-link-owner-raw-text-comparison-defect.status docs/reports/*identity-audit-stalled-ledger-parks-handlers-defect.status   # open
```

---

### Step 17 — test: live verification (healthcheck, keepalive, connection budget, container at the limit, cross-implementation login)

**Status**: `done`
**Service**: `xstockstrat-identity`
**Files**:
- `services/xstockstrat-identity/internal/service/live_test.go` — create (live checks; each skips unless `IDENTITY_LIVE_ENDPOINT` is set)
- `docs/roadmap/features/394-identity-go-port/context.md` — modify (the commands and outputs of this step)

**Reviewers**: Service owner — `xstockstrat-identity` — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config)

**Codebase Evidence**:
- acceptance.feature AC-19: "/app/service healthcheck … exits 0 only after the config snapshot and the SELECT 1 probe have succeeded" and "a client that pings every 30 seconds without an open stream is not sent GOAWAY". Feature 393 DEV-4: the keepalive options' wiring had no committed unit proof (a real ping run takes minutes; the default policy sent GOAWAY `too_many_pings` on the fourth idle ping) — the env-gated live test is the committed proof (`L@/internal/service/live_test.go`).
- Clients ping every 30 s with `PermitWithoutStream`: `P/internal/config/watchcore.go:24-29`, `T/internal/service/trading.go:214-218`; the UI and agent hold long-lived identity channels (recon § Dependencies).
- `I/internal/mtls/mtls.go` `ClientConfig("xstockstrat-identity")` pins the server SAN whatever host is dialed; Step 10 keeps `internal/service` free of a `TestMain`, so a test there reads `MTLS_*` from the shell. `scripts/mtls-dev-env.sh:27-43` exports `MTLS_CA_CERT` and the per-service leaves (`IDENTITY_MTLS_CERT`/`_KEY`, `UI_…`, `NOTIFY_…`).
- `I/internal/dbtls` rejects only `ssl*` keys and `uselibpqcompat` in `DATABASE_URL` (the copied `dbtls.go`), so `application_name=<x>` is accepted and identifies this process's connections in `pg_stat_activity`. Root `CLAUDE.md:224` — identity's direct budget is 2 (F-06).
- Debate D-24: the whole memory scenario is repeated once in a container at the chosen limit: no OOM kill.
- UI sign-in: `UI/src/routes/api/auth/login/+server.ts` (`POST` JSON `{email, password}` → `identityClient.authenticateUser` → session cookies); the UI verifies the access token with `jose` and rejects a first-party token carrying any `aud` (recon § Dependencies, `auth.ts:37`); the health URL `/insights/api/health` is public. `scripts/manage-users.py:217` `create-user` writes a Python bcrypt hash (`:99` `_hash_password`).
- Step 14's Verification fallback: when no image can be built in the session, the container checks below are recorded as not run, with the reason, as Open Threads.

**TDD**: `N/A (live characterization of the running service: the tests assert behavior Steps 9–10 implement and pin in-process, and skip unless IDENTITY_LIVE_ENDPOINT is set)`

**Covers**: `AC-3, AC-6, AC-19, AC-20`

**Instructions**:
1. `internal/service/live_test.go` (untagged, so BUILD and LINT cover it). Each test starts with `t.Skip` when `IDENTITY_LIVE_ENDPOINT` (`host:port`) is empty and dials it with `mtls.ClientConfig("xstockstrat-identity")`, reading `MTLS_*` from the shell:
   - `TestLive_KeepaliveIdlePings` (AC-19) — client `keepalive.ClientParameters{Time: 30 * time.Second, Timeout: 10 * time.Second, PermitWithoutStream: true}`; one `grpc.health.v1.Health/Check` → SERVING; then no RPC for 180 s: `conn.WaitForStateChange(ctx180s, connectivity.Ready)` returns `false`; a final `Health/Check` → SERVING;
   - `TestLive_AtMostTwoDatabaseConnections` (F-06) — needs `IDENTITY_LIVE_APP_NAME` and `IDENTITY_DB_TEST_URL`, else `t.Fatal`; while 16 goroutines call `ListUsers` (admin scope) for 5 s it polls `SELECT count(*) FROM pg_stat_activity WHERE application_name = $1` over its own connection (built with `dbtls.ConnConfig`) and never sees more than 2;
   - `TestLive_ValidateTokenStatuses` — `ValidateToken{token: ""}` → INVALID_ARGUMENT `token required`; a garbage token → UNAUTHENTICATED `invalid or expired token`.
   C-13: no domain fixture is declared.
2. Run the commands of **Verification** in order and paste each command with its output into context.md under this step's session heading. A `--- SKIP` of a live test is not evidence.
3. AC-3 / AC-6 through the running stack (block 5): needs the UI, `xstockstrat-config` and the Go identity; a user created with `uv run scripts/manage-users.py create-user` (a Python hash). A login through the UI proves the Python hash verifies in Go, and the authenticated page proves `jose` accepts the Go-minted token. Start the UI as containers, or as the built server on the host (`pnpm build`, `node build`) when there is no UI image; under neither, record the limitation and keep the Open Thread "UI login end to end" open — Step 11's cross-implementation run stays the evidence for AC-3 and AC-6.
4. D-24 confirmation (block 6) needs the image; under Step 14's fallback record it as not run, as an Open Thread.
5. Close the Open Threads that the recorded outputs settle.

**Verification**:
```bash
# BUILD, LINT and COVERAGE (§ Common commands; total >= 40.0%) with the new file, then:
(cd services/xstockstrat-identity && GOWORK=off go test ./internal/service/ -run 'TestLive_' -count=1 -v | grep -c "^--- SKIP")   # 3: without IDENTITY_LIVE_ENDPOINT nothing runs

# 0. Setup — dev certs in this shell, the stack, a host-runnable binary
source scripts/mtls-dev-env.sh
export MTLS_CERT="$IDENTITY_MTLS_CERT" MTLS_KEY="$IDENTITY_MTLS_KEY"   # the leaf the healthcheck and the live tests present
docker compose up -d --wait xstockstrat-identity                       # no image (Step 14 fallback): the natively started service on 127.0.0.1:50058
test -n "$IDENTITY_DB_TEST_URL"
OUT="$(mktemp -d)"; BIN="$OUT/service"
(cd services/xstockstrat-identity && CGO_ENABLED=0 GOWORK=off go build -ldflags="-s -w" -o "$BIN" ./cmd/server)

# 1. AC-19 — the healthcheck against the serving instance
docker compose exec xstockstrat-identity /app/service healthcheck; echo "container healthcheck exit=$?"   # exit=0
GRPC_PORT=50058 "$BIN" healthcheck; echo "binary healthcheck exit=$?"                                      # exit=0

# 2. AC-19 — config service unreachable: the healthcheck never passes and the port never accepts, exit after about 90 s
PORT=50158; : > "$OUT/accepted"; : > "$OUT/healthy"
GRPC_PORT=$PORT CONFIG_ENDPOINT=127.0.0.1:1 DATABASE_URL="$IDENTITY_DB_TEST_URL" "$BIN" > "$OUT/gate.log" 2>&1 & PID=$!
START=$(date +%s)
while kill -0 "$PID" 2>/dev/null; do
  nc -z 127.0.0.1 "$PORT" 2>/dev/null && echo accepted >> "$OUT/accepted"
  GRPC_PORT=$PORT "$BIN" healthcheck 2>/dev/null && echo healthy >> "$OUT/healthy"; sleep 1; done
wait "$PID"; RC=$?; ELAPSED=$(( $(date +%s) - START ))
echo "config-gate rc=$RC elapsed=${ELAPSED}s accepted=$(wc -l < "$OUT/accepted" | tr -d ' ') healthy=$(wc -l < "$OUT/healthy" | tr -d ' ')"
test "$RC" -ne 0 && test "$ELAPSED" -ge 85 && test "$ELAPSED" -le 105 && test ! -s "$OUT/accepted" && test ! -s "$OUT/healthy" && echo "config-gate PASS"

# 3. AC-19 — 30 s pings, no stream, 180 s
(cd services/xstockstrat-identity && IDENTITY_LIVE_ENDPOINT=127.0.0.1:50058 GRPC_GO_LOG_SEVERITY_LEVEL=error GOWORK=off \
  go test ./internal/service/ -run 'TestLive_KeepaliveIdlePings' -count=1 -v -timeout 300s 2>&1 | tee "$OUT/keepalive.log")
grep -c "^--- PASS: TestLive_KeepaliveIdlePings (18[0-9]" "$OUT/keepalive.log"    # 1: it ran for the full 180 s
grep -c "too_many_pings\|ENHANCE_YOUR_CALM" "$OUT/keepalive.log"                  # 0

# 4. F-06 — OTel on with an unreachable collector, DB_POOL_MAX unset: it serves and holds at most 2 connections
APP="identity-live-$$"; PORT=50159
env -u DB_POOL_MAX GRPC_PORT=$PORT CONFIG_ENDPOINT=127.0.0.1:50060 LEDGER_ENDPOINT=127.0.0.1:50057 APPLICATION_ENV=development \
  JWT_SECRET="$JWT_SECRET" OTEL_ENABLED=true OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9 \
  DATABASE_URL="${IDENTITY_DB_TEST_URL}&application_name=${APP}" "$BIN" > "$OUT/conn.log" 2>&1 & PID=$!
for i in $(seq 1 30); do GRPC_PORT=$PORT "$BIN" healthcheck 2>/dev/null && break; sleep 1; done
GRPC_PORT=$PORT "$BIN" healthcheck; echo "otel-unreachable healthcheck exit=$?"    # exit=0: telemetry did not block boot
(cd services/xstockstrat-identity && IDENTITY_LIVE_ENDPOINT=127.0.0.1:$PORT IDENTITY_LIVE_APP_NAME="$APP" GOWORK=off \
  go test ./internal/service/ -run 'TestLive_AtMostTwoDatabaseConnections|TestLive_ValidateTokenStatuses' -count=1 -v | grep -E "^--- (PASS|FAIL|SKIP)")   # 2 PASS, no FAIL, no SKIP
kill "$PID"; wait "$PID"

# 5. AC-3 / AC-6 — a Python-hashed user signs in through the UI against the Go identity
uv run scripts/manage-users.py create-user "$UI_EMAIL" --roles trader    # the password prompt reads a terminal: answer it through a pty (python3 -c 'import pty; …')
docker compose up -d --wait xstockstrat-ui                               # or the built server on the host (Instructions item 3)
JAR="$OUT/cookies"
curl -sS -c "$JAR" -o /dev/null -w 'login HTTP %{http_code}\n' -H 'content-type: application/json' \
  -d "{\"email\":\"$UI_EMAIL\",\"password\":\"$UI_PASSWORD\"}" http://localhost:3000/api/auth/login      # login HTTP 200
grep -c "access_token" "$JAR"                                                                           # 1
curl -sS -b "$JAR" -o /dev/null -w 'session page HTTP %{http_code}\n' http://localhost:3000/trader      # 200, not a 303 to /auth/login: jose accepted the token

# 6. D-24 / AC-20 — the image at the selected limit, driven with Step 13's scenario (driver in the scratchpad)
#    start the service container with --memory <selected mem_limit> and -e GOMEMLIMIT=<selected value>, name it identity-limit, run the scenario, then:
docker inspect --format 'OOMKilled={{.State.OOMKilled}} Running={{.State.Running}}' identity-limit      # OOMKilled=false Running=true

# 7. The record
C=docs/roadmap/features/394-identity-go-port/context.md
grep -c "PASS: TestLive_KeepaliveIdlePings" "$C"                                   # 1
grep -c "config-gate rc=[1-9][0-9]* elapsed=[0-9]*s accepted=0 healthy=0" "$C"     # 1
grep -c "PASS: TestLive_AtMostTwoDatabaseConnections" "$C"                         # 1
grep -n "login HTTP 200\|session page HTTP\|OOMKilled=" "$C"                       # the UI login and the limit run, or the recorded fallback reason for each
```

---

## Deviation Log

### DEV-1: Step 3 — `wire.NodePgTime` is not needed
**Spec said**: "`NodePgTime(t time.Time) time.Time` (D-13: the microsecond fraction as node-pg reads it, `1000 * parseFloat("0.<fraction>")` in float64 without fused multiply-add, truncated to the millisecond)".
**Actual**: one helper, `wire.Millis` (`t.Truncate(time.Millisecond)`), serves every timestamp; no `NodePgTime` exists. `wire.Timestamp` holds the reply form (milliseconds split toward zero).
**Reason**: `Math.trunc(1000 * parseFloat(fraction))` equals the plain millisecond truncation for all 1,000,000 microsecond fractions (enumerated in Node 22 on 2026-12-25), so the float form would be code without an effect (C-18). The 281 `pg` vectors recorded from node-pg's own parser pin the equality. Later steps that name `NodePgTime` use `Millis`.

### DEV-2: Steps 3 and 4 — names and one rule added
**Spec said**: `ClaimRoles([]*string)`; `First` "drop values with a leading or trailing space, join the rest with `", "`".
**Actual**: `internal/credential/opaque.go` (+ `_test.go`) replaces `secrets.go`, which the repository's `.gitignore` excludes. The helper is `wire.NonNull` (it serves `redirect_uris` too, D-27). `First` also reads a header holding any byte outside printable ASCII as absent, and drops a line holding a control character.
**Reason**: observed Node behavior (`caller.json`, recorded through a real HTTP/2 server): grpc-js refuses such a value, so `["4", "é"]` is denied; keeping the bytes would have granted the admin bit.

### DEV-3: Step 5 — result conventions of `repository`
**Spec said**: `RotateRefreshToken` returns `(nil, nil)` and `RedeemAuthCode` `(redeemed bool, err error)` when nothing was claimed; `ErrorText`, `SQLState(err)`, `Constraint(err)` exported.
**Actual**: every method reports "no row" as the sentinel `ErrNotFound`; `IsUniqueViolation`/`IsCheckViolation` are exported instead of the raw SQLSTATE, and the constraint name stays inside `InsertLink`.
**Reason**: one convention for the callers; the handlers need only those two violations and never the constraint name.

### DEV-4: Step 8 — one more fixture file
**Spec said**: Files: `internal/testdata/ledger.go`, `internal/audit/audit_test.go`.
**Actual**: also `internal/testdata/telemetry.go` (`CaptureMetrics`, `CaptureLogs`).
**Reason**: the audit tests, the service tests (Step 10) and the golden replay (Step 11) assert the same counters and log lines; one capture serves the three (C-13).

### DEV-5: Step 9 — where the log-once flag lives
**Spec said**: "ERROR `ValidateToken: JWT secret missing` once per process — a package-level `sync.Once`".
**Actual**: a `sync.Once` field of `Server`. The process builds one `Server`, so the line still appears once per process.
**Reason**: a package variable would leak between tests (each builds its own server) and make the log-once assertion order-dependent.

### DEV-6: Step 10 — an extra test file, and certificates per test
**Spec said**: the keepalive and compression checks sit "in `internal/service`" with no file named; `cmd/server` has a `TestMain` that mints `MTLS_*`.
**Actual**: `internal/service/server_test.go` holds them (plus the refusal of a client certificate from another CA). `cmd/server` mints with `testdata.CA.UseAs` in each test and has no `TestMain`.
**Reason**: the server options belong to `server.go`, and `t.Setenv` restores the environment after each test, which a `TestMain` does not.

### DEV-7: Step 11 — letter (u) added: the Node service never delivered an audit event
**Spec said**: FR-7 "Outbound behavior is unchanged: … best-effort ledger `AppendEvent` audit"; overrides use letters (a)–(t).
**Actual**: FR-12 gains (u). `ledgerAudit.ts:48-57` builds its request without `metadata` and casts it (`req as never`); ts-proto's encoder calls `Object.entries(message.metadata)` and throws, so each event was logged as failed and never sent. The Go service sends it. In the golden files a (u) override holds what the same Node build sent once only that map was filled in; counters get an `absent` list (audit failures only).
**Reason**: AC-17 and `@AC-8 @feature-043` (`services/xstockstrat-identity/acceptance/user-management-ui.feature:62`) require the event, no logic in the Node source asks for the failure, and reproducing it would take code written to fail. Reported as a defect in Step 16. Observed end to end on 2026-12-25 against the Node ledger: one `CreateUser` on each service, only the Go one is in `ledger.events`.

**Reversed before the merge** — DEV-10.

### DEV-8: Step 11 — comparator tests in their own file
**Spec said**: `golden_compare_test.go` holds the comparator and its `TestGoldenCompare*` tests; steps of a transcript bind values with `bind`.
**Actual**: the player and comparator are in `golden_compare_test.go`, their tests in `golden_rules_test.go`. There is no `bind`: a value gets its symbol when it first appears, and an access token one per reply (two logins within a second mint identical bytes).
**Reason**: the replay and the recorder share one player, so both sides are normalized by the same code.

### DEV-9: Step 16 — letter (v) added, then withdrawn: DEBUG records reached Grafana Cloud
**Spec said**: FR-12 lists every difference from the Node service, (a)–(u).
**Actual**: FR-12 gains (v). `internal/telemetry/logbridge.go` hands every level to the OTLP handler; winston exported INFO and above (`logger.ts` `level: process.env.LOG_LEVEL ?? 'info'` at `0db7a791`).
**Reason**: the file is a byte-identical copy shared by the Go services, and the open defect report says to fix all copies together. Identity is added to that report. The golden replay cannot see it: its comparison leaves out the config watcher's lines.
**Withdrawn** (close-out, 2026-12-25): feature 399 (#1735) gave the shared `logbridge.go` an INFO floor. Identity took that file and its test byte-identically (RED without the floor: 3 DEBUG records exported, want 0), so the difference no longer exists.

### DEV-10: close-out — DEV-7 reversed: letter (u) withdrawn, audit events stay undelivered
**Spec said**: Steps 7–10 build an `audit.Client` that sends `AppendEvent`; DEV-7 listed the arriving events as (u).
**Actual**: `internal/audit` has one function that writes the Node service's ERROR line, counts the failure and records the duration. There is no ledger client, no payload and no `LEDGER_ENDPOINT` read; `internal/testdata/ledger.go` is gone. The (u) overrides are removed, so the golden replay compares with the unmodified recording. The variable stays in the compose and `.do` files. FR-12 has 20 items, (a)–(t).
**Reason**: the owner's instruction for the ports is to preserve the logic and report bugs, not fix them. Starting to write admin actions, five event types of them with the target's e-mail address, into an append-only store is a change of behavior the owner has to decide. DEV-7's argument (the durable rule `@AC-8 @feature-043` asks for the event) explains why it is a defect, not who may fix it here.
