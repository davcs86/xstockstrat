# xstockstrat-ingest — Constitution Findings

Defects and drift surfaced by `/context-constitution` on 2026-07-24; last refreshed 2026-12-25 for the
Go port (feature 397), which preserved every open defect below on purpose. For triage/fixing, not
governance. Resolved entries keep the Python paths they were written with (`a2fca28`).

## Documentation that lies (docs claim behavior the code lacks)

None open.

## Dead / orphaned code

| What | Why it looks dead | Evidence |
|---|---|---|
| `signal_sources.extractor_module` (found 2026-11-04) | Stored and echoed but never resolved: a registered `extractor_module` has no runtime effect. Since feature 355 ingest writes `app.extractors.noop` for every `mediated_*` source on register and on each update. Since feature 397 no stored label names an existing module; harmless because nothing resolves it (accepted risk, a separate defect owns the fix) | `internal/sources/write.go`, `internal/poller/loop.go#poll` |

## Latent bugs (looks broken, not merely non-obvious)

| Issue | Impact | Evidence |
|---|---|---|
| **Restart re-drives already-finalized chunked jobs** (found 2026-11-04): `JobsWithIncompleteChunks` selects the jobs of every chunk that is not COMPLETED with no job-status filter, and `resume` skips only a persisted `CANCELED` row — so a job already finalized `PARTIAL` or `FAILED`, or `COMPLETED` with a chunk left RUNNING before feature 401 (including one that failed on a permanent `INVALID_ARGUMENT`) is flipped back to `RUNNING` and re-spends provider quota on every restart. Fundamentals jobs have no chunks and are never resumed. A re-driven GAPS_ONLY job also verifies again (two `GetDataCoverage` calls per symbol). | Repeated provider spend, and a finalized job silently re-opened. Action: filter on job status, or mark permanent chunk failures terminal. | `internal/repository/chunks.go#JobsWithIncompleteChunks`, `internal/backfill/engine.go#Resume`, `#resume` |
| **`cancelSet` entries leave only when a runner observes them** (found 2026-11-04, low): canceling a job whose runner has already exited leaves a stale id in the set until restart. | Harmless with one instance (INGEST-10). | `internal/backfill/engine.go#Cancel`, `#finalize` |
| **Resume-before-hand-off ordering is not guaranteed** (found 2026-11-13, low): `start` runs the hand-off loop only after `Resume` returns, but `Resume` only starts each `resumeJob`; the RUNNING write happens later in its goroutine, and the server is already serving, so a `CancelBackfill` or a terminal write can wake the loop first. | An early cycle can hand off `FAILED` for a reconciled job that is about to be re-driven — the once-per-job violation INGEST-12 exists to prevent; the window is small. | `cmd/server/app.go#start`; `internal/backfill/engine.go#Resume`, `#resume`; fix: await the RUNNING writes before returning, or gate the first cycle |
| **A resumed job's progress counters are overwritten with resumed-only counts** (found 2026-12-02): `chunkRun` starts at zero and writes `bars_processed` / `chunks_completed` after each chunk; `resume` passes only the incomplete chunks | a job with 8/10 chunks done before a restart ends at `chunks_completed=2` of `chunks_total=10`; if the resumed chunks all fail it ends `FAILED` ("no chunk made progress") despite earlier progress | `internal/backfill/engine.go#resume`, `#run`, `#finalize` |

The defects found while porting have their own reports: `docs/reports/2026-12-25-ingest-*-defect.md`.

## Open questions (unresolved *why* — needs a maintainer)

- `poll` discards the namespace half of `credentials_ref` and `ResolveSecret` always uses the watcher's own namespace, so a non-`ingest` prefix silently resolves under `ingest` — intended? `internal/poller/loop.go#poll`, `internal/config/config.go#ResolveSecret` — status: **open**
- `ListBackfillJobs` and `GetBackfillStatus` carry no admin or owner gate, while `TriggerBackfill` is admin or the self-serve envelope and `CancelBackfill` is admin-only — is platform-wide read of backfill jobs intended for every authenticated caller? `internal/service/backfill.go` — status: **open** (found 2026-11-04)
- `chunkRun.missing`: a head gap with an unset `start` fails the verify (`FAILED "coverage verify failed"`) — can marketdata `GetDataCoverage` return a gap without a start? (found 2026-12-02; owner: xstockstrat-marketdata) — status: **open**

