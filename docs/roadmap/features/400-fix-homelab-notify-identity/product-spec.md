# Product Spec: fix-homelab-notify-identity

**Type**: bug
**Severity**: SEV-2
**Created**: 2026-12-26

---

## Problem Statement

`docs/reports/2026-12-25-notify-homelab-identity-endpoint-missing-defect.md`. notify logs `IDENTITY_ENDPOINT unset —
untargeted Web Push disabled` at boot, and every alert without a target user skips the push channel.

## Functional Requirements

FR-1. notify on homelab gets `IDENTITY_ENDPOINT: xstockstrat-identity:50058`, as in `docker-compose.yml` and `.do/app*.yaml`.

FR-2. `render-assert.jq` fails with `notify-identity` when the value is missing or different.

## Affected Services

`xstockstrat-notify` (deployment only; no service code).

## Fix Scope

- [x] No proto changes
- [x] No database migrations
- [x] No config key changes

## Out of Scope

- Asserting the other services' endpoints: a service that cannot start without its endpoint fails the deploy already.
