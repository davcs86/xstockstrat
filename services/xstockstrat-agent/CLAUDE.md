# xstockstrat-agent — CLAUDE.md

<!-- context-forge:constitution-pointer:start -->
> **Constitution:** non-obvious local invariants (ephemeral per-call gRPC channels, lazy `gen.*` imports, caller scope via `effective_access_scope` (AGENT-11), `JWT_SECRET` OAuth-txn-signing, `aud`-bound JWT) live in [`docs/context-constitution.md`](docs/context-constitution.md); defects in [`docs/context-constitution-findings.md`](docs/context-constitution-findings.md). Inherits the root [`PLAT-*` constitution](../../docs/context-constitution.md).
<!-- context-forge:constitution-pointer:end -->

## Role

Python MCP (Model Context Protocol) server exposing AI-agent tools for signal ingestion,
alerting, backtesting, strategy/formula/source management, and live-strategy control
(`MCP_TRANSPORT=http`, port 9000). It serves **one remote MCP transport** from a root ASGI
dispatcher (`app/main.py` `handle_mcp`): **Streamable HTTP** (MCP 2025-03-26) at the agent root
`/` — which is what the **Claude.ai remote connector** speaks against the connector URL
(`AGENT_PUBLIC_URL`, `${APP_URL}/agent`, stripped to `/` by DO ingress). The legacy HTTP+SSE
transport at `/sse` + `/messages` was **removed by feature 079**; those paths now return 404
naming the replacement URL.
In HTTP mode it also runs a second listener: the internal tool-catalog gRPC server
(`AgentService.ListTools`, `GRPC_PORT` 50061, mutual TLS, `xstockstrat-ui` peer certificate only —
`app/catalog_service.py`), started before the HTTP server. It is not started in stdio mode.
The agent is a platform edge: `CallerPropagationMiddleware` forwards the `x-user-id` /
`x-access-scope` / `x-trace-id` trio on every backend gRPC from verified claims (constitution
**AGENT-4**). Identity travels only in `x-user-id`; set a body `user_id` only when it is a target/scope
selector (e.g. config per-user scope, `emit_alert` target, `IssueAuthCode`
subject), never to name the caller. Trading ignores the body `user_id` on `ListOrders`; the owner
is `x-user-id`. Backend role checks *verify* admin from the forwarded
`x-access-scope`. The strategy tools (`manage_strategy`/`set_strategy_live`) are the exception since feature
133 — they are **ownership**-gated on the forwarded `x-user-id`, not admin-gated. See §
Management-tool authorization.

## MCP Tools

The agent registers forty-five tools plus one MCP prompt (`list_correlation_guide`, feature 197) and a
server `instructions` string (`create_server`, `app/main.py`); the full per-tool parameter/return/error
reference is `docs/runbooks/mcp-tools.md`.

- `get_backfill_status` returns per-symbol `symbol_results` (`{symbol, outcome, reason}`, always present) for symbols that wrote nothing: `empty`, `skipped` (flagged delisted and unservable — not a failure, not in `failed_symbols`) or `failed` (feature 352), or `incomplete` (feature 364: a GAPS_ONLY bars job verified that sessions in the range are still missing — `reason` lists `missing sessions YYYY-MM-DD..YYYY-MM-DD[; …]`, the symbol is not in `failed_symbols`, and the job ends PARTIAL).

### Management-tool authorization

Tool refusals are raised as `ToolError` with a `CODE: body` message so the MCP caller sees why a call was refused (constitution **AGENT-5**).

