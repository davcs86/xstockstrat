# Implementation Spec: eval-parity-comparator-alignment

**Status**: `pending`
**Created**: 2026-12-09
**Feature**: `docs/roadmap/features/387-eval-parity-comparator-alignment/feature.md`
**Total Steps**: 12
**Feature Branch**: `feature/eval-parity-comparator-alignment`

Paths are relative to `services/xstockstrat-analysis/` unless they start with `docs/`.
Evidence verified on `Tree: feature/eval-parity-comparator-alignment@1b4f213d ≡ origin/feature/eval-parity-comparator-alignment`
(`origin/main-dev@0644aa04` is an ancestor).

---

## Execution Summary

The work follows design.md's approach A2 (compare first, then check input identity) in one service,
`xstockstrat-analysis`, from the leaf outwards: (1) the shared `input_identity` helper both sides
call, (2) the comparator tolerance (`threshold` through `_close`, `PARITY_TOLERANCE` = relative 1e-8),
(3) the projection writer storing the identity in the readiness jsonb, (4) the legacy port returning
the identity it read, (5) the readiness handler classifying a mismatch on differing identities as
`not_comparable.bar` and redrawing it, then the operator docs and the 381-mirror check. Each `service`
step is followed by its `test` step, except the writer (Step 5), whose test (Step 8) follows the port pair it also exercises. Only Steps 6+7 are an atomic unit: the port's new return shape
breaks two whole-dict asserts in the port tests.

**Consumer surface (C-14): None — internal/platform-only** (product-spec § Consumer Surface(s)). The
change reaches the 381 gate only through the `analysis.evaluation_legacy_parity` /
`analysis.evaluation_parity` rows and the Loki WARN/report lines, so no UI or agent step exists. This is a
decision, not an omission.

No proto, migration or config key (FR-5/F-07: `PARITY_TOLERANCE` stays a code constant).

### Scenario Coverage (C-15)

| Scenario | Covered by |
|---|---|
| AC-1 | Step 10 |
| AC-2 | Step 10 |
| AC-3 | retired by D-2 (FR-2 dropped); the ID is reserved, no test |
| AC-4 | Step 8 |
| AC-5 | Step 4 |
| AC-6 | Step 4 |
| AC-7 | Step 4 |
| AC-8 | Step 4 |
| AC-9 | Step 10 |
| AC-10 | Step 12 |
| AC-11 | Step 2 (golden digest), Step 7 (port returns it, no `B:SPY`), Step 8 (both sides equal on the real writer and port) |
| AC-12 | Step 10 |
| AC-13 | Step 10 |
| AC-14 | Step 10 |
| AC-15 | Step 10 |
| AC-16 | Step 10 |

## Step Dependencies

- Step 2 [test] covers Step 1 [service].
- Step 3 requires nothing; it is ordered after Step 1 only so that Step 4's pin test can import `IDENTITY_KEY` (created in Step 1) without a later-step reference.
- Step 4 [test] covers Step 3 [service]; it imports `IDENTITY_KEY` from Step 1.
- Step 5 requires Step 1 (`input_identity`, `IDENTITY_KEY`). Its paired test is **Step 8 [test] covers Step 5 [service]**: Step 8's AC-4/AC-11 test also calls the real `LegacyReadinessPort` and needs the port's identity return from Step 6, so the writer test is placed after the port pair. Step 5 passes its own Verification on the existing writer tests alone.
- Steps 6+7 land together: Step 6 changes `LegacyReadinessPort.compute`'s return shape, so the existing whole-dict asserts at `tests/test_legacy_readiness_port.py:125,178` fail until Step 7 pops `IDENTITY_KEY` (§C trigger "changes a return shape … every test call-site edit").
- Step 9 requires Step 1 (`IDENTITY_KEY`) and Step 6 (the port returns the identity). Step 10 [test] covers Step 9 and needs the conftest `seed_result` change it makes itself.
- Step 11 (docs) follows Step 9 so the documented keys and WARN match the code.
- Step 12 (docs, read-only) has no code dependency; the 381 mirror was written at `/sdd-design`.
- Cross-feature: 386 (`indicators-warm-sandbox-pool`) shares `evaluation_legacy_opportunity.py` / `legacy_opportunity_port.py`; this spec edits neither file's code (Step 4 only adds tests to `tests/test_evaluation_legacy_opportunity.py`) — rebase-only.

---

