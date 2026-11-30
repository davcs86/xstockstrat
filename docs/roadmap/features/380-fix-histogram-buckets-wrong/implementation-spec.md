# Implementation Spec: fix-histogram-buckets-wrong

**Status**: `pending`
**Created**: 2026-11-30
**Feature**: `docs/roadmap/features/380-fix-histogram-buckets-wrong/feature.md`
**Total Steps**: 11
**Feature Branch**: `feature/fix-histogram-buckets-wrong`

---

## Execution Summary

One atomic unit (test, then service) per affected service: indicators (Steps 1+2), analysis (3+4),
ingest (5+6), marketdata (7+8), identity (9+10), then docs (11). Each unit adds the service's
`DURATION_BUCKETS_S` constant, passes it to the service's seconds-unit histograms, adds an export test
of the bounds and a recurrence guard that fails on any seconds-unit histogram without explicit
buckets. The units are independent; the order follows the design's scope table. Design authority:
design.md (D-1..D-9). Discovery ran inline (the fork could not start `codebase-discovery`); every
evidence line below was grepped on `feature/fix-histogram-buckets-wrong@f9819b31`.

**Shared constant (D-1)** — every service defines the same 23 values, seconds:
`0.0005, 0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10, 15, 30, 60, 120, 300, 600, 1200, 1800`.

## Scenario Coverage (C-15)

| Scenario | Step(s) |
|---|---|
| `@AC-1` 0.3 s sandbox run ≤ 1 s edge | 1 |
| `@AC-2` 0.3 s and 4 s in different buckets, 4 s in (2.5, 5] | 1 |
| `@AC-3` 10 s run has a finite edge | 1 |
| `@AC-4` name, unit, `exit_reason` unchanged (characterization) | 1 |
| `@AC-5` `rpc.server.duration` boundaries unchanged (characterization: existing `bucket_boundaries_ms` tests) | 1, 3, 5, 7, 9 |
| `@AC-6` every in-scope seconds histogram places 0.3 s ≤ 1 s, plus the recurrence guard | 1, 3, 5, 7, 9 |

## Step Dependencies

- Steps 1+2 land together: Step 1's tests import `DURATION_BUCKETS_S`, which Step 2 creates.
- Steps 3+4, 5+6, 7+8, 9+10: same trigger, per service.
- Step 11 requires Steps 1–10 (it documents the shipped constants).

---

### Step 1 — test: indicators sandbox histogram bounds and the recurrence guard

**Status**: `pending`
**Service**: `xstockstrat-indicators`
**Files**:
- `services/xstockstrat-indicators/tests/test_telemetry_duration_buckets.py` — create

**Reviewers**: `xstockstrat-indicators` service owner — Formula sandboxing, numeric precision, timeout enforcement (`indicators.sandbox.timeout_ms`), no side-effects from formula execution

**Codebase Evidence**:
- `def record_sandbox_execution(exit_reason: str, seconds: float)` at `services/xstockstrat-indicators/app/telemetry.py:461`, records `_SANDBOX_DURATION` with `{exit_reason}`; `def record_sandbox_queue_wait(seconds)` at `:468`.
- `_SANDBOX_DURATION = Histogram("indicators.sandbox.duration", unit="s", …)` at `:402`; `_SANDBOX_QUEUE_WAIT` at `:405`; no `buckets`.
- `class Histogram(_Bound)` at `:335-345` forwards `buckets` as `explicit_bucket_boundaries_advisory`; `_Bound` keeps it in `self._kwargs` (`:297-304`).
- `metric_reader` fixture at `tests/test_telemetry.py:155` (re-exported as `test_telemetry.metric_reader` in `tests/test_telemetry_instruments.py:9`); `_data_points(reader, name)` shape at `tests/test_telemetry_instruments.py:12-21`.
- `@AC-5` characterization: `assert list(points[0].explicit_bounds) == VECTORS["bucket_boundaries_ms"]` at `tests/test_telemetry.py:316`.

**Lands with**: `Step 2`

**TDD**: `red-green required`

**Covers**: `AC-1, AC-2, AC-3, AC-4, AC-5, AC-6`

