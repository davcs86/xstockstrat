# Durable per-service business rules for xstockstrat-ui, promoted from feature 226's
# acceptance.feature at launch (Constitution C-16). Source-feature provenance is carried on every
# scenario's `@feature-226` tag. These are the guarantees a future feature must not silently break.

Feature: fix-otel-trace-export
  xstockstrat-ui registers its Next.js instrumentation hook from src/ and exports traces over OTLP/HTTP.

  @AC-2 @FR-2 @regression @feature-226
  Scenario: The UI starts telemetry from its init hook and exports over OTLP/HTTP
    Given the xstockstrat-ui server runtime is "nodejs" and OTEL_ENABLED is "true"
    And OTEL_EXPORTER_OTLP_ENDPOINT is "http://<otlp-receiver>/otlp"
    When SvelteKit runs the init hook of src/hooks.server.ts as the server starts
    Then telemetry initialises and logs "[otel] tracing enabled"
    And spans are exported to "/otlp/v1/traces"
