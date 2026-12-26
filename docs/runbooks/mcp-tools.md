# MCP Tools Reference — xstockstrat-agent

Complete reference for the forty-five tools exposed by `xstockstrat-agent` via the Model Context Protocol (MCP).
Connection setup → `services/xstockstrat-agent/claude_mcp_config.json`.

The agent also exposes one MCP **prompt** — `list_correlation_guide` (feature 197), the consolidated
guide for joining the account/position/opportunity/strategy list responses (see § Correlating list
responses under Usage Patterns) — and a server-level `instructions` string returned in the MCP
`initialize` result carrying the same join summary. A prompt is not a tool; the tool count stays
forty-five. **This runbook is a maintainer reference: a wire-connected agent cannot read it — the
correlation guidance reaches consumer agents through the tool docstrings, the `initialize`
instructions, and the `list_correlation_guide` prompt, which this file only mirrors for parity.**

---

## Transport Modes

| Mode | When to use | Config |
|---|---|---|
| `stdio` | Claude Desktop (local) — process started directly by the client | `MCP_TRANSPORT=stdio` — must be set explicitly (the shipped `claude_mcp_config.json` sets it) |
| `http` | Remote access — Claude.ai, production deployments | `MCP_TRANSPORT=http` (default when `MCP_TRANSPORT` is unset), `MCP_HTTP_PORT=9000` |

Any other `MCP_TRANSPORT` value, including an empty one, stops the agent at startup with an error
naming `MCP_TRANSPORT` and the value. Under supervisord the process then restarts in a loop and
nothing listens on :9000, so check the agent logs (there is no DO `health_check` yet). A bare
`python -m app.main` with no env now takes the http path and needs the `MTLS_*` material, so local
stdio use must set `MCP_TRANSPORT=stdio`.

> **⚠ Operator action after the feature-079 deploy.** The legacy HTTP+SSE transport is **gone**. If a
> saved connector's URL ends in `/sse`, it now returns **404** — edit that connector's URL down to the
> bare `AGENT_PUBLIC_URL` (no path suffix). That is the whole fix: a one-line client change, with **no
> re-authorization needed**. Nothing in `docker-compose.yml` or `.do/app*.yaml` has to change for the
> agent to keep serving MCP — `MCP_TRANSPORT=sse` is still accepted as a deprecated alias that logs a
> warning and starts the same server, and `MCP_SSE_PORT` still works as a deprecated fallback for
> `MCP_HTTP_PORT`. The shipped specs were moved to the new names anyway.

**Endpoints.** nginx was removed by feature 045; in the DO App Platform the agent is served under
the `/agent` route prefix (`AGENT_PUBLIC_URL = ${APP_URL}/agent`, OQ-E), and locally it is exposed
directly on port 9000.

| Path (relative to `AGENT_PUBLIC_URL`) | Purpose |
|---|---|
| `/` (GET/POST) | **Streamable HTTP** MCP endpoint — the connector URL itself |
| `GET /sse`, `POST /messages` | **Removed** (feature 079) — return `404 text/plain` naming the replacement URL, *before* the auth gate, so a stale client gets an immediate answer instead of a pointless OAuth round-trip |
| `GET /.well-known/oauth-protected-resource` | RFC 9728 discovery |
| `GET /.well-known/oauth-authorization-server` | RFC 8414 discovery (`404` in `auth.mode` `oidc`) |
| `POST /oauth/register`, `GET /oauth/authorize`, `GET /oauth/callback`, `POST /oauth/approve`, `POST /oauth/token` | OAuth 2.1 endpoints (`404` in `auth.mode` `oidc`) |

**Direct (local):** `http://localhost:9000`

**Tool catalog (UI display).** The agent serves the same forty-five tools' `name`, `description`
and `inputSchema` through the internal `AgentService.ListTools` gRPC RPC (port 50061, mutual TLS,
`xstockstrat-ui` certificate only). The UI's `/accounts/api/mcp-tools` BFF route reads it via
`AGENT_ENDPOINT` for the `/accounts/mcp-tools` page, so users can see what the agent can do without
connecting a client first. The public `GET /api/tools` route was removed (feature 360); that path
now answers 401 like any other unauthenticated request.

---

## Authentication

### stdio
No authentication required — the process is launched by the MCP client with the correct environment.

### Streamable HTTP — OAuth 2.1 (recommended, feature 049 Part B)
This is the flow in `identity` / `auth.mode` `local` (the default) and `both`. In `oidc` see the next section.
The **recommended** production method for Claude.ai. The agent is the OAuth 2.1 Resource Server +
Authorization-Server HTTP facade; `xstockstrat-identity` is the durable client/code store + token mint.
The end-to-end connect flow:

1. **Discovery** — the client `GET`s `/.well-known/oauth-protected-resource` (RFC 9728) and
   `/.well-known/oauth-authorization-server` (RFC 8414); an unauthenticated request to the **root**
   MCP endpoint returns `401` with
   `WWW-Authenticate: Bearer resource_metadata="…/.well-known/oauth-protected-resource"`, which
   triggers discovery. (`GET /sse` returns **404**, not 401 — it is a removed path, not an
   unauthenticated one, and it never reaches the auth gate.) If identity cannot be reached in time
   during token validation, the endpoint returns `503` **without** `WWW-Authenticate`, so the client
   retries instead of re-authorizing; an invalid token still returns `401` with the pointer.
2. **DCR** — `POST /oauth/register` (RFC 7591) registers a public client and returns a `client_id`, no
   secret. Every redirect URI must be listed exactly in `agent` / `oauth.allowed_redirect_uris`; an
   unlisted URI, or an empty list, answers `400 invalid_redirect_uri`. List only `https` URIs: the
   agent checks the list only, and identity accepts no other scheme.
3. **Authorize** — `GET /oauth/authorize` with `response_type=code`, `code_challenge_method=S256`
   (PKCE mandatory), `client_id`, an exact-matched `redirect_uri`, `state`, and `resource`. The agent
   signs the request into an HMAC-signed stateless `txn` blob valid for 600 seconds, sets a cookie
   that ties it to this browser, and sends the browser to the UI's approval page
   (`/auth/oauth-approve`).
4. **Approve** — a signed-out person signs in first (password or SSO). The page shows the host the
   application returns to and the application's name. **Allow** or **Deny** posts the choice to
   `/oauth/approve`; the agent reads the person from the `access_token` session cookie (identity
   `ValidateToken`) and issues a single-use auth code only for Allow. Deny returns the browser to the
   application with `error=access_denied` and no code.
5. **Token** — `POST /oauth/token` (`authorization_code` then `refresh_token`) returns an
   **audience-bound JWT** (`aud` = the agent resource URI) plus a rotating refresh token. The JWT is
   presented as `Authorization: Bearer <jwt>` on the root MCP endpoint; the agent rejects tokens whose `aud` does
   not match.

#### Rollout of the approval step (feature 407)

Applies to deployments whose `identity` / `auth.mode` is `local` or `both`.

1. **Set the allow-list first.** Set `agent` / `oauth.allowed_redirect_uris` to the exact `https` redirect
   URIs your applications use, separated by commas. The list is checked at registration only. For Claude.ai
   the candidate is the pair documented for `oidc` connectors below
   (`https://claude.ai/api/mcp/auth_callback,https://claude.com/api/mcp/auth_callback`); confirm it on dev
   before production: compare with what is already registered
   (`SELECT DISTINCT unnest(redirect_uris) FROM identity.oauth_clients;`, `docs/runbooks/operator-db-access.md`),
   add only the URIs you recognise, then register a connector and expect `201`.
2. **Deploy the agent and the UI together.** If that is not possible, deploy the agent first. With mixed
   versions authorization cannot complete until both are updated.
3. **Check it.** Add a connector: registration answers `201`, the approval page names the application and
   its host, Allow connects it, and a tool call succeeds. Repeat once with Deny.
4. **Restart an authorization that was in progress** during the deploy from the application.
5. **Rollback:** roll back the agent and the UI together and leave the allow-list as it is. The config
   migration changes a description only and can stay.

Applications that are already registered stay connected; each new authorization asks for approval. A
registration refused with "redirect_uri not in allowlist" means the URI is missing from the list; a change to
the list applies without a restart.

Limits: local `docker compose` cannot run this flow (the UI's `AGENT_PUBLIC_URL` is a container hostname
there). If single sign-on fails during an authorization, start again from the application. Several abandoned
single sign-on starts within ten minutes can exceed the request-header limit; this clears by itself when they
expire.

### Streamable HTTP — issuer tokens (`auth.mode` `oidc`, feature 345)
In `oidc` the agent accepts only access tokens from the OIDC issuer in `agent` / `oidc.issuer`, and the built-in
server above is off: its AS metadata and the five `/oauth/*` routes answer `404 text/plain`, and an identity-minted
token gets `401`. There is no DCR: each connector uses a client pre-registered at the issuer. Mode lifecycle,
cutover and rollback → `docs/runbooks/authelia-sso-cutover.md`.

**Connector setup.** Use `AGENT_PUBLIC_URL` as the connector URL and paste the client ID into the connector's OAuth
settings. `/accounts/authorized-apps` shows the deployment's IDs (from `ui` / `oidc.mcp_client_id`,
`oidc.mcp_client_id_readonly`, `oidc.mcp_client_id_claude_code`, `oidc.mcp_client_id_claude_code_readonly`; an
empty key hides its line).

| Client | Production | Staging | Redirect URIs |
|---|---|---|---|
| Claude.ai, full | `xstockstrat-mcp-claude` | `xstockstrat-staging-mcp-claude` | `https://claude.ai/api/mcp/auth_callback`, `https://claude.com/api/mcp/auth_callback` |
| Claude.ai, read-only | `xstockstrat-mcp-claude-ro` | `xstockstrat-staging-mcp-claude-ro` | same as above |
| Claude Code, full | `xstockstrat-mcp-claude-code` | `xstockstrat-staging-mcp-claude-code` | the Claude Code loopback redirect: `http` to `localhost` on a port chosen per login (observed 2026-11-28; the path was not logged) |
| Claude Code, read-only | `xstockstrat-mcp-claude-code-ro` | `xstockstrat-staging-mcp-claude-code-ro` | same as above |

The homelab registers no Claude Code client and leaves the two `oidc.mcp_client_id_claude_code*` keys empty; the
Claude Code rows are for other self-hosted deployments that register them. Claude Code cannot connect to the homelab agent in
any mode: in `local` and `both` the agent's own DCR refuses its `http` loopback redirect, which is not on the allow-list
(`400 invalid_redirect_uri`, "redirect_uri not in allowlist"), and in `oidc` the issuer has no Claude Code client. Use the Claude.ai connectors.

**Scopes.** The protected-resource document lists `scopes_supported`: `xstockstrat.read` (READ `0x01`),
`xstockstrat.write` (WRITE `0x02`), `xstockstrat.admin` (ADMIN `0x04`), `xstockstrat.trade` (TRADING `0x08`). The
granted scopes are the token's `scp` list, else its space-separated `scope`. The forwarded `x-access-scope` is
`roles_to_access_scope(roles) & scopes_to_mask(granted)`: roles stay in xstockstrat (resolved by
`ResolveExternalIdentity`, cached 60 s per issuer and subject), so a token can only narrow them, never widen them,
and a token with none of the four scopes has scope `0`.

**Responses.**
- `GET /.well-known/oauth-protected-resource` → `{resource, authorization_servers: [<issuer>], scopes_supported}`;
  `503 no-store` while `agent` / `oidc.issuer` is invalid or empty (every MCP call is then `503` too).
- `401` with the `WWW-Authenticate` pointer: missing or invalid token (RS/PS/ES algorithms only, `typ` `at+jwt`,
  `iss` = the issuer, `aud` = `AGENT_PUBLIC_URL`, unexpired, non-empty `sub`).
- `403 text/plain` `not linked` or `account inactive`: the issuer account is not linked to an xstockstrat user, or
  that user is inactive.
- `503` without `WWW-Authenticate`: the issuer's keys cannot be fetched (`jwks_unavailable`) or identity cannot be
  reached (`identity_unavailable`).

---

### Backend deadlines

Every backend gRPC call the tools make carries a fixed deadline: **10 s** by default, and **45 s** for
`run_backtest`, `screen_symbols`, `trigger_backfill` and `run_fundamentals_scan`. `list_opportunities`
keeps its own config-driven deadline (see that tool). These are code constants, not config keys.

On expiry a **read** tool raises `DEADLINE_EXCEEDED: upstream did not respond within Ns (deadline exceeded); retry shortly`.
A **write** tool raises
`DEADLINE_EXCEEDED: upstream did not respond within Ns (deadline exceeded); outcome unknown, verify before retrying` —
the write may have landed, so confirm with the matching read (`get_backfill_status`,
`get_watchlist`, or the relevant `list_*` tool) before retrying. When the server returned its own
deadline detail, that detail is passed through instead.

### Error messages

Every anticipated refusal reaches the caller as `isError=true` text `Error executing tool <name>: <GRPC_CODE>: <message>`
(tool-side validation refusals carry the bare validation message). Which backend detail is forwarded depends on the code:

- **Passed through:** `FAILED_PRECONDITION`, `PERMISSION_DENIED`, `INVALID_ARGUMENT`, `ALREADY_EXISTS`,
  `OUT_OF_RANGE`, `UNAUTHENTICATED`, `RESOURCE_EXHAUSTED`, `ABORTED`, and a server-set `DEADLINE_EXCEEDED`.
- **`NOT_FOUND`:** the tool's own literal followed by the server's hint.
- **`UNAVAILABLE`:** only `fundamentals availability unknown — grade unchanged` and
  `formula version unavailable — grade unchanged` (`manage_strategy` score) and
  `positions not published; re-confirm to retry` (`manage_offline_account`) pass through.
- **Everything else** (other `UNAVAILABLE`, `CANCELLED`, `INTERNAL`, `UNKNOWN`, unlisted codes) collapses to a fixed hint:
  `upstream unavailable; retry shortly`, `upstream call cancelled; …` or `upstream error, details withheld; report it`.
  Write tools append `outcome unknown, verify before retrying`. The withheld detail is logged at WARNING on the agent.

Still masked (the caller sees only `Error executing tool <name>`): an `httpx` status error from the `extract_*` tools and
the implicit numeric casts in the client (`float()` / `int()` of caller input).

## Tools

### `list_signal_sources`

Lists active signal sources registered in `xstockstrat-ingest`. Enriches each source with an `extractor_tool` field derived from the source type and, for a `mediated_*` source, with its `extraction_instructions`.

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `source_type` | `string[]` | No | Filter by source type(s). Omit to return all active sources. |

**Return**

```json
{
  "sources": [
    {
      "slug": "unusual_whales",
      "display_name": "Unusual Whales",
      "source_type": "mediated_simple_email",
      "config_json": { "sender_patterns": ["alerts@example.com"], "subject_patterns": ["*"] },
      "extractor_tool": null,
      "has_credentials": false,
      "reliability_weight": 1.0,
      "extraction_instructions": "Each bolded ticker with a call sweep over $1M is a buy signal.",
      "extraction_instructions_is_default": false,
      "origin": null
    }
  ]
}
```

A `mediated_*` entry carries three keys beyond the first seven (feature 355); every other source
type carries the first seven keys only:

- `extraction_instructions` — prose saying what to extract from the source's content and how to
  call `ingest_signal`. It is **always non-empty**: the source's stored text, or the platform's
  generic procedure when the source stores none. The agent follows it.
- `extraction_instructions_is_default` — `true` when the generic procedure was substituted. Tell
  the operator, who can add instructions with `manage_signal_source` (`update`).
- `origin` — the template the source was instantiated from (`template_id`, `template_version`,
  `latest_version`, `update_available`), or `null`. When a source shows the generic procedure and
  has an `origin`, the template's curated prose is `payload.extractionInstructions` in
  `list_templates`.

`extractor_tool: null` means there is no extraction tool to call — the agent reads the content
itself (the email body) and follows `extraction_instructions`. It never means there is nothing to
extract.

