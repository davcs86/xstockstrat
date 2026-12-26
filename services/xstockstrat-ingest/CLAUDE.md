# xstockstrat-ingest — CLAUDE.md

<!-- context-forge:constitution-pointer:start -->
> **Constitution:** non-obvious local invariants (proto-free repository, `page_token`-as-int-offset, `QuerySignals` producer semantics, a stop is not a failure, `pycompat` as a wire contract) live in [`docs/context-constitution.md`](docs/context-constitution.md); defects (restart re-drives already-finalized chunked backfill jobs) in [`docs/context-constitution-findings.md`](docs/context-constitution-findings.md). Inherits the root [`PLAT-*` constitution](../../docs/context-constitution.md).
<!-- context-forge:constitution-pointer:end -->

## Role

Go gRPC service that orchestrates historical data backfills, normalises raw data payloads, and **persists newsletter/external signals** to TimescaleDB. Does **not** call Alpaca directly — delegates all market data fetching to xstockstrat-marketdata. Publishes job lifecycle events to xstockstrat-ledger.

## Docker Build Pattern

Go pattern — see `docs/patterns/docker-build.md` for multi-stage builder, static binary compilation (`CGO_ENABLED=0`), and distroless final images.

The image has no shell, so the compose healthcheck is the exec form `["CMD", "/app/service", "healthcheck"]` (gRPC health over mTLS on `127.0.0.1:$GRPC_PORT`) in both `docker-compose.yml` and `deploy/homelab/compose.yml`, and the service takes no `WAIT_FOR` (root PLAT-N2).

## Code layout

| Path | Holds | Note |
|---|---|---|
| `cmd/server` | Boot order, shutdown budget, server options, the `healthcheck` subcommand | The port is bound only after the config snapshot and the reconcile pass; jobs are resumed after that |
| `internal/service` | The 12 RPCs, their validation order and status texts | |
| `internal/backfill` | Chunk planner, job engine, live limiter, cancel set, `symbol_results` | No SQL, no pgx |
| `internal/handoff`, `internal/poller` | The two background loops | |
| `internal/signals`, `internal/sources` | Signal ingest path; source and template rules | |
| `internal/repository` | Every SQL statement | Proto-free (INGEST-1) |
| `internal/authz`, `internal/middleware`, `internal/lifecycle` | Owner gate and grants; propagation, error mapping, panic recovery; stop-aware error handling | |
| `internal/pycompat` | JSON, truthiness and text rules inherited from the Python service | INGEST-16 |
| `internal/mtls`, `internal/config/watchcore.go`, `internal/telemetry/{shutdown,logbridge,hostlabel,client}.go`, `internal/middleware/propagation.go` | Byte-identical to the other Go services' copies | Edit every copy or none (`scripts/check-watcher-copies.py` guards `watchcore.go`) |

The `go-lint` coverage gate (40%) does not count `cmd`, `handler`, `repository`, `telemetry` or `service`.

## Authorization

`CancelBackfill` is **admin-gated** — it aborts `PERMISSION_DENIED` ("admin scope required")
unless the propagated `x-access-scope` carries the ADMIN bit (`0x04`), via
`authz.IsAdmin`.

`TriggerBackfill` (the provider-quota-spending op) is **admin, or the self-serve envelope**
(feature 343). The admin path is unchanged. A caller without the ADMIN bit is accepted only when
every one of these eight conditions holds; otherwise it aborts `PERMISSION_DENIED` with the token of
the **first** condition that fails, in this order:

| # | Condition | Token |
|---|---|---|
| 1 | exactly one symbol | `multi_symbol` |
| 2 | `data_kind` is UNSPECIFIED or BARS | `data_kind` |
| 3 | `fill_mode` is `GAPS_ONLY` | `fill_mode` |
| 4 | `overwrite` is false | `overwrite` |
| 5 | `range` has a start and an end, start before end | `range_unset` |
| 6 | `range` spans at most `backfill.self_serve_max_range_days` days | `range_too_long` |
| 7 | no `callback_url` | `callback_url` |
| 8 | `x-user-id` is set and is not `system` | `no_user` |

