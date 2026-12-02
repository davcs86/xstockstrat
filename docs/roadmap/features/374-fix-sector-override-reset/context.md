# Context: fix-sector-override-reset  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (2), fails.md (1) — see the 2026-12-02 entries keyed `fix-sector-override-reset`.
**Scenario promotion (C-16)**: All 7 `@AC-*` are DUP in services/xstockstrat-analysis/acceptance/fix-sector-override-reset.feature (`@feature-374`). No writes.
**Pruned artifacts**: product-spec.md, recon.md, debate.md, design.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/374-fix-sector-override-reset/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: `2026-11-30-analysis-sector-override-reset-to-default-defect` (`git show a47de0e9:docs/reports/2026-11-30-analysis-sector-override-reset-to-default-defect.md`).
**Open threads**: Owners of live strategies with overrides should review positions opened on pre-fix (wrong-param) entry alerts, since no matching exit may fire; completion is unrecorded and the shipped upgrade note (sector-overrides.md:25-27) omits the instruction. Leftover cooldown blocks should self-heal by about 2026-12-31, and neither the required dev smoke test nor a post-launch production check is recorded.

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

**What (in hindsight)**: Live-loop alerts for strategies with feature-217 per-sector overrides were computed with each override's `default_value`, not the value for the symbol's current sector. `apply_sector` returned a copy that still carried `sector_param_overrides`, and the evaluator's `sector_by_bar=None` branch resolved them again to the default bucket. The fix is one line at the producer (`apply_sector` clears the overrides on its copy). Only the live loop's alerts changed. Readiness and opportunities were already correct. The fix also covered 369's unmerged evaluation job without any change on 369's branch (369 merged main-dev forward with no conflicts: 369 context.md:602).

**Why (irrecoverable rationale, incl. operator rulings)**:
- **The defect report overstated the scope.** Recon measured each path separately. The decision path (`evaluate`/`evaluate_with_series`, `sector_by_bar=None`) after `apply_sector` gave 14.0, the default. `evaluate_conditions_traced` gave 10.0, the sector value. All six servicer `_sector_definition` callers use the traced path, which never reads the overrides, so only the live loop was buggy (context.md 2026-11-30T07:40Z; recon.md@a47de0e9:56-57; debate.md@a47de0e9:25). The report was deliberately left as written, as a point-in-time record. The product spec was corrected instead: FR-2 became a regression guard.
- **Why the fix was made safe to ship.** These were verified unaffected before approval: the live loop reads `has_overrides` only before the apply. Fingerprints come from the stored `definition_json`, never the applied copy, so ANALYSIS-3 is untouched. The servicer sector cache stores the sector number, not the copy. Live-loop warm-up is sized on the original definition. No materialized readiness or opportunity row was ever computed through the buggy path, so nothing needed invalidating (debate.md@a47de0e9:49-50,57; design.md@a47de0e9:41-46).
- **The old pinned assertion was dropped on purpose.** `tests/test_sector_params.py:225` (`apply_sector(live, ENERGY) is not live`) pinned the internal shape of re-applying a sector, not a business rule. No production caller re-applies a sector, so it was replaced with behavioural assertions (debate.md@a47de0e9:27). After the fix, applying a second sector to an already-applied copy silently returns the copy unchanged. That is why the docstring constraint reads "apply to the stored definition only".
- **`variant_definitions` kept its own `del sector_param_overrides`**, now a harmless no-op. It was left alone deliberately to touch only what the fix needed (D-5, debate.md@a47de0e9:28). It is not dead code to "clean up" by accident.
- **Operator rulings, all 2026-11-30:**
  - SEV-3 → Track C, because alerts are advisory and no orders are placed (context.md:10).
  - 369 keeps parity with the live loop as specced (option B), and the shared path is fixed here (context.md:15; 369 context.md:492).
  - Full design instead of the triage-recommended quick (context.md:16,28).
  - "Approve with all 4 changes" from the independent design-adversary:
    - (a) restart effects recorded plus a release note;
    - (b) tests at each scenario's layer;
    - (c) HARD merge 374 before 369;
    - (d) a two-line constraint docstring.
  - `GetIndicatorSeries` → "File separate defect" (context.md:41-42).
  - Execute mode: "follow the pipeline until gets fixed" (context.md:73).

