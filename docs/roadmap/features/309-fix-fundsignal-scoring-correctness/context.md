# Context: fix-fundsignal-scoring-correctness  (archived 2026-12-01)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-01 — /sdd-archiver

**Ledger entries written**: insights.md (3), fails.md (4) — see the 2026-12-01 entries keyed `fix-fundsignal-scoring-correctness` (the `ordering` insight also carries 311's evidence).
**Scenario promotion (C-16)**: @AC-1..3 and @AC-5 were already promoted. @AC-4 is deliberately NOT promoted: it is a recorded C-15 exception, closed by zero-row evidence rather than a test (see Permanent deviations and the cutoff caveat). The archiver's promotion planner flagged it as a NEW candidate, and the archiver honored the exception.
**Pruned artifacts**: product-spec.md, recon.md, debate.md, design.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/309-fix-fundsignal-scoring-correctness/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: `2026-10-21-analysis-fundsignal-formula-partial-row-wire-zero-defect` (`git show a47de0e9:docs/reports/2026-10-21-analysis-fundsignal-formula-partial-row-wire-zero-defect.md`); `2026-10-21-analysis-fundsignal-small-cross-section-quantile-defect` (`git show a47de0e9:docs/reports/2026-10-21-analysis-fundsignal-small-cross-section-quantile-defect.md`); `2026-10-21-analysis-zero-conviction-read-as-neutral-defect` (`git show a47de0e9:docs/reports/2026-10-21-analysis-zero-conviction-read-as-neutral-defect.md`); `2026-10-21-ingest-fundsignal-fabricated-signals-not-retracted-defect` (`git show a47de0e9:docs/reports/2026-10-21-ingest-fundsignal-fabricated-signals-not-retracted-defect.md`).
**Open threads**: `docs/runbooks/add-data-source.md` still has stale conviction lines (see Deferred follow-ons).

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

**What**: Closed three of four SEV-2 residuals from 246's design on the fundamentals-signal pipeline (producer → ingest → scorer): formula path omits absent metrics instead of sending proto3 wire zeros; a degenerate-only side gate stops a lone/tiny cross-section from always labelling `buy`; explicit 0.0 conviction survives ingest + scorer via additive `conviction_provided` sibling flag. The fourth (retract stored fabricated 0.5 signals) shipped as nothing — operator read-only precheck found zero rows in every in-scope env. Launched 2026-11-27 (PR #1633, 5eeca9c8).

**Why (irrecoverable)**:
- Presence flag not `optional`: PROTO-7 records implicit→optional as buf-breaking; proto-versioning.md:5 forbids v1 breaking; a known-failing proto PR = churn (debate.md@a47de0e9:26,44, R-5).
- Legacy clause `conviction != 0.0` kept in presence predicate on purpose: legacy NULL rows and pre-flag clients keep 0.5 weight because the agent legitimately omits conviction (R-1). Cost: a deliberate 0.0 from a pre-flag client still reads "not given" (design.md@a47de0e9:187-188).
- `_MIN_CROSS_SECTION = 5`: at 0.80/0.20 defaults `_quantile` (`int(round(q*(n-1)))`) gives cut indices 1/0, 2/0, 2/1, 3/1 for n=2..5; hold-band/buy-share is non-monotone below 5 (n=3 hold band + 33% buy; n=4 no hold band + 50% buy). 5 = smallest n from which every larger n has a hold band and ≤40% buy — NOT "first n with distinct cut ranks" (n=2..4 already distinct) (context.md:475; R-7).
- Fixed constant not config key: key needs a config migration + stored-zero decision under platform @AC-6 @feature-244 for no extra protection (R-2).
- Degeneracy counts the folded set (scores ∪ reference_scores) so 260 @AC-9 holds (AAPL 0.10 stays `sell` in a 4-symbol day) (D-9).
- No clamp on composite: absolute 0.5 scale consulted only inside degenerate sets; documented [0,1] contract + range test preferred over silently changing formula semantics (D-10).

**Rejected alternatives**:
- Scorer-only fix (read 0.0 literally) — agent-omitted (NULL) rows would drop 0.5→0.0 (R-1).
- Config-seeded min cross-section + absolute fallback — extra key + stored-zero decision, no gain (R-2).
- In-place `optional double conviction = 4` (via breaking-proto approval or behind a step-0 buf check) — buf-breaking + v1 prohibition (R-4, R-5).
- Degeneracy from quantile cut indices only — flags only n ≤ 3, under-covers 2–4 collapse (R-6).
- Calibrating 5 with a "distinct cut ranks at n=5" test — cannot tell 5 from 4 (R-7).
- Stored 0 == legacy NULL in dedup upsert — reintroduces the sentinel at the dedup seam; bounded duplicate within signals.dedup_window_hours accepted instead (R-8).
- Inverting test_zero_conviction_uses_default_half — it is the only pin of R-1's NULL→0.5 guarantee (context.md:443).
- Operator 2026-11-20 (option A) rejected: always-on side gate (relabels every production day, 062 FR-6, first-deploy dedup overlap); buy_quantile/sell_quantile as absolute cuts in degenerate branch (one live key, two meanings) (context.md:543, :321-323).
- Retraction from literal operator list alone (false separate-DB premise, R-3); from NOT EXISTS predicate alone (marketdata cache miss could widen set; intersecting with list keeps it shrink-only) (context.md:163).
- Targeted retraction of stored wrong-direction `buy` rows (O-14) — needs an ingest migration reading analysis.fundsignal_emitted (analysis migrates after ingest) or an analysis migration writing ingest.*; natural 90-day expiry confirmed by operator 2026-11-27 (context.md:336, :801).

**Scars & gotchas**:
- grep for a field name in generated *_pb2.py fails: the serialized descriptor's length byte makes Python escape the first char (`\x13\x63onviction_provided`) → grep -c printed 0 on a correct tree; assert via DESCRIPTOR.fields_by_name (context.md:638-643).
- MagicMock `_make_signal` auto-creates a truthy conviction_provided, silently flipping the not-given→0.5 pin; caught at design (O-16), helper rebuilt on a real proto (context.md:752).
- `buf breaking --against <common-git-dir>#ref=HEAD` in a worktree resolves the main checkout's HEAD (another branch, different ingest.proto); run against the explicit synced tip SHA (implementation-spec.md@a47de0e9:700-703).
- Service steps followed by a separate test step cannot show RED alone; RED shown via uncommitted scratch probe or temporary checkout of pre-step service files (implementation-spec.md@a47de0e9:710-728).
- Verification blocks printed exit=0 on RED because ruff/grep ran last (steps 3, 10, 12, 14).
- ingest servicer.py line anchors drifted 3× (~100-250 lines) across recon/design/spec/execute — re-grep symbols.

**Permanent deviations**:
- Retraction: design → to_regclass-guarded ingest migration (017→019), 6-scenario migration-assertions fixture, second recorded cross-schema read in database.md + root CLAUDE.md, per-env post-deploy checks (design.md@a47de0e9:104-131; D-11..D-13, O-18) → shipped none of it; database.md keeps a single exception → operator precheck SELECT returned 0 rows on DO staging + homelab staging; production out of scope (never launched); operator ruled "Drop 16-18" (context.md:788-803).
- @AC-4: design → guarded by fixture → NOT promoted to a durable suite; stays in acceptance.feature as a recorded C-15 exception closed by zero-row evidence, not a test (context.md:903-912). (Archiver note: scenario-promoter flagged @AC-4 as NEW for the ingest suite — honoring the recorded exception, it is NOT promoted.)
- @AC-5: design → EXTEND mcp-client-signal-source.feature:34 in place → new @AC-5 placed in services/xstockstrat-ingest/acceptance/fix-fundsignal-scoring-correctness.feature with an `# extends:` comment (one-scenario-one-target policy) (context.md:599, :890-892).
- Strat-lab skill listed as doc surface → no edit (no ingest-conviction statement in it) (context.md:580).

**Cross-feature signal**: All four reports came from 246's design (Open Risks, sibling sweep, C-14 stored-signal owner) — deferring zero-vs-absent residuals as reports spawned a 3-service, 3-round, 18-step follow-up. The retraction leg consumed ~6 decisions, 5 objections, 3 spec steps, 3 operator gates; a read-only SELECT at triage would have closed it. Report claimed "dev and production" — production never live. Direction defect = first-run variant / fifth occurrence of the subset-quantile collapse (fails.md:3333-3337, 260), fixed by a size floor over the folded set.

**Deferred follow-ons**: docs/runbooks/add-data-source.md:289, :405 (`conviction=signal.conviction or None`, contradicts INGEST-4), :591 (`sig.get("conviction", 0.5)`) still stale; possible config key or live-quantile derivation for _MIN_CROSS_SECTION (coupling to 0.80/0.20 only documented, context.md:618); pre-existing config-wiring gate finding `fundsignal_loop.py:marketdata/fundamentals.provider:readers-disagree` (context.md:909); flaky indicators test_sandbox_watchdog.py::test_ac8_fork_bomb_* → /sdd-qa defect candidate (context.md:684). Accepted residuals: n≥5 all-weak sets still label top quantile `buy`; degenerate hold band is exactly s == 0.5; a budget-deferred day can mix absolute-gate and quantile labels; deploy-boundary dedup duplicate possible; wrong-direction `buy` rows expire naturally over ≤90 days.

#### Ledger candidates
- insights [NEW] ordering: run the read-only candidate SELECT in every in-scope env (and check env list against what is live) before debating a one-off data-cleanup migration. Evidence: 309 context.md:788-803; implementation-spec.md@a47de0e9:671-692; debate.md@a47de0e9:21,30-32. (Also covers the 2026-10-21 fabricated-signals report lesson — recorded once, keyed to the feature.)
- insights [NEW] design: calibrate a min-sample constant with a property test over a range that fails at threshold−1; nearest-rank quantile properties are non-monotone at small n. Evidence: design.md@a47de0e9:55-61; debate.md@a47de0e9:46 (R-7); context.md:475,:703.
- fails [NEW] assumption: field-presence check via grep on generated _pb2.py reports 0 (descriptor escape). Evidence: context.md:638-643. Rule: verify via DESCRIPTOR.fields_by_name.
- fails [NEW] config: buf breaking --against <git-common-dir>#ref=HEAD in a worktree resolves main checkout's HEAD. Evidence: implementation-spec.md@a47de0e9:700-703. Rule: pass explicit #ref=<sha>; refines insights.md:1876.
- DUPs: insights.md:135 (presence pattern); fails.md:4166 (exit status last line); fails.md:726/4064 (MagicMock presence); fails.md:2724-2726 (proto3 zero masks absence); fails.md:3333-3337 (subset quantile collapse); fails.md:2278 (in-band sentinel).

#### Reports (all prunable; no additional [NEW] beyond the feature's ordering insight)
- 2026-10-21-analysis-fundsignal-formula-partial-row-wire-zero-defect — none (DUP fails.md:2724-2726)
- 2026-10-21-analysis-fundsignal-small-cross-section-quantile-defect — DUP fails.md:3337
- 2026-10-21-analysis-zero-conviction-read-as-neutral-defect — none (DUP insights.md:135, fails.md:2278)
- 2026-10-21-ingest-fundsignal-fabricated-signals-not-retracted-defect — folded into feature ordering insight

#### Runtime invariants: none new (INGEST-4, PROTO-7 already carry it). Recommend /context-constitution consider a PROTO-* scar for the _pb2.py descriptor-escape gotcha.

#### Verify round 1 folds (MISSED items)
- **Why / cross-feature (enshrined defect)**: the old durable `@AC-8 @feature-201` text ("strategy composite differs from the producer, which passes pe_ratio as 0.0") was a C-16-signed-off divergence that existed only because the producer's wire-zero scored missing P/B and D/E as top — the defect itself had been accepted as a durable business rule (context.md:33, 2026-11-10 operator decision; recon.md@a47de0e9:79-80; product-spec.md@a47de0e9:80-81). The amended suite now says "matches the producer".
  → fails [NEW] assumption: a C-16 sign-off of a "by design" divergence must check whether the divergence stems from a known defect; evidence context.md:33, recon.md@a47de0e9:79-80.
- **Accepted residual (reader disagreement)**: only `compute_signal_score` substitutes 0.5 for not-given; other analysis readers read sig.conviction literally (best raw conviction, opportunity thesis/direction, effective_conviction in servicer.py) — deliberately left unchanged (recon.md@a47de0e9:38-41,:143; design.md@a47de0e9:86; context.md:746). After 309 a legacy NULL row scores 0.5 in the scorer but counts as 0.0 in opportunity/effective-conviction paths.
- **Accepted residual (wrong-score stored signals)**: partial-row wrong-score signals outside the 0.5 predicate (e.g. `if f.roe:` dropped a real zero → 0.6 instead of 0.30) and possible formula-path wire-zero stored signals expire naturally (≤90d); OQ6 out of scope (context.md:46); OQ5 (was analysis.fundsignal.scoring_formula_id ever set in any env?) never answered.
- **Rejected alternative**: a new ingest RPC to expire system-owned signals — overbuilding for a one-off cleanup (product-spec.md@a47de0e9:113).
- **Unproven design insight (deliberately recorded, never built)** — retraction design reasoning that carries to any future cross-schema data migration: (a) a `to_regclass` guard can no-op silently while golang-migrate records the version applied → needs a per-env post-deploy check comparing RAISE NOTICE count to the SELECT (O-18, debate.md@a47de0e9:71; design.md@a47de0e9:194-195); (b) the migration-assertions fixture must INSERT into the other schema's table (not CREATE it) since the harness migrates marketdata before ingest, and a RENAME-then-apply scenario proves the guard branch is non-vacuous (D-13); (c) retract by (user_id, source, symbol, valid_from::date), not signal_id — force reruns leave orphans with new signal_ids. context.md:553 deferred the ledger entry "until execute", which never happened.
  → insights [NEW, unproven] design: item (a)+(b)+(c) as one cross-schema-remediation-migration lesson.

#### Verify round 2 fold
- **Caveat on @AC-4 closure**: the zero-row SELECT filtered `ingested_at < '2026-10-31T00:00:00Z'`, a cutoff taken from 246/feature.md:30 (246 production launch) and never checked against deploy logs (design.md@a47de0e9:192-193; context.md:452,:563,:587). Gate 2 (cutoff confirmation) was never answered (context.md:794) and was declared moot after the drop as "a parameter of the dropped migration" (implementation-spec.md@a47de0e9:48) — but it was also a parameter of the evidence SELECT. If 246 reached an environment after 2026-10-31, fabricated rows ingested between the cutoff and that deploy were outside the SELECT.
  → fails [NEW] assumption: an evidence query that replaces a dropped mechanism inherits every unverified parameter of that mechanism; dropping the mechanism does not make its gates moot. Evidence: 309 context.md:794; implementation-spec.md@a47de0e9:48; design.md@a47de0e9:192-193.
