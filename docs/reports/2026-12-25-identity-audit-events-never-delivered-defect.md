# Defect: No admin or SSO-link audit event of the Node.js identity service ever reached the ledger

**Recorded**: 2026-12-25
**Severity**: SEV-2
**Impact type**: audit-data-loss
**Environment**: dev (Node.js service at 0db7a791). The deployed service runs the same code; its ledger was not inspected
**Affected service(s)**: xstockstrat-identity
**Config-only fix possible**: no

## Observed

Every audit event of the Node.js identity service failed before it was sent: `identity.user.created`,
`identity.user.password_updated`, the four other `identity.user.*` types and `identity.external.linked`. Each
failure was logged as `ledger audit append failed (best-effort)` with
`13 INTERNAL: Request message serialization failure: Cannot convert undefined or null to object` and counted in
`identity.audit.failures`. The admin action itself succeeded, so nobody saw an error.

## Expected

Each admin mutation and SSO link leaves an event in `ledger.events` (`@AC-8 @feature-043`).

## Reproduction

At `0db7a791`, run identity and the ledger and call `CreateUser` with admin scope. `ledger.events` has no
`identity.user.created` row.

## Evidence

- `git show 0db7a791:services/xstockstrat-identity/src/grpc/ledgerAudit.ts`: the request has no `metadata` and is cast (`req as never`), so the type checker could not object.
- The unit tests replaced the client, so no test encoded a request.
- Observed end to end on 2026-12-25: one `CreateUser` on each implementation against one ledger; only the Go one is in `ledger.events` (`docs/roadmap/features/394-identity-go-port/context.md`, step 11).

## Root cause hypothesis

Confirmed: the generated encoder iterates the required `metadata` map without a null check, and the caller
left it out.

## Resolution

The Go service (feature 394, difference (u)) sends the events. **History is not recoverable from the ledger**:
admin user changes made before the Go rollout have no event there.

## Confidence

High: observed.
