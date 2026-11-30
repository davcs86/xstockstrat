Feature: pipeline-cutover
  As the operator, I want my strategy alerts and the readiness and opportunity views served by the
  job-graph evaluation pipeline, with the old loops removed in the same change, merged only after the
  staging parity run agrees with the legacy readiness and opportunity rows, so that one durable
  per-item pipeline replaces six bespoke loops.

  @AC-1 @FR-1
  Scenario: The merge gate is not met while one session has an unexplained readiness mismatch
    Given the staging parity reports of homelab and digitalocean for the last 10 closed sessions
    And the homelab report for session 2026-12-07 has 1 unexplained readiness mismatch
    When the parity sign-off is evaluated for N = 10
    Then the sign-off reads "not met" and names homelab session 2026-12-07 and aspect "readiness"

  @AC-2 @FR-1
  Scenario: The merge gate is met after N clean sessions on both hosts and both aspects
    Given 10 consecutive closed sessions on homelab and on digitalocean
    And every report has 0 unexplained readiness mismatches and 0 unexplained opportunity mismatches
    And every report compares at least K_readiness readiness pairs and K_opportunity opportunity rows per host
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
    And strategy "sma-cross" is live-enabled with "AAPL" in its signal_params.symbols allowlist
    And one pending outbox row for "sma-cross" on "AAPL" for the latest closed session 2026-12-15, kind entry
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
    And one pending outbox row for "rsi-dip" on "DINO" for the latest closed session, kind entry
    When the dispatcher runs
    Then notify receives no alert
    And the outbox row's state is "suppressed"

  @AC-7 @FR-5
  Scenario: Rows for older bars, replayed rows and rows from before the flip are not sent
    Given delivery was turned on at 2026-12-16T14:00Z and the latest closed session is 2026-12-16
    And pending outbox rows for "sma-cross" on "AAPL" for bar 2026-12-15, for "sma-cross" on "MSFT" for bar 2026-12-16 with state_source "replayed", and for "sma-cross" on "DINO" for bar 2026-12-16 created at 2026-12-16T13:00Z
    When the dispatcher runs at 2026-12-16T22:00Z
    Then notify receives no alert for any of the three rows
    And each of the three rows' state is "suppressed"

  @AC-8 @FR-6
  Scenario: No alert is sent after the merge until delivery is turned on
    Given the merged build is deployed with "analysis.pipeline.alert_delivery_enabled" false
    And 3 sessions close with 2 entry transitions for live-enabled strategies
    When the operator checks notify
    Then notify has received 0 strategy alerts since the deploy

  @AC-9 @FR-7
  Scenario: Opportunities are read from stored rows without bars or indicators calls
    Given stored result rows for "AAPL", "MSFT" and "DINO" for session 2026-12-15
    When ListOpportunities is called
    Then it returns rows for those 3 symbols
    And no job is enqueued and no GetBars, ComputeIndicator or ExecuteFormula call is made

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

  @AC-13 @FR-1
  Scenario: The opportunity aspect counts a mismatch when action differs for the same session
    Given for session 2026-12-15 the projection has "sma-cross" on "AAPL" with action "ENTER" and conviction 0.80
    And the legacy opportunity row for the same user, strategy, symbol and session has action "WATCH" and conviction 0.80
    When the opportunity parity for session 2026-12-15 is computed
    Then the report counts 1 opportunity mismatch for "sma-cross" on "AAPL"

  @AC-14 @FR-4
  Scenario: A transition outside the live loop's coverage is suppressed
    Given "analysis.pipeline.alert_delivery_enabled" is true
    And live-enabled strategy "sma-cross" has signal_params.symbols ["AAPL"]
    And one pending outbox row for "sma-cross" on "TSLA" for the latest closed session, kind entry, and "TSLA" is not held
    When the dispatcher runs
    Then notify receives no alert for "TSLA"
    And the outbox row's state is "suppressed"

  @AC-15 @FR-7
  Scenario: Strategy analytics queue share comes from the projection
    Given the projection has 4 opportunity rows for the user in session 2026-12-15, 1 of them for "sma-cross"
    When GetStrategyAnalytics is called for "sma-cross"
    Then queue_share is 0.25
