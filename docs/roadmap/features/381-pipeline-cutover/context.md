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
