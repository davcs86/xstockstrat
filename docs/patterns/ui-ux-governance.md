# UI/UX Governance

`xstockstrat-ui` is the platform's **only** human-facing surface — all four segments (`/trader`,
`/insights`, `/config-ui`, `/accounts`) ship from one SvelteKit app on the tenant-kit design system
(`@hom3lab/tenant-kit-ui`, feature 391). This doc is the **single normative
home** for visual/interaction consistency across those segments: design tokens, component-library
governance, the shared shell contract, loading/empty/error conventions, and the accessibility baseline.
It **governs**; it does not re-teach plumbing. For the architecture underneath the UI, read the docs
this one deliberately does not restate:

- Auth, BFF wiring, the session handle → `docs/patterns/frontend-auth.md`
- Segment paths, the BFF connect-web call chain, browser typed-client data shape, loading states,
  the session handle's public-path list, app icons → `docs/patterns/nextjs-frontends.md`
- The implementation home for every rule below (page widths, how a page is written, the theme bundles) →
  `services/xstockstrat-ui/CLAUDE.md` § Design system, § Writing a page and § Theme bundles
- The kit's own rules, which bind every page: the kit repository's `ui/design-system/` (`AGENTS.md`,
  `DESIGN.md`, `COMPONENTS.md`, `PATTERNS.md`). A deviation from them is the owner's decision, never a
  silent one.
- Reuse-before-adding enforcement (jscpd + the `dry-reviewer` subagent) → `docs/patterns/dry-guard-rail.md`

Binding index: the always-do rule this doc encodes is Constitution **C-17** (`docs/sdd/constitution.md`);
the a11y/nav/consumer-surface tie-ins are **C-10 / C-12 / C-13 / C-14**.

---

## 1. Design tokens & theming

**Consume tokens; never hardcode a color.** Colour, radius, font and size come from the kit's tokens
(`@hom3lab/tenant-kit-ui/tailwind.css`, imported by `src/routes/layout.css`). The palette **values** are
**per build theme** (features 307 and 391): `src/styles/themes/staging.css` and
`src/styles/themes/production.css` each hold the kit's palette tokens and the app's own hue tokens for
light and dark. They are generated from `src/styles/themes/palette.cjs` by `pnpm themes` (never edited by
hand) and one is selected at build time by the `UI_THEME` build arg (default `staging`) through the
`@theme-tokens` alias in `vite.config.ts`.

- **The theme-collision trap.** A colour in emitted CSS that belongs to the other build theme fails
  `pnpm build` (`checkThemeBundle.cjs`); fix it by using the token. Tailwind scans all non-test text under
  `src/`, comments included, so even a palette utility *name* in a comment emits CSS.

- **Never** write a raw hex/`oklch()`/`hsl()` literal, a Tailwind palette utility
  (`text-yellow-400`, `bg-[#1a1a1a]`, `text-green-500`) or a `dark:` variant in feature code
  (`src/styles/noColorLiterals.test.ts` scans `.ts`, `.svelte` and `.css`). Use the utility that maps
  to a token: `bg-background`, `text-foreground`, `bg-card`, `text-card-foreground`, `bg-muted`,
  `text-muted-foreground`, `bg-primary`, `text-primary-ink`, `text-destructive`.
- **The app's own hues** say what a colour *means*, never a brand colour — use them, don't re-invent them:
  `--buy` (gain), `--sell` (loss), `--paper` (paper trading), `--warning`, `--info`, exposed as utilities
  by the `@theme inline` block of `src/routes/layout.css` (`text-buy`, `border-sell`, `text-paper`). A
  one-off `text-red-500` for a loss is a defect.
- **A `Badge` takes a hue through a tone class** of `src/routes/layout.css` (`tone-buy`, `tone-sell`,
  `tone-paper`, `tone-warning`, `tone-info`, `tone-destructive`), and its **word always says the state**:
  colour repeats the meaning, it never carries it alone.
