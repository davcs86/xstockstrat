# Durable business rules promoted from feature 390 (live-paper-any-environment) per Constitution C-16.
Feature: live-paper-any-environment — xstockstrat-analysis
  Paper or live is a property of each broker account, in any environment.

  @AC-97 @FR-5 @feature-390
  Scenario: P&L patterns are computed from one mode only
    Given analysis.patterns.min_sample_count is 1
    And 1 closed live "AAPL" position with realized P&L 100.00 and 1 closed paper "AAPL" position with realized P&L -300.00, both with factor "rsi_14"
    When QueryPnLPatterns is called for "AAPL" with trading mode LIVE and then with PAPER
    Then the LIVE answer lists "rsi_14" as positive with average impact 100.00 and sample count 1
    And the PAPER answer lists "rsi_14" as negative with average impact -300.00 and sample count 1
