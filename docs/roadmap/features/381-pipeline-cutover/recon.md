# Recon: pipeline-cutover (381)

**Tree**: `feature/pipeline-cutover` = `origin/main-dev@c5ebf026` + 381 docs commits.
**Method**: grep/read in this worktree. The independent `codebase-discovery` and `scenario-recon`
subagents could not be spawned from this run (fork); every claim below has a `path:symbol` or a
command that re-derives it. Paths are under `services/xstockstrat-analysis/` unless stated.

## 1. What runs today (boot tasks, `app/main.py`)

| Task | Spawn site | Fate in 381 |
|---|---|---|
| `boot-recompute` | `main.py:156` (`_boot_recompute`) | retire (opportunity compute) |
| `live-loop` | `main.py:180` (`live_loop.run_forever`) | retire |
| entry-time backfill | `main.py:185` (`entry_backfill.run_once`, feature 116) | retire (feeds only the live loop's cooldowns) |
| `fundsignal-loop` | `main.py:209` | keep (program feature 6) |
| `pnl-pattern-consumer` | `main.py:226` | keep |
| `opportunity-refresh` | `main.py:230` (`run_opportunity_refresh_forever`) | retire |
| `readiness-materializer` | `main.py:236` (`run_readiness_materializer_forever`) | retire |
| `template-intent-sweep` | `main.py:240` | keep |
| `pipeline-claim` / `-maintenance` / `-heartbeat` | `main.py:273-275` | keep |

## 2. Read paths today

- `EvaluateReadiness` (`app/handlers/servicer.py:4111`): `projection` → `_projection_readiness`
  (`:4425`, pure read of 369 rows); `legacy` → `readiness_cache` FAST hit, else SLOW compute via
  `compute_readiness_row` (`app/services/readiness.py`) with bars, fundamentals and sector reads.
- `GetWatchlistReadiness` (`:4281`): `projection` → `_projection_watchlist_readiness` (`:4448`);
  `legacy` → cache plus `_kick_readiness_refresh` (`:4507`).
- `ListOpportunities` (`:4902`): reads the materialized `analysis.opportunities` queue
  (`_read_opportunity_queue`, `:5001`) and kicks `_kick_opportunity_recompute` (`:5237`) /
  `_kick_opportunity_retry` (`:5269`) for cold, stale or retry states; live-quote overlay
  `_enrich_opportunities_live` (`:5094`, `BatchGetLatestPrice`). It never reads `read_source`.
- **Consequence for Q3:** after retirement `legacy` has no working source for any of the three RPCs.

## 3. Alert path today (to be replaced)

- `LiveEvaluationLoop._emit_alert` / `_emit_ledger` (`app/engine/live_loop.py:839-897`): notify
  `EmitAlert` (severity WARNING, category `strategy`, title `Strategy {id} {trigger} on {symbol}`,
  body with `display_name`, tag `strategy_id:{id}`, context `{strategy_id, symbol, trigger_type,
  conviction}`, `target_user_id`) and ledger `analysis.strategy.triggered` (stream
  `strategy:{id}`). Throttle `engine.alert_throttle_seconds`.
- `_emit_fundamentals_unavailable_alert` (`live_loop.py`, feature 215): a WARNING alert once while a
  fundamentals-gated live strategy stays unavailable on a symbol. 369 records only
  `entry_denied='fundamentals_unavailable'` on the result row; it has no outbox kind for it.
- Cooldown state `analysis.strategy_cooldowns` is read and written only by the live loop
  (`live_loop.py:331-333, 903-918`), `entry_backfill` and 369's parity job
  (`app/jobs/evaluation_parity.py:82`). 369 carries its own `entry_at` / `last_exit_at` on each
  result row (migration `033`).

## 4. 369 seams 381 builds on

- Outbox `analysis.strategy_eval_outbox` (migration `033`): state `CHECK (state IN
  ('pending','suppressed'))`, `drained_at`, PK `(user_id, strategy_id, symbol, bar_date, kind)`,
  kinds `entry|exit`.
- Dispatcher `evaluation.dispatch` (`app/jobs/evaluation.py:96`, `UPDATE … SET state =
  'suppressed'`), outbox retention (`:136`, `OUTBOX_KEEP_DAYS`).
- Parity job `app/jobs/evaluation_parity.py`: compares with `analysis.readiness_cache` and
  `analysis.strategy_cooldowns`; it has no baseline once those are retired.
- `live_enabled`: `analysis.strategies.live_enabled` (migration `002`). 369 evaluates every
  `active` strategy, not only `live_enabled`.
- Blend restriction (369 recon N1): 369's evaluation jobs do not apply it; only the parity job knows
  `blend_id` (`evaluation_parity.py:130-246`).

## 5. Proto surface (`packages/proto/analysis/v1/analysis.proto`)

- `ListOpportunitiesResponse`: `opportunities=1`, `page=2`, `computing=3`, `compute_failed=4`,
  `available_sources=5`.
- `Opportunity` fields 1–25: the projection lacks direct sources for `live_price`/`change_pct`
  (13–14, read-time quote overlay), `target_price`/`stop_price` (15–16), `sparkline` (17),
  `signal_confidence` (19), `composite_score` (21) and `symbol_score` (22) (signal axis, 199/200),
  `provenance` (11) and `source` (8) (universe provenance: held / watchlist / signal).

## 6. Config keys

The product spec's 19 retired keys are confirmed by readers (§ Config Key Changes). Additional
findings:
- `analysis.strategy.max_concurrent_entry_backfill` (feature 116) is read only by
  `app/engine/entry_backfill.py`, so it retires with it (missing from the spec's list).
- `analysis.engine.fundamentals_blend_strategy_id` / `fundamentals_blend_enabled` are also read by
  `app/engine/fundsignal_loop.py`, so they stay (program feature 6 retires them).
- Projection-read keys kept: `opportunity.valid_window_hours`, `signal_rank_weight`,
  `snooze_default_hours`, `live_enrich_ttl_seconds`, `live_enrich_timeout_ms`, `read_db_budget_ms`,
  `scoring.*` (subject to D-6 / D-7).

## 7. Tables

Owned only by retired code: `analysis.opportunities` (queue), `analysis.opportunity_compute_state`
(incl. 366's `live_only_cursor`), `analysis.readiness_cache`, `analysis.strategy_cooldowns`.
Kept: `analysis.opportunity_actions` (user snooze/dismiss, keyed `user|symbol|strategy`, reusable
by the projection), `analysis.job_schedule` rows for `opportunity_refresh` (row left; pruning is a
design detail).

## 7b. Measured parity (added rev 2, 2026-11-30)

`evaluation parity report` log lines for session 2026-11-27 (Loki, `service_name="analysis"`):
digitalocean `readiness.compared=0`, not comparable window 176 / inputs 4, transitions aligned 729,
match 728, mismatch 1; homelab `readiness.compared=1`, window 395 / inputs 9, transitions aligned 675,
match 674, mismatch 1. Both mismatches: WST `dip_buyer_vol_stop`, live `neither`, new `entry`.
`analysis_evaluation_parity_total` had not incremented in Prometheus at query time.

## 8. Existing business rules (C-16) — promoted scenarios touched

**Superseded in rev 2** by the behaviour inventory in design.md § 8 (the feature-tag counts below
missed rows; kept for the record).

Counts of promoted scenarios tagged with each feature (`grep -rhcE "@feature-<n>\b"
services/*/acceptance/*.feature docs/sdd/business-rules/platform.feature`):

| Feature | Scenarios | Suites | Verdict (proposed) |
|---|---|---|---|
| 048, 069, 116, 131 | 0 | — | nothing promoted; no CHANGE row |
| 158 | 7 | `durable-loop-scheduler` | RETIRE the two opportunity-refresh scenarios (AC on the refresh loop); PRESERVE the helper scenarios (fundsignal still uses it) |
| 177 | 7 | `readiness-caching-poll-discipline` | CHANGE → pure projection read |
| 180 | 7 | `readiness-caching-poll-discipline`, `watchlist-readiness-precompute` | RETIRE (materializer) |
| 181 | 9 | `platform`, `readiness-caching-poll-discipline`, `watchlist-readiness-list-ux` | CHANGE (PENDING/UNKNOWN mapping) |
| 185 | 14 | `opportunity-compute-robustness` | CHANGE (no cold/computing state) / RETIRE (compute robustness) |
| 187 | 10 | `opportunities-pagination-drain` | PRESERVE pagination; CHANGE drain scenarios |
| 190 | 17 | `opportunities-server-side-filters` | PRESERVE if every filtered field survives (C-10(b)); else CHANGE |
| 191 | 13 | `opportunities-latency-fix`, `fix-marketdata-dead-symbol-ingest` | RETIRE drain/`BatchGetBars`; PRESERVE marketdata ones |
| 199 | 15 | `opportunity-composite-score` | CHANGE (signal axis, D-6) |
| 200 | 12 | `symbol-opportunity-ranking` | CHANGE (signal axis, D-6) |
| 215 | 17 | `block-fundamentals-strategy-on-etf` | CHANGE `@AC-6` (live alert path, D-8); PRESERVE backtest ones |
| 289 | 38 | 8 suites | per-scenario: most PRESERVE (backtest/templates), opportunity/readiness ones CHANGE |
| 308 | 7 | `fix-analysis-per-symbol-isolation`, `opportunity-compute-robustness`, `readiness-caching-poll-discipline` | RETIRE fan-out isolation; isolation is guaranteed per symbol job (369) |
| 365 | 3 | `fix-a-filtered-listopportunities` | RETIRE (no read kick) |
| 366 | 12 | `opportunity-live-only-rotation` | RETIRE (rotation) |

About 190 promoted scenarios across ~15 suites are touched. Each RETIRE/CHANGE needs an
operator-signed row at the design gate (grouped per suite in design.md § 9).

## 9. Overlaps (in-flight features)

- 325 `fix-ui-gating-gaps` (implementation-ready): changes `ListOpportunities` handling in the UI and
  reads `opportunity.max_universe_size`.
- 337 `metrics-host-provider-label` (in-progress): edits `live_loop_telemetry.py` and
  `analysis.live_loop.cycle.duration`.
- 333 `otel-env-provider-scoped-alerts` (spec-ready): Grafana alerts on live-loop metrics.
- 330 `fix-live-enrich-ttl-seed` (in-progress): a kept key; no conflict beyond `ListOpportunities`.

## 10. Risks found

- R-a: legacy has no source after retirement (§2) → design gate.
- R-b: 369's parity job depends on two tables 381 drops (§4) → must be retired with them, after the
  sign-off is recorded.
- R-c: 369 alerts on every `active` strategy unless filtered by `live_enabled` (§4) → FR-4.
- R-d: no projection source for the signal axis, provenance and price targets (§5) → D-6.
- R-e: the 215 fundamentals-unavailable alert has no outbox kind (§3) → D-8.
- R-f: the staging live loop is not a valid baseline (context.md finding); the parity baseline is
  the legacy readiness/opportunity rows, whose comparable subset depends on interactive reads
  because `readiness_materializer.enabled` is seeded `false`.
