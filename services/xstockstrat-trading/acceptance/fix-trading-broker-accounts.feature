# Promoted from docs/roadmap/features/379-fix-trading-broker-accounts/acceptance.feature at integration
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-379` tag.
# Durable business rules xstockstrat-trading already guarantees — a rule enters only by promotion
# from a reviewed feature acceptance.feature, never by hand-authoring.

Feature: fix-trading-broker-accounts (bug fix)
  Regression guard for defect report docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md`): trading.broker_accounts rows with user_id = '' need cleanup.
  AC IDs are append-only. AC-1's cross-account-polling Then moved to AC-2 (FR-3), where deactivation is not enough to satisfy it on its own.

  @AC-1 @FR-1 @FR-2 @regression @feature-379
  Scenario: No active owner-less broker account remains and trading boots without the owner-less WARN
    Given `trading.broker_accounts` holds an active row id "6c9252af-393a-49a5-8af3-e36845249078", display_name "Alpaca 1", broker_type 1 (ALPACA), is_paper true, user_id ''
    And an active row id "acct-owned-1", broker_type 1 (ALPACA), user_id "user-42"
    And an inactive row id "acct-ownerless-old", broker_type 2 (IBKR), user_id '', is_active false
    When the trading 013 migration is applied and xstockstrat-trading restarts
    Then `SELECT id FROM trading.broker_accounts WHERE user_id = '' AND is_active` returns no rows
    And row "6c9252af-393a-49a5-8af3-e36845249078" has is_active false and its user_id is still ''
    And row "acct-owned-1" is still active with user_id "user-42"
    And row "acct-ownerless-old" is unchanged
    And `LoadBrokerPool` logs no `account has no owner, skipping account` WARN

  @AC-2 @FR-3 @FR-4 @regression @feature-379
  Scenario: An in-flight order on a deactivated owner-less account is not polled through the sole remaining broker
    Given broker account "6c9252af-393a-49a5-8af3-e36845249078" is deactivated with user_id ''
    And the broker pool holds exactly one non-offline account "acct-owned-1" (ALPACA, user_id "user-42")
    And `trading.orders` holds order "ord-901" with account_id "6c9252af-393a-49a5-8af3-e36845249078", broker_order_id "brk-901", status PARTIALLY_FILLED, qty 10, filled_qty 4
    When xstockstrat-trading restarts and the fill poller runs
    Then the "acct-owned-1" broker client receives no `GetOrder` call for "brk-901"
    And the poller logs `fill poll: no broker for account` with order_id "ord-901" and account_id "6c9252af-393a-49a5-8af3-e36845249078"
    And order "ord-901" keeps status PARTIALLY_FILLED with filled_qty 4

  @AC-3 @FR-5 @regression @feature-379
  Scenario: A legacy order whose account matches no broker_accounts row still uses the sole-account fallback
    Given the broker pool holds exactly one non-offline account "acct-owned-1" (ALPACA, user_id "user-42")
    And `trading.broker_accounts` has no row with id "alpaca-default"
    And `trading.orders` holds order "ord-902" with account_id "alpaca-default", broker_order_id "brk-902", status NEW
    When the fill poller runs
    Then the "acct-owned-1" broker client receives a `GetOrder` call for "brk-902"
    And the broker's returned status for "ord-902" is applied as today

  @AC-4 @FR-2 @regression @feature-379
  Scenario: The migration is a no-op where no owner-less active row exists
    Given `trading.broker_accounts` holds no row with user_id '' and is_active true
    When the trading 013 migration is applied, and then applied again
    Then both runs succeed
    And no `trading.broker_accounts` row's is_active or updated_at changes

  @AC-5 @FR-4 @regression @feature-379
  Scenario Outline: Partial and full fills on a pooled account are applied exactly as before the fix
    Given the broker pool holds exactly one non-offline account "acct-owned-1" (ALPACA, user_id "user-42")
    And `trading.orders` holds order "ord-903" with account_id "acct-owned-1", broker_order_id "brk-903", status NEW, qty 10, filled_qty 0
    When the fill poller runs and the "acct-owned-1" broker client returns status <broker_status> with filled_qty <filled> and filled_avg_price 101.25 for "brk-903"
    Then the "acct-owned-1" broker client receives a `GetOrder` call for "brk-903"
    And order "ord-903" has status <broker_status>, filled_qty <filled> and filled_avg_price 101.25

    Examples:
      | broker_status    | filled |
      | PARTIALLY_FILLED | 4      |
      | FILLED           | 10     |
