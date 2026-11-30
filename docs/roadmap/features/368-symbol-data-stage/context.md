# Context: symbol-data-stage

**Feature**: `docs/roadmap/features/368-symbol-data-stage/feature.md`
**Product Spec**: `docs/roadmap/features/368-symbol-data-stage/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/368-symbol-data-stage/implementation-spec.md`

---

## Session 2026-11-28T04:30Z — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from user story.
- Program context: `docs/roadmap/program-job-graph-analysis-pipeline.md`. This is feature 2 of 9.
  Prerequisite 367 `pipeline-job-graph` is on `main-dev` (`bc497728`, `code-completed`).
- Tree: ccr-d10c1761-fxpr1d ≡ origin/main-dev@bc497728 (0 ahead, 0 behind at story time).
- Operator decisions that bind this feature (program plan): D-1, D-2, D-6, D-11, D-13.
- **OPERATOR DECISION (fundamentals scope): "Also make EDGAR primary"** — FR-7. Rejected:
  staleness refresh on whatever provider is configured; deferring fundamentals to program feature 6.
- **OPERATOR DECISION (activation): "On by default"** — `analysis.pipeline.data_stage_enabled`
  defaults to `true` (FR-11).
- **OPERATOR DECISION (consumer surface): "None, internal only"** — C-14 box "None"; the
  user-facing view is deferred to the named follow-up `pipeline-cutover`.
- **OPERATOR DECISION (sequencing): "Stories now, then design 2 before 3"** — both stories are
  written and reviewed first; this feature is designed and specced before 369
  `strategy-eval-projection`, which is designed against this feature's approved seam. Full debate
  mode for both.
- Author inferences, not operator statements (to be tested at `/sdd-review` and `/sdd-design`):
  - "EDGAR primary" is read as changing the default of `marketdata.fundamentals.snapshot_source`
    from `vendor` to `edgar`, with the existing vendor fallback for non-filers.
  - The data job is per symbol across users, not per (user, symbol), per the program row.
  - The lane of a symbol is `held` if any user holds it.
  - Fundamentals staleness uses marketdata's existing freshness window (`edgar.cache_ttl_hours`,
    24); no new staleness key.
- Recon facts recorded for the design (unverified digests, re-ground in Phase 0):
  - No Python trading calendar; Go only (`packages/proto/marketsession`).
  - Backfill RPCs are on ingest; hole detection and `GetDataCoverage` are on marketdata.
  - 367 has no generic periodic-job API and no verdict enum.
  - Owner-level universe drains are duplicated in `live_loop.py` and `servicer.py`.
- Known traps from the ledger: feature 129 literal-key audit on a provider change; the feature-100
  bool zero-value trap; fix-python-loop-supervision (a transient allow-list misused as a classifier).

## Session 2026-11-28T04:50Z — sdd-review product-spec (FAIL, round 1)

- Tree: ccr-d10c1761-fxpr1d@ad8df6ef = origin/main-dev@bc497728 plus one docs-only commit.
  Deviation from `docs/sdd/tree-freshness.md`: the tree was not switched to `main-dev`, because
  the feature directory exists only on the harness branch until its docs PR merges.
- Overlap: CLEAN. Analysis `032` and config `062` are free. Feature 320 only records
  `snapshot_source` in a verification step. Recommended merge-order row: 368 after 367.
- Criteria: FAIL on criterion 6 (marketdata key had no reader `path:symbol`; stored forms not
  stated) and criterion 8 (`@AC-19` Then was an implementation step). No Floor breach.
- Fact found by the review and confirmed live through the agent `get_config` tool: both staging
  deployments (DigitalOcean, homelab) hold `fundamentals.snapshot_source` = `edgar`; migration 030
  seeded `vendor` and the repo inventory shows production still on it.
- **OPERATOR DECISION (EDGAR rows): "Default only, I flip production"** — FR-7 changes the code
  default and the seeded `default_value` only. No stored `value_data` is changed. Rejected:
  migrating `vendor` rows to `edgar`.
- **OPERATOR OVERRIDE: "I override the design rounds cap. Getting a sound high quality design is
  more important."** — the 5-round hard cap of `/sdd-design` does not apply to this feature. The
  no-progress detector and the approval gate still apply.
- Fixed after the review: FR-1 cap removed (sizing moved to Design Constraints); FR-3 window made a
  design output; FR-5 covers `SKIPPED` (author inference: same `no_vendor_data` verdict) and drops
  the waiting-job clause (owned by 369); FR-7 rewritten; config section states stored keys and both
  readers; proto box ticked "undecided, additive only"; migration run order stated; `@AC-8`,
  `@AC-10`, `@AC-13`, `@AC-19` reworded (IDs unchanged); `@AC-21` to `@AC-23` added.

## Session 2026-11-28T05:05Z — sdd-review product-spec (round 2)

