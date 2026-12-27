# Implementation Spec: fix-listalerts-limit-cap

**Status**: `done`
**Created**: 2026-12-27
**Feature**: `docs/roadmap/features/412-fix-listalerts-limit-cap/feature.md`
**Total Steps**: 1

---

### Step 1 — service: clamp the limit

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `internal/service/notify.go`, `internal/service/notify_test.go` — modify

**Reviewers**: service owner — the maximum
**TDD**: `red-green required`
**Covers**: `AC-1, AC-2`

**Verification**: `GOWORK=off go test -race ./...`, `go test -race -tags dbtest -p 1 ./internal/service ./internal/repository` with
`NOTIFY_DB_TEST_URL` set, and `golangci-lint run ./...`

---

## Deviation Log

None.
