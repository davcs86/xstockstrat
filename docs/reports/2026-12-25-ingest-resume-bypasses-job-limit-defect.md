# Defect: Resumed backfill jobs ignore backfill.max_concurrent_jobs

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: provider-quota-burst
**Environment**: dev (main-dev; the Python service at a2fca28 and its Go port behave the same)
**Affected service(s)**: xstockstrat-ingest
**Config-only fix possible**: no

## Observed

After a restart every job with unfinished chunks is resumed at once, each in its own task, without taking a slot of
the job limiter. With N interrupted jobs, up to N x `backfill.max_concurrent_chunks` fetches run together, and new
jobs start beside them because the limiter counts none of the resumed ones.

The behavior is the Python service's, kept on purpose: feature 397 ports the service without changing its logic.

## Expected

Resumed jobs count against `backfill.max_concurrent_jobs` like any other job.

## Reproduction

1. Set `backfill.max_concurrent_jobs` to 1 and trigger several admin backfills of more than one chunk each.
2. Restart ingest while they are unfinished.
3. Count the `BackfillBars` calls in flight: more than one job is fetching.

## Evidence

`services/xstockstrat-ingest/internal/backfill/engine.go:171`
> 	if err := e.slots.Acquire(ctx); err != nil {

`services/xstockstrat-ingest/internal/backfill/engine.go:365`
> func (e *Engine) resumeJob(jobID string) error {

`services/xstockstrat-ingest/internal/backfill/engine.go:375`
> func (e *Engine) resume(ctx context.Context, jobID string) error {

## Root cause hypothesis

Only `attempt`, the path of a newly triggered job, acquires a slot; `resume` goes straight to the chunks.

## Confidence

high
