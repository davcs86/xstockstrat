# Implementation Spec: fix-inactive-bracket-stop

**Status**: `done`
**Created**: 2026-12-28
**Feature**: `docs/roadmap/features/417-fix-inactive-bracket-stop/feature.md`
**Total Steps**: 1

---

### Step 1 — service: record an Alpaca bracket at the complete fill

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `internal/service/trading.go` — modify
- `internal/service/trading_partial_entry_test.go` — create
- `internal/service/trading_bracket_test.go` — modify (the shared filled order now has the status FILLED)
- `acceptance/fix-bracket-legs-unknown.feature`, `docs/reconciliation.md`, `CLAUDE.md` — modify
- `docs/runbooks/live-paper-accounts-rollout.md` — modify

**Reviewers**: service owner — when a stop is shown and when the owner is told
**TDD**: `red-green required`
**Covers**: `AC-1` to `AC-7`

**Verification**: `GOWORK=off go test -race ./...`, `golangci-lint run ./...` and the script tests

---

## Deviation Log

None.
