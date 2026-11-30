# Strategy evaluation on the job graph (feature 369)

Analysis evaluates every snapshotted user's active strategies on each closed daily bar, on the
pipeline job graph (feature 367), from the bar records of the symbol data stage (feature 368). It
writes one immutable result row per (user, strategy, symbol, bar, definition) and one outbox row
per transition. It is a **shadow path**: the live loop still sends every alert, the dispatcher
suppresses every outbox row, and the two readiness RPCs read the projection only when
`analysis.projection.read_source` is `projection`. A daily parity report compares the projection
with the live loop and the legacy readiness cache.

Code: `app/engine/evaluation_ensure.py` (the ensure and `EvaluationRuns`), `app/jobs/evaluation.py`
(kinds, keys, the run, shard, close, dispatch and retention jobs), `app/jobs/evaluation_symbol.py`,
`evaluation_inputs.py` and `evaluation_strategy.py` (the symbol job), `app/jobs/evaluation_parity.py`,
`app/repositories/strategy_eval_results.py` (the read path). Tables: analysis migration `033`.

## What runs and when

For each session S whose data-stage run is done, the ensure creates one evaluation run row. A run
has up to 3 passes, at least 30 minutes apart. Pass p is a job tree with epoch `S#p` and run id
`evaluation:S#p`: one run job, then shards of at most 500 symbols, then one symbol job per pending
symbol. When the run is done the ensure enqueues the closing job, the dispatcher and retention;
once the closing job has set `closed_at`, it enqueues parity.

| Kind | Subject | Epoch | Run id | Lane |
|---|---|---|---|---|
| `evaluation.run` | `global` | `S#p` | `evaluation:S#p` | HELD |
| `evaluation.shard` | `0`, `1`, … | `S#p` | inherited | HELD |
| `evaluation.symbol` | the symbol | `S#p` | inherited | HELD if a snapshotted user holds it, else WATCHLIST |
| `evaluation.close` | `global` | `S#r` (close round r) | `evaluation_close:S#r` | WATCHLIST |
| `evaluation.dispatch`, `.retention`, `.parity` | `global` | `S` | `evaluation_<kind>:S` | WATCHLIST |

The ensure ticks at most once per 60 s inside the worker's maintenance tick. It works one open run
at a time (the oldest), creates no run and advances no pass while a data-stage run is running (any
data-stage run with no `done_at` whose pass started in the last 3 hours), and drives closing and
parity for every done session of the last 7 days. Every run-row change that needs a job enqueues
that job in the same transaction.

A pass whose run row is older than 60 minutes is over budget: its symbol jobs make no RPC; on
pass 3 they write `deferred{budget}` rows and the complete marker. A run is done after at most 3
passes; symbols still incomplete are counted in `unevaluated`, and the closing job writes their
`deferred{unrun}` rows.

## Who is evaluated

The evaluation universe U(S) is the set of symbols with a bar record for S that `system` or a
snapshotted real user lists, provided at least one snapshotted real user exists. The benchmark list
(`benchmark`) is excluded. A symbol job evaluates, for each snapshotted user who lists the symbol
(or every snapshotted user for a `system`-listed symbol), every active strategy of that user,
under the user's identity; marketdata reads carry the system-read grant.

No row is written for: a user who was not snapshotted for S; a strategy created after the run was
done; a session whose data-stage run never finished or finished more than 7 days late.

## Result rows

Key: (user, strategy, symbol, bar_date, fingerprint); `def_fingerprint` is a column. At most one
row per bar is inserted under any fingerprint; the **canonical** row of a bar is the first
committed one (earliest `computed_at`, then the smallest fingerprint). Position state chains from
the canonical row of the latest earlier successful bar (`state_source` `chained`, `caught_up` or
`replayed`), with the live loop's transition and replay semantics.

Failure kinds: `formula_unreadable` (the owner cannot read a formula; the traces carry the
marker), `evaluation_failed`, `data_unavailable`, `deferred` (`rpc`, `budget` or `unrun`). Rows are
immutable.

## Outbox and dispatcher

Each `entry` or `exit` transition writes one outbox row, in the same transaction as its result
row. `evaluation.dispatch` marks every pending row `suppressed`: this feature delivers nothing.

## Configuration

