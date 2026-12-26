# Recon: fix-oauth-client-approval

**Created**: 2026-12-26
**From**: product-spec.md
**Tree**: feature/fix-oauth-client-approval@98ac06e5 ≡ origin/feature/fix-oauth-client-approval (origin/main-dev 447131cb merged)
**Affected services**: xstockstrat-agent, xstockstrat-ui, xstockstrat-config (xstockstrat-identity read-only)

---

## Objective

In `auth.mode` `local` and `both`, the agent's built-in OAuth server must issue an authorization code only after
the signed-in person allows the named application, on a same-origin `POST`. An authorization request must be
honoured only in the browser that started it and only for a short time, and registration must be refused while
`agent` / `oauth.allowed_redirect_uris` is empty.

## Codebase Map

- **`xstockstrat-agent`** (Python, Starlette)
  - Entry point: `services/xstockstrat-agent/app/main.py:105-297` (`build_http_app`); routes `:290-293`, all
    wrapped in `_legacy_only` `:215-223` (404 in `oidc`); `Mount("/")` must stay last `:294-295`;
    `Starlette(routes=…, lifespan=…)` `:297` has no middleware (no CORS, no Origin check).
  - Handlers: `services/xstockstrat-agent/app/oauth_server.py` — `_txn_key` `:40-46`, `_sign_txn` `:49-56`,
    `_verify_txn` `:59-74`, `register` `:77-147` (empty allow-list branch `:130`), `authorize` `:150-197` (txn
    fields `:181-189`, redirect to the UI `:190-197`), `callback` `:200-245` (session cookie `:214`, code issue
    `:232`, redirect `:243-245`), `token` `:262-297` (form read `:267`).
  - Identity client: `services/xstockstrat-agent/app/client.py` — `register_oauth_client` `:1551-1564`,
    `get_oauth_client` `:1567-1578` (returns `client_id`, `redirect_uris` only), `issue_auth_code` `:1581-1600`,
    `validate_token` `:1603-1623` (returns `user_id`, `email`, `roles`, `aud`); all `timeout=_RPC_TIMEOUT_S` `:45`.
  - Config-read pattern: `app/config/watcher.py:69-86` (`has_snapshot`, `read_value`); mode
    `app/sso_mode.py:44-49` (`current_auth_mode`).
  - Env (read at import): `UI_BASE_URL` `oauth_server.py:33`, `AGENT_PUBLIC_URL` `:34`, `JWT_SECRET` `:37`. The
    agent has no `APP_URL`. Values: `.do/app.yaml:394-397`, `.do/app.dev.yaml:393-400`,
    `deploy/homelab/compose.yml:347-349` (`UI_BASE_URL=${APP_URL}`, `AGENT_PUBLIC_URL=${APP_URL}/agent`);
    `docker-compose.yml:575-577` (`http://localhost:3000`, `http://localhost:9000`).
  - Metric: `oauth.txn.rejected` `app/telemetry.py:340`; reasons `malformed | bad_sig | decode | state_mismatch`
    documented at `app/tool_metrics.py:50-52` (not enforced in code).
  - Migrations: none. CI: `.github/workflows/ci.yml:507-509,547-550` (`--cov=app --cov-fail-under=40`).
- **`xstockstrat-ui`** (SvelteKit)
  - Page: `services/xstockstrat-ui/src/routes/auth/oauth-login/+page.server.ts` — `authorization(url)` `:8-16`,
    `load` `:18`, `default` action `:21-33` (sign-in, then 303 to the agent callback `:28-32`); `+page.svelte`
    (kit `Alert, Button, Card, Field, Input`; plain `<form method="POST" novalidate>`, works without JavaScript).
  - Helpers: `src/lib/server/oauthCallback.ts:6-13` (`resolveAgentCallback`), `src/lib/server/sameOrigin.ts:10-48`
    (`appOrigin`, `isSameOrigin`, `isFormPost`), `src/lib/server/passwordSignIn.ts:19-23`,
    `src/lib/server/auth.ts:63` (`getSessionFromRequest`), cookies `auth.ts:77-82` (`httpOnly`, `sameSite: 'lax'`,
    `path: '/'`).
  - Session handle: `src/lib/server/sessionHandle.ts:21-38` (`PUBLIC_PREFIXES` holds `auth/login`,
    `auth/oauth-login`); on a public path `locals.session` is null and no refresh runs `:82-83,171`.
  - Hooks: `src/hooks.server.ts:22-30,49` (`formOrigin`, `if_present`); `vite.config.ts:22` turns SvelteKit's own
    check off.
  - Identity client: `src/lib/server/connectClients.ts:105`; the UI calls no OAuth-client RPC.
  - Env: `APP_URL`, `AGENT_PUBLIC_URL` — `.do/app.yaml:650-653`, `deploy/homelab/compose.yml:304-305`,
    `docker-compose.yml:517,520`; e2e `playwright.config.ts:175,178`.