Source-health fields (feature 083, surfaced by feature 087): `active` (bool), `health`
(`SourceHealthStatus` enum **name**), `last_seen_at` (RFC3339, or `null` for a source that has never
fed a signal), `last_error` (string), `signals_fed` (**int64 as a JSON number** in this projection —
unlike the int64-as-string contract of `run_backtest`/`get_backfill_status`).

`extractor_tool` values:

| `source_type` | `extractor_tool` |
|---|---|
| `mediated_email_attachment` | `"extract_email_content"` |
| `mediated_linked_email` | `"extract_email_content"` |
| `mediated_simple_website` | `"extract_website_content"` |
| `mediated_authenticated_website` | `"extract_website_content"` |
| all other types | `null` |

`has_credentials` (boolean) **is** returned (feature 166) — it tells Claude whether a source has a
bearer/credential configured. The token itself and `credentials_ref` are intentionally omitted from
the response — the credential value is never exposed to Claude.

**Errors**

| Condition | Error |
|---|---|
| Ingest service unreachable | `httpx` connection error propagated |

---

### `extract_email_content`

Extracts raw text from email attachments (PDF or plain text) or gated URLs for a registered source. **Call only when the source's `extractor_tool` is `"extract_email_content"`.**

> **Credentials (feature 093):** a source registered with credentials (`has_credentials=true`) currently **raises `ToolError`** — secure per-source credential resolution is not yet supported. The platform stores secrets as `is_secret` references that the config service redacts, so there is no safe way to resolve a password here (a plaintext config credential would violate config governance and be disclosed unredacted). Only `has_credentials=false` sources are extractable today; secure resolution is a tracked follow-up (AC-3).

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `source_slug` | `string` | Yes | Slug from `list_signal_sources` |
| `attachments_b64` | `string[]` | Conditional | Base64-encoded attachment bytes (PDF or UTF-8 text). At least one of `attachments_b64` or `urls` is required. |
| `urls` | `string[]` | Conditional | URLs to fetch (for `mediated_linked_email` sources). At least one of `attachments_b64` or `urls` is required. |

**Return**

```json
{ "raw_text": "Buy NVDA at market open..." }
```

All attachments and URLs are concatenated with double newlines.

The URL fetches share one whole-call budget, `agent` / `extract.call_budget_seconds` (default `35` s,
bounds `[5,35]`, feature 314), which starts after the source lookup and the attachments. A URL that times out,
fails in transport, or is not reached before the budget expires is skipped, and the call returns a partial
result instead of the plain shape above:

```json
{
  "raw_text": "<every text gathered, attachments included>",
  "error": "PARTIAL: N of M URLs not fetched (deadline: a, transport: b)",
  "unfetched_urls": ["<the given URLs that were not fetched, in input order>"]
}
```

`deadline` counts per-request timeouts plus the URLs cut off by the budget; `transport` counts the other
transport failures. The 35 s budget is a new cap: a fetch that used to finish slowly after 35 s (a per-request
connect 10 s + read 30 s allowed up to 40 s) is now cut off. An egress refusal or an HTTP error status still
fails the whole call (rows below).

**Errors**

| Condition | Error |
|---|---|
| Neither `attachments_b64` nor `urls` provided | `ToolError: At least one of attachments_b64 or urls must be provided` |
| `source_slug` not found or inactive | `ToolError: Unknown or inactive source slug: '<slug>'` |
| Source requires credentials (`has_credentials=true`) | `ToolError: secure per-source credential resolution is not supported yet …` (feature 093 — secure resolution is a deferred follow-up) |
| PDF is password-protected (an encrypted PDF on a `has_credentials=false` source) | `ValueError` from the PDF parser |
| A `urls` entry targets a non-public address (RFC1918/loopback/link-local/metadata/CGNAT/…), a DNS-rebinding host, a non-http(s) scheme, or a redirect to any of those, or the response exceeds the configured size/redirect limits | `ToolError: content fetch refused by egress policy` (SSRF hardening, feature 207 — deliberately generic; no internal host/IP/port is leaked back to the model) |

---

### `extract_website_content`

Fetches a registered website source and returns the **whole response body** as `raw_text` (HTML, XML/Atom, JSON, …). The URL is read from the source's `config_json.url` — Claude never constructs URLs. `config_json.scrape_selector` is **not applied**: it is only a hint naming the elements of `raw_text` that hold the content; the agent reads those and follows the source's `extraction_instructions`. **Call only when the source's `extractor_tool` is `"extract_website_content"`.**

> **Credentials (feature 093):** as with `extract_email_content`, a source with `has_credentials=true` **raises `ToolError`** — secure per-source credential resolution is a deferred follow-up (AC-3). Only `has_credentials=false` sources are extractable today.

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `source_slug` | `string` | Yes | Slug from `list_signal_sources` |

**Return**

```json
{ "raw_text": "NVDA: strong buy signal..." }
```

**Errors**

| Condition | Error |
|---|---|
| `source_slug` not found or inactive | `ToolError: Unknown or inactive source slug: '<slug>'` |
| Source has no `url` in `config_json` | `ToolError: Source '<slug>' has no url in config_json` |
| Source requires credentials (`has_credentials=true`) | `ToolError: secure per-source credential resolution is not supported yet …` (feature 093) |
| The `config_json.url` (or a redirect from it) targets a non-public address, a DNS-rebinding host, or a non-http(s) scheme, or the response exceeds the configured size/redirect limits | `ToolError: content fetch refused by egress policy` (SSRF hardening, feature 207 — deliberately generic; no internal host/IP/port is leaked back to the model) |
| The fetch does not finish within the whole-call budget `agent` / `extract.call_budget_seconds` (default `35` s, feature 314) | `ToolError: DEADLINE_EXCEEDED: content fetch did not complete within Ns` (the URL is never echoed) |
| A transport failure, a per-request connect/read timeout included | `ToolError: FETCH_FAILED: <ExceptionClass>` (feature 314 — names only the exception class, never the URL) |

---

### `ingest_signal`

Ingests a trading signal into `xstockstrat-ingest`. If `conviction` meets or exceeds `agent.signal.alert_threshold` (config key, default `0.6`), an alert is automatically emitted via `xstockstrat-notify`. When `direction="watchlist"` and the response is **not** deduplicated, the `symbol` is also auto-added to the caller's system-managed signals watchlist in `xstockstrat-portfolio` (best-effort: a portfolio failure is logged at WARN and never fails the already-committed ingest). The added entry expires once every agent-recorded `direction="watchlist"` signal for that symbol has passed its `valid_until`; entries from open-ended signals (no `valid_until`) never expire, and failed or deduplicated adds do not renew the expiry. A resubmission matching an existing signal within `ingest.signals.dedup_window_hours` (source, symbol, direction, conviction, and valid_until all equal) returns the **existing** `signal_id` with `deduplicated: true` instead of inserting a new row, and both the auto-alert and the watchlist auto-add above are suppressed in that case. A symbol the platform cannot serve (OTC, or not an active tradable US equity) is refused and **not** added to the watchlist; the refusal is non-fatal — the ingest still succeeds and the result gains `watchlist_refused` (feature 282). A mistyped or newly listed ticker is refused until the next asset-set refresh (default 6h, max 24h).

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `source` | `string` | Yes | Source slug from `list_signal_sources` (validated by ingest) |
| `symbol` | `string` | Yes | Ticker symbol, e.g. `"NVDA"` |
| `direction` | `string` | Yes | One of `"buy"`, `"sell"`, `"hold"`, `"watchlist"` |
| `valid_from` | `string` | Yes | ISO 8601 datetime, e.g. `"2026-05-01T00:00:00Z"` |
| `conviction` | `float` | No | Signal confidence, `0.0`–`1.0`. Omit if unknown — ingest stores an omitted value as NULL ("not given"; invariant INGEST-4). An explicit `0.0` is stored as `0` and scored as zero confidence. **No source default is applied.** An out-of-range value (`< 0.0` or `> 1.0`) or NaN is rejected `INVALID_ARGUMENT` at the ingest boundary (not `INTERNAL`). |
| `valid_until` | `string` | No | ISO 8601 datetime — signal expiry |
| `headline` | `string` | No | Short summary for display |
| `raw_url` | `string` | No | Source URL for attribution |
| `tags` | `string[]` | No | Free-form tags, e.g. `["unusual_options", "large_sweep"]` |

**Return**

```json
{ "signal_id": 42, "deduplicated": false }
```

`watchlist_refused` is present **only when non-empty** — a `direction="watchlist"` auto-add whose symbol was refused:

```json
{ "signal_id": 43, "deduplicated": false,
  "watchlist_refused": [{ "symbol": "CRTD", "reason": "UNSERVABLE_REASON_OTC" }] }
```

`reason` is `"UNSERVABLE_REASON_OTC"` or `"UNSERVABLE_REASON_NOT_TRADABLE"`.

**Errors**

| Condition | Error |
|---|---|
| Unknown `source` slug | `invalid argument` (INVALID_ARGUMENT) from ingest |
| `valid_from` missing | `invalid argument` (INVALID_ARGUMENT) from ingest |
| `conviction` out of range (`< 0.0` or `> 1.0`) or NaN | `invalid argument` (INVALID_ARGUMENT) from ingest |
| Auto-alert emission fails | Warning logged; signal is already ingested — not rolled back |
| Watchlist auto-add fails (`direction="watchlist"`), including a portfolio `INVALID_ARGUMENT` on the signal provenance | Warning logged; signal is already ingested — the add is best-effort and never rolled back; a provenance validation failure drops the whole auto-add |
| Watchlist auto-add symbol is unservable (OTC, or not an active tradable US equity) | Not an error — the symbol is skipped (not added), the ingest still succeeds, and the result carries `watchlist_refused` |
| `deduplicated: true` in the response | Not an error — both the auto-alert and the `direction="watchlist"` watchlist auto-add are intentionally suppressed for this submission, so it also does not renew the entry's expiry |

---

### `emit_alert`

Emits an alert directly via `xstockstrat-notify`. Use for system-level alerts or notifications not tied to an ingested signal. Sends no security metadata (no shared secret, no admin `x-access-scope`): `EmitAlert` is an internal-service-caller RPC that is intentionally **not** role-gated (feature 092) — its trust boundary is the private network plus the agent's OAuth edge, and every caller (agent + internal service loops) is unauthenticated at the RPC layer. The alert's recipient is always derived from the OAuth-authenticated caller's own verified identity or an explicit system-wide broadcast (feature 111); a broadcast's Web Push device notification reaches admin-role devices only (feature 242) — the caller can no longer address an alert to an arbitrary other user.

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `severity` | `string` | Yes | Alert severity: `"info"`, `"warning"`, `"error"`, `"critical"` (unknown values coerce to `"info"`) |
| `category` | `string` | Yes | Alert category, e.g. `"signal"`, `"system"` |
| `title` | `string` | Yes | Short alert title |
| `body` | `string` | Yes | Alert body text |
| `broadcast` | `bool` | Yes | `true` sends a system-wide broadcast (`target_user_id=""` on the wire, unchanged semantic); `false` addresses the alert to the OAuth-authenticated caller's own derived identity. With `true` the in-app stream/history reaches every user, but the Web Push device notification reaches admin-role users only (feature 242). No default — omitting it is a schema error. |
| `source_service` | `string` | No | Emitting service name (default `"xstockstrat-agent"`) |
| `context` | `object` | No | Structured JSON context stored + fanned out with the alert (feature 087) |
| `tags` | `string[]` | No | Tags for filtering/grouping (feature 087) |
| `correlation_id` | `string` | No | Id to correlate related alerts (feature 087) |

**Return**

```json
{ "alert_id": "3f9a1c2e-7b0d-4e5a-9c1f-2a6b8d0e4f11" }
```

Unknown `severity` strings are silently coerced to `"info"` (valid values: `info`, `warning`,
`error`, `critical`). `title` and `body` are required and non-blank — an empty or whitespace-only
title or body is rejected `INVALID_ARGUMENT` by notify before the alert is persisted or delivered.

**Errors**

| Condition | Error |
|---|---|
| Empty or whitespace-only `title` or `body` | `invalid argument` (INVALID_ARGUMENT) from notify |
| No verified OAuth claims on the request, when `broadcast=false` | `ToolError` — Streamable HTTP transport required |
| Notify service unreachable | `httpx` connection error propagated |

---

### `run_backtest`

Triggers a backtest via `xstockstrat-analysis`. `strategy_id` must be a **registered** strategy definition — the run executes that definition (the client sends `strategy_id_ref == strategy_id`) so it earns fingerprinted evidence toward the strategy's derived headline grade (feature 065). An unregistered id returns `NOT_FOUND`; the legacy ad-hoc SMA-crossover path is no longer reachable from the agent.

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `strategy_id` | `string` | Yes | Strategy identifier, e.g. `"sma_crossover"` |
| `symbols` | `string[]` | Yes | Ticker symbols to backtest, e.g. `["NVDA", "AAPL"]` |
| `initial_capital` | `float` | No | Starting capital in USD (default `100000.0`) |
| `start` | `string` | No | ISO date/datetime lower bound of the evaluation window (feature 071), e.g. `"2024-01-01"` or `"2024-01-01T00:00:00Z"` |
| `end` | `string` | No | ISO date/datetime upper bound of the evaluation window |

**The evaluation window (feature 071)**

Supply **both** `start` and `end` to get a reproducible run: the same strategy, symbols, and
window return the same numbers on any calendar day, so results are comparable across strategies
and across days. Omit them and the analysis service applies its rolling default — a window ending
"now", bounded by `analysis.backtest.max_range_days` — whose results drift as the calendar moves.
Either bound may be given alone; the other keeps its default.

`start`/`end` bound the **evaluation** window, not the fetch. Analysis reaches back *before*
`start` for as many bars as the strategy's indicators declare they need, so the whole requested
window is evaluated fully warm and no trade opens before `start`. Two consequences worth knowing:

- If stored history does not reach back far enough to warm the indicators, the run returns
  `BACKTEST_STATUS_INSUFFICIENT_DATA` with `coverage_gaps` covering the **pre-window** span —
  not the window you asked for. Fill it with `trigger_backfill`, then re-run.
- An `INSUFFICIENT_DATA` run with **empty** `coverage_gaps` is never a backfill case (feature 275).
  A symbol that could not be evaluated — an upstream RPC error or an unexpected exception — gets
  `no_trade_reason: NO_TRADE_REASON_EVALUATION_FAILED` and a `warnings` entry
  `backtest symbol <SYM> not evaluated: <CODE>`. A formula that indicators refuses to run for the
  strategy owner is `NO_TRADE_REASON_FORMULA_ERROR` with the same warning, `<CODE>` being
  `PERMISSION_DENIED` (admin caller, or another indicators refusal) or `NOT_FOUND` (owner). Either
  makes an otherwise trade-less run `BACKTEST_STATUS_INSUFFICIENT_DATA`. Act on `<CODE>`:
  `UNAVAILABLE`, `DEADLINE_EXCEEDED` or `RESOURCE_EXHAUSTED` → rerun later; `PERMISSION_DENIED`,
  `NOT_FOUND` or a Python exception name (e.g. `ValueError`) → report it. A partly failed run that
  still traded stays `BACKTEST_STATUS_OK` and carries the same rows and warnings for the failed
  symbols.
- A strategy that references `VWAP` alongside a longer indicator will see its VWAP values shift
  versus an unwindowed run: VWAP is an expanding average anchored at the first fetched bar, so
  the prefix moves its anchor. Deterministic, but not equal to the rolling-default run.

Both bounds set with a span over `analysis.backtest.max_range_days` (default 730) is rejected with
`INVALID_ARGUMENT` rather than silently clamped. A `start` after `end` is rejected client-side.

**Scoring is technical-only (feature 097).** A strategy's backtest score comes from its technical
rules alone — `run_backtest` sends no signal parameters, and the analysis service no longer blends
newsletter `signal_sources`/`signal_weight` from `strategy_params` into a strategy's per-bar
conviction. Under Option 2 a signal is a **universe + independent queue ranking axis** (surfaced by
the Decide → Opportunities queue), never an input to a strategy's own score, so no signal is counted
twice. This does **not** touch `screen_symbols`' signal-blend params (below — the screener still
blends) or `manage_strategy`'s `signal_params` (the live-loop symbol universe).

