# xstockstrat-agent — OAuth 2.1 Edge Auth

Detail moved here from `CLAUDE.md` (feature 049 Part B). Read this when touching the agent's OAuth
flow, routes, or discovery metadata.

The agent is the OAuth 2.1 **Resource Server + Authorization-Server HTTP facade** for its MCP
endpoint, and is **stateless**: all durable OAuth state (clients, auth codes, refresh tokens) lives
in `xstockstrat-identity` and is reached over gRPC (`app/client.py`). The cross-request linkage is
the HMAC-signed `txn` blob carried in URLs (`app/oauth_server.py`, signed with `JWT_SECRET` since
feature 147, which removed the dedicated `MCP_AGENT_SECRET`) and one per-request binding cookie held
by the browser (feature 407), so there is **no in-memory store** and `instance_count > 1` is safe
(FR-B13).

## Routes

Registered in `app/main.py` `build_http_app`:

| Route | Purpose |
|---|---|
| `/.well-known/oauth-protected-resource` | RFC 9728 protected-resource metadata |
| `/.well-known/oauth-authorization-server` | RFC 8414 authorization-server metadata |
| `POST /oauth/register` | RFC 7591 Dynamic Client Registration (public client). Every redirect URI must be on `agent` / `oauth.allowed_redirect_uris`; an empty list refuses registration |
| `GET /oauth/authorize` | PKCE/S256 + exact-redirect validation; signs the `txn` (valid 600 s, at most 2048 characters), sets the binding cookie and sends the browser to the UI's `/auth/oauth-approve` |
| `GET /oauth/callback` | Sends a signed `txn` to the approval page. Reads no session and issues no code |
| `POST /oauth/approve` | The only place a code is issued: a same-origin form post from the approval page with the `txn` and `decision` (see Approval) |
| `POST /oauth/token` | `authorization_code` + `refresh_token` grants (tokens in JSON body only) |
| `/` (GET/POST) | **Streamable HTTP** MCP endpoint (Claude.ai remote connector) |
| `/sse` + `/messages` | **Removed** (feature 079) — return `404 text/plain` naming the replacement URL, *before* the auth gate |

## `oidc` mode (feature 345)

In `identity` / `auth.mode` `oidc` the agent is a resource server for the issuer in `agent` / `oidc.issuer`
(`app/main.py#_handle_oidc` → `app/sso_auth.py#authenticate`); the table above applies in `local` and `both`.

- **Legacy routes**: `/.well-known/oauth-authorization-server` and the five `/oauth/*` routes stay registered but answer
  `404 text/plain` (`_legacy_only`); an identity-minted token gets `401`.
- **PRM by mode**: `local`/`both` → today's document; `oidc` → `{resource: AGENT_PUBLIC_URL, authorization_servers:
  [<issuer>], scopes_supported}`, or `503 text/plain no-store` while the issuer is invalid or empty
  (`app/oauth_metadata.py`). The UI's `/.well-known/oauth-protected-resource/agent` copy follows the same rule.
- **Token checks**: header `kid`, an RS/PS/ES `alg`, `typ` `at+jwt`, `iss` == the issuer, then the signature on a key
  from a JWKS fetched within `_JWKS_MAX_AGE_S` (3600 s, no stale grace), `aud` == `AGENT_PUBLIC_URL` (string or
  one-element list), unexpired `exp`, non-empty `sub`; then `ResolveExternalIdentity` (60 s success-only cache), all
  inside one `client.rpc_timeout_s()` budget.
- **Statuses**: `401` + `WWW-Authenticate` pointer for a missing or invalid token (`wrong_audience`, `invalid_token`);
  `403 text/plain` `not linked` / `account inactive`; `503` without `WWW-Authenticate` for `jwks_unavailable`,
  `identity_unavailable`, an invalid issuer, or an unexpected Resolve refusal.

## Approval (feature 407)

```text
application -> GET  {agent}/oauth/authorize    validate, sign txn, length cap, set binding cookie
            -> 302  {ui}/auth/oauth-approve?txn=…   session-gated; signed out -> /auth/login -> back
            -> page: redirect host, application name, Allow form, Deny form
            -> POST {agent}/oauth/approve (txn, decision)   the only place a code is issued
            -> 303  redirect_uri?code&state   |   redirect_uri?error=access_denied&state
