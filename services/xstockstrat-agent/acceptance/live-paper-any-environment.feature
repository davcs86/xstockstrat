# Durable business rules promoted from feature 390 (live-paper-any-environment) per Constitution C-16.
Feature: live-paper-any-environment — xstockstrat-agent
  Paper or live is a property of each broker account, in any environment.

  @AC-23 @FR-6 @feature-390
  Scenario: The agent cannot register an account without a mode
    Given an agent session for an operator
    When the manage_account tool registers "Agent no mode" without a mode
    Then the tool returns an error naming the missing mode
    And list_accounts reports no account named "Agent no mode"

  @AC-33 @FR-6 @feature-390
  Scenario: The agent registers an offline account with an explicit mode
    Given an agent session for an operator
    When the manage_offline_account tool creates "Agent offline" with mode paper
    Then list_accounts reports "Agent offline" with is_paper true

  @AC-88 @FR-6 @FR-13 @feature-390
  Scenario: The agent reports the block
    Given ListBrokerAccounts returns "Alpaca paper" with broker_unreachable true
    When the caller uses list_accounts
    Then the account "Alpaca paper" has "broker_unreachable" true

  @AC-110 @FR-6 @feature-390
  Scenario: The offline tool cannot place a broker order
    Given the caller owns a live Alpaca account "acct-7" and an offline account "acct-9"
    When they call manage_offline_account with operation "record_order" for "acct-7", then for "acct-9", buying 1 "AAPL"
    Then the first call raises an error naming "acct-7" and "offline" and no PlaceOrder call is made for it
    And the second call makes exactly 1 PlaceOrder call for "acct-9"

  @AC-118 @FR-6 @FR-15 @feature-390
  Scenario: A read-only agent session gets a clear refusal
    Given a trader's agent session that was granted only "xstockstrat.read"
    When manage_account registers "Agent live" with mode live
    Then RegisterBrokerAccount is called with x-access-scope "1"
    And the tool raises an error containing "PERMISSION_DENIED" and "trading scope required"

  @AC-141 @FR-6 @feature-390
  Scenario Outline: The offline tool refuses when it cannot prove the account is offline
    Given <condition>
    When manage_offline_account records an order on "acct-x"
    Then the tool raises an error and no PlaceOrder call is made

    Examples:
      | condition                          |
      | ListBrokerAccounts fails           |
      | "acct-x" is not among the accounts |
