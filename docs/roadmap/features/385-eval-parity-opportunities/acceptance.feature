Feature: eval-parity-opportunities
  As the platform operator, I want each closed session's signals and watchlist bindings snapshotted,
  a projection opportunity builder over 369's evaluation rows, and a next-morning legacy parity
  report, so that 381 can cut over on measured parity instead of assumption.

  @AC-1 @FR-1
  Scenario: The universe job stores the max-conviction signal per user and symbol
    Given user "u1" has active own-scope signals on "AAPL" with convictions 0.4 (headline "A") then 0.7 (headline "B") then 0.7 (headline "C"), in drain order
    And one of u1's "AAPL" signals has source "fundamentals"
    When the universe job snapshots session 2026-12-16
    Then analysis.data_stage_signals has one row (2026-12-16, "u1", "AAPL") with best_conviction 0.7, best_headline "B" and fundsignal true

  @AC-2 @FR-1
  Scenario: System signals are stored once under the system identity
    Given the system drain returns an active signal on "MSFT" with conviction 0.9 and source "fundamentals"
    When the universe job snapshots session 2026-12-16 for users "u1" and "u2"
    Then analysis.data_stage_signals has exactly one row for "MSFT" with user_id SYSTEM_IDENTITY, and fundsignal true

  @AC-3 @FR-2
  Scenario: A signals page cap keeps the partial set and marks the user truncated
    Given user "u1"'s own-scope signal drain hits the page cap after 2 pages on attempt 1
    When the universe job snapshots session 2026-12-16
    Then u1's data_stage_users row has snapshotted true and signals_truncated true
    And analysis.data_stage_signals holds the symbols from those 2 pages
    And analysis.data_stage.signal_snapshot counts outcome "truncated"

  @AC-4 @FR-2
  Scenario: A signals RPC error is retried early and soft-truncates only on the last attempt
    Given user "u1"'s own-scope signal drain fails with UNAVAILABLE on every attempt and pipeline.max_attempts is 5
    When the universe job runs attempts 1 to 5 for session 2026-12-16
    Then attempts 1 to 4 write no data_stage_users row and are retried
    And attempt 5 writes u1's row with snapshotted true and signals_truncated true

  @AC-5 @FR-2
  Scenario: A held-positions read failure still leaves the user out
    Given user "u1"'s held-positions read fails on the last attempt
    When the universe job snapshots session 2026-12-16
    Then u1's data_stage_users row has snapshotted false and failed_source "held"

  @AC-6 @FR-3
  Scenario: Bindings are normalized and deduplicated across watchlists
    Given user "u1" has watchlist "W1" binding ("aapl", "sma-cross") and watchlist "W2" binding ("AAPL", "sma-cross") and ("TSLA", "")
    When the universe job snapshots session 2026-12-16
    Then analysis.data_stage_bindings has exactly the rows ("AAPL", "sma-cross") and ("TSLA", "") for u1
    And "AAPL" and "TSLA" are in u1's data_stage_universe rows for 2026-12-16

  @AC-7 @FR-3
  Scenario: A watchlist with no bindings stores its symbols as unbound
    Given user "u1" has watchlist "W3" with symbols "NVDA" and "AMD" and no bindings
    When the universe job snapshots session 2026-12-16
    Then analysis.data_stage_bindings has rows ("NVDA", "") and ("AMD", "") for u1

  @AC-8 @FR-4
  Scenario: A crash before the users commit leaves the session unsnapshotted
    Given the universe job for session 2026-12-16 has inserted u1's data_stage_signals and data_stage_bindings rows
    When the job is killed before the data_stage_users insert commits
    Then no data_stage_users row exists for u1 and session 2026-12-16
    And the retried job deletes and re-inserts u1's signals and bindings before writing the data_stage_users row

  @AC-9 @FR-4
  Scenario: Snapshot tables are pruned with the other session tables
    Given data_stage_signals and data_stage_bindings rows for a session older than the data stage's retention
    When the retention job runs
    Then those rows are deleted together with that session's data_stage_universe rows

  @AC-10 @FR-5
  Scenario: A system drain that finished before the budget expired is kept
    Given the system drain for session 2026-12-16 completes with 0 signals
    And the universe job's budget then expires before every user is snapshotted
    When the job ends
    Then the SYSTEM_IDENTITY data_stage_users row has snapshotted true
    And users not reached are marked failed_source "budget"

  @AC-11 @FR-5
  Scenario: An unfinished system drain fails open on budget timeout
    Given the universe job's budget expires while the system drain for session 2026-12-16 is still paging
    When the job ends
    Then the SYSTEM_IDENTITY data_stage_users row has snapshotted false and failed_source "budget"

  @AC-12 @FR-6
  Scenario: The builder keeps bound or covered pairs and makes no remote calls
    Given session 2026-12-16 is done and snapshotted for user "u1"
    And u1 has evaluated rows for ("sma-cross", "AAPL") bound in data_stage_bindings, and ("sma-cross", "IBM") neither bound, held nor signalled
    When _projection_opportunities("u1", 2026-12-16) runs
    Then it returns a row for ("sma-cross", "AAPL") with session_date 2026-12-16 and no row for "IBM"
    And no ingest or portfolio RPC is made

  @AC-13 @FR-11
  Scenario: The legacy parity reports evaluate 381's merge gate
    Given 10 consecutive closed sessions on homelab staging and, separately, on DO staging after this feature was deployed, with no analysis deploy during them
    And each session's readiness report has at least 50 compared pairs and 0 unexplained mismatches
    And each session's opportunity report has compared / denominator of at least 0.8, at least 50 compared rows and 0 unexplained mismatches, and buckets that add up
    And across the 10 sessions every live-enabled strategy and every leaf fn kind it uses has at least 1 compared pair or a written explanation
    When the operator reads analysis.evaluation_legacy_parity for those sessions
    Then 381's merge gate is met for each host whose 10 sessions all meet these conditions

  @AC-14 @FR-6
  Scenario: The builder follows 381's action rule
    Given held symbol "AAPL" whose "sma-cross" row fires exit in session 2026-12-16
    And unheld symbol "TSLA" with a snapshot "buy" signal and a "sma-cross" row
    When _projection_opportunities("u1", 2026-12-16) runs
    Then the "AAPL" row's action is REDUCE and its provenance is "position"
    And the "TSLA" row's action is ENTER

  @AC-15 @FR-6
  Scenario: A blend row fails open when the system snapshot is truncated
    Given the SYSTEM_IDENTITY data_stage_users row for 2026-12-16 has signals_truncated true
    And blend strategy "fundamentals_macd_blend" has a row for "XOM" and no system snapshot row for "XOM"
    When _projection_opportunities("u1", 2026-12-16) runs
    Then the "XOM" row is kept with the internal blend_unverified flag set
    And analysis.opportunity.blend_unverified counts 1

  @AC-16 @FR-7
  Scenario: Opportunity carries its session date
    Given the analysis proto in packages/proto/analysis/v1/analysis.proto
    When buf breaking runs against main-dev
    Then it passes with Opportunity field 26 session_date added
    And a builder row for session 2026-12-15 carries session_date 2026-12-15

  @AC-17 @FR-8
  Scenario: One legacy parity job runs the morning after each closed session
    Given session 2026-12-16 closed and its evaluation run is done on homelab staging
    When the clock reaches 2026-12-17T07:00 America/New_York and the ensure ticks twice
    Then exactly one evaluation.legacy_parity job exists for session 2026-12-16
    And it writes report rows with session_date 2026-12-16 for aspects "readiness" and "opportunity"

  @AC-18 @FR-9
  Scenario: The readiness sample is deterministic and stratified
    Given session 2026-12-16 has 400 projection pairs across 5 strategies and 3 leaf fn kinds
    When the legacy parity job samples twice on the same data
    Then both samples are identical
    And each (strategy, leaf fn kind) stratum present in the data has at least 1 sampled pair

  @AC-19 @FR-9
  Scenario: A finality-adjusted bar is not compared
    Given "AAPL"'s symbol_bar for 2026-12-16 was adjusted by data_stage.finality after evaluation
    When the readiness aspect compares a sampled pair on "AAPL"
    Then the pair is bucketed not_comparable "finality" and is not a mismatch

  @AC-20 @FR-9
  Scenario: A readiness mismatch is reported
    Given a sampled pair whose legacy conviction is 0.61 and projection conviction is 0.62
    When the readiness aspect compares it
    Then the report counts 1 unexplained mismatch for that session

  @AC-21 @FR-10
  Scenario: Unattributed and non-live-binding rows sit outside the ratio
    Given session 2026-12-16 legacy rows: 60 attributed comparable rows, 5 rows with strategy_id "", and 2 rows bound to active non-live strategy "rsi-dip"
    When the opportunity aspect compares them with the projection
    Then the report has denominator 60, unattributed 5 and changed binding_not_live 2

  @AC-22 @FR-10
  Scenario: An action-only difference counts as compared
    Given a pair equal on conviction, passing, total and muted but legacy action ADD and projection action ENTER
    When the opportunity aspect compares it
    Then it counts in compared and in changed action, and not as a mismatch

  @AC-23 @FR-10
  Scenario: Buckets that do not add up fail the report
    Given the opportunity aspect's legacy bucket sum is 1 less than the session's legacy row count
    When the report is written
    Then the report row for (2026-12-16, "opportunity") is marked failed
    And a WARN names the session and the off-by count

  @AC-24 @FR-12
  Scenario: Snapshot outcomes are counted without identifier labels
    Given the universe job snapshots u1 fully, u2 truncated and u3 failed on held for session 2026-12-16
    When the job ends
    Then analysis.data_stage.signal_snapshot counts outcome "ok" for u1 and outcome "truncated" for u2
    And u3, left out on a held read, adds no "truncated" count
    And none of the emitted instruments carries a user, symbol or strategy label

  @AC-25 @FR-10
  Scenario: A legacy row computed before the session's data stage finished is stale and stays in the ratio
    Given session 2026-12-16's data_stage_runs.done_at is 2026-12-16T21:05Z
    And user "u1"'s legacy opportunity row for ("sma-cross", "AAPL") has computed_at 2026-12-16T00:00Z
    And the projection has a row for ("sma-cross", "AAPL") for session 2026-12-16
    When the opportunity aspect compares session 2026-12-16
    Then the pair is bucketed not_comparable "stale" and is not a mismatch
    And it counts in the session's denominator but not in compared

  @AC-26 @FR-9
  Scenario: The round-robin sample reaches 100 pairs with few strata
    Given session 2026-12-16 has 140 readiness candidates in 2 strata: 120 for ("sma-cross", "crosses_above") and 20 for ("rsi-dip", "less_than")
    When the legacy parity job draws the readiness sample
    Then it samples exactly 100 pairs: all 20 "rsi-dip" pairs and 80 "sma-cross" pairs, each stratum's pairs taken in sha256 hash order
    And the same draw is produced on a second run over the same data
