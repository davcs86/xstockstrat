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
together, no fallback after merge). The comparator that produces the evidence ships first as the
precursor feature `eval-parity-opportunities` (operator decision P, 2026-11-30; a hard merge-order
dependency). Order: 382 `fix-live-loop-evaluates` merged and deployed → precursor merged and
deployed → an `N`-session window on staging (homelab and digitalocean) → 381. The sign-off has two
aspects, each per host and per session, with 0 unexplained mismatches and the coverage floor of
design.md § 2.3:
- **readiness parity** — a stratified round-robin sample of ~100 projection pairs per session and
  host (strata user, strategy and leaf `fn` kind), the legacy readiness computed by the precursor with
  `compute_readiness_row` on stored bars (operator decision D-10, 2026-11-30; 385 D-17, D-24);
- **opportunity parity** — the legacy side computed in-process at evaluation close (385 D-28);
  denominator = `compared + not_comparable{projection_unevaluated} + not_comparable{fallback} +
  legacy_only{membership}`, with drift buckets outside the ratio (385 D-29); readiness-driven fields
  compared on the intersection; projection-only rows reported outside the ratio; the action-rule
  difference signed as a CHANGE (design.md § 2.3);
- coverage scoped to live-enabled strategies and the `fn` kinds they use; `N = 10`.
Per-pair entry/exit **state is not a criterion** (its only legacy source is the live loop's
`analysis.strategy_cooldowns`). After 382 is deployed, 369's transition comparison is reported
**alongside** the gate as supporting evidence, not as a criterion (operator decision 2026-11-30,
R-4 reopened).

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
(`app/jobs/evaluation_parity.py:130-149`), with no active-signal requirement (the read filter's signal
rule does not apply to alerts). Any other transition is marked `suppressed`.
`SetStrategyLive` keeps its meaning. CHANGEs by design: evaluation and alerts happen once per closed
daily bar instead of on the forming bar every 60 s (program D-2); the fundamentals blend strategy
sends no alert until program feature 6 (operator decision, 2026-11-30); a fundamentals-unavailable
alert is a new edge-triggered outbox kind and a pair evaluated after a gap re-alerts once (D-8).

FR-5. **No alert storm.** Only outbox rows that were not seeded by replay (an **entry** row with
`state_source = 'replayed'` is suppressed; replayed exits are handled by the orphan mark, D-44) and whose bar is the dispatch job's own session, when that session is the latest one (no
`analysis.evaluation_runs` row exists for a later session — the one "latest" boundary of design § 3), are delivered; every other row — older
bars, rows created before delivery was turned on — is marked `suppressed` with a `suppress_reason`.
Operator-ruled exception (D-32): a transition 369 folds as `caught_up` is emitted once with its
original bar date, marked "Caught up", and delivered by the next dispatch — only when every skipped
session was an evaluation gap (a missing or late bar counts as a gap, D-39; only a session where the
symbol was outside the snapshotted universe excludes it), only on
a net state change (D-34), with deactivation windows counting as gaps (D-35), only for a bar date within
7 days of the detecting session and skipped sessions within `max(30, retention_days)`. A withheld net
entry (denied, outside, too old, unknown, replayed) or a D-own entry on a replayed fold (D-40) marks the
pair; while the mark exists every exit
the evaluation writes for the pair is suppressed; the mark clears when the state before the session's
own bar, or the stored state, is out of position, unless the same evaluation re-marks it (D-40)
(D-36…D-38). Pairs in position before migration `034` carry no mark, so their first exit after the
delivery flip is delivered (D-41).
Turning delivery on after a session's dispatch has run (about 17:00–18:00 New York) delivers nothing
for that session.

FR-6. **Defaults after merge: no alerts until the operator flips delivery on.** The delivery switch
seeds `false` (operator decision 2026-11-30). "Off until I flip" lives entirely on this switch
(operator decision D-5). Because the live loop is removed in the same change, **no strategy alert of
any kind is sent between the merge and the moment the operator turns delivery on**. Intended.

