# Context: pipeline-cutover

**Feature**: `docs/roadmap/features/381-pipeline-cutover/feature.md`
**Product Spec**: `docs/roadmap/features/381-pipeline-cutover/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/381-pipeline-cutover/implementation-spec.md`

---

## Session 2026-11-30 — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from user story.
- Program feature 4 of 9 (`docs/roadmap/program-job-graph-analysis-pipeline.md`). 367 and 368
  launched; 369 code-completed on `main-dev` and running in shadow on staging; 374, 375, 380 merged.
- Tree: feature/pipeline-cutover ≡ origin/main-dev@c5ebf026.
- **OPERATOR STATEMENTS (2026-11-30, this session):**
  - Production is not running and will not run until the move to homelab is complete. Parity (D-12)
    is judged on staging (homelab + digitalocean). There is one user.
  - The O-1 sandbox re-measure that 369 and 380 tied to 369's production promotion is restated here
    as "before the cutover switch, over a window starting after 380 is deployed on staging" (FR-2).
- Open finding: staging's live loop has produced zero entry/exit transitions in 90 days (no
  `analysis_live_loop_triggers_total` series; ~687k ok pairs/day homelab, ~225k digitalocean). A
  separate read-only investigation runs in parallel and sets the transition baseline (Q4).
- Author inferences, not operator statements: two-phase shape (switch behind flags, retire later);
  UI and agent adapted here; defaults off/legacy after merge. Each is an Open Question (Q1–Q3).
- Paused before `/sdd-review` for operator answers to Q1–Q3 (scope, C-14, activation default).

## Session 2026-11-30 — operator answers and spec update

- **OPERATOR DECISION Q1 (scope): "switch and retire together"** — one change flips to the new path
  and removes the old loops; no fallback after merge, so the merge itself is the gate (FR-1, FR-8).
  Rejected: switch behind flags and retire later.
- **OPERATOR DECISION Q2 (surfaces): "update them in 381"** — `/insights` opportunities and watchlist
  readiness views and the agent's opportunities/readiness tools change here (C-14: `xstockstrat-ui`,
  `xstockstrat-agent`; the `strat-lab` plugin where it encodes a changed tool) (FR-9).
- **OPERATOR DECISION Q3 (defaults): "off until the operator flips"** — delivery off and read source
  `legacy` after merge. Consequence stated in FR-6: with the live loop removed in the same change, no
  alert is sent until delivery is turned on. Operator instruction: confirm the read path still has a
  working source while `read_source` is `legacy` after retirement, else raise it at the design gate.
  Checked: legacy `ListOpportunities` reads the queue built by the retired refresh and read kicks
  (`servicer.py` `ListOpportunities`, `_kick_opportunity_recompute`), and legacy `EvaluateReadiness`
  reads the retired readiness cache and computes on read (`compute_readiness_row`). After retirement
  `legacy` has no working source → routed to the design gate (product spec Open Questions (a)).
- **FINDING (2026-11-30, read-only investigation; a finding, not a decision):** the staging live loop
  is not a valid parity baseline. It fetches bars for every pair (~688k `GetBars`/day on homelab,
  matching `analysis_live_loop_pairs_total{outcome="ok"}`) but issues only ~19k component computes a
  day where ≥ 1.4M are expected; logs show "evaluated 500/1124 pairs in 1.3s"; 3 live strategies ×
  ~375 symbols per host; DINO's bars show an RSI<35 entry around Nov 5–18 that should have fired; no
  `analysis_live_loop_triggers_total` series in 90 days. Root cause not pinned (deployed-vs-source
  difference, or a silent return in the component-compute path). The operator decides separately
  whether to triage it. For 381: the parity baseline is 369's projection against the legacy
  readiness and opportunity rows (which do compute components), about 1,100 pair states per host per
  session in 369's comparable subset; transition parity is not a sign-off criterion while the live
  loop is broken; re-baselining transitions stays an open program item.
- **sdd-review product-spec — PASS WITH WARNINGS (inline; the spec-reviewer and feature-overlap
  subagents could not be spawned from this run, so this review is not independent).** Criteria 1–11
  pass. Fixed before the verdict: the retired-key table gained `path:symbol` readers (criterion 6).
  Warnings: FR-1's `<N>` is a design-gate value (AC-1/AC-2 use N = 10 as the example); C-10(b) field
  parity across the three read RPCs is a design obligation. Trading-domain checks skipped. Overlaps:
  325, 330, 333, 337 (product spec Open Questions); proposed `merge-order.md` rows await operator
  confirmation. Demoted-duplicate check: no match. Tree: feature/pipeline-cutover@570ae8ba + this
  session's edits, origin/main-dev@c5ebf026.
