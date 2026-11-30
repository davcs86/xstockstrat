# Implementation Spec: fix-sector-override-reset

**Status**: `pending`
**Created**: 2026-11-30
**Feature**: `docs/roadmap/features/374-fix-sector-override-reset/feature.md`
**Total Steps**: 3
**Feature Branch**: `feature/fix-sector-override-reset`

---

## Execution Summary

The fix is the one producer change approved in design D-1: `sector_params.apply_sector` clears
`sector_param_overrides` on the resolved copy it returns, so the evaluator's `sector_by_bar is None`
branch has nothing to re-resolve to the default bucket. Step 1 (service) and Step 2 (test) are one
atomic unit. Step 1 alone turns the existing assertion at `tests/test_sector_params.py:225` red, and
Step 2 replaces that assertion and adds the regression tests. Step 3 (docs) records the resolved-copy
contract and the upgrade effects in `services/xstockstrat-analysis/docs/sector-overrides.md`.

Paths in step bodies are relative to `services/xstockstrat-analysis/` unless they start with `docs/`
or `services/`.

**Measured on this tree (throwaway probe, not committed, deleted before writing this spec):** with the
planned test shapes, `_eval_pair` on a `{TECH: 10}` override computed `ComputeIndicator` `period`
`{14.0}` (the bug). `EvaluateReadiness` and `_compute_opportunities` both computed `{10.0}`, which
confirms the characterization status of `@AC-4` and `@AC-5` (D-8).

### Scenario Coverage (C-15)

| Scenario | Step | Layer | Before the fix |
|---|---|---|---|
| `@AC-1` live loop, current sector has an entry → 10 | 2 | live loop `_eval_pair` (+ unit `evaluate` after `apply_sector`) | **RED** (14) |
| `@AC-2` live loop, sector without an entry → 14 | 2 | live loop `_eval_pair` | passes (14); guard |
| `@AC-3` live loop, lookup failure → 14, completes | 2 | live loop `_eval_pair` | passes (14); guard |
| `@AC-4` `EvaluateReadiness` → 10 | 2 | servicer | passes; characterization (D-8) |
| `@AC-5` opportunity compute → 10 | 2 | servicer `_compute_opportunities` | passes; characterization (D-8) |
| `@AC-6` live == backtest for one sector | 2 | servicer `RunBacktest` + live loop `_eval_pair` | **RED** (live 14, backtest 10) |
| `@AC-7` no overrides → 14, no sector lookup | 2 | live loop `_eval_pair` | passes; guard |

The unit test on the applied copy, and the rewritten `:225` assertion, also fail before the fix.

### Consumer Surfaces (C-14)

There are no UI or Agent code steps. The product spec marks both surfaces "no code change and no
visible change": readiness and opportunity views already show current-sector results (measured above).
The Notify alerts the live loop sends for strategies with overrides change through Step 1 alone, with
no Notify code change.

## Step Dependencies

- Steps 1 and 2 land together (`reference/step-constraints.md` §C): Step 1 changes the shape
  `apply_sector` returns, which turns the existing assertion at `tests/test_sector_params.py:225`
  (`apply_sector(live, ENERGY) is not live`) red. Step 2 replaces it. One commit and one red→green
  cycle: Step 2's new tests are written and run red first, then Step 1 is applied.
- Step 3 requires Steps 1–2: it documents the contract they establish.
- Merge order (D-9, already recorded at `docs/roadmap/features/merge-order.md:132`): 374 merges to
  `main-dev` before 369 `strategy-eval-projection`. No step changes that file.
- The integration PR (`/sdd-execute` final step) carries the release note from design § Open Risks:
  (a) leftover cooldown blocks from `analysis.strategy_cooldowns` rows written under wrong params,
  for up to `cooldown_days` (31 by default); (b) owners of live strategies with overrides should
  review positions opened on those entry alerts, because the matching exit alert may never fire;
  (c) no alert storm: at most one alert per pair on the first cycle. It also promotes `@AC-1`…`@AC-7`
  into the durable suite (C-16), with `@feature-217 @AC-14` PRESERVED unreworded.

---

### Step 1 — service: `apply_sector` returns a copy with no overrides

