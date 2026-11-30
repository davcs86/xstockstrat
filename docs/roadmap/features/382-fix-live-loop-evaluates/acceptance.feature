Feature: fix-live-loop-evaluates (bug fix)
  Regression guard for defect report 2026-11-30-analysis-live-loop-empty-strategy-definition-defect:
  the live loop evaluated every strategy as an empty definition.

  @AC-1 @regression
  Scenario: The live loop evaluates a stored strategy's components and fires its entry transition
    Given a live strategy whose stored definition has component "a" (SMA period 1) and entry rule "a > 100"
    And the strategy row is read from the database as the database driver returns it
    And the owner's watchlist contains "AAPL", whose daily closes end 94, 104
    When the live loop runs one cycle
    Then the "a" component is computed for "AAPL"
    And the pair is in position after the cycle
