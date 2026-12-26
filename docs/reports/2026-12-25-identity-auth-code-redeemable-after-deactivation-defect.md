# Defect: A user deactivated inside the 60-second auth-code window can still redeem the code

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: security-access-control
**Environment**: dev (branch claude/identity-go-port; the Node.js service at 0db7a791 behaves the same)
**Affected service(s)**: xstockstrat-identity
**Config-only fix possible**: no

## Observed

`ExchangeAuthCode` never checks `is_active`. An OAuth authorization code issued to a user stays redeemable
for its 60-second life after an admin deactivates that user, and the exchange returns an access token and a
refresh token. `SetUserActive(false)` revokes the refresh tokens that exist at that moment; the one the
exchange inserts afterwards is not among them.

Bounded by: the access token's lifetime (`jwt.access_ttl_seconds`, 900 s by default). The new refresh token
does not extend it, because `RotateRefreshToken` requires an active user.

## Expected

The exchange refuses a code whose user is inactive with UNAUTHENTICATED `invalid_grant`, as refresh does.

## Reproduction

1. `IssueAuthCode` for an active user.
2. `SetUserActive{is_active: false}` for that user (admin scope).
3. `ExchangeAuthCode` with the code inside 60 seconds: tokens are returned.

## Evidence

- `services/xstockstrat-identity/internal/repository/oauth.go` `AuthCode`: joins `identity.users` without selecting or filtering `is_active`.
- `services/xstockstrat-identity/internal/repository/sessions.go` `RedeemAuthCode`: claims the code by hash and `consumed_at` only; `RotateRefreshToken` in the same file does check the user.

## Root cause hypothesis

The active-user check was added to the refresh path and not to the exchange path. The Go port kept this on
purpose (feature 394: preserve behavior, report defects).

## Confidence

High: read from the code, on both implementations.
