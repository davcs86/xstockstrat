# Context: pipeline-job-graph  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (1), fails.md (2) — see the 2026-12-02 entries keyed `pipeline-job-graph`.
**Scenario promotion (C-16)**: All 18 source `@AC-*` are DUP in services/xstockstrat-analysis/acceptance/pipeline-job-graph.feature (plus four design-named EXTEND scenarios). No writes.
**Pruned artifacts**: product-spec.md, recon.md, debate.md, design.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/367-pipeline-job-graph/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: none.
**Open threads**: pipeline-jobs.md:3-4 and 7 code/test comments (job_graph.py:21,:378; retention_prune.py:8; pipeline_jobs.py:12,:131; test_job_handler_contract.py:1; test_pipeline_jobs_real_pg.py:32) point at the deleted design.md and need repointing in a code PR; the 16 accepted risks missing from pipeline-jobs.md § Accepted risks should move there. Three ANALYSIS-* job-graph invariants (job.db()-only access, bounded_txn, row-lock modes) are routed to /context-constitution and the merge-order 367↔345 note can be retired.

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

Citations to files that will be deleted use `@a47de0e9`. The surviving durable homes are `services/xstockstrat-analysis/docs/pipeline-jobs.md` (the runbook page for operators), the analysis `CLAUDE.md` § Pipeline job graph, the acceptance suites and the code.

**What (in hindsight)**: Analysis now has a durable Postgres job graph (migration `031`) with fenced, heartbeated leases, and the worker runs inside the analysis process. Its only shipped job kind is the daily `pipeline.retention_prune`. The operator chose that so the core runs in production from day one. 368 (data stage) and 369 (evaluation) then built on it without changing the claim SQL (369 design §14). The design took 12 adversarial rounds; the operator lifted the 5-round cap. The build had 19 steps. Three changes went outside the plan: one design correction forced by asyncpg (the reset callback) and two small repository changes (`park` sorts its children, `claim(lane_held=)`).

**Why (irrecoverable rationale)**:
- **Leases reverse the 156/158 ruling.** That ruling, `insights.md:2098-2114`, said "no lease on an `instance_count:1` service". Program decision D-11 reverses it: single-instance constraints are removed (context.md@a47de0e9:16-19).
  - The failure that ruling cited (a lease taken before a crash wedges the work for the whole ~1 h hold) is handled by heartbeat expiry plus a short lease. Bounds are `[45,600]` s, the default is 60, and takeover is about `lease_seconds` + 10 s (+4 s lag) (product-spec@a47de0e9:146-151).
  - The 158 "no lease/CAS" note in the analysis `CLAUDE.md` still applies to `DurableSchedule` only.
- **The prune is the first job kind ("go with B").** A core that migrates nothing would have no consumer under C-18 and "minimum that solves". Making the prune a real job kind fixes that.
  - Rejected: (a) test-only job kinds; (c) merging this feature with program feature 2 (context.md@a47de0e9:20-29).
  - `worker_enabled` defaults to `true` because a prune that needs an operator step would not exercise the core. The author inferred this and the operator then confirmed "Default true" (context.md@a47de0e9:31-33,51).
- **A separate control pool of 2 (D-16).** Control SQL could not share the service pool: RPC paths acquire freely and would starve heartbeats past the lease.
  - The control pool adds no backend slot because pooled client connections are not backend slots (F-06).
  - Lanes and dependency edges have no consumer yet. They stayed in scope because the program plan fixes them as the core contract, and the adversary was told to test that (product-spec@a47de0e9:164-166).
- **Fixed constants versus config keys (F-07).** Timing values are recorded invariants, not keys. Only safety-independent tunables became keys, and the reader clamps them (D-25/D-36). Reason: cross-key relations such as lease vs concurrency, or `max_attempts=1` making a lease expiry during a deploy fatal, cannot be enforced by bounds or `CROSS_KEY_ORDERING` (debate@a47de0e9:132 O-13).
- **Heartbeat and report have no expiry test.** The heartbeat and report predicates test token and state, not expiry, so "expiry alone does not end a lease; a reap does" (D-54). A late heartbeat on an unreaped lease therefore succeeds by design (debate@a47de0e9:82).
- **Only the prune keeps `FOR UPDATE`.** It needs a delete to conflict with a park's `FOR KEY SHARE` on a child. Claim, reap, settle and the recovery SQL use `FOR NO KEY UPDATE` so parks never hide or stall them (D-55, D-52, D-60; debate@a47de0e9:80,83,88).
- **The unordered prune can be costly.** A batch's cost grows with the edges its rows cascade, not with the 500-row batch size. A wide parent deleted before its children can exceed the 30 s block and roll the whole batch back (O-80, debate@a47de0e9:199).

