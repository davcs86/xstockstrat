# Implementation Spec: fix-notify-streamalerts-and

**Status**: `pending`
**Created**: 2026-11-30
**Feature**: `docs/roadmap/features/378-fix-notify-streamalerts-and/feature.md`
**Total Steps**: 6
**Feature Branch**: `feature/fix-notify-streamalerts-and`
**Severity**: SEV-3
**Grounded in**: `design.md` (Chosen Approach, D-1..D-9, R-1..R-7), `recon.md` (Codebase Map, Patterns to REUSE). Every `path:line` below was re-grepped at `origin/feature/fix-notify-streamalerts-and@e6169817e` and re-confirmed at `@c6ff3594e` (`git diff e6169817e c6ff3594e -- services packages docs/context-constitution.md` is empty; only SDD docs changed between the two).

---

## Execution Summary

The fix moves notify's `StreamAlerts` and `AcknowledgeAlert` onto the header-only owner model (NOTIFY-5) that
`GetAlert` and `ListAlerts` already use. The order is:

1. **Proto unit (Steps 1-2).** Annotation-only `[deprecated = true]` on the two body `user_id` fields, then
   `./scripts/buf-gen.sh`. Nothing reads the annotation at runtime, so this unit is independent of the handler
   change. It goes first so the regenerated stubs and the xstockstrat-ui `lint`/`typecheck` check (design Open Risk 5)
   run before any behavior changes.
2. **Notify handler + tests (Steps 3-4, one atomic unit).** The handler change makes every existing `streamAlerts`
   test fixture fail, because the fixtures carry no `metadata` and no `emit` (the `TypeError: call.emit is not a function`
   RED signature, O-7). The fixture migration and the new `@AC-1..@AC-6` tests therefore commit with the handler.
3. **Consumer pin (Step 5).** A vitest case in xstockstrat-ui pins that the /trader BFF `streamAlerts` forwards
   `x-user-id`. After Step 3 this header is the stream's only identity source. Behavior on this surface does not change (D-5).
4. **Docs (Step 6).** Notify `CLAUDE.md`, the NOTIFY-5/NOTIFY-7 rows, the accepted last-writer-wins residual, and the
   stale root PLAT-11 landmine entry.

No migration (the last notify migration is `005_email_outbox`; none is needed), no config key, no new env var or port,
and no new outbound gRPC call. So the header-propagation and config-key constraints do not apply.

### Scenario Coverage (C-15)

| Scenario | Covered by |
|---|---|
| `@AC-1` StreamAlerts delivers only the header caller's targeted alerts plus untargeted alerts | Step 4 (provider: two `user-a` subscribers, body `''` and body `'user-b'`; `matchesSubscriber` fail-closed invariant), Step 5 (consumer half: the BFF forwards the header the filter keys on) |
| `@AC-2` StreamAlerts without an x-user-id header is rejected | Step 4 (unit: emit-dispatching mock; wire: raw-http2 `grpc-status 3`) |
| `@AC-3` AcknowledgeAlert on an alert not visible to the caller is NOT_FOUND and changes nothing | Step 4 |
| `@AC-4` AcknowledgeAlert records the header caller, not the body user_id | Step 4 |
| `@AC-5` AcknowledgeAlert without an x-user-id header is rejected | Step 4 |
| `@AC-6` AcknowledgeAlert on a nonexistent or malformed alert_id is NOT_FOUND and changes nothing | Step 4 (both Examples rows) |

### Consumer Surface Coverage (C-14)

- **`/trader` alert stream (xstockstrat-ui):** reached by Step 5. `AlertStream.tsx:76` calls the BFF. `traderBff.ts:97-102`
  forwards `backendHeaders(claims, ctx)`, which sets `[HEADER_USER_ID]: claims.user_id` (`bffShared.ts:52`).
  - No UI source change (design D-5). The dead body `userId` spread at `traderBff.ts:100` stays (rule 3).
  - The e2e mock-backend `streamAlerts` (`e2e/mock-backend.ts:714`) ignores the request and does no user filtering,
    so there is nothing to mirror (settles product-spec review warning 3).
  - Step 2 runs xstockstrat-ui `lint` + `typecheck` against the regenerated `@deprecated` stubs.
- **`AcknowledgeAlert`:** internal/platform-only. A repo-wide grep (Step 3 Verification) finds no UI, agent or
  script caller, so changing the not-found answer from `{success:true}` to code 5 regresses no consumer.
- **Agent MCP tools:** none.

### Durable business rules (C-16)

`@AC-1..@AC-6` are promoted at integration by `/sdd-execute` (SKILL.md ALL-DONE step 2.5, sequential-mode.md:154) into
`services/xstockstrat-notify/acceptance/fix-notify-streamalerts-and.feature`, the target path named in design.md §5.
Each promoted scenario carries `@feature-378`. No step writes that file earlier, so it is never promoted twice.
PRESERVE rows (design.md § Business Rules Touched) are guarded by the existing tests that Step 4 keeps green:
- feature-316 `@AC-1`/`@AC-2`;
- feature-294 `@AC-32`;
- feature-242 `@AC-1`;
- feature-203 `@AC-2`/`@AC-5`;
- feature-312 `@AC-3`;
- feature-271 `@AC-5` (UI, untouched).

### Design carry-forward obligations (O-1..O-9, verbatim from `debate.md`)

