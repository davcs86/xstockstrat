Feature: fix-indicator-series-sector (bug fix)
  Regression guard for defect report 2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect.md`):
  the strategy chart (GetIndicatorSeries) ignored per-sector param overrides.
  C-15 amendment (operator, 2026-11-30): the stored param (20) differs from the override's
  default_value (14), so the fallback scenarios tell the stored value apart from the default.

  Background:
    Given a strategy whose component "rsi" has stored "period" 20
    And the strategy overrides "rsi" param "period" with default 14 and sector "TECHNOLOGY" = 10

  @AC-1 @FR-1 @regression
  Scenario: The chart computes an overridden component with the sector's value
    Given "XYZ" is classified "TECHNOLOGY" for every bar of the requested window
    When GetIndicatorSeries is requested for the strategy on "XYZ"
    Then the "rsi" series is computed with "period" 10

  @AC-2 @FR-2 @regression
  Scenario: A symbol in a sector without an override is charted with the override's default value
    Given "OILCO" is classified "ENERGY" for every bar of the requested window
    When GetIndicatorSeries is requested for the strategy on "OILCO"
    Then the "rsi" series is computed with "period" 14

  @AC-3 @FR-2 @regression
  Scenario: A failed classification lookup falls back to the default value without failing the chart
    Given the sector classification lookup for "XYZ" fails
    When GetIndicatorSeries is requested for the strategy on "XYZ"
    Then the "rsi" series is computed with "period" 14
    And the "rsi" component carries no error

  @AC-4 @FR-3 @regression
  Scenario: A strategy without overrides is charted unchanged and makes no sector lookup
    Given a second strategy whose component "rsi" has stored "period" 20 and no sector_param_overrides
    When GetIndicatorSeries is requested for the second strategy on "XYZ"
    Then the "rsi" series is computed with "period" 20
    And no sector classification RPC is issued

  @AC-5 @FR-4 @regression
  Scenario: The warm-up reported for an overridden component matches the params it was computed with
    Given "XYZ" is classified "TECHNOLOGY" for every bar of the requested window
    When GetIndicatorSeries is requested for the strategy on "XYZ"
    Then the "rsi" component's first_value_bars equals that of an "rsi" component with "period" 10

  @AC-6 @FR-5 @regression
  Scenario: One failing component does not fail the overridden component or the chart
    Given the strategy also has a custom-formula component "bad" whose formula fails to execute
    And "XYZ" is classified "TECHNOLOGY" for every bar of the requested window
    When GetIndicatorSeries is requested for the strategy on "XYZ"
    Then the "bad" component carries an error
    And the "rsi" series is computed with "period" 10
