# Implementation Spec: fix-analysis-virtual-time

**Status**: `pending`
**Created**: 2026-11-30
**Feature**: `docs/roadmap/features/373-fix-analysis-virtual-time/feature.md`
**Total Steps**: 1
**Feature Branch**: `feature/fix-analysis-virtual-time`

---

## Execution Summary

The fix is one `test` step that changes only the analysis test harness. `VirtualTime.__init__`
(`services/xstockstrat-analysis/tests/conftest.py:582`) starts on `float(math.ceil(loop.time()))`
instead of the fractional `loop.time()`. A whole-second start keeps every 5-second advance exact.
The step adds a deterministic regression test for the clock (AC-1). AC-2 is covered by the existing
`test_a_pending_pass_advances_only_after_the_spacing`, which becomes deterministic once the clock is
fixed. The test, the fix and the RED→GREEN cycle all live in one step, so no step is ever committed
with a red test and no `**Lands with**` unit is needed.

No design phase ran. Triage recommended design depth `skip` (Track C, `docs/runbooks/bug-triage.md`
§ Track C step 3) and status went `draft` → `/sdd-spec` directly. There is no `recon.md` or
`design.md`, so all evidence below was found in this session.

**Consumer surfaces (C-14).** None. This is a test-harness-only defect (product-spec § Affected
Services). No product code, UI segment or Agent tool changes.

**Proto / migration / config key.** None (product-spec § Fix Scope). No `proto`, `proto-gen`,
`migration` or `config` step exists.

**Ceiling, not rounding.** The start is rounded **up** (`math.ceil`), the variant measured in the
defect report. That way the virtual clock never starts earlier than the real loop clock, so a timer
that was already on the loop when the fixture started still fires in order.

**Measurements this session** on `feature/fix-analysis-virtual-time@47cbdc4` (≡ origin, contains
`origin/main-dev`). Each fix variant was applied through a temporary pytest plugin outside the repo,
and no tracked file was changed:
- Unmodified tree, `uv run pytest -q tests/test_data_stage_ensure.py` ×15: **9 of 15 runs failed**.
  Most failures were `test_a_pending_pass_advances_only_after_the_spacing`. The same root cause also
  failed `test_ac50_the_last_pass_is_marked_done_with_a_symbol_still_pending` (`:272`) once and
  `test_a_run_done_after_16_hours_gets_its_finality_job_at_done` (`:399`) once. The defect is wider
  than the one test the report names.
- Integer start (`float(math.ceil(...))`), same file ×15: **0 of 15** failed (29 passed each run).
  All four `virtual_time` consumer files ×3: `90 passed` each run.
- Start pinned to the fractional `1234.5678`: `test_a_pending_pass_advances_only_after_the_spacing`
  failed **every** run (2 of 2), and so did `3.7`. `12345.678901`, `98765.4321`, `5000.1` and
  `777.77` passed. Only some fractional starts drift.
- Clock probe with the real `VirtualTime` on a stub loop reading `1234.5678`, 200 × `advance(5)`:
  12 of the 12-step (60 s) windows came out `59.99999999999977`. The integer start gave 0. The
  Step 1 test, run from a scratch copy outside the repo, failed on the pre-fix fixture with
  `assert {59.99999999999977, 60.0} == {60.0}` and passed with the integer start.
- Full suite `uv run pytest --cov=app --cov-fail-under=40`: `2416 passed`, coverage 92.85% (the
  flake did not fire on that run). `ruff check .` clean; `ruff format --check .` → `182 files
  already formatted`.

## Scenario Coverage (C-15)

| Scenario | Covered by | Test |
|---|---|---|
| `@AC-1` | Step 1 | new `test_the_virtual_clock_keeps_whole_second_gaps_exact_from_a_fractional_start` (`tests/test_data_stage_ensure.py`) — deterministic RED on the pre-fix tree |
| `@AC-2` | Step 1 | existing `test_a_pending_pass_advances_only_after_the_spacing` (`tests/test_data_stage_ensure.py:284`), plus the 15-run loop in Verification |

