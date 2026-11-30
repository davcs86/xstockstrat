# Product Spec: pipeline-cutover

**Created**: 2026-11-30
**Program**: feature 4 of 9, `docs/roadmap/program-job-graph-analysis-pipeline.md`. Prerequisites
367 (`pipeline-job-graph`, launched), 368 (`symbol-data-stage`, launched) and 369
(`strategy-eval-projection`, code-completed on `main-dev`, running in shadow on staging).

---

## Problem Statement

The operator (the only user today) gets strategy alerts and the readiness and opportunity views from
six bespoke loops: the live loop, the opportunity daily refresh and its read kicks, the readiness
materializer and its cache, and the per-cycle caps. They carry the structural causes the program
traced (tick-sized work units, in-memory progress, read paths that trigger compute), and the staging
investigation of 2026-11-30 found the live loop fetches bars for every pair but computes almost no
components and has raised no alert in 90 days. Feature 369 built the replacement in shadow; nothing
consumes it yet.

## User Story

As the operator, I want my strategy alerts and the readiness and opportunity views to be served by
the job-graph evaluation pipeline, with the old loops removed in the same change, merged only after
the shadow parity run on staging agrees with the legacy readiness and opportunity rows, so that one
durable per-item pipeline replaces six bespoke loops.

## Functional Requirements

FR-1. **The merge is the gate.** Nothing of this feature merges to `main-dev` before the parity
sign-off is recorded in this feature's `context.md` (operator decision 2026-11-30: switch and retire
together, no fallback after merge). The sign-off has two aspects, both on staging (homelab and
digitalocean), over `<N>` consecutive closed sessions per host, each with 0 unexplained mismatches
and at least `K_aspect` compared pairs per host per session (operator decision 2026-11-30, design
gate round 1):
- **readiness parity** — 369's projection readiness verdict against the legacy readiness row for
  the same pair and bar;
- **opportunity parity** — 369's projection opportunity row (action and conviction) against the
  legacy opportunity row for the same user, strategy, symbol and session.
Per-pair entry/exit **state is not a criterion**: its only legacy source is
`analysis.strategy_cooldowns`, written by the live loop, which is not a valid baseline (finding,
context.md). Transition parity against the live loop is not a criterion either. `<N>` and
`K_aspect` are taken from measured values at the design gate (design.md § 2).

FR-2. **O-1 re-measure before the merge.** The O-1 sandbox measurement (p50 and p95 of
`indicators.sandbox.duration` and `indicators.sandbox.queue_wait` per staging host, at least 50
formula runs per host) is re-taken over a window that starts after feature 380 is deployed on
staging, and is recorded in `context.md` before the merge. It replaces the "before 369's production
promotion" wording recorded by 369 and 380.

FR-3. **The dispatcher delivers alerts when delivery is on.** With the delivery switch on, the 369
dispatcher sends each pending outbox transition as a strategy alert to notify and as one
`analysis.strategy.triggered` ledger event, exactly once per outbox row, and marks the row
`delivered`. With the switch off, it marks rows `suppressed` as today.

FR-4. **Alerts go only where the live loop alerted.** A transition is delivered only when its
strategy has `live_enabled = true` at dispatch time **and** the pair is one the live loop covered:
the strategy's `signal_params.symbols` allowlist, its deny list, `signal_eligible`, watchlist
membership, held positions and the blend rule, as encoded today by 369's `live_coverage`
(`app/jobs/evaluation_parity.py:130-149`). Any other transition is marked `suppressed`.
`SetStrategyLive` keeps its meaning. One CHANGE remains by design: evaluation and alerts happen once
per closed daily bar instead of on the forming bar every 60 s (program D-2).

FR-5. **No alert storm.** Only outbox rows that were not seeded by replay (`state_source` other than
`replayed`) and whose bar is the latest closed session at dispatch time are delivered; rows for
older bars and rows created before delivery was turned on are marked `suppressed`.

FR-6. **Defaults after merge: no alerts until the operator flips delivery on.** The delivery switch
seeds `false` (operator decision 2026-11-30). Because the live loop is removed in the same change,
**no strategy alert of any kind is sent between the merge and the moment the operator turns delivery
on**. This consequence is intended.

