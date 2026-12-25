# Design: ui-sveltekit-tenant-kit

**Depth**: full by the rubric. The forks a debate would have opened (rewrite or tokens, light mode, no-JS, fluid
layout, navigation, charts) were put to the owner directly and decided on 2026-12-24 (`context.md`); four
adversarial rounds (`debate.md`) attacked what was left to the design.

## Chosen Approach

### 1. Shape

`services/xstockstrat-ui/` is replaced in place by a SvelteKit 3 application (Svelte 5 runes, Vite, Tailwind 4
through `@tailwindcss/vite`, `@sveltejs/adapter-node`), a member of the existing pnpm workspace. Service name, port
3000, mTLS identity `xstockstrat-ui` and every environment variable name stay. It depends on
`@hom3lab/tenant-kit-ui` and `@hom3lab/tenant-kit-server` at exactly `1.8.0`.

It is **not** a `tenantkit new` repository: there is no `tenantkit.yaml`, no kit Go API and no kit-owned file. The
kit's packages are consumed as published; the files a generated tenant gets from the kit (Vite config, theme handle,
e2e specs of the verification matrix) are written here from the kit's templates and owned by this repository.

### 2. Server: ported, not redesigned

```
src/hooks.server.ts            sequence(telemetry-safe init, session, theme)
src/lib/server/                auth, session, bffShared, traderBff, insightsBff, configUiBff, connectClients,
                               oidc*, sso*, dbTls, telemetry, bffMetrics, serverLog  (moved from src/lib)
src/lib/                       deadlines, headers, ssoErrorCodes, copilot and the pure modules both sides import
src/routes/{trader,insights,config-ui}/api/[...connect]/+server.ts     GET, POST → createDispatch(router)
src/routes/api/auth/**, accounts/api/**, trader/api/ledger/export, config-ui/api/audit, api/oauth/**,
           .well-known/**, manifest.webmanifest, */health, */api/health  +server.ts, one per handler of today
```

- Every server module keeps its logic and its Vitest file. The only edits are imports (`next/headers` cookie access
  becomes SvelteKit's `event.cookies`; `NextResponse` becomes `Response`/`redirect`). `bffShared.ts` already takes a
  `Request` and returns a `Response`.
- `src/middleware.ts` becomes the `session` handle in `hooks.server.ts`, in the same order: public exemptions (today's
  list, plus `/login`, which only redirects, and `/logout` among the cookie-gated paths, so its own handler revokes
  the session), health paths, verify, refresh under 60 s, redirect to sign-in with the return path, strip `x-user-id`/`x-access-scope`, set
  `x-trace-id`. Rotated cookies are written once, through `event.cookies`; the request the handlers receive has its
  `cookie` header rewritten with the new tokens, because `requireSession` reads that header (UI-13). Every redirect is a
  thrown `redirect(303, …)`: SvelteKit attaches `event.cookies` changes only to what `resolve` returns or to a
  thrown redirect, so a returned `Response` would leave a dead session's cookies in place (durable
  `ui-middleware-nodejs-runtime` @AC-4). A document or API request goes to `/auth/login?redirect=…`; a form-action
  or data request (`event.isDataRequest`, or the `x-sveltekit-action` header) goes to `/login?redirect=…`, because
  the kit reads a signed-out save only from a redirect to literally `/login` and would otherwise report it as saved.
  The handle replaces `event.request` by a new `Request` with the rewritten headers rather than mutating it, and
  builds return paths from `event.url`, which has no `__data.json` suffix. The verified claims are put on `event.locals.session`; handlers still re-verify through
  `requireSession` (UI-3: a handler never trusts a body or a header for identity).
