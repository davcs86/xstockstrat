# Promoted from docs/roadmap/features/380-fix-histogram-buckets-wrong/acceptance.feature (C-16). Verbatim; do not edit by hand.
Feature: fix-histogram-buckets-wrong (indicators)

  @AC-1 @FR-1 @regression @feature-380
  Scenario: A sub-second sandbox run is counted below a sub-second bucket edge
    Given the indicators service records an "indicators.sandbox.duration" observation of 0.3 seconds
    When the histogram is exported
    Then the 0.3-second observation is counted in a bucket whose upper edge is at most 1 second

  @AC-2 @FR-1 @regression @feature-380
  Scenario: A 4-second sandbox run is separated from a sub-second one
    Given the indicators service records "indicators.sandbox.duration" observations of 0.3 and 4 seconds
    When the histogram is exported
    Then the two observations are counted in different buckets
    And the 4-second observation's bucket has an upper edge greater than 2.5 and at most 5 seconds

  @AC-3 @FR-2 @regression @feature-380
  Scenario: A sandbox run at the default timeout plus grace has a finite bucket
    Given the indicators service records an "indicators.sandbox.duration" observation of 10 seconds
    When the histogram is exported
    Then the observation is counted in a bucket with a finite upper edge

  @AC-4 @FR-3 @regression @feature-380
  Scenario: A changed histogram keeps its name, unit and labels
    Given the indicators service records an "indicators.sandbox.duration" observation with exit_reason "success"
    When the histogram is exported
    Then the exported metric is named "indicators.sandbox.duration" with unit "s"
    And its data point carries the attribute "exit_reason" with value "success"
