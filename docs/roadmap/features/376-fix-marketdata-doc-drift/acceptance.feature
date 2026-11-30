Feature: fix-marketdata-doc-drift (bug fix)
  Regression guard for defect report docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md: marketdata doc drift.
  Open: the migration 001 timeframe comment (@AC-1). Already fixed on main-dev and guarded only: the handler Connect-RPC comment (@AC-2) and the CLAUDE.md line cite (@AC-3).

  @AC-1 @FR-1 @FR-2 @FR-3 @regression
  Scenario: The stale migration 001 timeframe comment is recorded as superseded without editing the applied migration
    Given the canonical stored timeframe set is `15m`, `1h`, `1d` (`internal/timeframe#ToCanonical`)
    And `migrations/001_marketdata_hypertables.up.sql` is applied and carries the inline comment `'1m','5m','1h','1d'` on the `marketdata.ohlcv` `timeframe` column
    When an agent reads the marketdata timeframe documentation (the service `CLAUDE.md` § Timeframe vocabulary and `docs/context-constitution.md`)
    Then one of those docs states that the migration 001 inline comment is historical and superseded and that the canonical stored set is `15m`, `1h`, `1d`
    And the migration 001 row in `docs/context-constitution-findings.md` § Documentation that lies is marked resolved with disposition leave-and-record (F-01)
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
