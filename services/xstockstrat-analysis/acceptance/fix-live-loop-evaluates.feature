# Promoted from docs/roadmap/features/382-fix-live-loop-evaluates/acceptance.feature
# (Constitution C-16).
Feature: fix-live-loop-evaluates (bug fix)
  Regression guard for defect report 2026-11-30-analysis-live-loop-empty-strategy-definition-defect (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md`):
  the live loop evaluated every strategy as an empty definition.

  Background:
    Given every strategy row is read from the database as the database driver returns it, with its definition as JSON text

  @AC-1 @FR-1 @regression @feature-382
  Scenario: The live loop evaluates a stored strategy's components and fires its entry transition
    Given a live strategy "S1" of owner "u1" whose stored definition has component "a" (SMA period 1) and entry rule "a > 100"
    And the owner's watchlist contains "AAPL", whose last two daily closes are 94 and 104
    When the live loop runs one cycle
    Then the "a" component is computed once for "AAPL"
    And the pair ("u1", "S1", "AAPL") is in position after the cycle
    And exactly one entry alert is sent for ("u1", "S1", "AAPL")
    And exactly one "analysis.strategy.triggered" ledger event is written for ("u1", "S1", "AAPL")

  @AC-2 @FR-2 @regression @feature-382
  Scenario: The stored symbols allowlist and deny list decide which symbols the live loop evaluates
    Given a live strategy "S1" of owner "u1" whose stored definition has component "a" (SMA period 1), entry rule "a > 100", a "signal_params.symbols" allowlist of "AAPL" and "MSFT", and "denied_symbols" "MSFT"
    And the owner holds no position and has an empty watchlist
    When the live loop runs one cycle
    Then the live loop fetches bars for "AAPL" only

  @AC-3 @FR-3 @regression @feature-382
  Scenario Outline: A strategy whose stored definition is not a JSON object is skipped, not evaluated as empty
    Given a live strategy "S1" of owner "u1" whose stored definition is <stored> instead of a JSON object
    And a live strategy "S2" of owner "u1" whose stored definition has component "a" (SMA period 1) and entry rule "a > 100"
    And the owner's watchlist contains "AAPL", whose last two daily closes are 94 and 104
    When the live loop runs one cycle
    Then a WARN names strategy "S1" as unreadable
    And the live-loop pair counter records one "unreadable" outcome
    And no bars are fetched for strategy "S1"
    And the pair ("u1", "S2", "AAPL") is in position after the cycle

    Examples:
      | stored                              |
      | the JSON string "not a definition"  |
      | JSON null                           |

  @AC-4 @FR-2 @regression @feature-382
  Scenario: A signal-eligible strategy also evaluates the owner's and the system's signalled symbols
    Given a live strategy "S1" of owner "u1" whose stored definition has component "a" (SMA period 1), entry rule "a > 100" and "signal_eligible" true
    And the owner's watchlist contains "AAPL"
    And the owner has an active signal for "MSFT" and the system has an active signal for "NVDA"
    When the live loop runs one cycle
    Then the live loop fetches bars for "AAPL", "MSFT" and "NVDA"

  @AC-5 @FR-4 @regression @feature-382
  Scenario: A pair whose computation hangs is abandoned and the cycle continues
    Given a live strategy "S1" of owner "u1" whose stored definition has a custom-formula component and entry rule on it
    And the owner's watchlist contains "AAPL" and "MSFT"
    And the formula call for "AAPL" does not return
    When the live loop runs one cycle
    Then the pair ("u1", "S1", "AAPL") is abandoned after the per-pair deadline with a WARN
    And the live-loop pair counter records one "timeout" outcome
    And the pair ("u1", "S1", "MSFT") is evaluated in the same cycle

  @AC-6 @FR-5 @regression @feature-382
  Scenario Outline: The live loop decides on the last closed session's bar, and only once 369 would
    Given a live strategy "S1" of owner "u1" whose stored definition has component "a" (SMA period 1) and entry rule "a > 100"
    And the owner's watchlist contains "AAPL"
    And "AAPL" has daily bars stamped at 00:00 New York of each date: close 94 on 2026-11-25, <close_26> on 2026-11-26, <close_27> on 2026-11-27 and a forming 2026-11-30 bar at 104
    And the last closed NYSE session is 2026-11-27 and its data-stage run is <run>
    When the live loop runs one cycle on 2026-11-30
    Then the decision uses the <used> bar
    And the pair ("u1", "S1", "AAPL") is <position> after the cycle
    And <alerts> entry alert is sent for ("u1", "S1", "AAPL")

    Examples:
      | close_26 | close_27 | run      | used       | position        | alerts |
      | 95       | 95       | done     | 2026-11-27 | not in position | no     |
      | 95       | 101      | done     | 2026-11-27 | in position     | one    |
      | 95       | 101      | not done | 2026-11-26 | not in position | no     |
