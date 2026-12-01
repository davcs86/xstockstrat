# Context Log: fix-retired-surface-proto-cleanup

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-10 (/sdd-triage)

- Bugs reported via defect reports (Issues disabled):
  - docs/reports/2026-10-19-trading-mode-axis-retained-defect.md — Retired trading_mode axis still plumbed through watchers, marketdata and service docs (SEV-3)
  - docs/reports/2026-10-19-opportunity-sparkline-removal-residue-defect.md — Server-side opportunity sparkline removed but acceptance, proto field and agent projection remain (SEV-3)
  - docs/reports/2026-10-19-proto-contract-hygiene-defect.md — Proto contract hygiene drift (SEV-3)
- Cluster rationale: all three are residue of retired or drifting contract surfaces; they share one proto edit + buf breaking pass and one config-seed cleanup migration.
- Severity: SEV-3
- Routed to SDD path (Track C)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenarios @AC-1..3), context.md
- Affected services (from reports): packages/proto, analysis, indicators, ingest, trading, portfolio, marketdata, config, identity, ledger, notify, agent
- Root cause hypotheses: incomplete sweeps after features 147 and 227; no proto cleanup pass
- Recommended design depth: full → `/sdd-design fix-retired-surface-proto-cleanup` (rationale: proto change + config-seed migration + ≥2 affected services incl. xstockstrat-agent)
- Development branch: feature/fix-retired-surface-proto-cleanup

## Session 2026-11-10 — sdd-review product-spec

- Product spec approved. Status: draft → spec-ready.
- Warnings: bug-template conventions (no FR-N/@FR tags); retired-key contracts (namespace-relative stored keys, migration shape) deferred; Q6 needs operator C-16 sign-off before /sdd-spec; first review FAILed crit 5 (fixed: classification table, breaking items out of scope); overlap FAIL with 330 resolved (330 owns the 028 TTL row)
- Overlap findings: WARN: indicators.proto with 310, trading.proto with 312, config.proto with 328; config migration NNN with 321/330; trading.broker.paper coordination with 321
- Recommended design depth: full (proto (non-breaking) + config migration; many services)
- Tree: ccr-500a9eb9-nvk45x (origin/main-dev 0fecb24d + triage/docs commits; no feature branch yet)

## Session 2026-11-10 (operator decisions before /sdd-design)

- C-16 sign-off: durable `@AC-8 @feature-191` loses its `BatchGetBars ... (sparkline)` clause (sparkline is client-side since feature 227); its other clauses stay.

## Session 2026-11-11 — sdd-batch design gate (round 2)

- `/sdd-design fix-retired-surface-proto-cleanup` (full) is halted at its approval gate after round 2 (gate policy: halt). design.md has not been written and status.md is unchanged. The register is in `debate.md` (D-1..D-10, R-1..R-6, O-1..O-3).

### Open Threads

- **Approach**:
  - Round-1 steps 1–8 stand as D-1..D-8: the proto deprecations/additions, a BatchGetBars enum-first read with both fields sent, no migration 048 plus a launch-gate query, agent parity excluding deprecated fields, and config-governance.md-only docs.
  - Round 2 settles the SnapshotOfflinePositions carrier (D-9). There is one hoisted `userID := req.UserId` under a scoped SA1019 nolint at trading.go:1174, and the handler :90 write keeps its own directive. The :1193-1194 ownership comment is rewritten, the signature is unchanged, and the ListOrders/GetOrder reads are untouched.
  - Round 2 also records the Go P-06 waiver accurately (D-10). The test call sites are updated first, and the resulting compile failure is the RED. If the tdd-gate rejects a compile RED, this is logged as a P-06 deviation.
- **Strongest open objection**: O-1 (non-blocking). `ComputeIndicatorRequest.timeframe_enum` has no reader or producer (C-18).
  - D-2 still recommends keeping it to satisfy AC-3.
  - It closes only on a recorded operator answer to "keep enum (recommended) / amend AC-3 to deprecation-only", given at the C-11 design-approval gate or in this file. Silence is not an answer (R-5).
- **Floor status**: no breaches.
- **Uncovered @AC changes**: `@AC-1..3 (322)` EXTEND, not covered by an operator decision. The `@AC-8 @feature-191` CHANGE is covered by the 2026-11-10 C-16 sign-off. PRESERVE: `@AC-2..5 @feature-305`, `@AC-5/@AC-9 @feature-196`, and the UI sparkline-ohlc-replacement OHLC strip.
- **Open risks**:
  - The tdd-gate may reject a compile-only RED.
  - The hoisted-local refactor touches the ownership gate at trading.go:1196, so trading_ownership_test.go must stay green.
  - Carried forward:
    - buf breaking has not been run with message-level deprecation on common.v1.Error/Decimal.
    - Field number 7 may collide with features 310 and 312.
    - The TS generated names are unverified.
    - Migration 046 may have left keep-and-report rows.
    - Python deprecation warnings are unverified.
    - The agent projection silently drops deprecated fields.

