Feature: pipeline-cutover
  As the operator, I want my strategy alerts and the readiness and opportunity views served by the
  job-graph evaluation pipeline, with the old loops removed in the same change, merged only after the
  staging parity run agrees with the legacy readiness and opportunity rows, so that one durable
  per-item pipeline replaces six bespoke loops.

  @AC-1 @FR-1
  Scenario: The merge gate is not met while one session has an unexplained mismatch
    Given the staging parity reports of homelab and digitalocean for the last 10 closed sessions
    And the homelab report for session 2026-12-07 has 1 unexplained readiness mismatch
    When the parity sign-off is evaluated for N = 10
    Then the sign-off reads "not met" and names homelab session 2026-12-07

  @AC-2 @FR-1
  Scenario: The merge gate is met after N clean sessions on both hosts
    Given 10 consecutive closed sessions on homelab and on digitalocean
    And every report has 0 unexplained readiness mismatches and 0 unexplained state mismatches
    When the parity sign-off is evaluated for N = 10
    Then the sign-off reads "met" and lists the 10 sessions per host

  @AC-3 @FR-2
  Scenario: The O-1 measurement window starts after feature 380 is deployed
    Given feature 380 was deployed on staging at 2026-12-01T00:00Z
    And 60 sandbox formula runs per staging host since then
    When the O-1 measurement is recorded in context.md
    Then its window starts at or after 2026-12-01T00:00Z
    And it lists p50 and p95 of duration and queue wait for homelab and digitalocean

  @AC-4 @FR-3
  Scenario: A pending outbox entry is delivered exactly once when delivery is on
    Given "analysis.pipeline.alert_delivery_enabled" is true
    And strategy "sma-cross" is live-enabled
    And one pending outbox row for "sma-cross" on "AAPL" for bar 2026-12-15, kind entry
    When the dispatcher runs twice
    Then notify receives exactly 1 alert for "sma-cross" on "AAPL"
    And the ledger receives exactly 1 "analysis.strategy.triggered" event for it
    And the outbox row's state is "delivered"

  @AC-5 @FR-3 @FR-6
  Scenario: With delivery off the dispatcher sends nothing
    Given "analysis.pipeline.alert_delivery_enabled" is false
    And one pending outbox row for "sma-cross" on "AAPL" for bar 2026-12-15
    When the dispatcher runs
    Then notify receives no alert and the ledger receives no event
    And the outbox row's state is "suppressed"

  @AC-6 @FR-4
  Scenario: A strategy that is not live-enabled does not alert
    Given "analysis.pipeline.alert_delivery_enabled" is true
    And strategy "rsi-dip" has live_enabled false
    And one pending outbox row for "rsi-dip" on "DINO" for bar 2026-12-15, kind entry
    When the dispatcher runs
    Then notify receives no alert
    And the outbox row's state is "suppressed"

  @AC-7 @FR-5
  Scenario: Turning delivery on does not send transitions created before it
    Given a pending outbox row for "sma-cross" on "AAPL" created at 2026-12-15T22:00Z
    And "analysis.pipeline.alert_delivery_enabled" is set to true at 2026-12-16T14:00Z
    When the dispatcher runs at 2026-12-16T14:05Z
    Then notify receives no alert for that row
    And the outbox row's state is "suppressed"

  @AC-8 @FR-6
  Scenario: No alert is sent after the merge until delivery is turned on
    Given the merged build is deployed with "analysis.pipeline.alert_delivery_enabled" false
    And 3 sessions close with 2 entry transitions for live-enabled strategies
    When the operator checks notify
    Then notify has received 0 strategy alerts since the deploy

  @AC-9 @FR-7
  Scenario: Opportunities are a pure read of stored rows
    Given stored result rows for "AAPL", "MSFT" and "DINO" for session 2026-12-15
    When ListOpportunities is called
    Then it returns rows for those 3 symbols
    And no job is enqueued and no marketdata or indicators call is made

  @AC-10 @FR-8
  Scenario: The retired loops and keys are gone after the deploy
    Given the merged build is deployed
    When the analysis service starts
    Then no live-loop, opportunity-refresh or readiness-materializer task is started
    And "analysis.engine.eval_interval_seconds" and "analysis.readiness_materializer.enabled" are neither seeded nor read

  @AC-11 @FR-9
  Scenario: The opportunities page shows the stored session instead of a computing state
    Given stored result rows for session 2026-12-15 and none newer
    When the operator opens /insights/opportunities
    Then the page shows the rows with "as of 2026-12-15"
    And no "computing" indicator is shown

  @AC-12 @FR-9
  Scenario: The agent's opportunities tool reports the stored session
    Given stored result rows for session 2026-12-15
    When the agent tool backed by ListOpportunities is called
    Then its response carries the session date 2026-12-15
    And docs/runbooks/mcp-tools.md describes that field
