# Design: fix-marketdata-doc-drift

**Created**: 2026-11-30
**Rounds**: 4 (full; termination: approved)
**Approved by**: operator standing authorization @ 2026-11-30 (Claude Code session session_01NpS3HUK8kHaucYF2BrRoae; design gate = 'Auto approve, but it should address all warnings in the impl-spec review loop'). Auto-approve conditions met: rounds ≥ 2, no Floor breach, no blocking objection, no uncovered CHANGE to an existing @AC.
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

A docs-only change in one step, on one service (`xstockstrat-marketdata`). It has no consumer surface (no UI segment or Agent tool): it is internal-only and changes what agents and developers read. Nothing under `services/xstockstrat-marketdata/migrations/` changes (F-01; recon.md:17, recon.md:55).

Register basis: D-1, D-2, D-3, D-6, D-7, D-8, D-9, D-10, D-11, D-12, D-13 and D-14 stand. D-4 is superseded by D-9 (operator ruling 2026-11-30, REOPEN D-4 / P-1). D-5 is superseded by D-13 (operator ruling 2026-11-30, REOPEN D-5 / P-2). R-1 to R-9 are respected.

1. **Superseded note (D-1, D-2).** Append to the end of the § Timeframe vocabulary paragraph at `services/xstockstrat-marketdata/CLAUDE.md:17` (recon.md:21, recon.md:45). Append only; never rewrite the line, which is about 1.4k characters long (recon.md:92).
   - It says the inline comment `'1m','5m','1h','1d'` in migration `001_marketdata_hypertables` (recon.md:17) is historical and superseded, and that the comment is kept because of F-01.
   - It refers back to the stored set already stated in the paragraph instead of restating it.
   - It says `1m`/`5m` are not part of that set and no current write path produces them.
   - It says `003_canonicalize_ohlcv_timeframe` (recon.md:19) leaves legacy `1m`/empty rows in place.
   - It never uses "removed" or "not stored" in any letter case (R-4), and cites by symbol only (recon.md:47).

2. **Findings file (D-3, D-7, D-12, D-13, D-14)**, `services/xstockstrat-marketdata/docs/context-constitution-findings.md`.
   - Delete row `:12` from § Documentation that lies (recon.md:29).
   - Append one bullet after the last § Resolved bullet (currently `:57`), in the `:52` form `- **RESOLVED <YYYY-MM-DD> — <title>**: …` (recon.md:33).
   - **Date (D-13).** `<YYYY-MM-DD>` is the UTC date the resolving edit lands, from `date -u +%Y-%m-%d` in the execute step. It goes into step evidence for audit only; no later check reads it.
   - **Title.** Must not contain `Migration 001 column comment` (D-7) and must not reuse the `:12` "What the code does" text ("Lists removed 1m/5m…") (D-14).
   - **Body.** Contains `(feature 376)`, `leave-and-record (F-01)`, a pointer to the CLAUDE.md § Timeframe vocabulary note, "supersedes the 2026-08-27 re-check note", and the D-12 clause that report `2026-10-19-marketdata-claude-md-drift-defect` closes by derivation when feature 376 launches.
   - Leave unedited: `Last refreshed` (R-5; recon.md:32), the `:49` note, and the report row (currently `:68`; recon.md:34).

3. **Close-out is verification only (D-9).** Re-run the three report-item checks as the C-15 regression check:
   - (i) CLAUDE.md § Timeframe vocabulary contains both `superseded` and `001_marketdata_hypertables`.
   - (ii) The `MarketDataHandler` doc-comment block (recon.md:35) contains `native gRPC` and has 0 lines matching both `implements` and `Connect` (D-11).
   - (iii) Only the `fmp.enabled` row (recon.md:38) is checked for naming `fundamentalsEnabled` and `internal/service/marketdata_service.go` with no line number (D-7).
   - Write no report sidecar and delete no row. If a check fails, execute stops and records the narrowed-report action as an Open Thread.

4. **Wording guard (O-2, D-11, D-14).** The spec opens platform.feature @AC-3, proto-deprecated-field-removal-program.feature @AC-8 and fix-config-keys-drift.feature @AC-7 directly (recon.md:59-67). `grep -ciE 'removed|not stored'` returns 0 on the Timeframe vocabulary line and on the new § Resolved bullet line.

5. **@AC-1 rewrite (D-6, D-10).** In `/sdd-spec`, narrow @AC-1's When/Then to CLAUDE.md § Timeframe vocabulary, and replace the "marked resolved" Then with: the row is absent from § Documentation that lies, and a § Resolved bullet, dated the day the fix lands, carries `leave-and-record (F-01)` and `(feature 376)`. The rewritten Then carries no date literal.

