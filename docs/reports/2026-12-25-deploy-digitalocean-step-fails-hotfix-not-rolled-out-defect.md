# Defect: Deploy workflows fail at the DigitalOcean step, so a merged hotfix is not rolled out to production

**Recorded**: 2026-12-25
**Severity**: SEV-2
**Impact type**: other
**Environment**: production (main)
**Affected service(s)**: none of the twelve; `.github/workflows/deploy-prod.yml`, `deploy-dev.yml`, `deploy.yml`
**Config-only fix possible**: no

## Observed

Every push to `main` runs "Deploy prod", and its job "Deploy to prod / deploy" fails at the step
"Resolve app ID by spec name" with "expected exactly 1 app named <name>-production, found 0". Every
run since 2026-10-01 failed this way. In the same run "Deploy to homelab production" is skipped,
because the repository variable `HOMELAB_PRODUCTION_ENABLED` is not `true`. So the images are built
and pushed, and nothing rolls them out: the hotfix merged on 2026-12-25 (PR #1711, `f266419`) is not
deployed to production by CI.

Every push to `main-dev` runs "Deploy dev": "Deploy to dev / deploy" fails the same way
("<name>-staging, found 0") while "Deploy to homelab staging / deploy" succeeds, so the run is red
although the homelab rollout worked.

## Expected

A push to `main` rolls the built images out to the production that is in use, and the run is green
when it did. A deploy target that no longer exists is not attempted.

## Reproduction

1. Push any commit to `main` (or `main-dev`).
2. Open the "Deploy prod" (or "Deploy dev") run and its job "Deploy to prod / deploy" (or "Deploy to
   dev / deploy").

## Evidence

- "Deploy prod" run for `f2664198`: "Deploy to prod / deploy" failed, "Deploy to homelab production"
  skipped, 17 jobs succeeded.
- "Deploy prod" history: failure on 2026-10-01, 2026-10-27 (two), 2026-10-30 (two) and 2026-12-25.
- "Deploy dev" run 51674157701 (`baf38f93`) and the run for `12ef0536`: the DigitalOcean deploy
  failed, the homelab staging deploy succeeded.

`.github/workflows/deploy.yml:71`
> echo "::error::expected exactly 1 app named $APP_NAME, found $n"

`.github/workflows/deploy-prod.yml:56`
> if: vars.HOMELAB_PRODUCTION_ENABLED == 'true'

## Root cause hypothesis

The DigitalOcean apps no longer exist (or were renamed) while the workflows still require that
deploy, and the homelab production deploy that would replace it is switched off by a repository
variable. Not confirmed: the DigitalOcean account and where production runs were not visible.

## Confidence

high
