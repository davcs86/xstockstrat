# Design: pipeline-cutover (381) — DRAFT rev 2, awaiting operator approval

**Status**: draft at the design approval gate (round 2). Rev 1 was reviewed by an independent
design-adversary (NEEDS WORK, approve-with-changes, no Floor breach). Rev 2 applies every objection
(debate.md round 3). Debate rounds were run inline; a second independent adversary pass precedes
approval. Paths are under `services/xstockstrat-analysis/` unless stated.

## 1. Approach

One change (operator Q1) that merges only after the parity sign-off (FR-1) and then:
1. turns 369's dispatcher into the alert path, behind a seeded-off switch, delivering only where the
   live loop delivered (FR-3–FR-6);
2. serves `EvaluateReadiness`, `GetWatchlistReadiness`, `ListOpportunities` and
   `GetStrategyAnalytics` from 369's stored rows (FR-7);
3. deletes the six loops, their keys and tables, and 369's parity job, after moving `live_coverage`
   to a shared module (FR-8, D-9);
4. updates every UI and agent surface and the `strat-lab` plugin (FR-9).

A **precursor comparator** (§ 2.2) must be on staging before the parity window can start; it is
not part of 381's merge (decision P below).

## 2. Merge gate (FR-1)

### 2.1 Measured today (session 2026-11-27, `evaluation parity report` log lines, 2026-11-30)

| Host | readiness.compared | readiness.not_comparable (window / inputs) | transitions aligned / match / mismatch |
|---|---|---|---|
| digitalocean | 0 | 176 / 4 | 729 / 728 / 1 |
| homelab | 1 | 395 / 9 | 675 / 674 / 1 |

- Readiness parity as built compares almost nothing. Cause (confirmed in code): a legacy row is
  comparable only if computed after the bar row and before New York midnight with a matching
  `bar_epoch` (`app/jobs/evaluation_parity.py:72-74`); the parity job is enqueued at close
  (~17–18 NY, `app/engine/evaluation_ensure.py:346-350`); the readiness materializer is seeded off
  (`readiness_materializer.enabled = false`), and even when on it runs at `refresh_hour_utc = 0`
  (19:00 EST), after parity, and covers only watchlist-bound pairs. Interactive reads are the only
  legacy rows today.
- Candidate pairs per session (compared + not comparable): ~180 (digitalocean), ~405 (homelab).
- The transitions aspect compares state from `analysis.strategy_cooldowns` (`:157-179`), written only
  by the broken live loop — not a criterion (FR-1). The single mismatch on both hosts (WST,
  `dip_buyer_vol_stop`, live `neither` / new `entry`) is consistent with that defect.
- Opportunity parity does not exist (`_CANNOT_PROVE`, `:36-40`).

### 2.2 Comparator (precursor, must be on staging before the window)

- **Opportunity aspect**: a sibling job `evaluation.legacy_parity` compares, per user and session,
  the projection's opportunity rows (built by the same function 381's `ListOpportunities` will use,
  shipped first in the precursor) with `analysis.opportunities` rows whose `computed_at` is after the
  session's bar rows and before the next session's bars: equal `action`, `conviction` within 1e-9,
  same `(strategy, symbol)` set; mismatches listed like 369's (≤ 100 WARN lines).
