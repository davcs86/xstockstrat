# Product Spec: ingest-go-port

**Created**: 2026-12-25

---

## Problem Statement

The homelab stack runs twelve containers inside a CI-enforced 3072 MiB budget on a 4 GiB VM
(`deploy/homelab/compose.yml`). `xstockstrat-ingest` holds a 192 MiB limit and idles at 68 MiB
resident (measured, telemetry on), against ~30 MiB and a 96 MiB limit for the existing Go services.
It declares numpy/pandas/sqlalchemy/alembic but imports none of them, so its footprint is runtime
overhead only.

## User Story

As the platform operator, I want `xstockstrat-ingest` reimplemented in Go with behavior identical to
the Python implementation, so that its memory footprint and homelab memory limit drop without any
caller (agent, analysis, UI), operator runbook or stored row changing.

## Functional Requirements

FR-1. The Go service serves the unchanged `xstockstrat.ingest.v1.IngestService` contract on gRPC
port 50055 — `TriggerBackfill`, `GetBackfillStatus`, `ListBackfillJobs`, `CancelBackfill`,
`NormalizeRawData`, `IngestSignal`, `QuerySignals`, `ListSignalSources`, `ManageSignalSource`,
`ListTemplates`, `ManageTemplate`, `InstantiateTemplate` — with the same status codes, status
messages, defaults, ordering and pagination as the Python service (`page_token` is an integer offset;
an unparsable token reads as 0, INGEST-3). `NormalizeRawData` only counts: `csv` → data rows after
the header, `json`/`alpaca_v2` → array length or 1, anything else → `errors` = `Unknown format: <f>`
with `rows_normalized` 0; a parse failure is returned in `errors`, never as a status. gRPC server
reflection stays served.

FR-2. Authorization is unchanged: the ADMIN bit (`0x04`) of `x-access-scope` gates `CancelBackfill`
and `ManageTemplate`; `TriggerBackfill` is admin or the eight-condition self-serve envelope with the
first failing token in the fixed order and the `self-serve backfill denied: <token>[ (max <N> days)]`
detail (pinned by `tests/fixtures/self_serve_denial.json`), plus the per-symbol `ALREADY_EXISTS`
de-duplication under `pg_advisory_xact_lock` in one transaction; the seven owner-scoped RPCs answer
`UNAUTHENTICATED` `x-user-id required` without the header; `x-user-id: system` is honoured only with
a covering `x-internal-caller` grant and a verified mTLS peer SAN `xstockstrat-analysis`; reserved
slugs, foreign-owner NOT_FOUND, system-source PERMISSION_DENIED and the admin `owner_user_id`
selector with its fail-closed `audit.admin_read` (1 + K events) keep their codes and messages.

FR-3. Signal ingestion keeps its write semantics: validation order and messages; symbol upper-cased
in the stored rows, the dedup claim and queries (the ledger payload and stream key keep the symbol as
sent);
`conviction` stored NULL only when not provided and zero, NaN rejected (INGEST-4); the speculative
`newsletter_signals` insert plus the `signal_dedup_claims` claim in one transaction that rolls the
insert back on a duplicate; `deduplicated=true` with the existing `signal_id`; source health
bookkeeping (fed / last-seen / last-error) best-effort; one `ingest.signal.ingested` ledger event per
fresh signal carrying the owner. `QuerySignals` keeps scope, filters, the opt-in active window,
`ORDER BY ingested_at DESC` and the read mapping (INGEST-5).

FR-4. Signal sources and templates keep their semantics: REGISTER/UPDATE/REACTIVATE/DEACTIVATE with
the deprecated string operation fallback, AIP-161 `update_mask` merge and its two rejection
messages, `config_json` / credential / `extraction_instructions` / `reliability_weight` validation
texts, the forced `app.extractors.noop` module for `mediated_*` types, the per-slug advisory lock on
register, derived health on read (LIVE < 24 h, STALE < 7 d), template create/update/retire with
version bump and read-only system templates, and `InstantiateTemplate` stamping
`origin_template_id`/`origin_template_version`. Stored `config_json` and template `payload` JSONB
written by either implementation is read identically by the other.

