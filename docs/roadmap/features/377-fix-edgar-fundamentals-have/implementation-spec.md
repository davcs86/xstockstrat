# Implementation Spec: fix-edgar-fundamentals-have

**Status**: `pending`
**Created**: 2026-11-30
**Feature**: `docs/roadmap/features/377-fix-edgar-fundamentals-have/feature.md`
**Total Steps**: 6
**Feature Branch**: `feature/fix-edgar-fundamentals-have`

---

## Execution Summary

The fix follows design.md § Chosen Approach (D-1..D-14). The only production file is
`services/xstockstrat-marketdata/internal/edgar/edgar_client.go`. Two us-gaap-only fallback tags are
added under the existing metric keys: `ProfitLoss` → `net_income` and
`StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest` → `stockholders_equity`.
One `fallbackTags` set drives both their rank 2 (the primary tag wins at the same end) and the
taxonomy guard in `collectFilings`. One `prefer(cand, cur rankFiled)` comparator serves the bucket
path and both TTM picks. `DerivationVersion` goes from 3 to 4, with a golden hash taken from an
extended fixture.

Order and reasons:

- **Step 1 (docs)** first rewrites this feature's `@AC-6` to the satisfiable BMO 6-K CAD shape
  (D-7, D-14) and rewords FR-4 to the D-1 meaning. The Step 2 tests then assert the scenario text as
  it will stand.
- **Steps 2–3 (test + service)** are one atomic unit (one commit, one red→green cycle). Step 2 adds
  every `_feature377` test and the golden-fixture extension. Step 3 changes the derivation, bumps the
  version and records `derivationGolden[4]`. This is the F-05 unit of design step 6: the derivation
  change, the bump and the golden land in one commit.
- **Step 4 (docs)** changes the feature 348 durable suite literals 3 → 4. This is the C-16 CHANGE
  sanctioned by the 2026-11-30 operator decision (context.md, sdd-design session).
- **Step 5 (docs)** updates `services/xstockstrat-marketdata/docs/fundamentals.md` (design step 8).
- **Step 6 (docs)** adds the version-4 re-derive procedure to `docs/runbooks/historical-backfill.md`.
  It covers the ADBT/HONA remedy (D-10) and the consumer-surface checks.

No proto, migration, config key, env var, port or inter-service edge changes (recon.md § Dependencies).
The last migration stays `010_symbol_profile.up.sql`.

Paths in step bodies are relative to `services/xstockstrat-marketdata/` unless they start with
`docs/` or `services/`.

### Scenario Coverage (C-15)

| Scenario | Step | Test (in `internal/edgar/fallback_tags_test.go`) | Before the fix |
|---|---|---|---|
| `@AC-1` ProfitLoss-only quarter → net_income | 2 | `TestFallback_ProfitLossOnlyQuarter_NetIncome_AC1_feature377` | **RED** (net_income absent) |
| `@AC-2` NetIncomeLoss wins at the same quarter | 2 | `TestFallback_NetIncomeLossWinsSameQuarter_AC2_feature377` | passes (pin; ProfitLoss unmapped) |
| `@AC-3` NCI-equity-only balance sheet → equity | 2 | `TestFallback_EquityIncludingNCIOnly_Equity_AC3_feature377` | **RED** (no period) |
| `@AC-4` StockholdersEquity wins at the same date | 2 | `TestFallback_StockholdersEquityWinsSameDate_AC4_feature377` | passes (pin) |
| `@AC-5` both fallbacks → TTM roe 0.25 | 2 | `TestFallback_BothFallbacks_TTMROE_AC5_feature377` | **RED** (no period) |
| `@AC-6` IFRS-only filer: CAD period, no NI/equity/roe | 1 (text), 2 | `TestFallback_IFRSOnlyFiler_NoNetIncomeEquityROE_AC6_feature377` | passes (pin; mutation-checked in Step 3) |
| `@AC-7` no accepted tag → no net_income | 2 | `TestFallback_NoAcceptedTag_NoNetIncome_AC7_feature377` | **RED** (companion assertion on the prior quarter) |
| `@AC-8` derived periods stamped version 4 | 2 | `TestFallback_PeriodsStampedVersion4_AC8_feature377` | **RED** (3) |
| `@AC-9` TTM sums NetIncomeLoss + ProfitLoss quarters → 0.5 | 2 | `TestFallback_TTMSumsMixedTags_AC9_feature377` | **RED** (1.0, n=2) |
| `@AC-10` D/E from NCI equity → 2.0 | 2 | `TestFallback_DebtToEquityUsesNCIEquity_AC10_feature377` | **RED** (no period) |

Design-mandated extra tests in the same file:
- the cross-filing switch (O-4, RED);
- the FY-annual precedence (D-3, pin);
- the standalone-Q4 pin (D-13, RED);
- the LYFT/AXP/ORCL anchor-identity pin (D-9, pin).

The existing regressions stay green unchanged: LYFT 0.942632 / 0.868791 (`own_period_test.go:38,47`)
and AXP TTM (`ttm_roe_test.go:72,84`).

Some tests are pins that pass before the fix (marked "pin"). They can only fail once the fallback
tags are mapped, so they are proven by the mutation checks in Step 3, not by the pre-fix run. This
applies the 2026-11-18 insights.md rule ("mutate the new code after green").

### Consumer Surfaces (C-14)

The product spec names two surfaces. Neither gets a code step, and that is a product-spec decision
(product-spec.md § Consumer Surface(s): "no code change"), not an omission. Both surfaces read stored
EDGAR periods, and those periods carry the new values once the backfill re-derives them at version 4.

- **UI:** the ROE tile at `services/xstockstrat-ui/src/app/trader/positions/[symbol]/page.tsx:1140`
  (`f.roe ? fmtPct(f.roe) : '—'`).
- **Agent:** `query_fundamentals`, `screen_symbols` and `run_fundamentals_scan` at
  `services/xstockstrat-agent/app/tools.py:549,1087,1811` (recon.md:65-70).

Step 6 writes the post-deploy checks for both surfaces into the rollout procedure.

## Step Dependencies

- Step 2 requires Step 1: the AC-6 test asserts the rewritten scenario (6-K, ifrs-full Assets +
  ProfitLoss in CAD, a CAD quarterly period exists).
- **Steps 2 and 3 land together** (one commit, one red→green cycle). Two §C triggers apply:
  - Step 2 adds RED tests that only Step 3 turns green. `go test ./...` fails on a tree holding only
    Step 2, which F-05 forbids committing.
  - Step 3's `derivationGolden[4]` hash is computed over the fixture that Step 2 extends, so Step 3
    cannot record a correct hash without Step 2.

  Step 2's tests reference no symbol that Step 3 creates: every test goes through `FetchHistorical`,
  `DeriveHistorical` or `collectFilings`, and no test builds `niFact{rank: …}` literals. So the RED is
  a behaviour failure, not a compile failure. One consumer surface (backend), two adjacent steps.
