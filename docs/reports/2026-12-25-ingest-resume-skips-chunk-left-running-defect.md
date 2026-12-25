# Defect: A restart loses the backfill chunk that was being fetched, and the job still ends COMPLETED

**Recorded**: 2026-12-25
**Severity**: SEV-2
**Impact type**: missing-data-reported-complete
**Environment**: dev (main-dev; the Python service at a2fca28 and its Go port behave the same)
**Affected service(s)**: xstockstrat-ingest
**Config-only fix possible**: no

## Observed

When ingest stops while a chunk is being fetched, the chunk stays RUNNING in `ingest.backfill_chunks`. After the
restart the job is resumed with its PENDING and FAILED chunks only, so the interrupted chunk is never fetched. The
job is then set to COMPLETED if the resumed chunks succeed.

Recorded from the running Python service (`cancel_and_restart.json`, job `THIRD`): of 3 planned chunks, one
was done, one in flight and one pending at the restart. Only the pending one is fetched afterwards; the job ends
`BACKFILL_STATUS_COMPLETED` with the text `interrupted by restart` still in `error`. Its counters restart at the
resume: `chunks_completed` 1 of 3 and `bars_processed` 6 of 20 leave out the chunk that was done before.

A job whose only unfinished chunk was the running one is not resumed at all and stays FAILED. A webhook or a user
that reads the status sees a finished job with a hole in its data.

The behavior is the Python service's, kept on purpose: feature 397 ports the service without changing its logic.

## Expected

The resumed job fetches every chunk that did not finish, including one that was RUNNING when the process stopped, and does not report COMPLETED while a chunk is unfinished.

## Reproduction

1. Trigger an admin FULL backfill of one symbol that plans at least 2 chunks (`backfill.chunk_window_days` below the range).
2. Restart ingest while the first chunk is being fetched.
3. Read `ingest.backfill_chunks` and `GetBackfillStatus` after the resume: the first chunk is still status 2 (RUNNING), the job is COMPLETED.

## Evidence

`services/xstockstrat-ingest/internal/repository/chunks.go:36`
> 		WHERE job_id = $1::uuid AND status IN ($2, $3) ORDER BY range_start`, jobID, chunkPending, chunkFailed)

`services/xstockstrat-ingest/internal/repository/chunks.go:59`
> 	return all(ctx, s.pool, pgx.RowTo[string], `SELECT DISTINCT job_id::text FROM ingest.backfill_chunks WHERE status IN ($1, $2)`,

`services/xstockstrat-ingest/internal/repository/jobs.go:157`
> 		int16(backfill.StatusFailed), "interrupted by restart", int16(backfill.StatusRunning), int16(backfill.StatusQueued))

`services/xstockstrat-ingest/internal/testdata/golden/cancel_and_restart.json:620`
>       "error": "interrupted by restart",

## Root cause hypothesis

The boot reconcile fails RUNNING jobs but leaves RUNNING chunks as they are, and both resume queries select PENDING and FAILED chunks only. Resetting RUNNING chunks to PENDING in the reconcile step would close it; marketdata's upsert makes the second fetch safe.

## Confidence

high
