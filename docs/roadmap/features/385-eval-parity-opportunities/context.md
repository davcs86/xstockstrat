# Context: eval-parity-opportunities

**Feature**: `docs/roadmap/features/385-eval-parity-opportunities/feature.md`
**Product Spec**: `docs/roadmap/features/385-eval-parity-opportunities/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/385-eval-parity-opportunities/implementation-spec.md`

---

## Session 2026-12-01 — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from user story.
- Origin: 381 `pipeline-cutover` operator decision P (2026-11-30) — the comparator and opportunity
  builder move to this precursor; 381 is design-approved (rev 26, `ebb88f07` on
  `feature/pipeline-cutover`). 381 design §§ 2 and 4.2 are binding inputs (D-19); a deviation here
  reopens 381 § 2.
- 381's `@AC-13` (the gate evaluation) is this feature's `@AC-13`, kept at the same ID on purpose.
- Gate scope follows 381 D-55: only homelab staging and DO staging exist; no production.
- Known traps surfaced from the ledger: `fails.md:4067` (migration renumbering), `:4114` (parity from
  raw DB form), `:4271-4273` (bounds as invariants).

## Session 2026-12-01 — sdd-review product-spec

- Product spec approved. Status: draft → spec-ready. Tree: feature/eval-parity-opportunities @ 4516ffc3 + review fixes.
- Review run inline by the pipeline fork (no subagents available in a fork): criteria 1–11 ✓ after fixes;
  trading-domain checks skipped (non-trading feature).
- Fixes: DB migration strategy stated (C-07); AC-14 made concrete (ENTER); AC-24 made observable;
  Open Questions marked DEFERRED to `/sdd-design` per the user's 2026-12-01 instruction "Go all the SDD
  pipeline to implement 385" — each is a design-gate ruling (C-16 sign-offs, kill switch, session_date
  type, 10-session window counting, legacy window discriminator).
- Warnings:
  1. `packages/proto` is listed under Affected Services but is a package, not a registry service (C-01, advisory).
  2. Overlap: 330 `fix-live-enrich-ttl-seed` (in-progress) also modifies `xstockstrat-analysis` — coordinate merge order.
  3. Overlap: 381 `pipeline-cutover` (design-approved, on its feature branch) touches the same tables
     (`data_stage_users`, `analysis.opportunities` reads) and takes the analysis migration after this one (381 S-4).
- Proto: `Opportunity` max field today is 25, so field 26 is free on main-dev.
- Recommended design depth: full (proto + schema migration + binding 381 contract).

## Session 2026-12-01 — sdd-design (Phase 0 + Phase 1, rounds 1–2; at the approval gate)

- Phase 0 Recon: wrote recon.md (Tree feature/eval-parity-opportunities@56cfecf2 ⊇ origin/main-dev@8ee1b603;
  services: analysis, packages/proto; reuse: 369 parity-handler shape, `compute_readiness_row`,
  `live_coverage`, `_action_for`, universe block-chunked writes). Discovery and both debate roles ran
  inline in the pipeline fork (no subagents in a fork); the parent runs an independent adversary pass.
- Phase 1: 2 full rounds; debate.md D-1…D-15, R-1…R-5, O-1…O-13. design.md written as a DRAFT at the
  gate (not approved). Status unchanged: spec-ready.
- Open user rulings: Q-1 stale legacy rows (381 § 2.3 binding-input deviation), Q-2 readiness sample
  interpretation (381 § 2.2), Q-3 C-16 classification of 368 rows (381 § 2.1 says CHANGE; promoted
  scenarios test watchlist → PRESERVE + EXTEND), Q-4 the remaining 368 sign-offs (:304 PRESERVE,
  :439 EXTEND), Q-5 kill switch, Q-6 session_date type, Q-7 where the 10-session window is counted.

## Session 2026-12-02 — design gate: user rulings folded (still at the gate, not approved)

- HEAD confirmed `053d83d9` == origin before editing.
- **USER RULINGS** (verbatim, via the coordinator): Q-1 "not_comparable{stale}, in ratio (Recommended)" → D-16;
  Q-2 "Round-robin to 100 (Recommended)" → D-17; Q-3+Q-4 "Sign as listed (Recommended)" → D-18;
  Q-5 "Reuse existing (Recommended)" → D-19; Q-6 "string YYYY-MM-DD (Recommended)" → D-20;
  Q-7 "counts flag + documented SQL (Recommended)" → D-21.
- **C-16 SIGN-OFF, signed 2026-12-02** (`services/xstockstrat-analysis/acceptance/symbol-data-stage.feature`):
  `:37` `@AC-3` PRESERVE; `:325` `@AC-44` PRESERVE; EXTEND with 385 AC-3/AC-4; `:304` `@AC-41` PRESERVE;
  `:439` `@AC-62` EXTEND with 385 AC-10/AC-11. 381 § 2.1's CHANGE labels corrected to PRESERVE + EXTEND
  (labels only).
- **381 binding-input amendment (D-16)**: 381 § 2.3 gains `not_comparable{stale}` (in the 0.8 denominator)
  and the add-up rule gains it; **D-17** is the ruled reading of 381 § 2.2. Exact text in design.md
  Appendix; the coordinator mirrors it onto `feature/pipeline-cutover`.
- **Gate evidence (D-21)**: deploy-hold start/end are recorded in 381's `context.md`; the streak query
  lives in `services/xstockstrat-analysis/docs/evaluation.md`.
