# Promoted from docs/roadmap/features/405-fix-uncertain-cancel-status/acceptance.feature at integration
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-405` tag.
# Durable business rules xstockstrat-trading already guarantees — a rule enters only by promotion
# from a reviewed feature acceptance.feature, never by hand-authoring.

Feature: xstockstrat-trading — a cancel the broker did not confirm leaves the order as it is

  Background:
    Given account "acct-1" with order "ord-1" (buy 10 AAPL, limit 100), NEW at the broker as "b-1"

  @AC-1 @FR-1 @FR-2 @regression @feature-405
  Scenario Outline: An unconfirmed cancel of a working order changes nothing and can be repeated
    Given the broker answers the first cancel of "b-1" with <answer> and reports "b-1" as "accepted"
    When its owner cancels "ord-1"
    Then the answer is Unavailable with "cancel again"
    And "ord-1" is still NEW, no CANCELED write is saved and no "order.canceled" event is emitted
    When its owner cancels "ord-1" again
    Then a second cancel of "b-1" reaches the broker and "ord-1" is CANCELED

    Examples:
      | answer          |
      | status 503      |
      | a timeout       |
      | status 403      |

  @AC-2 @FR-1 @FR-2 @feature-405
  Scenario: Neither the cancel nor the order's status gets an answer
    Given the broker answers the first cancel of "b-1" with status 503 and the read of "b-1" with status 503
    When its owner cancels "ord-1"
    Then the answer is Unavailable with "could not be read" and "cancel again"
    And "ord-1" is still NEW and is still followed by the fill check
    When its owner cancels "ord-1" again
    Then a second cancel of "b-1" reaches the broker

  @AC-3 @FR-1 @feature-405
  Scenario Outline: The order's real status is taken over after an unconfirmed cancel
    Given the broker answers the cancel of "b-1" with status 503 and reports "b-1" as <broker status>
    When its owner cancels "ord-1"
    Then the cancel answers success <success> and "ord-1" is <status>

    Examples:
      | broker status              | success | status   |
      | "canceled"                 | true    | CANCELED |
      | "filled" with 10 at 99.5   | false   | FILLED   |

  @AC-4 @FR-1 @feature-405
  Scenario: An order the broker does not have is canceled here
    Given the broker answers the cancel and the read of "b-1" with status 404
    When its owner cancels "ord-1"
    Then "ord-1" is CANCELED

  @AC-5 @FR-2 @regression @feature-405
  Scenario: A cancel whose outcome was recorded as unknown can be sent again
    Given the outcome of an earlier cancel of "ord-1" is recorded as unknown
    When its owner cancels "ord-1"
    Then a cancel of "b-1" reaches the broker and "ord-1" is CANCELED

  @AC-6 @FR-3 @feature-405
  Scenario Outline: A cancel without a connection to the account
    Given "acct-1" is <state> and xstockstrat has no connection to it
    When its owner cancels "ord-1"
    Then <result>

    Examples:
      | state                    | result                                                            |
      | registered               | the cancel is refused with "not connected" and "ord-1" is still NEW |
      | not readable in the database | the cancel is refused and "ord-1" is still NEW                |
      | removed                  | "ord-1" is CANCELED                                               |

  @AC-7 @FR-4 @regression @feature-405
  Scenario: A fill read by the fill check and by a cancel is recorded once
    Given the fill check records "b-1" filled with 10 at 99.5 while the cancel of "b-1" is under way
    And the broker answers that cancel with status 503
    When the cancel reads "b-1" as filled too
    Then "ord-1" is FILLED and one "order.filled" event is in the ledger
    And an older answer "new" that arrives after "ord-1" was canceled does not change it

  @AC-8 @FR-4 @regression @feature-405
  Scenario Outline: An order canceled after a partial fill keeps the filled shares
    Given the broker reports "b-1" as canceled with 4 filled at 99.5
    When this is read <by>
    Then "ord-1" is CANCELED with 4 filled at 99.5
    And the ledger has one "order.partially_filled" and one "order.canceled" event

    Examples:
      | by                           |
      | after an unconfirmed cancel  |
      | by the fill check            |

  @AC-9 @FR-1 @feature-405
  Scenario: Canceling an order that already reads canceled adds no second event
    Given the fill check recorded "ord-1" as canceled
    When its owner cancels "ord-1" and the broker reports it canceled
    Then the cancel succeeds and one "order.canceled" event is in the ledger

  @AC-10 @FR-1 @feature-405
  Scenario: After a failed cancel on IBKR its status words are understood
    Given "acct-1" is an IBKR account that answers the cancel with status 500 and reports "b-1" as "Cancelled"
    When its owner cancels "ord-1"
    Then "ord-1" is CANCELED