- **Charts** are the kit's `Chart`; do not hand-pick chart colours.
- **Indicator series** on the symbol page (`/trader/positions/[symbol]`) take their colours from the 12
  `--series-1`…`--series-12` tokens through `SERIES_PALETTE` (`src/lib/seriesPalette.ts`) and
  `seriesSlots` (`src/lib/indicatorChart.ts`): one slot per series by position across the whole chart,
  wrapping after 12, shared by each line and its legend swatch (feature 342). The series tokens are equal
  across the two build themes, per mode.
- **Typography and radius** are the kit's fixed tokens; do not bind another font or use an arbitrary
  `rounded-[Npx]`. **Numbers, tickers, IDs, thresholds, and timestamps render mono + `tabular-nums`**
  (FR-3) — never a proportional font for a figure that lines up in a column.
- **Light and dark are both shipped** (feature 391; the dark-only choice of feature 119 is superseded by
  feature 391). The server renders the theme cookie into `data-theme` and a script first in `<head>`
  resolves `auto` before first paint (`src/hooks.server.ts`); the theme control is the shell's. A value
  never depends on the mode in feature code — that is what the tokens are for.

> **Why tokens, not raw values:** re-theming and contrast fixes happen by editing `palette.cjs` once.
> Every hardcoded literal is a site the single-source edit silently misses.

---

## 2. Component-library governance

**Kit components only.** Import from `@hom3lab/tenant-kit-ui`; never copy or wrap a kit component to
restyle it.

- **What the kit lacks and this app needs lives in `src/lib/components/`**, drawn from tokens:
  `DataTable`, `Breadcrumb`, `Skeleton`, `Stat`/`StatTile`, the status badges (`OrderStatusBadge`,
  `OrderSideBadge`, `TradingModeBadge`, …), and the segment components under
  `src/lib/components/<segment>/`. Check there, and the kit, before writing a new component. A
  renamed-but-equivalent helper or a parallel type shape is a DRY violation the `dry-reviewer` subagent
  and the jscpd pre-commit hook will flag — see `docs/patterns/dry-guard-rail.md`.
- **No second design system.** Do not re-create a primitive the kit has (button, input, select, dialog,
  menu, sheet, tabs) in `src/lib/components/`. If a page needs something neither has, that is a
  deviation for the owner to decide.
- **Enum → render maps are exhaustive and centralized.** Badge/label rendering for a proto enum lives in
  `src/lib/opportunityShared.ts` (`Record<Enum, EnumRender>`) and is drawn by
  `src/lib/components/EnumBadge.svelte`; adding an enum value without a map entry fails the type check.
  Do not scatter per-call-site enum switches.
- **Fixed wording** for saves and failures comes from the kit (`SENTENCES`, `failedSave`,
  `toast.failure`); do not write a new sentence for a case the kit already words.

---

## 3. Layout & the shared shell contract

Every signed-in page renders inside the **same shell**. The nav model is the single source of truth.

- **`NAV` in `src/lib/nav.ts`** is the one navigation model: the side nav, the phone's tabs (the entries
  marked `primary`) and More all read it, through `navFor(isAdmin)`.
- **The kit's `AppShell` is the shared chrome**, rendered once by `src/routes/(app)/+layout.svelte`. Its
  `header` snippet holds the account selector and the **selected account's** mode badge (Paper or Live) on
  `/trader` pages, nothing while no account's mode is known, and no badge for the deployment; its `actions`
  snippet holds the alert bell and the copilot toggle on every page; Sign out is the shell's own entry.
  Admin-only entries carry `permission: ADMIN` and are hidden for everyone else — presentation only: the
  BFF checks the admin scope on every call.
- **Register every new page in the nav model, with a reachability test** — Constitution **C-10(a)**. A
  page that isn't a `NAV` entry must be a legitimate deep-link/detail page reached from a parent
  list/card/redirect, or a form page opened from its list (`src/lib/nav.test.ts` pins the model and which
  entry a path marks current; `e2e/shell.spec.ts` pins the rendered groups and the phone tabs).
- **Each page renders its own breadcrumb** where it has one, via `src/lib/components/Breadcrumb.svelte`
  (`{label, items}`); its `label` must differ from every other landmark on the page.
- **Page width is one of the kit's three**: `Page.Root width="fluid"` + `Page.Grid` of cards for a
  workspace page, plain `Page.Root` for a list, `FormFrame` for a form page. A page starts with
  `PageHeader` (the `h1`) and sets `<svelte:head><title>`. Match it; don't invent a per-page layout
  scaffold. One markup serves every width — no separate phone markup.
