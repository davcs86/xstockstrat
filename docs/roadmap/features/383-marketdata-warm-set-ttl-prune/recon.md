# Recon: marketdata-warm-set-ttl-prune

**Created**: 2026-12-01
**From**: product-spec.md
**Tree**: feature/marketdata-warm-set-ttl-prune@6b918e6d (origin/main-dev@0496ce58 at recon time; code line numbers re-grepped on this checkout)
**Affected services**: xstockstrat-marketdata, xstockstrat-config

---

## Objective

Give marketdata's demand-driven warm set (`warmSymbols`) an age-based removal so symbols nobody has read within `marketdata.stream.warm_ttl_ms` (default 24 h, `<= 0` disables) stop costing warm-quote upserts and bar-ingest cycles. Closes feature 325's accepted O-5 bound (warm-set growth had no code guard). Users see no change: a pruned symbol is re-marked by its next read (FR-3).

## Codebase Map

- **`xstockstrat-marketdata`** (Go)
  - Entry point (pollers): `services/xstockstrat-marketdata/cmd/server/main.go:149` (`go svc.StartWarmQuotePoller(ctx)`) and `:151` (bar ingester).
  - Warm set declaration: `warmSymbols map[string]struct{}` at `internal/service/marketdata_service.go:54`, guarded by `warmMu` (`:53`); initialised at `:256`. It is a pure set with no timestamp today.
  - Writers (the two FR-1 must refresh):
    - `markWarm` — `marketdata_service.go:1208` (ungated; MARKETDATA-16). Callers `:655`, `:685`, `:798`.
    - `markWarmIfServable` — `internal/service/asset_servability.go:93`, write at `:101`. Callers `marketdata_service.go:304`, `:859`, `:976`.
  - Other removals (non-age): `asset_servability.go:150-157` (first asset-set load drops unservable), `delisting.go:63-67` (`loadFlaggedSet` drops flagged symbols under `warmMu`).
  - Readers: `warmSnapshot()` `marketdata_service.go:1219` (consumers: bar ingester `:1420`, `classification_service.go:82`); `StartWarmQuotePoller` `:1231` copies the keys inline at `:1254-1259` (does not call `warmSnapshot`), so a map-value type change must be applied at both sites.
  - Poller tick shape: live `s.cfg.GetInt("stream.warm_interval_ms", defaultIntervalMs)` at `:1245`; `telemetry.LogTickOK(ctx, telemetry.LoopWarmQuote, ..., "idle"|"paused")`. Bar poller: `StartBarIngestPoller` `:1343`.
  - Bar-ingest hold state: `barHold map[sym]map[tf]*barHoldEntry` at `marketdata_service.go:55`, guarded by `warmMu`; `planBarRequest` (`bar_hold.go:47`) already deletes hold entries for symbols absent from the requested list (`bar_hold.go:58-62` via `deleteBarHold` `:159`, callers hold `warmMu`). A pruned symbol's hold entry is therefore cleaned on the next bar cycle without new code, as long as the hold feature is on (backoff `> 0`).
  - Classification universe: `classification_service.go:80-95` `classificationUniverse()` unions `warmSnapshot()` with `s.class.demand` (`markClassDemand` `:67`). FR-2's "stays via RPC demand" holds structurally.
  - Clock seam: `classification_service.go:44` `now func() time.Time` and `:60` `s.class.now()`. No clock seam exists for the warm set itself.
  - Last migration: none (marketdata has no DB change in this feature).
  - Config-read pattern: `s.cfg.GetInt("stream.warm_interval_ms", default)` (namespace-relative key) at `marketdata_service.go:1233`, `:1245`; nil-safe via `intGetter` in `bar_hold.go:35-38`.
- **`xstockstrat-config`** (Node.js)
  - Last migration: `063_analysis_evaluation_keys.up.sql` (`services/xstockstrat-config/migrations/`). Next free: **064**; no branch or doc under `docs/roadmap/features` references a `064_` file at recon time.
  - Scalar-bounds table: `services/xstockstrat-config/src/grpc/configServiceImpl.ts:168` (`'marketdata.stream.bar_ingest_backoff_ms': { minValue: 0, maxValue: 86400000 }`), `:171` (`'marketdata.bars.miss_backoff_ms'`). The table is keyed by the FQN form.
  - Bounds test: `services/xstockstrat-config/src/__tests__/setConfigScalarBounds.test.ts:299` (`TIMEOUT_KEY_FORMS`), row at `:313` for the sibling; rows use the relative key with `ns` separate.
  - Seed-migration test precedent: `services/xstockstrat-config/src/__tests__/barIngestBackoffSeedMigration.test.ts` (`node:test`; reads `.up.sql`/`.down.sql`; `SEED_ROW` regex).

## Patterns to REUSE

