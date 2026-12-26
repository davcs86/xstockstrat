# Defect: Canceling a running backfill does not stop its remaining chunks

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: provider-quota-waste
**Environment**: dev (main-dev; the Python service at a2fca28 and its Go port behave the same)
**Affected service(s)**: xstockstrat-ingest
**Config-only fix possible**: no

## Observed

The cancellation is checked once, before the first chunk of a job is fetched. `CancelBackfill` on a running job sets
it to CANCELED at once, but every planned chunk is still fetched and stored: a large backfill keeps spending provider
quota after it was canceled. Progress writes also keep changing the counters of the CANCELED job.

The behavior is the Python service's, kept on purpose: feature 397 ports the service without changing its logic.

## Expected

After a cancellation no further chunk is started; the chunks already in flight may finish.

## Reproduction

1. Set `backfill.max_concurrent_chunks` to 1 and trigger an admin backfill that plans several chunks.
2. Call `CancelBackfill` while the first chunk is being fetched.
3. Watch the `BackfillBars` calls: the remaining chunks are fetched too.

## Evidence

`services/xstockstrat-ingest/internal/backfill/engine.go:440`
> 	// Checked once, before any fetch: a cancellation that arrives later does not stop these chunks.

`services/xstockstrat-ingest/internal/backfill/engine.go:441`
> 	if r.engine.canceled.has(r.jobID) || len(chunks) == 0 {

## Root cause hypothesis

In Python all chunk tasks test the cancel set when they are created and only then wait for a chunk slot, so a later cancellation is not seen; the port keeps that order.

## Confidence

high
