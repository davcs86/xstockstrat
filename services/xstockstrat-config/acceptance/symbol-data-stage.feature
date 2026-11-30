# Promoted from docs/roadmap/features/368-symbol-data-stage/acceptance.feature at launch
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-368` tag.
# Durable business rules xstockstrat-config guarantees: the seeded default of
# marketdata.fundamentals.snapshot_source changes to edgar without changing any stored value.

Feature: symbol-data-stage
  As the platform operator, I want a daily data stage on the analysis job graph that brings every
  universe symbol's bars and fundamentals up to date and records a coverage verdict per symbol,
  so that evaluation runs only on complete data and no backfill is manual.

  @AC-21 @FR-7 @feature-368
  Scenario: A stored source value is not changed by the feature
    Given the stored global value of marketdata.fundamentals.snapshot_source is "vendor" in production
    When the feature is deployed
    Then the stored value is still "vendor"
    And the key's seeded default is "edgar"
    And the fundamentals of "AAPL" are served with the configured vendor as their source
