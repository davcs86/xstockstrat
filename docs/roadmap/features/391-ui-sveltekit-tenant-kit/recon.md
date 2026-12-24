# Recon: ui-sveltekit-tenant-kit

Read-only discovery, 2026-12-24, at `main-dev` `bbd3b19` and kit `v1.7.0` (`a1245ff`) plus kit PR #128. `UI/` is
`services/xstockstrat-ui/`. Counts are from `find`/`grep`, not from a build.

## Objective

Replace the Next.js 15 / React 18 / shadcn application in `UI/` by a SvelteKit application on
`@hom3lab/tenant-kit-ui` and `@hom3lab/tenant-kit-server`, in place, with the same service name, port, mTLS
identity, URL surface and session behaviour, and with the two build palettes ported to the kit's palette contract
in light and dark.

## Codebase Map

**Size.** 442 `.ts/.tsx` files, about 46,000 lines; 41 pages; 28 route handlers; 102 Vitest files (about 693
cases); about 85 Playwright specs (about 737 tests); 76 `UI/acceptance/*.feature` files with 339 scenarios.

**Pages (`UI/src/app`).** No `basePath`: segments are folders. All pages are client components that fetch in the
browser through connect-web clients at `/<segment>/api/<Service>/<Method>`, except `/auth/login`,
`/auth/oauth-login`, `/accounts/authorized-apps`, `/accounts/notifications*` and the config-ui namespace shells,
which are server components. Largest: `trader/positions/[symbol]/page.tsx` (1,611 lines), `insights/signal-sources`
(847), `insights/strategies/[id]` (717), `trader/positions` (714), `insights/opportunities` (698).

**Server surface.**
- Connect BFF: `src/lib/{traderBff,insightsBff,configUiBff}.ts` behind `app/<segment>/api/[...connect]/route.ts`,
  dispatched by `src/lib/bffShared.ts` (`requireSession`, `backendHeaders`, `forward`, `forwardAdmin`,
  `createDispatch`). `bffShared.ts` works on web `Request`/`Response` and has no Next import in its dispatch path.
- REST: `/api/auth/{login,refresh,logout,me}`, `/api/auth/sso/{start,callback}`, `/accounts/api/{profile,
  authorized-apps,mcp-tools,agent-health,sso,sso/link,sso/confirm}`, `/trader/api/ledger/export` (NDJSON/CSV
  stream), `/config-ui/api/audit` (the one Postgres reader, `pg`, pool max 1, `src/lib/dbTls.ts`),
  `/api/oauth/{authorization-server,protected-resource}` with `/.well-known/...` rewrites, `/manifest.webmanifest`,
  eight health paths.
- Backends: `src/lib/connectClients.ts` (connect-node gRPC transport, lazy, mTLS from `MTLS_CERT/KEY/CA_CERT`,
  server name pinned to the service name), deadlines in `src/lib/deadlines.ts`.
- Session: `src/middleware.ts` (Node runtime) verifies `access_token` with `jose`, refreshes in-process when
  missing, expired or under 60 s, rewrites the request's cookie header, strips `x-user-id`/`x-access-scope`, sets
  `x-trace-id` (UI-13). Scope bits in `src/lib/auth.ts` (viewer 0x01, trader 0x0B, admin 0x0F, ADMIN 0x04).
- SSO: `src/lib/{oidcConfig,oidcClient,oidcIssuer,ssoTxn,ssoErrors,ssoErrorCodes,ssoRefusals,ssoLogout,sameOrigin,
  safeRedirect,oauthCallback}.ts` on `openid-client` 6.8.9.
- Telemetry: `src/instrumentation.ts` → `src/telemetry.ts`; `withBffMetrics`; metrics `http.server.duration`,
  `ui.bff.requests`, `ui.auth.events`.

**Client.** React Query v5 (`useQuery`, staleTime 5 s, retry 1), `@normy/react-query` for `order:<id>` and
`strategy:<id>`, one mutation-error banner (UI-9), `useReconnectingStream` for `StreamAlerts` and
`StreamOrderUpdates`, polling from 4 s to 300 s. `zustand`, `@connectrpc/connect-query` and
`@tanstack/react-virtual` are dependencies that nothing imports.

**Components.** 32 shadcn primitives in `components/ui/`, `shared/` (PlatformHeader 363, AlertStream 231, navGroups
109), `trader/`, `insights/`, `auth/`, `copilot/`, `mobile/`. Third parties: `lightweight-charts` 5.2.1
(`hooks/useCandlestickChart.ts`, `trader/IndicatorPanels.tsx`), `recharts` (five consumers), Monaco
(`insights/FormulaEditor`, hard-coded `vs-dark`), `@tanstack/react-table` (`ui/data-table.tsx`, 20 consumers),
Base UI combobox (four consumers), react-hook-form + zod in two files only.