- **`xstockstrat-config`** (Node)
  - Last migration: `067_trading_reconciliation_unreachable_ticks` → next `068`.
  - Seed rows: `services/xstockstrat-config/migrations/041_heal_config_keys_to_reader_catalog.up.sql:44-45`
    (applied; value and default `''` for the allow-list, `true` for `oauth.registration_enabled`).
  - No SetConfig validator for either key (`src/grpc/configServiceImpl.ts:115-199`).
- **`xstockstrat-identity`** (Go, unchanged)
  - `packages/proto/identity/v1/identity.proto:92-97` `OAuthClient{client_id=1, redirect_uris=2, client_name=3,
    created_at=4}`, returned by `GetOAuthClient` `:19,104`.
  - `services/xstockstrat-identity/internal/service/oauth.go:20-37` (register: https only; `client_name` not
    validated, no length limit), `:39-53` (get), `:62-85` (issue: exact redirect membership); code TTL 60 s
    `internal/repository/oauth.go:53-57`.

## Patterns to REUSE

- Application name for the screen → `OAuthClient.client_name` is already on the wire
  (`identity.proto:92-97`); extend the return of `client.py:1567-1578`. No proto or identity change.
- Signed stateless request → extend `_sign_txn` / `_verify_txn` (`oauth_server.py:49-74`); keep `JWT_SECRET`
  (AGENT-6) and the no-store design (`docs/oauth.md:8-11`).
- Reading a form `POST` in the agent → `oauth_server.py:267`.
- New built-in route → wrap in `_legacy_only` (`main.py:215-223`; `docs/context-constitution.md:39`) and add it to
  the parametrized list at `tests/test_sso_routes.py:147-162`.
- Same-origin `POST` precedent → `isSameOrigin(req, 'required')` (`sameOrigin.ts:19`), used at
  `routes/api/auth/sso/start/+server.ts:29`.
- Short-lived transaction bound to a browser → UI precedent `src/lib/ssoTxn.ts` (ledger insights 2026-12-02).
- Server-rendered confirm card without JavaScript → `routes/(app)/accounts/authorized-apps/+page.svelte:125-142`
  (`Card`, hidden inputs, `FormActions`, two `Button`s).
- Agent test harness → `tests/test_oauth.py:23-26` (`TestClient(build_http_app())`), `patch.object(client, …)`,
  `install_watcher` (`tests/test_config_watcher.py:46-50`), `tests/conftest.py:119-163`.
- UI test data → `e2e/fixtures/INVENTORY.md:12-14,122`, `e2e/helpers/auth.ts:92-111`, fixture client in
  `e2e/mock-backend.ts:417-431`.
- Config metadata change → guarded `UPDATE … WHERE description = '<old>'` (`migrations/052_…up.sql:21-25`), or
  with an audit row (`062_…up.sql:22-37`); then regenerate `scripts/config-wiring-stored.json`
  (`.github/workflows/ci.yml:1617-1660`).

## Existing Business Rules (preserve / extend)

- **CHANGE** `@AC-32 @feature-345` "Both mode keeps the built-in OAuth server for MCP"
  (`services/xstockstrat-agent/acceptance/authelia-sso.feature:85`) — registration needs an allow-list entry and
  the flow gains an approval step; the token outcome is preserved.
- **CHANGE** `@AC-42 @feature-345` "Local-mode MCP keeps the built-in OAuth server" (`…/authelia-sso.feature:92`)
  — same two changes.
- **EXTEND** `@AC-43 @feature-345` "Oidc mode rejects legacy tokens and routes" (`…/authelia-sso.feature:99`) —
  any new route answers 404 in `oidc`.
- **EXTEND** `@AC-9 @feature-147` "The agent OAuth txn round-trips signed with JWT_SECRET"
  (`…/config-secrets-and-scoping.feature:14`) — adds lifetime and browser binding.
- **EXTEND** `@AC-47 @feature-294` "OAuth transaction rejects … are recorded"
  (`…/signal-map-instrumentation.feature:28`) — new reasons; a bad HMAC still counts as `bad_sig`.
- **EXTEND** `@AC-20 @feature-345` "MCP connector setup is documented"
  (`docs/sdd/business-rules/platform.feature:2911`).
- **PRESERVE** agent: `@AC-3 @feature-319` (`…/fix-auth-trust-hardening.feature:11`, register 503 before any other
  refusal), `@AC-4 @feature-247` (`…/fix-agent-getconfig-deadline.feature:38`), `@AC-5`/`@AC-10 @feature-273`
  (`…/fix-agent-client-deadlines.feature:37,81`, every stub call has a deadline).
- **PRESERVE** platform: `@AC-44 @feature-345` (`platform.feature:2925`), `@AC-8 @feature-147` (`:11`, no
  `MCP_AGENT_SECRET`), `@AC-41 @feature-294` (`:1386`, no identifier labels), `@AC-20 @feature-295` (`:1474`),
  `@AC-2 @feature-318` (`:2813`, migration numbering).