**Rejected alternatives & why** (debate@a47de0e9:96-113; the R-IDs were also listed in design@a47de0e9:557-579):
- **R-1, advisory locks** (the 311 pattern the program plan named). Redundant with SKIP LOCKED plus token fencing. Recon and the product spec had both listed transaction-scoped advisory locks as "work through PgBouncer" (product-spec@a47de0e9:130; recon@a47de0e9:150-154); the debate overturned that option.
- **R-2, LISTEN/NOTIFY wake-ups.** Not available through PgBouncer transaction mode.
- **R-3, one metric name per lane.** Breaks the per-lane series.
- **R-4, a third maintenance lane.** The spec defines two lanes.
- **R-5, releasing leases at shutdown.** Database I/O inside a cancellation handler (the fix-python-loop-supervision trap).
- **R-6, claim takes expired leases directly.** Loses the clean count of expired attempts.
- **R-7, a `claim_seq` fencing-token fallback.** Not needed on PG16/PG18.
- **R-8, `is_transient_db_error` as the classifier.** A transient allow-list is a recorded misuse. Recon had listed it as a reuse pattern (recon@a47de0e9:55-56).
- **R-9, one `asyncio.Lock` for all job-graph SQL on the service pool** (the round-1 design). Its FIFO wait is unbounded and starves heartbeats.
- **R-10, a single control connection with a priority scheduler.** Saves no backend slot and adds a scheduler.
- **R-11, raising `DB_POOL_MAX` and partitioning with semaphores.** RPC paths would still starve control operations.
- **R-12, waking the parent inside the child's report as the only mechanism.** Under READ COMMITTED two last children can each miss the other.
- **R-13, asyncpg's client-side `timeout=` cancel.** Unproven through PgBouncer.
- **R-14, deferring a stop until the handler leaves its database block.** The cancel can land in the next transaction.
- **R-15, a `result JSONB` column or child-state read.** No reader.
- **R-16, merging maintenance steps into one transaction.** A settle error would stop every reap.
- **R-17, freeing an unresponsive handler's slot.** `worker_concurrency` would stop being an honest bound.
- **R-18, a name-matching contract test.** Too broad.
- **Superseded decisions** (the "design said" halves, gone once debate.md is deleted):
  - D-34 heartbeat period = lease/6 → fixed 7.5 s (P-3). Reason: lowering `lease_seconds` 600→45 at runtime while the heartbeat sleeps on its old 100 s period lets a new job self-fence, and `run_supervised`'s sleep cannot be woken (O-56).
  - Closed-form worst-case figures of 170 s, 322 s and about 445 s → the bounding invariants (P-2, O-55).
  - Slot released on the handler task → slot released on the runner task (P-1). Otherwise a failing report path grows the lane queue without bound (O-54).
  - Recon's "settings reader at step 4" → config unit first, because the whole-tree wiring gate fails on a key that is seeded but unread.
  - A rejected P-3 alternative: move the heartbeat wait into the tick, woken by `cfg.on_change` (debate@a47de0e9:213).

**Scars & gotchas (build-time)**:
- **asyncpg 0.31 runs its own rollback first.** `PoolConnectionHolder.release` runs `Connection._reset()` (ROLLBACK plus a loop-exception-handler report) before the `reset=` callback. So a "raise if released in a transaction" callback can never fire (impl-spec@a47de0e9:1631-1641).
- **A test spy that hung.** Wrapping `PoolConnectionProxy.execute` by attribute assignment hung the test. The fix was a `sent` spy on `asyncpg.Connection` (context.md@a47de0e9:483-484).
- **The design's sort did not protect `park`.** The design sorts children in `validate_wait_on`, but `park` relied on its caller's order, and the opposite-order-parks gate test exposed it. The repository now sorts by key itself (impl-spec@a47de0e9:1642-1647).
- **CI red from a virtual-clock assertion.** A test asserted `virtual_time.now - start <= 8` right after `advance(8)`. With CI's loop-time origin, `(t+8)-t` came out as `8.000000000000007`. The fix records the operation's own completion time with a done-callback, and the test pins a non-round origin (context.md@a47de0e9:710-718).
- **Sandbox tooling.**
  - A bare `uv run pytest` resolved a pytest outside the service venv; use `--extra dev`.
  - CLI import checks need a `gen` symlink on `PYTHONPATH`.
  - The stored-set regeneration needs a throwaway PG16 under a `mkdtemp` in `/tmp` (Unix socket path limit) (impl-spec@a47de0e9:166-168,1622-1651).
