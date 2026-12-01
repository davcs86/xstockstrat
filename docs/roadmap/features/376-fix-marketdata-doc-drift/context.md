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

## Session 2026-11-30 — sdd-batch design gate (round 3)

`/sdd-design fix-marketdata-doc-drift` (full) is at its approval gate after round 3 (gate policy: auto). Per the grilling protocol, `design.md` is not written and `status.md` is unchanged. The register is in `debate.md` (State in-debate, Rounds run 3).

### Open Threads

- **Approach (synthesis after round 3).** A docs-only, single-step fix: the round-3 proposal plus the adversary's non-blocking fixes. D-1, D-2, D-3, D-5, D-6, D-7 and D-8 stand. D-4 is superseded by D-9 (operator ruling of 2026-11-30 on REOPEN D-4 / P-1). R-1..R-5 are respected, and `services/xstockstrat-marketdata/migrations/` stays byte-identical.
  - (1) Append a superseded note to the end of the Timeframe vocabulary paragraph at `services/xstockstrat-marketdata/CLAUDE.md:17`. It refers back to the stored set, says migration 001's `'1m','5m','1h','1d'` comment is historical and kept because of F-01, says `1m`/`5m` are not part of the stored set and no current write path produces them, and says migration 003 leaves legacy `1m`/empty rows in place. No "removed"/"not stored" in any letter case (R-4); cites by symbol (`internal/timeframe#ToCanonical`), not line.
  - (2) In `services/xstockstrat-marketdata/docs/context-constitution-findings.md`, delete row `:12` and append one § Resolved bullet (`RESOLVED 2026-11-30`, `(feature 376)`, `leave-and-record (F-01)`, a pointer to the CLAUDE.md note, "supersedes the 2026-08-27 re-check note"). Its title does not reuse `Migration 001 column comment`. New (D-12): the bullet also says report `2026-10-19-marketdata-claude-md-drift-defect` closes by derivation when feature 376 launches. The `Last refreshed` line, the `:49` note and the report row stay unedited.
  - (3) Close-out is verification only (D-9): it re-runs the three report-item checks as the C-15 regression check. (i) Timeframe vocabulary has `superseded` + `001_marketdata_hypertables`. (ii) The `MarketDataHandler` doc-comment block has `native gRPC` and 0 lines matching both `implements` and `Connect` (D-11). (iii) Only the `fmp.enabled` row names `fundamentalsEnabled` and `internal/service/marketdata_service.go`, with no line cite. No sidecar write and no report-row deletion; if (ii) or (iii) fails, execute stops and records an Open Thread (feature-174 trap).
  - (4) Wording guard: the spec opens platform.feature @AC-3, proto-deprecated-field-removal-program.feature @AC-8 and fix-config-keys-drift.feature @AC-7 directly; `grep -ciE 'removed|not stored'` over the whole Timeframe vocabulary line must return 0 (baseline 0 today).
  - (5) In `/sdd-spec`, rewrite @AC-1: narrow When/Then to CLAUDE.md § Timeframe vocabulary (D-6) and replace the "marked resolved" Then with "row absent from § Documentation that lies; a § Resolved bullet carries `leave-and-record (F-01)` and `(feature 376)`" (D-10).
  - (6) The pass condition's "unchanged" checks are by text, not line number (D-10): the `Last refreshed 2026-11-15` line is present, the report-row text is byte-identical to `origin/main-dev`, and `git diff --exit-code` passes on the report `.status` sidecar and on `migrations/`.
  - Carried threads: (a) the context-forge-generated CAGG/compression pointer at CLAUDE.md:4 is left for `/context-constitution` (D-8); (b) the report row and sidecar resolve by derivation at launch and are pruned afterwards (D-9); (c) the D-5 date literal is pending the operator's ruling on P-2.
- **Strongest open objection (non-blocking): O-5, with petition P-2 to REOPEN D-5 (date literal only).** D-5 anchors the § Resolved check on the literal `RESOLVED 2026-11-30`, but the findings file dates bullets on the day the resolving edit lands (findings `:51-57`). If execute runs after 2026-11-30, the bullet carries a false date or the check fails. Proposed variant: date the bullet on the execute day and anchor on `RESOLVED 20` + `leave-and-record` + `(feature 376)` inside § Resolved. Interim: D-5 is honoured as written, and thread (c) records the gap.
- **Closed this round:** O-4 (operator ruling on REOPEN D-4 / P-1; D-4 superseded by D-9) and O-1 (its flip-and-delete halves overruled; its re-verify half is item 3).
- **Floor status:** no F-* breach. F-01 is honoured; `migrations/` is untouched and guarded by `git diff --exit-code`.
- **Uncovered @AC changes:** `376-fix-marketdata-doc-drift/acceptance.feature@AC-1` is an EXTEND of the feature's own scenario (D-6, D-10), not covered by an operator decision. This feature's @AC-2 and @AC-3, platform.feature@AC-3, proto-deprecated-field-removal-program.feature@AC-8 and fix-config-keys-drift.feature@AC-7 are PRESERVE. No CHANGE to a durable rule.
- **Gate:** rounds ≥ 2, no Floor breach, no blocking objection, no uncovered CHANGE: the auto-approve conditions are met. The next `/sdd-batch` run resumes from the state below.

