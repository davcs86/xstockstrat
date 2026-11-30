# Recon: fix-edgar-fundamentals-have

**Created**: 2026-11-30
**From**: product-spec.md
**Tree**: feature/fix-edgar-fundamentals-have@3e7b16b1 ≡ origin/feature/fix-edgar-fundamentals-have (the discovery digests were UNSTAMPED; every `path:line` below was re-grepped on this tree)
**Affected services**: xstockstrat-marketdata

---

## Objective

EDGAR fundamentals leave `net_income`, `stockholders_equity` and `roe` empty for filers that tag
these quantities with the including-NCI us-gaap tags (`ProfitLoss`,
`StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest`) instead of
`NetIncomeLoss` / `StockholdersEquity` (AVGO, JEF, CARR, HSY, SNOW shapes). The fix adds those two
tags as us-gaap-only fallbacks, with the primary tag winning at the same period end. It keeps
`ifrs-full` facts out as a documented limit (BMO). It bumps `DerivationVersion` 3 → 4 so stored rows
re-derive.

## Codebase Map

- **`xstockstrat-marketdata`** (Go). All production changes are in
  `services/xstockstrat-marketdata/internal/edgar/edgar_client.go`.
  - Entry point: `(*Client).FetchHistorical`, `internal/edgar/edgar_client.go:670`
  - Tag maps (the edit point): `flowTags` (`edgar_client.go:187`, `"NetIncomeLoss": "net_income"` at :188) and
    `instantTags` (`edgar_client.go:195`, `"StockholdersEquity": "stockholders_equity"` at :196). Both are
    single-tag-per-metric maps. Neither fallback tag is mapped today. The comment at `:201-202`
    ("us-gaap only … (no IFRS tags — C-18)") belongs to the feature 211 debt tags. The spec leaves it
    unchanged.
  - Same-end precedence (bucket path): `tagRank` (`edgar_client.go:245-250`) returns 0 only for
    `"Revenues"`, 1 otherwise. `candSet.add` (`:252-264`) keeps the lower rank, then the earlier `filed`.
  - Fact collector: `collectFilings` (`edgar_client.go:434`). It loops
    `for taxonomy, tags := range cf.Facts { for tag, entry := range tags {` (`:437-438`) and selects the
    metric by **tag name only** (`flowTags[tag]` / `instantTags[tag]`, `:439-440`). `taxonomy` is read only
    for the dei share check (`:477`, `taxonomy == deiTaxonomy`; constant at `:374`, `sharesKey` at `:373`).
    Flows go to `f.flows.add(flowKey, unitKey, tag, …)` (`:472-473`) and instants to
    `f.instants.add(instKey, unitKey, tag, …)` (`:479`).
  - TTM net-income path, separate from the bucket path: `collectFilings` appends every
    `net_income` flow datum to `niFacts` via `toNIFact` (`:446-450`). `niFact` (`:699-703`) has
    `start, end, filed, unit, val` and **no tag field**. `trailingNetIncome` (`:723`) keeps the
    earliest-filed fact per quarter end (`:737-738`). It derives a missing Q4 from FY minus 3 quarters
    (annuals collected at `:740-741`).
  - ROE: `annualizeQuarterlyROE` (`:787`) reads `valIn(a, "stockholders_equity", …)` (`:791`) and
    `trailingNetIncome(…)` (`:795`). The formula is at `:803` (`sum * 4 / float64(n) / eq`).
  - Anchor: `anchorKeys = []string{"stockholders_equity", "assets", "liabilities"}` (`:242`). Anchoring is
    by metric key, so the equity fallback mapped to `stockholders_equity` anchors with no further change.
  - Version: `const DerivationVersion = 3` (`:811`). The comment at `:807-810` documents versions 1 and 2
    only, and there is no "3 =" line.
  - Period builder: `buildPeriod` (`:813`).
  - Golden drift guard: `derivationGolden` (`internal/edgar/derivation_version_test.go:16-20`, entries 1, 2, 3;
    2 and 3 share hash `52430c20…`) and `TestDerivationVersion_GoldenDriftGuard_feature223` (`:22`). It
    looks up `derivationGolden[DerivationVersion]` at `:55`.
  - Derivation-owned keys: `DerivationOwnedExtraKeys` (`internal/source/source.go:126`) already holds
    `net_income`, `stockholders_equity`, `stockholders_equity_usd`, `total_debt`. No new key is
    written, so it does not change.
  - Reconcile and upgrade: `filerKeys` (`internal/reconcile/plan.go:29`). Version comparison at
    `plan.go:79,103`. The filer-identity guard loop is at `plan.go:157-170` and returns
    `ErrFilerMismatch` only if **no** stored non-zero `filerKeys` value equals any fresh value.
    `internal/service/marketdata_service.go:2546` (`state.DerivationVersion < p.DerivationVersion`).
  - Last migration: `010_symbol_profile.up.sql` (`services/xstockstrat-marketdata/migrations/`). Not needed.
  - Config-read pattern: not touched. The existing `edgar.*` keys are not read or changed by this fix.
  - Docs: `services/xstockstrat-marketdata/docs/fundamentals.md:78` ("The current value is **version 3**"),
    `:86` ("EDGAR period identity (derivation version 3, feature 348)"), `:94` (`StockholdersEquity` as
    the anchor).