The detail is `self-serve backfill denied: <token>`; for `range_too_long` it ends with a space and `(max <N> days)`,
where `<N>` is the configured cap. The token set and format are a wire contract read by the UI and the
agent, pinned by `tests/fixtures/self_serve_denial.json`. A self-serve request is also **de-duplicated
per symbol**: when a QUEUED or RUNNING job already lists the symbol, it aborts `ALREADY_EXISTS`
("a backfill for <symbol> is already queued or running", without the other job's id). The check and
the insert run in one transaction under `pg_advisory_xact_lock`. Admin requests are never
de-duplicated.

`ManageSignalSource` is **owner-gated** (feature 224,
§ Ownership below). **Feature 143**: `TriggerBackfill` also rejects any
timeframe other than `1d` (`INVALID_ARGUMENT`), independent of the admin gate — only daily bars are
servable platform-wide, so a `15m`/`1h` job is refused before it is persisted or spends provider
quota. Its chunk-runner retry loop also treats a permanent `INVALID_ARGUMENT` from marketdata's
own `1d`-only gate as non-retryable (no 2s/4s/8s backoff on a request that can never succeed).

### Ownership (feature 224)

Signal sources and signals are **private to their owner** (`user_id`, from the `x-user-id` header via
`authz.Gate`). `signal_sources` is keyed `(user_id, slug)`, so two owners may hold the same slug.

- **Reserved `system` owner.** `user_id='system'` holds the platform's sources (the `derived`
  fundamentals producer). An inbound `x-user-id: system` is honoured only with an `x-internal-caller`
  grant covering the RPC **and** an mTLS peer SAN of `xstockstrat-analysis` (`authz.systemGrants`,
  `authz.peerHasSAN`), else `PERMISSION_DENIED`: `analysis-fundsignal` → `ManageSignalSource`,
  `IngestSignal` (the only path that writes `system` rows); `analysis-system-read` → `QuerySignals`,
  `ListSignalSources`.
- **Reserved slugs (C-10(c)).** A slug already held by `system` is reserved — no literal list. A user
  REGISTER of it → `ALREADY_EXISTS`; a `system` REGISTER of a user-held slug → `FAILED_PRECONDITION`.
  Update/(de|re)activate of a `system` source by anyone else → `PERMISSION_DENIED`; a foreign user's
  slug is `NOT_FOUND` (indistinguishable from missing), and no caller — admin included — writes another
  owner's source.
- **Reads.** `ListSignalSources` and `QuerySignals` return own + `system` rows. `QuerySignals`
  narrows with `SignalScope` (`UNSPECIFIED` = own + system, `OWN`, `SYSTEM`). An ADMIN may name
  another owner via `owner_user_id` (read-only), which emits `audit.admin_read` to ledger and fails
  closed `UNAVAILABLE` if the audit append fails (`internal/service/audit.go`).
- **Dedup is per owner** — claims live in `ingest.signal_dedup_claims`, keyed
  `(user_id, source, symbol, direction)`.
- **Identity gate.** A call with no `x-user-id` to an owner-scoped RPC (all but the backfill RPCs and
  `NormalizeRawData`) → `UNAUTHENTICATED` (`authz.Gate`), before the body runs.
- **Templates.** `ListTemplates` / `ManageTemplate` (ADMIN only) / `InstantiateTemplate` over
  `ingest.source_templates`; an instance is an independent private copy carrying
  `origin_template_id`/`origin_template_version`.

## Dependencies

| Dependency | Type | Reason |
|---|---|---|
| xstockstrat-config | gRPC WatchConfig | Live config at startup |
| xstockstrat-marketdata | gRPC write | Trigger Alpaca backfill jobs |
| xstockstrat-ledger | gRPC write | Publish backfill and signal lifecycle events |
| xstockstrat-notify | gRPC write | Alert on backfill failures; `FanoutWebhook` to validate a `callback_url` at trigger time and to hand off a finished job's webhook |
| TimescaleDB | pgx pool | Persist newsletter signals to `ingest.newsletter_signals` |

## Database

