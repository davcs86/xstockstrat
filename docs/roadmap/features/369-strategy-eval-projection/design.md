# Design: strategy-eval-projection

**Created**: 2026-11-29
**Rounds**: 4 (full; round cap lifted by the operator; termination: approved)
**Approved by**: user @ 2026-11-29T11:30Z
**Grounded in**: recon.md
**Debate register**: debate.md (42 decisions, 20 rejected alternatives, 22 objections all closed, 2 petitions: 1 declined, 1 granted)

---

## Chosen Approach

Paths are relative to `services/xstockstrat-analysis/` unless they start with `packages/`, `docs/`
or `services/`. Decision IDs (`D-n`) refer to debate.md. "368 §n" means
`docs/roadmap/features/368-symbol-data-stage/design.md` § n. S is a session date, p is a pass, and
D is the bar date being evaluated (D = S). Feature 368's code does not exist yet; its approved
design, as amended by 368 D-68 (benchmark symbols), is the contract this feature builds on. The
amended requirements and scenarios are in `product-spec.md` and `acceptance.feature` (§17).

**Consumer surface (C-14):** none. The operator reads the parity report in the logs, telemetry and
the `evaluation_parity` table. The readiness RPCs keep their legacy source unless the switch is set
to `projection`; flipping it belongs to the named follow-up `pipeline-cutover`.

### 1. Overview and job kinds

**Evaluation run.** For each session S whose 368 data-stage run is done, analysis creates one evaluation run row (D-4, D-17).
- A run has up to 3 passes, at least 30 min apart (D-13).
- Pass p is a job tree with epoch `S#p` and run id `evaluation:S#p`: one run job, then shards of at most 500 symbols, then one symbol job per pending symbol (D-16).

**Symbol job.**
- Reads the symbol's bars once.
- Evaluates every active strategy of every snapshotted user of that symbol, under that user's identity.
- Commits per user: result rows and outbox rows in one `job.db` transaction (D-8).

**When the run is done.** The ensure enqueues the closing job, the dispatcher and retention. Once the closing job has finished, the ensure enqueues parity.

**No handler returns a `Verdict`, and no handler uses an executor thread (D-5).**

| kind | subject | epoch | run id | lane | children | terminal |
|---|---|---|---|---|---|---|
| `evaluation.run` | `global` | `S#p` | `evaluation:S#p` | HELD | shards | succeeded; blocked if a shard is blocked |
| `evaluation.shard` | `str(k)` | `S#p` | inherited | HELD | symbol jobs | succeeded; blocked if a child failed/died |
| `evaluation.symbol` | symbol | `S#p` | inherited | HELD if any snapshotted user holds it, else WATCHLIST (`app/engine/job_graph.py:56-58`) | none | succeeded (also deferred, superseded, over budget, switch off); `failed`/`dead` only for defects outside a strategy body |
| `evaluation.close` | `global` | `S#r` (r = close round) | `evaluation_close:S#r` | WATCHLIST | none | succeeded |
| `evaluation.dispatch` / `.retention` / `.parity` | `global` | `S` | `evaluation_<kind>:S` | WATCHLIST | none | succeeded |

**Epoch parsing.** For `run`, `shard`, `symbol` and `close`, one `epoch.split("#")` must give exactly a date and an integer in {1, 2, 3}. For dispatch, retention and parity the epoch must parse as a date. Anything else raises `PermanentJobError`.

### 2. Ensure, run row, passes, budget, completion and closing

`EvaluationEnsure` lives in `app/engine/evaluation_ensure.py` and is the second entry of 368's `ensures=` (368 §2, §18).
- It holds the shared `PipelineJobsRepository` and the service `db_pool`, used through `bounded_txn`. It adds no pool (F-06).
- Its process caches can all be rebuilt from the database.

**Each tick, at most once per 60 s:**

0. **Switch.** If `evaluation_enabled()` is off, return. Nothing is created, advanced, marked done or closed.
1. **Window query**, one `bounded_txn(5)`. It returns data-stage runs with `done_at ≥ now() − 7 d`, left-joined to `evaluation_runs`, oldest first, keeping those whose evaluation run is absent, not done, done but not closed, or closed with no `evaluation_parity` row.
2. **Visibility** (same transaction). Each WARN is written once per process per session:
   - a data-stage run of the last 7 days with `done_at IS NULL AND pass_created_at < now() − 4 h` → WARN `evaluation skipped: data stage run not done`;
   - an evaluation run whose data stage finished more than 7 days ago and that is not done → WARN `evaluation run abandoned`;
   - a data-stage run with `done_at` between `now() − 14 d` and `now() − 7 d` and no evaluation run → WARN `evaluation skipped: data stage run outside the window`;
   - a run with `close_round = 3`, its round-3 job finished and `closed_at` still NULL → WARN `evaluation run not closed`.
3. **Data-stage gate.** If any data-stage run has `done_at IS NULL AND pass_created_at > now() − 3 h`, create no evaluation run and advance no pass (steps 4 and 7, for a new row or pass p+1). Steps 5, 6 and 8 still run, and passes already enqueued keep running (D-25).
4. **One open run at a time.** Steps 4–7 work only on the oldest session whose evaluation run is absent or not done. Step 8 (closing) and the parity enqueue run for every done session in the window, independently, so a run that cannot be closed never blocks a newer session.
   - In one transaction: if it has no row, `INSERT INTO evaluation_runs (session_date, pass, pass_created_at) VALUES ($S,1,now()) ON CONFLICT DO NOTHING`; then `repo.enqueue("evaluation.run","global",f"{S}#{p}", run_id=f"evaluation:{S}#{p}", lane=Lane.HELD, conn=tx)` (`app/repositories/pipeline_jobs.py:275`, which accepts `conn=`). Mark it in the cache after the commit.
   - **Transaction rule for the ensure.** Every state change of the run row that requires a job (steps 4, 6, 7 and 8) enqueues that job in the same transaction with `conn=tx`. A crash can therefore never leave a row state whose job does not exist. Step 5 re-enqueues a pass whose job rows were pruned; its symbol jobs find the pass over budget and do no work, so this is bounded.
5. **Pass check**, using a new `PipelineJobsRepository.count_by_run(run_id)` that returns (total, unfinished) from one `SELECT count(*), count(*) FILTER (WHERE state NOT IN <finished states>) FROM analysis.pipeline_jobs WHERE run_id=$1`. `list_by_run` (`:400`) is used only at done time, for `finished_at`:
   - zero rows → clear the "enqueued" mark (the next tick re-enqueues the pass through step 4);
   - unfinished > 0 → return;
   - otherwise run the **pending query**: count the symbols of U(S) (§3.0) that have no `evaluation_symbols` row with `complete`.
6. **Done.** If pending = 0 or p = 3, compare-and-set: `UPDATE evaluation_runs SET done_at=now(), unevaluated=$pending, last_job_finished_at=$max_symbol_job_finished WHERE session_date=$S AND pass=$p AND done_at IS NULL`.
   - Matched: in the same transaction (`repo.enqueue(…, conn=tx)`), enqueue `evaluation.close` (`S#1`), dispatch and retention (each `ON CONFLICT` no-op). After the commit: INFO `evaluation run done` and record the drain (§11). If `unevaluated > 0`, also WARN `evaluation run done with unevaluated symbols`.
   - Matched no row: re-read the row.
   - `$max_symbol_job_finished` = the max `finished_at` of the `evaluation.symbol` rows over `list_by_run(f"evaluation:{S}#{q}")` for q = 1..p. It is NULL when there are none (N = 0, or the rows were pruned); then no drain point is recorded.
