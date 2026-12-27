# Implementation Spec: config-go-port

**Status**: `complete`
**Created**: 2026-12-25
**Feature**: `docs/roadmap/features/396-config-go-port/feature.md`
**Total Steps**: 22
**Feature Branch**: `claude/config-go-port-k7m2q9`

`S/` = `services/xstockstrat-config`; `N` = `S/src/grpc/configServiceImpl.ts`; `P/` =
`services/xstockstrat-portfolio`; `L/` = `services/xstockstrat-ledger` as Go code (feature 393, PR
#1718). Line numbers of `S/`, `N`, `P/` and shared files were read on
`Tree: claude/config-go-port-k7m2q9@5d55d66 ≡ origin/claude/config-go-port-k7m2q9` (`origin/main-dev`@0db7a79
is an ancestor); `L/` citations on `claude/friendly-newton-lgk1l3@ccb967f`, since merged (PR #1718) and in this
branch.
`BASE` = `0db7a791` (`git merge-base HEAD origin/main-dev`): the commit whose Node sources are the
reference implementation. `D-n`/`R-n`/`O-n` refer to `debate.md`; "fact n" to recon.md § Node runtime facts.

---

## Execution Summary

The Go service is built bottom-up **beside** the Node sources (Steps 1–14): module and copied shared
packages, `jsvalue`, then the pure decision packages (`value`, `authz`, `secret`, `rules`), `feed`,
`repository`, `service` + `cmd/server`, each `service` step followed by its `test` step. Node stays the
deployed implementation until the cutover, so Steps 1–18 run the Go CI commands locally (§ Common
commands). Step 15 records golden transcripts from Node and replays them on Go; Step 16 moves the
migration-SQL checks to their permanent runner; Step 17 accounts for every Node test case; Step 18
selects the memory limit by measurement. Steps 19+20 are the atomic cutover. Step 21 updates docs and
files reports; Step 22 verifies the running service.

**Consumer surface (C-14): None — internal/platform-only** (product-spec § Consumer Surface(s)). The
gRPC contract is unchanged, so no UI or agent step exists; the UI and agent files touched in Step 20 are
tests that read this service's sources by path. This is a decision, not an omission.

No proto, migration or config-key change (C-05/C-07/C-09 not triggered; the service reads no key).
C-03 is not triggered: the service makes no outbound per-request gRPC call.

### Scenario Coverage (C-15)

| Scenario | Covered by |
|---|---|
| AC-1 | Step 6 (snapshot message), Step 14 (over the wire) |
| AC-2 | Step 4 (parsing), Step 6, Step 14 |
| AC-3 | Step 4 (ordering, number text), Step 6 (vectors), Step 14 (`GetConfig`) |
| AC-4 | Step 14 (real NOTIFY), Step 15 |
| AC-5 | Step 6 (overlay), Step 14 |
| AC-6 | Step 10, Step 14 (counted over real gRPC, tick off) |
| AC-7 | Step 10 |
| AC-8 | Step 10, Step 14 (counted over real gRPC, tick off) |
| AC-9 | Step 10 (state machine), Step 14 (own listener backend terminated) |
| AC-10 | Step 10, Step 14 |
| AC-11 | Step 8 (order table), Step 14 |
| AC-12 | Step 8, Step 14 |
| AC-13 | Step 6 (grant table), Step 14 (mTLS peers) |
| AC-14 | Step 8, Step 14 |
| AC-15 | Step 6 (binding), Step 14 |
| AC-16 | Step 8 (`KeyMeta`), Step 14 |
| AC-17 | Step 6 (both directions), Step 14 (stored sentinel) |
| AC-18 | Step 6 (grant table), Step 14 (mTLS peers) |
| AC-19 | Step 20 |
| AC-20 | Step 2 (DB TLS and mTLS rules), Step 14 (boot order) |
| AC-21 | Step 14, Step 22 (live) |
| AC-22 | Step 14 (policy, subcommand), Step 22 (live: 3-minute ping run, container healthcheck) |
| AC-23 | Step 15 |
| AC-24 | Step 10, Step 14 |
| AC-25 | Step 22 |
| AC-26 | Step 10 |
| AC-27 | Step 8 (prefixed first), Step 14 |

## Common commands

Run from the repo root. `GOWORK=off` is written on every `go` command.

```bash
# BUILD
(cd services/xstockstrat-config && GOWORK=off go build ./... && GOWORK=off go vet ./... && GOWORK=off go vet -tags dbtest ./...)

# LINT — the go-lint job's command
(cd services/xstockstrat-config && GOWORK=off golangci-lint run --modules-download-mode=mod)

# COVERAGE — the go-lint job's command; exits non-zero below 40.0%
(cd services/xstockstrat-config \
  && COVERPKGS=$(GOWORK=off go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') \
  && GOWORK=off go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" \
  && GOWORK=off go tool cover -func=coverage.out | awk '/^total:/ {sub("%","",$3); print "total", $3; ok=($3>=40)} END {exit !ok}')

# DBTEST — needs a migrated TimescaleDB; CI=true turns an unset URL into a failure, never a skip
test -n "$CONFIG_DB_TEST_URL"
(cd services/xstockstrat-config && CI=true GOWORK=off go test -tags dbtest -race -count=1 -p 1 ./internal/repository/... ./internal/service/...)

# NODE — the Node suite stays green while both implementations share the directory (Steps 1-18)
(cd services/xstockstrat-config && pnpm run lint && pnpm run test:coverage)

# GATES
python3 scripts/check-watcher-copies.py && node scripts/check-config-wiring.mjs --final && python3 scripts/check-otel-produced-signals.py
```

**Local database for DBTEST** (Steps 9, 12, 14, 15, 18, 22): a TimescaleDB migrated the way the
`ledger-db-test` CI job does it (`timescale/timescaledb:latest-pg16`, then `scripts/Dockerfile.migrate`
with `DATABASE_URL` and `SEED_USER_ID`), exported as
`CONFIG_DB_TEST_URL=postgres://…?sslmode=disable`. A dbtest run that skipped is not evidence.

**dbtest isolation.** The database is shared by every dbtest package (`-p 1`, no `t.Parallel()`) and holds
the seeded rows. A test writes only rows of a per-run namespace (`t` + 12 hex digits) and deletes them in
`t.Cleanup`. A test that needs a real namespace (bounds, cross-key, `trading_state`, secret grants) saves the
exact rows it changes and restores them in `t.Cleanup`; it never asserts the full key set of a seeded
namespace, because later migrations add keys.

## Step Dependencies

- **Precondition of Step 1** (met 2026-12-25): PR #1718 is merged into `main-dev` and `main-dev` is merged into
  this branch. Steps 1–2 copy files that exist only after that merge. If the identity,
  notify or ingest port merges later, re-merge `main-dev` before Step 19 and re-read every shared-file line
  cited in Steps 19–21: those ports edit the same lists.
- Step 2 covers Step 1, 4 covers 3, 6 covers 5, 8 covers 7, 10 covers 9, 12 covers 11, 14 covers 13. Each
  `service` step passes BUILD + LINT without its `test` step: every symbol first called by a later step is
  exported; an unexported helper gets its caller in the same step.
- Step 5 requires Step 3 (`jsvalue`). Step 7 requires Step 5 (`authz.Caller`, `value.ExtractValueData`).
  Step 9 requires Steps 1, 5. Step 11 requires Steps 1, 5, 9 (it implements `feed.Conn` and `feed.Source`).
  Step 13 requires Steps 1–12.
- Step 9 starts by completing the D-18 observation on the Node service; its result can send D-18 back to the gate.
- Step 15 requires Step 14 and the Node non-test sources unchanged since `BASE`.
- Step 16 is independent of the Go code; it precedes Step 17 because the ledger names the moved files.
- Step 17 requires Steps 2–16. Step 18 requires Step 13 (the binary).
- **Steps 19+20 land together** (§C "deletes a referenced resource → the step that repoints its
  references"): Step 19 deletes `S/src`, which `services/xstockstrat-ui/src/lib/server/dbTlsPlatformGuard.test.ts`
  walks and two agent tests parse; it changes `NODE_SERVICES` (pinned by `scripts/tests/test_bootstrap.py`)
  and `render-assert.jq` (mutation cases in `scripts/tests/test_homelab_release_env.py`). The unit touches
  UI and agent **test** files only — not a consumer-surface change, so it is not split.
- Step 19 requires Step 18 (selected limit pair) and Step 15 (parity shown before the Node sources go).
- Step 21 follows Step 19. Step 22 requires Steps 19–20.
- This PR merges **last** of the Go ports (identity, notify, ingest, config); recorded in context.md.
- Not edited by this feature: `S/migrations/**` (F-01); durable suites (`S/acceptance/*.feature`,
  `docs/sdd/business-rules/platform.feature` — the C-16 CHANGE/EXTEND items are applied by promotion at
  integration); `.do/app.yaml` / `.do/app.dev.yaml` — the config component (`.do/app.yaml:567-608`,
  `.do/app.dev.yaml:565-606`) has no `WAIT_FOR`, `NODE_OPTIONS` or runtime-specific key, so nothing in it
  is language-coupled; `scripts/config-heal/**` (frozen records); dated reports and findings documents.
- Overlaps resolved at merge time, no step: `ci.yml` (297, 298), `produced-signals.tsv` (333),
  `S/migrations/` (330 — the relocated checks read the directory, so its new files are covered).

---

### Step 1 — service: Go module, byte-identical shared copies, telemetry instruments

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/go.mod` — create
- `services/xstockstrat-config/go.sum` — create
- `services/xstockstrat-config/.golangci.yml` — create
- `services/xstockstrat-config/internal/mtls/mtls.go` — create (byte-identical copy)
- `services/xstockstrat-config/internal/dbtls/dbtls.go` — create (byte-identical copy)
- `services/xstockstrat-config/internal/telemetry/shutdown.go` — create (byte-identical copy)
- `services/xstockstrat-config/internal/telemetry/logbridge.go` — create (byte-identical copy)
- `services/xstockstrat-config/internal/telemetry/hostlabel.go` — create (byte-identical copy)
- `services/xstockstrat-config/internal/telemetry/otel.go` — create
- `go.work` — modify
- `go.work.sum` — modify (only if the workspace build changes it)

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability; Platform Lead — service registry consistency, inter-service dependency graph correctness

**Codebase Evidence**:
- `P/go.mod:1-23` — `module github.com/xstockstrat/portfolio`, `go 1.27.0`, pgx v5.9.2, pgxmock v4.9.0, uuid v1.6.0, grpc v1.83.2, otel v1.47.0, otelgrpc v0.52.0, protobuf v1.36.11; the `replace github.com/xstockstrat/contracts => ../../packages/proto` line.
- `L/.golangci.yml` — govet, errcheck, staticcheck, ineffassign, unused, sloglint; gofmt + goimports (`github.com/xstockstrat`); `build-tags: [dbtest]`.
- `L/internal/{mtls/mtls.go,telemetry/shutdown.go,telemetry/logbridge.go,telemetry/hostlabel.go}` are byte-identical to `P/internal/…` (`cmp`, this session). `L/internal/dbtls/dbtls.go` imports no module-internal package, so it copies unchanged.
- `L/internal/telemetry/otel.go:36` `Init`, `:114-119` `serviceName()` returning `"ledger"`, `:183-245` `Counter`/`Gauge`/`Register`, `:279-299` the two ledger instruments (the block to replace).
- `S/src/telemetry.ts:40-49` resource (`SERVICE_NAME ?? 'config'`), `:86-88` `RPC_DURATION_BUCKETS_MS`, `:359-383` the four instruments: gauge `config.listener_up` (0/1, initially 0), gauge `config.last_reload_timestamp` (unit `s`, unix seconds, absent until the first reload), counters `config.listener_reconnects`, `config.watch.terminated{reason}` with reason `client_error` | `server_error`.
- `S/CLAUDE.md` § Observability: no `loop tick ok` for this service.
- `go.work` on `ccb967f` lists `./packages/proto` and the four Go services, sorted.
- No `watchcore.go` and no `client.go` is copied: the service never subscribes to itself and makes no outbound call (D-2), so `scripts/check-watcher-copies.py` needs no entry.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Check the precondition: `test -f services/xstockstrat-ledger/internal/dbtls/dbtls.go`. If absent, stop: PR #1718 is not in the tree.
2. `S/go.mod`: module `github.com/xstockstrat/config`, `go 1.27.0`, the `replace` line, versions from `P/go.mod`. Run `GOWORK=off go mod tidy` inside `S/`. No `connectrpc.com/connect`.
3. Copy `L/.golangci.yml` unchanged. Copy byte-identical: `mtls.go`, `dbtls.go`, `shutdown.go`, `logbridge.go`, `hostlabel.go`.
4. `S/internal/telemetry/otel.go`: copy `L/internal/telemetry/otel.go`, change the `serviceName()` fallback to `"config"`, and replace the two ledger instruments (`:279-299`) with:
   - `SetListenerUp(up bool)` — gauge `config.listener_up`;
   - `SetLastReload(at time.Time)` — gauge `config.last_reload_timestamp`, unit `s`, value `float64(at.UnixMilli())/1000`; the observe function reports `false` until the first call;
   - `RecordListenerReconnect(ctx)` — counter `config.listener_reconnects`;
   - `RecordWatchTerminated(ctx, reason string)` — counter `config.watch.terminated` with attribute `reason`; export the constants `ReasonClientError = "client_error"` and `ReasonServerError = "server_error"`.
5. `go.work`: add `./services/xstockstrat-config` to `use`, keeping it sorted.

**Verification**:
```bash
# BUILD and LINT (§ Common commands), then:
for f in internal/mtls/mtls.go internal/dbtls/dbtls.go internal/telemetry/shutdown.go internal/telemetry/logbridge.go internal/telemetry/hostlabel.go; do
  cmp services/xstockstrat-ledger/$f services/xstockstrat-config/$f || exit 1; done
go build ./services/xstockstrat-config/...     # workspace mode: go.work resolves the new module
# NODE and GATES (§ Common commands) still pass
```

---

### Step 2 — test: mTLS, DB TLS and telemetry suites

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/internal/mtls/mtls_test.go` — create
- `services/xstockstrat-config/internal/dbtls/dbtls_test.go` — create (byte-identical copy)
- `services/xstockstrat-config/internal/dbtls/guard_test.go` — create (byte-identical copy)
- `services/xstockstrat-config/internal/telemetry/otel_test.go` — create
- `services/xstockstrat-config/internal/telemetry/hostlabel_test.go` — create
- `services/xstockstrat-config/internal/telemetry/shutdown_test.go` — create
- `services/xstockstrat-config/internal/telemetry/instruments_test.go` — create
- `services/xstockstrat-config/go.mod`, `services/xstockstrat-config/go.sum` — modify (only if `go mod tidy` changes them)

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability

**Codebase Evidence**:
- `L/internal/mtls/mtls_test.go`, `L/internal/dbtls/{dbtls_test,guard_test}.go`, `L/internal/telemetry/{otel,hostlabel,shutdown,instruments}_test.go` exist on `ccb967f`; the guard walks every non-test `.go` file for `TLSConfig`, `InsecureSkipVerify`, `pgx.Connect(`, `pgxpool.New(` outside `internal/dbtls` (`guard_test.go:11`).
- Node suites they replace: `mtls.test.ts` (5 runtime cases), `dbTls.test.ts` (14), `telemetry.test.ts` (15), `telemetry.export.test.ts` (14), `telemetry.hostProvider.test.ts` (4), `telemetryAllowlist.test.ts` (4), `telemetryInstruments.test.ts` (4).
- `S/src/__tests__/telemetryAllowlist.test.ts:9-40` — the only instrument attribute key is `reason`; forbidden keys include `user_id`, `client_id`, `secret`, `token`.

**TDD**: `red-green required`

**Covers**: `AC-20`

**Instructions**:
1. Port the seven files; replace module path and service name (`ledger` → `config`, port `50057` → `50060`, SAN `xstockstrat-config`). The two `dbtls` files copy unchanged. Replace the assertions on the two ledger instruments with the config ones below.
2. Config-specific assertions, written first (RED against a stub `otel.go`): `serviceName()` is `config` when `SERVICE_NAME` is unset; `SetListenerUp(true/false)` exports 1/0 with no attribute; `config.last_reload_timestamp` exports nothing before the first `SetLastReload`, then unix seconds with unit `s`; `RecordListenerReconnect` adds 1; `RecordWatchTerminated` exports exactly the attribute key `reason` with the two values; no instrument carries a key of the forbidden list; `rpc.server.duration` bounds equal `scripts/testdata/rpc-status-vectors.json`; every accessor is a no-op with `OTEL_ENABLED` unset.
3. AC-20 (rules only; boot order is Step 14): a TLS `DATABASE_URL` with an empty CA fails closed; empty `MTLS_CERT` fails closed.
4. Suites over byte-identical code: record "red N/A — characterization of copied code"; item 2 is the RED capture.
5. C-13: no domain literal is introduced.

**Verification**:
```bash
# BUILD, LINT, COVERAGE (§ Common commands) — total >= 40.0%
for f in dbtls_test.go guard_test.go; do cmp services/xstockstrat-ledger/internal/dbtls/$f services/xstockstrat-config/internal/dbtls/$f || exit 1; done
(cd services/xstockstrat-config && GOWORK=off go test ./internal/mtls/... ./internal/dbtls/... ./internal/telemetry/... -race -count=1 -v | grep -E "^--- (PASS|FAIL)" | sort | uniq -c | sort -rn | head)   # PASS only, > 0
```

---

### Step 3 — service: `jsvalue` (JavaScript number, string and JSON semantics)

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/internal/jsvalue/number.go` — create
- `services/xstockstrat-config/internal/jsvalue/json.go` — create
- `services/xstockstrat-config/internal/jsvalue/order.go` — create
- `services/xstockstrat-config/go.mod`, `services/xstockstrat-config/go.sum` — modify (only if `go mod tidy` changes them)

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability

**Codebase Evidence**:
- Where Node relies on these semantics: `N:1052-1053` (`parseInt(x,10)`, `parseFloat`), `N:831,861,875` (`Number()`), `S/src/grpc/authz.ts:29` (`Number.parseInt` then `& 4`), `N:1085` (`String(scalar)`), `N:1087` (`JSON.stringify(json_val)`), `N:281-285` (`.sort()` = UTF-16 code-unit order; `JSON.stringify` of the hash lines), `N:821` (`JSON.stringify(raw)`), `N:567` (`Object.keys` = property order).
- Measured behavior: facts 2 (prefix parsing), 4 (NaN/Inf → `null`, non-ASCII not escaped), 5 (`1e21` → `1e+21`, `1e-7`; `Number()` accepts `0x2D`, `0b101101`, `1e2`, `45.`, `+45`, NBSP/BOM padding, and `""` → 0), 6 (`ToInt32`: `4294967300` → 4), 8 (U+2028 not escaped, control characters as `\u0001`).
- D-3 lists the functions. FR-13(n): integer-like keys first, then sorted, because a Go map keeps no wire order.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `number.go` — `ParseInt(s string) float64` (radix 10), `ParseFloat(s string) float64`, `Number(s string) float64` (StringToNumber: trims JavaScript white space and line terminators incl. U+00A0 and U+FEFF; `""` → 0; `0x`/`0o`/`0b` without sign; `Infinity` with sign; anything left over → NaN), `ToInt32(f float64) int32`, `FormatNumber(f float64) string` (Number::toString: shortest digits, exponent form at ≥ 1e21 and < 1e-6, `-0` → `0`).
2. `json.go` — `AppendString(dst []byte, s string) []byte` (JSON.stringify of a string; do not use `encoding/json`, which escapes `<`, `>`, `&`, U+2028 and U+2029), `AppendNumber(dst []byte, f float64) []byte` (non-finite → `null`), `StructJSON(*structpb.Struct) string` (keys through `PropertyOrder` over sorted keys; an unset `Value` kind is dropped in objects and `null` in lists).
3. `order.go` — `CompareUTF16(a, b string) int`; `PropertyOrder(keys []string) []string` (canonical array indices 0…2^32−2 ascending, then the given order).
4. Package comment: one line stating that parity is with ECMAScript, proven by Node-generated vectors.

**Verification**:
```bash
# BUILD and LINT (§ Common commands)
grep -n '"encoding/json"' services/xstockstrat-config/internal/jsvalue/*.go    # no output
```

---

### Step 4 — test: `jsvalue` against Node-generated vectors

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/internal/jsvalue/testdata/node-vectors.json` — create
- `services/xstockstrat-config/internal/jsvalue/jsvalue_test.go` — create

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability

**Codebase Evidence**:
- D-3: vectors carry a provenance header (base SHA, Node version); the generator is session tooling and is not committed. `.jscpd.json` ignores `**/testdata/**`.
- Known answers to include: every example of facts 2, 4, 5, 6 and 8.
- design.md § Open Risks: local Node is v22.24; these semantics are ECMAScript-defined and equal in Node 24.

**TDD**: `red-green required`

**Covers**: `AC-2, AC-3`

**Instructions**:
1. Generate `node-vectors.json` with a scratchpad Node script: `{"provenance": {base_sha, node_version, recorded_on, command}, "parseInt": [[input, result]], …}`, one table per function. Encode NaN, ±Infinity and −0 as strings (`"NaN"`, `"Infinity"`, `"-Infinity"`, `"-0"`). Strings that are not valid Unicode are out of scope (FR-13(f)).
2. Besides the listed examples cover: `ParseInt`/`ParseFloat` with every JavaScript white-space character in front, a sign alone, digits past 2^53, `1e400`; `Number` with inner spaces, `0x`, `1_000`, `.`, `+.5e-3`; `ToInt32` at ±2^31, 2^32, 2^53, 1e300, NaN; `FormatNumber` for at least 200 generated doubles spanning exponents −320…308 plus `5`, `0.1`, `1e21`, `1e-7`, `123456789012345680000`; `AppendString` over U+0000–U+001F, `"`, `\`, `/`, `<`, U+007F, U+2028, `é`, an astral character; `CompareUTF16` pairs where code-unit and code-point order differ (U+FF5E vs U+1F600); `PropertyOrder` with `10`, `9`, `01`, `4294967295`, `-1`, `a`.
3. Go table tests read the file and compare results bit for bit (floats by `math.Float64bits`, NaN by `IsNaN`). RED first against stub functions that return zero values.
4. A test asserts that each table is non-empty, so a renamed table cannot pass silently (`fails.md`, 074-fix-config-write-authz).

**Verification**:
```bash
# BUILD, LINT, COVERAGE (§ Common commands) — total >= 40.0%
jq -e '.provenance.base_sha | startswith("0db7a791")' services/xstockstrat-config/internal/jsvalue/testdata/node-vectors.json
(cd services/xstockstrat-config && GOWORK=off go test ./internal/jsvalue/... -race -count=1 -cover)
```

---

### Step 5 — service: `value`, `authz`, `secret`

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/internal/value/row.go` — create
- `services/xstockstrat-config/internal/value/namespace.go` — create
- `services/xstockstrat-config/internal/value/write.go` — create
- `services/xstockstrat-config/internal/authz/authz.go` — create
- `services/xstockstrat-config/internal/authz/caller.go` — create
- `services/xstockstrat-config/internal/secret/secret.go` — create
- `services/xstockstrat-config/go.mod`, `services/xstockstrat-config/go.sum` — modify (only if `go mod tidy` changes them)

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability; Security — secrets encrypted at rest, redacted at every read edge, decryptable only via `GetSecret` gated by the allow-list

**Codebase Evidence**:
- Read side: `N:34` `[redacted]`; `N:82-87` `resolveEnv` (only `ENVIRONMENT_PRODUCTION` → `production`); `N:1025-1042` `buildGlobalSnapshot`; `N:1044-1058` `buildConfigValue`; `N:276,279-288` `updatedAtString` (`toISOString`) and `contentVersion`; `N:536-558` `resolveOverlayValues` (an overlaid secret row sets its `secretUpdatedAts` entry, a non-secret one deletes it); `N:560-572` (`changedKeys = Object.keys(values)`); `N:675-681` `GetConfig` (empty `changedKeys`, type SNAPSHOT); `N:44-76` payload.
- The hash line for global row `k` = int `5` is `["k",{"int_val":5,"is_secret":false},false]` + newline; its SHA-256 starts `63916fb3cd5d4c91`, the recorded vector (recomputed this session; fact 4). Field order inside the value object: the value member, then `is_secret`.
- Write side: `N:1064-1072` `inferValueType`, `N:1078-1089` `extractValueData`.
- Wire: `packages/proto/config/v1/config.proto` `ConfigValue` oneof 1–5, `is_secret` 6; snapshots carry `trading_mode = -1`, no `updated_at` (fact 3). An unserializable `int` (NaN, ±Inf, outside [−2^63, 2^63)) fails the whole message (fact 1, D-4).
- Authz: `S/src/grpc/authz.ts:9-47` (`ADMIN_SCOPE 0x04`, `hasAdminAccessScope`, `boundReadUserId`), `:86-98` `INTERNAL_CALLER_ALLOWLIST` (`trading-reconciliation-poller`, `platform`/`trading_state`, `REDUCE_ONLY`/`HALTED`, SAN `xstockstrat-trading`), `:100-103` `canonical`, `:110-126`, `:143-168` `SECRET_CALLER_ALLOWLIST` (marketdata: `alpaca.api_key`, `alpaca.api_secret`, `fmp.api_key`, `finnhub.api_key`; ingest: prefix `mcp_credential.`; notify: `commsgun.app_key`; ui: `oidc.client_secret`), `:193-208`, `:226-246` `secretDenialReason`, status texts `:49-69,:210-213`.
- Metadata rule: fact 11 (a value that starts or ends with a space is dropped, the rest joined with `, `); admin is `ToInt32(parseInt) & 4` (fact 6).
- Verified peer SANs in Go: `services/xstockstrat-marketdata/internal/service/authz.go:34-44` (`VerifiedChains[0][0].DNSNames`).
- Crypto: `S/src/crypto.ts:7-53`; Go precedent for the layout `services/xstockstrat-trading/internal/repository/account_repo.go:212,234`.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `value/row.go` — `Row{Namespace, Key, ValueType, Data string; Secret bool; Environment string; UpdatedAt time.Time}`; constants `Redacted`, `Staging`, `Production`; `Environment(commonv1.Environment) string` and its inverse; `UpdatedAtText(time.Time) string` (millisecond floor, `toISOString` form).
2. `value/namespace.go` — `Namespace`, immutable after construction:
   - `Build(namespace, environment string, rows []Row) *Namespace`; `(*Namespace) Overlay(rows []Row) *Namespace` (a key that already exists keeps its position; returns the receiver when `rows` is empty); `Empty(namespace, environment)`;
   - a secret row becomes `[redacted]` + `is_secret` in `Build`/`Overlay` and its `Data` is not retained (the redaction choke point);
   - `Version() string` computed once: lines sorted by `jsvalue.CompareUTF16`, floats through `jsvalue.AppendNumber`, then the `["secret_updated_at",k,text]` lines;
   - `Message(updateType) (*configv1.ConfigSnapshot, error)` with `changed_keys` in property order for SNAPSHOT/DELTA, `trading_mode = -1`; `ErrUnserializable` when an `int` cannot be an int64. The `values` map is built once and shared between messages. `Current() (*configv1.ConfigSnapshot, error)` is the `GetConfig` form (type SNAPSHOT, empty `changed_keys`).
3. `value/write.go` — `InferType(*configv1.ConfigValue) string`; `Text(*configv1.ConfigValue) string` (`String(x)` through `jsvalue.FormatNumber`; `json_val` through `jsvalue.StructJSON`; nil → `""`); `IntInRange(*configv1.ConfigValue) bool` (|int_val| ≤ 2^53−1, D-5).
4. `authz/caller.go` — `Caller{Scope, UserID, Internal, TraceID string; SANs []string}`; `FromContext(ctx) Caller` applies the metadata rule to each header and reads the verified leaf's DNS SANs.
5. `authz/authz.go` — `(Caller) Admin() bool`; `BoundReadUserID(c, bodyUserID)`; `InternalWriteGranted(c, namespace, key, target)`; `SecretGranted(c, namespace, key)`; `SecretDenialReason(c, namespace, key) string` (`""` when granted); `Relative(namespace, key)` (= `canonical`). The two allow-lists are package variables with the exact rows above.
6. `secret/secret.go` — `LoadKey() ([]byte, error)` reads `CONFIG_SECRETS_ENCRYPTION_KEY` on every call; hex decoding stops at the first invalid pair as Node's `Buffer.from(hex,'hex')` does; not 32 bytes → the Node error texts (`crypto.ts:17,25`). `Encrypt(key, plaintext) ([]byte, error)` draws a random nonce and calls `Seal(key, nonce, plaintext)`; `Decrypt(key, blob) (string, error)` with `ciphertext too short` below 28 bytes. No error or log carries a plaintext or key.

**Verification**:
```bash
# BUILD and LINT (§ Common commands), then:
node scripts/check-config-wiring.mjs --final      # exit 0: nothing here reads as a config reader
grep -rnE "slog\.|log\." services/xstockstrat-config/internal/{value,secret} --include=*.go | grep -v _test.go   # no output
```

---

### Step 6 — test: snapshots, version vectors, grants, secret interop

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/internal/value/value_test.go` — create
- `services/xstockstrat-config/internal/value/testdata/version-vectors.json` — create
- `services/xstockstrat-config/internal/authz/authz_test.go` — create
- `services/xstockstrat-config/internal/secret/secret_test.go` — create
- `services/xstockstrat-config/internal/secret/testdata/node-blobs.json` — create
- `services/xstockstrat-config/internal/testdata/rows.go` — create

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability; Security — secrets encrypted at rest, redacted at every read edge

**Codebase Evidence**:
- Node suites ported here (runtime cases): `contentVersion.test.ts` (hash cases), `configValueRoundtrip.test.ts` (6), `crypto.test.ts` (8), `internalCallerAuthz.test.ts` (12), `secretCallerAuthz.test.ts` (17), pure cases of `readUserBinding.test.ts` (6 of 14) and `setConfigAuthz.test.ts` (5 of 24), `peerSanSpike.test.ts` (2).
- `.gitleaks.toml` allow-lists exactly the test key `00112233445566778899aabbccddeeff` repeated twice; any other 32-byte hex literal in a test fails `secret-scan`.
- Go fixture home: `internal/testdata/` (C-13; `docs/patterns/test-data-inventory.md`).

**TDD**: `red-green required`

**Covers**: `AC-1, AC-2, AC-3, AC-5, AC-13, AC-15, AC-17, AC-18`

**Instructions**:
1. `version-vectors.json` — generated by running the Node service's own functions at `BASE` over row sets, with provenance. Rows include: every single-row vector of fact 4; keys whose UTF-16 and code-point order differ; integer-like keys (`10`, `9`); float `1e21`, `0.1`, NaN, Infinity; `int` prefix cases; a secret row at `2026-01-02T03:04:05.678Z`; a sub-millisecond timestamp; per-user overlays that replace a secret with a non-secret row and the reverse; an empty namespace. Each vector stores rows, overlay rows, `version` and `changed_keys`.
2. `value_test.go` — AC-3: every vector's version and key order. AC-1, AC-2, AC-5: message content for the scenario rows incl. set zero members and `changed_keys` empty for `Current()`. D-4: an unserializable `int` fails `Message` and `Current` but not `Version`; 2^53 < v < 2^63 serializes. Immutability: `Overlay` never changes its receiver (compare version and message before/after; run under `-race` with concurrent readers). A secret row's `Data` never appears in `fmt.Sprintf("%+v", ns)`. `Text`/`InferType` over fact 5's table; `IntInRange` at ±2^53 and ±(2^53−1).
3. `authz_test.go` — header rule over real `metadata.MD` (fact 11's table); admin over fact 6's table; AC-15 binding table; AC-13 grant table (ACTIVE denied, other SAN denied, prefixed key denied, no TLS info denied); AC-18 grant table with every reason value and the parity property "a reason exists iff the gate denies" over all combinations; a peer context built from a real mTLS handshake exposes exactly the leaf's DNS SANs. Pin both allow-lists as literal tables so an added grant needs a test edit.
4. `secret_test.go` — AC-17: `node-blobs.json` holds blobs produced by Node's `encryptSecret` for plaintexts `""`, `s3cr3t-ü` and a 4 KiB string, each with its nonce. Go decrypts each; `Seal(key, nonce, plaintext)` reproduces each byte for byte, which proves Node's decryptor accepts Go blobs. Also: tampered byte, wrong key, short blob; `LoadKey` unset, short, 64 hex digits + trailing garbage accepted, invalid pair inside rejected.
5. `internal/testdata/rows.go` — builders for the `acme` rows of AC-1/AC-2/AC-5 (`Row(key, type, data, overrides…)`), consumed here and by Steps 10, 12 and 14. No other domain literal is declared twice.

**Verification**:
```bash
# BUILD, LINT, COVERAGE (§ Common commands) — total >= 40.0%
(cd services/xstockstrat-config && GOWORK=off go test ./internal/value/... ./internal/authz/... ./internal/secret/... -race -count=1 -cover)
for f in value/testdata/version-vectors.json secret/testdata/node-blobs.json; do jq -e '.provenance.base_sha | startswith("0db7a791")' services/xstockstrat-config/internal/$f || exit 1; done
```

---

### Step 7 — service: `rules` (bounds, cross-key ordering, write decision, key metadata)

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/internal/rules/registry.go` — create
- `services/xstockstrat-config/internal/rules/crosskey.go` — create
- `services/xstockstrat-config/internal/rules/decision.go` — create
- `services/xstockstrat-config/internal/rules/keymeta.go` — create

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability; Security — `is_secret` row-authoritative on write, auth scope

**Codebase Evidence**:
- `N:115-199` `SCALAR_BOUNDS_REGISTRY`: **46** keys (parsed this session; recon.md:23 says 60 — the source wins). Every bound is exact in float32 (checked with `Math.fround`). `N:201-203` lookup by `${namespace}.${key}`.
- `N:209-257` `CROSS_KEY_ORDERING` (2 rules), sibling derivation and the two message forms; `N:843` global writes only; `N:859-872` non-finite or absent siblings skipped with a WARN.
- Order of checks in `setConfig`: `N:741-745` prefixed → `N:752-802` scope gate → `N:808-812` author → `N:815-825` `trading_state` → `N:829-839` bounds → `N:844-883` cross-key → `N:887-921` existence → `N:925-947` secret flag and encryption. Texts: `N:265`, `authz.ts:49-69`, `N:821`, `N:835`, `N:242-252`, `N:918`, `N:940`.
- `int_val` beyond ±(2^53−1) is refused before all of them: INTERNAL `Error deserializing request` (D-5).
- Denial log fields: `N:764-787`, `N:793-799`; `N:291-294` 64-character truncation (UTF-16 units).
- D-16: row form `"agent.extract.call_budget_seconds": {Min: 5, Max: 35},` one per line. gofmt aligns the values of adjacent rows, so the space after the colon varies; readers must match `:\s*\{Min:`.
- `N:976-1017` `ListKeys` mapping; `ValidationRule` bounds are `float` in the proto.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `registry.go` — `Bounds{Min, Max float64}`; `ScalarBounds` map with the 46 rows, copied with the comments that state a constraint (each cap 2 lines); `BoundsFor(namespace, key) (Bounds, bool)`.
2. `crosskey.go` — the two rules; `Siblings(fqn) []string` in Node's order; `OrderingViolation(fqn string, value float64, stored map[string]float64) string` with Node's texts, numbers through `jsvalue.FormatNumber`.
3. `decision.go` — `Decision` built from the request and `authz.Caller` by `NewDecision(req, caller)`:
   - `Admit() *Refusal` — integer range, prefixed key, scope gate (internal-caller authority computed from the raw string member, global writes only), author, `trading_state`, scalar bounds; no I/O;
   - `Siblings() []string` (empty for a per-user write or an unruled key) and `Order(stored []SiblingRow) (*Refusal, skipped []string)`;
   - `Resolve(exact, global *StoredFlag) (secret bool, refusal *Refusal)` — existence gate, then exact row's flag, else global row's, else the request's;
   - accessors for the write: `Environment`, `UserID`, `Author`, `CallerIdentity` (only when the internal grant authorized the write), `ValueType`, `Text`.
   `Refusal{Code codes.Code; Message string; Log *Denial}`; `Denial` holds level, message and fields exactly as Node logs them (only the `trading_state` target value is ever included).
4. `PrefixedKey(namespace, key string) string` (the refusal text or `""`; both must be non-empty) and `AdmitSecret(req, caller) *Refusal` — prefixed key first, then the allow-list with the denial fields of `N:698-704`.
5. `keymeta.go` — `KeyMeta(namespace string, row KeyRow) *configv1.ConfigKeyMeta` (redaction, `trading_mode = -1`, `updated_at` floored to the millisecond, `FLOAT_SCALAR` validation).
6. `ChangePayload(namespace, key, environment, userID string) string` — the NOTIFY body with Node's member order and `user_id: null` for global (`N:965`), through `jsvalue.AppendString`.

**Verification**:
```bash
# BUILD and LINT (§ Common commands), then:
grep -cE '^\s+"[a-z]+\.[a-z_.]+":\s*\{Min: [0-9.]+, Max: [0-9.]+\},$' services/xstockstrat-config/internal/rules/registry.go   # 46
node scripts/check-config-wiring.mjs --final      # exit 0
```

---

### Step 8 — test: bounds parity, check order, cross-key texts, key metadata

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/internal/rules/rules_test.go` — create
- `services/xstockstrat-config/internal/rules/order_test.go` — create
- `services/xstockstrat-config/internal/rules/testdata/node-registry.json` — create

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability; Security — auth scope correct, `is_secret` row-authoritative on write

**Codebase Evidence**:
- Node suites ported here: `setConfigScalarBounds.test.ts` (89 runtime cases; `:418-436` reads `_RPC_TIMEOUT_S` from `services/xstockstrat-agent/app/client.py` and `_POLICY_READ_TIMEOUT_S` from `app/tools.py`), pure parts of `setConfigSpelling.test.ts` (19), `setConfigAuthz.test.ts`, `tradingStateValidation.test.ts` (6).
- D-22: the order is pinned by a table in which request *i* violates checks *i…last*.

**TDD**: `red-green required`

**Covers**: `AC-11, AC-12, AC-14, AC-16, AC-27`

**Instructions**:
1. `node-registry.json` — the 46 bounds and the 2 cross-key rules exported from the Node source at `BASE`, with provenance. One test compares the Go registry with it in both directions; another asserts each bound survives `float64(float32(x)) == x`.
2. `order_test.go` — AC-11: the overlapping-violation table over `Admit`, then `Order`, then `Resolve`; each row expects check *i*'s code and full text, including the five texts of the scenario.
3. `rules_test.go` — every key at both bounds, just outside both, and with an `int_val`, `string_val`, bool and JSON value (`Number()` table of fact 5, raw text in the message); AC-12 for admin, non-admin and header-less callers; AC-14 ordering texts in both directions, one and two violating siblings, equal values rejected, absent/non-numeric sibling skipped and reported, `""` read as 0; per-user writes have no siblings; `trading_state` texts through `JSON.stringify`; existence gate and secret-flag precedence (exact, global, request); `CallerIdentity` empty when an admin sends the internal header; denial fields and 64-unit truncation; AC-27 prefixed key refused before the allow-list; AC-16 `KeyMeta` for a secret row and for `marketdata`/`quotes.batch_timeout_ms` (500, 5000).
4. The ported agent-budget case reads the two Python constants and asserts `auth + policy read + 44 <= 57`.
5. The registry rows also match the regex the agent tests will use in Step 20 (one test holds that regex, so a reformatting that would break the agent suite fails here first).

**Verification**:
```bash
# BUILD, LINT, COVERAGE (§ Common commands) — total >= 40.0%
(cd services/xstockstrat-config && GOWORK=off go test ./internal/rules/... -race -count=1 -cover)
jq -e '(.bounds | length) == 46 and (.cross_key | length) == 2' services/xstockstrat-config/internal/rules/testdata/node-registry.json
```

---

### Step 9 — service: `feed` (ordered queue, subscribers, liveness, listener lifecycle)

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/internal/feed/feed.go` — create
- `services/xstockstrat-config/internal/feed/queue.go` — create
- `services/xstockstrat-config/internal/feed/subscriber.go` — create
- `services/xstockstrat-config/internal/feed/listener.go` — create
- `services/xstockstrat-config/internal/feed/notification.go` — create
- `docs/roadmap/features/396-config-go-port/context.md` — modify (result of instruction 1)

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability

**Codebase Evidence**:
- Constants `N:269-274`: backoff 1000→30000 ms, tick 10000, heartbeat deadline 30000, chain stall 30000, backstop 300000.
- `N:323-335` `serial` and the stall latch; `N:338-375` tick and re-send; `N:377-395` backstop (pairs frozen after the reload; a pair is broadcast when it has a per-user subscriber or its global version changed); `N:397-407` `writeTo`; `N:409-466` listener lifecycle; `N:468-477` resync; `N:479-499` notifications (`environment ?? 'staging'`, empty payload ignored, namespace must be a non-empty string); `N:501-530` reloads (`reloadAll` merges, `reloadNamespace` replaces); `N:575-593` broadcast and its log line; `N:596-611` `endSubscriber`; `N:617-660` `watchConfig`.
- I/O awaits, the only points where Node yields: `N:503,522,545` and the listener path (D-20).
- Design rules: D-6, D-7, D-8, D-9, D-10, D-18, D-19, D-20, D-21. Rejected: R-1…R-4, R-7, R-8.
- pgx v5.9.2 `conn.go:415-431` — `WaitForNotification` returns an already buffered notification before it waits, so draining after LISTEN is a wait with an expired deadline.
- Pattern for a listener behind an interface with a scripted fake and per-subscriber FIFO (`wake chan`, mutex, slice): `L/internal/notifier/notifier.go:33-101`.
- Go matches JSON object members case-insensitively when decoding into a struct; `JSON.parse` does not — decode the notification into `map[string]any`.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. **D-18 is already confirmed on the Node service** (context.md § D-18 on the Node service, 2026-12-25): the loss
   is logged once, boot completes, no reconnect follows. Two consequences were not observed there; before coding,
   repeat that run and record both in the same section: a `SetConfig` after boot reaches no open subscriber, and the
   300 s backstop delivers it. If Node behaves differently, stop and return D-18 to the gate.
2. `feed.go` — interfaces consumed here: `Source{Globals(ctx) ([]value.Row, error); Namespace(ctx, ns, env string) ([]value.Row, error); User(ctx, ns, env, userID string) ([]value.Row, error)}`; `Conn{Listen(ctx, channel string) error; Wait(ctx, until time.Time) (*Notification, bool, error); Notify(ctx, channel, payload string) error; Close()}`; `Acquire func(ctx) (Conn, error)`. `New(source, acquire, Options) *Feed`; `Start(ctx) error`; `Stop()`; `Resolve(ctx, ns, env, userID) (*value.Namespace, error)` (for `GetConfig`); `Watch(ctx, Request, send func(*configv1.ConfigSnapshot) error) error`. `Options{DisableTick bool}` is a test seam for the counted dbtests (D-23); `cmd/server` passes the zero value. The package imports no pgx.
3. One mutex `mu` stands in for Node's event loop (D-20): held where Node is synchronous, released exactly at the I/O awaits above. Every critical section is a closure with a deferred unlock. Never held across a `Source`, `Conn` or `send` call. Logs and metrics are emitted after unlock. State this rule in the package comment.
4. `queue.go` — one worker drains an unbounded FIFO of jobs (notification, resync/boot reload, backstop) with `queued`, `headStartedAt`, `stalled`; the latch clears only when `queued` returns to 0. Each job runs under `recover` and logs the Node message (`config_changed handling failed`, `config backstop reload failed`) with the bookkeeping kept correct.
5. `subscriber.go` — identity is the pointer (FR-13(l)); fields `pending`, `missed`, `lastVersion`, `last`, unbounded `out`, `wake`; the handler goroutine is the only sender.
   - `Watch`: a global subscriber registers, resolves and appends its SNAPSHOT in one critical section; a per-user one registers pending, reads unlocked, appends, then loops on `missed` (D-7) before it drains `out`.
   - `lastVersion`/`last` are set at append time. A broadcast re-checks registration after each per-user read.
   - Backpressure (D-9): on from 16 queued messages behind an unfinished send until the queue is empty and no send is in flight; it pauses only the 10 s re-send.
   - Endings (D-8): client gone — the request context is done **or any `send` call returns an error** — → INFO `Subscriber disconnected`, no metric, that error returned; server failure → deregister once, discard `out`, ERROR `WatchConfig subscriber terminated` (`subId, clientId, traceId, error`), count `server_error`, WARN `WatchConfig subscriber error`, count `client_error`, return `*EndError{Cause}`; unserializable at send → `value.ErrUnserializable`, INFO `Subscriber disconnected`, no metric.
6. `listener.go` — the state machine of D-21 on one goroutine: acquire → session current and `lastBeatAt = now` → LISTEN `config_changed`, `config_heartbeat` (15 s each) → drain buffered notifications → enqueue the reload/resync job → serve: wait until the next 10 s beat, send `config_heartbeat` with `<instance uuid>:<seq>` on the same connection; `expired` comes from the goroutine's own deadline, never from the error text. Drop acts only on the current session. Backoff 1 s→30 s, no jitter, reset after a successful resync. The tick goroutine runs deadline check, stall latch and re-send in one critical section under `recover` (`config liveness tick failed`); a beat unanswered after 15 s logs `config heartbeat send failed`.
7. `Start` failure modes (D-18): acquire, LISTEN or boot reload failing → error; loss of only the listener during the boot reload → `Start` succeeds and the feed stays without a listener. Message texts and field names are Node's (FR-13(b)).
8. `notification.go` — `decodeNotification(payload string) (namespace, environment string, ok bool)`: `null`/absent environment → `staging`; any other string is used as is; a non-string environment takes its JavaScript string form.

**Verification**:
```bash
# BUILD and LINT (§ Common commands), then:
grep -rn "jackc/pgx" services/xstockstrat-config/internal/feed/          # no output
grep -rnE "\.Unlock\(\)" services/xstockstrat-config/internal/feed/ --include=*.go | grep -v _test.go | grep -v defer   # no output: every unlock is deferred
sed -n '/^## D-18 on the Node service/,/^## /p' docs/roadmap/features/396-config-go-port/context.md | grep -c "backstop delivered"   # >= 1: the second observation is recorded
```

---

### Step 10 — test: `feed` with fakes under `testing/synctest`

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/internal/feed/fakes_test.go` — create
- `services/xstockstrat-config/internal/feed/watch_test.go` — create
- `services/xstockstrat-config/internal/feed/listener_test.go` — create
- `services/xstockstrat-config/internal/feed/queue_test.go` — create
- `services/xstockstrat-config/internal/feed/notification_test.go` — create

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability

**Codebase Evidence**:
- Node suites ported here: `configServiceImpl.test.ts` (the listener, stream and notification cases of its 29), `changeFeedLiveness.test.ts` (3), `configListenerTelemetry.test.ts` (2), `contentVersion.test.ts` (3).
- `testing/synctest` in Go 1.27: fake clock per bubble, no network, no goroutine leaks (`go doc testing/synctest`). D-23: timed tests use it with channel-blocking fakes. design.md § Open Risks: its use under this repo's `-race`/lint settings is unproven — this is the first use.

**TDD**: `red-green required`

**Covers**: `AC-6, AC-7, AC-8, AC-9, AC-10, AC-24, AC-26`

**Instructions**:
1. `fakes_test.go` — a scripted `Source` whose reads block on channels, a scripted `Conn`/`Acquire` (notifications, losses, silent peer, slow `Notify`), a recording `send`, a log capture. First write one trivial bubble test and run it under `-race` and the linter; if `synctest` cannot be used, log a deviation and inject a clock instead.
2. `watch_test.go` — AC-6: a change broadcast during an in-flight per-user read gives SNAPSHOT + exactly one DELTA, and two changes during it still give one; AC-7: at 10 s a DELTA with the same version and values; AC-8: unchanged version → nothing sent; AC-24: a failed snapshot read returns `*EndError` with the cause, two same-scope subscribers in one instant both get a SNAPSHOT; endings table of D-8 with exact log order and metric counts (`server_error` 1 and `client_error` 1 on a server failure, none on a disconnect, none when `send` fails while the context is still live); ends once on two failures; a row turned unserializable delivers earlier queued messages first; a subscriber cancelled during catch-up gets nothing more; a reader that never returns from `send` does not delay the queue or another subscriber; backpressure on at 16, off only when drained, broadcasts still queued; resync always delivers; a per-user subscriber on a pair with an unchanged global version is still re-read by the backstop.
3. `listener_test.go` — AC-9: loss → reconnect after 1 s, unconditional resync with the same version, reconnect counter +1; backoff sequence 1, 2, 4, 8, 16, 30, 30 s and its reset; LISTEN order before the reload; notifications buffered during LISTEN run before the resync, those during the resync after it; AC-10: malformed JSON, a payload without namespace, a foreign heartbeat change nothing, and 30 s without an own beat logs `config LISTEN connection lost` with `change feed heartbeat missed`; an own beat keeps the session; a dropped session's late events are ignored; `listener_up` stays 0 when the client is lost mid-resync; the four `Start` failure modes of D-18.
4. `queue_test.go` — AC-26: a head running > 30 s logs `config serial chain stalled` once and stops re-sends until the queue is empty, not merely until the head finishes; a panic in a job or in the tick is logged, leaves `mu` unlocked and the next job runs; `reloadAll` keeps an emptied namespace's snapshot, `reloadNamespace` replaces it; backstop at 300 s.
5. `notification_test.go` — the decode table, incl. `{"Namespace":"x"}` ignored (case-sensitive), `null`, `[]`, `5`, `""`, a numeric environment.
6. RED: run the suite against a naive feed (broadcast ignores `pending`; no `skipUnchanged`; latch cleared per job) and record which tests fail in context.md.

**Verification**:
```bash
# BUILD, LINT, COVERAGE (§ Common commands) — total >= 40.0%
(cd services/xstockstrat-config && GOWORK=off go test ./internal/feed/... -race -count=20 -cover)     # no flake across 20 runs
grep -rn "time.Sleep" services/xstockstrat-config/internal/feed/*_test.go | grep -v synctest          # sleeps only inside bubbles (inspect any hit)
```

---

### Step 11 — service: `repository` (pool, queries, pool-held listener connection)

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/internal/repository/pool.go` — create
- `services/xstockstrat-config/internal/repository/config.go` — create
- `services/xstockstrat-config/internal/repository/listenconn.go` — create
- `services/xstockstrat-config/internal/repository/errors.go` — create
- `services/xstockstrat-config/go.mod`, `services/xstockstrat-config/go.sum` — modify (only if `go mod tidy` changes them)

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability

**Codebase Evidence**:
- SQL to reproduce verbatim: `N:504-506` (globals), `N:523-525` (namespace), `N:546-548` (user rows), `N:712-713` (secret blob), `N:849-850` (siblings), `N:892-893` and `N:900-901` (existence), `N:951-961` (upsert), `N:964` (`pg_notify`), `N:982-986` (`DISTINCT ON`). None has an `ORDER BY` except the last; row order feeds `changed_keys`, so do not add one.
- Pool options `S/src/index.ts:29-39`; design § Database, D-11, D-19: `MaxConns` = `DB_POOL_MAX` (default 2), `statement_timeout=15000`, TCP keepalive 10 s, `MaxConnIdleTime` 10 s, `PingTimeout` 15 s, `HealthCheckPeriod` 10 s; pgxpool's default `ConnectTimeout` of 2 minutes kept (`pgxpool/pool.go:279-280`, FR-13(s)).
- `L/internal/repository/pool.go:16-22` (`NewPool`, `DB_POOL_MAX` parsing); `L/internal/repository/listenconn.go:28-50` (listener connection). The ledger opens a dedicated connection; here it is **acquired from the pool and held** (D-10, R-1).
- `N:971` SQLSTATE 23514/23505 → INVALID_ARGUMENT.
- `config.config_values` constraints on the local database (`\d`, this session): unique index `(namespace, key, environment, COALESCE(user_id, ''))`, CHECKs on environment, relative key and value type.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `pool.go` — `NewPool(ctx, cfg *pgxpool.Config) (*pgxpool.Pool, error)` with the settings above; `cfg` comes only from `dbtls.PoolConfig`. `DB_POOL_MAX` applies only as a plain positive integer, else 2 (FR-13(i)). `statement_timeout` is a startup parameter.
2. `config.go` — `Repo` over a small querier interface (pgxmock seam). Methods: `Globals`, `Namespace`, `User` (= `feed.Source`), `Siblings`, `ExactFlag`, `GlobalFlag`, `Upsert`, `NotifyChanged`, `SecretBlob`, `Keys`. Every call runs under `context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)` for execution; the wait for a pool connection is outside that limit, as in Node. `Upsert` and `NotifyChanged` are two autocommit statements, never one transaction. Name no method `Get(String|Int|Float|Bool)` and no identifier `values[`: `scripts/check-config-wiring.mjs` reads them as config readers.
3. `listenconn.go` — `AcquireListener(pool) feed.Acquire`: `pool.Acquire`, then the `feed.Conn` methods on that connection; `Wait` uses its own deadline and reports `expired` from it; `Close` closes the pgx connection **before** `Release`, so the pool discards it.
4. `errors.go` — `Text(err) string` (`PgError.Message`, else `err.Error()`) and `CallerError(err) bool` (23514, 23505).

**Verification**:
```bash
# BUILD and LINT (§ Common commands), then:
node scripts/check-config-wiring.mjs --final                                     # exit 0
grep -rnE "Begin\(|BeginTx" services/xstockstrat-config/internal/repository/     # no output
(cd services/xstockstrat-config && GOWORK=off go test ./internal/dbtls/ -run TestGuard -count=1)   # the DB-config guard still passes
```

---

### Step 12 — test: `repository` unit and real-Postgres suites

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/internal/repository/pool_test.go` — create
- `services/xstockstrat-config/internal/repository/config_test.go` — create
- `services/xstockstrat-config/internal/repository/dbtest_helpers_test.go` — create
- `services/xstockstrat-config/internal/repository/config_dbtest_test.go` — create
- `services/xstockstrat-config/internal/repository/listenconn_dbtest_test.go` — create
- `services/xstockstrat-config/go.mod`, `services/xstockstrat-config/go.sum` — modify (only if `go mod tidy` changes them)

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability

**Codebase Evidence**:
- `L/internal/repository/dbtest_helpers_test.go:21-60` — `testURL` (Fatal under `CI=true`), `testPool`, bounded `pool.Close`.
- `S/src/__tests__/changeFeedLiveness.test.ts:188-189` pins `query_timeout` and `statement_timeout` 15000 and the default max of 2.
- D-10's measurement (3000 ordered 6 KiB notifications, ~450 timed-out waits, ~90 same-connection NOTIFYs) was session tooling; the committed test repeats a smaller form. D-19: a proxy that stops forwarding must not hang a reload beyond 20 s.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `pool_test.go` — `DB_POOL_MAX` unset, `""`, `0`, `-1`, `abc`, `3abc`, `3.9` → 2; `5` → 5; the seven settings of Step 11.1.
2. `config_test.go` (pgxmock) — SQL text and bind list of every statement; nil vs `""` user id; `Upsert` binds the blob as `[]byte` or NULL and the text columns as strings; `Upsert` and `NotifyChanged` issue no `BEGIN`; a cancelled caller context does not cancel the statement.
3. `dbtest_helpers_test.go` — after the ledger helper, env `CONFIG_DB_TEST_URL`, unique `application_name` per pool, per-run namespace with cleanup, save/restore helper (§ dbtest isolation).
4. `config_dbtest_test.go` — `DISTINCT ON` (the per-user row wins; `user_id ""` returns only globals); a repeated `Upsert` leaves `value_type` unchanged and writes the audit row; 23514 (prefixed key inserted directly) and 23505 satisfy `CallerError`; a NUL in a parameter returns SQLSTATE 22021 with the server's primary message; the NOTIFY body arrives byte-equal to `rules.ChangePayload`; exact-scope reads never cross scopes; a statement over 15 s ends.
5. `listenconn_dbtest_test.go` — 200 ordered notifications across at least 20 expired waits and 10 same-connection NOTIFYs, connection still open; a terminated backend surfaces as an error, not `expired`; after `Close` the pool can open a new listener and the total never exceeds `MaxConns`; with `DB_POOL_MAX=1` a query blocks while the listener is held; through a TCP proxy that stops forwarding, a reload fails or recovers within 20 s.

**Verification**:
```bash
# BUILD, LINT, COVERAGE and DBTEST (§ Common commands; DBTEST with ./internal/repository/... only until Step 14)
(cd services/xstockstrat-config && CI=true GOWORK=off go test -tags dbtest -race -count=1 -p 1 -v ./internal/repository/... | grep -E "^--- (PASS|FAIL|SKIP)" | cut -d' ' -f2 | sort | uniq -c)   # PASS only
grep -rn "t.Parallel()" services/xstockstrat-config/internal/repository/    # no output
```

---

### Step 13 — service: gRPC `service` and `cmd/server`

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/internal/service/config.go` — create
- `services/xstockstrat-config/internal/service/write.go` — create
- `services/xstockstrat-config/internal/service/status.go` — create
- `services/xstockstrat-config/cmd/server/main.go` — create
- `services/xstockstrat-config/go.mod`, `services/xstockstrat-config/go.sum` — modify (only if `go mod tidy` changes them)

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability; Security — plaintext only via `GetSecret`, no secret value logged

**Codebase Evidence**:
- `N:662-682` `getConfig`; `N:689-738` `getSecret` (texts, logs `GetSecret served`, `GetSecret decrypt failed`, `GetSecret DB error`); `N:740-974` `setConfig` (I/O order: siblings, exact, global for per-user, upsert, notify; response `version` = epoch ms, `updated_at` = now); `N:976-1022` `listKeys`.
- `S/src/index.ts:15-78` boot order, log texts, shutdown.
- `L/cmd/server/main.go:31-168` — keepalive values, `run(ctx) error`, `newServer`, `healthcheck`, `poolCloseWait`, `telemetry.StopServer(…, 2s, 3s)`.
- D-13 boot order: telemetry → DB TLS rules → master key → pool + `SELECT 1` → `feed.Start` → mTLS → bind → health SERVING.
- `LOG_LEVEL` (`S/src/services/logger.ts:35`) is read by Node and set by no deployment file (`git grep LOG_LEVEL` over compose, `deploy/`, `.do/`, `.env.example`, `.env.local`: no hit) — see Deviation Log SPEC-2.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `config.go` — `Server` embedding `UnimplementedConfigServiceServer`, built by `New(feed Feed, repo Repo, now func() time.Time)` over small interfaces. `WatchConfig` → `feed.Watch` on the handler goroutine after INFO `New WatchConfig subscriber`; `GetConfig` → bound user id, `feed.Resolve`, `Current()`; `ListKeys` → bound user id, `repo.Keys`, `rules.KeyMeta`; `GetSecret` → `rules.AdmitSecret`, `repo.SecretBlob`, empty blob → `found=false`, `secret.LoadKey` + `Decrypt`, failure → INTERNAL `secret decrypt failed`.
2. `write.go` — `SetConfig` as straight-line orchestration of `rules.Decision`: `Admit` → siblings read + `Order` (only when `Siblings()` is non-empty) → `ExactFlag` → `GlobalFlag` (per-user only) → `Resolve` → encrypt (value data becomes `[redacted]`) → `Upsert` → `NotifyChanged` → response. No decision logic in this file: `service` is outside the coverage gate.
3. `status.go` — error mapping: `*feed.EndError` → INTERNAL `Internal error: <text>`; `value.ErrUnserializable` → INTERNAL `Error serializing response`; repository errors → INTERNAL with `repository.Text`, or INVALID_ARGUMENT when `CallerError` on the upsert/notify path; a key-load or encryption failure on a write → INTERNAL `secret encryption failed: <cause>` (`N:940`); context errors pass through.
   Error logs keep Node's text and fields: `getConfig failed` (`N:671`), `setConfig cross-key sibling read failed` (`N:855`), `setConfig cross-key sibling absent or non-numeric — ordering check skipped` (WARN per skipped sibling, `N:867`), `setConfig existence gate failed` (`N:907`), and the three `GetSecret` lines.
4. `cmd/server/main.go` — `main` (healthcheck subcommand first), `run(ctx) error` in D-13's order with Node's log texts, `newServer` with the ledger's keepalive variables and no `MaxConnectionIdle`, health service registered NOT_SERVING and set SERVING only after `feed.Start` and the bind; `GRPC_PORT` default `50060`; no reflection, no interceptor. Shutdown: `Shutting down config service...`, health down, `StopServer(2s, 3s)`, then `feed.Stop`, then the pool with a 1 s bound.
5. Header propagation: no outbound per-request gRPC call exists, so no propagation interceptor (PLAT-4).

**Verification**:
```bash
# BUILD and LINT (§ Common commands), then:
node scripts/check-config-wiring.mjs --final      # exit 0
grep -rn "reflection\|MaxConnectionIdle" services/xstockstrat-config/cmd services/xstockstrat-config/internal     # no output
grep -rn "grpc.NewClient\|grpc.Dial" --include="*.go" services/xstockstrat-config | grep -v "_test.go" | grep -v "internal/mtls/"   # no output
grep -rnE "\"(admin scope required|must be a number|not registered)" services/xstockstrat-config/internal/service/   # no output: texts live in counted packages
```

---

### Step 14 — test: RPC behavior over the wire, boot order, real database

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/internal/service/harness_test.go` — create
- `services/xstockstrat-config/internal/service/read_test.go` — create
- `services/xstockstrat-config/internal/service/write_test.go` — create
- `services/xstockstrat-config/internal/service/secret_test.go` — create
- `services/xstockstrat-config/internal/service/watch_test.go` — create
- `services/xstockstrat-config/internal/service/service_dbtest_test.go` — create
- `services/xstockstrat-config/internal/testdata/pki.go` — create
- `services/xstockstrat-config/cmd/server/main_test.go` — create

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability; Security — `GetSecret` gated by allow-list + peer SAN, no secret value logged

**Codebase Evidence**:
- Node suites ported here: `configServiceImpl.test.ts` (RPC cases), `internalCallerSetConfig.test.ts` (9), `setConfigAuthz.test.ts`, `setConfigSpelling.test.ts`, `tradingStateValidation.test.ts`, `listKeys{CurrentValue,Dedup,UpdatedAt,Wire}.test.ts` (2+3+5+6), `scopeResolution.test.ts` (5), `readUserBinding.test.ts`, `secretsAndScope.test.ts` (16), `perUserSecrets.test.ts` (7), `watchConfigWireZero.test.ts` (1), `dormantAlias.test.ts` (5 service cases), `dbTlsBoot.test.ts` (4).
- `L/internal/service/harness_test.go:27-75` (bufconn server and client, `guard`), `L/internal/service/service_dbtest_test.go:31-70`, `L/cmd/server/main_test.go:46-390` (minted CA, `freePort`, `watchPort`, `countingListener`, TLS database stub) are the templates.
- `docs/roadmap/ledger/insights.md`: identity is sent only as outgoing metadata, never by seeding the context.

**TDD**: `red-green required`

**Covers**: `AC-1, AC-2, AC-3, AC-4, AC-5, AC-6, AC-8, AC-9, AC-10, AC-11, AC-12, AC-13, AC-14, AC-15, AC-16, AC-17, AC-18, AC-20, AC-21, AC-22, AC-24, AC-27`

**Instructions**:
1. `internal/testdata/pki.go` — a throwaway CA and leaf minter with a chosen DNS SAN (consumers: this package and `cmd/server`). `harness_test.go` — bufconn server with mTLS from that CA, clients per SAN, a recording fake repository (ordered call list), a scripted feed or the real `feed` over fakes, log capture.
2. `write_test.go` — AC-11, AC-12, AC-13, AC-14 end to end with exact codes and texts; **zero repository calls** for every `Admit` refusal; the exact call list `siblings, exact, [global], upsert, notify`; a ruled key always reads its siblings; each read failing → INTERNAL and nothing written; 23514/23505 → INVALID_ARGUMENT, other → INTERNAL; a notify failure after the upsert → INTERNAL; `int_val` 2^53 → INTERNAL `Error deserializing request`; with the master key unset after boot a registered secret key → INTERNAL starting `secret encryption failed: ` and nothing written, an unregistered one → NOT_FOUND; the denial log lines and the five error/WARN lines of Step 13.3.
3. `read_test.go` — AC-1, AC-2, AC-3 (a sample of the Step 6 vectors through `GetConfig`), AC-5, AC-15, AC-16; environment mapping for all enum values; an unserializable row → INTERNAL `Error serializing response`.
4. `secret_test.go` — AC-17 (stored sentinel), AC-18, AC-27 with peers of different SANs; no log line contains the plaintext, the key or the blob.
5. `watch_test.go` — AC-24 (status received by the client), a failed broadcast's status, disconnect logging, a non-reading client over a real HTTP/2 connection: another subscriber keeps receiving and the re-send pauses (D-9; FR-13(r)).
6. `service_dbtest_test.go` (`//go:build dbtest`), real repository, feed and gRPC:
   - tick disabled: AC-4; AC-6 (the real repository wrapped in a `feed.Source` decorator whose `User` blocks on a channel — a row lock would not block a plain `SELECT`; the test asserts the block was reached, commits the change, waits until a second, global subscriber received it, then releases) and AC-8, counting **all** messages up to a 2 s quiet window; AC-10 with raw `pg_notify` payloads; AC-14's stored values; AC-13's stored `updated_by` and `caller_identity`;
   - tick enabled: AC-9 — terminate only this server's listener backend (by `application_name`), DELTA with the same version within 5 s; AC-21 — 3 subscribers, 30 s, `pg_stat_activity` for this `application_name` never above 2 and one of them the listener;
   - `DB_POOL_MAX=1`: `Start` does not return (Node blocks the same way).
7. `cmd/server/main_test.go` — AC-20: missing or short key, TLS URL without CA, missing `MTLS_CERT` each return an error, never bind the port, and the first two never open a database connection; the wrong-CA and right-CA database stub cases; `sslmode=disable` sends a StartupMessage first; a failed telemetry init does not stop boot. AC-22: the keepalive values, health SERVING, no reflection service, `healthcheck()` 0 while serving and 1 after stop; health stays unreachable while the boot reload is blocked.
8. C-13: rows from `internal/testdata`; the hex key is the allow-listed literal only (`.gitleaks.toml`).

**Verification**:
```bash
# BUILD, LINT, COVERAGE and DBTEST (§ Common commands) — coverage total >= 40.0%
(cd services/xstockstrat-config && GOWORK=off go test ./internal/service/... ./cmd/... -race -count=1 -v | grep -E "^--- (PASS|FAIL)" | cut -d' ' -f2 | sort | uniq -c)   # PASS only
(cd services/xstockstrat-config && CI=true GOWORK=off go test -tags dbtest -race -count=3 -p 1 ./internal/service/...)   # no flake, rows cleaned up
docker exec xstockstrat-db psql -U xstockstrat -Atc "select count(*) from config.config_values where namespace ~ '^t[0-9a-f]{12}$'"   # 0 (or psql on $CONFIG_DB_TEST_URL)
```

---

### Step 15 — test: golden transcripts recorded from Node, replayed on Go

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/internal/testdata/golden/read.json` — create
- `services/xstockstrat-config/internal/testdata/golden/write.json` — create
- `services/xstockstrat-config/internal/testdata/golden/secret.json` — create
- `services/xstockstrat-config/internal/testdata/golden/listkeys.json` — create
- `services/xstockstrat-config/internal/testdata/golden/watch.json` — create
- `services/xstockstrat-config/internal/testdata/golden/letters.json` — create
- `services/xstockstrat-config/internal/service/golden_compare_test.go` — create
- `services/xstockstrat-config/internal/service/golden_dbtest_test.go` — create
- `services/xstockstrat-config/internal/{jsvalue,value,authz,secret,rules,feed,repository,service}/*.go` — modify (only files a replay difference proves wrong, each named in the Deviation Log with its regression test)

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability

**Codebase Evidence**:
- D-14, D-23 and R-7: step kinds, no duplicate filter, six files, tick-free recording windows, replay with the tick disabled.
- `L/internal/service/golden_compare_test.go:31-59,90-146,362-409,485` — transcript schema, `{{run}}` token, loader rules, override binding, comparator; provenance header of `L/internal/testdata/golden/main.json`.
- The bounds, cross-key, `trading_state` and secret-grant rules apply only to fixed namespaces (`N:115-215`, `authz.ts:86-168`), which hold seeded rows that later migrations change.
- `S/package.json` scripts `build`, `start`; the Node service needs only a migrated database, mTLS material (`scripts/gen-dev-certs.sh:30`) and the master key.

**TDD**: `red-green required`

**Covers**: `AC-4, AC-23`

**Instructions**:
1. Confirm the reference: `git diff --quiet 0db7a791 -- services/xstockstrat-config/src ':!services/xstockstrat-config/src/__tests__'` exits 0.
2. Format: `{"provenance": {…}, "steps": [{id, kind, …, node, go?}]}` with kinds `sql`, `call`, `open`, `await(n)`, `quiet(ms)`, `close`.
   - Every namespace, user id and key of a free namespace starts with `{{run}}`; a fresh prefix per run, restored in results.
   - A **fixed** namespace is allowed only in (a) a call that Node refuses, (b) a `sql` step that names the rows it sets and is undone by the file's `teardown` list, or (c) a `ListKeys`/`GetConfig` step with `only_keys`, which reduces `values`, `keys` and `changed_keys` of both the recorded and the replayed result to the named keys and binds `version` to a symbol (it hashes the whole namespace). The loader rejects any other use, so a new seed migration cannot break a replay.
   - Explicit `updated_at` in `sql` steps; a version that depends on `NOW()` binds to a symbol; `SetConfig.version` is checked as 13 digits and `updated_at` as millisecond-exact. `changed_keys` compares in order.
3. Record with scratchpad tooling (not committed): a Go client over mTLS, peers with the SANs a step names. For stream steps a probe subscriber learns the Node tick phase; each scenario starts just after a tick, must end within 8 s, and is discarded if the probe received anything meanwhile.
4. Contents, at least: `read` — every value type, zero values, prefix parsing, overlays, unknown namespace, production vs staging vs DEV, unserializable row, NUL user id, bound reads, header rule cases; `write` — each check's refusal, the overlapping-violation requests of Step 8 (D-22), create, update with unchanged `value_type`, coercions of fact 5, per-user first override, internal caller, prefixed key, `int_val` at 2^53; `secret` — all denial paths, unset, set, wrong scope, corrupt blob; `listkeys` — dedup, redaction, bounds, timestamps; `watch` — SNAPSHOT then DELTAs for global and per-user subscribers, an unchanged write (`quiet`), a raw notification without environment, a row turned unserializable; `letters` — one step per FR-13 letter a client can observe in one call: (a), (c), (f), (m), (n), (o), (q).
5. `golden_compare_test.go` (untagged) — loader and comparator rules, RED first: a difference without a `go` override fails; an override without a letter, with a letter outside FR-13, equal to Node, or touching a field its letter does not allow fails. Letter bindings: (a) terminal status of a stream; (c), (m) message only, code equal; (f) code and message; (n), (o), (q) the named value fields. Any other letter may not appear.
6. `golden_dbtest_test.go` — replay all six files against the in-process Go server with `DisableTick`. After the last `await`, `quiet` fails on any extra message. A difference that fits no letter is a defect of the Go code: fix the code, never the recording.
7. The replay is characterization ("red N/A"); item 5 is the RED capture. As evidence for design.md's first open risk, run the replay once against a feed with `skipUnchanged` disabled and once with the catch-up loop sending twice; `watch.json` must fail both. Record it in context.md.

**Verification**:
```bash
git diff --quiet 0db7a791 -- services/xstockstrat-config/src ':!services/xstockstrat-config/src/__tests__' && echo "node reference unchanged"
# BUILD, LINT, COVERAGE and DBTEST (§ Common commands), then:
(cd services/xstockstrat-config && CI=true GOWORK=off go test -tags dbtest -race -count=2 -p 1 -run 'TestGolden' -v ./internal/service/... | grep -E "^\s*--- (PASS|FAIL|SKIP)" | awk '{print $2}' | sort | uniq -c)   # PASS only; -count=2 proves the files are rerunnable
G=services/xstockstrat-config/internal/testdata/golden
for f in read write secret listkeys watch letters; do jq -e '(.steps | length) > 0 and (.provenance.base_sha | startswith("0db7a791"))' "$G/$f.json" >/dev/null || echo "bad: $f"; done   # no output
jq -r '[.steps[] | select(has("go")) | .go.letter] | unique | join(",")' "$G"/*.json    # subset of a,c,f,m,n,o,q; list it in context.md
```

---

### Step 16 — test: migration-SQL checks move to `S/migration-checks/`

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/migration-checks/*.ts` — create (25 files moved from `src/__tests__/`, listed in Codebase Evidence, plus `relativeKeysMarkerMigration.test.ts`)
- `services/xstockstrat-config/src/__tests__/*.ts` — delete (the same 25 files)
- `services/xstockstrat-config/src/__tests__/dormantAlias.test.ts` — modify
- `.github/workflows/ci.yml` — modify

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability

**Codebase Evidence**:
- The 25 files (D-15): `aliasRemovalRowsMigration`, `alpacaAdaptiveRateLimitSeedMigration`, `analysisDataStageKeysSeedMigration`, `analysisEvaluationKeysSeedMigration`, `analysisPipelineKeysSeedMigration`, `autheliaSsoSeedMigration`, `barIngestBackoffSeedMigration`, `barsMissBackoffSeedMigration`, `brokerPaperSeedMigration`, `deadRowsMigration`, `delistingConfirmationSeedMigration`, `indicatorsWarmPoolSeedMigration`, `liveEnrichTtlReseedMigration`, `liveOnlyCycleMaxDaysSeedMigration`, `mcpCredentialSweep`, `mcpDeadlineBudgetMigration`, `notifyCommsgunSeedMigration`, `relativeKeysMigration`, `retiredPortfolioSnapshotInterval`, `servabilitySeedMigrations`, `signalPruneIntervalSeedMigration`, `uiChartHistoryBarsSeedMigration`, `zeroTrapDescriptionMigration` (each `.test.ts`), and the helpers `migrationSql.ts`, `globalIntSeedCases.ts`.
- **Prototyped this session** in a scratch copy with Node v22.24: unmodified, all 23 test files fail (`ERR_MODULE_NOT_FOUND`: no extensionless import; `__dirname` does not exist in an ES module). With only the edits of instruction 2, `node --test migration-checks/*.test.ts` reports 124 tests, 124 pass — the same 124 the compiled suite runs. No assertion line changes.
- `dormantAlias.test.ts:9` imports `MIGRATIONS_DIR`; its last case (`:122-140`, "exactly one migration writes the relative_keys_v1 marker row…") is the only one that reads migrations (D-23: split).
- No other test imports `migrationSql` or `globalIntSeedCases` (grep, this session). `tsconfig.json` includes only `src/**/*`, eslint runs on `src`, so the new directory is outside the Node build.
- `config-wiring` CI job (`.github/workflows/ci.yml:1447-1473`): `setup-node` 24, runs `node --test` already; its path filter (`:167-200`) covers `S/migrations/**` and `scripts/config-heal/**` but not `scripts/migration-assertions/**`.
- `.jscpd.json` ignores `**/*.test.ts` and `**/__tests__/**`; the two helpers leave `__tests__`.

**TDD**: `N/A (relocation of existing static checks with unchanged assertions; the mutation run in Verification shows they can fail)`

**Covers**: —

**Instructions**:
1. `git mv` the 25 files to `S/migration-checks/`.
2. Edit only: relative imports get the `.ts` extension (`./migrationSql.ts`, `./globalIntSeedCases.ts`); `__dirname` → `import.meta.dirname`; `../../migrations` → `../migrations` and `'..', '..', 'migrations'` → `'..', 'migrations'`; `../../../../scripts` → `../../../scripts`.
3. Create `relativeKeysMarkerMigration.test.ts` with the migration case of `dormantAlias.test.ts`, body unchanged; remove that case and the imports it alone used from `dormantAlias.test.ts`.
4. No `package.json`, no build (D-15).
5. `ci.yml` `config-wiring` job: add a step `Migration-SQL checks` running `node --test services/xstockstrat-config/migration-checks/*.test.ts`; add `services/xstockstrat-config/migration-checks/**` and `scripts/migration-assertions/**` to the `config-wiring` filter. No new job.

**Verification**:
```bash
node --test services/xstockstrat-config/migration-checks/*.test.ts | grep -E "^. (tests|pass|fail) "      # tests 125, pass 125, fail 0
git add -A services/xstockstrat-config      # renames are detected only with both sides staged
git diff --cached -M --name-status -- services/xstockstrat-config | grep -c '^R'     # 25
git diff --cached -M -- services/xstockstrat-config | grep -E "^[-+][^-+]" | grep -vE "from '\./|import\.meta\.dirname|__dirname|/scripts/" # only relativeKeysMarkerMigration's added lines and the case and imports removed from dormantAlias
# the checks can fail: change one seeded value in a scratch copy, never in the repo
T="$(mktemp -d)"; mkdir -p "$T/services/xstockstrat-config" "$T/scripts"
cp -R services/xstockstrat-config/migrations services/xstockstrat-config/migration-checks "$T/services/xstockstrat-config/"
cp -R scripts/config-heal scripts/migration-assertions "$T/scripts/"; cp package.json "$T/"
python3 - "$T" <<'E'
import pathlib, sys
f = next(pathlib.Path(sys.argv[1], "services/xstockstrat-config/migrations").glob("063_*.up.sql"))
f.write_text(f.read_text().replace("'staging'", "'stagingx'"))
E
(cd "$T" && node --test services/xstockstrat-config/migration-checks/analysisEvaluationKeysSeedMigration.test.ts | grep -E "^. fail ")   # fail >= 1
npx jscpd --config .jscpd.json --threshold 100 services/xstockstrat-config/migration-checks   # no clone reported in this directory (check:dup over all of services/ fails on pre-existing per-service copies)
# NODE and GATES (§ Common commands) still pass
```

---

### Step 17 — docs: ported-case ledger

**Status**: `done`
**Service**: `docs/roadmap/features/396-config-go-port/`
**Files**:
- `docs/roadmap/features/396-config-go-port/ported-cases.tsv` — create
- `docs/roadmap/features/396-config-go-port/context.md` — modify (new section `## Ported-case dispositions`)
- `services/xstockstrat-config/internal/**/*_test.go`, `services/xstockstrat-config/cmd/server/*_test.go` — modify (only for a case found without a Go test)
- `services/xstockstrat-config/internal/{jsvalue,value,authz,secret,rules,feed,repository,service}/*.go` — modify (only if such an added test exposes a defect, named in the Deviation Log)

**Reviewers**: none

**Codebase Evidence**:
- D-15: columns `ts_file, ts_case, go_package, go_test, disposition` ∈ `ported` / `changed:<letter>` / `kept:migration-checks` / `not-applicable:<reason>`.
- **Unit of account: runtime cases, 482** (`node --test dist/__tests__/*.test.js`: 482 tests, 482 pass, this session). recon.md and design.md say 407, which counts `it(`/`test(` calls in the source and misses parameterized cases. No runtime case name repeats within a file. 125 of them are `kept` (124 + the split `dormantAlias` case), so 357 need a Go test or a reason.
- Feature 393 found 11 uncovered cases while writing this table (its Deviation Log DEV-6).

**TDD**: `N/A (docs — a traceability table, checked by the commands below)`

**Covers**: —

**Instructions**:
1. Produce the case list from a checkout of `BASE` with a `node --test` custom reporter that prints `file<TAB>name` for every non-suite result; map `globalIntSeedCases.js` cases to the file that invokes them.
2. One row per case. `go_test` names the Go test (`TestX` or `TestX/sub`) that asserts the same behavior. `changed:<letter>` only for a letter of FR-13; `not-applicable:<reason>` only when the subject does not exist in Go (e.g. ts-proto camelCase decoding).
3. A case with no Go test is a gap: add the missing test in the package it belongs to (test files only) and record the scope change in the Deviation Log.
4. List every row that is neither `ported` nor `kept` in context.md § Ported-case dispositions, with the RED evidence per ported file (Steps 2–15).

**Verification**:
```bash
F=docs/roadmap/features/396-config-go-port/ported-cases.tsv
test "$(tail -n +2 "$F" | wc -l | tr -d ' ')" = "482"
tail -n +2 "$F" | cut -f5 | grep -c '^kept:migration-checks$'                                          # 125
tail -n +2 "$F" | cut -f5 | grep -Ev '^(ported|changed:[a-t]|kept:migration-checks|not-applicable:.+)$'  # no output
T="$(mktemp)"; (cd services/xstockstrat-config && GOWORK=off go test -tags dbtest -list '.*' ./... 2>/dev/null | grep '^Test' | sort -u) > "$T"
tail -n +2 "$F" | awk -F'\t' '$5 ~ /^(ported|changed)/ {print $4}' | sort -u | while read -r t; do grep -qx "${t%%/*}" "$T" || echo "missing: $t"; done   # no output
grep -c "^## Ported-case dispositions" docs/roadmap/features/396-config-go-port/context.md             # 1
# BUILD, LINT, COVERAGE and DBTEST (§ Common commands): the named and the added tests run and pass
```

---

### Step 18 — docs: memory measurement and limit selection

**Status**: `done`
**Service**: `docs/roadmap/features/396-config-go-port/`
**Files**:
- `docs/roadmap/features/396-config-go-port/product-spec.md` — modify
- `docs/roadmap/features/396-config-go-port/acceptance.feature` — modify
- `docs/roadmap/features/396-config-go-port/context.md` — modify

**Reviewers**: none

**Codebase Evidence**:
- D-17, the scenario fixed before measuring: migrated DB, OTel on, `DB_POOL_MAX` unset; 24 subscribers on the largest seeded namespace (4 per-user, 2 never reading), 1 `SetConfig`/s for 120 s, 5 `GetConfig`/s, one forced listener reconnect.
- The largest seeded namespace today is `analysis` (85 global rows per environment, local database, this session).
- FR-12 rule: at `GOMEMLIMIT=72MiB` VmHWM ≤ 80 MiB, idle VmRSS ≤ 40 MiB, every reading subscriber ends on the final version → `96m`; else at `96MiB` ≤ 108 MiB → `128m`; above 108 MiB selects nothing: limit stays `160m`, `GOMEMLIMIT` unset, the failed objective is recorded.
- `product-spec.md:120` "**Selected: _pending measurement_.**"; `acceptance.feature:156` AC-19's pair clause. Node baseline: idle 76 MiB.

**TDD**: `N/A (docs — records a measurement)`

**Covers**: —

**Instructions**:
1. Build the binary with the Dockerfile's flags and run the scenario with a scratchpad driver (not committed). Read `VmHWM`/`VmRSS` from `/proc/<pid>/status`, idle 60 s after boot. Repeat the deciding run once; use the higher peak.
2. Apply the rule as written; do not pick a third value.
3. context.md: commands, every reading, the selected pair, and the bytes retained per change by a non-reading subscriber (the run does not bound a longer stall, R-4).
4. product-spec FR-12: replace the pending marker with "**Selected: `mem_limit: <…>`, `GOMEMLIMIT: <…>`**" (or "**Selected: none — `160m` kept**") and the date. AC-19: replace the FR-12 reference with the literal values; ID and tags stay.

**Verification**:
```bash
D=docs/roadmap/features/396-config-go-port
grep -n "pending measurement" $D/product-spec.md                                   # no output
grep -nE "\*\*Selected: (\`mem_limit: (96m|128m)\`, \`GOMEMLIMIT: (72MiB|96MiB)\`|none)" $D/product-spec.md   # 1 hit
grep -cE 'mem_limit "(96m|128m|160m)"' $D/acceptance.feature                       # 1
grep -n "selected by FR-12\|when FR-12 selects" $D/acceptance.feature               # no output
grep -c "VmHWM" $D/context.md                                                      # >= 1
```

---

### Step 19 — service: atomic cutover (Node sources out; Dockerfile, compose, CI, registries)

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/src/**` — delete (every tracked file: `index.ts`, `crypto.ts`, `dbTls.ts`, `mtls.ts`, `telemetry.ts`, `grpc/{authz,configServiceImpl,serviceDefinition}.ts`, `services/logger.ts`, and what Step 16 left in `__tests__/`)
- `services/xstockstrat-config/package.json` — delete
- `services/xstockstrat-config/pnpm-lock.yaml` — delete
- `services/xstockstrat-config/tsconfig.json` — delete
- `services/xstockstrat-config/.eslintrc.json` — delete
- `services/xstockstrat-config/.prettierrc` — delete
- `services/xstockstrat-config/.pre-commit-config.yaml` — modify (replaced by the Go hook set)
- `services/xstockstrat-config/Dockerfile` — modify
- `pnpm-lock.yaml` — modify
- `docker-compose.yml` — modify
- `deploy/homelab/compose.yml` — modify
- `deploy/homelab/render-assert.jq` — modify
- `.github/workflows/ci.yml` — modify
- `scripts/config-wiring.json` — modify
- `packages/otel/produced-signals.tsv` — modify
- `scripts/bootstrap.py` — modify
- `.gitleaks.toml` — modify

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability; Platform Lead — service registry consistency, inter-service dependency graph correctness

**Codebase Evidence**:
- `S/Dockerfile` (`node:24-alpine`, `pnpm deploy`). Template `L/Dockerfile:1-14`. `P/.pre-commit-config.yaml` is the Go hook set.
- `docker-compose.yml:114-146` config block: only `healthcheck.test` (`:137`, `nc`) is runtime-specific; its interval, timeout, start period and retries are its own, not `*hc-defaults`.
- `deploy/homelab/compose.yml:48-66`: `mem_limit: 160m`, `NODE_OPTIONS: --max-old-space-size=96`, `nc` healthcheck; the ledger block on `ccb967f` shows the Go form.
- `deploy/homelab/render-assert.jq` on `ccb967f`: `env` already projects `GOMEMLIMIT`; the ledger check `mem-limit:xstockstrat-ledger` is the pattern. `:8` keeps config in `direct`.
- `.github/workflows/ci.yml` on this tree: filter `:60`; agent filter `:59`; go-lint `:318-338`; node-lint `:535,:548`; node-test `:775,:788`; `config-wiring` filter `:167-200`; `ci-gate` `:1529-1575`. The Go DB-job template is `ledger-db-test` on `ccb967f` (`setup-go`, migrator image, `go test -tags dbtest … -p 1`).
- `scripts/config-wiring.json:44` `dynamic` entry `…/configServiceImpl.ts:contentVersion`; `packages/otel/produced-signals.tsv` row `loki-service config services/xstockstrat-config/src/telemetry.ts ?? 'config'` (Go rows use `return "<name>"`).
- `scripts/bootstrap.py:21-29` `NODE_SERVICES`. `pnpm-lock.yaml:49` importer. `.gitleaks.toml:17` names the TypeScript test sites in a comment.
- The `mcp-credential-orphan-sweep*.sql` pattern in the config filter (`:60`) existed for `mcpCredentialSweep.test.ts`, which now runs in `config-wiring` (filter `scripts/config-heal/**`).
- `.github/workflows/docker-build.yml:79-80` builds by Dockerfile path — unchanged; no pull-request job builds a service image. `.do/app*.yaml` need no edit (§ Step Dependencies).
- In the 393 session `docker compose build` could not reach the Go module proxy from build containers; its Step 14 Verification fallback form 2a was used.

**Lands with**: `Step 20`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Merge `origin/main-dev` first and re-read every line cited above: the identity, notify and ingest ports edit the same files. Then compare the Node sources with the reference: `git diff --stat 0db7a791 origin/main-dev -- services/xstockstrat-config/src`. Any output is a change the deletion would lose without a conflict: port it first (registry, allow-lists, vectors, golden files, `migration-checks/`, `ported-cases.tsv`), re-run Steps 15–17's verification, and record it in the Deviation Log.
2. `git rm -r services/xstockstrat-config/src` and the five manifests; remove local untracked `dist/`, `node_modules/`, `coverage/`. What stays: `CLAUDE.md`, `Dockerfile`, `acceptance/`, `docs/`, `migrations/`, `migration-checks/`, `.pre-commit-config.yaml` and the Go tree.
3. `S/Dockerfile` from the ledger template (`EXPOSE 50060`); `S/.pre-commit-config.yaml` from `P/`.
4. `pnpm-lock.yaml`: `pnpm install --lockfile-only`; only the config importer and packages it alone used may go.
5. `docker-compose.yml`: `test: ["CMD", "/app/service", "healthcheck"]`; nothing else.
6. `deploy/homelab/compose.yml`: the pair selected in Step 18; remove `NODE_OPTIONS`; exec healthcheck; keep `DB_POOL_MAX: "2"`.
7. `render-assert.jq`: one check beside the ledger's that prints `mem-limit:xstockstrat-config` unless `mem` and `GOMEMLIMIT` equal the selected pair (`96m` = `100663296`, `128m` = `134217728`, `160m` = `167772160` with `GOMEMLIMIT` null).
8. `ci.yml`: add config to go-lint (`if:` and matrix, threshold 40); remove it from node-lint and node-test; add job `config-db-test` after the ledger job (env `CONFIG_DB_TEST_URL`, `CI: "true"`, `GOWORK: "off"`, packages `./internal/repository/... ./internal/service/...`; `if:` as in `ledger-db-test`: config, `migrations`, `proto`, `ci`, `go-shared`) and list it in `ci-gate`'s `needs` and echo lines; config filter → `services/xstockstrat-config/**`, `services/xstockstrat-agent/app/client.py`, `services/xstockstrat-agent/app/tools.py` (read by Step 8's ported budget case); agent filter gains `services/xstockstrat-config/internal/rules/registry.go` (D-16).
9. `scripts/config-wiring.json`: remove the `contentVersion` entry; add no Go entry. `produced-signals.tsv`: path `services/xstockstrat-config/internal/telemetry/otel.go`, literal `return "config"`. `scripts/bootstrap.py`: remove `"xstockstrat-config"`. `.gitleaks.toml`: update the site comment only.
10. Build and start the image and run the healthcheck (F-05). If the build cannot reach a registry or the module proxy, use **Verification fallback**.

**Verification**:
```bash
git diff --stat 0db7a791 origin/main-dev -- services/xstockstrat-config/src     # no output, or the port of it is in the Deviation Log
test ! -e services/xstockstrat-config/src && test ! -e services/xstockstrat-config/package.json
# BUILD, LINT, COVERAGE, DBTEST and GATES (§ Common commands) — coverage total >= 40.0%
node --test services/xstockstrat-config/migration-checks/*.test.ts | grep -E "^. (pass|fail) "       # pass 125, fail 0
git diff HEAD -- pnpm-lock.yaml | grep '^[-+]  services/' | sort -u                                  # only "-  services/xstockstrat-config:"
awk '/^  xstockstrat-config:/{f=1;next} /^  [a-z#]/{f=0} f && /NODE_OPTIONS|"nc"/' docker-compose.yml deploy/homelab/compose.yml     # no output
awk '/^  xstockstrat-config:/{f=1;next} /^  [a-z#]/{f=0} f && /mem_limit|GOMEMLIMIT|test:/' deploy/homelab/compose.yml               # the Step 18 pair + the exec healthcheck
python3 - <<'E'
import yaml
c = yaml.safe_load(open('.github/workflows/ci.yml'))['jobs']
m = lambda j: [e['service'] for e in c[j]['strategy']['matrix'].get('include', [])] + list(c[j]['strategy']['matrix'].get('service', []))
assert 'xstockstrat-config' in m('go-lint') and 'xstockstrat-config' not in m('node-lint') + m('node-test')
assert 'config-db-test' in c and 'config-db-test' in c['ci-gate']['needs']
assert all(t in c['config-db-test']['if'] for t in ('xstockstrat-config', 'migrations', 'proto', 'ci', 'go-shared'))
t = open('.github/workflows/ci.yml').read()
for f in ('services/xstockstrat-agent/app/client.py', 'services/xstockstrat-agent/app/tools.py', 'services/xstockstrat-config/internal/rules/registry.go'):
    assert f in t, f
print('ci ok')
E
git ls-files services/xstockstrat-config | grep -E '\.ts$' | grep -v '^services/xstockstrat-config/migration-checks/'   # no output
source scripts/mtls-dev-env.sh            # after scripts/gen-dev-certs.sh; .env holds POSTGRES_PASSWORD and CONFIG_SECRETS_ENCRYPTION_KEY
docker compose build --no-cache xstockstrat-config
docker compose up -d --wait xstockstrat-config
docker compose exec xstockstrat-config /app/service healthcheck; echo "exit=$?"                       # exit=0
docker compose stop xstockstrat-config
```

**Verification fallback** (only when the image build fails for lack of egress, not for a Dockerfile error): run everything above the docker commands, then build with a scratchpad copy of `S/Dockerfile` whose only changes are a `COPY` of a pre-populated module cache instead of `RUN go mod download` and `ENV GOPROXY=off`; tag it with the compose image name and run the same `up --wait`, `exec … healthcheck` and stop commands. Record the form, its output and the reason in context.md. The unmodified Dockerfile's first build is then the post-merge `deploy-dev.yml` run, which the session watches; a failed image build is fixed forward or the PR is reverted at once — every service boots against this one. Without any image run the PR does not merge.

---

### Step 20 — test: cutover guards (UI platform guard, agent budget tests, homelab oracle, bootstrap)

**Status**: `done`
**Service**: `xstockstrat-ui` (guard test), `xstockstrat-agent` (tests), `scripts/` (tests)
**Files**:
- `services/xstockstrat-ui/src/lib/server/dbTlsPlatformGuard.test.ts` — modify
- `services/xstockstrat-agent/tests/test_list_opportunities_deadline.py` — modify
- `services/xstockstrat-agent/tests/test_tool_deadlines.py` — modify
- `scripts/tests/test_homelab_release_env.py` — modify
- `scripts/tests/test_bootstrap.py` — modify

**Reviewers**: Service owner — `xstockstrat-ui` — no direct DB access (except audit log); Service owner — `xstockstrat-agent` — MCP tool contract stability; Service owner — `xstockstrat-config` — secret encryption + redaction, WatchConfig stream stability; Platform Lead — service registry consistency

**Codebase Evidence**:
- UI guard on `ccb967f`: `DB_SERVICES` `:11-17` (used by the `.do` CA-binding test), `NODE_DB_SERVICES` `:18`, `DBTLS_COPIES` `:21-26`, `ENTRY_FILES` `:28-33`, hash test `:150-162`, inline-TLS scan and per-entry assertions `:165-198`. Run through `pnpm run test:unit <file>` (a bare vitest call fails without `svelte-kit sync`).
- Durable rule `services/xstockstrat-ui/acceptance/fix-db-tls-fail-closed.feature` (`@AC-4,7,8 @266`): the audit-route guard must not weaken.
- Agent tests: `test_list_opportunities_deadline.py:79-90` and `test_tool_deadlines.py:298-307` read `services/xstockstrat-config/src/grpc/configServiceImpl.ts` with a `minValue:/maxValue:` regex.
- `scripts/tests/test_homelab_release_env.py:629` `CFG`, `MUTATIONS` list; on `ccb967f` it holds the three ledger mutations to mirror. `scripts/tests/test_bootstrap.py:159-181` pins the first `NODE_SERVICES` entry and two install counts.

**Lands with**: `Step 19`

**TDD**: `red-green required`

**Covers**: `AC-19`

**Instructions**:
1. UI guard: keep `DB_SERVICES` and the CA-binding tests unchanged (the Go service still binds the CA). Exclude config from `NODE_DB_SERVICES`; remove its entries from `DBTLS_COPIES` and `ENTRY_FILES`; fix the header comment and titles. If the UI copy is the only one left (identity and notify already ported), delete the hash test — one copy cannot differ from itself — and say so in the PR; its Go successors are the per-service `internal/dbtls/guard_test.go`. Leave the scan, the per-entry assertions and the mutation test as they are. C-12: no domain fixture is used.
2. Agent tests: path → `services/xstockstrat-config/internal/rules/registry.go`; regex → `"agent\.extract\.call_budget_seconds":\s*\{Min:\s*[\d.]+,\s*Max:\s*([\d.]+)\}` and the same for `agent.opportunities.read_timeout_seconds`; assertion messages name the new file. RED: with `Max` raised to 60 in a scratch edit both tests fail; restore it.
3. `test_homelab_release_env.py`: three mutations for `mem-limit:xstockstrat-config` — another positive `mem_limit`, another `GOMEMLIMIT`, no `GOMEMLIMIT` (for the `160m` outcome: a set `GOMEMLIMIT` instead of the last two). RED: run them with the pre-Step-19 oracle restored from `git show HEAD:deploy/homelab/render-assert.jq`, then with the new one.
4. `test_bootstrap.py`: update the pinned first entry and counts to the actual `NODE_SERVICES`; derive them from the list left after Step 19.

**Verification**:
```bash
(cd services/xstockstrat-ui && pnpm run test:unit src/lib/server/dbTlsPlatformGuard.test.ts && pnpm run lint && pnpm run typecheck && pnpm run test:coverage)
(cd services/xstockstrat-agent && ruff check . && ruff format --check . && pytest --cov=app --cov-fail-under=40)
(cd scripts && CI=true uv run --no-sync pytest tests/test_homelab_release_env.py tests/test_bootstrap.py -q)          # the three new mutations included
node scripts/check-config-wiring.mjs --final && python3 scripts/check-otel-produced-signals.py
node --test services/xstockstrat-config/migration-checks/*.test.ts | grep -E "^. fail "                               # fail 0
grep -rn "xstockstrat-config/src" services/xstockstrat-ui/src services/xstockstrat-agent/tests scripts/tests          # no output
```

---

### Step 21 — docs: service docs, platform docs, constitution entries and reports

**Status**: `done`
**Service**: `docs/`, `services/*/docs`, `.claude/`
**Files**:
- `CLAUDE.md` — modify
- `services/xstockstrat-config/CLAUDE.md` — modify
- `services/xstockstrat-config/docs/context-constitution.md` — modify
- `services/xstockstrat-config/docs/context-constitution-findings.md` — modify
- `docs/context-constitution.md` — modify
- `docs/context-constitution-findings.md` — modify
- `docs/patterns/docker-build.md`, `docs/patterns/ci-overview.md`, `docs/patterns/database.md`, `docs/patterns/dry-guard-rail.md`, `docs/patterns/config-governance.md`, `docs/patterns/inter-service-mtls.md`, `docs/patterns/test-data-inventory.md` — modify
- `docs/setup/getting-started.md`, `docs/setup/digitalocean.md` — modify
- `docs/runbooks/add-data-source.md`, `docs/runbooks/ohlcv-lock-budget-tuning.md` — modify
- `xstockstrat.code-workspace` — modify
- `.claude/agents/codebase-discovery.md`, `.claude/agents/qa-tester.md` — modify
- `.claude/skills/sdd-qa/SKILL.md`, `.claude/skills/sdd-qa/reference/lang-node.md`, `.claude/skills/sdd-spec/reference/step-constraints.md`, `.claude/skills/sdd-spec/reference/spec-template.md`, `.claude/skills/sdd-execute/reference/tooling-setup.md`, `.claude/skills/onboard/SKILL.md` — modify
- `services/xstockstrat-agent/app/client.py`, `services/xstockstrat-agent/app/scopes.py`, `services/xstockstrat-indicators/app/maintenance/config_inventory.py`, `services/xstockstrat-ui/e2e/fixtures/configKeys.ts` — modify (one path comment each)
- `services/xstockstrat-agent/docs/context-constitution.md`, `services/xstockstrat-analysis/CLAUDE.md`, `services/xstockstrat-analysis/docs/context-constitution.md`, `services/xstockstrat-notify/docs/context-constitution.md` — modify (path references)
- `docs/reports/<ISO-date>-config-go-port-behavior-differences.md` — create
- `docs/reports/<ISO-date>-config-listener-lost-during-boot-never-reconnects-defect.md` + `.status` — create
- `docs/reports/<ISO-date>-config-watch-subscriber-queue-unbounded-defect.md` + `.status` — create
- `docs/reports/<ISO-date>-config-unparseable-int-row-fails-namespace-defect.md` + `.status` — create
- `docs/reports/<ISO-date>-config-watch-terminated-double-count-defect.md` + `.status` — create
- `docs/reports/<ISO-date>-config-snapshot-trading-mode-minus-one-defect.md` + `.status` — create

**Reviewers**: none

**Codebase Evidence**:
- Root `CLAUDE.md:108` (registry), `:128` (Node row), `:210` (direct services wording), `:225` (budget row; the values direct/2 stay).
- `S/CLAUDE.md:9` (Role), `:13` (Docker pattern), `:21` (stale UI path), `:29,:35,:36,:40` (`src/grpc/authz.ts`), `:48-49` (`getAuthContext`), `:64-92` (flow; omits the 10 s tick and the 300 s backstop — findings row 2).
- `S/docs/context-constitution.md` CONFIG-1…CONFIG-12, gotchas and pointers cite `configServiceImpl.ts`, `authz.ts`, `index.ts`; CONFIG-5 (ts-proto string enums) has no subject in Go.
- `docs/context-constitution.md` rows PLAT-9, PLAT-13, PLAT-20, PLAT-21 and the copies rows `:92,:94`; `docs/context-constitution-findings.md:55` (agent tests outside the agent filter — Step 19 closes the config half) and `:66` (`peerDnsSans` copies).
- `docs/patterns/config-governance.md:110,133` (`authz.ts`) and 18 mentions of `configServiceImpl.ts` from `:194` on; `docker-build.md:11,:534`; `ci-overview.md:18,:24-25,:91`; `database.md:199-201`; `dry-guard-rail.md:80-85`; `inter-service-mtls.md:59`; `getting-started.md:166-172,:260`; `add-data-source.md:59,:129`; `ohlcv-lock-budget-tuning.md:90`; `digitalocean.md:436`; `.claude/skills/onboard/SKILL.md:168`.
- Path comments: `agent/app/client.py:2303`, `agent/app/scopes.py:5`, `indicators/app/maintenance/config_inventory.py:34`, `ui/e2e/fixtures/configKeys.ts:111`; references in `agent/docs/context-constitution.md:36`, `analysis/CLAUDE.md:317`, `analysis/docs/context-constitution.md:32`, `notify/docs/context-constitution.md:29`. The earlier ports edit many of these files: line numbers will have moved.
- Report format: `.claude/skills/sdd-qa/reference/defect-filing.md`. Model for the note: `docs/reports/2026-12-25-ledger-go-port-behavior-differences.md` (on `ccb967f`).

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. Re-grep before editing. Change only statements this feature made false: language, paths, commands, healthcheck form, CI job rows and their `×N` counts. History and Resolved entries keep their old paths. Mapping: `SCALAR_BOUNDS_REGISTRY` → `internal/rules/registry.go#ScalarBounds`; `CROSS_KEY_ORDERING` → `internal/rules/crosskey.go`; `authz.ts` → `internal/authz/authz.go`; `LIVENESS_TICK_MS`/`livenessTick` → `internal/feed/listener.go`.
2. `S/CLAUDE.md`: Role, Docker pattern, a Layout table in the ledger's form, the 10 s tick and 300 s backstop, `GOMEMLIMIT` note, `migration-checks/` and how to run them, test commands. Correct the UI path at `:21`. Keep invariants 1–7.
3. `S/docs/context-constitution.md`: re-point evidence; mark CONFIG-5 retired (ID kept); add rules only for what an editor would miss: "`feed.mu` stands in for an event loop — released only at I/O" (D-20); "the listener holds a pool connection, `DB_POOL_MAX=1` blocks boot" (D-10); "the version hash is JavaScript-exact, change `jsvalue` only with new Node vectors" (D-3); "one line per bound in `registry.go`: agent tests parse it" (D-16).
4. `S/docs/context-constitution-findings.md`: re-point open rows; close the "intervals undocumented" row; add the new reports.
5. Behavior note: FR-13 with every letter incl. any added by the Deviation Log, each with what a caller or operator observes and its basis (test, golden, probe, spec); under (g) the open check of the DigitalOcean managed-PostgreSQL certificate SAN; a closing section on pre-existing observations not changed by the port (emptied namespace keeps a stale snapshot; `SetConfig.version` is not a snapshot version).
6. Five defect reports with sidecar `open`, each with a reproduction from this feature's measurements: listener lost during the boot reload is never re-acquired (SEV-2; D-18, Step 9's Node run); unbounded per-subscriber queue (R-4, Step 18's bytes per change); one unparseable `int` row fails every read of its namespace (SEV-2; fact 1); `config.watch.terminated` counts a server failure twice (D-8); snapshots carry `trading_mode = -1` while the proto comment says always UNSPECIFIED (fact 3).
7. Repeat the SAN note and the merge-last constraint in the PR description.

**Verification**:
```bash
python3 scripts/check-context-map.py
node scripts/check-config-wiring.mjs --doc-check
python3 scripts/check-otel-produced-signals.py
npx --yes markdownlint-cli2 --config .markdownlint.yaml "CLAUDE.md" "services/xstockstrat-config/CLAUDE.md"
git grep -nE "configServiceImpl|xstockstrat-config/src" -- . ':!docs/roadmap' ':!docs/reports' ':!CHANGELOG.md' ':!context-scrubber-findings.md' ':!docs/repo-surveyor' ':!services/xstockstrat-config/acceptance' ':!services/xstockstrat-config/migrations' ':!scripts/config-heal'   # only Resolved/history rows; list the hits in context.md
grep -n "xstockstrat-config" CLAUDE.md | grep -i "node"                                              # no output
ls docs/reports/*config-go-port-behavior-differences.md; cat docs/reports/*-config-{listener-lost,watch-subscriber,unparseable-int,watch-terminated,snapshot-trading}*.status   # five times "open"
(cd services/xstockstrat-agent && ruff check . && ruff format --check .) && (cd services/xstockstrat-indicators && ruff check . && ruff format --check .)
```

---

### Step 22 — test: live verification (stack boot, keepalive, connection count, version equality)

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/internal/service/live_test.go` — create (skips unless `CONFIG_LIVE_ENDPOINT` is set)
- `docs/roadmap/features/396-config-go-port/context.md` — modify (commands and outputs)

**Reviewers**: Service owner — `xstockstrat-config` — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability

**Codebase Evidence**:
- `L/internal/service/live_test.go` (393 Step 17) is the template: `keepalive.ClientParameters{Time: 30s, Timeout: 10s, PermitWithoutStream: true}`, `WaitForStateChange(ctx180s, Ready)` must return false. grpc-go's default policy answers such pings with GOAWAY `too_many_pings`.
- `mtls.ClientConfig("xstockstrat-config")` pins the server name whatever host is dialed; `scripts/mtls-dev-env.sh:32` exports `CONFIG_MTLS_CERT`/`_KEY`.
- Snapshot log lines of the dependents: ledger `Config snapshot received` (`L/cmd/server/main.go:95`); the 90 s gate is `snapshotWaitTimeout` in every Go `watchcore.go`.
- D-17's rollout check: per-namespace × environment `GetConfig` versions captured on Node and equal on Go.

**TDD**: `N/A (live characterization; the behavior is implemented and pinned in Steps 9–14)`

**Covers**: `AC-21, AC-22, AC-25`

**Instructions**:
1. `live_test.go`: `TestLive_KeepaliveIdlePings` (AC-22, 180 s); `TestLive_TwoDatabaseConnections` (AC-21: `CONFIG_LIVE_APP_NAME` in `pg_stat_activity` with 3 subscribers, polled for 30 s, never above 2; the server under test gets the name from `DATABASE_URL`'s `application_name` parameter, `config-live`); `TestLive_VersionsMatch` (reads a JSON file of `namespace/env → version` and compares `GetConfig`). `t.Skip` only on a missing endpoint, `t.Fatal` on any other missing variable.
2. Version equality: `git worktree add --detach "$SCRATCH/node-base" 0db7a791`, `pnpm install --frozen-lockfile` and `pnpm run build` there, run that Node service on the migrated database and write every namespace × environment version to a scratch file; run the Go service on the same database and compare.
3. AC-25: with the Go config container (Step 19's image, unmodified or fallback form) start `xstockstrat-ledger`, `xstockstrat-portfolio` and `xstockstrat-indicators`; each logs its snapshot within 90 s and reports healthy (portfolio has no local compose healthcheck: use `/app/service healthcheck`). If images cannot be built here, start the three processes natively and record that.
4. In-container run at the selected limit (D-17): drive Step 18's scenario against a container with the chosen `--memory` and `GOMEMLIMIT`; no OOM kill. Mandatory: Step 19 does not pass without an image. (When FR-12 selected none, run it at `160m`.)
5. Paste every command and output into context.md. A `SKIP` is not evidence. Add a `## Post-merge rollout check` list there for the staging deploy: all twelve containers healthy; versions equal before and after; `GetSecret served` for marketdata, ingest, notify and ui; `config.listener_up` = 1; one staging write seen as a DELTA. Rollback is reverting the PR.

**Verification**:
```bash
# BUILD and LINT (§ Common commands), then:
(cd services/xstockstrat-config && GOWORK=off go test ./internal/service/ -run 'TestLive_' -count=1 -v | grep -c "^--- SKIP")   # 3 without the endpoint
export APP=config-live VERSIONS="$SCRATCH/node-versions.json"   # written by instruction 2
source scripts/mtls-dev-env.sh; export MTLS_CERT="$CONFIG_MTLS_CERT" MTLS_KEY="$CONFIG_MTLS_KEY"
docker compose exec xstockstrat-config /app/service healthcheck; echo "container healthcheck exit=$?"      # exit=0 (binary form when there is no image)
(cd services/xstockstrat-config && CONFIG_LIVE_ENDPOINT=127.0.0.1:50060 CONFIG_LIVE_APP_NAME="$APP" CONFIG_LIVE_VERSIONS="$VERSIONS" CONFIG_DB_TEST_URL="$CONFIG_DB_TEST_URL" \
  GRPC_GO_LOG_SEVERITY_LEVEL=error GOWORK=off go test ./internal/service/ -run 'TestLive_' -count=1 -v -timeout 400s | tee /dev/stderr | grep -c "^--- PASS")   # 3; no too_many_pings in the output
C=docs/roadmap/features/396-config-go-port/context.md
grep -c "PASS: TestLive_" "$C"                          # 3
grep -c "Config snapshot received" "$C"                 # >= 1: the AC-25 record
grep -c "OOMKilled=false" "$C"                          # >= 1: the in-container run at the selected limit
grep -c "^## Post-merge rollout check" "$C"             # 1
```

---

## Deviation Log

_Populated by /sdd-execute as implementation proceeds. The two entries below were found while writing this spec._

### SPEC-1 — counts corrected against the source (no behavior effect)

- The bounds registry holds 46 keys, not 60 (recon.md:23). The Node suite runs 482 cases; 407 (recon.md,
  design.md, D-15) counts source-level `it(`/`test(` calls. The steps use the measured numbers.
- `.do/app.yaml` and `.do/app.dev.yaml` are listed in FR-11 and recon as language-coupled; the config component
  contains nothing runtime-specific, so no step edits them.
- `.jscpd.json` (FR-11) needs no edit: it lists the `watchcore.go`/`pace.go` copies, and this service has neither.

### SPEC-2 — `LOG_LEVEL` is not read by the Go service (**decided: FR-13 letter (t)**)

- Node takes its log level from `LOG_LEVEL` (`S/src/services/logger.ts:35`, default `info`). The Go services
  log at INFO always, and no deployment file sets the variable. FR-13(b) covers the line shape, not the level,
  and FR-13 is closed: this is either a new letter (t) or code.
- Proposed: letter (t) "`LOG_LEVEL` is ignored; the level is INFO", decided at `/sdd-review impl-spec` and then
  added to product-spec FR-13. If the gate declines, Step 13 maps `LOG_LEVEL` to a `slog` level instead.
- **Gate (2026-12-25)**: letter (t) accepted by session under the operator's autonomy grant and added to
  product-spec FR-13. Basis: no deployment file sets `LOG_LEVEL`, and no Go service reads it. Step 13 adds no
  level mapping. Step 17's letter check already admits `t`.

### DEV-1 — Step 5: one secret-grant predicate instead of two

- **Spec**: `SecretGranted(c, namespace, key)` beside `SecretDenialReason`.
- **Actual**: only `Caller.SecretDenialReason`; a caller is granted iff it returns `""`. The parity property the
  spec asked Step 6 to test holds by construction. Step 6 pins all four reasons and every grant instead.
- **Disposition**: simplification, no behavior effect; approved by session under the operator's autonomy grant.

### DEV-2 — Step 6: `internal/testdata/pki.go` created here instead of Step 14

- **Reason**: Step 6's handshake test needs the CA/leaf minter; writing it twice would break C-13.
- **Also**: `value_test.go` was committed with Step 5 (staging slip); its content belongs to Step 6.
- **Disposition**: file moved one pair earlier; Steps 13–14 consume it.

### DEV-3 — Step 9: `feed.Conn` has one more method

- `Broken() bool`: a refused heartbeat with the connection still open is only logged, an error that ended the
  connection drops the session (`N:347-351` vs the pg client's `error`/`end` events); the interface needed a way to
  tell them apart. `lastVersion` is not a field: it is always the version of `last`.
- **Disposition**: within the step's intent, no behavior effect; approved by session under the autonomy grant.

### DEV-4 — Step 11: repository shape

- `ExactFlag`/`GlobalFlag` are one method, `SecretFlag(…, userID)`; `NotifyChanged` is `Announce`; `Text(err)` is not
  exported: every error the package returns already reads as the server's primary message and unwraps to the
  `PgError`. `Upsert` refuses a secret without ciphertext, so plaintext cannot reach `value_data` by a caller's slip.
- The snapshot reads leave out `description` and `default_value`, which nothing used (`N:504,523,546`).
- pgxpool applies its 2-minute connect timeout only while connecting; the value is set explicitly (FR-13(s)).
- **Disposition**: no behavior effect; approved by session under the autonomy grant.

### DEV-5 — Step 13: two small departures

- The health service is not set NOT_SERVING first: the port is bound only after the boot reload, so no probe can
  see an earlier state.
- `internal/rules/decision.go` changed outside the step's Files: `OrNull` is exported so that `GetSecret decrypt
  failed` logs `userId: null` for the global scope as Node does.
- **Disposition**: no behavior effect; approved by session under the autonomy grant.

### DEV-6 — Step 14: `cmd/server` has real-database tests

- `main_dbtest_test.go`: with a fake database `run` fails before it reaches the mTLS check, so "no `MTLS_CERT` → no
  bind" and "nothing answers until the values are loaded" need PostgreSQL. The DBTEST command and Step 19's
  `config-db-test` job therefore also run `./cmd/...`.
- `internal/testdata/pki.go` already exists (DEV-2).
- **Disposition**: test scope widened by one package; approved by session under the autonomy grant.

### DEV-7 — Step 15: what the transcripts hold and how they compare

- **Keys**: `{{run}}` starts namespaces and user ids, not keys. The version hashes keys, so prefixed keys would make every
  version run-dependent; unprefixed ones let 100+ versions compare literally.
- **Fixed namespaces**: `teardown` only names rows; the player saves and restores them itself, so no seed value is written
  down. An answered `SetConfig`/`GetSecret` on a fixed row is allowed when an earlier `sql` step set that row, which
  records the reconciliation poller's halt and the successful `GetSecret` calls. `only_keys` must name such rows too.
- **`changed_keys`** compares in order except on streams marked `any_order`, where it is sorted (duplicates still
  show). Which of several plain keys comes first is the physical row order (the query has no `ORDER BY`, in Node as in
  Go); it changed between replays of one recording. One stream with a single key of each kind pins the order.
- **`await`** has an `ending` form that records the stream's terminal status (letter a).
- **Letters**: (c) has no step. The database errors a client can cause (NUL bytes) are server-raised and read the same;
  the rest need a broken connection. Recorded: a, f, m, n, o, q.
- protobuf-go varies the white space in its error texts per build; the player normalizes it.
- **Not lettered, not reachable**: a row whose `updated_at` lies before 1970 with a fraction of a second has invalid
  negative nanos in Node's `ListKeys` and valid ones here. A trigger sets `updated_at` to `NOW()`.
- `internal/service/harness_test.go` (Step 14) gained `connect`, which the player shares.
- **Disposition**: format details within D-14/D-23; approved by session under the autonomy grant.

### DEV-8 — Step 17: five behaviors had no Go assertion

- Added to test files only; no Go production code changed: `config.last_reload_timestamp` moves on a reconnect; a
  reconnect attempt that fails gives its connection back, and the attempt that succeeds re-broadcasts
  (`internal/feed/listener_test.go`); a prefixed key is refused for the granted poller, for `create_key` and for a
  per-user target; an ungranted `x-internal-caller` is no author (`internal/rules/order_test.go`); a write that keeps
  the cross-key order passes from either side (`internal/rules/rules_test.go`). Six wrong variants each fail one of them.
- **Disposition**: the step provides for added tests; approved by session under the autonomy grant.

### DEV-9 — Steps 9 and 10: the DEBUG line of the 10 s re-send is dropped

- Node's `Re-sent last config payload` shows only with `LOG_LEVEL=debug`; the Go service always logs at INFO (letter t),
  so stdout never shows it. The shared OTLP log bridge does not filter by level, so the line would add about 8,640
  exported records a day. The line is removed; `TestTheLastPayloadIsSentAgainEveryTick` now fails on any log line.
- **Disposition**: covered by letter (t); approved by session under the autonomy grant.

### DEV-10 — Step 21: files beyond the step's list, and two instructions read against the code

- Also edited, one name each, because the renamed registry and grant lists made them false:
  `docs/runbooks/config-rollout.md`, `services/xstockstrat-portfolio/CLAUDE.md`,
  `services/xstockstrat-analysis/app/engine/job_graph.py` and `services/xstockstrat-trading/internal/testdata/caller_ids.go`
  (comments only). `services/xstockstrat-ingest/app/config/watcher.py:16` has the same stale name and is left alone: the
  ingest port replaces that file.
- `docs/runbooks/ohlcv-lock-budget-tuning.md` needs no edit: it names the service, not its language.
- The 10 s tick lives in `internal/feed/feed.go`, not in `listener.go` as the mapping says; the docs cite `feed.go`.
- Seeded key descriptions that say `SCALAR_BOUNDS_REGISTRY` (and `services/xstockstrat-analysis/CLAUDE.md`, which mirrors
  them) stay: the text is stored data, changed only by a migration.
- **Disposition**: documentation accuracy, no behavior effect; approved by session under the autonomy grant.

### DEV-11 — C-16 promotion found an unlettered difference: the telemetry startup line

- `@AC-1 @regression @feature-329` lists `xstockstrat-config`: its startup log names the effective export endpoint. The Go
  service wrote no such line, and `ported-cases.tsv` had marked the two Node cases `not-applicable` with a wrong reason
  ("Node and Python services only"; config is a row of that table). By FR-13 this was a defect of the port, not a
  difference to list.
- Fixed in `services/xstockstrat-config/internal/telemetry/otel.go#Init` with Node's text; RED then GREEN in
  `TestStartupLineNamesTheExportEndpoint`. The two rows are now `ported`.
- A comparison of every log message followed. Five texts differ and are recorded under letter (b) in the behavior note:
  the broadcast and re-send lines (values moved to fields), `Fatal error`, and two telemetry warnings from the shared Go
  copies. No repository query, alert or dashboard matches them.
- **Disposition**: fixed; letter (b) made precise; approved by session under the autonomy grant.

### DEV-12 — merge of main-dev with feature 399

- `internal/telemetry/logbridge.go` and `logbridge_test.go` are taken from the ledger so that the copy group stays
  identical: records below INFO no longer reach the OTLP pipeline. DEV-9 stands (the line would never be written).
- `docs/runbooks/infra-cost-reduction.md` and `docs/setup/digitalocean.md` quote the Go service's memory beside the Node
  profile added by that feature.
- **Disposition**: merge follow-up; approved by session under the autonomy grant.