### Step 1 — service: shared `input_identity` helper and `IDENTITY_KEY`

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/jobs/evaluation_inputs.py` — modify

**Reviewers**: Service owner — `xstockstrat-analysis` — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `app/jobs/evaluation_inputs.py:3-6` imports (`logging`, `time`, `OrderedDict`, `UTC, timedelta`) — no `hashlib` yet.
- `app/jobs/evaluation_inputs.py:18-23` "Fixed invariants (design.md § 10), not config keys." block (`WINDOW_DAYS = 400` … `BENCHMARK_CACHE_SIZE = 64`).
- `app/jobs/evaluation_inputs.py:104-115` `_read_bars` returns the proto `Bar` list in received order, filtered to `_bar_time(b) <= day_end`; `:118-122` `load_primary_bars`; `:125-126` `has_session_bar`.
- Proto `Bar` carries `time` (Timestamp, `.seconds`) and `close` (double): `conftest.py:589-591` `marketdata_pb2.Bar(open=c, high=c, low=c, close=c, volume=1000)`; `b.time.FromDatetime(...)`.
- Benchmark dict shape `{source_symbol: [Bar, …]}`, empty series skipped on both sides: `app/jobs/evaluation_strategy.py:232-236`; `app/engine/legacy_readiness_port.py:94-104`.
- Golden value recomputed in this session: `sha256("1796187600|0x1.795c28f5c28f6p+5\n1796274000|0x1.7beb851eb851fp+5\n")` = `02cbea238b3985cab6f7315e27e51a916c35ec9b4ff907a77cd08f02ddaed5f0`; epochs are 2026-12-02/03 05:00 UTC, i.e. `daily_bars(date(2026, 12, 3), 2, closes=[47.17, 47.49])` (`conftest.py:576-593`).

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Add `import hashlib` to the stdlib import block (`:3-6`, keep isort order).
2. After the fixed-invariants block (`:18-23`) add `IDENTITY_KEY = "input_identity"` (design § Assumptions: `"inputs"` collides with `not_comparable.inputs`).
3. After `has_session_bar` (`:125-126`) add `input_identity(symbol, bars, benchmark_bars) -> dict` (D-7, D-11):
   - one helper `_series_identity(series) -> dict` returning `{"digest": sha256("".join(f"{b.time.seconds}|{b.close.hex()}\n" for b in series).encode()).hexdigest(), "last_epoch": series[-1].time.seconds, "last_close": series[-1].close}`, in received order (no sort);
   - result `{"P": _series_identity(bars)}` plus `{f"B:{src}": _series_identity(s) for src, s in sorted((benchmark_bars or {}).items()) if s}` (empty series skipped);
   - `symbol` stays in the signature as the design and AC-11 call it (`input_identity("BAC", bars, {"SPY": []})`); it does not enter the result (keys are `P`/`B:<src>`).
4. Docstring ≤2 lines stating the constraint only (both sides must hash the same series in the same order).

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run python -c "from app.jobs.evaluation_inputs import IDENTITY_KEY, input_identity; print(IDENTITY_KEY)" && ruff check . && ruff format --check .
```

---

### Step 2 — test: golden identity digest and empty-benchmark skip

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_evaluation_inputs.py` — modify

**Reviewers**: Service owner — `xstockstrat-analysis` — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `tests/test_evaluation_inputs.py:18` imports `has_session_bar` from `app.jobs.evaluation_inputs`; `:107-110` `test_has_session_bar_needs_the_last_bar_inside_the_day` uses `daily_bars` from conftest.
- `daily_bars(session, n, *, close=100.0, closes=None)` `tests/conftest.py:576-593`.

**TDD**: `red-green required`

**Covers**: `AC-11`

**Instructions**:
1. Import `IDENTITY_KEY, input_identity` alongside `has_session_bar`.
2. Add `test_ac11_the_input_identity_is_a_literal_per_series_digest`: `bars = daily_bars(date(2026, 12, 3), 2, closes=[47.17, 47.49])`; assert `[(b.time.seconds, b.close) for b in bars] == [(1796187600, 47.17), (1796274000, 47.49)]`; recompute the digest in the test with `hashlib.sha256("1796187600|0x1.795c28f5c28f6p+5\n1796274000|0x1.7beb851eb851fp+5\n".encode()).hexdigest()` and assert it equals the literal `02cbea23…d5f0`; assert `input_identity("BAC", bars, {"SPY": []}) == {"P": {"digest": "02cbea238b3985cab6f7315e27e51a916c35ec9b4ff907a77cd08f02ddaed5f0", "last_epoch": 1796274000, "last_close": 47.49}}` (no `B:SPY` key).
3. Add `test_a_benchmark_series_is_its_own_entry`: with a non-empty `{"SPY": daily_bars(...)}` the result has keys `{"P", "B:SPY"}`; changing only the SPY last close changes `B:SPY.digest` and leaves `P` unchanged; `IDENTITY_KEY == "input_identity"`.
4. C-13: the AC-11 bar literals have one consumer here (Steps 7/8/10 build their bars through `daily_bars` with the same closes, not by copying this literal) — inline is compliant.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_evaluation_inputs.py -q && uv run pytest --cov=app --cov-fail-under=40 -q && ruff check . && ruff format --check .
```

---

### Step 3 — service: comparator tolerance (`threshold` through `_close`, relative 1e-8)

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/jobs/evaluation_parity.py` — modify

**Reviewers**: Service owner — `xstockstrat-analysis` — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `app/jobs/evaluation_parity.py:27` `PARITY_TOLERANCE = 1e-9` (in the "Fixed invariants … not config keys" block `:22-28`).
- `:96-99` `_close(a, b)` → `math.isclose(a, b, rel_tol=PARITY_TOLERANCE, abs_tol=0.0)`, `None` equal only to `None`.
- `:103` docstring "values within a relative 1e-9"; `:119-124` exact `!=` on `(state, fn, threshold)`; `:125` `_close(lhs_value)`.
- Callers: 369 `_compare` `:364`; 385 readiness `app/jobs/evaluation_legacy_readiness.py:249`; opportunity `_views_equal` `app/jobs/evaluation_legacy_opportunity.py:26,165` (inherits the new tolerance, no edit — FR-5, D-2).
- Thresholds are always floats with 0.0 as the sentinel (D-3; `evaluator.py:1147-1156`), so `_close(None, None)` is never the threshold path in practice and stays correct if it is.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `:27` → `PARITY_TOLERANCE = 1e-8` (D-2). It stays a module constant (FR-5, F-07).
2. `:103` docstring → "Design § 7 equality: counts, flags and leaf shape equal; values within PARITY_TOLERANCE (relative)."
3. `:119-124` → compare `(x.get("state"), x.get("fn")) != (y.get("state"), y.get("fn"))` exactly, then `if not _close(x.get("threshold"), y.get("threshold")): return False`, keeping the `:125` `lhs_value` check (FR-4, D-3).
4. Do not touch `_READINESS_REASONS` (`:94`) or the 369 `window` reason (369 @AC-57/@AC-66 PRESERVE).

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_evaluation_parity.py -q && ruff check . && ruff format --check .
```

---