**Return**

Two parts, as MCP **content blocks** (feature 072) — not a single JSON object:

1. A **text block** carrying a compact JSON summary. This is what the model reads.
2. When there is detail to attach, one **embedded `application/json` resource** carrying the
   **complete** `BacktestResult`, at
   `xstockstrat:///backtest/<backtest_id>/result.json`.

The summary:

```json
{
  "backtest_id": "bt-9f2c1a",
  "strategy_id": "sma_crossover",
  "status": "BACKTEST_STATUS_OK",
  "completed_at": "2026-07-27T14:03:11Z",
  "total_return": 0.152,
  "annualized_return": 0.221,
  "sharpe_ratio": 1.24,
  "max_drawdown": 0.081,
  "win_rate": 0.55,
  "total_trades": 42,
  "profit_factor": 1.8,
  "initial_capital": 100000.0,
  "coverage_gaps": [
    { "symbol": "AAPL", "timeframe": "TIMEFRAME_1DAY", "bars_have": "120", "bars_need": "504" }
  ],
  "diagnostics": [
    {
      "symbol": "AAPL",
      "no_trade_reason": "NO_TRADE_REASON_ENTRY_NEVER_TRUE",
      "fundamentals_gap": "FUNDAMENTALS_GAP_UNSPECIFIED",
      "bars_total": 504,
      "warmup_bars": 50
    }
  ],
  "attachments": [
    { "uri": "xstockstrat:///backtest/bt-9f2c1a/result.json", "mime_type": "application/json" }
  ]
}
```

Note `"bars_have": "120"` — 64-bit integers render as JSON **strings**, 32-bit ones as numbers
(`total_trades` above). Do not assume a numeric-looking field is a number.

**What stays inline vs. what moves.** The summary keeps everything needed to diagnose the common
failure — the headline metrics, any `coverage_gaps`, and per symbol its `no_trade_reason`,
`fundamentals_gap`, `bars_total` and `warmup_bars` — so a 0-trade run is explainable **without
opening the attachment**.
What moves to the attachment is the bulk: the full per-bar `diagnostics` (OHLCV, computed indicator
values, warm-up flag, per-bar decision) and the full `trades` list. The same int64-as-string rule
applies there, e.g. `volume`.

**No-attachment case.** A run with no diagnostics and no trades — typically
`BACKTEST_STATUS_INSUFFICIENT_DATA` — returns the summary block only, with `"attachments": []`. Its
`coverage_gaps`, `warnings` and per-symbol diagnostics are inline, so the summary is the whole
result. An all-failed run has `coverage_gaps: []` but non-empty diagnostics with
`NO_TRADE_REASON_EVALUATION_FAILED` or `NO_TRADE_REASON_FORMULA_ERROR`, plus their `warnings`. The
rule is about content, not status: any run with nothing to attach behaves this way. An
`INSUFFICIENT_DATA` run persists no detail, so these rows and warnings live only in this response
and analysis memory; they are lost on an analysis restart or a Past-Runs reload.

**Degradation.** Whether an attachment is surfaced is client-dependent and outside this platform's
control, so the summary always stands on its own, and `attachments` names what exists (uri +
mime type) even if your client renders no download affordance. If attachment construction fails the
tool still **succeeds** — the backtest ran — and the summary gains an `attachments_error` string.

**Fundamentals refusal (feature 215).** Applies when `analysis.backtest.fundamentals.enabled` is on
and the strategy **requires fundamentals** (a `kind='fundamental'` operand, or a custom formula
declaring `fundamental_inputs`). A symbol with no usable filing before each evaluated bar is then
**refused instead of evaluated**:

- Its diagnostic carries `no_trade_reason: NO_TRADE_REASON_FUNDAMENTALS_UNAVAILABLE` plus
  `fundamentals_gap`: `FUNDAMENTALS_GAP_ETF`, `FUNDAMENTALS_GAP_NOT_ETF`, or
  `FUNDAMENTALS_GAP_UNSPECIFIED` when the label is unknown. The label comes from marketdata's
  cache-only `GetEtfFlags`.
- It gets no trades and no evidence cell, and one refused symbol makes the run
  `BACKTEST_STATUS_INSUFFICIENT_DATA`.

A refused symbol is never the silent `NO_TRADE_REASON_ENTRY_NEVER_TRUE` no-signal it used to be. A
fundamentals fetch **outage** is not a refusal: the symbol gets no reason 5 and no cell, and the
run gains a `warnings` entry `fundamentals fetch failed for <SYM> — rerun`.

**Errors**

| Condition | Error |
|---|---|
| Unknown `strategy_id` | `strategy not found` (NOT_FOUND) from analysis |
| `start` after `end` | `ToolError` raised by the client before any RPC |
| Window span over `analysis.backtest.max_range_days` | `INVALID_ARGUMENT` from analysis |
| Backtest evaluation exceeds `analysis.backtest.max_duration_seconds` (default 300 s; 0 = no limit) | `DEADLINE_EXCEEDED` `backtest exceeded Ns deadline` — narrow the range or symbols; do not retry immediately (the compute thread keeps running) |
| marketdata re-served a bar page, or bar pagination hit its page cap | `FAILED_PRECONDITION` `backtest bar series incomplete: …` — retrying will not fix it; report it |
| History too short to warm indicators before `start` | `BACKTEST_STATUS_INSUFFICIENT_DATA` result with `coverage_gaps` (not an RPC error) |
| Fundamentals-requiring strategy on a symbol with no usable fundamentals (e.g. an ETF) | `BACKTEST_STATUS_INSUFFICIENT_DATA` result with `NO_TRADE_REASON_FUNDAMENTALS_UNAVAILABLE` + `fundamentals_gap` on that symbol (not an RPC error) |
| Analysis service unreachable | `httpx` connection error propagated |

Through the agent, the MCP 60 s tool cap fires before any server deadline above 60 s (the default is
300 s), so agent users see the `backtest exceeded Ns deadline` message only when the limit is below
60 s, and only once feature 273's error pass-through lands.

---

### `screen_symbols`

Scans an explicit universe of symbols via `xstockstrat-analysis` `ScreenSymbols` (feature 060) and returns ranked candidates. **Read-only** — sends no admin `x-access-scope` (and no other security metadata). Symbols are passed explicitly; there is no watchlist resolution in this tool.

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `symbols` | `string[]` | Yes | Explicit ticker list to screen, e.g. `["NVDA", "AAPL"]` |
| `criteria` | `object[]` | No | Criterion dicts; each key set: `ref_name`, `kind` (`"SCREEN_KIND_FUNDAMENTAL"` \| `"SCREEN_KIND_TECHNICAL_FORMULA"` \| `"SCREEN_KIND_TECHNICAL_INDICATOR"` \| `"SCREEN_KIND_SIGNAL"`), `metric_name`, `op` (e.g. `"COMPARATOR_GTE"`, `"COMPARATOR_BETWEEN"`), `threshold`, `threshold_high`, `weight`, `hard_filter`, and — for technical kinds — a `component` dict |
| `signal_sources` | `string[]` | No | Signal source names for the signal-blend kind |
| `signal_weight` | `float` | No | Share of score from signals (default `0.0`) |
| `technical_weight` | `float` | No | Share of score from technicals (default `1.0`) |
| `min_conviction` | `float` | No | **Honored as a hard floor** (feature 090): results whose relative-conviction `score` is below the entry threshold for this `min_conviction` (`max(0.5 + min_conviction·0.5, 0.55)`, the same transform a backtest applies) are dropped. `coverage_gaps` are unaffected. Default `0.0` (no floor). |
| `rank_limit` | `int` | No | Cap on returned results; `0` ⇒ analysis-side default (`analysis.screener.default_rank_limit`) |

`kind` and `op` accept either the enum name (string) or a numeric value. For technical kinds,
supply a `component` dict (same shape as a strategy component: `ref_name` / `kind`
(`"builtin"`|`"formula"`) / `indicator` / `formula_id` / `params`); the wrapper maps it via
`_build_component` and sends it, so `SCREEN_KIND_TECHNICAL_FORMULA` /
`SCREEN_KIND_TECHNICAL_INDICATOR` criteria are **scored** (feature 090). An unknown fundamental
`metric_name` — a typo of a closed field, or an open metric that no scanned symbol carries — is
**rejected with `INVALID_ARGUMENT`** (only enforceable when fundamentals are available at all —
see the `status` note below for when they aren't).

**Return**

```json
{
  "results": [
    { "symbol": "NVDA", "score": 0.91, "criterion_scores": { "pe": 1.0 }, "passed": true, "score_unavailable": false, "status": "SCREEN_RESULT_STATUS_OK" }
  ],
  "coverage_gaps": [ { "symbol": "TSLA", "timeframe": "TIMEFRAME_1DAY", "bars_have": "5", "bars_need": "50" } ]
}
```

`status` is the `ScreenResultStatus` name (`SCREEN_RESULT_STATUS_OK` | `SCREEN_RESULT_STATUS_INSUFFICIENT_DATA`). A symbol is `SCREEN_RESULT_STATUS_INSUFFICIENT_DATA` (`passed: false`, no score, absent from `criterion_scores`) whenever a requested criterion could not be evaluated for lack of underlying data — too few bars for a technical criterion, **or** the fundamentals source (FMP) being disabled/erroring/quota-exhausted while a fundamental criterion was requested (bug fix: a scan used to report these as `OK`/`passed: true` with the criterion simply missing from `criterion_scores`, indistinguishable from a candidate that genuinely passed). `coverage_gaps` covers **only the bars case** — each entry carries `timeframe` (enum name) and `bars_have`/`bars_need` (int64 as JSON **strings**, matching `run_backtest`) — a fundamentals-unavailable result has no `CoverageGap` (that message is bars-specific) and so never appears there. When fundamentals ARE available for the batch but a specific symbol's value is still missing (e.g. the source omitted that symbol), only that symbol's hard-filter criteria fail closed (`passed: false`) — its `status` stays `OK` since it isn't a whole-batch outage. Gaps are computed **before** `rank_limit` truncation (feature 090), so an under-covered symbol ranked below the cut still appears. `score_unavailable: true` means the row has no comparable score and is unranked. Three row kinds carry it: an **evaluation fault** (`status` `OK`, `passed: false` — the symbol was not evaluated, which is different from a failed screen; the rest of the scan completes); a data-less row with a hard filter (`passed: false`); and a data-less soft-only row (feature 144, `passed: true`). Filter candidates on `passed`. Un-evaluated rows carry score `0.0`, so `min_conviction > 0` also removes them and `rank_limit` may cut them (they rank last); a dropped or cut row's only trace is then the server log.

**Errors**

| Condition | Error |
|---|---|
| Over-cap universe (> `analysis.screener.max_universe_size`) | Truncated analysis-side |
| Unknown fundamental `metric_name` (typo, or absent from every scanned symbol) when fundamentals are available | `INVALID_ARGUMENT` |
| Unknown component `kind` (not `builtin`/`formula`/`fundamental`) | `ToolError` client-side, before the gRPC call |
| Analysis service unreachable | gRPC error propagated |
| A per-symbol evaluation fault (non-RPC exception for one symbol) | No call error; that symbol returns `status OK`, `passed: false`, `score_unavailable: true` (the rest of the scan completes) |

---

### `manage_strategy`

Registers, updates, deactivates, or **reactivates** a stored strategy definition in `xstockstrat-analysis`.
**Admin-scoped write** — forwards the **caller's real derived** `x-access-scope` (feature 092; was a
hardcoded admin scope); a non-admin is rejected `PERMISSION_DENIED` by the analysis `ManageStrategy`
gate.

> **Lifecycle is reversible (feature 089).** `deactivate` sets `active=false`; `reactivate` sets it
> back to `true` and **re-validates the stored definition** (so a reactivate can fail
> `INVALID_ARGUMENT` if a referenced formula went missing while the strategy was retired). `register`
> is strict — re-registering an existing `strategy_id` (active *or* deactivated) returns
> `ALREADY_EXISTS` and **drops** the submitted definition (it does not overwrite); use `update` to
> revise, or `reactivate` to bring one back.

