Feature: fix-sector-override-reset (bug fix)
  Regression guard for defect report 2026-11-30-analysis-sector-override-reset-to-default-defect:
  current-sector evaluation reset per-sector param overrides to their defaults.

  @AC-1 @regression
  Scenario: A live evaluation uses the override value of the symbol's current sector
    Given a strategy whose component "sma" has "period" 20 and an override of "period" to 50 for sector 2
    And the symbol's current sector is sector 2
    When the live loop evaluates the strategy for the symbol
    Then the "sma" component is computed with "period" 50

  @AC-2 @regression
  Scenario: A readiness evaluation uses the override value of the symbol's current sector
    Given a strategy whose component "sma" has "period" 20 and an override of "period" to 50 for sector 2
    And the symbol's current sector is sector 2
    When readiness is evaluated for the strategy and the symbol
    Then the "sma" component is computed with "period" 50

  @AC-3 @regression
  Scenario: A symbol whose sector has no override still uses the default value
    Given a strategy whose component "sma" has "period" 20 and an override of "period" to 50 for sector 2
    And the symbol's current sector is sector 3
    When the live loop evaluates the strategy for the symbol
    Then the "sma" component is computed with "period" 20
