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
`app/repositories/strategy_eval_results.py` (the read path). Tables: analysis migration `033`; feature 385's
legacy parity report and snapshot tables: migration `034`.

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

## Legacy parity (feature 385)

Two jobs compare the projection with the legacy paths it replaces and write one insert-once row per
(session, aspect) to `analysis.evaluation_legacy_parity` (`session_date`, `aspect`, `counts`, `report`).
Both are off with `pipeline.evaluation_enabled`; a retry skips an aspect whose row exists.

- **`evaluation.legacy_parity_opportunity`** (`app/jobs/evaluation_legacy_opportunity.py`): enqueued once
  S's evaluation run is closed, inside `[closed_at, closed_at + 3 h)` (re-checked at handler start). Per
  snapshotted user it runs the legacy opportunity compute in process, read-only
  (`_compute_opportunities(..., observe_only=True)` through `LegacyOpportunityPort`), and the pure-DB
  projection builder (`app/engine/projection_opportunities.py`), then classifies every row (design § 5a):
  per-user `not_snapshotted | compute_failed | legacy_session`; `unattributed`; `markers` /
  `paired_with_marker`; `not_comparable{rotation_carried | definition | held_changed |
  projection_unevaluated | fallback}`; `legacy_only{signal_snapshot_diff | binding_changed |
  strategy_after_run | binding_unevaluable | membership}`; `changed{binding_not_live}` (and
  `changed_action` inside `compared`); `projection_only{blend_unverified | held_changed | binding_changed |
  uncapped_live | rotation_not_due | signal_snapshot_diff | fallback | other}`. Denominator = `compared +
  projection_unevaluated + fallback + membership`; both add-up sums are checked.
  `counts = sums add up ∧ ¬truncated ∧ compared/denominator ≥ 0.8 ∧ compared ≥ 50 ∧ 0 unexplained mismatches`.
- **`evaluation.legacy_parity_readiness`** (`app/jobs/evaluation_legacy_readiness.py`): enqueued inside
  `[S+1 07:00, S+1 13:00)` New York. It samples up to 100 of S's evaluated pairs round-robin over
  `(user, strategy, leaf fn)` strata in `sha256(session|user|strategy|symbol)` order, recomputes legacy
  readiness on stored-only inputs (`LegacyReadinessPort`) and compares with `readiness_equal` first. A
  mismatch whose per-series `input_identity` differs from the stored one is `not_comparable{bar}` and is
  redrawn; it counts against the cap and in `redraw_reasons.bar`, and the two overlap rather than add. A
  row with no stored identity is compared as before and counted in `unchecked_identity`. A changed
  definition is `not_comparable{definition}`, a sector-override or fundamentals-input strategy
  `not_comparable{inputs}`, a finality-`adjusted` symbol `not_comparable{finality}` (checked before
  identity); a missing stored bar, benchmark failure, fundamentals failure or per-pair timeout redraws
  from the same stratum (cap 100).
  `counts = ¬truncated ∧ compared ≥ 50 ∧ 0 mismatches`. `unchecked_identity`, `per_strategy_bar`,
  `per_fn_bar` and `bar_only_strategies` are report-only.
- Both reports carry every bucket, mismatch details (capped at 100), per live strategy and per leaf `fn`
  compared counts including zeros (except the readiness `per_strategy_bar`/`per_fn_bar`, nonzero only),
  `truncated`; the opportunity report also lists the session's `signals_truncated` users.
- **C-11 exception.** `evaluation_legacy_opportunity.py` is the one job module allowed to reach the
  servicer (`compute_legacy`), enforced file-by-file by `tests/test_job_handler_contract.py`. The
  exception, both ports and both jobs end with feature 381.

**Gate (381 FR-11).** 381 may merge after 10 consecutive closed sessions per host with `counts = true` on
both aspects; a session with a missing or failing row breaks the streak. Run the query after 13:00 New
York so the latest session has both rows. The deploy-hold start and end are recorded in 381's
`context.md`.

