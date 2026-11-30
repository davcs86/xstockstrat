# Implementation Spec: fix-live-loop-evaluates

**Status**: `complete`
**Created**: 2026-11-30
**Feature**: `docs/roadmap/features/382-fix-live-loop-evaluates/feature.md`
**Total Steps**: 13
**Feature Branch**: `feature/fix-live-loop-evaluates`

---

## Execution Summary

One service (`xstockstrat-analysis`), no proto, migration or config change. The order builds from the
leaves up, so every commit stays green: first the three shared seams the live loop will use (the
fail-closed row parser D-8, the evaluator's opt-in per-call deadline D-17/D-31, the budgeted cooldown
upserts D-30), each with its own test; then the live loop in three passes. Pass 1 (Steps 7–8) reads
decoded rows and checks each row (D-1, D-21), which alone makes @AC-1..@AC-4 pass. Pass 2 (Steps 9–10)
splits `_eval_pair` into a bounded pure compute half and an apply half (D-16, D-17, D-18, D-24, D-28,
D-29, D-30). Pass 3 (Steps 11–12) adds the closed-bar cutoff and the once-per-session memo (D-23, D-25,
D-26, D-27). Step 13 updates the analysis `CLAUDE.md` and records the merge-order row (D-6).

**Consumer surface (C-14):** the product spec marks it `None — internal/platform-only` (no RPC,
response field or stored shape changes; the existing live alert path starts firing again). No UI or
agent step is required. This is a decision, not an omission.

**Scenario coverage (C-15):**

| Scenario | Step(s) |
|---|---|
| @AC-1 | 8 |
| @AC-2 | 8 |
| @AC-3 (both Examples rows) | 8 |
| @AC-4 | 8 |
| @AC-5 | 10 |
| @AC-6 (all three Examples rows) | 12 |

**Measured this session (scratch copy of the tree, not committed):**
- The D-8 guard, applied alone, leaves the whole analysis suite green: 2,372 non-`real_pg` + 366
  `real_pg` passed. No existing test relies on a `str`/`None` `definition_json` parsing as empty. This
  is the repo-wide search for pinning tests that the 2026-11-26 `fails.md` rule (feature 308) requires.
- Passing `timeout=` on the live loop's `GetBars`/`GetFundamentals`/`EmitAlert`/`AppendEvent` turns
  exactly two tests red: `tests/test_live_loop_telemetry.py::test_ac15_ok_and_no_bars_pairs_counted`
  and `::test_ac51_triggers_and_cycle_duration`. Their `_get_bars(req)` side effects take no keyword
  arguments (`:115`, `:176`). Step 10 fixes them.
- D-1 plus a D-21-style zero-component WARN placed *before* the owner drains turns
  `tests/test_held_position_drains.py::test_ac7_failed_owner_skipped_once_per_cycle` red, because the
  test counts WARNs that name `s1` and `o-1` and expects 1 (`:207-212`). Step 7 therefore places that
  WARN *after* the drain `try`.
- `import app.engine.data_stage_ensure` loads `app.engine.live_loop` (through `app/jobs/__init__.py:15`
  → `app/jobs/evaluation_parity.py:12`). A top-level import from `data_stage_ensure` in `live_loop.py`
  is therefore circular. Step 11 uses a lazy import.

**Spec-level resolutions (assumptions, each with its basis; none changes a settled decision):**
- **S-1 Cutoff as an exclusive bound.** `ClosedBarCutoff.current()` returns `keep_before`: when S is
  admitted, `day_end(S) + 1 s`; when it is not, `day_start(S)`. A pair keeps bars with
  `bar.time < keep_before`. Basis: marketdata's `day_start` is 00:00:00 NY and `day_end` is 23:59:59 NY
  (`packages/proto/marketdata/v1/marketdata.proto:215-216`,
  `services/xstockstrat-marketdata/internal/service/last_closed_session.go:23-28`). A daily bar is
  stamped exactly at `day_start`, so D-23's "time > cutoff" with cutoff = `day_start(S)` would keep bar
  S. The strict bound implements D-23's stated intent ("bar S dropped").
- **S-2 `_eval_pair` stays the per-pair seam.** 14 test fakes replace it (`test_live_loop.py:255,
  723, 748, 762, 790, 814, 866, 914, 939, 955, 1105, 1367`, `test_held_position_drains.py:196`), and
  about 60 tests call it directly. So `_run_cycle` keeps calling `self._eval_pair`. The bounded
  compute and the memo live inside `_eval_pair`. A memo in `_run_cycle` would turn
  `test_live_loop.py::test_restart_resets_cursor_to_oldest` red (`:742-756`), because that test
  simulates a restart only by resetting the cursor. The new keywords `cutoff=None` and
  `fingerprint=None` mean "no trim, no memo", which keeps every direct-call test unchanged.
- **S-3 Outcomes as sentinels.** `_eval_pair` returns the new `_EVAL_TIMEOUT` and `_EVAL_UNCHANGED`
  next to the existing `_EVAL_NO_BARS` (`live_loop.py:79`). The D-24 `timeout` classification applies
  to exceptions from the **compute half only**. An apply-half exception (for example an `EmitAlert`
  `DEADLINE_EXCEEDED`, which is a `grpc.RpcError`) stays `error` and propagates as today
  (`test_live_loop_telemetry.py:216-217` pins the propagation).
- **S-4 `ClosedBarCutoff` collaborators are injected.** `ClosedBarCutoff(marketdata, runs, settings, *,
  now=…)` takes a `DataStageRuns` and a `JobGraphSettings` built in `app/main.py`. The flag and the
  delay are therefore read through the same clamped readers 368's ensure uses
  (`job_graph.py:231-236`), with no second key reader. `ASK_TIMEOUT_S` and `_ts` are imported lazily
  (see Measured).
- **S-5 Opt-in evaluator deadline.** `StrategyEvaluator` adds `timeout=` to a call **only when**
  `call_timeout_s` is set. With the default `None`, every other caller's call stays byte-identical
  (D-17), and about 20 fixed-signature test side effects that take no keyword arguments (for example
  `test_sector_params.py:100`, `test_analysis_servicer.py:1746`) are untouched.
- **S-6 Calls left as they are.** `GetHistoricalFundamentals` already carries
  `timeout=_FUND_PAGE_TIMEOUT_SECONDS` (10 s) through the shared `_fetch_historical_fundamentals_paged`
  (`servicer.py:326`, `:7136-7143`), so it is not edited. `GetCurrentSector` (`sector_params.py:184`)
  stays unbounded under the 120 s `wait_for` backstop (D-28 does not list it).
  `declared_formula_warmups` keeps swallowing a `GetFormula` error to warmup 0 (`evaluator.py:667-677`);
  only D-31's `declared_formula_fundamentals` re-raises.
- **S-7 Zero-component WARN placement.** The WARN is logged after the owner-drain `try`/`except`
  (see Measured).
- **S-8 Memo skips record no outcome.** A memo skip records no `pairs` outcome: it is not an
  evaluation, and D-13/D-25 add no label for it. The cycle summary keeps its prefix
  `live_loop: evaluated %d/%d pairs` (the D-20 LogQL rotation query) and its
  `errors=%d, no_bars=%d` text (`test_live_loop.py:807`), and appends
  `, timeouts=%d, unchanged=%d, unreadable=%d`. The first `%d` becomes the attempted count, which
  differs from `n` only after a D-24 early break.
- **S-9 Restart suppression reads the boot snapshot.** `hydrate_cooldowns` also fills a new
  `_hydrated_entry_at` map, and suppression compares against that map, not `_last_entry_at`. The
  reason: `_last_entry_at[key]` is set before `EmitAlert` (`live_loop.py:816-817`), so comparing
  against it would also suppress the retry after an `alert_failed`. Known residual, inherent to D-29's
  wording: if the process dies between the entry-cooldown upsert and `EmitAlert`, the alert is lost
  after the restart. Recorded for the impl-spec review; not reopened here.
- **S-10 One `JobGraphSettings`.** `app/main.py` creates `pipeline_settings` before the live loop
  (moved up from `:250`) and passes it to both `ClosedBarCutoff` and the existing pipeline wiring.
- **S-11 No new copies of test data (C-13).** New tests import the existing helpers: `SMA`,
  `_definition`, `_identity` (`tests/test_evaluation_end_to_end.py:45-61`), `metric_sum` and
  `_wire_drains` (`tests/test_live_loop_telemetry.py`), the `metric_reader` fixture
  (`tests/test_telemetry.py:155`), and the conftest fixtures. `_identity` already exists four times in
  test modules (pre-existing duplication). Consolidating it is proposed only, not done here.