| ID | Objection (verbatim) | Where honored |
|---|---|---|
| O-1 | Wire assertion on grpc-message must account for percent-encoding (response headers first, then trailers). | Step 4 (h) |
| O-2 | Reject test must pin stream_error evictions == 0 and the subscribers gauge unchanged (@AC-32 feature-294). | Step 4 (h) |
| O-3 | Stub-pool acknowledge tests must use the SQL-shape/params/rowCount/zero-query assertions, with an Open Thread that visibility is not proven against a DB. | Step 4 (i); context.md Open Thread |
| O-4 | Broadcast re-acknowledge overwrites acknowledged_by; it must be recorded explicitly as an accepted residual or fixed via COALESCE. | Accepted residual (design D-4); documented in Step 6 (NOTIFY-5 row) |
| O-5 | The notify CLAUDE.md:32 header-only bullet must include StreamAlerts and AcknowledgeAlert. | Step 6 |
| O-6 | O-6: rowCount === 0 fails open on an undefined rowCount; use (rowCount ?? 0), use capturingPool, and add a no-rowCount → code 5 test. | Step 3 (b), Step 4 (i) |
| O-7 | O-7: Old stream mocks have no metadata or emit, so they fail with a TypeError rather than code 3; the impl-spec must state this RED signature and use an emit-dispatching mock for the @AC-2 unit test. | Step 4 (RED signature, (f)) |
| O-8 | O-8: The feature-316 raw-http2 backpressure test (:952-957) must add the x-user-id header, or it times out at :975. | Step 4 (d) |
| O-9 | O-9: Header literals across about 6 stream call sites; extend registerSubscriber rather than adding a new helper. | Step 4 (a)-(c) |

## Step Dependencies

- Steps 1+2 land together: Step 1 edits a `.proto` (step-constraints §C trigger "edits a `.proto`"). CI `proto-freshness` fails until Step 2 regenerates `packages/proto/gen/`.
- Steps 3+4 land together: Step 3 adds a required input (`x-user-id` metadata plus a callable `emit`) to `streamAlerts`, in a package whose `test` script compiles and runs the tests (`package.json:11` `tsc && node --test dist/__tests__/*.test.js`). Every existing `streamAlerts` fixture goes red (TypeError) until Step 4 migrates it (§C trigger "changes a … required argument … fold the test call-site edits in").
- Step 4 [test] covers Step 3 [service] (C-08 pairing).
- Step 5 requires nothing from Steps 1-4 to pass. It runs after Step 3 because it pins the consumer half that Step 3 makes load-bearing. It is a separate surface (ui), so it is not part of the backend unit.
- Step 6 requires Step 3: the docs describe the shipped handler behavior.
- Steps 1-2 and 3-4 are independent: the proto change is annotation-only, and the handler reads `call.request` through the runtime object, never through the deprecated field's type.

---

### Step 1 — proto: deprecate the body `user_id` on StreamAlertsRequest and AcknowledgeAlertRequest

**Status**: `done`
**Service**: `packages/proto`
**Files**:
- `packages/proto/notify/v1/notify.proto` — modify

**Reviewers**: Proto Reviewer — field number uniqueness, no breaking change without deprecation comment, `buf lint`/`buf breaking` pass; xstockstrat-notify owner — stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- `grep -n "user_id" packages/proto/notify/v1/notify.proto`:
  - `:91` is `string user_id = 1;               // filter by user; empty = all` (in `StreamAlertsRequest`, `:90`).
  - `:99` is `string user_id = 2;` (in `AcknowledgeAlertRequest`, `:97`).
- Precedent to copy (feature 312): `:107` `string user_id = 1 [deprecated = true]; // DEPRECATED: ignored; the owner is resolved from the x-user-id header.`

**Lands with**: `Step 2`

**TDD**: N/A (proto annotation; non-code-bearing)

**Covers**: —

**Instructions**:
1. Replace `notify.proto:91` with
   `  string user_id = 1 [deprecated = true]; // DEPRECATED: ignored; the owner is resolved from the x-user-id header.`
   This removes the stale `// filter by user; empty = all` comment (FR-6).
2. Replace `notify.proto:99` with
   `  string user_id = 2 [deprecated = true]; // DEPRECATED: ignored; the owner is resolved from the x-user-id header.`
3. Change nothing else. No renumbering, no removal, no `reserved`, no type change (D-5; PRESERVE `@AC-5 @feature-196`). This stays out of the breaking-proto approval gate.

**Verification**:
```bash
# all commands run from the repo (worktree) root; the buf call uses a subshell so the cwd does not change
(cd packages/proto && buf lint && buf breaking --against '<repo-root>/.git#branch=feature/fix-notify-streamalerts-and,subdir=packages/proto')
grep -c 'user_id = [12] \[deprecated = true\]; // DEPRECATED: ignored; the owner is resolved from the x-user-id header.' packages/proto/notify/v1/notify.proto   # → 3 (:91, :99, existing :107)
grep -c 'empty = all' packages/proto/notify/v1/notify.proto   # → 2 (only the categories/severities comments remain)
```
(`<repo-root>` is the absolute path of the worktree root; `subdir=` is mandatory, PLAT-10.)

---

### Step 2 — proto-gen: regenerate stubs and check the consumers compile against `@deprecated`

**Status**: `done`
**Service**: `packages/proto` (consumers checked: `xstockstrat-notify`, `xstockstrat-ui`)
**Files**:
- `packages/proto/gen/go/notify/v1/notify.pb.go` — modify (regenerated)
- `packages/proto/gen/python/notify/v1/notify_pb2.py` — modify (regenerated)
- `packages/proto/gen/ts/notify/v1/notify.ts` — modify (regenerated)
- `packages/proto/gen/ts/notify/v1/notify_pb.ts` — modify (regenerated)
- `packages/proto/gen/ts/dist/notify/v1/notify.d.ts`, `notify.js`, `notify_pb.d.ts`, `notify_pb.js` — modify (regenerated; tracked in git)
- `packages/proto/gen/go/notify/v1/notify_grpc.pb.go`, `packages/proto/gen/go/notify/v1/notifyv1connect/notify.connect.go`, `packages/proto/gen/python/notify/v1/notify_pb2_grpc.py`, `packages/proto/gen/ts/notify/v1/notify_connect.ts` — not expected to change (they carry no field descriptors); stage each only if `buf-gen.sh` rewrites it.
- `packages/proto/gen/python/notify/v1/__init__.py` — no change expected.

