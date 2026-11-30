# Promoted from docs/roadmap/features/369-strategy-eval-projection/acceptance.feature at launch
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-369` tag.
# Durable business rules xstockstrat-marketdata guarantees for the stored-only reads that
# strategy evaluation makes: GetBars and GetSectorAsOf with stored_only neither warm nor record demand.

Feature: strategy-eval-projection
  As the platform operator, I want strategy evaluation to run as jobs that write a durable result
  projection and an outbox of transitions, in shadow beside the live loop with a parity report,
  so that I can switch alerts and reads to the new path with evidence.

  @AC-44 @FR-5 @FR-11 @feature-369
  Scenario Outline: A stored-only bars read neither warms nor fetches
    Given marketdata has no stored bars for "ZZTOP" and "ZZTOP" is not in the warm set
    When GetBars is called for "ZZTOP" with stored_only <flag>
    Then "ZZTOP" is <warm> the warm set afterwards
    And marketdata made <calls> vendor bar request for "ZZTOP"

    Examples:
      | flag  | warm   | calls |
      | true  | not in | 0     |
      | false | in     | 1     |

  @AC-45 @FR-5 @feature-369
  Scenario: A stored-only sector lookup records no classification demand
    When GetSectorAsOf is called for "AAPL" with stored_only true
    Then no classification demand is recorded for "AAPL"