## Step Dependencies

- Step 2 [test] covers Step 1 [service]; Step 4 [test] covers Step 3; Step 6 [test] covers Step 5;
  Step 8 [test] covers Step 7.
- Step 7 requires Step 1. Without D-8, a JSON-string row would still parse empty and @AC-3 cannot pass.
- Step 9 requires Steps 3 and 5: it constructs the live evaluator with `call_timeout_s` and passes
  `budget_s` to the cooldown upserts.
- Steps 9+10 land together. Trigger: Step 9 adds `timeout=` to calls whose fixed-signature test side
  effects (`test_live_loop_telemetry.py:115,176`) go red until Step 10 edits them, and Step 10's tests
  reference `_EVAL_TIMEOUT`/`_PAIR_COMPUTE_DEADLINE_S`, which Step 9 creates.
- Steps 11+12 land together. Trigger: Step 11 adds the required constructor keyword `cutoff` and the
  `_eval_pair` keywords `cutoff`/`fingerprint`. Every construction site (`tests/conftest.py:107`,
  `tests/test_live_loop.py:42`, `tests/test_fundamentals_formula_servicer.py:80`,
  `tests/test_fundamentals_pit_pager.py:171`) and the 14 `fake_eval` fakes are red until Step 12
  edits them.
- Step 11 requires Step 9: the trim and the memo sit in the compute half and in `_eval_pair`'s
  orchestration, which Step 9 creates.
- Step 13 [docs] follows Step 12 (it documents the final labels and behaviour).
- **Merge order (D-6):** 382 must merge to `main-dev` before 381 `pipeline-cutover`. Step 13 adds the
  row to `docs/roadmap/features/merge-order.md`. 381 then deletes every item listed in design.md
  § Items 381 Must Retire.
- **Post-deploy (design Open Risks, not a step):** the load checks over the first hour after the
  data-stage run is done, on both staging hosts. They are the operator's, outside `/sdd-execute`.

---

### Step 1 — service: `_row_to_strategy_definition` rejects a non-object `definition_json` (D-8)

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/handlers/servicer.py` — modify

**Reviewers**: Service owner `xstockstrat-analysis` — backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `grep -n "def _row_to_strategy_definition" app/handlers/servicer.py` → `:7963`. The body at
  `:7972-7975` is `definition_json = row.get("definition_json") or {}` followed by
  `json_format.ParseDict(definition_json, analysis_pb2.StrategyDefinition(), ignore_unknown_fields=True)`.
- The parser's behaviour on a non-object value was measured in recon.md § Parser behaviour: text left
  as `str` and a JSONB string both give an empty definition with no error, an array raises `ParseError`,
  a number or boolean raises `TypeError`.
- `_to_dict` decodes a JSONB `null` to `None`. It also maps an absent or empty value to `{}`
  (`app/repositories/strategies.py:22-31`).
- `definition_json` is `JSONB NOT NULL` (design D-8, `migrations/001_strategies.up.sql:4`).
- Repo-wide reach: the whole suite stays green with this guard (Execution Summary § Measured). The
  per-call-site behaviour after the fix is in recon.md § Remaining D-2 reach.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. In `_row_to_strategy_definition`, replace the `row.get("definition_json") or {}` line:
   - When `"definition_json"` is **not** a key of `row`, use `{}`. This is unchanged behaviour.
   - When the key is present and its value is not a `collections.abc.Mapping` (`None` included), raise
     `json_format.ParseError`. The message names the row:
     `f"strategy {row.get('user_id')}/{row.get('strategy_id')}: definition_json is not a JSON object ({type(value).__name__})"`.
   - Otherwise pass the mapping to `ParseDict` as today.
2. Do not decode `str` here (R-2 is locked: `_to_dict` owns decoding).
3. Add no comment. The docstring already says "definition_json JSONB". Append one sentence to it:
   "A present, non-object `definition_json` raises `json_format.ParseError`."

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_live_loop_evaluates.py -q -k "row_to_definition" && uv run ruff check app/handlers/servicer.py && uv run ruff format --check app/handlers/servicer.py
```

---

### Step 2 — test: parser guard units (D-8)

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_live_loop_evaluates.py` — create

**Reviewers**: Service owner `xstockstrat-analysis` — backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- The file is absent (`ls tests/test_live_loop_evaluates.py` → No such file).
- `pyproject.toml:33` sets `asyncio_mode = "auto"`.
- Row shape: `tests/conftest.py:854-876` `eval_strategy_row` (keys `user_id`, `strategy_id`,
  `display_name`, `active`, `live_enabled`, `created_at`, `definition_json`).

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Create the module. Its docstring names feature 382 and the defect report
   `docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md`.
2. Add `test_row_to_definition_rejects_non_object` parametrized over the `definition_json` values
   `'{"components": []}'` (text, as asyncpg returns it), `"not a definition"`, `None`, `[1]`, `3`,
   `True`. Build the row from `eval_strategy_row(...)` with `definition_json` overridden. Each case
   asserts `pytest.raises(json_format.ParseError)` whose message contains `u1/S1`.
3. Add `test_row_to_definition_missing_key_reads_empty`: a row without the key parses to a
   definition with 0 components and the column fields set.
4. Add `test_row_to_definition_object_parses`: an `eval_strategy_row` with one SMA component parses
   to 1 component.
5. RED today: the `str`, `None` and `"not a definition"` cases return an empty definition, and the
   `3`/`True` cases raise `TypeError`, not `ParseError`.
6. C-13: the row literals come from conftest `eval_strategy_row`; no new inline domain data.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_live_loop_evaluates.py -q && uv run pytest --cov=app --cov-fail-under=40 -q && uv run ruff check . && uv run ruff format --check .
grep -n "from tests.conftest import\|conftest" services/xstockstrat-analysis/tests/test_live_loop_evaluates.py
```

---

### Step 3 — service: evaluator opt-in per-call deadline (D-17, D-31)

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/services/evaluator.py` — modify

**Reviewers**: Service owner `xstockstrat-analysis` — backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `StrategyEvaluator.__init__(self, indicators_stub, propagation_meta=(), component_sem=None, raise_unreadable=False)`
  is at `evaluator.py:240-259`. `for_owner` (`:261-269`) rebuilds the evaluator with
  `owner_metadata(owner)` and the same `component_sem`/`raise_unreadable`.
- The four indicators call sites:
  - `ExecuteFormula` in `_execute_formula` `:275` (`await self._indicators.ExecuteFormula(request, metadata=self._meta)`).
    Both formula paths route through it (`:537`, `:617`).
  - `ComputeIndicator` `:522-529`.
  - `GetFormula` in `declared_formula_warmups` `:671-674`.
  - `GetFormula` in `declared_formula_fundamentals` `:698-701`. Its `except grpc.RpcError:` records
    `Availability.UNKNOWN` at `:704-711`.
- The indicators service clamps the sandbox to the caller's remaining deadline
  (`xstockstrat-indicators/app/handlers/servicer.py:320-328`, verified by design round 4).
- Every other caller constructs the evaluator without a timeout: `app/main.py:169`,
  `app/jobs/evaluation_strategy.py:259`, `app/handlers/servicer.py:2192, 4145, 4542, 4799, 5318, 6046, 6581`.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Add the keyword `call_timeout_s: float | None = None` to `__init__` and store it as
   `self._call_timeout_s`. Add one docstring line: "call_timeout_s: gRPC deadline on every indicators
   call; None (the default) sends none".
2. Add one private helper property or method that returns `{"timeout": self._call_timeout_s}` when it
   is set and `{}` otherwise. Pass it as `**…` on the four call sites above (S-5). Callers with no
   timeout keep the exact call shape they have today.
3. `for_owner` passes `self._call_timeout_s` through.
4. In `declared_formula_fundamentals`'s `except grpc.RpcError as e:` (`:704`), re-raise first when
   `self._call_timeout_s is not None` and the error carries `code()` equal to
   `grpc.StatusCode.DEADLINE_EXCEEDED`. Otherwise keep the UNKNOWN recording unchanged; the existing
   comment at `:702-703` stays.
5. No other caller changes. `app/main.py` is wired in Step 9.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_live_loop_evaluates.py -q -k "evaluator" && uv run ruff check app/services/evaluator.py && uv run ruff format --check app/services/evaluator.py
grep -n "call_timeout_s" services/xstockstrat-analysis/app/services/evaluator.py
```

---

