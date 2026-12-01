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