**Status**: `pending`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/services/sector_params.py` — modify

**Reviewers**: xstockstrat-analysis service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `apply_sector` — `app/services/sector_params.py:102-113`: returns `definition` when
  `not has_overrides(definition)`. Otherwise it `CopyFrom`s it into `out`, writes
  `resolved_params(definition, sector)` into each `comp.params`, and returns `out` with
  `sector_param_overrides` still set.
- The pattern to reuse: `variant_definitions` strips the overrides after its own apply with
  `del v.sector_param_overrides[:]` (`app/services/sector_params.py:126`).
- The overwrite this removes: `app/services/evaluator.py:363-365`
  `if sector_by_bar is None or not sector_params.has_overrides(definition): sector_by_bar =
  [sector_params.UNSPECIFIED] * len(closes)`, then `_assemble_sector_resolved` (`:493-508`) →
  `component_variants` (`sector_params.py:158-176`) overlays `default_value`.
- The only buggy caller: `app/engine/live_loop.py:742-747` (`fetch_current_sector` →
  `apply_sector` → `evaluator.evaluate(definition, bars, None, …)`, no `sector_by_bar`).
- Callers whose behaviour does not change: `servicer._sector_definition`
  (`app/handlers/servicer.py:1484-1501`, applies to the stored definition at `:1495` and `:1501`).
  Its callers `:4205`, `:4486`, `:5386`, `:5524`, `:6153` and `:6548` reach
  `evaluate_conditions_traced` (`evaluator.py:398`), which builds each component with
  `_assemble_component_series(comp, …)` (`:446`, `:465`) and never reads the overrides.
- No production code re-applies a sector to an applied copy (D-4). Running
  `grep -rn "apply_sector" --include=*.py services/` finds only `sector_params.py:102,124`,
  `servicer.py:1495,1501`, `live_loop.py:744` and the tests.
- `variant_definitions` (`:116-128`) stays as it is. Its `del` becomes a no-op for overridden inputs
  (D-5). `warmup.required_prefix_bars` (`app/services/warmup.py:165-171`) and the live-loop warm-up
  (`live_loop.py:605-617`) size on the original definition, before the apply.
- The project limits comments to two lines (root `CLAUDE.md` § How to Act #5). ruff `line-length = 100`
  (`pyproject.toml:38`).

**Lands with**: `Step 2`

**TDD**: `red-green required` — RED is Step 2's `@AC-1`/`@AC-6` and the applied-copy assertions run
on the tree before this edit.

**Covers**: —

**Instructions**:
1. In `apply_sector` (`app/services/sector_params.py:102-113`), after the `for comp in out.components`
   loop and before `return out`, add `del out.sector_param_overrides[:]`. This mirrors `:126`. Leave
   the early `return definition` for a definition without overrides unchanged.
2. Replace the docstring with a constraint of at most two lines (D-10). Suggested text:
   `"""Apply to the stored definition only: the resolved copy carries no overrides, so the evaluator`
   / `computes its params as written. No overrides → the same object."""`
3. Change nothing else: no caller, not the evaluator, not `variant_definitions` (D-5, C-18).

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_sector_params.py -q \
  && ruff check app/services/sector_params.py && ruff format --check app/services/sector_params.py
```
(The unit's full coverage and lint gate is Step 2's Verification.)

---

### Step 2 — test: regression tests at each scenario's layer

