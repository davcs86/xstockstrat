# Context: fix-analysis-virtual-time  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (1), fails.md (2) — see the 2026-12-02 entries keyed `fix-analysis-virtual-time`.
**Scenario promotion (C-16)**: Both `@AC-*` are DUP in services/xstockstrat-analysis/acceptance/fix-analysis-virtual-time.feature (`@feature-373`). No writes.
**Pruned artifacts**: product-spec.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/373-fix-analysis-virtual-time/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: `2026-11-30-analysis-virtual-time-float-start-flake-defect` (`git show a47de0e9:docs/reports/2026-11-30-analysis-virtual-time-float-start-flake-defect.md`).
**Open threads**: Nothing substantive (test-only change, no live behaviour to verify). The production `data_stage_ensure.py:179` float throttle can still lose one ensure tick to the same drift; this was accepted as out of scope and has no follow-up filed.

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

**What (in hindsight)**: A test-harness-only fix (SEV-3, Track C). The analysis `VirtualTime` fixture, added by feature 367, took its start time from the real, fractional `loop.time()`. For some start values, repeated 5 s advances added up to a 60 s window of `59.99999999999977`. That made `data_stage_ensure`'s `mono - checked_at < 60` throttle skip one pass check, so feature-368 ensure tests flaked at random. The shipped fix starts the clock on `float(math.ceil(loop.time()))` and adds a deterministic regression test that runs on a stub loop. Production code was not touched. The fix shipped as PR #1650 (`a2d478d4`) and was promoted in #1651 (`f30804db`) (context.md 2026-11-30 sessions; 369 implementation-spec.md:2945).

**Why (irrecoverable rationale, incl. operator rulings)**:
- **Operator ruling 2026-11-30: do it as a separate bug fix first, not inside 369.** The flake blocked feature 369's Steps 5+6+7 full-suite verification. The operator chose a separate fix over folding it into 369 (context.md 2026-11-30 /sdd-triage; 369 context.md:429).
- **Operator sign-off 2026-11-30: skip product-spec review and design.** Basis: SEV-3, a one-line harness fix, Track C `skip`. `/sdd-spec` had already passed its draft guard without a separate user `yes`, citing bug-triage.md § Track C step 3. The operator recorded the sign-off afterwards (context.md 2026-11-30 sdd-spec + "operator gate decision" sessions).
- **The product throttle was deliberately left alone.** In production a 59.999… gap only delays a pass by one ensure tick, so the defect is a test-determinism problem, not a product bug (product-spec.md@a47de0e9:38, :61 "Changing DataStageEnsure's production throttle arithmetic" out of scope; report :41-42).

**Rejected alternatives & why**:
- Fixing the float compare in `data_stage_ensure.py:179` (an epsilon or integer comparison) — lost because the production impact is only a one-tick delay, and it was explicitly out of scope (product-spec.md@a47de0e9:38,61; implementation-spec.md@a47de0e9:102-105).
- Using triage's AC-1 example value `12345.678901` — lost because it does not drift at all, so it cannot be a RED. Replaced by `1234.5678` at operator request (implementation-spec.md@a47de0e9:63-69; context.md 2026-11-30 operator gate).
- Relying on AC-2 (the 15-run whole-file loop) as the RED — demoted because it is probabilistic. The stub-loop clock test (AC-1) became the deterministic RED (implementation-spec.md@a47de0e9:144-151; context.md sdd-spec open thread 3).
- (round vs ceil: the reason is kept in the shipped code comment at `services/xstockstrat-analysis/tests/conftest.py:927-928`, so it is excluded.)

