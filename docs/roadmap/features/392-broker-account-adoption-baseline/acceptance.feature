Feature: broker-account-adoption-baseline
  As the owner of a broker account that already has history, I want xstockstrat to take the account
  over completely, so that it does not halt for things that existed before registration and does not
  lose track of an edited order.

  @AC-1 @FR-1
  Scenario: Orders and positions at registration are stored as the starting point
    Given an Alpaca account that lists the filled order "old-1" and holds 25 AAPL
    When its owner registers it in xstockstrat
    Then the stored starting point of the account contains order "old-1" and the position 25 AAPL
    And 3 reconciliation runs do not halt the account

  @AC-2 @FR-1
  Scenario: An order placed at the broker after registration still halts the account
    Given an Alpaca account registered with the starting point order "old-1"
    And the broker now also lists the order "new-1", which xstockstrat did not place
    When reconciliation observes it on 2 consecutive runs
    Then the account is halted with an unknown broker order "new-1"

  @AC-3 @FR-2
  Scenario: An IBKR account with earlier outside orders does not halt
    Given an IBKR account whose broker lists the filled order "555", placed before registration
    When its owner registers it and reconciliation runs 3 times
    Then the account is not halted

  @AC-4 @FR-3
  Scenario: An older order that is still working is listed and can be cancelled
    Given an Alpaca account whose broker lists the working sell stop "old-2" for 25 AAPL at 150.00
    When its owner registers it and reconciliation runs 3 times
    Then the account is not halted
    And the account's order list in xstockstrat shows a working sell stop for 25 AAPL at 150.00
    When the owner cancels that order in xstockstrat
    Then a cancel for "old-2" reaches Alpaca

  @AC-5 @FR-4
  Scenario: No position halt before the first sync has succeeded
    Given an Alpaca account that holds 25 AAPL was registered and its first position sync failed
    When reconciliation runs 3 times before any sync succeeds
    Then the account is not halted
    When a position sync succeeds and reconciliation runs 3 more times
    Then the account is not halted

  @AC-6 @FR-5
  Scenario: A lagging projection does not halt an account for a symbol held at registration
    Given an account registered holding 25 AAPL that then bought 10 AAPL through xstockstrat
    And the broker reports 35 AAPL while portfolio still shows 25
    When reconciliation runs 3 times
    Then the account is not halted

  @AC-7 @FR-6
  Scenario: A timed-out edit that the broker applied is picked up without a halt
    Given the edit of order "ord-1" (broker order "b-1") from quantity 10 to 7 timed out
    And the broker reports "b-1" as replaced by "b-2" with quantity 7
    When the fill poller and reconciliation each run 3 times
    Then "ord-1" has broker order id "b-2" and quantity 7
    And the account is not halted

  @AC-8 @FR-6
  Scenario: A replacement rejected after the original filled records the fill
    Given "ord-1" was edited from quantity 10 to 7 and is tracked as "b-2"
    And the broker reports "b-2" as rejected and "b-1" as filled with quantity 10 at 100.00
    When the fill poller and reconciliation each run 3 times
    Then "ord-1" is FILLED with quantity 10 at 100.00
    And the account is not halted

  @AC-9 @FR-7
  Scenario: Repeating an earlier edit reaches the broker
    Given order "ord-1" was edited from quantity 10 to 7 and then back to 10
    When its owner edits the quantity to 7 again
    Then an edit request with quantity 7 reaches the broker

  @AC-10 @FR-7
  Scenario: Retrying an edit the broker rejected is not reported as success
    Given the broker rejected the edit of "ord-1" to quantity 7
    When its owner sends the same edit again and the broker rejects it again
    Then the answer is an error and the order still shows quantity 10

  @AC-11 @FR-8
  Scenario Outline: An edit refused by feature 390 is allowed again
    Given the recorded paper-account observation for "<case>" exists
    And a "<case>" order "ord-1" for 10 shares on an Alpaca account
    When its owner changes the quantity to 7
    Then the edit reaches Alpaca and "ord-1" shows quantity 7 and its filled quantity is unchanged

    Examples:
      | case                      |
      | partly filled limit order |
      | unfilled auto-sized entry |

  @AC-12 @FR-9
  Scenario Outline: Only an auto-sized order opens a bracket
    Given a "<type>" buy of 10 AAPL with stop price 95.00 that was "<sizing>" on "<broker>"
    When the order fills
    Then <outcome>

    Examples:
      | type   | sizing     | broker | outcome                                    |
      | LIMIT  | auto-sized | Alpaca | a bracket row exists for the order         |
      | LIMIT  | hand-sized | Alpaca | no bracket row exists for the order        |
      | MARKET | hand-sized | IBKR   | no bracket row exists and no leg is sent   |
