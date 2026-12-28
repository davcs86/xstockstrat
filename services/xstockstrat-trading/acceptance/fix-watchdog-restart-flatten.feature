# Promoted from docs/roadmap/features/415-fix-watchdog-restart-flatten/acceptance.feature (C-16).
Feature: After a restart the bracket watchdog still protects an Alpaca position (trading)

  Alpaca account "Alpaca paper" holds 10 "AAPL", bought by the filled entry "ord-1". The bracket of "ord-1" expired without
  protection, and the trading service has restarted, so "ord-1" is not in memory. Its stop-loss and take-profit are canceled.

  @AC-1 @feature-415
  Scenario: The position is closed at market
    When the bracket watchdog runs 5 ticks
    Then exactly 1 closing order for 10 "AAPL" reaches the broker
    And the account is not halted and exactly 1 CRITICAL alert tells the owner about the closing order
    And the bracket is CANCELED once the closing order has filled, not before

  @AC-2 @feature-415
  Scenario Outline: It never closes more than the entry bought or the broker holds
    Given the account holds <held> "AAPL"
    When the bracket watchdog runs
    Then exactly 1 closing order for <closed> "AAPL" reaches the broker

    Examples:
      | held | closed |
      | 25   | 10     |
      | 4    | 4      |

  @AC-3 @feature-415
  Scenario: The shares were already sold
    Given the account holds no "AAPL", and Alpaca lists a sell order that filled after the entry
    When the bracket watchdog runs
    Then no order reaches the broker, the account is not halted and the bracket is CANCELED

  @AC-4 @feature-415
  Scenario Outline: The position is protected or was closed by its bracket
    Given Alpaca reports <state>
    When the bracket watchdog runs
    Then no order reaches the broker and the account is not halted
    And the bracket is ACTIVE and its legs are tracked again

    Examples:
      | state                                   |
      | the stop-loss as working or held        |
      | the stop-loss as filled for 10          |
      | the take-profit as filled for 10        |

  @AC-5 @feature-415
  Scenario Outline: What cannot be proved halts the account
    Given <doubt>
    When the bracket watchdog runs 5 ticks
    Then no order reaches the broker and the bracket is FAILED
    And the account is halted and exactly 1 CRITICAL alert says "No order was sent"

    Examples:
      | doubt                                                               |
      | the stored entry order, the orders or the positions cannot be read  |
      | Alpaca does not list the entry order                                |
      | the entry still works or has no fill                                |
      | the stop-loss was changed at Alpaca's site                          |
      | only the take-profit works, or the bracket closed only 4 shares     |
      | another order to sell "AAPL" works                                  |
      | the position is missing and no order explains it                    |
      | another order sold "AAPL" after the entry and shares are still held |

  # Added by feature 416.
  @AC-13 @feature-416
  Scenario: A rate limit is not a doubt
    Given Alpaca answers every read of the orders with 429 for 1 minute
    When the bracket watchdog runs until the limit has ended
    Then the account is halted and exactly 1 CRITICAL alert says that xstockstrat keeps trying
    And exactly 1 closing order for 10 "AAPL" reaches the broker after the limit

  @AC-6 @feature-415
  Scenario: A short outage does not halt
    Given the first 2 reads of the orders fail
    When the bracket watchdog runs 1 tick
    Then exactly 1 closing order for 10 "AAPL" reaches the broker and the account is not halted

  @AC-7 @feature-415
  Scenario: One closing order at a time
    Given the expired bracket of "ord-2", which bought 5 "AAPL", and 15 "AAPL" held
    When the bracket watchdog runs 5 ticks
    Then exactly 1 closing order works
    And the other bracket's closing order is sent only after the first one has filled

  @AC-8 @feature-415
  Scenario Outline: A second closing order is never sent for the same bracket
    Given 25 "AAPL" held and a closing order for 10 that Alpaca took
    And <loss>
    When the bracket watchdog runs
    Then still exactly 1 closing order for "ord-1" exists at the broker

    Examples:
      | loss                                                                                    |
      | the service restarted while the order works                                             |
      | the order was never stored                                                              |
      | the bracket's result could not be saved                                                 |
      | Alpaca's answer to the order was lost                                                   |
      | the user tried to cancel or edit the filled entry order, before or after the first tick |

  @AC-9 @feature-415
  Scenario: A refused closing order
    Given Alpaca refuses every closing order
    When the bracket watchdog runs 5 ticks
    Then the state at the broker is checked again before each of 4 attempts
    And the account is halted and exactly 1 CRITICAL alert names the refusal

  @AC-10 @feature-415
  Scenario: A closing order that does not close the position
    Given the closing order ended expired, canceled or rejected
    When the bracket watchdog runs
    Then no second closing order is sent
    And the account is halted and exactly 1 CRITICAL alert says "did not close the position"

  @AC-11 @feature-415
  Scenario: IBKR still halts
    Given the account is an IBKR account
    When the bracket watchdog runs
    Then no call reaches the broker and the account is halted

  @AC-12 @feature-415
  Scenario Outline: Another bracket keeps its shares
    Given a bracket of another "AAPL" entry that <state>, and <held> "AAPL" held
    When the bracket watchdog runs
    Then exactly 1 closing order for <closed> "AAPL" reaches the broker and the account is not halted

    Examples:
      | state                       | held | closed |
      | works for 5 shares          | 15   | 10     |
      | works for 5 shares          | 12   | 7      |
      | waits for its entry to fill | 10   | 10     |
