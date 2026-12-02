# Promoted from docs/roadmap/features/384-fix-config-ui-per-user/acceptance.feature (Constitution C-16).
# Provenance: @feature-384.

Feature: fix-config-ui-per-user (bug fix)
  Regression guard for defect report docs/reports/2026-12-01-config-ui-per-user-self-service-text-contradicts-readonly-defect.md

  @AC-1 @FR-1 @FR-2 @regression @feature-384
  Scenario: Non-admin viewing per-user config sees only the read-only notice
    Given the deployment's native environment is "staging"
    And a user without the admin scope is on /config-ui/platform?env=staging with the per-user scope selected
    When the namespace editor finishes loading
    Then the "Admin only: read-only view" notice is shown
    And the "Per-user config is self-service" paragraph is not shown

  @AC-2 @FR-1 @FR-2 @feature-384
  Scenario: Admin editing per-user overrides still sees the self-service paragraph
    Given the deployment's native environment is "staging"
    And a user with the admin scope is on /config-ui/platform?env=staging with the per-user scope selected
    When the namespace editor finishes loading
    Then the "Per-user config is self-service" paragraph is shown
    And the "Admin only: read-only view" notice is not shown

  @AC-3 @FR-1 @feature-384
  Scenario: Self-service paragraph is hidden while the viewer's scope is loading
    Given the deployment's native environment is "staging"
    And the /me scope lookup has not resolved on /config-ui/platform?env=staging with the per-user scope selected
    When the namespace editor renders
    Then the "Per-user config is self-service" paragraph is not shown

  @AC-4 @FR-1 @regression @feature-384
  Scenario: Self-service paragraph is hidden on a non-native environment even for an admin
    Given the deployment's native environment is "staging"
    And a user with the admin scope is on /config-ui/platform?env=production with the per-user scope selected
    When the namespace editor finishes loading
    Then the non-native environment notice is shown
    And the "Per-user config is self-service" paragraph is not shown
