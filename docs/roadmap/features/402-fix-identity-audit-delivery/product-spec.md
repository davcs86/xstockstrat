# Product Spec: fix-identity-audit-delivery

**Type**: bug
**Severity**: SEV-2
**Created**: 2026-12-26

---

## Problem Statement

`docs/reports/2026-12-25-identity-audit-events-never-delivered-defect.md`: admin user changes and SSO links have no audit
trail, against `@AC-8 @feature-043`. `docs/reports/2026-12-25-identity-audit-stalled-ledger-parks-handlers-defect.md`: once
events are sent, a ledger that never answers would hold every admin reply.

## Functional Requirements

FR-1. The six `identity.user.*` events and `identity.external.linked` are sent to the ledger with `AppendEvent`, after the
change is stored. Admin RPCs wait for the ledger's answer; `LinkExternalIdentity` does not. A failure never fails the change.

FR-2. Payloads are a fixed list of safe fields: `acting_admin_user_id`, `target_user_id` and, by type, `roles`, `active` or
`updated_fields` (names only); for a link `user_id`, `issuer`, `outcome`. No e-mail address.

FR-3. The call has a limit of 3 seconds. When it passes, identity logs `ledger did not answer the audit append in time
(best-effort)`; any other failure keeps `ledger audit append failed (best-effort)`. Both count in `identity.audit.failures`.

FR-4. An event carries no idempotency key. The Node.js code built one from the event type, the target and the trace id. A trace
id can come from the browser, and the ledger answers a repeated key with the first event, so a reused id would hide a change.

## Affected Services

`xstockstrat-identity`. The ledger needs no change; every deploy file already sets `LEDGER_ENDPOINT` for identity.

## Fix Scope

- [x] No proto changes
- [x] No database migrations
- [x] No config key changes

## Out of Scope

- Events for changes made before this deploy: they cannot be reconstructed.
- Retrying a failed append.
- `docs/reports/2026-12-25-identity-update-password-revoke-failure-unaudited-defect.md`.
