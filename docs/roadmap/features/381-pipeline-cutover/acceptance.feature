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
    Given 10 consecutive closed sessions on homelab and on digitalocean after 382 and the precursor were deployed, with no analysis deploy during them
    And every session's readiness sample of about 100 pairs has 0 unexplained mismatches
    And every session's opportunity report has compared / denominator of at least 0.8 and at least 50 compared pairs, the denominator being compared + not_comparable{projection_unevaluated} + not_comparable{fallback} + legacy_only{membership}, with 0 unexplained mismatches
    And every live-enabled strategy and every leaf fn kind it uses has at least 1 compared pair across the window
    When the parity sign-off is evaluated for N = 10
    Then the sign-off reads "met" and lists the 10 sessions per host
    And the transition comparison is reported alongside it as supporting evidence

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
    Given "pipeline.evaluation_enabled" is true and an evaluation run for 2026-12-16 exists
    And the dispatch job runs for session 2026-12-16 at 2026-12-16T23:30Z, no evaluation run exists for a later session, and no dispatch job for 2026-12-15 is ready or running
    And delivery was turned on at 2026-12-16T23:00Z, so "analysis.pipeline.alert_delivery_enabled" is true and evaluation_delivery.enabled_since is 2026-12-16T23:00Z
    And pending outbox rows for "sma-cross" on "AAPL" for bar 2026-12-15 with eval_session 2026-12-15 created at 2026-12-15T22:40Z, for "sma-cross" on "MSFT" for bar 2026-12-16, kind entry, created at 2026-12-16T23:10Z with state_source "replayed", and for "sma-cross" on "DINO" for bar 2026-12-16 created at 2026-12-16T22:45Z
    When the dispatcher runs and the abandonment sweep for 2026-12-15 runs
    Then notify receives no alert for any of the three rows
    And their suppress_reason values are "older_session", "replayed" and "before_enabled"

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
    And no QuerySignals, ListPositions or ListWatchlists call is made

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

  # @AC-13 belongs to the precursor feature eval-parity-opportunities (operator decision P, 2026-11-30);
  # the ID is not reused here. It is implemented as 385 AC-13: the gate evaluation (385 D-21).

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

  @AC-16 @FR-7
  Scenario: A pair with no stored row reads as not evaluated
    Given strategy "sma-cross" is active and "NVDA" has no result row for the latest session
    When EvaluateReadiness is called for "sma-cross" on "NVDA"
    Then the readiness for "NVDA" is marked not evaluated
    And it is not reported as 0 of 0 conditions passing

  @AC-17 @FR-7
  Scenario: Signal confidence survives the cutover through the session signal snapshot
    Given the session signal snapshot records a buy signal on "AAPL" with conviction 0.55 and headline "own note" in the user's rows
    And a buy signal on "AAPL" with conviction 0.72 and headline "Insider buy" in the system rows
    And a stored result row for "sma-cross" on "AAPL" for the latest session
    When ListOpportunities is called
    Then the "AAPL" row has signal_confidence 0.72 and thesis "Insider buy"
    And composite_score and symbol_score are unset
    And no QuerySignals call is made

  @AC-18 @FR-8
  Scenario: A late evaluation run raises the staleness alert
    Given session 2026-12-15 closed at 2026-12-15T21:00Z
    And its evaluation run has no done_at at 2026-12-16T03:00Z
    When the evaluation watch ticks at 2026-12-16T03:01Z
    Then it logs WARN "evaluation run late: session=2026-12-15"
    And the analysis staleness alert fires
    And no alert rule, dashboard panel or produced-signal entry refers to "live_loop: cycle complete"

  @AC-19 @FR-7
  Scenario: A deny-listed pair is shown muted and an uncovered pair is not shown
    Given strategy "sma-cross" denies "XOM", is bound to watchlist symbols "XOM" and "AAPL", and is not live-enabled
    And the snapshot also holds "TSLA", which is neither held, bound nor covered for "sma-cross"
    And stored result rows for "sma-cross" on "XOM" (entry_denied "deny_list"), "AAPL" and "TSLA"
    When ListOpportunities is called
    Then the "XOM" row is muted
    And there is a row for "AAPL" and no row for "TSLA"

  @AC-20 @FR-7
  Scenario: Blend rows are filtered in memory from the session signal snapshot
    Given the fundamentals blend strategy has stored rows for "MSFT" and "KO" for session 2026-12-15
    And the complete system signal snapshot for 2026-12-15 marks "MSFT" fundsignal and has no row for "KO"
    When ListOpportunities is called
    Then the blend row for "MSFT" is returned and the blend row for "KO" is not
    And no QuerySignals call is made

  @AC-22 @FR-7
  Scenario: Held-but-unbound and signal-only rows are not produced
    Given "XOM" is held and bound to no strategy, and "PLTR" has only a buy signal and no strategy row
    When ListOpportunities is called
    Then no row has strategy_id "" for "XOM" or "PLTR"

  @AC-23 @FR-6
  Scenario: Delivery on with evaluation off pages the operator
    Given "analysis.pipeline.alert_delivery_enabled" is true
    And "analysis.pipeline.evaluation_enabled" is false
    When the maintenance tick runs the evaluation watch
    Then it logs ERROR "alert delivery on while evaluation is off"
    And the kill-switch alert fires

  @AC-21 @FR-4
  Scenario: The blend strategy sends no alert until program feature 6
    Given "analysis.pipeline.alert_delivery_enabled" is true and the blend strategy is live-enabled
    And one pending outbox row for the blend strategy on "MSFT" for the latest session, kind entry
    When the dispatcher runs
    Then notify receives no alert
    And the row's suppress_reason is "blend"

  @AC-24 @FR-6
  Scenario: Delivery on with the worker off pages the operator
    Given "analysis.pipeline.alert_delivery_enabled" is true
    And "analysis.pipeline.worker_enabled" is false and "analysis.pipeline.evaluation_enabled" is true
    When the maintenance tick runs
    Then no reap, settle, ensure or stats step runs
    And the evaluation watch logs ERROR "alert delivery on while evaluation is off: worker=false evaluation=true"
    And the kill-switch alert fires

  @AC-25 @FR-3
  Scenario: A dispatch that stopped after delivering rows is continued under a parseable epoch
    Given session 2026-12-15 is the latest closed session and session 2026-12-16 has no evaluation run
    And the dispatch job for epoch "2026-12-15" delivered 20 rows and returned Succeeded with 30 rows still pending
    When the evaluation ensure ticks
    Then it enqueues "evaluation.dispatch" with epoch "2026-12-15~c1"
    And the dispatch handler parses "2026-12-15~c1" as session 2026-12-15
    And parse_session_epoch still rejects "2026-12-15~c1" with a PermanentJobError

  @AC-26 @FR-7
  Scenario: A truncated system signal drain keeps the data stage snapshot and blend rows, marked unverified
    Given the data stage's system signal drain hits the 50-page cap on its last attempt for session 2026-12-15
    Then the system row is snapshotted with signals_truncated true and keeps the partial signal set
    And analysis.data_stage.signal_snapshot counts outcome "truncated" once for the system row and session
    When the fundamentals blend strategy has a stored row for "KO", which has no system snapshot row, and ListOpportunities is called
    Then the blend row for "KO" is returned with blend_membership_unverified true
    And analysis.opportunity.blend_unverified counts the row

  @AC-28 @FR-3
  Scenario: A dead dispatch is continued with backoff and pages once per session
    Given session 2026-12-15 is the latest closed session and notify is unavailable
    When the dispatch job for epoch "2026-12-15" and then continuation jobs "2026-12-15~c1" and "2026-12-15~c2" each end dead
    Then the next continuation is enqueued no sooner than 5, 10 and 20 minutes after each dead job finished
    And analysis.evaluation.dispatch_dead is counted once for session 2026-12-15
    And the ERROR "evaluation dispatch dead" is logged exactly once for session 2026-12-15

  @AC-29 @FR-4
  Scenario: A covered allowlist transition without a signal is delivered
    Given "analysis.pipeline.alert_delivery_enabled" is true
    And live-enabled strategy "sma-cross" has signal_params.symbols ["AAPL"] and "AAPL" has no active signal
    And one pending outbox row for "sma-cross" on "AAPL" for the latest closed session, kind entry
    When the dispatcher runs
    Then notify receives 1 alert for "sma-cross" on "AAPL"

  @AC-27 @FR-3
  Scenario: A resent strategy alert is stored and shown once
    Given notify has stored an alert with idempotency_key "u1|sma-cross|AAPL|2026-12-15|entry"
    When EmitAlert is called again with the same idempotency_key
    Then it returns the first alert's alert_id
    And notify stores no second alert row
    And no StreamAlerts subscriber, Web Push device or fan-out channel receives it again
    And an EmitAlert with an empty idempotency_key is never deduplicated

  @AC-30 @FR-7
  Scenario: Held and bound state come from the session snapshot
    Given the data stage snapshot for session 2026-12-15 binds "AAPL" to "sma-cross" for the user and holds no position in "AAPL"
    And after the snapshot the user buys "AAPL" and binds "MSFT" to "sma-cross"
    And stored result rows for "sma-cross" on "AAPL" and "MSFT" for 2026-12-15, and "sma-cross" is not live-enabled
    When ListOpportunities is called
    Then the "AAPL" row is returned without provenance "position"
    And there is no row for "MSFT"
    And no portfolio call is made

  @AC-31 @FR-7
  Scenario: A binding to an active non-live strategy shows its evaluated readiness
    Given "AAPL" is bound to active strategy "rsi-dip", which is not live-enabled, in the session snapshot for 2026-12-15
    And a stored result row for "rsi-dip" on "AAPL" with 2 of 3 conditions passing
    And "MSFT" is bound to strategy "gone", which is deleted
    When ListOpportunities is called
    Then the "AAPL" row for "rsi-dip" shows 2 of 3 conditions passing
    And there is no row for "MSFT"

  @AC-32 @FR-7
  Scenario: A user missed by the latest snapshot reads their newest done, snapshotted session
    Given the user is snapshotted for session 2026-12-15 and left out of the snapshot for 2026-12-16
    And stored result rows for the user exist for 2026-12-15
    When ListOpportunities is called after 2026-12-16 is evaluated
    Then the rows for 2026-12-15 are returned with session_date 2026-12-15

  @AC-33 @FR-4
  Scenario: The dispatcher decides watchlist coverage from the session snapshot
    Given "analysis.pipeline.alert_delivery_enabled" is true and portfolio is unavailable
    And live-enabled strategy "sma-cross" has no symbols allowlist and "DINO" is in the user's data_stage_bindings for 2026-12-15 with strategy_id ""
    And one pending outbox row for "sma-cross" on "DINO" for 2026-12-15, the latest session, kind entry
    When the dispatcher runs
    Then notify receives 1 alert for "sma-cross" on "DINO"
    And no portfolio call is made

  @AC-34 @FR-7
  Scenario: A pair unevaluated in the read session is filled from its newest done row
    Given session 2026-12-16 is done and snapshotted for the user
    And active strategy "sma-cross" on "AAPL" has a 2026-12-16 row with no failure
    And "sma-cross" on "MSFT" has a 2026-12-16 row with failure "deferred" and a 2026-12-15 row with no failure
    And "sma-cross" on "TSLA" has a 2026-12-16 row with failure "evaluation_failed" and a 2026-12-15 row with no failure
    When ListOpportunities is called
    Then the "AAPL" row has session_date 2026-12-16 and the "MSFT" row has session_date 2026-12-15
    And the "TSLA" row has session_date 2026-12-16 and failure "evaluation_failed"
    And there is exactly one row per strategy and symbol

  @AC-35 @FR-5
  Scenario: A transition missed while the user was not evaluated is alerted once as caught up
    Given "analysis.pipeline.alert_delivery_enabled" is true and "sma-cross" is live-enabled and covers "AAPL"
    And the user was left out of the snapshot for 2026-12-15, when "sma-cross" would have entered "AAPL"
    And the prior row for "sma-cross" on "AAPL" is 2026-12-14 with in_position false, and 2026-12-16 does not deny entry
    When session 2026-12-16 is evaluated for the user with fold state_source "caught_up" and the dispatcher runs twice
    Then notify receives exactly 1 alert titled "Caught up:" for "sma-cross" entering "AAPL" on 2026-12-15
    And its idempotency_key is "<user>|sma-cross|AAPL|2026-12-15|entry"

  @AC-36 @FR-5
  Scenario: A replayed fold emits no caught-up alert
    Given the prior row for "sma-cross" on "AAPL" is outside the fetched bars, so the fold is "replayed"
    And the prior row has in_position false and the replayed state before session 2026-12-16's own bar is in position
    And session 2026-12-16's own bar decides neither
    When session 2026-12-16 is evaluated
    Then no outbox row with caught_up true is written for "sma-cross" on "AAPL"
    And "sma-cross" on "AAPL" is marked in analysis.evaluation_orphan_exit

  @AC-37 @FR-8
  Scenario: A user left out of the data stage snapshot pages the operator
    Given the data stage leaves users "u1" and "u2" out of the snapshot for session 2026-12-16
    And the system signal drain for 2026-12-16 also fails
    When the universe job writes the session's data_stage_users rows
    Then the WARN "data stage: user left out of snapshot" is logged at least once for "u1" and for "u2", before the data_stage_users rows commit
    And a retried universe job may log the line again for the same users
    And no such line is logged for the SYSTEM_IDENTITY row
    And each user id appears only in the message body, never as a log attribute or label
    And the data-stage snapshot alert fires

  @AC-38 @FR-7
  Scenario: Readiness serves a deferred pair's newest good row with its own as-of session
    Given "sma-cross" on "MSFT" has a newest row for 2026-12-16 with failure "deferred" and a 2026-12-15 row with 2 of 3 conditions passing
    And "sma-cross" on "AAPL" has a newest row for 2026-12-16 with 1 of 3 conditions passing
    And "sma-cross" on "TSLA" has a newest row for 2026-12-16 with failure "evaluation_failed"
    When EvaluateReadiness is called for "sma-cross" on "MSFT", "AAPL" and "TSLA"
    Then "MSFT" reports 2 of 3 conditions passing with as_of_session 2026-12-15
    And "AAPL" reports 1 of 3 conditions passing with as_of_session 2026-12-16
    And "TSLA" is reported as failed for 2026-12-16
    And GetWatchlistReadiness reports the same rows

  @AC-39 @FR-5
  Scenario: No caught-up alert without a net change, an evaluation gap, or an allowed entry
    Given "analysis.pipeline.alert_delivery_enabled" is true
    And "sma-cross" on "AAPL" entered and exited inside a gap left by failed snapshots
    And "sma-cross" on "MSFT" would have entered while "MSFT" was outside the user's universe
    And "sma-cross" on "XOM" would have entered inside an evaluation gap but 2026-12-16 denies entry for "XOM"
    When session 2026-12-16 is evaluated and the dispatcher runs
    Then no caught-up outbox row is written for "AAPL", "MSFT" or "XOM"

  @AC-40 @FR-5
  Scenario: The previous session's abandonment sweep keeps a fresh caught-up row
    Given session 2026-12-16's evaluation wrote a caught-up row for bar 2026-12-15 with eval_session 2026-12-16
    When the abandonment sweep for session 2026-12-15 runs
    Then the caught-up row is still pending

  @AC-41 @FR-5
  Scenario: After a denied caught-up entry, the pair's first exit is not alerted
    Given "sma-cross" on "XOM" crossed into a position inside an evaluation gap and session 2026-12-16 denies entry for "XOM"
    When session 2026-12-16 is evaluated
    Then no caught-up entry row is written and "XOM" is marked in analysis.evaluation_orphan_exit
    When a later session's evaluation writes the exit for "sma-cross" on "XOM"
    Then that exit row is suppressed with reason "orphan_exit" and the mark is deleted
    And the next exit after that is delivered normally

  @AC-45 @FR-5
  Scenario: A caught-up exit while the orphan mark exists is suppressed
    Given "sma-cross" on "XOM" is marked in analysis.evaluation_orphan_exit
    And the next evaluated session folds a gap whose net change is an exit for "sma-cross" on "XOM"
    When that session is evaluated
    Then the caught-up exit row is suppressed with reason "orphan_exit"
    And the mark is deleted

  @AC-43 @FR-5
  Scenario Outline: An orphan mark cleared by state never suppresses a genuine exit
    Given "sma-cross" on "XOM" is marked in analysis.evaluation_orphan_exit after a withheld caught-up entry
    And <clearing> leaves the stored state for "sma-cross" on "XOM" out of position with no exit outbox row
    Then the mark is deleted
    When a later session writes a genuine entry for "sma-cross" on "XOM" that is delivered
    And a session after that writes its exit
    Then that exit is delivered, not suppressed

    Examples:
      | clearing                                                                  |
      | a later gap containing a session where "XOM" was outside the universe     |
      | a caught-up exit older than 7 days before the detecting session           |

  @AC-46 @FR-5
  Scenario: A gap exit followed by the session's own entry delivers both the entry and its exit
    Given "sma-cross" on "XOM" is marked in analysis.evaluation_orphan_exit
    And session 2026-12-16 folds a gap that exits "XOM" and its own bar enters "XOM"
    When session 2026-12-16 is evaluated
    Then the mark is deleted because the state before the session's own bar is out of position
    And the entry for 2026-12-16 is delivered
    And the following exit is delivered

  @AC-44 @FR-5
  Scenario: A session that withholds a caught-up entry and decides its own exit suppresses that exit
    Given session 2026-12-16 withholds a caught-up entry for "sma-cross" on "XOM" because it denies entry
    And session 2026-12-16's own bar is an exit for "sma-cross" on "XOM"
    When session 2026-12-16 is evaluated
    Then the exit row for 2026-12-16 is suppressed with reason "orphan_exit" and drained_at set
    And no mark remains for "sma-cross" on "XOM"

  @AC-42 @FR-5
  Scenario: No caught-up alert when a skipped session was outside the universe or is beyond retention
    Given "sma-cross" on "MSFT" was not in the user's snapshotted universe for closed session 2026-12-12
    And "sma-cross" on "NVDA" skipped a session older than the snapshot retention
    When session 2026-12-16 is evaluated and both pairs changed position net across the skipped sessions
    Then no caught-up outbox row is written for "MSFT" or "NVDA"

  @AC-47 @FR-5
  Scenario: A transition missed on a vendor-gap session is caught up
    Given "AAPL" was in the user's snapshotted universe for closed session 2026-12-15 but its bar arrived only after evaluation
    And "sma-cross" on "AAPL" entered on 2026-12-15 by the backfilled bar, with no other skipped session
    When session 2026-12-16 is evaluated and the dispatcher runs
    Then notify receives 1 alert titled "Caught up:" for "sma-cross" entering "AAPL" on 2026-12-15

  @AC-48 @FR-5
  Scenario: A new pair whose first evaluated bar is an entry is withheld and marked
    Given "analysis.pipeline.alert_delivery_enabled" is true and "sma-cross" is live-enabled and covers "PLTR"
    And session 2026-12-16 is the latest session
    And delivery was turned on before session 2026-12-16 was evaluated
    And "sma-cross" on "PLTR" has no prior result row, so session 2026-12-16's fold is "replayed"
    And session 2026-12-16's own bar is an entry for "sma-cross" on "PLTR"
    When session 2026-12-16 is evaluated and the dispatcher runs
    Then the entry row is suppressed with reason "replayed"
    And "sma-cross" on "PLTR" is marked in analysis.evaluation_orphan_exit
    When a later session writes the exit for "sma-cross" on "PLTR"
    Then that exit row is suppressed with reason "orphan_exit" and the mark is deleted
