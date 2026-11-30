# Defect: histogram buckets wrong for seconds-unit metrics

**Recorded**: 2026-11-30
**Severity**: SEV-3
**Impact type**: misleading-telemetry
**Environment**: production (main) and dev (main-dev@3a6695f0)
**Affected service(s)**: xstockstrat-indicators, xstockstrat-analysis, xstockstrat-ingest, xstockstrat-marketdata, xstockstrat-identity
**Config-only fix possible**: no

## Observed

`indicators.sandbox.duration` and `indicators.sandbox.queue_wait` are recorded in seconds
(`unit="s"`) but created without bucket boundaries, so the OTel SDK default explicit boundaries apply:
0, 5, 10, 25, 50, 75, 100, 250, 500, 750, 1000, 2500, 5000, 7500, 10000. Those are
millisecond-scale, so nearly every observation falls into the first one or two buckets.

Grafana Cloud (`grafanacloud-prom`, staging, 7 days ending 2026-11-30T04:00Z,
`sum by (le, host_provider) (increase(indicators_sandbox_duration_seconds_bucket[7d]))`):

| Host | Runs | duration ≤ 5 s | duration ≤ 10 s | queue wait ≤ 5 s |
|---|---|---|---|---|
| homelab | 12,656 | 100% | 100% | 100% |
| digitalocean | 10,310 | 53.7% | 100% | 96.6% |

`histogram_quantile` therefore returns linear interpolations inside one bucket (homelab p50 2.50 s,
p95 4.75 s for both metrics; digitalocean duration p50 4.66 s / p95 9.46 s, wait p50 2.59 s / p95
4.91 s), while the exact means (sum ÷ count) are duration 0.650 s / 3.95 s and wait 0.0003 s /
0.367 s. Dashboards, and feature 369's O-1 launch gate (p50/p95 of these two metrics per host,
recorded in `docs/roadmap/features/369-strategy-eval-projection/context.md` with a resolution
caveat), cannot be read meaningfully. No production behaviour is affected.

## Expected

Seconds-unit histograms use second-scale bucket boundaries that resolve the observed range, so
p50/p95 come from real bucket edges.

## Reproduction

1. Run the PromQL above over any recent window.
2. Observe that every `le` above 10 holds 100% of observations and the quantiles equal bucket
   midpoints or near-edges.

## Evidence

Seconds-unit histograms created with no `buckets`/boundaries (the SDK default applies):

`services/xstockstrat-indicators/app/telemetry.py:402`
> _SANDBOX_DURATION = Histogram(

`services/xstockstrat-indicators/app/telemetry.py:405`
> _SANDBOX_QUEUE_WAIT = Histogram(

`services/xstockstrat-analysis/app/telemetry.py:446`
> _LIVE_LOOP_CYCLE_DURATION = Histogram(

`services/xstockstrat-ingest/app/telemetry.py:422`
> _SOURCE_POLL_DURATION = Histogram(

`services/xstockstrat-marketdata/internal/telemetry/otel.go:380`
> vendorDuration   = NewHistogram("marketdata.vendor.request.duration", metric.WithUnit("s"))

`services/xstockstrat-identity/src/telemetry.ts:421`
> const auditAppendDuration = new BoundHistogram('identity.audit.append.duration', {

The mechanism already exists and has one correct user:

`services/xstockstrat-analysis/app/telemetry.py:472` (`analysis.pipeline.db.duration`, unit `s`)
> buckets=[0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30],

The Python `Histogram` wrapper forwards `buckets` as `explicit_bucket_boundaries_advisory`
(`services/xstockstrat-indicators/app/telemetry.py:335-345`; opentelemetry-sdk 1.45.2 in
`services/xstockstrat-indicators/uv.lock:607-608`). The Node `BoundHistogram` maps `buckets` to
`advice.explicitBucketBoundaries` (`services/xstockstrat-config/src/telemetry.ts:312`). The Go
`NewHistogram` accepts `metric.Float64HistogramOption`s (`otel.go:213`).

The millisecond-unit histograms (`rpc.server.duration`, `mcp.tool.duration`, `http.server.duration`)
already pass ms boundaries and are correct.

## Root cause hypothesis

The seconds-unit instruments were added without a `buckets` argument, so the SDK's millisecond-scale
default boundaries apply to second-valued observations.

## Confidence

high
