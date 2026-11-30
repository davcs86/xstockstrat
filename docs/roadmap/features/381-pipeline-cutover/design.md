# Design: pipeline-cutover (381) — DRAFT rev 4, awaiting operator approval

**Status**: draft at the design approval gate (round 4). Revs 1–3 were each reviewed by an independent
design-adversary (all NEEDS WORK for details, no Floor breach). Rev 4 applies every third-pass
objection and the operator's round-3 decisions (debate.md D-14…D-19). Rounds were inline; a fourth
independent pass precedes approval. Paths are under `services/xstockstrat-analysis/` unless stated.

## 1. Approach and order

Order: **382** `fix-live-loop-evaluates` merged and deployed → **325**, **330**, **337** merged →
**precursor** `eval-parity-opportunities` (not yet storied) merged and deployed → a 10-session parity
window on staging under a deploy hold → **381**, one change that:
1. turns 369's dispatcher into the alert path behind a seeded-off switch, delivering only where the
   live loop delivered (FR-3–FR-6);
2. serves `EvaluateReadiness`, `GetWatchlistReadiness`, `ListOpportunities` and `GetStrategyAnalytics`
   from 369's rows; `read_source` retired (FR-7);
3. moves the live loop's shared helpers to `app/engine/live_shared.py`, then deletes the live loop, the
   opportunity refresh and kicks, the readiness materializer and cache, the caps, the entry backfill,
   both parity jobs and 382's live-loop additions (FR-8);
4. updates every UI, agent, plugin and observability surface (FR-9, § 7).

## 2. Merge gate (FR-1)

### 2.1 Precursor — binding inputs (D-19)

381 §§ 2 and 4.2 are **binding inputs** to the precursor's story; any deviation in the precursor's
design reopens 381 § 2. The precursor owns:
- `_projection_opportunities(user_id, session)` with the pair filter, deny/muted rule, action rule,
  D-6 signal read and blend read filter of § 4.2;
- `Opportunity.session_date` (field 26);
- `evaluation.legacy_parity`, enqueued next morning 07:00 New York per closed session, with the
  stratified sampler (§ 2.2) and the opportunity comparison (§ 2.3);
- a migration for its reports: `analysis.evaluation_parity` has `PRIMARY KEY (session_date)` with one
  report per session (`migrations/033_strategy_eval_projection.up.sql:47-48`), so the precursor adds
  `analysis.evaluation_legacy_parity (session_date, aspect, …, PRIMARY KEY (session_date, aspect))`;
- 381's AC-13 (moved; 381 keeps the ID unused).

### 2.2 Readiness aspect — stratified sample (D-18)

Per session and host, the precursor computes the legacy readiness itself with
`compute_readiness_row` (`app/services/readiness.py`) for **~100 projection pairs**, stratified by
strategy and by leaf `fn` kind, using the session's bar (same `bar_epoch`), and compares with the
projection row (`passing`, `total`, leaf states; `conviction` within 1e-9). The denominator is the
sample; the extra staging load is bounded at ~100 legacy computes per session per host. No dependence
on the materializer or interactive reads.

### 2.3 Opportunity aspect

- **Denominator**: the session's legacy opportunity rows that are neither provenance markers nor
  zeroed-conviction sentinels (`app/handlers/servicer.py:6332-6359`).
- **Compared** on the intersection (same user, strategy, symbol, session), before the
  `opportunity_actions` filter: `conviction` (readiness-only; `signal_axis` affects only rank,
  `servicer.py:6000, :6361`, so signal rows are compared too), `passing`/`total`, `muted`.
- `action`: counted under `changed{action}` (signed G4 CHANGE, § 4.2), not a mismatch.
- `not_comparable{healed}`: a legacy row whose `computed_at` is later than the user's last full
  compute in `analysis.opportunity_compute_state` (the heal re-stamps `computed_at` and rewrites
  `readiness_json` without a full recompute, `app/repositories/opportunities.py:176-186`).
- `membership`: legacy rows with no projection row count against the ratio; projection-only rows are
  reported outside the ratio.

### 2.4 Gate shape (D-18)

Over **N = 10** consecutive closed sessions per host:
- readiness: the ~100-pair sample per session with 0 unexplained mismatches;
- opportunity: `compared / denominator ≥ 0.8`, 0 unexplained mismatches;
- coverage, across the window: every **live-enabled** strategy and every leaf `fn` kind those
  strategies use has ≥ 1 compared pair, or a written explanation in `context.md`;