**Instructions**:
1. Reuse `metric_reader` (`metric_reader = test_telemetry.metric_reader`, as `test_telemetry_instruments.py:9` does) and a local `_points(reader, name)` returning data points (single consumer here, C-13 inline).
2. `@AC-1/2/3`: `telemetry.record_sandbox_execution("success", s)` for 0.3, 4 and 10; read `explicit_bounds` and `bucket_counts`; assert 0.3 lands in a bucket whose upper edge ≤ 1, 4 in a bucket with upper edge in (2.5, 5] and different from 0.3's, 10 in a bucket with a finite upper edge.
3. `@AC-4` (characterization): the exported metric name is `indicators.sandbox.duration`, unit `s`, and the point carries `exit_reason == "success"`.
4. `@AC-6`: `telemetry.record_sandbox_queue_wait(0.3)`; assert `list(explicit_bounds) == telemetry.DURATION_BUCKETS_S` for both sandbox histograms.
5. Recurrence guard: iterate `vars(telemetry).values()`, keep `isinstance(v, telemetry.Histogram)` with `v._kwargs.get("unit") == "s"`; assert the list is non-empty and every item has a non-empty `v._kwargs.get("explicit_bucket_boundaries_advisory")`; the failure message names the instrument.
6. RED (before Step 2): the module has no `DURATION_BUCKETS_S`, and the guard names `indicators.sandbox.duration` — capture the guard failure as the behavioural RED (run with the constant reference temporarily guarded by `getattr` if collection would fail; record the exact output).

**Verification**:
```bash
cd services/xstockstrat-indicators && uv run --extra dev pytest -q tests/test_telemetry_duration_buckets.py tests/test_telemetry.py
```

---

### Step 2 — service: indicators `DURATION_BUCKETS_S` on the sandbox histograms

**Status**: `pending`
**Service**: `xstockstrat-indicators`
**Files**:
- `services/xstockstrat-indicators/app/telemetry.py` — modify

**Reviewers**: `xstockstrat-indicators` service owner — Formula sandboxing, numeric precision, timeout enforcement (`indicators.sandbox.timeout_ms`), no side-effects from formula execution

**Codebase Evidence**:
- `RPC_DURATION_BUCKETS_MS = [...]` at `services/xstockstrat-indicators/app/telemetry.py:17`.
- `_SANDBOX_DURATION` at `:402-404`, `_SANDBOX_QUEUE_WAIT` at `:405-407`.

**Lands with**: `Step 1`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. After `RPC_DURATION_BUCKETS_MS` add `DURATION_BUCKETS_S = [<the 23 values>]` with a one-line constraint comment: seconds-unit histograms must pass it (the SDK default is ms-scale).
2. Pass `buckets=DURATION_BUCKETS_S` to `_SANDBOX_DURATION` and `_SANDBOX_QUEUE_WAIT`. Change nothing else.

**Verification**:
```bash
cd services/xstockstrat-indicators && uv run --extra dev pytest -q --cov=app && uv run --extra dev ruff check . && uv run --extra dev ruff format --check .
```

---

### Step 3 — test: analysis seconds histograms and the recurrence guard

**Status**: `pending`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_telemetry_duration_buckets.py` — create

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `record_live_loop_cycle_duration(seconds)` at `services/xstockstrat-analysis/app/telemetry.py:622`; `_LIVE_LOOP_CYCLE_DURATION` at `:450-452` (no buckets).
- `record_evaluation_formula_duration(seconds)` at `:729`; `_EVALUATION_FORMULA_DURATION` at `:513-518`, `buckets=[0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30]`.
- `_PIPELINE_DB_DURATION` (`:473-478`) and `_EVALUATION_RUN_DRAIN` (`:529-534`) already pass explicit buckets (unchanged, D-4/D-9).
- `metric_reader` via `tests/test_telemetry.py`, `_data_points` shape in `tests/test_telemetry_instruments.py`.

**Lands with**: `Step 4`

**TDD**: `red-green required`

**Covers**: `AC-5, AC-6`

**Instructions**:
1. `@AC-6`: record 0.3 via `record_live_loop_cycle_duration` and `record_evaluation_formula_duration`; assert each exported `explicit_bounds == telemetry.DURATION_BUCKETS_S` and the 0.3 s observation is in a bucket with upper edge ≤ 1.
2. Recurrence guard: the same `vars(telemetry)` walk as Step 1 (inline; C-13: one consumer per service).
3. `@AC-5`: the existing `bucket_boundaries_ms` test in `tests/test_telemetry.py` stays green (run it).
4. RED: live-loop bounds equal the SDK default and formula-call bounds equal 369's list.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run --extra dev pytest -q tests/test_telemetry_duration_buckets.py tests/test_telemetry.py tests/test_evaluation_telemetry.py tests/test_live_loop_telemetry.py
```