**Styling.** `src/app/globals.css` (`@theme inline`), `src/styles/themes/{staging,production}.css` (one dark
`:root` each), `checkThemeBundle.cjs` chained into `pnpm build`, `UI_THEME` → webpack alias `@theme-tokens`.
Roles beyond the base set: `buy`, `sell`, `paper`, `warning`, `chart-1..5`, `chart-grid`, `series-1..12`,
`sidebar-*`. `resolveChartColor` paints a token on a 1×1 canvas and reads it once at chart creation.

**Tests.** `e2e/global-setup.ts` starts real gRPC mock backends over mTLS (`e2e/mock-backend.ts`, 1,805 lines) and a
stub IdP; 57 spec files also intercept the Connect-JSON URLs with `page.route`. `e2e/helpers/auth.ts` signs a JWT
cookie; fixtures in `e2e/fixtures/` + `INVENTORY.md` (C-12).

**Outside the service.**
- CI (`.github/workflows/ci.yml`): filter `xstockstrat-ui`, filter `ui-theme` (lists UI file paths), jobs
  `node-lint`, `node-test`, `e2e-build`, `frontend-e2e`, `frontend-e2e-production`, `ui-prod-image-build` (copies
  `.next/static/css`). `docker-build.yml` input `ui_theme`; `scripts/ui-theme-label.sh` gate in four deploy
  workflows.
- Deploy: `docker-compose.yml` (port 3000), `deploy/homelab/compose.yml` (320 MB limit, `HOSTNAME=0.0.0.0`,
  asserted by `render-assert.jq`), `.do/app.yaml`, `.do/app.dev.yaml`, `Dockerfile.e2e`.
- Guards: `scripts/check-config-wiring.mjs` (scans `.ts/.tsx` only) + `scripts/config-wiring.json` (names UI
  files); `packages/otel/produced-signals.tsv`; `services/xstockstrat-agent/tests/test_tools_endpoint.py` (reads
  `src/lib/copilot.ts`); `UI/src/lib/dbTlsPlatformGuard.test.ts`; root `package.json` lint-staged
  (`ts,tsx,css,json`); `.husky/pre-commit` (UI lint + jscpd threshold 0); `.jscpd.json`; `UI/.eslintrc.json`
  (bans raw `x-user-id`, `x-access-scope`, `x-trace-id`, `0x04`).
- Docs: root `CLAUDE.md`, `UI/CLAUDE.md`, `UI/docs/*`, `docs/patterns/{nextjs-frontends,frontend-auth,
  ui-ux-governance,docker-build,ci-overview,observability,client-api-pattern,dry-guard-rail,test-data-inventory}.md`,
  `docs/sdd/constitution.md` C-10/C-12/C-13/C-17.

**The kit (v1.7.0 + PR #128).**
- `@hom3lab/tenant-kit-ui`: Svelte 5 components that take plain props (no kit protobuf outside `/offline`);
  `AppShell` with `NavEntry` (now with `group`), `Page.Root` (`list`, `form`, now `fluid` with `Page.Grid`),
  `Chart` (lightweight-charts 5.2.1), `Table`, `RowList`, `Card`, `Collapsible`, `Tabs`, `Sheet`, `FormSheet`,
  `DrawerHost`/`drawerRoutes`, `Dialog`, `AlertDialog`, `Toaster`, `Field`, `Input`, `NativeSelect`, `Textarea`,
  `Checkbox`, `Switch`, `RadioGroup`, `Toggle`, `ToggleGroup`, `Progress`, `Badge` (no status colour), `Button`,
  `EmptyState`, `LoginScreen`, `ErrorScreen`, `ThemeSheet`; `palette` (22 `PALETTE_TOKENS`, 34 `FIXED_TOKENS`,
  21 `CONTRAST_PAIRS`, `contrastRatio`); `theme` (`tenantkit_theme` cookie, `THEME_RESOLVE_SCRIPT`).
- `@hom3lab/tenant-kit-server`: generic `loadEnv`, `originGuard`, `safeReturnTo`, `deviceLabel`, `toHttpError`,
  `refusalOf`; everything else (`sessionCookie`, `createApiClient`, `auth`, `sessionHandle`, `healthRoutes`,
  `createOidcFlow` login/link, `offlineRoutes`) assumes the kit's Go API and its 43-character opaque session token.
- Needs SvelteKit 3, Svelte ≥ 5.57, Tailwind 4, Node ≥ 24. `/login` is hard-coded as the sign-in path in the
  kit's failure patterns.
- A tenant may define hue tokens of its own beside the palette (PALETTE §2, COMPONENTS §11); overriding a fixed
  token fails the kit's palette check. No kit check reads a tenant's own components.

## Patterns to REUSE

- `bffShared.ts` `createDispatch`/`forward`/`forwardAdmin` and the three `*Bff.ts` routers, unchanged in logic:
  they already speak `Request`/`Response`, which is SvelteKit's `+server.ts` contract.
- `connectClients.ts`, `deadlines.ts`, `auth.ts`, all SSO modules, `dbTls.ts`, `telemetry.ts`, `bffMetrics.ts`:
  framework-neutral TypeScript with existing Vitest coverage (the 102 test files are mostly these).
- `e2e/mock-backend.ts`, `e2e/global-setup.ts`, `e2e/fixtures/*`, `e2e/helpers/auth.ts`: backends are mocked at
  the gRPC layer, so they serve a SvelteKit server unchanged.
- `indicatorChart.ts` (`toLineData`, `windowIndicatorSeries`, `seriesSlots`) maps directly onto the kit `Chart`'s
  `ChartPoint` (a point with no value is a gap).
- The kit's generated UI as the layout to copy: `vite.config.ts` (Tailwind before SvelteKit, runes, adapter-node,
  `ssr.noExternal` for the server package), `hooks.server.ts` theme handle, `layout.css`, the e2e specs
  `palette.spec.ts`, `a11y.spec.ts`, `targets.spec.ts`, `shell.spec.ts`, `theme.spec.ts`.