This is the complete set of tracked `notify/v1` stubs (`git ls-files packages/proto/gen | grep notify/v1` returns exactly these 13 files).

**Reviewers**: Proto Reviewer — field number uniqueness, no breaking change without deprecation comment, `buf lint`/`buf breaking` pass; xstockstrat-notify owner — stream delivery guarantees, backpressure handling, alert deduplication (inherited from Step 1)

**Codebase Evidence**:
- `git ls-files packages/proto/gen | grep notify/v1` lists the Go (`notify.pb.go`, `notify_grpc.pb.go`, `notifyv1connect/notify.connect.go`), Python (`notify_pb2.py`, `notify_pb2_grpc.py`), TS (`notify.ts`, `notify_connect.ts`, `notify_pb.ts`) and TS dist (`dist/notify/v1/notify{,_pb}.{js,d.ts}`) stubs. All are checked in, so CI `proto-freshness` diffs them.
- Consumers of the deprecated TS field:
  - `services/xstockstrat-ui/src/lib/traderBff.ts:100` `{ ...req, userId: claims.user_id }` (left unchanged, D-5);
  - `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts:174` `req.userId` (removed in Step 3).
- UI scripts: `services/xstockstrat-ui/package.json` `"lint": "next lint"`, `"typecheck": "tsc --noEmit"`. Notify: `package.json:8` `"build": "tsc"`.

**Lands with**: `Step 1`

**TDD**: N/A (generated code)

**Covers**: —

**Instructions**:
1. Run `./scripts/buf-gen.sh` from the repo root. If Docker or GitHub-releases egress is unavailable, provision per `docs/runbooks/codegen-toolchain-host-setup.md`; do not hand-edit stubs.
2. Confirm the diff is confined to `notify/v1` stubs: only the two fields gain deprecation markers (TS `@deprecated` JSDoc, Go `// Deprecated:`, a changed serialized descriptor in Python).
3. Run the consumer checks below (design Open Risk 5). If `next lint` flags `traderBff.ts:100` for the deprecated field, stop: record it in the Deviation Log and raise it with the operator. Do not silently drop the spread. Removing it is a D-5 reversal that needs operator sign-off.

**Verification**:
```bash
./scripts/buf-gen.sh
test -z "$(git status --porcelain packages/proto/gen | grep -v 'notify/v1/')"   # exit 0 ⇔ only notify/v1 stubs changed
git diff packages/proto/gen/ts/notify/v1/notify.ts | grep -c '@deprecated'   # → ≥ 2
cd services/xstockstrat-ui && pnpm run lint && pnpm run typecheck
cd ../xstockstrat-notify && pnpm run build
```

---

### Step 3 — service: header-only StreamAlerts and AcknowledgeAlert in notify

