# Debate: ui-sveltekit-tenant-kit

One adversarial round (design-adversary, read-only, 2026-12-24) against design.md as first written. Verdict: needs
work; no Floor breach. Each objection and its resolution:

| ID | Sev. | Objection | Resolution in design.md |
|---|---|---|---|
| O-1 | BLOCKER | `requireSession` parses the raw `cookie` header (`bffShared.ts:42`); `event.cookies.set` does not change it, so a rotated session would answer Unauthenticated; two writers risk two `Set-Cookie` | Session handle rewrites the request's `cookie`, deletes `x-user-id`/`x-access-scope`, sets `x-trace-id` on the request handlers receive; cookies are written through `event.cookies` only; AC-7 gains a Connect POST case |
| O-2 | BLOCKER | Form actions through `forward()` skip `createDispatch`'s span, metrics and log, skip router-closure guards (`configUiBff.ts:35-57`, UI-7), and double every write path | Workspace forms submit by a mutation over the existing Connect route; actions only for sign-in and `/accounts`, wrapped in `withBffMetrics` |
| O-3 | MAJOR | `savedAs` reloads SvelteKit data, not the query cache: a saved sheet would leave its list stale | Same as O-2: mutation, then invalidate, `closeDrawer()`, toast |
| O-4 | BLOCKER | SvelteKit's origin check answers 403 before any handler; durable `authelia-sso` @AC-58/@AC-59 need SSO start and logout to apply their own rule | Built-in check off; one handle applies `isSameOrigin` to page actions; SSO start and logout keep theirs; `ORIGIN` set only from an `APP_URL` that `parseAppOrigin` accepts |
| O-5 | MAJOR | 307 replays a POST body into the sign-in action; the kit detects a signed-out save only from a thrown redirect to `/login` | `redirect(303)` for pages, actions and data requests; plain redirect for API paths (durable @AC-77) |
| O-6 | MAJOR | A cached 308 on `/auth/login` loops after a rollback | `/auth/login` stays the sign-in page; `/login` answers 303 to it |
| O-7 | BLOCKER | Behaviour-changing durable scenarios had no recorded sign-off | Listed in design.md § Business Rules Touched; owner sign-off asked before execution |
| O-8 | BLOCKER | The ported theme check fails on the kit's own default token rules, reads one `:root`, and "no value of the other theme" is false for shared tokens | New block-aware check: per selector, the last declaration of each of our tokens equals the selected theme; only tokens that differ between themes are searched for leaks; PWA colour is the theme's dark `--background`, unchanged |
| O-9 | MAJOR | Mapping `HOSTNAME` to `HOST` binds to the container id under local compose | `ENV HOST=0.0.0.0 PORT=3000` in the image, no mapping |
| O-10 | MAJOR | Kit `LoginScreen` has no place for "Remember me" (durable `ui-auth-improvements` @AC-1, UI-8) | An optional `options` snippet on `LoginScreen`, added to kit PR #128 (owner decision asked); the action is wrapped in the sign-in metric; the kit's fixed sentence is used |
| O-11 | MAJOR | `safeReturnTo` is not `safeRedirect` (three prefixes only) | `safeRedirect` kept as is; AC-21's example path corrected |
| O-12 | MAJOR | `toast.failure` for every failed write breaks PATTERNS P3 | `failedSave` in forms, an inline `Alert` for row actions, the toast only for P3's cases |
| O-13 | MAJOR | react-table is also used for paging and row activation | One UI-owned `DataTable` composition over kit `Table`: sort header buttons, paging, a real link in the first cell |
| O-14 | MAJOR | Guards, server entry and constitution wording were in the last steps | Moved to step 1, with a Docker smoke test and a memory reading |
| O-15 | MINOR | `auth.ts`, `ssoErrors.ts`, `ssoTxn.ts`, `restBackendHeaders.ts` are typed on Next request/response; `next.config.js` holds `/` → `/trader` and `no-cache` headers | A cookie adapter named; both behaviours listed as port items |
| O-16 | MINOR | Audit log is not admin-only in the nav today; `FormulaRunResult` plots against an index; body size limit | AC-14 corrected; that chart is UI-owned SVG; `BODY_SIZE_LIMIT` checked against the largest Connect request |

