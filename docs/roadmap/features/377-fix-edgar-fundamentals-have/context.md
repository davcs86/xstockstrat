# Context Log: fix-edgar-fundamentals-have

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-30 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md`: EDGAR fundamentals have no net income or ROE for filers that report under tags the derivation does not read
- Severity: SEV-3 (Severity field; single SEV token in report)
- Config-only fix possible: no → not Track B; SEV-3 → routed to SDD path (Track C)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenario), context.md
- Report sidecar stamped `triaged` / `ref: feature:377-fix-edgar-fundamentals-have`
- Affected services (from report): xstockstrat-marketdata
- Root cause hypothesis: see product-spec.md § Root Cause Hypothesis (from report)
- Recommended design depth: quick → `/sdd-design fix-edgar-fundamentals-have quick` (rationale: SEV-3, single service, no proto/migration anticipated, but the report states the fix itself is unsettled (which substitute tags — `ProfitLoss`, equity-including-NCI, `ifrs-full` — are economically equivalent is "a design question"), i.e. root cause of *what to read* is under investigation → rubric `quick`; recon may escalate if IFRS/currency handling needs a schema change)
- Development branch: feature/fix-edgar-fundamentals-have

## Session 2026-11-30 — sdd-review product-spec

- Product spec approved. Status: draft → spec-ready. Verdict: PASS WITH WARNINGS (0 fails, 0 Floor breaches).
- Warnings (8), with disposition:
  1. AC-6/AC-7 assert absence (nil `roe`, no `net_income`). Accepted: observable on the derived period. AC-6 already builds the fixture with a real `ifrs-full` `ProfitLoss` fact, which proves FR-4.
  2. FR-1 TTM mixed case and FR-2 D/E / anchor effect were uncovered. **Resolved:** added `@AC-9` (TTM sum across `NetIncomeLoss` and `ProfitLoss` quarters, roe 0.5) and `@AC-10` (D/E from the equity-including-NCI fallback, 2.0; D/E is `total_debt / stockholders_equity` at `edgar_client.go:874-876`).
  3. AC-8 hard-codes `DerivationVersion` 4 (currently `const DerivationVersion = 3`, `edgar_client.go:811`). Consistent. **Carry to design/spec:** `internal/edgar/derivation_version_test.go` needs a new golden hash under version 4.
  4. Only 6 of the 24 audit symbols were checked individually. Accepted: the other 18 are out of scope beyond what the generic FR-1/FR-2 fallbacks cover. The spec does not claim they are all fixed.
  5. Agent tool names (`query_fundamentals`, `screen_symbols`, `run_fundamentals_scan`) not verified against the tool catalog. **Carry to design:** recon to verify.
  6. NCI provenance: stored rows will not record which tag supplied the value. **Resolved:** product-spec Fix Scope now requires `fundamentals.md` to document the two fallbacks and their NCI approximation next to the FR-4 limit.
  7. `flowTags` (line 187) and `instantTags` (line 195) are single-tag maps, so the fix needs a precedence mechanism. **Carry to design.**
  8. Trading-domain checks skipped (non-trading EDGAR derivation fix). No action.
- Overlap findings: PASS — no config-key, proto field-number, migration-NNN or same-source-file collision. Of the 13 live features, only 320 (FMP/Finnhub clients) and 322 (marketdata Paper surface) name xstockstrat-marketdata, and neither touches EDGAR, `DerivationVersion`, `edgar_client.go` or `fundamentals.md`. Historical owners of `DerivationVersion`: 223 and 222 (not live).
- Recommended design depth: quick (single service, no proto, no migration, no overlap finding).

### OPERATOR DECISIONS (binding, recorded 2026-11-30)

- Standing authorization (operator instruction in Claude Code session session_01NpS3HUK8kHaucYF2BrRoae on 2026-11-30: design gate = 'Auto approve, but it should address all warnings in the impl-spec review loop'): the orchestrator auto-approves the design gate once rounds >= 2, no unresolved Floor (F-*) breach and no blocking objection remain, and every CHANGE to an existing @AC business rule is covered by an operator decision below.
- Impl-spec review loop: address EVERY warning (not only clearly-correct/cheap ones); anything that genuinely cannot be addressed must be recorded as an Open Thread with the reason.

## Session 2026-11-30 — sdd-batch design gate (round 2)

`/sdd-design fix-edgar-fundamentals-have` (full mode) is at its approval gate after round 2 (gate policy: auto). Per the grilling protocol, design.md is not written and status.md is unchanged (stays `spec-ready`). Debate register: `debate.md` (D-1..D-10, R-1..R-5, O-1..O-5).

## Open Threads

- **Approach:** All production edits are in `services/xstockstrat-marketdata/internal/edgar/edgar_client.go`, in one commit with the version bump (F-05):
  - Add `ProfitLoss` → `net_income` (flowTags) and `StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest` → `stockholders_equity` (instantTags) as rank-2 fallbacks. A single `fallbackTags` set drives both tagRank and a us-gaap-only guard. The guard applies to the fallback tags only; existing tags stay taxonomy-blind (D-1, D-2).
  - One `prefer(cand, cur rankFiled)` comparator (rank first, then earliest filed) is shared by candSet.add and both trailingNetIncome picks. The derived Q4 also carries rank (D-3, D-6).
  - `DerivationVersion` 3→4, with a new golden hash. fundamentals.md documents the FR-4 limit, the NCI approximation, the bounded derived-Q4 ratio-basis offset and the expected drop in SingleMetricAnchors (D-9, D-10).
  - acceptance.feature AC-6 is rewritten to the BMO-shaped ifrs-full Assets + ProfitLoss CAD fixture (D-4, D-7).
  - Tests are written RED first. They include the cross-filing switch test, the AC-5/AC-7 fixture construction (D-8) and the LYFT/AXP/ORCL anchor-identity pinning test (D-9).
  - The R-4 literal-3 fixtures stay at 3 (D-5).
- **Strongest open objection (blocking):**
  - O-3 [C-16]: the 348 @AC-5/@AC-7/@AC-8 version-literal 3→4 CHANGE (fix-edgar-historical-fundamentals.feature:51,72,83) has no operator decision on record. The standing authorization above does not name these ids. An explicit operator yes/no naming 348 @AC-5, @AC-7 and @AC-8 is needed before the gate can auto-approve. After the bump, fundaudit PostRepairVerdict reports FAIL lane-wide until the repair is re-run.
  - O-5 [C-15/C-11], also blocking: the current AC-6 Given (ifrs-full ProfitLoss + Equity only) derives no period under D-1. The rewrite is decided (D-7) but stays open until a proposal adopts it concretely.
- **Floor status:** no F-* breach found (adversary and synthesis agree).
- **Uncovered @AC changes:**
  - CHANGE without an operator decision: 348:@AC-5, 348:@AC-7 and 348:@AC-8.
  - PRESERVE: 348:@AC-1, 348:@AC-9 (filer guard holds; primary tags keep rank 1), 216:@AC-4 and 216:@AC-5.
  - EXTEND: 377:@AC-1..@AC-10.
- **Rollout note carried to spec:** the procedure must restate the clear-and-re-run remedy for rows already failing the filer guard at v1/v2 (ADBT, HONA).

```sdd-batch-design-state
{
  "round": 2,
  "synth": {
    "approach": "The mechanism is the r2 proposal, unchanged. The adversary's round-2 fixes are added below. All production edits are in services/xstockstrat-marketdata/internal/edgar/edgar_client.go, in one commit together with the version bump (F-05).\n\n1. **Vocabulary**\n   - Add \"ProfitLoss\":\"net_income\" to flowTags (:187).\n   - Add \"StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest\":\"stockholders_equity\" to instantTags (:195).\n   - One fallbackTags map[string]bool, declared next to them, is the only list of fallback tags (D-2).\n\n2. **Fallback-only us-gaap guard (D-1)**\n   - Add usGaapTaxonomy=\"us-gaap\" next to deiTaxonomy (:374).\n   - Extend the skip at :441 to: `(!isFlow && !isInstant) || (fallbackTags[tag] && taxonomy != usGaapTaxonomy)`. The guard then runs before the niFacts append (:446-449) and before the bucket adds.\n   - Existing tags stay taxonomy-blind.\n\n3. **Rank and comparator (D-2, revised signature per C-18)**\n   - tagRank (:245-250) returns Revenues 0, fallbackTags 2, anything else 1.\n   - Add `type rankFiled struct{ rank int; filed time.Time }` and `prefer(cand, cur rankFiled) bool`, which returns `cand.rank < cur.rank || (cand.rank == cur.rank && cand.filed.Before(cur.filed))`. The named challenger/incumbent structs replace the four positional args, so a swapped call no longer compiles silently.\n   - candSet.add (:258-263) keeps its `!ok ||` and calls prefer. Behaviour is unchanged.\n\n4. **Trailing-twelve-month precedence (D-3)**\n   - Add `rank int` to niFact (:699-703). Call toNIFact(d, unit, tagRank(tag)) at :447.\n   - Add rank to the local q struct (:724-727). The derived-Q4 q{…} literal (:763) also sets rank.\n   - The quarter pick (:737) and the FY pick (:747) become `!ok || prefer(...)`, still after the unit/PIT filter (:731).\n   - Fix the stale comments at :433 and :697 only.\n\n5. **Version and docs**\n   - Set DerivationVersion=4 (:811) and add a \"4 =\" line to the comment at :807-810.\n   - Add derivationGolden[4] in derivation_version_test.go:16-20, using the hash the test prints (R-5; expected to equal the v3 hash but unverified).\n   - fundamentals.md:\n     - Change 3→4 at :78 and :86.\n     - Add the FR-4 limit, worded as in D-1.\n     - Add the NCI-approximation note.\n     - Add a sharpened ratio-basis note: with rank-first, a Q4 derived as FY−3Q can carry the FY tag's basis while the in-year quarters carry the other (HSY-like split: NetIncomeLoss in the 10-K, ProfitLoss in the 10-Qs). The TTM ending at FY-end telescopes to FY and stays exact. The TTMs at the next three quarter-ends carry the Q4's offset of up to three quarters of NCI, within the accepted NCI approximation.\n     - State that a drop in SingleMetricAnchors counts (edgar_client.go:512-521, reported at fundaudit/audit.go:117,178) is expected audit output for filings currently anchored only by Assets.\n   - product-spec.md FR-4: reword in the D-1 form.\n   - **NEW: acceptance.feature AC-6 (lines 39-44) is rewritten in the same change to match D-4**, because the current text is unsatisfiable:\n     - Given: BMO companyfacts with ifrs-full Assets (CAD) at 2026-07-31, and ifrs-full ProfitLoss of 2000000000 CAD for 2026-05-01..2026-07-31, and no us-gaap namespace.\n     - Then: a quarterly CAD period ending 2026-07-31 exists, with no net_income, no stockholders_equity and a nil roe.\n\n6. **Tests, RED first (`Test…_feature377`, internal/edgar/)**\n   - AC-1..4, AC-9 and AC-10 use the opFlow/opInst/opQ3 fixtures (own_period_test.go:61,65,69).\n   - AC-5 (fallback TTM) is built from axpFacts/fetchAXP (ttm_roe_test.go:15,62), or from several opFlow facts with distinct earlier filed dates. It needs four quarterly ProfitLoss facts in one unit, filed on or before the cutoff, inside the 350-day window (:766). opQ3 alone is a single filing and cannot supply them.\n   - AC-7 includes an anchor fact (Assets) so the period exists.\n   - Same-end precedence on both paths: an earlier-filed ProfitLoss loses to NetIncomeLoss in the bucket path, in the TTM quarters and in the FY annuals (checked through the derived Q4).\n   - Cross-filing switch test with cutoffs on both sides of t2 (closes O-4).\n   - AC-6 per D-4: the CAD ifrs-full Assets + ProfitLoss fixture via synFact, plus a direct collectFilings assertion of zero niFacts and no net_income candidate.\n   - **NEW, anchor identity pinning:** fiscal_period, period_end and filed_date are unchanged for the LYFT, AXP and ORCL fixtures. Adding the NCI-equity tag to the stockholders_equity anchor key (:242, :296, :498) must not move any existing period's end.\n   - Regressions: AXP, and LYFT roe 0.942632 and 0.868791, unchanged.\n\n7. **R-4 literal-3 test fixtures stay at 3 (D-5).**\n\n8. **348 filer guard (@AC-9) holds**\n   - Primary tags keep rank 1, so every filerKeys value is reproduced.\n   - roe, D/E and P/B may change; they are outside filerKeys.\n   - The v4 replace pass re-runs lane-wide. The spec's rollout procedure must restate the clear-and-re-run remedy for rows already failing the guard at v1/v2 (ADBT, HONA; fails.md 2026-11-18).\n\n9. **Gate precondition, not resolvable by design**\n   - 348 @AC-5/@AC-7/@AC-8 (version literal 3→4 at fix-edgar-historical-fundamentals.feature:51,72,83) need an explicit operator yes/no that names those three ids, recorded in context.md.\n   - Once recorded, those suite literals are updated (C-16).\n   - Until it is recorded the design cannot auto-approve. After the bump, fundaudit PostRepairVerdict (audit.go:243-244) reports FAIL lane-wide until the repair is re-run.",
    "open_objections": [
      {
        "text": "[C-15/C-11] The acceptance.feature AC-6 Given clause (lines 41-44: ifrs-full ProfitLoss + Equity only) cannot be satisfied under D-1. ProfitLoss is dropped by the guard and Equity is unmapped, so ownPeriod returns ok=false (edgar_client.go:498-502) and 'that period' does not exist. The fix is folded into approach step 5: rewrite AC-6 to ifrs-full Assets (CAD) + ifrs-full ProfitLoss (CAD), with Then = a CAD quarterly period exists with no net_income, no stockholders_equity and a nil roe. It stays open until the next proposal adopts the edit concretely.",
        "blocking": true
      },
      {
        "text": "[C-16] O-3 (still open): the 348 @AC-5/@AC-7/@AC-8 version-literal 3→4 CHANGE has no operator decision on record. The context.md OPERATOR DECISIONS block holds only the standing authorization. This is a gate precondition: an explicit yes/no naming the three @AC ids is needed (fails.md fix-indicator-pane-warmup).",
        "blocking": true
      }
    ],
    "floor_breaches": [],
    "business_rule_changes": [
      {
        "ac_id": "348:@AC-5",
        "kind": "CHANGE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "348:@AC-7",
        "kind": "CHANGE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "348:@AC-8",
        "kind": "CHANGE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "348:@AC-9",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "348:@AC-1",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "216:@AC-4",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "216:@AC-5",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "377:@AC-1..@AC-10",
        "kind": "EXTEND",
        "covered_by_operator_decision": false
      }
    ],
    "rejected_alternatives": [
      "Guard every tag to us-gaap/dei (R-1): it removes BMO's existing CAD rows and triggers ErrFreshEmpty.",
      "Pre-filter fallback niFacts by end (R-2): the filter runs before the PIT cutoff and wrongly suppresses ProfitLoss.",
      "AC-6 fixture with us-gaap Assets + ifrs-full ProfitLoss (R-3): the test passes vacuously because of the unit filter at :731.",
      "Filed-first with rank as the tie-break on the TTM path: FR-1/AC-2 would then hold only within a single filing.",
      "prefer(r, filed, cr, cfiled) with four positional args: a swapped incumbent/challenger still compiles at three call sites. Lost to prefer(cand, cur rankFiled).",
      "Skip the Q4 derivation when the FY and in-year quarters differ in rank class: HSY-like filers drop to n<4 annualization and lose the feature-222 Q4. Documenting the bounded offset is cheaper.",
      "Map the fallback equity to a separate key merged in buildPeriod, to freeze anchor identity: it adds a parallel metric key (DRY) and breaks FR-2 'feeds the anchor' and the AC-3/CARR dating. A pinning test is enough.",
      "Convert the R-4 literal-3 fixtures to edgar.DerivationVersion: churn with no coverage gain (D-5)."
    ],
    "open_risks": [
      "The v4 golden hash is unverified until TestDerivationVersion_GoldenDriftGuard_feature223 runs (R-5).",
      "Mixed-tag (AVGO/HSY-like) filers re-derive with changed stored roe, D/E and P/B once n goes from below 4 to 4, or once a later comparative NetIncomeLoss passes the cutoff. Historical values change on the UI tile and in agent screens. Production magnitudes are not checked against live data.",
      "A derived Q4 (FY−3Q) can mix tag bases, so the TTMs at the three quarter-ends after FY carry up to three quarters of NCI offset. This is documented and accepted under the NCI approximation.",
      "Adding NCI-equity to anchorKeys can move a period's end if its NCI-equity end is later than the Assets/Liabilities/StockholdersEquity ends. This is pinned only by the LYFT/AXP/ORCL identity test, not by live data.",
      "The audit SingleMetricAnchors counts drop for Assets-only-anchored filings. This is expected, but it changes the 348 operator audit report numbers.",
      "After the bump, PostRepairVerdict reports FAIL lane-wide until the repair is re-run. Rows already failing the filer guard at v1/v2 (ADBT, HONA) need the clear-and-re-run remedy written into the procedure.",
      "BMO keeps EDGAR rows with no net_income/equity and gets no vendor fill (R-9, out of scope)."
    ],
    "constitution_rules_touched": [
      "F-05",
      "C-11",
      "C-15",
      "C-16",
      "C-18"
    ],
    "rationale": "The adversary found no Floor breach. I re-checked the r2 mechanism in code:\n- tagRank and candSet.add sit at edgar_client.go:245-263, and the change to them keeps their behaviour.\n- ownPeriod (:498-502) returns ok=false when a filing has neither an anchor nor a flow.\n\nI read acceptance.feature:39-44 and confirmed the new blocking gap. AC-6 still describes ifrs-full ProfitLoss + Equity only. Under D-1 that derives no period, so the scenario contradicts D-4. The fix is mechanical and folded into step 5. It stays open (blocking) because the proposal did not include it.\n\nO-3 is unchanged. context.md:36 holds only the standing authorization, which does not name 348 @AC-5/7/8. So the CHANGE rows stay covered_by_operator_decision=false, and the gate cannot auto-approve until the operator answers.\n\nClosures:\n- O-1: closed. FR-4 and the fundamentals.md wording are adopted verbatim in the D-1 form. The remaining AC-6 scenario-text defect is tracked as its own new objection.\n- O-2: closed. The test design matches D-4 and includes the direct collectFilings assertion.\n- O-4: closed. Rank-first is confirmed per FR-1, and the cross-filing switch test has cutoffs on both sides of the switch.\n\nThe adversary's non-blocking items are all cheap and are folded in, so they are recorded as decisions rather than left open:\n- the prefer struct signature and the derived-Q4 rank;\n- the AC-5/AC-7 fixture construction;\n- the anchor identity pinning test and the audit-count note;\n- the sharpened ratio-basis sentence;\n- the ADBT/HONA remedy.\n\nThe register is honoured: D-1..D-5 stand, R-1..R-3 are not re-proposed, and nothing is reopened. D-2 is kept; the signature refinement is a new decision and does not contradict it.",
    "register_delta": {
      "new_decisions": [
        {
          "text": "The shared comparator takes named structs: type rankFiled{rank int; filed time.Time}; prefer(cand, cur rankFiled) bool. It is used by candSet.add (:261) and both trailingNetIncome picks (:737, :747). The derived-Q4 q{…} literal (:763) also sets rank.",
          "evidence": "Adversary r2 C-18: the four positional (int, time.Time) args compile silently when swapped across three call sites (edgar_client.go:261,737,747,763)."
        },
        {
          "text": "acceptance.feature AC-6 (lines 39-44) is rewritten in the same change to the D-4 shape. Given: ifrs-full Assets (CAD) at 2026-07-31 + ifrs-full ProfitLoss (CAD), no us-gaap. Then: a quarterly CAD period exists with no net_income, no stockholders_equity and a nil roe.",
          "evidence": "The current Given (ProfitLoss + Equity only) yields no period under D-1, because ownPeriod returns ok=false (edgar_client.go:498-502)."
        },
        {
          "text": "AC-5 is built from axpFacts/fetchAXP or from several opFlow facts with distinct earlier filed dates (four quarterly ProfitLoss facts within 350 days, :766). AC-7 fixtures include an Assets anchor.",
          "evidence": "opQ3 is a single-filing payload; trailingNetIncome needs n=4 quarters within the window (edgar_client.go:766)."
        },
        {
          "text": "A pinning test asserts that fiscal_period, period_end and filed_date are unchanged for the LYFT, AXP and ORCL fixtures after NCI-equity joins the stockholders_equity anchor key. fundamentals.md states that lower SingleMetricAnchors counts are expected audit output.",
          "evidence": "anchorKeys feed latestEnd at edgar_client.go:242,296,498; SingleMetricAnchors at :512-521 is reported at fundaudit/audit.go:117,178."
        },
        {
          "text": "The fundamentals.md ratio-basis note says: the TTM at FY-end telescopes to FY and is exact; the TTMs at the next three quarter-ends carry the derived Q4's tag-basis offset (≤3 quarters of NCI). The rollout procedure restates the clear-and-re-run remedy for rows already failing the filer guard at v1/v2 (ADBT, HONA).",
          "evidence": "Derived Q4 at edgar_client.go:762-763; fails.md 2026-11-04 ratio-basis rule and 2026-11-18 fix-edgar-historical-fundamentals lane rehearsal."
        }
      ],
      "new_rejected": [
        {
          "text": "Skip the Q4 derivation when FY and in-year quarters differ in rank class",
          "why": "HSY-like filers drop to n<4 annualization and lose the feature-222 Q4; the bounded offset is cheaper to document"
        },
        {
          "text": "Map the fallback equity to a separate metric key merged in buildPeriod to freeze anchor identity",
          "why": "Adds a parallel metric key (DRY) and contradicts FR-2 'feeds the anchor' plus the AC-3/CARR dating; a pinning test suffices"
        }
      ],
      "new_objections": [
        {
          "text": "[C-15/C-11] The acceptance.feature AC-6 Given clause (ifrs-full ProfitLoss + Equity only) describes a period that never exists under D-1; it must be rewritten to the D-4 ifrs-full Assets + ProfitLoss CAD shape in the same change",
          "blocking": true
        }
      ],
      "closed_objections": [
        {
          "id": "O-1",
          "how": "The r2 proposal adopts the D-1 wording verbatim in FR-4 and fundamentals.md and does not widen the guard. The AC-6 scenario-text gap is tracked separately as this round's new objection."
        },
        {
          "id": "O-2",
          "how": "The r2 proposal adopts the D-4 CAD ifrs-full Assets + ProfitLoss fixture and the direct collectFilings zero-niFacts assertion, with the guard at :441."
        },
        {
          "id": "O-4",
          "how": "The r2 proposal confirms rank-first per FR-1 and specifies the ProfitLoss→NetIncomeLoss cross-filing switch test with as-of cutoffs on both sides of the switch filing."
        }
      ],
      "reopen_petitions": [],
      "reopened": []
    }
  },
  "floor_breaches": []
}
```

## Session 2026-11-30 — sdd-design

### OPERATOR DECISIONS (binding, recorded 2026-11-30)

- Operator decision 2026-11-30 (C-16, closes O-3): **YES**. The EDGAR DerivationVersion bump 3 → 4 is sanctioned. The existing business rules **348:@AC-5**, **348:@AC-7** and **348:@AC-8** in `services/xstockstrat-marketdata/acceptance/fix-edgar-historical-fundamentals.feature` (lines 51, 72, 83) change from "derivation version 3" to "derivation version 4" in the same change.

### Summary

- **Phase 0 Recon:** recon.md was already written.
  - Service: xstockstrat-marketdata.
  - Key reuse patterns: the `tagRank`/`candSet.add` precedence (`edgar_client.go:245-264`) and the feature 223 `DerivationVersion` + golden mechanism.
- **Phase 1 Grilling:** 3 rounds (full). Round 3 was SOUND, with no blocking objection. The design was auto-approved under the standing operator authorization.
- **Chosen approach:**
  - Add the rank-2 us-gaap-only fallbacks `ProfitLoss` → net_income and the NCI-inclusive equity tag → stockholders_equity. One `fallbackTags` set drives both the rank and the guard.
  - A shared `prefer(cand, cur rankFiled)` comparator handles the bucket and TTM picks.
  - DerivationVersion goes 3 → 4. The golden fixture gets two ProfitLoss facts (D-11).
  - Stale comments are reworded (D-12). AC-6 is rewritten to the BMO 6-K CAD shape (D-7, D-14). The 348 version literals change from 3 to 4.
- **Rejected:** R-1..R-8, including:
  - guard all tags;
  - pre-filter niFacts;
  - a USD-anchored AC-6;
  - skip a mixed-rank Q4;
  - a separate equity key;
  - an unchanged golden;
  - an acceptTag helper;
  - a Q4 override logic.
- **Constitution rules touched:** F-05, C-11, C-15, C-16, C-18. Floor breaches: none.
- **Status:** spec-ready → design-approved. Artifacts: recon.md, debate.md, design.md.

## Decisions

- The approach is design.md § Chosen Approach (D-1..D-14). The derivation change, the version bump and the golden hash land in one commit (F-05).
- 348:@AC-5/@AC-7/@AC-8 version literal 3 → 4 is a CHANGE, covered by the operator decision above.

## Open Threads

- [ ] The v4 golden hash must differ from v3's `52430c20…`. If it does not, the fixture extension is not exercising the fallback. Target: the version-bump/golden step.
- [ ] Mixed-tag (AVGO/HSY-like) filers re-derive with changed stored roe, D/E and P/B, so historical values change on the UI tile and in agent screens. Production magnitudes are unverified. Target: the rollout/verification step.
- [ ] The derived Q4 can mix tag bases (≤3 quarters NCI offset in the TTMs after FY). This is documented and accepted. Target: the fundamentals.md docs step.
- [ ] A standalone fallback Q4 at FY end takes priority over a primary-derived Q4 (`edgar_client.go:752-753`). Target: the standalone-Q4 pin test and docs step.
- [ ] NCI-equity in anchorKeys could move a period's end. The move is bounded by `latestEnd` and the filer guard (`plan.go:157-170`). Target: the LYFT/AXP/ORCL anchor-identity pin test step.
- [ ] SingleMetricAnchors audit counts drop for filings anchored only by Assets. This is expected. Target: the docs step.
- [ ] PostRepairVerdict reports FAIL lane-wide until the repair is re-run after the bump, and ADBT/HONA need clear-and-re-run. Target: the rollout procedure step.
- [ ] Edit the 348 suite literals at :51/:72/:83 in the same change. The operator decision is now recorded above. Target: the acceptance/business-rule step.
- [ ] BMO keeps EDGAR rows with no net_income/equity and gets no vendor fill. Out of scope, so no target step.
- [ ] Impl-spec review loop: address every warning. Record anything that cannot be addressed here, with the reason.

## Session 2026-11-30 — sdd-spec

- Wrote implementation-spec.md with 6 steps. Status: design-approved → implementation-ready. The steps:
  1. docs: AC-6 rewrite to the D-7/D-14 BMO 6-K CAD shape, and FR-4 reworded to D-1.
  2. test: `internal/edgar/fallback_tags_test.go` with 14 `_feature377` tests, plus the golden-fixture extension (D-11).
  3. service: the `edgar_client.go` changes, `DerivationVersion` 4 and `derivationGolden[4]`. **Steps 2–3 are one atomic unit (F-05).**
  4. docs: the 348 suite literals 3 → 4 (C-16 CHANGE, covered by the operator decision above).
  5. docs: `fundamentals.md`.
  6. docs: a version-4 re-derive section in `docs/runbooks/historical-backfill.md` (ADBT/HONA remedy, canary, C-14 surface checks).
- Key codebase findings:
  - Edit points in `edgar_client.go`:
    - the guard at `:441`, ahead of the niFacts append (`:446-450`) and the bucket adds (`:473`, `:479`);
    - `tagRank` at `:244-250`;
    - `candSet.add` at `:260-261`;
    - `niFact` at `:699-703`;
    - `toNIFact` at `:705`, with a single caller at `:447`;
    - the TTM picks at `:737`, `:747` and `:763`;
    - `DerivationVersion` at `:811`.
  - `niFact` test literals use named fields (`ttm_roe_test.go:93,106`), so adding `rank` compiles.
  - The tests go through `FetchHistorical`/`DeriveHistorical`/`collectFilings` only, so the RED is a behaviour failure, not a compile failure.
  - `opQ3` hardcodes label `Q3-2026` (`own_period_test.go:69-80`), so it serves only the 2026-09-30 scenarios (AC-3, AC-9, AC-10). AVGO, JEF, HSY and BMO dates use `synCF`/`deriveSyn` + `periodEnding` (`period_identity_test.go:254,280,59`). Both are recon REUSE helpers. This refines design step 9's helper choice; it is not a change of approach.
  - The real LYFT/ORCL/CRWD fixtures carry no NCI-equity tag, so the D-9 anchor-identity pin injects a copy of every StockholdersEquity datum (val+1) and compares identity lists.
  - Pins that pass before the fix are AC-2, AC-4, AC-6, the FY-annual precedence test and the anchor pin. They are proven by Step 3's three mutation checks (insights 2026-11-18).
- Spec refinements of design (evidence-backed, no approach change):
  - The `trailingNetIncome` doc (`:720-722`) and the `:744` comment also say "earliest filed". They are reworded with the D-12 comments, because they become false once rank decides first.
  - Design Open Risk 7 ("PostRepairVerdict FAIL lane-wide until re-run") is narrower in code. `PostRepairVerdict` fails a symbol only on a guard trip, a derive error or a planned delete/insert, never on version alone (`internal/fundaudit/audit.go:226-249`). A v3 row whose identity v4 reproduces is Identical and is re-derived in place (`internal/reconcile/plan.go:84-103`). So only the symbols with new fallback-anchored periods or a moved anchor plan inserts/deletes before the backfill. Step 6 states this as expected output, not failure.

## Decisions

- design.md § Chosen Approach is carried into the spec unchanged. Steps 2–3 land together. The literal-3 fixtures stay (D-5); the call-site grep confirms none reads `edgar.DerivationVersion`.
- The C-14 surfaces (UI ROE tile, Agent tools) get no code step, per the product spec's "no code change". Step 6's rollout procedure carries their post-deploy checks.
- At launch, `@AC-1..@AC-10` are promoted with `@feature-377` into the new `services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature` (EXTEND).

## Open Threads

Design threads (session above) and the step that closes each:
- [ ] v4 golden ≠ v3 → Step 3, instruction 7.
- [ ] Production magnitudes → Step 6, canary, which records before/after roe and D/E.
- [ ] Derived-Q4 basis, standalone-Q4 and SingleMetricAnchors → Step 5.
- [ ] Anchor move → the Step 2 pin, test 14.
- [ ] Rollout and ADBT/HONA → Step 6.
- [ ] 348 literals → Step 4.
- [ ] BMO vendor fill: out of scope, no step.

Still open:
- [ ] Impl-spec review loop: address every warning, and record here, with the reason, anything that cannot be addressed.

## Session 2026-11-30 — sdd-review impl-spec (advisory)

- Result: 0 failures, 5 warnings, 0 Floor breaches (PASS WITH WARNINGS). Overlap: WARN (a file collision with 320; no migration, proto field, config key or env var collision). Advisory: lifecycle unchanged (`implementation-ready`).
- Addressed in implementation-spec.md (re-verified against the code on 2026-11-30):
  - [x] Step 3 instruction 5 said "five comments" but listed four bullets and ended with a fragment. It now says "four more"; the fifth (`tagRank`, `:244`) is reworded in instruction 3. The fragment is a full sentence: the `:720-722` and `:744` comments say "earliest filing"/"Earliest-filed" (confirmed in `edgar_client.go`).
  - [x] Golden hash count. `grep -c 52430c20… derivation_version_test.go` returns 2 today. `:18-19` are map entries 2 and 3, not a comment. Step 2's evidence now says so and forbids a comment that quotes the hash. Step 3's expected count of 2 stands.
  - [x] Pre-fix RED/pass split not run (tdd-gate). Step 2 now says the split comes from reading the code. The executor must run the RED command before Step 3, compare the failing set, and log any difference in the Deviation Log and here. The run itself stays open (below).
  - [x] C-14: Step Dependencies now says the UI ROE tile and Agent tools are deferred to Step 6's post-deploy checks (product spec: "no code change").
  - [x] Lands-with: Step 2's **Lands with** field and Step Dependencies now say one commit for Steps 2+3, made after Step 3's verification. The Step 2 tree is never committed alone (F-05).
  - [x] Overlap with 320 `fix-vendor-key-in-url` (in-progress) on `services/xstockstrat-marketdata/docs/fundamentals.md`. 320 appends after `:72`; 377 Step 5 edits `:78`, `:86` and later paragraphs. Step Dependencies and Step 5 now record it: no merge-order constraint, and whichever merges second rebases and re-greps anchors by text. This corrects the product-spec review's overlap PASS line above, which said 320 does not touch `fundamentals.md`.
- Still open (carried into execution; announce at each /sdd-execute checkpoint, C-02/P-03):
  - [ ] Step 2: run the pre-fix RED command and confirm the failing set is tests 1, 3, 5, 7, 8, 9, 10, 11 (the 2026-03-31 side) and 13. This cannot be done in a docs-only review, because it needs the Step 2 test file on the tree. Target: /sdd-execute Step 2, before Step 3.
  - [ ] 320/377 `fundamentals.md` rebase: whichever merges second re-greps Step 5's (or 320 Step 6's) anchors by text. Target: the second integration PR.

## Open Threads

- [ ] Pre-fix RED split for Step 2 tests 1-14 is reasoned, not run. Confirm it at /sdd-execute Step 2.
- [ ] 320 and 377 both edit `services/xstockstrat-marketdata/docs/fundamentals.md` (different regions). The feature that merges second rebases it.

## Session 2026-11-30 — sdd-execute sequential (sdd-batch-execute)

- Up-front confirmation (operator-approved record, binding, verbatim):
  `{"dev":"671d05ddf8cbd01352e7cdbdd9c1e79f01c2ca39","directive":"conditional","mainDev":"7233c52d41ddeede8d961071c628ea6b5591cc26","mismatches":[{"detail":"Small line-number drift only. Every symbol and fact the spec relies on is present, and both Files paths are correct: fallback_tags_test.go does not exist yet (it is a create), and derivation_version_test.go exists. (1) period_identity_test.go: fixtureLYFT is at :26, not :24-25. :24 is fixtureORCL and :25 is fixtureCRWD; loadFixture :29, periodEnding :59, identityList :117, synFact :236, synFiling :241, synCF :254 and deriveSyn :280 all match. (2) ttm_roe_test.go: axpFacts' NetIncomeLoss and StockholdersEquity map entries are at :36-37 (the return block is :35-37), not :33-35. The niUnits slice is at :22-30 (entries :23-29), not :21-27. The claim that no standalone Q4-2025 fact exists still holds; Q4 is derived from FY 7200e6 at :26. axpAccn/axpForm :42-48, periodByFP :51, fetchAXP :62 and the niFact literals at :93/:106 match. derivation_version_test.go matches: golden map :16-20, gaap assignments :28-30, lookup :55, and grep -c of the 52430c20... hash is 2. No ProfitLoss, NCI-equity tag or _feature377 reference exists in the service. The CRWD/LYFT/ORCL testdata us-gaap keys contain no NCI-equity tag (confirmed). Tooling note, not a blocker: the host golangci-lint is v2.5.0 built with go1.25.1, but v2.14.0 is required. tooling-setup.md documents the install (GOTOOLCHAIN=go1.27.0 go install ...@v2.14.0). Go 1.27.0 is available: go.mod is at go 1.27.0, and GOTOOLCHAIN=auto auto-downloaded go1.27.0 from the module proxy.","n":2},{"detail":"Line drift of about 1 in docs/runbooks/historical-backfill.md. The canary trigger_backfill(...) is at :221-225, not :220-224. The pass condition 'derivation_version < 3' is at :230, not :229. The Lane B paragraph is at :247-251, not :247-250. The :148 section heading and the :199 'Repair after the version-3 deploy (feature 348)' heading match. Also, cmd/fundamentals-audit/main.go defines -from at :66 and -post-repair-failed at :68. The spec cites :29,:62; :29 is the usage line that names all three flags. audit.go PostRepairVerdict :226-249 and reconcile/plan.go :84-103 (the Identical path) match. No runbook mentions ADBT or HONA; the remedy is in docs/roadmap/ledger/fails.md:4209. The file exists.","n":6}],"pending":[1,2,3,4,5,6],"specHash":"367d7730edc8f65afe7909c1a49ce0d4b26685ee"}`
- Merged `origin/main-dev` 7233c52d4 into the feature branch (`2296ed87c`). The merge was clean, the resolver had nothing to resolve, and ledger-guard reported clean.
- Re-spec (directive conditional, steps 2 and 6): only line-number anchors in Codebase Evidence changed (Step 6 Instructions' Lane B anchor too). No instruction semantics changed. respec(fix-edgar-fundamentals-have) commits on `origin/main-dev..HEAD` (first-parent):
  - `572ded927` respec(fix-edgar-fundamentals-have): align steps 2,6 with current codebase
  - `44cd55af4` respec(fix-edgar-fundamentals-have): align steps 2,6 with current codebase — feature.md
  - `0d2fee8f2` respec(fix-edgar-fundamentals-have): align steps 2,6 with current codebase — status.md
- Tooling setup (steps 1-6): go1.27.0 ✓ · golangci-lint ✗ v2.5.0 on host (install the pinned v2.14.0 at Step 2/3 per tooling-setup.md) · docs steps need no tooling.
- Status `implementation-ready` → `in-progress`.

```sdd-batch-setup
{"mainDev":"7233c52d41ddeede8d961071c628ea6b5591cc26","date":"2026-11-30"}
```

### Step 1 — docs: rewrite `@AC-6` to the BMO 6-K CAD shape and reword FR-4 [done]
- Rewrote `@AC-6` (acceptance.feature:39-45) to the D-7/D-14 shape: ifrs-full `Assets` + `ProfitLoss` in CAD in one 6-K, a CAD quarterly period exists with no net_income/equity/roe; tag line unchanged. Reworded FR-4 (product-spec.md:81-88) to the D-1 meaning (fallback tags us-gaap only; existing tags stay taxonomy-blind). TDD: N/A (docs).
- Verification (`.sdd-logs/v-1.log`): counts 1,1,0,1,1,0 as expected; `exit=1` is the final `grep -c`'s no-match status for its expected 0. The block's closing `)` was placed on its own line because the fence's last line ends in a comment.
- Files modified: `docs/roadmap/features/377-fix-edgar-fundamentals-have/acceptance.feature`, `docs/roadmap/features/377-fix-edgar-fundamentals-have/product-spec.md`
- Deviations: none

### Step 2 — test: fallback-tag tests (`_feature377`) and the golden-fixture extension [done]
- Atomic unit with Step 3 (one commit). Created `internal/edgar/fallback_tags_test.go` with the 14 `_feature377` tests (fixtures via `deriveSyn`/`opQ3`/`collectFilings`; the NCI-equity tag name declared once as `nciEquityTag`) and extended the feature 223 golden fixture with the two AXP `ProfitLoss` facts (D-11).
- TDD red (`.sdd-logs/v-2.log`, `exit=1`): FAIL on exactly tests 1, 3, 5, 7, 8, 9, 10, 11 (2026-03-31 side: "roe nil, want 1.2") and 13 ("roe = 0.5, want 0.55"), no build error; pins 2, 4, 6, 12, 14 and the golden guard (v3 hash) passed. The first run (`v-1.log`) passed test 9; see Deviation Log (AC-9 companion added). AC-1 red: "net_income = 0 (present false), want 5e9" → green: passed.
- Green (`.sdd-logs/v-3.log`, `exit=0`): `_feature377` ok; the union `-v` run shows 47 PASS; `go test ./... -race` all ok, `total: (statements) 87.6%`; golangci-lint v2.14.0 `0 issues.`; NCI-tag grep count `1` (the `nciEquityTag` const only, C-13).
- Files modified: `services/xstockstrat-marketdata/internal/edgar/fallback_tags_test.go`, `services/xstockstrat-marketdata/internal/edgar/derivation_version_test.go`
- Deviations: AC-9 test strengthened (spec arithmetic slip: pre-fix roe is 0.5, not 1.0); golangci-lint run from `/root/go/bin`. Full detail in the Deviation Log.

### Step 3 — service: us-gaap-only ranked fallbacks, shared `prefer`, `DerivationVersion` 4 + golden [done]
- Atomic unit with Step 2. `edgar_client.go`: `ProfitLoss` → net_income and the NCI-inclusive equity tag → stockholders_equity; one `fallbackTags` set drives `tagRank` 2 and the us-gaap-only guard (`usGaapTaxonomy`); `rankFiled`/`prefer` shared by `candSet.add` and both `trailingNetIncome` picks; `niFact.rank` via `toNIFact(d, unitKey, tagRank(tag))`; the derived Q4 carries rank; D-12 comments reworded; `DerivationVersion = 4` with a "4 =" history line.
- Golden: `derivationGolden[4] = "43cc4c85…"`, which differs from the v3 `52430c20…`, so the fixture exercises the fallback (closes the "v4 golden ≠ v3" open thread).
- Mutation checks (each reverted; file `cmp`-identical afterwards): (a) tagRank 1 for fallbacks → AC-2, AC-4, cross-filing switch, FY-annual precedence and anchor-identity pin fail; (b) guard dropped → AC-6 fails; (c) TTM picks filed-only → cross-filing switch and FY-annual precedence fail. No survivor.
- Green (`.sdd-logs/v-4.log`, `exit=0`): `const DerivationVersion = 4` at :834; `4: "43cc4c85…"` at :20; v3 hash count `2`; guard at :460; `go test ./internal/edgar/` ok; `-race` suite `total: (statements) 87.6%`; golangci-lint `0 issues.`. Config-key wiring gate: N/A (no config key).
- Files modified: `services/xstockstrat-marketdata/internal/edgar/edgar_client.go`, `services/xstockstrat-marketdata/internal/edgar/derivation_version_test.go`
- Deviations: none beyond the unit's two Deviation Log entries

### Step 4 — docs: feature 348 durable suite, derivation version 3 → 4 (C-16 CHANGE) [done]
- Changed `derivation version 3` → `derivation version 4` on `fix-edgar-historical-fundamentals.feature:51` (348 `@AC-5`), `:72` (`@AC-7`) and `:83` (`@AC-8`), per the 2026-11-30 operator decision; `:79`'s pre-fix "version 2" and all tags untouched. TDD: N/A (docs). Config-key wiring gate: N/A (no config key).
- Verification (`.sdd-logs/v-1.log`, `exit=0`): `grep -c` → `0`; `grep -n` → lines 51, 72, 83; `1 file changed, 3 insertions(+), 3 deletions(-)`. The block's closing `)` sits on its own line because the fence's last line ends in a comment (as in Step 1).
- Closes the "348 literals → Step 4" open thread.
- Files modified: `services/xstockstrat-marketdata/acceptance/fix-edgar-historical-fundamentals.feature`
- Deviations: none

### Step 5 — docs: `fundamentals.md` — version 4, the FR-4 limit, the NCI approximation and its edges [done]
- `services/xstockstrat-marketdata/docs/fundamentals.md`: version 3 → 4 at `:78` and `:86`; the NCI-equity us-gaap fallback added to the anchor list (`:94-96`); three notes under the ratio-bases paragraph (D-10 telescoping / at most three quarters of NCI offset, D-13 standalone fallback Q4, D-9 lower `single_metric_anchors`); a new "**EDGAR tag fallbacks (feature 377).**" paragraph (`:160-173`) with the precedence rule, the NCI approximation and the IFRS (FR-4, D-1) limit. The new paragraph sits directly after the own-period-selection paragraph instead of splitting it. TDD: N/A (docs). Config-key wiring gate: N/A (no config key).
- Verification (`.sdd-logs/v-1.log`, `exit=0`): `grep -c "version 3"` → `0`; "version 4" at 78 and 86; "EDGAR tag fallbacks (feature 377)" at 160; `ifrs-full` at 169, 171; `single_metric_anchors` at 150; `telescopes` at 145.
- Closes the "Derived-Q4 basis, standalone-Q4 and SingleMetricAnchors → Step 5" open thread.
- Files modified: `services/xstockstrat-marketdata/docs/fundamentals.md`
- Deviations: none

### Step 6 — docs: runbook — re-derive after the version-4 deploy (rollout, ADBT/HONA remedy, surface checks) [done]
- Added "**Re-derive after the version-4 deploy (feature 377).**" to `docs/runbooks/historical-backfill.md` (`:253-287`), directly after the version-3 Lane B paragraph: pre-merge audit at `-stored-version 3` with its three expected non-failure outputs, the ADBT/HONA clear-and-re-run remedy (from `fails.md:4209`), deploy, the 9-symbol canary with unchanged/new values and the before/after `roe`/`debt_to_equity` record, pass conditions as version-3 step 8 with `derivation_version < 4` and `-stored-version 4`, and the C-14 `screen_symbols` / ROE-tile checks. The ADBT/HONA `trigger_backfill` re-run is ordered "after step 3" so it derives at version 4. TDD: N/A (docs).
- Verification: before the edit (`.sdd-logs/v-1.log`) there were no matches and `exit=1`. After it (`.sdd-logs/v-2.log`, `exit=0`) the greps hit lines 253, 282, 265, 283 and 286.
- Config-key wiring gate `--final` (`.sdd-logs/v-3.log`, `exit=0`): two baseline `REPORTED:` lines (analysis `marketdata/fundamentals.provider`, trading `platform/trading_state`: readers-disagree). Neither is a key this feature touches, so neither blocks.
- Closes the "Rollout and ADBT/HONA → Step 6" and "Production magnitudes → Step 6" open threads. The magnitudes themselves are recorded at the live canary run.
- Status `in-progress` → `code-completed`.
- Files modified: `docs/runbooks/historical-backfill.md`
- Deviations: none

## Session 2026-11-30 — sdd-batch-execute promotion plan (awaiting operator confirm)

```sdd-batch-promotion-plan
## Promotion plan — fix-edgar-fundamentals-have (feature 377)

