# Recon: fix-marketdata-doc-drift

**Created**: 2026-11-30
**From**: product-spec.md
**Tree**: origin/feature/fix-marketdata-doc-drift@e3a81a0 (contains origin/main-dev@c1d66ca). The discovery digests were UNSTAMPED, so every `path:line` below was re-grepped on this tree.
**Affected services**: xstockstrat-marketdata

---

## Objective

The inline comment on the `timeframe` column in applied migration 001 still lists `'1m','5m','1h','1d'`. The canonical stored set is `15m`/`1h`/`1d`. F-01 forbids editing that migration, so this docs-only fix adds a "superseded" note to one marketdata doc that agents read (FR-2) and resolves the matching findings row (FR-3). The migrations dir stays byte-identical (FR-1). The handler comment (FR-4) and the CLAUDE.md `fmp.enabled` citation (FR-5) are already fixed at HEAD and are only guarded.

## Codebase Map

- **`xstockstrat-marketdata`** (Go). This is a docs-only fix, so the map lists the doc and comment surfaces, not runtime entry points.
  - Stale comment (must stay untouched, F-01): `services/xstockstrat-marketdata/migrations/001_marketdata_hypertables.up.sql:11`: `timeframe       TEXT            NOT NULL,  -- '1m','5m','1h','1d'`
  - Canonical set source: `ToCanonical`, `services/xstockstrat-marketdata/internal/timeframe/timeframe.go:16`. Test: `TestToCanonical`, `internal/timeframe/timeframe_test.go:61`
  - Migration that actually recorded the vocabulary change: `003_canonicalize_ohlcv_timeframe.up.sql` (`services/xstockstrat-marketdata/migrations/`)
  - Last migration: `010_symbol_profile.up.sql`. The up-files present are 000-006 and 008-010. Not relevant, because no migration is added (FR-1).
  - FR-2 candidate A: `services/xstockstrat-marketdata/CLAUDE.md:17`, the "**Timeframe vocabulary** (feature 053)" paragraph.
    - It is one line of about 1.4k characters.
    - It already says the stored strings are `15m`/`1h`/`1d`.
    - It does not mention the migration 001 comment.
  - FR-2 candidate B: `services/xstockstrat-marketdata/docs/context-constitution.md:15`, the **MARKETDATA-1** row (canonical-timeframe-string contract) in a 5-column invariants table.
    - It does not mention migration 001.
    - The digest cited line 16. Re-grep puts the row at line 15, and line 34 is the header of the second (norms) table.
  - The constitution pointer at `services/xstockstrat-marketdata/CLAUDE.md:4` sends readers to `docs/context-constitution.md` for the "canonical-timeframe-string contract".
  - FR-3 row: `services/xstockstrat-marketdata/docs/context-constitution-findings.md:12`, in § "Documentation that lies" (heading at line 8). The row's suggested action reads "Fix the comment".
  - Findings file header:
    - `context-constitution-findings.md:4` is the refresh-history sentence.
    - `context-constitution-findings.md:6` reads `Last refreshed 2026-11-15 (main-dev @ d5de836).`
  - Findings § Resolved: `context-constitution-findings.md:47`. Existing bullets at lines 49-57 use the form `- **RESOLVED <date> — <what the doc said>**: <current state> (<evidence>)`. The handler comment, for example, is at `:52`.
  - Findings § Filed as defect reports: `context-constitution-findings.md:60`. The sidecar row for this report is at `:68`. Line 63 says a row "stays here until its report is resolved".
  - FR-4 guard (met at HEAD): `services/xstockstrat-marketdata/internal/handler/marketdata_handler.go:20-21`.
    - `// MarketDataHandler keeps the Connect handler signatures but is served only over native gRPC,` / `// through the GRPCHandler adapter (the HTTP Connect server was removed).`
    - `:18` is `var _ marketdatav1connect.MarketDataServiceHandler = (*MarketDataHandler)(nil)`. This is a compile-time signature assertion. It is not a claim that an HTTP Connect service is served.
  - FR-5 guard (met at HEAD): `services/xstockstrat-marketdata/CLAUDE.md:66`, the `fmp.enabled` row. It cites `fundamentalsEnabled()` and `internal/service/marketdata_service.go` with no line number.
    - The symbol is at `internal/service/marketdata_service.go:2041` (`func (s *MarketDataService) fundamentalsEnabled(provider string) error`).
    - `CLAUDE.md:76` (`finnhub.enabled`) also cites no line number.
  - Config-read pattern: n/a (no config key read or changed).