- Product spec approved. Status: draft → spec-ready.
- Warnings: advisory scenario wording and accessor naming, fixed in the spec after the verdict.
- Overlap findings: none (round-1 scan reused; only this program's two feature directories changed).
- Recommended design depth: full (DB migration, 5 affected services, changed default on a shared key).
- Pending operator confirmation (shared file, not yet written): a `merge-order.md` row
  `symbol-data-stage` (368) after `pipeline-job-graph` (367).

## Session 2026-11-28T05:40Z — sdd-design (in progress)

- Phase 0 Recon: wrote recon.md (services: analysis, marketdata, ingest, portfolio, config). Tree:
  ccr-d10c1761-fxpr1d@f3183664 = origin/main-dev@bc497728 + docs-only commits (same deviation from
  `docs/sdd/tree-freshness.md` as the review: the feature directory exists only on the harness branch).
- Mode: full; round cap lifted (operator override above).
- Recon findings that reach the product spec, to be settled in the debate and put to the operator:
  - No cross-user positions or signals read and no system-callable user list; the only background
    owner list is `analysis.strategies` (FR-1 says "every user").
  - A parent blocked by a child verdict never runs again, so it cannot write the `no_vendor_data`
    coverage record (FR-5, FR-8 vs 367 `@AC-9`).
  - Ingest outcomes `INCOMPLETE`, `FAILED`, `CANCELED` have no mapping in FR-5.
  - No identity lets a job with no end user call ingest `TriggerBackfill`; a grant would change
    343 `@AC-15` (C-16 CHANGE, operator sign-off).
  - On the EDGAR axis a fundamentals read never fetches new filings; FR-6 needs a mechanism.
  - Twelve durable marketdata scenarios (255, 340, 254) rely on the `vendor` default without naming
    the key (FR-7, C-16).
  - No RPC exposes the trading calendar; closures after 2025-01-09 and early closes are not modelled.

## Session 2026-11-28T06:20Z — sdd-design round 1

- Round 1 run (proposer, adversary, synthesis). Register: 8 decisions, 5 rejected alternatives, 18
  objections (9 blocking), no petitions. No Floor breach. No certain C-16 regression; at risk: the
  feature 356 drain scenarios (O-16).
- Settled skeleton: universe job → data job per symbol → at most one backfill child; the data job
  alone decides the verdict (D-1, D-2); additive marketdata RPC for the last closed session (D-4).
- Approval is not selectable after round 1 (full mode). Product-level forks go to the operator at
  this gate: users without strategies, system-scope signals, run timing, backfill path, interior
  vendor holes, new-filings refresh, and the C-16 CHANGE for twelve vendor-default scenarios.

## Session 2026-11-28T06:40Z — sdd-design gate after round 1

- **OPERATOR DECISION (backfill path): "Call marketdata BackfillBars directly"** — D-9. The backfill
  child calls marketdata synchronously; ingest is out of the bar path. Rejected: self-serve under an
  owner's identity (R-6); a system grant in ingest (R-7).
- **OPERATOR DECISION (vendor holes): "Covered once the vendor confirmed the hole"** — D-10. Amends
  FR-3 and FR-5; the exact spec text is still to be shown to the operator before it is applied.
- **OPERATOR DECISION (run timing): "After the close, with a final-bar refetch"** — D-11. New
  config key for the delay (proposed default 30 minutes). Rejected: after New York midnight (R-8).
- **OPERATOR DECISION (new filings): "Also fetch new filings"** — D-12. Widens FR-6; adds a
  fundamentals backfill path to this feature. Rejected: re-derive only (R-12).
- **OPERATOR DECISION (users): "Strategy owners only"** — D-13. Narrows FR-1's "every user".
- **OPERATOR DECISION (system signals): "Include them"** — D-14.
- **OPERATOR SIGN-OFF (C-16 CHANGE): "Yes, pin them to vendor"** — D-15. Twelve promoted marketdata
  scenarios (255 `@AC-1,2,3,5,6,9`; 340 `@AC-2,4`; 254 `@AC-1,2,5,7`) gain an explicit Given
  `snapshot_source is "vendor"`; outcomes unchanged.
- **OPERATOR DECISION (gate): "Run rounds until sound"** — standing choice of *Run another round*
  while rounds make progress, each with a different lens; return at the approval gate or when a
  round needs a product decision or a spec change. The approval gate itself is never skipped.
- Pending: product-spec.md and acceptance.feature amendments for D-9 to D-14 (FR-1, FR-3, FR-4,
  FR-5, FR-6, Affected Services, Config Key Changes). To be drafted when the design converges and
  shown to the operator as exact text before being applied.

## Session 2026-11-28T07:30Z — sdd-design round 2

- Round 2 run (lens: code-claim verification and a failure/timing walk). Register: +13 decisions
  (D-16 to D-28), +1 rejected (R-13), 9 objections closed, 12 raised (O-19 to O-30; O-19 raised and
  closed in the round), 2 petitions pending the operator (P-1 on D-1, P-2 on D-9). No Floor breach.
  No un-petitioned register violation.
- Open after the round: O-1 (drift measurement), O-4 (pending P-1), O-7 (non-filer cost), O-18
  (seam: run-done query), O-20 to O-30.
- Needs the operator: P-1, P-2, the meaning of the fundamentals state (O-22), and whether the
  730-day window is a fixed invariant (O-24).

## Session 2026-11-28T07:50Z — sdd-design gate after round 2

- **OPERATOR REOPEN P-1 (D-1): "shards of 500"** — D-29. Universe job → shards of at most 500 →
  data jobs. Rejected: one level with a 10,000-symbol hard limit (R-15).
- **OPERATOR REOPEN P-2 (D-9, child clause): "fetch inline"** — D-30. The data job calls marketdata
  `BackfillBars` itself; no fetch child. Rejected: a child under every data job (R-14).
- **OPERATOR DECISION (fundamentals state): "Stored filings"** — D-31. The stage never calls the
  snapshot RPC; `@AC-12` is to be amended. Rejected: the served snapshot (R-16).
- **OPERATOR SIGN-OFF (window): "Fixed 730 days"** — D-32, a fixed invariant. Rejected: following
  `analysis.backtest.max_range_days` (R-17).
- Author call, not an operator statement (D-22): only the current last closed session gets a run;
  a missed session is not run later and its bars are filled by the next run. To be confirmed at
  the approval gate.
- Standing gate choice still applies: run further rounds while they make progress.

## Session 2026-11-28T08:40Z — sdd-design round 3

- Round 3 run on the consolidated design (lenses: spec author, test writer, operator on a bad day,
  numeric sweep). Register: +8 decisions (D-33 to D-40), 7 objections closed, 8 raised (O-31 to
  O-38). No Floor breach, no register violation, no C-16 regression.
- Open: O-7/O-36 (ledger volume sign-off), O-20, O-21 (fundamentals values, pending sign-off),
  O-28 (finality is unmeasured at runtime), O-31 (run gate must be fixed per run), O-32 (outage
  loses the session), O-33 (a daily-failing symbol blocks the run every day), O-34 (fundamentals
  checks bunch), O-35, O-37, O-38.
- Needs the operator before round 4: outage recovery (O-32), the failing-symbol policy (O-33,
  touches `@AC-10`), ledger volume (O-36), fundamentals cadence values (O-20, O-21, O-34).

## Session 2026-11-28T09:00Z — sdd-design gate after round 3

- **OPERATOR DECISION (outage): "Automatic retry passes"** — D-41. Rejected: manual requeue only (R-18).
- **OPERATOR DECISION (failing symbol): "Record 'fetch_failed', job succeeds"** — D-42. Third bar
  verdict; amends FR-5 and `@AC-10` (exact text still to be shown). Rejected: dead-letter (R-19).
- **OPERATOR DECISION (ledger volume): "Suppress for stage calls"** — D-43. Marketdata gains a
  behaviour change in this feature; the mechanism is a design output. Rejected: accept the events (R-20).
- **OPERATOR SIGN-OFF (filings cadence): "Sign as proposed"** — D-44. Fixed invariants 190 / 105 /
  7 / 28 days and a per-symbol weekday spread. Rejected: config keys (R-21).
- Open for round 4: O-28 (finality unmeasured at runtime), O-31, O-32 (mechanism for D-41), O-33
  (mechanism for D-42), O-35, O-37, O-38.

## Session 2026-11-28T10:10Z — sdd-design round 4

- Round 4 run on the revised consolidated design (lenses: run state machine, concurrent writers,
  ledger-suppression mechanism, scope). Adversary verdict: approvable with text fixes plus one
  mechanism choice. Register: +10 decisions (D-45 to D-54), 6 objections closed, 4 raised (O-39 to
  O-42), 2 petitions pending the operator (P-3 on D-16, P-4 on D-38). No Floor breach, no C-16
  regression. Scope check against the fix-ingest-seeded-config-keys ledger rule: every widening was
  an explicit operator decision at a gate.
- Open: O-28 (operator waiver), O-39 (slow-outage bound: mechanism choice), O-40, O-41, O-42 (text).

## Session 2026-11-28T10:30Z — sdd-design gate after round 4

- **OPERATOR DECISION (slow outage): "Per-pass time budget"** — D-55. Rejected: an in-memory
  breaker (R-22); no bound (R-23).
- **OPERATOR REOPEN P-3 (D-16): "session-S fetch first"** — D-56.
- **OPERATOR REOPEN P-4 (D-38): "done_at on the run row"** — D-57.
- **OPERATOR DECISION (finality risk O-28): "Require an automated check"** — D-58. The manual
  comparison alone is rejected (R-24). O-28 stays open until the check is designed; it adds a job
  kind, a comparison store and an alert path to this feature.
- Open for round 5: O-28 (design of the automated check), O-40, O-41, O-42 (text).

## Session 2026-11-28T11:20Z — sdd-design round 5 and its gate

- Round 5 run on the final consolidated design (lenses: register-diff audit, the automated finality
  check, the pass budget, a last spec-author pass). Adversary verdict: sound, approvable with text
  fixes; no further design round. Register: D-59 to D-62 settled in the round, R-25 locked, O-40 and
  O-41 closed. No Floor breach, no C-16 regression, no rejected alternative reintroduced.
- **OPERATOR DECISION (drift alert): "Metric + documented Grafana rule"** — D-63. Rejected: an
  untargeted notify alert (R-26); an alert targeted at each admin (R-27).
- **OPERATOR SIGN-OFF (finality constants): "Sign as fixed invariants"** — D-64.
- **OPERATOR DECISION (requeue rule): "Accept"** — D-65.
- Correction of record: the round-5 proposal said the operator had asked for an "admins only"
  alert. The operator's words on D-58 were "Require an automated check"; the audience was decided
  only now (D-63).
- All 42 objections are closed. Next: write design.md from the register with the round-5 text
  fixes, show the operator the exact spec amendments, then the approval gate.

## Session 2026-11-28T12:10Z — sdd-design, design.md written (approval pending)

- design.md written from the register with the round-5 text fixes, then checked on disk by a
  verification pass: register-diff clean, all 14 text fixes present, 17 text defects found (8
  major, none a Floor breach) and applied.
- Proposed amendments written to product-spec.md (FR-1 to FR-14) and acceptance.feature
  (`@AC-1` to `@AC-66`, `@AC-49` unused; 16 existing scenarios amended, 42 added). They are
  proposed text until the operator approves the design; the pre-amendment versions are in git
  (commit `ce488d6d` and earlier).
- Author addition, not an operator statement: retry passes, the pass budget and run completion are
  stated as a new FR-14 rather than folded into FR-5 and FR-10.
- Still to confirm at the approval gate: the implementation constants as one sign-off item
  (design.md § 12); D-22's rule that a missed session gets no run; the `merge-order.md` rows
  (368 after 367, 369 after 368).

## Session 2026-11-28T12:40Z — sdd-design (approved)

- **OPERATOR DECISION (design gate): "Approve design"** after round 5 and the on-disk verification.
- **OPERATOR SIGN-OFF (implementation constants): "Sign as fixed invariants"** — D-66.
- **OPERATOR DECISION (missed session): "Confirm: no catch-up run"** — D-67. Rejected: running
  missed sessions on recovery (R-28).
- **OPERATOR DECISION (merge order): "Add both rows"** — `docs/roadmap/features/merge-order.md`
  gains "368 after 367" and "369 after 368".
- Phase 0 Recon: wrote recon.md (services: analysis, marketdata, ingest, portfolio, config; key
  reuse patterns: the `_ensure_prune` shape, `GetDataCoverage` gaps, the 061 seed shape).
- Phase 1 Grilling: 5 rounds (full). Chosen approach: a run row per session with up to 4 passes of
  universe job → shards of 500 → one data job per symbol; the data job fetches the session bar and
  unconfirmed history through marketdata `BackfillBars` and writes holes, coverage and the bar
  record in one transaction; filings on a per-symbol schedule; a next-morning finality check on a
  sample of 50. Rejected: ingest in the bar path, a fetch child, an outage breaker, a notify alert,
  a Python calendar (28 locked alternatives in debate.md).
- Constitution rules touched: C-03, C-04, C-05, C-07, C-08, C-09, C-10, C-11, C-13, C-14, C-15,
  C-16, C-18, P-01 to P-06, F-01, F-04, F-06, F-07, F-11. Floor breaches: none in any round.
- C-16: one signed CHANGE (twelve marketdata scenarios pinned to `vendor`, D-15).
- Product spec and acceptance scenarios amended as shown to the operator at the gate: FR-1 to
  FR-14; `@AC-1` to `@AC-66` (`@AC-49` unused). Affected services are now analysis, marketdata and
  config; ingest and portfolio are read without code change.
- Status: spec-ready → design-approved.

### Open Threads (from design.md Open Risks)

- Vendor finality is measured on a daily sample, not proven — staging verification step.
- The Grafana drift rule must be created at launch — docs step and launch checklist.
- Throughput ceiling on the slowest vendor plan; shared vendor budget — measured in 369's shadow run.
- `BackfillFundamentals` duration unmeasured — staging verification step.
- Deploy order: marketdata before analysis, or captured bars are NULL — spec must state it.
- Missed session, abandoned run, missed finality check — 369's design must tolerate them.

## Session 2026-11-28T09:30Z — sdd-spec

- Generated implementation-spec.md with 30 steps. Status → implementation-ready. Timestamp is the
  system clock at write time.
- Tree: ccr-d10c1761-fxpr1d@b37b95de = origin/main-dev@bc497728 plus docs-only commits.
  `origin/main-dev` is one docs-only commit ahead (`df9532c8`); it was not merged. Same deviation
  from `docs/sdd/tree-freshness.md` as the earlier phases (the feature directory exists only on the
  harness branch). No source file differs from `origin/main-dev`.
- Discovery was done inline (no `codebase-discovery` subagents): recon.md's map was reused and only
  what it did not cover was searched.
- Step order: proto (1-2), marketdata (3-9), config and reader (10-12), analysis `032` (13), seams
  (14-17), job kinds (18-25), ensure (26-27), wiring (28-29), docs (30). Three atomic units:
  Steps 1+2, Steps 7+8, Steps 10+11+12.
- Key codebase findings:
  - Next numbers: config `062` (`061_analysis_pipeline_keys` is the latest), analysis `032`
    (`031_pipeline_job_graph` is the latest).
  - `scripts/migration-rerun.py:1114` hard-codes the analysis tip `31`; Step 13 changes it.
  - `tests/test_config_read_classification.py:62-66` (`FR3_KEYS`) and
    `tests/test_config_zero_clamps.py:70-74` (`AC6_ROWS`) must gain
    `pipeline.data_stage_delay_minutes` (Step 12).
  - The marketdata `BackfillBars` handler wraps every service error as `Internal`
    (`internal/handler/marketdata_handler.go:124-127`), so the `return_bars` 7-day cap is checked in
    the handler beside `symbols required` (spec decision S-6).
  - Probe, reverted: flipping `snapshotSource()`'s default alone panics the `internal/service` test
    package at `TestFundamentals_ProviderFollowsLiveConfig_AC7`; the code flip and the test pins are
    one unit. The shared builder to pin is `enabledCfg` (`marketdata_service_test.go:340`, 32 call
    sites).
  - Probe, reverted: flipping only the stored `default_value` of `fundamentals.snapshot_source` in
    `scripts/config-wiring-stored.json` keeps `check-config-wiring.mjs --final` at exit 0, so the
    code default (Step 7) and the seeded default (Step 10) may land in separate commits.
  - `FakeJobRepo` has no `list_by_run`; `BoundedTxn` has no `executemany`; the handler contract
    forbids `db_pool` names and an `asyncio.timeout` around a `.db(` block in `app/jobs/`.
  - No descriptor-parity guard covers `Bar`, `BackfillBarsRequest` or `BackfillBarsResponse`.
  - `buf` is not installed in this sandbox; `xstockstrat-config` has no `node_modules`.
- Spec-time decisions (implementation-spec.md § Spec-time decisions, S-1 to S-12), each open to
  challenge at `/sdd-review impl-spec`: kind names and key helpers live in
  `app/jobs/data_stage.py`; a `DataStageRuns` class holds the run-row statements so the ensure can
  be tested on a virtual clock; `GetLastClosedSession` with no `as_of` uses the server time; a woken
  universe or shard job returns `Succeeded`; `timeout` is passed to a stub only when set.
- Open points for the operator (not decided):
  - O-1: the stored description of `fundamentals.snapshot_source` will still say "fail-safe to
    vendor" after the code default changes. Default in the spec: leave it (design § 13 changes
    `default_value` only).
  - O-2: `feature/symbol-data-stage` does not exist on `origin` yet; the proto verification
    compares against it.
- Launch checklist items that are not steps: the 3-session staging verification (design § 9.7) and
  creating the Grafana drift rule.

## Session 2026-11-28T13:40Z — sdd-review impl-spec (advisory, round 1)

- Result: 10 failures (one defect repeated), 14 warnings (advisory — did not block). No Floor risk.
  Citations sampled in every step resolved; every new file is marked as created.