### Step 4 — test: threshold tolerance, the identity pin, and conviction tolerance

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_evaluation_parity.py` — modify
- `services/xstockstrat-analysis/tests/test_evaluation_legacy_opportunity.py` — modify

**Reviewers**: Service owner — `xstockstrat-analysis` — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `tests/test_evaluation_parity.py:381-390` `test_readiness_equality_uses_a_relative_tolerance` (1e-12 equal, 1e-6 unequal — both still hold at 1e-8); `_trace(symbol, *, passing=1, conviction=0.5, lhs=1.0)` `:110-126` builds one condition with `"threshold": 30.0`.
- `tests/test_evaluation_legacy_opportunity.py:142-174`: `_classify(legacy, projection, ...)`, `_report(*results)`, `_legacy(strategy_id, symbol, **kw)` (default `conviction=0.5`), `_proj(strategy_id, symbol, **kw)` (default `conviction=0.5`); `test_a_field_difference_is_an_unexplained_mismatch` `:167-173` is the mismatch pattern.
- Conviction compare: `app/jobs/evaluation_legacy_opportunity.py:165` `_close(a[0], b[0]) and a[1:] == b[1:]`.

**TDD**: `red-green required` (AC-5 and AC-7 fail on the pre-Step-3 tree: exact `!=` on threshold; relative 1.7e-9 > 1e-9)

**Covers**: `AC-5, AC-6, AC-7, AC-8`

**Instructions**:
1. `test_evaluation_parity.py` — add `test_ac5_ac6_threshold_uses_the_relative_tolerance`: from `_trace("AAPL")`, set the condition's `threshold` to `216.67614999999998` on one side and `216.67615` on the other → `readiness_equal` is `True` (AC-5); `216.676` vs `216.677` → `False` (AC-6).
2. Add `test_readiness_equal_ignores_the_input_identity` (design Open Risk "comparator step"): import `IDENTITY_KEY` from `app.jobs.evaluation_inputs`; `x = _trace("AAPL")`; assert `readiness_equal(x, {**x, IDENTITY_KEY: {"P": {"digest": "d", "last_epoch": 1, "last_close": 1.0}}}) is True`.
3. Assert `evaluation_parity.PARITY_TOLERANCE == 1e-8` in one of the above (FR-5 pin).
4. `test_evaluation_legacy_opportunity.py` — add `test_ac7_conviction_noise_within_the_tolerance_is_compared`: `_classify([_legacy("s1", "RHP", conviction=0.8722605736685058)], [_proj("s1", "RHP", conviction=0.872260572156325)])` → `mismatches == 0` and the pair counted in `legacy["compared"]`; `report = _report(result)` has no `"not_comparable.bar"` key anywhere in `report` (check the top level and every nested dict) (AC-7, FR-2 dropped).
5. Add `test_ac8_a_conviction_difference_above_the_tolerance_is_a_mismatch`: convictions `0.8722` vs `0.8730` → `report["mismatches"] == 1` and `report["counts"] is False`.
6. C-13: the RHP/threshold literals are scenario one-offs with one consumer each — inline is compliant.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_evaluation_parity.py tests/test_evaluation_legacy_opportunity.py -q && uv run pytest --cov=app --cov-fail-under=40 -q && ruff check . && ruff format --check .
```

---

### Step 5 — service: the projection stores `input_identity` in its ok readiness traces

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/jobs/evaluation_strategy.py` — modify
- `services/xstockstrat-analysis/app/jobs/evaluation_symbol.py` — modify

**Reviewers**: Service owner — `xstockstrat-analysis` — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `app/jobs/evaluation_strategy.py:22` `from app.jobs.evaluation_inputs import InputOutage`.
- `:80-103` frozen dataclass `StrategyOutcome` (last field `exit_readiness: dict | None = None` `:103`); every construction is keyword-only (`evaluation_strategy.py:307,315,337`; `evaluation_symbol.py:144`; no `asdict`/`fields()` use in `app/` or `tests/`).
- `:232-236` benchmark dict built from the sorted pre-sector `source_symbol` set, empty series skipped; `:279` `all_series = [bars, *benchmark_bars.values()]`; ok return `:315-331` (`exit_readiness=exit_trace` `:330`); `_unreadable` `:334` and the exception return `:307` carry no identity.
- `app/jobs/evaluation_symbol.py:14-21` imports from `app.jobs.evaluation_inputs`; `:103` `_JSON_COLUMNS = {"entry_readiness", "exit_readiness"}`; `:132-136` `_column` (`json.dumps(value)` for JSON columns); called per column at `:173`.
- Consumers read named keys only (D-6): `app/handlers/servicer.py:7053-7072` `_readiness_to_proto`; `app/engine/projection_opportunities.py:235-236`; `app/repositories/strategy_eval_results.py:51-52`; `evaluation_parity.py:102-127`.
- An absent exit rule yields a truthy `_empty_readiness(symbol)` trace (`tests/test_evaluation_strategy.py:123`), so it carries the identity too; `{}` traces never do.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `evaluation_strategy.py:22` → `from app.jobs.evaluation_inputs import InputOutage, input_identity`.
2. Add `input_identity: dict | None = None` as the last `StrategyOutcome` field (after `:103`).
3. Right after `:279` compute `identity = input_identity(symbol, bars, benchmark_bars)` inside the same `try`; pass `input_identity=identity` only in the ok return (`:315-331`). The exception return (`:307`) and `_unreadable` (`:334`) leave it `None`.
4. `evaluation_symbol.py` — add `IDENTITY_KEY` to the `:14-21` import; in `_column` (`:132-136`), for `name in _JSON_COLUMNS`, merge `{**value, IDENTITY_KEY: outcome.input_identity}` only when `value` is truthy and `outcome.input_identity is not None`, then `json.dumps` as today. `{}` and `None` values are unchanged (D-11: the handler skips falsy readiness, `evaluation_legacy_readiness.py:159`).
5. `StrategyOutcome.entry_readiness`/`exit_readiness` themselves stay identity-free (the merge is at the write edge), so `tests/test_evaluation_strategy.py:426` and `tests/test_projection_read_path.py:617` trace-equality tests keep passing.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_evaluation_strategy.py tests/test_evaluation_symbol_job.py tests/test_projection_read_path.py -q && ruff check . && ruff format --check .
```

