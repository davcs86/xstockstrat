# Design: fix-notify-streamalerts-and

**Created**: 2026-11-30
**Rounds**: 2 (full; termination: approved)
**Approved by**: operator standing authorization @ 2026-11-30 (operator instruction in Claude Code session session_01NpS3HUK8kHaucYF2BrRoae on 2026-11-30: design gate = 'Auto approve, but it should address all warnings in the impl-spec review loop'; auto-approve conditions met: rounds >= 2, no Floor breach, no blocking objection, no CHANGE to an existing `@AC`)
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

Move `StreamAlerts` and `AcknowledgeAlert` onto the header-only owner model (NOTIFY-5) that `GetAlert`
and `ListAlerts` already use. The scope is the notify service only, plus an annotation-only proto change,
docs and tests in the same step. There is no UI code change, no migration and no config key (recon.md
§ Dependencies). Settled decisions D-1..D-9 in `debate.md` bind this approach.

1. **StreamAlerts** (`services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts:169-194`; recon.md § Codebase Map)
   - The first statement reads the owner from the header,
     `const userId = (call.metadata?.get?.('x-user-id')?.[0] ?? '').toString();`. This is the same form as
     `getAlert`/`listAlerts` (`notifyServiceImpl.ts:241`, `:282`; recon.md § Patterns to REUSE).
   - If `userId` is empty, the handler runs `call.emit('error', { code: 3, details: 'x-user-id header required' }); return;`.
     It runs before uuidv4 and `this.subscribers.set` (`:180`), so no subscriber is registered and the gauge
     is not incremented. It is the proven eviction form at `:132` (D-1; recon.md § Risks 1). There is no
     `message` field, no deferral, and no try/catch, because grpc-js always provides `emit` (D-9).
   - Otherwise the subscriber is built with the header `userId`. `req.userId` is never read.
   - `matchesSubscriber` (`:399-401`) becomes `if (alert.targetUserId && alert.targetUserId !== sub.userId) return false;`.
     Dropping the `sub.userId &&` short-circuit makes the predicate fail closed (D-2; recon.md § Risks 3, 7).
2. **AcknowledgeAlert** (`:196-206`) follows the `getAlert` order (`:282-301`; recon.md § Patterns to REUSE):
   - A missing header returns code 3, `'x-user-id header required'`.
   - An id that fails `ALERT_ID_RE` (`:17`, `:287`) returns code 5, `'alert not found'`, with zero queries. The
     guard is needed because `alert_id` is a `UUID` column (`001_notify_alerts.up.sql:7`), so a malformed id
     would otherwise come back as code 13 (recon.md § Risks 5).
   - Otherwise a single UPDATE runs, `UPDATE notify.alerts SET acknowledged = true, acknowledged_by = $1, acknowledged_at = NOW() WHERE alert_id = $2 AND (target_user_id = $1 OR target_user_id IS NULL)`,
     with `[headerUserId, alertId]`. It reuses the visibility predicate at `:295` (D-3).
   - `(result.rowCount ?? 0) === 0` returns code 5, `'alert not found'`. This copies the `:349` precedent and fails
     closed when a driver or stub omits `rowCount` (D-7). Otherwise the reply is `{success:true}`. A DB error stays code 13.
   - Neither RPC has a body-`userId` fallback. The `markAlertRead` `||` form at `:215` (NOTIFY-7) is not copied.
3. **Proto** (`packages/proto/notify/v1/notify.proto:91`, `:99`; recon.md § Dependencies)
   - `StreamAlertsRequest.user_id` (f1) and `AcknowledgeAlertRequest.user_id` (f2) get `[deprecated = true]`. Their
     comment uses the `:107` wording, which replaces the stale `empty = all`. The change is annotation-only: no
     renumbering, removal or `reserved` (D-5).
   - Run `./scripts/buf-gen.sh`, `buf lint` and `buf breaking`, then `pnpm lint` and `tsc` in xstockstrat-ui.
4. **Consumer surface (C-14)**: the /trader alert stream. `AlertStream.tsx:76` calls the BFF, and
   `traderBff.ts:97-102` already forwards `x-user-id` via `backendHeaders` (`bffShared.ts:52`), so the stream
   keeps working with no UI change. Two no-change decisions follow (D-5; recon.md § Risks 8, 9):
   - The BFF body-`userId` spread at `traderBff.ts:100` is left in place. It is dead but harmless, and rule 3 applies.
   - The e2e mock-backend `streamAlerts` (`mock-backend.ts:714`) ignores the request and does no user filtering,
     so there is nothing to mirror. This settles product-spec review warning 3.

   `AcknowledgeAlert` has no in-repo caller, so moving from always-`{success:true}` to code 5 regresses no consumer
   (recon.md § Risks 6).
