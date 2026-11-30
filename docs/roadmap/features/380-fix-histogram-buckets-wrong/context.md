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
  - Step 1: a test that imports a not-yet-defined constant fails at collection; record the guard's named failure as the behavioural RED (P-06) — [x] addressed (constant read at runtime; RED recorded)
- Overlap findings: file-level WARN with in-flight 337 (same telemetry modules); no migration, proto or config collision.

## Session 2026-11-30 — sdd-execute (sequential)

- Tree: feature/fix-histogram-buckets-wrong@b94ad7eb. Mode entry + up-front confirmation: operator's "work it as you did for the other found defects" (2026-11-30); checkpoints = blockers + feature end.
- Tooling: uv ✓ (indicators/analysis/ingest synced), go1.27 + golangci-lint v2.14.0 ✓, node 24 / pnpm 9.15.9 ✓ (worktree `pnpm install --frozen-lockfile`).

### Steps 1+2 — indicators sandbox histograms [done]
- `DURATION_BUCKETS_S` added to `app/telemetry.py`; `indicators.sandbox.duration` and `indicators.sandbox.queue_wait` pass it. New `tests/test_telemetry_duration_buckets.py` (AC-1..AC-6 + recurrence guard).
- RED (before Step 2): 4 failed, 2 passed — `assert 5.0 <= 1` (AC-1), `AttributeError … DURATION_BUCKETS_S` (AC-6), guard `seconds-unit histograms on the SDK default buckets: ['indicators.sandbox.duration', 'indicators.sandbox.queue_wait']`; AC-3 and AC-4 passed (characterization, as designed). This clears the impl-spec review warning on Step 1 — [x].
- GREEN: target files 35 passed; full suite 649 passed, coverage 87.25%; ruff check + format clean. One run had `test_sandbox_watchdog.py::test_ac8_fork_bomb…` fail under concurrent machine load (a real fork-bomb test, unrelated to telemetry); it passed 3/3 alone and the full suite re-run passed.
- Files modified: `services/xstockstrat-indicators/app/telemetry.py`, `services/xstockstrat-indicators/tests/test_telemetry_duration_buckets.py`
- Deviations: none

### Steps 3+4 — analysis seconds histograms [done]
- `DURATION_BUCKETS_S` added; `analysis.live_loop.cycle.duration` passes it; `analysis.evaluation.formula_call.duration` (feature 369) realigned from `[0.05 … 30]` to it (D-8); `pipeline.db.duration` and `evaluation.run_drain` unchanged (D-4, D-9). New `tests/test_telemetry_duration_buckets.py`.
- RED: 3 failed — `AttributeError … DURATION_BUCKETS_S` (×2) and guard `['analysis.live_loop.cycle.duration']`.
- GREEN: target files 58 passed; full suite 2738 passed, coverage 93.53%; ruff check + format clean.
- Files modified: `services/xstockstrat-analysis/app/telemetry.py`, `services/xstockstrat-analysis/tests/test_telemetry_duration_buckets.py`
- Deviations: none

### Steps 5+6 — ingest poll histogram [done]
- `DURATION_BUCKETS_S` added; `ingest.source.poll.duration` passes it. New `tests/test_telemetry_duration_buckets.py`.
- RED: 2 failed — `AttributeError … DURATION_BUCKETS_S` and guard `['ingest.source.poll.duration']`.
- GREEN: target files 33 passed; full suite 617 passed, coverage 88%; ruff check + format clean.
- Files modified: `services/xstockstrat-ingest/app/telemetry.py`, `services/xstockstrat-ingest/tests/test_telemetry_duration_buckets.py`
- Deviations: none