```sdd-batch-design-state
{
  "round": 2,
  "synth": {
    "approach": "Round 2 keeps round-1 steps 1–8 unchanged, as settled by D-1 to D-8. It adds three refinements, with no new mechanism.\n\n1. PROTO, BATCHGETBARS, AGENT, ANALYSIS, CONFIG DOCS, FINDINGS\nUnchanged from the prior state:\n- Proto edits: analysis.proto:626, indicators.proto:60 plus timeframe_enum=7, marketdata.proto:333 plus timeframe_enum=7, trading.proto:336, and common.proto:21,28 at message level, with a comment-only fallback.\n- BatchGetBars: the server reads the enum first, and all three producers send both fields (D-1).\n- No migration 048, but a launch-gate query (D-4).\n- Agent parity guard excludes deprecated fields (D-7).\n- Docs scope is config-governance.md:153-154,311,416,549-550 only (D-8).\n\n2. TRADING SnapshotOfflinePositions CARRIER (O-2), settled now rather than deferred to /sdd-spec\n- The handler keeps `req.Msg.UserId = extractUserID(ctx)` at services/xstockstrat-trading/internal/handler/trading.go:90, with its own scoped `//nolint:staticcheck // SA1019`. The service signature does not change, and the handler call at :91 stays as is.\n- At the top of SnapshotOfflinePositions (services/xstockstrat-trading/internal/service/trading.go:1174), hoist exactly one `userID := req.UserId //nolint:staticcheck // SA1019: handler-injected from x-user-id; body value overwritten`.\n- The five reads at :1178, :1196, :1274, :1276 and :1284 then use `userID`. I re-verified those five lines with grep this round.\n- Rewrite the ownership-invariant comment at :1193-1194 so it names `userID` and keeps its ≤2-line constraint (CLAUDE.md behaviour 5).\n- Do NOT touch :1646, :1652 or :1730. They belong to ListOrders/GetOrder, which are not deprecated.\n- Test literals (trading_offline_test.go:677 snapshotReq helper, :1398 table case, trading_ownership_test.go:104) get directives only where golangci-lint flags them, per D-6. The helper-level directive in snapshotReq is preferred.\n- Fallback, used only if a reviewer rejects even the single hoisted directive: an explicit `userID string` parameter, which costs about 35 test edits.\n\n3. ComputeIndicatorRequest.timeframe_enum (O-1)\n- D-2 stands as the recommendation: keep field 7 with an \"ignored by server\" comment (indicators app/handlers/servicer.py:214-241).\n- Design.md lists one explicit operator question at the C-11 design-approval gate: \"keep enum (recommended, satisfies AC-3 at acceptance.feature:28) / amend AC-3 to deprecation-only\".\n- O-1 closes only on a recorded operator answer. That answer can be design approval with the question explicitly listed, or a context.md entry.\n- With no recorded answer, O-1 stays open. The orchestrator must not close it on silence.\n\n4. GO P-06 (O-3): record the waiver accurately\n- Go execution order: first update the test-file call sites to the new signatures. Those are config_test.go in trading, portfolio and marketdata, plus the marketdata NewLiveClient(settings) caller in its tests.\n- Capture the resulting compile failure of the test package against the old NewWatcher(endpoint, env, tradingMode, …) / NewLiveClient(settings, paper) as the RED evidence. Then change the implementation (GREEN).\n- context.md and design.md record: \"RED available only as a compile failure. No assertion-level RED exists, because the Go watch requests already omit trading_mode (trading internal/config/config.go:87-93, portfolio :74-80). The compile-time signature removal is the guard.\"\n- If the tdd-gate (.claude/skills/sdd-execute/reference/tdd-gate.md:35,56-59) does not accept a compile failure as RED, log it as a recorded P-06 deviation with that exact text, not as \"no RED possible\".\n- No grep guard is added.",
    "open_objections": [
      {
        "text": "O-1 (refined): ComputeIndicatorRequest.timeframe_enum has no reader or producer (C-18). It stays open until the operator answers the 'keep enum / amend AC-3' question at the C-11 design-approval gate or in context.md. It cannot be closed on silence or on the orchestrator's own authority.",
        "blocking": false
      }
    ],
    "floor_breaches": [],
    "business_rule_changes": [
      {
        "ac_id": "@AC-8 @feature-191",
        "kind": "CHANGE",
        "covered_by_operator_decision": true
      },
      {
        "ac_id": "@AC-1 (322)",
        "kind": "EXTEND",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "@AC-2 (322)",
        "kind": "EXTEND",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "@AC-3 (322)",
        "kind": "EXTEND",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "@AC-3..5 @feature-305",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "@AC-2 @feature-305",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "@AC-5 @feature-196",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "@AC-9 @feature-196",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "UI sparkline-ohlc-replacement.feature (opportunities OHLC strip)",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      }
    ],
    "rejected_alternatives": [
      "Deciding at /sdd-spec between per-line nolint and a hoisted local, based on a directive count. Lost because the count is already known to be five service reads plus the handler write, which exceeds the proposal's own threshold. Leaving the choice open hands design's decision to the implementer.",
      "An explicit userID string parameter on SnapshotOfflinePositions. Lost on cost: about 35 test edits in a deprecation-only SEV-3, while the field-removal follow-up has to move the carrier anyway. It is kept as the fallback if the single hoisted directive is rejected.",
      "Treating the absence of an operator answer as acceptance of the O-1 default. Lost because that is a silent guess (CLAUDE.md behaviour 1, C-11).",
      "Describing O-3 as 'no RED possible'. Lost because it is inaccurate: the compile failure after updating the test call sites first is a real failing-first state.",
      "A Go unit test asserting TradingMode == UNSPECIFIED on the built watch request. Lost because it passes both before and after the fix (the field is already omitted), so it is not a RED."
    ],
    "open_risks": [
      "The tdd-gate may not accept a compile failure as RED. If it does not, the Go steps carry a recorded P-06 deviation instead of red→green evidence.",
      "The hoisted-local refactor touches the ownership gate at trading.go:1196. trading_ownership_test.go must stay green, and the rewritten :1193-1194 comment must keep the invariant that the header overwrites the body.",
      "Carried forward: buf breaking has not been run with message-level deprecation on common.v1.Error and Decimal. Field number 7 may collide with in-flight features 310 and 312. The generated TS enum and field names (timeframeEnum / TIMEFRAME_1DAY) are unverified. Migration 046 may have left keep-and-report rows. Python protobuf deprecation warnings are unverified. The agent projection silently drops deprecated fields."
    ],
    "constitution_rules_touched": [
      "C-11",
      "C-15",
      "C-16",
      "C-18",
      "P-02",
      "P-03",
      "P-06",
      "F-04",
      "F-09",
      "PLAT-4",
      "PLAT-5"
    ],
    "rationale": "The adversary found the approach SOUND and raised only non-blocking refinements. I checked each one against the code.\n\n- O-2: grep shows `req.UserId` read at trading.go:1178, 1196, 1274, 1276 and 1284, with ListOrders/GetOrder reads at 1646, 1652 and 1730. The directive count is therefore already known, and committing to the hoisted local now prevents F-09 from freezing an implementer's ad-hoc choice. The comment at 1193-1194 names req.UserId and states a load-bearing ownership invariant, so it has to be updated to name the local. O-2 closes on this concrete answer.\n- O-1: the proposal's \"default stands on silence\" contradicts behaviour 1 and C-11. O-1 therefore stays open, non-blocking, until the operator answers. D-2 still stands as the recommendation, so this is not a new decision that contradicts it.\n- O-3: the excerpt of tdd-gate.md has a RED requirement (:35) and a deviation path (:59), and says nothing about compile failures. The waiver is reworded to be accurate, with the compile-RED captured as evidence. O-3 closes.\n\nNo settled D-n is contradicted, no R-n is reintroduced, and no closed O-n is re-raised. Neither side filed a REOPEN.",
    "register_delta": {
      "new_decisions": [
        {
          "text": "SnapshotOfflinePositions keeps the deprecated user_id as the in-process carrier. The handler write at trading.go:90 keeps its own scoped nolint. The service hoists one `userID := req.UserId //nolint:staticcheck // SA1019…` at :1174, and the reads at :1178,1196,1274,1276,1284 use it. The :1193-1194 ownership comment is rewritten to name the local. The ListOrders/GetOrder reads at :1646,1652,1730 are untouched. The signature does not change.",
          "evidence": "grep of services/xstockstrat-trading/internal/service/trading.go and internal/handler/trading.go:90-91 (round 2)"
        },
        {
          "text": "Go P-06: update the test call sites first, then capture the test-package compile failure against the old NewWatcher/NewLiveClient signatures as RED. Record it as 'compile-only RED; no assertion-level RED because trading_mode is already omitted', or as a P-06 deviation if the tdd-gate rejects a compile RED. Never record it as 'no RED possible'.",
          "evidence": "trading config.go:87-93; portfolio config.go:74-80; .claude/skills/sdd-execute/reference/tdd-gate.md:35,56-59"
        }
      ],
      "new_rejected": [
        {
          "text": "Treating operator silence as acceptance of the O-1 keep-enum default.",
          "why": "Silent guess. C-11 and CLAUDE.md behaviour 1 require a recorded operator answer."
        },
        {
          "text": "Deferring the choice between per-line nolint and a hoisted local to /sdd-spec.",
          "why": "The directive count (five service reads plus the handler write) is already known, so leaving it open hands design's decision to the implementer (F-09)."
        }
      ],
      "new_objections": [],
      "closed_objections": [
        {
          "id": "O-2",
          "how": "Settled with one hoisted local under a scoped nolint at trading.go:1174, plus the handler :90 directive. The explicit userID parameter is the recorded fallback, deferred to the field-removal follow-up."
        },
        {
          "id": "O-3",
          "how": "Waived with an accurate record: compile-failure RED captured after updating the test call sites first, with the compile-time signature removal as the guard. A P-06 deviation is logged if the tdd-gate rejects a compile RED."
        }
      ],
      "reopen_petitions": [],
      "reopened": []
    }
  },
  "floor_breaches": []
}
```

## Session 2026-11-13 — sdd-batch design gate (round 3)

- `/sdd-design fix-retired-surface-proto-cleanup` (full) is halted at its approval gate after round 3 (gate policy: halt). design.md has not been written and status.md is unchanged (`spec-ready`). The register is in `debate.md` (D-1..D-14, R-1..R-9, O-1..O-3).

### Open Threads

- **Approach**:
  - D-1..D-10 stand unchanged: the proto deprecations/additions, the BatchGetBars enum-first read with both fields sent by all three producers, trading_mode option (a), no migration 048 plus a launch-gate query, the UNSPECIFIED watcher test, nolint only where golangci-lint flags, agent parity excluding deprecated fields, config-governance.md-only docs, the hoisted `userID` carrier at trading.go:1174, and the compile-only Go RED.
  - Round 3 adds gate and scope mechanics only. No new code mechanism is added.
    - D-11: a recorded operator answer to O-1 is a precondition for `spec-ready → design-approved`. design.md records exactly one answer, /sdd-spec writes one unconditional step 1, and there is no (A)/(B) branching at /sdd-execute.
    - D-12: if the answer is (B), drop indicators field 7, reword acceptance.feature:28 keeping the @AC-3 ID, amend product-spec.md :45/:89/:114, and record the answer here. This is a 322-local AC, so there is no C-16 sign-off.
    - D-13: indicators.proto:60 says "deprecated; ignored by the server" and must not copy the marketdata "once all callers migrate" wording. Under (A), field 7 says "accepted but ignored by the server; carried for contract parity with BatchGetBarsRequest".
    - D-14: xstockstrat-ui is added to Affected Services and the feature.md reviewers, because D-1 edits useOhlcBars.ts:25. Any mock-backend.ts edit follows C-12.
  - Assumptions pruned after verification: there is no TS deprecation lint rule in xstockstrat-ui, and no service pyproject.toml sets filterwarnings.
- **Strongest open objection**: O-1 (non-blocking). `ComputeIndicatorRequest.timeframe_enum` has no reader or producer (C-18). The question for the design-approval prompt is:
  - (A) keep field 7 (recommended; matches acceptance.feature:28 and product-spec :89 / Q5 :114), or
  - (B) amend to deprecation-only.
  - It closes only on a recorded operator answer. Silence and orchestrator authority do not count (R-5). Under D-11, an approval without an answer leaves status at `spec-ready`.
- **Floor status**: no breaches.
- **Uncovered @AC changes**: `@AC-1`, `@AC-2` and `@AC-3 (322)` are EXTEND, not covered by an operator decision. The `@AC-8 @feature-191` CHANGE is covered by the 2026-11-10 C-16 sign-off. PRESERVE: `@AC-2..5 @feature-305`, `@AC-5/@AC-9 @feature-196`, and the UI sparkline-ohlc-replacement OHLC strip.
- **Open risks**:
  - The gate may approve without answering O-1, which stalls 322 at `spec-ready`. This is intended, but it is a schedule risk.
  - The tdd-gate may reject a compile-only RED (P-06 deviation, D-10).
  - The hoisted local touches the ownership gate at trading.go:1196, so trading_ownership_test.go must stay green.
  - The UI scope addition brings in UI-owner review routing and C-12 fixture homes.
  - Carried forward:
    - buf breaking is unverified for message-level deprecation on common.v1.Decimal/Error.
    - Field 7 may collide with features 310 and 312.
    - The TS name `timeframeEnum` is unverified.
    - Migration 046 may have left keep-and-report rows (D-4 launch-gate query).
    - The agent projection silently drops deprecated fields.

```sdd-batch-design-state
{
  "round": 3,
  "synth": {
    "approach": "Round 3 keeps D-1 to D-10 unchanged. It adopts the adversary's four refinements as gate and scope mechanics. No new code mechanism is added.\n\n1. STEPS 1–8 (unchanged; D-1 to D-10)\n- Proto PR-unit:\n  - analysis.proto:626, field 17 `[deprecated = true]`.\n  - indicators.proto:60, string deprecated (field 7 depends on O-1, see 2).\n  - marketdata.proto:333, string deprecated plus `timeframe_enum = 7`.\n  - trading.proto:336, user_id deprecated using the :144 wording.\n  - common.proto:21,28, message-level `option deprecated` plus a comment, with comment-only deprecation as the fallback if buf rejects it.\n  - Then buf lint, buf breaking and buf-gen.\n- BatchGetBars: the server reads the enum first, and all three producers (analysis servicer.py:5675, portfolio offline_valuation.go:170-176, UI useOhlcBars.ts:23-25) send both fields (D-1).\n- trading_mode: option (a) (D-3).\n- Config: no migration 048, plus a launch-gate query (D-4).\n- Tests and directives: Python watcher test asserts UNSPECIFIED (D-5); nolint only where golangci-lint flags (D-6); the agent parity guard excludes deprecated fields (D-7).\n- Docs: config-governance.md only (D-8).\n- Trading carrier: hoisted `userID` local at trading.go:1174, plus the handler :90 directive (D-9).\n- Go P-06: compile-only RED (D-10).\n\n2. O-1 GATE: one answer, recorded before approval (replaces round-3's dual-branch \"execution guard\")\n- A recorded operator answer to O-1 is a precondition for `spec-ready → design-approved`. The answer can be an explicit response to the question in the design-approval prompt, or a context.md session entry.\n- If the gate does not answer, status stays `spec-ready` and O-1 stays open.\n- design.md records exactly one answer. /sdd-spec writes one unconditional step 1 and refuses to draft it while O-1 is open.\n- There is no (A)/(B) branching in implementation-spec.md, and no verifier that reads context.md at /sdd-execute.\n- The question, verbatim in the approval prompt:\n  - (A) keep ComputeIndicatorRequest field 7 `timeframe_enum`. Recommended; matches acceptance.feature:28 as written and product-spec :89 / Q5 :114.\n  - (B) amend to deprecation-only: deprecate the string and add no enum field.\n\n3. DEPRECATION WORDING (applies under both answers)\n- indicators.proto:60 (field 6) gets a comment of the form \"deprecated; ignored by the server\" (indicators servicer.py:214-241 reads neither field).\n- Do NOT copy the marketdata.proto:89-92 \"use timeframe_enum … once all callers migrate\" text into indicators. D-2 switches no caller, so that promise would be false (fails.md:1334: deprecation comments are the only signal a caller gets).\n- Under (A), field 7 is commented \"accepted but ignored by the server; carried for contract parity with BatchGetBarsRequest\".\n- marketdata.proto:333 keeps the :89-92 migrate wording, because its producers really do switch (D-1).\n\n4. EDIT SET IF (B) IS CHOSEN\n- Drop `timeframe_enum = 7` from the indicators hunk, and drop the field-7 collision check against 310 for indicators.\n- Reword acceptance.feature:28 to \"BatchGetBarsRequest accepts the Timeframe enum with the string deprecated, and ComputeIndicatorRequest.timeframe is deprecated as ignored by the server\". The @AC-3 ID stays unchanged, since IDs are append-only under C-15.\n- Amend product-spec.md:\n  - :45 (Expected: \"migrate the two string timeframes\").\n  - :89 (Fix Scope row): split ComputeIndicatorRequest out as deprecation-only.\n  - :114 (Q5).\n- Append a context.md session entry recording the operator answer and the amendment.\n- This is a 322-local AC (not yet promoted), so C-16 durable sign-off is not triggered.\n- Under (A), none of these edits apply.\n\n5. UI SCOPE RECORD\n- D-1 already touches services/xstockstrat-ui/src/hooks/useOhlcBars.ts:25 (`timeframe: '1d'`), but product-spec.md:74-80 Affected Services, the context.md triage list and feature.md all omit xstockstrat-ui.\n- Add xstockstrat-ui to Affected Services and to the feature.md reviewers, and record the change in context.md, so reviewer routing reaches the UI owner.\n- Any e2e/mock-backend.ts:153-154,188-189 edit follows C-12 fixture-home rules.\n- D-1 itself is not contested.\n\n6. ASSUMPTIONS PRUNED (now verified)\n- No TS deprecation lint rule exists in services/xstockstrat-ui (grep for no-deprecated / deprecation/ is empty), so the UI producer setting a deprecated field causes no lint fallout.\n- No service pyproject.toml sets filterwarnings, so Python setting a deprecated field cannot fail test runs.\n- Both drop from Assumptions.",
    "open_objections": [
      {
        "text": "O-1: ComputeIndicatorRequest.timeframe_enum has no reader or producer (C-18). It stays open until the operator records an answer, (A) keep field 7 or (B) amend to deprecation-only, in the design-approval prompt or in context.md. Under D-11 that recorded answer is now a precondition for spec-ready → design-approved, so O-1 cannot leak into /sdd-spec. It must not be closed on silence or on the orchestrator's own authority (R-5).",
        "blocking": false
      }
    ],
    "floor_breaches": [],
    "business_rule_changes": [
      {
        "ac_id": "@AC-8 @feature-191",
        "kind": "CHANGE",
        "covered_by_operator_decision": true
      },
      {
        "ac_id": "@AC-1 (322)",
        "kind": "EXTEND",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "@AC-2 (322)",
        "kind": "EXTEND",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "@AC-3 (322)",
        "kind": "EXTEND",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "@AC-3..5 @feature-305",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "@AC-2 @feature-305",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "@AC-5 @feature-196",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "@AC-9 @feature-196",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "UI sparkline-ohlc-replacement.feature (opportunities OHLC strip)",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      }
    ],
    "rejected_alternatives": [
      "A dual-branch step 1 in implementation-spec.md, with a verifier that reads the O-1 answer from context.md at /sdd-execute. Lost because it pushes a design choice into execution and forces step edits after spec (F-09). It is a near-variant of locked R-6.",
      "(B′): option (B) plus deleting the six analysis writes of the ignored ComputeIndicatorRequest.timeframe (servicer.py:1623,1633, screener.py:323,389, evaluator.py:517, pnl_pattern_consumer.py:129). Lost as the design recommendation because no AC requires it (CLAUDE.md #3) and it cuts against D-2's 'no caller switch'. The operator may still ask for it explicitly at the gate.",
      "Reusing the marketdata.proto:89-92 'use timeframe_enum … once all callers migrate' wording on indicators.proto:60. Lost because no indicators caller switches (D-2) and the server reads neither field, so the comment would be a false promise (fails.md:1334).",
      "Defaulting O-1 to (A) at design approval on the strength of product-spec Q5 (:114). Lost because Q5 was struck through at triage, not by an operator decision (compare the explicit operator entry in context.md). This is already covered by R-5."
    ],
    "open_risks": [
      "The design gate may approve without answering O-1. D-11 then holds status at spec-ready, which stalls 322 in the batch until the operator answers. That is intended, but it is a schedule risk.",
      "The tdd-gate may reject a compile failure as RED. In that case the Go steps carry a recorded P-06 deviation (D-10).",
      "The hoisted-local refactor touches the ownership gate at trading.go:1196. trading_ownership_test.go must stay green, and the rewritten :1193-1194 comment must keep the invariant that the header overwrites the body.",
      "Adding xstockstrat-ui to scope pulls the UI owner into review routing. A mock-backend.ts edit must respect C-12 fixture homes.",
      "Carried forward:\n- buf breaking has not been run with message-level deprecation on common.v1.Decimal/Error.\n- Field 7 may collide with in-flight features 310 (indicators.proto) and 312 (trading.proto).\n- The generated TS field name timeframeEnum is unverified.\n- Migration 046 may have left keep-and-report rows; the launch-gate query (D-4) covers this.\n- The agent projection silently drops deprecated fields (D-7 docstring)."
    ],
    "constitution_rules_touched": [
      "C-11",
      "C-12",
      "C-14",
      "C-15",
      "C-16",
      "C-18",
      "P-02",
      "P-03",
      "P-04",
      "P-06",
      "F-04",
      "F-09",
      "PLAT-4",
      "PLAT-5"
    ],
    "rationale": "The adversary judged round 3 SOUND with no Floor breach and raised four non-blocking refinements. I checked each one against the tree.\n\n1. The dual-branch \"execution guard\" is a real F-09/R-6 risk: step 1 would hold two conditional variants decided at execute time. Making a recorded O-1 answer a precondition for design-approved removes that risk structurally. It also closes the proposal's own \"strongest risk\" (approval without an answer) without relying on prompt wording. This honors R-5: no default is applied.\n\n2. The (B) edit list was incomplete. product-spec.md promises the enum in three places: :45 (Expected), :89 (Fix Scope row) and :114 (Q5). The adversary's \":40\" citation points to the Observed text; the actual row is :89. Under (B), all three are amended along with acceptance.feature:28, keeping the @AC-3 ID (C-15).\n\n3. Wording: indicators servicer.py:214-241 reads neither field and D-2 switches no caller. A \"once all callers migrate\" comment copied from marketdata.proto:89-92 would therefore be false. fails.md:1334 records that these comments are the only signal a caller gets.\n\n4. UI scope: useOhlcBars.ts:25 sends `timeframe: '1d'` and is a D-1 producer, but product-spec.md:74-80 Affected Services omits xstockstrat-ui. Reviewer routing (C-14) would miss the UI owner.\n\nVerified this round:\n- No `no-deprecated` / `deprecation/` rule exists in services/xstockstrat-ui.\n- No services/*/pyproject.toml sets filterwarnings.\nBoth assumptions are dropped.\n\nO-1 remains open: the 322 directory still has no recorded operator answer. The only operator entry in context.md covers the C-16 @AC-8 @feature-191 sign-off. No settled D-n is contradicted, no locked R-n is reintroduced, no closed O-n is re-raised, and neither side filed a REOPEN.",
    "register_delta": {
      "new_decisions": [
        {
          "text": "A recorded operator answer to O-1, (A) keep ComputeIndicatorRequest field 7 or (B) deprecation-only, is a precondition for spec-ready → design-approved. Without one, status stays spec-ready. design.md records exactly one answer. /sdd-spec writes a single unconditional step 1 and refuses to draft it while O-1 is open. There is no (A)/(B) branching or context.md-reading verifier at /sdd-execute.",
          "evidence": "Adversary r3 objection 1 (F-09/R-6 variant). grep of docs/roadmap/features/322-fix-retired-surface-proto-cleanup/ finds no O-1 answer; context.md has only the C-16 @AC-8 @feature-191 operator entry."
        },
        {
          "text": "If O-1 is answered (B), the edit set is: drop indicators field 7 and its 310 collision check; reword acceptance.feature:28 keeping the @AC-3 ID; amend product-spec.md :45 (Expected), :89 (Fix Scope row, split ComputeIndicatorRequest out as deprecation-only) and :114 (Q5); append a context.md session entry recording the answer. This is a 322-local AC, so there is no C-16 durable sign-off.",
          "evidence": "product-spec.md:45,89,114; acceptance.feature:24-28 (grep, round 3)"
        },
        {
          "text": "Deprecation wording. indicators.proto:60 (field 6) says 'deprecated; ignored by the server' and must not copy the marketdata.proto:89-92 'once all callers migrate' text. Under (A), field 7 says 'accepted but ignored by the server; carried for contract parity with BatchGetBarsRequest'. marketdata.proto:333 keeps the migrate wording because its producers switch (D-1).",
          "evidence": "indicators app/handlers/servicer.py:214-241; marketdata.proto:89-92; docs/roadmap/ledger/fails.md:1334"
        },
        {
          "text": "xstockstrat-ui is added to product-spec.md Affected Services and to the feature.md reviewers, with a context.md entry recording the scope amendment, because D-1 edits the UI producer. Any e2e/mock-backend.ts edit follows C-12 fixture rules.",
          "evidence": "services/xstockstrat-ui/src/hooks/useOhlcBars.ts:25 (timeframe: '1d'); product-spec.md:74-80 omits UI"
        }
      ],
      "new_rejected": [
        {
          "text": "A dual-branch (A)/(B) step 1 in implementation-spec.md, with an /sdd-execute verifier that reads the O-1 answer from context.md.",
          "why": "It defers a design choice into execution and forces step edits after spec (F-09). It is a near-variant of R-6."
        },
        {
          "text": "(B′): option (B) plus deleting the six analysis writes of the ignored ComputeIndicatorRequest.timeframe, as the design recommendation.",
          "why": "No AC requires it (CLAUDE.md #3) and it cuts against D-2's 'no caller switch'. It stays available only if the operator explicitly asks for it at the gate."
        },
        {
          "text": "Copying the marketdata 'use timeframe_enum … once all callers migrate' deprecation comment onto indicators.proto:60.",
          "why": "It would be false: no indicators caller switches and the server reads neither field (fails.md:1334)."
        }
      ],
      "new_objections": [],
      "closed_objections": [],
      "reopen_petitions": [],
      "reopened": []
    }
  },
  "floor_breaches": []
}
```

## Session 2026-11-13 — sdd-design

- Phase 0 Recon: wrote recon.md (services: packages/proto, analysis, indicators, ingest, trading, portfolio, marketdata, config, identity, ledger, notify, agent, plus the UI producer `useOhlcBars.ts`). Key reuse patterns: the `marketdata.proto:89-92` timeframe-enum sibling, and the `trading.proto:144` deprecated body `user_id`.
- Phase 1 Grilling: 3 rounds (full). The operator approved at the gate. The Floor is clear, and there are no REOPEN petitions (none pending). debate.md State is `approved`.
  - Chosen approach: a non-breaking proto deprecation PR-unit. BatchGetBars reads the enum first, and all three producers send both fields. trading_mode watcher plumbing is removed in 10 services, keeping trading's `broker.paper` fallback. There is no migration 048 (046 already prunes), and a launch-gate query replaces it. The agent parity guard excludes deprecated fields. A hoisted `userID` carrier sits at trading.go:1174 (D-1..D-14).
  - Rejected: R-1..R-9, including enum-only producers, a duplicate migration 048, and a dual-branch O-1 step.
- Constitution rules touched: C-11, C-12, C-14, C-15, C-16, C-18, P-02, P-03, P-04, P-06, F-04, F-09, PLAT-4, PLAT-5. Floor breaches: none.
- **Status: `spec-ready` (unchanged — held under D-11).** The approval recorded no answer to O-1. Settled D-11 makes a recorded O-1 answer a precondition for `spec-ready → design-approved`, so the flip is deferred until the operator answers. This is not a default (R-5).

### Decisions

- design.md is the approved design: D-1..D-14 settled, R-1..R-9 locked.
- O-1 is the only open item. It is non-blocking for the design, but it gates the status flip (D-11).

### Open Threads

- [ ] **O-1 answer (gate precondition, D-11)**: the operator records (A) keep `ComputeIndicatorRequest.timeframe_enum = 7` (recommended) or (B) deprecation-only, by appending a session entry here. Under (B), apply the D-12 edit set (acceptance.feature:28 with the @AC-3 ID kept; product-spec.md :45/:89/:114). Then flip status.md to `design-approved` and add a feature.md history row. Target: before `/sdd-spec`.
- [ ] **D-14 scope amendment**: add `xstockstrat-ui` to product-spec.md Affected Services and the feature.md reviewers. Target: before `/sdd-spec`.
- [ ] tdd-gate may reject a compile-only Go RED, in which case record a P-06 deviation (D-10). Target: the Go watcher steps.
- [ ] Hoisted `userID` touches the ownership gate at trading.go:1196. `trading_ownership_test.go` must stay green. Target: the trading carrier step.
- [ ] UI-owner review routing and C-12 fixture homes for any `mock-backend.ts` edit. Target: the BatchGetBars producer step.
- [ ] `buf breaking` is unverified for message-level deprecation on `common.v1.Decimal`/`Error`. The fallback is comment-only. Target: proto step 1.
- [ ] Field 7 may collide with features 310 (indicators.proto) and 312 (trading.proto). Re-check merge order. Target: proto step 1.
- [ ] The generated TS name `timeframeEnum` is unverified. Target: the UI producer step.
- [x] Migration 046 may have left keep-and-report rows. Run the D-4 launch-gate query on dev and prod. Target: launch. Done 2026-12-01, see the last session.
- [ ] The agent projection silently drops deprecated fields. State this in the D-7 docstring. Target: the agent step.

## Session 2026-11-13 — sdd-review impl-spec (advisory)

- Result: 4 failures, 4 warnings, overlap FAIL (advisory — lifecycle unchanged, status stays `spec-ready`).
- No `implementation-spec.md` exists on `feature/fix-retired-surface-proto-cleanup`, so there was nothing to amend. None was drafted here: D-11 forbids writing step 1 while O-1 is open, and filling it in would be a guess (R-5, behaviour 1).
- Re-verified this session:
  - `origin/main-dev` already holds config `048_webhook_fanout_callback_keys` (feature 334), so the product-spec hint that 048 is next-free (product-spec.md:93-96) is stale. Design D-4/R-3 adds **no** config migration (046 already prunes both keys), so 322 claims no NNN. The overlap migration collisions only apply if a re-spec reintroduces a migration, and R-3 locks that out.
  - `ComputeIndicatorRequest` on `origin/main-dev` uses fields 1-6 (`timeframe = 6`), so field 7 is free. Feature 310's product-spec touches indicators.proto:95 only, not this message.
  - product-spec.md still omits `xstockstrat-ui` (D-14 not yet applied).

### Addressed

- None. The only Mode-B write is this note. Every finding needs either an operator answer or a missing spec.

### Open Threads (carried into /sdd-spec and /sdd-execute)

- [ ] **FAIL — no implementation spec.** Re-run `/sdd-spec fix-retired-surface-proto-cleanup` once the items below clear, then re-run `/sdd-review fix-retired-surface-proto-cleanup impl-spec`. (C-11)
- [ ] **FAIL — O-1 unanswered (D-11 gate).** The operator records (A) keep `ComputeIndicatorRequest.timeframe_enum = 7` or (B) deprecation-only. Then `status.md` → `design-approved` plus a feature.md Status History row. Under (B), apply the D-12 edit set (acceptance.feature:28 keeping @AC-3; product-spec.md :45/:89/:114). (C-11, R-5)
- [ ] **FAIL — D-14 not applied.** Add `xstockstrat-ui` to the product-spec.md Affected Services and the feature.md reviewers (`useOhlcBars.ts` is a BatchGetBars producer). (C-14)
- [ ] **WARN — migration NNN.** The spec must state that there is no config migration (D-4/R-3) and drop the stale 048 hint. If any migration is later reintroduced, take the next free NNN above the trunk tip at spec time (048 is taken on main-dev; 321 and 330 also add config migrations).
- [ ] **WARN — scope breadth.** Split steps by PR-unit (proto first), keep every change non-breaking, and gate on `buf breaking`.
- [ ] **WARN — AC-3 wording.** Under (B), reword acceptance.feature:28 and keep the @AC-3 ID (D-12).
- [ ] **WARN — durable @AC-8 @feature-191.** The spec must include the step that edits `services/xstockstrat-analysis/acceptance/opportunities-latency-fix.feature:19-24` to drop the BatchGetBars clause (C-16 sign-off already recorded).
- Overlap findings: config 048 is taken on main-dev, and 330 and 321 hold unpinned config seeds. 322 needs no NNN under D-4, so it has no collision unless a migration is reintroduced. Field 7 is free; indicators.proto is shared with 310 but at a different message. marketdata.proto and trading.proto have no peers. 337 has a text-level dependency on the `trading_mode` removal.

## Session 2026-11-20 (operator decisions at the design gate)

- **O-1, option (A)**: keep `ComputeIndicatorRequest.timeframe_enum = 7`. No acceptance or product-spec amendment is needed for it. This record satisfies D-11, so status may advance `spec-ready` → `design-approved`. The D-12 (B) edit set does not apply.
- **D-14**: add `xstockstrat-ui` to product-spec.md Affected Services and to the feature.md reviewers (`useOhlcBars.ts` is a BatchGetBars producer).
- **No config migration** in this feature (D-4/R-3). The stale "048 next-free" hint is dropped.

## Session 2026-11-20 — sdd-design

- Phase 0 Recon: recon.md unchanged from 2026-11-13 (services: packages/proto, analysis, indicators, ingest, trading, portfolio, marketdata, config, identity, ledger, notify, agent, ui; key reuse patterns: the `marketdata.proto:89-92` timeframe-enum sibling and the `trading.proto:144` deprecated body `user_id`).
- Phase 1 Grilling: 3 rounds (full), approved by the operator at the gate. No new register rows this session. No REOPEN petition was ever filed, so none was pending. O-1 is closed in debate.md on the operator's answer above.
  - Chosen approach: a non-breaking proto deprecation PR-unit, with `timeframe_enum = 7` added to both BatchGetBarsRequest and ComputeIndicatorRequest. BatchGetBars reads the enum first and all three producers (analysis, portfolio, UI) send both fields. trading_mode watcher plumbing is removed in 10 services, keeping trading's `broker.paper` fallback. No config migration; a launch-gate query instead. The agent parity guard excludes deprecated fields. One hoisted `userID` carrier at trading.go:1174.
  - Rejected: R-1..R-9 (enum-only producers, string-only producers, a duplicate migration, HasField, silence-as-answer, deferring the nolint shape, a dual-branch O-1 step, (B′), the false "once all callers migrate" comment).
- Constitution rules touched: C-11, C-12, C-14, C-15, C-16, C-18, P-02, P-03, P-04, P-06, F-04, F-09, PLAT-4, PLAT-5. Floor breaches: none.
- Artifacts edited: debate.md (O-1 status), design.md (O-1 answer, D-14, no-migration wording), product-spec.md (Affected Services gains `xstockstrat-ui`; Database migrations now "no"; the line numbers cited by D-12/design, :45/:89/:114, are unchanged), status.md, feature.md (history row, Reviewers, Next Action).
- Status: spec-ready → design-approved.

### Decisions

- design.md is the approved design: D-1..D-14 settled, R-1..R-9 locked, O-1..O-3 closed.
- `/sdd-spec` writes one unconditional proto step 1 that includes indicators field 7 (R-7).
- The spec states that there is no config migration and claims no NNN.

### Resolved threads (from the 2026-11-13 entries)

- O-1 answer (D-11 gate): resolved, option (A).
- D-14 scope amendment: applied to product-spec.md and feature.md.
- Migration NNN warning: resolved, no migration and no 048 hint.
- AC-3 wording warning: moot under (A); `acceptance.feature:28` stays as written.

### Open Threads

- [ ] `ComputeIndicatorRequest.timeframe_enum = 7` ships with no reader or producer (C-18). The D-13 "accepted but ignored by the server" comment must land. Target: proto step 1.
- [ ] The tdd-gate may reject a compile-only Go RED, in which case record a P-06 deviation (D-10). Target: the Go watcher steps.
- [ ] The hoisted `userID` touches the ownership gate at trading.go:1196. `trading_ownership_test.go` must stay green, and the rewritten :1193-1194 comment keeps the header-overwrites-body invariant. Target: the trading carrier step.
- [ ] UI-owner review routing, and C-12 fixture homes for any `e2e/mock-backend.ts` edit. Target: the BatchGetBars producer step.
- [ ] `buf breaking` is unverified for message-level deprecation on `common.v1.Decimal`/`Error`. The fallback is comment-only. Target: proto step 1.
- [ ] Field 7 may collide with in-flight features 310 (indicators.proto) and 312 (trading.proto). Re-check merge order. Target: proto step 1.
- [ ] The generated TS name `timeframeEnum` is unverified. Target: the UI producer step (after buf-gen).
- [x] Migration 046 may have left keep-and-report rows. Run the D-4 launch-gate query on dev and prod. Target: launch. Done 2026-12-01, see the last session.
- [ ] The agent projection silently drops deprecated fields. State this in the D-7 docstring. Target: the agent step.
- [ ] No implementation spec exists yet. Run `/sdd-spec fix-retired-surface-proto-cleanup`, then `/sdd-review fix-retired-surface-proto-cleanup impl-spec`. The spec must split steps by PR-unit (proto first) and include the durable `@AC-8 @feature-191` edit at `opportunities-latency-fix.feature:19-24`.

## Session 2026-11-20 — sdd-spec

- Generated implementation-spec.md with 34 steps. Status → implementation-ready.
- Tree: `feature/fix-retired-surface-proto-cleanup` @ `42300c5a`, which is 168 commits behind `origin/main-dev`. Every cite was re-grepped at that tip. `main-dev` has since changed several cited files (for example trading `internal/service/trading.go`), so line numbers are hints and symbol names are the anchor; `/sdd-execute` re-greps after it syncs the branch.
- Operator decisions applied (recorded above, 2026-11-20): O-1 option (A), so Step 1 is one unconditional proto step that includes `ComputeIndicatorRequest.timeframe_enum = 7`; D-14, so `xstockstrat-ui` has Steps 10–11 and is in the reviewer snapshot; no config migration, so the spec has no `migration` or `config` step and claims no NNN.
- Key codebase findings:
  - Field 7 is free on `ComputeIndicatorRequest` and `BatchGetBarsRequest` at the feature tip and on `origin/main-dev`. Step 1 re-checks it against `origin/feature/fix-sandbox-result-contract` (310).
  - `packages/proto` has no test harness and the repo has no descriptor-deprecation test. Step 3 creates `services/xstockstrat-indicators/tests/test_proto_deprecations.py` and lands in one unit with Steps 1–2, which gives `@AC-3` a real red→green.
  - Staticcheck flags deprecated fields in composite literals too (precedent `marketdata_service_test.go:3324`), so the Go test files need directives as well as the readers (D-6).
  - The portfolio producer test already asserts the request shape (`offline_valuation_test.go:358`), and the analysis test already captures the request (`test_analysis_servicer.py:5697`); both get one extra assertion.
  - The UI field name `timeframeEnum` has a generated precedent on `Bar` (`e2e/mock-backend.ts:154`). `e2e/mock-backend.ts` is not edited; a vitest payload test on the `useFormulas.test.ts` pattern covers the producer.

### Decisions

- Atomic units (`**Lands with**`): Steps 1+2+3; 14+15; 17+18; 19+20; 21+22; 23+24; 25+26; 27+28. Each is on one surface and at most 3 steps.
- Portfolio and marketdata lose `Config.TradingMode` and its `TRADING_MODE` env read in Steps 25 and 27, because removing the watcher parameter (and marketdata's `Paper`) leaves nothing reading them. Trading keeps `Config.TradingMode` (D-3).
- The Node watchers build the request with `WatchConfigRequest.fromPartial({...})`. ts-proto is generated with `useOptionals=messages`, so the enum field is required in a bare literal and cannot simply be deleted. This was inferred from `buf.gen.yaml` and the existing literal (which spells out `version: ''` and `userId: ''`), not from a `tsc` run; Steps 29 and 31 verify it with `pnpm run build`.
- The findings logs (`context-constitution-findings.md`) are not edited; `/context-constitution` refreshes them. The agent's body `user_id` write on `SnapshotOfflinePositionsRequest` is left as is (design § 5 scopes the carrier work to trading).

### Open Threads

- [ ] **Design premise corrected — Go RED (D-10).** No `config_test.go` calls `NewWatcher` in trading, portfolio or marketdata; the only test tie is `TestResolveTradingMode`. So "update the test call sites first" yields a compile RED only for marketdata's `NewLiveClient` caller (`client_test.go:759`, Step 28). For the watcher packages the spec captures the compile RED after the resolver is deleted and before the test is (Steps 24, 26). If the tdd-gate rejects that, record a P-06 deviation. Target: Steps 24, 26, 28.
- [ ] **Design premise corrected — Node RED.** design.md lists Node as RED-first, but the Node watchers already send `TRADING_MODE_UNSPECIFIED` and the request is byte-identical after the change. Steps 30 and 32 are characterization tests recorded under the tdd-gate "no behavior change" escape. Target: Steps 30, 32.
- [ ] **Trading `NewWatcher` is variadic.** A caller left as `NewWatcher(endpoint, env, cfg.TradingMode, "trading")` still compiles and would subscribe to a namespace named `paper`. Step 23's grep is the only guard. Target: Step 23.
- [ ] **Lint-red window.** After the Steps 1–3 commit, golangci-lint is red for marketdata, portfolio and trading until Steps 5, 7 and 13 land. Run Steps 4–13 straight after the unit. Target: Steps 4–13.
- [ ] `ComputeIndicatorRequest.timeframe_enum = 7` ships with no reader or producer (C-18); the D-13 comment must land verbatim in intent. Target: Step 1.
- [ ] `buf breaking` is unverified for message-level `option deprecated` on `common.v1.Decimal`/`Error`. The fallback is comment-only, which also drops two assertions from Step 3. Target: Step 1.
- [ ] The hoisted `userID` touches the ownership gate; `trading_ownership_test.go` must stay green. Target: Steps 12–13.
- [ ] CI's `buf breaking` still excludes `trading/v1/trading.proto` (`.github/workflows/ci.yml:210-211`), so only the local Step 1 run checks the `user_id` deprecation. Target: Step 1.
- [x] D-4 launch-gate query on dev and prod for the two pruned keys. Target: launch. Done 2026-12-01, see the last session.
- [ ] Next: `/sdd-review fix-retired-surface-proto-cleanup impl-spec`, then `/sdd-execute fix-retired-surface-proto-cleanup`.

## Session 2026-11-20 — sdd-review impl-spec (advisory)

- Result: 0 failures, 9 warnings, 0 Floor breaches (PASS WITH WARNINGS; advisory — did not block). Overlap: WARN, file-level only. Lifecycle unchanged (`implementation-ready`).
- Run by the batch workflow, which directs this review to edit `implementation-spec.md` for clearly-correct warnings. Commit `1bfa5c21`.

### Addressed (implementation-spec.md edited)

- [x] Step 23 variadic trap (trading `NewWatcher`): Verification now has exit-code guards (no caller passes a trading mode; both `main.go` calls match the new shape; a service-wide caller listing), plus an explicit read of both `main.go` lines. Step 24 re-runs the guard. Re-verified: exactly two callers, `cmd/server/main.go:70,75`, also unchanged on `origin/main-dev`. No Go test was added — `cmd/server` has no test harness and the review did not find one to extend.
- [x] Steps 24, 26, 28 compile-only RED (P-06): each TDD line now says where a deviation is recorded (`## Deviation Log` and `context.md`) and states plainly that Steps 24 and 26 capture the RED after the implementation edit; only Step 28 is test-first.
- [x] Steps 29, 31 ts-proto assumption: marked as an unproven assumption (`buf.gen.yaml:30`, `useOptionals=messages`). Step 29 has a stop-and-record path if `fromPartial` does not compile. Step 31 now requires Step 29 green, and edits and builds one file before copying it to the other two.
- [x] Stale base: a pre-flight bullet in `## Step Dependencies` requires the sync and the re-grep before Step 1. Spot check: `environmentIsPaper` moved to `trading.go:2830` on `origin/main-dev`; `SnapshotOfflinePositions` is still at `:1174`.
- [x] Overlap findings: recorded in `## Step Dependencies` as rebase-only file overlaps with 321, 330, 347 and 323.
- [x] Lint-red window, in part: the spec now names `sequential` mode as preferred (one integration PR, so the window never reaches PR CI) and records why the pairs are not units.