FR-7. **Reads come from the projection from merge.** `analysis.projection.read_source` is retired
(operator decision D-5): `EvaluateReadiness` and `GetWatchlistReadiness` always answer from 369's
stored rows, and a pair with no row is marked **not evaluated** (new additive field) instead of being
served as an empty readiness stamped now (C-16 CHANGE). Readiness keeps 369's newest-row base with no
session cap and falls back only when that newest row is `deferred`, serving the newest good row within
`max(30, retention_days)` of it; each symbol carries `as_of_session` (D-33 amended). Decide can differ
from Watchlist by one session in the evening. `ListOpportunities` answers from stored rows
with no recompute, no read kick, no materializer, no bars or indicators call and **no ingest call**:
`signal_confidence`, the signal direction and the blend read filter read a per-session signal snapshot
taken by the data stage (operator decision D-22, "SIGNAL READ: SNAPSHOT AT EVALUATION"; supersedes the
one-page and 50-page read-path reads); a truncated snapshot keeps blend rows, marked unverified and
counted, never silently dropped; `thesis` comes from the snapshot's best headline (D-25). Held and
watchlist-bound state also come from the session snapshot, so reads make no portfolio call either; a
position bought or a symbol bound intraday shows after the next close (D-26). Each user reads their
newest done, snapshotted session; a pair not evaluated in it is filled from its newest done row, and
each row carries its own "as of" session, so a page can mix sessions (D-31). It keeps the
live-quote overlay (D-7).
It returns only the pairs legacy would produce (bound through a watchlist or covered by the live
loop's coverage rule, held symbols included only on that basis), with deny-listed pairs shown muted.
Held-but-unbound and signal-only rows with no strategy are no longer produced (operator decision
D-20, signed CHANGE); signals still show through `signal_confidence`. A page is sent when `alert_delivery_enabled` is on while
`pipeline.evaluation_enabled` or `pipeline.worker_enabled` is off (operator decision D-21). `composite_score` and
`symbol_score` are no longer produced until program feature 6 (D-6). `GetStrategyAnalytics` derives
`queue_share` and `taken_count` from the projection instead of the retired queue (its denominator
becomes the projection's rows).

FR-8. **Retire the old loops in the same change.** The live loop; the opportunity daily refresh,
read kicks and compute state; 366's rotation cursor, cycle keys and read branches; 365's
filtered-read kick branch; the readiness materializer and its cache; the per-cycle and per-compute
caps; and 308's isolated fan-out sites are removed from the analysis service, and the config keys
in § Config Key Changes are removed by a config migration (C-05). The live-loop heartbeat alert,
dashboard panel and produced-signal entry are replaced by an evaluation-run heartbeat (design § 7).

FR-9. **The UI and the agent follow the new semantics.** The `/insights` opportunities and watchlist
readiness views, the `/trader/positions/[symbol]` readiness and opportunity panel, the Copilot rail
(`src/components/copilot/CopilotRail.tsx`), the strategy analytics header (Edge / queue share) and the
agent tools backed by `ListOpportunities` and the readiness RPCs present the projection's answers: no
"computing" cold-read state, the PENDING/UNKNOWN mapping of 369, and an "as of" session date from an
additive proto field (design § 4). `docs/runbooks/mcp-tools.md`, the agent's sector wording
(`services/xstockstrat-agent/app/tools.py:1234-1235`) and the `strat-lab` plugin
(`docs/patterns/strat-lab-plugin.md`; `SKILL.md:54, 65-66, 128-140, 165-166, 186`) are updated in the
same change.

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
- `xstockstrat-config` — migration removing the retired keys and seeding the delivery switch.
- `xstockstrat-notify` — `EmitAlert` idempotency key: additive proto field and a notify migration that
  dedups a repeated key before stream, history, push and fan-out (operator decision D-23).
- `packages/proto` — `EmitAlertRequest.idempotency_key` (field 10).
- `packages/otel` — alert rule, dashboard panel and produced-signal entry move from the live-loop heartbeat to an evaluation-run heartbeat (design § 7).
- `xstockstrat-ui` — `/insights` opportunities and watchlist readiness views.
- `xstockstrat-agent` — tools backed by `ListOpportunities` and the readiness RPCs.

## Consumer Surface(s)

- [x] **UI** — `xstockstrat-ui` `/insights`: opportunities page (`src/app/insights/opportunities/page.tsx`, `src/hooks/useOpportunities.ts`) and watchlist readiness (`src/components/insights/WatchlistReadiness.tsx`, `src/hooks/useWatchlistReadiness.ts`, `src/lib/readinessRollup.ts`); `/trader/positions/[symbol]` (SignalReadiness via `EvaluateReadiness`, `useOpportunities(…, symbol)`); the Copilot rail (`src/components/copilot/CopilotRail.tsx`); the strategy analytics Edge / queue-share header (`GetStrategyAnalytics`). The cold-read "computing" state goes away, PENDING/UNKNOWN follow 369, and the "as of" date is the stored session (FR-9). Operator decision 2026-11-30: updated in this feature.
- [x] **Agent** — `xstockstrat-agent` tools backed by `ListOpportunities` and the readiness RPCs (`app/tools.py`), `docs/runbooks/mcp-tools.md`, and the `strat-lab` plugin where it encodes a changed tool (FR-9).
- [ ] **None**

## Proto Contract Changes

- [x] Additive only (1 service owner): `Opportunity.session_date` (field 26) and a not-evaluated marker on `SymbolReadiness` (D-5); `ListOpportunitiesResponse.computing` / `compute_failed` and `Opportunity.composite_score` / `symbol_score` are kept and left unset/false (deprecation comments, C-09); `Opportunity.blend_membership_unverified` (D-22); `EmitAlertRequest.idempotency_key = 10` (D-23); `SymbolReadiness.as_of_session` (field 8, D-33). No field is removed or renumbered; `buf breaking` must pass.

## Config Key Changes

New key (namespace `analysis`, stored relative):

- `analysis.pipeline.alert_delivery_enabled` — `value_type` bool, code default `false`, reader `app/engine/job_graph.py:JobGraphSettings` (new accessor read fresh by the dispatcher, `get_bool(…, default=False)`), seeded `false` in `staging` and `production` by config migration `064` (next free number on `origin/main-dev`), live mechanism `WatchConfig` (read at each dispatch).

Retired keys (namespace `analysis`; each is read only by code this feature removes; the config
migration deletes the seeded rows, and its down re-seeds them at their **code defaults** — not any
operator-set value):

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

Also retired (operator decisions D-5 and D-6, 2026-11-30):

- `analysis.projection.read_source` (string, default `legacy`, reader `app/handlers/servicer.py:AnalysisServicer._read_source`, seeded by config `063`) — D-5.
- `analysis.strategy.max_concurrent_entry_backfill` (int, default 4, reader `app/engine/entry_backfill.py`, code default only).
- Signal-axis keys (D-6), readers `app/handlers/servicer.py:_compute_opportunities` / `_retry_unavailable_symbols` / `_read_opportunity_queue` / `_strategy_row`: `analysis.opportunity.signal_rank_weight` (float 0.3, seeded `028`, bounds entry), `analysis.scoring.signal_decay_half_life_hours` (float 24.0, seeded `019`, bounds entry), and the code-default-only `analysis.scoring.composite_shrinkage_k` (1.0), `composite_weight_readiness` (1.0), `composite_weight_signal` (1.0), `symbol_score_decay` (0.5), `strategy_weight_floor` (0.5).

Kept, read by the projection builder or overlays: `opportunity.valid_window_hours`,
`snooze_default_hours`, `live_enrich_ttl_seconds`, `live_enrich_timeout_ms`, `read_db_budget_ms`.

The retirement set is checked on four inventories, not only the seeded rows (design § 5):
`node scripts/check-config-wiring.mjs --final`, the code-default-only reads, the
`SCALAR_BOUNDS_REGISTRY` entries (`services/xstockstrat-config/src/grpc/configServiceImpl.ts`) and the
key rows in `services/xstockstrat-analysis/CLAUDE.md`.

## Database Changes

- Analysis migration `034` (next free number on `origin/main-dev` after the precursor): outbox
  states `sending` / `delivered`, columns `claimed_lease` and `suppress_reason`, the rewritten
  `drained_at` CHECK; table `analysis.evaluation_delivery`; dropping `opportunities`,
  `opportunity_compute_state`, `readiness_cache` and `strategy_cooldowns` (design § 5). Up + down
  pair, run order per `scripts/db-migrate.sh`, DBA review, `real_pg` up → down → up test. A dropped
  table's down recreates it empty with its cumulative DDL.
- Notify migration `006_alert_idempotency` (next after `005_email_outbox`): `notify.alerts.idempotency_key`
  and a unique partial index; idempotent insert before fan-out (D-23). Up + down, `real_pg` test.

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
- [x] **Q3 defaults** — resolved 2026-11-30: delivery off after merge (FR-6). Amended at design gate round 2 (D-5): reads come from the projection from merge and `read_source` is retired; "off until I flip" lives entirely on the delivery switch.
- [x] **Design gate round 3 (2026-11-30)** — operator: D-7 A (keep the quote overlay, 330 before 381); D-8 A (edge-triggered outbox kind, one re-alert after a gap accepted); blend alerts suppressed until program feature 6 (signed CHANGE); blend reads filtered in memory from the one `QuerySignals` page; D-10 stratified sample, N = 10.
- [x] **Design gate round 2 (2026-11-30)** — operator: P precursor feature `eval-parity-opportunities`; D-5 retire `read_source`; D-6 drop composite/symbol score, keep `signal_confidence` via one bounded `QuerySignals` read; R-4 reopened as supporting evidence after 382. D-7, D-8, blend, D-10, merge order and C-16 groups re-presented at the next gate.
- [x] **Q4 transition baseline** — resolved for this feature 2026-11-30: parity compares against the legacy readiness and opportunity rows, not the live loop (FR-1); re-baselining transitions stays open for the program, not for this feature.
- [x] **Design gate round 1 (2026-11-30)** — operator: rework with every adversary objection; the
  merge gate adds an opportunity comparison and drops state; D-5, D-6, D-7, D-8 and blend are
  re-presented individually at the next gate (design.md § 8).
- [x] **Routed to the design gate by operator instruction (2026-11-30)**, each needing operator sign-off there: (a) what `legacy` serves after the legacy compute is removed (FR-7) — the design proposes, the operator decides; (b) `<N>` in FR-1; (c) every C-16 CHANGE of a promoted read-path or live-loop scenario (features 048, 131, 177, 180, 181, 185, 187, 190, 191, 199, 200, 289, 308, 365, 366, listed in 369 `recon.md`); (d) blend-universe restriction (369 recon N1); (e) whether live-quote enrichment survives a pure read; (f) proto deprecation of `computing` / `compute_failed`.
- Overlaps found by the product-spec review (2026-11-30), for `merge-order.md` (operator confirms the rows): 325 `fix-ui-gating-gaps` (implementation-ready) changes `ListOpportunities` and reads `opportunity.max_universe_size`, which this feature retires; 337 `metrics-host-provider-label` (in-progress) edits the live loop's telemetry, which this feature deletes; 333 `otel-env-provider-scoped-alerts` (spec-ready) alerts on live-loop metrics; 330 `fix-live-enrich-ttl-seed` (in-progress) touches a key this feature keeps.
- Known trap (ledger `fails.md`, feature 193): a documented fallback the code did not implement — the blend kill-switch doc/code gap was resolved in favour of the loop's behaviour; the projection must not change it silently.
