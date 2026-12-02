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
    When projection_opportunities("u1", 2026-12-16, conn=conn) runs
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
    When projection_opportunities("u1", 2026-12-16, conn=conn) runs
    Then the "AAPL" row's action is REDUCE and its provenance is "position"
    And the "TSLA" row's action is ENTER

  @AC-15 @FR-6
  Scenario: A blend row fails open when the system snapshot is truncated
    Given the SYSTEM_IDENTITY data_stage_users row for 2026-12-16 has signals_truncated true
    And blend strategy "fundamentals_macd_blend" has a row for "XOM" and no system snapshot row for "XOM"
    When projection_opportunities("u1", 2026-12-16, conn=conn) runs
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
  Scenario: A late run after finality does not compare a finality-adjusted bar
    Given the legacy parity job for session 2026-12-16 starts at 2026-12-17T09:00 America/New_York, after data_stage.finality ran
    And analysis.data_stage_finality has result "adjusted" for (2026-12-16, "AAPL")
    When the readiness aspect reaches a sampled pair on "AAPL"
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
    Then the report row for (2026-12-16, "opportunity") has counts false
    And a WARN names the session and the off-by count

  @AC-24 @FR-12
  Scenario: Snapshot outcomes are counted without identifier labels
    Given the universe job snapshots u1 fully, u2 truncated and u3 failed on held for session 2026-12-16
    When the job ends
    Then analysis.data_stage.signal_snapshot counts outcome "ok" for u1 and outcome "truncated" for u2
    And u3, left out on a held read, adds no "truncated" count
    And none of the emitted instruments carries a user, symbol or strategy label

  @AC-25 @FR-10
  Scenario: A user whose last full legacy compute predates the data stage's end is stale and stays in the ratio
    Given session 2026-12-16's data_stage_runs.closed_at is 2026-12-16T21:00Z and done_at is 2026-12-16T21:40Z
    And a cursor-less non-empty legacy compute for user "u1" committed at 2026-12-16T21:20Z, stamping opportunity_compute_state.computed_at and every fresh row at 2026-12-16T21:20Z
    And the projection has a row for ("sma-cross", "AAPL") for session 2026-12-16
    When the opportunity aspect compares session 2026-12-16
    Then u1's pairs are bucketed not_comparable "stale" and none is a mismatch
    And they count in the session's denominator but not in compared

  @AC-26 @FR-9
  Scenario: The round-robin sample reaches 100 pairs with few strata
    Given a single user "u1" and session 2026-12-16 with 140 readiness candidates in 2 strata: 120 for ("u1", "sma-cross", "crosses_above") and 20 for ("u1", "rsi-dip", "less_than")
    When the legacy parity job draws the readiness sample
    Then it samples exactly 100 pairs: all 20 "rsi-dip" pairs and 80 "sma-cross" pairs, each stratum's pairs taken in sha256 hash order
    And the same draw is produced on a second run over the same data

  @AC-27 @FR-10
  Scenario: A row carried by the rotation stays in the ratio
    Given a legacy compute for user "u1" with a live-only cursor committed at 2026-12-17T00:05Z, stamping opportunity_compute_state.computed_at 2026-12-17T00:05Z
    And that compute carried u1's row ("sma-cross", "MSFT") with its earlier computed_at 2026-12-15T00:05Z
    When the opportunity aspect compares session 2026-12-16, which closed at 2026-12-16T21:00Z with done_at 2026-12-16T21:40Z
    Then the pair is bucketed not_comparable "carried"
    And it counts in the denominator but not in compared

  @AC-28 @FR-6
  Scenario: A sell signal on an unheld symbol falls through to ENTER
    Given unheld symbol "NFLX" bound to "sma-cross" with a snapshot "sell" signal for session 2026-12-16
    When projection_opportunities("u1", 2026-12-16, conn=conn) runs
    Then the "NFLX" row's action is ENTER

  @AC-29 @FR-6
  Scenario: A muted unheld row carries a 0/0 readiness placeholder
    Given "sma-cross" denies "TSLA", "TSLA" is not held, and its 2026-12-16 result row has entry_denied "deny_list" with a full readiness trace
    When projection_opportunities("u1", 2026-12-16, conn=conn) runs
    Then the "TSLA" row is muted with provenance "denied" and readiness passing 0 of total 0

  @AC-30 @FR-10
  Scenario: A projection row paired with a legacy marker is bucketed on the projection side
    Given u1's legacy row for ("sma-cross", "AMD") is a zeroed data-unavailable sentinel
    And the projection has an evaluated row for ("sma-cross", "AMD") for session 2026-12-16
    When the opportunity aspect compares session 2026-12-16
    Then the projection row counts in paired_with_marker and the legacy row in markers/sentinels
    And both add-up sums hold

  @AC-31 @FR-6
  Scenario: The blend is covered by the system fundsignal flag, not by live_coverage
    Given live-enabled blend "fundamentals_macd_blend" and engine.fundamentals_blend_enabled is true
    And the 2026-12-16 system snapshot row marks "XOM" fundsignal true, and "XOM" is not bound, held or denied
    When projection_opportunities("u1", 2026-12-16, conn=conn) runs
    Then it returns a "fundamentals_macd_blend" row for "XOM"
    And with engine.fundamentals_blend_enabled false it returns no such row

  @AC-32 @FR-9
  Scenario: A sampled pair whose benchmark load fails is redrawn from its stratum
    Given the readiness sample's first pair in stratum ("u1", "bench-rel", "crosses_above") is "AAPL", and that stratum's next pair in hash order is "MSFT"
    And the benchmark loader fails for "AAPL"
    When the legacy parity job draws the readiness sample
    Then "MSFT" is compared instead of "AAPL"
    And the report counts 1 redraw
    And no GetBars call is made without stored_only

  @AC-33 @FR-10
  Scenario: Every full legacy compute stamps T_full on the same transaction (real PostgreSQL)
    Given a real PostgreSQL database with user "u1"'s opportunity_compute_state row computed_at 2026-12-10T00:00Z and live_only_cursor "MSFT"
    When _replace_and_stamp_compute_state writes 3 rows for "u1" with no cursor
    Then opportunity_compute_state.computed_at equals each fresh row's computed_at
    And live_only_cursor is still "MSFT" and valid_until is unchanged

  @AC-34 @FR-10
  Scenario: A user with no compute-state row is stale
    Given user "u1" has legacy opportunity rows but no opportunity_compute_state row
    When the opportunity aspect compares session 2026-12-16
    Then every u1 pair is bucketed not_comparable "stale"

  @AC-35 @FR-10
  Scenario: Healed and window rows are outside the ratio
    Given u1's T_full is 2026-12-17T00:00Z and u1's row ("sma-cross", "AMD") was healed at 2026-12-17T03:00Z
    And user "u2"'s T_full is 2026-12-17T06:00Z, after New York midnight following 2026-12-16
    When the opportunity aspect compares session 2026-12-16
    Then "AMD" is bucketed not_comparable "healed" and u2's pairs not_comparable "window"
    And none of them counts in the denominator

  @AC-36 @FR-10
  Scenario: A deferred projection row paired with a normal legacy row stays in the ratio
    Given u1's legacy row ("sma-cross", "NVDA") is a normal evaluated row with computed_at equal to T_full
    And the projection row for ("sma-cross", "NVDA") is deferred for session 2026-12-16
    When the opportunity aspect compares session 2026-12-16
    Then the pair is bucketed not_comparable "projection_unevaluated" and counts in the denominator

  @AC-37 @FR-10
  Scenario: A legacy-only row with no other explanation counts against the ratio
    Given u1's legacy row ("rsi-dip", "IBM") has computed_at equal to T_full, a live-enabled active strategy, and no projection row
    When the opportunity aspect compares session 2026-12-16
    Then it is bucketed legacy_only "membership" and counts in the denominator

  @AC-38 @FR-6
  Scenario: A denied pair inside pre-deny coverage becomes a muted row
    Given live-enabled "sma-cross" has signal_params.symbols ["AAPL", "TSLA"] and denies "TSLA", and "TSLA" is not held
    When projection_opportunities("u1", 2026-12-16, conn=conn) runs
    Then it returns a muted "TSLA" row with readiness passing 0 of total 0
    And the dispatcher's live_coverage for ("sma-cross", "TSLA") is still not_covered

  @AC-39 @FR-9
  Scenario: Readiness pairs on a changed definition or an inputs strategy are not compared
    Given "sma-cross" was edited after session 2026-12-16 was evaluated, and "fund-blend" declares fundamental_inputs
    When the readiness aspect samples session 2026-12-16
    Then "sma-cross" pairs count as not_comparable "definition" and "fund-blend" pairs as not_comparable "inputs", outside the compared count
    And neither is sampled

  @AC-40 @FR-9
  Scenario: A missing stored bar, a fundamentals failure or a per-pair timeout redraws the pair
    Given the stratum ("u1", "sma-cross", "crosses_above") holds "AAPL", "MSFT", "NVDA" and "AMD" in hash order
    And the stored_only bars read for "AAPL" has no 2026-12-16 bar, _load_fundamentals fails for "MSFT", and "NVDA" exceeds its per-pair timeout
    When the readiness aspect draws that stratum
    Then "AMD" is compared and the report counts 3 redraws
    And no GetBars call is made without stored_only

  @AC-41 @FR-9
  Scenario: Systemic loader failure truncates only the readiness aspect
    Given every bars read fails during the readiness aspect of session 2026-12-16
    When the legacy parity job runs
    Then the readiness row is written with truncated true and counts false after 100 redraws
    And the opportunity row is written by its own budget with its own counts

  @AC-42 @FR-8
  Scenario: A session outside the enqueue window is skipped with a WARN
    Given session 2026-12-16 closed and the worker was down until 2026-12-17T14:00 America/New_York
    When the ensure ticks
    Then no evaluation.legacy_parity job exists for 2026-12-16
    And WARN "legacy parity skipped: outside window: session=2026-12-16" is logged once

  @AC-43 @FR-8
  Scenario: The parity job does nothing while evaluation is switched off
    Given pipeline.evaluation_enabled is false
    When an evaluation.legacy_parity job for session 2026-12-16 runs
    Then it returns Succeeded and writes no report row

  @AC-44 @FR-8
  Scenario: A retried job writes only the missing aspect
    Given the readiness row for 2026-12-16 exists and the opportunity row does not
    When the legacy parity job for 2026-12-16 is retried
    Then only the opportunity row is written and the readiness row is unchanged

  @AC-45 @FR-3
  Scenario: Every bound symbol is in the user's universe
    Given user "u1" binds ("aapl", "sma-cross") in watchlist "W1"
    When the universe job snapshots session 2026-12-16
    Then every (symbol) in u1's data_stage_bindings rows has a data_stage_universe row for u1 and 2026-12-16

  @AC-46 @FR-8
  Scenario: No legacy parity is enqueued for sessions before the first deploy
    Given migration 034 was installed on 2026-12-18
    When the ensure ticks with done sessions 2026-12-12 through 2026-12-18 in its 7-day window
    Then no evaluation.legacy_parity job is enqueued for any session before 2026-12-18
    And no "outside window" WARN is logged for them

