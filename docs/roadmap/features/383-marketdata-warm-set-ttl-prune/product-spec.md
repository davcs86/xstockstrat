# Product Spec: marketdata-warm-set-ttl-prune

**Created**: 2026-12-01

---

## Problem Statement

`MarketDataService.warmSymbols` is add-only: `markWarm` (called from `GetBars`/`GetLatestQuote` and the servability path) inserts a symbol and nothing ever removes it, so the set is the union of every symbol queried since the last marketdata restart. Three background loops iterate it: the warm-quote poller (every `marketdata.stream.warm_interval_ms`, default 30 s), the bar ingester (`warmSnapshot`, every `marketdata.stream.bar_ingest_interval_ms`, default 5 min) and the classification refresh. Feature 325's queue-membership drain warms every opportunity row a viewer has, so the set and its write load (accepted O-5 bound: |W_new| × (2,880 quote upserts + 288 bar cycles) per symbol per day) grow with no code guard.

## User Story

As an operator, I want marketdata's warm-quote set to prune symbols that no request has touched within a TTL, so that the warm set and its per-symbol quote upserts and bar-ingest cycles stop growing without bound and only cover symbols someone still reads.

## Functional Requirements

FR-1. Each warm symbol records the time it was last marked warm; marking an already-warm symbol refreshes that time.
FR-2. A symbol whose last mark is older than the TTL `marketdata.stream.warm_ttl_ms` is removed from the warm set, so the next warm-quote poll, bar-ingest cycle and classification refresh no longer include it.
FR-3. A pruned symbol that is requested again is re-marked warm by the existing read paths and is polled again from the next cycle; no read returns an error because the symbol was pruned.
FR-4. `marketdata.stream.warm_ttl_ms` is read live on each prune pass; a value ≤ 0 disables pruning, preserving today's add-only behaviour.

## Out of Scope

- Changing which read paths mark a symbol warm (`GetBars`, `GetLatestQuote`, `markWarmIfServable`).
- The warm-quote poller, bar-ingester and classification intervals, and the bar-ingest hold/backoff (`stream.bar_ingest_backoff_ms`).
- Persisting the warm set across restarts.
- Any change to feature 325's queue-membership drain or its 15 s cadence (P-1 stays declined).

## Affected Services

- `xstockstrat-marketdata` — owns the warm set (`internal/service/marketdata_service.go` `warmSymbols`, `markWarm`, `warmSnapshot`) and the loops that consume it.
- `xstockstrat-config` — seed migration for the new key (C-05).

## Consumer Surface(s)

_Constitution **C-14**._

- [ ] **UI**
- [ ] **Agent**
- [x] **None** — internal to marketdata's background loops. Users see no change: reads of a pruned symbol still work (FR-3); only the background refresh of symbols nobody reads stops. The key is editable through the existing config-ui namespace page like any seeded key.

## Proto Contract Changes

- [x] No proto changes required

## Config Key Changes

- `marketdata.stream.warm_ttl_ms` — namespace `marketdata`, key `stream.warm_ttl_ms`, `value_type` `int`, code default `86400000` (24 h, see Open Questions), reader: marketdata warm-set prune pass (path:symbol fixed at `/sdd-spec`), seed migration in `services/xstockstrat-config/migrations/` (number fixed at `/sdd-spec`), live mechanism: `WatchConfig`, read on each prune pass; ≤ 0 disables pruning.

## Database Changes

- [x] No schema changes (config seed row only, via the config service's migration)

## Feature Workflow Notes

Branch to create: `feature/marketdata-warm-set-ttl-prune` (branch from `main-dev`)
Approval gates required (per docs/runbooks/feature-workflow.md):
- [x] 1 service owner approval (non-breaking proto or config change) — new config key: marketdata owner + config team
- [ ] 2 service owners + platform lead (breaking proto change)
- [ ] DBA review + service owner (schema migration)

## Acceptance Criteria

See `acceptance.feature` (scenarios `@AC-*`) — the single source of acceptance truth (Constitution
**C-15**). Each `FR-N` above is covered by ≥1 tagged scenario there.

## Open Questions

- [ ] **TTL default.** 24 h is proposed. It must exceed the longest gap between reads that should keep a symbol warm: feature 325's drain re-marks queue symbols every 15 s while a viewer is on the page, but a symbol read only by the daily opportunity refresh (`analysis.opportunity.refresh_hour_utc`) or the readiness materializer needs ≥ 24 h, or it would be pruned and cold-fetched daily.
- [ ] **Where the prune runs.** Inside an existing loop (e.g. the warm-quote poller tick) or its own ticker. Decide at `/sdd-design`.
- [ ] **Observability.** Whether to export a warm-set size gauge so the O-5 bound is visible in Grafana, or rely on the existing quote-upsert and bar-ingest signals. Must be decided at `/sdd-design`; adding a metric touches the produced-signals guard.
- [ ] **Bar-ingest hold state.** Whether pruning a symbol also clears its `stream.bar_ingest_backoff_ms` hold entry, so a re-warmed symbol is not still held.
- [ ] **Known trap (C-05 / ledger):** every read key is seeded; ≤ 0 semantics are explicit (FR-4), not an accident of `GetInt`'s zero value.
