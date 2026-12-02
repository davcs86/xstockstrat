# Debate register: pipeline-cutover (381)

Mode: full. **Process note:** this run could not spawn the independent `design-proposer` /
`design-adversary` agents (fork). Rounds 1–2 were run inline, the same agent playing both roles, so
they are not independent. The orchestrator runs an independent design-adversary at the approval gate
before the operator decides.

## Round 1 — proposal

P1: a single change (operator Q1). Extend 369's dispatcher to deliver; filter by `live_enabled`;
gate delivery on a seeded-off key; make `ListOpportunities` a projection read; delete the six loops,
their keys and tables; keep `analysis.projection.read_source` with default `legacy`.

### Objections (round 1)

- O-1 (C-11, R-a): with `read_source=legacy` after retirement every read RPC has no source. Keeping
  the key with a `legacy` default ships three dead read paths. → **open, operator decision** (D-5).
- O-2 (R-b): 369's parity job joins `readiness_cache` and `strategy_cooldowns`; dropping them breaks
  it at the first session after merge. → resolved by D-9 (retire parity with them, after sign-off).
- O-3 (FR-5): "transitions created before delivery was turned on" needs a durable "since" moment;
  a process-local flag is wrong on restart and with two instances. → resolved by D-3.
- O-4 (R-c): delivering every `active` strategy changes what `SetStrategyLive` means. → resolved by
  D-4 (filter at dispatch).
- O-5 (R-d): `composite_score`, `symbol_score`, `signal_confidence` need the signal axis, which the
  projection does not store. → **open, operator decision** (D-6).
- O-6 (R-e): dropping the 215 fundamentals-unavailable alert silently changes promoted `@AC-6`. →
  **open, operator decision** (D-8).
- O-7: alert content must not change for notify consumers. → resolved by D-2.

## Round 2 — revised proposal

P2 = P1 + D-2…D-11 below, with D-5, D-6, D-7, D-8 and D-10 left as operator decisions.

### Objections (round 2)

- O-8 (FR-1): `<N>` = 10 sessions is only meaningful if the comparable subset is non-trivial each
  session; with the materializer off, legacy readiness rows exist only for pairs the operator opened.
  → D-10 adds a floor (≥ `<K>` comparable pairs per host per session) and recommends turning the
  materializer on for the shadow window (a config flip on staging, not code).
- O-9 (C-10(b)): `available_sources` and the 190 filters must be answerable from projection rows. →
  D-7 maps them; any filter without a source is listed as CHANGE.
- O-10 (rollout): no rollback after merge means a bad merge has only a forward fix. → accepted per
  operator Q1; mitigated by FR-1 gate, delivery default off (FR-6) and a pre-merge staging soak of
  the merged build behind the switch (D-11).

## Settled decisions

- **D-1** One change; merge gated by the recorded sign-off (FR-1). No code-level gate.
- **D-2** Move the notify/ledger emission out of `live_loop.py` into a shared
  `app/engine/strategy_alerts.py` and call it from the dispatcher with identical payloads.
- **D-3** Delivery "since": the dispatcher writes `analysis.evaluation_delivery(enabled_since)`
  once when it first reads the switch true (`INSERT … ON CONFLICT DO NOTHING`) and deletes it when
  it reads false. Rows with `created_at < enabled_since` are `suppressed`.
- **D-4** Dispatch joins `analysis.strategies.live_enabled`; not live → `suppressed`.
- **D-9** Retire the parity job together with `readiness_cache` and `strategy_cooldowns`; the
  sign-off evidence lives in `context.md` and the `analysis.evaluation_parity` rows, which are kept.
- **D-11** Before merge, the merged build runs on staging behind the switch (delivery off) for ≥ 1
  session, to prove reads and the dispatcher on real data.

## Rejected alternatives

- **R-1** Two-phase (switch behind flags, retire later). Rejected by the operator (Q1).
- **R-2** Process-local "delivery enabled at" timestamp. Wrong across restarts and instances (O-3).
- **R-3** Keep legacy compute-on-read for `EvaluateReadiness` only. Re-introduces program root cause 5
  (read paths trigger compute) and keeps the retired cache's keys alive.
- **R-5** One session per Decide page, with D-30's per-user fallback only (the ninth reviewer's
  recommendation). Rejected by the operator (D-31): deferred pairs would vanish from Decide.