- **sdd-design (full) — Phase 0 + rounds 1–2, stopped at the approval gate.** recon.md, debate.md
  and a draft design.md written. Not independent: the proposer/adversary/scenario-recon agents could
  not be spawned from this run. Recon added `strategy.max_concurrent_entry_backfill` to the retired
  keys and found 369's parity job depends on two tables 381 drops (D-9). Operator decisions pending:
  D-5 (read_source after retirement), D-6 (signal axis), D-7 (fields without a source), D-8 (215
  fundamentals-unavailable alert), D-10 (N, K), blend universe, merge-order rows, and the grouped
  C-16 rows in design.md § 7. Status stays `spec-ready` until approval.
## Session 2026-11-30 — design gate round 1 and rework (rev 2)

- Independent design-adversary on rev 1: **NEEDS WORK (approve-with-changes), no Floor breach**,
  17 objections (debate.md O-11…O-27).
- **OPERATOR DECISION (gate round 1): "rework with all fixes"** — revise design.md with every
  objection, redo the C-16 inventory by behaviour grep, re-run the debate, stop at the gate again;
  a second independent adversary pass follows.
- **OPERATOR DECISION (merge gate): "add an opportunity comparison"** — extend 369's parity (or a
  sibling job) to opportunities; state is not a criterion; gate = readiness parity + opportunity
  parity over consecutive closed sessions per host, K per aspect from measured values, 0 unexplained
  mismatches; verify materializer timing on one session first.
- **OPERATOR DECISION:** D-5, D-6, D-7, D-8 and blend are not taken now; each is re-presented
  individually at the next gate.
- Coordinator: feature 382 `fix-live-loop-evaluates` merges before 381 → `merge-order.md` row added.
- Measured (Loki, session 2026-11-27): readiness compared 0 (digitalocean) / 1 (homelab), candidates
  ~180 / ~405; transitions 728/729 and 674/675 match (state baseline is the broken live loop).
  Opportunity parity cannot be measured until the comparator exists → measurement plan, design § 2.3.
- Rev 2 written: product spec FR-1/FR-4/FR-5/FR-7/FR-9, proto and keys updated; acceptance.feature
  AC-1, AC-2, AC-4, AC-7, AC-9 revised, AC-13…AC-15 added; design.md rev 2; debate.md round 3; recon
  § 7b. Inline rounds again (not independent).
- New decision surfaced: P (how the comparator ships before the window).
## Session 2026-11-30 — design gate round 2 and rework (rev 3)

- Second independent design-adversary on rev 2: NEEDS WORK (approve-with-changes for the direction),
  no Floor breach; resolved #6, #8, #10; #17 not resolved; the rest partial; new N1–N13.
- **OPERATOR DECISION P: "precursor feature"** — the comparator (next-morning readiness + opportunity
  parity) and the projection's opportunity builder ship as a separate small feature merged first;
  order 382 → deployed → precursor → 10-session window → 381; AC-13 moves to it; not storied yet;
  named `eval-parity-opportunities`, recorded as a hard merge-order dependency.
- **OPERATOR DECISION D-5: "retire `projection.read_source`"** — reads from the projection from merge;
  "off until I flip" lives entirely on the delivery switch; a missing row is not-evaluated (C-16
  CHANGE). Product spec Q3 and FR-7 fixed.
- **OPERATOR DECISION D-6: "drop the signal axis"** (composite_score, symbol_score) until program
  feature 6, retire their keys; **keep `signal_confidence`** via one bounded `QuerySignals` read per
  `ListOpportunities` call — no sizing regression on `wire-signal-confidence-to-position-sizing`.
- **OPERATOR DECISION R-4 reopened** — after 382 is deployed, 369's transition comparison is reported
  alongside the gate as supporting evidence, not a criterion.
- Still open for the next gate: D-7, D-8, blend (alerts vs reads), D-10, merge order 325/337/333,
  C-16 groups.
- Checked for the blend decision: the read-side blend filter is not DB-derivable from the data
  stage's stored tables (no fundsignal-source membership, no per-symbol fundamentals availability).
- Rev 3 written: spec FR-1/FR-5/FR-6/FR-7/FR-8/FR-9, proto, keys, DB, Q3; acceptance AC-2, AC-7, AC-9
  revised, AC-13 moved, AC-16–AC-18 added; design.md rev 3; debate.md rounds 2 (gate) and 4.
