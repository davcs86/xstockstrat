# Implementation Spec: fix-push-endpoint-validation

**Status**: `done`
**Created**: 2026-12-27
**Feature**: `docs/roadmap/features/408-fix-push-endpoint-validation/feature.md`
**Total Steps**: 1

---

### Step 1 — service: check the endpoint at registration and the address at the dial

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `internal/webpush/endpoint.go`, `internal/service/notify.go`, `internal/outbound/push.go`, `internal/outbound/errors.go` — modify
- `internal/outbound/publicaddr.go` — create
- the tests beside them, `internal/push/dispatcher_test.go`, `internal/delivery/wire_test.go`, `internal/service/golden_dbtest_test.go` — modify

**Reviewers**: service owner — URL and address rule
**TDD**: `red-green required`
**Covers**: `AC-1, AC-2, AC-3`

**Verification**: `GOWORK=off go test -race ./...`, `go test -race -tags dbtest -p 1 ./internal/service ./internal/repository` with
`NOTIFY_DB_TEST_URL` set, and `golangci-lint run ./...`

---

## Deviation Log

None.
