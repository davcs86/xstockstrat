# Implementation Spec: ingest-go-port

**Status**: `in-progress`
**Created**: 2026-12-25
**Feature**: `docs/roadmap/features/397-ingest-go-port/feature.md`
**Total Steps**: 21
**Feature Branch**: `claude/ingest-go-port-1798181445`

Paths: `I/` = `services/xstockstrat-ingest`, `S` = `I/app/handlers/servicer.py`, `P/` =
`services/xstockstrat-portfolio`, `L/` = `services/xstockstrat-ledger` (Go since #1718), `M/` =
`services/xstockstrat-marketdata`, `Tr/` = `services/xstockstrat-trading`. Lines were read on
`claude/ingest-go-port-1798181445@b99b275` (`origin/main-dev@a2fca28`, 0 behind). `BASE` = `a2fca28`:
its Python sources are the reference implementation.

---

## Execution Summary

The Go service is built bottom-up **beside** the Python sources (Steps 1–14), each `service` step
followed by its `test` step; the Python service stays the deployed, CI-covered implementation. Step 15
records golden transcripts from Python and replays them against Go. Step 16 gives every Python test a
disposition. Step 17 selects the memory pair. Steps 18+19 are the atomic cutover. Step 20 updates docs
and files reports. Step 21 is the live verification before the PR is merged.

**Consumer surface (C-14): None — internal/platform-only.** The gRPC contract is unchanged, so no UI
or agent step exists; the agent and UI files touched in Step 19 are tests that read ingest files.

No proto, migration or config-key change. The eleven `ingest` keys keep their per-use reads (F-07).

### Scenario Coverage (C-15)

| Scenario | Steps | Scenario | Steps |
|---|---|---|---|
| AC-1 | 10, 14 | AC-12 | 6, 15 |
| AC-2 | 8, 14 | AC-13 | 12, 15 |
| AC-3 | 10, 14 | AC-14 | 12, 15 |
| AC-4 | 8, 14 | AC-15 | 2, 14, 18 (healthcheck in the container), 21 |
| AC-5 | 10, 14 | AC-16 | 19 |
| AC-6 | 10, 12, 14 | AC-17 | 15 |
| AC-7 | 6, 14 | AC-18 | 12, 14 |
| AC-8 | 10, 14, 15 | AC-19 | 17 (measurement evidence, not a test step) |
| AC-9 | 6 | AC-20 | 14 |
| AC-10 | 12, 15 | AC-21 | 12, 14 |
| AC-11 | 12, 14, 15 | AC-22 | 12, 15 |

## Common commands

A wildcard under `I/internal/` or `I/cmd/` in a `**Files**` list means new files in that directory
created by that step. COVERAGE passes when the printed total is at least 40.0%.

```bash
# BUILD
(cd services/xstockstrat-ingest && GOWORK=off go build ./... && GOWORK=off go vet ./... && GOWORK=off go vet -tags dbtest ./...)
# LINT (ci.yml go-lint)
(cd services/xstockstrat-ingest && GOWORK=off golangci-lint run --modules-download-mode=mod)
# COVERAGE (ci.yml go-lint); total must be >= 40.0%
(cd services/xstockstrat-ingest \
  && COVERPKGS=$(GOWORK=off go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') \
  && GOWORK=off go test ./... -race -count=1 -coverprofile=/tmp/ingest-cover.out -covermode=atomic -coverpkg="${COVERPKGS}" \
  && GOWORK=off go tool cover -func=/tmp/ingest-cover.out | grep "^total:")
# DBTEST — CI=true turns an unset URL into a failure, never a skip
(cd services/xstockstrat-ingest && CI=true GOWORK=off go test -tags dbtest -race -count=1 -p 1 ./internal/repository/... ./cmd/server/...)
# PYTHON — must stay green while both implementations share the directory (Steps 1-17)
(cd services/xstockstrat-ingest && uv run ruff check . && uv run pytest -q)
# GATES
python3 scripts/check-watcher-copies.py && node scripts/check-config-wiring.mjs --final && python3 scripts/check-otel-produced-signals.py
```

`INGEST_DB_TEST_URL` names a TimescaleDB migrated by `scripts/db-migrate.sh`. The dbtest suites reset
the `ingest` tables between tests, so the URL must never name a shared database.

**Python-generated values.** Every expected value that comes from the Python runtime is produced by
running the functions of `BASE` on Python 3.13 (the image's version, `I/Dockerfile:1`) and committed as
JSON under `I/internal/testdata/vectors/` with a `provenance` object. The generators are session tooling
and are never committed (D-16, D-26).

## Step Dependencies

- Step 2 covers 1, 4 covers 3, 6 covers 5, 8 covers 7, 10 covers 9, 12 covers 11, 14 covers 13.
- **Each of those pairs lands together** (`reference/step-constraints.md` §C: the test references symbols
  the paired step creates). The tests are written first and run red against stubs; one commit per pair.
- Step 3 → 5, 11 (`pycompat` values); 5 → 9, 11 (row and chunk types); 7 → 13; 9 → 13; 11 → 13.
- Step 11 adds the config reads made outside `internal/config`; Step 1 registers `config.go`'s. An
  unregistered Go read fails `check-config-wiring.mjs --final`.
- Step 15 requires 13 and the Python sources unchanged since `BASE`; 16 requires 2–15; 17 requires 13.
- **Steps 18+19 land together**: 18 deletes files that the CI matrices, registries and other services'
  tests in 19 reference.
- `check-context-map.py` first covers the deleted sources in Step 20: the branch is not pushed between
  the cutover commit and Step 20.
- Step 19's CI edits are the first time the Go jobs run in CI; until then the Common commands stand in.

---

### Step 1 — service: Go module, shared copies, config and telemetry core

**Status**: `done`
**Service**: `xstockstrat-ingest`
**Files**:
- `I/go.mod`, `I/go.sum`, `I/.golangci.yml` — create
- `I/internal/mtls/mtls.go`, `I/internal/config/watchcore.go`, `I/internal/middleware/propagation.go`, `I/internal/telemetry/{shutdown,logbridge,hostlabel,client}.go` — create (byte-identical copies)
- `I/internal/config/config.go`, `I/internal/telemetry/otel.go` — create
- `go.work` — modify
- `scripts/check-watcher-copies.py`, `scripts/config-wiring.json`, `.jscpd.json`, `.github/workflows/ci.yml` (config-wiring filter only) — modify

**Reviewers**: Service owner `xstockstrat-ingest` — signal normalization correctness, idempotent ingestion, newsletter source schema stability

**Codebase Evidence**:
- Copies exist and match by hash: `P/internal/mtls/mtls.go`, `P/internal/config/watchcore.go`, `P/internal/telemetry/{shutdown,logbridge,hostlabel,client}.go`, `P/internal/middleware/propagation.go` (md5 equal across siblings, this session).
- Per-service telemetry core: `P/internal/telemetry/otel.go:37-353`; Python instruments: `I/app/telemetry.py:20-23,401-488`.
- Config wrapper: `P/internal/config/config.go:44-99`; secret resolver: `M/internal/config/config.go:99-118`; Python getters: `I/app/config/watcher.py:21-145`.
- Copy group `go`: `scripts/check-watcher-copies.py:14-19`; ingest is in `py` `:22` and `py-limits` `:28` (stays until Step 18, D-28).

**Lands with**: `Step 2`
**TDD**: `red-green required`
**Covers**: `—`

**Instructions**:
- Module `github.com/xstockstrat/ingest`, Go 1.27.0, same direct versions as `P/go.mod`, `replace github.com/xstockstrat/contracts => ../../packages/proto`. No `connect`.
- `config.go`: `LoadFromEnv` (`GRPC_PORT` 50055, `CONFIG_/MARKETDATA_/LEDGER_/NOTIFY_ENDPOINT` defaults of `I/app/main.py:31-36`, `DATABASE_URL`, `APPLICATION_ENV` default `development`); `Watcher` with `ClientId` `ingest-<pid>` (D-9); one method per key with the defaults and zero handling of the product-spec table, the eight clamped keys through one `intPositive(w, key, def)`; `ResolveSecret(ctx, key, userID, timeout)` sending only `x-internal-caller: ingest` and mapping DEADLINE_EXCEEDED to `GetSecret deadline exceeded after <float text>s`; `SplitCredentialsRef` on the first dot; `MustSnapshotWatcher` as in `P/`.
- `otel.go`: default service name `ingest`; label keys `outcome`, `stage`, `reason`, `path`, `service`; loops `mcp_client`, `webhook_handoff`; the six instruments; `DurationBucketsS` (23 values); `deployment.environment` defaults to `development`; an INFO-floor wrapper so `slog.Debug` is never exported (D-19).
- Register `I/internal/config/config.go:w` → `ingest` and the `intPositive` forwarder in `config-wiring.json`; add the `watchcore.go` path to the `go` group, `.jscpd.json` and the ci.yml config-wiring filter.

**Verification**: BUILD, LINT, GATES, PYTHON; `md5sum` of each copy equals `P/`'s.

---

### Step 2 — test: config, mTLS, telemetry and middleware suites

**Status**: `done`
**Service**: `xstockstrat-ingest`
**Files**:
- `I/internal/config/{config,watchcore,dial}_test.go`, `I/internal/mtls/mtls_test.go`, `I/internal/middleware/propagation_test.go`, `I/internal/telemetry/{otel,hostlabel,shutdown,client,instruments}_test.go` — create

**Reviewers**: Service owner `xstockstrat-ingest`

**Codebase Evidence**: sibling suites `L/internal/{config,mtls,telemetry}/*_test.go`, `P/internal/telemetry/client_test.go`; Python cases `I/tests/{test_config_watcher,test_config_read_classification,test_mtls,test_telemetry*}.py`; `scripts/testdata/rpc-status-vectors.json`.

**Lands with**: `Step 1`
**TDD**: `red-green required`
**Covers**: `AC-15`

**Instructions**: Port the sibling suites. Add: key defaults and stored-zero classes per key; the read-classification guard (every `intPositive` key and every plain `GetInt` key listed in the test, disjoint, D-17); prefixed-key rejection by `MustSnapshotWatcher`; secret deadline text and headers; label allow-list and at most 8 loops; DEBUG not exported.

**Verification**: COVERAGE, LINT.

---

### Step 3 — service: Python-runtime semantics (`internal/pycompat`)

**Status**: `done`
**Service**: `xstockstrat-ingest`
**Files**:
- `I/internal/pycompat/{int,text,float,time,json,status,rows}.go` — create
- `I/go.mod`, `I/go.sum` — modify (`golang.org/x/text` direct)

**Reviewers**: Service owner `xstockstrat-ingest`

**Codebase Evidence**: `int()` `S:433,1224,1607`; `strip` `signal_sources.py#normalize_extraction_instructions`; `upper` `S:1392,1573`; `!r` `S:563`, `signal_sources.py#validate_config_json`, `sorted(...)` lists `S:1797,1805`, `mcp_client_loop.py:48`; `isoformat` `webhook_handoff_loop.py#_iso`; `fromisoformat` `mcp_client_loop.py#_parse_ts`; `json.dumps` `S:773,878,1197`; csv/json counts `S:1298-1310`.

**Lands with**: `Step 4`
**TDD**: `red-green required`
**Covers**: `—`

**Instructions**: Exported, dependency-free functions: `ParseInt` (ASCII digits, sign, underscores, surrounding Unicode whitespace, 4300-digit limit → `*big.Int`), `Strip`, `Upper`, `Repr`, `ReprList`, `FloatText`, `DecimalText` (exact expansion for NUMERIC), `ISOFormat`, `ParseTimestamp` (three outcomes: value, none, out-of-range error), `StatusName`, `CSVRows`, `JSONRows`. A JSON value model — nil, bool, string, `Int`, float64, `[]any`, `*Object` (ordered, last duplicate wins in first position) — with `Decode` (accepts `NaN`, `Infinity`, `-Infinity`; rejects a BOM and control characters; keeps a lone surrogate as an invalid UTF-8 sequence so the protobuf build refuses it), `Encode` (Python float text), `Truthy`, `ReprValue`, `FromStruct` (NaN/Inf error), `ToStruct`, `FromSDK` (`map[string]any` with `json.Number`).

**Verification**: BUILD, LINT.

---

### Step 4 — test: `pycompat` against Python-generated vectors

**Status**: `done`
**Service**: `xstockstrat-ingest`
**Files**:
- `I/internal/testdata/vectors/{pyint,isspace,upper,repr,floatrepr,isoformat,statusnames,truthy,parsets,normalize}.json`, `I/internal/testdata/vectors.go` — create
- `I/internal/pycompat/*_test.go` — create

**Reviewers**: Service owner `xstockstrat-ingest`

**Codebase Evidence**: Step 3's sources; design D-16, R-14.

**Lands with**: `Step 3`
**TDD**: `red-green required`
**Covers**: `—`

**Instructions**: One table test per vector file. Lettered exclusions are explicit in the test: FR-10(r) non-ASCII digits, UTF-16/32 JSON, and upper-casing only over code points assigned in both tables. Decoder error texts are not compared (FR-10(b)).

**Verification**: COVERAGE, LINT.

---

### Step 5 — service: pure domain logic (`backfill` planner/results/limiter, `sources`, `poller` parsing)

**Status**: `done`
**Service**: `xstockstrat-ingest`
**Files**:
- `I/internal/backfill/{plan,results,limiter,cancel,request,job}.go` — create
- `I/internal/sources/{validate,health,row,merge,template}.go` — create
- `I/internal/poller/{result,extract,signal}.go` — create

**Reviewers**: Service owner `xstockstrat-ingest`

**Codebase Evidence**: planner `backfill_chunks.py:24-95`; results `S:308-352`; limiter `live_limits.py:12-52`; denial `S:438-478`; timeframe `S:257-292`; job mapping `S:355-386`; validation and health `signal_sources.py:14-35,255-345`; source/template mapping `S:173-240`; conflict rule `S:1729-1740`; result selection and extractor `mcp_client_loop.py:38-115`, `extractors/mcp_client.py`.

**Lands with**: `Step 6`
**TDD**: `red-green required`
**Covers**: `—`

**Instructions**: Port each function with its literals unchanged. `Limiter`: FIFO waiters, limit re-read per admission, `Wake` admits while a slot is free, `Acquire(ctx)` removes its waiter on cancellation. `CancelSet`: `Has`, `Add`, `Take`. The stored results type keeps chunk and symbol order. Row structs (`JobRow`, `ChunkRow`, `SourceRow`, `TemplateRow`) live here and are proto-free; proto conversion is a function beside them (INGEST-1).

**Verification**: BUILD, LINT.

---

### Step 6 — test: pure domain logic against vectors

**Status**: `done`
**Service**: `xstockstrat-ingest`
**Files**:
- `I/internal/testdata/vectors/{planner,symbolresults,sources,mcpresult,requests,mapping}.json` — create
- `I/internal/{backfill,sources,poller}/*_test.go` — create

**Reviewers**: Service owner `xstockstrat-ingest`

**Codebase Evidence**: `I/tests/{test_backfill_chunks,test_live_limits,test_signal_sources,test_source_health,test_extraction_instructions,test_mcp_client_extractor}.py`; fixture `I/tests/fixtures/self_serve_denial.json`.

**Lands with**: `Step 5`
**TDD**: `red-green required`
**Covers**: `AC-7, AC-9, AC-12`

**Instructions**: Table tests over the vectors, plus: the denial token list, prefix and suffix equal the shared fixture file; AC-9's literal 7 chunks and 393; limiter grow, shrink, FIFO and cancelled-waiter cases under `-race`.

**Verification**: COVERAGE, LINT.

---

### Step 7 — service: identity, authorization and error mapping

**Status**: `done`
**Service**: `xstockstrat-ingest`
**Files**:
- `I/internal/authz/{owner,admin,peer}.go` — create
- `I/internal/middleware/{collapse,errors}.go` — create

**Reviewers**: Service owner `xstockstrat-ingest`

**Codebase Evidence**: `S:120-147,422-436,488-513`; `I/app/peer_identity.py`; peer SAN `M/internal/service/authz.go:34-67`; status rule D-31; `I/app/telemetry.py:110-211`.

**Lands with**: `Step 8`
**TDD**: `red-green required`
**Covers**: `—`

**Instructions**: `authz`: a policy per `IngestService` method (owner-scoped or open), an unlisted method refused with PERMISSION_DENIED; `ResolveOwner`, `HasAdminScope` (`ParseInt`, `& 0x04`), `ForeignOwner`, `system` grants with the exact SAN; an interceptor that puts the owner in the context. `middleware`: `Collapse` (four headers to their last value), `Error{Code, Message}` with `Errorf`, `MapErrors` per D-31. Both the first and last interceptor act only on `/xstockstrat.ingest.v1.IngestService/`.

**Verification**: BUILD, LINT.

---

### Step 8 — test: identity, authorization and error mapping

**Status**: `done`
**Service**: `xstockstrat-ingest`
**Files**:
- `I/internal/authz/*_test.go`, `I/internal/middleware/{collapse,errors}_test.go` — create

**Reviewers**: Service owner `xstockstrat-ingest`

**Codebase Evidence**: `I/tests/{test_owner_scoped_completeness,test_signal_ownership,test_peer_identity_spike}.py`; `scripts/testdata/rpc-status-vectors.json`.

**Lands with**: `Step 7`
**TDD**: `red-green required`
**Covers**: `AC-2, AC-4`

**Instructions**: Descriptor walk (every method has a policy; the open set equals the five of `test_owner_scoped_completeness.py`); grant table; real-mTLS handshake with the analysis SAN and with another SAN; duplicate headers authorize and forward the same value; D-31 precedence table; one behavior per `python` status vector, an unmapped name fails; unhandled errors and panics logged once at ERROR.

**Verification**: COVERAGE, LINT.

---

### Step 9 — service: repository (pgx)

**Status**: `done`
**Service**: `xstockstrat-ingest`
**Files**:
- `I/internal/repository/{pool,jobs,chunks,sources,templates,signals,errors}.go` — create

**Reviewers**: Service owner `xstockstrat-ingest`

**Codebase Evidence**: SQL in `I/app/repositories/*.py` and `S:605-616,1374-1469,1551-1624,1892-1928`; pool `P/internal/repository/pool.go:18-35`; advisory lock in a transaction `P/internal/repository/fill_apply_repo.go:118`; column types recon § Codebase Map.

**Lands with**: `Step 10`
**TDD**: `red-green required`
**Covers**: `—`

**Instructions**: One method per Python function, same statement text apart from named columns, `::jsonb`/`::numeric` casts where exec mode needs a type, and `UPDATE` column lists built from a typed `JobUpdate` in a fixed order (INGEST-2: no column name comes from input). `NewPool` = the sibling pool. Transactions: `InsertSelfServe` (lock, active check, insert), `InsertSignal` (insert, claim; rollback on a claim miss, then lookup through the pool), `RegisterSource` (slug lock, a caller-supplied check over the holders, insert, optional origin stamp). Nil slices bind as empty arrays. Times truncate to microseconds. `ConnectError` is replaced by its cause (D-33); unique violations are exposed as `ErrTemplateExists`.

**Verification**: BUILD, LINT.

---

### Step 10 — test: repository unit and real-Postgres suites

**Status**: `done`
**Service**: `xstockstrat-ingest`
**Files**:
- `I/internal/repository/*_test.go`, `I/internal/repository/*_dbtest_test.go`, `I/internal/testdata/{dbreset,rows}.go` — create

**Reviewers**: Service owner `xstockstrat-ingest`

**Codebase Evidence**: `L/internal/repository/dbtest_helpers_test.go`; `I/tests/{test_backfill_jobs,test_backfill_chunks,test_signal_sources,test_source_templates,test_seed_source_templates}.py`.

**Lands with**: `Step 9`
**TDD**: `red-green required`
**Covers**: `AC-1, AC-3, AC-5, AC-6, AC-8`

**Instructions**: `pgxmock` for error branches. `dbtest` runs every statement through `forEachExecMode` (default and `DB_PGBOUNCER=true`): NUMERIC rounding against values recorded from asyncpg, jsonb text round-trip, empty arrays, dedup hit/miss/expiry/window 0, concurrent duplicate claims (one row), concurrent self-serve inserts (one job), concurrent registers of one slug, offset and UUID range errors, update column order, seeded system templates.

**Verification**: COVERAGE, LINT, DBTEST (repository).

---

### Step 11 — service: signal core, backfill engine, hand-off and poll loops

**Status**: `done`
**Service**: `xstockstrat-ingest`
**Files**:
- `I/internal/lifecycle/lifecycle.go` — create (job context, guard)
- `I/internal/signals/ingest.go`, `I/internal/backfill/engine.go`, `I/internal/backfill/events.go`, `I/internal/handoff/{loop,request}.go`, `I/internal/poller/{loop,client}.go` — create
- `I/go.mod`, `I/go.sum` — modify (`github.com/modelcontextprotocol/go-sdk` v1.9.1)
- `scripts/config-wiring.json` — modify when a read lands outside `config.go`

**Reviewers**: Service owner `xstockstrat-ingest`

**Codebase Evidence**: `S:642-740,742-1201,1346-1539`; `mcp_client_loop.py:118-241`; `webhook_handoff_loop.py`; `mcp_client.py:38-67`; go-sdk `mcp/client.go:315-380`, `mcp/streamable.go:2154-2200`.

**Lands with**: `Step 12`
**TDD**: `red-green required`
**Covers**: `—`

**Instructions**: Implement D-2…D-6, D-22, D-23, D-15, D-27, D-32. `Engine`: `Start`, `Resume`, `Cancel`, `Wait`; the clock, sleep and id source are injected. Log, event, alert and payload texts are copied from the Python lines. `handoff.Loop`: `Wake`, `Run`, `RunCycle`. `poller.Loop`: `Run` (sleep first), `RunCycle`; `Client.Fetch` opens one session. No package here calls `context.Background` or `context.WithoutCancel` except `lifecycle`. Headers (C-03, D-8): request-born jobs keep the request's trio through the job context and the propagation interceptor; resumes and both loops send only a fresh `x-trace-id`; `GetSecret` sends only `x-internal-caller`.

**Verification**: BUILD, LINT, GATES.

---

### Step 12 — test: signal core, engine and loops

**Status**: `done`
**Service**: `xstockstrat-ingest`
**Files**:
- `I/internal/{lifecycle,signals,backfill,handoff,poller}/*_test.go`, `I/internal/testdata/fakes.go` — create

**Reviewers**: Service owner `xstockstrat-ingest`

**Codebase Evidence**: `I/tests/{test_ingest_servicer,test_cancel_backfill,test_mcp_client_loop,test_mcp_client,test_webhook_handoff_loop,test_ingest_telemetry}.py`.

**Lands with**: `Step 11`
**TDD**: `red-green required`
**Covers**: `AC-6, AC-10, AC-11, AC-13, AC-14, AC-18, AC-21, AC-22`

**Instructions**: Fakes for the store and peers record calls in one ordered log. Cases: every engine path of the Python suite; injected panic at each of the six levels; lifecycle cancelled mid-chunk writes nothing more; request cancelled during the `queued` append leaves QUEUED; a derived timeout is not a shutdown; first chunk error returns while siblings finish; retry sequence 2, 4, 8 s and INVALID_ARGUMENT; marker before alert; loops under `testing/synctest`. MCP: interop against a Go SDK server and raw HTTP servers (202 or silence for unknown methods, 401, redirect off-origin, NaN envelope, `null` and list `structuredContent`), exactly one `Authorization` header, no endpoint URL in errors. A source scan enforces the context rule and the single swallow helper (D-23).

**Verification**: COVERAGE, LINT.

---

### Step 13 — service: RPC handlers and process entrypoint

**Status**: `done`
**Service**: `xstockstrat-ingest`
**Files**:
- `I/internal/service/{service,backfill,signals,sources,templates,normalize,audit}.go` — create
- `I/cmd/server/{main,app}.go` — create

**Reviewers**: Service owner `xstockstrat-ingest`

**Codebase Evidence**: handlers `S:525-603,1203-1344,1541-2043`; `I/app/admin_audit.py`; boot `I/app/main.py:42-151`; `L/cmd/server/main.go:31-168`.

**Lands with**: `Step 14`
**TDD**: `red-green required`
**Covers**: `—`

**Instructions**: One method per RPC, check order and literals unchanged. The constant and its use are written as `callbackURLUnvalidatedDetail = "callback_url could not be validated; no job was created"` and `codes.Unavailable, callbackURLUnvalidatedDetail` so Step 19's agent test can pin them. `audit`: 1 + K events, at most 4 in flight, more than 100 owners refused. `app.go` wires pool, dials (mTLS, propagation, `ClientStatsHandler`, no client keepalive), services and loops for both `main` and the golden replay. `main.go`: D-20 boot order, 60 s pool ping, D-22 shutdown under 9 s, gzip codec, reflection, health, `healthcheck` subcommand.

**Verification**: BUILD, LINT, GATES.

---

### Step 14 — test: handlers over the wire, boot and shutdown

**Status**: `done`
**Service**: `xstockstrat-ingest`
**Files**:
- `I/internal/service/*_test.go`, `I/cmd/server/*_test.go`, `I/cmd/server/*_dbtest_test.go` — create

**Reviewers**: Service owner `xstockstrat-ingest`

**Codebase Evidence**: `L/internal/service/harness_test.go`, `L/cmd/server/main_test.go`; `I/tests/{test_ingest_servicer,test_signal_ownership,test_source_templates,test_extraction_instructions}.py`.

**Lands with**: `Step 13`
**TDD**: `red-green required`
**Covers**: `AC-1, AC-2, AC-3, AC-4, AC-5, AC-6, AC-7, AC-8, AC-11, AC-15, AC-18, AC-20, AC-21`

**Instructions**: bufconn harness with the production interceptor chain. Every status literal of the servicer is asserted once. Propagation test on every stub for RPC, background-job, resume and loop paths. Cancel `QuerySignals`, `IngestSignal` and `TriggerBackfill` mid-call. Boot: missing mTLS exits before binding; no bind before the snapshot; idle client pings are not answered with GOAWAY (short enforcement test); health and reflection list. dbtest through `app`: SIGTERM mid-chunk leaves job and chunk RUNNING; reconcile and resume at boot.

**Verification**: COVERAGE, LINT, DBTEST.

---

### Step 15 — test: golden transcripts recorded from Python, replayed against Go

**Status**: `done`
**Service**: `xstockstrat-ingest`
**Files**:
- `I/internal/testdata/golden/*.json` — create
- `I/cmd/server/golden_{compare,replay_dbtest}_test.go`, `I/cmd/server/golden_compare_unit_test.go` — create

**Reviewers**: Service owner `xstockstrat-ingest`

**Codebase Evidence**: `L/internal/service/golden_compare_test.go:34-140`; design D-18, D-26.

**TDD**: `N/A (parity evidence: the comparator has its own red cases; the replay is green only when both implementations agree)`
**Covers**: `AC-8, AC-10, AC-11, AC-12, AC-13, AC-14, AC-17, AC-22`

**Instructions**: Record with session tooling running `app.main.serve()` of `BASE` against scripted peers. Each scenario resets the `ingest` tables, so ids start at 1 and only UUIDs and server times need symbols. Scenario files cover all 12 RPCs (a descriptor walk fails otherwise), backfill success/partial/failed/gaps-only/fundamentals, cancel, restart, hand-off outcomes, poll outcomes and error statuses. A `go` override names its FR-10 letter and is accepted only where the recorded value is exception text or the letter's own field. Record Python's decoded output for rows Go wrote (AC-8, AC-12) and pin Go's exact `jsonb::text`.

**Verification**: DBTEST; COVERAGE; the comparator's unit test proves a changed literal, order, header or row fails.

---

### Step 16 — docs: ported-case ledger

**Status**: `done`
**Service**: `docs/roadmap/features/397-ingest-go-port/`
**Files**:
- `docs/roadmap/features/397-ingest-go-port/ported-cases.tsv` — create
- `I/internal/**/*_test.go`, `I/cmd/server/*_test.go` — modify (tests for cases found uncovered)

**Reviewers**: none

**Codebase Evidence**: 487 test functions under `I/tests/` (recon); format `docs/roadmap/features/393-ledger-go-port/ported-cases.tsv`.

**TDD**: `red-green required` for each added test
**Covers**: `—`

**Instructions**: One row per Python test function: `ported` with the Go test name, `changed:<letter>`, or `not-applicable:<reason>`. Named Go tests must exist. A case with no Go test gets one in this step; none is dropped silently.

**Verification**: COVERAGE, and
```bash
F=docs/roadmap/features/397-ingest-go-port/ported-cases.tsv; I=services/xstockstrat-ingest
diff <(grep -rhoE '^ *(async )?def test_\w+' $I/tests/*.py | sed -E 's/.*def //' | sort) <(tail -n +2 $F | cut -f2 | sort)
tail -n +2 $F | cut -f4 | tr ',' '\n' | sed 's/^ *//; s#/.*##' | grep '^Test' | sort -u | while read t; do grep -rqE "^func $t\(" $I/internal $I/cmd || echo "missing $t"; done
```
Both print nothing.

---

### Step 17 — docs: memory measurement and limit selection

**Status**: `done`
**Service**: `docs/roadmap/features/397-ingest-go-port/`
**Files**:
- `docs/roadmap/features/397-ingest-go-port/{product-spec.md,acceptance.feature}` — modify (selected pair)

**Reviewers**: none

**Codebase Evidence**: product-spec FR-12; design D-21; ledger precedent 128m/96MiB (`deploy/homelab/compose.yml`).

**TDD**: `N/A (measurement)`
**Covers**: `AC-19`

**Instructions**: Run the D-21 load against the native binary at each candidate `GOMEMLIMIT`; record `VmHWM` and idle `VmRSS` for Go and Python in `context.md`. Apply the FR-12 rule as written: ≤ 80 MiB → `96m`/`72MiB`; ≤ 108 MiB → `128m`/`96MiB`; above → stop and report.

**Verification**: `grep -E 'VmHWM|VmRSS' /proc/<pid>/status` after the 5-minute load and after 60 s idle, for each candidate; the peak is at or below 81920 kB (`96m`) or 110592 kB (`128m`). The table is in `context.md`; FR-12 and AC-16 carry the selected literals.

---

### Step 18 — service: atomic cutover — sources and runtime

**Status**: `done`
**Service**: `xstockstrat-ingest`
**Files**:
- `I/app/` (every file), `I/tests/*.py` (27 test files, `conftest.py`, `_helpers.py`, `__init__.py`), `I/pyproject.toml`, `I/uv.lock`, `I/.python-version`, `I/.pre-commit-config.yaml` — delete (the last replaced by the Go sibling's)
- `I/tests/fixtures/self_serve_denial.json` — keep in place
- `I/Dockerfile` — modify (replace with `P/Dockerfile`'s pattern, port 50055)
- `docker-compose.yml`, `deploy/homelab/compose.yml`, `deploy/homelab/render-assert.jq`, `.do/app.yaml`, `.do/app.dev.yaml` — modify

**Reviewers**: Service owner `xstockstrat-ingest`; Platform Lead — service registry consistency

**Codebase Evidence**: `docker-compose.yml:333-369`; `deploy/homelab/compose.yml:202-226`; `render-assert.jq:6` and its ledger assertion; `.do/app.yaml:234`, `.do/app.dev.yaml:235`; `P/Dockerfile`.

**Lands with**: `Step 19`
**TDD**: `N/A (removal and deployment wiring; behavior is pinned by Steps 2–15)`
**Covers**: `AC-15`

**Instructions**: Both compose files: healthcheck `["CMD","/app/service","healthcheck"]`, remove `WAIT_FOR` (and `MALLOC_ARENA_MAX`); homelab gets the Step 17 pair, asserted in `render-assert.jq` like the ledger's. `.do`: remove `WAIT_FOR`. Everything else in the blocks is unchanged.

**Verification**:
```bash
docker compose build xstockstrat-ingest && docker compose up -d --wait xstockstrat-ingest
docker compose exec xstockstrat-ingest /app/service healthcheck; echo "exit $?"   # 0
docker compose config -q
python3 -m pytest scripts/tests/test_homelab_release_env.py -q
```
Fallback where image builds cannot reach the Go module proxy (this sandbox): the same Dockerfile with
`RUN go mod download` replaced by a copy of the module cache and `GOPROXY=off`, started with the
repository's healthcheck stanza; record the substitution in `context.md`. The first build of the
unmodified Dockerfile is then the post-merge `Deploy dev` run.

---

### Step 19 — test: atomic cutover — CI, registries and cross-service guards

**Status**: `done`
**Service**: `xstockstrat-ingest`, `xstockstrat-agent`, repository tooling
**Files**:
- `.github/workflows/ci.yml` — modify (agent filter; `go-lint` `if` and matrix row; `python-lint` and `python-test` rows and `if`; new `ingest-db-test`; `ci-gate` needs and echo)
- `scripts/{check-watcher-copies.py,config-wiring.json,bootstrap.py}`, `scripts/tests/{test_bootstrap.py,test_homelab_release_env.py}` — modify
- `.jscpd.json`, `.gitleaks.toml`, `packages/otel/produced-signals.tsv`, `xstockstrat.code-workspace` — modify
- `scripts/db-migrate.sh`, `scripts/migration-assertions/webhook-fanout-callback.sql` — modify (comments)
- `services/xstockstrat-{indicators,analysis,agent}/app/config/watch_core.py`, `services/xstockstrat-{indicators,analysis}/app/config/live_limits.py` — modify (the header comment naming the copies, identically)
- `services/xstockstrat-agent/tests/{test_tool_errors.py,test_peer_identity_parity.py}` — modify

**Reviewers**: Service owner `xstockstrat-agent` — MCP tool contract stability; Platform Lead — CI job matrix

**Codebase Evidence**: `ci.yml:57-64,319-345,417,428,464,477,1045-1094,1539,1574`; `check-watcher-copies.py:22,28`; `config-wiring.json:14,47,102-104`; `bootstrap.py:31`; `test_bootstrap.py:33`; `test_tool_errors.py:197-202`; `test_peer_identity_parity.py:6-9`; `produced-signals.tsv:15,24,25`.

**Lands with**: `Step 18`
**TDD**: `red-green required` (the guards fail on Step 18's tree and pass after this step)
**Covers**: `AC-16`

**Instructions**:
- `ci.yml`: add `xstockstrat-ingest` to the `go-lint` `if` and matrix (threshold 40); remove it from `python-lint` and `python-test` (`if` and matrix); in the agent filter replace `app/handlers/servicer.py` with the Go file holding `callbackURLUnvalidatedDetail` and drop `app/peer_identity.py`; add `ingest-db-test` (= `ledger-db-test` with ingest's paths, `INGEST_DB_TEST_URL`, packages `./internal/repository/... ./cmd/server/...`) and its `ci-gate` need and echo.
- `check-watcher-copies.py`: remove ingest from `py` and `py-limits`; remove the same two `.jscpd.json` entries.
- `config-wiring.json`: remove the Python forwarder, dynamic and receiver entries of ingest.
- `produced-signals.tsv`: row 15 → `I/internal/telemetry/otel.go` with `return "ingest"`; rows 24 and 25 swap ingest's `watch_core.py` for its `watchcore.go` (a stale path would pass silently, since any listed path satisfies the row).
- `test_homelab_release_env.py`: three `mem-limit:xstockstrat-ingest` mutation rows like the ledger's (limit changed, `GOMEMLIMIT` changed, `GOMEMLIMIT` removed).
- Agent: `test_tool_errors.py` pins the same message in the Go sources, in the form of its trading assertion; the parity test drops ingest. `test_bootstrap.py` moves its touched service to a remaining Python one.

**Verification**: GATES; `python3 -m pytest scripts/tests`; agent `pytest`; UI `pnpm run test:unit` for the fixture test; `actionlint` when available; `python3 scripts/check-shell-freeze.py`; COVERAGE, LINT, DBTEST.

---

### Step 20 — docs: registry, constitutions, suites and reports

**Status**: `done`
**Service**: `docs/`
**Files**:
- `CLAUDE.md`, `I/CLAUDE.md`, `I/docs/{context-constitution,context-constitution-findings}.md` — modify
- `docs/context-constitution.md`, `docs/context-constitution-findings.md`, `docs/patterns/{docker-build,database,config-startup,config-governance,dry-guard-rail,ci-overview,test-data-inventory}.md`, `docs/runbooks/{add-data-source,historical-backfill,infra-cost-reduction}.md`, `docs/setup/{getting-started,digitalocean,alpaca}.md` — modify
- `docs/sdd/business-rules/platform.feature`, `I/acceptance/*.feature` — modify (the design's CHANGE and EXTEND rows)
- `services/xstockstrat-agent/docs/{context-constitution,context-constitution-findings}.md`, `services/xstockstrat-analysis/docs/fundsignal.md`, `services/xstockstrat-notify/docs/context-constitution.md` — modify
- `.claude/agents/{codebase-discovery,qa-tester}.md`, `.claude/skills/onboard/SKILL.md`, `.claude/skills/sdd-execute/reference/tooling-setup.md`, `.claude/skills/sdd-spec/reference/{spec-template,step-constraints}.md`, `.claude/skills/sdd-qa/SKILL.md`, `.claude/skills/sdd-review/reference/impl-spec-criteria.md` — modify
- `docs/reports/2026-12-25-ingest-go-port-behavior-differences.md` and one `docs/reports/2026-12-25-ingest-<slug>-defect.{md,status}` pair per defect — create
- `docs/roadmap/ledger/{insights,fails}.md` — modify

**Reviewers**: none

**Codebase Evidence**: recon § Dependencies "Docs"; report format `.claude/skills/sdd-qa/reference/defect-filing.md`; precedent `docs/reports/2026-12-25-ledger-go-port-behavior-differences.md`.

**TDD**: `N/A (docs)`
**Covers**: `—`

**Instructions**: Cite `context.md`'s C-16 sign-off before editing a suite. Defects to file: a chunk left RUNNING is never re-driven; resume bypasses the job limiter; plus any others found. Findings already in `I/docs/context-constitution-findings.md` are repointed, not refiled.

**Verification**: `python3 scripts/check-context-map.py`; `grep -rn "xstockstrat-ingest/app/" --include=*.md --include=*.py --include=*.json --include=*.yml .` shows only frozen or historical files.

---

### Step 21 — test: live verification

**Status**: `done`
**Service**: `xstockstrat-ingest`
**Files**: none (evidence in `context.md`)

**Reviewers**: none

**Codebase Evidence**: probes recorded in recon § Verified runtime facts.

**TDD**: `N/A (evidence run)`
**Covers**: `AC-15`

**Instructions**: Run the native binary (`BIN`) with the local config service and the dev certificates. This step adds no code, so no coverage threshold applies.

**Verification**:
```bash
$BIN healthcheck; echo "exit $?"                      # 0 while serving, 1 when stopped
probe idle                                            # READY for 200 s, no GOAWAY (Python: GOAWAY at ~90 s)
CONFIG_ENDPOINT=localhost:1 $BIN; echo "exit $?"      # non-zero after 90 s; ss -ltn never lists 50055
kill -TERM $PID; time wait $PID                       # exits within 10 s; the running job's row still has status 2
```
Outputs are recorded in `context.md`.

---

## Deviation Log

- **DEV-1 (Step 7, refines D-31 rule 1).** A done request counts as an expired deadline when at most
  10 ms are left, not only when none is: a client that times out resets the call microseconds before the
  server's timer fires, and Python records every such call as code 4 (300 of 300 measured). No new
  difference: this restores parity.
- **DEV-2 (Step 9, structure only).** `internal/signals/row.go` (row and query types) is created here, not
  in Step 11, because the repository returns them. `CreateTemplate` reports a taken id as a nil row, as
  the Python function returns `None`, instead of a sentinel error. The test helpers are one file,
  `internal/testdata/db.go`.
- **DEV-3 (Step 11, structure only).** The engine and the loops read the clock, timers and ids directly
  instead of through injected functions; the tests run them under `testing/synctest`, whose clock they
  share. `internal/lifecycle` also holds `Guard`, the one place that turns a panic or a stopped context into
  an error. `mcp_endpoint` that is not an http(s) URL is refused before any request with a fixed text:
  the HTTP client's own error would repeat the value, which can carry a token.
- **DEV-4 (Steps 13-14, structure only).** `audit` takes one foreign owner and writes 2 events in parallel (the
  admin's stream and the owner's). The "K owners, at most 4 in flight, more than 100 refused" part of the
  step is not built: every ingest caller names exactly one owner, so K is always 1 and that code could
  never run. The gate order inside `missingSource` drops a check for a `system` caller that no input can
  tell apart. No observable difference.
- **DEV-5 (Step 15, method only).** Recorder and replay are one Go harness: it serves the scripted peers, runs
  the steps and dumps the tables, and only the subject differs (the Python `app.main.serve()` in a child
  process per boot, or the Go app). Only the Python driver stays out of the repository. AC-8 and AC-12 ask
  that Python can read what Go wrote; the replay proves the stronger fact that the rows are equal, with
  `config_json` and `payload` compared as `jsonb::text`, so what Python returned for its own rows is what it
  returns for Go's. `symbol_results` is compared as a decoded value: PostgreSQL orders its keys by their
  random chunk ids. Letter (o) is built into the comparison (an empty identity header reads as absent) and
  letter (j) limits the MCP comparison to `tools/call`.
- **DEV-6 (Step 16, extends letter (a) to the telemetry-setup lines).** The byte-identical sibling file
  `hostlabel.go` logs `host_provider labelling failed; exporting metrics without it` with the cause in an
  attribute, where Python wrote `…; exporting without it: <cause>`. The sibling's text is kept: the copies must
  stay equal. The label exporter changes the batch in place instead of copying it; nothing reads the batch after it.
- **DEV-7 (merge of `main-dev`, structure only).** Feature 399 put the INFO floor of the log export into the shared
  `logbridge.go`. Ingest takes that file and its test unchanged and drops its own `InfoFloor`.
- **DEV-8 (independent parity review, before the merge).** A reviewer that had not written the port compared both
  sources again. Five differences outside the list were defects of the port and are fixed, each with a test: the
  token was dropped on a same-origin redirect with another spelling of host or port; credentials in `mcp_endpoint`
  did not replace the bearer; an integer conviction beyond float dropped one item instead of failing the poll;
  `ListBackfillJobs.status_filter` was cut to 16 bits instead of refused; a resumed GAPS_ONLY job listed
  `incomplete_symbols` in collation order. Two consequences of the Go MCP SDK are added to letter (j): the handshake
  has one deadline, and the log excerpt of a dropped `structuredContent` item has sorted keys. No new letter.
