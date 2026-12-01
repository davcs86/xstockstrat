Feature: fix-config-ui-per-user (bug fix)
  Regression guard for defect report docs/reports/2026-12-01-config-ui-per-user-self-service-text-contradicts-readonly-defect.md

  @AC-1 @FR-1 @FR-2 @regression
  Scenario: Non-admin viewing per-user config sees only the read-only notice
    Given user "alice" without the admin scope is on /config-ui/ui with the per-user scope selected
    When the namespace editor finishes loading
    Then the "Admin only: read-only view" notice is shown
    And the "Per-user config is self-service" paragraph is not shown

  @AC-2 @FR-1 @FR-2
  Scenario: Admin editing per-user overrides still sees the self-service paragraph
    Given user "root" with the admin scope is on /config-ui/ui with the per-user scope selected
    When the namespace editor finishes loading
    Then the "Per-user config is self-service" paragraph is shown
    And the "Admin only: read-only view" notice is not shown

  @AC-3 @FR-1
  Scenario: Self-service paragraph is hidden while the viewer's scope is loading
    Given the /me scope lookup for user "alice" has not resolved on /config-ui/ui with the per-user scope selected
    When the namespace editor renders
    Then the "Per-user config is self-service" paragraph is not shown