- Step 4 requires Step 3: the durable suite may claim "derivation version 4" only once the build
  stamps 4. It is a separate docs commit in the same PR. The C-16 change is sanctioned by the
  2026-11-30 operator decision (context.md § Session 2026-11-30 — sdd-design, OPERATOR DECISIONS).
- Step 5 requires Step 3: it documents the behaviour Step 3 adds, with version 4.
- Step 6 requires Step 5: the runbook points to the fundamentals.md notes.
- **Lands-with enforcement:** Step 2 and Step 3 both declare **Lands with**. `/sdd-execute` makes one
  commit for the pair, after Step 3's verification. A tree holding only Step 2 is never committed.
- **C-14 consumer surfaces are deferred to post-deploy checks.** The UI ROE tile and the Agent tools
  get no code step, because the product spec says "no code change" (§ Consumer Surfaces (C-14)).
  Their checks are in Step 6, instruction 6, and run after the version-4 re-derive.
- Peer feature 320 `fix-vendor-key-in-url` (in-progress) also edits
  `services/xstockstrat-marketdata/docs/fundamentals.md`. Its Step 6 adds one sentence after `:72`,
  the end of the vendor-secret paragraph (`:66-72`). Step 5 here edits `:78`, `:86` and the EDGAR
  paragraphs further down. The regions differ, and no key or number clashes, so there is no
  merge-order constraint. Whichever feature merges second rebases `fundamentals.md` first. Its line
  numbers shift by the other's added lines, so re-grep the anchors in Step 5's Codebase Evidence
  instead of trusting the line numbers.
- Peer feature 376 `fix-marketdata-doc-drift` is in the same batch and also edits marketdata docs. Its
  product spec touches the service `CLAUDE.md`, `docs/context-constitution.md` and
  `docs/context-constitution-findings.md` only. None of those is a file this spec edits, so there is
  no merge-order constraint.
- At launch (C-16): promote `@AC-1`…`@AC-10` with `@feature-377` into a new durable suite,
  `services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature`, as an EXTEND.
  This follows the one-suite-per-feature convention of that directory. The `/sdd-execute` integration
  PR does this.

---

### Step 1 — docs: rewrite `@AC-6` to the BMO 6-K CAD shape and reword FR-4

**Status**: `done`
**Service**: `docs/roadmap/features/377-fix-edgar-fundamentals-have/`
**Files**:
- `docs/roadmap/features/377-fix-edgar-fundamentals-have/acceptance.feature` — modify
- `docs/roadmap/features/377-fix-edgar-fundamentals-have/product-spec.md` — modify

**Reviewers**: none

**Codebase Evidence**:
- The current `@AC-6` is at `acceptance.feature:39-44` (Given: `ifrs-full` `ProfitLoss` + `Equity`
  only). Under D-1 this derives no period:
  - `Equity` is not a mapped tag (`internal/edgar/edgar_client.go:195-210` has no `Equity` key);
  - the guarded `ProfitLoss` is skipped, so `ownPeriod` returns ok=false (`edgar_client.go:497-502`).
- `formClass` maps `6-K` to quarterly (`edgar_client.go:380-381`). An `ifrs-full` `Assets` fact still
  maps, because existing tags stay taxonomy-blind (`edgar_client.go:437-440`, D-1), so it anchors the
  period.
- The current FR-4 is at `product-spec.md:81` ("Facts in the `ifrs-full` taxonomy are not mapped"). It
  is false under D-1, because `ifrs-full` `Assets`/`Liabilities` keep mapping (O-1, closed in round 2).

**TDD**: N/A (docs)

**Covers**: — (the AC-6 test is in Step 2)

**Instructions**:
1. In `acceptance.feature`, replace lines 39-44 (the whole `@AC-6` block) with the D-7/D-14 text from
   design.md § Chosen Approach step 7. Keep the tag line `@AC-6 @FR-4 @FR-5 @regression` unchanged
   (C-15: the ID is append-only, not renumbered).
   ```gherkin
     @AC-6 @FR-4 @FR-5 @regression
     Scenario: An IFRS-only filer's quarter exists but has no net income, equity or ROE (BMO shape)
       Given companyfacts for BMO with only `ifrs-full` facts: an `Assets` instant fact of 1400000000000 CAD at 2026-07-31 in a 6-K, and a `ProfitLoss` fact of 2000000000 CAD for the quarter 2026-05-01 to 2026-07-31 in the same 6-K
       And no `us-gaap` namespace
       When `edgar.Client.FetchHistorical` derives the quarter ending 2026-07-31
       Then a quarterly period ending 2026-07-31 in CAD exists
       And that period has no `net_income` in `extra_metrics`, no `stockholders_equity` and a nil `roe`
   ```
2. In `product-spec.md`, replace the FR-4 bullet (line 81 to the end of that bullet) with the D-1
   wording:
   > - **FR-4 (IFRS stays out of the fallbacks, documented):** The two fallback tags of FR-1/FR-2 are
   >   read from the `us-gaap` taxonomy only. In particular, `ifrs-full` `ProfitLoss` never feeds
   >   `net_income`, even though it has the same tag name as the `us-gaap` fallback. Tags mapped before
   >   this fix keep their taxonomy-blind behaviour, so an IFRS filer's `ifrs-full` `Assets` and
   >   `Liabilities` still anchor its periods in its own currency (CAD for BMO). An IFRS-only filer such
   >   as BMO therefore keeps its periods but has no `net_income`, `stockholders_equity` or `roe`. The
   >   limit is written down in `services/xstockstrat-marketdata/docs/fundamentals.md` as a deliberate
   >   limit of the EDGAR lane.

**Verification**:
```bash
cd docs/roadmap/features/377-fix-edgar-fundamentals-have
grep -c "in a 6-K" acceptance.feature          # 1
grep -c "in CAD exists" acceptance.feature     # 1
grep -c "Equity\` of 85000000000" acceptance.feature   # 0 (old Given gone)
grep -c "@AC-6 @FR-4 @FR-5 @regression" acceptance.feature  # 1
grep -c "read from the \`us-gaap\` taxonomy only" product-spec.md  # 1
grep -c "Facts in the \`ifrs-full\` taxonomy are not mapped" product-spec.md  # 0
```

---

### Step 2 — test: fallback-tag tests (`_feature377`) and the golden-fixture extension

