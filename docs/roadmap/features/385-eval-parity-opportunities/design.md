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

Down: drop the two snapshot tables, the column and the report table, in that order.
`scripts/migration-rerun.py:1114` hard-codes `("analysis", 33)`; bump it with this migration (fix 14;
`fails.md:4102`, `:4067`). Plain tables, no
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

**Telemetry.** `analysis.data_stage.signal_snapshot{outcome = ok|truncated|failed}` is counted once per
signal source and session, on its final outcome (fix 16; § 5 Observability). The existing `snapshot_users{outcome}` is unchanged.

### 3. Projection opportunity builder (FR-6; D-6)

`app/engine/projection_opportunities.py`:

```
projection_opportunities(user_id, session, *, conn, blend_id, blend_enabled, retention_days) -> list[ProjectionRow]
```

- Called with `conn=conn` keyword-only, as the handler contract requires (`tests/test_job_handler_contract.py:98-110`; fix 8). `retention_days` bounds the fallback (`S − max(30, retention_days)`); `blend_enabled` is `engine.fundamentals_blend_enabled` (`servicer.py:5774`; D-23). No `fundsignal_slug` (fundsignal is already folded into the snapshot) and no clock input (fix 9).
- Pure DB: reads `strategy_eval_results`, `strategies`, `data_stage_*`, `evaluation_runs` and
  `opportunity_actions` over the given connection. It makes no RPC, writes nothing and is not wired
  to any RPC (381 FR-7 does that).
- Implements 381 § 4.2 verbatim:
  - the read session (D-31);
  - the fallback predicate, including the `bar_date <= S` bound (O-8);
  - rules 1–7:
    - pair filter `bound ∨ covered`, with `live_coverage` from `evaluation_parity.py:130-149` plus
      the signal conjunct, **except for the blend** (D-23): `live_coverage` returns `not_covered` for
      `blend_id` (`evaluation_parity.py:130-131`), so the blend uses `covered = live_enabled ∧
      blend_enabled ∧ ¬denied ∧ (system row fundsignal ∨ fail-open trigger)` (legacy force-run
      `servicer.py:5771-5799`);
    - no unattributed rows;
    - deny becomes muted; a muted ∧ ¬held row carries **0/0 readiness** (D-22(b); legacy placeholder
      `servicer.py:5758, 6021-6026`), although 369 stores a full trace for `deny_list`
      (`evaluation_strategy.py:241-243, 273-278`) — rule 3 PRESERVE;
    - snapshot signal fields (best conviction, direction, headline) read as user ∪ system with the
      user row winning a tie (D-15), and the max-conviction thesis; **`fundsignal` is read from the
      system row only** (381 § 4.2; fix 13);
    - blend filter with an internal `blend_unverified`, failing open on a truncated or missing system
      row (N5);
    - action rule, reusing `_action_for` (`servicer.py:7049`). `_action_for` returns `None` for sell ∧
      ¬held and for hold/watchlist (`servicer.py:7049-7062`); then the rule falls through to ADD if held,
      else ENTER (fix 12; AC-28);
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

### 5. `evaluation.legacy_parity` job (FR-8…FR-11; D-7, D-8, D-11…D-13, D-22…D-25)

