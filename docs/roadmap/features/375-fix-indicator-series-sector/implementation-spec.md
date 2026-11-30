# Implementation Spec: fix-indicator-series-sector

**Status**: `in-progress`
**Created**: 2026-11-30
**Feature**: `docs/roadmap/features/375-fix-indicator-series-sector/feature.md`
**Total Steps**: 3
**Feature Branch**: `feature/fix-indicator-series-sector`

---

## Execution Summary

The fix is design D-2: `GetIndicatorSeries` resolves the symbol's current sector once per RPC
through the existing `AnalysisServicer._sector_definition`, so every component, warm-up and loader
downstream reads the resolved params. Step 1 (test) and Step 2 (service) are one atomic unit; Step 1
is written and run red first. Step 3 (docs) pins the chart into `docs/sector-overrides.md`
(D-8). No proto, migration, config key or UI change.

Paths in step bodies are relative to `services/xstockstrat-analysis/` unless they start with `docs/`
or `services/`.

**Values (C-15 amendment, D-7).** Stored `rsi.period` 20, override `default_value` 14,
`TECHNOLOGY` → 10. The fake `ComputeIndicator` echoes the period on every bar, so a series value is
the param it was computed with. `warmup.first_value_bars` for RSI is `period + 1`
(`app/services/warmup.py:141-143`): 11 for period 10, 21 for period 20.

### Scenario Coverage (C-15)

| Scenario | Step | Layer | Before the fix |
|---|---|---|---|
| `@AC-1` TECHNOLOGY → 10 | 1 | servicer `GetIndicatorSeries` | **RED** (20) |
| `@AC-2` ENERGY → 14 | 1 | servicer `GetIndicatorSeries` | **RED** (20) |
| `@AC-3` lookup `RpcError` → 14, no component error | 1 | servicer `GetIndicatorSeries` | **RED** (20) |
| `@AC-4` no overrides → 20, no sector RPC | 1 | servicer `GetIndicatorSeries` | passes — characterization |
| `@AC-5` `first_value_bars` = 11 | 1 | servicer `GetIndicatorSeries` | **RED** (21) |
| `@AC-6` failing formula has an error, `rsi` → 10 | 1 | servicer `GetIndicatorSeries` | **RED** (`rsi` 20) |

### Consumer Surfaces (C-14)

UI: no code step. The Symbol page indicator card (`services/xstockstrat-ui/src/hooks/useIndicatorSeries.ts`,
`src/app/trader/positions/[symbol]/page.tsx:1446`) renders the values it receives; it shows the
corrected series for override strategies once Step 2 is deployed. Agent and Notify: none.

## Step Dependencies

- Steps 1 and 2 land together (one commit, one red→green cycle): Step 1's tests fail until Step 2.
- Step 3 requires Step 2 (it documents the behaviour Step 2 adds).
- Merge order (D-6, `docs/roadmap/features/merge-order.md`): 375 merges after 374
  `fix-sector-override-reset` (branch order only). The tests go in a new file, so they do not collide
  with 374's edits to `tests/test_sector_params.py`.
- At launch (C-16, D-9): promote `@AC-1`…`@AC-6` with `@feature-375` into
  `services/xstockstrat-analysis/acceptance/sector-classification-strategy-params.feature` as an
  EXTEND; no existing scenario text changes. The defect report's `.status` sidecar is updated per the
  `/sdd-execute` ALL-DONE rules.

---

