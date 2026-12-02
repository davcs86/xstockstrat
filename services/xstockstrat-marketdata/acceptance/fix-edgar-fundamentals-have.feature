# Promoted from docs/roadmap/features/377-fix-edgar-fundamentals-have/acceptance.feature at integration
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-377` tag.
# Durable business rules xstockstrat-marketdata already guarantees — a rule enters only by promotion
# from a reviewed feature acceptance.feature, never by hand-authoring.

Feature: fix-edgar-fundamentals-have (bug fix)
  Regression guard for defect report docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md`): EDGAR fundamentals have no net income or ROE for filers that report under tags the derivation does not read.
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
