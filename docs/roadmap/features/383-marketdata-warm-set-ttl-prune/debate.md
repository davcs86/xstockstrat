# Debate Register: marketdata-warm-set-ttl-prune

**State**: approved
**Mode**: full
**Rounds run**: 4 (round numbers continue across runs; the mode's 2–5 / 1 bounds count this run only)

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-01 | /sdd-batch | 5 | 5 | 0 | 6 | 0 | yes |
| 2 | 2026-12-01 | /sdd-batch | 5 | 3 | 9 | 5 | 0 | yes |
| 3 | 2026-12-01 | /sdd-batch | 0 | 2 | 0 | 1 | 1 | yes |
| 4 | 2026-12-01 | /sdd-batch | 0 | 2 | 1 | 5 | 0 | yes |

## Settled Decisions

<!-- Status: settled → superseded by D-m (only after a user-approved REOPEN) -->
| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | Prune inside a renamed pruneAndSnapshotWarm(now), which returns the snapshot and the pruned count. Keep a pure warmSnapshot() for observers and tests. The poller, bar ingester and classificationUniverse all call the pruning path. No new goroutine or ticker. | marketdata_service.go:1219-1227, :1245-1259, :1420; classification_service.go:82; adversary C-18 point; the paused-poller case at :1246-1248 | settled |
| D-2 | 1 | warmSymbols becomes map[string]time.Time (last-marked time), refreshed by markWarm and markWarmIfServable. Delete sites are unchanged. | marketdata_service.go:54,1213; asset_servability.go:101,150-157; delisting.go:63-67 | settled |
| D-3 | 1 | TTL key is marketdata stream.warm_ttl_ms (int, default 86400000, bounds [0, 604800000]), read live through s.budgetCfg, with <=0 meaning off, seeded by config migration 064. | bar_hold.go:35-44; bars_miss.go:16-27; configServiceImpl.ts:168-171; setConfigScalarBounds.test.ts:313-314; barsMissBackoffSeedMigration.test.ts | settled |
| D-4 | 1 | Test fixtures seed warm entries through a single warmSetAt(now, syms...) helper using time.Now(), plus one guard test that a zero-time entry under a nil budgetCfg is pruned. | marketdata_service_test.go:6332; bar_hold_test.go:119,723-725; adversary objection O-1 | settled |
| D-5 | 1 | The pruned count is logged by each caller via slog.InfoContext with a caller attribute. No new metric or gauge. The prune does not touch barHold; planBarRequest clears holds for unlisted symbols. | bar_hold.go:50-62; adversary observability note | settled |
| D-6 | 2 | Business-rule amendments for 282 @AC-17 and 291 @AC-6 are made only through new 383 scenarios (marketdata AC-10 with '# Amends 291 @AC-6'; a cross-service scenario promoted to platform.feature with '# Amends 282 @AC-17'), written in by scenario-promoter. No promoted suite is hand-edited and the 291 @AC-6 text is unmodified. Both are recorded as EXTEND, pending operator C-16 sign-off. | fix-marketdata-dead-symbol-ingest.feature:1 header; docs/sdd/business-rules/CLAUDE.md; platform.feature:386, :2715, :2757, :2854; fails.md:4003-4006 | settled |
| D-7 | 2 | AC-10's Given states stream.bar_ingest_backoff_ms=3600000, and 291 @AC-12 is recorded as PRESERVE-with-composition, pinned by a test where the pruned list leaves only the held DEAD and its hold survives. | bar_hold.go:50-52 (backoff<=0 sets barHold=nil), bar_hold.go:58-62; fix-marketdata-dead-symbol-ingest.feature:92 | settled |
| D-8 | 2 | resolveWarmTTL is a plain third copy of the existing resolvers; no shared helper is added and the existing resolvers are untouched. Folding all three is a context.md follow-up. | .jscpd.json:4 minTokens 100; bar_hold.go:35-44; bars_miss.go:18-27 | settled |
| D-9 | 2 | Callers log the prune via slog.InfoContext only when pruned > 0 (refines D-5). | marketdata_service.go:1243 (30s warm poller tick) | settled |
| D-10 | 2 | The impl-spec must contain the named test steps (warmSetAt migration with a grep exit check, zero-time guard test, presence-before-prune assertions) and a named final gate step (config-wiring on branch vs merge-base, migration 064 re-verification, dry-reviewer). The 24h default is kept, with 93600000 offered to the operator. | marketdata_service_test.go:6332; bar_hold_test.go:723-725; fails.md:3296-3297; product-spec Open Questions (TTL default) | settled |

## Rejected Alternatives (locked)

<!-- Status: locked → reopened @ round N (user, context.md <ISO>) -->
| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Dedicated prune ticker goroutine | Adds main.go wiring and a cadence the spec does not need; the shared read path gives the same coverage. | locked |
| R-2 | 1 | Prune only on the warm-poller tick | A paused poller (warm_interval_ms <= 0) would leave stale symbols for the bar ingester. | locked |
| R-3 | 1 | Exempt held symbols from pruning | Dead, unread symbols would stay warm forever, defeating the O-5 bound from feature 325. | locked |
| R-4 | 1 | Prune inside a function still named warmSnapshot | The read-only name hides a delete (C-18); renamed to pruneAndSnapshotWarm. | locked |
| R-5 | 1 | Parallel last-marked map beside the set | Two structures to keep in sync; every delete site would need a second delete. | locked |
| R-6 | 2 | Hand-edit the promoted 291 @AC-6 or insert a 383 amend comment into platform.feature's 352 section | Verbatim promoted suites are never hand-edited (fails.md:4003-4006); amendments land through promotion of new 383 scenarios. | locked |
| R-7 | 2 | Private resolveMsOrOff helper with a single caller | The jscpd premise is false (minTokens 100 vs ~40-token body); it adds speculative generality and leaves two uncovered copies. | locked |
| R-8 | 2 | Fold all three resolvers onto one helper in this diff | Out of scope for this task (behaviour 3) and no gate requires it; logged as a follow-up. | locked |
| R-9 | 3 | Close O-2/O-3 as EXTEND with a non-gating courtesy operator acknowledgement, or let the orchestrator rule the label alone | Feature 352 recorded the same kind of edit to 282 @AC-17 as a signed C-16 CHANGE (352 context.md:28,:77; platform.feature:2715); C-16 sign-off is a recorded gate that no agent can make non-gating. | locked |
| R-10 | 3 | Have the asset-set refresh re-stamp held or valued symbols to keep 282 @AC-17 literally true | It is the held-symbol exemption under another name (R-3 locked), needs portfolio holdings knowledge in marketdata, and defeats the feature-325 O-5 bound. | locked |
| R-11 | 4 | Tighten `since` for re-warmed symbols (per-symbol lookback) instead of the cold-on-reinsert path | GetLatestQuotesBatch has no per-symbol since, so the change is larger than path (a) for the same effect. | locked |
| R-12 | 4 | Treat FR-3 'no error' or AC-3 'carries a quote' as covering quote staleness after a prune | Both assert presence only, not age; the staleness needs an explicit path (a) or an operator-signed path (b). | locked |

## Objections

<!-- Status: open → closed @ round N (<how>) | waived @ round N (user) | reopened @ round N (user) -->
| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | O-1: the test fix-up is not mechanical (zero-time literals, nil budgetCfg falls back to the 24h default, vacuous absence assertions). The spec must mandate the warmSetAt helper and the zero-time guard test. | yes | closed @ round 2 (Answered concretely: the impl-spec mandates the warmSetAt helper migration with a grep exit check, a zero-time guard test, and presence-before-prune assertions (D-4, D-10).) |
| O-2 | 1 | O-2: platform @AC-17 @FR-3 @feature-282 @feature-352 (platform.feature:1325-1330) is a CHANGE or EXTEND, not PRESERVE. It needs an amended clause and operator sign-off in context.md. | yes | closed @ round 4 (operator C-16 sign-off 2026-12-01, gate line A: CHANGE to platform @AC-17; context.md) |
| O-3 | 1 | O-3: @AC-6 @FR-5 @characterization @feature-291 (fix-marketdata-dead-symbol-ingest.feature:51-55) is an unrecorded CHANGE. Amend to 'within the TTL' or record the CHANGE, with operator sign-off. | yes | closed @ round 4 (operator C-16 sign-off 2026-12-01, gate line B: CHANGE to marketdata @AC-6, 291 file text unmodified; context.md) |
| O-4 | 1 | O-4: the 24h default sits on the boundary for the daily-refresh case. The operator should choose between 24h and about 26h (93600000). | no | closed @ round 2 (Keep the spec-settled 24h default (P-03); record the boundary trade-off in context.md and offer 93600000 to the operator with the C-16 sign-off.) |
| O-5 | 1 | O-5: run check-config-wiring.mjs --final --json on the branch and its merge-base and compare raw reader-file findings. Re-verify migration number 064 against open branches. | no | closed @ round 2 (Named final gate step: check-config-wiring.mjs --final --json on the branch and merge-base with a raw-findings diff, plus a migration 064 re-verification via git ls-tree.) |
| O-6 | 1 | O-6: resolveWarmTTL is a third near-copy of the off-when-non-positive resolver. Run dry-reviewer, and use a private helper for the new key only if jscpd flags it. | no | closed @ round 2 (jscpd will not flag a ~40-token body (minTokens 100); resolveWarmTTL is a plain third copy, no helper, and dry-reviewer runs on the step.) |
| O-7 | 2 | O-7 (C-16, blocking): the round-2 proposal hand-edited the promoted 291 suite ('Verbatim; do not hand-edit') and called a rewrite an EXTEND. | yes | closed @ round 2 (Approach corrected: the 291 file is untouched; the TTL condition lives in 383's own AC-10 with '# Amends 291 @AC-6', written in by promotion.) |
| O-8 | 2 | O-8 (C-16, blocking): the proposed 282 amend comment was hand-inserted in feature 352's section with no platform-routed scenario beside it. | yes | closed @ round 2 (Approach corrected: a cross-service 383 scenario (FORL re-warmed by the next GetLatestQuotes read) is routed by the promoter to platform.feature with the '# Amends 282 @AC-17' comment; no hand-insert.) |
| O-9 | 2 | O-9 (C-15, non-blocking): AC-10 holds only when stream.bar_ingest_backoff_ms > 0, so its Given must state the backoff. | no | closed @ round 2 (AC-10's Given states stream.bar_ingest_backoff_ms=3600000.) |
| O-10 | 2 | O-10 (observability, non-blocking): the unconditional prune INFO log is about 2,880 mostly pruned=0 lines a day per instance. | no | closed @ round 2 (Callers log only when pruned > 0 (D-7 refinement of D-5).) |
| O-11 | 2 | O-11 (C-16 hygiene, non-blocking): 291 @AC-12 says the warm set is add-only today; the promoted 383 block must note that it is the prune AC-12 anticipates. | no | closed @ round 2 (Promoted 383 block carries the AC-12 note; AC-12 recorded as PRESERVE-with-composition with a pinning test.) |
| O-12 | 3 | O-12 (C-11 assumption accuracy, non-blocking): GetLatestQuotes re-marks via ungated markWarm (marketdata_service.go:684-686), not markWarmIfServable; correct the design.md citation and anchor the 383 cross-service scenario on markWarm. | no | closed @ round 4 (Citation corrected: GetLatestQuote :655 and GetLatestQuotes :685 re-mark via ungated markWarm; markWarmIfServable callers are GetBars :304/:859 and BatchGetLatestPrice :976. The cross-service scenario is anchored on markWarm.) |
| O-13 | 4 | O-13 (C-11/P-03/C-16, blocking): after a prune the first quote read (GetLatestQuote :655-660, GetLatestQuotes :684-697) serves a cached quote as old as the time since the prune (quoteSince :1194-1195, 168h default), contradicting 'users see no change'. Fix by path (a) cold-on-reinsert or path (b) documented staleness with operator sign-off. | yes | closed @ round 4 (operator gate line C: path (a), a newly inserted symbol is treated as cold by GetLatestQuote/GetLatestQuotes via the existing cold-fetch and singleflight path; path (b) rejected; context.md) |
| O-14 | 4 | O-14 (C-15, non-blocking): AC-11 'still valued' is a portfolio outcome and cannot be tested in marketdata; limit its Then to marketdata-observable assertions and name the covering test step. | no | closed @ round 4 (operator decision: AC-11's Then limited to marketdata-observable assertions; AC-11 added to acceptance.feature) |
| O-15 | 4 | O-15 (C-16 process, non-blocking): the TTL default must be a separate operator gate line from the C-16 CHANGE sign-off. | no | closed @ round 4 (operator gate line D given separately from lines A and B: TTL default 86400000, 93600000 declined) |
| O-16 | 4 | O-16 (C-11, non-blocking): confirm that scenario-promoter routes a cross-service 383 scenario to platform.feature before the gate; otherwise record an explicit integration step, never a hand-edit. | no | open |
| O-17 | 4 | O-17 (C-18, non-blocking): name one clock source for markWarm, markWarmIfServable, pruneAndSnapshotWarm(now) and warmSetAt. | no | open |

## Reopen Petitions

<!-- Verdict: dropped (evidence not new — already on record at <ID>) | pending user | user reopened | user declined -->
| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
| P-1 | 3 | D-6 | The 'recorded as EXTEND' label is contradicted by the 352 precedent: 352-delisted-symbol-handling/context.md:28 and :77 record the same exit-path edit to 282 @AC-17 as a C-16 CHANGE with operator sign-off, and platform.feature:2715 reads 'Amends 282 @AC-17 above for flagged symbols only'. 291 @AC-6 is an unconditional characterization that 383 AC-10 itself marks amended. Petition: relabel both CHANGE. The promotion-only mechanism in D-6 is not contested. | user declined (the operator approved at the gate instead of reopening D-6; both amendments are signed off as CHANGE, context.md 2026-12-01) |
