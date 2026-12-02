# Design: eval-parity-opportunities

**Created**: 2026-12-01
**Rounds**: 2 (full; termination: at the approval gate)
**Approved by**: not yet. **DRAFT** at the design approval gate. The user's rulings on Q-1…Q-7 are folded in
(D-16…D-21, 2026-12-02); an independent adversary pass follows before approval
**Grounded in**: recon.md
**Debate register**: debate.md
**Binding inputs**: 381 design §§ 2 and 4.2 (`origin/feature/pipeline-cutover`, rev 26, D-19). A
deviation reopens 381 § 2. **D-16 amends 381 § 2.3** (user-ruled; adds `not_comparable{stale}`, exact
text in the appendix) and **D-17 is the ruled reading of 381 § 2.2** (stratified round-robin to 100). Both are
to be mirrored onto 381's branch. D-18 corrects 381 § 2.1's C-16 labels only (behaviour unchanged).

Paths are under `services/xstockstrat-analysis/` unless stated.

---

## Chosen Approach

### 1. Migration `034` (D-1; number re-derived at `/sdd-spec`, `fails.md:4067`)

Up:
- `analysis.data_stage_signals(session_date date, user_id text, symbol text, best_conviction double
  precision NOT NULL, best_direction text NOT NULL, best_headline text NOT NULL, fundsignal boolean NOT
  NULL, PRIMARY KEY (session_date, user_id, symbol))`.
- `analysis.data_stage_bindings(session_date date, user_id text, symbol text, strategy_id text NOT
  NULL, PRIMARY KEY (session_date, user_id, symbol, strategy_id))`.
- `ALTER TABLE analysis.data_stage_users ADD COLUMN signals_truncated boolean NOT NULL DEFAULT false`.
  The `failed_source` enum is kept; `signals` and `system_signals` are simply no longer written (O-6).
- `analysis.evaluation_legacy_parity(session_date date, aspect text CHECK (aspect IN
  ('readiness','opportunity')), counts boolean NOT NULL, report jsonb NOT NULL, created_at timestamptz
  NOT NULL DEFAULT now(), PRIMARY KEY (session_date, aspect))`.

Down: drop the two snapshot tables, the column and the report table, in that order. Plain tables, no
foreign keys, as in 032/033.

### 2. Data stage (FR-1…FR-5; recon `data_stage.py:130-305`, `universe_reads.py:27-79`)

**Folding drains (D-2).** Two new functions in `app/engine/universe_reads.py`. The set drains stay
as they are, because the live loop uses them (`live_loop.py:46-47, 690`; R-1).
- `drain_signal_snapshot(ingest, meta, scope, *, timeout) -> (dict[str, Best], truncated: bool)`.
  - `Best(conviction, direction, headline)` starts at −1.0 and is replaced only on a strict `>`, in
    drain order (`servicer.py:5828, 6004`). The headline is the best signal's headline.
  - `fundsignal` is `bool_or(source == slug)` over every active signal of the symbol.
  - A page cap returns `(partial, True)`. An RPC error raises `UniverseReadError(partial_fold, "rpc")`.
- `drain_watchlist_bindings(portfolio, meta, *, timeout) -> (symbols: set, bindings: set[(symbol,
  strategy_id)])`, built in one normalized pass:
  - from `bindings`, with delisted bindings skipped;
  - else from the flat `symbols` mirror, with `strategy_id = ""`.
  - Normalization (`_normalize_symbol`) happens before the set insert, so duplicates across
    watchlists or casing collapse. Bindings ⊆ symbols by construction.

**Reads (D-3, D-4).**
- `_read_owner` returns `held`, watchlist symbols, bindings, the own signal fold and `truncated`. The
  universe's symbol set is `held ∪ watch ∪ keys(own_fold)`, the same set as today.
- Signal soft truncation:
  - a page cap is accepted on any attempt;
  - an RPC error re-raises `_OwnerReadError("signals")` while `not last`;
  - on the last attempt an RPC error keeps the partial fold with `truncated = true`.
- `held` and `watchlist` failures keep today's path.
- `_read_universe` does the same for the system drain and sets `system_complete` when that drain
  returns (fully or truncated).
- On a budget timeout:
  - a complete system set is kept, and its row is `snapshotted = true` with its `signals_truncated`;
  - an unfinished drain is `failed_source = 'budget'` with `system = set()`, as today.

