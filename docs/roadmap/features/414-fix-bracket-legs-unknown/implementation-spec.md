# Implementation Spec: fix-bracket-legs-unknown

**Status**: `done`
**Created**: 2026-12-27
**Feature**: `docs/roadmap/features/414-fix-bracket-legs-unknown/feature.md`
**Total Steps**: 1

---

### Step 1 — service: know a leg through its entry

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `internal/broker/broker.go`, `internal/broker/alpaca.go`, `internal/service/trading.go` — modify
- `internal/repository/trading_repo.go` — modify (comment)
- `internal/broker/alpaca_test.go`, `internal/service/trading_reconciliation_test.go` — modify
- `docs/reconciliation.md` — modify

**Reviewers**: service owner — which legs still halt
**TDD**: `red-green required`
**Covers**: `AC-1, AC-2, AC-3, AC-4`

**Verification**: `GOWORK=off go test -race ./...` and `golangci-lint run ./...`

---

## Deviation Log

None.
