# Context: eval-parity-opportunities

**Feature**: `docs/roadmap/features/385-eval-parity-opportunities/feature.md`
**Product Spec**: `docs/roadmap/features/385-eval-parity-opportunities/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/385-eval-parity-opportunities/implementation-spec.md`

---

## Session 2026-12-01 — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from user story.
- Origin: 381 `pipeline-cutover` operator decision P (2026-11-30) — the comparator and opportunity
  builder move to this precursor; 381 is design-approved (rev 26, `ebb88f07` on
  `feature/pipeline-cutover`). 381 design §§ 2 and 4.2 are binding inputs (D-19); a deviation here
  reopens 381 § 2.
- 381's `@AC-13` (the gate evaluation) is this feature's `@AC-13`, kept at the same ID on purpose.
- Gate scope follows 381 D-55: only homelab staging and DO staging exist; no production.
- Known traps surfaced from the ledger: `fails.md:4067` (migration renumbering), `:4114` (parity from
  raw DB form), `:4271-4273` (bounds as invariants).

## Session 2026-12-01 — sdd-review product-spec

- Product spec approved. Status: draft → spec-ready. Tree: feature/eval-parity-opportunities @ 4516ffc3 + review fixes.
- Review run inline by the pipeline fork (no subagents available in a fork): criteria 1–11 ✓ after fixes;
  trading-domain checks skipped (non-trading feature).
- Fixes: DB migration strategy stated (C-07); AC-14 made concrete (ENTER); AC-24 made observable;
  Open Questions marked DEFERRED to `/sdd-design` per the user's 2026-12-01 instruction "Go all the SDD
  pipeline to implement 385" — each is a design-gate ruling (C-16 sign-offs, kill switch, session_date
  type, 10-session window counting, legacy window discriminator).
- Warnings:
  1. `packages/proto` is listed under Affected Services but is a package, not a registry service (C-01, advisory).
  2. Overlap: 330 `fix-live-enrich-ttl-seed` (in-progress) also modifies `xstockstrat-analysis` — coordinate merge order.
  3. Overlap: 381 `pipeline-cutover` (design-approved, on its feature branch) touches the same tables
     (`data_stage_users`, `analysis.opportunities` reads) and takes the analysis migration after this one (381 S-4).
- Proto: `Opportunity` max field today is 25, so field 26 is free on main-dev.
- Recommended design depth: full (proto + schema migration + binding 381 contract).

## Session 2026-12-01 — sdd-design (Phase 0 + Phase 1, rounds 1–2; at the approval gate)

- Phase 0 Recon: wrote recon.md (Tree feature/eval-parity-opportunities@56cfecf2 ⊇ origin/main-dev@8ee1b603;
  services: analysis, packages/proto; reuse: 369 parity-handler shape, `compute_readiness_row`,
  `live_coverage`, `_action_for`, universe block-chunked writes). Discovery and both debate roles ran
  inline in the pipeline fork (no subagents in a fork); the parent runs an independent adversary pass.
- Phase 1: 2 full rounds; debate.md D-1…D-15, R-1…R-5, O-1…O-13. design.md written as a DRAFT at the
  gate (not approved). Status unchanged: spec-ready.
- Open user rulings: Q-1 stale legacy rows (381 § 2.3 binding-input deviation), Q-2 readiness sample
  interpretation (381 § 2.2), Q-3 C-16 classification of 368 rows (381 § 2.1 says CHANGE; promoted
  scenarios test watchlist → PRESERVE + EXTEND), Q-4 the remaining 368 sign-offs (:304 PRESERVE,
  :439 EXTEND), Q-5 kill switch, Q-6 session_date type, Q-7 where the 10-session window is counted.

## Session 2026-12-02 — design gate: user rulings folded (still at the gate, not approved)

- HEAD confirmed `053d83d9` == origin before editing.
- **USER RULINGS** (verbatim, via the coordinator): Q-1 "not_comparable{stale}, in ratio (Recommended)" → D-16;
  Q-2 "Round-robin to 100 (Recommended)" → D-17; Q-3+Q-4 "Sign as listed (Recommended)" → D-18;
  Q-5 "Reuse existing (Recommended)" → D-19; Q-6 "string YYYY-MM-DD (Recommended)" → D-20;
  Q-7 "counts flag + documented SQL (Recommended)" → D-21.
- **C-16 SIGN-OFF, signed 2026-12-02** (`services/xstockstrat-analysis/acceptance/symbol-data-stage.feature`):
  `:37` `@AC-3` PRESERVE; `:325` `@AC-44` PRESERVE; EXTEND with 385 AC-3/AC-4; `:304` `@AC-41` PRESERVE;
  `:439` `@AC-62` EXTEND with 385 AC-10/AC-11. 381 § 2.1's CHANGE labels corrected to PRESERVE + EXTEND
  (labels only).
- **381 binding-input amendment (D-16)**: 381 § 2.3 gains `not_comparable{stale}` (in the 0.8 denominator)
  and the add-up rule gains it; **D-17** is the ruled reading of 381 § 2.2. Exact text in design.md
  Appendix; the coordinator mirrors it onto `feature/pipeline-cutover`.
- **Gate evidence (D-21)**: deploy-hold start/end are recorded in 381's `context.md`; the streak query
  lives in `services/xstockstrat-analysis/docs/evaluation.md`.
- acceptance.feature: AC-25 (stale bucket), AC-26 (round-robin reaches 100 with 2 strata). debate.md:
  D-16…D-21; O-1, O-2, O-3, O-9, O-10, O-11 closed. product-spec Open Questions resolved.
- Status unchanged: spec-ready. Independent adversary pass pending.
