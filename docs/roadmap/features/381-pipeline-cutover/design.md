# Design: pipeline-cutover (381) — DRAFT rev 3, awaiting operator approval

**Status**: draft at the design approval gate (round 3). Rev 1 and rev 2 were each reviewed by an
independent design-adversary (both NEEDS WORK / approve-with-changes for the direction, no Floor
breach). Rev 3 applies every second-pass objection (debate.md round 4) and the operator's round-2
decisions (P, D-5, D-6, R-4). Rounds were run inline; a third independent pass precedes approval.
Paths are under `services/xstockstrat-analysis/` unless stated.

## 1. Approach and order

Order (operator decision P): **382** `fix-live-loop-evaluates` merged and deployed → **precursor**
`eval-parity-opportunities` (not yet storied) merged and deployed → an `N`-session parity window on
staging → **381**, one change that:
1. turns 369's dispatcher into the alert path behind a seeded-off switch, delivering only where the
   live loop delivered (FR-3–FR-6);
2. serves `EvaluateReadiness`, `GetWatchlistReadiness`, `ListOpportunities` and `GetStrategyAnalytics`
   from 369's rows, `read_source` retired (FR-7, D-5);
3. moves the live loop's shared helpers to `app/engine/live_shared.py`, then deletes the six loops,
   their keys, tables and both parity jobs (FR-8);
4. updates every UI, agent, plugin and observability surface (FR-9, § 7).

## 2. Merge gate (FR-1) — designed against the precursor

### 2.1 What the precursor ships (named here, storied separately)

- `_projection_opportunities(user_id, session)` — the projection opportunity builder 381's
  `ListOpportunities` will call (§ 4.2), shipped first so the comparator tests exactly the code that
  will serve reads.
- `evaluation.legacy_parity` — a sibling of 369's parity job, enqueued next morning 07:00 New York
  for each closed session, writing an `analysis.evaluation_parity` aspect row per session and
  counters `analysis.evaluation.parity{aspect="readiness"|"opportunity", result}`.
- 369's AC-13 (moved): an action difference on the intersection is reported under the CHANGE bucket,
  not as a mismatch (§ 2.3).

### 2.2 Eligible sets, counted independently (objection N3)

The comparator first counts, per host and session, the **eligible** pairs from sources independent
of the legacy writers:
- readiness eligible = (user, live-enabled strategy, symbol) with a watchlist binding to that
  strategy **and** a covered 369 result row for the session, entry rule only — exactly what the
  materializer warms (`app/handlers/servicer.py:6556-6566`, `:6703`), recomputed from
  `analysis.strategies` and the portfolio watchlist drain, not from `readiness_cache`;
- opportunity eligible = (user, strategy, symbol) rows of the projection builder for the session
  plus legacy rows for the same session (union), so legacy-only rows are visible.
"Verify one session" passes when `compared / eligible ≥ 0.8` on both hosts for both aspects; on
staging `readiness_materializer.enabled = true` for the window and `refresh_hour_utc = 0` keeps it
before the 07:00 NY comparator.

### 2.3 Comparison rules (objection N2)

