Feature: fix-marketdata-doc-drift (bug fix)
  Regression guard for defect report docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md: marketdata doc drift (migration 001 timeframe comment, handler Connect-RPC comment, stale CLAUDE.md line cite).

  @AC-1 @regression
  Scenario: The marketdata docs describe the current timeframe vocabulary, the gRPC-only surface and a symbol-anchored citation
    Given the canonical stored timeframe set is `15m`, `1h`, `1d` (`internal/timeframe`)
    And the service exposes gRPC only (no HTTP/Connect server)
    When an agent reads the `ohlcv.timeframe` documentation, the `MarketDataHandler` doc comment and the CLAUDE.md `marketdata.fmp.enabled` row
    Then no read surface lists `1m` or `5m` as a stored timeframe or omits `15m`
    And the `MarketDataHandler` comment names only the gRPC service interface
    And the CLAUDE.md row cites `internal/service/marketdata_service.go#fundamentalsEnabled` with no bare line number
