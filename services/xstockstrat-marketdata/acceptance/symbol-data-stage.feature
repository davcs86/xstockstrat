# Promoted from docs/roadmap/features/368-symbol-data-stage/acceptance.feature at launch
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-368` tag.
# Durable business rules xstockstrat-marketdata guarantees for the post-close calendar RPC,
# BackfillBars returning the written bars quietly for the stage, and EDGAR as the default snapshot source.

Feature: symbol-data-stage
  As the platform operator, I want a daily data stage on the analysis job graph that brings every
  universe symbol's bars and fundamentals up to date and records a coverage verdict per symbol,
  so that evaluation runs only on complete data and no backfill is manual.

  @AC-13 @FR-7 @feature-368
  Scenario: A deployment with no stored source serves EDGAR
    Given no stored row exists for marketdata.fundamentals.snapshot_source
    When the fundamentals of the SEC filer "AAPL" are requested
    Then the returned snapshot has source "edgar"

  @AC-14 @FR-7 @feature-368
  Scenario: A non-filer falls back to the vendor
    Given marketdata.fundamentals.snapshot_source is "edgar"
    And "TSM" has no producible EDGAR snapshot
    When the fundamentals of "TSM" are requested
    Then the returned snapshot has the configured vendor as its source

  @AC-37 @FR-10 @feature-368
  Scenario: The calendar RPC answers after the close
    When GetLastClosedSession is called with as_of 2026-11-27 16:15
    Then it returns session date "2026-11-27"
    And closed_at 2026-11-27T21:00:00Z, day_start 2026-11-27T05:00:00Z and day_end 2026-11-28T04:59:59Z

  @AC-48 @FR-11 @feature-368
  Scenario: Stage fetches append no ledger events
    When marketdata receives a BackfillBars call carrying the caller "analysis-data-stage" from the analysis service identity
    Then no "marketdata.backfill.started", "marketdata.backfill.completed" or "marketdata.backfill.failed" event is appended
    When marketdata receives a BackfillBars call without that caller
    Then "marketdata.backfill.started" and "marketdata.backfill.completed" are appended

  @AC-58 @FR-13 @feature-368
  Scenario: BackfillBars returns the written bars only on request
    When marketdata receives a one-day BackfillBars call for "AAPL" with return_bars set
    Then the response carries the written bar of "AAPL"
    When marketdata receives the same call without return_bars
    Then the response carries no bars
    When marketdata receives a 10-day BackfillBars call with return_bars set
    Then the call is rejected with INVALID_ARGUMENT