**Status**: `pending`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_sector_params.py` — modify

**Reviewers**: xstockstrat-analysis service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Fixtures in this file (C-13 home for the domain): `TECH`/`FIN` (`tests/test_sector_params.py:38-40`),
  `_day_bars` (`:44`), `_row` (sector-history row, `:54`), `_rsi_definition(by_sector, default=14.0)`
  (`:64`, component `rsi` with `params={"period": 5.0}` and override `default_value` 14), `_echo_stub`
  (`:85`, `ComputeIndicator` echoes `req.params["period"]`), `_wire` (`:278-289`, RunBacktest wiring,
  sets `svc._indicators = _echo_stub()`), and `_Unavailable(grpc.RpcError)` (`:292`).
- Assertion to replace: `:225` `assert sector_params.apply_sector(live, common_pb2.Sector.SECTOR_ENERGY) is not live`,
  inside `test_ac14_override_reaches_fundamentals_formula_params` (`:187`).
- The period-set idiom already used here: `{c.args[0].params["period"] for c in svc._indicators.ComputeIndicator.await_args_list}`
  (`:313`, `:328`).
- Live loop: `LiveEvaluationLoop._eval_pair(self, definition, symbol, throttle, deny_entry=False)`
  (`app/engine/live_loop.py:682`), called directly in existing tests
  (`tests/test_live_loop.py:74`; `tests/test_fundamentals_formula_servicer.py:123`).
  `tests/conftest.py:93` `real_live_loop(ingest, indicators, rows, *, config_watcher, marketdata_stub)`
  builds a real loop around `StrategyEvaluator(indicators, ())`. `tests/conftest.py`
  `snapshot_watcher(namespace="analysis", **values)` is the dial-free config. `_eval_pair` evaluates
  via `self._evaluator.for_owner(definition.user_id)` (`live_loop.py:706`), and `owner_metadata`
  raises `ValueError` for an empty owner (`app/identity.py:11-15`). So the live-loop definition needs
  `user_id` set. `_eval_pair` reads `bars_resp.bars` and `bars[-1].time` (`live_loop.py:683-691`,
  `:756`), so it needs real `marketdata_pb2.Bar`s, which `_day_bars` provides.
- `fetch_current_sector` catches `grpc.RpcError` → `(UNSPECIFIED, False)` (`app/services/sector_params.py:179-189`).
- Readiness servicer mock: `tests/test_readiness_cache.py:27` `_cache_svc(bars_by_symbol, strategy_row=None)`
  (sets `svc._marketdata = MagicMock()` and `svc._indicators`). Bars come from
  `tests/test_readiness_opportunities_source_symbol.py:23` `_real_bars(symbol, closes, …)`. The request
  context is `tests/test_analysis_servicer.py:4285` `_ctx(headers)` with `:4293` `_HEADERS`.
- Opportunity servicer mock: `tests/test_analysis_servicer.py:4797` `_materialized_svc(…, watchlists=…, strategies=…, bars=…)`
  and `:4725` `_wl(bindings=[(symbol, strategy_id)])`, called as `svc._compute_opportunities("u1", meta)`
  (e.g. `tests/test_analysis_servicer.py:5551-5556`).
- Strategy-row builder for an arbitrary definition: `tests/test_opportunities_fundamentals_guard.py:54`
  `_row(definition, symbols=None)` (returns `strategy_id`, `display_name`, `active`, `live_enabled`,
  `definition_json`, `created_at`). The header list is `:38` `_META`. Rows are parsed by
  `_row_to_strategy_definition` (`app/handlers/servicer.py:7865-7877`, `json_format.ParseDict`).
- Backtest half of `@AC-6`: `test_run_backtest_snapshots_sector_history_once_and_warns_on_seed`
  (`tests/test_sector_params.py:298-316`) shows the shape. The helpers are `_bar`, `_W_START`, `_DAY`,
  `_windowed_req(definition, *, …, symbols=…)`, `_owned_ctx` and `make_servicer`, all already imported
  from `.test_analysis_servicer` (`:27-36`).
- The probe described in § Execution Summary ran these exact shapes on this tree: live `{14.0}`,
  readiness `{10.0}`, opportunities `{10.0}`.

**Lands with**: `Step 1`

**TDD**: `red-green required`. RED on the tree before Step 1: `@AC-1` (live 14 ≠ 10), `@AC-6`
(live 14 ≠ backtest 10), the applied-copy unit test, and the rewritten `:225` assertion. `@AC-2`,
`@AC-3` and `@AC-7` are fail-safe guards that hold before and after. `@AC-4` and `@AC-5` are
declared characterization tests (D-8, FR-2 regression guard): record "red N/A — characterization" for
them per `.claude/skills/sdd-execute/reference/tdd-gate.md`.

**Covers**: `AC-1, AC-2, AC-3, AC-4, AC-5, AC-6, AC-7`

**Instructions**:
1. **Imports** (extend the existing blocks; relative style as at `:27`):
   - add `_HEADERS`, `_ctx`, `_materialized_svc` and `_wl` to the `.test_analysis_servicer` import;
   - `from .conftest import real_live_loop, snapshot_watcher`;
   - `from .test_opportunities_fundamentals_guard import _META` and `_row as _strategy_row`
     (aliased: this file already defines `_row` for sector-history rows);
   - `from .test_readiness_cache import _cache_svc`;
   - `from .test_readiness_opportunities_source_symbol import _real_bars`.
2. **Replace `:225`** with `assert not sector_params.has_overrides(live)  # resolved copy carries no overrides`.
   Keep `:222-224` as they are.