**Rejected alternatives & why**:
- R-1, pass `sector_by_bar=[sector]*n` at each current-sector caller — lost because:
  - it creates two resolution mechanisms for one concept, which every new caller must remember (C-18/C-10);
  - it needed its own change on 369's unmerged branch;
  - it leaves `apply_sector` returning an object that misleads the evaluator.
  (design.md@a47de0e9:76-79; debate.md@a47de0e9:40)
- R-2, make the evaluator treat `sector_by_bar=None` as "already resolved" — lost because it breaks the evaluator's documented fail-safe (no per-bar sectors → defaults). A future caller passing an *unapplied* definition would then silently get the base `params`, not `default_value`, and the two differ: the fixture has params 5 vs default 14. It also fixes the consumer instead of the producer (debate.md@a47de0e9:41).
- R-3, fold the `GetIndicatorSeries` chart into this fix — lost because it is a different surface with a different expected value to define (current sector vs per-bar as-of for a historical chart). That made it an operator scope decision, not a silent rider (debate.md@a47de0e9:42). It was later fixed by 375, which draws the whole chart window with the current sector (services/xstockstrat-analysis/docs/sector-overrides.md:20-21). Per merge-order.md:135, 375 does not use 374's contract.
- D-7, a soft merge-order row — superseded by D-9 (hard). Merging 369 first would persist projection rows computed with default params (debate.md@a47de0e9:30,32).
- D-6, mostly unit-level tests — superseded by D-8. The adversary required each scenario to be tested through the layer it names: the live loop for @AC-1/2/3/7, and the servicer for @AC-4/5 (debate.md@a47de0e9:29,31).

**Scars & gotchas (build-time)**:
- **Restart residue (adversary-reopened O-8, petition P-1).** Fixing a decision bug in the edge-triggered live loop is not clean on deploy:
  - Cooldown timestamps are reloaded at boot from `analysis.strategy_cooldowns` rows written under the wrong params. They can block a now-correct transition for up to `cooldown_days` (31 by default).
  - The in-position state is rebuilt from `False` using only the corrected decisions. A position a user opened on a wrong-param entry alert may never get an exit alert.
  - There is no alert storm: replay emits nothing, so at most one alert fires per pair on the first cycle.
  (design.md@a47de0e9:89-101; debate.md@a47de0e9:56,65)
- **Live-loop tests need a real owner.** A test calling `_eval_pair` directly needs `definition.user_id` set, because `for_owner` → `owner_metadata` raises on an empty owner. It also needs real `marketdata_pb2.Bar`s (context.md:52; implementation-spec.md@a47de0e9:152-156).
- **@AC-4 and @AC-5 are characterization tests.** They pass before the fix and were declared up front, so the TDD gate would not wait for a red run. The true RED cases were @AC-1, @AC-6, the applied-copy unit test and the rewritten `:225` assertion (context.md:78-79).
- **The tested @AC-6 window differs from the durable scenario.** The scenario says "backtested … 2026-01-02 to 2026-03-31", but the test's backtest half uses the `_wire`/`_windowed_req` fixture window (`_W_START` = 2020-09-13). The 2015-01-01 classification row covers both windows, so the asserted behaviour does not depend on the dates (context.md:56).
- Steps 1 and 2 had to land as one unit: Step 1 alone turns the `:225` assertion red (context.md:50).

**Permanent deviations (shipped contradicts design)**:
- None in code: execute logged "Deviations: none" (context.md:82,87), and the shipped `sector_params.py:102-114` matches D-1/D-10.
- One docs-only gap: the spec asked the upgrade note to tell owners to review positions opened on pre-fix entry alerts (implementation-spec.md@a47de0e9:293-296). The shipped note (sector-overrides.md:25-27) states the effect but not the instruction to review. The reason is not recorded.

**Cross-feature signal**:
- **369 (strategy-eval-projection).** Its job copied the live loop's buggy path on purpose, for parity. Its parity baseline (legacy traced readiness) was already correct, so 369 diverged for override strategies until 374 landed. 369's named-sector case was untested; its `@AC-49` covers only the default-bucket fallback (debate.md@a47de0e9:26,54). The merge order was hard because 369's result rows are immutable (merge-order.md:133).
- **217 → 374.** 217's `@AC-14` promised the override on "readiness, opportunities, live loop", but no test exercised the live loop with overrides (recon.md@a47de0e9:104). The defect surfaced only through 369's parity work.
- **375** was stacked on 374's branch (375 context.md:16) and was born from 374's R-3.

