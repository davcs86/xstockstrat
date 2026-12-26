# Promoted from docs/roadmap/features/404-fix-link-recovered-order/acceptance.feature at integration
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-404` tag.
# Durable business rules xstockstrat-trading already guarantees — a rule enters only by promotion
# from a reviewed feature acceptance.feature, never by hand-authoring.

Feature: xstockstrat-trading — an order whose broker answer was lost is linked to the broker's order

  Background:
    Given Alpaca account "acct-1" with order "ord-1" (buy 10 AAPL, limit 100), placed with client order id "c-1"
    And Alpaca accepted it as "b-1", the answer was lost, and "ord-1" has no broker order id

  @AC-1 @FR-1 @regression @feature-404
  Scenario: A found order is linked and its fill is tracked
    Given the placement outcome of "c-1" is unknown
    When reconciliation runs and Alpaca lists "b-1" with the client order id of "c-1"
    Then "ord-1" is saved with broker order id "b-1" and the outcome of "c-1" is COMPLETED
    And when Alpaca then reports "b-1" filled with 10 at 99.5, "ord-1" is FILLED with 10 at 99.5

  @AC-2 @FR-2 @regression @feature-404
  Scenario: The account does not halt over its own found order
    Given a mismatch halts the account on the second check in a row
    And the first check saw "b-1" while the placement was still under way
    When the second check runs with the placement outcome unknown
    Then "ord-1" is linked to "b-1" and "acct-1" is not halted

  @AC-8 @FR-2 @feature-404
  Scenario: The account does not halt over the position and bracket legs of its own found order
    Given a mismatch halts the account on the second check in a row
    And Alpaca already filled "b-1" and lists its bracket legs "leg-s" and "leg-t"
    And the first check saw "b-1", both legs and the position of 10 AAPL while the placement was still under way
    When the second check runs with the placement outcome unknown
    Then "acct-1" is not halted
    And once the fill check has read "b-1", the next check finds no mismatch

  @AC-3 @FR-1 @feature-404
  Scenario: The outcome stays unknown when the link cannot be saved
    Given the placement outcome of "c-1" is unknown and the order cannot be saved
    When reconciliation runs and Alpaca lists "b-1" with the client order id of "c-1"
    Then the outcome of "c-1" is still unknown
    And the next reconciliation that can save "ord-1" saves broker order id "b-1" and marks "c-1" COMPLETED

  @AC-4 @FR-1 @feature-404
  Scenario: An order that already has a broker order id, or was canceled here, is not linked again
    Given the placement outcome of "c-1" is unknown and "ord-1" <state>
    When reconciliation runs and Alpaca lists "b-1" with the client order id of "c-1"
    Then "ord-1" keeps broker order id "<id>" and its status

    Examples:
      | state                            | id  |
      | was edited and is linked to "b-2" | b-2 |
      | was canceled here                |     |

  @AC-5 @FR-3 @regression @feature-404
  Scenario: A cancel before the link reaches Alpaca
    When the owner cancels "ord-1" and Alpaca finds "b-1" by the client order id of "c-1"
    Then Alpaca receives the cancel of "b-1"
    And "ord-1" is CANCELED with broker order id "b-1"

  @AC-6 @FR-3 @feature-404
  Scenario: A cancel that cannot be decided yet is refused and can be repeated
    When the owner cancels "ord-1" and <case>
    Then the cancel is refused with a message containing "<message>"
    And "ord-1" is still NEW, and the same cancel sent again asks Alpaca again

    Examples:
      | case                                                          | message                 |
      | Alpaca does not find it and the placement is still under way  | still being sent        |
      | Alpaca cannot be read                                         | could not be read       |

  @AC-7 @FR-3 @feature-404
  Scenario: A cancel of an order Alpaca does not have is done here
    Given the placement outcome of "c-1" is unknown
    When the owner cancels "ord-1" and Alpaca does not find it
    Then "ord-1" is CANCELED and Alpaca receives no cancel

  @AC-9 @FR-4 @feature-404
  Scenario: The placement's late answer does not undo a link
    Given the placement of "ord-1" is still waiting for its answer
    And a cancel linked "ord-1" to "b-1" and found it filled with 10 at 99.5
    When the placement is answered with "<answer>"
    Then "ord-1" is still FILLED with 10 at 99.5 and linked to "b-1", in memory and in the database
    And one "order.filled" event is in the ledger

    Examples:
      | answer                 |
      | accepted, nothing filled |
      | a timeout              |

  @AC-10 @FR-4 @feature-404
  Scenario: An accepted order that could not be saved is recovered
    Given Alpaca accepts "ord-1" as "b-1" but saving the order fails
    Then the outcome of "c-1" is not marked COMPLETED
    And once it is unknown, the next reconciliation saves "ord-1" with "b-1" and marks "c-1" COMPLETED