**Status**: `done`
**Service**: `xstockstrat-marketdata`
**Files**:
- `services/xstockstrat-marketdata/internal/edgar/fallback_tags_test.go` — create
- `services/xstockstrat-marketdata/internal/edgar/derivation_version_test.go` — modify (fixture only; the `derivationGolden[4]` entry is Step 3's)

**Reviewers**: xstockstrat-marketdata service owner — OHLCV ingestion integrity, TimescaleDB hypertable partitioning, Alpaca feed idempotency

**Codebase Evidence** (fixture helpers are recon.md § Patterns to REUSE, all in package `edgar`):
- `opFlow` / `opInst` / `opQ3` at `internal/edgar/own_period_test.go:61,65,69`. `opQ3` builds one 10-Q
  (`accn "x"`, filed 2026-11-06), wraps every tag in `us-gaap`/`USD`, and returns the period labelled
  `Q3-2026` (`:69-80`). A period ending 2026-09-30 is labelled Q3-2026 (fundamentals.md:100-103 label
  rule: December 31 boundary, r = 1).
- `synFact` / `synFiling` / `synCF` / `deriveSyn` at `internal/edgar/period_identity_test.go:236,241,254,280`
  give one accession per filing, any taxonomy, unit and form. They are the only helpers that can place
  an `ifrs-full` fact (recon.md). `periodEnding(t, periods, ptype, end)` is at `:59` and
  `identityList` at `:117`. `loadFixture` is at `:29`, with `fixtureORCL` at `:24` and `fixtureLYFT` at `:26`.
- `axpFacts` / `periodByFP` / `fetchAXP` are at `internal/edgar/ttm_roe_test.go:15,51,62`. `axpFacts`
  has only `NetIncomeLoss` + `StockholdersEquity` (map entries `:36-37`) and no standalone Q4-2025 fact
  (`niUnits` `:22-30`; Q4 is derived from the FY 7200e6 fact at `:26`).
  Its accession and form come from `axpAccn`/`axpForm` (`:42-48`).
- Golden guard: `TestDerivationVersion_GoldenDriftGuard_feature223` (`internal/edgar/derivation_version_test.go:22`)
  extends `axpFacts()` in place through `gaap[...]` assignments (`:24-30`) and looks up
  `derivationGolden[DerivationVersion]` (`:55`). The v2/v3 hash `52430c20…` appears only as the map
  values of entries 2 and 3 (`:18-19`), never in a comment: `grep -c` on the file returns 2
  (re-checked 2026-11-30). Do not add a comment that quotes the hash; Step 3's count check relies on it.
- `collectFilings(cf companyFacts)` is at `edgar_client.go:434`. `companyFacts` is at `:137`
  (`Facts map[string]map[string]factEntry`, `:139`) and decodes from JSON.
- No `ProfitLoss` / `StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest`
  reference exists in the service (`grep -rn` → none, recon.md § Not found). No `_feature377` test
  exists yet.
- None of the real fixtures carries the NCI-equity tag. CRWD, LYFT and ORCL us-gaap tags are
  `Assets, …, NetIncomeLoss, StockholdersEquity` (checked by listing `testdata/*_companyfacts.json`
  keys), so the anchor-identity pin must inject the tag.

**Lands with**: `Step 3`. Commit Steps 2 and 3 together, once Step 3's verification passes. Never
commit the Step 2 tree alone: its RED tests fail `go test ./...` (F-05).

**TDD**: `red-green required`

**Covers**: `AC-1, AC-2, AC-3, AC-4, AC-5, AC-6, AC-7, AC-8, AC-9, AC-10`

**Instructions**:

Create `internal/edgar/fallback_tags_test.go` (`package edgar`). Every test goes through
`FetchHistorical`/`DeriveHistorical` (`opQ3`, `deriveSyn`, `newTestClientCF211`) or `collectFilings`.
Reference no symbol Step 3 adds (`fallbackTags`, `rankFiled`, `prefer`, `niFact.rank`), so the file
compiles on the pre-fix tree.

Name each RED assertion's `@AC-*` in its failure message (tdd-gate). All amounts are USD unless stated.

Unless stated otherwise, each scenario is built with `deriveSyn` and read with `periodEnding`. A filing
is written as accn / form / filed date: facts.

1. **`TestFallback_ProfitLossOnlyQuarter_NetIncome_AC1_feature377`** (AVGO shape).
   - Fixture: one filing, `avgo-q3` / `10-Q` / filed 2026-09-10:
     - us-gaap `ProfitLoss` 5e9, 2026-05-04..2026-08-02;
     - us-gaap `Assets` 1e11 at 2026-08-02. Assets is the anchor, so the period exists before the fix
       too and the RED is on the value.
   - Assert: the quarterly period ending 2026-08-02 has `ExtraMetrics["net_income"] == 5e9`.
2. **`TestFallback_NetIncomeLossWinsSameQuarter_AC2_feature377`** (JEF shape).
   - Fixture: one filing, `jef-q2` / `10-Q` / filed 2023-07-10:
     - `NetIncomeLoss` 150e6 and `ProfitLoss` 160e6, both 2023-03-01..2023-05-31;
     - `Assets` 6e10 at 2023-05-31.
   - Assert `net_income == 150e6` on the quarter ending 2023-05-31.
   - Derive 20 times in a loop. Same-filing candidates tie on `filed`, so only the rank decides, and Go
     map order would otherwise let a missing rank pass by chance.
3. **`TestFallback_EquityIncludingNCIOnly_Equity_AC3_feature377`** (CARR shape).
   - Fixture: `opQ3` with `StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest`:
     `opInst("2026-09-30", 15e9)`.
   - Assert `ExtraMetrics["stockholders_equity"] == 15e9`.
4. **`TestFallback_StockholdersEquityWinsSameDate_AC4_feature377`** (HSY shape).
   - Fixture: one filing, `hsy-fy` / `10-K` / filed 2026-02-20, with two instants at 2025-12-31:
     - `StockholdersEquity` 4.6e9;
     - the NCI-equity tag 4.65e9.
   - Assert the annual period ending 2025-12-31 has `stockholders_equity == 4.6e9`. Loop 20 times, as
     in test 2.
5. **`TestFallback_BothFallbacks_TTMROE_AC5_feature377`** (AVGO shape, D-8).
   - Fixture: four `10-Q` filings with distinct filed dates, each with one us-gaap `ProfitLoss` of 5e9:

     | Filing | Filed | ProfitLoss period |
     |---|---|---|
     | `avgo-a` | 2025-12-10 | 2025-08-04..2025-11-02 |
     | `avgo-b` | 2026-03-10 | 2025-11-03..2026-02-01 |
     | `avgo-c` | 2026-06-10 | 2026-02-02..2026-05-03 |
     | `avgo-d` | 2026-09-10 | 2026-05-04..2026-08-02 |

   - `avgo-d` also carries the NCI-equity tag 80e9 at 2026-08-02.
   - The fixture has no `NetIncomeLoss` and no `StockholdersEquity` facts.
   - Assert the quarter ending 2026-08-02 has `roe == 0.25` (|Δ| ≤ 1e-12). The arithmetic is
     20e9 / 80e9, with all four ends inside the 350-day window (`edgar_client.go:766`).
6. **`TestFallback_IFRSOnlyFiler_NoNetIncomeEquityROE_AC6_feature377`** (BMO shape, D-4/D-7/D-14).
   - Fixture: one filing, `bmo-q3` / `6-K` / filed 2026-08-26, with `ifrs-full` facts only:
     - `Assets` 1.4e12 CAD at 2026-07-31;
     - `ProfitLoss` 2e9 CAD, 2026-05-01..2026-07-31.
   - Through `deriveSyn`, assert:
     - a quarterly period ending 2026-07-31 exists, with `Currency == "CAD"`;
     - it has no `net_income` and no `stockholders_equity` key in `ExtraMetrics`;
     - `ROE == nil`.
   - Directly: `json.Marshal` the `synCF(...)` map, `json.Unmarshal` it into `companyFacts`, and call
     `collectFilings`. Assert:
     - `len(niFacts) == 0`;
     - `filings["bmo-q3"].flows["net_income"]` is absent.
7. **`TestFallback_NoAcceptedTag_NoNetIncome_AC7_feature377`** (D-8: includes an anchor).
   - Fixture:
     - `avgo-c` / `10-Q` / filed 2026-06-10: `ProfitLoss` 4.8e9, 2026-02-02..2026-05-03;
     - `avgo-d` / `10-Q` / filed 2026-09-10: `Assets` 1e11 at 2026-08-02, and no `NetIncomeLoss` or
       `ProfitLoss` fact for 2026-05-04..2026-08-02.
   - Assert the quarter ending 2026-08-02 has no `net_income` key (FR-5: nothing carried forward).
   - Companion non-vacuity assertion: the quarter ending 2026-05-03 has `net_income == 4.8e9`, which
     proves the fallback is live in the same fixture.
8. **`TestFallback_PeriodsStampedVersion4_AC8_feature377`**.
   - Assert every period derived by `lyftPeriods(t)` (`own_period_test.go:16`) and by the test-9 fixture
     has `DerivationVersion == 4`.
   - Use the literal `4`, not the constant; `TestLYFT_PeriodsStampedCurrentVersion_AC5_feature340`
     already covers "equals the constant".
9. **`TestFallback_TTMSumsMixedTags_AC9_feature377`**.
   - Fixture: `opQ3` with:
     - `NetIncomeLoss`: `opFlow("2025-10-01","2025-12-31",1e9)`, `opFlow("2026-01-01","2026-03-31",1e9)`;
     - `ProfitLoss`: `opFlow("2026-04-01","2026-06-30",1e9)`, `opFlow("2026-07-01","2026-09-30",1e9)`;
     - `StockholdersEquity`: `opInst("2026-09-30", 8e9)`.
   - Assert `roe == 0.5` (|Δ| ≤ 1e-12). Before the fix it is 1.0 (two quarters, ×4/2).
10. **`TestFallback_DebtToEquityUsesNCIEquity_AC10_feature377`** (CARR shape).
    - Fixture: `opQ3` with:
      - `LongTermDebt`: `opInst("2026-09-30", 30e9)`;
      - the NCI-equity tag: `opInst("2026-09-30", 15e9)`.
    - Assert `DebtToEquity` is non-nil and equals 2.0. D/E is `total_debt / stockholders_equity`
      (`edgar_client.go:874-876`).
11. **`TestFallback_TTMCrossFilingSwitch_RankFirst_feature377`** (O-4, cutoffs on both sides of the
    switch filing). Fixture:
    - `x-a` / `10-Q` / filed 2026-05-05:
      - `ProfitLoss` 300, 2026-01-01..2026-03-31;
      - `StockholdersEquity` 1000 at 2026-03-31.
    - `x-b` / `10-Q` / filed 2026-08-05:
      - `NetIncomeLoss` 280, 2026-01-01..2026-03-31 (the primary tag at the same end, filed later);
      - `NetIncomeLoss` 320, 2026-04-01..2026-06-30;
      - `StockholdersEquity` 2000 at 2026-06-30.

    Assert:
    - The quarter ending 2026-03-31 has `roe == 1.2`. Its cutoff 2026-05-05 is before the switch, so
      only ProfitLoss is visible: 300 × 4 / 1 / 1000. This side is RED before the fix (roe nil).
    - The quarter ending 2026-06-30 has `roe == 0.6`. Its cutoff 2026-08-05 is after the switch, so the
      rank-first pick is 280: (280 + 320) × 4 / 2 / 2000. A filed-first pick would give 0.62.
12. **`TestFallback_TTMFYAnnualPrecedence_feature377`** (D-3, annual pick). Fixture:
    - Three `10-Q`s with `NetIncomeLoss` 100 each:
      - 2025-01-01..2025-03-31, filed 2025-05-05;
      - 2025-04-01..2025-06-30, filed 2025-08-05;
      - 2025-07-01..2025-09-30, filed 2025-11-05.
    - `k` / `10-K` / filed 2026-02-20:
      - `ProfitLoss` FY 520, 2025-01-01..2025-12-31;
      - `StockholdersEquity` 1000 at 2025-12-31.
    - `ka` / `10-K/A` / filed 2026-03-15: `NetIncomeLoss` FY 500, 2025-01-01..2025-12-31.
    - `q1` / `10-Q` / filed 2026-05-05:
      - `NetIncomeLoss` 100, 2026-01-01..2026-03-31;
      - `StockholdersEquity` 1000 at 2026-03-31.

    Assert the quarter ending 2026-03-31 has `roe == 0.5`. The derived Q4 uses the rank-1 FY 500, so
    Q4 = 200 and the TTM is 100 + 200 + 100 + 100. An earliest-filed annual pick gives 0.52.
13. **`TestFallback_StandaloneFallbackQ4BeatsDerivedQ4_feature377`** (D-13 pin). Fixture:
    - The three 2025 `10-Q`s of test 12.
    - `k` / `10-K` / filed 2026-02-20:
      - `NetIncomeLoss` FY 500, 2025-01-01..2025-12-31;
      - `ProfitLoss` 250, 2025-10-01..2025-12-31 (a standalone Q4);
      - `StockholdersEquity` 1000 at 2025-12-31.
    - The `q1` filing of test 12.

    Assert the quarter ending 2026-03-31 has `roe == 0.55` (100 + 250 + 100 + 100). The standalone
    fallback Q4 suppresses the FY − 3Q derivation (`edgar_client.go:752-753`). Before the fix it is 0.5.
14. **`TestFallback_AnchorIdentityUnchanged_LYFT_AXP_ORCL_feature377`** (D-9 pin). For each of
    `loadFixture(t, fixtureLYFT)`, `loadFixture(t, fixtureORCL)` and `axpFacts()`:
    - Round-trip the map through `encoding/json`, so both fixture shapes become `[]any`.
    - Build an augmented copy. Add a us-gaap
      `StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest` entry whose data copy
      every us-gaap `StockholdersEquity` datum (same unit, end, accn, form, filed, fy, fp) with
      `val + 1`.
    - Derive both the original and the augmented copy with `newTestClientCF211(...).DeriveHistorical`.
    - Assert:
      - `identityList` (label | type | `period_end` | `filed_date`) is equal for the two;
      - each period's `ExtraMetrics["stockholders_equity"]` and `ROE` are equal (the primary wins);
      - `SingleMetricAnchors` is equal.
    - Repeat the derivation 5 times (map order).

Extend `TestDerivationVersion_GoldenDriftGuard_feature223` (`derivation_version_test.go:24-30`, D-11).
After the existing `gaap[...]` assignments, add:
```go
gaap["ProfitLoss"] = map[string]any{"units": map[string]any{"USD": []map[string]any{
	// same end as the NetIncomeLoss Q1-2026 fact (2,700M): must lose
	{"start": "2026-01-01", "end": "2026-03-31", "val": 2750e6, "accn": axpAccn("2026-04-24"), "fy": 2026, "fp": "Q1", "form": axpForm("2026-04-24"), "filed": "2026-04-24"},
	// standalone Q4-2025, which has no NetIncomeLoss fact: must win over FY − 3Q (2,600M)
	{"start": "2025-10-01", "end": "2025-12-31", "val": 2650e6, "accn": axpAccn("2026-02-10"), "fy": 2025, "fp": "FY", "form": axpForm("2026-02-10"), "filed": "2026-02-10"},
}}}
```
Do not touch `derivationGolden` in this step. Before the fix `ProfitLoss` is unmapped, so the hash
stays `52430c20…` and the guard stays green at version 3.

**C-13 (test data):** every new fixture literal has exactly one consumer: the test that declares it.
The axpFacts extension is local to the golden test. So inline is compliant. No Go `internal/testdata/`
home is created, and no second inline copy of an existing literal is introduced. The shared shapes
are all reused helpers.

**RED expectation (pre-fix tree, Step 2 only):**
- These fail: tests 1, 3, 5, 7, 8, 9, 10, 11 (the 2026-03-31 side) and 13.
- These pass as pins: tests 2, 4, 6, 12, 14 and the golden guard.
- The package compiles.

This split comes from reading the code. Nobody has run it yet. Before Step 3, the executor runs the
RED command below and compares its failing set with the list above. If they differ, record the real
split in the Deviation Log and in context.md. Then fix the test or the expectation before going on: a
test listed as failing that passes is too weak, and a pin that fails was wrong about the pre-fix tree.

**Verification**:
```bash
cd services/xstockstrat-marketdata
# RED (Step 2 applied, Step 3 not): expect FAIL naming tests 1,3,5,7,8,9,10,11,13; no build error
GOWORK=off go test ./internal/edgar/ -run '_feature377' -count=1
# After Step 3 (unit verification, union with Step 3):
GOWORK=off go test ./internal/edgar/ -run '_feature377|_feature340|_feature348|_feature223|TrailingTwelveMonths|AnnualROE|TrailingNetIncome|SingleQuarter' -count=1 -v
GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:"   # ≥ 40%
GOWORK=off golangci-lint run --modules-download-mode=mod
grep -rn "StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest" --include="*_test.go" internal/edgar | wc -l   # declarations only in fallback_tags_test.go (C-13)
```

---

### Step 3 — service: us-gaap-only ranked fallbacks, shared `prefer`, `DerivationVersion` 4 + golden

**Status**: `done`
**Service**: `xstockstrat-marketdata`
**Files**:
- `services/xstockstrat-marketdata/internal/edgar/edgar_client.go` — modify
- `services/xstockstrat-marketdata/internal/edgar/derivation_version_test.go` — modify (`derivationGolden[4]` entry)

**Reviewers**: xstockstrat-marketdata service owner — OHLCV ingestion integrity, TimescaleDB hypertable partitioning, Alpaca feed idempotency

**Codebase Evidence** (re-grepped on this tree; recon.md § Codebase Map):

Tag maps and ranking:
- `flowTags` is at `edgar_client.go:187-193`, with `"NetIncomeLoss": "net_income"` at `:188`.
- `instantTags` is at `:195-210`, with `"StockholdersEquity": "stockholders_equity"` at `:196`.
  The feature 211 debt-tag note at `:201-202` stays unchanged (product-spec Fix Scope).
- `anchorKeys` is at `:242`. It anchors by metric key, so the fallback equity anchors with no
  further edit.
- `tagRank` and its comment are at `:244-250`. It returns 0 for `"Revenues"` and 1 otherwise.
- `candSet.add` is at `:252-264`:
  - `r, cr := tagRank(tag), tagRank(cur.tag)` at `:260`;
  - `if !ok || r < cr || (r == cr && filed.Before(cur.filed))` at `:261`.

Fact collection:
- `deiTaxonomy = "dei"` is at `:374`. No us-gaap constant exists (recon.md § Not found).
- The `collectFilings` doc is at `:433`: "returns every NetIncomeLoss flow fact".
- The loop `for taxonomy, tags := range cf.Facts { for tag, entry := range tags {` is at `:437-438`.
- The skip `if !isFlow && !isInstant { continue }` is at `:441-443`. It runs before:
  - the `niFacts` append at `:446-450` (`toNIFact(d, unitKey)` at `:447`);
  - the bucket adds at `:473` and `:479`.

TTM net income:
- The `niFact` doc is at `:697-698` ("one NetIncomeLoss flow fact"). The `niFact` struct is at
  `:699-703` and has no rank field.
- `toNIFact` is at `:705-713`, and it is the only caller site of `:447` (`grep -rn toNIFact` →
  `edgar_client.go:447,705` only).
- The `trailingNetIncome` doc is at `:720-722` ("each quarter keeps its earliest filing"):
  - `type q struct{ val float64; filed time.Time }` at `:724-727`;
  - the quarter pick at `:737-738` (`!ok || f.filed.Before(cur.filed)`, `q{f.val, f.filed}`);
  - the comment "Earliest-filed annual per fiscal-year end" at `:744`;
  - the FY pick at `:747`;
  - the standalone-Q4 skip at `:752-753` (unchanged, D-13);
  - the derived Q4 `q{a.val - sum, a.filed}` at `:763`.

Version:
- The `DerivationVersion` comment is at `:807-810` (lines 1 and 2 only), and
  `const DerivationVersion = 3` is at `:811`.
- `derivationGolden` is at `derivation_version_test.go:16-20`.

Break radius:
- `niFact` literals in tests use named fields only (`ttm_roe_test.go:93,106`), so a new `rank` field
  compiles. Those facts get rank 0 and all compare equal, so the TTM tests are unchanged.
- No other package references `niFact`, `toNIFact`, `tagRank` or `candSet`.
- Outside `edgar` tests, no package compares with `edgar.DerivationVersion`. `grep -rn
  "edgar.DerivationVersion"` → none. The literal-3 fixtures (`internal/reconcile/plan_test.go:30,79`;
  `internal/fundaudit/audit_test.go:90`; `internal/service/marketdata_service_test.go:3485,3493,3546,3709,3737,3778,3790`;
  `internal/repository/marketdata_repo_test.go:1080`) stay at 3 (D-5). They are self-consistent and
  do not read the constant.

**Lands with**: `Step 2`

**TDD**: `red-green required`

**Covers**: — (AC-1..AC-10 are covered by Step 2 in the same unit)

**Instructions** (design § Chosen Approach steps 1–6; comments obey root CLAUDE.md behaviour 5, ≤ 2 lines):

1. **Vocabulary (D-2).** Make three changes:
   - Add `"ProfitLoss": "net_income",` to `flowTags` (`:187-193`).
   - Add `"StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest": "stockholders_equity",`
     to `instantTags` (`:195-210`), next to `StockholdersEquity`.
   - In the same `var (` block (`:185`), declare the only list of fallback tags:
     ```go
     // fallbackTags are read from us-gaap only and lose to the primary tag of their metric at the same end.
     fallbackTags = map[string]bool{"ProfitLoss": true, "StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest": true}
     ```
2. **Guard (D-1).** Make two changes:
   - Add `usGaapTaxonomy = "us-gaap"` to the const block next to `deiTaxonomy` (`:374`).
   - Change the skip at `:441` to:
     ```go
     if (!isFlow && !isInstant) || (fallbackTags[tag] && taxonomy != usGaapTaxonomy) {
     ```
     Existing tags stay taxonomy-blind; do not widen this (R-1). Do not add a helper (R-7).
3. **Rank and comparator (D-2, D-6).** Make four changes:
   - `tagRank` (`:245-250`) returns 0 for `"Revenues"`, 2 when `fallbackTags[tag]`, and 1 otherwise.
     Reword its comment (`:244`, D-12) to say that Revenues ranks 0, a fallback tag ranks 2 (the
     primary tag wins) and every other tag ranks 1.
   - Add:
     ```go
     type rankFiled struct {
     	rank  int
     	filed time.Time
     }

     // prefer reports whether cand beats cur: lower rank first, then the earlier filing.
     func prefer(cand, cur rankFiled) bool {
     	return cand.rank < cur.rank || (cand.rank == cur.rank && cand.filed.Before(cur.filed))
     }
     ```
   - In `candSet.add`, replace `:260-261` with
     `if !ok || prefer(rankFiled{tagRank(tag), filed}, rankFiled{tagRank(cur.tag), cur.filed}) {`.
     The behaviour is unchanged for existing tags.
4. **TTM precedence (D-3).** Make these changes:
   - Add `rank int` to `niFact` (`:699-703`).
   - Change `toNIFact` to `toNIFact(d unitDatum, unit string, rank int)` and set `rank: rank` in its
     return literal (`:712`). At `:447`, call `toNIFact(d, unitKey, tagRank(tag))`.
   - In `trailingNetIncome`:
     - add `rank int` to `q` (`:724-727`);
     - quarter pick (`:737-738`): `if cur, ok := quarters[f.end]; !ok || prefer(rankFiled{f.rank, f.filed}, rankFiled{cur.rank, cur.filed}) { quarters[f.end] = q{f.val, f.filed, f.rank} }`;
     - FY pick (`:747`): `!ok || prefer(rankFiled{a.rank, a.filed}, rankFiled{cur.rank, cur.filed})`;
     - derived Q4 (`:763`): `q{a.val - sum, a.filed, a.rank}`.
   - Both picks stay after the unit/PIT filter (`:731`). The standalone-Q4 skip (`:752-753`) is
     unchanged (D-13, R-8).
5. **Comments (D-12).** Reword four more comments. The fifth D-12 comment is `tagRank`'s (`:244`),
   which instruction 3 already rewords. Each comment must be no longer than 2 lines:
   - `:433` (`collectFilings`): "returns every ranked `net_income` flow fact (primary or us-gaap
     fallback)".
   - `:697` (`niFact`): "one ranked `net_income` flow fact (primary or us-gaap fallback)", keeping the
     own-period clause.
   - `:720-722` (`trailingNetIncome`): each quarter keeps "its best-ranked, then earliest-filed fact".
   - `:744`: "Best-ranked, then earliest-filed annual per fiscal-year end".
   - The `:720-722` and `:744` comments say "earliest filing" and "Earliest-filed" today. Once rank
     decides first, both would be false, so reword them too (the same D-12 staleness).