```sdd-batch-design-state
{
  "round": 3,
  "synth": {
    "approach": "This is a docs-only change done in one step. It is the round-3 proposal plus the adversary's non-blocking fixes. D-1, D-2, D-3, D-5, D-6, D-7 and D-8 stand. D-4 is superseded by D-9, which is the operator ruling of 2026-11-30. R-1 to R-5 are respected. Nothing under `services/xstockstrat-marketdata/migrations/` changes.\n\n1. **Note (D-1, D-2).** Append a sentence pair to the end of the Timeframe vocabulary paragraph at `services/xstockstrat-marketdata/CLAUDE.md:17`. Append only; that line holds the whole paragraph.\n   - It says the migration `001_marketdata_hypertables` inline comment `'1m','5m','1h','1d'` is historical and superseded, and that the comment is kept because of F-01.\n   - It refers back to the stored set already stated in the paragraph and does not restate it.\n   - It says `1m`/`5m` are not part of that set, no current write path produces them, and migration `003_canonicalize_ohlcv_timeframe` leaves legacy `1m`/empty rows in place.\n   - It never uses \"removed\" or \"not stored\" in any letter case (R-4).\n   - It cites by symbol (`internal/timeframe#ToCanonical`), never by line number.\n\n2. **Findings file (D-3, D-7)**, `services/xstockstrat-marketdata/docs/context-constitution-findings.md`.\n   - Delete row `:12`.\n   - Append one § Resolved bullet after the last existing bullet (currently `:57`, the feature-323 bullet), in the `:52` form `**RESOLVED <date> — <title>**:`.\n   - The title must not contain `Migration 001 column comment`.\n   - The body contains `(feature 376)`, `leave-and-record (F-01)`, a pointer to the CLAUDE.md § Timeframe vocabulary note, and \"supersedes the 2026-08-27 re-check note\".\n   - **New (D-12):** the body also contains one clause saying report `2026-10-19-marketdata-claude-md-drift-defect` closes by derivation when feature 376 launches (`.claude/skills/sdd-qa/reference/defect-filing.md:45-47`). This makes the window before launch, when the report row is still listed, explain itself without touching that row.\n   - The bullet date follows D-5 (`RESOLVED 2026-11-30`); see the D-5 petition below.\n   - Leave the `Last refreshed` line (R-5), the `:49` note and the report row (currently `:68`) unedited.\n\n3. **Close-out (D-9, which replaces D-4) is verification only.** The impl-spec's final item re-runs the three report-item checks as the C-15 regression check:\n   - (i) CLAUDE.md § Timeframe vocabulary contains both `superseded` and `001_marketdata_hypertables`.\n   - (ii) **(D-11)** Scoped to the `MarketDataHandler` doc-comment block (currently `internal/handler/marketdata_handler.go:19-20`): it contains `native gRPC`, and has 0 lines matching both `implements` and `Connect`. This covers all of @AC-2's Then, not just `implements both`.\n   - (iii) Only the `` | `fmp.enabled` `` row (currently `CLAUDE.md:66`, not `finnhub.enabled` at `:76`) names `fundamentalsEnabled` and `internal/service/marketdata_service.go`, with no `:NNN` or `L<n>` cite.\n\n   It does not write `docs/reports/2026-10-19-marketdata-claude-md-drift-defect.status`, which is already `triaged` / `ref feature:376` and is derived-resolved at launch. It does not delete the report row; `/sdd-archiver` or the next `/context-constitution` refresh prunes it after launch. If check (ii) or (iii) fails, execute stops and records the narrowed-report action as an Open Thread (feature-174 trap); it writes no sidecar.\n\n4. **Wording guard (O-2, closed).** The spec opens `platform.feature` @AC-3 (`:338-339`), `proto-deprecated-field-removal-program.feature` @AC-8 (`:10-11`) and `fix-config-keys-drift.feature` @AC-7 (`:8-9`) directly and records the path:line it reads. Then:\n   - **(D-11)** `sed -n` the Timeframe vocabulary line and run `grep -ciE 'removed|not stored'` on it, expecting 0. The check covers the whole line; the baseline is 0 today, verified this round.\n   - The stored set appears as `15m`/`1h`/`1d` by reference.\n   - The `fmp.enabled` row is absent from `git diff`.\n\n5. **@AC-1 rewrite (D-6, extended by D-10).** In `/sdd-spec`, edit `docs/roadmap/features/376-fix-marketdata-doc-drift/acceptance.feature` @AC-1 on the feature branch:\n   - Narrow When/Then to CLAUDE.md § Timeframe vocabulary (D-6).\n   - Replace the second Then, \"migration 001 row … is marked resolved with disposition leave-and-record (F-01)\". The new text says the row is absent from § Documentation that lies, and that a § Resolved bullet carries `leave-and-record (F-01)` and `(feature 376)`.\n\n   This is EXTEND of the feature's own new scenario. It changes no durable rule.\n\n6. **Open Threads.**\n   - (a) The stale CAGG/compression pointer at `CLAUDE.md:4` sits between context-forge markers (D-8), so it is left for `/context-constitution`.\n   - (b) The report row and the sidecar resolve by derivation at launch and are pruned afterwards (D-9).\n   - (c) The D-5 date literal is pending the operator's ruling on petition REOPEN D-5. If execute runs after 2026-11-30 and D-5 is not reopened, the bullet carries the D-5 date and the gap is recorded.\n\n**Pass condition.** All of these must hold. The starred checks fail at HEAD (C-15).\n- `git diff --exit-code origin/main-dev -- services/xstockstrat-marketdata/migrations/` exits 0.\n- \\* Check 3(i) passes.\n- \\* `Migration 001 column comment` has 0 hits between `## Documentation that lies` and `## Latent bugs`.\n- \\* § Resolved has exactly one bullet with both `RESOLVED 2026-11-30` and `leave-and-record` (D-5), and that bullet contains `(feature 376)`.\n- Checks 3(ii) and 3(iii) pass, and the item 4 greps pass.\n- **(D-10) \"Unchanged\" checks are by text, not line number:**\n  - `Last refreshed 2026-11-15 (`main-dev` @ `d5de836`).` is present.\n  - The `2026-10-19-marketdata-claude-md-drift-defect` table row is byte-identical to `origin/main-dev`, compared with grep on the row text.\n  - `git diff --exit-code origin/main-dev -- docs/reports/2026-10-19-marketdata-claude-md-drift-defect.status` exits 0.",
    "open_objections": [
      {
        "text": "REOPEN D-5 petition (date literal only), pending the operator. Under D-5 the § Resolved check is anchored on the literal `RESOLVED 2026-11-30`. The findings file dates a bullet on the day the resolving edit lands (`context-constitution-findings.md:51-57`). If execute runs after 2026-11-30, the bullet either carries a false date or the check fails. Proposed variant: date the bullet on the execute day and anchor the check on `RESOLVED 20` + `leave-and-record` + `(feature 376)` inside § Resolved. Interim: D-5 is honored as written, and Open Thread (c) records the gap.",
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
        "ac_id": "376-fix-marketdata-doc-drift/acceptance.feature@AC-2",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "376-fix-marketdata-doc-drift/acceptance.feature@AC-3",
        "kind": "PRESERVE",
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
      "Manually overwrite the report sidecar with `resolved` during execute (D-4 as written). The operator ruling of 2026-11-30 rejected it: `resolved` means 'fix merged', the report is derived-resolved at launch, and ALL-DONE 2.6 excludes it.",
      "Delete the findings report row (currently `:68`) during execute. The operator ruling rejected it, and it breaks the file's rule that a row stays until its report is resolved (`:63`).",
      "Narrow the report row in place, e.g. '(fixed by feature 376; pending launch)'. Lost because it is a second edit to a row the archiver prunes anyway, and the operator ruling leaves the row alone. The clause in the § Resolved bullet (D-12) gives the same clarity.",
      "Leave row `:12` in place with a '→ resolved, see § Resolved' marker, to match @AC-1's original 'marked resolved' wording. Lost because it contradicts D-3 and the file's delete-on-resolve convention (`:49-57`). @AC-1's Then is rewritten instead (D-10).",
      "Check 3(ii) as a negative grep on only `implements both`. Lost because it lets through a regression such as 'implements the Connect-RPC service', which @AC-2's Then forbids.",
      "Compare the unchanged lines `:6`/`:68` by line number. Lost because deleting `:12` shifts every later line and causes false failures.",
      "Run the wording grep case-sensitively. Lost because it lets `Removed` or `Not stored` slip past R-4."
    ],
    "open_risks": [
      "If the feature stalls before `launched`, row `:12` is gone while the report row and the sidecar stay open. The D-12 clause in the § Resolved bullet explains the gap, but nothing in this lifecycle closes it.",
      "The D-5 date literal is fragile if execute runs after 2026-11-30. It waits on the operator's ruling on the D-5 petition and is recorded as Open Thread (c).",
      "If the close-out finds a regression in the handler comment or the `fmp.enabled` row, the report must be narrowed instead of left to resolve at launch (feature-174 trap). Execute stops and records an Open Thread.",
      "The narrowed @AC-1 leaves the applied migration 001 still showing 1m/5m to anyone who reads it directly. This residual drift is accepted under F-01 and mitigated only by the CLAUDE.md note.",
      "Line hints (`:12`, `:57`, `:66`, `:68`, handler `:19-20`) may drift before execute. Every check is anchored on text and section."
    ],
    "constitution_rules_touched": [
      "F-01",
      "C-11",
      "C-15",
      "C-16",
      "C-18",
      "P-01",
      "P-02",
      "P-03",
      "P-04",
      "MARKETDATA-1",
      "MARKETDATA-2"
    ],
    "rationale": "**Operator ruling.** The operator ruling of 2026-11-30 sanctions P-1 and reopens D-4. D-4 is recorded as superseded by D-9 (close-out is verification only: no sidecar write, no deletion of the report row). That closes O-4, the blocking objection. It also closes O-1, whose flip-and-delete halves were overruled and whose re-verify half is covered by item 3.\n\n**Adversary claims checked in the worktree:**\n- The feature-branch `acceptance.feature` @AC-1 second Then does say the migration 001 row 'is marked resolved with disposition leave-and-record (F-01)'. D-3 deletes that row, so the Then is rewritten (D-10). This stays an EXTEND of the feature's own scenario under D-6.\n- The handler doc comment at `marketdata_handler.go:19-20` reads 'served only over native gRPC'. Check (ii) is broadened to `implements`+`Connect` so it matches @AC-2.\n- `CLAUDE.md:17` has 0 case-insensitive hits for `removed|not stored`, so the whole-line `-i` grep is a valid baseline.\n- `Last refreshed 2026-11-15 (`main-dev` @ `d5de836`).` is at `:6` and the report row is at `:68`. Both are now checked by text.\n\n**The date-literal objection.** It is valid, but D-5 settled the literal `RESOLVED 2026-11-30`. Changing it on my own would contradict a settled decision, so the approach honors D-5 and the date-agnostic variant goes to the operator as a REOPEN D-5 petition. This addresses the warning without breaching the register. It is non-blocking: if execute runs on 2026-11-30 the two are identical, and Open Thread (c) records the gap otherwise.\n\n**Approval state.** No Floor breach remains, since migrations/ is untouched and guarded. No blocking objection remains. There is no CHANGE to any durable @AC; @AC-1 is an EXTEND of the feature's own scenario. Rounds ≥ 2. The auto-approve conditions are met.",
    "register_delta": {
      "new_decisions": [
        {
          "text": "D: (supersedes D-4 per the operator ruling of 2026-11-30) Close-out is verification only. It re-runs the three report-item checks as the C-15 regression check. It does not write docs/reports/2026-10-19-marketdata-claude-md-drift-defect.status, which is already triaged / ref feature:376 and derived-resolved at launch. It does not delete the findings report row, which /sdd-archiver or the next /context-constitution refresh prunes after launch. If a check fails, execute stops and records the narrowed-report action as an Open Thread.",
          "evidence": "OPERATOR DECISIONS 2026-11-30 (REOPEN D-4 / P-1); .claude/skills/sdd-qa/reference/defect-filing.md:41,45-47; .claude/skills/sdd-execute/SKILL.md:203-210; context-constitution-findings.md:63,68"
        },
        {
          "text": "D: In /sdd-spec, @AC-1's second Then ('migration 001 row ... is marked resolved') is rewritten to say the row is absent from § Documentation that lies and a § Resolved bullet carries `leave-and-record (F-01)` and `(feature 376)`. The pass condition's 'unchanged' checks are by text, not line number: the `Last refreshed 2026-11-15` line is present, the report-row text is byte-identical, and `git diff --exit-code` passes on the .status sidecar. This is an EXTEND of the feature's own scenario (D-6).",
          "evidence": "origin/feature/fix-marketdata-doc-drift:docs/roadmap/features/376-fix-marketdata-doc-drift/acceptance.feature @AC-1; context-constitution-findings.md:6,12,68"
        },
        {
          "text": "D: Close-out check (ii) is scoped to the MarketDataHandler doc-comment block. It requires `native gRPC` there and 0 lines matching both `implements` and `Connect`. The R-4 wording grep runs case-insensitively (`grep -ciE 'removed|not stored'`) over the whole Timeframe vocabulary line, which has a baseline of 0.",
          "evidence": "internal/handler/marketdata_handler.go:19-20; acceptance.feature @AC-2; services/xstockstrat-marketdata/CLAUDE.md:17"
        },
        {
          "text": "D: The new § Resolved bullet includes one clause saying report 2026-10-19-marketdata-claude-md-drift-defect closes by derivation when feature 376 launches. This explains the window before launch, when the report row is still listed, without editing that row.",
          "evidence": "context-constitution-findings.md:63,68; .claude/skills/sdd-qa/reference/defect-filing.md:45-47"
        }
      ],
      "new_rejected": [
        {
          "text": "R: Narrow the findings report row in place ('fixed by feature 376; pending launch').",
          "why": "It is a second edit to a row that /sdd-archiver prunes, and the operator ruling leaves the row untouched. The D-12 clause in the § Resolved bullet gives the same clarity."
        },
        {
          "text": "R: Keep row :12 in place with a 'resolved, see § Resolved' marker, to match @AC-1's original 'marked resolved' wording.",
          "why": "It contradicts D-3 and the file's delete-on-resolve convention (findings:49-57). @AC-1's Then is rewritten instead."
        }
      ],
      "new_objections": [
        {
          "text": "REOPEN D-5 petition (date literal only), pending the operator. The `RESOLVED 2026-11-30` literal is false or fails if execute runs on a later day. The proposed variant dates the bullet on the execute day and anchors the check on `RESOLVED 20` + `leave-and-record` + `(feature 376)`. Interim: D-5 is honored, with Open Thread (c).",
          "blocking": false
        }
      ],
      "closed_objections": [
        {
          "id": "O-4",
          "how": "Operator ruling of 2026-11-30 on REOPEN D-4 (P-1). D-4 is superseded by a verification-only close-out with no sidecar write and no deletion of the report row (new decision)."
        },
        {
          "id": "O-1",
          "how": "Superseded by the operator ruling. Its sidecar-flip and row-removal halves were overruled, and its re-verify half is encoded as approach item 3 (checks i-iii) with Open Thread (b) for the derived resolution."
        }
      ],
      "reopen_petitions": [
        {
          "target": "D-5",
          "evidence": "This covers only the hard-coded `RESOLVED 2026-11-30` date literal. The findings file dates § Resolved bullets on the day the resolving edit lands (services/xstockstrat-marketdata/docs/context-constitution-findings.md:51-57: 2026-10-14, 2026-11-10, 2026-11-16, 2026-11-27). Round 1 fixed the literal without considering that execute can run on a later day, when the check would either fail or force a false date.",
          "is_new": true
        }
      ],
      "reopened": [
        "D-4"
      ]
    }
  },
  "floor_breaches": []
}
```

## Session 2026-11-30 — sdd-design

- Phase 0 Recon: recon.md (written earlier this batch; services: xstockstrat-marketdata; key reuse patterns: append to the CLAUDE.md § Timeframe vocabulary paragraph, and the findings file's own § Resolved bullet convention).
- Phase 1 Grilling: 4 rounds (full). Round 4 applied the operator ruling of 2026-11-30 on REOPEN D-5 / P-2. D-5 is superseded by D-13: the § Resolved bullet carries the UTC date of the execute-day edit. The check is self-anchored: exactly 1 bullet in § Resolved matches `RESOLVED <YYYY-MM-DD> — `, contains `leave-and-record` and `(feature 376)`, has a date ≥ 2026-11-30, and inside the execute step equals `date -u`. D-14 makes section bounds prefix matches and extends the R-4 wording grep to the new bullet. O-5 is closed; P-1 and P-2 are marked user reopened.
- Chosen approach: a docs-only single step. Append the superseded note to `services/xstockstrat-marketdata/CLAUDE.md` § Timeframe vocabulary. Delete findings row `:12` and add one § Resolved bullet dated on the execute day. Close-out is verification only. Rewrite @AC-1 (EXTEND, no date literal). `migrations/` stays byte-identical.
- Rejected: R-1..R-9 (edit migration 001, new COMMENT migration, MARKETDATA-1 cell, absolute "removed" wording, `Last refreshed` bump, narrowing the report row, keeping row :12 marked, a stored EXEC_DATE pass input, a git-log-derived date).
- Constitution rules touched: F-01, C-11, C-15, C-16, C-18, P-01..P-04, MARKETDATA-1, MARKETDATA-2. Floor breaches: none (F-01 honored).
- Business rules: @AC-1 EXTEND (feature's own scenario); this feature's @AC-2/@AC-3, platform.feature @AC-3, proto-deprecated-field-removal-program.feature @AC-8 and fix-config-keys-drift.feature @AC-7 PRESERVE. No CHANGE.
- Approval: auto-approved under the operator's standing authorization (session session_01NpS3HUK8kHaucYF2BrRoae, 2026-11-30). The impl-spec review loop must address every warning.
- Status: spec-ready → design-approved.

### Open Threads

- [ ] (a) The context-forge-generated CAGG/compression pointer at `services/xstockstrat-marketdata/CLAUDE.md:4` is out of scope and left for `/context-constitution` (D-8). Target: none in this feature.
- [ ] (b) The report row (findings `:68`) and the `.status` sidecar resolve by derivation at launch, and are pruned afterwards by `/sdd-archiver` or `/context-constitution` (D-9, D-12). If the feature stalls before `launched`, they stay open. Target: launch.
- [ ] If close-out check (ii) or (iii) finds a regression, execute stops and records the narrowed-report action here (feature-174 trap). Target: the execute step's close-out.
- [ ] Residual drift: applied migration 001 still shows 1m/5m to a direct reader. This is accepted under F-01 and mitigated only by the CLAUDE.md note. Target: none (accepted).
- [ ] Line hints (`:12`, `:57`, `:66`, `:68`, handler `:19-20`) may drift. Target: re-grep in `/sdd-spec` and at execute discovery; all checks are text- and prefix-heading-anchored.
- [ ] If the edit and its check straddle UTC midnight, the execute-day equality fails. Target: re-run the check in the same execute step (the ≥ 2026-11-30 floor still holds).
- Former thread (c) (the D-5 date literal) is withdrawn: the operator ruling on P-2 resolved it (D-13).

## Session 2026-11-30 — sdd-spec

- Generated implementation-spec.md with 1 step (`docs`). Status: design-approved → implementation-ready.
- @AC-1 in acceptance.feature was narrowed, as design item 5 requires (D-6, D-10; EXTEND of the feature's own scenario, no date literal):
  - When/Then now name only CLAUDE.md § Timeframe vocabulary.
  - The "marked resolved" Then is now "row absent from § Documentation that lies" plus "one § Resolved bullet, dated the day the fix lands, carries `leave-and-record (F-01)` and `(feature 376)`".
- Scenario coverage (C-15): Step 1 covers AC-1, AC-2 and AC-3.
  - AC-1 is the RED assertion. All 9 starred checks FAIL at `037783d` and all 7 unstarred checks PASS.
  - A simulated post-edit copy of the two files passes all 16 checks.
  - AC-2 and AC-3 are guards that pass before and after (close-out checks 3(ii) and 3(iii)).
- Key codebase findings:
  - The feature branch (`037783d`) is `origin/main-dev@c1d66ca` plus SDD docs, and `origin/main-dev` is now `7233c52`.
  - For the marketdata files this step edits, the only drift is one new § Latent bugs row (feature-325 warm set). The checks are text- and prefix-heading-anchored, so they are unaffected.
  - The `migrations/` tree is identical to `origin/main-dev`. Migration 001 `:11` carries the stale comment. `ToCanonical` is at `internal/timeframe/timeframe.go:16`. Migration 003's header says `''` and `1m` rows are "counted below, never rewritten".
  - Findings headings are at `:8`, `:20`, `:47` and `:60`. The row to delete is `:12`, and the last § Resolved bullet is `:57` (feature 323). The 2026-08-27 note is `:49`, the report row is `:68` and the sidecar is `triaged`.
  - Guards hold at HEAD. The handler comment `:20-21` says "served only over native gRPC". The `fmp.enabled` row (`CLAUDE.md:66`) cites `fundamentalsEnabled()` + `internal/service/marketdata_service.go` with no line number, and the symbol is at `:2041`.
- Exact note and bullet text are fixed in the spec, so execute does not compose wording (R-4/D-14 wording greps pass on both).

### Decisions

- The spec has one `docs` step with `**TDD**: N/A (docs, no code)`. RED-before-GREEN applies to the check block instead.
  - No `service` step means no C-08 test pairing.
  - A separate verification-only `test` step would have no file to commit. design.md places the close-out inside the single execute step (Open Risks).
- The verification script is self-contained and stateless (R-8). Its date check reads the bullet's own date: it must be ≥ 2026-11-30 and must equal `date -u +%Y-%m-%d` in the same shell (D-13).

### Open Threads

- [ ] If `/context-constitution` refreshes the marketdata findings file on `main-dev` before execute, three unstarred checks change: the `Last refreshed` literal, the 2026-08-27 note comparison and the report-row comparison. In that case re-baseline them from the new `origin/main-dev` text and log a Deviation. Do not edit those lines. Target: `/sdd-execute` discovery.
- Carried unchanged from the sdd-design session: (a) the CLAUDE.md:4 pointer, (b) the derived resolution at launch, the close-out regression trap, the residual migration-001 drift, line-hint drift, and the UTC-midnight straddle.

## Session 2026-11-30 — sdd-review impl-spec (advisory)

- Result: 0 failures, 4 warnings (advisory, did not block). Overlap: WARN, file-level only.
- Addressed (implementation-spec.md edited, 9a466e1):
  - [x] Step 1: the FR-1 `migrations/` check compared against the moving `origin/main-dev` (C-15 / F-01 guard). It now diffs against the fork point `B=$(git merge-base HEAD origin/main-dev)`. The `.status` sidecar check had the same flaw and was changed the same way. Verified 2026-11-30: the fork point is `c1d66ca`, both diffs are empty, and the block still shows 9 starred FAIL / 7 unstarred PASS on the pre-step tree. This replaces design's literal `git diff --exit-code origin/main-dev` with the fork-point form; it guards the same invariant.
  - [x] Step 1: the `*bullet date = today (UTC)` check depends on the wall clock (D-13). The Verification results now say that on a re-run outside the execute step this single FAIL is expected, and `*bullet date >= 2026-11-30` is the durable date check. D-13 itself is unchanged.
  - [x] Informational warnings (AC-2/AC-3 are guards only; line hints match the worktree): confirmed, no edit needed.
- Still open (carried into execution):
  - [ ] Overlap: `services/xstockstrat-marketdata/docs/context-constitution-findings.md` is also modified by in-flight features 320 (`fix-vendor-key-in-url`) and 325 (`fix-ui-gating-gaps`). The edited regions are disjoint, but expect a rebase on this file. No merge-order entry is required (no migration, proto or config-key collision). Target: `/sdd-execute` discovery (re-anchor by text, Instruction 1).

## Session 2026-11-30 — sdd-execute sequential (sdd-batch-execute)

- Up-front confirmation: the operator approved the plan with this record (binding, verbatim):
  `{"dev":"df77b2cccde2dbeba6f4e16c772a73cac654a20e","directive":"conditional","mainDev":"7233c52d41ddeede8d961071c628ea6b5591cc26","mismatches":[{"detail":"Non-blocking: only the line-number hints have moved, and the spec marks them as hints only (Instruction 1 re-anchors by text). In the merged tree (df77b2c + 7233c52 merged -X ours, local HEAD 9f4d83d) services/xstockstrat-marketdata/docs/context-constitution-findings.md has shifted by +1 from the Resolved section on: '## Resolved' is at :48 (spec says :47), '## Filed as defect reports (2026-10-19)' at :61 (spec :60), the 2026-08-27 re-check note at :50 (spec :49), the last feature-323 bullet '- **RESOLVED (feature 323)** 2026-11-27' at :58 (spec :57), and the report row [`2026-10-19-marketdata-claude-md-drift-defect`] at :69 (spec :68). :6 'Last refreshed 2026-11-15 (`main-dev` @ `d5de836`).', the :8 and :20 headings and the :12 '| Migration 001 column comment ...' row still match. The Timeframe vocabulary line is 1406 bytes without its newline (spec says 1407, which counts the newline). Every other evidence anchor matches the spec: migration 001 line 11 comment; ToCanonical at timeframe.go:16 returning 15m/1h/1d with a default branch saying they are 'unresolvable'; migration 003 'never rewritten'; the CLAUDE.md:17 paragraph ending '— they are just no longer requestable/fetchable.' with 0 hits for superseded, 001_marketdata_hypertables and removed|not stored; the sidecar reads 'triaged / ref: feature:376-fix-marketdata-doc-drift'; the handler comment at marketdata_handler.go:20-21 with the assertion at :18; the fmp.enabled row at CLAUDE.md:66; fundamentalsEnabled at marketdata_service.go:2041. Both Files paths exist. Running the Verification block gives the expected RED: all 9 starred checks FAIL, all 7 unstarred checks PASS, exit 1.","n":1}],"pending":[1],"specHash":"c8380c20ae060db1c3bebb991b4e584176fc9ec7"}`
- Merged `origin/main-dev@7233c52` into the feature branch (24f44e22c; resolver and ledger-guard clean).
- Re-spec commits (`respec(fix-marketdata-doc-drift)`, conditional directive, Step 1 line hints only):
  - e669c23e0 respec(fix-marketdata-doc-drift): align steps 1 with current codebase
- The `Last refreshed` line is unchanged on `main-dev@7233c52`, so the Open Thread about re-baselining the three unstarred checks does not trigger.
- Status set to `in-progress`; Step 1 is pending.

```sdd-batch-setup
{"mainDev":"7233c52d41ddeede8d961071c628ea6b5591cc26","date":"2026-11-30"}
```

## Session 2026-11-30 — sdd-execute sequential (step 1)

- Tooling setup (steps 1): docs step, none needed (git/awk/grep/node present ✓).
- Discovery re-anchored by text on `origin/feature/fix-marketdata-doc-drift@084b6b7`: every Codebase Evidence anchor confirmed (migration 001 `:11` comment, `ToCanonical` at `timeframe.go:16`, migration 003 "never rewritten", Timeframe vocabulary at `CLAUDE.md:17`, findings row `:12`, `## Resolved` `:48`, last bullet `:58`, report row `:69`, sidecar `triaged`, handler comment `:20-21`, `fmp.enabled` row `:66`, `fundamentalsEnabled` at `marketdata_service.go:2041`).

