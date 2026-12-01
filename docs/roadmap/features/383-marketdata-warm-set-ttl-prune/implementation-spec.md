# Implementation Spec: marketdata-warm-set-ttl-prune

**Status**: `in-progress`
**Created**: 2026-12-01
**Feature**: `docs/roadmap/features/383-marketdata-warm-set-ttl-prune/feature.md`
**Total Steps**: 10
**Feature Branch**: `feature/marketdata-warm-set-ttl-prune`

---

## Execution Summary

The feature is internal to `xstockstrat-marketdata` plus one config seed (consumer surface **None**, C-14: no UI or Agent step is required, by design and not by omission; no proto, no marketdata schema migration). Order: (1-3) one atomic unit that seeds `stream.warm_ttl_ms`, turns `warmSymbols` into `map[string]time.Time`, adds `resolveWarmTTL` + `pruneAndSnapshotWarm(now)`, switches the three loop callers and migrates every test seed to `warmSetAt`; (4-5) a second unit that makes a freshly inserted symbol take the cold-fetch path in `GetLatestQuote`/`GetLatestQuotes` (gate line C, path (a), closes O-13); (6-7) the config service bounds entry and its bounds/seed tests; (8) the reader-catalog row; (9) docs; (10) the final gate (config-wiring on branch vs merge-base, `config-wiring-stored.json` regeneration, migration 064 re-verification, dry-reviewer, struct{}{} grep exit check).

Design binding: Chosen Approach 1-6 of `design.md` is followed as written; R-1 to R-12 are not reopened. Operator decisions of 2026-12-01 are applied: C-16 CHANGE sign-off for platform `@AC-17` (282/352) and marketdata `@AC-6` (291), gate line C (path (a)), gate line D (default `86400000`, bounds `[0, 604800000]`, `<= 0` off, 93600000 declined). Amendments to those rules live only in 383's `acceptance.feature` (AC-10, AC-11) and reach the durable suites through scenario-promoter at integration; no step hand-edits a promoted suite or the 291 file.

**Single clock source (O-17, named):** `time.Now()` is the one clock. `markWarm` and `markWarmIfServable` (one call per invocation, before its loop) stamp it; the three prune callers pass `time.Now()` into `pruneAndSnapshotWarm(now)`; tests derive `now := time.Now()` inside the test and seed with `warmSetAt(now.Add(-d), ...)`. No injectable field and no second clock is added (the `class.now` seam at `classification_service.go:44` is classification-only and is not reused).

**Scenario Coverage (C-15):** AC-1 -> Step 3; AC-2 -> Step 3; AC-3 -> Step 5; AC-4 -> Step 3; AC-5 -> Step 3; AC-6 -> Step 3; AC-7 -> Step 3; AC-8 -> Step 7; AC-9 -> Steps 3 and 7; AC-10 -> Step 3; AC-11 -> Step 5.

**Header propagation / trading-domain constraints:** no new outbound gRPC call and no trading-domain symbol is touched; both tables of `step-constraints.md` §A/§B (header propagation, broker/order/fill) are not applicable. **C-13 (test data):** marketdata's Go tests keep inline literals except the new `warmSetAt` helper, which has four consuming test files in one package and therefore lives once in `marketdata_service_test.go` (no `internal/testdata/` addition; existing constants such as `testdata.Forl` and `testdata.Aapl` are reused where a symbol literal already exists).

**O-16 (scenario-promoter routing of cross-service AC-11):** `.claude/agents/scenario-promoter.md` routes "a cross-service contract no single service owns" to `docs/sdd/business-rules/platform.feature` (lines 31, 40-41), which is where the amended `@AC-17` lives. Routing is performed by `/sdd-execute` at integration, not by a step here; the integration PR must show AC-11 in `platform.feature` and AC-10 in a marketdata `acceptance/` suite. If the promoter does not route AC-11 automatically, the executor records an explicit integration step; it never hand-edits a promoted suite.

## Step Dependencies

- Steps 1, 2 and 3 land together: **config seed without its reader** (Step 1 seeds `stream.warm_ttl_ms`; Step 2 is its reader and the `scripts/config-wiring.json` receiver entry) and **return-shape/type change in a package whose build compiles tests** (Step 2 changes `warmSymbols`, `markWarm`, `markWarmIfServable`, `classificationUniverse`; Step 3 edits every test call site and seed). Step 3 [test] covers Step 2 [service]. One consumer surface (backend), 3 members.
- Steps 4 and 5 land together: Step 4 turns a newly inserted symbol into a cold read, which turns four existing `GetLatestQuotes` cache-hit tests red until Step 5 seeds their warm entries. Step 5 [test] covers Step 4 [service]. One consumer surface (backend), 2 members.
- Step 6 [service] and Step 7 [test] are the default service -> test pair (no §C trigger applies: Step 6 only adds a table entry; no signature changes). Step 7 [test] covers Step 6 [service].
- Step 7 requires Step 1: the seed test reads migration 064 (`findOne('_marketdata_warm_ttl', 'up')`).
- Step 8 requires Step 2: the catalog row's reader path names `warm_ttl.go:resolveWarmTTL`, and its default must equal the reader's literal default (86400000).
- Step 9 requires Steps 2 and 4 (it documents the prune and the re-warm cold fetch).
- Step 10 requires Steps 1-9 (it is the D-10 final gate).
- Follow-up, not this diff (R-8): fold `resolveWarmTTL`, `resolveBarIngestBackoff` and `resolveBarsMissBackoff` onto one helper; logged in Step 9's context note only.
- Consumer surface: **None** (internal/platform-only; reads of a pruned symbol still work, FR-3).

---

