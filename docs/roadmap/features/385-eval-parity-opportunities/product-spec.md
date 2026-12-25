# Product Spec: eval-parity-opportunities

**Created**: 2026-12-01

---

## Problem Statement

Feature 381 `pipeline-cutover` retires the legacy live loop, opportunity refresh and readiness
materializer, and serves readiness and the opportunity queue from 369's evaluation rows. Its merge gate
(operator decision P, 2026-11-30) requires measured evidence that the projection matches legacy over 10
consecutive closed sessions per host. Today nothing produces that evidence. The data stage also does
not keep the per-session signals and watchlist bindings that a pure-DB opportunity read needs.

## User Story

As the platform operator, I want each closed session's signals and watchlist bindings snapshotted by
the data stage, a projection opportunity builder over 369's evaluation rows, and a next-morning report
comparing the projection's readiness and opportunities with legacy, so that 381 can cut over on
measured parity instead of assumption.

## Binding Inputs

381's design §§ 2 and 4.2 (branch `feature/pipeline-cutover`,
`docs/roadmap/features/381-pipeline-cutover/design.md`, approved rev 26, D-19) are binding inputs to
this feature. A deviation in this feature's design reopens 381 § 2. Every FR below cites the 381
section it implements.

## Functional Requirements

### Group 1 — Data stage (368's universe job)

FR-1. **Signal snapshot** (381 § 2.1, § 4.2; D-22). The universe job writes, per session, one
`analysis.data_stage_signals` row per (user, symbol) from the user's own-scope signals, and one row per
symbol under `SYSTEM_IDENTITY` from the system drain. Each row carries the max-conviction active
signal's conviction, direction and headline (ties: first seen in drain order keeps it, strict `>`),
and `fundsignal` = any of the symbol's active signals has source `analysis.fundsignal.source_slug`
(folded over all of them, not only the best). A new folding drain returns `(per-symbol best,
truncated)`. The existing set-returning `drain_signals` is unchanged (the live loop still uses it).

FR-2. **Soft truncation of signal reads** (381 § 2.1, D-24; C-16 CHANGE of 368 `@AC-3`). For the two
signal sources only (user signals and the system drain):
- A page cap keeps the partial set on the attempt it happens. The user (or system row) stays
  `snapshotted = true` with a new `data_stage_users.signals_truncated = true`.
- An RPC error is retried on early attempts and soft-truncates only on the last attempt.
- `held`, `watchlist` and `budget` failures behave as today.

FR-3. **Watchlist bindings** (381 § 2.1, D-26). A folding watchlist drain writes the user's
`(symbol, strategy_id)` pairs to `analysis.data_stage_bindings`, with `strategy_id = ""` for unbound
symbols and delisted symbols excluded (as both drains do today).
- Symbols are normalized, then deduplicated before insert.
- A watchlist with no bindings stores its symbols with `strategy_id = ""`.
- Bindings and the universe's watchlist symbols come from the same normalized pass, so every bound
  symbol is in `data_stage_universe`.

FR-4. **Write order** (381 § 2.1, N3). Per session, `data_stage_signals` and `data_stage_bindings` are
deleted then inserted, in the universe's block-chunked pattern, **before** the `data_stage_users`
insert, which stays the commit point. Both tables join `_SESSION_TABLES` for retention. A complete
snapshot is reused, never rewritten (368 `@AC-41` PRESERVE).

FR-5. **Kept system set on budget timeout** (381 § 2.1). A system drain that completed before the
budget expired keeps its set, and the system row stays `snapshotted = true`. Only an unfinished system
drain is marked `budget` and fails open (N5). Completion is an explicit flag set when the drain
returns.

### Group 2 — Builder and comparator

FR-6. **Projection opportunity builder** (381 § 4.2). `_projection_opportunities(user_id, session)`
implements 381 § 4.2's read session (D-31), fallback predicate, and rules 1–7:
- pair filter `bound ∨ covered`;
- no unattributed rows;
- deny/muted, with a 0/0 readiness placeholder for muted ∧ ¬held (D-22);
- snapshot signal fields and the max-conviction thesis;
- blend-specific coverage (D-23) and a blend read filter that fails open, with an **internal** `blend_unverified` flag;
- action rule, `signal_confidence`, rank, provenance and `session_date`.

Reads are pure DB: zero ingest and zero portfolio calls. It is not served by any RPC in this feature;
381 wires it to `ListOpportunities`.

FR-7. **`Opportunity.session_date`** (381 § 2.1; field 26). The additive proto field is added to
`Opportunity` in `packages/proto/analysis/v1/analysis.proto`, and the builder populates it per row.

