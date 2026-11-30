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

## Session 2026-11-30 — sdd-design (full) — STOPPED at the approval gate

- Phase 0 recon and both debate rounds run inline by the fork (independent agents unavailable); recon.md, debate.md and a DRAFT design.md written. The orchestrator runs an independent design-adversary before the operator decides.
- Live evidence (Grafana Cloud, 7 d): advisory honoured in production (`analysis_pipeline_db_duration_seconds_bucket` exports the custom edges); vendor 100% ≤ 5 s, mean 42 ms; live loop mean 6.45 s, 52.9% ≤ 5 s; poll and audit histograms have no samples.
- Proposal: one second-scale list `DURATION_BUCKETS_S` (0.005 … 600, 18 edges) per service, applied to all six seconds-unit histograms on default buckets, pinned by `bucket_boundaries_s` in `scripts/testdata/rpc-status-vectors.json`. Pipeline-db and ms histograms unchanged. No C-16 CHANGE.
- Awaiting operator decision: approve / steer / another round.

## Session 2026-11-30 — design approved

- Merged origin/main-dev (369, 374, 375 merged there); ledger-guard clean.
- Independent `design-adversary` (run by the orchestrator): SOUND / approve-with-changes, no Floor breach.
- **OPERATOR DECISION (2026-11-30 ~10:10 UTC): "approve with all four changes"** — (1) edges 0.0005, 0.001, 0.75, 1200, 1800 added (23 edges); (2) a recurrence guard test per affected service; (3) Go and Node bounds asserted through the real init/export path, plus a post-deploy Grafana `le` note; (4) no cross-language JSON pin (D-5 reversed).
- **OPERATOR DECISION (369 O-1): "re-measure after 380 deploys"** — 380 records it in 369's context.md and merge-order.md, and realigns 369's `analysis.evaluation.formula_call.duration` to `DURATION_BUCKETS_S`.
- Orchestrator-level choice (D-9), flagged for the operator: `analysis.evaluation.run_drain` keeps its hour-scale buckets because the new list stops at 1800 s.
- Status: spec-ready → design-approved.

## Session 2026-11-30 — sdd-spec

- Implementation spec written: 11 steps (5 atomic test+service units, one per service, plus docs). Discovery inline (the fork cannot start `codebase-discovery`); evidence grepped on f9819b31.
- Guards: Python walks `vars(telemetry)` (no production change); Go and Node get a minimal histogram registry in the wrapper (`histograms` / `boundHistograms()`) so the test can enumerate every seconds-unit histogram.
- Status: design-approved → implementation-ready.

## Session 2026-11-30 — sdd-review impl-spec (advisory, inline)

- Result: 0 failures, 1 warning (advisory — did not block).
- Unresolved ⚠ carried into execution:
  - Step 1: a test that imports a not-yet-defined constant fails at collection; record the guard's named failure as the behavioural RED (P-06) — [ ] unaddressed
- Overlap findings: file-level WARN with in-flight 337 (same telemetry modules); no migration, proto or config collision.