**Status**: `pending`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts` — modify

**Reviewers**: xstockstrat-notify owner — stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- `streamAlerts(call)` at `notifyServiceImpl.ts:169`:
  - `:174` `userId: req.userId ?? '',` (the body filter);
  - `:180` `this.subscribers.set(subId, subscriber);` (registers before any check);
  - `:191-193` `call.on('error', …)`: `recordStreamEviction('stream_error')`, counted only if the map delete succeeds.
- `acknowledgeAlert(call, callback)` at `:196-206`:
  - `:198-201` runs `'UPDATE notify.alerts SET acknowledged = true, acknowledged_by = $1, acknowledged_at = NOW() WHERE alert_id = $2'`, bound to `[call.request.userId, call.request.alertId]`;
  - `:202` always answers `callback(null, { success: true })`;
  - `:204` answers code 13 on a DB error.
- `matchesSubscriber` at `:399-402`: `if (sub.userId && alert.targetUserId && alert.targetUserId !== sub.userId) { return false; }`, the root cause (empty `sub.userId` skips the owner check).
- Reuse targets (recon.md § Patterns to REUSE):
  - header read `const userId = (call.metadata?.get?.('x-user-id')?.[0] ?? '').toString();` with `callback({ code: 3, message: 'x-user-id header required' })` (`listAlerts` `:241-244`, `getAlert` `:282-285`);
  - `ALERT_ID_RE` at `:17`;
  - `getAlert`'s guard `if (!ALERT_ID_RE.test(alertId ?? '')) { return callback({ code: 5, message: 'alert not found' }); }` (`:287-289`);
  - visibility predicate `(a.target_user_id = $1 OR a.target_user_id IS NULL)` (`:295`);
  - `(result.rowCount ?? 0)` precedent at `:349` (`unregisterPushSubscription`);
  - the stream-error emission form `sub.call.emit('error', { code: 8, details: 'slow consumer evicted' })` (`:132`, NOTIFY-18).
- Do NOT copy: `markAlertRead`'s `call.metadata?.get?.('x-user-id')?.[0]?.toString() || call.request.userId || null` (`:215`, NOTIFY-7).
- Schema: `migrations/001_notify_alerts.up.sql:7` `alert_id UUID PRIMARY KEY` (a malformed id would raise 22P02 → code 13 without the regex guard); `:13` `target_user_id TEXT` (NULL = broadcast); `:17-19` one `acknowledged`/`acknowledged_by`/`acknowledged_at` per alert.

**Lands with**: `Step 4`

**TDD**: red-green required (one red→green cycle for the Steps 3+4 unit; Step 4's tests are written and run RED first)

**Covers**: —

**Instructions**:

(a) **`streamAlerts`** (`:169-194`):
1. Make the first statement `const userId = (call.metadata?.get?.('x-user-id')?.[0] ?? '').toString();`, the exact `listAlerts`/`getAlert` form.
2. If `!userId`: `call.emit('error', { code: 3, details: 'x-user-id header required' }); return;`.
   - Place it before `uuidv4()` and before `this.subscribers.set` (`:180`), so no subscriber is registered and the `notify.stream.subscribers` gauge does not change.
   - Use `details` (the grpc-js status field), with no `message`, no deferral and no try/catch (D-1, D-9).
   - Because no `call.on('error')` listener is attached yet, the emit counts no `stream_error` eviction.
3. Build `subscriber.userId` from the header `userId`. Remove `req.userId ?? ''`. `req.userId` must not be read anywhere in the handler (FR-1).
   Keep `const req = call.request;` (`:170`): `req.categories`, `req.severities` and `req.includeAcknowledged` still read it.
4. Leave `categories`, `severities`, `includeAcknowledged`, the log line and the `cancelled`/`error` listeners unchanged.
5. Fallback, only if Step 4's wire test (h) does not observe `grpc-status: 3`: use the deferred emit (`setImmediate(() => call.emit('error', …))`, still before `subscribers.set`, still `return`). This is the single R-5 exception. Record it in the Deviation Log and in context.md with the observed status.

(b) **`acknowledgeAlert`** (`:196-206`), following the `getAlert` order (`:282-301`):
1. Read `userId` from the header exactly as in (a). If it is empty: `return callback({ code: 3, message: 'x-user-id header required' });` with no query (FR-5).
2. `const alertId = call.request.alertId;` If `!ALERT_ID_RE.test(alertId ?? '')`: `return callback({ code: 5, message: 'alert not found' });` with no query (FR-3 malformed row).
3. Inside the existing `try`, run one UPDATE with params `[userId, alertId]`, reusing the `:295` predicate (D-3):
   `UPDATE notify.alerts SET acknowledged = true, acknowledged_by = $1, acknowledged_at = NOW() WHERE alert_id = $2 AND (target_user_id = $1 OR target_user_id IS NULL)`
4. If `(result.rowCount ?? 0) === 0`: `return callback({ code: 5, message: 'alert not found' });`. This copies `:349` and fails closed on a missing `rowCount` (D-7; R-6 rejects strict `=== 0`). Otherwise `callback(null, { success: true })`.
5. Keep the `catch` → `callback({ code: 13, message: err.message })`. `call.request.userId` is never read (FR-4).
6. Do not add `AND acknowledged = false` (R-4).
7. Do not add a SELECT (R-3).
8. Do not add COALESCE. A broadcast re-acknowledge stays last-writer-wins, an accepted residual (D-4).

(c) **`matchesSubscriber`** (`:399-402`): change the owner clause to
`if (alert.targetUserId && alert.targetUserId !== sub.userId) { return false; }`. This drops the `sub.userId &&` short-circuit, so an empty `sub.userId` fails closed on a targeted alert (D-2). The category, severity and acknowledged clauses stay unchanged (PRESERVE `@AC-1 @feature-316`).

(d) Do not add a server interceptor (R-2). Do not touch `markAlertRead`, `listAlerts`, `getAlert`, `emitAlert` or the push RPCs (product-spec § Out of Scope).

(e) Do not add an inline comment beyond the 2-line constraint cap. If one is needed, the only candidate is "reject before subscribers.set: no subscriber, no gauge change".

**Verification** (union with Step 4; run only after Step 4's GREEN run — the RED-first run is ordered explicitly in Step 4):
```bash
grep -rn "streamAlerts\|acknowledgeAlert\|StreamAlerts\|AcknowledgeAlert" services scripts --include=*.ts --include=*.tsx --include=*.py --include=*.go | grep -v "node_modules\|/dist/\|/gen/"
# expect only callers: xstockstrat-ui traderBff.ts (header-bearing), the UI e2e mock/specs, and notify's own src + tests; no caller of acknowledgeAlert outside notifyServiceImpl.ts and its tests (design Open Risk 4)
grep -n "req.userId\|call.request.userId" services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts
# expect exactly one hit, `:215` markAlertRead (NOTIFY-7) — none in streamAlerts/acknowledgeAlert (`const req = call.request;` does not match and stays)
cd services/xstockstrat-notify && pnpm run lint && pnpm run test:coverage && pnpm exec c8 check-coverage --lines 40
```

---

### Step 4 — test: migrate the streamAlerts fixtures and add the @AC-1..@AC-6 regression tests

**Status**: `pending`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/src/__tests__/notifyServiceImpl.test.ts` — modify
- `services/xstockstrat-notify/src/__tests__/webhookWorker.test.ts` — modify

**Reviewers**: xstockstrat-notify owner — stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence** (`grep -n "streamAlerts" src/__tests__/*.ts` — every call site):
- `notifyServiceImpl.test.ts:328-336` `registerSubscriber(impl)`. Body `userId: 'u-sub'` at `:331`, no `metadata`. It is used at `:371`, `:381`, `:406`, `:477`, `:500`, `:625`, `:644`.
- `:730-739` the feature-316 `@AC-1` severity test (`userId: ''`, `:732`).
- `:753-763` the `mockCall` cancel test (`userId: 'user-1'`, `:754`).
- `:784-791` the feature-294 `AC-32` three-subscriber test (`userId: name`, `:785`).
- `:813-838` `stalledCall` (call object `:817-834`, `request` `:818`, listener-dispatching `emit` `:829-834`, `impl.streamAlerts(call)` `:836`).
- `:934-1034` the feature-316 raw-http2 backpressure test:
  - `session.request` headers at `:952-957` with no `x-user-id`;
  - body `userId: ''` at `:963`;
  - `until(subscribers.size === 1)` at `:975`;
  - trailer asserts `:1024-1028`.
