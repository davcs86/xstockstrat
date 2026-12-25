# Defect: RefreshOAuthToken mints an empty audience when the client omits resource

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: auth-token-correctness
**Environment**: dev (branch claude/identity-go-port; the Node.js service at 0db7a791 behaves the same)
**Affected service(s)**: xstockstrat-identity
**Config-only fix possible**: no

## Observed

`RefreshOAuthToken` writes the request's `resource` into the `aud` claim even when it is empty. A client that
omits `resource` on refresh receives a token with `aud: ""`, which the MCP agent rejects because it requires
`aud == AGENT_PUBLIC_URL`. `ExchangeAuthCode` falls back to the resource stored with the code; the refresh has
no stored resource to fall back to, because `identity.refresh_tokens` has no such column.

The one known caller, the agent's OAuth facade, passes `resource` itself, so this is latent today.

## Expected

A refresh without `resource` keeps the audience of the original grant, or is refused. It does not return a
token that no resource server accepts.

## Reproduction

1. Complete an OAuth exchange with `resource` set.
2. Call `RefreshOAuthToken` with only the refresh token.
3. Decode the access token: `aud` is present and empty.

## Evidence

- `services/xstockstrat-identity/internal/service/oauth.go` `RefreshOAuthToken`: `s.mint(…, &req.Resource)`; compare `ExchangeAuthCode`, `audience = textOr(row.Resource, "")`.
- `services/xstockstrat-identity/migrations/004_refresh_token_client.up.sql`: adds `client_id` and `last_used_at`, no resource.

## Root cause hypothesis

The audience of a grant is not stored with its refresh token. A fix needs a migration.

## Confidence

High: read from the code and pinned by the service's tests. Preserved by the Go port (feature 394).