## Resolved

- **RESOLVED (feature 397) 2026-12-25 — Go port**: the two misleading `app/main.py` comments about resume, the misnamed `tests/test_mcp_client_loop.py#test_cycle_reads_namespace_prefixed_request_timeout_key` and the dead module `app/extractors/noop.py` were deleted with the Python service (the last one reverses operator ruling O-2 of feature 323; the stored label stays). `CLAUDE.md` now lists `ingest.backfill.canceled` and the four-way outcome precedence. The open question about interpolating the system owner's name into SQL is moot: `internal/repository/sources.go#scopePredicate` holds the only literal.

- **RESOLVED (feature 323) 2026-11-27 — dead `app/extractors/example_simple_email.py` and the non-MCP input dataclasses**: the example extractor and its only importer `tests/test_extractor.py` are deleted, and `base.py` no longer defines `SimpleEmailInput`, `EmailAttachmentInput`, `LinkedEmailInput`, `SimpleWebsiteInput` or `AuthenticatedWebsiteInput` (`RawInput = McpClientInput`, ~L18). `noop.py` stays open above (O-2).
- **RESOLVED 2026-11-27 — `mcp_client` loop `ingest.signal.ingested` events carried no owner or trace id (feature 313)**: `app/handlers/servicer.py#_ingest_external_signal` now sets `AppendEventRequest.user_id=owner`, and `app/engine/mcp_client_loop.py#poll_one_source` mints one id per source per poll cycle, persisted as the event's `correlation_id` and sent as an `x-trace-id` header. The loop still sends no `x-user-id` header (the ledger reads the request field first). The `IngestSignal` RPC path keeps an empty `correlation_id`.

- **RESOLVED 2026-11-10 — seeded `ingest.*` config keys never read (025/005 bare seed rows vs full-dotted readers)**: readers are now namespace-relative and match the bare seed rows — `app/engine/mcp_client_loop.py#run_one_cycle` (`"mcp_client.request_timeout_seconds"` ~L191), `#run_mcp_client_loop` (`"mcp_client.poll_interval_seconds"` ~L232), `app/config/watcher.py#backfill_chunk_max_bars` and siblings (`"backfill.*"` ~L111-140) (feature 304); config migration `041_heal_config_keys_to_reader_catalog` catalogs every ingest reader (~L129-136). INGEST-9 is retired with it.

- **RESOLVED 2026-11-10 — dead config key `ingest.backfill.default_timeframe`**: dropped from `CLAUDE.md` § Config Keys Consumed by commit `adf411c3`; `rg default_timeframe` over `services/xstockstrat-ingest/app`, `services/xstockstrat-ingest/CLAUDE.md` and `services/xstockstrat-config/migrations` = zero hits. The servicer's hardcoded `"1d"` is now undocumented rather than mis-documented.

- **RESOLVED 2026-11-10 — banner half of the banner / `TRADING_MODE` row**: the `CLAUDE.md` constitution banner no longer lists the stale "9 dead config keys, unimplemented dedup" defects; it names the restart re-drive latent bug instead (commit `adf411c3`). The `TRADING_MODE` half stays open above.

- **RESOLVED 2026-10-19 — doc-lie `ingest.backfill.default_timeframe` documented as live**: `CLAUDE.md` config table (~L125) now self-labels the key "**Documented, not yet wired** — the servicer hardcodes `"1d"`", so the docs no longer claim a behavior the code lacks. The underlying dead key is re-filed under Dead / orphaned code.

- **RESOLVED 2026-10-14 — dead code `signal_sources.get_active_source`**: grep for `get_active_source` across the service's `*.py` (including tests) returns zero hits; the function was deleted.

