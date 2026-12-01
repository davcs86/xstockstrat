# Recon: fix-notify-streamalerts-and

**Created**: 2026-11-30
**From**: product-spec.md
**Tree**: feature/fix-notify-streamalerts-and@2b52e132c (detached `origin/feature/fix-notify-streamalerts-and`); the discovery digests were UNSTAMPED, and every `path:line` below was re-grepped at this tree
**Affected services**: xstockstrat-notify (provider), xstockstrat-ui (consumer: `AlertStream.tsx`, `traderBff.ts`, e2e mock-backend)

---

## Objective

notify's `StreamAlerts` and `AcknowledgeAlert` take the caller from the request-body `user_id`.
An empty or foreign body value lets a stream receive other users' targeted alerts, and lets an acknowledge write
`acknowledged_by` with any id on any alert. The fix moves both RPCs onto the header-only owner model
(NOTIFY-5, as in `GetAlert`/`ListAlerts`). A missing `x-user-id` gets code 3, `AcknowledgeAlert`
gets the `GetAlert` visibility predicate (a missing, not-visible or malformed id gets code 5), and the two body `user_id` fields are marked
`[deprecated = true]` without being removed (FR-1..FR-6).

## Codebase Map

- **`xstockstrat-notify`** (Node.js / TypeScript)
  - Handler/servicer: `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts`
    - `streamAlerts(call)` — `notifyServiceImpl.ts:169`. It is a sync server-stream handler with no callback. The body filter is `userId: req.userId ?? ''` (around `:174`), and the subscriber is registered before any check by `this.subscribers.set(subId, subscriber)` at `:180`.
    - `acknowledgeAlert(call, callback)` — `notifyServiceImpl.ts:196`. It runs an unscoped `UPDATE notify.alerts SET acknowledged = true, acknowledged_by = $1, acknowledged_at = NOW() WHERE alert_id = $2` (`:199`) bound to `[call.request.userId, call.request.alertId]` (`:200`). It always answers `{success:true}` and answers `{code: 13}` on a DB error.
    - `matchesSubscriber(alert, sub)` — `notifyServiceImpl.ts:399`. This is the root cause: `if (sub.userId && alert.targetUserId && alert.targetUserId !== sub.userId)` (`:400`) skips the owner check when `sub.userId` is empty. With a non-empty header-derived `userId`, the same predicate already gives "target equals caller, or untargeted".
    - `emitAlert` builds `targetUserId: req.targetUserId ?? ''` (`:115`), so an empty target means untargeted. The fan-out loop calls `matchesSubscriber` at `:125`.
    - `ALERT_ID_RE` (uuid regex) — `notifyServiceImpl.ts:17`.
    - Eviction emits a stream error through `sub.call.emit('error', { code: 8, details: 'slow consumer evicted' })` (`:132`).
    - `markAlertRead` keeps a body fallback (`:215`, NOTIFY-7). It is out of scope and must not be copied.
  - Last migration: `005_email_outbox.up.sql` (`services/xstockstrat-notify/migrations/`). No migration is needed. `001_notify_alerts.up.sql:7` declares `alert_id UUID PRIMARY KEY`, and `:13` declares `target_user_id TEXT` (NULL means broadcast). `:17-19` declare `acknowledged` / `acknowledged_by` / `acknowledged_at`, one per alert.
  - Config-read pattern: not touched. No config key is involved.
  - Proto: `packages/proto/notify/v1/notify.proto`:
    - `:91` is `StreamAlertsRequest.user_id = 1` with the stale comment `// filter by user; empty = all`.
    - `:99` is `AcknowledgeAlertRequest.user_id = 2`.
    - `:107` is the precedent: `string user_id = 1 [deprecated = true]; // DEPRECATED: ignored; the owner is resolved from the x-user-id header.`
  - Docs:
    - `services/xstockstrat-notify/docs/context-constitution.md:17` (NOTIFY-5) names only `RegisterPushSubscription` and `ListAlerts`.
    - `:19` (NOTIFY-7) is the MarkAlertRead body-fallback contrast.
    - `services/xstockstrat-notify/CLAUDE.md:33` says "Alert matching: by `user_id`, `categories[]`, `severities[]`", which goes stale after the fix.
