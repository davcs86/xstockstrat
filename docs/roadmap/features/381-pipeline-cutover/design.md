# Design: pipeline-cutover (381) — DRAFT, awaiting operator approval

**Status**: draft at the design approval gate. Not approved. Debate rounds 1–2 were inline (not
independent); an independent design-adversary pass precedes approval.

## 1. Approach

One change (operator Q1) that, after the parity sign-off (FR-1), merges to `main-dev` and:
1. turns 369's dispatcher into the alert path (delivery behind a seeded-off switch, FR-3/FR-6);
2. serves the three read RPCs from 369's stored rows (FR-7);
3. deletes the six loops, their keys, their tables and 369's parity job (FR-8, D-9);
4. updates the `/insights` views, the agent tools, `docs/runbooks/mcp-tools.md` and the `strat-lab`
   plugin where it encodes a changed tool (FR-9).

## 2. Merge gate (FR-1, D-1, D-10)

- No code gate. The integration PR carries a checklist; it merges only when `context.md` holds:
  (a) the parity sign-off — `<N>` consecutive closed sessions per staging host with 0 unexplained
  readiness and state mismatches and ≥ `<K>` comparable pairs per host per session; (b) the O-1
  re-measure (FR-2); (c) the D-11 soak result.
- Proposed values (operator decides, D-10): `N = 10`, `K = 200`. During the window,
  `analysis.readiness_materializer.enabled = true` on staging so legacy readiness rows exist for
  every bound pair (config flip, not code).

## 3. Alert delivery (FR-3, FR-4, FR-5, FR-6)

- New key `analysis.pipeline.alert_delivery_enabled` (bool, default `false`, config migration
  `064`, reader `JobGraphSettings.alert_delivery_enabled`, read each dispatch).
- Dispatcher, per pending outbox row, in one transaction per batch:
  - switch off → `suppressed` (today's behaviour), and `DELETE FROM analysis.evaluation_delivery`;
  - switch on → ensure `enabled_since` exists (D-3); row older than `enabled_since` → `suppressed`;
    strategy not `live_enabled` → `suppressed` (D-4); else send via `strategy_alerts.emit_transition`
    (D-2: same notify and ledger payloads as `live_loop.py:839-897` today), then `delivered`.
- Exactly once: the row is claimed `FOR UPDATE SKIP LOCKED`; the send happens after the claim and the
  state flip commits after a successful send. A crash between send and commit can repeat one alert;
  notify dedups on `context.dedup_key = user|strategy|symbol|bar_date|kind` (new context field; notify
  ignores unknown context today — confirm at spec, else accept at-least-once and record it).
- Migration `034`: outbox `state` CHECK gains `'delivered'`; new table
  `analysis.evaluation_delivery(singleton bool PRIMARY KEY DEFAULT true CHECK (singleton), enabled_since timestamptz NOT NULL)`.
- No alert throttle: one outbox row per (pair, bar, kind) already bounds alerts to one per bar.

## 4. Read path (FR-7)

- `EvaluateReadiness`, `GetWatchlistReadiness`: always `_projection_readiness` /
  `_projection_watchlist_readiness`; the legacy branches and `_kick_readiness_refresh` are deleted.
- `ListOpportunities`: new `_projection_opportunities` builds one row per (strategy, symbol) from the
  latest canonical result row of the latest closed session in the user's snapshot, applies
  `opportunity_actions` (snooze/dismiss/mute) and the existing filters/sort/page, then the existing
  live-quote overlay (D-7). `computing` and `compute_failed` are always `false` (kept, comment marks
  them deprecated — no breaking proto change).
- `read_source`: see D-5.

## 5. Retirement (FR-8)

- Code: `app/engine/live_loop.py`, `app/engine/live_loop_telemetry.py`, `app/engine/entry_backfill.py`,
  `app/repositories/{readiness_cache,opportunity_compute_state,strategy_cooldowns}.py`,
  `app/jobs/evaluation_parity.py`, the servicer's compute/kick/materializer/refresh methods
  (`_compute_opportunities`, `_kick_*`, `_replace_and_stamp_compute_state`,
  `run_opportunity_refresh_forever`, `_opportunity_refresh_tick`, `run_readiness_materializer_forever`,
  `_readiness_materializer_tick`, `_materialize_readiness_for_owner`, `_live_only_cycle_days`,
  `_log_live_only_shortfall`), and their boot spawns (`main.py:156, 180, 185, 230, 236`).
- Config migration `064`: delete the 19 keys + `strategy.max_concurrent_entry_backfill` (recon §6),
  seed `pipeline.alert_delivery_enabled`; remove their `SCALAR_BOUNDS_REGISTRY` entries; down
  re-seeds the 20 rows with their original values.
- Analysis migration `034`: drop `opportunities`, `opportunity_compute_state`, `readiness_cache`,
  `strategy_cooldowns`; down recreates them empty (data loss accepted: all derived or unused).
- Telemetry: the `analysis.live_loop.*` and `analysis.opportunity.recompute|read_reissue` instruments
  go; `docs/patterns/observability.md` and the OTel produced-signal guard updated.

## 6. UI and agent (FR-9)

- UI: remove the cold-read "computing" and "compute failed" states from `useOpportunities` /
  `opportunities/page.tsx`; show "as of <session>" from the rows' `valid_until`/session; readiness
  PENDING/UNKNOWN per 369 in `WatchlistReadiness.tsx` and `lib/readinessRollup.ts`. E2E fixtures per
  C-12/C-13.
- Agent: `list_opportunities` (`app/tools.py:1955`) drops the "computing" retry hint and reports the
  session date; `docs/runbooks/mcp-tools.md` parity. `strat-lab` encodes `set_strategy_live`
  (unchanged semantics under D-4) and mentions readiness/opportunities in `skills/backtest/SKILL.md:128-139`;
  update those lines in the same PR.

## 7. Business rules (C-16) — grouped CHANGE/RETIRE rows (recon §8)

Each group needs operator sign-off; per-scenario rows are written at `/sdd-spec`.

| Suite (feature) | Proposed verdict |
|---|---|
| `opportunity-live-only-rotation` (366, 12) | RETIRE all |
| `fix-a-filtered-listopportunities` (365, 3) | RETIRE all |
| `watchlist-readiness-precompute` + materializer rows (180, 7) | RETIRE all |
| `opportunity-compute-robustness` (185, 14; 308) | RETIRE compute/drain rows; CHANGE cold-read rows → "no computing state" |
| `readiness-caching-poll-discipline` (177/180/181/289/308) | CHANGE → pure projection read; PENDING/UNKNOWN per 369 |
| `durable-loop-scheduler` (158, 7) | RETIRE the 2 opportunity-refresh rows; PRESERVE 5 helper rows |
| `opportunities-latency-fix` (191) | RETIRE drain/`BatchGetBars` rows |
| `opportunities-pagination-drain` (187, 10) | PRESERVE pagination; CHANGE drain rows |
| `opportunities-server-side-filters` (190, 17) | PRESERVE where the field has a projection source (D-7); CHANGE the rest |
| `opportunity-composite-score` (199, 15), `symbol-opportunity-ranking` (200, 12) | per D-6 |
| `block-fundamentals-strategy-on-etf` `@AC-6` (215) | per D-8 |
| `watchlist-readiness-list-ux`, `platform.feature` (181) | CHANGE PENDING/UNKNOWN rows |
| `fix-analysis-per-symbol-isolation` (308) | RETIRE fan-out rows (isolation is per symbol job in 369) |

## 8. Operator decisions needed at this gate

- **D-5 — what `read_source=legacy` means after retirement** (operator asked to raise it):
  A) retire `analysis.projection.read_source` and the legacy branches; reads come from the projection
  from merge (reads cannot alert; the "off by default" safety stays on the delivery switch) —
  *recommended*; B) keep the key, `legacy` serves the projection anyway (misleading config);
  C) keep legacy compute-on-read for `EvaluateReadiness` only (R-3, re-opens program root cause 5).