3. **Local helpers.** Each is used only in this file, so it stays inline (C-13: one consumer). Add them
   in a new section `# ── Current-sector evaluation (feature 374) ──` after
   `test_sector_definition_caches_and_degrades` (`:342-357`):
   - `_current_sector(sector, symbol="XYZ")` → `marketdata_pb2.GetCurrentSectorResponse(sectors=[marketdata_pb2.SymbolSector(symbol=symbol, sector=sector)])`.
   - `_periods(indicators)` → the period set over `indicators.ComputeIndicator.await_args_list` (the `:313` idiom).
   - `_live_definition(by_sector)` → `_rsi_definition(by_sector)` with `user_id = "u1"` (scenario
     one-off; `for_owner` needs a real owner).
   - `_sector_live_loop(*, sector=None, sector_exc=None)` → `md = MagicMock()`;
     `md.GetBars = AsyncMock(return_value=SimpleNamespace(bars=_day_bars(date(2026, 1, 2), date(2026, 3, 31))))`;
     `md.GetCurrentSector = AsyncMock(side_effect=sector_exc)` when `sector_exc` is set, else
     `AsyncMock(return_value=_current_sector(sector))`; `indicators = _echo_stub()`;
     `loop = real_live_loop(MagicMock(), indicators, [], config_watcher=snapshot_watcher(), marketdata_stub=md)`;
     return `(loop, indicators, md)`.
4. **Tests** (each `@pytest.mark.asyncio` except the sync unit test; name the `@AC` in each docstring):
   - `test_apply_sector_returns_resolved_copy_without_overrides` (sync, unit; D-4):
     `d = _rsi_definition({TECH: 10.0, FIN: 12.0})`; `live = sector_params.apply_sector(d, TECH)`.
     Assert `live.components[0].params["period"] == 10.0`, `not sector_params.has_overrides(live)`,
     `len(d.sector_param_overrides) == 1` and `d.components[0].params["period"] == 5.0` (the original
     is untouched), `apply_sector(d, FIN)` → 12.0, and `apply_sector(d, sector_params.UNSPECIFIED)`
     → 14.0.
   - `test_ac1_evaluate_after_apply_sector_uses_sector_value` (unit-level root-cause repro):
     `live = sector_params.apply_sector(_rsi_definition({TECH: 10.0}), TECH)`;
     `stub = _echo_stub()`; `await StrategyEvaluator(stub, ()).evaluate(live, _day_bars(date(2026, 1, 2), date(2026, 1, 31)))`;
     assert `_periods(stub) == {10.0}`.
   - `test_ac1_live_loop_uses_current_sector_override`: `loop, ind, _ = _sector_live_loop(sector=TECH)`;
     `await loop._eval_pair(_live_definition({TECH: 10.0}), "XYZ", throttle=0)`; assert `_periods(ind) == {10.0}`.
   - `test_ac2_live_loop_sector_without_entry_uses_default`: `sector=common_pb2.Sector.SECTOR_ENERGY`,
     same definition → `{14.0}`.
   - `test_ac3_live_loop_sector_lookup_failure_uses_default`: `sector_exc=_Unavailable()`. The
     `_eval_pair` call must not raise. Assert `_periods(ind) == {14.0}` and
     `md.GetCurrentSector.await_count == 1`.
   - `test_ac7_live_loop_without_overrides_skips_sector_lookup`: `d = _live_definition({})`;
     `del d.sector_param_overrides[:]`; `d.components[0].params["period"] = 14.0` (the `:365` pattern);
     `sector=TECH`. Assert `_periods(ind) == {14.0}` and `md.GetCurrentSector.await_count == 0`.
   - `test_ac4_evaluate_readiness_uses_current_sector_override` (characterization):
     `svc = _cache_svc({"XYZ": _real_bars("XYZ", [100.0] * 30)}, strategy_row=_strategy_row(_rsi_definition({TECH: 10.0})))`;
     `svc._indicators = _echo_stub()`; `svc._marketdata.GetCurrentSector = AsyncMock(return_value=_current_sector(TECH))`;
     `await svc.EvaluateReadiness(analysis_pb2.EvaluateReadinessRequest(strategy_id="s", symbols=["XYZ"]), _ctx(_HEADERS))`;
     assert `_periods(svc._indicators) == {10.0}`.
   - `test_ac5_opportunity_compute_uses_current_sector_override` (characterization):
     `svc = _materialized_svc(watchlists=[_wl(bindings=[("XYZ", "s")])], strategies={"s": _strategy_row(_rsi_definition({TECH: 10.0}))}, bars={"XYZ": [100.0] * 30})`;
     replace `svc._indicators` with `_echo_stub()` and set `GetCurrentSector` as above;
     `rows, _ = await svc._compute_opportunities("u1", _META)`; assert `any(r["symbol"] == "XYZ" for r in rows)`
     and `_periods(svc._indicators) == {10.0}`.
   - `test_ac6_live_and_backtest_use_same_sector_params`. Backtest half:
     `bars = [_bar(_W_START + i * _DAY, 100.0 + i) for i in range(-40, 20)]`, then set `b.symbol = "XYZ"` on each;
     `svc = _wire(make_servicer(), bars, sector_resp=marketdata_pb2.GetSectorHistoryResponse(rows=[_row(TECH, datetime(2015, 1, 1, tzinfo=UTC))]))`
     (`source="fmp"`, so no seed warning);
     `await svc.RunBacktest(_windowed_req(_rsi_definition({TECH: 10.0}), symbols=("XYZ",)), _owned_ctx())`;
     `backtest = _periods(svc._indicators)`. Live half: `_sector_live_loop(sector=TECH)` and
     `_eval_pair(_live_definition({TECH: 10.0}), "XYZ", throttle=0)`. Assert
     `_periods(ind) == backtest == {10.0}`.
