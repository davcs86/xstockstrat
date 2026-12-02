# Design: eval-parity-opportunities

**Created**: 2026-12-01
**Rounds**: 2 + two independent adversary passes (full; termination: at the approval gate; rev 4)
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

- `analysis.evaluation_legacy_parity_epoch(installed_on date NOT NULL)`, holding one row inserted with
  `(now() AT TIME ZONE 'America/New_York')::date`. It bounds the enqueue to sessions after the first
  deploy (second-pass fix 7).

Down: drop the two snapshot tables, the column, the report table and the epoch table, in that order.
`scripts/migration-rerun.py:1114` hard-codes `("analysis", 33)`; bump it with this migration (fix 14;
`fails.md:4102`, `:4067`). Plain tables, no
foreign keys, as in 032/033.

### 1b. Legacy write-path change (D-26; in 385's scope)

Today `opportunity_compute_state.computed_at` is written only by `upsert`
(`app/repositories/opportunity_compute_state.py:30-43`), which runs only on an **empty** compute
(`servicer.py:5229-5236`). `write_cursor`'s `ON CONFLICT` updates only `live_only_cursor` (`:45-60`), and
a cursor-less non-empty compute writes no state row at all (`servicer.py:5223-5227`). So
`computed_at` does not mark the last full compute.

Change in `_replace_and_stamp_compute_state` (`servicer.py:5212`):
- **Always** open the opportunities transaction (`self._opportunities_repo.transaction()`), whether or
  not a cursor exists.
- Run `replace_for_user(…, conn=conn)` in it.
- Stamp `computed_at = now()` on the **same connection**, with a new repository method
  `stamp_full(user_id, conn=conn)`:

  ```sql
  INSERT INTO analysis.opportunity_compute_state (user_id, computed_at, valid_until)
  VALUES ($1, now(), to_timestamp(0))
  ON CONFLICT (user_id) DO UPDATE SET computed_at = now()
  ```

  `valid_until` and `live_only_cursor` are untouched on conflict.
- The cursor write (when present) and the empty-universe `upsert` stay as they are.

`now()` is constant within a transaction, and `replace_for_user` defaults fresh rows'
`computed_at` to `now()` (`opportunities.py:117`). So:
- every fresh row has `computed_at == T_full` exactly;
- carried rows keep an older `computed_at`, so `< T_full` (`opportunities.py:97-98`);
- healed rows are re-stamped `now()` later, so `> T_full` (`opportunities.py:186`).

**C-16 PRESERVE.** The only production reader of the state row reads `valid_until`
(`servicer.py:5061-5062`), plus `live_only_cursor` at `:5893`. Nothing in production reads
`computed_at`, and no scenario names the table: grep of `services/*/acceptance/*.feature` and
`docs/sdd/business-rules/platform.feature` for `compute_state`/`compute-state` finds nothing.

Tests:
- a unit test of the stamp;
- a **`real_pg`** test that runs `_replace_and_stamp_compute_state` for a cursor-less non-empty
  compute and asserts that fresh rows equal `T_full`, a carried row is earlier and a healed row is
  later, so fakes cannot mask the write path (`fails.md:576`).

Affected code: `app/handlers/servicer.py` (`_replace_and_stamp_compute_state`) and
`app/repositories/opportunity_compute_state.py` (`stamp_full`).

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
signal source and session, on its final outcome, **after the `data_stage_users` commit**, as
`snapshot_users` is (`data_stage.py:303-304`; second-pass fix 12). The existing `snapshot_users{outcome}` is unchanged.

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
    - pair filter `bound ∨ covered`, where `covered` is computed on **pre-deny coverage** (D-27,
      reopening D-23; legacy `live_loop.py:174-181`, `servicer.py:5798-5799, 6020-6028`). The builder
      uses a new `live_coverage_pre_deny(definition, symbol, *, held, in_snapshot, in_watchlist,
      blend_id)`: `live_coverage` with `denied_symbols` treated as empty, so the deny checks at
      `evaluation_parity.py:138-144` do not fire. To that it adds the signal conjunct.
      - The dispatcher's `live_coverage` is **unchanged** (381 § 3).
      - **For the blend**, `live_coverage` returns `not_covered` (`evaluation_parity.py:130-131`), so
        instead `covered = live_enabled ∧ blend_enabled ∧ (system row fundsignal ∨ fail-open
        trigger)`, with no `¬denied` conjunct (legacy force-run `servicer.py:5771-5799`).
      - Rule 3 then turns denied pairs into muted rows (0/0 when ¬held, per D-22(b)). A held ∧ denied
        pair, including a blend exit row, keeps its row;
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