> **`update` is a PARTIAL MERGE (feature 070).** Only the fields you actually pass are changed;
> everything else is preserved server-side. Tuning one parameter is therefore safe:
>
> ```python
> manage_strategy(operation="update", strategy_id="range_mr_v3", cooldown_days=45)
> ```
>
> leaves `components`, `entry_rule`, `exit_rule` and `display_name` untouched. **Before feature 070
> this wiped them**, because the tool defaulted the omitted fields to `""`/`[]` and sent them.
>
> Use [`get_strategy`](#get_strategy) to read the current definition first, and `clear_fields` to
> erase something deliberately — a field you simply don't pass is *preserved*, not cleared, so
> erasure has to be explicit.

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `operation` | `string` | Yes | `"register"`, `"update"`, `"deactivate"`, `"reactivate"`, or `"score"` (manual headline-grade refresh, feature 283 — takes only `strategy_id`; see below) |
| `strategy_id` | `string` | Yes | Lowercase/underscore identifier, e.g. `"sma_crossover"` |
| `display_name` | `string` | No | Human-readable name |
| `components` | `object[]` | No | `{ref_name, kind ("builtin"\|"formula"\|"fundamental"), indicator, formula_id, params, source_symbol, fundamental_metric}`. `source_symbol` (optional, feature 152) — a fixed benchmark/reference ticker (e.g. `"VOO"`) the component is computed on instead of the evaluated symbol, aligned onto the evaluated symbol's timeline (cross-symbol "market-regime" gates); empty = evaluated symbol. `fundamental_metric` (feature 198) — required when `kind="fundamental"`; one of `market_cap`, `pe_ratio`, `pb_ratio`, `dividend_yield`, `eps`, `beta`, `roe`, `debt_to_equity`, `price`, `year_high`, `year_low`. The operand resolves point-in-time (latest filing with `filed_date < bar_date`, T+1, carried forward; holds before the first filing — no look-ahead). Requires the symbols' fundamentals history backfilled (`trigger_backfill data_kind="fundamentals"`) and `analysis.backtest.fundamentals.enabled` ON. Normalized uppercase/trim server-side; scoring-relevant (enters the definition fingerprint). |
| `entry_rule` | `string` or `object` | No | Condition tree as a JSON string **or** a JSON object (dict) — a dict is serialized to the canonical JSON string before forwarding |
| `exit_rule` | `string` or `object` | No | Condition tree as a JSON string **or** a JSON object (dict) — a dict is serialized to the canonical JSON string before forwarding |
| `signal_params` | `object` | No | Optional signal-weighting params |
| `cooldown_days` | `int` | No | Per-symbol re-entry cooldown in calendar days. Omit → platform default (31); `0` → no cooldown; negative rejected |
| `exit_cooldown_days` | `int` | No | Per-symbol minimum holding period in calendar days before `exit_rule` may fire a sell. Omit → platform default (0, no minimum hold); `0` → no minimum hold (current behavior); negative rejected |
| `denied_symbols` | `string[]` | No | **Entry-only** deny list (feature 132) — normalized-uppercase symbols the strategy never evaluates for entry; a held position on a denied symbol still exits. Omit to leave unchanged; pass `[]` (or `clear_fields`) to clear |
| `signal_eligible` | `bool` | No | Whether the platform-wide active-signal term joins the strategy's live universe (feature 132; default `false`). `true` alongside a non-empty `signal_params.symbols` allowlist is rejected `INVALID_ARGUMENT` (the allowlist is already an explicit override) |
| `sector_param_overrides` | `object[]` | No | Per-sector component-param overrides (feature 217): `{component_ref, param_name, default_value, by_sector: {"<SECTOR>": value}}` with sectors `ENERGY`, `MATERIALS`, `INDUSTRIALS`, `CONSUMER_DISCRETIONARY`, `CONSUMER_STAPLES`, `HEALTH_CARE`, `FINANCIALS`, `TECHNOLOGY`, `COMMUNICATION_SERVICES`, `UTILITIES`, `REAL_ESTATE`. `default_value` (mandatory) applies to unclassified symbols/bars. Backtests resolve the sector as-of each bar; live surfaces use the current sector. Works on fundamentals-input formula params (e.g. `fscore.de_bad`). Params only — rule thresholds are not overridable. Unknown sector → error; invalid ref/param → `INVALID_ARGUMENT`. Scoring-relevant (enters the fingerprint) |
| `clear_fields` | `string[]` | No | Field names to **erase** on `update`, e.g. `["exit_rule"]`. The only way to blank a rule or revert `cooldown_days` to the platform default. If a field is **both** supplied a value and named here, the value wins and the clear is silently dropped — to erase, name it in `clear_fields` **alone** (a supplied empty-object rule `{}`/`"{}"` is not a clear; the server rejects a contentless rule `INVALID_ARGUMENT`) |

**Return**

```json
{ "strategyId": "sma_crossover", "displayName": "SMA Crossover", "active": true }
```

**Errors**

| Condition | Error |
|---|---|
| Invalid definition (unknown indicator, bad rule JSON, undefined ref_name) | `invalid argument` (INVALID_ARGUMENT) |
| Negative `cooldown_days` | `invalid argument` (INVALID_ARGUMENT) |
| Negative `exit_cooldown_days` | `invalid argument` (INVALID_ARGUMENT) |
| `signal_eligible=true` with a non-empty `signal_params.symbols` allowlist (feature 132) | `invalid argument` (INVALID_ARGUMENT) |
| `update` with no fields and no `clear_fields` | `ToolError` raised client-side, before any RPC |
| An `update` that would empty `components` or blank a rule without naming it for erasure | `invalid argument` (INVALID_ARGUMENT) — the server refuses; the message names `update_mask` as the escape hatch |
| `update`/`deactivate`/`reactivate` on unknown strategy | `strategy not found` (NOT_FOUND) |
| `deactivate` on the fundamentals blend strategy (feature 186) | `the fundamentals blend strategy cannot be deactivated; it is a protected platform resource` (FAILED_PRECONDITION) |
| `register` on an existing strategy_id (active or deactivated) | `strategy already exists` (ALREADY_EXISTS) |
| `score` with any argument besides `strategy_id` (including `clear_fields=[]`) | `ToolError` `manage_strategy(operation='score') accepts only strategy_id; got: …` raised client-side, before any RPC |
| `score` on a strategy that is missing or not yours | `strategy not found or not owned` (PERMISSION_DENIED); no grade is written |
| `score` with no eligible evidence | `no eligible evidence — run a backtest` (NOT_FOUND); the stale grade is cleared |
| `score` where every evidence symbol was excluded by the fundamentals guard | `no eligible evidence — all evidence symbols excluded (fundamentals unavailable: …)` (NOT_FOUND); the stale grade is cleared |
| `score` when a referenced formula is not readable and no evidence exists for a readable version | `no eligible evidence — formula <ids> is not readable and no evidence was recorded for a readable version; …` (NOT_FOUND); the stale grade is cleared |
| `score` while fundamentals availability is unknown | `UNAVAILABLE: fundamentals availability unknown — grade unchanged` (passed through verbatim) |
| `score` while a referenced formula's version cannot be read (fundamentals gate off) | `UNAVAILABLE: formula version unavailable — grade unchanged` (passed through verbatim) |
| `score` while an analysis store is down | `UNAVAILABLE: upstream unavailable; outcome unknown, verify before retrying` (the store-down detail is logged on the agent) |
| `score` exceeds the 45 s budget | `DEADLINE_EXCEEDED: upstream did not respond within 45s (deadline exceeded); outcome unknown, verify before retrying` |

**Effect on the derived grade.** Changing a scoring-relevant field (`components`, rules,
`cooldown_days`, `exit_cooldown_days`, `signal_params`) changes the strategy's definition
fingerprint, so its derived grade is cleared until a fresh backtest supplies new evidence. A
rename does **not** — the fingerprint excludes `display_name`.

**`score` (feature 283).** `manage_strategy(operation="score", strategy_id=...)` is the manual
headline-grade refresh (analysis `ScoreStrategy`). It is **owner-scoped, not admin-gated**: it
forwards the caller's `x-user-id` and acts only on the caller's own strategy. It takes **only**
`strategy_id`; any other argument is rejected client-side before any call. It recomputes the grade
from the strategy's stored backtest evidence, **persists** it, and emits an
`analysis.strategy.scored` ledger event. Any time range is **ignored** — the whole eligible
evidence base is used. Unlike the other operations, it returns **snake_case**:

| Field | Meaning |
|---|---|
| `strategy_id` | The scored strategy |
| `overall_score` | Headline score (double) |
| `component_scores` | Per-component scores (map: `sharpe`, `drawdown`, `win_rate`) |
| `rating` | `A`/`B`/`C`/`D`/`F` |
| `evidence_symbols` | **Count** (int) of distinct symbols contributing eligible evidence cells |
| `evidence_days` | Total trading days of evidence across those symbols |
| `provisional` | `true` when the evidence is below the symbol/day floor |
| `origin` | Template provenance (feature 224); present only when the strategy was instantiated from a template |
| `excluded_symbols` | Symbols left with **no surviving evidence cell**. `[]` when the strategy is not fundamentals-guarded or `analysis.backtest.fundamentals.enabled` is off, so `[]` does **not** mean "the guard ran and found nothing". `null` when analysis did not report it (the `x-score-excluded-symbols` trailer was missing or unparseable). A non-empty list names the excluded symbols |

```json
{ "strategy_id": "fundamentals_macd_blend", "overall_score": 0.71, "component_scores": {"sharpe": 0.64},
  "rating": "B", "evidence_symbols": 2, "evidence_days": 756, "provisional": false,
  "excluded_symbols": ["SCHD"] }
```

`score` runs under the **45 s** budget. The server's worst case is
`ceil(symbols / 4) × 8 pages × 10 s` for the point-in-time fundamentals fan-out
(`_INTERACTIVE_DERIVATION_CONCURRENCY`, `_MAX_FUND_PAGES`, `_FUND_PAGE_TIMEOUT_SECONDS` in the
analysis servicer). A deadline before the persist leaves the grade unchanged, but the outcome is
unknown to the caller: verify with `list_strategies` before retrying.

---

### `get_strategy`

Reads a stored strategy's full definition from `xstockstrat-analysis`. Read-only; not admin-scoped
(matching the `GetStrategy` RPC, which the non-admin strategy detail page also uses).

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `strategy_id` | `string` | Yes | The strategy identifier, e.g. `"range_mean_reversion_v3"` |

**Return**

Snake_case keys, matching `manage_strategy`'s input, so a fetch → edit → resend round-trip works
directly:

```json
{
  "strategy_id": "range_mean_reversion_v3",
  "display_name": "Range MR v3",
  "components": [
    {"ref_name": "z", "kind": "COMPONENT_KIND_CUSTOM_FORMULA", "formula_id": "f-abc", "params": {"period": 20.0}}
  ],
  "entry_rule": "{\"fn\": \"<\", \"lhs\": \"z\", \"rhs\": -1.0}",
  "exit_rule": "{\"fn\": \">\", \"lhs\": \"z\", \"rhs\": 1.0}",
  "active": true,
  "live_enabled": false
}
```

`cooldown_days` is omitted when unset (platform default applies) and present when explicitly set —
including an explicit `0`, which means "no cooldown". `exit_cooldown_days` follows the same
presence rule — omitted when unset, present (including an explicit `0`, "no minimum hold") when
explicitly set.

**Errors**

| Condition | Error |
|---|---|
| Unknown strategy | `strategy not found` (NOT_FOUND) |

---

### `manage_formula`

Registers, updates, or deletes a custom formula definition in `xstockstrat-indicators`. Formulas are
**private to their author** (feature 224) — no other user can list, read, or reference them; to start
from a curated formula, copy a template with `instantiate_template`. The formula's `author`/ownership identity is always derived from the OAuth-authenticated caller's own verified claims (feature 111) — it can no longer be asserted as a parameter.

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `operation` | `string` | Yes | `"register"`, `"update"`, or `"delete"` |
| `name` | `string` | register | Formula name (on update, pass only to change it) |
| `description` | `string` | No | Formula description |
| `source` | `string` | register | Python formula source (on update, pass only to change it; cannot be blanked) |
| `parameters` | `list` | No | Typed parameter definitions `{name, type, default, description, required, min, max}` |
| `outputs` | `list` | No | Declared secondary output series `{name, description}`; addressable in strategy rules as `<ref>.<name>`. The implicit `value` series is always present and must not be declared. |
| `warmup_period` | `int` | No | Bars of warm-up before the formula's outputs are valid |
| `fundamental_inputs` | `list[str]` | No | `FundamentalMetric` enum NAME-strings (e.g. `["FUNDAMENTAL_METRIC_PE_RATIO"]`); a non-empty list marks the formula fundamentals-only. Use `list_fundamental_metrics` for the valid catalog. |
| `formula_id` | `string` | update/delete | Formula identifier |

**Ownership is derived, not asserted (feature 111).** `author` (register) and the ownership identity checked on `update`/`delete` are both the OAuth-authenticated caller's own `user_id` from their verified claims — there is no `author`/`formula_author_user_id` parameter. A caller can no longer register a formula under someone else's identity (including the reserved `"system"` sentinel), or claim someone else's ownership to update/delete a formula; the indicators backend's own PERMISSION_DENIED check (stored `author` vs. `user_id` mismatch) now always compares against the real caller.

**Update is a partial merge (AIP-161).** Only the fields you pass are changed; omitted fields are
preserved. At least one field must be supplied. `source` cannot be blanked. Use `get_formula`/`list_formulas` to read a formula
back before editing.

**Delete is a soft delete.** The formula is marked `deleted` (non-destructive), hidden from
`list_formulas`, and can no longer be updated, but strategies that already reference it keep
evaluating on its last-saved definition — and both their backtests (`run_backtest` →
`warnings`) and live status (`get_strategy` → `warnings`) flag the deletion to the user. You
cannot bind a **new** strategy to a deleted formula (`ManageStrategy` returns `INVALID_ARGUMENT`).

**Return**

```json
{ "formula_id": "f-abc123" }
```

register → `{"formula_id": …}`; update → the full stored formula in camelCase (incl. `deleted`);
delete → `{"success": true}`.

**Errors**

| Condition | Error |
|---|---|
| Caller's derived identity ≠ the formula's stored `author` (update/delete) | `permission denied` (PERMISSION_DENIED) |
| `update`/`delete` on unknown formula | `formula not found` (NOT_FOUND) |
| `update` with no fields supplied | `update requires at least one field to change` |
| `update` on a soft-deleted formula | `formula is deleted and cannot be updated` (FAILED_PRECONDITION) |
| No verified OAuth claims on the request | `ToolError` — Streamable HTTP transport required |

---

### `get_formula`

Fetches one custom formula's stored definition from `xstockstrat-indicators`.

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `formula_id` | `string` | Yes | Formula identifier |

**Return** — the formula in camelCase incl. `name`, `description`, `source`, `parameters`,
`outputs`, `warmupPeriod`, `fundamentalInputs` (FundamentalMetric enum NAME-strings), `origin`
(template provenance, when instantiated from a template), and `deleted` (true when soft-deleted). Use for safe read-modify-write: read, then
`manage_formula(operation="update", …)` with only the changed fields.

---

### `list_formulas`

Lists the caller's own custom formula definitions from `xstockstrat-indicators` (formulas are private
to their author, feature 224). Soft-deleted formulas are excluded.

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `author_filter` | `string` | No | **Admin-only owner selector** — an admin may pass a user id to list that user's formulas; ignored for a non-admin caller |

**Return** — `{"formulas": [<formula in camelCase>, …]}`. Each formula includes `fundamentalInputs`
(FundamentalMetric enum NAME-strings) when declared.

---

### `list_fundamental_metrics`

Lists the fundamental-metrics catalog for formula authoring (read-only, feature 205). The single
source of truth for the valid `manage_formula` `fundamental_inputs` values and the snake_case
`test_formula` `input_data` keys.

**Parameters** — none.

**Return** — `{"metrics": [{ "metric", "dataKey", "meaning" }, …]}`, one entry per non-UNSPECIFIED
`FundamentalMetric`: `metric` is the enum NAME-string (for `fundamental_inputs`), `dataKey` is the
snake_case key a fundamentals formula reads via `data["<dataKey>"]` and that `test_formula`'s
`input_data` uses, and `meaning` is a human-readable label.

---

### `list_templates`

Lists the admin-curated templates of one kind (read-only, feature 224) from the owning service's
`ListTemplates` RPC — indicators (`formula`), analysis (`strategy`), or ingest (`signal_source`).
Formulas, strategies, and signal sources are private to their owner, so a template is the shared
starting point: copy one with `instantiate_template`. Retired templates are excluded.

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `kind` | `string` | Yes | `"formula"`, `"strategy"`, or `"signal_source"` |

**Return** — `{"templates": [{"meta": {templateId, kind, name, description, version, retired,
createdAt, updatedAt, readOnly}, "payload": <formula / strategy / source definition>}, …]}` (camelCase).

`readOnly` is present (`true`) only for platform-seeded system templates (`tpl-*`, seeded by
migration since feature 335), which admins cannot edit or retire; copy them with
`instantiate_template`. The blend template `tpl-fundamentals_macd_blend` instantiates under the id
`fundamentals_macd_blend_copy` by default.

For a `signal_source` template, `payload.extractionInstructions` is the curated prose a `mediated_*`
instance inherits; `payload.extractorModule` has no meaning for a mediated source.

---

### `instantiate_template`

Copies a template into a new **private snapshot** owned by the caller (feature 224) via the owning
service's `InstantiateTemplate` RPC. Later template edits never change the copy; its `origin`
reports `template_version`, `latest_version`, and `update_available`.

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `kind` | `string` | Yes | `"formula"`, `"strategy"`, or `"signal_source"` |
| `template_id` | `string` | Yes | From `list_templates` |
| `strategy_id` | `string` | No | (`strategy`) id for the copy; empty = the template's own id, suffixed `_N` on collision. Instantiating a strategy also copies the formula templates it references into the caller's private formulas and rewires its components |
| `slug` | `string` | No | (`signal_source`) the new source's slug, unique among the caller's sources |
| `bearer_token` | `string` | No | (`signal_source`) credential for a credential-requiring type such as `mcp_client`. Written FIRST to the caller's own encrypted per-user config secret under an opaque key (`ingest.mcp_credential.<uuid>`, `is_secret=true`), then passed as the new source's `credentials_ref`. **Never returned** |

**Return** — `formula` → the formula in camelCase; `strategy` → the strategy definition in
camelCase; `signal_source` → the `manage_signal_source` shape (never a credential). A `mediated_*`
source returns `{"slug", "display_name", "source_type", "extraction_instructions",
"extraction_instructions_is_default", "active", "has_credentials", "reliability_weight", "user_id",
"origin"}` and inherits the template's `extraction_instructions`; a non-mediated source returns
`"extractor_module"` in place of the two instruction keys.

**Errors**

| Condition | Error |
|---|---|
| Unknown or retired `template_id` | `template not found` (NOT_FOUND) |
| `signal_source` slug already used by the caller | `ALREADY_EXISTS` |
| `signal_source` without a `slug` | `INVALID_ARGUMENT` |
| A `mediated_*` template whose payload has no `extraction_instructions` | `INVALID_ARGUMENT` (an admin must add the prose to the template first) |
| Unknown `kind` | `ToolError` client-side, before any RPC |

---

### `manage_signal_source`

Registers, updates, reactivates, or deactivates one of the caller's signal sources in
`xstockstrat-ingest`. **Owner-scoped write** (feature 224) — any authenticated caller manages their
own sources (ingest resolves the owner from the forwarded `x-user-id`; a slug is unique per owner);
platform `system` sources are read-only to everyone, and a write to another owner's source is
rejected `PERMISSION_DENIED`.

**Honest verbs (feature 088)** — register/update are no longer a blind full-replace upsert:

- **`register`** — strict create. An existing slug returns `ALREADY_EXISTS` (no silent overwrite).
- **`update`** — AIP-161 **partial merge**: pass only the fields you want to change; every omitted
  field is **preserved** (an omitted `credentials_ref` keeps the stored secret — it is no longer
  NULLed). An unknown slug returns `NOT_FOUND`. At least one field must be supplied. `active` and
  `slug` cannot be changed via `update`.
- **`reactivate`** — sets `active=true`; **decoupled** from update (update never touches `active`).
- **`deactivate`** — sets `active=false`.

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `operation` | `string` | Yes | `"register"`, `"update"`, `"reactivate"`, or `"deactivate"` |
| `slug` | `string` | Yes | Source slug |
| `display_name` | `string` | No | Human-readable name (on `update`, changed only if supplied) |
| `source_type` | `string` | No | Source type (on `update`, changed only if supplied) |
| `config_json` | `object` | No | Source configuration (on `update`, changed only if supplied) |
| `extractor_module` | `string` | No | Extractor module name, for a non-mediated source only (on `update`, changed only if supplied). A `mediated_*` source takes none: ingest stores `app.extractors.noop` itself, whatever is sent |
| `extraction_instructions` | `string` | No | (`mediated_*` only) prose telling the consuming agent what to extract from the source and how to map it to `ingest_signal`; at most 16,000 characters. **Required non-empty** when registering a `mediated_*` source, and on an `update` that changes `source_type` to a mediated type. On `update` it is applied only when supplied — omit it to preserve the stored text; `""` or whitespace is rejected on a mediated source |
| `credentials_ref` | `string` | No | Reference to stored credentials — forwarded, **never echoed**. On `update`, omit to preserve the stored ref; pass `""` to clear it. A `mcp_credential.*` secret that no source of yours references for longer than the sweep's grace window (24h by default) is deleted by the operator orphan sweep, so attach a staged credential within that window |
| `bearer_token` | `string` | No | The MCP bearer for a `mcp_client` source (feature 166). Supplied on `register`; written FIRST to the caller's own encrypted per-user config secret under an opaque key (`ingest.mcp_credential.<uuid>`, `is_secret=true`), then the source is registered with `credentials_ref` pointing at it. Stored encrypted at rest and **never returned**. A bearer left behind by a failed `register` is reclaimed by the orphan sweep ([config-rollout.md](config-rollout.md#operator-sweep-orphaned-mcp_credential-secrets-feature-328)) |

> **`mcp_client` source type (feature 166).** A server-side MCP query source. Its `config_json`
> carries `mcp_endpoint` (the Streamable-HTTP MCP URL) and `mcp_tool` (the tool name), plus optional
> `mcp_arguments`. A bearer token is **mandatory** — a `register` without `bearer_token` is rejected
> `INVALID_ARGUMENT` (the type is credential-required). The token is written secret-first (never in
> `config_json`); a scheduled ingest loop then resolves it via `GetSecret` and calls the tool over
> Streamable HTTP with `Authorization: Bearer` only. The external tool must return the **fixed
> xstockstrat response contract**: a list of `{symbol, direction (buy|sell|hold|watchlist),
> conviction (0–1), headline?, valid_from?, valid_until?, raw_url?, tags?}`.

**Return**

A `mediated_*` source:

```json
{ "slug": "unusual_whales", "display_name": "Unusual Whales", "source_type": "mediated_simple_email", "active": true, "has_credentials": false, "reliability_weight": 1.0, "user_id": "u-1", "origin": null, "extraction_instructions": "Each bolded ticker with a call sweep over $1M is a buy signal.", "extraction_instructions_is_default": false }
```

`extraction_instructions_is_default: true` means no instructions are stored and the text is the
platform's generic procedure (a source registered before feature 355). A non-mediated source returns
`"extractor_module"` in place of the two instruction keys:

```json
{ "slug": "acme-mcp", "display_name": "Acme MCP", "source_type": "mcp_client", "extractor_module": "", "active": true, "has_credentials": true, "reliability_weight": 1.0, "user_id": "u-1", "origin": null }
```

**Errors**

| Condition | Error |
|---|---|
| `register` on an existing slug | `signal source already exists` (ALREADY_EXISTS) |
| `update`/`reactivate`/`deactivate` on unknown source | `signal source not found` (NOT_FOUND) |
| `update` masking `active`/`slug`, or update with no fields | `invalid argument` (INVALID_ARGUMENT) |
| `authenticated_website` / `mediated_authenticated_website` with no (merged) credential | `invalid argument` (INVALID_ARGUMENT) |
| `register` of a `mediated_*` source with empty `extraction_instructions`, or an `update` that sets them to `""` / whitespace on one | `… source requires non-empty extraction_instructions` (INVALID_ARGUMENT) |
| Non-empty `extraction_instructions` on any other source type | `extraction_instructions is only allowed on mediated_* sources …` (INVALID_ARGUMENT) |
| `extraction_instructions` longer than 16,000 characters | `extraction_instructions must be at most 16000 characters` (INVALID_ARGUMENT) |
| `credentials_ref` exposure | **Never** — `credentials_ref` is intentionally omitted from the return and never exposed to Claude (FR-12) |

---

### `set_strategy_live`

Enables or disables continuous live alert evaluation for one of the caller's strategies (feature
048) via analysis `SetStrategyLive`. Ownership-gated on the forwarded `x-user-id` (feature 133).

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `strategy_id` | `string` | Yes | Strategy to toggle |
| `live_enabled` | `bool` | Yes | `true` to enable live evaluation + alerting, `false` to disable |

**Return** — `{"strategy_id", "display_name", "live_enabled", "active"}` (a subset, not the full
definition).

**Errors**

| Condition | Error |
|---|---|
| Enabling an inactive strategy, or one whose `signal_params` has no `symbols` (feature 089) | FAILED_PRECONDITION — disabling is always allowed |
| Unknown strategy | `strategy not found` (NOT_FOUND) |

**Fundamentals availability is not checked at enable time (feature 215)**, because the live universe
is dynamic. At evaluation time, a strategy that requires fundamentals **denies entry** on a symbol
with no usable fundamentals; exits on a held position still fire. It emits one WARN log naming the
symbol, the strategy and `NO_TRADE_REASON_FUNDAMENTALS_UNAVAILABLE`, plus one WARNING alert, when
the symbol **becomes** unavailable. This happens on the state change, not on every cycle.

---

### `run_fundamentals_scan`

Manually triggers the fundamentals signal producer via `xstockstrat-analysis` `RunFundamentalsScan`
(feature 156; the RPC itself predates this — the tool surfaces it to the MCP). **Admin-scoped
write** — forwards the **caller's real derived** `x-access-scope`; the analysis backend gate rejects
a non-admin caller `PERMISSION_DENIED` ("admin scope required"). The scheduled producer loop and this
manual trigger share the same `run_once` path, and this call never touches the durable schedule row
(`analysis.fundsignal_schedule`), so a manual scan cannot move the next scheduled cycle.

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `force` | `bool` | No | `false` default; `true` re-emits today's signals (clears the day's `fundsignal_emitted` idempotency rows first) |
| `dry_run` | `bool` | No | `false` default; `true` reports what *would* be scanned without scoring, emitting or spending cache calls |
| `symbols` | `string[]` | No | Optional explicit universe override; omitted = the configured `analysis.fundsignal.universe_source` |

**Return** — the `FundamentalsScanSummary`:

```json
{ "run_id": "…", "symbols_processed": 42, "signals_emitted": 7, "calls_spent": 3, "deferred_count": 0, "status": "completed", "finished_at": "2026-08-26T05:06:00+00:00" }
```

`status` is `"completed"` | `"budget_deferred"` | `"partial"` | `"failed"`. `partial` means a fetch chunk failed and its symbols are in `deferred_count`.

**Errors**

| Condition | Error |
|---|---|
| Non-admin caller | `PERMISSION_DENIED` ("admin scope required"), surfaced as `PERMISSION_DENIED: admin scope required` |
| Analysis unreachable / producer not running | `UNAVAILABLE: upstream unavailable; retry shortly` |

---

### `trigger_backfill`

Triggers a historical backfill via `xstockstrat-ingest` `TriggerBackfill` (feature 066).
**Write** — forwards the **caller's real derived** `x-access-scope` (feature 092; was a hardcoded
admin scope). Since feature 343 `TriggerBackfill` admits an admin with any request, and any other
signed-in caller only inside the self-serve envelope below; a request outside it is refused
synchronously and queues no paid job.

**Non-admin callers (self-serve envelope)** — every rule must hold:

- exactly one symbol in `symbols`;
- `data_kind="bars"`;
- `fill_mode="gaps_only"`;
- `overwrite=false`;
- both `start` and `end` given, with `start` before `end`;
- a range no longer than the operator limit `backfill.self_serve_max_range_days` (namespace
  `ingest`, default 730 days);
- no `callback_url`.

A refusal names the first rule that failed: `PERMISSION_DENIED: self-serve backfill denied: <token>`,
where `<token>` is one of `multi_symbol`, `data_kind`, `fill_mode`, `overwrite`, `range_unset`,
`range_too_long` (detail ends ` (max <N> days)`), `callback_url`, `no_user`. A non-admin request for a
symbol that already has a `QUEUED` or `RUNNING` backfill is refused `ALREADY_EXISTS`; the other job's
id is not returned.

A symbol flagged delisted that the data source cannot serve ends `skipped`, not `failed`: it is
listed in the job's `symbol_results` (see `get_backfill_status`), stays out of `failed_symbols` and
does not make the job `PARTIAL` (feature 352).

A `gaps_only` bars job fills interior holes too, not only the head and tail of the stored range: gaps
are computed per trading session, and sessions still missing after the fetch are reported as
`incomplete` (feature 364).

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `symbols` | `string[]` | Yes | Explicit ticker list, e.g. `["AAPL", "MSFT"]`; max 50 per call |
| `data_kind` | `string` | No | `"bars"` default (daily OHLCV) \| `"fundamentals"` (point-in-time fundamentals filings history, feature 198). `"fundamentals"` is timeframe-independent — the `timeframe` arg is ignored and its 1d-only gate is skipped |
| `timeframe` | `string` | No | `"1d"` default; `"1Day"` also accepted (canonicalized) — only daily bars are supported; ignored when `data_kind="fundamentals"` |
| `start` / `end` | `string` (ISO 8601) | No | Optional range bounds; one-sided allowed; both omitted = service default range |
| `overwrite` | `bool` | No | `false` default; `true` re-fetches bars that already exist |
| `fill_mode` | `string` | No | `"full"` \| `"gaps_only"`; omitted → server default FULL (`gaps_only` fetches only missing ranges); a non-admin must pass `"gaps_only"` |
| `callback_url` | `string` | No | Webhook for the job's terminal event. Must be `https` and its origin must be on the operator allowlist `notify.webhook.allowed_origins` (empty by default — every URL is rejected until an operator lists the origin). Validated **before** the job is queued. Not returned by this tool or by `get_backfill_status` |

**Return**

```json
{ "job_id": "…", "status": "BACKFILL_STATUS_QUEUED" }
```

**Terminal-event callback** (only with an accepted `callback_url`)

When the job reaches a terminal status the platform POSTs once per job, at least once (a retry
repeats the same `Idempotency-Key` — de-duplicate on it):

```text
POST <callback_url>
Content-Type: application/json
Idempotency-Key: backfill:<job_id>:<STATUS>

{
  "event_name": "ingest.backfill.completed",
  "payload": {
    "source_service": "xstockstrat-ingest",
    "environment": "production | staging",
    "occurred_at": "<RFC 3339>",
    "data": {
      "job_id": "…", "status": "COMPLETED | PARTIAL | FAILED | CANCELED", "data_kind": "…",
      "symbols": ["…"], "bars_processed": 0, "failed_symbols": ["…"],
      "started_at": "<ISO 8601 | null>", "completed_at": "<ISO 8601 | null>"
    }
  }
}
```

`event_name` is `ingest.backfill.completed` for both `COMPLETED` and `PARTIAL` (check
`data.status`), `ingest.backfill.failed`, or `ingest.backfill.canceled`. The body carries no error
text — read `error` from `get_backfill_status`. Polling `get_backfill_status` stays valid with a
callback.

**Errors**

| Condition | Error |
|---|---|
| Empty/oversized `symbols`, bad `data_kind`/`timeframe`/`fill_mode`, `start` after `end` | tool `ToolError` **before** any RPC |
| `callback_url` not `https`, malformed, or its origin not on the allowlist | `INVALID_ARGUMENT: callback_url rejected: <reason>` (`too_long` \| `bad_characters` \| `unparseable` \| `scheme` \| `userinfo` \| `trailing_dot` \| `origin_not_allowed`) — **no job was created**; retry without `callback_url` and poll |
| `callback_url` given but the validation service is down | `UNAVAILABLE: callback_url could not be validated; no job was created` — **no job was created**; retry later, or without `callback_url` and poll |
| `callback_url` given but notify refuses ingest as a caller (platform misconfiguration) | `FAILED_PRECONDITION: callback_url could not be validated: … no job was created` — report it; retry without `callback_url` and poll |
| Non-admin request outside the self-serve envelope | `PERMISSION_DENIED: self-serve backfill denied: <token>` (first failed rule; `range_too_long` ends ` (max <N> days)`) — **no job was created**; fix the request (e.g. shorten the range) or ask an operator |
| Non-admin request for a symbol with a `QUEUED`/`RUNNING` backfill | `ALREADY_EXISTS` — **no job was created**; poll `get_backfill_status` and retry after that job finishes |
| Bad symbols / provider failures | **No synchronous error** — the self-serve refusals and the `callback_url` check are the only synchronous ingest refusals; other bad input surfaces as a terminal `FAILED`/`PARTIAL` job via `get_backfill_status` |
| Ingest unreachable | gRPC error propagated |

---

### `get_backfill_status`

Checks one backfill job or lists recent jobs via ingest `GetBackfillStatus` / `ListBackfillJobs`.
**Read-only** — sends no admin scope (and no other security metadata).

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `job_id` | `string` | No | When set → single-job mode; empty → list mode |
| `status_filter` | `string` | No | List mode: `queued`/`running`/`completed`/`failed`/`partial`/`canceled`; omit or `unspecified` = all |
| `symbol` | `string` | No | List mode: optional ticker filter |
| `limit` | `int` | No | List mode page size; `0` ⇒ server default (100) |
| `page_token` | `string` | No | Pass the previous response's `next_page_token` to paginate |

**Return**

```json
{ "job": { "status": "…", "bars_processed": "…", "bars_total": "…", "chunks_completed": 0, "chunks_total": 0, "failed_symbols": [], "symbol_results": [ { "symbol": "PSKY", "outcome": "skipped", "reason": "…" } ], "error": "" } }
```
or, in list mode:
```json
{ "jobs": [ … ], "next_page_token": "…" }
```

`symbol_results` (both modes, always present, possibly empty) lists the symbols that wrote nothing,
as `{"symbol", "outcome", "reason"}`; `reason` is omitted when empty. `outcome` is:

| `outcome` | Meaning |
|---|---|
| `empty` | Nothing to write for the symbol in the requested range |
| `skipped` | The symbol is flagged delisted and the data source could not serve it — not a failure: it is not in `failed_symbols` and does not make the job `PARTIAL` |
| `failed` | A real failure; the symbol is also in `failed_symbols` |
| `incomplete` | `gaps_only` bars jobs only: sessions in the range are still missing after the fetch. `reason` names the ranges (`missing sessions YYYY-MM-DD..YYYY-MM-DD[; …]`); the job ends `PARTIAL`, but the symbol is not in `failed_symbols` and no alert is sent. A head gap with no stored bar in the 730 days before it is exempt (treated as pre-listing) |

**Errors**

| Condition | Error |
|---|---|
| Unknown `job_id` | `backfill job not found` (NOT_FOUND) |
| Unknown `status_filter` | tool `ToolError` enumerating accepted values |

---

### `cancel_backfill`

