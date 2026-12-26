# Durable per-service business rules for xstockstrat-ledger, promoted from feature 274's
# acceptance.feature at launch (Constitution C-16). Source-feature provenance is carried on every
# scenario's `@feature-274` tag. These are the guarantees a future feature must not silently break.

Feature: otel-metrics-logs-export
  xstockstrat-ledger bridges its service logger to OTLP without changing stdout.

  # Changed by @feature-393 (ledger-go-port), operator-signed 2026-12-25: slog replaces winston; bound test TestStdoutLineUnchangedByLogBridge.
  @AC-4 @FR-3 @regression @feature-274
  Scenario: Stdout logging is unchanged when the OTLP log bridge is active
    Given xstockstrat-ledger runs with OTEL_ENABLED="true"
    When it logs "event appended" at INFO through its service logger
    Then stdout contains the same line in the same format it had with OTEL_ENABLED="false"