### Step 4 — test: evaluator deadline units (D-17, D-22, D-31)

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_live_loop_evaluates.py` — modify

**Reviewers**: Service owner `xstockstrat-analysis` — backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `tests/conftest.py:153-180` `RecordingStub`: each method is an `AsyncMock`, so
  `stub.<Method>.await_args.kwargs` exposes `timeout`.
- `tests/conftest.py:806-851` `eval_indicators_stub(formulas=, compute=, execute=, errors=)`.
- `tests/conftest.py:144-147` `aio_rpc_error(code)`.
- The formula definition shape comes from `indicators_pb2.FormulaDefinition`
  (`eval_indicators_stub._formula`, `:822-826`).

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `test_evaluator_sends_call_timeout_on_every_indicators_call` runs on
   `StrategyEvaluator(stub, (), call_timeout_s=30).for_owner("u1")`. It drives:
   - `evaluate` on a definition with one builtin and one custom-formula component;
   - `declared_formula_warmups`;
   - `declared_formula_fundamentals`.
   It asserts `await_args.kwargs["timeout"] == 30` on `ComputeIndicator`, `ExecuteFormula` and
   `GetFormula`. Asserting through `for_owner` covers D-31's "for_owner carries it".
2. `test_default_evaluator_sends_no_timeout`: the same drive on `StrategyEvaluator(stub, ())` asserts
   `"timeout" not in await_args.kwargs` for each method.
3. `test_get_formula_deadline_reraises_only_under_call_timeout`:
   - Set `errors={"GetFormula": aio_rpc_error(grpc.StatusCode.DEADLINE_EXCEEDED)}`.
   - With `call_timeout_s=30`, `declared_formula_fundamentals(defn, failures={})` raises
     `grpc.aio.AioRpcError`.
   - With the default, it returns `{}` and `failures[("formula", fid)] is Availability.UNKNOWN`.
   - With `call_timeout_s=30` and `UNAVAILABLE`, it still records UNKNOWN.
4. RED today: `call_timeout_s` is an unknown keyword.
5. C-13: the definitions are single-consumer scenario values (inline is compliant). The stubs come
   from conftest.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_live_loop_evaluates.py -q && uv run pytest --cov=app --cov-fail-under=40 -q && uv run ruff check . && uv run ruff format --check .
grep -n "from tests.conftest import" services/xstockstrat-analysis/tests/test_live_loop_evaluates.py
```

---

### Step 5 — service: budgeted cooldown upserts (D-30)

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/repositories/strategy_cooldowns.py` — modify

**Reviewers**: Service owner `xstockstrat-analysis` — backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `upsert_exit` (`strategy_cooldowns.py:27-41`) and `upsert_entry` (`:43-57`) each run one
  `await self._db.execute(<INSERT … ON CONFLICT>, user_id, strategy_id, symbol, ts)`.
- `bounded_txn(pool, budget_s, …)` is an `asynccontextmanager` at `app/repositories/read_budget.py:213`.
  It acquires with `pool.acquire(timeout=budget_s)` and sends
  `BEGIN; SET LOCAL statement_timeout = …`. The yielded `BoundedTxn` has `execute` (`:208-210`).
- Precedent for one bounded transaction per call: `DataStageRuns.read` (`app/engine/data_stage_ensure.py:68-70`).
- Callers: only `live_loop.py:906,918`. `entry_backfill.py:100` reaches them through
  `live_loop._write_entry_cooldown`, so the budget also applies to the boot backfill (best-effort
  there too).

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Add the keyword `budget_s: float | None = None` to `upsert_exit` and `upsert_entry`.
2. With `None`, keep today's raw `self._db.execute(...)`. The existing repo tests at
   `tests/test_strategy_cooldowns_repo.py:17-44` pin that call shape.
3. With a value, run the same SQL and args as `await tx.execute(...)` inside
   `async with bounded_txn(self._db, budget_s) as tx:`.
4. Hold the SQL text in one place: hoist each statement to a module constant or a local variable, so
   the two paths cannot drift (DRY).

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_strategy_cooldowns_repo.py -q && uv run ruff check app/repositories/strategy_cooldowns.py && uv run ruff format --check app/repositories/strategy_cooldowns.py
```

---

### Step 6 — test: budgeted cooldown upsert units (D-30)

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_strategy_cooldowns_repo.py` — modify

**Reviewers**: Service owner `xstockstrat-analysis` — backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `tests/conftest.py:265-297` `FakePool` records `acquire_timeouts`. `FakeConn.execute` (`:239-241`)
  logs each SQL string.
- `tests/conftest.py:543-563` `evaluation_pg` runs migrations `009`, `012` and `014`, which create
  `analysis.strategy_cooldowns`.
- `real_pg` marker: `pyproject.toml:34`.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `test_upsert_entry_with_budget_runs_in_bounded_txn`:
   - Call `StrategyCooldownsRepository(FakePool()).upsert_entry("u1", "s1", "AAPL", ts, budget_s=5)`.
   - Assert `pool.acquire_timeouts == [5]`.
   - Assert the connection log starts with `BEGIN; SET LOCAL statement_timeout`, contains the upsert
     SQL (`last_entry_at = EXCLUDED.last_entry_at`) and ends with `COMMIT` then `release`.
2. Write the same test for `upsert_exit`.
3. `@pytest.mark.real_pg test_budgeted_upserts_persist`:
   - On `evaluation_pg`, call `upsert_entry(..., budget_s=5)` then `upsert_exit(..., budget_s=5)` for
     one key.
   - Assert the row read back with `list_all()` carries both timestamps.
4. RED today: `budget_s` is an unknown keyword.
5. C-13: one consumer each; inline values are compliant.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_strategy_cooldowns_repo.py -q && uv run pytest --cov=app --cov-fail-under=40 -q && uv run ruff check . && uv run ruff format --check .
grep -n "conftest\|FakePool\|evaluation_pg" services/xstockstrat-analysis/tests/test_strategy_cooldowns_repo.py
```

---

### Step 7 — service: the live loop reads decoded rows and checks each row (D-1, D-21, D-13)

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/engine/live_loop.py` — modify
- `services/xstockstrat-analysis/app/telemetry.py` — modify

**Reviewers**: Service owner `xstockstrat-analysis` — backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- The raw read: `live_loop.py:375-378`,
  `self._db.fetch(f"SELECT * FROM analysis.strategies WHERE {LIVE_ENABLED_PREDICATE_SQL} ORDER BY created_at, strategy_id")`.
  The import of `LIVE_ENABLED_PREDICATE_SQL` is at `:60`.
- The per-row parse sits outside any `try`, at `:400-402` (`d = dict(row)`,
  `definition = _row_to_strategy_definition(d)`).
- The owner-drain `try` is at `:406-426`. `except _PositionsPageError` comes before `except ValueError`
  (insights.md 2026-11-18, feature 356: list the exceptions an existing `try` already catches before
  adding one).
- Pair order is set by `records.sort` (`:460`), not by the SQL (D-1).
- Reuse `StrategiesRepository(db).list_live_enabled()` (`app/repositories/strategies.py:222-240`,
  same predicate, decoded through `_to_dict`), exactly as `app/engine/entry_backfill.py:65` does.
- `_validate_definition(definition)` raises `ValueError` (`app/services/evaluator.py:837-909`). Empty
  rules pass. A zero-component definition passes.
- Precedent for the WARN shape: `data_stage.py:116-125` ("unreadable strategy definition").
- Telemetry: `record_live_loop_pair` (`app/telemetry.py:615-617`, docstring
  "outcome: ok | no_bars | error") and `record_live_loop_drain_failure` (`:620-622`, "source: signals
  | held | watchlist").

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Replace the raw `fetch` with `rows = await StrategiesRepository(self._db).list_live_enabled()`.
   Import `StrategiesRepository` from `app.repositories.strategies`. Remove the now-unused
   `LIVE_ENABLED_PREDICATE_SQL` import. `blend_active` (`:380-382`) keeps working on the dict rows.
2. In the row loop, put the parse and the validation in one `try`:
   - `definition = _row_to_strategy_definition(d)` then `_validate_definition(definition)`
     (import it from `app.services.evaluator` next to `_bar_date`).
   - `except json_format.ParseError` (non-object, D-8, or a wrongly typed field):
     - WARN `live_loop: strategy %s/%s skipped — unreadable definition: %s` with
       `d.get("user_id")`, `d.get("strategy_id")` and the error, every cycle;
     - `telemetry.record_live_loop_pair("unreadable")`;
     - `continue`.
   - `except ValueError` (validation):
     - the same skip and the same `unreadable` count every cycle;
     - the WARN only once per `(user_id, strategy_id)` per process, through a new set
       `self._invalid_definition_warned` initialised in `__init__`.
3. After the owner-drain `try`/`except` (that is, after `:426`, before `created_at = …`): when
   `len(definition.components) == 0`, WARN once per `(user_id, strategy_id)` per process
   (`live_loop: strategy %s/%s has no components — it can never enter`), through
   `self._no_components_warned`. Then continue to evaluate it as usual (D-21, S-7).
4. `app/telemetry.py` docstrings only: `record_live_loop_pair` →
   "outcome: ok | no_bars | error | unreadable | timeout". `record_live_loop_drain_failure` →
   "source: signals | held | watchlist | calendar". No code change.
5. No change to `_eval_pair` in this step.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_live_loop.py tests/test_held_position_drains.py tests/test_live_loop_telemetry.py tests/test_owner_header_guard.py tests/test_entry_backfill.py -q && uv run ruff check app/engine/live_loop.py app/telemetry.py && uv run ruff format --check app/engine/live_loop.py app/telemetry.py
grep -n "list_live_enabled\|_validate_definition\|\"unreadable\"" services/xstockstrat-analysis/app/engine/live_loop.py
```