### Verdicts
| @AC | target suite (path) | CREATE/APPEND | verdict | note |
|---|---|---|---|---|
| AC-1 | services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature | CREATE | NEW | Subject is `edgar.Client.FetchHistorical` (marketdata). No existing marketdata scenario asserts substitute-tag (`ProfitLoss`, `StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest`) derivation. |

### Ready-to-write blocks
--- /home/user/xstockstrat/services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature (CREATE) ---
# Promoted from docs/roadmap/features/377-fix-edgar-fundamentals-have/acceptance.feature
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-377` tag.
# Durable business rules xstockstrat-marketdata already guarantees — a rule enters only by promotion
# from a reviewed feature acceptance.feature, never by hand-authoring.

Feature: xstockstrat-marketdata — EDGAR fundamentals derive net income and ROE from substitute standard tags
  Regression guard for defect report docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md: EDGAR fundamentals have no net income or ROE for filers that report under tags the derivation does not read.

  @AC-1 @regression @feature-377
  Scenario: A filer reporting net income and equity under substitute standard tags still gets net income, equity and ROE
    Given the SEC companyfacts for AVGO (CIK0001730168) carry quarterly `ProfitLoss` and `StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest` facts after 2019 and no `NetIncomeLoss` / `StockholdersEquity` facts after 2019
    When `edgar.Client.FetchHistorical` derives the quarterly periods after 2019
    Then each period carries a `net_income` in `extra_metrics` and a non-nil `roe`, or the EDGAR lane documents the gap as a deliberate limit
    And no value is fabricated for a period that has no fact under any accepted tag

### Notes / ambiguities / conflicts
- Service attribution: the Then asserts on `edgar.Client.FetchHistorical` output, which lives in xstockstrat-marketdata. I found no Reviewers table in feature.md (grep for "Reviewers" returned nothing), so attribution rests on the scenario subject.
- The source scenario carries `@AC-1 @regression` and no `@FR-*` tag. I did not invent one; the block keeps the tags as they are and adds `@feature-377`. If the orchestrator expects an `@FR-n` tag (rule 3), check product-spec.md and add it, because this plan does not guess it.
- Dedup: grepping for `feature-377` across all *.feature files found nothing, so there is no DUP. Related marketdata suites are fix-edgar-quarterly-roe (222, TTM ROE basis), fix-fundamentals-roe-unit (340, ROE as a fraction), fix-edgar-companyfacts-decode and fix-stored-edgar-periods. None asserts the substitute-tag fallback, so there is no OVERLAP. No CONFLICT: 222 AC-3 says annual ROE is unchanged, and 377 does not touch that.
- The Then clause is disjunctive ("or the EDGAR lane documents the gap as a deliberate limit"). I kept it verbatim as the source has it, and it is promoted unchanged.
- docs/sdd/business-rules/platform.feature is not a target. The guarantee is single-service.
- The acceptance/ directory already exists for marketdata, so no lazy creation is needed.
- I read the source from the working tree at docs/roadmap/features/377-fix-edgar-fundamentals-have/acceptance.feature. I did not read origin/feature/fix-edgar-fundamentals-have, because I had no git access. The orchestrator should confirm the branch copy matches.

### Coverage check
- Source scenarios: 1. Planned (NEW+DUP+OVERLAP): 1 (NEW). Every @AC-* is accounted for and none were skipped.
```

