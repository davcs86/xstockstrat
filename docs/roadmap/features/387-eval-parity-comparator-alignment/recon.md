# Recon: eval-parity-comparator-alignment

**Created**: 2026-12-09
**From**: product-spec.md
**Tree**: feature/eval-parity-comparator-alignment@152b6819 ≡ origin/feature/eval-parity-comparator-alignment
**Affected services**: xstockstrat-analysis

---

## Objective

Make the 385 parity comparators report a mismatch only when the legacy path and the projection decide
differently **on the same inputs**: a readiness pair whose two sides read different bar data becomes an
explained, redrawn `not_comparable.bar` pair, and float noise (exact-`!=` threshold; conviction at
relative ~1.7e-9) stops resetting the D-21 streak. The 381 gate contract (§ 2.2/§ 2.3) is amended to
match.

## Measurements (read-only, 2026-12-09)

- **M1 — which side holds the revised bar.** Loki `evaluation legacy parity mismatch`:
  - homelab session 12-02 CRI `dip_buyer_vol_stop` entry: **legacy `px` 36.35**, **projection `px` 36.6**;
    RSI 58.38 vs 59.81; threshold 35.727675 vs 35.728925.
  - DO session 12-03 BAC entry: legacy `px` 47.17, projection 47.49; RSI 30.96 vs 32.12; threshold
    54.184375 vs 54.185975.
  - homelab session 12-03 OTEX exit `vts crosses_below`: legacy lhs −1.0 (state 1), projection 1.0 (state 3).
- **M2 — stored bars today** (homelab `query_bars`, read-only): CRI 12-02 close **36.35** (O 36.66 H 36.66
  L 36.00); 12-01 close 36.81. **36.6 is not any stored close** in 11-27..12-04. So the legacy side (which
  re-reads `stored_only` bars at parity time, 07:00–13:00 NY next morning) used the **final** session
  bar; the projection (evaluated at close) used a **provisional** session bar that marketdata later
  revised in place (same session, same bar time, different close). The thresholds differ in the 5th
  significant digit too, consistent with a revised bar feeding a moving-average threshold.
- **M3 — threshold float noise** (12-04 DO 369 report): `216.67614999999998` vs `216.67615`; RHP 12-03
  conviction relative ≈ 1.7e-9 (both from the story; not re-measured here).
- **Consequence for OQ-1:** the readiness differences are **input revision**, not an off-by-one window:
  both sides select `bars[-1]` within `[day_start, day_end]` (`app/jobs/evaluation_inputs.py:118-126`).
  No `data stage finality drift` was logged, so `analysis.data_stage_finality` (`symbol_bar` snapshot vs
  vendor final) did not flag these revisions — whether `symbol_bar` itself captured 36.35 or 36.6 is
  **not verified** (no read-only SQL access to homelab DB from this session).

## Codebase Map

Paths under `services/xstockstrat-analysis/`.

- Comparator: `app/jobs/evaluation_parity.py:27` `PARITY_TOLERANCE = 1e-9`; `_close` `:96-99`
  (`math.isclose(rel_tol=PARITY_TOLERANCE, abs_tol=0)`, None==None only); `readiness_equal` `:102-127`
  (exact `passing/total` `:106`, `formula_unreadable` `:111`, `_close(conviction)` `:113`, length `:116`,
  **exact `!=` on `(state, fn, threshold)` `:119-124`**, `_close(lhs_value)` `:125`; docstring `:103`).
  Callers: 369 `_compare` `:364`; 385 readiness `evaluation_legacy_readiness.py:249`; `_close` imported by
  `evaluation_legacy_opportunity.py:26`, used in `_views_equal` `:164-165` → compare `:278`.
- 369 same-bar precedent: `evaluation_parity.py:72-77` — comparable iff `rc.computed_at >= symbol_bar.created_at`
  **and** `rc.bar_epoch = c.bar_epoch` **and** 400-day window; else `not_comparable` reason `window`
  (369 @AC-57/@AC-66).
- 385 readiness job `app/jobs/evaluation_legacy_readiness.py`: candidate SQL `:38-51` (from
  `analysis.strategy_eval_results`, **selects no `bar_time`/`bar_epoch`/`first_bar_time`**); `_WINDOW_SQL`
  `:52`; `_ADJUSTED_SQL` `:53-56`; buckets `definition` `:170`, `inputs` `:182`; `Draw` `:73-116`,
  `next_in` `:96`; loop `:203-261`; **finality bucket `:213-215` (counted in-slot, no redraw)**;
  `port.compute` `:219-229`; redraw `except (Redraw, TimeoutError)` `:230-243` (WARN `:234-239`, cap
  `REDRAW_CAP=100` `:34`); compare `:249-260` (detail has no bar identity); report `:263-279`
  (`counts = not truncated and compared >= 50 and mismatches == 0`; **no `add_up`**); mismatch WARN
  `:282-283`; telemetry results map `:284-294`.
