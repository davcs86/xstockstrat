# Product Spec: fix-config-ui-per-user

**Type**: bug
**Defect Report**: `docs/reports/2026-12-01-config-ui-per-user-self-service-text-contradicts-readonly-defect.md`
**Severity**: SEV-3
**Created**: 2026-12-01

---

## Problem Statement

On `/config-ui/<namespace>` scoped to a user, a non-admin config-ui user sees "Editing your own per-user overrides … Per-user config is self-service — you can only edit your own account's overrides" and, directly below, "Admin only: read-only view". The editor is read-only for them, so the first message is false.

The same paragraph also renders when the viewed environment is not the deployment's native one, directly under "Viewing <env> config is read-only here — edits are rejected by the backend" — even for an admin. On a production deployment this is the default path (`/config-ui` redirects to `env=staging`, `config-ui/page.tsx:9`).

Expected: a non-admin sees only "Admin only: read-only view"; the self-service paragraph appears only when the viewer can edit **and** the viewed environment is the deployment's native environment.

## Functional Requirements

- **FR-1**: The per-user "self-service" paragraph renders only when `editGate === 'edit'` **and** the viewed environment is the deployment's native environment (`isNativeEnv`); it is hidden for `readonly`, while `loading`, and on a non-native environment.
- **FR-2**: The "Admin only: read-only view" notice behavior is unchanged (shown only for `editGate === 'readonly'`).

## Consumer Surface(s)

- **Config UI** (`/config-ui/<namespace>`, per-user scope, `xstockstrat-ui`): the self-service paragraph is hidden for non-admin viewers and for any viewer on a non-native environment.
- **Agent tools**: none — presentation-only text change; no backend or tool behavior changes.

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
- The production default-landing redirect (`config-ui/page.tsx:9`, `ConfigNamespaceView.tsx:23`) — filed as its own defect report (see context.md)
- `editGate` fail-open when `/me` fails or returns no user id (paragraph still renders; BFF rejects the write)
