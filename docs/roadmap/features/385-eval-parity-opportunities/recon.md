# Recon: eval-parity-opportunities

**Created**: 2026-12-01
**From**: product-spec.md
**Tree**: feature/eval-parity-opportunities@56cfecf2 ⊇ origin/main-dev@8ee1b603
**Affected services**: `xstockstrat-analysis`, `packages/proto`
**Method note**: discovery was run inline by the pipeline fork, which cannot spawn subagents. Every
`path:line` below was read in this tree. Paths are under `services/xstockstrat-analysis/` unless
stated.

---

## Objective

Give 381 `pipeline-cutover` its merge-gate evidence and its pure-DB opportunity inputs:
- 368's universe job snapshots each session's signals (per user plus system) and watchlist bindings;
- a projection opportunity builder reads 369's evaluation rows and that snapshot;
- a next-morning `evaluation.legacy_parity` job compares the projection's readiness and opportunities
  with the legacy paths and writes per-session reports that 381 § 2.4 evaluates.

381 design §§ 2 and 4.2 (`origin/feature/pipeline-cutover`, approved rev 26) are binding (381 D-19).

## Codebase Map

- **`xstockstrat-analysis`** (Python)
  - **Universe job:** `make_universe_handler` (`app/jobs/data_stage.py:206`).
    - `_snapshot` is at `:252-305`. The users insert at `:293-303` is the commit point; the
      completeness check is `marked` at `:217-224`.
    - Universe chunks: delete in chunk 0, then insert per 5000 rows (`:271-291`).
  - **Owner reads:**
    - `_read_owner` (`app/jobs/data_stage.py:130-145`): held, then watchlist, then own signals, raising
      `_OwnerReadError(source)`.
    - `_read_universe` (`:154-192`): the system drain at `:162-172` fails as `system_signals` only on
      the last attempt. On a budget timeout every unread user becomes `budget`, and
      `system = set()` when the system row is `budget` (`:184-191`).
  - **Drains:** `drain_signals` / `drain_watchlist` return symbol sets (`app/engine/universe_reads.py:27-79`).
    - `UniverseReadError(partial, reason)` carries the partial set and `rpc|page_cap` (`:13-20`).
    - Bindings are the `bindings` (delisted excluded), else the flat `symbols` mirror (`:70-75`).
  - **Retention:** `_SESSION_TABLES` (`app/jobs/data_stage.py:78-85`), used by `_retention_plan` (`:195-203`).
  - **368 schema:**
    - `data_stage_users` (`migrations/032_symbol_data_stage.up.sql:10-14`): CHECK
      `snapshotted = (failed_source IS NULL)` and the `failed_source` enum.
    - `data_stage_universe` (`:15-18`).
    - `symbol_bar` (`:38-45`).
  - **369 parity job:** `make_parity_handler` (`app/jobs/evaluation_parity.py:252`).
    - Page SQL `_PAGE_SQL` (`:50-85`); `live_coverage` (`:130-149`).
    - Report insert-once with `ON CONFLICT DO NOTHING` (`_INSERT_SQL`, `:87`).
  - **Enqueue:** the parity job is enqueued from `EvaluationEnsure`
    (`app/engine/evaluation_ensure.py:232-234`, `enqueue_parity`). The `_WINDOW_SQL` parity clause is
    at `:38-50`; `count_by_run(aux_run_id(PARITY_KIND, …))` at `:348`.
  - **Handler registry:** `build_registry(settings, *, marketdata, portfolio, ingest, indicators, cfg)`
    (`app/jobs/__init__.py:18-57`). Handlers get stubs, never the servicer.
  - **Legacy readiness:** `EvaluateReadiness` (`app/handlers/servicer.py:4112-4215`; helpers `_fetch_bars_paged` `:1531`, `_formula_fundamentals` `:1964`, `_load_fundamentals_snapshot` `:2014`, `_load_benchmark_bars_windowed` `:2058`, `_recent_range` `:7007`) assembles:
    - `_recent_range(_READINESS_LOOKBACK_DAYS)`;
    - `_load_benchmark_bars_windowed`;
    - `_formula_fundamentals`;
    - per symbol, `_load_fundamentals` and `_load_fundamentals_snapshot`, on `sem=self._bars_fetch_sem`;
    - `compute_readiness_row` (`app/services/readiness.py:37-80`) with `fetch_bars=self._fetch_bars_paged`.
  - **Semaphores:** `_bars_fetch_sem` (`servicer.py:595`) and `_readiness_materializer_bars_sem` (`servicer.py:635`).
  - **Legacy opportunity compute:** `_compute_opportunities` (`servicer.py:5701`).
    - Signal fold, with strict `>` on raw conviction from an initial `-1.0` (`:5828, :5997-6008`).
      The thesis is set once: the first headline that raised the best.
    - Zeroed and sentinel rows at `:6325-6345`.
  - **Legacy action and keys:** `_resolve_action_tag` (`servicer.py:7293-7315`), `_action_for`
    (`:7049-7062`), `_opportunity_key` (`:7262`).
  - **Legacy store:**
    - `analysis.opportunities` (`migrations/011_opportunities.up.sql`) holds **current state only**,
      with `PRIMARY KEY (user_id, opportunity_key)` and `computed_at`, plus `composite_score` /
      `symbol_score` (`migrations/023…`).
    - `opportunity_compute_state(user_id, computed_at, valid_until)` (`migrations/023_opportunity_compute_state.up.sql`,
      plus 030's `live_only_cursor`).
    - `replace_for_user` and the heal: `app/repositories/opportunities.py:92-186`.
  - **369 bars:** `load_primary_bars` (`app/jobs/evaluation_inputs.py:104-123`).
    - It reads `GetBars` with `WINDOW_DAYS = 400` ending `day_end`, filtered to `<= day_end`.
    - `symbol_bar` is joined to gate evaluation (`app/jobs/evaluation.py:40, 72`).
  - **Telemetry:** `record_data_stage_snapshot_user` (`app/telemetry.py:690`) and
    `record_evaluation_parity` (`:752`).
  - **Last migration:** `033_strategy_eval_projection` (next free is `034`; config `063`).
- **`packages/proto`**
  - `analysis.v1.Opportunity`: max field number on main-dev is 25, so 26 is free
    (`packages/proto/analysis/v1/analysis.proto`).
  - Date-as-string precedent: `common.v1` `first_unservable_date` (`packages/proto/common/v1/common.proto:177`).
  - `ExternalSignal` has `source = 1`, `direction = 3`, `conviction = 4`, `headline = 7` and
    `conviction_provided = 12` (`packages/proto/ingest/v1/ingest.proto`).
  - `WatchlistBinding` has `symbol = 1`, `strategy_id = 2` and `delisted = 4`
    (`packages/proto/portfolio/v1/portfolio.proto`).

## Patterns to REUSE

- **Folding drains:** reuse the paging loop and `UniverseReadError` of `drain_signals` /
  `drain_watchlist` (`app/engine/universe_reads.py:27-79`). The new folds return the partial fold on
  error, as `partial` does today.
- **Snapshot writes:** follow the universe's block-chunked delete-then-insert
  (`app/jobs/data_stage.py:269-288`), all before the users insert (`:293-303`).
- **Retention:** add both tables to `_SESSION_TABLES` (`app/jobs/data_stage.py:78`).
- **`evaluation.legacy_parity`:** mirror 369's `make_parity_handler` shape:
  - insert-once report;
  - `PARITY_BUDGET_S` self-stop and `truncated` flag;
  - detail lines capped at `PARITY_DETAIL_LIMIT`;
  - `record_evaluation_parity`;
  - aux-job enqueue (`aux_job`, `aux_run_id`; `app/engine/evaluation_ensure.py:119`, `app/jobs/evaluation.py:179`).
- **Readiness equality:** reuse `readiness_equal` / `_close` with `PARITY_TOLERANCE = 1e-9`
  (`app/jobs/evaluation_parity.py`).
- **Coverage:** reuse `live_coverage` (`app/jobs/evaluation_parity.py:130-149`) unchanged.
- **Legacy readiness row:** reuse `compute_readiness_row` (`app/services/readiness.py:37`), the single
  compute path.
- **Legacy action derivation:** reuse `_action_for` / `_resolve_action_tag` and `_opportunity_key`
  (`servicer.py:7049, 7262, 7293`) instead of re-encoding the rules.
- **Symbol normalization:** use `_normalize_symbol` (`servicer.py:7065`) everywhere.

## Existing Business Rules (preserve / extend)

Read from `services/xstockstrat-analysis/acceptance/symbol-data-stage.feature` (61 scenarios),
`strategy-eval-projection.feature` and the opportunity/readiness suites.
- **PRESERVE `@AC-3`** "A user whose read fails on every attempt is left out without losing the others"
  (`symbol-data-stage.feature:37`). Its case is a **watchlist** failure, which D-24 leaves unchanged.
  No promoted scenario covers a signals-read failure (grep: no `"signals"`/`system_signals` failure
  scenario in any suite), so D-24 is **EXTEND** (new signal-source scenarios), not CHANGE, of the
  durable suite. 381 § 2.1 calls it a "signed C-16 CHANGE"; see Risks R-1.
- **PRESERVE `@AC-44`** "A failed read on an early attempt writes nothing and is retried" (`:325`):
  also a watchlist case. A signals page cap is a new **EXTEND** case.
- **PRESERVE `@AC-41`** "A complete snapshot is reused, never rewritten" (`:304`). It must hold with
  the two new tables written before the users commit.
- **EXTEND `@AC-62`** "A user not fully read within the read budget is left out" (`:439`): adds the
  kept system set.
- **PRESERVE** "A system-scope signal is in every snapshotted user's universe" (`:229`): universe
  membership is unchanged; the snapshot only adds tables.
- **PRESERVE** 369's `strategy-eval-projection.feature` (69 scenarios): 385 adds no evaluation
  behaviour and does not touch `analysis.evaluation_parity`.
- **PRESERVE** every legacy opportunity and readiness suite: 385 serves nothing. The builder is not
  wired to any RPC (381 FR-7).

## Dependencies

- **Proto:** `analysis.v1.Opportunity.session_date = 26`, additive (`string`, `YYYY-MM-DD`, per
  repo precedent).
- **Migration:** analysis `034` (next free on `origin/main-dev`). 381's analysis migration renumbers
  after it (381 S-4).
- **Config keys:** none new. Kill switches reuse `pipeline.data_stage_enabled` (snapshot) and
  `pipeline.evaluation_enabled` (builder and parity job), as 369's parity job does.
- **Inter-service edges:** the parity job's legacy readiness calls marketdata (`GetBars`,
  fundamentals, sector) and indicators, as `EvaluateReadiness` does. No ingest or portfolio calls at
  compare time.
