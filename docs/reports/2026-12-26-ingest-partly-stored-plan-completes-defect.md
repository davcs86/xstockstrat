# Defect: A restart while a backfill plan is being stored leaves chunks out, and the job still ends COMPLETED

**Recorded**: 2026-12-26
**Severity**: SEV-3
**Impact type**: missing-data-reported-complete
**Environment**: dev (code reading, main-dev at 305535e8)
**Affected service(s)**: xstockstrat-ingest
**Config-only fix possible**: no

## Observed

A backfill stores its planned chunks one statement at a time, and writes `chunks_total` and the gaps-only marker after the
last one. When ingest stops in between, only the first chunks exist. The restart resumes those, and the job ends COMPLETED
although the rest of the range was never planned. A `GAPS_ONLY` job also skips its coverage check, because the marker is missing.

## Expected

The plan is stored completely or not at all, and a job without a complete plan does not end COMPLETED.

## Reproduction

Not run. Make the second `INSERT INTO ingest.backfill_chunks` of a job with 3 chunks block, stop ingest and start it again:
the job is resumed with 1 chunk.

## Evidence

- `services/xstockstrat-ingest/internal/repository/chunks.go` `InsertChunks`: one statement per chunk, no transaction.
- `services/xstockstrat-ingest/internal/backfill/engine.go` `bars`: `InsertChunks`, then `UpdateJob` with `ChunksTotal` and the marker.
- `engine.go` `resume`: works from the stored chunks only.

## Root cause hypothesis

The chunk rows and the job's totals are not written in one transaction. The window is short: a few milliseconds per chunk.

## Confidence

Medium: read from the code, not reproduced. Found in the review of feature 401, which does not change it.
