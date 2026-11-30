# Product Spec: fix-marketdata-doc-drift

**Type**: bug
**GitHub Issue**: n/a (Issues disabled) — defect report `docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-30

---

## Problem Statement

**Observed**

1. **Migration 001 column comment** lists `'1m','5m','1h','1d'` for `ohlcv.timeframe`. The canonical
   stored set is `15m`/`1h`/`1d`: 1m and 5m are deprecated and unresolvable, and 15m is missing.
2. **Handler doc comment** says `MarketDataHandler` "implements both the Connect-RPC and gRPC service
   interfaces". The service is gRPC-only, and the HTTP/8053 Connect server was removed.
3. **CLAUDE.md line cite**: the `marketdata.fmp.enabled` row cites
   `fundamentalsEnabled()` at `internal/service/marketdata_service.go:1143`. The function is now
   defined at L1638.

**Expected**

The comments describe the current timeframe vocabulary and the gRPC-only surface, and the CLAUDE.md
row cites the symbol (`#fundamentalsEnabled`) instead of a line number.

## Reproduction Steps

1. Read `migrations/001_marketdata_hypertables.up.sql:11` and compare it with `internal/timeframe`.
2. Read `internal/handler/marketdata_handler.go:19-20` and compare it with the CLAUDE.md § Ports note (gRPC-only).
3. Read `CLAUDE.md:78`, then open `marketdata_service.go:1143`. It is not `fundamentalsEnabled`, which is at `:1638`.

## Root Cause Hypothesis

These comments were not updated when features 053/080/143 (timeframes) and the HTTP-port removal
landed. The CLAUDE.md citation is a bare line number that drifted as the file grew.

Evidence (path:line as recorded in the report): see `docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md` § Evidence.

## Affected Services

xstockstrat-marketdata

## Fix Scope

- [x] No proto changes anticipated
- [ ] **Open:** item 1 touches `migrations/001_marketdata_hypertables.up.sql` (applied) — root CLAUDE.md forbids editing an applied migration; design decides edit-in-place (comment-only) vs. leave-and-record
- [x] No config key changes anticipated

(Update after investigation — remove or replace each item as needed)

## Acceptance Criteria

See `acceptance.feature` — the regression scenario(s) that must fail on the buggy behavior and pass
after the fix (Constitution **C-15**). Plus: existing tests pass; affected service(s) smoke-tested on
dev.

## Out of Scope

- Refactoring unrelated to the bug
- Performance improvements unrelated to the fix
