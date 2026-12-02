# Context: symbol-data-stage  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (2), fails.md (2) — see the 2026-12-02 entries keyed `symbol-data-stage`.
**Scenario promotion (C-16)**: 67 real scenarios are all DUP in the analysis, marketdata and config suites (`@AC-49` is not a scenario). No writes.
**Pruned artifacts**: product-spec.md, recon.md, debate.md, design.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/368-symbol-data-stage/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: none.
**Open threads**: Six launch items are unrecorded: the production snapshot_source flip to edgar, the 3-session staging finality check and BackfillFundamentals duration measurement, the Grafana drift rule, the marketdata → config 062 → analysis deploy order, config 062's live application in prod, and the first-week EDGAR load. Ledger entries insights.md:4894/4899 and fails.md:4282 cite bare doomed paths (append-only; resolve via `@a47de0e9`), and several MARKETDATA/ANALYSIS/PLAT candidates are routed to /context-constitution.

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

Source note: I have no Bash, so I read the working-tree copies of the doomed files and assumed they match `a47de0e9`. Line numbers below are from the working tree. The retained runbook is `services/xstockstrat-analysis/docs/data-stage.md` (called data-stage.md below). It already holds the run/pass/kind model, verdict table, fundamentals schedule, finality classifier, drift procedure, retention, telemetry, the 369 seam, rollout and accepted risks. I excluded all of that.

**What (in hindsight)**: The analysis job graph (367) got its first real daily workload. After each NYSE close, a run row per session drives up to 4 retry passes: universe job → shards of 500 → one data job per symbol, plus a sampled finality re-fetch the next morning. This feeds 369 a durable per-symbol coverage verdict and bar record. Marketdata gained three additive surfaces as side-effects of the debate: `GetLastClosedSession`, `BackfillBars.return_bars`, and the `ledger_quiet` grant. The EDGAR default flip (FR-7) rode along. The design took 5 full rounds plus 1 operator amendment: 68 decisions, 29 locked rejections, 42 objections (feature.md:32). Execution ran all 40 steps in one session with only spec-slip deviations.

**Why (irrecoverable rationale, incl. operator rulings)**:
- **EDGAR primary is a default-only change; the operator flips production by hand.** The review found both staging deployments already stored `edgar` while production stored `vendor`. The operator chose not to migrate `value_data` (context.md 2026-11-28T04:50Z, :50-55). On 2026-11-29 the operator also ruled to rewrite the stored key description in config `062`, guarded on the exact old text (context.md :422-425).
- **Strategy owners only (D-13).** No cross-user owner read exists. Snapshotting every user would need a new service, proto and grant change for users with nothing to evaluate (debate.md@a47de0e9:35,106).
- **System-scope signals included (D-14).** Excluding them would diverge from the live loop, which 369 compares against (debate.md@a47de0e9:107).
- **Benchmarks go under a reserved list name `benchmark` (D-68), from 369's design gate.** The operator's own check: a user who adds SPY to a watchlist still sees it, because their own snapshot row makes 369 evaluate it for that user only (context.md :407-411).
- **Ingest is out of the bar path; marketdata is called directly (D-9 → D-30).** Self-serving under an owner's identity would attribute ledger events to a user who asked for nothing. A system grant on ingest would change 343 `@AC-15` and need polling (debate.md@a47de0e9:102-103).
- **Stage backfills are ledger-quiet (D-43/D-48).** Otherwise the append-only ledger takes about 2,200–22,000 rows a day (debate.md@a47de0e9:116).
- **The stage never reads bars or quotes; the session bar comes from the write RPC's response (D-23, D-59, R-25).** Every `GetBars`/`BatchGetBars`/`BatchGetLatestPrice` call marks a symbol warm. Using them would warm the whole universe and spend vendor quota (debate.md@a47de0e9:45,81,121).
- **Fundamentals state describes stored filings, not the served snapshot (D-31, R-16).** Reading the snapshot spends vendor quota while production is on `vendor`, and warms everything (debate.md@a47de0e9:112).
- **Constants are fixed invariants, not config keys.** The 730-day window (D-32): raising `backtest.max_range_days` must not silently enlarge every daily fetch. Filings cadence 190/105/7/28 (D-44), finality constants (D-64) and the § 12 constants (D-66) were all operator-signed as invariants (debate.md@a47de0e9:54,66,86,88).
- **Drift is reported by a metric plus a hand-made Grafana rule, never notify (D-63).** An untargeted notify alert shows in every user's alert list, which would make the feature user-visible. A per-admin alert adds an analysis→identity edge (debate.md@a47de0e9:122-123). The operator's D-58 words were only "Require an automated check"; the audience was decided at D-63. The round-5 proposal's "admins only" was a misattribution, corrected on record (context.md :208-210).
- **A missed session gets no catch-up run (D-22/D-67, R-28).** 369 would evaluate days-old bars late, and the next run's history fetch fills the bars anyway (debate.md@a47de0e9:124).
- **A failing symbol gets `fetch_failed` and the job succeeds, instead of dead-lettering (D-42, R-19).** A daily-failing symbol would otherwise block the run every day and hide real outages (debate.md@a47de0e9:115).
- **Slow outages are bounded by a per-pass time budget, not an in-memory breaker (D-55, R-22).** The breaker watched the wrong signal, reset on restart and could misfire under load (debate.md@a47de0e9:118).