6. **Version (F-05, D-11).** Make two changes:
   - Set `const DerivationVersion = 4` (`:811`).
   - Add one line under `:810`:
     `// 4 = feature 377 us-gaap ProfitLoss / equity-including-NCI fallbacks (rank 2; primary wins).`
     Do not backfill a "3 =" line (D-11).
7. **Golden.** Make two changes:
   - Run `GOWORK=off go test ./internal/edgar/ -run TestDerivationVersion_GoldenDriftGuard_feature223 -count=1`.
     It fails and prints `hash <h>`.
   - Add `4: "<h>",` to `derivationGolden` (`derivation_version_test.go:16-20`), keeping entries 1-3.
   - **`<h>` must differ from `52430c204b3a5d1dc23beb628e7fdcb95266cfaa53867868e2e5c4120ad09d94`.**
     If it does not, the Step 2 fixture is not exercising the fallback. In that case stop and log a
     deviation (design Open Risk 1).
8. **Mutation checks (pins; record the outcome in context.md, revert each one).**
   - (a) `tagRank` returns 1 for fallback tags → tests 2, 4, 11 (the 2026-06-30 side), 12 and 14
     fail.
   - (b) Drop `|| (fallbackTags[tag] && taxonomy != usGaapTaxonomy)` → test 6 fails.
   - (c) The trailingNetIncome picks compare filed only → tests 11 and 12 fail.

   A survivor means the pin asserts too little. Strengthen the test before committing.