---

### Step 6 — service: the legacy port returns the identity of the bars it read

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/engine/legacy_readiness_port.py` — modify

**Reviewers**: Service owner — `xstockstrat-analysis` — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `app/engine/legacy_readiness_port.py:77-83` lazy import (`BenchmarkBars, InputOutage, has_session_bar, load_primary_bars`) with the comment "Lazy: app.jobs imports the parity job, which imports this module."
- `:88` `bars = await load_primary_bars(...)`; `:94-104` `benchmark_bars` (sorted `source_symbol`, empty series skipped); `:105` `benchmark_epoch = …`.
- `:150` `return staged["readiness_json"]` — the only return; signature `:63-75` unchanged.
- Single caller: `app/jobs/evaluation_legacy_readiness.py:219`; `app/main.py:268` only constructs the port.

**Lands with**: `Step 7`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Add `IDENTITY_KEY` and `input_identity` to the lazy import (`:78-83`).
2. After `:105` compute `identity = input_identity(symbol, bars, benchmark_bars)`.
3. `:150` → `return {**staged["readiness_json"], IDENTITY_KEY: identity}` (D-11). Update the `:76` docstring to say the dict also carries the input identity.

**Verification** (union with Step 7):
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_legacy_readiness_port.py -q && ruff check . && ruff format --check .
```

---

### Step 7 — test: port identity, and whole-dict asserts exclude it

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_legacy_readiness_port.py` — modify

**Reviewers**: Service owner — `xstockstrat-analysis` — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `tests/test_legacy_readiness_port.py:117-127` `test_a_full_pair_matches_the_shared_compute_on_stored_bars` (`assert readiness == await _expected(...)` `:125`); `:172-179` `test_ac53_an_empty_stored_benchmark_computes_without_it` (`:178`); `_compute(port, definition, symbol="AAPL")` `:70-81`; `SPY_SMA` `:35`; `_bars()` `:47-48`.

**Lands with**: `Step 6`

**TDD**: `red-green required`

**Covers**: `AC-11`

**Instructions**:
1. At `:125` and `:178` compare `{k: v for k, v in readiness.items() if k != IDENTITY_KEY}` (or `readiness.pop(IDENTITY_KEY)` first) with `_expected(...)`.
2. In `test_ac53_an_empty_stored_benchmark_computes_without_it` also assert `readiness[IDENTITY_KEY] == input_identity("AAPL", _bars(), {})` and `"B:SPY" not in readiness[IDENTITY_KEY]` (AC-11: no `B:SPY` key for an empty SPY series).
3. Add `test_ac11_the_port_returns_the_identity_of_its_bars`: `port, _ = _port({"BAC": daily_bars(date(2026, 12, 3), 2, closes=[47.17, 47.49])})` with `day_start`/`day_end` of 2026-12-03 (05:00 UTC / next day 04:59:59 UTC) → `readiness[IDENTITY_KEY]` equals the AC-11 literal; with a non-empty SPY benchmark the keys are `{"P", "B:SPY"}`.

**Verification** (union with Step 6):
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_legacy_readiness_port.py -q && uv run pytest --cov=app --cov-fail-under=40 -q && ruff check . && ruff format --check .
```

---

### Step 8 — test: the writer stores the identity; both paths read S's own bar

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_evaluation_strategy.py` — modify
- `services/xstockstrat-analysis/tests/test_evaluation_symbol_job.py` — modify

**Reviewers**: Service owner — `xstockstrat-analysis` — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `tests/test_evaluation_strategy.py:84-108` `_evaluate(row, bars, *, md=None, …)`; `:111-126` `test_a_plain_strategy_returns_a_success_outcome`; `:174-188` unreadable outcome (`MARKER`); `:390-396` `test_bar_epoch_and_first_bar_time_span_the_benchmark` (SPY benchmark via `eval_marketdata_stub(bars={"SPY": …})` and `_bench()`).
- `tests/test_evaluation_symbol_job.py` (`pytestmark = pytest.mark.real_pg`): `_definition(entry, exit_, components)` `:44`, `_identity` echo compute `:54`, `_handler(md=None, stub=None, **cfg)` `:69`, `_run(pool, handler, symbol, *, epoch=EPOCH)` `:79`, `_results(pool, **where)` `:86`; `test_ac4_every_active_strategy_gets_a_row_and_the_marker_completes` `:120-131`.
- `seed_session(pool, session, *, users, universe, bars, …)` `tests/conftest.py:600-681` writes `data_stage_runs` with `day_start = session 05:00 UTC`, `day_end = session+1 04:59:59 UTC`; `daily_bars` stamps bars at 05:00 UTC (`:576-593`), so `has_session_bar` holds.
- Real legacy port wiring: `tests/test_legacy_readiness_port.py:41-44` `_identity`, `:56-67` `_port(bars, …)` → `(LegacyReadinessPort(svc), svc)` over `make_servicer()` + `eval_marketdata_stub` + `eval_indicators_stub(compute=_identity)`; cross-module test-helper imports have precedent (`from tests.test_analysis_servicer import make_servicer`, `from tests.test_live_loop_telemetry import metric_sum`).

**TDD**: `red-green required`

**Covers**: `AC-4, AC-11`

**Instructions**:
1. `test_evaluation_strategy.py` — extend `test_a_plain_strategy_returns_a_success_outcome` (or add a sibling) asserting `out.input_identity == input_identity("AAPL", bars, {})`; in the SPY-benchmark test assert `set(out.input_identity) == {"P", "B:SPY"}`; in the unreadable test (`:174-188`) assert `out.input_identity is None`.
2. `test_evaluation_symbol_job.py` — add `test_ac4_ac11_both_paths_read_the_session_bar_and_hash_it_alike(evaluation_pg)`, session `date(2026, 12, 3)`, epoch `"2026-12-03#1"`:
   - `seed_session(evaluation_pg, date(2026, 12, 3), users=["u1"], universe=[("u1", "BAC", False)], bars=["BAC"])`; strategy `dip_buyer_vol_stop` with component `{"ref_name": "px", "kind": "COMPONENT_KIND_BUILTIN_INDICATOR", "indicator": "SMA", "params": {"period": 1.0}}` and entry rule `{"fn": "<", "lhs": "px", "rhs": 50}`;
   - bars `daily_bars(date(2026, 12, 3), 2, closes=[47.17, 47.49])` served by `eval_marketdata_stub(bars={"BAC": bars})` to both the symbol handler and `_port(...)` from `tests.test_legacy_readiness_port`;
   - run the symbol handler; read the stored row (`_results(..., symbol="BAC", bar_date=date(2026, 12, 3))`); its `entry_readiness` px condition `lhs_value == 47.49` (AC-4, projection side) and `entry_readiness["input_identity"]` equals the AC-11 literal (`P` only, digest `02cbea23…d5f0`, `last_epoch` 1796274000, `last_close` 47.49);
   - call `port.compute(...)` with the `day_start`/`day_end` read from `analysis.data_stage_runs` for that session; its px `lhs_value == 47.49` (AC-4, legacy side) and its `"input_identity"` equals the stored one (AC-11, both sides).
3. Add `test_a_failed_or_empty_trace_stores_no_identity(evaluation_pg)`: an `{}` trace and a `formula_unreadable` row are stored without `input_identity` (D-11).
4. C-13: the BAC bar closes are a scenario value with consumers in Steps 2, 7, 8 and 10, each built through the canonical `daily_bars` helper with its own closes (Step 10 uses `[46.95, 47.17]`), not a shared literal object — no new conftest fixture.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_evaluation_strategy.py tests/test_evaluation_symbol_job.py -q && uv run pytest --cov=app --cov-fail-under=40 -q && ruff check . && ruff format --check .
```

