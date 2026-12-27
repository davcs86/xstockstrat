# Implementation Spec: fix-rejected-replacement-fill

**Status**: `done`
**Created**: 2026-12-27
**Feature**: `docs/roadmap/features/413-fix-rejected-replacement-fill/feature.md`
**Total Steps**: 1

---

### Step 1 — service: follow a rejected replacement back to its original

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `internal/broker/broker.go`, `internal/broker/alpaca.go`, `internal/telemetry/otel.go`, `internal/service/trading.go` — modify
- `internal/broker/alpaca_test.go`, `internal/service/trading_reconciliation_test.go`, `internal/service/trading_replace_id_test.go`,
  `internal/service/trading_cancel_not_cancelable_test.go`, `internal/service/trading_fill_during_cancel_test.go` — modify
- `CLAUDE.md`, `docs/reconciliation.md`, `acceptance/live-paper-any-environment.feature`, `docs/runbooks/live-paper-accounts-rollout.md`,
  `scripts/tests/test_live_paper_docs_wording.py` (pins the runbook sentence that changed) — modify

**Reviewers**: service owner — the states of the original
**TDD**: `red-green required`
**Covers**: `AC-1, AC-2, AC-3, AC-4, AC-5, AC-6, AC-7, AC-8, AC-9`

**Verification**: `GOWORK=off go test -race ./...` and `golangci-lint run ./...`

---

## Deviation Log

None.
