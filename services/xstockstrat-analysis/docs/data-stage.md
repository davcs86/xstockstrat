# Symbol data stage (feature 368)

A daily stage on the pipeline job graph (`pipeline-jobs.md`). After each NYSE close it snapshots the
symbol universe and runs one data job per symbol: the session's daily bar and any unconfirmed
history are fetched through marketdata, filings are refreshed on a schedule, and a durable coverage
verdict and bar record are written per symbol. Feature 369 evaluates from those records. The stage
is internal: it emits no notify alert and changes no analysis RPC response.

Code: `app/jobs/data_stage.py` (the four handlers), `app/engine/data_stage_ensure.py` (the daily
ensure), analysis migration `032_symbol_data_stage`.

## Runs, passes and job kinds

Session S becomes one **run** row in `analysis.data_stage_runs`. A run has up to 4 **passes**; a
pass is a three-level job tree with epoch `S#p` and run id `data_stage:S#p`. The morning after a
finished run one **finality job** re-fetches a sample of covered symbols.

| Kind | Subject | Epoch | Run id | Lane | Children | Ends |
|---|---|---|---|---|---|---|
| `data_stage.universe` | `global` | `S#p` | `data_stage:S#p` | HELD | shards | `succeeded`; `blocked` if a shard is blocked |
| `data_stage.shard` | `str(k)` | `S#p` | inherited | inherited | data jobs | `succeeded`; `blocked` if a child failed or died |
| `data_stage.symbol` | symbol | `S#p` | inherited | HELD if any user holds it, else WATCHLIST | none | `succeeded`, also on a fetch failure, the budget or a superseded pass; `failed`/`dead` only for real defects |
| `data_stage.finality` | `global` | `S` | `data_stage_finality:S` | WATCHLIST | none | `succeeded`; `failed`/`dead` only for real defects |

A shard is a slice of 500 snapshot symbols (ordered by symbol), minus the symbols that already have
a coverage row for S.

## The run row and the ensure

`DataStageEnsure.tick` runs on every worker maintenance tick (every 5 s, only while
`analysis.pipeline.worker_enabled` is true). Each tick, in order:

1. **Ask** marketdata `GetLastClosedSession` at most once a minute (2 s timeout). A failure logs
   one WARN `data stage: calendar ask failed` and keeps the cached answer; with no answer yet,
   nothing happens.
2. **Run row.** With the switch on and the local clock past `closed_at + delay`, insert the row in
   one transaction whose gate is the database clock (`now() >= closed_at + delay`). The delay
   (`analysis.pipeline.data_stage_delay_minutes`, default 30) is frozen on the row; changing the key
   later does not move a run already created.
3. **Done** → the finality step (below), then stop.
4. **Enqueue** the pass's universe job (idempotent on its key; a restart repeats it as a no-op).
5. **Pass check**, at most once a minute starting on the tick of the enqueue: the pass's jobs by
   run id. No job rows → enqueue again on the next tick (a pass with no job rows is never treated
   as finished). Any job not finished → stop.
6. **Pending** means the snapshot marker (`data_stage_users` rows for S) is absent, or a snapshot
   symbol of S has no coverage row.
7. Nothing pending, or pass 4 → mark the run done (whatever the switch says); INFO
   `data stage run done`.
8. Pending and pass < 4 → with the switch on, advance the pass once 30 minutes have passed since
   `pass_created_at` (database clock); INFO `data stage pass started`.

Every compare-and-set that matches no row re-reads the row (another instance advanced or finished
the run). The caches are process state the database rebuilds.

- **Missed session.** If analysis is down across `closed_at + delay`, the session gets no run.
- **Abandoned run.** If S moves on while a run is not done, the old row keeps `done_at` NULL, gets no
  further pass and no finality check, and the jobs it already created still run.
- **Kill switch** `analysis.pipeline.data_stage_enabled = false`: no run, pass or job is created
  (the universe job of a pass already enqueued also skips at round 0); jobs already running finish;
  a run with nothing pending is still marked done.

