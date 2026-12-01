Feature: marketdata-warm-set-ttl-prune
  As an operator, I want marketdata's warm-quote set to prune symbols that no request has touched within a TTL,
  so that the warm set and its per-symbol quote upserts and bar-ingest cycles stop growing without bound.

  @AC-1 @FR-1 @FR-2
  Scenario: A symbol not requested within the TTL leaves the warm set
    Given marketdata.stream.warm_ttl_ms is 86400000
    And "AAPL" was last marked warm 25 hours ago
    When the prune pass runs
    Then "AAPL" is not in the warm set
    And the next warm-quote poll and bar-ingest cycle do not request "AAPL"

  @AC-2 @FR-1
  Scenario: A symbol requested within the TTL stays warm
    Given marketdata.stream.warm_ttl_ms is 86400000
    And "MSFT" was first marked warm 30 hours ago and marked again by a GetLatestQuote call 1 hour ago
    When the prune pass runs
    Then "MSFT" is still in the warm set

  @AC-3 @FR-3
  Scenario: A pruned symbol is re-warmed on its next request
    Given "AAPL" was pruned from the warm set
    When a GetLatestQuote request for "AAPL" succeeds
    Then the response carries a quote for "AAPL"
    And "AAPL" is in the warm set and is included in the next warm-quote poll

  @AC-4 @FR-4
  Scenario: A non-positive TTL disables pruning
    Given marketdata.stream.warm_ttl_ms is 0
    And "AAPL" was last marked warm 30 days ago
    When the prune pass runs
    Then "AAPL" is still in the warm set

  @AC-5 @FR-4
  Scenario: A TTL change takes effect without a restart
    Given marketdata.stream.warm_ttl_ms is 0 and "AAPL" was last marked warm 2 hours ago
    When an operator sets marketdata.stream.warm_ttl_ms to 3600000
    Then the next prune pass removes "AAPL" from the warm set without restarting marketdata

  @AC-6 @FR-1
  Scenario: A symbol re-marked through the servability path stays warm
    Given marketdata.stream.warm_ttl_ms is 86400000
    And "NVDA" was first marked warm 30 hours ago and marked again by the servability path 1 hour ago
    When the prune pass runs
    Then "NVDA" is still in the warm set
