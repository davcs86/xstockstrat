# Design: fix-edgar-fundamentals-have

**Created**: 2026-11-30
**Rounds**: 3 (full; termination: approved)
**Approved by**: user @ 2026-11-30. The orchestrator auto-approved under the standing operator authorization recorded in context.md (Claude Code session session_01NpS3HUK8kHaucYF2BrRoae, design gate = 'Auto approve, but it should address all warnings in the impl-spec review loop'). The conditions held: rounds >= 2, no Floor breach, no blocking objection, and every @AC CHANGE is covered by an operator decision.
**Grounded in**: recon.md
**Debate register**: debate.md (D-1..D-14, R-1..R-8, O-1..O-5 all closed, no petitions)

---

## Chosen Approach

This is a single-service fix, and the only production code that changes is
`services/xstockstrat-marketdata/internal/edgar/edgar_client.go` (recon.md:22-23). The derivation
change, the `DerivationVersion` bump and the new golden hash land in one commit (F-05).

1. **Vocabulary (D-2).** Add `"ProfitLoss": "net_income"` to `flowTags` (`edgar_client.go:187`, recon.md:25)
   and `"StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest": "stockholders_equity"`
   to `instantTags` (`:195`, recon.md:26). No new metric key is created, so `DerivationOwnedExtraKeys`
   (`internal/source/source.go:126`) does not change (recon.md:53-55). A single `fallbackTags map[string]bool`,
   declared next to the two maps, is the only list of fallback tags.
2. **Fallback-only us-gaap guard (D-1).** Add `usGaapTaxonomy = "us-gaap"` next to `deiTaxonomy` (`:374`,
   recon.md:35). Extend the skip at `:441` to
   `(!isFlow && !isInstant) || (fallbackTags[tag] && taxonomy != usGaapTaxonomy)`. It runs before both
   the `niFacts` append (`:446-450`, recon.md:38-39) and the bucket adds (`:472-473`, `:479`,
   recon.md:36-37), so it covers both paths in one place. Existing tags stay taxonomy-blind, so
   `ifrs-full` Assets/Liabilities keep anchoring BMO's CAD rows (R-1).
3. **Rank and comparator (D-2, D-6).**
   - `tagRank` (`:245-250`, recon.md:30-31) returns `Revenues` 0, `fallbackTags` 2, and everything else 1.
   - Add `type rankFiled struct{ rank int; filed time.Time }` and `prefer(cand, cur rankFiled) bool`
     (rank first, then the earlier `filed`).
   - `prefer` has three callers: `candSet.add` (`:252-264`, which keeps `!ok ||`) and both
     `trailingNetIncome` picks (`:737`, `:747`; recon.md:40-42).
   - The derived-Q4 `q{…}` literal (`:763`) also sets `rank`.
4. **TTM precedence (D-3).** Add `rank int` to `niFact` (`:699-703`, recon.md:40) and call
   `toNIFact(d, unitKey, tagRank(tag))` at `:447`. The picks stay after the PIT/unit filter (`:731`). Rank
   comes first, then the earliest filed date. This narrows feature 222's earliest-filed rule to facts of the
   same rank, as FR-1 requires. The standalone-Q4 skip (`:752-753`) does not change (D-13).
5. **Comments, same change (D-12).** Reword the `collectFilings` doc (`:433`) and the `niFact` doc (`:697`)
   from "NetIncomeLoss flow fact" to a ranked `net_income` flow fact (primary or us-gaap fallback). The
   `tagRank` comment (`:244`) also states the fallback rank of 2.
6. **Version and golden (F-05, D-11).**
   - Set `DerivationVersion = 4` (`:811`, recon.md:47-48) and add a "4 =" line to the comment at `:807-810`.
     The missing "3 =" line is not backfilled.
   - Extend the golden fixture used by `TestDerivationVersion_GoldenDriftGuard_feature223`
     (`internal/edgar/derivation_version_test.go:22-59`, recon.md:50-52) with two us-gaap `ProfitLoss` facts:
     - one at an existing `NetIncomeLoss` quarter end, which must lose;
     - one at a quarter end that has no primary fact, which must win.
   - Record the printed hash as `derivationGolden[4]` (`:16-20`). It must differ from the v3 hash `52430c20…`.
   - The upgrade path (`internal/reconcile/plan.go:79,103`, `internal/service/marketdata_service.go:2546`)
     needs no change (recon.md:56-59, 84-86).
