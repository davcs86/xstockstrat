# Context: fix-edgar-fundamentals-have  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (1), fails.md (1) — see the 2026-12-02 entries keyed `fix-edgar-fundamentals-have`.
**Scenario promotion (C-16)**: All 10 `@AC-*` are DUP in services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature (`@feature-377`). `@AC-9` and `@AC-7` text cannot tell the fix apart (companion tests carry the RED); amending them is a C-16 CHANGE left for a human. No writes.
**Pruned artifacts**: product-spec.md, recon.md, debate.md, design.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/377-fix-edgar-fundamentals-have/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: `2026-11-16-marketdata-edgar-tag-coverage-gaps-defect` (`git show a47de0e9:docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md`).
**Open threads**: The v4 re-derive has not run on any lane: the `-stored-version 3` audit, the 9-symbol canary with before/after roe and D/E, and the `derivation_version < 4` pass condition (historical-backfill.md:253-284) are unrecorded, as are the ADBT/HONA clear-and-re-run on DO staging and the C-14 checks (`screen_symbols` returning AVGO, the AVGO ROE tile). Peer 320 must re-grep its fundamentals.md Step 6 anchors by text, a note that lived only in 377's pruned spec.

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

**What (in hindsight)**: EDGAR now reads two us-gaap fallback tags under the existing metric keys: `ProfitLoss` for net_income and the equity-including-NCI tag for stockholders_equity. Both rank 2, so the primary tag wins at the same period end on the bucket path and on the TTM path. A guard limited to the fallback tags keeps `ifrs-full` out. DerivationVersion went 3→4, and promotion PR #1674 launched it on 2026-12-01. The fix is only in code so far. The v4 re-derive, the canary and the consumer-surface checks were written into a runbook, and no session records that anyone ran them (context.md:376, :535-541).

**Why (irrecoverable rationale)**:
- **Why the guard covers only the fallback tags.** A taxonomy guard on every tag would drop the `ifrs-full` Assets/Liabilities facts that already anchor BMO's CAD rows. BMO's backfill would then fail with ErrFreshEmpty (plan.go:137-139). Nobody asked for that behaviour change (debate.md@a47de0e9:20, :40; design.md@a47de0e9:105). The first FR-4 wording, "ifrs-full is not mapped", was therefore false and had to be reworded (O-1, debate.md@a47de0e9:54).
- **Why rank comes first on the TTM path.** It narrows feature 222's earliest-filed rule to facts of the same rank. Filed-first with rank as the tie-break would make "primary wins" hold only inside a single filing (FR-1). Rank-first costs nothing on the bucket path, because that path only compares facts from the same filing (debate.md@a47de0e9:22; design.md@a47de0e9:115).
- **Why NCI-inclusive values are accepted.** For these filers the NCI share is small next to the parent share, and a missing value is worse for ROE screens (product-spec.md@a47de0e9:100-102). The "small NCI share" premise is not in fundamentals.md and was never measured.
- **Why exactly one fallback per quantity.** `NetIncomeLossAvailableToCommonStockholdersBasic` (JEF) was not added: `ProfitLoss` already covers JEF, and one fallback per quantity keeps precedence simple (product-spec.md@a47de0e9:103-104).
- **Operator rulings:**
  - Standing authorization: auto-approve the design gate once rounds ≥ 2, there is no Floor breach and no blocking objection, and every @AC CHANGE is covered; also "address every warning in the impl-spec review loop" (context.md:36-37).
  - Explicit YES to the C-16 CHANGE of 348 @AC-5/@AC-7/@AC-8 from "derivation version 3" to 4 (context.md:212). The standing authorization did not count as consent for named @AC ids, so the gate blocked until this was given (O-3, context.md:53).

**Rejected alternatives & why**:
- Guard every tag to us-gaap/dei — removes BMO's CAD rows and causes ErrFreshEmpty (R-1, debate.md@a47de0e9:40).
- Pre-filter fallback niFacts whose end already has a primary fact — the filter would run before the PIT cutoff, so it suppresses an earlier ProfitLoss when the primary fact was filed after the cutoff; annuals would also need a separate rule (R-2, :41).
- An AC-6 fixture with us-gaap Assets + ifrs-full ProfitLoss — the period is in USD, so the unit filter drops the CAD fact whatever the guard does, and the test cannot fail (R-3, :42).
- Skip the Q4 derivation when FY and the in-year quarters differ in rank — HSY-like filers would drop to n<4 annualization and lose the feature-222 Q4 (R-4, :43).
- Map the fallback equity to a separate metric key to freeze anchor identity — adds a parallel key (DRY) and breaks FR-2's "feeds the anchor" (R-5, :44).
- Keep the golden fixture unchanged (v4 hash == v3) — the hash would pin no fallback semantics, so a revert would still pass (R-6, :45).
- An `acceptTag` helper — a function for a single call site (YAGNI) (R-7, :46).
- Logic so a primary-derived Q4 overrides a standalone fallback Q4 — the facts have different durations; a pin test plus a doc line was judged enough (R-8, :47).
- `prefer` with four positional (int, time) arguments — a swapped challenger/incumbent would compile silently at three call sites; it lost to the named `rankFiled` structs (D-6, :25).
- Convert the literal-3 fixtures to `edgar.DerivationVersion` — churn with no coverage gain (D-5, :24).

