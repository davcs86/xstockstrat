# Promoted from feature 371 (fix-identity-role-enum) acceptance.feature at launch (C-16). Do not hand-edit; scenarios are verbatim.
Feature: xstockstrat-agent - fail-closed role decode and diagnosable SSO errors (fix-identity-role-enum)
  Regression guard for docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.md (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.md`).

  @AC-5 @FR-3 @regression @feature-371
  Scenario Outline: The agent fails closed on an unknown role number
    Given ResolveExternalIdentity answers roles <wire>
    When the agent resolves the external identity
    Then it does not raise
    And the resolved roles are <roles>
    And one warning names each distinct unknown value, never the token or claims

    Examples:
      | wire       | roles      |
      | [-1]       | []         |
      | [1, 99]    | ["admin"]  |

  @AC-6 @FR-4 @regression @feature-371
  Scenario: An unexpected SSO authentication error is diagnosable
    Given resolving an SSO token raises an unexpected exception
    When the agent authenticates the request
    Then it answers the internal-error verdict
    And the error log carries the traceback and no token or claim values

  @AC-8 @FR-1 @FR-2 @regression @feature-371
  Scenario: The agent admin tools read and set roles in identity's wire encoding
    Given identity's encoded GetUser response for a user with stored roles {trader,viewer}
    When the agent projects it for get_user and list_users
    Then the user's roles are ["trader", "viewer"]
    And manage_user set_roles ["trader", "viewer"] encodes to the bytes identity stores as {trader,viewer}