The management tools that hit a backend **admin** gate — `cancel_backfill`,
`run_fundamentals_scan`, and a **global** (`user_id` omitted) `set_config` write — forward the **real
calling user's** derived `x-access-scope` on their backend gRPC calls (feature 092;
`set_config` has done this since feature 073). The scope is derived from the caller's identity roles
by `app/scopes.py` `roles_to_access_scope` (a port of the UI's `rolesToAccessScope`) via the shared
`app/tools.py` `_caller_access_scope(ctx, tool)` helper, so a **non-admin operator is rejected
`PERMISSION_DENIED`** by the backend gate rather than silently succeeding under a hardcoded admin
override. `trigger_backfill` still forwards the caller's real scope the same way, but since feature
343 ingest `TriggerBackfill` admits an admin (ADMIN bit `0x04`) **or** a non-admin request inside
its self-serve envelope; a request outside it is refused `PERMISSION_DENIED`
("self-serve backfill denied: <token>"), and a duplicate for a symbol already in flight
`ALREADY_EXISTS`. `manage_signal_source` is
**owner-gated** since feature 224: any caller manages their own sources (ingest resolves the owner
from `x-user-id`), and platform `system` sources are read-only to everyone. The claims come from `app/main.py` `_authorized`, which
publishes them on the request's ASGI scope under `MCP_CLAIMS_SCOPE_KEY`; each tool reads them via its
injected `ctx: Context`.

**User-admin tools** (`manage_user`, `list_users`, `get_user`, `admin_*_user_metadata`, feature 183)
call `_require_admin` before any backend call; the target user is the body `user_id`, never
`x-user-id`; passwords are never echoed or logged.

**`manage_strategy` / `set_strategy_live` are now ownership-gated, not admin-gated (feature 133).**
The analysis `ManageStrategy`/`SetStrategyLive` admin gate was **removed**: strategies are per-user
(composite `(user_id, strategy_id)` PK), so **any authenticated caller acts on their OWN strategies**
and a non-owner is rejected `PERMISSION_DENIED`. Both tools (and the read tools `run_backtest`,
`get_strategy`, `list_strategies`) forward the caller's own **`x-user-id`** — resolved via
`_caller_user_id(ctx, tool)` — so analysis resolves ownership from the header (never the request
body).

**`manage_strategy operation='score'` depends on a gRPC trailer contract (feature 283).** It reads
trailer `x-score-excluded-symbols` (a compact JSON array of strings) from analysis's `ScoreStrategy`
via the call-object form (`call = stub.ScoreStrategy(...)`, then `await call.trailing_metadata()`);
a missing or unparseable trailer yields `excluded_symbols: null` plus a WARN. Both services' suites
assert the key literal (`tests/test_score_trailer_loopback.py`).

**The watchlist tools are ownership-gated too (feature 148).** `list_watchlists`, `get_watchlist`,
`manage_watchlist`, and `manage_watchlist_symbols` forward **only** the caller's own `x-user-id` (via
`_caller_user_id` + `_metadata(("x-user-id", …))`) and never an admin `x-access-scope` —
`xstockstrat-portfolio` resolves ownership from the header (`loadOwned`) and returns
`PERMISSION_DENIED` for a non-owner. `manage_watchlist`'s `update` verb is a **read-modify-write
merge**: because the backend `UpdateWatchlist` is replace-all (its repo clears then re-inserts the
stock rows), the tool `GetWatchlist`s first and preserves every field the caller omitted, so a
name-only update cannot wipe the list's stocks. New entries the curation tools add are stamped
`WATCHLIST_ENTRY_SOURCE_MANUAL`, distinct from the `SIGNAL` entries the `ingest_signal`
`direction='watchlist'` path adds.
A symbol the platform cannot serve (OTC, or not an active tradable US equity) is **refused, not
added** (feature 282): `create`, the read-modify-write `update` and `add` always return a `refused`
list of `{symbol, reason}` (`reason` = `UNSERVABLE_REASON_OTC` | `UNSERVABLE_REASON_NOT_TRADABLE`),
and a name-only `update` drops and reports a stored symbol that is now unservable; the
`default_strategy_id` field-mask update never classifies. `ingest_signal`'s watchlist auto-add
reports a refusal as `watchlist_refused` (present only when non-empty) and still succeeds. A mistyped
or newly listed ticker is refused until the next asset-set refresh (default 6h, max 24h).
Every watchlist the four tools return marks each binding with `delisted` (bool) and, when true,
`delisted_reason` (the `UnservableReason` name) and `first_unservable_date` (`YYYY-MM-DD`, omitted
when malformed) — one projection, `_watchlist_to_dict` (feature 352). A replace-all `update` still
drops a flagged symbol and reports it in `refused`.