---

### Step 9 — service: readiness handler — compare first, `not_comparable.bar` redraw, report-only keys

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/jobs/evaluation_legacy_readiness.py` — modify
- `services/xstockstrat-analysis/app/telemetry.py` — modify

**Reviewers**: Service owner — `xstockstrat-analysis` — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `app/jobs/evaluation_legacy_readiness.py:25` imports `readiness_equal`; `:150` `buckets = Counter()`; `:196-200` `per_strategy` (all pairs at 0), `per_fn`, `compared = mismatches = redraws = 0`, `reasons = Counter()`, `details`.
- Loop `:209-261`: finality `:213-215` (in-slot, before compute); `try` + `asyncio.timeout(PER_PAIR_S)` + `port.compute(...)` `:217-229`; `except (Redraw, TimeoutError)` `:230-244` (`redraws += 1`, `reasons[reason] += 1`, WARN `:234-239`, `REDRAW_CAP` `:240-242`, `p = d.next_in(stratum)`); compare `:245-261` (`readiness_equal(p.readiness, legacy)` `:249`).
- Report `:263-279` (`counts = not truncated and compared >= MIN_COMPARED and mismatches == 0`; `buckets` emitted as `dict(sorted(buckets.items()))` — a Counter read inserts no key); mismatch WARN pattern `:282-283` `log.warning("evaluation legacy parity mismatch: %s", json.dumps(detail, sort_keys=True))`; results map `:284-294`.
- `Redraw(reason)` `app/engine/legacy_readiness_port.py:20-25`; existing port reasons `bars`, `benchmark`, `fundamentals`, `bars_error` (`:90,92,102,117,149`) — `bar` is new and distinct.
- `app/telemetry.py:770-778` `record_evaluation_parity` docstring (385 result list ends `… projection_only | redraw.`).
- `PARITY_DETAIL_LIMIT = 100` `app/jobs/evaluation_parity.py:26` bounds `details`, which now carry the identities (design Open Risk "handler step": accepted growth, no new cap).

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Import `IDENTITY_KEY` from `app.jobs.evaluation_inputs` (module-level is safe here: `app.jobs.evaluation_inputs` does not import this module).
2. Add module function `identity_diff(stored, legacy) -> list` (D-12): a non-dict side, or a series entry that is not a dict with a `digest`, counts as `None`; if either whole side is `None`/invalid return `[]`. Over the sorted union of series keys, a key with differing `digest`, or present on one side only, yields `{"series": key, "projection input identity (stored at evaluation)": <entry or None>, "legacy input identity": <entry or None>, "last_bar_differs": <bool>}`, where `last_bar_differs` is `True` for a one-sided series and otherwise `(a["last_epoch"], float(a["last_close"]).hex()) != (b["last_epoch"], float(b["last_close"]).hex())` (D-15(a), exact).
3. Initialise `unchecked_identity = 0`, `per_strategy_bar = Counter()`, `per_fn_bar = Counter()` beside `:196-200`.
4. Inside the `try` (`:217-229`), after `legacy = await port.compute(...)` (D-10, D-12):
   - `stored = p.readiness.get(IDENTITY_KEY)`; if it is not a dict with at least one valid series entry, `unchecked_identity += 1`;
   - `equal = readiness_equal(p.readiness, legacy)`;
   - if not `equal` and `(diff := identity_diff(stored, (legacy or {}).get(IDENTITY_KEY)))`: `log.warning("evaluation legacy parity bar: %s", json.dumps({"session": session.isoformat(), "user_id": p.user_id, "strategy_id": p.strategy_id, "symbol": p.symbol, "rule": p.rule, "series": diff}, sort_keys=True))`, then `raise Redraw("bar")`.
5. In the `except` path (`:230-244`), after `reasons[reason] += 1`, add `if reason == "bar":` → `buckets["not_comparable.bar"] += 1`, `per_strategy_bar[f"{p.user_id}/{p.strategy_id}"] += 1`, `for fn in p.fns: per_fn_bar[fn] += 1`. Cap and `next_in` are unchanged, so `buckets["not_comparable.bar"] == reasons["bar"]` always (D-4, overlapping not additive).
6. `:249` uses `equal` instead of a second `readiness_equal` call.
7. Report (`:264-279`) adds, always emitted (D-17): `"unchecked_identity": unchecked_identity`, `"per_strategy_bar": dict(sorted(per_strategy_bar.items()))`, `"per_fn_bar": dict(sorted(per_fn_bar.items()))` (nonzero entries only by construction), `"bar_only_strategies": sorted(k for k, n in per_strategy_bar.items() if n and per_strategy.get(k, 0) == 0)`. `counts` (`:263`) is unchanged — none of these keys feed it (D-9, D-13).
8. Results map (`:284-291`) gains `"not_comparable_bar": buckets["not_comparable.bar"]` (Counter read; no key inserted).
9. `app/telemetry.py:771-777` docstring: add `not_comparable_bar` to the 385 result list and append "`not_comparable_bar` and `redraw` are overlapping, not additive."
10. Do not change `PER_PAIR_S`, `SAMPLE_SIZE`, `REDRAW_CAP`, `MIN_COMPARED` (`:32-36`; product-spec Out of Scope).

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_evaluation_legacy_readiness.py tests/test_evaluation_telemetry.py tests/test_job_handler_contract.py -q && ruff check . && ruff format --check .
```

