# Recon: ingest-go-port

**Created**: 2026-12-25
**From**: product-spec.md
**Tree**: `claude/ingest-go-port-1798181445@1748a7f` (based on `origin/main-dev@0db7a79`, 0 behind)
**Affected services**: `xstockstrat-ingest` (reimplemented); `xstockstrat-agent`, `xstockstrat-ui` (test-only couplings)

`I/` = `services/xstockstrat-ingest`, `PF/` = `services/xstockstrat-portfolio`, `MD/` =
`services/xstockstrat-marketdata`, `LG/` = `services/xstockstrat-ledger` on branch
`claude/friendly-newton-lgk1l3` (PR #1718, feature 393 — the port template; not yet on `main-dev`).

---

## Objective

Reimplement `xstockstrat-ingest` in Go, in place (port 50055, proto, schema `ingest`, migrations
000–018, eleven config keys unchanged), with behavior identical to the Python service apart from the
closed list FR-10, so its resident memory (Python idle 68 MiB; homelab cap 192m) drops to the Go
sibling class. Parity is proven by vectors generated from the running Python code and golden
transcripts recorded from the Python service before its sources are deleted.

## Codebase Map

- **`xstockstrat-ingest`** (Python today, 4,580 lines under `I/app/`)
  - Entry point: `I/app/main.py:42` `serve()` — telemetry init → config snapshot (90 s) → asyncpg pool
    (`min 1`, `max DB_POOL_MAX|2`, `statement_cache_size=0` under `DB_PGBOUNCER`, TLS unverified unless
    `sslmode=disable`, `:49-63`) → `reconcile_interrupted` (`:69-76`) → three mTLS channels (`:78-92`)
    → server with **reflection** (`:105-109`) → `resume_incomplete_jobs` (`:118`) → `mcp_client` loop
    (`:123-129`) → webhook hand-off loop (`:133-139`) → `stop(grace=5)` on SIGINT/SIGTERM (`:141-149`).
  - Servicer: `I/app/handlers/servicer.py:399` `IngestServicer` — 12 unary RPCs; the backfill engine is
    `_run_backfill` `:688`, `_execute_fundamentals_backfill` `:742`, `_plan_work_ranges` `:793`,
    `_execute_backfill` `:829`, `_verify_gaps_only` `:897`, `_finalize_backfill` `:961`,
    `resume_incomplete_jobs` `:1034`, `_resume_job` `:1043`, `_run_chunks` `:1090`; signal core
    `_ingest_external_signal` `:1346`; owner gate `owner_scoped` `:132`, `_resolve_owner` `:489`.
  - Repositories: `I/app/repositories/{backfill_jobs,backfill_chunks,signal_sources,source_templates}.py`
    (raw SQL; `plan_chunks`/`_weekdays`/`estimate_bars` are pure, `backfill_chunks.py:24-83`).
  - Loops: `I/app/engine/mcp_client_loop.py` (`run_mcp_client_loop` `:229`, sleeps first),
    `I/app/engine/webhook_handoff_loop.py` (`run_webhook_handoff_loop` `:128`).
  - MCP client: `I/app/mcp_client.py:38` (`mcp` 2.2.0 + `httpx2` 2.12.0 per `uv.lock`; bearer header only).
  - Config: `I/app/config/watcher.py` (typed getters, `resolve_secret` with `x-internal-caller: ingest`,
    `split_credentials_ref`, `int_positive`), `watch_core.py` (copy group `py`), `live_limits.py`
    (`ResizableLimiter`, copy group `py-limits`).
  - Telemetry: `I/app/telemetry.py` — meter `xstockstrat.ingest`: counters `ingest.source.poll{outcome}`,
    `ingest.signal.dropped{stage,reason}`, `ingest.signal.outcome{path,outcome}`,
    `ingest.backfill.jobs{outcome}`, `template.instantiate{service,outcome}`; histogram
    `ingest.source.poll.duration` (s, 23 `DURATION_BUCKETS_S` boundaries, `:20-23`);
    `rpc.server.duration` (ms) from server spans; `Loop` = `mcp_client`, `webhook_handoff`;
    `log_tick_ok` → INFO `loop tick ok` with `loop`, `duration_ms` (int-truncated), `state` when set
    (`:401-416`). Python log `extra` fields reach OTel attributes only, never stdout.
  - Last migration: `018_backfill_symbol_results.up.sql`. Final column types that matter:
    `backfill_jobs.job_id UUID` (no default), `status SMALLINT`, `symbols TEXT[]`,
    `symbol_results JSONB` (nullable); `backfill_chunks.chunk_id uuid DEFAULT gen_random_uuid()`;
    `newsletter_signals.id BIGSERIAL`, `conviction NUMERIC(4,3)`, hypertable on `ingested_at`;
    `signal_dedup_claims.conviction NUMERIC(4,3)`; `signal_sources.reliability_weight DOUBLE PRECISION`,
    `config_json JSONB`; `source_templates.payload JSONB`, `version INTEGER`; all times `TIMESTAMPTZ`.
  - Tests: 27 files / 487 functions under `I/tests/` (AsyncMock; no real-database test); fixture
    `I/tests/fixtures/self_serve_denial.json`; three source-introspecting guards
    (`test_owner_scoped_completeness.py`, `test_config_read_classification.py`,
    `test_telemetry_allowlist.py`).
- **`xstockstrat-agent`** (Python, unchanged runtime)
  - `tests/test_tool_errors.py:197-202` reads `I/app/handlers/servicer.py` and asserts the substring
    `CALLBACK_URL_UNVALIDATED_DETAIL = "callback_url could not be validated; no job was created"` and
    the regex `StatusCode\.UNAVAILABLE,\s*CALLBACK_URL_UNVALIDATED_DETAIL`; the Go precedent in the same
    test (`:200`) is `codes\.Unavailable,\s*"<msg>"` against trading.
  - `tests/test_peer_identity_parity.py:6-9` requires `app/peer_identity.py` byte-identical in
    `("ingest","indicators","agent")`; `tests/test_tools_endpoint.py:116` reads the denial fixture.
- **`xstockstrat-ui`** — `src/lib/backtestBackfill.test.ts:22` reads the denial fixture (comment at
  `backtestBackfill.ts:33`).

## Patterns to REUSE

- Boot, shutdown, healthcheck subcommand, slog JSON → `PF/cmd/server/main.go:31-137` and
  `LG/cmd/server/main.go:31-168` (`run(ctx) error`, `keepalive.EnforcementPolicy{MinTime:10s,
  PermitWithoutStream:true}`, `ServerParameters{Time:30s, Timeout:10s}`, health service,
  `telemetry.StopServer(…, 2s, 3s)`).
- Byte-identical copies → `PF/internal/config/watchcore.go` (group `go` in
  `scripts/check-watcher-copies.py:14-18`), `PF/internal/mtls/mtls.go` (`ServerConfig`, `ClientConfig`,
  `Probe`), `PF/internal/telemetry/{shutdown,logbridge,hostlabel,client}.go`,
  `PF/internal/middleware/propagation.go`.
- Per-service telemetry core, loop tick, instruments → `PF/internal/telemetry/otel.go:190-353`
  (`NewCounter`/`NewHistogram`, `Loop`, `LogTickOK`).
- Pooled DB route → `PF/internal/repository/pool.go:18-35` (`DB_POOL_MAX` default 2, `QueryExecModeExec`
  under `DB_PGBOUNCER`; PLAT-7: bind JSON as string).
- Config watcher wrapper + secret resolver → `PF/internal/config/config.go:44-99`,
  `MD/internal/config/config.go:99-118` (`ResolveSecret` with `x-internal-caller`).
- mTLS peer SAN check → `MD/internal/service/authz.go:34-67` (`verifiedPeerDNSNames`).
- Admin scope bit → `services/xstockstrat-trading/internal/middleware/authz.go:13-27`.
- Advisory lock in a pgx transaction → `PF/internal/repository/fill_apply_repo.go:118`.
- Background trace id → `PF/internal/service/signal_prune.go:50-52`.
- Tests → `LG/internal/service/harness_test.go` (bufconn), `LG/internal/repository/dbtest_helpers_test.go`
  (`//go:build dbtest`, `*_DB_TEST_URL`, Fatal when `CI=true`), golden replay
  `LG/internal/service/golden_{compare,dbtest}_test.go`, `ported-cases.tsv` (feature 393).
- CI → `go-lint` matrix row + coverage gate (`.github/workflows/ci.yml:321-399`), `portfolio-db-test`
  (`:1106-1154`) and the ledger branch's `ledger-db-test` (adds `-p 1`).
- Dockerfile → `PF/Dockerfile` (alpine builder, distroless static, `ENTRYPOINT ["/app/service"]`).

## Existing Business Rules (preserve / extend)

Folded from the `scenario-recon` digest (all 19 ingest suites, 81 scenarios, read in full;
`platform.feature` read in full; agent/UI suites filtered).

- **CHANGE (avoidable)** `@AC-2 @FR-1 @regression @feature-174` "The ingest watcher identifies as an
  ingest subscriber" (`I/acceptance/fix-config-watcher-client-id.feature`) — requires the `client_id`
  prefix `ingest-`; `go-ingest-<pid>` (the sibling convention, FR-10(g) as drafted) breaks it,
  `ingest-<pid>` keeps it. Config only logs and keys subscriptions by it
  (`services/xstockstrat-config/src/grpc/configServiceImpl.ts:621-639`).
- **CHANGE** `@AC-2 @regression @feature-323` (platform) — `noop.py` is required to exist (operator
  ruling O-2); the port removes the file, the stored label `app.extractors.noop` stays.
- **CHANGE** `@AC-30 @FR-9 @feature-294` (`I/acceptance/signal-map-instrumentation.feature`) — "then
  still raises": keep ERROR `_resume_job failed` + the `failed` counter; a goroutine has no re-raise.
- **CHANGE (row moves to Go)** `@AC-1 @feature-244`, `@AC-5 @feature-259`, `@AC-8 @feature-259`,
  `@AC-17 @feature-304` (platform) — ingest rows name Python getters, the watch task and the
  `snapshot_watcher` double; outcomes (stored 0 honoured/clamped, reconnect, prefixed-key rejection by
  `MustSnapshotWatcher`) must hold in Go.
- **CHANGE (row moves to Go seam)** `@AC-5`, `@AC-13`, `@AC-16 @feature-337` (platform) — host-label
  wrapper: the Go wrapper mutates its input batch; the Python `shutdown(timeout=)` row retires.
- **PRESERVE** every other ingest scenario: `alert-detail-page` (`@AC-8 @344`: alert body
  `<CODE_NAME> — <details>` with SCREAMING_SNAKE code names), `backtest-inline-backfill` (`@AC-7,15 @343`),
  `fix-fundsignal-scoring-correctness` (`@AC-5 @309`), `fix-gapsonly-backfill-is` (`@AC-1..4 @364`),
  `fix-ingest-poller-backfill` (`@AC-1..8 @261`: "all 1 items failed", ambiguous result independent of
  map order, cancel while queued/mid-run), `fix-python-config-stored-zero` (`@AC-5 @244`),
  `fix-python-config-zero-trap` (`@AC-1..3 @173`), `fix-system-identity-paths` (`@AC-1,3 @313`),
  `fix-template-update-metadata` (`@AC-1..3 @269`), `historical-fundamentals-backtest` (`@AC-6 @198`),
  `mcp-client-signal-source` (`@AC-1..6 @166`), `mediated-source-extraction-instructions`
  (`@AC-1..5,16..23,25,26 @355`: 16000 **code points**, stored `app.extractors.noop`),
  `private-by-default-*` (`@225`, `@224`), `proto-deprecated-field-removal-program` (`@AC-6 @196`),
  `seed-curated-templates` (`@335`), `signal-map-instrumentation` (`@AC-28,29,53 @294`: slug in the log
  line, DEBUG `deduplicated signal`, item cut to 200 characters), `webhook-fanout-callback` (`@334`).
- **PRESERVE** platform rules on dedup (`@127`), telemetry (`@171`, `@226`, `@274`, `@380`), produced
  signals (`@250`, `@274`), labels (`@294`), `host.provider` (`@332`, `@336`, `@337`), mTLS (`@210`),
  ownership/templates (`@224`, `@335`), contract (`@196`), config (`@244` zero-clamp rows, `@295`,
  `@278`, `@296`, `@304`, `@322`), homelab (`@279`).
- **EXTEND** (platform) `@AC-11 @274` (slog bridge), `@AC-6,7,21 @279` (Go healthcheck covers 50055),
  `@AC-56 @294`, `@AC-10 @295`, `@AC-9 @300` (render oracle pins the ingest limit), `@AC-15 @337`.
- **PRESERVE** agent and UI consumer rules (wire output unchanged), incl. UI `@AC-6 @343`: the UI shows
  the job `error` verbatim — Go RPC/DB wording reaches users under FR-10(b).

## Dependencies

- Proto/RPC: none changed. Go stubs exist (`packages/proto/gen/go/ingest/v1/`); module wiring by
  `replace github.com/xstockstrat/contracts => ../../packages/proto` (`PF/go.mod:47`).
- Migration: none (next would be `019`).
- Config keys: eleven existing `ingest.*` keys (product-spec table); frozen reader paths in
  `scripts/config-heal/catalog.tsv:91-100` and config migration `041` stay untouched (F-01).
- Inter-service edges (unchanged): ingest → marketdata (`BackfillBars`, `BackfillFundamentals`,
  `GetDataCoverage`), ledger (`AppendEvent`), notify (`EmitAlert`, `FanoutWebhook`), config
  (`WatchConfig`, `GetSecret`), external HTTPS (MCP endpoints).
- New Go dependency: `github.com/modelcontextprotocol/go-sdk` (not in the repo today) —
  `mcp.StreamableClientTransport{Endpoint, HTTPClient, DisableStandaloneSSE}`, `client.Connect`,
  `session.CallTool(ctx, &mcp.CallToolParams{…})`, `CallToolResult.StructuredContent` / `Content`
  (API per Context7 `/modelcontextprotocol/go-sdk`, 2026-12-25).
- Language-coupled files outside `I/app/` (each updated at cutover):
  - `.github/workflows/ci.yml`: filters `:57,59,64`; config-wiring filter `:196-199`; `go-lint` `if` +
    matrix `:321-338`; `python-lint` `:413,424`; `python-test` `:460,473-475`; new `ingest-db-test`
    (model `:1106-1154`); `ci-gate` needs `:1532-1563` and echoes `:1568-1598`.
    `.github/workflows/docker-build.yml:71-72` (path unchanged).
  - `docker-compose.yml:333-369` (`WAIT_FOR` `:352`, bash healthcheck `:358-360`; agent depends on
    ingest healthy `:594-595`), `deploy/homelab/compose.yml:203-226` (`mem_limit: 192m`, `WAIT_FOR`,
    `MALLOC_ARENA_MAX`, bash healthcheck; analysis depends on ingest healthy `:281-282`),
    `deploy/homelab/render-assert.jq:5-6,44,49,53-54` (ingest in `pooled`; no per-service limit
    assertion today — the ledger branch adds one with `GOMEMLIMIT` in the env projection),
    `.do/app.yaml:234-280` and `.do/app.dev.yaml:235-281` (`WAIT_FOR`).
  - `go.work`; `I/{Dockerfile,pyproject.toml,uv.lock,.python-version,.pre-commit-config.yaml,tests/}`.
  - `scripts/check-watcher-copies.py:14-29`; `scripts/config-wiring.json:14,47,103-105`
    (Go reads are found by regex `.Get(String|Int|Float|Bool)(` in `services/<svc>/**/*.go`,
    `scripts/check-config-wiring.mjs:266-267,458-500`; receivers registered like `:125,127`);
    `scripts/bootstrap.py:30-34` + `scripts/tests/test_bootstrap.py:33,66-72`;
    `scripts/db-migrate.sh:170-171` (comment); `scripts/migration-assertions/webhook-fanout-callback.sql:40`
    (comment); `.jscpd.json:39-48`; `.gitleaks.toml:23-24` (comment);
    `packages/otel/produced-signals.tsv:15,24,25`.
  - Docs: root `CLAUDE.md:103,221`; `docs/context-constitution.md:28-47,60,94` (PLAT rows citing ingest
    Python paths); `docs/patterns/{docker-build,database,config-startup,config-governance,dry-guard-rail,ci-overview}.md`;
    `docs/runbooks/{add-data-source,historical-backfill,infra-cost-reduction}.md`;
    `docs/setup/{getting-started,digitalocean,alpaca}.md`; agent/analysis/notify service docs;
    `.claude/agents/{codebase-discovery,qa-tester}.md`, three skill reference files; `I/CLAUDE.md`,
    `I/docs/*`.
- New env vars / ports: `GOMEMLIMIT` (homelab only); `WAIT_FOR` and `MALLOC_ARENA_MAX` removed.

## Verified runtime facts (probes against the running Python service, 2026-12-25)

- Unhandled errors are UNKNOWN with `Unexpected <class '…'>: …` (e.g. `GetBackfillStatus` with
  `job_id` `not-a-uuid`, or empty).
- `page_token`: `" 5 "`, `"+5"`, `"1_000"`, `"٣"` parse (Python `int()`); `"5.0"`, `"abc"`, `"0x10"`
  read as 0; `"-1"` → UNKNOWN (`OFFSET must not be negative`); a 23-digit token → UNKNOWN (int64
  range). `page_size -1` → default 100.
- `direction` error text: `direction must be one of {'sell', 'buy', 'watchlist', 'hold'}` in that run
  (set order varies per process).
- `NormalizeRawData`: csv with header + 2 rows → 2; malformed JSON / invalid UTF-8 → `errors` carries
  the Python decoder text; `xml` → `Unknown format: xml`.
- Idle baseline of the native Python process, telemetry off: VmRSS 57.7 MiB, VmHWM 64.4 MiB.
- Keepalive: grpcio 1.80.0 server with no keepalive options. A client pinging every 30 s on an idle
  connection (no stream) receives GOAWAY `ENHANCE_YOUR_CALM` / `too_many_pings` after ~90 s and the
  channel drops to IDLE (it redials on the next call). With a call every 30 s the connection stays
  READY. So the Python server rejects idle pings today; a Go server that accepts them is a deliberate
  difference (FR-10(e)).

## Risks / Not-found

- **Go `watchcore.go` semantics differ from `watch_core.py`**: Go merges a DELTA into the held map
  (a deleted key lingers until SNAPSHOT/RELOAD) and fires `OnChange` on every applied update; Python
  replaces wholesale and fires only on a version change. The copy must stay byte-identical, so this is
  a lettered difference, not something to patch.
- **Python-runtime semantics with no Go equivalent in the standard library**: `int()` lexical rules,
  `str.strip()`/`str.isspace()` (includes U+001C–U+001F), `str.upper()` full case mapping,
  `datetime.fromisoformat` (3.13), `repr()` of strings/lists in three status messages, `isoformat()`,
  truthiness of JSON values, `bool` counted as a number in the extractor, `json.dumps` float text
  (`1.0`), `MessageToDict` (integral floats → ints), jsonb key order feeding the
  `_merged_symbol_results` tie-break, `grpc.StatusCode.name` spelling in alert bodies.
- **Engine quirks that are behavior today** (preserve, report): `run_one` checks the cancel set
  before waiting for the chunk semaphore, so every chunk passes the check at `gather` start and a
  cancel landing mid-run does not stop chunks still waiting (`servicer.py:1117-1126`);
  `asyncio.gather` without `return_exceptions` returns on the first failure while sibling chunks keep
  running; `IngestSignal` with no `valid_from` stores 1970-01-01; the findings-doc defects.
- **No real-database safety net exists** for the dedup claim, advisory locks, `ANY($n::int[])`
  binds, `NUMERIC(4,3)` rounding or jsonb round-trips; Go under `QueryExecModeExec` sends text
  parameters with no type description — every statement needs a dbtest in both exec modes.
- **MCP**: no Go MCP usage in the repo; Python `CallToolResult` typing (pydantic) may reject shapes
  the Go SDK accepts (or the reverse); interop must be proven against a real Streamable-HTTP server.
- **DEBUG logs**: Python exports DEBUG records to OTel (root logger NOTSET) though stdout is INFO;
  the Go stdout handler is INFO and the bridge fans out what the base handler's level allows —
  `@AC-29 @294` needs the DEBUG line to remain capturable.
- **Not found**: any Grafana alert/dashboard/LogQL that matches an ingest log line
  (`packages/otel/alerts/*`, `dashboards/*` — prose only); ingest metric rows in
  `produced-signals.tsv`; a Go services list in `scripts/bootstrap.py`; a coverage config in ingest.
- **Ledger traps**: `fails.md` "stale spec vs code" and "assumption" entries for ingest → expected
  values come from running Python; 393 insights → closed lettered list, golden transcripts,
  bottom-up beside the old code, measured memory limit.
- **Template not merged**: PR #1718 is open; if it changes before merge the copied files are re-synced.

## Recommended Scope

1. Module scaffold + byte-identical copies + config wrapper (register config reads as they land).
2. Pure, coverage-counted packages with Python-generated vectors: `pyfmt` (int/strip/upper/repr/
   isoformat/float text/fromisoformat/truthiness), `planner`, `symbolresults`, `sources` (validation,
   mask merge, health), `mcpresult` (selection + extractor), `limiter`.
3. Repository layer (pgx) + dbtests in both exec modes.
4. Engine state machine (counted package, fakes) → service handlers → loops → MCP client → `main`.
5. Golden transcripts recorded from Python (fake marketdata/ledger/notify/config peers) and replayed
   against Go in `ingest-db-test`; `ported-cases.tsv`.
6. Memory measurement → atomic cutover (delete Python, Dockerfile, compose/DO, CI, registries, agent
   and UI test repoints) → docs, constitution, defect reports.
