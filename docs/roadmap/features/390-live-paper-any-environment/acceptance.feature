Feature: live-paper-any-environment
  As the platform operator, I want to register and trade both paper and live broker accounts in any
  environment, so that which environment a deployment is called no longer decides whether real money
  is at stake.

  @AC-1 @FR-1
  Scenario: A live account is registered in the staging environment
    Given a deployment with APPLICATION_ENV "staging" and LIVE_TRADING_ENABLED "true"
    When the operator registers an Alpaca account "Alpaca live" with mode live
    Then the returned account has is_paper false
    And the stored broker_accounts row for "Alpaca live" has is_paper false

  @AC-2 @FR-1
  Scenario: A paper account is registered in the production environment
    Given a deployment with APPLICATION_ENV "production"
    When the operator registers an Alpaca account "Alpaca paper" with mode paper
    Then the returned account has is_paper true

  @AC-3 @FR-1
  Scenario: A registration that states no mode is rejected
    Given a deployment with APPLICATION_ENV "staging"
    When a client calls RegisterBrokerAccount for "No mode" without stating paper or live
    Then the call fails with InvalidArgument
    And no broker_accounts row named "No mode" exists

  @AC-4 @FR-2
  Scenario: Updating credentials does not change an account's mode
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a registered live account "Alpaca live"
    When the operator updates the credentials of "Alpaca live"
    Then the account still has is_paper false

  @AC-5 @FR-3
  Scenario: An order takes its mode from its account
    Given a deployment with APPLICATION_ENV "staging" and LIVE_TRADING_ENABLED "true"
    And a registered live account "Alpaca live" and a registered paper account "Alpaca paper"
    When an order for 1 share of "AAPL" is placed on "Alpaca live" with no trading_mode in the request
    Then the order is submitted to "https://api.alpaca.markets"
    And the stored order has trading_mode "TRADING_MODE_LIVE"

  @AC-6 @FR-3
  Scenario: A request mode that contradicts the account is rejected
    Given a registered paper account "Alpaca paper"
    When an order for 1 share of "AAPL" is placed on "Alpaca paper" with trading_mode "TRADING_MODE_LIVE"
    Then the call fails with InvalidArgument
    And no request is sent to a broker

  @AC-7 @FR-3
  Scenario: Positions of a live and a paper account stay separate in one environment
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a live account holding 10 "AAPL" and a paper account holding 5 "AAPL" in one deployment
    When positions are listed with trading_mode "TRADING_MODE_LIVE"
    Then exactly one "AAPL" position of quantity 10 is returned

  @AC-8 @FR-4
  Scenario: The environment no longer decides the mode
    Given a deployment with APPLICATION_ENV "production" and no "trading.broker.paper" config row
    When the operator registers an account "Paper in prod" with mode paper and places an order on it
    Then the order is submitted to "https://paper-api.alpaca.markets"
    And the stored order has trading_mode "TRADING_MODE_PAPER"

  @AC-9 @FR-4
  Scenario: The retired config key is gone after migration
    Given the config migrations have run
    When config.config_values is queried for namespace "trading" and key "broker.paper"
    Then 0 rows are returned for environment "staging" and 0 rows for environment "production"

  @AC-10 @FR-4
  Scenario: The deploy pipeline no longer renders a trading mode
    Given TARGET_ENV "staging"
    When scripts/homelab-release-env.sh renders the release .env
    Then the file contains "APPLICATION_ENV=staging"
    And the file contains no line starting with "TRADING_MODE="
    And the file contains "LIVE_TRADING_ENABLED=true"
    And docker-compose.yml sets no LIVE_TRADING_ENABLED for any service

  @AC-11 @FR-5
  Scenario: The registration form offers paper or live
    Given the operator opens the broker-account registration form on /trader
    When the form is rendered
    Then it shows a mode control with the options "Paper" and "Live"
    And no option is preselected
    And submitting without choosing shows the error "Choose paper or live"

  @AC-12 @FR-5
  Scenario: Each listed account shows its own mode
    Given a live account "Alpaca live" and a paper account "Alpaca paper"
    When the operator opens the accounts list on /trader
    Then the row for "Alpaca live" shows the badge "Live" and the row for "Alpaca paper" shows the badge "Paper"

  @AC-13 @FR-6
  Scenario: The agent registers an account with an explicit mode
    Given an agent session for an operator
    When the manage_account tool registers "Agent paper" with mode paper
    Then list_accounts reports "Agent paper" with is_paper true

  @AC-14 @FR-7
  Scenario: A halted platform blocks a live order in staging
    Given a deployment with APPLICATION_ENV "staging", LIVE_TRADING_ENABLED "true" and platform.trading_state "HALTED"
    And a registered live account "Alpaca live"
    When an order for 1 share of "AAPL" is placed on "Alpaca live"
    Then the call fails with FailedPrecondition
    And no request is sent to a broker

  @AC-15 @FR-8
  Scenario: Existing accounts keep their mode across the upgrade
    Given the account "Alpaca homelab" stored with is_paper true before the upgrade
    When the upgraded services start
    Then list accounts reports "Alpaca homelab" with is_paper true

  @AC-16 @FR-9
  Scenario: No durable document still states the old rule
    Given the repository after this change
    When CLAUDE.md, docs/, services/*/CLAUDE.md, services/*/docs/, services/*/acceptance/, packages/proto/*/v1/*.proto and scripts/config-heal/catalog.tsv are searched for "derived from environment", "derived from the environment", "derived from the deployment environment", "owned by the deployment environment", "production = live", "environment-owned", "environment-derived", "environment-fixed", "deployment-fixed" and "paper-only dev invariant"
    Then no match states paper or live as a property of the environment
    And docs/roadmap/features/, docs/roadmap/ledger/ and docs/reports/ are excluded from the search as history

  @AC-17 @FR-10
  Scenario: The breaking changes are listed for the operator
    Given the repository after this change
    When the operator opens the feature's migration note
    Then it lists the retired key "trading.broker.paper", the removed variable "TRADING_MODE", the new variable "LIVE_TRADING_ENABLED", the changed RegisterBrokerAccount behaviour, the changed reconciliation behaviour, the staging approval thresholds 500 shares and 50000 notional, the platform.trading_state row left at "REDUCE_ONLY", the opportunity ranking weight and held state that count both modes, the strategy "taken" count that counts both modes, and the existing offline account "Smoke test 357" that stays paper, each with the action to take

  @AC-18 @FR-1
  Scenario: An offline account is registered with an explicit mode
    Given a deployment with LIVE_TRADING_ENABLED "true"
    When the operator registers an offline account "Schwab manual" with mode live
    Then the returned account has broker type "BROKER_TYPE_OFFLINE" and is_paper false

  @AC-19 @FR-12
  Scenario: An IBKR paper declaration with a paper account ID is accepted
    Given a deployment with APPLICATION_ENV "staging"
    When the operator registers an IBKR account with ibkr_account_id "DU1234567" and mode paper
    Then the returned account has is_paper true

  @AC-20 @FR-12
  Scenario: An IBKR declaration that contradicts the account ID is rejected
    Given a deployment with LIVE_TRADING_ENABLED "true"
    When the operator registers an IBKR account with ibkr_account_id "DU1234567" and mode live
    Then the call fails with InvalidArgument
    And the message names the account ID prefix "DU"
    And no broker_accounts row is created

  @AC-21 @FR-3
  Scenario: A partial fill on a live account is recorded as live
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a live account "Alpaca live" with a working order for 10 "AAPL"
    When the broker reports 4 shares filled
    Then the emitted fill event has trading_mode "TRADING_MODE_LIVE" and filled quantity 4

  @AC-22 @FR-3 @FR-5
  Scenario: Paper and live realized P&L are never summed
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a live offline account "Schwab manual" with realized P&L 100.00 and a paper offline account "Paper book" with realized P&L 250.00
    When the operator selects "Schwab manual" on /trader and opens the portfolio panel
    Then the realized P&L row reads 100.00
    And 350.00 is not shown

  @AC-23 @FR-6
  Scenario: The agent cannot register an account without a mode
    Given an agent session for an operator
    When the manage_account tool registers "Agent no mode" without a mode
    Then the tool returns an error naming the missing mode
    And list_accounts reports no account named "Agent no mode"

  @AC-24 @FR-11
  Scenario: Live registration is rejected where live trading is not enabled
    Given a deployment with LIVE_TRADING_ENABLED unset
    When the operator registers an Alpaca account "Alpaca live" with mode live
    Then the call fails with FailedPrecondition
    And no broker_accounts row named "Alpaca live" exists

  @AC-25 @FR-11
  Scenario: An existing live account cannot trade where live trading is not enabled
    Given a stored live account "Alpaca live" and a deployment started with LIVE_TRADING_ENABLED unset
    When an order for 1 share of "AAPL" is placed on "Alpaca live"
    Then the call fails with FailedPrecondition
    And no request is sent to "https://api.alpaca.markets"

  @AC-26 @FR-11
  Scenario: Paper trading works where live trading is not enabled
    Given a deployment with LIVE_TRADING_ENABLED unset and a registered paper account "Alpaca paper"
    When an order for 1 share of "AAPL" is placed on "Alpaca paper"
    Then the order is submitted to "https://paper-api.alpaca.markets"

  @AC-27 @FR-13
  Scenario: An unreachable account is halted alone and the platform state is untouched
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And platform.trading_state "ACTIVE", a paper account "Alpaca paper" and a live account "Alpaca live", neither halted
    When the reconciliation poller finds the broker of "Alpaca paper" unreachable on every tick for 10 ticks
    Then platform.trading_state is still "ACTIVE"
    And "Alpaca paper" is halted with halt source "HALT_SOURCE_RECONCILIATION"
    And a CRITICAL alert with category "halt" is emitted to the owner of "Alpaca paper"
    And "Alpaca live" is not halted

  @AC-28 @FR-13
  Scenario: A reconciliation mismatch halts only the affected account
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a live account "Alpaca live" and a paper account "Alpaca paper", neither halted
    When reconciliation finds a broker position on "Alpaca paper" that the platform does not know
    Then "Alpaca paper" is halted with halt source "HALT_SOURCE_RECONCILIATION"
    And "Alpaca live" is not halted
    And an order for 1 share of "AAPL" on "Alpaca live" is accepted

  @AC-29 @FR-5
  Scenario: The order ticket shows the mode of the account being traded
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And the live account "Alpaca live" is selected on /trader
    When the operator opens the order ticket and reaches the submit confirmation
    Then the ticket shows the badge "Live"
    And the confirmation text contains "Live" and "Alpaca live"

  @AC-30 @FR-7
  Scenario: A halted live account rejects orders
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a live account "Alpaca live" halted with reason "manual test"
    When an order for 1 share of "AAPL" is placed on "Alpaca live"
    Then the call fails with FailedPrecondition and the message contains "account is halted"

  @AC-31 @FR-7
  Scenario: A live order above the approval threshold waits for approval
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And trading.approval.require_above_qty 500 and a live account "Alpaca live"
    When an order for 501 shares of "AAPL" is placed on "Alpaca live"
    Then the order is stored pending approval
    And no request is sent to a broker

  @AC-32 @FR-5
  Scenario: The insights performance dashboard never mixes paper and live results
    Given a user with one live account and one paper account
    And 1 closed live position with realized P&L 100.00 and 1 closed paper position with realized P&L 250.00
    When the operator opens the /insights performance dashboard
    Then the mode control shows "Live" selected
    And total realized P&L reads 100.00 and total trades reads 1
    When the operator selects "Paper" on the mode control
    Then total realized P&L reads 250.00 and total trades reads 1
    And 350.00 is never shown

  @AC-33 @FR-6
  Scenario: The agent registers an offline account with an explicit mode
    Given an agent session for an operator
    When the manage_offline_account tool creates "Agent offline" with mode paper
    Then list_accounts reports "Agent offline" with is_paper true

  @AC-34 @FR-3
  Scenario: Offline position recompute stamps the account's mode
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a live offline account "Schwab manual" with a confirmed buy of 10 "MSFT" in a deployment with APPLICATION_ENV "staging"
    When the offline position recompute runs
    Then the position event for "MSFT" has trading_mode "TRADING_MODE_LIVE"

  @AC-35 @FR-5
  Scenario: The trader portfolio page keeps paper and live totals apart
    Given a live account with equity 1000.00, cash 400.00 and total P&L 50.00
    And a paper account with equity 100000.00, cash 60000.00 and total P&L 2500.00
    When the operator opens /trader/portfolio
    Then a "Live" group shows equity 1000.00, cash 400.00 and total P&L 50.00
    And a "Paper" group shows equity 100000.00, cash 60000.00 and total P&L 2500.00
    And none of 101000.00, 60400.00 or 2550.00 is shown

  @AC-36 @FR-13
  Scenario: One failed reconciliation tick halts nothing
    Given a paper account "Alpaca paper" that is not halted
    When the reconciliation poller finds its broker unreachable on exactly 1 tick and reachable on the next
    Then "Alpaca paper" is not halted
    And no alert with category "halt" is emitted

  @AC-37 @FR-2 @FR-12
  Scenario: A credential update cannot re-point an IBKR paper account at a live account ID
    Given a registered IBKR paper account "IBKR paper" with ibkr_account_id "DU1234567"
    When the operator updates its credentials with ibkr_account_id "U7654321"
    Then the call fails with InvalidArgument
    And the stored credentials of "IBKR paper" are unchanged

  @AC-38 @FR-12
  Scenario: An IBKR live declaration with a live account ID is accepted
    Given a deployment with LIVE_TRADING_ENABLED "true"
    When the operator registers an IBKR account with ibkr_account_id "U7654321" and mode live
    Then the returned account has is_paper false

  @AC-39 @FR-12
  Scenario: An IBKR paper declaration with a live account ID is rejected
    Given a deployment with APPLICATION_ENV "staging"
    When the operator registers an IBKR account with ibkr_account_id "U7654321" and mode paper
    Then the call fails with InvalidArgument
    And no broker_accounts row is created

  @AC-40 @FR-3
  Scenario: A full fill on a live account is recorded as live
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a live account "Alpaca live" with a working order for 10 "AAPL"
    When the broker reports all 10 shares filled
    Then the emitted fill event has trading_mode "TRADING_MODE_LIVE" and filled quantity 10
    And the stored order has status "ORDER_STATUS_FILLED" and trading_mode "TRADING_MODE_LIVE"

  @AC-41 @FR-3
  Scenario: A broker position sync stamps the account's mode
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a live account "Alpaca live" whose broker reports a position of 10 "AAPL" in a deployment with APPLICATION_ENV "staging"
    When the position sync runs
    Then the position event for "AAPL" has trading_mode "TRADING_MODE_LIVE"

  @AC-42 @FR-8
  Scenario: Existing orders and positions keep their mode across the upgrade
    Given an order and a position stored with trading_mode "TRADING_MODE_PAPER" before the upgrade
    When the upgraded services start and the order and the position are listed
    Then both are returned with trading_mode "TRADING_MODE_PAPER"

  @AC-43 @FR-11
  Scenario: Cancel is rejected on a live account where live trading is not enabled
    Given a stored live account "Alpaca live" with a working order and a deployment started with LIVE_TRADING_ENABLED unset
    When the operator cancels that order
    Then the call fails with FailedPrecondition and the message contains "live trading is not enabled"
    And no request is sent to "https://api.alpaca.markets"

  @AC-44 @FR-11
  Scenario: Live accounts stay readable where live trading is not enabled
    Given a stored live account "Alpaca live" with 2 stored orders and a deployment started with LIVE_TRADING_ENABLED unset
    When accounts and orders are listed
    Then "Alpaca live" is listed with is_paper false
    And its 2 orders are returned

  @AC-45 @FR-11
  Scenario: A live offline account accepts no order where live trading is not enabled
    Given a stored live offline account "Schwab manual" and a deployment started with LIVE_TRADING_ENABLED unset
    When an order for 10 "MSFT" is recorded on "Schwab manual"
    Then the call fails with FailedPrecondition
    And no order row is created

  @AC-46 @FR-5
  Scenario: The insights home totals keep paper and live apart
    Given a live account with equity 1000.00 and a paper account with equity 100000.00
    When the operator opens the /insights home page with "All Accounts" selected
    Then it shows a "Live" total equity of 1000.00 and a "Paper" total equity of 100000.00
    And no figure equal to 101000.00 is shown

  @AC-47 @FR-5
  Scenario: The insights performance dashboard opens on paper for a user with no live account
    Given a user whose only account is the paper account "Alpaca paper"
    When the operator opens the /insights performance dashboard
    Then the mode control shows "Paper" selected

  @AC-48 @FR-11
  Scenario: Credentials of a live account cannot be replaced where live trading is not enabled
    Given a stored live account "Alpaca live" and a deployment started with LIVE_TRADING_ENABLED unset
    When the operator updates the credentials of "Alpaca live"
    Then the call fails with FailedPrecondition
    And no request is sent to "https://api.alpaca.markets"

  @AC-49 @FR-11
  Scenario: A live account can be deregistered where live trading is not enabled
    Given a stored live account "Alpaca live" and a deployment started with LIVE_TRADING_ENABLED unset
    When the operator deregisters "Alpaca live"
    Then the call succeeds
    And list accounts no longer reports "Alpaca live" as active

  @AC-50 @FR-13
  Scenario: An account with rejected credentials is not halted as unreachable
    Given a paper account "Alpaca paper" with credential status "CREDENTIAL_STATUS_INVALID"
    And its broker rejects its credentials on every call
    When the reconciliation poller runs 10 ticks
    Then "Alpaca paper" is not halted

  @AC-51 @FR-13
  Scenario: The reconciliation poller can no longer write the platform trading state
    Given the config service after this change
    When a caller identified as "trading-reconciliation-poller" sets platform.trading_state to "REDUCE_ONLY"
    Then the call fails with PermissionDenied
    And platform.trading_state is unchanged

  @AC-52 @FR-11
  Scenario: Background work never reaches a live broker where live trading is not enabled
    Given a stored live account "Alpaca live" with a working order and an open bracket
    And a stored paper account "Alpaca paper"
    When the trading service boots with LIVE_TRADING_ENABLED unset and the fill poller, position sync, reconciliation poller, bracket watchdog and credential-health poller each run 2 cycles
    Then 0 requests reach "https://api.alpaca.markets"
    And at least 1 request reaches "https://paper-api.alpaca.markets"

  @AC-53 @FR-11
  Scenario: Replace and confirm are rejected on a live account where live trading is not enabled
    Given a stored live account "Alpaca live" with a working order, a stored live offline account "Schwab manual" with a recorded order, and a deployment started with LIVE_TRADING_ENABLED unset
    When the operator replaces the order on "Alpaca live" and confirms the order on "Schwab manual"
    Then both calls fail with FailedPrecondition and the message contains "live trading is not enabled"
    And neither stored order changes

  @AC-54 @FR-11
  Scenario: Snapshot and resume are rejected on a live account where live trading is not enabled
    Given a stored live offline account "Schwab manual", a stored halted live account "Alpaca live", and a deployment started with LIVE_TRADING_ENABLED unset
    When the operator snapshots positions on "Schwab manual" and resumes "Alpaca live"
    Then both calls fail with FailedPrecondition
    And "Alpaca live" is still halted

  @AC-55 @FR-13
  Scenario: A rate-limited account is not halted as unreachable
    Given a paper account "Alpaca paper" whose broker answers every reconciliation call with a rate-limit response for 10 ticks
    When the reconciliation poller runs those 10 ticks
    Then "Alpaca paper" is not halted

  @AC-56 @FR-5
  Scenario: Attribution never mixes paper and live results
    Given a user with one live account and one paper account
    And signal source "newsletter-a" has 1 closed live position with net P&L 100.00 and 1 closed paper position with net P&L 250.00
    When the operator opens /insights/attribution
    Then the mode control shows "Live" selected
    And the row for "newsletter-a" shows total P&L 100.00 and trade count 1
    When the operator selects "Paper" on the mode control
    Then the row for "newsletter-a" shows total P&L 250.00 and trade count 1
    And the copied CSV contains 250.00 and does not contain 350.00

  @AC-57 @FR-5
  Scenario: P&L patterns are computed from one mode only
    Given a user with closed "AAPL" positions: 1 live with realized P&L 100.00 and 1 paper with realized P&L -300.00, both with factor "rsi_14" present
    When the operator opens /insights/pnl-patterns for "AAPL" with "Live" selected
    Then factor "rsi_14" is listed as a positive factor with average P&L impact 100.00
    When the operator selects "Paper" on the mode control
    Then factor "rsi_14" is listed as a negative factor with average P&L impact -300.00

  @AC-58 @FR-5
  Scenario: Attribution and P&L patterns reject a request with no mode
    Given the analysis service after this change
    When GetAttribution is called with no trading mode and QueryPnLPatterns is called for "AAPL" with no trading mode
    Then both calls fail with InvalidArgument

  @AC-59 @FR-3
  Scenario: A portfolio read never returns one figure spanning both modes
    Given a user with a live account with total P&L 50.00 and a paper account with total P&L 2500.00
    When GetPnL is called for that user with no account and no trading mode
    Then the response does not contain a single total of 2550.00

  @AC-60 @FR-3
  Scenario: A portfolio read for one mode excludes the other mode's balances
    Given a user with a live account with day P&L 10.00 and total P&L 50.00 and a paper account with day P&L 300.00 and total P&L 2500.00
    When GetPortfolio is called for that user with trading mode "TRADING_MODE_LIVE" and no account
    Then the response has day P&L 10.00 and total P&L 50.00

  @AC-61 @FR-5
  Scenario: The trader pages list a live account's rows
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And the live account "Alpaca live" has 1 order for "AAPL" and 1 position of 10 "AAPL", and the paper account "Alpaca paper" has 1 position of 5 "MSFT"
    When the operator selects "Alpaca live" and opens /trader/orders and /trader/positions
    Then the orders page lists the "AAPL" order
    And the positions page lists "AAPL" with quantity 10 and does not list "MSFT"

  @AC-62 @FR-5
  Scenario: The account selector shows each account's mode
    Given a live account "Alpaca live" and a paper account "Alpaca paper"
    When the operator opens the account selector on /trader
    Then the option "Alpaca live" carries the badge "Live" and the option "Alpaca paper" carries the badge "Paper"

  @AC-63 @FR-5
  Scenario: With no account selected a trader page does not total both modes
    Given the account list request fails
    When the operator opens /trader/positions
    Then the page shows its error state
    And no positions request is sent with an unspecified trading mode

  @AC-64 @FR-14
  Scenario: A portfolio risk alert names the account and its mode
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a live account "Alpaca live" where "AAPL" is 60% of equity and the concentration limit is 25%
    When the portfolio risk check runs
    Then the emitted alert body contains "Alpaca live" and "live"

  @AC-65 @FR-14
  Scenario: An order approval alert names the account and its mode
    Given trading.approval.require_above_qty 500 and a paper account "Alpaca paper"
    When an order for 501 shares of "AAPL" is placed on "Alpaca paper"
    Then the emitted approval alert body contains "Alpaca paper" and "paper"
