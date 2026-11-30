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
- Author inference recorded as FR-4: only `live_enabled` strategies alert after cutover, so
  `SetStrategyLive` keeps its meaning (369 evaluates every active strategy). The design confirms it.
