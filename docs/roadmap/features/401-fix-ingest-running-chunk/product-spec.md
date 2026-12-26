# Product Spec: fix-ingest-running-chunk

**Type**: bug
**Severity**: SEV-2
**Created**: 2026-12-26

---

## Problem Statement

`docs/reports/2026-12-25-ingest-resume-skips-chunk-left-running-defect.md`. A finished job can have a hole in its data and
nothing says so.

## Functional Requirements

FR-1. On start, ingest resumes every job that has a chunk whose status is not COMPLETED, and fetches each such chunk. A job
whose stored status is CANCELED is still skipped.

## Affected Services

`xstockstrat-ingest`.

## Fix Scope

- [x] No proto changes
- [x] No database migrations
- [x] No config key changes

## Out of Scope

Both are recorded in `services/xstockstrat-ingest/docs/context-constitution-findings.md` and stay open:

- `chunks_completed` and `bars_processed` of a resumed job count the resumed chunks only.
- A restart re-runs finished jobs that have unfinished chunks.
