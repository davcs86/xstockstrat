# Context: eval-parity-comparator-alignment

**Feature**: `docs/roadmap/features/387-eval-parity-comparator-alignment/feature.md`
**Product Spec**: `docs/roadmap/features/387-eval-parity-comparator-alignment/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/387-eval-parity-comparator-alignment/implementation-spec.md`

---

## Session 2026-12-09T06:45Z — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from user story.
- Origin: Loki review of 385 parity reports 2026-12-01..12-08 (both staging stacks). Failed sessions
  caused by non-behaviour rows: DO readiness 12-01 (LRCX, ODFL macd.histogram), 12-03 (BAC px/RSI);
  homelab readiness 12-02 (CRI px), 12-03 (OTEX vts flip); homelab opportunity 12-03 (RHP conviction
  rel ≈1.7e-9); 369 DO readiness 12-04 (threshold ULP noise, exact `!=` at
  `app/jobs/evaluation_parity.py:119-124`).
- No `data stage finality drift|unavailable` WARN for BAC/CRI/OTEX/LRCX/ODFL in 10 days: the different-bar
  rows are not vendor revisions.
- **USER RULINGS (2026-12-09, verbatim choices):** split "Two features (Recommended)" (386 = DO timeout,
  this = comparator); tolerance "Include as an open FR (Recommended)" → FR-5 + OQ-1; branches
  "feature/<slug> per feature (Recommended)"; depth "All the sdd pipeline until fixing them".
- FR-4 (threshold tolerance) found during story research, inside the same comparator scope the user
  approved; not a separate ask.

## Session 2026-12-09T07:20Z — sdd-review product-spec

- Product spec approved. Status: draft → spec-ready. Product spec approved (round 3; round-2 blocker FR-8 coverage fixed, verified mechanically).
- Warnings:
  - FR-1 vs ledger fails.md:4651 same-instant rule and 385 D-24 stored-only — resolve or record override at design
  - FR-6 opportunity-side bucket coverage relies on conditional AC-3
  - PARITY_TOLERANCE stays a code constant, never config
