# xstockstrat-ui — PWA & Push Notifications (feature 165)

The UI is an installable PWA that can receive OS-level Web Push notifications even when closed.

- **Served at the domain root**: `manifest.webmanifest` comes from the route
  `src/routes/manifest.webmanifest/+server.ts` (`display: standalone`, `start_url: /trader`, 192/512 +
  maskable icons, `theme_color`/`background_color` = the build theme's background, feature 307); the
  three `icon-*.png` are in `static/`. `/sw.js` is the route `src/routes/sw.js/+server.ts`, which serves the
  hand-written `worker.js` beside it with `Cache-Control: no-cache` (the static handler sets no such header).
- **`sw.js`** handles `push` (always `showNotification` — the `userVisibleOnly` obligation — with a
  fallback on parse failure, and a deterministic `tag` for OS coalescing) and `notificationclick`
  (focus an existing window or open one). Its two decisions (parse-with-fallback, focus-vs-open) are
  the pure, unit-tested helpers in `src/lib/swHelpers.ts`, mirrored (inlined) into `worker.js` because a
  service worker can't import from the app bundle.
- **Registration**: the root layout (`src/routes/+layout.svelte`) registers `/sw.js` at root scope after mount,
  so on every page, sign-in included.
- **Enable/disable control** at `/accounts/notifications` (`notifications/PushToggle.svelte`): it requests
  permission, subscribes via the Push API with the VAPID **public** key, and calls
  `notifyClient.registerPushSubscription` / `unregisterPushSubscription`. Its four states
  (unsupported/blocked/enabled/default) are a sentence, an `Alert` and the kit `Switch` with its state in words
  (C-17). A browser API, so the page needs JavaScript and says so without it (`NeedsJavaScript.svelte`).
- **Alert inbox** (feature 203): the same page lists the alerts (`notifyClient.listAlerts`/`markAlertRead` via the
  `/trader/api` BFF `forward()`; no REST handler exists, so it is not loaded on the server), a query on
  `['alerts', 'list']` (`src/lib/client/useAlerts.ts`); "Mark all read" covers only the loaded page.
- **Bell** (feature 344): `src/lib/components/AlertBell.svelte` is in the shell, so it is on every page. Its
  stored-unread list (`listAlerts({ unreadOnly: true, limit: 50 })`) is a query on `ALERT_UNREAD_COUNT_KEY`; the
  badge is that list merged with streamed alerts (feature 339). Every mark-read path — alert page, inbox, drawer
  row and Clear all — calls `invalidateAlertReadModels` (`src/lib/alertShared.ts`), which cancels then invalidates
  the `['alerts']` prefix (a plain invalidate reuses an in-flight first fetch that predates the mark). The bell
  refetches on window focus and retries once (`queryClient.ts` defaults). Every open tab holds one `StreamAlerts`
  stream and runs the unread query — accepted.
- **Alert page** (feature 344): `/accounts/notifications/<alert_id>` (`notifications/[alert_id]/+page.svelte`)
  calls `GetAlert` through the `traderBff` `forward()` from the browser, and marks the server-returned id read
  only after a successful load, never in a `load` (a hover would preload it); a failed mark-read is silent
  (`meta: { errorHandled: true }`). `Code.NotFound` renders "Alert not found"; any other error "Could not load
  alert". It is linked from the inbox row title, the drawer row title (the drawer closes when the page changes)
  and the Web Push payload `url` that notify sets, which `notificationclick` opens.
- **BFF**: `traderBff` `registerPushSubscription`/`unregisterPushSubscription` are plain `forward()`s —
  the notify service resolves the subscription owner from the propagated `x-user-id` header
  (`backendHeaders`, applied by `forward`; the request body carries no `user_id`), matching the
  header-identity convention (#1040/#1041, C-03); unregister is by endpoint only. The `/accounts` page reuses the
  root-relative `notifyClient` (`/trader/api`) per the "Sanctioned exception" (four facts re-verified).
- **`VAPID_PUBLIC_KEY`** crosses server→client as page data from `src/routes/(app)/accounts/+layout.server.ts`
  (with `AGENT_PUBLIC_URL`), read from the runtime environment on each request. The private key is notify-only.
- **iOS** requires adding the app to the Home Screen before Web Push works (standard behavior; not
  separately engineered).