## Session 2026-11-30 — design gate round 3 and rework (rev 4)

- Third independent design-adversary on rev 3: NEEDS WORK, no Floor breach; resolved N6, N7, N8,
  N13, #6, #11, #14, #17; partial N1–N5, N9–N12.
- **OPERATOR DECISION: "rework + 4th adversary pass"** — fold in every fix, stop at the gate, do not
  mark approved.
- **OPERATOR DECISIONS recorded as D-14…D-19** (debate.md, quoted there): D-7 A keep the quote
  overlay (330 before 381); D-8 A edge-triggered fundamentals-unavailable kind, one re-alert after a
  gap accepted; blend alerts suppressed until program feature 6 (signed CHANGE); blend reads filtered
  in memory from the one `QuerySignals` page; D-10 stratified ~100-pair readiness sample, opportunity
  denominator without markers/sentinels, projection-only rows outside the ratio, coverage scoped to
  live-enabled strategies, N = 10; 381 §§ 2 and 4.2 binding on the precursor.
- Merge order recorded: 325, 337, 330 before 381; 333 rescoped; a window deploy hold.
- 382's approved design read at `origin/feature/fix-live-loop-evaluates@07abcc36`
  (`call_timeout_s`, `_LIVE_CALL_TIMEOUT_S`, `pairs{unreadable,timeout}`); retired with the live loop.
- Rev 4 written: design.md, spec FR-1/FR-4/FR-7 and Q list, acceptance AC-2 and AC-18 revised,
  AC-19…AC-21 added, debate.md gate round 3. Inline again; a 4th independent pass follows.
## Session 2026-11-30 — design gate round 4 and rework (rev 5)

- Fourth independent design-adversary on rev 4: approve-with-changes, no Floor breach; resolved #5,
  #7, #9, N1, N2, N10 (nits), N11; partial #1, #2, #3, #4, #8, #10; #6 not verifiable.
- **OPERATOR DECISION: "fix 6 + 5th adversary pass"** — stop at the gate, not approved.
- **OPERATOR DECISION D-20: "sign a CHANGE, drop them"** (unattributed rows).
- **OPERATOR DECISION D-21: "alert on it"** (kill switches).
- Rev 5: design.md self-contained (G1–G12 + G4b inlined with suite:line verdicts; keys, migrations,
  surfaces inlined); sampler option (a); lease fencing and dead-dispatch recovery; staleness from
  `GetLastClosedSession`; signal drain within one deadline (reopens the one-page bound); AC-9 and
  AC-20 amended, AC-22 and AC-23 added; spec FR-7 updated.
- Open for the orchestrator: S-1…S-5 (fourth-pass spec obligations) were not relayed to this run;
  design.md § 9 records them as obligations to copy in before `/sdd-spec`.
## Spec obligations S-1…S-5 (fourth independent adversary pass, relayed verbatim 2026-11-30)

- S-1: The 382 retirement list misses `_LIVE_MD_TIMEOUT_S`, `_LIVE_EMIT_TIMEOUT_S`, `_COOLDOWN_WRITE_BUDGET_S` and the cooldown `budget_s` argument, `_PAIR_COMPUTE_DEADLINE_S`, `ClosedBarCutoff`, `for_owner`/`GetFormula` timeout handling and `drain_failures{source="calendar"}` (382 design.md:113-117 "Items 381 Must Retire"); also 382's once-per-session evaluation memo.
- S-2: AC gaps (C-15): D-15 fundamentals_unavailable edge trigger and gap re-alert; dispatch reclaim and dead recovery; kill-switch behaviour; projection-only buckets.
- S-3: The heal bucket must also exclude a full recompute after New York midnight (window).
- S-4: The precursor's migration takes the next analysis number, so 381's "034" is re-derived (C-07).
- S-5: Freeze scope: key the freeze on the analysis image digest (shared inputs like packages/proto/gen/python change the image); limit "analysis config write" to global rows (a per-user override does not restart the window); the hold mechanism must be a CI or deploy-job change, since .do/app.dev.yaml deploys images.

- Author inference recorded as FR-4: only `live_enabled` strategies alert after cutover, so
  `SetStrategyLive` keeps its meaning (369 evaluates every active strategy). The design confirms it.

## Session 2026-11-30 — design gate round 5 and rework (rev 6)

