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

## Session 2026-11-30 — sdd-review product-spec

- Tree: feature/fix-histogram-buckets-wrong@f6110834 (= origin/main-dev@3a6695f0 + triage commit).
- Round 1 (inline: the fork cannot start `spec-reviewer`/`feature-overlap`): FAIL on criterion 2 (no numbered FRs), 8 (no `@FR-*` tags) and 11 (no Consumer Surface section). Fixed in place: FR-1..FR-4, Consumer Surface (None — internal/platform-only; consumers are Grafana dashboards, PromQL and 369's O-1 record), Open Questions (none), scenarios AC-1..AC-6 tagged with FRs and concrete values.
- Round 2: PASS WITH WARNINGS. Product spec approved. Status: draft → spec-ready.
- Code claims verified: `record_sandbox_execution` records `indicators.sandbox.duration` with `exit_reason` (`services/xstockstrat-indicators/app/telemetry.py:461-465`); `sandbox.timeout_ms` and `sandbox.startup_grace_ms` default 5000 each (`services/xstockstrat-indicators/CLAUDE.md:82,86`).
- Trading-domain checks: skipped (non-trading feature).
- Warnings: overlap (WARN, file-level) — feature 337 `metrics-host-provider-label` (in-progress, 13/15 steps, branch not merged into main-dev) edits the same telemetry modules in Python, Go and Node. No config-key, migration or proto collision. Merge order to be settled at design.
- Recommended design depth: full (≥2 affected services).