**`manage_formula` is different** — it forwards **no** admin scope (plain `_metadata()`); the
indicators backend enforces an **author-ownership** check instead (no admin override since feature 224;
`system`-authored formulas are immutable to every caller).
It is not a hardcoded-admin forwarder and was left unchanged by feature 092.

`manage_signal_source`/`instantiate_template` write a source bearer as the caller's own per-user secret
under an opaque `ingest.mcp_credential.<uuid>` key. A failed register leaves the secret unreferenced;
the operator orphan sweep (`docs/runbooks/config-rollout.md`) reclaims it.

### OAuth 2.1 edge auth (feature 049 Part B)

Stateless OAuth 2.1 RS + AS facade (state lives in identity; the `txn` blob is HMAC-signed with
`JWT_SECRET`); MCP requires an `aud`-bound JWT (`aud` == `AGENT_PUBLIC_URL`). Routes, the `aud`-binding
contract and the discovery path-insertion quirk → `oauth.md` in this service's `docs/` folder.
This is the MCP auth path in `auth.mode` `local` and `both`. A code is issued only after the signed-in person
allows the named application on the UI's `/auth/oauth-approve` (feature 407; details in `oauth.md`).

### SSO (feature 345)

`identity` / `auth.mode` (`local` | `both` | `oidc`, read per request by `app/sso_mode.py#current_auth_mode`) picks
the MCP auth path. In `oidc` the agent is a resource server for `agent/oidc.issuer` only (`app/sso_auth.py`,
`app/jwks.py`): it verifies the issuer's access token, resolves `(iss, sub)` to the xstockstrat user with identity
`ResolveExternalIdentity` (cached 60 s), stamps that `user_id` and `roles_to_access_scope(roles) & scopes_to_mask(granted)`,
and 404s the built-in OAuth routes. An unknown role number in the Resolve response is dropped (scope only narrows) and logged as one
WARNING per distinct value per process, `Dropped unknown role number <n> from ResolveExternalIdentity`, on logger
`app.sso_mode`. The web UI's SSO uses the `ui/oidc.*` keys; users connect their issuer account
through Link SSO in the UI while the mode is `both`. Statuses and PRM by mode → `oauth.md` in this service's `docs/` folder; connector setup →
`docs/runbooks/mcp-tools.md`.

## Config Keys Consumed

Namespace: `agent` (plus `indicators` for the formula deadline and `identity` for `auth.mode`). Keys are listed and read as namespace-relative
(`signal.alert_threshold`); logs and tool text may print the FQN `agent.<key>`. Reads are lifespan `WatchConfig`
snapshot lookups (constitution **AGENT-9**); an absent key falls back to the caller's default. The `ExecuteFormula`
deadline is derived per call by `client.formula_deadline_s()`: `sandbox.timeout_ms` plus `sandbox.startup_grace_ms`
(both namespace `indicators`) plus a fixed margin, capped at `_LONG_RPC_TIMEOUT_S` with a WARN.