**Scars & gotchas (build-time, from execute/post-launch sessions)**:
- **The AC-9 scenario cannot tell the fix apart.** With equal 1e9 quarters, pre-fix ×4/2 and post-fix ×4/4 both give roe 0.5, so the spec's "pre-fix 1.0" was an arithmetic slip. The test needed a 3e9 companion fixture to turn RED (implementation-spec.md@a47de0e9:759-762; context.md:345). The durable @AC-9 text still asserts only the non-discriminating 0.5.
- **The literal-3 fixtures stay at 3 on purpose.** These are the `DerivationVersion: 3` literals in plan_test, audit_test, marketdata_service_test and marketdata_repo_test. They are self-consistent stored-row literals and none reads the constant. They look stale but are not (D-5, debate.md@a47de0e9:24).
- **No "3 =" line on purpose.** The DerivationVersion comment has a "4 =" line but no "3 =" line. The missing line was deliberately not backfilled, to touch only what was required (design.md@a47de0e9:44; recon.md@a47de0e9:170-171).
- **Go map order needs loops.** The same-filing precedence tests (AC-2, AC-4) loop 20 times, and the anchor pin repeats 5 times. Without the loops, a missing rank could pass by chance (implementation-spec.md@a47de0e9:254-255, :369).
- **No real fixture has the NCI-equity tag.** None of the real fixtures (LYFT/ORCL/CRWD) carries it, so the anchor-identity pin injects a copy of every StockholdersEquity datum with val+1 (context.md:276).
- **Design overstated a rollout risk.** Design said PostRepairVerdict would FAIL lane-wide after the bump. In code it fails a symbol only on a guard trip, a derive error or a planned delete/insert, never on version alone, and a v3 row that v4 reproduces is upgraded in place (context.md:280).
- **The first C-16 promotion plan was built from the main-dev triage stub.** That copy had 1 scenario; the branch had 10 (context.md:423). See the ledger DUP below.

**Permanent deviations (shipped contradicts design)**:
- Design said fundamentals.md would carry the ADBT/HONA clear-and-re-run remedy (design.md@a47de0e9:76) → shipped in `docs/runbooks/historical-backfill.md:265-270` → because it is an operator procedure and Step 6 owned rollout (implementation-spec.md@a47de0e9:716-721).
- Design said AC-1..4, AC-9 and AC-10 use `opQ3` (design.md@a47de0e9:80) → shipped `opQ3` only for the 2026-09-30 scenarios and `synCF`/`deriveSyn` for the AVGO/JEF/HSY/BMO dates → because `opQ3` hardcodes the label Q3-2026 (context.md:275).
- Design said D-12 rewords 3 comments → shipped 5, adding the `trailingNetIncome` doc and the `:744` comment → because "earliest filed" became false once rank decides first (context.md:279).
- Design's open risk "PostRepairVerdict FAIL lane-wide" was rescoped to expected inserts/deletes for fallback-anchored or moved periods only (context.md:280).

**Cross-feature signal (visible only post-launch)**:
- 368 flipped the code default of `fundamentals.snapshot_source` to `edgar`, but a default change never changes a stored value. Migration 030 seeded `vendor`; both staging deployments were confirmed on `edgar`, and only production is still on `vendor` (368 context.md:50-52), so the tile risk applies to production only until the operator flips it. Where the stored value is still `vendor`, latest-snapshot reads stay on the vendor path, so the ROE-tile part of 377's C-14 check (runbook:285-287) may never show EDGAR values there. Inference: I did not trace which RPC the tile reads. 377's design assumed the tile reflects the EDGAR derivation (design.md@a47de0e9:93-97).
- 377 is the first derivation-version bump after 348 to re-run its fail-closed filer guard (the third bump overall, v1→2→3→4). Rows 348 left failed (ADBT/HONA, still v1/v2) carry into every later bump until they are cleared (fails.md:4209).

