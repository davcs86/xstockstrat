Feature: eval-parity-comparator-alignment
  As the platform operator running the 381 cutover gate, I want a parity mismatch to be reported
  only when the two paths decide differently on the same inputs, so that the gate streak measures
  cutover readiness rather than input timing and float noise.

  @AC-1 @FR-1 @FR-6
  Scenario: A readiness pair evaluated on different bars is bucketed and redrawn
    Given session "2026-12-03" and sampled pair (user "80880990-2b79-4d85-8761-d8d9102c2efb", strategy "dip_buyer_vol_stop", symbol "BAC", rule "entry")
    And the projection row was evaluated on a bar with close 47.49
    And the legacy recompute reads a bar with close 47.17
    When the legacy readiness parity job reports the session
    Then the pair is counted in "not_comparable.bar", not in "compared"
    And a replacement pair is drawn from the same stratum, so "compared" still reaches 100 when the stratum has 100 or more pairs
    And the report's "buckets" holds "not_comparable.bar": 1
    And the WARN detail shows both bars' session date and close (47.49 and 47.17)
    And "unexplained" is 0 when no other pair differs

  @AC-2 @FR-1
  Scenario: A readiness pair on the same bar that decides differently is still a mismatch
    Given session "2026-12-03" and sampled pair (strategy "squeeze_breakout_trend", symbol "LRCX", rule "entry")
    And both sides read the same session bar with close 196.40
    And the legacy side reports passing_conditions 1 and the projection side reports passing_conditions 0
    When the legacy readiness parity job reports the session
    Then the pair is counted in "compared" and in "mismatches"
    And "counts" is false

  @AC-3 @FR-2
  Scenario: An opportunity pair evaluated on different bars is an explained bucket (applies only if OQ-1 finds input drift)
    Given session "2026-12-03" and an opportunity pair for symbol "RHP", strategy "fundamentals_macd_blend"
    And the projection row was evaluated on a bar with close 101.20 and the legacy row on a bar with close 100.85
    When the legacy opportunity parity job reports the session
    Then the pair is counted in "not_comparable.bar" on both the legacy and the projection side
    And legacy_rows equals the sum of the legacy buckets and projection_rows equals the sum of the projection buckets ("add_up" true)

  @AC-4 @FR-3
  Scenario: Both readiness paths read session S's own bar
    Given a real_pg fixture with daily bars for "BAC" where session "2026-12-02" closes 47.17 and session "2026-12-03" closes 47.49
    And the data-stage run for session "2026-12-03" is done
    When legacy_readiness_port.compute evaluates "dip_buyer_vol_stop" for "BAC" for session "2026-12-03"
    Then the returned condition for ref "px" has lhs_value 47.49
    And the projection row for the same pair has lhs_value 47.49

  @AC-5 @FR-4
  Scenario: Thresholds equal within the relative tolerance are equal
    Given a projection condition with threshold 216.67614999999998
    And a legacy condition with threshold 216.67615 and otherwise identical fields
    When readiness_equal compares them
    Then the result is true

  @AC-6 @FR-4
  Scenario: Thresholds beyond the tolerance still differ
    Given a projection condition with threshold 216.676
    And a legacy condition with threshold 216.677 and otherwise identical fields
    When readiness_equal compares them
    Then the result is false

  @AC-7 @FR-5
  Scenario: Conviction float noise within PARITY_TOLERANCE is not an unexplained mismatch
    Given PARITY_TOLERANCE is relative 1e-8
    And an opportunity pair with identical inputs whose convictions are 0.872260572156325 and 0.8722605736685058
    When the legacy opportunity parity job compares them
    Then the pair is "compared" and not a mismatch

  @AC-8 @FR-5
  Scenario: A conviction difference above the tolerance is still a mismatch
    Given an opportunity pair with identical inputs whose convictions are 0.8722 and 0.8730
    When the legacy opportunity parity job compares them
    Then the pair is a mismatch and "counts" is false

  @AC-9 @FR-7
  Scenario: Existing reports are not rewritten
    Given a stored report for session "2026-12-03" aspect "readiness" with counts false
    When the legacy readiness parity job runs for session "2026-12-04" with the new comparator
    Then the stored row for session "2026-12-03" aspect "readiness" is byte-identical to before
    And only the "2026-12-04" row carries the new bucket names

  @AC-10 @FR-8
  Scenario: The 381 amendment is written and mirrored
    Given 387's design adds the bucket "not_comparable.bar" and sets PARITY_TOLERANCE
    When 387's design is approved
    Then 387's design.md appendix holds the amendment text for 381 design § 2.2 and § 2.3 naming "not_comparable.bar" and PARITY_TOLERANCE
    And the same amendment text is present in docs/roadmap/features/381-pipeline-cutover/design.md on branch "feature/pipeline-cutover"
