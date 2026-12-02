# Context: fix-live-loop-evaluates  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (2), fails.md (3) — see the 2026-12-02 entries keyed `fix-live-loop-evaluates`.
**Scenario promotion (C-16)**: All 6 `@AC-*` are DUP in services/xstockstrat-analysis/acceptance/fix-live-loop-evaluates.feature (`@feature-382`); its report-basename line (:4) is repointed automatically. No writes.
**Pruned artifacts**: product-spec.md, recon.md, debate.md, design.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/382-fix-live-loop-evaluates/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: `2026-11-30-analysis-live-loop-empty-strategy-definition-defect` (`git show a47de0e9:docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md`).
**Open threads**: The post-deploy load checks (rotation ≤ 30/150 min, timeout-outcome rate, sandbox queue wait ≤ 1 s, readiness/opportunities p95 ≤ 2× baseline, with the eval-interval/max-strategies/revert ladder) were never recorded because homelab MCP returned 502. services/xstockstrat-analysis/docs/evaluation.md:124,127-128,202 still list intraday live-loop transitions as a parity cause, and merge-order.md:27 now points at 382's Archive Synthesis (Deferred follow-ons) for the items 381 must retire.

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

**What (in hindsight)**: The analysis live loop had been a silent no-op for at least 90 days. It read `analysis.strategies` with a raw `fetch`, asyncpg returned `definition_json` as a `str`, and `ParseDict(str, ignore_unknown_fields=True)` returned an empty definition with no error. The two-line root-cause fix effectively launched the loop for the first time. Over 4 design rounds, a SEV-2 "quick" bug grew into 13 steps: bounded per-pair compute, a bounded apply half, closed bars only at 369's cutoff, and once-per-closed-session evaluation. CI then exposed a monotonic-clock throttle bug in the never-exercised alert path. Launched 2026-12-01 (PR #1663 → promotion #1674) (context.md:7-19, :163, :174-179).

**Why (irrecoverable rationale)**:
- Operator rulings, all 2026-11-30:
  - "Full fix pipeline now": fix the live loop *before* 381, to restore staging alerts and give 381's parity check a real transition baseline (context.md:17).
  - "Another round" after the first independent adversary returned NEEDS WORK (context.md:42).
  - **"CLOSED BARS ONLY" inside 382**, plus fixes and another pass (context.md:59-60).
  - "APPROVE WITH FIXES + A", which adopted Alternative A (once per closed session) and doubled as the execute mode-entry (context.md:73, :127).
  - During execute, the blocker answer "Narrow" became D-32 (context.md:145).
