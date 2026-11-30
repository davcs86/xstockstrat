# Product Spec: fix-histogram-buckets-wrong

**Type**: bug
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-30-histogram-buckets-wrong-for-seconds-unit-metrics-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-30

---

## Problem Statement

Observed: six histograms recorded in seconds (`unit="s"`) are created without bucket boundaries, so
the OTel SDK default explicit boundaries apply (0, 5, 10, 25, 50, 75, 100, 250, 500, 750, 1000,
2500, 5000, 7500, 10000), which are millisecond-scale. Almost every observation lands in the first
one or two buckets. Measured on staging (7 days to 2026-11-30T04:00Z), `indicators.sandbox.duration`:
homelab 100% of 12,656 runs at `le=5`; digitalocean 53.7% of 10,310 at `le=5` and 100% at `le=10`.
`histogram_quantile` returns interpolations (homelab p50 2.50 s / p95 4.75 s) while the exact mean is
0.650 s. Dashboards and feature 369's O-1 launch gate cannot use these percentiles.

Expected: each seconds-unit histogram exports second-scale boundaries that resolve its observed range,
so p50/p95 come from real bucket edges. Metric names, units and labels are unchanged.

## Functional Requirements

- **FR-1.** Each in-scope seconds-unit histogram exports explicit bucket boundaries in seconds whose
  edges resolve its observed range: for `indicators.sandbox.duration`, a 0.3 s observation falls in
  a bucket whose upper edge is ≤ 1 s, and a 4 s observation in a bucket whose upper edge is ≤ 5 s
  and greater than 2.5 s.
- **FR-2.** The boundaries cover each instrument's bounded maximum (for the sandbox, the configured
  timeout plus startup grace: `sandbox.timeout_ms` 5000 + `sandbox.startup_grace_ms` 5000 = 10 s at
  the defaults) with at least one finite edge at or above it, so a timed-out run is not lumped into
  `+Inf` with arbitrarily long ones.
- **FR-3.** Metric name, unit and attribute keys of every changed histogram are unchanged, and
  millisecond-unit histograms (`rpc.server.duration`, `mcp.tool.duration`,
  `http.server.duration`) are unchanged.
- **FR-4.** Which of the six listed seconds-unit histograms are in scope, and whether their
  boundaries come from one shared definition or per instrument, is decided at `/sdd-design` and
  recorded there; every histogram left out is named with the reason.

## Reproduction Steps

1. In Grafana Cloud, run
   `sum by (le, host_provider) (increase(indicators_sandbox_duration_seconds_bucket[7d]))`.
2. Every `le` above 10 holds 100% of observations; the quantiles fall on bucket midpoints.

## Root Cause Hypothesis

The seconds-unit instruments were added without a `buckets` argument, so the SDK default applies.
The repo already has the mechanism and one correct user: `analysis.pipeline.db.duration` passes
`buckets=[0.001 … 30]` (`services/xstockstrat-analysis/app/telemetry.py:472`), and the Python
`Histogram` wrapper forwards it as `explicit_bucket_boundaries_advisory`.

## Affected Services

xstockstrat-indicators (`indicators.sandbox.duration`, `indicators.sandbox.queue_wait`),
xstockstrat-analysis (`analysis.live_loop.cycle.duration`), xstockstrat-ingest
(`ingest.source.poll.duration`), xstockstrat-marketdata (`marketdata.vendor.request.duration`),
xstockstrat-identity (`identity.audit.append.duration`). Scope across these is a design decision.

## Fix Scope

- [x] No proto changes anticipated
- [x] No database migrations anticipated
- [x] No config key changes anticipated

## Acceptance Criteria

See `acceptance.feature` — the regression scenario(s) that must fail on the buggy behavior and pass
after the fix (Constitution **C-15**). Plus: existing tests pass; affected service(s) smoke-tested on
dev.

## Consumer Surface(s)

_Constitution **C-14**._

- [ ] **UI** — none: no `xstockstrat-ui` page reads these metrics.
- [ ] **Agent** — none: no agent tool reads these metrics.
- [ ] **Notify** — none.
- [x] **None — internal/platform-only.** The consumers are Grafana Cloud dashboards, PromQL queries
  run by operators, and feature 369's O-1 launch-gate record. After the fix, `le` series from
  before and after the deploy carry different edges; quantiles over a window that spans the deploy
  mix both sets (stated in design).

## Open Questions

None. Scope across the six histograms and the boundary values are settled at `/sdd-design` (FR-4).

## Out of Scope

- Refactoring unrelated to the bug
- Performance improvements unrelated to the fix
- Millisecond-unit histograms (`rpc.server.duration`, `mcp.tool.duration`, `http.server.duration`), which already pass ms boundaries