- Live `<= 0 means off, not default` int reader → reuse `resolveBarIngestBackoff` / `intGetter` at `internal/service/bar_hold.go:35` (consts `bar_hold.go:8-11`; key const `barIngestBackoffKey` `:9`). Do not use `resolvePositiveInt`-style defaulting.
- Warm-set mutation under `warmMu`, never held across a DB or vendor call → follow `delisting.go:51-52` (comment) and `loadFlaggedSet` `:63-67`.
- Per-pass tick logging for any new loop/pass → `telemetry.LogTickOK(ctx, telemetry.LoopWarmQuote, dur, ...)` at `marketdata_service.go:1245-1250`. A new metric falls under marketdata `CLAUDE.md` § Observability produced-signals guard.
- Injectable time for the "last marked 25 hours ago" ACs → the `class.now` seam at `classification_service.go:44,60` as the in-package precedent; tests currently build `MarketDataService` literals directly.
- Seed migration with namespace-relative key, global staging + production rows, `ON CONFLICT (namespace, key, environment, COALESCE(user_id, '')) DO NOTHING` → copy `migrations/054_marketdata_delisting_confirmation_days.up.sql:4-13` (header: "Stored keys are namespace-relative (045 CHECK)") or `063_analysis_evaluation_keys.up.sql:7`. Down: `DELETE FROM config.config_values WHERE namespace='marketdata' AND key=...`. Do NOT copy `042_marketdata_bar_ingest_backoff.up.sql:11` (dotted key `marketdata.stream.bar_ingest_backoff_ms`); the 045 CHECK `migrations/045_config_keys_relative_check.up.sql:129` (`left(key, length(namespace)+1) <> namespace || '.'`) rejects it.
- Reader catalog row → mirror `scripts/config-heal/catalog.tsv:151` (`stream.warm_interval_ms`, tab-separated: namespace, FQN, `exact`, `int`, default, description, consuming service, flag, reader path `...marketdata_service.go:StartWarmQuotePoller`, flag). `migrations/041_heal_config_keys_to_reader_catalog.up.sql:189` carries the sibling row; do not edit 041.
- Seed test → model on `barIngestBackoffSeedMigration.test.ts` with the bare key only.
- Docs → `services/xstockstrat-marketdata/CLAUDE.md:51` (`stream.warm_interval_ms` row in § Config Keys Consumed) as the template for a `stream.warm_ttl_ms` row; `docs/patterns/config-governance.md` registered-keys log (042/291 entry near `:493-499`) as the log-entry template.

## Existing Business Rules (preserve / extend)

Coverage: marketdata `acceptance/` (31 files; 9 read in part or full, rest grepped for warm, `bar_ingest`, `stream`, classification, demand), config `acceptance/` (30 files grepped), `docs/sdd/business-rules/platform.feature` (grepped in full; lines 1-794 and hit regions read). Consumer surface is None, so no UI or agent suite. A `platform.feature` rule naming the warm set only indirectly could be missed.

