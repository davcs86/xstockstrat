Feature: fix-ledger-first-connect-resync
  A stream opened while the ledger's listener has never been connected does not lose events silently.

  @AC-1 @FR-1 @regression
  Scenario: The first successful listener connect ends the streams opened before it
    Given the ledger serves while its listener's first connect has failed
    And a StreamEvents subscriber S1 is open and event A is appended
    When the listener connects for the first time
    Then S1 ends with status OK, so that its client replays from its last sequence and receives A
    And ledger.notify.listener_reconnects has not increased

  @AC-2 @FR-2
  Scenario: A stream opened after the first connect stays open
    Given the listener has connected for the first time
    When a subscriber S2 opens and event B is appended
    Then S2 receives B and stays open