**Enqueue (fix 7).** `_WINDOW_SQL` and `_closing` (`evaluation_ensure.py:38-50, 339-350`) gain an
"`evaluation_legacy_parity` row missing" clause, so a closed session with 369 parity written stays in the
window until its legacy report exists. `EvaluationEnsure` enqueues `aux_job(LEGACY_PARITY_KIND, S)` once
S's evaluation run is `done` and `(S + 1 day) 07:00 America/New_York ≤ now() < (S + 1 day) 13:00
America/New_York` (k = 6 h: it covers a worker backlog or restart, and runs past finality at
`closed_at + 16 h`, ≈ 08:00, `data_stage_ensure.py:34`). Outside that window: WARN `legacy parity
skipped: outside window: session=%s` once; the session gets no row and simply breaks the streak. No
backfill of older sessions on first deploy. A finished job with no row: WARN `evaluation legacy
parity not written: session=%s` (like `:352`). The time is computed in SQL with
`AT TIME ZONE 'America/New_York'` (`evaluation_parity.py:48`; O-13), and the enqueue is idempotent
on the job key. It runs under `pipeline.evaluation_enabled`, and the handler returns `Succeeded()`
when the switch is off (D-14).

**Registry.** `build_registry(…, legacy_readiness=port)`. `LegacyReadinessPort` is built in
`app/main.py` from the servicer and is RPC-only (D-8). The handler's only DB access stays `job.db()`.

**Readiness aspect (381 § 2.2):**
- **Candidates (fix 11).**
  - Each candidate is S's canonical result row per (user, strategy, symbol), restricted to rows
    whose `def_fingerprint` equals the strategy's **current** definition fingerprint.
  - The rows are good, with an active strategy and non-empty readiness.
  - A pair whose definition changed between evaluation and the run is `not_comparable{definition}`,
    which sits **outside** the readiness counts.
  - `SYSTEM_IDENTITY` pairs are skipped, because `owner_metadata` raises on them (fix 15).
- **Sample (D-17; fix 11).**
  - Strata are `(user_id, strategy, leaf fn kind)`.
  - Order candidates by `sha256(session|user|strategy|symbol)`, then draw a stratified
    round-robin: visit the strata in the order of each stratum's first hash, and on each visit take
    that stratum's next not-yet-taken pair in hash order.
  - A pair whose rule uses several leaf `fn` kinds belongs to several strata but is taken once; a
    stratum skips pairs already taken.
  - The draw stops at 100 pairs or when every stratum is exhausted. It is deterministic per host's
    data (AC-26).
- **What is compared (fix 11).**
  - Each sampled pair compares **the rule the user is acting on**: `exit_readiness` when the
    pair's row has `in_position`, else `entry_readiness`.
  - The legacy side traces the same rule (`rule = exit|entry`, as `EvaluateReadiness` does,
    `servicer.py:4142`).
  - The comparison uses `readiness_equal` (`evaluation_parity.py:102`), with a tolerance of 1e-9.
- **Legacy readiness inputs (D-24; replaces D-10, now faithful to 381 § 2.2).**
  - `compute_readiness_row` (`readiness.py:37`) is fed by `LegacyReadinessPort` with the same
    assembly as `EvaluateReadiness` (`servicer.py:4149-4230`):
    - the current sector through `_sector_definition`;
    - the 198 point-in-time fundamentals;
    - the 200 fundamentals snapshot;
    - benchmark and primary windows of `[day_end(S) − 400 d, day_end(S)]`.
  - Bar history is read **`stored_only`**, with S's stored `analysis.symbol_bar` row spliced in as
    the final bar, the pattern of `evaluation_inputs.py:92-101`. There is no fresh fetch, no vendor
    call and no warm-marking.
  - Each port loader runs under its own `asyncio.timeout`, because `_fetch_bars_paged`'s `GetBars`
    has no timeout (`servicer.py:1554-1563`; fix 10).
  - **Loader failures.** The port records them, and a pair with any recorded failure is
    **redrawn**: its stratum's next pair in hash order is taken instead. Redraws are counted in the
    report and logged. The failures recorded are:
    - benchmark → `[]` (`servicer.py:2085-2087`);
    - the `_sector_definition` fallback (`:1493-1510`);
    - bars failure → data-unavailable;
    - a loader timeout.

    The redraw stays deterministic for a given host's data.
  - **Calls and limits (fix 10, 15).** Port calls carry `owner_metadata(user)` plus a per-job
    `x-trace-id`. Loaders run on `_readiness_materializer_bars_sem`. The evaluator runs with
    `component_sem=None`, serial like the batch paths (`servicer.py:2194, 4800`), so the job never
    takes the interactive `_component_series_sem` (`:4146-4148`). The semaphore changes concurrency,
    not values.
- **Finality (D-24 note).** `data_stage.finality` runs at `closed_at + 16 h`
  (`data_stage_ensure.py:34`), about 08:00 New York, after the 07:00 run. A run that starts after
  finality reads `analysis.data_stage_finality` for (S, symbol). A `result = 'adjusted'` row makes
  the pair `not_comparable{finality}`, outside the counts. Otherwise the stored S bar is the same on
  both sides, so finality is an edge case of late runs only.
- **Other `not_comparable` buckets:** `inputs` (strategies with `fundamental_inputs` formulas or
  sector overrides).

**Opportunity aspect (381 § 2.3, as amended by D-16, D-22, D-25):**
- **Inputs.**
  - Legacy rows are read raw from `analysis.opportunities`, with that user's
    `opportunity_compute_state` row (D-11).
  - Legacy `muted` = `provenance ? 'denied'` (`opportunities.py:298`; fix 13).
  - Projection rows come from `projection_opportunities(user, S, conn=conn, …)`.
  - The job reads one user per `job.db()` call.
- **Per-user `stale` (D-25 amends D-16's discriminator; the bucket and its in-ratio placement
  stand).** A user is stale for S when `opportunity_compute_state.computed_at` < S's
  `data_stage_runs.closed_at`, meaning their last full legacy compute predates S's close. All of
  that user's legacy rows are `not_comparable{stale}`.
- **`carried` (D-25).** A legacy row with `row.computed_at < compute_state.computed_at` was carried
  forward by the rotation (`opportunities.py:97-98`, `servicer.py:5915-5935, 7287-7290`). Such rows
  are `not_comparable{carried}`, **in the ratio**, like `fallback`.
- **`paired_with_marker` (D-22(a)).** A projection row whose legacy key holds a provenance marker
  or a zeroed sentinel (`servicer.py:6334-6338, 6361`) is a projection-side bucket.
- **Precedence among `not_comparable` reasons, first match wins:**
  `not_snapshotted → healed → window → stale → carried → fallback`.
- **Denominator (pinned, D-25):**
  `denominator = compared + not_comparable{stale} + not_comparable{fallback} +
  not_comparable{carried} + legacy_only{membership}`.
  - **Outside the denominator:** `not_comparable{healed, window, not_snapshotted}`, `unattributed`,
    markers/sentinels, `changed{binding_not_live}` and `legacy_only{binding_unevaluable}`.
  - **Ratio:** `compared / denominator ≥ 0.8`.
- **Add-up rule:**
  - `legacy rows = unattributed + markers/sentinels + compared +
    not_comparable{healed|window|not_snapshotted|stale|carried|fallback} +
    changed{binding_not_live} + legacy_only{binding_unevaluable|membership}`;
  - `projection rows = compared + not_comparable{…} + changed{binding_not_live} +
    paired_with_marker + projection_only{uncapped_live|rotation_not_due|signal_snapshot_diff|fallback}`.

  Both sums are checked. If either is off, the row has `counts = false` and a WARN names the
  session and the off-by count (AC-23).

**Report (D-12; fix 17).** One insert-once row per (S, aspect) holds:
- the denominators and every bucket;
- compared and mismatch counts, with details capped at `PARITY_DETAIL_LIMIT`;
- per-strategy and per-leaf-`fn` compared counts;
- readiness redraws;
- `truncated`;
- the session's `signals_truncated` user count and ids: their partial fold drops symbols, so pairs
  are missing from both aspects and from 369's transition parity (`fails.md:1540-1548`);
- `counts = sums add up ∧ ¬truncated ∧ this session's thresholds met`. The thresholds are:
  - **readiness:** ≥ 50 compared pairs and 0 unexplained mismatches;
  - **opportunity:** `compared/denominator ≥ 0.8`, `compared ≥ 50` and 0 unexplained mismatches.