- acceptance.feature: AC-25 (stale bucket), AC-26 (round-robin reaches 100 with 2 strata). debate.md:
  D-16…D-21; O-1, O-2, O-3, O-9, O-10, O-11 closed. product-spec Open Questions resolved.
- Status unchanged: spec-ready. Independent adversary pass pending.

## Session 2026-12-02 — design rev 3: first independent adversary pass applied (still at the gate)

- HEAD confirmed `50f89a14` == origin before editing.
- **USER RULINGS** (verbatim, via the coordinator): "Projection bucket + 0/0 muted (Recommended)" → D-22;
  "Blend-specific coverage (Recommended)" → D-23; "Stored-only + redraw on failure (Recommended)" → D-24
  (supersedes D-10); "Per-user stale + carried bucket (Recommended)" → D-25 (REOPEN of D-16's
  discriminator, user-accepted; bucket and in-ratio placement stand).
- 381 amendments to mirror onto `feature/pipeline-cutover`: design.md "Appendix additions — rev 3" (§ 4.2
  rules 1, 3, 4, 6; § 2.2 bars/sample; § 2.3 stale/carried/paired_with_marker, pinned denominator and
  add-up). The rev-2 Appendix D-16 text is superseded by the rev-3 § 2.3 text.
- Reviewer spec fixes 7–17 applied (debate.md O-14…O-24, attributed to the reviewer): enqueue window
  (S+1) 07:00–13:00 NY with WARNs and no backfill; `conn=conn`; builder signature; per-loader timeouts,
  evaluator `component_sem=None`, per-aspect budgets; sample stratum includes user, take-once, rule by
  `in_position`, current fingerprint, `not_comparable{definition}`; `_action_for` fall-through (AC-28);
  raw muted mapping and system-only fundsignal; `migration-rerun.py:1114` bump; owner metadata and
  `SYSTEM_IDENTITY` skip; `signal_snapshot` once per final outcome; report records `signals_truncated` users.
- acceptance.feature: AC-19 and AC-25 rewritten (finality on late runs; per-user stale with Dec close
  21:00Z); AC-27…AC-32 added; builder name unified as `projection_opportunities(…, conn=conn)`.
- Status unchanged: spec-ready.

## Session 2026-12-02 — design rev 4: second independent adversary pass applied (still at the gate)

- HEAD confirmed `77ec4558` == origin before editing.
- **USER RULINGS** (verbatim, via the coordinator): "Stamp T_full in legacy (Recommended)" → D-26
  (REOPEN D-25 and 381 § 2.3 healed, user-accepted); "Filter on pre-deny coverage (Recommended)" → D-27
  (REOPEN D-23 and 381 § 4.2 rule 1, user-accepted).
- D-26 adds a **legacy write-path change** to 385's scope: `_replace_and_stamp_compute_state` always opens
  the transaction and stamps `opportunity_compute_state.computed_at = now()` (new `stamp_full`) for every
  full compute; stale = T_full < S's `data_stage_runs.done_at` (chosen over `closed_at`: a compute between
  close and data-stage end may lack S's stored bar; the 00:00Z refresh lands after `done_at`). C-16
  PRESERVE (grep: no scenario names the table; production reads only `valid_until` and the cursor).
  `real_pg` test AC-33 (`fails.md:576`).
- Reviewer fixes 3–13 applied (debate.md O-25…O-35): row-walk table and new buckets; D-24 splice removed
  (stored_only + `has_session_bar`, loaders re-implemented in the port); redraw triggers, per-pair timeout
  and cap 100; deny/cooldown traces verified unmodified; enqueue on `closed_at` before `if parity: return`
  with an epoch table bounding first-deploy sessions; retry idempotence; telemetry result values; ACs
  AC-33…AC-46 (AC-23 → `counts = false`, AC-25/AC-27 on the real write path, AC-26 single-user);
  appendix consolidated (superseded D-16 text deleted); `signal_snapshot` counted after the users commit;
  migration and `migration-rerun.py:1114` bump.
- 381 amendments to mirror: design.md "Appendix — exact amendment text for 381 (current)".
- Status unchanged: spec-ready. Third independent pass pending.

## Session 2026-12-02 — design rev 5: D-28 restructure + third independent pass (still at the gate)

- HEAD confirmed `d66acddc` == origin before editing.
- **USER RULING** (verbatim, via the coordinator): "Compute legacy at close (Recommended)" → D-28. The parity
  job is split: `evaluation.legacy_parity_opportunity` at evaluation close (in-process
  `_compute_opportunities(…, observe_only=True)` through a read-only `LegacyOpportunityPort`, compared
  on the spot with `projection_opportunities`); `evaluation.legacy_parity_readiness` stays at 07:00 NY.
  D-16, D-25 and D-26 are superseded (rows marked, not deleted); the stale/carried/healed/window buckets,
  the T_full legacy write-path change and the epoch table are withdrawn; AC-25, AC-27, AC-33, AC-34,
  AC-35 and AC-46 are retired (IDs not reused).
- **C-11 deviation recorded**: a named, read-only DB-contract exception for
  `evaluation.legacy_parity_opportunity` only, allow-listed in `tests/test_job_handler_contract.py` and
  proven write-free (AC-51). Side effects enumerated in design § 5a; the only state mutation
  (`_log_live_only_shortfall`) is neutralized by `observe_only`. The exception ends with 381.