7. **Acceptance and business-rule text, same change (D-7, D-14, closes O-5 and O-3).**
   - Rewrite feature 377 `acceptance.feature` @AC-6 in full:
     ```gherkin
     @AC-6 @FR-4 @FR-5 @regression
     Scenario: An IFRS-only filer's quarter exists but has no net income, equity or ROE (BMO shape)
       Given companyfacts for BMO with only ifrs-full facts: an Assets instant fact of 1400000000000 CAD at 2026-07-31 in a 6-K, and a ProfitLoss fact of 2000000000 CAD for the quarter 2026-05-01 to 2026-07-31 in the same 6-K
       And no us-gaap namespace
       When edgar.Client.FetchHistorical derives the quarter ending 2026-07-31
       Then a quarterly period ending 2026-07-31 in CAD exists
       And that period has no net_income in extra_metrics, no stockholders_equity and a nil roe
     ```
     - `formClass` treats a 6-K as quarterly (`:380-381`).
     - The Assets anchor makes `ownPeriod` return ok=true (`:498-502`).
     - The CAD unit rules out the R-3 vacuity.
   - In the feature 348 suite `services/xstockstrat-marketdata/acceptance/fix-edgar-historical-fundamentals.feature`,
     change "derivation version 3" to "derivation version 4" at `:51` (@AC-5), `:72` (@AC-7) and `:83`
     (@AC-8). The 2026-11-30 operator decision sanctions this (recon.md:98-100).
   - Reword product-spec FR-4 to the D-1 wording.
8. **Docs** (`services/xstockstrat-marketdata/docs/fundamentals.md`, recon.md:62-64):
   - Change 3 to 4 at `:78` and `:86`.
   - Add the FR-4 limit in the D-1 wording.
   - Add the NCI-approximation note.
   - Add the D-10 ratio-basis note: the TTM at FY-end is exact, and the TTMs at the next three quarter-ends
     carry at most three quarters of NCI offset.
   - Add the ADBT/HONA clear-and-re-run remedy.
   - Add the D-9 note that lower SingleMetricAnchors counts are expected.
   - Add one sentence on the standalone-Q4 edge (D-13).
9. **Tests, RED first, named `Test…_feature377`** (`internal/edgar/`):
   - AC-1..4, AC-9 and AC-10 use `opFlow`/`opInst`/`opQ3`.
   - AC-5 uses `axpFacts`/`fetchAXP`, or several opFlow facts with distinct filed dates (four quarters within
     350 days, `:766`; D-8).
   - AC-7 includes an Assets anchor.
   - AC-6 uses `synFact` with ifrs-full Assets and ProfitLoss in CAD, form 6-K. A direct `collectFilings`
     assertion checks zero niFacts and no `net_income` candidate (D-4).
   - Same-end precedence on the bucket path, the TTM quarters and the FY annuals.
   - The ProfitLoss→NetIncomeLoss cross-filing switch test, with cutoffs on both sides (O-4).
   - The LYFT/AXP/ORCL anchor-identity pin (D-9).
   - The standalone-Q4 pin (D-13).
   - Regressions: LYFT 0.942632 / 0.868791 and AXP.
   - The R-4 literal-3 fixtures stay at 3 (D-5).

**Consumer surfaces (C-14).** Nothing changes in the consumers themselves. The fix reaches them through stored
EDGAR periods that are re-derived at v4:
- the UI ROE tile (`services/xstockstrat-ui/src/app/trader/positions/[symbol]/page.tsx:1140`);
- the Agent tools `query_fundamentals`, `screen_symbols` and `run_fundamentals_scan`
  (`services/xstockstrat-agent/app/tools.py:549,1087,1811`).

All of these are verified in recon.md:65-70.

There are no proto, migration or config touchpoints.

## Rejected Alternatives

