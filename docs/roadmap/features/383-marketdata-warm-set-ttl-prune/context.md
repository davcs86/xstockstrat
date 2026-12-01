# Context: marketdata-warm-set-ttl-prune

**Feature**: `docs/roadmap/features/383-marketdata-warm-set-ttl-prune/feature.md`
**Product Spec**: `docs/roadmap/features/383-marketdata-warm-set-ttl-prune/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/383-marketdata-warm-set-ttl-prune/implementation-spec.md`

---

## Session 2026-12-01T01:10Z — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from the operator's request to reserve the follow-up recorded by feature 325 (O-5: warm-set growth has no code guard).
- NNN 383 reserved via `scripts/sdd-allocate-feature-number.py` (origin `sdd/feature-cursor`).
- Grounding read: `services/xstockstrat-marketdata/internal/service/marketdata_service.go` `markWarm` (add-only insert into `warmSymbols`), `warmSnapshot` (consumed by the bar ingester and `classification_service.go`), `StartWarmQuotePoller`.
- Assumptions made in this story (each to be confirmed at `/sdd-review` / `/sdd-design`):
  - TTL measured from the last mark, refreshed on every mark (FR-1). Basis: "touched within a TTL" in the operator's follow-up.
  - Key name `marketdata.stream.warm_ttl_ms`, sitting with the sibling `stream.warm_interval_ms`; unit ms like its siblings.
  - Default 24 h; ≤ 0 disables (sibling convention). Open question recorded.
  - Consumer surface None: no user-visible behaviour change (FR-3 keeps reads working).

## Session 2026-12-01 — sdd-review product-spec

- Product spec approved. Status: draft → spec-ready.
- OPERATOR DECISIONS: none recorded.
- Warnings (criteria verdict PASS WITH WARNINGS, no fails, no floor breaches):
  - FR-4 / C-05: bounds [0, 604800000] need an entry in the config service's scalar-bounds table plus a `setConfigScalarBounds.test.ts` case, not just the seed migration. RESOLVED in product-spec.md (Config Key Changes).
  - Seed row should carry the same catalog fields as `stream.warm_interval_ms` (reader-catalog path, description with the <= 0 meaning). RESOLVED in product-spec.md; exact text settled at /sdd-spec.
  - Migration number 064 is the next free number (trunk highest is 063); recheck at /sdd-spec in case a peer feature claims it.
  - No scenario for the FR-2 classification-refresh clause. RESOLVED: added AC-7.
  - No scenario for the FR-4 upper bound or TTL shorter than the poll interval. RESOLVED: added AC-8 and AC-9.
- Overlap findings: CLEAN (PASS). No config key, proto, migration or same-file collision with a live feature; 064 free. Low-risk shared context: markWarm/warmSymbols/warmSnapshot were edited by shipped features 282, 291 and 325 (282 and 291 require markWarm never to consult hold state, which FR-1 must respect); `stream.bar_ingest_backoff_ms` is out of scope; closes 325's O-5 follow-up; 317 uses a distinct key `bars.miss_backoff_ms`; 368 and 369 cite markWarm call sites (line drift is rebase-only). No merge-order entry required.
- Recommended design depth: quick (single-service internal change, no proto or DB change, consumer surface None, clean overlap scan).

## Session 2026-12-01 — sdd-batch design gate (round 2)

`/sdd-design marketdata-warm-set-ttl-prune` (full) halted at its approval gate after round 2. `design.md` is NOT written and `status.md` is unchanged (spec-ready/draft per branch). Debate register: `debate.md`.

### Open Threads

- **Approach (D-1..D-10).** `warmSymbols` becomes `map[string]time.Time`, stamped on every mark. `pruneAndSnapshotWarm(now)` returns the snapshot and a pruned count; the TTL (`resolveWarmTTL(s.budgetCfg)`, `<=0` off) is resolved before taking `warmMu`. The warm poller, bar ingester and `classificationUniverse` call it; a pure `warmSnapshot()` stays for observers. Prune never touches `barHold` (`planBarRequest` drops holds for unlisted symbols). Callers log via `slog.InfoContext` only when pruned > 0. `resolveWarmTTL` is a plain third copy of the existing resolvers (below jscpd `minTokens 100`); folding all three is a follow-up, not in this diff. Config: migration `064_marketdata_warm_ttl` for `stream.warm_ttl_ms` (default 86400000, bounds [0, 604800000]) plus bounds entry, bounds test, seed-migration test, config-heal catalog row and marketdata CLAUDE.md row; re-verify 064 via `git ls-tree` across `origin/feature/*` first. If all three consumers are paused nothing prunes (harmless; document it).
- **Strongest open objection (blocking): operator C-16 sign-off.** O-2: platform `@AC-17` (282/352) gains a TTL exit path for held offline symbols. O-3: marketdata `@AC-6` (291) "held symbols stay warm" is bounded by the TTL. Mechanism is an EXTEND through 383's own scenarios only: marketdata AC-10 (Given `stream.bar_ingest_backoff_ms=3600000`; `# Amends 291 @AC-6`; note that 383 is the prune 291 `@AC-12` anticipates) and a cross-service scenario routed by scenario-promoter to `platform.feature` (`# Amends 282 @AC-17`; held offline FORL pruned after the TTL, re-warmed by the next portfolio `GetLatestQuotes` read, stays valued). No promoted suite is hand-edited (fails.md:4003-4006). If the operator wants the 291 clause text rewritten, record it as a signed CHANGE, not an EXTEND. The design cannot supply this sign-off.
- **Floor status.** No floor breaches.
- **Uncovered @AC changes (covered_by_operator_decision false for all).** platform `@AC-17` EXTEND; marketdata `@AC-6` EXTEND; marketdata `@AC-12` PRESERVE-with-composition (pinned by a test where the pruned list leaves only the held DEAD and its hold survives); marketdata `@AC-7` PRESERVE.
- **Operator choice offered.** TTL default 24h is kept (P-03); 93600000 (26h) is offered because 24h sits on the once-daily refresh boundary (a symbol can be pruned minutes before its read, costing a cold fetch and possibly its dead-symbol hold). If chosen, the seed, code default and CLAUDE.md row change together.
- **impl-spec must name:** (a) `warmSetAt(now, syms...)` helper and migration of every `struct{}{}` seed in `marketdata_service_test.go`, `bar_hold_test.go`, `asset_servability_test.go`, `delisting_test.go`, with a grep exit check showing none remain (jscpd skips `*_test.go`); (b) zero-time-entry-under-nil-`budgetCfg` guard test; (c) presence-before-prune assertions for AC-1 and AC-5; AC tests seed backdated `time.Time` directly, no clock seam; (d) final gate step: `node scripts/check-config-wiring.mjs --final --json` on the branch and on the merge-base, diff raw findings for `marketdata_service.go` and the `marketdata/stream.warm_ttl_ms` pair, add a `config-wiring-stored.json` entry only if the gate demands it; run dry-reviewer.
- **Other open risks.** Wide test migration (36 `warmSymbols` uses in `marketdata_service_test.go` plus three files); migration 064 and config-wiring baseline unverified until those steps run; promoter routing of the cross-service scenario.
- **Follow-up (not this diff).** Fold `resolveWarmTTL`, `resolveBarIngestBackoff`, `resolveBarsMissBackoff` onto one helper.

