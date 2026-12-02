# Promoted from docs/roadmap/features/378-fix-notify-streamalerts-and/acceptance.feature at integration
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-378` tag.
# Durable business rules xstockstrat-notify already guarantees — a rule enters only by promotion
# from a reviewed feature acceptance.feature, never by hand-authoring.

Feature: fix-notify-streamalerts-and (bug fix)
  Regression guard for defect report docs/reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md`): notify StreamAlerts and AcknowledgeAlert trust a body user_id.

  @AC-1 @FR-1 @regression @feature-378
  Scenario: StreamAlerts delivers only the header caller's targeted alerts plus untargeted alerts
    Given an open `StreamAlerts` stream with header `x-user-id: user-a` and an empty body `user_id`
    And a second open `StreamAlerts` stream with header `x-user-id: user-a` and body `user_id: "user-b"`
    When an alert targeted at `user-b` is emitted
    And an alert targeted at `user-a` is emitted
    And an untargeted alert is emitted
    Then neither user-a stream receives the alert targeted at `user-b`
    And both user-a streams receive the alert targeted at `user-a` and the untargeted alert

  @AC-2 @FR-2 @regression @feature-378
  Scenario: StreamAlerts without an x-user-id header is rejected
    When `StreamAlerts` is opened with no `x-user-id` header and body `user_id: "user-a"`
    Then the stream ends with gRPC code 3 and message `x-user-id header required`
    And no subscriber is registered, so a later alert targeted at `user-a` is not delivered on it

  @AC-3 @FR-3 @regression @feature-378
  Scenario: AcknowledgeAlert on an alert not visible to the caller is NOT_FOUND and changes nothing
    Given an unacknowledged alert targeted at `user-b`
    When `AcknowledgeAlert{alert_id: <user-b's alert>, user_id: "user-b"}` is called with header `x-user-id: user-a`
    Then the call fails with gRPC code 5 (`NOT_FOUND`)
    And the alert's `acknowledged` is still false and its `acknowledged_by` is unchanged

  @AC-4 @FR-3 @FR-4 @regression @feature-378
  Scenario: AcknowledgeAlert records the header caller, not the body user_id
    Given an unacknowledged alert targeted at `user-a`
    And an unacknowledged untargeted alert
    When `AcknowledgeAlert` is called for each alert with body `user_id: "anyone"` and header `x-user-id: user-a`
    Then each call returns `success = true`
    And each alert is acknowledged with `acknowledged_by = 'user-a'`

  @AC-5 @FR-5 @regression @feature-378
  Scenario: AcknowledgeAlert without an x-user-id header is rejected
    Given an unacknowledged alert targeted at `user-a`
    When `AcknowledgeAlert{alert_id: <user-a's alert>, user_id: "user-a"}` is called with no `x-user-id` header
    Then the call fails with gRPC code 3 and message `x-user-id header required`
    And the alert's `acknowledged` is still false and its `acknowledged_by` is unchanged

  @AC-6 @FR-3 @regression @feature-378
  Scenario Outline: AcknowledgeAlert on a nonexistent or malformed alert_id is NOT_FOUND and changes nothing
    Given an unacknowledged alert targeted at `user-a`
    When `AcknowledgeAlert{alert_id: <alert_id>, user_id: "user-a"}` is called with header `x-user-id: user-a`
    Then the call fails with gRPC code 5 (`NOT_FOUND`)
    And no alert row is changed, so the alert targeted at `user-a` is still unacknowledged

    Examples:
      | alert_id                               | case        |
      | "00000000-0000-0000-0000-000000000000" | nonexistent |
      | "not-a-uuid"                           | malformed   |
