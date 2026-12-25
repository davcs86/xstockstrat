# Context: ledger-go-port

**Feature**: `docs/roadmap/features/393-ledger-go-port/feature.md`
**Product Spec**: `docs/roadmap/features/393-ledger-go-port/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/393-ledger-go-port/implementation-spec.md`

---

## Standing operator instructions (session 2026-12-25)

- Task as given by the operator: migrate backend services to Go to reduce memory; keep only the
  Python service(s) that need NumPy/scientific/specialized libraries; preserve existing logic; do not
  fix bugs found along the way, report them through the SDD pipeline; "full autonomy for merging".
- Interpretation recorded by the session (stated to the operator, not yet confirmed by them): the
  autonomy grant covers the SDD phase gates (P-04) and merges into `main-dev`; each self-approval is
  logged here as "approved by session under the operator's autonomy grant". Promotion to `main` is
  NOT covered.
- Development branch is the harness-assigned `claude/friendly-newton-lgk1l3` (the session may push
  only there), not `feature/ledger-go-port`.

## Session 2026-12-25T03:00Z — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from user story.
- Measured baseline (sandbox, native processes, OTEL on, idle ~1 min): config 76, ledger 75,
  identity 78, notify 77 MiB (Node 22 locally; images use Node 24); portfolio (Go) 30 MiB.