- Consumer surfaces (no code change, verified to exist): the UI ROE tile is at
  `services/xstockstrat-ui/src/app/trader/positions/[symbol]/page.tsx:1140`
  (`f.roe ? fmtPct(f.roe) : '—'`). The Agent tools are `query_fundamentals`
  (`services/xstockstrat-agent/app/tools.py:549`), `screen_symbols` (`tools.py:1087`) and
  `run_fundamentals_scan` (`tools.py:1811`). This resolves product-spec review warning 5: the tool
  names are verified.

## Patterns to REUSE

- Primary-over-fallback precedence on the bucket path → extend the existing `tagRank` +
  `candSet.add` ranking (`edgar_client.go:245-264`, the feature 348 D-15 Revenues-vs-contract-revenue
  precedent). Rank `ProfitLoss` and the equity-including-NCI tag below `NetIncomeLoss` /
  `StockholdersEquity`. Do not add a second precedence mechanism.
- Map the fallbacks into the existing maps → add one entry each to `flowTags` (`:187`) and
  `instantTags` (`:195`) under the existing metric keys `net_income` / `stockholders_equity`. Every
  downstream reader (ROE `:791`, D/E, `stockholders_equity_usd`, anchor `:242`) then follows with no edit.
- us-gaap guard → reuse the `taxonomy` loop variable already present in `collectFilings`
  (`:437`), the same way the dei share check uses it (`:477`). No us-gaap constant exists yet; only
  `deiTaxonomy` (`:374`) does.
- Stored-row re-derive → reuse the feature 223 version mechanism: bump `DerivationVersion`
  (`:811`), add a `4:` entry to `derivationGolden` (`derivation_version_test.go:16-20`). The upgrade path
  in `plan.go:79,103` and `marketdata_service.go:2546` needs no change.
- Test fixtures:
  - `opFlow` / `opInst` / `opQ3` (`internal/edgar/own_period_test.go:61,65,69`): single-filing us-gaap
    Q3-2026 payload, best fit for AC-1..5, AC-7, AC-9, AC-10.
  - `synFact` / `equityAt` / `sharesAt(taxonomy, …)` (`internal/edgar/period_identity_test.go:236,246,250`):
    multi-taxonomy, the only helper that can place an `ifrs-full` fact (AC-6). `opQ3` hardcodes us-gaap.
  - `axpFacts` / `periodByFP` / `fetchAXP` (`internal/edgar/ttm_roe_test.go:15,51,62`): TTM fixtures.
  - `instantFact211` / `newTestClientCF211` (`internal/edgar/edgar_client_test.go:258,262`).
  - Test names follow `Test…_feature377`.

## Existing Business Rules (preserve / extend)

