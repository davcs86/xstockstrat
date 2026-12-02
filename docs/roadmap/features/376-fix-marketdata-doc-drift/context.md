# Context: fix-marketdata-doc-drift  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (3), fails.md (1) — see the 2026-12-02 entries keyed `fix-marketdata-doc-drift`.
**Scenario promotion (C-16)**: All 3 `@AC-*` are DUP in services/xstockstrat-marketdata/acceptance/fix-marketdata-doc-drift.feature (`@feature-376`). No writes.
**Pruned artifacts**: product-spec.md, recon.md, debate.md, design.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/376-fix-marketdata-doc-drift/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: `2026-10-19-marketdata-claude-md-drift-defect` (`git show a47de0e9:docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md`).
**Open threads**: services/xstockstrat-marketdata/docs/context-constitution-findings.md:69 still links the pruned report (delete the row or convert it to the `:68` pruned form), and the stale CAGG/compression pointer at services/xstockstrat-marketdata/CLAUDE.md:4 needs a /context-constitution refresh. A MARKETDATA-1 caveat (legacy `1m`/'' timeframe rows are never rewritten) and a PLAT symbol-not-line citation norm are routed to /context-constitution.

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

**What (in hindsight)**: This SEV-3 docs-only fix closed defect report `2026-10-19-marketdata-claude-md-drift-defect`. When it was triaged on 2026-11-30, only one of the report's three items was still open: the `'1m','5m','1h','1d'` inline comment on `ohlcv.timeframe` in applied migration 001. The other two (the handler Connect-RPC comment and the bare-line `fundamentalsEnabled` cite) had already been fixed by the unrelated commit `adf411c3` (#1504), so this feature only guards them (@AC-2 and @AC-3) (product-spec@a47de0e9:23-31). What shipped:
- The migration is untouched.
- A "superseded" note was added to the service `CLAUDE.md` § Timeframe vocabulary.
- The findings row was moved to a dated § Resolved bullet.
- The report closes by derivation at launch.

Launched 2026-12-01 via PR #1674 (feature.md:25).

**Why (irrecoverable rationale)**:
- **Leave-and-record, not a fix in place.** F-01 and `check-migration-order.py` reject any modified applied up-file, even a comment-only edit, so the drift can only be recorded somewhere else (product-spec@a47de0e9:47-50,107-111).
- **Where the note lives.** It goes in CLAUDE.md, not the MARKETDATA-1 row: agents read CLAUDE.md first, and the paragraph already states the stored set (recon@a47de0e9:45-46; R-3).
- **Wording.** The note says "not part of the stored set / no current write path produces them", never "removed" or "not stored":
  - Migration 003 deliberately counts legacy `1m` and `''` rows and never rewrites them.
  - "removed" would contradict durable platform.feature @AC-3 (deprecated enum values stay defined).
  - Source: D-2, R-4 (debate@a47de0e9:22,44); recon@a47de0e9:63-66.
- **Design depth was raised from skip to quick** only because of the applied-migration fork. In practice it ran a full 4 rounds (context.md 2026-11-30 /sdd-triage; debate@a47de0e9:5).
- **Operator rulings (2026-11-30):**
  - (1) Standing authorization to auto-approve the design gate (rounds ≥2, no Floor breach, no blocking objection). Every impl-spec review warning must be addressed or recorded as an Open Thread (context.md OPERATOR DECISIONS).
  - (2) REOPEN D-4 → D-9. Close-out is verification only. No `.status` write and no deletion of the findings report row, because a report triaged with `ref: feature:376` is derived-resolved at `launched` and never re-stamped. ALL-DONE 2.6 excludes it (debate@a47de0e9:29,67).
  - (3) REOPEN D-5 → D-13. The § Resolved bullet carries the execute-day UTC date, not a pre-fixed `2026-11-30` literal. Its check is self-anchored and stateless (debate@a47de0e9:33,68).

