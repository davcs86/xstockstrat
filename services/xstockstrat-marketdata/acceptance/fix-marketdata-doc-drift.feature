# Promoted from docs/roadmap/features/376-fix-marketdata-doc-drift/acceptance.feature at integration
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-376` tag.
# Durable business rules xstockstrat-marketdata already guarantees — a rule enters only by promotion
# from a reviewed feature acceptance.feature, never by hand-authoring.

Feature: fix-marketdata-doc-drift (bug fix)
  Regression guard: marketdata docs record the superseded migration 001 timeframe comment without editing the
  applied migration, describe the handler as native gRPC only, and cite fundamentalsEnabled by symbol.

  @AC-1 @FR-1 @FR-2 @FR-3 @regression @feature-376
  Scenario: The stale migration 001 timeframe comment is recorded as superseded without editing the applied migration
    Given the canonical stored timeframe set is `15m`, `1h`, `1d` (`internal/timeframe#ToCanonical`)
    And `migrations/001_marketdata_hypertables.up.sql` is applied and carries the inline comment `'1m','5m','1h','1d'` on the `marketdata.ohlcv` `timeframe` column
    When an agent reads the § Timeframe vocabulary paragraph of `services/xstockstrat-marketdata/CLAUDE.md`
    Then that paragraph states that the migration `001_marketdata_hypertables` inline comment is historical and superseded, alongside the canonical stored set `15m`, `1h`, `1d`
    And the migration 001 row is absent from § Documentation that lies in `docs/context-constitution-findings.md`
    And one § Resolved bullet in that file, dated the day the fix lands, carries `leave-and-record (F-01)` and `(feature 376)`
    And `migrations/001_marketdata_hypertables.up.sql` is byte-identical to `main-dev` and no file under `services/xstockstrat-marketdata/migrations/` is added, modified or deleted

  @AC-2 @FR-4 @regression @feature-376
  Scenario: The MarketDataHandler doc comment names only the native gRPC surface
    Given the marketdata service exposes gRPC only (the HTTP/Connect server was removed)
    When an agent reads the `MarketDataHandler` doc comment in `internal/handler/marketdata_handler.go`
    Then the comment says the handler is served only over native gRPC
    And the comment does not claim the handler implements a Connect-RPC (HTTP) service

  @AC-3 @FR-5 @regression @feature-376
  Scenario: The CLAUDE.md fmp.enabled row cites fundamentalsEnabled by symbol, not by line number
    Given `fundamentalsEnabled` is defined in `internal/service/marketdata_service.go`
    When an agent reads the `fmp.enabled` row of the Config Keys table in `services/xstockstrat-marketdata/CLAUDE.md`
    Then the row names `fundamentalsEnabled` and `internal/service/marketdata_service.go`
    And the row carries no `:<line>` or `L<line>` line number for that citation