- Overlap findings: WARN: 381 binding contract (§2.2/§2.3) must be amended + mirrored (FR-8); precedence vs 385 not_comparable.finality set finality-first; files shared with 386/385 (rebase-only)
- Recommended design depth: full design recommended (amends 381's binding gate contract; ledger same-instant trap)

## Session 2026-12-09T09:30Z — sdd-design (Phase 0 Recon)

- Tree: feature/eval-parity-comparator-alignment@152b6819 ≡ origin. Wrote recon.md (full mode).
- OQ-1 evidence: CRI homelab 12-02 legacy px 36.35 = today's stored final close; projection px 36.6 is no stored close
  → the projection evaluated a provisional session bar that marketdata later revised in place (same bar time). Input
  revision, not a window off-by-one. RHP conviction 1.7e-9 shows no input drift → FR-2 likely dropped (design decides).
- 369 @AC-57/@AC-66 already bucket different-bar legacy rows as `window` in the 369 comparator; `bar` must not relabel them.
- Spec correction noted: report tables are `analysis.evaluation_legacy_parity` / `analysis.evaluation_parity`, not
  `evaluation_parity_reports`.

## Session 2026-12-09 — sdd-design round-2 gate (user rulings)

- **P-03 override of fails.md:4651, signed off by the user.** The legacy parity recompute stays at a later instant than the stored projection row. A same-instant recompute was rejected: it doubles DO indicator load and would validate a recompute rather than the stored row. The drift guard is a per-series input fingerprint (D-7) stored with the projection row (D-6).
  - Evidence shown to the user: marketdata `StartBarIngestPoller` upserts every warm symbol's `1d` bar every 5 min, around the clock, using `DO UPDATE SET close` (`marketdata_repo.go:88-93`, `marketdata_service.go:1341-1373`).
- **Correction to the session-1 note "not vendor revisions":** the stored session bar *is* rewritten after the data-stage capture. The likely writer for CRI 12-02 is the warm poller, not the finality refetch (no finality-drift WARN was logged).
- **Compare-first ordering (user ruling).** The user approved REOPEN P-1 of D-5, and D-10 supersedes it. Readiness is compared first; the identity is consulted only on a mismatch. FR-1 wording will be amended in place.

## Session 2026-12-09 — sdd-design round-3 gate

- Round 3 verdict: APPROVE WITH NOTES, no Floor breach. The notes are folded into D-11..D-14: the AC-11 literal digest `02cbea23…d5f0`, AC-12 reworded so it is testable, `identity_diff` total with a one-sided series counting as a difference, and the monotone cap property.
- The user **accepted petition P-2**: D-7 now says "whether the last bar differs", not "only the last bar".
- **User ruling on coverage (385 @AC-13 / 381 § 2.4):** a strategy or fn kind listed in the report as bar-only counts as explained automatically; T4 escalates it after 3 or more sessions.
- The user chose **Run round 4** (final verification) before approving.

## Session 2026-12-09 — sdd-design (round-5 gate + completion)

- Round 5 (cap): the user accepted REOPEN P-3 (→ D-18, AC-9 asserts the always-emitted report-only keys) and approved the design. The D-17 final-text corrections (adversary r5 #1-#8) are applied.
- Phase 0 Recon: recon.md (service: analysis). Key reuse: `_read_bars`/`load_primary_bars`, `_close`, the existing `Redraw` except path, `seed_result`/real_pg fixtures.
- Phase 1 Grilling: 5 rounds (full).
  - Chosen: A2. The projection stores a per-series `input_identity` (SHA-256 over `{epoch}|{close.hex()}` for the full 400 days, plus last_epoch/last_close) in the readiness jsonb; the legacy port returns the same. The comparator compares first; a mismatch with a differing identity becomes `not_comparable.bar` and is redrawn. `threshold` goes through `_close`, and `PARITY_TOLERANCE` is relative 1e-8. FR-2 is dropped and AC-3 retired.
  - Rejected R-1..R-6 (symbol_bar proxy, splice, parity_rules key, A1 migration columns, MCP sampling, narrowed window); D-5 is superseded by D-10.
- Constitution rules touched: P-03 (override of fails.md:4651 with user sign-off), C-01/F-04, C-11, C-13, C-15, C-16, C-18, F-07. Floor breaches: none.
- Spec text amended in place: FR-1 (D-9 clause replaced), FR-2 dropped, FR-3 root cause, FR-5 retitled, FR-6, affected services, consumer surface, DB note, known-trap override, OQ resolutions. acceptance.feature: AC-1/2/7/9/10 amended, AC-3 retired, AC-11..16 added.
- 381 amendment: design.md appendix, mirrored onto `feature/pipeline-cutover` (FR-8/AC-10).
- Open Threads (target step):
  - Post-deploy soak (the operator records the deploy timestamp here for T3): T1–T4, and the RHP cause (O-10).
  - Handler step: report size growth from identities in `details` (bounded by PARITY_DETAIL_LIMIT=100).
  - Comparator step: the pin test that `readiness_equal` ignores `input_identity`.
  - The docs/evaluation.md edits land at execute.
- Status: spec-ready → design-approved.

## Session 2026-12-09T08:35Z — sdd-spec

- Tree: feature/eval-parity-comparator-alignment@1b4f213d ≡ origin (origin/main-dev@0644aa04 already merged).
- Generated implementation-spec.md with 12 steps. Status → implementation-ready.
- Key codebase findings:
  - Recon/design anchors re-verified on this tree (`evaluation_parity.py:27,96-127`; `evaluation_legacy_readiness.py:150,196-294`; `legacy_readiness_port.py:77-150`; `evaluation_strategy.py:22,80-103,279,315-331`; `evaluation_symbol.py:103,132-136`; `conftest.py:576-593,600-681,713-759`; `docs/evaluation.md:155-161,208,237`; `telemetry.py:770-778`).
  - AC-11 golden digest recomputed: `02cbea23…d5f0`; `daily_bars(date(2026,12,3), 2, …)` stamps exactly epochs 1796187600/1796274000.
  - Design said "AC-4/9: existing tests" — no existing test pins AC-4 (both sides read S's own bar) or AC-9's key assertion; the spec adds both (Step 8 real writer + real port; Step 10 byte-identical prior row).
  - Steps 6+7 (port return shape + port-test whole-dict asserts) are the only `**Lands with**` unit. The writer test (Step 8) follows the port pair because its AC-4/AC-11 test calls the real port.
  - 381 mirror already on `origin/feature/pipeline-cutover` (rev 28); Step 12 is a read-only check for AC-10.
  - Readers of the readiness jsonb use named keys only (`servicer.py:7053-7072`, `projection_opportunities.py:235-236`, `strategy_eval_results.py:51-52`), so the added `input_identity` key is safe.

## Session 2026-12-09 — sdd-review impl-spec (advisory)

- Result: 0 failures, 4 warnings (advisory — did not block). Tree: feature/eval-parity-comparator-alignment @ 5f2f44bf.
- Unresolved ⚠ carried into execution:
  - Steps 3/4: Step 3 is "red-green required", but its paired test comes in Step 4. Show red by running Step 4's AC-5/AC-7 tests against the pre-Step-3 tree, and record the output (P-06). — [x] done: Step 4's tests were run on the pre-Step-3 tree (see Step 3 entry)
  - Step 10: the `identity_diff` unit tests sit in a real_pg module. Put them in a non-real_pg file or mark them explicitly. — [x] done: kept beside the pure `draw` tests per the Step 10 instruction; the marker is descriptive and CI runs real_pg (DEV-4)
  - Step 12: the AC-10 grep is weaker than the scenario. Add `not_comparable.bar`, `PARITY_TOLERANCE = relative 1e-8` and the bar-only coverage text. — [x] done: Step 12 also checked `not_comparable.bar`, `PARITY_TOLERANCE` = relative 1e-8 and the § 2.4 bar-only coverage rule (381 design.md:217); all ok
  - Soak T1–T4, O-10 and the deploy-timestamp record (needed for T3) are post-deploy operator items with no step; they are tracked here as Open Threads. — [ ] unaddressed
- Overlap findings: the scan flagged 6 files shared with 385 (eval-parity-opportunities, code-completed). Not a real collision: 385's files (`legacy_readiness_port.py`, `evaluation_legacy_readiness.py`, tests) are already on origin/main-dev, and this branch contains main-dev (verified with `git merge-base --is-ancestor`). No merge-order row is needed. 386 shares no file (it touches analysis `read_budget.py` only).

## Session 2026-12-09 — sdd-execute (sequential)

- Mode entry and per-feature confirmation: the user's standing instruction "Keep going, no checkpoints unless authentically need me. Includes, merging prs". Worktree `/home/user/xss-387`, branch at `b0bcc9b0` (origin/main-dev already an ancestor). Re-spec gate: the Step 1–3 evidence lines re-checked on this tree, no drift; no re-spec.

### Step 1 — service: shared `input_identity` helper and `IDENTITY_KEY` [done]
- `evaluation_inputs.py`: `import hashlib`, `IDENTITY_KEY = "input_identity"`, `_series_identity`, `input_identity(symbol, bars, benchmark_bars)` (P + non-empty `B:<src>`, received order).
- TDD red (Step 2's tests on the pre-Step-1 tree): collection `ImportError: cannot import name 'IDENTITY_KEY'`. Green: see Step 2.
- Verification: import check printed `input_identity` (DEV-1 harness); `ruff check`/`format --check` clean.
- Files modified: `services/xstockstrat-analysis/app/jobs/evaluation_inputs.py`
- Deviations: DEV-1

### Step 2 — test: golden identity digest and empty-benchmark skip [done]
- `test_ac11_the_input_identity_is_a_literal_per_series_digest` (literal `02cbea23…d5f0`, no `B:SPY` for an empty SPY) and `test_a_benchmark_series_is_its_own_entry`.
- AC-11 red: collection `ImportError: cannot import name 'IDENTITY_KEY'` (pre-Step-1) → green: `tests/test_evaluation_inputs.py` 26 passed. Full suite: 2904 passed, TOTAL 92.91% (≥40). ruff clean.
- Files modified: `services/xstockstrat-analysis/tests/test_evaluation_inputs.py`
- Deviations: none

### Step 3 — service: comparator tolerance (`threshold` through `_close`, relative 1e-8) [done]
- `evaluation_parity.py`: `PARITY_TOLERANCE = 1e-8`; `(state, fn)` compared exactly, then `threshold` and `lhs_value` through `_close`.
- AC-5/AC-7 red (Step 4's tests on the pre-Step-3 tree): `assert 1e-09 == 1e-08` (pin), `test_ac7_conviction_noise_within_the_tolerance_is_compared` `assert 1 == 0` (RHP rel 1.7e-9 was a mismatch), and `readiness_equal` on thresholds 216.67614999999998 vs 216.67615 returned `False`. Green: `tests/test_evaluation_parity.py` 34 passed; ruff clean.
- Files modified: `services/xstockstrat-analysis/app/jobs/evaluation_parity.py`
- Deviations: DEV-2 (docstring wording, lint)

### Step 4 — comparator tolerance tests (2026-12-09)
- Red (Step 4 tests against the pre-Step-3 comparator): 2 failed, 65 passed — `test_ac5_ac6_threshold_uses_the_relative_tolerance`, `test_ac7_conviction_noise_within_the_tolerance_is_compared`.
- Green: `tests/test_evaluation_parity.py tests/test_evaluation_legacy_opportunity.py` 67 passed. Full-suite gate deferred to the cumulative run after Step 10 (DEV-3).

### Step 5 — projection stores the input identity at the write edge (2026-12-09)
- Red (Step 8 tests with the Step 5 files stashed): 6 failed, 50 passed — the four `test_evaluation_strategy.py` identity asserts and both new `test_evaluation_symbol_job.py` tests.
- Green: Step 5 Verification (`test_evaluation_strategy.py test_evaluation_symbol_job.py test_projection_read_path.py`) passed; ruff check/format clean.

### Steps 6+7 — legacy port returns the identity of the bars it read (atomic, 2026-12-09)
- Red (Step 7 tests with the Step 6 port stashed): 2 failed, 7 passed — `test_ac53_an_empty_stored_benchmark_computes_without_it`, `test_ac11_the_port_returns_the_identity_of_its_bars`.
- Green: `tests/test_legacy_readiness_port.py` 9 passed; ruff clean. Full-suite gate in the cumulative run after Step 10 (DEV-3).

### Step 8 — writer and strategy identity tests (2026-12-09)
- Red: see Step 5 (6 failed, 50 passed with the Step 5 files stashed).
- Green: `tests/test_evaluation_strategy.py tests/test_evaluation_symbol_job.py` 56 passed; ruff clean. Full-suite gate in the cumulative run after Step 10 (DEV-3).

### Step 9 — readiness handler: compare first, `not_comparable.bar`, report-only keys (2026-12-09)
- Red (Step 10 tests with the Step 9 files stashed): collection ImportError (`identity_diff`); with a no-op `identity_diff` shim, 8 failed, 17 passed (AC-1, AC-14 ×2, AC-15, AC-12, AC-9, the 100-bar cap and the `identity_diff` series test).
- Green: Step 9 Verification (`test_evaluation_legacy_readiness.py test_evaluation_telemetry.py test_job_handler_contract.py`, with the opportunity/parity files) 142 passed; ruff check/format clean.

### Step 10 — `bar` bucket, report-only keys and AC-9 on the real handler (2026-12-09)
- Red: see Step 9 (8 failed, 17 passed against the pre-Step-9 handler with a no-op `identity_diff`).
- Green: `tests/test_evaluation_legacy_readiness.py` 25 passed; Step 10 Verification set 142 passed; ruff clean.
- Cumulative full suite (DEV-3): `uv run pytest --cov=app --cov-fail-under=40 -q` → 2923 passed, TOTAL 94.02%.

### Step 11 — operator docs for the `bar` bucket and the tolerance (2026-12-09)
- TDD N/A (docs). Verification grep: all four phrases present (lines 156/158/163/214/243); no `relative 1e-9` remains.

### Step 12 — 381 amendment mirror check (read-only, 2026-12-09)
- `origin/feature/pipeline-cutover` 381 design.md: every AC-10 phrase prints `ok:` — `not_comparable`, `not_comparable.bar`, `relative 1e-8`, `` PARITY_TOLERANCE` = relative 1e-8 ``, `counts under 385 counts under 387`, `unchecked_identity`, `per_strategy_bar`, `per_fn_bar`, `bar_only_strategies`; the bar-only coverage rule is at :217. No edit to 381's branch.

## Session 2026-12-09 — sdd-execute (sequential, Steps 1–12)
**Steps this session**: 1–12 · **Progress**: 12 done / 12 total · status `in-progress` → `code-completed`
- Merged `origin/main-dev` (386 squash 089b8741) into the branch before push: clean, no conflicts; 386's `read_budget.py`, bounded_txn tests and acceptance suite kept intact.
- Final full suite on the merged tree: `uv run pytest --cov=app --cov-fail-under=40 -q` → 2928 passed, TOTAL 94.03%; `ruff check .` and `ruff format --check .` clean.
- DRY check (inline, `git diff origin/main-dev...HEAD -- services/`): the AC-11 golden identity was repeated in three test files → hoisted to `tests/conftest.py` `BAC_20261203_IDENTITY` (C-13); the readiness test reuses `SMA` from the port test module. No app-side duplication.
- Config-wiring gate `node scripts/check-config-wiring.mjs --final` → exit 0; two baseline REPORTED lines (`fundsignal_loop.py` marketdata/fundamentals.provider, `trading.go` platform/trading_state), both unrelated to 387.
- Merge-order: no 387 row; none needed (see overlap finding above).
- Ledger: one insights.md execute entry (input digest stored with the projection).
- Open threads: the soak T1–T4, O-10 and the deploy-timestamp record stay operator items after deploy.
- C-16 promotion: 14 scenarios (AC-1, AC-2, AC-4..AC-9, AC-11..AC-16) → `services/xstockstrat-analysis/acceptance/eval-parity-comparator-alignment.feature`, each tagged `@feature-387`; the retired AC-3 comment is kept; AC-10 is not promoted (a one-time doc-mirror check, no runtime rule); none is cross-service, so `platform.feature` is unchanged. Dedup: no existing suite asserts the parity tolerance or buckets (recon: EXTEND only).
- ALL-DONE 2.6: no candidate defect reports — recon records no C-16 CHANGE against another feature's `@AC-*`.

## Session 2026-12-25 (CI: feature status automation)

- Promotion PR #1721 merged to main
- Feature promoted and committed: f0fa9bc601a770c74b1a0c087d41c0c384b79841
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-25
