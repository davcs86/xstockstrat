# Recon: fix-indicator-series-sector

**Created**: 2026-11-30
**From**: product-spec.md
**Tree**: feature/fix-indicator-series-sector@92855690 (= origin/feature/fix-sector-override-reset@6e2fa191 + 375 docs; contains origin/main-dev@a2d478d4)
**Affected services**: xstockstrat-analysis; consumer surface xstockstrat-ui (chart, values only)

> Recon run inline by the /sdd-design session (a worker fork cannot spawn `codebase-discovery` /
> `scenario-recon`); every `path:line` below was read in this session on the stamped tree.

---

## Objective

`GetIndicatorSeries` (the Symbol page's indicator panels) computes each strategy component with its
stored params and never resolves feature-217 per-sector overrides. Make the charted series (and their
reported warm-up) use the params the strategy's evaluation uses for that symbol, without changing
charts of strategies that have no overrides and without weakening per-component fault isolation.

## Codebase Map

- **`xstockstrat-analysis`** (Python)
  - Handler: `GetIndicatorSeries` — `services/xstockstrat-analysis/app/handlers/servicer.py:4673-4800`.
    Loads the owned row (`:4690-4697`), builds `definition = _row_to_strategy_definition(row)`
    (`:4698`), then: `_formula_fundamentals(definition, …)` (`:4706-4708`), `eval_dates` from the
    components (`:4713-4725`), `_load_fundamentals` / `_load_fundamentals_snapshot` (`:4728-4732`),
    and a per-component loop over `definition.components` (`:4733`) under `_component_series_sem`
    with four branches — benchmark `source_symbol` via `_benchmark_series_bars` +
    `_assemble_component_series` (`:4736-4746`), fundamental operand (`:4747-4750`),
    fundamentals-only formula (`:4751-4765`), and the default `evaluator._compute_component(comp,
    closes)` (`:4766`). `first_value_bars=warmup.first_value_bars(comp, …)` (`:4786-4788`). The
    broad `except Exception` per component is the fault isolation (`:4791-4797`).
  - Current-sector resolver: `AnalysisServicer._sector_definition(definition, symbol, meta)` —
    `servicer.py:1484-1501`: returns `definition` unchanged with no RPC when
    `not sector_params.has_overrides(definition)` (`:1488-1489`); per-process 10-minute cache keyed on
    the upper-cased symbol storing the sector number (`:1490-1497`); else
    `sector_params.fetch_current_sector` and `apply_sector(definition, sector)` (`:1498-1501`).
  - `sector_params.fetch_current_sector` — `app/services/sector_params.py:179-189`: catches
    `grpc.RpcError` → `(UNSPECIFIED, False)` with a WARN (never raises on an RPC failure).
  - `sector_params.apply_sector` — `sector_params.py:102-113`: copy with each override's resolved
    value written into `components[ref].params`. (Feature 374, on the base branch, changes it to also
    clear `sector_param_overrides` on the copy; the per-component values written are the same.)
  - Per-bar resolver (backtest): `_load_sector_history(symbols, range_msg, meta)` —
    `servicer.py:1503-1520` (one `GetSectorHistory`, no cache, `{}` + code on `RpcError`);
    `sector_params.sector_by_bar(rows, bars)` — `sector_params.py:133-155` (needs objects with
    `.time.seconds`); stitching `StrategyEvaluator._assemble_sector_resolved` —
    `app/services/evaluator.py:489-506`; backtest call site `servicer.py:2218-2230`.
  - Warm-up: `warmup.first_value_bars(comp, formula_warmups, formula_fund_map)` —
    `app/services/warmup.py:116-141`; reads `comp.params` (`:136`), so it follows whatever params the
    component carries.
  - Marketdata stub: `self._marketdata` — `servicer.py:565`.
  - Tests: `TestGetIndicatorSeries` — `tests/test_analysis_servicer.py:7127` (fault-isolation,
    None→unset); `tests/test_indicator_series_source_symbol.py`; sector fixtures and the servicer
    wiring helper `_wire` — `tests/test_sector_params.py:278`; `test_sector_definition_caches_and_degrades`
    — `tests/test_sector_params.py:342-357`.
  - Last migration: n/a (no schema change).
- **`xstockstrat-ui`** (consumer, no code change)
  - `useIndicatorSeries` — `services/xstockstrat-ui/src/hooks/useIndicatorSeries.ts` (react-query
    key `['indicator-series', strategyId, symbol, closes.length, lastTime]`); rendered by the Symbol
    page indicator card — `src/app/trader/positions/[symbol]/page.tsx:1446` → `IndicatorPanels`.
    The card shows indicator panels for a picked strategy; it overlays no backtest trades.

## Patterns to REUSE

- Current-sector resolution with cache + degrade + no-RPC-without-overrides → reuse
  `AnalysisServicer._sector_definition` (`servicer.py:1484-1501`), exactly as the six readiness /
  opportunity call sites do (e.g. `servicer.py:4205`, `:6548`).
- Fail-safe sector lookup → `sector_params.fetch_current_sector` (`sector_params.py:179-189`).
- Warm-up from resolved params → `warmup.first_value_bars` unchanged (`warmup.py:116-141`).
- Test wiring for a servicer with a `GetCurrentSector` stub → `_wire` (`tests/test_sector_params.py:278`)
  and the RSI override fixtures in the same file; `TestGetIndicatorSeries` setup
  (`tests/test_analysis_servicer.py:7127-7160`).

## Existing Business Rules (preserve / extend)

Read inline (no `scenario-recon` agent): `services/xstockstrat-analysis/acceptance/sector-classification-strategy-params.feature`
and a grep of every `services/*/acceptance/*.feature` and `docs/sdd/business-rules/platform.feature`
for `GetIndicatorSeries` / indicator series / chart (no hit).

- `@feature-217 @AC-6/@AC-7/@AC-8/@AC-10/@AC-13` (backtest per-bar resolution) — **PRESERVE**: the
  backtest path is not touched.
- `@feature-217 @AC-14` ("… the same override applies on the live-snapshot surfaces (readiness,
  opportunities, live loop)") — **PRESERVE**: the chart is not listed; this fix extends the same
  current-sector behaviour to one more live surface without changing the rule's text.
- No durable scenario covers `GetIndicatorSeries` (feature 125's chart) — nothing to change; this
  feature's `@AC-1..@AC-6` are promoted at launch.

## Dependencies

- Base branch: feature 374 `fix-sector-override-reset` (changes `apply_sector`'s contract only;
  the per-component values this feature reads are identical before and after 374).
- Feature 369 `strategy-eval-projection` (unmerged) edits other functions in `servicer.py`.

## Risks

- Charting a historical window with the **current** sector misstates bars from before a
  reclassification (the backtest resolves those per bar).
- `_sector_definition` raises only on a non-`RpcError` failure of the marketdata stub; outside the
  per-component `try`, such an error would fail the RPC (today the stub is always constructed,
  `servicer.py:565`).

## Relevant Ledger Entries

- fails.md (feature 193, 2026-10-07) "documented fallback ≠ code; verify the doc against the code"
  — `docs/sector-overrides.md` § Live surfaces must list the chart after the fix.
- fails.md (feature 217, 2026-10-14) "params vs rule `rhs`" — scenarios override a component param
  (`rsi.period`), not a threshold.

## Not found

- No existing durable scenario for `GetIndicatorSeries`.
- No cache for `GetSectorHistory` on the servicer.