### Step 1 — migration: seed `marketdata` `stream.warm_ttl_ms` (config 064)

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/migrations/064_marketdata_warm_ttl.up.sql` — create
- `services/xstockstrat-config/migrations/064_marketdata_warm_ttl.down.sql` — create

**Reviewers**: DBA — migration NNN numbering (no gaps, no conflicts), up+down pair present, run-order compliance with `scripts/db-migrate.sh`; `xstockstrat-config` service owner — config key naming, environment / global-per-user scoping

**Codebase Evidence**:
- Confirmed via: `ls services/xstockstrat-config/migrations | tail` -> last file is `063_analysis_evaluation_keys.{up,down}.sql`; `git ls-tree --name-only origin/main-dev services/xstockstrat-config/migrations/` -> last is `063_...`; `git grep -n "064_" origin/main-dev -- docs/roadmap/features` -> no hit. **064 is free** (the allocator covers feature numbers only; Step 10 re-verifies).
- Template: `services/xstockstrat-config/migrations/054_marketdata_delisting_confirmation_days.up.sql:4-13` — header `-- Stored keys are namespace-relative (045 CHECK).`, two global rows (`'staging'`, `'production'`, `user_id` NULL), columns `(namespace, key, value_type, value_data, description, default_value, consuming_service, updated_by, environment, user_id)`, `ON CONFLICT (namespace, key, environment, COALESCE(user_id, '')) DO NOTHING`.
- Down template: `054_...down.sql` — one `DELETE ... WHERE namespace='marketdata' AND key=... AND environment IN ('staging','production') AND user_id IS NULL AND updated_by = '<actor>' AND value_data = '<seed>'` (never deletes an operator-changed row).
- Do NOT copy `042_marketdata_bar_ingest_backoff.up.sql:11` (dotted key); the 045 CHECK `045_config_keys_relative_check.up.sql:129` rejects it.
- Reader code default (Step 2) and this seed share `86400000` (gate line D).

**Lands with**: `Step 2, Step 3`

**TDD**: `N/A (migration: non-code-bearing)`

**Covers**: —

**Instructions**:
1. Create `064_marketdata_warm_ttl.up.sql`: one `INSERT INTO config.config_values (...)` with two tuples, namespace `'marketdata'`, key `'stream.warm_ttl_ms'` (relative, never `marketdata.stream.warm_ttl_ms`), `value_type 'int'`, `value_data '86400000'`, `default_value '86400000'`, `consuming_service 'xstockstrat-marketdata'`, `updated_by 'system:config-migration-feature-marketdata-warm-set-ttl-prune'`, environments `staging` and `production`, `user_id NULL`, ending `ON CONFLICT (namespace, key, environment, COALESCE(user_id, '')) DO NOTHING`. Description (same text in both tuples, no single quotes inside): states that a warm symbol no request has marked within this many ms is dropped from the warm set so the quote poller, bar ingester and classification refresh stop working on it; read live on each prune pass; a value `<= 0` disables pruning; bounded `[0, 604800000]` by SetConfig; a pruned symbol is re-warmed by its next read at the cost of one cold quote fetch.
2. Create `064_marketdata_warm_ttl.down.sql` modelled on `054_...down.sql` with the actor above and `value_data = '86400000'`.
3. No `scripts/migration-assertions/` file is added (an insert-if-absent seed needs none; Step 10 checks no existing assertion counts `config.config_values` rows absolutely).

**Verification**:
```
ls services/xstockstrat-config/migrations/064_marketdata_warm_ttl.up.sql services/xstockstrat-config/migrations/064_marketdata_warm_ttl.down.sql
# read both: the up INSERTs exactly two rows (staging, production); the down DELETE restricts by namespace, key, environment, user_id IS NULL, updated_by and value_data
grep -c "'marketdata.stream.warm_ttl_ms'" services/xstockstrat-config/migrations/064_marketdata_warm_ttl.up.sql   # must print 0 (relative key only)
```
Offline only; the real apply/rollback runs in CI.

---

### Step 2 — service: warm-set TTL core in `xstockstrat-marketdata`

**Status**: `done`
**Service**: `xstockstrat-marketdata`
**Files**:
- `services/xstockstrat-marketdata/internal/service/warm_ttl.go` — create (`warmTTLKey`, `defaultWarmTTLMs`, `resolveWarmTTL`)
- `services/xstockstrat-marketdata/internal/service/marketdata_service.go` — modify (type, init, `markWarm`, `pruneAndSnapshotWarm`, poller, bar ingester, three `markWarmIfServable` call sites)
- `services/xstockstrat-marketdata/internal/service/asset_servability.go` — modify (`markWarmIfServable`)
- `services/xstockstrat-marketdata/internal/service/classification_service.go` — modify (`classificationUniverse`, caller at `:246`)
- `scripts/config-wiring.json` — modify (receiver entry for the new file)

**Reviewers**: `xstockstrat-marketdata` service owner — OHLCV ingestion integrity, TimescaleDB hypertable partitioning, Alpaca feed idempotency

**Codebase Evidence**:
- State: `marketdata_service.go:54` `warmSymbols map[string]struct{}` (guarded by `warmMu` `:53`); init `:256` `warmSymbols: make(map[string]struct{})`; `barHold` `:55` (never touched by the prune).
- Writers: `markWarm` `marketdata_service.go:1208-1215` (`if symbol == "" return`; lock; `s.warmSymbols[symbol] = struct{}{}`); callers `:655` (`GetLatestQuote`), `:685` (`GetLatestQuotes`, in a `for _, sym := range symbols` loop), `:798` (`GetLatestPrice`). `markWarmIfServable` `asset_servability.go:93-105` (locks, `snap := s.assets.snap.Load()`, per-symbol skip when `sym == "" || (snap != nil && !snap.servable(sym))`, write `:101`, returns `snap`); callers `marketdata_service.go:304` (`snap = s.markWarmIfServable(req.Symbol)` inside `if !req.GetStoredOnly()`), `:859` (`snap := s.markWarmIfServable(req.Symbols...)`), `:976` (`snap := s.markWarmIfServable(req.Symbols...)`).
- Readers: `warmSnapshot()` `:1219-1227` (pure copy of keys; stays); poller `StartWarmQuotePoller` `:1231-1270` copies keys inline at `:1254-1259` after the `ms <= 0` "paused" branch `:1246-1249`; bar ingester `ingestRecentBars` `:1420` `symbols := s.warmSnapshot()`; `classification_service.go:80-95` `classificationUniverse()` loops `s.warmSnapshot()` at `:82`, its only production caller `:246` `s.RefreshClassifications(ctx, s.classificationUniverse())`.
- Other delete sites (unchanged): `asset_servability.go:150-157` (first asset-set load) and `delisting.go:63-67` (`loadFlaggedSet`).
- Resolver precedent: `bar_hold.go:35-44` `resolveBarIngestBackoff(cfg intGetter) time.Duration` (`v := default; if cfg != nil { v = cfg.GetInt(key, default) }; if v <= 0 { return 0 }`), consts `bar_hold.go:8-11`; `bars_miss.go:16-27`. `intGetter` is declared `marketdata_service.go:144`; `budgetCfg intGetter` `:120`, assigned only when non-nil `:268-270`.
- Wiring registry: `scripts/config-wiring.json:110-111` map `services/xstockstrat-marketdata/internal/service/bar_hold.go:cfg` and `.../bars_miss.go:cfg` to `"marketdata"`; a read through the new file's `cfg` parameter is unattributed without its own entry.
- **Not found**: any timestamp on `warmSymbols`, any `warm_ttl` code, any warm-set gauge. No new metric is added (D-5).

**Lands with**: `Step 1, Step 3`

**TDD**: `red-green required` (paired tests are Step 3; the RED is Step 3's prune/stamp assertions failing to compile or fail before this step)

**Covers**: —

**Instructions**:
1. `warm_ttl.go` (package `service`): `const warmTTLKey = "stream.warm_ttl_ms"`, `const defaultWarmTTLMs int64 = 86400000`, and a plain third copy of the sibling resolvers (D-8; do not factor a shared helper, do not edit the two existing resolvers): `func resolveWarmTTL(cfg intGetter) time.Duration` — `v := defaultWarmTTLMs; if cfg != nil { v = cfg.GetInt(warmTTLKey, defaultWarmTTLMs) }; if v <= 0 { return 0 }; return time.Duration(v) * time.Millisecond`. Comment (<= 2 lines): `<= 0` means pruning off, not "use the default". The parameter must be named `cfg` (the receivers entry below keys on it).
2. `scripts/config-wiring.json`: add `"services/xstockstrat-marketdata/internal/service/warm_ttl.go:cfg": "marketdata"` next to the `bar_hold.go:cfg` / `bars_miss.go:cfg` entries, in the same alphabetical position.
3. `marketdata_service.go:54` and `:256`: `warmSymbols map[string]time.Time` / `make(map[string]time.Time)`; update the field comment to say the value is the last-marked time.
4. `markWarm(symbol string) bool`: keep the empty-symbol return (returns `false`); under `warmMu` read `_, had := s.warmSymbols[symbol]`, set `s.warmSymbols[symbol] = time.Now()`, return `!had` (true = newly inserted; the caller reads it in Step 4). It stays **ungated** (MARKETDATA-16) and never consults `barHold`.
5. `asset_servability.go` `markWarmIfServable(symbols ...string) (*assetSet, bool)`: take `now := time.Now()` once under the lock; for each servable symbol set `s.warmSymbols[sym] = now`; the bool is true when any symbol was newly inserted. Update the three call sites: `:304` -> `snap, _ = s.markWarmIfServable(req.Symbol)`; `:859` and `:976` -> `snap, _ := s.markWarmIfServable(req.Symbols...)`. (Design Chosen Approach 3 mandates the second return on both writers; no GetBars/BatchGetLatestPrice caller consumes it, which impl-review may flag as unused surface; it is kept to follow design.md.) Keep the substring `s.markWarmIfServable(req.Symbol)` in `GetBars` verbatim: pinned by `marketdata_service_test.go:1260,1302,1308`.
6. `pruneAndSnapshotWarm(now time.Time) ([]string, int)` next to `warmSnapshot` (`:1219`): `ttl := resolveWarmTTL(s.budgetCfg)` **before** `s.warmMu.Lock()`; under the lock iterate; when `ttl > 0 && now.Sub(at) > ttl` delete and count, else append the key; return survivors and the pruned count. Strictly greater: an entry exactly TTL old stays. `warmSnapshot()` stays a pure read (C-18, R-4); keep its comment accurate. A zero-time entry (never stamped) is older than any TTL and is pruned when TTL > 0.
7. Callers (each logs only when `pruned > 0`, `slog.InfoContext(ctx, "warm set pruned", "caller", "<warm_poller|bar_ingester|classification>", "pruned", pruned)`; no new metric, D-5/D-9):
   - `StartWarmQuotePoller`: replace the inline key copy at `:1254-1259` with `symbols, pruned := s.pruneAndSnapshotWarm(time.Now())` (inside the existing `ms > 0` path, after the `paused` branch; the `idle` and `warm_quote` tick logging and the `fetchCtx` deadline stay exactly as they are, feature 347 `@AC-32`).
   - `ingestRecentBars` `:1420`: `symbols, pruned := s.pruneAndSnapshotWarm(time.Now())`, then the log, before the `len(symbols) == 0` return.
   - `classificationUniverse(ctx context.Context)`: use `s.pruneAndSnapshotWarm(time.Now())` for the warm part (RPC-demand union unchanged, FR-2); update the production caller `:246` to `s.classificationUniverse(ctx)`.
   - A paused poller (`warm_interval_ms <= 0`) still prunes through the other two callers (R-2); there is no new goroutine or ticker (R-1).
8. Do not touch `barHold`, `planBarRequest` (`bar_hold.go:47-62`), `asset_servability.go:150-157` or `delisting.go:63-67`.

**Verification**:
```
cd services/xstockstrat-marketdata && GOWORK=off go build ./... && GOWORK=off go vet ./internal/service/
cd services/xstockstrat-marketdata && GOWORK=off golangci-lint run --modules-download-mode=mod
grep -n "pruneAndSnapshotWarm\|resolveWarmTTL" services/xstockstrat-marketdata/internal/service/marketdata_service.go services/xstockstrat-marketdata/internal/service/classification_service.go services/xstockstrat-marketdata/internal/service/warm_ttl.go
grep -n "struct{}" services/xstockstrat-marketdata/internal/service/marketdata_service.go | grep -n "warmSymbols"   # must print nothing
```
(`go vet` of the test files, and the full test run, belong to the unit with Step 3; run both steps' verification together.)

---

### Step 3 — test: warm-set TTL core, `warmSetAt` migration, log and 291 composition pins

**Status**: `done`
**Service**: `xstockstrat-marketdata`
**Files**:
- `services/xstockstrat-marketdata/internal/service/warm_ttl_test.go` — create
- `services/xstockstrat-marketdata/internal/service/marketdata_service_test.go` — modify (define `warmSetAt`; replace every `struct{}{}` warm-set seed; two-value `markWarmIfServable`)
- `services/xstockstrat-marketdata/internal/service/bar_hold_test.go` — modify (`:452`, `:723-725`)
- `services/xstockstrat-marketdata/internal/service/asset_servability_test.go` — modify (`:54`, `:195`)
- `services/xstockstrat-marketdata/internal/service/delisting_test.go` — modify only if a `struct{}{}` warm seed or `warmSymbols` literal exists (grep at execute time; `:549,:615,:616,:643` call `markWarm` as statements and compile unchanged)
- `services/xstockstrat-marketdata/internal/service/classification_service_test.go` — modify (`:115,:160,:166` -> `classificationUniverse(context.Background())`)

**Reviewers**: `xstockstrat-marketdata` service owner — OHLCV ingestion integrity, TimescaleDB hypertable partitioning, Alpaca feed idempotency

**Codebase Evidence**:
- Seed sites (grep `warmSymbols` in `*_test.go`): `asset_servability_test.go:54` (`newAssetSvc`), `:90` (`isWarm`, reads `svc.warmSymbols[sym]`, compiles unchanged); `bar_hold_test.go:452` (`s.warmSymbols = map[string]struct{}{}`), `:723-725` (loop `svc.warmSymbols[sym] = struct{}{}` for the poller test); `marketdata_service_test.go:1231` (`TestMarkWarmFeedsIngestSet`), `:1572,:1617,:1656,:1695,:1724,:1753,:1797,:1828,:1999,:2037,:2072,:2232,:2885,:3890,:4076` (`newQuoteSvc`), `:4700,:4734,:4750,:4810,:5215,:5229,:5256,:5481` (`newAssetQuoteSvc`), `:5645,:5671,:5877,:5887`, `:6332` (`warmSymbols: map[string]struct{}{"AAA": {}, "BBB": {}, "CCC": {}}`, poller test with nil `budgetCfg`: a zero-time seed would now be pruned, which is why every seed needs `warmSetAt`); `:5210` `warmCount` reads `len(svc.warmSymbols)`.
- Return-shape call sites of `markWarmIfServable` in tests: `asset_servability_test.go:195` (`if snap := svc.markWarmIfServable(testdata.Bossy); snap != nil`), `marketdata_service_test.go:5219` and `:5230` (`got := svc.markWarmIfServable(...)`).
- Source-pin tests that must stay green: `marketdata_service_test.go:1260-1265` (GetBars calls `s.markWarmIfServable(req.Symbol)`, never `s.markWarm(`), `:5461` (`GetLatestQuote`/`GetLatestPrice` contain `s.markWarm(symbol)` and no `markWarmIfServable(`).
- Fakes reused: `fakeCfg{ints}` `marketdata_service_test.go:290` (panics on a prefixed key via `rejectPrefixed`, so the relative key is enforced), `installWarmLogRecorder` `:5559`, `warmQuotes`/`perSymbolQuoteSource` `:5594-5614`, `f347IntervalWatcher`; bar-hold rig `newBarHoldService`, `runCycles`, `isHeld`, `requireRequested`, `newRecordingBarsSource`, `bhSymbols`, `bhLive`, `bhDMs` (`bar_hold_test.go:27-164`); `isWarm` (`asset_servability_test.go:86-91`), `mustRefresh`.
- C-13: `warmSetAt` has consumers in four files of one package; it is defined once (in `marketdata_service_test.go`). Per-test literals (symbol strings, ages) are single-consumer and stay inline.

**Lands with**: `Step 1, Step 2`

**TDD**: `red-green required`

**Covers**: `AC-1, AC-2, AC-4, AC-5, AC-6, AC-7, AC-9, AC-10`

**Instructions**:
1. Define in `marketdata_service_test.go` the single helper `func warmSetAt(now time.Time, syms ...string) map[string]time.Time` (every listed symbol stamped `now`; no syms returns an empty non-nil map). Replace **every** `map[string]struct{}{}`/`make(map[string]struct{})` warm-set seed and every `warmSymbols[sym] = struct{}{}` write with `warmSetAt(time.Now(), ...)` (an empty literal becomes `warmSetAt(time.Now())`). At `:6332` seed `warmSetAt(time.Now(), "AAA", "BBB", "CCC")`; at `bar_hold_test.go:723-725` seed the same way instead of the loop. Edit the three two-value `markWarmIfServable` call sites and the three `classificationUniverse` call sites.
2. New `warm_ttl_test.go` (package `service`; `now := time.Now()` inside each test; the TTL config is `&fakeCfg{ints: map[string]int64{warmTTLKey: 86400000}}` assigned to `budgetCfg`):
   - **AC-1** `AAPL` seeded `now.Add(-25*time.Hour)`; **presence before prune** (`warmSnapshot()` contains it), then `pruneAndSnapshotWarm(now)`: pruned count 1, not in `warmSymbols`, not in the returned list; then run one `StartWarmQuotePoller` tick (the `f347IntervalWatcher` pattern at `:6332`) and one `ingestRecentBars` cycle with recording sources and assert neither requested `AAPL` while a fresh symbol was requested.
   - **AC-2** `MSFT` seeded `now.Add(-30*time.Hour)`, then the real writer `svc.markWarm("MSFT")` (stamps `time.Now()`), prune at `time.Now()`: still warm. Boundary pin: an entry exactly `TTL` old is kept, `TTL+1ms` is pruned.
   - **AC-6** same shape through `markWarmIfServable("NVDA")` (servable under a nil snapshot and under a loaded set).
   - **AC-4** TTL `0` and TTL `-5`: `AAPL` seeded `now.Add(-30*24*time.Hour)` is kept, pruned count 0. Nil `budgetCfg` uses the 24 h default: `TestPruneZeroTimeEntryUnderNilCfg` — a `time.Time{}` entry is pruned (D-4 guard that keeps `warmSetAt` honest).
   - **AC-5** TTL `0`, `AAPL` seeded 2 h old, prune keeps it; mutate the same `fakeCfg` map to `3600000`; the next prune removes it, no restart.
   - **AC-9 (marketdata half)** TTL `1000` with `warm_interval_ms` `30000`: a symbol pruned between cycles is re-warmed by `markWarm` and appears in the next `pruneAndSnapshotWarm` snapshot.
   - **AC-7** `AAPL` pruned from the warm set, then `markClassDemand("AAPL")` (`classification_service.go:67`): `classificationUniverse(ctx)` contains it through RPC demand; a second pruned symbol with no demand is absent (presence-before-prune asserted first).
   - **AC-10** `DEAD` held by the bar-ingest back-off (`newBarHoldService(3600000)`, cycles via `runCycles` until `isHeld(s, "DEAD")`), last marked 25 h ago: prune removes it from the warm set, then `s.markWarmIfServable("DEAD")` (the writer `GetBars` uses) puts it back. **291 `@AC-12` composition pin (D-7):** with the warm list pruned down to only the held `DEAD` (live symbols stale, `DEAD` fresh), `planBarRequest` keeps the hold (`isHeld` true) and no new "holding" WARN is recorded; the prune itself never touches `barHold`.
   - **Log pins (D-9):** a prune with `pruned > 0` emits exactly one `warm set pruned` record with `caller` and `pruned` attributes from each of the three callers (use `installWarmLogRecorder`); `pruned == 0` emits none.
   - **Writers:** `markWarm` returns true on first insert and false on re-mark and on `""`; `markWarmIfServable` returns true only when a symbol was newly inserted.
   - **Resolver table** (copy the shape of `bar_hold_test.go:573-576`): absent key -> 24 h, `0` -> 0, `-5` -> 0, `86400000` -> 24 h, `604800000` -> 168 h.
   - **Seed/reader agreement pin:** `TestResolveWarmTTL_SeededValue` asserts `defaultWarmTTLMs == 86400000` and that `resolveWarmTTL(&fakeCfg{ints: {warmTTLKey: 86400000}})` equals `resolveWarmTTL(nil)` (seeded value and code default resolve identically); the seed value itself is pinned config-side by Step 7's `SEEDED = 86400000`. No Go test reads the migration file (cross-service file read rejected).
3. RED evidence for `/sdd-execute`: before Step 2 the new file fails to compile (`pruneAndSnapshotWarm`, `resolveWarmTTL` undefined); after, all pass. AC ids appear in test names (`_AC1_`, ...).

**Verification**:
```
cd services/xstockstrat-marketdata && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && GOWORK=off go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:"
go tool cover -func=coverage.out | grep "^total:" | awk '{gsub("%","",$3); exit !($3+0 >= 40)}'   # CI gate: marketdata coverage_threshold 40 (ci.yml matrix)
cd services/xstockstrat-marketdata && GOWORK=off golangci-lint run --modules-download-mode=mod
# D-4 exit check: no struct{}{} warm-set seed remains in the four test files (expect exit 1 = no match)
grep -nE "warmSymbols(:|\[| =).*struct\{\}" services/xstockstrat-marketdata/internal/service/*_test.go; test $? -eq 1
grep -rn "warmSetAt" services/xstockstrat-marketdata/internal/service/*_test.go | grep -c "func warmSetAt"   # must print 1 (single declaration)
```
New logic is in the `service` package, which the CI coverage measurement excludes: the CI threshold for marketdata is 40% total (`ci.yml` matrix `coverage_threshold: 40`), asserted by the `awk` check above and met by other packages; no per-package threshold applies, and the behavioral gate is the test run itself.

---

### Step 4 — service: a newly inserted warm symbol is read cold (`GetLatestQuote`, `GetLatestQuotes`)

**Status**: `done`
**Service**: `xstockstrat-marketdata`
**Files**:
- `services/xstockstrat-marketdata/internal/service/marketdata_service.go` — modify (`GetLatestQuote`, `GetLatestQuotes`)

**Reviewers**: `xstockstrat-marketdata` service owner — OHLCV ingestion integrity, TimescaleDB hypertable partitioning, Alpaca feed idempotency

**Codebase Evidence**:
- `GetLatestQuote` `marketdata_service.go:653-678`: `s.markWarm(symbol)` `:655`; `since := s.quoteSince()` `:657`; `q, err := s.repo.GetLatestQuote(ctx, symbol, since)` `:658`, `if err == nil { return q, nil }`; the DB-miss fallback `:662-677` is the live fetch `src.GetLatestQuote` then `cacheQuote`. **No singleflight on the singular path** (the "existing cold-fetch" it reuses is that live fallback).
- `GetLatestQuotes` `:681-761`: `for _, sym := range symbols { s.markWarm(sym) }` `:684-686`; `warm, err = s.quoteStore.GetLatestQuotesBatch(ctx, symbols, since)` `:695-699` (nil `quoteStore` -> every symbol cold, `:690-693`); `cold` is every symbol absent from `warm` `:702-709`; the cold fetch goes through `s.quoteSingleflight.Do(key, ...)` `:712-745` and merges back into `warm` `:749-755`; `needClose` is cold symbols plus one-sided quotes `:704-708`.
- Cache window: `quoteSince()` `:1194-1196` (`quotes.latest_lookback_hours`, default 168 h): the stale cached quote left from before the prune is inside this window, which is the O-13 gap.
- Pins to keep: `marketdata_service_test.go:5461` (`s.markWarm(symbol)` substring in both `GetLatestQuote` and `GetLatestPrice`).

**Lands with**: `Step 5`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `GetLatestQuote`: `newlyWarm := s.markWarm(symbol)` (keep the exact substring `s.markWarm(symbol)`); compute `since`; wrap the cache read so it runs only when `!newlyWarm`: `if !newlyWarm { if q, err := s.repo.GetLatestQuote(ctx, symbol, since); err == nil { return q, nil } }`. A newly warmed symbol falls straight to the existing live fetch + `cacheQuote` block (a fresh quote, then cached again). The DB-miss behaviour for an already-warm symbol is unchanged. `GetLatestPrice` (`:798`) is not touched.
2. `GetLatestQuotes`: collect `fresh := map[string]bool{}` from the markWarm loop (`if s.markWarm(sym) { fresh[sym] = true }`). After `GetLatestQuotesBatch` returns, `delete(warm, sym)` for every `fresh` symbol so the existing `cold` computation, singleflight cold fetch, `needClose` and merge treat it as a cold miss. No other change: the `quoteSingleflight` key, the detached budget `resolveQuoteBatchBudget`, the partial-failure omission rule and `withMark` are untouched. Cost documented in the Step 9 note: one extra vendor fetch per re-warm, bounded by the prune rate; the same gap after a restart is closed too (path (a); path (b) is rejected).
3. Do not add a warm-add site or gate to either method; stored-only reads and `BatchGetLatestPrice` do not call these paths (feature 369 `@AC-44`).

**Verification**:
```
cd services/xstockstrat-marketdata && GOWORK=off go build ./... && GOWORK=off golangci-lint run --modules-download-mode=mod
grep -n "newlyWarm\|fresh\[" services/xstockstrat-marketdata/internal/service/marketdata_service.go
```
(Run with Step 5; the existing cache-hit tests are red until Step 5 seeds them.)

---

### Step 5 — test: re-warmed symbol takes the cold path; seed existing cache-hit tests

**Status**: `done`
**Service**: `xstockstrat-marketdata`
**Files**:
- `services/xstockstrat-marketdata/internal/service/warm_ttl_test.go` — modify (add AC-3 and AC-11 tests)
- `services/xstockstrat-marketdata/internal/service/marketdata_service_test.go` — modify (seed warm entries in the cache-hit `GetLatestQuotes` tests)

**Reviewers**: `xstockstrat-marketdata` service owner — OHLCV ingestion integrity, TimescaleDB hypertable partitioning, Alpaca feed idempotency

**Codebase Evidence**:
- Existing tests that serve a cached quote on a first read and therefore need `svc.warmSymbols = warmSetAt(time.Now(), <symbols>)` after Step 4: `TestGetLatestQuotes_AC2_WindowedWarmRead` (`marketdata_service_test.go:4114-4136`, store rows `AAPL`/`MSFT`), `TestGetLatestQuotes_AC8_PartialOnColdFailure` (`:4232-4245`, row `AAPL`), the table at `:4532-4537` (store rows), and `:4596-4599` (row `testdata.Msft`). Fixture constructors: `newQuoteSvc` `:4073`, `fakeQuoteStore{rows}` `:4046-4071`, `quoteAt` `:4109`, `guardedGetLatestQuotes` `:4084`. Tests with empty `rows` or a nil `quoteStore` (`:4190`, `:4204`, `:1563`, `:1609`, `:1582`) are all-cold already and need no change.
- AC-11 rig: `newAssetQuoteSvc` `:5477-5482` (a `fakeMultiSource` that serves `testdata.Forl` at ask 2.2 / bid 2.1, `assetQuoteSource` with `testdata.ServableAssets()`), `mustRefresh`, `isWarm`; the 282 `@AC-26` test `:5500-5521` is the precedent for pruned-then-rewarmed.
- AC-3 rig: `perSymbolQuoteSource` `:5594-5606` (`GetLatestQuote` served from `single`).
- `s.repo` is nil in unit tests and `GetLatestQuote` dereferences it only on the cache path: a newly warmed symbol must not touch it (the nil `repo` is itself the assertion).

**Lands with**: `Step 4`

**TDD**: `red-green required`

**Covers**: `AC-3, AC-11`

**Instructions**:
1. Seed the four existing cache-hit tests listed above with `warmSetAt(time.Now(), ...)` for their stored-row symbols so they keep proving a warm symbol is served from the cache; add one assertion per test that the symbol is still served from cache (fake multi source not asked for it).
2. **AC-3**: a service with `repo` nil, `quoteStore` nil, a `perSymbolQuoteSource` serving `AAPL`; seed `AAPL` stale (`now.Add(-25*time.Hour)`) and prune it; `GetLatestQuote(ctx, "AAPL")` returns the quote (no error, no `repo` call), `isWarm(svc, "AAPL")` is true, and the next `pruneAndSnapshotWarm(time.Now())` snapshot includes `AAPL`.
3. **AC-11**: `newAssetQuoteSvc()` + `mustRefresh(t, svc)`; install a `fakeQuoteStore` holding a **cached** `FORL` quote with a distinct price (for example ask 1.0 / bid 0.9, `quoteAt(testdata.Forl, time.Now().Add(-2*time.Hour))`) as `svc.quoteStore`; seed `FORL` `now.Add(-25*time.Hour)`, prune it (assert gone); `GetLatestQuotes(ctx, []string{testdata.Forl})` must (a) put `FORL` back in the warm set and in the next snapshot, (b) record a cold fetch (`fake.requested` equals `[[FORL]]`), and (c) return the **fresh** quote (ask 2.2), not the cached 1.0. Assertions stay marketdata-observable; "still valued" is a portfolio outcome and is not asserted here (O-14).
4. **Control**: a second call for the same symbol (already warm, same TTL window) serves the cached quote without a new cold fetch (`fake.requested` still length 1), pinning that only a re-insert is cold.
5. **Singular-path pin**: assert the `GetLatestQuote` source keeps `s.markWarm(symbol)` (the `:5461` pin passes unchanged) and that the `s.repo.GetLatestQuote(` call sits inside the `!newlyWarm` guard (a `funcBody` substring pin, same technique as `:1255-1265`).

**Verification**:
```
cd services/xstockstrat-marketdata && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && GOWORK=off go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:"
go tool cover -func=coverage.out | grep "^total:" | awk '{gsub("%","",$3); exit !($3+0 >= 40)}'   # CI gate: marketdata coverage_threshold 40
cd services/xstockstrat-marketdata && GOWORK=off golangci-lint run --modules-download-mode=mod
```
New logic is in the excluded `service` package; the only threshold is the CI 40% total asserted above.

---

### Step 6 — service: `SetConfig` bounds for `marketdata.stream.warm_ttl_ms`

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/src/grpc/configServiceImpl.ts` — modify

**Reviewers**: `xstockstrat-config` service owner — config key naming, environment / global-per-user scoping, WatchConfig stream stability

**Codebase Evidence**:
- Bounds table keyed by the FQN: `configServiceImpl.ts:168` `'marketdata.stream.bar_ingest_backoff_ms': { minValue: 0, maxValue: 86400000 },` with the feature-291 comment above it `:166-167`; `:171` `'marketdata.bars.miss_backoff_ms': { minValue: 0, maxValue: 21600000 },`.
- Config-key contract (C-05): namespace `marketdata`; key `stream.warm_ttl_ms` (namespace-relative); `value_type` int; code default `86400000` (`warm_ttl.go:defaultWarmTTLMs`, Step 2); reader `services/xstockstrat-marketdata/internal/service/warm_ttl.go:resolveWarmTTL`; seed migration `064_marketdata_warm_ttl` (Step 1); live mechanism: the Go `Watcher` (`WatchConfig`) read on each prune pass; `<= 0` disables pruning; bounds `[0, 604800000]`.

**Lands with**: —

**TDD**: `red-green required` (paired test Step 7)

**Covers**: —

**Instructions**:
1. Add `'marketdata.stream.warm_ttl_ms': { minValue: 0, maxValue: 604800000 },` after the `bar_ingest_backoff_ms` entry, preceded by a comment of at most 2 lines: feature 383 warm-set TTL, 0 is the documented off switch, the 7-day ceiling bounds how long an unread symbol keeps costing quote/bar upserts. Do not edit any other entry.

**Verification**:
```
cd services/xstockstrat-config && pnpm run lint && pnpm run build
grep -n "marketdata.stream.warm_ttl_ms" services/xstockstrat-config/src/grpc/configServiceImpl.ts
```

---

### Step 7 — test: bounds row, AC-9 short-TTL write, and seed-migration test

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/src/__tests__/setConfigScalarBounds.test.ts` — modify
- `services/xstockstrat-config/src/__tests__/warmTtlSeedMigration.test.ts` — create

**Reviewers**: `xstockstrat-config` service owner — config key naming, environment / global-per-user scoping, WatchConfig stream stability

**Codebase Evidence**:
- `setConfigScalarBounds.test.ts:296-297` comment listing feature numbers; `TIMEOUT_KEY_FORMS` `:299`; sibling rows `:313-314` (`{ ns: 'marketdata', key: 'stream.bar_ingest_backoff_ms', field: 'intVal', min: 0, max: 86400000 }`); the loop `:329-348` already asserts accept at `[min, max]` and reject at `min-1` / `max+1` with `INVALID_ARGUMENT` and a `[min, max]` message, and a later test refuses every former prefixed form `:350`.
- Seed-test model: `barsMissBackoffSeedMigration.test.ts` (read in full): `SUFFIX`, `KEY`, `ACTOR`, `SEEDED`, `BOUNDS`, `HEAD`, `CONFLICT`, `ROW` regex, `findOne`/`splitStatements` from `./migrationSql`; five tests (single INSERT, one global int row per environment, relative key, value inside bounds, single exact DELETE).

**Lands with**: —

**TDD**: `red-green required`

**Covers**: `AC-8, AC-9`

**Instructions**:
1. `setConfigScalarBounds.test.ts`: append the row `{ ns: 'marketdata', key: 'stream.warm_ttl_ms', field: 'intVal', min: 0, max: 604800000 }` after the `bar_ingest_backoff_ms` row and add `383` to the feature-number comment at `:296-297`. **AC-8**: the loop's reject case covers `604800001` (and `-1`). **AC-9**: add one `it('accepts a warm TTL shorter than the poll interval (1000 ms)')` that writes `intVal: 1000` for `marketdata`/`stream.warm_ttl_ms` and asserts no error and an INSERT reached.
2. `warmTtlSeedMigration.test.ts`: copy the `barsMissBackoffSeedMigration.test.ts` structure with `SUFFIX = '_marketdata_warm_ttl'`, `KEY = 'stream.warm_ttl_ms'`, `ACTOR = 'system:config-migration-feature-marketdata-warm-set-ttl-prune'`, `SEEDED = 86400000`, `BOUNDS = { min: 0, max: 604800000 }`; same five assertions (the stored key must not contain the `marketdata.` prefix).
3. The seed test asserts a Step 1 artifact and is green on its own; this step's RED is the new bounds row and the AC-9 write failing before Step 6.

**Verification**:
```
cd services/xstockstrat-config && pnpm run lint && pnpm run test:coverage
```
The script enforces the 40% line threshold (`c8 --check-coverage --lines 40`).

---

### Step 8 — config: reader-catalog row for `marketdata.stream.warm_ttl_ms`

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `scripts/config-heal/catalog.tsv` — modify (one appended tab-separated row)

**Reviewers**: `xstockstrat-config` service owner — config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability

**Codebase Evidence**:
- Header `scripts/config-heal/catalog.tsv:1` = `namespace key match value_type code_default description consuming_service is_secret reader readers_disagree` (tab-separated); precedent row `:151` = `marketdata	marketdata.stream.warm_interval_ms	exact	int	30000	<description>	xstockstrat-marketdata	false	services/xstockstrat-marketdata/internal/service/marketdata_service.go:StartWarmQuotePoller	false`.
- `grep -c "bar_ingest_backoff_ms\|miss_backoff_ms\|delisting_confirmation" scripts/config-heal/catalog.tsv` -> `0`: the post-041 marketdata keys (291, 317, 352) carry **no** catalog row; the catalog is the 041 heal catalog (`check-config-wiring.mjs` loads it at `:527` and applies metadata/default-mismatch checks to catalog-read rows; last edited by feature 368). The row is added because the product spec and design Chosen Approach 4 require it; if Step 10's check shows the row produces a finding (default-mismatch, `readers-disagree`, or `--emit-heal-data` empty-description exit 2), keep the row only if the finding is fixed by correcting the row, otherwise remove it and log the deviation.

**Lands with**: —

**TDD**: `N/A (config: tab-separated catalog data)`

**Covers**: —

**Instructions**:
1. Append (or insert after the `warm_interval_ms` row at `:151`) one row: namespace `marketdata`, key `marketdata.stream.warm_ttl_ms` (FQN form, as in `:151`), match `exact`, value_type `int`, code_default `86400000`, a non-empty description stating a warm symbol not marked within this many ms is pruned from the warm set and a value `<= 0` disables pruning, consuming_service `xstockstrat-marketdata`, is_secret `false`, reader `services/xstockstrat-marketdata/internal/service/warm_ttl.go:resolveWarmTTL`, readers_disagree `false`. Tabs only; no trailing whitespace.
2. Do not edit `041_heal_config_keys_to_reader_catalog.up.sql` and do not add a `scripts/config-wiring.json` baseline entry (the seed and reader agree on the relative key, so no finding is expected).

**Verification**:
```
awk -F'\t' 'NR>1 && $2=="marketdata.stream.warm_ttl_ms" {print NF, $5, $9}' scripts/config-heal/catalog.tsv   # expect: 10 86400000 services/xstockstrat-marketdata/internal/service/warm_ttl.go:resolveWarmTTL
awk -F'\t' 'NR>1 && NF!=10' scripts/config-heal/catalog.tsv | head -1   # expect no output
node scripts/check-config-wiring.mjs --final --json | grep -c "warm_ttl_ms"   # expect 0 findings naming the key (STALE-STORED is cleared in Step 10)
```

---

### Step 9 — docs: marketdata CLAUDE.md row, config-governance log, findings row

**Status**: `done`
**Service**: `docs/`
**Files**:
- `services/xstockstrat-marketdata/CLAUDE.md` — modify (§ Config Keys Consumed row)
- `docs/patterns/config-governance.md` — modify (registered-keys log entry)
- `services/xstockstrat-marketdata/docs/context-constitution-findings.md` — modify (the "warm set only grows" row)

**Reviewers**: none

**Codebase Evidence**:
- `services/xstockstrat-marketdata/CLAUDE.md:51` (`stream.warm_interval_ms` row), `:55` (`stream.bar_ingest_backoff_ms`), `:56` (`bars.miss_backoff_ms`), all in `## Config Keys Consumed` (`:35`); the row format is `| key | type | default | description |`.
- `docs/patterns/config-governance.md:488-499` feature 291 log entry (heading `### feature 291 — ...`, seed/bounds paragraph, then a `| Key | Type | Default | Bounds | Notes |` table); the log is not chronological (`:1211` ff. are older features).
- `services/xstockstrat-marketdata/docs/context-constitution-findings.md:30` row "The warm set only grows between restarts, and since feature 325 ..." names the follow-up `marketdata-warm-set-ttl-prune (not yet numbered)`.

**Lands with**: —

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. `services/xstockstrat-marketdata/CLAUDE.md`: add a `stream.warm_ttl_ms` row after `stream.bar_ingest_backoff_ms` (`:55`): int, `86400000`, feature 383 — a warm symbol not marked by `markWarm`/`markWarmIfServable` within this many ms is pruned by `pruneAndSnapshotWarm` (run by the warm poller, bar ingester and classification refresh; stored-only reads do not mark); read live, `<= 0` disables pruning (not "use the default"); bounds `[0, 604800000]`; a pruned symbol is re-warmed by its next read, and a re-inserted symbol is read cold in `GetLatestQuote`/`GetLatestQuotes` (one extra vendor fetch per re-warm); the prune never touches `barHold`; if the poller, bar ingester and classification refresh are all paused nothing prunes (harmless). Keep to one table row.
2. `docs/patterns/config-governance.md`: add a `### feature 383 — marketdata-warm-set-ttl-prune (`xstockstrat-marketdata` / `xstockstrat-config`)` entry after the feature 291 section: bounds entry in `configServiceImpl.ts`, seeded by `064_marketdata_warm_ttl` (staging + production, global, int `86400000`, relative key), no `scripts/config-wiring.json` baseline entry, key table row (`[0,604800000]`, `<= 0` disables).
3. `context-constitution-findings.md:30`: mark the row resolved by feature 383 (TTL prune with the `stream.warm_ttl_ms` default 24 h) and keep the historical cost figures; do not delete the row.
4. Do not edit root `CLAUDE.md`.

**Verification**:
```
grep -n "stream.warm_ttl_ms" services/xstockstrat-marketdata/CLAUDE.md docs/patterns/config-governance.md
grep -n "383" services/xstockstrat-marketdata/docs/context-constitution-findings.md docs/patterns/config-governance.md
```

---

### Step 10 — test: final gate (config-wiring branch vs merge-base, stored baseline, 064 re-verification, dry-reviewer)

**Status**: `blocked`
**Service**: `xstockstrat-config`
**Files**:
- `scripts/config-wiring-stored.json` — modify (regenerated by the generator; never hand-edited)

**Reviewers**: `xstockstrat-config` service owner — config key naming, environment / global-per-user scoping, WatchConfig stream stability

**Codebase Evidence**:
- `scripts/check-config-wiring.mjs:715-718` `freshness()` emits `STALE-STORED: scripts/config-wiring-stored.json inputs_sha256 does not match the config migrations` (fail) whenever `storedInputsSha256(root)` differs, which a new `064` file always causes; the hash covers the config migrations plus `scripts/config-wiring-stored.py` and `scripts/scratch_db.py` (`:226-233`). The stored file currently has `inputs_sha256` at `scripts/config-wiring-stored.json:5692` and the sibling rows `stream.warm_interval_ms` at `:4036` and `:4048` (staging/production).
- Generator: `scripts/config-wiring-stored.py` ("Needs DATABASE_URL (it creates and drops a scratch DB), psql, migrate"); `scripts/scratch_db.py` "Needs psql and migrate on PATH". In the spec-authoring session `psql` was present and `migrate` was **not** on PATH, so regeneration is **Not verified here** and may need an operator-provided scratch Postgres at execute time; CI job `config-wiring-stored` (path filters `ci.yml:200-209`) is the authoritative regenerate-and-compare.
- Baseline today: `node scripts/check-config-wiring.mjs --final --json` on this tree exits 0 with two `REPORTED` (non-failing) results, `readers-disagree` for `fundsignal_loop.py` and `trading.go`.
- Config suites sensitive to a new seed (`fails.md` ~`:4122`, assertions run against the final migrated state): `scripts/migration-assertions/config-*.sql`, `scripts/migration-rerun.py` (counts `config.config_values` before/after a rerun, relative compare).

**Lands with**: —

**TDD**: `N/A (gate: no production code; the regenerated baseline is data)`

**Covers**: —

**Instructions**:
1. **Migration 064 re-verification (D-10):** `git ls-tree --name-only origin/main-dev services/xstockstrat-config/migrations/` and `git ls-tree --name-only HEAD services/xstockstrat-config/migrations/` — `064_marketdata_warm_ttl.{up,down}.sql` exist on the branch and no other `064_*` exists on `origin/main-dev` or any other open branch (`git ls-tree` per remote ref after `git fetch origin`); if another `064_` landed, renumber Step 1's files, the seed test's `SUFFIX` and every doc reference, and re-run.
2. **Config-wiring, branch vs merge-base, raw findings diff:** run `node scripts/check-config-wiring.mjs --final --json` on the branch tree, and on the merge-base exported with `git archive $(git merge-base HEAD origin/main-dev) | tar -x -C <scratch-dir>` (pass `--root <scratch-dir>`); diff the two `results[].line` lists. The only allowed delta is a cleared or unchanged `STALE-STORED`; any new finding naming `stream.warm_ttl_ms` (read-unseeded, seeded-unread, default-mismatch, metadata-missing, readers-disagree) is a defect to fix in Steps 2, 6 or 8, not to suppress.
3. **Regenerate `scripts/config-wiring-stored.json`:** `DATABASE_URL=<scratch postgres> python3 scripts/config-wiring-stored.py scripts/config-wiring-stored.json`. Expected diff: a new `inputs_sha256` and exactly two new rows (`stream.warm_ttl_ms`, namespace `marketdata`, `file` `064_marketdata_warm_ttl.up.sql`, `environment` production and staging, `default_value` `86400000`). If `migrate`/a scratch Postgres is unavailable, stop at an operator checkpoint and record in the Deviation Log that CI's `config-wiring-stored` job is the proof; do not hand-edit the JSON.
4. Re-run the config migration-related tests after the new seed: `cd services/xstockstrat-config && pnpm run test`, and read `scripts/migration-assertions/config-*.sql` for any absolute `count(*)` of `config.config_values` that 064 would break.
5. Run the `dry-reviewer` subagent over the feature diff (`git diff origin/main-dev...HEAD`) and resolve findings; the third `resolveWarmTTL` copy is the recorded D-8 decision (jscpd `minTokens 100`, `.jscpd.json:4`) and is expected to pass.
6. Re-run the D-4 exit check from Step 3 and the marketdata test run.

**Verification**:
```
git ls-tree --name-only HEAD services/xstockstrat-config/migrations/ | grep -c "064_marketdata_warm_ttl"   # expect 2
node scripts/check-config-wiring.mjs --final --json | grep -c '"fail": true'   # expect 0
cd services/xstockstrat-config && pnpm run lint && pnpm run test:coverage
cd services/xstockstrat-marketdata && GOWORK=off go test ./... -race -count=1
grep -nE "warmSymbols(:|\[| =).*struct\{\}" services/xstockstrat-marketdata/internal/service/*_test.go; test $? -eq 1
```

---

## Deviation Log

### Deviation: Step 8 — config: reader-catalog row for `marketdata.stream.warm_ttl_ms`
**Spec said**: Verification line 3 — `node scripts/check-config-wiring.mjs --final --json | grep -c "warm_ttl_ms"   # expect 0 findings naming the key (STALE-STORED is cleared in Step 10)`.
**Actual**: the catalog row was added as specified and checks 1-2 pass (10 fields, `86400000`, reader path). Check 3 cannot pass yet: `--final` reports `read-unseeded` for `warm_ttl.go:stream.warm_ttl_ms` and `STALE-STORED`, both of which exist identically without the catalog row (diff of the two `--json` result lists is empty) and both clear only when `scripts/config-wiring-stored.json` is regenerated.
**Reason**: regenerating the baseline needs a scratch Postgres and `migrate`; sdd-execute never starts a database. Operator decision 2026-12-01 (blocker answer "Commit Step 8; you regenerate the baseline"): commit Step 8 now; the baseline regeneration (spec Step 10 instruction 3) is deferred to the operator, named follow-up: run `DATABASE_URL=<scratch pg> python3 scripts/config-wiring-stored.py scripts/config-wiring-stored.json` on a machine with Postgres, commit the file to `feature/marketdata-warm-set-ttl-prune` before merge. Until then CI's config-wiring checks (`--final`, `config-wiring-stored`) stay red on the integration PR.
**Disposition**: CI-equivalent fallback not available; operator-owned follow-up.

### Deviation: Step 10 — final gate (baseline regeneration)
**Spec said**: instruction 3 — `DATABASE_URL=<scratch postgres> python3 scripts/config-wiring-stored.py scripts/config-wiring-stored.json`; Verification `node scripts/check-config-wiring.mjs --final --json | grep -c '"fail": true'   # expect 0`.
**Actual**: instructions 1, 2, 4, 5, 6 were run and pass (see context.md); instruction 3 was not run, so `--final` still exits 1 with exactly two failing findings (`STALE-STORED` and `warm_ttl.go:stream.warm_ttl_ms:read-unseeded`), both present only on the branch and not at the merge-base.
**Reason**: regenerating needs a scratch Postgres and `migrate`; sdd-execute never starts a database (operator decision 2026-12-01 at the up-front confirm and the Step 8 blocker). A non-zero `--final` blocks the `code-completed` flip and the integration PR (F-09), so Step 10 is `blocked` pending the operator running the command on a machine with Postgres and committing `scripts/config-wiring-stored.json` to `feature/marketdata-warm-set-ttl-prune`.
**Disposition**: blocked on operator; resume with `/sdd-execute marketdata-warm-set-ttl-prune sequential` after the commit.
