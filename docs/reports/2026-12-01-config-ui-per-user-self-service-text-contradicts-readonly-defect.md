# Defect: config-ui per-user "self-service" text contradicts the non-admin read-only notice

**Recorded**: 2026-12-01
**Severity**: SEV-3
**Impact type**: misleading-ui-text
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-ui
**Config-only fix possible**: no

## Observed

On `/config-ui/<namespace>` scoped to a user (per-user overrides), a non-admin viewer sees two contradictory messages at once: "Editing your own per-user overrides for <env>. Per-user config is self-service — you can only edit your own account's overrides, never another user's…" and, directly below, "Admin only: read-only view". The editor is in fact read-only for them.

## Expected

A non-admin sees only the "Admin only: read-only view" notice; the self-service paragraph appears only when the viewer can edit (an admin editing their own per-user overrides).

## Reproduction

1. Log in to dev as a user without the admin scope.
2. Open `/config-ui/<namespace>` with the per-user scope selected (the `user` prop set).
3. Both notices render; the Actions menu offers no Edit.

## Evidence

`services/xstockstrat-ui/src/app/config-ui/[namespace]/NamespaceEditor.tsx:368`
> {user && (

`services/xstockstrat-ui/src/app/config-ui/[namespace]/NamespaceEditor.tsx:384`
> {editGate === 'readonly' && <CardNotice>Admin only: read-only view</CardNotice>}

`services/xstockstrat-ui/src/lib/configUiBff.ts:39`
> requireAdminScope(claims);

## Root cause hypothesis

The self-service paragraph is gated on `user` alone, not on `editGate === 'edit'`. Since the config-ui BFF `setConfig` requires the admin scope for every write (per-user included), the paragraph is only true for admins. Found during feature 325 (fix-ui-gating-gaps) Steps 1+2 and recorded there as out of scope.

## Confidence

high