FR-5. The backfill engine keeps its state machine: QUEUED → RUNNING under the live-resizable
`backfill.max_concurrent_jobs` limiter; `1d`-only gate; fundamentals jobs as one
`BackfillFundamentals` call; density-aware chunk planning (`_weekdays`, `plan_chunks`,
`estimate_bars`) with identical chunk boundaries; GAPS_ONLY planning from `GetDataCoverage` and the
post-chunk verify pass with the 730-day head probe; per-chunk retry with `2^attempt` s backoff (2, 4, 8, …) bounded by
`backfill.max_retry_attempts` (0 honoured) and `backfill.retry_on_failure`, INVALID_ARGUMENT
non-retryable; `backfill.max_concurrent_chunks` parallelism read once per run; progress written after
each chunk; COMPLETED / PARTIAL / FAILED finalization; the in-memory cancel set (INGEST-10);
`symbol_results` as one JSON object keyed by chunk id plus `fundamentals` and `gaps_only`, readable
across the cutover in both directions (INGEST-14); boot reconcile to FAILED `interrupted by restart`
then resume of jobs with PENDING/FAILED chunks. The ledger events and notify alerts keep their
types, stream keys, payload keys, titles, bodies and severities.

FR-6. The completion webhook keeps its contract: `callback_url` judged by notify `FanoutWebhook`
(`validate_only`, 5 s) before the row is written with the three mapped failures; one hand-off loop,
event-woken plus `backfill.webhook_sweep_interval_seconds`, waiting before its first cycle, oldest
first, batch 50, at most once per job through the two markers; notify's status code is the whole
retry policy (INGEST-12, INGEST-13); the payload carries row columns only and never `error`.

FR-7. The `mcp_client` poll loop keeps its contract: sleeps `mcp_client.poll_interval_seconds`
before the first cycle (INGEST-8); per source resolves the bearer through config `GetSecret`
(`x-internal-caller: ingest`, `user_id` = the source owner, key = `credentials_ref` after the first
dot, INGEST-7) and calls the configured tool over MCP Streamable HTTP with a single
`Authorization: Bearer` header; result selection (`structuredContent` list / dict / first text
block, "ambiguous result"), item validation and drop reasons, timestamp parsing, one trace id per
source per cycle, and the per-source health and outcome bookkeeping are unchanged.

FR-8. Boot and platform contracts are unchanged: fail-closed mTLS from `MTLS_CERT`/`MTLS_KEY`/
`MTLS_CA_CERT`; `DATABASE_URL` required; the pooled route (`DB_PGBOUNCER`, `DB_POOL_MAX` default 2,
PLAT-7); config snapshot for namespace `ingest` within 90 s before serving; the eleven config keys
with their defaults and zero-handling classes; outbound calls to marketdata, ledger, notify and
config over mTLS with the header trio propagated on per-request calls (PLAT-4); OTel off unless
`OTEL_ENABLED=true` and never fatal; the produced metric, loop-tick and load-bearing log signals keep
their registry entries.

FR-9. The container exposes readiness through an exec-form healthcheck (`/app/service healthcheck`,
gRPC health over mTLS) in every compose file, and accepts the 30 s keepalive pings existing clients
send without a stream.