- `webhookWorker.test.ts:770-776` `impl.streamAlerts({ request: { userId: 'u-sub', … }, on() {}, write … })`.
- Helpers:
  - `metaCall(userId|null, request)` at `:538-543` returns `{ request, metadata: { get: (k) => (k === 'x-user-id' && userId ? [userId] : []) } }`;
  - `capturingPool(rows)` at `:524-536` records `{sql, params}` and returns `rowCount: rows.length`;
  - `makePool` at `:50-56` returns `{ rows }` with NO `rowCount`, so it is not used for acknowledge tests (O-6);
  - `makeImpl` at `:59-62`;
  - `emitAndFlush` at `:339`;
  - `emitOnce` at `:806`;
  - `until` at `:926`;
  - `install`/`counterValue`/`values` from `./fixtures/collectingReader.js` (`:31`);
  - gauge-read precedent `assert.deepEqual(await values(reader, 'notify.stream.subscribers'), [2])` at `:795`;
  - the `getAlert` describe block at `:1244` with `callGetAlert(pool, call)` (`:1266-1269`) and the no-header template (`:1310-1315`).
- `matchesSubscriber` fixtures at `:664-720`: the empty-`userId` cases use untargeted `makeAlert` defaults, so they stay valid and are NOT edited.

**Lands with**: `Step 3`

**TDD**: red-green required

**Covers**: AC-1, AC-2, AC-3, AC-4, AC-5, AC-6

**Instructions**:

**Execution order (red first, Lands-with Step 3).**
1. Write the fixture migration (a)-(d) and the new tests (e)-(i) on the pre-Step-3 tree.
2. RED run: `cd services/xstockstrat-notify && pnpm run test` — the new `@AC-1..@AC-6` cases must fail for the behavioral reasons below (capture the output for the step record). The wire test (h) must fail via its 5 s reject timer, not hang.
3. Apply Step 3's handler edits.
4. GREEN run: Step 4's Verification block, then Step 3's Verification block.
5. Record the wire status from (h) in context.md. This is the main execution risk: it alone decides whether Step 3 (a)5's deferred-emit fallback is needed (`grpc-status` other than `'3'` on the wire).

**RED signature (O-7).** On the pre-Step-3 tree the new tests fail on behavior:
- The `@AC-1` foreign-body subscriber receives `user-b`'s alert.
- The no-header stream is registered (`subscribers.size === 1`).
- `acknowledgeAlert` answers `{success:true}` where code 3/5 is expected, and its SQL lacks the predicate.
- The wire reject test gets no grpc-status within its timeout.

Once Step 3 is applied but before the fixture migration below, the un-migrated fixtures fail with
`TypeError: call.emit is not a function`, not code 3. This is the expected signature of a missed call site, not a handler bug.

**Fixture migration — no third helper (O-9, R-7):**
- (a) Extend `registerSubscriber(impl, userId = 'u-sub')` (`:328`). Build the call by spreading the existing `metaCall`
  helper: `impl.streamAlerts({ ...metaCall(userId, { userId, categories: [], severities: [], includeAcknowledged: false }), on() {}, write(alert: any) { received.push(alert); } })`.
  - `metaCall` is a hoisted function declaration, so the use at `:328` before its declaration at `:538` is valid.
  - The seven existing callers keep calling `registerSubscriber(impl)` unchanged.
- (b) The tests at `:730`, `:753-758`, `:784` and `stalledCall` (`:817`) need a custom `request`, a throwing `write`, a
  cancel-capturing `on` or a dispatching `emit`, so they cannot call `registerSubscriber` as is. Give each the same
  `metaCall` shape by spreading `...metaCall(<userId>, <their existing request>)` into the call object:
  - `:730`: `'u-sub'`;
  - `:753`: `'user-1'`;
  - `:784`: `name`;
  - `stalledCall`: `'u-slow'`.

  Every existing assertion stays the same.
- (c) `webhookWorker.test.ts:770`: `metaCall` is file-local to the other test file, so add the same shape inline to
  the call object: `metadata: { get: (k: string) => (k === 'x-user-id' ? ['u-sub'] : []) }`. This is the single use in
  this file. C-13: it is a single-consumer transport stub, not domain data, so it stays inline.
- (d) Feature-316 backpressure wire test (O-8): add `'x-user-id': 'u-wire'` to the `session.request` headers at
  `:952-957`. Without it the `until(subscribers.size === 1)` wait at `:975` times out. The body `userId: ''` at `:963` stays.

**New tests:**
- (e) **`@AC-1`** (new `it` in the `streamAlerts` describe, `:726`):
  1. Register two subscribers with header `user-a`, one with body `userId: ''` and one with body `userId: 'user-b'`
     (the `metaCall` spread from (b), each recording into its own array).
  2. `emitAndFlush` three alerts: `REQ({ targetUserId: 'user-b' })`, `REQ({ targetUserId: 'user-a' })` and `REQ({ targetUserId: '' })`.
  3. Assert that each stream received exactly 2 alerts, the `user-a`-targeted one and the untargeted one, and never the `user-b` one.

  Also add an invariant case to the `matchesSubscriber` describe (`:664`): a subscriber with `userId: ''` and
  `makeAlert({ targetUserId: 'user-2' })` → `false` (D-2 fail-closed; RED today, because the short-circuit returns `true`).
- (f) **`@AC-2` unit:**
  1. Build a `stalledCall`-style call (`:813-834` pattern: `listeners` map, an `emit` that dispatches to the listeners
     and records `[event, arg]`) with NO `metadata` and body `userId: 'user-a'`.
  2. Assert that `emitted` deep-equals `[['error', { code: 3, details: 'x-user-id header required' }]]` and that `subscribers.size === 0`.
  3. Then `emitAndFlush(impl, REQ({ targetUserId: 'user-a' }))` and assert that the call recorded no write.

  Build this call object inline inside the `it` (a one-off, not a named helper). Do NOT add a `metadata` option to
  `stalledCall`: its hardcoded `request` and backpressure opts do not fit, and a new opt would be a speculative parameter (R-7, C-18).