| Key | Type | Default | Effect |
|---|---|---|---|
| `analysis.pipeline.evaluation_enabled` | bool | `true` | Kill switch. Off: no run, job, result, outbox, closing or parity row is created; handlers succeed at once. Off mid-run: symbols stay incomplete and the next pass after it returns evaluates them. Off through the last pass: the run is done when it returns and the skipped symbols are `unevaluated`. |
| `analysis.projection.read_source` | string | `legacy` | `projection` serves `EvaluateReadiness` and `GetWatchlistReadiness` from result rows; any other value reads `legacy`. `ListOpportunities` never reads it. |

Under `projection` the readiness RPCs differ from legacy by design: fundamentals and sector-override
strategies use point-in-time inputs; a formula the owner may not read gives a `formula_unreadable`
row; intraday, legacy follows the forming bar while the projection serves the last final bar; an
edited strategy is served its last evaluated row until the next bar.

## Read rules under `projection`

`EvaluateReadiness` serves, per symbol, the newest bar's row (the current definition first): a
success or `formula_unreadable` row serves its trace at the row's `computed_at`; any other failure
or no row serves the empty readiness at the request time; `computed_at` is the minimum.

`GetWatchlistReadiness` (entry rule), with the legacy pairs, order, token and page size:

| Case | State, `computed_at` |
|---|---|
| strategy missing or not owned | UNKNOWN, now |
| success row | RESOLVED, the row's time |
| `formula_unreadable` | RESOLVED with the marker |
| other failure | UNKNOWN, the row's time |
| no row, and a row can still arrive | PENDING, now |
| no row otherwise | UNKNOWN, now |

A row can still arrive when the strategy is active, the caller's newest snapshotted session S* is no
older than the request's New York date − 7, the symbol is in the caller's or `system`'s universe
for S*, and the run for S* is not done and the symbol's marker is not complete.

## Parity report

`evaluation.parity` writes one `analysis.evaluation_parity` row per closed session (its `report`
jsonb), one INFO `evaluation parity report` with every count, at most 100 WARN `evaluation parity
mismatch` lines per aspect, and `analysis.evaluation.parity{aspect, result}`.

- **Transitions.** Candidates are canonical success rows whose strategy is active and live. A pair
  the live loop covers is `aligned` (`match` or `mismatch`) when both paths were in the same state
  before the bar, else `carried` or `reconverged`. `new_only`: a strategy that is not live, the
  blend strategy, or a pair the live coverage rule does not cover. `not_comparable`: `stamp` (a live
  stamp after S, or an entry and an exit both on S), `inputs` (`inputs_differ` or
  `formula_unreadable`), `membership` (coverage undecidable from the snapshot), `drain` (the owner's
  watchlist read failed).
- **Readiness.** The result trace against the same-fingerprint `readiness_cache` row, compared only
  when the legacy row was computed after the bar record, has the same `bar_epoch`, and its 400-day
  window still holds the result row's first bar; others are `not_comparable{window}` (or `inputs`).
  In practice only legacy rows computed between the bar record and New York midnight after S are
  comparable, so readiness evidence accrues slowly.
- **It can prove:** on final daily bars, for pairs in the same state, how often the new path decides
  the live loop's transition; readiness equality on input-equivalent rows.
- **It cannot prove:** intraday transitions on a forming bar, throttled alerts, pairs the live loop
  never reached, live state after a restart, readiness computed after New York midnight following S,
  or anything about opportunities.
- **Named causes of differences:** the 365- versus 400-day window, the benchmark warm-up prefix,
  point-in-time versus snapshot inputs, intraday transitions, restarts, and the deny-flag fold.
- The report carries `booted_at`, `restarted_since_prev_report` (meaningful with one instance) and
  `truncated` (the 300 s budget stopped the read).

## Logs and what to do

| Line | Level | Meaning | Action |
|---|---|---|---|
| `evaluation pass started` | INFO | a pass after the first began | none |
| `evaluation run done` | INFO | the run's last pass finished | none |
| `evaluation job superseded` | INFO | a job of an old pass found a newer one | none |
| `evaluation parity report` | INFO | the session's report was written | read the counts |
| `evaluation skipped: data stage run not done` | WARN | a data-stage run is over 4 h old and not done | check the data stage (`data-stage.md`) |
| `evaluation skipped: data stage run outside the window` | WARN | the data stage finished 7–14 days ago with no evaluation run | none; the session is not evaluated |
| `evaluation run abandoned` | WARN | a run is still open 7 days after its data stage | inspect its jobs; it leaves the window |
| `evaluation run done with unevaluated symbols` | WARN | symbols stayed incomplete after 3 passes | look at `deferred` rows and the symbol counter |
| `evaluation run not closed` | WARN | 3 close rounds failed | inspect the close jobs' `last_error` |
| `evaluation parity not written` | WARN | the parity job finished without a row (switch off or died) | none; parity is not retried |
| `evaluation parity mismatch` | WARN | one aligned mismatch (transition or readiness) | compare the two values |
| sector-unconfigured notice | WARN | a sector-override strategy met a symbol with no configured sector | check classification |
| a defect inside a strategy body | ERROR | a bug, not data | fix the code |

