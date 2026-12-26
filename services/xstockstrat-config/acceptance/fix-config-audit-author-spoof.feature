# Promoted from docs/roadmap/features/241-fix-config-audit-author-spoof/acceptance.feature
# Source: @AC-1, @AC-2, @AC-3 - config service scenarios. @feature-241 marks provenance. Do not hand-author or rewrite.
# 2026-11-10 (feature 306, operator-signed C-16, davcs86): 241 @AC-2: the quoted `platform.trading_state` is the display FQN; the request key is `trading_state` (a prefixed key is INVALID_ARGUMENT).
Feature: fix-config-audit-author-spoof (config)
  "Identity" means the platform-propagated x-user-id or an allowlist-authorized x-internal-caller:
  propagated, not authenticated. x-access-scope is an integer bitmap (ADMIN_SCOPE = 4).
  The UPDATE audit trigger fires only when value_data changes, so each scenario pins a prior value that differs from the written one.
  user_id "" (a blank <target>) is the global row (user_id NULL); a prior of "absent" means no row exists at that scope, so the write is an INSERT.

  @AC-1 @FR-1 @regression @feature-241
  Scenario Outline: A human SetConfig write is attributed to the propagated x-user-id, not the request author
    Given a caller with x-user-id "<caller>" and x-access-scope "<scope>"
    And the "notify.push.min_severity" row in environment "staging" with user_id "<target>" holds "<prior>"
    When SetConfig writes "notify.push.min_severity" = 3 in environment "staging" with user_id "<target>" and author "someone-else@example.com"
    Then the write succeeds
    And the config.config_values row's updated_by is "<caller>"
    And the newest config.config_audit row for "notify.push.min_severity" has changed_by "<caller>"
    And no config.config_audit row for that write has changed_by "someone-else@example.com"

    Examples:
      | caller      | scope | target      | prior  |
      | admin-7     | 4     |             | 2      |
      | user-42     | 1     | user-42     | absent |

  @AC-2 @FR-2 @regression @feature-241 @feature-319 @feature-390
  Scenario: An x-internal-caller header without a grant is never an identity
    Given a caller with no x-user-id and x-internal-caller "trading-reconciliation-poller" from an mTLS peer with DNS SAN "xstockstrat-trading"
    And the "platform.trading_state" row in environment "staging" with user_id "" holds "ACTIVE"
    When SetConfig writes "platform.trading_state" = "REDUCE_ONLY" in environment "staging" with author "someone-else@example.com"
    Then the write fails with PERMISSION_DENIED and the row still holds "ACTIVE"
    And no config.config_audit row for "platform.trading_state" has changed_by or caller_identity "trading-reconciliation-poller"
    And a write of "platform.log_level" = "debug" by x-user-id "admin-7" with x-access-scope "7" and the same x-internal-caller header succeeds with updated_by "admin-7" and a NULL caller_identity

  @AC-3 @FR-3 @FR-2 @regression @feature-241
  Scenario Outline: A write with a free-text author but no propagated identity is rejected
    Given a caller with no x-user-id, x-access-scope "4" and x-internal-caller "<internal_caller>"
    And the "notify.push.min_severity" row in environment "staging" with user_id "" holds "2"
    When SetConfig writes "notify.push.min_severity" = 3 in environment "staging" with user_id "" and author "someone-else@example.com"
    Then the write fails with INVALID_ARGUMENT
    And the "notify.push.min_severity" row in environment "staging" with user_id "" still holds "2"
    And no config.config_audit row has changed_by "someone-else@example.com"

    Examples:
      | internal_caller               |
      | absent                        |
      | trading-reconciliation-poller |
