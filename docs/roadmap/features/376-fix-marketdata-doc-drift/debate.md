# Debate Register: fix-marketdata-doc-drift

**State**: in-debate
**Mode**: full
**Rounds run**: 2 (round numbers continue across runs; the mode's 2–5 / 1 bounds count this run only)

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-11-30 | /sdd-batch | 6 | 4 | 0 | 3 | 0 | yes |
| 2 | 2026-11-30 | /sdd-batch | 2 | 1 | 2 | 1 | 1 | yes |

## Settled Decisions

<!-- Status: settled → superseded by D-m (only after a user-approved REOPEN) -->
| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | D: Migration 001 is leave-and-record. migrations/ stays byte-identical, and the superseded note goes at the end of the Timeframe vocabulary paragraph in services/xstockstrat-marketdata/CLAUDE.md. The note refers back to the stored set already stated there instead of restating it. | F-01; services/xstockstrat-marketdata/CLAUDE.md:17; migrations/001_marketdata_hypertables.up.sql:11 | settled |
| D-2 | 1 | D: The note never says '1m/5m removed' or 'not stored'. It says 1m/5m are not part of the stored set, that no current write path produces them, and that migration 003 leaves legacy 1m/empty rows in place. | migrations/003_canonicalize_ohlcv_timeframe.up.sql:14-18; platform.feature @AC-3 | settled |
| D-3 | 1 | D: In the findings file, delete row 12 and add a § Resolved bullet in the exact line-52 form, with '(feature 376)' in the body. The bullet says it supersedes the 2026-08-27 line-49 note. Lines 49 and 68 are left untouched during execute. | services/xstockstrat-marketdata/docs/context-constitution-findings.md:12,49,52,57 | settled |
| D-4 | 1 | D: The retention rule (findings:62-63) is read as reading (a). The impl-spec includes a close-out item in this lifecycle that re-verifies all three report items, flips the 2026-10-19-marketdata-claude-md-drift-defect sidecar to resolved, and removes line 68. | context-constitution-findings.md:62-63,68; feature-174 ledger trap | settled |
| D-5 | 1 | D: Verification greps are anchored on row and note text, so they fail before the fix and pass after it. The checks are: `Migration 001 column comment` with 0 hits in § Documentation that lies; `superseded` together with `001_marketdata_hypertables` in CLAUDE.md § Timeframe vocabulary; and a § Resolved bullet containing both `RESOLVED 2026-11-30` and `leave-and-record`. Never grep `Fix the comment`. | context-constitution-findings.md:13 (NewWatcher row also says 'Fix the comment'); C-15 | settled |
| D-6 | 1 | D: This feature's @AC-1 When/Then is narrowed to the CLAUDE.md § Timeframe vocabulary surface, and the immutable applied migration is excluded from 'read surfaces'. This is classified as EXTEND of the feature's own new scenario, not a CHANGE to a durable rule. | docs/roadmap/features/376-fix-marketdata-doc-drift/acceptance.feature @AC-1; F-01 | settled |
| D-7 | 2 | D: The § Documentation that lies 0-hit check for `Migration 001 column comment` is bounded to the lines between `## Documentation that lies` and `## Latent bugs`, and the new § Resolved bullet title must not reuse that phrase. The `fmp.enabled` re-verification targets only the `` / `fmp.enabled` `` row, not the `finnhub.enabled` row. | services/xstockstrat-marketdata/docs/context-constitution-findings.md:8,20; services/xstockstrat-marketdata/CLAUDE.md:66,76; C-15 | settled |
| D-8 | 2 | D: The stale CAGG/compression pointer at CLAUDE.md:4 (not :3) is generated between context-forge:constitution-pointer markers. It stays unedited and is recorded as an Open Thread for /context-constitution. | services/xstockstrat-marketdata/CLAUDE.md:3-5; findings:49 | settled |

## Rejected Alternatives (locked)

<!-- Status: locked → reopened @ round N (user, context.md <ISO>) -->
| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | R: Edit migration 001's comment in place. | F-01 forbids it, and the check-migration-order CI gate rejects a modified applied up-file. | locked |
| R-2 | 1 | R: Add a new COMMENT ON COLUMN migration for marketdata.ohlcv.timeframe. | A schema-metadata change needing DBA approval is disproportionate for a SEV-3 doc fix and is outside the doc-fix scope. | locked |
| R-3 | 1 | R: Put the superseded note in the MARKETDATA-1 Why/Evidence cell of context-constitution.md:15. | That location is read less, and the note would dilute a binding writer/reader-spelling rule. | locked |
| R-4 | 1 | R: Absolute wording that 1m/5m 'are not stored' or were 'removed'. | Migration 003 deliberately leaves legacy 1m rows, and 'removed' conflicts with platform.feature @AC-3. | locked |
| R-5 | 2 | R: Bump the findings file's `Last refreshed` stamp (line 6) as part of this feature. | The stamp certifies a full /context-constitution re-verification of all open rows, which this feature does not do. Feature 323's Resolved bullet (:57) left it untouched. | locked |

## Objections

<!-- Status: open → closed @ round N (<how>) | waived @ round N (user) | reopened @ round N (user) -->
| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | Spec must encode the close-out item: re-verify the three report items, flip the report sidecar to resolved, and remove findings line 68. | no | open |
| O-2 | 1 | Spec must open platform.feature @AC-3, proto-deprecated-field-removal-program.feature @AC-8 and fix-config-keys-drift.feature @AC-7 directly and grep the final note against them. | no | closed @ round 2 (Approach item 4: the spec opens platform.feature @AC-3, proto-deprecated-field-removal-program.feature @AC-8 and fix-config-keys-drift.feature @AC-7 directly, records the path:line it reads, and greps the final note against them.) |
| O-3 | 1 | Record an Open Thread for the stale CLAUDE.md:3 header pointer to resolved CAGG/compression defects. It is out of scope for this feature. | no | closed @ round 2 (Approach item 5a: Open Thread recorded for the CLAUDE.md:4 CAGG/compression pointer, with the line corrected and the context-forge-marker reason for not hand-editing.) |
| O-4 | 2 | Operator ruling needed on REOPEN D-4. Its manual sidecar flip to `resolved` and its deletion of `:68` during execute contradict the defect-sidecar contract: resolved means fix merged, a triaged report with a feature ref is derived-resolved at launch, and ALL-DONE 2.6 excludes reports triaged to this feature. The interim approach reads close-out as verification-only. | yes | open |

## Reopen Petitions

<!-- Verdict: dropped (evidence not new — already on record at <ID>) | pending user | user reopened | user declined -->
| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
| P-1 | 2 | D-4 | Covers only the sidecar-flip and `:68`-removal halves. Evidence: docs/reports/2026-10-19-marketdata-claude-md-drift-defect.status:1-2 is already triaged / ref feature:376. .claude/skills/sdd-qa/reference/defect-filing.md:41,45-47: resolved means 'Fix merged', and a triaged report with a feature ref is derived-resolved at launched, never re-stamped. .claude/skills/sdd-execute/SKILL.md:203-210: ALL-DONE 2.6 excludes reports triaged to this feature. Round 1 did not open the sidecar or its contract. | pending user |