- **CHANGE** `@AC-5 @FR-5 @feature-348` "a collided row stored before the fix is replaced by the re-derive" (`services/xstockstrat-marketdata/acceptance/fix-edgar-historical-fundamentals.feature`). It asserts "every stored ORCL row carries derivation version 3" (`:51`). This feature bumps DerivationVersion 3 to 4 (FR-6). Requires user sign-off recorded in context.md.
- **CHANGE** `@AC-7 @FR-8 @feature-348` "the operator audit passes only when every pass condition holds" (`services/xstockstrat-marketdata/acceptance/fix-edgar-historical-fundamentals.feature`). The audit's "below derivation version 3" floor (`:72`) becomes 4. Requires user sign-off recorded in context.md.
- **CHANGE** `@AC-8 @FR-1 @FR-5 @feature-348` "the repair restores both collided periods, and a later ranged backfill adds nothing outside its range" (`services/xstockstrat-marketdata/acceptance/fix-edgar-historical-fundamentals.feature`). The "version 3" literal (`:83`) goes stale. The range-scoping behavior is preserved. Requires user sign-off recorded in context.md.
- **PRESERVE** `@AC-9 @FR-5 @feature-348` "a ticker that now resolves to another filer fails the symbol without a write" (`services/xstockstrat-marketdata/acceptance/fix-edgar-historical-fundamentals.feature`). This is the identity guard on a changed filer. The fallbacks must not weaken it or break matching on legitimately re-derived rows. Recon evidence: the guard (`internal/reconcile/plan.go:157-170`) passes on **any** stored non-zero `filerKeys` value equal to **any** fresh value. Fallbacks only add `net_income`/`stockholders_equity` to fresh periods, and primary tags still win wherever they existed, so stored values stay reproducible. The fallbacks can add matches but cannot remove one. Design must confirm this.
- **PRESERVE** `@AC-1 @FR-1 @FR-2 @FR-3 @regression @feature-348`, `@AC-2`, `@AC-3`, `@AC-4`, `@AC-6`, `@AC-10`, `@AC-11` (`services/xstockstrat-marketdata/acceptance/fix-edgar-historical-fundamentals.feature`). They cover period identity and labels, `period_end <= filed_date`, T+1 as-of, the snapshot rebuilt after a replace, left-out periods, and price-join replacement. ORCL `NetIncomeLoss` and `StockholdersEquity` primacy holds (net income 2927000000, equity 24154000000).
- **PRESERVE** `@AC-1 @regression @feature-222` "A quarterly EDGAR period reports ROE on a trailing-twelve-month basis" (`services/xstockstrat-marketdata/acceptance/fix-edgar-quarterly-roe.feature`). The TTM is the sum of 4 quarters over period-end equity. Fallback quarters feed the same sum.
- **PRESERVE** `@AC-2 @regression @feature-222` "The EDGAR snapshot inherits the annualized quarterly ROE" (`services/xstockstrat-marketdata/acceptance/fix-edgar-quarterly-roe.feature`). The snapshot roe equals the period TTM roe.
- **PRESERVE** `@AC-3 @regression @feature-222` "Annual periods are unchanged" (`services/xstockstrat-marketdata/acceptance/fix-edgar-quarterly-roe.feature`). Annual ROE has no TTM annualization.
- **PRESERVE** `@AC-1 @FR-1 @FR-2 @regression @feature-340` "LYFT's served ROE agrees with its own net income and equity" (`services/xstockstrat-marketdata/acceptance/fix-fundamentals-roe-unit.feature`). roe is 0.942632 with the primary tags. This is the main non-regression fixture (`internal/edgar/testdata/lyft_companyfacts.json`).
- **PRESERVE** `@AC-3 @FR-3 @feature-340` "historical fundamentals serve ROE as a fraction" (`services/xstockstrat-marketdata/acceptance/fix-fundamentals-roe-unit.feature`). FY2025 roe is 0.868791.
- **PRESERVE** `@AC-4 @FR-4 @feature-340` "an absent or negative ROE is preserved" (`services/xstockstrat-marketdata/acceptance/fix-fundamentals-roe-unit.feature`). Absence and negatives are never fabricated or flipped.
- **PRESERVE** `@AC-5 @FR-5 @regression @feature-340` "a wrong ROE stored before the fix is no longer served" (`services/xstockstrat-marketdata/acceptance/fix-fundamentals-roe-unit.feature`). Re-derive replaces stored roe.
- **PRESERVE** `@AC-2 @FR-1 @feature-340` vendor-path roe unit (`services/xstockstrat-marketdata/acceptance/fix-fundamentals-roe-unit.feature`). This is outside the EDGAR lane, and the fallback must not touch it.
- **PRESERVE** `@AC-2 @FR-2 @feature-211`, `@AC-3 @FR-2 @feature-211` (`services/xstockstrat-marketdata/acceptance/edgar-fundamentals-enrichment.feature`). debt_to_equity = financial debt / equity. Fallback equity feeds it without changing the BABA or AXP outcomes. Feature 377 AC-10 adds the fallback-equity case alongside.
- **PRESERVE** `@AC-4 @FR-3 @FR-7 @feature-211` "P/B is computed at the filing boundary with no look-ahead" (`services/xstockstrat-marketdata/acceptance/edgar-fundamentals-enrichment.feature`). pb_ratio uses the same equity, fallback included.
- **PRESERVE** `@AC-1 @FR-1 @feature-211`, `@AC-6 @FR-5 @FR-8 @feature-211`, `@AC-7 @FR-5 @feature-211`, `@AC-9 @feature-211` (`services/xstockstrat-marketdata/acceptance/edgar-fundamentals-enrichment.feature`). These cover the true currency, the same convention for snapshot and historical rows, and the vendor fallback for no-CIK symbols.
- **PRESERVE** `@AC-1 @regression @feature-223`, `@AC-2 @regression @feature-223` (`services/xstockstrat-marketdata/acceptance/fix-stored-edgar-periods.feature`). Stored periods re-derive and the snapshot reflects the re-derived period. FR-6 relies on this mechanism.
- **PRESERVE** `@AC-1 @regression @feature-253` "Companyfacts decodes whichever JSON type SEC uses for cik" (`services/xstockstrat-marketdata/acceptance/fix-edgar-companyfacts-decode.feature`). Decode tolerance is retained.
- **PRESERVE** `@AC-1 @FR-1 @FR-2 @feature-198`, `@AC-3 @FR-5 @feature-198` (`services/xstockstrat-marketdata/acceptance/historical-fundamentals-backtest.feature`). PIT periods carry filed_date and source "edgar", and the as-of read is T+1.
- **PRESERVE** `@AC-4 @regression @feature-216` "overwrite=true refreshes an already-populated price-join to the current derived value" (`services/xstockstrat-marketdata/acceptance/fix-historical-fundamentals-price-join.feature`). The price-join refresh leaves roe and debt_to_equity untouched. `@AC-5 @regression @feature-216` requires the derivation to reproduce fiscal_period, period_type, period_end and filed_date.
- `docs/sdd/business-rules/platform.feature`: the keyword grep (edgar, net_income, stockholders_equity, roe, DerivationVersion, FetchHistorical, extra_metrics, debt-to-equity) found no matches, so no cross-cutting guarantee is affected.

