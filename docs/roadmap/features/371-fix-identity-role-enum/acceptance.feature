Feature: fix-identity-role-enum (bug fix)
  Regression guard for docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.md: identity role enum vs ts-proto
  stringEnums. Promote to the durable suites at launch (C-16).

  @AC-1 @regression
  Scenario: A linked SSO user's stored roles cross the wire as their enum numbers
    Given an active user with stored roles {admin,trader} linked to an external identity
    When xstockstrat-agent calls ResolveExternalIdentity for that issuer and subject
    Then the encoded response carries roles [1, 2]
    And the agent's Python stubs decode roles ["admin", "trader"]

  @AC-2 @regression
  Scenario: The user view reports stored roles, never -1
    Given a user with stored roles {trader,viewer}
    When an admin calls GetUser for that user
    Then the encoded response's user carries roles [2, 3]

  @AC-3 @regression
  Scenario: SetUserRoles persists the requested roles
    Given a non-admin user and an admin caller
    When the admin calls SetUserRoles with roles [ROLE_TRADER, ROLE_VIEWER] over the wire
    Then the stored roles are {trader,viewer}

  @AC-4 @regression
  Scenario: CreateUser persists the requested roles
    Given an admin caller
    When the admin calls CreateUser with roles [ROLE_VIEWER] over the wire
    Then the stored roles are {viewer}

  @AC-5 @regression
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

  @AC-6 @regression
  Scenario: An unexpected SSO authentication error is diagnosable
    Given resolving an SSO token raises an unexpected exception
    When the agent authenticates the request
    Then it answers the internal-error verdict
    And the error log carries the traceback and no token or claim values
