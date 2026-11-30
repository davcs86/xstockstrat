# Context Log: fix-marketdata-doc-drift

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-30 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md`: marketdata doc drift (migration 001 timeframe comment, handler Connect-RPC comment, stale CLAUDE.md line cite)
- Severity: SEV-3 (Severity field; single SEV token in report)
- Config-only fix possible: no → not Track B; SEV-3 → routed to SDD path (Track C)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenario), context.md
- Report sidecar stamped `triaged` / `ref: feature:376-fix-marketdata-doc-drift`
- Affected services (from report): xstockstrat-marketdata
- Root cause hypothesis: see product-spec.md § Root Cause Hypothesis (from report)
- Recommended design depth: quick → `/sdd-design fix-marketdata-doc-drift quick` (rationale: SEV-3, single service, no proto/config, clear root cause would rubric to `skip`; raised to `quick` because item 1 edits the comment of an already-applied migration (`001`), which the root CLAUDE.md § Database forbids ("Never edit an applied migration") — whether to edit it, leave it and record the drift, or correct it elsewhere is an unresolved design fork that needs one adversarial round)
- Development branch: feature/fix-marketdata-doc-drift

## Session 2026-11-30 — sdd-review product-spec

- Product spec approved. Status: draft → spec-ready. Criteria: PASS WITH WARNINGS (0 fails, 0 floor breaches).
- Warnings:
  - [ ] Criterion 8: the last `Then` of @AC-1 (migrations dir byte-identical, F-01) is a negative guard, not a test of the new note. @AC-1 also names two docs as alternatives: the service `CLAUDE.md` § Timeframe vocabulary and `docs/context-constitution.md`. **Carried to design:** `/sdd-design` must pick ONE doc for the FR-2 note, then narrow the `When`/`Then` of @AC-1 to that doc before `/sdd-spec`.
  - [x] Criterion 8: FR-4 and FR-5 are regression guards that HEAD already meets, so @AC-2 and @AC-3 cannot fail against the buggy docs (C-15). Both checked at HEAD: `internal/handler/marketdata_handler.go` says "served only over native gRPC", and the CLAUDE.md `fmp.enabled` row names `fundamentalsEnabled`. Resolved this session: product-spec § Acceptance Criteria now says @AC-1 is the only scenario that must fail first and then pass. @AC-2 and @AC-3 are guards that pass now and must keep passing.
  - [x] Criterion 8 (cosmetic): the acceptance.feature header listed all three drift items as open. Resolved this session: the header now marks item 1 as open and items 2 and 3 as already fixed and only guarded.
  - [x] Problem Statement: the persona is "AI agents and developers", with a concrete example. This is enough for a SEV-3 doc fix, so no edit.
  - [x] Findings-table note: `services/xstockstrat-marketdata/docs/context-constitution-findings.md:12` still says "Fix the comment" for migration 001, which confirms that FR-3 is a real edit. The service `CLAUDE.md` has a `Timeframe vocabulary` section, so the primary FR-2 target exists. No spec edit needed.
- Overlap findings: none (overlap PASS, no collisions with the peer batch features fix-edgar-fundamentals-have, fix-notify-streamalerts-and and fix-trading-broker-accounts).
- Recommended design depth: quick (single service, docs only, no proto/config/DB gates, no consumer surface; one adversarial round settles where the FR-2 note goes).

### OPERATOR DECISIONS (binding, recorded 2026-11-30)

- Standing authorization (operator instruction in Claude Code session session_01NpS3HUK8kHaucYF2BrRoae on 2026-11-30: design gate = 'Auto approve, but it should address all warnings in the impl-spec review loop'): the orchestrator auto-approves the design gate once rounds >= 2, no unresolved Floor (F-*) breach and no blocking objection remain, and every CHANGE to an existing @AC business rule is covered by an operator decision below.
- Impl-spec review loop: address EVERY warning (not only clearly-correct/cheap ones); anything that genuinely cannot be addressed must be recorded as an Open Thread with the reason.

## Session 2026-11-30 — sdd-batch design gate (round 2)

`/sdd-design fix-marketdata-doc-drift` (full) stopped at its approval gate after round 2. Gate policy is auto, but auto-approval is halted because one blocking objection is still open (O-4 / P-1). Per the grilling protocol, `design.md` is not written and `status.md` stays `spec-ready`. The register is in `debate.md` (State in-debate, Rounds run 2).

### Open Threads

- **Approach (synthesis after round 2).** A docs-only, single-step fix. D-1, D-2, D-3, D-5 and D-6 stand, R-1..R-4 are respected, and `services/xstockstrat-marketdata/migrations/` stays byte-identical.
  - (1) Append a superseded note to the end of the **Timeframe vocabulary** paragraph at `services/xstockstrat-marketdata/CLAUDE.md:17`. It refers back to the stored set and says migration 001's `'1m','5m','1h','1d'` comment is historical and kept because of F-01. It also says `1m`/`5m` are not part of the stored set and no current write path produces them, and that migration 003 leaves legacy `1m`/empty rows in place. It never says "removed" or "not stored".
  - (2) In `services/xstockstrat-marketdata/docs/context-constitution-findings.md`, delete row `:12` and add one § Resolved bullet in the `:52` form: `RESOLVED 2026-11-30`, `(feature 376)`, `leave-and-record (F-01)`. Its title does not reuse `Migration 001 column comment`. The `Last refreshed` bump is dropped (R-5), and lines `:6`, `:49` and `:68` are not touched.
  - (3) The close-out step only re-verifies the three report items. It writes no sidecar and does not delete `:68`, which is pending the operator's ruling on REOPEN D-4.
  - (4) A wording guard is checked directly against durable platform.feature @AC-3, proto-deprecated-field-removal-program.feature @AC-8 and fix-config-keys-drift.feature @AC-7.
  - (5) Two Open Threads are carried: the context-forge-generated CAGG/compression pointer at CLAUDE.md:4, and findings `:68` remaining until the report is derived-resolved at launch.
  - (6) @AC-1 is narrowed to the CLAUDE.md surface (EXTEND).
- **Strongest open objection (blocking): O-4, with petition P-1 to REOPEN D-4.** As written, D-4 has execute flip the 2026-10-19-marketdata-claude-md-drift-defect sidecar to `resolved` and delete findings `:68`. That contradicts the defect-sidecar contract:
  - The sidecar is already `triaged` / `ref: feature:376-fix-marketdata-doc-drift`.
  - `resolved` means "fix merged".
  - A triaged report with a feature ref is derived-resolved at `launched` and never re-stamped (`.claude/skills/sdd-qa/reference/defect-filing.md:41,45-47`).
  - ALL-DONE 2.6 excludes reports triaged to this feature (`.claude/skills/sdd-execute/SKILL.md:203-210`).

  The interim reading is that close-out is verification-only. Only the operator can sanction that reading or reopen D-4. Non-blocking O-1 follows whichever disposition is chosen.
- **Floor status:** no F-* breach. F-01 is honoured because migrations are unchanged.
- **Uncovered @AC changes:** `376-fix-marketdata-doc-drift/acceptance.feature@AC-1` is an EXTEND, not covered by an operator decision. platform.feature@AC-3, proto-deprecated-field-removal-program.feature@AC-8 and fix-config-keys-drift.feature@AC-7 are PRESERVE. No CHANGE to a durable rule.
- **Resume:** the next `/sdd-batch` run resumes from the state below once the operator rules on REOPEN D-4.

```sdd-batch-design-state
{
  "round": 2,
  "synth": {
    "approach": "Docs-only, single step. D-1, D-2, D-3, D-5 and D-6 stand, and R-1..R-4 are respected. Nothing under `services/xstockstrat-marketdata/migrations/` changes.\n\n1. **Note (D-1, D-2).** Append the round-1 sentence pair to the end of the **Timeframe vocabulary** paragraph at `services/xstockstrat-marketdata/CLAUDE.md:17`.\n   - It refers back to the stored set already stated in that paragraph (C-18).\n   - It says migration 001's `'1m','5m','1h','1d'` comment is historical and superseded, and that the comment is kept because of F-01.\n   - It says `1m`/`5m` are not part of the stored set and that no current write path produces them (MARKETDATA-2).\n   - It says migration 003 leaves legacy `1m`/empty rows in place. Grounding: `migrations/003_canonicalize_ohlcv_timeframe.up.sql:15-19`, which \"does NOT claim to leave ohlcv.timeframe fully canonical\".\n   - It never says \"removed\" or \"not stored\" (R-4, platform.feature @AC-3).\n\n2. **Findings file (D-3)**, `services/xstockstrat-marketdata/docs/context-constitution-findings.md`:\n   - (a) Delete row `:12`, `Migration 001 column comment …`. That row also carries the R-4-violating \"Lists removed 1m/5m\" text.\n   - (b) Append a § Resolved bullet after `:57` in the exact `:52` form, `**RESOLVED 2026-11-30 — <title>**:`. The body contains `(feature 376)`, `leave-and-record (F-01)` and \"supersedes the 2026-08-27 re-check note\". The bullet title must NOT reuse the literal phrase `Migration 001 column comment`; use e.g. \"migration 001 `timeframe` comment lists `'1m','5m','1h','1d'`\".\n   - (c) DROPPED: the `Last refreshed` bump at `:6`. That stamp certifies a full `/context-constitution` re-verification, and feature 323's precedent at `:57` left it untouched.\n   - Lines `:49` and `:68` are not edited in execute.\n\n3. **Close-out (D-4) is verification-only, pending operator ruling on REOPEN D-4.** The impl-spec's final item re-runs the three report-item checks as the C-15 regression check:\n   - (i) CLAUDE.md § Timeframe vocabulary contains both `superseded` and `001_marketdata_hypertables`.\n   - (ii) `internal/handler/marketdata_handler.go#MarketDataHandler` contains `native gRPC` and does not contain `implements both` (currently `:20-21`).\n   - (iii) The `` | `fmp.enabled` `` row ONLY (currently `CLAUDE.md:66`, not the `finnhub.enabled` row at `:76`) names `fundamentalsEnabled()` and `internal/service/marketdata_service.go`, with no `:NNN`/`L<n>` cite.\n\n   It writes NO sidecar and does NOT delete `:68`, for these reasons:\n   - The sidecar `docs/reports/2026-10-19-marketdata-claude-md-drift-defect.status` already reads `triaged` / `ref: feature:376-fix-marketdata-doc-drift`.\n   - Per `.claude/skills/sdd-qa/reference/defect-filing.md:41,45-47`, `resolved` means \"fix merged\". A triaged report whose `feature:` ref reaches `launched` counts as resolved by derivation and is never re-stamped.\n   - `/sdd-execute` ALL-DONE 2.6 (`SKILL.md:203-210`) excludes reports triaged to this feature.\n   - Under this reading, D-4's \"flip to resolved\" is met by the derived path at launch, and `:68` is pruned after launch by `/sdd-archiver` or the next `/context-constitution` refresh.\n   - Record that disposition as an impl-spec Open Thread.\n   - If any of the three checks fails, narrow the report text instead (the feature-174 trap).\n\n   This reading departs from D-4's literal text, so it needs operator sign-off or a REOPEN D-4 (see the blocking objection).\n\n4. **Wording guard (O-2).** The spec step opens `platform.feature` @AC-3, `proto-deprecated-field-removal-program.feature` @AC-8 and `fix-config-keys-drift.feature` @AC-7 directly, records the path:line it actually reads for each, and greps the final note against them:\n   - 0 hits for `removed`.\n   - The stored set is given by reference as `15m`/`1h`/`1d`.\n   - The `fmp.enabled` row is unchanged in `git diff`.\n\n5. **Open Threads (O-3 plus 3).**\n   - (a) `services/xstockstrat-marketdata/CLAUDE.md:4` still says \"defects (fictional CAGG/compression docs)\", which was resolved 2026-08-27 (findings `:49`). The line is generated between the `context-forge:constitution-pointer` markers (`:3`, `:5`), so a hand edit would be overwritten. It is left for `/context-constitution`.\n   - (b) Findings row `:68` stays until the report is derived-resolved at launch.\n\n6. **@AC-1 (D-6).** This feature's own @AC-1 When/Then is narrowed to the CLAUDE.md § Timeframe vocabulary surface. This is EXTEND.\n\n**Pass condition.** All must hold; the starred checks fail at HEAD (C-15):\n- `git diff --exit-code origin/main-dev -- services/xstockstrat-marketdata/migrations/` exits 0.\n- * CLAUDE.md § Timeframe vocabulary contains `superseded` and `001_marketdata_hypertables`.\n- * `Migration 001 column comment` has 0 hits, with the grep bounded to the lines between `## Documentation that lies` and `## Latent bugs`. Never grep `Fix the comment`; the `:13` NewWatcher row keeps that text.\n- * § Resolved has exactly one bullet containing both `RESOLVED 2026-11-30` and `leave-and-record`.\n- The handler and `fmp.enabled`-row checks from 3(ii) and 3(iii) pass.\n- The item 4 wording greps pass.\n- `git diff` shows the `.status` sidecar, findings `:6` and findings `:68` unchanged.",
    "open_objections": [
      {
        "text": "Operator ruling needed on REOPEN D-4.\n- As written, D-4 has the close-out item flip the 2026-10-19-marketdata-claude-md-drift-defect sidecar to `resolved` and delete findings `:68` within this lifecycle.\n- That contradicts the defect-sidecar contract:\n  - The sidecar is already `triaged` / `ref: feature:376-fix-marketdata-doc-drift`.\n  - `resolved` means 'fix merged' and is written only by /sdd-triage or by ALL-DONE 2.6, which excludes reports triaged to this feature.\n  - A triaged report with a feature ref is derived-resolved at `launched` and never re-stamped (defect-filing.md:41,45-47; sdd-execute SKILL.md:203-210).\n- A manual flip before merge would leave the report saying `resolved` with no fix on main-dev, and /sdd-archiver might prune it.\n- This synthesis's approach uses the reading 'close-out = verification only; the flip happens by derivation at launch; `:68` is pruned after launch'. That departs from D-4's text, and only the operator can reopen or sanction it.",
        "blocking": true
      },
      {
        "text": "O-1 (encode sidecar flip and remove `:68`) remains open. Its scope is superseded by the REOPEN D-4 ruling, and the spec should encode whichever disposition the operator picks.",
        "blocking": false
      }
    ],
    "floor_breaches": [],
    "business_rule_changes": [
      {
        "ac_id": "376-fix-marketdata-doc-drift/acceptance.feature@AC-1",
        "kind": "EXTEND",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "platform.feature@AC-3",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "proto-deprecated-field-removal-program.feature@AC-8",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "fix-config-keys-drift.feature@AC-7",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      }
    ],
    "rejected_alternatives": [
      "Bump findings `Last refreshed` (`:6`) to 2026-11-30. Lost because that stamp certifies a full /context-constitution re-verification of every open row, which this feature does not perform. Feature 323 (`:57`) set the precedent of leaving it alone.",
      "Manually overwrite the report sidecar with `resolved` during execute (D-4 literal). Lost on the evidence: `resolved` means 'fix merged', a triaged report with a feature ref is derived-resolved at launch, and ALL-DONE 2.6 excludes it. This is held pending the operator's REOPEN D-4 ruling and is not recorded in the register.",
      "Delete findings `:68` during execute. Lost because it breaks the file's own 'row stays until its report is resolved' rule (findings `:63`) before the report can be resolved. It is held pending the REOPEN D-4 ruling.",
      "Narrow `:68` in place now, e.g. '(fixed by feature 376; pending launch)'. Viable, but it adds a second edit to the findings file for little gain. It remains an option for the operator to choose when ruling on D-4.",
      "File-wide grep for `Migration 001 column comment`. Lost because it would also hit a § Resolved bullet that reuses the row title. The grep is now bounded to § Documentation that lies, and the bullet title avoids that phrase.",
      "Hand-edit the stale CAGG/compression pointer at CLAUDE.md:4. Lost because the line is generated between context-forge markers and would be overwritten, and the edit is out of scope. It is recorded as an Open Thread instead."
    ],
    "open_risks": [
      "Until launch, row `:12` is gone while row `:68` and the report stay open. This is the window the contract intends. It lengthens if the feature stalls before `launched`.",
      "If the operator upholds D-4 literally, the spec must write `resolved` before merge, against the sidecar contract. The archiver could then prune the report even if the PR is reverted.",
      "If the close-out re-verification finds a regression in the handler comment or the `fmp.enabled` row, the report must be narrowed rather than left to resolve by derivation at launch (feature-174 trap).",
      "The narrowed @AC-1 drops the applied migration from 'read surfaces'. An agent that reads migration 001 directly still sees 1m/5m. This residual drift is accepted and mitigated only by the CLAUDE.md note and F-01.",
      "Line hints (`:12`, `:57`, `:66`, `:68`) may shift before execute. All checks are anchored on text and section."
    ],
    "constitution_rules_touched": [
      "F-01",
      "C-11",
      "C-15",
      "C-16",
      "C-18",
      "P-01",
      "P-04",
      "MARKETDATA-1",
      "MARKETDATA-2"
    ],
    "rationale": "I checked the adversary's new evidence in the worktree and confirmed all of it:\n- The sidecar reads `triaged` / `ref: feature:376-fix-marketdata-doc-drift`.\n- defect-filing.md:41 defines `resolved` as \"Fix merged\", written by /sdd-triage or by ALL-DONE 2.6.\n- defect-filing.md:45-47 says a triaged report whose feature ref reaches `launched` counts as resolved, with no re-stamp, and /sdd-archiver derives it.\n- sdd-execute SKILL.md:203-210 limits 2.6 to sidecars that are `open` or `triaged` with another ref.\n- Findings `:4`/`:6` show the `Last refreshed` stamp marks full re-verifications, and the feature-323 Resolved bullet at `:57` left it alone.\n\nWhat this means for the approach:\n- D-4's sidecar-flip and `:68`-removal halves conflict with tooling that the register did not consider in round 1. This is new evidence, so the REOPEN petition is legitimate.\n- Register guardrails stop me from overriding a settled D-n myself. The approach therefore uses the least-divergent reading (verify now; the flip happens by contract-derived resolution at launch) and leaves a blocking objection so the operator rules on it. Auto-approval correctly halts until then.\n\nNon-blocking items:\n- Item 2(c) is dropped.\n- The D-5 grep gets a section bound, and the bullet title avoids the row phrase. This refines D-5 rather than contradicting it.\n- The `fmp.enabled` check is scoped to the `:66` row.\n\nObjections closed this round:\n- O-2: item 4 now has the spec open and grep the durable scenarios directly.\n- O-3: item 5a records the Open Thread, with the line corrected to 4 and the context-forge marker reason.\n\nNo Floor breach. Every durable @AC is preserved.",
    "register_delta": {
      "new_decisions": [
        {
          "text": "D: The § Documentation that lies 0-hit check for `Migration 001 column comment` is bounded to the lines between `## Documentation that lies` and `## Latent bugs`, and the new § Resolved bullet title must not reuse that phrase. The `fmp.enabled` re-verification targets only the `` | `fmp.enabled` `` row, not the `finnhub.enabled` row.",
          "evidence": "services/xstockstrat-marketdata/docs/context-constitution-findings.md:8,20; services/xstockstrat-marketdata/CLAUDE.md:66,76; C-15"
        },
        {
          "text": "D: The stale CAGG/compression pointer at CLAUDE.md:4 (not :3) is generated between context-forge:constitution-pointer markers. It stays unedited and is recorded as an Open Thread for /context-constitution.",
          "evidence": "services/xstockstrat-marketdata/CLAUDE.md:3-5; findings:49"
        }
      ],
      "new_rejected": [
        {
          "text": "R: Bump the findings file's `Last refreshed` stamp (line 6) as part of this feature.",
          "why": "The stamp certifies a full /context-constitution re-verification of all open rows, which this feature does not do. Feature 323's Resolved bullet (:57) left it untouched."
        }
      ],
      "new_objections": [
        {
          "text": "Operator ruling needed on REOPEN D-4. Its manual sidecar flip to `resolved` and its deletion of `:68` during execute contradict the defect-sidecar contract: resolved means fix merged, a triaged report with a feature ref is derived-resolved at launch, and ALL-DONE 2.6 excludes reports triaged to this feature. The interim approach reads close-out as verification-only.",
          "blocking": true
        }
      ],
      "closed_objections": [
        {
          "id": "O-2",
          "how": "Approach item 4: the spec opens platform.feature @AC-3, proto-deprecated-field-removal-program.feature @AC-8 and fix-config-keys-drift.feature @AC-7 directly, records the path:line it reads, and greps the final note against them."
        },
        {
          "id": "O-3",
          "how": "Approach item 5a: Open Thread recorded for the CLAUDE.md:4 CAGG/compression pointer, with the line corrected and the context-forge-marker reason for not hand-editing."
        }
      ],
      "reopen_petitions": [
        {
          "target": "D-4",
          "evidence": "Covers only the sidecar-flip and `:68`-removal halves. Evidence: docs/reports/2026-10-19-marketdata-claude-md-drift-defect.status:1-2 is already triaged / ref feature:376. .claude/skills/sdd-qa/reference/defect-filing.md:41,45-47: resolved means 'Fix merged', and a triaged report with a feature ref is derived-resolved at launched, never re-stamped. .claude/skills/sdd-execute/SKILL.md:203-210: ALL-DONE 2.6 excludes reports triaged to this feature. Round 1 did not open the sidecar or its contract.",
          "is_new": true
        }
      ],
      "reopened": []
    }
  },
  "floor_breaches": []
}
```