### Step 1 — test: `GetIndicatorSeries` resolves the current sector

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_indicator_series_sector.py` — create

**Reviewers**: xstockstrat-analysis service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Handler under test: `GetIndicatorSeries` — `app/handlers/servicer.py:4673`; definition built at
  `:4698`; default branch `evaluator._compute_component(comp, closes)` at `:4766`;
  `first_value_bars=warmup.first_value_bars(...)` at `:4786-4788`; per-component `except Exception`
  at `:4791-4797`.
- Fixtures to import, not copy (C-13): from `tests/test_sector_params.py` — `TECH` (`:38`),
  `_rsi_definition(by_sector, default=14.0)` (`:64`, component `rsi`, `params={"period": 5.0}`),
  `_echo_stub` (`:85`, `ComputeIndicator` echoes `req.params["period"]`), `_Unavailable`
  (`grpc.RpcError` with `UNAVAILABLE`, `:292`); from `tests/test_analysis_servicer.py` —
  `make_servicer` (`:46`), `_owned_ctx` (`:73`), `_row_for` (`:677`).
- `make_servicer` passes a `MagicMock` marketdata channel (`tests/test_analysis_servicer.py:66`); set
  `svc._marketdata = MagicMock()` and `svc._marketdata.GetCurrentSector = AsyncMock(...)` per test.
- `GetCurrentSectorResponse(sectors=[SymbolSector(symbol, sector)])` shape used by the existing cache test:
  `tests/test_sector_params.py:345-349`.
- Sector enum: `common_pb2.Sector.SECTOR_ENERGY` (no override entry in the fixture).
- `warmup.first_value_bars` for RSI is `int(period) + 1` (`app/services/warmup.py:141-143`).
- `GetIndicatorSeries` calls `GetFormula` once per custom-formula component
  (`_formula_fundamentals`, `servicer.py:4706-4708`); the existing fault-isolation test stubs
  `GetFormula` (`tests/test_analysis_servicer.py:7165-7167`).
- The `_sector_definition` cache lives on the servicer instance (`servicer.py:1491`); use a fresh
  `make_servicer()` per test.
- ruff `line-length = 100` (`pyproject.toml:38`); comments cap at two lines (root `CLAUDE.md` § How to Act #5).

**Lands with**: `Step 2`

**TDD**: `red-green required` — run the new file on the tree before Step 2 and capture the failures
of `@AC-1`, `@AC-2`, `@AC-3`, `@AC-5`, `@AC-6`; `@AC-4` is a characterization test and passes before
the fix (record it as such).

**Covers**: `AC-1`, `AC-2`, `AC-3`, `AC-4`, `AC-5`, `AC-6`

**Instructions**:
1. Create `tests/test_indicator_series_sector.py` with a module docstring of at most two lines naming
   feature 375 and the values (stored 20, default 14, TECHNOLOGY 10).
2. A local helper `_definition()` returns `_rsi_definition({TECH: 10.0}, default=14.0)` with
   `components[0].params["period"] = 20.0`, `strategy_id="s1"`, and `entry_rule` kept from the
   fixture. A helper `_svc(definition, sector=None, sector_exc=None)` builds `make_servicer()`, sets
   `_strategies_repo.get_by_owner_and_id` to return `_row_for(definition)`, `_indicators = _echo_stub()`,
   and `_marketdata.GetCurrentSector` to return a response for `sector` or raise `sector_exc`.
   A helper `_series(svc, symbol)` awaits `GetIndicatorSeries(GetIndicatorSeriesRequest(strategy_id="s1",
   symbol=symbol, closes=[100.0] * 30), _owned_ctx())` and returns the components by `ref_name`.
3. Tests, one per scenario, each asserting every present point of the `rsi` `value` series equals
   the expected period:
   - `test_ac1_technology_uses_the_sector_value` — sector TECH → 10.
   - `test_ac2_sector_without_entry_uses_default` — `SECTOR_ENERGY` → 14.
   - `test_ac3_lookup_failure_uses_default_without_error` — `sector_exc=_Unavailable()` → 14 and
     `components["rsi"].error == ""`.
   - `test_ac4_no_overrides_unchanged_and_no_sector_rpc` — a definition with the overrides cleared
     (`del d.sector_param_overrides[:]`) → 20 and `svc._marketdata.GetCurrentSector.await_count == 0`.
   - `test_ac5_first_value_bars_follows_resolved_params` — TECH → `first_value_bars == 11`.
   - `test_ac6_failing_component_does_not_affect_override` — add a custom-formula component `bad`
     (`formula_id="f-bad"`); stub `GetFormula` to return a `FormulaDefinition` with no
     `fundamental_inputs` and `ExecuteFormula` to raise; assert `components["bad"].error != ""` and
     `rsi` → 10.
4. All tests `@pytest.mark.asyncio`. Import fixtures from the two existing test modules; define no
   copy of them.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_indicator_series_sector.py -q
```
Before Step 2: 5 failed (`ac1`, `ac2`, `ac3`, `ac5`, `ac6`), 1 passed (`ac4`). The unit's gate is
Step 2's Verification.

