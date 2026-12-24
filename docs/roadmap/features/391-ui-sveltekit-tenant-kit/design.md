# Design: ui-sveltekit-tenant-kit

**Depth**: full by the rubric. The forks a debate would have opened (rewrite or tokens, light mode, no-JS, fluid
layout, navigation, charts) were put to the owner directly and decided on 2026-12-24 (`context.md`); the adversarial
round below attacks what was left to the design.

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
                               deadlines, oidc*, sso*, dbTls, telemetry, bffMetrics, serverLog  (moved from src/lib)
src/routes/{trader,insights,config-ui}/api/[...connect]/+server.ts     GET, POST → createDispatch(router)
src/routes/api/auth/**, accounts/api/**, trader/api/ledger/export, config-ui/api/audit, api/oauth/**,
           .well-known/**, manifest.webmanifest, */health, */api/health  +server.ts, one per handler of today
```

- Every server module keeps its logic and its Vitest file. The only edits are imports (`next/headers` cookie access
  becomes SvelteKit's `event.cookies`; `NextResponse` becomes `Response`/`redirect`). `bffShared.ts` already takes a
  `Request` and returns a `Response`.
- `src/middleware.ts` becomes the `session` handle in `hooks.server.ts`, in the same order: public exemptions, health
  paths, verify, refresh under 60 s, redirect to sign-in with the return path, strip `x-user-id`/`x-access-scope`, set
  `x-trace-id`. Rotated cookies are written once, through `event.cookies`; the request the handlers receive has its
  `cookie` header rewritten with the new tokens, because `requireSession` reads that header (UI-13). Redirects are
  `redirect(303)` for pages, form actions and data requests, and a plain redirect response for API paths. The verified claims are put on `event.locals.session`; handlers still re-verify through
  `requireSession` (UI-3: a handler never trusts a body or a header for identity).
- From `@hom3lab/tenant-kit-server` only the generic exports are used: `safeReturnTo` for the sign-in return path
  (replacing `safeRedirect.ts` where its rules are equal, else kept) and `toHttpError`. Its session cookie, API
  client, `sessionHandle` and OIDC login assume the kit API and are not used; `locals.session` avoids its
  `locals.user` type.
- SvelteKit's built-in origin check is turned off by its option, since it answers before any handler. One handle
  applies today's `isSameOrigin` to page form actions; SSO start and logout keep their own rules (durable
  `authelia-sso` @AC-58, @AC-59).
- A small cookie adapter replaces the `NextRequest`/`NextResponse` cookie calls in `auth.ts`, `ssoErrors.ts`,
  `ssoTxn.ts` and `restBackendHeaders.ts`. `next.config.js`'s `/` → `/trader` redirect and the `no-cache` header on
  `sw.js` and the manifest become a route and a handle.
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
  - `(app)/accounts/**`: server-loaded pages with form actions; they work without JavaScript.
- `auth/login`, `auth/oauth-login`, `+error.svelte`: outside the shell, on the kit's `LoginScreen` (with its new
  `options` snippet for "Remember me") and `ErrorScreen`. Sign-in is a form action that calls the same function as
  `/api/auth/login` inside the same sign-in metric. `/auth/login` stays the sign-in address (durable scenarios, the
  issuer's return URL and the SSO runbook name it); `/login`, which the kit's patterns link to, answers 303 to it.

Client state: one `QueryClient` for the app (today's per-segment clients reset the cache on a segment change for no
stated reason; C-18). Defaults staleTime 5 s, retry 1. `@normy/react-query` is dropped: its two uses
(`order:<id>`, `strategy:<id>`) become invalidation of the affected keys in the mutation's success handler. Streams
(`useReconnectingStream`) become a rune module with the same backoff and terminal-error state. A failed write is told where it happened (PATTERNS P3): `failedSave` in a form, an inline `Alert` over the table for
a row action; the failure toast only for P3's own cases. UI-9's single banner and its `meta.errorHandled` opt-out go
with the banner; the constitution entry is rewritten in step 1.

### 4. Forms

An Add or an Edit of a record on a workspace page (order, order edit, fill confirmation, watchlist, watchlist
symbol, signal source, backfill, broker account, user, config value, template instantiation) is a page of its own,
opened in a `FormSheet` over its list by `drawerRoutes` (kit rule 1). It submits by a mutation over the existing
Connect route, so each write keeps one server path with its guards, span and metrics; on success it invalidates the
list's keys, closes the sheet and toasts; on failure it shows `failedSave` in the form. Sign-in and `/accounts`
forms are SvelteKit actions, each wrapped in `withBffMetrics`. The strategy wizard and the formula workspace are
pages, not records.

### 5. Palette and themes

- `src/styles/themes/{staging,production}.css`: each holds the 22 kit tokens and the UI's hue tokens for light
  (`:root`) and dark (the kit's three dark blocks, generated identical from one source by a small build script
  check, not by hand). Values: `recon` R-4 is resolved by taking today's brighter emerald (`--sidebar-primary`) as
  staging's dark `--primary` and keeping today's `--primary` as its light `--primary` and its dark `--toast-link`;
  borders and inputs become opaque. All four palettes pass all 21 kit pairs (measured, `context.md`).
- `UI_THEME` selects the file at build time through a Vite alias imported from the root layout after the kit's
  stylesheet. A build with any other value fails. The theme check is rewritten for the new CSS (the kit's own
  default rules for the same names are expected, and there are four blocks, not one): (a) for each of the four
  selectors, the last declaration of each of our tokens equals the selected theme's value, compared as parsed
  colours; (b) no value of a token that differs between the themes appears anywhere from the other theme. The web
  manifest's colour stays each theme's dark `--background`, which does not change. The A → B → A
  build in one tree is a test (ledger 307).
- Hue tokens are declared in plain `:root` blocks (read by `Chart` through `getComputedStyle`), named `--buy`,
  `--sell`, `--paper`, `--warning`, `--series-1..12`. `--chart-1..5`, `--chart-grid` and `--sidebar-*` go: the kit's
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

- Vitest: the server and pure modules keep their tests (Node environment); React component-variant tests go with
  the components.
- Playwright: `e2e/mock-backend.ts`, `global-setup.ts`, fixtures and the auth helper are kept. Specs are rewritten
  per page against accessible names (the kit's selector contract). Added from the kit's templates: `palette`,
  `a11y` (axe, both themes, 390/980/1280), `targets`, `shell`, `theme`, and a `no-js` project for sign-in, accounts
  and the workspace notice. `e2e/` is type-checked by `svelte-check` (ledger trap).
- Each `@AC-*` of this feature maps to a spec; each durable scenario classed PRESERVE keeps a spec that asserts it.

### 8. Build, CI, deploy, guards

- `Dockerfile`: Node 24, `pnpm --filter` build, `node build` as non-root, `UI_THEME` build arg and label kept.
- `package.json` scripts keep the CI contract: `lint` (eslint + prettier check with the Svelte plugins),
  `typecheck` (`svelte-check`), `test:coverage`, `test:e2e`; `build` chains the theme check.
- `ci.yml`: the `ui-theme` path filter and `ui-prod-image-build` follow the new paths (Vite's CSS directory).
- `check-config-wiring.mjs` scans `.svelte`; `config-wiring.json`, `produced-signals.tsv`, the agent test and the
  `dbTls` guard follow the moved files; lint-staged and jscpd take `svelte`.
- The custom ESLint bans (raw `x-user-id`, `x-access-scope`, `x-trace-id`, `0x04`) are kept in the flat config.

### 9. Order of work

1. Foundation: skeleton, palette and its checks, server modules with their tests, hooks, every `+server.ts`, shell,
   sign-in, error page, accounts; **and in the same step** the guards that read UI sources (config-wiring scan,
   lint-staged, jscpd, produced-signals, agent test, `dbTls` guard), the constitution wording (C-10, C-17, UI-9,
   UI-13), the image with a smoke test and a memory reading.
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
- **Keeping `chart-*`/`sidebar-*` tokens and status badge variants.** They exist only for components that go.

## Open Risks

- O-1. Kit `1.8.0` is not published. The branch is developed against packed tarballs of kit PR #128 and its lockfile
  cannot be final until the release exists; CI stays red on install until then.
- O-2. The e2e suite is rewritten, so a behaviour only an old spec covered can be lost. Mitigation: the durable
  `acceptance/*.feature` scenarios, not the old specs, are the checklist; each PRESERVE scenario is mapped to a new
  spec before its page's step closes.
- O-3. Kit rules change familiar looks (R-2). Listed in the PR as changes from today's UI.
- O-4. `@xstockstrat/proto`'s module format under Vite SSR is unverified until step 1.
- O-5. Memory under the homelab limit is unmeasured until the image is built.

## Constitution Rules Touched

- **C-10** (nav reachability): the shared nav becomes `src/lib/nav.ts`; the reachability test follows it; the
  clause's `PLATFORM_SUBNAV` wording is updated in step 7.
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

CHANGE, behaviour changed, each needing the owner's sign-off before execution:

| Suite | Tags | Today | After |
|---|---|---|---|
| `fix-symbol-page-alerts-ui` | @AC-12 | open and close animation on dialog, menu, sheet and tooltip | the kit's sheet motion only, none under reduced motion |
| `ui-env-themed-bundles` | @AC-2, 3, 5, 12, 17 | one dark `:root` per theme, staging values frozen, three fixed HSL values, `--chart-1` | light and dark per theme, the ported values, hue tokens per mode, the series tokens |

The kit additions this design depends on, all in kit PR #128 for v1.8.0: navigation groups, the fluid workspace,
`Chart`, `Badge` tones, `Menu`, and `LoginScreen`'s `options` snippet.