**Rejected alternatives & why** (only those not already explained in data-stage.md):
- Python port of the trading calendar (R-1): a second hand-maintained holiday table (debate.md@a47de0e9:97).
- Last closed session from `GetDataCoverage` on a sentinel symbol (R-2): it answers about a symbol, not the calendar, and treats the session as closed from 16:00 (:98).
- One batched multi-symbol admin backfill per session (R-3): loses per-symbol dedup, and one `FAILED` hits many symbols (:99).
- A `run_id` telemetry label (R-4): identifier label, breaks platform 294 `@AC-41` (:100).
- A backfill child returning `Verdict("no_vendor_data")` (R-5): blocks the parent forever (367 `@AC-9`), so nobody can write the coverage record (:101).
- Start after New York midnight (R-8): results and alerts would land overnight (:104).
- Strict "any interior hole blocks coverage" (R-9): excludes illiquid and halted symbols for about 2 years on the IEX feed (:105).
- Universe job enqueuing data jobs directly (R-13): handlers cannot enqueue; run id and lane are inherited only through a park (:109).
- A fetch child under every data job (R-14): doubles job rows for no isolation gain (:110).
- One universe job parking directly on every data job (R-15): fails the whole session above 10,000 symbols (:111).
- Manual-requeue-only outage recovery (R-18): needs an operator before 369 can evaluate (:114).
- No slow-outage bound (R-23): passes and the done signal slip to the next morning (:119).
- Manual staging finality comparison only (R-24): the operator required an automated check (:120).
- Benchmarks under `system` or behind a boolean column (R-29): 369 would evaluate every owner's strategies on each benchmark; a column changes 369's queries for the same behaviour (:125).

**Scars & gotchas (build-time)**:
- **The EDGAR default flip and its test pins must land together.** Flipping `snapshotSource()`'s default alone panics the whole `internal/service` test package. The pins were found only by running each test in isolation (context.md :285-288, :527). Flipping only the stored `default_value` keeps `check-config-wiring --final` green, so the guard does not catch a code-default vs seeded-default split (context.md :289-291).
- **A durable scenario depended on the old default without naming the key.** `fix-config-keys-drift.feature` `@AC-7 @feature-295` was missed by the C-16 sweep that found the twelve scenarios. It surfaced only because its test needed a pin. Resolved by an operator-signed CHANGE, OI-1 (context.md :541, :735, :747).
- **`BackfillBars` handler errors.** The handler wraps every service error as `Internal`, so the `return_bars` 7-day cap had to be checked in the handler to return `InvalidArgument` (context.md :282-284). This is already MARKETDATA-N2.
- **Stored-set generator lost an apostrophe.** A description with an apostrophe came out as "sessions run". The text was reworded to avoid apostrophes (context.md :550).
- **`migrate` ignores a socket `host=` parameter.** The throwaway PG16 used to regenerate the stored set had to listen on TCP 127.0.0.1:55432 (implementation-spec.md@a47de0e9:3027). Config `062` up/down was verified offline only, never by a live apply (:3028).
- **Header guard allows only one internal caller.** `_assert_owner_headers` allows a `system` call exactly one `x-internal-caller`. Stage `BackfillBars` carries two by design, so a local `_assert_stage_marketdata_headers` was added (context.md :377-379, :712).
- **`RecordingStub` does not record `timeout=`.** Tests read it from `AsyncMock.await_args_list` (context.md :382-383).
- **Existing analysis harness doubles cannot run the stage.** They are MagicMock/SimpleNamespace and do not answer stage RPCs with protobuf messages. `@AC-19` therefore runs the stage on separate doubles against the same DB, plus a SQL-literal scan (implementation-spec.md@a47de0e9:3040-3043). The readiness enum has no `READY`; the state is `READINESS_STATE_RESOLVED`.
- **Fundamentals pages come back oldest-first.** Marketdata pages `GetHistoricalFundamentals` ascending by `period_end`, so an unranged `page_size=1` read returns the oldest period (context.md :655, :742).
- **Hard-coded lists need a bump with every new key or migration.** `scripts/migration-rerun.py` hard-codes the analysis migration tip. `FR3_KEYS` / `AC6_ROWS` must gain every new analysis config key (context.md :278-281).
- **Tooling limits.** `buf breaking --against "../../.git#…"` needs a normal checkout, not a linked worktree. CI does not run Go tests in `packages/proto` (context.md :443, :468).
- **Handler-contract rule.** Write helpers must take `conn=` as a keyword (context.md :669).

