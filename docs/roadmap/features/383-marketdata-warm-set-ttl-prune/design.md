# Design: marketdata-warm-set-ttl-prune

**Created**: 2026-12-01
**Rounds**: 4 (full; termination: approved)
**Approved by**: user @ 2026-12-01 (operator approval at the design gate, Floor clear)
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

Internal-only change (consumer surface None, C-14): no proto, no marketdata schema migration, no UI or agent tool change. Settled decisions are `D-1` to `D-10` in debate.md; the operator gate lines A to D (context.md, 2026-12-01) fix the four open choices.

1. **State.** `warmSymbols` becomes `map[string]time.Time` (last-marked time) at `services/xstockstrat-marketdata/internal/service/marketdata_service.go:54` (recon.md Codebase Map; init `:256`). `markWarm` (`marketdata_service.go:1208`, ungated, callers `:655`, `:685`, `:798`) and `markWarmIfServable` (`internal/service/asset_servability.go:93`, write at `:101`, callers `marketdata_service.go:304`, `:859`, `:976`) stamp the time on every mark. All four stamp and compare sites use ONE clock source (`time.Now`, or one shared seam also used by `pruneAndSnapshotWarm(now)` and the `warmSetAt` test helper), so AC-2 and AC-6 cannot pass because two clocks differ (O-17). Existing delete sites are unchanged: `asset_servability.go:150-157`, `delisting.go:63-67`.
2. **Prune.** `pruneAndSnapshotWarm(now)` replaces the read path of `warmSnapshot()` (`marketdata_service.go:1219`) and returns the snapshot plus a pruned count; a pure `warmSnapshot()` stays for observers and tests (C-18, R-4). `resolveWarmTTL(s.budgetCfg)` runs before `warmMu` is taken; `<= 0` means off. It is a plain third copy of the resolvers at `internal/service/bar_hold.go:35-44` and `bars_miss.go:16-27` (D-8, R-7, R-8). Callers: the warm poller (`marketdata_service.go:1254-1259`, which copies keys inline today and must change with the map type), the bar ingester (`:1420`) and `classificationUniverse` (`classification_service.go:82`). No new goroutine or ticker (R-1), and a paused poller (`warm_interval_ms <= 0`, `:1245`) still prunes through the other two callers (R-2). The prune never touches `barHold` (`marketdata_service.go:55`); `planBarRequest` (`bar_hold.go:47-62`) clears holds for unlisted symbols. Callers log via `slog.InfoContext` with a caller attribute only when `pruned > 0` (D-5, D-9). No new metric.
3. **Quote freshness (gate line C, path (a), closes O-13).** `markWarm` and `markWarmIfServable` return whether they inserted a new entry. `GetLatestQuote` (`marketdata_service.go:655-660`) and `GetLatestQuotes` (`:684-697`) treat a newly inserted symbol as cold and use the existing cold-fetch plus singleflight path, so a re-warmed symbol is not served the cached quote left from before the prune (the cache window is `quoteSince`, `:1194-1195`, default 168 h). Cost: one extra vendor fetch per re-warm, bounded by the prune rate; the same gap after a restart is closed too. Path (b), documented staleness, is rejected.
4. **Config.** Migration `services/xstockstrat-config/migrations/064_marketdata_warm_ttl.{up,down}.sql` seeds `stream.warm_ttl_ms` (int, default **86400000**, namespace-relative key, staging and production rows, per `054_marketdata_delisting_confirmation_days.up.sql:4-13`). Bounds `[0, 604800000]` go in `configServiceImpl.ts:168` (FQN key form) with a row in `setConfigScalarBounds.test.ts` (`:299`, `:313`), a seed test modelled on `barIngestBackoffSeedMigration.test.ts`, a `scripts/config-heal/catalog.tsv` row (precedent `:151`) and a marketdata `CLAUDE.md` row (precedent `:51`). The seed, the code const and the CLAUDE.md row all use 86400000; the 93600000 offer (D-10) is declined.
5. **Tests (D-4, D-10).** One `warmSetAt(now, syms...)` helper replaces every `struct{}{}` warm-set seed in `marketdata_service_test.go`, `bar_hold_test.go`, `asset_servability_test.go` and `delisting_test.go`, with a grep exit check that none remain. A guard test shows a zero-time entry under a nil `budgetCfg` is pruned. Absence assertions are preceded by presence-before-prune assertions. A test pins 291 `@AC-12` composition: the pruned list leaves only a held DEAD symbol and its hold survives. AC-11's Then covers only marketdata-observable facts (symbol back in the warm set, fresh cold-fetched quote); "still valued" is a portfolio outcome and is not asserted in marketdata (O-14). The final gate step runs `scripts/check-config-wiring.mjs --final --json` on the branch and its merge-base with a raw-findings diff, re-verifies migration 064 via `git ls-tree`, and runs dry-reviewer.
6. **Acceptance and promotion.** 383's `acceptance.feature` gains AC-10 (`# Amends 291 @AC-6`, Given `stream.bar_ingest_backoff_ms` 3600000) and AC-11 (`# Amends 282 @AC-17`, cross-service, anchored on `markWarm`). Both reach the durable suites only through scenario-promoter; no promoted suite is hand-edited and the 291 file text stays unmodified (D-6, R-6).

