# Promoted from feature 371 (fix-identity-role-enum) acceptance.feature at launch (C-16). Do not hand-edit; scenarios are verbatim.
Feature: xstockstrat-identity - Role enum crosses the ts-proto codec (fix-identity-role-enum)
  Regression guard for docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.md (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.md`).

  @AC-1 @FR-1 @regression @feature-371
  Scenario: A linked SSO user's stored roles cross the wire as their enum numbers
    Given an active user with stored roles {admin,trader} linked to an external identity
    When xstockstrat-agent calls ResolveExternalIdentity for that issuer and subject
    Then the encoded response carries roles [1, 2]
    And the agent's Python stubs decode roles ["admin", "trader"]

  @AC-2 @FR-1 @regression @feature-371
  Scenario: The user view reports stored roles, never -1
    Given a user with stored roles {trader,viewer}
    When an admin calls GetUser for that user
    Then the encoded response's user carries roles [2, 3]

  @AC-3 @FR-2 @regression @feature-371
  Scenario: SetUserRoles persists the requested roles
    Given a non-admin user and an admin caller
    When the admin calls SetUserRoles with roles [ROLE_TRADER, ROLE_VIEWER] over the wire
    Then the stored roles are {trader,viewer}

  @AC-4 @FR-2 @regression @feature-371
  Scenario: CreateUser persists the requested roles
    Given an admin caller
    When the admin calls CreateUser with roles [ROLE_VIEWER] over the wire
    Then the stored roles are {viewer}
