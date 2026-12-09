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
    And a replacement pair is drawn from the same stratum
    And the WARN detail shows both bars' session date and close
    And "unexplained" is 0 when no other pair differs

  @AC-2 @FR-1
  Scenario: A readiness pair on the same bar that decides differently is still a mismatch
    Given a sampled pair whose legacy and projection sides read the identical bar
    And the legacy side reports passing_conditions 1 and the projection side 0
    When the legacy readiness parity job reports the session
    Then the pair is counted in "compared" and in "mismatches"
    And "counts" is false

  @AC-3 @FR-2
  Scenario: An opportunity pair evaluated on different bars is an explained bucket
    Given an opportunity pair whose legacy row and projection row read different bars for symbol "RHP"
    When the legacy opportunity parity job reports the session
    Then the pair is counted in "not_comparable.bar" on both the legacy and the projection side
    And "add_up" is true

  @AC-4 @FR-3
  Scenario: The bar-difference cause of the cited mismatches is reproduced
    Given the stored inputs of session "2026-12-03" for symbol "BAC" on DO staging
    When legacy_readiness_port.compute and the projection read the session's bar
    Then the test names which of the two reads a bar other than session "2026-12-03"'s close
    And if that read is a defect, the fixed path reads the same bar as the other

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
  Scenario: Conviction float noise is not an unexplained mismatch
    Given an opportunity pair with identical inputs whose convictions are 0.872260572156325 and 0.8722605736685058
    And recon has shown the difference comes from float evaluation order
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
    When the new comparator is deployed
    Then that stored report is unchanged
    And the first session evaluated by the new comparator is the first that can start a new streak
