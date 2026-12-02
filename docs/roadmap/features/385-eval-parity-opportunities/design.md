# Design: eval-parity-opportunities — rev 7 — APPROVED

**Created**: 2026-12-01
**Rounds**: 2 + five independent adversary passes (full; the fifth returned APPROVE-WITH-CHANGES and
judged the design converged; termination: at the approval gate; rev 7)
**Approved by**: user @ 2026-12-02 — "Approve (Recommended)" (rev 7 — APPROVED)
**Grounded in**: recon.md
**Debate register**: debate.md
**Binding inputs**: 381 design §§ 2 and 4.2 (`origin/feature/pipeline-cutover`, rev 26, D-19). A
deviation reopens 381 § 2. **D-28 amends 381 §§ 2.1/2.3**: the opportunity comparison runs at evaluation
close against an in-process legacy compute, replacing the next-morning stored-row comparison and its
stale/carried/healed/window buckets (D-16, D-25 and D-26 superseded). **D-17/D-24 are the ruled reading
of 381 § 2.2**, and D-22/D-27 amend § 4.2. The exact text is in the appendix, to be mirrored onto 381's
branch. D-18 corrects 381 § 2.1's C-16 labels only (behaviour unchanged).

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

Down: drop the two snapshot tables, the column and the report table, in that order. (Rev 4's epoch
table is dropped from the design: both aspects now enqueue inside time windows relative to S, so
nothing can backfill; C-18, third-pass #6.)
`scripts/migration-rerun.py:1114` hard-codes `("analysis", 33)`; bump it to `("analysis", 34)` with
this migration (fix 14;
`fails.md:4102`, `:4067`). Plain tables, no
foreign keys, as in 032/033.

### 1b. (Removed by D-28)

Rev 4's legacy write-path change (D-26: stamping `opportunity_compute_state.computed_at`) is
withdrawn. The opportunity aspect now computes the legacy queue in-process at evaluation close (§ 5a),
so no stored `computed_at` is interpreted. 385 makes no change to the legacy write path.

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
    - **readiness and conviction source (third-pass fix 3)**: from `exit_readiness` when the snapshot
      marks the symbol held, else from `entry_readiness`, as legacy does
      (`servicer.py:6231-6232`: `rule = "exit" if c["is_held"] else "entry"`). This keys on snapshot
      `held`, not on 369's `in_position`. A muted ∧ ¬held row is 0/0 (D-22(b)). A held ∧ denied row
      keeps its exit trace (`servicer.py:6024-6025`). AC-47 covers held ∧ ¬in_position;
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

### 5. Legacy parity: two jobs (FR-8…FR-11; D-7, D-8, D-11…D-13, D-17, D-22, D-24, D-28)

D-28 splits the parity work into two job kinds writing the same report table (one row per
(S, aspect)):
- `evaluation.legacy_parity_opportunity` (§ 5a) runs in the **evening**, when S's evaluation run
  closes.
- `evaluation.legacy_parity_readiness` (§ 5b) runs at **07:00 New York** the next morning
  (unchanged, for finality).

Both run under `pipeline.evaluation_enabled`; each handler returns `Succeeded()` when it is off
(D-19). A retried job skips the work if its aspect's row already exists.

#### 5a. Opportunity aspect, computed at close (D-28, D-29; rev 6)

**Enqueue.** `_closing` (`evaluation_ensure.py:339-352`) enqueues
`aux_job(LEGACY_OPPORTUNITY_KIND, S)` before its `if parity: return` (`:346-347`), guarded by its own
`count_by_run(aux_run_id(LEGACY_OPPORTUNITY_KIND, S))`. With `total == 0` it enqueues; when every job
has finished and no row exists it logs WARN `evaluation legacy parity not written: session=%s
aspect=opportunity`.
- **When:** `evaluation_runs.closed_at IS NOT NULL`. The closing rounds are done, so the fallback
  predicate's `deferred`/`unrun` rows exist (`evaluation.py:82-91`).
- **Window:** `now() < closed_at + 3 h`.
- **Outside the window:** WARN `legacy parity skipped: outside window: session=%s aspect=opportunity`,
  only when the window ended within the last 24 h. Nothing backfills.
- **`_WINDOW_SQL` (`:38-50`):** gains "fewer than 2 `evaluation_legacy_parity` rows for S".

**Handler.**
- At **start**, it re-checks `now() < closed_at + 3 h` (rev-6 fix 4). A retry after a deadline kill
  that lands outside the window writes no row and logs the skip WARN.
- For each user in S's `data_stage_users` with `snapshotted` (`SYSTEM_IDENTITY` skipped),
  sequentially:
  1. `rows, obs = await asyncio.wait_for(port.compute_legacy(user), PER_USER_COMPUTE_S)`, outside
     any `job.db()` block (rev-6 fix 3). The port calls `_compute_opportunities(user_id, meta, *,
     observe_only=True)` (`servicer.py:5701`).
     - With `observe_only=True` the method returns `(rows, Observation)` instead of
       `(rows, cursor)`. The cursor is discarded.
     - `Observation` is built from the same compute's locals (rev-6 fix 1; `servicer.py:5718-5723,
       5885-5900`):
       - `signal_symbols` (and the per-symbol best signal);
       - `held` (from `held_value_by_symbol`);
       - `bindings`, in the **normalized** form the compute itself uses (`_normalize_symbol`,
         `servicer.py:5745-5747`; rev-7 fix 7);
       - `live_by_symbol_capped` (after `_capped_live`);
       - `pool`;
       - `chunk`;
       - `range_start`, from `range_msg.start` of `_recent_range(400)` (`servicer.py:6050`; rev-7
         fix 1);
       - `session_end_seconds`: the newest bar seen across the compute (`servicer.py:6071, 6120,
         6389-6392`), or `0` when no bars were fetched (rev-7 fix 4);
       - `drain_degraded`: set in the `except grpc.RpcError` branches of `_drain_active_signals`
         (`servicer.py:6852-6854`) and the bindings drain (`:6464-6466`), **only** under
         `observe_only`. These branches today return a partial list silently (rev-7 fix 5).
     - Today the method returns only `(rows, cursor)` (`:5703, 6423`). Those inputs are locals, so
       they are not otherwise observable (O-45's derivability claim reopened; `fails.md:2724-2726`).
     - The flag also skips `_log_live_only_shortfall`, and it builds the evaluator with
       `component_sem=None` (serial; values identical) instead of the interactive
       `_component_series_sem` (`servicer.py:6046-6049`).
  2. `proj = await projection_opportunities(user, S, conn=conn, …)` inside one `job.db()` block.
  3. Classify in memory.
- **Start rule (rev-7 fix 2):** a user starts only if
  `elapsed + PER_USER_COMPUTE_S + 2·HANDLER_BLOCK_CAP_S (projection read) + 2·HANDLER_BLOCK_CAP_S
  (report write) ≤ ATTEMPT_DEADLINE_S − STOP_GRACE_S`, that is `elapsed ≤ 890 − 300 − 60 − 60 = 470 s`.
  Otherwise the handler stops and writes the row once with `truncated = true`.
- **No continuation (rev-7 fix 3).** There is no cross-attempt continuation and no persisted per-user
  progress:
  - **Early self-stop:** writes the row **once** with `truncated = true`. The row is insert-once, so it
    is final for S (`counts = false`; AC-61).
  - **Killed attempt** (deadline or crash): leaves **no** row. The retry recomputes every user, which is
    safe because the compute is read-only, and it re-checks `now() < closed_at + 3 h` at its start
    (AC-60).
- **`drain_degraded` user:** classified `not_comparable{compute_failed}`, not into drift buckets,
  because a partially drained input would mislabel rows as drift (rev-7 fix 5).

**Budgets (rev-6 fix 4, rev-7 fix 2; `fails.md:4271-4273`).**
- **Ceilings from the worker:**
  - `ATTEMPT_DEADLINE_S = 900` (`job_graph.py:32, 572-577`);
  - `STOP_GRACE_S = 10` (`:33`);
  - `HANDLER_BLOCK_CAP_S = 30` for any `job.db()` (`:43, 315`).
- **A `job.db(budget)` can take about 2 × budget:** a gate wait bounded by `budget` (`:322-325`), then
  `bounded_txn` with its own `budget` (`:349-357`; `read_budget.py:215-219`). So the start rule above
  reserves `2·30 s` for the projection read and `2·30 s` for the report write.
- **`PER_USER_COMPUTE_S = 300`**. It wraps only the port call and never a `job.db()` block (lint rule
  `tests/test_job_handler_contract.py:87-92`).
- **Users per attempt, worst case:**
  - a user that hits every cap takes 300 + 60 = 360 s;
  - the second user starts at elapsed 360 ≤ 470;
  - the third would start at 720 > 470, so the handler stops instead.

  That is **2 worst-case users per attempt**; typical computes take seconds. A session whose users do
  not fit is truncated (`counts = false`), never silently partial.
- **The shared `asyncio.Lock` gate** (`job_graph.py:402`) serializes only DB acquisition, and the
  legacy compute holds none of it.

**C-11 deviation: a named exception to the handler DB contract (rev-6 fix 3).**
`tests/test_job_handler_contract.py` is a **file-scoped AST lint** (`:165-167`) with no notion of job
kind. Enforcement is therefore by file:
- **Lint rule:** any reference to `LegacyOpportunityPort` or `compute_legacy` under `app/jobs/`
  outside `app/jobs/evaluation_legacy_opportunity.py` fails. That one file is the single file-keyed
  exception, named in the test with this feature's ID.
- **Port location:** the port class lives in `app/engine/legacy_opportunity_port.py`, outside
  `app/jobs/`.
- **Non-observe path unchanged (rev-7 fix 6):** with `observe_only=False`, the default, the refresh and
  kick callers still receive `(rows, cursor)`, write the cursor and emit the 366 shortfall INFO
  (`servicer.py:5194-5195`). A unit test and AC-65 pin this as byte-identical to today.
- **Write-freedom proof:** **AC-48** (`real_pg`). Run the job against seeded tables and assert that
  `analysis.opportunities` and `analysis.opportunity_compute_state` are byte-identical before and
  after. Rev 5's test with write-raising repositories is dropped as tautological.
- **The port's DB reads** (service pool, no transaction): `strategies_repo.list_live_enabled`,
  `get_by_owner_and_id`, `opportunity_compute_state_repo.get`, `opportunities_repo.read_attributed_rows`.

**Side effects of the in-process legacy compute** (rev-6 fix 5 additions marked ✚)

| Side effect | Evidence | Treatment |
|---|---|---|
| Writes to opportunities, the cursor or compute state | only in callers (`servicer.py:5212-5236, 6509-6510`) | not called; AC-48 byte-identical proof |
| Heal and recompute kicks | read path (`servicer.py:5240-5260, 5513-5578`) | not reached |
| `_log_live_only_shortfall` state and INFO | `servicer.py:5191-5200, 5900` | **neutralized** by `observe_only` |
| ✚ `_sector_cache` mutation (TTL cache of current sectors) | `servicer.py:1501-1509` | accepted. It caches a true current sector for `_SECTOR_CACHE_TTL_SECONDS`; the nightly refresh does the same. Values are unchanged, only fewer RPCs |
| ✚ marketdata warm-set add on `GetBars`/`BatchGetBars` | `services/xstockstrat-marketdata/internal/service/asset_servability.go:91-101` | accepted. It is identical to the nightly refresh's reads of the same symbols |
| ✚ `GetFundamentalsMulti` through `resolve_fundamentals_universe` (blend), which may vendor-resolve and upsert marketdata's fundamentals cache | `servicer.py:5762, 5777`; `live_loop.py:186, 225`; `marketdata_service.go:1871+` | accepted. Identical to the nightly refresh. It runs only when the blend is live and enabled |
| ✚ ERROR from `log_isolation_tally` when every candidate fails evaluation | `app/services/isolation.py:15-25` | accepted. It is a true observation, and it is attributed to the parity job by the job's log context |
| WARN logs (BatchGetBars, benchmark failure, missing `ingested_at`) | `servicer.py:6125, 6135, 6013` | accepted |
| Grade cache read | `servicer.py:5686-5698` | read-only |
| RPC reads (ingest, portfolio, marketdata, indicators) | `servicer.py:5718-5723, 6105-6135` | accepted. These are the nightly refresh's reads, and `BatchGetBars`/`GetBars` are not `stored_only`, as in legacy |
| Semaphores | `servicer.py:6131, 6178, 6046-6049` | ✚ **corrected**: `_readiness_materializer_bars_sem` and `_candidates_sem` are background semaphores. `_component_series_sem` is the **interactive** `GetIndicatorSeries` semaphore, so `observe_only` builds the evaluator with `component_sem=None`, avoiding interactive contention without changing values |
| `record_opportunity_recompute` | refresh wrapper (`servicer.py:6513`) | not emitted |
| Ledger, notify, `readiness_cache`, live-enrich memo | none (grep) | none |

**The input gap, stated honestly (rev-6 fix 2).**
- **The snapshot** is taken at data-stage pass 1, which runs at the close plus
  `pipeline.data_stage_delay_minutes`. It is reused across passes (`@AC-41`).
- **The legacy compute** runs between `closed_at` and `closed_at + 3 h`. `closed_at` comes after up to
  4 data-stage passes and 3 evaluation passes, 30 minutes apart (`data_stage_ensure.py:33`,
  `jobs/data_stage.py:45`, `jobs/evaluation.py:21`, `evaluation_ensure.py:205-217`).
- **So the gap** is typically under an hour, but it can reach several hours. It is not "minutes".
- **Drift guard:** every drift reason is derived from `Observation` versus the snapshot. Drift
  reasons sit **outside** the ratio (D-29).

**Legacy session guard (rev-6 fix 6, rev-7 fixes 1 and 4).**
- **End guard.** `Observation.session_end_seconds` must equal S's bar time (`servicer.py:6071, 6120,
  6389-6392`). The value `0` means no bars were fetched, and legacy then falls back to now
  (`:6390-6392`). That counts as **not** S, so the user is `legacy_session`.
- **Start guard** (369 precedent: `evaluation_parity.py:72-74`, `rc.computed_at − 400 d <=
  c.first_bar_time`). Legacy's window is `_recent_range(400)` ending **now** (`servicer.py:6050,
  7007-7015`). Once `now − 400 d` passes a projection row's first bar, the two sides warm
  path-dependent indicators over different spans, which would surface as unexplained mismatches.
  - The user is `legacy_session` when `Observation.range_start > min(first_bar_time)` over the
    user's S-evaluated projection rows.
  - This is per user, not per pair: legacy uses **one** `range_msg` per compute, so the earliest
    first bar is the binding constraint. A per-pair check would compare some pairs on a window legacy
    did not use for others in the same compute.
- **Outcome:** `not_comparable{legacy_session}`, outside the ratio. It is a timing guard, not a
  mismatch.
- **Which side bites in practice.** Within `closed_at + 3 h` an S+1 bar cannot exist, so the end guard
  only trips on a fetch failure (`0`). **Start skew is the real risk:** `now − 400 d` advances with
  wall-clock time, so a later run moves the window start past a projection row's first bar (Open
  Risks).

**Carried-row discriminator (rev-6 fix 8).** Rows from `read_attributed_rows` carry `computed_at`
(`opportunities.py:145-150`), and fresh rows have none (it is defaulted on insert,
`opportunities.py:117`). So a returned row with a non-null `computed_at` is
`not_comparable{rotation_carried}`.

**Classification order, first match wins:**
1. `not_snapshotted` / `compute_failed` / `legacy_session` (per user).
2. `unattributed` (`strategy_id = ""`).
3. Zeroed markers/sentinels: `unavailable`, `fundamentals_unavailable`, and non-held
   `formula_unreadable` / `evaluation_failed` (`servicer.py:6334-6338`).
4. `rotation_carried`.
5. `definition`: the fingerprint changed.
6. Drift from `Observation` vs the snapshot:
   - **legacy side:** `held_changed` (legacy held ≠ snapshot held), and `legacy_only` with reason
     `signal_snapshot_diff`, `binding_changed` or `strategy_after_run`;
   - **projection side:** `projection_only` with reason `held_changed` or `binding_changed`.
7. Then the merits buckets.

**Row walk (D-28 as amended by D-29).**

| Row type | Legacy bucket | Projection bucket | In ratio |
|---|---|---|---|
| user not snapshotted / compute failed / legacy session ≠ S | (none) or `not_comparable{…}` | `not_comparable{not_snapshotted / compute_failed / legacy_session}` | no |
| `strategy_id = ""` | `unattributed` | — | no |
| zeroed marker/sentinel | `markers/sentinels` | `paired_with_marker` (if present) | no |
| carried live-only row (`computed_at` set) | `not_comparable{rotation_carried}` | same, if present | **no** (D-29) |
| definition fingerprint changed | `not_comparable{definition}` | same | no |
| legacy held ≠ snapshot held, both present | `not_comparable{held_changed}` | same | no |
| legacy only: symbol's signal set differs from the snapshot | `legacy_only{signal_snapshot_diff}` | — | **no** (D-29) |
| legacy only: binding added or removed since the snapshot | `legacy_only{binding_changed}` | — | **no** (D-29) |
| legacy only: strategy created after the run (`created_at > done_at`, `evaluation.py:74`) | `legacy_only{strategy_after_run}` | — | **no** (D-29) |
| projection only: held changed since the snapshot | — | `projection_only{held_changed}` | **no** (D-29) |
| projection only: binding removed since the snapshot | — | `projection_only{binding_changed}` | **no** (D-29) |
| held `evaluation_failed` / `formula_unreadable`, projection evaluated | `compared` | `compared` | yes |
| normal legacy, projection deferred or failed | `not_comparable{projection_unevaluated}` | same | yes |
| normal legacy, projection fallback from an older session | `not_comparable{fallback}` | same | yes |
| both normal, fields equal (action may differ) | `compared` (+ `changed{action}`) | `compared` | yes |
| both normal, fields differ | `compared`, counted as a mismatch | `compared` | yes |
| bound to an active non-live strategy | `changed{binding_not_live}` | same | no |
| bound to an inactive or unknown strategy | `legacy_only{binding_unevaluable}` | — | no |
| legacy only, otherwise | `legacy_only{membership}` | — | yes |
| projection only, otherwise | — | `projection_only{<reason>}` | no |

**`projection_only` precedence, first match wins:**
1. `blend_unverified`;
2. `held_changed`;
3. `binding_changed`;
4. `uncapped_live` (from `Observation.live_by_symbol_capped`);
5. `rotation_not_due` (the symbol is in `Observation.pool` but not in `chunk`);
6. `signal_snapshot_diff` (`Observation.signal_symbols` vs the snapshot);
7. `fallback`;
8. `other` (terminal).

`blend_unverified` is a sub-reason counted once.

**Denominator (pinned, D-29):**
`denominator = compared + not_comparable{projection_unevaluated} + not_comparable{fallback} +
legacy_only{membership}`.

Every other bucket, including the D-29 drift reasons and `rotation_carried`, is outside it but is
still listed in the report. The ratio is `compared / denominator ≥ 0.8`.

**Add-up rule:**
- `legacy rows returned = unattributed + markers/sentinels + compared +
  not_comparable{rotation_carried | definition | held_changed | projection_unevaluated | fallback} +
  changed{binding_not_live} + legacy_only{binding_unevaluable | membership | signal_snapshot_diff |
  binding_changed | strategy_after_run}`;
- `projection rows = compared + not_comparable{not_snapshotted | compute_failed | legacy_session |
  rotation_carried | definition | held_changed | projection_unevaluated | fallback} +
  changed{binding_not_live} + paired_with_marker + projection_only{blend_unverified | held_changed |
  binding_changed | uncapped_live | rotation_not_due | signal_snapshot_diff | fallback | other}`.

`changed{action}` sits inside `compared`. Either sum off → `counts = false`, plus WARN (AC-23).

**Unexplained mismatch.** Every `compared` pair whose compared fields (conviction within 1e-9,
`passing`/`total`, `muted`) differ. Rows in every other bucket are explained. A gate session needs 0
unexplained mismatches.

#### 5b. Readiness aspect, at 07:00 New York (D-17, D-24 unchanged)

**Enqueue.** Like § 5a, with `aux_job(LEGACY_READINESS_KIND, S)`, when S's evaluation run is
`closed_at` and `(S + 1 day) 07:00 ≤ now() < (S + 1 day) 13:00 America/New_York`.
- k = 6 h covers a backlog and runs past finality at `closed_at + 16 h`, about 08:00
  (`data_stage_ensure.py:34`).
- Outside the window: the same once-per-session WARN, also only within 24 h of the window's end.
- No epoch table.

**Registry.** `build_registry(…, legacy_readiness=…, legacy_opportunity=…)`. `LegacyReadinessPort`
is RPC-only (D-8).

**Candidates (rev-3 fix 11).**
- The candidate is S's canonical result row per (user, strategy, symbol), with `def_fingerprint` =
  the **current** definition fingerprint, else `not_comparable{definition}`, outside the counts.
- The rows are good, with an active strategy and non-empty readiness.
- `SYSTEM_IDENTITY` is skipped.

**`inputs` predicate (third-pass fix 11).** Computed through the port from the **current**
definition: a `fundamental_inputs` formula, or `sector_params.has_overrides(definition)`. It does not
use 369's `inputs_differ` column, which also folds in the 198 PIT operand and is a stored, possibly
stale value (`evaluation_strategy.py:222-227`). Such strategies are `not_comparable{inputs}` and are
excluded before stratifying. 198 PIT strategies are compared.

**Deny and cooldown** rows stratify normally: the stored traces are unmodified `trace_rule` output
(`evaluation_strategy.py:241-257, 270-275, 282, 329-330`), and legacy `EvaluateReadiness` ignores
deny and cooldown too.

**Compared rule.** `exit_readiness` when the row is `in_position`, else `entry_readiness`. The
legacy side traces the same rule.

**Start rule (user ruling 3 at impl-spec review).** A pair or redraw starts only if
`elapsed ≤ ATTEMPT_DEADLINE_S − STOP_GRACE_S − PER_PAIR_S − 2·HANDLER_BLOCK_CAP_S = 900 − 10 − 60 − 2·30 = 770 s`,
with `started` taken at handler entry so the initial `job.db()` candidate read counts; otherwise the row is
written once with `truncated = true` (final for S, `counts = false`).

**Sample (D-17; third-pass fix 12).**
- Strata are `(user, strategy, leaf fn kind)`. The leaf `fn` kinds come **from the compared rule
  only**.
- Draw a round-robin in `sha256(session|user|strategy|symbol)` order: strata are visited in order of
  their first hash, and each visit takes the stratum's next not-yet-taken pair.
- The draw stops at 100 pairs or when every stratum is exhausted.

**Legacy inputs (D-24).** The port re-implements the bars and benchmark loaders as `stored_only`
reads of `[day_end(S) − 400 d, day_end(S)]`, following `load_primary_bars`/`has_session_bar`
(`app/jobs/evaluation_inputs.py:92-126`; third-pass fix 9 corrects the path). There is no splice,
no fresh fetch and no vendor call. PIT fundamentals come through `_load_fundamentals`.
- **Empty benchmark (third-pass fix 9).** An empty stored benchmark series means **no benchmark**,
  not a redraw, as in 369 (`app/jobs/evaluation_inputs.py:175-176`,
  `app/jobs/evaluation_strategy.py:235-236`). A non-empty benchmark that fails `has_session_bar`, or
  a benchmark RPC error, is a redraw.

**Redraw triggers.**
- a primary miss (`has_session_bar` false);
- a benchmark RPC error, or a non-empty benchmark that misses S's bar;
- a `_load_fundamentals` PIT failure (`servicer.py:1920-1921`);
- a bars error swallowed by `compute_readiness_row` (`readiness.py:64-71`), recorded by the port's
  `fetch_bars` wrapper;
- the per-pair timeout.

Each redraw takes the stratum's next pair, counted and logged. The cap is 100 redraws per aspect; at
the cap the aspect is `truncated`, so `counts = false`. The draw order is deterministic, but the
outcome is not reproducible, because failures are transient.

**Per-pair timeout (third-pass fix 10).** `asyncio.timeout(PER_PAIR_S)` wraps the whole
`compute_readiness_row` call, **including** its wait on `_readiness_materializer_bars_sem`
(`readiness.py:64`), which it holds across evaluation (`:64-89`). It is sized as `PER_PAIR_S = 60 s`:
the semaphore default is 2, a 400-day stored read takes a few seconds and evaluation is serial
(`component_sem=None`), so 60 s absorbs a full semaphore queue without masking a hung RPC.

**Finality.** A run that starts after `data_stage.finality` reads `analysis.data_stage_finality`;
`adjusted` → `not_comparable{finality}`, outside the counts.

**Calls.** `owner_metadata(user)` plus a per-job `x-trace-id`; `_readiness_materializer_bars_sem`;
the evaluator with `component_sem=None`.

#### 5c. Report (both aspects)

One insert-once row per (S, aspect). A retry skips an aspect whose row exists. Each row holds:
- the denominators and every bucket;
- compared and mismatch counts (details capped at `PARITY_DETAIL_LIMIT`);
- **every candidate live strategy and every leaf `fn` kind, with its compared count, including
  zeros** (third-pass fix 8);
- the readiness redraws;
- `truncated`;
- the session's `signals_truncated` users;
- `counts = sums add up ∧ ¬truncated ∧ thresholds met`. The thresholds are:
  - **readiness:** ≥ 50 compared and 0 unexplained mismatches;
  - **opportunity:** ratio ≥ 0.8, ≥ 50 compared and 0 unexplained mismatches.

**Observability.** `record_evaluation_parity(aspect, result)` (`telemetry.py:752-755`), with aspects
`legacy_readiness` and `legacy_opportunity`. The result values are:
- `match` and `mismatch`;
- `not_comparable_inputs`, `not_comparable_finality`, `not_comparable_definition`;
- `held_changed`, `rotation_carried`, `compute_failed`, `not_snapshotted`, `legacy_session`;
- `signal_snapshot_diff`, `binding_changed`, `strategy_after_run`;
- `projection_unevaluated`, `fallback`, `paired_with_marker`, `membership`;
- `unattributed`, `binding_not_live`, `binding_unevaluable`;
- `projection_only`, with sub-reason `blend_unverified` counted only once, under
  `projection_only`;
- `redraw`.

None carries an identifier label. `analysis.opportunity.blend_unverified` is counted only by the
comparator in 385. `packages/otel/produced-signals.tsv` is **unchanged**: no alert or dashboard queries
these series (rev-7 confirmation). `signal_snapshot{outcome}` is counted after the users commit (§ 2).

Log lines:
- INFO `evaluation legacy parity report`;
- WARN `evaluation legacy parity mismatch`, `evaluation legacy parity buckets do not add up`,
  `legacy parity skipped: outside window` and `evaluation legacy parity not written`.

**Gate evaluation (FR-11, 381 AC-13; D-21).** The gate is evaluated by a documented streak query in
`services/xstockstrat-analysis/docs/evaluation.md`: 10 consecutive sessions per host with `counts = true` on both aspects, plus
coverage over the window. The deploy-hold start and end are recorded in 381's `context.md`. No streak
logic lives in code (R-4).

### 6. Consumer surface

None. This is internal evidence for 381's gate (C-14). 381 FR-7/FR-9 serves the builder on
`/insights` and the `list_opportunities` tool.

## Rejected Alternatives

- `R-6` Interpret stored legacy rows next morning with a `T_full` stamp (D-26): superseded by D-28.
  The stored queue mixes computes, carries and heals; an in-process compute at close sees nearly the
  same state (the gap is bounded and guarded, § 5a), with no write-path change.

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

- [ ] **The 381 appendix (D-17, D-22, D-24, D-27, D-28) must be mirrored onto 381's branch** before
  381's `/sdd-spec`. To be addressed by the coordinator.
- [ ] **The evening legacy compute adds one full compute per user per session** on the refresh's
  background semaphores. It is bounded by `PER_USER_COMPUTE_S` and the 470 s start rule (§ 5a). Watch
  `analysis.pipeline.db.duration` and the semaphore queues during the parity window.
- [ ] **The C-11 file-keyed lint exception** (`app/jobs/evaluation_legacy_opportunity.py`) ends with 381,
  which deletes the legacy compute. 381's FR-8 deletion list must remove the exception and the port.
- [ ] **Legacy session start skew** (rev-6 fix 6, restated by rev-7 fix 1). An S+1 bar cannot appear
  within `closed_at + 3 h`, so the end guard trips only when no bars were fetched. The real risk is the
  **start**: legacy's `_recent_range(400)` starts at `now − 400 d`, so a later run moves the start
  past the earliest projection row's `first_bar_time`. The user is then `not_comparable{legacy_session}`
  and that session's users do not count. To be observed during the parity window.
- [ ] **Either aspect may fall below 50 compared** with one user (rev-6 fix 7).
  - **Readiness:** when < 50 comparable candidates remain after bucketing.
  - **Opportunity:** legacy's live-only rows are limited to one 20-symbol rotation chunk per compute
    (`opportunity.max_live_only_symbols_per_compute`), so few pairs reach `compared`.
  - Such a session has `counts = false`. To be observed during the parity window and escalated per
    381 § 2.4.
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
- `C-11` (deviation, recorded): `evaluation.legacy_parity_opportunity` reaches the DB through
  `LegacyOpportunityPort`, not `job.db()`. This is a named, read-only exception, enforced by a
  file-keyed lint rule in `tests/test_job_handler_contract.py` (only
  `app/jobs/evaluation_legacy_opportunity.py` may reference the port) and proven write-free by AC-48
  (`real_pg`, byte-identical tables) (§ 5a, D-28, rev-6 fix 3).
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

**381 § 2.1 job (D-28):** replace "the job `evaluation.legacy_parity` (enqueued 07:00 New York the
morning after each closed session)" with:

> two jobs writing `analysis.evaluation_legacy_parity`: `evaluation.legacy_parity_opportunity`, enqueued
> when S's evaluation run is `closed_at` (window `closed_at + 3 h`), and `evaluation.legacy_parity_readiness`,
> enqueued 07:00–13:00 New York the next morning.

**381 § 2.3 (D-28 as amended by D-29; supersedes D-16/D-25/D-26; D-22(a)):** replace the whole bucket
list, denominator and add-up with:

> The legacy side is computed in-process at evaluation close (within `closed_at + 3 h`):
> `_compute_opportunities(user, meta, observe_only=True)` for each snapshotted user. It writes
> nothing, and it returns `(rows, Observation)`, where `Observation` holds the compute's own signal
> symbols, held, bindings, capped live attribution, pool and chunk. The cursor is discarded. The
> projection side is `projection_opportunities(user, S)`.
>
> **Per user:** `not_snapshotted`; `compute_failed` (a timeout, an error, or a degraded signals or
> bindings drain); or `legacy_session`, when legacy's `session_end_seconds` ≠ S's bar time (including
> `0`), or legacy's window start `now − 400 d` is later than the earliest `first_bar_time` of the
> user's S-evaluated projection rows. Each is outside the ratio.
>
> **Rows classify in this order:**
> 1. `unattributed`;
> 2. zeroed markers/sentinels (a projection row on such a key is `paired_with_marker`);
> 3. `not_comparable{rotation_carried}` (a returned row with a stored `computed_at`);
> 4. `not_comparable{definition}`;
> 5. drift from `Observation` vs the snapshot: `not_comparable{held_changed}`,
>    `legacy_only{signal_snapshot_diff | binding_changed | strategy_after_run}` and
>    `projection_only{held_changed | binding_changed}`;
> 6. `not_comparable{projection_unevaluated | fallback}`;
> 7. `compared` (with `changed{action}` inside it);
> 8. `changed{binding_not_live}`;
> 9. `legacy_only{binding_unevaluable | membership}`;
> 10. `projection_only{blend_unverified | held_changed | binding_changed | uncapped_live |
>     rotation_not_due | signal_snapshot_diff | fallback | other}`, in that precedence.
>
> **Denominator** = `compared + not_comparable{projection_unevaluated} + not_comparable{fallback} +
> legacy_only{membership}`. Every drift reason and `rotation_carried` is outside the ratio but listed
> in the report (D-29). Each side's rows must add up to its bucket column. An **unexplained mismatch**
> is any `compared` pair whose compared fields differ.

**381 § 4.2, rule 7 (third-pass fix 3):** append:

> Each row's readiness and conviction come from `exit_readiness` when the snapshot marks the symbol
> held, else from `entry_readiness` (legacy `servicer.py:6231-6232`). Muted ∧ ¬held rows are 0/0. A
> held ∧ denied row keeps its exit trace.
