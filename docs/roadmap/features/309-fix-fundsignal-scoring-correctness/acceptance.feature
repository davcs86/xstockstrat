Feature: fix-fundsignal-scoring-correctness (bug fix)
  Regression guard for clustered defect reports: fundamentals signals are scored from present data
  only, directions reflect the score, explicit zero conviction stays zero, and pre-246 fabricated
  signals are no longer active.

  # guards: docs/reports/2026-10-21-analysis-fundsignal-formula-partial-row-wire-zero-defect.md (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-21-analysis-fundsignal-formula-partial-row-wire-zero-defect.md`)
  @AC-1 @regression
  Scenario: The formula-path producer omits absent metrics from the formula input
    Given analysis.fundsignal.scoring_formula_id is the system "value_quality" formula
    And a symbol whose fundamentals row lists "pe_ratio", "pb_ratio", "roe", "debt_to_equity" and "eps" in missing_metrics
    And its dividend_yield is 0.013
    When a producer cycle scores that symbol
    Then the ExecuteFormula input contains only "dividend_yield" with value 0.013
    And no pb or debt_to_equity sub-score of 1.0 contributes to the composite

  # guards: docs/reports/2026-10-21-analysis-fundsignal-small-cross-section-quantile-defect.md (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-21-analysis-fundsignal-small-cross-section-quantile-defect.md`)
  @AC-2 @regression
  Scenario: A lone low-scoring symbol is not labelled buy
    Given analysis.fundsignal.universe_source is "explicit" with one symbol
    And that symbol's fundamentals are pe_ratio 40, roe 0.0 and eps -1
    And no fundamentals scores are stored for the day
    When a non-dry-run producer cycle runs
    Then the emitted signal for that symbol does not carry direction "buy"

  # guards: docs/reports/2026-10-21-analysis-zero-conviction-read-as-neutral-defect.md (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-21-analysis-zero-conviction-read-as-neutral-defect.md`)
  @AC-3 @regression
  Scenario: An explicit conviction of 0.0 is scored as 0.0
    Given an ExternalSignal with direction "buy" and conviction 0.0 is ingested for a weighted source
    When compute_signal_score scores that source's signals for a screener or backtest
    Then the signal adds 0.0 to buy_conviction, not 0.5 times the source weight

  # guards: docs/reports/2026-10-21-ingest-fundsignal-fabricated-signals-not-retracted-defect.md (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-21-ingest-fundsignal-fabricated-signals-not-retracted-defect.md`)
  @AC-4 @regression
  Scenario: Pre-246 fabricated fundamentals signals for data-less symbols are no longer active
    Given ingest.newsletter_signals holds a row with user_id "system", source "fundamentals", symbol "SPY", conviction 0.5 and a future valid_until
    And "SPY" is confirmed data-less in the marketdata fundamentals cache
    When the retraction runs for that environment
    Then the row's valid_until is no later than the retraction time
    And QuerySignals with an active window no longer returns it
    And a real computed 0.5 signal for a symbol with fundamentals data stays active

  # guards: docs/reports/2026-10-21-analysis-zero-conviction-read-as-neutral-defect.md (pruned 2026-12-01; `git show a47de0e9:docs/reports/2026-10-21-analysis-zero-conviction-read-as-neutral-defect.md`)
  # extends: services/xstockstrat-ingest/acceptance/mcp-client-signal-source.feature @AC-4 @feature-166 (design.md § Business Rules Touched)
  @AC-5 @regression
  Scenario: An mcp_client item with an explicit conviction of 0.0 is ingested as 0.0
    Given an active "mcp_client" source whose tool returns one item with symbol "AAPL", direction "buy" and conviction 0.0
    When xstockstrat-ingest runs a query cycle for that source
    Then IngestSignal is invoked with an ExternalSignal of conviction 0.0 and conviction_provided true
    And the signal is stored with conviction 0, not NULL
