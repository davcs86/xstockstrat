# Product Spec: fix-listalerts-limit-cap

**Type**: bug
**Severity**: SEV-2
**Created**: 2026-12-27

---

## Problem Statement

`docs/reports/2026-12-25-notify-listalerts-limit-uncapped-defect.md`. `ListAlerts` uses any positive `limit`. A signed-in user can make
notify read, copy and serialize a whole alert history on its only database connection.

## Functional Requirements

- FR-1. `ListAlerts` reads at most 200 alerts. A larger `limit` is served as 200, without an error. Zero and negative limits still mean 50.

## Affected Services

`xstockstrat-notify`. Consumer surface: the UI, which asks for 50 in every call; no change.

## Fix Scope

- [x] No proto changes
- [x] No database migrations
- [x] No config key changes

## Out of Scope

- Paging: `page_token` is ignored, `docs/reports/2026-12-25-notify-listalerts-ignores-filter-and-paging-defect.md` (SEV-3). Until that is
  fixed, alerts older than the newest 200 cannot be read through `ListAlerts`.
- The size of one alert: `EmitAlert` limits neither title nor body.