**Verification**:
```bash
cd services/xstockstrat-marketdata
grep -n "const DerivationVersion = 4" internal/edgar/edgar_client.go
grep -n '^	4: "' internal/edgar/derivation_version_test.go
grep -c "52430c204b3a5d1dc23beb628e7fdcb95266cfaa53867868e2e5c4120ad09d94" internal/edgar/derivation_version_test.go   # 2: entries 2 and 3 (no comment quotes it; v4 differs)
grep -n "taxonomy != usGaapTaxonomy" internal/edgar/edgar_client.go
GOWORK=off go test ./internal/edgar/ -count=1
GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:"   # ≥ 40%
GOWORK=off golangci-lint run --modules-download-mode=mod
```

---

### Step 4 — docs: feature 348 durable suite, derivation version 3 → 4 (C-16 CHANGE)

**Status**: `pending`
**Service**: `xstockstrat-marketdata`
**Files**:
- `services/xstockstrat-marketdata/acceptance/fix-edgar-historical-fundamentals.feature` — modify

**Reviewers**: none

**Codebase Evidence**:
- `:51` (`@AC-5`): `Then every stored "ORCL" row carries derivation version 3`
- `:72` (`@AC-7`): `And only if every row below derivation version 3 belongs to a symbol the repair reported failed`
- `:83` (`@AC-8`): `Given every stored "ORCL" row carries derivation version 3 and none has a period_end before 2020-01-01`
- Operator decision 2026-11-30 (context.md § Session 2026-11-30 — sdd-design, OPERATOR DECISIONS):
  "348:@AC-5, 348:@AC-7 and 348:@AC-8 … change from 'derivation version 3' to 'derivation version 4'
  in the same change".