- **`xstockstrat-ui`** (Next.js)
  - BFF StreamAlerts: `services/xstockstrat-ui/src/lib/traderBff.ts:97-102`. It calls `requireSession`, then `notifyClient.streamAlerts({ ...req, userId: claims.user_id }, { headers: backendHeaders(claims, ctx), signal })`.
  - `backendHeaders` sets `[HEADER_USER_ID]: claims.user_id` (`services/xstockstrat-ui/src/lib/bffShared.ts:52`), so the header is already sent.
  - Browser caller: `services/xstockstrat-ui/src/components/shared/AlertStream.tsx:76`. It sends filters only (no `userId`).
  - e2e mock: `services/xstockstrat-ui/e2e/mock-backend.ts:714`, `async *streamAlerts(_req, ctx)`. It ignores the request, yields `ALERT_STREAM_ALL`, and has no user filtering.
  - `AcknowledgeAlert`: no caller in `services/xstockstrat-ui/src`, `services/xstockstrat-ui/e2e` or `services/xstockstrat-agent`. A repo-wide grep over `services/**/*.{ts,tsx,py,go}` matched only `notifyServiceImpl.ts`.

## Patterns to REUSE

- **Header-only owner read** → reuse `(call.metadata?.get?.('x-user-id')?.[0] ?? '').toString()` + `callback({ code: 3, message: 'x-user-id header required' })`. Examples: `getAlert` at `notifyServiceImpl.ts:281-285` and `listAlerts` at `:241-243`. Do **not** reuse `markAlertRead`'s `|| call.request.userId` form at `:215`.
- **AcknowledgeAlert visibility + not-found** → reuse `getAlert`'s order:
  1. Read the header (missing → code 3).
  2. Check `ALERT_ID_RE` (`:287`; malformed → code 5, `'alert not found'`). This must run before the query: `alert_id` is `UUID` (migration `001:7`), so a malformed value would otherwise raise a 22P02 and come back as code 13.
  3. Apply the predicate `(target_user_id = $1 OR target_user_id IS NULL)` (`:295`).
  4. Return code 5 when no row matches.

  For an UPDATE, the last step means `rowCount === 0` → code 5.
- **StreamAlerts owner predicate** → keep `matchesSubscriber` (`:399-401`) and give it a header-derived `userId`. With a non-empty `userId` it already delivers "target equals caller or untargeted", so no predicate rewrite is needed (FR-1).
- **Stream rejection mechanism** → no existing notify stream handler rejects at open. The only in-file stream-error emission is the eviction path, `call.emit('error', { code, details })` (`:132`). ledger `fails.md` 2026-11-20 (fix-notify-stream-contract) records that on `@grpc/grpc-js` 1.14.7 only `call.emit('error', {code, details})` reliably delivers a status trailer; `destroy()` does not. The design must name the exact call. The reject must happen **before** `subscribers.set` (`:180`) so no subscriber or gauge increment exists.
- **Proto deprecation** → copy `notify.proto:107` verbatim in form onto `:91` and `:99`, then regenerate with `./scripts/buf-gen.sh` (C-09).
- **Unit-test templates**:
  - `metaCall(userId|null, request)` at `services/xstockstrat-notify/src/__tests__/notifyServiceImpl.test.ts:538` builds header and no-header calls.
  - The `getAlert` no-header case at `:1312` (`callGetAlert(pool, metaCall(null, {...}))`) is the closest template.
  - `registerSubscriber(impl)` at `:328` is the stream-subscriber helper.

## Existing Business Rules (preserve / extend)

