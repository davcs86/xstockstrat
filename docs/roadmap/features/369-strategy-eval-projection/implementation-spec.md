# Implementation Spec: strategy-eval-projection

**Status**: `pending`
**Created**: 2026-11-29
**Feature**: `docs/roadmap/features/369-strategy-eval-projection/feature.md`
**Total Steps**: 39
**Feature Branch**: `feature/strategy-eval-projection`

---

## Execution Summary

The steps follow design.md, which is the authority for behaviour. A step that says "as design.md
§ N" adds only the file, symbol and test seams; decisions are cited as `D-n` (debate.md) and this
spec's own choices as `S-n` (below). Paths in a step are relative to that step's **Service**
directory unless they start with `packages/`, `docs/`, `scripts/` or `services/`.

**Feature 368 comes first.** Feature 368 (`symbol-data-stage`) is `implementation-ready` and none
of its code exists on this tree. Every symbol this spec takes from it is cited as "368 Step N" (its
`implementation-spec.md`) and marked **Not found** here. `/sdd-execute` starts this feature only
after 368 is on `main-dev`, and re-runs the Codebase Evidence of each step against that tree
(context.md § Open Threads).

1. **Proto (Steps 1-2, one unit).** The two additive `stored_only` booleans.
2. **Marketdata (Steps 3-4).** `GetBars` and `GetSectorAsOf` honour the flag. Marketdata lands
   first because it deploys first; an analysis read that sets the flag against an older marketdata
   would warm the universe.
3. **Config and readers (Steps 5-7, one unit).** Config `063` (two keys), the stored set, the docs
   rows, the `JobGraphSettings` accessor and the servicer accessor. One commit, because CI's
   whole-tree wiring check fails on a seeded key nothing reads.
4. **Schema (Step 8).** Analysis `033`: five tables.
5. **Seams in shared code (Steps 9-14).** `trace_rule` and `resolve_cooldown_days` (9-10), the
   repository additions (11-12), the telemetry instruments and the dead-tuple gauge (13-14). Each
   keeps existing callers' behaviour and is used by every later handler.
6. **Run and shard jobs (Steps 15-16).** The module, its key helpers, the evaluation universe and
   the two parent handlers, with the test fixtures.
7. **Symbol job (Steps 17-24).** Two seams that need no database: the job-local indicators wrapper
   with the symbol-level loaders (17-18), and the evaluation of one strategy with the state fold
   (19-20). Then the handler that reads, composes them and writes (21-22), then the cases in which
   it makes no call or defers (23-24).
8. **Database-only jobs (Steps 25-30).** Closing (25-26), the dispatcher (27-28), retention (29-30).
9. **Run control (Steps 31-32).** `EvaluationRuns` and `EvaluationEnsure`.
10. **Parity (Steps 33-34).**
11. **Read path (Steps 35-36).** The projection branch of the two readiness RPCs.
12. **Wiring (Steps 37-38).** `build_registry`, `app/main.py`, the end-to-end tests.
13. **Docs (Step 39).**

**Atomic units and red before green (P-06, C-08).** Every `service` step commits together with its
`test` step (`**Lands with**`). Inside a unit the order is: write the `test` step's cases, run them
against the tree before the unit and capture the failure of the case marked RED; apply the `service`
step; run the union of both steps' `**Verification**`. In every unit the `test` step has
the lower number, so an executor that follows step numbers meets the test first (S-3). In the
Steps 5+6+7 unit the order is test, config, reader; its RED is the case marked RED in Step 5,
captured before Steps 6 and 7 are applied.

**Consumer surfaces (C-14).** None. The product spec marks the feature a shadow feature: no
`xstockstrat-ui` segment and no `xstockstrat-agent` tool consumes it, no alert is sent and no
ledger event is appended. The operator reads the parity report in the logs, telemetry and
`analysis.evaluation_parity`. No UI or agent step exists; that is a decision, not an omission.
Flipping `projection.read_source` and moving `ListOpportunities` are deferred to the named
follow-up `pipeline-cutover` (program feature 4).

**Tree.** `ccr-d10c1761-fxpr1d@97ebd9b4` = `origin/main-dev@bc497728` plus docs-only commits.
`origin/main-dev` (`a030795d`) is five commits ahead (`df9532c8`, `2d802133`, `4b10e2ac`,
`0cac174d`, `a030795d`: `xstockstrat-ui`, `xstockstrat-agent`, `xstockstrat-identity`,
`.github/dependabot.yml`, `scripts/testdata/oidc-issuer-vectors.json` and docs). Same deviation
from `docs/sdd/tree-freshness.md` as the earlier phases: the feature directory exists only on the
harness branch, so the tree was not switched to `main-dev` and `origin/main-dev` was not merged.
No file a step touches or cites differs: `git diff --stat bc497728 HEAD -- services packages
scripts .github docs/patterns docs/runbooks docs/sdd` is empty, and `git diff --name-only
HEAD...origin/main-dev` lists no path under `xstockstrat-analysis`, `xstockstrat-marketdata`,
`xstockstrat-config`, `xstockstrat-indicators` or `packages/proto`. Discovery was run inline (no
`codebase-discovery` digest was spawned), on this tree.

## Scenario Coverage (C-15)

