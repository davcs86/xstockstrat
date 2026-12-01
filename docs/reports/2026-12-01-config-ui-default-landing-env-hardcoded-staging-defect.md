# Defect: config-ui lands on env=staging on production deployments (read-only by default)

**Recorded**: 2026-12-01
**Severity**: SEV-3
**Impact type**: wrong-default-environment
**Environment**: production (main)
**Affected service(s)**: xstockstrat-ui
**Config-only fix possible**: no

## Observed

On a production deployment (`getNativeConfigEnv()` = `production`), a bare `/config-ui` redirects to `/config-ui?env=staging`, and an unknown or missing `env` on `/config-ui/<namespace>` also falls back to `staging`. Staging is non-native there, so every admin who opens Config from the nav lands on the read-only view ("Viewing staging config is read-only here — edits are rejected by the backend"); the scope control and namespace selector keep that env, and the only way back to the native env is the env switcher link.

## Expected

The default landing environment is the deployment's native environment, so the primary deployment's admins land on an editable view.

## Reproduction

1. On a deployment with `APPLICATION_ENV=production`, log in as an admin.
2. Click the "Config" nav entry (`/config-ui`).
3. The URL becomes `/config-ui?env=staging` and the non-native read-only banner renders.

## Evidence

`services/xstockstrat-ui/src/app/config-ui/page.tsx:9`
> redirect('/config-ui?env=staging')

`services/xstockstrat-ui/src/app/config-ui/ConfigNamespaceView.tsx:23`
> unknown/missing env falls back to 'staging' (also reached by `[namespace]/page.tsx`, which has no redirect)

`services/xstockstrat-ui/src/lib/deploymentEnv.ts:8`
> native env is 'production' only when APPLICATION_ENV === 'production'

Other entry points to `/config-ui` without env: `src/components/shared/navGroups.tsx:95`, `src/components/shared/PlatformHeader.tsx:90`, `src/app/config-ui/audit/page.tsx:101`.

## Root cause hypothesis

The default env is hardcoded to `staging` instead of derived from `getNativeConfigEnv()`. Invisible to e2e because the harness's native env is staging (`e2e/config-ui/env-gate.spec.ts:6-7`); a regression test needs a harness with `APPLICATION_ENV=production`. Found during feature 384 design (round 3/4, `docs/roadmap/features/384-fix-config-ui-per-user/debate.md` O-16). Related but distinct: 384 only hides a contradicting paragraph and does not change navigation.

## Confidence

high (claims read from source; not verified on a live production session)