---

### Step 10 — test: the `bar` bucket, report-only keys and AC-9 on the real handler

**Status**: `pending`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/conftest.py` — modify
- `services/xstockstrat-analysis/tests/test_evaluation_legacy_readiness.py` — modify

**Reviewers**: Service owner — `xstockstrat-analysis` — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `tests/conftest.py:713-759` `seed_result(pool, user_id, strategy_id, symbol, bar_date, **fields)`; `:743` `row["computed_at"] = None`; `:744` `row.update(fields)`; `:745-747` JSON-encodes the readiness columns.
- `tests/test_evaluation_legacy_readiness.py` (`pytestmark = pytest.mark.real_pg`, `S = date(2026, 12, 16)`): `_readiness(conviction, fn)` `:22-28`; `FakePort(stored, *, inputs, outcomes)` `:78-99` (`outcomes` maps symbol → dict | exception | `"hang"`; default `self.stored.get(symbol)` carries no identity; `computed` records symbols); `_seed(pool, strategy_id, symbols, *, readiness, definition, stale)` `:103-114` (user hard-coded `"u1"`); `_session(pool)` `:117-118`; `_run(pool, port, settings)` `:121-124` (epoch `S`); `_report(pool, aspect)` `:127-134` (session `S`); finality-row insert pattern `:140-144`; truncation pattern `test_ac41_systemic_failure_truncates_only_the_readiness_row` `:224-240`; `_hash_order` `:31-35`.
- Real port + fake marketdata: `tests/test_legacy_readiness_port.py:41-44,56-67` (`_identity`, `_port`); `daily_bars` `conftest.py:576-593`; `eval_strategy_row` `conftest.py:864-886` builds a `definition_json` dict with real components.
- Report row PK `(session_date, aspect)` and insert-once writer: `app/jobs/evaluation_legacy_report.py:14-19`; `EXISTS_SQL` short-circuit `evaluation_legacy_readiness.py:139-140`.

**TDD**: `red-green required`

**Covers**: `AC-1, AC-2, AC-9, AC-12, AC-13, AC-14, AC-15, AC-16`

**Instructions**:
1. `conftest.py` `seed_result`: between `:743` and `:744` insert, exactly as design.md § Symbols:
   ```python
   identity = fields.pop("input_identity", None)
   row.update(fields)
   if identity is not None:
       for col in ("entry_readiness", "exit_readiness"):
           if isinstance(row[col], dict) and row[col]:
               row[col] = {**row[col], IDENTITY_KEY: identity}
   ```
   with `from app.jobs.evaluation_inputs import IDENTITY_KEY` imported **locally inside `seed_result`** (D-17). Update its docstring (`input_identity=` merges into non-empty traces only).
2. Helpers: give `_seed` a `user_id="u1"` kwarg and `_session`/`_run`/`_report` a `session=S` kwarg (defaults keep every existing test unchanged). Add a local `_ident(p_close, *, epoch=1796274000, extra=None)` builder returning `{"P": {"digest": …, "last_epoch": epoch, "last_close": p_close}, **(extra or {})}` for FakePort cases (one consumer file → inline, C-13).
3. Tests (each name carries its `acN`):
   - **AC-1** `test_ac1_a_mismatch_on_different_inputs_is_bar_and_redrawn`: session `date(2026, 12, 3)`; user `80880990-2b79-4d85-8761-d8d9102c2efb`, strategy `dip_buyer_vol_stop`, BAC and CRI with `_readiness(fn="<")` (one stratum), BAC stored px `lhs_value` 47.49 with `input_identity=_ident(47.49)`; `FakePort` `outcomes`: BAC → px 47.17 with `_ident(47.17)` (different digest), CRI → its stored readiness plus the same identity. Assert `compared == 1`, `mismatches == 0`, `unexplained == 0`, BAC not in `details`, `buckets["not_comparable.bar"] == 1`, `redraw_reasons == {"bar": 1}`, and the caplog WARN `evaluation legacy parity bar` JSON has `session` `"2026-12-03"`, `symbol` `"BAC"`, one series `"P"` with `last_bar_differs` true, projection `last_close` 47.49, legacy `last_close` 47.17. Holds whichever pair hashes first (design § Assumptions).
   - **AC-2** `test_ac2_equal_inputs_that_decide_differently_stay_a_mismatch`: LRCX `squeeze_breakout_trend`, equal identities (`_ident(196.40)` both), projection `passing_conditions` 0 vs legacy 1 → in `compared` and `mismatches`, no `not_comparable.bar` key, `counts is False`.
   - **AC-13** `test_ac13_differing_inputs_with_matching_readiness_are_compared`: identities `_ident(47.49)` vs `_ident(47.17)`, readiness equal (`passing 1`, `total 2`) → compared, not a mismatch, no `not_comparable.bar` bucket, no `"bar"` in `redraw_reasons`.
   - **AC-14** `@pytest.mark.parametrize("lrcx, unchecked, mismatches, counts", [(0, 50, 0, True), (1, 51, 1, False)])` `test_ac14_pairs_without_a_stored_identity_are_compared_as_under_385`: 50 agreeing pairs with no identity (default `_seed`) plus, when `lrcx`, one LRCX `squeeze_breakout_trend` pair whose `passing_conditions` differ → `unchecked_identity`, `mismatches`, `counts` as tabled; no `not_comparable.bar`; `per_strategy_bar == {}`; `bar_only_strategies == []`.
   - **AC-15** `test_ac15_a_one_sided_series_is_a_difference_and_bar_only`: only AAPL in stratum (`u1`, `bench-rel`, `crosses_above`); stored identity `{"P": X, "B:SPY": Y}`, legacy `{"P": X}`; convictions 0.61 vs 0.62 → `buckets["not_comparable.bar"] == 1`, `per_strategy_bar == {"u1/bench-rel": 1}`, `per_fn_bar == {"crosses_above": 1}`, `bar_only_strategies == ["u1/bench-rel"]`, `per_strategy["u1/bench-rel"] == 0`, WARN series `"B:SPY"` with legacy `null` and `last_bar_differs` true.
   - **AC-16** `test_ac16_finality_is_checked_before_identity`: an `adjusted` finality row for BAC (pattern `:140-144`) and differing identities → `buckets == {"not_comparable.finality": 1}` (no `not_comparable.bar`), `"BAC" not in port.computed`.
   - **AC-12** `test_ac12_a_close_upserted_after_evaluation_is_bar_on_the_real_port`: session `date(2026, 12, 3)`, no finality row; strategy `dip_buyer_vol_stop` seeded with `eval_strategy_row(...)["definition_json"]` holding the real `px` SMA(1) component and entry rule `{"fn": "<", "lhs": "px", "rhs": 50}` (the `_seed` default `{"note": …}` has no `px`); build the stored row by running the real port (`_port` from `tests.test_legacy_readiness_port`) on `daily_bars(date(2026, 12, 3), 2, closes=[47.17, 47.49])` and seeding its readiness (minus `IDENTITY_KEY`) with `input_identity=` its identity (the AC-11 identity); run the handler with a second real port over `daily_bars(date(2026, 12, 3), 2, closes=[46.95, 47.17])` (standing for the `marketdata_repo.go:88-93` upsert) → `buckets["not_comparable.bar"] == 1`, `mismatches == 0`, WARN series `"P"` with `last_epoch` 1796274000 on both sides, projection `last_close` 47.49, legacy 47.17.
   - **AC-9** `test_ac9_existing_reports_are_not_rewritten`: insert a 2026-12-03 `readiness` row (`counts` false, a report without the four keys) into `analysis.evaluation_legacy_parity`; capture `report::text`; run the handler for session `date(2026, 12, 4)`; the 12-03 `report::text` is byte-identical, and only the 12-04 report carries `unchecked_identity`, `per_strategy_bar`, `per_fn_bar`, `bar_only_strategies`.
   - **Cap** `test_a_hundred_bar_redraws_truncate`: ≥101 pairs in one stratum, every FakePort outcome mismatching with a differing identity → `truncated is True`, `redraw_reasons["bar"] == 100 == buckets["not_comparable.bar"]`, `counts is False` (design § Tests, `REDRAW_CAP`).
   - **identity_diff** unit tests (no DB; mark them so `real_pg` does not apply, or put them before `pytestmark` usage as the `draw` tests do): `None`/non-dict side → `[]`; entry without `digest` counts as `None`; equal digests → `[]`; same digest list order is sorted by series key.
4. Existing tests must still pass unchanged (they seed no identity → `unchecked_identity` counts, `buckets` unchanged).
5. C-13: identities and closes are scenario one-offs in this one file; `seed_result` (the canonical home) gains the `input_identity=` parameter instead of inline INSERTs (fails.md:4540: projection side stays `real_pg`).

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_evaluation_legacy_readiness.py tests/test_evaluation_legacy_opportunity.py tests/test_evaluation_parity.py -q && uv run pytest --cov=app --cov-fail-under=40 -q && ruff check . && ruff format --check .
```

