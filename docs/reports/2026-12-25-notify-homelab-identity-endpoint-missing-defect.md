# Defect: The homelab deployment gives notify no IDENTITY_ENDPOINT, so untargeted push never goes out

**Recorded**: 2026-12-25
**Severity**: SEV-2
**Impact type**: alert-not-delivered
**Environment**: staging and production on homelab (deploy/homelab/compose.yml)
**Affected service(s)**: xstockstrat-notify
**Config-only fix possible**: no

## Observed

`deploy/homelab/compose.yml` sets no `IDENTITY_ENDPOINT` for notify. `docker-compose.yml` and both
DigitalOcean specs do. notify then logs `IDENTITY_ENDPOINT unset — untargeted Web Push disabled` at boot, and
every alert without a target user skips the push channel, because the list of admins comes from identity.
Targeted pushes, Slack and email are not affected.

## Expected

notify on homelab gets `IDENTITY_ENDPOINT: xstockstrat-identity:50058`, and `render-assert.jq` fails when it is missing.

## Reproduction

1. `grep -n IDENTITY_ENDPOINT deploy/homelab/compose.yml` lists the ui and agent services only.
2. Start notify with that environment: the ERROR line above is logged.
3. Emit an alert of severity WARNING with no `target_user_id` while an admin has a push subscription: nothing is sent.

## Evidence

`services/xstockstrat-notify/internal/push/admins.go:39`
> slog.Error("IDENTITY_ENDPOINT unset — untargeted Web Push disabled")

`docker-compose.yml:231`
> IDENTITY_ENDPOINT: xstockstrat-identity:50058

`deploy/homelab/compose.yml:113`
> image: ${IMAGE_NOTIFY:?IMAGE_NOTIFY is required}

## Root cause hypothesis

The variable was not carried over when the homelab compose file was written; no assertion covers it.

## Confidence

high
