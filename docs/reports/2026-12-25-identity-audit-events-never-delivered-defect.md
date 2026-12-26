# Defect: No admin or SSO-link audit event of the identity service reaches the ledger

**Recorded**: 2026-12-25
**Severity**: SEV-2
**Impact type**: audit-data-loss
**Environment**: dev (Node.js service at 0db7a791; the Go service of feature 394 keeps the behavior). The deployed ledger was not inspected
**Affected service(s)**: xstockstrat-identity
**Config-only fix possible**: no

## Observed

Every audit event of the Node.js identity service failed before it was sent, and the Go service sends none either: `identity.user.created`,
`identity.user.password_updated`, the four other `identity.user.*` types and `identity.external.linked`. Each
failure is logged as `ledger audit append failed (best-effort)` with
`13 INTERNAL: Request message serialization failure: Cannot convert undefined or null to object` and counted in
`identity.audit.failures`. The admin action itself succeeds, so nobody sees an error.

## Expected

Each admin mutation and SSO link leaves an event in `ledger.events` (`@AC-8 @feature-043`).

## Reproduction

Run identity and the ledger and call `CreateUser` with admin scope. `ledger.events` has no
`identity.user.created` row.

## Evidence

- `git show 0db7a791:services/xstockstrat-identity/src/grpc/ledgerAudit.ts`: the request has no `metadata` and is cast (`req as never`), so the type checker could not object.
- The unit tests replaced the client, so no test encoded a request.
- Observed end to end on 2026-12-25 against one ledger: `CreateUser` on the Node.js service left no row (`docs/roadmap/features/394-identity-go-port/context.md`, step 11).
- `services/xstockstrat-identity/internal/audit/audit.go` `Append`: writes the same line, counter and duration and calls nothing. Feature 394 preserves behavior and does not fix defects.
- `docs/runbooks/mcp-tools.md`, `admin_set_user_metadata`: says the write emits a ledger event; it does not.

## Root cause hypothesis

Confirmed: the generated encoder iterates the required `metadata` map without a null check, and the caller
left it out. In the Go service the missing delivery is deliberate, pending the decision below.

## Open decision (owner)

1. **Turn delivery on?** Until then no admin user change and no SSO link has an audit trail in the ledger, and
   `@AC-8 @feature-043` is not met.
2. **With or without `target_email`?** The Node.js code put the target's e-mail address in the payload of five
   types: `identity.user.created`, `password_updated`, `roles_updated`, `activated` and `deactivated`. Events are
   immutable, so an address written there cannot be removed; `target_user_id` identifies the account without it.

**Decided by the owner, 2026-12-26**: delivery on; `target_user_id` only, no `target_email` in any payload. The audit
call gets a time limit of a few seconds, and a ledger that does not answer in time is logged as such, apart from other
append failures. This replaces "still has no deadline" in `@AC-24 @feature-294`.

What the Node.js service built for each event, for whoever implements it: `source_service` `xstockstrat-identity`,
`stream_key` `user:<target>`, `correlation_id` the trace id, `idempotency_key` `<type>:<target>:<trace id>` (empty
without a trace id), the headers `x-user-id`, `x-access-scope` and `x-trace-id` when not empty.

| Event type | Payload |
|---|---|
| `identity.user.created`, `identity.user.password_updated` | `acting_admin_user_id`, `target_user_id`, `target_email` |
| `identity.user.roles_updated` | the same and `roles` |
| `identity.user.activated`, `identity.user.deactivated` | the same as created and `active` |
| `identity.user.metadata_updated` | `acting_admin_user_id`, `target_user_id`, `updated_fields` (names only) |
| `identity.external.linked` | `user_id`, `issuer`, `outcome` |

A tested Go client that sends these is in the history of pull request #1736 (commit `0635aa7`,
`internal/audit/audit.go`). Turning it on also makes
`2026-12-25-identity-audit-stalled-ledger-parks-handlers-defect.md` real: decide the deadline with it. Changes made
before delivery starts have no event and cannot be reconstructed from the ledger.

## Confidence

High: observed.
