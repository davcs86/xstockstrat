# Product Spec: marketdata-warm-set-ttl-prune

**Created**: 2026-12-01

---

## Problem Statement

`MarketDataService.warmSymbols` has no age-based removal: `markWarm` (called from `GetBars`/`GetLatestQuote`) and `markWarmIfServable` (servability path) insert a symbol, and the only removals are the delisted-symbol flag and the unservable-symbol drop on asset-set load, so the set is in practice the union of every symbol queried since the last marketdata restart. Three background loops iterate it: the warm-quote poller (every `marketdata.stream.warm_interval_ms`, default 30 s), the bar ingester (`warmSnapshot`, every `marketdata.stream.bar_ingest_interval_ms`, default 5 min) and the classification refresh. Feature 325's queue-membership drain warms every opportunity row a viewer has, so the set and its write load (accepted O-5 bound: |W_new| × (2,880 quote upserts + 288 bar cycles) per symbol per day) grow with no code guard.

## User Story

As an operator, I want marketdata's warm-quote set to prune symbols that no request has touched within a TTL, so that the warm set and its per-symbol quote upserts and bar-ingest cycles stop growing without bound and only cover symbols someone still reads.

## Functional Requirements

FR-1. Each warm symbol records the time it was last marked warm; marking an already-warm symbol refreshes that time, whichever writer marks it (`markWarm` or `markWarmIfServable`).
FR-2. A symbol whose last mark is older than the TTL `marketdata.stream.warm_ttl_ms` is removed from the warm set, so the next warm-quote poll and bar-ingest cycle no longer include it. The classification refresh no longer includes it on warm-set membership alone; a pruned symbol still read through the classification RPCs stays in that refresh via RPC demand.
FR-3. A pruned symbol that is requested again is re-marked warm by the existing read paths and is polled again from the next cycle; no read returns an error because the symbol was pruned.
FR-4. `marketdata.stream.warm_ttl_ms` is read live on each prune pass; a value ≤ 0 disables pruning, preserving today's behaviour (no age-based removal). Values are bounded by `SetConfig` to [0, 604800000] (7 days), and a TTL shorter than `warm_interval_ms` or `bar_ingest_interval_ms` is permitted (it only means a symbol may be pruned between cycles and re-warmed on its next read).

## Out of Scope

- Changing which read paths mark a symbol warm (`GetBars`, `GetLatestQuote`, `markWarmIfServable`); FR-1 only adds the timestamp refresh to the existing writers.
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

- `marketdata.stream.warm_ttl_ms` — namespace `marketdata`, key `stream.warm_ttl_ms`, `value_type` `int`, code default `86400000` (24 h, see Open Questions), bounds [0, 604800000] enforced by `SetConfig` through the config service's scalar-bounds table (the one that carries `stream.bar_ingest_backoff_ms`; add the entry and a case in `services/xstockstrat-config/src/__tests__/setConfigScalarBounds.test.ts`, otherwise the bound is not enforced), catalog fields matching the sibling `stream.warm_interval_ms` seed (reader-catalog path, description stating that a value <= 0 disables pruning), reader: `services/xstockstrat-marketdata/internal/service/marketdata_service.go` prune pass over `warmSymbols` (alongside `markWarm`/`warmSnapshot`), seed migration `services/xstockstrat-config/migrations/064_marketdata_warm_ttl.up.sql` (+ `.down.sql`; next free NNN at authoring, renumber at `/sdd-spec` if taken), live mechanism: `WatchConfig`, read on each prune pass; ≤ 0 disables pruning.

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

Resolved at spec review (no open items remain):

- [x] **TTL default.** 24 h (`86400000`). Feature 325's drain re-marks queue symbols every 15 s while a viewer is on the page; symbols read only by the daily opportunity refresh (`analysis.opportunity.refresh_hour_utc`) or readiness materializer need >= 24 h to avoid daily cold-fetches. Operators may raise it up to the 7-day bound.
- [x] **Where the prune runs.** Mechanism (inside the warm-quote poller tick vs its own ticker) is a design-phase decision for `/sdd-design`; it does not change observable behaviour.
- [x] **Observability.** Design-phase decision for `/sdd-design`: whether to export a warm-set size gauge so the O-5 bound is directly visible. If a metric is added, the produced-signals guard applies; without one, the existing quote-upsert and bar-ingest signals are the operator-visible bound.
- [x] **Bar-ingest hold state.** Design-phase decision for `/sdd-design`: whether pruning also clears a symbol's `stream.bar_ingest_backoff_ms` hold entry. Either way FR-3 holds (no read errors); the hold only delays bar ingest, not reads.
- [x] **Known trap (C-05 / ledger).** Satisfied: the key is seeded by the migration named above and <= 0 semantics are explicit (FR-4), not an accident of `GetInt`'s zero value.
