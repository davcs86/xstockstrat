Feature: fix-notify-streamalerts-and (bug fix)
  Regression guard for defect report docs/reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md: notify StreamAlerts and AcknowledgeAlert trust a body user_id.

  @AC-1 @regression
  Scenario: StreamAlerts and AcknowledgeAlert take the owner from the x-user-id header only
    Given an open `StreamAlerts` stream with header `x-user-id: user-a` and an empty body `user_id`
    When an alert targeted at `user-b` is emitted
    Then the user-a stream does not receive it, and still receives alerts targeted at user-a and untargeted alerts
    When `AcknowledgeAlert{alert_id: <user-b's alert>, user_id: "anyone"}` is called with `x-user-id: user-a`
    Then the alert is not acknowledged and its `acknowledged_by` is unchanged
    And either RPC called with no `x-user-id` header fails with code 3 `x-user-id header required`
