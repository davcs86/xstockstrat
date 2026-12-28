# Promoted from docs/roadmap/features/416-fix-watchdog-whole-position/acceptance.feature (C-16).
Feature: The bracket watchdog closes only what the entry bought (trading)

  The auto-sized entry "ord-1" bought 10 "AAPL" and is in memory. Its bracket expired without protection, and no stop works.

  @AC-1 @feature-416
  Scenario: Alpaca, more shares held than the entry bought
    Given an Alpaca account that holds 110 "AAPL"
    When the bracket watchdog runs 3 ticks
    Then exactly 1 closing order, to sell 10 "AAPL", reaches the broker
    And the bracket is CANCELED once the closing order has filled, not before

  @AC-2 @feature-416
  Scenario: Alpaca, a stop works
    Given an Alpaca account whose broker lists the stop-loss as "held"
    When the bracket watchdog runs 3 ticks
    Then no order reaches the broker, the bracket is ACTIVE and the account is not halted

  @AC-3 @feature-416
  Scenario: Alpaca, two expired brackets of one symbol
    Given "ord-2" bought 5 "AAPL", its bracket expired too, and 15 "AAPL" are held
    When the bracket watchdog runs 3 ticks
    Then 1 closing order works
    And the second one is sent only after the first has filled

  @AC-4 @feature-416
  Scenario Outline: IBKR never closes more than the entry bought or the position on record
    Given an IBKR account whose position in "AAPL" is <held>, and an entry to <entry> 10
    When the bracket watchdog runs 3 ticks
    Then exactly 1 closing order, to <closing>, reaches the broker, also when the bracket's result cannot be saved at first
    And the bracket is CANCELED and the alert asks the owner to check at the broker that the order filled

    Examples:
      | entry | held | closing |
      | buy   | 110  | sell 10 |
      | buy   | 4    | sell 4  |
      | sell  | -110 | buy 10  |

  @AC-5 @feature-416
  Scenario Outline: IBKR, no shares of the entry on record
    Given an IBKR account whose position in "AAPL" is <held>
    When the bracket watchdog runs, and the owner buys 10 "AAPL" later
    Then no order reaches the broker, the account is halted and exactly 1 CRITICAL alert says "No order was sent"

    Examples:
      | held |
      | 0    |
      | -5   |

  @AC-6 @feature-416
  Scenario Outline: IBKR, a closing order without a clear answer
    Given an IBKR account whose broker <answers>
    When the bracket watchdog runs 3 ticks
    Then <sent> and the account is halted with exactly 1 CRITICAL alert

    Examples:
      | answers                               | sent                                                   |
      | does not answer in time               | exactly 1 closing order is sent                        |
      | refuses every order                   | exactly 4 closing orders are sent, all in the 1st tick |
      | limits the first 6 orders by its rate | the 7th closing order is accepted                      |

  @AC-7 @feature-416
  Scenario: IBKR, a second expired bracket of the same symbol
    Given an IBKR account with 15 "AAPL" and a second expired bracket, of an entry for 10
    When the bracket watchdog runs 3 ticks
    Then exactly 1 closing order for 10 is sent
    And the other bracket halts the account with its own alert

  @AC-8 @feature-416
  Scenario: IBKR, the stop was placed but its record could not be saved
    Given an IBKR account that took the stop-loss, and the bracket could not be marked ACTIVE
    When the bracket watchdog runs 3 ticks
    Then no order reaches the broker and the bracket is ACTIVE with that stop-loss

  @AC-9 @feature-416
  Scenario: IBKR, an entry from before a restart
    Given an IBKR account and a partly filled entry that the trading service loaded at start-up
    When the bracket watchdog runs
    Then no order reaches the broker and the account is halted
