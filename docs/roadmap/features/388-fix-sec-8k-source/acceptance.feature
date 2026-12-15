Feature: fix-sec-8k-source (bug fix)
  Regression guard for defect report 2026-12-15-sec-8k-feed-sees-only-newest-100:
  SEC 8-K source sees only the newest 100 filings of its lookback window.

  @AC-1 @regression
  Scenario: An 8-K extraction covers the whole lookback window
    Given the sec_edgar_8k source's feed holds more than 100 entries newer than the lookback start
    When the agent extracts the sec_edgar_8k source for that lookback window
    Then raw_text contains every feed entry whose updated time is at or after the lookback start
    And the result reports that the window was fully covered

  @AC-2 @regression
  Scenario: An extraction that cannot reach the lookback start says so
    Given the sec_edgar_8k source's feed holds more entries in the window than the extraction can fetch
    When the agent extracts the sec_edgar_8k source for that lookback window
    Then the result reports that the window was not fully covered