### Still open (carried into execution)

- Step 4–13: lint-red window (F-05 advisory) — [ ] unaddressed. After the Steps 1–3 unit, `golangci-lint` (SA1019) is red for marketdata, portfolio and trading until Steps 5, 7 and 13. Pairs 4+5, 6+7 and 12+13 were not folded into units: no step-constraints §C trigger applies, and pairing would not clear the other two services. Operator call at the `/sdd-execute` checkpoint: run `sequential`, or accept red Go lint jobs on the per-step PRs.
- Step 6: adds a `nolint` directive and runs no lint itself; lint is in paired Step 7 — [ ] unaddressed (compliant under the paired-test rule; same window as above).
- Steps 24, 26, 28: the tdd-gate may reject a compile-only RED (P-06) — [ ] unaddressed until execute records the outcome in the Deviation Log.
- Steps 29, 31: the `fromPartial` shape is still uncompiled — [ ] unaddressed until Step 29's `pnpm run build` passes.
- Step 3: the descriptor test lives in `xstockstrat-indicators` but also asserts trading, analysis and common descriptors (weak ownership fit) — [ ] unaddressed. Kept: `packages/proto` has no test harness, and the unit stays on the backend surface within the 4-step cap.
- Step 1: `ComputeIndicatorRequest.timeframe_enum = 7` has no reader or producer (C-18) — [ ] unaddressed by design. Operator decision O-1 option (A); anchored by Step 3.
- Step 10: no new Playwright step; existing `opportunities.spec.ts` coverage applies and Step 11 adds a vitest test — [ ] unaddressed (accepted by the review).
- product-spec.md still carries the stale "next free 048" migration hint (`:93-96`). Not edited here (this review edits only the implementation spec); 322 claims no `NNN`, so it has no effect on execution.