---

### Step 4 — service: analysis `DURATION_BUCKETS_S`

**Status**: `pending`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/telemetry.py` — modify

**Reviewers**: `xstockstrat-analysis` service owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `RPC_DURATION_BUCKETS_MS` at `services/xstockstrat-analysis/app/telemetry.py:19`; `_LIVE_LOOP_CYCLE_DURATION` at `:450`; `_EVALUATION_FORMULA_DURATION` at `:513`.

**Lands with**: `Step 3`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Add `DURATION_BUCKETS_S` after `RPC_DURATION_BUCKETS_MS` (same values and comment as Step 2).
2. `_LIVE_LOOP_CYCLE_DURATION`: add `buckets=DURATION_BUCKETS_S`.
3. `_EVALUATION_FORMULA_DURATION`: replace its literal list with `DURATION_BUCKETS_S` (D-8).
4. Leave `_PIPELINE_DB_DURATION` and `_EVALUATION_RUN_DRAIN` unchanged.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run --extra dev pytest -q --cov=app --cov-fail-under=40 && uv run --extra dev ruff check . && uv run --extra dev ruff format --check .
```

---

### Step 5 — test: ingest poll histogram and the recurrence guard

**Status**: `pending`
**Service**: `xstockstrat-ingest`
**Files**:
- `services/xstockstrat-ingest/tests/test_telemetry_duration_buckets.py` — create

**Reviewers**: `xstockstrat-ingest` service owner — Signal normalization correctness, idempotent ingestion, newsletter source schema stability

**Codebase Evidence**:
- `record_source_poll_duration(seconds)` at `services/xstockstrat-ingest/app/telemetry.py:452`; `_SOURCE_POLL_DURATION` at `:422-424` (no buckets).
- `tests/test_telemetry_instruments.py` and `tests/test_telemetry.py` exist in ingest (same fixture shape).

**Lands with**: `Step 6`

**TDD**: `red-green required`

**Covers**: `AC-5, AC-6`

**Instructions**: as Step 3, for `record_source_poll_duration`; plus the `vars(telemetry)` guard; run the existing `bucket_boundaries_ms` test.

**Verification**:
```bash
cd services/xstockstrat-ingest && uv run --extra dev pytest -q tests/test_telemetry_duration_buckets.py tests/test_telemetry.py
```

---

### Step 6 — service: ingest `DURATION_BUCKETS_S`

**Status**: `pending`
**Service**: `xstockstrat-ingest`
**Files**:
- `services/xstockstrat-ingest/app/telemetry.py` — modify

**Reviewers**: `xstockstrat-ingest` service owner — Signal normalization correctness, idempotent ingestion, newsletter source schema stability

**Codebase Evidence**:
- `RPC_DURATION_BUCKETS_MS` at `services/xstockstrat-ingest/app/telemetry.py:18`; `_SOURCE_POLL_DURATION` at `:422`.

**Lands with**: `Step 5`

**TDD**: `red-green required`

**Covers**: —

**Instructions**: add `DURATION_BUCKETS_S` (as Step 2) and pass `buckets=DURATION_BUCKETS_S` to `_SOURCE_POLL_DURATION`.

**Verification**:
```bash
cd services/xstockstrat-ingest && uv run --extra dev pytest -q --cov=app && uv run --extra dev ruff check . && uv run --extra dev ruff format --check .
```

---

### Step 7 — test: marketdata vendor histogram through the real export path, and the guard

**Status**: `pending`
**Service**: `xstockstrat-marketdata`
**Files**:
- `services/xstockstrat-marketdata/internal/telemetry/otel_test.go` — modify