### Steps 7+8 — marketdata vendor histogram [done]
- `DurationBucketsS` and a package `histograms` registry (appended by `NewHistogram`) in `internal/telemetry/otel.go`; `marketdata.vendor.request.duration` passes `metric.WithExplicitBucketBoundaries(DurationBucketsS...)`. New tests in `internal/telemetry/otel_test.go`: `TestVendorDurationExportsSecondBuckets` (real OTLP export via `newOTLPReceiver`/`startTelemetry`/`flush`) and the guard `TestSecondsHistogramsHaveExplicitBuckets`.
- RED: first a build failure (symbols absent); then, with the constant and registry in place but the option not yet passed, the behavioural RED — `bounds = [0 5 10 25 … 10000], want [0.0005 … 1800]` and `seconds-unit histogram marketdata.vendor.request.duration has no explicit buckets`.
- GREEN: `GOWORK=off go test ./...` all packages ok; golangci-lint 0 issues; gofmt clean.
- Files modified: `services/xstockstrat-marketdata/internal/telemetry/otel.go`, `services/xstockstrat-marketdata/internal/telemetry/otel_test.go`
- Deviations: none

### Steps 9+10 — identity audit histogram [done]
- `DURATION_BUCKETS_S` exported from `src/telemetry.ts`; `BoundHistogram` records each `(name, options)` in a module registry exposed as `boundHistograms()`; `identity.audit.append.duration` passes `buckets: DURATION_BUCKETS_S`. Tests: real OTLP export in `src/__tests__/telemetry.export.test.ts` and the guard in `src/__tests__/telemetryInstruments.test.ts`.
- RED (constant and registry in place, buckets not yet passed): ✖ `identity.audit.append.duration exports the seconds buckets` (bounds deep-equal failure) and ✖ `every seconds-unit histogram has explicit buckets` (actual `[ 'identity.audit.append.duration' ]`).
- GREEN: `pnpm test` 227/227 pass; `pnpm run lint` 0 errors (the new export test adds 4 `no-explicit-any` warnings, same style as the neighbouring OTLP-JSON test).
- Files modified: `services/xstockstrat-identity/src/telemetry.ts`, `services/xstockstrat-identity/src/__tests__/telemetry.export.test.ts`, `services/xstockstrat-identity/src/__tests__/telemetryInstruments.test.ts`
- Deviations: none

### Step 11 — docs [done]
- `docs/patterns/observability.md`: the seconds-unit histogram rule and the post-deploy `le` check of `marketdata_vendor_request_duration_seconds_bucket`.
- 369 `context.md`: O-1 must be re-taken over a window that starts after 380 deploys, before 369 is promoted to production; `formula_call.duration` realigned.
- `merge-order.md`: row "369 production promotion ← 380 deployed and O-1 re-measured", Resolved `No`.
- Verification: `check-context-map.py` OK; greps found the three edits.
- Deviations: none

### Feature end
- `node scripts/check-config-wiring.mjs --final`: exit 0 (two pre-existing REPORTED `readers-disagree` lines, `fundsignal_loop.py` and `trading.go`; no config key in this feature).
- C-16 promotion (operator-authorized in the execution brief): AC-1..AC-4 → `services/xstockstrat-indicators/acceptance/fix-histogram-buckets-wrong.feature`; AC-5, AC-6 (cross-service) → `docs/sdd/business-rules/platform.feature`; all tagged `@feature-380`. Existing `signal-map-instrumentation.feature` scenarios PRESERVE (sample counts and labels only). No CHANGE.
- Defect report: stays `triaged → feature:380-fix-histogram-buckets-wrong` (resolution derived at launch).
- Status: in-progress → code-completed.

## Session 2026-11-30 — sdd-execute
**Steps this session**: 1–11
**Progress**: 11 done / 11 total
**Stopped at**: all complete
**Next**: integration PR into main-dev; post-deploy: Grafana `le` check, then re-take 369's O-1.

## Session 2026-11-30 (CI: feature status automation)

- Promotion PR #1657 merged to main
- Feature promoted and committed: 9ac340dc863dfac94df6e956f0390c1046dfcdf0
- Status updated: `code-completed` → `launched`
- Launched date: 2026-11-30