- (g) Keep the existing cancel test at `:753` green: with the header, `subscribers.size` goes 0 → 1 → 0.
- (h) **`@AC-2` wire (O-1, O-2).** A new `it` in the "over real grpc-js" describe (`:934`), modelled on `:937-975`:
  1. `install()` a reader.
  2. `session.request` with NO `x-user-id` header and body `userId: 'user-a'`.
  3. Capture `response` headers (`stream.on('response', h => headers = h)`) and `trailers`.
  4. Await `end` with a 5 s reject timer (the `:1018` pattern), so the RED run fails clearly instead of hanging.
  5. Let `src = headers?.['grpc-status'] !== undefined ? headers : trailers` (trailers-only arrives as response headers).
  6. Assert:
     - `src['grpc-status'] === '3'`;
     - `decodeURIComponent(String(src['grpc-message'])) === 'x-user-id header required'`;
     - `(impl as any).subscribers.size === 0`;
     - `await counterValue(reader, 'notify.stream.evictions', 'reason', 'stream_error') === 0`;
     - `assert.deepEqual(await values(reader, 'notify.stream.subscribers'), [0])` (gauge unchanged; `:795` precedent).
  7. Record the observed `grpc-status`, and whether it came from headers or trailers, in context.md (design Open Risk 1). If it is not `'3'`, apply Step 3 (a)5's deferred-emit fallback.
- (i) **`acknowledgeAlert` describe** (new, after the `getAlert` block, `:1244`). Use only `capturingPool`, never
  `makePool` (O-3, O-6). Add a local `callAck(pool, call)` that mirrors `callGetAlert` (`:1266-1269`) inside the
  describe; it is not a module-level helper. Use the `getAlert` block's `ALERT_ID` literal style for a valid uuid.
  - **`@AC-3`:**
    - Call `capturingPool([])` with `metaCall('user-a', { alertId: ALERT_ID, userId: 'user-b' })`.
    - Expect `err.code === 5`, no `res`, and `pool.calls.length === 1`.
    - The whitespace-normalized SQL matches `/alert_id = \$2 AND \(target_user_id = \$1 OR target_user_id IS NULL\)/`.
    - `params` deep-equal `['user-a', ALERT_ID]`.
  - **`@AC-4`:** for each of a targeted and a broadcast alert:
    - Call `capturingPool([{}])` (rowCount 1) with `metaCall('user-a', { alertId: ALERT_ID, userId: 'anyone' })`.
    - Expect `res` deep-equal `{ success: true }` and `params[0] === 'user-a'` (never `'anyone'`).
    - The SQL sets `acknowledged_by = $1`.
  - **`@AC-5`:**
    - Call `capturingPool([{}])` with `metaCall(null, { alertId: ALERT_ID, userId: 'user-a' })`.
    - Expect `err.code === 3`, `err.message === 'x-user-id header required'` and `pool.calls.length === 0`.
  - **`@AC-6` nonexistent:**
    - Call `capturingPool([])` with `metaCall('user-a', { alertId: '00000000-0000-0000-0000-000000000000', userId: 'user-a' })`.
    - Expect `err.code === 5` and one query, the predicate UPDATE that changed no row.
  - **`@AC-6` malformed:**
    - Call `capturingPool([{}])` with `metaCall('user-a', { alertId: 'not-a-uuid', userId: 'user-a' })`.
    - Expect `err.code === 5`, `err.message === 'alert not found'` and `pool.calls.length === 0`.
  - **No-rowCount (O-6):** an inline one-off pool `{ obj: { async query() { return { rows: [{}] }; } } }` (no `rowCount`) → `err.code === 5`.
  - **DB error:** a pool whose `query` rejects → `err.code === 13` (the `catch` stays).
- (j) **O-3 note.** Visibility and no-change are proven at SQL-shape and `rowCount` level only. notify has no live-DB
  harness, and adding one is beyond C-18. This is carried as a context.md Open Thread and is not closed by this step.
- (k) **C-13 verdict.** Every new literal (`'user-a'`, `'user-b'`, `ALERT_ID`, the zero uuid) has one consumer file and
  stays inline. No `src/__tests__/fixtures/` module is created.

**Verification**:
```bash
cd services/xstockstrat-notify && pnpm run lint && pnpm run test:coverage && pnpm exec c8 check-coverage --lines 40
grep -n "__tests__/fixtures" src/__tests__/notifyServiceImpl.test.ts src/__tests__/webhookWorker.test.ts   # only the pre-existing fixture imports; no new fixture module
grep -c "metaCall(" src/__tests__/notifyServiceImpl.test.ts   # increases; no new helper named for stream calls
```
The RED run (pre-Step-3 tree, new tests added) must show the new `@AC-1..@AC-6` cases failing for the behavioral
reasons above. The GREEN run must pass every test, including the feature-316/294/242/203/312 suites.

---

### Step 5 — test: pin that the /trader BFF StreamAlerts forwards x-user-id

**Status**: `pending`
**Service**: `xstockstrat-ui`
**Files**:
- `services/xstockstrat-ui/src/lib/__tests__/traderBff.test.ts` — modify

**Reviewers**: xstockstrat-ui owner — Connect-RPC call safety, trading UI correctness

**Codebase Evidence**:
- `services/xstockstrat-ui/src/lib/traderBff.ts:96-102`:
  - `router.service(NotifyService, { async *streamAlerts(req, ctx) { const claims = await requireSession(ctx); yield* notifyClient.streamAlerts({ ...req, userId: claims.user_id }, { headers: backendHeaders(claims, ctx), signal: ctx.signal }); } })`;
  - `backendHeaders` sets `[HEADER_USER_ID]: claims.user_id` (`src/lib/bffShared.ts:52`).