---

### Step 8 — test: @AC-1..@AC-4, row-check units and the `real_pg` read path (D-12/D-22, D-13)

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_live_loop_evaluates.py` — modify
- `services/xstockstrat-analysis/tests/test_telemetry_allowlist.py` — modify

**Reviewers**: Service owner `xstockstrat-analysis` — backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `tests/conftest.py:94-116` `real_live_loop(ingest, indicators, rows, *, config_watcher, marketdata_stub)`:
  - `db.fetch = AsyncMock(return_value=rows)`;
  - the portfolio `ListPositions`/`ListWatchlists` return empty pages;
  - notify and ledger are `AsyncMock()`.
- `tests/conftest.py:566-583` `daily_bars(session, n, closes=…)` stamps 05:00 UTC.
  `tests/conftest.py:773-803` is `eval_marketdata_stub(bars=…)` and `:806` is `eval_indicators_stub(compute=…)`.
- Helpers reused by import (S-11):
  - `tests/test_evaluation_end_to_end.py:45-61`: `SMA` (ref `a`, SMA period 1), `_definition(symbols)`
    (entry `a > 100`) and `_identity` (ComputeIndicator echoes `values`);
  - `tests/test_live_loop_telemetry.py`: `metric_sum`;
  - `tests/test_telemetry.py:155`: the `metric_reader` fixture, re-exported as
    `metric_reader = test_telemetry.metric_reader` (precedent `test_live_loop_telemetry.py:26`).
- Watchlist response shape: `portfolio_pb2.ListWatchlistsResponse(watchlists=[portfolio_pb2.Watchlist(bindings=[portfolio_pb2.WatchlistBinding(symbol="AAPL")])])`
  (`test_live_loop_telemetry.py:236-255`).
- Signal scopes: a `QuerySignals` side effect keyed on `req.scope`, `SIGNAL_SCOPE_SYSTEM` versus
  `SIGNAL_SCOPE_OWN` (`test_live_loop.py:1332-1365`).
- `real_pg`:
  - `evaluation_pg` (`tests/conftest.py:543`) has `analysis.strategies` with `live_enabled`/`created_at`;
  - `seed_strategy(pool, user, sid, definition_json, live_enabled=True)` (`:674-689`) stores it as
    `$4::jsonb`;
  - asyncpg returns JSONB as `str` (recon.md § Codebase Map, `local_pg` probe).
- `tests/test_telemetry_allowlist.py:66-69` `_drive()` emits the live-loop instruments.

**TDD**: `red-green required`

**Covers**: `AC-1, AC-2, AC-3, AC-4`

**Instructions**:
1. Add a local helper `_text_row(sid, user, definition)`. It returns `eval_strategy_row`-shaped keys
   with `live_enabled=True` and `definition_json=json.dumps(definition)`. This is the Background
   ("definition as JSON text"); it is the only new shape and it has one consumer module.
2. **@AC-1** `test_ac1_text_definition_computes_and_fires_entry`:
   - Row `S1`/`u1` with `_definition()`; the owner's watchlist holds `AAPL`; the `AAPL` bars are
     `daily_bars(<a weekday>, 2, closes=[94, 104])`.
   - Run `real_live_loop(..., eval_indicators_stub(compute=_identity), ...)` and one `_run_cycle()`.
   - Assert:
     - `len(indicators.of("ComputeIndicator")) == 1`;
     - `loop._last_state[("u1","S1","AAPL")] is True`;
     - `loop._notify.EmitAlert.await_count == 1` with `target_user_id == "u1"`;
     - one `AppendEvent` whose request `event_type == "analysis.strategy.triggered"`.
3. **@AC-2** `test_ac2_allowlist_minus_deny_list`: the definition `_definition(["AAPL", "MSFT"])` plus
   `"denied_symbols": ["MSFT"]`, no position, an empty watchlist. Assert
   `[r.symbol for _m, r, _md in md.of("GetBars")] == ["AAPL"]`.
4. **@AC-3** `test_ac3_unreadable_row_skipped_other_evaluated`, parametrized over
   `json.dumps("not a definition")` and `"null"`:
   - `S1` with that text and `S2` with `_definition()`, both `u1`, `created_at` S1 < S2, watchlist
     `AAPL` with closes 94, 104.
   - Assert:
     - a WARNING containing `u1/S1` and `unreadable`;
     - `metric_sum(metric_reader, "analysis.live_loop.pairs", outcome="unreadable") == 1`;
     - `len(md.of("GetBars")) == 1` (S2's pair only);
     - `loop._last_state[("u1","S2","AAPL")] is True`.
5. **@AC-4** `test_ac4_signal_eligible_widens_universe`:
   - Definition `_definition()` plus `"signal_eligible": True`; watchlist `AAPL`.
   - An ingest stub returns `MSFT` for `SIGNAL_SCOPE_OWN` (owner `u1`) and `NVDA` for
     `SIGNAL_SCOPE_SYSTEM`.
   - Assert `{r.symbol for _m, r, _md in md.of("GetBars")} == {"AAPL", "MSFT", "NVDA"}`.
6. D-21 units:
   - `test_invalid_definition_warned_once_skipped_every_cycle`: a rule references an unknown
     `ref_name`, so `_validate_definition` raises `ValueError`. Over two cycles: one WARN,
     `unreadable` == 2, no `GetBars`.
   - `test_zero_component_definition_warned_once_and_evaluated`: two cycles give one "has no
     components" WARN and the pair's `GetBars` is called each cycle.
7. `@pytest.mark.real_pg test_real_pg_live_loop_reads_stored_definition` (D-22):
   - Seed `seed_strategy(evaluation_pg, "u1", "S1", _definition(["AAPL"]), live_enabled=True)`.
   - Build `LiveEvaluationLoop` on the real `evaluation_pg` pool with
     `eval_marketdata_stub(bars={"AAPL": daily_bars(..., 2, closes=[94, 104])})`,
     `eval_indicators_stub(compute=_identity)`, `notify_stub=AsyncMock()`, `ledger_stub=AsyncMock()`
     and `evaluator=StrategyEvaluator(indicators, ())`.
   - Drive `_run_cycle()`.
   - Assert one `ComputeIndicator` and `_last_state[("u1","S1","AAPL")] is True`.
   - Construct the loop with exactly the keywords today's constructor takes. Step 12 adds
     `cutoff=admit_all_cutoff()` to this construction.
8. `tests/test_telemetry_allowlist.py` `_drive()`: add `record_live_loop_pair("unreadable")`,
   `record_live_loop_pair("timeout")` and `record_live_loop_drain_failure("calendar")` next to
   `:66-67` (D-13, D-25).
9. RED today:
   - @AC-1..@AC-4 and the `real_pg` test: the JSON-text row parses empty, so it has no components,
     no allowlist and no `signal_eligible`.
   - @AC-3: the row parses empty, nothing is skipped and nothing is counted.
   - The D-21 units: no validation runs in the loop.
10. C-13: every domain value comes from conftest or from imported test helpers. `_text_row` is a
    single-consumer wrapper.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_live_loop_evaluates.py tests/test_telemetry_allowlist.py -q && uv run pytest -m real_pg tests/test_live_loop_evaluates.py -q && uv run pytest --cov=app --cov-fail-under=40 -q && uv run ruff check . && uv run ruff format --check .
grep -n "from tests.conftest import\|from tests.test_evaluation_end_to_end import\|from tests.test_live_loop_telemetry import" services/xstockstrat-analysis/tests/test_live_loop_evaluates.py
```

