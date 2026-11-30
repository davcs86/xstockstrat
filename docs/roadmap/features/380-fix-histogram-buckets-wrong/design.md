# Design: fix-histogram-buckets-wrong

**Status**: APPROVED — operator decision 2026-11-30 ~10:10 UTC, "approve with all four changes", after
an independent `design-adversary` pass (verdict SOUND / approve-with-changes, no Floor breach; SDK
support per language and the six-histogram scope verified).
**Depth**: full (≥2 affected services). Inputs: product-spec.md, recon.md, debate.md (D-1..D-9, R-1..R-5).

## Chosen approach

Give every seconds-unit histogram that is on the SDK default buckets one second-scale boundary list,
defined once per service, through the bucket argument each service's wrapper already has; add a
per-service recurrence guard so a new seconds-unit histogram cannot ship on the default.

### Boundaries (D-1, as amended by the operator)

`DURATION_BUCKETS_S` (seconds, 23 finite edges):

`0.0005, 0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10, 15, 30, 60, 120, 300, 600, 1200, 1800`

Rationale:
- `0.0005`, `0.001`: homelab `indicators.sandbox.queue_wait` mean is 0.0003 s; without them every
  homelab wait lands in the first bucket again.
- `0.75`: splits (0.5, 1] where the homelab sandbox mean (0.65 s) sits.
- `5`, `7.5`, `10`, `15`: the sandbox bound is `sandbox.timeout_ms` 5000 + `sandbox.startup_grace_ms`
  5000 = 10 s at the defaults; a run at exactly 10 s is in `le=10`, a real timeout (which overruns the
  bound slightly) lands in (10, 15].
- `1200`, `1800`: `analysis.engine.eval_interval_seconds` is the live loop's sleep cadence, not a
  limit on cycle duration; a cycle overrunning 600 s must not fall into `+Inf` (one 7-day sample was in
  (750, 1000]).

### Where (D-2)

- Python (`indicators`, `analysis`, `ingest`): `DURATION_BUCKETS_S` next to `RPC_DURATION_BUCKETS_MS`
  in `app/telemetry.py`; `Histogram(..., buckets=DURATION_BUCKETS_S)`.
- Go (`marketdata`): `DurationBucketsS` in `internal/telemetry/otel.go`;
  `NewHistogram(..., metric.WithUnit("s"), metric.WithExplicitBucketBoundaries(DurationBucketsS...))`.
- Node (`identity`): `DURATION_BUCKETS_S` in `src/telemetry.ts`; `new BoundHistogram(..., { buckets: DURATION_BUCKETS_S })`.
- Each service tests against its own module constant (D-5 reversed: no cross-language JSON pin).

## Scope (FR-4)

| Instrument | Change | Reason |
|---|---|---|
| `indicators.sandbox.duration` | default → `DURATION_BUCKETS_S` | the reported defect |
| `indicators.sandbox.queue_wait` | default → `DURATION_BUCKETS_S` | same |
| `analysis.live_loop.cycle.duration` (`app/telemetry.py:450`) | default → `DURATION_BUCKETS_S` | 53% of samples ≤ 5 s are unresolved |
| `ingest.source.poll.duration` | default → `DURATION_BUCKETS_S` | same defect; no samples yet |
| `marketdata.vendor.request.duration` | default → `DurationBucketsS` | 100% ≤ 5 s, mean 42 ms |
| `identity.audit.append.duration` | default → `DURATION_BUCKETS_S` | same defect; no samples yet |
| `analysis.evaluation.formula_call.duration` (feature 369) | `[0.05 … 30]` → `DURATION_BUCKETS_S` | operator decision: 369's shadow comparison against `indicators.sandbox.duration` uses the same edges (D-8) |
| `analysis.evaluation.run_drain` (feature 369) | unchanged (`[60 … 14400]`) | an hour-scale drain time; `DURATION_BUCKETS_S` stops at 1800 s and would put long drains in `+Inf`; it already has explicit buckets, so the guard passes (D-9) |
| `analysis.pipeline.db.duration` | unchanged | already second-scale (D-4) |
| ms histograms (`rpc.server.duration`, `mcp.tool.duration`, `http.server.duration`) | unchanged | already correct (FR-3) |