### Step 1 — docs: Record the migration 001 timeframe comment as superseded and resolve the findings row [done]
- Appended the superseded note to the § Timeframe vocabulary paragraph of the marketdata `CLAUDE.md`; deleted the `Migration 001 column comment` row from § Documentation that lies and appended one § Resolved bullet dated `date -u +%Y-%m-%d` = `2026-11-30`. Migrations, sidecar, `Last refreshed` line, the 2026-08-27 note and the report row are untouched.
- Files modified: `services/xstockstrat-marketdata/CLAUDE.md`, `services/xstockstrat-marketdata/docs/context-constitution-findings.md`
- TDD: N/A (docs). AC-1 red: 9 starred checks FAIL / 7 unstarred PASS, exit=1 (`.sdd-logs/v-1.log`) → green: 16/16 PASS, exit=0 (`.sdd-logs/v-2.log`). AC-2/AC-3 guards (3(ii), 3(iii)) PASS before and after, so no close-out regression and no narrowed-report Open Thread.
- Pass condition: `git diff --name-only HEAD -- services/ docs/reports/` lists only the two Files; the findings diff is exactly one `-` row and one `+` bullet.
- `node scripts/check-config-wiring.mjs --final`: exit=0 (2 `REPORTED:` lines, both outside this feature: analysis `fundamentals.provider` and trading `trading_state` readers-disagree).
- Status: in-progress → code-completed. No insights ledger entry (nothing generalizes beyond existing conventions).
- Deviations: none