5. Do not modify any other test file and do not centralize fixtures into `tests/conftest.py`. Each new
   helper has one consumer file.

**Verification**:
```bash
cd services/xstockstrat-analysis \
  && uv run pytest tests/test_sector_params.py -q \
  && uv run pytest --cov=app --cov-fail-under=40 \
  && ruff check . && ruff format --check .
# C-13: no second inline copy of a domain fixture introduced
grep -n "from .conftest\|_strategy_row\|_cache_svc\|_materialized_svc" services/xstockstrat-analysis/tests/test_sector_params.py
```
RED capture (before Step 1): `uv run pytest tests/test_sector_params.py -q -k "ac1 or ac6 or resolved_copy or ac14"`.
It must fail on the period assertions (`{14.0} != {10.0}`) and on `has_overrides`, not on an import
error.

---

### Step 3 — docs: record the resolved-copy contract and upgrade effects

**Status**: `pending`
**Service**: `services/xstockstrat-analysis/docs/`
**Files**:
- `services/xstockstrat-analysis/docs/sector-overrides.md` — modify

**Reviewers**: none

**Codebase Evidence**:
- `services/xstockstrat-analysis/docs/sector-overrides.md:16-18`, the "Live surfaces" bullet: "the
  current sector via `GetCurrentSector` (10-min per-process cache in the servicer) → `apply_sector`.
  Strategies without overrides issue no sector RPC."
- Design § Chosen Approach (O-10: "the resolved copy carries no overrides") and § Open Risks (the
  cooldown and orphaned-exit effects are "addressed by the release note in the integration PR and
  `docs/sector-overrides.md`").
- Cooldown hydration: `app/engine/live_loop.py:324-339` (`hydrate_cooldowns`). The in-position replay
  starts from `False` (`live_loop.py:263`).

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. Append one sentence to the "Live surfaces" bullet (`:16-18`): the resolved copy carries no
   overrides, so the evaluator computes its params as written (a copy that kept overrides would be
   re-resolved to `default_value`).
2. Add one bullet after "Fail-safe", the upgrade note: live-loop decisions for strategies with
   overrides changed with feature 374. Cooldowns recorded before it, in `analysis.strategy_cooldowns`,
   can block a now-correct transition for up to `cooldown_days`, and a position opened on an entry
   alert from before it may get no matching exit alert, so owners should review those positions.
   Keep it to two or three lines.

**Verification**:
```bash
grep -n "carries no overrides" services/xstockstrat-analysis/docs/sector-overrides.md
grep -n "374" services/xstockstrat-analysis/docs/sector-overrides.md
```

---

## Deviation Log

_Populated by /sdd-execute as implementation proceeds._