**Writes (D-5).** In order: universe chunks, then `data_stage_signals` chunks, then
`data_stage_bindings` chunks. Each is a block-chunked delete-then-insert. The `data_stage_users`
insert, with the new `signals_truncated` column, comes last.
- `marked = EXISTS(data_stage_users …)` is unchanged, so a crash before the users insert leaves the
  session unmarked and the retry rewrites all three tables (AC-8; 368 `@AC-41` PRESERVE).
- Both tables join `_SESSION_TABLES`.
- `build_registry` passes `cfg` to `make_universe_handler` for `fundsignal_source_slug(cfg)`
  (`app/engine/fundsignal_loop.py:44-46`), read once per job (O-12).

**Readers of `snapshotted`** (`fails.md:1540-1548`; O-5). A truncated user is now snapshotted. The
readers are:
- 369's evaluation shard/universe SQL (`app/jobs/evaluation.py:37-48, 72`);
- 369 parity's `in_snapshot` (`evaluation_parity.py:50-85`).

Both gain coverage for that user and neither loses a pair. 381's `in_snapshot` stays the
`data_stage_universe` membership query and never reads `data_stage_signals` (381 § 2.1).

**Telemetry.** `analysis.data_stage.signal_snapshot{outcome = ok|truncated|failed}` counts each
signal-source read. The existing `snapshot_users{outcome}` is unchanged.

### 3. Projection opportunity builder (FR-6; D-6)

`app/engine/projection_opportunities.py`:

```
projection_opportunities(conn, user_id, session, *, blend_id, fundsignal_slug, now) -> list[ProjectionRow]
```

- Pure DB: reads `strategy_eval_results`, `strategies`, `data_stage_*`, `evaluation_runs` and
  `opportunity_actions` over the given connection. It makes no RPC, writes nothing and is not wired
  to any RPC (381 FR-7 does that).
- Implements 381 § 4.2 verbatim:
  - the read session (D-31);
  - the fallback predicate, including the `bar_date <= S` bound (O-8);
  - rules 1–7:
    - pair filter `bound ∨ covered`, with `live_coverage` from `evaluation_parity.py:130-149` plus
      the signal conjunct;
    - no unattributed rows;
    - deny becomes muted;
    - snapshot signal fields, read as user ∪ system with the user row winning a tie (D-15), and the
      max-conviction thesis;
    - blend filter with an internal `blend_unverified`, failing open on a truncated or missing system
      row (N5);
    - action rule, reusing `_action_for` (`servicer.py:7049`);
    - `signal_confidence`, rank = conviction, provenance and `session_date`.
- `ProjectionRow` is an internal dataclass. Its key is `(user_id, strategy_id, symbol)`, matching
  `_opportunity_key` (`servicer.py:7262`).
- **Not** included: the live-quote overlay and the `opportunity_actions` filter. 381 § 4.2 step 7
  applies them at serve time. The comparator compares before the action filter (381 § 2.3).

### 4. `Opportunity.session_date` (FR-7; D-9)

`string session_date = 26;` (D-20) in `packages/proto/analysis/v1/analysis.proto`, as `YYYY-MM-DD`
following the repo precedent (`common.proto:177`). Additive; `buf breaking` passes. Run
`./scripts/buf-gen.sh` and commit the generated stubs. The builder fills
`ProjectionRow.session_date`; 381 maps it to the wire.

### 5. `evaluation.legacy_parity` job (FR-8…FR-11; D-7, D-8, D-10…D-13)

**Enqueue.** `EvaluationEnsure` enqueues `aux_job(LEGACY_PARITY_KIND, S)` once S's evaluation run is
`done` and `now() >= (S + 1 day) at 07:00 America/New_York`. The time is computed in SQL with
`AT TIME ZONE 'America/New_York'` (`evaluation_parity.py:48`; O-13), and the enqueue is idempotent
on the job key. It runs under `pipeline.evaluation_enabled`, and the handler returns `Succeeded()`
when the switch is off (D-14).

**Registry.** `build_registry(…, legacy_readiness=port)`. `LegacyReadinessPort` is built in
`app/main.py` from the servicer and is RPC-only (D-8). The handler's only DB access stays `job.db()`.

**Readiness aspect (381 § 2.2):**
- **Candidates:** S's canonical result rows. The rows are good, with an active strategy, and the
  readiness is non-empty.
- **Sample:** strata are (strategy, leaf `fn` kind). Order candidates by
  `sha256(session|user|strategy|symbol)`. **Draw (D-17, the ruled reading of 381 § 2.2):** a
  stratified round-robin. Strata are visited in the order of each stratum's first hash, and each
  visit takes that stratum's next pair in hash order. Exhausted strata are skipped. The draw stops at
  100 pairs or when every stratum is exhausted. It is deterministic: each host repeats the same draw
  from its own data. With few strata it still reaches 100 whenever ≥ 100 candidates exist (AC-26).
