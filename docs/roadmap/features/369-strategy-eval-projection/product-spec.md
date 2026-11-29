# Product Spec: strategy-eval-projection

**Created**: 2026-11-28

---

## Problem Statement

Strategy evaluation in analysis is a timer loop whose position state lives in memory and is rebuilt
by replay after each restart, whose alerts and ledger events are best-effort calls with no
idempotency key, and whose opportunity and readiness reads trigger computation (program root causes
1, 2, 5 and 6, `docs/roadmap/program-job-graph-analysis-pipeline.md`). The operator needs evaluation
to be a durable per-item job whose results are stored once and read many times, and needs proof
that it agrees with the live loop before anything switches to it.

## User Story

As the platform operator, I want strategy evaluation to run as jobs that write a durable result
projection and an outbox of transitions, in shadow beside the live loop with a parity report, so
that I can switch alerts and reads to the new path (program feature 4) with evidence.

## Functional Requirements

_Amended at `/sdd-design` (2026-11-29). design.md gives the mechanism for each requirement._

FR-1. **One evaluation job per symbol and closed bar.** After feature 368 (`symbol-data-stage`)
marks session S done, one evaluation run for S runs, with up to 3 passes. Pass 1 has one job per
symbol of the evaluation universe: a symbol with a bar record for S that at least one snapshotted
user (or the system scope) lists. Passes 2 and 3 have a job only for symbols without a complete
marker. Jobs are keyed by symbol and `S#p`, with run id `evaluation:S#p`. A job runs in the `held`
lane when any snapshotted user holds the symbol, and in the `watchlist` lane otherwise. A
system-scope symbol is evaluated for every snapshotted owner. A symbol with no bar record, a
session whose data-stage run is not done, and a user who was not snapshotted get no evaluation.

FR-2. **All active strategies, isolated.** A job evaluates the symbol against every strategy of
each snapshotted user that is active when the job runs, not only live-enabled or watchlist-bound
ones, each under its owner's identity. One strategy's failure never loses or alters another
strategy's or another user's result. A failed strategy's row records the failure kind:
`formula_unreadable`, `evaluation_failed`, `data_unavailable` or `deferred`. An outage defers the
strategy to the next pass; a non-transient error fails it. `deferred` rows carry a reason: `rpc` or
`budget` after the last pass, `unrun` from the closing job (FR-13). A strategy created after the
run is done gets no row for that session.

FR-3. **Result rows keyed by fingerprint.** A result row is keyed by user, strategy, symbol, bar
date and the feature 327 evidence fingerprint (strategy definition plus referenced formula
content). The definition fingerprint is stored as a column. The row holds the decision for that bar
(entry, exit or neither), the position state after the bar and both readiness traces (entry rule
and exit rule). In this feature at most one row is written per user, strategy, symbol and bar; the
first committed row is the canonical one. Re-running a job writes no second row and changes no
stored row.

FR-4. **Durable position state.** Whether a strategy is in position on a symbol, and its entry and
exit cooldown anchors, are folded from the canonical row of the latest earlier successful bar, or
replayed over the fetched bars when there is none to continue from. After a restart the next
evaluation continues from the stored state. The shadow path never reads or writes the live loop's
state (`analysis.strategy_cooldowns`).

FR-5. **No look-ahead, stored data only.** A job for bar date D uses only bars and benchmark bars
dated D or earlier, filings filed before D and the sector as of D, whenever it runs. It makes no
current-snapshot call. Its marketdata reads carry `stored_only`: they serve stored data, do not
mark the symbol warm, make no vendor request and record no classification demand. A benchmark whose
stored bars do not reach D is treated as an outage for the strategies that use it.

FR-6. **Transitions go to an outbox, exactly once.** When a result is an entry or exit transition,
an outbox row is committed in the same transaction as the result row, under the key user, strategy,
symbol, bar date and transition kind. The writer allows at most one transition per user, strategy,
symbol and bar. A retried or re-run job creates no second outbox row.

