Feature: fix-config-ui-per-user (bug fix)
  Regression guard for defect report docs/reports/2026-12-01-config-ui-per-user-self-service-text-contradicts-readonly-defect.md

  @AC-1 @regression
  Scenario: Non-admin viewing per-user config sees only the read-only notice
    Given a viewer without the admin scope on /config-ui/<namespace> with the per-user scope selected
    When the namespace editor renders
    Then the "Admin only: read-only view" notice is shown
    And the "Per-user config is self-service" paragraph is not shown