- Why closed bars only: if the loop kept evaluating the forming bar, its exits would fire intraday for the first time and write a durable `last_exit_at`. That blocks re-entry for `cooldown_days` (31) even when the closed bar would not have exited. Evaluating the forming bar would also diverge from 369's closed-bar cutoff (debate.md@a47de0e9:82, :66).
- Why the cutoff is 369's *real* cutoff (data-stage run `done_at`; with the stage disabled, `closed_at + delay`; otherwise `day_start(S)`): D-15 assumed "same closed-session source = same cutoff as 369". That was wrong. Only matching admission makes both paths decide on the same bar for 381 parity (debate.md@a47de0e9:36, :44).
- Why once per closed session (D-27): the loop is a single task and `_run_cycle` is serial, so the overlap lock can never fire. A cycle costs Σ per-pair latency, and rotation cost is the same at any `max_strategies_per_cycle`. Neither lever (`eval_interval_seconds`, `max_strategies_per_cycle`) can fix a rotation breach, because both lengthen rotation (O-6, O-18; debate.md@a47de0e9:28, :40, :48, :89). The memo turns the cost into one rotation of compute per closed session.
- Why a real gRPC `timeout=` rather than only `asyncio.wait_for`: `wait_for` sends no deadline. Indicators' `context.time_remaining()` clamp never fires, and a cancelled call's sandbox slot stays held until its thread ends. The first design's 60 s figure also assumed a 5 s sandbox timeout, but digitalocean runs 15 s (O-17; debate.md@a47de0e9:32, :38).
- Derivation of `_LIVE_CALL_TIMEOUT_S = 30`: measured `sandbox.timeout_ms` 15000 (digitalocean) / 10000 (homelab), plus `startup_grace_ms` 5000 and a 500 ms margin, gives 20.5 s / 15.5 s. The rest is queue headroom for `max_concurrent` 4 on digitalocean. `_PAIR_COMPUTE_DEADLINE_S = 120` is only a backstop (context.md:62-65).
- Why the timeout is constructor-scoped and opt-in: every other evaluator caller (backtest, readiness, opportunities, 369) stays byte-identical, and about 20 fixed-signature test fakes are untouched (R-5 narrowed by P-3; implementation-spec.md@a47de0e9:78-81).
- Why the 215 add/discard and its alert moved to the apply half: a deadline cancel in the compute half could otherwise lose the fundamentals-unavailable alert (O-16 → D-16).
- Why a `GetFormula` `DEADLINE_EXCEEDED` re-raises under the live deadline: otherwise it is recorded as UNKNOWN, and the blend's fundamentals-only formula gets fed closes (D-31, debate.md@a47de0e9:52).
- Why there is no per-strategy breaker: the 5-consecutive-timeout break plus the memo already bound repeated cost (D-28).
- No alert burst on deploy (O-2 refuted): replay seeds `in_position` from `bars[:-1]` before the newest bar is read, so only a genuine newest-bar transition alerts (debate.md@a47de0e9:73).
- Fail-closed parser reach was accepted on a measured precondition (O-8). On 2026-11-30, every stored definition on both hosts was an object: 1 user each; 3 strategies on homelab, 23 on digitalocean, all with ≥ 1 component. After D-8, a non-object row means:
  - `ListStrategyDefinitions` fails `INTERNAL` for that owner;
  - the watchlist-readiness refresh aborts (logged; the read still serves);
  - the owner's opportunity compute fails and retries;
  - binding resolve fails;
  - 369 classifies it `defect` (`ParseError` is not a `ValueError`);
  - entry_backfill and 368 skip the row with a WARN.
  (recon.md@a47de0e9:153-158, :165-175)

**Rejected alternatives & why**:
- R-1, pool-wide asyncpg JSONB codec — lost because it changes the type every raw JSONB read in the service returns (opportunities, pipeline jobs, 368 snapshot): service-wide blast radius for a one-reader bug, and `_to_dict` would still be needed for mocks (debate.md@a47de0e9:59).
- R-2, decode text inside `_row_to_strategy_definition` — lost because it duplicates `_to_dict` and hides the boundary; a JSONB *string* value would still need the guard (:60).
- R-3, keep the raw fetch and wrap rows with `_to_dict` — lost because it keeps a second copy of the live-strategies query and predicate (:61).
- R-4, a repo-wide "no raw strategies SELECT" test — lost because 368's `data_stage.py` reads raw but decodes correctly, so the test would need an allow-list. YAGNI, since D-8 already fails loudly (:62).
- R-5, a per-RPC timeout for every evaluator caller — narrowed to the live loop's evaluator only (:63).
- R-6, one `wait_for` over compute and apply — lost because it could cancel between the state/cooldown writes and the alert (:64).
- R-7, a config key for the deadlines — lost because no operator need exists beyond the existing levers, and the values are derived from indicators' own bounds (F-07) (:65).
- R-8, evaluate the forming bar but suppress only exits — lost because the operator chose closed bars; it diverges from 369 (:66).
- Superseded drafts, kept for their reason:
  - D-2 let JSONB `null` read as `{}`. Rejected (D-8) because `_to_dict` decodes JSONB null to `None`, which would parse empty.
  - D-5 "the existing cap plus the overlap skip bound load" rested on a wrong load model (the lock never sees an overlap).
  - D-9/D-19 rollback ladder: the levers cannot fix rotation.
  - D-24 "any `grpc.RpcError` is a timeout" was narrowed by D-32.