- **Legacy readiness:** `compute_readiness_row` (`readiness.py:37`) fed by the port, matching
  `EvaluateReadiness`'s assembly (`servicer.py:4149-4230`), with every loader on
  `_readiness_materializer_bars_sem`. The assembly has four parts:
  - current sector via `_sector_definition`;
  - 198 point-in-time fundamentals;
  - the 200 fundamentals snapshot;
  - a benchmark window equal to the primary window `[day_end(S) − 400 d, day_end(S)]` (D-10).
- **Buckets:**
  - `not_comparable{finality}`: the last fetched bar is not S's, or differs from `symbol_bar`
    beyond `PRICE_REL_TOL` (D-10).
  - `not_comparable{inputs}`: strategies with `fundamental_inputs` formulas or sector overrides.
- **Compared** with `readiness_equal` (`evaluation_parity.py:102`), 1e-9.

**Opportunity aspect (381 § 2.3):**
- **Inputs:**
  - legacy rows read raw from `analysis.opportunities` with `opportunity_compute_state` (D-11);
  - projection rows from `projection_opportunities(conn, user, S, …)`;
  - one user per `job.db()` read.
- **Buckets:** 381 § 2.3's list as amended by D-16:
  - `unattributed`;
  - markers/sentinels;
  - `compared`, containing `changed{action}`;
  - `not_comparable{healed|window|not_snapshotted|fallback|stale}`. **`stale`** (D-16) is a legacy
    row whose `computed_at` is earlier than S's `data_stage_runs.done_at`. It **stays in the 0.8
    denominator**, like `fallback`: a user whose legacy queue predates S is a real coverage gap
    (AC-25). Precedence among the `not_comparable` reasons, first match wins: `not_snapshotted` →
    `healed` → `window` → `stale` → `fallback`;
  - `changed{binding_not_live}`;
  - `legacy_only{binding_unevaluable}`;
  - `membership` / `projection_only{…}`.
- **Add-up rule (as amended by D-16):** legacy rows = `unattributed` + markers/sentinels + `compared` +
  `not_comparable{healed|window|not_snapshotted|fallback|stale}` + `changed{binding_not_live}` +
  `legacy_only{…}`; projection rows = `compared` + `not_comparable{…}` + `changed{binding_not_live}`
  + `projection_only{…}`. Both sums are checked. If either is off, the report row has `counts = false` and a
  WARN names the session and the off-by count (AC-23).

**Report (D-12).** One insert-once row per (S, aspect) holding:
- denominators and buckets;
- compared counts and mismatches (details capped at `PARITY_DETAIL_LIMIT`);
- per-strategy and per-leaf-`fn` compared counts;
- `truncated`;
- `counts = sums add up ∧ ¬truncated ∧ this session's thresholds met` (≥ 50 compared readiness pairs
  with 0 unexplained mismatches; opportunity `compared/denominator ≥ 0.8`, `compared ≥ 50`, 0
  unexplained mismatches).

**Bounds (O-7; `fails.md:4271-4273`)**, stated as invariants:
- the sample is ≤ 100 pairs;
- each loader is bounded by the port's existing timeouts;
- pages are `PARITY_PAGE` rows;
- the handler self-stops at `PARITY_BUDGET_S`, then writes `truncated = true` (`counts = false`).

**Observability (D-13).** `record_evaluation_parity` with aspects `legacy_readiness` and
`legacy_opportunity`, plus `analysis.opportunity.blend_unverified`, none with identifier labels.
Log lines: INFO `evaluation legacy parity report`; WARN `evaluation legacy parity mismatch` and
`evaluation legacy parity buckets do not add up`.

**Gate evaluation (FR-11, 381 AC-13; D-21).** The gate is evaluated by a documented streak query in
`services/xstockstrat-analysis/docs/evaluation.md`: 10 consecutive sessions per host with `counts = true` on both aspects, plus
coverage over the window. The deploy-hold start and end are recorded in 381's `context.md`. No streak
logic lives in code (R-4).

### 6. Consumer surface

None. This is internal evidence for 381's gate (C-14). 381 FR-7/FR-9 serves the builder on
`/insights` and the `list_opportunities` tool.

## Rejected Alternatives

- `R-1` Extend the shared set drains: rejected because the live loop depends on them until 381
  (`fails.md:1540-1548`).
- `R-2` Compare through the RPCs: rejected because RPC output is not the stored form
  (`fails.md:4114`), and the RPCs run on interactive semaphores.
