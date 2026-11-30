# Context: strategy-eval-projection

**Feature**: `docs/roadmap/features/369-strategy-eval-projection/feature.md`
**Product Spec**: `docs/roadmap/features/369-strategy-eval-projection/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/369-strategy-eval-projection/implementation-spec.md`

---

## Session 2026-11-28T04:30Z — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from user story.
- Program context: `docs/roadmap/program-job-graph-analysis-pipeline.md`. This is feature 3 of 9.
  It depends on 368 `symbol-data-stage` (bar record, universe snapshot, coverage record) and on
  367 `pipeline-job-graph` (on `main-dev`, `bc497728`).
- Tree: ccr-d10c1761-fxpr1d ≡ origin/main-dev@bc497728 (0 ahead, 0 behind at story time).
- Operator decisions that bind this feature (program plan): D-2, D-3, D-4, D-5, D-7, D-10, D-12, D-13.
- **OPERATOR DECISION (read switch): "Legacy reads, switch at cutover"** — FR-8. The projection
  read path is built behind `analysis.projection.read_source`, default `legacy`. Rejected:
  switching reads in this feature; building no read path until cutover.
- **OPERATOR ANSWER (parity report surface), verbatim: "Could be in the logs? Otherwise, Agent MCP
  tool, user-scoped"** — FR-9. Author reading: logs and telemetry are the surface; the agent tool
  is the fallback only if `/sdd-design` shows logs cannot carry the report. C-14 box "None".
- **OPERATOR DECISION (outbox): "Outbox + dry-run dispatcher"** — FR-6, FR-7. Rejected: outbox rows
  with no dispatcher; delivering real ledger events in shadow.
- **OPERATOR DECISION (strategy set): "All active, parity on overlap"** — FR-2, FR-9. Rejected:
  live-enabled only; mirroring the legacy universe.
- **OPERATOR DECISION (sequencing): "Stories now, then design 2 before 3"** — this feature's design
  starts only after 368's design is approved.
- Author inferences, not operator statements:
  - `analysis.pipeline.evaluation_enabled` defaults to `true` (open question in product-spec.md).
  - The shadow path keeps its own position state and never touches `analysis.strategy_cooldowns` (FR-4).
  - `analysis.pipeline.outbox_delivery` is seeded now with the single value `suppress` so that
    cutover changes a value, not a schema. C-18 may challenge a one-value key at design.
  - A definition change is picked up at the next bar; targeted re-evaluation is program feature 5.
- Recon facts recorded for the design (unverified digests, re-ground in Phase 0):
  - Live-loop state is in memory (`_last_state`, throttle, cursor); `in_position` is rebuilt by replay.
  - `StrategyEvaluator` is shared and calls indicators per component, per strategy.
  - Analysis has no outbox; `notify.email_outbox` is the only outbox pattern in the repo.
  - 367 deferred to this feature: shadow-run measurements, hazards H1/H2, executor-thread handlers.
- Known traps from the ledger: C-10(b) parity across read paths; 2026-08-01 "a hand-maintained
  projection must be pinned by an executable parity test"; the feature-100 bool zero-value trap.

## Session 2026-11-28T04:50Z — sdd-review product-spec (FAIL, round 1)

- Tree: ccr-d10c1761-fxpr1d@ad8df6ef = origin/main-dev@bc497728 plus one docs-only commit.
  Deviation from `docs/sdd/tree-freshness.md`: the tree was not switched to `main-dev`, because
  the feature directory exists only on the harness branch until its docs PR merges.
- Overlap: CLEAN. Analysis `033` and config `063` are free and follow 368's `032` and `062`.
  Recommended merge-order row: 369 after 368.
- Criteria: FAIL on criterion 6 (`projection.read_source` had no reader symbol) and criterion 9
  (one unchecked Open Question). No Floor breach.
- **OPERATOR DECISION (evaluation default): "On by default"** — `analysis.pipeline.evaluation_enabled`
  defaults to `true`.
- **OPERATOR DECISION (parity surface reading): "Yes, logs unless design says no"** — confirms the
  author reading recorded at story time.
- **OPERATOR DECISION (outbox key): "Drop it, cutover adds it"** — `analysis.pipeline.outbox_delivery`
  removed from this feature; the dispatcher always suppresses (FR-7).
- **OPERATOR OVERRIDE: "I override the design rounds cap. Getting a sound high quality design is
  more important."** — the 5-round hard cap of `/sdd-design` does not apply to this feature. The
  no-progress detector and the approval gate still apply.
- Fixed after the review: config readers cited; FR-7, FR-9 and FR-12 tightened; `@AC-6`, `@AC-10`,
  `@AC-11`, `@AC-14`, `@AC-23` reworded (IDs unchanged); `@AC-24` to `@AC-29` added.

## Session 2026-11-28T05:05Z — sdd-review product-spec (round 2)

