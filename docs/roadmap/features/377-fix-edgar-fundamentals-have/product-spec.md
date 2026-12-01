# Product Spec: fix-edgar-fundamentals-have

**Type**: bug
**GitHub Issue**: n/a (Issues disabled) — defect report `docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-30

---

## Problem Statement

**Observed**

The feature 340 homelab audit (`docs/roadmap/features/340-fix-fundamentals-roe-unit/audit-lane-a-homelab.md`)
listed two groups that predate feature 340:

- 11 symbols with no quarterly net income on any stored row: JEF, BMO, ETR, SABR, TXNM, AVGO, FMS,
  BE, RAIL, TRIN, VG.
- 13 symbols with no `roe` on the latest quarter: CARR, ET, MTRX, PFSI, FOXF, CCI, ASTS, KMX, SNOW,
  HSY, UWMC, USAR, AVPT.

Checked on 2026-11-16 against live SEC companyfacts for three symbols of each group, derived through
`FetchHistorical` on `main-dev`:

| Symbol | Derived rows | What the filing carries |
|---|---|---|
| AVGO | 21 of the quarterly rows have no net income | `NetIncomeLoss` quarterly facts stop at 2019-08-04; `ProfitLoss` runs to 2026-08-02. `StockholdersEquity` stops at 2019-11-03; `StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest` runs to 2026-08-02 |
| JEF | 20 quarterly rows have no net income | `NetIncomeLoss` stops at 2023-08-31; `ProfitLoss` and `NetIncomeLossAvailableToCommonStockholdersBasic` continue |
| BMO | 22 quarterly rows have no net income, no equity | IFRS filer: `ifrs-full` `ProfitLoss`, `ProfitLossAttributableToOwnersOfParent`, `Equity` (CAD); no `us-gaap` namespace at all |
| CARR | net income present, equity absent on every recent row | `StockholdersEquity` has 2 facts, the last dated 2020-03-31; the equity-including-NCI tag runs to 2026-09-30 |
| HSY | equity present only on annual rows | `StockholdersEquity` is tagged in the 10-K only (last 2025-12-31); the 10-Q balance sheets use the equity-including-NCI tag |
| SNOW | equity absent from `Q1-2027` on | `StockholdersEquity` stops at 2026-01-31; the equity-including-NCI tag continues |

The other symbols of each group were not checked individually.

**Who is affected:** traders and analysts reading a symbol's fundamentals (the ROE tile on
`/trader/positions/[symbol]`) and Agent users of `query_fundamentals`, `screen_symbols` and
`run_fundamentals_scan`. For these filers the value shows as `—` or is missing, and a screen on
`roe` or `net_income` silently drops the symbol.

**Expected**

A filer whose income statement or balance sheet reports the same economic quantity under another
standard tag still gets `net_income`, `stockholders_equity` and the ratios derived from them; or the
gap is a documented, deliberate limit of the EDGAR lane.

## Reproduction Steps

1. Fetch `https://data.sec.gov/api/xbrl/companyfacts/CIK0001730168.json` (AVGO).
2. Derive it through `edgar.Client.FetchHistorical`; every quarterly period after 2019 has no
   `net_income` in `extra_metrics` and a nil `roe`.

## Root Cause Hypothesis

The tag vocabulary maps one tag per quantity (`NetIncomeLoss`, `StockholdersEquity`). Filers with a
non-controlling interest tag `ProfitLoss` and equity including NCI on some or all filings, and IFRS
filers use the `ifrs-full` taxonomy; those facts are ignored, so the value is absent (never
fabricated). Which substitute tags are economically equivalent (parent-only versus including NCI) is
a design question, not settled here.

Evidence (path:line as recorded in the report): see `docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md` § Evidence.

## Affected Services

xstockstrat-marketdata

## Functional Requirements

- **FR-1 (net income fallback):** When a period has no `us-gaap` `NetIncomeLoss` fact, the EDGAR
  derivation reads that period's `us-gaap` `ProfitLoss` fact (net income including NCI) as
  `net_income`. `NetIncomeLoss` always wins when both tags have a fact for the same period end. The
  fallback also feeds the facts that `annualizeQuarterlyROE` sums for the trailing-twelve-month ROE.