**Deferred follow-ons**:
- IFRS (`ifrs-full`) support and CAD→USD conversion for BMO-like filers would need a separate feature. BMO gets no vendor fill (product-spec.md@a47de0e9:128-129; recon.md@a47de0e9:165-167).
- 18 of the 24 audit symbols were never checked individually. Only the generic fallbacks cover them: ETR, SABR, TXNM, FMS, BE, RAIL, TRIN, VG, ET, MTRX, PFSI, FOXF, CCI, ASTS, KMX, UWMC, USAR, AVPT (report:15-19, :32). The list survives in `340-fix-fundamentals-roe-unit/audit-lane-a-homelab.md`.
- No further substitute tags (for example JEF's `NetIncomeLossAvailableToCommonStockholdersBasic`) without a new feature (product-spec.md@a47de0e9:130-131).

#### Unresolved operational follow-ups

**Substantive**
- **The v4 re-derive has not been run on any lane.** No post-launch session records the pre-merge `-stored-version 3` audit, the 9-symbol canary or the `derivation_version < 4` pass condition (`docs/runbooks/historical-backfill.md:253-284`). Until a fundamentals backfill runs, stored rows stay at v3 with no fallback values.
- **Production magnitudes are unverified.** Mixed-tag filers (AVGO/HSY-like) re-derive with changed stored roe, D/E and P/B, so historical values move in UI and agent screens. The canary's before/after roe and D/E record is the only planned check, and it is not done (design.md@a47de0e9:122).
- **ADBT/HONA on DO staging** still need the manual clear-and-re-run (runbook:265-270).
- **C-14 surface checks are not done**: `screen_symbols` returning AVGO, and the AVGO ROE tile showing a value. The tile check may be moot where `snapshot_source` is still `vendor` (see Cross-feature signal).
- **The anchor move is pinned only by fixtures.** Adding the NCI-equity tag to anchorKeys can move a live period's `period_end`. Only the LYFT/AXP/ORCL fixtures pin it; no live data does (design.md@a47de0e9:125).

**Low-weight**
- Peer 320 `fix-vendor-key-in-url` (in-progress) also edits `services/xstockstrat-marketdata/docs/fundamentals.md` (after the vendor-secret paragraph). 377 merged first, so 320 must re-grep its Step 6 anchors by text. This note lives only in 377's doomed spec and context (implementation-spec.md@a47de0e9:107-113; context.md:311, :319). 320's own files do not mention it.
- **Dangling pointers into the doomed report** (grep):
  - `services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature:7` (durable suite description cites the report path);
  - `docs/roadmap/features/377-fix-edgar-fundamentals-have/acceptance.feature:2`;
  - `feature.md:5,18`;
  - `docs/roadmap/features/348-fix-edgar-historical-fundamentals/context.md:62`.

  No retained file outside 377's directory points into recon/debate/design/implementation-spec/product-spec. `feature.md:30-35` links them as artifacts.

#### Ledger candidates
### insights.md
- [NEW] design
  - Pattern: When adding a fallback source under an existing key, put the guard (taxonomy, origin) on the new fallback entries only. Leave existing entries' semantics alone. Drive the rank and the guard from one set, and compare through one comparator with named-struct arguments shared by every pick site. Widening the guard to all entries silently removed a currently working population (BMO's CAD rows, followed by ErrFreshEmpty). Positional (rank, time) arguments compile when swapped.
  - Evidence: debate.md@a47de0e9:20-25, :40; `services/xstockstrat-marketdata/internal/edgar/edgar_client.go:213-214,260-266,460`.
  - Rule it implies: Scope a new filter to the entries it was introduced for, and centralize the precedence rule in a single typed comparator. (No new ID; reinforces C-18.)
- [DUP:insights.md:4095] reuse — pins that pass before the fix proven by three recorded mutation checks with no survivor (context.md:353).

### fails.md
- [NEW] assumption
  - Mistake: A regression fixture used equal values across the inputs that the fix changes how many of are counted. AC-9's quarters were all 1e9, so Σ×4/n gave 0.5 both before (n=2) and after (n=4). The spec claimed RED from mental arithmetic, and the scenario promoted to the durable suite still cannot tell the fix apart. Only a test companion with 3e9 quarters catches it.
  - Evidence: implementation-spec.md@a47de0e9:759-762 (pruned; see Archive Synthesis); `services/xstockstrat-marketdata/internal/edgar/fallback_tags_test.go:166-169`; `services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature:65-71`.
  - Rule it implies: For a fix that changes a count, sum or average, give the inputs distinct values so the before and after outputs differ. Check the scenario text itself against that, not just the test. (Reinforces P-06/C-15; no new ID.)
- [DUP:fails.md:4237] assumption — the C-16 promotion plan was generated from the main-dev triage stub (1 scenario) instead of the branch copy (10) (context.md:423).
- [DUP:fails.md:4209] assumption — the ADBT/HONA filer-guard leftovers needing a manual clear-and-re-run (D-10, runbook:265-270).