- **RESOLVED 2026-09-03, superseded by feature 304 (see above)** — the two `ingest.mcp_client.*` reads were later moved to bare namespace-relative keys; INGEST-9 is retired.
- *Moved 2026-12-02 from an open section (already marked resolved in place):* ~~CLAUDE.md "Ledger Events Emitted" lists `ingest.data.normalized`~~ **STALE premise (resolved 2026-08-27):** the current CLAUDE.md table lists only the 5 real events (no `ingest.data.normalized`), so the documentation no longer lies. The underlying code fact still holds — `NormalizeRawData` counts rows and emits no ledger event (`servicer.py#NormalizeRawData` (~L911-923)) — but it is no longer a doc contradiction; kept for history / a maintainer note on whether normalize *should* emit — `CLAUDE.md` "Ledger Events Emitted" (no `data.normalized`) vs `servicer.py#NormalizeRawData` (~L911-923) — Closed as doc-lie; optionally decide whether normalize should emit
- *Moved 2026-12-02 from an open section (already marked resolved in place):* ~~**Dead indicators-only `sandbox_*` helpers**~~ **RESOLVED (feature 244)**: deleted with their tests; the file used to carry `sandbox_timeout_ms`/`sandbox_memory_bytes`/`sandbox_allowed_imports` (`watcher.py#sandbox_timeout_ms`/`#sandbox_memory_bytes`/`#sandbox_allowed_imports`, ~L168-178) that no ingest code calls (ingest runs no sandbox). ~~The identity clause (docstring + `client_id="indicators-…"`) was **RESOLVED by feature 174**~~: docstring is now "Config watcher for xstockstrat-**ingest**" and `client_id=f"ingest-{id(self)}"` via `_build_watch_request()`. — resolved — n/a (helpers removed)
- **Resolved 2026-12-02** — row was already marked RESOLVED in place; moved out of the open table. *Was:* **Updated 2026-08-07**: this row previously claimed CLAUDE.md documents 9 `ingest.signals.*` config keys (per-source enabled, default_window_days, default_conviction, dedup_window_hours), none read anywhere — Stale — CLAUDE.md now documents only one `ingest.signals.*` key, `dedup_window_hours`, and it *is* read and genuinely enforced: bound as `$7` in the dedup claim query's `WHERE` clause (feature 111, migration `009_signal_dedup_keys.up.sql`), gating whether a matching signal is treated as a duplicate — `CLAUDE.md` config table (~L131) vs `servicer.py#_ingest_external_signal` (claim query ~L1041-1070), `app/config/watcher.py` (`ingest.signals.dedup_window_hours` ~L215) — Resolved — row kept for history, not an open action
- **Resolved 2026-12-02** — feature 322 (`45889bb`): the env block lists only `APPLICATION_ENV`; `app/config/watcher.py#resolve_trading_mode` resolves nowhere; pinned by `tests/test_config_watcher.py#test_watch_request_never_carries_trading_mode`. (Supersedes the older Resolved note that "the `TRADING_MODE` half stays open".) *Was:* `CLAUDE.md` Environment Variables lists `TRADING_MODE` (banner half resolved 2026-11-10, see Resolved) — `watcher.py#ConfigWatcher` still resolves `TRADING_MODE` — the repo-wide docs-vs-code disagreement in the root findings — `services/xstockstrat-ingest/CLAUDE.md` env block (~L176); `app/config/watcher.py#resolve_trading_mode` (~L40), `#_build_watch_request` (~L70) — Refresh the env block

## Filed as defect reports (2026-10-19)

The open rows above were re-verified against `1302e6d` and recorded as `docs/reports/` defects
(status sidecar `open`) for `/sdd-triage --from-report`. A row stays here until its report is resolved.

| Report | Title |
|---|---|
| `2026-10-19-dead-config-keys-defect` (pruned 2026-11-10; `git show adf411c3:docs/reports/2026-10-19-dead-config-keys-defect.md`) | Documented config keys that no code reads (ledger, notify, trading, marketdata, ingest) |
| `2026-10-19-ingest-claude-md-drift-defect` (pruned 2026-11-10; `git show adf411c3:docs/reports/2026-10-19-ingest-claude-md-drift-defect.md`) | Ingest CLAUDE.md banner lists fixed defects; QuerySignals docstring says "active" |
| `2026-10-19-ingest-mcp-loop-ledger-events-ownerless-defect` (report pruned — `git log --diff-filter=D -- docs/reports/`) | mcp_client loop ledger events are stored with a NULL owner |
| `2026-10-19-orphaned-code-defect` (report pruned — `git log --diff-filter=D -- docs/reports/`) | Orphaned modules, scripts and dependencies across services |

---
_Surfaced by [context-forge](https://github.com/davcs86/agent-plugins). Defects to action, not rules. Re-run `/context-constitution` to refresh._