Cancels a queued/running backfill job via ingest `CancelBackfill`. **Admin-scoped** (forwards
`x-access-scope`) and admin-only server-side (feature 087) — unlike `trigger_backfill`, it has no
self-serve envelope.

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `job_id` | `string` | Yes | The job to cancel |

**Return** — `{ "job": { … } }` (the updated `BackfillJob`, status `canceled`).

**Errors**: unknown `job_id` → `backfill job not found` (NOT_FOUND); already-terminal job → server error.

---

### `test_formula`

Dry-runs **inline** formula source in the indicators sandbox via `ExecuteFormula`, **registering
nothing** (feature 087). **Read-only** — no admin scope; the subprocess sandbox is the boundary.
Use before `manage_formula(operation="register", …)` to validate behavior.

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `source` | `string` | Yes | Python formula source (assign a `result` dict with a `value` key) |
| `input_data` | `object` | No | Passed to the formula as `data` (e.g. `{"close": [1,2,3]}`). A fundamentals-scoring formula reads snake_case data-keys (e.g. `{"pe_ratio": 12.5, "pb_ratio": 1.8}`) — see `list_fundamental_metrics` for the catalog. |
| `input_params` | `object` | No | Parameter VALUES exposed as `params` |
| `parameters` | `list` | No | Typed parameter DEFINITIONS to validate `input_params` for this run |
| `timeout_ms` | `int` | No | `0` ⇒ configured sandbox timeout |

**Return** — the full sandbox result: `success`, `output` (the result dict; **non-finite values such
as `NaN`/`Infinity` are returned as `null`** so the projection never fails), `stdout`, `stderr`,
`error`, `exit_reason`, `parameter_errors`, `execution_ms` and `memory_used_bytes` (int64 as JSON
strings). `memory_used_bytes` is the peak resident memory of the sandbox process in bytes, including
the interpreter and the imported modules, so it is not usage of the memory cap; `"0"` means not
measured (timeout, kill, abort or `os._exit`; most `memory_exceeded` runs report `"0"`).

---

### `list_strategies`

Lists stored strategy definitions via analysis `ListStrategyDefinitions` (feature 087). **Read-only.**

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `include_inactive` | `bool` | No | Also include deactivated strategies (default `false`) |

**Return** — `{ "strategies": [ <definition>, … ] }`. Each definition is **snake_case**, matching
`get_strategy` (so a `list_strategies → get_strategy → manage_strategy` edit loop stays consistent).

---

### `list_opportunities`

Lists the caller's ranked Decide-queue opportunities via analysis `ListOpportunities` with the
feature-095 live-market enrichment. **Read-only**, caller-scoped on the forwarded `x-user-id` (no
admin scope) — analysis resolves the owner from the header, never a request-body id.

**Parameters**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `min_conviction` | `float` | No | Drop rows below this conviction floor (default `0.0`); muted deny-list rows are exempt |
| `page_size` | `int` | No | Max opportunities per page (default `50`) |
| `page_token` | `str` | No | Opaque cursor from a previous response's `next_page_token`; empty string or omitted for the first page |

**Return** — `{ "opportunities": [ <opportunity>, … ], "computing": <bool>, "compute_failed": <bool>, "next_page_token": <str> }`.
Each opportunity is **snake_case** and always carries `symbol`, `action`, `conviction`,
`passing_conditions`, `total_conditions`, `thesis`, `strategy_id`, `source`, `opportunity_key`,
`provenance`, `muted`, and `data_unavailable` (feature 185 — `true` for a **terminal
data-unavailable** row: a per-symbol bars/indicator fetch failure during the compute, zeroed on both
ranking axes and **distinct** from an evaluated 0-of-N "quiet" row).

Every opportunity also carries `fundamentals_unavailable` and `fundamentals_gap` (feature 215):

- `fundamentals_unavailable: true` marks a **non-actionable skip row**. The strategy requires
  fundamentals the symbol lacks (e.g. an ETF), so the entry rule was not evaluated. The row has
  `action: OPPORTUNITY_ACTION_TAG_UNSPECIFIED`, no `composite_score`, conviction 0, and the
  `"fundamentals_unavailable"` provenance marker. It is exempt from the `min_conviction` floor and
  never also `data_unavailable`.
- `fundamentals_gap` is `FUNDAMENTALS_GAP_ETF`, `FUNDAMENTALS_GAP_NOT_ETF`, or
  `FUNDAMENTALS_GAP_UNSPECIFIED` when the label is unknown.
- A held position on such a symbol still receives its exit-rule row.

Every opportunity also carries `formula_unreadable` (feature 289):

- `formula_unreadable: true` means the row's strategy references a formula this account cannot read:
  the formula is missing, private to another user, or its author record needs repair (indicators
  refused it with `NOT_FOUND` / `PERMISSION_DENIED`). It is derived from the
  `"formula_unreadable"` provenance marker.
- For a **non-held** symbol it is a **non-actionable** row:
  `action: OPPORTUNITY_ACTION_TAG_UNSPECIFIED`, conviction 0, no `composite_score`. A **held** row
  keeps its action.
- It is exempt from the `min_conviction` floor and is never an opportunity `source` (nor a
  `ListOpportunities` `available_sources` facet).
- It is mutually exclusive with `data_unavailable` and `fundamentals_unavailable`.

Every opportunity also carries `session_date` (feature 385): the `YYYY-MM-DD` session the row was
evaluated on. It is an empty string on rows served by the legacy queue.

An `"evaluation_failed"` provenance marker (feature 308) means the strategy's evaluation failed for
that symbol; `data_unavailable` stays false.

The live-market enrichment is **omit-not-fabricate**:

- `live_price`, `change_pct`, `target_price`, `stop_price` — present **only** when the backend has a
  value; an unavailable field is **omitted entirely**, never a fabricated `0`.
- `valid_until` — the row's expiry as an ISO-8601 string; omitted when unset (feature 185 back-fill).
- `signal_confidence` — the raw max active-signal conviction (0.0–1.0); omitted when the symbol has
  no active signal, never a fabricated `0.0` (feature 185 back-fill).
- `composite_score` — the shrunk **0–1 ranking ordinal** fusing readiness + directional signal
  (feature 199); omitted when the row has nothing to fuse (NULL / never-computed / data-unavailable),
  never a fabricated `0.0`. It is a **ranking aid, not a cardinal probability** — do not treat it as a
  sizing or alert input (that is `signal_confidence`).
- `symbol_score` — the **symbol-level roll-up** (feature 200): a bounded (`< 2.0`) ranking ordinal that
  folds the symbol's opportunities (geometric rank-decay over `composite_score × strategy_weight`), so
  a caller can compare **which symbol** to trade across the queue. Symbol-uniform (every row of a
  symbol carries the same value); omitted when the symbol has no score-eligible opportunity. A
  **ranking aid on a non-`[0,1]` scale, NOT a cardinal** sizing/alert input.
- `conditions` — the traced `{ref_name, lhs_value, threshold, fn, state, distance_to_threshold}`
  leaves; an unattributed row omits the key.

The two **top-level** flags surface a cold/failed queue explicitly to this one-shot, non-polling
consumer instead of reporting it as a silently-empty list (feature 185 FR-4):

- `computing: true` — a **cold** (never-materialized) queue is still being computed in the background;
  the read returned empty non-blocking. Call again shortly. A legitimately-empty universe returns
  `computing: false` (the distinctness).
- `compute_failed: true` — a persistently-failing background compute (past the bounded attempt
  count): a terminal error state, not an infinite "computing".

- `next_page_token` — an opaque cursor for the next page; empty string when no more pages remain.
  Pass it back as `page_token` on the next call (feature 187).

Risk/reward and suggested share size are **not** returned — they are a UI-only presentation computed
client-side, carried on no wire field.

