# Context: fix-a-filtered-listopportunities  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (1), fails.md (2) — see the 2026-12-02 entries keyed `fix-a-filtered-listopportunities`; promotion-plan miscount fails candidate skipped as DUP of fails.md:3282/4237 (third recurrence).
**Scenario promotion (C-16)**: Archiver appends @AC-3/@AC-4 (@feature-365, from archive/365-promote-block.txt) to services/xstockstrat-analysis/acceptance/fix-a-filtered-listopportunities.feature; the promoted @AC-2 is weaker than its source and is flagged for human curation, not rewritten.
**Pruned artifacts**: product-spec.md, recon.md, debate.md, design.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/365-fix-a-filtered-listopportunities/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: `2026-11-25-analysis-filtered-empty-opportunity-read-kicks-full-recompute-defect` (`git show a47de0e9:docs/reports/2026-11-25-analysis-filtered-empty-opportunity-read-kicks-full-recompute-defect.md`).
**Open threads**: No manual recompute/invalidate lever exists now that the min_conviction=1.01 workaround is gone. The kick-before-state-read ordering and the unscoped has_fresh contract are routed to /context-constitution (analysis).

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

**What**: One-line SEV-3 fix in analysis `_read_opportunity_queue`: a ListOpportunities read whose request filters matched nothing fell into the no-rows branch and kicked a full universe recompute even over a fresh queue — and the 15 s symbol-filtered poll on /trader/positions/[symbol] re-kicked it every poll. The kick is now gated on the user having no fresh row at all (unfiltered `has_fresh`), so a fresh-but-filtered-empty read returns a plain empty page. Launched 2026-11-27 (PR #1633). Feature 366 then rewrote the head of the same function (one include_expired=True read split in Python, branches (i)–(v)); 365's gate survives as branch (v), and the shipped fall-through is now an explicit `else: rows = []` (servicer.py).

**Why (irrecoverable)**:
- The bug is "filtered emptiness ≠ dataset emptiness": the no-rows branch predates the 190/215 server-side filters and was never narrowed (product-spec.md@a47de0e9:37-39).
- Gate on an unfiltered existence check, not on filter presence — only that keeps cold and all-stale filtered reads revalidating (FR-2) (design.md@a47de0e9:124-125).
- has_fresh runs before count_for_user, not instead of it; `q.kick_full = True` stays set before state_repo.get — test_compute_state_timeout_kicks_once_then_unavailable depends on that order (a state-read timeout must still kick) (recon.md@a47de0e9:85; implementation-spec.md@a47de0e9:116-119).
- A has_fresh timeout on a cold read drops the kick — accepted as equal to today's count_for_user-timeout behaviour; pinned by test_has_fresh_timeout_is_unavailable_without_kick.
- Fresh rows that are all dismissed or snoozed no longer kick — accepted: "a recompute cannot clear a disposition" (D-3; design.md@a47de0e9:146-147).
- Operator ruling D-2 (2026-11-26, binding): a manual recompute/invalidate path is out of scope. The bug was being used on purpose as the only no-DB lever to force a homelab recompute (`list_opportunities(min_conviction=1.01)` on 2026-11-25); removing that lever was deliberate; any replacement needs its own /sdd-story.
- Operator chose the /sdd-batch full debate over triage's `skip` recommendation, with "keep it proportionate" (2026-11-26).
- Test realism (D-6): AC-1, AC-3, AC-4 and the dismissed/snoozed tests run over the unpatched seeded _FakeOppRepo; only AC-2 patches the fresh read, because the fake ignores `symbol`; blanket patching would have been a vacuous green.
- D-4 constraint (now superseded): "one compute stamps a single valid_until on every row", which kept D-3 mixed freshness rare — violated by 366 (see Cross-feature).

**Rejected alternatives**: R-1 fused (has_fresh, count) repo method (near-duplicate of two helpers, DRY/C-18, to save one round-trip on a rare path); R-2 gate the kick on "request carries any filter" (kills the kick for cold and all-stale filtered reads → breaks FR-2); R-3 filtered include_expired=True fallback on filtered-empty fresh reads (diverges from the unfiltered fresh read; breaks the 190 O7 facet-freshness pairing); R-4 production `is True` check on has_fresh to dodge the truthy-AsyncMock trap (bends production code to a mock; stub the fakes instead); R-5 `if await has_fresh: pass` with the body re-indented under else (~30 lines; bigger 366 rebase); R-6 blanket test patching (fresh read forced to [], has_fresh overridden) — vacuous green. Recon's original test plan (patch the fake's read to [] for every AC, recon.md@a47de0e9:43,47,99,105) rested on the false claim that the fake is filter-blind; corrected by D-6. A local _drain helper in the deadlines test was dropped for importing _drain_opportunity_recompute (DRY).

