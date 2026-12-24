# Product Spec: ui-sveltekit-tenant-kit

**Created**: 2026-12-24

---

## Problem Statement

`xstockstrat-ui` carries its own design system (shadcn preset, two dark-only theme files, three icon sets, a theme
build gate) beside the homelab tenant kit, which every other homelab tenant's UI uses. The owner wants one design
system: the UI service is rebuilt on the kit, its two environment palettes are expressed in the kit's palette
contract, and it gains the kit's light theme.

## User Story

As the platform owner, I want `xstockstrat-ui` built on the tenant kit's SvelteKit design system with our palette
ported to it, so that the trading UI looks and behaves like the rest of the homelab's apps and is restyled by its
palette alone.

## Functional Requirements

FR-1. `xstockstrat-ui` is a SvelteKit application that depends on `@hom3lab/tenant-kit-ui` and
`@hom3lab/tenant-kit-server` at one exact kit version (`1.8.0`, the release that carries kit PR #128: navigation
groups, the fluid workspace, `Chart`, `Badge` tones, `Menu`, `openDrawer` and the sign-in options). No React, Next.js, shadcn, Radix, Base UI or recharts dependency remains.

FR-2. Every page path served today keeps resolving to a page with the same capability: the 41 pages under `/trader`,
`/insights`, `/config-ui` and `/accounts`. `/auth/login` stays the sign-in address; `/login`, the path the kit's failure patterns link to, redirects to it
with its query kept.

FR-3. The server surface a browser or another service calls is unchanged: the Connect routes
`/{trader,insights,config-ui}/api/<Service>/<Method>`, the REST handlers under `/api/auth/*`, `/accounts/api/*`,
`/trader/api/ledger/export` and `/config-ui/api/audit`, the eight health paths, the OAuth metadata documents and
their `/.well-known` aliases, and the web manifest. Status codes, bodies and scope gates are the same.

FR-4. Session behaviour is unchanged: the `access_token`, `refresh_token` and `remember_me` cookies, verification
against `JWT_SECRET`, refresh when missing, expired or within 60 s of expiry, the redirect to sign-in with the return
path, removal of inbound `x-user-id` and `x-access-scope` headers, the `x-trace-id` header, and the SSO start,
callback, link and logout flows.

FR-5. The palette is the UI's only visual input. For each build theme (`staging`, `production`) the 22 kit palette
tokens have a light and a dark value, every pair of the kit's `CONTRAST_PAIRS` passes in both, and no kit fixed token
is overridden. The dark values keep each theme's present identity (staging: warm neutral with an emerald accent;
production: blue). The UI's own hue tokens (`--buy`, `--sell`, `--paper`, `--warning`, `--info`, `--series-1` to `--series-12`)
have a light and a dark value and are checked against the surfaces they are drawn on. `UI_THEME` still selects the
theme at build time.

FR-6. A person chooses Light, Dark or Auto (the kit's theme sheet); the choice is applied before first paint and
remembered. Charts and the formula editor follow the theme, including a change made while a page is open.

FR-7. Navigation is the kit's shell: one entry list in five groups (Decide, Discover, Engine, Book, Settings), a
side nav from 768 px, and on a phone three tabs (Opportunities, Exposure, Orders) with More. An entry marked
admin-only is left out for a person without the admin scope; the server gates stay the control.

FR-8. Layout follows the kit: a workspace page (dashboards, charts, wide tables) is fluid and every panel on it is a
card; list, detail, settings and form pages use the kit's fixed widths; an Add or an Edit of a record opens in a
sheet over its own page.

FR-9. A chart of values over time is the kit's `Chart` (candles with indicator panes on one time scale and one
crosshair, equity curves, score trends), with its summary, zoom buttons and Chart data table. Colour is never the
only signal for buy and sell, gain and loss, or paper and live.

FR-10. Sign in, sign out, the account pages (but for Link single sign-on, which calls its API from the browser as
today, and the push-notification switch, which is a browser API) and error pages work without JavaScript. A workspace page (owner
decision, 2026-12-24) needs JavaScript and says so in one notice when it is off.

FR-11. The telemetry the UI produces is unchanged: one server span per Connect call, the metrics
`http.server.duration`, `ui.bff.requests` and `ui.auth.events`, and the `bff upstream error` warning log.

FR-12. Build and deploy contracts hold: the image listens on port 3000 on all interfaces, carries the
`io.xstockstrat.ui-theme` label for its `UI_THEME`, and the package scripts `lint`, `typecheck`, `test:coverage`
and `test:e2e` exist and gate CI.

