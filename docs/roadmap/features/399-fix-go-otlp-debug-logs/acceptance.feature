Feature: fix-go-otlp-debug-logs
  The Go services export the same log levels to Grafana Cloud as they write to stdout.

  @AC-1 @FR-1
  Scenario: A Go service does not export DEBUG log records
    Given a Go service with OTEL_ENABLED=true and the OTLP log bridge installed
    When it logs one DEBUG and one INFO line through the default logger, a With logger and a WithGroup logger
    Then the OTLP receiver gets 0 DEBUG records and 3 INFO records