- `traderBff.test.ts`:
  - `:8-17` mocks `verifyAccessToken` to `user_id: 'u-a'`;
  - `:22-30` mocks `@/lib/connectClients` with `notifyClient: {}` (`:27`);
  - `:32` imports `dispatchConnect`;
  - `:34` imports `HEADER_USER_ID`;
  - `:117-125` is the header-assert precedent `expect(h.get(HEADER_USER_ID)).toBe('u-a')`.
- A server-streaming request envelope for `dispatchConnect` exists at `src/lib/__tests__/bffMetrics.test.ts:121-131`
  (`application/connect+json`, 5-byte envelope, path `/trader/api/xstockstrat.notify.v1.NotifyService/StreamAlerts`).
- No existing UI test asserts that `streamAlerts` sends `x-user-id`. `grep -rn "HEADER_USER_ID" src/lib` has no `streamAlerts` hit.

**TDD**: N/A (characterization pin of pre-existing consumer behavior. This surface has no implementation half to go
red against, because Step 3 makes the header load-bearing but changes no UI code. D-5 keeps the UI source unchanged.)

**Covers**: AC-1 (consumer half: the `x-user-id` the provider filter keys on reaches notify from the /trader stream)

**Instructions**:
1. Add `const streamAlerts = vi.fn();` next to `:19-20`, and change the mock's `notifyClient: {}` (`:27`) to
   `notifyClient: { streamAlerts: (...a: unknown[]) => streamAlerts(...a) }`.
2. Add a `describe('trader BFF streamAlerts — identity header (feature 378)')` with one `it`:
   1. `streamAlerts.mockReset().mockImplementation(async function* () { yield { alertId: 'a-1' }; })`.
   2. POST a connect+json envelope of `{}` to the StreamAlerts path via `dispatchConnect`, with `cookie: 'access_token=t'` (the `bffMetrics.test.ts:121-131` shape).
   3. Read the body to completion.
   4. Assert that `streamAlerts` was called once and that `(streamAlerts.mock.calls[0][1] as CallOpts).headers.get(HEADER_USER_ID)` is `'u-a'`.
3. E2E (B3): no Playwright change is needed. The existing `e2e/trader/alert-stream.spec.ts` and `e2e/trader/stream-reconnect.spec.ts`
   already drive the /trader stream through the BFF to `e2e/mock-backend.ts:714` `streamAlerts`, which ignores the request
   and does no user filtering. No UI source changes (D-5), so that coverage applies unchanged and must stay green.
4. C-12: the only data is the existing mocked session (`'u-a'`) and a one-off alert stub (`{ alertId: 'a-1' }`, a
   scenario one-off). No inventory fixture is needed. Do not touch `traderBff.ts`, `AlertStream.tsx` or `e2e/mock-backend.ts` (D-5).

**Verification**:
```bash
cd services/xstockstrat-ui && pnpm exec vitest run src/lib/__tests__/traderBff.test.ts && pnpm run lint && pnpm run typecheck
grep -n "from '../fixtures'\|from './fixtures'\|helpers/auth" src/lib/__tests__/traderBff.test.ts   # none expected — session comes from the existing vi.mock of @/lib/auth; C-12 one-off verdict recorded above
```

---

### Step 6 — docs: notify CLAUDE.md, NOTIFY-5/NOTIFY-7, and the root PLAT-11 landmine list

**Status**: `pending`
**Service**: `xstockstrat-notify` docs; root `docs/context-constitution.md`
**Files**:
- `services/xstockstrat-notify/CLAUDE.md` — modify
- `services/xstockstrat-notify/docs/context-constitution.md` — modify
- `docs/context-constitution.md` — modify

**Reviewers**: none

**Codebase Evidence**:
- `services/xstockstrat-notify/CLAUDE.md:32` `- Per-user read state (\`notify.alert_reads\`, feature 203): \`ListAlerts\` is header-only (a missing \`x-user-id\` is rejected with code 3); only \`MarkAlertRead\` keeps the body \`userId\` fallback (NOTIFY-7).`
- `services/xstockstrat-notify/CLAUDE.md:33` `- Alert matching: by \`user_id\`, \`categories[]\`, \`severities[]\``
- `services/xstockstrat-notify/docs/context-constitution.md:17`: NOTIFY-5 names only `RegisterPushSubscription` and `ListAlerts`.
- `services/xstockstrat-notify/docs/context-constitution.md:19`: NOTIFY-7 says "the OPPOSITE of NOTIFY-5's header-only `RegisterPushSubscription` / `ListAlerts`".
- `docs/context-constitution.md:35` (PLAT-11) lists "notify `StreamAlerts/Acknowledge`" among the messages whose live body `user_id` IS read. That is false after Step 3. It is not in design.md §5's doc list, but it is a stale claim the fix creates, so it is updated here (recorded in context.md).

**TDD**: N/A (docs)

**Covers**: —

**Instructions**:
1. `services/xstockstrat-notify/CLAUDE.md:32` → `- Per-user read state (\`notify.alert_reads\`, feature 203): \`ListAlerts\`, \`GetAlert\`, \`StreamAlerts\` and \`AcknowledgeAlert\` are header-only (missing \`x-user-id\` → code 3); only \`MarkAlertRead\` keeps the body \`userId\` fallback (NOTIFY-7).`
   (This is the design §5 sentence verbatim. The existing "Per-user read state" prefix is kept so the feature-203 pointer is not lost.)
