# Promoted from docs/roadmap/features/386-indicators-warm-sandbox-pool/acceptance.feature
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-386` tag.
# Durable business rules xstockstrat-indicators already guarantees — a rule enters only by promotion
# from a reviewed feature acceptance.feature, never by hand-authoring.
#
# Backed by: tests/test_execute_formula_warm_pool.py (AC-1..AC-9, AC-11); tests/test_sandbox_isolation.py (AC-2..AC-4); tests/test_warm_pool.py (AC-7, AC-9).

Feature: xstockstrat-indicators — warm single-use sandbox pool
  With "sandbox.warm_pool_enabled" on, at most one pre-started single-use child serves the next
  ExecuteFormula; every sandbox guard, the concurrency bound and live config still hold.

  Background:
    Given xstockstrat-indicators runs with "sandbox.max_concurrent" = 4
    And "indicators.sandbox.warm_pool_enabled" is set to true (the code default is false)

  @AC-1 @FR-1 @FR-8 @feature-386
  Scenario: A formula served by a ready child skips the interpreter and numpy/pandas start
    Given a ready sandbox child that has finished importing "numpy,pandas"
    When ExecuteFormula runs the seeded formula "fundamentals_value_quality" on 252 daily bars
    Then the result equals the result of the same call on the cold path
    And "indicators_sandbox_executions_total" increments with path "warm"
    And the recorded "indicators_sandbox_duration_seconds" sample is below 1.0 s on the CI fixture
    And "indicators_sandbox_queue_wait_seconds" records one sample for the call

  @AC-2 @FR-2 @feature-386
  Scenario: A child never runs a second formula
    Given user "u-1" runs formula F1 that sets a module-level global "LEAK = 42"
    When user "u-2" then runs formula F2 that reads "LEAK"
    Then F2 fails with a runtime error naming "LEAK" as undefined
    And the process id that ran F1 no longer exists when F2 starts

  @AC-3 @FR-3 @feature-386
  Scenario Outline: The warm path keeps every sandbox guard
    Given a ready sandbox child
    When ExecuteFormula runs a formula that tries to <attack>
    Then the call fails with error class "<error_class>"
    And the same formula fails with the same class on the cold path

    Examples:
      | attack                                        | error_class    |
      | open "/proc/1/environ" for reading           | runtime_error  |
      | import "socket"                               | import_blocked |
      | allocate 512 MiB with memory_bytes 134217728  | memory_exceeded|
      | loop forever with timeout_ms 1000             | timeout        |

  @AC-4 @FR-3 @feature-386
  Scenario: The child still drops to the distinct UID before running the formula
    Given a ready sandbox child with process id P
    When ExecuteFormula hands it a formula
    Then the real and effective uid of process P read from /proc/P/status by the test harness are 65534

  @AC-5 @FR-4 @feature-386
  Scenario: No ready child falls back to a cold spawn without refusing
    Given all 4 sandbox slots hold running formulas and no child is ready
    When a fifth ExecuteFormula request arrives
    Then it waits for a slot exactly as on the cold path and then succeeds
    And "indicators_sandbox_executions_total" increments with path "cold"

  @AC-6 @FR-4 @feature-386
  Scenario: A replacement child starts after one is handed a formula
    Given 1 ready sandbox child and 0 running children
    When it is handed a formula
    Then within 10 seconds a new ready child exists

  @AC-7 @FR-5 @feature-386
  Scenario: Live children never exceed the concurrency bound
    Given 50 ExecuteFormula requests arrive within 1 second
    Then the number of live sandbox children (pre-starting, ready and running) never exceeds 4

  @AC-11 @FR-6 @feature-386
  Scenario: With the code default no child is pre-started
    Given "indicators.sandbox.warm_pool_enabled" has no stored row
    When xstockstrat-indicators starts and serves 5 ExecuteFormula calls
    Then no sandbox child exists between calls
    And all 5 calls increment path "cold"

  @AC-8 @FR-6 @feature-386
  Scenario: The kill switch returns every request to the cold path without a restart
    Given a ready or pre-starting sandbox child
    When "indicators.sandbox.warm_pool_enabled" is set to false through SetConfig
    Then that child exits without running any formula
    And the next 10 ExecuteFormula calls all increment path "cold"

  @AC-9 @FR-7 @feature-386
  Scenario: A config change retires the child prepared for the old value
    Given a ready or pre-starting sandbox child started with "sandbox.allowed_imports" = "numpy,pandas,math,statistics"
    When "sandbox.allowed_imports" is set to "numpy,math"
    Then that child exits without running any formula
    And every ready child started after the change was started with "numpy,math"
    And a formula importing "pandas" then fails with "import_blocked"