## Session 2026-11-30 (main session — corrected C-16 promotion plan, awaiting operator confirm)

- The earlier `sdd-batch-promotion-plan` block was planned from the stale main-dev copy of acceptance.feature (1 scenario). The plan below is built from the branch's scenarios. The LAST block is authoritative.

```sdd-batch-promotion-plan
## Promotion plan - fix-edgar-fundamentals-have (feature 377) — CORRECTED 2026-11-30 (main session)

Supersedes the earlier block above: that plan was built from the stale main-dev copy of acceptance.feature
(1 triage-era scenario). This plan is built from acceptance.feature on origin/feature/fix-edgar-fundamentals-have (10 scenarios).

### Verdicts
| @AC | target suite (path) | CREATE/APPEND | verdict | note |
|---|---|---|---|---|
| AC-1 | services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature | CREATE | NEW | |
| AC-2 | services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature | CREATE | NEW | |
| AC-3 | services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature | CREATE | NEW | |
| AC-4 | services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature | CREATE | NEW | |
| AC-5 | services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature | CREATE | NEW | |
| AC-6 | services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature | CREATE | NEW | |
| AC-7 | services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature | CREATE | NEW | |
| AC-8 | services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature | CREATE | NEW | |
| AC-9 | services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature | CREATE | NEW | |
| AC-10 | services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature | CREATE | NEW | |

### Ready-to-write blocks
--- services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature (CREATE) ---
# Promoted from docs/roadmap/features/377-fix-edgar-fundamentals-have/acceptance.feature at integration
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-377` tag.
# Durable business rules xstockstrat-marketdata already guarantees — a rule enters only by promotion
# from a reviewed feature acceptance.feature, never by hand-authoring.