---

### Step 11 — docs: operator docs for the `bar` bucket and the tolerance

**Status**: `pending`
**Service**: `xstockstrat-analysis` (docs)
**Files**:
- `services/xstockstrat-analysis/docs/evaluation.md` — modify

**Reviewers**: none

**Codebase Evidence**:
- `docs/evaluation.md:155` "…recomputes legacy readiness on stored-only inputs (`LegacyReadinessPort`) and compares with `readiness_equal`."; `:157` finality-`adjusted` → `not_comparable{finality}`; `:158` redraw list "(cap 100)"; `:159` `counts = …`; `:160-161` "Both reports carry every bucket, … compared counts including zeros"; `:208` row `evaluation legacy parity redraw`; `:237` "parity detail bound, tolerance | 100 per aspect, relative 1e-9".

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions** (text per design.md § docs/evaluation.md edits):
1. `:155` → "…compares with `readiness_equal` first. A mismatch whose per-series `input_identity` differs from the stored one is `not_comparable{bar}` and is redrawn; it counts against the cap and in `redraw_reasons.bar`, and the two overlap rather than add. A row with no stored identity is compared as before and counted in `unchecked_identity`."
2. `:157` → finality is "checked before identity".
3. `:159` append "`unchecked_identity`, `per_strategy_bar`, `per_fn_bar` and `bar_only_strategies` are report-only."
4. `:160-161` → "…compared counts including zeros (except the readiness `per_strategy_bar`/`per_fn_bar`, nonzero only)".
5. `:208` meaning gains "or reason `bar`: inputs differed on a mismatch" — name `bar` as distinct from the port's `bars`/`bars_error`.
6. New row after `:208`: "`evaluation legacy parity bar` | WARN | a mismatch on differing input identity, per series and side | verify the closes in the WARN; no action unless soak triggers T1–T4 fire; on T2 grep for `B:*` series".
7. `:237` → "100 per aspect, relative 1e-8 (`PARITY_TOLERANCE`: conviction, lhs_value, threshold)".

