# Product Spec: fix-config-ui-per-user

**Type**: bug
**Defect Report**: `docs/reports/2026-12-01-config-ui-per-user-self-service-text-contradicts-readonly-defect.md`
**Severity**: SEV-3
**Created**: 2026-12-01

---

## Problem Statement

On `/config-ui/<namespace>` scoped to a user, a non-admin viewer sees "Editing your own per-user overrides … Per-user config is self-service — you can only edit your own account's overrides" and, directly below, "Admin only: read-only view". The editor is read-only for them, so the first message is false.

Expected: a non-admin sees only "Admin only: read-only view"; the self-service paragraph appears only when the viewer can edit.

## Reproduction Steps

1. Log in to dev as a user without the admin scope.
2. Open `/config-ui/<namespace>` with the per-user scope selected (the `user` prop set).
3. Both notices render; the Actions menu offers no Edit.

## Root Cause Hypothesis

The self-service paragraph is gated on `user` alone (`NamespaceEditor.tsx:368`), not on `editGate === 'edit'`. The config-ui BFF `setConfig` requires admin scope for every write (`configUiBff.ts:39`), so the paragraph is only true for admins. Recorded out of scope in feature 325.

## Affected Services

xstockstrat-ui

## Fix Scope

- [x] No proto changes anticipated
- [x] No database migrations anticipated
- [x] No config key changes anticipated

## Acceptance Criteria

See `acceptance.feature` — the regression scenario that must fail on the buggy behavior and pass after the fix (Constitution **C-15**). Plus: existing tests pass; affected service smoke-tested on dev.

## Out of Scope

- Refactoring unrelated to the bug
- Changing BFF admin-scope requirement for per-user writes