- Legacy readiness port `app/engine/legacy_readiness_port.py:63-150`: `load_primary_bars(..., day_start,
  day_end)` `:88` (`GetBars stored_only`, `[day_end−400d, day_end]`, `evaluation_inputs.py:99-122`);
  `has_session_bar` `:91-92` → `Redraw("bars")`; benchmarks `:94-105`; `compute_readiness_row` `:128-147`;
  **returns only `readiness_json` `:150` — no bars/identity**.
- Projection writer: `app/jobs/evaluation_symbol.py:258-267` (same loader/window, at close);
  `app/jobs/evaluation_strategy.py:279-281,325-327` (`bar_time` = primary `bars[-1]`; `bar_epoch` = **max
  over primary + benchmarks**; `first_bar_time`); insert `evaluation_symbol.py:95-98`.
- Schemas: `migrations/033_strategy_eval_projection.up.sql:16-35` (`strategy_eval_results`: `bar_time`,
  `bar_epoch`, `first_bar_time`, `inputs_differ`, `def_fingerprint`, `computed_at`, readiness jsonb — **no
  close**); `032_symbol_data_stage.up.sql:38-45` (`symbol_bar(symbol, session_date) → OHLCV, created_at`),
  `:53-62` (`data_stage_finality` result `match|drift|adjusted|unavailable`), `:4-10` (`data_stage_runs`).
  Report tables: `analysis.evaluation_legacy_parity (session_date, aspect, counts, report jsonb)` PK
  `(session_date, aspect)` (`034_eval_parity_opportunities.up.sql:13-16`, writer
  `app/jobs/evaluation_legacy_report.py:14-19`); 369 → `analysis.evaluation_parity` (`033:47`).
  *(The product spec's `evaluation_parity_reports` does not exist — corrected here.)*
- Opportunity aspect `app/jobs/evaluation_legacy_opportunity.py`: `_LEGACY_SUM` `:72-87`, `_PROJECTION_SUM`
  `:98-111`, `_IN_DENOMINATOR` `:67-71`, results maps `:113-133`, `pair()` `:207-211`, `compared` `:269`,
  conviction compare `:278`, detail `:280-290`, `report` `:358-406` (`add_up` `:376`, `counts` `:377-384`),
  existing input-identity check `_legacy_session` `:424-430` (session_end vs `max(bar_epoch)`, window start
  vs `min(first_bar_time)`).
- Docs: `docs/evaluation.md:105-131` (369 parity), `:133-165` (385; buckets/redraw `:152-159`, counts `:159`),
  `:237` tolerance row, `:246` gate thresholds, `:203-208` log table.
- 381 contract: `origin/feature/pipeline-cutover:docs/roadmap/features/381-pipeline-cutover/design.md`
  § 2.2 `:110-145` (sample, bars D-24, redraw list, `not_comparable{finality}`, "conviction within 1e-9"),
  § 2.3 `:147-182` (per-user buckets incl. `legacy_session`; row classes; denominator). 381 status
  `design-approved`. Not on this tree.

## Patterns to REUSE

- Same-bar rule → 369's comparable predicate (`evaluation_parity.py:72-77`: `computed_at` vs
  `symbol_bar.created_at`, `bar_epoch` equality) and 385's `_legacy_session` (`evaluation_legacy_opportunity.py:424-430`).
- Explained bucket + redraw → the existing `Redraw` → `except (Redraw, TimeoutError)` path
  (`evaluation_legacy_readiness.py:230-243`) and `Draw.next_in` `:96` (redraw-reason counting already there).
- Bucket plumbing → `buckets[...]` dict + telemetry results map `:284-294`; opportunity `pair()` + `_*_SUM`
  lists if FR-2 applies.
- Tolerance → keep the single `_close`/`PARITY_TOLERANCE` (`evaluation_parity.py:27,96-99`); threshold reuses `_close`.
- Tests → `tests/test_evaluation_legacy_readiness.py` (`real_pg`, `evaluation_pg` `tests/conftest.py:553`,
  `_seed :103`, `_run :121`, `_report :127`); `tests/test_evaluation_parity.py:381-390` (tolerance test);
  `tests/test_legacy_readiness_port.py` (fake marketdata `_port :56`, `_bars :47`).