- **Four pins that design and recon missed.**
  - `migration-rerun.py:1114` analysis tip.
  - `test_config_zero_clamps.py` `AC6_ROWS==FR3_KEYS`.
  - The `test_supervision.py` `spawn(` count.
  - `test_analysis_tick_telemetry.py` covering every `Loop` member.
  - These forced the atomic step units 1+2+3, 15+16 and 17+18 (impl-spec@a47de0e9:91-96).
- **One unexplained failure.** One full-suite run in Step 8 had a single failure that five reruns did not reproduce. Its name was lost to an output filter and it was not attributed to this feature (context.md@a47de0e9:516-517).

**Permanent deviations (shipped contradicts design)**:
- **Control-pool reset.** Design said the `reset` callback "sends no query and raises if a connection is released inside a transaction" (design@a47de0e9:100-101; D-36). Shipped: `control_pool_reset` is a no-op. Because: asyncpg 0.31 rolls back first. Operator ruling "Adopt asyncpg's behaviour"; it was re-pinned as two tests.
  - The round-3 objection O-41 had rejected a no-op reset on the grounds that it would pin a pooler backend mid-transaction (debate@a47de0e9:160). That concern is moot only because asyncpg's own pre-reset rollback does the job.
- **Who sorts park children.** Design said `validate_wait_on` sorts before park. Shipped: the repository `park` also sorts. Because: the lock order must be deterministic for any caller.
- **`claim(lane_held=)`.** Design was silent. Shipped: `claim` has the keyword, because the claim tick re-reads `worker_enabled` after taking the lane (impl-spec@a47de0e9:1653-1657).
- **Post-approval wording corrections (D-61), no mechanism change.**
  - `prune_batch` is a module-level function, not a method, so a handler never holds a repository object.
  - The runner-versus-heartbeat test is an engine test (Step 12), not one that gates the engine.
- **Config migration `061`, not `060`** (C-07 override). 345 was specced first and keeps `060`.

**Cross-feature signal**:
- **368 and 369 reused the contract unchanged.** 369 avoided hazards H1/H2 and executor threads by construction (no handler returns a `Verdict`, no executor, separate report transaction; 369 design.md:37,333). Those hazards are still unresolved for any future handler.
- **Merge-order overlap rule.** A prose merge-order note is not a waiver of the overlap rule ("Rename one before executing"). A conditional `Blocking Dependencies` row with `Resolved=No` would have made `/sdd-execute` warn until 345 launched, contradicting the operator's "neither waits". The only clean fix was a renumber (context.md@a47de0e9:325-361).
- **C-16 EXTEND cases have no tag convention.** Promoted EXTEND scenarios carry a comment naming the rule they extend (context.md@a47de0e9:698-699).

**Deferred follow-ons** (not resolved by this feature):
- **Program feature 3 (369) shadow-run measurements and revisit thresholds.** These exist only in design@a47de0e9:601-606 and D-40 (debate@a47de0e9:68), and 369 adopted only the dead-tuple gauge:
  - attempts/s against the slope of `ready_depth`;
  - handler-gate wait p95 > 1 s → revisit the gate or `DB_POOL_MAX`;
  - heartbeat duration p99 > 1.5 s;
  - claim and report duration p99;
  - settle p95 > 100 ms, or > 10 000 waiting parents → adopt a child-driven settle alongside the sweep;
  - `n_dead_tup/n_live_tup` > 0.2 on `pipeline_jobs` → set per-table autovacuum;
  - PgBouncer queueing through `db.duration{phase=wait}` (untestable in CI).