---

### Step 9 — service: bounded compute half, apply half, deadlines and restart suppression (D-16, D-17, D-18, D-24, D-28, D-29, D-30)

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/engine/live_loop.py` — modify
- `services/xstockstrat-analysis/app/main.py` — modify

**Reviewers**: Service owner `xstockstrat-analysis` — backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Lands with**: `Step 10`

**Codebase Evidence**:
- `_eval_pair` (`live_loop.py:682-834`) has the following parts:
  - `GetBars` `:683-690`;
  - `_EVAL_NO_BARS` `:692-695`;
  - benchmark, PIT, formula-map and snapshot preloads `:697-712`;
  - the 215 block (`_fund_unavailable` add, alert, discard) `:713-741`;
  - sector `:742-744`;
  - `evaluate` `:745-747`;
  - `if not decisions: return` `:748-749`;
  - replay `:765-777`;
  - transition `:779-789`;
  - cooldown writes `:810-817`;
  - throttle `:819-824`;
  - `EmitAlert`, `alert_failed` re-raise `:826-831`;
  - ledger and state commit `:832-834`.
- `_run_cycle`'s pair loop is at `:494-510` (`last_idx = idx` before the `try`: D-28's cursor is
  already the last attempted pair). The summary log is at `:512-520`.
- Marketdata calls without a deadline:
  - `GetBars` `:621-628` (benchmark) and `:683-690`;
  - `GetFundamentals` `:673-675`.
  `GetHistoricalFundamentals` already has 10 s (S-6).
- `_emit_alert` `EmitAlert` `:846-858`; `_emit_fundamentals_unavailable_alert` `:863-875`;
  `_emit_ledger` `AppendEvent` `:885-892`; `_write_cooldown` `:906`; `_write_entry_cooldown` `:918`.
- `hydrate_cooldowns` (`:324-339`) fills `_last_entry_at` from `list_all()`.
- `_is_transient_formula_error(exc)` (`app/services/evaluator.py:149-155`): any `grpc.RpcError`, or a
  `FormulaExecutionError` with `SANDBOX_EXIT_REASON_TIMEOUT`.
- `app/main.py:169` passes `evaluator=StrategyEvaluator(servicer._indicators, ())`.
- Step 3 adds `call_timeout_s`; Step 5 adds `budget_s`.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Add the module constants below the existing `_EVAL_NO_BARS` (`:79`):
   - `_EVAL_TIMEOUT = "timeout"` and `_EVAL_UNCHANGED = "unchanged"` (the latter is used in Step 11);
   - `_LIVE_CALL_TIMEOUT_S = 30`, `_LIVE_MD_TIMEOUT_S = 10`, `_LIVE_EMIT_TIMEOUT_S = 5`,
     `_COOLDOWN_WRITE_BUDGET_S = 5`, `_PAIR_COMPUTE_DEADLINE_S = 120`;
   - `_MAX_CONSECUTIVE_TIMEOUTS = 5`.
   One constraint comment (≤ 2 lines) above `_LIVE_CALL_TIMEOUT_S`:
   "≥ indicators sandbox.timeout_ms + startup_grace_ms + 0.5 s on every staging host (15.5/20.5 s
   measured); revisit if those keys rise."
2. Split `_eval_pair`:
   - **`_compute_pair(self, definition, symbol, deny_entry)`**, the pure half. It runs `GetBars`
     (returning `_EVAL_NO_BARS` on empty), the benchmark/PIT/formula-map/snapshot preloads, `assess`,
     sector and `evaluate`. It returns `bars, decisions, avail, deny_entry, definition`, with
     `deny_entry` set True when `avail is Availability.UNAVAILABLE`. It writes no state and sends no
     side-effecting RPC (D-16).
   - **`_apply_pair(self, key, definition, symbol, throttle, bars, decisions, avail, deny_entry)`**.
     First it runs the 215 block moved verbatim (`_fund_unavailable` add with WARN and alert on
     entering the state, `discard` on AVAILABLE/NOT_REQUIRED), **even when `decisions` is empty**
     (D-29). Then `if not decisions: return`. Then the existing body from `latest = decisions[-1]`
     to the end.
   - **`_eval_pair(self, definition, symbol, throttle, deny_entry=False)`** keeps its signature:
     - it runs `computed = await asyncio.wait_for(self._compute_pair(...), _PAIR_COMPUTE_DEADLINE_S)`;
     - on an exception `e` where `isinstance(e, TimeoutError) or _is_transient_formula_error(e)`, it
       WARNs `live_loop: (%s,%s) abandoned — compute did not finish (%s: %s)` and returns
       `_EVAL_TIMEOUT`;
     - other compute exceptions propagate (→ `error`);
     - `_EVAL_NO_BARS` is returned as is;
     - otherwise it `await`s `_apply_pair(...)`, whose exceptions propagate unchanged (S-3).
     Read `_PAIR_COMPUTE_DEADLINE_S` as a module global at call time (so tests can monkeypatch it).
3. Deadlines:
   - `GetBars` (both sites) and `GetFundamentals` pass `timeout=_LIVE_MD_TIMEOUT_S` (D-28).
   - `EmitAlert` (both alert helpers) and `AppendEvent` pass `timeout=_LIVE_EMIT_TIMEOUT_S` (D-18).
   - `_write_cooldown`/`_write_entry_cooldown` pass `budget_s=_COOLDOWN_WRITE_BUDGET_S` (D-30).
   - An `EmitAlert` timeout takes the existing `alert_failed` re-raise unchanged.
4. Restart re-alert suppression (D-29, S-9):
   - `hydrate_cooldowns` also stores each non-None `last_entry_at` into a new
     `self._hydrated_entry_at` dict.
   - In `_apply_pair`, when `trigger == "entry"` and `self._hydrated_entry_at.get(key) == current_bar_dt`:
     set `_last_state[key] = True` and `_last_entry_at[key] = new_entry_time`, and return. Send no
     cooldown write, no alert, no ledger event and no trigger metric.
5. `_run_cycle` pair loop (`:494-510`):
   - On `_EVAL_TIMEOUT`, record `telemetry.record_live_loop_pair("timeout")` and increment
     `consecutive_timeouts`.
   - Every `ok`/`no_bars`/`error` outcome resets the counter.
   - When the counter reaches `_MAX_CONSECUTIVE_TIMEOUTS`, WARN once
     (`live_loop: %d consecutive pair timeouts — ending cycle early`) and `break`. The cursor stays
     at `pairs[last_idx]` (the last attempted pair, D-28).
   - The summary keeps its existing text and appends `, timeouts=%d` (S-8). Its first `%d` becomes the
     number attempted.
6. `app/main.py:169`: `evaluator=StrategyEvaluator(servicer._indicators, (), call_timeout_s=_LIVE_CALL_TIMEOUT_S)`.
   Import `_LIVE_CALL_TIMEOUT_S` alongside `LiveEvaluationLoop` at `:158`.
7. Header propagation (C-03): no new RPC. Each changed call keeps its existing `metadata=`; only
   `timeout=` or `budget_s=` is added.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_live_loop.py tests/test_live_loop_telemetry.py tests/test_live_loop_evaluates.py tests/test_sector_params.py tests/test_fundamentals_formula_servicer.py tests/test_live_source_symbol.py tests/test_held_position_drains.py tests/test_owner_header_guard.py -q && uv run ruff check app/engine/live_loop.py app/main.py && uv run ruff format --check app/engine/live_loop.py app/main.py
grep -n "timeout=_LIVE_\|budget_s=_COOLDOWN\|wait_for\|_EVAL_TIMEOUT\|call_timeout_s=" services/xstockstrat-analysis/app/engine/live_loop.py services/xstockstrat-analysis/app/main.py
```

---