Not broken by the adversary: `createDispatch` is framework-neutral; one `QueryClient` (no colliding keys); UI-12 and
UI-6; the kit `Chart` covers UI-11; in-place replacement.

## Round 2 (design-adversary, 2026-12-24, on the revised design)

Verdict: not clear; no Floor breach. Round-1 items O-5, O-7 and O-10 reopened with new evidence.

| ID | Sev. | Objection | Resolution in design.md |
|---|---|---|---|
| N-1 | BLOCKER | The kit reads a signed-out save only from a redirect to literally `/login` (`save-failure.ts:62`, `load-again.ts:130`); a redirect to `/auth/login` would be toasted as saved | Form-action and data requests are redirected to `/login?redirect=…`, documents and API paths to `/auth/login`; AC-30 added; `loadAgain(load)` is not used (it calls `/api/session`) |
| N-2 | MAJOR | A `Response` returned from `handle` loses `event.cookies` changes, so stale cookies would survive an API redirect | Every redirect is thrown |
| N-3 | MAJOR | The mutation-form contract was undefined: `savedAs`, `once`, `saveFailure`, `postAction` need an action; a sheet's `page.params` are the list's; forms render outside segment layouts; a native GET submit could put a broker key in the URL | One `recordForm` helper; `+page.ts` params; account state above `AppShell`; `method="POST"` and a button disabled until hydrated; AC-32 added |
| N-4 | BLOCKER | Durable scenarios that change were missing from the list | § Business Rules Touched completed; owner sign-off asked on that list |
| N-5 | MAJOR | The 14-day choice beside the SSO button has no place in `LoginScreen` | `ssoOptions` snippet added to kit PR #128 |
| N-6 | MAJOR | Header content had no home | § 3.1 Shell contents |
| N-7 | MAJOR | The shell's Sign out posts a form; `/api/auth/logout` answers JSON | A `/logout` form route; AC-31 added |
| N-8 | MAJOR | e2e, coverage and red-before-green contracts were not in the design; the `acorn` pin | § 7 and § 8 |
| N-9 | MINOR | `--info` undefined; merged dark selectors; false leaks; unset `UI_THEME`; `theme-color` | § 5 |
| N-10 | MINOR | `no-cache` on `sw.js` cannot come from a handle | Served by a route |
| N-11 | MAJOR | AC-20 contradicted the badge decision; stale text; AC-2 titles | AC-20, AC-2, product-spec and the stale lines corrected |

## Round 3 (design-adversary, 2026-12-24)

Verdict: not clear on four majors; no blocker, no Floor breach. Round-1 O-5's "plain redirect for API paths" is
superseded by N-2 (every redirect is thrown). All framework claims in this round were read from the installed
`@sveltejs/kit` 3.3.1 source.

| ID | Sev. | Objection | Resolution |
|---|---|---|---|
| T-1 | MAJOR | The pending-link cookie is scoped to `/accounts/api/sso`; a server-loaded `/accounts/sso` page would never receive it | `/accounts/sso` keeps calling its API from the browser, as today; FR-10 says so |
| T-2 | MAJOR | The order ticket is an inline panel on three pages and durable scenarios pin it there; the kit says a form on a workspace opens in a sheet | Owner decision 15: the ticket opens in a sheet; six scenarios reworded |
| T-3 | MAJOR | No path from a `Menu.Item` to a sheet: `DrawerHost` opens on link clicks only, and the link leaves with the menu | `openDrawer(href, title, { from })` added to kit PR #128 |
| T-4 | MAJOR | AC-30 could not pass: a revoked but unexpired access token is still valid at the UI, and an enhanced action's redirect is a 200 with a JSON redirect | AC-30 reworded |
| T-5 | MINOR | `/login` and `/logout` missing from the handle's exemptions | § 2 |
| T-6 | MINOR | Origin-check mode and option unnamed | § 2: `'if_present'`, `csrf.trustedOrigins` |
| T-7 | MINOR | Where the `QueryClient` lives; server-formatted dates | § 3 |
| T-8 | MINOR | h1 and dialog titles | AC-2, AC-18, § Business Rules Touched |
| T-9 | MINOR | The kit's field is "Username"; today's is "Email" | Owner decision 16: `usernameLabel` added to the kit; AC-21 uses an email |
| T-10 | MINOR | A pinned contrast ratio needs a mode | Table row added |
| T-11 | MINOR | Page layouts not mapped | § 4.1 |
| T-12 | MINOR | `NODE_ENV`, `SHUTDOWN_TIMEOUT` | § 8 |
| T-13 | MINOR | Step 1 could not be green with the old sources present | § 9 |
| T-14 | MINOR | Stale text in product-spec, recon and this file | corrected |