## Dependencies

- Proto/RPC: none.
- Migration: none. Values land in existing `extra_metrics` keys and ratio columns. The latest is `010_symbol_profile.up.sql`.
- Config keys: none.
- Inter-service edges: none new.
- New env vars / ports: none.

## Risks / Not-found

- **R-1 (FR-4 leak, blocking if missed).** `collectFilings` maps by tag name across every taxonomy
  (`edgar_client.go:437-440`). Adding `ProfitLoss` to `flowTags` without a guard would map
  `ifrs-full` `ProfitLoss` (BMO, CAD) to `net_income`. The fix needs a `taxonomy == "us-gaap"` guard, at
  least for the two fallback tags. `ifrs-full` `Equity` is a different tag name, so it is not hit.
  Design open question: should the guard apply to the fallback tags only, or to every mapped tag?
  The minimum is the fallback tags. Applying it to all tags changes behavior for any existing
  non-us-gaap fact that currently maps, and none was found.
- **R-2 (same-end precedence, bucket path).** `tagRank` ranks everything except `Revenues` as 1
  (`:245-250`). A `ProfitLoss` fact filed earlier would beat `NetIncomeLoss` at the same end, which breaks
  AC-2 and AC-4. The fallback tags need a worse rank than the primary tags.
- **R-3 (same-end precedence, TTM path).** `niFact` has no tag (`:699-703`), and `trailingNetIncome`
  keeps the earliest-filed fact per quarter end (`:737-738`). Mixed `NetIncomeLoss` and `ProfitLoss`
  facts at the same end could pick `ProfitLoss`, which breaks AC-2 and AC-9 through the ROE numerator.
  The FY-minus-3-quarters Q4 derivation (annuals at `:740-741`) would also take the `ProfitLoss` FY
  fact. Precedence must hold per period end on this path too, through a rank field on `niFact` or by
  filtering fallback facts whose end already has a primary fact. Design picks which.
