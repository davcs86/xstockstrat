# Implementation Spec: fix-ledger-first-connect-resync

**Status**: `done`
**Created**: 2026-12-27
**Feature**: `docs/roadmap/features/411-fix-ledger-first-connect-resync/feature.md`
**Total Steps**: 1

---

### Step 1 — service: end the open streams on every listener connect

**Status**: `done`
**Service**: `xstockstrat-ledger`
**Files**:
- `internal/notifier/notifier.go`, `internal/notifier/notifier_test.go` — modify
- `internal/notifier/stream.go`, `internal/service/streams.go` — comments only

**Reviewers**: service owner — stream endings
**TDD**: `red-green required`
**Covers**: `AC-1, AC-2`

**Verification**: `GOWORK=off go test -race ./...` and `golangci-lint run ./...`; CI runs the `dbtest` suites on TimescaleDB

---

## Deviation Log

None.