FR-7. **Reads come from the projection.** `EvaluateReadiness` and `GetWatchlistReadiness` answer from
369's stored rows (the projection path that already exists behind `analysis.projection.read_source`),
and `ListOpportunities` answers from stored rows: no recompute, no read kick, no materializer, no
bars or indicators call (a read-time live-quote overlay is a design decision, D-7).
`GetStrategyAnalytics` stops reading `queue_share` and `taken_count` from the retired
`analysis.opportunities` queue and derives them from the projection (design § 4). What these RPCs serve while
`analysis.projection.read_source` is `legacy` after the legacy compute is removed is decided at the
design gate (operator instruction 2026-11-30; see Open Questions).

FR-8. **Retire the old loops in the same change.** The live loop; the opportunity daily refresh,
read kicks and compute state; 366's rotation cursor, cycle keys and read branches; 365's
filtered-read kick branch; the readiness materializer and its cache; the per-cycle and per-compute
caps; and 308's isolated fan-out sites are removed from the analysis service, and the 19 config keys
in § Config Key Changes are removed by a config migration (C-05).

FR-9. **The UI and the agent follow the new semantics.** The `/insights` opportunities and watchlist
readiness views, the `/trader/positions/[symbol]` readiness and opportunity panel, the Copilot rail
(`src/components/copilot/CopilotRail.tsx`), the strategy analytics header (Edge / queue share) and the
agent tools backed by `ListOpportunities` and the readiness RPCs present the projection's answers: no
"computing" cold-read state, the PENDING/UNKNOWN mapping of 369, and an "as of" session date from an
additive proto field (design § 4). `docs/runbooks/mcp-tools.md` and, where a changed
tool is encoded there, the `strat-lab` plugin (`docs/patterns/strat-lab-plugin.md`) are updated in
the same change.

## Out of Scope

- Change-driven re-evaluation (program feature 5), fundamentals inputs and signal retirement
  (feature 6), presentational watchlist bindings (feature 7), multi-instance (feature 8), built-in
  indicator store (feature 9).
- Production: it is not running and will start on the new path after the homelab move.
- Intraday activation (program D-2: evaluation fires only on a closed daily bar).
- Fixing the live loop's component-compute defect (finding, context.md): it is removed here, and the
  operator decides separately whether to triage it.
- A rollback path after merge (operator decision 2026-11-30).

## Affected Services

- `xstockstrat-analysis` — delivering dispatcher, live-enabled filter, `ListOpportunities` projection read, retirement of the loops.
- `xstockstrat-config` — migration removing the 19 retired keys and seeding the delivery switch.
- `xstockstrat-ui` — `/insights` opportunities and watchlist readiness views.
- `xstockstrat-agent` — tools backed by `ListOpportunities` and the readiness RPCs.

## Consumer Surface(s)

- [x] **UI** — `xstockstrat-ui` `/insights`: opportunities page (`src/app/insights/opportunities/page.tsx`, `src/hooks/useOpportunities.ts`) and watchlist readiness (`src/components/insights/WatchlistReadiness.tsx`, `src/hooks/useWatchlistReadiness.ts`, `src/lib/readinessRollup.ts`); `/trader/positions/[symbol]` (SignalReadiness via `EvaluateReadiness`, `useOpportunities(…, symbol)`); the Copilot rail (`src/components/copilot/CopilotRail.tsx`); the strategy analytics Edge / queue-share header (`GetStrategyAnalytics`). The cold-read "computing" state goes away, PENDING/UNKNOWN follow 369, and the "as of" date is the stored session (FR-9). Operator decision 2026-11-30: updated in this feature.
- [x] **Agent** — `xstockstrat-agent` tools backed by `ListOpportunities` and the readiness RPCs (`app/tools.py`), `docs/runbooks/mcp-tools.md`, and the `strat-lab` plugin where it encodes a changed tool (FR-9).
- [ ] **None**

## Proto Contract Changes

- [x] Additive only (1 service owner): a session-date field on `Opportunity` (and, under D-5 option A, a not-evaluated marker on `SymbolReadiness`); `ListOpportunitiesResponse.computing` and `compute_failed` are kept and always false (deprecation comment, C-09). No field is removed or renumbered.

## Config Key Changes

New key (namespace `analysis`, stored relative):

- `analysis.pipeline.alert_delivery_enabled` — `value_type` bool, code default `false`, reader `app/engine/job_graph.py:JobGraphSettings` (new accessor read fresh by the dispatcher, `get_bool(…, default=False)`), seeded `false` in `staging` and `production` by config migration `064` (next free number on `origin/main-dev`), live mechanism `WatchConfig` (read at each dispatch).