- Fifth independent design-adversary on rev 5: approve-with-changes, no Floor breach.
- **OPERATOR DECISION: "FIX + 6TH ADVERSARY PASS"** — stop at the gate, not approved.
- **OPERATOR DECISION D-22: "SIGNAL READ: SNAPSHOT AT EVALUATION"** — per-session best-signal snapshot
  written by 368's universe job (owned by the precursor); zero ingest calls on read; truncation fails
  open for blend membership, marked and counted. Rev 5's 50-page read-path drain withdrawn.
- **OPERATOR DECISION D-23: "DUPLICATES: ADD AN IDEMPOTENCY KEY TO EmitAlert"** — field 10, notify
  migration `006_alert_idempotency`, dedup before stream/history/push/fan-out; notify added to affected
  services, reviewers, C-14/C-16 scope.
- Rev 6: ungated `JobGraph.watches` (kill switch + staleness with the worker off); covered requires a
  snapshot signal for non-held pairs; time-bounded recovery with continuation epoch `S~c<n>`; parity
  removed from the ensure window; sampler scoped and semaphored; absolute floor ≥ 50; § 8 additions incl.
  G13 notify; AC-9/AC-17/AC-20 amended, AC-24…AC-27 added; spec FR-7, affected services, proto and DB
  sections updated. Precursor now also owns `analysis.data_stage_signals` and `Opportunity` field 27.

## Session 2026-11-30 — design gate round 6 and rework (rev 7)

- Container restarted; worktree re-checked at `fc063b19`, deps present.
- Sixth independent design-adversary on rev 6: approve-with-changes, no Floor breach.
- **OPERATOR DECISION: "FIX + 7TH ADVERSARY PASS"** — stop at the gate, not approved.
- **OPERATOR DECISION D-24: "368 @AC-3: SOFT TRUNCATION, SIGN CHANGE"** (signals sources only; precursor).
- **OPERATOR DECISION D-25: "THESIS: KEEP IT IN THE SNAPSHOT"** (`best_headline`).
- Rev 7: dispatcher coverage back to `live_coverage` unchanged; snapshot from own + system rows;
  368 failure-model changes bound on the precursor; continuation backoff and once-per-session page;
  dispatch-only epoch parser; 382 symbols (PR #1663 branch) added to § 5; AC-17/20/25/26 restated,
  AC-28/29 added; spec-level items in design § 9.

## Session 2026-12-01 — design gate round 7 and rework (rev 8)

- Container restarted; worktree re-checked at `c9002c1a`, deps present; merged `origin/main-dev`
  (382 merged as `c850cca2`) into the branch.
- Seventh independent design-adversary on rev 7: approve-with-changes, no Floor breach.
- **OPERATOR DECISION: "FOLD IN + 8TH ADVERSARY PASS"** — stop at the gate, not approved.
- **OPERATOR DECISION D-26: "BOUND AND HELD FROM THE SESSION SNAPSHOT"** (binding precursor input).
- Rev 8: bindings table + held from `data_stage_universe`; N2–N9 folded; `StrategyEvaluator`
  `call_timeout_s` kept and wired into 369's evaluator (author decision, reason in design § 5);
  max-conviction thesis headline accepted as a CHANGE (author decision, § 4.2 step 4); § 5 re-checked
  against merged 382; AC-9 amended, AC-30 added.

## Session 2026-12-01 — design gate round 8 and rework (rev 9)

- Container restarted; worktree re-checked at `1f1c63ba`, deps present.
- Eighth independent design-adversary on rev 8: approve-with-changes, no Floor breach.
- **OPERATOR DECISION: "FOLD IN + 9TH ADVERSARY PASS"** — stop at the gate, not approved.
- **OPERATOR DECISIONS D-27 (non-live bindings), D-28 (dispatcher watchlist from the snapshot), D-29
  (delete `call_timeout_s`, reversing rev 8), D-30 (missed snapshot → latest snapshotted session).**
- Rev 9: bindings dedupe binding on the precursor; one "latest" boundary in FR-5/AC-7; § 8 rows for the
  382 suite and `symbol-data-stage`; orphaned-`sending` sweep; author decision to keep a completed
  system drain on budget timeout; AC-31…AC-33 added.

## Session 2026-12-01 — design gate round 9 and rework (rev 10)

- Container restarted; worktree re-checked at `bba75db3`, deps present.
- Ninth independent design-adversary on rev 9: NEEDS WORK (narrow), no Floor breach; budget-timeout
  decision endorsed.
- **OPERATOR DECISION: "APPLY + 10TH ADVERSARY PASS"** — stop at the gate, not approved.
- **OPERATOR DECISIONS D-31 (read session = done session, per-pair fallback) and D-32 (re-alert
  caught-up transitions; reopens 369's insert rule and FR-5's older-bar suppression)** — in both the
  operator chose the reviewer's alternative, which the reviewer recommended against (quoted verbatim in
  debate.md; R-5 and R-6 locked).
