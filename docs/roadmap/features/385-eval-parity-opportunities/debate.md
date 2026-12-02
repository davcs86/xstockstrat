# Debate Register: eval-parity-opportunities

**State**: in-debate (at the approval gate; first independent adversary pass applied, rev 3)
**Mode**: full
**Rounds run**: 2 (+ user-ruling fold 2026-12-02)
**Method note**: the pipeline fork ran the proposer and adversary passes inline (a fork cannot spawn
subagents; P-02 mediation therefore ran in one context). The parent session runs an independent
`design-adversary` pass before approval.

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-01 | /sdd-design (fork) | 9 | 3 | 0 | 11 | 0 | yes |
| 2 | 2026-12-01 | /sdd-design (fork) | 6 | 2 | 7 | 2 | 0 | yes |
| gate | 2026-12-02 | user rulings via coordinator | 6 | 0 | 6 | 0 | 0 | yes |
| adv-1 | 2026-12-02 | independent design-adversary + user rulings via coordinator | 4 | 0 | 11 | 11 | 1 (REOPEN D-16 discriminator, user-accepted) | yes |

## Settled Decisions

| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | **One analysis migration `034`** (re-derived at `/sdd-spec`), in four parts: (a) `data_stage_signals` and `data_stage_bindings` exactly as 381 § 2.1; (b) `data_stage_users.signals_truncated boolean NOT NULL DEFAULT false`; (c) `evaluation_legacy_parity(session_date date, aspect text CHECK (aspect IN ('readiness','opportunity')), counts boolean NOT NULL, report jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY (session_date, aspect))`; (d) a down that reverses all of it. | 381 § 2.1; `migrations/033…up.sql:47-48` (369's one-report table) | settled |
| D-2 | 1 | **Folding drains** in `app/engine/universe_reads.py`, alongside the untouched set drains (live-loop parity), in two parts. (a) `drain_signal_snapshot(ingest, meta, scope, *, timeout) -> (dict[symbol, Best], truncated)`. `Best` folds `(conviction, direction, headline)` with an initial best of −1.0 and a strict `>`, matching the legacy fold at `servicer.py:5828, 6004`. `fundsignal` is a separate `bool_or` over every active signal. A page cap returns `(partial, True)`; an RPC error raises `UniverseReadError` carrying the partial fold. (b) `drain_watchlist_bindings(portfolio, meta, *, timeout) -> (symbols, bindings)`, built in one normalized pass, so bindings ⊆ symbols. | `universe_reads.py:27-79`; 381 § 2.1 | settled |
| D-3 | 1 | **Per-attempt rule (D-24).** On any attempt, a page cap soft-truncates. On early attempts an RPC error raises a retryable error. On the last attempt an RPC error soft-truncates: the partial fold is kept, `snapshotted = true`, `signals_truncated = true`. `held` and `watchlist` failures are unchanged. | `data_stage.py:130-145, 154-192` | settled |
| D-4 | 1 | **Kept system set**: `system_complete` is set when the system drain returns, in full or truncated. On a budget timeout, the set is kept and the row is `snapshotted` if complete. Only an unfinished drain is marked `budget` with `system = set()`. | `data_stage.py:184-191`; 381 § 2.1 | settled |
| D-5 | 1 | **Write order (N3)**: write the universe chunks, then `data_stage_signals`, then `data_stage_bindings`. Each is a block-chunked delete-then-insert, and all come before the `data_stage_users` insert, which stays the commit point. `marked` stays `EXISTS(data_stage_users)`. Both tables join `_SESSION_TABLES`. | `data_stage.py:78, 217-224, 271-303` | settled |
| D-6 | 1 | **The builder is a pure-DB module**, `app/engine/projection_opportunities.py`. Its entry point is `projection_opportunities(conn, user_id, session, *, blend_id, fundsignal_slug) -> list[ProjectionRow]`. It takes an asyncpg connection, so a job's `job.db()` and 381's servicer pool both call it. It implements 381 § 4.2 rules 1–7, the read session (D-31) and the fallback predicate verbatim. It makes no RPC calls, writes nothing and is not wired to an RPC. | 381 § 4.2; ANALYSIS-14 | settled |
| D-7 | 1 | **Legacy parity job** `evaluation.legacy_parity` (`app/jobs/evaluation_legacy_parity.py`) reuses 369's parity-handler shape: insert-once rows, `PARITY_BUDGET_S` self-stop with `truncated`, capped detail lines and `record_evaluation_parity` with new aspects. It is enqueued by `EvaluationEnsure` once `now ≥ 07:00 America/New_York` on the calendar day after S and S's evaluation run is `done`, using `aux_job`/`aux_run_id`, idempotently. | `evaluation_ensure.py:119, 232-234`; `evaluation.py:179` | settled |
| D-8 | 1 | **Legacy readiness inputs** come through a narrow `LegacyReadinessPort`, built in `app/main.py` from the servicer and passed into `build_registry(…, legacy_readiness=…)`. It wraps `_fetch_bars_paged`, `_load_benchmark_bars_windowed`, `_formula_fundamentals`, `_load_fundamentals`, `_load_fundamentals_snapshot` and `_sector_definition`, all of which are RPC-only (no `_db_pool`/repo access). This keeps the handler contract that `job.db()` is the only DB access. | `servicer.py:1531, 1900, 1964, 2014, 2058, 4215-4230`; `app/jobs/__init__.py:18-57` | settled |
| D-9 | 1 | **`Opportunity.session_date = 26`** is a `string` `YYYY-MM-DD` (additive). The builder populates it per row. No RPC serves it in 385. | `common.proto:177` | settled (confirmed by D-20) |
| D-10 | 2 | **Readiness bars**: `range_msg = [day_end(S) − 400 d, day_end(S)]` (369's window). The port's `fetch_bars` reads that range. If its last bar differs from `analysis.symbol_bar` for (symbol, S) beyond `PRICE_REL_TOL`, or its last bar is not S's, the pair is `not_comparable{finality}`. | `evaluation_inputs.py:19, 104-123`; `data_stage.py` `PRICE_REL_TOL` | superseded by D-24 |
| D-11 | 2 | **Legacy opportunity rows** are read raw from `analysis.opportunities` and `analysis.opportunity_compute_state` in one `job.db()` read per user. They are never read through `ListOpportunities` (`fails.md:4114`). | `migrations/011, 023` | settled |
| D-12 | 2 | **Report row**: one `jsonb` per (S, aspect). It carries denominators, the bucket counts, mismatch details (capped), per-strategy and per-leaf-`fn` compared counts, `truncated`, and `counts = (sums add up ∧ ¬truncated ∧ gate thresholds met)`. | 381 § 2.4 | settled |
| D-13 | 2 | **Observability**: `analysis.data_stage.signal_snapshot{outcome = ok|truncated|failed}`, `record_evaluation_parity(aspect ∈ {legacy_readiness, legacy_opportunity}, result)` and `analysis.opportunity.blend_unverified`, none with identifier labels. INFO `evaluation legacy parity report`; WARN `evaluation legacy parity mismatch` and `evaluation legacy parity buckets do not add up`. | `telemetry.py:690, 752` | settled |
| D-14 | 2 | **Kill switches reuse existing keys (no new config key)**: the snapshot runs under `pipeline.data_stage_enabled`; the parity job and its enqueue run under `pipeline.evaluation_enabled` (369 precedent, `evaluation_parity.py:252+`). | 369 design | settled (user-confirmed, D-19) |
| D-15 | 2 | **On a tie between the user's best and the system best, the user row wins** (affects direction and thesis only). | recon R-5 | settled |
| D-16 | gate | **USER RULING** "not_comparable{stale}, in ratio (Recommended)": a new bucket `not_comparable{stale}` — legacy `computed_at` < S's `data_stage_runs.done_at` — **stays in the 0.8 denominator** like `fallback`; the add-up rule gains it; precedence `not_snapshotted → healed → window → stale → fallback`. **Amends 381 § 2.3** (binding input, 381 D-19); exact text in design.md Appendix, to be mirrored onto 381's branch | recon R-2; `migrations/011`, `032…up.sql:4-9` | settled (discriminator superseded by D-25; bucket and in-ratio placement stand) |
| D-17 | gate | **USER RULING** "Round-robin to 100 (Recommended)": stratified round-robin across (strategy, leaf `fn`) strata in `sha256(session\|user\|strategy\|symbol)` order until 100 pairs or exhaustion; deterministic; recorded as **the reading of 381 § 2.2** | recon R-4 | settled |
| D-18 | gate | **USER RULING** "Sign as listed (Recommended)" — C-16 sign-offs for `services/xstockstrat-analysis/acceptance/symbol-data-stage.feature`, signed 2026-12-02: `:37` `@AC-3` PRESERVE; `:325` `@AC-44` PRESERVE; EXTEND with 385 AC-3/AC-4 (signal truncation); `:304` `@AC-41` PRESERVE; `:439` `@AC-62` EXTEND with 385 AC-10/AC-11. 381 § 2.1's CHANGE labels are corrected to PRESERVE + EXTEND (labels only; behaviour unchanged) | recon Existing Business Rules | settled |
| D-19 | gate | **USER RULING** "Reuse existing (Recommended)": snapshot under `pipeline.data_stage_enabled`, parity job under `pipeline.evaluation_enabled`; no new key (confirms D-14, R-5) | 369 precedent | settled |
| D-20 | gate | **USER RULING** "string YYYY-MM-DD (Recommended)": `string session_date = 26` (confirms D-9) | `common.proto:177` | settled |
| D-21 | gate | **USER RULING** "counts flag + documented SQL (Recommended)": per-row `counts` flag + a documented streak query in `services/xstockstrat-analysis/docs/evaluation.md`; deploy-hold start/end recorded in 381's `context.md` (confirms D-12, R-4) | 381 § 2.4 | settled |
| D-22 | adv-1 | **USER RULING** "Projection bucket + 0/0 muted (Recommended)": (a) a projection-side bucket `paired_with_marker`, for projection rows whose legacy key is a marker or zeroed sentinel, joins the projection add-up; (b) the builder emits 0/0 readiness for muted ∧ ¬held (rule 3 PRESERVE); 381 § 4.2 rule 3 amended (design Appendix rev 3) | `servicer.py:5758, 6021-6026, 6334-6338, 6361`; `evaluation_strategy.py:241-243, 273-278` | settled |
| D-23 | adv-1 | **USER RULING** "Blend-specific coverage (Recommended)": for the blend, `covered = live_enabled ∧ blend_enabled ∧ ¬denied ∧ (system row fundsignal ∨ fail-open trigger)`, replacing `live_coverage` for the blend; the builder takes `blend_enabled` (`engine.fundamentals_blend_enabled`); 381 § 4.2 rule 1 amended | `evaluation_parity.py:130-131`; `servicer.py:5771-5799, 5774` | settled |
| D-24 | adv-1 | **USER RULING** "Stored-only + redraw on failure (Recommended)": legacy readiness reads bars `stored_only`, splicing in S's stored `symbol_bar` row; no fresh fetch, no vendor call, no warm-marking. Each port loader has its own `asyncio.timeout`; the port records loader failures; a pair with any failure is redrawn from its stratum (next in hash order), counted and logged, deterministically per host data. A late run after finality buckets an `adjusted` finality row as `not_comparable{finality}`. Supersedes D-10; 381 § 2.2 amended | `evaluation_inputs.py:92-101`; `servicer.py:1493-1510, 2085-2087`; `data_stage_ensure.py:34` | settled |
| D-25 | adv-1 | **USER RULING** "Per-user stale + carried bucket (Recommended)" — REOPEN of D-16's discriminator, user-accepted: a user is stale when `opportunity_compute_state.computed_at` < S's `data_stage_runs.closed_at`; a separate `not_comparable{carried}` bucket (in ratio) for `row.computed_at < compute_state.computed_at`. Denominator pinned: `compared + not_comparable{stale, fallback, carried} + legacy_only{membership}`; `healed`, `window`, `not_snapshotted`, `unattributed`, `binding_not_live` outside. 381 § 2.3 amended | `opportunities.py:97-98`; `servicer.py:5915-5935, 7287-7290` | settled |

## Rejected Alternatives (locked)

| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Extend `drain_signals` / `drain_watchlist` to return the folds | The live loop uses the set API until 381 (`live_loop.py:46-47, 690`); changing a shared drain risks live-loop parity (`fails.md:1540-1548`) | locked |
| R-2 | 1 | Have the comparator call `ListOpportunities` / `EvaluateReadiness` over gRPC | RPC output is normalized and filtered (actions, conviction floor), not the stored form (`fails.md:4114`); it also runs interactive semaphores | locked |
| R-3 | 1 | Give the parity job the whole `AnalysisServicer` | It widens the handler surface and the servicer owns `_db_pool`, which breaks the `job.db()`-only contract (`tests/test_job_handler_contract.py`) | locked |
| R-4 | 2 | Compute the 10-session gate streak inside the job | The gate spans sessions, hosts and deploy-hold resets recorded in `context.md` (381 § 2.4); a per-session `counts` flag plus a documented SQL query is smaller (C-18) and auditable | locked (user-confirmed, D-21) |
| R-5 | 2 | Seed a dedicated `analysis.pipeline.legacy_parity_enabled` key | It duplicates `evaluation_enabled` for a job that ends with 381; a new key costs a seed migration and a C-05 contract for a temporary job | locked (user-confirmed, D-19) |

## Objections

| ID | Round | Objection | Rule | Status |
|---|---|---|---|---|
| O-1 | 1 | Legacy `analysis.opportunities` keeps current state only. A user whose last full legacy compute predates S's close (failed 00:00 UTC refresh, or `refresh_hour_utc` set after 07:00 NY) carries S−1 state into the S comparison, and 381 § 2.3 has no bucket for it | C-01, P-03 | closed by D-16 (user ruling; 381 § 2.3 amendment) |
| O-2 | 1 | 381 § 2.2's "take the first per stratum" yields one pair per stratum, not ~100. With one user, the ≥ 50 compared floor may be unreachable | C-11 | closed by D-17 (user ruling; reading of 381 § 2.2) |
| O-3 | 1 | 381 § 2.1 calls D-24 a "CHANGE of `@AC-3`" and "`@AC-44` CHANGE for a page cap". Both promoted scenarios test watchlist reads, which D-24 leaves unchanged, so the durable-suite effect is EXTEND | C-16 | closed by D-18 (user sign-off 2026-12-02) |
| O-4 | 1 | The handler contract (`job.db()` only DB access) must hold for the readiness port | C-08 | closed by D-8 (loaders verified RPC-only) |
| O-5 | 1 | A truncated user is now `snapshotted = true`, so 369 evaluates that user's partial universe where before it skipped the user. Every reader of `snapshotted` must be listed | `fails.md:1540-1548` | closed: readers are the evaluation shard SQL and the 369 parity `in_snapshot`; both gain coverage, none loses (D-3); listed in design § 2 |
| O-6 | 1 | `failed_source` values `signals` and `system_signals` are no longer written; the CHECK enum keeps them for old rows | C-07 | closed: the enum is kept; nothing writes them; noted in design |
| O-7 | 1 | The parity job can run long (≤ ~100 bars fetches plus pages) | `fails.md:4271-4273` | closed by D-12/D-7: bounds stated as invariants (`PARITY_BUDGET_S` self-stop, sample cap, page size), not a closed-form sum |
| O-8 | 1 | The builder must not leak an in-flight S+1 row during the evening run | 381 § 4.2 | closed by D-6 (`bar_date <= S` bound kept verbatim) |
| O-9 | 1 | `session_date` type: string vs `google.type.Date` | C-04 | closed by D-20 |
| O-10 | 1 | Where the 10-session window is counted | C-18 | closed by D-21 |
| O-11 | 1 | Kill switch: reuse or a new key | C-05 | closed by D-19 |
| O-12 | 2 | `fundsignal_slug` comes from config (`fundsignal_source_slug(cfg)`, `app/engine/fundsignal_loop.py:44-46`); the universe handler gets no `cfg` today (`app/jobs/__init__.py:24-28`), and a slug change mid-window changes membership | C-05 | closed: `build_registry` passes `cfg` to `make_universe_handler`; the slug is read once per universe job; a config change already restarts the window (381 § 2.4) |
| O-13 | 2 | The 07:00 NY enqueue needs a DST-correct timezone | C-01 | closed: computed in SQL with `AT TIME ZONE 'America/New_York'`, as 369 parity does (`evaluation_parity.py:48`) |
| O-14 | adv-1 | Enqueue: the session drops out of `_WINDOW_SQL` once closed with 369 parity written; no upper bound; first deploy would backfill 7 days (`evaluation_ensure.py:38-50, 339-350`) | C-11 | closed (fix 7): "legacy row missing" clause; window (S+1) 07:00–13:00 NY (k = 6 h); WARN outside window; no backfill; "not written" WARN |
| O-15 | adv-1 | Builder must be called `conn=conn` keyword-only (`tests/test_job_handler_contract.py:98-110`) | contract test | closed (fix 8) |
| O-16 | adv-1 | Signature carries an unused `fundsignal_slug` and an unexplained `now`; lacks `retention_days`, `blend_enabled` | C-18 | closed (fix 9): `projection_opportunities(user_id, session, *, conn, blend_id, blend_enabled, retention_days)` |
| O-17 | adv-1 | `_fetch_bars_paged`'s `GetBars` has no timeout (`servicer.py:1554-1563`); evaluator semaphore unnamed; one budget lets readiness truncate opportunities | `fails.md:4271-4273` | closed (fix 10): per-loader timeouts; evaluator `component_sem=None` (serial, like `servicer.py:2194, 4800`); per-aspect budgets |
| O-18 | adv-1 | Sample: stratum lacks `user_id`; multi-fn pairs double-taken; which readiness rule; canonical row vs current definition | C-11 | closed (fix 11): stratum `(user, strategy, fn)`; take once; exit if `in_position` else entry; current fingerprint only; changed definition → `not_comparable{definition}` outside counts |
| O-19 | adv-1 | `_action_for` returns `None` for sell ∧ ¬held and hold (`servicer.py:7049-7062`) | C-15 | closed (fix 12): falls through to ADD/ENTER; AC-28 |
| O-20 | adv-1 | Legacy muted mapping and fundsignal source wording | C-01 | closed (fix 13): legacy muted = `provenance ? 'denied'` (`opportunities.py:298`); fundsignal from the system row only |
| O-21 | adv-1 | `scripts/migration-rerun.py:1114` hard-codes `("analysis", 33)` | `fails.md:4102, 4067` | closed (fix 14): bumped with the migration |
| O-22 | adv-1 | Port calls need owner metadata; `owner_metadata(SYSTEM_IDENTITY)` raises | C-03 | closed (fix 15): `owner_metadata(user)` + trace id; `SYSTEM_IDENTITY` skipped |
| O-23 | adv-1 | `signal_snapshot{failed}` undefined; C-08 mis-cited for bounds; builder name inconsistent across ACs | C-01 | closed (fix 16): once per final outcome per source; citation is `fails.md:4271-4273`; one name `projection_opportunities` |
| O-24 | adv-1 | `signals_truncated` users' partial folds drop pairs from both aspects and 369's transition parity | `fails.md:1540-1548` | closed (fix 17): the report records them |

## Reopen Petitions

None.