**Verification**:
```bash
grep -n "not_comparable{bar}\|unchecked_identity\|evaluation legacy parity bar\|relative 1e-8" services/xstockstrat-analysis/docs/evaluation.md && ! grep -n "relative 1e-9" services/xstockstrat-analysis/docs/evaluation.md
```

---

### Step 12 — docs: verify the 381 amendment mirror (read-only)

**Status**: `pending`
**Service**: `docs/roadmap/features/` (cross-feature check)
**Files**:
- none (read-only check; the mirror was written at `/sdd-design` onto `feature/pipeline-cutover`)

**Reviewers**: none

**Codebase Evidence**:
- `git show origin/feature/pipeline-cutover:docs/roadmap/features/381-pipeline-cutover/design.md` → `:1` "rev 28 … amended by … 387 rulings 2026-12-09"; `:143` "`PARITY_TOLERANCE` = relative 1e-8 (387 D-2/D-3)"; `:148` "Input identity (387 D-6/D-7/D-10/D-12; *amended by 387, verbatim from 387 design.md Appendix*)"; `:158` cap property; `:162` `bar_only_strategies`; `:200-201` § 2.3 amendment (verified this session).
- Source text: `docs/roadmap/features/387-eval-parity-comparator-alignment/design.md` § Appendix.

**TDD**: `N/A (docs, read-only)`

**Covers**: `AC-10`

**Instructions**:
1. Fetch `origin/feature/pipeline-cutover` and confirm every AC-10 phrase is present in 381's design.md: `not_comparable.bar`, `PARITY_TOLERANCE = relative 1e-8`, `a session that counts under 385 counts under 387`, `unchecked_identity`, `per_strategy_bar`, `per_fn_bar`, `bar_only_strategies`, and the bar-only coverage rule (§ 2.4).
2. If any phrase is missing (381 was edited since), do not edit another feature's branch here: block the step and raise it to the user (P-03).

**Verification**:
```bash
git fetch origin feature/pipeline-cutover && for p in 'not_comparable' 'relative 1e-8' 'counts under 385 counts under 387' 'unchecked_identity' 'per_strategy_bar' 'per_fn_bar' 'bar_only_strategies'; do git show origin/feature/pipeline-cutover:docs/roadmap/features/381-pipeline-cutover/design.md | grep -q -- "$p" && echo "ok: $p" || echo "MISSING: $p"; done
```
Pass condition: every line prints `ok:`.

---

## Deviation Log

### DEV-1 — Step 1: Verification import check needs the proto `gen` path
- **Spec said**: `uv run python -c "from app.jobs.evaluation_inputs import IDENTITY_KEY, input_identity; print(IDENTITY_KEY)"`.
- **Actual**: outside pytest, `app.jobs` import fails with `ModuleNotFoundError: No module named 'gen'`: only `tests/conftest.py` registers the proto namespace package. The check ran as `uv run python -c "import tests.conftest; from app.jobs.evaluation_inputs import IDENTITY_KEY, input_identity; print(IDENTITY_KEY)"` → `input_identity`.
- **Disposition**: same assertion, harness-only substitution; within step scope.

### DEV-2 — Step 3: `readiness_equal` docstring wording
- **Spec said**: docstring "Design § 7 equality: counts, flags and leaf shape equal; values within PARITY_TOLERANCE (relative)."
- **Actual**: that line is 109 chars at its indent (ruff E501, limit 100); written as "Design § 7: counts, flags and leaf shape equal; values within relative PARITY_TOLERANCE."
- **Disposition**: same meaning, lint-only; within step scope.

### DEV-3 — Steps 4, 7, 8, 10: one cumulative full-suite run
- **Spec said**: each of Steps 7, 8 and 10 runs `uv run pytest --cov=app --cov-fail-under=40 -q` in its Verification.
- **Actual**: each step's targeted pytest + ruff ran before its commit; the full suite ran once on the final tree (after Step 10, and again after the `main-dev` merge) and is recorded in context.md.
- **Disposition**: the final tree is a superset of every intermediate tree; no test was skipped. Within scope.

### DEV-4 — Step 10: helper kwargs and placement of the `identity_diff` unit tests
- **Spec said**: `_seed` gains `user_id="u1"`; `_session`/`_run`/`_report` gain `session=S`; the `identity_diff` unit tests are placed outside `real_pg` "or before `pytestmark` usage as the `draw` tests do".
- **Actual**: `_seed` also gains `session=S` (it stamped `bar_date=S`) and `identities=` (forwarded to `seed_result(input_identity=…)`); `_readiness` gains `lhs=`/`passing=` (defaults unchanged). The `identity_diff` unit tests sit beside the pure `draw` tests in the same module: `pytestmark` is module-wide and Step 10's Files list allows no new test file. The marker is descriptive (`pyproject.toml` markers; no skip hook) and CI installs PostgreSQL for the analysis job, so they always run.
- **Disposition**: every existing test passes unchanged; helpers stay local to their one consumer file (C-13). Within scope.
