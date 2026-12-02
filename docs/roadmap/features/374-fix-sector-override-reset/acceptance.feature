Feature: fix-sector-override-reset (bug fix)
  Regression guard for defect report 2026-11-30-analysis-sector-override-reset-to-default-defect (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-30-analysis-sector-override-reset-to-default-defect.md`):
  current-sector evaluation reset per-sector param overrides to their defaults.

  Background:
    Given strategy "sector_rsi" has a component "rsi" with param "period" 14
    And the strategy declares an override for "rsi" param "period" with default 14 and sector "TECHNOLOGY" = 10

  @AC-1 @FR-1 @regression
  Scenario: A live evaluation uses the override value of the symbol's current sector
    Given "XYZ" has one open classification row with sector "TECHNOLOGY"
    When the live loop evaluates "sector_rsi" for "XYZ"
    Then the "rsi" component is computed with "period" 10

  @AC-2 @FR-1 @regression
  Scenario: A symbol whose current sector has no override uses the default value
    Given "OILCO" has one open classification row with sector "ENERGY"
    When the live loop evaluates "sector_rsi" for "OILCO"
    Then the "rsi" component is computed with "period" 14

  @AC-3 @FR-1 @regression
  Scenario: A classification lookup failure falls back to the default value without failing
    Given the marketdata sector lookup for "XYZ" fails
    When the live loop evaluates "sector_rsi" for "XYZ"
    Then the evaluation completes
    And the "rsi" component is computed with "period" 14

  @AC-4 @FR-2 @regression
  Scenario: EvaluateReadiness uses the override value of the symbol's current sector
    Given "XYZ" has one open classification row with sector "TECHNOLOGY"
    When readiness is evaluated for "sector_rsi" and "XYZ"
    Then the "rsi" component is computed with "period" 10

  @AC-5 @FR-2 @regression
  Scenario: The opportunity compute uses the override value of the symbol's current sector
    Given "XYZ" has one open classification row with sector "TECHNOLOGY"
    And "XYZ" is on the owner's watchlist bound to "sector_rsi"
    When the owner's opportunities are computed
    Then the "rsi" component for "XYZ" is computed with "period" 10

  @AC-6 @FR-3 @regression
  Scenario: Live and backtest use the same params for the same sector
    Given "XYZ" has one open classification row with sector "TECHNOLOGY" since 2015-01-01
    When "sector_rsi" is backtested over "XYZ" across 2026-01-02 to 2026-03-31
    And the live loop evaluates "sector_rsi" for "XYZ"
    Then both compute "rsi" with "period" 10

  @AC-7 @FR-4 @regression
  Scenario: A strategy without overrides is evaluated unchanged
    Given strategy "plain_rsi" has a component "rsi" with param "period" 14 and no sector overrides
    And "XYZ" has one open classification row with sector "TECHNOLOGY"
    When the live loop evaluates "plain_rsi" for "XYZ"
    Then the "rsi" component is computed with "period" 14
    And no sector lookup is made for "XYZ"