- Schema: `ingest`
- Table: `ingest.newsletter_signals` — TimescaleDB hypertable (7-day chunks by `ingested_at`)
- Table `ingest.signal_sources` — source registry; **migration `008_signal_source_health`** (feature
  083) adds `health`/`last_seen_at`/`last_error`/`signals_fed`. `IngestSignal` bumps
  `last_seen_at`+`signals_fed` (best-effort) on a fresh signal, or `last_seen_at` only (via
  `TouchSource`) on a dedup hit; `ListSignalSources` derives LIVE/STALE/DOWN health on
  read from `last_seen_at` freshness (`internal/sources`).
- Table `ingest.signal_dedup_claims` — plain (non-hypertable) side table,
  `PRIMARY KEY (user_id, source, symbol, direction)` (migration `013`, feature 224); `IngestSignal`
  atomically claims a row per submission (`INSERT ... ON CONFLICT ... DO UPDATE ... WHERE claimed_at <
  NOW() - dedup_window_hours OR conviction/valid_until differ ... RETURNING signal_id`) inside its
  own transaction. A claim miss (`WHERE` false) means the submission is a
  duplicate; the response carries `deduplicated=true` and the existing `signal_id`. Its owner-less
  predecessor `signal_dedup_keys` (migration `009`, feature 111) was dropped by migration `014`.
- Migration `013_signal_ownership_templates` (feature 224, `-- requires-env: SEED_USER_ID`): adds
  `user_id` to `signal_sources` (PK → `(user_id, slug)`) and `newsletter_signals` (index
  `(user_id, ingested_at DESC)`) — `derived` sources and their signals go to `system`, every other legacy
  row to `SEED_USER_ID`; creates `signal_dedup_claims` (seeded from `signal_dedup_keys`) and
  `source_templates`; adds the `origin_template_*` columns. Its N-1 trigger/function were dropped by
  `014` (feature 225, `-- contract-of` `013`; its down raises).
- Migration `016_seed_source_templates` (feature 335, data only): 4 `created_by = 'system'` source
  templates, and the `system` / `derived` `fundamentals` source inserted only when no owner holds that
  slug (an existing row is never modified); its down never touches `signal_sources`. System templates
  are read-only (PLAT-19). The two SEC templates carry a placeholder User-Agent contact each user must replace.
- Migration `017_signal_source_extraction_instructions` (feature 355): adds
  `signal_sources.extraction_instructions` (`TEXT NOT NULL DEFAULT ''`) and writes
  `extraction_instructions` into the four system templates' payloads with no version bump; existing
  source rows are not backfilled.