FR-10. Deliberate differences are closed and enumerated; anything else that differs from Python is a
defect of this feature. The set (extended only through the implementation spec's Deviation Log):
  (a) **Log shape** is slog JSON (`time`,`level`,`msg`) instead of a text line. Ingest-authored lines
  keep their level and message text, with the slug or job id inline in `msg`; an exception traceback
  becomes an `error` attribute; the `loop tick ok` fields also appear on stdout; the config-watcher
  lines use the Go siblings' text.
  (b) **Embedded exception text.** Where Python stores or returns `str(exception)` — job and chunk
  `error`, `symbol_results` reasons, `last_error`, the `ingest.backfill.failed` payload, alert context,
  `database error: …`, `audit.admin_read append failed: …`, `NormalizeRawData` `errors[]` — the text of
  a database, RPC, MCP or decoder error is the Go library's. Fixed literals, fixed prefixes and the
  `<CODE> — <details>` alert detail are unchanged; database user and name are never included.
  (c) **Unhandled-error text.** Still UNKNOWN, with the Go error text instead of
  `Unexpected <class …>: …`; includes a peer's status and a recovered panic.
  (d) **The gRPC health service** is served (NOT_SERVING once shutdown starts).
  (e) **Keepalive.** The server pings every 30 s (10 s timeout) and accepts idle client pings at least
  10 s apart; Python answers 30 s idle pings with GOAWAY `too_many_pings` after ~90 s.
  (f) **An undecodable request** (malformed bytes, invalid UTF-8) is INTERNAL with the runtime's text;
  Python answers UNKNOWN.
  (g) **Config `client_id`** is `ingest-<pid>`; the suffix was an object id.
  (h) **Environment spelling.** A `DB_POOL_MAX` that is not a plain positive integer yields 2 instead
  of failing boot; `OTEL_ENABLED` must be exactly `true` (Python ignores case).
  (i) **The `direction` message** always lists `{'buy', 'sell', 'hold', 'watchlist'}`; Python's set
  order varies per process.
  (j) **MCP client wire details.** `User-Agent`, `clientInfo` and advertised capabilities are the Go
  SDK's; no standalone GET stream, no `tools/list`, no output-schema validation; a result without a
  `content` member is accepted (Python fails the source). Object key order inside `structuredContent`
  is not kept (visible only in a drop log's item excerpt, or when `tags` is an object). The offered
  protocol version is unchanged.
  (k) **Runtime metrics, SDK resource attributes and server span names/attributes** are Go's;
  registered signal names are unchanged.
  (l) **Interleaving of concurrent work** (chunk completion, audit appends, resume tasks) follows
  goroutine scheduling; per-item results and final state are unchanged.
  (m) **Timestamp edges.** A `Timestamp` outside year 1–9999 is refused only where it is read; a chunk
  window that would pass year 9999 is clamped to the range end instead of failing the job.
  (n) **The compose `WAIT_FOR` port wait is dropped**; the config-snapshot gate and `depends_on`
  health conditions order boot.
  (o) **Absent identity headers.** When at least one of `x-user-id`, `x-access-scope`, `x-trace-id` is
  present, the absent ones are forwarded empty; every peer reads empty as absent.
  (p) **Duplicate identity headers.** Only the last value is forwarded; authorization already uses it.
  (q) **A deleted config key** keeps its old value until the config stream reconnects or a RELOAD
  arrives; Python falls back to the default on the next message.
  (r) **Unicode edges.** Non-ASCII digits in `page_token` and `x-access-scope` are not digits; UTF-16/32
  JSON in `NormalizeRawData` returns an `errors` entry; upper-casing may differ for code points on
  which the two Unicode tables disagree; a lone surrogate escape inside `structuredContent` reads as
  U+FFFD instead of failing that item.
  (s) **A bare `NaN`/`Infinity` in the MCP response envelope** (including `structuredContent`) fails
  that source's poll: outcome `error`, `last_error` set, none of its items ingested; Python drops only
  the affected item. JSON inside a text block behaves as in Python.
  (t) **Reflection** serves `v1` and `v1alpha` and also lists the health service.
  (u) **Trace and deadline propagation.** Calls to marketdata, ledger and notify create client spans and
  carry `traceparent`/`baggage` when telemetry is on, and request-path calls carry the caller's
  remaining deadline.
  (v) **Extra `rpc.server.duration` series**: health probes (code 0), requests refused at decode (13) or
  for size (8); a response the client no longer reads records 1/4 instead of 0.
  (w) **Database TLS** follows the DSN's `sslmode` (absent → may fall back to plaintext, `verify-*` →
  verified); Python forces unverified TLS unless `sslmode=disable`. The deployed DSNs behave the same.
  (x) **Idle pooled connections** close after pgxpool's defaults instead of asyncpg's 300 s.
  (y) **Transport limits and texts.** Larger request metadata is accepted; UNIMPLEMENTED and oversize
  errors keep their codes with grpc-go text.
  (z) **Shutdown grace.** In-flight RPCs get 3 s before a forced stop; Python gives 5 s.
Each caller-visible item is reported as a behavior note under `docs/reports/`; no existing bug is
fixed.

FR-11. Every artifact outside the service that is coupled to its language is updated in the same
change so all CI gates stay green: CI matrices (Go lint/test/coverage and a Go `ingest-db-test`,
removal from the Python matrices), `go.work`, the service `uv.lock`/`pyproject.toml`,
`docker-compose.yml`, `deploy/homelab/compose.yml` + `render-assert.jq`, `.do/app*.yaml`,
`scripts/check-watcher-copies.py` (groups `go`, `py`, `py-limits`), `scripts/config-wiring.json`,
`packages/otel/produced-signals.tsv`, `scripts/bootstrap.py`, `.jscpd.json`, `.gitleaks.toml` (its ingest test-file sites), the agent tests
that read ingest files (`test_tool_errors.py`, `test_peer_identity_parity.py`, and
`test_tools_endpoint.py` for the fixture), the UI test that reads
`tests/fixtures/self_serve_denial.json` together with the `ci.yml` path filters naming that fixture
and the ingest servicer, the root `CLAUDE.md` registry and pool rows, and the docs that describe
ingest as Python.

FR-12. The homelab memory limit for ingest drops from 192 MiB to the value a recorded load
measurement selects, with the pass line fixed before measuring: `mem_limit: 96m` with
`GOMEMLIMIT: 72MiB` when the worst-case scenario peaks at ≤ 80 MiB resident, otherwise `128m` with
`96MiB` when it peaks at ≤ 108 MiB; above 108 MiB the feature does not ship without the deviation
recorded in `context.md` and reported to the program orchestrator. The worst-case load (concurrent
jobs × chunks, signal ingest rate, `mcp_client` sources) is fixed in design (debate.md D-21) before measuring. The
selected pair is written here and into AC-16 once measured,
is asserted by `render-assert.jq`, and the stack total still holds. **Selected:
`mem_limit: 96m`, `GOMEMLIMIT: 72MiB`** (peak 74.8 MiB; `context.md`, Step 17).

## Out of Scope

- Any proto, schema, migration or config-key change.
- Fixing known ingest defects (findings doc: restart re-drives finalized chunked jobs; resumed jobs
  overwrite progress counters; resume/hand-off ordering; stale cancel-set entries; ungated backfill
  reads; discarded `credentials_ref` namespace) beyond what the Go runtime makes unavoidable (FR-10).
- Extracting shared Go packages (mTLS, config watcher, telemetry) out of the per-service copies
  (rejected in feature 347).
- The other services (separate features: ledger 393, identity, notify, config); `indicators`,
  `analysis` and `agent` stay Python.
- Resizing the homelab VM.

## Affected Services

Exact service names from CLAUDE.md Service Registry:
- `xstockstrat-ingest` — reimplemented in Go.
- `xstockstrat-agent` — test-only: `tests/test_tool_errors.py` and
  `tests/test_peer_identity_parity.py` read ingest Python sources by path and are repointed;
  `tests/test_tools_endpoint.py` reads the `self_serve_denial.json` fixture.
- `xstockstrat-ui` — test-only: the unit test that reads
  `services/xstockstrat-ingest/tests/fixtures/self_serve_denial.json` (fixture path kept or the test
  repointed in the same step).
- `xstockstrat-indicators`, `xstockstrat-analysis` — no code change; ingest exits the copy groups they stay
  in (`watch_core.py`, `live_limits.py`, `admin_audit.py`; `peer_identity.py` is shared with
  indicators and agent).

## Consumer Surface(s)

- [ ] **UI** — none.
- [ ] **Agent** — none.
- [x] **None** — internal/platform-only. Ingest is consumed by the agent, analysis and the UI BFF
  over the unchanged gRPC contract; a successful port is one no consumer can observe.

## Proto Contract Changes

- [x] No proto changes required

## Config Key Changes

- [x] No new config keys

The eleven existing keys are unchanged (namespace `ingest`, stored key namespace-relative, C-05):

| Stored key | Type | Code default | Zero handling | Seed (config migration) | Reader today | Live mechanism |
|---|---|---|---|---|---|---|
| `backfill.max_concurrent_jobs` | int | `3` | ≤ 0 → default | `041` | `app/config/watcher.py:backfill_max_concurrent_jobs` | read per admission; a change wakes waiters |
| `backfill.retry_on_failure` | bool | `true` | — | `041` | `app/config/watcher.py:backfill_retry_on_failure` | read once per chunk run |
| `backfill.max_retry_attempts` | int | `3` | `0` honoured | `041` | `app/config/watcher.py:backfill_max_retry_attempts` | read once per chunk run |
| `backfill.chunk_max_bars` | int | `200000` | ≤ 0 → default | `005` | `app/config/watcher.py:backfill_chunk_max_bars` | read per plan |
| `backfill.chunk_window_days` | int | `90` | ≤ 0 → default | `005` | `app/config/watcher.py:backfill_chunk_window_days` | read per plan |
| `backfill.max_concurrent_chunks` | int | `3` | ≤ 0 → default | `005` | `app/config/watcher.py:backfill_max_concurrent_chunks` | read once per chunk run |
| `backfill.webhook_sweep_interval_seconds` | int | `60` | ≤ 0 → default | `048` | `app/config/watcher.py:backfill_webhook_sweep_interval_seconds` | read per loop wait |
| `backfill.self_serve_max_range_days` | int | `730` | ≤ 0 → default | `051` | `app/config/watcher.py:backfill_self_serve_max_range_days` | read per call |
| `signals.dedup_window_hours` | int | `24` | `0` honoured | `041` | `app/config/watcher.py:dedup_window_hours` | read per ingest |
| `mcp_client.poll_interval_seconds` | int | `300` | ≤ 0 → default | `025` | `app/engine/mcp_client_loop.py:run_mcp_client_loop` | read per loop sleep |
| `mcp_client.request_timeout_seconds` | int | `30` | ≤ 0 → default | `025` | `app/engine/mcp_client_loop.py:run_one_cycle` | read per cycle |

Seed migrations are the existing config migrations, unchanged (`005_ingest_backfill_chunking`,
`025_ingest_mcp_client_keys`, `041_heal_config_keys_to_reader_catalog`,
`048_webhook_fanout_callback_keys`, `051_ingest_backfill_self_serve_keys`). The Go readers keep the same
per-use read (PLAT-6); their `path:symbol` is fixed in design. `scripts/config-wiring.json` entries
for the Python readers move to the Go files. `scripts/config-heal/catalog.tsv` and applied config
migration `041` cite the Python reader paths and stay as they are (frozen catalog; F-01).

## Database Changes

- [x] No schema changes

## Feature Workflow Notes

Branch to create: the session branch recorded in `feature.md` (based on `main-dev`, PR into
`main-dev`), used instead of `feature/ingest-go-port`.
Approval gates required (per docs/runbooks/feature-workflow.md):
- [x] 1 service owner approval (no proto or config change; language change of one service)
- [ ] 2 service owners + platform lead (breaking proto change)
- [ ] DBA review + service owner (schema migration)

## Acceptance Criteria

See `acceptance.feature` (scenarios `@AC-*`) — the single source of acceptance truth (Constitution
**C-15**). Each `FR-N` above is covered by ≥1 tagged scenario there.

## Open Questions

- [x] Reflection — decided: kept (FR-1); the Python service serves it today.
- [x] DB TLS — decided: the pooled-Go-service connection semantics (`pgxpool.ParseConfig` on
  `DATABASE_URL`), not the ledger's `dbtls`. Python never verifies the server certificate
  (`ssl.CERT_NONE` unless `sslmode=disable`) and ingest has no `DATABASE_CA_CERT`. Design must state
  what pgx does with each DSN ingest is deployed with today and letter any difference.
- [x] Exception text in stored columns and events — decided: FR-10(b). Design must list every
  consumer that parses such text (agent error allow-lists, UI) and show none depends on the Python
  wording.
- [x] MCP client — decided: the official Go SDK client, with interop proven against a real
  Streamable-HTTP MCP server in a test; wire-level differences are FR-10(j) and (s).
- [x] Known trap (`docs/roadmap/ledger/fails.md`, "stale spec vs Phase-3 code", "assumption"
  entries for ingest): expected values are generated by running the Python implementation, never by
  hand; the dedup SQL and advisory locks get their first real-database tests in this feature.
- [x] Log-shape consumers — decided: FR-10(a) stands; design recon enumerates every alert, query and
  registry entry that matches an ingest log line, and each one found is updated in the same change
  (FR-11).
- [x] `WAIT_FOR` boot ordering in the compose files — decided: dropped with the shell entrypoint
  (distroless image), as in feature 393; the config-snapshot gate (90 s) and `depends_on` health
  conditions carry the ordering. Design confirms per compose file.
- [x] `page_token` lexical edges (`" 5 "`, `"+5"`, `"1_000"` parse in Python `int()`; a negative
  offset fails in SQL) — design generates the vector by running Python and either matches it or
  letters the difference.
