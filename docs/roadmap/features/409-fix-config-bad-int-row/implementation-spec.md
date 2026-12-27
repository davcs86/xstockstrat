# Implementation Spec: fix-config-bad-int-row

**Status**: `done`
**Created**: 2026-12-27
**Feature**: `docs/roadmap/features/409-fix-config-bad-int-row/feature.md`
**Total Steps**: 1

---

### Step 1 — service: skip an unreadable int on read, refuse a misfit on write

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `internal/value/namespace.go`, `internal/value/write.go`, `internal/rules/decision.go`, `internal/repository/config.go` — modify
- `internal/service/config.go`, `internal/service/write.go`, `internal/service/status.go`, `internal/feed/{feed,queue,subscriber}.go` — modify
- the tests beside them and `internal/testdata/golden/{read,watch,write}.json` (overrides only) — modify

**Reviewers**: service owner — the write rule
**TDD**: `red-green required`
**Covers**: `AC-1, AC-2, AC-3, AC-4`

**Verification**: `GOWORK=off go test -race ./...`, `go test -tags dbtest -race -p 1 ./internal/repository/... ./internal/service/... ./cmd/...`
with `CONFIG_DB_TEST_URL` set, and `golangci-lint run ./...`

---

## Deviation Log

None.