### Overlap findings

- No FAIL-level collision (no migration `NNN`, proto field number or config key).
- File-level, rebase-only: `321-fix-trading-config-plumbing` (`trading.go`, trading `CLAUDE.md`, `config-governance.md` registered-keys log, `trading.proto`); `330-fix-live-enrich-ttl-seed` (analysis `servicer.py`); `347-alpaca-adaptive-rate-limit` and `323-fix-orphaned-code` (marketdata `cmd/server/main.go`, `internal/alpaca/client.go`).

### Open Threads

- [ ] Lint-red window after Steps 1–3: choose `sequential` mode or accept red Go lint on per-step PRs. Target: `/sdd-execute` mode-entry checkpoint.
- [ ] Compile-only Go RED may need a P-06 deviation record. Target: Steps 24, 26, 28.
- [ ] `WatchConfigRequest.fromPartial` shape is unproven until Step 29 builds. Target: Steps 29, 31.
- [ ] Rebase onto `origin/main-dev` (168 commits behind) and re-grep symbols before Step 1; expect doc merges with 321 in `config-governance.md`. Target: pre-flight.
- [ ] Next: `/sdd-execute fix-retired-surface-proto-cleanup` (preferably `sequential`).

## Session 2026-11-30 — sdd-execute sequential (sdd-batch-execute)

**Up-front confirmation (operator-approved plan record).** Mode `sequential`, directive "Proto/codegen
steps: run ./scripts/buf-gen.sh where required (CLAUDE.md); stop at the proto approval gate.", pending
steps 1–34. Record (the 23-entry `mismatches` list is carried verbatim as the `Approved-record:` line
of the respec commit `e0bde2bad`):

```json
{"mainDev":"3a6695f0cf5083fed9b1ab936d8d5ede9c773179","dev":"97ff0df153c1e5133f33e84457bb21a7d5e1f2ae","specHash":"df3cf87e49e240ed59832b57f920040d4da65431","directive":"Proto/codegen steps: run ./scripts/buf-gen.sh where required (CLAUDE.md); stop at the proto approval gate.","pending":[1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28,29,30,31,32,33,34],"mismatches":"<23 entries — verbatim in the body of respec commit e0bde2bad>"}
```

**Setup actions.**
- Merged `origin/main-dev` @ `3a6695f0` into `feature/fix-retired-surface-proto-cleanup` (`942cdc337`;
  merge-train resolver: nothing to resolve; ledger-guard clean).
- Tooling detection (installs stay per step): go1.27.0 ✓ · golangci-lint ✗ v2.5.0 (built go1.25.1;
  pinned v2.14.0 install via `GOTOOLCHAIN=go1.27.0 go install` at the first Go lint step) · uv ✓ ·
  Python 3.13 ✓ · pnpm ✓ 9.15.9 · Node v22 (pinned 24; noted) · buf ✗ (documented path: start
  `dockerd` and run `python3 scripts/localenv-setup.py`; host fallback per
  `docs/runbooks/codegen-toolchain-host-setup.md`).
- Re-spec commits (`git log --first-parent origin/main-dev..HEAD`):
  - `e0bde2bad` respec(fix-retired-surface-proto-cleanup): align steps 1,2,4,5,8,9,10,12,17,18,19,20,21,22,23,24,28,29,30,31,32,33,34 with current codebase

**Decisions.**
- **D-3 revised — OPERATOR DECISION (2026-11-30, AskUserQuestion, session_01NpS3HSgoRnq9uq8U2ArdZT,
  binding).** Trading has no live `Config.TradingMode` consumer since feature 321/#1630
  (`environmentIsPaper` now falls back to `ApplicationEnv != "production"`). Steps 23/24 therefore also
  remove trading's `Config.TradingMode` field and its `TRADING_MODE` env read (as Step 25 does for
  portfolio) and delete the dead `cfg.TradingMode` default/override assertions in `config_test.go`.
  Consequence carried into the re-spec: Step 24 also drops the `TradingMode:` fixture field in four
  `internal/service` test files (owner-gate, offline, ibkr-auth, paper-env) that stop compiling once the
  field is gone, and Step 33 deletes trading's `TRADING_MODE` env-block line.
- Steps 29/30 are moot: feature 323 (`eb3839d91`) deleted the config-service `configWatcher.ts` and its
  test. The first compile proof of the `WatchConfigRequest.fromPartial` shape moves to Step 31
  (identity build first).
- Step 28 also fixes the second `NewLiveClient` test caller (`f347Client`, `client_test.go:890`).

**Not re-specced (outside step bodies, stale hints only).** The header "Evidence stamp", the Scope note
"Trading's `Config.TradingMode` stays…" and the `## Step Dependencies` bullets on Step 29 /
`check-watcher-copies.sh` / branches 310 and 312 predate this session; the step bodies above are
authoritative where they differ.

```sdd-batch-setup
{"mainDev":"3a6695f0cf5083fed9b1ab936d8d5ede9c773179","date":"2026-11-30"}
```

## Session 2026-11-30 — sdd-execute sequential, atomic unit Steps 1+2+3

Tooling setup (steps 1–3): go1.27 ✓ · buf ⬇ v1.72.0 (go install) · protoc-gen-go ⬇ v1.36.11 · protoc-gen-go-grpc ⬇ v1.6.2 · protoc-gen-connect-go ⬇ v1.19.2 · grpcio-tools ⬇ 1.80.0 · uv ✓ · ruff ✓ · pnpm ✓ 9.15.9 · Docker codegen ✗ (host-native fallback, Deviation Log)

Field-7 collision re-check: `ComputeIndicatorRequest` (fields 1–6) and `BatchGetBarsRequest` (fields 1–6) on `origin/main-dev` @ `c1d66ca3` and on the working tree — field 7 free in both.

### Step 1 — proto: non-breaking deprecation PR-unit [done]
- Atomic unit 1+2+3. Deprecated `Opportunity.sparkline` (17), `BatchGetBarsRequest.timeframe` (2) + added `timeframe_enum = 7`, `ComputeIndicatorRequest.timeframe` (6) + added `timeframe_enum = 7` (D-13 "accepted but ignored" wording), `SnapshotOfflinePositionsRequest.user_id` (2), and message-level `option deprecated = true;` on `common.v1.Error`/`Decimal` (accepted by `buf lint` and both `buf breaking` runs, so no comment-only fallback). TDD: N/A (proto).
- Files modified: `packages/proto/analysis/v1/analysis.proto`, `packages/proto/marketdata/v1/marketdata.proto`, `packages/proto/indicators/v1/indicators.proto`, `packages/proto/trading/v1/trading.proto`, `packages/proto/common/v1/common.proto`
- Deviations: `buf breaking` against the dev branch used the spec's `#ref=refs/remotes/origin/…` fallback (no local branch) — see Deviation Log.

### Step 2 — proto-gen: regenerate Go, Python and TypeScript stubs [done]
- Atomic unit 1+2+3. `./scripts/buf-gen.sh` changed 37 generated files (the 40-file list minus three byte-identical `dist/*.js`); a second run is a no-op against the staged output; trading/portfolio/marketdata `go build` + `go vet` pass. TDD: N/A (proto-gen). Go `golangci-lint` SA1019 lint-red window opens here until Steps 5, 7 and 13.
- Files modified: 37 files under `packages/proto/gen/{go,python,ts}/` for analysis, common, indicators, marketdata, trading
- Deviations: host-native codegen pinned to CI `proto-freshness` instead of the Docker image — see Deviation Log.

### Step 3 — test: descriptor contract test for the deprecations and enum fields [done]
- Atomic unit 1+2+3. New descriptor-only test (C-13 verdict: inline-compliant, no domain literal). AC-3/AC-2 red: 5 tests failed with `AssertionError: assert False is True` (fields not deprecated) on the pre-unit stubs → green: 5 passed, full indicators suite 648 passed, coverage 87.25%.
- Files modified: `services/xstockstrat-indicators/tests/test_proto_deprecations.py`
- Deviations: pytest run from the service `.venv`; one pre-existing flaky sandbox fork-bomb test failed once and passed on re-run — see Deviation Log.

### Open Threads
- [ ] `test_sandbox_watchdog.py::test_ac8_fork_bomb_…` is timing-flaky on this VM (`sandbox memory watchdog cannot observe child`); unrelated to 322. Target: `/sdd-qa defect` hand-off.
- [ ] `packages/proto/gen/ts/node_modules` is not among the sdd-batch-execute worktree links, so `buf-gen.sh` needed one extra link to the main checkout (removed after the commit). Target: the batch-execute git protocol.

## Session 2026-11-30 — sdd-execute sequential, Step 4

Tooling setup (step 4): go1.27 ✓ (`GOWORK=off`; no lint in this step, so no golangci-lint install)

### Step 4 — service: marketdata `BatchGetBars` resolves `timeframe_enum` first [done]
- `BatchGetBars` now hoists `legacyTf := req.Timeframe` under one scoped `//nolint:staticcheck // SA1019` and resolves `timeframe.Resolve(req.GetTimeframeEnum(), legacyTf)` (the `GetBars` shape); the `"1d"`-only rejection is unchanged. Three `req.GetTimeframeEnum()` hits (`:289`, `:828`, `:1568`).
- TDD (AC-3, test authored ahead from Step 5 and reverted before this commit): red: `TestBatchGetBars_PrefersTimeframeEnum/enum_only` → `invalid_argument: timeframe "" not supported`, `/enum_wins_over_1h` → `timeframe "1h" not supported` → green: `ok github.com/xstockstrat/marketdata/internal/service`; verbose re-run shows both subtests and `TestBatchGetBars_RejectsNonDailyTimeframe` PASS (18 test/subtest runs). Step 5 commits that test.
- Files modified: `services/xstockstrat-marketdata/internal/service/marketdata_service.go`
- Deviations: RED/GREEN via Step 5's test authored ahead and reverted; the Verification's `exit=` is the trailing grep's, so the verdict was read from the `go test` lines — see Deviation Log.