**Scars & gotchas (build-time, from execute/post-launch sessions)**:
- **Monotonic throttle bug (pre-existing, found by CI on PR #1663)**:
  - The alert throttle compared `time.monotonic()` against a `0.0` default for a never-alerted pair. `monotonic()` counts from host boot, so for `alert_throttle_seconds` (300 s) after any boot, every first alert was throttled: state recorded, alert dropped.
  - It hit CI runners and freshly restarted hosts, and reproduced locally only after a container restart.
  - Fix: an absent entry means "never alerted".
  - It surfaced only because 382 made the alert path run at all (context.md:167-172).
- The D-8 guard alone left the full suite green (2,372 + 366 `real_pg`): no test anywhere pinned the empty-parse behaviour (context.md:87).
- `import app.engine.data_stage_ensure` loads `app.engine.live_loop` (via `app/jobs/__init__.py` → `evaluation_parity.py`), so `ClosedBarCutoff` must import lazily (context.md:90). A code comment also carries this.
- A zero-component WARN placed before the owner drains broke 356's `test_ac7_failed_owner_skipped_once_per_cycle`, which counts WARNs. It goes after the drain `try` (context.md:89).
- The memo cannot live in `_run_cycle`. 14 `fake_eval` fakes and about 60 direct calls use `_eval_pair` as the seam, and `test_restart_resets_cursor_to_oldest` simulates a restart only by resetting the cursor (context.md:92).
- conftest `FakeConn` models only read transactions (`execute` returns `None`), so `bounded_txn`'s COMMIT check raises `TxnNotCommitted`. The budgeted-upsert test monkeypatches `bounded_txn`, and a `real_pg` test proves the real path (implementation-spec.md@a47de0e9:1029-1032, DV-2).
- The memo flipped exactly one pre-existing multi-cycle expectation, the zero-component unit (DV-6, :1050-1053).
- The first D-24 classification broke 289 @AC-11 (`test_live_loop_permission_denied_pair_is_isolated_and_cycle_continues`, durable `private-by-default-templates.feature:22-25`). A refusal must stay `error` with its pinned log line. Otherwise one live strategy with an unreadable formula on ≥ 5 symbols would trip the early break every rotation (debate.md@a47de0e9:53).
- The worker fork could not spawn the `spec-reviewer`, `feature-overlap`, `codebase-discovery` or design-adversary subagents. Round 1 and both reviews ran inline and were not independent. Every substantive design defect (O-6..O-23) came from the three independent adversary passes (context.md:24, :33-35, :42, :58, :107).

**Permanent deviations (shipped contradicts design)**:
- Timeout classification:
  - Design said: D-24, a pair is `timeout` on `asyncio.TimeoutError` or `_is_transient_formula_error` (any `grpc.RpcError`).
  - Shipped: `live_loop._is_pair_timeout`, which covers `TimeoutError`, `DEADLINE_EXCEEDED`/`UNAVAILABLE` and a sandbox-timeout `FormulaExecutionError`. Refusals stay `error` and don't count toward the 5-break.
  - Because: C-16 PRESERVE of 289 @AC-11, operator "Narrow" (debate.md@a47de0e9:45, :53; context.md:145).
- Cutoff bound:
  - Design said: D-23, drop bars with `time > cutoff`, cutoff = `day_start(S)` when S is not admitted.
  - Shipped: an exclusive `keep_before` (`day_end(S)+1s` when admitted, else `day_start(S)`), keeping `bar.time < keep_before`.
  - Because: daily bars are stamped exactly at `day_start` (00:00 NY), so D-23's literal rule would *keep* bar S (implementation-spec.md@a47de0e9:54-60, S-1).
- Memo location:
  - Design said: D-27, `_run_cycle` skips a pair's compute.
  - Shipped: the memo lives inside `_eval_pair` (keywords `cutoff=None, fingerprint=None` mean no trim, no memo).
  - Because: test-seam blast radius (S-2, :61-67).
- Restart suppression:
  - Design said: D-29, suppress an entry alert when the persisted `last_entry_at` equals the bar time.
  - Shipped: it compares a boot-time `_hydrated_entry_at` snapshot.
  - Because: `_last_entry_at` is set before `EmitAlert`, so comparing it would suppress an `alert_failed` retry.
  - Accepted residual: a crash between the entry-cooldown upsert and `EmitAlert` loses that alert after restart. The window is milliseconds, and moving the write later would bring duplicates back (S-9, :96-101; context.md:94, :118).
- Where timeouts are classified:
  - Design said: timeout classification covers the pair.
  - Shipped: compute-half exceptions only. An apply-half `EmitAlert` `DEADLINE_EXCEEDED` stays `error` and propagates (S-3, :68-72).
- Memo skips and the summary line: a memo skip records no `pairs` outcome. The summary's first `%d` becomes the attempted count, and it gains `timeouts/unchanged/unreadable` (S-8, :90-95).
- Calendar-ask error handling: one broad `except Exception` around both the calendar ask and the run read, not two typed handlers (DV-5).
- Calls left unbounded: `GetCurrentSector` stays unbounded under the 120 s backstop, and `GetHistoricalFundamentals` was not edited (it already had 10 s) (S-6).
- The throttle fix (an absent entry means never alerted) was outside the spec's file scope, so it is not in design.md (context.md:172).

**Cross-feature signal (visible only post-launch)**:
- This recurs insights.md:3944-3947 (251): a bug that makes a path silently do nothing hides every downstream defect. Here that was the unbounded apply half, intraday durable exits, the uncapped load and the monotonic throttle bug. Round 1 still treated load as an "accepted risk" (D-5), and the throttle bug was found only by CI.
- Recurs insights.md:985-988 (persist-strategy-scores, 2026-08-06): mocks fed decoded dicts, so JSONB-string decode bugs pass silently. The rule existed three months before this defect and was not applied to live-loop tests (context.md:16).
- 369's evaluation path is the parity partner: 382 deliberately aligned admission with 369's cutoff, and 381's transition baseline starts at 382's deploy (design.md@a47de0e9:109-110).

**Deferred follow-ons**:
- 381 (`pipeline-cutover`) must merge after 382 and retire every 382 item when it deletes the live loop:
  - `StrategyEvaluator(call_timeout_s=…)` and its `for_owner`/`GetFormula` re-raise handling;
  - `_LIVE_CALL_TIMEOUT_S`, `_LIVE_MD_TIMEOUT_S`, `_LIVE_EMIT_TIMEOUT_S`;
  - `_COOLDOWN_WRITE_BUDGET_S` and the cooldown `budget_s` argument;
  - `_PAIR_COMPUTE_DEADLINE_S`, `ClosedBarCutoff`;
  - `analysis.live_loop.pairs{outcome="unreadable"|"timeout"}` and `drain_failures{source="calendar"}` (allowlist test plus analysis `CLAUDE.md`).
  (design.md@a47de0e9:112-118; debate.md@a47de0e9:52)
- If indicators `sandbox.timeout_ms` or `startup_grace_ms` rise, revisit `_LIVE_CALL_TIMEOUT_S` (design.md@a47de0e9:99-101; a code comment at `live_loop.py:86-87` also carries it).
- A future live strategy with `sector_param_overrides` adds one uncached `GetCurrentSector` per pair, bounded only by the 120 s backstop. A mid-session sector change is picked up at the next closed session (recon.md@a47de0e9:142-143; design.md@a47de0e9:107-108).
- Proposed only: consolidate the four duplicated `_identity` ComputeIndicator echo helpers in analysis tests into conftest (context.md:103).

#### Unresolved operational follow-ups

**Substantive**
1. **Post-deploy load checks were never recorded as done.** Homelab MCP returned 502 at approval and again during execute (context.md:77, :162). The checks, from design.md@a47de0e9:86-98:
   - Window: the first hour after the data-stage run is done, on both staging hosts.
   - Every query filtered by `deployment_environment="staging"` and `host_provider`.
   - Thresholds:
     - post-close rotation ≤ 30 min homelab / ≤ 150 min digitalocean, read from the `live_loop: evaluated %d/%d pairs` log (expected ≈ 19 / ≈ 119 min wall clock);
     - the `analysis_live_loop_pairs_total{outcome="timeout"}` rate;
     - `indicators_sandbox_queue_wait_seconds` 1-h mean ≤ 1 s (baselines 0.0003 s / 0.37 s);
     - `EvaluateReadiness`/`ListOpportunities` p95 ≤ 2× the 7-day baseline.
   - Ladder:
     - indicators pressure → set `engine.eval_interval_seconds` 600, then `engine.max_strategies_per_cycle` 50;
     - rotation breach at default levers → revert 382, or the operator accepts a new threshold.
   - Expected alert volume: about 5–10 closed-bar transitions per session per host (recon.md@a47de0e9:160-163).
2. **Dangling pointer: `docs/roadmap/features/merge-order.md:27`** says "381 must also retire design.md § Items 381 Must Retire (382)", and that design.md is about to be deleted. 381 has no directory on main-dev, so the list survives only in this synthesis. Rewrite the row to point at this context.md's Deferred follow-ons, or inline the list.
3. **Stale doc: `services/xstockstrat-analysis/docs/evaluation.md:124`, `:127-128`, and also `:202`.** These lines list "intraday transitions on a forming bar" and "an intraday live-loop trigger" as parity blind spots and named causes. Since 382 the live loop decides only on closed bars admitted at 369's cutoff, once per session, so that cause no longer exists. Route to doc-drift (`context-constitution-findings`) or a docs fix.

**Low-weight**
- `services/xstockstrat-analysis/tests/test_live_loop_evaluates.py:3` (docstring path to the report) and `services/xstockstrat-analysis/acceptance/fix-live-loop-evaluates.feature:4` (report basename) will point at a pruned report. The feature header line 1 correctly cites the feature dir.
- `services/xstockstrat-analysis/docs/context-constitution.md:36` says "`live_loop.py` imports six private `_` helpers" from the servicer; 382 added `_definition_fingerprint`, so the count has drifted.
- Release-note risks, all live but unmeasured:
  - a duplicate alert is possible when `EmitAlert` times out after notify delivered (the retry lands on the next *rotation*);
  - the S-9 crash-window lost alert;
  - closed-bar latency: an alert comes only after the session's data-stage run is done;
  - the memo is in-memory, so a restart re-evaluates every pair once.
  (design.md@a47de0e9:102-108)

#### Ledger candidates
### insights.md
- [DUP:insights.md:3944] design — a fix to a silently-empty path must audit everything downstream as never-run. 382 is a recurrence; see the fails entry below for the miss.
- [DUP:insights.md:4100] design — a single `wait_for` over compute plus persistence can cancel between writes (R-6). 382 reached the same compute-only bound.
- [NEW] design
  - Pattern: To bound a gRPC aio call so the *server* frees its work, pass `timeout=` (a real deadline). `asyncio.wait_for` only cancels the client, so a server-side `context.time_remaining()` clamp never fires and the server's sandbox slot stays held until its thread ends. Scope the deadline to one caller with an opt-in constructor keyword (default `None` sends no `timeout` kwarg at all), so every other caller and every fixed-signature test fake stays byte-identical. Keep `wait_for` only as an outer backstop for calls that carry no deadline.
  - Evidence: `docs/roadmap/features/382-fix-live-loop-evaluates/debate.md@a47de0e9` O-17, D-11 (corrected), D-17, P-3; `services/xstockstrat-indicators/app/handlers/servicer.py:320-328`; `services/xstockstrat-analysis/app/services/evaluator.py` (`call_timeout_s`).
  - Rule it implies: Bound a gRPC call with a real deadline derived from the callee's own measured limits. Never treat a client-side `wait_for` as freeing callee resources. GRPC sibling of insights.md:3837 (asyncpg); propose a PLAT entry.
- [NEW] design
  - Pattern: When a legacy path must reach parity with a new path (381 measures one against the other), align the legacy path's *admission cutoff* to the new path's real gate, here the data-stage run's `done_at`, not just its data source. "Same closed-session source" was not "same cutoff" (D-15 → D-23), and the literal `time > day_start` rule would have kept the bar it meant to drop, because daily bars are stamped at `day_start`. Use an exclusive `keep_before` bound.
  - Evidence: `docs/roadmap/features/382-fix-live-loop-evaluates/debate.md@a47de0e9` D-15, D-23; `implementation-spec.md@a47de0e9` S-1; `services/xstockstrat-analysis/app/engine/live_loop.py` `ClosedBarCutoff`.
  - Rule it implies: For a time cutoff over bucket-stamped bars, state where the stamp sits in its interval before writing the comparison, and prefer an exclusive upper bound.

### fails.md
- [NEW — DUP-candidate of 369's proposed entry "parity test fed live-loop inputs as dict while asyncpg returns JSONB as str"; write ONCE, citing both 369 and 382] assumption
  - Mistake: Every live-loop test, including 369's parity test, fed `definition_json` as a decoded dict. Production's raw `fetch` returned the asyncpg default `str`, and `ParseDict(str, ignore_unknown_fields=True)` silently produced an empty definition. The live loop evaluated every strategy as empty for at least 90 days.
    - insights.md:986-988 (2026-08-06) already stated the rule "assert decode against a literal serialized string row" and was not applied.
    - The production signal was visible the whole time: `analysis_live_loop_triggers_total` had no series, the loop counted about 687k/225k `pairs{ok}` a day against about 19k/9k indicator calls from all callers, and a 500-pair cycle took 1.3 s. Nobody watched a ratio across those counters.
  - Evidence: `docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md` (pruned; facts kept here); `docs/roadmap/features/382-fix-live-loop-evaluates/context.md` 2026-11-30 triage; `services/xstockstrat-analysis/tests/test_live_loop_evaluates.py` (driver-shaped rows plus a `real_pg` read-path test).
  - Rule it implies: Fixtures for a DB-read path feed the driver's real output shape (JSON text for asyncpg JSONB), with one `real_pg` test through the production read. A parser fed external data fails closed on the wrong type, never `ignore_unknown_fields` on a non-mapping. Recurrence of insights.md:986, so propose a binding Constitution C-rule.
- [NEW] assumption
  - Mistake: The alert throttle used `time.monotonic()` with a `0.0` default to mean "never alerted". `monotonic()` counts from host boot, so within `alert_throttle_seconds` of any restart every first alert was silently dropped while its state was still recorded. It was latent because the alert path had never run (382's root bug), and it was found only when CI runners turned the new alert tests red.
  - Evidence: `docs/roadmap/features/382-fix-live-loop-evaluates/context.md` 2026-11-30 "CI fix on PR #1663"; `services/xstockstrat-analysis/app/engine/live_loop.py:1010-1026`; test `test_first_alert_is_not_throttled_near_host_boot`.
  - Rule it implies: Represent "never happened" as absence (a dict miss or `None`), never a zero timestamp on a monotonic clock. Pin it with a test that sets `monotonic()` near zero.
- [NEW] assumption
  - Mistake: A quick-mode design for a proven-root-cause SEV-2 ran round 1 with the proposer and adversary inline in one worker fork. That round settled a wrong load model ("the overlap skip and cap bound load"; the lock can never see an overlap and the loop is serial), accepted intraday durable exits, and left the apply half unbounded. Three independent adversary passes were needed (O-6..O-23). This also recurs insights.md:3944: un-gating a dead path was treated as a one-line fix, not a first launch.
  - Evidence: `docs/roadmap/features/382-fix-live-loop-evaluates/debate.md@a47de0e9` § Rounds, D-5, O-6, O-11, O-19; context.md 2026-11-30 design sessions.
  - Rule it implies: When an inline (non-independent) adversary round is the only one run, the design gate must not be presented as approval-ready. A fix that turns on a long-dead path gets a "first launch" checklist (load model from code, every side-effecting call bounded, durable state written by newly-firing transitions).

#### Reports
- `docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md` (+`.status`: `resolved`, `ref: feature:382-fix-live-loop-evaluates`). Its lesson is the same as the first fails.md candidate above; record it once, there.
- The only report-only content worth keeping is the missed early signal (the absent `triggers_total` series and the pairs-vs-indicator-calls ratio), already folded into that candidate.
- Everything else is recoverable from the fix commit, CHANGELOG.md:16, feature.md § Summary and the durable acceptance suite: the observed counts, the repro, the `path:line` evidence and the root cause. Delete it.

#### Runtime-invariant discoveries (route OUT → /context-constitution)
- ANALYSIS-* candidate:
  - The analysis asyncpg pool registers no JSONB codec, so a raw `fetch` returns JSONB as `str`. Every `analysis.strategies` reader must decode through `StrategiesRepository._to_dict`.
  - `_row_to_strategy_definition` now raises `ParseError` on a present non-mapping `definition_json` (JSONB `null` included), and each caller's reaction differs (see the O-8 table in the Why section above).
  - Reason: `ParseDict(str, ignore_unknown_fields=True)` silently returns an empty message.
- ANALYSIS-* candidate (cross-module with 369/381):
  - The live loop admits bar S only at 369's cutoff (data-stage run `done_at`; with the stage disabled, `closed_at + data_stage_delay_minutes`; otherwise bars before `day_start(S)`), using an exclusive `keep_before`.
  - Pairs are evaluated once per (cutoff, `_definition_fingerprint`), in memory.
  - Changing either side breaks 381's parity baseline.
- PLAT-* candidate: `asyncio.wait_for` around a `grpc.aio` call sends no deadline. Callee-side deadline clamps don't fire and the callee keeps its resources, so pass `timeout=`.
- Findings (doc drift):
  - `services/xstockstrat-analysis/docs/evaluation.md:124`, `:127-128`, `:202` (intraday live-loop transitions no longer exist);
  - `services/xstockstrat-analysis/docs/context-constitution.md:36` (private-helper count).

#### Excluded
- FR-1..FR-5, persona and consumer surface → `acceptance.feature` and durable `services/xstockstrat-analysis/acceptance/fix-live-loop-evaluates.feature`.
- 13 numbered steps, file lists, verification commands and red/green counts → git history of PR #1663 and the code.
- Constants and their values, labels (`unreadable`/`timeout`/`calendar`) and the Role/Observability text → `live_loop.py`, `telemetry.py`, analysis `CLAUDE.md`.
- The chosen approach as described (repository read, parser guard, compute/apply split, cutoff class, memo) → code. Only its rationale and rejected branches are kept above.
- Codebase map, reader table, line-number evidence and per-pair work tables → code.
- Per-host pair counts and rotation arithmetic → kept only as thresholds in the follow-ups.
- The status timeline → feature.md.
- Test-fixture mechanics (DV-1, DV-4) → test code.

#### Scenario promotion plan
Source `acceptance.feature` has **6** `@AC` tag lines (lines 8, 18, 25, 41, 49, 59). All six are DUP; nothing is NEW or STALE.
- @AC-1 → DUP `@feature-382` at `services/xstockstrat-analysis/acceptance/fix-live-loop-evaluates.feature:10`
- @AC-2 → DUP at that file `:20`
- @AC-3 → DUP at that file `:27`
- @AC-4 → DUP at that file `:43`
- @AC-5 → DUP at that file `:51`
- @AC-6 → DUP at that file `:61`
- The durable header (line 1) cites the feature dir. Line 4 names the report basename, which will dangle (low-weight, see the follow-ups).
- Neighbouring suite `fundamentals-formula-inputs.feature:29` ("the live loop evaluates the latest bar") was deliberately PRESERVED by 382 and now means the latest *closed* bar. It is not stale.

#### Self-verify
I re-read product-spec, recon, debate, design and implementation-spec at a47de0e9 against this synthesis:
- **product-spec**: the persona and FRs are in acceptance.feature. The 90-day telemetry signal is kept in fails candidate 1. Nothing missed.
- **recon**:
  - The parser-behaviour table is kept: str and JSONB string → empty; array → ParseError; number/bool → TypeError. The number/bool case is now subsumed by D-8.
  - The O-8 reach table is kept.
  - The 369 baseline of 5–10 transitions is kept.
  - The 374 `GetCurrentSector` cost is kept.
  - Borderline, not added: `entry_backfill` writes `last_entry_at` from real orders, so some pairs start with an entry anchor. It is recoverable from `entry_backfill.py`, and it only mattered at deploy time.
- **debate**:
  - Every R-n and every superseding reason is covered: D-2→D-8, D-5/D-9/D-19→D-27, D-11→D-17, D-15→D-23, D-24→D-32, O-2, O-11, O-16, O-17, O-18.
  - Borderline, not added: D-20/D-24's note that nothing is registered in `packages/otel/produced-signals.tsv` because the checks are manual. It is recoverable by the absence of a registration.
  - Borderline, not added: the D-14 alert-volume estimate. It is already kept in follow-up 1.
- **design**: the Open Risks are carried in full (load, deadlines vs config, duplicate alert, fail-closed reach, closed-bar latency, sector freshness, 381 baseline). The Items 381 Must Retire list is carried verbatim.
- **implementation-spec**: S-1, S-2, S-3, S-5, S-6, S-8, S-9 and DV-2/3/5/6 are covered. S-4/S-10 (one shared `JobGraphSettings`, clamped readers reused) is recoverable from `app/main.py`. S-7 is kept as a scar. S-11 is test hygiene and was excluded.

Verdict: complete. No irrecoverable reasoning found outside this synthesis. Before deleting design.md, fix the merge-order.md:27 dangling pointer (follow-up 2).

Paths:
- /home/user/xstockstrat/docs/roadmap/features/382-fix-live-loop-evaluates/
- /home/user/xstockstrat/docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md
- /home/user/xstockstrat/docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.status
- /home/user/xstockstrat/docs/roadmap/features/merge-order.md
- /home/user/xstockstrat/services/xstockstrat-analysis/docs/evaluation.md
- /home/user/xstockstrat/services/xstockstrat-analysis/docs/context-constitution.md
- /home/user/xstockstrat/services/xstockstrat-analysis/acceptance/fix-live-loop-evaluates.feature
- /home/user/xstockstrat/services/xstockstrat-analysis/tests/test_live_loop_evaluates.py
- /home/user/xstockstrat/docs/roadmap/ledger/insights.md
- /home/user/xstockstrat/docs/roadmap/ledger/fails.md
#### Verify round 1 folds
- `declared_formula_warmups` still turns a `GetFormula` error into warmup 0 even under the live deadline; only `declared_formula_fundamentals` re-raises (D-31). No reason beyond "D-31 does not list it" was recorded (implementation-spec.md@a47de0e9:86-87, S-6) — the asymmetry is shipped behaviour, not a known bug.
- R-8's second reason: suppressing only exits still keeps the durable-`last_exit_at` risk on the entry side (debate.md@a47de0e9:66).
- Stored-definition precondition: ≥ 1 component on digitalocean, ≥ 2 on homelab (recon.md@a47de0e9:155).