5. **Docs**
   - `services/xstockstrat-notify/CLAUDE.md:32` becomes: "`ListAlerts`, `GetAlert`, `StreamAlerts` and `AcknowledgeAlert` are header-only (missing `x-user-id` → code 3); only `MarkAlertRead` keeps the body `userId` fallback (NOTIFY-7)."
   - `:33` becomes: "Alert matching: target equals the `x-user-id` header caller or untargeted, plus `categories[]`/`severities[]`."
   - Make the matching edits to NOTIFY-5 (`services/xstockstrat-notify/docs/context-constitution.md:17`) and to the
     NOTIFY-7 "opposite of" list (`:19`).
   - Add the durable suite `services/xstockstrat-notify/acceptance/fix-notify-streamalerts-and.feature` (C-16).
6. **Tests** (in the same step as the handler; the RED test runs first; D-6, D-8, D-9)
   - **RED signature.** The old fixtures have no `metadata` and no `emit`. Under the new handler they fail with
     `TypeError: call.emit is not a function`, not with code 3. This is the expected RED signature (O-7).
   - **The raw-http2 reject test runs before the handler is written.** Record the observed `grpc-status` in
     context.md. If no grpc-status 3 appears, switch to the deferred emit, which is the only R-5 exception.
   - **Helper (O-9).** Extend `registerSubscriber(impl, userId = 'u-sub')` (`notifyServiceImpl.test.ts:328-330`) to build
     `metadata` the way `metaCall` (`:538-543`) does. Reuse it at `:730` and `:784`, use the same shape at `:753-758`
     and at `webhookWorker.test.ts:770`, and add no third helper (R-7).
   - **Existing feature-316 backpressure test (O-8).** Add `'x-user-id': 'u-wire'` to its `session.request` headers at
     `:952-957`; otherwise the `until(subscribers.size === 1)` wait at `:975` times out.
   - **New raw-http2 no-header reject test (O-1, O-2).** It reads `grpc-status` and `grpc-message` from the response
     headers first (trailers-only), then from trailers. It asserts:
     - `grpc-status === '3'`;
     - `decodeURIComponent(grpc-message) === 'x-user-id header required'`;
     - `impl.subscribers.size === 0`;
     - `counterValue(reader,'notify.stream.evictions','reason','stream_error') === 0`;
     - the `notify.stream.subscribers` gauge is unchanged (the `:1026-1028` precedent).
   - **Unit-level `@AC-2` test.** It uses a call mock with a listener-dispatching `emit`, modelled on `stalledCall`
     (`:829-834`). It asserts code 3 and `subscribers.size === 0`.
   - **`@AC-1` test.** Two subscribers with header `user-a`: one with body `userId: ''` and one with body
     `userId: 'user-b'`. Emit alerts targeted at b, targeted at a, and untargeted. Only the a-targeted and untargeted
     alerts are delivered.
   - **`matchesSubscriber` invariant test.** An empty `sub.userId` with a targeted alert gives `false`. The existing
     `:689-717` fixtures (empty `userId` with an untargeted `makeAlert`, `:126` default) are valid as they are and are not edited.
   - **Acknowledge tests use `capturingPool` (`:531`), never `makePool` (`:50-56`) (O-3, O-6).** They assert:
     - the UPDATE text contains `alert_id = $2 AND (target_user_id = $1 OR target_user_id IS NULL)`;
     - `params[0]` is the header value, never the body value `'anyone'` (`@AC-4`);
     - `rowCount` 0 gives code 5 and no success (`@AC-3`, and the nonexistent row of `@AC-6`);
     - a stub that returns no `rowCount` gives code 5;
     - a malformed id and a missing header make zero `pool.query` calls (the malformed row of `@AC-6`, and `@AC-5`).

### Accepted Residuals

- **Broadcast re-acknowledge is last-writer-wins (O-4, D-4).** On a broadcast alert, a second visible caller
  overwrites `acknowledged_by` and `acknowledged_at`. `acknowledged` is one flag per alert
  (`001_notify_alerts.up.sql:17-19`), preserved by `@AC-5 @feature-203`. The defect is still closed, because the value
  is now always an authenticated header caller who can see the alert, never an arbitrary body id. COALESCE
  first-acknowledger-sticky is not adopted.

## Rejected Alternatives