**Permanent deviations (shipped contradicts design)**:
- Design § 8 says the fallback read gives P as "the newest `period_end`". The shipped unranged fallback returns the oldest. Kept because it runs only when the S − 190 d page is empty, so the state, `first_check_on` and next check come out the same either way. Recorded as a wording gap (context.md :742).
- Design § 6 supersedes only on `pass ≠ p` or `done_at`. The shipped code also treats a run row missing at the locked re-read as superseded. Reason: only retention can delete it (context.md :668).
- Design § 4 is silent on this case; shipped: when the read budget expires on the last attempt before the system-scope read finishes, the `system` row gets `failed_source='budget'` (context.md :591).
- Design § 8 is silent on this case; shipped: when the 160 s bound or an unexpected exception cuts the fundamentals step, no filings row is stored and the next session decides again (spec decision S-14; context.md :391-392).
- Design § 2 order kept, with a side effect: the step-2 local prefilter uses the current `data_stage_delay_minutes`. After a restart with a raised delay, an existing run row is not read until the raised prefilter passes; the run itself is unaffected (context.md :706).
- `next_check_after_call` ignores the outcome argument; `error`/`disabled` reach S + 7 through "otherwise" (context.md :628). The outcome mapping covers only EMPTY/SKIPPED/FAILED, because marketdata never emits `INCOMPLETE` (only ingest does). This closes the recon gap "INCOMPLETE/FAILED/CANCELED unmapped" (context.md :86, :628).
- The config-governance bullet "fail-safe to `vendor`" was corrected to `edgar` beyond the step's scope (implementation-spec.md@a47de0e9:3020-3023).
- Spec count slips, design followed: three indexes, not four; four shards, not five (implementation-spec.md@a47de0e9:3030-3038).

**Cross-feature signal (visible only post-launch)**:
- 368 was designed against a seam that 369 then amended in place (D-68), with no adversary round and no impl-spec review on the amended steps (context.md :417-418). Execution found no defect, but it is the pattern behind the existing insights.md:4897-4900 entry.
- The 367 "park-only, handlers cannot enqueue" contract and the 367 lock/snapshot fail (fails.md:4270) shaped D-52/D-62 directly. 368 is the first consumer to show that the 367 primitives need run-row plus compare-and-set orchestration outside the graph for multi-pass work. 369 copied that shape (`evaluation_ensure.py`, three passes).

**Deferred follow-ons**:
- `pipeline-cutover`: the user-facing view (Consumer Surface "None") (context.md :20-21).
- Program feature 6: deeper fundamentals work. 368 took only the new-filings fetch (D-12).
- A per-run `BackfillFundamentals` call cap if the measured duration is slow (D-54).
- Early closes and post-2025-01-09 closures are not modelled in `marketsession` (context.md :91).

#### Unresolved operational follow-ups

Substantive (operator action or unverified live behaviour):
1. **Production `marketdata.fundamentals.snapshot_source` is still `vendor`.** The operator said "Default only, I flip production" (context.md :53). No record of the flip.
2. **The 3-session staging finality verification and the `BackfillFundamentals` duration measurement were pre-launch gates.** context.md shows `code-completed` and `launched` on the same day (2026-11-30) with no record either ran (context.md :255, :258, :307-308; data-stage.md:234-237).
3. **The Grafana drift rule** (`increase(analysis.data_stage.finality{result="drift"}) > 0`) is a hand-made launch item. No record it was created (context.md :256; data-stage.md:145-150).
4. **Deploy order.** It must be marketdata → config `062` → analysis, or captured bars are NULL, and the stage is on by default. No record the promotion respected it (context.md :259).
5. **Config `062` was never applied live before merge.** It was verified offline only; confirm it applied cleanly in prod (implementation-spec.md@a47de0e9:3028).
6. **First-week EDGAR load.** The first week downloads company facts for the whole universe; watch it (data-stage.md:248-249).

