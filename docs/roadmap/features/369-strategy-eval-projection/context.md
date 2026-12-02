# Context: strategy-eval-projection  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (1), fails.md (2) — see the 2026-12-02 entries keyed `strategy-eval-projection`; JSONB-parity fails entry may overlap 382's future archive.
**Scenario promotion (C-16)**: All 71 `@AC-*` and the 5 operator-approved EXTEND scenarios are DUP. No writes.
**Pruned artifacts**: product-spec.md, recon.md, debate.md, design.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/369-strategy-eval-projection/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: none.
**Open threads**: The O-1 sandbox re-measure after 380 was never recorded and merge-order.md row 134 (369 production ← 380 deployed and O-1 re-measured) is still Resolved No; parity evidence before 382 (and before 374 for sector-override strategies) is contaminated. About 25 code/test comments and insights.md:4899 cite the deleted design.md/debate.md, pipeline-cutover must carry the listed C-16 CHANGE rows and add the outbox delivery key, and evaluation.md:124,127-128 intraday caveats look stale after 382.

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

Source note: I read the working-tree copies (no Bash available, so no `git show`). Citations use `<file>@a47de0e9:<line>` for doomed files, as instructed. Line numbers are from the working tree; treat them as approximate if `a47de0e9` differs.

**What (in hindsight)**: This feature built a shadow evaluation path on the 367 job graph, fed by 368's bar records. It writes immutable per-(user, strategy, symbol, bar, fingerprint) result rows plus an outbox that is only ever marked suppressed. A once-per-session parity report compares it with the live loop's cooldown rows and the legacy readiness cache. Two readiness RPCs gained a projection branch behind `projection.read_source=legacy`. It reached production in the same promotion PR (#1657, `9ac340dc`) as 380, with `pipeline.evaluation_enabled` seeded `true`. Staging telemetry 12 h after merge showed about 1–2k strategy outcomes and 6–7 pending outbox rows per host (382 context.md:48).

**Why (irrecoverable rationale incl. operator rulings)**:
- **The read path is limited to readiness and opportunities are left out** (D-1). Opportunities are universe membership plus signal, position, deny-list and grade fields. Storing them would pull that compute into the evaluation job (debate@a47de0e9:22,70).
- **Parity only observes the live loop** (D-3). A per-pair decision log would change the live hot path, against FR-11. So transitions are visible only after the close, through cooldown rows (debate@a47de0e9:24,73; recon@a47de0e9:512-517).
- **Inputs are point-in-time only** (D-15). The current snapshot spends vendor quota or warms the whole universe, and a late job would see later data (debate@a47de0e9:36,80).
- **`stored_only` flags on GetBars and GetSectorAsOf** (D-2/D-9/D-29). Without them every evaluation read would mark the whole universe warm or create classification demand, causing continuous vendor polling that competes with 368's post-close fetch (debate@a47de0e9:23,30,50,72,86).
- **One job per symbol, not per user and symbol** (D-16). The per-user grain costs about ten times the bar reads and jobs at the ceiling, and built-in indicator results could not be reused. Formula results are never shared across owners (debate@a47de0e9:37,81).
- **The fingerprint stays in the result key** (D-14). Without it an edit stays pending until the next bar, and feature 5 would have to overwrite immutable rows. The outbox key deliberately omits the fingerprint.
- **The outbox keeps the kind in its key** (P-1 declined). The "one transition per bar" rule is therefore enforced by the writer under the marker lock (D-31), not by the primary key (debate@a47de0e9:52,124).
- **Retry passes, plus a database-only closing job that writes `deferred` rows** (D-13/D-26). With no recovery, cutover would later have to change the trigger and the job keys. The closing job covers jobs that never ran (switch off, dead parent) (debate@a47de0e9:34,47,78,114).
- **No sandbox cap, "measure first"** (D-27). A per-kind claim cap would change 367's claim query and double the drain before spawn time was known. The operator accepted that interactive formula calls wait about 2 spawn times during the drain (context.md 2026-11-29T09:00Z; debate@a47de0e9:48,83).
- **An edited strategy is served its old row** (D-28). Showing it as unknown would hide readiness for up to three days after any edit.
- **Benchmark symbols go in a separate reserved `benchmark` list in 368** (D-37 then D-40). Under `system` scope every owner's strategies would have been evaluated on every benchmark and shown to every user; a column would have changed 368's table and 369's queries (debate@a47de0e9:58,61; 368 debate.md:125 R-29).
- **Parity runs once, with a WARN on a lost report** (D-41/R-20). Under C-18, a lost shadow report does not justify another state machine.
- **Readiness parity reach is accepted** (D-38). Only legacy rows computed between the bar record and New York midnight are comparable. Rejected: a sample recompute by the parity job, which would add indicator calls after each run.
- **Constants are fixed invariants, not config keys** (D-39, operator sign-off of design §10).
- **The design-round cap was lifted by the operator** ("a sound high quality design is more important", context.md 2026-11-28 review r1). That is why there were 4 rounds and 42 decisions.
- **Confirmation of 367's archive claim: correct, with one nuance.**
  - D-5: no handler returns a `Verdict` and no executor thread is used, because the work is gRPC I/O plus milliseconds of CPU.
  - D-8: H1/H2 do not apply because handlers never report inside their transaction (debate@a47de0e9:26,29).
  - Only the dead-tuple gauge is new code. The other three named measurements (ready_depth, oldest_ready_age, attempts) already existed from 367 (implementation-spec@a47de0e9:265-268).
  - Nuance: 367 D-40 named revisit thresholds (dead-tuple ratio > 0.2, gate-wait p95, and others). 369 shipped the gauge with no threshold and no recorded shadow-run reading against any of them (see Unresolved).

**Rejected alternatives & why** (the locked R-1…R-20, with reasons). Design.md's own list carries only R-1…R-17, so R-18…R-20 exist only in debate.md (and below):
- Serve ListOpportunities now (R-1): the opportunity compute would move into the job.
- No read path at all (R-2): the read switch would flip at cutover untested.
- Warming RPCs (R-3): vendor polling of the whole universe.
- Live-loop decision log (R-4): touches the live hot path.
- Evaluate per pass as bars appear, on a new lower lane (R-5): changes 367's claim order, risks 368's 30-minute pass budget, and ties held jobs with data jobs.
- The 368 data job enqueues evaluation (R-6): data jobs have no children and a handler cannot enqueue.
- Store readiness only for bound or requested pairs (R-7): breaks the pure read for any symbol and saves little.
- Compute on read when no row exists (R-8): breaks the pure read.
- No retry passes (R-9); fingerprint as an attribute (R-10); current snapshot inputs (R-11); per-user grain (R-12).
- Waive the deferred rows (R-13); half-sandbox cap (R-14); show an edited strategy as unknown (R-15); outbox key without kind (R-16); sector lookups creating demand (R-17).
- Accept that a strategy whose benchmark is outside the universe defers forever (R-18): such strategies would never be evaluated.
- Parity sample recompute (R-19); parity retry rounds (R-20) (debate@a47de0e9:70-89).
- Spec-level (S-8): an interface seam so GetBars is testable without a database was rejected because it reshapes a hot path for one flag. @AC-44 is a source guard instead (implementation-spec@a47de0e9:213-220).

**Scars & gotchas (build-time)**:
- **Shared sector-override defect found while executing Step 20.** `apply_sector(definition, sector)` followed by `evaluate_with_series(sector_by_bar=None)` re-resolves every override to the default bucket. The live loop has had the same bug since feature 217.
  - The operator chose to match the live loop and fix the shared path (feature 374).
  - 374 was then made a **hard merge-before-369** because 369's rows are immutable: merging first would have persisted rows computed with the default params (context.md Steps 19+20 OPEN item; 2026-11-30 decisions).
- **The O-1 sandbox measurement was taken on OTel default millisecond-scale buckets** (0, 5, 10… read as seconds), so p50/p95 are interpolations inside one bucket. Found while recording the gate; spawned feature 380. Operator ruling: "re-measure after 380 deploys" (context.md O-1 record and the 380 note).
- **The live-loop agreement test was blind to a bug.** `test_the_symbol_job_agrees_with_the_live_loop_on_final_bars` fed `definition_json` as a dict. Meanwhile the live loop evaluated every strategy as an empty definition, because asyncpg returns JSONB as `str` (382 context.md:14-16). 369 itself decodes through `_to_dict` and was unaffected.
- **A pre-existing 368 flake blocked the config unit.** The fractional VirtualTime start in `test_a_pending_pass_advances_only_after_the_spacing` failed about 3 runs in 4. The unit was stashed rather than committed red, and the flake was fixed as feature 373 (DEV-2, implementation-spec@a47de0e9:2942-2946).
- **Text-match guards:**
  - Any analysis migration other than `031` must not contain the text `pipeline_job`, even in a comment (the `pipeline_pg` fixture).
  - Files under `app/jobs/` must not contain the text `job_schedule` or `DurableSchedule` (implementation-spec@a47de0e9:257-260).
- **The job-repo double must not record `dead_tuple_ratio` in `calls`**, or an existing worker test breaks (context.md impl-spec review r3).
- **The 368 run row has no creation column.** The "not done within 7 days" WARN therefore uses `pass_created_at`. `not_closed` is limited to runs whose data stage finished inside the window, so a stale run is not re-reported after every restart (context.md Steps 31+32).
- **The PENDING 7-day rule uses the New York date of the request time, computed in Python** instead of the database clock, so the read path is testable (context.md impl-spec r3).
- **Spec choices not stated in the design** (context.md Steps 19+20, 33+34):
  - `entry_denied` checks the deny list before fundamentals UNAVAILABLE.
  - A PERMISSION_DENIED re-raised by ExecuteFormula becomes `formula_unreadable`.
  - Readiness parity runs per legacy row whatever the live flag.
  - `restarted_since_prev_report` is false when there is no earlier report.
- **Six impl-spec review rounds**, mostly about `seed_session` being unable to express run-row states or leaving NOT NULL columns of 368's tables unseeded. Fixtures that span two features' tables need a full column audit up front (context.md 2026-11-29 rounds 4-6).

**Permanent deviations (shipped contradicts design)**:
- **Sandbox gate.**
  - Design said: measure t_spawn on both hosts *before enabling* (design@a47de0e9:634,703,727).
  - Shipped: the key is seeded `true` and the gate is a procedural launch checklist item only. The figures were then taken on wrong buckets, and production promotion happened in the same PR as 380, without the re-measure.
  - Because: operator "Leave it on by default" (context.md 2026-11-29T14:00Z).
- **`resolve_cooldown_days`.**
  - Design said: move it verbatim as `resolve_cooldown_days(definition, cfg)`.
  - Shipped: a pure function taking the two defaults as arguments.
  - Because: `servicer.py` imports `cooldown.py`, so the reverse import is a cycle, and `cooldown.py` is documented as pure (S-4, implementation-spec@a47de0e9:184-193).
- **`list_active_for_owners`.**
  - Design said: `list_active_for_owners(conn, user_ids)`.
  - Shipped: `(user_ids, *, conn)`.
  - Because: the handler contract test flags an await inside `job.db()` that does not pass `conn=` (S-5).
- **Shared bar fixture.**
  - Design said: `tests/fixtures/bars.py`, cataloged.
  - Shipped: `daily_bars` in `tests/conftest.py`.
  - Because: that is the Python fixture home under C-13, and no catalog exists (S-6).
- **Symbol job ordering.**
  - Design and Step 22 said: evaluate everything, then write.
  - Shipped: evaluate and write interleaved per user.
  - Because: only that ordering makes "switch off mid-job leaves no rows for the remaining users" and "a work-budget cut keeps the finished user's rows" hold (context.md Steps 23+24).
- **Module layout.**
  - Design said: one `evaluation_symbol.py`.
  - Shipped: three modules (inputs, strategy, symbol).
  - Because: the C-18 review warning that one file grew over four steps.
- **`formula_call.duration` buckets.**
  - Design said: `[0.05…30]`.
  - Shipped: realigned to `DURATION_BUCKETS_S` by feature 380, so it compares edge-for-edge with `indicators.sandbox.duration`.
- **Re-reading after a failed compare-and-set.**
  - Spec said: a compare-and-set that matches no row re-reads the row within the tick.
  - Shipped: the next tick's `window()` is the re-read.
  - Because: no single-row read exists, and the cost is at most one 60 s period (DEV-4).
- **Design §14 said "six kinds"**; seven ship (S-15). Corrected in the design.

**Cross-feature signal (visible only post-launch)**:
- **The shadow path inherits live-loop bugs and makes them permanent.** It was built to "match the live loop literally", and two live-loop defects surfaced through it in one day: 374 (sector reset) and 382 (empty definitions).
  - Parity rows written before 382 deployed compare against a live loop that evaluated nothing, so they are not evidence.
  - Parity rows written before 374 merged are suspect for sector-override strategies.
- **382 moved the live loop to closed bars only**, admitted at 369's cutoff (analysis CLAUDE.md role paragraph). That removes "intraday live transitions" as a named cause of parity differences. `evaluation.md:124,127-128` still lists it and may now be stale.
- **368 and 369 were co-designed.** A 369 gate decision reopened 368's approved design (368 D-68), which is the subject of the existing insight at insights.md:4897.

**Deferred follow-ons**:
- **Feature 4 `pipeline-cutover` (381; no directory on this tree).** It must carry the signed C-16 CHANGE rows that the projection source implies. The detailed list exists only in doomed files (recon@a47de0e9:474-491; design@a47de0e9:782):
  - 185 @AC-6..9; 289 @AC-9, @AC-17; 177 @AC-1, 2, 4, 5; 181 @AC-2, 3 with 180 @AC-3; 180 @AC-2..6; 366 @AC-1..12; 131 @AC-7..9; 199 @AC-1..12; 200 @AC-1..10; 190 @AC-1..13; 365 @AC-1, 2; 191 @AC-6..8; 158 @AC-8, 9.
  - Open question for that design: whether `BatchGetLatestPrice` live-quote enrichment (095, 191, 330, 177, 187 page size) survives a pure projection read.
  - The program plan (`program-job-graph-analysis-pipeline.md:107`) names only 048, 131, 180, 181, 185, 308, 365 and 366.
- **Feature 4 must also:** tolerate late outbox rows for older bars; handle rule-implied exits recorded for pairs the user never held (D-7, design@a47de0e9:731); weigh parity as final-bar, state-aligned evidence only.
- **Feature 5:** rules for re-evaluation inserts (marker lock, run-done guard, no outbox row, prior state never changed). These are retained in `evaluation.md:211-218`.
- **Revisit after measurement:** retention growth if the shared DB tightens; `deferred{budget}` overflow at the ceiling.

**Failure post-mortem**: n/a

#### Unresolved operational follow-ups

Substantive (operator action or unverified live behaviour):
1. **The O-1 sandbox re-measure was never recorded, yet 369 is in production.** The `merge-order.md:134` row "369 production promotion ← 380 deployed and O-1 re-measured" is still Resolved **No**. 369 and 380 were promoted together in #1657, so the precondition could not have held.
   - Action: re-take the p50/p95 for both hosts over a window after 380 deployed, then resolve the row.
   - The existing O-1 lines (in context.md, which is about to be rewritten) hold the interpolated figures: means DO 3.95 s / 0.367 s, homelab 0.650 s / 0.0003 s.
2. **The DO measured mean sandbox duration (3.95 s) is about 4–8× the design's t_spawn assumption of 0.5–1 s** (design@a47de0e9:618-628). Duration is not the same thing as spawn time, so this is unverified. Check `deferred{budget}` rows and `analysis.evaluation.run_drain` on DigitalOcean.
3. **Parity evidence before 382 (and before 374, for sector-override strategies) is contaminated.** Whoever reads `analysis.evaluation_parity` for the cutover decision must start the evidence window after 382 deployed.
4. **Shadow-run measurements owed to 367 and 368 were never reported.**
   - 367 D-40 thresholds: dead-tuple > 0.2, handler gate-wait p95, claim/report p99, settle p95; plus PgBouncer queueing (367 context.md:273).
   - 368's shared vendor budget and throughput ceiling (368 design.md:836).
   - `pipeline-jobs.md:100` documents the gauge with no threshold. Once 367 archives, the 0.2 trigger survives only if 367's synthesis keeps it.

Low-weight:
- **Dangling pointers into doomed files:**
  - About 13 references to "design.md §"/D-n in `app/jobs/evaluation*.py`, `app/engine/evaluation_ensure.py` and `app/repositories/strategy_eval_results.py`.
  - About 10 test-module docstrings (`tests/test_evaluation_*.py`).
  - `servicer.py:4427,4450`.
  - `insights.md:4899` (evidence `369…/debate.md`).
  - `context.md:4-5` header links (rewritten anyway).
  - All of these become git-history-only. Suggest the ledger evidence pin a commit (`git show a47de0e9:…`).
- **`evaluation.md:124,127` intraday caveats** are likely stale after 382 (doc drift; see route-out).
- **The Steps 5+6+7 "environment" open items** in context.md were resolved at execute (throwaway PG16, docker buf). Nothing outstanding.

#### Ledger candidates
### insights.md
- [DUP:insights.md:4897] design — post-convergence audits of the consolidated design.md; a gate decision that widens an upstream store.
- [NEW] design
  - Pattern: When a shadow path writes **immutable** rows by reusing a shared live code path, a latent defect found in that shared path during build was fixed as a separate bug feature. That bug feature was made a **hard merge-before** for the shadow feature, rather than diverging from the live path or shipping and fixing later. "Keep parity with live" preserved the parity semantics, and merge-before kept wrong rows from ever being persisted.
  - Evidence: context.md Steps 19+20 OPEN item and the 2026-11-30 decisions (374 hard merge-before-369); merge-order.md row 369←374.
  - Rule it implies: A defect found in a shared path that a new immutable/append-only writer depends on is fixed in its own feature, and that feature merges first.
### fails.md
- [NEW] assumption
  - Mistake: A launch gate was defined on percentiles of histograms whose OTel default bucket boundaries are millisecond-scale while the values are in seconds. All observations fell in one or two buckets, so p50/p95 were interpolations, discovered only while recording the gate. The gate was then satisfied on paper, and production promotion bundled the bucket fix (380) with the feature, so the "re-measure before production" condition was never met.
  - Evidence: 369 context.md O-1 record and the 380 note; merge-order.md:134 (Resolved No); 380 feature.md:25 (same promotion PR #1657).
  - Rule it implies: Before a design names a histogram as a gate or decision metric, check its explicit bucket boundaries against the expected value range. A gate that depends on a fix must not ride in the same promotion as that fix.
- [NEW] assumption
  - Mistake: A parity/shadow feature's "agrees with the live loop" test fed live-loop inputs in test-convenient shapes (dict `definition_json`). In production the live loop received a JSONB `str` and evaluated every strategy as empty. Agreement tests passed while the live comparison baseline was broken.
  - Evidence: 382 context.md:14-16; 369 `tests/test_evaluation_end_to_end.py` (agreement case).
  - Rule it implies: A parity test against a legacy path must feed both paths through their real driver-shaped readers (`real_pg` rows), not hand-built dicts. Before trusting a shadow parity report, verify that the legacy side actually evaluates in the target environment.
  - Note: this overlaps with 382's own archive; tag DUP if 382's synthesis already carries it.
- [DUP:fails.md:4406] config — a new reader file needs a `config-wiring.json` receivers entry (369 S-7 probed and confirmed it at spec time).
- [DUP:fails.md:4102] migration — `migration-rerun` hard-codes the analysis tip (369 bumped it 32→33).

#### Runtime-invariant discoveries (route OUT → /context-constitution)
- **ANALYSIS-* candidate:**
  - `tests/conftest.py` `pipeline_pg` fails if any analysis migration other than `031` contains the text `pipeline_job`, even in a comment.
  - `tests/test_pipeline_boot.py` fails if any `app/jobs/` file contains `job_schedule` or `DurableSchedule`.
  - Both are non-obvious text-match guards (implementation-spec@a47de0e9:257-260).
- **ANALYSIS-* candidate:** inside `job.db()` every await must be a `conn` method or pass `conn=` as a keyword, so repository helpers used from handlers take `conn` keyword-only. Check whether `pipeline-jobs.md` already states this.
- **ANALYSIS-* candidate:** `BoundedTxn` exposes only fetch, fetchrow, fetchval and execute. `INSERT … RETURNING` must be a `fetch`, and multi-row inserts are one statement over `unnest` arrays (implementation-spec@a47de0e9:262-264).
- **findings (doc drift, unverified):** `services/xstockstrat-analysis/docs/evaluation.md:124,127-128` lists intraday live-loop transitions as a parity blind spot and named cause. After 382 the live loop decides only on closed bars.
- **PLAT candidate** (likely owned by 380's archive): OTel SDK default histogram boundaries are millisecond-scale; seconds-valued histograms need explicit buckets.

#### Scenario promotion plan (C-16)
- Source: 71 `@AC` tag lines (@AC-1…@AC-71) in `acceptance.feature`.
- Durable: `services/xstockstrat-analysis/acceptance/strategy-eval-projection.feature` carries 69 (all except 44 and 45) with `@feature-369`. `services/xstockstrat-marketdata/acceptance/strategy-eval-projection.feature` carries @AC-44 (outline) and @AC-45.
- **DUP: 71/71 (promoted as NEW 2026-11-30, now present). NEW: 0. STALE: 0** (no text mentions intraday/forming bars or the old bucket set).
- The 5 operator-approved EXTEND scenarios are present with `@feature-369`:
  - analysis `pipeline-job-graph.feature` ×2;
  - config `pipeline-job-graph.feature` ×1;
  - `fix-analysis-per-symbol-isolation.feature` ×1;
  - `fix-analysis-held-position-drains.feature` ×1.
- Nothing to promote.

#### Excluded (proof the filter was applied)
- 39 numbered steps, per-step files and test counts → implementation-spec and git history; the code is on main.
- FR-1…FR-13 and the 71 scenarios → durable acceptance suites.
- Tables and DDL (migration 033), config keys (063), proto fields (`stored_only` 6 and 3) → migrations, config-governance.md, marketdata.proto, analysis/marketdata CLAUDE.md.
- Job kinds, keys, lanes, passes, budgets, fixed-invariant values, log lines, instruments, read rules, retention, rollback order, accepted risks, the feature 4/5 seam → `services/xstockstrat-analysis/docs/evaluation.md`.
- The load and timing arithmetic of design §15 (kept only as the t_spawn assumption to compare against).
- The objection register O-1…O-22 (resolutions folded into the decisions above).
- Constitution-touched list and PRESERVE rows.
- Tree-freshness deviations; status timeline.
#### Verify round 1 folds

### O-1 sandbox measurement record (verbatim from context.md@a47de0e9:567-584 — baseline for the post-380 re-measure, merge-order.md:134)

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

(The "DO 3.95 s / 0.367 s, homelab 0.650 s / 0.0003 s" pairs elsewhere in this synthesis are duration mean / queue_wait mean per host.)

### Reasons only in the doomed files
- **Capacity arithmetic behind "measure first" (D-27)**: at the sizing ceiling ~56,000 sandbox spawns need ~117 min at 0.5 s/spawn and ~233 min at 1 s/spawn, against 180 min of pass budget (O-20 debate.md@a47de0e9:115; design.md@a47de0e9:618-624). The DO duration mean (3.95 s) vs that assumption is what to check against `deferred{budget}`.
- **Why the job's loaders are strict (D-18 / O-1, debate:39,96)**: the live loop's loaders swallow outages (benchmark bars, PIT fundamentals, snapshot, `declared_formula_fundamentals`). Reused by a write-once job they would permanently commit a wrong decision and possibly a wrong outbox row. So the job has new strict loaders — an outage defers, only true absence keeps hold — and the live-loop bodies are unchanged. Do not "DRY" these into the live loaders.
- **No client timeout on `ExecuteFormula` (D-20 / O-9, debate:41,104)**: a 30 s client deadline would be eaten by sandbox queueing and cause self-inflicted timeouts; only `ComputeIndicator` and `GetFormula` get 30 s, and `ExecuteFormula` is bounded by the work budget.
- **Story / product-spec review decisions**: "Outbox + dry-run dispatcher" (rejected: outbox with no dispatcher; real ledger delivery in shadow) (context.md@a47de0e9:23-24). "All active, parity on overlap" (rejected: live-enabled only; mirroring the legacy universe) (:25-26). "Drop it, cutover adds it": the one-value `analysis.pipeline.outbox_delivery` key (`suppress`) was removed on a C-18 one-value-key concern — **feature 4 (cutover) must add the delivery key** (:56-57; product-spec.md@a47de0e9:272). Parity surface = logs; the operator's held-back fallback was a user-scoped agent MCP tool if logs prove insufficient (:20-22,54-55).
- D-19 (debate:40; O-4 :99): ExecuteFormula NOT_FOUND keeps the decision with the component skipped, PERMISSION_DENIED gives `formula_unreadable` — matches the live loop; failing the whole strategy on NOT_FOUND would drop decisions the live loop still makes.
- D-11 (debate:32): 400 days because it is the readiness window, so stored readiness can equal legacy readiness.
- D-25 / O-10 (debate:46,105): no limiter wait while holding a worker slot — evaluation slots would tie with held data jobs and cut the next session's data-stage passes.
- D-21 (debate:42): non-transient indicators gRPC codes become `evaluation_failed`, not a deferral.
- O-6 (debate:101): one intraday live entry keeps the live loop in position for weeks, so raw mismatch counts are not cutover evidence.
- Promotion facts: 369 reached main-dev via #1655; production promotion #1657 (`9ac340dc`) carried 369, 375 and 380 together.
