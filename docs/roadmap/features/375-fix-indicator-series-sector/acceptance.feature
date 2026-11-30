Feature: fix-indicator-series-sector (bug fix)
  Regression guard for defect report 2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect:
  the strategy chart ignored per-sector param overrides.

  @AC-1 @regression
  Scenario: The chart computes an overridden component with the sector's value
    Given a strategy whose component "rsi" has "period" 14 and an override of "period" to 10 for sector TECHNOLOGY
    And the symbol is classified TECHNOLOGY
    When GetIndicatorSeries is requested for the strategy on the symbol
    Then the "rsi" series is computed with "period" 10

  @AC-2 @regression
  Scenario: A symbol whose sector has no override is charted with the default value
    Given a strategy whose component "rsi" has "period" 14 and an override of "period" to 10 for sector TECHNOLOGY
    And the symbol is classified ENERGY
    When GetIndicatorSeries is requested for the strategy on the symbol
    Then the "rsi" series is computed with "period" 14