- Product spec approved. Status: draft → spec-ready.
- Warnings: advisory scenario wording and accessor naming, fixed in the spec after the verdict.
- Overlap findings: none (round-1 scan reused; only this program's two feature directories changed).
- Recommended design depth: full (DB migration, new effect path and read path, depends on 368).
- Pending operator confirmation (shared file, not yet written): a `merge-order.md` row
  `strategy-eval-projection` (369) after `symbol-data-stage` (368).

## Session 2026-11-28T14:30Z — sdd-design (in progress)

- Phase 0 Recon: wrote recon.md (services: analysis, config). Tree:
  ccr-d10c1761-fxpr1d@cfa6a43f = origin/main-dev@bc497728 + docs-only commits (same recorded
  deviation from `docs/sdd/tree-freshness.md`: the feature directory exists only on the harness branch).
- Mode: full; round cap lifted (operator override above).
- Input contract: feature 368's approved design (`design.md` § 17). It differs from what this
  feature's story assumed: bar records arrive over up to 4 passes; "run done" is `done_at`; a
  symbol can end `fetch_failed` or `no_vendor_data` with no bar record; users are strategy owners;
  a session can have no run.
- Recon findings that reach the product spec, to be settled in the debate and put to the operator:
  - The live loop records nothing per evaluated pair and evaluates the forming bar, so parity on
    transitions is observable only through cooldown rows or ledger events after the close (FR-9).
  - Legacy opportunities are universe membership for live-enabled strategies, with fields derived
    from signals, positions and grades; an evaluation row supplies only part of them (FR-8).
  - "Bars and built-in indicators computed once per job" has no existing mechanism; the evaluator
    makes one indicators call per component per strategy (FR-2).
  - Reading a year of bars for the whole universe marks it warm in marketdata (368 D-23, D-57).
  - The fundamentals guard and the blend-strategy universe restriction vs "every active strategy on
    every universe symbol" (FR-2).

## Session 2026-11-28T14:45Z — sdd-design, pre-debate gate

- **OPERATOR DECISION (read scope): "Readiness now, opportunities at cutover"** — D-1. Narrows FR-8
  to the two readiness RPCs. Rejected: both read paths here (R-1); no read path here (R-2).
- **OPERATOR DECISION (bar reads): "Add a non-warming bars read"** — D-2. Marketdata becomes an
  affected service with an additive proto change. Rejected: accept the warm set growing (R-3).
- **OPERATOR DECISION (parity source): "Observe only, no live-loop change"** — D-3. Rejected: a
  decision log in the live loop (R-4).
- Standing choice from 368 applies by analogy (author reading, to be confirmed at the first gate):
  run rounds while they make progress, each with a different lens, and return at the approval gate
  or when a round needs a product decision.

## Session 2026-11-28T15:40Z — sdd-design round 1

- Round 1 run (lenses: code-claim verification, operator on a bad day). Register: +9 decisions
  (D-4 to D-12), +4 rejected (R-5 to R-8), 18 objections raised (3 blocking: O-1 silent degradation
  made permanent, O-2 no recovery of a session after an outage, O-3 snapshot fundamentals read for
  the whole universe). No Floor breach, no register violation, no C-16 regression under `legacy`.
- Needs the operator: recovery after an outage (O-2), the result key (O-8, FR-3), point-in-time vs
  current fundamentals and sector (O-3, FR-5), the job grain (FR-1).

## Session 2026-11-28T16:00Z — sdd-design gate after round 1

- **OPERATOR DECISION (outage): "Retry passes, like 368"** — D-13. Rejected: accept a lost session (R-9).
- **OPERATOR DECISION (result key): "Keep the fingerprint in the key"** — D-14. Rejected: one row
  per pair per bar (R-10).
- **OPERATOR DECISION (fundamentals inputs): "Point-in-time only"** — D-15. Rejected: the current
  snapshot (R-11).
- **OPERATOR DECISION (job grain): "Per symbol"** — D-16. Amends FR-1. Rejected: per user and
  symbol (R-12).
- Open for round 2: O-1, O-2 (mechanism for D-13), O-4 to O-7, O-9 to O-18.

## Session 2026-11-29T00:30Z — sdd-design round 2

- Round 2 run on the consolidated design (lenses: run state machine, concurrent writers and
  snapshots, test reachability, numeric sweep). Adversary verdict: approvable with text fixes once
  the operator rules on three points. Register: +9 decisions (D-17 to D-25), 13 objections closed,
  3 raised (O-19 to O-21), 2 petitions pending the operator (P-1 on D-8, P-2 on D-10). No Floor
  breach; no C-16 regression under `legacy`.
- Open: O-2/O-19 (explicit `deferred` row when the last-pass job never ran), O-9/O-20 (capacity and
  sandbox share), O-11 (scenario text), O-21 (edited strategy under the projection source).
- Also for the operator: a `stored_only` flag on marketdata `GetSectorAsOf` (proposer's fork).

## Session 2026-11-29T01:00Z — sdd-design gate after round 2

- **OPERATOR DECISION (deferred rows): "Closing job writes them"** — D-26. Rejected: a waiver (R-13).
- **OPERATOR DECISION (sandbox share): "Measure first, no cap now"** — D-27. Rejected: a per-kind
  cap at half the sandbox (R-14).
- **OPERATOR DECISION (edited strategy): "Serve the old definition's row, documented"** — D-28.
  Rejected: show it as unknown (R-15).
- **OPERATOR DECISION (sector flag): "Add the flag"** — D-29. Rejected: no flag (R-17).
- **OPERATOR DECLINED P-1 (D-8): "keep the kind in the key"** — the outbox key stays as FR-6 says;
  the one-transition rule is enforced by the writer (D-31, R-16).
- **OPERATOR REOPEN P-2 (D-10): "allow those reads"** — D-30.
- Open for round 3: O-11 (scenario and spec text). Next: the final consolidated design, a
  document audit, design.md, the exact spec amendments, then the approval gate.

## Session 2026-11-29T09:00Z — sdd-design round 3 (document audit)

- Round 3 audited the draft design.md on disk (lenses: register diff, closing and run completion,
  one-transition rule under concurrency, spec and test pass, tail sections). Adversary verdict:
  no Floor breach, no register violation, no C-16 regression under `legacy`; ready after text
  edits, no further design round needed. 18 defects, all applied to design.md:
  parity was never enqueued once a run was closed (blocking); a crash between a run-row change and
  its enqueue could stall closing; an unclosable run blocked newer sessions; `list_by_run` does not
  return `finished_at` (false assumption, now an additive change); no freshness check on benchmark
  bars; a skipped session older than 7 days was not logged; the reach of the third readiness-parity
  condition was undisclosed; the evaluation universe had no single definition; ten minor text items.
- Register: +5 decisions (D-32 to D-36), O-11 closed, O-22 raised (benchmark symbols outside the
  368 universe), no petition. Scenario IDs now run to @AC-71 (@AC-65 to @AC-69 from the audit,
  @AC-70 and @AC-71 added by the orchestrator for the parity enqueue and the unclosable run).
- The five refinements the proposer made in the final text were ruled legitimate (D-35, D-36).
- Recorded for C-16 (PRESERVE, not a CHANGE): under D-27, interactive formula calls may wait about
  2 sandbox start-up times during the evaluation drain. The operator's ruling "Measure first, no
  cap now" was taken with the queueing estimate of design.md §15 in view.
- For the operator at the approval gate: the fixed invariants of design.md §10 (one sign-off);
  benchmark symbols outside the 368 universe (O-22); acknowledgement that readiness parity
  evidence accrues slowly (D-35).

## Session 2026-11-29T10:00Z — sdd-design gate after round 3

- **OPERATOR DECISION (benchmark symbols, O-22): "Amend 368's universe"** — D-37. Feature 368's
  system-scope universe gains every active strategy's benchmark symbol. This reopens 368's
  approved design on the operator's instruction; recorded in 368's context.md and debate.md.
  Rejected: accept the deferral (R-18).
- **OPERATOR DECISION (readiness parity reach): "Accept, report the count"** — D-38. Rejected: a
  sample recompute by the parity job (R-19).
- **OPERATOR SIGN-OFF (F-07): "Sign as fixed invariants"** — D-39, the constants of design.md §10.
- **OPERATOR (approval): "Run another audit round"** — the design is NOT approved yet. Round 4
  audits the edited design.md, the amended product spec and scenario file, and the 368 amendment.
- The product spec (FR-1 to FR-13) and acceptance.feature (@AC-1 to @AC-71) were amended from
  design.md §17 before this gate; they are proposed text until the design is approved.

## Session 2026-11-29T11:00Z — sdd-design round 4 (operator-requested audit) and gate

- Round 4 audited design.md, product-spec.md and acceptance.feature on disk with new lenses
  (regression of the round-3 edits, the universe SQL against 368's tables, cross-document
  consistency, a failure-mode sweep). Verdict: no Floor breach, no register violation, no C-16
  regression under `legacy`; ready after text edits. 4 major and 10 minor defects, all applied:
  a lost parity report was silent (now a WARN, D-41); 23 scenarios had no test home in §19;
  `@AC-35` needed `backtest.fundamentals.enabled` on; §17 restated the spec files and was stale
  (now a pointer); ten mechanics items (D-42).
- **OPERATOR DECISION (benchmark storage): "Separate 'benchmark' list"** — D-40, refining D-37;
  368 amended (368 D-68). **OPERATOR DECISION: "All active, skip unreadable"** (368 D-68).
- Checks that came back clean: a pruned pass does not loop; enqueue on the service-pool
  transaction is valid and adds no pool; a run with no snapshotted user completes; lease loss in
  a write block is safe; per-process caches are safe with two instances; every gate uses database
  time; retention leaves the rows the prior-state read, the read path and parity need.
- Parity keeps one round (D-41); retry rounds for parity are rejected (R-20) as an orchestrator
  design choice under C-18, put to the operator with the approval question.

## Session 2026-11-29T11:30Z — sdd-design approval gate

- **OPERATOR DECISION: "Approve design"** — design.md approved after 4 rounds; status
  `spec-ready` → `design-approved`. Parity stays single-shot with a WARN (D-41), confirmed with
  the approval.
- Register at approval: 42 decisions (D-10 superseded by D-30), 20 locked rejected alternatives,
  22 objections all closed, P-1 declined, P-2 granted.

### Open Threads
- The sandbox start-up time is unmeasured; the implementation spec must carry the measurement
  gate before evaluation is enabled on either host (design.md §15).
- Feature 368's code does not exist yet; re-ground every 368 symbol at `/sdd-spec` and again at
  `/sdd-execute` (the `ensures` hook, `SYSTEM_READ_META`, `universe_reads.py`, the snapshot and
  bar-record tables, the `benchmark` list).
- Migration numbers (analysis `033`, config `063`) are re-derived at execute time.
- Ask `/sdd-spec` for test-first atomic units up front (368's first spec failed the advisory
  review on service steps preceding their tests).

## Session 2026-11-29T05:45Z — sdd-spec

_(Time from the system clock; the earlier entries of this date carry later labels.)_

- Generated implementation-spec.md with 39 steps. Status → implementation-ready.
- Tree: ccr-d10c1761-fxpr1d@97ebd9b4 = origin/main-dev@bc497728 + docs-only commits;
  `origin/main-dev` (`a030795d`) is 5 commits ahead, none under analysis, marketdata, config,
  indicators or `packages/proto`. Same recorded deviation from `docs/sdd/tree-freshness.md` (the
  feature directory exists only on the harness branch; not switched, not merged). Discovery was
  run inline; no `codebase-discovery` digest was spawned.
- Shape: every `service` step is an atomic unit with its `test` step, test numbered first (the
  request in § Open Threads above). Units: proto 1-2; marketdata 3-4; config and readers 5-7;
  migration 8; shared seams 9-14; run and shard jobs 15-16; symbol job 17-24; closing, dispatcher,
  retention 25-30; ensure 31-32; parity 33-34; read path 35-36; wiring 37-38; docs 39.
- Key codebase findings:
  - Feature 368's code is still absent. Its symbols (`ensures=`, `DataStageEnsure`,
    `SYSTEM_READ_META`, `universe_reads.py`, `GLOBAL_SUBJECT`, `data_stage_pg`, `StageJob`,
    `FakeJobRepo.list_by_run`, `KEY_STATE`/`KEY_RESULT`, the `032` tables) are cited from its
    implementation spec and marked Not found; each step that uses one is blocked if it landed
    under another name.
  - Last migrations on the tree: analysis `031`, config `061`; `033` and `063` hold only after
    368's `032` and `062`. `scripts/migration-rerun.py:1114` hard-codes the analysis tip.
  - `default_cooldown_days` lives in `app/handlers/servicer.py:387` and the servicer imports
    `app.services.cooldown`, so design § 4's `resolve_cooldown_days(definition, cfg)` cannot be a
    verbatim move. The spec makes it pure, with the two defaults as arguments (S-4).
  - The handler contract requires `conn=` as a keyword for an await inside `job.db()`, so
    `list_active_for_owners(user_ids, *, conn)` (S-5).
  - The Python fixture home is `tests/conftest.py`; design § 19's `tests/fixtures/bars.py` is not
    created (S-6).
  - A config read in a new file under `app/jobs/` fails `check-config-wiring.mjs --final`
    (`unattributed`) until `scripts/config-wiring.json` gains a `receivers` entry. Probed and
    reverted at spec time; Step 22 adds the entry (S-7). No key is added by it.
  - `MarketDataService.repo` is a concrete type, so `GetBars` cannot be driven past the timeframe
    check without a database: `@AC-44` is a source guard in the file's existing style, `@AC-45` is
    behavioural (S-8).
  - `projection.read_source` is a `get_str` read and must join `HONOUR_KEYS` in
    `tests/test_config_read_classification.py`.
  - Three of the four `@AC-26` measurements already exist (feature 367); only the dead-tuple gauge
    is new.
  - design § 14 says "six kinds"; § 1 lists seven. The spec registers seven (S-15).
- Open points put to the operator in the spec (not decided): O-1 how the sandbox measurement gate
  is enforced with the key seeded `true` (default: a launch gate before the integration PR, figures
  recorded here); O-2 the feature branch does not exist yet; O-3 confirm S-4, S-5, S-6 and S-8,
  each of which replaces a sentence of the approved design with a form the code allows.
- Not run at spec time: `buf` (absent), `pnpm` in `xstockstrat-config` (`node_modules` absent),
  `golangci-lint`, the full analysis suite with coverage.
- Nothing was committed or pushed by this session.

### Open Threads
- `/sdd-review strategy-eval-projection impl-spec` next.
- `/sdd-execute` only after feature 368 is on `main-dev`; re-ground every "368 Step N" citation
  and both migration numbers then.
- The sandbox start-up measurement on DigitalOcean and the homelab (O-1) before the integration PR.

## Session 2026-11-29T13:00Z — sdd-review impl-spec (advisory)

- Result: 0 failures, 8 warnings (advisory — did not block). No Floor breach. All 71 scenarios map
  to test steps; every design mechanism has a step. The spec's deviations S-4, S-5, S-6, S-8 and
  S-15 (seven kinds, not six) were assessed as sound.
- Tree: `ccr-d10c1761-fxpr1d` (the feature directory exists only on this branch; not switched to
  `main-dev`, the same recorded deviation as earlier phases).
- Unresolved ⚠ carried into execution:
  - Step 1: `buf breaking` targets `feature/strategy-eval-projection`, which `/sdd-execute` creates (C-09) — [x] the verification now compares against `origin/main-dev`
  - Step 4: the live-fetch block is at `marketdata_service.go:357`, not `:354` — [x] corrected
  - Step 7: the test step is numbered after its code steps 5 and 6; the RED case is run before Step 6 (C-08/P-06, a stated exception) — [x] the unit is renumbered test-first: Step 5 test, Step 6 config, Step 7 reader
  - Step 16: `UNIVERSE_SQL` is given by reference to design §3.0; the `x.user_id <> 'benchmark'` predicate must be in the statement (Step 15's test asserts it) — [x] the predicate is spelled out in Step 16
  - Steps 18/20/22/24: `evaluation_symbol.py` grows over four steps; consider splitting loaders from the handler (C-18) — [x] three modules: `evaluation_inputs.py`, `evaluation_strategy.py`, `evaluation_symbol.py`
  - Step 22: the complete-marker logic is reworked by Step 24; run units 21+22 and 23+24 adjacently — [x] stated in Step Dependencies
  - Step 39 / O-1: the sandbox measurement gate (FR-10, design §15) is procedural only while `pipeline.evaluation_enabled` is seeded `true`; — [x] operator decision 2026-11-29: "Leave it on by default"; the measurement stays a launch checklist item
  - Step 5: a stored-set regeneration or database dependency can block the 5+6+7 unit (environment) — [ ] unaddressed
  - design.md §14 says "six kinds"; §1 and the spec have seven — correct at the next design amendment — [x] design.md §14 corrected
- Overlap findings: no migration, proto field or config key collision. 368 is sequenced
  (merge-order.md). Shared files with in-flight features 322, 330, 337 and 325 (`servicer.py`,
  `live_loop.py`, `app/telemetry.py`, `marketdata.proto`, the config-wiring JSON files): rebase
  only, no ordering row needed.

## Session 2026-11-29T14:00Z — operator ruling on the sandbox gate

- **OPERATOR DECISION (impl-spec O-1): "Leave it on by default"** — `analysis.pipeline.evaluation_enabled`
  stays seeded `true`. The sandbox start-up measurement (FR-10, design.md §15) remains a launch
  checklist item recorded in this file before the integration PR merges; nothing enforces it.

## Session 2026-11-29T15:00Z — impl-spec review loop, fixes after round 1

- Operator instruction: "run the review loop until all warnings are addressed in both features."
- implementation-spec.md edited in place: the config unit renumbered test-first (old Step 7 test →
  Step 5, old Step 5 config → Step 6, old Step 6 reader → Step 7; every reference and the coverage
  table updated); Step 1 `buf breaking` against `origin/main-dev`; Step 4 line reference; Step 16
  spells out the universe predicate with the `benchmark` exclusion; the symbol job split into three
  modules (S-1); units 21+22 and 23+24 back to back; O-1 and O-3 resolved; Step 39 checks the
  recorded sandbox figures. design.md §14: "seven kinds".
- Remaining item that is environmental, not a spec defect: the Steps 5+6+7 unit needs a database
  or CI artifact for the stored set and `pnpm install` — [ ] unaddressed (environment at execute).

## Session 2026-11-29T16:00Z — impl-spec review loop, round 2 (advisory) and fixes

- Round 2 on the edited spec: the renumber, the universe predicate, the line references and the
  three-module split were confirmed. One failure and nine warnings, all spec text edits, all
  applied:
  - Step 39's Verification included a grep for sandbox figures that cannot exist at that commit
    (F-05); the check is now a launch gate outside the step's gate — [x]
  - four stale references after the renumber and the module split (Steps 17+18 dependency line,
    S-16, "Steps 6 and 8 re-derive", the D-34 open-risk line) — [x]
  - Step 1 `buf breaking` uses `#branch=origin/main-dev`, the form CI uses for a pull request — [x]
  - Step 22 names its own constants comment; Step 24 writes the two SQL intervals as literals — [x]
  - Steps 25+26 also require Step 19; Step 37 names the four extra pinned helper imports — [x]
- Environmental, not fixable in the spec: `buf` absent in the spec session; the Steps 5+6+7 unit
  needs `pnpm install` and a stored-set route; the hosts' sandbox figures do not exist yet.

## Session 2026-11-29T17:00Z — impl-spec review loop, round 3 (advisory) and fixes

- Round 3 read Steps 8–15 and 25–36 line by line: 0 failures, no Floor breach, 14 text-level
  findings, all applied — [x]: a contradiction left in Step 24 by the round-2 edit; two stale
  368 step numbers in Step 7; an index-count check in Step 8; the job-repo double must not record
  `dead_tuple_ratio` (it would break an existing worker test); the strategies test needs a
  `created_at` column; `seed_session` seeds the evaluation run row; Steps 22 and 26 do not import
  `UNIVERSE_SQL`; the `created_at = done_at` boundary; the retention loop shape; four ensure test
  gaps and the lanes in Step 32; the readiness detail bound with numbers; the read path's clock
  seam, New York date boundary, `benchmark` exclusion test and jsonb decoding.
- Two design clarifications made with these fixes (design.md §6, §7), recorded for the operator:
  - the PENDING rule's 7 days are measured from the New York date of the request time, computed by
    the servicer and passed to the query (was: the database clock), so the read path is testable;
  - a success row of a strategy that is not `live_enabled`, and a candidate pair no live coverage
    rule covers, count as `new_only` in the parity report (FR-9: pairs only the new path covers
    are reported separately). The design text named only the blend strategy.

## Session 2026-11-29T18:00Z — impl-spec review loop, round 4 (advisory) and fixes

- Round 4: 0 failures, no Floor breach; the round-3 edits were confirmed consistent. Three
  findings, all applied — [x]:
  - `seed_session` could not express the run-row states later tests need; it now takes the
    data-stage pass age and the evaluation run's pass, age, done and closed state, and the cases
    of Steps 15, 21, 23, 25, 31, 35 and 37 name the state they seed;
  - the read path's can-arrive check must not reuse the universe statement: design §6 condition 3
    needs no bar record, so a symbol with no bar stays PENDING until the run is done (test added);
  - the projection branch in `EvaluateReadiness` takes its own request time, and in
    `GetWatchlistReadiness` sits after the existing `now` assignment.

## Session 2026-11-29T19:00Z — impl-spec review loop, round 5 (advisory) and fixes

- Round 5: 0 failures, no Floor breach; the round-4 read-path fixes were confirmed. Five findings,
  all in test seeding, all applied — [x]: `seed_session` now defines its arguments, the data-stage
  run's `done_at` and the bar record's `created_at`; `seed_strategy`'s default `created_at` is a
  day old (the closing rule needs `created_at ≤ done_at`); new shared fixtures `seed_result` and
  `seed_marker` in `tests/conftest.py` (C-13), cited by Steps 21, 25, 29, 33, 35; Step 23 states
  how a pass is seeded, the yield case and the done-update; Step 22 says where
  `symbols{complete}` is recorded.

## Session 2026-11-29T19:30Z — impl-spec review loop, round 6 (advisory) — loop closed

- Round 6 checked the fixtures against the table definitions of both features and swept the whole
  file: 0 failures, no Floor breach, one finding — `seed_session` left NOT NULL columns of the 368
  run row and the bar record unspecified. Applied — [x]. With that edit the reviewer's verdict is
  "ZERO fixable findings".
- Loop result over six rounds: every finding a spec edit can fix is applied. Still open, all
  environmental and carried into execution:
  - the Steps 5+6+7 unit needs `pnpm install` and a stored-set route (a database or a CI
    artifact); `buf` must be available for Steps 1-2 — [ ] unaddressed (environment at execute)
  - feature 368's code is not on `main-dev`; its symbols are re-grounded at execute — [ ] unaddressed
  - the sandbox start-up figures for both hosts are recorded before the integration PR merges
    (launch gate, O-1) — [ ] unaddressed

## Session 2026-11-30 — sdd-execute (sequential)

- Tree: `feature/strategy-eval-projection`@`97de2f07` (= `origin/main-dev`, includes feature 368 merged as #1649).
- Re-spec gate (directive: conditional): **none needed.** Every **Files** path and cited symbol resolves; the
  "**Not found** on this tree" evidence lines for 368 symbols are stale (all exist with the cited signatures:
  `DataStageEnsure`, `DataStageRuns`, `build_registry`, `GLOBAL_SUBJECT`, `SYSTEM_READ_META`, `data_stage_pg`,
  `StageJob`, migration `032` columns) and the rest is line drift (`job_graph.py` `maintenance_tick` `:724`,
  `app/jobs/__init__.py` `build_registry` `:17`, `main.py` `:244-264`). Migrations: analysis `033`, config `063`
  are next. 368's shipped divergences (4 shards, `RESOLVED`, three indexes, `failed_source='budget'`, outcome
  mapping) are not read by 369.
- Tooling setup (steps 1–39): go1.27 ✓ · golangci-lint ✓ v2.14.0 · uv ✓ · node 24/pnpm 9.15.9 ✓ · buf ✓ (docker
  codegen image) · migrate ✓ 4.17.1 · PG16 binaries ✓
- **OPERATOR DECISIONS (this session):** branches `feature/*` (integration PR into `main-dev`); sequential
  checkpoints = blockers + feature end only; stored-set route = throwaway local PG16 (artifact generation only;
  migrations still verified offline); O-1 sandbox measurements are collected by the orchestrator via the Grafana
  MCP before the integration PR.

### Step 1 — proto: `GetBarsRequest.stored_only` and `GetSectorAsOfRequest.stored_only` [done] (unit 1+2)
- After 368 merged, 6 and 3 were still the next free numbers. Added `bool stored_only = 6` and `bool stored_only = 3` with the comments of the step.
- `buf lint` + `buf breaking --against "../../.git#branch=origin/main-dev,subdir=packages/proto"` inside the `xstockstrat-codegen` image → exit 0. TDD: N/A (proto).
- Files modified: `packages/proto/marketdata/v1/marketdata.proto`
- Deviations: none

### Step 2 — proto-gen: regenerate the marketdata stubs [done] (unit 1+2)
- Baseline regen reproduced the committed stubs (clean diff) before the edit; after it, `buf-gen.sh` (docker image) changed exactly the eight listed files; the service stubs stayed byte-identical. marketdata/trading/portfolio `go build` + `go vet` ok; analysis descriptor check ok. TDD: N/A (proto-gen).
- Files modified: the eight `packages/proto/gen/**/marketdata/v1/*` stubs listed in the step
- Deviations: none

### Step 3 — test: stored-only reads in marketdata [done] (unit 3+4)
- `TestGetBarsStoredOnlySkipsWarmAndLiveFetch` (source guard on `funcBody` of `GetBars`, brace-depth scan of the `if !req.GetStoredOnly() {` block) and `TestGetSectorAsOf_StoredOnlyRecordsNoDemand` (flag set → stored sector, empty demand; unset → `AAPL` recorded; no store → `FailedPrecondition`).
- TDD (AC-44, AC-45) red: `GetBars must read req.GetStoredOnly()` and `stored-only lookup recorded demand: [AAPL]` → green: both PASS; `TestGetBarsMarksSymbolWarm` still PASS.
- Files modified: `services/xstockstrat-marketdata/internal/service/marketdata_service_test.go`, `services/xstockstrat-marketdata/internal/service/classification_service_test.go`
- Deviations: none

### Step 4 — service: `GetBars` and `GetSectorAsOf` honour `stored_only` [done] (unit 3+4)
- `GetBars`: `var snap *assetSet` + `if !req.GetStoredOnly() { snap = s.markWarmIfServable(req.Symbol) }`; live-fetch block opened by `if pageToken == "" && !req.GetStoredOnly() {`. `GetSectorAsOf`: `markClassDemand` guarded by `!req.GetStoredOnly()`.
- Verification: the `-run` gate ok; `go test ./... -race` ok, coverage total 87.5% (≥ 40%); `golangci-lint` 0 issues; one `type fakeClassStore`; build + vet + service/handler tests ok.
- Files modified: `services/xstockstrat-marketdata/internal/service/marketdata_service.go`, `services/xstockstrat-marketdata/internal/service/classification_service.go`
- Deviations: none

### Steps 5+6+7 — config `063` and the two readers [done] (unit 5+6+7)
- Config `063_analysis_evaluation_keys` seeds `pipeline.evaluation_enabled` (bool, `true`) and `projection.read_source` (string, `legacy`) for `staging` and `production`; the down deletes exactly the untouched seed rows. `JobGraphSettings.evaluation_enabled` and `AnalysisServicer._read_source` read them fresh at each use. Stored set regenerated on a throwaway local PG16 (torn down); diff = `inputs_sha256` + four `063` rows; still fresh after the `main-dev` merge (`inputs_sha256` `af3bf792…` matches).
- TDD: red (captured before Steps 6 and 7 were applied, earlier this session) — 15 failed (missing accessors, missing 063 seed file, classification rows) → green: 53 passed (the three unit test files).
- Gate (re-run 2026-11-30 after `04a4cac6`): analysis full suite 2431 passed, 92.85% — run twice, no flake; ruff check + format clean; config `node --test` 478/478, c8 lines 94.37% (≥ 40), eslint 0 errors (303 existing warnings); `check-config-wiring --final` and `--doc-check` exit 0 (the two existing `readers-disagree` REPORTED lines only); `check-watcher-copies` ok; `check-context-map` ok; `check-migration-order` ok; grep `063` rows = 4.
- Paused on a pre-existing 368 flake; operator chose a separate bug fix — feature 373 (#1650, merged `a2d478d4`); merged into this branch at `04a4cac6` (Deviation Log DEV-2).
- Files modified: `services/xstockstrat-config/migrations/063_analysis_evaluation_keys.up.sql`, `…/063_analysis_evaluation_keys.down.sql`, `services/xstockstrat-config/src/__tests__/analysisEvaluationKeysSeedMigration.test.ts`, `scripts/config-wiring-stored.json`, `services/xstockstrat-analysis/CLAUDE.md`, `docs/patterns/config-governance.md`, `services/xstockstrat-analysis/app/engine/job_graph.py`, `services/xstockstrat-analysis/app/handlers/servicer.py`, `services/xstockstrat-analysis/tests/test_job_graph_settings.py`, `services/xstockstrat-analysis/tests/test_config_read_classification.py`, `services/xstockstrat-analysis/tests/test_projection_read_source.py`
- Deviations: DEV-1 (CLAUDE.md row names `evaluation.md` without a path until Step 39), DEV-2 (paused on the 368 flake)

### Step 8 — migration: analysis `033_strategy_eval_projection` (five tables) [done]
- `033` (highest on `origin/main-dev` is `032`). The up is design.md § 9's DDL verbatim under a two-line header: five `CREATE TABLE IF NOT EXISTS` and three `CREATE INDEX IF NOT EXISTS`; the down drops the five tables. `scripts/migration-rerun.py:1114` analysis tip `32` → `33`.
- Verified offline (no database): `pipeline_job` 0, `CREATE TABLE` 5, `REFERENCES` 0, `CREATE INDEX` 3; up/down table-set parity ok; `check-migration-order` ok (1 new migration); `test_migration_rerun.py` 41 passed; the analysis `real_pg` harness tests (throwaway `local_pg`) 200 passed. TDD: N/A (migration).
- Files modified: `services/xstockstrat-analysis/migrations/033_strategy_eval_projection.up.sql`, `services/xstockstrat-analysis/migrations/033_strategy_eval_projection.down.sql`, `scripts/migration-rerun.py`
- Deviations: none

### Steps 9+10 — `trace_rule` and `resolve_cooldown_days` [done] (unit 9+10)
- `app/services/evaluator.py`: module-level `trace_rule(parsed_rule, series, symbol, last, unreadable_refs)` holds the unreadable check, the leaves, the per-leaf trace at `last` and `_readiness_from_evals`; `evaluate_conditions_traced` keeps its rule parse and `last = len(bars) - 1` and returns `trace_rule(…)` (signature and results unchanged). `app/services/cooldown.py`: `resolve_cooldown_days(definition, default_days, default_exit_days)` (no import added). `app/engine/live_loop.py`: the two `effective_cooldown_days(…)` expressions replaced by one `resolve_cooldown_days(…)` call with the same two config reads; the import now names `is_cooldown_active, resolve_cooldown_days` (`effective_cooldown_days` had no other use in the file). Servicer copies untouched (design § 14).
- TDD: red — collection `ImportError: cannot import name 'trace_rule' from 'app.services.evaluator'` and `… 'resolve_cooldown_days' from 'app.services.cooldown'` → green: Step 9 gate 223 passed; Step 10 gate 176 passed; full suite 2439 passed, 92.86%; ruff check + format clean; `check-config-wiring --final` exit 0.
- Files modified: `services/xstockstrat-analysis/tests/test_evaluator_traced.py`, `services/xstockstrat-analysis/tests/test_cooldown_resolution.py`, `services/xstockstrat-analysis/app/services/evaluator.py`, `services/xstockstrat-analysis/app/services/cooldown.py`, `services/xstockstrat-analysis/app/engine/live_loop.py`
- Deviations: none

### Steps 11+12 — `count_by_run`, `finished_at`, `dead_tuple_ratio`, `list_active_for_owners` [done] (unit 11+12)
- `app/repositories/pipeline_jobs.py`: `_LIST_BY_RUN_SQL` also selects `finished_at`; `count_by_run(run_id, *, conn=None)` → `(total, unfinished)` from one statement through `self._txn(conn)`; `dead_tuple_ratio(*, conn=None)` → `n_dead_tup / NULLIF(n_live_tup, 0)` from `pg_stat_user_tables` through `self._txn(conn, step="stats")`, `None` when absent or empty. Claim SQL untouched (diff grep `CLAIM_SQL` = 0). `app/repositories/strategies.py`: module-level `list_active_for_owners(user_ids, *, conn)` (`ANY($1::text[]) AND active ORDER BY user_id, created_at, strategy_id`, mapped through `_to_dict`).
- `tests/conftest.py` `FakeJobRepo`: `count_by_run` (laned, appends to `calls`), `dead_tuple_ratio` returns the settable `dead_ratio` (default `None`, no `calls` entry), `list_by_run` rows carry `finished_at` (`j.get("finished_at")`: a test that needs a finish time sets it on the job, as for any other field).
- TDD: red — 3 failed in `test_pipeline_jobs_real_pg.py` (`count_by_run`/`dead_tuple_ratio` missing, `finished_at` key absent) and `ImportError: cannot import name 'list_active_for_owners'` → green: Step 11 gate 78 passed, Step 12 gate 76 passed; full suite 2444 passed, 92.87%; ruff check + format clean; one home for the two fake methods.
- Files modified: `services/xstockstrat-analysis/tests/conftest.py`, `services/xstockstrat-analysis/tests/test_pipeline_jobs_real_pg.py`, `services/xstockstrat-analysis/tests/test_strategies_active_for_owners.py`, `services/xstockstrat-analysis/app/repositories/pipeline_jobs.py`, `services/xstockstrat-analysis/app/repositories/strategies.py`
- Deviations: none

### Steps 13+14 — the evaluation instruments and the dead-tuple gauge [done] (unit 13+14)
- `app/telemetry.py`: `KEY_ASPECT`; counters `analysis.evaluation.{strategies,symbols,indicator_calls,sector_unconfigured,outbox,parity}`, histograms `analysis.evaluation.formula_call.duration` (0.05–30 s) and `analysis.evaluation.run_drain` (60–14,400 s), each with the helper of the step's table and its closed label set in the docstring; gauge `analysis.pipeline.dead_tuple_ratio` (snapshot `{ratio, at}`, nothing when `None` or older than `PIPELINE_STATS_STALE_S`) registered in `register_pipeline_gauges` (so `app/main.py` is unchanged). `app/engine/job_graph.py` `stats_step`: reads `dead_tuple_ratio()` after the ready stats and sets the gauge. No symbol, user, strategy or run label.
- Tests: `tests/test_evaluation_telemetry.py` (each counter's closed values, the `n=` counts, one point for each label-free instrument, no forbidden or identity key, `host.provider` on every `analysis.evaluation.*` instrument; reuses `_combos`/`_points`/`FORBIDDEN_KEYS`/`_keys_by_instrument`/`metric_reader`); `tests/test_pipeline_telemetry.py` (`_PIPELINE_INSTRUMENTS` + the gauge in the `host.provider` test; `@AC-26` burst signals; `stats_step` sets the gauge, `None` and stale report nothing); `tests/test_telemetry_allowlist.py` (`MIN_INSTRUMENTS` + `_drive()`).
- TDD: red — 17 failed, all `AttributeError: module 'app.telemetry' has no attribute 'record_evaluation_*' / 'set_pipeline_dead_tuple_ratio'` → green: Step 13 gate 61 passed; Step 14 gate 31 passed; full suite 2457 passed, 92.90%; ruff check + format clean; `check-otel-produced-signals` exit 0; `check-context-map` ok.
- Files modified: `services/xstockstrat-analysis/tests/test_evaluation_telemetry.py`, `services/xstockstrat-analysis/tests/test_telemetry_allowlist.py`, `services/xstockstrat-analysis/tests/test_pipeline_telemetry.py`, `services/xstockstrat-analysis/app/telemetry.py`, `services/xstockstrat-analysis/app/engine/job_graph.py`
- Deviations: none

### Steps 15+16 — the evaluation fixtures, the key helpers, the run job and the shard job [done] (unit 15+16)
- `tests/conftest.py`: `evaluation_pg` (on `data_stage_pg`: 033 down then up alone, the two `analysis.strategies` columns, `strategy_cooldowns` via 009/012/014, `readiness_cache` via 022), `daily_bars`, `seed_session`, `seed_strategy`, `seed_result`, `seed_marker` (S-6, S-14). `app/jobs/evaluation.py`: the seven kinds, the key helpers, `PASSES`/`SHARD_SIZE`/`LIGHT_DB_BUDGET_S`, `UNIVERSE_SQL` (design § 3.0 verbatim), `make_run_handler` and `make_shard_handler` (woken → `Succeeded`, switch off → `Succeeded` with no block, a missing or superseded run row → `Succeeded`).
- TDD: red — collection `ModuleNotFoundError: No module named 'app.jobs.evaluation'` → green: `test_evaluation_run_shard.py` + handler contract + pipeline boot 49 passed; full suite 2478 passed, 92.96%; ruff check + format clean; C-13 greps one home; no `Verdict`/executor in the module.
- Files modified: `services/xstockstrat-analysis/tests/conftest.py`, `services/xstockstrat-analysis/tests/test_evaluation_run_shard.py`, `services/xstockstrat-analysis/app/jobs/evaluation.py`
- Deviations: none

### Steps 17+18 — `JobIndicators`, the loaders and the benchmark cache [done] (unit 17+18)
- `tests/conftest.py`: `eval_marketdata_stub` (per-symbol `GetBars`/`GetHistoricalFundamentals`/`GetSectorAsOf`, `errors[(method, symbol)]`) and `eval_indicators_stub` (`GetFormula` by id, `ComputeIndicator`/`ExecuteFormula` response or function, per-call errors, optional delay). `app/jobs/evaluation_inputs.py`: `InputOutage(input)`, `JobIndicators` (trace id on every call; `ComputeIndicator` memo by request bytes across owners, `timeout=30`; `ExecuteFormula` memo per `x-user-id`, success only, no timeout, duration recorded per stub call; `GetFormula` `timeout=30`, not memoized), `load_primary_bars`/`has_session_bar`, `load_filings`, `load_sector`, `BenchmarkBars` (LRU 64, fresh non-empty only), `SymbolInputs` (lazy, value or outage remembered).
- TDD: red — collection `ImportError: cannot import name 'evaluation_inputs' from 'app.jobs'` → green: `test_evaluation_inputs.py` + handler contract + pipeline boot 54 passed; full suite 2503 passed; ruff check + format clean; C-13 one home; `metadata=` on every stub call; `stored_only=True` on the bars and sector reads; no current-snapshot call.
- Files modified: `services/xstockstrat-analysis/tests/conftest.py`, `services/xstockstrat-analysis/tests/test_evaluation_inputs.py`, `services/xstockstrat-analysis/app/jobs/evaluation_inputs.py`
- Deviations: none

### Steps 19+20 — `evaluate_strategy`, the formula reads, the fingerprints and `fold_state` [done] (unit 19+20)
- `tests/conftest.py`: `eval_strategy_row`. `app/jobs/evaluation_strategy.py`: `FormulaReads` (one `GetFormula` per (owner, formula) per attempt through `JobIndicators` with `owner_metadata(owner)`; formula, NOT_FOUND or PERMISSION_DENIED remembered; any other error → `InputOutage("formula")`, not remembered), `StrategyOutcome` (the row's columns, or `failure='deferred'` + `defer_reason`), `fold_state` (design § 4 table: chained/caught_up from a prior row among the fetched bars, else `_replay_state` from the prior anchors; the last bar with `deny_entry`), `evaluate_strategy` (design § 3 step 3 order; the § 3 exception table; `record_evaluation_strategy` per outcome; no clock, no snapshot RPC).
- TDD: red — collection `ImportError` on `app.jobs.evaluation_strategy` → green: Step 19 gate (`test_evaluation_strategy.py`, inputs, evidence fingerprint, live loop) + handler contract + readiness 193 passed; full suite 2537 passed, 93.14%; ruff check + format clean; no wall clock and no `strategy_cooldowns` in the module; C-13 one home.
- Spec choices recorded: `entry_denied` is `deny_list` when the symbol is in `denied_symbols`, else `fundamentals_unavailable` when the guard says UNAVAILABLE (the spec names both, not their order); a `PERMISSION_DENIED` raised by `ExecuteFormula` (the evaluator re-raises it when no sink is set) is caught around `evaluate_with_series` and gives the `formula_unreadable` outcome.
- **OPEN — operator decision (found executing Step 20, not fixed):** `sector_params.apply_sector(definition, sector)` followed by `evaluate_with_series(…, sector_by_bar=None)` re-resolves every override to the **default bucket**: the evaluator sets `sector_by_bar = [UNSPECIFIED] * n` whenever none is passed and the copy keeps its overrides (`app/services/evaluator.py` `evaluate_with_series`; `app/services/sector_params.py` `component_variants`/`resolved_params`). Verified: `apply_sector(d, TECHNOLOGY)` sets the param to the sector value, then `component_variants(…, [UNSPECIFIED]*n)` returns the default. The live loop (`app/engine/live_loop.py` `_eval_pair`, feature 217) has the same pre-existing behaviour, so a named sector's override never applies live. This step follows the spec literally (design § 3 step 2 / Step 20 item 4), which satisfies `@AC-49` (fallback → default bucket) — the named-sector case is untested and not honoured. Options: (A) pass `sector_by_bar=[sector] * len(bars)` to `evaluate_with_series` instead of `apply_sector` (honours the as-of sector; job diverges from the live loop until the live loop is fixed separately); (B) keep as specced and file a defect for the shared live-loop/evaluator behaviour.
- Files modified: `services/xstockstrat-analysis/tests/conftest.py`, `services/xstockstrat-analysis/tests/test_evaluation_strategy.py`, `services/xstockstrat-analysis/app/jobs/evaluation_strategy.py`
- Deviations: none (the open item above is a finding, not a divergence)

### Steps 21+22 — the symbol job handler [done] (unit 21+22)
- `app/jobs/evaluation_symbol.py`: `make_symbol_handler(settings, *, marketdata, indicators, cfg, monotonic)`; a module-level `BenchmarkBars`; `SYMBOL_DB_BUDGET_S = 10`. Step 0 (epoch, switch, one trace per attempt, `SYSTEM_READ_META` + trace for marketdata); step 1 read block (run row ⋈ 368 run row, marker, users of the symbol, `list_active_for_owners(…, conn=conn)`, existing keys, the design § 4 prior-state statement); step 2 `load_primary_bars`, no session bar → `data_unavailable` for every pending strategy; step 3 `evaluate_strategy` per user (sorted) per strategy with one `JobIndicators`/`FormulaReads` per attempt and the three config reads once per attempt; step 4 one block per user: run row `FOR SHARE`, marker upsert lock `RETURNING complete`, re-read the user's keys, result insert over `unnest` with `clock_timestamp()` and `run_id = job.run_id`, the design § 5 outbox insert, and the complete marker in the last block (with no pending strategy, one block completes the marker). Telemetry after commit. `scripts/config-wiring.json`: the `app/jobs/evaluation_symbol.py:cfg` receiver.
- TDD: red — collection `ImportError` on `app.jobs.evaluation_symbol` → green: Step 21 gate (`test_evaluation_symbol_job.py` + handler contract + config read classification) and pipeline boot 59 passed; the concurrency case 3/3 runs; full suite 2559 passed, 93.18%; ruff check + format clean; `check-config-wiring --final` exit 0 (the same two pre-existing `readers-disagree` lines); `FOR SHARE`/`clock_timestamp()`/`ON CONFLICT` present; no `strategy_cooldowns`/notify/ledger.
- Files modified: `services/xstockstrat-analysis/tests/test_evaluation_symbol_job.py`, `services/xstockstrat-analysis/app/jobs/evaluation_symbol.py`, `scripts/config-wiring.json`, `services/xstockstrat-analysis/tests/conftest.py` (DEV-3)
- Deviations: DEV-3 (the Step 15 `seed_result` fixture now accepts `computed_at`)

### Steps 23+24 — the symbol job's early exits, pass budget and deferral policy [done] (unit 23+24)
- `app/jobs/evaluation_symbol.py`: `EVAL_ATTEMPTS_PER_PASS = 2`, `WORK_BUDGET_S = 600`; switch off at the start → `symbols{disabled}`, no read; the step-1 read also returns `over_budget` (`interval '60 minutes'`, database time) and the yield (`interval '3 hours'`); superseded → INFO `evaluation job superseded` + `symbols{superseded}`; over budget or yield with pending strategies → no RPC, `symbols{over_budget|yielded}`, nothing written on passes 1–2, `deferred{budget}` rows (definition fingerprint) + complete marker on pass 3; a bars outage defers every pending strategy `rpc`; each user is evaluated under `asyncio.timeout(remaining)` (no `.db(` inside) and then written in its own block, so a work-budget cut keeps the finished outcomes and defers the rest `budget`; the switch is re-read before each write block; the last block sets `complete = (nothing deferred) or p == 3` and `deferred = n`; on pass 3 deferred strategies get their rows; something deferred on pass < 3 → `RuntimeError` after the commits on attempt 1, else `Succeeded` with the marker open; `symbols{complete|incomplete}`.
- Spec choice recorded: evaluation and writing are interleaved per user (design § 3 steps 3–4 "per user"), which is what makes "no row for the remaining users" (switch off mid-job) and "the in-flight user's finished rows are committed" (work budget) hold; Step 22's evaluate-all-then-write order was changed by this unit, its tests unchanged and green.
- TDD: red — 11 failed in `test_evaluation_symbol_exits.py` (first `@AC-38`: rows written for a done run; `WORK_BUDGET_S` missing) → green: Step 23 gate (exits + symbol job + handler contract) and pipeline boot 68 passed; the two symbol-job files 3/3 runs; full suite 2574 passed, 93.26%; ruff check + format clean; both `interval` literals present; `check-config-wiring --final` exit 0.
- Files modified: `services/xstockstrat-analysis/tests/test_evaluation_symbol_exits.py`, `services/xstockstrat-analysis/app/jobs/evaluation_symbol.py`
- Deviations: none

- **OPERATOR DECISION 2026-11-30:** keep parity with the live loop as specced (option B); the shared-path defect is filed as docs/reports/2026-11-30-analysis-sector-override-reset-to-default-defect.md and triaged to feature 374 fix-sector-override-reset (SEV-3, Track C); 369 inherits that fix through the shared evaluator path. (Resolves the OPEN item recorded under Steps 19+20.)

### Steps 25+26 — the closing job [done] (unit 25+26)
- `app/jobs/evaluation.py`: `CLOSE_ROUNDS = 3`, `HEAVY_DB_BUDGET_S = 30`, `CLOSE_BLOCK_ROWS = 5000`, `CLOSE_SELF_STOP_S = 300`; `make_close_handler(settings, *, monotonic)`: parse `S#r`; switch off → `Succeeded` with no block; repeated `job.db(30)` blocks, each locking the run row `FOR UPDATE` (not done, missing or `closed_at` set → `Succeeded`), reading up to 5,000 candidates with design § 2's statement after the `(user_id, strategy_id, symbol)` keyset cursor, inserting `deferred`/`unrun` rows over `unnest … ON CONFLICT DO NOTHING RETURNING` with `fingerprint = def_fingerprint = _definition_fingerprint(definition_json)` (decoded through `strategies._to_dict`), `run_id = job.run_id`, `computed_at = clock_timestamp()`, and setting `closed_at = now()` in the block that returns fewer than 5,000 candidates; the self-stop check runs before each block and raises `RuntimeError` (transient); `record_evaluation_strategy("unrun")` per inserted row after the commit. No outbox or marker row.
- Tests: `tests/test_evaluation_close.py` (`real_pg`): `@AC-39` row fields + `closed_at` + `strategies{outcome=unrun}` +1; `@AC-40` closed run writes nothing; `@AC-2`/`@AC-63` eligibility (no bar record, unsnapshotted user, inactive, `created_at` after / equal to `done_at`, benchmark-only, system symbol per snapshotted user); another-fingerprint row; no outbox row; 12,000 candidates → 3 blocks with `closed_at` only after the last; run not done; switch off; self-stop (transient, partial rows, the next attempt closes); two concurrent attempts → each candidate once; malformed epochs permanent.
- TDD: red — collection `ImportError: cannot import name 'make_close_handler' from 'app.jobs.evaluation'` → green: Step 25 gate (`test_evaluation_close.py` + handler contract) 35 passed; Step 26 gate (handler contract + run/shard) 43 passed; full suite 2586 passed, 93.29%; ruff check + format clean; `FOR UPDATE` present; C-13 fixtures imported from `tests.conftest`.
- Files modified: `services/xstockstrat-analysis/tests/test_evaluation_close.py`, `services/xstockstrat-analysis/app/jobs/evaluation.py`
- Deviations: none

### Steps 27+28 — the dry-run dispatcher [done] (unit 27+28)
- `app/jobs/evaluation.py`: `DISPATCH_DB_BUDGET_S = 10`, `DISPATCH_BATCH = 1000`, `DISPATCH_SELF_STOP_S = 120`; `make_dispatch_handler(settings, *, monotonic)`: `parse_session_epoch`; switch off → `Succeeded` with no block; repeated `job.db(10)` blocks, each one `UPDATE … SET state = 'suppressed', drained_at = now()` over the oldest 1,000 pending rows (`ORDER BY created_at … FOR UPDATE SKIP LOCKED`, every bar date); `record_evaluation_outbox("suppressed", n)` after each commit; stops when a block updates fewer than 1,000 rows or the 120 s self-stop has passed (checked after each block), then `Succeeded`. No stub, no key other than the switch, no delivery code (FR-7).
- Tests: `tests/test_evaluation_dispatch.py` (`real_pg`): `@AC-14` pending → suppressed + `drained_at` + `outbox{state=suppressed}` +1; `@AC-22` the factory's parameters are `settings`/`monotonic` and its source names no `notify`/`ledger`/`EmitAlert`/`AppendEvent`; an older bar date is drained and a suppressed row keeps its `drained_at`; 2,500 rows → 3 blocks; self-stop after block 1 → `Succeeded` with 1,500 pending; switch off; malformed epoch permanent. Outbox rows come from a one-consumer local helper (C-13).
- TDD: red — collection `ImportError: cannot import name 'make_dispatch_handler' from 'app.jobs.evaluation'` → green: Step 27 gate (`test_evaluation_dispatch.py` + handler contract) 30 passed; full suite 2593 passed, 93%; ruff check + format clean; `SKIP LOCKED` present; the FR-7 grep prints nothing.
- Files modified: `services/xstockstrat-analysis/tests/test_evaluation_dispatch.py`, `services/xstockstrat-analysis/app/jobs/evaluation.py`
- Deviations: none

### Steps 29+30 — retention [done] (unit 29+30)
- `app/jobs/evaluation.py`: `RESULT_KEEP_DAYS = 7`, `OUTBOX_KEEP_DAYS = 7`, `MARKER_KEEP_DAYS = 30`, `RETENTION_BATCH = 5000`, `RETENTION_SELF_STOP_S = 120`; `make_retention_handler(settings, *, monotonic)`: `parse_session_epoch` → S; switch off → `Succeeded` with no block; three deletes in order, each looped with one statement per `job.db(HEAVY_DB_BUDGET_S)` block until a block affects fewer than 5,000 rows, the self-stop checked before each block and ending the handler with `Succeeded`: (1) result rows of bars older than S − 7 d, keyset on `bar_date`, keeping the pair's latest bar, the pair's latest bar whose canonical row (earliest `computed_at`, then smallest fingerprint) has no failure, and every bar whose canonical row is `entry`/`exit` — the keep rules are evaluated inside the deleting statement; (2) suppressed outbox rows drained more than 7 days ago; (3) `evaluation_symbols` rows older than S − 30 d. `evaluation_runs` and `evaluation_parity` are not touched.
- Tests: `tests/test_evaluation_retention.py` (`real_pg`): `@AC-23` (30 sessions, 25 old of which 2 transitions → 23 deleted, 7 kept); `@AC-65` (the 2026-11-02 success survives a run of deferred bars); a departed pair keeps its latest bar; the canonical row decides a two-row bar; outbox (drained 8 d ago deleted, 6 d ago and an old pending row kept); markers older than 30 d deleted, runs/parity kept; 12,000 deletable rows → 3 result blocks (+1 outbox, +1 marker); self-stop after block 1 → `Succeeded` with 7,012 rows left; switch off; malformed epoch permanent. The bulk rows come from a one-consumer `generate_series` helper (C-13: `seed_result` stays the per-row home).
- TDD: red — collection `ImportError: cannot import name 'make_retention_handler' from 'app.jobs.evaluation'` → green: Step 29 gate (`test_evaluation_retention.py` + handler contract) 33 passed; full suite 2603 passed, 93.32%; ruff check + format clean; no `DELETE FROM analysis.evaluation_runs|evaluation_parity`.
- Files modified: `services/xstockstrat-analysis/tests/test_evaluation_retention.py`, `services/xstockstrat-analysis/app/jobs/evaluation.py`
- Deviations: none

### Steps 31+32 — `EvaluationRuns` and `EvaluationEnsure` [done] (unit 31+32)
- `app/engine/evaluation_ensure.py`: `ENSURE_PERIOD_S = 60`, `ENSURE_DB_BUDGET_S = 5` and the five SQL intervals under one comment; `JobSpec` and `run_job` (Lane.HELD) / `close_job` / `aux_job` (Lane.WATCHLIST), subject `GLOBAL_SUBJECT`, run ids from `eval_run_id`/`close_run_id`/`aux_run_id`; `EvaluationRuns(pool, repo)`: `window()` (design § 2 step 1 rows, oldest first, plus the step-2 facts `stage_not_done`, `abandoned`, `outside_window`, `not_closed`), `data_stage_running()`, `open_run`, `enqueue_pass`, `pending` (`UNIVERSE_SQL` minus complete markers), `mark_done` (CAS + close `S#1`, dispatch, retention), `advance` (CAS + 30 min + run job p+1), `next_close_round` (CAS + close round r+1), `enqueue_parity`, `first_bar_at`; each one `bounded_txn(pool, 5)` and every row change enqueues its job on the same transaction (`_enqueue(tx, …)` → `repo.enqueue(…, conn=tx)`). `EvaluationEnsure(repo, runs, settings, *, monotonic)`: `tick()` = steps 0-8 (switch; once per 60 s; the four WARNs and `evaluation parity not written` once per process per session; the data-stage gate blocks only a new run row and a pass advance; the oldest open session gets open/enqueue/pass check via `count_by_run`/pending/done via `list_by_run` + drain/advance; every done session in the window gets the closing rounds (a missing close-job row counts as finished) and the parity enqueue). No pool, no task, no RPC.
- Tests: `tests/test_evaluation_ensure.py`: a local `FakeEvaluationRuns` (one consumer, C-13) that enqueues through the module's `run_job`/`close_job`/`aux_job`, so lanes, keys and run ids are the real ones; 21 unit cases on `virtual_time` + `FakeJobRepo` (pass-1 open with lane 20, aux keys with lane 10, once per 60 s, `@AC-21`, `@AC-42`, the not-done and abandoned WARNs, `@AC-59`, count-not-list, oldest only, pruned pass re-enqueued, `@AC-31`/`@AC-43` ×2, done with/without unevaluated, `@AC-20` drain 750 s once and none without symbol rows, `@AC-41`/`@AC-70`, `@AC-67` ×2, `@AC-71`, parity not written once); 8 `real_pg` cases on the real `EvaluationRuns` + `PipelineJobsRepository` (window rows, pending, step-2 facts, the transaction rule with a raising `enqueue` for `open_run`/`advance`/`mark_done`/`next_close_round`, the committed jobs and lanes, the 30-minute spacing, concurrent CAS, `data_stage_running`).
- Mutation checks (insights 2026-11-28): the advance interval set to `0 minutes` → `test_advance_waits_30_minutes` red; the data-stage gate before `advance` removed → `test_ac59_…` red; both restored.
- TDD: red — collection `ImportError: cannot import name 'evaluation_ensure' from 'app.engine'` → green: Step 31 gate (`test_evaluation_ensure.py` + `test_job_graph_worker.py`) 56 passed; Step 32 gate (`test_job_graph_worker.py` + `test_pipeline_boot.py`) 36 passed; full suite 2632 passed, 93.39%; ruff check + format clean; no `create_pool`/`asyncpg`; `conn=tx` appears once, in the one `_enqueue` helper every row-change method calls on its own transaction.
- Spec choices recorded: "a data-stage run of the last 7 days" (not-done WARN) is `pass_created_at >= now() − 7 days` (the 368 run row has no creation column); `not_closed` is limited to runs whose data stage finished inside the window, so a stale run is not re-reported after every restart.
- Files modified: `services/xstockstrat-analysis/tests/test_evaluation_ensure.py`, `services/xstockstrat-analysis/app/engine/evaluation_ensure.py`
- Deviations: DEV-4 (an unmatched compare-and-set is re-read on the next tick)

## Session 2026-11-30 — sdd-execute (sequential, Steps 25–32)
**Steps this session**: 25+26, 27+28, 29+30, 31+32
**Progress**: 32 done / 39 total
**Stopped at**: Step 33 (end of this fork's scope)
**Next**: /sdd-execute strategy-eval-projection sequential (Steps 33–39)

## Session 2026-11-30 — sdd-execute (sequential, Steps 33–39)

- Tree: `feature/strategy-eval-projection@32bf89c4` (pulled; clean).
- **OPERATOR DECISION 2026-11-30: 374 fix-sector-override-reset is a HARD merge-before-369 dependency (369's evaluation job writes projection rows through apply_sector; merging 369 first would persist default-param rows). 369's integration PR is opened only after 374 merges.** Until 374 lands, parity reports for sector-override strategies may show readiness mismatches; that is the 374 defect, not 369.

### Steps 33+34 — the parity job [done] (unit 33+34)
- `app/jobs/evaluation_parity.py`: the six § 10 constants; pure `readiness_equal` (counts, `formula_unreadable`, leaf `state`/`fn`/`threshold` equal; `lhs_value`/`conviction` `math.isclose(rel_tol=1e-9, abs_tol=0)`), `live_coverage` (the `resolve_universe` rule: allowlist − denied ∪ held∩denied; else held, signal-eligible ∧ snapshot, watchlist ∧ snapshot; watchlist without snapshot or snapshot-only → `undecidable`; the blend strategy → `not_covered`), `classify_transition` (inputs → membership/drain → stamps → aligned match/mismatch or diverged carried/reconverged). `make_parity_handler(settings, *, portfolio, cfg, monotonic, booted_at)`: switch off → `Succeeded`; block 1 reads the S row (exists → `Succeeded`) and the previous report's `booted_at`; then keyset pages of ≤ `PARITY_PAGE` canonical rows (`DISTINCT ON … ORDER BY computed_at, fingerprint`) with the strategy row, the cooldown stamps' session dates in SQL, snapshot membership, `held`, and the same-fingerprint `readiness_cache` rows with the three § 7 comparability conditions evaluated in SQL; one watchlist drain per owner that has a pair whose coverage depends on the watchlist, between blocks, with `owner_metadata(owner)` + one per-attempt `x-trace-id` and `timeout=10`; a `UniverseReadError` → that owner's watchlist-dependent pairs `not_comparable{drain}`; the budget check after each full page sets `truncated`; the last block inserts the row `ON CONFLICT DO NOTHING RETURNING`, and only then the INFO report, ≤ 100 WARN lines per aspect and the counters.
- Spec choices recorded: readiness is compared per legacy row (per rule) for every canonical success or `formula_unreadable` row, whatever the strategy's live flag; a pair with no legacy row adds nothing to readiness. A canonical failure row other than `formula_unreadable`, and a row whose strategy row is gone, add nothing to either aspect. `new_only` (not `active AND live_enabled`, or the blend) is decided before the inputs check. `restarted_since_prev_report` is true when the newest earlier report carries a different `booted_at`; with no earlier report it is false.
- Tests: `tests/test_evaluation_parity.py` (`real_pg` + pure cases): `@AC-18`, `@AC-19`, `@AC-29`, `@AC-55`, `@AC-56` ×2, `@AC-57` ×2, `@AC-66`, `@AC-68` ×2, `@AC-58`; 12 `live_coverage` cases; drain failure; candidates (inactive, blend, uncovered → `new_only`); readiness tolerance (1e-12 match, 1e-6 mismatch); `classify_transition` buckets; boot/restart/truncation (`PARITY_PAGE` 2, budget 0 after the first page); drain metadata (owner, no `x-internal-caller`, one trace); switch off; the counter adds once.
- TDD: red — collection `ImportError: cannot import name 'evaluation_parity' from 'app.jobs'` → green: Step 33 gate (`test_evaluation_parity.py` + handler contract) 56 passed; Step 34 gate (contract + `test_pipeline_boot.py` + `test_config_read_classification.py`) 39 passed; full suite 2665 passed, 93.46%; ruff check + format clean; `owner_metadata` present; the D-3 write grep prints nothing; `check-config-wiring --final` exit 0 (the two pre-existing `readers-disagree` REPORTED lines).
- Files modified: `services/xstockstrat-analysis/tests/test_evaluation_parity.py`, `services/xstockstrat-analysis/app/jobs/evaluation_parity.py`
- Deviations: none

### Steps 35+36 — `StrategyEvalResultsRepository` and the projection branch [done] (unit 35+36)
- `app/repositories/strategy_eval_results.py`: `StrategyEvalResultsRepository(db_pool)` with `latest(user, strategy, symbols, def_fp)` (the design § 6 `DISTINCT ON (symbol)` statement; an empty list returns `{}` without a query; traces decoded from `str`) and `can_arrive(user, symbols, *, now)` (one statement for conditions 2–4: the caller's newest snapshotted session S* no older than the New York date of `now` − 7, computed in Python; the symbol in the caller's or `system`'s universe rows for S*; the run for S* absent or not done and the marker absent or not complete).
- `app/handlers/servicer.py`: `self._eval_results_repo` built after `_readiness_cache_repo`; `EvaluateReadiness` branches after `rule` to `_projection_readiness` (success and `formula_unreadable` rows serve the stored trace of the requested rule at `row.computed_at`; any other failure or no row serves the empty readiness at the branch's own request time; `computed_at = min(served)`); `GetWatchlistReadiness` branches after its `now` (after the `GetWatchlist` read, before the coverage probe) to `_projection_watchlist_readiness` (an unowned binding → UNKNOWN at request time; success → RESOLVED; `formula_unreadable` → RESOLVED with the marker; other failures → UNKNOWN at the row's time; no row → PENDING when the strategy is `active` and `can_arrive` lists the symbol, else UNKNOWN at request time; `can_arrive` runs once and only when some pair has no row; pairs, order, token and page size are the legacy ones). The legacy bodies are unchanged; the branches make no outbound call, enqueue nothing, call no `_kick_*` and write nothing. `ListOpportunities` is not edited.
- Tests: `tests/test_projection_read_path.py` (34): `@AC-15` (legacy never calls the result repository, and still probes coverage and reads bars), `@AC-16` (source of `ListOpportunities`; 2 `self._read_source()` call sites), `@AC-24` ×2, `@AC-17`, `computed_at` minimum + failure rules, PERMISSION_DENIED in both sources, `@AC-25`, `@AC-53`, `@AC-69` ×8 (stale snapshot, inactive, not in universe, the New York 7-day boundary both sides, benchmark-only, no bar record open and done), `@AC-54` ×4, `@AC-51`, `@AC-52`, unowned binding + legacy paging, can-arrive only when needed, `TestReadinessProjectionParity` and `TestWatchlistReadinessProjectionParity` (descriptor equality, `test_guard_has_teeth`, every mapped field populated), and behavioural parity: the `SymbolReadiness` served from an `evaluate_strategy` (Step 20) trace equals the legacy FAST-path rebuild of the same trace, for both rules. Real `StrategiesRepository` and `StrategyEvalResultsRepository` over `evaluation_pg`; request time pinned by replacing `servicer.datetime`.
- TDD: red — collection `ModuleNotFoundError: No module named 'app.repositories.strategy_eval_results'` → green: the Step 35 + 36 gate union (`test_projection_read_path.py`, `test_watchlist_readiness.py`, `test_readiness.py`, `test_readiness_cache.py`, `test_unreadable_formula.py`, `test_analysis_servicer.py`, `test_per_symbol_isolation.py`, `test_owner_header_guard.py`) 579 passed; full suite 2699 passed, 93.55%; ruff check + format clean; `grep -c "_read_source()"` = 2.
- Files modified: `services/xstockstrat-analysis/tests/test_projection_read_path.py`, `services/xstockstrat-analysis/app/repositories/strategy_eval_results.py`, `services/xstockstrat-analysis/app/handlers/servicer.py`
- Deviations: none

### Steps 37+38 — registry and startup wiring [done] (unit 37+38)
- `app/jobs/__init__.py`: `build_registry(settings, *, marketdata, portfolio, ingest, indicators, cfg)`; with `marketdata`, `portfolio`, `indicators` and `cfg` all given it registers the seven evaluation kinds (`evaluation.run` → `evaluation.shard` → `evaluation.symbol` as child kinds; the symbol job from `make_symbol_handler(settings, marketdata=, indicators=, cfg=)`, the parity job from `make_parity_handler(settings, portfolio=, cfg=)`), else none of them; the data-stage registration and `validate()` (last) unchanged. The evaluation module is imported as a module, so its `SHARD_KIND`/`SYMBOL_KIND` never shadow the data stage's.
- `app/main.py`, inside the pipeline block: `registry = build_registry(…, indicators=servicer._indicators, cfg=cfg_watcher)`; `evaluation_ensure = EvaluationEnsure(pipeline_repo, EvaluationRuns(db_pool, pipeline_repo), pipeline_settings)`; `ensures` is `(data_stage_ensure.tick, evaluation_ensure.tick)` when `evaluation.RUN_KIND in registry.kinds()`, else the data stage's alone. No `spawn(`, pool, channel or environment variable is added (`spawn(` count 11 before and after; no `evaluation` in `docker-compose.yml` or `.do/app*.yaml`).
- Tests: `tests/test_evaluation_end_to_end.py` (`real_pg`, a real `PipelineJobsRepository`, `JobGraphWorker` and `EvaluationEnsure`): the registry with and without `indicators`/`cfg` (368 kinds unaffected); `@AC-1` (exactly one `evaluation.symbol` job per symbol, epoch `2026-11-27#1`, run id `evaluation:2026-11-27#1`, every job `succeeded`; the run done and closed, every outbox row suppressed, close/dispatch/retention/parity jobs ran, one parity row); `@AC-22` (12 entry transitions; recording notify and ledger stubs see no call; none of the seven factory signatures takes `notify`/`ledger`); `@AC-21` (switch off: no `evaluation.*` job, run, result, outbox or parity row); agreement with `real_live_loop` on final bars (same in-position state and the same last-bar `entry`). `tests/test_evaluation_imports.py`: the 13 seam names are callable and `UNREADABLE_FORMULA_CODES` is a non-empty tuple. `tests/test_owner_header_guard.py`: the symbol job (marketdata carries `system` + one `_SYSTEM_GRANTS` caller; indicators carry the real owner only; `system`- and empty-owned strategies issue no call) and the parity job (each watchlist drain carries the owner and no `x-internal-caller`). `tests/test_pipeline_boot.py`: both ensures, `EvaluationEnsure(pipeline_repo, EvaluationRuns(db_pool, pipeline_repo), …)`, the `indicators`/`cfg` keywords, and `evaluation_ensure.py` added to the durable-scheduler disjointness list.
- TDD: red — `TypeError: build_registry() got an unexpected keyword argument 'indicators'` (5 cases) and the boot assertion → green: the Step 37 + 38 gate union (`test_evaluation_end_to_end.py`, `test_evaluation_imports.py`, `test_owner_header_guard.py`, `test_pipeline_boot.py`, `test_supervision.py`, `test_job_handler_contract.py`, `test_retention_prune_job.py`) 97 passed; full suite 2720 passed, 93.50%; ruff check + format clean; `check-config-wiring --final` exit 0 (the two pre-existing REPORTED lines); `check-context-map` OK.
- Files modified: `services/xstockstrat-analysis/tests/test_evaluation_end_to_end.py`, `services/xstockstrat-analysis/tests/test_evaluation_imports.py`, `services/xstockstrat-analysis/tests/test_owner_header_guard.py`, `services/xstockstrat-analysis/tests/test_pipeline_boot.py`, `services/xstockstrat-analysis/app/jobs/__init__.py`, `services/xstockstrat-analysis/app/main.py`
- Deviations: none

### Step 39 — docs: the evaluation page, the service docs and the program plan [done]
- `services/xstockstrat-analysis/docs/evaluation.md` (new, present tense from design.md): what runs and when (passes, the seven kinds with keys, run ids and lanes, the ensure, the pass budget), U(S) and what gets no row, the result row/key/canonical row/state/failure kinds, the outbox and the dispatcher, the two keys with the kill switch's mid-run effect and the four `projection` differences, the read rules (RESOLVED/PENDING/UNKNOWN and the can-arrive conditions), the parity report (counts, reach, what it can and cannot prove, named causes), every INFO/WARN/ERROR line of design § 11 with meaning and action, the nine instruments, retention and growth, the fixed invariants table, the O-1 sandbox measurement gate (procedure, metrics, ≥ 50 runs, the two `context.md` line prefixes, what to watch), the rollback order, the accepted risks and the seam for features 4 and 5.
- `docs/pipeline-jobs.md` § What to watch: the dead-tuple gauge and the evaluation kinds → `evaluation.md`. Analysis `CLAUDE.md`: `### Strategy evaluation (feature 369)` after the data-stage section and one Observability bullet (the nine instruments and the load-bearing lines); the `projection.read_source` row drops "written in Step 39" now that the file exists (closes DEV-1). Marketdata `CLAUDE.md`: one sentence at the `GetBars` paragraph and one at the classification row for `stored_only`. Program plan: line 55 states the grain as built (one job per symbol and closed bar, every snapshotted user's active strategies); the feature 3 row states that the two readiness RPCs gain a projection source behind a switch that stays on `legacy` and that `ListOpportunities` moves in feature 4.
- Verification: `check-context-map.py` OK; `check-config-wiring.mjs --doc-check` exit 0; `check-otel-produced-signals.py` exit 0; `evaluation.md` named in analysis `CLAUDE.md` and `pipeline-jobs.md`; `stored_only` in marketdata `CLAUDE.md` (2 lines); `per symbol` in the program plan.
- TDD: N/A (docs)
- Files modified: `services/xstockstrat-analysis/docs/evaluation.md`, `services/xstockstrat-analysis/docs/pipeline-jobs.md`, `services/xstockstrat-analysis/CLAUDE.md`, `services/xstockstrat-marketdata/CLAUDE.md`, `docs/roadmap/program-job-graph-analysis-pipeline.md`
- Deviations: the program-plan edit at the feature 3 row lands on line 83 of the table as specced; the line-55 bullet now reads "per symbol and closed bar" (the spec's `grep -n "per symbol"` matches it).

## O-1 record — sandbox measurement (orchestrator via Grafana Cloud MCP, 2026-11-30)

### O-1 sandbox measurements (Grafana Cloud `grafanacloud-prom`, 7d window ending 2026-11-30T04:00Z, staging)

Source: `indicators_sandbox_duration_seconds_*` and `indicators_sandbox_queue_wait_seconds_*`, `sum by (host_provider)`, `increase(...[7d])`.

| Host | Runs (7d) | duration p50 | duration p95 | queue_wait p50 | queue_wait p95 | duration mean | queue_wait mean |
|---|---|---|---|---|---|---|---|
| digitalocean | 10,310 | 4.66 s | 9.46 s | 2.59 s | 4.91 s | 3.95 s | 0.367 s |
| homelab | 12,656 | 2.50 s | 4.75 s | 2.50 s | 4.75 s | 0.650 s | 0.0003 s |

Resolution caveat: both histograms use the OTel default boundaries (0, 5, 10, 25, ... read as seconds), so p50/p95 are
linear interpolations inside one bucket, not observed values. Observed bucket facts: homelab 100% of runs and of
waits ≤ 5 s; digitalocean 53.7% of runs ≤ 5 s and 100% ≤ 10 s, 96.6% of waits ≤ 5 s. The means (sum ÷ count)
are exact.

- sandbox measurement — DigitalOcean: 10,310 runs (7 d, staging); indicators.sandbox.duration p50 4.66 s, p95 9.46 s; indicators.sandbox.queue_wait p50 2.59 s, p95 4.91 s; exact means 3.95 s / 0.367 s. Percentiles are in-bucket interpolations (OTel default boundaries 0, 5, 10, …): 53.7% of runs ≤ 5 s, 100% ≤ 10 s; 96.6% of waits ≤ 5 s.
- sandbox measurement — homelab: 12,656 runs (7 d, staging); indicators.sandbox.duration p50 2.50 s, p95 4.75 s; indicators.sandbox.queue_wait p50 2.50 s, p95 4.75 s; exact means 0.650 s / 0.0003 s. Percentiles are in-bucket interpolations (OTel default boundaries 0, 5, 10, …): 100% of runs and of waits ≤ 5 s.

## Finalisation 2026-11-30

- `node scripts/check-config-wiring.mjs --final`: exit 0; output ends with the two pre-existing REPORTED lines (`fundsignal_loop.py:marketdata/fundamentals.provider:readers-disagree`, `trading.go:platform/trading_state:readers-disagree`), not caused by this feature.
- `status.md` → `code-completed`; `feature.md` status-history row added; implementation-spec header `**Status**` → `complete`.
- Final readiness: analysis `pytest --cov=app --cov-fail-under=40` 2720 passed, 93.50%; `ruff check` + `ruff format --check` clean; marketdata `GOWORK=off go test ./...` exit 0 (18 packages ok), `golangci-lint run ./...` 0 issues; config `pnpm test` (tsc + node --test) 478/478 pass.
- O-1 launch-gate grep (Step 39's documented `grep -c` over this file): 2 — one line per host, above.
- Not done here by instruction: the integration PR, the C-16 promotion, defect-report closing (the orchestrator does those with the operator after 374 merges).

## Session 2026-11-30T — sdd-execute (sequential, Steps 33–39)
**Steps this session**: 33+34, 35+36, 37+38, 39
**Progress**: 39 done / 39 total
**Stopped at**: all complete (integration PR deferred: hard dependency on 374, O-1 gate)
**Next**: after 374 merges — merge `main-dev` into `feature/strategy-eval-projection`, C-16 promotion, defect closing, then the integration PR (`/sdd-execute strategy-eval-projection` ALL-DONE path)

## Session 2026-11-30 — integration PR preparation (C-16, merge order)

- Merged `origin/main-dev` (now carrying 374 #1653 and 375 #1654, `3a6695f0`) into `feature/strategy-eval-projection`: no conflicts; ledger-guard clean. Full verification re-run before the PR (results in the PR body).
- **OPERATOR DECISION 2026-11-30 (C-16 promotion): "Approve as planned"** — 71 scenarios promoted NEW with `@feature-369`: 69 → `services/xstockstrat-analysis/acceptance/strategy-eval-projection.feature` (with the Feature Background); AC-44 (outline) and AC-45 → `services/xstockstrat-marketdata/acceptance/strategy-eval-projection.feature` (no Background). 0 DUP, 0 OVERLAP, 0 CONFLICT; no CHANGE to an existing scenario (design.md § Business Rules Touched).
- **OPERATOR DECISION 2026-11-30 (EXTEND rows): "Add all 5"** — each a new `@regression @feature-369` scenario placed directly after its target; no existing scenario text changed. Each claim verified against the shipped code first:
  1. after `@FR-2 @feature-367` (analysis `pipeline-job-graph.feature`), extends `@AC-4 @feature-259`: no new boot task or loop name — `app/main.py` `spawn(` set unchanged; evaluation kinds run on the worker; the ensure is an `ensures` hook.
  2. after `@FR-8 @feature-367` (same file), extends `@AC-2 @AC-3 @AC-18 @feature-337`: the eight `analysis.evaluation.*` instruments and `analysis.pipeline.dead_tuple_ratio` carry host.provider — stamped on every datapoint by `telemetry._with_host_provider`.
  3. after `@FR-9 @feature-367` (config `pipeline-job-graph.feature`), extends `@AC-14 @feature-295`: `pipeline.evaluation_enabled` bool true and `projection.read_source` string legacy seeded in both environments, relative — config migration `063`.
  4. after `@AC-3 @feature-308` (`fix-analysis-per-symbol-isolation.feature`), extends `@AC-1 @feature-245`: per-strategy and per-user isolation inside a symbol job — 369 `@AC-5`, `@AC-47`.
  5. after `@AC-7 @feature-356` (`fix-analysis-held-position-drains.feature`): the held lane comes from 368's snapshot, which drains through the same `_drain_positions_paged`; a failed drain leaves the owner not snapshotted and unevaluated (369 `@AC-63`), never "holding nothing".
- **OPERATOR DECISION 2026-11-30 (defect reports): "None to close"** — the sector-override report stays `triaged → feature:374`.
- Merge order: the 369 ← 368 and 369 ← 374 rows set Resolved `Yes` (both merged and launched).
- O-1 launch gate: measurements recorded above (Steps 33–39 session); grep check prints 2.

## Note 2026-11-30 — feature 380 (fix-histogram-buckets-wrong)

- **OPERATOR DECISION 2026-11-30: "re-measure after 380 deploys".** The O-1 sandbox measurements above were taken on the millisecond-scale default buckets of `indicators.sandbox.duration` / `indicators.sandbox.queue_wait`, so their p50/p95 are interpolations. O-1 must be re-taken over a sample window that starts after feature 380 is deployed, before 369 is promoted to production.
- Feature 380 also realigns `analysis.evaluation.formula_call.duration` from `[0.05 … 30]` to the analysis `DURATION_BUCKETS_S`, so the shadow comparison against `indicators.sandbox.duration` uses the same edges. `analysis.evaluation.run_drain` keeps its hour-scale buckets.

## Session 2026-11-30 (CI: feature status automation)

- Promotion PR #1657 merged to main
- Feature promoted and committed: 9ac340dc863dfac94df6e956f0390c1046dfcdf0
- Status updated: `code-completed` → `launched`
- Launched date: 2026-11-30
