# Durable business rules promoted from feature 390 (live-paper-any-environment) per Constitution C-16.
Feature: live-paper-any-environment — xstockstrat-ui
  Paper or live is a property of each broker account, in any environment.

  @AC-11 @FR-5 @feature-390
  Scenario: The registration form offers paper or live
    Given the operator opens the broker-account registration form on /trader
    When the form is rendered
    Then it shows a mode control with the options "Paper" and "Live"
    And no option is preselected
    And submitting without choosing shows the error "Choose paper or live"

  @AC-12 @FR-5 @feature-390
  Scenario: Each listed account shows its own mode
    Given a live account "Alpaca live" and a paper account "Alpaca paper"
    When the operator opens the accounts list on /trader
    Then the row for "Alpaca live" shows the badge "Live" and the row for "Alpaca paper" shows the badge "Paper"

  @AC-22 @FR-3 @FR-5 @feature-390
  Scenario: Paper and live realized P&L are never summed
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And a live offline account "Schwab manual" with realized P&L 100.00 and a paper offline account "Paper book" with realized P&L 250.00
    When the operator selects "Schwab manual" on /trader and opens the portfolio panel
    Then the realized P&L row reads 100.00
    And 350.00 is not shown

  @AC-29 @FR-5 @feature-390
  Scenario: The order ticket shows the mode of the account being traded
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And the live account "Alpaca live" is selected on /trader
    When the operator opens the order ticket and reaches the submit confirmation
    Then the ticket shows the badge "Live"
    And the confirmation text contains "Live" and "Alpaca live"

  @AC-35 @FR-5 @feature-390
  Scenario: The trader portfolio page keeps paper and live totals apart
    Given a live account with equity 1000.00, cash 400.00 and total P&L 50.00
    And a paper account with equity 100000.00, cash 60000.00 and total P&L 2500.00
    When the operator opens /trader/portfolio
    Then a "Live" group shows equity 1000.00, cash 400.00 and total P&L 50.00
    And a "Paper" group shows equity 100000.00, cash 60000.00 and total P&L 2500.00
    And none of 101000.00, 60400.00 or 2550.00 is shown

  @AC-46 @FR-5 @feature-390
  Scenario: The insights home totals keep paper and live apart
    Given a live account with equity 1000.00 and a paper account with equity 100000.00
    When the operator opens the /insights home page with "All Accounts" selected
    Then it shows a "Live" total equity of 1000.00 and a "Paper" total equity of 100000.00
    And no figure equal to 101000.00 is shown

  @AC-56 @FR-5 @feature-390
  Scenario: Attribution never mixes paper and live results
    Given a user with one live account and one paper account
    And signal source "newsletter-a" has 1 closed live position with net P&L 100.00 and 1 closed paper position with net P&L 250.00
    When the operator opens /insights/attribution
    Then the mode control shows "Live" selected
    And the row for "newsletter-a" shows total P&L 100.00 and trade count 1
    When the operator selects "Paper" on the mode control
    Then the row for "newsletter-a" shows total P&L 250.00 and trade count 1
    And the copied CSV contains 250.00 and does not contain 350.00

  @AC-61 @FR-5 @feature-390
  Scenario: The trader pages list a live account's rows
    Given a deployment with LIVE_TRADING_ENABLED "true"
    And the live account "Alpaca live" has 1 order for "AAPL" and 1 position of 10 "AAPL", and the paper account "Alpaca paper" has 1 position of 5 "MSFT"
    When the operator selects "Alpaca live" and opens /trader/orders and /trader/positions
    Then the orders page lists the "AAPL" order
    And the positions page lists "AAPL" with quantity 10 and does not list "MSFT"

  @AC-62 @FR-5 @feature-390
  Scenario: The account selector shows each account's mode
    Given a live account "Alpaca live" and a paper account "Alpaca paper"
    When the operator opens the account selector on /trader
    Then the option "Alpaca live" carries the badge "Live" and the option "Alpaca paper" carries the badge "Paper"

  @AC-63 @FR-5 @feature-390
  Scenario: With no account selected a trader page does not total both modes
    Given the account list request fails
    When the operator opens /trader/positions
    Then the page shows its error state
    And no positions request is sent with an unspecified trading mode

  @AC-85 @FR-13 @feature-390
  Scenario: The UI marks a blocked account without offering Resume
    Given an admin and an account "Alpaca paper" with broker_unreachable true and halted false
    When the admin opens the accounts list and the account selector on /trader
    Then both show the badge "Broker unreachable" for "Alpaca paper"
    And its row has no Resume action

  @AC-86 @FR-13 @feature-390
  Scenario: The Exposure page does not call a blocked account healthy
    Given the selected account "Alpaca paper" has broker_unreachable true
    When the operator opens /trader/positions
    Then the "last reconciled" line is not shown

  @AC-87 @FR-13 @feature-390
  Scenario: The UI picks up the block without a reload
    Given /trader is open with "Alpaca paper" selected among 2 accounts and no block
    When the server starts reporting broker_unreachable true for it and 35 seconds pass
    Then the badge "Broker unreachable" appears without a page load
    And "Alpaca paper" is still the selected account

  @AC-89 @FR-5 @feature-390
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

  @AC-90 @FR-5 @feature-390
  Scenario: Canceling the live dialog sends nothing
    Given the dialog "Place live order?" is open for 3 "AAPL"
    When the operator clicks Cancel
    Then 0 PlaceOrder requests are sent and the ticket still shows quantity 3

  @AC-91 @FR-5 @feature-390
  Scenario Outline: Orders that cannot spend real money need no dialog
    Given the selected account is a <account>
    When the operator submits a buy of 3 "AAPL"
    Then no dialog opens and exactly 1 PlaceOrder request is sent with trading_mode "<mode>"

    Examples:
      | account              | mode               |
      | paper Alpaca account | TRADING_MODE_PAPER |
      | live offline account | TRADING_MODE_LIVE  |

  @AC-92 @FR-5 @feature-390
  Scenario: No order can be sent while the selected account is not known
    Given an account ID is selected that is not in the loaded accounts list
    When the operator opens the order ticket and enters 3 "AAPL"
    Then the submit button is disabled and 0 PlaceOrder requests are sent

  @AC-93 @FR-5 @FR-11 @feature-390
  Scenario: With live trading off, live accounts are read-only on screen
    Given an admin, live_trading_enabled false, a stored live account "Alpaca live" that is not halted and a halted live account "Halted live"
    When the admin opens the registration form, both account rows and the ticket for "Alpaca live"
    Then "Live" is visible, disabled and says "Live trading is not enabled on this deployment"
    And the ticket's submit and both rows' "Edit keys" are disabled and "Remove" is enabled
    And "Halted live" shows a disabled "Resume" and "Alpaca live" shows none
    And the stored orders of "Alpaca live" are listed

  @AC-94 @FR-5 @FR-11 @feature-390
  Scenario: An unknown switch state is treated as off
    Given GetTradingEnvironment fails and the accounts list loads with a paper account "Alpaca paper"
    When the operator opens the registration form and the order ticket for "Alpaca paper"
    Then the "Live" option is disabled
    And the ticket for "Alpaca paper" can be submitted

  @AC-95 @FR-5 @feature-390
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

  @AC-96 @FR-5 @feature-390
  Scenario: The performance dashboard shows one mode at a time
    Given a user with one active live account and one paper account
    And 1 closed live position with realized P&L 100.00 and 501 closed paper positions whose realized P&L sums to 250.00
    When the operator opens the /insights performance dashboard
    Then the mode control shows "Live" selected, total realized P&L reads "$100" and total trades reads 1
    When the operator selects "Paper"
    Then total realized P&L reads "$250" and total trades reads 501
    And "$350" is never shown

  @AC-111 @FR-5 @feature-390
  Scenario: A portfolio of unknown mode joins neither group
    Given a live portfolio with equity 1000.00, a paper portfolio with equity 100000.00 and one with equity 7.00 and no trading mode
    When the operator opens /trader/portfolio
    Then the "Live" group shows $1,000.00, the "Paper" group $100,000.00 and a "Mode unknown" group $7.00

  @AC-119 @FR-5 @FR-15 @feature-390
  Scenario Outline: Live controls are disabled for a user who may not trade
    Given live trading is enabled, a stored live account "Alpaca live" with a working order, and <session>
    When the user opens the registration form, the row of "Alpaca live", its ticket and its order's edit sheet
    Then "Live", "Edit keys", the ticket submit and "Save changes" are disabled with "Your role cannot trade live accounts"
    And "Remove" and the order's "Cancel" are enabled

    Examples:
      | session                      |
      | a user whose role is viewer  |
      | /api/auth/me answers HTTP 500 |

  @AC-123 @FR-5 @feature-390
  Scenario: The edit sheet names the account and its mode
    Given a working order on the paper account "Alpaca paper", one on the live account "Alpaca live" and a live one on account "acct-gone" that is not in the accounts list
    When the operator opens the edit sheet of each
    Then they show "Alpaca paper" with "Paper", "Alpaca live" with "Live" and "acct-gone" with "Live"

  @AC-124 @FR-5 @feature-390
  Scenario: A live order edit is sent once, after Confirm
    Given live trading is enabled and "Alpaca live" has a working buy of 10 "AAPL"
    When the operator enters quantity 100 and clicks "Save changes"
    Then a dialog "Change live order?" shows "Live", "Alpaca live", "AAPL" and quantity 10 to 100, and 0 ReplaceOrder requests are sent
    When the operator clicks Cancel
    Then 0 ReplaceOrder requests are sent and the sheet still shows quantity 100
    When the operator saves again and double-clicks Confirm
    Then exactly 1 ReplaceOrder request with qty 100 is sent

  @AC-125 @FR-5 @feature-390
  Scenario Outline: Edits that cannot spend real money need no dialog
    Given a working order on a <account>
    When the operator enters quantity 12 and clicks "Save changes"
    Then no dialog opens and exactly 1 ReplaceOrder request is sent

    Examples:
      | account              |
      | paper Alpaca account |
      | live offline account |

  @AC-126 @FR-5 @feature-390
  Scenario: Values typed for one order never reach another
    Given the operator typed quantity 100 in the edit sheet of a paper order and closed it
    When the operator opens the edit sheet of a live order
    Then its quantity field is empty

  @AC-127 @FR-5 @FR-11 @feature-390
  Scenario: A live order cannot be edited while live trading is off
    Given live trading is off and "Alpaca live" has a stored working order
    When the operator opens its edit sheet
    Then "Save changes" is disabled with "Live trading is not enabled on this deployment"

  @AC-137 @FR-5 @feature-390
  Scenario: Retrying a failed live order keeps its identity
    Given the first confirmed PlaceOrder request for 3 "AAPL" failed
    When the operator submits and confirms the same ticket again
    Then the second request carries the same client_order_id as the first

  @AC-139 @FR-5 @feature-390
  Scenario: The ticket is disabled for a removed account
    Given the selected account "Old paper" is listed but not active
    When the operator enters 3 "AAPL"
    Then the submit button is disabled