- **Readiness**: same bar identity (`readiness_json` bar time and `bar_epoch` equal to the projection
  row's), legacy row computed after the session's bar row and before the next session's; equal
  `passing`, `total`, leaf states; `conviction` within 1e-9.
- **Opportunity**, on the **intersection** (same user, strategy, symbol, session), compared
  **before** the `opportunity_actions` filter:
  - compared fields: `conviction`, `passing`/`total` (readiness-driven);
  - `action`: not a mismatch; the projection action rule (§ 4.2) is a signed G4 CHANGE; differences
    are counted under `changed{action}` for the operator to read;
  - `not_comparable{signal}`: legacy row with `signal_axis > 0` (signal-weighted rank);
  - `not_comparable{marker}`: legacy provenance marker row or a zeroed-conviction sentinel row
    (`app/handlers/servicer.py:6332-6359`);
  - `not_comparable{healed}`: legacy rows whose `computed_at` was re-stamped by the heal path without
    a recompute (`app/repositories/opportunities.py:159-186`), detected by `computed_at` newer than
    the row's `readiness_json` bar stamp;
  - `membership`: legacy-only rows (no projection row) and projection-only rows, counted, not
    compared.

### 2.4 Gate shape (D-10 proposal; objection N4)

Over `N = 10` consecutive closed sessions per host, after 382 and the precursor are deployed:
- per session and aspect: `compared / eligible ≥ 0.8` and `compared ≥ 50`;
- across the window: every active strategy, and each leaf `fn` kind in use, has ≥ 1 compared pair,
  or a written explanation in `context.md`;
- 0 unexplained mismatches (explained = 369's named causes plus the signed CHANGEs);
- reported alongside: 369's transition comparison (supporting evidence, R-4 reopened);
- **freeze (objection N10)**: the window restarts at 0 if any change under
  `services/xstockstrat-analysis/app/{services,jobs,engine}` deploys to staging during it.

## 3. Alert delivery (FR-3–FR-6)

- Switch `analysis.pipeline.alert_delivery_enabled` (bool, default `false`, config `064`, reader
  `JobGraphSettings.alert_delivery_enabled`).
- **Switch observation**: `EvaluationEnsure.tick()` maintains `analysis.evaluation_delivery
  (singleton, enabled_since)` — insert on first true, delete on false — **before** its early return
  when `evaluation_enabled` is false (`app/engine/evaluation_ensure.py:270`); the tick runs every
  `ENSURE_PERIOD_S = 60` s.
- **Outbox states** `pending → sending → delivered | suppressed`; new columns `claimed_at`,
  `suppress_reason ∈ {switch_off, before_enabled, older_session, replayed, not_live,
  not_covered, kind_disabled}`; counter `analysis.evaluation.outbox{state, reason}`.
- **Dispatch job** (once per session, after `mark_done`, `evaluation_ensure.py:197-202`):
  0. drain each owner's watchlists (portfolio `ListWatchlists`); a failed drain **raises a retryable
     error before any claim** (objection N6);
  1. reclaim: rows `sending` with `claimed_at < now() − 10 min` go back to `pending` (objection N5);
  2. claim — short `job.db()` transaction: `pending → sending`, `claimed_at = now()`,
     `FOR UPDATE SKIP LOCKED LIMIT 1000`; commit;
  3. decide outside a transaction; `suppressed` with a reason when: switch off; `created_at <
     enabled_since`; the row's bar is not the job's own session epoch, or a `data_stage_runs` row has
     a later `session_date` (objection N7, DB-only "latest"); result row `state_source = 'replayed'`;
     strategy not `live_enabled`; `live_coverage(...) != 'covered'` (`undecidable` included);
  4. send outside a transaction via `app/engine/strategy_alerts.py` (payloads of
     `live_loop.py:839-897`), ledger `AppendEvent` with
     `idempotency_key = "strategy_triggered:" + user|strategy|symbol|bar_date|kind`; on a send failure
     the row returns to `pending` and the job **raises a retryable error**;
  5. mark `delivered` in a short transaction;
  6. `DISPATCH_SELF_STOP_S` reached with rows remaining → **raise retryable** instead of succeeding
     (`app/jobs/evaluation.py:283`).
- **Duplicate risk, restated**: a crash after a send and before the mark re-sends that row on the
  retry: the ledger event is idempotent; notify dedups only external fan-out for 300 s
  (`services/xstockstrat-notify/src/fanout/fanout.ts:82-92`); the in-app stream, history and Web Push
  (`webPush.ts:49`) have no dedup — **one full duplicate alert per crash** in that window. Accepted.
- **Latest-session-only is unconditional** (objection N13); no flag.
- Flipping delivery on after a session's dispatch has run (about 17:00–18:00 New York) delivers
  nothing for that session (documented in `evaluation.md`).
- **Coverage**: `live_coverage` with `held` / `in_snapshot` from `analysis.data_stage_universe` and
  watchlist membership from step 0.
- **D-8 mechanics if A** (objection N8): the writer emits `fundamentals_unavailable` only when the
  previous canonical row for the pair was not `entry_denied = 'fundamentals_unavailable'`
  (369 sets it on every bar, `app/jobs/evaluation_strategy.py:257`); the writer guard
  (`app/jobs/evaluation_symbol.py:120-122`) is keyed on `kind`; the kind CHECK gains the value.

## 4. Read path (FR-7)

### 4.1 Readiness (D-5)

`read_source` retired; `_projection_readiness` / `_projection_watchlist_readiness` always. A pair
with no row gets `not_evaluated = true` (new additive field on `SymbolReadiness`) instead of an empty
readiness stamped now (`app/handlers/servicer.py:4441-4442`). G3 CHANGE.

### 4.2 Opportunities (D-6, D-7)

`_projection_opportunities` (shipped by the precursor): one row per (strategy, symbol) from the latest
canonical result row of the latest closed session in the user's snapshot, then:
- one bounded `QuerySignals` read per call (owner + system scope, same deadline pattern as the quote
  overlay; failure → rows served without signal fields) gives `signal_confidence` (best conviction)
  and the signal direction;
- **action rule (signed G4 CHANGE)**: `REDUCE` if held and the exit rule fires; else
  `_action_for(direction, held)` when a signal exists; else `ADD` if held; else `ENTER` (a
  snapshot symbol that is neither held nor signalled is a watchlist symbol, because the snapshot is
  held ∪ signalled ∪ watchlist); a signal that expired since the snapshot yields `ENTER` where legacy
  dropped the row — the CHANGE;
- `composite_score`, `symbol_score` unset; rank = conviction (D-6);
- `provenance` = `["position"]` when held, else omitted; `session_date` (field 26) set;
- live-quote overlay per D-7; `opportunity_actions` applied last.

### 4.3 Strategy analytics

`queue_share` = the strategy's share of the projection rows for the latest session (the denominator
changes from the legacy queue to the projection rows — G4 note); `taken_count` from
`opportunity_actions` and trading `ListOrders` as today.

## 5. Retirement (FR-8)

- **Shared module first (objection N1)**: `app/engine/live_shared.py` receives `_apply_transition`,
  `_replay_state` (imported by `app/jobs/evaluation_strategy.py:13`), `strategy_symbols` and
  `live_coverage` (imported by `app/jobs/evaluation_parity.py:12`); every importer is repointed; an
  import-smoke test imports every module under `app/` after the deletions.
- Deleted: `app/engine/live_loop.py`, `live_loop_telemetry.py`, `entry_backfill.py`,
  `app/repositories/{readiness_cache,opportunity_compute_state,strategy_cooldowns,opportunities}.py`,
  `app/jobs/evaluation_parity.py` and the precursor's `evaluation.legacy_parity`, the servicer's
  compute/kick/materializer/refresh methods, the `_compute_opportunities` import block
  (`servicer.py:5760`), boot spawns `main.py:156, 158-185, 230, 236`.
- Keys: the 19 of the spec table + `projection.read_source` + `strategy.max_concurrent_entry_backfill`
  + the D-6 signal-axis keys (spec). Checked on four inventories (objection #11): the wiring gate's
  seeded rows, code-default-only reads, `SCALAR_BOUNDS_REGISTRY` entries and the key rows in
  `services/xstockstrat-analysis/CLAUDE.md`.
- Config `064`: delete the rows, seed the switch, remove the bounds entries; down re-seeds **code
  defaults**.
- Analysis `034`: outbox `state` CHECK gains `sending`, `delivered` (+ `fundamentals_unavailable` kind
  under D-8 A); `CHECK ((state = 'pending') = (drained_at IS NULL))` (`033 up.sql:44`) rewritten to
  `(state IN ('pending','sending')) = (drained_at IS NULL)`; columns `claimed_at`, `suppress_reason`;
  table `evaluation_delivery`; drops `opportunities`, `opportunity_compute_state`, `readiness_cache`,
  `strategy_cooldowns`. Down: `sending`/`delivered` → `suppressed` (and the new kind's rows deleted)
  before the CHECKs are restored; dropped tables recreated with their cumulative DDL (incl. 030's
  `live_only_cursor`); a `real_pg` up → down → up test.
- Retention (`app/jobs/evaluation.py:133-138`) prunes `delivered` like `suppressed`.

## 6. Rollout

- 382 deployed before session 1 of the window; the window obeys the freeze (§ 2.4).
- After the window: soak the 381 build on **homelab only** with `main-dev` deploys paused there, ≥ 1
  session with delivery off; rehearse `034`-down + `064`-down + redeploy of `main-dev` on homelab.
- Merge only with § 2.4 sign-off, O-1 (FR-2) and the soak result in `context.md`.

## 7. Surfaces (FR-9, C-14) and observability

- UI: `/insights/opportunities`, `useOpportunities`, `WatchlistReadiness.tsx`,
  `lib/readinessRollup.ts`, `/trader/positions/[symbol]` (SignalReadiness, `useOpportunities(…, symbol)`),
  `src/components/copilot/CopilotRail.tsx:37`, the analytics Edge / queue-share header; e2e fixtures
  per C-12/C-13.
- Agent: `list_opportunities` (`app/tools.py:1955`), readiness-backed tools, and the current-sector
  wording at `app/tools.py:1234-1235` (projection rows are point-in-time); `docs/runbooks/mcp-tools.md`.
- `strat-lab` (`plugins/strat-lab/skills/backtest/SKILL.md:54, 65-66, 128-140, 165-166, 186`): alerts
  once per closed daily bar, covered pairs of live-enabled strategies only; turning live off stops
  alerts but 369 still evaluates every active strategy (readiness and opportunities keep showing it).
- **Observability (objection N12)**: replace the critical alert `xstk-analysis-no-scoring`
  (`packages/otel/alerts/alert-rules.yaml:127-147`, keyed on `live_loop: cycle complete`,
  `noDataState: Alerting`) with an evaluation-run heartbeat: alert when no `evaluation run done` log
  for a session exists by close + 6 h; update the dashboard panel
  (`packages/otel/dashboards/signal-pipeline-throughput.json:107`) and the produced-signal entries
  (`packages/otel/produced-signals.tsv:23,27`) in the same change so `check-otel-produced-signals`
  passes.

## 8. Business rules (C-16) — behaviour inventory (grouped for sign-off)

| Group | Suites (scenarios in scope) | Proposed verdict |
|---|---|---|
| G1 rotation, kicks, compute | `opportunity-live-only-rotation` (12), `fix-a-filtered-listopportunities` (2), `opportunity-compute-robustness` analysis/ui/agent, `opportunities-latency-fix` (5), `analysis-concurrency-offload` compute rows, `fix-opportunities-read-hangs` analysis/agent/marketdata (compute-path rows) | RETIRE |
| G2 materializer and loop keys | `watchlist-readiness-precompute` (5), config `readiness-materializer-config-keys` (7), config `opportunity-config-operability` (6), `fix-analysis-live-loop-budget-seed` analysis + config (`:11-95`, keys 064 deletes), `platform.feature:187` | RETIRE |
| G3 readiness reads | `readiness-caching-poll-discipline` analysis/ui, `watchlist-readiness-list-ux` (6), `platform.feature:157`, `fix-python-config-stored-zero.feature:40` | CHANGE → projection read, not-evaluated marker (D-5) |
| G4 opportunity reads | `opportunities-server-side-filters` analysis/ui, `opportunities-pagination-drain` ui/agent/analysis, `watchlist-opportunity-signal-cues` ui (14), `opportunity-live-market-enrichment` ui/agent | PRESERVE where sourced; CHANGE source/provenance filters, the action rule (§ 4.2) and queue_share's denominator (§ 4.3); live quote per D-7 |
| G5 scores | `opportunity-composite-score` analysis/ui/agent, `fix-opportunity-composite-score` ui, `symbol-opportunity-ranking` analysis/ui | CHANGE (D-6: unset until program feature 6) |
| G5b sizing | `wire-signal-confidence-to-position-sizing` ui (`:8,15`) + trading copy (`:8`) | PRESERVE (D-6 keeps `signal_confidence`) |
| G6 live alerts | `block-fundamentals-strategy-on-etf` `@AC-6`, `private-by-default-templates:23,29`, `fix-push-untargeted-broadcast:7,13` (analysis + notify), `fix-analysis-held-position-drains:50`, `fix-analysis-owner-scope:43`, `fix-analysis-evidence-dry:19`, `fix-sector-override-reset:13,45`, `fundamentals-blend-universe:41`, `fix-blend-queue-fundamentals-universe:14,23,31`, `fundamentals-blend-strategy-restrictions:9,18,26` (ManageStrategy/SetStrategyLive rows PRESERVE), `fix-python-loop-supervision:27-35` (live-loop rows) | CHANGE → dispatcher path with the same coverage (FR-4); 215 per D-8; blend per decision |
| G7 isolation | `fix-analysis-per-symbol-isolation` (4) | RETIRE fan-out rows |
| G8 scheduler | `durable-loop-scheduler` (2 of 7 rows) | RETIRE 2, PRESERVE 5 |
| G9 telemetry | `signal-map-instrumentation:5,38`; `platform.feature:670,724` | CHANGE (instruments and heartbeat replaced, § 7) |
| G10 pipeline suites | `symbol-data-stage:245`, `strategy-eval-projection:79,109,420` | CHANGE (delivery on, parity retired) |
| G11 cadence | new row: live evaluation was every 60 s on the forming bar; now once per closed daily bar | CHANGE |
| G12 preserved | `fix-copilotrail-duplicate-rpc:12`, `mcp-list-correlation-prompts` | PRESERVE (verified unaffected) |

## 9. Operator decisions still open (each individually)

- **D-7 — fields without a stored source.** Live quote: A) keep `BatchGetLatestPrice` as a read-time
  overlay with its timeout and memo (AC-9 forbids only bars/indicators) — *recommended*; B) drop.
  `target_price`, `stop_price`, `sparkline`: unset (G4 CHANGE) either way. [Adversary 1: A, flagged
  AC-9 wording, since fixed. Adversary 2: resolved AC-9 (#10); no objection to A.]
- **D-8 — 215 fundamentals-unavailable alert.** A) new outbox kind, edge-triggered (§ 3), writer guard
  keyed on kind — *recommended*; B) drop the alert (CHANGE `@AC-6`). [Adversary 1: A with mechanics.
  Adversary 2: A only with the edge trigger and kind-keyed guard (N8), now in § 3.]
- **Blend — alerts.** The live loop alerted on the blend over the fundamentals universe (fundsignal
  source signals ∩ symbols with fundamentals data). Today's `live_coverage` returns `not_covered` for
  the blend, so dispatch would suppress every blend alert. A) suppress blend alerts until program
  feature 6 retires the blend (CHANGE `fix-blend-queue-fundamentals-universe`, `fundamentals-blend-universe:41`)
  — *recommended*; B) store fundsignal-source membership and a fundamentals flag per snapshot symbol in
  368's universe and cover the blend there (scope growth into 368's writer). [Adversary 1: alerts
  via `live_coverage`. Adversary 2: no position recorded beyond the coverage requirement.]