Low-weight (dangling pointers into doomed files):
- These ledger entries point at the bare doomed paths; repoint them to `@a47de0e9`:
  - `docs/roadmap/ledger/insights.md:4894` → 368 `recon.md` § Risks and `debate.md`
  - `docs/roadmap/ledger/insights.md:4899` → 368 `debate.md` D-68
  - `docs/roadmap/ledger/fails.md:4282` → 368 `debate.md` O-31, O-39, D-62
- `docs/roadmap/features/369-strategy-eval-projection/design.md:15` and `recon.md:11` cite 368 `design.md` § n. 369 is launched, so these die with 369's own archival; if 369 is kept, repoint them to `@a47de0e9` or to data-stage.md § Seam.
- The three promoted `acceptance/symbol-data-stage.feature` headers cite the source `acceptance.feature`, which is retained. OK.

#### Ledger candidates
### insights.md
- [DUP:insights.md:4892] design — recon reads the callee's code and puts the mismatches to the operator as forks before round 2.
- [DUP:insights.md:4897] design — audit the downstream store before a gate decision widens it (D-68).
- [NEW] reuse
  - Pattern: Before a spec fixes atomic-unit boundaries, probe-and-revert the risky change. Here, flipping a default alone showed it panics the test package, so code and pins must be one unit. Flipping only the seeded value showed the guard stays green, so the two may land apart. The probe gave the unit boundaries and a guard gap in minutes.
  - Evidence: `context.md` 2026-11-28T09:30Z sdd-spec (:285-291).
  - Rule it implies: When a spec changes a default or other shared value, run a reverted probe of each half alone and record which guards notice; cut atomic units from the result, not from intuition.
- [NEW] design
  - Pattern: When every read RPC has a side effect (marketdata reads mark a symbol warm), a background job captures what it needs from an additive response field on the write it already makes (`BackfillBars.return_bars`, capped at 7 days). This beat a new read RPC or a "no-warm" flag on `GetBars`. Likewise, suppressing a system caller's ledger noise used the existing SAN-bound `internalCallerAllowlist` grant instead of a new RPC.
  - Evidence: `debate.md@a47de0e9:81,121` (D-59, R-25); `:70` (D-48); `services/xstockstrat-marketdata/CLAUDE.md` § Data-stage calls.
  - Rule it implies: Before adding a read path for a background consumer, list the side effects of every existing read; prefer an additive field on the call already being made, and reuse the SAN-bound internal-caller grant for per-caller behaviour switches.
### fails.md
- [DUP:fails.md:4280] assumption — happy-path mechanisms broken by the operator's own remedies; the "operator on a bad day" walk.
- [NEW] assumption
  - Mistake: The C-16 sweep for scenarios that depended on the `vendor` default grepped for scenarios naming the key and found twelve. It missed `fix-config-keys-drift.feature` `@AC-7 @feature-295`, whose outcome relied on the default without mentioning it. It surfaced only at execute, because its realizing test needed a pin, and needed a second operator-signed C-16 CHANGE at integration.
  - Evidence: `context.md` Step 9 (:541), OI-1 (:735), integration prep (:747); `services/xstockstrat-marketdata/acceptance/fix-config-keys-drift.feature` `@AC-7`.
  - Rule it implies: When a design changes a default, find the dependent durable scenarios by flipping the default and running the suite, mapping each failing test to its `@AC`. A grep for the key name only finds scenarios that already pin it.
- [NEW] assumption (low weight)
  - Mistake: The spec text restated counts derivable from design invariants ("four indexes", "5 shards" for 2,000 symbols at 500 each). Both were wrong and each became an execute-time deviation.
  - Evidence: `implementation-spec.md@a47de0e9:3030-3038`.
  - Rule it implies: In step text, state the source invariant (design § 11 DDL, shard size 500) rather than a derived count; if a count is stated, compute it from the invariant.