- **Readiness aspect**: the same job compares readiness with the same comparability rule but a wider
  window (legacy row computed between the bar row and the next session's bar row, same `bar_epoch`).
- **Timing**: the job is enqueued the next morning, 07:00 New York (after the 00 UTC materializer and
  the opportunity refresh), not at close. On staging, `readiness_materializer.enabled = true` for the
  window (config flip, not code). **Verify on one session first**: the report's
  `readiness.compared` must approach the candidate count; if not, stop and re-plan.
- Reports go to the existing `analysis.evaluation_parity` table as a new aspect column set, plus
  `analysis.evaluation.parity{aspect="opportunity"}` and `{aspect="readiness"}` counters.

### 2.3 Thresholds

- `N = 10` consecutive closed sessions per host (proposed).
- `K_aspect` = 80 % of the median `compared` over the first 3 sessions after the comparator ships,
  per host and aspect, recorded in `context.md`. Upper bounds from today: readiness ≤ ~180 / ~405.
  Opportunity: unknown until the comparator runs (one user's queue size per session).
- 0 unexplained mismatches; explained causes are only the 369 named causes (window, warm-up prefix,
  point-in-time inputs, deny-flag fold) plus D-6/D-7 differences the operator signs.

## 3. Alert delivery (FR-3–FR-6)

- **Switch** `analysis.pipeline.alert_delivery_enabled` (bool, default `false`, config `064`, reader
  `JobGraphSettings.alert_delivery_enabled`).
- **Switch observation (objection 6)**: the evaluation ensure tick (every few seconds,
  `app/engine/evaluation_ensure.py`) reads the switch and maintains
  `analysis.evaluation_delivery(singleton, enabled_since)`: insert on first true (no conflict
  update), delete on false. A flip is stamped when it happens, not at the next dispatch; an
  off→on→off flip between dispatches leaves no row.
- **State machine (objection 5)**: outbox `state ∈ {pending, sending, delivered, suppressed}`.
  1. claim — short `job.db()` transaction: `UPDATE … SET state='sending', claimed_at=now() WHERE
     state='pending' … FOR UPDATE SKIP LOCKED LIMIT 1000 RETURNING …`; commit;
  2. decide — outside any transaction: switch off, or row `created_at < enabled_since`, or bar not
     the latest closed session, or result row `state_source='replayed'`, or strategy not
     `live_enabled`, or `live_coverage(...) != 'covered'` → mark `suppressed`;
  3. send — outside any transaction, via `app/engine/strategy_alerts.py` (D-2: the payloads of
     `live_loop.py:839-897` today), ledger `AppendEvent` with
     `idempotency_key = "strategy_triggered:" + user|strategy|symbol|bar_date|kind`
     (ledger fails.md entry at `docs/roadmap/ledger/fails.md:2117-2123`);
  4. mark `delivered` in a short transaction.
  A `sending` row older than 10 minutes is re-sent by the next dispatch: the ledger event is
  idempotent; notify dedups only in memory for 300 s (`services/xstockstrat-notify/src/fanout.ts:82-92`),
  so a crash between send and mark can repeat **one** notify alert (accepted, documented).
- **Coverage (objection 3)**: `live_coverage` moves from `app/jobs/evaluation_parity.py:130-149` to
  `app/engine/live_coverage.py` (C-18); the dispatcher drains each owner's watchlists once per batch
  (portfolio `ListWatchlists`, owner metadata) and passes `held` / `in_snapshot` from
  `analysis.data_stage_universe`. `undecidable` → `suppressed`.
- **Storm (objection 7)**: constants `DELIVER_LATEST_SESSION_ONLY = True`, `SENDING_STALE_S = 600`
  (constants, not keys). Late rows for an older bar are suppressed.
- **D-8 mechanics (objection 13)**: if D-8 A is chosen, 369's outbox writer
  (`app/jobs/evaluation_symbol.py:120-122`, `NOT EXISTS` on `(user, strategy, symbol, bar_date)`
  regardless of kind) and the `kind` CHECK (`migrations/033_strategy_eval_projection.up.sql:40`)
  change in 381.

## 4. Read path (FR-7)

- `EvaluateReadiness` / `GetWatchlistReadiness`: projection only (D-5). Today a pair with no row is
  served as an empty `SymbolReadiness` stamped `now` (`app/handlers/servicer.py:4441-4442`) — reads
  as "0/0, fresh"; D-5 A replaces it with an explicit not-evaluated marker (additive proto field).
- `ListOpportunities`: `_projection_opportunities` (shipped in the precursor for the comparator)
  builds one row per (strategy, symbol) from the latest canonical result row of the latest closed
  session in the user's snapshot, applies `opportunity_actions`, filters, sort and page. `provenance`
  = `["position"]` when `held`, else omitted (objection 4: the snapshot has only
  `session_date, user_id, symbol, held`, `migrations/032_symbol_data_stage.up.sql:16-18`).
  `computing` / `compute_failed` always false. New additive field
  `string session_date = 26` on `Opportunity` (C-09; AC-11/AC-12).
- `GetStrategyAnalytics` (objection 8): `queue_share` and `taken_count` come from the projection
  rows and `opportunity_actions` instead of `app/repositories/opportunities.py`
  (`servicer.py:6958-6967`), so the catch-all no longer hides a silent 0.
- Live-quote overlay: D-7. AC-9 forbids bars and indicators calls only.

## 5. Retirement (FR-8)

- Code: `app/engine/live_loop.py`, `app/engine/live_loop_telemetry.py`, `app/engine/entry_backfill.py`,
  `app/repositories/{readiness_cache,opportunity_compute_state,strategy_cooldowns,opportunities}.py`
  (objection 8), `app/jobs/evaluation_parity.py` and the precursor's `evaluation.legacy_parity`
  (after the sign-off; `live_coverage` survives in its new module — objection 17), the servicer's
  compute/kick/materializer/refresh methods and their boot spawns (`main.py:156, 180, 185, 230, 236`).
- Keys: the 19 + `strategy.max_concurrent_entry_backfill`; under D-6 A also
  `opportunity.signal_rank_weight`, `scoring.signal_decay_half_life_hours` (seeded, bounds entry),
  `scoring.composite_weight_signal`; `opportunity.valid_window_hours`,
  `scoring.composite_shrinkage_k`, `composite_weight_readiness`, `symbol_score_decay`,
  `strategy_weight_floor` stay only if the projection builder reads them (D-6). The final set is
  checked with `node scripts/check-config-wiring.mjs --final` on the branch.
- Config `064`: delete the retired rows, seed the switch; remove `SCALAR_BOUNDS_REGISTRY` entries;
  down re-seeds **code defaults**, not operator-set values (stated in the migration header).
- Analysis `034`: outbox CHECK gains `sending`, `delivered`, column `claimed_at`; new
  `evaluation_delivery`; drop `opportunities`, `opportunity_compute_state`, `readiness_cache`,
  `strategy_cooldowns`. Down: convert `sending`/`delivered` rows to `suppressed` before restoring the
  CHECK; recreate the dropped tables with their **cumulative** DDL (incl. 030's `live_only_cursor`).
  Proven by a `real_pg` up → down → up test.
- Retention (`app/jobs/evaluation.py:133-138`) prunes `delivered` rows like `suppressed`.

## 6. Rollout (objection 15)

- Parity window on both staging hosts with the precursor deployed and `main-dev` deploying normally.
- After the window closes: soak the 381 build on **homelab only**, with `main-dev` deploys paused there,
  for ≥ 1 session with delivery off; rehearse `034`-down + `064`-down + redeploy of `main-dev` on
  homelab before merge. Digitalocean keeps following `main-dev`.
- Merge only with § 2 sign-off, O-1 (FR-2) and the soak result in `context.md`.

## 7. Surfaces (FR-9, C-14)

- UI: `/insights/opportunities` (`useOpportunities`, page), `WatchlistReadiness.tsx`,
  `lib/readinessRollup.ts`, `/trader/positions/[symbol]` (SignalReadiness, `useOpportunities(…, symbol)`),
  `src/components/copilot/CopilotRail.tsx:37`, the analytics Edge / queue-share header; e2e fixtures
  per C-12/C-13.
- Agent: `list_opportunities` (`app/tools.py:1955`) and readiness-backed tools; `docs/runbooks/mcp-tools.md`.
- `strat-lab` (`plugins/strat-lab/skills/backtest/SKILL.md:54, 128-139, 165-166, 186`): live alerts now
  fire once per closed daily bar (not on the forming bar), only for covered pairs of live-enabled
  strategies (fails.md:308-309 same-PR rule).

## 8. Business rules (C-16) — behaviour inventory (grouped for sign-off)

Method: behaviour grep over every durable suite (`live loop|live evaluation|live-enabled|alert|
opportunit|readiness|materializ|refresh|rotation|computing|cooldown|queue_share`), then curated; the
per-scenario rows are written at `/sdd-spec`.

| Group | Suites (scenarios in scope) | Proposed verdict |
|---|---|---|
| G1 rotation, kicks, compute | `opportunity-live-only-rotation` (12), `fix-a-filtered-listopportunities` (2), `opportunity-compute-robustness` analysis/ui/agent (19+3+2), `opportunities-latency-fix` (5), `analysis-concurrency-offload` (compute rows) | RETIRE |
| G2 materializer | `watchlist-readiness-precompute` (5), `readiness-materializer-config-keys` config (7), `opportunity-config-operability` config (6), `platform.feature:187` | RETIRE (keys deleted) |
| G3 readiness reads | `readiness-caching-poll-discipline` analysis/ui (12+1), `watchlist-readiness-list-ux` (6), `platform.feature:157`, `fix-python-config-stored-zero.feature:40` | CHANGE → projection read, PENDING/UNKNOWN per 369, not-evaluated marker (D-5) |
| G4 opportunity reads | `opportunities-server-side-filters` analysis/ui (14+2), `opportunities-pagination-drain` ui/agent/analysis, `watchlist-opportunity-signal-cues` ui (14), `opportunity-live-market-enrichment` ui/agent | PRESERVE where a projection source exists; CHANGE source/provenance filters (objection 4) and per D-6/D-7 |
| G5 scores | `opportunity-composite-score` analysis/ui/agent (10+1+1), `fix-opportunity-composite-score` ui (3), `symbol-opportunity-ranking` analysis/ui (7+1) | per D-6 |
| G6 live alerts | `block-fundamentals-strategy-on-etf.feature` `@AC-6`, `private-by-default-templates.feature:23,29`, `fix-push-untargeted-broadcast.feature:7,13` (analysis + notify), `fix-analysis-held-position-drains.feature:50`, `fix-analysis-owner-scope.feature:43`, `fix-analysis-evidence-dry.feature:19`, `fix-sector-override-reset.feature:13,45`, `fundamentals-blend-universe.feature:41` | CHANGE → dispatcher path, same coverage (FR-4); 215 per D-8; blend per decision |
| G7 isolation | `fix-analysis-per-symbol-isolation` (4) | RETIRE fan-out rows (369 isolates per symbol job) |
| G8 scheduler | `durable-loop-scheduler` (2 opportunity-refresh rows of 7) | RETIRE those 2; PRESERVE 5 |
| G9 telemetry | `signal-map-instrumentation.feature:5,38` (live-loop instruments) | CHANGE (instruments removed) |
| G10 pipeline suites | `symbol-data-stage.feature:245`, `strategy-eval-projection.feature:79,109,420` (shadow-only / suppressed / parity rows) | CHANGE (delivery, parity retired) |
| G11 cadence | new explicit row: live evaluation was every 60 s on the forming bar; now once per closed daily bar (program D-2) | CHANGE |

## 9. Operator decisions at this gate (each individually; adversary's view in brackets)

- **P — comparator delivery**: A) a precursor feature (own story → PR) ships `evaluation.legacy_parity`
  and `_projection_opportunities` to staging before the window; 381 depends on it — *recommended*;
  B) ship it as an early PR of 381 (contradicts "nothing of 381 merges before sign-off").
- **D-5 — read source after retirement**: A) retire `analysis.projection.read_source`; projection only,
  with a not-evaluated marker replacing the fabricated "0/0 fresh" (additive proto, G3 CHANGE) —
  *recommended* [adversary agrees]; B) keep the key, ignored; C) keep legacy compute-on-read for
  `EvaluateReadiness`.
