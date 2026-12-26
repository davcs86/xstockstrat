# Promoted from feature 252 (fix-identity-ledger-test-suites) per Constitution C-16. Verbatim from its reviewed acceptance.feature.
Feature: identity unit suite executes the real implementation

  # Changed by @feature-394 (identity-go-port), operator-signed 2026-12-25: the Go suite replaces the pnpm suite.
  @AC-1 @FR-1 @regression @feature-252
  Scenario: the identity suite executes against the real identity service and repository
    Given the identity test run used by CI ("GOWORK=off go test ./..." in services/xstockstrat-identity, and the identity-db-test job)
    When the suite runs
    Then the run exits 0 with the internal/service and internal/repository tests reported as passed
    And removing the "rt.revoked_at IS NULL" condition from the refresh-token claim (services/xstockstrat-identity/internal/repository/sessions.go) makes the "TestRotateRefreshToken_OneOfEightConcurrentCallersWins" test fail
