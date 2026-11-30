Feature: pipeline-cutover
  As the operator, I want my strategy alerts and the readiness and opportunity views served by the
  job-graph evaluation pipeline, switched only after the staging parity run agrees with the old path,
  so that one durable per-item pipeline replaces six bespoke loops.

  @AC-1 @FR-1
  Scenario: The switch is refused while parity has not met its sign-off criteria
    Given the staging parity reports for the last 10 closed sessions
    And the session of 2026-12-07 reports 1 unexplained state mismatch
    When the operator checks the cutover gate
    Then the gate reads "not met" and names session 2026-12-07

  @AC-2 @FR-2
  Scenario: The O-1 measurement is taken after feature 380 is deployed
    Given feature 380 was deployed on staging at 2026-12-01T00:00Z
    And 60 sandbox formula runs per staging host since then
    When the O-1 measurement is recorded
    Then its window starts at or after 2026-12-01T00:00Z
    And it lists p50 and p95 of duration and queue wait for homelab and digitalocean

  @AC-3 @FR-3
  Scenario: A pending outbox entry is delivered exactly once after the switch
    Given delivery is switched on
    And one pending outbox row for strategy "sma-cross" on "AAPL" for bar 2026-12-15, kind entry
    When the dispatcher runs twice
    Then notify receives exactly 1 alert for "sma-cross" on "AAPL"
    And the ledger receives exactly 1 "analysis.strategy.triggered" event for it
    And the outbox row is marked delivered

  @AC-4 @FR-3
  Scenario: Before the switch the dispatcher still suppresses
    Given delivery is switched off
    And one pending outbox row for "sma-cross" on "AAPL" for bar 2026-12-15
    When the dispatcher runs
    Then notify receives no alert
    And the outbox row is marked suppressed

  @AC-5 @FR-4
  Scenario: Conditions already true at the switch do not alert
    Given the live loop last evaluated bar 2026-12-14 with "sma-cross" on "AAPL" in position
    And delivery is switched on after that bar
    When the projection writes an entry transition for "AAPL" for bar 2026-12-14
    Then no alert is sent for it

  @AC-6 @FR-5
  Scenario: Opportunities are read from stored rows without recompute
    Given read source "projection"
    And stored result rows for 3 symbols for the latest closed session
    When ListOpportunities is called
    Then it returns rows for those 3 symbols
    And no recompute job is enqueued and no marketdata or indicators call is made

  @AC-7 @FR-6
  Scenario: The retired loops are gone after retirement
    Given the retirement has shipped
    When the analysis service starts
    Then no live-loop, opportunity-refresh or readiness-materializer task is started
    And none of the retired config keys is seeded or read

  @AC-8 @FR-7
  Scenario: Switching back before retirement restores the legacy path
    Given delivery was switched on and read source "projection"
    When the operator switches delivery off and read source back to "legacy"
    Then the next live-loop alert for "sma-cross" is sent by the live loop
    And EvaluateReadiness answers from the legacy path