FR-8. **Legacy parity jobs** (381 § 2.1 as amended by D-28). `evaluation.legacy_parity_opportunity` is
enqueued when the session's evaluation run closes and compares an in-process legacy compute with the
projection; `evaluation.legacy_parity_readiness` is enqueued at 07:00 New York the next morning. Each
runs once per host, idempotently per aspect. It writes one report row
per (session, aspect) to `analysis.evaluation_legacy_parity (session_date, aspect, …, PRIMARY KEY
(session_date, aspect))`.

FR-9. **Readiness aspect** (381 § 2.2, D-18). The job samples about 100 projection pairs per session:
- **Selection:** stratified by strategy and leaf `fn` kind, deterministically. Candidates are ordered
  by `sha256(session|user|strategy|symbol)` and drawn by a stratified round-robin until 100 pairs or
  exhaustion (D-17).
- **Legacy readiness:** computed with `compute_readiness_row`, reproducing `EvaluateReadiness`'s input
  assembly.
  - Every loader runs on the background `_readiness_materializer_bars_sem`.
  - Bars are read `stored_only`, with the session's stored `analysis.symbol_bar` row spliced in; a pair
    with any loader failure is redrawn from its stratum (D-24).
- **Compared:** `passing`, `total`, leaf states, and `conviction` within 1e-9.
- **Buckets:** `not_comparable{finality}` and `not_comparable{inputs}`, as 381 § 2.2 scopes them.

FR-10. **Opportunity aspect** (381 § 2.3). The job compares the builder's rows with the session's
legacy opportunity rows.
- **Denominator, intersection and fields:** as 381 § 2.3 defines them; compared before the
  `opportunity_actions` filter.
- **Buckets:**
  - `unattributed`
  - `changed{action}`, inside `compared`
  - `changed{binding_not_live}`
  - `legacy_only{binding_unevaluable}`
  - `not_comparable{not_snapshotted|compute_failed|legacy_session|rotation_carried|definition|held_changed|projection_unevaluated|fallback}`,
    `legacy_only{signal_snapshot_diff|binding_changed|strategy_after_run}` and `projection_only{held_changed|binding_changed}`
    (D-28, D-29: drift reasons outside the ratio; denominator pinned in design § 5a)
  - `membership`
  - `projection_only{uncapped_live|rotation_not_due|signal_snapshot_diff|fallback}` and `paired_with_marker` (D-22)
- **Add-up rule:** the buckets must add up as 381 § 2.3 states. If either sum is off, the report fails
  and the session does not count.

FR-11. **Gate evidence** (381 § 2.4, 381's AC-13). Each report row records:
- the session's denominators;
- compared counts and mismatches;
- per-strategy and per-leaf-`fn` coverage.

This is enough to evaluate 381's gate per host:
- **N = 10** consecutive sessions;
- **readiness:** ≥ 50 compared pairs and 0 unexplained mismatches;
- **opportunities:** `compared / denominator ≥ 0.8`, `compared ≥ 50` and 0 unexplained mismatches;
- **coverage:** every live-enabled strategy and leaf `fn` kind has ≥ 1 compared pair or an
  explanation.

A failed report (FR-10 add-up rule) does not count.

FR-12. **Observability**. Instruments, all with no identifier labels:
- `analysis.data_stage.signal_snapshot{outcome = ok|truncated|failed}`;
- parity outcomes;
- `analysis.opportunity.blend_unverified`.

INFO and WARN log lines summarise each report.

## Out of Scope

- Serving the builder from any RPC, alert delivery, retiring the legacy loops, and wire field 27
  (`blend_membership_unverified`) — all 381.
- 369's transition parity (369's `analysis.evaluation_parity`, unchanged).
- Any UI or agent change.

## Affected Services

- `xstockstrat-analysis` — legacy compute: `_compute_opportunities` gains a keyword-only
  `observe_only` flag that skips the live-only shortfall log, builds its evaluator with
  `component_sem=None`, and returns an `Observation` of the compute's inputs instead of the cursor (D-28,
  rev 6; no write-path change) — and data stage (`app/jobs/data_stage.py`, `app/engine/universe_reads.py`), the
  builder, the `evaluation.legacy_parity` job, migration, telemetry.
- `packages/proto` — additive `Opportunity.session_date` (field 26).

## Consumer Surface(s)

_Constitution **C-14**._

- [ ] **UI**
- [x] **Agent** — mechanical `session_date` projection in `list_opportunities`; an empty string until 381
  maps it; no new capability (user ruling 1 at impl-spec review; AC-68).
- [ ] **None** — otherwise internal evidence for 381's merge gate. The report rows are read by the operator, in
  SQL and in the logs, to sign 381's 10-session window. The builder's user-facing serving (the
  `/insights` opportunities page and the `list_opportunities` agent tool) ships in 381 (its FR-7 and
  FR-9), which is the named follow-up.

## Proto Contract Changes