- **Env vars / ports:** none.

## Risks / Not-found

- **R-1, C-16 label mismatch with 381 § 2.1.** 381 says D-24 is a "signed CHANGE of `@AC-3`" and
  "`@AC-44` becomes CHANGE for a signals page cap". Both promoted scenarios test **watchlist** reads,
  which D-24 does not alter. The behaviour 381 binds is unchanged; only the C-16 classification
  differs (EXTEND with new scenarios). This is a classification correction, not a behavioural
  deviation from 381 § 2. It needs the user's sign-off at this design gate.
- **R-2, the legacy store is current state only.** `analysis.opportunities` has
  `PK(user_id, opportunity_key)` and keeps no history. A comparator at 07:00 NY sees whatever the
  last compute wrote:
  - after New York midnight following S, the row is `not_comparable{window}` (381 § 2.3);
  - before S's close (for example when the 00:00 UTC daily refresh failed and the last full compute
    was on S−1), it carries S−1 state.

  381 § 2.3 has no bucket for that second case. See the design debate.
- **R-3, readiness needs servicer-held loaders.** `_load_benchmark_bars_windowed`,
  `_formula_fundamentals`, `_load_fundamentals`, `_load_fundamentals_snapshot` and
  `_fetch_bars_paged` are `AnalysisServicer` methods. Job handlers receive stubs only
  (`app/jobs/__init__.py:18-57`).
