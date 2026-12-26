# Context: ui-sveltekit-tenant-kit

**Feature**: `docs/roadmap/features/391-ui-sveltekit-tenant-kit/feature.md`
**Product Spec**: `docs/roadmap/features/391-ui-sveltekit-tenant-kit/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/391-ui-sveltekit-tenant-kit/implementation-spec.md`

---

## Owner decisions (2026-12-24, asked and answered in the authoring session)

1. Scope: full rewrite of `xstockstrat-ui` to SvelteKit on the tenant kit (not tokens only).
2. Light mode: add a light palette for both build themes.
3. Workspace pages (trader, insights, config-ui) need JavaScript; sign-in, account and error pages work without it.
4. Dense pages are fluid; the fluid layout is added to the kit too; cards are used strictly.
5. Navigation keeps its five groups; groups are added to the kit shell.
6. Charts stay on lightweight-charts 5, brought into the kit as `Chart`.
7. Feature number reserved by the allocator's push to `sdd/feature-cursor` (explicitly permitted).
8. **C-16 sign-off**: durable acceptance scenarios that name Next.js internals may be reworded to their SvelteKit
   equivalents with every asserted behaviour kept; each is listed here with before and after when changed.

Decisions 4 to 6 landed in the kit as `davcs86/homelab-tenant-kit#128` (targets kit v1.8.0).

## Session 2026-12-24 — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from the owner's request.
- Mandatory-entry override: none. The SDD pipeline runs for this feature on the harness branch
  `claude/admiring-hopper-6ibvyz` instead of `feature/<slug>`, because the session may push only there.

## Session 2026-12-24 — design inputs measured

