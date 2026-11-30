Feature: fix-histogram-buckets-wrong (bug fix)
  Regression guard for defect report 2026-11-30-histogram-buckets-wrong-for-seconds-unit-metrics-defect:
  seconds-unit histograms were exported on millisecond-scale default buckets.

  @AC-1 @regression
  Scenario: A sandbox run of 0.3 seconds is counted below a sub-second bucket edge
    Given the indicators service records a sandbox run that took 0.3 seconds
    When the "indicators.sandbox.duration" histogram is exported
    Then its bucket boundaries are in seconds and include an edge of 1 second or less
    And the 0.3-second run is counted in a bucket whose upper edge is at most 1 second

  @AC-2 @regression
  Scenario: Seconds-unit histograms keep their name, unit and labels
    Given a seconds-unit histogram that this fix changes
    When it is exported
    Then its name, unit and attribute keys are the same as before the fix