**Bounds (fix 10; `fails.md:4271-4273`).** Stated as invariants, each testable on its own:
- the readiness sample is ≤ 100 pairs, with redraws bounded by the stratum's candidates;
- every port loader has its own `asyncio.timeout`;
- pages are `PARITY_PAGE` rows;
- **per-aspect budgets:** the readiness aspect self-stops at `READINESS_BUDGET_S` and the
  opportunity aspect at `OPPORTUNITY_BUDGET_S`, each writing its own row with
  `truncated = true` → `counts = false`. A readiness overrun therefore never truncates the
  opportunity aspect.

**Observability (D-13; fix 16).**
- **Instruments:** `record_evaluation_parity` with aspects `legacy_readiness` and
  `legacy_opportunity`, plus `analysis.opportunity.blend_unverified`. None carries an identifier
  label.
- **`signal_snapshot{outcome}`** is counted once per signal source and session, on that source's
  final outcome:
  - `ok`: the drain completed;
  - `truncated`: a page cap, or a last-attempt RPC error;
  - `failed`: the system drain was unfinished at the budget, so `system = set()`.

  Earlier failed attempts are not counted.
- **Log lines:**
  - INFO: `evaluation legacy parity report`;
  - WARN: `evaluation legacy parity mismatch`, `evaluation legacy parity buckets do not add up`,
    `legacy parity skipped: outside window` and `evaluation legacy parity not written`.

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
- Bounds are stated as invariants (`fails.md:4271-4273`). Handler DB access goes through `job.db()`
  only (D-8; `tests/test_job_handler_contract.py`).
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