Retired keys (namespace `analysis`; each is read only by code this feature removes; the config
migration deletes the seeded rows, and its down re-seeds them with the same values):

| Key (FQN) | `value_type` | Default | Reader today (`path:symbol` under `services/xstockstrat-analysis/`) | Seeded by |
|---|---|---|---|---|
| `analysis.engine.alert_throttle_seconds` | int | 300 | `app/engine/live_loop.py:_run_cycle` | `041_heal_config_keys_to_reader_catalog` |
| `analysis.engine.eval_interval_seconds` | int | 60 | `app/engine/live_loop.py:run_forever` | `041_heal_config_keys_to_reader_catalog` |
| `analysis.engine.max_strategies_per_cycle` | int | 50 | `app/engine/live_loop.py:_run_cycle` | `041_heal_config_keys_to_reader_catalog` |
| `analysis.opportunity.empty_recompute_ttl_seconds` | int | 30 | `app/handlers/servicer.py:_replace_and_stamp_compute_state` | `028_analysis_opportunity_keys` |
| `analysis.opportunity.live_only_cycle_max_days` | int | 3 | `app/handlers/servicer.py:_live_only_cycle_days` | `056_analysis_live_only_cycle_max_days` |
| `analysis.opportunity.max_concurrent_bars_fetches` | int | 2 | `app/handlers/servicer.py:AnalysisServicer.__init__` | `028_analysis_opportunity_keys` |
| `analysis.opportunity.max_concurrent_candidates` | int | 4 | `app/handlers/servicer.py:AnalysisServicer.__init__` | `028_analysis_opportunity_keys` |
| `analysis.opportunity.max_live_held_symbols_per_compute` | int | 20 | `app/handlers/servicer.py:_compute_opportunities` (`_add_provenance`) | `028_analysis_opportunity_keys` |
| `analysis.opportunity.max_live_only_symbols_per_compute` | int | 20 | `app/handlers/servicer.py:_compute_opportunities` (`_new_live_strats`) | `028_analysis_opportunity_keys` |
| `analysis.opportunity.max_live_strategies_per_symbol` | int | 5 | `app/handlers/servicer.py:_compute_opportunities` | `028_analysis_opportunity_keys` |
| `analysis.opportunity.max_universe_size` | int | 100 | `app/handlers/servicer.py:_compute_opportunities` (`_new_live_strats`) | `028_analysis_opportunity_keys` |
| `analysis.opportunity.refresh_hour_utc` | int | 0 | `app/handlers/servicer.py:_opportunity_refresh_hour` | `028_analysis_opportunity_keys` |
| `analysis.opportunity.retry_seconds` | int | 300 | `app/handlers/servicer.py:_opportunity_refresh_tick` | `028_analysis_opportunity_keys` |
| `analysis.opportunity.startup_jitter_seconds` | int | 30 | `app/handlers/servicer.py:run_opportunity_refresh_forever` | `028_analysis_opportunity_keys` |
| `analysis.readiness.stale_after_seconds` | int | 30 | `app/handlers/servicer.py:EvaluateReadiness` | `041_heal_config_keys_to_reader_catalog` |
| `analysis.readiness_materializer.enabled` | bool | false | `app/handlers/servicer.py:_readiness_materializer_tick` | `027_analysis_readiness_materializer_keys` |
| `analysis.readiness_materializer.max_concurrent_bars_fetches` | int | 2 | `app/handlers/servicer.py:AnalysisServicer.__init__` | `027_analysis_readiness_materializer_keys` |
| `analysis.readiness_materializer.refresh_hour_utc` | int | 0 | `app/handlers/servicer.py:_readiness_materializer_hour` | `027_analysis_readiness_materializer_keys` |
| `analysis.readiness_materializer.valid_window_hours` | int | 24 | `app/handlers/servicer.py:_run` (readiness materializer) | `027_analysis_readiness_materializer_keys` |

All are stored namespace-relative (`engine.…`, `opportunity.…`, `readiness.…`,
`readiness_materializer.…`) under namespace `analysis`; the FQN is display-only. Live mechanism today:
`WatchConfig`; after removal nothing reads them.

