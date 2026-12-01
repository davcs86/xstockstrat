# Context Log: fix-live-loop-evaluates

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-30 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md` (Issues disabled): the live loop evaluates every strategy as an empty definition
- Severity: SEV-2
- Routed to SDD path (Track C): SEV-2 in dev/staging (production is not running)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenario), context.md
- Affected services (from report): xstockstrat-analysis
- Root cause (proven, not a hypothesis): `live_loop.py:375` raw-fetches `analysis.strategies`; asyncpg returns JSONB `definition_json` as `str` (local_pg probe); `_row_to_strategy_definition` (`servicer.py:7972-7974`) `ParseDict`s the string with `ignore_unknown_fields=True` and returns an empty definition. Reproduction on `real_live_loop`: dict row → 1 GetBars, 1 ComputeIndicator, state True; string row → 1 GetBars, 0 ComputeIndicator, state False.
- 369's evaluation job and every other strategies reader decode through `StrategiesRepository._to_dict`; unaffected.
- Why tests missed it: every live-loop test (incl. 369's `test_the_symbol_job_agrees_with_the_live_loop_on_final_bars`) feeds `definition_json` as a dict.
- Operator decision 2026-11-30: "Full fix pipeline now" (fix the live loop before 381, to restore staging alerts and a real transition baseline).
- Slug deviation: derived from the title's first three content words ("the" dropped).
- Recommended design depth: quick → `/sdd-design fix-live-loop-evaluates quick` (rationale: SEV-2; single service; no proto/migration/config; cause proven)
- Development branch: feature/fix-live-loop-evaluates

## Session 2026-11-30 — sdd-review product-spec

- Run by a worker fork that cannot spawn the `spec-reviewer` / `feature-overlap` subagents: the criteria and the overlap scan were applied inline, so this review is not independent.
- Round 1 failed criteria 1 (no persona), 2 (no numbered FRs), 8 (scenarios without `@FR` tags, FR coverage) and 11 (no `## Consumer Surface(s)`). Fixed in place: persona, FR-1..FR-3, consumer surface `None` with justification, `@AC-1..@AC-3` each tagged `@FR-n` with concrete values. Re-check: all core criteria pass; trading-domain checks skipped (non-trading).
- Product spec approved. Status: draft → spec-ready.
- Warnings: none.
- Overlap findings: no config key, migration or proto collision. WARN: 381 `pipeline-cutover` (draft) retires `app/engine/live_loop.py`; 382 must merge before 381 (record the merge-order row at design/spec). 330 touches `servicer.py` at `:4827` only.
- Recommended design depth: quick (SEV-2 bug, one service, no proto/migration/config, root cause proven).

## Session 2026-11-30 — sdd-design (quick) — stopped at the approval gate

- Phase 0 Recon: wrote recon.md inline (no `codebase-discovery`/`scenario-recon` subagents available to a worker fork). Measured parser behaviour: JSONB text left as `str` and a JSONB string value both parse to an empty definition with no error; array → ParseError; number/boolean → TypeError. Only the live loop reads `analysis.strategies` without `_to_dict`.
- Post-Recon escalation check (design-depth rubric): no proto/migration/config, single service → keep quick.
- Phase 1: one round, proposer and adversary run inline (not independent). Draft approach: D-1 live loop reads via `StrategiesRepository.list_live_enabled()`; D-2 `_row_to_strategy_definition` raises `ParseError` on a non-mapping `definition_json`; D-3 per-row skip with WARN; D-4 driver-shaped regression tests; D-5 no throttle change, post-deploy load measurement; D-6 merge before 381. Rejected R-1 pool JSONB codec, R-2 decode in the parser, R-3 wrap raw rows, R-4 repo-wide raw-SELECT guard.
- Objection O-2 (alert burst on deploy) refuted from code: replay seeds `in_position` from `bars[:-1]` (`live_loop.py:764-777`).
- C-15 amendment: @AC-3's Given changed from "text is not json" (impossible in a JSONB column) to a JSONB string value, matching D-2.
- design.md written as a DRAFT; status stays `spec-ready`. Awaiting: an independent design-adversary pass (orchestrator) and operator approval.