- `R-1` Guard every tag (not only the fallbacks) to us-gaap/dei. Rejected because it removes BMO's existing CAD rows anchored by ifrs-full Assets/Liabilities and fails BMO's backfill via ErrFreshEmpty (plan.go:137-139). Nobody asked for that behaviour change.
- `R-2` Pre-filter fallback niFacts whose end already has a primary fact, instead of putting a rank on niFact. Rejected because the filter runs before the PIT cutoff, so it wrongly suppresses an earlier ProfitLoss when the primary fact was filed after the cutoff. Annuals would also need a separate rule.
- `R-3` AC-6 fixture with us-gaap Assets + ifrs-full ProfitLoss. Rejected because the period is USD, so the CAD fact is unit-filtered at :731 whatever the guard does, and the test cannot fail.
- `R-4` Skip the Q4 derivation when FY and in-year quarters differ in rank class. Rejected because HSY-like filers drop to n<4 annualization and lose the feature-222 Q4. Documenting the bounded offset is cheaper.
- `R-5` Map the fallback equity to a separate metric key merged in buildPeriod, to freeze anchor identity. Rejected because it adds a parallel metric key (DRY) and contradicts FR-2 'feeds the anchor' and the AC-3/CARR dating. A pinning test is enough.
- `R-6` Leave the golden fixture unchanged and record the v4 hash equal to v3 as expected. Rejected because the version entry would pin none of the fallback semantics, so a revert of the fallback map or rank would still pass the guard.
- `R-7` An acceptTag(taxonomy, tag) helper in place of the inline guard at :441. Rejected because it adds a function for a single call site (YAGNI). The inline skip already covers both paths.
- `R-8` Add logic so a primary-derived Q4 overrides a standalone fallback Q4. Rejected because the facts have different durations and D-3 covers only same-end, same-duration facts. A pin test plus a doc line is enough (YAGNI).

Also weighed and lost, though not locked as R-n:
- filed-first with rank as the tie-break on the TTM path, which loses FR-1 across filings;
- `prefer` with four positional arguments, which lost to the named-struct signature in D-6;
- converting the literal-3 fixtures to `edgar.DerivationVersion`, which is churn with no coverage gain (D-5).

## Open Risks

- [ ] The v4 golden hash is known only once the extended-fixture test runs. It must differ from v3's `52430c20…`; if it does not, the fixture extension is not exercising the fallback. Address at the version-bump/golden step.
- [ ] Mixed-tag (AVGO/HSY-like) filers re-derive with different stored roe, D/E and P/B, so historical values change on the UI tile and in agent screens. Production magnitudes have not been checked against live data. Address at the rollout/verification step.
- [ ] A derived Q4 (FY-3Q) can mix tag bases. The TTMs at the three quarter-ends after FY then carry up to three quarters of NCI offset. This is documented and accepted. Address at the fundamentals.md docs step.
- [ ] A standalone fallback Q4 at FY end takes priority over a primary-derived Q4 (`:752-753`). It is pinned and documented, but "primary wins" does not hold across durations. Address at the standalone-Q4 pin test and docs step.
- [ ] Adding NCI-equity to anchorKeys could move a period's end. This is bounded: `latestEnd` limits the move, and the filer guard passes on any one matching non-zero filerKeys value (`plan.go:157-170`). Only the LYFT/AXP/ORCL test pins it. Address at the anchor-identity pin test step.
- [ ] Audit SingleMetricAnchors counts drop for filings anchored only by Assets. This is expected, but it changes the 348 audit report numbers. Address at the docs step.
- [ ] After the bump, PostRepairVerdict reports FAIL lane-wide until the repair is re-run. ADBT and HONA need the clear-and-re-run remedy. Address at the rollout procedure step.
- [ ] Gate precondition: the 2026-11-30 operator decision naming 348:@AC-5/@AC-7/@AC-8 must be on file in context.md, so the C-16 CHANGE has its audit trail. The COMPLETION session entry records it. Address at the 348 suite literal edit step.
- [ ] BMO keeps EDGAR rows with no net_income/equity and gets no vendor fill. This is out of scope.

## Constitution Rules Touched

- `F-05` — honored by: the derivation change, the `DerivationVersion` 3→4 bump and `derivationGolden[4]` (from the extended fixture, D-11) land in one commit.
- `C-11` — honored by:
  - recon.md and three debate rounds with a binding register;
  - the operator decisions are recorded in context.md;
  - FR-4 is reworded to the D-1 meaning.
