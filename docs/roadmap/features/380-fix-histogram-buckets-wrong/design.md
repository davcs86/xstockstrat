# Design: fix-histogram-buckets-wrong

**Status**: DRAFT — awaiting operator approval (design gate).
**Depth**: full (≥2 affected services). Inputs: product-spec.md, recon.md, debate.md (D-1..D-5, R-1..R-4).

## Chosen approach

Give every seconds-unit histogram that is on the SDK default buckets one shared, second-scale boundary
list, through the bucket argument each service's wrapper already has.

- Boundaries (D-1), seconds:
  `0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 7.5, 10, 15, 30, 60, 120, 300, 600`.
  - Sandbox: 0.3 s → `le=0.5`; 4 s → `le=5`; 10 s (default timeout + grace) → `le=10` (FR-1, FR-2).
  - Vendor (mean 42 ms): resolved from 5 ms. Live loop (mean 6.4 s, tail to ~1000 s): resolved to
    600 s; one sample in 7 days exceeded 750 s.
- Defined once per service telemetry module as `DURATION_BUCKETS_S` (D-2):
  - Python (`indicators`, `analysis`, `ingest`): `Histogram(..., buckets=DURATION_BUCKETS_S)`.
  - Go (`marketdata`): `NewHistogram(..., metric.WithUnit("s"), metric.WithExplicitBucketBoundaries(DurationBucketsS...))`.
  - Node (`identity`): `new BoundHistogram(..., { unit: 's', ..., buckets: DURATION_BUCKETS_S })`.
- Cross-language pin (D-5): add `bucket_boundaries_s` to `scripts/testdata/rpc-status-vectors.json`;
  each changed service's telemetry test asserts its instrument's exported `explicit_bounds` equal it.

## Scope (FR-4)

| Instrument | In scope | Reason |
|---|---|---|
| `indicators.sandbox.duration` | yes | the reported defect |
| `indicators.sandbox.queue_wait` | yes | same |
| `analysis.live_loop.cycle.duration` | yes | 53% of samples ≤ 5 s are unresolved |
| `ingest.source.poll.duration` | yes | same defect; no samples yet, one argument |
| `marketdata.vendor.request.duration` | yes | 100% ≤ 5 s, mean 42 ms |
| `identity.audit.append.duration` | yes | same defect; no samples yet, one argument |
| `analysis.pipeline.db.duration` | no | already second-scale (D-4) |
| ms histograms (`rpc.server.duration`, `mcp.tool.duration`, `http.server.duration`) | no | already correct (FR-3) |

Metric names, units and attribute keys are unchanged (FR-3). No proto, migration or config change.

## Tests (C-15, P-06)

- Per changed service, a telemetry test with an in-memory metric reader records one observation and
  asserts `explicit_bounds == bucket_boundaries_s`; RED today (the SDK default list).
- Indicators: @AC-1, @AC-2, @AC-3 (0.3 s, 4 s, 10 s bucket placement) and @AC-4 (name `indicators.sandbox.duration`,
  unit `s`, `exit_reason` attribute) — AC-4 is a characterization test (passes before the fix).
- @AC-5: existing `bucket_boundaries_ms` assertions stay green (characterization).
- @AC-6: covered by the per-service bounds assertion for each in-scope instrument.

## Rejected alternatives

R-1 per-instrument lists; R-2 a new vectors file; R-3 a MeterProvider View; R-4 exponential
histograms (debate.md).

## Constitution touched

- C-15 (scenarios cover FR-1..FR-4), P-06 (red before green per service), C-16 (signal-map scenarios
  PRESERVE), DRY guard rail (one list per service pinned by one shared vector).

## Open risks

1. **`le` series change at deploy.** Old edges 25…10000 stop and new sub-second edges start; a
   `histogram_quantile` window that spans the deploy mixes both sets. Re-take feature 369's O-1
   sandbox measurement on a window that starts after this fix deploys.
2. **Bucket-series cardinality.** +3 bucket series per label set over today's 15 edges.
3. **Overlap with 337** (in-progress, unmerged; same telemetry files). Textual conflicts only;
   soft merge order, no merge-order row.

## Business rules (C-16)

No CHANGE. `signal-map-instrumentation.feature` scenarios that record these instruments assert sample
counts and labels only (PRESERVE). The regression scenarios are promoted at launch.