FR-7. **Dry-run dispatcher.** A dispatcher drains the outbox and marks each row `suppressed`
without calling notify or the ledger (operator decision, 2026-11-28). It has no delivery switch in
this feature: no alert and no ledger event can be produced by the new path. Program feature 4 adds
the switch together with the delivering code.

FR-8. **Projection read path behind a switch.** `analysis.projection.read_source` selects the
source of `EvaluateReadiness` and `GetWatchlistReadiness` and defaults to `legacy`. With `legacy`
both responses are produced by the existing code path, unchanged. With `projection` they answer
from stored rows as pure reads: no job is enqueued, nothing is kicked, nothing is computed and no
marketdata or indicators call is made. A pair with no row is PENDING only while a row can still
arrive (active strategy, a snapshot no older than 7 days that lists the symbol, a run not done and
a symbol not complete); otherwise it is UNKNOWN. `ListOpportunities` never reads the key and stays
on the legacy path until program feature 4. The differences from legacy under `projection` are
documented in the key's description: point-in-time fundamentals and sector inputs, a formula the
owner may not read, intraday reads, and a strategy edited after its bar (served its last evaluated
row).

FR-9. **Parity report in the logs.** After a session's evaluation run is closed, a parity job
compares the new path with the live path for that bar and writes one report to the service logs,
telemetry and one small table row per session (operator decision, 2026-11-28). Transitions are
compared only for pairs both paths cover and whose position state agreed before the bar; pairs that
already differed are counted as carried or reconverged, and pairs only one path covers or that
cannot be compared are counted separately with a reason. Readiness is compared only against legacy
rows computed on the same bars. Each mismatch is logged with user, strategy, symbol, bar date and
both values, up to 100 lines per kind, with the total always reported. The report has no
opportunity section. It states what it can and cannot prove (design.md §7).

FR-10. **Shadow measurements.** The feature exports the measurements feature 367 deferred to this
shadow run: time from the first bar record of a session to its last evaluation job finishing, ready
depth and oldest-ready age per lane during the close-of-day burst, attempts per second, the
dead-tuple ratio of the job table, and the duration of each formula call. The sandbox start-up time
is measured on both hosting environments before the feature is enabled there.

FR-11. **Kill switch, no behavior change.** With `analysis.pipeline.evaluation_enabled` false, no
evaluation run, job, result row, outbox row, closing row or parity report is created. This feature
removes no existing loop, sends no alert, appends no ledger event and, with the read switch on
`legacy`, changes no RPC response.

FR-12. **Retention.** Result rows older than 7 days are pruned by a job on the graph, except, for
each user, strategy and symbol: the latest bar, the latest successful bar and every transition.
Suppressed outbox rows are pruned 7 days after they were drained, and completion markers after 30
days. Formula results are not stored for reuse across users (operator decision D-5).

FR-13. **Retry passes and run completion.** A run has up to 3 passes at least 30 minutes apart; a
pass covers only the symbols not yet complete. A symbol job that starts more than 60 minutes after
its pass began makes no call. A run is marked done exactly once, when nothing is pending or pass 3
has finished. A closing job then writes a `deferred` row with reason `unrun` for every active
strategy and symbol of the session that still has no row, in up to 3 rounds. The parity job runs
only after closing. Evaluation creates and advances no pass while a data-stage run is in progress.
A session whose data-stage run finished more than 7 days ago is logged and not evaluated.

## Out of Scope

- Delivering alerts or ledger events from the new path, seeding state on the first bar without
  alerting, and flipping the read switch (program feature 4, `pipeline-cutover`).
- Retiring the live loop, the opportunity refresh, the read kicks, the readiness materializer and
  their caps and keys (program feature 4).
- Re-evaluating on a strategy, formula, watchlist, position or signal change (program feature 5).
  A changed definition is picked up at the next bar under its new fingerprint.
- Strategies reading fundamentals directly (program feature 6) and presentational watchlist
  bindings (program feature 7).
- Universe-relative ranking (operator decision D-10). The run id and the run-level wait stay
  available to it.
- A shared built-in indicator store (program feature 9).
- A UI page or agent tool for the parity report (see Consumer Surface).
- Raising the analysis instance count (program feature 8).