**Rejected alternatives & why**:
- Edit migration 001's comment in place — lost because F-01 and the CI gate reject any modified applied up-file (R-1, debate@a47de0e9:41).
- A new `COMMENT ON COLUMN` migration — lost because a schema-metadata change that needs DBA approval is out of proportion for a SEV-3 doc fix (R-2, :42).
- Put the note in the MARKETDATA-1 Why/Evidence cell — lost because that cell is read less often, and the note would dilute a binding writer/reader-spelling rule (R-3, :43).
- Bump the findings `Last refreshed` stamp (recon's own suggestion, recon@a47de0e9:54) — lost because the stamp certifies a full `/context-constitution` re-verification of every open row. The feature-323 bullet set the precedent of leaving it alone (R-5, :45).
- Narrow the report row in place ("fixed by 376; pending launch") — lost because it is a second edit to a row the archiver prunes anyway. The D-12 clause in the bullet gives the same clarity (R-6, :46).
- Keep row :12 with a "resolved, see § Resolved" marker to match @AC-1's original wording — lost because it breaks the findings file's delete-on-resolve convention. @AC-1 was rewritten instead (R-7, :47).
- Store EXEC_DATE in context.md as a later pass input — lost because it creates a cross-file stateful dependency with a second parallel rule (R-8, :48).
- Derive the bullet date with `git log -1 --format=%cs` on the findings file — lost because any later unrelated edit changes the result (R-9, :49).
- Close-out check (ii) as a negative grep on `implements both` only — lost because it lets "implements the Connect-RPC service" through (context.md round-3 rejected list).
- Compare the unchanged lines by line number — lost because deleting :12 shifts every later line (context.md round 3).

**Scars & gotchas (build-time)**:
- **Recon proposed a self-defeating check.** It suggested a § Resolved bullet titled "Migration 001 column comment …" (recon@a47de0e9:52) while the pass check was "0 hits for that phrase". D-7 bounded the grep to `^## Documentation that lies`..`^## Latent bugs` and banned that phrase, and D-14 also banned the old "Lists removed 1m/5m" row text, in the bullet title.
- **Never grep the action text "Fix the comment".** The sibling NewWatcher row (:13) carries the same text (D-5, debate@a47de0e9:25).
- **Real findings headings carry suffixes**, so section bounds must be prefix matches (D-14).
- **The FR-1 and sidecar diffs originally compared against moving `origin/main-dev`.** The impl-spec review changed them to the fork point `git merge-base HEAD origin/main-dev`, so a later main-dev migration does not cause a false failure (context.md 2026-11-30 sdd-review impl-spec).
- **The `*bullet date = today (UTC)` check fails by design** on any re-run outside the execute step. The durable date check is `≥ 2026-11-30` (implementation-spec@a47de0e9:224-227).
- **The first C-16 promotion plan was built from the stale main-dev triage copy of acceptance.feature** (1 scenario). The operator approved a corrected 3-scenario plan built from the feature branch (context.md:416-513).
- **The discovery digest said the findings file had "no resolved format".** The § Resolved section *is* the format (recon@a47de0e9:53).

**Permanent deviations (shipped contradicts design)**:
- Design said the pass check is `git diff --exit-code origin/main-dev -- …/migrations/` and the `.status` sidecar (design@a47de0e9:43,49). What shipped diffs against the fork point (`git merge-base HEAD origin/main-dev`), because `origin/main-dev` moves (context.md 2026-11-30 sdd-review impl-spec). The guarded invariant is the same. The shipped docs themselves match the design. Execute logged "Deviations: none".

**Cross-feature signal**:
- **Promotion-plan-from-main-dev recurrence.** This is the third occurrence: 252 (fails.md:3280), 359 (fails.md:4237), and now 376. It is a candidate for a binding rule.
- **Most of the debate was spent on closure mechanics, not the doc content.** All 4 rounds and both operator REOPENs concerned sidecar and closure mechanics and the date literal. The defect-sidecar contract (`.claude/skills/sdd-qa/reference/defect-filing.md:41,45-47`) was not consulted in round 1. This is the same shape as 310 (fails.md:4326).
- **Line-number drift touched peer 377 too.** Peer 377 (same batch) also re-anchored marketdata doc line numbers (377 implementation-spec.md:111-117).

**Deferred follow-ons**:
- `services/xstockstrat-marketdata/CLAUDE.md:4` still says "defects (fictional CAGG/compression docs)". That item was resolved 2026-08-27. The line is generated between context-forge markers, so fix it via `/context-constitution`, not by hand (D-8). I verified it is still present.
- Applied migration 001 still shows `1m`/`5m` to anyone who reads it directly. This residual drift is accepted under F-01 (design@a47de0e9:67).

**Failure post-mortem**: n/a

#### Unresolved operational follow-ups

**Substantive**
- `services/xstockstrat-marketdata/docs/context-constitution-findings.md:69` links `docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md`. That link dangles once the report is pruned. Per D-9, this row is pruned after launch.
  - Delete the row (the file's "stays until resolved" rule, :64), or convert it to the `:68` form: `(pruned <date>; git show <sha>:docs/reports/…)`.
  - The `:58` bullet's "closes by derivation when feature 376 launches" clause is now satisfied and needs no edit.
- The stale CAGG/compression pointer at `services/xstockstrat-marketdata/CLAUDE.md:4` needs a `/context-constitution` refresh. Nothing else tracks it.

**Low-weight**
- `docs/roadmap/features/376-fix-marketdata-doc-drift/feature.md:30-35` links the doomed product-spec, recon, debate, design and impl-spec. The archiver should rewrite the Artifacts list. Its "Next Action" (:56) is also stale.
- `docs/roadmap/features/377-fix-edgar-fundamentals-have/implementation-spec.md:114-117` describes 376's product spec in prose only, with no path link. It is harmless.
- `check-config-wiring --final` printed 2 pre-existing `REPORTED:` lines: analysis `fundamentals.provider` and trading `trading_state` readers-disagree (context.md step 1). Neither is owned here, and I did not verify that either is tracked elsewhere.
- Live behaviour: none to verify (docs-only).

#### Ledger candidates
### insights.md
- [NEW] design
  - Pattern: A § Resolved / audit record dated "the day the fix lands" must not be checked against a date literal fixed at design time, because execute can run on a later day. Date it with `date -u` at edit time, and make the check self-anchored. Exactly one bullet in the section matches the date regex plus the unique feature tokens, the date is ≥ the floor, and it equals `date -u` only inside the executing step. Rejected: storing the date as a pass input (stateful, two rules), and `git log %cs` (moves on unrelated edits).
  - Evidence: `docs/roadmap/features/376-fix-marketdata-doc-drift/debate.md@a47de0e9:33,48-49,68`; `implementation-spec.md@a47de0e9:193-206,224-227`.
  - Rule it implies: Verification checks for dated records use a floor plus an in-step equality, never a design-time date literal or stored state.
- [NEW] design
  - Pattern: When a fix moves a row from a findings table to a "Resolved" bullet, a "0 hits" check for the row text is self-defeating if the new bullet reuses that text. The same applies to action text shared by sibling rows (e.g. "Fix the comment"). Bound the grep to the source section with prefix-matched headings, and forbid the new record from reusing the row title.
  - Evidence: `recon.md@a47de0e9:52` (proposed reuse); `debate.md@a47de0e9:25,27,34` (D-5/D-7/D-14).
  - Rule it implies: Text-absence checks are section-bounded and anchored on unique row text, and the replacement record must not contain it.
- [NEW] design
  - Pattern: A stale comment inside an applied migration is resolved by leave-and-record. Add a "historical and superseded, kept because of F-01" note to the paragraph agents read first (the service CLAUDE.md), worded against durable rules ("not part of the stored set", not "removed"). This is better than a `COMMENT ON` migration (needs DBA approval, out of proportion) or a note in a constitution cell (read less, dilutes a binding rule).
  - Evidence: `debate.md@a47de0e9:21-22,41-44`; shipped `services/xstockstrat-marketdata/CLAUDE.md:17`.
  - Rule it implies: Applied-migration comment drift is recorded in the service CLAUDE.md, never edited (reinforces F-01; no new ID).

### fails.md
- [DUP:docs/roadmap/ledger/fails.md:4237] assumption — The C-16 promotion plan was built from the stale main-dev triage copy of acceptance.feature (1 scenario instead of the branch's 3), and the operator issued a corrected plan (context.md:455-513). This is the third occurrence after fails.md:3280 (252) and :4237 (359), so I propose promoting it to a binding Constitution rule: the scenario-promoter reads `git show origin/feature/<slug>:…/acceptance.feature` and checks the @AC count.
- [DUP:docs/roadmap/ledger/fails.md:4326] assumption — Round-1 D-4 planned a manual sidecar flip to `resolved` plus deletion of the findings report row during execute, without opening the sidecar contract. It was caught in round 2 and overruled by the operator (D-9). Refinement worth noting, not a new entry: a report already `triaged` with `ref: feature:<this>` is derived-resolved at launch and never re-stamped. The flip-in-same-PR rule (fails.md:3969) applies only to reports *not* triaged to the fixing feature.
- [DUP:docs/roadmap/ledger/fails.md:2243] assumption — The report bundled three items (feature-174 NARROW trap). Handled by the close-out "stop and narrow if (ii)/(iii) regress" rule.

#### Reports
- `docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md` (sidecar `triaged`, `ref: feature:376-fix-marketdata-doc-drift`; derived-resolved at launch 2026-12-01).
  - Ledger candidate, one lesson only:
    - [NEW] fails.md — assumption
      - Mistake: A durable doc (the service CLAUDE.md config table) cited code by bare line number (`marketdata_service.go:1143`). It drifted as the file grew: the function was at 1638 when reported and at 2041 at fix time. The same report also showed that 2 of its 3 bundled items had been silently fixed by an unrelated commit (#1504) before triage, so triage spent effort re-verifying stale claims.
      - Evidence: `git show a47de0e9:docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md` lines 16-18,36-40; `implementation-spec.md@a47de0e9:108-110`; guarded by `services/xstockstrat-marketdata/acceptance/fix-marketdata-doc-drift.feature:27-32`.
      - Rule it implies: Durable docs (CLAUDE.md, patterns, constitution) cite code as `path#Symbol`, never `path:NNN`. This is distinct from insights.md:5016 and fails.md:1292/1298/2293, which concern transient spec anchors. Candidate PLAT norm.
  - Excluded: the observed text, the repro and the evidence lines (all in git at a47de0e9 and in the fix diffs), and the root-cause hypothesis (features 053/080/143 and the HTTP-port removal are named in CLAUDE.md:17 and the CHANGELOG).

#### Runtime-invariant discoveries (route OUT → /context-constitution)
- MARKETDATA-1 (`services/xstockstrat-marketdata/docs/context-constitution.md:15`) has no clause saying `marketdata.ohlcv.timeframe` is not fully canonical. Migration 003 counts legacy `1m` and `''` rows and never rewrites them (`migrations/003_canonicalize_ohlcv_timeframe.up.sql` header). That fact is now only in CLAUDE.md:17. Candidate: a reader-side caveat on MARKETDATA-1.
- Refresh the generated pointer at `services/xstockstrat-marketdata/CLAUDE.md:4` (stale "fictional CAGG/compression docs").
- Candidate PLAT-N norm: durable docs cite code by symbol, never line number (see the Reports lesson).

#### Excluded
- FR-1…FR-5, Consumer Surface, Fix Scope and Out of Scope → product-spec (recoverable in git); the shipped CLAUDE.md:17 and findings:58 carry the outcome.
- The full 16-check bash verification block and the 7 numbered instructions → implementation-spec / git history at a47de0e9.
- Exact note and bullet text → shipped in `services/xstockstrat-marketdata/CLAUDE.md:17` and `docs/context-constitution-findings.md:58`.
- The codebase map and line anchors (migration 001:11, ToCanonical timeframe.go:16, handler :18-21, fmp row :66, fundamentalsEnabled :2041) → code.
- The full round-by-round register (D-1…D-14, O-1…O-5, P-1/P-2) and the two `sdd-batch-design-state` JSON blocks → only rationale and rejected branches kept above.
- Scenario-recon coverage caveats (32 of 35 suites checked by grep) and the C-16 PRESERVE list → durable suites unchanged.
- The status timeline and the batch setup SHAs (7233c52, df77b2c, e669c23e0) → feature.md and git.

#### Scenario promotion plan
Source @AC tag lines: 3 (`acceptance.feature:5`, `:15`, `:22`).
- @AC-1 — DUP: @feature-376 at `services/xstockstrat-marketdata/acceptance/fix-marketdata-doc-drift.feature:10` (body verbatim, :11-18).
- @AC-2 — DUP: @feature-376 at `services/xstockstrat-marketdata/acceptance/fix-marketdata-doc-drift.feature:20` (body verbatim, :21-25).
- @AC-3 — DUP: @feature-376 at `services/xstockstrat-marketdata/acceptance/fix-marketdata-doc-drift.feature:27` (body verbatim, :28-32).
- NEW: none. STALE: none. The suite header cites the feature dir, not the report.

#### Self-verify
I re-read product-spec, recon, debate, design and implementation-spec against the synthesis and added:
- The R-5 origin (recon itself proposed the `Last refreshed` bump) and the recon "no resolved format" digest miss, both under Scars.
- The two close-out rejected branches from the round-3 context block (`implements both`-only grep; line-number comparisons).
- The 377 cross-reference and the `feature.md:30-35,56` dangling links under Low-weight.
- The `fails.md:3969` scope refinement on the sidecar DUP.

Nothing else irrecoverable remains in the doomed files. Borderline items deliberately left out:
- recon's PRESERVE wording guide is echoed in the durable platform.feature @AC-3 and the shipped note.
- The UTC-midnight straddle risk is moot now that execute is done.
#### Verify round 1 folds
- Rejected: a case-sensitive wording grep — `Removed` or `Not stored` would slip past R-4; D-11 uses `grep -ciE` (context.md@a47de0e9:243; debate.md@a47de0e9:31; design.md@a47de0e9:22). The wording insight's check is case-insensitive.
- Concrete harm behind D-9: stamping the sidecar `resolved` before merge would leave the report claiming `resolved` with no fix on main-dev, and `/sdd-archiver` could then prune it even if the PR were reverted (context.md@a47de0e9:67,108). Refines the fails.md:4326 DUP.
- The first (stale) C-16 promotion plan flagged its own risk ("read from the local working tree, not via git show … confirm the branch copy matches", context.md@a47de0e9:449) and was still presented to the operator — a self-flagged warning was not enough, which strengthens the case for a binding rule (fails.md:4237 DUP, third recurrence).
- fails.md:2243 is tagged scope-creep in the ledger, not assumption.