- Table: `ingest.backfill_jobs` — durable backfill job state (plain table, **not** a hypertable);
  replaces the former in-memory `self._jobs` dict. Persists status, progress (`bars_processed` /
  `bars_total`), `failed_symbols`, and timestamps so jobs survive a restart. On startup the service
  reconciles every job left `RUNNING`/`QUEUED` by a previous process to `FAILED` ("interrupted by
  restart"), then `Engine.Resume` re-drives each job that still has a chunk that is not `COMPLETED`,
  skipping a job whose persisted status is `CANCELED` (feature 261). A job canceled while `QUEUED`
  never starts: it is not flipped to `RUNNING` once a backfill slot frees. Chunk-plan progress is tracked by the `chunks_total` /
  `chunks_completed` columns.
- Per-symbol backfill results — migration `018_backfill_symbol_results` (feature 352) adds the nullable
  JSONB column `ingest.backfill_jobs.symbol_results`: the outcome and reason of every symbol that was
  not written, stored keyed by chunk (the chunk id, or `fundamentals`) and merged at read into
  `BackfillJob.symbol_results` (failed > incomplete > skipped > empty). It is never part of the webhook payload and
  is absent for a job-level failure. After a restart a job can hold `FAILED` results for symbols of
  earlier chunks that are not in `failed_symbols`.
- Backfill completion webhook — migration `015_backfill_webhook_callback` adds three nullable columns to
  `ingest.backfill_jobs`: `callback_url`, `webhook_enqueued_at`, `webhook_rejected_at`.
  - **Trigger.** A non-empty `TriggerBackfillRequest.callback_url` is judged by notify
    (`FanoutWebhook` with `validate_only`) before the job row is written. A refused URL →
    `INVALID_ARGUMENT` with notify's reason; notify refusing ingest as a caller → `FAILED_PRECONDITION`;
    notify unreachable or any other failure → `UNAVAILABLE` ("no job was created"). In all three no
    job exists. The URL is stored on the row and is not a field of the `BackfillJob` message.
  - **Hand-off and once-per-job markers** (`internal/handoff`): see INGEST-12.
- Table: `ingest.backfill_chunks` — per-chunk progress for resumable/chunked backfills (feature 054);
  FK to `ingest.backfill_jobs(job_id)` (cascade). A job is planned into time/symbol chunks
  (`chunk_window_days` × `chunk_max_bars`); chunks run in parallel (`max_concurrent_chunks`) and on
  restart any PENDING/FAILED chunks are re-driven (idempotent marketdata upsert makes re-fetch safe).
  `fill_mode=GAPS_ONLY` plans only the ranges marketdata's `GetDataCoverage` reports missing.
  After the chunks, a verify pass (feature 364) re-reads coverage: a symbol whose sessions are still
  missing gets the outcome `incomplete` (reason `missing sessions <from>..<to>[; …]`, stored under the
  reserved `symbol_results` key `gaps_only`) and the job ends `PARTIAL`, with no notify alert (the
  `ingest.backfill.completed` payload lists `incomplete_symbols`). A verify RPC error marks the symbol
  `failed`; `skipped` symbols are not verified.
  - **Fixed invariant (feature 364): head-gap lookback K = 730 days**, not a config key (aligned with
    `backfill.self_serve_max_range_days`). The first gap counts as missing only if the store holds a
    bar in the 730 days before it. Accepted residual (operator, O-1): an unfilled first gap ends
    `COMPLETED` whenever the store has no bar in those 730 days — the symbol was not yet listed, was
    never fetched before, or the request starts inside a hole longer than 730 days.
  - One-time residual (O-7): GAPS_ONLY jobs created before the feature-364 deploy carry no `gaps_only`
    marker and resume unverified.

## Config Keys Consumed

Namespace: `ingest`. Keys are listed and read as namespace-relative (`backfill.max_concurrent_jobs`); logs and
errors may print the FQN `ingest.<key>`.

| Key | Type | Default | Description |
|---|---|---|---|
| `backfill.max_concurrent_jobs` | int | `3` | Max parallel backfill jobs. A stored ≤ 0 reads as the default |
| `backfill.retry_on_failure` | bool | `true` | Auto-retry failed jobs |
| `backfill.max_retry_attempts` | int | `3` | Max retry attempts for transient backfill failures. A configured `0` (no retries) is honoured (feature 173) |
| `backfill.chunk_max_bars` | int | `200000` | Max estimated bars per backfill chunk (planner cap, feature 054). A stored ≤ 0 reads as the default |
| `backfill.chunk_window_days` | int | `90` | Time-window size (days) the chunk planner splits a range into. A stored ≤ 0 reads as the default |
| `backfill.max_concurrent_chunks` | int | `3` | Max chunks of one job fetched in parallel. A stored ≤ 0 reads as the default |
| `backfill.webhook_sweep_interval_seconds` | int | `60` | Longest wait between two webhook hand-off cycles; a terminal status write also wakes the loop, so this bounds how soon a failed hand-off is retried. A stored ≤ 0 reads as the default. Seed migration `048_webhook_fanout_callback_keys` |
| `backfill.self_serve_max_range_days` | int | `730` | Longest range, in days, a non-admin may request in one `TriggerBackfill` (feature 343). 730 = `prefix_calendar_days(200)` (300 days) + the 366-day card window; a 1000-bar warm-up needs 1830. A stored ≤ 0 reads as the default. Seed migration `051_ingest_backfill_self_serve_keys` |
| `signals.dedup_window_hours` | int | `24` | Window within which a matching (source, symbol, direction, conviction, valid_until) signal is treated as a duplicate of the owner's existing `ingest.signal_dedup_claims` claim (feature 111; per owner since feature 224). A configured `0` is honoured: it disables the dedup window (feature 173) |
| `mcp_client.poll_interval_seconds` | int | `300` | Server-side MCP query loop cadence for `mcp_client` sources (feature 166). A stored ≤ 0 reads as the default (a settable 0 cannot busy-loop). Seed migration `025_ingest_mcp_client_keys` |
| `mcp_client.request_timeout_seconds` | int | `30` | Per-call outbound MCP request timeout for `mcp_client` sources (feature 166). A stored ≤ 0 reads as the default. Seed migration `025_ingest_mcp_client_keys` |

> **`mcp_client` bearer secret (feature 166; per-user since feature 224).** An `mcp_client` source
> references an encrypted bearer at an opaque per-user key `ingest.mcp_credential.<uuid>`
> (`is_secret=true`, `user_id` = the source owner — never the slug, **not** a seeded default). It is
> written secret-first as the caller's own row via `SetConfig(is_secret=true, create_key=true,
> user_id=<caller>)` (agent `manage_signal_source`/`instantiate_template`, or the `/insights` BFF) and
> resolved by the poller via `GetSecret(user_id=<source owner>)` — exact scope, no global fallback —
> with `x-internal-caller: ingest` under config's `keyPrefixes: ['mcp_credential.']` grant, which is
> bound to the mTLS peer SAN `xstockstrat-ingest`. A missing or empty bearer marks the source
> "bearer not configured". It is never in `config_json` and never returned by any read edge.
> A secret no source of the same owner references is reclaimed by the operator orphan sweep after
> its grace window (`docs/runbooks/config-rollout.md`).

## Ledger Events Emitted

| Event Type | Trigger |
|---|---|
| `ingest.backfill.queued` | Job created |
| `ingest.backfill.running` | Job started |
| `ingest.backfill.completed` | Job done |
| `ingest.backfill.failed` | Job error |
| `ingest.backfill.canceled` | An admin canceled the job |
| `ingest.signal.ingested` | Newsletter signal persisted; carries the signal owner as `AppendEventRequest.user_id` on both paths. On the `mcp_client` loop path `correlation_id` is one id per source per poll cycle (also sent as `x-trace-id`); on the `IngestSignal` RPC path it is empty |
| `audit.admin_read` | An ADMIN read another owner's sources/signals (feature 224; 1 event on the admin's stream + 1 per foreign owner) |

## Running Tests

```bash
GOWORK=off go test -race ./...    # unit tests; no database
```

The tests behind the `dbtest` build tag need a migrated TimescaleDB (any local instance: they truncate the
`ingest` tables) and skip without `INGEST_DB_TEST_URL`. CI runs them in `ingest-db-test`:

```bash
INGEST_DB_TEST_URL='postgres://xstockstrat:devpassword@localhost:5432/xstockstrat?sslmode=disable' \
  GOWORK=off go test -race -tags dbtest -p 1 ./internal/repository/... ./cmd/server/...
