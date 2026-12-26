# Durable business rules promoted from feature 390 (live-paper-any-environment) per Constitution C-16.
Feature: live-paper-any-environment — xstockstrat-portfolio
  Paper or live is a property of each broker account, in any environment.

  @AC-7 @FR-3 @feature-390
  Scenario: Positions of a live and a paper account stay separate in one environment
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a live account holding 10 "AAPL" and a paper account holding 5 "AAPL" in one deployment
    When positions are listed with trading_mode "TRADING_MODE_LIVE"
    Then exactly one "AAPL" position of quantity 10 is returned

  @AC-60 @FR-3 @feature-390
  Scenario: A portfolio read for one mode excludes the other mode's balances
    Given a user with a live account with day P&L 10.00 and total P&L 50.00 and a paper account with day P&L 300.00 and total P&L 2500.00
    When GetPortfolio is called for that user with trading mode "TRADING_MODE_LIVE" and no account
    Then the response has day P&L 10.00 and total P&L 50.00

  @AC-99 @FR-14 @feature-390
  Scenario: The concentration alert names the mode and the accounts holding the symbol
    Given portfolio.risk.concentration_limit_pct 0.25
    And live account "acct-live-1" holds "AAPL" worth 600.00, "MSFT" worth 200.00 and "TSLA" worth 200.00
    And paper account "acct-paper-1" holds "AAPL" worth 100000.00
    When the portfolio risk check runs for live
    Then the only alert body is "concentration limit breach: AAPL at 60.0% of live holdings (accounts: acct-live-1)"

  @AC-104 @FR-3 @feature-390
  Scenario: A read without a mode is answered when only one mode exists
    Given a user whose only account is a paper account with total P&L 2500.00
    When GetPortfolio is called with no account and no trading mode
    Then it succeeds with total P&L 2500.00

  @AC-105 @FR-3 @feature-390
  Scenario Outline: A read without a mode is rejected when both modes exist
    Given a user with a live account with total P&L 50.00 and a paper account with total P&L 2500.00
    When <rpc> is called with no account and no trading mode
    Then it fails with InvalidArgument and the message contains "trading_mode is required"
    When <rpc> is called with the live account's ID and no trading mode
    Then it answers for the live account only

    Examples:
      | rpc          |
      | GetPortfolio |
      | GetPnL       |

  @AC-106 @FR-3 @feature-390
  Scenario: Asking for someone else's account still reveals nothing
    Given an account "acct-other" owned by user "u-2"
    When user "u-1" calls GetPortfolio with account "acct-other" and trading mode LIVE
    Then the call succeeds with no positions and total P&L 0.00

  @AC-114 @FR-3 @feature-390
  Scenario: A portfolio read whose mode contradicts its account is rejected
    Given a paper account "acct-paper-1" owned by "u-1" with a stored balance
    When "u-1" calls GetPortfolio with account "acct-paper-1" and trading mode LIVE
    Then the call fails with InvalidArgument
