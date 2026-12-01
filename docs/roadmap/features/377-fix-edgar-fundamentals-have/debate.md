# Debate Register: fix-edgar-fundamentals-have

**State**: approved
**Mode**: full
**Rounds run**: 3 (round numbers continue across runs; the mode's 2–5 / 1 bounds count this run only)

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-11-30 | /sdd-batch | 5 | 3 | 0 | 4 | 0 | yes |
| 2 | 2026-11-30 | /sdd-batch | 5 | 2 | 3 | 1 | 0 | yes |
| 3 | 2026-11-30 | /sdd-batch | 4 | 3 | 2 | 0 | 0 | yes |

## Settled Decisions

<!-- Status: settled → superseded by D-m (only after a user-approved REOPEN) -->
| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | FR-4 means: the two fallback tags (ProfitLoss, StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest) are read from us-gaap only. ifrs-full Assets/Liabilities keep mapping as before (CAD, pre-existing), and existing tags stay taxonomy-blind. Docs must word the IFRS limit this way. | edgar_client.go:437-440 maps by tag name across all taxonomies; instantTags includes Assets/Liabilities (:196-198); a guard on every tag would trigger ErrFreshEmpty at internal/reconcile/plan.go:137-139 | settled |
| D-2 | 1 | A single fallbackTags set is the only source for both tagRank (rank 2) and the collectFilings taxonomy guard. A single prefer() comparator serves candSet.add (:261) and both trailingNetIncome picks (:737, :747). | three call sites repeat the rank-then-filed rule: edgar_client.go:261,737,747 | settled |
| D-3 | 1 | TTM precedence is rank-first, then earliest filed, evaluated after the PIT/unit filter. This narrows feature 222's earliest-filed rule to facts of the same rank, per FR-1. | edgar_client.go:731 filter precedes the picks at :737/:747; the bucket path only accepts same-filed facts (:464-467), so rank-first costs nothing there | settled |
| D-4 | 1 | AC-6 uses a BMO-shaped fixture: ifrs-full Assets (CAD) + ifrs-full ProfitLoss (CAD). It asserts a CAD quarterly period with net_income absent and ROE==nil, plus a direct collectFilings zero-niFacts assertion. | period_identity_test.go:236-251 (synFact has a taxonomy field); edgar_client.go:731 unit filter makes a USD-anchored fixture vacuous | settled |
| D-5 | 1 | R-4 literal-3 test fixtures stay at 3 (plan_test.go:26,30,79; audit_test.go:65,90; marketdata_service_test.go:3485,3493,3546,3709,3737,3778,3790; marketdata_repo_test.go:1080). They are self-consistent and none reads edgar.DerivationVersion. | marketdata_service_test.go:3490-3513 fakeHistSource uses literal-3 fresh periods; plan.go:79 derives current from fixture periods | settled |
| D-6 | 2 | The shared comparator takes named structs: type rankFiled{rank int; filed time.Time}; prefer(cand, cur rankFiled) bool. It is used by candSet.add (:261) and both trailingNetIncome picks (:737, :747). The derived-Q4 q{…} literal (:763) also sets rank. | Adversary r2 C-18: the four positional (int, time.Time) args compile silently when swapped across three call sites (edgar_client.go:261,737,747,763). | settled |
| D-7 | 2 | acceptance.feature AC-6 (lines 39-44) is rewritten in the same change to the D-4 shape. Given: ifrs-full Assets (CAD) at 2026-07-31 + ifrs-full ProfitLoss (CAD), no us-gaap. Then: a quarterly CAD period exists with no net_income, no stockholders_equity and a nil roe. | The current Given (ProfitLoss + Equity only) yields no period under D-1, because ownPeriod returns ok=false (edgar_client.go:498-502). | settled |
| D-8 | 2 | AC-5 is built from axpFacts/fetchAXP or from several opFlow facts with distinct earlier filed dates (four quarterly ProfitLoss facts within 350 days, :766). AC-7 fixtures include an Assets anchor. | opQ3 is a single-filing payload; trailingNetIncome needs n=4 quarters within the window (edgar_client.go:766). | settled |
| D-9 | 2 | A pinning test asserts that fiscal_period, period_end and filed_date are unchanged for the LYFT, AXP and ORCL fixtures after NCI-equity joins the stockholders_equity anchor key. fundamentals.md states that lower SingleMetricAnchors counts are expected audit output. | anchorKeys feed latestEnd at edgar_client.go:242,296,498; SingleMetricAnchors at :512-521 is reported at fundaudit/audit.go:117,178. | settled |
| D-10 | 2 | The fundamentals.md ratio-basis note says: the TTM at FY-end telescopes to FY and is exact; the TTMs at the next three quarter-ends carry the derived Q4's tag-basis offset (≤3 quarters of NCI). The rollout procedure restates the clear-and-re-run remedy for rows already failing the filer guard at v1/v2 (ADBT, HONA). | Derived Q4 at edgar_client.go:762-763; fails.md 2026-11-04 ratio-basis rule and 2026-11-18 fix-edgar-historical-fundamentals lane rehearsal. | settled |
| D-11 | 3 | The golden drift-guard fixture is extended with one us-gaap ProfitLoss fact at an existing NetIncomeLoss quarter end (must lose) and one at a quarter end with no primary fact (must win). derivationGolden[4] records the resulting hash, which must differ from v3. | Adversary r3: TestDerivationVersion_GoldenDriftGuard_feature223 (derivation_version_test.go:22-59) builds on axpFacts, which has only NetIncomeLoss/StockholdersEquity (ttm_roe_test.go:36), so an unchanged fixture would give v4 == v3 and pin nothing. | settled |
| D-12 | 3 | The collectFilings doc (edgar_client.go:433), the niFact doc (:697) and the tagRank comment (:244) are reworded in the same change to describe the ranked net_income flow fact (primary or us-gaap fallback). | edgar_client.go:433 and :697 say 'NetIncomeLoss flow fact' and become false once ProfitLoss feeds niFacts. CLAUDE.md behaviour 5. | settled |
| D-13 | 3 | A standalone rank-2 ProfitLoss Q4 at FY end is kept and suppresses the primary-derived Q4. This is pinned by one _feature377 test and one fundamentals.md sentence, with no new logic. | trailingNetIncome skips Q4 derivation when quarters[end] exists (edgar_client.go:752-753). The facts have different durations, so D-3 does not apply. | settled |
| D-14 | 3 | The AC-6 Given uses form 6-K (BMO's actual quarterly form) in place of 10-Q, keeping the D-7 shape. | formClass maps 6-K to periodQuarterly (edgar_client.go:380-381). | settled |

## Rejected Alternatives (locked)

<!-- Status: locked → reopened @ round N (user, context.md <ISO>) -->
| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Guard every tag (not only the fallbacks) to us-gaap/dei | It removes BMO's existing CAD rows anchored by ifrs-full Assets/Liabilities and fails BMO's backfill via ErrFreshEmpty (plan.go:137-139), an unrequested behaviour change | locked |
| R-2 | 1 | Pre-filter fallback niFacts whose end already has a primary fact, instead of a rank on niFact | Evaluated before the PIT cutoff, it wrongly suppresses an earlier ProfitLoss when the primary fact was filed after the cutoff, and annuals need a separate rule | locked |
| R-3 | 1 | AC-6 fixture with us-gaap Assets + ifrs-full ProfitLoss | The period is USD, so the CAD fact is unit-filtered at :731 regardless of the guard, and the test cannot fail | locked |
| R-4 | 2 | Skip the Q4 derivation when FY and in-year quarters differ in rank class | HSY-like filers drop to n<4 annualization and lose the feature-222 Q4; the bounded offset is cheaper to document | locked |
| R-5 | 2 | Map the fallback equity to a separate metric key merged in buildPeriod to freeze anchor identity | Adds a parallel metric key (DRY) and contradicts FR-2 'feeds the anchor' plus the AC-3/CARR dating; a pinning test suffices | locked |
| R-6 | 3 | Leave the golden fixture unchanged and record v4 == v3 hash as expected | The version entry would pin none of the fallback semantics, and a revert of the fallback map or rank would still pass the guard. | locked |
| R-7 | 3 | acceptTag(taxonomy, tag) helper in place of the inline guard at :441 | It adds a function for a single call site (YAGNI). The inline skip already covers both paths. | locked |
| R-8 | 3 | Add logic so a primary-derived Q4 overrides a standalone fallback Q4 | The facts have different durations and D-3 covers same-end, same-duration facts only. A pin test plus a doc line is enough (YAGNI). | locked |

## Objections

<!-- Status: open → closed @ round N (<how>) | waived @ round N (user) | reopened @ round N (user) -->
| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | [C-11/C-16] The FR-4 'ifrs-full not mapped' wording is false under the fallback-only guard; adopt the us-gaap-only-for-fallbacks wording in FR-4 and fundamentals.md | yes | closed @ round 2 (The r2 proposal adopts the D-1 wording verbatim in FR-4 and fundamentals.md and does not widen the guard. The AC-6 scenario-text gap is tracked separately as this round's new objection.) |
| O-2 | 1 | The AC-6 test design is vacuous; it must use the ifrs-full Assets+ProfitLoss CAD fixture plus a direct collectFilings assertion | yes | closed @ round 2 (The r2 proposal adopts the D-4 CAD ifrs-full Assets + ProfitLoss fixture and the direct collectFilings zero-niFacts assertion, with the guard at :441.) |
| O-3 | 1 | [C-16] The 348 @AC-5/@AC-7/@AC-8 version literal 3→4 CHANGE lacks a recorded operator decision; this is a gate precondition | no | closed @ round 3 (The binding operator decision of 2026-11-30 (C-16) sanctions the 3 to 4 CHANGE of 348:@AC-5/@AC-7/@AC-8. The edits at fix-edgar-historical-fundamentals.feature:51,72,83 land in the same change, and the orchestrator records the decision in context.md before the gate.) |
| O-4 | 1 | Rank-first TTM narrows feature 222's earliest-filed semantics across filings; it needs a ProfitLoss→NetIncomeLoss cross-filing switch test and proposer confirmation | no | closed @ round 2 (The r2 proposal confirms rank-first per FR-1 and specifies the ProfitLoss→NetIncomeLoss cross-filing switch test with as-of cutoffs on both sides of the switch filing.) |
| O-5 | 2 | [C-15/C-11] The acceptance.feature AC-6 Given clause (ifrs-full ProfitLoss + Equity only) describes a period that never exists under D-1; it must be rewritten to the D-4 ifrs-full Assets + ProfitLoss CAD shape in the same change | yes | closed @ round 3 (The r3 proposal adopts the D-7 AC-6 rewrite in full: ifrs-full Assets 1400000000000 CAD at 2026-07-31 + ifrs-full ProfitLoss 2000000000 CAD, no us-gaap. Then: a quarterly CAD period exists with no net_income, no stockholders_equity and a nil roe. The form was refined to 6-K.) |

## Reopen Petitions

<!-- Verdict: dropped (evidence not new — already on record at <ID>) | pending user | user reopened | user declined -->
| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
