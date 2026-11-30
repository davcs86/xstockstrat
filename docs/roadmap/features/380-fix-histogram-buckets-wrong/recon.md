# Recon: fix-histogram-buckets-wrong

**Tree**: feature/fix-histogram-buckets-wrong@36747c56 (= origin/main-dev@3a6695f0 + 2 docs commits).
**Mode**: full. Run inline by the orchestrating fork (no `codebase-discovery`/`scenario-recon` agents
could be started); every claim below cites a path or a live query.

## Codebase map

| Instrument | Unit | Defined at | Buckets today | Wrapper accepts boundaries |
|---|---|---|---|---|
| `indicators.sandbox.duration` | s | `services/xstockstrat-indicators/app/telemetry.py:402` | SDK default | `Histogram(..., buckets=)` → `explicit_bucket_boundaries_advisory` (`:335-345`) |
| `indicators.sandbox.queue_wait` | s | `services/xstockstrat-indicators/app/telemetry.py:405` | SDK default | same |
| `analysis.live_loop.cycle.duration` | s | `services/xstockstrat-analysis/app/telemetry.py:450` | SDK default | same (`:342-355`) |
| `ingest.source.poll.duration` | s | `services/xstockstrat-ingest/app/telemetry.py:422` | SDK default | same (`:336-349`) |
| `marketdata.vendor.request.duration` | s | `services/xstockstrat-marketdata/internal/telemetry/otel.go:380` | SDK default | `NewHistogram(name, ...metric.Float64HistogramOption)` (`:213`) |
| `identity.audit.append.duration` | s | `services/xstockstrat-identity/src/telemetry.ts:421` | SDK default | `BoundHistogram(name, {buckets})` → `advice.explicitBucketBoundaries` (`:301-315`) |
| `analysis.pipeline.db.duration` | s | `services/xstockstrat-analysis/app/telemetry.py:468-473` | `[0.001 … 30]` (correct) | — |

Millisecond histograms already pass ms boundaries: `rpc.server.duration` (`RPC_DURATION_BUCKETS_MS`
in every service; Node via a View, e.g. `services/xstockstrat-config/src/telemetry.ts:98-107`),
`mcp.tool.duration` (`services/xstockstrat-agent/app/tool_metrics.py:108-112`),
`http.server.duration` (`services/xstockstrat-ui/src/lib/bffMetrics.ts:61-66`).

## SDK support (versions pinned in the repo)

- Python: `opentelemetry-sdk` 1.45.2 (`services/xstockstrat-indicators/uv.lock:607-608`). The
  advisory is honoured in production: `analysis_pipeline_db_duration_seconds_bucket` exports `le`
  0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30 (Grafana, 7 d).
- Go: `go.opentelemetry.io/otel/metric` v1.47.0 (`services/xstockstrat-marketdata/go.mod:19`) has
  `metric.WithExplicitBucketBoundaries(...float64)`.
- Node: `@opentelemetry/sdk-metrics` 1.25.1 installed; its default aggregation reads
  `advice.explicitBucketBoundaries` (`node_modules/.pnpm/@opentelemetry+sdk-metrics@1.25.1…/build/src/view/Aggregation.js`).

## Observed ranges (Grafana Cloud `grafanacloud-prom`, staging, 7 d to 2026-11-30)

| Instrument | Samples | Mean | Distribution on default edges |
|---|---|---|---|
| sandbox.duration | 22,966 | 0.65 s homelab / 3.95 s DO | homelab 100% ≤5; DO 53.7% ≤5, 100% ≤10 |
| sandbox.queue_wait | — | 0.0003 s / 0.367 s | homelab 100% ≤5; DO 96.6% ≤5 |
| live_loop.cycle.duration | 17,795 | 6.45 s | 52.9% ≤5, 74.3% ≤10, 98.7% ≤25, 1 sample in (750, 1000] |
| vendor.request.duration | 67,229 | 0.042 s | 100% ≤5 |
| source.poll.duration | 0 | — | no samples in 7 d |
| audit.append.duration | 0 | — | no samples in 7 d |

Sandbox bound: `sandbox.timeout_ms` 5000 + `sandbox.startup_grace_ms` 5000 at the defaults
(`services/xstockstrat-indicators/CLAUDE.md:82,86`).

## Patterns to REUSE

- The `buckets=` argument of each service's `Histogram`/`BoundHistogram` and Go's
  `metric.WithExplicitBucketBoundaries` (no new mechanism).
- The cross-language pin for shared boundaries: `scripts/testdata/rpc-status-vectors.json`
  `bucket_boundaries_ms`, asserted by every service's telemetry test
  (`services/xstockstrat-indicators/tests/test_telemetry.py:113-114,316`,
  `services/xstockstrat-marketdata/internal/telemetry/otel_test.go:409,486`, and the Node and other
  Python/Go equivalents).

## Existing Business Rules (C-16)

| Scenario | Verdict | Reason |
|---|---|---|
| `signal-map-instrumentation.feature` (indicators :9-10, analysis :44, ingest :33, marketdata :18, identity :27) | PRESERVE | They assert sample counts and labels, which bucket edges do not change |

No scenario asserts bucket edges of these instruments. No CHANGE.

## Dependencies and consumers

- No repo dashboard (`packages/otel/dashboards/*.json`), alert (`packages/otel/alerts/alert-rules.yaml`)
  or `packages/otel/produced-signals.tsv` row names any of the six series, so the produced-signal guard
  (`scripts/check-otel-produced-signals.py`) is unaffected.
- Feature 369's O-1 record (`docs/roadmap/features/369-strategy-eval-projection/context.md`) uses
  sandbox p50/p95 with a resolution caveat.

## Risks

- `le` series change at deploy: edges unique to the old set stop, new ones start. A quantile over a
  window that spans the deploy mixes both sets.
- Overlap (WARN): feature 337 `metrics-host-provider-label` (in-progress, branch not merged) edits the
  same telemetry modules; textual conflicts are possible, not semantic ones.

## Recommended scope

All six seconds-unit histograms on default buckets; leave `analysis.pipeline.db.duration` (already
correct) and the ms histograms unchanged.

## Addendum after merging main-dev (feature 369 merged as #1655)

- `analysis.evaluation.formula_call.duration` (`services/xstockstrat-analysis/app/telemetry.py:513-518`,
  `buckets=[0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30]`) — realigned to `DURATION_BUCKETS_S` (D-8).
- `analysis.evaluation.run_drain` (`:529-534`, `buckets=[60, 300, 600, 1800, 3600, 7200, 14400]`) —
  unchanged (D-9).
- Every other `unit="s"` instrument is a gauge: `indicators.config.snapshot_age`,
  `analysis.pipeline.oldest_ready_age`, `config.last_reload_timestamp`, marketdata stream-age and
  `db.pool.empty_acquire_wait`.