- From `@hom3lab/tenant-kit-server` only the generic `toHttpError` is used. `safeRedirect.ts` stays as it is (its
  three-prefix rule is not the kit's `safeReturnTo`). Its session cookie, API
  client, `sessionHandle` and OIDC login assume the kit API and are not used; `locals.session` avoids its
  `locals.user` type.
- SvelteKit's built-in origin check is turned off by its option (`csrf.trustedOrigins: ['*']` in SvelteKit 3), since
  it answers before any handler. One handle applies today's `isSameOrigin` in its `'if_present'` mode to page form
  actions and to `/logout`, so an invalid `APP_URL` cannot block sign-in; SSO start and logout keep their own rules (durable
  `authelia-sso` @AC-58, @AC-59).
- A small cookie adapter replaces the `NextRequest`/`NextResponse` cookie calls in `auth.ts`, `ssoErrors.ts`,
  `ssoTxn.ts` and `restBackendHeaders.ts`. `next.config.js`'s `/` → `/trader` redirect becomes a route; `sw.js` and the
  manifest are served by `+server.ts` routes with `Cache-Control: no-cache`, since the adapter serves `static/`
  before any hook. A `/logout` form route runs the same function as `/api/auth/logout` and answers 303 to the
  issuer or to `/auth/login`, so the shell's Sign out works without JavaScript; `/api/auth/logout` keeps its JSON.
- Telemetry starts in `hooks.server.ts`'s `init`; an init error is logged and never stops the server (PLAT-N1).
- The image sets `HOST=0.0.0.0` and `PORT=3000`. Its entrypoint sets `ORIGIN` from `APP_URL` only when
  `parseAppOrigin` accepts it, so no deployment spec gains a variable and a bad `APP_URL` cannot block sign-in.
  `BODY_SIZE_LIMIT` is set above the largest Connect request.

### 3. Pages: two route groups

- `(app)`: the shell (`AppShell` with the entry list) around every signed-in page. Its `+layout.server.ts` reads
  `locals.session` and gives the layout `isAdmin`, the theme, `AGENT_PUBLIC_URL` and `VAPID_PUBLIC_KEY` (today's
  server-to-client props).
  - `(app)/(workspace)`: `/trader/**`, `/insights/**`, `/config-ui/**`. Rendered on the server as shell plus the
    page's own loading state, then driven in the browser by `@tanstack/svelte-query` over the same connect-web
    clients and URLs as today (`src/lib/browserClients`). Its layout shows the kit's notice "This screen needs
    JavaScript" in a `noscript` and hides the page under `scripting: none` (owner decision 3).
  - `(app)/accounts/**`: server-loaded pages with form actions; they work without JavaScript. The exception is
    `/accounts/sso` (Link single sign-on): its pending-link cookie is scoped to `/accounts/api/sso` and that path is
    pinned by a test, so the page keeps calling `/accounts/api/sso`, `…/link` and `…/confirm` from the browser, as
    today, and needs JavaScript. Dates on these pages are formatted after mount, in the browser's zone.
- `auth/login`, `auth/oauth-login`, `+error.svelte`: outside the shell, on the kit's `LoginScreen` (with its new
  `options` snippet for "Remember me") and `ErrorScreen`. Sign-in is a form action that calls the same function as
  `/api/auth/login` inside the same sign-in metric. `/auth/login` stays the sign-in address (durable scenarios, the
  issuer's return URL and the SSO runbook name it); `/login`, which the kit's patterns link to, answers 303 to it.

Client state: one `QueryClient` per browser session, created inside the `(app)` layout component (never a module
singleton, which under server rendering would share one person's cache with another), with queries enabled in the
browser only (today's per-segment clients reset the cache on a segment change for no
stated reason; C-18). Defaults staleTime 5 s, retry 1. `@normy/react-query` is dropped: its two uses
(`order:<id>`, `strategy:<id>`) become invalidation of the affected keys in the mutation's success handler. Streams
(`useReconnectingStream`) become a rune module with the same backoff and terminal-error state. A failed write is told where it happened (PATTERNS P3): `failedSave` in a form, an inline `Alert` over the table for
a row action; each of those marks its mutation `meta.errorHandled`. The global fallback of UI-9 stays, because
durable `fix-ui-trader-feedback` @AC-10 pins it: the `MutationCache`'s `onError` still catches a mutation that
declares no handler, and shows it through the kit's failure toast in place of today's banner, so no write can fail
silently. The constitution entry is reworded in step 1.

### 3.1 Shell contents

`AppShell` gets `homeHref="/insights/opportunities"` (today's home). Its `actions` snippet holds, on every page, the
alert bell (`StreamAlerts`) and the copilot toggle; the copilot rail is a right `Sheet` on a phone. Its `header`
snippet holds, on `/trader` pages, the account selector and the paper or live badge. The account state those and
the order and account forms read is provided above `AppShell`, because a sheet's page renders in the shell's
`DrawerHost`, outside any segment layout. Sign out is the shell's own entry (last in the side nav and in More). The
row of actions is checked at 390 px and at 200 % text with every control present.

### 4. Forms

An Add or an Edit of a record on a workspace page (order, order edit, fill confirmation, watchlist, watchlist
symbol, signal source, backfill, broker account, user, config value, template instantiation) is a page of its own,
opened in a `FormSheet` over its list by `drawerRoutes` (kit rule 1). It submits by a mutation over the existing
Connect route, so each write keeps one server path with its guards, span and metrics; one UI-owned helper (`recordForm`) carries the
contract for all of them: it refuses a second submit while one runs; on success it invalidates the list's keys, then, if the form is
still shown (the kit's `stillAt`), `closeDrawer()` in a sheet or `goto` the list on the page route, then toasts; a
person who closed the sheet while the write ran is not moved off the page they are on; on failure it maps the Connect code to
the kit's `SaveFailure` and calls `failedSave`. A timeout or a lost connection on a write that must not repeat
(placing an order) maps to the kit's `no-answer` ("Check before you try again"), never to a plain retry. The kit's
`savedAs`, `once`, `saveFailure` and `postAction` need a form action and are used only on `/accounts`. An edit page
gets its parameters from a `+page.ts` `load` (a sheet opens by a shallow navigation, so `page.params` is the
list's). Every such form is `method="POST"` with its button disabled until hydrated, so a broker key can never be
sent as a query string by a native submit. Sign-in and `/accounts`
forms are SvelteKit actions, each wrapped in `withBffMetrics`. The strategy wizard and the formula workspace are
pages, not records. A form opened from a row's `Menu` is opened by the kit's `openDrawer(href, title, { from })`
in the item's `onSelect`, with the menu's trigger as `from` (durable `fix-row-menu-stays-open` @AC-3, @AC-7).

The **order ticket** (`OrderForm`) is today an inline panel on `/trader`, `/trader/orders` and the symbol page. By
owner decision 15 it follows the kit (DESIGN §2.2): a "Place order" button on each of those pages opens the ticket
in a sheet over the page, from its own page `/trader/orders/new`; the page route is what a new tab shows.

The ticket is two tickets today, by which page hosts it, and durable scenarios pin the difference
(`wire-signal-confidence-to-position-sizing` @AC-1, 4, 5, 6; `fix-insights-offline-ticket` @AC-1;
`fix-offline-account-ui-gaps` @AC-1), so the address says which one it is:

| Opened from | Address | Symbol | Record on an offline account | Confidence sizing and R:R |
|---|---|---|---|---|
| the symbol page | `/trader/orders/new?symbol=CAPR&from=symbol` | locked | no | yes |
| `/trader`, `/trader/orders`, Exposure's "Trade" | `/trader/orders/new` or `…?symbol=CAPR` | editable, prefilled | yes | no |

Both parameters come from the page's `load` (a sheet opens by a shallow navigation, so `page.url` is the host's).
Confidence, entry, stop and target are derived again in the ticket from the opportunities query, never carried in
the address. Because the sheet covers the header, the ticket names its account and its mode itself, and never says
"Paper" while the mode is unknown (durable `fix-ui-trader-feedback` @AC-12). Placing an order must not repeat: a
timeout or a lost connection maps to `no-answer`, and the `clientOrderId` is held outside the component until a
success, so a retry after the sheet was closed and reopened is still the same order. The success toast keeps the
order id, the status, and the computed quantity and stop.

### 4.1 Page widths

| Page | Width | Notes |
|---|---|---|
| `/trader` | fluid | today's 3/4/5-of-12 columns become equal columns; the chart and the tables take the row; the ticket is a sheet |
| `/trader/positions/[symbol]` | fluid | the section nav stays above the grid as links; each tabbed panel group is one card holding kit `Tabs` |
| `/trader/positions`, `/trader/orders`, `/trader/portfolio`, `/insights`, `/insights/screener`, `/insights/data-explorer`, `/insights/performance`, `/insights/backfills`, `/insights/strategies/[id]`, `/insights/formulas/new`, `/insights/formulas/[id]` (the workspace) | fluid | panels are cards; a table takes the row |
| `/config-ui`, `/config-ui/[namespace]`, `/config-ui/users`, `/config-ui/audit` | fluid | a wide table in one card that takes the row |
| `/insights/opportunities`, `/insights/watchlists`, `/insights/strategies`, `/insights/templates`, `/insights/signal-sources`, `/insights/pnl-patterns`, `/insights/attribution`, `/insights/formulas` (the list), `/insights/strategies/new`, `/insights/strategies/[id]/edit` (the wizard), `/config-ui/templates`, `/config-ui/sources`, `/config-ui/fundamentals-scan`, `/accounts/**` but the profile, `/trader/accounts`, `/trader/orders/[id]` | list | one column, then the kit's two from 1280 px; opportunities stays a list of per-symbol cards, and its separate phone markup (`SectionRenderer`) goes, since the kit layout is one markup at every width |
| every form page, `/accounts/profile` | form | |

### 4.2 What the completeness audit fixed (round 5)

- **Metrics on actions.** `withBffMetrics` records the status of a returned `Response` and starts at 500, so it
  wraps an inner function that returns a `Response`; the action (and `/logout`) turns that into `fail` or a thrown
  `redirect` outside the wrapper. A successful sign-in is recorded as its real status.
- **Rows that act in place.** A row that navigates has a link in its first cell. A row that opens or selects
  something in place (Exposure's risk and fill-lineage detail, a backtest run, a live strategy's feed) has a button
  there. Exposure's detail stays a kit `Sheet`, read-only (durable `fix-getpnl-source-service`).
- **Scope in the address.** The config-value edit page's address carries `env` and `user`, read by its `load`; the
  server clamp of `scope.ts` applies to it; the form names the scope it writes.
- **Marking an alert read** on opening its page is a browser mutation after mount, never in a `load` (link
  preloading would run it on hover). Every mark-read, including an action's enhanced result, calls
  `invalidateAlertReadModels`, so the bell on the same page is right (durable `alert-detail-page` @AC-6).
- **`/auth/oauth-login`** is an authorization step, not a sign-in: a UI-owned card of kit parts that keeps its
  title and its "Authorize" button, and shows no form when `agent_cb`, `txn` or `state` is invalid. Its action runs
  `resolveAgentCallback` again and redirects with `redirect`'s `external` allowance for the agent's origin; `/logout`
  passes the issuer's origin the same way.
- **"Remember me" with JavaScript on.** `LoginScreen` reports only the username and the password, so the page binds
  its own checkboxes and adds their values in `onSubmit`; AC-21 runs with JavaScript on as well as off.
- **No caching of pages.** The handle sets `Cache-Control: private, no-store` on every HTML page (today's
  `/auth/*` guard, which the service notes say must not be removed).
- **`recordForm`** takes an optional success target (using a template goes to the new object; a new watchlist is
  selected), and invalidates the list's keys on `no-answer` too.
- **Forms, completed.** Also record forms in sheets: config template New and Edit, Reset password and Edit roles
  on Users, watchlist rename and default strategy. Not record forms, so they stay where they are: the reliability
  weight editor in its row (durable `surface-signal-weight-decay-config`), the backfill range delete, the
  screener's save and add-to-list, mute for a strategy, the copilot note; template instantiation is a form only for
  an `mcp_client` source and one click otherwise. Every form that holds a secret (broker keys, signal-source and
  MCP credentials, secret config values, new-user and reset passwords, the SSO confirm password) follows the
  `method="POST"`, disabled-until-hydrated rule, and AC-32's check runs on each.
- **Modules.** `opportunityShared` splits into a pure map module and an `EnumBadge.svelte`, so server code no
  longer reaches a component; `screenCriteria` (React state) becomes a rune module; `queryClient` and `alertShared`
  move to the Svelte query package; `chartColors` goes, while `seriesPalette` and `indicatorChart` stay.
- **Telemetry.** `telemetry.ts` loads its packages with `require` inside a `try` that only warns; under an ES-module
  server that would switch telemetry off silently. `require` becomes `import`, and the image smoke test of step 1
  asserts the "tracing enabled" line.
- **Chart series** are named `refName.series`, as today's readout labels are, so two indicators that both emit
  "value" do not collide; "Not enough history" and "Couldn't compute this indicator" stay as notices under the chart.
- **Service worker registration** moves to the root layout and so runs on sign-in too. `/accounts/notifications`'s
  push switch needs JavaScript (a browser API), a second exception to FR-10 beside Link single sign-on.
- **Return path.** The sign-in return path is `event.url`'s path and query without SvelteKit's own `?/action`
  parameter.
- **Constitution wording** reworded in step 1: UI-2, UI-5, UI-9, UI-10, UI-11 and UI-13 (they name
  `PlatformHeader`, Next route handlers, `route.ts`, recharts and `resolveChartColor`).

### 5. Palette and themes

- `src/styles/themes/{staging,production}.css`: each holds the 22 kit tokens and the UI's hue tokens for light
  (`:root`) and dark (the kit's three dark blocks, generated identical from one source by a small build script
  check, not by hand). Values: `recon` R-4 is resolved by taking today's brighter emerald (`--sidebar-primary`) as
  staging's dark `--primary` and keeping today's `--primary` as its light `--primary` and its dark `--toast-link`;
  borders and inputs become opaque. All four palettes pass all 21 kit pairs (measured, `context.md`).
- `UI_THEME` selects the file at build time through a Vite alias imported from the root layout after the kit's
  stylesheet. Unset means `staging` (durable @AC-3); any other value fails the build. The theme check is rewritten for the new CSS (the kit's own
  default rules for the same names are expected, and there are four blocks, not one): (a) for each of the four
  selectors, the last declaration of each of our tokens equals the selected theme's value, compared as parsed
  colours; (b) no value of a token that differs between the themes appears anywhere from the other theme. The check
  splits selector lists and reads inside `@media` (a minifier may merge the identical dark blocks), and (b) skips a
  value that equals a kit default or another token of the selected theme. The web manifest's colour and
  `<meta name="theme-color">` stay each theme's dark `--background` (durable @AC-13), so a light page keeps dark
  browser chrome; accepted. The series tokens stay equal across the two build themes, per mode. The colour-literal
  scan of sources covers `.svelte` as well as `.ts`. The A → B → A
  build in one tree is a test (ledger 307).
- Hue tokens are declared in plain `:root` blocks (read by `Chart` through `getComputedStyle`), named `--buy`,
  `--sell`, `--paper`, `--warning`, `--info`, `--series-1..12`. `--chart-1..5`, `--chart-grid` and `--sidebar-*` go: the kit's
  `Chart` uses `--border` for its grid and the shell has no sidebar tokens. The series tokens get a light set of
  their own, found by feature 342's search under the same floors (3:1 on card and page; CIEDE2000 of 10 for
  adjacent and 5 for other pairs under deuteranopia and protanopia, 10 for all under normal vision); the floors are
  tested on both sets.
- The kit's e2e `palette.spec.ts` is carried over and run per build theme (AC-9).

### 6. Components

| Today | Becomes |
|---|---|
| shadcn `ui/*` primitives | the kit's components; `components/ui/` is deleted |
| `PlatformHeader`, sidebar, `BottomTabBar`, `navGroups` | `AppShell` + one `NavEntry[]` with `group` (`src/lib/nav.ts`) |
| `data-table` (react-table) | one UI-owned `DataTable` composed of kit `Table` parts: sort buttons in the headers, "Older"/"Newer" paging, and a real link in a row's first cell in place of a clickable row |
| Combobox (symbols) | kit `Input` with a `datalist` filled with the 50 best matches |
| Select | kit `NativeSelect` |
| Dialog forms | `FormSheet` over a page (§4) |
| Dropdown row actions | the kit's new `Menu` (owner decision 10), with the focus and key behaviour the durable scenarios pin |
| Accordion | `Collapsible` |
| Breadcrumb ("Position path", "Namespace path") | a UI-owned `nav` of links drawn from tokens (the kit has none; durable scenarios pin both) |
| Tooltip | visible text (DESIGN principle 7); a `title` a durable scenario pins is kept |
| Skeleton | a UI-owned still block drawn from `--muted` (the kit has none; no pulse, as the kit allows no new motion) |
| Slider | native `input type="range"`, drawn from tokens |
| Badge variants `buy/sell/paper/live/warning/info` | kit `Badge` with its new `tone` (owner decision 9): the word always, the colour from a hue token the UI names (`--buy`, `--sell`, `--paper`, `--warning`, `--info`) |
| Button `buy`/`sell` | kit `Button` labelled "Buy"/"Sell" |
| lightweight-charts hook + `IndicatorPanels`, recharts | kit `Chart` (time series); `FormulaRunResult`, which plots against an index, is UI-owned SVG by COMPONENTS §12 |
| Monaco (`vs-dark`) | `monaco-editor`, loaded in the browser, theme following the page; a `Textarea` until it loads |
| tabler, phosphor, lucide-react | `@lucide/svelte` |
| Roboto, radius 0.45 rem | the kit's fixed tokens (Geist, kit radii) |

### 7. Tests

- Vitest: the server and pure modules keep their test **cases** (Node environment). Of 108 test files about 45
  cannot run as they are: 14 build a `NextRequest` and get a web `Request` instead, `middleware.test.ts` asserts
  307 where the handle now answers 303, and the 17 component, 2 hook, 6 theme-tooling, 3 instrumentation and 2
  React Query files are rewritten or retired with what they test. Components and query modules live outside the
  coverage `include`, so the 40 % floor still measures the server and pure modules.
- Red before green (P-06): a ported module's test file is moved first and shown failing on the missing module; a
  page's mapped `@AC-*` spec is written first and shown failing.
- `vitest.config.ts`'s coverage excludes are re-pointed at `src/lib/server/` in step 1, so the 40 % floor measures
  what it measured before.
- `playwright.config.ts` keeps the `setup`, `chromium` and `chromium-sso` projects, both CI shards, the
  `playwright-report/` and `flaky-report/` directories and the readiness URL `/insights/api/health`; its
  `webServer` runs the built server (`start` = `node build`) with `ORIGIN`, `HOST` and `PORT` in its `env`
  (ledger `fails.md`: mock wiring updated but `webServer.env` missed). `Dockerfile.e2e` follows.
- Sign-in and the account actions run on the server, where `page.route` cannot stand in, so the gRPC mock gains:
  a password it refuses (AC-21), a refresh it refuses and a refresh counter (AC-7, AC-30), and a short-lived token
  from the auth helper (AC-7). AC-8 (headers reaching a backend) and AC-23 (span, metric, log) are Vitest cases on
  the server modules; AC-19's 200 bars come from `page.route`.
- Playwright: `e2e/mock-backend.ts`, `global-setup.ts`, fixtures and the auth helper are kept. Specs are rewritten
  per page against accessible names (the kit's selector contract). Added from the kit's templates: `palette`,
  `a11y` (axe, both themes, 390/980/1280), `targets`, `shell`, `theme`, and a `no-js` project for sign-in, accounts
  and the workspace notice. `e2e/` is type-checked by `svelte-check` (ledger trap).
- Each `@AC-*` of this feature maps to a spec; each durable scenario classed PRESERVE keeps a spec that asserts it.

### 8. Build, CI, deploy, guards

- The kit's `acorn` 8.19.0 pin (8.19.1 breaks the parse of a kit dependency) goes in the workspace root's
  `pnpm.overrides`, where pnpm reads it, scoped to `acorn@^8` so the one package on acorn 7 is left alone.
- Toolchain majors the UI moves to, as SvelteKit 3.3 and the kit require: TypeScript 6, Vite 8, ESLint 10 with
  typescript-eslint 8 and the Svelte plugins, `@tanstack/svelte-query` 6 (the runes major; confirmed at install).
  `@connectrpc/*` 2.3.0 and `@bufbuild/protobuf` 2.17.0 match the kit server package's pins, so `ConnectError` has
  one copy.
- The image keeps `NODE_ENV=production` (the cookies' `secure` flag depends on it) and sets `SHUTDOWN_TIMEOUT`
  below the container's stop grace, since an alert stream is open on every page.
- `Dockerfile`: Node 24, `pnpm --filter` build, `node build` as non-root, `UI_THEME` build arg and label kept.
- `package.json` scripts keep the CI contract: `lint` (eslint + prettier check with the Svelte plugins),
  `typecheck` (`svelte-check`), `test:coverage`, `test:e2e`; `build` chains the theme check.
- `ci.yml`: the `ui-theme` path filter and `ui-prod-image-build` follow the new paths (Vite's CSS directory).
- `check-config-wiring.mjs` scans `.svelte`; `config-wiring.json`, `produced-signals.tsv`, the agent test and the
  `dbTls` guard follow the moved files; lint-staged and jscpd take `svelte`.
- The custom ESLint bans (raw `x-user-id`, `x-access-scope`, `x-trace-id`, `0x04`) are kept in the flat config.

### 9. Order of work

1. Foundation: the old `src/app`, `src/components` and `src/hooks` are deleted in this step (React is gone, so they
   cannot lint or type-check) and later steps port each page from git history; the nav-reachability test and the
   page list cover the pages that exist and grow with each step. Skeleton, palette and its checks, server modules with their tests, hooks, every `+server.ts`, shell,
   sign-in, error page, accounts; **and in the same step** the guards that read UI sources (config-wiring scan,
   lint-staged, jscpd, produced-signals, agent test, `dbTls` guard), the constitution wording (C-10, C-17, UI-9,
   UI-13), the image with a smoke test and a memory reading, and the `ui-prod-image-build` job's CSS path.
2. Trader. 3. Insights. 4. Config-ui.
5. Verification matrix across all pages. 6. CI and deploy workflows. 7. Remaining docs and durable scenarios.

Each step ends green on `lint`, `typecheck`, unit tests and the e2e specs of what it touched.

## Rejected Alternatives

- **Tokens only on the Next.js app.** Rejected by the owner (decision 1).
- **Every page server-rendered with form actions only.** Rejected by the owner (decision 3): live streams and
  polling would become enhancement and the browser BFF contract would go.
- **Adopting the kit's Go API and session.** A second identity authority beside `xstockstrat-identity`, a new
  service and a migration of users; out of scope and against the spine pattern.
- **A second UI service beside the old one, cut over path by path.** Needs two mTLS identities or a shared one,
  two images in every deploy spec and an edge change in another repository, for a transition the SDD branch model
  already isolates.
- **Keeping shadcn-style primitives re-written in Svelte.** A second design system beside the kit's (kit rule 2).
- **Keeping `chart-*`/`sidebar-*` tokens.** They exist only for components that go.
- **A configurable sign-in path in the kit.** Cleaner at the source, but one more kit API; the two-target redirect
  in the session handle is smaller.

## Open Risks

- O-1. Kit `1.8.0` is not published. The branch is developed against packed tarballs of kit PR #128 and its lockfile
  cannot be final until the release exists; CI stays red on install until then.
- O-2. The e2e suite is rewritten, so a behaviour only an old spec covered can be lost. Mitigation: the durable
  `acceptance/*.feature` scenarios are the checklist, each PRESERVE scenario mapped to a new spec before its page's
  step closes; and each old spec file is read before its page is ported, with any behaviour no scenario covers
  either carried into the new spec or listed in the PR as dropped.
- O-6. It is one cut-over: 41 pages, about 46,000 lines and about 737 e2e tests are replaced in one pull request,
  with no partial release. Rollback is the previous image.
- O-7. Step 1 deletes the old UI on this branch, so any UI change that lands on `main-dev` meanwhile has to be
  ported by hand into the new code. A freeze on `services/xstockstrat-ui` for the duration, or that porting rule,
  is the owner's call.
- O-3. Kit rules change familiar looks (R-2). Listed in the PR as changes from today's UI.
- O-5. Memory under the homelab limit is unmeasured until the image is built.

## Constitution Rules Touched

- **C-10** (nav reachability): the shared nav becomes `src/lib/nav.ts`; the reachability test follows it; the
  clause's `PLATFORM_SUBNAV` wording is updated in step 1.
- **C-12/C-13** (fixtures): `e2e/fixtures/` + `INVENTORY.md` are kept as the fixture home.
- **C-16**: CHANGE scenarios as classed in `recon.md`, with the owner's sign-off.
- **C-17** (UI consistency): rewritten to the kit's rules (tokens only, kit components, accessible names).
- **C-18**: one `QueryClient`, no normalisation layer, no re-implemented primitives.
- **C-03/PLAT-4, UI-3, UI-13**: header handling is ported unchanged and stays under its existing tests.
- **C-06**: branch from `main-dev`, PR into `main-dev`. **F-02**: no direct push to `main-dev`/`main`.
- **F-07**: no config value is hard-coded; the one UI config read (`ui.chart.indicator_history_bars`) stays a
  `GetConfig` read.
- **F-06**: the audit route keeps its pool of 1.
- No Floor rule is breached.

## Business Rules Touched

PRESERVE: every durable scenario stated at the URL, cookie, header, status or visible-text level, including the
status-coloured badges and the row menus (kept by kit additions, owner decisions 9 and 10), every
redirect to `/auth/login`, the issuer's return URL, "Remember me", pagination controls, pinned `title` attributes and
the skeleton placeholder.

CHANGE, behaviour kept (owner sign-off of 2026-12-24, `context.md` item 8): scenarios that name Next.js internals
(`ui-middleware-nodejs-runtime`, `ui-env-themed-bundles`'s build paths, `platform.feature`'s `.next/static/css`).

CHANGE, each needing the owner's sign-off before execution:

| Suite | Tags | Today | After |
|---|---|---|---|
| `ui-env-themed-bundles` | @AC-2, 3, 5, 12, 17 | one dark `:root` per theme, staging values frozen, three fixed HSL values, `--chart-1`, a `.ts`/`.tsx` literal scan | light and dark per theme, the ported values, hue tokens per mode, the series tokens, the scan over `.svelte` too |
| `chart-series-palette` | @AC-1 | staging `--chart-1` to `--chart-5` unchanged | those five tokens are removed with the components that read them |
| `fix-symbol-page-alerts-ui` | @AC-12 | open and close animation on dialog, menu, sheet and tooltip; a symbol list with no visible scrollbar | the kit's sheet motion only, none under reduced motion; no tooltips; the symbol type-ahead is a native list |
| `authelia-sso` | @AC-54, 58, 65 and its SSO sign-in lines | the button "Sign in with SSO" | the kit's fixed words "Sign in with single sign-on" |
| `wire-signal-confidence-to-position-sizing`; `fix-insights-offline-ticket`; `opportunity-live-market-enrichment` | @AC-1, 5, 6, 7; @AC-1; @AC-9 | the order ticket renders inline on the page | "Place order" opens the ticket in a sheet over the page, prefilled as before (owner decision 15); the other scenarios that name the ticket (`fix-offline-account-ui-gaps` @AC-1, `fix-ui-trader-feedback` @AC-3 and @AC-12, `order-time-in-force-enum` @AC-5, `opportunity-live-market-enrichment` @AC-10, `wire-signal-confidence…` @AC-4) hold after that one click |
| `ui-env-themed-bundles` | @AC-8 | 18.07:1 and 5.46:1 for production on `/trader` | the same two ratios, qualified "in the dark theme" |
| `authelia-sso` | @AC-62, 63 | Sign out is a button in the shared header | Sign out is the shell's entry: last in the side nav, and in More on a phone |
| `backfilled-data-queryable`, `order-snapshots-pnl-patterns`, `private-by-default-templates`, `sparkline-ohlc-replacement`, `fix-dead-code-cleanup-batch`, `opportunities-pagination-drain`, `fix-otel-trace-export` | the lines that name `PLATFORM_SUBNAV`, `NAV_GROUPS`, "sidebar", recharts, React Query, `next build` or the Next.js hook | implementation names | the new names; behaviour kept |

Visible changes that no durable scenario pins, listed in the PR: the phone's navigation (four group buttons and a
menu today; three tabs and More after), Geist in place of Roboto, the kit's radii and control sizes, and an `h1` on the
pages that have none today (`/trader` "Trade", `/insights` "Insights", `/config-ui/audit` "Audit log",
`/accounts/notifications` "Notifications", `/trader/orders/[id]` "Order"). Every other page keeps today's `h1` text,
and every dialog that becomes a sheet keeps its title ("New watchlist").

The kit additions this design depends on, all in kit PR #128 for v1.8.0: navigation groups, the fluid workspace,
`Chart`, `Badge` tones, `Menu`, and `openDrawer`, and `LoginScreen`'s `usernameLabel` ("Email" here, so durable `authelia-sso` @AC-41 and @AC-45
stand), `options` and `ssoOptions` snippets ("Remember me" for the
password form, and the 14-day choice beside the single sign-on button, which durable `authelia-sso` pins).