### Step 10 — test: @AC-5 and the compute/apply units (D-16, D-18, D-22, D-24, D-28, D-29, D-30)

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_live_loop_evaluates.py` — modify
- `services/xstockstrat-analysis/tests/test_live_loop_telemetry.py` — modify

**Reviewers**: Service owner `xstockstrat-analysis` — backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Lands with**: `Step 9`

**Codebase Evidence**:
- `eval_indicators_stub(..., delay=...)` (`tests/conftest.py:806-851`): `delay` is seconds slept per
  call, or a function `(method, request) -> seconds`. The wrapped mock accepts `**kw`.
- `test_live_loop_telemetry.py:115` and `:176`: `async def _get_bars(req):` takes no keyword
  arguments. Measured red once `GetBars` passes `timeout=` (Execution Summary § Measured).
- 215 fixtures: `TestLiveLoopFundamentalsDenyEntry_feature215` (`test_live_loop.py:1449-1668`):
  `_loop(snapshot)`, `_blend()`, `_not_found`.
- `_make_loop`, `_decision`, `_bar_at` and `_DEFAULT_BAR_DT` are in `test_live_loop.py:26-64`.
- `tests/test_pipeline_boot.py:84-92` pins `serve`'s source with `inspect.getsource(app_main.serve)`.

**TDD**: `red-green required`

**Covers**: `AC-5`

**Instructions**:
1. **@AC-5** `test_ac5_hung_pair_abandoned_cycle_continues`:
   - `monkeypatch.setattr(live_loop_module, "_PAIR_COMPUTE_DEADLINE_S", 0.05)`.
   - `S1` (JSON-text row) has one custom-formula component `f` with entry rule `f > 100`; the
     watchlist holds `AAPL` and `MSFT` with different closes.
   - `eval_indicators_stub(delay=…)` sleeps 3,600 s on the first `ExecuteFormula` (AAPL is evaluated
     first, by sort order) and 0 afterwards. Alternatively, key the delay on the request's close
     values.
   - Assert:
     - a WARNING containing `S1,AAPL` and `abandoned`;
     - `metric_sum(..., outcome="timeout") == 1`;
     - an `ExecuteFormula` call for MSFT's closes happened in the same cycle;
     - `metric_sum(..., outcome="ok") == 1`.
2. `test_five_consecutive_timeouts_end_cycle_early`:
   - Seven pairs, every compute hangs, the deadline is monkeypatched.
   - Assert `outcome="timeout"` == 5, one "ending cycle early" WARN, and `loop._cursor_key` equal to
     the 5th pair.
3. `test_transient_formula_error_counts_timeout`: `ExecuteFormula` returns
   `success=False, exit_reason=SANDBOX_EXIT_REASON_TIMEOUT` (→ `FormulaExecutionError`) → `timeout`.
   An `ExecuteFormula` raising `RuntimeError` → `error`.
4. `test_compute_cancel_keeps_215_alert_for_next_visit` (D-16):
   - A 215 blend pair that is UNAVAILABLE, with `evaluate` hanging under the patched deadline.
   - Assert there is no fundamentals-unavailable `EmitAlert` and that `key not in loop._fund_unavailable`.
   - Un-hang `evaluate` and visit again: exactly one fundamentals-unavailable alert.
5. `test_215_alert_when_decisions_empty` (D-29): UNAVAILABLE, `evaluate` returns `[]` → one 215 alert
   and the key is in `_fund_unavailable`.
6. `test_live_calls_carry_deadlines`. On `_make_loop`, with a transition that alerts and a
   `cooldowns_repo` mock:
   - `GetBars` and `GetFundamentals` carry `timeout=10`;
   - `EmitAlert` and `AppendEvent` carry `timeout=5`;
   - the repo's `upsert_entry` carries `budget_s=5`.
7. `test_emit_alert_timeout_takes_alert_failed_path`:
   - `EmitAlert` raises `aio_rpc_error(DEADLINE_EXCEEDED)`.
   - `_eval_pair` raises (pinned by `test_live_loop_telemetry.py:216`); `triggers{alert_failed}` == 1;
     `_last_state` is not committed.
   - The next call alerts. A direct second call works because S-9 compares against
     `_hydrated_entry_at`, not `_last_entry_at`.
8. `test_restart_entry_not_realerted`:
   - After `hydrate_cooldowns()` with a repo row whose `last_entry_at` equals the bar time, an entry
     decision on that bar sets `_last_state[key] is True`.
   - `EmitAlert` and `AppendEvent` are not awaited.
   - A row with a different `last_entry_at` still alerts.
9. `test_live_evaluator_wired_with_call_timeout`:
   `"call_timeout_s=_LIVE_CALL_TIMEOUT_S" in "".join(inspect.getsource(app_main.serve).split())`
   (precedent `test_pipeline_boot.py:84-92`).
10. `tests/test_live_loop_telemetry.py:115` and `:176`: change `async def _get_bars(req):` to
    `async def _get_bars(req, **_kw):`. Nothing else in that file changes.
11. RED before Step 9:
    - no `_PAIR_COMPUTE_DEADLINE_S`, so the hang never returns; the `wait_for` in the test harness is
      the test's own guard, so wrap the cycle in `asyncio.wait_for(…, 5)` and assert no TimeoutError;
    - no timeout or budget kwargs, no suppression, the 215 alert is sent before `evaluate`.
12. C-13: scenario values are inline single-consumer. Fixtures come from conftest and `test_live_loop`.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_live_loop_evaluates.py tests/test_live_loop_telemetry.py tests/test_live_loop.py -q && uv run pytest --cov=app --cov-fail-under=40 -q && uv run ruff check . && uv run ruff format --check .
grep -n "from tests.conftest import\|from tests.test_live_loop import" services/xstockstrat-analysis/tests/test_live_loop_evaluates.py
```

---