**Scars & gotchas**:
- **Only some fractional starts drift.** `1234.5678` and `3.7` failed every run; `12345.678901`, `98765.4321`, `5000.1` and `777.77` passed (implementation-spec.md@a47de0e9:45-47). Whether the bug shows depends on the value. A scenario example picked by intuition can be a false RED.
- **The drift hits windows that start mid-sequence, not only the first one.** `checked_at` is taken partway through the advance sequence, so the regression test checks every 60 s window (`zip(seen, seen[12:])`), not just start→+60 (implementation-spec.md@a47de0e9:66-68).
- **The report understated the blast radius.** It named one test failing 4/15 runs. Measured at spec time: 9/15 whole-file runs failed, and two more tests (`test_ac50_the_last_pass_is_marked_done_with_a_symbol_still_pending`, `test_a_run_done_after_16_hours_gets_its_finality_job_at_done`) failed from the same root cause. The RED at execute was 14/15. 369 saw about 3 in 4 (context.md sdd-spec + sdd-execute; 369 implementation-spec.md:2944).
- **The test passes 8/8 when run alone but flakes in the whole file** (report :13-14). Why isolation hides it (presumably the `loop.time()` value when the fixture starts) is **not written down anywhere**; this is inferred, not recorded.
- **A deterministic RED needs no real loop.** `VirtualTime` reads only `loop.time()` and `loop._scheduled`, so `types.SimpleNamespace(time=..., _scheduled=[])` is enough to construct and advance it (implementation-spec.md@a47de0e9:98-99).
- **Fix variants were measured through a temporary pytest plugin outside the repo**, with no tracked file edited (implementation-spec.md@a47de0e9:35-37).
- Execute had to run `ruff format` on its own inserted lines before the format check passed (context.md sdd-execute).

**Permanent deviations (shipped contradicts design)**: none. No design.md exists. The shipped code at `conftest.py:927-929` and `test_data_stage_ensure.py:302-309` matches the spec, and the execute log records "Deviations: none".

**Cross-feature signal**:
- The 2026-11-28 virtual-clock reuse pattern (insights.md:4888-4890, from 367) shipped with a hidden float-base defect. Its rule says to "mutation-check" tests, but that did not catch a nondeterminism that only shows up when the whole file runs. A 368 test inherited the flake, and it blocked 369. This is a chain across three features (367 fixture → 368 test → 369 blocked).

**Deferred follow-ons**:
- None filed. The production `data_stage_ensure.py:179` float throttle can still lose one tick to the same drift, accepted as out of scope (product-spec.md@a47de0e9:38,61). It is the only such `_checked_at` compare in `app/`.