## Session 2026-11-30 — sdd-batch-execute promotion plan (awaiting operator confirm)

```sdd-batch-promotion-plan
## Promotion plan - fix-marketdata-doc-drift (feature 376)

### Verdicts
| @AC | target suite (path) | CREATE/APPEND | verdict | note |
|---|---|---|---|---|
| AC-1 | services/xstockstrat-marketdata/acceptance/fix-marketdata-doc-drift.feature | CREATE | NEW | Single-service guarantee (marketdata docs: ohlcv.timeframe documentation, MarketDataHandler comment, CLAUDE.md fmp.enabled row). No existing suite asserts it. |

### Ready-to-write blocks
--- /home/user/xstockstrat/services/xstockstrat-marketdata/acceptance/fix-marketdata-doc-drift.feature (CREATE) ---
# Promoted from docs/roadmap/features/376-fix-marketdata-doc-drift/acceptance.feature at integration
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-376` tag.
# Durable business rules xstockstrat-marketdata guarantees for its own documentation accuracy.

Feature: xstockstrat-marketdata - documentation matches the current surface
  What xstockstrat-marketdata guarantees: its docs describe the current timeframe vocabulary, the gRPC-only surface and symbol-anchored citations.

  @AC-1 @regression @feature-376
  Scenario: The marketdata docs describe the current timeframe vocabulary, the gRPC-only surface and a symbol-anchored citation
    Given the canonical stored timeframe set is `15m`, `1h`, `1d` (`internal/timeframe`)
    And the service exposes gRPC only (no HTTP/Connect server)
    When an agent reads the `ohlcv.timeframe` documentation, the `MarketDataHandler` doc comment and the CLAUDE.md `marketdata.fmp.enabled` row
    Then no read surface lists `1m` or `5m` as a stored timeframe or omits `15m`
    And the `MarketDataHandler` comment names only the gRPC service interface
    And the CLAUDE.md row cites `internal/service/marketdata_service.go#fundamentalsEnabled` with no bare line number

