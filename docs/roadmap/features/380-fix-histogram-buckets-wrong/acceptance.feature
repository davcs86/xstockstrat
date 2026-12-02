Feature: fix-histogram-buckets-wrong (bug fix)
  Regression guard for defect report 2026-11-30-histogram-buckets-wrong-for-seconds-unit-metrics-defect (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-30-histogram-buckets-wrong-for-seconds-unit-metrics-defect.md`):
  seconds-unit histograms were exported on millisecond-scale default buckets.

  @AC-1 @FR-1 @regression
  Scenario: A sub-second sandbox run is counted below a sub-second bucket edge
    Given the indicators service records an "indicators.sandbox.duration" observation of 0.3 seconds
    When the histogram is exported
    Then the 0.3-second observation is counted in a bucket whose upper edge is at most 1 second

  @AC-2 @FR-1 @regression
  Scenario: A 4-second sandbox run is separated from a sub-second one
    Given the indicators service records "indicators.sandbox.duration" observations of 0.3 and 4 seconds
    When the histogram is exported
    Then the two observations are counted in different buckets
    And the 4-second observation's bucket has an upper edge greater than 2.5 and at most 5 seconds

  @AC-3 @FR-2 @regression
  Scenario: A sandbox run at the default timeout plus grace has a finite bucket
    Given the indicators service records an "indicators.sandbox.duration" observation of 10 seconds
    When the histogram is exported
    Then the observation is counted in a bucket with a finite upper edge

  @AC-4 @FR-3 @regression
  Scenario: A changed histogram keeps its name, unit and labels
    Given the indicators service records an "indicators.sandbox.duration" observation with exit_reason "success"
    When the histogram is exported
    Then the exported metric is named "indicators.sandbox.duration" with unit "s"
    And its data point carries the attribute "exit_reason" with value "success"

  @AC-5 @FR-3 @regression
  Scenario: A millisecond-unit histogram keeps its boundaries
    Given a service records an "rpc.server.duration" observation
    When the histogram is exported
    Then its bucket boundaries are 0, 5, 10, 25, 50, 75, 100, 250, 500, 750, 1000, 2500, 5000, 7500 and 10000

  @AC-6 @FR-4 @regression
  Scenario: Every in-scope seconds-unit histogram exports second-scale boundaries
    Given each seconds-unit histogram the design puts in scope records one observation of 0.3 seconds
    When the histograms are exported
    Then each 0.3-second observation is counted in a bucket whose upper edge is at most 1 second
