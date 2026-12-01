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
