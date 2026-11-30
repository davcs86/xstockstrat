# Defect: analysis virtual_time fixture starts on a fractional clock, flaking the data-stage ensure test

**Recorded**: 2026-11-30
**Severity**: SEV-3
**Impact type**: flaky-test
**Environment**: dev (main-dev@97de2f07)
**Affected service(s)**: xstockstrat-analysis
**Config-only fix possible**: no

## Observed

`tests/test_data_stage_ensure.py::test_a_pending_pass_advances_only_after_the_spacing` (feature 368)
fails intermittently: `pass_created_at` is 17:00:05 instead of 17:00:00. Measured: 4 of 15 runs of the
whole file fail on an unmodified main-dev tree; the test passes 8 of 8 when run alone. It blocked
feature 369's Steps 5+6+7 full-suite verification.

## Expected

The test is deterministic: the pass advances on the 17:00:00 tick.

## Reproduction

1. `cd services/xstockstrat-analysis && uv sync --extra dev`
2. Run `uv run pytest -q tests/test_data_stage_ensure.py` 15 times; some runs fail.

## Evidence

`services/xstockstrat-analysis/tests/conftest.py:582`
> self.now = loop.time()

`services/xstockstrat-analysis/app/engine/data_stage_ensure.py:179`
> if self._checked_at is not None and mono - self._checked_at < PASS_CHECK_PERIOD_S:

The virtual clock starts at the real, fractional `loop.time()` and advances in 5-second steps, so
`mono - self._checked_at` can evaluate to 59.999… and skip the 17:00:00 check for one tick. With the
start rounded up to an integer (`float(math.ceil(loop.time()))`, a temporary reverted edit) the
same file failed 0 of 15 runs.

## Root cause hypothesis

Floating-point error in the test clock, not in the product code: in production a missed check only
delays the pass by one ensure tick. The fix belongs in the shared `VirtualTime` fixture (start on
an integer so 5-second steps stay exact).

## Confidence

high