- Unresolved ✗ / ⚠ carried into execution:
  - Steps 3, 5, 14, 16, 18, 20, 22, 24, 26, 28: each service step precedes its test step with no
    `**Lands with**`, so the test's RED cannot be captured (P-06, C-08; ledger 2026-11-04
    enforce-config-key-wiring) — [x] addressed by `/sdd-spec` revision 2
  - Step 22 (data job, 12 instruction items) and Step 23 (about 40 cases) are too large for one
    unit; Step 18 combines universe job, shard job, retention and the snapshot writer (C-18) — [x] addressed by `/sdd-spec` revision 2
  - Step 8: Files omit the sibling marketdata test files that use `enabledCfg` / `fakeCfg`
    (`backfill_outcome_test.go`, `bar_hold_test.go`, `bars_miss_test.go`, `etf_flags_test.go`) (F-08) — [x] addressed by `/sdd-spec` revision 2
  - Step 2: Files lists directories, not files — [x] addressed by `/sdd-spec` revision 2
  - Steps 4, 6, 8: `GOWORK=off` is set on a variable assignment and not on the `go` commands — [x] addressed by `/sdd-spec` revision 2
  - Step 26: defaults of `now` / `monotonic` on `DataStageEnsure` unstated; Step 28 passes four
    positional arguments — [x] addressed by `/sdd-spec` revision 2
  - Step 29: the header-guard test drives only the universe handler; the data job's marketdata
    calls carry two internal-caller values and are not held to the guard — [x] addressed by `/sdd-spec` revision 2
  - Step 30: `docs/patterns/inter-service-mtls.md` (marketdata grant list) not updated for the
    `BackfillBars.ledger_quiet` grant (C-10) — [x] addressed by `/sdd-spec` revision 2
  - Steps 10, 12: need a database (stored-set regeneration) and `pnpm install`; blocked per P-03
    if neither is available at execute — [ ] open (environment, not a spec defect; stated in revision 2 § Step Dependencies)
- Overlap findings: no FAIL-level collision. Analysis `032`, config `062`, `BackfillBarsRequest` 6
  and `BackfillBarsResponse` 5 are free. Shared files to sequence at merge:
  `scripts/config-wiring-stored.json` and `docs/patterns/config-governance.md` (330, 345, 322);
  `services/xstockstrat-marketdata/acceptance/fix-marketdata-secret-exposure.feature` `@AC-1`,
  `@AC-2` (320 amends the same scenarios); `packages/proto/marketdata/v1/marketdata.proto` (322, a
  different message). `origin/main-dev` gained `df9532c8` and `2d802133` (SSO code in ui, agent,
  identity; feature 370): no file 368 touches.
- Open points from `/sdd-spec` for the operator: O-1 (the stored description of
  `fundamentals.snapshot_source` still says "fail-safe to vendor"); O-2 (`feature/symbol-data-stage`
  is created by `/sdd-execute`).

## Session 2026-11-28T10:11Z — sdd-spec (re-run, revision 2)

- Regenerated implementation-spec.md with 40 steps (revision 1 had 30). Status stays
  implementation-ready. Timestamp is the system clock at write time. No step had started.
- Why: `/sdd-spec symbol-data-stage` was invoked again with a spec already present. Author
  inference, not an operator statement: the re-run is meant to answer the advisory impl-spec
  review of round 1 (the entry above). Design, files, symbols and scenarios are unchanged; the
  steps are re-cut. The checkboxes of the review entry were ticked for what revision 2 addresses.
- Tree: ccr-d10c1761-fxpr1d@49eeef33 = origin/main-dev@bc497728 plus docs-only commits.
  `origin/main-dev` is two commits ahead (`df9532c8`, `2d802133`: ui, agent, identity, docs); it
  was not merged. Same deviation from `docs/sdd/tree-freshness.md` as the earlier phases. No source
  file differs from the tree recon and revision 1 were grounded on
  (`git diff --stat bc497728 HEAD -- services packages scripts .github docs/patterns docs/runbooks`
  is empty).
- Discovery was done inline; recon.md and revision 1's evidence were reused and only the review
  findings were re-searched.
- What changed (implementation-spec.md § Revision 2 has the old → new step map):
  - Every `service`/`test` pair is an atomic unit (`**Lands with**`), 18 units in all. In Steps
    3-6 and 14-39 the `test` step has the lower number. Steps 7+8 and 10+11+12 keep their order.
  - Old Steps 18+19 → three pairs: universe snapshot (18-19), pass-1 retention (20-21), shard job
    (22-23).
  - Old Steps 22+23 → four pairs: bars fetch (26-27), fundamentals check (28-29), the handler and
    its records (30-31), replay / superseded / pass budget / fetch failure (32-33).
  - Step 2 lists the twelve generated files. `GOWORK=off` is on every `go` command (Steps 3, 5, 8).
  - Step 37 states `DataStageEnsure(…, *, now=_utc_now, monotonic=time.monotonic)`; Step 39 passes
    four positional arguments.
  - Step 38 holds the data job, the finality job and the ensure's ask to a marketdata header rule.
  - Step 40 adds the `BackfillBars.ledger_quiet` line to `docs/patterns/inter-service-mtls.md`.
- Key codebase findings (this session):
  - `snapshotSource()` has two callers, `GetFundamentals` and `GetFundamentalsMulti`
    (`internal/service/marketdata_service.go:1840`, `:1859`). The four sibling test files the
    review named (`backfill_outcome_test.go`, `bar_hold_test.go`, `bars_miss_test.go`,
    `etf_flags_test.go`) call neither, and `cmd/server/main_test.go` calls `GetFundamentals` on
    the vendor source only. Step 8 keeps one file in `**Files**` and gains a stop rule.
  - `_assert_owner_headers` (`tests/test_owner_header_guard.py:90-100`) allows a `system` call
    exactly one `x-internal-caller`; a stage `BackfillBars` call carries two by design (§ 14,
    § 16). Step 38 uses a local assertion for the marketdata stub and leaves the helper as it is.
  - `tests/test_owner_header_guard.py` has no database test today; the three handler path tests
    added by Step 38 carry `real_pg`.
  - `RecordingStub` does not record a `timeout=` keyword in `calls`; tests read it from the
    method's `AsyncMock.await_args_list`.
  - `golangci-lint` and `pnpm` are installed in this sandbox; `buf` is not, and
    `services/xstockstrat-config/node_modules` is absent.
- Spec-time decisions added (S-13 to S-18), each open to challenge at `/sdd-review impl-spec`:
  the test step is numbered first in a pair; `fetch_bars` and `read_fundamentals` /
  `check_fundamentals` are module-level coroutines that need no database, and `fetch_bars` fills a
  `BarFetch` so a failed attempt keeps the outcomes observed so far; a constant is added by the
  step that first uses it; `stage_marketdata_stub` lives in `tests/conftest.py`.
- One rule design § 8 does not state, chosen here (S-14): when the 160 s bound or an unexpected
  exception cuts the fundamentals step, no filings row is stored and the next session decides
  again.
- Verification runs of this session (all exit 0): `check-config-wiring.mjs --final` and
  `--doc-check`, `check-context-map.py`, `check-otel-produced-signals.py`,
  `check-watcher-copies.py`, `check-migration-order.py origin/main-dev`; analysis `ruff` and 127
  tests in six files; marketdata `go test` on `internal/service`, `internal/handler`,
  `internal/timeframe`; `packages/proto` `go test ./marketsession/...`.
- Still open for the operator: O-1 (the stored description of `fundamentals.snapshot_source`),
  O-2 (`feature/symbol-data-stage` is created by `/sdd-execute`), and the environment needs of the
  Steps 10+11+12 unit (a database or CI artifact for the stored set, `pnpm install`).
- Feature 369 `strategy-eval-projection` cites this spec's seam, not its step numbers; if any
  369 artifact names a 368 step number, use the old → new map.

## Session 2026-11-29T11:00Z — amendment from feature 369's design gate (benchmark symbols)

- **OPERATOR DECISION: "Amend 368's universe"** (369 D-37), then **"Separate 'benchmark' list"**
  and **"All active, skip unreadable"** — recorded here as D-68. The operator first asked: "if I
  select "Separate 'benchmark' list", what happens if a user adds SPY to a watchlist? would it
  still be visible to that user?" Answer given and accepted: yes, the user's own snapshot row makes
  369 evaluate it for that user only.
- The approved design is amended on the operator's instruction, not through a new debate round:
  design.md §4, §11, §17, §19, §20, §22, §23; product-spec.md FR-1; acceptance.feature `@AC-67`,
  `@AC-68`; implementation-spec.md Steps 18, 19, 22, 40 and the coverage table, edited in place
  with no renumbering. Status stays `implementation-ready`.
- Rejected: storing benchmarks under `system` or behind a column (R-29).
- The amendment's code citations come from a read-only proposer pass; no adversary round and no
  impl-spec review was run on the amended steps. Re-check at `/sdd-execute`.

## Session 2026-11-29T14:00Z — operator rulings on open points

- **OPERATOR DECISION (O-1, stored key description): "Rewrite it in config migration"** — config
  `062` statement 2 also rewrites the description of `marketdata.fundamentals.snapshot_source`,
  guarded on the exact old text; the down restores it. implementation-spec.md Step 10 and
  design.md §13 edited in place. `value_data` is still never changed (FR-7, `@AC-21` unchanged).
- Still open: O-2 (`feature/symbol-data-stage` is created by `/sdd-execute`) and the environment
  needs of the Steps 10+11+12 unit.

## Session 2026-11-29T16:00Z — sdd-review impl-spec (advisory), loop round 1 on revision 2 + amendments, and fixes

- Operator instruction: "run the review loop until all warnings are addressed in both features."
- Result: 0 failures, no Floor risk; warnings, all fixable by spec text edits, all applied to
  implementation-spec.md in place:
  - test-first numbering: Steps 7 and 8 swapped (Step 7 is now the test, Step 8 the service) and
    Steps 11 and 12 swapped (Step 11 the test, Step 12 the accessors); every reference, the
    coverage table and the revision table updated — [x]
  - Step 10: five spots stale after the description rewrite, plus two stored-set greps that prove
    the description guard matched — [x]
  - Step 9: the `catalog.tsv` description cell also changes — [x]
  - Step 18: the strategies fixture is dropped and recreated; `@AC-67`, `@AC-68` and `@AC-41`
    carry concrete values and observable assertions — [x]
  - Step 19: evidence for the benchmark read; the WARN names the strategy id — [x]
  - Step 3: note that CI does not run Go tests in `packages/proto` — [x]
  - Steps 6 and 35: the broker-symmetry check does not apply (data-source reads) — [x]
  - Steps 2, 9, 10, 40 list more than five files: rationale recorded as S-19 (Step 2 is generator
    output) — [x] recorded; the count itself is inherent
  - Steps 1 and 2: `buf breaking` compares against `origin/main-dev` — [x]
- Environmental at execute: `buf` and `golangci-lint` were not run at spec time; the Steps
  10+11+12 unit needs `pnpm install` and a stored-set route; migration number `062` is re-checked
  against `origin/main-dev`.
- Noted, not changed: product-spec.md does not mention the description rewrite (design.md §13
  does); FR-7 is unaffected because no stored value changes.

## Session 2026-11-29T17:00Z — impl-spec review loop, round 2 (advisory) and fixes