---

### Step 2 — service: resolve the current sector once in `GetIndicatorSeries`

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/handlers/servicer.py` — modify

**Reviewers**: xstockstrat-analysis service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `definition = _row_to_strategy_definition(row)` — `app/handlers/servicer.py:4698`, the only
  definition used afterwards by `_formula_fundamentals` (`:4706`), `eval_dates` (`:4713-4725`),
  `_load_fundamentals` / `_load_fundamentals_snapshot` (`:4728-4732`), the component loop (`:4733`)
  and `first_value_bars` (`:4786`).
- `AnalysisServicer._sector_definition(definition, symbol, propagation_meta)` — `servicer.py:1484-1501`:
  no overrides → same object, no RPC (`:1488-1489`); 10-minute per-process cache of the sector
  number (`:1490-1497`); `fetch_current_sector` → `apply_sector` (`:1498-1501`).
- `sector_params.fetch_current_sector` catches `grpc.RpcError` → `(UNSPECIFIED, False)` with a WARN
  (`app/services/sector_params.py:179-189`), so the call cannot fail the RPC on a marketdata error.
- `propagation_meta` is built at the top of the handler (`servicer.py:4682-4686`).
- The six existing current-sector callers use the same call shape (e.g. `servicer.py:4205`, `:6548`).

**Lands with**: `Step 1`

**TDD**: `red-green required` — Step 1's red run is captured before this edit.

**Covers**: —

**Instructions**:
1. Replace `servicer.py:4698` with
   `definition = await self._sector_definition(_row_to_strategy_definition(row), request.symbol, propagation_meta)`
   (wrap to ≤ 100 columns as ruff formats it).
2. In the `GetIndicatorSeries` docstring, add at most one line: current-sector overrides resolve via
   `_sector_definition` (feature 375). Change nothing else (D-1): no other branch, no evaluator, no
   `sector_params` edit.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_indicator_series_sector.py tests/test_sector_params.py tests/test_analysis_servicer.py -q -k "IndicatorSeries or sector" \
  && uv run pytest --cov=app --cov-fail-under=40 -q \
  && uv run ruff check . && uv run ruff format --check .
```
Expected: the new file 6 passed; the full suite passes; ruff clean.

---

### Step 3 — docs: the chart is a current-sector surface

**Status**: `pending`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/docs/sector-overrides.md` — modify

**Reviewers**: xstockstrat-analysis service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `services/xstockstrat-analysis/docs/sector-overrides.md:16-18`: "**Live surfaces** (readiness,
  opportunities, materializer, live loop): the current sector via `GetCurrentSector` (10-min
  per-process cache in the servicer) → `apply_sector`. Strategies without overrides issue no sector RPC."
- Ledger fails.md (feature 193, 2026-10-07): a documented surface list must match the code.

**Lands with**: —

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. In the § Live surfaces bullet (`:16`), add "indicator chart (`GetIndicatorSeries`)" to the
   parenthesised list.
2. Append one sentence to that bullet: the chart draws its whole window with the current sector's
   params, so bars before a reclassification can differ from the backtest, which resolves per bar.
3. No `CLAUDE.md` edit (D-8).

**Verification**:
```bash
grep -n "GetIndicatorSeries" services/xstockstrat-analysis/docs/sector-overrides.md
python3 scripts/check-context-map.py
```
Expected: one match on the § Live surfaces bullet; the context-map check passes.

---

## Deviation Log

- **Step 1** — `@AC-6`'s failing formula raises `RuntimeError("formula boom")` from `ExecuteFormula`,
  not the `_Unavailable` fixture: `_component_error_text` (`app/handlers/servicer.py:7861`) calls
  `.details()` on an `RpcError`, which `_Unavailable` lacks, so that fixture would have failed the
  test for the wrong reason. **Disposition**: in-scope test detail; the scenario is unchanged.
- **Step 2** — the docstring addition is "Overrides use the current sector (feature 375)." rather than
  naming `_sector_definition`, to keep the line within ruff's 100 columns. **Disposition**: wording only.
