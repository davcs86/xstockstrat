# Promoted from docs/roadmap/features/414-fix-bracket-legs-unknown/acceptance.feature (C-16).
Feature: The bracket legs of a waiting entry do not halt its account (trading)

  An auto-sized Alpaca entry carries a stop-loss and a take-profit order, its legs. xstockstrat records their ids at the entry's
  complete fill (feature 417; before that, at the first fill). "ord-1" is an unfilled entry, sent as "b-1".

  @AC-1 @feature-414
  Scenario: The entry waits for its fill
    Given Alpaca lists "b-1" with a stop-loss and a take-profit leg, none of them filled
    When reconciliation runs more often than its grace period
    Then the account is not halted and no mismatch is recorded

  @AC-2 @feature-414
  Scenario: The entry is only stored
    Given "ord-1" ended without a fill and is in the database but not in memory
    When reconciliation runs more often than its grace period
    Then the account is not halted

  @AC-3 @feature-414
  Scenario Outline: Any other leg without a record still halts
    Given Alpaca lists <leg>
    When reconciliation runs more often than its grace period
    Then the account is halted for an unknown broker order

    Examples:
      | leg                                              |
      | a leg of an entry xstockstrat has no record of   |
      | a leg of "b-1" with filled shares                |
      | a leg of "b-1" that was changed at Alpaca's site |
      | a leg of an entry that has filled                |

  @AC-4 @feature-414
  Scenario: Reading one order returns its legs
    Given "b-1" is a bracket entry
    When xstockstrat reads "b-1" at Alpaca
    Then the answer names the stop-loss and the take-profit leg