- Round 2: 0 failures, no Floor breach; the renumber, the Step 10 rewrite, the benchmark cases and
  the `buf` form were confirmed. Text findings, all applied — [x]: a stale step number in the
  Steps 36+37 dependency line; Step 22's Covers line gains `AC-67`; the Step 3 CI note names the
  real table rows; Step 7's last grep and "three new tests" wording; Step 9's grep could not go
  red and now checks the exact `edgar` cells; evidence bullets for `Lane`, `Succeeded` and
  `PermanentJobError` in Steps 31, 33, 35, 37; design.md §§ on config `062` say "`default_value`
  and the description".
- The revision table keeps `7, 8, 9 → 8, 7, 9` and `10, 11, 12 → 10, 12, 11`: revision 1 had the
  service step first in both units. Two revision-finding rows the renumber script had altered
  were restored to revision-1 numbers and marked "Old".
- Inherent, not open warnings: more than five files in Steps 2, 9, 10 and 40 (S-12, S-19); `buf`,
  `pnpm install` and a database or CI artifact at execute; the feature branch is created at
  execute; `buf breaking --against "../../.git#…"` needs a normal checkout, not a linked worktree.

## Session 2026-11-29T18:30Z — impl-spec review loop, round 3 (advisory) and fixes

- Round 3 confirmed the round-2 edits and read Steps 20–40 line by line against the tree,
  design.md and acceptance.feature: 0 failures, no Floor breach, one finding — four line
  citations in `tests/test_owner_header_guard.py` were off by one (Step 38 evidence and S-17).
  Corrected and checked against the file (`:29`, `:35`, `:89-99`) — [x].
- Between rounds 2 and 3 every step has been read line by line. No fixable finding is open.
  Inherent items stay as listed in the round-2 entry.

## Session 2026-11-30 — sdd-execute (sequential)

- Tree: `feature/symbol-data-stage@104fb60f` (created from `origin/main-dev@104fb60f`, pushed).
- Re-spec gate: none needed. Every cited path and symbol resolves; the only drift is line hints in
  `services/xstockstrat-analysis/tests/conftest.py` (−83..−94 lines after `:410`; `local_pg` moved to
  `scripts/local_pg.py`, still exposed as the `local_pg` fixture). Analysis `032` and config `062` free.
- Tooling setup (steps 1–40): go1.27 ✓ · golangci-lint ⬇ v2.14.0 · uv ✓ · node ⬇24/pnpm 9.15.9 · buf ✓ (docker codegen image) · migrate ⬇ 4.17.1 · PG16 binaries ✓
- **OPERATOR DECISIONS (this session):** branches `feature/*` (integration PR per feature into
  `main-dev`); sequential checkpoints = blockers + feature end only; Step 10 stored-set route =
  throwaway local PG16 (artifact generation only; migrations still verified offline). Sequence:
  368 → 369 (369 re-spec if needed).

### Step 1 — proto: `GetLastClosedSession`, `return_bars`, `bars` [done] (unit 1+2)
- Added the RPC after `GetDataCoverage`, the two messages after `GetDataCoverageResponse`, `return_bars = 6`, `bars = 5`.
- `buf lint` + `buf breaking --against "../../.git#branch=origin/main-dev,subdir=packages/proto"` run inside the `xstockstrat-codegen` image → exit 0. TDD: N/A (proto).
- Files modified: `packages/proto/marketdata/v1/marketdata.proto`
- Deviations: none

### Step 2 — proto-gen: regenerate the marketdata stubs [done] (unit 1+2)
- Baseline regen reproduced the committed stubs (clean diff) before the edit; after it, `buf-gen.sh` (docker image) changed exactly the twelve listed files (1465+/482−). marketdata/trading/portfolio `go build` + `go vet` ok; analysis Python descriptor check ok. TDD: N/A (proto-gen).
- Files modified: the twelve `packages/proto/gen/**/marketdata/v1/*` stubs listed in the step
- Deviations: none

### Step 3 — test: the calendar RPC table [done] (unit 3+4)
- `last_closed_session_test.go` table (AC-37, before/at close, AC-16 weekend, AC-17 holiday, AC-43 half day 13:30/14:00, DST Sunday, 2026-11-02 EST and 2026-03-09 EDT rows, unset `as_of`); handler adapter test; `marketsession` `Close` Jan/Jul test.
- TDD (AC-37) red: `internal/service [build failed]` (`GetLastClosedSession` undefined), handler `code = Unimplemented`, `marketsession_test.go: undefined: Close` → green: all `LastClosedSession` tests PASS, `marketsession` ok.
- Files modified: `services/xstockstrat-marketdata/internal/service/last_closed_session_test.go`, `services/xstockstrat-marketdata/internal/handler/marketdata_handler_test.go`, `packages/proto/marketsession/marketsession_test.go`
- Deviations: none

### Step 4 — service: the calendar RPC and the exported close helper [done] (unit 3+4)
- `closeAt` → exported `Close` (doc comment, `Reference` call updated); `MarketDataService.GetLastClosedSession`; handler + gRPC adapter methods; no allowlist entry.
- Union gate: `go test ./...` -race exit 0, coverage `total: 87.7%` (≥ 40%), golangci-lint `0 issues`, portfolio/trading build ok.
- Files modified: `packages/proto/marketsession/marketsession.go`, `services/xstockstrat-marketdata/internal/service/last_closed_session.go`, `services/xstockstrat-marketdata/internal/handler/marketdata_handler.go`
- Deviations: none

### Step 5 — test: `return_bars`, the range cap and ledger suppression [done] (unit 5+6)
- Service tests: AC-58 (bars returned / unchanged without the flag), failed+empty symbols contribute no bar, AC-48 grant table (grant quiet; no header / other SAN / none emit started+completed; failed run under grant quiet), quiet call still counts outcomes. Handler test: 10-day / no range / no start / no end → InvalidArgument; 7 days not refused by the handler.
- TDD (AC-58, AC-48) red: `bars = [], want the source's one AAPL bar`; `ledger events = [marketdata.backfill.started marketdata.backfill.completed], want []`; handler `10-day range: code = Internal, want InvalidArgument` → green: all `Backfill|ReturnBars|InternalCaller` tests ok.
- Files modified: `services/xstockstrat-marketdata/internal/service/backfill_outcome_test.go`, `services/xstockstrat-marketdata/internal/handler/marketdata_handler_test.go`
- Deviations: none

### Step 6 — service: `BackfillBars` returns bars on request, ledger-quiet for the stage [done] (unit 5+6)
- `rpcBackfillBarsLedgerQuiet` + `analysis-data-stage`/`xstockstrat-analysis` grant; `quiet` computed after the timeframe rejection gates the three `emitEvent` calls; written bars collected only under `return_bars`; handler range cap `returnBarsMaxRange = 7 * 24 * time.Hour`.
- Union gate: `go test ./...` -race exit 0, coverage `total: 87.5%`, golangci-lint `0 issues`, one `recordingLedger` declaration.
- Files modified: `services/xstockstrat-marketdata/internal/service/authz.go`, `services/xstockstrat-marketdata/internal/service/marketdata_service.go`, `services/xstockstrat-marketdata/internal/handler/marketdata_handler.go`
- Deviations: none

### Step 7 — test: pin the vendor-default tests and cover the new default [done] (unit 7+8)
- New tests: AC-13 (no row → `edgar`), AC-14 (TSM non-filer → `finnhub`), AC-21 (stored `vendor` → `finnhub`), direct `snapshotSource()` table. Then pinned `enabledCfg` (both branches), reduced `vendorAxisCfg`, and pinned four tests (list in the Deviation Log record), found by running each test of the package in isolation.
- TDD (AC-13) red: `GetFundamentals: failed_precondition: finnhub fundamentals source disabled` (the vendor default took the request); `snapshotSource() = "vendor", want "edgar"` for unset/unrecognized → green: `go test ./internal/service/` ok.
- Files modified: `services/xstockstrat-marketdata/internal/service/marketdata_service_test.go`
- Deviations: none (pinned-test list recorded in the Deviation Log as instructed)

### Step 8 — service: EDGAR becomes the code default of the snapshot source [done] (unit 7+8)
- `snapshotSource()` default and unknown-value fallback → `snapshotSourceEdgar` (`falling back to edgar`); both comments rewritten (≤2 lines).
- Unit gate: `go test ./...` -race exit 0, coverage `total: 87.5%`, golangci-lint `0 issues`, `GetString("fundamentals.snapshot_source", snapshotSourceEdgar)` at `:2054`.
- Files modified: `services/xstockstrat-marketdata/internal/service/marketdata_service.go`
- Deviations: none

### Step 9 — docs: the changed default in the docs, the catalog and the twelve durable scenarios [done]
- `CLAUDE.md:86` row (default `edgar`, vendor fallback for non-filers, fail-safe `edgar`, stored values never changed); `docs/fundamentals.md` axis default; `config-governance.md` global-key bullet; `catalog.tsv:139` `code_default` + description (Step 10's new text, 10 columns); `And "marketdata.fundamentals.snapshot_source" is "vendor"` added to the twelve signed scenarios (counts 8/2/4).
- Gate: all grep counts as expected; `check-config-wiring.mjs --final` exit 0 (two pre-existing `REPORTED … readers-disagree` lines, unrelated), `--doc-check` exit 0, `check-context-map.py` OK. TDD: N/A (docs).
- Checked against the Step 7 pinned list: `TestFundamentals_ProviderFollowsLiveConfig_AC7` realizes durable `services/xstockstrat-marketdata/acceptance/fix-config-keys-drift.feature` `@AC-7 @feature-295` ("The fundamentals provider switches without a restart"), which is **not** among the twelve. Not edited (instruction 5) — reported to the operator; see Open Items. The other three pinned tests map to no durable scenario found by grep.
- Files modified: `services/xstockstrat-marketdata/CLAUDE.md`, `services/xstockstrat-marketdata/docs/fundamentals.md`, `docs/patterns/config-governance.md`, `scripts/config-heal/catalog.tsv`, the three `services/xstockstrat-marketdata/acceptance/*.feature` files listed in the step
- Deviations: the config-governance bullet's stale "fail-safe to `vendor`" also corrected (Deviation Log)

### Steps 10+11+12 — config `062`, the bounds, the stored set, the docs rows and the two `JobGraphSettings` accessors [done] (unit 10+11+12)
- Config `062_analysis_data_stage_keys`: up = the 4-tuple seed (061 shape, actor `system:config-migration-feature-symbol-data-stage`) + one CTE `UPDATE … SET default_value = 'edgar', description = CASE …` guarded on `default_value = 'vendor'` with one `config.config_audit` row per updated row (no `value_data`, actor columns or notify); down = the guarded `UPDATE` back to `vendor` + the old description, then the 061-shape `DELETE`. `SCALAR_BOUNDS_REGISTRY` gains `analysis.pipeline.data_stage_delay_minutes` `[5,360]`. `JobGraphSettings.data_stage_enabled()` / `data_stage_delay_minutes()`; docstring count dropped. Docs rows in analysis `CLAUDE.md` and a `### feature 368` entry in `config-governance.md`.
- TDD red: analysis `10 failed, 90 passed` (`AttributeError … data_stage_enabled`, the seed-file glob, `test_rule2_key_sets_match_classification`, the AC-6 zero row); config `✖ rejects analysis/pipeline.data_stage_delay_minutes just outside [5, 360]` and `expected exactly one *_analysis_data_stage_keys.up.sql, got []` → green: analysis `100 passed`, config `pass 473 / fail 0`.
- Unit gate: analysis full suite `2171 passed`, coverage 92.28%; ruff check + format clean; config lint 0 errors (303 warnings existed before), `test:coverage` 94.37% lines, `c8 check-coverage --lines 40` ok; `check-config-wiring --final` exit 0 (the same two `REPORTED … readers-disagree` lines as Step 9), `--doc-check` exit 0, step-time `--declared-from … --declared-migration 062…` exit 0; `check-watcher-copies` and `check-context-map` ok; `check-migration-order` ok; stored-set greps 4 / 0 / 2; one bounds entry (`configServiceImpl.ts:195`).
- Stored set regenerated against a throwaway local PG16 (operator route; Deviation Log). Diff = `inputs_sha256`, four `062` rows, and `default_value` `edgar` + the new description on the two `fundamentals.snapshot_source` rows. `dryrun-fresh.tsv` unchanged. Migrations verified offline.
- The delay key's description reads "before the run of a session starts" (same meaning as the spec's "before a session's run starts"; it avoids the apostrophe). A first generation run exposed a lost apostrophe ("sessions run"); fixed before the final regeneration.
- Files modified: `services/xstockstrat-config/migrations/062_analysis_data_stage_keys.{up,down}.sql`, `services/xstockstrat-config/src/grpc/configServiceImpl.ts`, `services/xstockstrat-config/src/__tests__/analysisDataStageKeysSeedMigration.test.ts`, `services/xstockstrat-config/src/__tests__/setConfigScalarBounds.test.ts`, `scripts/config-wiring-stored.json`, `services/xstockstrat-analysis/CLAUDE.md`, `docs/patterns/config-governance.md`, `services/xstockstrat-analysis/app/engine/job_graph.py`, `services/xstockstrat-analysis/tests/test_job_graph_settings.py`, `services/xstockstrat-analysis/tests/test_config_read_classification.py`, `services/xstockstrat-analysis/tests/test_config_zero_clamps.py`
- Deviations: the stored-set route record (Deviation Log)