**TDD**: N/A (docs)

**Covers**: —

**Instructions**: On the three lines above, change `derivation version 3` to `derivation version 4`.
Change nothing else. The range-scoping text of `@AC-8` is preserved, the tags are unchanged, and every
other scenario is untouched (PRESERVE, design § Business Rules Touched).

**Verification**:
```bash
cd services/xstockstrat-marketdata
grep -c "derivation version 3" acceptance/fix-edgar-historical-fundamentals.feature   # 0
grep -n "derivation version 4" acceptance/fix-edgar-historical-fundamentals.feature   # lines 51, 72, 83
git diff --stat -- acceptance/fix-edgar-historical-fundamentals.feature               # 3 insertions, 3 deletions
```

---

### Step 5 — docs: `fundamentals.md` — version 4, the FR-4 limit, the NCI approximation and its edges

**Status**: `pending`
**Service**: `xstockstrat-marketdata`
**Files**:
- `services/xstockstrat-marketdata/docs/fundamentals.md` — modify

**Reviewers**: none

**Codebase Evidence** (recon.md:62-64, re-grepped):
- `:78` reads "The current value is **version 3**." (Peer 320 appends a sentence at `:72`. If it
  merges first, re-grep these anchors by text; see Step Dependencies.)
- `:86` reads "**EDGAR period identity (derivation version 3, feature 348).**"
- `:94-95` names the anchors (`StockholdersEquity`, `Assets`, `Liabilities`).
- `:136-141` is the "**EDGAR period ratio bases (features 211/222).**" paragraph, including "Q4 derived
  as FY − Q1..Q3".
