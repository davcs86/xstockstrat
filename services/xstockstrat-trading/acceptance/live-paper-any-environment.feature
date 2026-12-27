# Durable business rules promoted from feature 390 (live-paper-any-environment) per Constitution C-16.
Feature: live-paper-any-environment — xstockstrat-trading
  Paper or live is a property of each broker account, in any environment.

  @AC-3 @FR-1 @feature-390
  Scenario: A registration that states no mode is rejected
    Given a deployment with APPLICATION_ENV "staging"
    When a client calls RegisterBrokerAccount for "No mode" without stating paper or live
    Then the call fails with InvalidArgument
    And no broker_accounts row named "No mode" exists

  @AC-4 @FR-2 @feature-390
  Scenario: Updating credentials does not change an account's mode
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a registered live account "Alpaca live"
    When the operator updates the credentials of "Alpaca live"
    Then the account still has is_paper false

  @AC-6 @FR-3 @feature-390
  Scenario: A request mode that contradicts the account is rejected
    Given a registered paper account "Alpaca paper"
    When an order for 1 share of "AAPL" is placed on "Alpaca paper" with trading_mode "TRADING_MODE_LIVE"
    Then the call fails with InvalidArgument
    And no request is sent to a broker

  @AC-8 @FR-4 @feature-390
  Scenario: The environment no longer decides the mode
    Given a deployment with APPLICATION_ENV "production" and no "trading.broker.paper" config row
    When the operator registers an account "Paper in prod" with mode paper and places an order on it
    Then the order is submitted to "https://paper-api.alpaca.markets"
    And the stored order has trading_mode "TRADING_MODE_PAPER"

  @AC-14 @FR-7 @feature-390
  Scenario: A halted platform blocks a live order in staging
    Given a deployment with APPLICATION_ENV "staging", LIVE_TRADING_ENABLED "true" and platform.trading_state "HALTED"
    And a registered live account "Alpaca live"
    When an order for 1 share of "AAPL" is placed on "Alpaca live"
    Then the call fails with FailedPrecondition
    And no request is sent to a broker

  @AC-18 @FR-1 @feature-390
  Scenario: An offline account is registered with an explicit mode
    Given a deployment with LIVE_TRADING_ENABLED "true"
    When the operator registers an offline account "Schwab manual" with mode live
    Then the returned account has broker type "BROKER_TYPE_OFFLINE" and is_paper false

  @AC-19 @FR-12 @feature-390
  Scenario: An IBKR paper declaration with a paper account ID is accepted
    Given a deployment with APPLICATION_ENV "staging"
    When the operator registers an IBKR account with ibkr_account_id "DU1234567" and mode paper
    Then the returned account has is_paper true

  @AC-20 @FR-12 @feature-390
  Scenario: An IBKR declaration that contradicts the account ID is rejected
    Given a deployment with LIVE_TRADING_ENABLED "true"
    When the operator registers an IBKR account with ibkr_account_id "DU1234567" and mode live
    Then the call fails with InvalidArgument
    And the message names the account ID prefix "DU"
    And no broker_accounts row is created

  @AC-21 @FR-3 @feature-390
  Scenario: A partial fill on a live account is recorded as live
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a live account "Alpaca live" with a working order for 10 "AAPL"
    When the broker reports 4 shares filled
    Then the emitted fill event has trading_mode "TRADING_MODE_LIVE" and filled quantity 4

  @AC-24 @FR-11 @feature-390
  Scenario: Live registration is rejected where live trading is not enabled
    Given a deployment with LIVE_TRADING_ENABLED unset
    When the operator registers an Alpaca account "Alpaca live" with mode live
    Then the call fails with FailedPrecondition
    And no broker_accounts row named "Alpaca live" exists

  @AC-25 @FR-11 @feature-390
  Scenario: An existing live account cannot trade where live trading is not enabled
    Given a stored live account "Alpaca live" and a deployment started with LIVE_TRADING_ENABLED unset
    When an order for 1 share of "AAPL" is placed on "Alpaca live"
    Then the call fails with FailedPrecondition
    And no request is sent to "https://api.alpaca.markets"

  @AC-26 @FR-11 @feature-390
  Scenario: Paper trading works where live trading is not enabled
    Given a deployment with LIVE_TRADING_ENABLED unset and a registered paper account "Alpaca paper"
    When an order for 1 share of "AAPL" is placed on "Alpaca paper"
    Then the order is submitted to "https://paper-api.alpaca.markets"

  @AC-28 @FR-13 @feature-390
  Scenario: A reconciliation mismatch halts only the affected account
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a live account "Alpaca live" and a paper account "Alpaca paper", neither halted
    When reconciliation finds a broker position on "Alpaca paper" that the platform does not know
    Then "Alpaca paper" is halted with halt source "HALT_SOURCE_RECONCILIATION"
    And "Alpaca live" is not halted
    And an order for 1 share of "AAPL" on "Alpaca live" is accepted

  @AC-30 @FR-7 @feature-390
  Scenario: A halted live account rejects orders
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a live account "Alpaca live" halted with reason "manual test"
    When an order for 1 share of "AAPL" is placed on "Alpaca live"
    Then the call fails with FailedPrecondition and the message contains "account is halted"

  @AC-31 @FR-7 @feature-390
  Scenario: A live order above the approval threshold waits for approval
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And trading.approval.require_above_qty 500 and a live account "Alpaca live"
    When an order for 501 shares of "AAPL" is placed on "Alpaca live"
    Then the order is stored pending approval
    And no request is sent to a broker

  @AC-37 @FR-2 @FR-12 @feature-390
  Scenario: A credential update cannot re-point an IBKR paper account at a live account ID
    Given a registered IBKR paper account "IBKR paper" with ibkr_account_id "DU1234567"
    When the operator updates its credentials with ibkr_account_id "U7654321"
    Then the call fails with InvalidArgument
    And the stored credentials of "IBKR paper" are unchanged

  @AC-38 @FR-12 @feature-390
  Scenario: An IBKR live declaration with a live account ID is accepted
    Given a deployment with LIVE_TRADING_ENABLED "true"
    When the operator registers an IBKR account with ibkr_account_id "U7654321" and mode live
    Then the returned account has is_paper false

  @AC-39 @FR-12 @feature-390
  Scenario: An IBKR paper declaration with a live account ID is rejected
    Given a deployment with APPLICATION_ENV "staging"
    When the operator registers an IBKR account with ibkr_account_id "U7654321" and mode paper
    Then the call fails with InvalidArgument
    And no broker_accounts row is created

  @AC-40 @FR-3 @feature-390
  Scenario: A full fill on a live account is recorded as live
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a live account "Alpaca live" with a working order for 10 "AAPL"
    When the broker reports all 10 shares filled
    Then the emitted fill event has trading_mode "TRADING_MODE_LIVE" and filled quantity 10
    And the stored order has status "ORDER_STATUS_FILLED" and trading_mode "TRADING_MODE_LIVE"

  @AC-41 @FR-3 @feature-390
  Scenario: A broker position sync stamps the account's mode
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a live account "Alpaca live" whose broker reports a position of 10 "AAPL" in a deployment with APPLICATION_ENV "staging"
    When the position sync runs
    Then the position event for "AAPL" has trading_mode "TRADING_MODE_LIVE"

  @AC-43 @FR-11 @feature-390
  Scenario: Cancel is rejected on a live account where live trading is not enabled
    Given a stored live account "Alpaca live" with a working order and a deployment started with LIVE_TRADING_ENABLED unset
    When the operator cancels that order
    Then the call fails with FailedPrecondition and the message contains "live trading is not enabled"
    And no request is sent to "https://api.alpaca.markets"

  @AC-44 @FR-11 @feature-390
  Scenario: Live accounts stay readable where live trading is not enabled
    Given a stored live account "Alpaca live" with 2 stored orders and a deployment started with LIVE_TRADING_ENABLED unset
    When accounts and orders are listed
    Then "Alpaca live" is listed with is_paper false
    And its 2 orders are returned

  @AC-45 @FR-11 @feature-390
  Scenario: A live offline account accepts no order where live trading is not enabled
    Given a stored live offline account "Schwab manual" and a deployment started with LIVE_TRADING_ENABLED unset
    When an order for 10 "MSFT" is recorded on "Schwab manual"
    Then the call fails with FailedPrecondition
    And no order row is created

  @AC-48 @FR-11 @feature-390
  Scenario: Credentials of a live account cannot be replaced where live trading is not enabled
    Given a stored live account "Alpaca live" and a deployment started with LIVE_TRADING_ENABLED unset
    When the operator updates the credentials of "Alpaca live"
    Then the call fails with FailedPrecondition
    And no request is sent to "https://api.alpaca.markets"

  @AC-49 @FR-11 @feature-390
  Scenario: A live account can be deregistered where live trading is not enabled
    Given a stored live account "Alpaca live" and a deployment started with LIVE_TRADING_ENABLED unset
    When the operator deregisters "Alpaca live"
    Then the call succeeds
    And list accounts no longer reports "Alpaca live" as active

  @AC-52 @FR-11 @feature-390
  Scenario: Background work never reaches a live broker where live trading is not enabled
    Given a stored live account "Alpaca live" with a working order and an open bracket
    And a stored paper account "Alpaca paper"
    When the trading service boots with LIVE_TRADING_ENABLED unset and the fill poller, position sync, reconciliation poller, bracket watchdog and credential-health poller each run 2 cycles
    Then 0 requests reach "https://api.alpaca.markets"
    And at least 1 request reaches "https://paper-api.alpaca.markets"

  @AC-53 @FR-11 @feature-390
  Scenario: Replace and confirm are rejected on a live account where live trading is not enabled
    Given a stored live account "Alpaca live" with a working order, a stored live offline account "Schwab manual" with a recorded order, and a deployment started with LIVE_TRADING_ENABLED unset
    When the operator replaces the order on "Alpaca live" and confirms the order on "Schwab manual"
    Then both calls fail with FailedPrecondition and the message contains "live trading is not enabled"
    And neither stored order changes

  @AC-54 @FR-11 @feature-390
  Scenario: Snapshot and resume are rejected on a live account where live trading is not enabled
    Given a stored live offline account "Schwab manual", a stored halted live account "Alpaca live", and a deployment started with LIVE_TRADING_ENABLED unset
    When the operator snapshots positions on "Schwab manual" and resumes "Alpaca live"
    Then both calls fail with FailedPrecondition
    And "Alpaca live" is still halted

  @AC-65 @FR-14 @feature-390
  Scenario: An order approval alert names the account and its mode
    Given trading.approval.require_above_qty 500 and a paper account "Alpaca paper"
    When an order for 501 shares of "AAPL" is placed on "Alpaca paper"
    Then the emitted approval alert body contains "Alpaca paper" and "paper"

  @AC-74 @FR-13 @feature-390
  Scenario: An account whose broker stays unreachable is blocked alone
    Given a deployment with LIVE_TRADING_ENABLED "true" and reconciliation.unreachable_ticks 10
    And platform.trading_state "ACTIVE", a paper account "Alpaca paper" and a live account "Alpaca live"
    When every reconciliation read of "Alpaca paper" fails with HTTP 503 for 10 ticks
    Then after tick 9 an order for 1 share of "AAPL" on "Alpaca paper" is accepted
    And after tick 10 such an order fails with FailedPrecondition and the message contains "Alpaca paper (paper)" and "when the broker answers and the reconciliation check passes"
    And exactly 1 CRITICAL alert "Broker unreachable: Alpaca paper (paper)" with category "broker_connectivity" is sent to the owner
    And no further alert is sent by tick 20
    And "Alpaca paper" is not halted, an order on "Alpaca live" is accepted and platform.trading_state is still "ACTIVE"

  @AC-75 @FR-13 @feature-390
  Scenario: Failures that are not consecutive do not block
    Given a paper account "Alpaca paper" and reconciliation.unreachable_ticks 10
    When its broker fails for 9 ticks, answers on tick 10 and fails again for 9 ticks
    Then an order for 1 share of "AAPL" on "Alpaca paper" is accepted
    And no alert with category "broker_connectivity" is sent

  @AC-76 @FR-13 @feature-390
  Scenario: The block lifts by itself on the first clean tick
    Given "Alpaca paper" is blocked because its broker was unreachable
    When its broker answers both reads on the next tick and no mismatch is found
    Then exactly 1 WARNING alert "Broker reachable again: Alpaca paper (paper)" is sent to the owner
    And an order for 1 share of "AAPL" on "Alpaca paper" is accepted without ResumeAccount being called

  @AC-77 @FR-13 @feature-390
  Scenario: A blocked account can still be de-risked
    Given "Alpaca paper" is blocked with a working order for 10 "AAPL"
    When the operator replaces the order with quantity 12 and then cancels it
    Then the replace fails with FailedPrecondition and the stored quantity is still 10
    And the cancel request reaches the broker and the order becomes "ORDER_STATUS_CANCELED"
    And an emergency flatten on "Alpaca paper" is submitted to the broker

  @AC-78 @FR-13 @feature-390
  Scenario: A mismatch found on recovery keeps the account closed
    Given "Alpaca paper" is blocked and reconciliation.grace_ticks is 1
    When its broker answers on two consecutive ticks and reports 5 "TSLA" the platform does not know
    Then after the first of those ticks an order still fails as "broker unreachable"
    And after the second "Alpaca paper" is halted with halt source "HALT_SOURCE_RECONCILIATION"
    And no "Broker reachable again" alert is sent

  @AC-79 @FR-13 @feature-390
  Scenario: A failed read inside the platform neither blocks nor unblocks
    Given one paper account with 9 consecutive broker failures and a second paper account already blocked
    When on the next tick both brokers answer both reads and the platform position read fails for both
    Then the first account's run restarts at 0: 9 further broker failures do not block it
    And the second account is still blocked and no "Broker reachable again" alert is sent

  @AC-80 @FR-13 @feature-390
  Scenario Outline: Rejected credentials do not count toward the block
    Given a paper <broker> account whose broker answers every read with HTTP <status>
    When the reconciliation poller runs 10 ticks
    Then the account is neither halted nor blocked and no "broker_connectivity" alert is sent

    Examples:
      | broker | status |
      | Alpaca | 401    |
      | Alpaca | 403    |
      | IBKR   | 401    |

  @AC-81 @FR-13 @feature-390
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

  @AC-82 @FR-13 @feature-390
  Scenario: Every account response reports the block
    Given "Alpaca paper" is blocked and not halted
    When the owner lists accounts, updates the credentials of "Alpaca paper", and an admin resumes it
    Then all three responses report "Alpaca paper" with broker_unreachable true and halted false
    And "Alpaca paper" is still blocked

  @AC-83 @FR-13 @feature-390
  Scenario: A halted account is not also reported as blocked
    Given "Alpaca paper" is blocked
    When it is halted for a reconciliation mismatch
    Then list accounts reports halted true and broker_unreachable false
    And an order on it fails with a message containing "account is halted"

  @AC-84 @FR-13 @feature-390
  Scenario: A restart clears the block until the run builds again
    Given "Alpaca paper" is blocked and its broker is still unreachable
    When the trading service restarts and runs 10 reconciliation ticks
    Then list accounts reports broker_unreachable false after tick 9 and true after tick 10

  @AC-100 @FR-14 @feature-390
  Scenario: Halt and resume alerts name the account and its mode
    Given a live account "Alpaca live" with LIVE_TRADING_ENABLED "true"
    When it is halted for a reconciliation mismatch and an admin then resumes it
    Then every halt, mismatch and resume alert text contains "Alpaca live (live)"

  @AC-101 @FR-13 @feature-390
  Scenario: A rate-limited IBKR flatten halts first and stays halted even if a retry closes the position
    Given an IBKR paper account with order.max_retries 3 whose handshake answers HTTP 429 once and then succeeds
    When the emergency flatten of 10 "AAPL" runs
    Then the account is halted, with exactly 1 CRITICAL halt alert, before the second attempt
    And the first attempt is stored REJECTED and the second has a different client order ID and is accepted
    And the account is still halted afterwards

  @AC-102 @FR-13 @feature-390
  Scenario: A rate-limited IBKR flatten gives up after the first attempt plus order.max_retries retries
    Given an IBKR paper account with order.max_retries 3 whose handshake always answers HTTP 429
    When the emergency flatten of 10 "AAPL" runs
    Then exactly 4 flatten orders with 4 different client order IDs are stored REJECTED
    And no order POST reaches the broker, the account is halted and exactly 1 CRITICAL halt alert is sent

  @AC-103 @FR-13 @feature-390
  Scenario: A rate-limited IBKR cancel leaves the order alone and can be retried
    Given an IBKR paper account with a working order whose handshake answers HTTP 429 once and then succeeds
    When the operator cancels the order twice
    Then the first cancel fails with a message containing "refused by the broker rate limit; the order is unchanged"
    And the second cancel reaches the broker and the order becomes "ORDER_STATUS_CANCELED"

  @AC-107 @FR-11 @feature-390
  Scenario: The fill poller is quiet about a switched-off live account
    Given a live account with 3 working orders, one paper account and LIVE_TRADING_ENABLED unset
    When the fill poller runs 5 ticks
    Then at most 1 log record names the live account and no WARN names any of its 3 orders
    And no account lookup in the database is made for those orders

  @AC-108 @FR-11 @feature-390
  Scenario: The bracket watchdog does not spin on a switched-off live account
    Given a live account with 1 bracket past risk.max_unprotected_seconds and LIVE_TRADING_ENABLED unset
    When the bracket watchdog runs 5 ticks
    Then no flatten order is stored, the account is not halted and at most 1 log record names it

  @AC-112 @FR-2 @feature-390
  Scenario: Credentials of a deregistered account cannot be replaced
    Given a deregistered paper account "Old paper"
    When its owner updates its credentials
    Then the call fails with NotFound, no broker is contacted and "Old paper" cannot receive an order

  @AC-113 @FR-3 @feature-390
  Scenario: An order without an account never falls onto a live account by default
    Given a user whose only account is the live account "Alpaca live" and LIVE_TRADING_ENABLED "true"
    When an order for 1 share of "AAPL" is placed with no account_id and no trading_mode
    Then the call fails with InvalidArgument "account_id is required" and no request is sent to a broker

  @AC-115 @FR-15 @feature-390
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

  @AC-116 @FR-15 @feature-390
  Scenario: Reducing risk and paper trading need no trading scope
    Given the same caller, who also owns the paper account "Alpaca paper"
    When the caller cancels the order on "Alpaca live", deregisters "Alpaca live" and orders 1 "AAPL" on "Alpaca paper"
    Then all three calls succeed

  @AC-117 @FR-15 @feature-390
  Scenario: The role is checked before the live switch
    Given LIVE_TRADING_ENABLED unset and a caller with access scope 1
    When the caller registers an account with mode live
    Then the call fails with PermissionDenied and the message does not mention the deployment

  @AC-120 @FR-3 @feature-390
  Scenario: A live order that says it is live is sent and stored as live
    Given APPLICATION_ENV "staging", LIVE_TRADING_ENABLED "true" and a live account "Alpaca live"
    When an order for 1 share of "AAPL" is placed on it with trading_mode "TRADING_MODE_LIVE"
    Then it is submitted to "https://api.alpaca.markets" and stored with trading_mode "TRADING_MODE_LIVE"

  @AC-121 @FR-3 @feature-390
  Scenario: A live order that does not state its mode is refused
    Given LIVE_TRADING_ENABLED "true" and a live account "Alpaca live"
    When an order for 1 share of "AAPL" is placed on it with no trading_mode
    Then the call fails with InvalidArgument and the message contains "TRADING_MODE_LIVE is required"
    And no order row and no order_intents row is written and no request is sent to a broker

  @AC-122 @FR-3 @feature-390
  Scenario Outline: Paper and offline orders may omit the mode
    Given LIVE_TRADING_ENABLED "true", a caller with the trading scope and a <account>
    When an order for 1 share of "AAPL" is placed on it with no trading_mode
    Then the stored order has trading_mode "<mode>"

    Examples:
      | account              | mode               |
      | paper Alpaca account | TRADING_MODE_PAPER |
      | live offline account | TRADING_MODE_LIVE  |

  @AC-128 @FR-16 @feature-390
  Scenario Outline: After a restart an expired bracket halts the account when the broker cannot be read
    Given LIVE_TRADING_ENABLED "true", the <mode> account "<name>" owned by "u-1" and an expired bracket for entry order "ord-1"
    And the trading service has restarted, so "ord-1" is not in memory, and the broker cannot be read
    When the bracket watchdog runs 1 tick
    Then no order reaches the broker
    And "<name>" is halted with halt source "HALT_SOURCE_BRACKET_PROTECTION"
    And exactly 1 CRITICAL alert "Account halted: <name> (<mode>)" is sent to "u-1"
    And its body contains "ord-1", "No order was sent", "may be unprotected", "resume the account" and "cancel it there"
    And no other account is halted

    Examples:
      | mode  | name         |
      | paper | Alpaca paper |
      | live  | Alpaca live  |

  @AC-129 @FR-16 @feature-390
  Scenario: The bracket halts the account once, and a resume lasts
    Given "Alpaca paper" was halted for the expired bracket of "ord-1" after a restart, because the broker could not be read
    When the watchdog runs 5 more ticks, an admin resumes "Alpaca paper" and the watchdog runs 5 more ticks
    Then "Alpaca paper" is not halted and still exactly 1 CRITICAL alert was sent
    And the bracket of "ord-1" is FAILED with a fail reason naming "ord-1" and its stored leg ids are unchanged

  @AC-130 @FR-16 @feature-390
  Scenario: An already halted account still reports the bracket
    Given "Alpaca paper" is already halted for a reconciliation mismatch and has the expired bracket of "ord-1" after a restart, and the broker cannot be read
    When the bracket watchdog runs 5 ticks
    Then exactly 1 CRITICAL alert is sent, "Bracket protection expired: Alpaca paper (paper)", and its body contains "ord-1"
    And the halt reason and halt source of the mismatch are unchanged

  @AC-131 @FR-16 @feature-390
  Scenario: Two expired brackets on one account are both reported
    Given "Alpaca paper" has expired brackets for "ord-1" and "ord-2" after a restart, and the broker cannot be read
    When the bracket watchdog runs 5 ticks
    Then "Alpaca paper" is halted, exactly 1 alert has category "halt" and exactly 1 has category "bracket"
    And "ord-1" and "ord-2" are each named by exactly 1 alert

  @AC-132 @FR-16 @feature-390
  Scenario: A failed bracket write is retried without an alert storm
    Given the expired bracket of "ord-1" after a restart, a broker that cannot be read and a bracket table that rejects the first 5 writes
    When the bracket watchdog runs 10 ticks, each finished before the next starts
    Then "Alpaca paper" is halted from tick 1
    And exactly 1 "halt" alert was sent by tick 5, and exactly 1 "halt" and 1 "bracket" alert by tick 10
    And no order reaches the broker and the bracket is FAILED

  @AC-133 @FR-11 @FR-16 @feature-390
  Scenario: Turning live back on looks at a bracket that expired meanwhile
    Given the live account "Alpaca live" with an expired bracket for "ord-1" and LIVE_TRADING_ENABLED unset
    When the bracket watchdog runs 5 ticks
    Then "Alpaca live" is not halted and no alert is sent
    When the service restarts with LIVE_TRADING_ENABLED "true", the broker cannot be read and the watchdog runs 1 tick
    Then no order reaches the broker, "Alpaca live" is halted and exactly 1 CRITICAL alert names "Alpaca live (live)" and "ord-1"

  @AC-134 @FR-17 @feature-390
  Scenario Outline: Registering a live account leaves a record and tells the owner
    Given LIVE_TRADING_ENABLED "true"
    When user "u-1" registers a <broker> account "Real money" with mode live
    Then exactly 1 "account.live_registered" event is written on that account's stream with user_id "u-1" and no credential value
    And exactly 1 WARNING alert "Live account registered: Real money (live)" is sent to "u-1"

    Examples:
      | broker  |
      | Alpaca  |
      | offline |

  @AC-135 @FR-17 @feature-390
  Scenario: Other account changes leave no such record
    When "u-1" registers a paper account and updates the credentials of the live account "Real money"
    Then no "account.live_registered" event and no "Live account registered" alert is emitted

  @AC-136 @FR-17 @feature-390
  Scenario: A ledger or notify outage does not fail the registration
    Given the ledger and notify services are unreachable
    When "u-1" registers a live account
    Then the call succeeds and the account is listed

  @AC-138 @FR-11 @feature-390
  Scenario: Live keys are not decrypted while live trading is off
    Given a stored live account "Alpaca live" whose credentials cannot be decrypted and LIVE_TRADING_ENABLED unset
    When the trading service starts
    Then "Alpaca live" is listed and an order on it fails with FailedPrecondition containing "live trading is not enabled"

  @AC-142 @FR-18 @feature-390
  Scenario: An edited Alpaca order is tracked under its new broker id
    Given order "ord-1" is NEW on an Alpaca account with broker order id "b-1", quantity 10 and limit price 100.00
    When its owner changes the quantity to 7 and Alpaca answers with order id "b-2"
    Then "ord-1" has broker order id "b-2" and quantity 7
    And the stored result of the edit carries broker order id "b-2"
    And the order.replaced event carries broker_order_id "b-2" and previous_broker_order_id "b-1"
    And the next fill poll reads "b-2" and a cancel is sent for "b-2"

  @AC-143 @FR-18 @feature-390
  Scenario Outline: The order an edit replaced does not halt the account
    Given "ord-1" is tracked as "b-2" after an edit of "b-1"
    And Alpaca lists "b-1" as "<status>" and "b-2" as "new"
    When reconciliation runs 3 times
    Then the account is not halted and no reconciliation.mismatch_found event is emitted
    Examples:
      | status          |
      | replaced        |
      | pending_replace |

  @AC-144 @FR-18 @feature-390
  Scenario: Edited values survive a restart
    Given "ord-1" was placed with quantity 10, limit price 100.00 and time in force DAY
    And it was edited to quantity 7, limit price 99.50 and time in force GTC as broker order "b-2"
    When the trading service restarts and loads its open orders
    Then "ord-1" has quantity 7, limit price 99.50, time in force GTC and broker order id "b-2"

  @AC-145 @FR-18 @feature-390
  Scenario: Cancel links to an edit whose answer was lost, then cancels it
    Given the edit of "ord-1" (broker order "b-1") from quantity 10 to 7 timed out
    And Alpaca refuses to cancel "b-1", reports it as "replaced" by "b-2", and reports "b-2" as "new" with quantity 7
    When its owner cancels "ord-1"
    Then the answer is Unavailable with "cancel again"
    And "ord-1" has broker order id "b-2" and quantity 7, is still NEW, and no cancel was sent for "b-2"
    When its owner cancels "ord-1" again
    Then a cancel is sent for "b-2" and "ord-1" is CANCELED

  @AC-146 @FR-18 @feature-390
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

  @AC-147 @FR-18 @feature-390
  Scenario: An order edited at the broker's own site still halts the account
    Given "ord-1" is tracked as "b-1" and was never edited in xstockstrat
    And Alpaca lists "b-1" as "replaced" by "b-9" and "b-9" as "new"
    When reconciliation observes this on 2 consecutive runs
    Then the account is halted with an unknown broker order "b-9"

  @AC-148 @FR-18 @feature-390
  Scenario Outline: An edit that returns the same or no broker id keeps the current id
    Given IBKR order "ord-2" is tracked as "777"
    When its owner changes the quantity to 7 and the broker answers with id "<id>"
    Then "ord-2" still has broker order id "777" and quantity 7
    Examples:
      | id  |
      | 777 |
      |     |

  @AC-149 @FR-19 @feature-390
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

  @AC-150 @FR-19 @feature-390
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

  @AC-151 @FR-19 @feature-390
  Scenario Outline: A finished order created at or after the registration halts the account
    Given Alpaca account "acct-1" was registered at 2026-12-24T15:00:00Z
    And Alpaca lists order "new-1", created <created>, status "filled", unknown to xstockstrat
    When reconciliation observes it on 2 consecutive runs
    Then the account is halted
    Examples:
      | created              |
      | 2026-12-24T15:00:00Z |
      | 2026-12-24T15:00:01Z |

  @AC-152 @FR-19 @feature-390
  Scenario Outline: An order without a usable creation time still halts the account
    Given Alpaca lists a "filled" order unknown to xstockstrat whose created_at is "<value>"
    When reconciliation observes it on 2 consecutive runs
    Then the account is halted
    Examples:
      | value      |
      |            |
      | not-a-date |

  @AC-153 @FR-19 @feature-390
  Scenario: IBKR reconciliation is unchanged
    Given an IBKR account whose broker lists the filled order "555", unknown to xstockstrat
    When reconciliation observes it on 2 consecutive runs
    Then the account is halted

  @AC-154 @FR-19 @feature-390
  Scenario: Positions held at registration are taken over
    Given an Alpaca account holds 25 AAPL and has cash 4000.00
    When its owner registers it in xstockstrat
    Then one account.positions.synced event with 25 AAPL and one account.balance.synced event with cash 4000.00 are emitted without waiting for the periodic sync
    And once portfolio shows 25 AAPL, 3 reconciliation runs do not halt the account

  @AC-155 @FR-19 @feature-390
  Scenario: A failed first sync does not fail the registration
    Given Alpaca accepts the credentials but the positions request fails
    When the owner registers the account
    Then the registration succeeds and the account is stored
    And the failure is logged
    And the next periodic sync emits the positions

  @AC-156 @FR-19 @feature-390
  Scenario: An account registered again ignores its own earlier finished orders
    Given an Alpaca account was deregistered and registered again under a new account id at 2026-12-24T15:00:00Z
    And Alpaca lists a "filled" order the first registration placed at 2026-12-23T15:00:00Z
    When reconciliation runs 3 times
    Then the account is not halted

  @AC-157 @FR-18 @feature-390 @feature-413
  Scenario: A rejected replacement whose original filled records the fill and halts nothing
    Given "ord-1" was edited from quantity 10 to 7 and is tracked as "b-2"
    And Alpaca reports "b-2" as "rejected" and lists "b-1" as "filled" with quantity 10
    When the fill poller runs and reconciliation observes this on 2 consecutive runs
    Then "ord-1" is FILLED for 10 on "b-1"
    And the account is not halted

  @AC-158 @FR-19 @feature-390
  Scenario: A fractional position held at registration does not halt the account
    Given the broker reports 0.123456789 AAPL and portfolio stores 0.12345679
    And xstockstrat has no fills of its own for AAPL
    When reconciliation runs 3 times
    Then the account is not halted

  @AC-159 @FR-18 @feature-390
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

  @AC-160 @FR-18 @feature-390
  Scenario Outline: A filled standalone stop opens no bracket
    Given an Alpaca account holds 100 AAPL and its SELL "<type>" order "ord-1" for 50 has no bracket legs
    When "ord-1" is "<fill>" at Alpaca and the fill poller and the bracket watchdog run
    Then no bracket row and no order.bracket_updated event exist for "ord-1"
    And no other order is sent and the account is not halted

    Examples:
      | type       | fill             |
      | STOP       | filled           |
      | STOP_LIMIT | partially_filled |
