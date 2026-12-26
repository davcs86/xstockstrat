# Defect: A failed session revocation leaves a password reset applied, unaudited and reported as an error

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: security-audit
**Environment**: dev (branch claude/identity-go-port; the Node.js service at 0db7a791 behaves the same)
**Affected service(s)**: xstockstrat-identity
**Config-only fix possible**: no

## Observed

`UpdatePassword` runs two separate statements: it stores the new hash, then revokes the user's refresh tokens.
When the second fails, the RPC answers INTERNAL and returns before the audit event. The new password is
already in force, the old sessions keep their refresh tokens, and `identity.user.password_updated` is not sent.

The admin sees an error for a change that took effect. Retrying the same reset completes the revocation and
the audit.

`SetUserActive` with active false has the same shape (added 2026-12-26): the user is deactivated, the failed revocation
returns INTERNAL, and `identity.user.deactivated` is not sent.

## Expected

The hash and the revocation commit together or not at all.

## Reproduction

Make `UPDATE identity.refresh_tokens` fail (for example, a trigger that raises) and call `UpdatePassword`:
INTERNAL is returned, and `AuthenticateUser` accepts only the new password.

## Evidence

`services/xstockstrat-identity/internal/service/admin.go` `UpdatePassword`: `UpdatePasswordHash`, then
`RevokeRefreshTokens` with an early return on error, then `audit.Append`.

## Root cause hypothesis

The two statements do not share a transaction, although the two token rotations in the same service do.

## Confidence

High: read from the code. The reproduction above was not run. Preserved by the Go port (feature 394).
