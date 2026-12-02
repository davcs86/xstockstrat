# Context: fix-indicator-series-sector  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (1), fails.md (2) — see the 2026-12-02 entries keyed `fix-indicator-series-sector`.
**Scenario promotion (C-16)**: All 6 `@AC-*` are DUP in services/xstockstrat-analysis/acceptance/sector-classification-strategy-params.feature (`@feature-375`; three titles reworded, same steps). No writes.
**Pruned artifacts**: product-spec.md, recon.md, debate.md, design.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/375-fix-indicator-series-sector/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: `2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect` (`git show a47de0e9:docs/reports/2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect.md`).
**Open threads**: No dev smoke test was ever recorded, so an override strategy's chart showing the sector value has never been observed live. Chart/readiness consistency under 369's `projection` read path was never assessed, and merge-order.md:135 plus sector-classification-strategy-params.feature:59-60 cite 375's deleted design (D-6/D-9).

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

**What (in hindsight)**: The strategy chart (`GetIndicatorSeries`) was the one evaluation surface that feature 217's per-sector param overrides never reached. The fix sends the loaded definition through the existing current-sector resolver `_sector_definition`, so the chart now resolves overrides the same way as readiness, opportunities, the materializer and the live loop. It was promoted to production in #1657 together with 369 and 380 (context.md@a47de0e9:86-91); the sibling 374 had launched earlier the same day via #1651. The production change is one call; the rest is tests, the docs bullet and the durable-suite EXTEND.

**Why (irrecoverable rationale)**:
- **Current sector, not per-bar.** The chart is drawn next to the readiness verdict, which uses the current sector, and `docs/sector-overrides.md` already treated snapshot surfaces as current-sector. Per-bar would have no single answer for `first_value_bars` on a stitched component (design.md@a47de0e9:65-67; debate.md@a47de0e9:38). The cost was accepted: for a symbol reclassified inside the window, bars before the reclassification differ from the backtest (debate.md@a47de0e9:51, O-6).
- **Operator ruling (2026-11-30, AskUserQuestion).** Design approved with all four changes from the independent design-adversary pass (verdict SOUND) (context.md@a47de0e9:38-44):
  - D-7, the C-15 amendment: stored `rsi.period` 20, override default 14, TECHNOLOGY → 10. With the original 14/14, `@AC-2`/`@AC-3` could not fail before the fix (O-7, debate.md@a47de0e9:52).
  - D-8: the docs line is pinned; no CLAUDE.md edit.
  - O-8: `fetch_current_sector` has no deadline. Accepted with no code change, because it is the same exposure as the six other `_sector_definition` callers (design.md@a47de0e9:81-83).
  - D-9: promotion is a C-16 EXTEND.
- **Operator ruling on scope.** "Start working in … in parallel if possible": 375 was branch-stacked on 374 only because the defect report lived on 374's branch. The fix deliberately does not use 374's new `apply_sector` contract (context.md@a47de0e9:16; debate.md@a47de0e9:29 D-6). The report itself exists because, during 374's design, the operator chose "File separate defect" rather than widen 374 (374 context.md:42).
- **Accepted risk.** A non-`RpcError` failure of the marketdata stub inside `_sector_definition` would fail the whole RPC rather than one component. This was accepted because the stub is always constructed and every other caller shares the same exposure (design.md@a47de0e9:78-80; debate.md@a47de0e9:28 D-5).

**Rejected alternatives & why**:
- **R-1, per-bar as-of sectors** (`_load_sector_history` + `sector_by_bar` + `_assemble_sector_resolved`) — lost because:
  - it adds an uncached `GetSectorHistory` on every chart load;
  - all four loop branches would have to go through the stitcher, which the default `_compute_component` branch does not use;
  - FR-4 has no single answer for a stitched component;
  - the chart pairs with the current-sector verdict.
  (debate.md@a47de0e9:38)
