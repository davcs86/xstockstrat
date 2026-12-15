# Feature: fix-sec-8k-source

**Type**: bug
**Development Branch**: `feature/fix-sec-8k-source`
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-12-15-sec-8k-feed-sees-only-newest-100-defect.md`
**Severity**: SEV-2
**Created**: 2026-12-15
**Last Updated**: 2026-12-15

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-15 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from defect report 2026-12-15-sec-8k-feed-sees-only-newest-100 |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario(s) (`@AC-*`, C-15)
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec fix-sec-8k-source`_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

The `sec_edgar_8k` source fetches one 100-entry page of EDGAR's `getcurrent` Atom feed, so the
signal-ingest run silently sees only the newest ~75 minutes of 8-K filings in its 36 h lookback.

## Next Action

`/sdd-design fix-sec-8k-source quick` — recommended design depth (skip / quick / full) from triage; see context.md
