# Implementation Spec: fix-watchdog-whole-position

**Status**: `done`
**Created**: 2026-12-28
**Feature**: `docs/roadmap/features/416-fix-watchdog-whole-position/feature.md`
**Total Steps**: 1

---

### Step 1 — service: close only the entry's shares

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `internal/service/trading.go` — modify
- `internal/service/trading_watchdog_memory_test.go` — create
- `internal/service/trading_flatten_rejection_test.go`, `trading_account_mode_test.go`, `trading_broker_unreachable_test.go`, `trading_telemetry_test.go`,
  `trading_register_sync_test.go`, `trading_watchdog_lost_entry_test.go`, `trading_fill_during_cancel_test.go` — modify
- `acceptance/alpaca-adaptive-rate-limit.feature`, `acceptance/signal-map-instrumentation.feature`, `acceptance/fix-watchdog-restart-flatten.feature`,
  `CLAUDE.md`, `docs/context-constitution.md` — modify
- `docs/runbooks/live-paper-accounts-rollout.md`, `docs/runbooks/position-fold-cutover.md`, `docs/patterns/config-governance.md`,
  `scripts/tests/test_live_paper_docs_wording.py` — modify

**Reviewers**: service owner — when an order is sent, how large it is, and what halts
**TDD**: `red-green required`
**Covers**: `AC-1` to `AC-9`

**Verification**: `GOWORK=off go test -race ./...`, `golangci-lint run ./...` and the script tests

---

## Deviation Log

None.