- **R-2, resolve per component inside the loop** (`sector_params.resolved_params` per comp) — lost because it duplicates `_sector_definition`'s cache, degrade path and no-RPC guard, which is a DRY breach (debate.md@a47de0e9:39).
- **R-3, build on or extend 374's `apply_sector` contract** — lost because it is unnecessary (the loop reads `comp.params` directly, so values are correct with or without 374) and would overlap 374's files (debate.md@a47de0e9:40).

**Scars & gotchas (build-time)**:
- **`_Unavailable` cannot stand in for a component failure.** `_component_error_text` (servicer.py, then `:7861`) calls `.details()` on an `RpcError`, and the shared `_Unavailable` fixture has no `.details()`. Using it as the failing-component error would fail `@AC-6` for the wrong reason, so the test raises `RuntimeError("formula boom")` from `ExecuteFormula` instead (implementation-spec.md@a47de0e9:218-221).
- **Tests went in a new file.** `tests/test_indicator_series_sector.py` was created and the fixtures imported (C-13) because 374, in flight in another worktree, was editing `tests/test_sector_params.py`. A new file avoided the merge conflict (context.md@a47de0e9:50, spec decision S-1).
- **Integration merge after 374's #1653 squash** needed hand-resolution (context.md@a47de0e9:81):
  - 374's feature dir: kept main-dev's side.
  - The report `.status`: kept this branch's side (`triaged` → `feature:375`).
  - `merge-order.md`: kept both rows.
  - `sector-overrides.md` § Live surfaces: merged both bullets' edits.
- **Durable promotion inlined the Background.** The 375 Background was inlined into each promoted scenario because the 217 suite has no Background, and adding one would have changed 217's existing scenarios (context.md@a47de0e9:83).
- **Tooling gap.** Recon and both debate rounds were run inline by one session (a fork cannot spawn the subagents), so they were not independent. The test-value vacuity (O-7) was caught only by the orchestrator's independent adversary pass (debate.md@a47de0e9:7-10; context.md@a47de0e9:22,32-34).

**Permanent deviations (shipped contradicts design/spec)**:
- The spec said the `GetIndicatorSeries` docstring would name `_sector_definition`. What shipped reads "Overrides use the current sector (feature 375)." (servicer.py:4778), because naming the resolver did not fit ruff's 100 columns (implementation-spec.md@a47de0e9:165-166, 222-223). Wording only.
- Spec-time test detail (not a design statement): the failing-component test raises `RuntimeError` from `ExecuteFormula` instead of reusing the `_Unavailable` RpcError fixture, for the `.details()` reason under Scars (implementation-spec.md@a47de0e9:218-221).
- No behavioural divergence from design.md's chosen approach.

**Cross-feature signal (visible only post-launch)**:
- **The page-consistency claim depends on 369's read mode.** The design argued the chart and the readiness verdict on the same Symbol page stay consistent because both go through `_sector_definition` and its 10-minute cache (design.md@a47de0e9:33-36). 369 shipped in the same promotion (#1657). Under `analysis.projection.read_source=projection`, readiness instead uses point-in-time sector inputs (`services/xstockstrat-analysis/docs/evaluation.md:78-79`). So the claim holds only under the default `legacy`. With `projection` on, a reclassified symbol can show a current-sector chart beside a PIT readiness verdict.
- **Recurring class: a transform added to "the surfaces" misses one surface.** 217 wired overrides into backtest, readiness, opportunities and the live loop but not the chart. The gap was found only by accident during 374's design (report :40-41). Same family as fails.md:3389 (a predicate enforced in some loaders of a row but not all).

**Deferred follow-ons**:
- None spawned by 375 itself.
- If `projection.read_source` is ever flipped to `projection`, decide whether the chart should follow PIT sectors (it would reopen R-1). Inferred from the cross-feature signal above; not written in any 375 artifact.

#### Unresolved operational follow-ups

