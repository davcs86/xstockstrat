# Defect: A backfill with no symbols is accepted and ends COMPLETED

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: misleading-status
**Environment**: dev (main-dev; the Python service at a2fca28 and its Go port behave the same)
**Affected service(s)**: xstockstrat-ingest
**Config-only fix possible**: no

## Observed

An admin `TriggerBackfill` with an empty `symbols` list returns OK and a job id. The job runs without fetching
anything and ends COMPLETED, so a caller that built an empty list by mistake is told the backfill succeeded.
Recorded from the running Python service (`backfill_refusals.json`, step `no_symbols`).

The behavior is the Python service's, kept on purpose: feature 397 ports the service without changing its logic.

## Expected

The request is refused with INVALID_ARGUMENT and no job is stored.

## Reproduction

1. As an admin, call `TriggerBackfill` with a `range` and no `symbols`.
2. Read the job: COMPLETED.

## Evidence

`services/xstockstrat-ingest/internal/testdata/golden/backfill_refusals.json:528`
>    "id": "no_symbols",

`services/xstockstrat-ingest/internal/service/backfill.go:40`
> 	job := backfill.NewJob{JobID: uuid.NewString(), Symbols: req.GetSymbols(), DataKind: backfill.KindFundamentals}

## Root cause hypothesis

Only the self-serve path checks the number of symbols.

## Confidence

high