- `R-1` `call.destroy(err)` / `call.end()` for the stream reject — rejected because `destroy()` sends no status on grpc-js 1.14.7 and `end()` sends OK.
- `R-2` A grpc-js server interceptor enforcing x-user-id — rejected because it would gate the ungated `EmitAlert` and the NOTIFY-7 fallback; it needs an allowlist, a larger blast radius.
- `R-3` SELECT-then-UPDATE acknowledge — rejected because it takes two round-trips on a 1-conn direct pool and has a race window.
- `R-4` An `AND acknowledged = false` guard returning code 5 — rejected because it changes behavior beyond the spec and conflates not-visible with already-acknowledged.
- `R-5` A setImmediate/queueMicrotask-deferred stream reject (pre-emptive) — rejected as speculative per C-18; the source shows a synchronous emit is handled. It is allowed only if the RED wire test fails.
- `R-6` A strict `rowCount === 0` check in AcknowledgeAlert — rejected because it fails open (`success:true`) when a driver or stub omits rowCount; `?? 0` matches the `:349` precedent and fails closed.
- `R-7` A third parallel stream-call test helper — rejected because it duplicates `metaCall` and `registerSubscriber` (C-18); extend `registerSubscriber` instead.

Also not adopted (recorded in the round-2 synthesis, not separate `R-n` rows): acknowledge tests built on `makePool`
(they would mask the fail-open path); wrapping the reject emit in try/catch (the TypeError comes only from legacy
test mocks); editing the `:689-717` `matchesSubscriber` fixtures (they stay valid); and COALESCE first-acknowledger-sticky (D-4).

## Open Risks

- [ ] The trailers-only wire status of a synchronous `emit('error')` at stream open has been checked against the grpc-js source but not yet seen on this repo's wire. The RED raw-http2 test is the arbiter and runs before the handler is written; the observed grpc-status is recorded in context.md, and the deferred emit is the fallback — to be addressed at the notify service+test step (RED phase).
- [ ] Open Thread (O-3): visibility/no-change is proven at SQL-shape + rowCount level, not against a live DB. The notify suite has no live-DB harness, and adding one would go beyond C-18 — accepted; to be noted again at the notify service+test step.
- [ ] Broadcast-alert `acknowledged_by` is last-writer-wins on re-acknowledge (accepted residual). Audit consumers that assume it records the first acknowledger could be misled — documented in the notify docs step.
- [ ] Any non-UI caller of StreamAlerts or AcknowledgeAlert without x-user-id metadata now gets code 3. Recon found only the header-bearing UI BFF, and AcknowledgeAlert has no caller — verify with a repo-wide grep at the notify service+test step.
- [ ] Regenerated TS stubs mark `user_id` `@deprecated`, and a future lint rule could flag `traderBff.ts:100` — addressed by running `pnpm lint` and `tsc` for xstockstrat-ui at the proto step.
- [ ] If any streamAlerts test call site is missed in the fixture migration, it fails with a TypeError or a 5 s wait timeout rather than a clear message — the impl-spec enumerates the sites at `notifyServiceImpl.test.ts:330`, `:730`, `:753-758`, `:784`, `:836`, `:952-957` and `webhookWorker.test.ts:770`.

## Constitution Rules Touched

- `C-01` — honored by: grounding every claim in recon.md path:line evidence re-grepped at the feature tree.
- `C-03` — honored by: fail-closed identity on both RPCs (header-only, no body fallback, `rowCount ?? 0`).
- `C-11` — honored by: full-mode design debate (2 rounds) before any code, with the design-phase ledger read.
- `C-14` — honored by: stating how the change reaches the /trader alert stream (BFF already forwards `x-user-id`; no UI change) and recording the e2e mock no-change decision.
- `C-15` — honored by: every `@AC-1..@AC-6` scenario maps to a named test above.
- `C-16` — honored by: the durable suite `services/xstockstrat-notify/acceptance/fix-notify-streamalerts-and.feature`, and the PRESERVE/EXTEND list below.
- `C-18` — honored by: reusing `metaCall`/`registerSubscriber`, the getAlert predicate and the `:132` emit form; no new helper, no interceptor, no pre-emptive deferral.
- `F-01` — honored: no Floor breach; the authz bypass is closed rather than widened.
- `F-04` — honored: the stream-reject wire status is pinned by the RED raw-http2 test, not assumed from the call's name.
- `F-06` — honored: the proto edit is annotation-only and passes `buf breaking`; stubs are regenerated in the same step.
- `F-07` — honored: tests change in the same step as the handler (red before green).
- `P-02` — honored: the proposer and adversary exchanged only mediated synthesis state across both rounds.
- `PLAT-4` — honored: `x-user-id` stays the trusted, edge-injected identity; the BFF already forwards it.
- `NOTIFY-5` — honored and extended: StreamAlerts and AcknowledgeAlert join the header-only list.
- `NOTIFY-7` — honored: only `MarkAlertRead` keeps the body fallback; its "opposite of" list is updated.

## Business Rules Touched (C-16)

No CHANGE rows: no existing `@AC` guarantee is altered, so no operator CHANGE decision is required.