- `C-15` — honored by: AC-6 is rewritten to a satisfiable, non-vacuous BMO shape (D-7, D-14), and every FR is traced by `@AC-*` scenarios with `_feature377` tests.
- `C-16` — honored by:
  - the existing business rules are classified below;
  - each CHANGE cites the 2026-11-30 operator decision;
  - the PRESERVE rules are pinned by regression tests.
- `C-18` — honored by: the `prefer(cand, cur rankFiled)` named-struct signature, so a swapped challenger/incumbent does not compile silently (D-6). The fallbacks are explicit and listed in one place (D-2).

## Business Rules Touched (C-16)

- CHANGE `348:@AC-5` "a collided row stored before the fix is replaced by the re-derive" (`services/xstockstrat-marketdata/acceptance/fix-edgar-historical-fundamentals.feature:51`). "derivation version 3" becomes "derivation version 4". Signed off by the operator decision of 2026-11-30 (context.md, COMPLETION session entry).
- CHANGE `348:@AC-7` "the operator audit passes only when every pass condition holds" (`:72`). The audit floor moves from "below derivation version 3" to 4. Signed off by the same operator decision of 2026-11-30.
- CHANGE `348:@AC-8` "the repair restores both collided periods, and a later ranged backfill adds nothing outside its range" (`:83`). The version literal goes from 3 to 4, and range scoping is preserved. Signed off by the same operator decision of 2026-11-30.
- PRESERVE `348:@AC-9` "a ticker that now resolves to another filer fails the symbol without a write" (same suite). It is not regressed: primary tags keep rank 1, so every stored filerKeys value is reproduced. The guard (`plan.go:157-170`) passes on any one match, and the LYFT/AXP/ORCL pin covers anchor identity.
- PRESERVE `348:@AC-1` (and @AC-2/3/4/6/10/11, recon.md:102). Period identity, labels and as-of behaviour are unchanged. ORCL NetIncomeLoss/StockholdersEquity primacy holds through rank 1.
- PRESERVE `216:@AC-4` "overwrite=true refreshes an already-populated price-join to the current derived value" and `216:@AC-5` (`services/xstockstrat-marketdata/acceptance/fix-historical-fundamentals-price-join.feature`). The derivation still reproduces fiscal_period, period_type, period_end and filed_date (D-9 pin).
- PRESERVE the feature 222 (`fix-edgar-quarterly-roe.feature` @AC-1..3), feature 340 (`fix-fundamentals-roe-unit.feature`, LYFT 0.942632 / 0.868791) and feature 211 (`edgar-fundamentals-enrichment.feature`) rules listed in recon.md:103-116. Fallback quarters and equity feed the same formulas, and the primary-tag fixtures do not change.
- EXTEND `377:@AC-1..@AC-10` (feature `acceptance.feature`). These are the new fallback cases. AC-6 is rewritten to the BMO 6-K CAD shape. They are promoted into the durable marketdata suite at launch.

## Rounds

| Round | +D | +R | O closed | +O | Outcome |
|---|---|---|---|---|---|
| 1 | 5 (D-1..D-5) | 3 (R-1..R-3) | 0 | 4 (O-1..O-4) | Mechanism set. FR-4 meaning, AC-6 vacuity and the 348 literal CHANGE were raised. |
| 2 | 5 (D-6..D-10) | 2 (R-4, R-5) | 3 (O-1, O-2, O-4) | 1 (O-5) | Named-struct comparator, AC-6 rewrite decided, anchor pin, ratio-basis note. |
| 3 | 4 (D-11..D-14) | 3 (R-6..R-8) | 2 (O-3, O-5) | 0 | AC-6 text adopted (6-K), operator decision closes O-3, golden fixture extended, comments, standalone-Q4 pin. |

**Termination reason:** approved after round 3 under the standing auto-approve authorization:
- rounds >= 2;
- the adversary verdict was SOUND, with no Floor breach;
- no blocking objection remained;
- every CHANGE to an existing @AC (348:@AC-5/@AC-7/@AC-8) is covered by the binding operator decision of 2026-11-30.

There were no reopen petitions.
