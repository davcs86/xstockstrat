# Implementation Spec: ui-sveltekit-tenant-kit

**Status**: `complete`
**Created**: 2026-12-24
**Feature**: `docs/roadmap/features/391-ui-sveltekit-tenant-kit/feature.md`
**Total Steps**: 9
**Feature Branch**: `claude/admiring-hopper-6ibvyz` (harness-assigned; one PR into `main-dev`)

---

## Execution Summary

The UI is replaced in place, so the first three steps make the new application stand on its own before any
workspace page exists: toolchain, palette and guards (1), the ported server surface with its tests (2), then the
shell, sign-in, accounts, the shared UI-owned parts and the image (3). Pages follow by segment (4 to 6), each with
its e2e specs, then the verification matrix over every page (7), the workflows (8) and the documents (9). `UI/` is
`services/xstockstrat-ui/`.

## Step Dependencies

- Step 2 requires Step 1: the server modules need the SvelteKit project, its aliases and its test runner.
- Step 3 requires Step 2: the shell's layout loads the session; sign-in and accounts call the server modules.
- Steps 4, 5 and 6 require Step 3: pages use the shell, `recordForm`, `DataTable`, the query client and the streams.
- Step 7 requires Steps 4 to 6: the matrix runs over the full page list.
- Step 8 requires Step 3 (the image) and Step 7 (the e2e projects it runs).
- Step 9 requires Steps 4 to 6: durable scenarios are reworded against what was built.
- Every step depends on kit `1.8.0` (`davcs86/homelab-tenant-kit#128`). Until it is published the lockfile entry
  for the two kit packages is provisional (built from the PR's head) and is refreshed after the release.

---

### Step 1 — service: SvelteKit skeleton, palette and guards

**Status**: `done`
**Service**: `xstockstrat-ui`
**Files**:
- `UI/src/app/**`, `UI/src/components/**`, `UI/src/hooks/**`, `UI/next.config.js`, `UI/next-env.d.ts`, `UI/postcss.config.js`, `UI/components.json`, `UI/.eslintrc.json`, `UI/src/instrumentation.ts`, `UI/src/middleware.ts` — delete (each ported from git history in the step that needs it)
- `UI/package.json`, `UI/tsconfig.json`, `UI/vitest.config.ts`, `UI/.gitignore` — modify
- `UI/vite.config.ts`, `UI/svelte.config.js` (only if the Vite config cannot hold it), `UI/eslint.config.js`, `UI/src/app.html`, `UI/src/app.d.ts`, `UI/src/routes/+layout.svelte`, `UI/src/routes/layout.css` — create
- `UI/src/styles/themes/palette.mjs`, `UI/src/styles/themes/{staging,production}.css`, `UI/scripts/write-themes.mjs`, `UI/src/styles/themes/checkThemeBundle.mjs`, `UI/src/styles/themes/*.test.ts` — create or replace
- `package.json` (root: `lint-staged`, `pnpm.overrides`), `pnpm-lock.yaml`, `.jscpd.json`, `.husky/pre-commit`, `scripts/check-config-wiring.mjs`, `scripts/config-wiring.json`, `packages/otel/produced-signals.tsv` — modify

**Reviewers**: `xstockstrat-ui` service owner — trading UI correctness, environment scope, no secret values rendered; Platform Lead — toolchain and service registry consistency

**Codebase Evidence**:
- `UI/package.json` scripts `lint`, `typecheck`, `test:coverage`, `test:e2e` are the CI contract (`.github/workflows/ci.yml` jobs `node-lint`, `node-test`, `frontend-e2e`).
- `UI/next.config.js` aliases `@theme-tokens` by `UI_THEME`; `UI/src/styles/themes/checkThemeBundle.cjs` is chained into `build`.
- `scripts/check-config-wiring.mjs` matches `.ts`/`.tsx` only; `package.json` `lint-staged` matches `ts,tsx,css,json`.
- Kit templates: `go/scaffold/templates/ui/kit/ui/vite.config.ts.tmpl`, `tenant/ui/src/app.html.tmpl`, `tenant/ui/src/routes/layout.css.tmpl` in `davcs86/homelab-tenant-kit`.
- Spike (context.md): the kit packages build in a non-generated app; a Vite alias to `packages/proto/gen/ts` sources bundles the `*_pb` modules; staging → production → staging builds are correct in one tree.

**TDD**: `red-green required` — the theme tests (palette pairs, three equal dark blocks, bundle check, A → B → A build) are written first.

**Covers**: `AC-1, AC-9, AC-10, AC-11, AC-25, AC-27, AC-28`

**Instructions**:
1. Remove the Next.js application files listed above and the React, Next, shadcn, Radix, Base UI, recharts, react-table, normy, zustand, connect-query and icon-set dependencies.
2. Write `package.json` for SvelteKit 3.3.1, Svelte 5.58, Vite 8, Tailwind 4.3.5, TypeScript 6, `@hom3lab/tenant-kit-ui` and `@hom3lab/tenant-kit-server` at exactly `1.8.0`, `@tanstack/svelte-query` 6, `@connectrpc/*` 2.3.0, `@bufbuild/protobuf` 2.17.0, `lightweight-charts` 5.2.1 (peer of the kit `Chart`), `monaco-editor`, `@lucide/svelte`, keeping `jose`, `openid-client`, `pg`, `zod`, the OpenTelemetry packages and `@xstockstrat/proto`. Scripts: `dev`, `build` (Vite build then the theme check), `start` (`node build`), `lint`, `typecheck`, `test:unit`, `test:coverage`, `test:e2e`, `format`, `format:check`, `lint:dup`.
3. `vite.config.ts`: Tailwind before SvelteKit, runes on for own sources, `adapter-node`, `csrf.trustedOrigins: ['*']`, alias `@theme-tokens` to the `UI_THEME` file (unset means `staging`, any other value throws), alias `@xstockstrat/proto` to `packages/proto/gen/ts`, `ssr.noExternal` for the kit server package.
4. `palette.mjs` holds the measured values (context.md); `write-themes.mjs` writes the two CSS files with one light block and three identical dark blocks; a test fails when a written file differs from what the script would write.
5. Theme tests: all 21 kit pairs for the four palettes; hue tokens at 4.5 on page and card; both series sets at 3:1 on card and page and the feature-342 colour-vision floors; no fixed kit token declared; the bundle check as design § 5 describes; the A → B → A build.
6. Guards: `lint-staged` and jscpd take `svelte`; `check-config-wiring.mjs` scans `.svelte` and `config-wiring.json` names the new paths; the root `pnpm.overrides` pins `acorn@^8` to `8.19.0`; `produced-signals.tsv` follows the moved modules (finished in Step 2).

**Verification**:
`cd services/xstockstrat-ui && pnpm lint && pnpm typecheck && pnpm test:unit && UI_THEME=staging pnpm build && UI_THEME=production pnpm build && UI_THEME=staging pnpm build && node ../../scripts/check-config-wiring.mjs`

---

### Step 2 — service: the server surface, ported with its tests

**Status**: `done`
**Service**: `xstockstrat-ui`
**Files**:
- `UI/src/lib/server/**` — create (moved from `UI/src/lib`: auth, identity, bffShared, the three `*Bff`, connectClients, oidc*, sso*, sameOrigin, safeRedirect, oauthCallback, dbTls, telemetry, bffMetrics, serverLog, restBackendHeaders, scope) with their `*.test.ts`
- `UI/src/lib/{deadlines,headers,ssoErrorCodes,copilot}.ts` and the pure modules — keep in place
- `UI/src/hooks.server.ts`, `UI/src/hooks.server.test.ts` — create
- `UI/src/routes/{trader,insights,config-ui}/api/[...connect]/+server.ts`, `UI/src/routes/api/auth/{login,refresh,logout,me}/+server.ts`, `UI/src/routes/api/auth/sso/{start,callback}/+server.ts`, `UI/src/routes/accounts/api/{profile,authorized-apps,mcp-tools,agent-health,sso,sso/link,sso/confirm,health}/+server.ts`, `UI/src/routes/trader/api/ledger/export/+server.ts`, `UI/src/routes/config-ui/api/audit/+server.ts`, `UI/src/routes/api/oauth/{authorization-server,protected-resource}/+server.ts`, `UI/src/routes/.well-known/**/+server.ts`, `UI/src/routes/{manifest.webmanifest,sw.js}/+server.ts`, the health routes, `UI/src/routes/login/+server.ts`, `UI/src/routes/logout/+server.ts`, `UI/src/routes/+server.ts` (`/` → `/trader`) — create
- `services/xstockstrat-agent/tests/test_tools_endpoint.py`, `packages/otel/produced-signals.tsv`, `UI/src/lib/server/dbTlsPlatformGuard.test.ts` and the four Node services' `dbTls.ts` comments that point at it — modify where a path they name moved

**Reviewers**: `xstockstrat-ui` service owner — Connect-RPC call safety, config mutation safety; Security — session cookies, refresh, SSO/OIDC, identity-header stripping, scope gates

**Codebase Evidence**:
- `UI/src/middleware.ts` (flow, `PUBLIC_HEALTH_PATHS`, `SSO_PUBLIC_PATHS`, `COOKIE_GATED_PATHS`, `forward`); `UI/src/lib/bffShared.ts:42` reads the `cookie` header; `createDispatch` takes a `Request`.
- Only `auth.ts`, `restBackendHeaders.ts`, `ssoErrors.ts`, `ssoTxn.ts` import `next/*` under `src/lib`.
- `UI/src/lib/bffMetrics.ts:105-114` (`withBffMetrics` records a returned `Response`'s status).
- SvelteKit 3.3.1 `runtime/server/respond.js:456-464, 502-512, 521` (thrown redirects carry cookie changes; a replaced `event.request` reaches handlers).

**TDD**: `red-green required` — each module's test file is moved first and shown failing on the missing module; `hooks.server.test.ts` is written from `middleware.test.ts`'s cases with 303 in place of 307.

**Covers**: `AC-3, AC-4, AC-5, AC-6, AC-7, AC-8, AC-23`

**Instructions**: follow design § 2 and § 4.2: cookie adapter; session handle with the two-target thrown redirect, the request rewrite and `no-store` on HTML; origin handle in `'if_present'` mode; telemetry `init` with `import`; each route file calls the ported handler function with the web `Request`; `withBffMetrics` wraps `Response`-returning inner functions.

**Verification**:
`cd services/xstockstrat-ui && pnpm lint && pnpm typecheck && pnpm test:coverage`

---

### Step 3 — service: shell, sign-in, accounts, shared parts and the image

**Status**: `done`
**Service**: `xstockstrat-ui`
**Files**:
- `UI/src/routes/(app)/+layout.svelte`, `+layout.server.ts`, `UI/src/lib/nav.ts`, `UI/src/routes/(app)/(workspace)/+layout.svelte`, `UI/src/routes/auth/login/**`, `UI/src/routes/auth/oauth-login/**`, `UI/src/routes/+error.svelte`, `UI/src/error.html`, `UI/src/routes/(app)/accounts/**` — create
- `UI/src/lib/components/**` (UI-owned: `DataTable`, `Breadcrumb`, `Skeleton`, `SymbolInput`, `RangeInput`, `AlertBell`, `CopilotRail`, `AccountSelector`, `EnumBadge`), `UI/src/lib/client/**` (`queryClient`, `recordForm`, `stream.svelte.ts`, `browserClients`, `authRedirect`, `accountState.svelte.ts`) — create, each with its test where it holds logic
- `UI/e2e/**` — replace the specs of removed pages; keep `mock-backend.ts`, `global-setup.ts`, `fixtures/`, `helpers/auth.ts`; add `palette`, `a11y`, `targets`, `shell`, `theme`, `nojs`, `auth`, `accounts` specs and the mock's refused-password, refused-refresh and refresh-counter switches
- `UI/playwright.config.ts`, `UI/Dockerfile`, `Dockerfile.e2e`, `UI/static/**` (moved from `public/`) — modify

**Reviewers**: `xstockstrat-ui` service owner; Security — sign-in, sign-out, SSO pages

**Codebase Evidence**:
- `UI/src/components/shared/navGroups.tsx` (groups, labels, `adminOnly`, home `/insights/opportunities`); `PlatformHeader.tsx`, `AlertStream.tsx`, `copilot/CopilotRail.tsx`, `trader/AccountSelector.tsx`.
- `UI/src/components/auth/AuthForm.tsx`, `SsoSignInForm.tsx`, `OAuthLoginForm.tsx`; `UI/src/app/accounts/**`.
- Kit: `AppShell`, `LoginScreen` (`usernameLabel`, `options`, `ssoOptions`), `ErrorScreen`, `Menu`, `openDrawer`, `FormSheet`, `stillAt`, `failedSave`.

**TDD**: `red-green required` — each page's `@AC-*` spec is written first.

**Covers**: `AC-12, AC-14, AC-15, AC-17, AC-21, AC-22, AC-24, AC-30, AC-31`

**Instructions**: design § 3, § 3.1, § 4, § 4.2, § 6, § 7 and § 8 (image: Node 24, non-root, `HOST`, `PORT`, `NODE_ENV`, `ORIGIN` from a valid `APP_URL`, `BODY_SIZE_LIMIT`, `SHUTDOWN_TIMEOUT`, the theme label). The smoke test starts the image against the e2e mocks, requests `/insights/api/health` and `/auth/login`, asserts the "tracing enabled" line with `OTEL_ENABLED=true`, and records resident memory in context.md.

**Verification**:
`cd services/xstockstrat-ui && pnpm lint && pnpm typecheck && pnpm test:coverage && pnpm build && pnpm test:e2e` and `docker build --build-arg UI_THEME=production -f services/xstockstrat-ui/Dockerfile .` with the smoke test.

---

### Step 4 — service: trader pages

**Status**: `done`
**Service**: `xstockstrat-ui`
**Files**:
- `UI/src/routes/(app)/(workspace)/trader/**` (`+page.svelte` for `/trader`, `orders`, `orders/new`, `orders/[id]`, `orders/[id]/edit`, `orders/[id]/fill`, `positions`, `positions/[symbol]`, `portfolio`, `accounts`, `accounts/new`, `accounts/[id]/edit`), `UI/src/lib/components/trader/**`, `UI/e2e/trader/**` — create

**Reviewers**: `xstockstrat-ui` service owner — trading UI correctness

**Codebase Evidence**: `UI/src/app/trader/**`, `UI/src/components/trader/**` (`OrderForm.tsx:86-153`, `OrdersTable.tsx`, `accountShared.tsx`, `IndicatorPanels.tsx`), `UI/src/lib/indicatorChart.ts`, `UI/acceptance/*.feature` scenarios that name trader pages.

**TDD**: `red-green required`

**Covers**: `AC-2, AC-13, AC-16, AC-19, AC-20, AC-32`

**Instructions**: design § 4 (the two tickets and `from=symbol`), § 4.1 widths, § 4.2 (rows that act in place, chart series names), § 6. Before each page, read its old spec file and its durable scenarios; carry every behaviour into the new spec or list it in context.md as dropped.

**Verification**:
`cd services/xstockstrat-ui && pnpm lint && pnpm typecheck && pnpm test:coverage && pnpm test:e2e -- e2e/trader`

---

### Step 5 — service: insights pages

**Status**: `done`
**Service**: `xstockstrat-ui`
**Files**:
- `UI/src/routes/(app)/(workspace)/insights/**` (all 18 insights pages and their form pages), `UI/src/lib/components/insights/**`, `UI/e2e/insights/**` — create

**Reviewers**: `xstockstrat-ui` service owner — analytics display accuracy

**Codebase Evidence**: `UI/src/app/insights/**`, `UI/src/components/insights/**` (`StrategyWizard.tsx`, `FormulaWorkspace.tsx`, `EquityCurveChart.tsx`, `FormulaRunResult.tsx:20`), their durable scenarios.

**TDD**: `red-green required`

**Covers**: `AC-2, AC-18`

**Instructions**: as Step 4; `FormulaRunResult` is UI-owned SVG; Monaco loads in the browser and follows the theme.

**Verification**:
`cd services/xstockstrat-ui && pnpm lint && pnpm typecheck && pnpm test:coverage && pnpm test:e2e -- e2e/insights`

---

### Step 6 — service: config-ui pages

**Status**: `done`
**Service**: `xstockstrat-ui`
**Files**:
- `UI/src/routes/(app)/(workspace)/config-ui/**`, `UI/src/lib/components/config-ui/**`, `UI/e2e/config-ui/**` — create

**Reviewers**: `xstockstrat-ui` service owner — config mutation safety, environment scope, no secret values rendered; Security — user administration

**Codebase Evidence**: `UI/src/app/config-ui/**` (`NamespaceEditor.tsx:293-304`, `ConfigNamespaceView.tsx:36-39`, `scope.ts`, `users/page.tsx:293,323`, `templates/page.tsx:445`).

**TDD**: `red-green required`

**Covers**: `AC-2`

**Instructions**: as Step 4; the config-value edit address carries `env` and `user` (design § 4.2).

**Verification**:
`cd services/xstockstrat-ui && pnpm lint && pnpm typecheck && pnpm test:coverage && pnpm test:e2e -- e2e/config-ui`

---

### Step 7 — test: the verification matrix over every page

**Status**: `done`
**Service**: `xstockstrat-ui`
**Files**:
- `UI/e2e/pages.ts` (the page list with fixtures), `UI/e2e/a11y.spec.ts`, `UI/e2e/targets.spec.ts`, `UI/e2e/nav.spec.ts` — modify

**Reviewers**: `xstockstrat-ui` service owner

**Codebase Evidence**: kit templates `e2e/a11y.spec.ts.tmpl`, `targets.spec.ts.tmpl`, `views.ts.tmpl`; `UI/src/lib/nav.ts`.

**TDD**: `red-green required`

**Covers**: `AC-2, AC-26`

**Instructions**: the page list holds all 41 pages and every form page; the matrix runs on each in light and dark at 390, 980 and 1280 px; the nav-reachability test asserts every non-form page is reachable from `nav.ts` (C-10).

**Verification**:
`cd services/xstockstrat-ui && pnpm test:e2e`

---

### Step 8 — service: CI and deploy workflows

**Status**: `done`
**Service**: `xstockstrat-ui`
**Files**:
- `.github/workflows/ci.yml` (`ui-theme` filter paths, `ui-prod-image-build` CSS path, Node and pnpm steps for the UI jobs), `.github/workflows/docker-build.yml`, `docker-compose.yml`, `deploy/homelab/compose.yml`, `.do/app.yaml`, `.do/app.dev.yaml`, `scripts/ui-theme-label.sh`, `scripts/run-e2e.py`, `.claude/hooks/session-start.sh` — modify where they name a Next.js path or command

**Reviewers**: Platform Lead — CI job contract, deploy specs

**Codebase Evidence**: recon § Outside the service.

**TDD**: `N/A (workflow and deploy configuration)`

**Covers**: `—`

**Instructions**: keep every job name and the `ci-gate` contract; no deployment spec gains a variable.

**Verification**:
`python3 -m pytest scripts -q -k "ui or theme or homelab"`, `bash scripts/homelab-render.test.sh`, and `actionlint` on the changed workflows where available.

---

### Step 9 — docs: documents, constitution and durable scenarios

**Status**: `done`
**Service**: `docs/`
**Files**:
- `CLAUDE.md`, `UI/CLAUDE.md`, `UI/docs/**`, `docs/patterns/{nextjs-frontends,frontend-auth,ui-ux-governance,docker-build,ci-overview,observability,client-api-pattern,dry-guard-rail,test-data-inventory}.md`, `docs/sdd/constitution.md` (C-10, C-12, C-13, C-17), `UI/docs/context-constitution.md` (UI-2, 5, 9, 10, 11, 13), `.claude/context-map.yaml` — modify
- `UI/acceptance/*.feature`, `docs/sdd/business-rules/platform.feature` — modify only the scenarios listed in design § Business Rules Touched, each before/after recorded in context.md

**Reviewers**: none

**Codebase Evidence**: design § Business Rules Touched; recon § Outside the service (Docs).

**TDD**: `N/A (documents)`

**Covers**: `AC-29`

**Instructions**: describe the new application; mark Next.js-era notes as superseded by feature 391 rather than deleting history that other documents cite.

**Verification**:
`grep -rn "Next.js\|next.config\|NextResponse\|\.next/\|shadcn" CLAUDE.md services/xstockstrat-ui/CLAUDE.md docs/patterns services/xstockstrat-ui/acceptance docs/sdd/business-rules | grep -v "superseded by feature 391\|removed"` prints nothing.

---

## Deviation Log

- **Steps 1 and 2 landed as one commit.** With React removed, the moved server modules could not type-check until
  they were ported, so Step 1's own verification could not pass alone. Verified together.
- **No entrypoint sets `ORIGIN`.** No handler builds an absolute URL from the request (redirects are relative;
  SSO and sign-out use `APP_URL`), and SvelteKit's own origin check is off, so the adapter's origin is never read.
  The image sets `HOST`, `PORT`, `NODE_ENV`, `SHUTDOWN_TIMEOUT` and `BODY_SIZE_LIMIT` (4M) only.
- **Telemetry keeps `require`, through `createRequire`.** A static `import` would load the OpenTelemetry packages
  outside the `try` that keeps a broken one from stopping the server. The export tests run against it.
- **Theme tooling stays CommonJS** (`palette.cjs`, `writeThemes.cjs`, `checkThemeBundle.cjs`, `uiTheme.cjs`), not
  `.mjs` under `scripts/`: CI runs the bundle check on a host with no install, as before.
- **`@bufbuild/protobuf` is pinned to 2.12.0**, the version the proto package resolves, not the kit's 2.17.0: two
  copies made the generated descriptors and the Connect clients disagree on types. `@connectrpc/*` is 2.3.0.
- **`@tanstack/query-core`** is a direct dependency: the pure modules (`queryClient`, `alertShared`) import the
  framework-free core, so their tests need no Svelte compiler.
- **ESLint does not lint `e2e/`**, as before this feature (`next lint` never did). It is type-checked and formatted.
- **The image could not be built in the authoring session** (no Docker daemon). The built server was run directly
  instead; AC-24 is left to CI.
- **`AGENT_PUBLIC_URL` and `VAPID_PUBLIC_KEY` are given by the `/accounts` layout,** not the signed-in layout: only
  account pages read them, so no other page's data carries them.
- **Old page specs were removed with the pages and come back rewritten with each page,** so `pnpm test:e2e` always
  runs only what exists. `e2e/theme/` (aria snapshots of the Next.js shell) is replaced by the kit's `palette` and
  `theme` specs, which also assert the served values against the build theme's own file.
- **`recordForm` takes a function** (`recordForm(() => ({…}))`), so its options follow the page's data.
- **AC-12's "Change theme" step runs on a signed-in page:** the kit's sign-in screen has no theme control; the
  first-paint part runs on `/auth/login` as written.
- **Sign-in's return path keeps today's allow-list** (`/trader`, `/insights`, `/config-ui`): `/accounts/…` still
  returns to `/trader` after sign-in, as before this feature.
- **Steps 3 to 6 were executed in parallel worktrees**, one per segment, against one written brief, after the shell,
  the shared parts, every data hook and the orders pages (the reference) were in. Each branch was merged only after
  its own type check, lint, unit and browser runs; the whole suite and the three sweeps then ran on the merged tree.
- **Every spec's `test` comes from `e2e/helpers/test.ts`**, whose `page.goto` waits for the root layout's
  `data-hydrated` mark. Three specs failed in the first full run for acting on a server-drawn page before its
  scripts ran.
- **The authorized-apps list has a "Disconnect" button per row, not a row menu** (the page works without JavaScript,
  and the kit shows a single action as a button). Durable `fix-row-menu-stays-open`'s rows for it wait on the owner.
- **Trade markers are rows of a table under the equity curve**, not dots on it: the kit's `Chart` has no markers.
- **The symbol page's signal derivation is `SignalTicket.svelte`**, mounted by the ticket page for `from=symbol`, so a
  plain ticket never reads the opportunity queue.
- **`scripts/config-wiring.json`'s `credsFromWatch` entry is removed**, not re-pointed: the new accounts code has no
  dynamic config read for it to describe.
- **Not verified in the authoring session:** both image builds (no Docker daemon), `scripts/ui-theme-label.test.sh`
  (needs `yq`), Firefox. Left to CI.
