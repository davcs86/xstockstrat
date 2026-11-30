# Product Spec: fix-analysis-virtual-time

**Type**: bug
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-30-analysis-virtual-time-float-start-flake-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-30

---

## Problem Statement

Observed: `services/xstockstrat-analysis/tests/test_data_stage_ensure.py::test_a_pending_pass_advances_only_after_the_spacing`
fails intermittently with `pass_created_at` 17:00:05 instead of 17:00:00 — 4 of 15 whole-file runs on
an unmodified `main-dev@97de2f07`; 8 of 8 when the test runs alone. It blocks feature 369's full-suite
verification and makes CI red at random.

Expected: the test is deterministic; the pass advances on the 17:00:00 tick in every run.

## Functional Requirements

- **FR-1.** The analysis `VirtualTime` test clock keeps whole-second gaps exact: a 60 s span of
  5-second advances measures exactly 60.0 s whatever fractional value the real loop clock reads at
  fixture start (`@AC-1`).
- **FR-2.** The data-stage ensure test `test_a_pending_pass_advances_only_after_the_spacing` is
  deterministic: the pass advances on the 17:00:00 tick in every run (`@AC-2`).

## Reproduction Steps

1. `cd services/xstockstrat-analysis && uv sync --extra dev`
2. Run `uv run pytest -q tests/test_data_stage_ensure.py` 15 times; some runs fail.

## Root Cause Hypothesis

`VirtualTime.__init__` (`tests/conftest.py:582`) sets `self.now = loop.time()`, a fractional real
monotonic value. Repeated 5-second advances then make `mono - self._checked_at`
(`app/engine/data_stage_ensure.py:179`) evaluate to 59.999… for a 60-second gap, so one pass check is
skipped. Starting the clock on an integer made the file fail 0 of 15 runs (temporary reverted edit).
Test-harness defect only: in production a skipped check delays a pass by one ensure tick.

## Affected Services

xstockstrat-analysis (test harness only)

## Fix Scope

- [x] No proto changes anticipated
- [x] No database migrations anticipated
- [x] No config key changes anticipated
- [x] No product-code change anticipated (fix is in `tests/conftest.py` `VirtualTime`)

## Acceptance Criteria

See `acceptance.feature` — the regression scenario(s) that must fail on the buggy behavior and pass
after the fix (Constitution **C-15**). Plus: existing tests pass; affected service(s) smoke-tested on
dev.

## Out of Scope

- Refactoring unrelated to the bug
- Performance improvements unrelated to the fix
- Changing `DataStageEnsure`'s production throttle arithmetic