**Substantive**
- **No dev smoke test was ever recorded.** product-spec.md@a47de0e9:77-79 required "affected service(s) smoke-tested on dev"; no context.md session records one (context.md@a47de0e9:60-91). The live behaviour (an override strategy's chart shows the sector value) has never been observed in an environment.
- **Chart/readiness consistency under `projection` was never assessed** (see Cross-feature signal). The design's C-14 argument predates 369's merge into this branch.

**Low-weight**
- The report sidecar still reads `triaged` / `ref: feature:375-…`. It was left for `/sdd-archiver` to resolve (context.md@a47de0e9:84).
- **Dangling pointers into doomed files**, from retained files:
  - `docs/roadmap/features/merge-order.md:135` cites "375 design D-6" and "the defect report lives there".
  - `services/xstockstrat-analysis/acceptance/sector-classification-strategy-params.feature:59-60` cites "feature 375 design D-9" and "375's acceptance.feature".
  - 375's own `feature.md:5,18,30-35` links product-spec/recon/debate/design/implementation-spec and the report.
  - `acceptance.feature:2` names the report basename.
- **Dangling pointers into the report** (once pruned):
  - `docs/roadmap/features/374-fix-sector-override-reset/context.md:42`
  - `docs/roadmap/features/374-fix-sector-override-reset/design.md:85`
  Suggest re-pointing these at 375's `context.md`.
- **Accepted, never re-checked:** the O-8 no-deadline `GetCurrentSector` on a chart cache miss, and a non-RpcError stub failure failing the whole RPC (design.md@a47de0e9:78-83).

#### Ledger candidates
### insights.md
- [NEW] ordering
  - Pattern: When a sibling feature in another worktree is editing a shared test module, put the new feature's regression tests in a new file that imports the shared fixtures (C-13), rather than appending to the shared module. The stacked 375 merged with no test conflict.
  - Evidence: context.md@a47de0e9:50 (S-1); `services/xstockstrat-analysis/tests/test_indicator_series_sector.py`; context.md@a47de0e9:81 (conflicts only in docs/status files).
  - Rule it implies: Parallel or stacked features touching one service add tests in a feature-owned file importing shared fixtures; no new Constitution ID.
- [DUP:docs/roadmap/ledger/insights.md:3469] reuse — "fixtures must give each asserted field a distinct value". 375 instance: stored 20 ≠ default 14 ≠ sector 10, so each fallback scenario is RED before the fix (D-7). The self-run debate missed it and the independent adversary caught it; related to fails.md:1603 (self-run debate weaknesses).

### fails.md
- [NEW] assumption
  - Mistake: The shared `_Unavailable` RpcError fixture lacks `.details()`, which `_component_error_text` calls. Reusing it as a component-failure trigger would make the test fail for the wrong reason (an AttributeError inside error formatting) instead of exercising fault isolation.
  - Evidence: implementation-spec.md@a47de0e9:218-221; `services/xstockstrat-analysis/tests/test_sector_params.py` (`_Unavailable`); `app/handlers/servicer.py` `_component_error_text`.
  - Rule it implies: Before reusing an RpcError fixture for a failure path, check which RpcError methods the error-formatting code calls (`.code()`/`.details()`); reinforces insights.md:4022; no new ID.
- [DUP:docs/roadmap/ledger/fails.md:3185] — the Track C triage template has no Consumer Surface(s) section. 375 recurred it: review round 1 failed criteria 1, 2, 8 and 11 (context.md@a47de0e9:23). This is a further recurrence; the template is still not fixed.

#### Reports
- **2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect.md** (`triaged`, ref `feature:375-fix-indicator-series-sector`). Lesson recorded once:
  - [NEW] fails.md — assumption
    - Mistake: Feature 217 added a definition-level transform (per-sector param overrides) and wired it into the surfaces its spec named (backtest per-bar; readiness, opportunities, live loop current-sector). `GetIndicatorSeries`, another handler that builds a `StrategyDefinition` from the stored row and evaluates it for one symbol, was never enumerated. The chart silently drew stored params for about 7 weeks. It was found only by accident during 374's design (R-3), not by tests, review or the 217 durable suite, whose `@AC-14` named a closed surface list.
    - Evidence: report :40-41 (git history after pruning); `docs/roadmap/features/374-fix-sector-override-reset/context.md:42`; `services/xstockstrat-analysis/acceptance/sector-classification-strategy-params.feature:57` (closed list); `servicer.py` `_sector_definition` callers (`:4216,4583,4795,5485,5623,6253,6648`).
    - Rule it implies: When a feature adds a transform that must apply wherever a stored entity is evaluated, enumerate every call site of the row→entity loader (`_row_to_strategy_definition`), not the spec's named surfaces, and classify each as applied, exempt or N/A in design. Same family as fails.md:3389 (a predicate enforced in only some loaders); with this recurrence, a candidate Constitution rule.
- Excluded from the report: observed/expected/repro, `servicer.py:4673/4765` evidence and the root-cause hypothesis. These are recoverable from the fix commit and 375's retained files.

#### Runtime-invariant discoveries (route OUT → /context-constitution)
- **Candidate ANALYSIS-\***: every handler that evaluates a stored `StrategyDefinition` for a specific symbol must resolve `sector_param_overrides`. Live/snapshot surfaces use `AnalysisServicer._sector_definition`; the backtest uses the per-bar stitch (`_assemble_sector_resolved`). A new evaluating handler that skips this silently computes stored params. `services/xstockstrat-analysis/docs/context-constitution.md` has no sector entry today.
- **Doc-drift finding candidate:** `services/xstockstrat-analysis/docs/sector-overrides.md:16-21` lists the live surfaces but not 369's `projection` read path, which uses PIT sector inputs (`evaluation.md:78-79`).

#### Excluded
- FR-1…FR-5, persona, repro and out-of-scope → `acceptance.feature` (retained), the durable suite, CHANGELOG.md:34 and git history.
- The one-line fix shape and the `_sector_definition` mechanics (cache, degrade, no-RPC guard) → `servicer.py:1493,4795`, `sector_params.py`, `docs/sector-overrides.md:16-21`.
- Recon codebase map, line citations and reuse list → the code.
- Steps 1–3 instructions, verification commands and test names → the test file and git history.
- RED/GREEN counts (5 failed/1 passed; 2423/2432 passed; coverage 92.85–92.87%) → git history / PR.
- The status timeline → `feature.md` Status History.
- The merge-order row → `merge-order.md:135`.
- Promoted scenario text → the durable suite `:59-110`.
- The reclassification caveat → `sector-overrides.md:20-21`.

#### Scenario promotion plan
Source `acceptance.feature` has 6 `@AC` tag lines (:11, :17, :23, :30, :37, :43). All are already promoted into `services/xstockstrat-analysis/acceptance/sector-classification-strategy-params.feature`:
- `@AC-1` → DUP `@feature-375` (:62)
- `@AC-2` → DUP `@feature-375` (:70)
- `@AC-3` → DUP `@feature-375` (:78)
- `@AC-4` → DUP `@feature-375` (:87). Title reworded to "A chart of a strategy without overrides…", Background folded into one Given; semantically equivalent.
- `@AC-5` → DUP `@feature-375` (:94). Title reworded ("The chart's reported warm-up…"); same steps.
- `@AC-6` → DUP `@feature-375` (:102-110). Title reworded ("…failing chart component…"); same steps, including the rsi 10 assertion at :110.

NEW: none. STALE: none.

#### Self-verify
I re-read product-spec, recon, debate, design, implementation-spec and context against the synthesis. Added on that pass:
- The operator's "File separate defect" origin (374 context.md:42).
- The accepted non-RpcError stub risk (D-5).
- The tooling-gap / independence note.
- The missing dev smoke test (product-spec.md@a47de0e9:77-79).
- The DUP against fails.md:3185 (triage template, review round 1).
- The projection-mode inconsistency with 369 (found by checking `evaluation.md` against design.md@a47de0e9:33-36).

Checked and judged recoverable or already captured:
- Recon "Relevant Ledger Entries" (fails 193/217) — already in the ledger.
- `useIndicatorSeries` react-query key refresh — in the code.
- Out-of-scope items — retained in CHANGELOG / 374.

Nothing irrecoverable left uncaptured.