Feature: fix-edgar-fundamentals-have (bug fix)
  Regression guard for defect report docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md: EDGAR fundamentals have no net income or ROE for filers that report under tags the derivation does not read.
  Fixture values are synthetic companyfacts shaped after the named filer (AVGO, CARR/HSY/SNOW, BMO); all amounts are USD unless stated.

  @AC-1 @FR-1 @regression @feature-377
  Scenario: A quarter tagged only with us-gaap ProfitLoss gets net income (AVGO shape)
    Given companyfacts for AVGO (CIK0001730168) with a us-gaap `ProfitLoss` fact of 5000000000 for the quarter 2026-05-04 to 2026-08-02
    And no us-gaap `NetIncomeLoss` fact for that quarter
    When `edgar.Client.FetchHistorical` derives the quarter ending 2026-08-02
    Then that period's `net_income` in `extra_metrics` is 5000000000

  @AC-2 @FR-1 @regression @feature-377
  Scenario: NetIncomeLoss wins over ProfitLoss for the same quarter (JEF shape)
    Given companyfacts for JEF with a us-gaap `NetIncomeLoss` fact of 150000000 and a us-gaap `ProfitLoss` fact of 160000000 for the quarter 2023-03-01 to 2023-05-31
    When `edgar.Client.FetchHistorical` derives the quarter ending 2023-05-31
    Then that period's `net_income` in `extra_metrics` is 150000000

  @AC-3 @FR-2 @regression @feature-377
  Scenario: A balance sheet tagged only with equity including NCI gets stockholders' equity (CARR/HSY/SNOW shape)
    Given companyfacts for CARR with a us-gaap `StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest` instant fact of 15000000000 at 2026-09-30 in a 10-Q
    And no us-gaap `StockholdersEquity` fact at 2026-09-30
    When `edgar.Client.FetchHistorical` derives the quarter ending 2026-09-30
    Then that period's `stockholders_equity` is 15000000000

  @AC-4 @FR-2 @regression @feature-377
  Scenario: StockholdersEquity wins over equity including NCI at the same date
    Given companyfacts for HSY with a us-gaap `StockholdersEquity` instant fact of 4600000000 and a us-gaap `StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest` instant fact of 4650000000, both at 2025-12-31
    When `edgar.Client.FetchHistorical` derives the annual period ending 2025-12-31
    Then that period's `stockholders_equity` is 4600000000

  @AC-5 @FR-3 @regression @feature-377
  Scenario: A quarter derived from both fallbacks gets a trailing-twelve-month ROE (AVGO shape)
    Given companyfacts for AVGO with us-gaap `ProfitLoss` facts of 5000000000 for each of the four quarters ending 2025-11-02, 2026-02-01, 2026-05-03 and 2026-08-02
    And a us-gaap `StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest` instant fact of 80000000000 at 2026-08-02
    And no us-gaap `NetIncomeLoss` or `StockholdersEquity` facts after 2019-11-03
    When `edgar.Client.FetchHistorical` derives the quarter ending 2026-08-02
    Then that period's `roe` is 0.25

  @AC-6 @FR-4 @FR-5 @regression @feature-377
  Scenario: An IFRS-only filer's quarter exists but has no net income, equity or ROE (BMO shape)
    Given companyfacts for BMO with only `ifrs-full` facts: an `Assets` instant fact of 1400000000000 CAD at 2026-07-31 in a 6-K, and a `ProfitLoss` fact of 2000000000 CAD for the quarter 2026-05-01 to 2026-07-31 in the same 6-K
    And no `us-gaap` namespace
    When `edgar.Client.FetchHistorical` derives the quarter ending 2026-07-31
    Then a quarterly period ending 2026-07-31 in CAD exists
    And that period has no `net_income` in `extra_metrics`, no `stockholders_equity` and a nil `roe`

  @AC-7 @FR-5 @regression @feature-377
  Scenario: A quarter with no fact under any accepted tag gets no net income
    Given companyfacts for AVGO with no us-gaap `NetIncomeLoss` or `ProfitLoss` fact for the quarter 2026-05-04 to 2026-08-02
    And a us-gaap `ProfitLoss` fact of 4800000000 for the prior quarter 2026-02-02 to 2026-05-03
    When `edgar.Client.FetchHistorical` derives the quarter ending 2026-08-02
    Then that period has no `net_income` in `extra_metrics`

  @AC-8 @FR-6 @feature-377
  Scenario: Periods derived after the fix carry the bumped derivation version
    Given any companyfacts that derive at least one period
    When `edgar.Client.FetchHistorical` derives the periods
    Then every derived period's `DerivationVersion` is 4

  @AC-9 @FR-1 @FR-3 @regression @feature-377
  Scenario: The trailing-twelve-month ROE sums quarters taken from both NetIncomeLoss and ProfitLoss
    Given companyfacts for a synthetic filer with us-gaap `NetIncomeLoss` facts of 1000000000 for the quarters ending 2025-12-31 and 2026-03-31
    And us-gaap `ProfitLoss` facts of 1000000000 and no us-gaap `NetIncomeLoss` fact for the quarters ending 2026-06-30 and 2026-09-30
    And a us-gaap `StockholdersEquity` instant fact of 8000000000 at 2026-09-30
    When `edgar.Client.FetchHistorical` derives the quarter ending 2026-09-30
    Then that period's `roe` is 0.5

  @AC-10 @FR-2 @regression @feature-377
  Scenario: Debt-to-equity uses the equity-including-NCI fallback (CARR shape)
    Given companyfacts for CARR with a us-gaap `LongTermDebt` instant fact of 30000000000 and a us-gaap `StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest` instant fact of 15000000000, both at 2026-09-30 in a 10-Q
    And no us-gaap `StockholdersEquity` fact at 2026-09-30
    When `edgar.Client.FetchHistorical` derives the quarter ending 2026-09-30
    Then that period's debt-to-equity is 2.0

### Notes
- Dedup: grep of services/xstockstrat-marketdata/acceptance/*.feature and docs/sdd/business-rules/platform.feature for ProfitLoss, NoncontrollingInterest, ifrs-full → 0 hits. No overlap.
- The operator-sanctioned C-16 CHANGE (348:@AC-5/@AC-7/@AC-8, derivation version 3 → 4) is already applied on this branch by Step 4 in fix-edgar-historical-fundamentals.feature; this plan does not touch that file.
- Scenario text is copied verbatim from the branch acceptance.feature; only `@feature-377` is appended to each tag line.

### Coverage check
- Source scenarios: 10. Planned: 10 (NEW 10). Nothing skipped.
```

## Session 2026-12-01 (CI: feature status automation)

- Promotion PR #1674 merged to main
- Feature promoted and committed: 095a942406b4f1011fb4f490b34be692cb669c7b
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-01