- **PRESERVE** `@AC-3 @regression @feature-312` "ListAlerts without x-user-id is rejected and a body userId is ignored" (`services/xstockstrat-notify/acceptance/fix-read-path-owner-trust.feature`) — the NOTIFY-5 header-only model that StreamAlerts and AcknowledgeAlert adopt; ListAlerts is not modified.
- **PRESERVE** `@AC-1 @regression @feature-316` "a severity-filtered subscriber receives alerts matched by the string enum form" (`services/xstockstrat-notify/acceptance/fix-notify-stream-contract.feature`) — the owner filter must not alter severity/category matching.
- **PRESERVE** `@AC-2 @regression @feature-316` "a subscriber whose stream stops draining is evicted" (`services/xstockstrat-notify/acceptance/fix-notify-stream-contract.feature`) — backpressure eviction is unchanged.
- **PRESERVE** `@AC-32 @FR-10 @feature-294` "A failed stream write evicts the subscriber visibly" (`services/xstockstrat-notify/acceptance/signal-map-instrumentation.feature`) — the `notify.stream.subscribers` gauge and eviction counters stay correct; a header-rejected stream registers no subscriber.
- **PRESERVE** `@AC-1 @FR-1 @regression @feature-242` "An untargeted alert is not Web-Pushed to any non-admin user's devices" (`services/xstockstrat-notify/acceptance/fix-push-untargeted-broadcast.feature`) — untargeted alerts must still reach in-process StreamAlerts subscribers (header-only filter still delivers `target_user_id` empty).
- **PRESERVE** `@AC-5 @FR-4 @feature-203` "Read state and acknowledged state are independent" (`services/xstockstrat-notify/acceptance/alert-read-unread-persistence.feature`) — `acknowledged` stays a single per-alert flag, independent of read state.
- **PRESERVE** `@AC-2 @FR-1 @feature-203` "A broadcast alert is unread for one user and read for another" (`services/xstockstrat-notify/acceptance/alert-read-unread-persistence.feature`) — broadcast alerts stay visible to all; this is the visibility predicate AcknowledgeAlert reuses.
- **PRESERVE** `@AC-5 @FR-1 @regression @feature-271` "The alert stream is not cut off by the unary default deadline" (`services/xstockstrat-ui/acceptance/fix-ui-transport-hardening.feature`) — the /trader alert stream (BFF `streamAlerts` with forwarded `x-user-id`) must keep working with no UI change.
- **PRESERVE** `@AC-9 @FR-5 @regression @feature-196` "request-only dead fields stay server-ignored" (`docs/sdd/business-rules/platform.feature`) — body `user_id` stays on the wire and is ignored; supports FR-6.
- **PRESERVE** `@AC-5 @FR-4 @regression @feature-196` "deprecating a response field never changes the proto schema" (`docs/sdd/business-rules/platform.feature`) — the FR-6 proto edit must be annotation-only (no field removal or renumbering, no `reserved`).
- **PRESERVE** `@AC-5 @FR-5 @feature-210` "Header-propagation semantics are unchanged beneath mTLS" (`docs/sdd/business-rules/platform.feature`) — the trusted `x-user-id` source for both RPCs.
- **PRESERVE** `@AC-2 @regression @feature-312` "Broker-account identity is never filed under a placeholder owner" (`docs/sdd/business-rules/platform.feature`) — cross-service precedent for rejecting a missing `x-user-id`; not touched by 378.
- no existing acceptance suite for xstockstrat-ui covers AcknowledgeAlert; no UI or agent caller of it exists (per the spec).

No **EXTEND** and no **CHANGE** rows. The two new behaviors (header-only StreamAlerts, and header-only
AcknowledgeAlert with an owner check) are covered by no existing `@AC`, so the feature's `@AC-1`…`@AC-6` are
additive. Because there is no CHANGE, no operator sign-off is needed under the standing design-gate authorization.
Coverage gaps carried from scenario-recon:
- `platform.feature` lines 796-2951 were keyword-scanned only.
- `webhook-fanout-callback.feature` and `notify-external-fanout.feature` were not opened. They cover external fanout, outside both RPCs.

## Dependencies

- **Proto/RPC**: `notify.v1.StreamAlertsRequest.user_id` (field 1, `notify.proto:91`) and `notify.v1.AcknowledgeAlertRequest.user_id` (field 2, `notify.proto:99`) get `[deprecated = true]` plus a comment. The change is annotation-only: no renumbering or removal, and `buf breaking` should pass. It is not the breaking-proto gate. The stubs in `packages/proto/gen/` must be regenerated in the same step (CI `proto-freshness`).
- **Migration**: none (next would be `006` in `services/xstockstrat-notify/migrations/`; not needed).
- **Config keys**: none.
- **Inter-service edges**: no new edges. The existing edge is `xstockstrat-ui` BFF → `xstockstrat-notify` `StreamAlerts` (gRPC), which already forwards `x-user-id` (`bffShared.ts:52`). `AcknowledgeAlert` has no in-repo caller.
- **New env vars / ports**: none.

## Risks / Not-found

1. **Stream-reject mechanism is a design decision.** No existing notify stream handler rejects at open.
   - Candidates are `call.emit('error', {code: 3, details})` (the proven eviction form, `:132`) or `call.destroy(...)`.
   - ledger `fails.md` 2026-11-20 (fix-notify-stream-contract) records that `destroy()` sends no status on grpc-js 1.14.7.
   - Design must pick the call and pin the wire status with the existing raw-http2 test harness (`notifyServiceImpl.test.ts:950-966`), not by its name (F-04).