- `:143-148` is the "**EDGAR own-period selection (features 340, 348).**" paragraph, including
  "`Revenues` wins over the contract-revenue tag".
- `SingleMetricAnchors` is counted at `internal/edgar/edgar_client.go:649` and reported at
  `internal/fundaudit/audit.go:117,178`.

**TDD**: N/A (docs)

**Covers**: —

**Instructions**:
1. `:78`: change "version 3" to "version 4". `:86`: change "derivation version 3" to "derivation
   version 4".
2. `:94-95`: in the anchor list, add the equity-including-NCI fallback, written as
   "`StockholdersEquity`, or its us-gaap fallback `StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest`".
3. In the own-period-selection paragraph (`:143-148`), after the `Revenues` clause, add one paragraph
   headed **"EDGAR tag fallbacks (feature 377)."** that states:
   - us-gaap `ProfitLoss` is read as `net_income`, and us-gaap
     `StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest` as `stockholders_equity`,
     only when the primary tag (`NetIncomeLoss` / `StockholdersEquity`) has no fact at the same end.
     The primary tag wins at the same end on both the bucket path and the TTM path. On the TTM path
     rank comes first, then the earliest filing.
   - **NCI approximation:** both fallbacks include the non-controlling interest. A stored row does not
     record which tag supplied the value, so ROE, D/E and P/B of such filers include NCI. This is
     deliberate: no value at all is worse for ROE screens.
   - **IFRS limit (FR-4, D-1 wording):** the fallbacks are read from `us-gaap` only, so `ifrs-full`
     `ProfitLoss` never feeds `net_income`. Tags mapped before feature 377 stay taxonomy-blind, so an
     IFRS-only filer (BMO) keeps its periods anchored by `ifrs-full` `Assets`/`Liabilities` in its own
     currency, with no `net_income`, `stockholders_equity` or `roe`. This is a deliberate limit of the
     EDGAR lane; there is no vendor fill.
4. In the ratio-bases paragraph (`:136-141`), add three short notes:
   - **D-10:** a Q4 derived as FY − Q1..Q3 can mix tag bases (for example FY tagged `NetIncomeLoss`,
     quarters tagged `ProfitLoss`). The TTM ending at FY-end telescopes to FY and is exact. The TTMs at
     the next three quarter-ends carry at most three quarters of NCI offset.
   - **D-13:** a standalone fallback Q4 fact at FY end is used as is and suppresses the FY − 3Q
     derivation, even when the FY fact is primary.
   - **D-9:** adding the NCI-equity tag to the anchor can raise the number of anchored metrics per
     filing, so lower `single_metric_anchors` counts in the fundamentals audit (`fundaudit` report)
     are expected, not a regression.

**Verification**:
```bash
cd services/xstockstrat-marketdata
grep -c "version 3" docs/fundamentals.md                       # 0
grep -n "version 4" docs/fundamentals.md                       # lines 78 and 86
grep -n "EDGAR tag fallbacks (feature 377)" docs/fundamentals.md
grep -n "ifrs-full" docs/fundamentals.md                       # the FR-4 limit
grep -n "single_metric_anchors" docs/fundamentals.md
grep -n "telescopes" docs/fundamentals.md
```

---

### Step 6 — docs: runbook — re-derive after the version-4 deploy (rollout, ADBT/HONA remedy, surface checks)

**Status**: `pending`
**Service**: `docs/runbooks/`
**Files**:
- `docs/runbooks/historical-backfill.md` — modify