Also retired: `analysis.strategy.max_concurrent_entry_backfill` (int, default 4, reader
`app/engine/entry_backfill.py`, no seed migration — code default only). Depending on D-6 (signal
axis) the keys read only by the retired compute's signal path become unread and retire too:
`opportunity.signal_rank_weight`, `scoring.signal_decay_half_life_hours` (seeded, bounds entry),
`scoring.composite_weight_signal` (design § 5 lists the set per option, checked with
`node scripts/check-config-wiring.mjs --final`). The config migration's down restores code defaults,
not operator-set values.

The `SetConfig` bounds entries for retired keys (`services/xstockstrat-config/src/grpc/configServiceImpl.ts`
`SCALAR_BOUNDS_REGISTRY`) are removed with them. Keys still read by the projection read path
(`opportunity.valid_window_hours`, `signal_rank_weight`, `snooze_default_hours`,
`live_enrich_ttl_seconds`, `live_enrich_timeout_ms`, `read_db_budget_ms`, the `scoring.*` keys) and
`analysis.projection.read_source` are kept unless the design shows them unread; the design confirms
the final list against `scripts/check-config-wiring.mjs --final`.

## Database Changes

- Analysis migration `034` (next free number on `origin/main-dev`): `delivered` state for
  `analysis.strategy_eval_outbox`, and dropping the tables only the retired loops own (the readiness
  cache, the opportunity compute state and 366's rotation cursor; exact list is a design output).
  Up + down pair, run order per `scripts/db-migrate.sh` (config migrations before analysis). DBA
  review. A dropped table's down recreates it empty.

## Feature Workflow Notes

Branch to create: `feature/pipeline-cutover` (branch from `main-dev`)
Approval gates required (per docs/runbooks/feature-workflow.md):
- [x] 1 service owner approval (non-breaking proto or config change)
- [ ] 2 service owners + platform lead (breaking proto change) — only if the design removes a response field
- [x] DBA review + service owner (schema migration)
- [x] Parity sign-off recorded in `context.md` before the integration PR merges (FR-1)

## Acceptance Criteria

See `acceptance.feature` (scenarios `@AC-*`) — the single source of acceptance truth (Constitution
**C-15**). Each `FR-N` above is covered by ≥1 tagged scenario there.

## Open Questions

- [x] **Q1 scope** — resolved 2026-11-30: switch and retire together; no fallback after merge; the merge is the gate (FR-1, FR-8).
- [x] **Q2 surfaces** — resolved 2026-11-30: UI and agent updated in this feature (FR-9).
- [x] **Q3 defaults** — resolved 2026-11-30: delivery off and read source `legacy` after merge (FR-6); the no-alerts consequence is stated in FR-6.
- [x] **Q4 transition baseline** — resolved for this feature 2026-11-30: parity compares against the legacy readiness and opportunity rows, not the live loop (FR-1); re-baselining transitions stays open for the program, not for this feature.
- [x] **Design gate round 1 (2026-11-30)** — operator: rework with every adversary objection; the
  merge gate adds an opportunity comparison and drops state; D-5, D-6, D-7, D-8 and blend are
  re-presented individually at the next gate (design.md § 8).
- [x] **Routed to the design gate by operator instruction (2026-11-30)**, each needing operator sign-off there: (a) what `legacy` serves after the legacy compute is removed (FR-7) — the design proposes, the operator decides; (b) `<N>` in FR-1; (c) every C-16 CHANGE of a promoted read-path or live-loop scenario (features 048, 131, 177, 180, 181, 185, 187, 190, 191, 199, 200, 289, 308, 365, 366, listed in 369 `recon.md`); (d) blend-universe restriction (369 recon N1); (e) whether live-quote enrichment survives a pure read; (f) proto deprecation of `computing` / `compute_failed`.
- Overlaps found by the product-spec review (2026-11-30), for `merge-order.md` (operator confirms the rows): 325 `fix-ui-gating-gaps` (implementation-ready) changes `ListOpportunities` and reads `opportunity.max_universe_size`, which this feature retires; 337 `metrics-host-provider-label` (in-progress) edits the live loop's telemetry, which this feature deletes; 333 `otel-env-provider-scoped-alerts` (spec-ready) alerts on live-loop metrics; 330 `fix-live-enrich-ttl-seed` (in-progress) touches a key this feature keeps.
- Known trap (ledger `fails.md`, feature 193): a documented fallback the code did not implement — the blend kill-switch doc/code gap was resolved in favour of the loop's behaviour; the projection must not change it silently.