Confirmed in this round: N-1's two-target redirect (an enhanced action receives a JSON redirect that the kit reads
as signed out; a data request likewise; a no-JS post goes straight to `/auth/login`), N-2, N-5 to N-10; streaming
cancels on disconnect; a route-served `sw.js` has root scope; no security header is lost; endpoint origin checks are
no weaker than today.

## Round 4 (design-adversary, 2026-12-24)

Verdict: not clear on two majors, both text fixes; no blocker, no Floor breach. T-1 and T-3 to T-14 confirmed closed.

| ID | Sev. | Objection | Resolution |
|---|---|---|---|
| F-1 | MAJOR | `?symbol=` alone cannot say which ticket a sheet is: the symbol page's (locked symbol, no offline record, confidence sizing) or the plain one; either single rule breaks a durable scenario | § 4: the symbol page links with `&from=symbol`; both parameters come from the page's `load`; confidence is derived again, not carried |
| F-2 | MAJOR | Dropping the global mutation-error fallback breaks durable `fix-ui-trader-feedback` @AC-10, which was not on the sign-off list | The `MutationCache` fallback and `meta.errorHandled` stay; it shows through the kit's failure toast |
| F-3 | MINOR | `recordForm` could move a person who closed the sheet mid-write | `stillAt` check |
| F-4 | MINOR | In a sheet the ticket must name its account and mode; `clientOrderId` must outlive a remount; the success toast keeps its details | § 4 |
| F-5 | MINOR | The gRPC mock cannot arrange some Givens | § 7 lists the additions |
| F-6 | MINOR | "no page is added"; config-ui tables at list width; a stale opening line | corrected; three config-ui pages are fluid |
| F-7 | MINOR | Kit: the empty-field message ignored `usernameLabel` | fixed in kit PR #128 |
| F-8 | MINOR | Open Risks omitted delivery facts | O-2 extended; O-6 and O-7 added |

Confirmed in this round: `/trader/orders/new` does not collide with `/trader/orders/[id]` (static routes sort first,
in SvelteKit and in `drawerRoutes`); every input the ticket takes can reach a sheet page once `from` is carried;
`/accounts/api/sso*` fetches still redirect to `/auth/login`; the concrete values in AC-4, AC-7, AC-19, AC-21 and
AC-22 match the code and the kit's fixed sentences.

## Round 5 (design-adversary, 2026-12-24): completeness and implementability audit

Verdict: **clear to approve**. No blocker, no major, no Floor breach; twelve one-sentence fixes, all applied in
`design.md` § 4.2, § 4.1, § 7 and § 8.

| ID | Finding | Where fixed |
|---|---|---|
| V-1 | `withBffMetrics` would record a successful sign-in as 500 when the action throws its redirect | § 4.2 Metrics on actions |
| V-2 | Three of four clickable rows act in place; Exposure's detail sheet was not in the design | § 4.2 Rows that act in place |
| V-3 | A config-value sheet would lose `env` and `user` and could write the global row | § 4.2 Scope in the address |
| V-4 | Marking an alert read in a `load` would fire on hover preloading | § 4.2 Marking an alert read |
| V-5 | `/auth/oauth-login` is an authorization step; cross-origin redirects need `external` | § 4.2 |
| V-6 | "Remember me" lost with JavaScript on | § 4.2 |
| V-7 | `no-store` on sign-in pages dropped | § 4.2 No caching of pages |
| V-8 | `recordForm` needed a success target and a refresh on `no-answer` | § 4.2 |
| V-9 | `deadlines` is imported by browser code | § 2 module list |
| V-10 | `require` in telemetry under ES modules | § 4.2 Telemetry |
| V-11 | Toolchain majors unnamed | § 8 |
| V-12 | Chart series names could collide | § 4.2 Chart series |

The audit found all 41 pages and 28 handlers accounted for; the gaps were widths for four pages, five missing
forms, four constitution entries to reword, and the test count (108 files, about 45 needing rework).
