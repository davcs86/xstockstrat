# Defect: AC-8 fork-bomb watchdog test fails intermittently ("cannot observe child")

**Recorded**: 2026-12-09
**Severity**: SEV-3
**Impact type**: flaky-test
**Environment**: local (main-dev `940bcd1c` and `feature/indicators-warm-sandbox-pool`)
**Affected service(s)**: xstockstrat-indicators
**Config-only fix possible**: no

## Observed

`test_ac8_fork_bomb_is_not_a_success_the_service_recovers_and_nothing_is_unobservable` fails about
1 run in 3, on unmodified `main-dev` (`940bcd1c`) as well as on the 386 branch. The run's
`res.exit_reason` assertion and the follow-up cold run both pass. The failing assertion is the last
one: the ERROR `sandbox memory watchdog cannot observe child` (`CANNOT_OBSERVE_MSG`) was logged during
the fork bomb. The watchdog sampler read a group member that had no `VmData` line in
`/proc/<pid>/status` and reported the group as blind. The likely cause is a forked child caught mid-exit: a zombie's status has no `Vm*` lines.

## Expected

A process exiting while the sampler reads it should count as a vanished process: silent, like
`test_a_vanished_process_is_silent`. The ERROR should mean the runtime really cannot observe children,
and should not depend on fork timing.

## Reproduction

1. `cd services/xstockstrat-indicators`
2. `for i in 1 2 3 4 5 6; do uv run pytest -q -p no:cacheprovider "tests/test_sandbox_watchdog.py::test_ac8_fork_bomb_is_not_a_success_the_service_recovers_and_nothing_is_unobservable"; done`
3. Expect roughly 2 of 6 runs to fail on `assert not _messages(caplog, CANNOT_OBSERVE_MSG)`.

## Evidence

`services/xstockstrat-indicators/tests/test_sandbox_watchdog.py:450`
> def test_ac8_fork_bomb_is_not_a_success_the_service_recovers_and_nothing_is_unobservable(caplog):

`services/xstockstrat-indicators/tests/test_sandbox_watchdog.py:462`
> assert not _messages(caplog, CANNOT_OBSERVE_MSG)

`services/xstockstrat-indicators/tests/test_sandbox_watchdog.py:442` (the vanished-process rule the sampler should also apply to a zombie or exiting member)
> def test_a_vanished_process_is_silent(self, tree, state, proc_status_text):

Context: observed during feature 386 Step 7 (`docs/roadmap/features/386-indicators-warm-sandbox-pool/context.md`, Open Threads).