**Scars & gotchas**:
- One new await broke three harnesses differently: a plain MagicMock stub raised TypeError; an AsyncMock() repo returned a truthy MagicMock, silently removing the cold kick (185 @AC-6/@AC-7 guards would have flipped); the _BC_METHOD_FOR map lacked "has_fresh": "fetchval", defaulting to fetch and threatening the fetchrow timeout-injection test (implementation-spec.md@a47de0e9:45-52).
- Recon trusted a fake's own comment (tests/test_analysis_servicer.py, "does not filter") — in fact _FakeOppRepo applies include_expired, min_conviction and DISMISS/SNOOZE, ignoring only sources, action_filter and symbol; the adversary caught it in round 2.
- AC-2's valid_until Then rests on the kick-spy proxy only (the fake ignores symbol); AC-1, AC-3, AC-4 got real-kick tests (O-6).
- AsyncMock side effect must be `async def`; a sync lambda returning a coroutine hands the servicer an un-awaited coroutine.
- Design item (f) cited docs/opportunities.md:7; the sentence was at L9.
- The real_pg test ran locally (PostgreSQL 16 binaries present on the execute host) despite the impl-review's skip warning.

**Permanent deviations**:
- Constraint comment: design ON the elif line → first line inside the elif block (inline exceeded ruff's 100 columns).
- Read structure superseded by 366: design primary filtered include_expired=False read with a silent drop-out → today one include_expired=True read split in Python, 365's gate reached only when no in-scope row is fresh, explicit `else: rows = []` (branch v) — 366's D-7 cycle stamp made 365's unscoped has_fresh true while expired live-only rows exist; 366 composed with 365 rather than rescoping has_fresh (rescoping by symbol/dispositions would rewrite 365's predicate and still couldn't tell expired from absent).
- C-16 promotion gap (closed by this archive run): the original promotion plan counted 2 source scenarios but acceptance.feature holds 4; only @AC-1/@AC-2 were promoted. Recon had flagged @AC-4 (all-stale filtered read still kicks) as having no durable guarantee. The archiver appends @AC-3/@AC-4 (@feature-365) to services/xstockstrat-analysis/acceptance/fix-a-filtered-listopportunities.feature. The promoted @AC-2 is weaker than the source (source asserts "empty page with computing false" and "queue rows keep valid_until 2026-11-28T05:00Z" with a 424-row Given; durable has "empty page" + "no background recompute starts" and a generic Given) — not rewritten (promotion is additive); flagged for human curation.

**Cross-feature signal**: D-4 was broken by the very feature it was written for — 366 stamps live-only rows `computed_at + live_only_cycle_max_days`, so mixed freshness is now routine; 366 recorded the residual: "a symbol-filtered read of a symbol whose only rows are expired live-only rows is served filtered-empty whenever 365's has_fresh is true… visible during a shortfall" (366 context; opportunities.md). Same family as 177's empty-universe re-kick (fails.md:2278): a read-path emptiness test drove a full recompute on every poll.

**Deferred follow-ons**: a deliberate manual recompute/invalidate RPC or lever — none exists and the min_conviction=1.01 workaround is gone (D-2); event-driven queue invalidation on watchlist/position/signal change. Low-weight: product-spec "smoke-tested on dev" unrecorded; merge-time re-verification of 330's reader-line citation and the 308 rebase never closed out (moot — all launched).

#### Ledger candidates
- insights [NEW] design: when a read's emptiness drives a side effect (background recompute), decide the side effect on unfiltered state (has_fresh) and keep the filtered result only for serving; never gate on filter presence (suppresses legitimate cold/stale revalidation). Evidence: services/xstockstrat-analysis/app/handlers/servicer.py (_read_opportunity_queue branch v); 365 context.md Archive Synthesis (D-1/R-2).
- insights DUP 1060-1062 (AsyncMock attributes default truthy).
- fails [NEW] assumption: server-side request filters (190/215) were added to a read whose "no rows" branch triggers a full recompute without re-auditing that branch — "nothing matched" became "nothing fresh exists" and a 15 s poll re-kicked a full compute every poll; operators then adopted the side effect as an undocumented recompute lever, making the fix a behaviour removal needing an operator ruling. Rule: when adding a filter parameter to a read, grep every branch acting on that read's emptiness/count and re-decide it on unfiltered state. Evidence: git show a47de0e9:docs/reports/2026-11-25-analysis-filtered-empty-opportunity-read-kicks-full-recompute-defect.md; 365 context.md Archive Synthesis (D-2). Sibling of fails.md:2278.
- fails [NEW] assumption (low): recon trusted a test fake's comment ("does not apply filter kwargs") and planned blanket read-patching; the fake filters on 3 of 6 kwargs — vacuous-green risk caught only by the adversary. Rule: verify a fake's behaviour by reading its body, not its comment, before designing patch-based tests. Evidence: tests/test_analysis_servicer.py (_FakeOppRepo).
- fails [NEW] assumption: a C-16 promotion plan miscounted the source scenarios (2 vs 4), so @AC-3/@AC-4 shipped with no durable guarantee and the promoted @AC-2 was copied before a source amendment; caught only at archive. Rule: a promotion plan's coverage check counts `@AC-` tag lines in the source file mechanically and re-reads the source after the last amendment. Evidence: services/xstockstrat-analysis/acceptance/fix-a-filtered-listopportunities.feature (pre-archive: AC-1/AC-2 only); 365 acceptance.feature.

#### Reports: 2026-11-25-analysis-filtered-empty-opportunity-read-kicks-full-recompute-defect — lesson recorded once as the fails entry above.

#### Runtime invariants (→ /context-constitution)
- ANALYSIS (ordering): in _read_opportunity_queue's no-fresh branch, `q.kick_full = True` must be set before state_repo.get so a state-read timeout still records the kick — enforced only by test_compute_state_timeout_kicks_once_then_unavailable, no code comment.
- ANALYSIS (contract): the ListOpportunities recompute kick is decided on unfiltered freshness; has_fresh is deliberately unscoped and 366's branch structure depends on it staying unscoped.

#### Verify round 1 folds
- **Why D-3 mixed freshness was accepted (not a new hole)**: a filtered read whose only match is a stale leftover now returns an empty page with no kick, where pre-fix it served the stale row and kicked. Accepted because it matches the unfiltered path (when any fresh row matches, that path already serves fresh rows only, hides stale leftovers and never kicks); "the queue is not stale while a fresh row exists"; mixed freshness existed before 366 from the surgical heal (healed rows get a new window, still-unavailable rows keep the old valid_until); revalidation is left to the per-symbol heal or the daily refresh (recon.md@a47de0e9:36-38,:88; debate.md@a47de0e9:21; design.md@a47de0e9:140-145).
- Full debate rather than quick: WARN-level overlap with 330/366/308 ruled out quick (sdd-review 2026-11-26).
- A user with a still-fresh empty stamp and no rows still kicks — has_fresh checks rows, not the stamp (pinned by test_g3_fresh_empty_stamp_sets_neither_flag_and_kicks).