- **R-4 (version-literal fixtures).** Several non-edgar tests use `DerivationVersion: 3` literals
  (`internal/service/marketdata_service_test.go:3778,3790`; also fixture builders at
  `marketdata_service_test.go:3485,3493,3709`, `internal/fundaudit/audit_test.go:90`,
  `internal/reconcile/plan_test.go:30`, `internal/repository/marketdata_repo_test.go:1080`, and the
  assertion near `marketdata_service_test.go:3546`). Spec must check whether each is a fixed
  stored-row literal (stays valid) or tracks the current constant (needs `4` or
  `edgar.DerivationVersion`).
- **R-5 (golden hash).** The guard fixture uses only `NetIncomeLoss` and `StockholdersEquity`, so the v4 hash
  is expected to equal `52430c20…` (unchanged from v2/v3). That expectation is unverified. Run the test once
  and record the hash it prints.
- **R-6 (fails.md, 2026-11-18 fix-edgar-historical-fundamentals).** Rehearse a fail-closed
  filer guard on every lane's stored-version shape. The bump to 4 re-runs the feature 348 replace path on
  every stored EDGAR row. Rows of symbols that failed the guard under 348 stay at their old version.
  Design should state the expected guard outcome per lane, and say that the PRESERVE argument above
  (fallbacks only add values) covers it.
- **R-7 (fails.md, 2026-11-04 fix-stored-edgar-periods).** A derivation change must say how stored rows
  re-derive. FR-6 covers this through the version bump. No separate purge is needed.
- **R-8 (fails.md, 2026-11-04 fix-edgar-quarterly-roe, ratio basis).** A fallback quarter must feed the same
  TTM basis as primary quarters. No single-quarter shortcut may come back.
- **R-9 (spec ambiguity, 211 @AC-7 / BMO).** BMO has a CIK, so it stays on EDGAR with no net_income,
  equity or roe after FR-4. Nothing is specified about a vendor fill for it. Treat it as unchanged
  behavior and do not add a vendor fallback (out of scope).
- **R-10 (docs).** `fundamentals.md:78,86` say version 3. Bump to 4 and add the FR-4 IFRS limit plus the
  NCI-approximation note near the period-identity section (`:86-94`). Also add a "4 =" line to the
  `DerivationVersion` comment (`edgar_client.go:807-810`). Whether to backfill the missing "3 =" line is a
  separate question: touching only what is required argues against it, and design should decide.
- **Not found:**
  - No existing us-gaap/taxonomy filter in `collectFilings`.
  - No existing `ProfitLoss` or `StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest` reference in marketdata Go code.
  - No tag or rank field on `niFact`.
  - No us-gaap taxonomy constant.

## Recommended Scope

Advisory. This is input to the grilling and `/sdd-spec`, and it is not binding.

1. **RED tests** (`internal/edgar/*_test.go`, `_feature377`). Cover AC-1..AC-7, AC-9 and AC-10 through
   `opQ3`/`opFlow`/`opInst`. Cover AC-6 through the `synFact` multi-taxonomy helper with an `ifrs-full`
   `ProfitLoss` fact. Include same-end precedence cases on both the bucket path and the TTM path.
2. **Derivation change** (`edgar_client.go`). Add the two fallback map entries, the us-gaap guard
   (R-1), `tagRank` entries for the fallback tags (R-2), and TTM-path precedence (R-3).
3. **Version bump** (atomic with step 2, F-05). Set `DerivationVersion` = 4, add the "4 =" comment
   line, and add the `derivationGolden[4]` entry. Resolve the version-literal fixtures from R-4.
4. **Docs** (`services/xstockstrat-marketdata/docs/fundamentals.md`). Bump the version note, and add
   the FR-4 IFRS limit and the NCI-approximation note.
5. **Promotion follow-up (C-16).** Update the feature 348 suite's version literals
   (`@AC-5`/`@AC-7`/`@AC-8`) once the operator sign-off is recorded in context.md.

Verification: `cd services/xstockstrat-marketdata && GOWORK=off go test ./...`.
