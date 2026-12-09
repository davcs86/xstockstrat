# Context: indicators-warm-sandbox-pool

**Feature**: `docs/roadmap/features/386-indicators-warm-sandbox-pool/feature.md`
**Product Spec**: `docs/roadmap/features/386-indicators-warm-sandbox-pool/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/386-indicators-warm-sandbox-pool/implementation-spec.md`

---

## Session 2026-12-09T06:40Z — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from user story.
- Origin: Loki review of 385 parity jobs (2026-12-09). DO opportunity parity `compute_failed`
  (TimeoutError at `PER_USER_COMPUTE_S=300`) in all 5 sessions 12-02..12-08; homelab counts=true on
  12-02, 12-04, 12-07, 12-08 (ratio 0.961-0.973, 0 changed_action).
- Evidence (read-only, Grafana + traces):
  - `indicators_sandbox_duration_seconds` 24h mean: DO 4.59 s, homelab 0.39 s;
    `indicators_sandbox_queue_wait_seconds`: DO 1.72 s, homelab 0.0002 s; ~7.5k vs ~6.5k executions/day.
  - Tempo: DO `indicators` server span of `ExecuteFormula` 5.1-5.6 s (trace
    `4764d3942c2aeed3826bb3141af4734`), some 9.7-10.0 s; homelab 0.40-0.44 s for the same calls.
  - `analysis_pipeline_db_duration_seconds` wait phases < 0.5 ms on DO: the DB pool is NOT the bottleneck
    (the earlier "pool starvation" hypothesis is refuted).
  - DO `.do/app*.yaml`: indicators `basic-s`, analysis `basic-xxs`.
  - Cancellation side effect at 2026-12-09T01:22:27Z: `bounded_txn: rollback failed` / `terminate failed`
    (`app.repositories.read_budget`) and `pipeline reap failed (ConnectionDoesNotExistError)`.
- **USER RULINGS (2026-12-09, verbatim choices):**
  - Split: "Two features (Recommended)" → this is 386; comparator findings are 387.
  - Fix locus: "Warm sandbox pool in indicators (Recommended)" — instance resize and analysis-budget-only
    alternatives rejected.
  - Cancel safety: "Yes, include it (Recommended)" → FR-9.
  - Branches: "feature/<slug> per feature (Recommended)".
  - Depth: "All the sdd pipeline until fixing them".
  - Evidence access: "Also allow DO read-only tools".
- Assumption recorded: single-use warm children (FR-2) is the only reading of "warm pool" compatible with
  INDICATORS-6/7/9 (seccomp loads once per child before the untrusted exec).
