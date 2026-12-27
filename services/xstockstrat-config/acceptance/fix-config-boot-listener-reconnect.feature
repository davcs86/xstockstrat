# Promoted from docs/roadmap/features/410-fix-config-boot-listener-reconnect/acceptance.feature (C-16).
Feature: fix-config-boot-listener-reconnect (config)
  The config service gets its change feed back whenever it loses it, also while it boots.

  @AC-1 @FR-1 @regression @feature-410
  Scenario: A listener lost during the boot load is replaced
    Given the config service is booting and its first load is waiting on the database
    When the LISTEN connection is terminated and the load then succeeds
    Then the service serves, and it listens again after the normal backoff of 1 s
    And an open WatchConfig subscriber receives a DELTA after the reload that follows the reconnect
    And a later SetConfig reaches that subscriber by notification, not by the 300 s backstop
    And config.listener_up is 1 and config.listener_reconnects has increased by 1

  @AC-2 @FR-2 @feature-410
  Scenario: A reconnect that fails during the boot does not fail the boot
    Given the LISTEN connection was lost during the first load
    When two reconnect attempts fail before the load succeeds
    Then the service boots, and the next attempt replaces the listener

  @AC-3 @FR-3 @feature-410
  Scenario: A failed first load still ends the boot
    Given the LISTEN connection was lost during the first load
    When the load fails
    Then the boot fails with the load's error and no reconnect is attempted
