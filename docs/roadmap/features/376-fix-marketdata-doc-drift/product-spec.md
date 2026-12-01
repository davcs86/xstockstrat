# Product Spec: fix-marketdata-doc-drift

**Type**: bug
**GitHub Issue**: n/a (Issues disabled) — defect report `docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-30

---

## Problem Statement

**Who is affected:** AI agents and developers who read the xstockstrat-marketdata docs and code
comments to learn the `ohlcv.timeframe` vocabulary, the service's transport, and where config keys are
read. A stale doc leads them to a wrong assumption, for example that `1m`/`5m` bars are stored.

**Observed** (defect report 2026-10-19, re-verified on `main-dev` @ `c1d66ca3b` on 2026-11-30)

1. **Migration 001 column comment (live).** In `migrations/001_marketdata_hypertables.up.sql`, the
   `timeframe` column of `marketdata.ohlcv` has the inline comment `-- '1m','5m','1h','1d'`. The
   canonical stored set is `15m`/`1h`/`1d` (`internal/timeframe#ToCanonical`). `1m` and `5m` are
   deprecated and cannot be resolved, and `15m` is missing. No marketdata doc records that this comment
   is superseded.
2. **Handler doc comment (already fixed).** The report said `MarketDataHandler` "implements both the
   Connect-RPC and gRPC service interfaces". Commit `adf411c3` (#1504) fixed the comment. It now says
   the handler keeps the Connect signatures but is served only over native gRPC
   (`internal/handler/marketdata_handler.go#MarketDataHandler`). The marketdata
   `docs/context-constitution-findings.md` records it as RESOLVED 2026-11-10.
3. **CLAUDE.md citation (already fixed).** The report said the `fmp.enabled` row cited
   `fundamentalsEnabled()` at a bare line number. The row now names `fundamentalsEnabled()` and
   `internal/service/marketdata_service.go` without a line number
   (`services/xstockstrat-marketdata/CLAUDE.md`, Config Keys table, `fmp.enabled` row).

**Expected**

Every marketdata read surface either gives the timeframe vocabulary as `15m`/`1h`/`1d` or marks the
migration 001 inline comment as superseded. Items 2 and 3 stay fixed.

## Reproduction Steps

1. Read the `timeframe` column line in `migrations/001_marketdata_hypertables.up.sql` and compare it with
   `internal/timeframe#ToCanonical`.
2. Search `services/xstockstrat-marketdata/CLAUDE.md` and `services/xstockstrat-marketdata/docs/` for a
   note that the migration 001 comment is superseded. No such note exists.

## Root Cause Hypothesis

Nobody updated the migration 001 comment when features 053, 080 and 143 changed the timeframe
vocabulary. Migration 001 is already applied. Floor **F-01** forbids editing it, and
`scripts/check-migration-order.py` rejects any modified up-file in CI. The drift can therefore only be
recorded outside the migration.

Evidence: `docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md` § Evidence, and the migration
001 row in § Documentation that lies of `services/xstockstrat-marketdata/docs/context-constitution-findings.md`.

## Functional Requirements

- **FR-1**: `services/xstockstrat-marketdata/migrations/001_marketdata_hypertables.up.sql` stays
  byte-identical to `main-dev` (F-01). No file under `services/xstockstrat-marketdata/migrations/` is
  added, modified or deleted.
- **FR-2**: A marketdata doc that agents read for the timeframe vocabulary says that the migration 001
  inline comment `'1m','5m','1h','1d'` is historical and superseded. It also says that the canonical
  stored set is `15m`/`1h`/`1d`, per `internal/timeframe`. The doc is either the § Timeframe vocabulary
  paragraph of the service `CLAUDE.md` or `docs/context-constitution.md`, and design chooses which.
- **FR-3**: The migration 001 row in § Documentation that lies of
  `services/xstockstrat-marketdata/docs/context-constitution-findings.md` is marked resolved. It gives
  the disposition "leave-and-record (F-01)" and points to the FR-2 note instead of saying "Fix the
  comment".
- **FR-4**: This is a regression guard. HEAD already meets it, so no edit is expected. The
  `MarketDataHandler` doc comment says the handler is served only over native gRPC. It does not claim
  that the handler implements a Connect-RPC (HTTP) service.
- **FR-5**: This is a regression guard. HEAD already meets it, so no edit is expected. The `fmp.enabled`
  row in `services/xstockstrat-marketdata/CLAUDE.md` names `fundamentalsEnabled` and
  `internal/service/marketdata_service.go` without a line number.

## Consumer Surface(s)

None — this change is internal/platform-only. It edits only documentation that agents and developers
read: the service `CLAUDE.md` and files under `docs/`. No UI route, MCP tool, RPC, config key or runtime
behavior changes (C-14).

## Affected Services

xstockstrat-marketdata

## Fix Scope

- [x] No proto changes
- [x] No DB migration changes. Migration 001 stays untouched (F-01) and no new migration is added
- [x] No config key changes. `marketdata.fmp.enabled` is only cited, not changed
- [x] Docs only: the FR-2 note and the FR-3 update to the findings row

## Acceptance Criteria

See `acceptance.feature`:

- @AC-1 covers FR-1, FR-2 and FR-3.
- @AC-2 covers FR-4.
- @AC-3 covers FR-5.

@AC-1 must fail against the current docs and pass after the fix (Constitution **C-15**). @AC-2 and
@AC-3 are regression guards for items that `main-dev` already fixed, so they pass at HEAD and must keep
passing; they cannot fail against the buggy docs. In addition, CI `check-migration-order.py` passes
against `main-dev` with no migration diff.

## Open Questions

- [x] **Resolved 2026-11-30:** should migration 001 be edited in place, or left alone with the drift
  recorded elsewhere? Decision: leave it and record the drift.
  - Floor F-01 forbids editing an applied `.up.sql`, and the CI gate
    `scripts/check-migration-order.py` rejects a modified up-file. A comment-only edit still counts as a
    modification, so in-place editing is ruled out.
  - A new `COMMENT ON COLUMN` migration would change DB schema metadata just to fix a doc. It would need
    DBA approval and goes beyond a SEV-3 doc fix, so it is out of scope.
  - Design picks where the record goes (FR-2).

## Out of Scope

- Any edit to `migrations/001_marketdata_hypertables.up.sql` or to any other applied migration
- Any new migration, including a `COMMENT ON COLUMN marketdata.ohlcv.timeframe` migration
- Any change to Go code, proto, config keys or runtime behavior
- Editing the `MarketDataHandler` comment or the CLAUDE.md `fmp.enabled` row again. Both are already
  fixed, and FR-4 and FR-5 only guard them
- Closing the defect report sidecar, which happens at feature close-out rather than in this spec