- 381 mirror → 385's precedent (amendment appendix in design.md, mirrored onto `feature/pipeline-cutover`).

## Existing Business Rules (preserve / extend)

From `scenario-recon` (A/ = `services/xstockstrat-analysis/acceptance/`).

- **PRESERVE** 369 `@AC-18` counts on state-aligned pairs; `@AC-19` bounded detail + total; `@AC-55`
  carried/reconverged; `@AC-56` reason `stamp`; `@AC-68` reason `inputs`; `@AC-58` **one report per session,
  rerun writes 0 rows** (backs FR-7); `@AC-41`, `@AC-70` parity after closing; `@AC-9`, `@AC-22`, `@AC-15`,
  `@AC-16` shadow/read isolation — `A/strategy-eval-projection.feature`.
- **PRESERVE (CHANGE-risk)** 369 `@AC-57` "A legacy readiness row on different bars is not comparable"
  (reason `window`) and `@AC-66` (after next NY midnight → `window`). FR-4's tolerance change applies to
  369's `_compare` too; **369's `window` reason must not be relabelled** — `not_comparable.bar` is a 385
  readiness bucket only, unless the user signs off a change.
- **EXTEND** 369 `@AC-29` readiness section (369 report unaffected by a 385-only bucket; only FR-4 touches it).
- **PRESERVE** job-graph rules: parity stays a job kind, no boot task; `analysis.evaluation.parity` keeps
  `host.provider` — `A/pipeline-job-graph.feature`.
- **Gap** (not a rule): no suite covers 385 buckets, tolerance, redraw, add-up, or the 381 gate — 385's own
  `acceptance.feature` is the only home; 387's scenarios are new (EXTEND-class).

## Dependencies

- Proto/RPC: none. Migration: none (report jsonb gains keys). Config keys: none (FR-5: code constant).
- Inter-service: none new (legacy port already calls marketdata `GetBars stored_only`).
- Cross-feature: 381 § 2.2/§ 2.3 amendment mirrored onto `feature/pipeline-cutover` (FR-8); 386 shares
  `evaluation_legacy_opportunity.py`/`legacy_opportunity_port.py` (rebase-only).

## Risks / Not-found

- **R1 — no bar identity on either side today.** The legacy port returns only `readiness_json`; the
  candidate SQL drops `bar_time`/`bar_epoch`. A same-bar check needs (a) the projection row's stored
  identity selected and (b) the legacy port to return the identity of the bars it used.
- **R2 — a revised close keeps the same bar time/epoch** (M2). Epoch equality alone cannot detect M1; the
  identity must include the close (or a content digest) of the session bar. `strategy_eval_results` stores
  **no close** → either add it (schema change, out of the spec's "no schema changes") or compare against a
  stored close elsewhere (`analysis.symbol_bar.close` snapshot at close — **whether it holds the provisional
  or final value is unverified**).
- **R3 — `bar_epoch` is max over primary + benchmarks** (`evaluation_strategy.py:279-281`), not the primary bar.
- **R4 — fails.md:4648-4651 vs D-24.** The readiness aspect compares a fresh recompute against a stored row;
  the same-instant rule would require recomputing the projection side too, or recording a user override.
- **R5 — finality precedence.** `not_comparable.finality` is counted in-slot without redraw (`:213-215`);
  FR-1 says `bar` redraws. Two explained buckets with different sample semantics need an explicit rule.
- **R6 — opportunity aspect (FR-2).** RHP 12-03 conviction relative 1.7e-9 with no evidence of input drift;
  `_legacy_session` already guards session/window identity → FR-2 likely dropped (decide at design).
- **R7 — 369 coupling.** `readiness_equal` is shared with 369 `_compare`; FR-4/FR-5 change 369's report too.
- **R8 — 381 mirror** must be written onto a design-approved feature's branch without reopening its debate
  (385 precedent).
- Not found: analysis context-constitution parity rules (lines 22/25/26/33 not read); fails.md:4540 text not
  re-verified; `legacy_opportunity_port.py` internals not read.

## Recommended Scope

1. Comparator: threshold through `_close`; `PARITY_TOLERANCE` to the chosen value (default 1e-8); tests incl. 369.
2. Readiness same-bar: select stored identity; legacy port returns used-bar identity; classify
   `not_comparable.bar` (after finality) + redraw; WARN detail shows both identities; telemetry key.
3. Report/docs: `docs/evaluation.md` buckets/tolerance rows; FR-7 (no rewrite) is already guaranteed by
   PK `(session_date, aspect)` + 369 @AC-58 analogue.
4. 381 amendment appendix in design.md, mirrored onto `feature/pipeline-cutover`.