- **D-6 — signal axis** (`composite_score`, `symbol_score`, `signal_confidence`): A) drop at cutover,
  restore in program feature 6; retire the signal-only keys (§ 5) — *recommended* [adversary agrees,
  noted the orphaned keys]; B) read-time ingest join; C) store in 369's rows.
- **D-7 — fields without a stored source**: live-quote overlay A) keep (`BatchGetLatestPrice`, existing
  timeout/memo; AC-9 forbids only bars/indicators) — *recommended* [adversary agrees, flagged the old
  AC-9 wording]; B) drop. `provenance` = `["position"]` when held, else omitted; `target_price`,
  `stop_price`, `sparkline` unset (G4 CHANGE).
- **D-8 — 215 fundamentals-unavailable alert**: A) new outbox kind, writer + CHECK changed in 381
  (§ 3) — *recommended* [adversary agrees, required the mechanics]; B) drop the alert (CHANGE `@AC-6`).
- **Blend** — alerts: A) suppress at dispatch via `live_coverage` (blend → `not_covered`, as the live
  loop did) — *recommended*; reads: A) drop the read-side blend filter (needs an ingest call) and
  CHANGE `fundamentals-blend-universe.feature:41` — *recommended* [adversary: alerts yes, read side
  drop]; B) keep a read-side filter with an ingest call per read.
- **D-10 — numbers**: `N = 10`; `K_aspect` measured per § 2.3 — accept / change.
- **Merge order**: 382 before 381 (recorded); 325 before 381 (recommended); 337 before 381 or 337
  drops its live-loop edits (recommended: before); 333 rescoped to drop live-loop alerts.
- **C-16**: groups G1–G11 (§ 8) — sign per group.

## 10. Constitution touched

C-05, C-09 (additive proto), C-10(b) (field parity across the four read RPCs), C-11, C-14, C-15, C-16,
C-18 (shared `live_coverage`), F-08.

## 11. Open risks

- No rollback after merge; forward fixes only (operator Q1).
- No alerts from merge until the operator turns delivery on (FR-6).
- One duplicate notify alert possible on a crash between send and mark (§ 3).
- The comparator timing must be verified on one session before the window counts (§ 2.2).