7. **Advance.** If something is pending and p < 3: `UPDATE … SET pass=p+1, pass_created_at=now() WHERE session_date=$S AND pass=$p AND done_at IS NULL AND now() >= pass_created_at + interval '30 minutes'`. The run job for pass p+1 is enqueued in the same transaction (`conn=tx`). Matched → INFO `evaluation pass started`.
8. **Closing rounds and parity**, for every done session in the window (not only the oldest):
   - With `closed_at IS NULL` and `close_round = r`: under the transaction rule a close job row is never missing unwritten, so zero rows from `count_by_run(f"evaluation_close:{S}#{r}")` means the finished row was pruned. Round r is then treated as finished.
   - When the round-r close job is finished, `closed_at` is still NULL and r < 3: in one transaction, `UPDATE … SET close_round=r+1 WHERE session_date=$S AND close_round=$r AND closed_at IS NULL` and enqueue round r+1 with `conn=tx`.
   - This covers a close job that ran while the switch was off, or died.
   - When `closed_at` is set and no `evaluation_parity` row exists for S: enqueue `evaluation.parity` for S (no-op on conflict; the handler's own idempotence covers a re-enqueue after job-row pruning).
   - When the `evaluation.parity` job for S is finished and no `evaluation_parity` row exists for S (the job ran while the switch was off, or died) → WARN `evaluation parity not written`, once per process per session. Parity has one round and is not re-enqueued.
   - Parity therefore always sees the closed state. A run that exhausts 3 close rounds is never closed and gets no parity report; it is reported by the `evaluation run not closed` WARN and leaves the window after 7 days. Dispatch and retention do not depend on closing: the closing job writes no outbox row and touches only bar date S.

**Pending, at the symbol grain.**
- U(S) is fixed: the snapshot is immutable, and no bar record appears after the data stage's `done_at` (368 §17).
- A pass only adds `complete` markers, and every last-pass symbol job that runs sets `complete`. So pending never grows, and a run is done after at most 3 passes.
- Strategies edited, created or deactivated between passes do not change pending. A later pass evaluates whatever is active for the incomplete symbols only, and skips any (user, strategy) that already has a row for (symbol, S) under any fingerprint.

**Pass budget (D-17).**
- A symbol job whose step-1 read finds database `now() − pass_created_at > 60 min` makes no RPC.
- On passes 1–2 it writes nothing. On pass 3 it writes `deferred{budget}` rows for its pending strategies and the complete marker.
- **Bound.** A pass ends no later than 60 min + one attempt (≤ 660 s, §3) + the no-op tail. So `done_at` ≤ data done + 3 × ≈ 72 min + 3 pass checks ≈ 3 h 40 m.

**Kill switch `pipeline.evaluation_enabled`** (FR-11).
- **Where it is read:** by the ensure (step 0), by every handler at its start (off → `Succeeded`, nothing written), and by the symbol job again before each write block.
- **Off mid-run:** the symbols stay incomplete, and the next pass after the switch returns evaluates them.
- **Off through the final pass:** the run is marked done when the switch returns, and the skipped symbols are counted in `unevaluated`. The closing job then writes their `deferred{unrun}` rows.

**Run job.**
1. Switch off → `Succeeded`.
2. `job.db(5)`: if the run row has `pass ≠ p` or `done_at` set → `Succeeded` (superseded).
3. N = |U(S)| (§3.0). N = 0 → `Succeeded`. Otherwise park on shards `0..⌈N/500⌉−1`, which stays within the 10,000-child limit (`job_graph.py:23`) for N ≤ 5M.

**Closing job `evaluation.close` (D-26).** Database only.

*Start:* switch off → `Succeeded` with nothing written (the ensure's next round retries). `closed_at` already set → `Succeeded`.

*Blocks:* repeated `job.db(30)` blocks, each of which:
1. takes `SELECT done_at, closed_at FROM analysis.evaluation_runs WHERE session_date=$S FOR UPDATE`. `closed_at` set → leave, `Succeeded`. This lock serializes concurrent close attempts, for example after a lease loss.
2. reads up to 5,000 candidates after the keyset cursor:

```sql
WITH users AS (SELECT user_id FROM analysis.data_stage_users
                WHERE session_date=$1 AND snapshotted AND user_id <> 'system'),
     pairs AS (SELECT DISTINCT u.user_id, x.symbol FROM users u
                 JOIN analysis.data_stage_universe x ON x.session_date=$1 AND x.user_id IN (u.user_id,'system')
                 JOIN analysis.symbol_bar b ON b.session_date=$1 AND b.symbol=x.symbol)
SELECT p.user_id, s.strategy_id, p.symbol, s.definition_json
  FROM pairs p JOIN analysis.strategies s ON s.user_id=p.user_id AND s.active AND s.created_at <= $2  -- $2 = done_at
 WHERE (p.user_id, s.strategy_id, p.symbol) > ($3,$4,$5)
   AND NOT EXISTS (SELECT 1 FROM analysis.strategy_eval_results r
                    WHERE r.user_id=p.user_id AND r.strategy_id=s.strategy_id AND r.symbol=p.symbol AND r.bar_date=$1)
 ORDER BY 1,2,3 LIMIT 5000
```

3. inserts `failure='deferred', defer_reason='unrun'` rows, with `def_fingerprint = fingerprint = _definition_fingerprint(definition_json)` (`app/handlers/servicer.py:7715`), `run_id = evaluation_close:S#r`, and `computed_at = clock_timestamp()`, through `unnest … ON CONFLICT DO NOTHING`;
4. when fewer than 5,000 candidates came back, sets `closed_at = now()` in the same block.

*Bound:* the attempt self-stops after 300 s and raises a transient error, so the 367 retry continues from the data (the `NOT EXISTS` filter is the resume point).

**The post-done writer rule.** After `done_at` is set for S, `evaluation.close` is the only writer of `strategy_eval_results` rows for bar date S.
- It writes only `deferred{unrun}` rows, only for (user, strategy, symbol, S) keys with no row under any fingerprint, and never an outbox row.
- It writes nothing once `closed_at` is set.
- Symbol jobs are kept out by the `FOR SHARE` guard (§3 step 4.1).
- A second closing run is kept out by the `closed_at` check under `FOR UPDATE`.
- **Bound:** ≤ 100k candidates at the ceiling → ≤ 20 blocks (estimate ≤ 1 s each).
- **Residual.** `created_at ≤ done_at` leaves out strategies created after the run was done. There is no activation timestamp, so a strategy created earlier and reactivated after done still gets a `deferred{unrun}` row. That row is harmless: it is a failure row, never a prior state.

### 3. Symbol job (`app/jobs/evaluation_symbol.py`)

#### 3.0 The evaluation universe U(S) and the shard job

**U(S)** is the one definition used by the run job (N), the shard job, the pending query (§2 step 5), the closing job and the PENDING read (§6). It is the set of symbols with a bar record for S that `system` or at least one snapshotted real user lists, provided at least one snapshotted real user exists:

```sql
SELECT x.symbol, bool_or(x.held AND x.user_id <> 'system') AS held
  FROM analysis.data_stage_universe x
  JOIN analysis.symbol_bar b ON b.session_date = x.session_date AND b.symbol = x.symbol
  JOIN analysis.data_stage_users u ON u.session_date = x.session_date AND u.user_id = x.user_id
 WHERE x.session_date = $1
   AND x.user_id <> 'benchmark'
   AND (x.user_id = 'system' OR u.snapshotted)
   AND EXISTS (SELECT 1 FROM analysis.data_stage_users r
                WHERE r.session_date = $1 AND r.snapshotted AND r.user_id <> 'system')
 GROUP BY x.symbol
```

368 always writes a `data_stage_users` row for `system` (368 §4), so the inner join keeps the system rows. 368 stores every active strategy's benchmark symbol under the reserved list name `benchmark`, which never has a `data_stage_users` row (368 D-68); the inner join and the explicit predicate both exclude it. A benchmark symbol is fetched by 368 but is a member of U(S) only when a snapshotted user or `system` also lists it, and it is then evaluated only for the users who list it (step 1c). The closing job's `pairs` CTE (§2) is the same set, expanded per snapshotted real user.

**Shard job** (`evaluation.shard`, subject `k`), one `job.db(5)`:
1. Switch off → `Succeeded`. Run row `pass ≠ p` or done → `Succeeded` (superseded).
2. Read U(S) `ORDER BY symbol OFFSET k·500 LIMIT 500`, minus the symbols whose `evaluation_symbols` row is `complete`.
3. Empty → `Succeeded`. Otherwise park on `Child("evaluation.symbol", sym, f"{S}#{p}", Lane.HELD if held else Lane.WATCHLIST)` for each symbol.

U(S) is immutable once the data stage is done (§2 "Pending"), so the `OFFSET` slices are stable across shards and passes.

**Identity.** Marketdata calls carry `SYSTEM_READ_META` plus the trace (368 §16). Indicators calls carry `owner_metadata(user)` (`app/identity.py:11`) through `for_owner` (`app/services/evaluator.py:261`). Users are snapshotted real owners, so `for_owner` cannot raise. One trace per attempt.

**Steps.**

0. **Start.** Parse the epoch. Switch off → `Succeeded`.

1. **Read**, one `job.db(10)`:
   - (a) `evaluation_runs ⋈ data_stage_runs` for S: `pass`, `done_at`, `day_start`, `day_end`, and `now() − pass_created_at > 60 min AS over_budget`. If `pass ≠ p` or done → INFO `evaluation job superseded`, `Succeeded`.
   - (b) Marker complete → `Succeeded`.
   - (c) Users of the symbol, sorted: snapshotted real users who list it, or every snapshotted real user if `system` lists it (D-4).
   - (d) Their active strategies, through a new module-level `list_active_for_owners(conn, user_ids)` in `app/repositories/strategies.py`. It runs `SELECT * FROM analysis.strategies WHERE user_id = ANY($1::text[]) AND active ORDER BY user_id, created_at, strategy_id` and reuses `_to_dict` (`:22`). No repository instance holding a pool lives in `app/jobs/`.
   - (e) Existing keys: `SELECT user_id, strategy_id FROM analysis.strategy_eval_results WHERE symbol=$1 AND bar_date=$2`.
   - (f) Prior state (§4).
   - (g) Whether some data-stage run has `done_at IS NULL AND pass_created_at > now() − 3 h` (the yield, D-25).
   - No pending (user, strategy) → write the complete marker, `Succeeded`. `over_budget` or the yield → the §2 budget rule: passes 1–2 write nothing; pass 3 writes `deferred{budget}` rows for the pending strategies and the complete marker.

2. **Symbol-level inputs**, each read once and shared by all users:
   - **Primary bars.**
     - Call: `GetBars(symbol, timeframe_enum=TIMEFRAME_1DAY, range=[day_end − 400 d, day_end], page_size=1000, stored_only=true)` with a 30 s timeout (D-9, D-11). Bars are fetched in one page (400 calendar days hold fewer than 400 bars); a returned `next_page_token` is followed.
     - Keep bars with `time ≤ day_end` (FR-5).
     - The last bar must satisfy `day_start ≤ last.time ≤ day_end`, using the bounds from 368's run row. The 6-hour session rule is used only in the parity SQL (§7).
     - Empty, or no bar for S → a `data_unavailable` row for every pending strategy. A gRPC error → the whole symbol defers.
   - **Point-in-time filings.**
     - Loaded lazily, the first time a pending strategy needs them: a FUNDAMENTAL operand or a fundamentals formula, with `backtest.fundamentals.enabled` on (the rule of `servicer.py:1919-1925`).
     - Call: `_fetch_historical_fundamentals_paged(md, sym, SYSTEM_READ_META)` (`servicer.py:7027`), which raises on any RPC or page error.
     - NOT_FOUND or empty → `[]` (hold). Any other error → an outage, memoized; the strategies that need the filings defer.
     - The evaluator applies `filed_date < bar_date` (`evaluator.py:757-762`).
   - **Sector as of D.**
     - Loaded lazily, only if a pending strategy has overrides (`sector_params.has_overrides`, `app/engine/live_loop.py:783`).
     - Call: `GetSectorAsOf(symbol, as_of=day_end, stored_only=true)` with a 10 s timeout (D-15, D-29).
     - UNSPECIFIED → the default bucket.
     - `FAILED_PRECONDITION` ("classification store not configured", `services/xstockstrat-marketdata/internal/service/classification_service.go:135`) → the default bucket, `analysis.evaluation.sector_unconfigured` +1, and one WARN per process.
     - Any other error → an outage; the override strategies defer.
     - Applied with `sector_params.apply_sector(definition, sector)` (`live_loop.py:785`).

3. **Per user (sorted), per strategy (serially), each inside its own `try … except Exception`.** `CancelledError` is a `BaseException` and still propagates.
   - **Formula pre-read (D-18).** One `GetFormula` per (owner, formula_id) per job, with a 30 s timeout. The memo holds Formula, NOT_FOUND, PERMISSION_DENIED or outage. It feeds:
     - `_formula_digest` (`servicer.py:7760`);
     - the fundamentals routing map `{fid: fundamental_inputs}`;
     - `inputs_differ`: true when fundamentals are enabled and the strategy has a FUNDAMENTAL operand or a fundamentals formula, or when it has sector overrides (D-22).

     An outage defers the strategy.
   - **Fingerprints.**
     - `def_fp = _definition_fingerprint(definition_json)` (`:7715`).
     - `fingerprint = _evidence_fingerprint(definition_json, digests')` (`:7789`), where `digests'` maps a refusal to the literal `"not_found"` / `"permission_denied"`.
     - A row decided before any formula read uses `fingerprint = def_fp`.
   - **PERMISSION_DENIED**, on the pre-read or as `AioRpcError` from `ExecuteFormula` → a `formula_unreadable` row whose two traces carry the 289 marker (D-19).
   - **Benchmark bars.**
     - Same `stored_only` read and the same window ending at `day_end`, with no warm-up prefix (D-24).
     - Served from a per-process cache keyed `(source_symbol, S)`: at most 64 entries, LRU eviction, successful responses only. Entries are about 40 KB each (estimate), so ≤ 2.6 MB.
     - **Freshness.** A non-empty benchmark response must have a last bar with `day_start ≤ last.time ≤ day_end`, like the primary. Otherwise it is treated as an outage for the strategies that use it: they defer, and on pass 3 they get `deferred{rpc}` rows. A stale benchmark never reaches the evaluator, so it can never commit a decision made on old bars (D-18). The cache stores only responses that pass this check.
     - An empty response omits the key, so the component holds (`evaluator.py:783-785`). An error → an outage memo inside the job; the strategies that use it defer.
   - **Guard and deny.**
     - `assess(definition, fmap, dates, symbol=, pit=, snap=None, failures={}, gate_enabled=)` (`app/services/fundamentals_guard.py:73`). UNAVAILABLE → `deny_entry`, `entry_denied='fundamentals_unavailable'`.
     - `symbol ∈ denied_symbols` → `entry_denied='deny_list'` (`live_loop.py:145-157`).
   - **Evaluate once (D-6).** `ev = base.for_owner(user)`, fresh per strategy. Then `ev.evaluate_with_series(defn, bars, None, benchmark_bars, pit, fmap, None)`.
     - `formula_fundamentals_data=None` makes the formula channel read point-in-time data (`evaluator.py:772-774`).
   - **NOT_FOUND formula (D-19).** The component is skipped, as in the live loop (`evaluator.py:285-290`). The unreadable refs are `{c.ref_name | c.formula_id ∈ pre-read NOT_FOUND ∪ ev.unreadable_formulas}`.
   - **Traces.** `trace_rule(parsed_rule, series, symbol, last, unreadable_refs)`, extracted from `evaluate_conditions_traced` (`evaluator.py:441-491`), which keeps calling it. It is applied to the entry rule and the exit rule.
   - **`bar_epoch`** = max(primary last-bar seconds, benchmark last-bar seconds), as legacy computes it (`app/services/readiness.py:96`). **`first_bar_time`** = the earliest first bar over the primary and benchmark series.
   - **State fold** (§4).
   - **Classification of an exception raised in a strategy body.** No exception is ever re-raised (D-21):

     | Cause | Row | Count `outcome` |
     |---|---|---|
     | `AioRpcError` with code INVALID_ARGUMENT, FAILED_PRECONDITION or UNIMPLEMENTED; `ValueError`; a non-transient `FormulaExecutionError` (`evaluator.py:149-155`) | `evaluation_failed`, WARN | `evaluation_failed` |
     | any other `AioRpcError`, sandbox TIMEOUT, a loader outage | deferred (`rpc`) | `deferred` |
     | the work budget | deferred (`budget`) | `deferred` |
     | any other `Exception` | `evaluation_failed`, ERROR with traceback | `defect` |

4. **Write**, one `job.db(10)` per user, after the switch re-check:
   1. `SELECT pass, done_at FROM analysis.evaluation_runs WHERE session_date=$S FOR SHARE`. `pass ≠ p` or done → leave the block with nothing written, `Succeeded`. The ensure's `UPDATE`s wait on this lock.
   2. **Marker lock:** `INSERT INTO evaluation_symbols (session_date, symbol, pass, complete) VALUES ($S,$sym,$p,false) ON CONFLICT (session_date, symbol) DO UPDATE SET pass=GREATEST(evaluation_symbols.pass, EXCLUDED.pass) RETURNING complete`. This always row-locks, so writers for (S, symbol) serialize. `complete` → leave, `Succeeded`.
   3. Re-read this user's existing keys for (symbol, S), and drop the candidates that already have a row under any fingerprint.
   4. `INSERT INTO strategy_eval_results … SELECT … FROM unnest(…) ON CONFLICT DO NOTHING RETURNING strategy_id, decision, fingerprint, bar_time, conviction`, with `computed_at = clock_timestamp()` taken after the lock.
   5. Outbox insert (§5).
   6. In the job's last block: `UPDATE evaluation_symbols SET complete=$c, deferred=$n`. c is true when nothing deferred, or on pass 3. On pass 3 the deferred strategies get `deferred` rows with `defer_reason` `rpc` or `budget`.

   Telemetry is recorded after the commit.

5. **Deferral policy** (something deferred on pass < 3):
   - `job.attempts < 2` (`EVAL_ATTEMPTS_PER_PASS`) → raise a transient error after the commits; the retry skips committed rows.
   - Otherwise → `Succeeded` with the marker incomplete, so the next pass retries.

**Compute once, without leaks (D-20, D-27).** `base = StrategyEvaluator(_JobIndicators(stub), ())`. The wrapper is local to the job module and lives for one attempt:
- **`ComputeIndicator`:** memo keyed by `request.SerializeToString(deterministic=True)`, 30 s timeout, successful responses only. It is shared across users: the response is a pure function of request bytes that carry no identity.
- **`ExecuteFormula`:** memo keyed by (`x-user-id` from the call metadata, serialized request), successful responses only. It is never shared across owners. No client deadline, so the server clamps nothing (`services/xstockstrat-indicators/app/handlers/servicer.py:320-328`).
- **`GetFormula`:** 30 s timeout, memoized per owner (above).
- **Isolation:** failures are never memoized, each strategy has its own evaluator and its own `try`, and symbol-level loaders read through the system identity.

**Bound.** `WORK_BUDGET = 600 s` per attempt, starting at the first read.
- Each user's evaluation phase runs under `asyncio.timeout(remaining)`. The contract forbids a timeout only around `.db(` (`tests/test_job_handler_contract.py:87-92`).
- When the budget runs out, the in-flight user's finished rows are committed and the rest count as deferred `budget`.
- Worst attempt: 20 + 600 + 20 + 20 = **660 s < 900 s** (`job_graph.py:32`), for any number of users.
- A cancelled `ExecuteFormula` leaves its server spawn running ≤ `timeout_ms + grace` = 5 s + 5 s at the defaults (`services/xstockstrat-indicators/app/services/sandbox.py:737`).

**Private helpers imported (a seam).**
- From `app/handlers/servicer.py`: `_definition_fingerprint`, `_formula_digest`, `_evidence_fingerprint`, `_fetch_historical_fundamentals_paged`.
- From `app/engine/live_loop.py`: `_apply_transition`, `_replay_state`.
- From `app/services/evaluator.py`: `_is_transient_formula_error`, `FormulaExecutionError`, `UNREADABLE_FORMULA_CODES`.

An import test pins these names. Renaming any of them breaks the job at import, not at run time.

### 4. Result rows, key, canonical row and position state

**Key (D-14).** The primary key is (user, strategy, symbol, bar_date, `fingerprint`). `def_fingerprint` is a column.

**At most one row per bar here.** Step 4.3, under the marker lock, and the closing job's `NOT EXISTS`, under the run-row lock after done, each insert only where no row exists for (user, strategy, symbol, D) under any fingerprint.

**Canonical row.** For (user, strategy, symbol, bar), the canonical row is the first committed one: the earliest `computed_at`, then the smallest fingerprint. `computed_at` is taken under the marker lock, so it follows commit order.

**Invariant for program feature 5.** The transition of a bar, its outbox row, and the next bar's prior state all derive from the canonical row. A read may serve a non-canonical current-definition row (§6).

**Prior state** (step 1f). The rule: for each (user, strategy), the canonical row of the latest earlier bar whose canonical row is a success.

```sql
SELECT DISTINCT ON (user_id, strategy_id) user_id, strategy_id, bar_date, in_position, entry_at, last_exit_at
  FROM (SELECT DISTINCT ON (user_id, strategy_id, bar_date) user_id, strategy_id, bar_date, failure,
               in_position, entry_at, last_exit_at
          FROM analysis.strategy_eval_results
         WHERE symbol=$1 AND bar_date < $2 AND user_id = ANY($3)
         ORDER BY user_id, strategy_id, bar_date, computed_at, fingerprint) c
 WHERE c.failure IS NULL
 ORDER BY user_id, strategy_id, bar_date DESC
```

**Determinism condition.** A job for D reads committed state for every earlier evaluated bar when sessions are evaluated in session order. The ensure guarantees this, because it works only the oldest eligible run (§2 step 4).
- **When it is false:** an older session's data stage finishes after a newer one's. The newer session is then evaluated first, and the older one later.
- **What happens then:** the older session's rows chain from bars before it. They never rewrite the newer session's rows, which are immutable. The newer row already folded over the older bar by catch-up. The next bar's prior state comes from the newest canonical success (by `bar_date DESC`), so the late row affects no later state.
- **Its outbox rows are late** (§16).

**Fold (D-7).** B = the fetched bars, P = the prior row.

| Case | Start | Bars before D | `state_source` |
|---|---|---|---|
| P exists and `P.bar_date ∈ dates(B)` | P's state | `_apply_transition` over bars in (P.bar_date, D), without deny (`live_loop.py:209-241`) | `chained` (no gap) or `caught_up` |
| otherwise | `_replay_state(B[:-1], decisions[:-1], …, initial_*=P's anchors)` (`:244-274`) | — | `replayed` |

- `_apply_transition(…, decisions[-1], bars[-1].time, cd, ecd, deny_entry)` gives the row's state and `decision`.
- `cd` and `ecd` come from `resolve_cooldown_days(definition, cfg)`. It is moved verbatim from `live_loop.py:797-805` into `app/services/cooldown.py`, and the live loop adopts it.
- **Preserved live behaviour (C-16, not fixed here):**
  - catch-up and replay bars ignore deny and the guard;
  - an edit does not reset position.
- The job never reads or writes `analysis.strategy_cooldowns`.

### 5. Outbox and dispatcher

**Insert rule (D-8, D-31).** This is step 4.5, inside the user's write block and under the marker row lock. It runs only for returned rows whose `decision ∈ {entry, exit}`, and only for D's own transition.

```sql
INSERT INTO analysis.strategy_eval_outbox (user_id, strategy_id, symbol, bar_date, kind, fingerprint, bar_time, conviction)
SELECT $1, t.strategy_id, $2, $3, t.kind, t.fingerprint, t.bar_time, t.conviction
  FROM unnest($4::text[], $5::text[], $6::text[], $7::timestamptz[], $8::float8[])
       AS t(strategy_id, kind, fingerprint, bar_time, conviction)
 WHERE NOT EXISTS (SELECT 1 FROM analysis.strategy_eval_outbox o
                    WHERE o.user_id=$1 AND o.strategy_id=t.strategy_id AND o.symbol=$2 AND o.bar_date=$3)
ON CONFLICT DO NOTHING
```

**Why two writers cannot both insert.**
- Every symbol-job writer of result or outbox rows for (S, symbol) first takes the `evaluation_symbols` row lock (step 4.2) and holds it to commit. `evaluation.close` writes no outbox row and runs only after done; it is serialized against symbol writers by the run-row `FOR SHARE` / `FOR UPDATE` pair.
- Under READ COMMITTED, each statement takes its snapshot when it starts. A second writer's `NOT EXISTS` therefore starts after the first writer has committed, and sees its row.
- The primary key (user, strategy, symbol, bar_date, kind) (R-16) is the backstop for the same kind.
- **Condition:** outbox rows for a bar are pruned only after the 7-day drain (§8), and no writer writes a bar after its run is done (§2). Feature 5 must take the same lock (§16).

**No H1/H2 exposure.** The block touches only these tables, and the worker reports in a separate transaction (`job_graph.py:582-627`).

**Delivery key.** The future delivery idempotency key `strategy_eval:{u}|{s}|{sym}|{date}|{kind}` (`packages/proto/ledger/v1/ledger.proto:46-50`) is derivable from the row.

**Dispatcher** (`evaluation.dispatch`, FR-7).
- Repeated `job.db(10)` blocks: `UPDATE … SET state='suppressed', drained_at=now() WHERE (pk) IN (SELECT … WHERE state='pending' ORDER BY created_at LIMIT 1000 FOR UPDATE SKIP LOCKED)`.
- Self-stops at 120 s. It drains every date.
- No stub, no key.

### 6. Projection read path (D-1, D-23, D-28, D-30)

**Accessor.** `_read_source()` returns `"projection"` only on an exact match of `get_str("projection.read_source","legacy")` (pattern of `app/engine/fundsignal_loop.py:389`).
- **`EvaluateReadiness`:** read once after the owner check (`servicer.py:4122-4129`).
- **`GetWatchlistReadiness`:** read once after the `GetWatchlist` read (`:4291-4298`). That read is the RPC's owner check and pair enumeration, and it runs in both sources. It precedes the branch; the branch itself makes no call.
- Any other value runs the existing body unchanged. `ListOpportunities` never reads the key.

**What the projection branch does.** It reads result rows, the evaluation run row, the snapshot and the completion marker. It makes no further call, writes nothing, kicks nothing and computes nothing.

**Read.** A new `StrategyEvalResultsRepository.latest(user, strategy, symbols, def_fp)` on the service pool. `def_fp` is `_definition_fingerprint` of the strategy row.

```sql
SELECT DISTINCT ON (symbol) symbol, bar_date, def_fingerprint, failure, entry_readiness, exit_readiness, computed_at
  FROM analysis.strategy_eval_results
 WHERE user_id=$1 AND strategy_id=$2 AND symbol = ANY($3)
 ORDER BY symbol, bar_date DESC, (def_fingerprint = $4) DESC, computed_at, def_fingerprint
```

The newest bar wins. Within it, the current definition wins. An edited strategy is therefore served its newest bar's row (D-28).

**`EvaluateReadiness`** (rule from the request, `:4133`). It keeps the legacy `computed_at` semantics (`:4248-4267`):
- success row → `_symbol_readiness_from_json(row[rule])` (`:6940`), served time = `row.computed_at`;
- `formula_unreadable` → the stored marker, served time = `row.computed_at`;
- any other failure, or no row → `_symbol_readiness_from_json({}, symbol)`, served time = request time;
- `computed_at = min(served)`.

**`GetWatchlistReadiness`** (entry rule, as legacy at `:4360`). Same pairs, order, token and page size; no coverage probe and no kick.

| Case | State, `computed_at` |
|---|---|
| strategy missing or not owned | UNKNOWN, now (`:4348-4357`) |
| success row (any definition) | RESOLVED, `row.computed_at` |
| `formula_unreadable` | RESOLVED with the marker |
| `data_unavailable` / `evaluation_failed` / `deferred` | UNKNOWN, `row.computed_at` |
| no row, and a row can still arrive | PENDING, now |
| no row otherwise (including a complete marker with no row) | UNKNOWN, now |

**When a row can still arrive.** All four conditions must hold. The check costs one query, run only when some pair has no row.
1. The strategy row is `active`.
2. S* = the newest session with a `data_stage_users` row for the caller with `snapshotted`, and S* ≥ the New York date of the request time − 7 (computed by the servicer from the request time and passed to the query, so the read is testable and does not depend on the database clock).
3. The symbol is in the caller's or the system's `data_stage_universe` rows for S*.
4. The evaluation run for S* is absent or not done, and `evaluation_symbols(S*, symbol)` is absent or not complete.

A pair that can never get a row (a symbol with no bar record, or a data stage that never finishes) is PENDING at most until S*'s run is done or a newer snapshot exists.

**Differences from legacy under `projection`** (text for the key's description):
- fundamentals and sector-override strategies use point-in-time inputs;
- a PERMISSION_DENIED formula gives a `formula_unreadable` row;
- intraday, legacy follows the forming bar while the projection serves the last final bar;
- an edited strategy is served its last evaluated row until the next bar.

**Parity tests:**
- `TestReadinessProjectionParity` and `TestWatchlistReadinessProjectionParity`, on the `TestOpportunityRowParity` template (`tests/test_analysis_servicer.py:6412`), with `test_guard_has_teeth`. They check descriptor field coverage.
- A behavioural test: for identical bars and inputs, the stored trace equals `compute_readiness_row`'s `readiness_json` byte for byte.

### 7. Parity report (D-3, D-22)

`evaluation.parity` runs once per closed session.
- **Idempotence:** it first reads `evaluation_parity` for S; a row → `Succeeded`, so a re-enqueue after job-row pruning does nothing.
- **Bounds:** `job.db(30)` page reads of ≤ 5,000 rows, one watchlist drain per owner through 368's `universe_reads.py`, and a stop at 300 s (`truncated=true`).

**Transitions.**
- **Candidates:** canonical success rows for S, with `inputs_differ` false, whose strategy is `active AND live_enabled` (`strategies.py:19`). A success row whose strategy is not `live_enabled` is counted as `new_only`: the live loop never evaluates it (FR-9).
- **Live coverage,** from the snapshot plus the rules:
  - allowlist strategy → sym ∈ allowlist − denied, or held ∩ denied;
  - otherwise held, or `signal_eligible` and sym ∈ snapshot, or sym ∈ watchlist now.
  - Undecidable cases are `not_comparable{membership}`: non-allowlist, not signal-eligible, not held, in the snapshot and not in the current watchlist; or in the current watchlist but absent from the snapshot.  - The blend strategy → `new_only` (D-12). A candidate pair that none of the coverage rules above covers → `new_only`. A failed drain → `not_comparable{drain}`.
- **Live stamps.** A stamp's session is `((stamp + interval '6 hours') AT TIME ZONE 'America/New_York')::date` (`packages/proto/marketsession/marketsession.go:20-25`). A stamp dated after S, or an entry and an exit both dated S → `not_comparable{stamp}`.
- **States.**
  - `live_after = last_entry_at IS NOT NULL AND (last_exit_at IS NULL OR last_entry_at > last_exit_at)`.
  - `live_before` = the opposite of `live_after` if a stamp is dated S, else `live_after`.
  - `new_after` is the row's `in_position`. `new_before` is not stored: it is `new_after` flipped when `decision ∈ {entry, exit}`, else `new_after` (`_apply_transition` changes state only on a transition).
- **Buckets:**
  - aligned (`live_before = new_before`) → `match` or `mismatch`, where an aligned mismatch is a first divergence;
  - diverged → `carried` or `reconverged`.
  - `inputs_differ` and `formula_unreadable` strategies → `not_comparable{inputs}`.
- **Restart context.** The report logs this instance's boot time and `restarted_since_prev_report`. That flag is meaningful only with one instance.

**Readiness.** Result row trace versus the `analysis.readiness_cache` row with the same user, strategy, rule and `def_fingerprint`, compared only when all of these hold:
- the legacy row's `computed_at ≥ symbol_bar.created_at` for (symbol, S);
- the legacy row's `bar_epoch` equals the result row's `bar_epoch`;
- the legacy row's `computed_at − interval '400 days' ≤` the result row's `first_bar_time`, so the legacy window still holds the result row's first bar.

**Reach of the third condition.** The legacy window is `[now − 400 d, now]` (`servicer.py:6907-6915`, `_READINESS_LOOKBACK_DAYS` at `:339`). The projection's first bar is normally the bar of S − 399 d, stamped near 00:00 New York. A legacy row covers that bar only if it was computed before New York midnight following S. The comparable set is therefore normally limited to legacy rows computed between the bar record and that midnight and not recomputed since. The report states the `not_comparable{window}` count, so the thin coverage is visible.

Exclusions:
- `inputs_differ` and `formula_unreadable` → `not_comparable{inputs}`;
- other rows → `not_comparable{window}`.

Equality: `passing`, `total`, `formula_unreadable`, and each leaf's `state`/`fn`/`threshold` must be equal; `lhs_value` and `conviction` must agree within a relative 1e-9.

**What the report proves.**
- **It can prove:** on final daily bars, for pairs in the same state, how often the new path decides the live loop's transition, and readiness equality on input-equivalent rows.
- **It cannot prove:** intraday transitions on a forming bar, throttled alerts, pairs the live loop never reached, live state after a restart, readiness on rows whose legacy value was computed after New York midnight following S, or anything about opportunities.
- **Named causes of differences:** the 365- vs 400-day window (D-11), the benchmark warm-up prefix (D-24), point-in-time vs snapshot inputs (D-15), intraday transitions, restarts, and the deny-flag fold.

**Output:**
- one INFO `evaluation parity report` with every count;
- ≤ 100 WARN `evaluation parity mismatch` lines for transitions and ≤ 100 for readiness (the bound applies to each separately), each with user, strategy, symbol, bar date and both values;
- one `evaluation_parity` row, inserted `ON CONFLICT DO NOTHING RETURNING`. Logs and counters are emitted only when a row came back.

### 8. Retention

`evaluation.retention`: `job.db(30)` blocks of 5,000, a self-stop at 120 s, keyset on `bar_date`.

**Result rows.** For (user, strategy, symbol), delete every row of a bar with `bar_date < S − 7 d` unless that bar is any of:
- a bar whose canonical row is an `entry` or `exit`;
- the latest bar;
- the latest bar whose canonical row is a success. This keeps chaining after deferred bars.

**Other tables:**
- suppressed outbox rows with `drained_at < now() − 7 d` are deleted;
- `evaluation_symbols` rows with `session_date < S − 30 d` are deleted;
- `evaluation_runs` and `evaluation_parity` are kept (≈ 250 rows a year each).

**Growth per year** (estimates; basis ≈ 1 KB per row, transitions ≈ 1% of rows):
- the steady 7-day window holds ≈ 5 sessions × rows per session: ≈ 0.5 GB at the 100k ceiling, ≈ 50 MB today;
- kept transition rows: ≈ 1k per session → ≈ 0.25 GB a year at the ceiling;
- the latest rows of departed pairs: ≈ 0.1 GB a year at 10% monthly churn.

### 9. Tables (analysis migration 033, final)

```sql
CREATE TABLE IF NOT EXISTS analysis.evaluation_runs (
  session_date date PRIMARY KEY, pass smallint NOT NULL CHECK (pass BETWEEN 1 AND 3),
  pass_created_at timestamptz NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
  done_at timestamptz NULL, unevaluated integer NULL CHECK (unevaluated >= 0),
  last_job_finished_at timestamptz NULL,
  close_round smallint NOT NULL DEFAULT 1 CHECK (close_round BETWEEN 1 AND 3),
  closed_at timestamptz NULL,
  CHECK ((done_at IS NULL) = (unevaluated IS NULL)), CHECK (closed_at IS NULL OR done_at IS NOT NULL));
CREATE TABLE IF NOT EXISTS analysis.evaluation_symbols (
  session_date date NOT NULL, symbol text NOT NULL, pass smallint NOT NULL CHECK (pass BETWEEN 1 AND 3),
  complete boolean NOT NULL, deferred integer NOT NULL DEFAULT 0 CHECK (deferred >= 0),
  PRIMARY KEY (session_date, symbol));
CREATE TABLE IF NOT EXISTS analysis.strategy_eval_results (
  user_id text NOT NULL, strategy_id text NOT NULL, symbol text NOT NULL, bar_date date NOT NULL,
  fingerprint text NOT NULL, def_fingerprint text NOT NULL, run_id text NOT NULL,
  failure text NULL CHECK (failure IN ('formula_unreadable','evaluation_failed','data_unavailable','deferred')),
  defer_reason text NULL CHECK (defer_reason IN ('rpc','budget','unrun')),
  decision text NULL CHECK (decision IN ('entry','exit','neither')),
  in_position boolean NULL, entry_at timestamptz NULL, last_exit_at timestamptz NULL,
  state_source text NULL CHECK (state_source IN ('chained','caught_up','replayed')),
  entry_denied text NULL CHECK (entry_denied IN ('deny_list','fundamentals_unavailable')),
  inputs_differ boolean NOT NULL DEFAULT false,
  bar_time timestamptz NULL, bar_epoch bigint NULL, first_bar_time timestamptz NULL,
  conviction double precision NULL, entry_readiness jsonb NULL, exit_readiness jsonb NULL,
  computed_at timestamptz NOT NULL,
  CHECK ((failure IS NULL) = (decision IS NOT NULL)),
  CHECK ((failure IS NOT DISTINCT FROM 'deferred') = (defer_reason IS NOT NULL)),
  CHECK (failure IS NOT NULL OR (in_position IS NOT NULL AND state_source IS NOT NULL AND bar_time IS NOT NULL
         AND bar_epoch IS NOT NULL AND first_bar_time IS NOT NULL
         AND entry_readiness IS NOT NULL AND exit_readiness IS NOT NULL)),
  CHECK (failure IS DISTINCT FROM 'formula_unreadable' OR (entry_readiness IS NOT NULL AND exit_readiness IS NOT NULL)),
  PRIMARY KEY (user_id, strategy_id, symbol, bar_date, fingerprint));
CREATE INDEX IF NOT EXISTS idx_strategy_eval_results_symbol_bar ON analysis.strategy_eval_results (symbol, bar_date);
CREATE INDEX IF NOT EXISTS idx_strategy_eval_results_bar ON analysis.strategy_eval_results (bar_date);
CREATE TABLE IF NOT EXISTS analysis.strategy_eval_outbox (
  user_id text NOT NULL, strategy_id text NOT NULL, symbol text NOT NULL, bar_date date NOT NULL,
  kind text NOT NULL CHECK (kind IN ('entry','exit')), fingerprint text NOT NULL,
  bar_time timestamptz NOT NULL, conviction double precision NOT NULL,
  state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','suppressed')),
  created_at timestamptz NOT NULL DEFAULT now(), drained_at timestamptz NULL,
  CHECK ((state = 'pending') = (drained_at IS NULL)),
  PRIMARY KEY (user_id, strategy_id, symbol, bar_date, kind));
CREATE INDEX IF NOT EXISTS idx_strategy_eval_outbox_pending ON analysis.strategy_eval_outbox (created_at) WHERE state='pending';
CREATE TABLE IF NOT EXISTS analysis.evaluation_parity (
  session_date date PRIMARY KEY, report jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now());
```

- The down migration drops all five tables.
- **Rollback order:** set `pipeline.evaluation_enabled=false`, wait until no `evaluation.*` job is unfinished (handlers succeed at once when the switch is off), then roll back the code and run the down migration. Unfinished `evaluation.*` rows left behind are never pruned and would inflate the ready-depth gauges.
- No foreign keys and no job-table text (368 D-7).
- Trade-off: two result indexes besides the primary key, for the prior-state read and retention.

### 10. Config and fixed invariants

**Keys** (config migration `063`, namespace-relative, staging and production):

| Key | Type | Default | Reader |
|---|---|---|---|
| `analysis.pipeline.evaluation_enabled` | bool | `true` (`get_bool(…, default=True)`) | `JobGraphSettings.evaluation_enabled()` |
| `analysis.projection.read_source` | string | `legacy` (`legacy`\|`projection`; any other value reads `legacy`) | `servicer._read_source()`; its description carries the §6 differences |

**Operator-signed invariants:**
- passes 3 and spacing 30 min (D-13);
- pass budget 60 min (D-17);
- ensure window 7 d, and a 14 d horizon for the skipped-session WARN (D-17);
- window 400 d (D-11), benchmark window = the primary window (D-24);
- no concurrency cap (D-27);
- parity detail bound 100 and tolerance 1e-9 (D-22);
- retention 7 d / 30 d (FR-12);
- close rounds 3 (D-26).

**Implementation constants, signed as one item:**
- `EVAL_ATTEMPTS_PER_PASS` 2, `WORK_BUDGET` 600 s, shard 500;
- timeouts: `GetBars` / `ComputeIndicator` / `GetFormula` 30 s, `GetSectorAsOf` 10 s, `ExecuteFormula` none;
- DB budgets: 5 s (ensure, run, shard), 10 s (symbol blocks, dispatch), 30 s (close, retention, parity);
- ensure: period 60 s, data-stage-running freshness 3 h, skip-log age 4 h;
- close: block 5,000, self-stop 300 s;
- parity: budget 300 s, page 5,000;
- retention: batch 5,000, 120 s;
- dispatch: batch 1,000, 120 s;
- benchmark cache: 64 entries, LRU.

### 11. Telemetry and logs

All instruments carry `host.provider`; none carries an identifier label. No new loop name.

| Instrument | Labels |
|---|---|
| `analysis.evaluation.strategies` | `outcome` ok\|formula_unreadable\|evaluation_failed\|defect\|data_unavailable\|deferred\|unrun |
| `analysis.evaluation.symbols` | `outcome` complete\|incomplete\|superseded\|over_budget\|yielded\|disabled |
| `analysis.evaluation.indicator_calls` | `kind` builtin\|builtin_memo_hit\|formula\|formula_memo_hit\|get_formula |
| `analysis.evaluation.formula_call.duration` (s) | none (the shadow metric for spawn time) |
| `analysis.evaluation.sector_unconfigured` | none |
| `analysis.evaluation.outbox` | `state` |
| `analysis.evaluation.parity` | `aspect`, `result` |
| `analysis.evaluation.run_drain` (s) | none |
| gauge `analysis.pipeline.dead_tuple_ratio` | none |

- **Drain** = `last_job_finished_at` (the max `finished_at` over the symbol jobs of the run's passes) − `min(symbol_bar.created_at)` for S. It is recorded once, by the instance whose done compare-and-set matched.
- **Dead-tuple ratio** = `n_dead_tup / n_live_tup` for `analysis.pipeline_jobs`, read in `stats_step` (`job_graph.py:766`).
- **Logs:**
  - INFO: `evaluation pass started`, `evaluation run done`, `evaluation job superseded`, `evaluation parity report`;
  - WARN: `evaluation skipped: data stage run not done`, `evaluation skipped: data stage run outside the window`, `evaluation run abandoned`, `evaluation run done with unevaluated symbols`, `evaluation run not closed`, `evaluation parity not written`, `evaluation parity mismatch`, the sector-unconfigured notice;
  - ERROR: a defect inside a strategy body.

### 12. Proto and marketdata changes (additive)

```proto
message GetBarsRequest { …  bool stored_only = 6; }        // D-9
message GetSectorAsOfRequest { …  bool stored_only = 3; }  // D-29
```

- **`GetBars`** with the flag set skips `markWarmIfServable` (`services/xstockstrat-marketdata/internal/service/marketdata_service.go:301`) and the live-fetch block (`:355-370`).
- **`GetSectorAsOf`** with the flag set skips `markClassDemand` (`classification_service.go:137`).
- With the flag unset, both are byte-identical to today.
- `buf breaking` passes.

### 13. Identity

- Marketdata calls use `SYSTEM_READ_META` + trace; indicators calls use `owner_metadata(user)` + trace. One trace per attempt.
- The parity job's watchlist drains use 368 §16's per-owner identity (`owner_metadata(user)`) through `universe_reads.py`.
- The ensure and the other database-only jobs make no RPC.
- `tests/test_owner_header_guard.py` gains the symbol and parity jobs.

### 14. Changes to the 367/368 runtime and shared analysis code

Each change preserves existing callers' behaviour.

| Change | Pinning |
|---|---|
| A second `ensures` entry; `JobGraphSettings.evaluation_enabled()`; `build_registry(…, indicators=None)` registers the seven kinds only when given, and `EvaluationEnsure` is added to `ensures` only when the kinds are registered; `PipelineJobsRepository.count_by_run` (additive); dead-tuple gauge | `test_job_graph_*`, `test_job_handler_contract.py`; claim SQL unchanged |
| `trace_rule` extracted from `evaluate_conditions_traced` | `test_evaluator_traced.py`, `test_unreadable_formula.py`, `test_readiness*.py` |
| `resolve_cooldown_days` moved to `cooldown.py`, adopted by the live loop | `test_live_loop.py` |
| Module-level `list_active_for_owners(conn, user_ids)` | additive |
| `_read_source` plus an early branch in two RPCs | under `legacy` the bodies are unchanged (@AC-15) |
| The two marketdata flags | Go tests, plus the existing `GetBars` source guard (`services/xstockstrat-marketdata/internal/service/marketdata_service_test.go:1259`), kept passing by wrapping the call in `if !req.GetStoredOnly()` |
| `_LIST_BY_RUN_SQL` (`app/repositories/pipeline_jobs.py:165-167`) also selects `finished_at` (an additive key; existing callers ignore it) | `test_job_graph_*` plus one new assertion |

- No evaluator keyword is added (D-20).
- No live-loop loader is changed (D-18).

### 15. Load and timing

All figures are estimates unless stated otherwise. Symbols: c = `pipeline.worker_concurrency` (4), m = `sandbox.max_concurrent` (4 on DigitalOcean, 24 on homelab), t_spawn = one sandbox spawn, t_b = a symbol job's time excluding spawns.

**Sizes.**
- Benchmark-only symbols (368 D-68) add nothing to N, pairs or rows; they are read only as benchmark bars, through the 64-entry cache.
- Pairs = Σ_u |U_u ∪ Y|, where Y is the system-scope set, which counts once per snapshotted owner (D-4). Rows = Σ pairs × active strategies.
- **Today:** ≈ 1k symbols (368 §14's 1k column) → ≈ 10k rows per session.
- **D-13 ceiling:** ≈ 10k symbols → ≈ 100k rows per session.
- Formula spawns F = Σ rows of the owner-distinct technical-formula requests + Σ fundamentals-formula rows × executed epochs. Epochs are about 5–6 filing epochs in 400 days (`evaluator.py:609-639`).
- **F (no memo savings assumed):** ≈ 56k at the ceiling (30% of rows with one technical formula, plus ≈ 5% with a fundamentals formula × ≈ 5 epochs), and ≈ 5.6k today.

**Drain** ≈ (N × t_b + F × t_spawn) / c when m ≥ c. The sandbox-bound part alone is F × t_spawn / min(c, m). With t_b ≈ 1 s:

| | t_spawn 0.5 s | t_spawn 1 s |
|---|---|---|
| Today, sandbox part | 12 min | 23 min |
| Today, total | ≈ 16 min | ≈ 28 min (pass 1) |
| Ceiling, sandbox part | 117 min | 233 min |
| Ceiling, total | ≈ 159 min | ≈ 275 min |

- **Pass capacity:** 3 × 60 min = 180 min of start window. Passes run back to back under load.
- **Above capacity** (ceiling at 1 s): about 35% of slot time spills. Pass-3 jobs that start after minute 60 write `deferred{budget}` rows: loud, counted and queryable. The HELD lane is claimed first.
- **m < c** (for example m = 2): the sandbox part doubles. **m > c** (homelab, 24): the drain is bound by c.

**Sandbox share.**
- Each job has at most one indicators call in flight, so evaluation holds at most c of m slots. At DigitalOcean's c = m it can hold all of them for the whole drain.
- Interactive formula calls then wait ≈ (c / m + 1) × t_spawn ≤ 2 t_spawn, assuming FIFO.
- **Implementation-spec gate:** measure t_spawn on DigitalOcean and homelab before enabling. The shadow metric is `formula_call.duration` with `indicators.sandbox.queue_wait`.
- The legacy readiness materializer (`readiness_materializer.refresh_hour_utc` 0, enabled by default false) fires at 00:00 UTC = 19:00/20:00 New York, inside a ceiling drain. If an operator enables it, it competes for the sandbox and marketdata.

**Next session's data stage.**
- `done_at` ≤ data done + ≈ 3 h 40 m, and closing adds ≤ 20 s. The next close is ≥ 24 h away.
- After a backlog, the §2 step-3 gate stops new passes, so at most one running pass (≤ 72 min) overlaps.

**Other loads:**
- ≈ 2.1 handler DB blocks per job, ≈ 21k per session at the ceiling;
- marketdata: ≤ c stored reads in flight against its 2-connection pool (368 §19);
- rows ≈ 28/s at the ceiling drain;
- vacuum: ≈ 100k deletes a day, ≈ 14% dead, within default autovacuum.

### 16. Seam for program features 4 and 5

**Feature 4 gets:**
- immutable rows with `state_source` (seed the first bar without alerting);
- outbox rows with a derivable delivery key and a `suppressed` state;
- the read switch and its parity tests;
- parity rows and run ids.

It must tolerate late outbox rows for an older bar (§4).

**Feature 5 may insert rows for an already-evaluated bar under a new fingerprint, with these constraints:**
- it takes the `evaluation_symbols` row lock;
- it respects the run-done guard, or its own guard;
- it inserts no outbox row for an already-evaluated bar: the canonical row owns that bar's transition, and its outbox row may already be pruned;
- it never changes prior state, which comes from the canonical row (§4).

### 17. Spec and scenario amendments (IDs append-only)

The amended text is `product-spec.md` (FR-1 to FR-13) and `acceptance.feature` (@AC-1 to @AC-71). This section does not restate them.

- **Requirements:** FR-1 to FR-12 are amended in place; FR-13 (retry passes and run completion) is new.
- **Scenarios:** @AC-1 to @AC-30 are amended in place or retagged; @AC-31 to @AC-71 are new. Every scenario carries its `@FR` tags, and every requirement has at least one scenario.
- **Affected services:** marketdata is added. **Proto:** two additive fields. **Config:** two keys; every other value is a signed constant (§10).
- **C-16.** Under `legacy`, no promoted scenario changes. The recon CHANGE list belongs to feature 4.

### 18. Affected services and touchpoints

- **analysis:** kinds, ensure, tables `033`, read branch, telemetry.
- **config:** `063`, two keys.
- **marketdata:** two flags (proto + Go).
- **indicators:** called with no change.
- **Edges:** analysis → marketdata, indicators, portfolio (parity drain), all existing. No new env var or port.

### 19. Test strategy

- **Symbol handler with fakes:** @AC-4, 5, 7, 10, 13, 27, 28, 32–37, 46–50, 60, 62–64.
- **`real_pg`:**
  - @AC-1, 2, 3, 6, 8, 9, 11, 12, 14, 21, 22, 23, 26, 30, 31, 38–43, 53, 58, 59, 61, 65, 67, 70, 71;
  - the prior-state, read and closing SQL;
  - two concurrent writers under the marker lock (only one outbox row);
  - two concurrent closing attempts.
- **Read path** (`real_pg` + servicer): @AC-15, 16, 17, 24, 25, 51, 52, 54, 69.
- **Parity job** (`real_pg`): @AC-18, 19, 29, 55, 56, 57, 66, 68.
- **Ensure** with `virtual_time` (@AC-20), including a crash between a row change and its enqueue (the job exists because both are one transaction) and a missing close-job row (re-enqueued).
- **Contract test** over `app/jobs/`, plus the helper-import test.
- **Descriptor and behavioural parity** (§6).
- **`real_live_loop`** (`tests/conftest.py:96`) agreement on identical final bars.
- **Go tests** for both flags (@AC-44, 45).
- **Shared bar fixture** `tests/fixtures/bars.py`, cataloged (C-13).

### 20. Assumptions and open risks

- 368 lands as designed: `ensures`, `SYSTEM_READ_META` in `app/identity.py`, `universe_reads.py`, the `data_stage_*` and `symbol_bar` tables with `created_at`.
- `ResizableLimiter` is roughly FIFO. t_spawn and t_b are unmeasured (§15 gate).
- Daily bars are stamped near New York midnight. The readiness-parity window check relies on this for a legacy row computed before `day_end`.
- A memoized indicators response is not mutated by `align_indicator_points`; a test pins this.
- **Strongest risk:** sandbox contention. At DigitalOcean's c = m = 4, evaluation can hold every spawn slot for the whole drain. If t_spawn is 1 s or more, interactive formula reads and backtests slow for hours, and ceiling-sized sessions spill `deferred{budget}` rows. The only lever is `worker_concurrency`, which also slows the data stage.

## Rejected Alternatives

- `R-1` Serve `ListOpportunities` from the projection in this feature — rejected because: Opportunities are universe membership with fields derived from signals, positions, the deny list and grades; storing them all would bring that compute into the evaluation job. Operator chose D-1.
- `R-2` No read path at all in this feature — rejected because: Reads would switch at cutover untested in shadow. Operator chose D-1.
- `R-3` Read bars through the existing warming RPCs and accept the warm set growing to the whole universe — rejected because: Continuous vendor polling of every universe symbol, competing with 368's post-close fetch. Operator chose D-2.
- `R-4` Add a per-pair decision log to the live loop for exact parity — rejected because: Changes the live loop's hot path, against FR-11. Operator chose D-3.
- `R-5` Evaluate per pass, as bar records appear, with a new lower lane — rejected because: Changes the 367 claim order and risks 368's 30-minute pass budget; held evaluation jobs would tie with held data jobs.
- `R-6` The 368 data job enqueues or parks on evaluation jobs — rejected because: A data job has no children (368 D-30) and a handler cannot enqueue (`tests/test_job_handler_contract.py:58-70`).
- `R-7` Store readiness only for watchlist-bound or requested pairs — rejected because: Contradicts D-1's pure read for `EvaluateReadiness` on any symbol and saves little.
- `R-8` Compute at read time when the projection has no row — rejected because: Breaks the pure-read requirement (FR-8).
- `R-9` No retry passes: accept a lost session in shadow and design recovery at cutover — rejected because: Cutover would then change the trigger and the job keys. Operator chose D-13.
- `R-10` One result row per user, strategy, symbol and bar, with the fingerprint as an attribute — rejected because: An edit stays pending until the next bar and feature 5 would overwrite immutable rows. Operator chose D-14.
- `R-11` Evaluate with the current fundamentals snapshot and current sector, like the live loop — rejected because: Spends vendor quota or marks the whole universe warm, and a late job sees later data. Operator chose D-15.
- `R-12` One evaluation job per user and symbol — rejected because: About ten times the bar reads and jobs at the ceiling and no reuse of built-ins across users. Operator chose D-16.
- `R-13` Waive the explicit `deferred` row for jobs that never ran — rejected because: Operator chose the closing job (D-26).
- `R-14` Cap evaluation at half the sandbox through a per-kind claim cap — rejected because: Changes feature 367's claim query and doubles the drain before the start-up time is measured. Operator chose D-27.
- `R-15` Under the projection source, show an edited strategy as unknown until the next bar — rejected because: Hides readiness for up to three days after any edit. Operator chose D-28.
- `R-16` An outbox primary key without the kind — rejected because: Operator declined P-1; the one-transition rule is enforced by the writer (D-31).
- `R-17` Evaluation's sector lookups create classification demand — rejected because: Would drive vendor classification fetches for the whole universe. Operator chose D-29.

## Open Risks

- [ ] Sandbox contention: evaluation can hold every indicators sandbox process for the whole drain, and the process start-up time is unmeasured — a measurement gate in the implementation spec and a shadow-run metric; the levers are `pipeline.worker_concurrency` and the sandbox size (D-27).
- [ ] At the sizing ceiling the formula work may exceed three 60-minute passes; the overflow shows as `deferred` rows with reason `budget` every session — watched through the strategies counter; revisit with the measured start-up time.
- [ ] The parity report cannot separate an intraday live-loop trigger from a genuine disagreement, and live state is re-seeded at every analysis restart; it shows agreement on the final bar for state-aligned pairs only (D-22) — the cutover decision in program feature 4 must weigh it that way.
- [ ] Under the projection source the readiness RPCs differ from legacy by design for fundamentals and sector-override strategies (point-in-time inputs), for formulas the owner may not read, for intraday reads, and for a strategy edited after its bar (D-15, D-19, D-28) — listed in the key's description; the signed scenario changes belong to program feature 4.
- [ ] Rule-implied positions and replay semantics are preserved from the live loop (D-7): an exit can be recorded for a pair the user never held — a cutover concern, flagged in the seam (§16).
- [ ] Benchmark coverage depends on the amendment to feature 368 (D-37): its universe stores every active strategy's benchmark symbol under the reserved list name `benchmark`, which U(S) excludes (368 D-68). A benchmark added to a strategy after the session's snapshot is not covered for that session; its strategies defer and end as `deferred{rpc}` rows for that session only (D-34).
- [ ] Readiness parity is normally comparable only for legacy rows computed between the bar record and New York midnight following S; readiness evidence therefore accrues slowly, and the report states the `not_comparable{window}` count (D-22).
- [ ] A parity job that ran while the switch was off, or died, leaves the session without a report; it is visible only through the `evaluation parity not written` WARN.
- [ ] A run that exhausts 3 close rounds is never closed and gets no parity report; it is visible only through the `evaluation run not closed` WARN.
- [ ] A session whose data-stage run never completes, or completes more than 7 days late, is never evaluated; position state continues from the next evaluated bar (D-17).
- [ ] Depends on feature 368 landing as designed (the `ensures` hook, the snapshot, bar record and run-row tables, the shared universe reads) — re-ground at `/sdd-spec` once 368's code exists.
- [ ] Result rows keep every transition row and the latest row of departed pairs; growth per year is stated in §15 — revisit retention if the shared database tightens.

## Constitution Rules Touched

- `C-03` / PLAT-4 — honored by: indicators calls carry the real owner through `owner_metadata`; marketdata calls carry the system-read identity; each attempt has a fresh trace id (§13). A `system`-owned strategy is never evaluated.
- `C-04` — honored by: the two new proto fields are booleans; closed sets in the new tables are CHECK-constrained text, as in the existing analysis tables.
- `C-05` — honored by: two keys in namespace `analysis`, stored namespace-relative, seeded by config `063` in both environments (§10).
- `C-07` — honored by: analysis `033` and config `063`, each after feature 368's, numbers re-derived at execute time.
- `C-08` / `P-06` — honored by: the test strategy of §19, each service change landing with its failing-first test.
- `C-09` — honored by: additive proto only (`GetBarsRequest.stored_only`, `GetSectorAsOfRequest.stored_only`); `buf lint`, `buf breaking`, `./scripts/buf-gen.sh`.
- `C-10` — honored by: the projection read is pinned by a descriptor-coverage test per RPC and a value-equality test on the input-equivalent subset (D-23); the documented differences are listed (§6).
- `C-11` / `P-03` — honored by: assumptions listed in §20; every product fork decided by the operator at a gate and recorded in context.md.
- `C-13` — honored by: a shared bar builder joins the analysis fixture home instead of another local copy (§19).
- `C-14` — honored by: Consumer Surface stays "None"; no alert, no ledger event; reads are legacy by default.
- `C-15` — honored by: §17 gives every amended and new scenario with its `@FR` tags.
- `C-16` — honored by: see Business Rules Touched; no promoted scenario changes while the read source is `legacy`.
- `C-18` — honored by: one scoring path (D-6); no evaluator parameter added (D-20); no concurrency cap before measurement (D-27); no opportunity projection (D-1); a dispatcher job instead of a loop (D-8).
- `P-01` / `P-02` — honored by: the orchestrator wrote every file and mediated every round.
- `P-04` / `P-05` — honored by: each gate decision recorded in context.md and debate.md as it was taken.
- `F-01` — honored by: no applied migration is edited.
- `F-04` — honored by: every path and symbol comes from recon or a verified round; new files are named as new; feature 368's symbols are cited from its design.
- `F-06` — honored by: no new database pool; handlers use `job.db`, the ensure and the read path use the service pool (§15).
- `F-07` — honored by: tunables are config keys; other constants are fixed invariants listed in §10 for the operator's sign-off.
- `F-11` — honored by: no Floor breach was flagged in any round.

## Business Rules Touched (C-16)

- PRESERVE `@AC-1..@AC-18 @feature-367` (`services/xstockstrat-analysis/acceptance/pipeline-job-graph.feature`) — not regressed by: evaluation adds job kinds inside the existing contract; no handler returns a `Verdict`.
- EXTEND `@FR-2 @regression @feature-367`, `@AC-4 @feature-259`, `@FR-8 @regression @feature-367`, `@AC-2 @AC-3 @AC-18 @feature-337` — new case added: no new boot task or loop name; every new instrument carries `host.provider`.
- EXTEND `@FR-9 @regression @feature-367` (`services/xstockstrat-config/acceptance/pipeline-job-graph.feature`), `@AC-14 @feature-295` — new case added: `pipeline.evaluation_enabled` and `projection.read_source` seeded in both environments.
- PRESERVE `@AC-1 @AC-3 @AC-4 @AC-5 @feature-327`, `@AC-2 @feature-327` (`.../fix-analysis-evidence-dry.feature`) — not regressed by: the fingerprint functions are reused unchanged; the live-enabled selection is untouched and "all active" is a separate read.
- PRESERVE `@AC-1 @AC-2 @AC-3 @AC-8 @feature-262` (`.../fix-analysis-owner-scope.feature`) — not regressed by: per-strategy isolation is total (D-21); the job writes no live-loop state (D-7).
- PRESERVE `@AC-8 @AC-16 @AC-17 @feature-225`, `@AC-2 @feature-313`, indicators `@AC-1 @AC-2 @AC-10 @feature-225` — not regressed by: `owner_metadata` for every indicators call; ownerless and `system` units are not evaluated.
- PRESERVE indicators `@AC-2 @feature-228`, `@AC-1 @feature-300`, `@AC-1 @AC-3 @feature-310` — not regressed by: a refused or killed formula becomes one strategy's failure row.
- PRESERVE `@AC-1 @AC-9 @AC-15 @AC-16 @AC-18 @AC-21 @feature-289` (`.../opportunity-compute-robustness.feature`) — not regressed by: unreadable stays distinct from unavailable in the stored row (D-19).
- EXTEND `@AC-1 @AC-3 @feature-308`, `@AC-1 @feature-245` — new case added: isolation per strategy and per user inside a symbol job.
- PRESERVE `@AC-6 @AC-8 @AC-9 @AC-13 @feature-215` (`.../block-fundamentals-strategy-on-etf.feature`) — not regressed by: the fundamentals guard is applied with point-in-time inputs; an outage defers and is never stored as absence (D-18).
- PRESERVE `@AC-2 @feature-168`, `@AC-1 @AC-2 @feature-186`, `@AC-1 @feature-193` — not regressed by: the legacy blend-universe rule is unchanged for the live loop and opportunities; the projection evaluates the strategy on every universe symbol and parity reports the extra pairs separately (D-12).
- PRESERVE `@AC-4 @AC-7 @feature-242` — not regressed by: the new path sends nothing.
- PRESERVE `@AC-2 @feature-293`, `@AC-9 @feature-244`, `@AC-15 @AC-16 @AC-51 @feature-294` — not regressed by: the live loop's code, counters and cadence are untouched; parity only reads its cooldown rows (D-3).
- EXTEND `@AC-1..@AC-7 @feature-356` — new case added: the held flag comes from feature 368's snapshot, which uses the same drain.
- PRESERVE `@AC-4 @feature-185`, `@AC-6 @feature-176`, `@AC-23 @feature-295` — not regressed by: evaluation's reads use none of the interactive or materializer semaphores, no executor thread (D-5), and `owner_metadata` per call. Indicators sandbox queueing (about 2 sandbox start-up times per interactive formula call during the drain, §15) is a performance effect no scenario covers, accepted by the operator (D-27) and listed in Open Risks.
- PRESERVE `@AC-7 @AC-41 @AC-42 @feature-294` (`docs/sdd/business-rules/platform.feature`) — not regressed by: no new loop name; no user, symbol or strategy label.
- PRESERVE `@AC-1 @AC-4 @feature-244`, `@AC-27 @feature-295`, `@AC-4 @feature-279`, `@AC-1 @AC-4 @feature-227` — not regressed by: config getters, routing and read deadlines are unchanged.
- Read-path scenarios of features 131, 177, 180, 181, 185, 187, 190, 191, 199, 200, 289, 365 and 366 are untouched while the source is `legacy`; the ones the projection source would change are listed in recon.md and belong to program feature 4 as signed CHANGE rows.