- **FR-2 (equity fallback):** When a period has no `us-gaap` `StockholdersEquity` fact, the
  derivation reads that period's `us-gaap`
  `StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest` fact as
  `stockholders_equity`. `StockholdersEquity` always wins when both tags have a fact for the same
  period end. The fallback value feeds everything that already reads `stockholders_equity`: `roe`,
  debt-to-equity, the balance-sheet anchor and `stockholders_equity_usd`.
- **FR-3 (ratios follow):** A quarterly period that gets `net_income` and `stockholders_equity` through
  FR-1/FR-2 gets a non-nil `roe`, computed by the existing formulas (TTM for quarterly rows).
- **FR-4 (IFRS stays out of the fallbacks, documented):** The two fallback tags of FR-1/FR-2 are
  read from the `us-gaap` taxonomy only. In particular, `ifrs-full` `ProfitLoss` never feeds
  `net_income`, even though it has the same tag name as the `us-gaap` fallback. Tags mapped before
  this fix keep their taxonomy-blind behaviour, so an IFRS filer's `ifrs-full` `Assets` and
  `Liabilities` still anchor its periods in its own currency (CAD for BMO). An IFRS-only filer such
  as BMO therefore keeps its periods but has no `net_income`, `stockholders_equity` or `roe`. The
  limit is written down in `services/xstockstrat-marketdata/docs/fundamentals.md` as a deliberate
  limit of the EDGAR lane.
- **FR-5 (no fabrication):** A period with no fact under any tag accepted by FR-1/FR-2 stays without
  that value. Nothing is carried forward from another period or computed from other line items.
- **FR-6 (stored rows re-derive):** `DerivationVersion` is bumped (3 → 4) so stored EDGAR rows are
  re-derived with the fallbacks (feature 223 mechanism).

## Fix Scope

- [x] No proto changes anticipated
- [x] No database migrations: values land in existing `extra_metrics` / ratio columns. FR-4 keeps
  IFRS and CAD facts out, so no currency column or migration is needed (recon confirms).
- [x] No config key changes anticipated
- [x] **Resolved — NCI equivalence:** the including-NCI tags are accepted as fallbacks only (FR-1/FR-2).
  This is a deliberate approximation: for these filers the NCI share is small next to the parent
  share, and having no value at all is worse for ROE screens. Primary parent-only tags always win.
  `NetIncomeLossAvailableToCommonStockholdersBasic` (JEF) is not added, because `ProfitLoss` already
  covers JEF and one fallback per quantity keeps precedence simple.
  Stored rows do not record which tag supplied a value, so `fundamentals.md` documents the two
  fallbacks and their NCI approximation next to the FR-4 limit.
- [x] **Resolved — IFRS:** out of scope (FR-4). The C-18 "us-gaap only" note at
  `edgar_client.go:201-202` (feature 211 FR-2 debt tags) is unchanged.

## Consumer Surface(s)

_Constitution **C-14**._

- [x] **UI** — no code change. The ROE tile on `/trader/positions/[symbol]`
  (`services/xstockstrat-ui/src/app/trader/positions/[symbol]/page.tsx`) shows the value the backend
  now derives, where it previously showed `—`. This is the user-visible change.
- [x] **Agent** — no code change. `query_fundamentals`, `screen_symbols` and `run_fundamentals_scan`
  return the newly derived `net_income`, `stockholders_equity` and `roe` for the affected filers.

## Acceptance Criteria

See `acceptance.feature` — the regression scenario(s) that must fail on the buggy behavior and pass
after the fix (Constitution **C-15**). Plus: existing tests pass; affected service(s) smoke-tested on
dev.

## Out of Scope

- IFRS (`ifrs-full`) facts and any CAD→USD or other currency conversion for IFRS filers (BMO). They
  are documented as a limit (FR-4); support needs a separate feature.
- Substitute tags beyond the two fallbacks in FR-1/FR-2, such as
  `NetIncomeLossAvailableToCommonStockholdersBasic` or a per-filer custom tag.
- Per-symbol checks or fixes for the 18 symbols of the audit that were not checked individually,
  beyond what the generic FR-1/FR-2 fallbacks cover.
- The FMP and Finnhub fundamentals lanes, and the debt-tag vocabulary from feature 211.
- Refactoring unrelated to the bug, and performance improvements unrelated to the fix.
