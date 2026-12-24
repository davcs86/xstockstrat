# SvelteKit Frontend Patterns

General-purpose SvelteKit conventions for the `xstockstrat-ui` consolidated frontend (segments: `trader`, `insights`, `config-ui`, `accounts`). The file keeps its name because other documents link to it; the Next.js patterns it used to hold are superseded by feature 391. For auth specifically (session handle, route handlers, Connect-RPC client), read `docs/patterns/frontend-auth.md`. For how a page is laid out and written, read `services/xstockstrat-ui/CLAUDE.md`. This file covers everything else.

Each section pairs a rule with the bug that motivated it (PR link where one exists), so future sessions can verify the rule still holds.

---

## 1. Segment paths: there is no base path

`xstockstrat-ui` is one SvelteKit app with **no** base path. A segment (`/trader`, `/insights`, `/config-ui`, `/accounts`) is just a directory of routes, so every link is a plain root-relative `href` and nothing is prefixed for you.

| Use case | Example |
|---|---|
| A page in the same segment | `<a href="/insights/strategies">` |
| A page in another segment | `<a href="/trader">` |
| A form page opened in a sheet over its list | `<Button href="/trader/orders/new" data-drawer="Place order">` |

The segment prefixes have one home, `src/lib/basepath.ts` (`BASE_PATH_*`); import them where code builds a path (DRY guard rail).

### Client-side `fetch()` uses the full path

A browser `fetch` to one of the UI's own REST routes names the whole path (`/accounts/api/sso`), and a call that needs the session goes through `apiFetch` (`src/lib/authRedirect.ts`) rather than bare `fetch`, so an expired session is refreshed before the call is given up.

