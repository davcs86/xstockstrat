# Promoted from docs/roadmap/features/369-strategy-eval-projection/acceptance.feature at launch
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-369` tag.
# Durable business rules xstockstrat-analysis guarantees for strategy evaluation on the job graph:
# the run, shard and symbol jobs, the result projection, the transition outbox and dry-run dispatcher,
# closing, retention, run control, the parity report and the projection read path.

Feature: strategy-eval-projection
  As the platform operator, I want strategy evaluation to run as jobs that write a durable result
  projection and an outbox of transitions, in shadow beside the live loop with a parity report,
  so that I can switch alerts and reads to the new path with evidence.

  Background:
    Given analysis.pipeline.worker_enabled is true
    And analysis.pipeline.evaluation_enabled is true
    And analysis.projection.read_source is "legacy"

  @AC-1 @FR-1 @feature-369
  Scenario: Pass 1 creates one evaluation job per symbol of the session
    Given bar records exist for "AAPL" and "MSFT" on 2026-11-27
    And the snapshot for 2026-11-27 lists "AAPL" for users "u1" and "u2" and "MSFT" for user "u1"
    When pass 1 of the evaluation run for 2026-11-27 fans out
    Then exactly 1 evaluation.symbol job with epoch "2026-11-27#1" and run id "evaluation:2026-11-27#1" exists for "AAPL"
    And exactly 1 evaluation.symbol job with epoch "2026-11-27#1" and run id "evaluation:2026-11-27#1" exists for "MSFT"

  @AC-2 @FR-1 @FR-13 @feature-369
  Scenario: A symbol with no bar record is not evaluated
    Given the coverage record for "ZZZZ" and 2026-11-27 has bar verdict "no_vendor_data"
    And no bar record exists for "ZZZZ" and 2026-11-27
    When the evaluation run for 2026-11-27 is closed
    Then no evaluation job exists for "ZZZZ" and 2026-11-27
    And no result row exists for "ZZZZ" and 2026-11-27

  @AC-3 @FR-1 @feature-369
  Scenario: A symbol held by any snapshotted user is evaluated in the held lane
    Given user "u1" holds "AAPL" and user "u2" only watches "AAPL"
    And "MSFT" is only watched
    When pass 1 of the evaluation run for 2026-11-27 fans out
    Then the job for "AAPL" is in lane "held"
    And the job for "MSFT" is in lane "watchlist"

  @AC-4 @FR-2 @feature-369
  Scenario: Every active strategy is evaluated, live-enabled or not
    Given user "u1" has active strategies "S1" (live-enabled), "S2" (not live-enabled) and inactive strategy "S3"
    When the evaluation job for "AAPL" and 2026-11-27 succeeds
    Then result rows exist for user "u1" and strategies "S1" and "S2" on "AAPL" and 2026-11-27
    And no result row exists for "S3"

  @AC-5 @FR-2 @feature-369
  Scenario: One strategy's failure does not lose another's result
    Given user "u1" has active strategies "S1" and "S2"
    And ExecuteFormula for the formula of "S2" returns PERMISSION_DENIED
    When the evaluation job for "AAPL" and 2026-11-27 runs
    Then the result row for "S1" holds its decision
    And the result row for "S2" has failure "formula_unreadable" and no decision

  @AC-6 @FR-3 @feature-369
  Scenario: Re-running an evaluation job writes nothing new
    Given the evaluation job for "AAPL" with epoch "2026-11-27#1" committed 2 result rows for user "u1"
    When the same job runs again
    Then exactly 2 result rows exist for user "u1", "AAPL" and 2026-11-27
    And each row holds the same decision, position state and fingerprint as before the re-run

  @AC-7 @FR-3 @feature-369
  Scenario: An edited formula changes the fingerprint of the next bar's result
    Given strategy "S1" references formula "F1" and has a result row for 2026-11-25 with fingerprint "A"
    And the body of "F1" is edited on 2026-11-26
    When the evaluation job for 2026-11-27 succeeds
    Then the result row for "S1" and 2026-11-27 has a fingerprint different from "A"

  @AC-8 @FR-4 @feature-369
  Scenario: Position state survives a restart without replay
    Given the result row for "S1" on "AAPL" and 2026-11-25 records in-position with entry date 2026-11-20
    And the analysis service restarts
    When the evaluation job for "AAPL" and 2026-11-27 runs
    Then the result row for "S1" and 2026-11-27 starts in-position with entry date 2026-11-20 and has state source "chained"
    And the job called GetBars for "AAPL" 1 time

  @AC-9 @FR-4 @feature-369
  Scenario: The shadow path leaves live-loop state untouched
    When the evaluation job for "AAPL" and 2026-11-27 records an entry for user "u1" and "S1"
    Then no row in analysis.strategy_cooldowns is inserted or updated by that job

  @AC-10 @FR-5 @feature-369
  Scenario: A late job does not see later bars
    Given "S1" enters when the close is above 100
    And "AAPL" closed at 95 on 2026-11-25 and at 120 on 2026-11-27
    When the evaluation job for bar date 2026-11-25 runs on 2026-11-28
    Then the result row for "S1", "AAPL" and 2026-11-25 holds decision "neither"

  @AC-11 @FR-6 @feature-369
  Scenario: An entry transition writes one outbox row with the result
    Given "S1" on "AAPL" is out of position after 2026-11-25
    When the evaluation for 2026-11-27 decides entry
    Then 1 outbox row exists for user "u1", "S1", "AAPL", 2026-11-27 and kind "entry"

  @AC-12 @FR-6 @feature-369
  Scenario: A retried job does not duplicate the outbox row
    Given the evaluation for 2026-11-27 decided entry and its job is retried after a lost lease
    When the retry completes
    Then exactly 1 outbox row exists for user "u1", "S1", "AAPL", 2026-11-27 and kind "entry"

  @AC-13 @FR-6 @feature-369
  Scenario: A bar with no transition writes no outbox row
    Given "S1" on "AAPL" is in position after 2026-11-25
    When the evaluation for 2026-11-27 decides neither entry nor exit
    Then no outbox row exists for "S1", "AAPL" and 2026-11-27

  @AC-14 @FR-7 @feature-369
  Scenario: The dispatcher suppresses delivery
    Given 1 pending outbox row for user "u1", "S1", "AAPL", 2026-11-27 and kind "entry"
    When the dispatcher drains the outbox
    Then the row is in state "suppressed"
    And notify.EmitAlert was called 0 times and ledger.AppendEvent was called 0 times

  @AC-15 @FR-8 @FR-11 @feature-369
  Scenario: With the legacy source, reads are unchanged
    Given analysis.projection.read_source is "legacy"
    And the projection holds result rows for user "u1"
    When user "u1" calls ListOpportunities, EvaluateReadiness and GetWatchlistReadiness
    Then each response is produced by the legacy code path and reads no result row

  @AC-16 @FR-8 @feature-369
  Scenario: Opportunities never read the projection
    Given analysis.projection.read_source is "projection"
    And the projection holds result rows for user "u1"
    When user "u1" calls ListOpportunities
    Then the response is produced by the legacy code path
    And the read reads neither analysis.projection.read_source nor any result row

  @AC-17 @FR-8 @feature-369
  Scenario: With the projection source, a pair with no row gets an empty readiness without compute
    Given analysis.projection.read_source is "projection"
    And the projection holds no result row for user "u9", "S1" and "AAPL"
    When user "u9" calls EvaluateReadiness for "S1" and "AAPL" at 2026-11-28T15:00:00Z
    Then "AAPL" has an empty readiness and the response computed_at is 2026-11-28T15:00:00Z
    And no job is enqueued, no refresh is kicked and no marketdata or indicators call is made by the read

  @AC-18 @FR-9 @feature-369
  Scenario: The parity report counts agreement on state-aligned pairs
    Given for bar 2026-11-27 there are 40 aligned comparable pairs that agree on 39 transitions
    And the new path covers 25 further pairs the live path does not
    When the parity job for 2026-11-27 runs
    Then the logged report states aligned 40, match 39, mismatch 1 and new_only 25
    And the mismatch is logged with its user, strategy, symbol, bar date and both values

  @AC-19 @FR-9 @feature-369
  Scenario: Mismatch detail is bounded and the total is always reported
    Given 500 aligned transition mismatches for bar 2026-11-27
    When the parity job runs
    Then 100 transition mismatches are logged in detail
    And the report states 500 mismatching

  @AC-20 @FR-10 @feature-369
  Scenario: The drain time of a run is exported
    Given the first bar record of 2026-11-27 was written at 21:10:00 UTC
    And the last evaluation.symbol job of the run finished at 21:22:30 UTC
    When the evaluation run is marked done
    Then telemetry records a drain time of 750 seconds for that run 1 time

  @AC-21 @FR-11 @feature-369
  Scenario: The kill switch stops the shadow path
    Given analysis.pipeline.evaluation_enabled is false
    When the data-stage run for 2026-11-27 is done
    Then no evaluation run, evaluation job, result row, outbox row or parity row is created for 2026-11-27

  @AC-22 @FR-11 @feature-369
  Scenario: The new path sends nothing while in shadow
    Given the run of 2026-11-27 produced 12 transitions on the new path
    When the run and the dispatcher have finished
    Then the new path caused 0 notify alerts and 0 ledger events

  @AC-23 @FR-12 @feature-369
  Scenario: Retention keeps the window, the latest row and every transition
    Given "S1" on "AAPL" has result rows for 30 sessions ending 2026-11-27
    And 25 of them are dated before 2026-11-20, of which 2 are transitions
    When retention for 2026-11-27 runs
    Then the 5 rows dated 2026-11-20 or later and the 2 transition rows remain
    And 23 rows are deleted

  @AC-24 @FR-8 @feature-369
  Scenario: With the projection source, readiness for one strategy is a pure read
    Given analysis.projection.read_source is "projection"
    And the result row for user "u1", "S1", "AAPL" and 2026-11-27 holds a readiness trace with 2 of 3 conditions met
    When user "u1" calls EvaluateReadiness for "S1" and "AAPL"
    Then the response reports 2 of 3 conditions met
    And no job is enqueued, no refresh is kicked and no bars are fetched by the read

  @AC-25 @FR-8 @feature-369
  Scenario: With the projection source, watchlist readiness is a pure read
    Given analysis.projection.read_source is "projection"
    And the snapshot for 2026-11-27 lists "AAPL" and "MSFT" for user "u1" and the evaluation run for 2026-11-27 is not done
    And a result row exists for user "u1", "S1" and "AAPL" and none for "MSFT", which has no complete marker
    When user "u1" calls GetWatchlistReadiness for a watchlist containing "AAPL" and "MSFT"
    Then the row for "AAPL" has state "RESOLVED" and carries the stored readiness
    And the row for "MSFT" has state "PENDING"
    And no job is enqueued, no refresh is kicked and no marketdata or indicators call is made by the read

  @AC-26 @FR-10 @feature-369
  Scenario: Burst measurements are exported per lane
    Given 40 ready jobs in lane "held" and 900 in lane "watchlist"
    And the oldest ready job in lane "watchlist" has been ready for 120 seconds
    And 15 attempts finished in the last second and the job table has 200 dead and 1000 live tuples
    When telemetry is collected
    Then it reports ready depth 40 for "held" and 900 for "watchlist"
    And it reports an oldest-ready age of 120 seconds for lane "watchlist"
    And it reports 15 attempts per second and a dead-tuple ratio (dead tuples divided by live tuples) of 0.2

  @AC-27 @FR-2 @FR-5 @feature-369
  Scenario: Bars are fetched once per symbol job, from stored data only
    Given user "u1" has 3 active strategies and user "u2" has 2 active strategies on "AAPL"
    When the evaluation job for "AAPL" and 2026-11-27 succeeds
    Then the job called GetBars for "AAPL" 1 time with stored_only true

  @AC-28 @FR-4 @feature-369
  Scenario: A cooldown anchor read from the projection blocks re-entry
    Given "S1" has a re-entry cooldown of 31 days
    And the projection records an exit for "S1" on "AAPL" on 2026-11-20
    When the evaluation for 2026-11-27 finds the entry condition true
    Then the result row holds decision "neither"
    And no outbox row exists for "S1", "AAPL" and 2026-11-27

  @AC-29 @FR-9 @feature-369
  Scenario: The parity report compares readiness and has no opportunity section
    Given 10 comparable readiness pairs for 2026-11-27 that agree on 9
    When the parity job for 2026-11-27 runs
    Then the logged report states 10 readiness pairs compared and 1 mismatching
    And the report has no opportunity section

  @AC-30 @FR-6 @feature-369
  Scenario: A write block that fails leaves no partial write
    Given "S1" on "AAPL" is out of position after 2026-11-25
    And the evaluation for 2026-11-27 decides entry for user "u1"
    When the write block of user "u1" fails before it commits
    Then neither a result row nor an outbox row exists for user "u1", "S1", "AAPL" and 2026-11-27

  @AC-31 @FR-13 @feature-369
  Scenario: A later pass covers only incomplete symbols
    Given after pass 1 of the run for 2026-11-27 "AAPL" has a complete marker and "MSFT" does not
    When pass 2 fans out
    Then 1 evaluation.symbol job with epoch "2026-11-27#2" exists for "MSFT"
    And no evaluation.symbol job with epoch "2026-11-27#2" exists for "AAPL"

  @AC-32 @FR-2 @FR-13 @feature-369
  Scenario: An outage that lasts through the last pass ends as a deferred row
    Given indicators returns UNAVAILABLE for the formula of "S1" on passes 1, 2 and 3 of the run for 2026-11-27
    When the pass-3 job for "AAPL" finishes
    Then the result row for "S1", "AAPL" and 2026-11-27 has failure "deferred" and defer reason "rpc"

  @AC-33 @FR-13 @feature-369
  Scenario: A bars outage defers the whole symbol
    Given GetBars for "AAPL" returns UNAVAILABLE on pass 1 of the run for 2026-11-27
    When the pass-1 job for "AAPL" finishes its attempts
    Then no result row exists for "AAPL" and 2026-11-27
    And no complete marker exists for "AAPL" and 2026-11-27

  @AC-34 @FR-5 @feature-369
  Scenario Outline: A benchmark outage defers only the strategies that use it
    Given "S1" uses benchmark "SPY" and "S2" uses no benchmark
    And the stored-bars read for "SPY" <benchmark result>
    When the evaluation job for "AAPL" and 2026-11-27 runs on pass 1
    Then "S2" has a result row with a decision
    And "S1" <S1 outcome>

    Examples:
      | benchmark result                           | S1 outcome                                         |
      | returns UNAVAILABLE                        | has no result row and is counted as deferred       |
      | returns bars whose last bar is 2026-11-20  | has no result row and is counted as deferred       |
      | returns no bars                            | has a result row whose benchmark component holds   |

  @AC-35 @FR-5 @feature-369
  Scenario Outline: A point-in-time filings outage defers, absence holds
    Given "S1" has a fundamentals condition and "S2" has none
    And analysis.backtest.fundamentals.enabled is true
    And the point-in-time filings read for "AAPL" returns <code>
    When the evaluation job for "AAPL" and 2026-11-27 runs on pass 1
    Then "S2" has a result row with a decision
    And "S1" <S1 outcome>

    Examples:
      | code        | S1 outcome                                              |
      | UNAVAILABLE | has no result row and is counted as deferred            |
      | NOT_FOUND   | has a result row whose fundamentals condition holds     |

  @AC-36 @FR-2 @feature-369
  Scenario: A missing formula skips the component and marks the trace
    Given "S1" of user "u1" references formula "F1" and GetFormula for "F1" returns NOT_FOUND
    When the evaluation job for "AAPL" and 2026-11-27 succeeds
    Then the result row for "S1" holds a decision and no failure
    And its entry readiness trace carries the unreadable-formula marker for the component of "F1"

  @AC-37 @FR-13 @feature-369
  Scenario: A job that starts after the pass budget makes no call
    Given pass 3 of the run for 2026-11-27 was created 61 minutes ago
    And "S1" and "S2" of user "u1" have no result row for "AAPL" and 2026-11-27
    When the pass-3 job for "AAPL" starts
    Then it makes 0 marketdata and 0 indicators calls
    And result rows for "S1" and "S2" have failure "deferred" and defer reason "budget"
    And the marker for "AAPL" and 2026-11-27 is complete

  @AC-38 @FR-13 @feature-369
  Scenario: A symbol job that runs after the run is done writes nothing
    Given the evaluation run for 2026-11-27 is done
    When a requeued evaluation.symbol job for "AAPL" and 2026-11-27 runs
    Then it writes 0 result rows and 0 outbox rows

  @AC-39 @FR-13 @FR-2 @feature-369
  Scenario: The closing job records strategies that were never evaluated
    Given the evaluation run for 2026-11-27 is done
    And user "u1", active strategy "S1" and "AAPL" have no result row for 2026-11-27
    When the evaluation.close job for 2026-11-27 runs
    Then 1 result row exists for user "u1", "S1", "AAPL" and 2026-11-27 with failure "deferred" and defer reason "unrun"
    And its fingerprint is the fingerprint of the current definition of "S1"

  @AC-40 @FR-13 @feature-369
  Scenario: A second closing run writes nothing
    Given the evaluation run for 2026-11-27 has closed_at set
    When the evaluation.close job for 2026-11-27 runs again
    Then it writes 0 result rows

  @AC-41 @FR-9 @FR-13 @feature-369
  Scenario: Parity runs only after closing
    Given the evaluation run for 2026-11-27 is done and closed_at is not set
    When the ensure ticks
    Then no evaluation.parity job exists for 2026-11-27

  @AC-42 @FR-13 @feature-369
  Scenario: A session that left the window is logged, not evaluated
    Given the time is 2026-11-27T12:00:00Z
    And the data-stage run for 2026-11-19 was done at 2026-11-19T22:00:00Z and has no evaluation run
    When the ensure ticks
    Then no evaluation run is created for 2026-11-19
    And a WARN "evaluation skipped: data stage run outside the window" names 2026-11-19

  @AC-43 @FR-11 @FR-13 @feature-369
  Scenario: Symbols skipped while the switch was off are evaluated by the next pass
    Given analysis.pipeline.evaluation_enabled was false while pass 1 of the run for 2026-11-27 ran
    And "AAPL" therefore has no complete marker
    When analysis.pipeline.evaluation_enabled is true and pass 2 runs
    Then result rows exist for "AAPL" and 2026-11-27

  @AC-46 @FR-2 @feature-369
  Scenario: Built-in indicators are shared across users, formula results are not
    Given "S1" of user "u1" and "S5" of user "u2" both use SMA(20) on "AAPL"
    And "S1" and "S2" of user "u1" execute formula "F1" with identical requests and "S5" of user "u2" executes its own formula "F2"
    When the evaluation job for "AAPL" and 2026-11-27 succeeds
    Then ComputeIndicator for SMA(20) was called 1 time
    And ExecuteFormula was called 1 time under user "u1" and 1 time under user "u2"

  @AC-47 @FR-2 @feature-369
  Scenario: A defect inside one strategy fails only that strategy
    Given evaluating "S2" of user "u1" raises KeyError
    When the evaluation job for "AAPL" and 2026-11-27 runs
    Then the result row for "S2" has failure "evaluation_failed" and an ERROR is logged
    And the strategies counter with outcome "defect" is incremented by 1
    And result rows with a decision exist for "S1" of user "u1" and for the strategies of user "u2"
    And the job succeeds

  @AC-48 @FR-2 @feature-369
  Scenario: A non-transient indicator error fails the strategy instead of deferring it
    Given ComputeIndicator returns INVALID_ARGUMENT for a component of "S3"
    When the evaluation job for "AAPL" and 2026-11-27 runs on pass 1
    Then the result row for "S3" has failure "evaluation_failed"

  @AC-49 @FR-5 @feature-369
  Scenario: An unconfigured classification store falls back to the default sector bucket
    Given "S1" has sector overrides and GetSectorAsOf returns FAILED_PRECONDITION
    When the evaluation job for "AAPL" and 2026-11-27 succeeds
    Then the result row for "S1" holds a decision made with the default sector bucket
    And the sector_unconfigured counter is incremented by 1

  @AC-50 @FR-3 @FR-6 @feature-369
  Scenario: A retry keeps committed users and writes the rest
    Given the job for "AAPL" and 2026-11-27 committed the rows of user "u1" and failed before user "u2"
    When the job is retried
    Then the rows of user "u1" hold the same decision, position state and fingerprint as before the retry
    And result rows exist for the strategies of user "u2"

  @AC-51 @FR-8 @feature-369
  Scenario: An edited strategy is served its last evaluated row
    Given analysis.projection.read_source is "projection"
    And "S1" has a result row for "AAPL" and 2026-11-27 computed at 2026-11-27T22:00:00Z and was edited afterwards
    When user "u1" calls GetWatchlistReadiness for a watchlist containing "AAPL"
    Then the row for "AAPL" has state "RESOLVED" and computed_at 2026-11-27T22:00:00Z

  @AC-52 @FR-8 @feature-369
  Scenario: The newest bar wins over the current definition
    Given analysis.projection.read_source is "projection"
    And "S1" has a current-definition row for "AAPL" and 2026-11-25 and an old-definition row for "AAPL" and 2026-11-27
    When user "u1" calls EvaluateReadiness for "S1" and "AAPL"
    Then the response carries the readiness of the 2026-11-27 row

  @AC-53 @FR-8 @feature-369
  Scenario Outline: A pair that can no longer get a row is unknown, not pending
    Given analysis.projection.read_source is "projection"
    And user "u1", "S1" and "MSFT" have no result row
    And <condition>
    When user "u1" calls GetWatchlistReadiness for a watchlist containing "MSFT"
    Then the row for "MSFT" has state "UNKNOWN"

    Examples:
      | condition                                                    |
      | the marker for "MSFT" and the newest session is complete     |
      | the evaluation run for the newest session is done            |

  @AC-54 @FR-8 @feature-369
  Scenario: A deferred row is served as unknown
    Given analysis.projection.read_source is "projection"
    And the newest row for user "u1", "S1" and "AAPL" has failure "deferred"
    When user "u1" calls GetWatchlistReadiness for a watchlist containing "AAPL"
    Then the row for "AAPL" has state "UNKNOWN"

  @AC-55 @FR-9 @feature-369
  Scenario: A pair that already differed before the bar is not a mismatch
    Given the live loop was in position on user "u1", "S1" and "AAPL" before 2026-11-27 and the projection was not
    When the parity job for 2026-11-27 runs
    Then the pair is counted as "carried" or "reconverged"
    And the mismatch count does not include it

  @AC-56 @FR-9 @feature-369
  Scenario: A live stamp from a later session is not comparable
    Given the live loop's cooldown row for user "u1", "S1" and "AAPL" has an entry stamp of 2026-11-30T05:00:00Z
    When the parity job for 2026-11-27 runs
    Then the pair is counted as not comparable with reason "stamp"

  @AC-57 @FR-9 @feature-369
  Scenario Outline: A legacy readiness row on different bars is not comparable
    Given the legacy readiness row for user "u1", "S1" and "AAPL" <difference>
    When the parity job for 2026-11-27 runs
    Then the readiness pair is counted as not comparable with reason "window"

    Examples:
      | difference                                                        |
      | was computed before the bar record of "AAPL" and 2026-11-27       |
      | has a bar_epoch different from the result row's                   |

  @AC-58 @FR-9 @feature-369
  Scenario: A parity report is written once per session
    Given an evaluation_parity row exists for 2026-11-27
    When the evaluation.parity job for 2026-11-27 runs again
    Then it logs no report and writes 0 rows

  @AC-59 @FR-13 @feature-369
  Scenario: Evaluation yields to a running data stage
    Given the data-stage run for 2026-11-30 was started 1 hour ago and is not done
    And the evaluation run for 2026-11-27 is on pass 1 with symbols pending
    When the ensure ticks
    Then no evaluation run is created and the run for 2026-11-27 stays on pass 1

  @AC-60 @FR-3 @feature-369
  Scenario: An edit between passes does not create a second row for the bar
    Given "S1" has a result row for "AAPL" and 2026-11-27 written by pass 1
    And "S1" is edited before pass 2
    When the pass-2 job for "AAPL" runs
    Then exactly 1 result row exists for "S1", "AAPL" and 2026-11-27

  @AC-61 @FR-6 @feature-369
  Scenario: A bar has at most one transition in the outbox
    Given an outbox row exists for user "u1", "S1", "AAPL", 2026-11-27 and kind "exit"
    When a writer commits an entry result for user "u1", "S1", "AAPL" and 2026-11-27
    Then no outbox row exists for user "u1", "S1", "AAPL", 2026-11-27 and kind "entry"

  @AC-62 @FR-1 @feature-369
  Scenario: A system-scope symbol is evaluated for every snapshotted owner
    Given "QQQ" is listed only by "system" in the snapshot for 2026-11-27
    And users "u1" and "u2" are snapshotted and each has 1 active strategy
    When the evaluation job for "QQQ" and 2026-11-27 succeeds
    Then result rows exist for "QQQ" and 2026-11-27 for the strategy of "u1" and the strategy of "u2"

  @AC-63 @FR-1 @feature-369
  Scenario: A user who was not snapshotted is not evaluated
    Given user "u3" has snapshotted false for 2026-11-27 and has 1 active strategy
    When the evaluation run for 2026-11-27 is closed
    Then no result row exists for user "u3" and 2026-11-27

  @AC-64 @FR-10 @feature-369
  Scenario: Formula call durations are exported
    Given the evaluation job for "AAPL" makes 3 ExecuteFormula calls that take 0.4, 0.5 and 0.6 seconds
    When the job succeeds
    Then the formula-call duration histogram records 3 points

  @AC-65 @FR-12 @feature-369
  Scenario: Retention keeps the latest successful bar
    Given "S1" on "AAPL" has a successful result row for 2026-11-02
    And rows with failure "deferred" for every session from 2026-11-03 to 2026-11-27
    When retention for 2026-11-27 runs
    Then the result row for 2026-11-02 remains

  @AC-66 @FR-9 @feature-369
  Scenario: A legacy readiness row computed after the next New York midnight is not comparable
    Given the legacy readiness row for user "u1", "S1" and "AAPL" was computed at 2026-11-28T06:00:00Z
    And its bar_epoch equals the bar_epoch of the result row for 2026-11-27
    When the parity job for 2026-11-27 runs
    Then the readiness pair is counted as not comparable with reason "window"

  @AC-67 @FR-13 @feature-369
  Scenario: A closing round that could not finish is retried
    Given the round-1 evaluation.close job for 2026-11-27 finished while analysis.pipeline.evaluation_enabled was false
    And closed_at is not set for 2026-11-27
    When analysis.pipeline.evaluation_enabled is true and the ensure ticks
    Then the run row for 2026-11-27 has close_round 2
    And 1 job with run id "evaluation_close:2026-11-27#2" exists

  @AC-68 @FR-9 @feature-369
  Scenario: A strategy whose inputs differ by design is not compared
    Given the result row for "S4", "AAPL" and 2026-11-27 has inputs_differ true
    When the parity job for 2026-11-27 runs
    Then the pair is counted as not comparable with reason "inputs"

  @AC-69 @FR-8 @feature-369
  Scenario: A pair with no row and no recent snapshot is unknown
    Given analysis.projection.read_source is "projection"
    And the newest snapshotted session of user "u1" is 8 days old
    And user "u1", "S1" and "AAPL" have no result row
    When user "u1" calls GetWatchlistReadiness for a watchlist containing "AAPL"
    Then the row for "AAPL" has state "UNKNOWN"

  @AC-70 @FR-13 @feature-369
  Scenario: A closed run with no parity report gets its parity job
    Given the evaluation run for 2026-11-27 has closed_at set and no evaluation_parity row exists for 2026-11-27
    When the ensure ticks
    Then 1 evaluation.parity job exists for 2026-11-27

  @AC-71 @FR-13 @feature-369
  Scenario: A run that cannot be closed does not block a newer session
    Given the evaluation run for 2026-11-25 is done, its 3 closing rounds are finished and closed_at is not set
    And the data-stage run for 2026-11-27 is done and has no evaluation run
    When the ensure ticks
    Then an evaluation run exists for 2026-11-27
