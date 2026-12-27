# Promoted from docs/roadmap/features/409-fix-config-bad-int-row/acceptance.feature (C-16).
Feature: fix-config-bad-int-row (config)
  A stored number that cannot be read costs its own key only, and SetConfig cannot store one.

  @AC-1 @FR-1 @regression @feature-409
  Scenario Outline: A bad int row is left out of the snapshot
    Given global staging rows in namespace "acme": "n" (int "<text>") and "k" (string "x")
    When GetConfig and WatchConfig are called with namespace "acme"
    Then both answer with "k" = "x", without "n" in values or changed_keys
    And an ERROR log names namespace "acme", key "n" and env "staging", without the text

    Examples:
      | text                |
      | abc                 |
      |                     |
      | 9223372036854775808 |

  @AC-2 @FR-2 @regression @feature-409
  Scenario: A user's bad int row leaves the global value in force
    Given in namespace "acme" the global row "m" (int "5") and user "u-7"'s row "m" (int "")
    When GetConfig is called with namespace "acme" and user_id "u-7"
    Then "m" carries int_val 5
    And an ERROR log names key "m" and userId "u-7"

  @AC-3 @FR-3 @regression @feature-409
  Scenario Outline: SetConfig refuses a value the stored type cannot hold
    Given the global staging row "<type>" with value_type "<type>" in namespace "acme"
    When an admin calls SetConfig for "<type>" with string_val "<text>"
    Then the call fails with INVALID_ARGUMENT "acme.<type> is stored as <type> and cannot hold the value sent"
    And the stored row is unchanged

    Examples:
      | type  | text  |
      | int   | abc   |
      | int   | 12abc |
      | int   | 9.5   |
      | float | 1.5x  |
      | float | NaN   |
      | bool  | yes   |

  @AC-4 @FR-3 @feature-409
  Scenario: A user's first value is held to the global row's type
    Given the global staging row "limit" with value_type "int" in namespace "acme" and no row of user "u-7"
    When user "u-7" calls SetConfig for "limit" with user_id "u-7" and string_val "abc"
    Then the call fails with INVALID_ARGUMENT "acme.limit is stored as int and cannot hold the value sent"