| Key | Type | Default | Description |
|---|---|---|---|
| `auth.mode` (namespace `identity`) | string | `local` | MCP auth path (feature 345): `oidc` → issuer tokens only; else the built-in OAuth server. Any other value → `local` + WARN `auth_mode_invalid` once per value |
| `oidc.issuer` | string | `""` | Issuer whose access tokens MCP accepts in `auth.mode` `oidc` (feature 345); invalid or empty → every MCP call and the PRM answer 503, ERROR `sso_issuer_invalid` |
| `oauth.registration_enabled` | bool | `true` | Allow RFC 7591 DCR at `/oauth/register` (disabled ⇒ 403; policy snapshot absent ⇒ 503) |
| `oauth.allowed_redirect_uris` | string | `""` | Comma-separated exact redirect URIs that may register; empty = registration is refused |
| `signal.alert_threshold` | float | `0.6` | Conviction threshold above which `ingest_signal` auto-emits an alert (feature 093 — was env-blind, so effectively always the default; now env-scoped, best-effort) |
| `extract.max_redirects` | int | `5` | Max redirect hops the `extract_*` fetch path follows; each hop's scheme + resolved address is re-validated (SSRF hardening, feature 207) |
| `extract.max_bytes` | int | `5000000` | Max response body bytes read before the `extract_*` fetch aborts (feature 207) |
| `extract.connect_timeout_seconds` | float | `10.0` | Connect timeout for the `extract_*` fetch (feature 207) |
| `extract.read_timeout_seconds` | float | `30.0` | Read timeout for the `extract_*` fetch (feature 207) |
| `extract.call_budget_seconds` | float | `35` | Whole-call budget (s) for the `extract_*` URL fetches, entered after `_get_source` and the attachments (feature 314); non-finite/≤0 → `35`; SetConfig-bounded `[5,35]` (auth 10 + source lookup 10 + budget ≤ 55 s); seeded by the `*_mcp_deadline_budget` config migration |
| `opportunities.read_timeout_seconds` | float (int accepted) | `40` | gRPC deadline (s) on analysis `ListOpportunities` (feature 227); invalid/≤0 → `40`; SetConfig-bounded `[30,44]` so auth 10 + policy read 3 + value ≤ 57 s (feature 314); seeded by config migration `041` |

Per-user rows of `opportunities.read_timeout_seconds` are never read (the agent watches global config only), so
the `*_mcp_deadline_budget` clamp leaves them as stored; a future per-user watch must re-run that clamp first.

## Observability (feature 294-signal-map-instrumentation)

- No `loop tick ok`: the agent has no tick loops.
- Instruments are declared in `app/telemetry.py`; their label values are closed sets.
- The catalog RPC records `rpc.server.duration` (derived from its gRPC server span), beside `mcp.tool.duration` for tool calls.
- Load-bearing logs: INFO `first successful tool call` once per user per process; ERROR `Unexpected error validating JWT claims: <ExceptionClass>: ...` names the exception class and never the token; the OAuth grant-failure WARN carries the gRPC code name; ERROR `Unexpected error authenticating an SSO token: <ExceptionClass>` (logger `app.sso_auth`) carries the traceback and never the token or a claim value; WARN `Dropped unknown role number <n> from ResolveExternalIdentity` (logger `app.sso_mode`), once per distinct value per process.

## Environment Variables

> mTLS: `MTLS_CERT`/`MTLS_KEY`/`MTLS_CA_CERT` required — fail-closed client dials via `app/mtls.py` `secure_channel`, and in HTTP mode the catalog gRPC server needs them at boot: without them the process stops before port 9000 listens (root CLAUDE.md § Environment Variable Naming Convention).

```text
MCP_TRANSPORT=http   # `sse` still accepted as a deprecated alias
MCP_HTTP_PORT=9000   # `MCP_SSE_PORT` still accepted as a deprecated fallback
GRPC_PORT=50061      # internal tool-catalog gRPC server (HTTP mode only); never published
JWT_SECRET=<shared secret>   # HMAC-signs the OAuth txn blob (feature 147, replacing the removed MCP_AGENT_SECRET) — not sent as an outbound header
<SERVICE>_ENDPOINT=…   # one per backend (ingest … marketdata), values in docker-compose.yml
UI_BASE_URL=http://localhost:3000
AGENT_PUBLIC_URL=http://localhost:9000   # ${APP_URL}/agent in DO
```

## Running Tests

```bash
uv sync --extra dev
uv run pytest --cov=app
```
