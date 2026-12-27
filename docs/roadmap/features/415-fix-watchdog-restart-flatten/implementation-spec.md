# Implementation Spec: fix-watchdog-restart-flatten

**Status**: `done`
**Created**: 2026-12-27
**Feature**: `docs/roadmap/features/415-fix-watchdog-restart-flatten/feature.md`
**Total Steps**: 1

---

### Step 1 — service: protect a position whose entry is not in memory

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `internal/broker/broker.go`, `internal/broker/alpaca.go` — modify (symbol and side of a listed order)
- `internal/service/trading.go` — modify
- `internal/service/trading_watchdog_lost_entry_test.go` — create
- `internal/service/trading_watchdog_restart_test.go`, `internal/service/trading_telemetry_test.go` — modify
- `acceptance/live-paper-any-environment.feature`, `CLAUDE.md` — modify
- `docs/runbooks/live-paper-accounts-rollout.md`, `scripts/tests/test_live_paper_docs_wording.py` — modify

**Reviewers**: service owner — when an order is sent, and what halts
**TDD**: `red-green required`
**Covers**: `AC-1` to `AC-12`

**Verification**: `GOWORK=off go test -race ./...`, `golangci-lint run ./...` and the script tests

---

## Deviation Log

None.
