# Recon: fix-sector-override-reset

**Created**: 2026-11-30
**From**: product-spec.md
**Tree**: feature/fix-sector-override-reset@cf57b3f2 (= origin/main-dev@a2d478d4 + docs-only commits)
**Affected services**: xstockstrat-analysis

Discovery ran inline (the orchestrator was a fork and could not spawn `codebase-discovery` /
`scenario-recon`); every `path:line` below was read or grepped on the tree above.

---

## Objective

Current-sector evaluation of a strategy with `sector_param_overrides` (feature 217) must compute each
overridden component with the value for the symbol's current sector, the same value a backtest uses.
Recon narrowed the defect: only the bool-decision path (`StrategyEvaluator.evaluate` /
`evaluate_with_series` with `sector_by_bar=None`) loses the applied value; the traced path the
servicer uses is already correct.

## Codebase Map

- **`xstockstrat-analysis`** (Python)
  - `sector_params.apply_sector(definition, sector)` — `app/services/sector_params.py:102-113`:
    copies the definition, writes `resolved_params(definition, sector)` into each component's
    `params`, **keeps `sector_param_overrides`** on the copy; returns the same object when there are
    no overrides.
  - `sector_params.resolved_params` — `:80-90` (sector match, else `default_value`;
    `SECTOR_UNSPECIFIED` always resolves to `default_value`).
  - `sector_params.variant_definitions` — `:116-128`: `apply_sector` per sector, then
    `del v.sector_param_overrides[:]` (overrides stripped for a pure consumer).
  - `sector_params.component_variants` — `:158-176`: groups bars by resolved params and overlays
    them onto the component (`component_with_params`).
  - `StrategyEvaluator.evaluate` — `app/services/evaluator.py:292-324` → `evaluate_with_series`
    `:326-…`; `:363-365`: `if sector_by_bar is None or not has_overrides(definition): sector_by_bar
    = [UNSPECIFIED] * len(closes)` then `_assemble_sector_resolved` (`:489-506`) →
    `component_variants` overlays `default_value` — **the overwrite**.
  - `StrategyEvaluator.evaluate_conditions_traced` — `app/services/evaluator.py:~400-470`: computes
    `definition.components` directly via `_assemble_component_series` (`:445-447`, `:463-…`); never
    consults `sector_param_overrides` — **uses the applied params**.
  - Live loop: `app/engine/live_loop.py:742-747` — `has_overrides` → `fetch_current_sector` →
    `apply_sector` → `evaluator.evaluate(...)` (no `sector_by_bar`). **Buggy.**
    Warm-up for benchmark slices (`:605-617`) is sized on the original definition, before the apply.
  - Servicer `_sector_definition` — `app/handlers/servicer.py:1484-1501` → `apply_sector`; callers
    `:4205` (`EvaluateReadiness` → `compute_readiness_row`), `:4486` (`_kick_readiness_refresh`),
    `:5386` and `:5524` (`_retry_unavailable_symbols`), `:6153` (`_compute_opportunities`), `:6548`
    (`_materialize_readiness_for_owner`). All reach `evaluate_conditions_traced`
    (`app/services/readiness.py:80` for `compute_readiness_row`). **Correct today.**
  - Backtest/series: `servicer.py:2219-2236` (`_backtest_symbol_evaluated`) passes a per-bar
    `sector_by_bar` from `GetSectorHistory` → correct.
  - Fingerprints: every readiness/opportunity caller passes `_definition_fingerprint(row["definition_json"])`
    (e.g. `servicer.py:5524` block) — computed from the stored definition, never the applied copy.
  - Last migration: not applicable (no migration).
  - Config: none.

**Measured on this tree** (throwaway probe, not committed): `apply_sector(_rsi_definition({TECH: 10}), TECH)`
then `evaluate` → `ComputeIndicator` `period` {14.0} (the default); `evaluate_conditions_traced` → {10.0}.

## Patterns to REUSE

- Stripping overrides from a resolved copy → `variant_definitions`' `del v.sector_param_overrides[:]`
  (`app/services/sector_params.py:126`).
- Test fixtures → `tests/test_sector_params.py` `_rsi_definition` (`:64`), `_echo_stub` (`:85`, echoes
  `period` back), `_day_bars` (`:44`), `TECH`/`FIN` (`:38-40`) — C-13 canonical home for this domain.
- Live-loop construction for an end-to-end case → `tests/conftest.py` `real_live_loop`.

## Existing Business Rules (preserve / extend)

Read inline from `services/xstockstrat-analysis/acceptance/sector-classification-strategy-params.feature`
(feature 217) and `docs/sdd/business-rules/platform.feature`:

- **PRESERVE (and restore)** `@feature-217 @AC-14 @FR-6 @FR-7` "Per-sector overrides reach a
  fundamentals-input custom formula's params" — its last line, "the same override applies on the
  live-snapshot surfaces (readiness, opportunities, live loop)", is **violated today for the live
  loop**. The fix makes it true; no wording change → not a CHANGE.
- **PRESERVE** the backtest scenarios of the same suite (as-of resolution, no look-ahead, unclassified
  fallback, epoch-seed) — backtests pass `sector_by_bar` and are untouched.
- **PRESERVE** "An unclassified symbol falls back to the default bucket without failing" — the
  current-sector path keeps that: `fetch_current_sector` failure → `UNSPECIFIED` → `default_value`.
- `platform.feature` `@feature-217 @AC-9` (`:447`) — cross-service sector classification row; not on
  this path. PRESERVE.

## Dependencies

- Proto/RPC: none.
- Migration: none.
- Config keys: none.
- Inter-service edges: unchanged (`GetCurrentSector` already called).
- New env vars / ports: none.
- In-flight feature: **369 `strategy-eval-projection`** (unmerged, `origin/feature/strategy-eval-projection`)
  `app/jobs/evaluation_strategy.py:238-262` — `apply_sector` then `evaluate_with_series(..., None)`:
  same defect; its parity is measured against the legacy readiness path, which is already correct, so
  369 is divergent today for override strategies.

## Risks / Not-found

- `tests/test_sector_params.py:225` asserts `apply_sector(live, ENERGY) is not live` — re-applying a
  second sector to an applied copy. A design that strips overrides on the copy makes that call return
  the same object (no overrides left). No production caller re-applies (`_sector_definition` and the
  live loop always apply to the stored definition) — verify at spec time.
- After deploy, live-loop decisions for override strategies change at the first cycle; a transition
  alert may fire that the buggy params suppressed (correct behaviour, advisory only).
- `docs/sector-overrides.md:16-18` claims all live surfaces apply the current sector — true after the fix.
- Not found: any test that exercises the live loop with `sector_param_overrides` (`grep -rn sector tests/test_live_loop*.py` → none).
- Ledger trap (fails.md 2026-10-14, 217 assumption): params vs rule `rhs` — the scenarios here
  override a component param (`rsi.period`), not an `rhs`.

## Recommended Scope

1. test: regression cases — `evaluate` after `apply_sector` computes the sector value; live-loop
   case; traced/readiness regression guard; no-override unchanged.
2. service: the shared fix in `app/services/sector_params.py` (one place), plus the doc line in
   `docs/sector-overrides.md` if wording changes.
3. merge-order row: 369 after 374 (soft) so 369 rebases onto the fixed shared path.
