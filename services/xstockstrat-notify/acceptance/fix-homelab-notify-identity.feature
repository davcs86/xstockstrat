# Promoted from docs/roadmap/features/400-fix-homelab-notify-identity/acceptance.feature (C-16).
Feature: fix-homelab-notify-identity (notify)
  An alert that names no user reaches the admins' devices on the homelab deployment too.

  @AC-1 @FR-1 @regression @feature-400
  Scenario: The homelab release tells notify where identity is
    Given the release .env of staging or production
    When deploy/homelab/compose.yml is rendered
    Then xstockstrat-notify has IDENTITY_ENDPOINT "xstockstrat-identity:50058"

  @AC-2 @FR-2 @regression @feature-400
  Scenario: A release without that endpoint is refused before it is deployed
    Given a render in which xstockstrat-notify has no IDENTITY_ENDPOINT, or "http://xstockstrat-identity:50058"
    When scripts/homelab-render-check.sh checks it
    Then the check fails and names "notify-identity"