#### Unresolved operational follow-ups
**Substantive**: none. No operator action is pending, and there is no live behavior to verify (test-only change; the product-spec's "smoke-tested on dev" does not apply).
**Low-weight (pointers that will dangle)**:
- `docs/roadmap/features/373-fix-analysis-virtual-time/feature.md:5,18` cites the report path, which is about to be pruned.
- `feature.md:27,29` links `product-spec.md` and `implementation-spec.md`, which are about to be deleted.
- `feature.md:53` "Next Action" is stale (`/sdd-review … impl-spec`).
- `acceptance.feature:2` names the report basename. This is prose only; git history keeps it.
- The report sidecar `.status` still reads `triaged`, not resolved (it is pruned together with the report).
- No other retained file points into the doomed files or the report. Checked by grep: CHANGELOG.md:49 and 369 implementation-spec/context cite the slug or PR only.

#### Ledger candidates
### insights.md
- [NEW] reuse
  - Pattern: When a timing bug's real-world RED is probabilistic, build the class under test on a stub that has only the attributes it reads (here `SimpleNamespace(time=lambda: 1234.5678, _scheduled=[])`) and assert the invariant over every window. That gives a RED on every run. Measure candidate fixes through a temporary pytest plugin outside the repo, so no tracked file changes before the RED is captured.
  - Evidence: `services/xstockstrat-analysis/tests/test_data_stage_ensure.py:302-309`; implementation-spec.md@a47de0e9:35-51 (git show a47de0e9).
  - Rule it implies: A flake fix needs a deterministic RED; keep the N-run loop as secondary evidence only.
### fails.md
- [NEW] assumption
  - Mistake: The 367 virtual-clock fixture took its start time from the real, fractional `loop.time()`. It assumed that whole-second advances stay exact, but float addition drifts for some bases (a 60 s window came out as 59.99999999999977). That broke a strict `<` throttle compare, so 368 shipped a test that passed 8/8 alone and failed up to 14/15 whole-file runs. The flake blocked 369. The reuse insight's "mutation-check" rule could not catch it.
  - Evidence: `services/xstockstrat-analysis/tests/conftest.py:927-929`; insights.md:4888-4890; 369 implementation-spec.md:2944-2945; context.md 2026-11-30 sessions.
  - Rule it implies: A virtual or test clock starts on an exactly representable (integer) base. Run timer-driven test files N times as a whole file, not one test alone, before calling them deterministic.
- [NEW] assumption
  - Mistake: The triage-written regression scenario used an example value (`12345.678901`) that does not reproduce the drift, so it could never have gone RED. Only measurement at spec time found this. The report also understated scope (one test, 4/15) where measurement found three tests and 9/15.
  - Evidence: implementation-spec.md@a47de0e9:38-47,63-69; context.md 2026-11-30 sdd-spec / operator gate.
  - Rule it implies: A regression scenario's concrete example must be shown to fail on the pre-fix tree before it is locked in. A value-dependent defect needs a measured example, not an illustrative one.
- (Not DUP: fails.md:2499-2510 is about dismissing a flake that was a product bug. This one is a confirmed harness flake; related, not duplicate.)

#### Reports
- `docs/reports/2026-11-30-analysis-virtual-time-float-start-flake-defect.md` (+ `.status`; sidecar `triaged`, ref `feature:373-fix-analysis-virtual-time`). Its one generalizable lesson (float-base virtual clock → value-dependent flake, and the understated scope) is recorded once, in the two fails.md candidates above. Observed behavior, repro, evidence and root cause are excluded: they are recoverable from the fix commit `a2d478d4`, the code comment and this synthesis. Safe to prune.

#### Runtime-invariant discoveries (route OUT → /context-constitution)
- none binding. Optional, weak: an `ANALYSIS-*` note that "the `virtual_time` base must stay whole-second because `data_stage_ensure` compares a float monotonic difference with strict `<`". It is already carried by `conftest.py:927-928`, so I don't recommend it.

#### Excluded
- FR-1/FR-2, the problem statement and reproduction steps → acceptance.feature, the durable suite, CHANGELOG.md:49.
- The step's file edits, import placement, ruff ordering and verification commands → the code and git history (`a2d478d4`).
- ceil-vs-round rationale → code comment at `conftest.py:927-928`.
- Test counts (2416/2417 passed, coverage 92.85%, 90/91 consumer tests) → transient CI numbers.
- Status timeline and promotion SHA → feature.md.

#### Scenario promotion plan
- Source `@AC` tag lines: 2 (acceptance.feature:5 `@AC-1`, :11 `@AC-2`).
- `@AC-1` → **DUP** `services/xstockstrat-analysis/acceptance/fix-analysis-virtual-time.feature:8` (`@feature-373`); the body (:9-12) is identical to source :6-9.
- `@AC-2` → **DUP** `services/xstockstrat-analysis/acceptance/fix-analysis-virtual-time.feature:14` (`@feature-373`); the body (:15-18) is identical to source :12-15.
- NEW: 0. STALE: 0 (both scenarios still hold against the shipped tests at `test_data_stage_ensure.py:286,302`).

#### Self-verify
I re-read product-spec.md, implementation-spec.md and the report against the synthesis. Added on this pass:
- (a) The "every window, because `checked_at` is taken mid-sequence" scar (impl-spec :66-68).
- (b) The full list of drifting and non-drifting example values (impl-spec :45-47).
- (c) The stub-loop sufficiency fact (impl-spec :98-99).
- (d) That `/sdd-spec` passed the draft guard before the operator's sign-off existed (context.md sdd-spec session).

Borderline, not forced in: the product-side prod impact ("one ensure tick") is also echoed in the report, which is also doomed. It is captured above. Nothing irrecoverable remains uncaptured. Verdict: complete.

Relevant paths: /home/user/xstockstrat/docs/roadmap/features/373-fix-analysis-virtual-time/, /home/user/xstockstrat/docs/reports/2026-11-30-analysis-virtual-time-float-start-flake-defect.md, /home/user/xstockstrat/services/xstockstrat-analysis/tests/conftest.py, /home/user/xstockstrat/services/xstockstrat-analysis/acceptance/fix-analysis-virtual-time.feature, /home/user/xstockstrat/docs/roadmap/ledger/insights.md, /home/user/xstockstrat/docs/roadmap/ledger/fails.md
#### Verify round 1 folds
- Why the later (ceil) start is safe for the other `virtual_time` consumers: no consumer compares `vt.now` with a real-clock value, so the shift changed none of the 90 baseline tests across the four consumer files (implementation-spec.md@a47de0e9:113-116).
