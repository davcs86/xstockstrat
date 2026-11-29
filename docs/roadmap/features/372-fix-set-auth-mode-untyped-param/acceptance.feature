Feature: fix-set-auth-mode-untyped-param (bug fix)
  Regression guard for defect report 2026-11-29-set-auth-mode-untyped-param: set-auth-mode untyped param in its notify payload.

  @AC-1 @regression
  Scenario: set-auth-mode updates only the target environment's row and notifies readers
    Given a real PostgreSQL with the config migrations applied and identity/auth.mode "local" for production and staging
    When SET_AUTH_MODE_SQL runs with value "both", environment "staging" through psycopg
    Then it returns (1, 1)
    And staging's identity/auth.mode is "both" and production's is still "local"
    And a config_changed notification is received whose payload has environment "staging"

  @AC-2 @regression
  Scenario: set-auth-mode with no seeded row updates nothing and still notifies
    Given a real PostgreSQL with the config migrations applied and no identity/auth.mode row for staging
    When SET_AUTH_MODE_SQL runs with value "local", environment "staging" through psycopg
    Then it returns (0, 1)