```sdd-batch-design-state
{
  "round": 2,
  "synth": {
    "approach": "Round-1 design D-1 to D-5 stands. (1) State: warmSymbols becomes map[string]time.Time; markWarm (marketdata_service.go:1213) and markWarmIfServable (asset_servability.go:101) store time.Now() on every mark; delete sites unchanged (asset_servability.go:150-157, delisting.go:63-67). (2) Prune: pruneAndSnapshotWarm(now) returns snapshot and pruned count; TTL resolved via resolveWarmTTL(s.budgetCfg) BEFORE taking warmMu; <=0 means off. Called by the warm poller (replacing inline copy :1254-1259), the bar ingester (:1420) and classificationUniverse (classification_service.go:82). A pure warmSnapshot() stays for observers and tests. The prune never touches barHold; planBarRequest drops holds for unlisted symbols (bar_hold.go:58-62). (3) Logging: each caller logs via slog.InfoContext only when pruned > 0 (the 30s poller would otherwise emit ~2,880 mostly pruned=0 lines a day). (4) resolveWarmTTL is written as a plain third copy of resolveBarIngestBackoff/resolveBarsMissBackoff (bar_hold.go:35-44, bars_miss.go:18-27); no helper. The body is ~40 tokens, under .jscpd.json minTokens 100, so jscpd will not flag it; a one-caller helper would be speculative (CLAUDE.md behaviour 2). Folding the three resolvers is logged as a follow-up in context.md, not done in this diff. (5) Business-rule amendments go ONLY through feature 383's own acceptance.feature, promoted by scenario-promoter at integration; no promoted suite is hand-edited (the 291 file header says 'Verbatim; do not hand-edit'; fails.md:4003-4006). 383 carries (a) a marketdata scenario AC-10: a held symbol (stream.bar_ingest_backoff_ms=3600000 stated in the Given, because planBarRequest sets barHold=nil at bar_hold.go:50-52 when the backoff is <=0) not read within the TTL leaves the warm set, and its hold entry is dropped on the next bar cycle; it carries '# Amends 291 @AC-6 (feature 383)' and a note that 383 is the prune 291 @AC-12 anticipates; (b) a cross-service scenario that the promoter routes to platform.feature with '# Amends 282 @AC-17 (feature 383)': a held offline FORL unread past the TTL leaves the warm set, then the next portfolio GetLatestQuotes read re-warms it and FORL stays valued. 291 @AC-6 text stays unmodified and true in its own example (read at cycle 13, re-marked by GetBars). 291 @AC-12 is recorded as PRESERVE-with-composition, pinned by a test where the pruned list leaves only the held DEAD and the hold survives (bar_hold.go:58-62 deletes only unlisted symbols). (6) Config (xstockstrat-config): migration 064_marketdata_warm_ttl.{up,down}.sql for stream.warm_ttl_ms (int, 86400000), bounds entry at configServiceImpl.ts:168 [0, 604800000], row at setConfigScalarBounds.test.ts:313, seed-migration test modelled on barsMissBackoffSeedMigration.test.ts, scripts/config-heal/catalog.tsv row near :151, marketdata CLAUDE.md Config Keys row (<=0 off; if all three consumers are paused nothing prunes). The first config step re-verifies 064 via git ls-tree across origin/feature/* and renumbers if taken. (7) Tests: impl-spec must name three steps: (a) warmSetAt(now, syms...) helper, migrate every struct{}{} seed in marketdata_service_test.go, bar_hold_test.go, asset_servability_test.go and delisting_test.go, exit check is a grep showing none remain (jscpd skips *_test.go per fails.md:3296-3297, so this grep is the only backstop); (b) guard test that a zero-time entry under budgetCfg==nil is pruned; (c) each absence assertion (AC-1, AC-5) asserts presence before the prune. AC tests seed backdated time.Time directly and pass now; no clock seam. (8) Final named gate step: node scripts/check-config-wiring.mjs --final --json on the branch and on git merge-base origin/main-dev HEAD, diff raw findings for marketdata_service.go and the marketdata/stream.warm_ttl_ms pair, add a config-wiring-stored.json entry only if the gate demands it; run dry-reviewer.",
    "open_objections": [
      {
        "text": "O-2 (C-16): platform @AC-17 (platform.feature:1325-1330) gains a new exit path via TTL. Mechanism is now an EXTEND recorded by a new 383 cross-service scenario with a '# Amends 282 @AC-17' comment, written in by promotion, original text untouched. Still needs the operator's explicit C-16 sign-off in context.md; the design cannot supply it. Design approval stays blocked on this.",
        "blocking": true
      },
      {
        "text": "O-3 (C-16): marketdata @AC-6 @feature-291 (fix-marketdata-dead-symbol-ingest.feature:51-55). Mechanism now an unmodified-text EXTEND via 383 AC-10 with '# Amends 291 @AC-6'. Still needs the operator's explicit sign-off in context.md. If the operator wants the clause text rewritten instead, it must be recorded as a signed CHANGE, never called an EXTEND.",
        "blocking": true
      }
    ],
    "floor_breaches": [],
    "business_rule_changes": [
      {
        "ac_id": "platform @AC-17 @FR-3 @feature-282 @feature-352",
        "kind": "EXTEND",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "marketdata @AC-6 @FR-5 @characterization @feature-291",
        "kind": "EXTEND",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "marketdata @AC-12 @feature-291",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "marketdata @AC-7 @feature-291",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      }
    ],
    "rejected_alternatives": [
      "Hand-edit 291 @AC-6 in place with an amend comment: the suite header says 'Verbatim; do not hand-edit', and fails.md:4003-4006 records this exact mistake. Amend through promotion of new 383 scenarios instead.",
      "Hand-insert a 383 amend comment near platform.feature:2715: that is feature 352's promoted section; hand-authoring there is forbidden by business-rules/CLAUDE.md. A promoter-routed platform scenario carries the comment instead.",
      "Record O-2/O-3 as a plain C-16 CHANGE with rewritten clauses: 291 @AC-6 does not need rewording (its example still passes under 24h), so a signed rewrite of a verbatim suite is churn for no gain.",
      "Private resolveMsOrOff helper with one caller: premised on a jscpd flag that cannot fire (minTokens 100 vs ~40-token body), and it leaves two uncovered copies; speculative generality.",
      "Fold all three resolvers onto one helper in this diff: touches bar_hold.go and bars_miss.go outside the task (behaviour 3) and no gate requires it; logged as a follow-up.",
      "Raise the TTL default to 93600000 on our own authority: a product default settled at spec review (P-03); offered to the operator as a one-line alternative instead.",
      "Round-1 rejections R-1 to R-5 remain locked and are not revisited."
    ],
    "open_risks": [
      "Operator may decline the C-16 sign-off for 282 @AC-17 or 291 @AC-6, or demand held symbols stay warm (R-3 is locked); the design cannot satisfy both the O-5 bound from feature 325 and a literal 'held means warm' clause, so approval stays blocked.",
      "24h TTL sits on the boundary for the once-daily refresh: a symbol can be pruned minutes before its read, causing a cold fetch and possible loss of the dead-symbol hold. Recorded in context.md; 93600000 offered to the operator, and if chosen the seed, code default and CLAUDE.md row change together.",
      "Test migration is wide (36 warmSymbols uses in marketdata_service_test.go plus three other test files); jscpd skips tests, so the grep exit check is the only backstop.",
      "Migration number 064 and the config-wiring baseline are unverified until the named steps run; config-wiring-stored.json may need an entry.",
      "If the warm poller, bar ingester and classification are all paused, nothing prunes (harmless, no write load); must be documented.",
      "Promotion routing: the cross-service 282 scenario must be routed to platform.feature by scenario-promoter; if routing is wrong the amend comment lands in the wrong suite."
    ],
    "constitution_rules_touched": [
      "C-01",
      "C-05",
      "C-08",
      "C-11",
      "C-15",
      "C-16",
      "C-18",
      "P-03",
      "P-06",
      "F-01 (no marketdata schema migration)",
      "F-06 (no pool change)",
      "F-07 (checked, no breach)",
      "PLAT-N1"
    ],
    "rationale": "The adversary's two blocking C-16 objections are correct and are conceded: editing a promoted 'Verbatim; do not hand-edit' suite repeats a recorded fail, and a platform amend comment needs a scenario that promotes to platform. The mechanism changes to new 383 scenarios written in by promotion, which also makes EXTEND an honest label since 291 @AC-6 text stays unmodified and true. The resolveWarmTTL helper rested on a false jscpd premise (minTokens 100 vs a ~40-token body), so a plain third copy is the minimal choice and a one-caller helper is rejected. Logging only when pruned>0, the backoff in AC-10's Given, and the 291 @AC-12 composition note are adopted. O-1, O-4 and O-5 were adequately answered and close. O-2 and O-3 stay open and blocking only on the operator's C-16 sign-off, which this step cannot supply. No settled D-n is contradicted and no locked R-n is reintroduced.",
    "register_delta": {
      "new_decisions": [
        {
          "text": "Business-rule amendments for 282 @AC-17 and 291 @AC-6 are made only through new 383 scenarios (marketdata AC-10 with '# Amends 291 @AC-6'; a cross-service scenario promoted to platform.feature with '# Amends 282 @AC-17'), written in by scenario-promoter. No promoted suite is hand-edited and the 291 @AC-6 text is unmodified. Both are recorded as EXTEND, pending operator C-16 sign-off.",
          "evidence": "fix-marketdata-dead-symbol-ingest.feature:1 header; docs/sdd/business-rules/CLAUDE.md; platform.feature:386, :2715, :2757, :2854; fails.md:4003-4006"
        },
        {
          "text": "AC-10's Given states stream.bar_ingest_backoff_ms=3600000, and 291 @AC-12 is recorded as PRESERVE-with-composition, pinned by a test where the pruned list leaves only the held DEAD and its hold survives.",
          "evidence": "bar_hold.go:50-52 (backoff<=0 sets barHold=nil), bar_hold.go:58-62; fix-marketdata-dead-symbol-ingest.feature:92"
        },
        {
          "text": "resolveWarmTTL is a plain third copy of the existing resolvers; no shared helper is added and the existing resolvers are untouched. Folding all three is a context.md follow-up.",
          "evidence": ".jscpd.json:4 minTokens 100; bar_hold.go:35-44; bars_miss.go:18-27"
        },
        {
          "text": "Callers log the prune via slog.InfoContext only when pruned > 0 (refines D-5).",
          "evidence": "marketdata_service.go:1243 (30s warm poller tick)"
        },
        {
          "text": "The impl-spec must contain the named test steps (warmSetAt migration with a grep exit check, zero-time guard test, presence-before-prune assertions) and a named final gate step (config-wiring on branch vs merge-base, migration 064 re-verification, dry-reviewer). The 24h default is kept, with 93600000 offered to the operator.",
          "evidence": "marketdata_service_test.go:6332; bar_hold_test.go:723-725; fails.md:3296-3297; product-spec Open Questions (TTL default)"
        }
      ],
      "new_rejected": [
        {
          "text": "Hand-edit the promoted 291 @AC-6 or insert a 383 amend comment into platform.feature's 352 section",
          "why": "Verbatim promoted suites are never hand-edited (fails.md:4003-4006); amendments land through promotion of new 383 scenarios."
        },
        {
          "text": "Private resolveMsOrOff helper with a single caller",
          "why": "The jscpd premise is false (minTokens 100 vs ~40-token body); it adds speculative generality and leaves two uncovered copies."
        },
        {
          "text": "Fold all three resolvers onto one helper in this diff",
          "why": "Out of scope for this task (behaviour 3) and no gate requires it; logged as a follow-up."
        }
      ],
      "new_objections": [
        {
          "text": "O-7 (C-16, blocking): the round-2 proposal hand-edited the promoted 291 suite ('Verbatim; do not hand-edit') and called a rewrite an EXTEND.",
          "blocking": true
        },
        {
          "text": "O-8 (C-16, blocking): the proposed 282 amend comment was hand-inserted in feature 352's section with no platform-routed scenario beside it.",
          "blocking": true
        },
        {
          "text": "O-9 (C-15, non-blocking): AC-10 holds only when stream.bar_ingest_backoff_ms > 0, so its Given must state the backoff.",
          "blocking": false
        },
        {
          "text": "O-10 (observability, non-blocking): the unconditional prune INFO log is about 2,880 mostly pruned=0 lines a day per instance.",
          "blocking": false
        },
        {
          "text": "O-11 (C-16 hygiene, non-blocking): 291 @AC-12 says the warm set is add-only today; the promoted 383 block must note that it is the prune AC-12 anticipates.",
          "blocking": false
        }
      ],
      "closed_objections": [
        {
          "id": "O-1",
          "how": "Answered concretely: the impl-spec mandates the warmSetAt helper migration with a grep exit check, a zero-time guard test, and presence-before-prune assertions (D-4, D-10)."
        },
        {
          "id": "O-4",
          "how": "Keep the spec-settled 24h default (P-03); record the boundary trade-off in context.md and offer 93600000 to the operator with the C-16 sign-off."
        },
        {
          "id": "O-5",
          "how": "Named final gate step: check-config-wiring.mjs --final --json on the branch and merge-base with a raw-findings diff, plus a migration 064 re-verification via git ls-tree."
        },
        {
          "id": "O-6",
          "how": "jscpd will not flag a ~40-token body (minTokens 100); resolveWarmTTL is a plain third copy, no helper, and dry-reviewer runs on the step."
        },
        {
          "id": "O-7",
          "how": "Approach corrected: the 291 file is untouched; the TTL condition lives in 383's own AC-10 with '# Amends 291 @AC-6', written in by promotion."
        },
        {
          "id": "O-8",
          "how": "Approach corrected: a cross-service 383 scenario (FORL re-warmed by the next GetLatestQuotes read) is routed by the promoter to platform.feature with the '# Amends 282 @AC-17' comment; no hand-insert."
        },
        {
          "id": "O-9",
          "how": "AC-10's Given states stream.bar_ingest_backoff_ms=3600000."
        },
        {
          "id": "O-10",
          "how": "Callers log only when pruned > 0 (D-7 refinement of D-5)."
        },
        {
          "id": "O-11",
          "how": "Promoted 383 block carries the AC-12 note; AC-12 recorded as PRESERVE-with-composition with a pinning test."
        }
      ],
      "reopen_petitions": [],
      "reopened": []
    }
  },
  "floor_breaches": []
}
```