**Reviewers**: `xstockstrat-marketdata` service owner — OHLCV ingestion integrity, TimescaleDB hypertable partitioning, Alpaca feed idempotency

**Codebase Evidence**:
- `newOTLPReceiver` (`internal/telemetry/otel_test.go:105`), `startTelemetry` (`:141`), `flush` (`:159`), `rc.find("/otlp/v1/metrics")` + `colmetrics.ExportMetricsServiceRequest` decode (`TestExportedMetricsCarryResource`, `:229-246`); the bounds check precedent `dp.Bounds` vs `vec.BucketBoundariesMs` at `:494-495`.
- `func RecordVendorRequest(ctx, vendor, op, outcome string, sentAt time.Time)` at `internal/telemetry/otel.go:412`; `vendorDuration = NewHistogram("marketdata.vendor.request.duration", metric.WithUnit("s"))` at `:380`.
- `type Histogram struct { name; opts []metric.Float64HistogramOption; b }`, `func NewHistogram(name, opts...)` at `:207-215`.
- `metric.NewFloat64HistogramConfig(opts...)` exposes `Unit()` and `ExplicitBucketBoundaries()` (`go.opentelemetry.io/otel/metric` v1.47.0, `go.mod:19`).

**Lands with**: `Step 8`

**TDD**: `red-green required`

**Covers**: `AC-5, AC-6`

**Instructions**:
1. `TestVendorDurationExportsSecondBuckets`: `rc := newOTLPReceiver(t, 200)`; `startTelemetry(t, rc.url(), rawHeaders)`; `RecordVendorRequest(ctx, "fmp", "profile", "ok", time.Now().Add(-300*time.Millisecond))`; `flush`; decode every `/otlp/v1/metrics` body, find metric `marketdata.vendor.request.duration`, assert its histogram data point `ExplicitBounds` equals `DurationBucketsS` and the observation sits in a bucket with upper edge ≤ 1.
2. Guard `TestSecondsHistogramsHaveExplicitBuckets`: for every `h` in the package registry `histograms` (Step 8), build `cfg := metric.NewFloat64HistogramConfig(h.opts...)`; when `cfg.Unit() == "s"`, require `len(cfg.ExplicitBucketBoundaries()) > 0`; also require the registry is non-empty.
3. `@AC-5`: the existing `BucketBoundariesMs` test stays green.

**Verification**:
```bash
cd services/xstockstrat-marketdata && GOWORK=off go test ./internal/telemetry/ -run 'TestVendorDurationExportsSecondBuckets|TestSecondsHistogramsHaveExplicitBuckets|TestRPC' -count=1
```

---

### Step 8 — service: marketdata `DurationBucketsS` and the histogram registry

**Status**: `pending`
**Service**: `xstockstrat-marketdata`
**Files**:
- `services/xstockstrat-marketdata/internal/telemetry/otel.go` — modify

**Reviewers**: `xstockstrat-marketdata` service owner — OHLCV ingestion integrity, TimescaleDB hypertable partitioning, Alpaca feed idempotency

**Codebase Evidence**:
- `func NewHistogram` at `services/xstockstrat-marketdata/internal/telemetry/otel.go:213`; `vendorDuration` at `:380`.

**Lands with**: `Step 7`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Add `var DurationBucketsS = []float64{<the 23 values>}` with a one-line constraint comment.
2. Add a package-level `histograms []*Histogram`; `NewHistogram` appends the new value before returning (package vars are initialised before tests run).
3. `vendorDuration`: add `metric.WithExplicitBucketBoundaries(DurationBucketsS...)`.

**Verification**:
```bash
cd services/xstockstrat-marketdata && GOWORK=off go test ./... -count=1 && GOWORK=off golangci-lint run --modules-download-mode=mod
```

---

### Step 9 — test: identity audit histogram through the real export path, and the guard

**Status**: `pending`
**Service**: `xstockstrat-identity`
**Files**:
- `services/xstockstrat-identity/src/__tests__/telemetry.export.test.ts` — modify
- `services/xstockstrat-identity/src/__tests__/telemetryInstruments.test.ts` — modify

