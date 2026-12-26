# Promoted from docs/roadmap/features/403-fix-order-intent-outcomes/acceptance.feature at integration
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-403` tag.
# Durable business rules xstockstrat-trading already guarantees — a rule enters only by promotion
# from a reviewed feature acceptance.feature, never by hand-authoring.

Feature: xstockstrat-trading — order outcomes are saved, and a refused or outdated request reaches the broker when sent again

  @AC-1 @FR-1 @regression @feature-403
  Scenario: The outcome of an order intent is saved in PostgreSQL
    Given a PENDING order intent, with the driver in its default mode and in its PgBouncer mode
    When it is finalized COMPLETED with an order for 10 AAPL at 100
    Then the row is COMPLETED and its saved response reads back as that order

  @AC-2 @FR-2 @regression @feature-403
  Scenario: An edit the broker refused is sent again
    Given a NEW limit order at 100 on an Alpaca account whose edit to 101 the broker refused with HTTP 422
    When its owner sends the same edit again and the broker accepts it
    Then the broker received 2 edits and the order shows 101

  @AC-3 @FR-3 @regression @feature-403
  Scenario: An edit back to earlier values reaches the broker
    Given an order for 10 edited to 7 and then back to 10
    When its owner edits it to 7 again
    Then the broker received 3 edits and the order shows 7

  @AC-4 @FR-2 @regression @feature-403
  Scenario: An Alpaca order the broker refused is sent again
    Given an order with client order id "c-1" that Alpaca refused for buying power
    When the same order is sent again with client order id "c-1" and Alpaca accepts it
    Then the broker received 2 submissions with the same broker client order id and the caller gets the accepted order

  @AC-5 @FR-2 @feature-403
  Scenario: An IBKR order the broker refused is not sent again
    Given an order with client order id "c-2" that IBKR refused
    When the same order is sent again with client order id "c-2"
    Then the caller gets FailedPrecondition saying the broker refused it, and the broker received 1 submission

  @AC-6 @FR-4 @regression @feature-403
  Scenario: A placement completed by reconciliation answers with the current order
    Given a COMPLETED intent for order "ord-1" with no saved response
    When the same placement is sent again
    Then the caller gets order "ord-1" as it is now, and the broker receives nothing

  @AC-7 @FR-2 @FR-3 @feature-403
  Scenario: Two identical retries send one request
    Given a refused edit that two callers send again at the same time
    When both find the refused row
    Then one reaches the broker and the other is refused as still pending

  @AC-8 @FR-3 @regression @feature-403
  Scenario: A double click sends one edit
    Given an edit of an order from 10 to 7 that the broker has not answered yet
    When a second identical edit read the order before the first was answered, and continues after it
    Then the broker received 1 edit and both callers get the order with quantity 7

  @AC-9 @FR-3 @regression @feature-403
  Scenario: An edit is sent again when a later edit's outcome is unknown
    Given an order edited to 7, then edited to 10 with a broker timeout
    When its owner edits it to 7 again
    Then the broker received 3 edits

  @AC-10 @FR-5 @regression @feature-403
  Scenario Outline: A broker error is refused or uncertain
    When Alpaca answers an order or an edit with <answer>
    Then the outcome is <outcome>

    Examples:
      | answer                                  | outcome   |
      | HTTP 502                                | uncertain |
      | a connection dropped after the request  | uncertain |
      | HTTP 200 with an unreadable body        | uncertain |
      | HTTP 422                                | refused   |
      | a connection that could not be opened   | refused   |

  @AC-11 @FR-5 @regression @feature-403
  Scenario Outline: An IBKR error is refused or uncertain
    When IBKR answers an order with <answer>
    Then the outcome is <outcome>

    Examples:
      | answer                                        | outcome   |
      | HTTP 503                                      | uncertain |
      | HTTP 200 with a body that is not a reply      | uncertain |
      | HTTP 200 with {"error": "Insufficient funds"} | refused   |
      | HTTP 400                                      | refused   |
