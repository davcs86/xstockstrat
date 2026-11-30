Feature: fix-edgar-fundamentals-have (bug fix)
  Regression guard for defect report docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md: EDGAR fundamentals have no net income or ROE for filers that report under tags the derivation does not read.

  @AC-1 @regression
  Scenario: A filer reporting net income and equity under substitute standard tags still gets net income, equity and ROE
    Given the SEC companyfacts for AVGO (CIK0001730168) carry quarterly `ProfitLoss` and `StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest` facts after 2019 and no `NetIncomeLoss` / `StockholdersEquity` facts after 2019
    When `edgar.Client.FetchHistorical` derives the quarterly periods after 2019
    Then each period carries a `net_income` in `extra_metrics` and a non-nil `roe`, or the EDGAR lane documents the gap as a deliberate limit
    And no value is fabricated for a period that has no fact under any accepted tag