## Affected Services

Exact service names from CLAUDE.md Service Registry:

- `xstockstrat-analysis` — owns the evaluation job kinds, the result projection, the outbox, the
  dispatcher, the projection read path and the parity step.
- `xstockstrat-config` — seeds the new `analysis` config keys.
- `xstockstrat-marketdata` — honors the new `stored_only` flag on `GetBars` and `GetSectorAsOf`
  (FR-5).

`xstockstrat-indicators` is called through its existing RPCs with no change.

## Consumer Surface(s)

_Constitution **C-14**._

- [ ] **UI**
- [ ] **Agent**
- [x] **None** — shadow feature. The parity report is read by the operator in the service logs and
  telemetry (FR-9; operator decision 2026-11-28, confirmed: logs first, a user-scoped agent MCP
  tool only if the design shows logs cannot carry the report, in which case the operator is asked;
  the design shows logs, telemetry and one table row per session carry it). The readiness RPCs keep
  their legacy source by default (FR-8); flipping the switch, and moving `ListOpportunities`, belong
  to the named follow-up `pipeline-cutover` (program feature 4).

## Proto Contract Changes

- [x] Additive changes only, in `packages/proto/marketdata/v1/marketdata.proto` (no breaking
  change; `buf breaking` passes):
  - `GetBarsRequest.stored_only = 6` (bool);
  - `GetSectorAsOfRequest.stored_only = 3` (bool).

  With the flag unset both RPCs behave as today. The projection read path answers the existing
  analysis RPCs and messages.

## Config Key Changes

Both keys are in namespace `analysis`, written below in their display FQN, stored
namespace-relative (`pipeline.evaluation_enabled`, `projection.read_source`) and read fresh at
each use through the service's `WatchConfig` watcher (PLAT-6).

- Reader of `pipeline.evaluation_enabled`: a new accessor (name fixed at `/sdd-spec`) on
  `services/xstockstrat-analysis/app/engine/job_graph.py:JobGraphSettings`, read as
  `get_bool("pipeline.evaluation_enabled", default=True)` like the existing `worker_enabled`, so a
  missing row reads `true` (feature-100 trap).
- Readers of `projection.read_source`: the servicer methods `EvaluateReadiness` and
  `GetWatchlistReadiness` in `services/xstockstrat-analysis/app/handlers/servicer.py`, through one
  shared accessor `_read_source()` in that file; a missing or unrecognised value reads `legacy`.
  `ListOpportunities` does not read it.

Seed migration:
`services/xstockstrat-config/migrations/063_analysis_evaluation_keys` (an up and down pair; `061` is the latest on
`main-dev` today and `062` is planned by feature 368; re-check at `/sdd-spec` and `/sdd-execute`).

- `analysis.pipeline.evaluation_enabled` — bool, code default `true`. Kill switch for evaluation jobs, the outbox and the parity step (FR-11).
- `analysis.projection.read_source` — string, `legacy` | `projection`, code default `legacy`. Source for the two readiness RPCs (FR-8); its description lists the documented differences.

The parity detail bound (100), the retention windows (7 and 30 days), the pass count, spacing and
budget, and the other constants of design.md §10 are fixed invariants signed by the operator, not
keys.

## Database Changes

Five new tables in the `analysis` schema: `evaluation_runs`, `evaluation_symbols`,
`strategy_eval_results` (including position state), `strategy_eval_outbox` and `evaluation_parity`
(DDL in design.md §9). One up and down migration pair, `033` in
`services/xstockstrat-analysis/migrations/` (`031` is the latest today and `032` is planned by
feature 368; re-check at `/sdd-spec`).

## Feature Workflow Notes

Branch to create: `feature/strategy-eval-projection` (branch from `main-dev`, after feature 368 is
on `main-dev`)
Approval gates required (per docs/runbooks/feature-workflow.md):

- [x] 1 service owner approval (non-breaking proto or config change)
- [ ] 2 service owners + platform lead (breaking proto change)
- [x] DBA review + service owner (schema migration)

## Design Constraints