Every other `unit="s"` instrument in the repo is a gauge (no buckets). Names, units and attribute keys
are unchanged (FR-3). No proto, migration or config change.

## Recurrence guard (D-6)

In each affected service's test suite, a test that fails when any seconds-unit histogram is created
without explicit buckets:
- Python (indicators, analysis, ingest): walk the module's `Histogram` objects (the `_Bound` wrappers
  in `app/telemetry.py`) and assert every one with `unit="s"` carries a non-empty
  `explicit_bucket_boundaries_advisory`.
- Go (marketdata): a table of the package's `*Histogram` vars (or a wrapper check on `NewHistogram`
  options) asserting each seconds-unit histogram has explicit boundaries.
- Node (identity): a check over the module's exported `BoundHistogram` instances / options.

The test guard is the approved minimum; no wrapper-level enforcement is added.

## Tests (C-15, P-06)

- Per changed instrument, an export test asserts its exported bounds equal the service's own constant;
  RED today (default list, or 369's list for `formula_call.duration`).
- Go (marketdata) and Node (identity): the bounds are asserted through the service's real telemetry
  init/export path (precedents: Go `exportedResource` in `internal/telemetry/otel_test.go`;
  `services/xstockstrat-ledger/src/__tests__/telemetry.export.test.ts`), not only an in-memory reader (D-7).
- Indicators: @AC-1, @AC-2, @AC-3 (0.3 s, 4 s, 10 s placement); @AC-4 name/unit/`exit_reason` is a
  characterization test (passes before the fix); @AC-5 existing `bucket_boundaries_ms` assertions stay
  green (characterization); @AC-6 is the per-service bounds assertion plus the recurrence guard.

## Post-deploy verification

After the deploy, in Grafana Cloud: the `le` set of `marketdata_vendor_request_duration_seconds_bucket`
(and `indicators_sandbox_duration_seconds_bucket`) over a window that starts after the deploy equals
`DURATION_BUCKETS_S` plus `+Inf`.

## Feature 369 O-1 (operator decision: re-measure after 380 deploys)

369's O-1 sandbox numbers were taken on the broken buckets. 380 records, in 369's `context.md` and in
`docs/roadmap/features/merge-order.md`, that O-1 must be re-taken over a sample window that starts after
380 is deployed, before 369 is promoted to production.

## Rejected alternatives

R-1 per-instrument lists; R-2 a new vectors file; R-3 a MeterProvider View; R-4 exponential
histograms; R-5 a cross-language JSON pin (debate.md).

## Constitution touched

C-15 (scenarios cover FR-1..FR-4), P-06 (red before green per service), C-16 (signal-map scenarios
PRESERVE), the DRY guard rail (one list per service), C-10 (the recurrence guard completes the shared
surface).

## Open risks

1. **`le` series change at deploy.** Old edges stop and new ones start; during the retention window
   each label set carries the union of both sets (15 old + 23 new − 2 shared {5, 10} = 36 finite edges
   plus `+Inf`), and a `histogram_quantile` window that spans the deploy mixes both. Re-take 369's O-1
   on a window that starts after the deploy.
2. **Bucket-series cardinality.** 24 bucket series per label set after the fix (23 finite + `+Inf`)
   vs 16 today.
3. **Timeouts.** Real sandbox timeouts at the default bound land in (10, 15], not in `le=10`.
4. **Overlap with 337** (in-progress, unmerged; same telemetry files). Textual conflicts only; soft
   merge order, no merge-order row.

## Business rules (C-16)

No CHANGE. `signal-map-instrumentation.feature` scenarios that record these instruments assert sample
counts and labels only (PRESERVE). The regression scenarios are promoted at launch.