- **Blend — reads.** Checked: the read-side filter is **not DB-derivable** — `data_stage_universe`
  stores only `session_date, user_id, symbol, held`, and nothing stored records fundsignal-source
  membership or per-symbol fundamentals availability (`symbol_filings_check` holds only the filings
  schedule). A) drop the read-side filter (CHANGE `fundamentals-blend-universe:41`) — *recommended*;
  B) one bounded `QuerySignals(source = fundsignal slug)` per read (folds into the D-6 read). [Both
  adversaries: drop at read.]
- **D-10 — gate shape**: `N = 10`, per-session ratio ≥ 0.8 and ≥ 50 compared per aspect, every active
  strategy and `fn` kind ≥ 1 compared pair, freeze restart (§ 2.4) — accept / change. [Adversary 2: the
  ratio + floor + coverage form, keep N = 10.]
- **Merge order**: recorded hard rows 382 → 381 and precursor → 381. Proposed: 325 before 381; 337
  before 381 (or 337 drops its live-loop edits); 333 rescoped to drop live-loop alerts. [Both
  adversaries: no objection.]
- **C-16**: groups G1–G12 (§ 8) — sign per group.

## 10. Constitution touched

C-05, C-09, C-10(b), C-11, C-14, C-15, C-16, C-18 (shared `live_shared.py`), F-08.

## 11. Open risks

- No rollback after merge; forward fixes only (operator Q1).
- No alerts from merge until delivery is turned on (FR-6); a flip after a session's dispatch delivers
  nothing for that session.
- One full duplicate alert per crash between send and mark (§ 3).
- The window restarts on any analysis engine/jobs/services deploy (§ 2.4).
