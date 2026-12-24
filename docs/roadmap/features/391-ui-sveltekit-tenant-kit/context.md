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