#### Runtime-invariant discoveries (route OUT → /context-constitution)
- MARKETDATA candidate: the stage never reads bars or quotes, to avoid warm-marking. It is partly covered by MARKETDATA-8/16; check whether a norm is worth adding.
- MARKETDATA candidate: `GetHistoricalFundamentals` pages ascending by `period_end`, so an unranged `page_size=1` read returns the oldest period, not the newest (context.md :655).
- MARKETDATA: the `BackfillBars` handler wraps errors as `Internal`. Already MARKETDATA-N2; `return_bars` validation in the handler is a new instance (DUP).
- ANALYSIS candidate: `tests/test_owner_header_guard.py` `_assert_owner_headers` allows exactly one `x-internal-caller` for `system`. Calls carrying a SAN-bound grant value use `_assert_stage_marketdata_headers` (context.md :377-379).
- PLAT findings candidate: `check-config-wiring --final` does not compare a reader's code default with the seeded `default_value` (context.md :289-291).
- PLAT findings candidate: the stored-set generator lost an apostrophe from a seeded description (context.md :550). Verify before filing.
- PLAT/tooling candidate: golang-migrate ignores a socket `host=` parameter; use TCP for a throwaway PG (implementation-spec.md@a47de0e9:3027).

#### Scenario promotion plan
- Source: 68 `@AC` tag lines in `acceptance.feature`. Line 6 is `@AC-49`, which is unused and not a scenario, so there are 67 real scenarios.
- Durable lines carrying `@AC-n` with `@feature-368`: analysis 61 (`services/xstockstrat-analysis/acceptance/symbol-data-stage.feature`), marketdata 5 (AC-13, 14, 37, 48, 58), config 1 (AC-21). Total 67 → **DUP: 67, NEW: 0, STALE: 0** (`@AC-49` is not a scenario). This matches the integration record "67 scenarios … 0 duplicates" (context.md :748). I checked counts per file, not each ID one by one.
- The 13 pre-existing marketdata scenarios (the twelve signed in D-15 plus 295 `@AC-7`) were amended in place, not promoted; nothing to do.