#### Reports
- `docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md` (sidecar `triaged`, `ref: feature:377-fix-edgar-fundamentals-have`).
- Lesson worth saving: none on its own.
  - The report's open question ("which substitute tags are economically equivalent … is a design question") was settled by 377 and is captured above (NCI-approximation rationale, the one-fallback-per-quantity choice, the IFRS limit).
  - The bug class, a single-tag-per-quantity vocabulary that misses filer-specific substitutes, is already in insights.md:3622: verify external XBRL tag guesses with a narrow live fetch.
  - The 18 unchecked symbols are captured under Deferred follow-ons and survive in `340-fix-fundamentals-roe-unit/audit-lane-a-homelab.md`.
- Prune the report and its `.status` sidecar. Optionally repoint the description at `services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature:7`, because it names the deleted path.

#### Runtime-invariant discoveries (route OUT → /context-constitution)
- MARKETDATA candidate: the EDGAR `fallbackTags` are us-gaap-only and rank 2, and every other mapped tag stays taxonomy-blind. Widening the guard to all tags drops IFRS filers' CAD periods (ErrFreshEmpty). This is documented in fundamentals.md:160-173, but a constitution line would protect it from a "consistency" refactor.
- MARKETDATA candidate: the test literals `DerivationVersion: 3` in reconcile/fundaudit/service/repository are fixed stored-row literals, not the current version, so do not bump them with the constant (D-5).

#### Excluded
- FR-1…FR-6, Fix Scope and the consumer-surface list → retained copies of the gist in fundamentals.md:160-173 and `services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature`.
- The 14 test definitions and fixtures, the RED/green split and the coverage numbers → `fallback_tags_test.go`, git history.
- Edit points and line anchors for `edgar_client.go` (flowTags/instantTags/tagRank/prefer/guard/niFact/version) → shipped code.
- The fundamentals.md notes (telescoping TTM offset, standalone-Q4, single_metric_anchors, NCI approximation, IFRS limit) → fundamentals.md:144-173.
- The rollout procedure, canary values and pass conditions → historical-backfill.md:253-287.
- Golden hash values → `derivation_version_test.go`.
- The 348 PRESERVE classification of each business rule → durable suites, unchanged.
- The host golangci-lint v2.5.0 vs pinned v2.14.0 deviation → already recorded across many features and in tooling-setup.md.
- Debate round counts, status timeline and the sdd-batch-design-state JSON → process trail.
- 320/376 overlap PASS → no constraint, apart from the 320 rebase note kept above.

#### Scenario promotion plan
- Source tag lines: 10 (`acceptance.feature:5,12,18,25,31,39,47,54,60,68`).
- @AC-1 DUP @feature-377 (`services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature:10`)
- @AC-2 DUP (:17)
- @AC-3 DUP (:23)
- @AC-4 DUP (:30)
- @AC-5 DUP (:36)
- @AC-6 DUP (:44) — the BMO 6-K CAD rewrite is present
- @AC-7 DUP (:52)
- @AC-8 DUP (:59)
- @AC-9 DUP (:65) — not STALE (the text is true of shipped behaviour), but it cannot tell the fix apart (see the fails NEW candidate). Any amendment is a C-16 CHANGE needing the operator, not part of this archive.
- @AC-10 DUP (:73)
- NEW: 0. STALE: 0.
- The 348 suite literals (`fix-edgar-historical-fundamentals.feature:51,72,83`) already read version 4.
- The scenario bodies are byte-identical to the source, tags aside.

#### Self-verify
I re-read product-spec, recon, debate, design and implementation-spec against the draft and added:
- the one-fallback-per-quantity rejection of the JEF tag, and the unmeasured "small NCI share" premise (product-spec.md@a47de0e9:100-104);
- the deliberately absent "3 =" comment line (design.md@a47de0e9:44);
- the Go map-order loops in the precedence tests, and the val+1 injection in the anchor pin;
- the design→shipped divergence for the ADBT/HONA remedy location;
- the 320 `fundamentals.md` rebase pointer, which exists only in the doomed files and context.md.

Borderline, not forced in: the rule against a comment quoting the golden hash (implementation-spec.md@a47de0e9:213-214). It only protected a one-off grep count.

Nothing else irrecoverable remains in the doomed files. Each remaining item is either in the shipped code/tests/fundamentals.md/runbook or is process trail.

#### Verify round 1 folds
- Why the v4 bump leaves 348's filer guard intact (the safety argument for re-deriving whole lanes): primary tags keep rank 1, so every stored `filerKeys` value is still reproduced; the guard passes on any single match, so fallbacks can add matches but never remove one — the only exception is the bounded anchor move (recon.md@a47de0e9:101; design.md@a47de0e9:125,150).
- @AC-7 shares @AC-9's weakness: it only asserts net income is absent, so it passes pre-fix; its RED comes from a companion assertion on the prior ProfitLoss quarter (implementation-spec.md@a47de0e9:53; accepted at product-spec review, context.md@a47de0e9:23). The AC-9 reasoning is also kept as a comment at `fallback_tags_test.go:165-166`.