**Enqueue (fix 7; second-pass fix 7).**
- **Trigger:** `_closing` (`evaluation_ensure.py:339-352`) enqueues `aux_job(LEGACY_PARITY_KIND, S)`
  when `evaluation_runs.closed_at IS NOT NULL`. The clause sits **before** `_closing`'s
  `if parity: return` (`:346-347`), with its own guard on
  `count_by_run(aux_run_id(LEGACY_PARITY_KIND, S))`, like `:348-352`: enqueue when `total == 0`;
  when every job is finished and no row was written, WARN `evaluation legacy parity not written:
  session=%s`.
- **Window membership:** `_WINDOW_SQL` (`:38-50`) gains an "`evaluation_legacy_parity` row missing"
  clause, so the session stays in the window until its report exists.
- **Enqueue time window:** `(S + 1 day) 07:00 ≤ now() < (S + 1 day) 13:00 America/New_York`.
  - k = 6 h covers a worker backlog or a restart, and runs past finality at `closed_at + 16 h`
    (≈ 08:00, `data_stage_ensure.py:34`).
  - The time is computed in SQL with `AT TIME ZONE 'America/New_York'` (`evaluation_parity.py:48`).
- **Bound to sessions after the first deploy:** the clause also requires `d.session_date >=` the
  migration's install date. 034 records it in a one-row `analysis.evaluation_legacy_parity_epoch`
  table, which keeps the 7-day `_WINDOW_SQL` from producing a week of warnings on first deploy.
- **Outside the time window:** WARN `legacy parity skipped: outside window: session=%s`, once per
  session per process (`_warn_once`, `:262-267`). The session gets no row and breaks the streak.
  Nothing is backfilled.
- **Kill switch:** runs under `pipeline.evaluation_enabled`; the handler returns `Succeeded()` when
  the switch is off (D-19).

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
- **Excluded before stratifying (second-pass fixes 5, 6):**
  - **`inputs` strategies** (with `fundamental_inputs` formulas or sector overrides) are bucketed
    `not_comparable{inputs}` before sampling, so the sector and snapshot loaders are never needed
    (`servicer.py:1497-1498, 2036`).
  - **Deny and cooldown are not excluded.** 369's `entry_denied` takes only `deny_list` and
    `fundamentals_unavailable` (`migrations/033…up.sql:24`; `evaluation_strategy.py:241-257`), and
    cooldowns (`resolve_cooldown_days`, `:282`) feed only the fold. `entry_readiness` and
    `exit_readiness` are the unmodified `trace_rule` output (`:270-275, 329-330`), and legacy
    `EvaluateReadiness` ignores deny and cooldown too (`servicer.py:4112-4230`). So those rows
    stratify normally.
- **Legacy readiness inputs (D-24, second-pass fix 4: no splice).**
  - `compute_readiness_row` (`readiness.py:37`) is fed by `LegacyReadinessPort`, which
    **re-implements** the bars and benchmark loaders. `_fetch_bars_paged` and
    `_load_benchmark_bars_windowed` read without `stored_only` (`servicer.py:1554-1563, 2082`).
  - The port mirrors 369: a `load_primary_bars`-style `stored_only` read of
    `[day_end(S) − 400 d, day_end(S)]` (`evaluation_inputs.py:92-123`), then `has_session_bar`
    (`:125-126`). Benchmark bars are read the same way.
  - A miss means a **redraw**. There is no fresh fetch, no vendor call, no warm-marking and no
    splice.
  - 198 point-in-time fundamentals come through `_load_fundamentals`.