| Scenario | Steps |
|---|---|
| `@AC-1` | 15 (one symbol child per universe symbol, epoch `S#1`), 37 (the stored job rows carry run id `evaluation:S#1`) |
| `@AC-2` | 15 (no child for a symbol with no bar record), 25 (closing writes no row for it) |
| `@AC-3` | 15 |
| `@AC-4` | 21 |
| `@AC-5` | 19 (the failure kind), 21 (the stored rows) |
| `@AC-6` | 21 |
| `@AC-7` | 19 |
| `@AC-8` | 19 (the fold continues from the stored state), 21 (after a restart, one `GetBars`, `state_source` `chained`) |
| `@AC-9` | 21 |
| `@AC-10` | 17 (bars after `day_end` are dropped), 19 (decision `neither`) |
| `@AC-11` | 21 |
| `@AC-12` | 21 |
| `@AC-13` | 19 (no transition), 21 (no outbox row) |
| `@AC-14` | 27 |
| `@AC-15` | 35 |
| `@AC-16` | 35 |
| `@AC-17` | 35 |
| `@AC-18` | 33 |
| `@AC-19` | 33 |
| `@AC-20` | 31 |
| `@AC-21` | 31 (the ensure creates nothing), 37 (no job and no row end to end) |
| `@AC-22` | 27 (the dispatcher holds no stub), 37 (0 notify and 0 ledger calls end to end) |
| `@AC-23` | 29 |
| `@AC-24` | 35 |
| `@AC-25` | 35 |
| `@AC-26` | 13 |
| `@AC-27` | 17 (the request, `stored_only`), 21 (one call for five strategies of two users) |
| `@AC-28` | 19 (the cooldown anchor blocks the entry), 21 (no outbox row) |
| `@AC-29` | 33 |
| `@AC-30` | 21 |
| `@AC-31` | 15 (the shard omits complete symbols), 31 (pass 2 is created) |
| `@AC-32` | 23 |
| `@AC-33` | 23 |
| `@AC-34` | 17 (the benchmark read: error, stale, empty), 19 (which strategy defers) |
| `@AC-35` | 17 (the filings read), 19 (which strategy defers) |
| `@AC-36` | 19 |
| `@AC-37` | 23 |
| `@AC-38` | 23 |
| `@AC-39` | 25 |
| `@AC-40` | 25 |
| `@AC-41` | 31 |
| `@AC-42` | 31 |
| `@AC-43` | 23 (switch off: nothing written, marker not complete), 31 (the next pass is created when the switch returns) |
| `@AC-44` | 3 |
| `@AC-45` | 3 |
| `@AC-46` | 17 |
| `@AC-47` | 19 (the row, the log, the counter), 21 (the job succeeds, other users' rows exist) |
| `@AC-48` | 19 |
| `@AC-49` | 17 (the fallback and the counter), 19 (the decision uses the default bucket) |
| `@AC-50` | 21 |
| `@AC-51` | 35 |
| `@AC-52` | 35 |
| `@AC-53` | 35 |
| `@AC-54` | 35 |
| `@AC-55` | 33 |
| `@AC-56` | 33 |
| `@AC-57` | 33 |
| `@AC-58` | 33 |
| `@AC-59` | 31 |
| `@AC-60` | 21 |
| `@AC-61` | 21 |
| `@AC-62` | 15 (a system-scope symbol is in the universe), 21 (rows for every snapshotted owner) |
| `@AC-63` | 21 (no evaluation), 25 (no closing row) |
| `@AC-64` | 17 |
| `@AC-65` | 29 |
| `@AC-66` | 33 |
| `@AC-67` | 31 |
| `@AC-68` | 33 |
| `@AC-69` | 35 |
| `@AC-70` | 31 |
| `@AC-71` | 31 |

## Spec-time decisions

Names and seams the design leaves open, and facts found by search that are not in design.md or
recon.md. Each is this spec's choice and is open to challenge at `/sdd-review impl-spec`. S-4, S-5,
S-6 and S-8 differ from a sentence of design.md; each states why.

- **S-1. Modules.** `app/jobs/evaluation.py` holds the kind names, the key helpers, the fixed
  constants, the evaluation-universe SQL and the run, shard, close, dispatch and retention handlers.
  The symbol job is three modules, so that no file accumulates four steps of code (C-18):
  `app/jobs/evaluation_inputs.py` (the job-local indicators wrapper, the symbol-level loaders and
  the benchmark cache, Step 18), `app/jobs/evaluation_strategy.py` (the evaluation of one strategy,
  the formula reads, the fingerprints and the state fold, Step 20) and
  `app/jobs/evaluation_symbol.py` (named by design § 3: the handler, its reads, write blocks, early
  exits and deferral policy, Steps 22 and 24), which imports the other two.
  `app/jobs/evaluation_parity.py` holds the parity job. `app/engine/evaluation_ensure.py` (named by
  design § 2) holds the ensure and imports the kinds and helpers from `app/jobs/evaluation.py`, the
  direction feature 368 introduced (368 S-1). `app/repositories/strategy_eval_results.py` holds the
  read-path repository. Kinds: `RUN_KIND = "evaluation.run"`, `SHARD_KIND = "evaluation.shard"`,
  `SYMBOL_KIND = "evaluation.symbol"`, `CLOSE_KIND = "evaluation.close"`, `DISPATCH_KIND =
  "evaluation.dispatch"`, `RETENTION_KIND = "evaluation.retention"`, `PARITY_KIND =
  "evaluation.parity"`. Helpers: `eval_epoch(S, n)` → `"S#n"`, `parse_eval_epoch(epoch)` → `(date,
  int)`, `parse_session_epoch(epoch)` → `date`, `eval_run_id(S, p)` → `evaluation:S#p`,
  `close_run_id(S, r)` → `evaluation_close:S#r`, `aux_run_id(kind, S)` → `evaluation_<name>:S` for
  dispatch, retention and parity. The subject of the global jobs is feature 368's `GLOBAL_SUBJECT`.
- **S-2. `EvaluationRuns`.** The run-row statements of design § 2 are methods of a small class in
  `evaluation_ensure.py`, constructed with the service pool and the shared job repository, each one
  `bounded_txn(db_pool, 5)` that enqueues with `conn=tx` where design § 2's transaction rule asks
  for it. `EvaluationEnsure` receives it. The in-memory double `FakeEvaluationRuns` replaces it in
  the virtual-clock tests; the real class is tested on PostgreSQL. Same cut as 368 S-2.
- **S-3. The test step is numbered first in a pair,** and each pair is an atomic unit, because a
  test step that names a symbol the next step creates cannot pass its own `**Verification**` alone
  (`step-constraints.md` § C; ledger fails 2026-11-04 enforce-config-key-wiring; 368 S-13;
  context.md § Open Threads asks for this up front).
- **S-4. `resolve_cooldown_days(definition, default_days, default_exit_days)` is pure.** design § 4
  moves the two expressions of `app/engine/live_loop.py:797-805` "verbatim" into
  `app/services/cooldown.py` as `resolve_cooldown_days(definition, cfg)`. That cannot be done as
  written: the first expression calls `default_cooldown_days(cfg)`, defined at
  `app/handlers/servicer.py:387-389` ("the sole reader"), and `servicer.py:70` imports
  `app.services.cooldown`, so `cooldown.py` cannot import it. `cooldown.py` also states "Pure
  functions — no DB, gRPC, or proto imports" (`:3`) and reads no config today. The function
  therefore takes the two defaults as arguments and returns `(cooldown_days, exit_cooldown_days)`;
  each caller reads the two defaults where it reads them today. The live loop's two read sites stay
  in `live_loop.py`, so `scripts/config-wiring.json` needs no change for it.
- **S-5. `list_active_for_owners(user_ids, *, conn)`.** design § 3 step 1d writes
  `list_active_for_owners(conn, user_ids)`. The handler contract flags any await inside a
  `job.db()` block that is neither a call on `conn` nor passes the keyword `conn=`
  (`tests/test_job_handler_contract.py:95-110`), so `conn` is keyword-only.
- **S-6. The shared bar builder goes to `tests/conftest.py`.** design § 19 names
  `tests/fixtures/bars.py`, "cataloged". The Python fixture home is `tests/conftest.py` (C-13;
  `docs/patterns/test-data-inventory.md:81`), no `tests/fixtures/` directory exists and no Python
  catalog exists. Feature 368 puts its fixtures there too (368 S-7). The builder is
  `daily_bars(session, n, *, close=…, closes=None)`; the existing per-file `_bar` helpers are not
  migrated (root `CLAUDE.md` § How to Act 3).
- **S-7. Config reads of the symbol job.** The symbol-job factory receives the analysis config
  watcher as `cfg` and reads three existing keys: `backtest.fundamentals.enabled` (`get_bool`,
  `False`, as `servicer.py:1924`), `strategy.default_exit_cooldown_days` (`get_int_present`, `0`,
  as `live_loop.py:804`) and, through the imported `default_cooldown_days(cfg)`,
  `strategy.default_cooldown_days`. No key is added. A probe at spec time (a throwaway file under
  `app/jobs/` with the first two reads, then reverted) made `node scripts/check-config-wiring.mjs
  --final` exit 1 with `…:cfg:backtest.fundamentals.enabled:unattributed`; adding
  `"services/xstockstrat-analysis/app/jobs/<file>.py:cfg": "analysis"` to `receivers` in
  `scripts/config-wiring.json` made it exit 0. Step 22 adds that entry.
- **S-8. Marketdata test levels.** `MarketDataService.repo` is the concrete
  `*repository.MarketDataRepo` (`internal/service/marketdata_service.go:41`), so `GetBars` cannot
  run past the timeframe check without a database; the file's own guard says so
  (`marketdata_service_test.go:1248-1252`). `@AC-44` is therefore pinned by a source guard in that
  file's existing style, and `@AC-45` by a behavioural test with `fakeClassStore`. Alternative left
  for the review: an interface seam for the two bar reads of `GetBars`, as `barsBatchStore`
  (`marketdata_service.go:154-158`) is for `BatchGetBars`; not chosen because it reshapes a hot
  path for one flag (C-18).
- **S-9. `_read_source` is a method of `AnalysisServicer`,** reading through `self._cfg`, whose
  receiver is registered (`scripts/config-wiring.json:94`). It lands in the config unit (Step 7)
  with its own test and has no caller until Step 36. `projection.read_source` joins `HONOUR_KEYS`
  (`tests/test_config_read_classification.py:70`), like `fundsignal.universe_source` (`:92`).
- **S-10. Which tests need PostgreSQL.** A handler's only database access is `job.db()`, so the
  handler tests of Steps 15, 21, 23, 25, 27, 29, 33 and 37, the repository tests of Steps 11 and 35
  and the `EvaluationRuns` half of Step 31 carry the `real_pg` marker. The seams of Steps 9, 17 and
  19, the telemetry of Step 13 and the ensure state machine of Step 31 are tested without a
  database.
- **S-11. Three seams in the symbol job.** `JobIndicators` and the loaders `load_primary_bars`,
  `load_filings`, `load_sector` and `BenchmarkBars` (Step 18) take a stub and return a value or
  raise `InputOutage`. `evaluate_strategy` and `fold_state` (Step 20) take loaded inputs and return
  a `StrategyOutcome`. The handler (Steps 22, 24) reads, calls them and writes. This is how design
  § 3 is cut into four units, the cut feature 368 used for its data job (368 S-14). Names are this
  spec's choice. `JobIndicators` is built with the attempt's trace id and adds `x-trace-id` to each
  call it forwards, so `for_owner` (which sets `x-user-id` only) is used unchanged and no evaluator
  keyword is added (D-20).
- **S-12. The dead-tuple read.** `PipelineJobsRepository.dead_tuple_ratio()` reads `n_dead_tup` and
  `n_live_tup` from `pg_stat_user_tables` for `analysis.pipeline_jobs` on the control pool and
  returns `None` when the row is absent or `n_live_tup` is 0; the gauge then reports nothing.
  design § 11 gives the formula and the place (`stats_step`), not the zero rule.
- **S-13. A woken parent succeeds.** The run and shard handlers return `Succeeded()` when
  `job.wait_round > 0`: a settled parent goes back to `ready` and re-runs its handler from the top
  (`app/repositories/pipeline_jobs.py:132-137`). design § 2 states the round-0 order only. Same as
  368 S-4.
- **S-14. `evaluation_pg`.** The fixture builds on feature 368's `data_stage_pg`, runs
  `*_strategy_eval_projection.up.sql` alone, adds to the minimal `analysis.strategies` table the
  two columns the SQL reads (`created_at`, `migrations/001_strategies.up.sql:6`; `live_enabled`,
  `migrations/002_strategy_live_enabled.up.sql:1`) and, for the parity and `@AC-9` tests, creates
  `analysis.strategy_cooldowns` (migrations `009`, `012`, `014`, in order) and
  `analysis.readiness_cache` (migration `022`, self-contained).
- **S-15. Seven kinds.** design § 1 lists seven kinds and design § 14 now says seven as well
  (corrected 2026-11-29). Step 38 registers all seven.
- **S-16. Found by search, not in design.md or recon.md.**
  - The traced tail that `trace_rule` takes over is `app/services/evaluator.py:484-491`, not
    `:441-491`; the cooldown resolution is `app/engine/live_loop.py:797-805`.
  - `tests/test_pipeline_boot.py:50-58` fails if any file under `app/jobs/` contains the text
    `job_schedule` or `DurableSchedule`.
  - `tests/conftest.py:516-525` (`pipeline_pg`) fails if any migration other than `031` contains the
    text `pipeline_job`; `033` must not, in a statement or a comment.
  - `scripts/migration-rerun.py:1114` hard-codes the analysis tip (`31` today, `32` after 368).
  - `BoundedTxn` exposes `fetch`, `fetchrow`, `fetchval` and `execute` only
    (`app/repositories/read_budget.py:195-207`): an `INSERT … RETURNING` is a `conn.fetch`, and a
    multi-row insert is one statement over `unnest` arrays.
  - Three of the four `@AC-26` measurements exist since feature 367: `analysis.pipeline.ready_depth`
    and `analysis.pipeline.oldest_ready_age` per lane (`app/telemetry.py:493-503`) and the
    `analysis.pipeline.attempts` counter (`:462-464`), whose rate is "attempts per second". Only the
    dead-tuple gauge is new.
  - No analysis code calls `GetSectorAsOf` today (`grep -rn GetSectorAsOf services/xstockstrat-analysis/app`
    → no hit); the symbol job's call is a new outbound call.
  - A `get_str` read must be classified in `tests/test_config_read_classification.py` or
    `test_rule2_key_sets_match_classification` (`:211`) fails.
  - `buf` is not installed in this sandbox (Steps 1-2: `docs/runbooks/codegen-toolchain-host-setup.md`);
    `services/xstockstrat-config/node_modules` is absent (Step 6; Step 5's gate runs it).

## Open points for the operator

Not decided by this spec. Each has a default that follows design.md as written.

- **O-1. How the sandbox measurement gate is enforced. Resolved 2026-11-29:** the operator chose
  "Leave it on by default". `pipeline.evaluation_enabled` stays seeded `true` and the gate is a
  launch gate, not a code step: before the integration PR merges, the operator records in
  `context.md`, per host, the p50 and p95 of `indicators.sandbox.duration` and
  `indicators.sandbox.queue_wait` (`services/xstockstrat-indicators/app/telemetry.py:402-407`) over
  a sample of at least 50 formula runs. Step 39 documents the procedure and names the check (a grep count of 2 in `context.md`) that is
  run before the integration PR merges; it is not part of Step 39's gate.
- **O-2. `feature/strategy-eval-projection` does not exist on `origin`.** `/sdd-execute` creates
  it from `main-dev` after feature 368 has merged, before Step 1. The proto verification compares
  against `origin/main-dev` (the form CI uses for a pull request), which always exists.
- **O-3. S-4, S-5, S-6 and S-8. Resolved 2026-11-29:** the advisory impl-spec review assessed each
  as sound. Each replaces a sentence of the approved design with a form the code allows; none
  changes behaviour the design specifies.

## Step Dependencies

- **Feature 368 is a hard prerequisite** (`docs/roadmap/features/merge-order.md:131`). Steps 6 and 8 re-derive the two migration numbers after it merges. Steps 11, 15-38 use its symbols: the worker's
  `ensures=` keyword and `DataStageEnsure` (368 Steps 37, 39), `SYSTEM_READ_META` and
  `app/engine/universe_reads.py` (368 Step 15), the label keys `KEY_STATE`, `KEY_REASON`,
  `KEY_RESULT` (368 Step 17), `GLOBAL_SUBJECT`, `data_stage_pg`, `StageJob` (368 Steps 18-19),
  `FakeJobRepo.list_by_run` (368 Step 36), `build_registry`'s stub keywords and the shared
  repository instance in `app/main.py` (368 Step 39), and the tables of analysis `032` (368 Step
  13). If one of them landed under another name, the step is blocked and the difference goes to the
  Deviation Log (F-04, F-09).
- **Steps 1+2 land together.** Trigger (`step-constraints.md` § C): a `.proto` edit needs its
  generated stubs in the same commit (CI `proto-freshness`). No descriptor-parity guard covers
  `GetBarsRequest` or `GetSectorAsOfRequest` (searched `fields_by_name`, `_MAPPED`,
  `covers_every_proto_field` across `services` and `scripts`).
- **Steps 3+4 land together.** Trigger: Step 3 [test] calls `GetStoredOnly()` and asserts guards
  that Step 4 [service] writes. Requires Steps 1-2.
- **Steps 5+6+7 land together.** Triggers: a seeded config key needs its reader and the wiring
  check in the same commit; and Step 7's `get_str` read turns
  `tests/test_config_read_classification.py:211` red until Step 5 classifies it. One backend
  surface, two services, as in feature 368's config unit.
- **Environment for the Steps 5+6+7 unit.** It needs `pnpm install --frozen-lockfile` at the repo
  root and one of the stored-set routes of Step 6 item 6 (a database or a CI artifact). With
  neither, the unit is blocked (P-03); nothing is hand-edited instead.
- **Migration numbers.** Config `063` and analysis `033` hold while feature 368's `062` and `032`
  are the highest on `origin/main-dev`. Re-check at execute (Step 6 item 1, Step 8 item 1) and
  before the integration PR; a config renumber forces a stored-set regeneration.
- Step 8 requires nothing from Steps 1-7. Steps 11, 15, 21-37 require Step 8.
- **Steps 9+10 land together.** Trigger: Step 9 [test] imports `trace_rule` and
  `resolve_cooldown_days`, which Step 10 [service] creates. Requires nothing earlier.
- **Steps 11+12 land together.** Trigger: Step 11 [test] calls `count_by_run`,
  `dead_tuple_ratio` and `list_active_for_owners`, which Step 12 [service] creates. Requires 368.
- **Steps 13+14 land together.** Trigger: Step 13 [test] calls the telemetry helpers that Step 14
  [service] creates; Step 14 makes `stats_step` call `dead_tuple_ratio`, which the fake of Step 11
  provides. Requires Steps 11-12.
- **Steps 15+16 land together.** Trigger: Step 15 [test] imports `app.jobs.evaluation`, which Step
  16 [service] creates. Requires Steps 7, 8 and 14.
- **Steps 17+18 land together.** Trigger: Step 17 [test] imports `app.jobs.evaluation_inputs`, which Step 18 [service] creates. Requires Steps 1-2 (generated `stored_only`) and 14.
- **Steps 19+20 land together.** Trigger: Step 19 [test] calls `evaluate_strategy` and
  `fold_state`, which Step 20 [service] creates. Requires Steps 10 and 18.
- **Steps 21+22 land together.** Trigger: Step 21 [test] calls `make_symbol_handler`, which Step 22
  [service] creates. Requires Steps 8, 12, 15 (fixtures), 16 and 20.
- **Steps 23+24 land together.** Trigger: Step 23 [test] asserts the early exits, the budget rule
  and the deferral policy that Step 24 [service] adds to the handler. Requires Step 22. The two
  units are executed back to back: Step 22 sets the marker complete unconditionally because
  nothing defers yet, and Step 24 replaces that with the deferral rule, so no other unit runs
  between them and the feature is not enabled with only Step 22 applied.
- **Steps 25+26, 27+28, 29+30 land together** (each pair). Trigger: the test step calls
  `make_close_handler`, `make_dispatch_handler` or `make_retention_handler`, which the service step
  creates. Each requires Steps 8, 14, 15 (fixtures) and 16; Steps 25+26 also require Step 19
  (`eval_strategy_row`).
- **Steps 31+32 land together.** Trigger: Step 31 [test] imports
  `app.engine.evaluation_ensure`, which Step 32 [service] creates. Requires Steps 7, 8, 12, 14, 15
  (fixtures) and 16.
- **Steps 33+34 land together.** Trigger: Step 33 [test] imports `app.jobs.evaluation_parity`,
  which Step 34 [service] creates. Requires Steps 8, 14, 15 (fixtures), 16 and 22 (the row shape).
- **Steps 35+36 land together.** Trigger: Step 35 [test] imports
  `app.repositories.strategy_eval_results` and asserts the branch that Step 36 [service] adds.
  Requires Steps 7, 8, 15 (fixtures) and 20 (the stored trace shape).
- **Steps 37+38 land together.** Trigger: Step 37 [test] calls `build_registry` with `indicators=`
  and `cfg=`, which Step 38 [service] adds. Requires Steps 24, 26, 28, 30, 32 and 34.
- Step 39 [docs] requires Steps 4, 24, 26, 32, 34, 36 and 38.
- **Every unit above** has adjacent members, at most three of them, and stays on the backend
  surface.
- **Deploy order.** Marketdata before analysis. Against a marketdata that ignores `stored_only`,
  every evaluation read would warm its symbol and could fetch from the vendor (the behaviour R-3
  rejected), so analysis must not be deployed with `pipeline.evaluation_enabled` true before
  marketdata carries Step 4.
- **Rollback order** (design § 9): set `pipeline.evaluation_enabled=false`, wait until no
  `evaluation.*` job is unfinished, roll back the code, then run the `033` down migration.
- **Measurement gate (FR-10, design § 15).** See O-1. The integration PR does not merge before the
  two hosts' sandbox figures are in `context.md`.
- **Open risks carried from design.md, with their owners.**
  - Sandbox contention and the three-pass capacity at the ceiling: Step 13 (the duration
    histogram), Step 23 (`deferred{budget}` rows), Step 39 (the procedure and what to watch).
  - What the parity report cannot prove; a parity report that was not written; a run that was
    never closed: Steps 31 and 33 (the WARN lines), Step 39.
  - The documented differences under `projection`: Step 6 (the key's description), Step 39.
  - Rule-implied positions and replay semantics (D-7): Step 39 (the seam for program feature 4).
  - Benchmark coverage for a benchmark added after the snapshot (D-34): Step 18 (the benchmark staleness check), Step 23 (`deferred` rows after pass 3), Step 39.
  - A session whose data stage is late or never done: Step 31 (the WARN lines), Step 39.
  - Growth of kept rows: Step 29, Step 39.
- **Durable-suite promotion (C-16)** runs in the `/sdd-execute` integration PR, not in a step. It
  covers this feature's scenarios and the EXTEND cases in design.md § Business Rules Touched
  (`@FR-2`, `@FR-8`, `@FR-9 @regression @feature-367`; `@AC-14 @feature-295`; `@AC-1 @AC-3
  @feature-308`; `@AC-1 @feature-245`; `@AC-1..@AC-7 @feature-356`). No durable scenario is changed.
- **Verification runs recorded at spec time**, on the tree above: `node
  scripts/check-config-wiring.mjs --final` and `--doc-check`, `python3 scripts/check-context-map.py`
  and `python3 scripts/check-migration-order.py origin/main-dev` exit 0. In analysis, `ruff check .
  && ruff format --check .` exits 0 and `uv run --extra dev pytest` on
  `test_job_handler_contract.py`, `test_job_graph_settings.py`,
  `test_config_read_classification.py`, `test_evaluator_traced.py`, `test_telemetry_allowlist.py`,
  `test_pipeline_boot.py` and `test_supervision.py` passes (87 tests). In marketdata, `GOWORK=off go
  test ./internal/service/ -run 'TestGetBarsMarksSymbolWarm|TestGetSectorAsOfAndHistory|TestGetBars_RejectsNon1d'`
  passes. **Not run:** `buf` (absent), `pnpm` commands in `xstockstrat-config` (`node_modules` not
  installed), `golangci-lint` (present at `/usr/local/bin/golangci-lint`, not run), the full
  analysis suite with coverage.
- **`uv run --extra dev`.** Every analysis command below passes `--extra dev`, as the specs of
  features 367 and 368 record for this sandbox.

---

### Step 1 — proto: `GetBarsRequest.stored_only` and `GetSectorAsOfRequest.stored_only`

**Status**: `done`
**Service**: `packages/proto`
**Files**:
- `packages/proto/marketdata/v1/marketdata.proto` — modify

**Reviewers**: Proto Reviewer — Field number uniqueness per message, no breaking changes without deprecation comment, `buf lint` passes, `buf breaking` passes against dev trunk, BSR publication readiness; `xstockstrat-marketdata` service owner — OHLCV ingestion integrity, TimescaleDB hypertable partitioning, Alpaca feed idempotency; `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `message GetBarsRequest` at `packages/proto/marketdata/v1/marketdata.proto:139-146`, fields 1 to 5 used (`timeframe_enum = 5`).
- `message GetSectorAsOfRequest` at `:380-383`, fields 1 and 2 used (`as_of = 2`).
- Feature 368 Step 1 edits the same file (a new RPC, `BackfillBarsRequest` field 6, `BackfillBarsResponse` field 5). It touches neither message above, so the numbers 6 and 3 stay free after it.
- C-04: both new fields are booleans; no closed-set string is added.

**Lands with**: `Step 2`

**TDD**: `N/A (proto)`

**Covers**: —

**Instructions**:
1. Re-read both messages after feature 368 has merged and confirm 6 and 3 are still the next free
   numbers; if not, stop (P-03).
2. `GetBarsRequest`: add `bool stored_only = 6;` with a comment: when set, the read serves stored
   bars only; it does not mark the symbol warm and makes no vendor request.
3. `GetSectorAsOfRequest`: add `bool stored_only = 3;` with a comment: when set, the lookup records
   no classification demand.
4. Change nothing else. No field is renumbered or removed.

**Verification**:
```bash
cd packages/proto && buf lint && buf breaking --against "../../.git#branch=origin/main-dev,subdir=packages/proto"
```
Then Step 2's gate (the unit commits once).

---

### Step 2 — proto-gen: regenerate the marketdata stubs

**Status**: `done`
**Service**: `packages/proto`
**Files**:
- `packages/proto/gen/go/marketdata/v1/marketdata.pb.go` — modify (generated)
- `packages/proto/gen/python/marketdata/v1/marketdata_pb2.py` — modify (generated)
- `packages/proto/gen/ts/marketdata/v1/marketdata.ts` — modify (generated)
- `packages/proto/gen/ts/marketdata/v1/marketdata_pb.ts` — modify (generated)
- `packages/proto/gen/ts/dist/marketdata/v1/marketdata.d.ts` — modify (generated)
- `packages/proto/gen/ts/dist/marketdata/v1/marketdata.js` — modify (generated)
- `packages/proto/gen/ts/dist/marketdata/v1/marketdata_pb.d.ts` — modify (generated)
- `packages/proto/gen/ts/dist/marketdata/v1/marketdata_pb.js` — modify (generated)

**Reviewers**: Proto Reviewer — Field number uniqueness per message, no breaking changes without deprecation comment, `buf lint` passes, `buf breaking` passes against dev trunk, BSR publication readiness; `xstockstrat-marketdata` service owner — OHLCV ingestion integrity, TimescaleDB hypertable partitioning, Alpaca feed idempotency; `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Generator: `./scripts/buf-gen.sh` (root `CLAUDE.md` § Generating Proto Stubs); CI job `proto-freshness` fails on a stale `packages/proto/gen/`.
- The tracked marketdata stubs: `git ls-files packages/proto/gen | grep marketdata/v1` → thirteen files. Two message fields and no RPC change, so the service stubs (`marketdata_grpc.pb.go`, `marketdatav1connect/marketdata.connect.go`, `marketdata_pb2_grpc.py`, `marketdata_connect.ts`) and the empty `__init__.py` are expected to stay byte-identical. A file the generator leaves byte-identical is not staged; a generated file outside the list above that changes is reported, not staged (F-08).
- `buf` is absent in this sandbox; `docs/runbooks/codegen-toolchain-host-setup.md` provisions the pinned toolchain on a host.

**Lands with**: `Step 1`

**TDD**: `N/A (proto-gen)`

**Covers**: —

**Instructions**:
1. Before editing the `.proto`, confirm the toolchain reproduces the committed stubs:
   `./scripts/buf-gen.sh && git diff --exit-code packages/proto/gen/`. If it does not, stop and
   follow `docs/runbooks/codegen-toolchain-host-setup.md`.
2. After Step 1's edit, run `./scripts/buf-gen.sh`. Commit the proto source and the generated
   stubs together. Never edit a generated file by hand.

**Verification**:
```bash
./scripts/buf-gen.sh && git status --porcelain packages/proto/gen/   # only marketdata/v1 files change
for s in xstockstrat-marketdata xstockstrat-trading xstockstrat-portfolio; do (cd services/$s && GOWORK=off go build ./... && GOWORK=off go vet ./...); done
cd services/xstockstrat-analysis && PYTHONPATH=../../packages/proto/gen/python uv run --extra dev python -c "from marketdata.v1 import marketdata_pb2 as m; assert 'stored_only' in m.GetBarsRequest.DESCRIPTOR.fields_by_name and 'stored_only' in m.GetSectorAsOfRequest.DESCRIPTOR.fields_by_name"
```

---

### Step 3 — test: stored-only reads in marketdata

**Status**: `done`
**Service**: `xstockstrat-marketdata`
**Files**:
- `services/xstockstrat-marketdata/internal/service/marketdata_service_test.go` — modify
- `services/xstockstrat-marketdata/internal/service/classification_service_test.go` — modify

**Reviewers**: `xstockstrat-marketdata` service owner — OHLCV ingestion integrity, TimescaleDB hypertable partitioning, Alpaca feed idempotency

**Codebase Evidence**:
- `TestGetBarsMarksSymbolWarm` at `internal/service/marketdata_service_test.go:1253-1269`: a source guard that reads `marketdata_service.go`, takes `funcBody(t, src, "func (s *MarketDataService) GetBars(")` (`funcBody` at `:1386`) and requires the texts `s.markWarmIfServable(req.Symbol)` and `refetch && liveFetchAllowed(snap, req.Symbol)`. Its comment (`:1248-1252`) says why it is structural: `GetBars` needs a live database pool.
- `TestGetBars_RejectsNon1d` at `:1090-1100` builds `&MarketDataService{registry: …, ledger: …}` with no repository; it returns before the first repository call.
- `TestGetSectorAsOfAndHistory` at `internal/service/classification_service_test.go:119-146`: `fakeClassStore` (`:18`), `svc.SetClassification(store, nil, nil)`, and the demand read `svc.classificationUniverse()` (`:114`).
- C-13: `fakeClassStore` and `funcBody` already exist in these files and are reused; no new domain literal gets a second consumer.

**Lands with**: `Step 4`

**TDD**: `red-green required`

**Covers**: `AC-44, AC-45`

**Instructions**:
1. `marketdata_service_test.go`, a new source guard `TestGetBarsStoredOnlySkipsWarmAndLiveFetch`
   beside `TestGetBarsMarksSymbolWarm`, on the same `funcBody` of `GetBars` (`@AC-44`, S-8):
   - the body contains `req.GetStoredOnly()` (RED: the field is not read today);
   - the warm call is inside a block opened by `if !req.GetStoredOnly() {`: between that text and
     the next `}` at the same depth the body holds `s.markWarmIfServable(req.Symbol)`;
   - the live-fetch block is opened by `if pageToken == "" && !req.GetStoredOnly() {`;
   - the two texts required by `TestGetBarsMarksSymbolWarm` are still present, so the unset row of
     `@AC-44` (warm, one vendor request on a miss) keeps its existing pins.
2. `classification_service_test.go`, a new `TestGetSectorAsOf_StoredOnlyRecordsNoDemand`
   (`@AC-45`), with a `fakeClassStore` holding one as-of hit:
   - `GetSectorAsOf` with `StoredOnly: true` returns the stored sector and
     `svc.classificationUniverse()` is empty afterwards (RED: `AAPL` is recorded today);
   - the same call with the flag unset records the symbol, as today;
   - with no store configured and the flag set, the code is still `FailedPrecondition`.

**Verification** (the gate of the Steps 3+4 unit):
```bash
cd services/xstockstrat-marketdata
GOWORK=off go test ./internal/service/ -run 'TestGetBars|TestGetSectorAsOf|TestGetCurrentSector' -count=1
COVERPKGS=$(GOWORK=off go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//')
GOWORK=off go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && GOWORK=off go tool cover -func=coverage.out | grep "^total:"   # >= 40%
GOWORK=off golangci-lint run --modules-download-mode=mod
grep -c "type fakeClassStore" internal/service/*_test.go   # C-13: one declaration
```
New logic is in `internal/service`, a package excluded from CI coverage measurement — no coverage
threshold applies to it; the tests above are the verification.

---

### Step 4 — service: `GetBars` and `GetSectorAsOf` honour `stored_only`

**Status**: `done`
**Service**: `xstockstrat-marketdata`
**Files**:
- `services/xstockstrat-marketdata/internal/service/marketdata_service.go` — modify
- `services/xstockstrat-marketdata/internal/service/classification_service.go` — modify

**Reviewers**: `xstockstrat-marketdata` service owner — OHLCV ingestion integrity, TimescaleDB hypertable partitioning, Alpaca feed idempotency

**Codebase Evidence**:
- `func (s *MarketDataService) GetBars` at `internal/service/marketdata_service.go:284`; the warm call `snap := s.markWarmIfServable(req.Symbol)` at `:301`; the live-fetch block `if pageToken == "" {` … `if refetch && liveFetchAllowed(snap, req.Symbol) {` at `:357-369`.
- `markWarmIfServable(symbols ...string) *assetSet` at `internal/service/asset_servability.go:93`; `liveFetchAllowed(snap *assetSet, sym string)` at `:70`.
- `func (s *MarketDataService) GetSectorAsOf` at `internal/service/classification_service.go:129-146`; the store check at `:134-136`; `s.markClassDemand(symbol)` at `:137`.
- The handler and the gRPC adapter pass the request message through unchanged (`internal/handler/marketdata_handler.go:84-88`, `:196-197`, `:331`), so no handler edit is needed.
- Design § 12; D-9, D-29. No outbound call is added, so header propagation does not apply.

**Lands with**: `Step 3`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `GetBars`: replace `:301` by `var snap *assetSet` followed by `if !req.GetStoredOnly() { snap =
   s.markWarmIfServable(req.Symbol) }`, keeping the comment above it. Change the condition at
   `:357` to `if pageToken == "" && !req.GetStoredOnly() {`. Nothing else in the function changes;
   with the flag unset the executed statements are the ones of today.
2. `GetSectorAsOf`: guard `:137` with `if !req.GetStoredOnly() { … }`. The store check above it and
   the read below it are unchanged.
3. One comment line at most per site, stating the constraint (a stored-only read never warms,
   fetches or records demand).

**Verification** (run with Step 3's gate; the unit commits once):
```bash
cd services/xstockstrat-marketdata && GOWORK=off go build ./... && GOWORK=off go vet ./...
GOWORK=off go test ./internal/service/ ./internal/handler/ -count=1
GOWORK=off golangci-lint run --modules-download-mode=mod
```

---

### Step 5 — test: the two accessors, the read classification and the unit gate

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_job_graph_settings.py` — modify
- `services/xstockstrat-analysis/tests/test_config_read_classification.py` — modify
- `services/xstockstrat-analysis/tests/test_projection_read_source.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `tests/test_job_graph_settings.py`: `_settings(**values)` at `:28-29`; `_seeded_rows()` at `:105-110` globs `*_analysis_pipeline_keys.up.sql`, so the new file (`_analysis_evaluation_keys`) does not change its count.
- `HONOUR_KEYS` at `tests/test_config_read_classification.py:70`, with `fundsignal.universe_source` at `:92`; `test_rule2_key_sets_match_classification` at `:211`. `get_bool` is not a classified read.
- `def snapshot_watcher(namespace="analysis", **values)` at `tests/conftest.py:63`.
- A servicer built for a unit test: `_svc()` at `tests/test_owner_header_guard.py:260`.

**Lands with**: `Step 6, Step 7`

**TDD**: `red-green required`

**Covers**: — (no scenario of its own: the kill-switch and read-source scenarios are asserted in Steps 15, 23, 31, 35 and 37; this step pins the reads)

**Instructions**:
1. `tests/test_job_graph_settings.py`, using `snapshot_watcher`:
   - an unset `pipeline.evaluation_enabled` reads `True`; stored `False` reads `False` (RED: the
     accessor does not exist);
   - a value changed in the snapshot between two calls is seen by the second call;
   - seed-to-reader: parse the four tuples of
     `services/xstockstrat-config/migrations/<NNN>_analysis_evaluation_keys.up.sql`, one snapshot
     per environment, and assert `JobGraphSettings.evaluation_enabled()` returns the seeded bool.
2. `tests/test_projection_read_source.py`, on a servicer whose `_cfg` is a `snapshot_watcher`:
   - unset → `"legacy"`; stored `"projection"` → `"projection"`;
   - stored `""`, `"Projection"`, `"projection "` and `"both"` → `"legacy"`;
   - seed-to-reader: the seeded `projection.read_source` value of each environment reads
     `"legacy"`.
3. `test_config_read_classification.py`: add `"projection.read_source"` to `HONOUR_KEYS` after
   `:92`. Add nothing to `FR3_KEYS` or `ZERO_IS_LEGIT`.
   The watcher values are scenario one-offs with one consumer each and stay inline (C-13).

**Verification** (the single gate for the Steps 5+6+7 unit):
```bash
# analysis (Steps 5+7)
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_job_graph_settings.py tests/test_config_read_classification.py tests/test_projection_read_source.py -q
uv run --extra dev pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
grep -n "snapshot_watcher" tests/test_job_graph_settings.py tests/test_projection_read_source.py   # C-13: harness imported, not copied
# config (Step 6); when node_modules is absent, first: (cd ../.. && pnpm install --frozen-lockfile)
cd ../xstockstrat-config && pnpm run lint && pnpm run test:coverage && pnpm exec c8 check-coverage --lines 40
ls migrations/063_*.up.sql migrations/063_*.down.sql
# read both: the .down deletes exactly the two untouched seed rows per environment
# whole-tree wiring, stored set and docs (Steps 6+7)
cd ../.. && node scripts/check-config-wiring.mjs --final && node scripts/check-config-wiring.mjs --doc-check
python3 scripts/check-watcher-copies.py && python3 scripts/check-context-map.py
python3 scripts/check-migration-order.py origin/main-dev
grep -c '"file": "063_analysis_evaluation_keys.up.sql"' scripts/config-wiring-stored.json   # 4
```

---

### Step 6 — config: config `063` (two `analysis` keys), the stored set and the docs rows

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/migrations/063_analysis_evaluation_keys.up.sql` — create
- `services/xstockstrat-config/migrations/063_analysis_evaluation_keys.down.sql` — create
- `services/xstockstrat-config/src/__tests__/analysisEvaluationKeysSeedMigration.test.ts` — create
- `scripts/config-wiring-stored.json` — modify (regenerated, never hand-edited)
- `services/xstockstrat-analysis/CLAUDE.md` — modify (§ Config Keys Consumed rows only)
- `docs/patterns/config-governance.md` — modify (one new per-feature entry)

**Reviewers**: `xstockstrat-config` service owner — Config key naming (`<service>.<category>.<key>`), environment (`production`/`staging`) / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability; `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias; DBA — Migration NNN numbering (no gaps, no conflicts), up+down pair present, hypertable partitioning strategy, index correctness, run-order compliance with `scripts/db-migrate.sh`

**Codebase Evidence**:
- Last config migration on this tree: `061_analysis_pipeline_keys` (`ls services/xstockstrat-config/migrations | tail -2`); feature 368 Step 10 adds `062_analysis_data_stage_keys`.
- Seed shape: `migrations/061_analysis_pipeline_keys.up.sql:4-43` (one `INSERT INTO config.config_values (namespace, key, value_type, value_data, description, default_value, consuming_service, updated_by, environment, user_id) VALUES … ON CONFLICT (namespace, key, environment, COALESCE(user_id, '')) DO NOTHING;`); its down at `061_….down.sql:4-14`.
- A seeded string: `migrations/060_authelia_sso_keys.up.sql:7` (`'identity', 'auth.mode', 'string', 'local'`).
- Seed test precedent: `src/__tests__/analysisPipelineKeysSeedMigration.test.ts:1-60` (`SUFFIX`, `ACTOR`, `HEAD`, `CONFLICT`, `ROW`, `only(ext)`), using `findOne` and `splitStatements` from `src/__tests__/migrationSql.ts`.
- `SCALAR_BOUNDS_REGISTRY` (`src/grpc/configServiceImpl.ts:115`) holds numeric bounds only; a bool and a string get no entry.
- Stored set: the `pipeline.*` rows at `scripts/config-wiring-stored.json:1468-1528`; `inputs_sha256` at `:5596`. Generator: `scripts/config-wiring-stored.py`; CI job `config-wiring-stored`.
- Docs: `services/xstockstrat-analysis/CLAUDE.md:303-308` (the six `pipeline.*` rows); `docs/patterns/config-governance.md:151` ("Newest first"), feature 367's entry at `:155`.
- The differences the description must list: design § 6 "Differences from legacy under `projection`".

**Lands with**: `Step 5, Step 7`

**TDD**: `N/A (config; the SQL's static test is written alongside and the unit's RED is in Step 5)`

**Covers**: —

**Instructions**:
1. **Number.** `ls services/xstockstrat-config/migrations | tail -2`. Use `063` while the highest
   file on `origin/main-dev` is `062`. If it is higher, use highest + 1, record it in the
   Deviation Log, and read every `063` below as that number.
2. **Up.** One `INSERT` in the 061 shape, namespace `analysis`, four tuples: each key for `staging`
   and `production`, `user_id NULL`, `consuming_service` `'xstockstrat-analysis'`, actor
   `'system:config-migration-feature-strategy-eval-projection'`, ending `ON CONFLICT (namespace,
   key, environment, COALESCE(user_id, '')) DO NOTHING`. `value_data` equals `default_value`
   equals the code default:

   | Stored key | `value_type` | Value | Description must state |
   |---|---|---|---|
   | `pipeline.evaluation_enabled` | `bool` | `true` | Kill switch of strategy evaluation on the job graph (feature 369): when false no evaluation run, job, result row, outbox row, closing row or parity report is created; a missing row reads true. Read fresh at each use |
   | `projection.read_source` | `string` | `legacy` | Source of `EvaluateReadiness` and `GetWatchlistReadiness`: `legacy` or `projection`; any other value reads `legacy`. `ListOpportunities` never reads it. Then the four differences of design § 6, one clause each: point-in-time fundamentals and sector inputs; a formula the owner may not read gives an unreadable row; intraday reads serve the last final bar; a strategy edited after its bar is served its last evaluated row |

3. **Down.** One `DELETE` in the 061 down shape: `namespace = 'analysis'`, `environment IN
   ('staging', 'production')`, `user_id IS NULL`, the actor, and `((key =
   'pipeline.evaluation_enabled' AND value_data = 'true') OR (key = 'projection.read_source' AND
   value_data = 'legacy'))`. A row an operator has changed is not deleted.
4. **No bounds entry.** Neither key is numeric.
5. **Seed test** `analysisEvaluationKeysSeedMigration.test.ts`, mirroring the 061 test with a `ROW`
   pattern that accepts `(bool|string)`:
   - the up is exactly one statement, starts with `HEAD` and ends with `CONFLICT`;
   - its tuples are exactly the two keys times `staging` and `production` with the types and values
     above and a non-empty description; no stored key repeats its namespace;
   - the `projection.read_source` description contains `legacy`, `projection` and
     `ListOpportunities`;
   - the down is one `DELETE` restricted by the actor, `user_id IS NULL`, the namespace and each
     key's value pair, with the OR parenthesised.
6. **Stored set.** Regenerate `scripts/config-wiring-stored.json` with
   `scripts/config-wiring-stored.py`; never edit the JSON by hand. Routes, in order of preference:
   the CI-equivalent Docker route; the `config-wiring-stored` artifact of a CI run on the pushed
   branch (record the run URL in `context.md`); a throwaway local PostgreSQL 16. The first and
   third start a database for artifact generation, so name the route at the Phase-2 confirmation.
   If no route works the unit is blocked (P-03). Expected diff: `inputs_sha256` and four new rows
   whose `file` is `063_analysis_evaluation_keys.up.sql`.
7. **Docs rows (C-10).**
   - `services/xstockstrat-analysis/CLAUDE.md` § Config Keys Consumed: one row after the last
     `pipeline.*` row (reader `app/engine/job_graph.py:JobGraphSettings.evaluation_enabled`, "a
     missing row reads `true`", "seeded by config migration `063`") and one `projection.read_source`
     row (reader `app/handlers/servicer.py:AnalysisServicer._read_source`, values, "any other value
     reads `legacy`", "detail → `docs/evaluation.md`").
   - `docs/patterns/config-governance.md`: a `### feature 369 — strategy-eval-projection
     (`xstockstrat-config` / `xstockstrat-analysis`)` entry at the top of the log (newest first), in
     feature 367's shape: one paragraph (the two keys, the actor sentinel, the down's rule, no
     bounds entry), "Approval: owner + config team", then the table `Namespace | Key | Type |
     Default | Reader | Bounds | Notes` with two rows. Edit no earlier entry.

**Verification**: Step 5's combined gate for the Steps 5+6+7 unit.

---

### Step 7 — service: `JobGraphSettings.evaluation_enabled` and `AnalysisServicer._read_source`

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/engine/job_graph.py` — modify
- `services/xstockstrat-analysis/app/handlers/servicer.py` — modify

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `class JobGraphSettings` at `app/engine/job_graph.py:191-232`; `worker_enabled` at `:207-208` (`self._cfg.get_bool("pipeline.worker_enabled", default=True)`). Feature 368 Step 12 adds two accessors after `retention_days`.
- `def get_str(self, key, default="")` at `app/config/watch_core.py:217`; the closed-set string read to follow: `source = self._cfg.get_str("fundsignal.universe_source", "watchlists")` at `app/engine/fundsignal_loop.py:389`, where any unrecognised value falls through to the default branch.
- `self._cfg` reads in the servicer, e.g. `self._cfg.get_bool("backtest.fundamentals.enabled", False)` at `app/handlers/servicer.py:1924`; `_caller_user_id` (a small servicer helper) at `:704`.
- Wiring attribution exists for both files: `scripts/config-wiring.json:88` (`…/job_graph.py:self._cfg`), `:94` (`…/servicer.py:self._cfg`). No registry entry is added.
- The gate compares a literal default with the seeded `default_value`, so each read passes its default as a literal (368 Step 12 evidence, `scripts/check-config-wiring.mjs`).

**Lands with**: `Step 6, Step 5`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `JobGraphSettings`: add `evaluation_enabled() -> bool`:
   `self._cfg.get_bool("pipeline.evaluation_enabled", default=True)` (a missing row reads `true`;
   the feature-100 trap).
2. `AnalysisServicer`: add the method `_read_source(self) -> str` next to `_caller_user_id`. It
   returns `"projection"` only when `self._cfg.get_str("projection.read_source", "legacy")` is
   exactly `"projection"`, and `"legacy"` for every other value, including the empty string. No
   WARN, as at `fundsignal_loop.py:389`. It has no caller until Step 36 (S-9).
3. Config-key contract (C-05). Namespace `analysis`; live mechanism: the service's `WatchConfig`
   watcher, read at each use (PLAT-6); seed migration: config `063` (Step 6).

   | Key | `value_type` | Code default | Reader |
   |---|---|---|---|
   | `pipeline.evaluation_enabled` | bool | `true` | `app/engine/job_graph.py:JobGraphSettings.evaluation_enabled` |
   | `projection.read_source` | string | `legacy` | `app/handlers/servicer.py:AnalysisServicer._read_source` |

**Verification**: Step 5's combined gate for the Steps 5+6+7 unit.

---

### Step 8 — migration: analysis `033_strategy_eval_projection` (five tables)

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/migrations/033_strategy_eval_projection.up.sql` — create
- `services/xstockstrat-analysis/migrations/033_strategy_eval_projection.down.sql` — create
- `scripts/migration-rerun.py` — modify (line 1114 only)

**Reviewers**: DBA — Migration NNN numbering (no gaps, no conflicts), up+down pair present, hypertable partitioning strategy, index correctness, run-order compliance with `scripts/db-migrate.sh`; `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Last analysis migration on this tree: `031_pipeline_job_graph.up.sql` / `.down.sql` (`ls services/xstockstrat-analysis/migrations | tail -2`); feature 368 Step 13 adds `032_symbol_data_stage`.
- The DDL is design.md § 9, verbatim.
- `tests/conftest.py:516-525` (`pipeline_pg`): asserts that no migration other than `*_pipeline_job_graph.up.sql` contains the text `pipeline_job`. The new file must not contain it, in a statement or in a comment (design § 9, "no job-table text").
- `scripts/migration-rerun.py:1114`: `for schema, want in (("ingest", 18), ("analysis", 31), ("config", p.cfg_top)):`. The analysis tip is a literal; feature 368 Step 13 sets it to `32`.
- CI `migration-order-gate`: `python3 scripts/check-migration-order.py origin/main-dev` exits 0 on the current tree.
- F-01: no applied migration is edited.

**TDD**: `N/A (migration)`

**Covers**: —

**Instructions**:
1. **Number.** `ls services/xstockstrat-analysis/migrations | tail -2`. Use `033` while the highest
   on `origin/main-dev` is `032`; otherwise highest + 1, recorded in the Deviation Log.
2. **Up.** The five `CREATE TABLE IF NOT EXISTS` statements and three `CREATE INDEX IF NOT EXISTS`
   statements of design.md § 9, unchanged: `analysis.evaluation_runs`,
   `analysis.evaluation_symbols`, `analysis.strategy_eval_results`
   (+ `idx_strategy_eval_results_symbol_bar`, `idx_strategy_eval_results_bar`),
   `analysis.strategy_eval_outbox` (+ `idx_strategy_eval_outbox_pending`),
   `analysis.evaluation_parity`. No foreign key. A two-line header at most (file name, service,
   feature slug). The text `pipeline_job` must not appear anywhere in the file.
3. **Down.** `DROP TABLE IF EXISTS` for the five tables.
4. `scripts/migration-rerun.py:1114`: the analysis literal becomes `33` (or the number from item
   1). Change nothing else in the script.

**Verification** (offline; no database):
```bash
ls services/xstockstrat-analysis/migrations/033_*.up.sql services/xstockstrat-analysis/migrations/033_*.down.sql
# read both: each of the five CREATE TABLE statements has its DROP TABLE in the .down
grep -c "pipeline_job" services/xstockstrat-analysis/migrations/033_strategy_eval_projection.up.sql   # 0
grep -c "CREATE TABLE IF NOT EXISTS analysis\." services/xstockstrat-analysis/migrations/033_strategy_eval_projection.up.sql   # 5
grep -ci "REFERENCES" services/xstockstrat-analysis/migrations/033_strategy_eval_projection.up.sql   # 0
grep -c "CREATE INDEX IF NOT EXISTS" services/xstockstrat-analysis/migrations/033_strategy_eval_projection.up.sql   # 3
grep -n '("analysis", 33)' scripts/migration-rerun.py
python3 scripts/check-migration-order.py origin/main-dev
cd scripts && uv run --extra dev --frozen pytest tests/test_migration_rerun.py -q
```

---

### Step 9 — test: `trace_rule` and `resolve_cooldown_days`

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_evaluator_traced.py` — modify
- `services/xstockstrat-analysis/tests/test_cooldown_resolution.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- The existing traced-evaluation tests: `tests/test_evaluator_traced.py` (bars helper `_bars()` at `:291`); the unreadable-marker tests in `tests/test_unreadable_formula.py`; `tests/test_readiness.py`, `tests/test_readiness_cache.py`.
- The live-loop tests that pin the cooldown behaviour: `tests/test_live_loop.py` (`_make_loop` at `:37`, `_decision` at `:62`).
- `app/services/evaluator.py` has no `trace_rule` and `app/services/cooldown.py` no `resolve_cooldown_days`: **Not found** — created by Step 10.
- C-13: the rule JSON and the two-field definition stubs are one-consumer literals and stay inline.

**Lands with**: `Step 10`

**TDD**: `red-green required`

**Covers**: — (no scenario of its own: these are the two shared seams of design § 14; `@AC-24`, `@AC-28` and `@AC-36` are asserted on them in Steps 19 and 35)

**Instructions**:
1. `tests/test_evaluator_traced.py`, new cases on `trace_rule(parsed_rule, series, symbol, last,
   unreadable_refs)`:
   - for a definition with an entry rule and an exit rule, `trace_rule` applied to the component
     series returned by `evaluate_with_series` equals `evaluate_conditions_traced(…, rule="entry")`
     and `(…, rule="exit")` on the same bars, key for key (RED: the name does not exist);
   - `parsed_rule=None` returns the empty readiness of the symbol;
   - a rule that references a ref in `unreadable_refs` returns the empty readiness plus
     `formula_unreadable: True`; a rule that does not reference it returns a normal trace;
   - `last` selects the bar: tracing index `len(bars) - 2` differs from the last bar when the
     series differ there.
2. `tests/test_cooldown_resolution.py`, on `resolve_cooldown_days(definition, default_days,
   default_exit_days)` with a `StrategyDefinition` proto:
   - both fields unset → `(default_days, default_exit_days)`;
   - an explicit `cooldown_days = 0` and `exit_cooldown_days = 0` → `(0, 0)`, never the defaults;
   - explicit `5` and `2` → `(5, 2)`.

**Verification** (the gate of the Steps 9+10 unit):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_evaluator_traced.py tests/test_cooldown_resolution.py tests/test_unreadable_formula.py tests/test_readiness.py tests/test_readiness_cache.py tests/test_live_loop.py tests/test_strategy_evaluator.py -q
uv run --extra dev pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
```

---

### Step 10 — service: extract `trace_rule`; add `resolve_cooldown_days` and adopt it in the live loop

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/services/evaluator.py` — modify
- `services/xstockstrat-analysis/app/services/cooldown.py` — modify
- `services/xstockstrat-analysis/app/engine/live_loop.py` — modify

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `evaluate_conditions_traced` at `app/services/evaluator.py:398-491`; its tail at `:484-491`: `rule_src`, `parsed_rule = json.loads(rule_src) if rule_src else None`, the unreadable check `if unreadable and referenced_refs(parsed_rule) & unreadable: return {**_empty_readiness(symbol), "formula_unreadable": True}` (`:486-487`), `last = len(bars) - 1`, the leaves, `_eval_leaf_traced`, `return _readiness_from_evals(symbol, evals)` (`:491`).
- `referenced_refs` at `:996`, `_iter_leaves` at `:1068`, `_eval_leaf_traced` at `:1114`, `_readiness_from_evals` at `:1159`, `_empty_readiness` at `:1172`.
- `app/services/cooldown.py`: `effective_cooldown_days(cooldown_days, default_cooldown_days)` at `:24-34`; the module docstring states "Pure functions — no DB, gRPC, or proto imports" (`:3`).
- `app/engine/live_loop.py:797-805`: the two `effective_cooldown_days(…)` expressions, reading `default_cooldown_days(self._cfg)` (`:799`) and `self._cfg.get_int_present("strategy.default_exit_cooldown_days", 0)` (`:804`); the import at `:56`.
- `default_cooldown_days(cfg)` at `app/handlers/servicer.py:387-389`; `servicer.py:70` imports `app.services.cooldown` (S-4).
- The two other copies of the expression pair (`servicer.py:1274-1285`, `:2275-2288`) are not touched: design § 14 moves the live loop's only.
- No outbound call is added.

**Lands with**: `Step 9`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `evaluator.py`: add the module-level `trace_rule(parsed_rule, series, symbol, last,
   unreadable_refs) -> dict` holding the logic of `:486-491` (the unreadable check, the leaves, the
   per-leaf trace at `last`, `_readiness_from_evals`). `evaluate_conditions_traced` keeps `:484-485`
   and `last = len(bars) - 1` and returns `trace_rule(parsed_rule, component_series, symbol, last,
   unreadable)`. Its signature, its return values and the component assembly above `:484` do not
   change (D-6: one scoring path; no evaluator keyword is added, D-20).
2. `cooldown.py`: add `resolve_cooldown_days(definition, default_days: int, default_exit_days: int)
   -> tuple[int, int]`: the two `effective_cooldown_days` calls of `live_loop.py:797-805` with the
   `HasField` tests, taking the two defaults as arguments (S-4). No import is added to the module.
3. `live_loop.py`: replace `:797-805` by one call
   `cooldown_days, exit_cooldown_days = resolve_cooldown_days(definition,
   default_cooldown_days(self._cfg), self._cfg.get_int_present("strategy.default_exit_cooldown_days", 0))`,
   keeping the "A configured 0 is a legitimate exit-cooldown default" comment. Import the new name
   at `:56`; drop `effective_cooldown_days` from that import only if nothing else in the file uses
   it. The two config reads stay in this file with their literal defaults.

**Verification** (run with Step 9's gate; the unit commits once):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_live_loop.py tests/test_live_loop_telemetry.py tests/test_evaluator_traced.py tests/test_config_read_classification.py tests/test_config_zero_clamps.py -q
ruff check . && ruff format --check .
cd ../.. && node scripts/check-config-wiring.mjs --final   # the live loop's reads are still attributed
```

---

### Step 11 — test: the repository additions and their in-memory doubles

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/conftest.py` — modify
- `services/xstockstrat-analysis/tests/test_pipeline_jobs_real_pg.py` — modify
- `services/xstockstrat-analysis/tests/test_strategies_active_for_owners.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `class FakeJobRepo` at `tests/conftest.py:644`, with `enqueue` at `:849` and `ready_stats` at `:861`; feature 368 Step 36 adds `list_by_run`.
- `pipeline_pg` at `tests/conftest.py:515-537`; `insert_pipeline_job` at `:539`; `shift_pipeline_job` at `:571`.
- `tests/test_pipeline_jobs_real_pg.py` carries `pytestmark = pytest.mark.real_pg` (`:26`); the marker is declared at `pyproject.toml:34`.
- `data_stage_pg` (368 Step 18) creates a minimal `analysis.strategies` table.
- `count_by_run`, `dead_tuple_ratio`, `finished_at` in `list_by_run` and `list_active_for_owners`: **Not found** — created by Step 12.
- C-13: the two `FakeJobRepo` methods have consumers in Steps 13, 31 and 37, so they join the class in `tests/conftest.py`.

**Lands with**: `Step 12`

**TDD**: `red-green required`

**Covers**: — (no scenario of its own: `@AC-20`, `@AC-26` and `@AC-4` are asserted on these reads in Steps 31, 13 and 21)

**Instructions**:
1. `tests/conftest.py`, `FakeJobRepo`:
   - `count_by_run(run_id, *, conn=None)` → `(total, unfinished)` over `self.jobs`;
   - `dead_tuple_ratio(*, conn=None)` → the settable attribute `dead_ratio` (default `None`), and it
     does not append to `calls` (so `tests/test_job_graph_worker.py:560` keeps its list);
     `count_by_run` goes through `_laned` and appends `"count_by_run"` like the other methods;
   - `list_by_run` rows (368 Step 36) also carry `finished_at`.
2. `tests/test_pipeline_jobs_real_pg.py`:
   - `count_by_run`: three jobs of one run id, one `succeeded`, one `ready`, one `running` →
     `(3, 2)`; an unknown run id → `(0, 0)` (RED);
   - `list_by_run` returns `finished_at` for a finished row and `None` for an unfinished one, and
     still returns the keys it returns today;
   - `dead_tuple_ratio` returns `None` or a float `>= 0` on a fresh table and never raises.
3. `tests/test_strategies_active_for_owners.py` (`real_pg`, on `data_stage_pg` plus a local fixture
   running `ALTER TABLE analysis.strategies ADD COLUMN IF NOT EXISTS created_at timestamptz NOT NULL
   DEFAULT now()`, because 368's minimal table has no `created_at`; rows are inserted with explicit
   `created_at` values):
   - `list_active_for_owners(["u1", "u2"], conn=conn)` returns the active rows of both owners in
     `(user_id, created_at, strategy_id)` order with `definition_json` decoded to a dict, and no
     inactive row and no row of `u3` (RED);
   - an empty owner list returns `[]` without a query error.

**Verification** (the gate of the Steps 11+12 unit):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_pipeline_jobs_real_pg.py tests/test_strategies_active_for_owners.py tests/test_job_graph_worker.py tests/test_job_graph_worker_real_pg.py -q
uv run --extra dev pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
grep -n "def count_by_run\|def dead_tuple_ratio" tests/conftest.py   # C-13: one home
```

---

### Step 12 — service: `count_by_run`, `finished_at`, `dead_tuple_ratio`, `list_active_for_owners`

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/repositories/pipeline_jobs.py` — modify
- `services/xstockstrat-analysis/app/repositories/strategies.py` — modify

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `_LIST_BY_RUN_SQL` at `app/repositories/pipeline_jobs.py:165-168` (`SELECT job_id, kind, subject, epoch, lane, state …`); `list_by_run` at `:400-402`; `_FINISHED_SQL` at `:18`; `ready_stats` at `:404-411` (the `_txn(conn, step="stats")` shape); `_txn(conn=…)` yields a caller's connection unchanged (`:240-243`).
- `_to_dict(row)` at `app/repositories/strategies.py:22-32` decodes `definition_json`; the module-level constant `LIVE_ENABLED_PREDICATE_SQL` at `:19` shows the file already exports module-level names.
- `analysis.strategies.created_at` (`migrations/001_strategies.up.sql:6`), `active` (`:5`).
- The handler contract forbids importing `app.repositories.pipeline_jobs` from `app/jobs/` (`tests/test_job_handler_contract.py:66-67`); `app.repositories.strategies` is allowed. An await inside `job.db()` must pass `conn=` (`:95-110`; S-5).
- Design § 14: both `pipeline_jobs` changes are additive; the claim SQL is unchanged.

**Lands with**: `Step 11`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `pipeline_jobs.py`:
   - `_LIST_BY_RUN_SQL` also selects `finished_at`;
   - `count_by_run(self, run_id, *, conn=None)` → `(total, unfinished)` from one statement,
     `SELECT count(*)::int, (count(*) FILTER (WHERE state NOT IN <_FINISHED_SQL>))::int FROM
     analysis.pipeline_jobs WHERE run_id = $1` (design § 2 step 5), through `self._txn(conn)`;
   - `dead_tuple_ratio(self, *, conn=None)` → `float | None` through `self._txn(conn,
     step="stats")`: `n_dead_tup::float8 / n_live_tup` from `pg_stat_user_tables` where
     `schemaname = 'analysis' AND relname = 'pipeline_jobs'`; `None` when the row is absent or
     `n_live_tup = 0` (S-12).
2. `strategies.py`: the module-level coroutine `list_active_for_owners(user_ids, *, conn) ->
   list[dict]`: `SELECT * FROM analysis.strategies WHERE user_id = ANY($1::text[]) AND active ORDER
   BY user_id, created_at, strategy_id` on `conn`, mapped through `_to_dict`. It is not a method:
   no repository instance holding a pool lives in `app/jobs/` (design § 3 step 1d).

**Verification** (run with Step 11's gate; the unit commits once):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_pipeline_jobs_real_pg.py tests/test_retention_prune_job.py tests/test_job_graph_core.py -q
ruff check . && ruff format --check .
git diff -U0 app/repositories/pipeline_jobs.py | grep -c "CLAIM_SQL"   # 0: the claim SQL is untouched
```

---

### Step 13 — test: evaluation telemetry and the dead-tuple gauge

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_evaluation_telemetry.py` — create
- `services/xstockstrat-analysis/tests/test_telemetry_allowlist.py` — modify
- `services/xstockstrat-analysis/tests/test_pipeline_telemetry.py` — modify

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `MIN_INSTRUMENTS` at `tests/test_telemetry_allowlist.py:34-45`; `_drive()` at `:49`; `test_ac41_every_label_key_is_a_module_constant` at `:78`; `FORBIDDEN_KEYS` at `:17`.
- `_PIPELINE_INSTRUMENTS` at `tests/test_pipeline_telemetry.py:32-38`; `test_ac13_ready_gauges_export_depth_and_age_per_lane` at `:81` (the worker's `stats_step` over `pipeline_pg`); `test_ac3_feature_337_new_instruments_carry_host_provider` at `:229-261`, which asserts `set(found) == _PIPELINE_INSTRUMENTS`.
- Fixtures: `metric_reader` (`tests/test_telemetry.py:155`), `metric_sum(reader, name, **attrs)` (`tests/test_live_loop_telemetry.py:35`), `otel_reset` (`tests/conftest.py:878-879`).
- The existing burst instruments: `analysis.pipeline.ready_depth`, `analysis.pipeline.oldest_ready_age` (`app/telemetry.py:493-503`), `analysis.pipeline.attempts` (`:462-464`), set through `set_pipeline_ready_stats` (`:480`) and `record_pipeline_attempt` (`:566`).
- C-13: the label values are the closed sets under test and have one consumer.

**Lands with**: `Step 14`

**TDD**: `red-green required`

**Covers**: `AC-26`

**Instructions**:
1. `tests/test_evaluation_telemetry.py`:
   - each helper of Step 14's table adds 1 (or records one point) to its instrument with exactly
     the label keys of that table, for every value of its closed set (RED: the helper does not
     exist);
   - no data point carries a key in `FORBIDDEN_KEYS`, and none carries `symbol`, `user_id`,
     `strategy_id` or `run_id`;
   - every `analysis.evaluation.*` instrument carries `host.provider`, mirroring
     `tests/test_pipeline_telemetry.py:229-261`.
2. `tests/test_pipeline_telemetry.py`:
   - add `analysis.pipeline.dead_tuple_ratio` to `_PIPELINE_INSTRUMENTS` and one
     `set_pipeline_dead_tuple_ratio(0.2, at=time.monotonic())` call to the `host.provider` test;
   - `@AC-26`, a new case: `set_pipeline_ready_stats({"held": (40, 0.0), "watchlist": (900,
     120.0)}, …)`, fifteen `record_pipeline_attempt("succeeded")` calls and
     `set_pipeline_dead_tuple_ratio(200 / 1000, …)` → the reader shows ready depth 40 and 900,
     an oldest-ready age of 120 for `watchlist`, 15 on the attempts counter (its rate is the
     attempts per second) and a dead-tuple ratio of 0.2;
   - `stats_step` with a `FakeJobRepo` whose `dead_ratio` is `0.2` sets the gauge; with `None` the
     gauge reports no point; a snapshot older than `PIPELINE_STATS_STALE_S` reports no point.
3. `tests/test_telemetry_allowlist.py`: add the new counter and histogram names to
   `MIN_INSTRUMENTS` and one call of each helper to `_drive()`.

**Verification** (the gate of the Steps 13+14 unit):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_evaluation_telemetry.py tests/test_telemetry_allowlist.py tests/test_pipeline_telemetry.py tests/test_job_graph_worker.py tests/test_pipeline_boot.py -q
uv run --extra dev pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
grep -n "metric_reader\|otel_reset\|from tests" tests/test_evaluation_telemetry.py   # C-13: fixtures imported
```

---

### Step 14 — service: the evaluation instruments and the dead-tuple gauge

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/telemetry.py` — modify
- `services/xstockstrat-analysis/app/engine/job_graph.py` — modify (`stats_step` only)

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Label-key constants `KEY_OUTCOME … KEY_PHASE` at `app/telemetry.py:428-435`; `KEY_KIND` and `KEY_OUTCOME` exist. `KEY_STATE` and `KEY_RESULT`: **Not found** on this tree — added by 368 Step 17.
- Wrappers: `class Counter(_Bound)` at `:326`, `class Histogram(_Bound)` at `:342`, `class Gauge(_Bound)` at `:366`. A counter and its helper: `_PIPELINE_ATTEMPTS` at `:462-464`, `record_pipeline_attempt` at `:566-568`. A histogram with buckets: `_PIPELINE_DB_DURATION` at `:468-473`. A gauge fed by a stale-checked snapshot: `_PIPELINE_READY`, `set_pipeline_ready_stats`, `_pipeline_ready`, `PIPELINE_STATS_STALE_S` at `:476-503`; `register_pipeline_gauges` at `:506-508`.
- `stats_step` at `app/engine/job_graph.py:766-773` calls `self._repo.ready_stats()` and `telemetry.set_pipeline_ready_stats(…, at=time.monotonic())`; it runs inside `_guarded("stats", …)` (`:726-727`).
- `tests/test_pipeline_boot.py:46-47` pins `init_telemetry(` before `register_pipeline_gauges(` in `app/main.py`; the new gauge registers inside that function, so `app/main.py` is not edited.
- The instrument table is design.md § 11. No symbol, user, strategy or run label; no new `Loop` member (durable `@AC-7`, `@AC-41 @feature-294`).

**Lands with**: `Step 13`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Add one label key beside the existing ones: `KEY_ASPECT = "aspect"`.
2. Add the instruments and one helper each, each helper's docstring listing its closed label
   values:

   | Instrument | Helper | Labels |
   |---|---|---|
   | counter `analysis.evaluation.strategies` | `record_evaluation_strategy(outcome)` | `outcome` ok \| formula_unreadable \| evaluation_failed \| defect \| data_unavailable \| deferred \| unrun |
   | counter `analysis.evaluation.symbols` | `record_evaluation_symbol(outcome)` | `outcome` complete \| incomplete \| superseded \| over_budget \| yielded \| disabled |
   | counter `analysis.evaluation.indicator_calls` | `record_evaluation_indicator_call(kind)` | `kind` builtin \| builtin_memo_hit \| formula \| formula_memo_hit \| get_formula |
   | histogram `analysis.evaluation.formula_call.duration` (s) | `record_evaluation_formula_duration(seconds)` | none |
   | counter `analysis.evaluation.sector_unconfigured` | `record_evaluation_sector_unconfigured()` | none |
   | counter `analysis.evaluation.outbox` | `record_evaluation_outbox(state, n=1)` | `state` pending \| suppressed |
   | counter `analysis.evaluation.parity` | `record_evaluation_parity(aspect, result, n=1)` | `aspect` transition \| readiness; `result` match \| mismatch \| carried \| reconverged \| new_only \| not_comparable |
   | histogram `analysis.evaluation.run_drain` (s) | `record_evaluation_run_drain(seconds)` | none |
   | gauge `analysis.pipeline.dead_tuple_ratio` | `set_pipeline_dead_tuple_ratio(ratio, *, at)` | none |

   The duration histogram's buckets run from 0.05 s to 30 s; the drain histogram's from 60 s to
   14,400 s.
3. The gauge follows the ready-stats shape: a module snapshot `{ratio, at}`, a callback that
   returns nothing when the ratio is `None` or the snapshot is older than `PIPELINE_STATS_STALE_S`,
   and registration inside `register_pipeline_gauges`.
4. `job_graph.py`, `stats_step`: after the ready-stats call, `ratio = await
   self._repo.dead_tuple_ratio()` and `telemetry.set_pipeline_dead_tuple_ratio(ratio,
   at=time.monotonic())`. Nothing else in the file changes.

**Verification** (run with Step 13's gate; the unit commits once):
```bash
cd services/xstockstrat-analysis && uv run --extra dev pytest tests/test_telemetry_allowlist.py tests/test_pipeline_telemetry.py tests/test_telemetry_instruments.py tests/test_job_graph_worker_real_pg.py -q && ruff check . && ruff format --check .
```

---

### Step 15 — test: the evaluation fixtures, the key helpers, the run job and the shard job

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/conftest.py` — modify
- `services/xstockstrat-analysis/tests/test_evaluation_run_shard.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `local_pg` at `tests/conftest.py:439-440`; `pipeline_pool` at `:510-512`; `pipeline_pg` at `:515-537`; `_MIGRATIONS_DIR` at `:506`; `snapshot_watcher` at `:63`.
- `data_stage_pg` and `StageJob` (368 Step 18): **Not found** on this tree. `data_stage_pg` builds on `pipeline_pg`, runs `*_symbol_data_stage.up.sql` alone and creates a minimal `analysis.strategies (user_id, strategy_id, display_name, active, definition_json)`; `StageJob` carries the handler-facing fields of `ClaimedJob` and `db(budget)` over a real pool.
- The columns the evaluation SQL reads beyond that minimal table: `created_at` (`migrations/001_strategies.up.sql:6`), `live_enabled` (`migrations/002_strategy_live_enabled.up.sql:1`).
- `analysis.strategy_cooldowns` is built by `migrations/009`, `012` and `014` in order (`014` reads `analysis.strategies`); `analysis.readiness_cache` by `migrations/022_readiness_cache.up.sql`, self-contained.
- The 368 tables this feature reads (368 design.md § 11): `data_stage_runs(session_date, closed_at, day_start, day_end, delay_minutes, pass, pass_created_at, done_at)`, `data_stage_users(session_date, user_id, snapshotted, failed_source, symbol_count)`, `data_stage_universe(session_date, user_id, symbol, held)`, `symbol_bar(symbol, session_date, run_id, …, created_at)`.
- Bar builders are duplicated per test file (`tests/test_fundamental_operand.py:30`, `tests/test_source_symbol_parity.py:21`, `tests/test_analysis_servicer.py:1498` and others); none is in `tests/conftest.py` (S-6).
- `Child(kind, subject, epoch, lane)`, `Succeeded`, `WaitOn(children)`, `PermanentJobError` at `app/engine/job_graph.py:74-97`; `MAX_CHILDREN_PER_PARK = 10_000` at `:23`; `Lane` at `:56-58`.
- `app/jobs/evaluation.py`: **Not found** — created by Step 16.
- C-13: `evaluation_pg`, `daily_bars`, `seed_session`, `seed_strategy`, `seed_result` and `seed_marker` have consumers in Steps 15, 21, 23, 25, 27, 29, 31, 33, 35 and 37, so they go to `tests/conftest.py` now.

**Lands with**: `Step 16`

**TDD**: `red-green required`

**Covers**: `AC-1` (the children), `AC-2` (no child), `AC-3`, `AC-31` (the shard half), `AC-62` (the universe half)

**Instructions**:
1. `tests/conftest.py`:
   - `evaluation_pg` (S-14): built on `data_stage_pg`; drops and re-creates the five tables by
     running `*_strategy_eval_projection.up.sql` alone; `ALTER TABLE analysis.strategies ADD COLUMN
     IF NOT EXISTS created_at timestamptz NOT NULL DEFAULT now(), ADD COLUMN IF NOT EXISTS
     live_enabled boolean NOT NULL DEFAULT false`; drops and re-creates
     `analysis.strategy_cooldowns` (`009`, `012`, `014`) and `analysis.readiness_cache` (`022`);
     yields the pool;
   - `daily_bars(session, n, *, close=100.0, closes=None)`: `n` `marketdata_pb2.Bar` messages on
     consecutive weekdays ending on `session`, each stamped 05:00 UTC of its date (near New York
     midnight), with the given closes (S-6);
   - `seed_session(pool, session, *, users, universe, bars, done=True, snapshotted=None,
     stage_pass_age_s=0, eval_pass=1, eval_pass_age_s=0, eval_done_age_s=None,
     eval_closed=False)`: `users`: the user ids that get a `data_stage_users` row besides
     `system`, which always gets one with `snapshotted` true; `benchmark` is passed like any user in
     `universe` and never gets a user row. `snapshotted`: the user ids whose row is snapshotted,
     `None` meaning every user in `users`; any other user gets `snapshotted` false and
     `failed_source = 'held'` (the table CHECK); every user row's `symbol_count` is the number of
     its universe rows. `universe`: `(user, symbol, held)` tuples. `bars`: the symbols that get a
     `symbol_bar` row for `session` (`open = high = low = close = 100.0`, `volume = 1000`, `run_id =
     'data_stage:<session>#1'`, `created_at` = `session` 22:00:00 UTC; the table CHECK keeps the
     five values all set or all NULL). `done`
     and `stage_pass_age_s` describe the 368 data-stage run: `pass_created_at = now() -
     stage_pass_age_s` and, when `done` is true, `done_at` is the same instant (so
     `stage_pass_age_s=8*86400` is "done 8 days ago"), else NULL; its other NOT NULL columns are `day_start = session 05:00:00 UTC`, `day_end = session
     + 1 day 04:59:59 UTC` (the New York day in EST; it contains the 05:00Z bars of `daily_bars`),
     `closed_at = session 21:00:00 UTC` (the CHECK needs `day_start < closed_at < day_end`),
     `delay_minutes = 30` (CHECK 5..360) and `pass = 1` (CHECK 1..4). `eval_closed=True` requires
     `eval_done_age_s` (the CHECK `closed_at IS NULL OR done_at IS NOT NULL`). Unless `eval_pass` is None it
     inserts the `analysis.evaluation_runs` row `(session, eval_pass, now() - eval_pass_age_s)`;
     when `eval_done_age_s` is not None the row also gets `done_at = now() - eval_done_age_s` and
     `unevaluated = 0` (the table's CHECK ties the two), and with `eval_closed` also `closed_at =
     done_at`. The handlers read that row; without it every job is superseded. It also inserts
     the 368 run row, the `data_stage_users` rows, the `data_stage_universe` rows and the
     `symbol_bar` rows described above;
   - `seed_strategy(pool, user_id, strategy_id, definition_json, *, active=True,
     live_enabled=False, created_at=None)`. `created_at=None` stores `now() - interval '1 day'`,
     earlier than any `done_at` a test seeds;
   - `seed_result(pool, user_id, strategy_id, symbol, bar_date, **fields)`: one
     `strategy_eval_results` row. The default is a success row: `fingerprint = def_fingerprint =
     'fp1'`, `decision 'neither'`, `in_position` false, `state_source 'replayed'`, `bar_time` =
     `bar_date` 05:00 UTC, `bar_epoch` its epoch seconds, `first_bar_time` = `bar_date` − 399 days
     05:00 UTC, `entry_readiness = exit_readiness = {}`, `inputs_differ` false, `computed_at =
     now()`, `run_id 'evaluation:<bar_date>#1'`. `failure=` clears `decision` and the state columns
     as the CHECKs of design § 9 require (`defer_reason=` for `deferred`; a `formula_unreadable` row
     keeps the two traces). Any column is overridable;
   - `seed_marker(pool, session, symbol, *, pass_=1, complete=True, deferred=0)`: one
     `evaluation_symbols` row.
2. `tests/test_evaluation_run_shard.py` (`real_pg`), calling the handlers directly with `StageJob`:
   - key helpers: `eval_epoch`, `parse_eval_epoch`, `eval_run_id`, `close_run_id`, `aux_run_id`
     round-trip; `parse_eval_epoch` raises `PermanentJobError` for `2026-11-27`, `2026-11-27#0`,
     `2026-11-27#4`, `x#1` and `2026-11-27#1#2`; `parse_session_epoch` raises for `2026-11-27#1`;
   - the universe U(S): symbols with a bar record listed by `system` or a snapshotted real user;
     a symbol listed only under `benchmark` is not in it; with no snapshotted real user it is empty;
   - `@AC-62` (universe half): `QQQ` listed only by `system`, `u1` and `u2` snapshotted → `QQQ` is
     in U(S), not held;
   - `@AC-1`: bar records for `AAPL` and `MSFT`, the snapshot lists `AAPL` for `u1` and `u2` and
     `MSFT` for `u1` → the run job returns a `WaitOn` with one `evaluation.shard` child (subject
     `"0"`, epoch `2026-11-27#1`, lane HELD); the shard job returns a `WaitOn` whose children are
     exactly one `evaluation.symbol` child for `AAPL` and one for `MSFT`, epoch `2026-11-27#1`
     (RED: the module does not exist);
   - `@AC-2`: `ZZZZ` is in the snapshot and has no bar record → no child for `ZZZZ`;
   - `@AC-3`: `u1` holds `AAPL`, `u2` only watches it, `MSFT` is only watched → the `AAPL` child has
     lane HELD and the `MSFT` child lane WATCHLIST; a symbol held only under `system` is WATCHLIST;
   - `@AC-31` (the run row seeded with `eval_pass=2`; `seed_marker` for `AAPL`, none for `MSFT`;
     the shard job's epoch is `2026-11-27#2`): `AAPL` has a complete marker and `MSFT` does
     not → the pass-2 shard job returns one
     child, for `MSFT`; with every symbol complete it returns `Succeeded`;
   - 1,200 universe symbols → the run job parks on exactly 3 shards, subjects `"0"`, `"1"`, `"2"`,
     and the three shard slices are disjoint and cover the universe;
   - the run row is at pass 2 (`eval_pass=2`), or done (`eval_done_age_s=60`) → the pass-1 run job and shard job return `Succeeded` with
     no child (superseded);
   - `pipeline.evaluation_enabled` false → both return `Succeeded` with no database read;
   - an empty universe → the run job returns `Succeeded`;
   - a woken run job and a woken shard job (`wait_round=1`) return `Succeeded` without a read
     (S-13).

**Verification** (the gate of the Steps 15+16 unit):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_evaluation_run_shard.py tests/test_job_handler_contract.py tests/test_pipeline_boot.py -q
uv run --extra dev pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
grep -n "def evaluation_pg\|def daily_bars\|def seed_session\|def seed_strategy\|def seed_result\|def seed_marker" tests/conftest.py   # C-13: one home
grep -n "from tests.conftest" tests/test_evaluation_run_shard.py
```

---

### Step 16 — service: the evaluation module, its key helpers, the run job and the shard job

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/jobs/evaluation.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `app/jobs/evaluation.py`: **Not found** — created by this step.
- The handler shape to follow: `make_handler(settings, *, monotonic=time.monotonic)` returning `async def handler(job)` with `async with job.db(BUDGET) as conn:` blocks (`app/jobs/retention_prune.py:17-34`); fixed invariants as module constants under one comment (`:8-11`).
- `job.db(budget)` requires `0 < budget <= 30` (`app/engine/job_graph.py:304-307`); `ClaimedJob` fields `kind, subject, epoch, run_id, lane, attempts, wait_round` (`:290-299`).
- `validate_wait_on` (`:162-183`) and `MAX_CHILDREN_PER_PARK` (`:23`) bound a park; a child's kind must be registered as a child kind of its parent (`HandlerRegistry.register(…, child_kinds=…)`, `:128-130`; Step 38).
- `GLOBAL_SUBJECT = "global"` in `app/jobs/data_stage.py` (368 Step 19): **Not found** on this tree.
- `settings.evaluation_enabled()` (Step 7).
- The handler contract scans every file under `app/jobs/` (`tests/test_job_handler_contract.py:8`, `:166`); `tests/test_pipeline_boot.py:50-58` forbids the texts `job_schedule` and `DurableSchedule` there.
- Design § 1 (kinds, epochs, run ids), § 2 "Run job", § 3.0 (U(S) and the shard job); D-4, D-16, D-33. No outbound call is made by these two handlers.

**Lands with**: `Step 15`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. A one-line module docstring, then the names of S-1: the seven kind constants, `eval_epoch`,
   `parse_eval_epoch` (exactly one `#`, a date, an integer in {1, 2, 3}; anything else raises
   `PermanentJobError`), `parse_session_epoch`, `eval_run_id`, `close_run_id`, `aux_run_id`.
2. Constants under one comment citing design § 10: `PASSES = 3`, `SHARD_SIZE = 500`,
   `LIGHT_DB_BUDGET_S = 5`. Later steps add theirs under the same comment.
3. `UNIVERSE_SQL`: the statement of design § 3.0, returning `(symbol, held)`, copied in full. Its
   predicate is `x.session_date = $1 AND x.user_id <> 'benchmark' AND (x.user_id = 'system' OR
   u.snapshotted) AND EXISTS (a snapshotted real user for $1)`, over `data_stage_universe x` joined
   to `symbol_bar` and inner-joined to `data_stage_users u`; the `benchmark` list (368 D-68) is
   excluded both by the inner join and by the explicit predicate. It is the one
   definition of U(S); Step 32 imports its predicate (Step 36 does not: design § 6 condition 3 needs no bar record); Steps 22 and 26 use the statements of design § 3 step 1c
   and § 2 (`pairs`), which are the same set expanded per user.
4. `make_run_handler(settings)`, as design § 2 "Run job": parse the epoch; `job.wait_round > 0` →
   `Succeeded()` (S-13); switch off → `Succeeded()`; one `job.db(LIGHT_DB_BUDGET_S)` that reads the
   run row (`pass ≠ p` or `done_at` set → `Succeeded()`) and N = the size of U(S); N = 0 →
   `Succeeded()`; otherwise `WaitOn` on `Child(SHARD_KIND, str(k), job.epoch, Lane.HELD)` for `k`
   in `range(ceil(N / SHARD_SIZE))`.
5. `make_shard_handler(settings)`, as design § 3.0: parse the epoch; a woken job → `Succeeded()`;
   switch off → `Succeeded()`; one `job.db(LIGHT_DB_BUDGET_S)` that reads the run row (superseded →
   `Succeeded()`) and U(S) `ORDER BY symbol OFFSET k·500 LIMIT 500` minus the symbols whose
   `evaluation_symbols` row is `complete`; empty → `Succeeded()`; otherwise `WaitOn` on
   `Child(SYMBOL_KIND, symbol, job.epoch, Lane.HELD if held else Lane.WATCHLIST)`.
6. Neither handler returns a `Verdict`, uses an executor thread or issues an outbound call (D-5).

**Verification** (run with Step 15's gate; the unit commits once):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_job_handler_contract.py tests/test_pipeline_boot.py -q
ruff check . && ruff format --check .
grep -n "Verdict\|run_in_executor\|to_thread" app/jobs/evaluation.py   # no output (D-5)
```

---

### Step 17 — test: the job-local indicators wrapper and the symbol-level loaders

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/conftest.py` — modify
- `services/xstockstrat-analysis/tests/test_evaluation_inputs.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `RecordingStub` at `tests/conftest.py:155-182` records `(method, request, metadata)` in `calls` and swallows other keywords; a `timeout=` keyword is read from the method's `AsyncMock.await_args_list` (368 S-10). `aio_rpc_error(code, details)` at `:146`.
- The evaluator's three indicators calls, all with `metadata=self._meta` and no `timeout`: `ExecuteFormula` at `app/services/evaluator.py:275`, `ComputeIndicator` at `:526-533`, `GetFormula` at `:675`, `:702`.
- `align_indicator_points(resp.result, n)` at `:534`, defined at `:816` (the memo-mutation pin of design § 20).
- `metric_reader` (`tests/test_telemetry.py:155`), `metric_sum` (`tests/test_live_loop_telemetry.py:35`); the helpers of Step 14.
- `app/jobs/evaluation_inputs.py`: **Not found** — created by Step 18.
- C-13: `eval_marketdata_stub` and `eval_indicators_stub` have consumers in Steps 17, 19, 21, 23 and 37, so they go to `tests/conftest.py` now. The per-test bars, filings and responses are scenario one-offs built with `daily_bars` and `fund_period` (`tests/conftest.py:53`).

**Lands with**: `Step 18`

**TDD**: `red-green required`

**Covers**: `AC-10` (truncation), `AC-27` (the request), `AC-34` (the benchmark read), `AC-35` (the filings read), `AC-46`, `AC-49` (the fallback and the counter), `AC-64`

**Instructions**:
1. `tests/conftest.py`:
   - `eval_marketdata_stub(*, bars=None, filings=None, sector=None, errors=None)`: a
     `RecordingStub` whose `GetBars`, `GetHistoricalFundamentals` and `GetSectorAsOf` answer from
     per-symbol tables, with `errors[(method, symbol)]` raised instead;
   - `eval_indicators_stub(*, formulas=None, compute=None, execute=None, errors=None, delay=None)`:
     a `RecordingStub` whose `GetFormula`, `ComputeIndicator` and `ExecuteFormula` answer from
     tables keyed by formula id or request, with per-call errors and an optional per-call delay.
2. `tests/test_evaluation_inputs.py`, no database:
   - `@AC-27`: `load_primary_bars` issues one `GetBars` with `symbol`, `timeframe_enum =
     TIMEFRAME_1DAY`, `range = [day_end − 400 d, day_end]`, `page.page_size = 1000`, `stored_only =
     True` and `timeout=30`, with the metadata it was given (RED: the module does not exist); a
     `next_page_token` is followed with the same flag;
   - `@AC-10`: a response holding a bar dated after `day_end` returns only the bars with `time ≤
     day_end`;
   - a `GetBars` error raises `InputOutage`; an empty response returns `[]`;
   - `has_session_bar`: true only when the last bar lies in `[day_start, day_end]`;
   - `@AC-35`: `load_filings` returns `[]` for `NOT_FOUND` and for an empty history, raises
     `InputOutage` for `UNAVAILABLE` and for a stalled cursor, and returns the periods otherwise;
   - `@AC-49`: `load_sector` sends `GetSectorAsOf(symbol, as_of = day_end, stored_only = True)`
     with `timeout=10`; `FAILED_PRECONDITION` returns the default bucket, adds 1 to
     `analysis.evaluation.sector_unconfigured` and logs one WARN per process; `SECTOR_UNSPECIFIED`
     returns the default bucket with no count; `UNAVAILABLE` raises `InputOutage`;
   - `@AC-34`: `BenchmarkBars.get` for `SPY`: an error raises `InputOutage`; a non-empty response
     whose last bar is 2026-11-20 for session 2026-11-27 raises `InputOutage` and is not cached; an
     empty response returns `[]` and is not cached; a fresh response is cached, so a second `get`
     for the same `(symbol, session)` issues no call; the 65th distinct key evicts the least
     recently used one; the request carries `stored_only = True` and the primary window;
   - `SymbolInputs`: `filings()`, `sector()` and `benchmark(sym)` issue their read on first use
     only, and an outage is remembered for the attempt (a second call raises without a new RPC);
   - every call `JobIndicators` forwards carries the metadata it was given plus one `x-trace-id`
     equal to the trace id it was built with;
   - `@AC-46`: through `JobIndicators`, two identical `ComputeIndicator` requests under metadata of
     `u1` and of `u2` issue one stub call (`timeout=30`); two identical `ExecuteFormula` requests
     under `u1` issue one call and the same request under `u2` issues a second; an `ExecuteFormula`
     call carries no `timeout` keyword; a failed call (an error, or a response with `success`
     false) is not remembered;
   - a remembered `ComputeIndicator` response is not changed by `align_indicator_points`: aligning
     it twice gives equal results and the stored message is byte-identical;
   - `@AC-64`: three `ExecuteFormula` calls that take 0.4, 0.5 and 0.6 s on an injected clock
     record 3 points on `analysis.evaluation.formula_call.duration`; a memo hit records none;
   - `analysis.evaluation.indicator_calls` counts `builtin`, `builtin_memo_hit`, `formula`,
     `formula_memo_hit` and `get_formula` once per call of that kind.

**Verification** (the gate of the Steps 17+18 unit):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_evaluation_inputs.py tests/test_job_handler_contract.py -q
uv run --extra dev pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
grep -n "def eval_marketdata_stub\|def eval_indicators_stub" tests/conftest.py   # C-13: one home
```

---

### Step 18 — service: `JobIndicators`, the loaders and the benchmark cache

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/jobs/evaluation_inputs.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `app/jobs/evaluation_inputs.py`: **Not found** — created by this step.
- `StrategyEvaluator.__init__(indicators_stub, propagation_meta=(), component_sem=None, raise_unreadable=False)` at `app/services/evaluator.py:240-259`: the evaluator calls whatever stub object it is given, so a wrapper with the three method names needs no evaluator change (D-20).
- `_fetch_historical_fundamentals_paged(stub, symbol, metadata)` at `app/handlers/servicer.py:7027-7060`: it raises on any RPC error and raises `_FundamentalsPageError` (`:404`) on a stalled cursor or more than `_MAX_FUND_PAGES` pages; each page call carries `timeout=_FUND_PAGE_TIMEOUT_SECONDS` (`:325`).
- The current-sector read that this job does not use: `sector_params.fetch_current_sector` (`app/services/sector_params.py:179-189`); the default bucket is `sector_params.UNSPECIFIED` (`:23`).
- Marketdata answers `FAILED_PRECONDITION` "classification store not configured" (`services/xstockstrat-marketdata/internal/service/classification_service.go:134-136`).
- `SYSTEM_READ_META` in `app/identity.py` (368 Step 15): **Not found** on this tree. The trace-id shape: `("x-trace-id", uuid.uuid4().hex)` (`app/handlers/servicer.py:3847`).
- The indicators server clamps a formula run to the caller's remaining deadline (`services/xstockstrat-indicators/app/handlers/servicer.py:320-328`), which is why `ExecuteFormula` gets no client deadline (D-20).
- Header propagation (C-03): Python per-call `metadata=` (`docs/patterns/header-propagation.md` § Python services (grpc.aio)). The loaders forward the metadata the caller passes (`SYSTEM_READ_META` plus one trace id per attempt, design § 13); `JobIndicators` forwards the evaluator's `metadata=` and adds the attempt's `x-trace-id`. `GetSectorAsOf` is a new outbound call (S-16) and carries the same system-read metadata.
- Design § 3 step 2 and "Compute once, without leaks"; D-9, D-11, D-15, D-18, D-20, D-24, D-29, D-34.

**Lands with**: `Step 17`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. A one-line module docstring. Constants under one comment citing design § 10: `WINDOW_DAYS =
   400`, `BARS_PAGE_SIZE = 1000`, `RPC_TIMEOUT_S = 30`, `SECTOR_TIMEOUT_S = 10`,
   `BENCHMARK_CACHE_SIZE = 64`.
2. `class InputOutage(Exception)`: an input could not be read (transport or outage). It carries the
   input name (`bars`, `benchmark`, `filings`, `sector`, `formula`).
3. `class JobIndicators`, constructed with the indicators stub, the attempt's trace id and
   `monotonic=time.monotonic`, for one attempt. Each call it forwards carries the caller's metadata
   plus `("x-trace-id", trace)`:
   - `ComputeIndicator(request, metadata=None)`: remembered by
     `request.SerializeToString(deterministic=True)`, `timeout=RPC_TIMEOUT_S`, returned responses
     only; shared across owners, because the request bytes carry no identity;
   - `ExecuteFormula(request, metadata=None)`: remembered by (the `x-user-id` value of `metadata`,
     the serialized request), responses with `success` true only, never shared across owners, no
     `timeout` keyword; the duration of each stub call is recorded with
     `record_evaluation_formula_duration`;
   - `GetFormula(request, metadata=None)`: `timeout=RPC_TIMEOUT_S`, not remembered here (Step 20
     owns the per-owner read memo);
   - each call records `record_evaluation_indicator_call` with its kind. A failure is never
     remembered.
4. `load_primary_bars(marketdata, symbol, day_start, day_end, meta) -> list`: the `GetBars` call of
   design § 3 step 2 (stored only, one page of 1,000, a returned token followed), keeping bars with
   `time ≤ day_end`; a gRPC error raises `InputOutage("bars")`. `has_session_bar(bars, day_start,
   day_end) -> bool`.
5. `load_filings(marketdata, symbol, meta) -> list`: `_fetch_historical_fundamentals_paged`;
   `NOT_FOUND` or an empty history → `[]`; any other error → `InputOutage("filings")`.
6. `load_sector(marketdata, symbol, day_end, meta) -> int`: `GetSectorAsOf(symbol, as_of=day_end,
   stored_only=True)`, `timeout=SECTOR_TIMEOUT_S`; `FAILED_PRECONDITION` → the default bucket,
   `record_evaluation_sector_unconfigured()` and one WARN per process; any other error →
   `InputOutage("sector")`.
7. `class BenchmarkBars`: a per-process LRU of at most `BENCHMARK_CACHE_SIZE` entries keyed
   `(source_symbol, session)`. `get(marketdata, source_symbol, session, day_start, day_end, meta)`
   issues the primary read for the benchmark symbol; an empty response returns `[]`; a non-empty
   response without a session bar raises `InputOutage("benchmark")`; only a response that passes
   the check is stored (D-34).
8. `class SymbolInputs`: holds the stub, the symbol, the session bounds, the metadata and a
   `BenchmarkBars`; `filings()`, `sector()` and `benchmark(source_symbol)` load on first use and
   remember the value or the outage for the attempt.

**Verification** (run with Step 17's gate; the unit commits once):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_job_handler_contract.py tests/test_pipeline_boot.py -q
ruff check . && ruff format --check .
grep -n "metadata=" app/jobs/evaluation_inputs.py   # every stub call forwards metadata (C-03)
grep -n "stored_only=True" app/jobs/evaluation_inputs.py   # the bars read and the sector read
grep -n "GetCurrentSector\|GetFundamentals(\|BatchGet\|GetLatest" app/jobs/evaluation_inputs.py   # no output: no current-snapshot call (FR-5)
```

---

### Step 19 — test: the evaluation of one strategy and the state fold

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/conftest.py` — modify
- `services/xstockstrat-analysis/tests/test_evaluation_strategy.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Fixtures: `daily_bars` (Step 15), `eval_marketdata_stub`, `eval_indicators_stub` (Step 17), `fund_period` (`tests/conftest.py:53`), `aio_rpc_error` (`:146`), `metric_reader`, `metric_sum`.
- A strategy row and definition for tests: `_simple_strategy_row` (`tests/test_readiness_opportunities_source_symbol.py:157`) and `_DEFINITION_JSON` (`tests/test_owner_header_guard.py:49`); both are local to their files.
- The legacy trace to compare with: `compute_readiness_row` (`app/services/readiness.py:38`), whose staged row carries `readiness_json` and `bar_epoch` (`:96`).
- The live loop's transition helpers: `_apply_transition` (`app/engine/live_loop.py:209-241`), `_replay_state` (`:244-274`).
- `evaluate_strategy`, `fold_state`, `FormulaReads`, `StrategyOutcome`: **Not found** — created by Step 20.
- C-13: a strategy-row builder gets its second and third consumers here and in Steps 21, 33 and 35, so `eval_strategy_row(strategy_id, user_id, *, components, entry_rule, exit_rule, **fields)` is added to `tests/conftest.py` in this step; the two existing local builders are not migrated.

**Lands with**: `Step 20`

**TDD**: `red-green required`

**Covers**: `AC-5` (the failure kind), `AC-7`, `AC-8` (the fold), `AC-10` (the decision), `AC-13` (no transition), `AC-28`, `AC-34`, `AC-35`, `AC-36`, `AC-47` (the row, the log, the counter), `AC-48`, `AC-49` (the decision)

**Instructions**:
1. `tests/conftest.py`: `eval_strategy_row(…)` as above, returning the dict shape of
   `StrategiesRepository` rows (`definition_json` a dict).
2. `tests/test_evaluation_strategy.py`, no database. Each case calls `evaluate_strategy` with
   loaded bars, a `SymbolInputs` over `eval_marketdata_stub`, a `JobIndicators` over
   `eval_indicators_stub` and a `FormulaReads`:
   - a plain strategy on rising bars returns a success outcome with `decision`, `in_position`,
     `state_source`, `bar_time`, `bar_epoch`, `first_bar_time`, both traces and `fingerprint ==
     def_fingerprint` (RED: the function does not exist);
   - `@AC-10`: `S1` enters when the close is above 100; the bars passed end at 2026-11-25 with
     close 95 → decision `neither`;
   - `@AC-7`: the same definition with formula `F1` whose body differs between two calls gives two
     different `fingerprint` values and the same `def_fingerprint`;
   - `@AC-36`: `GetFormula` for `F1` returns `NOT_FOUND` → a success outcome with a decision, and
     the entry trace carries `formula_unreadable` for the rule that references `F1`'s component;
   - `@AC-5`: `ExecuteFormula` returns `PERMISSION_DENIED` → failure `formula_unreadable`, no
     decision, both traces carry the marker; the same when the pre-read returns
     `PERMISSION_DENIED`;
   - `@AC-48`: `ComputeIndicator` returns `INVALID_ARGUMENT` → failure `evaluation_failed`, counted
     `evaluation_failed`, a WARN; the same for `FAILED_PRECONDITION`, `UNIMPLEMENTED`, a
     `ValueError` from definition validation and a non-transient `FormulaExecutionError`;
   - `ComputeIndicator` returns `UNAVAILABLE`, a sandbox `TIMEOUT` `FormulaExecutionError`, or a
     `GetFormula` outage → a deferred outcome with reason `rpc`;
   - `@AC-47`: a `KeyError` raised inside the evaluation → failure `evaluation_failed`, one ERROR
     with a traceback, `analysis.evaluation.strategies{outcome="defect"}` +1, and nothing is
     raised; `asyncio.CancelledError` is not caught;
   - `@AC-34`: `S1` uses benchmark `SPY`, `S2` none. The `SPY` read raises `UNAVAILABLE` → `S2`
     succeeds and `S1` is deferred (`rpc`); the read returns a last bar of 2026-11-20 → the same;
     the read returns no bars → `S1` succeeds and its benchmark component holds;
   - `@AC-35`: with `backtest.fundamentals.enabled` true, `S1` has a fundamentals condition and
     `S2` none. The filings read raises `UNAVAILABLE` → `S2` succeeds and `S1` is deferred; it
     returns `NOT_FOUND` → `S1` succeeds and its fundamentals condition holds; with the key false
     no filings read is issued;
   - `@AC-49`: `S1` has sector overrides and the sector read falls back → a decision made with the
     default bucket's parameters; a sector outage defers `S1`;
   - the guard: fundamentals unavailable for a strategy that needs them → `entry_denied =
     'fundamentals_unavailable'` and no entry; the symbol in `denied_symbols` → `entry_denied =
     'deny_list'` and no entry while an exit still fires;
   - `inputs_differ` is true for a fundamentals strategy with the key on and for a sector-override
     strategy, false otherwise;
   - `bar_epoch` is the larger of the primary and the benchmark last-bar seconds; `first_bar_time`
     the earlier first bar;
   - the trace of a plain strategy equals `compute_readiness_row`'s `readiness_json` for the same
     bars and inputs, byte for byte after `json.dumps(sort_keys=True)`, for the entry rule and the
     exit rule (design § 6 behavioural parity);
   - `fold_state`, a pure function:
     - `@AC-8`: a prior row dated 2026-11-25 in position since 2026-11-20, bars through 2026-11-27
       with no gap → the state starts in position with that entry date, `state_source` `chained`;
     - a prior row three sessions back → `caught_up`, and the intermediate bars are folded without
       the deny flag;
     - no prior row, or a prior row whose date is not among the fetched bars → `replayed`, starting
       from the prior anchors when there are any;
     - `@AC-28`: a re-entry cooldown of 31 days, a prior exit on 2026-11-20 and a true entry
       condition on 2026-11-27 → decision `neither`;
     - `@AC-13`: in position and neither rule true → decision `neither`, state unchanged;
     - an edit does not reset position: the prior row of another fingerprint is still the start.

**Verification** (the gate of the Steps 19+20 unit):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_evaluation_strategy.py tests/test_evaluation_inputs.py tests/test_evidence_fingerprint.py tests/test_live_loop.py -q
uv run --extra dev pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
grep -n "def eval_strategy_row" tests/conftest.py   # C-13: one home
```

---

### Step 20 — service: `evaluate_strategy`, the formula reads, the fingerprints and `fold_state`

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/jobs/evaluation_strategy.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `_definition_fingerprint` at `app/handlers/servicer.py:7715`, `_formula_digest` at `:7760`, `_evidence_fingerprint` at `:7789-7797` (raises `ValueError` when a digest is not a string), `_row_to_strategy_definition` at `:7864`. `live_loop.py:41-52` already imports module-level helpers from the servicer.
- `StrategyEvaluator.for_owner(owner)` at `app/services/evaluator.py:261-269` (raises `ValueError` for an empty or `system` owner, through `owner_metadata`, `app/identity.py:11-15`); `evaluate_with_series(definition, bars, signals_map, benchmark_bars, fundamentals, formula_fundamentals, formula_fundamentals_data, sector_by_bar)` → `(decisions, component_series)` at `:326-395`; `formula_fundamentals_data=None` makes the formula channel read the point-in-time list (`:772-774`); a `source_symbol` absent from `benchmark_bars` holds (`:783-785`); the `filed_date < bar_date` filter (`_fundamental_as_of_series`, `:78`); a `NOT_FOUND` formula is skipped and recorded in `unreadable_formulas` (`:285-290`).
- `UNREADABLE_FORMULA_CODES` at `:104`, `FormulaExecutionError` at `:107-119`, `_is_transient_formula_error` at `:149-155`; `trace_rule` (Step 10).
- `assess(definition, formula_fund_map, eval_dates, *, symbol, pit, snap, failures, gate_enabled, bars_failed=False)` at `app/services/fundamentals_guard.py:73-83`; `Availability.UNAVAILABLE` at `:25`; `_definition_has_fundamental` at `:38`, `_definition_wants_fundamentals_formula` at `:44`. The live loop's call: `app/engine/live_loop.py:757-768`.
- The fundamentals-needed rule: a FUNDAMENTAL operand or a fundamentals formula, with `backtest.fundamentals.enabled` on (`app/handlers/servicer.py:1919-1925`).
- `sector_params.has_overrides(definition)` at `app/services/sector_params.py:34`, `apply_sector(definition, sector)` at `:102`; the live loop's use at `app/engine/live_loop.py:783-785`.
- The deny rule: `denied = {…definition.denied_symbols}` at `app/engine/live_loop.py:145`.
- `_apply_transition` at `app/engine/live_loop.py:209-241`, `_replay_state` at `:244-274`; `resolve_cooldown_days` (Step 10); `default_cooldown_days(cfg)` at `app/handlers/servicer.py:387-389`.
- Legacy `bar_epoch`: `max(bars[-1].time.seconds if bars else 0, benchmark_epoch)` at `app/services/readiness.py:96`.
- The unreadable marker: `{**_empty_readiness(symbol), "formula_unreadable": True}` (`app/services/evaluator.py:487`).
- Header propagation (C-03): every indicators call carries `owner_metadata(user)` (through `for_owner` and the `GetFormula` pre-read) plus the attempt's trace id (added by `JobIndicators`, Step 18); the users are snapshotted real owners, so `for_owner` cannot raise.
- Design § 3 step 3 and § 4; D-6, D-7, D-15, D-18, D-19, D-21, D-22.

**Lands with**: `Step 19`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `class FormulaReads`, for one attempt: `get(owner, formula_id)` issues one `GetFormula` per
   `(owner, formula_id)` through `JobIndicators` with `owner_metadata(owner)` and remembers a
   formula, `NOT_FOUND` or `PERMISSION_DENIED`; any other error raises `InputOutage("formula")` and is not remembered.
2. `StrategyOutcome`: a small frozen dataclass holding either the column values of one
   `strategy_eval_results` row (design § 9) or `deferred` with reason `rpc` or `budget`.
3. `fold_state(prior, bars, decisions, cooldown_days, exit_cooldown_days, deny_entry)`, as the
   table of design § 4: with a prior row whose `bar_date` is among the fetched bars, start from its
   state and apply `_apply_transition` over the bars after it and before the last, without deny;
   otherwise `_replay_state(bars[:-1], decisions[:-1], …, initial_*=the prior anchors)`. Then one
   `_apply_transition` for the last bar with `deny_entry`. It returns `(in_position, entry_at,
   last_exit_at, decision, state_source)` with `decision` `entry`, `exit` or `neither`.
4. `async def evaluate_strategy(row, *, symbol, bars, prior, inputs, indicators, formulas,
   fundamentals_enabled, default_days, default_exit_days) -> StrategyOutcome`, as design § 3
   step 3, in this order:
   - the definition from the row; the formula pre-read; the fingerprints (`def_fp`, and
     `fingerprint` from the digests with a refusal mapped to the literal `"not_found"` or
     `"permission_denied"`; `fingerprint = def_fp` for a row decided before any formula read);
     `inputs_differ`;
   - a `PERMISSION_DENIED` on the pre-read → a `formula_unreadable` outcome whose two traces carry
     the marker;
   - the lazily loaded inputs the definition needs: benchmark bars per distinct `source_symbol`,
     filings when the fundamentals rule holds, the sector when it has overrides (then
     `apply_sector`);
   - the guard and the deny list, giving `deny_entry` and `entry_denied`;
   - one evaluation: `StrategyEvaluator(indicators, ()).for_owner(row["user_id"])` built fresh for
     this strategy (`indicators` is the attempt's `JobIndicators`, which adds the trace id), then
     `evaluate_with_series(definition, bars, None, benchmark_bars, filings, fmap, None)` (D-6);
   - the unreadable refs (the pre-read `NOT_FOUND` set and the evaluator's `unreadable_formulas`)
     and the two traces through `trace_rule` at the last bar;
   - `bar_epoch`, `first_bar_time`, `conviction` of the last decision, the cooldown days through
     `resolve_cooldown_days`, and `fold_state`.
5. The whole body is inside one `try … except Exception`, classified by the table of design § 3
   ("Classification of an exception raised in a strategy body"); `InputOutage` and a transient
   error give `deferred{rpc}`; nothing is re-raised (D-21). `asyncio.CancelledError` is a
   `BaseException` and propagates; the handler contract forbids catching it. Each outcome records
   `record_evaluation_strategy` with the outcome of design § 11.
6. The function reads no clock and no current-snapshot RPC: the last bar it sees is the caller's
   `bars[-1]` (FR-5).

**Verification** (run with Step 19's gate; the unit commits once):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_job_handler_contract.py tests/test_live_loop.py tests/test_readiness.py -q
ruff check . && ruff format --check .
grep -n "datetime.now\|time.time()" app/jobs/evaluation_strategy.py   # no output: no wall clock in the evaluation (FR-5)
grep -n "strategy_cooldowns" app/jobs/evaluation_strategy.py   # no output (FR-4)
```

---

### Step 21 — test: the symbol job's reads, write blocks and outbox

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_evaluation_symbol_job.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Fixtures: `evaluation_pg`, `seed_session`, `seed_strategy`, `daily_bars` (Step 15); `eval_marketdata_stub`, `eval_indicators_stub` (Step 17); `eval_strategy_row` (Step 19); `StageJob` (368 Step 18); `snapshot_watcher` (`tests/conftest.py:63`); `metric_reader`, `metric_sum`.
- The `real_pg` marker: `pyproject.toml:34`.
- `make_symbol_handler`: **Not found** — created by Step 22.
- C-13: no new shared literal; strategies, sessions, markers and result rows come from `seed_strategy`, `seed_session`, `seed_marker` and `seed_result` (Step 15); the one outbox row of `@AC-61` is a single local `INSERT`.

**Lands with**: `Step 22`

**TDD**: `red-green required`

**Covers**: `AC-4`, `AC-5` (the stored rows), `AC-6`, `AC-8` (the restart), `AC-9`, `AC-11`, `AC-12`, `AC-13` (no outbox row), `AC-27` (one call), `AC-28` (no outbox row), `AC-30`, `AC-47` (the job succeeds), `AC-50`, `AC-60`, `AC-61`, `AC-62` (the rows), `AC-63` (no evaluation)

**Instructions**:
`tests/test_evaluation_symbol_job.py` (`real_pg`), calling the handler directly with a `StageJob`
of kind `evaluation.symbol`, epoch `2026-11-27#1`. Unless a case says otherwise the run row is the
`seed_session` default (`eval_pass=1`, age 0, not done):
- `@AC-4`: `u1` has active `S1` (live-enabled), active `S2` (not live-enabled) and inactive `S3`
  → after the job, result rows exist for `S1` and `S2` on `AAPL` and 2026-11-27 and none for `S3`;
  the job returns `Succeeded` and the marker for `AAPL` is complete (RED);
- `@AC-27`: `u1` has 3 active strategies and `u2` has 2 → `GetBars` for `AAPL` was called once,
  with `stored_only` true;
- `@AC-62`: `QQQ` listed only by `system`, `u1` and `u2` snapshotted with one strategy each → rows
  for both; `@AC-63`: `u3` has `snapshotted` false and one active strategy → no row for `u3`;
- `@AC-5`, `@AC-47`: one strategy of `u1` fails (`formula_unreadable`, then a `KeyError`) → its row
  holds the failure and no decision, the other strategies of `u1` and those of `u2` have a
  decision, and the job returns `Succeeded`;
- `@AC-11`: `S1` out of position after 2026-11-25 and an entry on 2026-11-27 → 1 outbox row for
  `(u1, S1, AAPL, 2026-11-27, entry)` in state `pending`, with the row's `fingerprint`,
  `bar_time` and `conviction`; `@AC-13`, `@AC-28`: a `neither` decision writes no outbox row;
- `@AC-8`: a stored row for 2026-11-25 in position since 2026-11-20; a new handler instance (a
  restart) runs the job for 2026-11-27 → the new row starts in position with that entry date,
  `state_source` `chained`, and `GetBars` was called once;
- `@AC-9`: `analysis.strategy_cooldowns` holds one row before the job; after a job that records an
  entry its rows are unchanged (same count, same values);
- `@AC-6`: the job committed 2 rows for `u1`; running the same job again leaves exactly 2 rows with
  the same `decision`, `in_position`, `entry_at`, `fingerprint` and `computed_at`;
- `@AC-12`: the job decided an entry and is retried after a lost lease (a second handler call with
  `attempts=2`) → exactly 1 outbox row;
- `@AC-50`: the first attempt commits `u1`'s block and fails before `u2`'s (a `StageJob` whose
  `db()` raises when the block for `u2` is opened) → the retry leaves `u1`'s rows unchanged and
  writes `u2`'s;
- `@AC-30`: `u1`'s write block fails before it commits (a `StageJob` whose connection raises on
  the statement that names `strategy_eval_outbox`) → neither a result row nor an outbox row exists
  for `u1`;
- `@AC-60`: a pass-1 row exists for `S1`; `S1` is edited (a new fingerprint) before pass 2 (the run row
  moved to `eval_pass=2`, the job's epoch `2026-11-27#2`) → the
  pass-2 job leaves exactly 1 row for `(S1, AAPL, 2026-11-27)`;
- `@AC-61`: an outbox row `(u1, S1, AAPL, 2026-11-27, exit)` exists; a writer that commits an
  `entry` result for the same key inserts no `entry` outbox row;
- two concurrent writers for the same symbol and session (two handler calls on two connections,
  the second started while the first holds the marker lock): exactly one result row per strategy
  and one outbox row per transition;
- the prior-state read: with a failure row on 2026-11-26 and a success row on 2026-11-25, the
  state continues from 2026-11-25; with two rows for one bar, the earlier `computed_at` is the
  prior state;
- a symbol with no bar for the session in the `GetBars` response → a `data_unavailable` row for
  every pending strategy and a complete marker;
- no pending strategy (every key already has a row) → the marker is set complete and no RPC is
  issued;
- every marketdata call carries `SYSTEM_READ_META` and one `x-trace-id`; every indicators call
  carries one `x-user-id` equal to the strategy's owner, no `x-internal-caller`, and the same
  trace id; one trace id per attempt;
- telemetry: `analysis.evaluation.symbols{outcome="complete"}` +1 and
  `analysis.evaluation.outbox{state="pending"}` +1 per inserted outbox row, recorded after the
  commit.

**Verification** (the gate of the Steps 21+22 unit):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_evaluation_symbol_job.py tests/test_job_handler_contract.py tests/test_config_read_classification.py -q
uv run --extra dev pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
grep -n "from tests.conftest" tests/test_evaluation_symbol_job.py   # C-13: fixtures imported
cd ../.. && node scripts/check-config-wiring.mjs --final
```

---

### Step 22 — service: the symbol job handler

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/jobs/evaluation_symbol.py` — create
- `scripts/config-wiring.json` — modify (one `receivers` entry)

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `job.db(budget)` and its cap (`app/engine/job_graph.py:304-307`); `ATTEMPT_DEADLINE_S = 900.0` (`:32`). The worker reports a result in its own transaction, after the handler returned (`_writer`, `:582-627`), so a handler block never holds the report (no H1/H2 exposure, D-8).
- The handler contract (`tests/test_job_handler_contract.py:48-111`): no `asyncpg` import, no `.acquire(`, no `db_pool`/`control_pool` name, no import of `app.repositories.pipeline_jobs` except `prune_batch`, no catch of `BaseException`/`CancelledError`/`AttemptStopped`, no bare `except`, no `asyncio.shield`, no `timeout`/`wait_for` around a `.db(` block, and every await inside a block on `conn` or passing `conn=`.
- `BoundedTxn` exposes `fetch`, `fetchrow`, `fetchval`, `execute` (`app/repositories/read_budget.py:195-207`).
- `list_active_for_owners(user_ids, *, conn)` (Step 12); `parse_eval_epoch`, the kinds (Step 16); the loaders, `SymbolInputs`, `JobIndicators` (Step 18); `evaluate_strategy`, `FormulaReads` (Step 20); the telemetry helpers (Step 14); `settings.evaluation_enabled()` (Step 7).
- Config reads: `cfg.get_bool("backtest.fundamentals.enabled", False)` as `app/handlers/servicer.py:1924`; `cfg.get_int_present("strategy.default_exit_cooldown_days", 0)` as `app/engine/live_loop.py:804`; `default_cooldown_days(cfg)` at `app/handlers/servicer.py:387-389`. The `receivers` block of `scripts/config-wiring.json` (`:71-110`) has no entry for a file under `app/jobs/`; the spec-time probe of S-7 shows the gate fails without one.
- Tables: design § 9 (Step 8). The 368 tables: 368 design.md § 11.
- Design § 3 steps 0-4, § 4 (key, canonical row, prior state), § 5 (outbox); D-8, D-14, D-16, D-31. Header propagation: per-call `metadata=`, as Steps 18 and 20.

**Lands with**: `Step 21`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `make_symbol_handler(settings, *, marketdata, indicators, cfg, monotonic=time.monotonic)`
   returning `async def handler(job)`. A module-level `BenchmarkBars` instance is shared by the
   handlers of a process. Constants of this module under one comment citing design § 10: `SYMBOL_DB_BUDGET_S = 10`.
2. **Step 0.** `S, p = parse_eval_epoch(job.epoch)`. One `trace = uuid.uuid4().hex` per attempt;
   `md_meta = [*SYSTEM_READ_META, ("x-trace-id", trace)]`.
3. **Step 1, one `job.db(SYMBOL_DB_BUDGET_S)`,** the reads of design § 3 step 1 (a) to (f): the run
   row joined to the 368 run row (`pass`, `done_at`, `day_start`, `day_end`); the marker; the
   users of the symbol, sorted (snapshotted real users who list it, or every snapshotted real user
   when `system` lists it); their active strategies through `list_active_for_owners(users,
   conn=conn)`; the existing `(user_id, strategy_id)` keys for `(symbol, S)`; the prior state by
   the statement of design § 4. No pending `(user, strategy)` → a second block writes the complete
   marker; return `Succeeded()`.
4. **Step 2.** `bars = await load_primary_bars(…)`. Empty, or no session bar → every pending
   strategy gets a `data_unavailable` outcome. A `SymbolInputs` for the lazily loaded inputs.
5. **Step 3.** Per user (sorted), per strategy (in the order read): `await evaluate_strategy(…)`
   with `fundamentals_enabled = cfg.get_bool("backtest.fundamentals.enabled", False)`,
   `default_days = default_cooldown_days(cfg)` and `default_exit_days =
   cfg.get_int_present("strategy.default_exit_cooldown_days", 0)`, read once per attempt. One
   `JobIndicators` and one `FormulaReads` per attempt.
6. **Step 4, one `job.db(SYMBOL_DB_BUDGET_S)` per user,** exactly as design § 3 step 4:
   1. `SELECT pass, done_at FROM analysis.evaluation_runs WHERE session_date = $1 FOR SHARE`;
      `pass ≠ p` or done → leave the block with nothing written and return `Succeeded()`;
   2. the marker upsert `… ON CONFLICT (session_date, symbol) DO UPDATE SET pass =
      GREATEST(evaluation_symbols.pass, EXCLUDED.pass) RETURNING complete`; `complete` → leave;
   3. re-read this user's existing keys for `(symbol, S)` and drop the outcomes that already have a
      row under any fingerprint;
   4. the result insert over `unnest` arrays, `ON CONFLICT DO NOTHING RETURNING strategy_id,
      decision, fingerprint, bar_time, conviction`, with `computed_at = clock_timestamp()` and
      `run_id = job.run_id`;
   5. the outbox insert of design § 5 for the returned rows whose decision is `entry` or `exit`;
   6. in the job's last block, `UPDATE analysis.evaluation_symbols SET complete = $c, deferred =
      $n` (Step 24 defines `c` and `n` when something deferred; in this step nothing defers and
      `c` is true).
   Every statement is an `await conn.…` call. Telemetry is recorded after the block commits:
   `record_evaluation_outbox("pending", n)` for each insert that returned outbox rows, and
   `record_evaluation_symbol("complete")` once the last block commits (Step 24 adds the other
   outcomes).
7. Return `Succeeded()`. No `Verdict`, no executor thread (D-5).
8. `scripts/config-wiring.json`: add
   `"services/xstockstrat-analysis/app/jobs/evaluation_symbol.py:cfg": "analysis"` to `receivers`,
   in key order (S-7). No key is added to the stored set.

**Verification** (run with Step 21's gate; the unit commits once):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_job_handler_contract.py tests/test_pipeline_boot.py tests/test_config_read_classification.py -q
ruff check . && ruff format --check .
grep -n "FOR SHARE\|clock_timestamp()\|ON CONFLICT" app/jobs/evaluation_symbol.py
grep -n "strategy_cooldowns\|notify\|ledger" app/jobs/evaluation_symbol.py   # no output (FR-4, FR-7)
cd ../.. && node scripts/check-config-wiring.mjs --final && grep -n "evaluation_symbol.py:cfg" scripts/config-wiring.json
```

---

### Step 23 — test: superseded jobs, the switch, the pass budget and the deferral policy

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_evaluation_symbol_exits.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- The fixtures of Step 21; `shift_pipeline_job` shows the time-shift pattern for rows (`tests/conftest.py:571`): a test moves `pass_created_at` into the past with an `UPDATE` instead of sleeping.
- The data-stage run row's `pass_created_at` and `done_at` (368 design.md § 11) drive the yield.
- `settings.max_attempts()` is not used here: the per-pass attempt bound is the constant `EVAL_ATTEMPTS_PER_PASS = 2` (design § 10); `job.attempts` is on `ClaimedJob` (`app/engine/job_graph.py:297`).
- The early exits, the budget rule and the deferral policy: **Not found** — added by Step 24.
- C-13: no new shared literal.

**Lands with**: `Step 24`

**TDD**: `red-green required`

**Covers**: `AC-32`, `AC-33`, `AC-37`, `AC-38`, `AC-43` (the job half)

**Instructions**:
`tests/test_evaluation_symbol_exits.py` (`real_pg`). A case that names pass N seeds `eval_pass=N`
and calls the handler with epoch `2026-11-27#N`; a case that names none is pass 1 (`eval_pass=1`,
age 0):
- `@AC-38`: the evaluation run for 2026-11-27 is done (`eval_done_age_s=60`); a requeued symbol job runs → 0 result rows,
  0 outbox rows, no RPC, `Succeeded`, INFO `evaluation job superseded` (RED);
- the run row is at pass 2 (`eval_pass=2`) → a pass-1 job writes nothing and issues no RPC;
- the run is marked done between the job's read and its write block (the test runs `UPDATE
  analysis.evaluation_runs SET done_at = now(), unevaluated = 0` after the evaluation phase, through
  a hook on the stub) → the `FOR SHARE` guard leaves the block
  with nothing written;
- `@AC-43`: `pipeline.evaluation_enabled` false at the start → `Succeeded`, no RPC, no row, no
  marker row or a marker that is not complete, `symbols{outcome="disabled"}` +1; the switch turned
  off between the evaluation and the write block → no row for the remaining users;
- `@AC-37`: pass 3 was created 61 minutes ago (`eval_pass=3, eval_pass_age_s=3660`) and `S1`, `S2` of `u1` have no row → the job makes 0
  marketdata and 0 indicators calls, writes rows for `S1` and `S2` with failure `deferred` and
  `defer_reason` `budget`, and the marker is complete; `symbols{outcome="over_budget"}` +1;
- pass 1 created 61 minutes ago (`eval_pass=1, eval_pass_age_s=3660`) → no call, no row, the marker is not complete;
- the yield (pass 1, the default): the case's own session keeps the `seed_session` defaults (data
  stage done); a second `seed_session(pool, date(2026, 11, 30), users=[], universe=[], bars=[],
  done=False, stage_pass_age_s=3600, eval_pass=None)` → no marketdata and no indicators call, no
  result row, no complete marker, `symbols{outcome="yielded"}` +1; with `stage_pass_age_s=14400`
  the job evaluates as usual (no yield);
- `@AC-33`: `GetBars` returns `UNAVAILABLE` on pass 1 → the first attempt (`attempts=1`) raises a
  transient error; the second attempt (`attempts=2`) returns `Succeeded`; no result row and no
  complete marker exist for `AAPL`;
- `@AC-32`: indicators returns `UNAVAILABLE` for the formula of `S1` → on pass 1, attempt 2, `S1`
  has no row, `S2` has its row and the marker is not complete with `deferred = 1`; on pass 3 the
  job writes a row for `S1` with failure `deferred` and `defer_reason` `rpc`, and the marker is
  complete;
- a deferred strategy on pass 1, attempt 1 → the committed rows stay, the handler raises a
  transient error after the commits, and the retry skips the committed rows;
- the work budget: with `WORK_BUDGET_S` patched to 0.2 s and a slow indicators stub, the in-flight
  user's finished rows are committed, the rest count as deferred `budget`, and no
  `asyncio.timeout` wraps a `.db(` block (the contract test);
- a bars outage on pass 3 writes `deferred{rpc}` rows for every pending strategy and a complete
  marker;
- every last-pass job that runs to its write block sets the marker complete.

**Verification** (the gate of the Steps 23+24 unit):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_evaluation_symbol_exits.py tests/test_evaluation_symbol_job.py tests/test_job_handler_contract.py -q
uv run --extra dev pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
```

---

### Step 24 — service: the symbol job's early exits, pass budget and deferral policy

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/jobs/evaluation_symbol.py` — modify

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- The handler of Step 22.
- A transient failure is any exception that is not `PermanentJobError` (`classify`, `app/engine/job_graph.py:104-105`); the worker retries it with backoff up to `pipeline.max_attempts`.
- The contract forbids a timeout around a `.db(` block only (`tests/test_job_handler_contract.py:87-92`), so each user's evaluation phase may run under `asyncio.timeout`.
- A cancelled `ExecuteFormula` leaves its server run alive for at most `timeout_ms + grace_ms` (`services/xstockstrat-indicators/app/services/sandbox.py:737`).
- Design § 2 "Pass budget" and "Kill switch", § 3 steps 0, 1, 4 and 5 and "Bound"; D-13, D-17, D-25, D-26.

**Lands with**: `Step 23`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Constants, under the same comment: `EVAL_ATTEMPTS_PER_PASS = 2`,
   `WORK_BUDGET_S = 600`.
   The two SQL intervals are written as the literals `interval '60 minutes'` and `interval '3
   hours'` (no constant, so the grep in this step's Verification matches).
2. **Start.** Switch off → `record_evaluation_symbol("disabled")`, `Succeeded()`, before any read.
3. **In the step-1 block,** also read `now() − pass_created_at > interval '60 minutes' AS
   over_budget` (database time) and whether some data-stage run has `done_at IS NULL AND
   pass_created_at > now() − interval '3 hours'` (the yield, D-25). Then:
   - `pass ≠ p` or done → INFO `evaluation job superseded`, `record_evaluation_symbol("superseded")`,
     `Succeeded()`;
   - the marker complete → `Succeeded()`;
   - `over_budget` or the yield → no RPC. On passes 1 and 2 nothing is written. On pass 3 a write
     block per user writes `deferred` rows with `defer_reason` `budget` for the pending strategies
     (their `fingerprint` and `def_fingerprint` are the definition fingerprint) and the complete
     marker. Record `over_budget` or `yielded`.
4. **Work budget.** The clock starts at the first read. Each user's evaluation phase runs under
   `asyncio.timeout(remaining)`; the block contains no `.db(` call. When it expires, the outcomes
   finished so far are kept and the user's remaining strategies, and every later user's, count as
   deferred with reason `budget`.
5. **Symbol-level outage.** `InputOutage("bars")` defers every pending strategy with reason `rpc`.
6. **Before each write block** re-read the switch: off → write nothing more and return
   `Succeeded()`.
7. **The marker.** In the job's last block `complete = (nothing deferred) or p == PASSES`, and
   `deferred` = the number of deferred strategies. On pass 3 each deferred strategy gets a
   `deferred` row with its reason (`rpc` or `budget`) in the same block.
8. **Deferral policy** (something deferred and `p < PASSES`), after the commits:
   `job.attempts < EVAL_ATTEMPTS_PER_PASS` → raise a transient error (`RuntimeError` naming the
   count); otherwise `Succeeded()` with the marker incomplete. Record `complete` or `incomplete`.

**Verification** (run with Step 23's gate; the unit commits once):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_job_handler_contract.py -q
ruff check . && ruff format --check .
grep -n "interval '60 minutes'\|interval '3 hours'" app/jobs/evaluation_symbol.py   # both gates use database time
```

---

### Step 25 — test: the closing job

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_evaluation_close.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Fixtures: `evaluation_pg`, `seed_session`, `seed_strategy` (Step 15); `eval_strategy_row` (Step 19); `StageJob` (368 Step 18); `metric_reader`, `metric_sum`.
- `_definition_fingerprint(definition_json)` at `app/handlers/servicer.py:7715`.
- The candidate statement and the block rules: design § 2 "Closing job" and "The post-done writer rule".
- `make_close_handler`: **Not found** — created by Step 26.
- C-13: no new shared literal; an existing result row (the "another fingerprint" case) comes from `seed_result` (Step 15).

**Lands with**: `Step 26`

**TDD**: `red-green required`

**Covers**: `AC-2` (no row), `AC-39`, `AC-40`, `AC-63` (no closing row)

**Instructions**:
`tests/test_evaluation_close.py` (`real_pg`), calling the handler with a `StageJob` of kind
`evaluation.close`, epoch `2026-11-27#1`, run id `evaluation_close:2026-11-27#1`. The base seeding
is `eval_done_age_s=60` (run done, `closed_at` NULL) and strategies seeded with the default
`created_at` (before `done_at`); the `created_at` boundary cases pass an explicit `created_at`
computed from the run's stored `done_at`, read back:
- `@AC-39`: the run is done; `u1`, active `S1` and `AAPL` have no row → after the job 1 row exists
  for `(u1, S1, AAPL, 2026-11-27)` with failure `deferred`, `defer_reason` `unrun`, `fingerprint`
  and `def_fingerprint` equal to `_definition_fingerprint` of the current `S1` definition and
  `run_id` `evaluation_close:2026-11-27#1`; `closed_at` is set; `strategies{outcome="unrun"}` +1
  (RED);
- `@AC-40`: `closed_at` is set (`eval_closed=True`) → a second run writes 0 rows and returns `Succeeded`;
- `@AC-2`: `ZZZZ` is in the snapshot with no bar record → no row for `ZZZZ`;
- `@AC-63`: `u3` has `snapshotted` false → no row for `u3`; an inactive strategy gets none; a
  strategy with `created_at` after `done_at` gets none; a strategy with `created_at` equal to `done_at`
  gets a row; a symbol listed only under `benchmark`
  gets none; a system-scope symbol gets a row for every snapshotted real user;
- a pair that already has a row under another fingerprint gets no second row;
- no outbox row is written;
- 12,000 candidates → three blocks of at most 5,000 and `closed_at` set in the last one;
- the run is not done (`eval_done_age_s=None`) → nothing is written and `closed_at` stays NULL;
- `pipeline.evaluation_enabled` false → `Succeeded`, nothing written, `closed_at` NULL;
- the self-stop: with `CLOSE_SELF_STOP_S` patched to 0 after the first block, the handler raises a
  transient error; the next attempt continues from the data and closes the run;
- two concurrent closing attempts on two connections: every candidate has exactly one row and
  `closed_at` is set once;
- a malformed epoch (`2026-11-27`, `2026-11-27#4`) raises `PermanentJobError`.

**Verification** (the gate of the Steps 25+26 unit):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_evaluation_close.py tests/test_job_handler_contract.py -q
uv run --extra dev pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
grep -n "from tests.conftest" tests/test_evaluation_close.py   # C-13: fixtures imported
```

---

### Step 26 — service: the closing job

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/jobs/evaluation.py` — modify

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `app/jobs/evaluation.py` (Step 16): the kinds, `parse_eval_epoch`, the constants block.
- A self-stopping handler with repeated blocks: `app/jobs/retention_prune.py:17-34` (`monotonic() - started >= PRUNE_SELF_STOP_S`).
- `_definition_fingerprint` at `app/handlers/servicer.py:7715`; importing module-level servicer helpers from a job module is allowed by the contract (it forbids the names listed in Step 22's evidence only).
- A multi-row insert is one statement over `unnest` arrays (`_PARK_INSERT_SQL`, `app/repositories/pipeline_jobs.py:101-108`).
- Design § 2 "Closing job" (the candidate statement, verbatim) and "The post-done writer rule"; D-26, D-36. No outbound call.

**Lands with**: `Step 25`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Constants, under the comment of Step 16: `CLOSE_ROUNDS = 3`, `HEAVY_DB_BUDGET_S = 30`,
   `CLOSE_BLOCK_ROWS = 5000`, `CLOSE_SELF_STOP_S = 300`.
2. `make_close_handler(settings, *, monotonic=time.monotonic)`, as design § 2:
   - parse the epoch (`S#r`, r in {1, 2, 3}); switch off → `Succeeded()` with nothing written;
   - repeated `job.db(HEAVY_DB_BUDGET_S)` blocks, each of which: locks the run row (`SELECT done_at,
     closed_at … FOR UPDATE`; not done or `closed_at` set → leave, `Succeeded()`); reads up to
     `CLOSE_BLOCK_ROWS` candidates after the keyset cursor with the statement of design § 2;
     inserts the `deferred`/`unrun` rows through `unnest … ON CONFLICT DO NOTHING` with
     `def_fingerprint = fingerprint = _definition_fingerprint(definition_json)`, `run_id =
     job.run_id` and `computed_at = clock_timestamp()`; and, when fewer than `CLOSE_BLOCK_ROWS`
     candidates came back, sets `closed_at = now()` in the same block;
   - before each block, `monotonic() - started >= CLOSE_SELF_STOP_S` → raise a transient error
     (the `NOT EXISTS` filter is the resume point);
   - `record_evaluation_strategy("unrun")` once per inserted row, after the commit.
3. The handler writes no outbox row and no marker row.

**Verification** (run with Step 25's gate; the unit commits once):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_job_handler_contract.py tests/test_evaluation_run_shard.py -q
ruff check . && ruff format --check .
grep -n "FOR UPDATE" app/jobs/evaluation.py
```

---

### Step 27 — test: the dry-run dispatcher

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_evaluation_dispatch.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Fixtures: `evaluation_pg` (Step 15), `StageJob` (368 Step 18), `metric_reader`, `metric_sum`.
- The outbox columns and the `(state = 'pending') = (drained_at IS NULL)` check: design § 9.
- `make_dispatch_handler`: **Not found** — created by Step 28.
- C-13: outbox rows are inserted by a local helper with one consumer.

**Lands with**: `Step 28`

**TDD**: `red-green required`

**Covers**: `AC-14`, `AC-22` (the dispatcher holds no stub)

**Instructions**:
`tests/test_evaluation_dispatch.py` (`real_pg`), calling the handler with a `StageJob` of kind
`evaluation.dispatch`, epoch `2026-11-27`:
- `@AC-14`: 1 pending row for `(u1, S1, AAPL, 2026-11-27, entry)` → after the job its state is
  `suppressed` and `drained_at` is set; `analysis.evaluation.outbox{state="suppressed"}` +1 (RED);
- `@AC-22`: `inspect.signature(make_dispatch_handler)` has no stub parameter, and the handler
  function's source names neither `notify` nor `ledger` nor `EmitAlert` nor `AppendEvent`;
- rows of an older bar date are drained too; a `suppressed` row is not touched again;
- 2,500 pending rows → three blocks of at most 1,000, all suppressed;
- the self-stop: with `DISPATCH_SELF_STOP_S` patched to 0 after the first block the handler returns
  `Succeeded` with 1,500 rows still pending;
- `pipeline.evaluation_enabled` false → `Succeeded`, no row changes;
- a malformed epoch (`2026-11-27#1`) raises `PermanentJobError`.

**Verification** (the gate of the Steps 27+28 unit):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_evaluation_dispatch.py tests/test_job_handler_contract.py -q
uv run --extra dev pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
```

---

### Step 28 — service: the dry-run dispatcher

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/jobs/evaluation.py` — modify

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `app/jobs/evaluation.py` (Steps 16, 26).
- The only outbox-like queue in the repo is notify's webhook delivery queue (recon § F); analysis has none. The future delivery key `strategy_eval:{u}|{s}|{sym}|{date}|{kind}` is derivable from the row (`packages/proto/ledger/v1/ledger.proto:46-50`); it is not built here.
- Design § 5 "Dispatcher"; FR-7; D-8. The handler makes no outbound call, so header propagation does not apply and no alert or ledger event can be produced.

**Lands with**: `Step 27`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Constants: `DISPATCH_DB_BUDGET_S = 10`, `DISPATCH_BATCH = 1000`, `DISPATCH_SELF_STOP_S = 120`.
2. `make_dispatch_handler(settings, *, monotonic=time.monotonic)`: `parse_session_epoch`; switch
   off → `Succeeded()`; repeated `job.db(DISPATCH_DB_BUDGET_S)` blocks running `UPDATE
   analysis.strategy_eval_outbox SET state = 'suppressed', drained_at = now() WHERE (user_id,
   strategy_id, symbol, bar_date, kind) IN (SELECT … WHERE state = 'pending' ORDER BY created_at
   LIMIT 1000 FOR UPDATE SKIP LOCKED)` until a block updates fewer than `DISPATCH_BATCH` rows or
   `DISPATCH_SELF_STOP_S` has passed; `record_evaluation_outbox("suppressed", n)` after each
   commit; `Succeeded()`.
3. The factory takes no stub and reads no key other than the kill switch. Delivery code, and the
   switch that enables it, belong to program feature 4.

**Verification** (run with Step 27's gate; the unit commits once):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_job_handler_contract.py -q
ruff check . && ruff format --check .
grep -n "SKIP LOCKED" app/jobs/evaluation.py
grep -in "EmitAlert\|AppendEvent\|notify_pb2\|ledger_pb2" app/jobs/evaluation.py   # no output (FR-7)
```

---

### Step 29 — test: retention

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_evaluation_retention.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Fixtures: `evaluation_pg` (Step 15), `StageJob` (368 Step 18).
- The retention rules: design § 8; FR-12. The canonical row of a bar: the earliest `computed_at`, then the smallest fingerprint (design § 4).
- `make_retention_handler`: **Not found** — created by Step 30.
- C-13: result rows come from `seed_result` and markers from `seed_marker` (Step 15).

**Lands with**: `Step 30`

**TDD**: `red-green required`

**Covers**: `AC-23`, `AC-65`

**Instructions**:
`tests/test_evaluation_retention.py` (`real_pg`), calling the handler with epoch `2026-11-27`:
- `@AC-23`: `S1` on `AAPL` has rows for 30 sessions ending 2026-11-27, 25 of them dated before
  2026-11-20, of which 2 are transitions → the 5 rows dated 2026-11-20 or later and the 2
  transition rows remain, and 23 rows are deleted (RED);
- `@AC-65`: a successful row for 2026-11-02 and `deferred` rows for every session from 2026-11-03
  to 2026-11-27 → the 2026-11-02 row remains;
- the latest bar of a pair whose newest row is 40 days old remains (a departed pair);
- a bar with two rows whose canonical row is an entry keeps both rows; a bar whose non-canonical
  row alone is a transition is deleted;
- suppressed outbox rows drained more than 7 days ago are deleted; a pending row of any age and a
  row drained 6 days ago remain;
- `evaluation_symbols` rows dated before S − 30 days are deleted; `evaluation_runs` and
  `evaluation_parity` rows are never deleted;
- 12,000 deletable rows → three blocks; the self-stop returns `Succeeded` with rows left;
- `pipeline.evaluation_enabled` false → nothing is deleted.

**Verification** (the gate of the Steps 29+30 unit):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_evaluation_retention.py tests/test_job_handler_contract.py -q
uv run --extra dev pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
```

---

### Step 30 — service: retention

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/jobs/evaluation.py` — modify

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `app/jobs/evaluation.py` (Steps 16, 26, 28).
- A batched delete inside `job.db()` blocks with a self-stop: `app/jobs/retention_prune.py:17-34`.
- Indexes that serve the scan: `idx_strategy_eval_results_bar (bar_date)` and the primary key (design § 9).
- Ledger fails 2026-11-27 pipeline-job-graph: a guard evaluated on an older snapshot than the row lock that follows it is not re-checked under READ COMMITTED. Here the delete's keep-rules are evaluated in the deleting statement itself, and no writer adds a row for a bar older than 7 days (a run leaves the window after 7 days, design § 2).
- Design § 8; FR-12. No outbound call.

**Lands with**: `Step 29`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Constants: `RESULT_KEEP_DAYS = 7`, `OUTBOX_KEEP_DAYS = 7`, `MARKER_KEEP_DAYS = 30`,
   `RETENTION_BATCH = 5000`, `RETENTION_SELF_STOP_S = 120`.
2. `make_retention_handler(settings, *, monotonic=time.monotonic)`: `parse_session_epoch` → S;
   switch off → `Succeeded()`; the three deletes below run in order, each looped separately, one statement per
   `job.db(HEAVY_DB_BUDGET_S)` block, until a block affects fewer than `RETENTION_BATCH` rows; the
   self-stop, checked before each block, ends the whole handler with `Succeeded()`:
   - result rows, keyset on `bar_date`: delete the rows of every `(user_id, strategy_id, symbol,
     bar_date)` with `bar_date < S − 7 days` unless that bar is the pair's latest bar, the pair's
     latest bar whose canonical row has no failure, or a bar whose canonical row has decision
     `entry` or `exit`;
   - outbox rows with `state = 'suppressed' AND drained_at < now() − interval '7 days'`;
   - `evaluation_symbols` rows with `session_date < S − 30 days`.
3. `evaluation_runs` and `evaluation_parity` are not touched.

**Verification** (run with Step 29's gate; the unit commits once):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_job_handler_contract.py -q
ruff check . && ruff format --check .
grep -n "DELETE FROM analysis\.\(evaluation_runs\|evaluation_parity\)" app/jobs/evaluation.py   # no output
```

---

### Step 31 — test: the evaluation ensure

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_evaluation_ensure.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `class VirtualTime` at `tests/conftest.py:608`, the `virtual_time` fixture at `:633-634`; `class FakeJobRepo` at `:644` with `enqueue` at `:849`, `count_by_run` (Step 11) and `list_by_run` (368 Step 36).
- `evaluation_pg`, `seed_session` (Step 15); `PipelineJobsRepository(pool)` on a test pool (`tests/test_retention_prune_job.py:40`); `insert_pipeline_job`, `shift_pipeline_job` (`tests/conftest.py:539`, `:571`).
- Ledger (insights, 2026-11-28 pipeline-job-graph): inject `monotonic`, test timer code on the virtual clock, and mutation-check such tests.
- Ledger (insights, 2026-11-29 strategy-eval-projection): walk every "X is enqueued when Y" claim through a crash and through the query window that selects Y.
- `app/engine/evaluation_ensure.py`: **Not found** — created by Step 32.
- C-13: `FakeEvaluationRuns` has one consumer (this file) and stays in it.

**Lands with**: `Step 32`

**TDD**: `red-green required`

**Covers**: `AC-20`, `AC-21` (the ensure half), `AC-31` (the pass is created), `AC-41`, `AC-42`, `AC-43` (the ensure half), `AC-59`, `AC-67`, `AC-70`, `AC-71`

**Instructions**:
1. A local `FakeEvaluationRuns(clock)`: an in-memory `EvaluationRuns` whose "database now" is a
   settable wall time advanced with the virtual clock, with the same method results, a settable
   pending count and helpers to seed data-stage and evaluation run rows.
2. Unit cases on `virtual_time` with `FakeJobRepo` and `FakeEvaluationRuns`:
   - a done data-stage run with no evaluation run → one run row at pass 1 and one
     `evaluation.run` job, subject `global`, epoch `S#1`, run id `evaluation:S#1`, lane 20 (RED);
     the close, dispatch, retention and parity jobs have lane 10, subject `global`, epochs `S#1`,
     `S`, `S`, `S` and run ids `evaluation_close:S#1`, `evaluation_dispatch:S`,
     `evaluation_retention:S`, `evaluation_parity:S`; a pass-2 run job has lane 20;
     a second ensure instance on the same repository creates none;
   - the tick does its work at most once per 60 s;
   - `@AC-21`: `pipeline.evaluation_enabled` false → no run row and no job, on any tick;
   - `@AC-42`: at 2026-11-27T12:00Z, a data-stage run for 2026-11-19 done at 2026-11-19T22:00Z
     with no evaluation run → no run is created and one WARN `evaluation skipped: data stage run
     outside the window` names 2026-11-19; a second tick logs nothing more;
   - a data-stage run not done for more than 4 hours → one WARN `evaluation skipped: data stage run
     not done`; an evaluation run not done whose data stage finished more than 7 days ago → one
     WARN `evaluation run abandoned`;
   - `@AC-59`: a data-stage run for 2026-11-30 started 1 hour ago and not done, the evaluation run
     for 2026-11-27 on pass 1 with symbols pending → no evaluation run is created and the run stays
     on pass 1; closing and the parity enqueue of other sessions still run; with the gate on and pass
     1 finished with nothing pending, the run is still marked done and its close, dispatch and
     retention jobs are created;
   - a tick with an unfinished pass job calls `count_by_run` and never `list_by_run`; `list_by_run`
     is called only at done time;
   - only the oldest session whose run is absent or not done is worked on; a newer done session
     waits;
   - the pass check: an unfinished job of the pass stops it; zero job rows clears the mark and the
     next tick re-enqueues the pass;
   - `@AC-31`, `@AC-43`: pass 1 finished with symbols pending → no change before 30 minutes; after
     30 minutes the row is at pass 2 and one run job with epoch `S#2` exists; INFO `evaluation pass
     started`. The same when the symbols are pending because the switch was off during pass 1;
   - nothing pending, or pass 3 finished with symbols pending → the run is marked done with
     `unevaluated` equal to the pending count; the jobs `evaluation.close` (`S#1`),
     `evaluation.dispatch` and `evaluation.retention` exist; INFO `evaluation run done`; with
     `unevaluated > 0` also WARN `evaluation run done with unevaluated symbols`;
   - `@AC-20`: the first bar record of 2026-11-27 was written at 21:10:00 UTC and the last
     `evaluation.symbol` job of the run finished at 21:22:30 UTC → marking the run done records one
     point of 750 s on `analysis.evaluation.run_drain`; a second ensure instance records none; with
     no symbol job rows no point is recorded;
   - `@AC-41`: the run is done and `closed_at` is not set → no `evaluation.parity` job exists;
   - `@AC-70`: `closed_at` is set and no parity row exists → exactly 1 `evaluation.parity` job;
   - `@AC-67`: the round-1 close job finished while the switch was off and `closed_at` is not set;
     with the switch on, the next tick sets `close_round` 2 and enqueues one job with run id
     `evaluation_close:2026-11-27#2`; a pruned close-job row counts as a finished round;
   - `@AC-71`: the run for 2026-11-25 is done with 3 closing rounds finished and `closed_at` not
     set; the data-stage run for 2026-11-27 is done with no evaluation run → an evaluation run
     exists for 2026-11-27, and one WARN `evaluation run not closed` names 2026-11-25;
   - a finished parity job with no parity row → one WARN `evaluation parity not written`, and no
     second parity job; a second tick logs nothing more.
3. `real_pg` cases on `evaluation_pg` with the real `EvaluationRuns` and
   `PipelineJobsRepository`. Seeding: the absent-run case uses `seed_session(…, eval_pass=None)`;
   not done is the default; done and not closed is `eval_done_age_s=60`; closed is
   `eval_done_age_s=60, eval_closed=True`:
   - the window statement returns the sessions of the last 7 days whose evaluation run is absent,
     not done, done and not closed, or closed with no parity row, oldest first;
   - the pending statement counts the symbols of U(S) with no complete marker;
   - `window()` also returns the step-2 facts: a data-stage run of the last 7 days not done for
     more than 4 hours; an evaluation run not done whose data stage finished more than 7 days ago;
     a data-stage run done 8 days ago with no evaluation run (reported); one done 15 days ago (not
     reported); a run with `close_round` 3, its round-3 job finished and `closed_at` NULL;
   - the transaction rule: `open_run`, `advance`, `mark_done` and `next_close_round` commit the row
     change and the job row together; with an `enqueue` that raises, the row change is rolled back
     (a crash can leave no row state whose job is missing);
   - `mark_done` and `advance` are compare-and-set: of two concurrent calls one matches.
   Mutation-check the 30-minute spacing case and the `@AC-59` case (break the guard, see red).

**Verification** (the gate of the Steps 31+32 unit):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_evaluation_ensure.py tests/test_job_graph_worker.py -q
uv run --extra dev pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
grep -n "virtual_time\|from tests.conftest" tests/test_evaluation_ensure.py   # C-13: harness imported
```

---

### Step 32 — service: `EvaluationRuns` and `EvaluationEnsure`

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/engine/evaluation_ensure.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `app/engine/evaluation_ensure.py`: **Not found** — created by this step.
- The hook: `JobGraphWorker(…, ensures=())` and `if enabled(): await self._guarded("ensure", fn)` per entry in `maintenance_tick` (368 Step 37): **Not found** on this tree. Today `maintenance_tick` is at `app/engine/job_graph.py:715-728` and `_guarded` (`:730-735`) logs and swallows an `Exception`.
- The pattern to mirror: `DataStageRuns` and `DataStageEnsure(repo, runs, marketdata, settings, *, now, monotonic)` in `app/engine/data_stage_ensure.py` (368 Step 37, S-2, S-16): **Not found** on this tree.
- `repo.enqueue(kind, subject, epoch, *, run_id, lane, conn=None)` → `(job_id, created)`, `ON CONFLICT (kind, subject, epoch) DO NOTHING` (`app/repositories/pipeline_jobs.py:275-295`); with `conn=` the statement runs on the caller's transaction (`_txn`, `:240-243`), which is how design § 2's transaction rule is met without a second pool.
- `count_by_run`, `list_by_run` with `finished_at` (Step 12); `FINISHED_STATES` (`app/repositories/pipeline_jobs.py:17`).
- `bounded_txn(pool, budget_s, …)` at `app/repositories/read_budget.py:212-258`. The ensure uses the service pool through it and opens no pool (F-06).
- Kinds and key helpers (Step 16); `GLOBAL_SUBJECT` (368 Step 19); `settings.evaluation_enabled()` (Step 7); `record_evaluation_run_drain` (Step 14).
- The 368 run row: `analysis.data_stage_runs(session_date, pass_created_at, done_at, …)`; `symbol_bar.created_at` (368 design.md § 11).
- Design § 2 steps 0-8; D-4, D-13, D-17, D-25, D-26, D-32, D-41, D-42. The ensure makes no RPC (design § 13).

**Lands with**: `Step 31`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. A one-line module docstring, then constants under one comment citing design § 10:
   `ENSURE_PERIOD_S = 60`, `ENSURE_DB_BUDGET_S = 5`, and the SQL intervals `7 days` (window),
   `14 days` (skip-log horizon), `4 hours` (not-done log), `3 hours` (data stage running) and
   `30 minutes` (pass spacing).
2. `class EvaluationRuns` (S-2), constructed with the service pool and the job repository. Each
   method is one `bounded_txn(pool, ENSURE_DB_BUDGET_S)`; a method that changes the run row
   enqueues its job on the same transaction with `conn=tx`:
   - `window()` → the rows of design § 2 step 1, with the facts step 2 logs;
   - `data_stage_running()` → bool (step 3);
   - `open_run(S)`: the `INSERT … ON CONFLICT DO NOTHING` of step 4 and the pass-1 run job;
   - `enqueue_pass(S, p)`: the run job of a pass whose job rows are missing (step 5);
   - `pending(S)` → int, through `UNIVERSE_SQL`'s predicate (step 5);
   - `mark_done(S, p, pending, last_finished)` → bool: the compare-and-set of step 6 and, when it
     matched, the close (`S#1`), dispatch and retention jobs;
   - `advance(S, p)` → bool: the compare-and-set of step 7 with the 30-minute condition and, when
     it matched, the run job of pass p+1;
   - `next_close_round(S, r)` → bool: step 8's compare-and-set and the close job of round r+1;
   - `enqueue_parity(S)`;
   - `first_bar_at(S)` → `min(symbol_bar.created_at)` for the drain.
   Lanes (design § 1): run jobs `Lane.HELD`; close, dispatch, retention and parity
   `Lane.WATCHLIST`; subject `GLOBAL_SUBJECT`; run ids from `eval_run_id`, `close_run_id` and
   `aux_run_id`.
3. `class EvaluationEnsure(repo, runs, settings, *, monotonic=time.monotonic)` with one public
   coroutine `tick()` implementing design § 2 steps 0 to 8 in order:
   - step 0: switch off → return; at most one pass through the steps per `ENSURE_PERIOD_S`;
   - steps 1-2: the window read and the four WARN lines, each once per process per session;
   - step 3: the data-stage gate blocks a new run row and a pass advance only;
   - steps 4-7 for the oldest session whose run is absent or not done: open, pass check through
     `repo.count_by_run`, pending, done (with `last_finished` = the max `finished_at` of the
     `evaluation.symbol` rows over `repo.list_by_run(eval_run_id(S, q))` for q = 1..p, or `None`),
     advance; after a matched done: INFO `evaluation run done`, the drain point when both times
     exist, and the unevaluated WARN; a compare-and-set that matches no row re-reads the run row and
     continues from it;
   - step 8 for every done session in the window: the closing rounds (a missing close-job row
     counts as finished), the parity enqueue when `closed_at` is set and no parity row exists, and
     the `evaluation parity not written` WARN (once per process per session; parity is never
     re-enqueued after it ran).
4. Every cache (the enqueued marks, the logged-once sets, the last tick time) is process state the
   database can rebuild; no cache decides a gate the database decides.
5. `tick()` creates no task and no pool, and raises nothing the worker must handle beyond what
   `_guarded` logs.

**Verification** (run with Step 31's gate; the unit commits once):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_job_graph_worker.py tests/test_pipeline_boot.py -q
ruff check . && ruff format --check .
grep -n "create_pool\|asyncpg" app/engine/evaluation_ensure.py   # no output (F-06)
grep -c "conn=tx" app/engine/evaluation_ensure.py   # every row change enqueues on its own transaction
```

---

### Step 33 — test: the parity job

**Status**: `pending`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_evaluation_parity.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Fixtures: `evaluation_pg` (with `analysis.strategy_cooldowns` and `analysis.readiness_cache`), `seed_session`, `seed_strategy` (Step 15); `eval_strategy_row` (Step 19); `StageJob` (368 Step 18); `RecordingStub` (`tests/conftest.py:155`); `snapshot_watcher` (`:63`); `metric_reader`, `metric_sum`.
- The live loop's durable per-pair record: `analysis.strategy_cooldowns (user_id, strategy_id, symbol, last_exit_at, last_entry_at)` (`migrations/009`, `012`, `014`); the legacy readiness row: `analysis.readiness_cache (user_id, strategy_id, rule, symbol, def_fingerprint, bar_epoch, readiness_json, computed_at, valid_until)` (`migrations/022_readiness_cache.up.sql`).
- The platform's session-date rule: `SessionDate` adds 6 hours and takes the New York date (`packages/proto/marketsession/marketsession.go:20-25`).
- `app/jobs/evaluation_parity.py`: **Not found** — created by Step 34.
- C-13: result rows come from `seed_result` (Step 15); cooldown and readiness-cache rows are inserted by local helpers with one consumer.

**Lands with**: `Step 34`

**TDD**: `red-green required`

**Covers**: `AC-18`, `AC-19`, `AC-29`, `AC-55`, `AC-56`, `AC-57`, `AC-58`, `AC-66`, `AC-68`

**Instructions**:
`tests/test_evaluation_parity.py` (`real_pg`), calling the handler with a `StageJob` of kind
`evaluation.parity`, epoch `2026-11-27`, and a `RecordingStub` portfolio. A comparable legacy
`readiness_cache` row is inserted with `computed_at` 2026-11-27T23:00:00Z (after the seeded bar
record at 22:00Z, before the New York midnight 2026-11-28T05:00Z) and the result row's `bar_epoch`;
the result rows come from `seed_result` (default `first_bar_time` = `bar_date` − 399 days 05:00Z):
- `@AC-18`: 40 aligned comparable pairs that agree on 39 transitions, and 25 further pairs only the
  new path covers → one INFO `evaluation parity report` stating aligned 40, match 39, mismatch 1
  and new_only 25; one WARN `evaluation parity mismatch` with user, strategy, symbol, bar date and
  both values; one `evaluation_parity` row whose `report` holds the same counts (RED);
- `@AC-19`: 500 aligned transition mismatches → exactly 100 mismatch WARN lines for transitions and
  the report states 500; 500 readiness mismatches on the same bar add exactly 100 `evaluation parity mismatch` lines for
  readiness on top of the 100 for transitions, and the report states 500 for each;
- `@AC-29`: 10 comparable readiness pairs that agree on 9 → the report states 10 compared and 1
  mismatching, and has no opportunity section (no key naming opportunities);
- `@AC-55`: the live loop was in position before 2026-11-27 and the projection was not → the pair
  is counted `carried` or `reconverged`, and not in the mismatch count;
- `@AC-56`: a cooldown row whose entry stamp is 2026-11-30T05:00:00Z → `not_comparable` with reason
  `stamp`; the same for an entry and an exit both dated 2026-11-27;
- `@AC-57`: a legacy readiness row computed before the bar record of `AAPL` and 2026-11-27, and one
  whose `bar_epoch` differs from the result row's → each `not_comparable` with reason `window`;
- `@AC-66`: a legacy row computed at 2026-11-28T06:00:00Z with an equal `bar_epoch` →
  `not_comparable` with reason `window` (its 400-day window no longer holds the result row's first
  bar);
- `@AC-68`: a result row with `inputs_differ` true → `not_comparable` with reason `inputs`; the
  same for a `formula_unreadable` row;
- `@AC-58`: an `evaluation_parity` row exists for 2026-11-27 → the job logs no report, writes 0
  rows and adds nothing to the parity counter;
- live coverage: an allowlist strategy is compared on its allowlist minus the deny list; a
  non-allowlist strategy on held symbols and, when signal-eligible, on snapshot symbols; a pair in
  the snapshot but not held, not signal-eligible and not in the current watchlist is
  `not_comparable{membership}`; the blend strategy's pairs are `new_only`; a failed watchlist drain
  gives `not_comparable{drain}` for that owner's pairs;
- candidates are canonical success rows of strategies that are `active AND live_enabled`; a strategy that is not `live_enabled` contributes `new_only` only; a live-enabled candidate pair
  the live coverage rule does not cover is also `new_only` (`@AC-18`);
- readiness equality: `passing`, `total`, `formula_unreadable` and each leaf's `state`, `fn` and
  `threshold` equal, `lhs_value` and `conviction` within a relative 1e-9; a difference of 1e-12 is
  a match and 1e-6 a mismatch;
- the report carries the instance boot time, `restarted_since_prev_report` and `truncated`; with
  `PARITY_BUDGET_S` patched to 0 after the first page the report is written with `truncated` true;
- each watchlist drain carries `x-user-id` equal to the owner, no `x-internal-caller` and one
  trace id shared by the attempt's calls;
- `pipeline.evaluation_enabled` false → `Succeeded`, no row, no log;
- `analysis.evaluation.parity{aspect, result}` adds the report's counts once.

**Verification** (the gate of the Steps 33+34 unit):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_evaluation_parity.py tests/test_job_handler_contract.py -q
uv run --extra dev pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
grep -n "from tests.conftest" tests/test_evaluation_parity.py   # C-13: fixtures imported
```

---

### Step 34 — service: the parity job

**Status**: `pending`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/jobs/evaluation_parity.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `app/jobs/evaluation_parity.py`: **Not found** — created by this step.
- `LIVE_ENABLED_PREDICATE_SQL = "live_enabled = TRUE AND active = TRUE"` at `app/repositories/strategies.py:19`.
- The live loop's coverage rule: `resolve_universe` at `app/engine/live_loop.py:114-157` (`union = allowlist or (watchlist | held | (signals if definition.signal_eligible else set()))`, `universe = (union - denied) | deny_entry`); `strategy_symbols(definition)` at `:92`.
- The blend strategy id: `blend_strategy_id(cfg)` at `app/handlers/servicer.py:382-384` ("the sole reader"); calling it adds no read site to this file.
- The cooldown rows are written only on transitions, with the bar time of the latest entry and exit (`app/repositories/strategy_cooldowns.py:27`, `:43`; recon § C).
- The shared watchlist drain: `drain_watchlist(portfolio, meta, *, timeout=None)` and `UniverseReadError` in `app/engine/universe_reads.py` (368 Step 15): **Not found** on this tree.
- The legacy window: `_READINESS_LOOKBACK_DAYS = 400` (`app/handlers/servicer.py:339`), `_recent_range` (`:6907`).
- Header propagation (C-03): the only outbound call is the per-owner watchlist drain; it carries `owner_metadata(owner)` (`app/identity.py:11-15`) plus the attempt's trace id as a per-call `metadata=` (design § 13). The call reuses the `ListWatchlists` request of the shared drain; no new RPC is introduced.
- Design § 7 (verbatim rules); D-3, D-12, D-22, D-35, D-38, D-41. The job never writes `analysis.strategy_cooldowns` or `analysis.readiness_cache`.

**Lands with**: `Step 33`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. A one-line module docstring. Constants citing design § 10: `PARITY_DB_BUDGET_S = 30`,
   `PARITY_PAGE = 5000`, `PARITY_BUDGET_S = 300`, `PARITY_DETAIL_LIMIT = 100`,
   `PARITY_TOLERANCE = 1e-9`, `DRAIN_TIMEOUT_S = 10`.
2. Pure functions, each with a one-line docstring:
   - `classify_transition(row, cooldown, coverage) -> (bucket, reason)`: the states and buckets of
     design § 7 "Transitions" (`live_after`, `live_before`, `new_after`, `new_before`; aligned →
     `match` or `mismatch`; diverged → `carried` or `reconverged`; `not_comparable` with reason
     `stamp`, `inputs`, `membership` or `drain`; `new_only` = the blend strategy, a strategy that
     is not `live_enabled`, and a live-enabled candidate the live coverage rule does not cover);
   - `readiness_equal(new, legacy) -> bool`: the equality of design § 7;
   - `live_coverage(definition, symbol, *, held, in_snapshot, in_watchlist, blend_id) ->
     "covered" | "not_covered" | "undecidable"`.
3. `make_parity_handler(settings, *, portfolio, cfg, monotonic=time.monotonic, booted_at=None)`:
   - `parse_session_epoch`; switch off → `Succeeded()`;
   - a first `job.db(PARITY_DB_BUDGET_S)` reads `evaluation_parity` for S; a row → `Succeeded()`;
   - page reads of at most `PARITY_PAGE` rows, keyset on `(user_id, strategy_id, symbol)`:
     canonical rows for S joined to the strategy row (`active`, `live_enabled`, definition), the
     cooldown row with each stamp's session date computed in SQL as `((stamp + interval '6 hours')
     AT TIME ZONE 'America/New_York')::date`, the snapshot membership and `held`, and the
     `readiness_cache` rows of the same user, strategy, rule and `def_fingerprint` with the three
     comparability conditions of design § 7 evaluated in SQL (`computed_at ≥ symbol_bar.created_at`,
     equal `bar_epoch`, `computed_at − interval '400 days' ≤ first_bar_time`);
   - between blocks, one watchlist drain per owner through `drain_watchlist(portfolio,
     [*owner_metadata(owner), ("x-trace-id", trace)], timeout=DRAIN_TIMEOUT_S)`; a
     `UniverseReadError` marks that owner's undecided pairs `not_comparable{drain}`;
   - a stop at `PARITY_BUDGET_S` sets `truncated`;
   - the last block inserts the `evaluation_parity` row `ON CONFLICT DO NOTHING RETURNING
     session_date`. Only when a row came back: one INFO `evaluation parity report` with every
     count, at most `PARITY_DETAIL_LIMIT` WARN `evaluation parity mismatch` lines for transitions
     and as many for readiness, and the counters.
4. The report (the `report` jsonb and the INFO line) holds: the transition counts per bucket and
   reason, the readiness counts (compared, mismatching, `not_comparable` per reason), `booted_at`,
   `restarted_since_prev_report`, `truncated`, and the fixed statement of what the report can and
   cannot prove (design § 7 "What the report proves"). It has no opportunity section.

**Verification** (run with Step 33's gate; the unit commits once):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_job_handler_contract.py tests/test_pipeline_boot.py tests/test_config_read_classification.py -q
ruff check . && ruff format --check .
grep -n "metadata=\|owner_metadata" app/jobs/evaluation_parity.py   # the drain carries the owner and a trace id
grep -n "INSERT INTO analysis.strategy_cooldowns\|UPDATE analysis.strategy_cooldowns\|readiness_cache SET\|INSERT INTO analysis.readiness_cache" app/jobs/evaluation_parity.py   # no output (D-3)
cd ../.. && node scripts/check-config-wiring.mjs --final
```

---

### Step 35 — test: the projection read path

**Status**: `pending`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_projection_read_path.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- The descriptor-parity template: `class TestOpportunityRowParity` at `tests/test_analysis_servicer.py:6412-6460` (`_MAPPED`, `_INTENTIONALLY_UNSET`, `test_mapper_covers_every_proto_field` at `:6452`, `test_guard_has_teeth` at `:6457`).
- A servicer for the watchlist-readiness RPC: `_wl_svc(bindings, *, cache=None, coverage=None)` at `tests/test_watchlist_readiness.py:28`, `_req` at `:68`, `_by_pair` at `:75`; `ctx_with(headers)` at `tests/conftest.py:138`; `RecordingStub` at `:155`.
- Proto messages (`packages/proto/analysis/v1/analysis.proto`): `SymbolReadiness` (`:677`), `EvaluateReadinessResponse` (`:744`: `readiness`, `computed_at`), `ReadinessState` (`:752`: RESOLVED 1, PENDING 2, UNKNOWN 3), `WatchlistReadinessRow` (`:762`: `symbol`, `strategy_id`, `state`, `readiness`, `computed_at`), `GetWatchlistReadinessResponse` (`:777`).
- Fixtures: `evaluation_pg`, `seed_session`, `seed_strategy` (Step 15); `eval_strategy_row` (Step 19); `snapshot_watcher`.
- The legacy kick that the projection branch must not call: `_kick_readiness_refresh` (`app/handlers/servicer.py:4411`).
- `app/repositories/strategy_eval_results.py` and the branch: **Not found** — created by Step 36.
- C-13: result rows come from `seed_result` and markers from `seed_marker` (Step 15); the strategy rows from `eval_strategy_row`.

**Lands with**: `Step 36`

**TDD**: `red-green required`

**Covers**: `AC-15`, `AC-16`, `AC-17`, `AC-24`, `AC-25`, `AC-51`, `AC-52`, `AC-53`, `AC-54`, `AC-69`

**Instructions**:
Request time is pinned by replacing `app.handlers.servicer.datetime` with a subclass whose `now()`
returns the case's instant (`datetime` is imported by name at `servicer.py:25`); no case depends on
the wall clock or the database `now()`.
`tests/test_projection_read_path.py`. The repository cases and the RPC cases that read stored rows
carry `real_pg`; the servicer is built with `RecordingStub` marketdata, indicators and portfolio
doubles, a real `StrategiesRepository` and `StrategyEvalResultsRepository` over `evaluation_pg`, and
a `snapshot_watcher` config. In these cases "the run is not done" is the `seed_session` default and
"the run is done" is `eval_done_age_s=60`.
- `@AC-15`: `read_source` `legacy`, the projection holds rows for `u1` → `ListOpportunities`,
  `EvaluateReadiness` and `GetWatchlistReadiness` issue the calls they issue today and the result
  repository is never called (a spy on its two methods) (RED for the branch cases below);
- `@AC-16`: `read_source` `projection` → `ListOpportunities` calls neither `_read_source` nor the
  result repository, and its handler source does not name `projection.read_source`;
- `@AC-24`: a row for `(u1, S1, AAPL, 2026-11-27)` whose entry trace has 2 of 3 conditions met →
  `EvaluateReadiness` reports 2 of 3; the marketdata and indicators stubs have no call, no job row
  exists and `_kick_readiness_refresh` is not called; with `rule = EXIT` the exit trace is served;
- `@AC-17`: no row for `(u9, S1, AAPL)` and a request at 2026-11-28T15:00:00Z → `AAPL` has an empty
  readiness and `computed_at` is 2026-11-28T15:00:00Z; no call, no job, no kick;
- `computed_at` of `EvaluateReadiness` is the minimum over the served rows; a `formula_unreadable`
  row serves the stored marker; any other failure row serves the empty readiness at request time;
  a strategy the caller does not own is `PERMISSION_DENIED` in both sources;
- `@AC-25`: the snapshot for 2026-11-27 lists `AAPL` and `MSFT` for `u1`, the run is not done, a
  row exists for `AAPL` and none for `MSFT`, which has no complete marker → the `AAPL` row is
  `RESOLVED` with the stored readiness and the `MSFT` row is `PENDING`; the only outbound call is
  the `GetWatchlist` read; no job, no kick;
- `@AC-53`: no row for `MSFT` and its marker is complete → `UNKNOWN`; no row and the run is done →
  `UNKNOWN`;
- `@AC-69`: the caller's newest snapshotted session is 8 days old → `UNKNOWN`; an inactive strategy
  → `UNKNOWN`; a symbol in neither the caller's nor the system's universe rows → `UNKNOWN`;
  the 7-day boundary uses the New York date of the request time: S* = 2026-11-20 with the request
  at 2026-11-28T03:00:00Z (New York date 2026-11-27) → `PENDING`; the same S* at
  2026-11-28T06:00:00Z (New York date 2026-11-28) → `UNKNOWN`; a symbol listed only under
  `benchmark` for S* → `UNKNOWN`; a symbol listed for S* with no `symbol_bar` row and the run not
  done → `PENDING`, and the same once the run is done → `UNKNOWN`;
- `@AC-54`: the newest row has failure `deferred` → `UNKNOWN` with the row's `computed_at`; the
  same for `data_unavailable` and `evaluation_failed`; `formula_unreadable` → `RESOLVED` with the
  marker;
- `@AC-51`: a row computed at 2026-11-27T22:00:00Z and the strategy edited afterwards → `RESOLVED`
  with `computed_at` 2026-11-27T22:00:00Z;
- `@AC-52`: a current-definition row for 2026-11-25 and an old-definition row for 2026-11-27 →
  the 2026-11-27 readiness is served; two rows for one bar → the current definition's row wins;
- a binding to a strategy the caller does not own → `UNKNOWN` at request time (as legacy,
  `servicer.py:4348-4357`); the pairs, their order, the page token and the default page size are
  those of the legacy source;
- the can-arrive check issues one query, and only when some pair has no row;
- `TestReadinessProjectionParity` and `TestWatchlistReadinessProjectionParity`, on the
  `TestOpportunityRowParity` template: the set of fields the projection branch populates, plus an
  explicit unset set, equals `DESCRIPTOR.fields_by_name` of `SymbolReadiness` and
  `EvaluateReadinessResponse`, and of `WatchlistReadinessRow` and `GetWatchlistReadinessResponse`;
  each has a `test_guard_has_teeth`; and for a stored success row every mapped field of the
  response is populated;
- behavioural parity: for identical bars and inputs, the `SymbolReadiness` served from a row
  written by `evaluate_strategy` (Step 20) equals the one the legacy source returns for the same
  strategy and symbol.

**Verification** (the gate of the Steps 35+36 unit):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_projection_read_path.py tests/test_watchlist_readiness.py tests/test_readiness.py tests/test_readiness_cache.py tests/test_unreadable_formula.py tests/test_analysis_servicer.py -q
uv run --extra dev pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
grep -n "from tests.conftest" tests/test_projection_read_path.py   # C-13: fixtures imported
```

---

### Step 36 — service: `StrategyEvalResultsRepository` and the projection branch

**Status**: `pending`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/repositories/strategy_eval_results.py` — create
- `services/xstockstrat-analysis/app/handlers/servicer.py` — modify

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `app/repositories/strategy_eval_results.py`: **Not found** — created by this step. The repository shape to follow: `class ReadinessCacheRepository` with `__init__(self, db_pool)` and `read_many` on `self._db.fetch` (`app/repositories/readiness_cache.py:21-40`).
- Repositories are constructed in the servicer's `__init__` as `… = ReadinessCacheRepository(db_pool) if db_pool else None` (`app/handlers/servicer.py:628`).
- `EvaluateReadiness` at `:4103`: the owner check at `:4122-4129`, the definition and the rule at `:4130-4133`, the legacy body from `:4135`, `computed_at = min(served)` at `:4263-4267`.
- `GetWatchlistReadiness` at `:4271`: the `GetWatchlist` read at `:4291-4298`, the pairs, token and page size at `:4302-4314`, the legacy body from `:4318` (the coverage probe), the missing-strategy row at `:4346-4357`, the entry-rule cache read at `:4360`, the kick at `:4394-4395`, the response assembly at `:4397-4409`.
- `_read_source` (Step 7); `_symbol_readiness_from_json(readiness_json, symbol)` at `:6940-6946`; `_definition_fingerprint` at `:7715`; `ListOpportunities` at `:4804` (not edited).
- `can_arrive` does not reuse `UNIVERSE_SQL`: condition 3 of design § 6 reads the `data_stage_universe` rows of the caller and of `system` only, so a symbol with no bar record stays PENDING until the run is done; the tables of Steps 8 and 368 Step 13.
- No outbound call is added: the projection branch makes none, and the `GetWatchlist` read that precedes it is the existing one with its existing metadata (D-36).
- Design § 6 (the read statement, the two tables of cases and the four can-arrive conditions, verbatim); D-1, D-23, D-28, D-30.

**Lands with**: `Step 35`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `strategy_eval_results.py`: `class StrategyEvalResultsRepository(db_pool)` with
   - `latest(user_id, strategy_id, symbols, def_fp) -> dict[str, dict]`: the `DISTINCT ON (symbol)`
     statement of design § 6, by symbol; an empty symbol list returns `{}` without a query; it
     decodes `entry_readiness` and `exit_readiness` from `str` to `dict` as
     `readiness_cache._to_dict` does (`app/repositories/readiness_cache.py:10-18`);
   - `can_arrive(user_id, symbols, *, now) -> set[str]` (`now` is the request's
     `datetime.now(UTC)`; its New York date is computed in Python and passed as a parameter, so the
     read does not depend on the database clock): one statement implementing conditions 2 to 4 of
     design § 6 (the caller's newest snapshotted session S* no older than that New York date − 7; the symbol in
     the caller's or the system's universe rows for S*; the evaluation run for S* absent or not
     done and the marker absent or not complete). Condition 1 (the strategy row is `active`) is
     checked by the caller, which already holds the row.
2. `servicer.py`, `__init__`: `self._eval_results_repo = StrategyEvalResultsRepository(db_pool) if
   db_pool else None`, after `:628`.
3. `EvaluateReadiness`: after `rule` is computed (`:4133`), `if self._read_source() ==
   "projection" and self._eval_results_repo is not None:` return the projection response, built
   from `latest(…)` by the rules of design § 6: a success row → `_symbol_readiness_from_json` of the
   requested rule's trace, served at `row.computed_at`; `formula_unreadable` → the stored marker,
   served at `row.computed_at`; any other failure or no row → the empty readiness, served at the
   request time; `computed_at = min(served)`. The existing body below is unchanged.
   The branch takes its own `now = datetime.now(UTC)` as its first statement, because the legacy
   `now` (`:4150`) is assigned after the insertion point.
4. `GetWatchlistReadiness`: after `now = datetime.now(UTC)` (`:4316`) and before the coverage probe, using that `now`,
   the same test; the projection response classifies each page pair by the table of design § 6
   (entry rule), calls `can_arrive` once and only when some pair has no row, and assembles the
   rows as `:4397-4409` does. The existing body below is unchanged.
5. `_read_source` is called once per request in each of the two methods and nowhere else.
   `ListOpportunities` is not edited.
6. The branch issues no outbound call, enqueues nothing, calls no `_kick_*` method and writes
   nothing.

**Verification** (run with Step 35's gate; the unit commits once):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_watchlist_readiness.py tests/test_readiness.py tests/test_per_symbol_isolation.py tests/test_owner_header_guard.py -q
ruff check . && ruff format --check .
grep -c "_read_source()" app/handlers/servicer.py   # 2 call sites (the definition `def _read_source(self)` does not match)
```

---

### Step 37 — test: boot wiring, the end-to-end run and the unchanged live path

**Status**: `pending`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_evaluation_end_to_end.py` — create
- `services/xstockstrat-analysis/tests/test_evaluation_imports.py` — create
- `services/xstockstrat-analysis/tests/test_owner_header_guard.py` — modify
- `services/xstockstrat-analysis/tests/test_pipeline_boot.py` — modify

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `build_registry(settings)` at `app/jobs/__init__.py:7-11`; feature 368 Step 39 makes it `build_registry(settings, *, marketdata=None, portfolio=None, ingest=None)` and wires `ensures=(data_stage_ensure.tick,)` in `app/main.py`: **Not found** on this tree.
- `tests/test_supervision.py:143-149` pins the number of `spawn(` calls in `app/main.py`; `tests/test_pipeline_boot.py:50-58` lists the job-graph files that must not mention the durable scheduler.
- A worker over a real database for an end-to-end test: `_worker(vt, repo, settings, handler, *, pool=None, registry=None, today=DAY)` at `tests/test_job_graph_worker.py:87`; `tests/test_job_graph_worker_real_pg.py`.
- `real_live_loop(ingest, indicators, rows, *, config_watcher, marketdata_stub)` at `tests/conftest.py:96`.
- The header guard: `_assert_owner_headers` at `tests/test_owner_header_guard.py:89-100`, `_assert_indicators_headers` at `:102-112`, `_SYSTEM_GRANTS` at `:35`.
- Fixtures of Steps 15, 17 and 19; `StageJob` (368 Step 18).
- C-13: no new shared literal.

**Lands with**: `Step 38`

**TDD**: `red-green required`

**Covers**: `AC-1` (the job rows), `AC-21` (end to end), `AC-22` (end to end)

**Instructions**:
1. `tests/test_evaluation_end_to_end.py` (`real_pg`), a real `PipelineJobsRepository`, a worker
   built with `build_registry(settings, marketdata=…, portfolio=…, ingest=…, indicators=…, cfg=…)`
   and an `EvaluationEnsure`:
   - `build_registry` with the stubs registers the seven kinds with `evaluation.run` → shard →
     symbol as child kinds; without `indicators` or `cfg` it registers none of them and the 368
     kinds are unaffected (RED: the keywords do not exist);
   - `@AC-1`: a seeded done data-stage session with `AAPL` and `MSFT` (`eval_pass=None`, so the
     ensure creates the run row) → after the ensure tick and
     the drained run, exactly 1 `evaluation.symbol` job row exists per symbol with epoch
     `2026-11-27#1` and run id `evaluation:2026-11-27#1`, and every job is `succeeded`;
   - the whole path: the run is marked done, the closing job sets `closed_at`, the dispatcher
     suppresses every outbox row, retention runs and one `evaluation_parity` row exists;
   - `@AC-22`: with 12 transitions in the run, the notify and ledger stubs passed to the servicer
     and the live loop record 0 calls caused by the new path; no handler factory receives a notify
     or ledger stub (`inspect.signature` of the seven factories);
   - `@AC-21`: `pipeline.evaluation_enabled` false, seeded with `eval_pass=None` → after the data
     stage is done and several
     ticks, no `evaluation.*` job row, no run row, no result row, no outbox row and no parity row
     exists for 2026-11-27;
   - agreement with the live loop on final bars: `real_live_loop` and the symbol job, given the
     same bars, the same live-enabled strategy and no prior state, reach the same in-position
     state and the same last-bar transition.
2. `tests/test_evaluation_imports.py`: the names the job modules import across module seams exist
   and are callable: from `app.handlers.servicer` `_definition_fingerprint`, `_formula_digest`,
   `_evidence_fingerprint`, `_fetch_historical_fundamentals_paged`, `_row_to_strategy_definition`,
   `default_cooldown_days`, `blend_strategy_id`; from `app.engine.live_loop` `_apply_transition`,
   `_replay_state`, `strategy_symbols`; from `app.services.evaluator` `_is_transient_formula_error`,
   `FormulaExecutionError`, `UNREADABLE_FORMULA_CODES`, `trace_rule` (design § 3 "Private helpers imported", plus `_row_to_strategy_definition`,
   `default_cooldown_days`, `blend_strategy_id` and `strategy_symbols`, which Steps 20, 22 and 34
   import).
3. `tests/test_owner_header_guard.py`: two cases that run the symbol job and the parity job with
   recording stubs. Every indicators call and every portfolio call carries exactly one `x-user-id`
   equal to a real owner and no `x-internal-caller`; every marketdata call of the symbol job
   carries `x-user-id` `system` and exactly one `x-internal-caller` from `_SYSTEM_GRANTS`; no call
   is issued for a strategy owned by `system` or by an empty owner.
4. `tests/test_pipeline_boot.py`: `app/main.py` passes two entries to `ensures=` and constructs
   `EvaluationEnsure` with the shared repository; the files of `app/jobs/` and
   `app/engine/evaluation_ensure.py` do not mention the durable scheduler.

**Verification** (the gate of the Steps 37+38 unit):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_evaluation_end_to_end.py tests/test_evaluation_imports.py tests/test_owner_header_guard.py tests/test_pipeline_boot.py tests/test_supervision.py tests/test_job_handler_contract.py tests/test_retention_prune_job.py -q
uv run --extra dev pytest --cov=app --cov-fail-under=40
ruff check . && ruff format --check .
cd ../.. && node scripts/check-config-wiring.mjs --final && python3 scripts/check-context-map.py
```

---

### Step 38 — service: registry and startup wiring

**Status**: `pending`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/jobs/__init__.py` — modify
- `services/xstockstrat-analysis/app/main.py` — modify

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `def build_registry(settings) -> HandlerRegistry` at `app/jobs/__init__.py:7-11`, called by `app/main.py:253`. After 368 Step 39: three stub keywords, the four data-stage kinds registered when all three are given, `registry.validate()` last; `app/main.py` builds `pipeline_repo`, `DataStageEnsure` and `JobGraphWorker(pipeline_repo, db_pool, pipeline_settings, registry, ensures=(data_stage_ensure.tick,))`.
- `HandlerRegistry.register(kind, handler, *, child_kinds=())` (`app/engine/job_graph.py:128-130`); `validate()` raises on an unregistered child kind (`:141-160`).
- The pipeline block of `app/main.py:243-259`; `cfg_watcher = ConfigWatcher(endpoint=CONFIG_ENDPOINT, namespace="analysis")` at `:62`; the stubs `servicer._marketdata`, `servicer._indicators`, `servicer._portfolio`, `servicer._ingest` (`app/handlers/servicer.py:565-580`), as passed to the live loop at `app/main.py:162-172`.
- `tests/test_supervision.py:149` pins the `spawn(` count; this step adds none.
- No new environment variable and no new port: `MARKETDATA_ENDPOINT`, `INDICATORS_ENDPOINT` and `PORTFOLIO_ENDPOINT` are already read (`app/main.py:31-36`); `docker-compose.yml`, `.do/app.dev.yaml` and `.do/app.yaml` need no change (design § 18).
- No new pool (F-06): the ensure and the read-path repository receive the existing `db_pool`.

**Lands with**: `Step 37`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `app/jobs/__init__.py`: `build_registry(settings, *, marketdata=None, portfolio=None,
   ingest=None, indicators=None, cfg=None)`. When `marketdata`, `portfolio`, `indicators` and `cfg`
   are all given, register: `RUN_KIND` with `child_kinds=(SHARD_KIND,)`, `SHARD_KIND` with
   `child_kinds=(SYMBOL_KIND,)`, `SYMBOL_KIND` (`make_symbol_handler(settings,
   marketdata=marketdata, indicators=indicators, cfg=cfg)`), `CLOSE_KIND`, `DISPATCH_KIND`,
   `RETENTION_KIND` and `PARITY_KIND` (`make_parity_handler(settings, portfolio=portfolio,
   cfg=cfg)`). With one of them missing, register none of the seven. The data-stage registration
   and `registry.validate()` (last) are unchanged. The two modules export kinds named `SHARD_KIND`
   and `SYMBOL_KIND`; import the evaluation module as a module (`from app.jobs import evaluation`)
   so neither name shadows the other.
2. `app/main.py`, inside the existing pipeline block:
   - `build_registry(pipeline_settings, marketdata=servicer._marketdata,
     portfolio=servicer._portfolio, ingest=servicer._ingest, indicators=servicer._indicators,
     cfg=cfg_watcher)`;
   - `evaluation_ensure = EvaluationEnsure(pipeline_repo, EvaluationRuns(db_pool, pipeline_repo),
     pipeline_settings)`;
   - `ensures=(data_stage_ensure.tick, evaluation_ensure.tick)`, the evaluation entry present only
     when the evaluation kinds were registered (`evaluation.RUN_KIND in registry.kinds()`).
   Add no `spawn(` call, no pool, no channel and no environment variable.

**Verification** (run with Step 37's gate; the unit commits once):
```bash
cd services/xstockstrat-analysis
uv run --extra dev pytest tests/test_pipeline_boot.py tests/test_supervision.py tests/test_retention_prune_job.py tests/test_job_handler_contract.py -q
ruff check . && ruff format --check .
grep -c "spawn(" app/main.py   # unchanged from before this step
grep -n "EvaluationEnsure\|ensures=" app/main.py
grep -n "evaluation" ../../docker-compose.yml ../../.do/app.dev.yaml ../../.do/app.yaml   # no output: no env var, no port
```

---

### Step 39 — docs: the evaluation page, the service docs and the program plan

**Status**: `pending`
**Service**: `docs/`, `services/xstockstrat-analysis/` and `services/xstockstrat-marketdata/` (documentation only)
**Files**:
- `services/xstockstrat-analysis/docs/evaluation.md` — create
- `services/xstockstrat-analysis/docs/pipeline-jobs.md` — modify (§ What to watch)
- `services/xstockstrat-analysis/CLAUDE.md` — modify
- `services/xstockstrat-marketdata/CLAUDE.md` — modify
- `docs/roadmap/program-job-graph-analysis-pipeline.md` — modify (lines 55-57 and 83 only)

**Reviewers**: none

**Codebase Evidence**:
- `services/xstockstrat-analysis/CLAUDE.md:106-114` (`### Pipeline job graph (feature 367)`, ending "Detail → this service's `docs/` folder (**`pipeline-jobs.md`**)"); § Observability at `:345-352`, the pipeline bullet at `:350`. Feature 368 Step 40 adds its own section and `docs/data-stage.md`.
- `services/xstockstrat-analysis/docs/pipeline-jobs.md`: `## What to watch` at `:85`, `## Manual recovery` at `:40`, `## Accepted risks` at `:114`.
- `services/xstockstrat-marketdata/CLAUDE.md:120` (the `GetLatestQuote`/`GetBars` cache and live-fallback paragraph), `:70-71` (classification reads and the refresh universe).
- `docs/roadmap/program-job-graph-analysis-pipeline.md:55-57`: "**The evaluation job is per (user, symbol, bar).** … about 1,000 jobs per user per bar"; the design's grain is one job per symbol and bar (D-16). `:83`: "Opportunity and readiness reads become pure reads of the projection"; the design moves the two readiness RPCs only, behind a switch that stays on `legacy` (D-1). P-03 requires both be corrected.
- `scripts/check-context-map.py` validates doc cross-references in `CLAUDE.md` files and passes on the current tree; `node scripts/check-config-wiring.mjs --doc-check` scans every `services/*/CLAUDE.md` and passes on the current tree.
- The config rows and the config-governance entry landed in Step 6.
- No alert or dashboard is provisioned, so `packages/otel/produced-signals.tsv` gains no row.

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. `services/xstockstrat-analysis/docs/evaluation.md` (new), from design.md, in present tense:
   - what runs and when (the run, its passes, the seven kinds, the keys and run ids, the lanes);
   - the evaluation universe and who is evaluated; what gets no row;
   - the result row, the key, the canonical row, the position state and the failure kinds;
   - the outbox and the dispatcher (always suppressed in this feature);
   - the two keys, the kill switch's effect mid-run, and the four documented differences under
     `projection`;
   - the read rules (RESOLVED, PENDING, UNKNOWN) for the two readiness RPCs;
   - the parity report: where it is written, each count, what it can and cannot prove, the named
     causes of differences, the reach of the readiness comparison;
   - every INFO and WARN line of design § 11 with its meaning and the operator's action;
   - retention and growth; the fixed invariants of design § 10 as a table;
   - **the sandbox measurement gate** (O-1): the procedure, the two metrics, the sample size and
     where the result is recorded (one `context.md` line per host, starting `sandbox measurement —
     DigitalOcean` and `sandbox measurement — homelab`); what to watch during the first shadow sessions
     (`analysis.evaluation.formula_call.duration`, `indicators.sandbox.queue_wait`, `deferred`
     rows with reason `budget`, the drain histogram);
   - the rollback order (design § 9);
   - the accepted risks (design.md § Open Risks) and the seam for program features 4 and 5
     (design § 16).
2. `pipeline-jobs.md` § What to watch: one paragraph naming the dead-tuple gauge and the
   evaluation kinds, pointing to `evaluation.md`.
3. `services/xstockstrat-analysis/CLAUDE.md`: a short `### Strategy evaluation (feature 369)`
   section after the pipeline sections (what it is, that it is a shadow path, the two keys, "Detail
   → `docs/evaluation.md`"), and one Observability bullet listing the nine instruments and the
   load-bearing log lines.
4. `services/xstockstrat-marketdata/CLAUDE.md`: one sentence at the `GetBars` paragraph and one at
   the classification rows: a request with `stored_only` serves stored data only, marks nothing
   warm, makes no vendor request and records no classification demand; unset, behaviour is
   unchanged.
5. `docs/roadmap/program-job-graph-analysis-pipeline.md`: at `:55-57` state the grain as built
   (one job per symbol and closed bar, evaluating every snapshotted user's active strategies); at
   `:83` state that the two readiness RPCs gain a projection source behind a switch that stays on
   `legacy`, and that `ListOpportunities` moves in feature 4. Change nothing else in the file.

**Verification**:
```bash
python3 scripts/check-context-map.py
node scripts/check-config-wiring.mjs --doc-check
python3 scripts/check-otel-produced-signals.py
grep -n "evaluation.md" services/xstockstrat-analysis/CLAUDE.md services/xstockstrat-analysis/docs/pipeline-jobs.md
grep -n "stored_only" services/xstockstrat-marketdata/CLAUDE.md
grep -n "per symbol" docs/roadmap/program-job-graph-analysis-pipeline.md
```

**Launch gate (O-1), run before the integration PR merges; not part of this step's gate:**
`grep -c "sandbox measurement — DigitalOcean\|sandbox measurement — homelab" docs/roadmap/features/369-strategy-eval-projection/context.md`
must print 2.

---

## Deviation Log

_Populated by /sdd-execute as implementation proceeds._

### DEV-1 — Steps 5+6+7: CLAUDE.md row points at `evaluation.md` by name, not by path
- **Spec said**: Step 6 item (docs rows) — the `projection.read_source` row ends "detail → `docs/evaluation.md`".
- **Actual**: the row reads "Detail → this service's `docs/` folder (**`evaluation.md`**, written in Step 39)".
- **Reason**: `scripts/check-context-map.py` fails on a path reference to a file that does not exist yet; `docs/evaluation.md` is created by Step 39.
- **Disposition**: wording-only; Step 39 creates the file, after which the reference resolves either way.

### DEV-2 — Steps 5+6+7: unit paused on a pre-existing feature-368 flake
- **Spec said**: the unit's gate includes the full analysis suite.
- **Actual**: `tests/test_data_stage_ensure.py::test_a_pending_pass_advances_only_after_the_spacing` (feature 368) failed about 3 runs in 4 on the base tree (fractional `VirtualTime` start). The unit was stashed, not committed red.
- **Reason**: operator chose a separate bug fix: feature 373 `fix-analysis-virtual-time` (#1650, squash-merged as `a2d478d4`), merged into this branch at `04a4cac6`.
- **Disposition**: resolved; the full suite now passes twice in a row (2431 passed each, 92.85%).


### DEV-3 — Step 21: the Step 15 `seed_result` fixture made `computed_at` overridable
- **Spec said**: Step 15 — "`seed_result` … Any column is overridable"; Step 21's **Files** lists only the new test file.
- **Actual**: `tests/conftest.py` `seed_result` hardcoded `computed_at = now()`; Step 21's "two rows for one bar, the earlier `computed_at` is the prior state" case needs it set. `computed_at` now defaults to `now()` and is overridable.
- **Reason**: a defect in this feature's own Step 15 fixture, found by the first consumer that needs the column.
- **Disposition**: fixed in the Steps 21+22 commit (one function in `tests/conftest.py`); no other fixture changed.

### DEV-4 — Step 32: a compare-and-set that matches no row is re-read on the next tick
- **Spec said**: Step 32 item 3 — "a compare-and-set that matches no row re-reads the run row and continues from it".
- **Actual**: an unmatched `mark_done`/`advance` returns from the tick; the next tick's `window()` read (at most `ENSURE_PERIOD_S` later) is the re-read, and the tick continues from that row.
- **Reason**: the listed `EvaluationRuns` API has no single-row read; adding one only to continue within the same tick adds a statement for a case that loses at most one period (the other instance has already done the work the row reflects).
- **Disposition**: behaviour-equivalent within one tick period; the CAS tests and the second-instance cases (`@AC-20`, open run) cover it.
