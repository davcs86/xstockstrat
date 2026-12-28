# Promoted from docs/roadmap/features/417-fix-inactive-bracket-stop/acceptance.feature (C-16).
Feature: xstockstrat shows a bracket only when its stop works (trading) (trading)

  "ord-1" is an auto-sized entry for 10 "AAPL" with a stop-loss and a take-profit order, its legs. Alpaca activates the legs only once the
  entry has filled completely.

  @AC-1 @feature-417
  Scenario: The bracket is recorded at the complete fill
    Given Alpaca fills 4, then 7, then all 10 shares of "ord-1"
    When the fill check reads each state
    Then no bracket is recorded for the partial fills
    And one ACTIVE bracket with both legs is recorded at the complete fill
    And the same holds when the answer to the order request already carries the fill

  @AC-2 @feature-417
  Scenario Outline: The legs of a partly filled entry do not halt the account
    Given Alpaca lists "ord-1" as <entry> with 4 filled, and its two legs without a fill
    When reconciliation runs more often than its grace period
    Then the account is not halted

    Examples:
      | entry            |
      | partially_filled |
      | canceled         |
      | expired          |

  @AC-3 @feature-417
  Scenario Outline: An entry that ends partly filled is reported
    Given 4 shares of "ord-1" have filled
    When the fill check reads "ord-1" as <end>
    Then the owner gets exactly 1 CRITICAL alert "Check the stop" that names the 4 of 10 shares
    And no bracket is recorded

    Examples:
      | end      |
      | canceled |
      | expired  |
      | rejected |

  @AC-4 @feature-417
  Scenario: The owner cancels a partly filled entry
    Given 4 shares of "ord-1" have filled
    When the owner cancels "ord-1" and the fill check reads its end
    Then the owner gets exactly 1 CRITICAL alert "Check the stop"
    And the same holds when the fill check first reads the 4 shares while the cancel is being saved

  @AC-5 @feature-417
  Scenario Outline: Nothing to report
    Given <case>
    When Alpaca reports the order as canceled
    Then no alert "Check the stop" is sent

    Examples:
      | case                                                |
      | a partly filled order without an automatic stop     |
      | a partly filled stop order                          |
      | a partly filled entry while brackets are turned off |
      | an entry without a fill                             |

  @AC-6 @feature-417
  Scenario: IBKR is unchanged
    Given the entry is at IBKR, where the legs are sent for the filled shares
    When 4 shares fill and the entry is canceled
    Then the bracket is ACTIVE with both legs and no alert "Check the stop" is sent

  @AC-7 @feature-417
  Scenario: A complete fill under another status
    Given Alpaca reports "ord-1" as "calculated" with all 10 shares filled
    When the fill check reads it
    Then one ACTIVE bracket with both legs is recorded and no alert "Check the stop" is sent