**Errors** — a backend `AioRpcError` surfaces as a `ToolError` `<CODE>: <message>`.
A hung analysis read fails after the `agent.opportunities.read_timeout_seconds` deadline (default
`40`s, bounds `[30,44]` so the worst case stays under the MCP client's 60 s timeout — feature 314) with `DEADLINE_EXCEEDED: upstream did not respond within Ns (deadline exceeded); retry shortly`.
A saturated opportunities store returns `UNAVAILABLE: upstream unavailable; retry shortly` (the backend's own text is withheld and logged).

---

### `get_config`

Read a namespace's current config values from `xstockstrat-config`. **Read-only.**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `namespace` | string | yes | `marketdata`, `analysis`, `trading`, `platform`, … |
| `user_id` | string | no | Per-user scope. Omit for the global values; pass a user id to see that user's per-user overrides layered over the global values. For non-admins it is **bound to the caller**: a non-admin asking for another user's id reads their own (bound, not refused); admins may read any user's (feature 263) |

The **environment is always this agent deployment's own** (`production`/`staging`, from
`APPLICATION_ENV`) — it is a deployment property, not a caller choice, so there is no `environment`
parameter and the tool cannot read another environment's rows (PR #994). Config has no `trading_mode`
(feature 147); paper/live is a property of each broker account, not of the environment (feature 390).

Returns `{namespace, version, environment, user_id, values}`, each value being
`{value, value_type, is_secret}`; keys are returned as stored (namespace-relative). `user_id` is the scope actually read — for a bound non-admin
request, the caller's own id, not the one passed.

**Any value flagged `is_secret` is returned as `"[redacted]"`.** Redaction keys on the flag, not on
the key name, so a flagged-but-unprefixed key is still redacted. Secret values are never returned by
this tool.

**Errors:** `NOT_FOUND` → "namespace not found".

---

### `list_config_keys`

List the config keys registered for a namespace, **metadata only — no values**. Read-only, so
nothing here can leak a secret.

| Parameter | Type | Required | Description |
|---|---|---|---|
| `namespace` | string | yes | As above |
| `user_id` | string | no | Per-user scope. Omit for the global keys; pass a user id to see that user's per-user overrides layered over the global keys. For non-admins it is **bound to the caller**, as for `get_config` (feature 263) |

The environment is always the agent's own deployment env (from `APPLICATION_ENV`) — no `environment`
parameter, no `trading_mode` (PR #994 / feature 147).

Returns `{namespace, environment, user_id, keys[]}` (`user_id` is the scope actually read); each key carries `key` (the namespace-relative stored key — pass it to `set_config`), `fqn` (`<namespace>.<key>`,
display only), `description`, `default_value`, `is_secret`, `consuming_service`.

Use it to discover what exists — and which keys are secret — before calling `set_config`.

---

### `set_config`

Write **one** config value — **including `is_secret` keys** (PR #994). **Admin-scoped write.
Streamable HTTP transport only.**

| Parameter | Type | Required | Description |
|---|---|---|---|
| `namespace` | string | yes | e.g. `marketdata` |
| `key` | string | yes | e.g. `fmp.enabled` with `namespace` `marketdata` — namespace-relative; use `fqn` from `list_config_keys` for display only. A key that begins with the namespace is rejected `INVALID_ARGUMENT` (feature 296) |
| `value_type` | enum | yes | `string` \| `int` \| `float` \| `bool` |
| `value` | string | yes | Converted according to `value_type` |
| `reason` | string | yes | Recorded in `config.config_audit` (`update_reason`); the change is attributed to your verified user id (`x-user-id`), never a parameter (feature 241) |
| `user_id` | string | no | Per-user override. Omit to write the global value. Per-user secret writes are accepted (feature 224); the value stays redacted on every read edge |
| `create_key` | bool | no | Default `false`. Set `true` **only** to deliberately register a brand-new key at this `(namespace, key, environment, user_id)` scope. Left false, a write to an unregistered scope is refused (see Errors) so a typo cannot mint an orphan key (feature 091). |

The **environment is always the agent's own deployment env** (`APPLICATION_ENV`) — no `environment`
parameter, no `trading_mode` (PR #994 / feature 147).

Returns `{version, updated_at}` — **never the value**.

**Authorization uses your real role, not a service-wide admin override.** `set_config` forwards the
calling user's derived `x-access-scope`, so `xstockstrat-config` rejects a non-admin caller with
`PERMISSION_DENIED` ("admin scope required"). Since feature 092 this is how **every** management
write tool works (it was `set_config`-only under feature 073); the hardcoded admin scope was removed
(invariant **AGENT-3/AGENT-4**). The feature-183 user-administration tools (`manage_user`,
`list_users`, `get_user`, `admin_get_user_metadata`, `admin_set_user_metadata`) follow the same rule
with an added friendly early `scope & 0x04` check (`_require_admin`) that rejects a non-admin before
any backend call; identity's `adminGate` remains the authoritative server-side gate.

**Secret keys ARE writable (PR #994).** The earlier client-side refusal was removed. The value is
encrypted at rest by `xstockstrat-config` (AES-256-GCM, `is_secret` **row-authoritative on write**),
so an admin can rotate a vendor credential through this tool; the plaintext is never echoed back or
broadcast, `get_config` still redacts it, and only allow-listed internal services decrypt it via the
`GetSecret` RPC. The backend admin gate is the authorization; the `secret.*` name prefix is retired
(`is_secret` is the sole signal).

**Transport.** Requires Streamable HTTP — since feature 079 the only remote transport the agent
serves. The tool still refuses when no verified caller claims are on the request; that check is now
defence in depth rather than the live transport guard.

**Key creation is gated (feature 091).** A write to a not-yet-registered key at the exact
`(namespace, key, environment, user_id)` scope is refused with `NOT_FOUND` unless you pass
`create_key=true`. This closes the old blind-upsert hole where a mistyped key silently created an
orphan row no service reads. `list_config_keys` first and copy the key verbatim; use `create_key`
only when you genuinely intend to register a new key. (The only key-creation paths are now migration
seeds and `set_config(create_key=true)` — config-ui can no longer typo-mint keys, so "new keys
require a PR" is enforced, not merely conventional.)

**Three behaviors worth knowing before you rely on a write:**

- `value_type` is honored only when **creating** a key. `SetConfig`'s `ON CONFLICT … DO UPDATE`
  does not update the type column, so for an existing key the stored type wins.
- Pass JSON-valued config as a `string` — that is byte-identical to what the server stores.
- **Key creation is audited** (feature 091): a `create_key=true` create writes a `config.config_audit`
  row (caller identity + value, `old_value` NULL) via a dedicated `AFTER INSERT` trigger, alongside the
  existing `BEFORE UPDATE` audit. Rewriting a key to its existing value still writes no row (the
  update trigger fires only on a value change).

**Errors:** `PERMISSION_DENIED` → "admin scope required"; `INVALID_ARGUMENT` → "propagated identity required" (your claims carry no `user_id`; the tool also fails fast at the edge);
`NOT_FOUND` → "config key not registered" (pass `create_key=true` to create it).

---

### `get_user_metadata`

Fetch the calling user's own profile metadata from `xstockstrat-identity`. **Read-only.**

No parameters — the caller identity comes from the `x-user-id` gRPC metadata header (propagated
from the verified MCP session), not from the request body.

Returns `{userId, email, phone, displayName, metadata, metadataUpdatedAt}`.

- `userId` (string): the user's ID (read-only).
- `email` (string): the user's email (read-only — cannot be changed via `set_user_metadata`).
- `phone` (string | null): phone number, or null if not set.
- `displayName` (string | null): display name, or null if not set.
- `metadata` (object): arbitrary JSON metadata (max 8KB), defaults to `{}`.
- `metadataUpdatedAt` (string | null): ISO 8601 timestamp of the last metadata update, or null if never updated.

**Errors:** `user not found` → identity returned `NOT_FOUND` for the calling user; `ToolError` →
no verified caller claims on the request (defence in depth — the tool refuses when `x-user-id`
cannot be resolved).

---

### `set_user_metadata`

Partial-update the calling user's own profile metadata. **Email is read-only and cannot be set.**
Only provided fields are changed; omitted fields retain their current values.

| Parameter | Type | Required | Description |
|---|---|---|---|
| `phone` | string | no | Phone number |
| `display_name` | string | no | Display name |
| `metadata` | dict | no | Arbitrary JSON object (max 8KB) — replaces the entire `metadata` field |

At least one parameter must be provided.

Returns `{userId, email, phone, displayName, metadata, metadataUpdatedAt}` — the full updated
profile (same shape as `get_user_metadata`).

**Errors:** `at least one field (phone, display_name, metadata) must be provided` → no fields given;
`user not found` → identity returned `NOT_FOUND` for the calling user; `ToolError` → no verified
caller claims on the request.

---

### `list_watchlists`

List the calling user's **own** watchlists from `xstockstrat-portfolio` (paginated). Wraps
`PortfolioService.ListWatchlists`. Ownership is taken from the caller's forwarded `x-user-id`; only
the caller's own lists are ever returned. A first-page call (empty `page_token`) idempotently ensures
the caller's system-managed "Signals" list, so it is returned even for a user who never ingested a signal.

| Parameter | Type | Required | Description |
|---|---|---|---|
| `limit` | int | no | Max lists per page; `0` = server default |
| `page_token` | string | no | Opaque token from a prior call's `next_page_token`; `""` = first page |

Returns `{"watchlists": [<watchlist>, …], "next_page_token": <str>}`. Each `<watchlist>` is snake_case:
`watchlist_id`, `user_id`, `name`, `description`, `bindings[]` (each `symbol` / `strategy_id` — `""` =
unbound — / `source`), the deprecated flat `symbols[]` mirror, `system_managed`, `created_at`,
`updated_at`. An empty `next_page_token` means no more pages.

Each binding also carries `delisted` (bool, always present). A binding flagged delisted adds
`delisted_reason` (`"UNSERVABLE_REASON_OTC"` | `"UNSERVABLE_REASON_NOT_TRADABLE"`) and
`first_unservable_date` (`YYYY-MM-DD`, the first NYSE session the symbol was unservable):

```json
{ "symbol": "ROKU", "delisted": true, "delisted_reason": "UNSERVABLE_REASON_NOT_TRADABLE", "first_unservable_date": "2026-11-09" }
```

**Errors:** `ToolError` → no verified caller claims on the request.

---

### `get_watchlist`

Fetch one of the caller's watchlists, including its stocks, from `xstockstrat-portfolio` (read-only).
Wraps `PortfolioService.GetWatchlist`.

| Parameter | Type | Required | Description |
|---|---|---|---|
| `watchlist_id` | string | yes | The list identifier (from `list_watchlists`) |

Returns `{"watchlist": <watchlist>}` (snake_case, same shape as `list_watchlists` entries) with the
full `bindings` array, each binding with `delisted` and, when true, `delisted_reason` and
`first_unservable_date`.

The result reflects the pruned set: a `SIGNAL` entry expires once every agent-recorded
`direction="watchlist"` signal for its symbol has passed `valid_until`, and the portfolio prune then
removes it automatically; `MANUAL` entries never expire. An emptied system-managed list remains.

**Errors:** `watchlist not found` → unknown id (`NOT_FOUND`); `permission denied` → the list is owned
by another user (`PERMISSION_DENIED`); `ToolError` → no verified caller claims.

---

### `manage_watchlist`

Create, update, or delete one of the caller's watchlists in `xstockstrat-portfolio`. Wraps
`CreateWatchlist` / `UpdateWatchlist` / `DeleteWatchlist`. Ownership-gated on the caller's `x-user-id`
(never an admin scope).

| Parameter | Type | Required | Description |
|---|---|---|---|
| `operation` | string | yes | `create` \| `update` \| `delete` |
| `watchlist_id` | string | for update/delete | The list to act on (ignored for `create`) |
| `name` | string | for `create` | List name. On `update`, omit to keep the current name |
| `description` | string | no | List description. On `update`, omit to keep the current value |
| `symbols` | string[] | no | Bare (unbound) ticker symbols |
| `bindings` | dict[] | no | `{"symbol": <ticker>, "strategy_id": <id or "">}` objects; may combine with `symbols` |
| `default_strategy_id` | string | no | Watchlist-level default strategy (feature 170). Stamped onto newly-added, otherwise-unbound `MANUAL` symbols at add time only (no retroactive rebind, no read-time fallback); `""` clears it |

- **create** — makes a new caller-owned list from `name` (+ optional `description`/`symbols`/
  `bindings`/`default_strategy_id`); new entries are recorded as `MANUAL` (user-curated), and a
  `default_strategy_id` binds the initial bare symbols.
- **update — two modes.** Passing `default_strategy_id` does a **partial field-mask write** of the
  scalar fields only (`default_strategy_id`, plus `name`/`description` when supplied) — bindings are
  left untouched, and it **cannot** also replace `symbols`/`bindings` in the same call (rejected).
  Otherwise `update` is a **READ-MODIFY-WRITE MERGE**: the backend `UpdateWatchlist` is replace-all
  (it clears then re-inserts the list's stocks) and requires a name, so this tool fetches the current
  list first and **preserves every field you do not pass** — an omitted `name`/`description` keeps the
  stored value, and omitting **both** `symbols` and `bindings` preserves the existing stocks exactly,
  so an `update` with only a new `name` renames the list **without** clearing its stocks. Passing
  `symbols` and/or `bindings` **replaces** the whole stock set with those `MANUAL` entries. Use
  `manage_watchlist_symbols` to add/remove/assign individual stocks without a full replace. (The
  read-then-write is **not atomic** — a concurrent add between the two steps could be lost.)
  Because a name-only update resubmits the stored stocks, a stored symbol that is now unservable is
  **dropped** and reported in `refused` (feature 282). The `default_strategy_id` field-mask update
  never classifies symbols.
- **delete** — removes the list. The one per-user **system-managed** signals watchlist is
  delete-protected and its deletion is refused (`FAILED_PRECONDITION`).

Returns `{"watchlist": <watchlist>, "refused": [{"symbol": <ticker>, "reason": <reason>}]}` for
`create` and the read-modify-write `update` (`refused` always present, possibly empty);
`{"watchlist": <watchlist>}` only for the `default_strategy_id` field-mask `update`;
`{"deleted": true, "watchlist_id": <id>}` for `delete`. `reason` is `"UNSERVABLE_REASON_OTC"` or
`"UNSERVABLE_REASON_NOT_TRADABLE"`; a refused symbol was **not newly added** (OTC, or not an active
tradable US equity). A mistyped or newly listed ticker is refused until the next asset-set refresh
(default 6h, max 24h). Each binding of the returned `<watchlist>` carries `delisted` and, when true,
`delisted_reason` and `first_unservable_date` (as `list_watchlists`). A replace-all `update` still
drops a symbol flagged delisted and reports it in `refused`.

**Errors:** `unknown operation '<op>' (expected create/update/delete)`; `manage_watchlist(...) requires
a name`/`a watchlist_id`; `watchlist not found`; `permission denied` (non-owner); `invalid argument`
(e.g. per-user or per-list cap exceeded, empty name, or the system-list delete refusal);
`ToolError` → no verified caller claims.

---

### `manage_watchlist_symbols`

Add, remove, or bulk-assign a strategy to stocks on one of the caller's watchlists in
`xstockstrat-portfolio`. Wraps `AddWatchlistSymbols` / `RemoveWatchlistSymbols` /
`UpdateWatchlistBindings`. Ownership-gated on the caller's `x-user-id`.

| Parameter | Type | Required | Description |
|---|---|---|---|
| `operation` | string | yes | `add` \| `remove` \| `assign` |
| `watchlist_id` | string | yes | The list to mutate |
| `symbols` | string[] | no | For `add`: unbound tickers to add. For `remove`: tickers to drop. For `assign`: tickers to rebind (must already be on the list) |
| `bindings` | dict[] | `add` only | `{"symbol": <ticker>, "strategy_id": <id or "">}` objects to add; may combine with `symbols` |
| `strategy_id` | string | `assign` only | Strategy to apply across all `symbols`; `""` unbinds them |

- **add** — unions the given symbols/bindings into the list (an already-present symbol keeps its
  stored binding — first-writer-wins) and records new entries as `MANUAL`, distinct from the `SIGNAL`
  entries `ingest_signal` (`direction='watchlist'`) adds. The per-list symbol cap is enforced by the
  backend.
- **remove** — drops the given `symbols`; symbols not on the list are ignored.
- **assign** (feature 170) — **atomically** sets `strategy_id` on every listed symbol in one
  transaction: all-or-nothing, so if any symbol is not on the list the whole call is rejected
  `NOT_FOUND` with **no partial write**; `""` unbinds the whole selection.

Returns `{"watchlist": <watchlist>}` — the updated list. `add` also returns
`"refused": [{"symbol": <ticker>, "reason": "UNSERVABLE_REASON_OTC" | "UNSERVABLE_REASON_NOT_TRADABLE"}]`
(always present, possibly empty): a refused symbol (OTC, or not an active tradable US equity) was
**not newly added** (feature 282). A mistyped or newly listed ticker is refused until the next
asset-set refresh (default 6h, max 24h). Each binding of the returned `<watchlist>` carries
`delisted` and, when true, `delisted_reason` and `first_unservable_date` (as `list_watchlists`).

**Errors:** `unknown operation '<op>' (expected add/remove/assign)`;
`manage_watchlist_symbols requires a watchlist_id`; `manage_watchlist_symbols(operation='assign')
requires symbols`; `watchlist not found` (incl. an `assign` symbol absent from the list);
`permission denied` (non-owner); `invalid argument` (per-list cap exceeded); `ToolError` → no
verified caller claims.

---

### `manage_offline_account`

Manage a manually-tracked **OFFLINE** account and its orders in `xstockstrat-trading` (feature 157).
An offline account has no broker: orders are recorded by hand and their fills confirmed via
`ConfirmOrder`, which recomputes the account's positions and P&L. All operations act on the
**caller's own** account (ownership from the verified `x-user-id`); broker accounts are rejected.

| Parameter | Type | Required | Description |
|---|---|---|---|
| `operation` | string | yes | `create_account` \| `record_order` \| `confirm_order` \| `snapshot_positions` \| `get_order` \| `list_orders` \| `list_positions` |
| `account_id` | string | for record/list/snapshot | The offline account to act on |
| `display_name` | string | `create_account` | Name for the new account |
| `symbol` | string | `record_order` | Ticker |
| `side` | string | `record_order` | `buy` \| `sell` |
| `order_type` | string | no | `market` (default) \| `limit` \| `stop` \| `stop_limit` \| `trailing_stop` |
| `qty` | float | `record_order` | Order quantity (> 0) |
| `order_id` | string | confirm/get | The order to confirm or read |
| `client_order_id` | string | no | Idempotency nonce for `record_order`; must be a UUID (auto-generated when omitted) |
| `filled_qty` | float | `confirm_order` | Confirmed fill quantity |
| `filled_avg_price` | float | `confirm_order` | Average fill price |
| `filled_at` | string | no | ISO-8601 fill time. Defaults to now on first confirm; otherwise the previously recorded time is kept (not shown while `NEW`). Pass it when partial fills land on different sessions |
| `fees` | float | no | Cumulative fees for the order (≥ 0); omitted keeps the recorded value; negative → `INVALID_ARGUMENT` (feature 240) |
| `positions_json` | string | `snapshot_positions` | JSON array of baseline positions: `[{"symbol":"AAPL","qty":100,"avg_cost_per_share":150.00}, …]` |
| `as_of` | string | no | ISO-8601 statement date for `snapshot_positions` (defaults to now) |
| `client_snapshot_id` | string | no | Idempotency nonce for `snapshot_positions` (auto-generated when omitted) |
| `mode` | string | `create_account` | `paper` \| `live` — the account's mode, fixed at creation (case-insensitive). Other operations ignore it |

- **create_account** → `{"account": …}` (broker_type `OFFLINE`, no credentials). `mode` is required;
  a live account needs a session with the trading scope.
- **record_order** → `{"order": …}` — a `NEW` order, `filled_qty` 0, no broker submit. The tool first
  reads the caller's account list and refuses unless `account_id` is one of the caller's **offline**
  accounts: a broker account id, an id that is not in the list, or a failed lookup is a tool error
  and no order is sent.
- **confirm_order** → `{"order": …}` — status is **server-derived** (`NEW`/`PARTIALLY_FILLED`/`FILLED`),
  never echoed; re-confirming replaces the fill (idempotent recompute from all confirmed orders).
  The offline-only guard is enforced server-side from the persisted order — a broker account is
  rejected `FAILED_PRECONDITION`. The order carries `fees` (the cumulative total; never part of cost
  basis); a `NEW` order (e.g. after a `filled_qty 0` un-confirm) shows neither `fees` nor `filled_at`
  (feature 240).
- **snapshot_positions** → `{"account_id": …, "committed_count": N, "rejected": [...], "warnings": [...]}`
  — set the effective-dated opening baseline from a brokerage statement (feature 163). The baseline
  seeds the offline fold: `position(symbol) = baseline_as_of(T0) + Σ fills(filled_at > T0)`. The
  service replaces the prior baseline atomically (delete-then-insert in tx) and re-folds all
  confirmed orders against the new seed. Requires `account_id` and `positions_json`; `as_of` defaults
  to now; `client_snapshot_id` is an idempotency nonce (auto-generated when omitted).
- **get_order** / **list_orders** / **list_positions** → read paths for statement reconciliation.
  `list_positions` returns per-position provenance: `source` (`ORDERS`/`BASELINE`/`MIXED`) and `as_of`
  (baseline effective date, unset for pure-order positions) — feature 163. `get_order` / `list_orders`
  echo each order's `fees` (unset for broker orders). `list_positions` also returns `day_pnl`,
  `day_pnl_pct`, `unrealized_pnl_pct` (signed over `|cost_basis|`), `mark_source`
  (`MARK_SOURCE_QUOTE`/`LAST_CLOSE`/`BROKER`/`NONE`) and `mark_as_of` (quote time or last-close
  session date) — feature 240. All non-optional fields are present, including zeros.

Returns the shapes above. This is the platform capability behind a monthly statement-reconciliation
task: correct drift by recording/confirming orders or snapshotting a brokerage statement baseline.

**Errors:** `unknown operation '<op>'`; missing required args per operation; `create_account
requires mode: 'paper' or 'live'`; `record_order works on offline accounts only` (a broker account,
or one that cannot be confirmed offline); `account or order not
found`; `permission denied` (non-owner); `FAILED_PRECONDITION` (confirm on a broker account, or a
`snapshot_positions` that changes the `as_of` of a snapshot that is not the latest); `INVALID_ARGUMENT`
(negative `fees`); `ToolError` → no verified caller claims.

---

### `manage_account`

Manage **BROKER accounts** (Alpaca / IBKR) in `xstockstrat-trading` (feature 164, resume added by
feature 169). `register` / `update_credentials` / `deregister` act on the **caller's own** accounts
(ownership from the verified `x-user-id`); a non-owner is rejected `PERMISSION_DENIED`. `resume`
requires **admin scope** and can act on any account. Broker credentials pass through to the backend
(which encrypts them at rest) and are **never echoed back** — a `BrokerAccount` carries no
credential field. Offline accounts are **not** created here — use `manage_offline_account`
(`create_account`).

| Parameter | Type | Required | Description |
|---|---|---|---|
| `operation` | string | yes | `register` \| `update_credentials` \| `deregister` \| `resume` |
| `account_id` | string | update/deregister/resume | The broker account to act on |
| `display_name` | string | `register` | Name for the new account |
| `broker_type` | string | `register` | `alpaca` \| `ibkr` (offline is rejected) |
| `mode` | string | `register` | `paper` \| `live` — the account's mode, fixed at registration (case-insensitive). Other operations ignore it |
| `credentials_json` | string | register/update | Broker-specific credential blob (Alpaca `{"api_key":…,"api_secret":…}`; IBKR `{"consumer_key":…,"access_token":…,"access_token_secret":…,"ibkr_account_id":…,"signature_key":…,"encryption_key":…,"dh_prime":…}`, the last three as PEM strings) |
| `reason` | string | no | Operator-supplied context for why the halt is being cleared (resume only; default `""`) |

- **register** → `{"account": …}` with `credential_status`; the submitted credentials are never
  returned. `mode` is required. Registering a **live** account, and rotating a live account's
  credentials, need a session with the trading scope (`x-access-scope` bit `0x08`) and live trading
  enabled on the deployment; the backend's refusal (`PERMISSION_DENIED: trading scope required for a
  live account`, or `FAILED_PRECONDITION`) is returned as the tool error.
- **update_credentials** → `{"account": …}` for the rotated account. The backend rejects an offline
  account (`FAILED_PRECONDITION`) and invalid JSON (`INVALID_ARGUMENT`).
- **deregister** → `{"deregistered": true, "account_id": …}`. Works for broker **and** offline
  accounts (the RPC returns nothing; the confirmation is synthesized from the input).
- **resume** → `{"account": …}` with `halted: false` (feature 169). Clears the persistent and
  in-memory halt on the specified broker account so the reconciliation poller resumes ticking.
  Idempotent — resuming an already-running account is a no-op success. Emits an
  `account.halt.resumed` ledger event and an INFO-level alert via xstockstrat-notify. **Requires
  admin scope** (`x-access-scope` bit `0x04`); unlike the other operations which use ownership
  gating, `resume` acts on **any** account (the admin is un-halting on behalf of the platform).

**Errors:** `unknown operation '<op>'` (expected `register/update_credentials/deregister/resume`);
missing required args per operation; `register requires mode: 'paper' or 'live'` (checked after
the broker-type and missing-field errors); `ToolError` (resume without admin scope); offline steer on
`register` (`broker_type=offline`); unsupported `broker_type`; `broker account not found`;
`permission denied` (non-owner); `FAILED_PRECONDITION` (update_credentials on an offline account);
`INVALID_ARGUMENT` (malformed `credentials_json`); `ToolError` → no verified caller claims.

---

### `list_accounts`

List the **caller's own** accounts — broker **and** offline together (read-only, feature 164). No
parameters. Offline accounts (feature 157) appear alongside broker accounts, each distinguishable by
its `broker_type` (`BROKER_TYPE_ALPACA` / `BROKER_TYPE_IBKR` / `BROKER_TYPE_OFFLINE`). Ownership is
resolved server-side from the verified `x-user-id`. Credentials are not part of a `BrokerAccount` and
are never returned.

Returns `{"accounts": [...]}` — the caller's accounts; empty list when the caller owns none. Each
account reports `is_paper` (its mode, fixed at registration) and `broker_unreachable` — `true` while
new and edited orders on the account are blocked because its broker could not be read; the block
clears by itself once the broker answers.

**Errors:** `permission denied`; `ToolError` → no verified caller claims.

---

### `get_positions`

List **all positions** for the calling user across all accounts — broker and offline (read-only,
feature 169). User-bound: forwards only the caller's `x-user-id`; admins see only their own
positions.

| Parameter | Type | Default | Description |
|---|---|---|---|
| `limit` | int | `0` | Max positions per page; 0 = server default (100, max 500) |
| `page_token` | string | `""` | Opaque token from a prior call's `next_page_token` |

Returns `{"positions": [...], "next_page_token": "<str>"}` — each position uses snake_case proto
field names; all non-optional fields are present, including zeros (optional fields such as
`mark_as_of` are omitted when unset). Each position carries `day_pnl`, `day_pnl_pct`,
`unrealized_pnl_pct`, `mark_source` and `mark_as_of` (feature 240). An empty `next_page_token` means
no more pages.

**Errors:** `ToolError` → no verified caller claims.

---

### `get_positions_by_account_id`

List positions for a **single account** owned by the calling user (read-only, feature 169).
User-bound: forwards only the caller's `x-user-id`. If the caller does not own the account,
the backend returns an empty list (no data leakage).

| Parameter | Type | Default | Description |
|---|---|---|---|
| `account_id` | string | _(required)_ | The account to query |
| `limit` | int | `0` | Max positions per page; 0 = server default (100, max 500) |
| `page_token` | string | `""` | Opaque token from a prior call's `next_page_token` |

Returns `{"positions": [...], "next_page_token": "<str>"}` — same shape as `get_positions`
(including `day_pnl`, `day_pnl_pct`, `unrealized_pnl_pct`, `mark_source` and `mark_as_of`).

**Errors:** `ToolError` → `account_id` is empty; `ToolError` → no verified caller claims.

---

### `query_bars`

Query stored **daily OHLCV bars** for a symbol from `xstockstrat-marketdata` (read-only, feature 204).
Daily is the only requestable interval (feature 143) — `timeframe` defaults to and normalizes to
`1Day`. Omitting `start_date` returns the newest page.

| Parameter | Type | Default | Description |
|---|---|---|---|
| `symbol` | string | _(required)_ | Ticker to query |
| `timeframe` | string | `"1Day"` | Normalized to `1d`; any other value is rejected |
| `start_date` | string \| null | `null` | ISO-8601 range start; omit for the newest page |
| `end_date` | string \| null | `null` | ISO-8601 range end |
| `limit` | int | `500` | Bars per page; capped at **1000** |
| `page_token` | string | `""` | Opaque token from a prior call's `next_page_token` |
| `format` | `"json"` \| `"csv"` | `"json"` | Output shape (see below) |

**Returns (`format="json"`):** `{"bars": [...], "next_page_token": "<str>", "last_refreshed": "<iso|null>"}`
— each bar uses snake_case proto field names (`time`/`open`/`high`/`low`/`close`/`volume`/…); zero
values may be absent (proto3). `last_refreshed` is the newest `bar.time` in the page (null when empty).

**Returns (`format="csv"`):** a one-element list with an `EmbeddedResource` (`mimeType: text/csv`, URI
`xstockstrat:///data-explorer/bars/<symbol>`) whose text has the header `time,open,high,low,close,volume`.

**Errors:** `ToolError` → gRPC failure (mapped message) or no verified caller claims;
`ToolError` → unknown `timeframe`.

---

### `query_fundamentals`

Query a symbol's **fundamentals** from `xstockstrat-marketdata` (read-only, feature 204). `missing_metrics`
(per snapshot / per period) names the canonical metrics the provider did not supply — **authoritative**,
never inferred from a zero value (MARKETDATA-11).

| Parameter | Type | Default | Description |
|---|---|---|---|
| `symbol` | string | _(required)_ | Ticker to query |
| `mode` | `"snapshot"` \| `"historical"` | `"snapshot"` | Latest cached snapshot, or point-in-time filings |
| `period_types` | list[string] \| null | `null` | historical only — `["quarterly","annual"]`; empty = both |
| `range_start` | string \| null | `null` | historical only — ISO-8601 `period_end ≥` filter |
| `range_end` | string \| null | `null` | historical only — ISO-8601 `period_end ≤` filter |
| `limit` | int | `50` | historical only — periods per page; capped at **50** |
| `page_token` | string | `""` | historical only — token from a prior `next_page_token` |
| `format` | `"json"` \| `"csv"` | `"json"` | Output shape (see below) |

**Returns (`mode="snapshot"`, json):** `{"fundamentals": {...}, "last_refreshed": "<as_of|null>", "missing_metrics": [...]}`.

**Returns (`mode="historical"`, json):** `{"periods": [...], "next_page_token": "<str>", "last_refreshed": "<max filed_date|null>", "missing_metrics": [...]}`
— `missing_metrics` is the union across the returned periods; each period also carries its own list.

**Returns (`format="csv"`):** a one-element list with an `EmbeddedResource` (`mimeType: text/csv`, URI
`xstockstrat:///data-explorer/fundamentals/<symbol>`); cells for metrics in `missing_metrics` are blank.

**Errors:** `ToolError` → gRPC failure or no verified caller claims; `ToolError` → unknown `mode`.

---

### `manage_user`

Administer users (**ADMIN only**, feature 183). A non-admin caller is rejected with a `ToolError`
("manage_user requires admin scope") before any backend call. The caller's derived `x-access-scope`
is forwarded so identity's `adminGate` is the authoritative gate. Passwords are write-only — never
echoed in the result or logged.

| Parameter | Type | Default | Description |
|---|---|---|---|
| `operation` | string | _(required)_ | `create` \| `set_roles` \| `set_active` \| `reset_password` |
| `user_id` | string | `""` | Target user (required for set_roles/set_active/reset_password) |
| `email` | string | `""` | New user's email (required for create) |
| `password` | string | `""` | Plaintext password (required for create/reset_password); write-only |
| `roles` | list[str] | `null` | Non-empty subset of `admin`/`trader`/`viewer` (required for create/set_roles) |
| `active` | bool | `null` | Required for set_active (true/false) |

Returns the created/updated user (`userId`, `email`, `roles`, `isActive`) for create/set_roles/
set_active; `{"success": true, "userId": ...}` for reset_password.

**Errors:** `ToolError` → non-admin; `ToolError` → unknown operation, unknown/empty role, or a
missing required arg; `ToolError` → `NOT_FOUND` ("user not found"), or the last active admin cannot
be demoted/deactivated (`FAILED_PRECONDITION` "cannot remove last admin").

### `list_users`

List all users (**ADMIN only**, read-only, feature 183). Returns `{"users": [...]}` with password-free
views (`userId`, `email`, `roles`, `isActive`, `createdAt`). No parameters.

**Errors:** `ToolError` → non-admin; `ToolError` → no verified caller claims.

### `get_user`

Read one user by id (**ADMIN only**, read-only, feature 183).

| Parameter | Type | Default | Description |
|---|---|---|---|
| `user_id` | string | _(required)_ | The user to read |

Returns the password-free user view. **Errors:** `ToolError` → non-admin; `ToolError` →
empty `user_id`; `ToolError` → `NOT_FOUND` ("user not found").

### `admin_get_user_metadata`

Read **any** user's profile metadata by `user_id` (**ADMIN only**, read-only, feature 183). Distinct
from the self-only `get_user_metadata` — the target is the request-body `user_id`, not the caller.

| Parameter | Type | Default | Description |
|---|---|---|---|
| `user_id` | string | _(required)_ | The target user |

Returns `userId`, `email`, `phone`, `displayName`, `metadata`, `metadataUpdatedAt`.
**Errors:** `ToolError` → non-admin; `ToolError` → empty `user_id`; `ToolError` →
`NOT_FOUND` ("user not found").

### `admin_set_user_metadata`

Partial-update **any** user's profile metadata by `user_id` (**ADMIN only**, feature 183). Only
provided fields change; email is read-only. Distinct from the self-only `set_user_metadata`. The write
emits a ledger audit event (`identity.user.metadata_updated`, acting admin + target, no values).

| Parameter | Type | Default | Description |
|---|---|---|---|
| `user_id` | string | _(required)_ | The target user |
| `phone` | string | `null` | Optional new phone |
| `display_name` | string | `null` | Optional new display name |
| `metadata` | object | `null` | Optional JSON object (max 8KB) |

Returns the updated profile (same shape as `admin_get_user_metadata`). **Errors:** `ToolError`
→ non-admin; `ToolError` → empty `user_id` or no field provided; `ToolError` → `NOT_FOUND`, or
`INVALID_ARGUMENT` ("metadata exceeds 8KB limit").

---

## Usage Patterns

A source's `extraction_instructions` override this generic guidance in both ingestion patterns
below: the steps show the tool sequence, the instructions say what counts as a signal and which
values to send.

- **Clock.** The seeded and generic instructions ingest only content from the last 24 hours, so the
  agent must know the current date **and time of day**. A host that knows only the date, with no
  clock tool, ingests nothing from mediated sources until the operator supplies the time.
- **Watchlist expiry.** A `watchlist` signal's `valid_until` expires the watchlist entry it creates,
  but not an entry that was already on the list without an expiry or was added manually — see
  `docs/runbooks/signal-watchlist-expiry-backfill.md`.

### Email newsletter ingestion

A source's `extraction_instructions` override this generic guidance.

```
1. list_signal_sources(source_type=["mediated_email_attachment", "mediated_linked_email"])
   → confirm extractor_tool == "extract_email_content" for each source
   → read each source's extraction_instructions

2. extract_email_content(source_slug="<slug>", attachments_b64=["<base64-pdf>"])
   → raw_text: newsletter content

3. Follow the source's extraction_instructions to extract signal fields from raw_text
   (symbol, direction, conviction, dates)

4. ingest_signal(source="<slug>", symbol="NVDA", direction="buy",
                 valid_from="2026-05-01T00:00:00Z", conviction=0.85)
   → signal_id
```

### Website signal ingestion

A source's `extraction_instructions` override this generic guidance.

```
1. list_signal_sources(source_type=["mediated_simple_website", "mediated_authenticated_website"])
   → confirm extractor_tool == "extract_website_content" for each source
   → read each source's extraction_instructions

2. extract_website_content(source_slug="<slug>")
   → raw_text: the whole body fetched from config_json.url (scrape_selector is only a hint)

3. Follow the source's extraction_instructions to extract signal fields from raw_text

4. ingest_signal(source="<slug>", symbol="AAPL", direction="buy",
                 valid_from="2026-05-01T00:00:00Z", conviction=0.7)
   → signal_id
```

### Alert-only notification (no signal)

```
emit_alert(severity="info", category="system",
           title="Backtest complete", body="sma_crossover on NVDA: Sharpe 1.4")
```

### Strategy management

```
1. manage_formula(operation="register", name="rsi_div", source="<python source>")
   → formula_id   (private to you; the author is your verified identity)

2. manage_strategy(operation="register", strategy_id="rsi_sma_combo",
                  display_name="RSI + SMA",
                  components=[
                    {"ref_name": "sma_fast", "kind": "builtin", "indicator": "SMA", "params": {"period": 20}},
                    {"ref_name": "rsi", "kind": "formula", "formula_id": "<formula_id>"}
                  ],
                  entry_rule='{"op":"AND","conditions":[{"lhs":"sma_fast","fn":"crosses_above","rhs":"rsi"}]}')
   → strategyId

3. run_backtest(strategy_id="rsi_sma_combo", symbols=["NVDA"])
   → backtest_id
```

Or start from a curated template (feature 224):

```
1. list_templates(kind="strategy")                         → templates[].meta.templateId
2. instantiate_template(kind="strategy", template_id="<id>") → your private strategyId
3. run_backtest(strategy_id="<strategyId>", symbols=["NVDA"])
```

### Correlating list responses

The `list_accounts`, `get_positions`, `get_positions_by_account_id`, `list_opportunities`, and
`list_strategies` responses correlate on three keys. Join **only** on these; the two non-joins below
have no linking field, so do not invent them. (This is the same guidance the `list_correlation_guide`
prompt and the server `instructions` deliver to a connected agent — mirrored here for maintainers.)

| Join key | Left | Right | Meaning |
|---|---|---|---|
| `account_id` | `list_accounts[].id` | `get_positions[].account_id` | Which account holds a position. The same `id` is the `account_id` argument to `get_positions_by_account_id`. |
| `strategy_id` | `list_strategies[].strategy_id` | `list_opportunities[].strategy_id` | Which stored strategy produced a ranked opportunity. |
| `symbol` | `get_positions[].symbol` | `list_opportunities[].symbol` | What you hold vs. what the Decide-queue recommends for the same ticker. An opportunity's `provenance` also carries `"position"` when a holding seeded the row. |

**Non-joins (no linking field — never fabricate them):**

- A position carries **no `strategy_id`** — you cannot join `get_positions` to `list_strategies`
  directly (only inferred via `symbol` → `list_opportunities`).
- An opportunity and a strategy carry **no `account_id`** — `list_opportunities` and
  `list_strategies` are user-scoped, not account-scoped.

Stitch order: `list_accounts` → `get_positions` (group by `account_id`) → match `symbol` in
`list_opportunities` → look up `strategy_id` in `list_strategies`. All five tools are user-scoped
(caller's own data only).

---

## Config Keys

| Key | Default | Description |
|---|---|---|
| `agent.signal.alert_threshold` | `0.6` | Minimum `conviction` to trigger auto-alert on `ingest_signal` |
| `agent.oauth.client_id` | `xstockstrat-agent` | OAuth client ID (future: feature `agent-mcp-oauth`) |
| `agent.oauth.allowed_redirect_uris` | _(empty — registration is refused)_ | Comma-separated exact redirect URIs that may register |


---