- **R-4, stratified sample size.** 381 § 2.2 says "~100 pairs … take the first per stratum", which
  yields one pair per stratum. With a single user (homelab staging) the strata may be few, so "≥ 50
  compared pairs" (381 § 2.4) may be unreachable without round-robin over strata up to 100.
- **R-5, tie between the user row and the system row** on equal best conviction (read = max over
  the two). This affects direction and thesis only. Legacy order is the drain order. Pin "user row
  wins on tie".
- **Known traps (ledger):**
  - `fails.md:4067`: migration numbers shift at execute time; re-derive `034` at `/sdd-spec` and
    before merge.
  - `fails.md:4114`: parity from the raw DB form; read `analysis.opportunities` rows, not RPC output.
  - `fails.md:4271-4273`: bounds as invariants.
  - `fails.md:1540-1548`: enumerate every caller of a changed flag. `snapshotted` is read by the
    evaluation shard SQL and by 369 parity's `in_snapshot`.
- **Not found:** none. Every path named in 381 §§ 2 and 4.2 resolved in this tree, give or take a
  few lines of drift (for example `servicer.py` sentinels at `:6325-6345` versus 381's `:6332-6359`).

## Recommended Scope

Full design.
- One migration.
- Data-stage edits confined to `universe_reads.py` (two folding drains) and `data_stage.py`
  (`_read_owner`, `_read_universe`, `_snapshot`, `_SESSION_TABLES`).
- A new module for the builder (pure DB reads, callable from a job connection and later from 381's
  servicer).
- A new job module `evaluation_legacy_parity.py` plus ensure wiring.
- An additive proto field.
- No RPC, UI or agent change.
