# Promoted from docs/roadmap/features/412-fix-listalerts-limit-cap/acceptance.feature (C-16).
Feature: fix-listalerts-limit-cap (notify)
  One ListAlerts call cannot make notify read a user's whole alert history into memory.

  @AC-1 @FR-1 @regression @feature-412
  Scenario Outline: A limit above the maximum is served as the maximum
    Given signed-in user "u-7"
    When ListAlerts is called with limit <limit>
    Then the call succeeds and at most 200 alerts, the newest first, are read and returned

    Examples:
      | limit      |
      | 201        |
      | 2147483647 |

  @AC-2 @FR-1 @feature-412
  Scenario Outline: Limits up to the maximum keep their meaning
    Given signed-in user "u-7"
    When ListAlerts is called with limit <limit>
    Then at most <rows> alerts are read

    Examples:
      | limit | rows |
      | 0     | 50   |
      | -3    | 50   |
      | 200   | 200  |