- **R-6** Sign R2 (missed transitions are not alerted) as a CHANGE plus a snapshot-failure page only
  (the ninth reviewer's recommendation). Rejected by the operator (D-32): transitions must not be lost.
- **R-7** Keep the "with a bar" clause in the D-32 gap check (the thirteenth reviewer's
  recommendation). Rejected by the operator (D-39).
- **R-4** Live-loop transition parity as a sign-off criterion. The live loop is not a valid baseline
  (context.md finding).

## Open — operator decisions at the gate (rev 1)

D-5, D-6, D-7, D-8, D-10 (see design.md § 8).

## Gate round 1 — independent design-adversary (2026-11-30): NEEDS WORK, no Floor breach

Operator decision: rework with every fix; add an opportunity comparison to the merge gate, state is
not a criterion; re-present D-5/D-6/D-7/D-8/blend individually. Objections O-11…O-27 (adversary 1–17):

| # | Objection | Resolution in rev 2 |
|---|---|---|
| O-11 | Parity state comes only from `strategy_cooldowns` (live loop); nothing on opportunities | FR-1 restated: readiness + opportunity aspects; state dropped (design § 2) |
| O-12 | K unmeasured; comparability window vs parity/materializer timing; ~1,100 was a transition figure | Measured session 2026-11-27 (readiness compared 0/1); comparator next morning, materializer on, verify one session; K from first 3 sessions (§ 2) |
| O-13 | `live_enabled` alone widens who alerts | FR-4 + `live_coverage` at dispatch, moved to `app/engine/live_coverage.py` (§ 3) |
| O-14 | Snapshot lacks provenance; read-side blend needs ingest | provenance only `position`; source filters CHANGE; read-side blend dropped (decision) (§ 4) |
| O-15 | Sends inside a 10 s txn; notify dedup in-memory | claim → send outside txn → mark; ledger idempotency key; one duplicate notify accepted (§ 3) |
| O-16 | `enabled_since` stamped by the once-per-session dispatcher | ensure tick maintains it (§ 3) |
| O-17 | Storm vectors (replayed rows, late rows) | latest-session-only, non-replayed, constants (§ 3) |
| O-18 | `GetStrategyAnalytics` reads the retired queue | projection-derived (§ 4, AC-15) |
| O-19 | Missing surfaces; fabricated 0/0; "as of" needs a field | surfaces added; not-evaluated marker (D-5); `session_date = 26` (§ 4, § 7) |
| O-20 | AC-9 vs quote overlay | AC-9 now forbids bars/indicators only (D-7) |
| O-21 | Orphaned keys under D-6 A | listed per option, checked by `check-config-wiring --final` (§ 5) |
| O-22 | C-16 inventory by tags missed rows | behaviour inventory G1–G11 (§ 8) |
| O-23 | D-8 A changes 369's writer and CHECK | stated (§ 3) |
| O-24 | Migration downs and retention | down converts states, cumulative DDL, real_pg test, defaults-not-values, retention extended (§ 5) |
| O-25 | Soak on shared staging fights main-dev | homelab only, deploys paused, rehearse downs (§ 6) |
| O-26 | strat-lab same-PR lines | listed (§ 7) |
| O-27 | Keep `live_coverage` when retiring parity | amended D-9 (§ 5) |

## Round 3 — revised proposal (rev 2, inline)

- O-28 (new, inline adversary): the comparator must run on staging before the window, but nothing of
  381 merges first. → decision P (precursor feature recommended).
- O-29: K for opportunities cannot be measured before the comparator exists. → measurement plan
  (§ 2.3), K recorded in context.md before the window counts.
- No new objection left unresolved besides the operator decisions in design.md § 9.

## Amended decisions

- **D-3 (amended)** `enabled_since` is maintained by the evaluation ensure tick, not the dispatcher.
- **D-4 (amended)** dispatch filters by `live_enabled` **and** `live_coverage == covered`.
- **D-9 (amended)** retire the parity jobs after sign-off; `live_coverage` survives in
  `app/engine/live_coverage.py`.
- **D-10 (amended)** two aspects, `N = 10`, `K_aspect` measured; no state aspect.
- **D-11 (amended)** soak on homelab only with `main-dev` deploys paused, after the window; rehearse
  the downs.
- **D-12 (new)** state machine `pending → sending → delivered | suppressed` with claim/send/mark.
- **D-13 (new)** `Opportunity.session_date = 26` (additive).

## Gate round 2 — second independent design-adversary (2026-11-30): NEEDS WORK, no Floor breach

Resolved: #6 (nits), #8, #10. Not resolved: #17. Partial: the rest. Operator decisions: **P** precursor
feature `eval-parity-opportunities` (order 382 → precursor → window → 381; AC-13 moves; not storied
yet); **D-5** retire `read_source`, not-evaluated marker; **D-6** drop composite/symbol score, keep
`signal_confidence` via one bounded `QuerySignals` read; **R-4 reopened** — 369's transition
comparison reported alongside the gate after 382 is deployed.

| # | Objection | Resolution in rev 3 |
|---|---|---|
| N1 | Deleting `live_loop.py` breaks 369 imports | `app/engine/live_shared.py` + import-smoke test (§ 5) |
| N2 | Opportunity aspect unsound | intersection, readiness-driven fields, action as signed CHANGE, buckets signal/marker/healed/membership, before actions filter, bar identity (§ 2.3, § 4.2) |
| N3 | "Verify one session" cannot pass | independent eligible sets (§ 2.2) |
| N4 | K circular | ratio ≥ 0.8 + floor 50 + strategy/fn coverage, N = 10 (§ 2.4) |
| N5 | Delivery recovery | reclaim stale `sending`, return to pending + retryable on failure, own-session epoch, raise on self-stop, duplicate restated (§ 3) |
| N6 | Failed watchlist drain | fails the job before claiming (§ 3) |
| N7 | Reasons and "latest" | `suppress_reason` + label; DB-only latest; late-flip documented (§ 3) |
| N8 | D-8 edge trigger | previous-row check, kind-keyed guard (§ 3) |
| N9 | C-16 misses | G2, G5b, G6, G9, G12 extended (§ 8) |
| N10 | Window freeze | 382 before session 1; restart on engine deploys (§ 2.4) |
| N11 | C-14 misses | agent sector wording, strat-lab `:65-66, :139-140` (§ 7) |
| N12 | Live-loop heartbeat alert | evaluation-run heartbeat; alert, dashboard, TSV in 381 (§ 7) |
| N13 | Latest-only flag; AC-7 time | unconditional; AC-7 rewritten |
| #6 | stamp before early return; wording | § 3 |
| #11 | wiring gate sees only seeded rows | four inventories (§ 5) |
| #14 | `drained_at` CHECK for `sending` | rewritten (§ 5) |
| #17 | keep `live_coverage` | in `live_shared.py`, not deleted with parity (§ 5) |

## Gate round 3 — third independent design-adversary (2026-11-30): NEEDS WORK, no Floor breach

Resolved: N6, N7, N8, N13, #6, #11, #14, #17. Partial: N1–N5, N9–N12. Operator: "rework + 4th
adversary pass".

### Operator decisions recorded

- **D-14 (D-7 A)** — "keep the live-quote overlay"; merge-order row 330 before 381.
- **D-15 (D-8 A)** — "new edge-triggered fundamentals-unavailable outbox kind with rev-3 mechanics;
  accept that a pair evaluated after a gap re-alerts once".
- **D-16 (blend alerts A)** — "suppress until program feature 6"; signed C-16 CHANGE of
  `fix-blend-queue-fundamentals-universe:14,23,31` and `fundamentals-blend-universe:41`; stated in
  strat-lab and `docs/runbooks/mcp-tools.md`.
- **D-17 (blend reads)** — "filter in memory from the one QuerySignals page already fetched for
  signal_confidence (source = fundsignal slug; system scope included under SIGNAL_SCOPE_UNSPECIFIED),
  excluding entry_denied='fundamentals_unavailable'; no extra call".
- **D-18 (D-10 gate)** — "stratified sample: the precursor computes legacy readiness via
  compute_readiness_row for ~100 projection pairs per session per host, stratified by strategy and
  leaf fn kind; opportunity denominator = the session's legacy rows that are neither markers nor
  sentinels; projection-only rows reported as membership outside the ratio; coverage scoped to
  live-enabled strategies and the fn kinds they use; keep N=10".
- **D-19 (precursor binding)** — 381 §§ 2 and 4.2 are binding inputs to the precursor's story; any
  deviation in the precursor's design reopens 381 § 2; AC-13 belongs to the precursor.
- **Merge order** — 325 before 381 (381 absorbs 325's `max_universe_size` read); 337 before 381; 333
  rescoped to drop live-loop alerts; 330 before 381; a deploy hold for the window.

### Objections and resolutions (rev 4)

| # | Objection | Resolution |
|---|---|---|
| 1 | Projection opportunity set too wide; deny/muted | pair filter (watchlist-bound ∪ held ∪ covered), muted from `deny_list`; **REOPENS O-14**; PRESERVE rows (§ 4.2) |
| 2 | Gate denominators | D-18 (§ 2.2–2.4) |
| 3 | Dispatch loses alerts | attempt fencing, never Succeeded with pending/sending, claim 50, page on dead (§ 3) |
| 4 | Heartbeat | worker liveness + `evaluation run late` staleness, otel files listed (§ 7) |
| 5 | Precursor coherence | own report table, owns the builder/rules/sampler/field 26; D-19 (§ 2.1) |
| 6 | C-16 misses | G3/G4/G5/G6/G9/G10 additions (§ 8) |
| 7 | Boot spawns | `_boot_recompute` kept; spawns cited by symbol (§ 5) |
| 8 | Signal read | truncation counted separately; deadline borrowing tied to D-14 (§ 4.2) |
| 9 | Strategy edit blanks readiness | G3, strat-lab, mcp-tools (§ 4.1) |
| 10 | 382 additions | retired with the live loop (§ 5) |
| N1 | Module name, citations, tests | `live_shared.py` only; `live_coverage` defined at `evaluation_parity.py:130`; tests listed; 382 raise noted (§ 5) |
| N2 | `healed` test; signal rows | heal vs last full compute; signal rows compared (§ 2.3) |
| N10 | Freeze scope and mechanism | any analysis image/config change; deploy-hold row (§ 2.4) |
| N11 | strat-lab `:51` | listed (§ 7) |

**Superseded:** rev 2's module name `app/engine/live_coverage.py` (D-9 amendment) → `live_shared.py`.

## Gate round 4 — fourth independent design-adversary (2026-11-30): approve-with-changes, no Floor breach

Resolved: #5, #7, #9, N1, N2, N10 (nits), N11. Partial: #1, #2, #3, #4, #8, #10. Not verifiable: #6.
Operator: "fix 6 + 5th adversary pass".

### Operator decisions recorded

- **D-20 (unattributed rows)** — "sign a CHANGE, drop them": held-but-unbound and signal-only
  `(symbol, "")` rows disappear from Decide; signals still show via `signal_confidence` on attributed
  rows; explicit G-row CHANGE; excluded from the § 2.3 denominator and reported as `unattributed`.
- **D-21 (kill switches)** — "alert on it": page when `pipeline.evaluation_enabled` or
  `pipeline.worker_enabled` is off while `alert_delivery_enabled` is on.

### Fixes (rev 5)

| # | Fourth-pass item | Resolution |
|---|---|---|
| 1 | Held branch adds pairs | held kept only if bound ∨ covered; `projection_only{reason}` (§ 4.2, § 2.3) |
| 2 | Sampler window | option (a): 400-day range ending `day_end(S)`, benchmark = primary window, interactive caller's inputs, materializer semaphore, deterministic hash sample, `not_comparable{inputs}`; opportunity `not_comparable{window}` (§ 2.2, § 2.3) |
| 3 | Dispatch fencing and recovery | `claimed_lease` vs `job.lease_token`; in-attempt bounded backoff; ensure re-enqueues a dead dispatch under `S#r<n>`; `dispatch_dead` counter; duplicate restated (§ 3) |
| 4 | Staleness | expected session from `GetLastClosedSession`, check before the early return, kill-switch page (§ 3, § 7) |
| 5 | Self-contained | G1–G12 + G4b inlined with suite:line verdicts; keys, migrations, surfaces inlined (§ 5, § 7, § 8) |
| 6 | One-page signal bound | **REOPENS D-6/D-17's bound**: drain up to 50 pages within one deadline; truncation counted by cause; AC-9/AC-20 amended (§ 4.2) |
| also | legacy parity table after 381; risks; S-1…S-5 | kept as evidence (§ 2.1); § 11; listed as spec obligations (§ 9) |

**Note:** `U/fix-symbol-page-alerts-ui.feature:22` ("a strategy-less opportunity chip is labelled by its
source") was proposed PRESERVE by the third pass; under D-20 it is CHANGE (G4b).

## Gate round 5 — fifth independent design-adversary (2026-11-30): approve-with-changes, no Floor breach

### Operator decisions recorded

- **D-22 (SIGNAL READ: SNAPSHOT AT EVALUATION)** — operator, relayed: "Store each user's best active
  signal per symbol at evaluation time (369/368 already reads QuerySignals for the data-stage universe
  …); reads make ZERO ingest calls; signal_confidence and the blend in-memory filter (D-17) read the
  snapshot; refresh once per session (no intraday signal freshness accepted). Supersedes D-17's 'one
  page' and rev 5's 50-page read-path drain (record withdrawn). Amend AC-9/AC-20. Truncation of the
  session-time drain must fail open for blend membership (mark, never silently drop) and be counted."
  → design § 4.2 (snapshot table written by 368's universe job, owned by the precursor), AC-9/AC-17/AC-20
  amended, AC-26 added.
- **D-23 (DUPLICATES: ADD AN IDEMPOTENCY KEY TO EmitAlert)** — operator, relayed: "additive proto
  field (C-09; buf breaking must pass; field number free → field 10, after correlation_id=9), notify
  dedupes in its DB (new notify migration — next after 005_email_outbox — unique key, idempotent insert
  before fan-out/stream/history/push) using stable key user|strategy|symbol|bar_date|kind
  (fails.md:2117-2123). Duplicates become zero; update §11 risks and dispatch retry rules. Add notify to
  affected services, reviewers, C-14/C-16 scope; check notify acceptance suites." → design § 3, § 5,
  § 7, § 8 G13, § 11; AC-27.
- **Withdrawn**: rev 5 fix #6 (50-page read-path drain) — superseded by D-22. D-17's "one page" is
  superseded; D-17's in-memory filter stands, reading the snapshot.

### Fixes (rev 6)

| # | Fifth-pass item | Resolution |
|---|---|---|
| 1 | Kill-switch/staleness unreachable with the worker off (`maintenance_tick` gates ensures on `enabled()`) | ungated `JobGraph.watches` run before every gate; `EvaluationWatch` owns switch observation, kill-switch page, staleness; marketdata stub passed in `main.py`; AC-24 (§ 3, § 7) |
| 2 | `covered` too wide | covered := `live_enabled ∧ live_coverage=='covered' ∧ (held ∨ snapshot signal)` (legacy rule 2b); dispatcher uses it; buckets must add up (§ 4.2, § 2.3) |
| 3 | Read-path drain | removed (D-22) |
| 4 | Duplicates | zero via key; any send error retried in-attempt, relying on the key (§ 3) |
| 5 | Recovery bound | by time: while S is latest and the next run has not opened; progressing self-stop returns `Succeeded` and the ensure continues it (§ 3) |
| 6 | `S#r<n>` fails `parse_session_epoch`; `_enqueued` per-process; parity window; cancellation; `evaluation_enabled` early return | continuation epoch `S~c<n>`, parser extended; state from `pipeline_jobs`; `_WINDOW_SQL` and `_closing` drop parity, `034` deletes parity jobs; no shield / `BaseException`; dispatch obeys only `alert_delivery_enabled`; AC-25 (§ 3, § 5) |
| 7 | Sampler | `not_comparable{inputs}` only for `fundamental_inputs` and sector overrides; materializer semaphore to every loader; 368's stored bar, `not_comparable{finality}` (§ 2.2) |
| 8 | § 8 additions | G5 `G/symbol-opportunity-ranking:11`; `C/fix-python-config-stored-zero:9`; `P:462/498/1450` rows; `P:300` (@AC-26 f224); `P:1339/1357/2588` owners; latency-fix, trader-feedback, sparkline PRESERVE; `P:2717` CHANGE; G13 notify |
| 9 | Absolute floor | ≥ 50 compared per aspect per session; denominators listed (§ 2.4) |
| 10 | ACs | AC-24, AC-25, AC-26, AC-27 |
| also | `EvaluationEnsure` lacks marketdata | the watch takes `servicer._marketdata` (§ 3) |

## Gate round 6 — sixth independent design-adversary (2026-11-30): approve-with-changes, no Floor breach

### Operator decisions recorded

- **D-24 (368 @AC-3: SOFT TRUNCATION, SIGN CHANGE)** — operator, relayed: "for the signals sources only
  (`signals`, `system_signals`), a page-capped or failed signal drain keeps the partial set and marks
  `signals_truncated` instead of leaving the user out; signed C-16 CHANGE of
  A/symbol-data-stage.feature:37 (@AC-3), implemented in the precursor." → design § 2.1, § 8; AC-26.
- **D-25 (THESIS: KEEP IT IN THE SNAPSHOT)** — operator, relayed: "add `best_headline` (from the best
  signal) so Opportunity.thesis (field 6) is unchanged for the UI (insights/opportunities/page.tsx:213,672)
  and the agent (agent/app/client.py:905, tools.py:1968)." → design § 2.1, § 4.2 step 4; AC-17.

### Fixes (rev 7)

| # | Sixth-pass item | Resolution |
|---|---|---|
| 1 | Dispatch coverage contradicted D-4 | dispatcher uses `live_enabled ∧ live_coverage=='covered'` unchanged; signal rule is read-only (legacy queue rule 2b); AC-29 (§ 3, § 4.2) |
| 2 | Snapshot source | own-scope user rows + `SYSTEM_IDENTITY` rows; best = max over user ∪ system; fundsignal from system rows; fail open on missing/truncated system snapshot; AC-17/20/26, P:300 restated (§ 4.2) |
| 3 | 368 failure model | D-24 soft truncation; separate folding drain, `drain_signals` kept; delete-then-insert per session; `_SESSION_TABLES` retention (§ 2.1) |
| 4 | Continuation storm | exponential backoff 5 → 60 min after a dead continuation; `dispatch_dead` once per session; AC-28 (§ 3) |
| 5 | Thesis | D-25 `best_headline` (§ 4.2) |
| 6 | Shared parser | dispatch-only `parse_dispatch_epoch`; `parse_session_epoch` unchanged; AC-25 (§ 3) |
| spec | notify RETURNING/SELECT, `(source_service, key)` index, 256 cap, unpruned growth, keyless internal; cross-instance dead count, progress definition, `evaluation_enabled` false; late-delivery bound | § 9, § 11 |
| § 8 | FR-4 rows, `A/symbol-data-stage` 37 CHANGE / 22, 229 PRESERVE, thesis PRESERVE, test re-scope | § 8, § 9 |
| S-1 | 382 symbols (PR #1663, branch read) | listed in § 5 |

## Gate round 7 — seventh independent design-adversary (2026-11-30): approve-with-changes, no Floor breach

### Operator decisions recorded

- **D-26 (BOUND AND HELD FROM THE SESSION SNAPSHOT)** — operator, relayed: "`held` is read from
  `data_stage_universe.held` (already stored, data_stage.py:264); the precursor also stores the user's
  watchlist `(symbol, strategy_id)` bindings in the universe job (today `drain_watchlist` drops them,
  universe_reads.py:69-75). Reads stay pure DB with zero portfolio calls (ANALYSIS-14, consistent with
  D-22). Add a G11 CHANGE row: a position bought or a symbol bound intraday shows its new state only
  after the next close (the read kicks are deleted). This is a binding input to the precursor (D-19):
  add it to §2.1." → design § 2.1, § 4.2, § 8 G11, § 11; AC-9 amended, AC-30 added.

### Items (rev 8)

| # | Seventh-pass item | Resolution |
|---|---|---|
| N1 | bound/held read path | D-26 |
| caveat | two "snapshots" | dispatcher `in_snapshot` stays `data_stage_universe` membership (§ 2.1) |
| N2 | continuation query | own "latest done session with pending/sending" query; binding § 9 with closed-run test |
| N3 | write order | snapshot tables before the `data_stage_users` commit point; `@AC-41` PRESERVE (§ 2.1, § 9) |
| N4 | fundsignal fold | `bool_or(source == fundsignal.source_slug)` over all active signals |
| N5 | fail-open trigger | system users row `signals_truncated` ∨ `snapshotted=false` ∨ absent |
| item 3 | per-attempt rule | page cap truncates at once; RPC error retries, truncates on last attempt; `@AC-44` CHANGE for page cap |
| item 5 | thesis headline | max-conviction headline accepted as CHANGE; "thesis PRESERVE" narrowed |
| N6 | sweep / delivered / boundary | sweep `WHERE state='pending'` with no live dispatch; conditional `delivered`; one "latest" boundary for step 3, recovery and § 11 |
| N7 | § 8 data-stage rows | 154 CHANGE, 304 PRESERVE (N3), 325 per rule, 439 PRESERVE; G11 D-26 row |
| N8 | field 27 | owned by 381; precursor uses an internal flag |
| N9 | tests / TSV / evaluator | `test_live_loop_evaluates.py` deleted; `truncated_pairs` swept; `call_timeout_s` **kept** and wired into 369's evaluator (no indicators deadline there today) |
| shape | precursor story | two FR groups; `@AC-3` signed at its own gate |
| S-1 | 382 merged (`c850cca2`) | main-dev merged into the branch; § 5 re-checked against merged code |

## Gate round 8 — eighth independent design-adversary (2026-12-01): approve-with-changes, no Floor breach

### Operator decisions recorded

- **D-27 (NON-LIVE BINDINGS: NEW BUCKETS + SIGNED CHANGE)** — operator, relayed: "§2.3 gains
  `changed{binding_not_live}` (outside the mismatch count) and `legacy_only{binding_unevaluable}`
  (inactive/deleted/foreign strategy ids, excluded from the denominator); binding input to the precursor
  (D-19). §8 G4 signed CHANGE rows: (a) a watchlist binding to an active non-live strategy now shows its
  evaluated readiness instead of 0/0 …; (b) a binding to an inactive or unknown strategy no longer
  produces a row." → § 2.1, § 2.3, § 8 G4; AC-31.
- **D-28 (DISPATCHER WATCHLIST FROM THE SNAPSHOT)** — operator, relayed: "derive `in_watchlist` for
  live_coverage (evaluation_parity.py:147-148) from `data_stage_bindings` for session S (any
  strategy_id, incl. the "" flat-mirror rows); delete dispatch step 0's live portfolio drain … and its
  retry/abandon failure mode; restate A/fix-analysis-held-position-drains.feature:50 accordingly." →
  § 3 step 0, § 8 G6; AC-33.
- **D-29 (REVERSE decision (i): DELETE `call_timeout_s`)** — operator, relayed: "DELETE `call_timeout_s`
  (its pass-through in `for_owner`, evaluator.py:246-280, and the raise branch :721-726 with its only
  caller) rather than wiring a 30 s deadline into 369 … Any future per-call deadline is a follow-up
  sized from O-1's p95 with its own C-16 row." → § 5; rev 8's keep decision withdrawn.
- **D-30 (MISSED SNAPSHOT: READ THE USER'S LATEST SNAPSHOTTED SESSION)** — operator, relayed: "A user
  left out of the latest session's snapshot … is served from their most recent snapshotted session,
  marked 'as of' that session (session_date field 26) — not an empty Decide page." → § 4.2, § 8 G4,
  § 11; AC-32.

### Items (rev 9)

| Item | Resolution |
|---|---|
| bindings dedupe | normalize + dedupe before insert, `""` flat-mirror rows, delisted excluded, two-watchlists test (§ 2.1, binding) |
| one "latest" | FR-5 and AC-7 restated on `evaluation_runs` (design § 3) |
| § 8 | 382 suite rows 11/28/21/44 CHANGE, 52/62 RETIRE; thesis row moved to G4; `symbol-data-stage` 325 PRESERVE + new page-cap CHANGE row, 37 CHANGE + new scenario, 245 RETIRE, 273 EXTEND; D-30 row in G4 |
| orphaned `sending` | sweep covers `('pending','sending')`, only with no live dispatch job |
| budget timeout | decision: keep a completed system drain; only an unfinished one is `budget` (§ 2.1) |
| telemetry | `record_live_loop_*` + instruments at `app/telemetry.py:448-460, 615-634` retired (§ 5) |

## Gate round 9 — ninth independent design-adversary (2026-12-01): NEEDS WORK (narrow), no Floor breach

Eighth-pass items and D-27…D-30 folded in; D-28/D-29 clean; the budget-timeout decision endorsed.

### Operator decisions recorded (the operator chose the reviewer's alternative both times)

- **D-31 (READ SESSION = DONE SESSION, WITH PER-PAIR FALLBACK)** — operator, relayed: "Every user reads
  the newest session S whose `evaluation_runs.done_at` is set and where the user's `data_stage_users` row
  is snapshotted (D-30 becomes the general case); within S, a pair left unevaluated/deferred is FILLED
  FROM ITS NEWEST DONE ROW (same `latest` ordering as readiness, strategy_eval_results.py:10-16), and
  each row carries its own as-of session (field 26 per row) — the page can mix sessions; the UI shows
  per-row 'as of' … Use the same rule for queue_share (§4.3) and define the comparator's handling
  (fallback rows are `not_comparable{fallback}` for that session). State the retention bound." →
  § 2.3, § 4.2, § 4.3, § 7, § 8 G4, § 11; AC-32 restated, AC-34.
  - The reviewer **recommended** one session per page with D-30's per-user fallback only. The operator
    chose the reviewer's **alternative**, which the reviewer recommended against, quoted: "Per-pair
    fallback for Decide (show each pair's newest done row, as readiness does). Trade-off: it keeps
    Decide populated through deferrals, but mixes sessions on one page and breaks the single 'as of'
    date. I recommend against it."
- **D-32 (RE-ALERT CAUGHT-UP TRANSITIONS)** — operator, relayed: "When 369 folds missed bars as
  `caught_up` … the transition that happened on the missed session is NOT silently lost: on the next
  evaluated session it is emitted as an outbox row of kind entry/exit marked `caught_up` with its
  original bar_date, and delivered by the next dispatch (exempt from latest-session-only suppression for
  that one row; the EmitAlert idempotency key … makes it exactly-once). This REOPENS 369's settled 'only
  D's own transition' insert rule (369 design.md:315) and adjusts FR-5's older-bar suppression … Also add
  a page when `analysis.data_stage.snapshot_users{outcome=failed}` > 0." → § 3, § 7, § 8, § 11; FR-5;
  AC-35…AC-37. Scope decided: 381 (no consumer before the dispatcher; keeps the precursor's hold short).
  - The reviewer **recommended** signing R2 as a CHANGE plus a page. The operator chose the reviewer's
    **alternative**, which the reviewer recommended against, quoted: "Re-alert caught-up transitions at
    S+1 instead of signing R2. Trade-off: it recovers lost alerts, but reopens 369's settled insert rule
    and FR-5's older-bar suppression. Signing the CHANGE and adding a page is cheaper."

### Text fixes (rev 10)

| # | Item | Resolution |
|---|---|---|
| 1 | § 2.3 sums | `changed{binding_not_live}` in both sums; `changed{action}` inside `compared`; `not_comparable{not_snapshotted}`, `not_comparable{fallback}` |
| 2 | "edit blanks readiness" false | restated in § 4.1, § 7 (agent, strat-lab), § 8 G3: last evaluated row under the old definition until the next close; one row per (user, strategy, symbol) by `latest` order |
| 3 | `symbol-data-stage:245` | RETIRE (G10 corrected) |
| 4 | bindings ⊆ universe | same normalized pass + assertion test (§ 2.1, binding) |
| 5 | budget flag | explicit completion flag; `:439` EXTEND + "kept system set" scenario |
| 6 | merge-order.md:27 | points at § 5 |
| 7 | D-31 retention | stated (§ 4.2) |

## Gate round 10 — tenth independent design-adversary (2026-12-01): NEEDS WORK (narrow), no Floor breach

### Operator decisions recorded

- **D-33 (SAME FALLBACK FOR READINESS)** — operator, relayed: "EvaluateReadiness / GetWatchlistReadiness
  also serve a deferred pair's newest good row with its own as-of date (same predicate as Decide), so
  Decide and Watchlist agree. 369 @AC-54 (A/strategy-eval-projection.feature:406-410, 'deferred row
  served as UNKNOWN') becomes a signed CHANGE (G3)." → § 4.1, § 8 G3/G4; AC-38.
- **D-34 (CAUGHT-UP ONLY ON NET STATE CHANGE)** — operator, relayed: "a caught-up alert is written only
  when the fold's end state ≠ prior.in_position; an entry-then-exit inside a gap sends nothing. No 369
  fold_state signature change needed (the net change is recoverable from stored state)." → § 3; AC-39.

### Fixes (rev 11)

| # | Item | Resolution |
|---|---|---|
| attribution | D-31/D-32 | reviewer's alternatives quoted verbatim; operator chose them against the recommendation; R-5, R-6 locked |
| 1 | fallback never fires | new predicate: S row absent or `deferred` → newest `failure IS NULL`, `bar_date <= S`, `>= S − max(30, retention_days)`, active strategies only; failures stay failures; readiness too (D-33) |
| 2 | caught-up scope | only when every skipped session was an evaluation gap; D-34 net change |
| 3 | deny | no caught-up entry when D has `entry_denied`; exits allowed |
| 4 | session key | `eval_session NOT NULL` (backfilled); every session-scoped dispatch predicate uses it; D−1 sweep test |
| 5 | legacy sum | `not_comparable{fallback}` on both sides; stays in the 0.8 denominator |
| 6 | § 8 | 369 outbox rows 91, 97, 457, 173, 482 PRESERVE; 103 CHANGE; 406 (`@AC-54`) CHANGE |
| spec | queue_share date, per-row as-of on symbol page/CopilotRail, tags + ledger fields, payload cite, claim order, one transition per bar, merge-order nit | § 9 |

## Gate round 11 — eleventh independent design-adversary (2026-12-01): NEEDS WORK (narrow), no Floor breach

### Operator decisions recorded

- **D-35 (DEACTIVATION WINDOWS COUNT AS GAPS)** — operator, relayed: "(accept): reactivating a strategy
  can send one caught-up alert for the net change while it was off; record in §11 and the §8 D-32 row;
  no activation history is stored." → § 3, § 8, § 11.
- **D-36 (SUPPRESS THE ORPHAN EXIT)** — operator, relayed: "when a caught-up ENTRY is suppressed (D
  denies entry: deny_list or fundamentals_unavailable), mark the pair so its FIRST subsequent exit is
  not alerted (the fold ignores deny, evaluation_strategy.py:121-129, so stored state stays
  in_position=true; ledger fails.md:1540). Define where the mark lives … and when it clears; add an AC."
  → § 3 (`analysis.evaluation_orphan_exit`, cleared by the first exit, `suppressed{orphan_exit}`); AC-41.

### Fixes (rev 12)

| # | Objection | Resolution |
|---|---|---|
| 1 | D-32 gap check on pruned data | "outside" defined positively (snapshotted ∧ run closed ∧ symbol not in universe with a bar); every other skipped session is a gap; any skipped session older than `max(30, retention_days)` → unknown → no alert |
| 2 | D-33 readiness cap | readiness keeps the newest-row base, falls back only from a `deferred` newest row; Decide keeps the S cap; 369 `@AC-25/51/52/53/69` PRESERVE; one-session evening difference stated |
| 3 | § 8 369 suite | all 69 scenarios classified in G10; `read_source` Givens dropped on PRESERVE rows |
| spec | (a)–(g) | § 9 |

## Gate round 12 — twelfth (full) independent design-adversary (2026-12-01): NEEDS WORK (very narrow), no Floor breach

§ 8 ready for sign-off excluding precursor-gated rows (G10 covers all 69 scenarios exactly once); proto
fields SymbolReadiness 7/8, Opportunity 26/27, EmitAlertRequest 10 and notify 006 verified free.

### Operator decisions recorded

- **D-33 (amended)** — operator-acknowledged, relayed: "readiness keeps 369's newest-row base with no S
  cap and falls back only when that newest row is `deferred` (anchor: the newest row's bar_date, bound
  max(30, retention_days)); Decide also falls back when the S row is absent; Decide and Watchlist can
  differ by one session in the evening; @AC-54 the only CHANGE, @AC-25/51/52/53/69 PRESERVE."
- **D-37 (MARK EVERY WITHHELD NET ENTRY, generalises D-36)** — operator, relayed: "any caught-up net
  entry that is withheld — denied (deny_list/fundamentals_unavailable), a skipped session outside the
  universe, older than D − OUTBOX_KEEP_DAYS, unknown retention, or a replayed fold — marks the pair in
  analysis.evaluation_orphan_exit, so its first exit is suppressed `suppressed{orphan_exit}`."

### Fixes (rev 13)

| # | Item | Resolution |
|---|---|---|
| Obj 1 (binding) | mark cleared by an outbox write | cleared by state in `_write_user`: delete on any good row with `in_position = false`; suppress an exit only if the mark exists at insert; same-block order mark → own exit → clear; `ON CONFLICT` re-mark; AC-41 extended |
| FR-5/FR-7 | stale wording | restated (gaps, D-34, D-35, D-36/D-37, bounds; D-33 amended, `as_of_session`) |
| S7 | § 8 nits | 103 PRESERVE + EXTEND; 173/482 notes on result retention; 457 conditional on S4; D-32 row matches the state rule |
| S1–S6, S8 | spec-level | § 9 |

## Gate round 13 — thirteenth (full) independent design-adversary (2026-12-01): NEEDS WORK (very narrow), no Floor breach

D-33 (amended), D-37, FR-5/FR-7 and S7 resolved; race/ordering clean (one result row per pair per
session via `_MARKER_LOCK_SQL` + taken check, oldest open run only); § 8 ready except the G4 D-32 row.

### Operator decisions recorded

- **D-38 (ORPHAN MARK RULE — adopt the reviewer's corrected rule, BINDING)** — operator, relayed: "(1)
  suppression applies to EVERY exit row this evaluation inserts for the pair — D's own exit AND
  caught-up exits — while the mark exists; (2) the mark clears when the fold's state BEFORE D's own bar
  is out of position OR the written result row is out of position …; (3) order: mark → suppress any exit
  row while the mark exists → clear; invariant: after the block, the mark exists exactly when stored
  state is in position and the entry that put it there was withheld; (4) NO retention deletion — marks
  are removed only by state or with the strategy (cascading FK on analysis.strategies(user_id,
  strategy_id)) …" → § 3, § 5, § 8, § 11; AC-45 (AC-41 variant), AC-46 (AC-43 example) added. Replaces rev 13's three steps.
- **D-39 (DROP THE "WITH A BAR" CLAUSE)** — operator, relayed: "out-of-universe = snapshotted ∧ run
  closed ∧ symbol NOT in data_stage_universe(s, user ∪ system); a missing/late bar (vendor gap,
  fetch_failed, no_vendor_data, later backfilled) counts as an EVALUATION GAP, so its transition is
  caught up (more alerts, including some on backfilled bars — record that consequence in §11)." → § 3,
  § 8, § 9 S5, § 11; FR-5; AC-47 (AC-42 example).
  - The operator chose **against** the reviewer's recommendation, quoted: "I'd keep it with
    acknowledgement, because the fold's late bar after a vendor gap is not something legacy alerted on
    either." Rev 13's author decision to keep the clause is withdrawn (R-7: keep "with a bar" — rejected).

### Fixes (rev 14)

| Item | Resolution |
|---|---|
| G4 D-32 row | restated to D-38's clear rule and D-39 |
| § 11 | covers every withheld entry (D-37) and the D-39 consequence |
| § 5 034 | one list incl. the mark table's cascading FK |
| spec | one-writer-per-pair test (oldest open run; `_write_user` refuses after done) |

## Gate round 14 — fourteenth (full) independent design-adversary (2026-12-01)

### User ruling recorded

- **D-40 (amends D-38) — user-ruled**, verbatim: "Mark it, amend D-38 (Recommended)". A D-own entry
  on a replayed fold is treated as a withheld entry: suppressed and the pair marked, so its first exit
  is suppressed too. The coordinator's instruction restated D-38 as the state function (entered =
  own D entry ∨ (P out ∧ s_pre in); withheld = one of the five D-37 reasons ∨ (own entry ∧
  state_source = 'replayed'); suppress every exit row inserted while mark_before ∨ (caught-up entry
  withheld); mark_after = r_in ∧ (entered ? withheld : mark_before)). → design § 3, § 8, § 9 truth
  table, § 11; FR-5; AC-48.

### Reviewer objections and suggestions (fourteenth pass) — resolutions

These are the reviewer's objections, relayed by the coordinator; none is a user ruling.

| # | Reviewer item | Resolution |
|---|---|---|
| 2 | invariant scope | stated as writer-time only; § 11 residual for dispatch-time suppression and the merge-to-flip window |
| 3 | `RETURNING` (`evaluation_symbol.py:112`) lacks pre-D state, caught-up kind/bar_date, withheld reason | non-column `StrategyOutcome` fields, read from the inserted outcomes by `strategy_id`; no schema churn |
| 4 | `_OUTBOX_SQL` binds `$3` for both bar_date and guard | `$3` = `eval_session`; per-row `bar_date[]`, `caught_up[]`, `state[]`, `suppress_reason[]`; kind-filtered guard on `t.bar_date` |
| 5 | absent P | reads as `P_in = false` in D-38; AC-36 asserts the mark |
| 6 | G4 D-32 row and FR-5 | "or a D-own entry on a replayed fold" added |
| S-a | vendor-gap sessions | no result row (universe ⋈ `symbol_bar`, `evaluation.py:37-48`); mark untouched; P unchanged |
| S-b | ledger cite | `fails.md:1543` in the D-38 test plan |
| S-c | dead cascade | strategies never hard-deleted (`analysis.proto:406-412`); FK kept; deactivated strategies' marks persist |

## Gate round 15 — fifteenth independent design-adversary (2026-12-01)

### User rulings recorded

- **D-41 — user-ruled**, verbatim: "Record as residual (Recommended)". Pre-034 state is unmarked: `034`
  creates `analysis.evaluation_orphan_exit` empty; 369's shadow-period in-position rows (replay seeds,
  own entries on replayed folds) carry no mark, so the first exit after the delivery flip for those
  pairs is delivered. Rationale (as relayed): until the flip the live loop sent every alert, so most of
  those entries were delivered; backfilling would suppress exits whose entry the live loop did alert
  (worse failure). The § 6 homelab `034` down → up rehearsal drops all marks — same residual. No backfill
  code; the operator acknowledges at sign-off. → design § 8 G4 D-32 row, § 11; FR-5.
- **D-42 — user-ruled**, verbatim: "Outbox column in 034 (Recommended)". `state_source` is added to
  `analysis.strategy_eval_outbox` in `034`, set at write time from the outcome; the dispatcher's
  `replayed` check reads only the outbox, with no join to `strategy_eval_results`. → design § 3 step 3,
  § 5 `034` list, § 9 (down + `real_pg` test).

### Reviewer spec fixes (fifteenth pass) — resolutions

These are the reviewer's objections, relayed by the coordinator; none is a user ruling.

| # | Reviewer item | Resolution |
|---|---|---|
| S-1 | AC-36 must pin truth-table row 5 | "And session 2026-12-16's own bar decides neither" |
| S-2 | AC-48 must make `replayed` the recorded reason | Givens: delivery on, live-enabled, covered, latest session |
| S-3 | dispatcher's `replayed` source | resolved by D-42 |
| S-4 | writer restructure | mark function for every inserted good row incl. `neither` (no early return), `RETURNING (strategy_id, bar_date, kind)`, split outbox telemetry; `fails.md:1540-1543` |
| S-5 | "clears when" wording | "unless the same evaluation re-marks it (D-40)" in G4 and FR-5 |
| S-6 | "seed bar" | "(= replayed)" |
| S-7 | dangling entry | § 11 residual (rows 8-10) |
| S-8 | citations | `app/main.py:266`; `DataStageEnsure` `:255-257`; `_SESSION_TABLES` defined `data_stage.py:78`, used at `:198` |

## Gate round 16 — sixteenth independent design-adversary (2026-12-01)

§ 8 was user-signed at rev 16; no item below changes a § 8 classification.

### User rulings recorded

- **D-43 — user-ruled**, verbatim: "Deploy-timing rule (Recommended)". Single `034`, no expand/contract
  split; deploy only outside `[close + pipeline.data_stage_delay_minutes, that session's evaluation run
  closed_at]` (weekend simplest), because the `db-migrator` PRE_DEPLOY job runs `034` while the old image
  serves; the new image deletes leftover parity jobs idempotently; § 11 deploy-window line. → design
  § 6, § 11.
- **D-44 — user-ruled**, verbatim: "Entries only (Recommended)". The dispatcher's `replayed` reason
  applies to `kind = 'entry'` only; replayed exits are handled by the writer's orphan mark;
  `fundamentals_unavailable` is not a position transition. → design § 3 step 3, D-15 text; FR-5; AC-7
  (MSFT row now states kind entry).
- **D-45 — user-ruled**, verbatim: "Add a counter (Recommended)". The dispatcher counts each delivered
  exit with no delivered entry row for the pair within `OUTBOX_KEEP_DAYS`:
  `analysis.evaluation.orphan_exit_delivered`, no labels. → design § 3 step 3, § 9, § 11.

### Reviewer spec fixes (sixteenth pass) — resolutions

These are the reviewer's objections, relayed by the coordinator; none is a user ruling.

| # | Reviewer item | Resolution |
|---|---|---|
| 1 | suppress-reason precedence | fixed order in § 3 step 3; AC-48 Given "delivery was turned on before session 2026-12-16 was evaluated"; AC-7 and AC-21 verified against the order |
| 4 | `state_source` CHECK, NULL semantics | CHECK mirrors `033 up.sql:23`; NULL is not `replayed`, safe via `enabled_since`; caught-up rows always `caught_up` |
| 5 | caught-up row columns | `fingerprint` = D's, `bar_time` = X's, `conviction` = X's (justified); payload contents |
| 6 | outbox telemetry | `reason` label; produced-signals.tsv plan |
| 8 | delivery-on checklist | notify `006` + new notify image before the flip |
| 9 | 034 index | `(eval_session) WHERE state IN ('pending','sending')` |
| note | `mark_before` read | after `_MARKER_LOCK_SQL` (`evaluation_symbol.py:161`) |

## Gate round 17 — seventeenth independent design-adversary (2026-12-01)

§ 8 was user-signed at rev 16; no item below changes a § 8 classification.

### User rulings recorded

- **D-46 — user-ruled, amends D-45 (REOPEN accepted on new evidence)**, verbatim: "Delivered-position
  table (Recommended)". Evidence (as relayed): `evaluation.py:32, 133-138` and design § 5 prune delivered
  rows at `drained_at + 7d`, so the 7-day outbox lookup counts every > 7-day hold as an orphan and an
  earlier round trip masks real orphans. New `034` table `analysis.evaluation_delivered_position`;
  delivered entry → upsert, delivered exit → delete, in the delivered transaction; the counter
  increments when a delivered exit finds no row. Counter only — suppresses nothing. Not pruned; ≤ 1 row
  per pair; down drops it; the homelab down → up resets it. → design § 3, § 5, § 9, § 11.
- **D-47 — user-ruled**, verbatim: "§6 recovery step (Recommended)". If a DO deployment does not go
  live after the PRE_DEPLOY `034` ran, before the next close + `pipeline.data_stage_delay_minutes` either
  redeploy successfully or run analysis `034`-down and redeploy the old build; evaluation recovers on its
  own (retries, later passes, close's `deferred`/`unrun`, D-39 catch-up); no compatibility trigger. →
  design § 6.

### Reviewer spec fixes (seventeenth pass) — resolutions

These are the reviewer's objections, relayed by the coordinator; none is a user ruling.

| # | Reviewer item | Resolution |
|---|---|---|
| 3 | D-43 enforcement | precondition query before merge and before promotion; `merge-order.md` row; promotion-checklist item (§ 9); homelab: `db-migrator` one-shot before services (`deploy/homelab/compose.yml:41-46, 64-66`); old-container overlap is decided in homelab-edge (not in this repo) — **open item** |
| 5 | parity-job cleanup | `034` deletes all non-`succeeded` parity jobs; one delete at boot, independent of `evaluation_enabled` |
| 6 | truth table | `fold` column; rows with `P_in ∧ ¬s_pre` split; impossible combinations removed (19 rows) |
| 7 | produced-signals.tsv | metrics `analysis_evaluation_dispatch_dead_total`, `analysis_data_stage_snapshot_users_total`; loki literals `evaluation run late`, `alert delivery on while evaluation is off`, `loop tick ok`; outbox/orphan counters not registered (no query) |
| 8 | pending index | `034` drops `idx_strategy_eval_outbox_pending` (only user: shadow `_DISPATCH_SQL`); down recreates it |

## Gate round 18 — eighteenth independent design-adversary (2026-12-01)

§ 8 was user-signed at rev 16; no item below changes a § 8 classification.

### User rulings recorded

- **D-48 — user-ruled**, verbatim: "Rename, not drop (Recommended)". `034` renames `strategy_cooldowns`,
  `opportunities`, `opportunity_compute_state`, `readiness_cache` to `_retired_381_<name>` instead of
  dropping them; down renames them back; a follow-up migration (owner: analysis service owner, after the
  soak) drops them; still one `034`. → design § 5, § 11.
- **D-49 — user-ruled**, verbatim: "Widen D-47 (Recommended)". D-47 applies after any failed or
  rolled-back deploy, DO or homelab; the down is a raw `migrate … goto 33` over `:25060` by the DBA +
  service owner; `064` and `006` stay applied; snapshot operator-set config before deploy; the homelab
  open item becomes a rollout check. → design § 6.
- **D-50 — user-ruled**, verbatim: "Window + bounded query (Recommended)". Restores D-43's time
  condition (≥ 60 min before the next close + `pipeline.data_stage_delay_minutes`, or a weekend) **and**
  a precondition query bounded like the code; older stuck rows are items to resolve, not blockers. →
  design § 6.

### Reviewer spec fixes (eighteenth pass) — resolutions

These are the reviewer's objections, relayed by the coordinator; none is a user ruling.

| # | Reviewer item | Resolution |
|---|---|---|
| 4 | D-46 counter | delete on any decided exit; increment only on a delivered exit with no row; gated on step 5's returning `UPDATE`; sequential within a batch; WARN line with the pair (chosen: cheap) instead of dropping the "identifiable" claim |
| 5 | checker | uids `xstk-analysis-pipeline-stalled` (Alerting, 24/7) and `xstk-analysis-evaluation-late` (OK); `STALL_RULE`, mute requirement and pinning tests updated; `loop tick ok` and the two watch log lines registered with real producer paths |
| 6 | truth table | rows 2, 4, 6 relabelled `chained/caught_up`; row 3 also relabelled `replayed` (author: it has `own entry replayed = T`) |
| 7 | AC-7 AAPL | AAPL has `eval_session 2026-12-15` and is suppressed `older_session` by the abandonment sweep; step 3's `eval_session` branch stated as defensive; reasons unchanged |
| 8 | backward-compat rule | § 11 line; pointer in `docs/patterns/database.md` |
| also | dangling "On delivery" fragment | removed |

## Gate round 19 — nineteenth independent design-adversary (2026-12-01)

§ 8 was user-signed at rev 16. Existing rows are unchanged; D-51 adds two G9 rows, marked pending
operator sign-off.

### User rulings recorded

- **D-51 — user-ruled**, verbatim: "Add rows, retire mute (Recommended)". § 8 G9 gains `P:769`
  (`@AC-14 @feature-274`) CHANGE — the analysis stall rule is `xstk-analysis-pipeline-stalled`, pages
  24/7, the mute timing `outside-us-market-hours` is retired — and `P:723` (`@AC-8 @feature-274`) CHANGE —
  restated rule uid; `mute-timings.yaml` and its README section are removed; the checker drops the mute
  tie; § 6 removes the mute timing in Grafana. → design § 6, § 7, § 8 G9.
- **D-52 — user-ruled**, verbatim: "Pre-flip only (Recommended)". The `034`-down path (D-47/D-49)
  applies only while `analysis.evaluation_delivery` is empty; after the flip, recovery is forward-only
  (the old loop's replay + frozen `strategy_cooldowns` + keyless emits would send duplicates, against
  D-23). → design § 6, § 11.

### Reviewer spec fixes (nineteenth pass) — resolutions

These are the reviewer's objections, relayed by the coordinator; none is a user ruling.

| # | Reviewer item | Resolution |
|---|---|---|
| 2 | Grafana operator steps | import new rules before merge; delete `xstk-analysis-no-scoring` after prod promotion; remove the mute timing |
| 3 | merge-order row | rewritten to D-50 (window + bounded query, all target databases, stuck rows listed) |
| 4 | precondition query | `_WINDOW_SQL` shape without parity; 3 h stage bound; jobs clause; DO dev, homelab staging, DO prod, homelab prod |
| 6 | delivered-position cleanup | writer's `orphan_exit` insert and the sweep's exit `UPDATE` delete the row; pair only in the WARN body |
| 7 | suppress wording | "… iff …, else `pending`" satisfying `034`'s CHECK |
| 8 | AC-7 / sweep | Givens added; sweep iterates every non-latest session with `pending`/`sending` rows |
| 9 | residual wording | "any `034` down (rehearsal or D-49 recovery)" |
| 10 | D-49 command | 381 release's migrations dir; `?` form; old migrator is a clean no-op after `goto 33` |
| 11 | D-48 scope | tables only; index/constraint names unchanged |

## Gate round 20 — twentieth independent design-adversary (2026-12-01)

### User rulings and sign-off recorded

- **D-53 — user-ruled, reopens D-52's predicate only (intent kept)**, verbatim: "first_enabled_at
  column (Recommended)". Evidence (as relayed): design § 3 watch duty 1 and D-3 delete the
  `evaluation_delivery` row on false, so "empty" ≠ "never flipped". `034` gives the table
  `first_enabled_at timestamptz`, set on the first true and never cleared; "off" clears only
  `enabled_since`, keeping the row; the recovery predicate is `first_enabled_at IS NULL` (or no row). →
  design § 3, § 5, § 6, § 9, § 11.
- **D-54 — user-ruled**, verbatim: "381 scopes it (Recommended)". `xstk-analysis-pipeline-stalled` is one
  check per stack (`deployment_environment` stream label + `host_provider` structured metadata), each
  `noDataState: Alerting`; 381 owns the rule; a `merge-order.md` note stops 333 re-scoping it. → design
  § 7; `merge-order.md`.
- **§ 8 sign-off (C-16)**, verbatim: "Sign both (Recommended)". G9 rows `P:769` and `P:723` (added rev
  20, D-51) signed 2026-12-01.

### Reviewer spec fixes (twentieth pass) — resolutions

These are the reviewer's objections, relayed by the coordinator; none is a user ruling.

| # | Reviewer item | Resolution |
|---|---|---|
| 2 | post-flip old image | flip only after 381 is `ACTIVE` everywhere; no manual/tag/console rollback to pre-381 after the flip; `034` adds `CHECK (state <> 'suppressed' OR suppress_reason IS NOT NULL) NOT VALID` so the old shadow dispatcher fails closed; forward path stated |
| 3 | D-50 per gate | re-run at each production environment gate; § 9 promote item and `merge-order.md` |
| 5 | noDataState | `OK` on kill-switch, dead-dispatch and data-stage rules |
| 6 | sweep list | eight paths added; `platform.feature:676` PRESERVE |
| 7 | Grafana steps | detach the mute timing before deleting it; delete the old rule when the prod deploy starts; early import is safe |
| 8 | missing row | missing row or NULL `enabled_since` → `switch_off` |
| 9 | evaluation off | evaluation-run clause waived where `pipeline.evaluation_enabled = false` |
| 10 | continuation run_id | reuse `aux_run_id(DISPATCH_KIND, S)` for `idx_pipeline_jobs_run_id` |

## Gate round 21 — twenty-first independent design-adversary (2026-12-01)

§ 8 is fully signed; no item below changes a § 8 row (P:723/P:769 wording unchanged).

### User rulings recorded

- **D-55 — user-ruled**, verbatim: "There's no DO or Homelab production. Leave it out." 381's rollout,
  gates, flips, precondition targets and alert stacks cover only DO staging (`staging/digitalocean`) and
  homelab staging (`staging/homelab`); a future production environment (homelab production after the
  homelab move) is a follow-up that adopts § 6's checklist, not a 381 obligation. → design § 6, § 7,
  § 9, § 11; `merge-order.md`.
- **D-56 — user-ruled**, verbatim: "One uid, zero-filled stacks (Recommended)". One rule uid; each stack
  zero-filled with `label_replace(vector(0), …)` so each yields its own instance; `noDataState:
  Alerting` covers only a total Loki outage; the checker asserts each stack's filter with a pinning
  test; structured-metadata grouping verified against live Loki at `/sdd-spec`. → design § 7.
- **D-57 — user-ruled**, verbatim: "Never (Recommended)". The outbox suppress-reason CHECK stays NOT
  VALID permanently. → design § 5.

### Reviewer spec fixes (twenty-first pass) — resolutions

These are the reviewer's objections, relayed by the coordinator; none is a user ruling.

| # | Reviewer item | Resolution |
|---|---|---|
| 1 | `034` statement order | up: CHECK last; down: drop it first, `drained_at` coalesce with a `WHERE`; `real_pg` seeds 033-schema rows; § 6 audit restated (empty-key alerts, keyless ledger events) |
| 4 | sweep list | seven paths added, each verified by grep |
| 5 | 333 note | moved to a non-blocking § "Alert scope note: 381 ↔ 333" with row 137's 333 sentence; design citation updated |
| 6 | continuation jobs on down | `034` down deletes non-finished `evaluation.dispatch` jobs with `~c` epochs |
| 7 | AC-7 / watch test | AC-7 pins the switch and `enabled_since`; `first_enabled_at` test moved to the watch tests |

## Gate round 22 — twenty-second independent design-adversary (2026-12-01)

§ 8 is fully signed; no item below changes a § 8 row (P:723/P:769 still hold: the uid is
`xstk-analysis-pipeline-stalled` and it pages 24/7).

### User rulings recorded

- **D-58 — user-ruled, amends D-56**, verbatim: "Drop DO staging from the rule". The stall rule watches
  only homelab staging, zero-filled; evidence (as relayed): `staging-down.yml:1-5` deliberately deletes
  the DO staging app, so a zero-filled DO instance would page 24/7 during teardowns. Residual: a dead DO
  staging pipeline is not paged; the event-driven pages still cover DO staging and none fires on a
  teardown. → design § 7, § 11; `merge-order.md` scope note.
- **D-59 — user-ruled**, verbatim: "Forbidden-list entry (Recommended)". `staging-up.yml` with a
  pre-381 `image_tag` joins § 6's post-flip forbidden list; no workflow guard. → design § 6.

### Reviewer spec fixes (twenty-second pass) — resolutions

These are the reviewer's objections, relayed by the coordinator; none is a user ruling.

| # | Reviewer item | Resolution |
|---|---|---|
| 3 | homelab soak is a 381 deploy | D-50 window + precondition on the soak and the rehearsal redeploy; `HOMELAB_STAGING_ENABLED` back on before the merge; Grafana step (a) before the soak |
| 4 | stall expr | pinned `sum by (…) (…) or label_replace(label_replace(vector(0), …))`; `execErrState: Alerting`; noDataState sentence corrected; checker asserts `or` and label equality; live-Loki check at `/sdd-spec` |
| 5 | recovery to a pre-381 build | re-import `xstk-analysis-no-scoring` scoped to that stack; DO staging old build via revert PR or DO console rollback |
| 6 | production triggers | `prod-up.yml` and `HOMELAB_PRODUCTION_ENABLED` named in the follow-up; DO prod deploy is a failed no-op until then |
| 7 | 034 down | one ordered list incl. the generated CHECK names; "CHECK added last" reason restated; 333's own scenarios noted for 333 to rescope |

## Gate round 23 — twenty-third independent design-adversary (2026-12-01)

§ 8 is fully signed; no item below changes a § 8 row.

### User rulings recorded

- **D-60 — user-ruled, reopens D-56's mechanism (as amended by D-58) and keeps it**, verbatim: "Keep the
  grouped form, with a fallback". The stall rule keeps `sum by (deployment_environment, host_provider) …
  or label_replace(label_replace(vector(0), …), …)`; a pre-approved fallback `sum(count_over_time(…)) or
  vector(0)` (same uid, same 24/7 paging) is used only if the `/sdd-spec` live Loki check finds the
  grouped form unsupported; `/sdd-spec` picks one form and the checker pins it; the grouped form is
  never shipped unverified. → design § 7.
- **D-61 — user-ruled**, verbatim: "Freeze main-dev merges". `HOMELAB_STAGING_ENABLED` back on before the
  381 merge and no other `main-dev` merge in between; soak mechanics named (var off →
  `homelab-images.yml` on the feature ref → `deploy-homelab.yml` with that tag). → design § 6;
  `merge-order.md:140`.
- **D-62 — user-ruled**, verbatim: "Page on log lines (Recommended)". Dead-dispatch and data-stage pages
  fire on ERROR/WARN log lines (`evaluation dispatch dead`, `data stage: user left out of snapshot` — both
  new literals, as no line is logged at those points today); counters stay for dashboards. → design § 7.

### Reviewer spec fixes (twenty-third pass) — resolutions

These are the reviewer's objections, relayed by the coordinator; none is a user ruling.

| # | Reviewer item | Resolution |
|---|---|---|
| 1 | failed down | never `force 32`; `force 34` → fix → `goto 33`; down has no `COMMIT`/`CONCURRENTLY`; failing-down test |
| 3 | revert PR hits homelab | `034`-down on both databases, or var off first; re-import covers every old-build stack |
| 6 | CHECK names | every `034` CHECK named; down restores 033's with explicit names |
| 7 | evaluation-late after teardown | stated, not suppressed (justified) |
| 8 | DO staging at merge | must be up; a later `staging-up` with `latest-dev` is a 381 deploy → window + precondition |
| 9 | rehearsal / alerts / old rule | rehearsal = exact recovery steps (`064` stays applied); homelab alerts stop at the soak; hold DO staging teardowns during the soak |
| 10 | job states | `ready`, `running`, `waiting` |

## Gate round 24 — twenty-fourth independent design-adversary (2026-12-01)

§ 8 is fully signed; no item below changes a § 8 row.

### User ruling recorded

- **D-63 — user-ruled, extends D-61**, verbatim: "Freeze migrations from soak start (Recommended)". From
  soak start until the 381 merge, no PR adding analysis, config or notify migrations merges into
  `main-dev` (the soak applies `034`/`064`/`006` to homelab before `main-dev` reserves those numbers);
  other PRs may merge until D-61's full freeze; a change to 381's own migrations after the soak means a
  re-soak. → design § 6, § 11; `merge-order.md:140`.

### Reviewer spec fixes (twenty-fourth pass) — resolutions

These are the reviewer's objections, relayed by the coordinator; none is a user ruling.

| # | Reviewer item | Resolution |
|---|---|---|
| 1 | revert PR blocked by CI | removed; DO staging: `034`-down then console rollback (main-dev frozen until the forward fix); homelab: `034`-down then the recorded pre-381 tag; dirty DB stops PRE_DEPLOY and auto-rollback |
| 3 | freeze breach | checklist (i)–(iv) in § 6; § 11 line |
| 4 | TSV producer paths | data-stage line → `data_stage.py`; dead-dispatch line → `evaluation_ensure.py`; watch keeps two |
| 5 | dead-dispatch marker | `evaluation_runs.dispatch_dead_at`, claimed with `UPDATE … RETURNING`; 034 lists and `real_pg` test |
| 6 | AC-37 / AC-28 | log literals asserted once; AC-28's first dead job is epoch `S` |
| 7 | event-driven rule shape | `count_over_time(… [10m]) > 0`, `for: 0m`, `noDataState: OK`, no host scope (binding) |
| 8 | failing-down injection | a view blocking the `eval_session` drop; `force 34` → `goto 33`; `force 32` never used |
| 9 | soak build theme; `\d` scope | `ui_theme: staging`; `\d` on both live databases |

## Gate round 25 — twenty-fifth independent design-adversary (2026-12-01) and approval

The review converged: five consecutive passes (21–25) raised no design-level finding; the
twenty-fifth pass's eight findings are runbook/spec obligations. § 8 is fully signed; no item below
changes a § 8 row.

### User rulings recorded

- **D-64 — user-ruled (design approval)**, verbatim: "Approve, with rev 26 (Recommended)". The design
  is approved conditional on rev 26; the twenty-fifth pass's eight findings are binding `/sdd-spec`
  obligations (design § 9).
- **D-65 — user-ruled**, verbatim: "At-least-once, skip system (Recommended)". AC-37's WARN is logged
  before the `data_stage_users` commit (at-least-once; a retry may repeat it); the `SYSTEM_IDENTITY` row
  does not page. → design § 7; AC-37.

### Reviewer obligations (twenty-fifth pass) — resolutions

These are the reviewer's findings, relayed by the coordinator; none is a user ruling.

| # | Reviewer item | Resolution |
|---|---|---|
| 1 | DO staging recovery route | split (A) never ACTIVE → `034`-down only; (B) ACTIVE → down, console rollback, commit; `/sdd-spec` confirms DO behaviour |
| 2 | pre-merge dry run | `034` up/down in `BEGIN … ROLLBACK` on DO staging; § 11 no CI-legal fix after merge |
| 3 | `sync-main-to-maindev.yml` back door | no push to `main` (Dependabot off) or disable the workflow; locks cover PAT pushes |
| 4 | soak baseline | `db-migrate.sh version` equals `main-dev` maxima; version confirmed before every down; numbers re-derived at `/sdd-spec` |
| 5 | duplicate entry alerts from an old build | § 11 residual |
| 6 | backoff counter `d` | consecutive dead dispatch jobs, initial or continuation |
| 7 | AC-37 | D-65 |
| 8 | re-soak order; feature branch | rebuild first, downs last before the redeploy; keep the branch until the merge |
| nit | truth table | rows 4 and 6 fold `caught_up` |

## Precursor amendments (385 D-16…D-29) — 2026-12-02

User rulings taken at the precursor 385's design gate (`origin/feature/eval-parity-opportunities`,
`docs/roadmap/features/385-eval-parity-opportunities/debate.md`), mirrored onto 381 as a recorded
amendment. Under 381 D-19 (§§ 2 and 4.2 are binding inputs to the precursor; a deviation reopens 381
§ 2), these rulings **re-opened and closed 381 § 2** (and amend § 4.2). 381's status stays
design-approved (D-64). Texts are verbatim from 385 design.md's Appendix.

| 385 D-row | User ruling (verbatim choice) | 381 effect |
|---|---|---|
| D-16 | "not_comparable{stale}, in ratio (Recommended)" | superseded by D-28; not applied |
| D-17 | "Round-robin to 100 (Recommended)" | § 2.2 sample (stratified round-robin; definition/inputs buckets) |
| D-18 | "Sign as listed (Recommended)" | C-16 sign-offs signed 2026-12-02: `symbol-data-stage.feature` `:37` `@AC-3` PRESERVE (+ EXTEND 385 AC-3/AC-4), `:325` `@AC-44` PRESERVE + EXTEND (385 AC-3/AC-4), `:304` `@AC-41` PRESERVE, `:439` `@AC-62` EXTEND (385 AC-10/AC-11); § 2.1 CHANGE labels corrected (labels only) and § 8 rows marked signed |
| D-19 | "Reuse existing (Recommended)" | no new key (snapshot under `pipeline.data_stage_enabled`, parity jobs under `pipeline.evaluation_enabled`); no 381 text change |
| D-20 | "string YYYY-MM-DD (Recommended)" | `Opportunity.session_date = 26` is a string; no 381 text change |
| D-21 | "counts flag + documented SQL (Recommended)" | § 2.4 gate evaluated by 385 AC-13 (per-row `counts` + streak query); AC-13 reservation note |
| D-22 | "Projection bucket + 0/0 muted (Recommended)" | (a) § 2.3 `paired_with_marker`; (b) § 4.2 rule 3 |
| D-23 | "Blend-specific coverage (Recommended)" | superseded by D-27 (its blend coverage kept without `¬denied`) |
| D-24 | "Stored-only + redraw on failure (Recommended)" | § 2.2 bars |
| D-25 | "Per-user stale + carried bucket (Recommended)" | superseded by D-28; not applied |
| D-26 | "Stamp T_full in legacy (Recommended)" | superseded by D-28; not applied |
| D-27 | "Filter on pre-deny coverage (Recommended)" | § 4.2 rule 1 (pre-deny coverage, blend coverage) |
| D-28 | "Compute legacy at close (Recommended)" | § 2.1 job split; § 2.3 legacy compute at close; job names in § 3/§ 5 |
| D-29 | "All outside the ratio (Recommended)" | § 2.3 drift buckets outside the ratio; denominator; AC-2 wording |

Also mirrored (385 design fixes, same appendix): § 4.2 rule 4 (rev-3 fix 13), rule 6 (rev-3 fix 12),
rule 7 (third-pass fix 3).

## Round 4 — rev 3 (inline)

- O-30 (inline): the action rule can turn an expired-signal row into `ENTER` where legacy dropped it.
  → kept as the signed G4 CHANGE; the comparator counts it under `changed{action}`.
- O-31 (inline): blend alerts under `live_coverage` are always suppressed (blend → `not_covered`). →
  surfaced as the blend-alerts decision with the 368-scope alternative.
- No other new objection.
