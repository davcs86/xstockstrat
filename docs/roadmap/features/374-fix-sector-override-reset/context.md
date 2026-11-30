# Context Log: fix-sector-override-reset

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-30 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-11-30-analysis-sector-override-reset-to-default-defect.md` (Issues disabled): live and readiness evaluation reset per-sector param overrides to their defaults
- Severity: SEV-3 (operator decision 2026-11-30: "SEV-3 → SDD fix (Track C)"; production is affected, but alerts are advisory and no orders are placed)
- Routed to SDD path (Track C)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenario), context.md
- Affected services (from report): xstockstrat-analysis
- Root cause hypothesis: `apply_sector` keeps `sector_param_overrides` on its copy; the evaluator re-resolves them to the default bucket when `sector_by_bar` is None. Measured with a throwaway probe on main-dev: applied 50.0 → evaluated 20.0.
- Found during feature 369 Steps 21+22; operator chose to keep 369 in parity with the live loop and fix the shared path here.
- Recommended design depth: quick → `/sdd-design fix-sector-override-reset quick` (rationale: SEV-3, single service, but production behaviour changes for live strategies and there are two fix options — clear overrides in `apply_sector` vs pass `sector_by_bar` at each caller)
- Development branch: feature/fix-sector-override-reset

## Session 2026-11-30T07:00Z — sdd-review product-spec

- Tree: feature/fix-sector-override-reset@159bf95f (= origin, contains origin/main-dev@a2d478d4).
- Run inline (the orchestrator was a fork and could not spawn `spec-reviewer` / `feature-overlap`); criteria read from `.claude/skills/sdd-review/reference/product-spec-criteria.md`.
- Spec rewritten before review: trader persona, FR-1..FR-4, `## Consumer Surface(s)` (UI/Agent/Notify, no code change), `## Open Questions` none; acceptance.feature rewritten to 7 `@AC`/`@FR`-tagged scenarios (sector names checked against `common.proto` `Sector`).
- Product spec approved. Status: draft → spec-ready.
- Warnings: overlap with 369 `strategy-eval-projection` (implementation-ready, in progress): its `app/jobs/evaluation_strategy.py` calls `sector_params.apply_sector` for parity with the live loop; it inherits the fix through the shared path. Merge order to be settled at design.
- Durable guarantee touched: `@feature-217 @AC-14` ("the same override applies on the live-snapshot surfaces") is violated today; the fix restores it (PRESERVE, not CHANGE) — to be confirmed by recon.
- `tests/test_sector_params.py:225` asserts `apply_sector(live, ENERGY) is not live` (re-applying keeps overrides) — any design that clears overrides on the copy changes that pinned behaviour.
- Recommended design depth: full (operator decision 2026-11-30: "Start 374 now with full design").

## Session 2026-11-30T07:40Z — sdd-design (full) — Phase 0 + rounds 1–2, awaiting approval

- Run inline (fork; no subagents): recon, scenario read and both debate rounds done by the orchestrator against code read on `feature/fix-sector-override-reset@cf57b3f2`.
- **Recon correction (measured):** only the live loop is buggy. `evaluate`/`evaluate_with_series(sector_by_bar=None)` after `apply_sector` computes the default (probe: 14.0); `evaluate_conditions_traced`, which all six servicer `_sector_definition` callers use, computes the sector value (10.0). The defect report (point-in-time record, left as written) overstates the scope; product-spec Problem Statement, FR-2 and Consumer Surface(s) were corrected to match (FR-2 is now a regression guard; UI/Agent show no visible change; Notify alerts are the user-visible change).
- 369's job has the same defect and its parity baseline (legacy traced readiness) is already correct → 369 diverges today for override strategies; the shared fix removes that.
- Proposed (D-1): `apply_sector` clears `sector_param_overrides` on its resolved copy. Rejected R-1 (per-caller `sector_by_bar`), R-2 (evaluator `None` = resolved), R-3 (fold `GetIndicatorSeries` in).
- Open for the operator at the gate: approve the design; and the scope question on `GetIndicatorSeries` (chart ignores overrides entirely — separate defect or in scope).