### Open Threads
- [ ] Step 5: commit `TestBatchGetBars_PrefersTimeframeEnum` (cases: enum only; enum + `"1h"`); it no longer goes red after Step 4, so cite the Step 4 RED above. golangci-lint SA1019 for marketdata stays red until Step 5 (test-file literals). Target: Step 5.

## Session 2026-11-30 — sdd-execute sequential, Step 5

Tooling setup (step 5): go1.27 ✓ (`GOWORK=off`) · golangci-lint ⬇ v2.14.0 (`GOTOOLCHAIN=go1.27.0 go install`, built go1.27.0; host `/usr/local/bin` v2.5.0 bypassed via `PATH`)

### Step 5 — test: `BatchGetBars` enum-first tests and SA1019 directives [done]
- Added `TestBatchGetBars_PrefersTimeframeEnum` (`enum_only`, `enum_wins_over_1h`) and turned `TestBatchGetBars_RejectsNonDailyTimeframe` into two cases (`string_1h`, `no_enum_no_string` → `InvalidArgument`). Added scoped `//nolint:staticcheck // SA1019` on all eight `BatchGetBarsRequest` string-`Timeframe` literals (C-13: inline one-offs, no fixture entry).
- TDD (AC-3): behavioural red is Step 4's (`enum_only` → `timeframe "" not supported`, `enum_wins_over_1h` → `timeframe "1h" not supported`). Lint red in this step: `golangci-lint` → `SA1019: (…BatchGetBarsRequest).Timeframe is deprecated` at `marketdata_service_test.go:1617/1656/1758` (`3 issues`, capped by max-same-issues) → green: `0 issues.`, every package `ok` (incl. `internal/service`), `total: (statements) 87.5%` (≥ 40%); a verbose run shows the four new subtests PASS.
- Files modified: `services/xstockstrat-marketdata/internal/service/marketdata_service_test.go`
- Deviations: behavioural RED cited from Step 4; pinned linter via `PATH`; the `func batchReq` grep also matches the existing `batchReqFor` wrapper — see Deviation Log.

