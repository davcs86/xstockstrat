Feature: fix-marketdata-doc-drift (bug fix)
  Regression guard for defect report docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md`): marketdata doc drift.
  Open: the migration 001 timeframe comment (@AC-1). Already fixed on main-dev and guarded only: the handler Connect-RPC comment (@AC-2) and the CLAUDE.md line cite (@AC-3).

  @AC-1 @FR-1 @FR-2 @FR-3 @regression
  Scenario: The stale migration 001 timeframe comment is recorded as superseded without editing the applied migration
    Given the canonical stored timeframe set is `15m`, `1h`, `1d` (`internal/timeframe#ToCanonical`)
    And `migrations/001_marketdata_hypertables.up.sql` is applied and carries the inline comment `'1m','5m','1h','1d'` on the `marketdata.ohlcv` `timeframe` column
    When an agent reads the § Timeframe vocabulary paragraph of `services/xstockstrat-marketdata/CLAUDE.md`
    Then that paragraph states that the migration `001_marketdata_hypertables` inline comment is historical and superseded, alongside the canonical stored set `15m`, `1h`, `1d`
    And the migration 001 row is absent from § Documentation that lies in `docs/context-constitution-findings.md`
    And one § Resolved bullet in that file, dated the day the fix lands, carries `leave-and-record (F-01)` and `(feature 376)`
    And `migrations/001_marketdata_hypertables.up.sql` is byte-identical to `main-dev` and no file under `services/xstockstrat-marketdata/migrations/` is added, modified or deleted

  @AC-2 @FR-4 @regression
  Scenario: The MarketDataHandler doc comment names only the native gRPC surface
    Given the marketdata service exposes gRPC only (the HTTP/Connect server was removed)
    When an agent reads the `MarketDataHandler` doc comment in `internal/handler/marketdata_handler.go`
    Then the comment says the handler is served only over native gRPC
    And the comment does not claim the handler implements a Connect-RPC (HTTP) service

  @AC-3 @FR-5 @regression
  Scenario: The CLAUDE.md fmp.enabled row cites fundamentalsEnabled by symbol, not by line number
    Given `fundamentalsEnabled` is defined in `internal/service/marketdata_service.go`
    When an agent reads the `fmp.enabled` row of the Config Keys table in `services/xstockstrat-marketdata/CLAUDE.md`
    Then the row names `fundamentalsEnabled` and `internal/service/marketdata_service.go`
    And the row carries no `:<line>` or `L<line>` line number for that citation