### Step 13 — migration: analysis `032_symbol_data_stage` (eight tables) [done]
- `032_symbol_data_stage.up.sql` = design.md § 11 DDL verbatim (eight tables, three indexes, no foreign key) under a two-line header; `.down.sql` drops the eight tables in reverse order. `scripts/migration-rerun.py:1114` → `("analysis", 32)`.
- Offline gate: both files present; `pipeline_job` 0, `CREATE TABLE IF NOT EXISTS analysis.` 8, `REFERENCES` 0; each CREATE TABLE has its DROP; `check-migration-order.py origin/main-dev` ok; `tests/test_migration_rerun.py` 41 passed. TDD: N/A (migration).
- Files modified: `services/xstockstrat-analysis/migrations/032_symbol_data_stage.{up,down}.sql`, `scripts/migration-rerun.py`
- Deviations: spec said four indexes; design § 11 has three (Deviation Log)

### Step 14 — test: the shared drains and the unchanged legacy behaviour [done] (unit 14+15)
- `tests/test_universe_reads.py` (12 cases: union, `rpc` partial on page 2 for both drains, 51 pages → `page_cap` with 50 pages, exactly 50 pages return, `timeout` keyword only when given, delisted binding + `symbols` fallback, `@AC-32` page cap through `_drain_watchlist` silent (no metric, no WARNING), `rpc` through both wrappers → partial + `drain_failures` +1 + the old WARN text, `_drain_positions_paged` timeout keyword); `test_identity.py` gains the `SYSTEM_READ_META` value test. `RecordingStub`, `_make_loop`, `metric_reader`/`metric_sum` imported (C-13).
- TDD (AC-32) red: `ImportError: cannot import name 'universe_reads' from 'app.engine'` (collection) and `test_system_read_meta_is_the_platform_wide_signals_read` `ImportError` → green: 160 passed across the union of both steps' test files.
- Files modified: `services/xstockstrat-analysis/tests/test_universe_reads.py`, `services/xstockstrat-analysis/tests/test_identity.py`
- Deviations: none