- **Palette** (scratch script against the kit's `CONTRAST_PAIRS`, WCAG 2 ratio, alpha ignored as the kit does): all
  four palettes (staging and production, light and dark) pass all 21 pairs. Tightest: staging dark `--input` on
  `--background` 3.28 (min 3); production dark `--primary` on `--card` 4.86 (min 4.5). Today's staging `--primary`
  (2.58 on the page) is the one value that could not be kept as the dark accent; today's `--sidebar-primary`
  emerald takes its place, and the old value stays as the light `--primary` and the dark `--toast-link`.
- **Hue tokens**: `--buy`, `--sell`, `--paper`, `--warning` pass 4.5 on page and card in all four (dark values are
  today's; light values are new).
- **Series, light set**: 12 colours on the 15-step sRGB grid, worst margin 1.86 times the feature-342 floors
  (search over 2,408 candidates with 3.15:1 or more on the three light surfaces).
- **Spike** (throwaway SvelteKit app outside the repository, kit packages packed from kit PR #128 as 1.8.0):
  1. the kit packages install and build in a SvelteKit app that `tenantkit` did not generate;
  2. `@xstockstrat/proto` is CommonJS in `dist/`; a Vite alias to its TypeScript sources bundles the `*_pb`
     modules for the server and the browser (design O-4 closed);
  3. a Connect router answers from a `+server.ts` through `universalServerRequestFromFetch`;
  4. staging → production → staging builds in one tree each emit only the selected theme's `--primary`, after the
     kit's defaults; `UI_THEME=blue` fails the build. Values are minified (`oklch(45% .17 262)`), so the ported
     theme check compares parsed colours, never text.

## Session 2026-12-24 — adversarial round 1 and owner answers

- Round 1 (design-adversary): 5 blockers, 9 majors, 2 minors; none a Floor breach. Resolutions in `debate.md`;
  `design.md`, `product-spec.md` FR-2 and `acceptance.feature` AC-3, 6, 7, 9, 12, 14, 21 revised (IDs unchanged).
  `/auth/login` stays the sign-in address.
- Owner decisions, continued:
  9. Status cues keep their colours: tone variants are added to the kit's `Badge`.
  10. Row action menus stay: a `Menu` component is added to the kit.
  11. "Remember me" stays: `LoginScreen` gains an optional `options` snippet in the kit.
  12. Design gate: not yet approved. The owner asked for one more adversarial round first.

## Session 2026-12-24 — adversarial round 2

- Round 2 (design-adversary, as the owner asked): not clear. 2 blockers, 7 majors, 2 minors; none a Floor breach;
  O-5, O-7 and O-10 reopened. Resolutions in `debate.md` § Round 2. Verified by the adversary against
  `@sveltejs/kit` 3.3.1 source: replacing `event.request` in a handle reaches handlers; `event.cookies` changes
  reach the client only through `resolve` or a thrown redirect.
- `design.md` gained § 3.1 (shell contents), the `recordForm` contract, the two-target sign-in redirect, `/logout`,
  the e2e and coverage contracts; `acceptance.feature` gained AC-30, AC-31, AC-32 and corrected AC-2, AC-10, AC-20.
- Kit PR #128 now also carries `Badge` tone, `Menu`, and `LoginScreen` `options` and `ssoOptions`.
- Design gate still open: the completed list of durable scenarios that change is in `design.md` § Business Rules
  Touched and awaits the owner.

## Owner answers, 2026-12-24 (after round 2)

13. **C-16 sign-off** on all four groups of durable scenarios that change (`design.md` § Business Rules Touched):
    the palette and `--chart-*` scenarios; motion, tooltips and the native symbol type-ahead; the kit's
    "Sign in with single sign-on" wording and Sign out in the navigation; the wording-only suites. Each scenario's
    before and after text is appended here when it is edited.
14. Design gate: a third adversarial round first.

## Session 2026-12-24 — adversarial round 3 and owner answers

- Round 3: no blocker; 4 majors, 10 minors; resolved in `debate.md` § Round 3.
- Owner decisions, continued:
  15. The order ticket follows the kit: it opens in a sheet from a "Place order" button. This signs off the
      rewording of `wire-signal-confidence-to-position-sizing` @AC-1, 5, 6, 7, `fix-insights-offline-ticket` @AC-1
      and `opportunity-live-market-enrichment` @AC-9 (C-16).
  16. The sign-in field keeps the word "Email": `LoginScreen` gains `usernameLabel` in the kit.
  17. Design gate: a fourth adversarial round first.
- Kit PR #128 gained `openDrawer` (a sheet from a menu action) for T-3.

## Session 2026-12-24 — adversarial round 4

- Round 4: no blocker; 2 majors (text fixes), 6 minors; resolved in `debate.md` § Round 4. Blockers per round:
  5, 2, 0, 0. Majors: 9, 7, 4, 2.
- New open risks O-6 (one cut-over) and O-7 (UI changes on `main-dev` during the rewrite must be ported by hand).
- Owner decisions, continued:
  18. UI changes on `main-dev` are frozen until this branch merges; `main-dev` is checked before the PR.
  19. Design gate: a fifth adversarial round first.

## Session 2026-12-24 — adversarial round 5

- Round 5 (completeness audit): clear to approve; 12 minors, applied. Recon's test count corrected: 108 Vitest
  files, of which about 45 need rework.

## Design gate closed, 2026-12-24

20. **The owner approved the design** after round 5 returned clear (P-04). Status `draft` → `design-approved`.
    The product-spec AI review step was folded into the five adversarial rounds, which read the spec and the
    scenarios each time; no separate `/sdd-review product-spec` run exists.

## Session 2026-12-24 — execute, steps 1 and 2

- Removed the Next.js application (`src/app`, `src/components`, `src/hooks`, `src/context`, Next config). Route
  handlers moved to `src/routes/**/+server.ts`; server-only modules to `src/lib/server/`.
- New: `src/lib/server/http.ts` (request cookies, `Reply`), `sessionHandle.ts` (the former middleware as a
  SvelteKit handle with a pure `decideSession`), `src/hooks.server.ts` (form-origin check, session gate, theme and
  `no-store`), `/login`, `/logout`, `/` and the `.well-known` aliases.
- Palette: `src/styles/themes/palette.cjs` is the source; `pnpm themes` writes the two CSS files. The bundle check
  is block-aware (light and the kit's three dark blocks).
- Evidence, all from this session: `pnpm typecheck` 0 errors; `pnpm lint` 0 errors; `pnpm test:coverage` 90 files,
  1,043 passed, 2 skipped (skips predate the feature), 93 % lines over `src/lib`; `scripts/config-wiring.test.mjs`
  76 passed (the new `.svelte` case fails without the script change); builds staging → production → staging in
  one tree each pass `checkThemeBundle`; `UI_THEME=blue` fails the build.
- Built server run directly (`node build`): health 200; `/` and a page without a session answer 303 to
  `/auth/login?redirect=…`; `/login?redirect=…` answers 303 to `/auth/login?redirect=…`; manifest serves
  `#0c0a09` with `no-cache`; `.well-known` alias 200. Resident memory at idle: 95 MB (homelab limit 320 MB).
- Not yet true on this branch: every page (the shell and all 41 pages come in steps 3 to 6), the Playwright
  suite (old specs are still in `e2e/` and cannot run until their pages exist), the image build.
- Carry forward: `scripts/config-wiring.json` still names two deleted UI files
  (`components/trader/accountShared.tsx:credsFromWatch`, `app/trader/positions/page.tsx:resp.values`); re-point
  them when those are ported in step 4. `docs/patterns/dry-guard-rail.md` and `database.md` name the old
  `src/lib/dbTls.ts` path (step 9).

## Session 2026-12-24 — execute, steps 3 to 9 under way

- Kit PR #128 (v1.8.0) is green on every check (54 of 54, CI Gate included) and waits for the owner's merge and
  release. Until `1.8.0` is published `pnpm install` cannot resolve the two kit packages, so this branch's Node
  jobs fail at install; the lockfile holds the hashes of a locally packed 1.8.0 and must be refreshed after.
- PR into `main-dev` is open (#1693) so the branch is not only in a container; it says it is in progress.
- Step 3 so far: the signed-in shell (`src/routes/(app)/+layout.svelte`, `src/lib/nav.ts`), sign-in,
  `/accounts/profile` (server load, form action through `restCall`), the Playwright harness on the built server
  (projects `chromium`, `no-js`, `chromium-sso`), shared parts (`DataTable`, `RowMenu`, `FilterToolbar`,
  `Breadcrumb`, `Skeleton`, `StatTile`, `EnumBadge`, `ConditionChip`, `SuggestInput`, the status badges),
  `recordForm`, `reconnectingStream`, `accountState`, the Connect-to-`SaveFailure` mapping, and every data hook as a
  `use*` module under `src/lib/client/`.
- Step 4, reference pages: `/trader/orders`, the ticket `/trader/orders/new`, `…/[id]/edit`, `…/[id]/confirm`.
- Step 7 early: `e2e/{nav-reachability,a11y,targets}.spec.ts`; their first run on the pages that existed found the
  alert bell's accessible name hiding its visible count and table targets under 44 px wide, both fixed.
- Step 8: `Dockerfile.e2e`, the production image's `BODY_SIZE_LIMIT`, the `ui-theme` CI filter, the production
  image's CSS path and the production-theme e2e job follow the SvelteKit build.
- Measured in this session: a signed-in workspace page is rendered by the server in 33 to 141 ms with every
  backend unreachable and no backend call logged, so nothing is fetched on the server for it (design §3).
- The remaining pages are ported in parallel worktrees, one per segment, against one written brief; each is merged
  here only after its own type check, lint, unit and browser runs, and the three sweeps then run over everything.
- `main-dev` checked at this point: one commit since the branch point, no file under `services/xstockstrat-ui`.

## Durable scenarios reworded (C-16)

Every durable scenario line changed for this feature, under the owner's sign-offs above (decisions 8, 13 and
15) and `design.md` § Business Rules Touched. One row per scenario; a cell holds each changed line whole,
without its indentation, and a `|` of an Examples row is written `\|`. No tag line, scenario order, file
header or provenance comment changed. The per-feature source copies under `docs/roadmap/features/` are not
touched.

- The "Sign in with single sign-on" wording is applied to every `authelia-sso` (feature 345) line that names the
  button: the UI suite, the identity suite, and the one scenario promoted to `platform.feature`.
- No colour or ratio is new: the dark `--background` values are asserted by `src/styles/themes/themes.test.ts`,
  the dark hue values and the two production ratios are unchanged (18.07 and 5.46, recomputed from `palette.cjs`),
  and where a pinned value changed the scenario now states the rule `checkThemeBundle.test.ts` (check a) and
  `themes.test.ts` assert.

| Suite file | Tag | Before | After |
|---|---|---|---|
| `services/xstockstrat-ui/acceptance/ui-middleware-nodejs-runtime.feature` | @AC-1 @feature-128 | `` Given src/middleware.ts exports its config object ``<br>`` When the exported config is inspected ``<br>`` Then config.runtime equals "nodejs" ``<br>`` And the exported config still declares its route matcher `` | `` Given src/hooks.server.ts exports its handle ``<br>`` When the exported handle is inspected ``<br>`` Then it runs sessionHandle from src/lib/server/sessionHandle.ts, on the Node.js server that "@sveltejs/adapter-node" builds ``<br>`` And sessionHandle still declares the paths it leaves alone (isPublicPath) `` |
| `services/xstockstrat-ui/acceptance/ui-middleware-nodejs-runtime.feature` | @AC-2 @feature-128 | `` When middleware.ts runs ``<br>`` Then it calls refreshSession() from src/lib/identity.ts with the value of the "refresh_token" cookie `` | `` When sessionHandle runs ``<br>`` Then it calls refreshSession() from src/lib/server/identity.ts with the value of the "refresh_token" cookie `` |
| `services/xstockstrat-ui/acceptance/ui-middleware-nodejs-runtime.feature` | @AC-3 @feature-128 | `` When the middleware returns its NextResponse `` | `` When the session handle resolves the response `` |
| `services/xstockstrat-ui/acceptance/ui-middleware-nodejs-runtime.feature` | @AC-4 @feature-128 | `` When middleware.ts runs and refreshSession() rejects `` | `` When sessionHandle runs and refreshSession() rejects `` |
| `services/xstockstrat-ui/acceptance/ui-middleware-nodejs-runtime.feature` | @AC-5 @feature-128 | `` When src/lib/auth.ts and src/middleware.ts are inspected ``<br>`` Then buildInternalRefreshUrl no longer exists in src/lib/auth.ts ``<br>`` And no fetch() to /api/auth/refresh remains in src/middleware.ts ``<br>`` And the middleware matcher still excludes the "api/auth/refresh" path (the route retains a live caller in src/lib/authRedirect.ts) `` | `` When src/lib/server/auth.ts and src/lib/server/sessionHandle.ts are inspected ``<br>`` Then buildInternalRefreshUrl no longer exists in src/lib/server/auth.ts ``<br>`` And no fetch() to /api/auth/refresh remains in src/lib/server/sessionHandle.ts ``<br>`` And the session handle's public paths (PUBLIC_PREFIXES) still include "api/auth/refresh" (the route retains a live caller in src/lib/authRedirect.ts) `` |
| `services/xstockstrat-ui/acceptance/ui-middleware-nodejs-runtime.feature` | @AC-6 @feature-128 | `` Scenario: Node.js-runtime middleware imports connect-node-backed code and the standalone build succeeds ``<br>`` Given src/middleware.ts imports src/lib/identity.ts, which transitively imports "@connectrpc/connect-node" ``<br>`` When the app is built with next config output "standalone" and packaged in the Docker image ``<br>`` Then the build completes with no Edge-runtime bundling error for the Node-only gRPC transport `` | `` Scenario: Node.js-runtime middleware imports connect-node-backed code and the adapter-node build succeeds ``<br>`` Given src/lib/server/sessionHandle.ts imports src/lib/server/identity.ts, which transitively imports "@connectrpc/connect-node" ``<br>`` When the app is built with "@sveltejs/adapter-node" and packaged in the Docker image ``<br>`` Then the build completes with no bundling error for the Node-only gRPC transport `` |
| `services/xstockstrat-ui/acceptance/ui-middleware-nodejs-runtime.feature` | @AC-7 @feature-128 | `` And both describe middleware.ts running in the Node.js runtime and calling refreshSession() directly `` | `` And both describe sessionHandle.ts running in the Node.js runtime and calling refreshSession() directly `` |
| `services/xstockstrat-ui/acceptance/ui-env-themed-bundles.feature` | @AC-1 @feature-307 | `` When the emitted CSS under .next/static/css is inspected `` | `` When the emitted CSS under .svelte-kit/output/client/_app/immutable/assets is inspected `` |
| `services/xstockstrat-ui/acceptance/ui-env-themed-bundles.feature` | @AC-2 @feature-307 | `` When the emitted CSS under .next/static/css is inspected ``<br>`` Then every Nocturne :root token value from main-dev@9eaf04f globals.css:87-125 (for example --primary oklch(0.432 0.095 166.913) and --background oklch(0.147 0.004 49.25)) is present as the same color `` | `` When the emitted CSS under .svelte-kit/output/client/_app/immutable/assets is inspected ``<br>`` Then in each of the four theme blocks (light, and the three dark blocks) every token of src/styles/themes/staging.css is last declared with that file's value for the block, as the same color (for example the dark --background oklch(0.147 0.004 49.25)) `` |
| `services/xstockstrat-ui/acceptance/ui-env-themed-bundles.feature` | @AC-3 @feature-307 | `` Then the emitted CSS contains the Nocturne --primary color oklch(0.432 0.095 166.913) `` | `` Then the emitted CSS carries the staging theme's values in each of its four theme blocks (for example the dark --background oklch(0.147 0.004 49.25)) `` |
| `services/xstockstrat-ui/acceptance/ui-env-themed-bundles.feature` | @AC-5 @feature-307 | `` When the resolved --color-buy, --color-sell and --color-paper values are compared ``<br>`` Then they equal hsl(159 52% 54%), hsl(359 63% 67%) and hsl(43 41% 64%) in both bundles `` | `` When the resolved --buy, --sell and --paper values are compared, in light and in dark ``<br>`` Then in each mode they are the same color in both bundles, and in dark they equal hsl(159 52% 54%), hsl(359 63% 67%) and hsl(43 41% 64%) `` |
| `services/xstockstrat-ui/acceptance/ui-env-themed-bundles.feature` | @AC-8 @feature-307 | `` Then foreground/background and primary-foreground/primary token pairs have contrast ratio >= 4.5:1 (foreground/background 18.07:1, primary-foreground/primary 5.46:1, within ±0.05) `` | `` Then foreground/background and primary-foreground/primary token pairs have contrast ratio >= 4.5:1 (in the dark theme: foreground/background 18.07:1, primary-foreground/primary 5.46:1, within ±0.05) `` |
| `services/xstockstrat-ui/acceptance/ui-env-themed-bundles.feature` | @AC-9 @feature-307 | `` When the image's services/xstockstrat-ui/.next/static/css is inspected `` | `` When the image's /app/build/client/_app/immutable/assets is inspected `` |
| `services/xstockstrat-ui/acceptance/ui-env-themed-bundles.feature` | @AC-12 @feature-307 | `` Then the first series stroke resolves to that build's --chart-1 color ``<br>`` And no non-comment line in src/**/*.ts or src/**/*.tsx outside src/components/ui and *.test.ts matches /hsl\(\s*\d\|oklch\(\|#[0-9a-fA-F]{6}\b/ `` | `` Then the first series stroke resolves to that build's --series-1 color for the page's mode (light or dark) ``<br>`` And no non-comment line in src/**/*.ts, src/**/*.svelte or src/**/*.css outside src/styles/themes and *.test.ts matches /hsl\(\s*\d\|oklch\(\|#[0-9a-fA-F]{6}\b/ `` |
| `services/xstockstrat-ui/acceptance/ui-env-themed-bundles.feature` | @AC-17 @feature-307 | `` Scenario: Staging contrast shortfalls are recorded, not fixed ``<br>`` Then it names every staging pair below its threshold with its ratio to one decimal place, including primary as text on background (2.6:1) ``<br>`` And it states that staging values are frozen per FR-3 ``<br>`` And the set of staging pairs below threshold computed from src/styles/themes/staging.css equals the set named in §5, with no pair missing and none extra `` | `` Scenario: Staging contrast shortfalls are fixed, with none left to record ``<br>`` Then it names no staging pair below its threshold: primary as text on background (2.6:1 before) passes in light and in dark ``<br>`` And it does not state that staging values are frozen ``<br>`` And the set of staging pairs below threshold computed from src/styles/themes/staging.css, in light and in dark, equals the set named in §5: both are empty `` |
| `services/xstockstrat-ui/acceptance/chart-series-palette.feature` | @AC-1 @feature-342 | `` And the staging values of "--chart-1" through "--chart-5" are unchanged `` | `` And neither theme defines "--chart-1" through "--chart-5" `` |
| `services/xstockstrat-ui/acceptance/fix-symbol-page-alerts-ui.feature` | @AC-12 @feature-339 | `` \| dialog, menu, sheet or tooltip     \| opening    \| its opening animation                                   \| ``<br>`` \| dialog, menu, sheet or tooltip     \| closing    \| its closing animation                                   \| ``<br>`` \| option list of a combobox          \| scrollable \| no visible scrollbar                                    \| `` | `` \| sheet                              \| opening    \| the kit's sheet motion, and none under reduced motion   \| ``<br>`` \| sheet                              \| closing    \| no motion: the kit animates nothing on close            \| ``<br>`` \| symbol type-ahead                  \| suggesting \| the browser's own list of the matching options          \| `` |
| `services/xstockstrat-ui/acceptance/authelia-sso.feature` | @AC-29 @feature-345 | `` Given the user ticks "Keep me signed in for 14 days (SSO)" and clicks "Sign in with SSO" on the staging login page `` | `` Given the user ticks "Keep me signed in for 14 days (SSO)" and clicks "Sign in with single sign-on" on the staging login page `` |
| `services/xstockstrat-ui/acceptance/authelia-sso.feature` | @AC-41 @feature-345 | `` And the login page shows no "Sign in with SSO" button `` | `` And the login page shows no "Sign in with single sign-on" button `` |
| `services/xstockstrat-ui/acceptance/authelia-sso.feature` | @AC-46 @feature-345 | `` Then the page shows the password form and no "Sign in with SSO" button `` | `` Then the page shows the password form and no "Sign in with single sign-on" button `` |
| `services/xstockstrat-ui/acceptance/authelia-sso.feature` | @AC-54 @feature-345 | `` When a user clicks "Sign in with SSO" on the staging login page `` | `` When a user clicks "Sign in with single sign-on" on the staging login page `` |
| `services/xstockstrat-ui/acceptance/authelia-sso.feature` | @AC-58 @feature-345 | `` When a user clicks "Sign in with SSO" on the staging login page `` | `` When a user clicks "Sign in with single sign-on" on the staging login page `` |
| `services/xstockstrat-ui/acceptance/authelia-sso.feature` | @AC-62 @feature-345 | `` When the user clicks "Sign out" in the header `` | `` When the user chooses "Sign out", the last entry of the side navigation `` |
| `services/xstockstrat-ui/acceptance/authelia-sso.feature` | @AC-63 @feature-345 | `` Scenario Outline: The header Sign-out button ends the session in every mode ``<br>`` When the user clicks the "Sign out" button in the shared header `` | `` Scenario Outline: The navigation's Sign out ends the session in every mode ``<br>`` When the user chooses "Sign out", the last entry of the side navigation (in More on a phone) `` |
| `services/xstockstrat-ui/acceptance/authelia-sso.feature` | @AC-65 @feature-345 | `` And her next "Sign in with SSO" lands on "/trader" as that user `` | `` And her next "Sign in with single sign-on" lands on "/trader" as that user `` |
| `services/xstockstrat-identity/acceptance/authelia-sso.feature` | @AC-16 @feature-345 | `` And the staging login page shows the "Sign in with SSO" button and the "Keep me signed in for 14 days (SSO)" checkbox and no password field `` | `` And the staging login page shows the "Sign in with single sign-on" button and the "Keep me signed in for 14 days (SSO)" checkbox and no password field `` |
| `services/xstockstrat-identity/acceptance/authelia-sso.feature` | @AC-17 @feature-345 | `` And the staging login page shows both the password form and the "Sign in with SSO" button `` | `` And the staging login page shows both the password form and the "Sign in with single sign-on" button `` |
| `services/xstockstrat-identity/acceptance/authelia-sso.feature` | @AC-31 @feature-345 | `` And the login page shows the password form and no "Sign in with SSO" button `` | `` And the login page shows the password form and no "Sign in with single sign-on" button `` |
| `docs/sdd/business-rules/platform.feature` | @AC-44 @feature-345 | `` Then the next login page render shows the password form and no "Sign in with SSO" button `` | `` Then the next login page render shows the password form and no "Sign in with single sign-on" button `` |
| `docs/sdd/business-rules/platform.feature` | @AC-6 @feature-307 | `` When each run's xstockstrat-ui image is pulled and its .next/static/css is inspected `` | `` When each run's xstockstrat-ui image is pulled and its /app/build/client/_app/immutable/assets is inspected `` |
| `services/xstockstrat-ui/acceptance/wire-signal-confidence-to-position-sizing.feature` | @AC-1 @feature-110 | `` When the trader opens the /trader/positions/CAPR symbol page and its OrderForm ticket renders `` | `` When the trader opens the /trader/positions/CAPR symbol page and chooses "Place order", and the ticket opens in a sheet over the page `` |
| `services/xstockstrat-ui/acceptance/wire-signal-confidence-to-position-sizing.feature` | @AC-4 @feature-110 | `` When the trader submits the /trader/positions/CAPR OrderForm ticket with the quantity field left blank `` | `` When the trader chooses "Place order" on /trader/positions/CAPR and submits the ticket with the quantity field left blank `` |
| `services/xstockstrat-ui/acceptance/wire-signal-confidence-to-position-sizing.feature` | @AC-5 @feature-110 | `` Given the plain /trader order form for "CAPR" (OrderForm mounted with no signalConfidence prop) `` | `` Given the order ticket for "CAPR" that "Place order" opens in a sheet over /trader (OrderTicket mounted with no signalConfidence prop) `` |
| `services/xstockstrat-ui/acceptance/wire-signal-confidence-to-position-sizing.feature` | @AC-6 @feature-110 | `` Given the /trader/orders order form for "CAPR" (OrderForm mounted with no signalConfidence prop) `` | `` Given the order ticket for "CAPR" that "Place order" opens in a sheet over /trader/orders (OrderTicket mounted with no signalConfidence prop) `` |
| `services/xstockstrat-ui/acceptance/wire-signal-confidence-to-position-sizing.feature` | @AC-7 @feature-110 | `` Given the /trader/positions/CAPR OrderForm ticket with a real signal confidence of 0.82 attached `` | `` Given the order ticket that "Place order" opens in a sheet over /trader/positions/CAPR, with a real signal confidence of 0.82 attached `` |
| `services/xstockstrat-ui/acceptance/fix-insights-offline-ticket.feature` | @AC-1 @feature-162 | `` When an operator opens the insights Signal-detail page /insights/market/AAPL ``<br>`` Then the visible order ticket shows the "Place Order" broker heading `` | `` When an operator opens the insights Signal-detail page /insights/market/AAPL and chooses "Place order" ``<br>`` Then the order ticket opens in a sheet over the page under the "Place order" heading `` |
| `services/xstockstrat-ui/acceptance/opportunity-live-market-enrichment.feature` | @AC-9 @feature-095 | `` When the ticket renders `` | `` When the trader chooses "Place order" and the ticket opens in a sheet over the page `` |
| `services/xstockstrat-ui/acceptance/opportunity-live-market-enrichment.feature` | @AC-10 @feature-095 | `` Given the enriched order ticket for "CAPR" in a production (LIVE) environment `` | `` Given the enriched order ticket for "CAPR", opened by "Place order", in a production (LIVE) environment `` |
| `services/xstockstrat-ui/acceptance/fix-offline-account-ui-gaps.feature` | @AC-1 @feature-159 | `` When the user attempts a HONA BUY 1 market order `` | `` When the user chooses "Place order" and attempts a HONA BUY 1 market order `` |
| `services/xstockstrat-ui/acceptance/fix-ui-trader-feedback.feature` | @AC-3 @feature-270 | `` When the trader submits a buy 1 "AAPL" market order from "/trader" `` | `` When the trader chooses "Place order" on "/trader" and submits a buy 1 "AAPL" market order `` |
| `services/xstockstrat-ui/acceptance/fix-ui-trader-feedback.feature` | @AC-12 @feature-270 | `` Then the page does not label the account or order entry as Paper `` | `` Then the page does not label the account or order entry as Paper, nor does the order ticket where "Place order" opens one `` |
| `services/xstockstrat-ui/acceptance/order-time-in-force-enum.feature` | @AC-5 @feature-202 | `` Given the /trader Place Order form with time-in-force "GTC" selected `` | `` Given the order ticket that "Place order" opens on /trader, with time-in-force "GTC" selected `` |
| `services/xstockstrat-ui/acceptance/backfilled-data-queryable.feature` | @AC-10 @feature-204 | `` Scenario: Data explorer page is registered in PLATFORM_SUBNAV ``<br>`` When the user views the insights navigation sidebar `` | `` Scenario: Data explorer page is registered in NAV ``<br>`` When the user views the side navigation `` |
| `services/xstockstrat-ui/acceptance/order-snapshots-pnl-patterns.feature` | @AC-5 @feature-042 | `` When a user reads the PLATFORM_SUBNAV in PlatformHeader `` | `` When a user reads the navigation the shell renders from NAV (src/lib/nav.ts) `` |
| `services/xstockstrat-ui/acceptance/private-by-default-templates.feature` | @AC-24 @feature-224 | `` And a "Templates" entry in the rendered nav (NAV_GROUPS, mirrored in PLATFORM_SUBNAV) lists the catalog with a "Use template" action `` | `` And a "Templates" entry in the rendered nav (NAV in src/lib/nav.ts) lists the catalog with a "Use template" action `` |
| `services/xstockstrat-ui/acceptance/sparkline-ohlc-replacement.feature` | @AC-5 @feature-188 | `` And FormulaRunResult.tsx defines its own local Sparkline function using recharts LineChart `` | `` And FormulaRunResult draws its own local sparkline as SVG, with no chart library `` |
| `services/xstockstrat-ui/acceptance/fix-dead-code-cleanup-batch.feature` | @AC-4 @feature-175 | `` Given the xstockstrat-ui service (whose only type gate is `next build` — next.config.js sets no typescript.ignoreBuildErrors) ``<br>`` And `next build` succeeds against the Node 24 types across ui's full tsconfig include set (src plus the e2e Playwright specs) `` | `` Given the xstockstrat-ui service (whose type gate is `pnpm typecheck`: `svelte-check --fail-on-warnings` over tsconfig.json) ``<br>`` And `pnpm typecheck` succeeds against the Node 24 types across ui's full tsconfig include set (src plus the e2e Playwright specs) `` |
| `services/xstockstrat-ui/acceptance/opportunities-pagination-drain.feature` | @AC-7 @feature-187 | `` And it shares the React Query cache with the opportunities page `` | `` And it shares the TanStack Query cache with the opportunities page `` |
| `services/xstockstrat-ui/acceptance/fix-otel-trace-export.feature` | @AC-2 @feature-226 | `` Scenario: The UI registers its instrumentation hook and exports over OTLP/HTTP ``<br>`` When Next.js loads the instrumentation hook from the src directory `` | `` Scenario: The UI starts telemetry from its init hook and exports over OTLP/HTTP ``<br>`` When SvelteKit runs the init hook of src/hooks.server.ts as the server starts `` |

## Durable scenarios that look stale but are outside the sign-off (owner to decide)

Left byte-identical. Found by term search over the suites, not by checking every scenario against every page.

- **Dead addresses and deleted files:** `fix-insights-offline-ticket` lines 11 and 13 (`/insights/market/AAPL`, the
  text "Record Offline Order"); `opportunity-live-market-enrichment` lines 20, 81, 86 (`/insights/market/<symbol>`);
  `wire-signal-confidence-to-position-sizing` @AC-9 and line 5 (`SignalOrderTicket.tsx`,
  `src/app/insights/market/[symbol]/page.tsx`); `sparkline-ohlc-replacement` lines 22, 25, 26
  (`src/components/shared/Sparkline.tsx`, `FormulaRunResult.tsx`); `block-fundamentals-strategy-on-etf` line 6
  (a comment naming a spec path).
- **Implementation names:** `opportunity-live-market-enrichment` line 70 ("the same usePlaceOrder path": the ticket
  calls `placeOrder` through `recordForm`); `opportunities-pagination-drain` line 43 (`useOpportunities(0)`);
  `fix-ui-trader-feedback` line 73 ("declares no onError handler": the rule is `meta.errorHandled`);
  `readiness-caching-poll-discipline` line 13 ("useQueries"); `symbol-opportunity-ranking` line 14
  (`SymbolGroupCard`); `fix-otel-trace-export` lines 6 and 10 (Next.js instrumentation hook, runtime "nodejs");
  `fix-dead-code-cleanup-batch` line 11 and `order-time-in-force-enum` line 10 ("the app is built" / "the UI build
  type-checks": the type gate is `pnpm typecheck`).
- **"middleware" as the session handle's name:** `ui-middleware-nodejs-runtime` lines 6, 11, 29, 38, 57, 60;
  `fix-sso-review-hardening` lines 9, 16, 20, 22; `authelia-sso` line 317.
- **Order ticket wording outside the listed tags:** `platform.feature` lines 109 to 119 (@AC-3, @AC-8 of feature
  110) and the trading service's `wire-signal-confidence-to-position-sizing` @AC-2 ("the OrderForm ticket", "the
  plain /trader order form"): they hold after the same one click on "Place order";
  `wire-signal-confidence-to-position-sizing` lines 25 and 31 ("quantity required": the message is "Enter a
  quantity greater than 0"); `fix-offline-account-ui-gaps` line 13 (an offline "Record order" control: now the same
  ticket with a "Record BUY …" button).
- **Navigation and phone wording:** `order-snapshots-pnl-patterns` lines 8 and 18 ("the insights sub-nav");
  `user-management-ui` line 11 and `fix-fundamentals-signal-producer` lines 7 and 14 ("config-ui navigation");
  `opportunity-compute-robustness` line 37 and `sparkline-ohlc-replacement` lines 29 and 32 ("the mobile opportunity
  section", "mobile signalGroup card": one markup at every width now).
- **Single sign-on wording:** `authelia-sso` lines 244, 265, 275, 278, 287, 298, 299 (the action "Link SSO"; the
  entry is "Single sign-on", and `src/lib/ssoErrorCodes.ts` still says "choose Link SSO").
- **Titles that say "tooltip"** while their steps pin a `title` attribute, which is kept: `config-ui-usability`
  lines 37 and 51.
- **Palette scenarios written for one palette per theme**, true in light and in dark but not qualified:
  `ui-env-themed-bundles` @AC-14, `chart-series-palette` @AC-4; and the name "Nocturne" for the staging palette
  (`ui-env-themed-bundles` lines 15, 18, 60; `platform.feature` line 2203).

Judgement calls made in the rewording, for the owner to confirm: the identity service's `authelia-sso` suite (3
lines) and `platform.feature` @AC-44 (1 line) were changed with the UI suite, since they name the same button; five
scenario titles changed because they named something no longer true; `fix-symbol-page-alerts-ui` @AC-12 now says
the sheet animates on open only (the kit animates nothing on close); `OrderForm` reads `OrderTicket` in two lines
that were being rewritten anyway.

## Account pages merged: changes to durable scenarios that need the owner's sign-off

Not in the signed-off table; the pages are built by the kit's rules and these scenarios no longer read true as
written. Left byte-identical until the owner decides.

- `fix-row-menu-stays-open` @AC-4, @AC-6, @AC-9, the rows "authorized apps | Disconnect": the authorized-apps list
  has no row menu. It must work without JavaScript, a kit `Menu` does not open without it, and the kit shows a
  single action as a button; so each row has a "Disconnect" button that asks in an AlertDialog. After a disconnect
  focus lands on the page's `h1`; @AC-9's "Failed to disconnect (500)" above the table is the kit's sentence
  inside the question.
- `authelia-sso` and `fix-sso-review-hardening`, wherever the Link SSO confirmation is a dialog: it is a form in a
  sheet (role `dialog`, name "Confirm link").
- `alert-read-unread-persistence` @AC-6: the unread state is a badge with the word "Unread", not a dot.

## Config-ui, insights (engine) and the symbol page merged: what the owner should look at

Durable scenarios whose wording no longer reads true, outside the signed-off table (left byte-identical):

- `config-ui-usability` @AC-10, 11, 12: "the reason input / value input" of an inline row and "the edit inputs are
  closed": the fields are in a sheet at `/config-ui/<ns>/<key>/edit?env=&user=`; "closed" is the sheet closed.
- `fix-ui-gating-gaps`: "a row's Actions menu": the trigger is named "Actions for <fqn>".
- `chart-series-palette` @AC-3: the Indicators legend's swatch beside "sma200 value" is the chart's "Series" legend
  entry `sma200.value`.
- `fix-symbol-page-alerts-ui` @AC-1, 2: "Research tab" and "chip row" are the Research section and the tabs of the
  Opportunities card.
- `fix-indicator-pane-warmup` @AC-2, 4: "the SMA200 pane shows 'Not enough history'": a notice in the Indicators
  card; an indicator without data has no pane.
- `watchlist-opportunity-signal-cues`: the firing cue's icon is decorative; the word "firing" says it.
- `opportunity-live-market-enrichment` @AC-7: "the legend names target, stop and the signal bar": text under the
  chart, and the kit's reference lines.

Behaviour that changed and no scenario pins (also listed in the pull request):

- **Trade markers are not drawn on the equity curve.** The kit's `Chart` has no markers; each trade is a row of a
  table "Trades on the curve (N)" under the chart. Dots on the curve would be a kit change.
- The performance chart's brush is the kit chart's Zoom in / Zoom out / Show all and dragging.
- The backtest's day-by-day diagnostics are paged by 100 bars, not a virtualised scroll.
- The symbol page's panel groups are tabs at every width (columns from 768 px before); Backtests and Backfill
  coverage are two tabs on a wide screen too.
- The symbol page's section nav is links with a native hash jump: no smooth scroll, and a history entry per jump.
- Config templates: the three kinds' tables are all mounted, so three ListTemplates reads on open (one per opened
  tab before).
- The strategy wizard's formula and operand pickers are free text with suggestions; the left operand accepts text
  that is not in the list.
- The data explorer looks a symbol up only once it matches a listed one.
- Authorized apps: the agent's status is probed on the server in `load`, bounded at 3 s; there is no "Checking…".
- Busy buttons keep their label with `aria-busy` (no "Saving…", "Running…"), as the kit asks.

## Trader pages merged: what the owner should look at

Durable scenarios whose wording no longer reads true, outside the signed-off table (left byte-identical):

- `fix-row-menu-stays-open` @AC-4: "the next Tab moves focus to the first control inside the main content
  region" holds, but that control is the header's Account selector (the header row is inside `main`), not
  "Add account".
- `fix-getpnl-source-service`: "opens the AAPL position in /trader/positions" is pressing "Details for AAPL"; the
  row is not a button.
- `fix-ui-trader-feedback` @AC-10: the global fallback is the kit's failure toast, with no "Dismiss error" button.
- `ledger-event-export` @AC-6 and every "unauthenticated request redirects" line: the answer is 303, not 302/307.
- `fix-offline-account-ui-gaps` @AC-1 and `fix-insights-offline-ticket` @AC-1: record mode has no title of its
  own; it shows as the button "Record BUY …", a "Fill price (optional)" field and no order type.

Behaviour that changed and no scenario pins (also listed in the pull request):

- `/trader?symbol=X` no longer prefills a ticket (the ticket is not inline); "Trade" on Exposure opens
  `/trader/orders/new?symbol=X` in a sheet.
- A confirm-fill, an order edit or a ticket answered `unavailable` shows the kit's fixed "Couldn't save…"
  sentence followed by "The service said: …" with the service's own words (for a confirm-fill: "positions not
  published; re-confirm to retry"). Refusals (`failed_precondition`, `invalid_argument`, …) show the service's
  words alone.
- The dashboard chart's symbol is free text that becomes the chart's symbol once it equals a listed one, so typing
  "AAPL" can read "A", "AA", "AAP" on the way if those are listed.
- Account forms: required fields are said under the field in words, a save toasts ("Account added", "Keys
  saved"), a failed Resume or Remove is told in an alert above the list (nothing was shown before).
- The Exposure detail is the kit's bottom sheet (a right panel before); the order page's two-step Cancel is an
  AlertDialog; "Back to dashboard" is gone (the breadcrumb and the navigation lead back).
- The copilot rail stands under the header row from 768 px, so its toggle stays in reach.

## Insights (decide and discover) merged: what the owner should look at

Durable scenarios whose wording no longer reads true, outside the signed-off table (left byte-identical):

- `watchlist-opportunity-signal-cues` line 73: "selects only the 'watchlist' source pill": it is a menu (as before
  this feature).
- `watchlist-bulk-default-strategy` @AC-6: the default strategy is still set through UpdateWatchlist, but by the
  sheet's Save, not on the select's change.
- `services/xstockstrat-ui/docs/opportunities-shell.md` still lists the phone-only test ids, which are gone.

Behaviour that changed and no scenario pins (also listed in the pull request):

- **Opportunities is one markup at every width.** The phone's section renderer and its test ids (`mobile-…`,
  `…-mobile-…`) are gone; the phone's "exp HH:MM" reads "expires HH:MM" everywhere.
- **Watchlists:** the open watchlist is in the address (`?list=<id>`); the lists are chip links above the detail
  at every width. Rename no longer commits on blur, and saving an unchanged name sends the update; default
  strategy is a "Change" link and a sheet with Save (it saved on change before); "Add symbols" is a sheet that
  opens at "Unbound" every time (the inline picker kept its last choice).
- **Screener:** an emptied threshold or weight changes nothing (it became 0 before); the weight shows twice (the
  range's own value and the number field); the ATR header's tooltip is a line under the table.
- **Templates** are a list of rows, so the Template and Version columns no longer sort.
- **Signal sources:** register and edit are sheets; the Active switch shows only when registering (on an edit it
  never did anything: the update mask has no `active`); the label "Tool Name" reads "MCP tool name".
- Repeated row actions ("Review & add", Snooze, Dismiss) are outline buttons: the kit allows one filled button a
  screen. A muted opportunity keeps its dashed border and "Muted" badge, without the dimming.

## Independent review of the server, auth and order code (2026-12-24)

A read-only review by a fresh reviewer, told to ground every finding in the code and the framework's source. It
found no way past the session gate, no open redirect, and no path for a typed secret into a URL, `history.state`,
a toast, a query key or a log.

Fixed on this branch (introduced or widened by the rewrite):

- The order nonce was one module value for every ticket and rotated only on success: one refused or unanswered
  order blocked every other order from the tab until a reload. It is now tied to the order's content
  (`src/lib/client/orderNonce.ts`).
- A failed write dropped the service's own words when its code read as an unknown outcome (trading reports a
  broker's rejection and maintenance mode as `Unknown`). They are kept beside the kit's sentence.
- The cross-site form check skipped a post with no content type, which SvelteKit's own (switched-off) check
  covers. It covers it now (`isFormPost`).
- The gate let a request through with no claims when a rotated token did not verify, and matched public entries
  by string prefix. Both are tightened.
- "1,000" typed as a quantity was read as 1. A comma is refused.

**Predate the rewrite. The owner's decisions of 2026-12-25 are applied:**

1. A session token carries no audience: fixed on this branch (`verifySessionJwt`, with tests). The Next.js UI on
   `main` is not changed by this branch.
2. One finding about the agent's authorization step was reported to the owner directly and is not described in
   the repository until it is fixed.

The other six are bug reports, to be triaged by `docs/runbooks/bug-triage.md`:

| Issue | Finding |
|---|---|
| #1700 | A failed session refresh signs the person out, also when identity only had an error |
| #1701 | A signed-out Connect call is answered with a redirect to the sign-in page, not 401 |
| #1702 | A Trailing Stop order is always refused: the ticket sends `stop_price`, the service needs `trail_price` |
| #1703 | An order that needs approval is not deduplicated on a retry |
| #1704 | Resubmitting an order the broker rejected is reported as "Order placed" |
| #1705 | With an invalid `APP_URL` the cross-site form check lets every form post through |

## Owner answers, 2026-12-25

- **Token fix:** apply it on this branch (done, above).
- **Row menus are preferred; reword the scenarios.** Authorized apps has its row menu again ("Actions for
  <app>" → Disconnect → the page's dialog; without JavaScript each row keeps a Disconnect form). The scenarios the
  ported pages made untrue are reworded: table below. The SSO button text in the identity suite and
  `platform.feature`, and the five changed titles, stand.
- **Trade markers:** the table under the equity curve is accepted for the rollout. Follow-up: vertical markers
  (a line at a time, not dots) on the kit's `Chart`, for kit v1.9.0; then the insights page draws them.
  **Done 2026-12-26** on kit 1.11.1 (the markers came with 1.10.0): entries in `--buy`, exits in `--sell`, as
  before the rewrite, and the table stays as their key, its "No." the chart's own number.
- **The pre-existing findings:** raised as bugs (table above).

Assumption of mine, not an answer: the about 40 lines that were stale before this feature (section "Durable
scenarios that look stale but are outside the sign-off") are left for a separate pass, as I had recommended.

## Durable scenarios reworded after the owner's second sign-off (2026-12-25)

Wording only (C-16), from the four "merged" sections above. Every line was checked against the page's source and
the Playwright spec that carries its tag. No tag, order or scenario count changed. All suites are under
`services/xstockstrat-ui/acceptance/`.

| suite | @AC | old wording (short) | new wording (short) |
|---|---|---|---|
| `fix-row-menu-stays-open` | @AC-9 | authorized apps row: "the disconnect fails" | "the disconnect fails and the user dismisses the dialog" |
| `fix-row-menu-stays-open` | @AC-9 | same row: "Failed to disconnect (500)" shown above the table | the dialog showed "Something went wrong on our side. Try again in a moment." |
| `config-ui-usability` | @AC-12 | "the edit inputs are closed" | "the edit sheet is closed" |
| `fix-ui-gating-gaps` | @AC-1 | open "a row's Actions menu" | `look for a row's "Actions for <namespace>.<key>" menu` |
| `chart-series-palette` | @AC-3 | "the Indicators legend is shown" | "the chart's "Series" legend is shown" |
| `chart-series-palette` | @AC-3 | swatch beside "sma200 value", "vts stop_line" (2 lines) | beside "sma200.value", "vts.stop_line" |
| `fix-symbol-page-alerts-ui` | @AC-1 | "the Research tab is shown" | "the Research section is shown" |
| `fix-symbol-page-alerts-ui` | @AC-2 | title: "opportunity chip"; "the Research tab … at mobile width" | "opportunity tab"; "the Research section …" |
| `fix-symbol-page-alerts-ui` | @AC-2 | "the chip row shows …"; "no chip is labelled "LYFT"" | "the tabs of the Opportunities card show …"; "no tab …" |
| `fix-indicator-pane-warmup` | @AC-2, @AC-4 | "the SMA200 pane shows "Not enough history" and draws no series" | "the Indicators card shows … for SMA200, and the chart draws no pane and no series for it" |
| `watchlist-opportunity-signal-cues` | @AC-11 | "selects only the "watchlist" source pill" | "ticks only "watchlist" in the source filter menu" |
| `watchlist-opportunity-signal-cues` | @AC-11 | "the "watchlist" pill shows as active" | "the source filter reads "1 source" with "watchlist" ticked" |
| `fix-offline-account-ui-gaps` | @AC-1 | "replaced by an offline "Record order" control" | records, not routes: button "Record BUY HONA", "Fill price (optional)", no "Order type" |
| `fix-insights-offline-ticket` | @AC-1 | "no "Record Offline Order" control is present" | "no "Record BUY AAPL" button and no "Fill price (optional)" field is present" |

In `fix-row-menu-stays-open` @AC-9 the other three rows of the table gained or lost padding only. @AC-4 and @AC-6
are untouched: authorized apps has its row menu again (`Actions for <app name>`, "Disconnect").

Listed in those sections and left byte-identical:

- **True as written, so nothing to reword:** `authelia-sso` and `fix-sso-review-hardening` (no line calls the link
  confirmation a dialog; they say "the confirmation"); `alert-read-unread-persistence` @AC-6 ("an unread
  indicator": the "Unread" badge is one); `config-ui-usability` @AC-10 and @AC-11 (the reason and value inputs
  exist, in the sheet); `watchlist-opportunity-signal-cues` @AC-1, 4, 13 (the firing icon is still drawn, with the
  word); `fix-getpnl-source-service` ("opens the "AAPL" position"); `fix-ui-trader-feedback` @AC-10 (no line names
  a "Dismiss error" button); `watchlist-bulk-default-strategy` @AC-6 (still set via UpdateWatchlist);
  `fix-row-menu-stays-open` @AC-4.
- **No 302 or 307 anywhere:** no suite under `services/xstockstrat-ui/acceptance` and no line of
  `platform.feature` states a redirect's status; `ledger-event-export` @AC-6 says "401 (or redirected to the
  login route)".
- **`opportunity-live-market-enrichment` @AC-7, for the owner:** its line ends "and the legend names target, stop,
  and the signal bar". Nothing on the page names a signal bar, now or on `main-dev` before the rewrite (the text
  under the chart reads "target $14.00" and "signal stop $11.50"). Making the line true would drop an assertion,
  so it is not a rewording.
- **Same stale word in scenarios the sections do not name:** `watchlist-opportunity-signal-cues` @AC-12 (lines 78
  and 80, "source pill", "no active pill") and @AC-10 (line 68, "source chip"). The e2e spec also notes that
  "watchlist" is a marker the source filter never offers (feature 190); the @AC-11 example keeps it.

## Session 2026-12-25 (CI: feature status automation)

- Promotion PR #1721 merged to main
- Feature promoted and committed: f0fa9bc601a770c74b1a0c087d41c0c384b79841
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-25
