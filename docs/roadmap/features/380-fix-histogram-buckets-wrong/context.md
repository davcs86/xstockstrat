# Context Log: fix-histogram-buckets-wrong

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-30 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-11-30-histogram-buckets-wrong-for-seconds-unit-metrics-defect.md` (Issues disabled): histogram buckets wrong for seconds-unit metrics
- Severity: SEV-3
- Routed to SDD path (Track C)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenario), context.md
- Affected services (from report): xstockstrat-indicators, xstockstrat-analysis, xstockstrat-ingest, xstockstrat-marketdata, xstockstrat-identity
- Root cause hypothesis: seconds-unit instruments created without `buckets`, so the SDK's ms-scale default boundaries apply; `analysis.pipeline.db.duration` is the in-repo precedent that passes second-scale buckets.
- Found while recording feature 369's O-1 sandbox launch-gate measurements; operator asked to "work it as you did for the other found defects in this session" (2026-11-30).
- Recommended design depth: full → `/sdd-design fix-histogram-buckets-wrong` (rationale: rubric escalate signal — ≥2 affected services)
- Development branch: feature/fix-histogram-buckets-wrong
