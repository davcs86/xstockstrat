# xstockstrat-ui — CLAUDE.md

<!-- context-forge:constitution-pointer:start -->
> **Constitution:** non-obvious local invariants (protobuf-es `{seconds: bigint}` Timestamp, per-(service×segment) browser clients, `forward`/`forwardAdmin`+userId-injection IDOR guard, `/accounts` REST divergence) live in [`docs/context-constitution.md`](docs/context-constitution.md); defects in [`docs/context-constitution-findings.md`](docs/context-constitution-findings.md). Inherits the root [`PLAT-*` constitution](../../docs/context-constitution.md).
<!-- context-forge:constitution-pointer:end -->

## Role

Consolidated SvelteKit frontend (feature 391; Next.js before it) on the tenant-kit design system
(`@hom3lab/tenant-kit-ui`). It serves `/trader` (orders, positions, accounts), `/insights` (strategies,
backtests, formulas, backfills), `/config-ui` (runtime config, signal sources, audit log) and `/accounts`
(profile, notifications, authorized apps, single sign-on, MCP tools).

It is the platform's **Backend-for-Frontend (BFF)**: backend services are gRPC-only, so the UI exposes
per-segment Connect-RPC routers that authenticate the request (JWT cookie), forward identity headers and
proxy to the backends. Browsers never talk to a backend or the agent directly.

## Design system

The kit's design docs are the rules for every page: `node_modules/@hom3lab/tenant-kit-ui` ships the
components; the rules are in the kit repository under `ui/design-system/` (`AGENTS.md`, `DESIGN.md`,
`COMPONENTS.md`, `PATTERNS.md`). The ones that bite:

- **Kit components only.** Import from `@hom3lab/tenant-kit-ui`; never copy or wrap one to restyle it. What
  the kit lacks and this app needs lives in `src/lib/components/` (`DataTable`, `Breadcrumb`, `Skeleton`, the
  status badges), drawn from tokens.
- **Tokens and sizes only.** No raw colour, no Tailwind palette utility (`text-red-500`), no `dark:`. The
  app's own hues are `--buy`, `--sell`, `--paper`, `--warning`, `--info` and `--series-1..12`
  (`text-buy`, `border-sell`); a `Badge` takes one through a tone class of `src/routes/layout.css`
  (`tone-buy`, `tone-sell`, `tone-paper`, `tone-warning`, `tone-info`, `tone-destructive`), and its word
  always says the state. `pnpm build` fails on a colour that belongs to the other build theme.
- **Targets are 44 px or more**; an icon button has `aria-label` and `title`.
- **Forms live in sheets.** An Add or an Edit of a record is a page of its own (`…/new/+page.svelte`),
  opened over its list by a link with `data-drawer="Title"`, or from a `Menu` item by `openDrawer`.
- **Fixed wording** for saves and failures comes from the kit (`SENTENCES`, `failedSave`, `toast.failure`).
- **A deviation is the owner's decision**, never a silent one.

## Layout of `src/`

| Path | What |
|---|---|
| `routes/(app)/+layout.svelte` | The signed-in shell: `AppShell`, the query client, account state, alert bell, copilot rail |
| `routes/(app)/(workspace)/{trader,insights,config-ui}/**` | Workspace pages: drawn in the browser over the Connect clients; with JavaScript off they show "This screen needs JavaScript" |
| `routes/(app)/accounts/**` | Account pages: loaded on the server, saved by form actions, usable without JavaScript. Three are driven in the browser and say so with it off: notifications and an alert's page (the notify client has no REST route) and Link single sign-on (its pending-link cookie is scoped to `/accounts/api/sso`) |
| `routes/auth/**`, `routes/+error.svelte`, `error.html` | Outside the shell: sign-in, the OAuth authorization step, errors |
| `routes/**/+server.ts` | The BFF and REST endpoints (unchanged URLs) |
| `lib/nav.ts` | The one navigation model (`NAV`, `navFor`) |
| `lib/server/**` | Server-only: auth, session handle, BFF routers, typed gRPC clients, OIDC, telemetry |
| `lib/browserClients/**` | connect-web clients, one per (service × segment), on `makeBrowserTransport` |
| `lib/client/**` | Browser state: `use*.ts` queries and mutations, `recordForm`, `reconnectingStream`, `accountState` |
| `lib/components/**` | This app's own components |
| `lib/*.ts` | Pure logic with its unit test beside it |
| `styles/themes/**` | The two build themes and their checks |