**Bug fixed** ([PR #417](https://github.com/davcs86/xstockstrat-orchestration/pull/417)): a login page called a path its server had no route for; the 404 HTML failed JSON parsing and the catch block showed "Login failed. Please check your credentials." regardless of the credentials.

Server-side code (the session handle, route handlers, `load` functions, form actions) must **not** `fetch` its own public origin at all — a URL built from the request can be routed over DO's internal plain HTTP and fail TLS. Call the logic in-process instead: a route handler exports `_GET`/`_POST`, and a page's `load` or action calls it through `restCall` (`src/lib/server/restCall.ts`), which carries the page request's session cookie and trace id.

---

### Never hardcode `http://localhost:300X`

The first version of the shell shipped with `href="http://localhost:3000"` etc. ([PR #398](https://github.com/davcs86/xstockstrat/pull/398)). These 404 on every deployed environment. Always use root-relative paths (`/trader`, `/insights`, `/config-ui`).

---

## 2. The session handle's public-path list

There is no route matcher: `src/lib/server/sessionHandle.ts` sees **every** request, the bare `/` included, and lets through only what its lists name.

- `PUBLIC_PREFIXES` — matched by prefix against the path without its leading `/`: built assets (`_app/`), the icons, `sw.js`, `manifest.webmanifest`, the sign-in pages (`auth/login`, `auth/oauth-login`, `login`) and what they call (`api/auth/login`, `api/auth/refresh`), `.well-known`, `api/oauth`.
- `PUBLIC_HEALTH_PATHS` — **exact** paths only (feature 271): a prefix match would exempt lookalikes.
- `SSO_PUBLIC_PATHS`, `COOKIE_GATED_PATHS` — the SSO start/callback and the two sign-out paths (see `frontend-auth.md`).

Rules:

- **`/` is gated.** `isPublicPath` refuses the empty path, so an unauthenticated visitor to the root is sent to sign-in rather than shown a shell stuck on its loading state ([PR #401](https://github.com/davcs86/xstockstrat/pull/401)).
- **`api/auth/refresh` must stay public.** `src/lib/authRedirect.ts` POSTs an expired token to it and must not be redirected.
- **Every file a signed-out browser requests needs an entry.** Add a new icon, PWA file or public endpoint to `PUBLIC_PREFIXES`, or the browser receives a 303 to sign-in in its place ([PR #402](https://github.com/davcs86/xstockstrat/pull/402)).
- **A prefix exempts everything under it.** Prefer an exact set for anything that is not a directory of public files.

---

## 3. App icons and the manifest

- The icons are static files: `static/icon.svg`, `static/icon-192.png`, `static/icon-512.png`, `static/icon-512-maskable.png`. `src/app.html` links them (`rel="icon"`, `rel="apple-touch-icon"`) together with the manifest.
- The manifest is a **route**, `src/routes/manifest.webmanifest/+server.ts`, not a static file: each image serves its own build theme's background as `theme_color`/`background_color`, with `Cache-Control: no-cache`. `<meta name="theme-color">` is filled from the same value in `src/hooks.server.ts`.
- Each of these names is on the session handle's public list (§2).

---

## 4. Loading states — never empty

A workspace page (`/trader`, `/insights`, `/config-ui`) is rendered on the server as the shell plus the page's **own loading state**, then driven in the browser over the Connect clients; nothing is fetched on the server for it. The server HTML must therefore never be an empty body.

**Bug avoided** ([PR #400](https://github.com/davcs86/xstockstrat/pull/400)): a page whose server render was an empty placeholder shipped an 84-byte body until JavaScript ran.

### Rule

- A page starts with `PageHeader` (the `h1`) and its cards, so the structure is in the server HTML.
- Loading is a `Skeleton` (`src/lib/components/Skeleton.svelte`, a still block — the kit allows no new motion) or one muted line, in the place the content will take.
- With JavaScript off, a workspace page shows the one notice "This screen needs JavaScript" (`src/routes/(app)/(workspace)/+layout.svelte`). Account pages (`/accounts/**`) and sign-in are loaded on the server and saved by form actions, so they work without JavaScript; the `no-js` Playwright project (`e2e/nojs.spec.ts`) holds them to it.

---

## 5. Select values before hydration (superseded by feature 391)

A choice is the kit's `NativeSelect`, a native `<select>`, so its value is in the server HTML.

---

## 6. Cross-page navigation

| What | Where | Pattern |
|---|---|---|
| Brand → home | the shell (`AppShell` `homeHref`) | `HOME_HREF` from `src/lib/nav.ts` |
| Side nav, phone tabs, More | the shell | the one `NAV` list in `src/lib/nav.ts` (`navFor(isAdmin)`) |
| A row that leads somewhere | `DataTable` | a link in the row's first cell; the row itself is never the control |
| Empty-state action ("Run a backtest") | the kit's `EmptyState` | a link to the page |
| Add or Edit a record | its list | a link with `data-drawer="Title"` to the form's own page (`…/new/+page.svelte`), or `openDrawer` from a `Menu` item |

The bare domain redirects to the primary app: `src/routes/+server.ts` answers `/` with a 307 to `/trader`.

See [PR #403](https://github.com/davcs86/xstockstrat/pull/403).

---

## 7. Pre-PR verification — build and type-check

Two failures are invisible in source review and only these commands catch them:

```bash
pnpm --filter xstockstrat-ui run typecheck   # svelte-kit sync && svelte-check, warnings fail
pnpm --filter xstockstrat-ui build           # vite build, then the theme-bundle check
```

Run both before pushing when you have modified any of:
- a module under `src/lib/server/` or an import of one — SvelteKit fails the build when browser code (a `+page.svelte`, a `+page.ts`, anything they import) reaches a server-only module; pass the data through a server `load` instead, or use `import type`
- `src/hooks.server.ts`, `src/lib/server/sessionHandle.ts`, `src/lib/server/connectClients.ts`
- anything under `src/styles/themes/` or `src/routes/layout.css` — `pnpm build` chains `checkThemeBundle.cjs`, which fails on a colour that belongs to the other build theme

PRs #409 and #410 both shipped code that passed local type checks and failed CI's build step. Catch this at the keyboard, not in CI. A green build still does not prove a BFF route resolves — see §10.

---

## 8. Stacking PRs

When PR B depends on PR A (e.g. B imports a helper A introduces), open B with **base = A's branch** rather than `main-dev`. GitHub will:
- show only B's incremental diff,
- auto-retarget B to `main-dev` once A merges.

This was the pattern used for #406 (depends on #409) and #411 (depends on #409). Always note the dependency in the PR body.

---

## 9. Route parameters

- A `+server.ts` handler gets `params` on its event, synchronously: `export const GET: RequestHandler = ({ params, request }) => …`. The catch-all BFF routes take only `request`.
- A page reads its parameters in a `load` (`+page.ts` for a workspace page, `+page.server.ts` for an account page) and receives them as `data`. Do **not** read `page.params` in a form page: opened in a sheet, `page.params` is the **list's**, not the form's (`src/routes/(app)/(workspace)/trader/orders/[id]/edit/+page.ts`).

---

## 10. Transport protocol — hard architecture requirement

> **`xstockstrat-ui` is a BFF (Backend-for-Frontend). This section is non-negotiable.**

### The required call chain

```
Browser (Svelte components, src/lib/client/ queries)
  └── Connect-RPC (HTTP/1.1, /<segment>/api)
        └── SvelteKit BFF catch-all  src/routes/<segment>/api/[...connect]/+server.ts
              via src/lib/server/<segment>Bff.ts (createBffRouter + createDispatch)
                └── gRPC over mutual TLS (HTTP/2, port 50xxx)
                      └── Backend services
```

### Rules

| Rule | Rationale |
|---|---|
| **Server-side code uses `createGrpcTransport` (port 50xxx) only** | gRPC is the authoritative — and only — backend protocol. Backend services no longer run HTTP/Connect-RPC (80xx) servers; the MCP agent also calls them over gRPC. |
| **Never import `createConnectTransport` in `connectClients.ts`** | That function is for browser code only (`src/lib/browserClients/transport.ts`). Using it server-side routes calls to the wrong port and protocol. |
| **`*_ENDPOINT` env vars are `host:port` (no protocol)** | The scheme is added inside `makeTransport`. Using a full URL here would double-prefix it. |
| **`*_HTTP_ENDPOINT` env vars are obsolete** | The backend HTTP (80xx) servers were removed. No runtime code reads `*_HTTP_ENDPOINT`. Use `*_ENDPOINT` (gRPC). |
| **No `UntypedClient` cast** | connect v2 + protobuf-es v2 `GenService` descriptors give a properly typed `Client<T>` where methods accept `MessageInitShape<I>` (plain objects). No cast needed. Using one silently hides proto field name bugs. |
| **DO app specs need `http2_ports: [50xxx]`** | Without it, DO's internal load balancer negotiates HTTP/1.1 to gRPC ports and all calls fail. Add it to both `app.yaml` and `app.dev.yaml` for every service with a gRPC port. |

### BFF catch-all: one file per segment

Since feature 045 (`ui-consolidation-nextjs`) there is **one consolidated `xstockstrat-ui` app with one BFF file per segment**:

```
src/lib/server/{traderBff,insightsBff,configUiBff}.ts     ← per-segment router + dispatchConnect()
src/lib/server/bffShared.ts                               ← shared plumbing (createBffRouter, createDispatch, requireSession, backendHeaders, forward)
src/routes/<segment>/api/[...connect]/+server.ts          ← GET and POST call its segment's dispatchConnect(request)
```

Each segment router registers services and then `export const dispatchConnect = createDispatch(router, '<prefix>')`; all session/header/dispatch logic is shared via `bffShared.ts` (do not re-implement per segment — DRY guard rail). `/accounts` has no Connect router: it uses plain REST handlers (UI constitution UI-5).

> ⚠️ **The #1 BFF footgun — the handler-map key must include the full segment prefix.**
> The app has **no** base path, so nothing strips the segment prefix from the request — `new URL(req.url).pathname` inside dispatch is the **full** public path (e.g. `/trader/api/xstockstrat.portfolio.v1.PortfolioService/ListPortfolios`). `bffShared.ts`'s `createDispatch(router, prefix)` therefore builds its handler map as **`prefix + h.requestPath`** where `prefix` is the full segment path (e.g. `createDispatch(router, '/trader/api')` in `traderBff.ts`). Keying the map on `'/api'` only makes **every lookup miss and every RPC 404**.
>
> **Exception**: `/trader/positions/[symbol]` and the shell's alert bell call another segment's browser clients directly rather than adding a registration for every RPC they need — see the UI constitution's UI-2 exception for the verified conditions and rationale (features 125, 344).

A more specific route (`/trader/api/health`, `/trader/api/ledger/export`, `/config-ui/api/audit`) takes precedence over its segment's `[...connect]` catch-all by SvelteKit's route ordering (a static segment sorts before a rest parameter).

### Browser-side: `makeBrowserTransport`

Browser code calls the BFF through one typed client per (service × segment):

```ts
// src/lib/browserClients/tradingClient.ts — browser only
import { createClient } from '@connectrpc/connect';
import { makeBrowserTransport } from '@/lib/browserClients/transport';
import { TradingService } from '@xstockstrat/proto/trading/v1/trading_pb';

const transport = makeBrowserTransport('/trader/api');
export const tradingClient = createClient(TradingService, transport);
```

`baseUrl` is `/<segment>/api`. Build every client on `makeBrowserTransport`, never bare `createConnectTransport`: it carries the refresh-then-redirect guard for an `Unauthenticated` answer. The browser sends Connect-RPC (HTTP/1.1) to the catch-all; the BFF proxies it as gRPC to the backend.

### What breaks if you violate this

- Using `createConnectTransport` server-side → routes calls to the wrong protocol → gRPC calls fail.
- Using `UntypedClient` → proto field name bugs compile and run silently (e.g. `{startTime: x}` instead of `{start: x}` reaches the backend as `undefined`).
- Missing `http2_ports` in DO → all gRPC calls fail in production with connection errors even though local docker-compose works fine.
- Keying the BFF handler map without the segment prefix → every RPC 404s (see the footgun callout above).
- Importing a client bound to another segment's `baseUrl` → the handler map of that BFF has no such method → 404 (UI constitution UI-2).

### Browser code consumes the typed message — do NOT hand-map JSON

Browser code MUST call backend RPCs through `src/lib/browserClients/`
(`@connectrpc/connect-web` typed clients) and consume the
returned **protobuf-es message directly**: **camelCase fields and numeric enums**
(`order.orderId`, `account.id`, `order.side === OrderSide.BUY`,
`OrderStatus[order.status]` for a label). This is the single canonical contract
end-to-end — there is no per-route JSON adapter to map snake_case ⇄ camelCase or
string-enum ⇄ numeric-enum.

| Do | Don't |
|---|---|
| a `use*` query in `src/lib/client/` whose `queryFn` calls `tradingClient.listOrders({ tradingMode })` | a query that fetches `/trader/api/orders` from a bespoke JSON route |
| `account.id`, `account.displayName`, `account.brokerType === BrokerType.IBKR` | `account.account_id`, `account.display_name`, `account.broker_type === 2` |
| `order.side === OrderSide.BUY`, label via `OrderStatus[order.status]` | `order.side === 'ORDER_SIDE_BUY'`, `order.status.replace('ORDER_STATUS_','')` |
| import enums from `@xstockstrat/proto/<svc>/v1/<svc>_pb` / `common/v1/common_pb` | hardcode magic numbers (`2` for IBKR) |
| hold a proto message in `$state.raw` | hold it in `$state` — a deep proxy breaks `bigint` timestamps and `instanceof` |

**Bug fixed** ([PR #451](https://github.com/davcs86/xstockstrat/pull/451)): the trader frontend mixed bespoke JSON `/api/*` routes with components written for a snake_case + string-enum shape, while the gRPC-transport clients emit camelCase + numeric enums. Broker-account registration and the orders/portfolio/positions views silently broke (e.g. `data.account.account_id` was `undefined`, so a newly registered account was never selected). Fixed by routing every browser call through the connect-web BFF and reading the typed shape. **A raw `fetch('/api/...')` for backend data is a smell** — the non-BFF routes are listed in `frontend-auth.md`.

> **`Response.json(protobufEsMessage)` is not a safe contract.** It emits camelCase keys, a leaking `$typeName`, numeric enums, and **throws on any int64 field** (BigInt isn't JSON-serializable). If you must return JSON from a route (the `/accounts/api/**` handlers do), map the message to a plain object first, as `toProfileJson` does in `src/routes/accounts/api/profile/+server.ts`, or use `toJson(Schema, msg, { useProtoFieldName: true })` — never the raw object.

### Verifying a BFF route actually resolves — a green build is NOT enough

`svelte-check`, `eslint` and `vite build` all pass even when **every** BFF RPC 404s
(the handler-map key bug above, and any path/session-handle mismatch, are runtime-only).
Before declaring a BFF change done, smoke-test the actual request against the
**built** server:

```bash
# 1. build, then run the built server with a JWT secret (from services/xstockstrat-ui)
pnpm build
JWT_SECRET=<32+ char secret> NODE_ENV=production PORT=3100 HOST=127.0.0.1 node build &

# 2. forge a session cookie (jose, same secret) and POST a real method path
#    NOTE: the path includes the segment prefix — /<segment>/api/...
curl -i -X POST "http://127.0.0.1:3100/<segment>/api/xstockstrat.<pkg>.v1.<Service>/<Method>" \
  -H 'Content-Type: application/json' -H "Cookie: access_token=<jwt>" --data '{}'
```

Interpreting the status (no backend running locally is fine):

| Status | Meaning |
|---|---|
| **404** (empty body) | Route reached `dispatchConnect` but the handler map missed — **the bug**. Add a temporary `console.error('miss %j keys=%j', pathname, [...handlerMap.keys()])` before the 404 to see pathname-vs-keys. |
| **303** → `/auth/login?redirect=…` | Request had no valid `access_token` cookie (session-handle redirect) — forge the cookie. |
| **415** | Reached the Connect handler; rejected the body for lacking a Connect content-type — **routing is correct.** |
| **a Connect error body** (JSON with a `code`) | Passed `requireSession` and attempted the backend dial — **fully wired**. The dial fails closed without `MTLS_CERT`/`MTLS_KEY`/`MTLS_CA_CERT`, and answers `unavailable` when they are set but no backend is reachable. |

This is exactly the gap that let [PR #451](https://github.com/davcs86/xstockstrat/pull/451) ship a 404 on every RPC ([PR #453](https://github.com/davcs86/xstockstrat/pull/453)): it was build-/typecheck-verified only. The e2e suite covers this leg: it runs the built server against the mock gRPC backend (below).

---

## 11. Test infrastructure: real gRPC mock with `connectNodeAdapter`

Production `connectClients.ts` uses only `createGrpcTransport` — no test-specific logic. The e2e mock (`e2e/mock-backend.ts`) uses `connectNodeAdapter` + `http2.createSecureServer` to serve real gRPC over mutual TLS, the same wire protocol the production transport expects; its certificates come from `e2e/helpers/devCerts.ts`, which `playwright.config.ts` also hands to the built server as `MTLS_*`:

```ts
// e2e/mock-backend.ts (shape)
import * as http2 from 'node:http2';
import { connectNodeAdapter } from '@connectrpc/connect-node';
import { MyService } from '@xstockstrat/proto/myservice/v1/myservice_pb';

const handler = connectNodeAdapter({
  routes(router) {
    router.service(MyService, {
      async myMethod() { return { result: 'mock' }; },
    });
  },
});
const server = http2.createSecureServer(tlsOptions(), handler);
server.listen(9092, '127.0.0.1');
```

Point `playwright.config.ts` `webServer.env` at the mock using the standard `host:port` format (no scheme):

```ts
env: {
  ANALYSIS_ENDPOINT: '127.0.0.1:9092',
  IDENTITY_ENDPOINT: '127.0.0.1:9091',
  JWT_SECRET: 'test-jwt-secret-for-e2e-tests-min32c',
}
```

Router implementations return `Partial<ServiceImpl<T>>` — unimplemented methods return gRPC `UNIMPLEMENTED`. Return camelCase field names matching the protobuf-es TypeScript interface. Proto3 zero-value booleans (`false`) are transmitted in binary gRPC but omitted by the BFF's Connect JSON serializer — test assertions must handle `undefined` as semantically equivalent to the zero value.

A page loaded on the server (sign-in, `/accounts/**`) reads the mock backend, not a `page.route` stub, so a spec that writes signs in as its own user (`addCookieWithRoles(page, roles, user)` from `e2e/helpers/auth.ts`). Harness internals → `services/xstockstrat-ui/docs/e2e-testing.md`.

---

## File / route summary table

| File | Runs in | Purpose |
|---|---|---|
| `vite.config.ts` | build | SvelteKit options (`adapter-node`, runes, `csrf`), the `@` and `@theme-tokens` aliases, the build theme |
| `src/hooks.server.ts` | server | `init` (telemetry) and `handle` (form origin → session → theme, `no-store`) |
| `src/lib/server/sessionHandle.ts` | server | auth gate; public-path list (§2) |
| `src/lib/server/auth.ts` | server | JWT, cookies, role bitmap, trace IDs |
| `src/lib/server/identity.ts` | server | `refreshSession`, `revokeToken` (uses the Connect client) |
| `src/lib/server/connectClients.ts` | server | typed gRPC clients (`createGrpcTransport`, 50xxx) + `connectCodeToHttp` |
| `src/lib/server/bffShared.ts`, `src/lib/server/{traderBff,insightsBff,configUiBff}.ts` | server | BFF plumbing and the per-segment routers; handler map keyed on **`'/<segment>/api'`** |
| `src/routes/<segment>/api/[...connect]/+server.ts` | server | BFF catch-all — `GET`/`POST` call `dispatchConnect` |
| `src/lib/browserClients/transport.ts`, `src/lib/browserClients/*.ts` | browser | `makeBrowserTransport` and the typed connect-web clients |
| `src/lib/client/**` | browser | `use*` queries and mutations, `recordForm`, streams, account state |
| `src/routes/+layout.svelte` | both | the kit stylesheet and the build theme's tokens |
| `src/routes/(app)/+layout.svelte` | both | the signed-in shell: `AppShell`, the query client, the fallback failure toast |
| `src/routes/auth/login/+page.svelte` | both | sign-in on the kit's `LoginScreen` |
| `static/icon.svg`, `static/icon-*.png` | static | icons linked from `src/app.html` |
| `src/routes/**/+server.ts` | server | hand-written routes: always gate with `getSessionFromRequest` unless public; use the typed Connect client |