**Deferred follow-ons**:
- `GetIndicatorSeries` ignores overrides → filed as a separate report and fixed by 375 (CHANGELOG.md:34). Nothing else is open from this feature.

#### Unresolved operational follow-ups

**Substantive**
- **Operator/user action, completion unrecorded:** owners of live strategies with overrides should review positions opened on pre-fix (wrong-param) entry alerts, because no matching exit alert may fire. The design said the release note in the integration PR (#1653) carries this; that PR body cannot be checked from the repo, and the shipped doc note omits the instruction (sector-overrides.md:25-27).
- **Unverified live behaviour:**
  - The leftover cooldown blocks should self-heal within one `cooldown_days` window, about 2026-12-31 for the 31-day default after the 2026-11-30 launch.
  - There is no post-launch session confirming the corrected alert behaviour in production.
  - The dev smoke test the product spec required (product-spec.md@a47de0e9:85) has no record in context.md.

**Low-weight**
- merge-order.md:133 cites "374 design D-9", which dangles once design.md is deleted. The reasoning is inlined in the row, so nothing is lost.
- docs/roadmap/features/369-strategy-eval-projection/context.md:492 cites the defect report path, which dangles after the prune. 369's own archive already records the ruling.
- feature.md's Artifacts list links to the five doomed files (feature.md:30-36); the archiver should rewrite it.
- The Open Thread "369 merges main-dev forward after 374" (context.md:62,93) is resolved per 369 context.md:602.
- services/xstockstrat-analysis/acceptance/fix-sector-override-reset.feature:1 cites the feature dir's acceptance.feature, which is retained, so the pointer is fine.

#### Ledger candidates

### insights.md
- [NEW] design
  - Pattern: When a producer resolves an input (overrides → concrete params), return a *fully* resolved object with the raw inputs stripped. A copy that keeps both lets a downstream consumer resolve again and silently overwrite the applied values. The sibling `variant_definitions` already stripped them (an inconsistency between two sibling producers — archivist's reading; no session recorded noticing it). One line at the producer fixed every current and future consumer. Passing extra context at each caller (R-1), or redefining the consumer's fail-safe (R-2), would have duplicated the rule or weakened a default.
  - Evidence: `services/xstockstrat-analysis/app/services/sector_params.py:102-114`; `docs/roadmap/features/374-fix-sector-override-reset/debate.md@a47de0e9:24,40-41`
  - Rule it implies: Fix a half-resolved object at the producer and state "result carries no X" as its contract. Do not teach each consumer to skip re-resolution.
- [NEW] design
  - Pattern: Before shipping a decision-logic fix to an edge-triggered loop with restart replay, list the restart residue by where each piece of state comes from. Persisted side-state (cooldown rows written under the wrong decisions) survives and blocks correct transitions for up to its window. Replay-derived state (in-position) is rebuilt from corrected decisions only, which orphans exits for positions opened on wrong alerts. Record both as open risks plus a release note, and say whether an alert storm is possible.
  - Evidence: `docs/roadmap/features/374-fix-sector-override-reset/design.md@a47de0e9:89-101`; `debate.md@a47de0e9:56,65` (P-1)
  - Rule it implies: Any live-loop behaviour fix records persisted-vs-replayed restart effects in the design Open Risks (extends P-03). Related to insights.md:1272 and fails.md:1541, but neither covers residue left by a fix.
- [DUP:docs/roadmap/ledger/insights.md:4996] Tests at the layer each scenario names (D-8 superseding D-6).
- [DUP:docs/roadmap/ledger/insights.md:1077] Trace each caller instead of trusting the report's claim that both paths were broken (partial overlap; the report-specific angle is in the fails entry below).

### fails.md
- [NEW] assumption
  - Mistake: Feature 217's durable `@AC-14` promised overrides on three live surfaces (readiness, opportunities, live loop), but nothing tested the live loop with overrides. The live loop enters the evaluator through a different path (`evaluate`, `sector_by_bar=None`) from the servicer (`evaluate_conditions_traced`). The defect shipped and was found only through 369's parity work. The defect report then made the reverse mistake: from one helper-chain probe it claimed every current-sector path was broken, and recon had to measure each caller separately.
  - Evidence: `docs/roadmap/features/374-fix-sector-override-reset/recon.md@a47de0e9:56-57,104`; `docs/reports/2026-11-30-analysis-sector-override-reset-to-default-defect.md@a47de0e9:12-15`; context.md 2026-11-30T07:40Z
  - Rule it implies: When a scenario lists several surfaces that reach a shared helper through different entry points, cover each entry point with a test. A defect report's scope claim is a hypothesis until each caller is probed (extends C-15).
- [DUP:docs/roadmap/ledger/fails.md:1603] The fork-run inline debate missed the restart effects, the layer-level tests and the hard merge order; the independent design-adversary caught all three.
- [DUP:docs/roadmap/ledger/fails.md:2913] The params-vs-rule-`rhs` trap checked at recon (recon.md@a47de0e9:105).

#### Reports
- `docs/reports/2026-11-30-analysis-sector-override-reset-to-default-defect.md` (status `triaged`, ref `feature:374-fix-sector-override-reset`) is resolved by this launch.
- Its one generalizable lesson (a scope overstated from a single helper-chain probe, plus the untested live-loop entry point) is recorded once, in the fails.md [NEW] entry above. Do not record it again.
- Excluded from the report: the repro, the `path:line` evidence and the root cause. They are recoverable from the fix commit, `sector_params.py:102-114` and the regression tests (`tests/test_sector_params.py:369-493`).
- The sibling `GetIndicatorSeries` report belongs to 375 and is not this prune's concern.

#### Runtime-invariant discoveries (route OUT → /context-constitution)
- ANALYSIS-* candidate (borderline): "The evaluator with `sector_by_bar=None` resolves any overrides still on the definition to `default_value`. A current-sector caller must pass `apply_sector(stored_definition, sector)`, and never re-apply to an applied copy." This is partly recorded already in the `apply_sector` docstring and sector-overrides.md:18-20. The analysis `context-constitution.md` has no sector entry yet.

#### Excluded
- FR-1…FR-4, the consumer-surface table and the reproduction steps → product-spec / promoted durable suite / regression tests.
- Step 1–3 instructions, fixture names and imports, and verification commands → implementation-spec content, now visible in git history and `tests/test_sector_params.py:369-493`.
- The codebase map (`servicer.py` caller lines, `evaluator.py:363-365`, `live_loop.py:742-747`) → the code.
- The Constitution rules-touched list and the C-16 PRESERVE list → the promoted suite plus `sector-classification-strategy-params.feature`.
- The merge-order rationale → merge-order.md:133.
- The doc contract and upgrade note → sector-overrides.md:18-20,25-27.
- The status timeline → feature.md.
- The RED/GREEN counts and coverage figure (context.md:78-80): process evidence with no lasting value.

#### Scenario promotion plan
- Source `acceptance.feature` has **7** `@AC` tag lines (lines 9, 15, 21, 28, 34, 41, 48).
- DUP @AC-1 → services/xstockstrat-analysis/acceptance/fix-sector-override-reset.feature:12 (`@feature-374`)
- DUP @AC-2 → :18
- DUP @AC-3 → :24
- DUP @AC-4 → :31
- DUP @AC-5 → :37
- DUP @AC-6 → :44
- DUP @AC-7 → :51
- NEW: none. STALE: none. The promoted wording matches the source verbatim. The only caveat is @AC-6's literal dates, which the test does not use (see Scars).

#### Self-verify
I re-read product-spec, recon, debate, design, implementation-spec and the report against the draft. Added on this pass:
- The O-1/O-9 "verified unaffected" list (fingerprints, sector cache, warm-up, no rows to invalidate) in Why.
- The note that `variant_definitions`' no-op `del` is deliberate (D-5).
- R-2's concrete risk: base `params` (5) vs `default_value` (14).
- R-3's "different expected value" reason and its outcome via 375.
- 369's `@AC-49`-only coverage (O-6).
- The @AC-6 date-window caveat.
- The shipped upgrade note omitting the "owners should review positions" instruction.
- The dev smoke test from product-spec:85 with no record.

Checked and judged recoverable, so not added: the 217 rhs trap (DUP fails.md:2913), the alert-storm reasoning (kept in Scars), the SEV rationale (kept in operator rulings).
Nothing else irrecoverable found.