#### Excluded
- FR-1…FR-14 and `@AC-1…68` → product-spec / promoted durable suites.
- 40 numbered steps, TDD red/green logs, per-step gate outputs → implementation-spec / git history (PR #1651, f30804db).
- Run/pass/kind model, ensure steps, verdict table, fetch-failure reasons, pass budget, fundamentals schedule, finality classifier and tolerances, drift SQL, hole find/clear SQL, retention table, telemetry and log names, the 369 seam, rollout order, accepted risks → `services/xstockstrat-analysis/docs/data-stage.md`.
- Config keys, bounds and seed migration → `services/xstockstrat-analysis/CLAUDE.md` § Config Keys, `docs/patterns/config-governance.md`.
- `ledger_quiet` grant, `return_bars` cap, `GetLastClosedSession` → `services/xstockstrat-marketdata/CLAUDE.md`, `docs/patterns/inter-service-mtls.md`.
- Proto fields and messages → `packages/proto/marketdata/v1/marketdata.proto`; DDL → analysis migration `032`.
- Most D-n mechanics (D-16…D-62 details) → shipped code and data-stage.md. I kept only the rationale and rejected branches.
- Review-loop bookkeeping (rounds 1–3 of the impl-spec review, renumber tables), tree-freshness deviations, reviewer table, status timeline.

#### Verify round 1 folds
Mechanism reasons that live only in debate.md's O-n/P-n tables (data-stage.md states the mechanisms, not the failures that forced them):
- **Forced post-close fetch of the session bar (D-11, O-1)**: marketdata's ingester writes the *forming* daily bar during the session and coverage only checks that a bar exists for the date, so without a forced post-close fetch a partial bar reads `covered` for good — time of day finalizes nothing, and the in-memory warm set decides whether a later write happens (debate.md@a47de0e9:132; recon.md@a47de0e9:164-166,352-353). This is the premise of the finality design.
- **Fetch bounds are the New York calendar day, not 16:00Z (O-19 → D-16/D-56)**: 16:00Z is before the NY close; if the vendor builds the daily bar from trades up to `end`, every "final" bar would be a midday partial and the history call would overwrite S−1 with one (debate:150; `internal/alpaca/client.go:422-426`).
- **Delay frozen on the run row; data jobs do no clock check (O-31 → D-45)**: the earlier design re-read the delay key per job and raised a transient error while `now < closed_at + delay`; raising the key mid-run, or clock skew above ~90 s, would send every unfinished data job to `dead` within ~90 s (backoff 5/10/20/40 s) (debate:162).
- **Run done = `done_at` on the run row, not an unfinished-job count (P-4 → D-57)**: D-41's retry passes postdate D-38; a job count for one run id cannot see passes not yet started (debate:182).
- **Session-S call before the history call (P-3 → D-56)**: a symbol with nothing to repair then costs one 730-day coverage scan instead of two (OHLCV lock budget); the ranges are disjoint idempotent upserts, so order is safe (debate:181).
- **Rejected: kill switch returning `Verdict("stage_disabled")` (O-11 → D-17)**: leaves blocked rows for 30 days and makes the session unrecoverable after re-enable; creation-gating only was chosen (debate:142).
- **Fundamentals cadence reasons (O-20, O-21, O-34; design.md@a47de0e9:781)**: two thresholds (190/105) because one 120-day freshness test marks up-to-date filers `stale` 1–2 months a year (10-K up to 90 days after year end); no `as_of_date` on the read because `as_of_date=now` hides a filing made today; 28-day recheck for non-filers because marketdata `resolveCIK` has no negative cache (each miss downloads the full ticker file and ends `FAILED`, ~430 downloads/day — MARKETDATA constitution candidate); persistent weekday offset because ~70% calendar-year filers would otherwise bunch to ~5,000 calls and ~20 GB of SEC download on one day (debate:151-152,165).
- **Finality check (design §9)**: sample of 50 catches a systematic defect almost surely; drift on a fraction f is missed with probability (1−f)^50 — 7.7% at 5%, 0.5% at 10% (design:316). Rejected (d) sampling only held symbols (misses watchlist-only symbols, depends on another loop's warm state; design:293). Volume rule (iii) separates `adjusted` from `drift` because a late print or vendor correction changes volume and an adjustment rewrite does not (design:332). Re-fetch errors become `unavailable`, never a retry (avoid a retry storm); the re-fetch moves the adjustment-basis break by one session — unavoidable through `BackfillBars`, neutral (design:342-343). 16 h works because S is still the cached session (16 h < 24 h to the next close) (design:308).
- Hole visibility exists because one vendor `EMPTY` on a new symbol confirms ~500 sessions as holes and the symbol then reads `covered` with one bar (O-25 → D-36; debate:156).
- Known limitation: no lane upgrade — a symbol first enqueued as `watchlist` is not promoted if a holder appears later in the same session (recon:358-359).
- **Correction to the config-wiring claim (Scars, Runtime-invariant candidates)**: `check-config-wiring.mjs` *does* report `default-mismatch` when a reader's literal default differs from the stored `default_value` (recon:212-215; `:538-544`, `:651`); the gap is only that the mismatch does not fail `--final`. Word the PLAT findings candidate that way.
- FR-7 changed behaviour on no existing deployment, because every deployment already held a stored value (product-spec@a47de0e9:172-174; DUP of insights.md:4893).

#### Verify round 2 folds
- **Retention runs in the universe job, not 367's `retention_prune` (O-12 → D-20; debate.md@a47de0e9:42,143)**: pruning 368's tables inside `retention_prune` would tie 367's job kind to 368's tables; a fixed 30 days could disagree with `pipeline.retention_days`, hence `max(30, retention_days)`.
- **System-scope symbols stored once under `system`; snapshot write shape (O-23 → D-33; debate:55,154)**: copying the system-signal set into every owner's rows multiplies row count by owners; one DELETE+INSERT must fit the 30 s handler block, hence blocks of ≤ 5,000 rows; per-user rows are written last as the commit marker, and once it exists the snapshot is never rewritten, so a takeover or requeue reuses stored rows.
- **Design-time assumptions the shipped code silently depends on (design.md@a47de0e9:776-786, §23)**: the Alpaca source fills `Bar.symbol` (needed to map `return_bars`); daily bars are stamped 00:00 New York, inside `[day_start, day_end]`; the managed DB clock is NTP-accurate and all gates use DB `now()`; chunk exclusion is at plan time. Ceiling estimates (≈21,800 symbols): ~30% non-filers, companyfacts 3–5 MB, tail-gap symbols ≤ 1%, control throughput ~50 tx/s, t ≈ 0.5 s/symbol. If any breaks, the result is silent mis-capture or a wrong ceiling, not a test failure.
- **Cuts not to re-add (D-53 under C-18; debate:69,75)**: no `passes` counter (the pass-started log suffices); no stored `not_before` (derived from `closed_at` + frozen delay). D-47 (design:232): a vendor-rejected symbol costs at most 8 failing calls per session, so no rejected-symbol blocklist.
- Clarification: the NY-calendar-day bounds apply to the **fetch** calls; the **coverage query** still ends at `S T16:00Z` (D-8; design:142) — do not "fix" `cov_end`.