- Rev 10: text fixes 1–7; D-32 writer change scoped to 381; AC-32 restated, AC-34…AC-37 added;
  merge-order.md row for 381←382 repointed at design § 5.

## Session 2026-12-01 — design gate round 10 and rework (rev 11)

- Container restarted; worktree re-checked at `b6744474`, deps present.
- Tenth independent design-adversary on rev 10: NEEDS WORK (narrow), no Floor breach.
- **OPERATOR DECISION: "REV 11 + 11TH PASS"** — stop at the gate, not approved.
- **OPERATOR DECISIONS D-33 (same fallback for readiness) and D-34 (caught-up only on net state
  change).**
- Rev 11: debate attribution corrected (R-5, R-6); fallback predicate rewritten; caught-up limited to
  evaluation gaps, net change and no denied entry; `eval_session NOT NULL` as the dispatch session key;
  comparator fallback bucket on both sides; § 8 369 outbox rows; AC-34 restated; AC-38, AC-39 added.

## Session 2026-12-01 — design gate round 11 and rework (rev 12)

- Worktree re-checked at `304a5206`, deps present.
- Eleventh independent design-adversary on rev 11: NEEDS WORK (narrow), no Floor breach.
- **OPERATOR DECISION: "REV 12 + FULL 12TH PASS"** — stop at the gate, not approved.
- **OPERATOR DECISIONS D-35 (deactivation windows count as gaps) and D-36 (suppress the orphan exit).**
- Rev 12: D-32 gap predicate on retained data with an unknown → no-alert bound; readiness keeps the
  newest-row base (fallback only from `deferred`); full 369 suite inventory in § 8 G10; § 9 (a)–(f);
  `SymbolReadiness.as_of_session` field 8; AC-38 extended; AC-41, AC-42 added.

## Session 2026-12-01 — design gate round 12 and rework (rev 13)

- Container restarted; worktree re-checked at `8d8e4e9d`, deps present.
- Twelfth (full) independent design-adversary on rev 12: NEEDS WORK (very narrow), no Floor breach;
  § 8 ready for sign-off excluding precursor-gated rows.
- **OPERATOR DECISION: "REV 13 + 13TH FULL PASS FIRST"** — stop at the gate, not approved.
- **OPERATOR ACKNOWLEDGMENT D-33 (amended)**: "readiness keeps 369's newest-row base with no S cap and
  falls back only when that newest row is `deferred` (anchor: the newest row's bar_date, bound max(30,
  retention_days)); Decide also falls back when the S row is absent; Decide and Watchlist can differ by
  one session in the evening; @AC-54 the only CHANGE, @AC-25/51/52/53/69 PRESERVE."
- **OPERATOR DECISION D-37: "MARK EVERY WITHHELD NET ENTRY"** (generalises D-36).
- Rev 13: state-based orphan mark (binding); FR-5/FR-7 restated; § 8 S7 nits; § 9 S1–S6, S8; AC-41
  extended.

## Session 2026-12-01 — design gate round 13 and rework (rev 14)

- Worktree re-checked at `6c06f507`, deps present.
- Thirteenth (full) independent design-adversary on rev 13: NEEDS WORK (very narrow), no Floor breach;
  race/ordering check clean.