- **Forms live in sheets.** An Add or an Edit of a record is a page of its own, opened over its list by a
  link with `data-drawer="Title"`, or from a `Menu` item by `openDrawer`.

---

## 4. State conventions — loading / empty / error / forms / tables

Route every non-happy state through the canonical primitives:

| State | Canonical primitive | Rule |
|---|---|---|
| Loading | `src/lib/components/Skeleton.svelte` `Skeleton`, or one muted line | In the place the content will take; the server HTML is the shell plus this state, **never empty**. A still block — no pulse. |
| Error notice | the kit's `Alert.Root variant="destructive"` | Says what failed in the place it failed; over the table for a row action. |
| Empty result | the kit's `EmptyState` with its add action | Specific copy ("No backfill jobs match the filter"), not a bare "No data". |
| Mutation feedback | the kit's `toast` on success; the failure told where it happened (`failedSave` in a form, an inline `Alert` for a row action) | Build writes on `src/lib/client/useInvalidatingMutation.ts`. A write that tells its own failure sets `meta: { errorHandled: true }`; any other failure is toasted by the shell, so none is silent (UI constitution UI-9). |
| Form | its own page in a `FormFrame`, driven by `recordForm` (`src/lib/client/recordForm.svelte.ts`) | `method="POST"` with `onsubmit={form.submit}` and its button `disabled={!form.ready}`, so a secret can never leave in a query string. A destructive confirm is the kit's `AlertDialog`. |
| Tabular data | `src/lib/components/DataTable.svelte` `DataTable` (of the kit's `Table` parts) | Sort buttons in the headers, "Older"/"Newer" paging, an `empty` line. A row that leads somewhere has a **link in its first cell**, one that acts in place a button; the row itself is never the control. A row's actions that do not fit are a kit `Menu`. |

New/changed UI **must** use them; hand-rolled `<p class="text-sm
text-destructive">Failed to load X</p>` markup is a defect, not a shortcut.

---

## 5. Accessibility baseline

The normative a11y floor for every segment: the kit's rules, plus the ledger's hard-won ones. The standing
findings trail is `docs/reports/2026-08-07-xstockstrat-ui-audit.md` (§§1–4) — read that report as the
evidence log of the UI before feature 391.

1. **Targets are 44 px or more.** Every control a finger can hit — button, link in a row, tab, breadcrumb
   item — has a 44 px hit area (`min-h-11`), on every width.
2. **Labels are visible.** A form control has a visible, programmatically associated label — a
   `placeholder` is **not** a label — and there are no tooltips: what a tooltip would say is on the page.
   An icon-only button carries `aria-label` **and** `title` (the shell's copilot toggle is the reference).
3. **Accessible names are unique per row/instance.** In any list/repeat UI, index the name
   (`` `output name ${i}` ``, `` `Strategy for ${symbol}` ``) — a hardcoded label repeated across rows
   collides for `getByLabel()` and screen readers alike (the single most severe recurring class in the
   audit). A landmark's name is unique on its page.
4. **Errors announce; active state is conveyed.** An error notice is the kit's `Alert`; the current nav
   entry and the last breadcrumb item carry `aria-current="page"`; toggles use `aria-pressed`. A colour
   never carries a state alone — the word says it (§1).
5. **ARIA must be valid on its role.** Don't put `aria-selected` on `role="button"` (valid only on
   `option`/`row`/`tab`/`gridcell`/`treeitem`) — browsers drop it silently.
6. **Hide off-mode UI with `hidden`/`display:none`, never off-screen positioning.** Off-screen content
   stays in the DOM and the accessibility tree, duplicating the real controls.
7. **Tests assert via role/label locators.** e2e uses `getByRole` / `getByLabel` / `aria-current` /
   `aria-pressed` — accessible names are the kit's selector contract, so write components so those
   locators resolve.
8. **Contrast baseline.** Every one of the kit's contrast pairs passes WCAG AA in all four palettes
   (two build themes × light and dark): `src/styles/themes/themes.test.ts` checks the token values and
   `e2e/palette.spec.ts` the served page. Each of the app's hue tokens reads as text (≥ 4.5:1) on the page
   and on a card. The `series-1`…`series-12` tokens meet 3:1 on card and page, and carry
   distinguishability floors, in CIEDE2000: under simulated deuteranopia and protanopia, adjacent
   entries differ by ≥ 10 and every other pair by ≥ 5; under normal vision every pair differs by ≥ 10
   (feature 342, now per mode). The staging contrast deviations once recorded here are superseded by
   feature 391.
9. **No new motion.** The kit's sheet motion is the only animation, and none under reduced motion.

---

## 6. Icons & typography components

- **One icon library: `@lucide/svelte`**, imported per icon (`@lucide/svelte/icons/<name>`). Don't
  introduce a second. A decorative icon is `aria-hidden="true"`.
- **`StatTile` / `Stat`** (`src/lib/components/`) are the canonical metric tiles (mono + `tabular-nums`,
  tone-coded from the hue tokens). Use them instead of re-styling a heading.

---

## 7. Testing hooks & non-goals

- **Fixtures come from the canonical home** (`e2e/fixtures/*.ts` + `INVENTORY.md`, auth via
  `e2e/helpers/auth.ts`) — Constitution **C-12/C-13**; see `docs/patterns/test-data-inventory.md`.
- **e2e is the a11y and behavior contract** (role/label locators, chromium in CI), run against the built
  server; `e2e/palette.spec.ts` and `e2e/theme.spec.ts` hold the palette and the theme, per build theme.
- **Explicit non-goals (today):** no visual-regression/snapshot baseline, no jsdom component tests (the
  vitest layer is logic-only, node environment, coverage scoped to `src/lib/**`). Adding either is a
  future feature, not an ambient expectation.

---

## 8. Coverage audit — durable acceptance vs. e2e (read-only)

**Finding:** `xstockstrat-ui` has broad Playwright e2e coverage of real behavior, but almost none of it
is captured as a **durable, promoted business-rule guarantee**. The durable per-service suite
(`services/xstockstrat-ui/acceptance/*.feature`) holds only **two** files, both partial. Durable
suites are **promotion-only** (Constitution **C-16**; `docs/sdd/business-rules/CLAUDE.md`: "never
hand-author a rule here") — so the gap below is closed by promoting each module's already-passing e2e
behavior through the SDD pipeline (a feature's reviewed `acceptance.feature` → `/sdd-spec` trace →
promotion at launch), **not** by hand-writing `.feature` files. Route the gaps to `/sdd-qa gaps` and the
owning feature's SDD flow.

> The e2e column names the specs of the 2026-08-07 audit. Feature 391 rewrites the suite page by page
> under `services/xstockstrat-ui/e2e/`, so read a name as the behaviour it covered, not as a file.

| Segment · module | e2e coverage (exercised today) | Durable acceptance suite? | Gap → route |
|---|---|---|---|
| trader · orders / order detail | `trader/orders`, `order-form`, `order-ticket`, `order-intent`, `order-parity` | none | promote via owning order features |
| trader · positions / exposure | `trader/positions`, `positions-reconciliation`, `valuation-parity` | none (breadcrumb-only via feature 155) | `/sdd-qa gaps` |
| trader · position detail | `trader/position-detail`, `symbol-section-nav` | none | promote via feature 083/125 |
| trader · accounts | `trader/account-selector`, `offline-accounts`, `offline-pnl` | none | promote via feature 157 / 240 |
| trader · portfolio | `trader/portfolio` | none | promote via feature 042 |
| trader · dashboard / alert stream | `trader/alert-stream`, `chart-panel`, `live-strategies` | none | `/sdd-qa gaps` |
| insights · opportunities | `insights/opportunities` | **partial** — `watchlist-opportunity-signal-cues.feature` (AC-9..12) | extend on next touch |
| insights · watchlists | `insights/watchlists` | **partial** — `watchlist-opportunity-signal-cues.feature` (AC-1..6, 13) | extend on next touch |
| insights · signal detail (`market/[symbol]`) | (via opportunities / symbol nav) | none | promote via feature 083 |
| insights · strategies | `strategy-analytics`, `strategy-authoring`, `strategy-ownership` | none | `/sdd-qa gaps` |
| insights · formulas | `insights/formulas`, `formula-deletion` | none | `/sdd-qa gaps` |
| insights · screener | `insights/screener` | none | `/sdd-qa gaps` |
| insights · pnl-patterns | `insights/pnl-patterns` | none | promote via feature 042 |
| insights · backfills | `insights/backfills` | none | `/sdd-qa gaps` |
| config-ui · namespaces | `namespace-nav`, `value-persists-after-save`, `reason-capture`, `env-mode-switcher`, `env-gate`, `secret-editing`, `edit-focus`, `namespace-editor-rows` | none | promote via feature 147 |
| config-ui · sources | `config-ui/sources` | none | `/sdd-qa gaps` |
| config-ui · audit | `config-ui/audit` | none | `/sdd-qa gaps` |
| config-ui · fundamentals-scan | `config-ui/fundamentals-scan` | **partial** — `fix-fundamentals-signal-producer.feature` | extend on next touch |
| accounts · authorized-apps | `accounts/authorized-apps` | none | promote via feature 051 |
| accounts · mcp-tools | `accounts/mcp-tools` | none | `/sdd-qa gaps` |
| accounts · profile | `accounts/profile` | none | `/sdd-qa gaps` |
| cross-cutting · a11y / nav / mobile / states | `nav-reachability`, `breadcrumb`, `mobile*`, `non-happy-states`, `copilot`, `auth` | none (platform-wide) | promote a11y baseline (§5) via a feature's `acceptance.feature` → `platform.feature` |

> The a11y baseline in §5 is the strongest candidate for a first cross-cutting promotion: it is uniform
> across every route and already asserted by role-based e2e. It enters `platform.feature` **only** as a
> promoted scenario from a feature that carries it — see the note above.

---

## 9. Known deviations / convergence backlog

Documented, not fixed here (docs-only PR). Each is a real current inconsistency with an evidence trail
and a target convention; converge it through `/sdd-triage` (confirmed defects) or `/sdd-story` +
`/sdd-design` (capability-shaped convergence), per the repo's SDD entry-point rule.

| # | Deviation | Evidence | Target convention | Route |
|---|---|---|---|---|
| a | Three icon libraries coexisting | — | superseded by feature 391: one library, `@lucide/svelte` (§6) | none |
| b | `StatTile`'s `loss` tone is `text-destructive` where `text-sell` is the role | `src/lib/components/StatTile.svelte` | tones map to the `--buy`/`--sell`/`--paper` hues (§1) | `/sdd-triage` |
| c | A second shell-composition pattern in `config-ui` | — | superseded by feature 391: one `AppShell` in `src/routes/(app)/+layout.svelte` (§3) | none |
| d | Error/empty state markup hand-rolled, with no `role="alert"` | audit §4 | superseded by feature 391: the kit's `Alert` and `EmptyState` (§4) | none |
| e | Colliding `aria-label`s (RuleEditor/ComponentEditor/Screener) and missing accessible names (alert bell, Backfills selects, unlabeled inputs, invalid `aria-selected`) | audit §§1–2 | §5 rules 2–5 (visible labels, unique indexed names, valid ARIA); re-check each page as it is ported | `/sdd-triage` (Track C bug fix) |
| f | No toast/notification system | — | superseded by feature 391: the kit's `toast` (§4) | none |
| g | Staging theme contrast shortfalls | — | superseded by feature 391: all four palettes pass the kit's pairs (§5 item 8) | none |
| h | Default-palette utilities in feature code | — | superseded by feature 391: the files that held them are gone; §1 binds every ported page | none |

---

## Cross-references

- `docs/patterns/test-data-inventory.md` — fixture homes (C-12/C-13)
- `docs/reports/2026-08-07-xstockstrat-ui-audit.md` — the standing a11y/consistency findings trail
- `docs/sdd/constitution.md` — **C-17** (this doc's binding index), **C-10 / C-12 / C-13 / C-14 / C-16**
- `docs/sdd/business-rules/CLAUDE.md` — why durable acceptance suites are promotion-only