2. `:33` → `- Alert matching: target equals the \`x-user-id\` header caller or untargeted, plus \`categories[]\`/\`severities[]\`.` (design §5 verbatim).
3. NOTIFY-5 row (`docs/context-constitution.md:17`):
   - **Rule:** `RegisterPushSubscription`, `ListAlerts`, `StreamAlerts` and `AcknowledgeAlert` resolve the owner from
     `x-user-id` only (reject code 3 if absent; `StreamAlerts` rejects at open with `call.emit('error', { code: 3, details })`
     before registering a subscriber, the NOTIFY-18 form). `AcknowledgeAlert` updates only an alert visible to the caller
     (`target_user_id = $1 OR target_user_id IS NULL`) and answers code 5 for a missing, not-visible or malformed id.
   - **Why:** add "On a broadcast alert `acknowledged_by`/`acknowledged_at` are last-writer-wins: one flag per alert, so a later visible caller overwrites them (accepted residual, feature 378 D-4). Do not read them as the first acknowledger."
   - **Evidence:** add `#streamAlerts`, `#acknowledgeAlert`, `#matchesSubscriber`.
   - Keep the column structure.
4. NOTIFY-7 row (`:19`): change "the OPPOSITE of NOTIFY-5's header-only `RegisterPushSubscription` / `ListAlerts`" to
   "the OPPOSITE of NOTIFY-5's header-only `RegisterPushSubscription` / `ListAlerts` / `StreamAlerts` / `AcknowledgeAlert`".
5. Root `docs/context-constitution.md:35` (PLAT-11): delete `notify \`StreamAlerts/Acknowledge\`, ` from the landmine list. The sentence then reads "… trading `SnapshotOfflinePositions.user_id`, and identity `ListAuthorizedApps/RevokeAuthorizedApp`." Change nothing else in the row.

**Verification**:
```bash
grep -n "StreamAlerts\` and \`AcknowledgeAlert\` are header-only" services/xstockstrat-notify/CLAUDE.md
grep -n "header caller or untargeted" services/xstockstrat-notify/CLAUDE.md
grep -n "NOTIFY-5" services/xstockstrat-notify/docs/context-constitution.md | grep -c "AcknowledgeAlert"   # ≥ 1
grep -n "last-writer-wins" services/xstockstrat-notify/docs/context-constitution.md
grep -c "notify \`StreamAlerts/Acknowledge\`" docs/context-constitution.md   # → 0
```

---

## Deviation Log

_Populated by /sdd-execute as implementation proceeds._

### Deviation: Step 1 — proto: deprecate the body `user_id` on StreamAlertsRequest and AcknowledgeAlertRequest
**Spec said**: `buf breaking --against '<repo-root>/.git#branch=feature/fix-notify-streamalerts-and,subdir=packages/proto'`
**Actual**: Ran `buf breaking --against '<worktree-root>/.git#ref=refs/remotes/origin/feature/fix-notify-streamalerts-and,subdir=packages/proto'` (buf 1.72.0). It passed with no findings, and `buf lint` passed. Both greps matched their expected counts (3 and 2).
**Reason**: The batch worktree is a detached checkout and has no local `feature/fix-notify-streamalerts-and` branch. With `branch=`, buf fails with `couldn't find remote ref feature/fix-notify-streamalerts-and`. `ref=` points at the same commit through the remote-tracking ref.
**Disposition**: CI-equivalent fallback. CI `proto-freshness` runs `buf breaking` against `main-dev` independently.

### Deviation: Step 2 — proto-gen: regenerate stubs and check the consumers compile against `@deprecated`
**Spec said**: `./scripts/buf-gen.sh` … `cd services/xstockstrat-ui && pnpm run lint && pnpm run typecheck` / `cd ../xstockstrat-notify && pnpm run build`
**Actual**:
- The Docker daemon was not running, so I used the host-native toolchain per `docs/runbooks/codegen-toolchain-host-setup.md`, pinned to `Dockerfile.codegen`: buf 1.72.0; protoc-gen-go v1.36.11, protoc-gen-go-grpc v1.6.2 and protoc-gen-connect-go v1.19.2, all built with `GOTOOLCHAIN=go1.27.0`; grpcio-tools 1.80.0 in a scratch venv; the TS plugins from the main checkout's `packages/proto/gen/ts/node_modules/.bin`. Before the proto edit, the baseline regen was byte-identical to the committed stubs.
- `buf-gen.sh`'s last stage (`pnpm --filter @xstockstrat/proto run build`, i.e. `tsc`) exited 2. It reported 11 × TS2307 (`@grpc/grpc-js` not found) and 913 × TS2580 (`Buffer` not found), and printed the same count before and after the edit. `tsc` still emitted `dist/`: the baseline run left `dist/` byte-identical, and the post-edit run changed only `dist/notify/v1/*`.
- Instead of that stage, a `tsc -p` typecheck of the regenerated `gen/ts`, with `@grpc/grpc-js` and `@bufbuild/protobuf` mapped to the main checkout's installed deps, came back clean.
- `git status --porcelain packages/proto/gen` lists only `notify/v1` stubs. The `@deprecated` count in the `notify.ts` diff is 2.
- The xstockstrat-ui `lint` (warnings only, none on `traderBff.ts`), the xstockstrat-ui `typecheck`, and the notify `build` all passed.
**Reason**:
- A batch worktree may not run a Node package install, so `packages/proto/gen/ts/node_modules` is absent and `tsc` cannot resolve the package's dependencies there. The errors are dependency resolution only.
- The consumer checks resolve `@xstockstrat/proto` through the linked main-checkout `node_modules`, so they typechecked the main checkout's stubs, not the regenerated ones. The regenerated delta is the JSDoc `@deprecated` plus the descriptor bytes. `tsc` never errors on `@deprecated`, and neither `services/xstockstrat-ui/.eslintrc.json` nor `services/xstockstrat-notify/.eslintrc.json` enables a deprecation rule, so the result would be the same.
**Disposition**: CI-equivalent fallback. CI `proto-freshness` and the ui/notify jobs re-run these checks against the regenerated stubs.
