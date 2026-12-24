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

  # Superseded in design by AC-120, 121, 122 (debate.md D-51); kept because scenario ids are append-only.
  @AC-5 @FR-3 @out-of-scope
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

  # Superseded in design by AC-66, 67, 70 (debate.md D-51); kept because scenario ids are append-only.
  @AC-10 @FR-4 @out-of-scope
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

  # Superseded in design by AC-74 (debate.md D-51); kept because scenario ids are append-only.
  @AC-27 @FR-13 @out-of-scope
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

  # Superseded in design by AC-96 (debate.md D-51); kept because scenario ids are append-only.
  @AC-32 @FR-5 @out-of-scope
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

  # Superseded in design by AC-75 (debate.md D-51); kept because scenario ids are append-only.
  @AC-36 @FR-13 @out-of-scope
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

  # Superseded in design by AC-80 (debate.md D-51); kept because scenario ids are append-only.
  @AC-50 @FR-13 @out-of-scope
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

  # Superseded in design by AC-81 (debate.md D-51); kept because scenario ids are append-only.
  @AC-55 @FR-13 @out-of-scope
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

  # Superseded in design by AC-97 (debate.md D-51); kept because scenario ids are append-only.
  @AC-57 @FR-5 @out-of-scope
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

  # Superseded in design by AC-98, 99 (debate.md D-51); kept because scenario ids are append-only.
  @AC-64 @FR-14 @out-of-scope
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

  # ---------------------------------------------------------------------------------------------
  # Added by the design phase (debate.md D-51, D-56, D-58, D-59). AC-66..AC-141: rounds 4-7;
  # AC-142..AC-160: rounds 8-9 (FR-18 edit link and stop guard, FR-19 account history).
  # ---------------------------------------------------------------------------------------------

  @AC-66 @FR-4 @FR-11
  Scenario: The release builder writes live trading off when nothing is set
    Given TARGET_ENV "staging" and LIVE_TRADING_ENABLED unset or empty in the deploy job
    When scripts/homelab-release-env.py builds the release .env
    Then it exits 0 and the file contains the line "LIVE_TRADING_ENABLED=false" exactly once
    And the file contains "APPLICATION_ENV=staging" and no line starting with "TRADING_MODE="

  @AC-67 @FR-11
  Scenario: The release builder writes live trading on when the variable is true
    Given TARGET_ENV "staging" and LIVE_TRADING_ENABLED "true" in the deploy job
    When scripts/homelab-release-env.py builds the release .env
    Then the file contains the line "LIVE_TRADING_ENABLED=true" exactly once

  @AC-68 @FR-11
  Scenario Outline: An unclear live-trading value stops the release
    Given LIVE_TRADING_ENABLED "<value>" in the deploy job
    When scripts/homelab-release-env.py builds the release .env
    Then it exits non-zero with an error naming "LIVE_TRADING_ENABLED"
    And neither the release .env nor its .tmp file exists

    Examples:
      | value |
      | 1     |
      | TRUE  |
      | yes   |

  @AC-69 @FR-11
  Scenario Outline: APP_ENV cannot turn live trading on
    Given APP_ENV contains the line "<line>" and LIVE_TRADING_ENABLED is unset in the deploy job
    When scripts/homelab-release-env.py builds the release .env
    Then the only LIVE_TRADING_ENABLED line in the file is "LIVE_TRADING_ENABLED=false"

    Examples:
      | line                             |
      | LIVE_TRADING_ENABLED=true        |
      | export LIVE_TRADING_ENABLED=true |
      | LIVE_TRADING_ENABLED: true       |

  @AC-70 @FR-4 @FR-11
  Scenario: Only the trading service receives the live-trading switch
    Given a staging release .env with LIVE_TRADING_ENABLED "true"
    When scripts/homelab-render-check.sh renders deploy/homelab/compose.yml
    Then xstockstrat-trading has LIVE_TRADING_ENABLED "true" and no other service has that variable
    And no service has TRADING_MODE and docker-compose.yml names neither variable
    When the rendered trading value is changed to "yes" or the variable is added to xstockstrat-ui
    Then render-assert.jq reports "live-trading:xstockstrat-trading" or "live-trading:xstockstrat-ui"

  @AC-71 @FR-11
  Scenario: The deploy refuses a build that has no live-trading switch
    Given a commit whose services/xstockstrat-trading/internal/config/config.go does not read LIVE_TRADING_ENABLED
    When the deploy guard checks that commit
    Then it exits non-zero and the error names the commit and "LIVE_TRADING_ENABLED"
    And the result is the same with LIVE_TRADING_ENABLED unset, "false" and "true" in the job

  @AC-72 @FR-11
  Scenario: The deploy accepts a build that has the switch
    Given the repository's own current commit
    When the deploy guard checks it
    Then it exits 0

  @AC-73 @FR-11
  Scenario: The production branch rule still answers first
    Given the workflow file .github/workflows/deploy-homelab.yml
    When its step "Validate the image tag (production only from main)" is read
    Then the guard call comes after the "production deploys run only from main" check
    And before "SRC_SHA=" is written to GITHUB_ENV, and before the step that checks out the images' own commit

  @AC-74 @FR-13
  Scenario: An account whose broker stays unreachable is blocked alone
    Given a deployment with LIVE_TRADING_ENABLED "true" and reconciliation.unreachable_ticks 10
    And platform.trading_state "ACTIVE", a paper account "Alpaca paper" and a live account "Alpaca live"
    When every reconciliation read of "Alpaca paper" fails with HTTP 503 for 10 ticks
    Then after tick 9 an order for 1 share of "AAPL" on "Alpaca paper" is accepted
    And after tick 10 such an order fails with FailedPrecondition and the message contains "Alpaca paper (paper)" and "when the broker answers and the reconciliation check passes"
    And exactly 1 CRITICAL alert "Broker unreachable: Alpaca paper (paper)" with category "broker_connectivity" is sent to the owner
    And no further alert is sent by tick 20
    And "Alpaca paper" is not halted, an order on "Alpaca live" is accepted and platform.trading_state is still "ACTIVE"

  @AC-75 @FR-13
  Scenario: Failures that are not consecutive do not block
    Given a paper account "Alpaca paper" and reconciliation.unreachable_ticks 10
    When its broker fails for 9 ticks, answers on tick 10 and fails again for 9 ticks
    Then an order for 1 share of "AAPL" on "Alpaca paper" is accepted
    And no alert with category "broker_connectivity" is sent

  @AC-76 @FR-13
  Scenario: The block lifts by itself on the first clean tick
    Given "Alpaca paper" is blocked because its broker was unreachable
    When its broker answers both reads on the next tick and no mismatch is found
    Then exactly 1 WARNING alert "Broker reachable again: Alpaca paper (paper)" is sent to the owner
    And an order for 1 share of "AAPL" on "Alpaca paper" is accepted without ResumeAccount being called

  @AC-77 @FR-13
  Scenario: A blocked account can still be de-risked
    Given "Alpaca paper" is blocked with a working order for 10 "AAPL"
    When the operator replaces the order with quantity 12 and then cancels it
    Then the replace fails with FailedPrecondition and the stored quantity is still 10
    And the cancel request reaches the broker and the order becomes "ORDER_STATUS_CANCELED"
    And an emergency flatten on "Alpaca paper" is submitted to the broker

  @AC-78 @FR-13
  Scenario: A mismatch found on recovery keeps the account closed
    Given "Alpaca paper" is blocked and reconciliation.grace_ticks is 1
    When its broker answers on two consecutive ticks and reports 5 "TSLA" the platform does not know
    Then after the first of those ticks an order still fails as "broker unreachable"
    And after the second "Alpaca paper" is halted with halt source "HALT_SOURCE_RECONCILIATION"
    And no "Broker reachable again" alert is sent

  @AC-79 @FR-13
  Scenario: A failed read inside the platform neither blocks nor unblocks
    Given one paper account with 9 consecutive broker failures and a second paper account already blocked
    When on the next tick both brokers answer both reads and the platform position read fails for both
    Then the first account's run restarts at 0: 9 further broker failures do not block it
    And the second account is still blocked and no "Broker reachable again" alert is sent

  @AC-80 @FR-13
  Scenario Outline: Rejected credentials do not count toward the block
    Given a paper <broker> account whose broker answers every read with HTTP <status>
    When the reconciliation poller runs 10 ticks
    Then the account is neither halted nor blocked and no "broker_connectivity" alert is sent

    Examples:
      | broker | status |
      | Alpaca | 401    |
      | Alpaca | 403    |
      | IBKR   | 401    |

  @AC-81 @FR-13
  Scenario Outline: Rate-limit refusals do not count toward the block
    Given a paper <broker> account that answers <call> with HTTP 429
    When the reconciliation poller runs 10 ticks
    Then the account is neither halted nor blocked and no "broker_connectivity" alert is sent

    Examples:
      | broker | call                               |
      | Alpaca | ListOrders                         |
      | Alpaca | GetPositions                       |
      | IBKR   | the Live Session Token handshake   |
      | IBKR   | ListOrders                         |
      | IBKR   | GetPositions                       |

  @AC-82 @FR-13
  Scenario: Every account response reports the block
    Given "Alpaca paper" is blocked and not halted
    When the owner lists accounts, updates the credentials of "Alpaca paper", and an admin resumes it
    Then all three responses report "Alpaca paper" with broker_unreachable true and halted false
    And "Alpaca paper" is still blocked

  @AC-83 @FR-13
  Scenario: A halted account is not also reported as blocked
    Given "Alpaca paper" is blocked
    When it is halted for a reconciliation mismatch
    Then list accounts reports halted true and broker_unreachable false
    And an order on it fails with a message containing "account is halted"

  @AC-84 @FR-13
  Scenario: A restart clears the block until the run builds again
    Given "Alpaca paper" is blocked and its broker is still unreachable
    When the trading service restarts and runs 10 reconciliation ticks
    Then list accounts reports broker_unreachable false after tick 9 and true after tick 10

  @AC-85 @FR-13
  Scenario: The UI marks a blocked account without offering Resume
    Given an admin and an account "Alpaca paper" with broker_unreachable true and halted false
    When the admin opens the accounts list and the account selector on /trader
    Then both show the badge "Broker unreachable" for "Alpaca paper"
    And its row has no Resume action

  @AC-86 @FR-13
  Scenario: The Exposure page does not call a blocked account healthy
    Given the selected account "Alpaca paper" has broker_unreachable true
    When the operator opens /trader/positions
    Then the "last reconciled" line is not shown

  @AC-87 @FR-13
  Scenario: The UI picks up the block without a reload
    Given /trader is open with "Alpaca paper" selected among 2 accounts and no block
    When the server starts reporting broker_unreachable true for it and 35 seconds pass
    Then the badge "Broker unreachable" appears without a page load
    And "Alpaca paper" is still the selected account

  @AC-88 @FR-6 @FR-13
  Scenario: The agent reports the block
    Given ListBrokerAccounts returns "Alpaca paper" with broker_unreachable true
    When the caller uses list_accounts
    Then the account "Alpaca paper" has "broker_unreachable" true

  @AC-89 @FR-5
  Scenario Outline: A live broker order is sent once, after Confirm
    Given the live account "Alpaca live" is selected on <ticket> and live trading is enabled
    When the operator submits a market buy of "AAPL" with the quantity <typed>
    Then a dialog "Place live order?" shows "Live", "Alpaca live", "Buy", "AAPL" and <shown>, and 0 PlaceOrder requests are sent
    When the operator double-clicks Confirm
    Then exactly 1 PlaceOrder request is sent, with trading_mode "TRADING_MODE_LIVE"

    Examples:
      | ticket                               | typed      | shown                 |
      | /trader                              | 3          | "3"                   |
      | a signal ticket with confidence 0.80 | left blank | "auto-sized quantity" |

  @AC-90 @FR-5
  Scenario: Canceling the live dialog sends nothing
    Given the dialog "Place live order?" is open for 3 "AAPL"
    When the operator clicks Cancel
    Then 0 PlaceOrder requests are sent and the ticket still shows quantity 3

  @AC-91 @FR-5
  Scenario Outline: Orders that cannot spend real money need no dialog
    Given the selected account is a <account>
    When the operator submits a buy of 3 "AAPL"
    Then no dialog opens and exactly 1 PlaceOrder request is sent with trading_mode "<mode>"

    Examples:
      | account              | mode               |
      | paper Alpaca account | TRADING_MODE_PAPER |
      | live offline account | TRADING_MODE_LIVE  |

  @AC-92 @FR-5
  Scenario: No order can be sent while the selected account is not known
    Given an account ID is selected that is not in the loaded accounts list
    When the operator opens the order ticket and enters 3 "AAPL"
    Then the submit button is disabled and 0 PlaceOrder requests are sent

  @AC-93 @FR-5 @FR-11
  Scenario: With live trading off, live accounts are read-only on screen
    Given an admin, live_trading_enabled false, a stored live account "Alpaca live" that is not halted and a halted live account "Halted live"
    When the admin opens the registration form, both account rows and the ticket for "Alpaca live"
    Then "Live" is visible, disabled and says "Live trading is not enabled on this deployment"
    And the ticket's submit and both rows' "Edit keys" are disabled and "Remove" is enabled
    And "Halted live" shows a disabled "Resume" and "Alpaca live" shows none
    And the stored orders of "Alpaca live" are listed

  @AC-94 @FR-5 @FR-11
  Scenario: An unknown switch state is treated as off
    Given GetTradingEnvironment fails and the accounts list loads with a paper account "Alpaca paper"
    When the operator opens the registration form and the order ticket for "Alpaca paper"
    Then the "Live" option is disabled
    And the ticket for "Alpaca paper" can be submitted

  @AC-95 @FR-5
  Scenario Outline: The insights pages do not guess a mode without the accounts list
    Given the accounts list request fails
    When the operator opens <page>
    Then neither "Paper" nor "Live" is selected and 0 result requests are sent
    When the operator selects "Paper"
    Then the page shows results for paper

    Examples:
      | page                  |
      | /insights/performance |
      | /insights/attribution |
      | /insights/pnl-patterns |

  @AC-96 @FR-5
  Scenario: The performance dashboard shows one mode at a time
    Given a user with one active live account and one paper account
    And 1 closed live position with realized P&L 100.00 and 501 closed paper positions whose realized P&L sums to 250.00
    When the operator opens the /insights performance dashboard
    Then the mode control shows "Live" selected, total realized P&L reads "$100" and total trades reads 1
    When the operator selects "Paper"
    Then total realized P&L reads "$250" and total trades reads 501
    And "$350" is never shown

  @AC-97 @FR-5
  Scenario: P&L patterns are computed from one mode only
    Given analysis.patterns.min_sample_count is 1
    And 1 closed live "AAPL" position with realized P&L 100.00 and 1 closed paper "AAPL" position with realized P&L -300.00, both with factor "rsi_14"
    When QueryPnLPatterns is called for "AAPL" with trading mode LIVE and then with PAPER
    Then the LIVE answer lists "rsi_14" as positive with average impact 100.00 and sample count 1
    And the PAPER answer lists "rsi_14" as negative with average impact -300.00 and sample count 1

  @AC-98 @FR-14
  Scenario: The drawdown alert names the account and its mode
    Given portfolio.risk.max_drawdown_pct 0.10 and live account "acct-live-1" with peak equity 10000.00 and current equity 8500.00
    When the portfolio risk check runs
    Then the alert body is "drawdown limit breach: account acct-live-1 (live) at 15.0% (peak 10000.00, current 8500.00)"

  @AC-99 @FR-14
  Scenario: The concentration alert names the mode and the accounts holding the symbol
    Given portfolio.risk.concentration_limit_pct 0.25
    And live account "acct-live-1" holds "AAPL" worth 600.00, "MSFT" worth 200.00 and "TSLA" worth 200.00
    And paper account "acct-paper-1" holds "AAPL" worth 100000.00
    When the portfolio risk check runs for live
    Then the only alert body is "concentration limit breach: AAPL at 60.0% of live holdings (accounts: acct-live-1)"

  @AC-100 @FR-14
  Scenario: Halt and resume alerts name the account and its mode
    Given a live account "Alpaca live" with LIVE_TRADING_ENABLED "true"
    When it is halted for a reconciliation mismatch and an admin then resumes it
    Then every halt, mismatch and resume alert text contains "Alpaca live (live)"

  @AC-101 @FR-13
  Scenario: A rate-limited IBKR flatten halts first and stays halted even if a retry closes the position
    Given an IBKR paper account with order.max_retries 3 whose handshake answers HTTP 429 once and then succeeds
    When the emergency flatten of 10 "AAPL" runs
    Then the account is halted, with exactly 1 CRITICAL halt alert, before the second attempt
    And the first attempt is stored REJECTED and the second has a different client order ID and is accepted
    And the account is still halted afterwards

  @AC-102 @FR-13
  Scenario: A rate-limited IBKR flatten gives up after the first attempt plus order.max_retries retries
    Given an IBKR paper account with order.max_retries 3 whose handshake always answers HTTP 429
    When the emergency flatten of 10 "AAPL" runs
    Then exactly 4 flatten orders with 4 different client order IDs are stored REJECTED
    And no order POST reaches the broker, the account is halted and exactly 1 CRITICAL halt alert is sent

  @AC-103 @FR-13
  Scenario: A rate-limited IBKR cancel leaves the order alone and can be retried
    Given an IBKR paper account with a working order whose handshake answers HTTP 429 once and then succeeds
    When the operator cancels the order twice
    Then the first cancel fails with a message containing "refused by the broker rate limit; the order is unchanged"
    And the second cancel reaches the broker and the order becomes "ORDER_STATUS_CANCELED"

  @AC-104 @FR-3
  Scenario: A read without a mode is answered when only one mode exists
    Given a user whose only account is a paper account with total P&L 2500.00
    When GetPortfolio is called with no account and no trading mode
    Then it succeeds with total P&L 2500.00

  @AC-105 @FR-3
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

  @AC-106 @FR-3
  Scenario: Asking for someone else's account still reveals nothing
    Given an account "acct-other" owned by user "u-2"
    When user "u-1" calls GetPortfolio with account "acct-other" and trading mode LIVE
    Then the call succeeds with no positions and total P&L 0.00

  @AC-107 @FR-11
  Scenario: The fill poller is quiet about a switched-off live account
    Given a live account with 3 working orders, one paper account and LIVE_TRADING_ENABLED unset
    When the fill poller runs 5 ticks
    Then at most 1 log record names the live account and no WARN names any of its 3 orders
    And no account lookup in the database is made for those orders

  @AC-108 @FR-11
  Scenario: The bracket watchdog does not spin on a switched-off live account
    Given a live account with 1 bracket past risk.max_unprotected_seconds and LIVE_TRADING_ENABLED unset
    When the bracket watchdog runs 5 ticks
    Then no flatten order is stored, the account is not halted and at most 1 log record names it

  @AC-109 @FR-10
  Scenario: The operator note covers turning live on, turning it off and rolling back
    Given the repository after this change
    When the operator opens docs/runbooks/live-paper-accounts-rollout.md
    Then besides every item of @AC-17 it states each of these:
      | item |
      | the first release has live trading off; turn it on by setting LIVE_TRADING_ENABLED on the GitHub "staging" environment, never at repository level, and re-running the deploy |
      | set platform.trading_state to "ACTIVE" before the first live order |
      | reload open browser tabs before registering a live account |
      | live registration, key updates, orders and order changes need the trader or admin role, also for offline accounts registered as live; cancel and remove do not |
      | registering a live account, also an offline one, alerts its owner |
      | finished Alpaca orders from before the registration are ignored |
      | an older Alpaca order that is still working halts the account: cancel it at Alpaca before you register, or cancel it and ask an admin to resume |
      | positions held at registration are taken over as they are and have no stop from xstockstrat |
      | register an account that already has history while the US market is closed: cancel every open order at Alpaca, register, check positions and cash, then place protective stops in xstockstrat as GTC stop orders of whole shares, at most 500 per order, never Trailing Stop |
      | if the first position sync fails the account may halt once: resume it after the next sync, about five minutes later |
      | an IBKR account with orders placed outside xstockstrat still halts |
      | an order placed or edited at the broker's own site is unknown to xstockstrat and halts the account again after each resume: place and edit in xstockstrat |
      | an unfilled auto-sized market or limit order, and any partly filled order, cannot be edited at Alpaca: cancel it and place a new order |
      | an edit sent within seconds of a partial fill may record a wrong filled quantity: compare with Alpaca |
      | after an edit that ended in an error, check the order at Alpaca; press Cancel only if you want it gone: the first press cancels it, or links it to the changed order and asks you to cancel again |
      | changing an order back to values it had before may not reach the broker: check it there |
      | if the account halts because a rejected edit's original order filled, or the keys were wrong at registration: cancel every working order of the account in xstockstrat, remove the account, register it again, then place the stops again |
      | to turn live off: set platform.trading_state to "REDUCE_ONLY" (this also stops new paper entries), resume any halted live account, cancel working orders in xstockstrat and bracket legs at the broker, flatten while live is still on, set the variable to "false", deploy, confirm the boot log reads off, then set trading_state back to "ACTIVE" |
      | a failed deploy puts the previous release back, with that release's switch value |
      | before a revert of this feature: cancel, flatten and deregister every live account |
      | a pre-port or pre-feature commit cannot be deployed by hand |
      | the staging environment accepts deployments only from main-dev; the guard lives in the workflow file |
      | after a restart, or when live is turned back on, a bracket that expired without protection halts its account and alerts the owner; no order is sent |
      | after such a halt: check the position at the broker, ask an admin to resume the account, then close or protect the position through xstockstrat; the halt can also occur when nothing is held |
      | a stop or take-profit still working at the broker can block the closing order or fire after it, and xstockstrat cannot cancel it: cancel it there just before you close the position, and sell at once, because the account may halt again within two minutes |
      | do not cancel a filled entry order in xstockstrat |
      | an order over 500 shares or a limit order over $50,000, also a closing one, waits for an approval nobody can give: split it |
      | a blocked account reopens by itself; a halted one needs an admin |
      | a trading restart during an outage forgets the block: a second alert, or no "reachable again" alert |
      | the "DU" check is only a mislabel guard; the mode of an IBKR account is not verified |
      | exit-cooldown entry times combine paper and live fills of a symbol |
      | the last balance of a deregistered live account stays in the Live totals |

  @AC-110 @FR-6
  Scenario: The offline tool cannot place a broker order
    Given the caller owns a live Alpaca account "acct-7" and an offline account "acct-9"
    When they call manage_offline_account with operation "record_order" for "acct-7", then for "acct-9", buying 1 "AAPL"
    Then the first call raises an error naming "acct-7" and "offline" and no PlaceOrder call is made for it
    And the second call makes exactly 1 PlaceOrder call for "acct-9"

  @AC-111 @FR-5
  Scenario: A portfolio of unknown mode joins neither group
    Given a live portfolio with equity 1000.00, a paper portfolio with equity 100000.00 and one with equity 7.00 and no trading mode
    When the operator opens /trader/portfolio
    Then the "Live" group shows $1,000.00, the "Paper" group $100,000.00 and a "Mode unknown" group $7.00

  @AC-112 @FR-2
  Scenario: Credentials of a deregistered account cannot be replaced
    Given a deregistered paper account "Old paper"
    When its owner updates its credentials
    Then the call fails with NotFound, no broker is contacted and "Old paper" cannot receive an order

  @AC-113 @FR-3
  Scenario: An order without an account never falls onto a live account by default
    Given a user whose only account is the live account "Alpaca live" and LIVE_TRADING_ENABLED "true"
    When an order for 1 share of "AAPL" is placed with no account_id and no trading_mode
    Then the call fails with InvalidArgument "account_id is required" and no request is sent to a broker

  @AC-114 @FR-3
  Scenario: A portfolio read whose mode contradicts its account is rejected
    Given a paper account "acct-paper-1" owned by "u-1" with a stored balance
    When "u-1" calls GetPortfolio with account "acct-paper-1" and trading mode LIVE
    Then the call fails with InvalidArgument

  @AC-115 @FR-15
  Scenario Outline: Live actions need the trading scope
    Given a deployment with LIVE_TRADING_ENABLED "true" and a caller with access scope 1
    And the caller owns the live account "Alpaca live" with a working order for 10 "AAPL" and the live offline account "Live book"
    When the caller <action>
    Then the call fails with PermissionDenied and the message contains "trading scope required for a live account"
    And no row changes and no request is sent to a broker

    Examples:
      | action                                                                          |
      | registers an Alpaca account "Second live" with mode live                        |
      | registers an offline account "Second book" with mode live                       |
      | updates the credentials of "Alpaca live"                                        |
      | places an order for 1 "AAPL" on "Alpaca live" with trading_mode TRADING_MODE_LIVE |
      | records an order for 1 "AAPL" on "Live book" with no trading_mode               |
      | replaces the working order with quantity 12                                     |

  @AC-116 @FR-15
  Scenario: Reducing risk and paper trading need no trading scope
    Given the same caller, who also owns the paper account "Alpaca paper"
    When the caller cancels the order on "Alpaca live", deregisters "Alpaca live" and orders 1 "AAPL" on "Alpaca paper"
    Then all three calls succeed

  @AC-117 @FR-15
  Scenario: The role is checked before the live switch
    Given LIVE_TRADING_ENABLED unset and a caller with access scope 1
    When the caller registers an account with mode live
    Then the call fails with PermissionDenied and the message does not mention the deployment

  @AC-118 @FR-6 @FR-15
  Scenario: A read-only agent session gets a clear refusal
    Given a trader's agent session that was granted only "xstockstrat.read"
    When manage_account registers "Agent live" with mode live
    Then RegisterBrokerAccount is called with x-access-scope "1"
    And the tool raises an error containing "PERMISSION_DENIED" and "trading scope required"

  @AC-119 @FR-5 @FR-15
  Scenario Outline: Live controls are disabled for a user who may not trade
    Given live trading is enabled, a stored live account "Alpaca live" with a working order, and <session>
    When the user opens the registration form, the row of "Alpaca live", its ticket and its order's edit sheet
    Then "Live", "Edit keys", the ticket submit and "Save changes" are disabled with "Your role cannot trade live accounts"
    And "Remove" and the order's "Cancel" are enabled

    Examples:
      | session                      |
      | a user whose role is viewer  |
      | /api/auth/me answers HTTP 500 |

  @AC-120 @FR-3
  Scenario: A live order that says it is live is sent and stored as live
    Given APPLICATION_ENV "staging", LIVE_TRADING_ENABLED "true" and a live account "Alpaca live"
    When an order for 1 share of "AAPL" is placed on it with trading_mode "TRADING_MODE_LIVE"
    Then it is submitted to "https://api.alpaca.markets" and stored with trading_mode "TRADING_MODE_LIVE"

  @AC-121 @FR-3
  Scenario: A live order that does not state its mode is refused
    Given LIVE_TRADING_ENABLED "true" and a live account "Alpaca live"
    When an order for 1 share of "AAPL" is placed on it with no trading_mode
    Then the call fails with InvalidArgument and the message contains "TRADING_MODE_LIVE is required"
    And no order row and no order_intents row is written and no request is sent to a broker

  @AC-122 @FR-3
  Scenario Outline: Paper and offline orders may omit the mode
    Given LIVE_TRADING_ENABLED "true", a caller with the trading scope and a <account>
    When an order for 1 share of "AAPL" is placed on it with no trading_mode
    Then the stored order has trading_mode "<mode>"

    Examples:
      | account              | mode               |
      | paper Alpaca account | TRADING_MODE_PAPER |
      | live offline account | TRADING_MODE_LIVE  |

  @AC-123 @FR-5
  Scenario: The edit sheet names the account and its mode
    Given a working order on the paper account "Alpaca paper", one on the live account "Alpaca live" and a live one on account "acct-gone" that is not in the accounts list
    When the operator opens the edit sheet of each
    Then they show "Alpaca paper" with "Paper", "Alpaca live" with "Live" and "acct-gone" with "Live"

  @AC-124 @FR-5
  Scenario: A live order edit is sent once, after Confirm
    Given live trading is enabled and "Alpaca live" has a working buy of 10 "AAPL"
    When the operator enters quantity 100 and clicks "Save changes"
    Then a dialog "Change live order?" shows "Live", "Alpaca live", "AAPL" and quantity 10 to 100, and 0 ReplaceOrder requests are sent
    When the operator clicks Cancel
    Then 0 ReplaceOrder requests are sent and the sheet still shows quantity 100
    When the operator saves again and double-clicks Confirm
    Then exactly 1 ReplaceOrder request with qty 100 is sent

  @AC-125 @FR-5
  Scenario Outline: Edits that cannot spend real money need no dialog
    Given a working order on a <account>
    When the operator enters quantity 12 and clicks "Save changes"
    Then no dialog opens and exactly 1 ReplaceOrder request is sent

    Examples:
      | account              |
      | paper Alpaca account |
      | live offline account |

  @AC-126 @FR-5
  Scenario: Values typed for one order never reach another
    Given the operator typed quantity 100 in the edit sheet of a paper order and closed it
    When the operator opens the edit sheet of a live order
    Then its quantity field is empty

  @AC-127 @FR-5 @FR-11
  Scenario: A live order cannot be edited while live trading is off
    Given live trading is off and "Alpaca live" has a stored working order
    When the operator opens its edit sheet
    Then "Save changes" is disabled with "Live trading is not enabled on this deployment"

  @AC-128 @FR-16
  Scenario Outline: After a restart an expired bracket halts the account and sends no order
    Given LIVE_TRADING_ENABLED "true", the <mode> account "<name>" owned by "u-1" and an expired bracket for entry order "ord-1"
    And the trading service has restarted, so "ord-1" is not in memory
    When the bracket watchdog runs 1 tick
    Then no call reaches the broker
    And "<name>" is halted with halt source "HALT_SOURCE_BRACKET_PROTECTION"
    And exactly 1 CRITICAL alert "Account halted: <name> (<mode>)" is sent to "u-1"
    And its body contains "ord-1", "No order was sent", "may be unprotected", "resume the account" and "cancel it there"
    And no other account is halted

    Examples:
      | mode  | name         |
      | paper | Alpaca paper |
      | live  | Alpaca live  |

  @AC-129 @FR-16
  Scenario: The bracket halts the account once, and a resume lasts
    Given "Alpaca paper" was halted for the expired bracket of "ord-1" after a restart
    When the watchdog runs 5 more ticks, an admin resumes "Alpaca paper" and the watchdog runs 5 more ticks
    Then "Alpaca paper" is not halted and still exactly 1 CRITICAL alert was sent
    And the bracket of "ord-1" is FAILED with a fail reason naming "ord-1" and its stored leg ids are unchanged

  @AC-130 @FR-16
  Scenario: An already halted account still reports the bracket
    Given "Alpaca paper" is already halted for a reconciliation mismatch and has the expired bracket of "ord-1" after a restart
    When the bracket watchdog runs 5 ticks
    Then exactly 1 CRITICAL alert is sent, "Bracket protection expired: Alpaca paper (paper)", and its body contains "ord-1"
    And the halt reason and halt source of the mismatch are unchanged

  @AC-131 @FR-16
  Scenario: Two expired brackets on one account are both reported
    Given "Alpaca paper" has expired brackets for "ord-1" and "ord-2" after a restart
    When the bracket watchdog runs 5 ticks
    Then "Alpaca paper" is halted, exactly 1 alert has category "halt" and exactly 1 has category "bracket"
    And "ord-1" and "ord-2" are each named by exactly 1 alert

  @AC-132 @FR-16
  Scenario: A failed bracket write is retried without an alert storm
    Given the expired bracket of "ord-1" after a restart and a bracket table that rejects the first 5 writes
    When the bracket watchdog runs 10 ticks, each finished before the next starts
    Then "Alpaca paper" is halted from tick 1
    And exactly 1 "halt" alert was sent by tick 5, and exactly 1 "halt" and 1 "bracket" alert by tick 10
    And no order reaches the broker and the bracket is FAILED

  @AC-133 @FR-11 @FR-16
  Scenario: Turning live back on halts an account whose bracket expired meanwhile
    Given the live account "Alpaca live" with an expired bracket for "ord-1" and LIVE_TRADING_ENABLED unset
    When the bracket watchdog runs 5 ticks
    Then "Alpaca live" is not halted and no alert is sent
    When the service restarts with LIVE_TRADING_ENABLED "true" and the watchdog runs 1 tick
    Then no order reaches the broker, "Alpaca live" is halted and exactly 1 CRITICAL alert names "Alpaca live (live)" and "ord-1"

  @AC-134 @FR-17
  Scenario Outline: Registering a live account leaves a record and tells the owner
    Given LIVE_TRADING_ENABLED "true"
    When user "u-1" registers a <broker> account "Real money" with mode live
    Then exactly 1 "account.live_registered" event is written on that account's stream with user_id "u-1" and no credential value
    And exactly 1 WARNING alert "Live account registered: Real money (live)" is sent to "u-1"

    Examples:
      | broker  |
      | Alpaca  |
      | offline |

  @AC-135 @FR-17
  Scenario: Other account changes leave no such record
    When "u-1" registers a paper account and updates the credentials of the live account "Real money"
    Then no "account.live_registered" event and no "Live account registered" alert is emitted

  @AC-136 @FR-17
  Scenario: A ledger or notify outage does not fail the registration
    Given the ledger and notify services are unreachable
    When "u-1" registers a live account
    Then the call succeeds and the account is listed

  @AC-137 @FR-5
  Scenario: Retrying a failed live order keeps its identity
    Given the first confirmed PlaceOrder request for 3 "AAPL" failed
    When the operator submits and confirms the same ticket again
    Then the second request carries the same client_order_id as the first

  @AC-138 @FR-11
  Scenario: Live keys are not decrypted while live trading is off
    Given a stored live account "Alpaca live" whose credentials cannot be decrypted and LIVE_TRADING_ENABLED unset
    When the trading service starts
    Then "Alpaca live" is listed and an order on it fails with FailedPrecondition containing "live trading is not enabled"

  @AC-139 @FR-5
  Scenario: The ticket is disabled for a removed account
    Given the selected account "Old paper" is listed but not active
    When the operator enters 3 "AAPL"
    Then the submit button is disabled

  @AC-140 @FR-11
  Scenario: A repository-wide live-trading variable stops every deploy
    Given the "validate" job of .github/workflows/deploy-homelab.yml, which declares no environment
    When LIVE_TRADING_ENABLED resolves to "true" or "false" there
    Then the job fails with an error naming "LIVE_TRADING_ENABLED" and "environment", and the deploy job does not start

  @AC-141 @FR-6
  Scenario Outline: The offline tool refuses when it cannot prove the account is offline
    Given <condition>
    When manage_offline_account records an order on "acct-x"
    Then the tool raises an error and no PlaceOrder call is made

    Examples:
      | condition                          |
      | ListBrokerAccounts fails           |
      | "acct-x" is not among the accounts |

  @AC-142 @FR-18
  Scenario: An edited Alpaca order is tracked under its new broker id
    Given order "ord-1" is NEW on an Alpaca account with broker order id "b-1", quantity 10 and limit price 100.00
    When its owner changes the quantity to 7 and Alpaca answers with order id "b-2"
    Then "ord-1" has broker order id "b-2" and quantity 7
    And the stored result of the edit carries broker order id "b-2"
    And the order.replaced event carries broker_order_id "b-2" and previous_broker_order_id "b-1"
    And the next fill poll reads "b-2" and a cancel is sent for "b-2"

  @AC-143 @FR-18
  Scenario Outline: The order an edit replaced does not halt the account
    Given "ord-1" is tracked as "b-2" after an edit of "b-1"
    And Alpaca lists "b-1" as "<status>" and "b-2" as "new"
    When reconciliation runs 3 times
    Then the account is not halted and no reconciliation.mismatch_found event is emitted
    Examples:
      | status          |
      | replaced        |
      | pending_replace |

  @AC-144 @FR-18
  Scenario: Edited values survive a restart
    Given "ord-1" was placed with quantity 10, limit price 100.00 and time in force DAY
    And it was edited to quantity 7, limit price 99.50 and time in force GTC as broker order "b-2"
    When the trading service restarts and loads its open orders
    Then "ord-1" has quantity 7, limit price 99.50, time in force GTC and broker order id "b-2"

  @AC-145 @FR-18
  Scenario: Cancel links to an edit whose answer was lost, then cancels it
    Given the edit of "ord-1" (broker order "b-1") from quantity 10 to 7 timed out
    And Alpaca refuses to cancel "b-1", reports it as "replaced" by "b-2", and reports "b-2" as "new" with quantity 7
    When its owner cancels "ord-1"
    Then the answer is Unavailable with "cancel again"
    And "ord-1" has broker order id "b-2" and quantity 7, is still NEW, and no cancel was sent for "b-2"
    When its owner cancels "ord-1" again
    Then a cancel is sent for "b-2" and "ord-1" is CANCELED

  @AC-146 @FR-18
  Scenario Outline: An edit xstockstrat cannot follow safely is refused
    Given a "<type>" order "ord-1" is <state> on a "<mode>" Alpaca account with stop price <stop>
    When its owner changes the quantity to 7
    Then the edit is refused with FailedPrecondition and "cancel it and place a new order"
    And no edit is recorded and nothing is sent to Alpaca
    Examples:
      | type   | state            | mode  | stop  |
      | LIMIT  | PARTIALLY_FILLED | paper | 0     |
      | LIMIT  | PARTIALLY_FILLED | live  | 0     |
      | MARKET | NEW              | paper | 95.00 |
      | LIMIT  | NEW              | live  | 95.00 |

  @AC-147 @FR-18
  Scenario: An order edited at the broker's own site still halts the account
    Given "ord-1" is tracked as "b-1" and was never edited in xstockstrat
    And Alpaca lists "b-1" as "replaced" by "b-9" and "b-9" as "new"
    When reconciliation observes this on 2 consecutive runs
    Then the account is halted with an unknown broker order "b-9"

  @AC-148 @FR-18
  Scenario Outline: An edit that returns the same or no broker id keeps the current id
    Given IBKR order "ord-2" is tracked as "777"
    When its owner changes the quantity to 7 and the broker answers with id "<id>"
    Then "ord-2" still has broker order id "777" and quantity 7
    Examples:
      | id  |
      | 777 |
      |     |

  @AC-149 @FR-19
  Scenario Outline: A finished order from before the registration is ignored
    Given Alpaca account "acct-1" was registered at 2026-12-24T15:00:00Z
    And Alpaca lists order "old-1", created 2026-12-20T15:00:00Z, status "<status>", unknown to xstockstrat
    When reconciliation runs 3 times
    Then the account is not halted
    Examples:
      | status   |
      | filled   |
      | canceled |
      | expired  |
      | replaced |
      | rejected |

  @AC-150 @FR-19
  Scenario Outline: An order from before the registration that is not finished halts the account
    Given Alpaca account "acct-1" was registered at 2026-12-24T15:00:00Z
    And Alpaca lists order "old-2", created 2026-12-20T15:00:00Z, status "<status>", unknown to xstockstrat
    When reconciliation observes it on 2 consecutive runs
    Then the account is halted
    When "old-2" is canceled at Alpaca and an admin resumes the account
    Then the account stays active for the next 3 runs
    Examples:
      | status           |
      | new              |
      | partially_filled |
      | held             |
      | done_for_day     |
      | suspended        |

  @AC-151 @FR-19
  Scenario Outline: A finished order created at or after the registration halts the account
    Given Alpaca account "acct-1" was registered at 2026-12-24T15:00:00Z
    And Alpaca lists order "new-1", created <created>, status "filled", unknown to xstockstrat
    When reconciliation observes it on 2 consecutive runs
    Then the account is halted
    Examples:
      | created              |
      | 2026-12-24T15:00:00Z |
      | 2026-12-24T15:00:01Z |

  @AC-152 @FR-19
  Scenario Outline: An order without a usable creation time still halts the account
    Given Alpaca lists a "filled" order unknown to xstockstrat whose created_at is "<value>"
    When reconciliation observes it on 2 consecutive runs
    Then the account is halted
    Examples:
      | value      |
      |            |
      | not-a-date |

  @AC-153 @FR-19
  Scenario: IBKR reconciliation is unchanged
    Given an IBKR account whose broker lists the filled order "555", unknown to xstockstrat
    When reconciliation observes it on 2 consecutive runs
    Then the account is halted

  @AC-154 @FR-19
  Scenario: Positions held at registration are taken over
    Given an Alpaca account holds 25 AAPL and has cash 4000.00
    When its owner registers it in xstockstrat
    Then one account.positions.synced event with 25 AAPL and one account.balance.synced event with cash 4000.00 are emitted without waiting for the periodic sync
    And once portfolio shows 25 AAPL, 3 reconciliation runs do not halt the account

  @AC-155 @FR-19
  Scenario: A failed first sync does not fail the registration
    Given Alpaca accepts the credentials but the positions request fails
    When the owner registers the account
    Then the registration succeeds and the account is stored
    And the failure is logged
    And the next periodic sync emits the positions

  @AC-156 @FR-19
  Scenario: An account registered again ignores its own earlier finished orders
    Given an Alpaca account was deregistered and registered again under a new account id at 2026-12-24T15:00:00Z
    And Alpaca lists a "filled" order the first registration placed at 2026-12-23T15:00:00Z
    When reconciliation runs 3 times
    Then the account is not halted

  @AC-157 @FR-18
  Scenario: A rejected replacement whose original filled halts the account
    Given "ord-1" was edited from quantity 10 to 7 and is tracked as "b-2"
    And Alpaca reports "b-2" as "rejected" and lists "b-1" as "filled" with quantity 10
    When the fill poller runs and reconciliation observes this on 2 consecutive runs
    Then "ord-1" is REJECTED
    And the account is halted with an unknown broker order "b-1" and its owner gets a CRITICAL alert

  @AC-158 @FR-19
  Scenario: A fractional position held at registration does not halt the account
    Given the broker reports 0.123456789 AAPL and portfolio stores 0.12345679
    And xstockstrat has no fills of its own for AAPL
    When reconciliation runs 3 times
    Then the account is not halted

  @AC-159 @FR-18
  Scenario Outline: A cancel refused while the order is still working can be retried
    Given order "ord-1" is NEW on an Alpaca account as "b-1"
    And Alpaca refuses the first cancel and then reports "b-1" as "<status>" with no replaced_by
    When its owner cancels "ord-1"
    Then the answer is Unavailable with "cancel again" and "ord-1" is still NEW
    When its owner cancels "ord-1" again
    Then a second cancel for "b-1" reaches Alpaca
    Examples:
      | status          |
      | accepted        |
      | pending_replace |
      | replaced        |

  @AC-160 @FR-18
  Scenario Outline: A filled standalone stop opens no bracket
    Given an Alpaca account holds 100 AAPL and its SELL "<type>" order "ord-1" for 50 has no bracket legs
    When "ord-1" is "<fill>" at Alpaca and the fill poller and the bracket watchdog run
    Then no bracket row and no order.bracket_updated event exist for "ord-1"
    And no other order is sent and the account is not halted

    Examples:
      | type       | fill             |
      | STOP       | filled           |
      | STOP_LIMIT | partially_filled |