**Reviewers**: none

**Codebase Evidence**:
- `docs/runbooks/historical-backfill.md:148` has the section "#### Re-deriving stored periods after a
  period-builder change (features 223, 348)".
- `:199-251` has "**Repair after the version-3 deploy (feature 348), one pass per lane.**", with:
  - Lane A steps 1-10, including the canary `trigger_backfill(...)` at `:221-225`;
  - the pass condition `derivation_version < 3` at `:230`;
  - Lane B at `:247-251`.
- The audit CLI takes `-stored-version`, `-from` and `-post-repair-failed`
  (`services/xstockstrat-marketdata/cmd/fundamentals-audit/main.go`: usage line naming all three at
  `:29`, `-from` defined at `:66`, `-post-repair-failed` at `:68`).
- `PostRepairVerdict` fails a symbol only on a guard trip, a derive error or a planned delete/insert,
  never on version alone (`services/xstockstrat-marketdata/internal/fundaudit/audit.go:226-249`). A
  version-3 row whose identity the v4 derivation reproduces is `Identical` and is re-derived in place
  (`internal/reconcile/plan.go:84-103`).
- ADBT and HONA have no remedy text anywhere under `docs/runbooks` (`grep -rn "ADBT\|HONA" docs/runbooks`
  → none). The remedy comes from `docs/roadmap/ledger/fails.md` (2026-11-18
  fix-edgar-historical-fundamentals, assumption).

**TDD**: N/A (docs)

**Covers**: —

**Instructions**: After the Lane B paragraph (`:247-251`), add a subsection
**"Re-derive after the version-4 deploy (feature 377)."** It reuses the version-3 procedure's tags
([RO]/[CFG]/[OP-W]/[MCP]) and states the following. Do not repeat steps that are the same as the
version-3 pass; point to them.

1. **Before the merge.**
   - [RO] Record `SELECT derivation_version, count(*) FROM marketdata.fundamentals_history GROUP BY 1;`.
   - [MCP] Read the rows and run the audit `plan` with `-stored-version 3`.
   - Expect three kinds of output, none of which is a failure:
     - inserts for filings that were anchored only by a fallback tag before;
     - a delete/insert pair where the NCI-equity anchor moves a `period_end` (bounded, D-9);
     - lower `single_metric_anchors` counts.
2. **Rows the 348 repair left failed (ADBT, HONA on DO staging).** These rows are still at version 1
   or 2. A filer-guard failure is expected output, not a v4 regression. The remedy is per symbol:
   - [RO] export the symbol's rows;
   - [OP-W] in one transaction, delete its `marketdata.fundamentals_history` rows and its
     `marketdata.fundamentals` row with `source='edgar'`;
   - [MCP] re-run `trigger_backfill` for that symbol alone.
3. **Merge and deploy.** [OP-W] Confirm the build stamps version 4.
4. **Canary.** [MCP] Run `trigger_backfill(symbols=["AVGO","JEF","CARR","HSY","SNOW","BMO","LYFT","ORCL","AXP"],
   data_kind="fundamentals", start="<lane minimum period_end>", overwrite=True)`, polled with
   `get_backfill_status`. Then check with `query_fundamentals(symbol, mode="historical")`:
   - Unchanged values:
     - LYFT `Q3-2026` `roe` is 0.942632;
     - ORCL `Q1-2026` `stockholders_equity` is 24,154,000,000.
   - Newly derived values:
     - AVGO, JEF and CARR latest quarters have non-nil `roe`;
     - HSY and SNOW latest quarters have `stockholders_equity` and non-nil `roe`;
     - BMO quarters exist with no `net_income` or `roe`.
   - Record the before and after `roe` and `debt_to_equity` of the changed symbols in the run log.
     This is the production-magnitude check (design Open Risk 2).
5. **Remaining symbols, then pass conditions.** Run the remaining symbols as in the version-3 step 7.
   The pass conditions are the version-3 step 8 conditions with two changes:
   - the SQL check becomes `derivation_version < 4`;
   - the post-repair audit runs with `-stored-version 4`, `-from` set to the repair's `start`, and
     `-post-repair-failed`.
6. **Consumer surfaces (C-14).**
   - [MCP] `screen_symbols` with a `roe` filter that AVGO meets returns AVGO.
   - In the UI, `/trader/positions/AVGO` shows a value on the ROE tile, not `—`.

**Verification**:
```bash
grep -n "Re-derive after the version-4 deploy (feature 377)" docs/runbooks/historical-backfill.md
grep -n "derivation_version < 4" docs/runbooks/historical-backfill.md
grep -n "ADBT" docs/runbooks/historical-backfill.md
grep -n "\-stored-version 4" docs/runbooks/historical-backfill.md
grep -n "screen_symbols" docs/runbooks/historical-backfill.md
```

---

## Deviation Log

_Populated by /sdd-execute as implementation proceeds._

### Deviation — Steps 2+3: `@AC-9` test was not RED as specced (2026-11-30)
- **Spec said**: test 9 (`TestFallback_TTMSumsMixedTags_AC9_feature377`) is RED before the fix, roe 1.0 (two quarters, ×4/2).
- **Actual**: the first RED run (`.sdd-logs/v-1.log`) passed test 9. Before the fix, the TTM sees two NetIncomeLoss quarters of 1e9: 2e9 × 4 / 2 / 8e9 = 0.5, the same as the fixed 4e9 / 8e9. Equal quarters hide the quarter count, so the scenario's own fixture cannot tell the two apart (the spec's "1.0" was an arithmetic slip).
- **Disposition**: test strengthened per Step 2's own rule ("a test listed as failing that passes is too weak — fix the test"). `@AC-9` keeps its 0.5 assertion on the scenario fixture and adds a companion with ProfitLoss quarters of 3e9 (fixed: 8e9 / 8e9 = 1.0; before the fix: 0.5). The re-run (`.sdd-logs/v-2.log`) fails exactly tests 1, 3, 5, 7, 8, 9, 10, 11 and 13 as specced. acceptance.feature `@AC-9` is unchanged.

### Deviation — Steps 2+3: golangci-lint resolved from the Go bin dir (2026-11-30)
- **Spec said**: `GOWORK=off golangci-lint run --modules-download-mode=mod`.
- **Actual**: `/usr/local/bin/golangci-lint` is v2.5.0 (built with go1.25.1). The pinned v2.14.0 was installed with `GOTOOLCHAIN=go1.27.0 go install …@v2.14.0` (tooling-setup.md) into `/root/go/bin`, which is not on PATH. The Verification blocks ran unchanged, with `/root/go/bin` prepended to PATH for the call.
- **Disposition**: CI-equivalent fallback (same pinned linter version CI runs).