## Session 2026-11-30T09:30Z — sdd-design (approval)

- Independent `design-adversary` review (the inline rounds were run by a fork without subagents): verdict SOUND, approve with changes; every code-checkable claim verified on the tree, no Floor breach; it reopened O-8 (petition P-1).
- **OPERATOR DECISION 2026-11-30: "Approve with all 4 changes"** — (a) record the restart effects (leftover cooldown blocks up to `cooldown_days`; orphaned exit alerts for positions opened on wrong-param alerts; no alert storm) in Open Risks plus a release note; (b) tests at each scenario's layer (D-8: `@AC-1/2/3/7` through the live loop, servicer `EvaluateReadiness` test, `@AC-4/5` characterization); (c) HARD merge order 374 before 369 (D-9, merge-order.md row added); (d) two-line constraint docstring on `apply_sector` (D-10).
- **OPERATOR DECISION 2026-11-30: `GetIndicatorSeries` → "File separate defect"** — recorded as `docs/reports/2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect.md` (status open, not triaged).
- Chosen approach: `apply_sector` clears `sector_param_overrides` on its resolved copy (D-1). Rejected: R-1 per-caller `sector_by_bar`, R-2 evaluator `None` = resolved, R-3 fold the chart path.
- Constitution rules touched: C-08, C-10, C-13, C-14, C-15, C-16 (PRESERVE `@feature-217 @AC-14`), C-18, P-03, P-06. Floor breaches: none.
- Status: spec-ready → design-approved.

## Session 2026-11-30 — sdd-spec

- Tree: feature/fix-sector-override-reset@6e2fa19 ≡ origin/feature/fix-sector-override-reset (contains origin/main-dev). Discovery inline (recon.md reused; gaps grepped on this tree).
- Generated implementation-spec.md with 3 steps. Status → implementation-ready. Steps 1 (service: `apply_sector` adds `del out.sector_param_overrides[:]` + 2-line docstring) and 2 (test) are one atomic unit (`**Lands with**`), because Step 1 alone turns `tests/test_sector_params.py:225` red. Step 3 is docs (`services/xstockstrat-analysis/docs/sector-overrides.md`).
- Key codebase findings:
  - The live loop's per-pair method is `LiveEvaluationLoop._eval_pair(definition, symbol, throttle, deny_entry=False)` (`app/engine/live_loop.py:682`). The sector apply is at `:742-744`. The definition needs a real `user_id` because `for_owner` → `owner_metadata` raises on an empty owner.
  - Throwaway probe (deleted, not committed): `real_live_loop` + `_eval_pair` → period {14.0} (bug); `_cache_svc` `EvaluateReadiness` → {10.0}; `_materialized_svc` `_compute_opportunities` → {10.0}. This confirms that @AC-4/@AC-5 are characterization tests and @AC-1/@AC-6 are the RED cases.
  - No production code re-applies a sector to an applied copy (`grep apply_sector`: `sector_params.py:102,124`, `servicer.py:1495,1501`, `live_loop.py:744`), so D-4 holds.
  - The merge-order row 369-after-374 already exists (`merge-order.md:132`). No step touches it.
- Assumption (recorded in the spec): @AC-6's backtest half uses the existing `_wire`/`_windowed_req` fixture window (`_W_START` = 2020-09-13), not the scenario's literal 2026 dates. The classification row from 2015-01-01 covers both, and the asserted behaviour (same sector → same params) does not depend on the dates.
- `uv sync --extra dev` was run in `services/xstockstrat-analysis` to probe (creates the git-ignored `.venv`).

## Open Threads

- [ ] Release note for owners of live strategies with overrides (leftover cooldown blocks; review positions opened on wrong-param alerts) — integration PR body + `docs/sector-overrides.md` (docs step).
- [ ] 369 merges `main-dev` forward after 374 lands (merge-order D-9).
