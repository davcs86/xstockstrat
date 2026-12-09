# Design: pipeline-cutover (381) — rev 28 — APPROVED (D-64), amended by 385 rulings 2026-12-02 and 387 rulings 2026-12-09

**Status**: approved. Revs 1–26 went through 25 independent design-adversary gate passes; the review
converged (passes 21–25 raised no design-level finding) and the user approved the design with rev 26
(D-64), making the twenty-fifth pass's findings binding `/sdd-spec` obligations (§ 9). § 8 is
user-signed (rev 16; the two G9 rows added at rev 20 signed 2026-12-01; the precursor-gated
`symbol-data-stage` rows signed 2026-12-02 via 385 D-18). Decisions D-1…D-65 are in debate.md. **Rev 27**
mirrors the user rulings taken at the precursor 385's design gate (385 D-16…D-29; D-16/D-25/D-26
superseded) onto §§ 2.1–2.3 and 4.2 — a recorded amendment under the D-19 binding-input rule; status
stays design-approved. **Rev 28** mirrors precursor 387's approved design (387 D-2/D-3, D-6…D-18)
onto §§ 2.2–2.4, verbatim from 387 design.md's Appendix (387 FR-8), under the same D-19 rule. This
document is self-contained. Paths are under `services/xstockstrat-analysis/` unless stated.

## 1. Approach and order

Order: **382** `fix-live-loop-evaluates` merged and deployed → **325**, **330**, **337** merged →
**precursor** `eval-parity-opportunities` (not yet storied) merged and deployed → a 10-session parity
window on staging under a deploy hold → **381**, one change that:
1. turns 369's dispatcher into the alert path behind a seeded-off switch, delivering only where the
   live loop delivered (FR-3–FR-6);
2. serves `EvaluateReadiness`, `GetWatchlistReadiness`, `ListOpportunities` and `GetStrategyAnalytics`
   from 369's rows; `analysis.projection.read_source` retired (FR-7);
3. moves the live loop's shared helpers to `app/engine/live_shared.py`, then deletes the live loop,
   the opportunity refresh and kicks, the readiness materializer and cache, the caps, the entry
   backfill, both parity jobs and 382's live-loop additions (FR-8);
4. updates every UI, agent, plugin and observability surface (FR-9, § 7);
5. adds an idempotency key to notify's `EmitAlert` and dedups it in notify's database (D-23).

## 2. Merge gate (FR-1)

### 2.1 Precursor — binding inputs (D-19)

381 §§ 2 and 4.2 are binding inputs to the precursor's story; any deviation in the precursor's design
reopens 381 § 2. The precursor owns: the **session snapshot** (signals and watchlist bindings) and
the 368 changes below (D-22, D-24, D-25, D-26); `_projection_opportunities` (§ 4.2 rules, with an
internal `blend_unverified` flag on the builder's row that the comparator reads — the wire field 27 is
381's, N8), `Opportunity.session_date` (field 26), two jobs writing `analysis.evaluation_legacy_parity`: `evaluation.legacy_parity_opportunity`, enqueued
when S's evaluation run is `closed_at` (window `closed_at + 3 h`), and `evaluation.legacy_parity_readiness`,
enqueued 07:00–13:00 New York the next morning (385 D-28) with the sampler (§ 2.2) and the opportunity comparison (§ 2.3), its report table
`analysis.evaluation_legacy_parity (session_date, aspect, …, PRIMARY KEY (session_date, aspect))`
(369's `analysis.evaluation_parity` keys one report per session, `migrations/033…up.sql:47-48`), and
381's AC-13 (implemented as 385 AC-13, the gate evaluation: a per-row `counts` flag and a documented
streak query, 385 D-21).

**368 changes owned by the precursor** (sixth-pass #3; current behaviour in
`app/jobs/data_stage.py`):
- Today a signals page cap or RPC error raises `_OwnerReadError("signals")` (`:139-144`); the job
  retries (`:177-178`) and on the last attempt leaves the user out (`snapshotted = false`,
  `failed_source = 'signals'`, CHECK `migrations/032…up.sql:13-15`). The system drain (`:163-172`) does
  the same with `failed_source = 'system_signals'` for `SYSTEM_IDENTITY`. **D-24 (soft truncation)**:
  for the two signal sources only, a page cap or failed drain keeps the partial set, keeps the user
  (or the system row) `snapshotted = true`, and sets a new `data_stage_users.signals_truncated = true`;
  `held`, `watchlist` and `budget` failures are unchanged. `A/symbol-data-stage.feature:37` (`@AC-3`)
  is **PRESERVE + EXTEND** (its watchlist case is unchanged; signal truncation is a new EXTEND case,
  385 AC-3/AC-4) — signed 2026-12-02 at the precursor's gate (385 D-18; label corrected, behaviour
  unchanged).
  **Per-attempt rule**: a signals **page cap** soft-truncates on the attempt it happens (a retry would hit
  the same cap); a signals **RPC error** still raises retryable on early attempts and soft-truncates
  only on the last attempt. Consequence: `A/symbol-data-stage.feature:325` (`@AC-44`, "a failed read on
  an early attempt writes nothing and is retried") is **PRESERVE** (its watchlist case is unchanged)
  **+ EXTEND** with the signals page-cap case (385 AC-3/AC-4) — signed 2026-12-02 (385 D-18).
- A separate folding drain `drain_signal_snapshot(...) -> (dict[symbol, Best], truncated: bool)` is
  added; `drain_signals`' set-returning API stays for the live loop (alive until 381,
  `live_loop.py:546`). `Best` = `(conviction, direction, headline)` of the max-conviction active signal
  per symbol (ties: first seen in drain order keeps it, strict `>`), plus `fundsignal = bool_or(source ==
  analysis.fundsignal.source_slug)` over **all** the symbol's active signals, folded separately (N4).
- Users are drained with `SIGNAL_SCOPE_OWN` (`:140-142`) and system signals once under
  `SYSTEM_IDENTITY` (`:163-168`, stored as `SYSTEM_IDENTITY` rows, `:265`); the snapshot follows that:
  `analysis.data_stage_signals(session_date, user_id, symbol, best_conviction, best_direction,
  best_headline, fundsignal, PK(session_date, user_id, symbol))`, system rows once with `user_id =
  SYSTEM_IDENTITY`.
- **Bindings (D-26)**: `drain_watchlist` (`app/engine/universe_reads.py:69-75`) keeps only symbols; a
  folding variant also returns the `(symbol, strategy_id)` pairs of `WatchlistBinding`
  (`packages/proto/portfolio/v1/portfolio.proto:243-245`, `strategy_id = ""` = unbound, delisted
  excluded as both drains do), stored in `analysis.data_stage_bindings(session_date, user_id, symbol,
  strategy_id, PK(session_date, user_id, symbol, strategy_id))`. **Binding (eighth pass)**: symbols are
  normalized then deduplicated before insert (two watchlists holding the same pair, or casing
  differences, must not violate the PK and stall the session); a watchlist with no bindings stores its
  flat-mirror symbols with `strategy_id = ""` (legacy `servicer.py:6472-6473`, `universe_reads.py:74-75`);
  a two-watchlists test covers it. **Bindings ⊆ universe (binding)**: the folding drain produces the
  bindings and the universe's watchlist symbols from the same normalized pass, so every bound symbol is
  in `data_stage_universe` (`live_coverage` returns undecidable for `in_watchlist ∧ ¬in_snapshot`,
  `evaluation_parity.py:147-148`); an assertion test covers it. `held` is already stored
  (`data_stage_universe.held`, `data_stage.py:264`).
- **Write order (N3, binding)**: per session, delete-then-insert `data_stage_signals` and
  `data_stage_bindings` in the universe's block-chunked pattern (`:272-302`) **before** the
  `data_stage_users` insert, which is the commit point (`:217-223, 292-302`); a crash therefore never
  marks a session complete with missing snapshot rows, and `A/symbol-data-stage.feature:304`
  (`@AC-41`, "a complete snapshot is reused, never rewritten") is PRESERVE. Both tables join
  `_SESSION_TABLES` (defined `data_stage.py:78`, used by `_retention_plan` at `:198`) for retention.
- **Budget timeout (decision)**: today a budget timeout marks `SYSTEM_IDENTITY` failed and blanks
  `system` even after a complete system drain (`data_stage.py:187-191`). The precursor **keeps** a
  system set whose drain completed before the budget expired (system row `snapshotted = true`); only an
  unfinished system drain is marked `budget` and fails open (N5). Completion is an explicit flag set
  when the drain returns, because an empty-but-complete drain and an unfinished one both leave
  `system = set()`. `A/symbol-data-stage.feature:439` (`@AC-62`) EXTEND with the "kept system set"
  case (385 AC-10/AC-11) — signed 2026-12-02 (385 D-18).