## Session 2026-11-30 — sdd-design round 2 (operator: "Another round") — stopped at the approval gate

- OPERATOR DECISION 2026-11-30 (AskUserQuestion, relayed by the orchestrator): "Another round" at the design gate. An independent design-adversary returned NEEDS WORK (approve-with-changes), no Floor breach, root cause independently confirmed (the live loop is the only raw reader). Its findings are this round's objections O-6..O-14; REOPEN O-1 and O-3 accepted (P-1, P-2).
- Measurement (read-only staging MCP tools + Grafana, 2026-11-30 ~18:30 UTC):
  - Users: `list_users` → 1 user on homelab (`a169f6e3…`), 1 on digitalocean (`80880990…`).
  - Stored definitions are objects: `list_strategies(include_inactive=true)` — homelab 3 strategies, digitalocean 23; every definition has ≥ 1 component (a non-object JSONB value decodes then parses to 0 components, so this method detects one). Limit: the tool returns the caller's rows only; each host has one user.
  - Live strategies (both hosts): `squeeze_breakout_trend`, `dip_buyer_vol_stop` (no allowlist, no deny list, `signal_eligible` false), `fundamentals_macd_blend` (`signal_eligible` true; the blend branch uses the fundamentals universe). No `sector_param_overrides`.
  - Universe: homelab watchlist 379 symbols, 0 positions → 2×379 + 366 blend = 1,124 pairs; digitalocean watchlist 378 ∪ held 36 = 401 → 2×401 + 369 = 1,171 pairs. Config: `engine.max_strategies_per_cycle` 500 / 200, `engine.eval_interval_seconds` 60 / 60, `backtest.fundamentals.enabled` true / true.
  - 369 shadow volume: `analysis_evaluation_outbox_total{state="pending"}` +6 / +7 and `analysis_evaluation_strategies_total{outcome="ok"}` +1,051 / +2,019 over 12 h → about 5–10 closed-bar transitions per session per host.
- Revised design: D-7 load model (rotation ≈ 16 min homelab, ≈ 113 min digitalocean), D-8 reject non-mapping incl. JSONB `null`, D-9 levers + numeric acceptance/rollback, D-10 validate once per row per cycle, D-11 60 s compute-half deadline (apply half never cancelled), D-12 tests incl. `real_pg`, D-13 `unreadable`/`timeout` outcomes, D-14 volume estimate. Rejected R-5 per-RPC timeouts in the shared evaluator, R-6 deadline over the whole pair, R-7 a deadline config key.
- recon.md corrected: `entry_backfill` writes `last_entry_at` from real orders (`entry_backfill.py:98-100`); recon gains § Round-2 measurements and § Remaining D-2 reach (servicer `:3631`, `:4540`→`:4617`, `:5781`, `:6437`; 369 `defect`; entry_backfill and 368 skip).
- C-15 amendment: FR-4 (bounded per-pair compute) + @AC-5; @AC-1 asserts one entry alert and one `analysis.strategy.triggered` ledger event; @AC-3 becomes an outline (JSON string, JSON null) and asserts the `unreadable` outcome; @AC-4 covers `signal_eligible` widening.
- Open for the operator: O-11 — accept intraday-bar exits (durable `last_exit_at`, 31-day re-entry block) with a release note (default), or restrict the live loop to closed bars in 382.
- design.md is a DRAFT; status stays `spec-ready`.

## Session 2026-11-30 — sdd-design round 3 (operator decisions) — stopped at the approval gate