- **Redraw triggers (second-pass fix 5).** The port records each of these, and a sampled pair with
  any of them is redrawn from its stratum (the next pair in hash order), counted and logged:
  - a bars or benchmark miss (`has_session_bar` false);
  - a benchmark fetch failure;
  - a `_load_fundamentals` PIT failure, which today degrades to `[]` (`servicer.py:1920-1921`);
  - a bars error that `compute_readiness_row` swallows (`readiness.py:64-71`). The port's
    `fetch_bars` wrapper records it before returning or raising;
  - a **per-pair `asyncio.timeout`**, which bounds `compute_readiness_row`'s whole body, since it
    holds `bars_sem` across evaluation (`readiness.py:64-89`).
- **Redraw cap.** At most 100 redraws per aspect. Reaching the cap means a systemic outage: the
  readiness aspect is written `truncated = true`, so `counts = false`. Because failures are
  transient, the draw order is deterministic but the **outcome** is not reproducible.
- **Calls (fix 15).** Port calls carry `owner_metadata(user)` plus a per-job `x-trace-id`, and run on
  `_readiness_materializer_bars_sem`. The evaluator runs with `component_sem=None`
  (`servicer.py:2194, 4800`).
- **Finality (D-24 note).** `data_stage.finality` runs at `closed_at + 16 h`
  (`data_stage_ensure.py:34`), about 08:00 New York. A run that starts after it reads
  `analysis.data_stage_finality` for (S, symbol), and `result = 'adjusted'` means
  `not_comparable{finality}`, outside the counts. Otherwise both sides read the same stored S bar, so
  finality is an edge case of late runs.

**Opportunity aspect (381 § 2.3, as amended by D-16, D-22, D-25, D-26; second-pass fix 3):**
- **Inputs.**
  - Legacy rows are read raw from `analysis.opportunities`, with the user's
    `opportunity_compute_state` row (D-11). Legacy `muted` = `provenance ? 'denied'`
    (`opportunities.py:298`).
  - Projection rows come from `projection_opportunities(user, S, conn=conn, …)`.
  - The job reads one user per `job.db()` call.
- **T_full (D-26)** = the user's `opportunity_compute_state.computed_at`, now stamped on every full
  compute (§ 1b).
- **Per-user classification, first match wins:**
  1. not in S's snapshot → `not_snapshotted`;
  2. **no state row, or `T_full` < S's `data_stage_runs.done_at`** → `stale`. `done_at` rather than
     `closed_at`: a compute between the close and the data stage's end may not see S's stored bar,
     and the 00:00Z daily refresh lands after `done_at` (about 21:40Z in winter, 20:40Z in summer);
  3. `T_full` ≥ New York midnight after S → `window`.
- **Per-row classification, first match wins:**
  1. `row.computed_at > T_full` → `healed`;
  2. `row.computed_at < T_full` → `carried`;
  3. `row.computed_at = T_full` → compared on the merits.
- **Markers/sentinels, defined explicitly.** This is the **zeroed** set: provenance `unavailable`,
  `fundamentals_unavailable`, and non-held `formula_unreadable` / `evaluation_failed` rows with
  `conviction = 0` (`servicer.py:6325-6345`). It is **not** `_PROVENANCE_STRUCTURAL_MARKERS`
  (`opportunities.py:31-38`).
  - A **held** `evaluation_failed` row is not zeroed (`servicer.py:6330-6338`). It is compared like
    any attributed row; when the projection row has a failure it is `projection_unevaluated`.
- **Speculative cut.** `opportunity.max_universe_size` cuts only the speculative tail, which is
  neither curated nor muted (`servicer.py:6032-6042`). Every curated or muted candidate is attributed
  or muted, so the cut affects only `unattributed` rows.
- **New projection-side buckets:**
  - `not_comparable{stale}` (projection side): a stale user's projection rows with no legacy
    counterpart.
  - `projection_only{blend_unverified}`: legacy suppresses the blend when F is empty
    (`servicer.py:5783-5786`) while the projection keeps it, failing open.
  - `not_comparable{projection_unevaluated}`: a projection row that is deferred or failed, paired
    with a normal legacy row. It is **in the ratio**, like `fallback`.