## Patterns to REUSE

- **FR-2 note** → append one sentence to the end of the existing § Timeframe vocabulary paragraph at `services/xstockstrat-marketdata/CLAUDE.md:17`.
  - Agents read this doc first, and the paragraph already states the `15m`/`1h`/`1d` set.
  - Cite by symbol (`internal/timeframe#ToCanonical`, migration `003_canonicalize_ohlcv_timeframe`), never by line number. This follows the FR-5 convention.
  - Keep the note to 2 lines or fewer (root CLAUDE.md behavior 5).
  - Alternative: candidate B (MARKETDATA-1 row, `docs/context-constitution.md:15`). Design must pick ONE (carried warning from the product-spec review).
- **FR-3 resolution** → reuse the findings file's own resolution convention.
  - Remove the row from the § Documentation that lies table (`:12`).
  - Add a `- **RESOLVED 2026-11-30 — Migration 001 column comment …**: leave-and-record (F-01); superseded note in <FR-2 doc>` bullet under § Resolved (`:47`). This matches `:49-57`.
  - The digest said it found no "resolved" format. That was incomplete: the § Resolved section is the format. This contradicts the product spec's "marked resolved in place" wording only cosmetically. AC-1 says "marked resolved", which a § Resolved bullet satisfies.
- **Findings header** → bump `Last refreshed` at `context-constitution-findings.md:6` to the edit date, and optionally append a refresh clause to the history at `:4`. Prior refreshes did both.
- **Verification** → grep-style checks on the docs plus `git diff --exit-code origin/main-dev -- services/xstockstrat-marketdata/migrations/`. CI `scripts/check-migration-order.py` enforces the same thing (invoked by name; not opened in this recon).

## Existing Business Rules (preserve / extend)

- **PRESERVE** `@AC-8` "an edge that also feeds persistence is never an omission edge" (`services/xstockstrat-marketdata/acceptance/proto-deprecated-field-removal-program.feature:10-11`).
  - `ohlcv.timeframe` keeps the canonical string.
  - The FR-2 note must describe the stored set as `15m`/`1h`/`1d`.
  - It must not imply that the column or the `Bar` timeframe fields were removed.
- **PRESERVE** `@AC-3` "deprecated enum values stay defined" (`docs/sdd/business-rules/platform.feature:338-339`).
  - The FR-2 note must not say `1m`/`5m` (or `TIMEFRAME_1MIN`) are removed or undefined.
  - They are deprecated for requests, and `TIMEFRAME_1MIN` is still the label on streamed, never-persisted bars.
  - Wording guide: "not stored", never "removed".
- **PRESERVE** `@AC-7` "The fundamentals provider switches without a restart" (`services/xstockstrat-marketdata/acceptance/fix-config-keys-drift.feature:8-9`). This is a marginal touch through the CLAUDE.md config rows. FR-5 is guard-only, so the live-read wording on the `fmp.enabled` and `fundamentals.provider` rows stays unchanged.
- No CHANGE or EXTEND rules. No existing scenario guards the migration 001 comment, the `MarketDataHandler` comment, or the CLAUDE.md citation. This feature's @AC-1 to @AC-3 are new and become promotion candidates at launch.
- Coverage caveats (from the scenario-recon digest):
  - All 35 marketdata acceptance files were covered, but only 3 were read in full. The other 32 were checked by keyword grep (`timeframe|15m|1m|5m|migration 001|Connect-RPC|MarketDataHandler|fundamentalsEnabled|fmp.enabled|CLAUDE.md`). Incidental `"1d"` GetBars scenarios test request behavior and are not impacted.
  - `platform.feature` was read for lines 1-795 only, and the rest by grep. A marketdata-doc parity rule in the unread tail is unlikely but not excluded.
  - C-14: no consumer surface.