**AC-1 example value (flag for `/sdd-review`).** The scenario's example reading `12345.678901` does
**not** drift: start-to-+60 s and every 60 s window are exact there, measured above. It cannot be a
RED. The test therefore uses `1234.5678`, which drifts deterministically, and checks every 60-second
window after the start, not only the first. That is the failure `data_stage_ensure.py:179` actually
hits: `checked_at` is taken mid-sequence. The scenario's `Then` holds under the reading "the gap
between a start point and the virtual time 60 s later". The scenario's example value and wording
need a matching edit in `/sdd-review`. `@AC-*` IDs are append-only, but the text is not frozen.

## Step Dependencies

- Step 1 stands alone. The RED→GREEN cycle runs inside the step (`.claude/skills/sdd-execute/reference/tdd-gate.md`
  § The protocol). The regression test is written and run RED first, then the one-line fixture fix
  turns it GREEN. Only the green tree is committed (F-05). No §C trigger applies, so no
  `**Lands with**` is declared.

---

### Step 1 — test: start `VirtualTime` on a whole second, with a regression test

**Status**: `pending`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/conftest.py` — modify
- `services/xstockstrat-analysis/tests/test_data_stage_ensure.py` — modify

**Reviewers**: `xstockstrat-analysis` owner — backtest reproducibility, strategy scoring
determinism, no look-ahead bias (here: determinism of the shared `virtual_time` test clock)

**Codebase Evidence**:
- `grep -n "self.now = loop.time()" services/xstockstrat-analysis/tests/conftest.py` → `582`, inside
  `class VirtualTime:` (`:577`). `advance()` sets `target = self.now + seconds` and ends with
  `self.now = target`, so each step adds to the running float.
- `services/xstockstrat-analysis/tests/conftest.py:603` `async def virtual_time():` builds
  `VirtualTime(loop)` and then patches `loop.time = lambda: vt.now` (`:606`). The start is the real
  monotonic reading at fixture setup.
- `VirtualTime` reads only `loop.time()` (in `__init__`) and `self._loop._scheduled` (in `advance`).
  A stub that has those two attributes is enough to construct and advance it.
- Import block: `services/xstockstrat-analysis/tests/conftest.py:6-14` is stdlib, alphabetical, and
  has no `import math`. `:10 import importlib.util`, `:11 import pathlib`.
- `services/xstockstrat-analysis/app/engine/data_stage_ensure.py:31` `PASS_CHECK_PERIOD_S = 60`;
  `:179` `if self._checked_at is not None and mono - self._checked_at < PASS_CHECK_PERIOD_S:`. A
  60 s gap computed as `59.99999999999977` skips one pass check. That is a product throttle and out
  of scope (product-spec § Out of Scope).
- `services/xstockstrat-analysis/tests/test_data_stage_ensure.py:87` wires
  `monotonic=lambda: self.vt.now`, and `_Stage.run` (`:97-103`) advances by `step=5`.
  `:284-297` is `test_a_pending_pass_advances_only_after_the_spacing`, and it asserts
  `pass_created_at == _ny(S, 17)` at `:294`. The next test starts at `:300`.
- `services/xstockstrat-analysis/tests/test_data_stage_ensure.py:3-4` `import asyncio`,
  `import logging`. `:16-22` is the `from tests.conftest import (FakeDataStageRuns, FakeJobRepo,
  RecordingStub, aio_rpc_error, snapshot_watcher,)` block, which does not yet import `VirtualTime`.
- `virtual_time` consumers (grep `virtual_time\|VirtualTime` in `tests/`): `test_data_stage_ensure.py`,
  `test_job_graph_worker.py`, `test_owner_header_guard.py` (`:531`), `test_pipeline_telemetry.py`
  (`:172`). Nothing compares `vt.now` with a real-clock value, so a later start does not change them
  (90 passed ×3 with the integer start, above).
- Ruff for analysis: `pyproject.toml:40-41` `[tool.ruff.lint] select = ["E", "F", "I", "UP"]`, so
  import order (`I`) is enforced.
- Test data (C-13): the fractional reading `1234.5678` is a one-off for this scenario with a single
  consumer, so it stays inline and nothing moves to `conftest.py`.

**TDD**: `red-green required`

**Covers**: `AC-1, AC-2`

**Instructions**:
1. **RED — write the AC-1 regression test first.** In
   `services/xstockstrat-analysis/tests/test_data_stage_ensure.py`:
   - Add `import types` to the stdlib imports (`:3-4`), in ruff-isort order.
   - Add `VirtualTime` to the `from tests.conftest import (...)` block (`:16-22`). Ruff's
     case-sensitive order puts it after `RecordingStub` and before `aio_rpc_error`.
   - Insert this test directly after `test_a_pending_pass_advances_only_after_the_spacing` (ends
     `:297`), before `test_a_lost_advance_follows_the_row_another_instance_advanced` (`:300`):
     ```python
     async def test_the_virtual_clock_keeps_whole_second_gaps_exact_from_a_fractional_start():
         # 1234.5678 is a real-clock reading whose 5 s steps drift; 12345.678901 does not.
         vt = VirtualTime(types.SimpleNamespace(time=lambda: 1234.5678, _scheduled=[]))
         seen = [vt.now]
         for _ in range(200):
             await vt.advance(5)
             seen.append(vt.now)
         assert {b - a for a, b in zip(seen, seen[12:])} == {60.0}
     ```
   - Run it on the unmodified fixture and **capture RED**. The assertion must fail with a set that
     contains a value other than `60.0`, for example `59.99999999999977`. That shows AC-1's `Then`
     failing today. An import or collection error is not a valid RED.
   - **Capture the AC-2 RED** with the 15-run loop in Verification item 2 on the same pre-fix tree.
     Expect at least one `test_a_pending_pass_advances_only_after_the_spacing` failure (9 of 15
     measured this session, 4 of 15 at triage). This RED is probabilistic. If a 15-run loop happens
     to show 0 failures, record "AC-2 red not reproduced in 15 runs; AC-1 is the deterministic RED"
     in `context.md` and the PR body (P-03), and do not skip the step.
2. **GREEN — fix the fixture.** In `services/xstockstrat-analysis/tests/conftest.py`:
   - Add `import math` between `import importlib.util` (`:10`) and `import pathlib` (`:11`).
   - Replace `self.now = loop.time()` (`:582`) with:
     ```python
             # A whole-second start keeps repeated 5 s advances exact (no 59.999... s gaps);
             # ceil, not round, so the clock never starts behind the loop's scheduled timers.
             self.now = float(math.ceil(loop.time()))
     ```
     The comment is 2 lines, the cap (root `CLAUDE.md` How to Act #5), and each line is within the
     ruff line length of 100.
   - Change nothing else in `VirtualTime`, the `virtual_time` fixture, or any `app/` file. Do not
     change `data_stage_ensure.py` (product-spec § Out of Scope).
3. Re-run the new test and the 15-run loop and **capture GREEN**. Then run the rest of Verification.
4. Record both captures (AC-1 red → green, AC-2 red count → 0 of 15) in the PR body and
   `context.md` (tdd-gate.md step 5).

**Verification**:
```bash
cd services/xstockstrat-analysis
# 1. AC-1 + AC-2 tests pass
uv run pytest -q -p no:cacheprovider tests/test_data_stage_ensure.py \
  -k "whole_second_gaps_exact or pending_pass_advances_only_after_the_spacing"   # expect: 2 passed
# 2. AC-2 "in every run": the whole file 15 times, zero failing runs
fails=0; for i in $(seq 1 15); do uv run pytest -q -p no:cacheprovider tests/test_data_stage_ensure.py >/dev/null || fails=$((fails+1)); done; echo "fails=$fails"   # expect: fails=0
# 3. Every virtual_time consumer still passes
uv run pytest -q -p no:cacheprovider tests/test_data_stage_ensure.py tests/test_job_graph_worker.py \
  tests/test_owner_header_guard.py tests/test_pipeline_telemetry.py   # expect: 91 passed (90 baseline + 1 new)
# 4. Full suite + CI coverage threshold (C-08); real_pg tests need /usr/lib/postgresql/*/bin/initdb
uv run pytest --cov=app --cov-fail-under=40   # expect: 2417 passed, "Required test coverage of 40% reached"
# 5. Lint/format gate (step-constraints §B)
uv run ruff check . && uv run ruff format --check .
```

---

## Deviation Log

_Populated by /sdd-execute as implementation proceeds._