## Bar verdicts, fetch failures and the pass budget

Each data job makes the final call `BackfillBars([sym], 1D, [day_start, day_end], return_bars=true)`,
reads coverage, and, only when a pre-session gap is not yet confirmed, a history call from the
earliest such gap to `day_start − 1 s` and a second coverage read.

| Final call | Latest bar = S | Unconfirmed pre-S gap | Verdict |
|---|---|---|---|
| written | yes | none | `covered` + a bar record |
| written | yes | some (history `SKIPPED`) | `no_vendor_data` |
| written | no | – | `no_vendor_data` + WARN `data stage: final bar written but not stored` |
| `EMPTY` / `SKIPPED` | – | – | `no_vendor_data` |

A third verdict, `fetch_failed`, is written only on pass 4, with a reason:

- `rpc` — a gRPC error from `BackfillBars` or `GetDataCoverage` (any code but `INVALID_ARGUMENT`,
  which is a defect and fails the job);
- `symbol` — a per-symbol `FAILED` outcome;
- `budget` — the attempt began more than 30 minutes after its pass was created (database clock);
  no call is made.

On attempt 1 an `rpc`/`symbol` failure is retried by the job graph; on attempt 2 (or on `budget`
at any attempt) passes 1–3 count `fetch_deferred{reason}` and leave the symbol pending for the next
pass, and pass 4 records `fetch_failed`. A `fetch_failed` row has no bar record, hole row or filings
call. Above about 21,800 symbols a day on the 200-requests-a-minute vendor plan the budget is the
limit: watch `fetch_deferred{reason=budget}`; the levers are `pipeline.worker_concurrency` and the
vendor plan.

A job whose pass is no longer the run's pass, or whose run is done, is **superseded**: INFO
`data stage job superseded`, no call, no write. The check is repeated under a row lock in the write
block, so no data-stage job creates a coverage or bar record for S after the run is done.

## Fundamentals

`GetHistoricalFundamentals(sym, range_start = S − 190 d)` (an unranged one-row read when the page is
empty) gives the newest stored period P:

- read error → `unavailable`; P ≥ S − 190 d → `fresh`; older → `stale`; nothing stored →
  `unavailable`.

The filings check (`BackfillFundamentals([sym])`, 120 s, bounded at 160 s, no ledger event) runs only
on a `covered` or `no_vendor_data` verdict, when `analysis.symbol_filings_check.next_check_on ≤ S`.
Each symbol's checks fall on one weekday, `crc32(symbol) % 5` (0 = Monday … 4 = Friday). The next
check is P + 105 d when fresh and not overdue; S + 7 d when overdue, stale, on an error or when
disabled; S + 28 d when nothing is stored; a symbol with no row starts at P + 105 d (or S).

EDGAR is the default fundamentals snapshot source (`marketdata.fundamentals.snapshot_source`,
seeded default `edgar`; a stored `vendor` value keeps serving vendor until an operator changes it).

## Finality check

