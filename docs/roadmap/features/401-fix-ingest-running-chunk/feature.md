# Feature: fix-ingest-running-chunk

**Type**: bug
**Development Branch**: `claude/friendly-newton-lgk1l3`
**GitHub Issue**: none (Issues disabled); defect report `docs/reports/2026-12-25-ingest-resume-skips-chunk-left-running-defect.md`
**Severity**: SEV-2
**Created**: 2026-12-26
**Last Updated**: 2026-12-26

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-26 | `bug-reported` → `draft` | /sdd-triage | Track C, from the defect report |
| 2026-12-26 | `draft` → `in-progress` | direct fix | Owner approved the fix; see context.md for the skipped phases |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenarios (`@AC-*`, C-15)
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

After a restart, ingest resumed only PENDING and FAILED chunks: the chunk in flight was never fetched and the job still ended
COMPLETED. Every chunk that is not COMPLETED is now resumed.

## Next Action

Merge once `xstockstrat-config` runs on Go on staging and no backfill is running, then check the resume log lines of that deploy.