### Appendix additions — rev 3 (first independent adversary pass), exact text for 381

**381 § 4.2, rule 3 (D-22(b)):** append:

> A muted ∧ ¬held row carries a 0/0 readiness placeholder (legacy `servicer.py:5758, 6021-6026`), even
> though 369 stores a full trace for `entry_denied = 'deny_list'`.

**381 § 4.2, rule 1 (D-23):** append:

> For the blend strategy, `live_coverage` returns `not_covered` (`evaluation_parity.py:130-131`), so
> instead `covered = live_enabled ∧ engine.fundamentals_blend_enabled ∧ ¬denied ∧ (the system snapshot
> row marks the symbol fundsignal ∨ the N5 fail-open trigger)`. Rule 5's read filter still applies.

**381 § 4.2, rule 4 (fix 13):** replace "Signal fields read the snapshot (user ∪ system)" with:

> Signal fields (best conviction, direction, headline) read the snapshot as user ∪ system, with the user row
> winning a tie; `fundsignal` is read from the system row only.

**381 § 4.2, rule 6 (fix 12):** append:

> `_action_for` returns `None` for sell ∧ ¬held and for hold/watchlist; the rule then falls through to
> ADD if held, else ENTER.

**381 § 2.2 (D-24):** replace the "Bars:" bullet with:

> **Bars**: history is read `stored_only`, with S's stored `analysis.symbol_bar` row spliced in as
> the final bar (`evaluation_inputs.py:92-101`). There is no fresh fetch. Each loader has its own
> timeout. A pair with any loader failure (benchmark `[]`, a sector fallback, a bars failure or a
> timeout) is redrawn from its stratum in hash order, and the redraw is counted. A run that starts
> after `data_stage.finality` buckets a pair with an `adjusted` finality row as
> `not_comparable{finality}`. Strata are `(user, strategy, leaf fn)`, and a pair is taken once. The
> compared rule is exit when the pair is in position, else entry. Only rows on the current definition
> fingerprint are candidates; a pair whose definition changed is `not_comparable{definition}`,
> outside the counts.

**381 § 2.3 (D-25, D-22(a); replaces the D-16 text above):**

> - `not_comparable{stale}` (per user): `opportunity_compute_state.computed_at` < S's
>   `data_stage_runs.closed_at`, so all of that user's legacy rows are stale. In the ratio.
> - `not_comparable{carried}`: a legacy row with `row.computed_at < compute_state.computed_at`
>   (carried forward by the rotation). In the ratio.
> - `paired_with_marker` (projection side): a projection row whose legacy key is a marker or a
>   zeroed sentinel.
> - Precedence: `not_snapshotted → healed → window → stale → carried → fallback`.
> - **Denominator** = `compared + not_comparable{stale} + not_comparable{fallback} +
>   not_comparable{carried} + legacy_only{membership}`. **Outside it**: `healed`, `window`,
>   `not_snapshotted`, `unattributed`, markers/sentinels, `changed{binding_not_live}` and
>   `legacy_only{binding_unevaluable}`.
> - **Add-up**: `legacy = unattributed + markers/sentinels + compared +
>   not_comparable{healed|window|not_snapshotted|stale|carried|fallback} +
>   changed{binding_not_live} + legacy_only{binding_unevaluable|membership}`; `projection = compared
>   + not_comparable{…} + changed{binding_not_live} + paired_with_marker + projection_only{…}`.
