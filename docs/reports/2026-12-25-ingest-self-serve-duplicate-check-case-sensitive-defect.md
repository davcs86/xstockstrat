# Defect: The self-serve duplicate check compares symbols case-sensitively

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: duplicate-provider-spend
**Environment**: dev (main-dev; the Python service at a2fca28 and its Go port behave the same)
**Affected service(s)**: xstockstrat-ingest
**Config-only fix possible**: no

## Observed

A non-admin `TriggerBackfill` for `aapl` is accepted while a job for `AAPL` is queued or running, and the reverse.
The symbol is stored and compared as sent, and the advisory lock key contains it as sent, so two spellings also take
two different locks.

The behavior is the Python service's, kept on purpose: feature 397 ports the service without changing its logic.

## Expected

A second self-serve backfill of the same symbol is refused with ALREADY_EXISTS whatever its case.

## Reproduction

1. As a non-admin user, trigger a GAPS_ONLY backfill of `AAPL`.
2. While it is queued or running, trigger one for `aapl`: it is accepted.

## Evidence

`services/xstockstrat-ingest/internal/repository/jobs.go:54`
> 		if _, err := exec(ctx, tx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "backfill:"+symbol); err != nil {

`services/xstockstrat-ingest/internal/repository/jobs.go:58`
> 			WHERE $1 = ANY(symbols) AND status = ANY($2::int[]) LIMIT 1`,

## Root cause hypothesis

`TriggerBackfill` does not normalize the symbols; `IngestSignal` does (upper case).

## Confidence

high
