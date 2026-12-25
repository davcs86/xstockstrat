# Promoted from docs/roadmap/features/387-eval-parity-comparator-alignment/acceptance.feature
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-387` tag.
# Durable business rules xstockstrat-analysis already guarantees — a rule enters only by promotion
# from a reviewed feature acceptance.feature, never by hand-authoring.
# Not promoted: @AC-10 (a one-time check that 381's design.md mirrors the amendment; no runtime rule).
#
# Backed by: @AC-1 @AC-2 @AC-9 @AC-12..@AC-16 tests/test_evaluation_legacy_readiness.py (real_pg);
# @AC-4 tests/test_evaluation_symbol_job.py (real_pg); @AC-5 @AC-6 tests/test_evaluation_parity.py;
# @AC-7 @AC-8 tests/test_evaluation_legacy_opportunity.py; @AC-11 tests/test_evaluation_inputs.py,
# tests/test_legacy_readiness_port.py.

Feature: xstockstrat-analysis — evaluation parity compares like with like
  As the platform operator running the 381 cutover gate, I want a parity mismatch to be reported
  only when the two paths decide differently on the same inputs, so that the gate streak measures
  cutover readiness rather than input timing and float noise.

  @AC-1 @FR-1 @FR-6 @feature-387
  Scenario: A mismatching readiness pair on different inputs is bucketed bar and redrawn
    Given session "2026-12-03" whose only candidate pairs are BAC and CRI for user "80880990-2b79-4d85-8761-d8d9102c2efb", strategy "dip_buyer_vol_stop", rule "entry"
    And the stratum ("80880990-2b79-4d85-8761-d8d9102c2efb", "dip_buyer_vol_stop", "<") holds exactly BAC and CRI
    And BAC's stored input identity has series "P" with last_epoch 1796274000 and last_close 47.49 and its "px" lhs_value is 47.49
    And the legacy recompute for BAC reads series "P" with last_epoch 1796274000 and last_close 47.17 and returns "px" lhs_value 47.17
    And CRI's stored and legacy input identities are equal and its readiness matches
    When the legacy readiness parity job reports the session
    Then "compared" is 1 and "mismatches" is 0
    And BAC is in neither "compared" nor "details"
    And the report's "buckets" holds "not_comparable.bar": 1 and "redraw_reasons" holds "bar": 1
    And the WARN "evaluation legacy parity bar" names session "2026-12-03", symbol "BAC" and series "P" with last_bar_differs true, "projection input identity (stored at evaluation)" last_close 47.49 and "legacy input identity" last_close 47.17
    And "unexplained" is 0

  @AC-2 @FR-1 @feature-387
  Scenario: A readiness pair on equal inputs that decides differently is still a mismatch
    Given session "2026-12-03" and sampled pair (strategy "squeeze_breakout_trend", symbol "LRCX", rule "entry")
    And both sides' input identities are equal with series "P" last_close 196.40
    And the legacy side reports passing_conditions 1 and the projection side reports passing_conditions 0
    When the legacy readiness parity job reports the session
    Then the pair is counted in "compared" and in "mismatches"
    And the report's "buckets" has no "not_comparable.bar" key
    And "counts" is false

  # @AC-3 retired by D-2 (FR-2 dropped: no different-bar opportunity pair; the RHP conviction difference is covered by PARITY_TOLERANCE); the ID is not reused.

  @AC-4 @FR-3 @feature-387
  Scenario: Both readiness paths read session S's own bar
    Given a real_pg fixture with daily bars for "BAC" where session "2026-12-02" closes 47.17 and session "2026-12-03" closes 47.49
    And the data-stage run for session "2026-12-03" is done
    When legacy_readiness_port.compute evaluates "dip_buyer_vol_stop" for "BAC" for session "2026-12-03"
    Then the returned condition for ref "px" has lhs_value 47.49
    And the projection row for the same pair has lhs_value 47.49

  @AC-5 @FR-4 @feature-387
  Scenario: Thresholds equal within the relative tolerance are equal
    Given a projection condition with threshold 216.67614999999998
    And a legacy condition with threshold 216.67615 and otherwise identical fields
    When readiness_equal compares them
    Then the result is true

  @AC-6 @FR-4 @feature-387
  Scenario: Thresholds beyond the tolerance still differ
    Given a projection condition with threshold 216.676
    And a legacy condition with threshold 216.677 and otherwise identical fields
    When readiness_equal compares them
    Then the result is false

  @AC-7 @FR-5 @FR-2 @feature-387
  Scenario: Conviction float noise within PARITY_TOLERANCE is not an unexplained mismatch
    Given PARITY_TOLERANCE is relative 1e-8
    And an opportunity pair with identical inputs whose convictions are 0.872260572156325 and 0.8722605736685058
    When the legacy opportunity parity job compares them
    Then the pair is "compared" and not a mismatch
    And the opportunity report has no "not_comparable.bar" key

  @AC-8 @FR-5 @feature-387
  Scenario: A conviction difference above the tolerance is still a mismatch
    Given an opportunity pair with identical inputs whose convictions are 0.8722 and 0.8730
    When the legacy opportunity parity job compares them
    Then the pair is a mismatch and "counts" is false

  @AC-9 @FR-7 @feature-387
  Scenario: Existing reports are not rewritten
    Given a stored report for session "2026-12-03" aspect "readiness" with counts false
    When the legacy readiness parity job runs for session "2026-12-04" with the new comparator
    Then the stored row for session "2026-12-03" aspect "readiness" is byte-identical to before
    And only the "2026-12-04" row carries the keys "unchecked_identity", "per_strategy_bar", "per_fn_bar" and "bar_only_strategies"

  @AC-11 @FR-1 @FR-6 @feature-387
  Scenario: Both sides compute the same literal input identity
    Given BAC bars (1796187600, 47.17) and (1796274000, 47.49) and an empty "SPY" benchmark series
    When input_identity("BAC", bars, {"SPY": []}) is computed
    Then it equals {"P": {"digest": "02cbea238b3985cab6f7315e27e51a916c35ec9b4ff907a77cd08f02ddaed5f0", "last_epoch": 1796274000, "last_close": 47.49}}
    And the digest is the SHA-256 hex of "1796187600|0x1.795c28f5c28f6p+5\n1796274000|0x1.7beb851eb851fp+5\n"
    And LegacyReadinessPort.compute on the same stored bars returns that value under "input_identity" with no "B:SPY" key

  @AC-12 @FR-3 @FR-1 @feature-387
  Scenario: A close upserted after evaluation lands in not_comparable.bar on the real port
    Given a real_pg session "2026-12-03" with no "adjusted" finality row for "BAC"
    And a seed_result row for "dip_buyer_vol_stop"/"BAC" whose entry "px" lhs_value is 47.49 and whose input_identity is the AC-11 identity
    And the stored_only GetBars stub returns BAC bars (1796187600, 46.95) and (1796274000, 47.17), standing for the poller upsert at marketdata_repo.go:88-93
    When the legacy readiness parity job runs with the real LegacyReadinessPort
    Then the report's "buckets" holds "not_comparable.bar": 1 and "mismatches" is 0
    And the WARN shows series "P" with last_epoch 1796274000 on both sides, projection last_close 47.49 and legacy last_close 47.17

  @AC-13 @FR-1 @feature-387
  Scenario: Differing inputs with matching readiness are compared
    Given a sampled pair whose stored series "P" last_close is 47.49 and whose legacy series "P" last_close is 47.17
    And both readiness values have passing_conditions 1 and total_conditions 2 and are otherwise identical
    When the legacy readiness parity job reports the session
    Then the pair is counted in "compared" and not in "mismatches"
    And the report has no "not_comparable.bar" bucket and no "bar" key in "redraw_reasons"

  @AC-14 @FR-1 @feature-387
  Scenario Outline: Pairs without a stored identity are compared as under 385
    Given <agreeing> sampled pairs with no stored input identity whose readiness agrees
    And <lrcx> extra LRCX "squeeze_breakout_trend" pair with no stored identity whose passing_conditions differ
    When the legacy readiness parity job reports the session
    Then "unchecked_identity" is <unchecked> and "mismatches" is <mismatches> and "counts" is <counts>
    And the report has no "not_comparable.bar" bucket
    And "per_strategy_bar" is {} and "bar_only_strategies" is []
    Examples:
      | agreeing | lrcx | unchecked | mismatches | counts |
      | 50       | 0    | 50        | 0          | true   |
      | 50       | 1    | 51        | 1          | false  |

  @AC-15 @FR-1 @FR-6 @feature-387
  Scenario: A series present on one side only is a difference and is reported bar-only
    Given the only candidate pair is "AAPL" in stratum ("u1", "bench-rel", "crosses_above")
    And its stored identity has series "P" and "B:SPY" and the legacy identity has the same "P" and no "B:SPY"
    And the projection conviction is 0.61 and the legacy conviction is 0.62
    When the legacy readiness parity job reports the session
    Then the report's "buckets" holds "not_comparable.bar": 1
    And "per_strategy_bar" is {"u1/bench-rel": 1} and "per_fn_bar" is {"crosses_above": 1}
    And "bar_only_strategies" is ["u1/bench-rel"] and "per_strategy" holds "u1/bench-rel": 0
    And the WARN lists series "B:SPY" with "legacy input identity" null and last_bar_differs true

  @AC-16 @FR-1 @feature-387
  Scenario: Finality is checked before identity
    Given an "adjusted" finality row for session "2026-12-03" and symbol "BAC"
    And BAC's stored and legacy input identities differ
    When the legacy readiness parity job reports the session
    Then the report's "buckets" holds "not_comparable.finality": 1 and no "not_comparable.bar" key
    And port.compute is not called for "BAC"
