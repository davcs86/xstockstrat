# Implementation Spec: fix-config-boot-listener-reconnect

**Status**: `done`
**Created**: 2026-12-27
**Feature**: `docs/roadmap/features/410-fix-config-boot-listener-reconnect/feature.md`
**Total Steps**: 1

---

### Step 1 — service: arm the reconnect from the first connection on

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `internal/feed/listener.go`, `internal/feed/feed.go`, `internal/feed/listener_test.go` — modify

**Reviewers**: service owner — boot and reconnect rules
**TDD**: `red-green required`
**Covers**: `AC-1, AC-2, AC-3`

**Verification**: `GOWORK=off go test -race ./...`, `go test -tags dbtest -race -p 1 ./internal/repository/... ./internal/service/... ./cmd/...`
with `CONFIG_DB_TEST_URL` set, and `golangci-lint run ./...`

---

## Deviation Log

None.