- **D-6 — signal axis (`composite_score`, `symbol_score`, `signal_confidence`; 199/200)**:
  A) drop the signal axis at cutover (readiness-only composite) and restore it in program feature 6
  with stored signals — *recommended*; B) join active signals at read time (ingest `QuerySignals` per
  read — a read-time fan-out); C) store the signal axis in 369's result rows now (scope growth in 369's
  writer).
- **D-7 — fields without a projection source**: live-quote overlay (`live_price`, `change_pct`)
  A) keep as a read-time quote overlay with its existing timeout and memo — *recommended*; B) drop.
  `target_price`, `stop_price`, `sparkline`, `provenance`, `source`: A) derive `source`/`provenance`
  from the snapshot universe (held/watchlist/signal) and leave the others unset (CHANGE) —
  *recommended*; B) block until stored.
- **D-8 — fundamentals-unavailable alert (215 `@AC-6`)**: A) add outbox kind
  `fundamentals_unavailable`, written once when a live-enabled strategy's `entry_denied` turns to
  `fundamentals_unavailable` for a symbol, delivered like a transition — *recommended*; B) drop the
  alert (CHANGE `@AC-6`).
- **D-10 — merge-gate numbers**: `N = 10` sessions, `K = 200` comparable pairs per host per session,
  materializer on during the window — accept / change.
- **Blend universe (369 N1)**: 369 does not restrict the blend strategy to the fundamentals universe;
  A) PRESERVE the restriction by filtering at dispatch and read — *recommended*; B) drop it (CHANGE
  `fundamentals-blend-universe.feature` AC-2 and 186 AC-1/AC-2) ahead of program feature 6.
- **merge-order rows**: 325 before 381; 337 before 381 (or 337 drops its live-loop edits); 333 rescoped.

## 9. Constitution touched

C-05 (key removal/seed), C-10(b) (field parity across the three RPCs), C-11 (assumptions listed),
C-14 (UI + Agent), C-15 (12 scenarios), C-16 (§7 sign-offs), F-08 (staging scope per step).

## 10. Open risks

- No rollback after merge (operator Q1): only forward fixes. Mitigated by the gate and D-11.
- No alerts between merge and the operator turning delivery on (FR-6), intended.
- The comparable subset depends on legacy rows existing (R-f); D-10 makes the floor explicit.
- At-least-once alert delivery on a crash between send and commit unless notify dedups (§3).