## Rejected Alternatives

- `R-1` Dedicated prune ticker goroutine — rejected because it adds main.go wiring and a cadence the spec does not need; the shared read path gives the same coverage.
- `R-2` Prune only on the warm-poller tick — rejected because a paused poller (`warm_interval_ms <= 0`) would leave stale symbols for the bar ingester.
- `R-3` Exempt held symbols from pruning — rejected because dead, unread symbols would stay warm forever, defeating the O-5 bound from feature 325.
- `R-4` Prune inside a function still named `warmSnapshot` — rejected because the read-only name hides a delete (C-18); renamed to `pruneAndSnapshotWarm`.
- `R-5` Parallel last-marked map beside the set — rejected because two structures must be kept in sync and every delete site would need a second delete.
- `R-6` Hand-edit the promoted 291 `@AC-6` or insert a 383 amend comment into platform.feature's 352 section — rejected because verbatim promoted suites are never hand-edited (fails.md:4003-4006); amendments land through promotion of new 383 scenarios.
- `R-7` Private `resolveMsOrOff` helper with a single caller — rejected because the jscpd premise is false (minTokens 100 vs a body of about 40 tokens); it adds speculative generality and leaves two uncovered copies.
- `R-8` Fold all three resolvers onto one helper in this diff — rejected because it is out of scope (behaviour 3) and no gate requires it; logged as a follow-up.
- `R-9` Close O-2/O-3 as EXTEND with a non-gating courtesy operator acknowledgement, or let the orchestrator rule the label alone — rejected because feature 352 recorded the same kind of edit to 282 `@AC-17` as a signed C-16 CHANGE (352 context.md:28, :77; platform.feature:2715); C-16 sign-off is a recorded gate no agent can make non-gating.
- `R-10` Have the asset-set refresh re-stamp held or valued symbols to keep 282 `@AC-17` literally true — rejected because it is the held-symbol exemption under another name (R-3), needs portfolio holdings knowledge in marketdata, and defeats the feature-325 O-5 bound.
- `R-11` Tighten `since` for re-warmed symbols (per-symbol lookback) instead of the cold-on-reinsert path — rejected because `GetLatestQuotesBatch` has no per-symbol since, so the change is larger than path (a) for the same effect.
- `R-12` Treat FR-3 "no error" or AC-3 "carries a quote" as covering quote staleness after a prune — rejected because both assert presence only, not age; staleness needed an explicit path (a) or an operator-signed path (b).

## Open Risks

- [ ] Wide test migration (36 `warmSymbols` uses in `marketdata_service_test.go` plus three other test files); jscpd skips tests, so the grep exit check is the only backstop — to be addressed at the `warmSetAt` migration step and the final gate of /sdd-spec.
- [ ] Migration 064 and the config-wiring baseline (`scripts/config-wiring-stored.json:4036,:4048`) are unverified until the D-10 gate steps run — to be addressed at the final gate step.
- [ ] O-16: scenario-promoter routing of the cross-service AC-11 to platform.feature is unverified; if not automatic, record an explicit integration step, never a hand-edit — to be confirmed in /sdd-spec before the integration step.
- [ ] O-17: the single clock source for `markWarm`, `markWarmIfServable`, `pruneAndSnapshotWarm(now)` and `warmSetAt` must be named in the impl-spec — to be addressed at the state-change step.
- [ ] Path (a) changes the signatures of two writers and adds one cold vendor fetch per re-warm (vendor budget, `quotes.batch_timeout_ms`); needs a test for the cold path on re-insert — to be addressed at the read-path step.
- [ ] The 24h TTL sits on the boundary of a once-daily refresh (a symbol can be pruned minutes before its read, costing a cold fetch and possibly its dead-symbol hold); accepted by the operator (gate line D).
- [ ] If the warm poller, bar ingester and classification refresh are all paused, nothing prunes (harmless); document it in the marketdata CLAUDE.md row — to be addressed at the docs step.
- [ ] Follow-up, not this diff: fold `resolveWarmTTL`, `resolveBarIngestBackoff` and `resolveBarsMissBackoff` onto one helper (R-8).