FR-13. Every page passes the kit's verification matrix: zero axe violations in light and dark at 390, 980 and
1280 px, targets of 44 px or more, text of 12 px or more (chart ticks 11), and no sideways scroll at 390 px or at
200 % text.

FR-14. Repository guards that read UI sources keep covering them after the move to `.svelte` and new paths: the
config-wiring scan, the produced-signals inventory, the agent's copilot-tools test, the `dbTls.ts` parity guard, the
DRY scan and the pre-commit hooks.

FR-15. Documents that describe the UI describe the new one: root and service `CLAUDE.md`, the UI patterns, the UI
constitution entries, the SDD constitution's frontend clauses, and the durable acceptance scenarios that name Next.js
internals (reworded with behaviour kept; C-16 sign-off recorded in `context.md`).

## Out of Scope

- Any change to a backend service, a proto contract, a config key or a database schema.
- Replacing the identity service with the kit's Go API, the kit's session cookie, or the kit's user, role and token
  screens; `xstockstrat-identity` stays the authority.
- Offline screens, the kit's outbox and its service worker.
- New product capability on any page. Where a kit rule removes a look the UI has today (Roboto,
  per-button buy and sell fills, tooltips), the kit rule wins and the change is listed as a change from today's UI.
- Publishing the kit release. The owner merges kit PR #128 and runs the kit's release workflow.

## Affected Services

Exact service names from CLAUDE.md Service Registry:
- `xstockstrat-ui` — rewritten in place; same service name, port and mTLS identity.
- `xstockstrat-agent` — one test reads a UI source path (`src/lib/copilot.ts`); the path it reads is kept or the
  test follows it. No runtime change.

## Consumer Surface(s)

_Constitution **C-14**._

- [x] **UI** — `xstockstrat-ui`, every segment: `/trader`, `/insights`, `/config-ui`, `/accounts` and sign-in. Every
  page is re-implemented on kit components; no page is removed, and the only pages added are the form pages behind
  the sheets (an Add or Edit that is a dialog today, and the order ticket); each stays reachable from the shared nav
  (C-10, which this feature re-points from `PLATFORM_SUBNAV` to the kit entry list).
- [ ] **Agent** — no tool changes.
- [ ] **None**

## Proto Contract Changes

- [x] No proto changes required

## Config Key Changes

- [x] No new config keys

## Database Changes

- [x] No schema changes

## Feature Workflow Notes

Branch: `claude/admiring-hopper-6ibvyz` (harness-assigned, based on `main-dev`, PR into `main-dev`).
Approval gates required (per docs/runbooks/feature-workflow.md):
- [x] 1 service owner approval (non-breaking proto or config change)
- [ ] 2 service owners + platform lead (breaking proto change)
- [ ] DBA review + service owner (schema migration)

Depends on: kit release `v1.8.0` (`davcs86/homelab-tenant-kit#128`). Until it is published, `pnpm install` of this
branch cannot resolve the kit packages in CI.

## Acceptance Criteria

See `acceptance.feature` (scenarios `@AC-*`) — the single source of acceptance truth (Constitution
**C-15**). Each `FR-N` above is covered by ≥1 tagged scenario there.

## Open Questions

- [x] Does "use the tenant kit" mean tokens only or a SvelteKit rewrite? — Owner, 2026-12-24: full rewrite.
- [x] Dark-only or add light? — Owner, 2026-12-24: add a light palette. This re-opens
  `docs/patterns/ui-ux-governance.md` §1 (dark-only), as that rule allows a feature to do.
- [x] Do workspace pages have to work without JavaScript? — Owner, 2026-12-24: no; they need JavaScript.
- [x] Fixed kit widths or fluid for dense pages? — Owner, 2026-12-24: fluid, also added to the kit, with cards used
  strictly.
- [x] Navigation mapping? — Owner, 2026-12-24: groups, added to the kit shell.
- [x] Charts? — Owner, 2026-12-24: lightweight-charts 5 brought into the kit; keep using it.
- [x] May durable scenarios that name Next.js internals be reworded? — Owner, 2026-12-24: yes, behaviour kept.
- [ ] Known trap (ledger `fails.md`, 2026-11-18, ui-env-themed-bundles): a build-time variant switch must be proven
  by building A → B → A in one tree, and a CSS variable read by JavaScript must be declared in a plain `:root`. The
  design must carry both checks to the Vite build.
- [ ] Known trap (ledger `fails.md`, 2026-11-18): Playwright specs are type-checked by nothing in CI. The design
  should put `e2e/` under `svelte-check`/`tsc`.
- [ ] Staging's `--primary` (emerald, 2.58:1 on the page) fails the kit's text pairs. The design must say how the
  dark staging accent is lightened while staying recognisably the same hue.