- reported alongside: 369's transition comparison (supporting evidence, after 382);
- **freeze (N10)**: the window restarts at 0 if any analysis image or analysis config change deploys
  to staging (any path under `services/xstockstrat-analysis/` or an `analysis` namespace config
  write). Mechanism: a `merge-order.md` deploy-hold row for the window, and `main-dev` deploys paused
  for analysis on both staging hosts; the operator records the window start and end in `context.md`.

## 3. Alert delivery (FR-3–FR-6)

- Switch `analysis.pipeline.alert_delivery_enabled` (bool, default `false`, config `064`, reader
  `JobGraphSettings.alert_delivery_enabled`).
- **Switch observation**: `EvaluationEnsure.tick()` maintains `analysis.evaluation_delivery
  (singleton, enabled_since)` — insert on first true, delete on false — before its early return when
  `evaluation_enabled` is false (`app/engine/evaluation_ensure.py:270`); `ENSURE_PERIOD_S = 60`.
- **Outbox**: states `pending → sending → delivered | suppressed`; columns `claimed_attempt`,
  `suppress_reason ∈ {switch_off, before_enabled, older_session, replayed, not_live, not_covered,
  blend}`; counter `analysis.evaluation.outbox{state, reason}`.
- **Dispatch job** (once per session after `mark_done`), fenced by attempt (third-pass #3):
  0. drain each owner's watchlists; a failed drain raises retryable before any claim;
  1. reclaim: every `sending` row of the session with `claimed_attempt < job.attempts` → `pending`
     (no wall clock; the job backoff is 5–300 s, `app/engine/job_graph.py:24-25`);
  2. claim — short `job.db()` transaction: up to **50** `pending` rows (sized to the
     `DISPATCH_SELF_STOP_S = 120` budget, `app/jobs/evaluation.py:30`) → `sending`,
     `claimed_attempt = job.attempts`;
  3. decide outside a transaction, `suppressed` with a reason when: switch off; `created_at <
     enabled_since`; the bar is not the job's own session or a later `data_stage_runs` session
     exists; `state_source = 'replayed'`; strategy not `live_enabled`; `live_coverage(...) !=
     'covered'`; blend strategy (D-16);
  4. send via `app/engine/strategy_alerts.py`, ledger `idempotency_key =
     "strategy_triggered:" + user|strategy|symbol|bar_date|kind`; failure → row back to `pending`,
     raise retryable;
  5. mark `delivered`;
  6. the job **never returns Succeeded while the session has `pending` or `sending` rows**; self-stop
     with rows left raises retryable; a `dead` dispatch job is paged (alert on
     `analysis.pipeline.attempts{outcome="dead"}` for kind `evaluation.dispatch`).
- Duplicate risk: one full duplicate alert per crash between send and mark (notify dedups only
  external fan-out for 300 s, `services/xstockstrat-notify/src/fanout/fanout.ts:82-92`; Web Push none,
  `webPush.ts:49`). Accepted.
- Latest-session-only is unconditional. A flip after a session's dispatch delivers nothing for it.
- **D-8 (D-15)**: kind `fundamentals_unavailable`, written only when the previous canonical row for
  the pair was not `entry_denied = 'fundamentals_unavailable'` (369 sets it every bar,
  `app/jobs/evaluation_strategy.py:257`); writer guard keyed on kind
  (`app/jobs/evaluation_symbol.py:120-122`); kind CHECK gains the value. A pair evaluated after a gap
  (no previous canonical row) re-alerts once — accepted by the operator.

## 4. Read path (FR-7)

### 4.1 Readiness

Projection only; a pair with no row gets `not_evaluated = true` (additive field). A strategy edit
blanks the strategy's readiness until the next close, because rows are keyed on the definition
fingerprint (`app/handlers/servicer.py:4428-4433`) — stated in G3, strat-lab `SKILL.md:65-66` and
`docs/runbooks/mcp-tools.md`.

### 4.2 Opportunities (binding input to the precursor)

`_projection_opportunities(user_id, session)`:
1. **Pair filter** (third-pass #1; REOPENS O-14): keep only pairs legacy would produce — strategy
   bound to the symbol through a watchlist, **or** symbol held, **or**
   `live_coverage(...) == 'covered'` (`app/engine/live_shared.py`); not every active strategy ×
   every snapshot symbol.
2. **Deny / muted** (PRESERVE): `entry_denied = 'deny_list'` (`migrations/033…up.sql:24`) →
   `muted = true` with `denied` provenance (`opportunities-server-side-filters.feature:26-29`,
   `fix-symbol-page-alerts-ui.feature:22`; ledger `fails.md:1546, :2338`).
3. **Signal read** (D-6): one `QuerySignals` page, scope `SIGNAL_SCOPE_UNSPECIFIED` (own + system,
   `packages/proto/ingest/v1/ingest.proto:159,165`), deadline `opportunity.live_enrich_timeout_ms`
   (this borrowing holds only because D-7 A keeps that key); failure and **page truncation** are
   counted and logged as distinct reasons (`signal_read{outcome=ok|failed|truncated}`); rows are
   served without signal fields on failure.
4. **Blend read filter** (D-17): from the same page, keep a blend-strategy row only if the symbol has
   a signal from the fundsignal source slug and the row's `entry_denied` is not
   `fundamentals_unavailable`; no extra call (AC-9 holds).
5. **Action rule** (signed G4 CHANGE): `REDUCE` if held and exit fires; else `_action_for(direction,
   held)` when a signal exists; else `ADD` if held; else `ENTER`.
6. `signal_confidence` = best signal conviction; `composite_score` / `symbol_score` unset; rank =
   conviction; `provenance` = `["position"]` when held (plus `denied` when muted); `session_date` set;
   live-quote overlay (D-14); `opportunity_actions` applied last.

### 4.3 Strategy analytics

`queue_share` over the filtered projection rows of the latest session (denominator change noted in
G4); `taken_count` from `opportunity_actions` and trading `ListOrders`.

## 5. Retirement (FR-8)

- **Shared module first (N1)**: `app/engine/live_shared.py` (one name; supersedes rev 2's
  `live_coverage.py`) receives `_apply_transition`, `_replay_state` (imported by
  `app/jobs/evaluation_strategy.py:13`), `strategy_symbols` (imported by
  `app/jobs/evaluation_parity.py:12`) and `live_coverage` (defined at `evaluation_parity.py:130`).
  Importers repointed, including tests: `tests/conftest.py`, `test_owner_header_guard.py`,
  `test_evaluation_imports.py`, `test_telemetry_instruments.py`, `test_analysis_servicer.py`,
  `test_fundamentals_formula_servicer.py`, `test_fundamentals_pit_pager.py`,
  `test_unreadable_formula.py`; `test_live_loop.py` and `test_live_loop_telemetry.py` are deleted. An
  import-smoke test imports every module under `app/`. Note: 382 makes
  `_row_to_strategy_definition` raise on an empty definition, which also reaches 369
  (`evaluation_strategy.py:14`, `evaluation_parity.py:14`) — kept.
- **Kept**: `main.py` `_boot_recompute` → `servicer.recompute_unscored_pairs` (features 065/283).
- **Deleted**, cited by symbol: `LiveEvaluationLoop` and its spawn `"live-loop"`; the entry-backfill
  spawn (`entry_backfill.run_once`); `run_opportunity_refresh_forever` / `"opportunity-refresh"`;
  `run_readiness_materializer_forever` / `"readiness-materializer"`; `app/engine/live_loop.py`,
  `live_loop_telemetry.py`, `entry_backfill.py`;
  `app/repositories/{readiness_cache,opportunity_compute_state,strategy_cooldowns,opportunities}.py`;
  `app/jobs/evaluation_parity.py` and the precursor's `evaluation.legacy_parity`; the servicer's
  compute, kick, materializer and refresh methods; **382's live-loop additions** (`StrategyEvaluator`
  `call_timeout_s`, `_LIVE_CALL_TIMEOUT_S`, `analysis.live_loop.pairs{unreadable,timeout}`, its
  once-per-session evaluation memo and `data_stage_runs.done_at` cutoff), read from
  `origin/feature/fix-live-loop-evaluates` design.md at `/sdd-spec` time.
- Keys and inventories: unchanged from rev 3 (spec), checked on the wiring gate, code-default reads,
  `SCALAR_BOUNDS_REGISTRY` and the service `CLAUDE.md` key rows.
- Config `064` and analysis `034`: as rev 3, with `claimed_attempt` instead of `claimed_at`, the
  `fundamentals_unavailable` kind (D-15) and `suppress_reason` value `blend`; `real_pg` up → down → up.

## 6. Rollout

- 382, 325, 330, 337 merged; precursor deployed; the deploy hold starts with session 1 (§ 2.4).
- After the window: soak the 381 build on homelab only with `main-dev` deploys paused there, ≥ 1
  session with delivery off; rehearse `034`-down + `064`-down + redeploy on homelab.
- Merge with § 2.4 sign-off, O-1 (FR-2) and the soak result in `context.md`.

## 7. Surfaces (FR-9, C-14) and observability

- UI, agent: as rev 3, plus the blend alert CHANGE (D-16) stated in `docs/runbooks/mcp-tools.md`.
- `strat-lab` (`plugins/strat-lab/skills/backtest/SKILL.md:51` "independent ranking axis" — removed
  with D-6; `:54, :65-66` incl. the strategy-edit blank-out of § 4.1; `:128-140`; `:165-166`; `:186`;
  the blend alert CHANGE).
- **Observability (third-pass #4)**:
  - liveness: alert when `loop tick ok` with `loop="pipeline_worker"` is absent for 30 min, 24/7;
  - staleness: the ensure logs WARN `evaluation run late: session=S` when close + 6 h passes with no
    `done_at`, or when a run finishes with `unevaluated > 0` (`evaluation_ensure.py:310-322`); alert
    on that log appearing, `noDataState: OK`, no market-hours mute;
  - replaces `xstk-analysis-no-scoring` (`packages/otel/alerts/alert-rules.yaml:127-147`); updates
    `packages/otel/dashboards/signal-pipeline-throughput.json:107`,
    `packages/otel/produced-signals.tsv:23,27`, `packages/otel/alerts/README.md:19,30`,
    `packages/otel/docs/context-constitution.md:17` and
    `scripts/tests/test_check_otel_produced_signals.py:193`;
  - dead dispatch page (§ 3 step 6).

## 8. Business rules (C-16) — behaviour inventory

As rev 3 G1–G12, with these changes:
- G3 adds: a strategy edit blanks readiness until the next close (§ 4.1).
- G4 adds: PRESERVE the deny/muted rule (`opportunities-server-side-filters.feature:26-29`,
  `fix-symbol-page-alerts-ui.feature:22`); CHANGE the action rule and `queue_share` denominator;
  `fix-row-menu-stays-open.feature:89` (ui) CHANGE if it relies on composite/symbol score;
  `config-dead-rows-prune.feature:13-20` (`sparkline_bars`) CHANGE (sparkline unset);
  `fix-live-enrich-ttl-seed` (config) PRESERVE (D-14 keeps the overlay).
- G5 adds: `fundamentals-formula-inputs.feature:29` and `sector-classification-strategy-params.feature:57`
  (analysis) — CHANGE where they assert live-loop or queue behaviour, PRESERVE backtest rows.
- G6 adds: blend alerts CHANGE (D-16) — `fix-blend-queue-fundamentals-universe:14,23,31`,
  `fundamentals-blend-universe:41`; `fix-mcp-deadline-budget.feature:24` (agent) PRESERVE or CHANGE per
  its read path (checked at `/sdd-spec`).
- G9 adds: `platform.feature:303, :1344, :1362, :2600` (337 AC-18 included; 337 merges first, so 381
  CHANGEs it).
- G10 names the suite: `services/xstockstrat-analysis/acceptance/strategy-eval-projection.feature:79,109,420`
  (analysis); the marketdata `strategy-eval-projection.feature` is unaffected (PRESERVE).

## 9. Operator decisions still open

None of the design-gate decisions remain open (D-14…D-19 recorded). The operator still approves or
rejects the design as a whole, and signs the C-16 groups G1–G12 at approval.

## 10. Constitution touched

C-05, C-09, C-10(b), C-11, C-14, C-15, C-16, C-18 (`live_shared.py`), F-08.

## 11. Open risks

- No rollback after merge; forward fixes only.
- No alerts from merge until delivery is on; a late flip skips that session.
- One full duplicate alert per crash between send and mark.
- A pair evaluated after a gap re-alerts once for `fundamentals_unavailable` (D-15, accepted).
- Blend strategies do not alert until program feature 6 (D-16).
- The window restarts on any analysis deploy; the deploy hold blocks unrelated analysis fixes for
  ~2 weeks.