```

`TestGoldenTranscripts` replays requests recorded from the Python service (`internal/testdata/golden/`) and
compares responses, peer calls and rows; the recordings cannot be made again. Which Go test replaced each
Python test: `docs/roadmap/features/397-ingest-go-port/ported-cases.tsv`.

## Observability (feature 294-signal-map-instrumentation)

- `loop tick ok` writers: `mcp_client` (300 s; `idle` when there are no mcp_client sources) and `webhook_handoff` (60 s or on a terminal backfill write; `idle` when no job awaits hand-off; no record when a hand-off failed for a reason other than a refused URL). A "bearer not configured" source counts as attempted, not failed.
- Instruments: `ingest.source.poll{outcome ok|no_bearer|config_error|all_items_failed|error}`, `ingest.source.poll.duration`, `ingest.signal.dropped{stage=extract, reason non_object|bad_symbol_direction|bad_conviction}`, `ingest.signal.outcome{path mcp_poll|rpc, outcome ingested|deduplicated|rejected|error}`, `ingest.backfill.jobs{outcome=failed}`, `template.instantiate{service, outcome}`.
- Load-bearing logs: WARN `mcp_client loop: source %s bearer not configured` (slug); ERROR `_resume_job failed`; ERROR `webhook hand-off for job %s refused by notify's caller gate`; extractor drop logs carry the slug and the item truncated to 200 characters (`logItemChars`).

## Environment Variables

> mTLS: requires `MTLS_CERT`/`MTLS_KEY`/`MTLS_CA_CERT` (fail-closed) — root `CLAUDE.md` § Environment Variable Naming Convention.

```text
APPLICATION_ENV=development         # development | production
```