- **PRESERVE** config: `@AC-14 @feature-295` (`services/xstockstrat-config/acceptance/fix-config-keys-drift.feature:60`).
- **PRESERVE** ui: `@AC-57`/`@AC-58`/`@AC-59`/`@AC-41 @feature-345`
  (`services/xstockstrat-ui/acceptance/authelia-sso.feature:173,186,194,92`), `@AC-1`/`@AC-2`/`@AC-3 @feature-370`
  (`…/fix-sso-review-hardening.feature:6,13,19`), `@AC-4 @feature-128`
  (`…/ui-middleware-nodejs-runtime.feature:34`), `@AC-2`/`@AC-3 @feature-153` (`…/ui-auth-improvements.feature:17,24`),
  `@AC-33 @feature-294` (`…/signal-map-instrumentation.feature:4`).
- **PRESERVE** identity: `@AC-9 @feature-394` (`services/xstockstrat-identity/acceptance/identity-go-port.feature:66`),
  `@AC-4`/`@AC-5 @feature-265` (`…/fix-identity-auth-code-race.feature:31,40`).

## Dependencies

- Proto/RPC: none changed. Read: `GetOAuthClient` → `OAuthClient.client_name` (field 3).
- Migration: next number `068` for `services/xstockstrat-config/migrations/`; forces
  `scripts/config-wiring-stored.json` regeneration (scratch PostgreSQL + `psql` + `migrate`; `psql` 16 and `docker`
  are on this host).
- Config keys: `agent` / `oauth.allowed_redirect_uris` (existing; meaning when empty changes),
  `agent` / `oauth.registration_enabled` (existing, unchanged).
- Inter-service edges: none new (agent → identity `GetOAuthClient`, `IssueAuthCode`, `ValidateToken` exist).
- New env vars / ports: none required — the agent can derive the UI origin from `UI_BASE_URL`.

## Risks / Not-found

- Not found: any cookie-setting code, Origin check, HTML response or templating in the agent.
- Not found: any approval page, `getOAuthClient` call or agent-callback mock in the UI; no `getOAuthClient`
  handler in `e2e/mock-backend.ts`.
- Not found: a test that a callback `GET` issues a code; a test of a successful `authorize`.
- Not found: validation or a length limit on `client_name` (identity handler and schema) — the screen must clamp
  and escape it.
- Topology: the agent shares the UI's origin only behind the ingress (`.do/app.yaml:13-23`, homelab). In local
  compose (`:3000` / `:9000`) and e2e (`localhost:3000` / `127.0.0.1:9099`) the origins differ. A cookie set by the
  agent must use the public path (`/agent/…`), not the in-app path.
- Local compose: the UI block has `AGENT_PUBLIC_URL=http://xstockstrat-agent:9000` (`docker-compose.yml:517`) and
  the agent `http://localhost:9000` (`:577`), so `resolveAgentCallback` looks likely to refuse the agent's
  `agent_cb` there (read, not run). Pre-existing; outside this fix.
- `/auth/oauth-login` is public: no `locals.session`, no token refresh on that path.
- Tests that change: `tests/test_oauth.py:141-153,156-159,325-331,392-401`, `tests/test_sso_routes.py:147-162`;
  UI `e2e/oauth-login.spec.ts:78-96,119-134`, `e2e/nojs.spec.ts:173-188`,
  `src/routes/auth/oauth-login/page.server.test.ts`.
- Docs that must stay true: `services/xstockstrat-agent/docs/oauth.md:8-11,17-26,33`,
  `services/xstockstrat-agent/CLAUDE.md:108-113,139-140`, `docs/runbooks/mcp-tools.md:43-47,79-86,94,2073`,
  `docs/patterns/config-governance.md:1276-1281`, `docs/patterns/frontend-auth.md:28`,
  `services/xstockstrat-agent/docs/context-constitution.md:21,24,39`; description text also in
  `scripts/config-heal/catalog.tsv:6`.
- Rollout: existing deployments have the allow-list empty, so new registrations are refused after deploy until an
  operator sets it. Registered applications keep working. The connector redirect URIs in
  `docs/runbooks/mcp-tools.md:105` are listed for `oidc` clients; that dynamic registration in `local`/`both`
  sends the same ones is not verified.
- Ledger traps: fails 2026-12-24 `ui-sveltekit-tenant-kit` (grep the kit before moving a path, header or cookie it
  reads); fails 2026-08-05 `agent-mcp-oauth` (record why the spec departs from a review). Insight 2026-08-06
  `unify-admin-auth-gates` (verify the real ingress before designing a cross-service handoff).
- Open PR #1726 (config service rewrite) may take migration number `068` first.

## Recommended Scope

1. Agent: `txn` gains an expiry, a browser-binding hash and the application name; `/oauth/authorize` sets the
   binding cookie; `GET /oauth/callback` issues nothing; a same-origin `POST` issues the code. Tests.
2. Agent: registration refused on an empty allow-list. Tests.
3. Config: migration `068` (description), stored-set regeneration.
4. UI: `/auth/oauth-login` shows the application and the allow / deny choice. Unit and e2e tests.
5. Docs and rollout note; C-16 sign-off for `@AC-32` / `@AC-42`.