GET {agent}/oauth/callback: signed txn -> 302 to the approval page; no session read, no code
```

The signed `txn` holds `client_id`, `redirect_uri`, `code_challenge`, `resource`, `state`, `client_name` (the
registered name: printable characters, 80 at most, the client id when empty), `exp` (Unix seconds, now + 600) and
`bind` (SHA-256 hex of the binding cookie's value). The UI checks the same HMAC with the same `JWT_SECRET` before
it shows the name and the redirect host.

**Binding cookie**: name `oauth_txn_<first 16 hex of bind>`, a random value, `HttpOnly`, `SameSite=Strict`,
`Max-Age=600`, `Secure` when `AGENT_PUBLIC_URL` is https, Path = the path of `AGENT_PUBLIC_URL` + `/oauth/approve`
(`/agent/oauth/approve` behind the ingress, which strips the prefix before the app sees the request).

`POST /oauth/approve` answers in this order; the first matching row answers. `PAGE` is the approval page for the
same `txn`.

| # | Condition | Status | Body / `Location` | `oauth.txn.rejected` | Cookie cleared |
|---|---|---|---|---|---|
| 1 | `txn` missing, not text, not ASCII, no dot / HMAC mismatch / does not decode | 400 | `invalid_request` | `malformed` / `bad_sig` / `decode` | no |
| 2 | `Origin` absent, `null`, or not the origin of `UI_BASE_URL` | 403 | `access_denied` | `bad_origin` | no |
| 3 | `exp` missing or `now >= exp` | 303 | `PAGE` | `expired` | no |
| 4 | binding cookie absent, or its SHA-256 differs from `bind` | 403 | `access_denied` | `browser_mismatch` | no |
| 5 | `decision` missing, not text, or neither `allow` nor `deny` | 400 | `invalid_request` | – | no |
| 6 | `deny` | 303 | `redirect_uri` + `error=access_denied` + `state` if non-empty | – | yes |
| 7a | no or empty `access_token` cookie; `ValidateToken` `UNAUTHENTICATED`; empty `user_id`; the token carries an `aud` claim or does not decode | 303 | `PAGE` | – | no |
| 7b | `ValidateToken` `UNAVAILABLE` / `DEADLINE_EXCEEDED` | 503 | `server_error` | – | no |
| 7c | `ValidateToken`, any other failure | 500 | `server_error` | – | no |
| 8a | `IssueAuthCode` `UNAVAILABLE` / `DEADLINE_EXCEEDED` | 503 | `server_error` | – | no |
| 8b | `IssueAuthCode`, any other failure | 500 | `server_error` | – | no |
| 9 | code issued | 303 | `redirect_uri` + `code` + `state` if non-empty | – | yes |

No row before 7 calls identity. `user_id` comes only from identity's reply; only a UI session counts (a token
issued to an application carries `aud`).

- A `txn` can be used again within its 600 s in the same browser until it is decided; each code is single-use.
- A person deactivated while their access token is still valid can approve until that token expires: identity's
  `ValidateToken` and `IssueAuthCode` do not read the active flag.
- The session rule relies on identity never writing `aud` into a first-party token.

## `aud` binding and discovery path insertion

The MCP endpoint (root Streamable HTTP) requires an **`aud`-bound JWT** (`aud` ==
`AGENT_PUBLIC_URL`); unauthenticated requests get `401` with a
`WWW-Authenticate: Bearer resource_metadata=…` discovery pointer. If identity cannot be reached in
time during token validation, the endpoint returns `503` **without** `WWW-Authenticate`, so the
client retries instead of re-authorizing; an invalid token still returns `401` with the pointer.

**RFC 8414/9728 path insertion quirk**: because `AGENT_PUBLIC_URL` has a path (`/agent`),
spec-compliant clients fetch the AS/PR metadata at
`https://<host>/.well-known/oauth-authorization-server/agent`, which lands on `xstockstrat-ui` (the
`/` catch-all), so the UI also serves that canonical metadata (UI `next.config.js` rewrites →
`/api/oauth/*`). `AGENT_PUBLIC_URL` builds all absolute discovery/endpoint URLs (in DO it is
`${APP_URL}/agent`).