- EXTEND `@AC-1` (feature-378) "StreamAlerts delivers only the header caller's targeted alerts plus untargeted alerts" — new header-only stream filter; body `userId` ignored.
- EXTEND `@AC-2` (feature-378) "StreamAlerts without an x-user-id header is rejected" — code 3 at open, no subscriber registered.
- EXTEND `@AC-3` (feature-378) "AcknowledgeAlert on an alert not visible to the caller is NOT_FOUND and changes nothing" — visibility-predicate UPDATE, `rowCount ?? 0` → code 5.
- EXTEND `@AC-4` (feature-378) "AcknowledgeAlert records the header caller, not the body user_id" — `params[0]` is the header.
- EXTEND `@AC-5` (feature-378) "AcknowledgeAlert without an x-user-id header is rejected" — code 3, zero queries.
- EXTEND `@AC-6` (feature-378) "AcknowledgeAlert on a nonexistent or malformed alert_id is NOT_FOUND and changes nothing" — `ALERT_ID_RE` guard before SQL; rowCount 0 → code 5.
- PRESERVE `@AC-3 @feature-312` "ListAlerts without x-user-id is rejected and a body userId is ignored" (`services/xstockstrat-notify/acceptance/fix-read-path-owner-trust.feature`) — not regressed: ListAlerts is not modified.
- PRESERVE `@AC-1 @feature-316` "a severity-filtered subscriber receives alerts matched by the string enum form" (`services/xstockstrat-notify/acceptance/fix-notify-stream-contract.feature`) — not regressed: only the owner clause of `matchesSubscriber` changes.
- PRESERVE `@AC-2 @feature-316` "a subscriber whose stream stops draining is evicted" (same file) — not regressed: the backpressure test gains the `x-user-id` header (`:952-957`) and the eviction path is unchanged.
- PRESERVE `@AC-32 @feature-294` "A failed stream write evicts the subscriber visibly" (`services/xstockstrat-notify/acceptance/signal-map-instrumentation.feature`) — not regressed: a rejected stream registers no subscriber; the reject test asserts zero stream_error evictions and an unchanged gauge.
- PRESERVE `@AC-1 @feature-242` "An untargeted alert is not Web-Pushed to any non-admin user's devices" (`services/xstockstrat-notify/acceptance/fix-push-untargeted-broadcast.feature`) — not regressed: untargeted alerts still reach every header-bearing stream subscriber.
- PRESERVE `@AC-5 @feature-203` "Read state and acknowledged state are independent" (`services/xstockstrat-notify/acceptance/alert-read-unread-persistence.feature`) — not regressed: `acknowledged` stays one per-alert flag (see Accepted Residuals).
- PRESERVE `@AC-2 @feature-203` "A broadcast alert is unread for one user and read for another" (same file) — not regressed: the reused visibility predicate keeps broadcast alerts visible to all.
- PRESERVE `@AC-5 @feature-271` "The alert stream is not cut off by the unary default deadline" (`services/xstockstrat-ui/acceptance/fix-ui-transport-hardening.feature`) — not regressed: the BFF already forwards `x-user-id`; no UI change.
- PRESERVE `@AC-9 @feature-196` "request-only dead fields stay server-ignored" (`docs/sdd/business-rules/platform.feature`) — not regressed: body `user_id` stays on the wire and is ignored.
- PRESERVE `@AC-5 @feature-196` "deprecating a response field never changes the proto schema" (same file) — not regressed: the proto edit is annotation-only.
- PRESERVE `@AC-5 @feature-210` "Header-propagation semantics are unchanged beneath mTLS" (same file) — not regressed: `x-user-id` stays the trusted source.
- PRESERVE `@AC-2 @feature-312` (platform) "Broker-account identity is never filed under a placeholder owner" (same file) — not regressed: not touched; it is the cross-service precedent for rejecting a missing `x-user-id`.

## Rounds

- **Round 1** (/sdd-batch, 2026-11-30): +6 decisions (D-1..D-6), +5 rejected (R-1..R-5), +5 objections (O-1..O-5), 0 petitions.
- **Round 2** (/sdd-batch, 2026-11-30): +3 decisions (D-7..D-9), +2 rejected (R-6, R-7), +4 objections (O-6..O-9), 9 objections closed (O-1..O-9), 0 petitions. Adversary verdict: SOUND.
- **Termination**: approved — under the operator's standing auto-approve authorization (rounds >= 2, no Floor breach, no blocking objection, no CHANGE to an existing `@AC`). Carry-forward obligation: the impl-spec must carry O-1..O-9 verbatim, and the impl-spec review loop must address every warning (anything unaddressable becomes an Open Thread with its reason).