Inputs the design must satisfy. Each states what `/sdd-design` has to show.

- **Depends on feature 368.** The bar record, the universe snapshot and the coverage record are
  368's contract. This feature is designed only after 368's design is approved, and merges after it
  (`docs/roadmap/features/merge-order.md` row to be added at `/sdd-review`).
- **Effects are at-least-once (feature 367).** A handler can run more than once and its only
  database access is `job.db()`. The design must show the result row and the outbox row commit
  atomically and idempotently within that contract, and must resolve hazards H1 and H2 that 367
  recorded for an in-transaction report.
- **Evaluator reuse.** `app/services/evaluator.py:StrategyEvaluator` is shared by the backtest,
  readiness, opportunities and the live loop, and calls `xstockstrat-indicators` per component with
  the owner's `x-user-id`. The design must reuse it, must not fork a second scoring path, and must
  state how header propagation (PLAT-4) works from a job with no inbound request.
- **Compute once per job.** The program plan asks for bars and built-in indicators computed once
  per job across that user's strategies. The evaluator recomputes shared components per strategy
  today. The design must state what is shared and show it cannot leak one strategy's failure or one
  user's formula result into another.
- **Parity semantics.** The live loop passes no signals map, honours watchlist bindings, a
  per-cycle cap of 50 pairs and an in-process alert throttle, and evaluates on a 60 s timer. The
  design must define when two paths "agree" on a transition despite those differences, and how the
  parity step observes the live path's transitions without changing the live loop's behavior.
- **Projection is one read path among several (C-10(b), ledger 2026-08-01).** Opportunity and
  readiness values are exposed by several RPCs. The projection read must serve every field the
  legacy path serves, pinned by an executable parity test per RPC.
- **Promoted scenarios (C-16).** With `read_source` on `legacy` no promoted scenario changes. The
  design must list each durable scenario the `projection` setting would change (features 177, 181,
  185, 365, 366 and others) and confirm none is changed by default; the signed CHANGE rows belong
  to program feature 4.
- **Result volume.** Up to about 100,000 result rows per bar at the D-13 ceiling. The design must
  show the write rate, table growth under FR-12 and vacuum behavior.
- **Close-of-day burst and indicator load.** About 10,000 evaluation jobs become ready together.
  The design must bound concurrent calls to `xstockstrat-indicators` and `xstockstrat-marketdata`
  and state the expected drain time that FR-10 then measures.
- **Connection budget (F-06).** Analysis keeps its 2-connection client pool and the fixed
  2-connection control pool. The dispatcher and the parity step add no pool.
- **Executor-thread handlers.** Feature 367 left cancellation of a handler running in an executor
  thread "to be designed in program feature 3". The design must state whether evaluation runs in
  one and, if so, what a cancelled job's thread can still write.
- **Bool default (feature-100 trap).** A missing `evaluation_enabled` row must read as `true`.

## Acceptance Criteria

See `acceptance.feature` (scenarios `@AC-*`) — the single source of acceptance truth (Constitution
**C-15**). Each `FR-N` above is covered by ≥1 tagged scenario there.

## Open Questions

- [x] **Read switch.** Resolved 2026-11-28: the operator chose "Legacy reads, switch at cutover" (FR-8).
- [x] **Parity report surface.** Resolved 2026-11-28: the operator answered "Could be in the logs?
  Otherwise, Agent MCP tool, user-scoped" (FR-9).
- [x] **Outbox scope.** Resolved 2026-11-28: the operator chose "Outbox + dry-run dispatcher" (FR-7).
- [x] **Strategy set.** Resolved 2026-11-28: the operator chose "All active, parity on overlap" (FR-2, FR-9).
- [x] **Evaluation default.** Resolved 2026-11-28: the operator chose "On by default".
  `analysis.pipeline.evaluation_enabled` defaults to `true`; the shadow run costs up to about
  10,000 jobs and their indicator calls per session at the D-13 ceiling.
- [x] **Outbox delivery key.** Resolved 2026-11-28: the operator chose "Drop it, cutover adds it" (FR-7).