- `analysis.v1.Opportunity.session_date` — field 26, additive (non-breaking). The type (a date string
  or `google.type.Date`) is decided at design.

## Config Key Changes

- [x] No new config keys. The 07:00 New York schedule is fixed, as in 381 § 2.1. A kill switch reuses
  `analysis.pipeline.evaluation_enabled` (decided at design; see Open Questions).

## Database Changes

One analysis migration, the next free number on `origin/main-dev` (currently `034`; re-derived at
`/sdd-spec`):
- `analysis.data_stage_signals(session_date, user_id, symbol, best_conviction, best_direction,
  best_headline, fundsignal, PK(session_date, user_id, symbol))`;
- `analysis.data_stage_bindings(session_date, user_id, symbol, strategy_id, PK(session_date, user_id,
  symbol, strategy_id))`;
- `analysis.data_stage_users.signals_truncated boolean NOT NULL DEFAULT false`;
- `analysis.evaluation_legacy_parity(session_date, aspect, …, PK(session_date, aspect))`;
- down drops all four.

Migration strategy: `NNN_<description>.up.sql` + `.down.sql` in `services/xstockstrat-analysis/migrations/`,
run by `scripts/db-migrate.sh` in the documented analysis position of the run order
(`docs/patterns/database.md`); the down is a full reverse (drops the two tables, the column and the report table).

381's own analysis migration takes the number after this one (381 context S-4).

## Feature Workflow Notes

Branch to create: `feature/eval-parity-opportunities` (branch from `main-dev`)
Approval gates required (per docs/runbooks/feature-workflow.md):
- [x] 1 service owner approval (non-breaking proto or config change)
- [ ] 2 service owners + platform lead (breaking proto change)
- [x] DBA review + service owner (schema migration)

Merge order (`docs/roadmap/features/merge-order.md` row for 381): 382, 325, 330 and 337 merged; then
this feature is merged and deployed; then a 10-session parity window on staging under a deploy hold;
then 381. Any analysis image or `analysis` config change deployed to staging restarts the window
(381 § 2.4), including fixes to this feature.

## Acceptance Criteria

See `acceptance.feature` (scenarios `@AC-*`) — the single source of acceptance truth (Constitution
**C-15**). Each `FR-N` above is covered by ≥1 tagged scenario there.

## Open Questions

Resolved at the design gate (user rulings 2026-12-02, design.md D-16…D-21; context.md):

- [x] **C-16 sign-offs** (D-18, signed 2026-12-02) — `services/xstockstrat-analysis/acceptance/symbol-data-stage.feature`:
  - `:37` `@AC-3` PRESERVE (watchlist case unchanged); EXTEND with AC-3/AC-4 (signal truncation);
  - `:325` `@AC-44` PRESERVE; a signals page cap is the new EXTEND case (AC-3);
  - `:304` `@AC-41` PRESERVE;
  - `:439` `@AC-62` EXTEND with AC-10/AC-11 (kept system set).
  - 381 § 2.1's "CHANGE" labels are corrected to PRESERVE + EXTEND (labels only).
- [x] **Kill switch** (D-19): reuse `pipeline.data_stage_enabled` (snapshot) and
  `pipeline.evaluation_enabled` (parity job); no new key.
- [x] **Type of `Opportunity.session_date`** (D-20): `string`, `YYYY-MM-DD`.
- [x] **Where the parity window is counted** (D-21): a per-row `counts` flag plus a documented streak
  query in `services/xstockstrat-analysis/docs/evaluation.md`; deploy-hold start/end in 381's
  `context.md`.
- [x] **Stale legacy rows** — superseded by D-28 (user ruling 2026-12-02, "Compute legacy at close"): the legacy queue is computed in-process at evaluation close, so stored-row staleness no longer arises. Was: (D-16; discriminator per D-25: the user's `opportunity_compute_state.computed_at` < S's `data_stage_runs.closed_at`; plus `carried`) — was: legacy `computed_at`
  earlier than S's `data_stage_runs.done_at` — stays in the 0.8 denominator (AC-25).
- [x] **Readiness sample** (D-17, reading of 381 § 2.2): stratified round-robin in hash order to 100
  pairs or exhaustion (AC-26).
- [x] **Legacy-side window** — superseded by D-28: both sides are computed minutes apart at evaluation
  close; input drift is guarded by `not_comparable{definition}` and `not_comparable{held_changed}`.
- [x] **Known trap (`fails.md:4067`):** migration numbers claimed by in-flight branches shift at
  execute time. Re-derive this feature's number and 381's at `/sdd-spec` and again before merge.
- [x] **Known trap (`fails.md:4114`):** the comparator reads stored legacy rows
  (`analysis.opportunities`), not `ListOpportunities` responses (D-11).
- [x] **Known trap (`fails.md:4271-4273`):** the comparator's bounds are stated as invariants (design § 5).