- **OPERATOR DECISION: "REV 14 + 14TH FULL PASS"** — stop at the gate, not approved.
- **OPERATOR DECISIONS D-38 (orphan mark rule, reviewer's corrected rule, binding) and D-39 (drop the
  "with a bar" clause, against the reviewer's recommendation; R-7).**
- Rev 14: § 3 orphan rule rewritten; gap predicate without "with a bar"; G4 D-32 row, § 11, § 5 034
  list, FR-5 restated; one-writer test obligation; AC-45, AC-46, AC-47 added (variants of AC-41, AC-43, AC-42; separate IDs keep tags unique).

## Session 2026-12-01 — design gate round 14 and rework (rev 15)

- HEAD confirmed equal to `origin/feature/pipeline-cutover` at `4837df2a` (rev 14) before editing.
- **USER RULING D-40 (amends D-38)**, verbatim: "Mark it, amend D-38 (Recommended)" — a D-own entry on
  a replayed fold is a withheld entry: suppressed and the pair marked, so its first exit is suppressed.
- Rev 15: D-38 restated as a state function with a 17-row truth-table test plan; fourteenth-pass
  reviewer objections 2–6 and suggestions S-a…S-c applied (debate.md, attributed to the reviewer); AC-36
  asserts the mark; AC-48 added. Status unchanged: at the design gate, not approved.

## Session 2026-12-01 — design gate round 15 and rework (rev 16)

- HEAD confirmed equal to `origin/feature/pipeline-cutover` at `1eb1e728` (rev 15) before editing.
- **USER RULING D-41**, verbatim: "Record as residual (Recommended)" — pre-034 state is unmarked; the
  first exit after the delivery flip for shadow-period in-position pairs is delivered; the homelab
  034 down → up rehearsal drops marks (same residual); no backfill.
- **USER RULING D-42**, verbatim: "Outbox column in 034 (Recommended)" — `state_source` on the outbox;
  the dispatcher's `replayed` check reads only the outbox.
- Rev 16: fifteenth-pass reviewer spec fixes S-1…S-8 applied (attributed to the reviewer in
  debate.md). Status unchanged: at the design gate, not approved.

## Session 2026-12-01 — § 8 sign-off (C-16) and design-gate hold

- **USER SIGN-OFF (C-16)**, verbatim: "Sign §8 as written (Recommended)" — § 8 groups G1–G10 signed as
  written at rev 16 (`406b4380`), excluding the precursor-gated rows (open until
  `eval-parity-opportunities` is designed). Includes the G4 D-32 row and its accepted residuals: D-41
  (pre-034 in-position pairs' first exit after the flip is delivered), the § 6 homelab `034`
  down → up rehearsal dropping all marks, and dispatch-time / merge-to-flip orphan exits (§ 11).
- **USER RULING on approval**, verbatim: "16th full pass first" — design approval deferred until a
  sixteenth independent adversary pass on rev 16. Status unchanged: at the design gate.

## Session 2026-12-01 — design gate round 16 and rework (rev 17)

- HEAD confirmed equal to `origin/feature/pipeline-cutover` at `efe284c1` (rev 16 + the coordinator's
  § 8 sign-off note) before editing.
- **USER RULINGS**, verbatim: D-43 "Deploy-timing rule (Recommended)"; D-44 "Entries only
  (Recommended)"; D-45 "Add a counter (Recommended)".
- Rev 17: sixteenth-pass reviewer spec fixes 1, 4, 5, 6, 8, 9 and the `mark_before` note applied
  (attributed in debate.md). No § 8 classification changed. Status unchanged: at the design gate, not
  approved.

## Session 2026-12-01 — design gate round 17 and rework (rev 18)

- HEAD confirmed equal to `origin/feature/pipeline-cutover` at `78a7ba58` (rev 17) before editing.
- **USER RULINGS**, verbatim: D-46 "Delivered-position table (Recommended)" (amends D-45; reopen
  accepted on new evidence); D-47 "§6 recovery step (Recommended)".
- Rev 18: seventeenth-pass reviewer spec fixes 3, 5, 6, 7, 8 applied (attributed in debate.md);
  `merge-order.md` deploy-precondition row added. **Open item**: homelab old-container overlap during
  `db-migrator` is governed by homelab-edge's deploy runbook (not in this repo) — confirm there. No § 8
  classification changed. Status unchanged: at the design gate, not approved.

## Session 2026-12-01 — design gate round 18 and rework (rev 19)

- HEAD confirmed equal to `origin/feature/pipeline-cutover` at `e46faa2f` (rev 18) before editing.
- **USER RULINGS**, verbatim: D-48 "Rename, not drop (Recommended)"; D-49 "Widen D-47 (Recommended)";
  D-50 "Window + bounded query (Recommended)".
- Rev 19: eighteenth-pass reviewer spec fixes 4–8 and the dangling fragment applied (attributed in
  debate.md); `docs/patterns/database.md` gains a pointer to the recorded `034` exception. The rev 18
  homelab open item is folded into § 6 as a rollout check (D-49). No § 8 classification changed. Status
  unchanged: at the design gate, not approved.

## Session 2026-12-01 — design gate round 19 and rework (rev 20)

- HEAD confirmed equal to `origin/feature/pipeline-cutover` at `5fdd1431` (rev 19) before editing.
- **USER RULINGS**, verbatim: D-51 "Add rows, retire mute (Recommended)"; D-52 "Pre-flip only
  (Recommended)".
- **§ 8 amendment**: two G9 rows added (`P:769`, `P:723`, both CHANGE) — **pending operator sign-off**
  (the coordinator collects it). No existing § 8 row changed.
- Rev 20: nineteenth-pass reviewer spec fixes 2, 3, 4, 6–11 applied (attributed in debate.md);
  `merge-order.md` precondition row rewritten to D-50. Status unchanged: at the design gate, not
  approved.

## Session 2026-12-01 — design gate round 20 and rework (rev 21)

- HEAD confirmed equal to `origin/feature/pipeline-cutover` at `bbb5ecee` (rev 20) before editing.
- **USER RULINGS**, verbatim: D-53 "first_enabled_at column (Recommended)" (reopens D-52's predicate
  only); D-54 "381 scopes it (Recommended)".
- **USER § 8 SIGN-OFF (C-16)**, verbatim: "Sign both (Recommended)" — G9 rows `P:769` and `P:723`
  (added rev 20, D-51) signed 2026-12-01. § 8 is fully signed; no other row changed.
- Rev 21: twentieth-pass reviewer spec fixes 2, 3, 5–10 applied (attributed in debate.md);
  `merge-order.md` gains the 333 scope note and the per-gate re-run. Status unchanged: at the design
  gate, not approved.

## Session 2026-12-01 — design gate round 21 and rework (rev 22)

- HEAD confirmed equal to `origin/feature/pipeline-cutover` at `54324c5e` (rev 21) before editing.
- **USER RULINGS**, verbatim: D-55 "There's no DO or Homelab production. Leave it out."; D-56 "One uid,
  zero-filled stacks (Recommended)"; D-57 "Never (Recommended)".
- Rev 22: production removed from § 6/§ 9/§ 11 and `merge-order.md` (follow-up recorded for a future
  production environment); twenty-first-pass reviewer spec fixes 1, 4–7 applied (attributed in
  debate.md). No § 8 row changed. Status unchanged: at the design gate, not approved.

## Session 2026-12-01 — design gate round 22 and rework (rev 23)

- HEAD confirmed equal to `origin/feature/pipeline-cutover` at `e29fbbbb` (rev 22) before editing.
- **USER RULINGS**, verbatim: D-58 "Drop DO staging from the rule" (amends D-56); D-59 "Forbidden-list
  entry (Recommended)".
- Rev 23: twenty-second-pass reviewer spec fixes 3–7 applied (attributed in debate.md). No § 8 row
  changed. Open: the generated CHECK names and the Loki `vector`/`label_replace`/`or` support are
  verified at `/sdd-spec`. Status unchanged: at the design gate, not approved.

## Session 2026-12-01 — design gate round 23 and rework (rev 24)

- HEAD confirmed equal to `origin/feature/pipeline-cutover` at `a8cb4cee` (rev 23) before editing.
- **USER RULINGS**, verbatim: D-60 "Keep the grouped form, with a fallback" (reopens D-56's mechanism,
  keeps it); D-61 "Freeze main-dev merges"; D-62 "Page on log lines (Recommended)".
- Rev 24: twenty-third-pass reviewer spec fixes 1, 3, 6–10 applied (attributed in debate.md). No § 8
  row changed. Open (carried to `/sdd-spec`): the stall-rule form (grouped vs D-60 fallback) is chosen
  by the live Loki check; 033's generated CHECK names confirmed with `\d`. Status unchanged: at the
  design gate, not approved.

## Session 2026-12-01 — design gate round 24 and rework (rev 25)

- HEAD confirmed equal to `origin/feature/pipeline-cutover` at `b24f7931` (rev 24) before editing.
- **USER RULING**, verbatim: D-63 "Freeze migrations from soak start (Recommended)" (extends D-61).
- Rev 25: twenty-fourth-pass reviewer spec fixes 1, 3–9 applied (attributed in debate.md); the revert-PR
  recovery route is removed. No § 8 row changed. Open (carried to `/sdd-spec`): stall-rule form (D-60),
  the event-rule exprs, 033's CHECK names on both live databases. Status unchanged: at the design gate,
  not approved.

## Session 2026-12-01 — design gate round 25: approved with rev 26

- HEAD confirmed equal to `origin/feature/pipeline-cutover` at `9ec216be` (rev 25) before editing.
- **USER RULING D-64 (design approval)**, verbatim: "Approve, with rev 26 (Recommended)" — the
  twenty-fifth pass's eight findings are binding `/sdd-spec` obligations; the review converged (passes
  21–25, no design-level finding).
- **USER RULING D-65**, verbatim: "At-least-once, skip system (Recommended)".
- Rev 26: obligations 1–8 and the truth-table nit applied (attributed in debate.md); ledger entries
  appended (`fails.md`, `insights.md`). `status.md` / `feature.md` untouched pending the coordinator's
  diff verification and completion step.

## Session 2026-12-01 — sdd-design completion

- Phase 0 Recon: wrote recon.md (services: analysis, config, notify, ui, agent, packages/otel,
  packages/proto; key reuse: 369's projection tables and job graph, 368's data-stage snapshot).
- Phase 1 Grilling: full mode, 25 independent adversary gate passes over revs 1–26.
- Chosen approach: one change switches alerts and reads to the 369 projection (dispatcher with lease
  fencing, `EmitAlert` idempotency key, session snapshot reads, caught-up alerts with an orphan-exit
  mark) and retires the live loop and compute loops, gated by the precursor's parity window and a
  pre-flip-only `034`-down recovery.
- Rejected: two-phase switch-then-retire (R-1), process-local enable timestamp (R-2), legacy
  compute-on-read for readiness (R-3), live-loop transition parity as the criterion (R-4), one session
  per page (R-5), signing lost caught-up transitions (R-6), the "with a bar" gap clause (R-7).
- Constitution rules touched: C-05, C-07, C-09, C-10(b), C-11, C-14, C-15, C-16, C-18, F-01, F-08,
  P-03, P-05, P-06. Floor breaches: none.
- § 8 fully signed (rev 16, plus the two G9 rows signed at rev 21).
- Open `/sdd-spec` obligations: the D-64 list (design § 9: DO staging recovery routes and DO
  pin/commit/PRE_DEPLOY behaviour; pre-merge `BEGIN … ROLLBACK` dry run; `sync-main-to-maindev.yml`
  back door; soak baseline version check; duplicate-entry residual; backoff counter `d`; AC-37
  at-least-once logging; re-soak ordering and keeping the feature branch); the live Loki check that
  picks the stall-rule form (D-60); 033's CHECK names on both live databases; re-derivation of every
  migration number (`034`/`33`/`34`/`064`/`006`, S-4).
- Status: spec-ready → design-approved.

## Session 2026-12-02 — precursor amendments mirrored (rev 27)

- HEAD confirmed equal to `origin/feature/pipeline-cutover` at `ebb88f07` before editing.
- Mirrored the user rulings taken at 385's design gate (385 D-16…D-29; D-16/D-25/D-26 superseded by
  D-28) onto 381 §§ 2.1–2.4 and 4.2, verbatim from 385 design.md's Appendix. Under 381 D-19 they
  re-opened and closed 381 § 2. Status stays design-approved (D-64).
