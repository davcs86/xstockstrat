# Product Spec: fix-go-otlp-debug-logs

**Type**: bug
**Severity**: SEV-3
**Created**: 2026-12-25

---

## Problem Statement

`docs/reports/2026-12-25-go-otlp-log-bridge-exports-debug-defect.md`. DEBUG lines in 24 hours on staging: portfolio 31,862 of 33,153 (96%), trading 17,190 of
71,000, marketdata 8,604 of 50,272.

## Functional Requirements

FR-1. `WrapLogHandler` exports INFO and above over OTLP and drops DEBUG, for the logger itself and for
loggers derived with `With` and `WithGroup`. Stdout output does not change. The four copies of
`logbridge.go` stay byte-identical.

## Root Cause

`otelslog.NewHandler` has no level option and accepts every level; `slog.NewMultiHandler` asks each
handler separately, so stdout's INFO default never applied to the export side.

## Affected Services

`xstockstrat-trading`, `xstockstrat-portfolio`, `xstockstrat-marketdata`, `xstockstrat-ledger`. The
services being ported to Go (features 394 to 397) take the fixed copy when they merge `main-dev`.

## Fix Scope

- [x] No proto changes
- [x] No database migrations
- [x] No config key changes

## Acceptance Criteria

See `acceptance.feature`.

## Out of Scope

- Changing or removing any DEBUG call site; making the level configurable.