- Third-pass reviewer fixes 3, 4, 7–12, 14 (moot), 15 applied (debate.md O-36…O-46).
- acceptance.feature: AC-17, AC-36, AC-37, AC-41…AC-44 rewritten; AC-47…AC-54 added.
- 381 appendix replaced: § 2.1 job split, § 2.3 (D-28), § 4.2 rule 7 (readiness source).
- Status unchanged: spec-ready. Fourth independent pass pending.

## Session 2026-12-02 — design rev 6: fourth independent pass + D-29 (still at the gate)

- HEAD confirmed `4fa82327` == origin before editing.
- **USER RULING** (verbatim, via the coordinator): "All outside the ratio (Recommended)" → D-29:
  `legacy_only{signal_snapshot_diff|binding_changed|strategy_after_run}`, `projection_only{held_changed|binding_changed}`
  and `not_comparable{rotation_carried}` sit outside the 0.8 ratio and are listed in the report.
- Reviewer fixes 1–8 (debate.md O-47…O-54; O-45's derivability part reopened on evidence):
  - `observe_only` returns an `Observation`;
  - drift is symmetric, and the input gap is stated honestly;
  - C-11 is enforced as a file-keyed lint, with the port in `app/engine/` and AC-48 (`real_pg`) as the
    write-freedom proof;
  - budgets are pinned: `OPPORTUNITY_BUDGET_S = 840` (superseded by rev-7 fix 2: start rule `elapsed ≤ 470 s`), `PER_USER_COMPUTE_S = 300`, and the window is
    re-checked at handler start;
  - side effects added: `_sector_cache`, the marketdata warm set, `GetFundamentalsMulti`, and the
    isolation ERROR. `component_sem=None` replaces the interactive semaphore;
  - `legacy_session` user guard, with start skew as an Open Risk;
  - the ≥ 50 floor risk now covers the opportunity aspect too;
  - the carried-row discriminator is the stored `computed_at`.
- acceptance.feature: AC-48 and AC-51 rewritten; AC-55…AC-60 added. The 381 appendix § 2.3 text is replaced.
- Status unchanged: spec-ready. A fifth independent pass is pending.

## Session 2026-12-02 — design rev 7: fifth independent pass (APPROVE-WITH-CHANGES, converged)

- HEAD confirmed `e9cf8d8d` == origin before editing. No new user ruling.
- Fifth independent pass: **APPROVE-WITH-CHANGES**; the design is judged converged. Its fixes 1–7 are applied
  and attributed to the reviewer (debate.md O-55…O-61):
  - legacy bar-window **start** guard (`Observation.range_start` vs the user's min `first_bar_time`);
  - budget start rule `elapsed ≤ 470 s` (2 worst-case users per attempt);
  - no cross-attempt continuation; self-stop is final (AC-61);
  - legacy session from `Observation.session_end_seconds` (`0` → `legacy_session`);
  - `Observation.drain_degraded` → `compute_failed` (AC-67);
  - ACs for `uncapped_live`, `rotation_not_due`, `other` and the unchanged non-observe path (AC-62…AC-65);
  - normalized `Observation.bindings`.
- Confirmed: `scripts/migration-rerun.py:1114` bumps to `("analysis", 34)`; `packages/otel/produced-signals.tsv` unchanged.
- 381 appendix § 2.3 per-user line updated.
- Status unchanged: spec-ready. Awaiting the user's design approval via the coordinator.

## Session 2026-12-02 — sdd-design completion

- **USER APPROVAL** (verbatim, via the coordinator): "Approve (Recommended)" — design rev 7 (`0aa8a69b`).
- Phase 0 Recon: wrote recon.md (services: analysis, packages/proto; reuse: 369 parity-handler shape,
  `compute_readiness_row`, `live_coverage`, `_action_for`, the universe block-chunked writes).
- Phase 1 Grilling: full mode — 2 inline rounds + 5 independent adversary passes (revs 1–7); the fifth
  returned APPROVE-WITH-CHANGES and judged the design converged.
- Chosen approach:
  - 368 snapshot of signals and bindings (soft truncation, write order before the users commit);
  - a pure-DB `projection_opportunities` builder;
  - **two parity jobs**: the opportunity aspect at evaluation close against an in-process,
    read-only `_compute_opportunities(observe_only=True)` returning an `Observation` (D-28); the
    readiness aspect at 07:00 NY on `stored_only` bars with a stratified round-robin and redraws
    (D-17, D-24);
  - one report row per (S, aspect) with a `counts` flag and a documented streak query (D-21).
- Rejected (locked): R-1 extend the shared drains; R-2 compare through RPCs; R-3 give the job the
  servicer; R-4 streak in code; R-5 a new kill-switch key; R-6 a stored-row `T_full` stamp.
- Constitution rules touched: F-01, C-01, C-04, C-05, C-07, C-11, C-14, C-15, C-16, C-18, ANALYSIS-14.
  Floor breaches: none.
- **C-11 exception recorded:** a file-keyed lint rule — only `app/jobs/evaluation_legacy_opportunity.py`
  may reference `LegacyOpportunityPort`. Write-freedom is proven by AC-48 (`real_pg`). The exception
  ends with 381.
- C-16 sign-offs: D-18 (368 `@AC-3`/`@AC-44`/`@AC-41` PRESERVE; `@AC-62` EXTEND), signed 2026-12-02.
- Open risks (Open Threads → spec):
  - the ≥ 50 floor on both aspects with one user;
  - legacy session start skew;
  - the evening compute load;
  - the migration number re-derived at spec;
  - the parity window restarts on any analysis deploy;
  - the 381 appendix to be mirrored by the coordinator.
- Status: spec-ready → design-approved.

## Session 2026-12-02T05:42Z — sdd-spec

- Generated implementation-spec.md with 23 steps. Status → implementation-ready.
  Tree: `feature/eval-parity-opportunities@7186304 ≡ origin/feature/eval-parity-opportunities`. Discovery
  ran inline (single-service feature; recon's Codebase Map reused, since only acceptance suites and
  `docs/pipeline-jobs.md` changed under analysis since recon's `56cfecf2`).
- Key codebase findings:
  - Migration `034` is free on every `origin/*` ref (all-remote `git ls-tree` scan); file cited by
    description `eval_parity_opportunities`, re-derive at execute (`fails.md:4067`).
    `scripts/migration-rerun.py:1114` bumps `("analysis", 33)` → `34`.
  - Field 26 turns two descriptor-parity guards red: analysis `tests/test_analysis_servicer.py:6440-6462`
    (`_INTENTIONALLY_UNSET`, same unit as proto-gen) and agent
    `tests/test_opportunity_projection.py:60-64` (split at the agent seam, Steps 4–5).
  - `build_registry` must get `cfg` for the data-stage kinds (`fundsignal_source_slug(cfg)` cannot take
    `None`); six test call sites move with Step 8 (atomic unit 8+9).
  - `BenchmarkBars.get` / `load_primary_bars` / `has_session_bar` (`app/jobs/evaluation_inputs.py:118-185`)
    already implement D-24's stored-only semantics; `LegacyReadinessPort` reuses them.
  - `buf breaking` baseline = `origin/main-dev` (`fails.md:4110`; CI form `ci.yml:243`); `buf` is not
    installed in this container.
- Spec-time gaps surfaced for `/sdd-review impl-spec` (spec § Spec-time assumptions 1–9), notably:
  (1) the agent projection of `session_date` forced by the agent guard although the consumer surface is
  None; (2) AC-15 text vs design § 5c on who counts `blend_unverified`; (5) a readiness-aspect start
  rule (`elapsed ≤ 770 s`) derived from the design's invariants, not pinned by the design.

## Open Threads (spec)

- Confirm at `/sdd-review impl-spec`: agent `session_date` projection (Steps 4–5); AC-15 counter wording;
  readiness start rule; data-stage kinds now require `cfg` in `build_registry`.

## Session 2026-12-02 — impl-spec review fixes (reviewer: PASS WITH WARNINGS, no blockers)

- HEAD confirmed `1820d674` == origin; `7186304..1820d674` touches only 385 docs; spec header SHA fixed.
- Applied (attributed to the independent impl-spec reviewer): W1 lazy `live_coverage` import + fresh-interpreter
  import check (Step 11); W2 per-(user, strategy) `inputs` decision, `GetFormula` only for custom-formula
  definitions, outage → `not_comparable{inputs}` (Steps 14/18); W3 `OPPORTUNITY_BUDGET_S = 840` marked
  superseded (O-50, above); W4 C-16 promotion wording; W5 `Observation` defined in
  `app/engine/legacy_opportunity_port.py`; greps rewritten as `! grep`.
- **USER RULINGS** (via the coordinator): 1 — product-spec Consumer Surface ticks Agent (mechanical
  `session_date` projection; AC-68 added, Step 5 covers it); 2 — AC-15's last line reworded to the
  comparator's count; 3 — readiness start rule `elapsed ≤ 770 s` written into design § 5b.

## Session 2026-12-02 — sdd-execute sequential

- Mode entry: the user's approval "Approve (Recommended)" (option text: run /sdd-execute in sequential mode
  with one integration PR into main-dev, pausing only on blockers and at the feature end) is the sequential
  mode-entry and per-feature confirmation. Per that instruction the 5-step cap checkpoints are not gated;
  the run pauses only on blockers and at the feature end.
- Tooling setup (steps 1–23): python 3.13 ✓ · uv ✓ (analysis + agent `uv sync --extra dev`) · ruff/pytest ✓ (uv) ·
  PostgreSQL 16 binaries ✓ (`/usr/lib/postgresql/16/bin`, for `real_pg`) · docker ✓ (dockerd started, for
  proto codegen via `scripts/localenv-setup.py` / buf) · no database started for migration verification.
- Re-verified at Step 1: no `origin/*` ref (all remote heads fetched) holds an analysis `03[4-9]_*`; `origin/main-dev`
  tops at `033`. Migration number `034` stands.

### Step 1 — migration: snapshot tables, `signals_truncated`, legacy parity report [done]
- Created `034_eval_parity_opportunities.{up,down}.sql` (two snapshot tables, `data_stage_users.signals_truncated`,
  `evaluation_legacy_parity`); bumped `scripts/migration-rerun.py:1114` to `("analysis", 34)`. Offline check:
  every up CREATE/ALTER has its reverse DROP in down; `scripts/tests` 60 passed. TDD: N/A (migration).
- Files modified: `services/xstockstrat-analysis/migrations/034_eval_parity_opportunities.up.sql`, `.down.sql`, `scripts/migration-rerun.py`
- Deviations: none

### Steps 2+3 — proto `Opportunity.session_date = 26` + regenerated stubs + analysis descriptor guard [done]
- Added `string session_date = 26;` to `analysis.v1.Opportunity` (field 26 re-verified free; max was 25). `buf lint` +
  `buf breaking --against origin/main-dev` pass. Regenerated stubs (8 analysis files). Added `session_date` to
  `_INTENTIONALLY_UNSET` in `tests/test_analysis_servicer.py`: guard red (1 failed) before, green (2 passed) after;
  ruff check/format clean. TDD: N/A (proto / proto-gen).
- Files modified: `packages/proto/analysis/v1/analysis.proto`, `packages/proto/gen/{go,python,ts}/analysis/v1/*`,
  `services/xstockstrat-analysis/tests/test_analysis_servicer.py`
- Deviations: CI-equivalent fallback for codegen (Deviation Log D1).

### Step 4 — agent projects `Opportunity.session_date` [done]
- `_opportunity_to_dict` emits `"session_date": o.session_date`; `docs/runbooks/mcp-tools.md` documents it. RED: the
  agent guard `test_opportunity_projection_covers_every_proto_field` failed after Steps 2+3 (1 failed, 6 passed);
  GREEN: 7 passed; ruff check/format clean.
- Files modified: `services/xstockstrat-agent/app/client.py`, `docs/runbooks/mcp-tools.md`
- Deviations: none

### Step 5 — agent projection carries `session_date` [done]
- `_full_opportunity` sets `session_date="2026-12-15"`; new `test_session_date_is_projected_verbatim` (AC-16, AC-68). RED
  (with the Step-4 line removed): `KeyError: 'session_date'`; GREEN: agent suite 1048 passed with `--cov-fail-under=40`;
  ruff clean. No `conftest` use (C-13 single-consumer literal).
- Files modified: `services/xstockstrat-agent/tests/test_opportunity_projection.py`
- Deviations: none

### Step 6 — folding drains `drain_signal_snapshot` and `drain_watchlist_bindings` [done]
- Added `Best` and the two folding drains in `app/engine/universe_reads.py`; `drain_signals`/`drain_watchlist` unchanged.
  RED: Step 7's new tests failed with `ImportError` (5 failed, 12 passed); GREEN: `tests/test_universe_reads.py` 17 passed;
  ruff check/format clean.
- Files modified: `services/xstockstrat-analysis/app/engine/universe_reads.py`
- Deviations: none

### Step 7 — test: folding drains [done]
- Six tests in `tests/test_universe_reads.py` (AC-1 fold, page cap, RPC partial, AC-6 dedup/delisted, AC-7 unbound,
  set drains unchanged). RED before Step 6: 5 failed (`ImportError`); GREEN: 17 passed; full analysis suite
  2798 passed with `--cov-fail-under=40`; ruff clean. Literals are single-consumer (the file's existing
  `tests.conftest.RecordingStub` import predates this step).
- Files modified: `services/xstockstrat-analysis/tests/test_universe_reads.py`
- Deviations: none

### Steps 8+9 — universe job writes signal and binding snapshots, soft truncation, kept system set [done]
- `make_universe_handler` gains `ingest` + `cfg`; `_read_owner`/`_read_universe` fold signals via `drain_signal_snapshot`
  (fundsignal slug from `fundsignal_source_slug(cfg)`) and bindings via `drain_watchlist_bindings`; `_snapshot` writes
  universe → signals → bindings in chunks (`_write_chunks`) before the `data_stage_users` insert (with
  `signals_truncated`). Last-attempt partial system drain soft-truncates (D-24) and keeps the system set (FR-5).
  New counter `analysis.data_stage.signal_snapshot{outcome=ok|truncated|failed}`. Stage kinds register only when
  marketdata, portfolio, ingest and cfg are all wired.
- TDD: RED — the 10 new `test_385_*` tests failed against the pre-step code (10 failed); GREEN — 10 passed; full analysis
  suite 2808 passed, coverage 93.71% (`--cov-fail-under=40`); ruff check/format clean. Real-PG tests ran on local PG16.
- Files modified: `app/jobs/data_stage.py`, `app/jobs/__init__.py`, `app/telemetry.py`, `tests/test_data_stage_universe.py`,
  `tests/test_data_stage_shard.py`, `tests/test_pipeline_boot.py`, `tests/test_data_stage_e2e.py`,
  `tests/test_evaluation_end_to_end.py`, `tests/test_telemetry_allowlist.py`, `tests/conftest.py`
- Deviations: D2 (conftest fixture applies 034), D3 (pre-385 universe tests updated to D-24/FR-5).

### Step 10 — projection opportunity builder [done]
- New `app/engine/projection_opportunities.py`: `ProjectionRow`, `live_coverage_pre_deny` (lazy `live_coverage` import, W1)
  and `projection_opportunities(...)` — read-session guard, S-row/fallback selection (`bar_date <= S`, window
  `max(30, retention_days)`, current-fingerprint preference), snapshot inputs, rules 1–7, sorted by `(strategy_id, symbol)`.
  Reads only over `conn`; no RPC, no write.
- TDD: RED — Step 11's test module failed to import (`ImportError: projection_opportunities`); GREEN — 14 passed; ruff
  check/format clean; ANALYSIS-14 grep finds nothing; fresh-interpreter import passes in both orders (D4).
- Files modified: `services/xstockstrat-analysis/app/engine/projection_opportunities.py`
- Deviations: D4 (import check run with the `gen` path registered).

### Step 11 — test: projection builder rules [done]
- `tests/test_projection_opportunities.py` (real-PG, `evaluation_pg`): AC-12, AC-14, AC-15, AC-16 (+ descriptor 26/string),
  AC-28, AC-29, AC-31 (+ rule-5 `fundamentals_unavailable` drop), AC-38, AC-47, user-wins-tie (D-15), fallback (deferred →
  older row, later rows never served), deferred without fallback, read-session guard, empty strategy id.
- RED before Step 10: collection `ImportError`; GREEN: 14 passed; full analysis suite 2822 passed, coverage 93.77%;
  ruff clean. Seeds via `tests.conftest` (`seed_session`, `seed_strategy`, `seed_result`), C-13.
- Files modified: `services/xstockstrat-analysis/tests/test_projection_opportunities.py`
- Deviations: none

### Step 12 — read-only legacy opportunity compute (`observe_only`) and `LegacyOpportunityPort` [done]
- `app/engine/legacy_opportunity_port.py`: `Observation` (W5) and `LegacyOpportunityPort.compute_legacy(user_id, trace)`
  (`owner_metadata` + `x-trace-id`, `observe_only=True`); docstring records the C-11 exception (ends with 381).
- `servicer._compute_opportunities(..., *, observe_only=False)`: with `observe_only` passes a `degraded` list to the signal
  and binding drains (only then — the `observe_only=False` call is byte-identical, so tests that replace the drains
  with one-argument fakes stay valid), skips the shortfall INFO, builds the evaluator with `component_sem=None` and
  returns `(rows, Observation)`. Both drains gained `degraded=None`, appended to only in the `grpc.RpcError` branch.
- TDD: RED — with the port module present, Step 13's four `observe_only` tests failed (`TypeError: unexpected keyword
  argument 'observe_only'`); GREEN — `test_legacy_opportunity_compute.py` + rotation + refresh suites 50 passed; ruff clean.
- Files modified: `services/xstockstrat-analysis/app/handlers/servicer.py`,
  `services/xstockstrat-analysis/app/engine/legacy_opportunity_port.py`
- Deviations: none

### Step 13 — test: `observe_only` compute and port [done]
- `tests/test_legacy_opportunity_compute.py`: AC-65 pin (kick path writes cursor `POOL[21]` after `MSFT`, logs the shortfall;
  direct call returns `(rows, cursor)`); `observe_only` same rows, `chunk`/`pool`, no cursor write, no queue write, no
  shortfall INFO, `component_sem=None`, `range_start` ≈ now − 400 d, `session_end_seconds` = newest bar; normalized
  bindings / raw-conviction best signal (strict `>`) / held, `session_end_seconds 0` without bars; AC-67 signal drain
  failing mid-drain and watchlist drain failing → `drain_degraded True`, and `(rows, cursor)` without `observe_only`;
  port forwards `[("x-user-id","u1"),("x-trace-id","t")]` and `observe_only=True`.
- RED/GREEN as Step 12; full analysis suite 2829 passed, coverage 93.85%; ruff clean. Harness reused from
  `tests.test_analysis_servicer`, `tests.test_opportunity_rotation` and `tests.conftest` (C-13).
- Files modified: `services/xstockstrat-analysis/tests/test_legacy_opportunity_compute.py`
- Deviations: none

### Step 14 — `LegacyReadinessPort` (stored-only legacy readiness inputs) [done]
- New `app/engine/legacy_readiness_port.py`: `Redraw(reason)`, `InputsUnknown`, `readiness_range(day_end)` (400-day
  `TimeRange` ending at `day_end`) and `LegacyReadinessPort` with `has_inputs` (sector overrides, or a fundamentals-input
  formula; a recorded `GetFormula` outage raises `InputsUnknown`) and `compute` (stored-only primary bars and benchmarks
  via `evaluation_inputs`, the servicer's fundamentals loaders on `_readiness_materializer_bars_sem` with any recorded
  failure → `Redraw("fundamentals")`, `StrategyEvaluator(..., component_sem=None)`, `compute_readiness_row` over the
  already-read bars). All calls carry `owner_metadata(user) + x-trace-id`. The `_load_fundamentals` call mirrors the
  interactive/materializer call sites (no `formula_fund_map` argument). `evaluation_inputs` is imported inside `compute`
  so the module never imports `app.jobs` at load (the W1 cycle shape, once Step 20 registers the parity job).
- TDD: RED — Step 15's test module failed to import (`ImportError: legacy_readiness_port`); GREEN — 8 passed; ruff clean;
  fresh-interpreter import with `app.jobs` passes.
- Files modified: `services/xstockstrat-analysis/app/engine/legacy_readiness_port.py`
- Deviations: none

### Step 15 — test: `LegacyReadinessPort` [done]
- `tests/test_legacy_readiness_port.py`: full pair equals `compute_readiness_row` on the same stored bars and the
  evaluator is built with `component_sem=None`; every recorded `GetBars` is `stored_only` with the owner/trace metadata
  (AC-32/AC-40); AC-40 missing S bar and primary-bars outage → `Redraw("bars")`, recorded PIT fundamentals failure →
  `Redraw("fundamentals")`; AC-32 benchmark outage and benchmark missing S's bar → `Redraw("benchmark")`; AC-53 empty
  stored SPY computes without a benchmark; `has_inputs` true for sector overrides / fundamentals-input formula, false
  otherwise, `InputsUnknown` on a `GetFormula` outage.
- RED/GREEN as Step 14; full analysis suite 2837 passed, coverage 93.85%; ruff clean. Stubs from `tests.conftest` (C-13).
- Files modified: `services/xstockstrat-analysis/tests/test_legacy_readiness_port.py`
- Deviations: none

### Step 16 — `evaluation.legacy_parity_opportunity` job [done]
- `app/jobs/evaluation.py`: `LEGACY_OPPORTUNITY_KIND`, `LEGACY_READINESS_KIND`. New `app/jobs/evaluation_legacy_report.py`
  (`EXISTS_SQL`, `INSERT_SQL`, `write_report`) and `app/jobs/evaluation_legacy_opportunity.py`: constants
  `PER_USER_COMPUTE_S 300`, `START_LIMIT_S 470`, `WINDOW_HOURS 3`; pure `classify_user` / `_projection_only_reason`,
  `OpportunityTotals` (report + add-up WARN + telemetry), `_legacy_session` (end and start guards) and
  `make_legacy_opportunity_handler` (evaluation off / row exists / outside window → `Succeeded`; per user: compute
  under `asyncio.wait_for` outside any `job.db()`, then one `job.db(HANDLER_BLOCK_CAP_S)` block for the projection,
  strategies and snapshot sets; start rule; insert-once report; mismatch WARNs). Telemetry
  `analysis.opportunity.blend_unverified` + `record_evaluation_parity` docstring. `build_registry(...,
  legacy_opportunity=None)` registers the kind only when a port is given.
- TDD: RED — Step 17's test module failed to import against the pre-step code (`ImportError:
  evaluation_legacy_opportunity`); GREEN — Step 16 verification 66 passed; ruff clean.
- Files modified: `app/jobs/evaluation.py`, `app/jobs/evaluation_legacy_report.py`,
  `app/jobs/evaluation_legacy_opportunity.py`, `app/jobs/__init__.py`, `app/telemetry.py`
- Deviations: D5 (classifier interpretations; `users`/`add_up` report fields; compute-failed WARN).

### Step 17 — test: opportunity aspect, C-11 lint, write-freedom [done]
- `tests/test_evaluation_legacy_opportunity.py`: pure classifier cases AC-21, AC-22, mismatch, AC-23 (WARN names session,
  side and `off_by=-1`), AC-30, held `evaluation_failed` compared, AC-36, fallback, AC-37, binding_unevaluable,
  definition, AC-49, AC-50, AC-55, AC-56, AC-57, AC-58, AC-59, AC-62, AC-63, AC-64, blend_unverified, AC-66; real-PG
  handler cases AC-43, AC-44, AC-52, AC-67, AC-60, AC-61, AC-15; AC-48 with a `_rotation_svc(cycle_days=1)` servicer on
  real `StrategiesRepository` / `OpportunitiesRepository` / `OpportunityComputeStateRepository` (migrations 011, 024,
  025, 023, 030 applied in the test) through a real `LegacyOpportunityPort`: both tables byte-identical, no shortfall
  INFO, report row written.
- `tests/test_job_handler_contract.py`: `_LEGACY_PORT_NAMES`, `_LEGACY_PORT_FILE`, `port_violations`, offending/allowed
  cases and the per-module parametrization (AC-51). `tests/test_telemetry_allowlist.py`: new instrument + driver.
- RED/GREEN as Step 16; full analysis suite 2881 passed, coverage 93.95%; ruff clean. Seeds/stubs via `tests.conftest`,
  harness via `tests.test_opportunity_rotation` (C-13).
- Files modified: `tests/test_evaluation_legacy_opportunity.py`, `tests/test_job_handler_contract.py`,
  `tests/test_telemetry_allowlist.py`
- Deviations: none

### Step 18 — `evaluation.legacy_parity_readiness` job [done]
- New `app/jobs/evaluation_legacy_readiness.py`: constants `PER_PAIR_S 60`, `SAMPLE_SIZE 100`, `REDRAW_CAP 100`,
  `START_LIMIT_S 770`; `Pair`, `Draw` (round-robin over `(user, strategy, fn)` strata in sha256 order, take-once,
  `next()` / `next_in(stratum)` for redraws), pure `draw(...)`, and `make_legacy_readiness_handler` (evaluation off / row
  exists → `Succeeded`; one `job.db()` read of candidates, window and finality-`adjusted` symbols; definition bucket
  first, then the per-(user, strategy) `has_inputs` decision (W2; unknown → inputs); sampling with finality bucket,
  `asyncio.timeout(PER_PAIR_S)` per compute, redraws from the same stratum up to `REDRAW_CAP`; `readiness_equal`
  comparison; insert-once report; telemetry `legacy_readiness` results). `build_registry(..., legacy_readiness=None)`.
- TDD: RED — Step 19's module failed to import against the pre-step code (`ImportError: evaluation_legacy_readiness`);
  GREEN — Step 18 verification 52 passed; ruff clean.
- Files modified: `services/xstockstrat-analysis/app/jobs/evaluation_legacy_readiness.py`,
  `services/xstockstrat-analysis/app/jobs/__init__.py`
- Deviations: D6 (edge decisions: missing data-stage run, `has_inputs` timeout, exhausted stratum, fn-less stratum,
  narrow candidate read, two extra report fields).

### Step 19 — test: readiness aspect [done]
- `tests/test_evaluation_legacy_readiness.py`: `draw` AC-18 (400 pairs, 15 strata, identical regardless of input order,
  every stratum sampled) and AC-26 (exactly 20 + 80, each in hash order, identical re-run); real-PG handler with a fake
  port: AC-19, AC-20, AC-32, AC-39, `InputsUnknown` → inputs (one `has_inputs` call per strategy), AC-40 (bars /
  fundamentals / timeout redraws, AMD compared), AC-41 (100 redraws → truncated, opportunity row unchanged), AC-43, AC-53,
  AC-54 (`has_inputs` never called), insert-once retry.
- RED/GREEN as Step 18; full analysis suite 2896 passed, coverage 93.96%; ruff clean. Seeds via `tests.conftest` (C-13).
- Files modified: `services/xstockstrat-analysis/tests/test_evaluation_legacy_readiness.py`
- Deviations: none

### Steps 20+21 — ensure enqueues both aspects; `app/main.py` wires the ports [done]
- `app/engine/evaluation_ensure.py`: `_WINDOW_SQL` gains `legacy_opportunity`/`legacy_readiness` row flags, `opp_window`
  (`closed_at` + 3 h), `opp_skip` (next 24 h), `ready_window` (S+1 07:00–13:00 New York), `ready_skip` (next 24 h) and
  keeps a session while it has fewer than 2 legacy rows; `window()` copies the flags; `EvaluationRuns.enqueue_aux`
  (`enqueue_parity` delegates); `_closing(session, run, s)` enqueues each missing aspect inside its window, WARNs
  `legacy parity skipped: outside window` once in the skip window and `evaluation legacy parity not written` once for a
  finished job without its row — before the 369 `if parity: return`. `app/main.py` passes `LegacyOpportunityPort` and
  `LegacyReadinessPort` to `build_registry`.
- Tests: `FakeEvaluationRuns` legacy flags + `enqueue_aux`; AC-17, AC-42, not-written WARN, window flags, both-rows
  retention, readiness-window SQL; e2e wires stand-in ports (D7).
- TDD: RED — against the pre-step ensure, 6 new/updated ensure tests failed; GREEN — Step 20 verification 48 passed;
  full analysis suite 2901 passed, coverage 93.98%; ruff clean.
- Files modified: `app/engine/evaluation_ensure.py`, `app/main.py`, `tests/test_evaluation_ensure.py`,
  `tests/test_evaluation_end_to_end.py`
- Deviations: D7.

### Steps 22+23 — gate streak query test + docs [done]
- `tests/test_evaluation_legacy_gate_query.py` (real PG, AC-13): extracts the ```sql block after
  `<!-- legacy-parity-streak-query -->` in `docs/evaluation.md`; 11 closed sessions with session 5's opportunity row
  `counts false` → streak 6 (sessions 6–11), gate not met; all true → 11, gate met; a missing readiness row on session 8
  → streak 3. RED: `the streak query marker is missing from docs/evaluation.md`; GREEN: 1 passed.
- Docs: `docs/evaluation.md` § Legacy parity (feature 385) — jobs, windows, buckets, `counts`, the C-11 exception and its
  end with 381, the streak query; new log lines, instruments and fixed invariants; migration `034`.
  `docs/data-stage.md` — the two snapshot tables, `signals_truncated`, soft truncation, kept system set, write order,
  `analysis.data_stage.signal_snapshot` row. `CLAUDE.md` § Observability bullets.
- Files modified: `tests/test_evaluation_legacy_gate_query.py`, `docs/evaluation.md`, `docs/data-stage.md`, `CLAUDE.md`
- Deviations: none

### Feature end
- Config wiring `--final`: first run exit 1 (unattributed `cfg` receiver of the new job) → registry entry (D8) → exit 0;
  remaining lines are pre-existing `REPORTED` baseline findings (fundsignal provider, trading_state).
- Merge order: no `merge-order.md` entry for this feature.
- C-16 promotion: 385 @AC-1, 2, 3, 4, 5, 6, 7, 10, 11 appended to
  `services/xstockstrat-analysis/acceptance/symbol-data-stage.feature` with `@feature-385` (EXTEND of @AC-62 and the
  @AC-3/@AC-44 read-failure rules per design § Business Rules Touched; no 368 scenario changed).
- Status `in-progress` → `code-completed`.

## Session 2026-12-02 — governance sign-offs on PR #1685
- **USER SIGN-OFF**, verbatim: "You have the signoffs" — given in reply to the open-review list on PR #1685: migration
  `034` (DBA + service owner), the additive proto field `Opportunity.session_date` = 26 (proto owners), and the D5
  opportunity-classifier choices (reviewer). Recorded as approved; D6–D8 deviations accepted with them.
- Merge of #1685 not yet authorized by this sign-off; it waits on green CI and an explicit merge go-ahead.

## Session 2026-12-25 (CI: feature status automation)

- Promotion PR #1721 merged to main
- Feature promoted and committed: f0fa9bc601a770c74b1a0c087d41c0c384b79841
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-25