### Step 11 — service: closed-bar cutoff and the once-per-session memo (D-23, D-25, D-26, D-27, D-29)

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/engine/live_loop.py` — modify
- `services/xstockstrat-analysis/app/main.py` — modify

**Reviewers**: Service owner `xstockstrat-analysis` — backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Lands with**: `Step 12`

**Codebase Evidence**:
- The calendar ask to copy is `DataStageEnsure._ask` (`app/engine/data_stage_ensure.py:200-224`):
  - `self._marketdata.GetLastClosedSession(marketdata_pb2.GetLastClosedSessionRequest(as_of=_ts(self._now())), metadata=[*SYSTEM_READ_META, ("x-trace-id", uuid.uuid4().hex)], timeout=ASK_TIMEOUT_S)`;
  - it parses `session_date`, `closed_at`, `day_start` and `day_end`;
  - it catches `(grpc.RpcError, TimeoutError, ValueError)`.
  `ASK_TIMEOUT_S = 2` is at `:29` and `_ts` at `:125-128`.
- `DataStageRuns.read(session)` (`:68-70`) is one bounded transaction. Its row has `done_at`
  (`_RUN_COLUMNS` `:35-37`).
- `JobGraphSettings.data_stage_enabled()` / `.data_stage_delay_minutes()` (`app/engine/job_graph.py:231-236`)
  are the clamped readers 368 uses.
- Circular import: `import app.engine.data_stage_ensure` loads `app.engine.live_loop`
  (Execution Summary § Measured; `app/jobs/__init__.py:15`, `app/jobs/evaluation_parity.py:12`).
- Bars: marketdata stamps a daily bar at 00:00 NY (`…T05:00:00Z` in winter, design D-23).
  `day_start` is 00:00:00 NY and `day_end` is 23:59:59 NY (`marketdata.proto:215-216`) → S-1.
- `_definition_fingerprint(definition_json: dict)` is at `app/handlers/servicer.py:7814-7830`. Its
  exclusions are `{"display_name", "active", "live_enabled", "origin"}` (`:7811`; ANALYSIS-3: hash
  the decoded row dict). `denied_symbols`, `signal_params` and the cooldown fields are included.
- `live_loop` imports private helpers from the servicer (`:47-58`); `_definition_fingerprint` joins them.
- Constructor sites: `app/main.py:162-172`, plus the tests listed in Step 12.
- `_load_benchmark_bars(self, definition)` is at `:594-635`. A direct test calls it with one argument
  (`tests/test_live_source_symbol.py:62`).
- `telemetry.record_live_loop_drain_failure(source)` is at `app/telemetry.py:620`.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. **`ClosedBarCutoff`**, a new class in `live_loop.py`.
   - Constructor: `__init__(self, marketdata, runs, settings, *, now=lambda: datetime.now(UTC))`. Keep
     `self._calendar` (the last good `(session, closed_at, day_start, day_end)`) and
     `self._keep_before` (the last good bound).
   - `async def current(self) -> datetime | None`:
     a. Lazily import `ASK_TIMEOUT_S` and `_ts` from `app.engine.data_stage_ensure`, with a ≤ 2-line
        constraint comment: "lazy: data_stage_ensure → app.jobs → evaluation_parity imports this
        module".
     b. Ask `GetLastClosedSession` exactly as `_ask` does (same metadata, trace id and timeout). On
        `(grpc.RpcError, TimeoutError, ValueError)`: WARN
        `live_loop: calendar ask failed (%s: %s) — reusing last cutoff`, call
        `telemetry.record_live_loop_drain_failure("calendar")` and return `self._keep_before`, which is
        `None` if a cutoff was never obtained (D-25).
     c. Admission:
        - When `settings.data_stage_enabled()`: `run = await runs.read(S)` (the same catch and counter
          on an exception, also covering `asyncpg`/`OSError`: catch `Exception` here, as it is the
          last-good fallback); admitted iff `run is not None and run["done_at"] is not None`.
        - Otherwise: admitted iff `now() >= closed_at + timedelta(minutes=settings.data_stage_delay_minutes())`
          (D-23).
     d. `keep_before = day_end + timedelta(seconds=1)` if admitted, else `day_start` (S-1). Store it
        and return it.
   - Add `admit_all` behaviour only in tests (Step 12), not here.
2. **Constructor:** `LiveEvaluationLoop.__init__(..., portfolio_stub=None, *, cutoff)`. Store
   `self._cutoff`. Add `self._evaluated: dict[tuple[str, str, str], tuple[datetime, str]] = {}`
   (the memo, in memory only, D-27).
3. **`_run_cycle`:**
   - At the top, `keep_before = await self._cutoff.current()`. If `None`, WARN
     `live_loop: no closed-session cutoff yet — skipping cycle` and return, leaving the cursor
     untouched.
   - In the row loop, after the parse/validate `try` from Step 7, compute
     `fingerprint = _definition_fingerprint(d["definition_json"])` once per row. Carry it as a 6th
     element of each `records` tuple and update the unpacking at `:496`.
   - Call `self._eval_pair(definition, symbol, throttle, deny_entry=deny_entry, cutoff=keep_before, fingerprint=fingerprint)`.
   - `_EVAL_UNCHANGED` records no `pairs` outcome, leaves the consecutive-timeout counter unchanged,
     and counts into the summary's `unchanged=%d`.
   - Unreadable rows count into the summary's `unreadable=%d` (S-8).
4. **`_eval_pair(self, definition, symbol, throttle, deny_entry=False, *, cutoff=None, fingerprint=None)`:**
   - When both are set and `self._evaluated.get(key) == (cutoff, fingerprint)` and
     `key not in self._fund_unavailable`, return `_EVAL_UNCHANGED` before any RPC.
   - Pass `cutoff` into `_compute_pair`.
   - After `_apply_pair` returns normally (throttled, steady-state, transition and empty-decisions all
     count), set `self._evaluated[key] = (cutoff, fingerprint)` when both are set and the key is not in
     `_fund_unavailable`.
   - Never commit on `_EVAL_NO_BARS`, `_EVAL_TIMEOUT` or an exception (`alert_failed` included) (D-27).
5. **`_compute_pair(..., cutoff=None)`:**
   - After `GetBars`, when `cutoff` is set, keep `bars = [b for b in bars if b.time.ToDatetime(tzinfo=UTC) < cutoff]`.
   - Empty after trimming → `_EVAL_NO_BARS` (D-29).
   - Pass `cutoff` to `_load_benchmark_bars(definition, cutoff=None)`, which trims each benchmark
     series the same way.
6. **`app/main.py`:**
   - Move `from app.engine.job_graph import JobGraphSettings` and
     `pipeline_settings = JobGraphSettings(cfg_watcher)` (`:246`, `:250`) above the
     `LiveEvaluationLoop` construction. Leave the later pipeline wiring using the same variable
     (S-10).
   - Import `DataStageRuns` there too.
   - Add `cutoff=ClosedBarCutoff(servicer._marketdata, DataStageRuns(db_pool), pipeline_settings)` to
     the `LiveEvaluationLoop(...)` call.
   - The `test_pipeline_boot.py:84-92` string pins (`DataStageRuns(db_pool)`, a single
     `PipelineJobsRepository(`) stay true.
7. **Header propagation (C-03):** the one new outbound call (`GetLastClosedSession`) carries
   `SYSTEM_READ_META` and `x-trace-id`, exactly as `data_stage_ensure.py:205-209`. It is a background
   system read, PLAT-4's recorded feature-224 `system` exception.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_live_loop.py tests/test_live_loop_evaluates.py tests/test_live_loop_telemetry.py tests/test_held_position_drains.py tests/test_fundamentals_formula_servicer.py tests/test_fundamentals_pit_pager.py tests/test_owner_header_guard.py tests/test_evaluation_end_to_end.py tests/test_entry_backfill.py tests/test_sector_params.py tests/test_pipeline_boot.py -q && uv run ruff check app/engine/live_loop.py app/main.py && uv run ruff format --check app/engine/live_loop.py app/main.py
grep -n "SYSTEM_READ_META\|x-trace-id\|GetLastClosedSession" services/xstockstrat-analysis/app/engine/live_loop.py
```

---

### Step 12 — test: @AC-6, cutoff/memo units and the `cutoff` seam at every construction (D-22, D-23, D-25, D-26, D-27)

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/conftest.py` — modify
- `services/xstockstrat-analysis/tests/test_live_loop.py` — modify
- `services/xstockstrat-analysis/tests/test_held_position_drains.py` — modify
- `services/xstockstrat-analysis/tests/test_fundamentals_formula_servicer.py` — modify
- `services/xstockstrat-analysis/tests/test_fundamentals_pit_pager.py` — modify
- `services/xstockstrat-analysis/tests/test_live_loop_evaluates.py` — modify

**Reviewers**: Service owner `xstockstrat-analysis` — backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Lands with**: `Step 11`

**Codebase Evidence**:
- `LiveEvaluationLoop(` constructions: `grep -rn "LiveEvaluationLoop(" tests app` gives
  `tests/conftest.py:107`, `tests/test_live_loop.py:42` (`_make_loop`),
  `tests/test_fundamentals_formula_servicer.py:80`, `tests/test_fundamentals_pit_pager.py:171` and
  `app/main.py:162` (Step 11), plus Step 8's new `real_pg` construction in
  `tests/test_live_loop_evaluates.py`.
- `fake_eval` fakes with the fixed signature `(defn, symbol, throttle, deny_entry=False)`:
  - `tests/test_live_loop.py:255, 723, 748, 762, 790, 814, 866, 914, 939, 955, 1105, 1367`;
  - `tests/test_held_position_drains.py:196`.
  `tests/test_live_loop.py:1689` is an `AsyncMock()` (accepts keyword arguments; unchanged).
- `tests/conftest.py:1251-1312` `FakeDataStageRuns(clock)` has `seed(session, *, closed_at, done_at=…)`
  and `read(session)`.
- `snapshot_watcher(**values)` (`tests/conftest.py:61-91`) answers `get_bool` / `int_positive` for
  `pipeline.*`.
- `daily_bars` (`:566-583`) stamps 05:00 UTC, which is 00:00 NY in November (matching @AC-6's "00:00
  New York").

**TDD**: `red-green required`

**Covers**: `AC-6`

**Instructions**:
1. `tests/conftest.py`:
   - Add `admit_all_cutoff()`. It returns an object whose `async def current()` returns
     `datetime.max.replace(tzinfo=UTC)`: it admits every fixture bar; it is the D-26 seam. Place it
     next to `real_live_loop`.
   - Give `real_live_loop` a keyword `cutoff=None`, passed as `cutoff=cutoff or admit_all_cutoff()`.
2. Pass `cutoff=admit_all_cutoff()` at `test_live_loop.py:42`, `test_fundamentals_formula_servicer.py:80`,
   `test_fundamentals_pit_pager.py:171` and Step 8's `real_pg` construction.
3. Change the 14 `fake_eval` signatures listed above to
   `async def fake_eval(defn, symbol, throttle, deny_entry=False, **_kw):`. Their bodies are unchanged.
4. **@AC-6** `test_ac6_decides_on_last_closed_bar_at_369_cutoff`, parametrized over the three Examples
   rows (`close_26`, `close_27`, `run_done`, `used`, `in_position`, `alerts`):
   - Clock: `now = 2026-11-30T15:00Z`.
   - The marketdata stub answers `GetLastClosedSession` with `session_date="2026-11-27"`,
     `day_start=2026-11-27T05:00Z` and `day_end=2026-11-28T04:59:59Z`, plus `GetBars` with
     `daily_bars(date(2026, 11, 30), 4, closes=[94, close_26, close_27, 104])`.
   - `FakeDataStageRuns(lambda: now).seed(date(2026, 11, 27), closed_at=…, done_at=now if run_done else None)`.
   - The cutoff is `ClosedBarCutoff(md, runs, JobGraphSettings(snapshot_watcher()), now=lambda: now)`.
     Pass it through `real_live_loop(..., cutoff=…)`.
   - Assert:
     - the last `ComputeIndicator` request's `values[-1]` equals the used bar's close (101/95 when
       2026-11-27 is used, 95 when 2026-11-26 is used);
     - the `_last_state` value;
     - `EmitAlert.await_count` (1 or 0).
5. Cutoff units:
   - **Data stage disabled:** with `snapshot_watcher(**{"pipeline.data_stage_enabled": False})`, use
     `now` before and after `closed_at + 30 min`.
     - Before: `current() == day_start`.
     - After: `current() == day_end + 1 s`.
   - **Failed ask:** when the ask raises `aio_rpc_error(UNAVAILABLE)`, the result equals the previous
     good bound and `drain_failures{source="calendar"}` == 1.
   - **Never obtained:** with no prior good answer, `current() is None` and `_run_cycle` sends no
     `GetBars` and leaves `_cursor_key` unchanged.
   - **Header test:** the `GetLastClosedSession` metadata holds `x-user-id: system`,
     `x-internal-caller` and a non-empty `x-trace-id`, and `timeout=2`.
6. Memo units (D-27):
   - **Unchanged definition:** two `_run_cycle()` calls with the same cutoff and definition send one
     `GetBars` in total, and the second records no `pairs` outcome.
   - **Edited definition:** editing the row's `definition_json` (a new `denied_symbols` entry that
     leaves the pair in the universe, or a changed rule threshold) re-evaluates.
   - **Cutoff advance:** advancing the cutoff (the run-done flip) re-evaluates.
   - **No commit after failure or 215:** after a `_EVAL_NO_BARS` cycle, an `alert_failed` cycle, or
     when the key is in `_fund_unavailable`, the next cycle re-evaluates.
7. **Zero bars after trimming → `no_bars` (D-29):** every `GetBars` bar lies after the cutoff →
   `pairs{no_bars}` == 1 and `evaluate` is not awaited.
8. **Boot pin (D-26):** `"cutoff=ClosedBarCutoff(" in inspect.getsource(app_main.serve)`.
9. RED before Step 11:
   - `ClosedBarCutoff` and `admit_all_cutoff` do not exist;
   - @AC-6's first row evaluates the forming 104 bar and enters (a false alert);
   - its third row enters on 2026-11-27;
   - the memo is absent, so `GetBars` runs every cycle.
10. C-13:
    - `admit_all_cutoff` gets its home in conftest, because it has four or more consumers;
    - the `GetLastClosedSession` response is a single-consumer value, inline in the new module;
    - fixtures come from conftest.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest -q && uv run pytest --cov=app --cov-fail-under=40 -q && uv run ruff check . && uv run ruff format --check .
grep -n "def admit_all_cutoff\|cutoff=" services/xstockstrat-analysis/tests/conftest.py
grep -rn "LiveEvaluationLoop(" services/xstockstrat-analysis/tests | wc -l
```

---

### Step 13 — docs: analysis CLAUDE.md and the merge-order row (D-6, D-13, D-25)

**Status**: `done`
**Service**: `services/xstockstrat-analysis/CLAUDE.md`, `docs/roadmap/features/`
**Files**:
- `services/xstockstrat-analysis/CLAUDE.md` — modify
- `docs/roadmap/features/merge-order.md` — modify

**Reviewers**: none

**Codebase Evidence**:
- `services/xstockstrat-analysis/CLAUDE.md` § Observability lists
  `analysis.live_loop.pairs{outcome ok|no_bars|error}` and
  `analysis.live_loop.drain_failures{source signals|held|watchlist}`.
- The § Role paragraph says the live loop "continuously evaluates `live_enabled` strategies".
- `docs/roadmap/features/merge-order.md` § Blocking Dependencies is a table with the columns
  `| Feature | Must wait for | Reason | Resolved |`. It has no row for 381 or 382
  (`grep -n "381\|382\|pipeline-cutover" docs/roadmap/features/merge-order.md` → none).

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. In the analysis `CLAUDE.md` § Observability:
   - `pairs{outcome ok|no_bars|error|unreadable|timeout}`;
   - `drain_failures{source signals|held|watchlist|calendar}`.
2. In the § Role live-loop sentence, add one clause: the loop decides on closed session bars only,
   admitted at 369's cutoff (the data-stage run done; with the data stage off, close plus
   `pipeline.data_stage_delay_minutes`), and evaluates each pair once per closed session (feature 382).
3. Add the row
   `| \`pipeline-cutover\` (381) | \`fix-live-loop-evaluates\` (382) | **Hard — merge order only.** 381 deletes \`app/engine/live_loop.py\`; 382 fixes it first to restore staging live alerts and the real transition baseline 381's parity check measures. 381 must also retire design.md § Items 381 Must Retire (382). | No |`.

**Verification**:
```bash
grep -n "unreadable|timeout\|calendar" services/xstockstrat-analysis/CLAUDE.md
grep -n "fix-live-loop-evaluates" docs/roadmap/features/merge-order.md
```

---

## Deviation Log

### DV-1 — Steps 1–8 land in one commit (sequential mode)
- **Expected**: one commit per step (or per service/test pair).
- **Actual**: Steps 1–8 committed together.
- **Reason**: all four test steps append to the one new module `tests/test_live_loop_evaluates.py`, and this harness has no non-interactive partial staging; each pair was still driven red → green in order (context.md § sdd-execute).
- **Disposition**: accepted by the worker under the operator's sequential-mode approval; no behaviour change.

### DV-2 — Step 6 unit test monkeypatches `bounded_txn` instead of using `FakePool`
- **Expected**: `FakePool`/`FakeConn` log assertions (`BEGIN; SET LOCAL statement_timeout`, `COMMIT`, `release`).
- **Actual**: conftest's `FakeConn` models only read transactions — `execute` returns `None`, so `bounded_txn`'s COMMIT check raises `TxnNotCommitted`. The unit test patches `strategy_cooldowns.bounded_txn` with a recording context manager (budget, pool, SQL, args, raw `execute` not used); the `real_pg` test `test_budgeted_upserts_persist` proves the real bounded transaction.
- **Disposition**: in-scope test-shape change; conftest untouched.

### DV-3 — D-24 narrowed by D-32 (operator blocker decision)
- **Expected**: Step 9 Instructions 2 — `timeout` on `TimeoutError or _is_transient_formula_error(e)` (any `grpc.RpcError`).
- **Actual**: `live_loop._is_pair_timeout`: `TimeoutError`, a `DEADLINE_EXCEEDED`/`UNAVAILABLE` `grpc.RpcError`, or a sandbox-timeout `FormulaExecutionError`. Refusals stay `error`.
- **Reason**: the full suite turned `tests/test_unreadable_formula.py::test_live_loop_permission_denied_pair_is_isolated_and_cycle_continues` red; it pins feature 289 @AC-11 (durable, `private-by-default-templates.feature:22-25`). Raised as a blocker; the operator chose "Narrow" (C-16 PRESERVE; avoids a refusal-driven early break).
- **Disposition**: D-32 in debate.md; design.md item 5 updated; Step 10's classification test gains deadline/unavailable/refusal cases.

### DV-4 — Step 10's 215 tests reuse the feature-215 fixtures through an alias, not inheritance
- **Expected**: tests built from `TestLiveLoopFundamentalsDenyEntry_feature215` helpers.
- **Actual**: imported as `_F215` and used through one instance, so pytest does not re-collect that class's own tests in the new module.
- **Disposition**: test-shape only.

### DV-5 — ClosedBarCutoff catches one broad `Exception` around the ask and the run read
- **Expected**: Step 11 Instructions 1b/1c — `(grpc.RpcError, TimeoutError, ValueError)` around the ask, `Exception` around `runs.read`.
- **Actual**: one `except Exception` around both, with the same WARN, `drain_failures{calendar}` count and last-good fallback.
- **Disposition**: same observable behaviour (the spec already widened the read side to `Exception` as the last-good fallback); one handler instead of two.

### DV-6 — the zero-component unit asserts one evaluation over two cycles
- **Expected**: Step 8 Instructions 6 — `GetBars` called each cycle.
- **Actual**: with the Step 11 memo (D-27) the second cycle is `unchanged`; the test asserts one `GetBars`. This was the only existing multi-cycle test the memo turned red (the impl-spec review warning).
- **Disposition**: test follows the approved D-27 behaviour.