- **Denominator (pinned):**
  `denominator = compared + not_comparable{stale} + not_comparable{carried} +
  not_comparable{fallback} + not_comparable{projection_unevaluated} + legacy_only{membership}`.
  - **Outside it:** `healed`, `window`, `not_snapshotted`, `unattributed`, markers/sentinels,
    `changed{binding_not_live}`, `legacy_only{binding_unevaluable}`, `paired_with_marker` and
    `projection_only{…}`.

**Row walk (second-pass fix 3).** Every legacy and projection row type lands in exactly one bucket:

| Row type | Legacy bucket | Projection bucket | In ratio |
|---|---|---|---|
| user not snapshotted | `not_comparable{not_snapshotted}` | `not_comparable{not_snapshotted}` | no |
| stale user, both sides | `not_comparable{stale}` | `not_comparable{stale}` | yes (legacy side counted) |
| stale user, projection only | — | `not_comparable{stale}` | no |
| `window` user | `not_comparable{window}` | `not_comparable{window}` | no |
| healed row | `not_comparable{healed}` | `not_comparable{healed}` | no |
| carried row | `not_comparable{carried}` | `not_comparable{carried}` | yes |
| `strategy_id = ""` | `unattributed` | — | no |
| zeroed marker/sentinel | `markers/sentinels` | `paired_with_marker` (if present) | no |
| held `evaluation_failed`, projection evaluated | `compared` | `compared` | yes |
| normal legacy, projection deferred/failed | `not_comparable{projection_unevaluated}` | same | yes |
| normal legacy, projection fallback from older session | `not_comparable{fallback}` | same | yes |
| both normal, equal fields (action may differ) | `compared` (+ `changed{action}`) | `compared` | yes |
| both normal, field mismatch | `compared`, counted as mismatch | `compared` | yes |
| bound to active non-live strategy | `changed{binding_not_live}` | `changed{binding_not_live}` | no |
| bound to inactive/unknown strategy | `legacy_only{binding_unevaluable}` | — | no |
| legacy only, otherwise | `legacy_only{membership}` | — | yes |
| projection only, blend kept fail-open | — | `projection_only{blend_unverified}` | no |
| projection only, otherwise | — | `projection_only{uncapped_live|rotation_not_due|signal_snapshot_diff|fallback}` | no |

**Add-up rule.** `legacy rows` and `projection rows` each equal the sum of their column above
(`changed{action}` sits inside `compared`). If either sum is off, the row has `counts = false` and a
WARN names the session and the off-by count (AC-23).

**Report (D-12; fix 17; second-pass fix 8).** One insert-once row per (S, aspect). A retried job skips
any aspect whose row already exists and computes only the missing one. Each row holds:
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
- **Instruments:**
  - `record_evaluation_parity(aspect, result)` (`telemetry.py:752-755`) with aspects
    `legacy_readiness` and `legacy_opportunity`. The `result` values are:
    - `match` and `mismatch`;
    - `not_comparable_inputs`, `not_comparable_finality`, `not_comparable_definition`;
    - `redraw`;
    - `stale`, `carried`, `healed`, `window`, `not_snapshotted`, `fallback`;
    - `projection_unevaluated`, `paired_with_marker`, `membership`;
    - `unattributed`, `binding_not_live`, `binding_unevaluable`;
    - `projection_only`, `blend_unverified`.

    `result="carried"` and the other bucket results are read **per aspect**: the readiness aspect
    has no `carried`.
  - `analysis.opportunity.blend_unverified` is incremented **only by the comparator** in 385. 381's
    serving path must not count the same rows a second time once it calls the builder.
  - None of these carries an identifier label.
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

## Appendix — exact amendment text for 381 (current; supersedes earlier revisions)

For the coordinator to mirror onto `feature/pipeline-cutover`. Each block names the 385 decision
behind it.

**381 § 4.2, rule 1 (D-23 as reopened by D-27):** append:

> `covered` is computed on **pre-deny coverage**: `live_coverage` with `denied_symbols` treated as
> empty, in a builder-only variant `live_coverage_pre_deny`. The dispatcher's `live_coverage` is
> unchanged (§ 3). For the blend strategy, `live_coverage` returns `not_covered`, so instead
> `covered = live_enabled ∧ engine.fundamentals_blend_enabled ∧ (the system snapshot row marks the
> symbol fundsignal ∨ the N5 fail-open trigger)`, with no `¬denied` conjunct. Rule 3 then turns denied
> pairs into muted rows. A held ∧ denied pair, including a blend exit row, keeps its row.

**381 § 4.2, rule 3 (D-22(b)):** append:

> A muted ∧ ¬held row carries a 0/0 readiness placeholder (legacy `servicer.py:5758, 6021-6026`), even
> though 369 stores a full trace for `entry_denied = 'deny_list'`.

**381 § 4.2, rule 4 (rev-3 fix 13):** replace "Signal fields read the snapshot (user ∪ system)" with:

> Signal fields (best conviction, direction, headline) read the snapshot as user ∪ system, with the user row
> winning a tie; `fundsignal` is read from the system row only.

**381 § 4.2, rule 6 (rev-3 fix 12):** append:

> `_action_for` returns `None` for sell ∧ ¬held and for hold/watchlist; the rule then falls through to
> ADD if held, else ENTER.

**381 § 2.2, sample (D-17; rev-3 fix 11):** replace "take the first per stratum" with:

> take pairs by a stratified round-robin over strata `(user, strategy, leaf fn)`: strata in order of
> their first hash, each visit taking the stratum's next not-yet-taken pair in hash order, until 100
> pairs or every stratum is exhausted. The compared rule is exit when the pair is in position, else
> entry. Only rows on the current definition fingerprint are candidates; a changed definition is
> `not_comparable{definition}`, outside the counts. Strategies with `fundamental_inputs` formulas or
> sector overrides are bucketed `not_comparable{inputs}` before sampling. Deny and cooldown rows
> stratify normally, because the stored traces are unmodified.

**381 § 2.2, bars (D-24; rev-4 fix 4):** replace the "Bars:" bullet with:

> **Bars**: primary and benchmark history are read `stored_only` for `[day_end(S) − 400 d, day_end(S)]`
> and must pass `has_session_bar`, as 369 does (`evaluation_inputs.py:92-126`). There is no fresh
> fetch and no splice. A pair is redrawn from its stratum, in hash order, on any of these:
> - a bars or benchmark miss;
> - a benchmark failure;
> - a point-in-time fundamentals failure;
> - a bars error swallowed by `compute_readiness_row`;
> - its per-pair timeout.
>
> Redraws are counted and capped at 100 per aspect; reaching the cap makes the aspect truncated, with
> `counts = false`. A run that starts after `data_stage.finality` buckets a pair with an `adjusted`
> finality row as `not_comparable{finality}`.

**381 § 2.3 (D-16 → D-25 → D-26, D-22(a); rev-4 fix 3):** replace the bucket list and the add-up
with:

> **T_full** is the user's `opportunity_compute_state.computed_at`. It is stamped with `now()` in
> the same transaction as every full legacy compute (385 § 1b).
>
> **Per user, first match wins:**
> 1. not snapshotted → `not_snapshotted`;
> 2. no state row, or `T_full` < S's `data_stage_runs.done_at` → `stale`;
> 3. `T_full` ≥ New York midnight after S → `window`.
>
> **Per row, first match wins:**
> 1. `row.computed_at > T_full` → `healed`;
> 2. `row.computed_at < T_full` → `carried`;
> 3. otherwise the row is compared on the merits.
>
> **Markers/sentinels** are the zeroed set: `unavailable`, `fundamentals_unavailable`, and non-held
> `formula_unreadable` / `evaluation_failed` rows. A held `evaluation_failed` row is compared.
>
> **New projection-side buckets:**
> - `paired_with_marker`;
> - `not_comparable{stale}`, for a stale user's projection-only rows;
> - `projection_only{blend_unverified}`;
> - `not_comparable{projection_unevaluated}`, in the ratio.
>
> **Denominator** = `compared + not_comparable{stale, carried, fallback, projection_unevaluated} +
> legacy_only{membership}`.
>
> Each side's rows must add up to its column of the row walk in 385 design § 5. The
> `max_universe_size` cut affects only `unattributed` rows.