## Dependencies

- Proto/RPC: none
- Migration: none. FR-1 requires `services/xstockstrat-marketdata/migrations/` to be byte-identical to `main-dev`.
- Config keys: none. `marketdata.fmp.enabled` is only cited.
- Inter-service edges: none
- New env vars / ports: none

## Risks / Not-found

- **Not found:** no marketdata doc says the migration 001 comment is superseded. A grep for "superseded" and "migration 001" in the service `CLAUDE.md` and `docs/*.md` hit only the findings row (`:12`) and the sidecar index (`:68`). This confirms that @AC-1 fails first (C-15).
- **@AC-1 wording:** the `When` names two docs as alternatives. Design must pick one, and `/sdd-spec` must narrow @AC-1's `When`/`Then` to that doc. This warning is carried from the product-spec review.
- **@AC-2 / @AC-3 cannot fail first.** HEAD already meets them, and the product spec records them as guards.
- **Bundled findings sidecar** (`fails.md` 2026-09-09, feature 174: "NARROW, never wholesale-resolve").
  - The sidecar row at `context-constitution-findings.md:68` bundles three items: the migration 001 comment, the handler comment and the CLAUDE.md line cite.
  - This feature resolves the last open one. Closing the report sidecar and removing the `:68` row is close-out work, and it is out of scope here.
  - FR-3 resolves only the § Documentation that lies row at `:12`. It must not touch the `:18` vendor-secrets row or other rows.
- **Stale findings claims** (`fails.md` 2026-09-09, feature 175: "re-verify a findings entry"). The product spec says the handler item was "RESOLVED 2026-11-10". This is confirmed at `context-constitution-findings.md:52` and in the code at `marketdata_handler.go:20-21`.
- **Long-line edit risk:** `CLAUDE.md:17` is about 1.4k characters on one line. An Edit must append to the end of the paragraph rather than rewrite it, so the existing `15m`/`1h` "not requestable" wording (which feeds the @AC-3/@AC-8 preservation) survives.
- **Not opened:** `scripts/check-migration-order.py`. It is cited by the product spec and CI. An explicit `git diff --exit-code` on the migrations dir is a self-contained check, so the spec should not depend on the script's internals.
- No pre-commit or doc-lint test for the marketdata `CLAUDE.md` exists. The only Go test near this area is `internal/timeframe/timeframe_test.go`, which a docs edit does not affect.

## Recommended Scope

Advisory only. This is a single docs step with grep verification.

1. **Step 1 (docs)**
   - Append the FR-2 "superseded" sentence to `services/xstockstrat-marketdata/CLAUDE.md` § Timeframe vocabulary (`:17`), or to MARKETDATA-1 if design chooses B.
   - In `docs/context-constitution-findings.md`, remove the `:12` row and add a `RESOLVED 2026-11-30` bullet under § Resolved citing leave-and-record (F-01) and the FR-2 note.
   - Bump `Last refreshed` (`:6`).
   - Verify:
     - Grep the chosen doc for the superseded note and `15m`/`1h`/`1d`.
     - Grep the findings file: no `Fix the comment` row for migration 001, and a RESOLVED bullet present.
     - `git diff --exit-code origin/main-dev -- services/xstockstrat-marketdata/migrations/` is empty.
     - The FR-4 guard grep (`served only over native gRPC` in `marketdata_handler.go`) and the FR-5 guard grep (no `marketdata_service.go:<n>` in the `fmp.enabled` row) still pass.
2. No test step. Docs-only, no service code (C-08 does not apply).
