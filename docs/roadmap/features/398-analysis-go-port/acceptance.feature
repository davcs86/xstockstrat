Feature: analysis-go-port
  As the platform operator, I want xstockstrat-analysis reimplemented in Go with identical results,
  so that its memory footprint drops without any score, grade, backtest or opportunity changing.

  @AC-1 @FR-1
  Scenario: Recorded RPC transcripts replay identically
    Given transcripts recorded from the Python service covering all 23 RPCs
    When they are replayed against the Go service on a copy of the same database
    Then every response field matches, apart from fields allowed by a lettered difference in FR-5

  @AC-2 @FR-2
  Scenario: Fingerprints of stored strategies do not change
    Given the definition fingerprint of every strategy stored in the staging database, computed by Python
    When the Go service computes the fingerprint of the same definitions
    Then 100 percent of the fingerprints are byte-identical
    And ScoreStrategy reuses the stored evidence cells instead of starting from zero

  @AC-3 @FR-3
  Scenario: Compensated float summation is preserved
    Given the list of ten values 0.1
    When the Go scoring code sums it
    Then the result is exactly 1.0

  @AC-4 @FR-3
  Scenario: Backtest metrics are bit-identical
    Given a recorded 252-day equity curve and the Sharpe ratio and max drawdown Python returned for it
    When the Go service computes the metrics for the same curve
    Then both values have the same IEEE-754 bits as the Python values

  @AC-5 @FR-4
  Scenario: Jobs enqueued before the cutover finish after it
    Given 20 evaluation jobs enqueued by the Python service, 3 of them holding an unexpired lease
    When the Python service stops and the Go service starts
    Then all 20 jobs reach the done state and each result row is written exactly once

  @AC-6 @FR-5
  Scenario: An unlisted difference fails the replay
    Given a transcript step whose Go response differs from Python in a field no letter allows
    When the replay suite runs
    Then the suite fails and names the step and the field

  @AC-7 @FR-6 @FR-7
  Scenario: The selected limit and the repository gates hold
    When the CI gates run on the cutover change
    Then render-assert.jq fails if the analysis mem_limit differs from the measured selection
    And the xstockstrat-agent test suite passes without reading a deleted Python file