2. **Existing test call sites break under header enforcement.** notify's `test` script is `tsc && node --test dist/__tests__/*.test.js` (`package.json:11`). These call sites supply no `x-user-id` and will start getting code 3, so they must change in the same step as the handler (ledger `fails.md` 2026-11-04 fix-push-untargeted-broadcast: test call-site edits go with the signature/behavior change):
   - `registerSubscriber` (`notifyServiceImpl.test.ts:328-335`, body `userId: 'u-sub'`, no `metadata`).
   - The `streamAlerts` registration tests at `:730`, `:763`, `:784` and `:836`.
   - The raw http2 grpc test at `:950-966`, which sends `userId: ''` and no `x-user-id` header.
   - `webhookWorker.test.ts:770`.
3. **`matchesSubscriber` unit tests build subs with `userId: ''`** (`notifyServiceImpl.test.ts:689-717`). They test the predicate directly. Design decides whether the predicate keeps its `sub.userId &&` short-circuit, which is unreachable after FR-2 because every subscriber now has a non-empty userId. If the predicate is tightened, these fixtures must change too.
4. **No existing `acknowledgeAlert` unit test.** A grep of `notifyServiceImpl.test.ts` found no hit, so `@AC-3..@AC-6` need new tests built on the `getAlert` templates.
5. **Malformed `alert_id` → code 13 trap.** `alert_id` is `UUID` (`001_notify_alerts.up.sql:7`). Without the `ALERT_ID_RE` guard first, `@AC-6`'s malformed row would answer 13, not 5.
6. **Response shape on not-found.** FR-3 needs code 5, not `{success:false}`, while today the handler always answers `{success:true}` (`:202`). No caller exists, so there is no consumer regression, but design should state it.
7. **Partial-tightening trap.** ledger `fails.md` 2026-10-07 (alert-read-unread-persistence): a handler claiming header-only identity must reject a missing identity instead of falling back to the body or running unscoped. Neither RPC may keep a `|| call.request.userId` fallback (the `markAlertRead` form at `:215`).
8. **UI BFF body `userId` spread** (`traderBff.ts:100`) becomes dead once the field is ignored. After regen the TS field is `@deprecated`, so a lint rule could flag it. Rule 3 ("touch only what's required") argues for leaving it. Design decides, and it is not functionally required.
9. **e2e mock-backend open question (product-spec C-14, review warning 3): resolved by recon. No change is needed.** `mock-backend.ts:714` ignores the request and does no user filtering, so there is nothing to mirror. Header-only filtering is covered by notify's own unit tests. The stream-stays-open guarantee (`@AC-5 @feature-271`) is unaffected. Design should record this in `design.md`.
10. **Doc surfaces to update with the code:**
    - NOTIFY-5 row (`services/xstockstrat-notify/docs/context-constitution.md:17`): add `StreamAlerts` and `AcknowledgeAlert`.
    - NOTIFY-7 row (`:19`): the "opposite of" list.
    - `services/xstockstrat-notify/CLAUDE.md:32-33`: "Alert matching: by `user_id`" and "only `MarkAlertRead` keeps the body `userId` fallback".
11. **Not found:**
    - Any UI or agent caller of `AcknowledgeAlert`.
    - Any UI test asserting the BFF sets body `userId` (`bffMetrics.test.ts` / `connectClients.test.ts` were only grepped).
    - An existing stream handler in notify that rejects with code 3.

## Recommended Scope

Advisory and not binding.
1. **proto**: annotate `notify.proto:91` and `:99` (`[deprecated = true]` + ignored comment, replacing `empty = all`), run `./scripts/buf-gen.sh`, `buf lint`, and `buf breaking` (C-09).
2. **service + test (notify, one step)**:
   - `streamAlerts`: header-only owner, reject with code 3 before `subscribers.set`.
   - `acknowledgeAlert`: header → `ALERT_ID_RE` → scoped UPDATE binding the header caller as `acknowledged_by` → `rowCount 0` gives code 5.
   - Update every existing `streamAlerts` test call site to carry `x-user-id`, and add RED tests for `@AC-1..@AC-6`, including the raw-http2 wire-status check for the stream reject.
3. **docs**: NOTIFY-5/NOTIFY-7 rows, notify `CLAUDE.md` Key Design bullets, and the durable acceptance suite under `services/xstockstrat-notify/acceptance/` (C-15/C-16).
4. **UI**: no functional change. Optionally drop the dead body-`userId` spread at `traderBff.ts:100` (design decision), and record the mock-backend no-change resolution.