**Pass condition.** Starred checks fail at HEAD (C-15; recon.md:84). Section bounds are prefix matches, because the real headings carry suffixes at `:8`, `:20`, `:47` and `:60` (D-14). Use `grep -E`/`awk` only (BSD and GNU).
- `git diff --exit-code origin/main-dev -- services/xstockstrat-marketdata/migrations/` exits 0.
- \* Check 3(i) passes.
- \* `Migration 001 column comment` has 0 hits between `^## Documentation that lies` and `^## Latent bugs`.
- \* **Date check (D-13).** Between `^## Resolved` and `^## Filed as defect reports`: exactly 1 bullet matches `^- \*\*RESOLVED [0-9]{4}-[0-9]{2}-[0-9]{2} — `, contains both `leave-and-record` and `(feature 376)`, and has a date ≥ 2026-11-30. Inside the execute step, the date also equals that step's `date -u +%Y-%m-%d`, checked in the same shell with no stored state. Baseline at HEAD: 0 matching bullets.
- \* The new bullet has 0 case-insensitive hits for `removed|not stored`.
- Checks 3(ii) and 3(iii) pass, and the item-4 greps pass.
- The D-10 "unchanged" checks are by text: `Last refreshed 2026-11-15 (`main-dev` @ `d5de836`).` is present; the report-row text is byte-identical to `origin/main-dev`; `git diff --exit-code origin/main-dev -- docs/reports/2026-10-19-marketdata-claude-md-drift-defect.status` exits 0.

## Rejected Alternatives

- `R-1` Edit migration 001's comment in place — rejected because F-01 forbids it, and the check-migration-order CI gate rejects a modified applied up-file.
- `R-2` Add a new COMMENT ON COLUMN migration for `marketdata.ohlcv.timeframe` — rejected because a schema-metadata change needing DBA approval is disproportionate for a SEV-3 doc fix and is outside the doc-fix scope.
- `R-3` Put the superseded note in the MARKETDATA-1 Why/Evidence cell of `context-constitution.md:15` — rejected because that location is read less, and the note would dilute a binding writer/reader-spelling rule.
- `R-4` Absolute wording that 1m/5m "are not stored" or were "removed" — rejected because migration 003 deliberately leaves legacy 1m rows, and "removed" conflicts with platform.feature @AC-3.
- `R-5` Bump the findings file's `Last refreshed` stamp — rejected because the stamp certifies a full /context-constitution re-verification of all open rows, which this feature does not do; feature 323's Resolved bullet (`:57`) left it untouched.
- `R-6` Narrow the findings report row in place ("fixed by feature 376; pending launch") — rejected because it is a second edit to a row that /sdd-archiver prunes, and the operator ruling leaves the row untouched; the D-12 clause gives the same clarity.
- `R-7` Keep row `:12` in place with a "resolved, see § Resolved" marker — rejected because it contradicts D-3 and the file's delete-on-resolve convention (findings `:49-57`); @AC-1's Then is rewritten instead.
- `R-8` Store `EXEC_DATE` in context.md and use it as a pass input on later re-runs, with a commit-date fallback rule — rejected because it adds a cross-file dependency on stored state and a second, parallel rule, which risks false failures on re-run; the `(feature 376)` + `leave-and-record` + section anchors already identify the bullet uniquely (C-18 / YAGNI).
- `R-9` Derive the bullet's date from `git log -1 --format=%cs` on the findings file — rejected because any later unrelated edit to the findings file changes the result.

## Open Risks

- [ ] If the feature stalls before `launched`, row `:12` is gone but the report row and the sidecar stay open. The D-12 clause explains this, but nothing in this lifecycle closes it — to be addressed at launch (derived resolution) / `/sdd-archiver`.
- [ ] If the close-out finds a regression in the handler comment or the `fmp.enabled` row, the report must be narrowed rather than left to resolve at launch (the feature-174 trap). Execute then stops and records an Open Thread — to be addressed at the close-out check in the single execute step.
- [ ] The narrowed @AC-1 leaves applied migration 001 still showing 1m/5m to anyone who reads it directly. This residual drift is accepted under F-01 and is mitigated only by the CLAUDE.md note — accepted; no step.
- [ ] Line hints (`:12`, `:57`, `:66`, `:68`, handler `:19-20`) may drift before execute. Every check is anchored on text and on prefix-matched section headings — to be re-grepped in `/sdd-spec` and at execute discovery.
- [ ] If the edit and its check straddle UTC midnight, the execute-day equality fails. Recovery is to re-run the check in the same step; the ≥ 2026-11-30 floor still holds — to be addressed at the execute step's verification.
- [ ] Out of scope, carried: the context-forge-generated CAGG/compression pointer at `CLAUDE.md:4` (D-8; recon.md:28) is left for `/context-constitution`.