- Container restarted before this round; worktree re-checked (clean, head 2e7a2598 = origin), deps present.
- OPERATOR DECISIONS 2026-11-30 (AskUserQuestion, relayed by the orchestrator) after a SECOND independent design-adversary pass (NEEDS WORK / approve-with-changes, no Floor breach; load arithmetic re-derived and holds; O-8, O-9, O-10, O-13, O-14 resolved; O-6/O-7/O-11/O-12 partial):
  1. Open bar: **CLOSED BARS ONLY** inside 382 (drop the forming session's bar before `evaluate`, using the same closed-session source as 368/369).
  2. "Fixes + another adversary pass": items (1)–(9) folded in as round-3 objections O-15..O-23 with answers D-15..D-22; REOPEN R-5 narrowly accepted (P-3).
- C-16 grep for intraday pins (2026-11-30): `grep -rniE "intraday|partial bar|unclosed|forming"` over `services/xstockstrat-analysis/acceptance/*.feature` and `docs/sdd/business-rules/platform.feature` → one hit, `platform.feature:1279` ("An unclosed quote fails the render…", unrelated). Live-loop suites mentioning bars: `fundamentals-formula-inputs.feature:29` "When the live loop evaluates the latest bar" — PRESERVED (latest closed bar). No durable `@AC` pins feature 048's intraday firing, so no CHANGE row is needed; @AC-6 added.
- Measured sandbox settings (read-only `get_config(namespace="indicators")`, 2026-11-30):
  - homelab: `sandbox.timeout_ms` 10000, `sandbox.startup_grace_ms` 5000, `sandbox.max_concurrent` 24.
  - digitalocean: `sandbox.timeout_ms` 15000 (matches 295 @AC-18, `fix-config-keys-drift.feature:17`), `sandbox.startup_grace_ms` 5000, `sandbox.max_concurrent` 4.
  - Derived: worst single formula = timeout + grace + 500 ms margin = 15.5 s homelab / 20.5 s digitalocean → `_LIVE_CALL_TIMEOUT_S = 30` (9.5 s queue headroom on digitalocean, 14.5 s on homelab); outer `_PAIR_COMPUTE_DEADLINE_S = 120`.
- D-11's evidence cell corrected in place (operator-directed): `wait_for` sends no gRPC deadline, so indicators never clamps and a cancelled call's slot is held until its thread ends.
- C-15 amendment: FR-5 + @AC-6 (closed bars only).
- design.md remains a DRAFT; status stays `spec-ready`. Next: a third independent adversary pass (orchestrator).

## Session 2026-11-30 — sdd-design round 4 — APPROVED

- Third independent design-adversary pass (orchestrator): verdict approve-with-changes, no Floor breach.
- Operator decision: "APPROVE WITH FIXES + A". No further adversary round.
- Folded in as D-23..D-31 (debate.md): D-23 cutoff = 369's real cutoff (`data_stage_runs.done_at`, data-stage-disabled fallback `closed_at + delay`, else `day_start(S)`), supersedes D-15 whose "same cutoff 369 evaluates at" evidence was wrong; D-24 timeout classification via `_is_transient_formula_error`; D-25 calendar reuses the last good answer + `drain_failures{source="calendar"}`; D-26 injectable `cutoff=` seam + `admit_all_cutoff()` for fixtures; D-27 Alternative A (once per closed session, in-memory memo keyed by cutoff + `_definition_fingerprint`), supersedes D-19's load model; D-28 cursor = last ATTEMPTED pair, 10 s marketdata timeouts, per-strategy breaker waived; D-29 zero-bars-after-trim = `no_bars`, 215 apply when `decisions` empty, restart re-alert suppression; D-30 `_COOLDOWN_WRITE_BUDGET_S` is new, duplicate-alert retry on the next rotation; D-31 GetFormula `DEADLINE_EXCEEDED` re-raises under the live deadline, `for_owner` carries `call_timeout_s`, items 381 must retire.
- Register hygiene: O-5 closed (D-15/D-23); D-14's stale "intraday-bar transitions" text corrected; P-3 accepted (narrow R-5).
- C-15 amendment: FR-5 and @AC-6 now state the run-done admission (Scenario Outline with a "run not done" row; bars stamped at 00:00 New York, marketdata's daily-bar convention); FR-5 adds once-per-session evaluation.
- Pending check (not blocking): homelab staging MCP returned 502 at approval; homelab post-deploy measurements stay in Open Risks.
- Status: spec-ready → design-approved. Next: `/sdd-spec fix-live-loop-evaluates`.


## Session 2026-11-30T21:00Z — sdd-spec

- Tree: feature/fix-live-loop-evaluates@48d5270 ≡ origin/feature/fix-live-loop-evaluates (merged origin/main-dev@7233c52; merge commit pushed, no analysis files changed by the merge, so recon line numbers hold).
- Generated implementation-spec.md with 13 steps (12 analysis service/test steps in 6 pairs, 1 docs step). Status → implementation-ready. Atomic units: Steps 9+10 (compute/apply split + deadlines; fixed-signature `_get_bars(req)` side effects at `test_live_loop_telemetry.py:115,176`) and Steps 11+12 (required `cutoff` constructor keyword; 4 construction sites + 14 `fake_eval` fakes).
- Scenario coverage: @AC-1..@AC-4 → Step 8; @AC-5 → Step 10; @AC-6 → Step 12.
- Key codebase findings (measured on a scratch copy of the tree, nothing committed):
  - The D-8 guard alone leaves the whole analysis suite green (2,372 non-real_pg + 366 real_pg passed): no test pins the old empty-parse behaviour (fails.md 2026-11-26 search done).
  - `timeout=` on the live loop's GetBars/GetFundamentals/EmitAlert/AppendEvent turns exactly 2 tests red (`test_live_loop_telemetry.py::test_ac15_ok_and_no_bars_pairs_counted`, `::test_ac51_triggers_and_cycle_duration`).
  - D-1 + a zero-component WARN placed before the owner drains turns `test_held_position_drains.py::test_ac7_failed_owner_skipped_once_per_cycle` red → the WARN goes after the drain `try` (S-7).
  - `import app.engine.data_stage_ensure` loads `app.engine.live_loop` (via `app/jobs/__init__.py` → `evaluation_parity.py:12`) → `ClosedBarCutoff` imports `ASK_TIMEOUT_S`/`_ts` lazily; `DataStageRuns` and `JobGraphSettings` are injected from `main.py`.
  - marketdata `day_start` = 00:00:00 NY = the daily bar stamp, so the cutoff is an exclusive bound (`day_end + 1 s` admitted, else `day_start`) — S-1.
  - `_eval_pair` must stay the per-pair seam (14 fakes, ~60 direct calls); the memo lives inside it, because `test_restart_resets_cursor_to_oldest` would fail with a `_run_cycle` memo (S-2).
  - `GetHistoricalFundamentals` already carries a 10 s per-page timeout via the shared helper (`servicer.py:326`); not edited (S-6).
- Open for impl-spec review (S-9): D-29's restart suppression compares against a boot-time `_hydrated_entry_at` snapshot (not `_last_entry_at`, which is set before EmitAlert and would suppress an alert_failed retry). Residual: a crash between the entry-cooldown upsert and EmitAlert loses that alert after restart.

## Decisions (sdd-spec, 2026-11-30)

- S-1..S-11 spec-level resolutions recorded in implementation-spec.md § Execution Summary; none changes a settled D-n.

## Open Threads (sdd-spec, 2026-11-30)

- S-9 residual (above) — reviewer to accept or reopen D-29.
- Proposed only (not in scope): consolidate the four duplicated `_identity` ComputeIndicator echo helpers in analysis tests into conftest.

## Session 2026-11-30 — sdd-review impl-spec (advisory)

- Run inline by the worker fork. Subagent nesting is capped at depth 1, so `spec-reviewer` and `feature-overlap` could not be spawned, and this review is not independent.
- Tree: `feature/fix-live-loop-evaluates`@2d551059, clean and equal to origin.
- B2/B3/B3b:
  - Every step has evidence, exact paths, a runnable verification, ruff, and `--cov-fail-under=40` (matches `ci.yml:476-477`).
  - Every service step has a paired test step. `Lands with` pairs are 9+10 and 11+12.
  - The one new outbound RPC, `GetLastClosedSession`, carries `SYSTEM_READ_META` and `x-trace-id` (C-03/PLAT-4).
  - There are no migration, proto or config steps. Trading-domain checks are N/A.
- Result: 0 failures, 4 warnings. Advisory; did not block.
- Carried into execution:
  - [x] Steps 1–2: Step 1's verification runs the module that Step 2 creates. Resolved by order: `/sdd-execute` writes Step 2's test RED first (P-06).
  - [x] Steps 11–12: the memo also applies to existing multi-cycle `real_live_loop`/`_make_loop` tests that use `admit_all_cutoff`. Any test that expects a second evaluation goes red. Fix each one explicitly and log it in the Deviation Log (P-03, C-18).
  - [x] Step 9, S-9 residual: a crash between the entry-cooldown upsert and `EmitAlert` loses that alert after restart. Accepted under the operator-approved D-29. Reason: the crash window is milliseconds, and moving the write after the alert would bring the duplicates back. Stated in the PR release note.
  - [x] Step 12 touches 6 files (more than 5). Advisory only: the edits are mechanical seam updates (`cutoff=`, `**_kw`) and stay in one commit to keep every commit green.
- Overlap:
  - No migration, proto or config collision.
  - 330 (`in-progress`) only references conftest's `snapshot_watcher`; no region collision.
  - 381 retires `live_loop.py`. The 382 → 381 merge-order row lands in Step 13.

## Session 2026-11-30 — sdd-execute (sequential)

- Mode entry and the per-feature up-front confirm: the operator's "APPROVE WITH FIXES + A" message ("this approval is the mode-entry and up-front confirmation; checkpoints are blockers and feature end only"). Re-spec gate: `origin/main-dev`@7233c52 is already an ancestor, and no evidence drifted.
- Tooling: uv 0.11.32, `uv sync --extra dev`, and the `real_pg` harness (`/usr/lib/postgresql/16`, the `local_pg` fixture only; no other DB).

### Step 1–2 — parser guard [done]
- RED: `test_row_to_definition_rejects_non_object` 6 failed (str/None returned an empty definition; number/boolean raised TypeError). GREEN: 8 passed. Full suite at this point: 2746 passed, coverage gate 40 met (exit 0).
- Files: `app/handlers/servicer.py`, `tests/test_live_loop_evaluates.py`.
### Step 3–4 — evaluator opt-in deadline [done]
- RED: 4 failed (`call_timeout_s` unknown keyword). GREEN: 13 passed.
- Files: `app/services/evaluator.py`, `tests/test_live_loop_evaluates.py`.
### Step 5–6 — budgeted cooldown upserts [done]
- RED: 3 failed (`budget_s` unknown keyword). GREEN: 6 passed, including `real_pg` `test_budgeted_upserts_persist`.
- Files: `app/repositories/strategy_cooldowns.py`, `tests/test_strategy_cooldowns_repo.py`. Deviation DV-2.
### Step 7–8 — decoded rows and row checks [done]
- RED: 8 failed (@AC-1..@AC-4, the D-21 units, `real_pg`). GREEN: 21 passed. The live-loop neighbour files and 369 end-to-end: 189 passed.
- Files: `app/engine/live_loop.py`, `app/telemetry.py`, `tests/test_live_loop_evaluates.py`, `tests/test_telemetry_allowlist.py`.
- Deviations: DV-1 (Steps 1–8 land in one commit).
### Step 9–10 — bounded compute half, apply half, deadlines, restart suppression [done]
- RED: 8 failed (no `_PAIR_COMPUTE_DEADLINE_S`, no timeouts/budget kwargs, 215 alert before `evaluate`, no restart suppression, no boot wiring). GREEN: 36 passed in the module; live-loop neighbours 261 passed.
- Blocker raised and answered: the full suite failed only `test_unreadable_formula.py::test_live_loop_permission_denied_pair_is_isolated_and_cycle_continues` (feature 289 @AC-11, durable). Operator decision "Narrow" → D-32 (refusals stay `error`); DV-3.
- Files: `app/engine/live_loop.py`, `app/main.py`, `tests/test_live_loop_evaluates.py`, `tests/test_live_loop_telemetry.py` (the two `_get_bars(req, **_kw)` signatures).
- Deviations: DV-3, DV-4.
### Step 11–12 — closed-bar cutoff and once-per-session memo [done]
- RED: `ImportError: ClosedBarCutoff` plus 87 failures on the unknown `cutoff` keyword across the live-loop modules. GREEN: 52 passed in the module; neighbour files 331 passed; full suite 2793 passed, coverage 93.68%.
- Files: `app/engine/live_loop.py`, `app/main.py`, `tests/conftest.py` (`admit_all_cutoff`, `real_live_loop(cutoff=)`), `tests/test_live_loop.py` (`_make_loop` + 12 `fake_eval(**_kw)`), `tests/test_held_position_drains.py`, `tests/test_fundamentals_formula_servicer.py`, `tests/test_fundamentals_pit_pager.py`, `tests/test_live_loop_evaluates.py`.
- Review warning (memo vs multi-cycle tests) resolved: only the new zero-component unit needed it (DV-6). DV-5.
### Step 13 — docs [done]
- TDD: N/A. Analysis `CLAUDE.md` Role + Observability; merge-order row 381 waits for 382.
- `node scripts/check-config-wiring.mjs --final`: exit 0 (two pre-existing `REPORTED … readers-disagree` lines for `marketdata/fundamentals.provider` and `platform/trading_state`; 382 declares no key).

## Session 2026-11-30 — sdd-execute (sequential), feature end
**Steps this session**: 1–13
**Progress**: 13 done / 13 total
**Stopped at**: all complete → integration PR
- C-16 promotion: @AC-1..@AC-6 → `services/xstockstrat-analysis/acceptance/fix-live-loop-evaluates.feature` with `@feature-382` (no dedup hits).
- Defect report `docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.status` → `resolved` / `ref: feature:382-fix-live-loop-evaluates`.
- Pending check (not blocking): homelab staging MCP was 502 during this session; the design.md Open Risks load checks run after deploy on both hosts.
- Integration PR: #1663 (`feature/fix-live-loop-evaluates` → `main-dev`, ready), after merging `origin/main-dev`@c468cc41 (workflow-only change).
- Accountability: out-of-scope changes — `tests/test_held_position_drains.py`, `tests/test_fundamentals_formula_servicer.py`, `tests/test_fundamentals_pit_pager.py` were in Step 12's Files (seam updates), none outside the spec; open questions — none; unaddressed review warnings — none.


## Session 2026-11-30 — CI fix on PR #1663 (orchestrator)

- CI red: 3 tests in `tests/test_live_loop_evaluates.py` failed in CI (`EmitAlert.await_count 0 == 1`) and reproduced locally after a container restart.
- Root cause (pre-existing on main-dev, `live_loop.py:821` there): the alert throttle compared `time.monotonic()` with a `0.0` default for a never-alerted pair. `monotonic()` counts from host boot, so within `engine.alert_throttle_seconds` (300 s) of a boot every first alert was throttled (state recorded, alert dropped). CI runners and freshly restarted hosts hit it; in production it would swallow first alerts for 5 min after any host restart.
- Fix: an absent `_last_alert_ts` entry means "never alerted" (no throttle). Regression test `test_first_alert_is_not_throttled_near_host_boot` pins `monotonic()` at 1.0: RED without the fix (1 failed), GREEN with it (53/53 in the file; full suite 2794 passed; ruff clean).
- Deviation: outside the 382 steps' file scope by one line in `live_loop.py` (same file 382 already changes); recorded here.

## Session 2026-12-01 (CI: feature status automation)

- Promotion PR #1674 merged to main
- Feature promoted and committed: 095a942406b4f1011fb4f490b34be692cb669c7b
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-01