### Open Threads
- [x] Step 5 commit of `TestBatchGetBars_PrefersTimeframeEnum` (from Step 4's thread). Marketdata golangci-lint is green again; the SA1019 lint-red window stays open for portfolio and trading until Steps 7 and 13.

## Session 2026-11-30 — sdd-execute sequential, Step 6

Tooling setup (step 6): go1.27 ✓ (`GOWORK=off`; this step runs no lint, so golangci-lint is not needed)

### Step 6 — service: portfolio offline valuation sends both timeframe fields [done]
- `fetchMarks` now sends `TimeframeEnum: commonv1.Timeframe_TIMEFRAME_1DAY` alongside `Timeframe: "1d"` (D-1). The string line carries a scoped `//nolint:staticcheck // SA1019` directive, and the `commonv1` import is added. P&L maths, broker handling, order types and fill handling are unchanged.
- TDD (AC-3): I wrote Step 7's assertion ahead and reverted it before this commit. RED: both `TestListPositions_BarsRequestShape` subtests (`default_lookback_21`, `lookback_5`) failed at `offline_valuation_test.go:359`; the request was printed with `timeframe:"1d"` and no `timeframe_enum`. GREEN: `ok github.com/xstockstrat/portfolio/internal/service`, and a verbose re-run showed both subtests PASS. Step 7 commits that assertion.
- Files modified: `services/xstockstrat-portfolio/internal/service/offline_valuation.go`
- Deviations: RED/GREEN came from Step 7's assertion, written ahead and reverted. The Verification's `exit=` comes from the trailing grep, so the verdict was read from the `go test` lines. See Deviation Log.

### Open Threads
- [ ] Step 7: commit the `req.TimeframeEnum != commonv1.Timeframe_TIMEFRAME_1DAY` assertion. It no longer goes red after Step 6, so cite Step 6's RED above. Portfolio golangci-lint SA1019 stays red until Step 7. Target: Step 7.

## Session 2026-11-30 — sdd-execute sequential, Step 7

Tooling setup (step 7): go1.27 ✓ (`GOWORK=off`) · golangci-lint ✓ v2.14.0 (`$HOME/go/bin`, built go1.27.0; host `/usr/local/bin` v2.5.0 bypassed via `PATH`)

### Step 7 — test: portfolio bars-request shape asserts both fields [done]
- `TestListPositions_BarsRequestShape` now also requires `req.TimeframeEnum == commonv1.Timeframe_TIMEFRAME_1DAY`, and its message says "1d (string + enum)". `golangci-lint` flagged the `req.Timeframe` read, so one scoped `//nolint:staticcheck // SA1019` went on that line (D-6). C-13: reuses the existing stub and `testdata.Session`, no new domain literal.
- TDD (AC-3): behavioural red is Step 6's (both subtests failed at `offline_valuation_test.go:359`, request had no `timeframe_enum`). Lint red in this step: `offline_valuation_test.go:358:28: SA1019: (…BatchGetBarsRequest).Timeframe is deprecated` (`1 issues`) → green: `0 issues.`, every package `ok` (incl. `internal/service`), `total: (statements) 79.1%` (≥ 40%); a verbose run shows `default_lookback_21` and `lookback_5` PASS.
- Files modified: `services/xstockstrat-portfolio/internal/service/offline_valuation_test.go`
- Deviations: behavioural RED cited from Step 6; pinned linter via `PATH` — see Deviation Log.

### Open Threads
- [x] Step 7 commit of the `TimeframeEnum` assertion (from Step 6's thread). Portfolio golangci-lint is green again; the SA1019 lint-red window stays open for trading until Step 13.

## Session 2026-11-30 — sdd-execute sequential, Step 8

Tooling setup (step 8): uv ✓ · Python 3.13 ✓ · `uv sync --extra dev` ⬇ (service `.venv`, pytest 9.0.3) · ruff ✓ 0.16.9 (host; not in the venv)

### Step 8 — service: analysis `_compute_opportunities` sends both timeframe fields [done]
- The `_compute_opportunities` `BatchGetBarsRequest` now sends `timeframe_enum=common_pb2.Timeframe.TIMEFRAME_1DAY` alongside `timeframe="1d"` (D-1, R-1); `metadata=propagation_meta` is unchanged, and the six `ComputeIndicatorRequest(timeframe=…)` writes are untouched (D-2, R-8). No scoring or look-ahead change.
- TDD (AC-3): I wrote Step 9's assertion ahead and reverted it before this commit. RED: `test_compute_fanout_uses_batch_and_background_sem_not_interactive` failed at `test_analysis_servicer.py:5730` with `assert 0 == 4` (request had `timeframe: "1d"` and no `timeframe_enum`). GREEN: `1 passed, 409 deselected`; ruff `All checks passed!` / `183 files already formatted`; grep hits `servicer.py:1549` and the new `:6012`. Step 9 commits that assertion.
- Files modified: `services/xstockstrat-analysis/app/handlers/servicer.py`
- Deviations: RED/GREEN came from Step 9's assertion, written ahead and reverted; the Verification's `exit=` comes from the trailing grep, so the verdict was read from the pytest lines; venv `PATH` prefix — see Deviation Log.

### Open Threads
- [ ] Step 9: commit the `req.timeframe` / `req.timeframe_enum` assertions. They no longer go red after Step 8, so cite Step 8's RED above. Target: Step 9.

## Session 2026-11-30 — sdd-execute sequential, Step 9

Tooling setup (step 9): uv ✓ · `uv sync --extra dev` ⬇ (service `.venv`, pytest 9.0.3, Python 3.12.3) · ruff ✓ 0.16.9 (host; not in the venv)

### Step 9 — test: analysis `BatchGetBars` request carries string and enum [done]
- `test_compute_fanout_uses_batch_and_background_sem_not_interactive` now also asserts `req.timeframe == "1d"` and `req.timeframe_enum == common_pb2.Timeframe.TIMEFRAME_1DAY` after the `req.symbols` check. C-13: no new domain literal; reuses `_materialized_svc`, `_wl` and `_FIRING_BARS`.
- TDD (AC-3): red (pre-Step-8 `servicer.py` written into the worktree for the run, then restored): `1 failed, 2431 passed`, `assert 0 == 4` at `test_analysis_servicer.py:5730` (request had `timeframe: "1d"` and no `timeframe_enum`) → green: ruff `All checks passed!` / `183 files already formatted`, `2432 passed, 14 warnings`, `Total coverage: 92.87%` (≥ 40%).
- Files modified: `services/xstockstrat-analysis/tests/test_analysis_servicer.py`
- Deviations: RED via a temporary pre-Step-8 `servicer.py` (restored, not committed); venv `PATH` prefix — see Deviation Log.

### Open Threads
- [x] Step 9 commit of the `req.timeframe` / `req.timeframe_enum` assertions (from Step 8's thread).


## Session 2026-11-30 — sdd-execute sequential, Step 10

Tooling setup (step 10): pnpm ✓ 9.15.9 · Node v22 (pinned 24; noted) · UI `node_modules` linked from the main checkout (no install) · `next lint` / `tsc` / `vitest` 5.0.3 ✓

### Step 10 — service: UI `useOhlcBars` sends both timeframe fields [done]
- `useOhlcBars` now imports `Timeframe` from `@xstockstrat/proto/common/v1/common_pb` and sends `timeframeEnum: Timeframe.TIMEFRAME_1DAY` alongside `timeframe: '1d'` in its single `batchGetBars` call (D-1, R-1). There is no rendering, component or token change, and `e2e/mock-backend.ts` is not edited. The generated TS name `timeframeEnum` on `BatchGetBarsRequest` is confirmed by `tsc` against this branch's stubs, which closes the design Open Risk.
- TDD (AC-3): I wrote Step 11's vitest payload test ahead and removed it before this commit. RED: `× sends the deprecated string and the Timeframe enum in one sorted batch`, `AssertionError: expected "vi.fn()" to be called with arguments`. The received payload had `"timeframe": "1d"` and no `timeframeEnum` (`Tests 1 failed (1)`). GREEN: `✓ src/hooks/useOhlcBars.test.ts (1 test)`, `Tests 1 passed (1)`. Lint printed only pre-existing warnings, `tsc` printed `TSC_OK`, and grep matched `useOhlcBars.ts:27`. Step 11 commits that test.
- Files modified: `services/xstockstrat-ui/src/hooks/useOhlcBars.ts`
- Deviations: RED/GREEN came from Step 11's test, written ahead and removed. `tsc` ran against this branch's stubs through an untracked `.sdd-logs` tsconfig overlay, because the linked `@xstockstrat/proto` points at the main checkout's pre-regen stubs. See Deviation Log.

### Open Threads
- [ ] Step 11: commit the `useOhlcBars.test.ts` payload test. It no longer goes red after Step 10, so cite Step 10's RED above. Target: Step 11.
- [ ] The sdd-batch-execute worktree links `services/xstockstrat-ui/node_modules` to the main checkout, so `@xstockstrat/proto` resolves to `main-dev` stubs, not the branch's regenerated ones. Any UI `tsc` that depends on Step 2's new fields needs the stub overlay. Target: the batch-execute git protocol (same root cause as the Step 2 `gen/ts/node_modules` thread).

## Session 2026-11-30 — sdd-execute sequential, Step 11

Tooling setup (step 11): pnpm ✓ 9.15.9 · Node v22 (pinned 24; noted) · UI `node_modules` linked from the main checkout (no install) · `next lint` / `vitest` 5.0.3 ✓

### Step 11 — test: vitest payload test for `useOhlcBars` [done]
- Added `src/hooks/useOhlcBars.test.ts` on the `useFormulas.test.ts` pattern: mocked `useQuery` captures `queryFn`, mocked `insightsMarketDataClient.batchGetBars` resolves `{ results: [] }`; `useOhlcBars(['MSFT', 'AAPL'])` must issue one call with `symbols: ['AAPL', 'MSFT']`, `timeframe: '1d'` and `timeframeEnum: Timeframe.TIMEFRAME_1DAY`. C-12: no domain object, no fixture import (exempt one-off; `INVENTORY.md` unchanged).
- TDD (AC-3): red (pre-Step-10 `useOhlcBars.ts` written into the worktree for the run, then restored): `× sends the deprecated string and the Timeframe enum in one sorted batch`, `AssertionError: expected "vi.fn()" to be called with arguments`, received payload had `"timeframe": "1d"` and no `timeframeEnum` (`Tests  1 failed (1)`) → green: `✓ src/hooks/useOhlcBars.test.ts (1 test)`, `Tests  1 passed (1)`; full `test:unit` `Test Files  108 passed (108)`, `Tests  1148 passed | 2 skipped (1150)`; lint printed only pre-existing warnings. No coverage threshold applies (coverage scoped to `src/lib/**`).
- Files modified: `services/xstockstrat-ui/src/hooks/useOhlcBars.test.ts`
- Deviations: RED via a temporary pre-Step-10 hook (restored, not committed); `exit=` is the trailing C-12 grep's (no match, expected) — see Deviation Log.

### Open Threads
- [x] Step 11 commit of the `useOhlcBars.test.ts` payload test (from Step 10's thread).

## Session 2026-11-30 — sdd-execute sequential, Step 12

Tooling setup (step 12): go1.27 ✓ (`GOWORK=off`). The step runs no lint, so golangci-lint is not needed; the pinned v2.14.0 in `$HOME/go/bin` was used for one informational run.

### Step 12 — service: trading `SnapshotOfflinePositions` hoists one `userID` carrier [done]
- `SnapshotOfflinePositions` now begins with one `userID := req.UserId //nolint:staticcheck // SA1019: …`. The five reads (empty check, ownership compare, ledger event arg and payload, recompute call) use `userID`. The ownership comment names `userID` and keeps the header-overwrites-body invariant, and the "Checked before the offline-type gate" line is kept. The handler write `req.Msg.UserId = extractUserID(ctx)` carries `//nolint:staticcheck // SA1019: carrier for the header-derived caller (322)`. The signature is unchanged (D-9). No order placement, broker dispatch or fill handling is touched, and identity still comes from `x-user-id` (PLAT-4).
- TDD: red N/A — no behavior change; characterization tests kept green. Pre-change baseline (`.sdd-logs/v-1.log`): `ok github.com/xstockstrat/trading/internal/service`, `req.UserId` count `6`. GREEN (`.sdd-logs/v-2.log`, `exit=0`): `ok github.com/xstockstrat/trading/internal/service`, count `1`. A verbose run of the same `-run 'Snapshot|Ownership'` filter shows 29 tests PASS, including `TestSnapshotOfflinePositions_RejectsCrossUser` and `_ValidationGates`.
- Informational lint (not this step's gate): the pinned `golangci-lint` reports SA1019 only on Step 13's test literals (`trading_offline_test.go:679`, `:1396`, `:1399`; `3 issues`, capped by max-same-issues). It flags neither file edited here.
- Files modified: `services/xstockstrat-trading/internal/service/trading.go`, `services/xstockstrat-trading/internal/handler/trading.go`
- Deviations: the Verification's `exit=` comes from the trailing grep, so the verdict was read from the `go test` line and the count. See Deviation Log.

### Open Threads
- [ ] Step 13: add the SA1019 directives at the `snapshotReq` helper (`trading_offline_test.go:679`) and the table literals (`:1396`, `:1399`, plus any more lint shows after the cap). Trading golangci-lint stays red until then. Target: Step 13.

## Session 2026-11-30 — sdd-execute sequential, Step 13

Tooling setup (step 13): go1.27 ✓ (`GOWORK=off`) · golangci-lint ✓ v2.14.0 (`$HOME/go/bin`, built go1.27.0; host `/usr/local/bin` v2.5.0 bypassed via `PATH`)

### Step 13 — test: trading snapshot characterization and SA1019 directives [done]
- Added `//nolint:staticcheck // SA1019: body user_id is the in-process carrier until field removal (322)` on the five lines `golangci-lint` flags: the `snapshotReq` helper (`trading_offline_test.go:679`) and the four `TestSnapshotOfflinePositions_ValidationGates` literals (`:1396`, `:1399`, `:1402`, `:1405`). No assertion changed; `trading_ownership_test.go` was not flagged and is untouched. C-13: `snapshotReq` keeps its single declaration site; no new literal.
- TDD (AC-3): red N/A — no behavior change; characterization tests kept green. Lint red (`.sdd-logs/v-1.log`): `SA1019: (…SnapshotOfflinePositionsRequest).UserId is deprecated` at `:679`, `:1396`, `:1399` (`3 issues`, capped; an uncapped informational run listed the five sites above) → green (`.sdd-logs/v-2.log`, `exit=0`): `0 issues.`, every package `ok` (incl. `internal/service`), `total: (statements) 85.6%` (≥ 40%), one `func snapshotReq` at `:676`. A verbose run shows `TestSnapshotOfflinePositions_RejectsCrossUser` and all four `_ValidationGates` subtests (incl. `empty_user_id`) PASS.
- Files modified: `services/xstockstrat-trading/internal/service/trading_offline_test.go`
- Deviations: lint-half RED; pinned linter via `PATH`; `exit=` is the trailing grep's — see Deviation Log.

### Open Threads
- [x] Step 13 SA1019 directives (from Step 12's thread). Trading golangci-lint is green again; the SA1019 lint-red window from Steps 1–3 is closed for all three Go services.

## Session 2026-11-30 — sdd-execute sequential, atomic unit Steps 14+15

Tooling setup (steps 14–15): uv ✓ · `uv sync --extra dev` ⬇ (agent `.venv`, pytest 9.0.3, Python 3.13.18) · ruff ✓ 0.16.9 (host; not in the venv)

### Step 14 — service: agent `list_opportunities` projection drops `sparkline` [done]
- Atomic unit 14+15. `_opportunity_to_dict` no longer emits `sparkline`. Its docstring now states that deprecated proto fields (`sparkline`, 17) are not projected (D-7) and keeps the omit-not-fabricate wording for `live_price` / `change_pct` / `target_price` / `stop_price` (`@AC-15 @feature-095`). Tool count and names are unchanged; no doc or tool description names the key.
- TDD (AC-2): the red/green is Step 15's (below).
- Files modified: `services/xstockstrat-agent/app/client.py`
- Deviations: venv `PATH` prefix; verdict read from the log lines — see Deviation Log.

### Step 15 — test: agent parity guard excludes deprecated fields [done]
- Atomic unit 14+15. `test_opportunity_projection.py` gains `_non_deprecated_fields` (descriptor fields without `GetOptions().deprecated`; the `gen` import stays in-function per AGENT-2). Both parity tests use it as the expected set, so the guard keeps its teeth. A new `test_deprecated_sparkline_is_never_projected` is added, and the module docstring states the non-deprecated contract. `test_client.py` keeps the two sparkline appends, asserts `"sparkline" not in o0` and rewords the two comments. C-13: no new builder; `_full_opportunity` keeps its sparkline append.
- TDD (AC-2): red (`.sdd-logs/v-1.log`, pre-Step-14 tree): `3 failed, 88 passed`. The three failures are `test_opportunity_projection_covers_every_proto_field`, `test_deprecated_sparkline_is_never_projected` and `test_projection_omit_not_fabricate_and_caller_scoped` (`assert 'sparkline' not in {…}`). Green: `.sdd-logs/v-3.log` `exit=0`, `All checks passed!`, `90 files already formatted`, `91 passed`, and the grep hits only the docstring at `client.py:897`. `.sdd-logs/v-4.log`: `1044 passed`, `Total coverage: 90.04%` (≥ 40%), and the C-13 grep finds no match (`exit=1`, the expected result).
- Files modified: `services/xstockstrat-agent/tests/test_opportunity_projection.py`, `services/xstockstrat-agent/tests/test_client.py`
- Deviations: as Step 14 — see Deviation Log.

### Open Threads
- [x] The agent projection silently drops deprecated fields: the D-7 docstring now says so and the parity guard pins it (from the 2026-11-20 thread).
- [ ] `services/xstockstrat-agent/docs/context-constitution-findings.md:37` still lists the `Opportunity.sparkline` projection defect. Per the spec, `/context-constitution` refreshes it; it is not edited here. Target: `/context-constitution` after integration.
- [ ] `test_client.py` keeps the inline `# gap → null` comment on the second sparkline append, which is outside the two comments the spec names. Target: optional follow-up, not 322 scope.

## Session 2026-11-30 — sdd-execute sequential, Step 16

Tooling setup (step 16): none needed (docs step; `grep` only)

### Step 16 — docs: durable `@AC-8 @feature-191` drops the `BatchGetBars` sparkline clause [done]
- Deleted `And it calls BatchGetBars once for all 30 symbols (sparkline)` from the `@AC-8 @FR-6 @feature-191` scenario, under the 2026-11-10 C-16 operator sign-off. The tags, the title and the `BatchGetLatestPrice` / `_bars_fetch_sem` clauses stay; `@AC-7` and `@AC-9 @feature-191` are untouched (PRESERVE). No script or CI job parses the suite's steps (`grep -rn "\.feature" scripts .github/workflows/ci.yml` hits only `platform.feature`).
- TDD: N/A (docs). Verification (`.sdd-logs/v-1.log`, `exit=0`): the first grep printed nothing; the `-A6` grep shows `:23 Then it calls BatchGetLatestPrice once for all 30 symbols` and `:24 And it does not acquire _bars_fetch_sem per-symbol for enrichment`. Config-key wiring gate: not applicable (no key touched).
- Files modified: `services/xstockstrat-analysis/acceptance/opportunities-latency-fix.feature`
- Deviations: fence-shape only; `exit=` is the trailing grep's — see Deviation Log.

## Session 2026-11-30 — sdd-execute sequential, atomic unit Steps 17+18

Tooling setup (steps 17–18): uv ✓ · `uv sync --extra dev` ⬇ (analysis `.venv`, pytest 9.0.3, Python 3.12.3) · ruff ✓ 0.16.9 (host; not in the venv)

### Step 17 — service: analysis config watcher stops sending `trading_mode` [done]
- Atomic unit 17+18. Deleted `resolve_trading_mode`, the `self._trading_mode = …` assignment and the `trading_mode=` argument in `_build_watch_request`; `resolve_environment`, `self._environment` and the `os`/`common_pb2` imports stay. `app/config/watch_core.py` is untouched and `check-watcher-copies.py` printed `all groups byte-identical`. Config-key wiring gate: not applicable (no key touched).
- TDD (AC-1): the red/green is Step 18's (below). Step 17 GREEN (`.sdd-logs/v-2.log`, `exit=0`): `All checks passed!`, `183 files already formatted`, `59 passed, 363 deselected`, and the `trading_mode` grep printed nothing.
- Files modified: `services/xstockstrat-analysis/app/config/watcher.py`
- Deviations: venv `PATH` prefix — see Deviation Log.

### Step 18 — test: analysis watcher request carries no `trading_mode` [done]
- Atomic unit 17+18. `test_config_watcher.py` drops `resolve_trading_mode` from the import and its three tests, and adds `test_watch_request_never_carries_trading_mode` (class-level `_trading_mode = TRADING_MODE_LIVE` stand-in, `ConfigWatcher.__new__`; asserts `trading_mode == TRADING_MODE_UNSPECIFIED` and no `resolve_trading_mode` export; no `HasField`). `test_build_watch_request_client_id_and_scope` no longer sets `_trading_mode`, asserts `TRADING_MODE_UNSPECIFIED`, and its comment says "keeping environment on the wire". C-13: no domain literal; reuses `ConfigWatcher.__new__` and `_StubWatcher`.
- TDD (AC-1): red (`.sdd-logs/v-1.log`, pre-Step-17 tree): `2 failed, 2428 passed` — `test_watch_request_never_carries_trading_mode` `assert 2 == 0` (request carried `trading_mode: TRADING_MODE_LIVE`) and `test_build_watch_request_client_id_and_scope` `AttributeError: '_StubWatcher' object has no attribute '_trading_mode'` at `app/config/watcher.py:63` → green (`.sdd-logs/v-3.log`, `exit=0`): `All checks passed!`, `183 files already formatted`, `2430 passed, 14 warnings`, `Total coverage: 92.87%` (≥ 40%); the grep's one source hit is `tests/test_config_watcher.py:48` (the `hasattr` assertion).
- Files modified: `services/xstockstrat-analysis/tests/test_config_watcher.py`, `services/xstockstrat-analysis/tests/test_analysis_servicer.py`
- Deviations: venv `PATH` prefix; fence shape; the grep also reports the untracked `__pycache__` bytecode — see Deviation Log.

### Open Threads
- [ ] `tests/test_config_watcher.py` module docstring (`:1-7`) still says the watcher resolves "APPLICATION_ENV/TRADING_MODE" into its scope; the spec's Instructions do not name it, so it is unedited. Target: operator call (follow-up).
- [ ] `services/xstockstrat-analysis/CLAUDE.md` still lists `TRADING_MODE=paper`, and `services/xstockstrat-analysis/docs/context-constitution-findings.md:35` still records the `resolve_trading_mode` finding as open. Target: Step 33 (CLAUDE.md env block) and `/context-constitution` (findings).

## Session 2026-11-30 — sdd-execute sequential, atomic unit Steps 19+20

Tooling setup (steps 19–20): uv ✓ · `uv sync --extra dev` ⬇ (indicators `.venv`, pytest 9.0.3, Python 3.12.3) · ruff ✓ 0.16.9 (host; not in the venv)

### Step 19 — service: indicators config watcher stops sending `trading_mode` [done]
- Atomic unit 19+20. Deleted `resolve_trading_mode`, the `self._trading_mode = …` assignment and the `trading_mode=` argument in `_build_watch_request`; `resolve_environment`, `self._environment` and the `os`/`common_pb2` imports stay. `app/config/watch_core.py` and `live_limits.py` are untouched and `check-watcher-copies.py` printed `all groups byte-identical`. Config-key wiring gate: not applicable (no key touched).
- TDD (AC-1): the red/green is Step 20's (below). Step 19 GREEN (`.sdd-logs/v-2.log`, `exit=0`): `All checks passed!`, `66 files already formatted`, `28 passed`, and the `trading_mode` grep printed nothing.
- Files modified: `services/xstockstrat-indicators/app/config/watcher.py`
- Deviations: venv `PATH` prefix — see Deviation Log.

### Step 20 — test: indicators watcher request carries no `trading_mode` [done]
- Atomic unit 19+20. `test_config_watcher.py` drops `resolve_trading_mode` from the import and its three tests, its module docstring now says "APPLICATION_ENV", and it adds `test_watch_request_never_carries_trading_mode` (as Step 18 item 1, `w.namespace = "indicators"`; class-level `_trading_mode = TRADING_MODE_LIVE` stand-in, `ConfigWatcher.__new__`; asserts `trading_mode == TRADING_MODE_UNSPECIFIED` and no `resolve_trading_mode` export; no `HasField`). C-13: no domain literal. `tests/test_telemetry.py` untouched.
- TDD (AC-1): red (`.sdd-logs/v-1.log`, pre-Step-19 tree): `1 failed, 645 passed` — `test_watch_request_never_carries_trading_mode` `assert 2 == 0` at `tests/test_config_watcher.py:54` (request carried `trading_mode: TRADING_MODE_LIVE`) → green (`.sdd-logs/v-3.log`, `exit=0`): `All checks passed!`, `66 files already formatted`, `646 passed`, `Total coverage: 87.25%` (≥ 50%); the grep's one source hit is `tests/test_config_watcher.py:55` (the `hasattr` assertion).
- Files modified: `services/xstockstrat-indicators/tests/test_config_watcher.py`
- Deviations: venv `PATH` prefix; fence shape; the grep also reports the untracked `__pycache__` bytecode — see Deviation Log.

### Open Threads
- [ ] `services/xstockstrat-indicators/CLAUDE.md` still lists `TRADING_MODE=paper` in its env block. Target: Step 33.

## Session 2026-11-30 — sdd-execute sequential, atomic unit Steps 21+22

Tooling setup (steps 21–22): uv ✓ · `uv sync --extra dev` ⬇ (ingest `.venv`, pytest 9.0.3, Python 3.12.3) · ruff ✓ 0.16.9 (host; not in the venv)

### Step 21 — service: ingest config watcher stops sending `trading_mode` [done]
- Atomic unit 21+22. Deleted `resolve_trading_mode`, the `self._trading_mode = …` assignment and the `trading_mode=` argument in `_build_watch_request`; `resolve_environment`, `self._environment`, `resolve_secret` and the `os`/`common_pb2` imports stay. `app/config/watch_core.py` and `live_limits.py` are untouched and `check-watcher-copies.py` printed `all groups byte-identical`. Config-key wiring gate: not applicable (no key touched).
- TDD (AC-1): the red/green is Step 22's (below). Step 21 GREEN (`.sdd-logs/v-2.log`, `exit=0`): `All checks passed!`, `57 files already formatted`, `51 passed, 171 deselected`, and the `trading_mode` grep printed nothing.
- Files modified: `services/xstockstrat-ingest/app/config/watcher.py`
- Deviations: venv `PATH` prefix — see Deviation Log.

### Step 22 — test: ingest watcher request carries no `trading_mode` [done]
- Atomic unit 21+22. `test_config_watcher.py` drops `resolve_trading_mode` from the import and its three tests, its module docstring now says "APPLICATION_ENV", and it adds `test_watch_request_never_carries_trading_mode` (as Step 18 item 1, `w.namespace = "ingest"`; class-level `_trading_mode = TRADING_MODE_LIVE` stand-in, `ConfigWatcher.__new__`; asserts `trading_mode == TRADING_MODE_UNSPECIFIED` and no `resolve_trading_mode` export; no `HasField`). `test_ingest_servicer.py::test_build_watch_request_client_id_and_scope` no longer sets `_trading_mode`, asserts `TRADING_MODE_UNSPECIFIED`, and its comment says "keeping environment on the wire". C-13: no domain literal; reuses `ConfigWatcher.__new__` and `_StubWatcher`. `tests/test_telemetry.py` untouched.
- TDD (AC-1): red (`.sdd-logs/v-1.log`, pre-Step-21 tree): `2 failed, 611 passed` — `test_watch_request_never_carries_trading_mode` `assert 2 == 0` at `tests/test_config_watcher.py:47` (request carried `trading_mode: TRADING_MODE_LIVE`) and `test_build_watch_request_client_id_and_scope` `AttributeError: '_StubWatcher' object has no attribute '_trading_mode'` at `app/config/watcher.py:75` → green (`.sdd-logs/v-3.log`, `exit=0`): `All checks passed!`, `57 files already formatted`, `613 passed, 9 warnings`, `Total coverage: 87.51%` (≥ 40%); the grep's one source hit is `tests/test_config_watcher.py:48` (the `hasattr` assertion).
- Files modified: `services/xstockstrat-ingest/tests/test_config_watcher.py`, `services/xstockstrat-ingest/tests/test_ingest_servicer.py`
- Deviations: venv `PATH` prefix; fence shape; module docstring; the grep also reports the untracked `__pycache__` bytecode — see Deviation Log.

### Open Threads
- [ ] `services/xstockstrat-ingest/CLAUDE.md` still lists `TRADING_MODE=paper` in its env block. Target: Step 33.
- [ ] `services/xstockstrat-ingest/docs/context-constitution-findings.md:13` still records `TRADING_MODE` as resolved in `watcher.py`. Target: `/context-constitution` after integration (the spec leaves findings logs unedited).

## Session 2026-11-30 — sdd-execute sequential, atomic unit Steps 23+24

Tooling setup (steps 23–24): go1.27 ✓ (`GOWORK=off`) · golangci-lint ✓ v2.14.0 (`$HOME/go/bin`, built go1.27.0; host `/usr/local/bin` v2.5.0 bypassed via `PATH`)

### Step 23 — service: trading `NewWatcher` drops the `tradingMode` parameter [done]
- Atomic unit 23+24. `config.go`: deleted the `Watcher.tradingMode` field, its assignment and the package-level `resolveTradingMode`; `NewWatcher(endpoint, applicationEnv string, namespaces ...string)`; the doc comment names `applicationEnv` only; `commonv1` stays (`resolveEnvironment`). Per D-3 revised, `Config.TradingMode` and its `getEnv("TRADING_MODE", "paper")` read are removed too. `cmd/server/main.go:70,75` now pass `"trading"` / `"platform"` as the third argument (variadic trap checked by reading both lines and by the guards). `environmentIsPaper` (`trading.go:3160`, `ApplicationEnv != "production"` fallback) is untouched; deployment `TRADING_MODE` values unchanged (`paper`/`paper`/`live`). No order placement, broker dispatch or fill handling touched. Config-key wiring gate: not applicable (no key touched).
- TDD (AC-1): compile-only RED; no assertion-level RED because trading_mode is already omitted (D-10). RED (`.sdd-logs/v-1.log`, Step 23 applied, Step 24 not; block `exit=0` is the trailing grep's): `vet: internal/config/config_test.go:522:9: cfg.TradingMode undefined`, and the `internal/service` test package `unknown field TradingMode in struct literal of type config.Config` at owner-gate `:39`, ibkr-auth `:312`, offline `:313/:590/:659/:1152/:1481`, paper-env `:18`. GREEN (`.sdd-logs/v-2.log`, `exit=0`): build + vet silent; `NewWatcher(` callers only `main.go:70` and `:75` with the namespace literal; `GetBool("broker.paper"` one hit `trading.go:3160`; guards `guard1 rc=0`, `guard2 rc=0`.
- Files modified: `services/xstockstrat-trading/internal/config/config.go`, `services/xstockstrat-trading/cmd/server/main.go`
- Deviations: fence shape; guard status re-checked separately — see Deviation Log.

### Step 24 — test: trading config tests drop the dead resolver [done]
- Atomic unit 23+24. `config_test.go`: deleted `TestResolveTradingMode`, the two `cfg.TradingMode` assertions and `t.Setenv("TRADING_MODE", "live")`; the comment names `TestResolveEnvironment` / `APPLICATION_ENV` only. The seven `TradingMode: "paper"` fixtures are now `&config.Config{}`. `trading_paper_env_test.go`: `paperEnvService(appEnv string, stored *bool)`, the `tradingMode` column and the "TRADING_MODE …," name clauses are gone; all seven cases and every assertion kept (`@AC-4 @feature-321` unchanged). C-13: no domain literal added. `internal/telemetry/otel_test.go:51` kept.
- TDD (AC-1): RED is Step 23's compile failure above. GREEN (`.sdd-logs/v-3.log`, `exit=0`): `0 issues.`, every package `ok` (incl. `internal/config` and `internal/service`), `total: (statements) 85.7%` (≥ 40%); the `resolveTradingMode(` grep in `internal/config` printed nothing; `Setenv("TRADING_MODE"` one hit `./internal/telemetry/otel_test.go:51`; `guard3 rc=0`.
- Files modified: `services/xstockstrat-trading/internal/config/config_test.go`, `services/xstockstrat-trading/internal/service/trading_broker_owner_gate_test.go`, `services/xstockstrat-trading/internal/service/trading_offline_test.go`, `services/xstockstrat-trading/internal/service/trading_ibkr_auth_test.go`, `services/xstockstrat-trading/internal/service/trading_paper_env_test.go`
- Deviations: pinned linter via `PATH`; fence shape — see Deviation Log.

### Open Threads
- [x] Trading `NewWatcher` variadic trap (from the 2026-11-20 sdd-spec thread): both `main.go` calls pass the namespace literal; guards green.
- [x] Compile-only Go RED (D-10) for trading: recorded as compile-only RED in the step's own terms; no P-06 rejection.
- [ ] `services/xstockstrat-trading/CLAUDE.md` still lists `TRADING_MODE` in its env block. Target: Step 33.

## Session 2026-11-30 — sdd-execute sequential, atomic unit Steps 25+26

Tooling setup (steps 25–26): go1.27 ✓ (`GOWORK=off`) · golangci-lint ✓ v2.14.0 (`$HOME/go/bin`, built go1.27.0; host `/usr/local/bin` v2.5.0 bypassed via `PATH`)

### Step 25 — service: portfolio `NewWatcher` drops `tradingMode`; unread `Config.TradingMode` removed [done]
- Atomic unit 25+26. `config.go`: deleted the `Watcher.tradingMode` field, its assignment and `resolveTradingMode`; `NewWatcher(endpoint, namespace, applicationEnv string)` now returns `newWatcher(...)` directly; the doc comment names `applicationEnv` only; `commonv1` stays (`resolveEnvironment`). `Config.TradingMode` and its `getEnv("TRADING_MODE", "paper")` read are removed (orphaned by the signature change). `cmd/server/main.go:58` drops `cfg.TradingMode`. Per-position `commonv1.TradingMode` uses (handler, repository, service) untouched; deployment `TRADING_MODE` values unchanged (`paper`/`paper`/`live`). Config-key wiring gate: not applicable (no key touched).
- TDD (AC-1): compile-only RED; no assertion-level RED because trading_mode is already omitted (D-10). RED (`.sdd-logs/v-1.log`, Step 25 applied, Step 26 not; block `exit=0` is the trailing grep's): `vet: internal/config/config_test.go:34:9: cfg.TradingMode undefined (type *Config has no field or method TradingMode)`. GREEN (`.sdd-logs/v-2.log`, `exit=0`): build + vet silent; the `tradingMode|TRADING_MODE|resolveTradingMode` grep over `config.go`/`main.go` printed nothing; deployment grep `docker-compose.yml:17`, `.do/app.dev.yaml:30`, `.do/app.yaml:30` unchanged.
- Files modified: `services/xstockstrat-portfolio/internal/config/config.go`, `services/xstockstrat-portfolio/cmd/server/main.go`
- Deviations: fence shape; verdict read from the log lines — see Deviation Log.

### Step 26 — test: portfolio config tests drop the dead resolver and env assertions [done]
- Atomic unit 25+26. `config_test.go`: deleted the two `cfg.TradingMode` assertions, `t.Setenv("TRADING_MODE", "live")` and `TestResolveTradingMode`; the scope comment above `TestResolveEnvironment` names `TestResolveEnvironment` / `APPLICATION_ENV` only (now two lines). `commonv1` import stays. C-13: no domain literal added.
- TDD (AC-1): RED is the Step 25 compile failure above. GREEN (`.sdd-logs/v-3.log`, `exit=1` = the trailing grep's expected no-match): `0 issues.`, every package `ok` (incl. `internal/config` 66.2%), `total: (statements) 79.4%` (≥ 40%); the `TRADING_MODE|resolveTradingMode` grep over `internal/config` printed nothing.
- Files modified: `services/xstockstrat-portfolio/internal/config/config_test.go`
- Deviations: pinned linter via `PATH`; fence shape — see Deviation Log.

### Open Threads
- [x] Compile-only Go RED (D-10) for portfolio: recorded as compile-only RED in the step's own terms; no P-06 rejection.
- [ ] `services/xstockstrat-portfolio/CLAUDE.md:148` still names `TRADING_MODE` in its env comment, though portfolio no longer reads it. Target: Step 33.

## Session 2026-11-30 — sdd-execute sequential, atomic unit Steps 27+28

Tooling setup (steps 27–28): go1.27 ✓ (`GOWORK=off`) · golangci-lint ✓ v2.14.0 (`$HOME/go/bin`, built go1.27.0; host `/usr/local/bin` v2.5.0 bypassed via `PATH`)

### Step 27 — service: marketdata drops the watcher `tradingMode` and the Alpaca `Paper` vestige [done]
- Atomic unit 27+28. `alpaca/client.go`: deleted `ClientConfig.Paper`; `NewLiveClient(settings func() Settings)` returns `newClient(ClientConfig{}, settings)`; `conf()` no longer copies `Paper`; the "paper is fixed…" sentence is gone. `config/config.go`: deleted the `Watcher.tradingMode` field, its assignment and `resolveTradingMode`; `NewWatcher(endpoint, namespace, applicationEnv string)` returns `newWatcher(...)` directly; the doc comment names `applicationEnv` only; `Config.TradingMode` and its `getEnv("TRADING_MODE", "paper")` read are removed; `commonv1` stays (`resolveEnvironment`). `cmd/server/main.go` drops `cfg.TradingMode` from `NewWatcher` and the trailing `cfg.TradingMode == "paper"` argument from `alpaca.NewLiveClient`. Alpaca market-data client construction only — no trading broker, order type or fill handling touched; deployment `TRADING_MODE` values unchanged. Config-key wiring gate: not applicable (no key touched).
- TDD (AC-1): compile-only RED; no assertion-level RED because trading_mode is already omitted (D-10). RED (`.sdd-logs/v-1.log`, only the two `client_test.go` callers changed; block `exit=0` is the trailing grep's): `vet: internal/alpaca/client_test.go:768:3: not enough arguments in call to alpaca.NewLiveClient` (`have (func() alpaca.Settings)`, `want (func() alpaca.Settings, bool)`). GREEN (`.sdd-logs/v-2.log`, `exit=0`): build + vet silent; the `Paper\b` and `tradingMode|TRADING_MODE|resolveTradingMode|TradingMode` greps printed nothing; deployment grep `docker-compose.yml:17`, `.do/app.dev.yaml:30`, `.do/app.yaml:30` unchanged.
- Files modified: `services/xstockstrat-marketdata/internal/config/config.go`, `services/xstockstrat-marketdata/internal/alpaca/client.go`, `services/xstockstrat-marketdata/cmd/server/main.go`
- Deviations: fence shape; verdict read from the log lines — see Deviation Log.

### Step 28 — test: marketdata test call sites follow the new signatures [done]
- Atomic unit 27+28. `client_test.go`: both `NewLiveClient` callers (`TestLiveClient_RateLimitFollowsSettings_AC32` `:768`, `f347Client` `:890`) drop the `, true` argument; nothing else changed. `config_test.go`: deleted the two `cfg.TradingMode` assertions, `t.Setenv("TRADING_MODE", "live")` and `TestResolveTradingMode`; the scope comment names `TestResolveEnvironment` / `APPLICATION_ENV` only (now two lines). `internal/telemetry/otel_test.go:51` kept. C-13: no domain literal added.
- TDD (AC-1): RED is the test-first compile failure above. GREEN (`.sdd-logs/v-3.log`, `exit=1` = the trailing grep's expected no-match): `0 issues.`, every package `ok` (incl. `internal/alpaca` and `internal/config`), `total: (statements) 87.6%` (≥ 40%); the `resolveTradingMode|TRADING_MODE` grep over `internal/config internal/alpaca` and the single-line `NewLiveClient(…}, true|false)` grep printed nothing.
- Files modified: `services/xstockstrat-marketdata/internal/alpaca/client_test.go`, `services/xstockstrat-marketdata/internal/config/config_test.go`
- Deviations: pinned linter via `PATH`; fence shape — see Deviation Log.

### Open Threads
- [x] Compile-only Go RED (D-10) for marketdata: captured test-first as the step's `**TDD**` line specifies; no P-06 rejection. All three Go watcher units are done.
- [ ] `services/xstockstrat-marketdata/CLAUDE.md:230` still names `TRADING_MODE` in its env-block comment, though marketdata no longer reads it at all. Target: Step 33.

## Session 2026-11-30 — sdd-execute sequential, Step 29

Tooling setup (step 29): none needed (moot step; `test` and `grep` only)

### Step 29 — service: config-service watcher stops setting `tradingMode` [done]
- Moot — file deleted by feature 323 (eb3839d91); no change. `ls services/xstockstrat-config/src/services/` at `origin/feature/fix-retired-surface-proto-cleanup` @ `74e99e1d` → `logger.ts` only. The `tradingMode: TradingMode.TRADING_MODE_UNSPECIFIED` watcher writes live only in the identity, ledger and notify copies, which Steps 31–32 own. Config-key wiring gate: not applicable (no key touched).
- TDD: red N/A — no behavior change (moot, no code edited). GREEN (`.sdd-logs/v-1.log`, `exit=1` = the trailing grep's expected no-match): the log is empty (no `tradingMode`/`TradingMode` hit under `services/xstockstrat-config/src`); `test ! -e …/configWatcher.ts` re-checked on its own → `rc=0`.
- Files modified: none
- Deviations: fence shape; verdict read from the log lines — see Deviation Log.

### Open Threads
- [ ] The first compile proof of the `WatchConfigRequest.fromPartial` request shape moves to Step 31 (identity build first), as the re-spec records. Target: Step 31.

## Session 2026-11-30 — sdd-execute sequential, Step 30

Tooling setup (step 30): none needed (moot step; `test` only)

### Step 30 — test: config-service watcher request characterization [done]
- Moot — test file deleted by feature 323 (eb3839d91); no change. At `origin/feature/fix-retired-surface-proto-cleanup` @ `80af9d2e`, `services/xstockstrat-config/src/__tests__/` holds no `configWatcher.test.ts` (the only watch-named test is `watchConfigWireZero.test.ts`) and `src/services/` holds `logger.ts` only. `@AC-1` stays covered by Step 32 for the identity, ledger and notify watchers. Config-key wiring gate: not applicable (no key touched).
- TDD: red N/A — no behavior change (moot, no code edited). GREEN (`.sdd-logs/v-1.log`, `exit=0`): the log is empty; `test ! -e …/configWatcher.test.ts` passed.
- Files modified: none
- Deviations: fence shape; verdict read from the `exit=` line — see Deviation Log.

## Session 2026-11-30 — sdd-execute sequential, Step 31

Tooling setup (step 31): pnpm ✓ 9.15.9 · Node v22 (pinned 24; noted) · identity/ledger/notify `node_modules` linked from the main checkout (no install) · `tsc` / `eslint` ✓. The linked `@xstockstrat/proto` resolves to the main checkout's stubs; `config.proto` is unchanged on this branch versus `origin/main-dev`, so no stub overlay is needed.

### Step 31 — service: shared Node watcher copies stop setting `tradingMode` [done]
- In `xstockstrat-identity`'s `configWatcher.ts`: `WatchConfigRequest` added to the config import, `TradingMode` dropped from the common import, the `startWatch()` comment reworded to "Config is scoped by environment.", and the request built as `WatchConfigRequest.fromPartial({ namespace, clientId, version: '', environment, userId: '' })` with no `tradingMode`. The identity `pnpm run build` (`tsc`) passed first, which is the first compile proof of the `fromPartial` shape; the file was then copied over the ledger and notify copies. No outbound call added; the wire request is unchanged (`trading_mode` still encodes as zero). Config-key wiring gate: not applicable (no key touched).
- TDD (AC-1): red N/A — no behavior change; characterization test added in Step 32 (its Files). Pre-change baseline (`.sdd-logs/v-1.log`, `exit=0` = the trailing grep's hits): nine `tradingMode`/`TradingMode`/`trading_mode` hits at `:8`, `:80`, `:89` in each copy. GREEN (`.sdd-logs/v-2.log`, `exit=1` = the trailing grep's expected no-match): `check-watcher-copies: all groups byte-identical`; `tsc` silent for all three; lint `0 errors` (319 / 292 / 421 warnings, identical to the baseline, none in `configWatcher.ts`); the grep printed nothing.
- Files modified: `services/xstockstrat-identity/src/services/configWatcher.ts`, `services/xstockstrat-ledger/src/services/configWatcher.ts`, `services/xstockstrat-notify/src/services/configWatcher.ts`
- Deviations: fence shape; verdict read from the log lines — see Deviation Log.

### Open Threads
- [x] `WatchConfigRequest.fromPartial` shape is unproven (from the 2026-11-20 review and Step 29 threads): it compiles in all three services.
- [ ] Step 32: the three watcher tests characterise the request (`NS` namespace, `tradingMode === TradingMode.TRADING_MODE_UNSPECIFIED`). Target: Step 32.
- [ ] `services/xstockstrat-{identity,ledger,notify}/CLAUDE.md` still list `TRADING_MODE=paper` in their env blocks. Target: Step 33.

## Session 2026-11-30 — sdd-execute sequential, Step 32

Tooling setup (step 32): pnpm ✓ 9.15.9 · Node v22 (pinned 24; noted) · identity/ledger/notify `node_modules` linked from the main checkout (no install) · `eslint` / `tsc` / `c8` ✓. `TradingMode` and `WatchConfigRequest` resolve from the main checkout's stubs (`common.proto`'s `TradingMode` and `config.proto` are unchanged for this use), so no stub overlay is needed.

### Step 32 — test: shared Node watcher request characterization [done]
- In each of the three `configWatcher.test.ts` files: `FakeConfigServiceClient.watchConfig(request: configProto.WatchConfigRequest)` records the request in `opens` (type gains `request`), `TradingMode` is imported from `@xstockstrat/proto/common/v1/common`, and a new `ConfigWatcher watch request (@AC-1)` test asserts `opens[0].request.namespace === NS` and `opens[0].request.tradingMode === TradingMode.TRADING_MODE_UNSPECIFIED`. Identity and notify build the watcher through `seeded({})`; ledger (no helper) constructs it inline. C-13: no domain literal, no fixture import. Config-key wiring gate: not applicable (no key touched).
- TDD (AC-1): red N/A — no behavior change; characterization test added. Pre-Step-31 run (`.sdd-logs/v-1.log`, the old watchers written in temporarily, then restored): the new test passed in all three services (`ok 1 - subscribes to its namespace with trading_mode left at UNSPECIFIED`), so it characterises the request both ways. GREEN (`.sdd-logs/v-2.log`, `exit=1` = the trailing C-13 grep's expected no-match, re-checked `rc=1`): lint `0 errors` (319 / 292 / 421 warnings, unchanged, none in the test files); identity `# tests 226` / `# pass 226` / `# fail 0`, `All files | 85.77`; ledger `# tests 169` / `# pass 169` / `# fail 0`, `All files | 85.77`; notify `# tests 426` / `# pass 426` / `# fail 0`, `All files | 90.93` (all ≥ 40%; `c8 check-coverage` printed no error).
- Files modified: `services/xstockstrat-identity/src/__tests__/configWatcher.test.ts`, `services/xstockstrat-ledger/src/__tests__/configWatcher.test.ts`, `services/xstockstrat-notify/src/__tests__/configWatcher.test.ts`
- Deviations: ledger has no setup helper, so its test constructs the watcher inline; fence shape; `exit=` is the trailing grep's — see Deviation Log.

### Open Threads
- [x] Step 32: the three watcher tests characterise the request (from Step 31's thread).

## Session 2026-11-30 — sdd-execute sequential, Step 33

Tooling setup (step 33): none needed (docs step; `grep` only)

### Step 33 — docs: service `CLAUDE.md` env blocks stop listing `TRADING_MODE` [done]
- Deleted the `TRADING_MODE=paper   # paper | live` env-block line from the analysis, identity, indicators, ingest, ledger and notify `CLAUDE.md` files, and trading's `TRADING_MODE=paper … cleanup: feature 322` line (no trading reader left after Steps 23–24, D-3 revised). Portfolio's env comment now reads `# GRPC_PORT, *_ENDPOINT, APPLICATION_ENV: see docker-compose.yml / internal/config/config.go`. Trading `:13`, marketdata `:230`, the root `CLAUDE.md`, `docker-compose.yml` and `.do/app*.yaml` are untouched. Config-key wiring gate: not applicable (no key touched).
- TDD: N/A (docs). Verification (`.sdd-logs/v-1.log`, `exit=0` = the trailing deployment grep's): the `TRADING_MODE=` grep and the portfolio grep printed nothing; the service-wide grep printed only `services/xstockstrat-marketdata/CLAUDE.md:230` and `services/xstockstrat-trading/CLAUDE.md:13`; deployment `docker-compose.yml:17 TRADING_MODE: paper`, `.do/app.dev.yaml:30`/`:31 value: paper`, `.do/app.yaml:30`/`:31 value: live`.
- Files modified: `services/xstockstrat-analysis/CLAUDE.md`, `services/xstockstrat-identity/CLAUDE.md`, `services/xstockstrat-indicators/CLAUDE.md`, `services/xstockstrat-ingest/CLAUDE.md`, `services/xstockstrat-ledger/CLAUDE.md`, `services/xstockstrat-notify/CLAUDE.md`, `services/xstockstrat-portfolio/CLAUDE.md`, `services/xstockstrat-trading/CLAUDE.md`
- Deviations: fence shape; `exit=` is the trailing grep's — see Deviation Log.

### Open Threads
- [x] Service `CLAUDE.md` env blocks list no `TRADING_MODE` (from the Steps 18, 20, 22, 24, 26 and 31 threads).
- [ ] `services/xstockstrat-marketdata/CLAUDE.md:230` still names `TRADING_MODE` ("no longer used for config scope"), though marketdata now reads it nowhere (Step 27). The spec classes it as already-correct prose and its Verification expects it to remain, so it is unedited. Target: operator call (follow-up).

## Session 2026-11-30 — sdd-execute sequential, Step 34

Tooling setup (step 34): none needed (docs step; `grep` / `git` / `node` only)

### Step 34 — docs: `config-governance.md` marks the two retired keys [done]
- The feature-184 `analysis.opportunity.sparkline_bars` row now has bounds `—` and the description "**Retired** — no reader; rows deleted by config migration `046` (feature 305)." The feature 095 entry is prefixed "**Retired** (no reader since feature 227; rows deleted by config migration `046`, feature 305):" and its "Read live" sentence is past tense. The Supersedes paragraph's `sparkline_bars` clause gains "; its rows are deleted by config migration `046` (feature 305)". The feature 305 entry already says both keys are unread and deleted and names no code reader, so it is unchanged. The `live_enrich_ttl_seconds` rows (`:321`, `:707`, `:758`) are untouched (feature 330, D-8). Migration `046_config_dead_rows_prune` confirmed on the branch (both keys, both environments).
- TDD: N/A (docs). Verification (`.sdd-logs/v-1.log`, `exit=0` = the trailing `git diff --stat`'s): `sparkline_bars` hits `:435` (feature 305, deleted), `:593` (**inert** … rows deleted by `046`), `:700` (**Retired**), `:836` (under the `:835` **Retired** prefix, past tense); `1 file changed, 6 insertions(+), 5 deletions(-)`. Config-key wiring gate: step-time `--declared-from product-spec.md` (`.sdd-logs/v-2.log`) `exit=0`, no output; `--final` (`.sdd-logs/v-3.log`) `exit=0`, two `REPORTED:` lines unrelated to 322 (`marketdata/fundamentals.provider`, `platform/trading_state` readers-disagree).
- Files modified: `docs/patterns/config-governance.md`
- Deviations: paragraph rewrap puts the unchanged `live_enrich_ttl_seconds` sentence on a changed line; fence shape — see Deviation Log.
- All 34 steps done: status.md `in-progress` → `code-completed`; feature.md history row added. No ledger insight (nothing new generalizes).

### Open Threads
- [x] D-4 launch-gate query on dev and prod for the two pruned keys. Target: launch. Done 2026-12-01, see the last session.
- [ ] Next: the sequential integration PR `feature/fix-retired-surface-proto-cleanup` → `main-dev` (§5.6). Target: the main session.

## Session 2026-11-30 — sdd-batch-execute promotion plan (awaiting operator confirm)

```sdd-batch-promotion-plan
## Promotion plan — fix-retired-surface-proto-cleanup (feature 322)

### Verdicts
| @AC | target suite (path) | CREATE/APPEND | verdict | note |
|---|---|---|---|---|
| @AC-1 | docs/sdd/business-rules/platform.feature | APPEND | NEW | Spans the Python, Go and Node config watchers, marketdata and every service CLAUDE.md, so it is cross-cutting. No `@feature-322` exists. The trading_mode scenarios at config-secrets-and-scoping.feature:73-107 (config suite) and platform.feature:122-153 (OTel resource attribute) assert different outcomes. |
| @AC-2 | services/xstockstrat-analysis/acceptance/fix-retired-surface-proto-cleanup.feature | CREATE | NEW | The observable subject is the Opportunity contract (analysis.proto field 17) and the enrichment call set, which live in analysis. The agent projection is a consumer of that contract. See Notes on the opportunities-latency-fix.feature:24 tension. |
| @AC-3 | docs/sdd/business-rules/platform.feature | APPEND | NEW | Spans the packages/proto contracts across indicators, marketdata, trading and common. Related to, but not the same as, platform @AC-5/@AC-3/@AC-9 @feature-196. No outcome matches, so this is not an OVERLAP. |

### Ready-to-write blocks

--- /home/user/xstockstrat/docs/sdd/business-rules/platform.feature (APPEND) ---
  # ─── Retired-surface and proto contract cleanup (feature 322) ──────────────
  # Promoted from docs/roadmap/features/322-fix-retired-surface-proto-cleanup/acceptance.feature. Provenance: @feature-322.

  # guards: docs/reports/2026-10-19-trading-mode-axis-retained-defect.md
  @AC-1 @regression @feature-322
  Scenario: No service sends or documents the retired trading_mode axis except the recorded trading fallback
    Given feature 147 retired the trading_mode config axis
    When the Python, Go and Node config watchers build a WatchConfigRequest
    Then none of them sets trading_mode or keeps a resolveTradingMode resolver
    And marketdata has no Paper field derived from TRADING_MODE and no unread marketdata.alpaca.paper key
    And no service CLAUDE.md lists TRADING_MODE=paper unless it names the consumer that still reads it

  # guards: docs/reports/2026-10-19-proto-contract-hygiene-defect.md
  @AC-3 @regression @feature-322
  Scenario: Proto contracts carry no stalled migrations or mislabelled caller identity
    Given the packages/proto contracts at the fix commit
    When buf lint runs and the contracts are read
    Then ComputeIndicatorRequest and BatchGetBarsRequest accept the Timeframe enum with the string field deprecated
    And SnapshotOfflinePositionsRequest.user_id is marked deprecated as resolved from x-user-id
    And common.v1.Decimal and common.v1.Error are marked deprecated with a comment naming them unused
    And buf breaking against main-dev reports no breaking change

--- /home/user/xstockstrat/services/xstockstrat-analysis/acceptance/fix-retired-surface-proto-cleanup.feature (CREATE) ---
# Promoted from docs/roadmap/features/322-fix-retired-surface-proto-cleanup/acceptance.feature (C-16).
# Provenance: @feature-322. Create the acceptance/ directory entry only if needed (it already exists for analysis).

Feature: fix-retired-surface-proto-cleanup (bug fix)
  Regression guard for the opportunity sparkline removal residue.

  # guards: docs/reports/2026-10-19-opportunity-sparkline-removal-residue-defect.md
  @AC-2 @regression @feature-322
  Scenario: The opportunity contract and consumers reflect the client-side sparkline
    Given live opportunity enrichment calls only BatchGetLatestPrice for 30 symbols
    When the durable opportunity acceptance, analysis.proto and the agent opportunity projection are read
    Then @AC-8 no longer requires BatchGetBars for the sparkline
    And Opportunity.sparkline field 17 is marked deprecated and its field number is kept
    And the agent tool output carries no sparkline key

### Notes / ambiguities / conflicts
- Tag provenance: the source scenarios carry only `@AC-n @regression` and no `@FR-*` tags. I did not invent `@FR` tags. The blocks keep the original tags and add `@feature-322`.
- Routing call for @AC-2: I chose the analysis suite, because the Then outcomes live in analysis.proto and the opportunity enrichment. The agent projection clause is a consumer of that contract. There is no agent-suite copy, to avoid a duplicate.
- Tension to resolve before or during the write: AC-2's `Then @AC-8 no longer requires BatchGetBars for the sparkline` refers to the durable scenario at /home/user/xstockstrat/services/xstockstrat-analysis/acceptance/opportunities-latency-fix.feature:24. That line still reads `And it calls BatchGetBars once for all 30 symbols (sparkline)`. If feature 322's PR has not already edited that line, the two scenarios contradict. This is a deliberate, feature-sanctioned CHANGE, not an accidental CONFLICT, so I did not block the write. The orchestrator should confirm that origin/feature/fix-retired-surface-proto-cleanup updates that line. If it does not, flag it for a human, because I never rewrite promoted scenarios.
- OVERLAP: none. Platform @AC-5, @AC-3 and @AC-9 @feature-196 (platform.feature:331-348) cover "deprecation never changes the schema" and "enum values stay defined". AC-3 adds specific field deprecations and the Timeframe migration. A human may consolidate later.
- I could not read the source on origin/feature/... directly. I used the working-tree copy at /home/user/xstockstrat/docs/roadmap/features/322-fix-retired-surface-proto-cleanup/acceptance.feature, which has three scenarios.
- Existing platform.feature already uses @AC-1 and @AC-3 for other features (127, 196). Uniqueness comes from the `@feature-NNN` tag, so there is no collision.

### Coverage check
- Source scenarios: 3 (@AC-1, @AC-2, @AC-3). Planned (NEW+DUP+OVERLAP): 3 (3 NEW, 0 DUP, 0 OVERLAP, 0 CONFLICT). Nothing skipped.
```

## Session 2026-12-01 — D-4 launch gate (orchestrator)

**Operator statement (verbatim):** "These are completely gone — analysis/opportunity.sparkline_bars and marketdata/alpaca.paper". Production is not running (operator, 2026-11-30), so the gate is checked on the two running stacks.

Independent check via the agent's `list_config_keys` (registered keys, environment `staging`, global scope):

| Key | DO dev | homelab staging |
|---|---|---|
| `analysis` / `opportunity.sparkline_bars` | absent | absent |
| `marketdata` / `alpaca.paper` | absent | absent |

No keep-and-report rows remain from migration 046. D-4 launch gate: PASS.


## Session 2026-12-01 (CI: feature status automation)

- Promotion PR #1674 merged to main
- Feature promoted and committed: 095a942406b4f1011fb4f490b34be692cb669c7b
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-01