## Constitution Rules Touched

- `F-01` — honored by: migration 001 is left byte-identical (leave-and-record); the drift is recorded in CLAUDE.md, guarded by `git diff --exit-code` on `migrations/`.
- `C-11` — honored by: the design went through Phase 0 recon and a 4-round full debate before any edit; assumptions and forks were raised as objections and petitions.
- `C-15` — honored by: starred checks fail at HEAD and pass after the fix; the close-out re-runs the three report-item checks as the regression check.
- `C-16` — honored by: business rules below are classified; no CHANGE to an existing durable @AC.
- `C-18` — honored by: the date check is self-anchored and stateless (R-8 rejected as speculative machinery).
- `P-01` — honored by: a single writer produced every artifact; subagents did not write.
- `P-02` — honored by: proposer and adversary exchanges were mediated through the register.
- `P-03` — honored by: settled decisions were reopened only on operator rulings (P-1 → D-9, P-2 → D-13).
- `P-04` — honored by: every decision and rejection carries cited evidence in debate.md.
- `MARKETDATA-1` — honored by: the canonical `15m`/`1h`/`1d` timeframe-string contract is referred to, not restated or changed.
- `MARKETDATA-2` — honored by: no runtime or config behaviour changes; docs only.

## Business Rules Touched (C-16)

- EXTEND `@AC-1` (`docs/roadmap/features/376-fix-marketdata-doc-drift/acceptance.feature`) — the feature's own new scenario: When/Then narrowed to CLAUDE.md § Timeframe vocabulary (D-6), and the "marked resolved" Then rewritten to "absent from § Documentation that lies; a § Resolved bullet dated the day the fix lands carries `leave-and-record (F-01)` and `(feature 376)`" (D-10, D-13). Not a CHANGE to a durable rule, so no operator sign-off is required.
- PRESERVE `@AC-2` (`docs/roadmap/features/376-fix-marketdata-doc-drift/acceptance.feature`) — not regressed by: the handler comment is untouched and re-checked in close-out (ii).
- PRESERVE `@AC-3` (`docs/roadmap/features/376-fix-marketdata-doc-drift/acceptance.feature`) — not regressed by: the `fmp.enabled` row is untouched and re-checked in close-out (iii).
- PRESERVE `@AC-3` "deprecated enum values stay defined" (`docs/sdd/business-rules/platform.feature:338-339`) — not regressed by: neither the note nor the bullet says "removed" or "not stored" (D-2, D-14).
- PRESERVE `@AC-8` "an edge that also feeds persistence is never an omission edge" (`services/xstockstrat-marketdata/acceptance/proto-deprecated-field-removal-program.feature:10-11`) — not regressed by: the note describes the stored set as the canonical string set.
- PRESERVE `@AC-7` "The fundamentals provider switches without a restart" (`services/xstockstrat-marketdata/acceptance/fix-config-keys-drift.feature:8-9`) — not regressed by: the CLAUDE.md config rows are untouched.
- No CHANGE lines. Operator decisions on record (context.md § OPERATOR DECISIONS and the round-4 session, 2026-11-30) cover the REOPEN D-4 and REOPEN D-5 rulings, not @AC changes.

## Rounds

| Round | Outcome |
|---|---|
| 1 | +6 D (D-1..D-6), +4 R, +3 O (O-1..O-3) |
| 2 | +2 D (D-7, D-8), +1 R (R-5), O-2/O-3 closed, +1 O (O-4, blocking), petition P-1 (REOPEN D-4) |
| 3 | Operator ruling on P-1: D-4 → D-9; +D-10..D-12, +R-6/R-7, O-1/O-4 closed, +O-5, petition P-2 (REOPEN D-5) |
| 4 | Operator ruling on P-2: D-5 → D-13; +D-14, +R-8/R-9, O-5 closed |

**Termination reason:** approved — auto-approved under the operator's standing authorization after round 4: rounds ≥ 2, no Floor (F-*) breach, no open blocking objection, and no CHANGE to an existing @AC business rule. Every impl-spec review warning must be addressed (or recorded as an Open Thread with the reason).