## Writing a page

- **Width.** `Page.Root width="fluid"` + `Page.Grid` of `Card.Root`s for a workspace page (a table or a chart
  takes the row with `col-span-full`); plain `Page.Root` for a list; `FormFrame` for a form page. A page
  starts with `PageHeader` (the `h1`) and sets `<svelte:head><title>`.
- **Data.** A query is a `use*` function in `lib/client/` built on `createQuery`; an argument that changes is
  passed as a function (`useOpportunities(() => ({ symbol }))`). Nothing is fetched on the server for a
  workspace page. Keep a query's key as it was: other pages invalidate it.
- **Proto messages go in `$state.raw`,** never `$state`: a deep proxy breaks `bigint` timestamps and
  `instanceof`.
- **States.** Loading is a `Skeleton` or one muted line; an error is `Alert.Root variant="destructive"`; an
  empty list is the kit's `EmptyState` with its add action.
- **A table** is `DataTable`: a row that leads somewhere has a link in its first cell, one that acts in
  place a button. A row's actions that do not fit are a kit `Menu`.
- **A record form** is its own page under its list. `recordForm(() => ({…}))` (`lib/client/recordForm.svelte.ts`) carries
  the contract: one submit at a time, the list read again, the sheet closed or the page left, the toast, and
  the failure in the form by the kit's words. The form is `method="POST"` with `onsubmit={form.submit}` and
  its button `disabled={!form.ready}`, so a secret can never leave in a query string. Parameters come from a
  `+page.ts` `load` (in a sheet `page.params` is the list's).
- **A write that tells its own failure** sets `meta: { errorHandled: true }`; any other failure is toasted by
  the shell, so none is silent (constitution UI-9).
- **Paper or live** comes from `useAccountState()` (`lib/client/accountState.svelte.ts`), never from the
  deployment: `selectedMode` is the selected account's, `null` while it is not known, and no order or
  position read is sent then (`AccountNotice` stands in its place). `resultsMode` is the insights pages'
  one Paper/Live choice. Figures of two modes are never summed (`groupByMode`).
- **A control that touches live money** is off while `switchBlockedReason` (the deployment's
  `LIVE_TRADING_ENABLED`) or `liveBlockedReason` (that, then the role; `/api/auth/me` reports `canTrade`)
  gives a sentence, and shows that sentence. A cue only: the trading service checks both itself. A live order
  or edit asks first, through `recordForm`'s `confirm` and `LiveConfirm`.
- **Streams** use `reconnectingStream` (backoff, terminal error).
- **Account pages** call the REST handler from `load` and from the action with `restCall`
  (`lib/server/restCall.ts`); the form uses `use:enhance={savedAs('…')}` inside a `FormFrame`, and the
  action redirects on success.

## Theme bundles (features 307 and 391)

`src/styles/themes/{staging,production}.css` hold each build theme's palette, light and dark, generated from
`palette.cjs` by `pnpm themes` (never edited by hand). `UI_THEME` (build time only; unset means `staging`,
anything else fails the build) picks one through the `@theme-tokens` alias in `vite.config.ts`.
`pnpm build` chains `checkThemeBundle.cjs`: every token of the selected theme wins in each of the four
selectors, and no value of the other theme appears in the emitted CSS. `--series-1..12` stay equal across the
two build themes per mode; changing one means rerunning feature 342's gate and the series tests in
`themes.test.ts`. Never put a colour literal in a `.ts`, `.svelte` or `.css` file outside `styles/themes`.

## Docker Build Pattern

SvelteKit on `@sveltejs/adapter-node`: multi-stage `node:24-alpine`; `pnpm deploy --prod` gives the runner
its production `node_modules`; the runner starts `node build` as `node` on port 3000 (`HOST`, `PORT`,
`BODY_SIZE_LIMIT`, `SHUTDOWN_TIMEOUT`; no `ORIGIN`: nothing reads the adapter's origin, the origin checks use
`APP_URL`). `ARG UI_THEME=staging` selects the theme and is recorded as
`LABEL io.xstockstrat.ui-theme`, which every deploy path checks (`scripts/ui-theme-label.sh`).
`Dockerfile.e2e` (repo root) is the hermetic Playwright image; see `docs/patterns/docker-build.md`.

## Dependencies

The UI consumes these backend services over gRPC via its segment BFFs (endpoints from `*_ENDPOINT` env vars):

| Dependency | gRPC | Used by |
|---|---|---|
| xstockstrat-identity | 50058 | Auth — login / refresh / logout (`src/lib/server/identity.ts`) |
| xstockstrat-trading | 50051 | Trader — orders, accounts |
| xstockstrat-portfolio | 50052 | Trader — positions, P&L |
| xstockstrat-marketdata | 50053 | Trader chart + Insights — OHLCV |
| xstockstrat-analysis | 50056 | Insights — strategies, backtests |
| xstockstrat-indicators | 50054 | Insights — formulas |
| xstockstrat-ingest | 50055 | Insights/Config-UI — signal sources, backfills |
| xstockstrat-notify | 50059 | Trader — alert stream; `/accounts/notifications` inbox read state (`AlertInbox`, feature 203) |
| xstockstrat-ledger | 50057 | Insights — ledger reads |
| xstockstrat-config | 50060 | Config-UI — config read/write |
| xstockstrat-agent | 50061 | Accounts — MCP tool catalog for `/accounts/mcp-tools` (`AgentService.ListTools`, internal only) |
| TimescaleDB | — | Config-UI audit route only (see Database) |

## Auth + BFF

The frontend-auth pattern is in `docs/patterns/frontend-auth.md`; header propagation in
`docs/patterns/header-propagation.md`.

| File | Purpose |
|---|---|
| `src/hooks.server.ts` | `init` starts telemetry; `handle` = form-origin check → session handle → theme and `no-store` on every page, and `Content-Security-Policy: frame-ancestors 'none'` on HTML under `/auth/` |
| `src/lib/server/sessionHandle.ts` | Route protection, token refresh in-process (it runs in the Node.js runtime and calls `refreshSession()` of `identity.ts` directly), trace id; strips inbound identity headers. A page request without a session goes to `/auth/login?redirect=`; a data or action request to `/login?redirect=`, which the kit reads as "signed out" |
| `src/lib/server/auth.ts` | JWT verify (`jose`, `JWT_SECRET`), cookie helpers, scope bitmap |
| `src/lib/server/http.ts` | `Reply` (a `Response` with cookies), `passCookies`, cookie parsing |
| `src/lib/server/bffShared.ts` | **Canonical** BFF plumbing: `requireSession`, `backendHeaders`, `requireAdminScope`, `createBffRouter`, `createDispatch` |
| `src/lib/server/{traderBff,insightsBff,configUiBff}.ts` | Per-segment routers; the route `routes/<segment>/api/[...connect]/+server.ts` re-exports `dispatchConnect` |
| `src/lib/server/connectClients.ts` | Typed gRPC clients from `*_ENDPOINT` |
| `src/lib/headers.ts`, `src/lib/basepath.ts` | **Canonical** header names and segment base paths |
| `src/routes/auth/login/**` | The kit's `LoginScreen`; its action calls the same sign-in as `POST /api/auth/login` |
| `src/routes/auth/oauth-approve/**` | The OAuth approval step (feature 407). Session-gated; shows the redirect host and the application's name from a `txn` it verifies with `JWT_SECRET`; two plain forms (Allow, Deny) post to the agent's `/oauth/approve`; `404` in `auth.mode` `oidc` |
| `src/lib/server/oauthApproval.ts` | `readOauthTxn` (HMAC, expiry, name and host of the agent's signed request) and `agentApproveUrl` (the form target, `null` when `AGENT_PUBLIC_URL` is unset or invalid) |
| `src/routes/api/auth/**`, `src/routes/accounts/api/**` | Auth and account REST endpoints; SSO start, callback, link and confirm (features 345, 370) |
| `src/lib/server/{oidcConfig,oidcClient,ssoTxn,sameOrigin,ssoErrors}.ts` | OIDC wiring, the `sso_txn_*`/`sso_link` cookies, the `Origin` checks |

A route handler exports its logic as `_GET`/`_POST` (taking a `Request`) and the SvelteKit verb beside it,
so a page's `load` or action can call the same function.

## Browser typed clients

`src/lib/browserClients/*.ts`: one connect-web client per service, bound to its segment's `baseUrl`. Build
every client on `makeBrowserTransport(baseUrl)`, never bare `createConnectTransport`: it carries the
refresh-then-redirect guard of `src/lib/authRedirect.ts` (browser-only).

## Database

Only the **config-ui audit route** touches the DB: `src/routes/config-ui/api/audit/+server.ts` reads
`config.config_audit` via a `pg.Pool` whose `max` defaults to **1** (`DB_POOL_MAX`). This 1 connection is
part of the platform's ~22-connection budget (root CLAUDE.md § Connection Pool Budget) — do not raise it
without re-checking that table. All other segments are stateless.

## Config Keys Consumed

Namespace: `ui` (plus `platform` for the positions banner, and `identity` / `agent` for SSO, feature 345). Read **one-shot** via `GetConfig(namespace: 'ui')` in `insightsBff.ts`; `/trader` also reads namespace `ui` one-shot, through `traderConfigClient` (`traderBff.ts`) — the UI is a
stateless BFF with **no `WatchConfig` subscription** (it cannot hold a server stream). Values are read
with an oneof-presence check (never `value || default`), so a stored `0` / empty string survives.

| Key | Type | Default | Description |
|---|---|---|---|
| `performance.risk_free_rate_annual` | float | `0.045` | Annualized risk-free rate for the `/insights/performance` dashboard rolling-30d Sharpe (feature 031, FR-3). A stored `0` is legitimate. Seed migration `023_ui_performance_keys`. |
| `performance.equity_curve_start_date` | string | `""` (auto = earliest closed-position date) | ISO date the cumulative-P&L equity curve starts from (feature 031, FR-1). Empty ⇒ the UI defaults to the earliest closed-position date. Seed migration `023_ui_performance_keys`. |
| `chart.indicator_history_bars` | int | `200` | Bars of history the `/trader` symbol page fetches for its indicator panes (feature 341); the chart still draws the latest 200. Read by `readHistoryBars` (`src/lib/indicatorChart.ts`), clamped to [200, 1000]; absent, wrong type, error or timeout ⇒ 200. DigitalOcean stays at 200; a raise needs the gate in `docs/runbooks/ohlcv-lock-budget-tuning.md` § Homelab deep indicator history. Seed migration `050_ui_chart_history_bars`. |
| `auth.mode` (namespace `identity`) | string | `local` | Login surfaces per mode (feature 345): `local` password, `both` SSO + password + Link SSO, `oidc` SSO only. Read per request by `loadAuthMode`; unreadable → the `local` login. |
| `oidc.issuer`, `oidc.client_id` | string | `""` | The web OIDC client (feature 345), `ui/oidc.*`; invalid or empty in `both`/`oidc` → `?error=not_configured`. |
| `oidc.client_secret` | secret | unset | Read only via `GetSecret` with `x-internal-caller: ui` (`loadOidcClientSecret`). |
| `oidc.mcp_client_id`, `oidc.mcp_client_id_readonly`, `oidc.mcp_client_id_claude_code`, `oidc.mcp_client_id_claude_code_readonly` | string | `""` | Client IDs shown on `/accounts/authorized-apps` in `oidc`; empty hides the line. |
| `oidc.issuer` (namespace `agent`) | string | `""` | `agent/oidc.issuer`, read by `loadAgentIssuer` for the UI's protected-resource document in `oidc`. |
| `trading_state` (namespace `platform`) | string | *(none; owned by trading)* | Read one-shot by `/trader/positions` via `GetConfig(namespace: 'platform')` (`traderConfigClient`, polled every 30 s) to show the REDUCE_ONLY/HALTED banner; the UI never writes it. |

## Environment Variables

> mTLS (feature 210): `MTLS_CERT`/`MTLS_KEY`/`MTLS_CA_CERT` per root. The UI fails closed **lazily** — the first RPC throws if any is absent (`connectClients.ts`), so `pnpm build` works without them.

```text
JWT_SECRET                  # required — src/lib/server/auth.ts jose verification
*_ENDPOINT                  # the 10 backends — see docker-compose.yml
AGENT_ENDPOINT              # agent tool catalog (internal gRPC): host:port, no scheme; unset ⇒ the MCP Tools page reports the agent unreachable; never falls back to AGENT_PUBLIC_URL
APP_URL                     # feature 345 — the exact browser origin (scheme://host[:port], no path, no trailing slash): SSO redirect_uri, Origin checks, logout redirects; invalid ⇒ ERROR app_url_invalid and SSO answers not_configured
AGENT_PUBLIC_URL            # runtime, read on the server only: /accounts connector URL + the approval page's form target; unset ⇒ the approval page shows an alert and no form
VAPID_PUBLIC_KEY            # feature 165 — Web Push public key, given to the account pages by their layout's server load (the public key only); empty ⇒ push enable control reports "not configured"
DATABASE_URL                # config-ui audit route only
DATABASE_CA_CERT            # feature 266 — config-ui audit route only; DB CA PEM, required unless DATABASE_URL has exactly sslmode=disable. Missing on a TLS URL (or any ssl*/uselibpqcompat URL param) ⇒ the route logs the error and returns a generic 500
DB_POOL_MAX=1               # config-ui audit pool cap
HOST_PROVIDER               # resource attribute host.provider (digitalocean|homelab; else unknown)
OTEL_EXPORTER_OTLP_ENDPOINT  # required when OTEL_ENABLED=true; unset ⇒ SDK default. Base var only (per-signal *_ENDPOINT not reflected in the startup log). Credentials go in OTEL_EXPORTER_OTLP_HEADERS, never the URL.
```

## PWA & Push Notifications (feature 165)

See this service's `docs/` folder (**`pwa-push.md`**).

## Observability

OTel via `src/lib/server/telemetry.ts`, started by `hooks.server.ts`'s `init`; gated by `OTEL_ENABLED`, and an
init failure only warns. `bffMetrics.ts` records `http.server.duration` for unary Connect calls and the
wrapped REST routes; `serverLog.ts` writes the console line and an OTel log record. `createDispatch` opens
one SERVER span per Connect call and `backendHeaders` injects its `traceparent`; a dispatch ending ≥ 500
writes one WARN `bff upstream error`. UI metrics `ui.auth.events` and `ui.bff.requests`; label sets pinned in
`src/lib/server/__tests__/bffAllowlist.test.ts`. See `docs/patterns/observability.md`.

## Testing

**Unit (vitest).** `src/**/*.test.ts`, node environment; `pnpm test:unit`, `pnpm test:coverage` (40 % over
`src/lib/**` files a test exercises).

**E2E (Playwright).** `e2e/`, by segment, against the mock gRPC backend (`e2e/mock-backend.ts`) and the built
server (`node build`). `pnpm test:e2e`, or `python3 ../../scripts/run-e2e.py` for the Docker run. Projects:
`chromium`; `no-js` (`e2e/nojs.spec.ts`, JavaScript off); `chromium-sso` (serial, `e2e/sso/`, the only place
that changes the stub IdP's state). A page loaded on the server reads the mock backend, not a
`page.route` stub, so a spec that writes signs in as its own user (`addCookieWithRoles(page, roles, user)`).

## Key File Paths Reference

| Area | Path |
|---|---|
| Config-UI audit (DB) | `src/routes/config-ui/api/audit/+server.ts` |
| OTel | `src/lib/server/telemetry.ts`, `src/lib/server/bffMetrics.ts`, `src/lib/server/serverLog.ts` |
| Shell | `src/routes/(app)/+layout.svelte`, `src/lib/nav.ts` |
