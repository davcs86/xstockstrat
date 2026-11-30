Feature: fix-trading-broker-accounts (bug fix)
  Regression guard for defect report docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md: trading.broker_accounts rows with user_id = '' need cleanup.

  @AC-1 @regression
  Scenario: No active owner-less broker account remains and trading boots without the owner-less WARN
    Given `trading.broker_accounts` holds an active row with `user_id = ''`
    When the fix is applied and xstockstrat-trading restarts
    Then `SELECT id FROM trading.broker_accounts WHERE user_id = '' AND is_active` returns no rows
    And `LoadBrokerPool` logs no `account has no owner, skipping account` WARN
    And no in-flight order is polled through a different account's broker client
