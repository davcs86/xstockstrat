# Promoted from feature 252 (fix-identity-ledger-test-suites) per Constitution C-16. Verbatim from its reviewed acceptance.feature.
Feature: ledger unit suite executes the real implementation

  # Changed by @feature-393 (ledger-go-port), operator-signed 2026-12-25: the Go suite replaces the pnpm suite.
  @AC-2 @FR-2 @regression @feature-252
  Scenario: the ledger suite executes against the real ledger service and notifier
    Given the ledger test run used by CI ("GOWORK=off go test ./..." in services/xstockstrat-ledger)
    When the suite runs
    Then the run exits 0 with the internal/repository, internal/service and internal/notifier tests reported as passed
    And removing the duplicate-key branch from the append path (services/xstockstrat-ledger/internal/repository/events.go) makes the "TestAppend_IdempotentDuplicateRollsBackThenReturnsTheStoredEvent" test fail
    And removing subscriber delivery from the notifier fan-out (services/xstockstrat-ledger/internal/notifier/notifier.go) makes the "TestNotifier_FansOutToSubscriber" test fail