**Reviewers**: `xstockstrat-identity` service owner — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config)

**Codebase Evidence**:
- Real export harness: OTLP receiver capturing `/otlp/v1/metrics` JSON bodies and the `dps` walk over `resourceMetrics → scopeMetrics → metrics → histogram.dataPoints` (`src/__tests__/telemetry.export.test.ts`, the counter test).
- `export function recordAuditAppendDuration(seconds)` at `src/telemetry.ts:456`; `auditAppendDuration = new BoundHistogram('identity.audit.append.duration', { unit: 's', … })` at `:421`.
- `export class BoundHistogram` at `:301-315` (`buckets` → `advice.explicitBucketBoundaries`).

**Lands with**: `Step 10`

**TDD**: `red-green required`

**Covers**: `AC-5, AC-6`

**Instructions**:
1. In `telemetry.export.test.ts`: call `recordAuditAppendDuration(0.3)`, wait for a `/v1/metrics` body containing `identity.audit.append.duration`, and assert its histogram data point `explicitBounds` equals `DURATION_BUCKETS_S`.
2. In `telemetryInstruments.test.ts`: the guard iterates `boundHistograms()` (Step 10) and asserts every entry with `unit === 's'` has a non-empty `buckets`; the list is non-empty.
3. `@AC-5`: the existing `bucket_boundaries_ms` assertion in `telemetry.test.ts` stays green.

**Verification**:
```bash
cd services/xstockstrat-identity && pnpm test && pnpm run lint
```

---

### Step 10 — service: identity `DURATION_BUCKETS_S` and the histogram registry

**Status**: `pending`
**Service**: `xstockstrat-identity`
**Files**:
- `services/xstockstrat-identity/src/telemetry.ts` — modify

**Reviewers**: `xstockstrat-identity` service owner — JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config)

**Codebase Evidence**:
- `RPC_DURATION_BUCKETS_MS` at `services/xstockstrat-identity/src/telemetry.ts:87`; `BoundHistogram` at `:301`; `auditAppendDuration` at `:421`.

**Lands with**: `Step 9`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Export `DURATION_BUCKETS_S` next to `RPC_DURATION_BUCKETS_MS`.
2. `BoundHistogram` records each instance's `(name, options)` in a module list; export `boundHistograms()` returning a read-only copy.
3. `auditAppendDuration`: add `buckets: DURATION_BUCKETS_S`.

**Verification**:
```bash
cd services/xstockstrat-identity && pnpm test && pnpm run lint
```

---

### Step 11 — docs: the seconds-bucket rule, 369's O-1 re-measure and the post-deploy check

**Status**: `pending`
**Service**: `docs/`
**Files**:
- `docs/patterns/observability.md` — modify
- `docs/roadmap/features/369-strategy-eval-projection/context.md` — modify (append-only note)
- `docs/roadmap/features/merge-order.md` — modify (one row)

**Reviewers**: none

**Codebase Evidence**:
- `docs/patterns/observability.md` lists the ms duration metrics at `:19-21`.
- 369's O-1 record is in `docs/roadmap/features/369-strategy-eval-projection/context.md`.

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. `observability.md`: one rule — a seconds-unit histogram passes the service's `DURATION_BUCKETS_S` (Python/Node) / `DurationBucketsS` (Go), guarded by a per-service test; after a bucket change the `le` set over a window starting after the deploy equals the constant plus `+Inf` (check `marketdata_vendor_request_duration_seconds_bucket`).
2. 369 `context.md`: append "O-1 must be re-taken over a sample window that starts after feature 380 deploys, before 369 is promoted to production (operator decision 2026-11-30)".
3. `merge-order.md`: a row — 369 `strategy-eval-projection` production promotion ← 380 `fix-histogram-buckets-wrong` deployed and O-1 re-measured; Resolved `No`.

**Verification**:
```bash
python3 scripts/check-context-map.py && grep -n "DURATION_BUCKETS_S" docs/patterns/observability.md && grep -n "380" docs/roadmap/features/merge-order.md docs/roadmap/features/369-strategy-eval-projection/context.md
```

---

## Deviation Log

_Populated by /sdd-execute as implementation proceeds._
