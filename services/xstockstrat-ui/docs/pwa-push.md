# xstockstrat-ui — PWA & Push Notifications (feature 165)

The UI is an installable PWA that can receive OS-level Web Push notifications even when closed.

- **Served at the domain root** (the app has no base path): `manifest.webmanifest` comes from the dynamic route
  `src/routes/manifest.webmanifest/+server.ts` (`display: standalone`, `start_url: /trader`, 192/512 +
  maskable icons, `theme_color`/`background_color` = the build theme's background, feature 307); the
  three `icon-*.png` and a hand-written `sw.js` are in `static/`.
- **`sw.js`** handles `push` (always `showNotification` — the `userVisibleOnly` obligation — with a
  fallback on parse failure, and a deterministic `tag` for OS coalescing) and `notificationclick`
  (focus an existing window or open one). Its two decisions (parse-with-fallback, focus-vs-open) are
  the pure, unit-tested helpers in `src/lib/swHelpers.ts`, mirrored (inlined) into `sw.js` because a
  service worker can't import from the app bundle.
- **The root layout** (`src/routes/+layout.svelte`) registers `/sw.js` at root scope, covering
  all four segments and the sign-in page.
- **Enable/disable control** at `/accounts/notifications` (the `Notifications` entry of `NAV` in
  `src/lib/nav.ts`, Settings group). The push switch requests permission, subscribes via the
  Push API with the VAPID **public** key, and calls `notifyClient.registerPushSubscription` /
  `unregisterPushSubscription`. Its four states (unsupported/blocked/enabled/default) use the kit's
  components (C-17). It needs JavaScript (a browser API).
- **Alert inbox** (feature 203): the same page renders the inbox (`notifyClient.listAlerts`/`markAlertRead` via the
  `/trader/api` BFF `forward()`), its list a query under the `['alerts']` prefix; "Mark all read" covers only the loaded page.
- **Bell** (feature 344): `src/lib/components/AlertBell.svelte` is rendered once, in the shell's `actions` snippet
  (`src/routes/(app)/+layout.svelte`), so it is on every page of every segment. Its stored-unread list
  (`listAlerts({ unreadOnly: true, limit: 50 })`) is a query on
  `ALERT_UNREAD_COUNT_KEY`; the badge is that list merged with streamed alerts (feature 339). Every mark-read path —
  alert page, inbox, bell row and Clear all — calls `invalidateAlertReadModels` (`src/lib/alertShared.ts`), which
  cancels then invalidates the `['alerts']` prefix (a plain invalidate reuses an in-flight first fetch that predates the
  mark). The signed-in app has one query cache (made in `src/routes/(app)/+layout.svelte`), so a segment switch keeps it.
  Every open tab holds one `StreamAlerts` stream and runs the unread query — accepted.
- **Alert page** (feature 344): `/accounts/notifications/<alert_id>` calls `GetAlert`
  through the `traderBff` `forward()`, and marks the server-returned id read only after a successful load, as a
  browser mutation after mount — never in a `load`, which link preloading would run on hover (a failed
  mark-read is silent, `meta: { errorHandled: true }`). `Code.NotFound` renders "Alert not found"; any other error
  "Could not load alert". It is linked from the inbox row title, the bell sheet's row title
  and the Web Push payload `url` that notify sets, which `notificationclick` opens.
- **BFF**: `traderBff` `registerPushSubscription`/`unregisterPushSubscription` are plain `forward()`s —
  the notify service resolves the subscription owner from the propagated `x-user-id` header
  (`backendHeaders`, applied by `forward`; the request body carries no `user_id`), matching the
  header-identity convention (#1040/#1041, C-03); unregister is by endpoint only. The `/accounts` page reuses the
  root-relative `notifyClient` (`/trader/api`) per the "Sanctioned exception" (four facts re-verified).
- **`VAPID_PUBLIC_KEY`** crosses server→client as data of the `/accounts` layout's server `load` (as
  `AGENT_PUBLIC_URL` does) — never a build-time public variable. The
  private key is notify-only.
- **iOS** requires adding the app to the Home Screen before Web Push works (standard behavior; not
  separately engineered).