- **C-16 sign-off (385 D-18, signed 2026-12-02)**, verbatim "Sign as listed (Recommended)":
  `symbol-data-stage.feature` `:37` `@AC-3` PRESERVE (+ EXTEND), `:325` `@AC-44` PRESERVE + EXTEND
  (385 AC-3/AC-4), `:304` `@AC-41` PRESERVE, `:439` `@AC-62` EXTEND (385 AC-10/AC-11). 381 § 2.1
  labels corrected (labels only); § 8 precursor-gated rows marked signed.
- Consistency fixes where 381 text directly referenced the replaced text: AC-2's denominator wording;
  the AC-13 reservation note (385 AC-13 is the gate evaluation); FR-1's readiness/opportunity parity bullets in product-spec.md; § 2.4 gate evaluation note; the
  parity job names in § 3 (window query), § 5 (deletion list, `034` cleanup); `merge-order.md` 381←385
  row. Nothing else re-derived.

## Session 2026-12-09 — precursor amendment mirrored (rev 28)

- HEAD confirmed equal to `origin/feature/pipeline-cutover` at `fdeef889` before editing.
- Mirrored precursor 387's (`eval-parity-comparator-alignment`) approved design onto 381 §§ 2.2–2.4,
  verbatim from 387 design.md's Appendix (387 FR-8 / AC-10), under the D-19 binding-input rule. This covers
  `PARITY_TOLERANCE` = relative 1e-8 (conviction, threshold, lhs_value), the readiness
  `not_comparable{bar}` bucket with per-series input identity and compare-first, the cap property
  (a session that counts under 385 counts under 387), the always-emitted report-only keys, the coverage
  rule for bar-only strategies and fn kinds, and the soak triggers T1–T4. Status stays design-approved.
- No migration, proto or config change; the 381 migration numbering (034/035) is unaffected (387 R-4).
