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