- **Non-live bindings (D-27)** in the comparator: § 2.3 buckets below.
- **"Snapshot" names two things**: the dispatcher's `in_snapshot` (`app/jobs/evaluation_parity.py:64-66,
  130-149`, moved to `live_shared.py`) stays the `data_stage_universe` membership query and never reads
  `data_stage_signals`; otherwise a watchlist pair with no signal would be undecidable (AC-29, FR-4).

**Precursor story shape** (guidance): two FR groups — (1) data stage: signal snapshot, D-24, bindings,
write order; (2) comparator: opportunity builder, sampler, report. The 368 sign-offs were taken at the
precursor's own design gate (385 D-18, 2026-12-02).

**After 381**, both legacy-parity jobs (`evaluation.legacy_parity_opportunity`,
`evaluation.legacy_parity_readiness`) are deleted with the legacy code, and
both report tables (`evaluation_parity`, `evaluation_legacy_parity`) are **kept** as sign-off evidence.

### 2.2 Readiness aspect — stratified sample (D-18, fourth-pass #2 option a)

- Per session and host the precursor picks ~100 projection pairs, stratified by user, strategy and
  leaf `fn` kind, deterministically: order candidates by `sha256(session|user|strategy|symbol)` and
  take pairs by a stratified round-robin over strata `(user, strategy, leaf fn)`: strata in order of
  their first hash, each visit taking the stratum's next not-yet-taken pair in hash order, until 100
  pairs or every stratum is exhausted. The compared rule is exit when the pair is in position, else
  entry. Only rows on the current definition fingerprint are candidates; a changed definition is
  `not_comparable{definition}`, outside the counts. Strategies with `fundamental_inputs` formulas or
  sector overrides are bucketed `not_comparable{inputs}` before sampling. Deny and cooldown rows
  stratify normally, because the stored traces are unmodified. (385 D-17; each host repeats the same
  choice from its own data.)
- For each sampled pair it computes the legacy readiness with `compute_readiness_row`
  (`app/services/readiness.py`), reproducing the **interactive** caller's input assembly
  (`EvaluateReadiness`, `app/handlers/servicer.py:4210`): legacy sector and fundamentals inputs,
  `range_msg = [day_end(S) − 400 d, day_end(S)]` (369's window, 369 design.md:423-425), a benchmark
  window equal to the primary window, and the session's bar. Every loader it calls (bars, benchmark
  bars, fundamentals, fundamentals snapshot) receives the background `_readiness_materializer_bars_sem`
  (`servicer.py:634`) — the interactive path passes `_bars_fetch_sem` to all three (`:4198, :4207`).
- **Bars** (385 D-24): primary and benchmark history are read `stored_only` for `[day_end(S) − 400 d, day_end(S)]`
  and must pass `has_session_bar`, as 369 does (`evaluation_inputs.py:92-126`). There is no fresh
  fetch and no splice. A pair is redrawn from its stratum, in hash order, on any of these:
  - a bars or benchmark miss;
  - a benchmark failure;
  - a point-in-time fundamentals failure;
  - a bars error swallowed by `compute_readiness_row`;
  - its per-pair timeout.

  Redraws are counted and capped at 100 per aspect; reaching the cap makes the aspect truncated, with
  `counts = false`. A run that starts after `data_stage.finality` buckets a pair with an `adjusted`
  finality row as `not_comparable{finality}`.
- Compared: `passing`, `total`, leaf states, `conviction`, leaf `threshold` and `lhs_value` within
  `PARITY_TOLERANCE` = relative 1e-8 (387 D-2/D-3). `not_comparable{inputs}` is
  scoped to strategies with `fundamental_inputs` formulas (snapshot vs point-in-time) and sector
  overrides; the 198 point-in-time fundamentals operand (`_load_fundamentals`, `servicer.py:1899-1911`)
  is comparable and compared. The § 2.4 coverage rule accepts the bucketed strategies with this
  explanation.
- Input identity (387 D-6/D-7/D-10/D-12; *amended by 387, verbatim from 387 design.md Appendix*):
  - The ok projection row stores `input_identity` per series (`P`, `B:<src>`): a SHA-256 over
    `{epoch}|{close.hex()}\n` across the full 400-day series, plus `last_epoch` and `last_close`.
    Legacy returns the same identity.
  - Compare first. A match counts as compared.
  - A mismatch where any series differs is `not_comparable{bar}` and is redrawn from its stratum. A
    series on one side only also differs. The redraw counts against the cap of 100 and in
    `redraw_reasons.bar`.
  - A mismatch with an equal or missing identity is unexplained.
  - Finality is checked first.
  - **Cap property: a session that counts under 385 counts under 387.** A bar requires a 387
    mismatch, 387 mismatches are a subset of 385 mismatches, and the runs are identical up to the
    first bar.
  - Report-only keys, always emitted: `unchecked_identity`, `per_strategy_bar`/`per_fn_bar` (nonzero
    entries only), `bar_only_strategies`.

### 2.3 Opportunity aspect

*(Amended by 385 D-28 as amended by D-29, superseding 385 D-16/D-25/D-26, and D-22(a); verbatim from
385 design.md Appendix.)*

The legacy side is computed in-process at evaluation close (within `closed_at + 3 h`):
`_compute_opportunities(user, meta, observe_only=True)` for each snapshotted user. It writes
nothing, and it returns `(rows, Observation)`, where `Observation` holds the compute's own signal
symbols, held, bindings, capped live attribution, pool and chunk. The cursor is discarded. The
projection side is `projection_opportunities(user, S)`.

**Per user:** `not_snapshotted`; `compute_failed` (a timeout, an error, or a degraded signals or
bindings drain); or `legacy_session`, when legacy's `session_end_seconds` ≠ S's bar time (including
`0`), or legacy's window start `now − 400 d` is later than the earliest `first_bar_time` of the
user's S-evaluated projection rows. Each is outside the ratio.

**Rows classify in this order:**
1. `unattributed`;
2. zeroed markers/sentinels (a projection row on such a key is `paired_with_marker`);
3. `not_comparable{rotation_carried}` (a returned row with a stored `computed_at`);
4. `not_comparable{definition}`;
5. drift from `Observation` vs the snapshot: `not_comparable{held_changed}`,
   `legacy_only{signal_snapshot_diff | binding_changed | strategy_after_run}` and
   `projection_only{held_changed | binding_changed}`;
6. `not_comparable{projection_unevaluated | fallback}`;
7. `compared` (with `changed{action}` inside it);
8. `changed{binding_not_live}`;
9. `legacy_only{binding_unevaluable | membership}`;
10. `projection_only{blend_unverified | held_changed | binding_changed | uncapped_live |
    rotation_not_due | signal_snapshot_diff | fallback | other}`, in that precedence.

**Denominator** = `compared + not_comparable{projection_unevaluated} + not_comparable{fallback} +
legacy_only{membership}`. Every drift reason and `rotation_carried` is outside the ratio but listed
in the report (D-29). Each side's rows must add up to its bucket column. An **unexplained mismatch**
is any `compared` pair whose compared fields differ.

(Amended by 387 D-2.) Conviction is equal within PARITY_TOLERANCE = relative 1e-8. The opportunity
aspect gains no bar bucket (387 FR-2 dropped). Its add-up and denominator are unchanged.

### 2.4 Gate shape (D-18)

Over **N = 10** consecutive closed sessions per host: readiness sample with 0 unexplained mismatches
and **≥ 50 compared pairs** after bucketing; opportunity `compared / denominator ≥ 0.8` **and
`compared ≥ 50`** with 0 unexplained mismatches; each session's denominators are listed in the sign-off; across the window every
live-enabled strategy and every leaf `fn` kind it uses has ≥ 1 compared pair or a written explanation;
369's transition comparison reported alongside (after 382). **Freeze**: the window restarts at 0 on any
analysis image or `analysis` config change deployed to staging (including a comparator/precursor fix);
the `merge-order.md` deploy-hold row and paused analysis deploys enforce it; start and end recorded in
`context.md`. The gate is evaluated by 385 AC-13: a per-row `counts` flag and a documented streak query
in `services/xstockstrat-analysis/docs/evaluation.md` (385 D-21).

(Amended by 387 D-9/D-13/D-15.)
- The 387 deploy restarts the window under the freeze; there is no second start rule.
- Coverage: a strategy in `bar_only_strategies`, or a leaf fn kind with nonzero `per_fn_bar` and 0
  in `per_fn`, has the written explanation automatically.
- Soak runs over the first 10 post-deploy sessions per host, where `bar` =
  `buckets["not_comparable.bar"]` = `redraw_reasons.bar`. Findings go to the user and never change
  `counts`:
  - T1: `truncated ∧ redraw_reasons.bar ≥ 50`
  - T2: `bar ≥ 25` in ≥3 sessions. When T2 fires, grep the `evaluation legacy parity bar` WARN for
    series `B:*` to separate a benchmark revision from a primary one.
  - T3: `unchecked_identity > 0` on a session whose `min(computed_at)` is after the 387 deploy
    timestamp in 387's context.md
  - T4: the same `bar_only_strategies` key in ≥3 sessions

## 3. Alert delivery (FR-3–FR-6)

- Switch `analysis.pipeline.alert_delivery_enabled` (bool, default `false`, config `064`, reader
  `JobGraphSettings.alert_delivery_enabled`).
- **Ungated watch hook** (fifth-pass #1): `maintenance_tick` (`app/engine/job_graph.py:727-743`) runs
  `reap`, `settle`, the ensures and `stats` only when `worker_enabled()`, and the claim loop then logs
  `loop tick ok state=disabled`. 381 adds `JobGraph.watches` — callables that `maintenance_tick` runs
  through `_guarded("watch", …)` **before and independent of** every `enabled()` gate. `EvaluationWatch`
  is the one watch; it does no job-graph writes and owns three duties:
  1. **switch observation** (D-53): maintains the singleton row `analysis.evaluation_delivery(singleton,
     enabled_since, first_enabled_at)`: on true it upserts the row, sets `enabled_since` when it is NULL,
     and sets `first_enabled_at` when it is NULL — `first_enabled_at` is **never cleared**; on false it
     sets `enabled_since = NULL` and keeps the row;
  2. **kill-switch page (D-21)**: logs ERROR `alert delivery on while evaluation is off: worker=<bool>
     evaluation=<bool>` when `alert_delivery_enabled` is true and `pipeline.worker_enabled` or
     `pipeline.evaluation_enabled` is false; an alert pages on that log;
  3. **staleness** (§ 7).
  It runs every `ENSURE_PERIOD_S = 60` (`app/engine/evaluation_ensure.py:33`) and receives the
  marketdata stub `servicer._marketdata` in `app/main.py` (the `EvaluationEnsure` construction at `:266`
  has none; 368's `DataStageEnsure` takes the same stub, `app/main.py:255-257`).
- **Outbox**: `state ∈ {pending, sending, delivered, suppressed}`, columns `claimed_lease` and
  `suppress_reason ∈ {switch_off, before_enabled, older_session, replayed, not_live, not_covered,
  blend, orphan_exit}`; counter `analysis.evaluation.outbox{state, reason}`.
- **Dispatch job**, fenced by lease (fourth-pass #3). The handler obeys only `alert_delivery_enabled`;
  the `evaluation_enabled` early `Succeeded()` (`app/jobs/evaluation.py:274-275`) is removed. With
  evaluation off nothing new is enqueued, and an existing dispatch job keeps draining (suppressing when
  the switch is off) so it never strands rows.
  0. *(deleted, D-28)*: no portfolio drain. `in_watchlist` for `live_coverage`
     (`evaluation_parity.py:147-148`) is derived from `data_stage_bindings` for session S (any
     `strategy_id`, including the `""` flat-mirror rows); the drain's retry/abandon failure mode goes;
  A row's **session** is its `eval_session` in every session-scoped predicate below (steps 1, 2, 3, 6,
  the continuation query and the abandonment sweep), never its `bar_date`.
  1. reclaim every `sending` row of the session whose `claimed_lease <> job.lease_token`
     (`ClaimedJob.lease_token`, `app/engine/job_graph.py:309`) → `pending`;
  2. claim up to 50 `pending` rows, ordered `bar_date, created_at` (a caught-up entry precedes D's own
     exit) → `sending`, `claimed_lease = job.lease_token` (short `job.db()`
     transaction);
  3. decide (no transaction); the **first** matching reason in this fixed order is recorded:
     1. `switch_off` — delivery switch off, **or** no `evaluation_delivery` row, **or** `enabled_since`
        IS NULL (the watch runs every `ENSURE_PERIOD_S = 60`, `evaluation_ensure.py:33`, so the switch
        and the row can disagree for up to a minute; reviewer fix 8, D-53);
     2. `older_session` — the job's session is no longer **latest** (defined below), or the row's
        `eval_session` ≠ the job's session (a **defensive** check: step 2 claims only rows of the job's
        `eval_session`, so it fires only on a bug; a caught-up row's older `bar_date` is not a reason,
        D-32). Rows of an older `eval_session` are suppressed `older_session` by the abandonment sweep;
     3. `before_enabled` — `created_at < enabled_since` (the current `enabled_since`; reached only when
        it is non-NULL, step 1);
     4. `replayed` — `kind = 'entry'` **and** `state_source = 'replayed'` (D-44: entries only; read from
        the outbox's own `state_source` column, D-42 — no join to `strategy_eval_results`; replayed exits
        are governed by the writer's orphan mark, and `fundamentals_unavailable` is not a position
        transition — `evaluation_strategy.py:117, 140, 257`, ledger `fails.md:1540-1548`);
     5. `not_live` — not `live_enabled`;
     6. `blend` — blend strategy (D-16);
     7. `not_covered` — `live_coverage(...) != 'covered'`, **unchanged, no signal conjunct** (FR-4, D-4
        amended): `live_coverage` covers allowlist symbols (`evaluation_parity.py:137-139`) and watchlist
        symbols (`:147-148`) without a signal, as the live loop alerted.
     `orphan_exit` is written only by the writer (§ 3 orphan exit), never by the dispatcher.
     **Delivered position (D-46, amends D-45)**: rows of a batch are decided and sent **sequentially**,
     in claim order (`bar_date, created_at`). In the transaction of step 5's `UPDATE … WHERE
     claimed_lease = job.lease_token AND state = 'sending'` — and **only if** that update returns a row
     (no mutation on lease loss; no double count on redelivery) — a delivered entry (own or caught-up)
     upserts `analysis.evaluation_delivered_position(user_id, strategy_id, symbol, entry_bar_date,
     PRIMARY KEY (user_id, strategy_id, symbol))`; **any** dispatcher-decided exit (delivered or
     suppressed) deletes it; `analysis.evaluation.orphan_exit_delivered` (no labels) increments only when
     a **delivered** exit finds no row, and logs WARN `evaluation orphan exit delivered` with the pair
     (cheap: one line per increment; this is what makes D-41 hits identifiable). The pair is in the
     WARN message body only — never OTel log attributes promoted to Loki labels. It is a **counter
     only** — it suppresses nothing; D-38's decision state stays at the writer. The table is not pruned by retention (the outbox prunes delivered rows at `drained_at +
     7 days`, `app/jobs/evaluation.py:32, 133-138`, so a 7-day outbox lookup would count every longer hold
     as an orphan); strategies are never hard-deleted, so it holds ≤ 1 row per pair;
  4. send via `app/engine/strategy_alerts.py` (payloads of `live_loop.py:1040-1070` after the 382 merge) with
     `EmitAlertRequest.idempotency_key = user|strategy|symbol|bar_date|kind` (D-23); the ledger write
     keeps `"strategy_triggered:" + <same key>`. **Any** error — including one whose outcome is
     unknown — is retried in-attempt with bounded backoff (3 tries: 2 s, 8 s, 30 s) because notify
     dedups on the key; after that the row returns to `pending` and the job raises retryable;
  5. mark `delivered` (or, for a step-3 decision, `suppressed`) with `WHERE claimed_lease =
     job.lease_token AND state = 'sending'` (N6), returning the row; the delivered-position change above
     runs in the same transaction only when a row is returned;
  6. never `Succeeded` while the session has `pending` or `sending` rows; self-stop with rows left
     raises retryable — except as in recovery below.
  Sends run as ordinary awaits: no `asyncio.shield`, no `except BaseException`; a cancellation leaves
  the row `sending` under the job's lease, and the next attempt reclaims it (step 1) and resends under
  the same key.
- **"Latest" (one boundary, N6)**: S is latest while no `analysis.evaluation_runs` row exists for a later
  session. Step 3's `older_session` suppression, the recovery window and § 11's late-delivery bound all
  use it.
- **Recovery, bounded by time** (fifth-pass #5/#6, sixth-pass #4/#6): recovery lasts **while S is
  latest**. Continuation uses its own query — "the latest session whose evaluation run is done and
  that has `pending`/`sending` outbox rows" — and the abandonment sweep iterates **every** non-latest
  `eval_session` with `pending`/`sending` rows (using the `(eval_session)` partial index), so an older
  session never waits behind a newer one's dead-dispatch backoff; both are independent of `_WINDOW_SQL`, which keeps a
  session only while `done_at IS NULL OR closed_at IS NULL` (`evaluation_ensure.py:46`) (N2). A self-stop that made
  progress (≥ 1 row `delivered` in this attempt) returns `Succeeded` with a `continuation` flag; a
  self-stop with no progress raises retryable. The evaluation ensure, every tick, reads `pipeline_jobs`
  (not the per-process `_enqueued` set, `evaluation_ensure.py:261`) for S's dispatch jobs; if none is
  `ready`/`running` and S has `pending` or `sending` rows it enqueues `evaluation.dispatch` under the
  continuation epoch `S~c<n>`, `n` = 1 + the highest existing continuation for S; every continuation
  job reuses `run_id = aux_run_id(DISPATCH_KIND, S)` (`app/jobs/evaluation.py:179-180`), so the per-tick
  lookup is served by `idx_pipeline_jobs_run_id` (`migrations/031…up.sql:40-41`). After a `Succeeded`
  continuation it enqueues at once; after a `dead` one it waits `min(5 min · 2^(d−1), 60 min)` since that
  job's `finished_at`, `d` = consecutive dead `evaluation.dispatch` jobs for S — the initial job
  (epoch `S`) or a continuation (`S~c<n>`) — matching AC-28 (reviewer obligation 6). A dispatch-only parser
  `parse_dispatch_epoch` accepts `YYYY-MM-DD` and `YYYY-MM-DD~c<n>` (n ≥ 1), returns the session and
  raises `PermanentJobError` otherwise; the shared `parse_session_epoch` (`app/jobs/evaluation.py:164-168`,
  also used by retention at `:291`) is unchanged. `analysis.evaluation.dispatch_dead` (a dashboard counter; the
  generic `analysis.pipeline.attempts` has only `outcome`, `app/telemetry.py:659-661`) is counted
  **once per session** (first dead dispatch of S), with ERROR `evaluation dispatch dead` logged at the
  same point; the alert pages on that log line, once per session (D-62). **Marker** (reviewer fix 5):
  the evaluation ensure (`app/engine/evaluation_ensure.py`) claims it with `UPDATE analysis.evaluation_runs
  SET dispatch_dead_at = now() WHERE session_date = S AND dispatch_dead_at IS NULL RETURNING 1`, and
  counts and logs only when a row returns — once per session across instances (the reaper is
  kind-agnostic). When S stops
  being latest and no dispatch job for S is `ready`/`running`, the ensure marks S's rows `WHERE state IN
  ('pending','sending')` as `suppressed{older_session}` (an exit row so swept also deletes the pair's
  `evaluation_delivered_position` row in that `UPDATE`'s transaction, D-46) — run only when no dispatch
  job is `ready`/`running`, so a `sending` row there is orphaned and logs WARN `evaluation
  dispatch abandoned: session=S rows=<n>` once. With `evaluation_enabled` false the ensure returns early
  (`evaluation_ensure.py:270-271`) so neither continuation nor abandonment runs; the kill-switch page
  (D-21) covers that state.
- **Window query** (fifth-pass #6): retiring parity removes the `evaluation_parity` condition and
  column from `_WINDOW_SQL` (`evaluation_ensure.py:38-50`) and the `enqueue_parity` call from `_closing`
  (`:346-352`); otherwise a session would stay in the window forever and enqueue a kind with no
  handler (`pipeline_jobs.py:29`). Analysis `034` deletes `ready`/`dead` `evaluation.parity`,
  `evaluation.legacy_parity_opportunity` and `evaluation.legacy_parity_readiness` jobs.
- **Duplicates: zero** (D-23). `EmitAlertRequest` gains `string idempotency_key = 10` (additive, C-09;
  `buf breaking` passes; fields 1–9 used). Notify migration `006_alert_idempotency` adds
  `notify.alerts.idempotency_key text NULL` and a unique partial index on `(source_service,
  idempotency_key) WHERE idempotency_key IS NOT NULL` (details § 9). `persistAndBroadcast` (`services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts:81`) inserts
  with `ON CONFLICT DO NOTHING RETURNING`; on conflict it returns the stored `alert_id`/`created_at` and
  skips the `StreamAlerts` broadcast, history, Web Push and fan-out (`dispatchSideChannels`). An empty
  key keeps today's behaviour for every other caller. The key embeds `bar_date`, so it never collides
  across sessions.
- Latest-session-only holds except for D-32's `caught_up` rows. A flip after a session's dispatch
  delivers nothing for it.
- **Caught-up transitions (D-32, D-34)** — operator-ruled exceptions to 369's "only D's own
  transition" insert rule (369 `design.md:315`) and to FR-5's older-bar suppression. 369's `fold_state`
  labels a fold `caught_up` whenever the prior row's bar is in the 400-day window and is not D−1
  (`app/jobs/evaluation_strategy.py:117-130`; prior = newest `failure IS NULL` row,
  `app/jobs/evaluation_symbol.py:58-68`), which also covers pairs that were merely outside the universe.
  The evaluation of session D inserts **one** caught-up outbox row for a pair only if all hold:
  - **evaluation gap, defined on retained data**: a skipped session s in `(P.bar_date, D)` counts as
    **outside the universe** only when the user's `data_stage_users` row for s is `snapshotted` **and**
    the evaluation run for s is closed **and** the symbol is **not** in `data_stage_universe(s, user ∪
    SYSTEM_IDENTITY)` (D-39: no "with a bar" clause). Every other skipped session is a gap — this covers
    a missing or late bar (vendor gap, `fetch_failed`, `no_vendor_data`, later backfilled), and
    failure/deferred rows (pruned after `RESULT_KEEP_DAYS = 7`, `app/jobs/evaluation.py:31, 117, 299`),
    unsnapshotted users, `evaluation_enabled = false` and unclosed runs (369 `@AC-71`). A caught-up row is
    written only if **no** skipped session is outside. If any skipped session is older than
    `max(30, retention_days)` (`data_stage.py:197`; a pruned `data_stage_users` row would look like "no
    snapshotted row"), the answer is unknown → no caught-up row. A strategy deactivated and later
    reactivated is a gap (D-35): reactivation can send one caught-up alert for the net change while it
    was off; no activation history is stored;
  - **net state change (D-34)**: the fold's end state before D's own bar ≠ `P.in_position`; an
    entry-then-exit inside the gap sends nothing (recoverable from stored state, no `fold_state`
    signature change);
  - **deny**: no caught-up **entry** when D's outcome has `entry_denied` set (`deny_list` or
    `fundamentals_unavailable`) — the fold applies `_apply_transition` without deny (369
    `design.md:303`, `evaluation_strategy.py:121-129`, `live_loop.py:252-255`; ledger
    `fails.md:1540-1548`); caught-up **exits** stay allowed;
  - not a `replayed` fold (a seed bar is a replayed fold — no separate condition); **bar-date bound**: `bar_date >= D − OUTBOX_KEEP_DAYS` (7 days,
    `app/jobs/evaluation.py:32`) — a net transition older than that is not alerted.
  - **Orphan exit (D-36, D-37, D-38 amended by D-40 — BINDING, writer time)**: stated as a state
    function evaluated per pair in the same `_write_user` block (`app/jobs/evaluation_symbol.py:155-189`)
    over the rows actually inserted. Inputs:
    - `P_in` = the prior good row's `in_position` (`_PRIOR_SQL`, `evaluation_symbol.py:58-68`); **an
      absent P reads as `P_in = false`** (369's fold then replays, `evaluation_strategy.py:117, 132`);
    - `s_pre` = the fold's state before D's own bar; `r_in` = the written result row's `in_position`;
    - `own_entry` / `own_exit` = D's own `decision`;
    - `cu_entry` = `¬P_in ∧ s_pre` (a net caught-up entry candidate);
    - `mark_before` = a row exists in `analysis.evaluation_orphan_exit` for the pair.
    Rules:
    - `entered = own_entry ∨ cu_entry`
    - `withheld = (cu_entry ∧ one of the five D-37 reasons: deny_list/fundamentals_unavailable,
      a skipped session outside the universe, bar_date < D − OUTBOX_KEEP_DAYS, unknown retention, a
      replayed fold) ∨ (own_entry ∧ state_source = 'replayed')` (D-40);
    - every **exit** row inserted for the pair (own or caught-up) is written `suppressed{orphan_exit}`
      (with `drained_at` set) iff `mark_before ∨ (cu_entry ∧ withheld)`, else `pending` (with
      `drained_at` NULL) — as `034`'s `CHECK ((state IN ('pending','sending')) = (drained_at IS NULL))`
      requires; in the same transaction, an inserted `orphan_exit` row also deletes the pair's
      `analysis.evaluation_delivered_position` row (D-46, reviewer fix 6);
    - `mark_after = r_in ∧ (entered ? withheld : mark_before)` — upsert (`ON CONFLICT` re-mark) when
      true, delete when false.
    The own replayed entry itself is suppressed `replayed` by the dispatcher (§ 3 step 3), as today.
    Only good rows (`failure IS NULL`) evaluate the function; the closing pass's `deferred`/`unrun` rows
    (`evaluation.py:82-91`) leave the mark unchanged. An entry-then-exit inside a gap with no net change
    (D-34) keeps the mark (row 18 of the § 9 truth table). **Invariant (writer time only)**: after the
    block, the mark exists exactly when stored state is in position and the entry that put it there was
    withheld **by the writer**; dispatch-time suppression is not covered (§ 11).
    **Inputs to the writer (objection 3)**: `StrategyOutcome` (`app/jobs/evaluation_strategy.py:80-103`)
    gains non-column fields `pre_d_in_position`, `caught_up_kind`, `caught_up_bar_date`,
    `withheld_reason`; `_column` reads only `_RESULT_COLUMNS` (`evaluation_symbol.py:83-102, 132-136`),
    so they never reach SQL. The result insert's `RETURNING strategy_id, …` (`:112`) identifies which
    outcomes were inserted (`strategy_id` is unique among `fresh`, `:164`), and the writer reads the
    fields from those outcomes. Chosen over new result columns: the values are needed only inside the
    same transaction, so no schema churn and no backfill.
    **Writer restructure (S-4)**: `_write_user` (`app/jobs/evaluation_symbol.py:155-189`) runs the mark
    function for **every** inserted good row, including `decision = 'neither'` — before, and no longer
    behind, the early return at `:175-177` (truth-table rows 12, 14, 15, 18; rows 14 and 15 clear); `_OUTBOX_SQL`'s
    `RETURNING` becomes `(strategy_id, bar_date, kind)`, because one strategy can yield a caught-up and an
    own row; `telemetry.record_evaluation_outbox` (`:335`) records `pending` and
    `suppressed{orphan_exit}` separately. Ledger `fails.md:1540-1543`: enumerate every caller of a
    transition-state flag.
    **Mark table**: `analysis.evaluation_orphan_exit(user_id, strategy_id, symbol, set_session, PRIMARY KEY
    (user_id, strategy_id, symbol), FOREIGN KEY (user_id, strategy_id) REFERENCES analysis.strategies ON
    DELETE CASCADE)` (migration `034`). No retention deletion. Strategies are never hard-deleted —
    `StrategyOperation` has only REGISTER/UPDATE/DEACTIVATE/REACTIVATE
    (`packages/proto/analysis/v1/analysis.proto:406-412`); only migration assertions delete rows
    (`scripts/migration-assertions/analysis-029.sql:6, 58`) — so the cascade is effectively dead and a
    deactivated strategy's marks persist until a reactivated evaluation clears them by state. The FK is
    kept. One row per pair, no growth. `suppress_reason` gains `orphan_exit`.
    **Vendor-gap sessions (S-a)**: a session whose bar is missing writes no result row for the symbol at
    all (the symbol job's universe joins `analysis.symbol_bar`, `app/jobs/evaluation.py:37-48`), so no
    write block runs, the mark is untouched, and P stays the last good row before the gap; at the next
    evaluated session the gap is a skipped session (D-39) and the function above applies.
  The row has kind `entry`/`exit` (the net transition), the `bar_date` of the latest missed transition
  of that kind (X), `caught_up = true`, `eval_session = D`, `state_source = 'caught_up'` (always: a
  `chained` fold has no bars between P and D, `evaluation_strategy.py:130`), `fingerprint` = D's result
  fingerprint (the definition that evaluated X's bar in the same series), `bar_time` = X's bar time from
  the fold's bars, and `conviction` = X's (`decisions[i].conviction` at X, the value the live loop would
  have sent at the transition; D's conviction describes a different bar). The `Caught up:` payload
  carries the strategy, symbol, kind, X, D and X's conviction, with tags `caught_up` and
  `bar_date:<X>`. **One transition per bar** (spec detail, § 9):
  for `entry`/`exit` the insert guard ignores kind and `caught_up`; it stays kind-keyed only for
  `fundamentals_unavailable` (D-15), so a late run for session X cannot add X's own row after D's
  caught-up row for bar X. **Parameter split (objection 4)**: today `_OUTBOX_SQL`
  (`evaluation_symbol.py:114-125`) binds `$3` as both the inserted `bar_date` and the guard's
  `bar_date`. 381 binds `$3` = `eval_session` (D, scalar) and adds per-row arrays `bar_date[]` (X for
  a caught-up row, D otherwise), `caught_up[]`, `state[]`, `suppress_reason[]`; `drained_at` is set
  where `state = 'suppressed'`. The guard compares `o.bar_date = t.bar_date` and, for `t.kind IN
  ('entry','exit')`, `o.kind IN ('entry','exit')`, else `o.kind = t.kind` (S4). The dispatcher judges it by `eval_session` for the latest
  check; the idempotency key `user|strategy|symbol|bar_date|kind` keeps it exactly-once. Alert text:
  title prefix `Caught up:`, body "`<strategy>` entered `<symbol>` on `<bar_date>` (detected `<D>`)"
  (exit: "exited"). Scope: **381**, not the precursor — before 381 the outbox is never delivered, so the
  rows would have no consumer and would only lengthen the precursor's deploy hold; the writer change
  merges with the dispatcher that reads it. Migration `034` adds `caught_up boolean NOT NULL DEFAULT
  false` and `eval_session date NOT NULL` (backfilled to `bar_date`; the writer sets `D` for caught-up
  rows, `bar_date` otherwise) to the outbox; its down deletes `caught_up` rows first.
- **D-15**: kind `fundamentals_unavailable`, written only when the previous canonical row for the pair
  was not `entry_denied = 'fundamentals_unavailable'` (`app/jobs/evaluation_strategy.py:257`); writer
  guard keyed on kind (`app/jobs/evaluation_symbol.py:120-122`); kind CHECK extended. A pair evaluated
  after a gap re-alerts once (accepted). It is not a position transition, so the dispatcher's
  `replayed` reason never applies to it (D-44).

## 4. Read path (FR-7)

### 4.1 Readiness

Projection only; a pair with no row gets `not_evaluated = true` (additive field on `SymbolReadiness`).
An edited strategy is served its last evaluated row, under the old definition, until the next close:
`latest` orders by `bar_date DESC, (def_fingerprint = current) DESC`
(`app/repositories/strategy_eval_results.py:10-16`, `servicer.py:4426-4434`, 369 `design.md:360, 391`) —
the fingerprint is a preference, not a filter. **D-33 (readiness base)**: readiness keeps 369's
newest-row base (`latest`, **no** S cap) and falls back **only** when that newest row is `deferred`: it
then serves the newest good row (failure NULL) older than it within `max(30, retention_days)`; any other
newest row is served as today (369 `@AC-25`, `@AC-51`, `@AC-52`, `@AC-53`, `@AC-69` PRESERVE; `@AC-54`
CHANGE, G3). Decide keeps the S cap (§ 4.2). In the evening, while S+1 is in flight, Decide (capped at S)
and Watchlist (newest row, possibly S+1) can differ by one session — as before D-33. **As of**: an
additive per-symbol `SymbolReadiness.as_of_session` (field 8, beside `not_evaluated` = 7; C-09).

### 4.2 Opportunities (binding input to the precursor)

**Session snapshot (D-22, D-24, D-25, D-26)**, built by the precursor in 368's universe job (§ 2.1):
signals — per-user own-scope rows plus `SYSTEM_IDENTITY` rows, each with best conviction, direction,
headline and the fundsignal flag; bindings — the user's watchlist `(symbol, strategy_id)` pairs; held —
`data_stage_universe.held`. Reads are pure DB: **zero** ingest and **zero** portfolio calls (ANALYSIS-14,
D-26); a position bought or a symbol bound intraday shows its new state after the next close. Read for `(session, user, symbol)`: best = max conviction over the user's row ∪ the
system row (legacy took the max over own ∪ system, `servicer.py:6841-6848, 6003-6005`); fundsignal
membership comes from the system row (fundsignal signals are emitted by `system`). **Fail-open trigger
(N5)**: the session's `SYSTEM_IDENTITY` `data_stage_users` row has `signals_truncated`, or
`snapshotted = false` (the budget case, `data_stage.py:184-191`), or does not exist
(`failed_source = 'system_signals'` is no longer written after D-24). Outcomes are counted in
`analysis.data_stage.signal_snapshot{outcome = ok|truncated|failed}`. The snapshot is refreshed once
per session; intraday signals are not seen until the next session (D-22). Read paths make **zero**
ingest calls; the rev-5 read-path drain is withdrawn.

**Read session (D-31, generalising D-30)**: every user reads the newest session S whose
`evaluation_runs.done_at` is set **and** whose `data_stage_users` row for the user is `snapshotted`.
Signals, bindings and held come from S.

**Fallback predicate (D-31, Decide only; readiness uses § 4.1's newest-row base; a new query, not
`_LATEST_SQL`)**: every unevaluated pair already has
an S row with `failure = 'deferred'` (pass 3 keeps deferred, `app/jobs/evaluation_symbol.py:316-317`;
closing inserts `'deferred'`/`'unrun'`, `app/jobs/evaluation.py:82-91`), and `_LATEST_SQL` has no
failure filter (`strategy_eval_results.py:10-16`). So, per (user, strategy, symbol) for the user's
currently **active** strategies (else D-27(b) breaks):
- the S row is served when it exists and `failure` is NULL, `evaluation_failed`, `data_unavailable`
  or `formula_unreadable` (failures stay failures);
- only when the S row is absent or `failure = 'deferred'`, the newest row with `failure IS NULL AND
  bar_date <= S AND bar_date >= S − max(30, retention_days)` is served (the `<= S` bound stops an
  in-flight S+1 row leaking during the evening run; `data_stage.py:52, 197`), ordered `bar_date DESC,
  (def_fingerprint = current) DESC, computed_at, def_fingerprint` — exactly one row per pair; results
  retention never prunes a pair's newest row (`evaluation.py:104-131`, `RESULT_KEEP_DAYS = 7` removes
  only superseded rows);
- otherwise the S row (deferred) is served as today.
Each row carries its own as-of session (`session_date`, field 26, per row); a page can mix sessions. A
pair with no good row in the bound is served deferred; a user missed for longer than the bound sees an
empty page.

`_projection_opportunities(user_id, session)`:
1. **Pair filter** (fifth-pass #2): keep a `strategy_eval_results` row iff `bound ∨ covered`, where
   bound = `(symbol, strategy_id)` is in the session's `data_stage_bindings` for the user, held =
   `data_stage_universe.held` (D-26), and covered = `live_enabled ∧
   live_coverage(...) == 'covered' ∧ (held ∨ snapshot has an active signal for the symbol)`.
   `live_coverage` alone returns `covered` for any held pair of a no-allowlist strategy
   (`evaluation_parity.py:141-142`) and for every snapshot symbol of a signal-eligible strategy
   (`:145-146`); the signal conjunct restores the legacy **queue** rule 2b (`servicer.py:5876-5884`).
   It applies to this read filter only; the dispatcher keeps `live_coverage` unchanged (§ 3 step 3).
   *(385 D-23 as reopened by D-27:)* `covered` is computed on **pre-deny coverage**: `live_coverage` with
   `denied_symbols` treated as empty, in a builder-only variant `live_coverage_pre_deny`. The dispatcher's
   `live_coverage` is unchanged (§ 3). For the blend strategy, `live_coverage` returns `not_covered`, so
   instead `covered = live_enabled ∧ engine.fundamentals_blend_enabled ∧ (the system snapshot row marks
   the symbol fundsignal ∨ the N5 fail-open trigger)`, with no `¬denied` conjunct. Rule 3 then turns
   denied pairs into muted rows. A held ∧ denied pair, including a blend exit row, keeps its row.
2. **Unattributed rows are not produced** (D-20): no `(symbol, "")` rows; signals still surface through
   `signal_confidence` on attributed rows.
3. **Deny / muted** (PRESERVE): `entry_denied = 'deny_list'` (`migrations/033…up.sql:24`) → `muted`,
   provenance `denied`. *(385 D-22(b):)* A muted ∧ ¬held row carries a 0/0 readiness placeholder (legacy
   `servicer.py:5758, 6021-6026`), even though 369 stores a full trace for `entry_denied = 'deny_list'`.
4. **Signal fields** (best conviction, direction, headline) read the snapshot as user ∪ system, with
   the user row winning a tie; `fundsignal` is read from the system row only (385 rev-3 fix 13); no row →
   no signal fields. **Thesis (D-25)**:
   `Opportunity.thesis` (field 6) = the best signal's `best_headline`; the field and its display are
   unchanged for the UI (`src/app/insights/opportunities/page.tsx:213, 672`) and the agent
   (`app/client.py:905`, `app/tools.py:1968`). **Which headline differs from legacy**: legacy keeps the
   headline of the first signal that raised the running best (`servicer.py:6004-6008`, set once), in
   drain order (newest first), so it is usually not the max-conviction signal's. Rev 8 **accepts** the
   max-conviction headline (consistent with `best_direction`) as a CHANGE (G4); `thesis` is not a
   comparator field.
5. **Blend read filter** (D-17 as amended by D-22): keep a blend row only if the system snapshot row
   marks the symbol `fundsignal` and `entry_denied` is not `fundamentals_unavailable`. **Fail open**: if
   the session's system snapshot is truncated or missing, a blend row whose symbol has no system row is
   kept with `blend_membership_unverified = true` (additive `Opportunity` field 27, owned by **381** — N8; the precursor uses an internal flag) and counted in
   `analysis.opportunity.blend_unverified`; it is never silently dropped.
6. **Action rule** (signed G4 CHANGE): `REDUCE` if held ∧ exit fires; else `_action_for(direction,
   held)` when a snapshot signal exists; else `ADD` if held; else `ENTER`. *(385 rev-3 fix 12:)*
   `_action_for` returns `None` for sell ∧ ¬held and for hold/watchlist; the rule then falls through to
   ADD if held, else ENTER.
7. `signal_confidence` = snapshot best conviction; `composite_score` / `symbol_score` unset; rank =
   conviction; `provenance` = `position` when held, `denied` when muted; `session_date`; live-quote
   overlay (D-14); `opportunity_actions` last. *(385 third-pass fix 3:)* Each row's readiness and
   conviction come from `exit_readiness` when the snapshot marks the symbol held, else from
   `entry_readiness` (legacy `servicer.py:6231-6232`). Muted ∧ ¬held rows are 0/0. A held ∧ denied row
   keeps its exit trace.

### 4.3 Strategy analytics

`queue_share` over the filtered projection rows of the user's read session S with D-31's per-pair
fallback (denominator change, G4);
`taken_count` from `opportunity_actions` and trading `ListOrders`.

## 5. Retirement (FR-8)

- **Shared module**: `app/engine/live_shared.py` receives `_apply_transition`, `_replay_state`
  (imported by `app/jobs/evaluation_strategy.py:13`), `strategy_symbols` (imported by
  `app/jobs/evaluation_parity.py:12`) and `live_coverage` (defined at `evaluation_parity.py:130`).
  Repointed tests: `tests/conftest.py`, `test_owner_header_guard.py`, `test_evaluation_imports.py`,
  `test_telemetry_instruments.py`, `test_analysis_servicer.py`, `test_fundamentals_formula_servicer.py`,
  `test_fundamentals_pit_pager.py`, `test_unreadable_formula.py`; deleted: `test_live_loop.py`,
  `test_live_loop_telemetry.py`, `test_live_loop_evaluates.py` (382), `test_strategy_cooldowns_repo.py`; new import-smoke test over every `app/` module. 382's
  `_row_to_strategy_definition` raise also reaches 369 (`evaluation_strategy.py:14`,
  `evaluation_parity.py:14`) — kept.
- **Kept**: `main.py` `_boot_recompute` → `servicer.recompute_unscored_pairs` (features 065/283).
- **Deleted** (by symbol): `LiveEvaluationLoop` and spawn `"live-loop"`; the entry-backfill spawn
  (`entry_backfill.run_once`); `run_opportunity_refresh_forever` / `"opportunity-refresh"`;
  `run_readiness_materializer_forever` / `"readiness-materializer"`; modules `app/engine/live_loop.py`,
  `live_loop_telemetry.py`, `entry_backfill.py`;
  `app/repositories/{readiness_cache,opportunity_compute_state,strategy_cooldowns,opportunities}.py`;
  `app/jobs/evaluation_parity.py`; the precursor's `evaluation.legacy_parity_opportunity` and `evaluation.legacy_parity_readiness`
  (with 385's C-11 file-keyed lint exception and its port, `app/jobs/evaluation_legacy_opportunity.py`); servicer methods
  `_compute_opportunities`, `_kick_opportunity_recompute`, `_kick_opportunity_retry`,
  `_kick_readiness_refresh`, `_replace_and_stamp_compute_state`, `_retry_unavailable_symbols`,
  `_read_opportunity_queue`, `_opportunity_refresh_tick`, `_opportunity_refresh_hour`,
  `_readiness_materializer_tick`, `_readiness_materializer_hour`, `_materialize_readiness_for_owner`,
  `_live_only_cycle_days`, `_log_live_only_shortfall`, `_read_source` and the legacy branches of
  `EvaluateReadiness` / `GetWatchlistReadiness`; 382's additions, re-checked against the **merged** code
  (`main-dev` `c850cca2`, merged into this branch): in `live_loop.py` `ClosedBarCutoff`,
  `_LIVE_CALL_TIMEOUT_S`, `_LIVE_MD_TIMEOUT_S`, `_LIVE_EMIT_TIMEOUT_S`, `_COOLDOWN_WRITE_BUDGET_S`,
  `_PAIR_COMPUTE_DEADLINE_S`, `_MAX_CONSECUTIVE_TIMEOUTS`, `_PAIR_TIMEOUT_CODES`, `_is_pair_timeout`,
  `_pair_label`, `_trim`, the once-per-session memo and the `_last_alert_ts` "absent = never alerted"
  throttle fix (the throttle goes with the loop; the outbox's edge-triggered kinds replace it); in
  `main.py` (`:160-177`) the `ClosedBarCutoff` / `call_timeout_s` wiring; `strategy_cooldowns.py` (with
  382's `budget_s`) is deleted; the `analysis.live_loop.*` instruments — `pairs` (incl.
  `unreadable|timeout`), `drain_failures` (incl. `calendar`), `triggers`, `cycle.duration` and
  `truncated_pairs` (`live_loop.py:98-101`); 382's `fix-live-loop-evaluates.feature` scenarios RETIRE
  (G1, listed at `/sdd-spec` from the merged suite).
- **Deleted — `StrategyEvaluator(call_timeout_s=…)`** (D-29): the parameter, its pass-through in
  `for_owner` (`app/services/evaluator.py:246-280`) and the `DEADLINE_EXCEEDED` raise branch (`:721-726`)
  go with their only caller. 369 needs no per-call deadline: a hung call cannot hold a lease past
  `ATTEMPT_DEADLINE_S = 900` (`app/engine/job_graph.py:32, 531, 572-577`) and 369 caps work at
  `WORK_BUDGET_S = 600`, deferring the rest (`app/jobs/evaluation_symbol.py:30, 193-205`); a 30 s
  deadline would turn slow formulas into `deferred rpc` forever (`evaluation_strategy.py:174-177`). A
  future per-call deadline is a follow-up sized from O-1's p95 with its own C-16 row.
- **Telemetry**: the `record_live_loop_*` functions and their instruments in `app/telemetry.py:448-460,
  615-634` are deleted with the loop.
- **Keys retired** (namespace `analysis`): `engine.{alert_throttle_seconds, eval_interval_seconds,
  max_strategies_per_cycle}`; `opportunity.{empty_recompute_ttl_seconds, live_only_cycle_max_days,
  max_concurrent_bars_fetches, max_concurrent_candidates, max_live_held_symbols_per_compute,
  max_live_only_symbols_per_compute, max_live_strategies_per_symbol, max_universe_size, refresh_hour_utc,
  retry_seconds, startup_jitter_seconds, signal_rank_weight}`; `readiness.stale_after_seconds`;
  `readiness_materializer.{enabled, max_concurrent_bars_fetches, refresh_hour_utc, valid_window_hours}`;
  `projection.read_source`; `strategy.max_concurrent_entry_backfill`;
  `scoring.{signal_decay_half_life_hours, composite_shrinkage_k, composite_weight_readiness,
  composite_weight_signal, symbol_score_decay, strategy_weight_floor}`. **Kept**:
  `opportunity.{valid_window_hours, snooze_default_hours, live_enrich_ttl_seconds, live_enrich_timeout_ms,
  read_db_budget_ms}`, `engine.fundamentals_blend_*` (read by `fundsignal_loop`).
- **Inventories**: `node scripts/check-config-wiring.mjs --final` (seeded rows), a grep of code-default
  reads, `SCALAR_BOUNDS_REGISTRY` in `services/xstockstrat-config/src/grpc/configServiceImpl.ts`, and the
  key rows of `services/xstockstrat-analysis/CLAUDE.md` all list exactly the kept set after the change.
- **Config `064`**: up deletes the retired keys' rows (both environments, global and per-user) and seeds
  `pipeline.alert_delivery_enabled = false`; the bounds entries are removed in the same PR; down
  re-seeds the retired keys at their **code defaults** (not operator-set values) and deletes the switch.
- **Numbers are re-derived (reviewer obligation 4)**: every `034`, `33`, `34`, `064` and `006`
  reference in this design is re-derived at `/sdd-spec` — the precursor may shift the numbers
  (`context.md` S-4).
- **Analysis `034`** (one list; § 9 S1): outbox `state` CHECK → `('pending','sending','delivered',
  'suppressed')`; kind CHECK gains `fundamentals_unavailable`; `CHECK ((state = 'pending') = (drained_at
  IS NULL))` (`033 up.sql:44`) → `CHECK ((state IN ('pending','sending')) = (drained_at IS NULL))`;
  `analysis.evaluation_runs.dispatch_dead_at timestamptz NULL` (the once-per-session dead-dispatch
  marker, § 3; reviewer fix 5); outbox columns `claimed_lease text NULL`, `suppress_reason text NULL CHECK (… incl. orphan_exit)`,
  `caught_up boolean NOT NULL DEFAULT false`, `eval_session date` (added nullable, backfilled, then
  `NOT NULL`), `state_source text NULL CHECK (state_source IN ('chained','caught_up','replayed'))` (mirrors `033
  up.sql:23`; set at write time from the outcome, D-42; down drops it — NULL on pre-034 rows is not
  `replayed`, which is safe because `evaluation_delivery` is created empty, so `enabled_since` is after
  every pre-034 row and they are suppressed `before_enabled` first; the down → up rehearsal resets the
  same way); index on `(eval_session) WHERE state IN ('pending','sending')`. **Every CHECK `034` adds is
  explicitly named** (reviewer fix 6), and the up drops 033's by their names
  (`strategy_eval_outbox_kind_check`, `_state_check`, `_check`) before adding
  `strategy_eval_outbox_kind_v2_check`, `strategy_eval_outbox_state_v2_check`,
  `strategy_eval_outbox_drained_v2_check`, `strategy_eval_outbox_state_source_check`,
  `strategy_eval_outbox_suppress_reason_check` and
  `CONSTRAINT strategy_eval_outbox_suppressed_has_reason CHECK (state <> 'suppressed' OR suppress_reason IS NOT NULL) NOT VALID` — **permanently NOT VALID**
  (D-57: a `034` down → up re-creates NULL-reason rows); added as the **last** outbox statement of the up,
  after the `eval_session` backfill and `SET NOT NULL` — a NOT VALID CHECK is still enforced on every
  `UPDATE`, and the backfill updates every row, so adding it earlier would make the backfill fail on the
  pre-034 NULL-reason suppressed rows (reviewer fix 7)
  (pre-034 shadow rows keep a NULL reason; every new write is checked — so the old image's shadow `_DISPATCH_SQL`,
  `app/jobs/evaluation.py:95-101`, which sets `state = 'suppressed'` without a reason, **fails closed**);
  tables `evaluation_delivery` (with `first_enabled_at timestamptz NULL`, D-53) and `evaluation_orphan_exit` (FK to `analysis.strategies
  (user_id, strategy_id)` `ON DELETE CASCADE`); **renames, not drops (D-48)**, `strategy_cooldowns`,
  `opportunities`, `opportunity_compute_state` and `readiness_cache` to `_retired_381_<name>` (`ALTER
  TABLE … RENAME`; **tables only** — index and constraint names are unchanged: no FK, view or sequence
  references them, nothing re-creates them, and `analysis.strategies`' `ON DELETE CASCADE` touches only
  `evaluation_orphan_exit`).
  Down — one ordered list (reviewer fix 7): (1) `DROP CONSTRAINT` the suppress-reason CHECK by name;
  (2) delete `evaluation.dispatch` jobs in state `ready`, `running` or `waiting`
  (`migrations/031…up.sql:12, 26`) whose epoch contains `~c` (the old
  `parse_session_epoch` would raise `PermanentJobError`, `app/jobs/evaluation.py:164-168, 273`); (3)
  delete `caught_up` rows (§ 3); (4) one `UPDATE` sets rows `sending`/`delivered` → `suppressed` **and** `drained_at =
  coalesce(drained_at, now())` together (so 034's `drained_at` CHECK holds row by row); (5) `drained_at =
  coalesce(drained_at, now()) WHERE drained_at IS NULL AND state <> 'pending'` (safety net); (6) delete rows of kind
  `fundamentals_unavailable`; (7) drop 034's named CHECKs and restore 033's as **explicitly named** constraints —
  `CONSTRAINT strategy_eval_outbox_kind_check` (`033 up.sql:40`), `CONSTRAINT
  strategy_eval_outbox_state_check` (`:42`) and `CONSTRAINT strategy_eval_outbox_check` (`:44`) — the
  names Postgres generated in 033 (confirmed with `\d` at `/sdd-spec`), so up → down → up is
  deterministic;
  (8) drop the new columns (incl. `evaluation_runs.dispatch_dead_at`); (9) drop `evaluation_delivery`, `evaluation_orphan_exit` and
  `evaluation_delivered_position`; (10) rename the four `_retired_381_*` tables back; (11) recreate
  `idx_strategy_eval_outbox_pending`. Renaming the tables back gives a rolled-back old build its state, a few hours stale
  (the old loop hydrates cooldowns at boot, `app/engine/live_loop.py:406-422`, `:249, 263-265`;
  `migrations/009_strategy_cooldowns.up.sql:2-4`; 030's `live_only_cursor` survives). The `real_pg`
  up → down → up test asserts rows in the four tables survive. **Follow-up** (named, owner: the
  analysis service owner, after the soak): a later analysis migration drops the `_retired_381_*`
  tables. Still one `034` (D-43).
  `034` deletes **every** non-`succeeded` `evaluation.parity` / `evaluation.legacy_parity_opportunity` /
  `evaluation.legacy_parity_readiness` job; the
  new image deletes them once more **at boot** (not per tick), independent of `evaluation_enabled` (the
  ensure returns early when it is off, `evaluation_ensure.py:270-271`), since `CLAIM_SQL` claims only
  registered kinds (`app/repositories/pipeline_jobs.py:29`).
- `034` adds `analysis.evaluation_delivered_position` (D-46) and drops
  `idx_strategy_eval_outbox_pending` (`033 up.sql:46`, `(created_at) WHERE state = 'pending'`) — its only
  user, the shadow `_DISPATCH_SQL` (`app/jobs/evaluation.py:94-100`), is replaced by the claim ordered
  `bar_date, created_at` on `eval_session`; down recreates it and drops the new table. The `real_pg`
  up → down → up test covers `evaluation_delivered_position` rows.
- Retention (`app/jobs/evaluation.py:133-138`) prunes `delivered` like `suppressed`.
- **Notify `006_alert_idempotency`** (D-23): column + unique partial index (§ 3); down drops both. A
  `real_pg` test proves a repeated key returns the first `alert_id` and broadcasts nothing.

## 6. Rollout

- 382, 325, 330, 337 merged; precursor deployed; the deploy hold starts with session 1 (§ 2.4).
- Before the soak: Grafana step (a) (import the new rules, below).
- After the window: soak the 381 build on homelab only, ≥ 1 session with delivery off. **Mechanics
  (D-61)**: turn `HOMELAB_STAGING_ENABLED` off (so `main-dev` pushes skip homelab, `deploy-dev.yml:42,
  54-62`) — first **record the last homelab-deployed pre-381 tag** (the rehearsal's old-build tag; its
  migrator image was built while the var was on, `deploy-dev.yml:42`); dispatch `homelab-images.yml` on
  the feature ref with `ui_theme: staging` (`:8-12`; it builds the migrator, `:1-2, 33`); dispatch
  `deploy-homelab.yml` with the tag it prints. **Migration freeze (D-63)**: from soak start until the 381
  merge, no PR that adds an analysis, config or notify migration merges into `main-dev` — the soak
  applies `034`/`064`/`006` to homelab before `main-dev` reserves those numbers, so a competing `064`
  would force 381 to renumber and homelab would skip the other feature's `064` for ever
  (`docs/patterns/database.md:96-98` covers only the duplicate-number race); other PRs may merge until
  D-61's full freeze. **Re-soak** (D-50-gated, reviewer obligation 8): if 381's own `034`/`064`/`006`
  content changes after the soak deploy, rebuild with `homelab-images.yml` **first**, then run the downs
  (`034`, `064`, `006`) **last**, immediately before the redeploy — a `006`-down under the running 381
  notify breaks `EmitAlert` inserts — and redeploy at once; homelab otherwise keeps the old content under
  the same version numbers. **Soak baseline** (reviewer obligation 4): the branch includes current
  `main-dev`, and `db-migrate.sh version` on homelab equals `main-dev`'s maxima for analysis, config and
  notify before the soak deploy — otherwise the ahead check (`scripts/db-migrate.sh:66-72`) silently skips
  381's file; before every down, confirm the database version equals 381's file (ledger
  `fails.md:2821`). **Rehearsal = exactly the recovery steps**
  (reviewer fix 9): `034`-down + redeploy of the old build, with `064` and `006` left applied as the real
  recovery leaves them; then redeploy the 381 build. The soak deploy, the rehearsal redeploys and the
  final redeploy are 381 deploys: each runs only inside the D-50 window and after the precondition
  query passes on homelab staging (reviewer fix 3). During the soak homelab sends no strategy alerts.
  The unscoped `xstk-analysis-no-scoring` (`packages/otel/alerts/alert-rules.yaml:131, 147`) still sees
  DO staging's live loop, so **DO staging is not torn down during the soak** (a teardown would make it
  page); if one is unavoidable, delete that rule first (decision: keep the rule, hold teardowns).
- **Freeze (D-61)**: turn `HOMELAB_STAGING_ENABLED` back on and confirm it (`deploy-dev.yml:42, 57`)
  just before the 381 merge, and merge **no other PR** into `main-dev` between re-enabling it and the
  381 merge — any such push would deploy pre-381 images onto homelab's `034` schema
  (`deploy-dev.yml:54-62`). **Checklist** (reviewer fix 3): (i) the pre-381 tag is recorded before the
  var goes off (soak step); (ii) re-enable the var only when no `deploy-dev` run is queued or in progress
  (its homelab job's start condition reads the var, `deploy-dev.yml:57`, and the `deploy-homelab` group
  does not cancel in progress, `deploy-homelab.yml:54-56`); (iii) after the merge, confirm homelab runs
  the merge SHA; (iv) on a freeze breach, immediately dispatch `deploy-homelab.yml` with the soak tag or
  the merge SHA (the feature branch must still exist for the soak tag — `deploy-homelab.yml:81`
  resolves it with `git rev-parse` — so keep it until the merge, reviewer obligation 8). Optional: a
  temporary branch-protection lock on `main-dev`. **Back door (reviewer obligation 3)**:
  `sync-main-to-maindev.yml` merges every push to `main` into `main-dev` with a PAT and triggers
  `deploy-dev` (`:4, 22, 56-67`) — so from soak start to the merge, no push to `main` (Dependabot
  auto-merge off) or disable that workflow; any branch lock must also cover PAT pushes (ledger
  `fails.md:3461-3463`).
- **Pre-merge dry run (reviewer obligation 2)**: inside the D-50 window, beside the CHECK-name `\d`
  check, run `034` up then down against DO staging inside `BEGIN … ROLLBACK` with `psql` on `:25060`
  (`034` has no `CONCURRENTLY` and no `COMMIT`).
- **DO staging must be up at the merge** (reviewer fix 8): a merge while it is torn down fails its DO
  deploy. If `staging-up.yml` later recreates it with `latest-dev`, that is the first 381 deploy to DO's
  database — run the D-50 window + precondition before that `staging-up` (ledger `fails.md:2821`).
- Merge with § 2.4 sign-off, O-1 (FR-2) and the soak result in `context.md`.
- **Deploy timing (D-43)**: one `034`, no expand/contract split. The `db-migrator` PRE_DEPLOY job
  (`docs/patterns/database.md:40`) runs `034` while the old image still serves: the old `_OUTBOX_SQL`
  (`evaluation_symbol.py:114-125`) does not write `eval_session` → its transaction aborts; the dropped
  `opportunities`, `strategy_cooldowns` and `readiness_cache` break the old live loop and
  `ListOpportunities`. So deploy only when the pipeline is idle. **Scope (D-55)**: 381's rollout covers
  only the environments that exist — DO staging (`staging/digitalocean`, the DO dev app) and homelab
  staging (`staging/homelab`); there is no DO or homelab production. **Enforcement (D-50)** — both
  conditions, before the merge to `main-dev` (which auto-deploys both):
  1. **window**: the merge starts ≥ 60 min before the next close +
     `pipeline.data_stage_delay_minutes`, or on a weekend (a DO deployment can take ~15 min to reach
     `ACTIVE`, `docs/patterns/ci-overview.md:70`);
  2. **bounded precondition query**, `_WINDOW_SQL`'s shape without the parity clause
     (`evaluation_ensure.py:38-50`): no row from `analysis.data_stage_runs d LEFT JOIN
     analysis.evaluation_runs e ON e.session_date = d.session_date WHERE d.done_at >= now() − 7 days AND
     (e.session_date IS NULL OR e.done_at IS NULL OR e.closed_at IS NULL)` (`:46`); no
     `analysis.data_stage_runs` row with `done_at IS NULL AND pass_created_at > now() − 3 h`
     (`_RUNNING_SQL`, `:85-88`); no `ready`/`running` `evaluation.*` job. Older stuck rows are **listed
     as items to resolve**, not blockers. It runs against both databases the merge deploys to: DO
     staging and homelab staging (D-55). **Waiver
     (reviewer fix 9)**: where `pipeline.evaluation_enabled = false` the evaluation-run clause is never
     empty, so it is waived there (with evaluation off the old image writes no outbox rows).
  The gate is a `merge-order.md` row and a merge-checklist item (§ 9). **Follow-up (not a 381
  obligation, D-55)**: a future production environment (homelab production after the homelab move) is
  out of 381's scope and must adopt this § 6 checklist — precondition, window, delivery-on and Grafana
  steps — before its own delivery flip. Its two triggers (reviewer fix 6): `prod-up.yml` (`:14-17`, an
  `image_tag` input defaulting to `latest`, recreating DO prod against the dormant prod database —
  `prod-down.yml:6-7`) and turning on `vars.HOMELAB_PRODUCTION_ENABLED` (`deploy-prod.yml:56`). Until
  then a promotion's DO prod deploy is a failed no-op (`deploy.yml:68-74`, "found 0"); ledger
  `fails.md:2821` (establish that an object exists before scoping it). Leftover parity jobs: § 5.
  Ledger `fails.md:3609-3611` (every reader of a changed table).
- **Homelab (rollout check, D-49)**: `deploy/homelab/compose.yml:41-46` runs `db-migrator` as a
  one-shot service that every service `depends_on` with `service_completed_successfully` (e.g.
  `:64-66`), so the old containers run until they are recreated after `db-migrator`. Confirm the
  overlap in homelab-edge `docs/runbooks/deploy-compose-app.md` § 4.1 (`docs/patterns/ci-overview.md:85`);
  the precondition applies either way.
- **Snapshot before deploy (D-49)**: record operator-set values of the keys `064` retires — its down
  re-seeds **code defaults**, not operator values.
- **Recovery step (D-47, widened by D-49, bounded by D-52 with D-53's predicate)**: **only while
  `analysis.evaluation_delivery.first_enabled_at IS NULL` (or there is no row)** — delivery never turned
  on; an "off" no longer deletes the row (D-53), so emptiness is not the test. After the flip, recovery is
  forward-only (D-52). Within that bound, after **any** failed or rolled-back deploy, DO or homelab — a DO deployment that does not go live after the PRE_DEPLOY `034` ran, DO's automated
  rollback (`docs/patterns/database.md:124-134`: a rollback restores images, not schema; the ahead rule
  skips the newer schema), or homelab's self-rollback (`docs/patterns/ci-overview.md:85`) — then before
  the next close + `pipeline.data_stage_delay_minutes` either redeploy successfully or run analysis
  `034`-down and redeploy the old build (reviewer fix 1). **DO staging** (split, reviewer obligation 1):
  **(A) 381 never became `ACTIVE`** (failed deploy or DO's automated rollback) → `034`-down only; the old
  containers were never restarted. **(B) 381 is `ACTIVE`** → `034`-down, then a DO console rollback to
  the pre-381 deployment, then **commit** the rollback once it is `ACTIVE` — never revert it (a revert
  redeploys 381 and its PRE_DEPLOY re-applies `034` outside the window), and a pinned app blocks the
  forward-fix deploy (`deploy.yml:120` updates sources from the branch). `/sdd-spec` confirms DO's
  pin/commit behaviour and whether a console rollback re-runs PRE_DEPLOY (the old migrator is a no-op at
  33 either way). `deploy.yml` is `workflow_call` only and `staging-up.yml` does not redeploy an existing
  app. The next `main-dev` push redeploys 381 and its migrator re-applies `034`, so `main-dev` stays
  frozen until the forward fix merges. **Homelab**: `034`-down, then
  `deploy-homelab.yml` dispatched with the recorded pre-381 tag. **No revert PR**: CI blocks it — the
  migration-order gate refuses a deleted up-file (`scripts/check-migration-order.py:54-66`, F-01;
  `ci.yml:1023-1043`) and `buf breaking` (default rules, no `breaking` block in
  `packages/proto/buf.yaml`; `ci.yml:239-256`) refuses deleting `EmitAlertRequest.idempotency_key = 10`,
  `SymbolReadiness` 7/8 and `Opportunity` 27. Once the database is dirty, PRE_DEPLOY and DO's automated
  rollback stop until it is cleared (`database.md:124-125`). Ledger `fails.md:2821`. The ahead rule keeps
  config `064` and notify `006` safe for the old build (`docs/patterns/database.md:126-134`). After the
  old build is live, **re-import `xstk-analysis-no-scoring` scoped to every stack running the old
  build** (its live loop is back)
  and delete it again on the next 381 deploy (reviewer fix 5). `db-migrate.sh` has no `down` (`database.md:117-119`), so the
  down is a raw `migrate -path services/xstockstrat-analysis/migrations -database
  "$DATABASE_URL&x-migrations-table=analysis_schema_migrations" goto 33` (`?x-migrations-table=` when
  `DATABASE_URL` has no query string, `database.md:108-111`) over the direct `:25060` port, run with
  the **381 release's** migrations directory (a checkout of the 381 commit, or inside the 381 migrator
  image — the old build has no `034` down file), by the DBA + the analysis service owner (approval
  flow). After `goto 33` the old build's migrator is a clean no-op (version 33 = its highest file; the
  ahead rule does not interfere). **Failed down (reviewer fix 1)**: golang-migrate marks the target
  version dirty before running a down, so a failing `goto 33` leaves the database dirty at 33 with the
  `034` schema still in place. **Never** run the guard's printed `force 32` (`database.md:106-113`
  assumes a failed *up*); instead `migrate … force 34`, fix the cause, and re-run `goto 33`. `034`'s down
  has no explicit `COMMIT` and no `CONCURRENTLY`, so it runs in one transaction. Ledger
  `fails.md:3170-3173`. Config `064` and notify `006` stay
  applied (the old code reads code defaults; `006` is additive); restore the snapshotted operator values
  if needed. No compatibility trigger. Evaluation recovers on its own: aborted symbol jobs retry; dead ones are
  re-enqueued by a later pass (`_SHARD_SQL`, `app/jobs/evaluation.py:54-60`); after the final pass,
  close writes `deferred`/`unrun` (`:82-91`); the next session catches the transitions up as an
  evaluation gap (D-39) — no manual re-run.
- **Grafana operator steps** (D-51, reviewer fixes 2, 3 and 7): (a) **before the homelab soak**, import
  `xstk-analysis-pipeline-stalled`, `xstk-analysis-evaluation-late` and the kill-switch, dead-dispatch
  and data-stage pages (manual import, `packages/otel/alerts/README.md:56-58`) — safe early, because
  `loop tick ok` with `loop="pipeline_worker"` is already produced by 367; (b) **when the 381 merge's
  deploys start** (DO staging and homelab staging — the live loop that rule watches is gone on every
  existing environment once they are live, D-55), delete `xstk-analysis-no-scoring` (`packages/otel/alerts/alert-rules.yaml:127-147`:
  `for: 0m`, `noDataState: Alerting` at `:130-131` on an unscoped query, so it would page as soon as its
  series stops); (c) **detach** the `outside-us-market-hours` mute timing from the notification policy,
  then delete it (D-51).
- **Delivery-on checklist**: notify migration `006` applied and the new notify image live before
  `alert_delivery_enabled` is turned on — the old notify drops field 10 (`idempotency_key`); and flip
  only after the 381 release is `ACTIVE` and healthy on **every** target that shares the database —
  per environment, DO staging and homelab staging (D-55).
- **After the flip — no pre-381 image (reviewer fix 2)**: no manual rollback, no older `image_tag`
  dispatch of `deploy-homelab.yml` (`docs/patterns/ci-overview.md:78`; ledger `fails.md:3461`) and no DO
  console rollback to a pre-381 image, and no `staging-up.yml` run with a pre-381 `image_tag`
  (`.github/workflows/staging-up.yml:13-16`: a free `image_tag` that recreates DO staging against the
  persisting database; D-59, no workflow guard; ledger `fails.md:3461-3463`). Automatic rollbacks after 381 is `ACTIVE` land on 381-era images
  (`ci-overview.md:70, 85`). If a pre-381 image runs anyway: its shadow dispatcher fails closed on `034`'s
  CHECK (§ 5); its `hydrate_cooldowns` only warns on failure (`app/main.py:181-185`). Forward path:
  redeploy 381+ at once, then audit analysis-sourced `notify.alerts` rows with an empty
  `idempotency_key` after the flip, and `strategy_triggered` ledger events without a key (reviewer
  fix 1) — both mark a pre-381 sender.

## 7. Surfaces (FR-9, C-14) and observability

- **UI** (`services/xstockstrat-ui/`): `src/app/insights/opportunities/page.tsx`,
  `src/hooks/useOpportunities.ts` (no computing/compute-failed states; **per-row** "as of" from each row's
  `session_date` — a page can mix sessions, D-31; no
  composite/symbol score column or sort), `src/components/insights/WatchlistReadiness.tsx`,
  `src/hooks/useWatchlistReadiness.ts`, `src/lib/readinessRollup.ts` (not-evaluated state),
  `/trader/positions/[symbol]` (SignalReadiness via `EvaluateReadiness`, `useOpportunities(…, symbol)`;
  no strategy-less chip, D-20), `src/components/copilot/CopilotRail.tsx:37`, the analytics Edge /
  queue-share header; e2e fixtures per C-12/C-13.
- **Agent** (`services/xstockstrat-agent/app/tools.py`): `list_opportunities` (`:1955`; drop the
  computing hint, report each row's `session_date` — rows may come from different sessions, D-31; no
  composite/symbol score), readiness-backed tools, the
  current-sector wording at `:1234-1235` (projection rows are point-in-time); `docs/runbooks/mcp-tools.md`
  states the daily cadence, the blend alert CHANGE (D-16), that an edited strategy is served its last evaluated row under the old definition until the next
  close (§ 4.1), caught-up alerts (D-32), and the
  dropped unattributed rows (D-20).
- **Notify** (`services/xstockstrat-notify/`): `EmitAlert` dedup (§ 3), migration `006`, the
  service `CLAUDE.md` and `packages/proto/notify/v1/notify.proto` field 10 + regenerated stubs.
- **strat-lab** (`plugins/strat-lab/skills/backtest/SKILL.md`): `:51` (no independent ranking axis),
  `:54`, `:65-66` (an edited strategy keeps its last evaluated row under the old definition until the next
  close; turning live off stops alerts while 369 still evaluates), `:128-140`,
  `:165-166`, `:186`, blend alert CHANGE.
- **Observability**:
  - liveness: alert when `loop tick ok` `loop="pipeline_worker"` is absent for 30 min, 24/7;
  - staleness (in `EvaluationWatch`, § 3, so it fires with the worker off): asks marketdata `GetLastClosedSession` (as `app/engine/data_stage_ensure.py:200-224`
    and 382 do) and logs WARN `evaluation run late: session=S` when close + 6 h passes with no done
    evaluation run for S (including when no data-stage run was opened), or when a run finishes with
    `unevaluated > 0` (`evaluation_ensure.py:310-322`); alert on the log, `noDataState: OK`, no
    market-hours mute;
  - **pages fire on log lines (D-62)**, like the kill-switch page; the counters stay for dashboards:
    - data-stage page (D-32, D-65): WARN `data stage: user left out of snapshot` (new literal), logged
      per left-out user **before** the `data_stage_users` commit (`app/jobs/data_stage.py:303-304`) —
      `marked` (`:218-223`) skips the re-snapshot on a retry, so logging after the commit would be
      at-most-once; a retry may repeat the line (paging twice is harmless). The `SYSTEM_IDENTITY` row
      (`:268`) does not log or page (it is N5's fail-open trigger). The user id stays in the message
      body;
    - dead-dispatch page: ERROR `evaluation dispatch dead` (new literal, logged once per session where
      `analysis.evaluation.dispatch_dead` is counted, § 3);
    - kill-switch page (§ 3, D-21): ERROR `alert delivery on while evaluation is off`;
    all three `noDataState: OK`. **Binding (reviewer fix 7)**: each is
    `count_over_time({service_name="analysis"} |= "<literal>" [10m]) > 0`, `for: 0m`, `noDataState: OK`,
    no host scope; `/sdd-spec` pins these exprs;
  - the TSV/dashboard/alert sweep removes every `analysis.live_loop.*` series, including
    `analysis.live_loop.truncated_pairs`;
  - new instruments `analysis.data_stage.signal_snapshot{outcome}` and
    `analysis.opportunity.blend_unverified` (D-22), and notify `notify.alerts.deduplicated` (D-23);
  - `packages/otel/produced-signals.tsv` lists every identifier a § 7 alert or dashboard queries
    (reviewer fix 7; the `otel-signals` check, `scripts/check-otel-produced-signals.py`, rejects queries
    naming unlisted signals): loki literals `evaluation run late`, `alert delivery on while evaluation is
    off`, `evaluation dispatch dead`, `data stage: user left out of snapshot` and `loop tick ok`
    (`analysis_evaluation_dispatch_dead_total` and `analysis_data_stage_snapshot_users_total` are no
    longer queried by an alert, so they are not registered, D-62) (the `loop="pipeline_worker"`
    attribute; literal `LOOP_TICK_OK`, `app/telemetry.py:410`). `analysis.evaluation.outbox` and
    `analysis.evaluation.orphan_exit_delivered` are **not** registered: no 381 alert or dashboard queries
    them (decision; they are listed in the service `CLAUDE.md`);
  - **alert rules and checker (reviewer fix 5)**: liveness rule uid `xstk-analysis-pipeline-stalled`
    (pages 24/7) — **one rule uid, homelab staging only, zero-filled** (D-54, D-56 amended by D-58): DO
    staging is left out because `staging-down.yml` deliberately deletes that app
    (`.github/workflows/staging-down.yml:1-5`), and a zero-filled `staging/digitalocean` instance would
    page during every teardown. Pinned expr (reviewer fix 4): `sum by (deployment_environment,
    host_provider) (count_over_time({service_name="analysis"} |= "loop tick ok" | deployment_environment="staging"
    | host_provider="homelab" | loop="pipeline_worker" [30m])) or
    label_replace(label_replace(vector(0), "deployment_environment", "staging", "", ""), "host_provider",
    "homelab", "", "")` — operator `or`; the `by (…)` labels equal exactly the `label_replace` targets, with
    no extra labels; the rule alerts when the value is 0. With `or vector(0)` the query never returns no
    data, so `noDataState: Alerting` never triggers; a Loki failure is caught by `execErrState: Alerting`
    (set on this rule). At `/sdd-spec`, verify against the live Grafana Cloud Loki datasource: grouping
    by structured metadata (333 `product-spec.md:77` left it unverified) and `vector`, `label_replace` and
    `or` in that Loki version. **Fallback (D-60, pre-approved)**: only if that check finds any of these
    unsupported, the rule uses `sum(count_over_time({service_name="analysis"} |= "loop tick ok" |
    deployment_environment="staging" | host_provider="homelab" | loop="pipeline_worker" [30m])) or
    vector(0)` — same uid, same 24/7 paging (§ 8 unaffected). The grouped form is **never shipped
    unverified** (it would page 24/7 if grouping is unsupported). `/sdd-spec` picks one form and the
    checker's pinning test pins that form: the homelab filter, the `or`, and — for the grouped form —
    that the `by (…)` labels equal the `label_replace` targets (`scripts/check-otel-produced-signals.py:32,
    89-99, 443-451, 528-532, 556-567`). **Other pages and DO staging (D-58)**: the
    kill-switch, dead-dispatch, data-stage snapshot-failed and evaluation-late rules are event-driven
    (an ERROR/WARN log line, D-62) with `noDataState: OK`, so they still cover DO staging
    while it runs and none pages during a teardown — no scoping needed. 381 owns this rule; 333's narrowed scope
    and the scope note are in `merge-order.md` (§ "Alert scope note: 381 ↔ 333").
    Staleness rule uid `xstk-analysis-evaluation-late` (`noDataState: OK`). The kill-switch,
    dead-dispatch and data-stage snapshot-failed rules (log lines, D-62) carry `noDataState: OK` (the checker requires one on every rule, `scripts/check-otel-produced-signals.py:437-438`). `scripts/check-otel-produced-signals.py:32` `STALL_RULE` becomes
    `xstk-analysis-pipeline-stalled`, and `check_rules` drops the mute tie (`:451-463`: the
    `mute_outside_market_hours` label and mute-timing checks) — the rule pages 24/7 (D-51) — with its
    pinning tests in `scripts/tests/test_check_otel_produced_signals.py` updated;
    `packages/otel/alerts/mute-timings.yaml` and its README entries (`packages/otel/alerts/README.md:10,
    60-66`) are removed. `produced-signals.tsv` registers `loop
    tick ok` with producer path `services/xstockstrat-analysis/app/telemetry.py` (the literal is present
    at `:410`; the checker matches by substring, `:194-195`) the watch module
    `services/xstockstrat-analysis/app/engine/evaluation_watch.py` registers only `evaluation run late` and
    `alert delivery on while evaluation is off`; `data stage: user left out of snapshot` is registered
    against `services/xstockstrat-analysis/app/jobs/data_stage.py` (near `:303-304`) and `evaluation
    dispatch dead` against `services/xstockstrat-analysis/app/engine/evaluation_ensure.py` (its producer:
    the ensure, since the reaper is kind-agnostic) — the checker requires the literal in the registered
    path (`scripts/check-otel-produced-signals.py:191, 194-195`) (reviewer fix 4);
  - replaces `xstk-analysis-no-scoring` (`packages/otel/alerts/alert-rules.yaml:127-147`); updates
    `packages/otel/dashboards/signal-pipeline-throughput.json:107`, `packages/otel/produced-signals.tsv:23,27`,
    `packages/otel/alerts/README.md:19,30`, `packages/otel/docs/context-constitution.md:17`,
    `scripts/tests/test_check_otel_produced_signals.py:193`, `scripts/check-otel-produced-signals.py:32,
    443-463`, `packages/otel/alerts/mute-timings.yaml` (removed, D-51), and (reviewer fix 6)
    `docs/setup/grafana-cloud.md:226`, `packages/otel/CLAUDE.md:8`, `packages/otel/dashboards/README.md:10,
    53-54`, `packages/otel/dashboards/signal-pipeline-throughput.json:87, 89, 107`,
    `packages/otel/alerts/README.md:28-30, 57-58`, `packages/otel/docs/context-constitution-findings.md:14`,
    `scripts/testdata/otel-produced-signals/alert-rules.prefix.yaml:114-123`. `platform.feature:676` stays
    PRESERVE (its "if still present" clause covers the removed rule); and (reviewer fix 4)
    `services/xstockstrat-analysis/tests/test_telemetry_allowlist.py:35-40, 66-72, 133-135`; the
    `analysis.opportunity.recompute` / `analysis.opportunity.read_reissue` instruments and recorders
    (`app/telemetry.py:466-470, 639-645`) removed with `_compute_opportunities`, with
    `tests/test_analysis_tick_telemetry.py` (`:185-191`) and `tests/test_list_opportunities_deadlines.py`;
    `docs/patterns/config-governance.md:512`; `docs/repo-surveyor/signal-map-findings.md:21, 106, 312`;
    `services/xstockstrat-config/src/grpc/configServiceImpl.ts:147`.

## 8. Business rules (C-16) — full inventory for sign-off

Paths: `A` = `services/xstockstrat-analysis/acceptance/`, `U` = `…-ui/acceptance/`, `G` = `…-agent/acceptance/`,
`C` = `…-config/acceptance/`, `T` = `…-trading/acceptance/`, `M` = `…-marketdata/acceptance/`,
`N` = `…-notify/acceptance/`,
`P` = `docs/sdd/business-rules/platform.feature`. Lines are `Scenario` lines. This replaces recon § 8's
feature-tag count (~190).

**G1 — rotation, kicks, compute**
- `A/opportunity-live-only-rotation.feature`: 15, 21, 28, 35, 43, 51, 65, 73, 82, 90, 98 RETIRE; 58 PRESERVE (held and bound rows unaffected).
- `A/fix-a-filtered-listopportunities.feature`: 13, 22 RETIRE.
- `A/opportunity-compute-robustness.feature`: 18, 27, 85, 103, 109, 115, 122, 129, 163 PRESERVE (projection `failure` mapping); 48, 56 CHANGE (no cold/computing state); 143, 151, 169 CHANGE (stored projection row, next close); 35, 42, 62, 70, 93 RETIRE.
- `U/opportunity-compute-robustness.feature`: 14, 29, 40 PRESERVE. `G/opportunity-compute-robustness.feature`: 14, 28 PRESERVE.
- `A/opportunities-latency-fix.feature`: 6, 13 RETIRE; 20, 28, 39 PRESERVE (D-14 overlay).
- `A/analysis-concurrency-offload.feature`: 12, 20 RETIRE; 41 CHANGE (owner scoping via the projection query); 27, 34 PRESERVE.
- `A/fix-opportunities-read-hangs.feature`: 13, 22 PRESERVE. `G/fix-opportunities-read-hangs.feature`: 13 PRESERVE. `M/fix-opportunities-read-hangs.feature`: 13 PRESERVE.

**G2 — materializer and loop keys**
- `A/watchlist-readiness-precompute.feature`: 13, 21, 29, 38, 46 RETIRE.
- `C/readiness-materializer-config-keys.feature`: 17, 24, 30, 37, 44, 55, 64 RETIRE.
- `C/opportunity-config-operability.feature`: 21, 29, 37, 44, 52, 59 CHANGE (only the kept keys remain seeded/bounded).
- `A/fix-analysis-live-loop-budget-seed.feature`: 6 RETIRE. `C/fix-analysis-live-loop-budget-seed.feature`: 11, 18, 28, 35, 41, 49, 60, 66, 73, 80, 87, 95 RETIRE.
- `P:187` RETIRE.

**G3 — readiness reads**
- `A/readiness-caching-poll-discipline.feature`: 13, 21, 47, 55, 76, 95, 108 CHANGE (projection read, PENDING/UNKNOWN per 369, not-evaluated marker, no execution at read); 69 PRESERVE; 29, 36, 86, 101 RETIRE.
- `U/readiness-caching-poll-discipline.feature`: 12 PRESERVE. `U/watchlist-readiness-list-ux.feature`: 13, 21, 30, 37, 44, 60 PRESERVE. `P:157` PRESERVE.
- `A/fix-python-config-stored-zero.feature`: 19, 40 RETIRE (keys retired); 9, 26, 47 PRESERVE.
- `C/fix-python-config-stored-zero.feature`: 9 CHANGE (its example key
  `analysis.opportunity.max_concurrent_bars_fetches` is retired; restated on a kept minValue-1 key);
  16, 29 PRESERVE.
- `P:462` (Outline): rows 469 (`opportunity.signal_rank_weight`), 470 (`engine.alert_throttle_seconds`)
  CHANGE (rows removed; outline kept). `P:498` (Outline): rows 513, 514, 521, 526, 530, 533, 535, 542,
  543, 544, 545 (the retired `engine.*`, `opportunity.*`, `readiness_materializer.*`,
  `strategy.max_concurrent_entry_backfill` rows) CHANGE (rows removed). `P:1450` (Outline): row 1457
  (`opportunity.signal_rank_weight`) CHANGE (replaced by a kept analysis float key).
- **New CHANGE row**: an edited strategy is served its last evaluated row, under the old definition,
  until the next close (§ 4.1).
- **New CHANGE row (D-33)**: readiness serves a deferred pair's newest good row with its own as-of date;
  `A/strategy-eval-projection.feature:406` (`@AC-54`) CHANGE.

**G4 — opportunity reads**
- `A/opportunities-server-side-filters.feature`: 18, 26, 32, 45, 60, 66, 73, 79, 86, 93, 106, 113 PRESERVE (26 = muted rule); 52, 99 CHANGE (sources reduced to `position`/`denied`).
- `U/opportunities-server-side-filters.feature`: 15, 22 PRESERVE.
- `A/opportunities-pagination-drain.feature`: 13 PRESERVE. `U/opportunities-pagination-drain.feature`: 14, 25, 32, 40, 47 PRESERVE. `G/opportunities-pagination-drain.feature`: 12 PRESERVE.
- `U/watchlist-opportunity-signal-cues.feature`: 11, 17, 23, 29, 35, 41, 47, 53, 59, 83, 97 PRESERVE; 65, 71, 77 CHANGE (source tags and filter).
- `U/opportunity-live-market-enrichment.feature`: 13, 19, 37, 43, 55, 67, 73, 79, 85 PRESERVE; 25, 31, 49, 61 CHANGE (sparkline, target and stop unset). `G/opportunity-live-market-enrichment.feature`: 12 CHANGE (target always absent).
- `U/fix-row-menu-stays-open.feature`: 85 PRESERVE. `G/fix-mcp-deadline-budget.feature`: 24 PRESERVE (bound re-verified at `/sdd-spec` with the drain deadline). `C/config-dead-rows-prune.feature`: 12, 23, 31 PRESERVE (`sparkline_bars` stays a dead row). `C/fix-live-enrich-ttl-seed.feature` (330): PRESERVE (D-14).
- **New CHANGE rows**: the action rule (§ 4.2 step 6); `queue_share`'s denominator (§ 4.3).

- Thesis (D-25): scenarios asserting that `Opportunity.thesis` is present and displayed PRESERVE; any
  scenario that pins *which* headline is shown is CHANGE (max-conviction headline, § 4.2 step 4).
- **New CHANGE rows (D-27)**: (a) a watchlist binding to an active non-live strategy shows its evaluated
  readiness instead of 0/0; (b) a binding to an inactive or unknown strategy produces no row.
- **New CHANGE rows (D-31)**: each user reads their newest done, snapshotted session; unevaluated pairs
  are filled from their newest done row; each row shows its own "as of" date and a page can mix
  sessions; pairs beyond retention are omitted.
- **D-32 PRESERVE (legacy kept) — evaluation gaps only**: a net position change (D-34) that happened
  while a user or pair was not evaluated is still alerted; CHANGE in form: it arrives late, marked
  `Caught up:` with its original date. Bounds: every skipped session must be a gap on retained data
  (§ 3; a skipped session older than `max(30, retention_days)` → no alert); `bar_date >= D − 7 days`;
  no caught-up entry when D denies entry. Any withheld net entry (denied, outside, older than 7 days,
  unknown retention, replayed) or a D-own entry on a replayed fold (D-40) marks the pair; while the mark exists every exit row the evaluation
  inserts (own or caught-up) is suppressed; the mark clears when the state before D's own bar or the
  written row is out of position, unless the same evaluation re-marks it (D-40), never by retention
  (D-36…D-38). **Pre-034 state is unmarked (D-41)**: `034` creates the mark table empty, so a pair in
  position from 369's shadow period (a replay seed or an own entry on a replayed fold) carries no mark
  and its first exit after the delivery flip is delivered; the § 6 homelab `034` down → up rehearsal
  drops all marks with the same effect. The operator acknowledges both at sign-off. Deactivation windows count as gaps
  (D-35). A missing or late bar is a gap, so its transition is caught up (D-39); only a session where
  the symbol was outside the snapshotted universe excludes it.
- `A/strategy-eval-projection.feature` (369): full inventory in G10.

**G4b — unattributed rows (D-20)**
- **New CHANGE row**: held-but-unbound and signal-only `(symbol, "")` rows are no longer produced (legacy `servicer.py:5863-5874, 5956-5962, 6038-6041`; docstring `:5709-5711`).
- `U/fix-symbol-page-alerts-ui.feature`: 22 CHANGE (no strategy-less chip); 8, 29, 38, 46, 53, 60, 67, 75, 82, 91, 98 PRESERVE.

**G5 — scores (D-6)**
- `A/opportunity-composite-score.feature`: 16, 23, 30, 38, 47, 57, 65, 72, 78, 85 CHANGE. `U/opportunity-composite-score.feature`: 13 CHANGE. `G/opportunity-composite-score.feature`: 12 CHANGE.
- `U/fix-opportunity-composite-score.feature`: 13, 20 CHANGE; 27 PRESERVE.
- `A/symbol-opportunity-ranking.feature`: 13, 20, 29, 37, 45, 53, 60 CHANGE. `U/symbol-opportunity-ranking.feature`: 11 CHANGE.
  `G/symbol-opportunity-ranking.feature`: 11 CHANGE (no `symbol_score` to compare by).
- `A/fundamentals-formula-inputs.feature`: 27 CHANGE (live snapshot → point-in-time projection inputs); 11, 19, 34, 41, 47 PRESERVE.
- `A/sector-classification-strategy-params.feature`: 11, 18, 26, 34, 41, 50, 63, 71, 79, 88, 95, 103 PRESERVE.

**G5b — sizing**
- `U/wire-signal-confidence-to-position-sizing.feature`: 8, 15, 22, 28, 34, 40 PRESERVE. `T/wire-signal-confidence-to-position-sizing.feature`: 8 PRESERVE.

**G6 — live alerts**
- `A/block-fundamentals-strategy-on-etf.feature`: 49 (`@AC-6`) CHANGE (edge-triggered outbox kind, per session not per cycle, D-15); the suite's other rows PRESERVE.
- `A/private-by-default-templates.feature`: 23, 29 CHANGE (dispatcher path, same `live_coverage`
  coverage as the live loop, no signal requirement — FR-4).
- `A/fix-push-untargeted-broadcast.feature` and the notify copy: 7, 13 PRESERVE (same `target_user_id` payload, D-2).
- `A/fix-analysis-held-position-drains.feature`: 50 CHANGE (D-28: no dispatch-time portfolio drain; the
  watchlist comes from 368's `data_stage_bindings`, held from `data_stage_universe`).
- `A/fix-live-loop-evaluates.feature` (382): 11 (`@AC-1`) and 28 (`@AC-3`) CHANGE (restated on 369: the
  `_row_to_strategy_definition` raise reaches `evaluation_strategy.py:206` → `evaluation_failed` via
  `:178-179`); 21, 44 CHANGE (coverage via `live_coverage` + the session snapshot); 52 RETIRE
  (`call_timeout_s` deleted, D-29); 62 RETIRE (the closed-bar cutoff goes with the loop).
- `U/opportunities-latency-fix.feature`: 6 PRESERVE (BFF 30 s deadline). `M/opportunities-latency-fix.feature`:
  6, 13, 20, 27 PRESERVE — `BatchGetBars` loses its only analysis caller (the deleted opportunity compute)
  but the RPC and its rules stay; `BatchGetLatestPrice` is still read by the D-14 overlay.
- `U/fix-ui-trader-feedback.feature`: 38 PRESERVE (opportunity actions unchanged).
- `A/symbol-data-stage.feature` (precursor-owned rows, signed at its gate; listed here for the full
  picture; **signed 2026-12-02 at 385's gate, 385 D-18**): 37 (`@AC-3`) PRESERVE + EXTEND (D-24; the
  soft signal truncation is a new EXTEND scenario, 385 AC-3/AC-4); 22 (`@AC-1`)
  and 229 PRESERVE (snapshot built from the same own/system rows); 154 (`@AC-19`, "existing responses
  do not change") CHANGE after 381 (the read path now answers from the data stage); 245 (`@AC-32`, the
  live loop's watchlist drain) RETIRE; 273 (`@AC-36`, retention) EXTEND (the new tables join
  `_SESSION_TABLES`); 304 (`@AC-41`) PRESERVE, conditional on the N3 write order; 325 (`@AC-44`, a
  watchlist failure) PRESERVE + EXTEND with the signals page-cap case (385 AC-3/AC-4); 439 (`@AC-62`,
  budget left out) EXTEND with the "kept system set" case (385 AC-10/AC-11, § 2.1 budget flag); it
  drives the N5 fail-open trigger and D-31.
- `U/sparkline-ohlc-replacement.feature`: 13, 29 PRESERVE (previous-day OHLC comes from marketdata, not
  from the opportunity row).
- `P:2717` (`@AC-8 @feature-352`, scenario at 2718) CHANGE: "the opportunities listed after the next
  scan of Tech" → after the next **close** that follows the delisting refresh (the projection is
  written once per session). `A/fix-analysis-owner-scope.feature`: 43 CHANGE. `A/fix-analysis-evidence-dry.feature`: 19 CHANGE. `A/fix-sector-override-reset.feature`: 13, 45 CHANGE (same params, new path).
- `A/fundamentals-blend-universe.feature`: 14, 23, 32, 41, 49, 57 CHANGE (D-16 no blend alerts; D-17 read filter from the session snapshot, D-22).
- `A/fix-blend-queue-fundamentals-universe.feature`: 14, 23 CHANGE (D-17); 31 RETIRE (entry backfill).
- `A/fundamentals-blend-strategy-restrictions.feature`: 9, 18, 26 CHANGE (D-16); 35, 44, 52, 61, 69 PRESERVE.
- `A/fix-python-loop-supervision.feature`: 27 CHANGE (opportunity-refresh and materializer loops gone; template sweep remains); 11, 19, 39, 46, 55, 74, 90 PRESERVE.

**G7 — isolation**: `A/fix-analysis-per-symbol-isolation.feature`: 12, 23 RETIRE; 35 CHANGE; 47 PRESERVE.

**G8 — scheduler**: `A/durable-loop-scheduler.feature`: 47, 55 RETIRE; 17, 25, 32, 39 PRESERVE.

**G9 — telemetry**: `A/signal-map-instrumentation.feature`: 5 RETIRE; 38 CHANGE (live-loop triggers and opportunity recompute instruments removed; evaluation instruments); 12, 19, 29 PRESERVE. `P:1339` (`@AC-7 @feature-294`; step 1344 names the live-loop cycle record), `P:1357` (`@AC-41
@feature-294`; step 1362 asserts the literal in `live_loop.py`), `P:2588` (337 `@AC-18`; row 2600
`analysis.live_loop.cycle.duration`) CHANGE (live-loop instruments and heartbeat replaced, § 7).
- **Added rev 20 (D-51) — user-signed 2026-12-01** ("Sign both (Recommended)"): `P:769` (`@AC-14 @feature-274`,
  `platform.feature:769-773`) CHANGE — the analysis stall rule is `xstk-analysis-pipeline-stalled`, it
  pages 24/7, and the mute timing `outside-us-market-hours` is retired; `P:723` (`@AC-8 @feature-274`,
  `:723-728`) CHANGE — the restated rule uid.
- `P:300` (`@AC-26 @feature-224`, "System-owned fundamentals signals are visible to every user"; step
  303 "When the live loop evaluates") CHANGE: restated as the session signal snapshot whose
  `SYSTEM_IDENTITY` rows make the system-owned signal visible to every user (D-22).

**G10 — pipeline suites**: `A/strategy-eval-projection.feature` — all 69 `Scenario` lines, verified by
grepping the suite:
- PRESERVE: 18, 26, 34, 42, 49, 57, 64, 71, 84, 91, 97, 154, 173, 199, 209, 215, 230, 237, 244, 250,
  257, 271, 285, 292, 301, 307, 315, 327, 335, 342, 350, 359, 365, 372, 443, 450, 457, 463, 470, 476,
  482, 496, 524 (173 and 482 concern **result** retention, which caught-up outbox rows do not touch;
  457 (`@AC-61`) PRESERVE conditional on the § 9 S4 guard: the entry/exit guard considers only rows of
  kind entry/exit and ignores `caught_up`).
- PRESERVE + EXTEND: 103 (`@AC-13`, a bar with no transition writes no row for that bar; EXTEND: a
  caught-up row from D's evaluation carries an earlier `bar_date`).
- PRESERVE with the `Given analysis.projection.read_source "projection"` step dropped (key retired, D-5;
  behaviour unchanged): 181, 189, 379, 386, 393, 510.
- CHANGE: 109 (the dispatcher
  delivers when the switch is on); 123 (`@AC-16`, "Opportunities never read the projection" → they read
  only the projection); 131 (a pair with no row reads `not_evaluated`, with the `read_source` Given
  dropped); 161 (`@AC-21`, the kill switch: evaluation off stops evaluation, delivery has its own
  switch); 167 (`@AC-22`, "sends nothing while in shadow" → sends when `alert_delivery_enabled`); 406
  (`@AC-54`, D-33).
- RETIRE: 79 (no live-loop state), 116 (`@AC-15`, legacy source), 139, 147, 223, 321, 413, 420, 426,
  437, 489, 504, 518 (`@AC-70`; parity and `enqueue_parity` removed).
`M/strategy-eval-projection.feature`: PRESERVE. `A/symbol-data-stage.feature`: 245 RETIRE (see G6).

**G11 — cadence**: **new CHANGE row**: live evaluation was every 60 s on the forming bar; now once per closed daily bar (program D-2).
**New CHANGE row (D-26)**: a position bought or a symbol bound to a strategy intraday shows its new
held/bound state in Decide only after the next close (the read kicks are deleted).
**New CHANGE row (D-22)**: opportunity signal fields and the blend filter reflect signals active at
the session's data stage, not at read time; a signal ingested intraday appears after the next close.

**G13 — notify (D-23)**: `N/notify-external-fanout.feature`: 45 PRESERVE (its dedup window still applies
to keyless alerts and runs after the key check); 12, 20, 29, 38, 53, 60, 67, 75 PRESERVE.
`N/webhook-fanout-callback.feature`: 39 PRESERVE (`FanoutWebhook`'s own key, unchanged); other rows
PRESERVE. `N/alert-read-unread-persistence.feature` 7, 14, 22, 29, 36; `N/fix-notify-stream-contract.feature`
8, 16; `N/fix-push-untargeted-broadcast.feature` 9, 20, 30, 39, 48; `N/pwa-notifications.feature` 12, 19,
25, 32, 39, 45, 52; `N/notify-commsgun-channel.feature` (all rows; its outbox key is separate);
`N/signal-map-instrumentation.feature` 5, 13, 21; `N/fix-read-path-owner-trust.feature` 10: PRESERVE
(a keyless emit behaves as today). **New EXTEND rows**: a repeated `idempotency_key` returns the first
alert's id and reaches no stream, push, fan-out or second history row; an empty key is never deduped.

**G12 — verified unaffected**: `U/fix-copilotrail-duplicate-rpc.feature`: 12 PRESERVE; `G/mcp-list-correlation-prompts.feature`: all PRESERVE.

## 9. Spec obligations (for `/sdd-spec`)

- **S-1…S-5**: the five spec-level items raised by the fourth adversary pass, recorded verbatim in
  `context.md` § "Spec obligations S-1…S-5", are carried to `/sdd-spec` unchanged.
- Re-read 382's merged code for the exact symbols retired in § 5.
- Re-verify `G/fix-mcp-deadline-budget.feature:24`'s worst case (no ingest call remains on the read path).
- Notify `CLAUDE.md` pool budget unchanged (one extra conflict check per emit, same connection).
- **Notify (D-23) details**: `ON CONFLICT DO NOTHING RETURNING` returns no row on conflict → a follow-up
  `SELECT alert_id, created_at` by key; the unique index is on `(source_service, idempotency_key)`; key
  length capped at 256 (longer → `INVALID_ARGUMENT`); `notify.alerts` is never pruned, so the index
  grows with history (stated in notify `CLAUDE.md`); `emitInternalAlert` stays keyless.
- **BINDING (N2)**: continuation uses its own query and the abandonment sweep iterates every non-latest
  session with `pending`/`sending` rows (§ 3), both independent of `_WINDOW_SQL`;
  a test covers a run that closes (`closed_at` set) before its dispatch dies.
- **BINDING (D-32 session key)**: a test where D−1's abandonment sweep runs after D wrote a caught-up
  row proves the row survives (sweeps key on `eval_session`).
- **D-38/D-40 test plan (BINDING)**: one test per row of this truth table (the invariant
  `mark_before ⇒ P_in` removes impossible rows; "n/a" = no exit row inserted; the `fold` column splits
  the `P_in ∧ ¬s_pre` rows — a `replayed` fold writes no caught-up exit, and an own entry is `replayed`
  exactly when the fold is; a `replayed` fold also forces `cu entry withheld = T` in rows 4-7 (D-37); ledger
  `docs/roadmap/ledger/fails.md:1543` — enumerate every caller of a transition-state flag):

| # | mark_before | P_in | s_pre_in | fold | own D | cu entry withheld | own entry replayed | r_in | entered | withheld | exit rows suppressed | mark_after |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | F | F | F | any | none | - | - | F | F | F | n/a | F |
| 2 | F | F | F | chained/caught_up | entry | - | F | T | T | F | n/a | F |
| 3 | F | F | F | replayed | entry | - | T | T | T | T | n/a | T |
| 4 | F | F | T | caught_up | none | F | - | T | T | F | n/a | F |
| 5 | F | F | T | any | none | T | - | T | T | T | n/a | T |
| 6 | F | F | T | caught_up | exit | F | - | F | T | F | F | F |
| 7 | F | F | T | any | exit | T | - | F | T | T | T | F |
| 8 | F | T | F | chained/caught_up | none | - | - | F | F | F | F | F |
| 9 | F | T | F | replayed | none | - | - | F | F | F | n/a | F |
| 10 | F | T | F | chained/caught_up | entry | - | F | T | T | F | F | F |
| 11 | F | T | F | replayed | entry | - | T | T | T | T | n/a | T |
| 12 | F | T | T | any | none | - | - | T | F | F | n/a | F |
| 13 | F | T | T | any | exit | - | - | F | F | F | F | F |
| 14 | T | T | F | chained/caught_up | none | - | - | F | F | F | T | F |
| 15 | T | T | F | replayed | none | - | - | F | F | F | n/a | F |
| 16 | T | T | F | chained/caught_up | entry | - | F | T | T | F | T | F |
| 17 | T | T | F | replayed | entry | - | T | T | T | T | n/a | T |
| 18 | T | T | T | any | none | - | - | T | F | F | n/a | T |
| 19 | T | T | T | any | exit | - | - | F | F | F | T | F |

- **Spec-level (seventeenth pass)**: the 381 integration PR to `main-dev` carries the § 6
  precondition query result for DO staging and homelab staging (D-55; no promotion gate — there is no
  production environment); the boot-time parity-job
  delete (§ 5); the `real_pg` test covers `evaluation_delivered_position`; a migration re-run /
  `real_pg` case runs a **failing** `034` down and asserts the documented `force 34` → fix → `goto 33`
  recovery (reviewer fix 1): it injects a view on `strategy_eval_outbox.eval_session` that blocks the
  column drop, runs `goto 33` (fails, dirty at 33), drops the view, runs `force 34` and `goto 33` again,
  and asserts the guard's printed `force 32` is never used (precedent `scripts/migration-rerun.py:1054-1063`);
  the `real_pg` up → down → up test covers `evaluation_runs.dispatch_dead_at` (reviewer fix 5); the 033
  CHECK-name `\d` confirmation runs on both live databases (DO staging and homelab staging, reviewer
  fix 9).
- **Binding `/sdd-spec` obligations (D-64; twenty-fifth pass, reviewer)**: (1) DO staging recovery
  routes (A)/(B) and DO pin/commit + PRE_DEPLOY behaviour confirmed (§ 6); (2) the pre-merge `BEGIN …
  ROLLBACK` dry run (§ 6); (3) the `sync-main-to-maindev.yml` back door closed for the soak-to-merge
  span (§ 6); (4) the soak baseline version check and the re-derivation of every migration number
  (§ 5, § 6); (5) the duplicate-entry residual (§ 11); (6) the backoff counter `d` (§ 3); (7) AC-37
  at-least-once logging without the system row (D-65); (8) re-soak ordering and keeping the feature
  branch until the merge (§ 6).
- **Spec-level (sixteenth pass)**: `telemetry.record_evaluation_outbox` gains a `reason` label
  (`evaluation_symbol.py:335`, `evaluation.py:282`; values are the § 3 step 3 reasons and
  `orphan_exit`); `services/xstockstrat-analysis/CLAUDE.md`'s Observability line (`:377`) lists
  `analysis.evaluation.outbox{state, reason}` and `analysis.evaluation.orphan_exit_delivered` (not in
  `produced-signals.tsv`, § 7); read `mark_before`
  after `_MARKER_LOCK_SQL` (`evaluation_symbol.py:161`).
- **Spec-level (thirteenth pass)**: pin with a test that only one session's job writes a pair at a
  time (oldest open run only, `evaluation_ensure.py:281-286`; `_write_user` refuses once a run is done,
  `evaluation_symbol.py:158-160`); the D-38 mark/clear decisions read the inserted rows' `RETURNING`.
- **Spec-level (twelfth pass)**: S1 one 034 content list in § 5 (`caught_up`, `eval_session`,
  `evaluation_orphan_exit`, `orphan_exit` in the `suppress_reason` CHECK, `claimed_lease`,
  `suppress_reason`, `evaluation_delivery`); S2 034 down sets `drained_at = coalesce(drained_at, now()) WHERE drained_at IS NULL AND state <> 'pending'`
  before restoring `CHECK ((state = 'pending') = (drained_at IS NULL))` (`033 up.sql:44`), drops
  `evaluation_orphan_exit`, `evaluation_delivery` and the new columns; the `real_pg` up → down → up test
  covers `sending`, `orphan_exit` and `state_source` rows (D-42) and seeds, under the `033` schema, an
  old `suppressed` row with a NULL reason plus a `delivered` and a `sending` row, then up → down → up
  (reviewer fix 1); the **watch** tests assert `first_enabled_at` survives an off → on (D-53, moved from
  the migration test, reviewer fix 7); S3 AC-38 covers three symbols and the failed-row wire
  representation is `not_evaluated = false`, `as_of_session` set, empty readiness — matching Watchlist
  UNKNOWN (today `servicer.py:4441-4443` fabricates 0/0, which AC-16 forbids); S4 the one-transition
  guard considers only kind `entry`/`exit` rows (a `fundamentals_unavailable` row must not block D's own
  exit; the PK allows both, `033 up.sql:45`); suppressed orphan rows set `drained_at` and count in
  `analysis.evaluation.outbox{state=suppressed, reason=orphan_exit}`; S5 a skipped session is a bar date
  in the fold's bars strictly between P and D (no "with a bar" clause, D-39); the retention
  cutoff uses `_retention_plan`'s expression; gap reads run inside the symbol job's `job.db` budget; the
  readiness fallback anchor is the newest row's `bar_date`; S6 `mcp-tools.md` and strat-lab cover D-35
  and D-36/D-37 (same-PR strat-lab rule); S8 mark-table write semantics as in § 3.
- **Spec-level (eleventh pass)**: (a) compute the state before D inside `evaluate_strategy` (pure, no
  I/O): prior out → entry at X → exit at D leaves `entry_at` NULL, so X (the caught-up `bar_date` and
  key) cannot be read back (`live_loop.py:266`); (b) the bar-date bound `bar_date >= D −
  OUTBOX_KEEP_DAYS` (§ 3); (c) the fallback's "served as is" failures include `formula_unreadable`
  (`servicer.py:4438`); the canonical row per bar matches `_PRIOR_SQL` (`evaluation_symbol.py:58-68`);
  readiness for inactive strategies keeps 369's behaviour (`servicer.py:4458-4477`); (d)
  `SymbolReadiness.as_of_session` (field 8) carries the per-symbol "as of" (the response `computed_at`
  is a min over symbols, `servicer.py:4445-4446`); AC-38 covers two symbols; (e) a projection-only
  fallback row is `projection_only{fallback}`; (f) `034` adds `eval_session` nullable, backfills it to
  `bar_date`, then sets `NOT NULL`; down drops it.
- **Spec-level (tenth pass)**: `queue_share` over mixed sessions returns the oldest `session_date` used
  (or mcp-tools/strat-lab state it); the trader symbol page and `CopilotRail` render `useOpportunities`
  rows and need per-row "as of"; caught-up alerts carry tags `caught_up` and `bar_date:<X>` plus the
  `Caught up:` title, and the `analysis.strategy.triggered` ledger event carries `bar_date` and
  `eval_session`; the one-transition-per-bar guard detail (§ 3); merge-order rows 27 and 140 duplicate
  the 382 dependency (nit).
- **BINDING (N3)**: the snapshot tables are written before the `data_stage_users` commit point (§ 2.1);
  a crash test between the two proves the session is redone, not marked complete.
- **Dispatch details**: count `dispatch_dead` once per session across instances (the reaper is
  kind-agnostic, `app/engine/job_graph.py:752-757`), e.g. a conditional insert into a per-session marker;
  "made progress" = ≥ 1 row `delivered` in the attempt.
- Re-scope `tests/test_universe_reads.py` and `tests/test_opportunities_latency.py:60-85`
  (`fails.md:2125-2131`).

## 10. Operator decisions

All design-gate decisions are recorded (debate.md D-14…D-65, D-33, D-38, D-45, D-47, D-52, D-56 and D-61 amended). The user approved the design with rev 26 (D-64). The operator still approves or rejects
the design as a whole and signs § 8 at approval.

## 11. Open risks

- Scope (D-55): only DO staging and homelab staging exist; a future production environment adopts
  § 6's checklist on its own (follow-up, not a 381 obligation; triggers `prod-up.yml` and
  `HOMELAB_PRODUCTION_ENABLED`, § 6).
- **DO staging stall is not paged (D-58)**: `xstk-analysis-pipeline-stalled` watches homelab staging only,
  so a dead DO staging pipeline (worker or evaluation stall) is not paged; DO staging is still covered by
  the event-driven kill-switch, dead-dispatch, data-stage and evaluation-late pages, none of which pages
  during a teardown.
- **Broken `034` up after merge** (reviewer obligation 2): there is no CI-legal fix — an applied
  migration cannot be edited (F-01, `docs/sdd/constitution.md:77`; `scripts/check-migration-order.py:54-66`)
  — hence the pre-merge dry run (§ 6).
- **Duplicate entry alerts from an old build booted against `034`** (reviewer obligation 5; homelab
  self-rollback or a freeze breach): `hydrate_cooldowns` fails with a warning (`app/main.py:181-185`), so
  the restart guard (`app/engine/live_loop.py:995`) misses and the old loop re-alerts keyless entries;
  its cooldown writes fail and warn (`:1092-1120`). Pre-flip only, bounded to one session's entries per
  reboot.
- **Soak migration-number skew (D-63)**: from soak start homelab holds `034`/`064`/`006` before
  `main-dev` does; a migration PR merged in that window would collide (renumber) or be skipped on
  homelab — hence the migration freeze; a change to 381's own migrations after the soak needs a re-soak.
- **Freeze breach before the merge** (reviewer fix 3): a `main-dev` push after the var is re-enabled
  deploys pre-381 images onto homelab's `034` schema; recovery is the immediate `deploy-homelab.yml`
  dispatch with the soak tag or merge SHA (§ 6).
- **Pre-381 build after a pre-flip recovery**: `xstk-analysis-no-scoring` is re-imported scoped to that
  stack while it runs (§ 6).
- Rollback after merge exists only before the delivery flip: while
  `analysis.evaluation_delivery.first_enabled_at IS NULL` (D-53), `034`-down + the old build is the
  recovery (D-47, D-49); after the flip, no pre-381 image may run (§ 6); after the flip, forward fixes only
  (D-52) — the old loop replays `bars[:-1]` then applies the latest bar (`app/engine/live_loop.py:951-975`),
  its re-alert guard `_hydrated_entry_at` (`:995`) reads `strategy_cooldowns` frozen at the rename, and
  its emits carry no idempotency key, so it would send duplicates (against D-23).
- No strategy alerts until delivery is turned on: on homelab staging from the **soak** deploy, on DO
  staging from the merge (reviewer fix 9); a flip after a session's dispatch skips that session.
- **Evaluation-late after a DO staging teardown** (reviewer fix 7): when `staging-up.yml` recreates DO
  staging against the same database after a teardown spanning close + 6 h, the watch's first ticks log
  `evaluation run late` for the last closed session and the page fires until that session's run is
  done. Decision: state it, do not suppress it — the session really was not evaluated, and skipping
  sessions closed before the first tick would also hide a real stall after a crash-restart.
- **Late delivery**: continuation can deliver S's alerts while S is latest — until an evaluation run
  for a later session exists (~24 h after close; ~72 h over a weekend or holiday); after that they are
  suppressed `older_session` (§ 3, the one boundary).
- Held and bound state is a once-per-session snapshot (D-26); intraday changes show after the next close.
- A user missed by a snapshot sees an older session, and unevaluated pairs show older rows, each marked
  "as of" (D-31); beyond retention they disappear.
- Caught-up alerts arrive up to one session late (D-32), only within 7 days of the transition and only
  when every skipped session is a known gap.
- Reactivating a strategy can send one caught-up alert for the net change while it was off (D-35).
- After any withheld caught-up entry (denied, outside, older than 7 days, unknown retention, replayed)
  or a D-own entry on a replayed fold, the pair's exits are not alerted until its stored state is out of
  position (D-36…D-38, D-40).
- **Pre-034 state is unmarked (D-41)**: `034` creates `analysis.evaluation_orphan_exit` empty; pairs
  in position from 369's shadow period (replay seeds, own entries on replayed folds) have no mark, so
  their first exit after the delivery flip is delivered. Until the flip the live loop sent every alert,
  so most of those entries were delivered; a backfill would suppress exits whose entry the live loop
  did alert, which is worse. No backfill code. Any `034` down (rehearsal or D-49 recovery) drops all
  marks — the same residual.
- **Dangling entry (S-7)**: when P exists but its bar is outside the fetched bars, the fold replays
  and can come out of position while P says in position (truth-table rows 9 and 11): the position
  closes silently with no exit alert, and under D-40 (row 11) a same-session own entry is withheld and its
  next exit is suppressed too.
- **034 is not backward-compatible (D-43)**: a recorded exception to `docs/patterns/database.md`'s
  "stay backward-compatible with the previous release" rule (`:133-134`); mitigated by the renames
  (D-48), the deploy window and precondition (D-50) and the recovery step (D-47, D-49).
- **Retired tables linger (D-48)**: `_retired_381_*` stay until the follow-up drop migration.
- **Deploy-window errors (D-43)**: a deploy inside the evaluation window can abort the old image's
  outbox writes and break `ListOpportunities` until the new image serves.
- **Orphan exits are counted (D-45, D-46)**: `analysis.evaluation.orphan_exit_delivered` counts a
  delivered exit with no delivered entry recorded in `analysis.evaluation_delivered_position` — orphans
  as defined, independent of hold length; each increment logs WARN `evaluation orphan exit delivered`
  with the pair, which makes D-41 hits identifiable. Any `034` down (rehearsal or D-49 recovery) resets the table, so each pair in position then counts
  once (with D-41).
- **Residual (objection 2)**: the orphan invariant holds at **writer** time only. An entry suppressed
  at **dispatch** time — `older_session`, `switch_off`, `before_enabled`, `not_live`, `not_covered` —
  or sent nowhere during the merge-to-delivery-flip window leaves no mark, so its exit can be delivered
  as an orphan exit (an exit alert with no entry alert before it).
- A missing or late bar counts as an evaluation gap, so its transition is caught up — more alerts,
  including some on bars backfilled later (D-39).
- `thesis` shows the max-conviction headline, not legacy's first-best headline (§ 4.2 step 4).
- Duplicate alerts: none — notify dedups on the key (D-23). Residual: a notify crash between its
  insert and broadcast loses the live stream/push for that alert (history keeps it), as today.
- Signals are a once-per-session snapshot (D-22): an intraday signal changes Decide only after the next
  close; a truncated snapshot keeps blend rows marked unverified rather than dropping them.
- A pair evaluated after a gap re-alerts once for `fundamentals_unavailable` (D-15).
- Blend strategies do not alert until program feature 6 (D-16).
- Held-but-unbound and signal-only rows disappear from Decide (D-20).
- Handled: kill switches page, including with the worker off (D-21, ungated watch); a dead or
  self-stopped dispatch is continued for as long as its session is latest, and paged (§ 3).
- The deploy hold lasts realistically ≥ 2 weeks and restarts on any analysis deploy, including a
  comparator or precursor fix.