### Step 15 — service: the system-read identity and the shared universe drains [done] (unit 14+15)
- `app/identity.SYSTEM_READ_META` (moved from `live_loop._SYSTEM_READ_META`); new `app/engine/universe_reads.py` (`DRAIN_PAGES`, `DRAIN_PAGE_SIZE`, `UniverseReadError(partial, reason)`, `drain_signals`, `drain_watchlist`; `timeout` passed only when not `None`; no log, no metric); `_drain_signals_with` / `_drain_watchlist` are wrappers (`rpc` → old WARN with `err.__cause__` + metric + partial; `page_cap` → partial, silent); `_drain_positions_paged(…, timeout=None)`. Now-unused `SYSTEM_IDENTITY` and `portfolio_pb2` imports dropped from `live_loop.py` (ruff F401 on the step's own change).
- Unit gate: full suite `2183 passed`, coverage 92.30%; ruff check + format clean; `grep -rn _SYSTEM_READ_META app tests` → no output.
- Files modified: `services/xstockstrat-analysis/app/identity.py`, `services/xstockstrat-analysis/app/engine/universe_reads.py`, `services/xstockstrat-analysis/app/engine/live_loop.py`, `services/xstockstrat-analysis/app/handlers/servicer.py`
- Deviations: none

### Step 16 — test: data-stage telemetry [done] (unit 16+17)
- `tests/test_data_stage_telemetry.py`: per helper, every closed value (and both-key product for `backfills`) adds exactly 1 with exactly its label keys; no `FORBIDDEN_KEYS`/`symbol`/`user_id`/`run_id` key; every `analysis.data_stage.*` OTLP data point carries `host.provider` (mirrors `test_pipeline_telemetry.py` feature-337 check). `test_telemetry_allowlist.py`: eight names in `MIN_INSTRUMENTS`, one call each in `_drive()`. Fixtures/helpers imported (C-13).
- TDD red: `13 failed, 3 passed` (`AttributeError: module 'app.telemetry' has no attribute 'record_data_stage_symbol'` …) → green: `32 passed` (data-stage, allowlist, pipeline and instruments tests).
- Files modified: `services/xstockstrat-analysis/tests/test_data_stage_telemetry.py`, `services/xstockstrat-analysis/tests/test_telemetry_allowlist.py`
- Deviations: none

### Step 17 — service: data-stage telemetry [done] (unit 16+17)
- `KEY_VERDICT`, `KEY_STATE`, `KEY_REASON`, `KEY_RESULT`; eight `analysis.data_stage.*` `Counter`s with one `record_data_stage_*` helper each (docstrings list the closed values). No `passes` counter, no gauge, no `Loop` member.
- Unit gate: full suite `2193 passed`, coverage 92.33%; ruff check + format clean.
- Files modified: `services/xstockstrat-analysis/app/telemetry.py`
- Deviations: none

### Step 18 — test: the universe snapshot, and the stage fixtures [done] (unit 18+19)
- `tests/conftest.py`: `data_stage_pg` (on `pipeline_pg`; runs `032`'s down then up, then a minimal `analysis.strategies`) and `StageJob` (the `ClaimedJob` handler fields; `db(budget)` = `bounded_txn`; `blocks` records each budget, `after_block` hook). `tests/test_data_stage_universe.py` (`real_pg`): AC-1, AC-3 (+ `snapshot_users` ok/failed counts), AC-29, AC-30, AC-31, AC-40, AC-41 (both halves), AC-44, AC-62, AC-67, AC-68, the system-read failure, crashed-attempt replacement, the 1,200-symbol park, malformed epochs, the 100,000-row write (marker last; block budgets `[5, 5, 30×20, 30, 5]`), the woken job, and per-call identity + one trace id. A local `_Routed(RecordingStub)` routes responses by `x-user-id` (a scenario one-off; the base double is imported, C-13).
- TDD red: collection `ImportError: cannot import name 'data_stage' from 'app.jobs'` (the module and its handler do not exist) → green: `41 passed` (`test_data_stage_universe.py` + `test_job_handler_contract.py`).
- Files modified: `services/xstockstrat-analysis/tests/conftest.py`, `services/xstockstrat-analysis/tests/test_data_stage_universe.py`
- Deviations: none

### Step 19 — service: the stage module, its key helpers and the universe job [done] (unit 18+19)
- New `app/jobs/data_stage.py`: kinds, `GLOBAL_SUBJECT`, `BENCHMARK_LIST`, the § 12 constants (`PASSES`, `SHARD_SIZE`, `SNAPSHOT_BLOCK_ROWS`, `READ_BUDGET_S`, `READ_PAGE_TIMEOUT_S`), `stage_epoch`/`parse_stage_epoch`/`stage_run_id`/`finality_run_id`, and `make_universe_handler` in the design § 4 order (woken → kill switch → marker → owners + benchmarks → reads under `asyncio.timeout(READ_BUDGET_S)` with no `.db(` inside → chunked write with the `data_stage_users` marker last → park). Author choice within the spec: when the budget expires on the last attempt before the system-scope read finishes, the `system` row gets `failed_source='budget'` (the "not fully read" rule applied to the system user row).
- Unit gate: `test_job_handler_contract.py` + `test_pipeline_boot.py` `26 passed`; full suite `2216 passed`, coverage 92.38%; ruff check + format clean; C-13 greps one home each. The `metadata=` grep finds no literal in the module: every read passes `owner_metadata(...)`/`SYSTEM_READ_META` plus the trace to the shared drains, which send it as `metadata=`.
- Files modified: `services/xstockstrat-analysis/app/jobs/data_stage.py`
- Deviations: none

### Step 20 — test: pass-1 retention [done] (unit 20+21)
- `tests/test_data_stage_universe.py`: `@AC-36` (retention 7: the 2026-10-20 rows of the six session tables go, the 2026-10-29 rows stay), pass 2 prunes nothing, retention 60 keeps 2026-10-20 (`max(30, retention_days)`), hole (S − 730) and filings (S − 365) horizons, kill switch prunes nothing, self-stop (`RETENTION_SELF_STOP_S` 0, `RETENTION_BATCH` 2: one batch of the first table, then the snapshot and park still run), batches (`RETENTION_BATCH` 2, five rows → all deleted). The Step-18 scale case's expected block budgets gain the eight pass-1 retention blocks (`[30×8, 5, 5, 30×20, 30, 5]`).
- TDD red: `4 failed, 25 passed` — AC-36 `AssertionError: symbol_coverage assert 1 == 0`, holes/filings `['OLD', 'NEW'] == ['NEW']`, `AttributeError: … has no attribute 'RETENTION_BATCH'`/`'RETENTION_SELF_STOP_S'` → green: `48 passed` (`test_data_stage_universe.py` + `test_job_handler_contract.py`).
- Files modified: `services/xstockstrat-analysis/tests/test_data_stage_universe.py`
- Deviations: none

### Step 21 — service: pass-1 retention in the universe job [done] (unit 20+21)
- `RETENTION_BATCH`, `RETENTION_SELF_STOP_S`, `SESSION_KEEP_MIN_DAYS`, `HOLE_KEEP_DAYS`, `FILINGS_KEEP_DAYS` under the § 12 comment; `make_universe_handler(…, monotonic=time.monotonic)`; between the kill switch and the marker check, on pass 1 only: per table, `DELETE … WHERE ctid IN (SELECT ctid … WHERE <col> < cutoff LIMIT RETENTION_BATCH)` in one `job.db(30)` per batch, until a short batch; the whole prune stops after the first batch that ends `RETENTION_SELF_STOP_S` after the handler began, then the marker check runs.
- Unit gate: full suite `2223 passed`, coverage 92.41%; ruff check + format clean; contract test passes.
- Files modified: `services/xstockstrat-analysis/app/jobs/data_stage.py`
- Deviations: none

### Step 22 — test: the shard job [done] (unit 22+23)
- New `tests/test_data_stage_shard.py` (`real_pg`): `@AC-5` (direct: AAPL lane 20, MSFT lane 10; through the worker the two rows carry those lanes), `@AC-34` (through the worker: 3 shards, ≤ 500 children each, 1,200 `data_stage.symbol` jobs), `@AC-4` (one MSFT job at `2026-11-27#1`; the shard reset to `ready` re-runs, re-parks and adds no second row), `@AC-30` (system-only NVDA), `@AC-67` (benchmark-only SPY, lane 10), shard `"1"` = symbols 501–1,000 in symbol order, the coverage filter and the filtered-empty `Succeeded` (no WARN), the unfiltered-empty slice (one WARN), bad subjects / epochs → `PermanentJobError`, the woken job. Worker runs use a registry of the universe and shard handlers plus a recording symbol handler; `_drain` is imported from `test_retention_prune_job.py`, doubles from `conftest.py` (C-13).
- TDD red: collection `ImportError: cannot import name 'make_shard_handler' from 'app.jobs.data_stage'` → green: `61 passed` (shard + universe + contract tests).
- Files modified: `services/xstockstrat-analysis/tests/test_data_stage_shard.py`
- Deviations: none

### Step 23 — service: the shard job [done] (unit 22+23)
- `make_shard_handler()`: woken → `Succeeded`; epoch parsed; a non-integer or negative subject → `PermanentJobError`; one `job.db(5)` reads slice k (`GROUP BY symbol`, `bool_or(held)`, `ORDER BY symbol OFFSET k·500 LIMIT 500`) and the slice's `symbol_coverage` rows for S; an empty slice → one WARN + `Succeeded`; a filtered-empty slice → `Succeeded`; else `WaitOn` on `Child(SYMBOL_KIND, symbol, epoch, HELD|WATCHLIST)`. No `Verdict`, no config read.
- Unit gate: full suite `2236 passed`, coverage 92.43%; ruff check + format clean; contract test passes.
- Files modified: `services/xstockstrat-analysis/app/jobs/data_stage.py`
- Deviations: none

### Step 24 — test: the data job's rules [done] (unit 24+25)
- New `tests/test_data_stage_rules.py` (no `real_pg`, no fixture; inline one-off values, C-13): coverage window, `@AC-8`/`@AC-24`/`@AC-9` gap and hole rules (overlap-only stays unconfirmed; S never a gap; clip to S − 1 and to history start; 62-day run long, 30-day not), `symbol_outcome`/`filings_outcome_of` for EMPTY/SKIPPED/FAILED and a missing entry, the § 6 step 7 verdict table, `captured_bar` (0/1/2 bars, out-of-bounds ignored), `filings_weekday` + `shift` over a whole week × w, `fundamentals_state` (`@AC-12`, `@AC-22`, the S − 190 boundary, `@AC-28`, a read error), and the schedule (`@AC-11`, overdue/empty → `shift(S)`, `@AC-12`/`@AC-22` error and disabled → 2026-12-04..10, `@AC-27`, `@AC-28`, fresh not overdue → `shift(P + 105)`).
- TDD red: collection `ImportError: cannot import name 'bar_verdict' from 'app.jobs.data_stage'` → green: `35 passed`.
- Files modified: `services/xstockstrat-analysis/tests/test_data_stage_rules.py`
- Deviations: none

### Step 25 — service: the data job's rules (pure functions) [done] (unit 24+25)
- `app/jobs/data_stage.py`: the seven § 12 constants and `coverage_window`, `gap_dates`, `unconfirmed_gaps`, `holes_to_store`, `is_long_hole` (inclusive length > 30 d), `symbol_outcome` (`filings_outcome_of` is the same mapping), `bar_verdict` (never `fetch_failed`), `captured_bar`, `filings_weekday`, `shift`, `fundamentals_state`, `first_check_on`, `next_check_after_call`. No handler changed.
- Spec-literal reading recorded: `next_check_after_call` applies "nothing stored → S + 28" first and "fresh and P + 105 > S → P + 105" before the S + 7 fallback, so `error`/`disabled` reach S + 7 through "otherwise"; the outcome argument does not change the date (design § 8 lists the same three rules). The mapping covers EMPTY/SKIPPED/FAILED only: marketdata never emits `INCOMPLETE` (only ingest does, `xstockstrat-ingest/app/handlers/servicer.py:311`), and the migration-032 CHECKs admit only those names.
- Unit gate: `test_job_handler_contract.py` + `test_data_stage_universe.py` `48 passed`; full suite `2271 passed`, coverage 92.49%; ruff check + format clean; the C-13 grep finds nothing.
- Files modified: `services/xstockstrat-analysis/app/jobs/data_stage.py`
- Deviations: none

### Step 26 — test: the bars fetch [done] (unit 26+27)
- `tests/conftest.py`: `stage_marketdata_stub(*, bars, coverage, fundamentals, filings)` — a `RecordingStub` mapping the four marketdata calls to the given values (C-13 home; consumers Steps 26, 28, 30, 32).
- New `tests/test_data_stage_fetch.py` (no `real_pg`): `@AC-6` (written, 1 coverage call, no history, covered, close 190.00), `@AC-7`/`@AC-39` (history from ≤ 2026-11-25 to `day_start − 1 s`, no `return_bars`, verdict from the second coverage), `@AC-8`, `@AC-9` (empty/empty → `no_vendor_data`, no hole contains S), `@AC-23`, `@AC-24` (stored run → no history call), `@AC-25`, `@AC-17`, `@AC-42` (one long run 2026-09-01..10-30), a `SKIPPED` history (no hole, `no_vendor_data`), the "final bar written but not stored" WARN, two in-day bars (nothing captured, verdict kept), call order / `return_bars` / timeouts 120 s and 30 s / metadata (`BackfillBars` = meta + `x-internal-caller: analysis-data-stage`, coverage = meta only), and the error cases (gRPC error from the final, history or coverage call propagates unchanged; per-symbol `FAILED` raises `SymbolFetchFailed`; outcomes observed before the failure are kept).
- TDD red: collection `ImportError: cannot import name 'BarFetch' from 'app.jobs.data_stage'` → green: `18 passed`.
- Files modified: `services/xstockstrat-analysis/tests/conftest.py`, `services/xstockstrat-analysis/tests/test_data_stage_fetch.py`
- Deviations: none

### Step 27 — service: the bars fetch [done] (unit 26+27)
- `app/jobs/data_stage.py`: `BACKFILL_TIMEOUT_S`, `COVERAGE_TIMEOUT_S`, `DATA_STAGE_CALLER`; `SymbolFetchFailed(symbol, call)`; `BarFetch` dataclass (all fields `None`); `fetch_bars(marketdata, meta, symbol, session, day_start, day_end, stored_runs, out)` — final `BackfillBars` with `return_bars`, coverage over `coverage_window(S)`, history `BackfillBars` from `history_start` (00:00Z of the earliest unconfirmed gap's first date) to `day_start − 1 s` only when U is non-empty followed by a second coverage, holes only when the history outcome is `written`/`empty`, the verdict against stored ∪ new runs, and the WARN. No `.db(`, no config read, no `except`, no other RPC.
- Spec-time reading recorded: a per-symbol `FAILED` raises before the outcome is assigned, so the failing call's outcome stays `None` (Step 26 instruction "both `None` when the final call failed").
- Unit gate: fetch + contract + rules `72 passed`; full suite `2289 passed`, coverage 92.53%; ruff check + format clean; both C-13 greps hit; every stub call passes `metadata=`; the forbidden-RPC grep is empty.
- Files modified: `services/xstockstrat-analysis/app/jobs/data_stage.py`
- Deviations: none

### Step 28 — test: the fundamentals check [done] (unit 28+29)
- `tests/test_data_stage_fetch.py` gains the § 8 cases: `read_fundamentals` (ranged read from S − 190 d, `page_size` 50, 10 s, no `as_of_date`; an empty page → one unranged `page_size` 1 read; fresh / stale / nothing stored / gRPC error → `unavailable`, no exception) and `check_fundamentals` (`@AC-11` due row called and a new symbol with P 2026-10-28 waits until 2027-02-10..16; `@AC-12` `UNAVAILABLE` → `fresh`/`error`/S + 7..13; `@AC-22` `FAILED_PRECONDITION` → `stale`/`disabled`; `@AC-27` fed-back row makes no call 2026-11-30..12-03; `@AC-28` nothing stored → ≥ 2026-12-25 and no call until 2026-12-24, each `unavailable`; outcome mapping; state read before the call (D-31); a not-due row stores nothing; the step bound with a patched 0.2 s budget and a stalling stub; a `ValueError` swallowed; metadata on both calls without the stage caller; the request names the symbol only, 120 s).
- TDD red: collection `ImportError: cannot import name 'check_fundamentals' from 'app.jobs.data_stage'` → green: `34 passed` (the fetch file).
- Files modified: `services/xstockstrat-analysis/tests/test_data_stage_fetch.py`
- Deviations: none

### Step 29 — service: the fundamentals check [done] (unit 28+29)
- `app/jobs/data_stage.py`: `FUNDAMENTALS_READ_TIMEOUT_S`, `FUNDAMENTALS_BACKFILL_TIMEOUT_S`, `FUNDAMENTALS_STEP_BUDGET_S`, `FUNDAMENTALS_PAGE`; `FundamentalsCheck(state, outcome, next_check_on)`; `read_fundamentals` (any exception → `("unavailable", None)`); `check_fundamentals` under `asyncio.timeout(FUNDAMENTALS_STEP_BUDGET_S)` and `except Exception` — due = stored `next_check_on <= S`, or no row and `first_check_on <= S`; `FAILED_PRECONDITION` → `disabled`, any other gRPC error → `error`; a non-gRPC exception or the budget cuts the step (state kept, no outcome, no `next_check_on`). No `.db(`, no config read.
- Recorded reading: marketdata pages ascending by `period_end` (`app/handlers/servicer.py` `_read_all_fundamentals` docstring), so the unranged `page_size` 1 read returns the oldest stored period, not the newest. It only runs when the S − 190 d read is empty, so every stored period is older than S − 190: state `stale`, `first_check_on` = `shift(S)` and `next_check_after_call` = `shift(S + 7)` are the same for any such P. P's value in that branch is not used beyond None vs. not None.
- Unit gate: fetch + contract + rules `88 passed`; full suite `2305 passed`, coverage 92.58%; ruff check + format clean; C-13 import grep hits; every stub call passes `metadata=`; the forbidden-RPC grep is empty.
- Files modified: `services/xstockstrat-analysis/app/jobs/data_stage.py`
- Deviations: none

### Step 30 — test: the data job's records [done] (unit 30+31)
- New `tests/test_data_stage_symbol.py` (`real_pg`; local `_seed_run` helper, doubles imported from `tests/conftest.py`): bar records (`@AC-6` covered row with `run_id` `data_stage:2026-11-27#1`, pass 1, NULL history, latest S and one bar with close 190.00; `@AC-7`; `@AC-8`/`@AC-17`/`@AC-24` covered; `@AC-9` no bar, no hole containing S; `@AC-23`/`@AC-25` no bar; a covered verdict with nothing captured → five NULLs; `@AC-42` WARN + `holes_confirmed{kind=long}` + hole row confirmed S + `confirmed_gaps` 1; the D-37 replace keeps runs outside `[history start, S − 1]`; an upsert keeps the greater `last_session`/`confirmed_on`), the write block (`@AC-66` a concurrent writer holding an uncommitted coverage row on a second pool wins — the loser blocks on it, then writes nothing; the D-62 supersede with `done_at` set or `pass` advanced between the blocks; missing run row / malformed epoch → `PermanentJobError`), fundamentals as stored (`@AC-11`, `@AC-12`, `@AC-22`, `@AC-27`, `@AC-28`, a not-due row untouched) and telemetry (`@AC-20` 3 covered / 1 no_vendor_data, 2 history and 4 final backfills; one fundamentals state per row and one filings outcome per call). An autouse fixture checks `@AC-56` over every stub the file builds.
- TDD red: collection `ImportError: cannot import name 'make_symbol_handler' from 'app.jobs.data_stage'` → green: `24 passed`.
- Files modified: `services/xstockstrat-analysis/tests/test_data_stage_symbol.py`
- Deviations: none

### Step 31 — service: the data job handler [done] (unit 30+31)
- `make_symbol_handler(*, marketdata)`: epoch → (S, p); one trace per attempt on `SYSTEM_READ_META`; block 1 `job.db(10)` reads the run row (none → `PermanentJobError`), the stored hole runs and the filings row; `fetch_bars` and `check_fundamentals` run outside every block; block 2 `job.db(10)`: `FOR SHARE` re-read (superseded → INFO, nothing written), coverage `INSERT … ON CONFLICT DO NOTHING RETURNING 1` (no row → leave), the D-37 hole replace (`DELETE` runs with `first_session >= history_start AND last_session <= S − 1`, upsert with `GREATEST`), the filings upsert when a `next_check_on` came back, the bar row on `covered` (captured values or NULLs). Telemetry and the long-hole WARN only after the commit and only when the coverage row was inserted. `confirmed_gaps` counts the runs after the replace that overlap `[window start, S − 1]`.
- One defensive addition, recorded: a run row missing at the locked re-read is treated as superseded (the spec names only `pass ≠ p` and `done_at`; a row can only vanish through retention).
- Contract: the write helpers take `conn=` as a keyword (`tests/test_job_handler_contract.py` requires awaits inside a block to be on, or pass, `conn`).
- Unit gate: symbol + contract + fetch `77 passed`; full suite `2329 passed`, coverage 92.65%; ruff check + format clean; the C-13 grep, `def make_symbol_handler` and `FOR SHARE` greps hit.
- Files modified: `services/xstockstrat-analysis/app/jobs/data_stage.py`
- Deviations: none

### Step 32 — test: replays, superseded jobs, the pass budget and fetch failures [done] (unit 32+33)
- `tests/test_data_stage_symbol.py` gains: `@AC-15` (a covered row → no `BackfillBars`, coverage and bar rows unchanged), `@AC-33` (a `no_vendor_data` row → no call, 1 row), `@AC-63` (run done, or the run row on a later pass → no marketdata call, INFO `data stage job superseded`, nothing written), no double counting on a replay; fetch failures (`@AC-46` `UNAVAILABLE`, `DEADLINE_EXCEEDED` and a coverage `UNAVAILABLE` → `rpc`, a per-symbol `FAILED` → `symbol`: attempt 1 raises a non-permanent error, attempt 2 defers with `fetch_deferred{reason}` +1 and no row; `@AC-10` pass 4 attempt 2 → `fetch_failed`/`rpc`, state read from stored filings, no bar/hole row, no filings call, `symbols{verdict=fetch_failed}` +1; the pass-4 row keeps `written`/NULL after a history failure; `INVALID_ARGUMENT` → `PermanentJobError`; a `ValueError` propagates on attempts 1 and 2); the pass budget (`@AC-59` 31 min on pass 1 → no call, `fetch_deferred{reason=budget}` +1 on attempt 1; `@AC-60` on pass 4 → `fetch_failed`/`budget` with `unavailable`; 29 min fetches as usual; `@AC-38` the factory takes only `marketdata`). The file's `_bars` helper now raises a mapped exception (the pass-4 history-failure case needs it).
- TDD red: `13 failed, 27 passed` — e.g. `@AC-15` `assert again.of('BackfillBars') == []` failed (the replay fetched again), `@AC-63` made 3 marketdata calls, `@AC-59` called marketdata → green: `40 passed`.
- Files modified: `services/xstockstrat-analysis/tests/test_data_stage_symbol.py`
- Deviations: none

### Step 33 — service: the data job's early exits, pass budget and fetch-failure rule [done] (unit 32+33)
- `PASS_BUDGET = "30 minutes"`; block 1 now checks the coverage row first (D-34), reads `(now() − pass_created_at) > $2::text::interval AS over_budget` with the run row, supersedes on `pass ≠ p`/`done_at` (INFO, no call), and over budget skips every call (D-61). `_fetch_failure_reason`: `SymbolFetchFailed` → `symbol`; `INVALID_ARGUMENT` → `PermanentJobError`; any other gRPC error → `rpc`; attempt < `FETCH_ATTEMPTS_PER_PASS` re-raises the original error. `_fetch_failed`: passes 1-3 record `fetch_deferred` and succeed; pass 4 reads the fundamentals state (`rpc`/`symbol`, D-47; `budget` → `unavailable`, no call) and writes `fetch_failed` through the shared `_claim_coverage` (the § 6 9.1 locked re-read + 9.2 insert, also used by the normal write) — no hole, bar or filings write.
- Unit gate: symbol + contract + fetch `93 passed`; full suite `2345 passed`, coverage 92.69%; ruff check + format clean; the C-13 import grep hits; every stub call passes `metadata=`; the forbidden-RPC grep is empty.
- Files modified: `services/xstockstrat-analysis/app/jobs/data_stage.py`
- Deviations: none

### Step 34 — test: the finality classifier and job [done] (unit 34+35)
- New `tests/test_data_stage_finality.py`: a 14-row classifier table (`@AC-51` match; `@AC-52` close +0.40 and volume +5% → drift; `@AC-53` the 2:1 split and the 3.00 × 0.995 cent-rounded dividend → adjusted; close-only + volume +2% and a 0.5 rescale with volume +3% → drift; inside the 1e-6 / 1% tolerances → match; the zero-value rule; no re-fetched bar → unavailable) and `real_pg` job tests: `@AC-57` (1,200 covered bars → 50 rows; a replay makes no call, writes and counts nothing; after deleting the rows the same 50 symbols are re-selected; 12 covered → all 12; a NULL-valued bar never sampled; two sessions sample differently), an empty sample, `@AC-54` (all `UNAVAILABLE` → 50 `unavailable` rows with NULL values, `Succeeded`, drift +0, one WARN), FAILED/EMPTY outcomes → unavailable, `@AC-52` (2 drift rows, drift +2, two WARNs, coverage and bar rows byte-identical before/after), the 0.2 s budget with a stalling stub (unreached → unavailable, job succeeds), missing run row / malformed epoch → `PermanentJobError`, `@AC-56` (only `BackfillBars`, `return_bars`, the run row's day bounds, the quiet caller, `x-user-id: system`, a trace id, 30 s timeout).
- TDD red: collection `ImportError: cannot import name 'classify_finality' from 'app.jobs.data_stage'` → green: `24 passed` (finality) / `43 passed` with the handler contract.
- Files modified: `services/xstockstrat-analysis/tests/test_data_stage_finality.py`
- Deviations: none

### Step 35 — service: the finality classifier and the finality job [done] (unit 34+35)
- Constants `FINALITY_SAMPLE`, `FINALITY_CALL_TIMEOUT_S`, `FINALITY_BUDGET_S`, `PRICE_REL_TOL`, `VOLUME_REL_TOL`, `ADJUSTED_ABS_TOL`, `ADJUSTED_REL_TOL` under the § 12 block. `classify_finality(captured, refetched)` over `(o, h, l, c, v)` tuples in the § 9.5 order. `make_finality_handler(*, marketdata)`: epoch `date.fromisoformat` (malformed → `PermanentJobError`); block 1 `job.db(10)`: existing rows → `Succeeded`, run row (none → `PermanentJobError`), the § 9.4 sample query; empty → INFO + `Succeeded`; sequential re-fetch under `asyncio.timeout(FINALITY_BUDGET_S)` outside any block, reusing `_backfill_bars` (new keyword `timeout=`, default unchanged `BACKFILL_TIMEOUT_S`) with `return_bars=True`, 30 s, `captured_bar`; any `grpc.RpcError`/`SymbolFetchFailed`, a non-written outcome or the budget → unavailable; block 2 `job.db(10)`: one `INSERT … SELECT unnest(…) ON CONFLICT DO NOTHING RETURNING symbol, result`; after commit, per inserted row `record_data_stage_finality`, a drift WARN per drifted symbol with both value sets, and one WARN when every inserted row is unavailable.
- Unit gate: finality + contract + symbol `83 passed`; full suite `2369 passed`, coverage 92.75%; ruff check + format clean; the C-13 import grep hits; the `notify|EmitAlert` grep is empty.
- Files modified: `services/xstockstrat-analysis/app/jobs/data_stage.py`
- Deviations: none

### Step 36 — test: the ensure [done] (unit 36+37)
- `tests/conftest.py`: `FakeJobRepo.list_by_run` (rows with `state`) and `FakeDataStageRuns(clock)` (in-memory run rows on a settable database wall time, `pending_value`, `seed`, copies on every return). New `tests/test_data_stage_ensure.py`: unit cases on `virtual_time` covering `@AC-26` (no row at 16:29:55, one at 16:30), `@AC-43`, `@AC-16`, `@AC-38` (delay raised to 120 at 16:40, row keeps 30 and still advances to pass 2), `@AC-39`, the four-positional-argument construction, the ask (5 asks in 300 s, system identity, one trace id each, 2 s timeout; a failing ask → 9 WARNs over 595 s with the cached answer kept; no cached answer → no row, no runs call, no job), one universe job per pass across two instances (epoch, run id, lane 20), `@AC-65` (a deleted pass job is re-enqueued, never marked done), the pass-check cadence (5 `list_by_run` in 300 s, first one right after the enqueue), `@AC-64`, `@AC-31`, `@AC-50`, the 30-minute spacing with INFO and the new pass checked on its enqueue tick, a lost advance and a lost mark-done followed by a re-read, `@AC-18`, `@AC-61`, `@AC-55` (none at 07:59:55, one at 08:00 with epoch/run id/lane 10 across two instances; none for an undone run or with the switch off; one at done for a late done); `real_pg` cases with the real `DataStageRuns` and `PipelineJobsRepository`: `@AC-2` (two concurrent ticks → 1 run row, 1 universe job), the database-time gate (29 min → `None`, 30 min → pass 1), the advance race (exactly one true), `mark_done` after an advance, `pending`, `finality_due`. `tests/test_job_graph_worker.py`: `ensures=` entries run after the prune ensure once per tick, not with the worker disabled, and a raising entry is logged without skipping the next entry or the stats step.
- TDD red: `ModuleNotFoundError: No module named 'app.engine.data_stage_ensure'` (collection) and `TypeError: JobGraphWorker.__init__() got an unexpected keyword argument 'ensures'` (3 failed) → green: `56 passed`. Mutation check (ledger, pipeline-job-graph): `PASS_CHECK_PERIOD_S` 30, `ASK_PERIOD_S` 0, dropping `p == PASSES`, dropping the zero-rows mark clear and dropping the reset on enqueue each turn the suite red (the last one only after adding the enqueue-tick assertion to the spacing test).
- Files modified: `services/xstockstrat-analysis/tests/conftest.py`, `services/xstockstrat-analysis/tests/test_data_stage_ensure.py`, `services/xstockstrat-analysis/tests/test_job_graph_worker.py`
- Deviations: none

### Step 37 — service: `DataStageEnsure` and the worker's `ensures` hook [done] (unit 36+37)
- `job_graph.py`: keyword-only `ensures=()` on `JobGraphWorker.__init__`, run as `_guarded("ensure", fn)` under `enabled()` right after `_ensure_prune` (5 added lines, nothing else). New `app/engine/data_stage_ensure.py`: § 12 constants (`ASK_PERIOD_S`, `ASK_TIMEOUT_S`, `PASS_CHECK_PERIOD_S`, `ENSURE_DB_BUDGET_S`, `PASS_SPACING` 30 min, `FINALITY_AFTER` 16 h — the two intervals are passed to SQL as `$n::interval` parameters); `DataStageRuns` (one `bounded_txn(pool, 5)` per method: `insert`, `read`, `pending`, `mark_done`, `advance`, `finality_due`); `DataStageEnsure(repo, runs, marketdata, settings, *, now, monotonic)` with `tick()` implementing § 2 steps 1-8 and the § 9.3 finality step. After a done or an advance (matched or not) the row is re-read; a re-read that finds the run done runs the finality step in the same tick (§ 9.3 "late done").
- Spec-open point, recorded: the step-2 local prefilter uses the current `data_stage_delay_minutes`, so after a restart with a raised delay the existing row is not read until the raised prefilter passes (design § 2 order kept; the run itself is unaffected once read).
- Unit gate: ensure + worker + prune + boot `72 passed`; full suite `2401 passed`, coverage 92.87%; ruff check + format clean; `class FakeDataStageRuns` and `async def list_by_run` have one home; the F-06 grep is empty; the one `metadata=` carries `SYSTEM_READ_META` and a fresh trace id.
- Files modified: `services/xstockstrat-analysis/app/engine/data_stage_ensure.py`, `services/xstockstrat-analysis/app/engine/job_graph.py`
- Deviations: none

### Step 38 — test: boot wiring, the end-to-end run and the unchanged responses [done] (unit 38+39)
- `tests/test_pipeline_boot.py`: `build_registry(settings)` registers only the prune kind; with the three stubs it registers the four stage kinds with their child kinds (validate passes); with any one stub missing it registers none of them; `serve` constructs `PipelineJobsRepository(` once, passes `ensures=(data_stage_ensure.tick,)` and builds `DataStageRuns(db_pool)`; `app/engine/data_stage_ensure.py` is in the scheduler-disjointness list. `tests/test_owner_header_guard.py`: the universe job (`_assert_owner_headers` on the portfolio and ingest doubles, owner `bob` and `system`, a trace id on every call), the data job (final + history `BackfillBars`, a due filings check) and the finality job (`real_pg`), and the ensure's calendar ask (no database), the last three through the new `_assert_stage_marketdata_headers` (one `x-user-id: system`, one trace id, no `x-access-scope`, `BackfillBars` carries exactly `analysis-system-read` + `analysis-data-stage`, every other call exactly `analysis-system-read`). New `tests/test_data_stage_e2e.py` (`real_pg`; a real `JobGraphWorker` with `build_registry(…stubs)`, the real `DataStageEnsure`/`DataStageRuns` as its `ensures=` entry; retries and finished passes are moved by the database clock, never by waiting): the healthy run (2,000 symbols, 4 shards, one pass, every job `succeeded`), `@AC-45`, `@AC-10` (fetch_failed/rpc at pass 4, no bar or hole row, the four NVDA jobs `succeeded`), `@AC-46`, `@AC-47`, `@AC-35` (AAPL `dead`, shard and universe `blocked`, MSFT covered), `@AC-18` (3 jobs, 1 not started, switch off → all 3 write rows), `@AC-19` (equal `ListOpportunities` / `GetWatchlistReadiness` responses around a full stage run; the stage SQL names only its eight tables and `analysis.strategies`).
- TDD red: `TypeError: build_registry() got an unexpected keyword argument 'marketdata'` and `assert 'ensures=(data_stage_ensure.tick,)' in <serve source>` (2 failed, 7 passed) → green: `52 passed` (e2e + boot + header guard + supervision). The header-guard path tests pass before Step 39, as the spec states.
- Files modified: `services/xstockstrat-analysis/tests/test_data_stage_e2e.py`, `services/xstockstrat-analysis/tests/test_pipeline_boot.py`, `services/xstockstrat-analysis/tests/test_owner_header_guard.py`
- Deviations: the shard count (4, not 5) and the `@AC-19` doubles — see the Deviation Log

### Step 39 — service: registry and startup wiring [done] (unit 38+39)
- `app/jobs/__init__.py`: `build_registry(settings, *, marketdata=None, portfolio=None, ingest=None)`; the four stage kinds are registered (universe → shard → symbol, finality) only when all three stubs are given; `validate()` stays last. `app/main.py`: one `pipeline_repo = PipelineJobsRepository(control_pool)` shared by the worker and `DataStageEnsure(pipeline_repo, DataStageRuns(db_pool), servicer._marketdata, pipeline_settings)`; `build_registry(…, marketdata=, portfolio=, ingest=)` from the servicer's stubs; `JobGraphWorker(…, ensures=(data_stage_ensure.tick,))`. No `spawn(`, pool, channel or environment variable added (`grep -c "spawn(" app/main.py` → 11 before and after).
- Unit gate: boot + supervision + prune + contract `43 passed`; full suite `2416 passed`, coverage 92.85%; ruff check + format clean; the C-13 import grep hits; `_assert_stage_marketdata_headers` count 4.
- Files modified: `services/xstockstrat-analysis/app/jobs/__init__.py`, `services/xstockstrat-analysis/app/main.py`
- Deviations: none

### Step 40 — docs: the data-stage page, the requeue note, the service docs and the program plan [done]
- New `services/xstockstrat-analysis/docs/data-stage.md` (runs, passes and the four kinds; the run row and the ensure with the missed-session, abandoned-run and kill-switch cases; the bar verdicts, fetch-failure reasons and pass budget; fundamentals states and the check schedule; the finality check, its four results, the drift procedure and the hand-made Grafana rule on `increase(analysis.data_stage.finality{result="drift"}) > 0`, not in `packages/otel`; hole visibility with the find query and the clear statement; the eight tables and retention incl. the `benchmark` list; telemetry and log lines; the 369 seam; rollout order and the staging verification; the accepted risks). `docs/pipeline-jobs.md` § Manual recovery: the D-65 paragraph with a link. Analysis `CLAUDE.md`: `### Symbol data stage (feature 368)` after the 367 subsection, the marketdata / ingest / portfolio dependency rows, one Observability bullet (instrument and label names checked against `app/telemetry.py`). Marketdata `CLAUDE.md`: the ledger-quiet sentence under § Ledger Events Emitted, and a data-stage paragraph after the internal-caller paragraph (`ledger_quiet` grant, `BackfillBars` ungated, `return_bars` ≤ 7 days, `GetLastClosedSession`). Program plan row 2 rewritten (no "backfill child"). `docs/patterns/inter-service-mtls.md`: one bullet after the marketdata bullet.
- Verification: `check-context-map.py` OK, `check-otel-produced-signals.py` exit 0, `check-config-wiring.mjs --doc-check` exit 0; the `data-stage.md` link greps hit both files; `analysis-data-stage` in the marketdata `CLAUDE.md` (2 lines); `BackfillBars.ledger_quiet` in the mTLS doc (1 line); `backfill child` count 0. TDD: N/A (docs).
- Files modified: `services/xstockstrat-analysis/docs/data-stage.md`, `services/xstockstrat-analysis/docs/pipeline-jobs.md`, `services/xstockstrat-analysis/CLAUDE.md`, `services/xstockstrat-marketdata/CLAUDE.md`, `docs/roadmap/program-job-graph-analysis-pipeline.md`, `docs/patterns/inter-service-mtls.md`
- Deviations: none

### Feature close-out — all 40 steps done
- `node scripts/check-config-wiring.mjs --final` → exit 0; it prints only the two existing `REPORTED … readers-disagree` lines (`fundsignal_loop.py` `marketdata/fundamentals.provider`, `trading.go` `platform/trading_state`), the same as at Step 9 and not caused by this feature.
- `status.md` → `code-completed`; implementation-spec header `**Status**` → `complete`.

## Open Items

- **OI-1 (Step 9, operator decision needed).** Durable `fix-config-keys-drift.feature` `@AC-7 @feature-295` ("Then the next GetFundamentals call is served by the FMP client") has no snapshot-source Given; under the new `edgar` default its test needed a `vendor` pin (Step 7). Per Step 9 instruction 5 it was reported, not edited. Options: add the same `And … is "vendor"` Given (a C-16 CHANGE needing sign-off), or leave it. Earliest place to address: before the 368 integration PR.

## Session 2026-11-30 — sdd-execute (sequential) — session end
**Steps this session**: 1–40 (units 1+2, 3+4, 5+6, 7+8, 9, 10+11+12, 13, 14+15, 16+17, 18+19, 20+21, 22+23, 24+25, 26+27, 28+29, 30+31, 32+33, 34+35, 36+37, 38+39, 40)
**Progress**: 40 done / 40 total
**Stopped at**: all complete (lifecycle `code-completed`)
**Final readiness check**: analysis full suite `2416 passed`, coverage 92.85%, ruff check + format clean; marketdata `GOWORK=off go test ./... -count=1` all ok, `golangci-lint run ./...` 0 issues; config `pnpm test` 473/473 pass.
**Fundamentals fallback order (checked, not a defect)**: `read_fundamentals`' unranged `page_size=1` fallback returns marketdata's oldest stored period, while design § 8 names P "the newest `period_end`". The fallback runs only when the ranged page (`period_end ≥ S − 190 d`) is empty, so every stored period is older than S − 190 d whichever is returned: the state is `stale` either way, `first_check_on` gives `shift(S)` either way (P + 105 < S), and `next_check_after_call` gives `shift(S + 7)` either way. P is not stored. No decision differs; recorded as a wording gap, not a code change.
**Next**: integration PR `feature/symbol-data-stage` → `main-dev` (orchestrator: merge-order gate, C-16 promotion, defect-report closing, OI-1), then 369 `strategy-eval-projection`.

## Session 2026-11-30 — integration-PR prep (orchestrator)

- **OI-1 resolved — OPERATOR DECISION: "Add the vendor Given".** `services/xstockstrat-marketdata/acceptance/fix-config-keys-drift.feature` `@AC-7 @feature-295` gains `And "marketdata.fundamentals.snapshot_source" is "vendor"` (C-16 CHANGE, signed off).
- **C-16 promotion done — OPERATOR DECISION: "Approve, AC-21 to config".** 67 scenarios, all tagged `@feature-368`: analysis 61 (with the Background), marketdata 5 (AC-13, 14, 37, 48, 58), config 1 (AC-21), each in a new `acceptance/symbol-data-stage.feature`. 0 duplicates.
- Defect reports: none (the reports cited by the features whose scenarios Step 9 changed are pruned or triaged to other features).
- Merge-order row 368 ← 367: Resolved `Yes` (367 `launched`). `main-dev` merge: already up to date; ledger-guard clean.

## Session 2026-11-30 (CI: feature status automation)

- Promotion PR #1651 merged to main
- Feature promoted and committed: f30804db44454e4960fe34218f3e06cfcd815082
- Status updated: `code-completed` → `launched`
- Launched date: 2026-11-30