### Notes / ambiguities / conflicts
- Source scenario carries only @AC-1 @regression (no @FR-n tag); none was invented, so the promoted block keeps @AC-1 @regression and adds @feature-376. If the caller wants an @FR tag it must come from the reviewed source.
- Attribution: the observable subject is marketdata's own docs/comments, so it goes to the marketdata suite, not platform.feature.
- Dedup: grepped services/xstockstrat-marketdata/acceptance/*.feature and docs/sdd/business-rules/platform.feature for timeframe, Connect-RPC and fundamentalsEnabled, and for feature-376. There was no overlap and no conflict. proto-deprecated-field-removal-program.feature (Bar.timeframe wire omission) and platform.feature:340-342 (deprecated TIMEFRAME_* enum members stay defined) concern wire behavior, not documentation. They do not contradict this scenario.
- The acceptance/ directory already exists. Only the CREATE of the new file is needed.
- I read acceptance.feature from the local working tree, not via git show on origin/feature/fix-marketdata-doc-drift. The caller should confirm the branch copy matches.

### Coverage check
- Source scenarios: 1. Planned (NEW+DUP+OVERLAP): 1 (NEW 1). Nothing skipped.
```

## Session 2026-11-30 (main session — corrected C-16 promotion plan, operator-approved)

- The earlier `sdd-batch-promotion-plan` block was planned from the stale main-dev copy of acceptance.feature (1 scenario). Operator approved replacing it with the plan below, built from the branch's 3 scenarios. The LAST block is authoritative.

```sdd-batch-promotion-plan
## Promotion plan - fix-marketdata-doc-drift (feature 376) — CORRECTED 2026-11-30 (main session, operator-approved)

Supersedes the earlier block above: that plan was built from the stale main-dev copy of acceptance.feature
(1 scenario, triage-era wording). This plan is built from acceptance.feature on origin/feature/fix-marketdata-doc-drift.

### Verdicts
| @AC | target suite (path) | CREATE/APPEND | verdict | note |
|---|---|---|---|---|
| AC-1 | services/xstockstrat-marketdata/acceptance/fix-marketdata-doc-drift.feature | CREATE | NEW | CLAUDE.md § Timeframe vocabulary records migration 001's comment as superseded; migrations untouched (F-01) |
| AC-2 | same file | CREATE | NEW | MarketDataHandler doc comment names only native gRPC |
| AC-3 | same file | CREATE | NEW | fmp.enabled row cites fundamentalsEnabled by symbol, no line number |

### Ready-to-write blocks
--- services/xstockstrat-marketdata/acceptance/fix-marketdata-doc-drift.feature (CREATE) ---
# Promoted from docs/roadmap/features/376-fix-marketdata-doc-drift/acceptance.feature at integration
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-376` tag.
# Durable business rules xstockstrat-marketdata already guarantees — a rule enters only by promotion
# from a reviewed feature acceptance.feature, never by hand-authoring.

Feature: fix-marketdata-doc-drift (bug fix)
  Regression guard: marketdata docs record the superseded migration 001 timeframe comment without editing the
  applied migration, describe the handler as native gRPC only, and cite fundamentalsEnabled by symbol.

  @AC-1 @FR-1 @FR-2 @FR-3 @regression @feature-376
  Scenario: The stale migration 001 timeframe comment is recorded as superseded without editing the applied migration
    Given the canonical stored timeframe set is `15m`, `1h`, `1d` (`internal/timeframe#ToCanonical`)
    And `migrations/001_marketdata_hypertables.up.sql` is applied and carries the inline comment `'1m','5m','1h','1d'` on the `marketdata.ohlcv` `timeframe` column
    When an agent reads the § Timeframe vocabulary paragraph of `services/xstockstrat-marketdata/CLAUDE.md`
    Then that paragraph states that the migration `001_marketdata_hypertables` inline comment is historical and superseded, alongside the canonical stored set `15m`, `1h`, `1d`
    And the migration 001 row is absent from § Documentation that lies in `docs/context-constitution-findings.md`
    And one § Resolved bullet in that file, dated the day the fix lands, carries `leave-and-record (F-01)` and `(feature 376)`
    And `migrations/001_marketdata_hypertables.up.sql` is byte-identical to `main-dev` and no file under `services/xstockstrat-marketdata/migrations/` is added, modified or deleted

  @AC-2 @FR-4 @regression @feature-376
  Scenario: The MarketDataHandler doc comment names only the native gRPC surface
    Given the marketdata service exposes gRPC only (the HTTP/Connect server was removed)
    When an agent reads the `MarketDataHandler` doc comment in `internal/handler/marketdata_handler.go`
    Then the comment says the handler is served only over native gRPC
    And the comment does not claim the handler implements a Connect-RPC (HTTP) service

  @AC-3 @FR-5 @regression @feature-376
  Scenario: The CLAUDE.md fmp.enabled row cites fundamentalsEnabled by symbol, not by line number
    Given `fundamentalsEnabled` is defined in `internal/service/marketdata_service.go`
    When an agent reads the `fmp.enabled` row of the Config Keys table in `services/xstockstrat-marketdata/CLAUDE.md`
    Then the row names `fundamentalsEnabled` and `internal/service/marketdata_service.go`
    And the row carries no `:<line>` or `L<line>` line number for that citation

### Notes
- Dedup: grep of services/xstockstrat-marketdata/acceptance/*.feature and docs/sdd/business-rules/platform.feature for Connect-RPC, MarketDataHandler, fundamentalsEnabled, Timeframe vocabulary, 001_marketdata_hypertables → 0 hits. No overlap, no CHANGE to an existing rule.
- Scenario text is copied verbatim from the branch acceptance.feature; only `@feature-376` is appended to each tag line.

### Coverage check
- Source scenarios: 3. Planned: 3 (NEW 3). Nothing skipped.
```

## Session 2026-12-01 (CI: feature status automation)

- Promotion PR #1674 merged to main
- Feature promoted and committed: 095a942406b4f1011fb4f490b34be692cb669c7b
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-01
