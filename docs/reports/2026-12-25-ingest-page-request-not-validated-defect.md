# Defect: ListBackfillJobs and QuerySignals accept an unbounded page size and fail INTERNAL on a negative page_token

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: unbounded-response
**Environment**: dev (main-dev; the Python service at a2fca28 and its Go port behave the same)
**Affected service(s)**: xstockstrat-ingest
**Config-only fix possible**: no

## Observed

`page_size` is used as sent, without an upper limit. One request can read and return the whole of
`ingest.newsletter_signals` that the caller may see, which the service and the client hold in memory.

A negative `page_token` such as `-1` reaches PostgreSQL as `OFFSET -1`; the call fails with INTERNAL
`database error: … OFFSET must not be negative` instead of INVALID_ARGUMENT, or the first page that every other
unusable token gives.

The behavior is the Python service's, kept on purpose: feature 397 ports the service without changing its logic.

## Expected

`page_size` is capped at a documented maximum, and a negative `page_token` is treated like any other unusable token.

## Reproduction

1. Call `QuerySignals` with `page.page_size` 1000000: every visible signal comes back in one response.
2. Call `QuerySignals` with `page.page_token` `-1`: INTERNAL.

## Evidence

`services/xstockstrat-ingest/internal/service/service.go:77`
> 		p.limit = req.GetPageSize()

`services/xstockstrat-ingest/internal/service/service.go:79`
> 	if n, ok := pycompat.ParseInt(req.GetPageToken()); ok {

`services/xstockstrat-ingest/internal/testdata/golden/signals.json:1504`
>     "message": "database error: OFFSET must not be negative"

## Root cause hypothesis

`newPage` copies both values without a range check.

## Confidence

high