## Constitution Rules Touched

- `C-01` — honored by: single-writer docs flow; code changes land only through /sdd-execute steps.
- `C-05` — honored by: the seeded key is namespace-relative with a migration (064), a bounds entry and a seed test.
- `C-08` — honored by: the debate register binds this design; no locked R-n or settled D-n is contradicted.
- `C-11` — honored by: assumptions surfaced as objections O-12 to O-17 and resolved or carried to Open Risks; the design-phase ledger touch is recorded in context.md.
- `C-15` — honored by: acceptance.feature carries AC-1 to AC-11 and AC-11's Then is limited to marketdata-observable assertions.
- `C-16` — honored by: the two CHANGEs below carry the operator sign-off; promotion goes through scenario-promoter only.
- `C-18` — honored by: the prune lives in a function named for the delete (`pruneAndSnapshotWarm`), with one clock source.
- `P-03` — honored by: the 24h default kept as specified; no invented values.
- `P-06` — honored by: the debate register and context.md record every decision and objection.
- `F-01` — honored by: no marketdata schema migration (only config seed migration 064).
- `F-06` — honored by: no pool change.
- `F-07` — honored by: checked, no breach.
- `PLAT-N1` — honored by: pruning is best-effort inside existing loops and never blocks or fails a request.

## Business Rules Touched (C-16)

- CHANGE `@AC-17 @FR-3 @feature-282 @feature-352` "A held offline unservable symbol stays valued and warm across later refreshes" (`docs/sdd/business-rules/platform.feature`) — a held symbol stays warm only while a read re-marks it within `stream.warm_ttl_ms`; signed off by user @ 2026-12-01 (context.md, operator gate line A, C-16). Amendment is carried by 383 AC-11 (`# Amends 282 @AC-17`) and promoted by scenario-promoter (D-6).
- CHANGE `@AC-6 @FR-5 @characterization @feature-291` "A held symbol stays in the warm set" (`services/xstockstrat-marketdata/acceptance/fix-marketdata-dead-symbol-ingest.feature`) — held symbols age out of the warm set after the TTL without a read; signed off by user @ 2026-12-01 (context.md, operator gate line B, C-16). Amendment is carried by 383 AC-10 (`# Amends 291 @AC-6`); the 291 file text is unmodified (D-6).
- PRESERVE `@AC-12 @FR-4 @feature-291` "A probes-only request creates no hold state and does not wipe a held symbol" (same 291 file) — not regressed by: the prune never touches `barHold`, and a pinning test shows a held DEAD symbol's hold survives when the pruned list leaves only it (D-7). The 383 promoted block notes this is the prune AC-12 anticipates.
- PRESERVE `@AC-7 @FR-2 @feature-291` "A symbol that leaves the cycle's symbol list is treated as new when it returns" (same 291 file) — not regressed by: `planBarRequest` still clears holds for unlisted symbols (`bar_hold.go:58-62`).
- PRESERVE `@AC-26 @FR-3 @feature-282` "A held symbol pruned by the first load is re-warmed by the next quote read" (filter-otc-symbols.feature), `@AC-16` "Quote and price paths are not gated" and `@AC-44 @feature-369` (stored-only reads neither warm nor stamp) — not regressed by: no new warm-add site, `markWarm` stays ungated, and stored-only reads do not call either writer.
- PRESERVE `@AC-32 @FR-11 @feature-347` (alpaca-adaptive-rate-limit.feature) — not regressed by: the prune inside the poller tick keeps the `warm_quote` tick log and the fetch deadline.

---

## Rounds and Termination

Four full-mode rounds (debate.md): round 1 settled D-1 to D-5; round 2 settled D-6 to D-10 and closed O-1, O-4 to O-11 apart from the C-16 items; round 3 raised P-1 and O-12; round 4 raised the quote-staleness objection O-13 and closed O-12. Termination: **approved** by the operator at the gate, with the C-16 sign-off (lines A and B), path (a) (line C), the 86400000 default (line D) and the AC-10/AC-11 additions. P-1 is recorded "user declined" because the operator approved at the gate rather than reopening D-6; both amendments are signed off as CHANGE. No Floor breach.