- **Hazards H1/H2 for any in-transaction report** (D-33; debate@a47de0e9:61,142):
  - H1: the heartbeat blocks on its own instance's row lock.
  - H2: false rejection and a double count.
- **Executor-thread handlers.** They free their slot on cancellation while the thread keeps running. Not forbidden by the contract test (design@a47de0e9:625-627).
- **Requeue RPC** (program feature 4). Until then recovery is the manual SQL in `pipeline-jobs.md`.
- **Same-kind dependencies** are impossible under the kind DAG. The named relaxation is a dynamic cycle check in park (D-35).
- **2 s event-loop lag tolerance.** Revisit the 45 s lease floor if logged timer lateness exceeds it (design@a47de0e9:593-594).
- **Raising the analysis instance count** (program feature 8).

#### Unresolved operational follow-ups
**Substantive:**
- **Accepted risks missing from `pipeline-jobs.md`** § Accepted risks (it lists 5 of the design's 21 Open Risks; design@a47de0e9:583-637). Missing:
  - a report whose ack was lost is under-counted once and causes a spurious `report_rejected`/`lost_heartbeat`;
  - a claim whose ack was lost leaves jobs `running` under orphan tokens, costing one attempt each;
  - a terminal backlog > 600 s/day delays the `succeeded` prune;
  - a deterministically failing report re-runs the job until `dead` with `last_error='lease_expired'`, and the cause is only in the ERROR log;
  - a handler that crashes the process is re-run at once, up to `max_attempts`;
  - a report still unacknowledged after 300 s re-runs completed work;
  - reversing a `child_kinds` edge between versions can create a wait cycle during deploy overlap, because each instance checks only its own registry;
  - the wide-parent cascade cost (O-80, above).
  - These are carried in this synthesis; the doc should eventually absorb them.
- **Dangling pointer.** `services/xstockstrat-analysis/docs/pipeline-jobs.md:3-4` says "Design and rationale: …/367-pipeline-job-graph/design.md", which archiving deletes. Repoint it to this context.md's Archive Synthesis.

**Low-weight:**
- The `merge-order.md:489-498` "Config seed number: 367 ↔ 345" note is fully resolved (both launched) and can be retired.
- The analysis `CLAUDE.md` 158 line "No lease/CAS fencing is added (`instance_count:1` trap)" is still correct for `DurableSchedule`, but could be read as platform-wide. Consider a pointer to D-11.

#### Ledger candidates
### insights.md
- [DUP:docs/roadmap/ledger/insights.md:4882] design — per-round lenses (mechanism, document audit, row-lock matrix, (phase, event) table, numeric-claim sweep, reading as spec author / test writer / operator).
- [DUP:docs/roadmap/ledger/insights.md:4887] reuse — virtual-time `advance()` fixture plus a fake repository on the same clock.
- [NEW] design
  - Pattern: An earlier ledger rule ("no lease on an `instance_count:1` service", `insights.md:2112`) was safely reversed. The cited failure (a pre-run lease wedging work for its whole ~1 h hold) is specific to long, unrenewed holds. A short heartbeated lease (45–600 s, renewed every 7.5 s), fenced by a token and reaped on expiry, bounds the wedge to about `lease_seconds` + 10 s. That makes leasing correct once multi-instance is a goal.
  - Evidence: product-spec@a47de0e9:146-151; context.md@a47de0e9:16-19; `pipeline-jobs.md` § Timing.
  - Rule it implies: When reversing a ledger rule, restate the failure it cited and show the new mechanism bounds that exact failure; the 2112 rule stands for long, unrenewed, single-instance holds only (no new ID).
### fails.md
- [DUP:docs/roadmap/ledger/fails.md:4270] assumption — closed-form worst-case bounds wrong three times; guard evaluated on an older snapshot than the lock.
- [DUP:docs/roadmap/ledger/fails.md:4275] assumption — asyncpg `reset=` callback ordering.
- [NEW] assumption
  - Mistake: A virtual-time bound test asserted `virtual_time.now - start <= 8` right after `advance(8)`. That measures the clock, not the operation, and with CI's loop-time origin the float difference was `8.000000000000007`, so the test failed only in CI. A sibling assertion (`now - started <= 14`) was tautological.
  - Evidence: context.md@a47de0e9:710-718 (PR #1639, commit `43bb05e`); `services/xstockstrat-analysis/tests/test_job_graph_worker.py` (`test_a_control_lane_operation_lasts_at_most_eight_seconds`).
  - Rule it implies: In virtual-clock tests, record the operation's own completion time (done-callback) and compare that; pin a non-round clock origin locally so float error shows before CI.
- [NEW] assumption
  - Mistake: A merge-number collision (config `060`, 367 vs 345) was "resolved" twice by records the overlap gate does not accept. First a `Blocking Dependencies` row with `Resolved=No`, which would warn 367's integration PR until 345 launched and contradicted the operator's "neither waits". Then a non-blocking prose note, which the next scan still failed ("Rename one before executing"). Only a renumber closed it.
  - Evidence: context.md@a47de0e9:309-361; `docs/roadmap/features/merge-order.md:489-498`.
  - Rule it implies: Resolve a migration-number collision at review by renumbering the later-specced feature; neither a conditional row nor a prose note satisfies the overlap rule.

#### Runtime-invariant discoveries (route OUT → /context-constitution)
- **ANALYSIS-* candidate (none exists yet for the job graph).** `job.db()` is a handler's only database access; handlers in `app/jobs/` never import asyncpg, `read_budget` or the job repository (except `prune_batch`), and never catch `BaseException`/`CancelledError`/`AttemptStopped`. Any repository call without `conn=` from another caller joins the control-lane FIFO and voids the takeover bound (design@a47de0e9:362-363). This is enforced by `tests/test_job_handler_contract.py`, but the "voids the bound" consequence is not written anywhere durable.
- **ANALYSIS-* candidate.** No asyncio cancellation bounds job-graph database I/O. Only `bounded_txn` (server `SET LOCAL statement_timeout`, plus a client terminate at deadline + 2 s, plus a COMMIT-tag check) does. Reason: Postgres answers COMMIT on a failed transaction with the tag `ROLLBACK` and no error, so a handler that swallowed a statement error would otherwise record silent success (O-35, debate@a47de0e9:154).
- **ANALYSIS-* candidate.** Row-lock modes are load-bearing. Only the prune takes `FOR UPDATE`; claim, reap, settle and recovery use `FOR NO KEY UPDATE` so a park's `FOR KEY SHARE` never stalls them. Strengthening any of them reintroduces park starvation (D-52, D-55, D-60).

#### Excluded (proof the filter was applied)
- FR-1..FR-9, Design Constraints and Out of Scope → `acceptance.feature` (kept) and the durable suites (`services/xstockstrat-analysis/acceptance/pipeline-job-graph.feature`, the config suite, `platform.feature`).
- The schema, indexes, state table and SQL shapes → migration `031`, `app/repositories/pipeline_jobs.py`.
- The fixed timing constants, takeover figure, manual recovery SQL, what to watch and the "not running" checklist → `pipeline-jobs.md`.
- Config keys, defaults and bounds → migration `061`, the analysis `CLAUDE.md` § Config Keys, `config-governance.md`.
- The telemetry instruments and labels → `app/telemetry.py`, the analysis `CLAUDE.md` § Observability.
- The 19 numbered steps, per-step TDD red/green logs and verification greps → git history (PR #1639).
- O-1..O-85 objection prose that only closed into a D-n now reflected in code; the design-round timeline; the review-round warning lists (W/N items, all applied).
- recon.md's codebase map and reuse list (all derivable from code). Only the rejected recon options (advisory locks, `is_transient_db_error`) were kept above.

#### Verify round 1 folds
Reasons behind fixed numbers and guards (the code holds only the values — do not "simplify" these away):
- **Lease floor 45 s**: at 45 s a holder survives two consecutive failed renewals and a 26 s pooler stall; at 60 s four and 41 s. Before the first renewal these drop to two/19 s and three/34 s, because a claim ack may take up to 7 s (design@a47de0e9:325-329; D-48 debate@a47de0e9:76; earlier criterion D-34 :62).
- **Prune stops starting batches after 600 s** (`PRUNE_SELF_STOP_S`): otherwise a large backlog runs into the 900 s attempt deadline, burns attempts and ends `dead` — a false alarm. The stop spreads a backlog over several days (design@a47de0e9:375-376; O-62 debate:181; D-50 :78).
- **`fillfactor = 70`** on `pipeline_jobs`: heartbeats touch only the unindexed `lease_expires_at`, so they can be HOT updates; every other transition is non-HOT because `state`, `next_attempt_at` and `finished_at` are indexed (D-27 debate:55; O-18 :137).
- **Claim only takes kinds this process has handlers for**: keeps a DigitalOcean rolling deploy safe while old and new instances overlap (D-4 debate:32; recon@a47de0e9:141-144). `pipeline-jobs.md` states the effect, not the reason.
- **The database clock decides lease expiry**: instance clock skew would otherwise shorten or extend leases (D-2 debate:30; recon:162-163).
- **Child cap 10 000**: the earlier 1 000 could reject the program's planned run-level barrier (O-32 debate:151).
- **Executor-thread handlers are not forbidden** because evaluation handlers will need executors (design:625-627).
- **Contract-test limit (add to the missing accepted risks)**: the handler contract test forbids handler code that suppresses cancellation, but not library code that does, so an all-slots-held stall can still come from a library (design:622-624).
- Accepted PgBouncer queueing: a control operation's `BEGIN` can queue at PgBouncer behind another service's transaction, bounded only by the client timer; accepted because a missed heartbeat costs duplicate work and one attempt, never a double-recorded result (design:105-108; O-20).
- Prune order and shape: terminal states other than `succeeded` are pruned first so a succeeded backlog cannot starve them (O-70, D-52); the prune is an unordered DELETE per state because a CASE cutoff cannot use the index and `ORDER BY finished_at` cannot use its order (O-30, O-43); reap has no `LIMIT` because its candidates are bounded by slots held plus claims whose ack was lost (design:130-132).
- **No per-subject serialization**: the graph guarantees only uniqueness per (kind, subject, epoch); a handler must not assume serialization (product-spec@a47de0e9:162-163).

Scenario promotion (C-16): all 18 source @AC scenarios are DUP in `services/xstockstrat-analysis/acceptance/pipeline-job-graph.feature` (lines 16-136, identical text, `@feature-367`). Four extra `@feature-367` regression scenarios (analysis :145, :160; config `pipeline-job-graph.feature`:9; `platform.feature`:2938) are design-named EXTEND cases with no source @AC.

#### Verify round 2 folds
- **Why a prune batch is two statements (O-74 → D-56; debate@a47de0e9:193,:84; design@a47de0e9:159-168)**: the unfinished-parent guard was once checked against the DELETE's own snapshot. A park could commit an edge to a finished child after that snapshot but before the prune locked the row, so the child was deleted, the committed edge cascaded away, and the waiting parent was woken wrongly or never settled. Hence lock first (`SELECT … FOR UPDATE OF j SKIP LOCKED`), then a DELETE that repeats the guard under a snapshot taken after the locks are held. Collapsing it into one DELETE reintroduces the bug; no code comment says so.
- **Why park locks its parent `FOR NO KEY UPDATE` (O-75 → D-57; debate:194; design:136-137)**: `FOR UPDATE` deadlocks with a grandparent's park, which holds `FOR KEY SHARE` on that parent as its child. Add it to the lock-mode invariant alongside claim/reap/settle/recovery.
- Self-fence and the 900 s deadline stop only a *running* handler (O-71 → D-54; debate:190): stopping an attempt whose handler already finished would discard a finished result that the same wait may still report.
- Recovery SQL is guarded and ordered because an unguarded or unordered run lets settle wake a parent over zero edges (O-78, O-81; debate:197,:200); `pipeline-jobs.md` keeps the order and the guards, not this failure story.
- **More dangling `design.md` pointers in code/test comments** (all under `services/xstockstrat-analysis/`): `app/engine/job_graph.py:21` (§ Build order), `:378` (§ Worker runtime); `app/jobs/retention_prune.py:8` (§ Build order); `app/repositories/pipeline_jobs.py:12` (§ Build order), `:131` (§ Settle); `tests/test_job_handler_contract.py:1` (§ Handler database contract); `tests/test_pipeline_jobs_real_pg.py:32` (§ Retention prune, manual recovery). The archive PR is docs-only, so these stay; they resolve via `git show a47de0e9:docs/roadmap/features/367-pipeline-job-graph/design.md`. The "§ Build order" pointers are misleading anyway (that section, design:484, covers D-13 test clocks, not the timing constants). Open thread: repoint them in a code PR.