The data job stores the vendor's session bar (open, high, low, close, volume) on `symbol_bar`. The
next morning, at `closed_at + 16 h` (08:00 New York; Friday's runs Saturday) or at done if later,
the ensure enqueues one finality job per done run. It samples 50 covered symbols
(`ORDER BY md5(symbol || S)`: the same set on a replay, a different set each session), re-fetches
each with `BackfillBars(return_bars=true)` (30 s per call, 300 s for the job) and writes one row per
symbol to `analysis.data_stage_finality`:

| Result | Rule |
|---|---|
| `match` | every price within 1e-6 relative and volume within 1% |
| `adjusted` | close ratio r ≠ 1, open/high/low each within 0.011 + 1e-4·new of r × captured, and volume unchanged (a dividend) or inverse to r within 1% (a split) |
| `drift` | anything else (a captured price of 0 matches only on exact equality) |
| `unavailable` | the re-fetch gave no single bar of the session (gRPC error, `FAILED`/`EMPTY`/`SKIPPED`, or the job budget expired first) |

It changes no verdict, coverage or bar record, emits no notify alert, and re-fetching overwrites
marketdata's stored bar for the sampled symbols only. Each `drift` row logs WARN
`data stage finality drift` with both value sets; a job whose rows are all `unavailable` logs one
WARN `data stage finality unavailable`.

**When drift is reported:**

1. Read the drifted rows beside what the stage captured:

   ```sql
   SELECT f.*, b.open, b.high, b.low, b.close, b.volume
     FROM analysis.data_stage_finality f
     JOIN analysis.symbol_bar b USING (symbol, session_date)
    WHERE f.session_date = '<S>' AND f.result = 'drift';
   ```

2. If drift recurs, raise `analysis.pipeline.data_stage_delay_minutes` (for example 30 → 60).

**Grafana alert rule** (created by hand at launch; it is not provisioned in `packages/otel`):

- condition: `increase(analysis.data_stage.finality{result="drift"}) > 0` — the OTel counter
  `analysis.data_stage.finality`, labelled `result`; in Prometheus form
  `analysis_data_stage_finality_total{result="drift"}`;
- it fires on the first drifted row; the response is the procedure above.

## Hole visibility

A confirmed interior hole is stored in `analysis.symbol_bar_hole`; one longer than 30 days logs WARN
`data stage: long hole confirmed` and counts `holes_confirmed{kind=long}`. Find covered symbols with
thin history:

```sql
SELECT symbol, bars_in_window, confirmed_gaps
  FROM analysis.symbol_coverage
 WHERE session_date = '<S>' AND bar_verdict = 'covered' AND bars_in_window < 400;
```

To make the next run re-check a symbol's holes:
`DELETE FROM analysis.symbol_bar_hole WHERE symbol = '<X>';`. Never delete `symbol_bar` rows by hand.

## Tables and retention

| Table | One row per | Retention |
|---|---|---|
| `data_stage_runs` | session | below S − max(30, `pipeline.retention_days`) |
| `data_stage_users` | session × snapshotted user (the marker) | same |
| `data_stage_universe` | session × user × symbol | same |
| `data_stage_signals` | session × user × symbol (best active signal; feature 385) | same |
| `data_stage_bindings` | session × user × watchlist (symbol, strategy) binding (feature 385) | same |
| `symbol_coverage` | symbol × session | same |
| `symbol_bar` | covered symbol × session | same |
| `data_stage_finality` | sampled symbol × session | same |
| `symbol_bar_hole` | confirmed hole run | `last_session` < S − 730 d |
| `symbol_filings_check` | symbol | `next_check_on` < S − 365 d |

Retention runs in the universe job of pass 1, in batches of 5,000, stopping after 120 s. The
universe snapshot stores the system-scope signal symbols under `system` and every active strategy's
benchmark symbol once under the reserved list name `benchmark` (held false). `benchmark` is not an
identity: it has no `data_stage_users` row, so a query that joins `data_stage_users` excludes it.
The migration has no foreign key and no job-table reference.

Feature 385 (migration `034`): the universe job also folds each owner's (and the system scope's)
active signals into `data_stage_signals` (best conviction, its direction and headline, and whether
the fundamentals signal source is among them) and the owner's watchlist bindings into
`data_stage_bindings`. They are written, in chunks, before the `data_stage_users` marker of the same
attempt, so a snapshotted user always has them. A signal drain that hits its page cap, or a system
drain that fails on the last attempt, is soft-truncated: the folded prefix is kept and the row carries
`data_stage_users.signals_truncated = true` (the system row stays snapshotted, its symbol set kept).

## Telemetry

No symbol, user or run labels.