- Ledger insight (307): a variant switch is proven by building A → B → A in one tree; a CSS variable read from
  JavaScript is declared in a plain `:root`.

## Existing Business Rules

Durable suites read: `UI/acceptance/*.feature` (76 files, 339 scenarios) and
`docs/sdd/business-rules/platform.feature`. Classification:

- **PRESERVE** (all but the ones below): every scenario states behaviour at the URL, cookie, header, status or
  visible-text level, which FR-2 to FR-4 keep.
- **CHANGE, behaviour kept** (owner sign-off recorded in `context.md`, C-16): scenarios that name Next.js
  internals. Found by grep for `middleware.ts|NextResponse|\.next/|standalone|next\.config|next build|React|
  shadcn|PLATFORM_SUBNAV` in the suites; the exact list with before/after text is produced in the step that edits
  them and appended to `context.md`. Files known to carry them: `ui-middleware-nodejs-runtime.feature`,
  `ui-env-themed-bundles.feature`, `platform.feature` (the `.next/static/css` scenario), and to be checked:
  `fix-otel-trace-export.feature`, `opportunities-pagination-drain.feature`, `fix-dead-code-cleanup-batch.feature`.
- **CHANGE, behaviour changed** (owner decisions): `ui-env-themed-bundles.feature` scenarios that assert a single
  dark `:root` per theme and "no light mode" (now light and dark per theme); any scenario that asserts a
  status-coloured badge or a Roboto font (the kit owns badge looks and fonts).

## Dependencies

- Kit release `v1.8.0` carrying `davcs86/homelab-tenant-kit#128` (owner merges and runs the kit's release
  workflow). Until then this branch installs only against locally packed kit packages.
- `@xstockstrat/proto` workspace package (protobuf-es v2 `*_pb` modules); its module format decides how Vite
  bundles it for the server and is verified in the first step.
- Node 24 and pnpm 9.15.9 (the monorepo's workspace manager; the kit's own template uses pnpm 10, which is not a
  requirement of the packages).

## Risks / Not found

- R-1. **Size.** About 46,000 lines and 737 e2e tests are replaced in one feature. Mitigation: server code ports
  verbatim with its tests; pages port segment by segment, each with its e2e specs.
- R-2. **Kit rules that remove today's looks**: status-coloured badges (`buy`/`sell`/`paper`/`live`/`warning`/
  `info` Badge variants), `buy`/`sell` Button fills, Roboto, radius 0.45 rem, tooltips as the only carrier of a
  fact, `dark:` utilities. Each is listed as a deviation from today's UI, not from the kit.
- R-3. **Components the kit lacks**: sortable data table, type-ahead over about 10,000 symbols, range slider,
  code editor, dropdown row-action menu, accordion, breadcrumb, skeleton. Drawn from tokens in the UI, or replaced
  by a kit component (`RowList` actions, `Collapsible`, `PageHeader` back link, `Spinner`).
- R-4. **Staging `--primary`** fails the kit's text pairs in dark (2.58:1 on the page); alpha borders and inputs
  must become opaque (the kit's ratio ignores alpha).
- R-5. **Not found**: whether the DO and homelab deployments set an origin the adapter can trust (`APP_URL` exists;
  `ORIGIN` does not). The design derives one from the other.
- R-6. **Not found**: jscpd's handling of `.svelte`; verified in the tooling step.
- R-7. **Memory**: the homelab limit is 320 MB with a 192 MB heap; to be measured on the built server.

## Recommended Scope

One feature, executed in ordered steps on one branch: (1) foundation: app skeleton, palette, server code and its
tests, hooks, BFF and REST routes, shell, sign-in; (2) trader; (3) insights; (4) config-ui and accounts; (5) e2e
verification matrix; (6) Docker, CI, deploy, guards; (7) docs, constitution, durable scenarios. Depth: **full**
by the rubric (a named consumer surface plus a second affected service, and `@AC-*` rules classed CHANGE).