- `R-3` Hand the job the whole servicer: rejected because it breaks the `job.db()`-only handler
  contract.
- `R-4` Count the 10-session streak in the job: rejected as cross-session, cross-host logic with
  deploy-hold resets. A per-session flag plus SQL is smaller (user-confirmed, D-21).
- `R-5` A dedicated kill-switch key: rejected as a temporary job duplicating `evaluation_enabled`
  (user-confirmed, D-19).

## Open Risks

- [ ] **The 381 § 2.3 amendment (D-16) and § 2.2 reading (D-17) must be mirrored onto 381's branch**
  before 381's `/sdd-spec`. To be addressed by the coordinator.
- [ ] **Readiness may still fall below 50 compared pairs** when a session has < 50 comparable
  candidates after bucketing (one user, few strategies). Such a session has `counts = false`. To be
  observed during the parity window and escalated per 381 § 2.4.
- [ ] **The migration number shifts** if another branch claims `034` (`fails.md:4067`). To be
  addressed at `/sdd-spec` and before merge.
- [ ] **The parity window restarts** on any analysis deploy to staging, including a 385 fix (381
  § 2.4). To be addressed operationally via merge-order.

## Constitution Rules Touched

- `F-01`: honored. A new migration `034`, no edit of an applied one.
- `C-01`: honored. Every claim cites recon `path:line`.
- `C-04`: honored. `aspect` is a closed CHECK set. `session_date` is a `string` `YYYY-MM-DD` (D-20).
- `C-05`: honored. No new config key (D-19). `fundsignal.source_slug` is an existing key.
- `C-07`: honored. `NNN` up+down, run by `scripts/db-migrate.sh`.
- `C-08`: honored. Bounds are stated as invariants, and handler DB access goes through `job.db()`
  only (D-8).
- `C-11`: honored. Every assumption is listed. Q-1…Q-7 were surfaced and ruled by the user (D-16…D-21).
- `C-14`: honored. None, with a named follow-up (381).
- `C-15` / `C-16`: honored. The 368 rows are signed (D-18, 2026-12-02).
- `C-18`: honored. No streak logic, no new key, no RPC wiring.
- `ANALYSIS-14`: honored. The builder makes zero RPC calls.

## Business Rules Touched (C-16)

- **PRESERVE** `@AC-3` "A user whose read fails on every attempt is left out without losing the
  others" (`acceptance/symbol-data-stage.feature:37`). Its watchlist case is unchanged. 381 § 2.1
  labels it CHANGE; corrected to PRESERVE + EXTEND, labels only (D-18, signed 2026-12-02).
- **PRESERVE** `@AC-44` "A failed read on an early attempt writes nothing and is retried" (`:325`).
  Its watchlist case is unchanged; a signals page cap is a new EXTEND case (D-18, signed 2026-12-02).
- **PRESERVE** `@AC-41` "A complete snapshot is reused, never rewritten" (`:304`). The write order
  keeps it.
- **EXTEND** `@AC-62` "A user not fully read within the read budget is left out" (`:439`), adding
  the kept-system-set case (385 AC-10/AC-11).
- **EXTEND** (new scenarios at launch): signals page cap and last-attempt RPC soft truncation
  (385 AC-3, AC-4), and the signal and binding snapshot rows (AC-1, AC-2, AC-6, AC-7). These are
  promoted to `symbol-data-stage.feature` at launch.
- **PRESERVE** 369 `strategy-eval-projection.feature` and every legacy opportunity and readiness
  suite: nothing is served differently in 385.

## Appendix — 381 amendments (D-16, D-17), exact text for 381

Insert into 381 design § 2.3, after the `not_comparable{fallback}` bullet:

> - `not_comparable{stale}` (385 D-16, user-ruled 2026-12-02): a legacy row whose `computed_at` is
>   earlier than S's `analysis.data_stage_runs.done_at` (the user's last legacy compute predates
>   S's close). It **stays in the 0.8 denominator**, like `fallback`. Precedence among the
>   `not_comparable` reasons, first match wins: `not_snapshotted` → `healed` → `window` → `stale` →
>   `fallback`.

And in the § 2.3 add-up rule, replace `not_comparable{healed|window|not_snapshotted|fallback}` with
`not_comparable{healed|window|not_snapshotted|fallback|stale}`.

Insert into 381 design § 2.2, replacing "take the first per stratum":

> take pairs by a stratified round-robin (385 D-17, user-ruled 2026-12-02): strata in order of their
> first hash, each visit taking the stratum's next pair in hash order, until 100 pairs or every
> stratum is exhausted.