## Session 2026-12-01 — sdd-batch design gate (round 3)

`/sdd-design marketdata-warm-set-ttl-prune` (full) halted at its approval gate after round 3. `design.md` is NOT written and `status.md` is unchanged. Debate register: `debate.md`.

### Open Threads

- **Approach (D-1..D-10 unchanged).** `warmSymbols` becomes `map[string]time.Time`, stamped by `markWarm` and `markWarmIfServable`; `pruneAndSnapshotWarm(now)` (TTL `stream.warm_ttl_ms`, default 86400000, `<=0` off, migration 064) is called by the warm poller, bar ingester and `classificationUniverse`; pure `warmSnapshot()` stays; `barHold` is never touched. Round 3 changed only the business-rule label and one citation.
- **Strongest open objection (blocking): operator C-16 sign-off.** O-2 (platform `@AC-17`, 282/352) and O-3 (marketdata `@AC-6`, 291) are now recorded as CHANGE, not EXTEND, per the 352 precedent (352 context.md:28,:77; platform.feature:2715). The mechanism is unchanged (D-6): new 383 scenarios promoted by scenario-promoter, no hand-edit of promoted suites. Approval stays blocked until the operator records the sign-off for both here; neither the design nor the orchestrator can supply it or rule the label alone. P-1 (relabel D-6's EXTEND to CHANGE) is pending user.
- **Floor status.** No floor breaches.
- **Uncovered @AC changes (covered_by_operator_decision false for all).** platform `@AC-17` CHANGE; marketdata `@AC-6` CHANGE; marketdata `@AC-12` PRESERVE-with-composition; marketdata `@AC-7` PRESERVE.
- **Citation fix (O-12, non-blocking).** `GetLatestQuotes` re-marks via ungated `markWarm` (marketdata_service.go:684-686), not `markWarmIfServable` (callers GetBars :304, :859, BatchGetLatestPrice :976). The cross-service scenario rests on `markWarm`; conclusion unaffected.
- **Operator choices on the same gate.** C-16 sign-off for both CHANGEs, and 24h vs 93600000 TTL default (if 93600000, the seed, code default and CLAUDE.md row change together).
- **Other open risks.** Wide test migration (grep exit check is the only backstop); migration 064 and config-wiring baseline unverified until gate steps run; nothing prunes if poller, ingester and classification are all paused (harmless, document); promoter must route the 282 scenario to platform.feature.

```sdd-batch-design-state
{
  "round": 3,
  "synth": {
    "approach": "Mechanism unchanged from round 2 (D-1 to D-10); round 3 changes only the business-rule classification and one citation. (1) State: warmSymbols becomes map[string]time.Time (marketdata_service.go:54, init :256); markWarm (:1213) and markWarmIfServable (asset_servability.go:101) store time.Now() on every mark; delete sites unchanged (asset_servability.go:150-157, delisting.go:63-67). (2) Prune: pruneAndSnapshotWarm(now) returns snapshot plus pruned count; resolveWarmTTL(s.budgetCfg) runs before warmMu is taken, <=0 means off. Callers: warm poller (replaces inline copy :1255-1259), bar ingester (:1420), classificationUniverse (classification_service.go:82). Pure warmSnapshot() (:1219) stays for observers/tests. Prune never touches barHold (bar_hold.go:58-62 drops holds only for unlisted symbols). Callers log via slog.InfoContext only when pruned > 0. (3) Config: migration 064_marketdata_warm_ttl seeds relative key stream.warm_ttl_ms (int, 86400000), bounds [0, 604800000] at configServiceImpl.ts:168, bounds-test row, seed test, catalog row, CLAUDE.md row; D-10 named test and gate steps apply. (4) Business rules, corrected this round: platform @AC-17 (platform.feature:1325-1330) and marketdata @AC-6 (fix-marketdata-dead-symbol-ingest.feature:51-55) are recorded as CHANGE, not EXTEND. Reason: feature 352 added the only existing exit from 282 @AC-17's 'stays in the warm set' (flagged symbols) as a C-16 CHANGE with operator sign-off (352 context.md:28, :77; platform.feature:2715). 383 adds a second exit (age) of the same shape. 291 @AC-6 is an unconditional '@characterization' title, and 383 AC-10 itself carries '# Amends 291 @AC-6'. The mechanism for writing the amendments is unchanged (D-6): new 383 scenarios promoted by scenario-promoter, no hand-edit of any promoted suite. Design approval stays blocked until the operator records the C-16 sign-off for both in context.md; the design cannot supply it and the orchestrator must not rule the label alone. The sign-off goes on the same operator gate as the 93600000 TTL-default offer (D-10). (5) Citation fix for design.md: GetLatestQuotes re-marks through ungated markWarm (marketdata_service.go:684-686); markWarmIfServable callers are GetBars :304, :859 and BatchGetLatestPrice :976. The 383 cross-service scenario ('FORL re-warmed by the next GetLatestQuotes read') rests on markWarm at :685; D-2 timestamps both writers so the conclusion holds. (6) 291 @AC-12 stays PRESERVE-with-composition, pinned by the D-7 test; 291 @AC-7 stays PRESERVE.",
    "open_objections": [
      {
        "text": "O-2 (C-16, blocking): platform @AC-17 @FR-3 @feature-282 @feature-352 gains an age-based exit from the warm set. Recorded as CHANGE per the 352 precedent (352 context.md:28,:77; platform.feature:2715). Needs the operator's explicit sign-off in context.md. Not closable by classification, and the sign-off cannot be non-gating.",
        "blocking": true
      },
      {
        "text": "O-3 (C-16, blocking): marketdata @AC-6 @FR-5 @characterization @feature-291 ('A held symbol stays in the warm set') gains an age-based exit, declared by 383 AC-10's '# Amends 291 @AC-6'. Recorded as CHANGE and folded into the same operator sign-off as O-2. 291 file text stays unmodified (D-6).",
        "blocking": true
      },
      {
        "text": "O-12 (C-11 assumption accuracy, non-blocking): the round-3 assumption that GetLatestQuotes reaches markWarmIfServable is false; it re-marks via ungated markWarm (marketdata_service.go:684-686). Correct the citation in design.md and anchor the 383 cross-service scenario on markWarm. Conclusion unaffected.",
        "blocking": false
      }
    ],
    "floor_breaches": [],
    "business_rule_changes": [
      {
        "ac_id": "platform @AC-17 @FR-3 @feature-282 @feature-352",
        "kind": "CHANGE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "marketdata @AC-6 @FR-5 @characterization @feature-291",
        "kind": "CHANGE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "marketdata @AC-12 @feature-291",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "marketdata @AC-7 @feature-291",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      }
    ],
    "rejected_alternatives": [
      "Close O-2/O-3 as EXTEND with a non-gating 'courtesy' operator acknowledgement: contradicts the 352 sign-off record for the same rule (352 context.md:28,:77) and treats a CHANGE as silent; C-16 (constitution.md:47) makes sign-off a recorded gate that neither orchestrator nor proposer can waive.",
      "Have the asset-set refresh re-stamp held or valued symbols so 282 @AC-17 holds literally: this is the held-symbol exemption under another name (R-3 locked), needs portfolio holdings knowledge in marketdata, and defeats the O-5 bound from feature 325.",
      "Let the orchestrator alone rule the label EXTEND: relabels a rule change the operator previously treated as a CHANGE.",
      "Round 1-2 rejections R-1 to R-8 remain locked and are not revisited."
    ],
    "open_risks": [
      "Operator may decline the C-16 sign-off for 282 @AC-17 or 291 @AC-6, or insist held symbols stay warm; R-3 is locked, so the design cannot satisfy both that and the feature-325 O-5 bound and approval stays blocked.",
      "24h TTL sits on the boundary for the once-daily refresh (pruned minutes before its read, cold fetch, possible loss of the dead-symbol hold); 93600000 offered to the operator on the same gate, and if chosen the seed, code default and CLAUDE.md row change together.",
      "Test migration is wide (36 warmSymbols uses in marketdata_service_test.go plus three other test files); jscpd skips tests, so the grep exit check is the only backstop.",
      "Migration number 064 and the config-wiring baseline are unverified until the named gate steps run; config-wiring-stored.json may need an entry.",
      "If the warm poller, bar ingester and classification are all paused, nothing prunes (harmless); must be documented.",
      "Promotion routing: the cross-service 282 scenario must be routed to platform.feature by scenario-promoter or the amend comment lands in the wrong suite."
    ],
    "constitution_rules_touched": [
      "C-01",
      "C-05",
      "C-08",
      "C-11",
      "C-15",
      "C-16",
      "C-18",
      "P-03",
      "P-06",
      "F-01 (no marketdata schema migration)",
      "F-06 (no pool change)",
      "F-07 (checked, no breach)",
      "PLAT-N1"
    ],
    "rationale": "The adversary's C-16 objection is correct. C-16 requires sign-off for a CHANGE, and feature 352 already treated an added exit from 282 @AC-17's 'stays in the warm set' as a signed CHANGE (352 context.md:28,:77; platform.feature:2715). 383's age exit has the same shape, and 291 @AC-6 is an unconditional characterization that 383 AC-10 itself marks as amended. Labelling these EXTEND would silently relabel a rule change, so both are recorded as CHANGE and O-2 and O-3 stay open and blocking on the operator's sign-off, which this step cannot supply. The promotion-only mechanism (D-6, R-6) and D-1 to D-10 are unaffected: nothing settled is contradicted and no locked R-n is reintroduced. The D-6 'recorded as EXTEND' wording is the one thing the new evidence contradicts, so a REOPEN petition is filed for that label only. The operator decides it, and the approach already carries the CHANGE label. The false GetLatestQuotes-to-markWarmIfServable citation is corrected (markWarm, :684-686) and logged as a non-blocking objection.",
    "register_delta": {
      "new_decisions": [],
      "new_rejected": [
        {
          "text": "Close O-2/O-3 as EXTEND with a non-gating courtesy operator acknowledgement, or let the orchestrator rule the label alone",
          "why": "Feature 352 recorded the same kind of edit to 282 @AC-17 as a signed C-16 CHANGE (352 context.md:28,:77; platform.feature:2715); C-16 sign-off is a recorded gate that no agent can make non-gating."
        },
        {
          "text": "Have the asset-set refresh re-stamp held or valued symbols to keep 282 @AC-17 literally true",
          "why": "It is the held-symbol exemption under another name (R-3 locked), needs portfolio holdings knowledge in marketdata, and defeats the feature-325 O-5 bound."
        }
      ],
      "new_objections": [
        {
          "text": "O-12 (C-11 assumption accuracy, non-blocking): GetLatestQuotes re-marks via ungated markWarm (marketdata_service.go:684-686), not markWarmIfServable; correct the design.md citation and anchor the 383 cross-service scenario on markWarm.",
          "blocking": false
        }
      ],
      "closed_objections": [],
      "reopen_petitions": [
        {
          "target": "D-6",
          "evidence": "The 'recorded as EXTEND' label is contradicted by the 352 precedent: 352-delisted-symbol-handling/context.md:28 and :77 record the same exit-path edit to 282 @AC-17 as a C-16 CHANGE with operator sign-off, and platform.feature:2715 reads 'Amends 282 @AC-17 above for flagged symbols only'. 291 @AC-6 is an unconditional characterization that 383 AC-10 itself marks amended. Petition: relabel both CHANGE. The promotion-only mechanism in D-6 is not contested.",
          "is_new": true
        }
      ],
      "reopened": []
    }
  },
  "floor_breaches": []
}
```

## Session 2026-12-01 — sdd-batch design gate (round 4)

`/sdd-design marketdata-warm-set-ttl-prune` (full) halted at its approval gate after round 4. `design.md` is NOT written and `status.md` is unchanged. Debate register: `debate.md`.

### Open Threads

- **Approach (D-1..D-10 unchanged).** `warmSymbols` becomes `map[string]time.Time` (marketdata_service.go:54), stamped by `markWarm` (:1208) and `markWarmIfServable` (asset_servability.go:93) from ONE clock source (also used by `pruneAndSnapshotWarm(now)` and the `warmSetAt` helper). `pruneAndSnapshotWarm(now)` returns snapshot plus pruned count; `resolveWarmTTL(s.budgetCfg)` runs before `warmMu` is taken, `<=0` means off; callers are the warm poller (:1254-1259), bar ingester (:1420) and `classificationUniverse` (classification_service.go:82); pure `warmSnapshot()` (:1219) stays; `barHold` is never touched; callers log via `slog.InfoContext` only when pruned > 0. Config: migration 064 seeds `stream.warm_ttl_ms` (int, 86400000), bounds [0, 604800000] at configServiceImpl.ts:168, plus bounds-test row, seed test, catalog row and CLAUDE.md row; D-10 named tests and gate steps apply.
- **Strongest open objection (blocking): O-13 staleness, on top of the operator C-16 sign-off (O-2, O-3).** After a prune the warm poller stops refreshing the symbol's quote. The next `GetLatestQuote` (:655-660) or `GetLatestQuotes` (:684-697) re-marks it but is a cache hit inside `quotes.latest_lookback_hours` (quoteSince :1194-1195, default 168h), so it serves a quote as old as the time since the prune; a warm symbol today is at most about 30s old. "Users see no change" is false as written. Path (a), recommended on correctness: `markWarm`/`markWarmIfServable` return whether they inserted a new entry and the quote read paths treat a new insert as cold via the existing cold-fetch and singleflight path (one extra vendor fetch per re-warm, bounded by the prune rate; also closes the gap after a restart). Path (b): accept and document the staleness in AC-11's Then, the marketdata CLAUDE.md row and the spec, with operator sign-off. The choice is the operator's.
- **Floor status.** No floor breaches (F-01 no marketdata schema migration, F-06 no pool change, F-07 checked, no breach).
- **Uncovered @AC changes (covered_by_operator_decision false for all).** platform `@AC-17` CHANGE; marketdata `@AC-6` CHANGE; marketdata `@AC-12` PRESERVE; marketdata `@AC-7` PRESERVE.
- **O-12 closed.** Citation corrected: `GetLatestQuote` (:655) and `GetLatestQuotes` (:685) re-mark via ungated `markWarm`; `markWarmIfServable` callers are GetBars :304/:859 and BatchGetLatestPrice :976. The cross-service scenario is anchored on `markWarm`.
- **Acceptance-file drift (must fix before the gate).** The branch's `acceptance.feature` stops at AC-9 while the debate refers to AC-10. Add AC-10 (@FR-2, `# Amends 291 @AC-6`, Given `stream.bar_ingest_backoff_ms=3600000`) and AC-11 (cross-service, `# Amends 282 @AC-17`). Promotion is by scenario-promoter only (D-6, R-6). AC-11's Then is limited to marketdata-observable assertions: the symbol is back in the warm set, and the quote served is fresh or knowingly stale per the O-13 resolution ("still valued" is a portfolio outcome, untestable in marketdata: O-14).
- **Operator gate (separate lines).**
  - (A) C-16 sign-off: CHANGE to platform 282 `@AC-17` (a held symbol stays warm only while a read re-marks it within `warm_ttl_ms`).
  - (B) C-16 sign-off: CHANGE to marketdata 291 `@AC-6`, 291 file text unmodified; label stays CHANGE per P-1.
  - (C) Preference: staleness path (a) or (b).
  - (D) Preference: TTL default 86400000 or 93600000 (a change moves the seed, code const and CLAUDE.md row together).
  - If A or B is declined no compliant design exists (R-3, R-10 locked; feature-325 O-5 bound) and the feature returns to `/sdd-story`. The D-6 label is not recorded as superseded until the operator rules on P-1.
- **Other open risks / non-blocking.** O-14 (AC-11 testability), O-15 (TTL default on its own gate line), O-16 (confirm scenario-promoter routes a cross-service 383 scenario to platform.feature, else an explicit integration step, never a hand-edit), O-17 (one clock source). Wide test migration (36 warmSymbols uses in marketdata_service_test.go plus three other test files; jscpd skips tests, grep exit check is the only backstop); migration 064 and config-wiring baseline unverified until D-10 gate steps run; nothing prunes if poller, ingester and classification are all paused (harmless, document in the CLAUDE.md row).

```sdd-batch-design-state
{
  "round": 4,
  "synth": {
    "approach": "Round 4 keeps the settled mechanism (D-1 to D-10) and resolves O-12 and the new staleness objection. (1) State: warmSymbols becomes map[string]time.Time (marketdata_service.go:54); markWarm (:1208) and markWarmIfServable (asset_servability.go:93) stamp time on every mark, from ONE clock source (time.Now, or one shared seam also used by pruneAndSnapshotWarm(now) and the warmSetAt test helper) so AC-2/AC-6 cannot pass because two clocks differ. (2) Prune: pruneAndSnapshotWarm(now) returns snapshot plus pruned count. resolveWarmTTL(s.budgetCfg) runs before warmMu is taken, and <=0 means off. Callers are the warm poller (:1254-1259), the bar ingester (:1420) and classificationUniverse (classification_service.go:82). Pure warmSnapshot() (:1219) stays. The prune never touches barHold, and callers log via slog.InfoContext only when pruned > 0. (3) Config: migration 064_marketdata_warm_ttl seeds stream.warm_ttl_ms (int, 86400000), bounds [0, 604800000] at configServiceImpl.ts:168, plus the bounds-test row, seed test, catalog row and CLAUDE.md row. The D-10 named test and gate steps apply. (4) O-12 citation fix in design.md: GetLatestQuote (:655) and GetLatestQuotes (:685) re-mark via ungated markWarm. markWarmIfServable callers are GetBars :304/:859 and BatchGetLatestPrice :976. The cross-service scenario is anchored on markWarm :685 and asserts only what marketdata can observe. (5) Acceptance-file drift: 383 acceptance.feature on the branch stops at AC-9, so AC-10 (@FR-2, '# Amends 291 @AC-6', Given stream.bar_ingest_backoff_ms=3600000) and AC-11 (cross-service, '# Amends 282 @AC-17') must be added to it before the gate. Promotion is by scenario-promoter only (D-6, R-6). AC-11's Then is limited to marketdata-observable assertions: the symbol is back in the warm set, and the quote served is either fresh or knowingly stale per the staleness resolution below. 'Still valued' is a portfolio outcome and cannot be covered by a marketdata test. (6) NEW staleness gap (O-13, blocking): after a prune the warm poller stops refreshing the symbol's quote. The next read via GetLatestQuote (:655-660) or GetLatestQuotes (:684-697) is a cache hit inside the quotes.latest_lookback_hours window (quoteSince :1194-1195, default 168h) and serves a quote as old as the time since the prune. Today a warm symbol's quote is at most about 30s old. The spec's 'users see no change' claim is therefore false as written. The design must pick one of two paths, and the choice is the operator's. Path (a) is recommended on correctness: markWarm and markWarmIfServable return whether they inserted a new entry, and the quote read paths treat a newly inserted symbol as cold, using the existing cold-fetch and singleflight path. That costs one extra vendor fetch per re-warm, bounded by the prune rate, and closes the same gap after a restart. Path (b) accepts the staleness, documents it in AC-11's Then, in the marketdata CLAUDE.md row and in the spec, and takes operator sign-off. (7) Operator gate, structured as separate lines in context.md. The C-16 sign-off covers (A) the CHANGE to 282 @AC-17 (held symbol stays warm only while a read re-marks it within warm_ttl_ms) and (B) the CHANGE to 291 @AC-6, with the 291 file text unmodified; the label stays CHANGE per P-1. Two operator preferences sit on separate lines so a 'no' does not read as declining the CHANGE: (C) the staleness path, (a) or (b); and (D) the TTL default, 86400000 or 93600000, where a change moves the seed, the code const and the CLAUDE.md row together. If the operator declines A or B, no compliant design exists (R-3 and R-10 locked, feature-325 O-5 bound) and the feature returns to /sdd-story. (8) The D-6 label must not be recorded as superseded until the operator rules on P-1.",
    "open_objections": [
      {
        "text": "O-2 (C-16, blocking): platform @AC-17 @FR-3 @feature-282 @feature-352 gains an age-based exit from the warm set. Recorded as CHANGE per the 352 precedent. Needs the operator's explicit sign-off in context.md (gate line A). The design cannot supply it.",
        "blocking": true
      },
      {
        "text": "O-3 (C-16, blocking): marketdata @AC-6 @FR-5 @characterization @feature-291 gains an age-based exit, declared by 383 AC-10 '# Amends 291 @AC-6'. Recorded as CHANGE, folded into the same operator sign-off (gate line B). The 291 file text stays unmodified (D-6).",
        "blocking": true
      },
      {
        "text": "O-13 (C-11/P-03/C-16, blocking): after a prune the first quote read serves a cached quote as old as the time since the prune. GetLatestQuote (marketdata_service.go:655-660) and GetLatestQuotes (:684-697) re-mark but still serve the cached quote inside quoteSince (:1194-1195, 168h default). The spec's 'users see no change' is false. Needs either path (a), a re-insert is treated as cold using the existing cold-fetch and singleflight path, or path (b), the staleness stated in AC-11, the CLAUDE.md row and the spec with operator sign-off (gate line C).",
        "blocking": true
      },
      {
        "text": "O-14 (C-15, non-blocking): AC-11 as proposed ('still valued') cannot be tested inside marketdata, because portfolio is not an affected service. Limit its Then to marketdata-observable assertions (symbol in the warm set, quote fresh or knowingly stale) and name the covering test step in the impl-spec.",
        "blocking": false
      },
      {
        "text": "O-15 (C-16 process, non-blocking): TTL default (gate line D) must be a separate operator line from the C-16 CHANGE sign-off (lines A and B), so declining 93600000 does not read as declining the CHANGE.",
        "blocking": false
      },
      {
        "text": "O-16 (C-11, non-blocking): unverified that scenario-promoter routes a cross-service 383 scenario to platform.feature. Confirm the routing rule in the promoter or docs/sdd/business-rules/CLAUDE.md before the gate; if it is not automatic, record it as an explicit integration step, never a hand-edit (R-6).",
        "blocking": false
      },
      {
        "text": "O-17 (C-18, non-blocking): name one clock source for markWarm, markWarmIfServable, pruneAndSnapshotWarm(now) and warmSetAt, so AC-2 and AC-6 cannot pass because two clocks differ.",
        "blocking": false
      }
    ],
    "floor_breaches": [],
    "business_rule_changes": [
      {
        "ac_id": "platform @AC-17 @FR-3 @feature-282 @feature-352",
        "kind": "CHANGE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "marketdata @AC-6 @FR-5 @characterization @feature-291",
        "kind": "CHANGE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "marketdata @AC-12 @feature-291",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "marketdata @AC-7 @feature-291",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      }
    ],
    "rejected_alternatives": [
      "Tighten `since` for re-warmed symbols (a per-symbol lookback to a few warm_interval_ms): GetLatestQuotesBatch does not support a per-symbol since, so the code ends up larger than path (a) for the same effect.",
      "Treat the staleness as covered by FR-3 'no error' or AC-3 'carries a quote': those assert only presence, not age, so they cannot stand in for an operator decision.",
      "Round 1-3 rejections R-1 to R-10 remain locked and are not revisited."
    ],
    "open_risks": [
      "Operator may decline the C-16 sign-off for 282 @AC-17 or 291 @AC-6. R-3 and R-10 are locked, so no compliant design exists and the feature returns to /sdd-story.",
      "Staleness path (a) changes the signatures of two writers and adds one cold vendor fetch per re-warm (vendor budget, quotes.batch_timeout_ms), and it touches the read paths slightly; path (b) is cheaper but needs operator acceptance of day-old quotes after a long idle.",
      "The 24h TTL sits on the boundary for the once-daily refresh; 93600000 is offered on its own gate line.",
      "The test migration is wide (36 warmSymbols uses in marketdata_service_test.go plus three other test files); jscpd skips tests, so the grep exit check is the only backstop.",
      "Migration 064 and the config-wiring baseline are unverified until the D-10 gate steps run.",
      "Scenario-promoter routing to platform.feature is unverified.",
      "If the warm poller, bar ingester and classification refresh are all paused, nothing prunes (harmless); document it in the CLAUDE.md row."
    ],
    "constitution_rules_touched": [
      "C-01",
      "C-05",
      "C-08",
      "C-11",
      "C-15",
      "C-16",
      "C-18",
      "P-03",
      "P-06",
      "F-01 (no marketdata schema migration)",
      "F-06 (no pool change)",
      "F-07 (checked, no breach)",
      "PLAT-N1"
    ],
    "rationale": "The mechanism (D-1 to D-10) is unchanged, and nothing settled is contradicted or reopened. The adversary's staleness objection is real and not on the register: read paths re-mark a pruned symbol but still serve a cached quote, so the 'no user-visible change' claim fails. It is recorded as new blocking O-13 and not as a reopen. It needs an operator choice between the cold-on-reinsert path (a) and the documented-staleness path (b). The O-12 citation is corrected to markWarm :685 and closes as answered. The acceptance-file drift (feature file stops at AC-9, debate refers to AC-10) is fixed by adding AC-10 and AC-11 before the gate, so the C-16 sign-off points at real text. The operator gate is restructured into separate lines (A and B for C-16, C staleness, D TTL default) so the preference lines do not read as declining the CHANGE. O-2 and O-3 stay open and blocking, because only the operator can sign C-16. P-1 stays pending with the operator, and the approach already carries the CHANGE label.",
    "register_delta": {
      "new_decisions": [],
      "new_rejected": [
        {
          "text": "Tighten `since` for re-warmed symbols (per-symbol lookback) instead of the cold-on-reinsert path",
          "why": "GetLatestQuotesBatch has no per-symbol since, so the change is larger than path (a) for the same effect."
        },
        {
          "text": "Treat FR-3 'no error' or AC-3 'carries a quote' as covering quote staleness after a prune",
          "why": "Both assert presence only, not age; the staleness needs an explicit path (a) or an operator-signed path (b)."
        }
      ],
      "new_objections": [
        {
          "text": "O-13 (C-11/P-03/C-16, blocking): after a prune the first quote read (GetLatestQuote :655-660, GetLatestQuotes :684-697) serves a cached quote as old as the time since the prune (quoteSince :1194-1195, 168h default), contradicting 'users see no change'. Fix by path (a) cold-on-reinsert or path (b) documented staleness with operator sign-off.",
          "blocking": true
        },
        {
          "text": "O-14 (C-15, non-blocking): AC-11 'still valued' is a portfolio outcome and cannot be tested in marketdata; limit its Then to marketdata-observable assertions and name the covering test step.",
          "blocking": false
        },
        {
          "text": "O-15 (C-16 process, non-blocking): the TTL default must be a separate operator gate line from the C-16 CHANGE sign-off.",
          "blocking": false
        },
        {
          "text": "O-16 (C-11, non-blocking): confirm that scenario-promoter routes a cross-service 383 scenario to platform.feature before the gate; otherwise record an explicit integration step, never a hand-edit.",
          "blocking": false
        },
        {
          "text": "O-17 (C-18, non-blocking): name one clock source for markWarm, markWarmIfServable, pruneAndSnapshotWarm(now) and warmSetAt.",
          "blocking": false
        }
      ],
      "closed_objections": [
        {
          "id": "O-12",
          "how": "Citation corrected: GetLatestQuote :655 and GetLatestQuotes :685 re-mark via ungated markWarm; markWarmIfServable callers are GetBars :304/:859 and BatchGetLatestPrice :976. The cross-service scenario is anchored on markWarm."
        }
      ],
      "reopen_petitions": [],
      "reopened": []
    }
  },
  "floor_breaches": []
}
```

## Session 2026-12-01 — sdd-design

- Phase 0 Recon: recon.md (services: xstockstrat-marketdata, xstockstrat-config; key reuse patterns: `resolveBarIngestBackoff` live `<= 0` = off reader, seed migration 054 template).
- Phase 1 Grilling: 4 rounds (full). Chosen approach: `warmSymbols` as `map[string]time.Time` stamped by `markWarm`/`markWarmIfServable` from one clock; `pruneAndSnapshotWarm(now)` called by the warm poller, bar ingester and classification universe; `stream.warm_ttl_ms` seeded by migration 064 (86400000, bounds [0, 604800000]); a newly inserted symbol is read as cold by the quote paths (path (a)). Rejected: R-1 to R-12 (prune ticker, poller-only prune, held-symbol exemption, parallel map, hand-edited promoted suites, tolerance via stale quotes).
- Constitution rules touched: C-01, C-05, C-08, C-11, C-15, C-16, C-18, P-03, P-06, F-01, F-06, F-07, PLAT-N1. Floor breaches: none.
- OPERATOR DECISIONS (explicit, given by the user at the design gate, 2026-12-01):
  - (A) C-16 sign-off: CHANGE to platform `@AC-17` (282/352): a held symbol stays warm only while a read re-marks it within `stream.warm_ttl_ms`. Signed off.
  - (B) C-16 sign-off: CHANGE to marketdata `@AC-6` (291); the 291 file text stays unmodified, the amendment lives in 383's acceptance.feature and is promoted by scenario-promoter. Signed off.
  - (C) Staleness path (a): `markWarm`/`markWarmIfServable` return whether they inserted a new entry and `GetLatestQuote`/`GetLatestQuotes` treat a newly inserted symbol as cold via the existing cold-fetch plus singleflight path. Path (b) rejected.
  - (D) TTL default 86400000 (24h); bounds [0, 604800000]; `<= 0` turns pruning off. Seed, code const and CLAUDE.md row all use 86400000; 93600000 declined.
  - AC-10 (`# Amends 291 @AC-6`) and AC-11 (`# Amends 282 @AC-17`, Then limited to marketdata-observable assertions) added to acceptance.feature.
- Status: spec-ready → design-approved.

### Open Threads

- Test migration breadth: `warmSetAt` helper across four test files with a grep exit check; zero-time guard test; presence-before-prune assertions (target: /sdd-spec test steps).
- Migration 064 and config-wiring baseline unverified until the final gate step (`check-config-wiring.mjs --final --json` on branch vs merge-base, `git ls-tree` recheck of 064, dry-reviewer).
- O-16: confirm scenario-promoter routes cross-service AC-11 to platform.feature; else an explicit integration step, never a hand-edit (target: /sdd-spec integration step).
- O-17: name the single clock source for the two writers, `pruneAndSnapshotWarm(now)` and `warmSetAt` (target: /sdd-spec state-change step).
- Path (a) adds one cold vendor fetch per re-warm and changes two writer signatures; needs a cold-path-on-reinsert test (target: /sdd-spec read-path step).
- 24h TTL on the once-daily-refresh boundary: accepted by the operator.
- Nothing prunes if poller, bar ingester and classification refresh are all paused (harmless); document in the marketdata CLAUDE.md row.
- Follow-up outside this diff: fold the three off-when-non-positive resolvers onto one helper.

## Session 2026-12-01 — sdd-spec

- Generated implementation-spec.md with 10 steps. Status → implementation-ready.
- Atomic units: Steps 1-3 (seed 064 + reader/type change + test migration), Steps 4-5 (path (a) cold read + seeding existing cache-hit tests). Steps 6-7 config bounds/seed test, 8 catalog row, 9 docs, 10 final gate (D-10).
- Key codebase findings:
  - Migration 064 is free on origin/main-dev (last is 063_analysis_evaluation_keys); the allocator does not cover migration numbers, Step 10 re-verifies.
  - O-17 clock source named: `time.Now()` at markWarm, markWarmIfServable and the three `pruneAndSnapshotWarm(time.Now())` callers; tests seed via `warmSetAt(now.Add(-d), ...)`. No injectable field.
  - `classificationUniverse` gains a ctx parameter (log needs it); three test call sites in classification_service_test.go change.
  - New file `warm_ttl.go` needs a `scripts/config-wiring.json` receivers entry (`warm_ttl.go:cfg` -> marketdata) or its read is unattributed.
  - Adding migration 064 makes `check-config-wiring` report STALE-STORED until `scripts/config-wiring-stored.json` is regenerated; the generator needs a scratch Postgres plus `migrate` (`migrate` was not on PATH when spec was written). Step 10 treats this as an operator checkpoint; CI job config-wiring-stored is the authority.
  - `scripts/config-heal/catalog.tsv` has no rows for the post-041 marketdata keys (042/054/317); design still requires a row, so Step 8 keeps it conditional on Step 10 showing no finding.
  - Path (a) cost beyond the design text: every first read of any symbol after a restart is also cold, so four existing GetLatestQuotes cache-hit tests (marketdata_service_test.go ~:4114, :4232, :4532, :4596) must seed warm entries (Step 5). The singular GetLatestQuote has no singleflight; "cold" there means the existing live-fetch fallback.
  - Surfaced for impl-review: design mandates a bool return on markWarmIfServable, but no caller (GetBars, GetBarsBatch, BatchGetLatestPrice) consumes it.
  - O-16: scenario-promoter routes cross-service contracts to platform.feature (agents/scenario-promoter.md:31,40-41); routing is done by /sdd-execute at integration, no spec step.

## Session 2026-12-01 — sdd-review impl-spec (advisory)

- Result: 0 failures, 8 warnings (advisory, lifecycle unchanged; overlap WARN at file level only, no FAIL).
- Addressed in implementation-spec.md:
  - Steps 3 and 5: explicit CI coverage gate added to Verification (`awk` check for marketdata `coverage_threshold: 40` from the `ci.yml` matrix); prose "trivially met" replaced with the stated value.
  - Step 3: added `TestResolveWarmTTL_SeededValue` pinning that the seeded value (86400000) and the code default resolve identically; the seed itself is pinned by Step 7 `SEEDED`. No Go test reads the migration file.
- Still open (carried into /sdd-execute):
  - [ ] Step 10: `scripts/config-wiring-stored.json` regeneration needs `migrate` plus a scratch Postgres; until then `STALE-STORED` fails on the branch. Operator checkpoint; CI `config-wiring-stored` is the authority.
  - [ ] Step 10: migration 064 free on main-dev only; other open branches re-checked at the gate before merge.
  - [ ] Step 8: catalog row conditional on Step 10 findings (no rows exist for newer marketdata keys).
  - [ ] Step 4/5: path (a) makes every first read after a restart cold (one extra vendor fetch per symbol); operator-approved, documented in Step 9.
  - [ ] C-18: the bool return of `markWarmIfServable` has no consumer (follows design Chosen Approach 3); recorded trade-off.
  - [ ] Overlap: `marketdata_service_test.go` is also edited by 320-fix-vendor-key-in-url (disjoint regions); expect a textual rebase at merge, no merge-order entry needed.
  - [ ] Steps 2 and 3 touch 5 and 6 files; tolerated as atomic units.

## Session 2026-12-01 — sdd-execute (sequential)

- Branch sync: merged `origin/main-dev` into `feature/marketdata-warm-set-ttl-prune`; the five add/add conflicts were all in 383's own directory (the sync-PR draft copies) and kept the branch side; `ledger-guard` clean.
- Tooling setup (steps 1-10): Go 1.27.0 ✓ (toolchain download) · golangci-lint ⬇ v2.14.0 into `/root/go/bin` (the host's v2.5.0 was built with go1.25 and refuses go1.27 modules; `PATH` puts v2.14.0 first) · pnpm 9.15.9 ✓ + `pnpm install --frozen-lockfile --filter xstockstrat-config...` ⬇ · no database.
- TDD (P-06/C-08), Unit A (Steps 1-3): RED = the new/migrated tests fail to build on the pre-implementation tree (`marketdata_service_test.go` seeds `map[string]time.Time` into a `map[string]struct{}` field; `markWarmIfServable` returns 1 value; `classificationUniverse` takes no ctx; log `/tmp/red383.log`). GREEN = `go test ./... -race -count=1` all packages ok, total coverage 87.6% (CI gate 40), `golangci-lint run` 0 issues, 13 new tests pass (`TestPruneWarm_AC1..AC10`, log pin, writers, resolver table, seeded-value pin), no `struct{}` warm-set seed remains, `warmSetAt` declared once.
- Config-wiring gate (step-time): `PENDING: .../warm_ttl.go:stream.warm_ttl_ms:read-unseeded` — expected until Step 10 regenerates the stored baseline; non-blocking at step time.

### Step 1 — migration: seed `marketdata` `stream.warm_ttl_ms` (config 064) [done]
- Offline check only: both files exist, two rows (staging, production), relative key only (grep for the prefixed key = 0), down restricts by namespace, key, environment, `user_id IS NULL`, `updated_by` and `value_data`.
- Files modified: `services/xstockstrat-config/migrations/064_marketdata_warm_ttl.{up,down}.sql`
- Deviations: none (TDD: N/A)

### Step 2 — service: warm-set TTL core in `xstockstrat-marketdata` [done]
- `warmSymbols` is now `map[string]time.Time`; `markWarm`/`markWarmIfServable` stamp `time.Now()` and report new insertions; `pruneAndSnapshotWarm(now)` + `resolveWarmTTL`; the poller, bar ingester and `classificationUniverse(ctx)` prune and log only when `pruned > 0`. `scripts/config-wiring.json` receiver entry added.
- Files modified: `services/xstockstrat-marketdata/internal/service/{warm_ttl,marketdata_service,asset_servability,classification_service}.go`, `scripts/config-wiring.json`
- Deviations: none

### Step 3 — test: warm-set TTL core, `warmSetAt` migration, log and 291 composition pins [done]
- `delisting_test.go` needed no change (its `markWarm` calls are statements). AC-10 composes the 291 `@AC-12` pin: a hold survives a prune and a list holding only the held symbol.
- Files modified: `services/xstockstrat-marketdata/internal/service/{warm_ttl_test,marketdata_service_test,bar_hold_test,asset_servability_test,classification_service_test}.go`
- Deviations: none

- TDD (P-06/C-08), Unit B (Steps 4-5): RED on the tree without Step 4 — `TestGetLatestQuote_AC3_PrunedSymbolReadsColdAndRewarms` panics on the nil `repo` (the cache is read for a re-warmed symbol), `TestGetLatestQuotes_AC11_RewarmedSymbolServedFresh` fails "served ask = 1, want the fresh 2.2 and not the stale cached 1.0", `TestGetLatestQuote_CacheReadGuardedByNewlyWarm` fails the source pin (log `/tmp/red383b.log`). GREEN after Step 4: `go test ./... -race -count=1` all ok, coverage 87.6% (gate 40), `golangci-lint run` 0 issues (one goimports grouping fix on the step's own new test imports).

### Step 4 — service: a newly inserted warm symbol is read cold (`GetLatestQuote`, `GetLatestQuotes`) [done]
- `GetLatestQuote` reads the cache only when `markWarm` did not newly insert; `GetLatestQuotes` drops newly inserted symbols from the batch hits so the existing singleflight cold fetch handles them (path (a)).
- Files modified: `services/xstockstrat-marketdata/internal/service/marketdata_service.go`
- Deviations: none

### Step 5 — test: re-warmed symbol takes the cold path; seed existing cache-hit tests [done]
- Seeded exactly the four listed cache-hit tests (`AC2_WindowedWarmRead`, `AC8_PartialOnColdFailure`, the mark-lookup-failure table, `MarkDoesNotMutateSharedQuotes`); no other existing test turned red. Added `AC-3`, `AC-11`, the already-warm control (second read, no new fetch) and the `!newlyWarm` source pin.
- Files modified: `services/xstockstrat-marketdata/internal/service/warm_ttl_test.go`, `services/xstockstrat-marketdata/internal/service/marketdata_service_test.go`
- Deviations: none

### Step 6 — service: `SetConfig` bounds for `marketdata.stream.warm_ttl_ms` [done]
- Added `'marketdata.stream.warm_ttl_ms': { minValue: 0, maxValue: 604800000 }` after the bar-ingest back-off entry with a 2-line comment. `pnpm run lint` 0 errors (303 pre-existing warnings), `pnpm run build` ok.
- TDD (P-06/C-08, with Step 7): RED on the unbounded registry — `rejects marketdata/stream.warm_ttl_ms just outside [0, 604800000] and writes nothing` failed (1 of 92 in `setConfigScalarBounds.test.ts`; log `/tmp/red383c.log`); GREEN after: `pnpm run test:coverage` 486/486 pass, coverage 94.38% lines (gate 40).
- Files modified: `services/xstockstrat-config/src/grpc/configServiceImpl.ts`
- Deviations: none

### Step 7 — test: bounds row, AC-9 short-TTL write, and seed-migration test [done]
- Bounds row + feature-number comment added to `setConfigScalarBounds.test.ts` (the loop gives AC-8: accept at 0/604800000, reject -1/604800001, plus the prefixed-form refusal); new `accepts a warm TTL shorter than the poll interval (1000 ms)` (AC-9). New `warmTtlSeedMigration.test.ts` (5 tests, modelled on the bars-miss seed test, `SEEDED = 86400000`) is green on its own against Step 1's migration.
- Note: the AC-9 write and the at-bounds accepts pass with or without Step 6 (an unbounded key accepts them), so only the reject cases carry the RED; AC-9 is a guard.
- Files modified: `services/xstockstrat-config/src/__tests__/setConfigScalarBounds.test.ts`, `services/xstockstrat-config/src/__tests__/warmTtlSeedMigration.test.ts`
- Deviations: none

### Step 8 — config: reader-catalog row for `marketdata.stream.warm_ttl_ms` [done]
- Appended the `marketdata.stream.warm_ttl_ms` row after `warm_interval_ms` in `scripts/config-heal/catalog.tsv` (10 tab fields, default 86400000, reader `warm_ttl.go:resolveWarmTTL`). `--final --json` result lines are identical with and without the row: the row adds no finding.
- Files modified: `scripts/config-heal/catalog.tsv`
- Deviations: Verification line 3 cannot pass until the stored baseline is regenerated (needs a DB) — see Deviation Log, operator-approved follow-up. **Open thread:** operator regenerates `scripts/config-wiring-stored.json` before merge (target: pre-merge, owner: operator).

### Step 9 — docs: marketdata CLAUDE.md row, config-governance log, findings row [done]
- Added the `stream.warm_ttl_ms` row (after `stream.bar_ingest_backoff_ms`) to `services/xstockstrat-marketdata/CLAUDE.md` including the path (a) cold-read cost and the all-loops-paused note; a `### feature 383` section before feature 293 in `docs/patterns/config-governance.md`; marked the "warm set only grows" findings row resolved by feature 383 (row kept, cost figures kept). The findings row is at line 29, not 30 as the spec cited. `markdownlint-cli2` (CI config) 0 errors on the touched CLAUDE.md.
- Files modified: `services/xstockstrat-marketdata/CLAUDE.md`, `docs/patterns/config-governance.md`, `services/xstockstrat-marketdata/docs/context-constitution-findings.md`
- Deviations: none (TDD: N/A)
- Follow-up recorded (R-8, not this diff): fold `resolveWarmTTL`, `resolveBarIngestBackoff` and `resolveBarsMissBackoff` onto one helper.

### Step 10 — test: final gate [blocked]
- Done: (1) migration 064 re-verified — only this branch has `064_*`, none on `origin/main-dev` or any other remote branch; (2) `check-config-wiring --final --json`, branch vs merge-base `a47de0e9` exported to a scratch dir: the only delta is `STALE-STORED` and `warm_ttl.go:stream.warm_ttl_ms:read-unseeded` (both `fail`, both baseline-dependent; the two `readers-disagree` REPORTED lines are unchanged on both sides); (4) `pnpm run test:coverage` in `xstockstrat-config` 486/486, `scripts/migration-assertions/config-*.sql` has no absolute whole-table `config_values` count; (5) `dry-reviewer`: no blocking findings; (6) D-4 exit check (no `struct{}` warm seed) and `go test ./... -race -count=1` green.
- **Not done: instruction 3** (regenerate `scripts/config-wiring-stored.json`) — needs a scratch Postgres + `migrate`. Blocks the `code-completed` flip and the integration PR. Operator command: `DATABASE_URL=<scratch pg> python3 scripts/config-wiring-stored.py scripts/config-wiring-stored.json`; expected diff: new `inputs_sha256` and exactly two rows (`stream.warm_ttl_ms`, `064_marketdata_warm_ttl.up.sql`, staging + production, default `86400000`); commit it to the feature branch.
- `dry-reviewer` advisories (carried, nothing edited because the files are outside Step 10's `**Files**`, F-08): (a) `inWarmSet` in `warm_ttl_test.go:25-30` duplicates `isWarm` (`asset_servability_test.go:87-92`) — delete and use `isWarm`; (b) the literal `86400000` repeats in `warm_ttl_test.go` where `defaultWarmTTLMs`/`warmTTL24h` exist (the seed-pin test at `:302` must keep the literal); (c) low-confidence: `warmSnapshot()` now has no non-test caller. Open Threads: (a)-(c) have no target step until the operator chooses to fold them into a follow-up commit.
- Files modified: none (gate step)
- Deviations: baseline regeneration (Deviation Log, Step 10)

## Session 2026-12-01 — sdd-execute (sequential)
**Steps this session**: 1-9 done, 10 blocked (gate run; baseline regeneration pending the operator)
**Progress**: 9 done / 10 total
**Stopped at**: Step 10 (blocker: `scripts/config-wiring-stored.json` needs regenerating with a scratch Postgres; blocks the `code-completed` flip and the integration PR, F-09)
**Next**: operator regenerates and commits the baseline to `feature/marketdata-warm-set-ttl-prune`, then `/sdd-execute marketdata-warm-set-ttl-prune sequential` (re-runs Step 10's gate, flips `code-completed`, promotes AC-10/AC-11, opens the integration PR)

## Follow-up 2026-12-01 — dry-reviewer advisories (quick design round, not an SDD step)
- User asked to resolve the Step 10 `dry-reviewer` advisories here, with one quick proposer + adversary round and no full SDD pipeline. Verdict APPROVE WITH CHANGES; register untouched (D-1/R-4 keep `warmSnapshot`).
- (a) `inWarmSet` deleted; its call sites use the existing `isWarm`. (b) The literal `86400000` in `warm_ttl_test.go` is `warmTTL24h.Milliseconds()` on the 10 configure-only lines; the literal stays only in the seed-pin test (`TestResolveWarmTTL`'s "seeded value" case and `TestResolveWarmTTL_SeededValue`). (c) `warmSnapshot()` kept (pure, non-pruning reader tests rely on for presence-before-prune); its doc comment now states that constraint in one line.
- Adversary O-18 adopted: the feature-140 guard `TestMarkWarmFeedsIngestSet` now reads `pruneAndSnapshotWarm(time.Now())` (the real ingest read) and its comment says so. O-19: the replacement comment is a constraint, not history.
- Files modified: `services/xstockstrat-marketdata/internal/service/{warm_ttl_test.go, marketdata_service_test.go, marketdata_service.go (comment only)}`; no implementation-spec step body edited.
- Verified: `go test ./... -race -count=1` ok, `golangci-lint` 0 issues, D-4 grep clean, `grep inWarmSet` = 0.
- Open Threads from Step 10 advisories (a)-(c): resolved here. Step 10 itself stays blocked on the operator's baseline regeneration.
