Feature: fix-live-loop-evaluates (bug fix)
  Regression guard for defect report 2026-11-30-analysis-live-loop-empty-strategy-definition-defect:
  the live loop evaluated every strategy as an empty definition.

  Background:
    Given every strategy row is read from the database as the database driver returns it, with its definition as JSON text

  @AC-1 @FR-1 @regression
  Scenario: The live loop evaluates a stored strategy's components and fires its entry transition
    Given a live strategy "S1" of owner "u1" whose stored definition has component "a" (SMA period 1) and entry rule "a > 100"
    And the owner's watchlist contains "AAPL", whose last two daily closes are 94 and 104
    When the live loop runs one cycle
    Then the "a" component is computed once for "AAPL"
    And the pair ("u1", "S1", "AAPL") is in position after the cycle

  @AC-2 @FR-2 @regression
  Scenario: The stored symbols allowlist and deny list decide which symbols the live loop evaluates
    Given a live strategy "S1" of owner "u1" whose stored definition has component "a" (SMA period 1), entry rule "a > 100", a "signal_params.symbols" allowlist of "AAPL" and "MSFT", and "denied_symbols" "MSFT"
    And the owner holds no position and has an empty watchlist
    When the live loop runs one cycle
    Then the live loop fetches bars for "AAPL" only

  @AC-3 @FR-3 @regression
  Scenario: A strategy whose stored definition cannot be read is skipped, not evaluated as empty
    Given a live strategy "S1" of owner "u1" whose stored definition is the JSON string "not a definition" instead of a JSON object
    And a live strategy "S2" of owner "u1" whose stored definition has component "a" (SMA period 1) and entry rule "a > 100"
    And the owner's watchlist contains "AAPL", whose last two daily closes are 94 and 104
    When the live loop runs one cycle
    Then a WARN names strategy "S1" as unreadable
    And no bars are fetched for strategy "S1"
    And the pair ("u1", "S2", "AAPL") is in position after the cycle