<!-- legacy-parity-streak-query -->
```sql
WITH s AS (
  SELECT r.session_date, count(*) FILTER (WHERE p.counts) = 2 AS ok
    FROM analysis.evaluation_runs r
    LEFT JOIN analysis.evaluation_legacy_parity p ON p.session_date = r.session_date
   WHERE r.closed_at IS NOT NULL
   GROUP BY r.session_date),
b AS (SELECT max(session_date) AS last_bad FROM s WHERE NOT ok)
SELECT count(*) AS streak_sessions, min(s.session_date) AS first_session,
       max(s.session_date) AS last_session, count(*) >= 10 AS gate_met
  FROM s, b
 WHERE s.ok AND (b.last_bad IS NULL OR s.session_date > b.last_bad)
```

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
| `evaluation legacy parity report` | INFO | a legacy parity row was written | read `counts` and the buckets |
| `evaluation legacy parity mismatch` | WARN | one unexplained legacy parity mismatch | compare the two values |
| `evaluation legacy parity buckets do not add up` | WARN | a classification hole (`side`, `off_by`) | a bug: fix the classifier |
| `legacy parity skipped: outside window` | WARN | an aspect's window passed without a job, or a retry started after it | none; the session does not count |
| `evaluation legacy parity not written` | WARN | the aspect's job finished without a row | inspect its `last_error` |
| `evaluation legacy parity compute failed` | WARN | one user's legacy compute failed or timed out | that user is `compute_failed` |
| `evaluation legacy parity redraw` | WARN | a readiness pair's stored inputs could not reproduce legacy, or reason `bar`: inputs differed on a mismatch (distinct from the port's `bars`/`bars_error`) | none unless near the cap |
| `evaluation legacy parity bar` | WARN | a mismatch on differing input identity, per series and side | verify the closes in the WARN; no action unless soak triggers T1–T4 fire; on T2 grep for `B:*` series |
| sector-unconfigured notice | WARN | a sector-override strategy met a symbol with no configured sector | check classification |
| a defect inside a strategy body | ERROR | a bug, not data | fix the code |

Instruments: `analysis.evaluation.strategies{outcome}`, `analysis.evaluation.symbols{outcome}`,
`analysis.evaluation.indicator_calls{kind}`, `analysis.evaluation.formula_call.duration`,
`analysis.evaluation.sector_unconfigured`, `analysis.evaluation.outbox{state}`,
`analysis.evaluation.parity{aspect, result}` (feature 385 adds aspects `legacy_opportunity` and
`legacy_readiness`), `analysis.evaluation.run_drain` (last symbol job finished − first bar record of S),
`analysis.opportunity.blend_unverified` (projection blend rows kept on a failed-open system snapshot) and
the gauge `analysis.pipeline.dead_tuple_ratio`.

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
| parity detail bound, tolerance | 100 per aspect, relative 1e-8 (`PARITY_TOLERANCE`: conviction, lhs_value, threshold) |
| retention | 7 d results and outbox, 30 d markers |
| close rounds | 3 |
| attempts per pass, work budget, shard size | 2, 600 s, 500 |
| ensure period, DB budgets | 60 s; 5 s ensure/run/shard, 10 s symbol/dispatch, 30 s close/retention/parity |
| close, parity, retention, dispatch | 5,000-row blocks; 300 s, 300 s, 120 s, 120 s |
| legacy opportunity parity: window, per-user compute, start limit | 3 h after close; `PER_USER_COMPUTE_S` 300 s; 470 s |
| legacy readiness parity: window, per-pair, start limit | S+1 07:00–13:00 New York; `PER_PAIR_S` 60 s; 770 s |
| legacy readiness sample, redraw cap; skip-WARN horizon | 100, 100; 24 h after each window |
| legacy parity gate thresholds | opportunity ratio ≥ 0.8; ≥ 50 compared and 0 unexplained per aspect |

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