Instruments: `analysis.evaluation.strategies{outcome}`, `analysis.evaluation.symbols{outcome}`,
`analysis.evaluation.indicator_calls{kind}`, `analysis.evaluation.formula_call.duration`,
`analysis.evaluation.sector_unconfigured`, `analysis.evaluation.outbox{state}`,
`analysis.evaluation.parity{aspect, result}`, `analysis.evaluation.run_drain` (last symbol job
finished − first bar record of S), and the gauge `analysis.pipeline.dead_tuple_ratio`.

## Retention and growth

`evaluation.retention` deletes, per pair, result rows of bars older than S − 7 days except
transition bars, the latest bar and the latest successful bar; suppressed outbox rows drained more
than 7 days ago; markers older than 30 days. Run and parity rows are kept (about 250 a year each).
Estimated growth: about 0.5 GB in the 7-day window at the 100k-rows-per-session ceiling (about 50 MB
today), about 0.25 GB a year of kept transition rows at the ceiling, about 0.1 GB a year of
departed pairs' latest rows.

## Fixed invariants

| Invariant | Value |
|---|---|
| passes, spacing | 3, 30 min |
| pass budget | 60 min |
| ensure window, skipped-session WARN horizon | 7 d, 14 d |
| bar window (benchmark included) | 400 d |
| parity detail bound, tolerance | 100 per aspect, relative 1e-9 |
| retention | 7 d results and outbox, 30 d markers |
| close rounds | 3 |
| attempts per pass, work budget, shard size | 2, 600 s, 500 |
| ensure period, DB budgets | 60 s; 5 s ensure/run/shard, 10 s symbol/dispatch, 30 s close/retention/parity |
| close, parity, retention, dispatch | 5,000-row blocks; 300 s, 300 s, 120 s, 120 s |

## Sandbox measurement gate (O-1)

Before the integration PR merges, the operator records, per host, the p50 and p95 of
`indicators.sandbox.duration` and `indicators.sandbox.queue_wait` over a sample of at least 50
formula runs, as one line per host in the feature's `context.md`, starting
`sandbox measurement — DigitalOcean` and `sandbox measurement — homelab`. During the first shadow
sessions watch `analysis.evaluation.formula_call.duration`, `indicators.sandbox.queue_wait`,
`deferred` rows with reason `budget`, and `analysis.evaluation.run_drain`; the levers are
`pipeline.worker_concurrency` and the sandbox size.

## Rollback

Set `pipeline.evaluation_enabled` to false, wait until no `evaluation.*` job is unfinished (handlers
succeed at once when the switch is off), then roll back the code and run the down migration.
Unfinished `evaluation.*` rows left behind are never pruned and would inflate the ready-depth gauges.

## Accepted risks

- Evaluation can hold every indicators sandbox process for the whole drain; start-up time is
  measured by the gate above.
- At the sizing ceiling the formula work may exceed three 60-minute passes; the overflow shows as
  `deferred{budget}` rows every session.
- Parity cannot separate an intraday live-loop trigger from a disagreement, and live state is
  re-seeded at every restart.
- Rule-implied positions and replay semantics are kept from the live loop: an exit can be recorded
  for a pair the user never held.
- A benchmark added after the session's snapshot is not covered for that session; its strategies end
  as `deferred{rpc}` rows.
- A parity job that ran while the switch was off, a run that exhausts its close rounds, and a session
  whose data stage never finishes are visible only through their WARN lines.

## Seam for program features 4 and 5

Feature 4 (`pipeline-cutover`) gets immutable rows with `state_source` (seed the first bar without
alerting), outbox rows with a derivable delivery key and a `suppressed` state, the read switch and
its parity tests, and the parity rows and run ids; it must tolerate late outbox rows for an older
bar. Feature 5 may insert rows for an already-evaluated bar under a new fingerprint if it takes the
`evaluation_symbols` row lock, respects the run-done guard, inserts no outbox row for that bar, and
never changes prior state.
