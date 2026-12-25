# Context: analysis-go-port

**Feature**: `docs/roadmap/features/398-analysis-go-port/feature.md`
**Product Spec**: `docs/roadmap/features/398-analysis-go-port/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/398-analysis-go-port/implementation-spec.md`

---

## Session 2026-12-25 — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from user story.
- **Operator decision (2026-12-25)**: "Keep agent and analysis. Migrate analysis in a future feature,
  file it." Nothing here is scheduled; do not start without the operator.
- Template: feature 393 `ledger-go-port` (golden transcripts, closed difference list, port beside the
  old code, ported-case ledger, measured limit) and feature `ingest-go-port`, the first Python-to-Go port.
- Recon facts from the program survey (static reading, re-verify before design):
  - NumPy is used in `_compute_metrics` only. `pandas`, `sqlalchemy` and `alembic` are declared in
    `pyproject.toml` and never imported by `app/`.
  - The service runs no user code: custom formulas go to indicators over gRPC. It evaluates a small
    JSON rule tree (`app/services/evaluator.py`).
  - Two database pools, no advisory locks; the job graph core is SQL (`app/repositories/pipeline_jobs.py`).
  - 137 test files; 35 use a real PostgreSQL. Many reach private helpers and need rewriting.