- **PRESERVE** `@AC-6 @FR-5 @characterization @feature-291` "A held symbol stays in the warm set" (`services/xstockstrat-marketdata/acceptance/fix-marketdata-dead-symbol-ingest.feature`) — the hold does not remove a symbol from the warm set and a GetBars re-request re-marks it. Only the TTL may age it out.
- **PRESERVE** `@AC-12 @FR-4 @feature-291` "A probes-only request creates no hold state and does not wipe a held symbol" (same file) — names a "future warm-set prune" as a reachable case; a held symbol keeps its hold and probe schedule and no new "holding" WARN is logged. Constrains the open design decision on clearing hold state at prune.
- **PRESERVE** `@AC-7 @FR-2 @feature-291` "A symbol that leaves the cycle's symbol list is treated as new when it returns" (same file) — a prune that clears hold state must be compatible.
- **PRESERVE** `@AC-1 @FR-1 @FR-3 @regression @feature-291` "A symbol that keeps returning no bars is left out of the ingester's request after the back-off period" (same file) — unchanged for symbols still warm.
- **PRESERVE** `@AC-8 @FR-5 @feature-291` "A back-off setting of zero or less disables the hold" (same file) — precedent for explicit `<= 0` = off, which FR-4 mirrors.
- **PRESERVE** `@AC-11 @FR-5 @feature-291` "The back-off key is resolved from a real config snapshot and bounded" (same file) — the sibling bound [0, 86400000] is untouched.
- **PRESERVE** `@AC-32 @FR-11 @feature-347` "Warm-quote writes keep the loop context after a late multi fetch" (`services/xstockstrat-marketdata/acceptance/alpaca-adaptive-rate-limit.feature`) — a prune pass inside the poller tick must keep `loop tick ok` for loop `warm_quote`, no per-symbol request when all cached, and the fetch deadline equal to `warm_interval_ms`.
- **PRESERVE** `@AC-33 @FR-11 @feature-347` "Bar ingest starts no fetch after the cycle deadline and never counts skipped symbols as empty" (same file) — bar-ingest cycle semantics unchanged.
- **PRESERVE** `@AC-15 @FR-3 @feature-282 @feature-352` "The first successful load removes unservable symbols warmed while unloaded" (`services/xstockstrat-marketdata/acceptance/filter-otc-symbols.feature`) — TTL is an additive removal path.
- **PRESERVE** `@AC-16 @FR-3 @feature-282` "Quote and price paths are not gated" (same file) — these paths keep adding to the warm set; FR-1's timestamp refresh must apply to them.
- **PRESERVE** `@AC-26 @FR-3 @feature-282` "A held symbol pruned by the first load is re-warmed by the next quote read" (same file) — the re-warm-after-prune precedent for FR-3.
- **PRESERVE** `@AC-4 @FR-3 @feature-282` "GetBars for an unservable symbol does not trigger a live fetch or warm the symbol" (same file) — no new warm-add site.
- **PRESERVE** `@AC-13 @FR-3 @feature-282` "BatchGetLatestPrice does not warm or trade-fetch unservable symbols" (same file) — no new warm-add site.
- **PRESERVE** `@AC-44 @FR-5 @FR-11 @feature-369` "A stored-only bars read neither warms nor fetches" (`services/xstockstrat-marketdata/acceptance/strategy-eval-projection.feature`) — a stored-only read must not refresh the last-warm timestamp.
- **PRESERVE** `@AC-45 @FR-5 @feature-369` "A stored-only sector lookup records no classification demand" (same file) — a pruned symbol read only via `stored_only` does not re-enter the classification refresh.
- **PRESERVE** `@AC-8 @FR-5 @feature-352` "Watchlist-driven work stops requesting a flagged symbol without a restart" (`docs/sdd/business-rules/platform.feature`) — delisted-flag removal still works alongside the TTL prune.
- **PRESERVE** `@AC-17 @FR-3 @feature-282 @feature-352` "A held offline unservable symbol stays valued and warm across later refreshes" (`docs/sdd/business-rules/platform.feature`) — still valued via GetLatestQuotes and re-warmed by a quote read. The "stays warm" clause holds only while it is read within the TTL (see Risks).
- **PRESERVE** `@AC-7 @FR-1 @FR-2 @FR-3 @feature-282` "Delisted or non-tradable symbols are blocked like OTC symbols" (`docs/sdd/business-rules/platform.feature`) — GetBars still does not warm these symbols.
- **PRESERVE** `@AC-25 @FR-1 @regression @feature-295 @feature-319` "Internal-caller grants and write bounds match on the canonical key" (`services/xstockstrat-config/acceptance/fix-config-keys-drift.feature`) — the new bound is registered on the canonical relative key `stream.warm_ttl_ms` in namespace `marketdata`.
- **EXTEND** `@AC-26 @FR-3 @feature-282` "A held symbol pruned by the first load is re-warmed by the next quote read" — new case: a TTL-pruned symbol is re-warmed by its next read.
- **EXTEND** `@AC-8 @FR-5 @feature-291` "A back-off setting of zero or less disables the hold" — the new key adds a second explicit `<= 0` = off setting alongside it, without altering the existing one.
- No CHANGE-grade guarantee found. No existing suite covers `stream.warm_interval_ms` for xstockstrat-config (config coverage is per-key bounds scenarios in other suites).
- Not impacted: marketdata `sector-classification.feature` (no scenario asserts the refresh's warm-set universe, so FR-2 contradicts nothing written; new AC-7 covers it), `delisted-symbol-handling.feature`, `fix-marketdata-miss-path-noise`, `opportunities-latency-fix`, `quote-fanout-batching`, `fix-book-portfolio-page` (cold-fetch returns the warm subset, which is the quote cache, not `warmSymbols`); config suites `config-secrets-and-scoping`, `fix-config-keys-contract` (its prefixed-key-rejected rule is why the seed uses the relative key), `opportunity-config-operability`, and others.

## Dependencies

- Proto/RPC: none.
- Migration: `services/xstockstrat-config/migrations/064_marketdata_warm_ttl.{up,down}.sql` (next free after `063_analysis_evaluation_keys`). Recheck at `/sdd-spec`: the allocator covers feature numbers only, not migration numbers.
- Config keys: `marketdata.stream.warm_ttl_ms` (new; stored as namespace `marketdata`, key `stream.warm_ttl_ms`, `int`, default `86400000`, bounds [0, 604800000], `<= 0` disables). Touch points: seed migration 064; `configServiceImpl.ts` bounds entry `'marketdata.stream.warm_ttl_ms'`; `setConfigScalarBounds.test.ts` row `{ ns: 'marketdata', key: 'stream.warm_ttl_ms', ... }` (update the feature-number comment at `:297`); a seed-migration test; `scripts/config-heal/catalog.tsv` row; `services/xstockstrat-marketdata/CLAUDE.md` § Config Keys Consumed row; `docs/patterns/config-governance.md` registered-keys log.
- Config wiring baseline: the CI job `config-wiring` runs `scripts/check-config-wiring.mjs`. `scripts/config-wiring-stored.json:4036,:4048` list `stream.warm_interval_ms` (staging, production); `scripts/config-wiring.json` has no `warm_interval_ms` entry. Whether a new key needs a stored-baseline entry is unconfirmed (see Risks).
- Inter-service edges: none new.
- New env vars / ports: none.

## Risks / Not-found

- **Not found**: any timestamp tracking on `warmSymbols`; any warm-set size gauge or metric; any `warm_ttl` code or config anywhere; migration 064; a prune ticker or pass of any kind.
- **Test blast radius of a value-type change** (`map[string]struct{}` to a timestamp map): direct literals and writes in `asset_servability_test.go:54,90`, `bar_hold_test.go:452,723,725`, `marketdata_service_test.go:1231,1572,1617,1656,1695,1724,1753`, `delisting_test.go:624`. Test files touching the warm set: `marketdata_service_test.go` (48 hits), `bar_hold_test.go` (8), `delisting_test.go` (7), `asset_servability_test.go` (4). The design must weigh a type change against a parallel timestamp map.
- **Two inline key copies**: `warmSnapshot` and the poller's own loop at `marketdata_service.go:1254-1259`; both iterate the map and must stay consistent with whatever shape the design picks.
- **Prune placement is open** (product spec defers it): inside the warm-quote poller tick, which is paused when `warm_interval_ms <= 0`, versus its own ticker. A pass inside the tick would stop pruning while the poller is paused. If pruning is skipped while the poller is paused, the bar ingester still iterates the set.
- **Hold-state interaction**: hold entries are cleaned by `planBarRequest` only when the backoff is on; with backoff `<= 0` the hold is disabled and nothing accrues. Open: whether prune also calls `deleteBarHold` explicitly (under `warmMu`), and whether a re-warmed symbol inherits or restarts its streak. Must not contradict `@AC-12`/`@AC-7 @feature-291`.
- **Platform `@AC-17 @feature-282/352` tension**: today the set is add-only, so a held, unread offline symbol stays warm indefinitely. After this feature it can age out after the TTL and a later portfolio valuation read re-warms it. Defaulted to PRESERVE (the scenario is about asset-set refreshes; valuation is unaffected). If the design wants the clause literal, that is a CHANGE needing explicit sign-off in `context.md` (C-16).
- **No clock seam** for the warm set: ACs need "last marked 25 hours ago", so the design must add an injectable `now` (in-package precedent `class.now`).
- **Stored-only reads** (`@AC-44 @feature-369`) must not refresh the timestamp; consistent with FR-1 naming only `markWarm` and `markWarmIfServable`. Do not add a gate or new warm-add site to `markWarm` (ungated, MARKETDATA-16).
- **Config wiring baseline unconfirmed**: `scripts/check-config-wiring.mjs` procedure not run; confirm at `/sdd-spec` whether `config-wiring-stored.json` needs staging and production entries for the new key.
- **Applicable ledger traps**: C-05 (every read key seeded by a migration, relative key form, enforced by the 045 CHECK; the prefixed `042` form is the wrong template); fails.md (`### 2026-11-18 seed ...`, ~`:4122`): assertion files run against the final migrated state, so a new seed migration can break predecessors' "has seed rows"/"empty" assertions and real-PG schema guards. Run the config migration-related tests after adding 064. Marketdata hold/servability traps from features 282 and 291: `markWarm` must never consult hold state.
- Cited `fails.md` ledger entries were read by grep, not in full; no marketdata warm-set entry was found there.

## Recommended Scope

Advisory, input to the grilling and `/sdd-spec`; not binding. Design depth `quick` (per spec review).

1. Config side (xstockstrat-config): migration 064 up/down with the relative key; bounds table entry and `setConfigScalarBounds` row; seed-migration test; reader-catalog row; docs rows.
2. Marketdata side: add a last-marked time per warm symbol refreshed by both writers (FR-1); a prune pass reading the TTL live with explicit `<= 0` = off (FR-2, FR-4), run under `warmMu` with an injectable clock; decide prune placement, hold-entry handling, and whether to export a warm-set size gauge.
3. Tests: update the struct-literal call sites if the map type changes; unit tests for AC-1 to AC-9; promote scenarios into the marketdata and config durable suites at integration (C-16).
