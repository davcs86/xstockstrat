Feature: fix-set-auth-mode-untyped-param (bug fix)
  Regression guard for defect report 2026-11-29-set-auth-mode-untyped-param: set-auth-mode untyped param in its notify payload.

  @AC-1 @FR-1 @FR-2 @regression
  Scenario: set-auth-mode changes only the target environment and notifies readers
    Given a real PostgreSQL with the config migrations applied and identity/auth.mode "local" for production and staging
    When the operator runs set-auth-mode "both" for environment "staging"
    Then it reports 1 row updated and 1 notification sent
    And staging's identity/auth.mode is "both" and production's is still "local"
    And a config_changed notification is received whose payload has namespace "identity", key "auth.mode" and environment "staging"

  @AC-2 @FR-3 @regression
  Scenario: set-auth-mode with no seeded row updates nothing and still notifies
    Given a real PostgreSQL with the config migrations applied and no identity/auth.mode row for staging
    When the operator runs set-auth-mode "local" for environment "staging"
    Then it reports 0 rows updated and 1 notification sent
    And a config_changed notification is received whose payload has environment "staging"
