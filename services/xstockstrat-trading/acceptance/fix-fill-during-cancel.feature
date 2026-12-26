# Promoted from docs/roadmap/features/406-fix-fill-during-cancel/acceptance.feature at integration
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-406` tag.
# Durable business rules xstockstrat-trading already guarantees — a rule enters only by promotion
# from a reviewed feature acceptance.feature, never by hand-authoring.

Feature: xstockstrat-trading — shares that fill before a cancel takes effect are recorded

  Background:
    Given account "acct-1" with order "ord-1" (buy 10 AAPL, limit 100), NEW at the broker as "b-1"
    And the broker confirms the cancel of "b-1", so "ord-1" reads CANCELED

  @AC-1 @FR-1 @FR-3 @regression @feature-406
  Scenario: Shares filled before the cancel took effect are recorded
    Given the broker reports "b-1" as "partially_filled" with 2, then "pending_cancel" with 3, then canceled with 4 filled at 99.5
    When the fill check runs three times
    Then "ord-1" is CANCELED each time, at the end with 4 filled at 99.5
    And the ledger has three "order.partially_filled" events and one "order.canceled" event
    And a fourth fill check does not read "b-1"

  @AC-2 @FR-1 @regression @feature-406
  Scenario: An order that filled completely before the cancel took effect reads filled
    Given the broker reports "b-1" as filled with 10 at 99.5
    When the fill check runs
    Then "ord-1" is FILLED with 10 at 99.5 and one "order.filled" event is in the ledger

  @AC-3 @FR-3 @feature-406
  Scenario Outline: A cancel that ended as expected is not followed any longer
    Given the broker reports "b-1" as <state>
    When the fill check runs twice
    Then "b-1" is read once, "ord-1" is still CANCELED and one "order.canceled" event is in the ledger

    Examples:
      | state                      |
      | canceled with nothing filled |
      | not found                  |

  @AC-4 @FR-1 @feature-406
  Scenario: The order is read again after a failed read
    Given the first read of "b-1" fails
    When the fill check runs twice
    Then "b-1" is read twice

  @AC-5 @FR-2 @feature-406
  Scenario: A restart does not lose the filled shares
    Given the trading service restarts before the broker reported the final state of "b-1"
    And the broker reports "b-1" as canceled with 4 filled at 99.5
    When the fill check runs
    Then the 4 filled shares are recorded and "ord-1" is still CANCELED
    And "ord-1" is not among the open orders the bracket check acts on

  @AC-6 @FR-1 @regression @feature-406
  Scenario: A complete fill read while the cancel is being saved is kept
    Given "ord-1" has an active bracket with stop order "stop-1"
    And the fill check records "b-1" filled with 10 before the cancel is saved
    When the cancel is saved
    Then the cancel answers "not canceled" and "ord-1" is FILLED
    And "stop-1" is not canceled and one "order.filled" event is in the ledger

  @AC-7 @FR-4 @feature-406
  Scenario Outline: Shares of an entry that filled after its cancel raise an alert
    Given "ord-1" has the intended stop <stop>
    And 2 and then 4 shares filled before the cancel took effect
    When the fill check runs
    Then the owner gets <alerts> critical alert "Check the stop"
    And the order is first read after its own bracket orders were canceled

    Examples:
      | stop | alerts |
      | 95   | one    |
      | none | no     |

  @AC-8 @FR-4 @FR-5 @feature-406
  Scenario: An order that still works after its confirmed cancel raises one alert
    Given the broker still reports "b-1" as "accepted" 2 minutes after the cancel
    When the fill check runs twice
    Then the owner gets one critical alert "Canceled order still works"
    And 4 days after the cancel "b-1" is read no longer

  @AC-9 @FR-1 @FR-5 @feature-406
  Scenario: A canceled IBKR order
    Given "acct-1" is an IBKR account
    When IBKR reports "b-1" as "Cancelled" with 4 filled at 99.5
    Then "ord-1" is CANCELED with 4 filled at 99.5
    But when IBKR does not list "b-1", it is read for 10 minutes only

  @AC-10 @FR-5 @feature-406
  Scenario: Reads of canceled orders are bounded
    Given 12 canceled orders on "acct-1" whose end is not reported yet, and one open order
    When the fill check runs
    Then the open order is read first, then 5 of the canceled ones
    And after "acct-1" was removed they cause no read and no warning