| Instrument | Labels | Recorded when |
|---|---|---|
| `analysis.data_stage.symbols` | `verdict` covered\|no_vendor_data\|fetch_failed | a coverage row is inserted |
| `analysis.data_stage.fundamentals` | `state` fresh\|stale\|unavailable | a coverage row is inserted |
| `analysis.data_stage.backfills` | `kind` history\|final, `outcome` | a coverage row is inserted |
| `analysis.data_stage.filings` | `outcome` | a filings call was committed |
| `analysis.data_stage.snapshot_users` | `outcome` ok\|failed | after the marker block |
| `analysis.data_stage.signal_snapshot` | `outcome` ok\|truncated\|failed | per owner, after the users commit |
| `analysis.data_stage.holes_confirmed` | `kind` short\|long | per hole run written |
| `analysis.data_stage.fetch_deferred` | `reason` rpc\|symbol\|budget | a pass 1–3 defer |
| `analysis.data_stage.finality` | `result` match\|drift\|adjusted\|unavailable | a finality row is committed |

Logs — INFO: `data stage pass started`, `data stage run done`, `data stage job superseded`,
`data stage disabled; session S pass p skipped`. WARN: `data stage finality drift`,
`data stage finality unavailable`, `data stage: long hole confirmed`,
`data stage: final bar written but not stored`. The authoritative counts are SQL on the tables.

## Seam for feature 369

369 may rely on:

- at most one bar record per (symbol, S), inserted once together with `covered`;
- an immutable snapshot whose `data_stage_users` rows name the users not snapshotted;
- rows under `benchmark`: every active strategy's benchmark symbol at snapshot time;
- **run done** = `SELECT done_at IS NOT NULL FROM analysis.data_stage_runs WHERE session_date = $S`,
  after which no data-stage job creates a coverage or bar record for S;
- `bar_verdict`, which tells `fetch_failed` from `no_vendor_data`.

369 must not assume:

- that a benchmark added after the session's snapshot has a bar record for that session;
- that done implies a snapshot exists (the universe job may have died in every pass);
- that every snapshot symbol gets a record, or that a `fetch_failed` symbol ever gets one for that
  session;
- that stored OHLC never changes: the captured columns are what the vendor returned at stage time,
  kept only for the finality check — read prices from marketdata;
- that every session has a run, that every run reaches done, or that any job state is a barrier.

Reading bars through `GetBars`/`BatchGetBars`/`BatchGetLatestPrice` makes the symbol warm. 369 may
ignore `data_stage_finality`.

## Rollout

- **Deploy order:** marketdata first (the calendar RPC, `return_bars` and the ledger-quiet grant),
  then config migration `062`, then analysis.
- **Pre-launch staging verification:** run the stage in staging for 3 sessions. Pass: 0 `drift`
  across 3 × 50 samples (`adjusted` and `unavailable` excepted, `unavailable` < 50%), and the
  `BackfillFundamentals` duration measured. Repeat monthly with the same query on the finality
  table.

## Accepted risks

- Vendor finality is measured, not proven: drift outside the daily sample is detected only
  statistically, and a uniform rescale with unchanged volume reads as `adjusted`.
- The drift alert rule lives in Grafana, outside the repo's tests; creating it is a launch item.
- Above the throughput ceiling (≈ 21,800 symbols a day on the slowest vendor plan) symbols reach
  `fetch_failed{budget}` every day.
- The bar vendor's budget is shared with marketdata's warm poller and the ingester for about an hour
  at 10,000 symbols on the slowest plan.
- `BackfillFundamentals` duration is unmeasured, and the first week downloads company facts for the
  whole universe; a per-run call cap is the lever.
- An NYSE closure missing from `packages/proto/marketsession` makes one session `no_vendor_data`
  for every symbol; early closes are not modelled.
- A missed session, an abandoned run, or analysis down from close + 16 h to the next close (a missed
  finality check) — feature 369 tolerates all three.
- A symbol whose fetch failed on every pass has no bar record for that session, and once a run is
  done its records cannot be repaired by requeueing (`pipeline-jobs.md` § Manual recovery).
- A user universe larger than the snapshot bound (25,000 rows guaranteed per attempt) kills the
  universe job for that session.
- Portfolio creates the system signal watchlist once for a strategy owner who never read their
  watchlists.
