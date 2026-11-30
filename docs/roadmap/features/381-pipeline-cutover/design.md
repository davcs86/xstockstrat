# Design: pipeline-cutover (381) — DRAFT rev 6, awaiting operator approval

**Status**: draft at the design approval gate (round 6). Revs 1–5 were each reviewed by an independent
design-adversary (rev 5: approve-with-changes, no Floor breach). Rev 6 applies the fifth pass's fixes
and the operator's round-5 rulings D-22 (signal snapshot at evaluation) and D-23 (`EmitAlert`
idempotency key) (debate.md). Rounds were inline; a sixth independent pass precedes approval. This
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
reopens 381 § 2. The precursor owns: the **session signal snapshot** (D-22, § 4.2 step 4) written by
368's universe job; `_projection_opportunities` (§ 4.2 rules), `Opportunity.session_date` (field 26), the job `evaluation.legacy_parity` (enqueued 07:00 New York the morning after each closed
session) with the sampler (§ 2.2) and the opportunity comparison (§ 2.3), its report table
`analysis.evaluation_legacy_parity (session_date, aspect, …, PRIMARY KEY (session_date, aspect))`
(369's `analysis.evaluation_parity` keys one report per session, `migrations/033…up.sql:47-48`), and
381's AC-13. **After 381**, the `evaluation.legacy_parity` job is deleted with the legacy code, and
both report tables (`evaluation_parity`, `evaluation_legacy_parity`) are **kept** as sign-off evidence.

### 2.2 Readiness aspect — stratified sample (D-18, fourth-pass #2 option a)

- Per session and host the precursor picks ~100 projection pairs, stratified by strategy and leaf
  `fn` kind, deterministically: order candidates by `sha256(session|user|strategy|symbol)` and take
  the first per stratum (each host repeats the same choice from its own data).
- For each sampled pair it computes the legacy readiness with `compute_readiness_row`
  (`app/services/readiness.py`), reproducing the **interactive** caller's input assembly
  (`EvaluateReadiness`, `app/handlers/servicer.py:4210`): legacy sector and fundamentals inputs,
  `range_msg = [day_end(S) − 400 d, day_end(S)]` (369's window, 369 design.md:423-425), a benchmark
  window equal to the primary window, and the session's bar. Every loader it calls (bars, benchmark
  bars, fundamentals, fundamentals snapshot) receives the background `_readiness_materializer_bars_sem`
  (`servicer.py:634`) — the interactive path passes `_bars_fetch_sem` to all three (`:4198, :4207`).
- **Bars**: it uses 368's stored `analysis.symbol_bar` row for S (the same bar the projection used), not a
  fresh fetch; symbols whose bar finality adjusted after evaluation (`data_stage.finality` runs at
  `closed_at + 16 h`, ~08:00 NY, `app/engine/data_stage_ensure.py:34`, after the 07:00 comparator) are
  bucketed `not_comparable{finality}`.
- Compared: `passing`, `total`, leaf states, `conviction` within 1e-9. `not_comparable{inputs}` is
  scoped to strategies with `fundamental_inputs` formulas (snapshot vs point-in-time) and sector
  overrides; the 198 point-in-time fundamentals operand (`_load_fundamentals`, `servicer.py:1899-1911`)
  is comparable and compared. The § 2.4 coverage rule accepts the bucketed strategies with this
  explanation.

### 2.3 Opportunity aspect

- **Denominator**: the session's legacy opportunity rows that are neither provenance markers nor
  zeroed-conviction sentinels (`servicer.py:6332-6359`) and have a non-empty `strategy_id`.
- **`unattributed`** (D-20): legacy rows with `strategy_id = ""` (held-but-unbound and signal-only rows,
  `servicer.py:5863-5874, 5956-5962, 6038-6041`) are excluded from the denominator and reported in
  their own bucket.
- **Compared** on the intersection, before the `opportunity_actions` filter: `conviction`,
  `passing`/`total`, `muted` (signal rows included: `signal_axis` only ranks, `servicer.py:6000, 6361`).
- `changed{action}`: action differences (signed G4 CHANGE), not mismatches.
- `not_comparable{healed}`: legacy `computed_at` later than the user's last full compute in
  `analysis.opportunity_compute_state` (the heal rewrites `readiness_json` without a full recompute,
  `app/repositories/opportunities.py:176-186`).
- `not_comparable{window}`: legacy row recomputed by a kick after New York midnight following S.
- `membership`: legacy-only rows count against the ratio; projection-only rows are reported outside
  it, broken down `projection_only{reason = uncapped_live | rotation_not_due | signal_snapshot_diff}`.
- **Buckets add up**: legacy rows = `unattributed` + markers/sentinels + `compared` +
  `not_comparable{healed|window}` + `legacy_only`; projection rows = `compared` + `not_comparable{…}` +
  `projection_only{…}`. The report fails (and the session does not count) if either sum is off.

### 2.4 Gate shape (D-18)

Over **N = 10** consecutive closed sessions per host: readiness sample with 0 unexplained mismatches
and **≥ 50 compared pairs** after bucketing; opportunity `compared / denominator ≥ 0.8` **and
`compared ≥ 50`** with 0 unexplained mismatches; each session's denominators are listed in the sign-off; across the window every
live-enabled strategy and every leaf `fn` kind it uses has ≥ 1 compared pair or a written explanation;
369's transition comparison reported alongside (after 382). **Freeze**: the window restarts at 0 on any
analysis image or `analysis` config change deployed to staging (including a comparator/precursor fix);
the `merge-order.md` deploy-hold row and paused analysis deploys enforce it; start and end recorded in
`context.md`.

## 3. Alert delivery (FR-3–FR-6)

- Switch `analysis.pipeline.alert_delivery_enabled` (bool, default `false`, config `064`, reader
  `JobGraphSettings.alert_delivery_enabled`).
- **Ungated watch hook** (fifth-pass #1): `maintenance_tick` (`app/engine/job_graph.py:727-743`) runs
  `reap`, `settle`, the ensures and `stats` only when `worker_enabled()`, and the claim loop then logs
  `loop tick ok state=disabled`. 381 adds `JobGraph.watches` — callables that `maintenance_tick` runs
  through `_guarded("watch", …)` **before and independent of** every `enabled()` gate. `EvaluationWatch`
  is the one watch; it does no job-graph writes and owns three duties:
  1. **switch observation**: maintains `analysis.evaluation_delivery(singleton, enabled_since)` (insert
     on first true, delete on false);
  2. **kill-switch page (D-21)**: logs ERROR `alert delivery on while evaluation is off: worker=<bool>
     evaluation=<bool>` when `alert_delivery_enabled` is true and `pipeline.worker_enabled` or
     `pipeline.evaluation_enabled` is false; an alert pages on that log;
  3. **staleness** (§ 7).
  It runs every `ENSURE_PERIOD_S = 60` (`app/engine/evaluation_ensure.py:33`) and receives the
  marketdata stub `servicer._marketdata` in `app/main.py` (the `EvaluationEnsure` construction at `:263`
  has none; 368's data-stage ensure takes the same stub, `app/main.py:200-221`).
- **Outbox**: `state ∈ {pending, sending, delivered, suppressed}`, columns `claimed_lease` and
  `suppress_reason ∈ {switch_off, before_enabled, older_session, replayed, not_live, not_covered,
  blend}`; counter `analysis.evaluation.outbox{state, reason}`.
- **Dispatch job**, fenced by lease (fourth-pass #3). The handler obeys only `alert_delivery_enabled`;
  the `evaluation_enabled` early `Succeeded()` (`app/jobs/evaluation.py:274-275`) is removed. With
  evaluation off nothing new is enqueued, and an existing dispatch job keeps draining (suppressing when
  the switch is off) so it never strands rows.
  0. drain each owner's watchlists; failure raises retryable before any claim;
  1. reclaim every `sending` row of the session whose `claimed_lease <> job.lease_token`
     (`ClaimedJob.lease_token`, `app/engine/job_graph.py:309`) → `pending`;
  2. claim up to 50 `pending` rows → `sending`, `claimed_lease = job.lease_token` (short `job.db()`
     transaction);
  3. decide (no transaction): `suppressed` with a reason for switch off, `created_at < enabled_since`,
     a bar other than the job's own session or a later `data_stage_runs` session, `state_source =
     'replayed'`, not `live_enabled`, not covered (§ 4.2 step 1 definition, including the snapshot
     signal requirement), blend strategy (D-16);
  4. send via `app/engine/strategy_alerts.py` (payloads of `live_loop.py:839-897`) with
     `EmitAlertRequest.idempotency_key = user|strategy|symbol|bar_date|kind` (D-23); the ledger write
     keeps `"strategy_triggered:" + <same key>`. **Any** error — including one whose outcome is
     unknown — is retried in-attempt with bounded backoff (3 tries: 2 s, 8 s, 30 s) because notify
     dedups on the key; after that the row returns to `pending` and the job raises retryable;
  5. mark `delivered`;
  6. never `Succeeded` while the session has `pending` or `sending` rows; self-stop with rows left
     raises retryable — except as in recovery below.
  Sends run as ordinary awaits: no `asyncio.shield`, no `except BaseException`; a cancellation leaves
  the row `sending` under the job's lease, and the next attempt reclaims it (step 1) and resends under
  the same key.
- **Recovery, bounded by time** (fifth-pass #5/#6): recovery lasts **while S is the latest closed
  session and the next session's evaluation run has not opened**. A self-stop that made progress
  (≥ 1 row left `pending`/`sending`) returns `Succeeded` with a `continuation` flag in its result
  instead of raising. The evaluation ensure, every tick, reads `pipeline_jobs` (not the per-process
  `_enqueued` set, `evaluation_ensure.py:261`) for S's dispatch jobs and, if none is `ready`/`running`
  and S has `pending` or `sending` rows, enqueues `evaluation.dispatch` under the continuation epoch
  `S~c<n>` with `n` = 1 + the highest existing continuation for S. `parse_session_epoch`
  (`app/jobs/evaluation.py:164-168`) is extended to accept `YYYY-MM-DD` and `YYYY-MM-DD~c<n>` (n ≥ 1)
  and still raises `PermanentJobError` on anything else; it returns the session. A `dead` dispatch
  increments `analysis.evaluation.dispatch_dead` (the page; the generic `analysis.pipeline.attempts` has
  only `outcome`, `app/telemetry.py:659-661`) and is continued the same way. When the window ends,
  the ensure marks S's remaining rows `suppressed{older_session}` and logs WARN `evaluation dispatch
  abandoned: session=S rows=<n>` once.
- **Window query** (fifth-pass #6): retiring parity removes the `evaluation_parity` condition and
  column from `_WINDOW_SQL` (`evaluation_ensure.py:38-50`) and the `enqueue_parity` call from `_closing`
  (`:346-352`); otherwise a session would stay in the window forever and enqueue a kind with no
  handler (`pipeline_jobs.py:29`). Analysis `034` deletes `ready`/`dead` `evaluation.parity` and
  `evaluation.legacy_parity` jobs.
- **Duplicates: zero** (D-23). `EmitAlertRequest` gains `string idempotency_key = 10` (additive, C-09;
  `buf breaking` passes; fields 1–9 used). Notify migration `006_alert_idempotency` adds
  `notify.alerts.idempotency_key text NULL` and a unique partial index `WHERE idempotency_key IS NOT
  NULL`. `persistAndBroadcast` (`services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts:81`) inserts
  with `ON CONFLICT DO NOTHING RETURNING`; on conflict it returns the stored `alert_id`/`created_at` and
  skips the `StreamAlerts` broadcast, history, Web Push and fan-out (`dispatchSideChannels`). An empty
  key keeps today's behaviour for every other caller. The key embeds `bar_date`, so it never collides
  across sessions.
- Latest-session-only is unconditional. A flip after a session's dispatch delivers nothing for it.
- **D-15**: kind `fundamentals_unavailable`, written only when the previous canonical row for the pair
  was not `entry_denied = 'fundamentals_unavailable'` (`app/jobs/evaluation_strategy.py:257`); writer
  guard keyed on kind (`app/jobs/evaluation_symbol.py:120-122`); kind CHECK extended. A pair evaluated
  after a gap re-alerts once (accepted).

## 4. Read path (FR-7)

### 4.1 Readiness

Projection only; a pair with no row gets `not_evaluated = true` (additive field on `SymbolReadiness`).
A strategy edit blanks that strategy's readiness until the next close (rows keyed on the definition
fingerprint, `servicer.py:4428-4433`).

### 4.2 Opportunities (binding input to the precursor)

**Session signal snapshot (D-22)**, owned by the precursor and written by 368's universe job, which
already drains `QuerySignals` per user (own and system scope) for the session (`app/jobs/data_stage.py:140,163`
→ `app/engine/universe_reads.py:28` `drain_signals`, `DRAIN_PAGES = 50`, active window `[now, now]`). `drain_signals` is extended to fold, per symbol, the
best active signal (max conviction; its direction) and whether any fundsignal-source signal is active,
and the job writes `analysis.data_stage_signals(session_date, user_id, symbol, best_conviction,
best_direction, fundsignal bool, PK(session_date, user_id, symbol))` in the transaction that writes the
user's universe. A page cap or RPC failure (`UniverseReadError(partial, "page_cap" | "rpc")`, `universe_reads.py:46,51`) marks
`data_stage_users.signals_truncated = true` and increments `analysis.data_stage.signal_snapshot{outcome
= ok|truncated|failed}`; rows already folded are kept. Retention follows the data-stage tables. The
snapshot is refreshed once per session; intraday signals are not seen until the next session (D-22).
Read paths make **zero** ingest calls; the rev-5 read-path drain is withdrawn.

`_projection_opportunities(user_id, session)`:
1. **Pair filter** (fifth-pass #2): keep a `strategy_eval_results` row iff `bound ∨ covered`, where
   bound = the strategy is bound to the symbol through a watchlist, and covered = `live_enabled ∧
   live_coverage(...) == 'covered' ∧ (held ∨ snapshot has an active signal for the symbol)`.
   `live_coverage` alone returns `covered` for any held pair of a no-allowlist strategy
   (`evaluation_parity.py:141-142`) and for every snapshot symbol of a signal-eligible strategy
   (`:145-146`); the signal conjunct restores legacy rule 2b (`servicer.py:5876-5877`). The dispatcher
   (§ 3 step 3) uses the same definition.
2. **Unattributed rows are not produced** (D-20): no `(symbol, "")` rows; signals still surface through
   `signal_confidence` on attributed rows.
3. **Deny / muted** (PRESERVE): `entry_denied = 'deny_list'` (`migrations/033…up.sql:24`) → `muted`,
   provenance `denied`.
4. **Signal fields** read the snapshot for `(session, user, symbol)`; no row → no signal fields.
5. **Blend read filter** (D-17 as amended by D-22): keep a blend row only if the snapshot marks the
   symbol `fundsignal` and `entry_denied` is not `fundamentals_unavailable`. **Fail open**: if the
   user's snapshot is `signals_truncated` (or missing), a blend row whose symbol has no snapshot row is
   kept with `blend_membership_unverified = true` (additive `Opportunity` field 27, owned by the precursor with field 26) and counted in
   `analysis.opportunity.blend_unverified`; it is never silently dropped.
6. **Action rule** (signed G4 CHANGE): `REDUCE` if held ∧ exit fires; else `_action_for(direction,
   held)` when a snapshot signal exists; else `ADD` if held; else `ENTER`.
7. `signal_confidence` = snapshot best conviction; `composite_score` / `symbol_score` unset; rank =
   conviction; `provenance` = `position` when held, `denied` when muted; `session_date`; live-quote
   overlay (D-14); `opportunity_actions` last.

### 4.3 Strategy analytics

`queue_share` over the filtered projection rows of the latest session (denominator change, G4);
`taken_count` from `opportunity_actions` and trading `ListOrders`.

## 5. Retirement (FR-8)

- **Shared module**: `app/engine/live_shared.py` receives `_apply_transition`, `_replay_state`
  (imported by `app/jobs/evaluation_strategy.py:13`), `strategy_symbols` (imported by
  `app/jobs/evaluation_parity.py:12`) and `live_coverage` (defined at `evaluation_parity.py:130`).
  Repointed tests: `tests/conftest.py`, `test_owner_header_guard.py`, `test_evaluation_imports.py`,
  `test_telemetry_instruments.py`, `test_analysis_servicer.py`, `test_fundamentals_formula_servicer.py`,
  `test_fundamentals_pit_pager.py`, `test_unreadable_formula.py`; deleted: `test_live_loop.py`,
  `test_live_loop_telemetry.py`; new import-smoke test over every `app/` module. 382's
  `_row_to_strategy_definition` raise also reaches 369 (`evaluation_strategy.py:14`,
  `evaluation_parity.py:14`) — kept.
- **Kept**: `main.py` `_boot_recompute` → `servicer.recompute_unscored_pairs` (features 065/283).
- **Deleted** (by symbol): `LiveEvaluationLoop` and spawn `"live-loop"`; the entry-backfill spawn
  (`entry_backfill.run_once`); `run_opportunity_refresh_forever` / `"opportunity-refresh"`;
  `run_readiness_materializer_forever` / `"readiness-materializer"`; modules `app/engine/live_loop.py`,
  `live_loop_telemetry.py`, `entry_backfill.py`;
  `app/repositories/{readiness_cache,opportunity_compute_state,strategy_cooldowns,opportunities}.py`;
  `app/jobs/evaluation_parity.py`; the precursor's `evaluation.legacy_parity`; servicer methods
  `_compute_opportunities`, `_kick_opportunity_recompute`, `_kick_opportunity_retry`,
  `_kick_readiness_refresh`, `_replace_and_stamp_compute_state`, `_retry_unavailable_symbols`,
  `_read_opportunity_queue`, `_opportunity_refresh_tick`, `_opportunity_refresh_hour`,
  `_readiness_materializer_tick`, `_readiness_materializer_hour`, `_materialize_readiness_for_owner`,
  `_live_only_cycle_days`, `_log_live_only_shortfall`, `_read_source` and the legacy branches of
  `EvaluateReadiness` / `GetWatchlistReadiness`; 382's live-loop additions (`StrategyEvaluator`
  `call_timeout_s`, `_LIVE_CALL_TIMEOUT_S`, `analysis.live_loop.pairs{unreadable,timeout}`, its
  once-per-session memo and `done_at` cutoff).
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
- **Analysis `034`**: outbox `state` CHECK → `('pending','sending','delivered','suppressed')`; kind CHECK
  gains `fundamentals_unavailable`; `CHECK ((state = 'pending') = (drained_at IS NULL))`
  (`033 up.sql:44`) → `CHECK ((state IN ('pending','sending')) = (drained_at IS NULL))`; columns
  `claimed_lease text NULL`, `suppress_reason text NULL CHECK (…)`; table `evaluation_delivery`; drops
  `opportunities`, `opportunity_compute_state`, `readiness_cache`, `strategy_cooldowns`. Down: rows
  `sending`/`delivered` → `suppressed`, rows of the new kind deleted, then the CHECKs restored; dropped
  tables recreated empty with their cumulative DDL (incl. 030's `live_only_cursor`). A `real_pg`
  up → down → up test proves it.
  `034` also deletes `evaluation.parity` / `evaluation.legacy_parity` jobs (§ 3 window query).
- Retention (`app/jobs/evaluation.py:133-138`) prunes `delivered` like `suppressed`.
- **Notify `006_alert_idempotency`** (D-23): column + unique partial index (§ 3); down drops both. A
  `real_pg` test proves a repeated key returns the first `alert_id` and broadcasts nothing.

## 6. Rollout

- 382, 325, 330, 337 merged; precursor deployed; the deploy hold starts with session 1 (§ 2.4).
- After the window: soak the 381 build on homelab only with `main-dev` deploys paused there, ≥ 1 session
  with delivery off; rehearse `034`-down + `064`-down + redeploy on homelab.
- Merge with § 2.4 sign-off, O-1 (FR-2) and the soak result in `context.md`.

## 7. Surfaces (FR-9, C-14) and observability

- **UI** (`services/xstockstrat-ui/`): `src/app/insights/opportunities/page.tsx`,
  `src/hooks/useOpportunities.ts` (no computing/compute-failed states; "as of" from `session_date`; no
  composite/symbol score column or sort), `src/components/insights/WatchlistReadiness.tsx`,
  `src/hooks/useWatchlistReadiness.ts`, `src/lib/readinessRollup.ts` (not-evaluated state),
  `/trader/positions/[symbol]` (SignalReadiness via `EvaluateReadiness`, `useOpportunities(…, symbol)`;
  no strategy-less chip, D-20), `src/components/copilot/CopilotRail.tsx:37`, the analytics Edge /
  queue-share header; e2e fixtures per C-12/C-13.
- **Agent** (`services/xstockstrat-agent/app/tools.py`): `list_opportunities` (`:1955`; drop the
  computing hint, report `session_date`, no composite/symbol score), readiness-backed tools, the
  current-sector wording at `:1234-1235` (projection rows are point-in-time); `docs/runbooks/mcp-tools.md`
  states the daily cadence, the blend alert CHANGE (D-16), the strategy-edit blank-out (§ 4.1) and the
  dropped unattributed rows (D-20).
- **Notify** (`services/xstockstrat-notify/`): `EmitAlert` dedup (§ 3), migration `006`, the
  service `CLAUDE.md` and `packages/proto/notify/v1/notify.proto` field 10 + regenerated stubs.
- **strat-lab** (`plugins/strat-lab/skills/backtest/SKILL.md`): `:51` (no independent ranking axis),
  `:54`, `:65-66` (edit blank-out; turning live off stops alerts while 369 still evaluates), `:128-140`,
  `:165-166`, `:186`, blend alert CHANGE.
- **Observability**:
  - liveness: alert when `loop tick ok` `loop="pipeline_worker"` is absent for 30 min, 24/7;
  - staleness (in `EvaluationWatch`, § 3, so it fires with the worker off): asks marketdata `GetLastClosedSession` (as `app/engine/data_stage_ensure.py:200-224`
    and 382 do) and logs WARN `evaluation run late: session=S` when close + 6 h passes with no done
    evaluation run for S (including when no data-stage run was opened), or when a run finishes with
    `unevaluated > 0` (`evaluation_ensure.py:310-322`); alert on the log, `noDataState: OK`, no
    market-hours mute;
  - kill-switch page (§ 3, D-21) and dead-dispatch page (`analysis.evaluation.dispatch_dead`);
  - new instruments `analysis.data_stage.signal_snapshot{outcome}` and
    `analysis.opportunity.blend_unverified` (D-22), and notify `notify.alerts.deduplicated` (D-23);
  - replaces `xstk-analysis-no-scoring` (`packages/otel/alerts/alert-rules.yaml:127-147`); updates
    `packages/otel/dashboards/signal-pipeline-throughput.json:107`, `packages/otel/produced-signals.tsv:23,27`,
    `packages/otel/alerts/README.md:19,30`, `packages/otel/docs/context-constitution.md:17`,
    `scripts/tests/test_check_otel_produced_signals.py:193`.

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
- **New CHANGE row**: a strategy edit blanks that strategy's readiness until the next close (§ 4.1).

**G4 — opportunity reads**
- `A/opportunities-server-side-filters.feature`: 18, 26, 32, 45, 60, 66, 73, 79, 86, 93, 106, 113 PRESERVE (26 = muted rule); 52, 99 CHANGE (sources reduced to `position`/`denied`).
- `U/opportunities-server-side-filters.feature`: 15, 22 PRESERVE.
- `A/opportunities-pagination-drain.feature`: 13 PRESERVE. `U/opportunities-pagination-drain.feature`: 14, 25, 32, 40, 47 PRESERVE. `G/opportunities-pagination-drain.feature`: 12 PRESERVE.
- `U/watchlist-opportunity-signal-cues.feature`: 11, 17, 23, 29, 35, 41, 47, 53, 59, 83, 97 PRESERVE; 65, 71, 77 CHANGE (source tags and filter).
- `U/opportunity-live-market-enrichment.feature`: 13, 19, 37, 43, 55, 67, 73, 79, 85 PRESERVE; 25, 31, 49, 61 CHANGE (sparkline, target and stop unset). `G/opportunity-live-market-enrichment.feature`: 12 CHANGE (target always absent).
- `U/fix-row-menu-stays-open.feature`: 85 PRESERVE. `G/fix-mcp-deadline-budget.feature`: 24 PRESERVE (bound re-verified at `/sdd-spec` with the drain deadline). `C/config-dead-rows-prune.feature`: 12, 23, 31 PRESERVE (`sparkline_bars` stays a dead row). `C/fix-live-enrich-ttl-seed.feature` (330): PRESERVE (D-14).
- **New CHANGE rows**: the action rule (§ 4.2 step 6); `queue_share`'s denominator (§ 4.3).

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
- `A/private-by-default-templates.feature`: 23, 29 CHANGE (dispatcher path, same coverage).
- `A/fix-push-untargeted-broadcast.feature` and the notify copy: 7, 13 PRESERVE (same `target_user_id` payload, D-2).
- `A/fix-analysis-held-position-drains.feature`: 50 CHANGE (drain in dispatch step 0 and 368's snapshot).
- `U/opportunities-latency-fix.feature`: 6 PRESERVE (BFF 30 s deadline). `M/opportunities-latency-fix.feature`:
  6, 13, 20, 27 PRESERVE — `BatchGetBars` loses its only analysis caller (the deleted opportunity compute)
  but the RPC and its rules stay; `BatchGetLatestPrice` is still read by the D-14 overlay.
- `U/fix-ui-trader-feedback.feature`: 38 PRESERVE (opportunity actions unchanged).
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
- `P:300` (`@AC-26 @feature-224`, "System-owned fundamentals signals are visible to every user"; step
  303 "When the live loop evaluates") CHANGE: restated as the session signal snapshot including the
  system-owned signal (D-22).

**G10 — pipeline suites**: `A/strategy-eval-projection.feature`: 79, 109, 420 CHANGE (delivery, parity retired); `M/strategy-eval-projection.feature`: PRESERVE. `A/symbol-data-stage.feature`: 245 CHANGE.

**G11 — cadence**: **new CHANGE row**: live evaluation was every 60 s on the forming bar; now once per closed daily bar (program D-2).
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

## 10. Operator decisions

All design-gate decisions are recorded (debate.md D-14…D-23). The operator still approves or rejects
the design as a whole and signs § 8 at approval.

## 11. Open risks

- No rollback after merge; forward fixes only.
- No alerts from merge until delivery is turned on; a flip after a session's dispatch skips that session.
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
