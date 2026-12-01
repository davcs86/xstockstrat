# Context Log: fix-notify-streamalerts-and

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-30 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md`: notify StreamAlerts and AcknowledgeAlert trust a body user_id
- Severity: SEV-3 (Severity field; single SEV token in report)
- Config-only fix possible: no → not Track B; SEV-3 → routed to SDD path (Track C)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenario), context.md
- Report sidecar stamped `triaged` / `ref: feature:378-fix-notify-streamalerts-and`
- Affected services (from report): xstockstrat-notify (provider); xstockstrat-ui (consumer — `src/components/shared/AlertStream.tsx`, `src/lib/traderBff.ts`, e2e mock-backend)
- Root cause hypothesis: see product-spec.md § Root Cause Hypothesis (from report)
- Recommended design depth: full → `/sdd-design fix-notify-streamalerts-and` (rationale: escalate signal: ≥2 affected services — `xstockstrat-ui` is a named consumer surface (C-14) of both RPCs; also a likely proto touch (`notify.proto:91` comment `empty = all` and the body `user_id` fields become ignored/deprecated) and an authz-bypass impact type)
- Development branch: feature/fix-notify-streamalerts-and

## Session 2026-11-30 — sdd-review product-spec

- Product spec approved. Status: draft → spec-ready. Criteria verdict: PASS WITH WARNINGS (0 fails, 0 Floor breaches).
- Warnings (4) and their disposition:
  1. C-15: FR-3 promises NOT_FOUND for a nonexistent or malformed `alert_id`, with no scenario. **Resolved:** added `@AC-6` (Scenario Outline, nonexistent and malformed `alert_id` rows) to `acceptance.feature`; product-spec AC range updated to `@AC-1`…`@AC-6`.
  2. C-15 (advisory): FR-1 "neither widens nor narrows" lacks a case showing an empty or caller-naming body does not narrow delivery. **Already covered, no edit:** in `@AC-1` the empty-body stream and the foreign-body (`user-b`) stream both must receive user-a's targeted alert and the untargeted alert, so neither body value narrows delivery. A body naming the caller equals the header, so it cannot differ in outcome.
  3. C-14: whether the e2e mock-backend `StreamAlerts` handler (`services/xstockstrat-ui/e2e/mock-backend.ts`) must mirror the header-only filter was unresolved. **Deferred to design:** product-spec Consumer Surface now states it is an open question settled at `/sdd-design` recon and recorded in `design.md`. Open thread for `/sdd-design`.
  4. Criterion 5: proto change stated only conditionally for a field removal. **No action:** the additive `[deprecated = true]` path is explicitly non-breaking and does not trigger the 2-owners + platform-lead gate; removal stays out of scope.
- Overlap findings: CLEAN — no collision with any live feature. Low-risk shared context only: notify service dir shared with 324-fix-ci-enforcement-gaps (`package.json`) and 322-fix-retired-surface-proto-cleanup (`configWatcher.ts`, trading.proto only), different files; xstockstrat-ui shared with 325/330/337/357, none touching `AlertStream.tsx`, `traderBff.ts` or the mock-backend `StreamAlerts` handler. Peer batch features 376/377/379 share no resource. No merge-order entry needed.
- Recommended design depth: full (2 affected services with a named UI consumer surface (C-14), an additive proto touch on `notify.proto`, authz-bypass impact).

### OPERATOR DECISIONS (binding, recorded 2026-11-30)

- Standing authorization (operator instruction in Claude Code session session_01NpS3HUK8kHaucYF2BrRoae on 2026-11-30: design gate = 'Auto approve, but it should address all warnings in the impl-spec review loop'): the orchestrator auto-approves the design gate once rounds >= 2, no unresolved Floor (F-*) breach and no blocking objection remain, and every CHANGE to an existing @AC business rule is covered by an operator decision below.
- Impl-spec review loop: address EVERY warning (not only clearly-correct/cheap ones); anything that genuinely cannot be addressed must be recorded as an Open Thread with the reason.

## Session 2026-11-30 — sdd-design

- Phase 0 Recon: wrote recon.md (services: xstockstrat-notify (provider), xstockstrat-ui (consumer); key reuse patterns: the getAlert header read + ALERT_ID_RE + visibility predicate (`notifyServiceImpl.ts:241,:282-301`), and the eviction stream-error form `call.emit('error', {code, details})` (`:132`)).
- Phase 1 Grilling: 2 rounds (full, run by /sdd-batch). Adversary verdict in round 2: SOUND. Chosen approach: StreamAlerts and AcknowledgeAlert become header-only (missing x-user-id → code 3; the stream rejects via synchronous `call.emit('error')` before `subscribers.set`); AcknowledgeAlert does ALERT_ID_RE → a single visibility-predicate UPDATE → `(rowCount ?? 0) === 0` → code 5; `matchesSubscriber` fails closed; proto `user_id` fields are annotation-only `[deprecated = true]`; no UI change. Rejected: R-1..R-7 (destroy/end, interceptor, SELECT-then-UPDATE, acknowledged=false guard, pre-emptive deferred emit, strict `rowCount === 0`, third test helper).
- Decisions: D-1..D-9 in debate.md. Accepted residual: broadcast re-acknowledge is last-writer-wins on acknowledged_by/acknowledged_at (D-4, O-4). BFF `traderBff.ts:100` spread and e2e mock-backend `streamAlerts` are left unchanged (D-5; settles product-spec review warning 3).
- Constitution rules touched: C-01, C-03, C-11, C-14, C-15, C-16, C-18, F-01, F-04, F-06, F-07, P-02, PLAT-4, NOTIFY-5, NOTIFY-7. Floor breaches: none.
- Business rules: @AC-1..@AC-6 (feature-378) EXTEND; all cross-feature rules PRESERVE; no CHANGE, so no operator CHANGE decision required.
- Approval: auto-approved under the operator's standing design-gate authorization (operator instruction in Claude Code session session_01NpS3HUK8kHaucYF2BrRoae on 2026-11-30: 'Auto approve, but it should address all warnings in the impl-spec review loop'): rounds >= 2, no Floor breach, no blocking objection.
- Carry-forward obligation (non-blocking): the impl-spec must carry O-1..O-9 verbatim (wire-test assertions, capturingPool assertions, Accepted Residual, CLAUDE.md:32-33 + NOTIFY-5/-7 wording, `rowCount ?? 0` + no-rowCount test, TypeError RED signature + emit-dispatching mock, explicit `:952-957` header addition, single extended registerSubscriber helper). The impl-spec review loop must address every warning.
- Status: spec-ready → design-approved.

### Open Threads (from design.md Open Risks)

- [ ] Synchronous `emit('error')` trailers-only wire status not yet observed on this repo's wire — run the RED raw-http2 reject test before writing the handler and record the observed grpc-status here; deferred emit (R-5 exception) is the fallback. Target: notify service+test step (RED phase).
- [ ] Visibility/no-change is proven at SQL-shape + rowCount level, not against a live DB (O-3). Target: notify service+test step (note in step).
- [ ] Broadcast acknowledged_by is last-writer-wins (accepted residual); audit consumers could assume first acknowledger. Target: notify docs step.
- [ ] Any non-UI caller of StreamAlerts/AcknowledgeAlert without x-user-id now gets code 3; recon found none. Target: notify service+test step (repo-wide grep).
- [ ] Regenerated TS stubs mark user_id @deprecated; a lint rule could flag `traderBff.ts:100`. Target: proto step (`pnpm lint` + `tsc` in xstockstrat-ui).
- [ ] A missed streamAlerts test call site fails with a TypeError or 5 s timeout. Target: impl-spec enumerates `notifyServiceImpl.test.ts:330,:730,:753-758,:784,:836,:952-957` and `webhookWorker.test.ts:770`.

## Session 2026-11-30 — sdd-spec

- Generated implementation-spec.md with 6 steps. Status → implementation-ready.
  - Steps 1+2 (proto + proto-gen) form one atomic unit.
  - Steps 3+4 (notify service + test) form one atomic unit: the handler change turns every un-migrated `streamAlerts` fixture into `TypeError: call.emit is not a function`.
  - Step 5 is the /trader BFF header pin.
  - Step 6 is docs.
- Scenario coverage (C-15): `@AC-1`..`@AC-6` are all covered by Step 4. `@AC-1` is also covered by Step 5 (consumer half).
- Key codebase findings (re-grepped at `e6169817e`):
  - The recon line refs still hold: `streamAlerts` `notifyServiceImpl.ts:169` (`:174` body filter, `:180` `subscribers.set`), `acknowledgeAlert` `:196-206`, `matchesSubscriber` `:399-402`, `ALERT_ID_RE` `:16`, the getAlert header/regex/predicate `:282-295`, the `rowCount ?? 0` precedent `:349`, and the eviction emit `:132`.
  - Stream test call sites: `registerSubscriber` `:328-336` (7 callers), `:730`, `:753-763`, `:784`, `stalledCall` `:817-836`, the raw-http2 test `:952-957`/`:963`/`:975`, and `webhookWorker.test.ts:770`.
  - `capturingPool` (`:524`) returns `rowCount: rows.length`. `makePool` (`:50`) returns no `rowCount`, so it is not used for acknowledge tests.
  - The tracked stubs for the proto-gen step include `packages/proto/gen/ts/dist/notify/v1/*`.
  - No migration (last notify migration is `005_email_outbox`), no config key, no new outbound call.
- Spec-level decisions (refinements within the design; none reverses a D-n or revives an R-n):
  - **O-9 mechanics.** `registerSubscriber(impl, userId = 'u-sub')` is extended by spreading the existing `metaCall`. The sites that need a custom request, write, on or emit (`:730`, `:753`, `:784`, `stalledCall`) spread `...metaCall(...)` instead of calling `registerSubscriber`, because they cannot call it as is. `webhookWorker.test.ts:770` adds the same `metadata` shape inline (`metaCall` is file-local). There is no third helper (R-7).
  - **C-14.** A characterization vitest (Step 5, `TDD: N/A`) pins that `traderBff.ts` `streamAlerts` forwards `x-user-id`. No existing UI test did. After this fix the header is the stream's only identity, so this gives the named /trader surface a step without a UI source change (D-5 kept).
  - **C-16.** The durable suite `services/xstockstrat-notify/acceptance/fix-notify-streamalerts-and.feature` (design §5) is written by `/sdd-execute`'s integration promotion (ALL-DONE 2.5), not by a step, so it is not promoted twice.
  - **Root PLAT-11** (`docs/context-constitution.md:35`) lists "notify `StreamAlerts/Acknowledge`" as live body-`user_id` readers. That goes stale with this fix, so Step 6 removes it. It was not in design §5's doc list, so the addition is recorded here.
  - **notify `CLAUDE.md:32`.** The design §5 sentence is used verbatim, and the existing "Per-user read state (`notify.alert_reads`, feature 203):" prefix is kept.
  - **Accepted residual (O-4/D-4).** Broadcast last-writer-wins on `acknowledged_by` is documented in the NOTIFY-5 row (Step 6).
  - **Constitution IDs.** design.md's Constitution list cites `F-01`/`F-06`/`F-07` with meanings that do not match `docs/sdd/constitution.md` (there F-01 is the migration rule, F-06 the DB budget, F-07 hardcoded config). The intended rules are F-04 (wire pinned by test), F-05 (green at every commit, which the Lands-with units serve) and C-08/P-06 (red-before-green). The spec cites the latter. No Floor rule is at risk.

### Open Threads

- [ ] Synchronous `emit('error')` trailers-only wire status not yet observed. Step 4 (h) records it. Fallback: Step 3 (a)5 deferred emit.
- [ ] O-3: acknowledge visibility/no-change is proven at SQL-shape + rowCount level only (no live-DB harness in notify; accepted under C-18).
- [ ] If `next lint` flags the deprecated `userId` at `traderBff.ts:100` after regen (Step 2), stop and get operator sign-off before removing it (D-5 reversal).

## Session 2026-11-30 — sdd-review impl-spec

- MODE B, advisory: lifecycle stays `implementation-ready`. Criteria verdict: PASS WITH WARNINGS (0 fails, 9 warnings, 0 Floor breaches). Overlap: WARN. Collisions are file-level and rebase-only: `services/xstockstrat-notify/CLAUDE.md` with 322, `docs/context-constitution.md` with 320. No merge-order entry is needed.
- Version check: the spec reviewed at `c6ff3594e` cited `e6169817e`. `git diff e6169817e c6ff3594e -- services packages docs/context-constitution.md` is empty, so all cited `path:line` evidence still holds. Re-confirmed: `notify.proto:91/:99/:107`, `notifyServiceImpl.ts:170/:174/:180/:196/:200/:215`, and the 13 tracked `notify/v1` stubs.
- Addressed (in implementation-spec.md):
  1. Header line 9 now records the re-confirmation at `c6ff3594e`.
  2. Step 2 Files: the open-ended "any other" bullet is replaced with the exact list of the 13 tracked `notify/v1` stubs. Four (`notify_grpc.pb.go`, `notify.connect.go`, `notify_pb2_grpc.py`, `notify_connect.ts`) are not expected to change and are staged only if rewritten; `__init__.py` should not change.
  3. Step 1 Verification: all commands now run from the repo root. The buf call runs in a `( cd packages/proto && … )` subshell, so the greps resolve as written.
  4. Step 2 Verification: the redundant `grep -v` half of the porcelain check is removed, leaving only `test -z`.
  5. Step 3/4 Lands-with: Step 4 now has an explicit "Execution order" (write the tests → RED run → apply Step 3 → GREEN). It names wire test (h) as the main execution risk, because (h) alone decides whether the Step 3 (a)5 deferred-emit fallback is needed. The Step 3 Verification runs only after Step 4's GREEN run.
  6. Step 3: (a)3 now keeps `const req = call.request;` (`:170`), which categories, severities and includeAcknowledged still read. The grep expectation is pinned to exactly one hit, `:215` markAlertRead.
  7. Step 5: one sentence added. Existing Playwright coverage (`e2e/trader/alert-stream.spec.ts`, `stream-reconnect.spec.ts`) goes through the BFF to `mock-backend.ts:714`, which ignores the request. That coverage applies unchanged, so no e2e change is needed.
  8. Step 4 (f), C-18: one approach is chosen. The `@AC-2` unit call object is an inline one-off. The optional `metadata:false` opt on `stalledCall` is ruled out as a speculative parameter.
- Still open (carried to the /sdd-execute checkpoint):
  - [ ] O-3 / C-16 (review warning 8): the acknowledge visibility and no-change guarantees are proven only at SQL-shape and rowCount level against a stub pool. A wrong UPDATE predicate against a real DB is the residual risk. This cannot be addressed in this feature: notify has no live-DB test harness, and adding one is beyond C-18 scope. The Open Thread stays open.
  - [ ] Wire status of the synchronous `emit('error')` reject (Step 4 (h)) has not been observed yet. Record it at execute time; it decides the Step 3 (a)5 fallback.

## Session 2026-11-30 — sdd-execute sequential (sdd-batch-execute)

- Up-front plan confirmed by the operator, directive `conditional`, for pending steps 1-6. Approved record (verbatim):
  `{"dev":"2c517df45b6784c3c3000da677ed8868d6128a02","directive":"conditional","mainDev":"7233c52d41ddeede8d961071c628ea6b5591cc26","mismatches":[{"detail":"Codebase Evidence says `ALERT_ID_RE` is at notifyServiceImpl.ts:16. It is actually at :17 (`const ALERT_ID_RE = /^[0-9a-f]{8}-...$/i;`). Line :16 is `const WEBHOOK_PAYLOAD_MAX_BYTES = 64 * 1024;`. This is a one-line offset and the symbol exists. Every other cited line matches: :169/:170/:174/:180/:191-193/:196-204/:215/:241-244/:282-289/:295/:349/:132/:399-402, plus migration 001 :7/:13/:17-19, and the last migration is 005_email_outbox. The Files path services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts exists. The only acknowledgeAlert/AcknowledgeAlert hit in services+scripts (non-gen, non-dist) is notifyServiceImpl.ts:196, as the spec expects.","n":3},{"detail":"Helper line offsets in notifyServiceImpl.test.ts: (1) `makeImpl` is at :59-62, not :58-61 (:58 is blank). (2) `callGetAlert` is at :1266-1269, not :1265-1268 (:1265 is blank). (3) The getAlert no-header template `it('a missing x-user-id header is code 3 with no query; ...')` is at :1310-1315, not :1312-1317 (:1312 is its callGetAlert line). All symbols exist. Every other cited anchor matches: registerSubscriber :328/:331, its 7 callers, emitAndFlush :339, capturingPool :524-536, metaCall :538-543, matchesSubscriber describe :664, streamAlerts describe :726/:730/:732/:753-754/:784-785, gauge precedent :795, emitOnce :806, stalledCall :813-836, until :926, grpc-js describe :934, headers :952-957 (no x-user-id), body userId '' :963, until subscribers.size===1 :975, the 5 s timer :1018, trailer asserts :1024-1028, getAlert describe :1244, collectingReader import :31. webhookWorker.test.ts:770-776 matches. Both Files paths exist.","n":4}],"pending":[1,2,3,4,5,6],"specHash":"c7fb04a15bf21e634e3e16782b6d385f05d5d2b9"}`
- Merged origin/main-dev `7233c52d4` into the branch (`242b77bd6`). The resolver and ledger-guard came back clean.
- Re-spec commits (`git log --first-parent origin/main-dev..HEAD`):
  - `b46f221fa` respec(fix-notify-streamalerts-and): align steps 3,4 with current codebase. This is a line-anchor-only fix: `ALERT_ID_RE` :16→:17, `makeImpl` :58-61→:59-62, `callGetAlert` :1265-1268→:1266-1269, getAlert no-header template :1312-1317→:1310-1315.
- Tooling detection: pnpm 9.15.9 is present. The default `node` is v22; Node 24 is at `/opt/node24/bin`, so put it on PATH for the Node steps. `buf` is not on the host and the Docker daemon is not running. For Steps 1-2, start `dockerd` and use the `Dockerfile.codegen` path, or fall back to `docs/runbooks/codegen-toolchain-host-setup.md`.
- Status: `implementation-ready` → `in-progress`.

```sdd-batch-setup
{"mainDev":"7233c52d41ddeede8d961071c628ea6b5591cc26","date":"2026-11-30"}
```

## Session 2026-11-30 — sdd-execute sequential (steps 1+2)

Tooling setup (steps 1+2): go1.27 ✓ · buf ⬇ 1.72.0 · protoc-gen-go/-go-grpc/-connect-go ⬇ (pinned, built with go1.27.0) · grpcio-tools ⬇ 1.80.0 (scratch venv) · TS plugins ✓ (main-checkout gen/ts .bin) · Docker ✗ (daemon not running → host-native fallback) · pnpm ✓ 9.15.9 · node ✓ v24 (/opt/node24/bin)

### Step 1 — proto: deprecate the body `user_id` on StreamAlertsRequest and AcknowledgeAlertRequest [done]
- Atomic unit steps 1+2. Added `[deprecated = true]` and the feature-312 DEPRECATED comment to `StreamAlertsRequest.user_id = 1` and `AcknowledgeAlertRequest.user_id = 2`. The stale `empty = all` comment on the first field is gone. `buf lint` and `buf breaking` pass. TDD: N/A (proto).
- Files modified: `packages/proto/notify/v1/notify.proto`
- Deviations: `buf breaking` ran with `ref=refs/remotes/origin/feature/fix-notify-streamalerts-and` instead of `branch=`, because a detached worktree has no local branch (see the Deviation Log).

### Step 2 — proto-gen: regenerate stubs and check the consumers compile against `@deprecated` [done]
- Atomic unit steps 1+2. Regenerated the notify/v1 stubs. The diff is confined to notify/v1. The TS stubs carry 2 new `@deprecated` tags, and Go has `// Deprecated:`. xstockstrat-ui `lint` (no finding on `traderBff.ts:100`, so the D-5 open thread did not trigger), xstockstrat-ui `typecheck` and notify `build` pass. TDD: N/A (generated code).
- Files modified: `packages/proto/gen/go/notify/v1/notify.pb.go`, `packages/proto/gen/python/notify/v1/notify_pb2.py`, `packages/proto/gen/ts/notify/v1/notify.ts`, `packages/proto/gen/ts/notify/v1/notify_pb.ts`, `packages/proto/gen/ts/dist/notify/v1/notify.d.ts`, `packages/proto/gen/ts/dist/notify/v1/notify_pb.d.ts`, `packages/proto/gen/ts/dist/notify/v1/notify_pb.js` (the other 6 tracked notify/v1 stubs were not rewritten)
- Deviations:
  - Host-native codegen (Docker daemon not running).
  - `buf-gen.sh`'s `tsc` stage exits 2 in the worktree because there is no `gen/ts/node_modules`. A clean `tsc -p` typecheck against the main checkout's deps replaces it.
  - The consumer checks resolved the main checkout's stubs through the linked `node_modules`.
  - Full detail is in the Deviation Log. CI `proto-freshness` is the authoritative gate.

## Session 2026-11-30 — sdd-execute sequential (steps 3+4)

Tooling setup (steps 3+4): node ✓ v24 (/opt/node24/bin) · pnpm ✓ 9.15.9 · notify node_modules ✓ (linked from the main checkout; no install)

### Step 3 — service: header-only StreamAlerts and AcknowledgeAlert in notify [done]
- Atomic unit steps 3+4. `streamAlerts` reads `x-user-id` from metadata and, when it is missing, rejects with a synchronous `call.emit('error', { code: 3, details })` before `subscribers.set`. The subscriber's `userId` now comes from the header. `acknowledgeAlert` is header-only (code 3), uses the `ALERT_ID_RE` guard (code 5, no query) and runs one predicate UPDATE; `(rowCount ?? 0) === 0` answers code 5. `matchesSubscriber` fails closed on an empty `sub.userId`.
- Wire status (design Open Risk 1, Step 4 (h)): the synchronous emit is answered trailers-only, as `grpc-status: 3` and `grpc-message: x-user-id%20header%20required` in the **response headers**. A scratch raw-http2 probe against the compiled handler confirmed it. The Step 3 (a)5 deferred-emit fallback was not needed.
- Repo-wide grep (Open Risk 4): `acknowledgeAlert` has no caller outside `notifyServiceImpl.ts` and its tests. The UI `streamAlerts` callers are `traderBff.ts` (header-bearing), `AlertStream.tsx`, and the UI unit/e2e mocks. `req.userId|call.request.userId` now has exactly one hit, markAlertRead (NOTIFY-7). It sits at `:232` now, not `:215`, because the new handler lines shifted it.
- Files modified: `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts`
- Deviations: none

### Step 4 — test: migrate the streamAlerts fixtures and add the @AC-1..@AC-6 regression tests [done]
- Atomic unit steps 3+4. I migrated every `streamAlerts` fixture:
  - `registerSubscriber(impl, userId = 'u-sub')` spreads `metaCall`.
  - `:730`, `:753`, `:784` and `stalledCall` spread `...metaCall(...)`.
  - `webhookWorker.test.ts:770` has inline `metadata`.
  - The raw-http2 backpressure test sends `x-user-id: u-wire`.
- New tests: `@AC-1` (provider stream plus the `matchesSubscriber` fail-closed invariant), `@AC-2` unit (emit-dispatching mock) and wire (raw http2), and a `describe('acknowledgeAlert (feature 378)')` covering `@AC-3`..`@AC-6`, no-rowCount → 5 and DB error → 13. There is no new helper module, and `metaCall(` count is 22 → 35.
- TDD: AC-1..AC-6 red: 10 new cases failed on the pre-Step-3 tree (436 tests, 426 pass, 10 fail). The failures were behavioral:
  - `true !== false` on the fail-closed invariant;
  - the empty-body stream received `['user-b','user-a','']`;
  - `emitted` was `[]`;
  - the wire test hit `no end within 5 s`;
  - the acknowledge cases saw `undefined !== 5/3`.
  The DB-error case passed, since it is existing behavior. → green: 436 tests, 436 pass, 0 fail. Coverage `All files 91.28 % lines`, and c8 check-coverage `--lines 40` passed. lint reported 0 errors and 441 warnings, the same count as the RED run.
- O-3 (Step 4 (j)): acknowledge visibility and no-change are proven only at SQL-shape and rowCount level against a stub pool. The Open Thread stays open.
- Files modified: `services/xstockstrat-notify/src/__tests__/notifyServiceImpl.test.ts`, `services/xstockstrat-notify/src/__tests__/webhookWorker.test.ts`
- Deviations: none

## Session 2026-11-30 — sdd-execute sequential (step 5)

Tooling setup (step 5): node ✓ v24 (/opt/node24/bin) · pnpm ✓ 9.15.9 · xstockstrat-ui node_modules ✓ (linked from the main checkout; no install)

### Step 5 — test: pin that the /trader BFF StreamAlerts forwards x-user-id [done]
- Added a `streamAlerts` mock to the `notifyClient` stub and one vitest case. It POSTs a connect+json `{}` envelope to `/trader/api/xstockstrat.notify.v1.NotifyService/StreamAlerts` via `dispatchConnect`, drains the body, and asserts that `streamAlerts` was called once with `x-user-id` `'u-a'`. No UI source change (D-5).
- TDD: red N/A — no behavior change; characterization test added (step `**TDD**: N/A`, AC-1 consumer half). Green: vitest `Tests  10 passed (10)` (9 existing + 1 new), `next lint` warnings only (none in the changed file), `tsc --noEmit` clean, and the C-12 fixtures grep found no matches (as expected).
- Files modified: `services/xstockstrat-ui/src/lib/__tests__/traderBff.test.ts`
- Deviations: none

## Session 2026-11-30 — sdd-execute sequential (step 6)

Tooling setup (step 6): none needed (docs step; Verification is grep only) · node ✓ (for `check-config-wiring.mjs --final`)

### Step 6 — docs: notify CLAUDE.md, NOTIFY-5/NOTIFY-7, and the root PLAT-11 landmine list [done]
- Notify `CLAUDE.md:32-33` now name `StreamAlerts`/`AcknowledgeAlert` as header-only and describe header-caller-or-untargeted matching (O-5). NOTIFY-5's Rule/Why/Evidence cover both RPCs, the NOTIFY-18-form stream reject, the visibility-predicate UPDATE with code 5, and the broadcast last-writer-wins `acknowledged_by` accepted residual (O-4/D-4; closes the docs-step Open Thread). NOTIFY-7 lists all four header-only RPCs. Root PLAT-11 no longer lists notify `StreamAlerts/Acknowledge` as a live body-`user_id` reader.
- TDD: N/A (docs). Verification (`.sdd-logs/v-1.log`): hits at CLAUDE.md `32:` and `33:`, NOTIFY-5 count `2`, `17:` last-writer-wins, PLAT-11 count `0`; `exit=1` is the last `grep -c` returning status 1 on its expected count of 0, so all five expectations hold.
- `node scripts/check-config-wiring.mjs --final` → `exit=0` (two pre-existing `REPORTED:` readers-disagree findings in analysis/trading, unrelated to this feature, which declares no config key). Status → `code-completed`.
- Files modified: `services/xstockstrat-notify/CLAUDE.md`, `services/xstockstrat-notify/docs/context-constitution.md`, `docs/context-constitution.md`
- Deviations: none

## Session 2026-11-30 (main session — corrected C-16 promotion plan, operator-approved)

- Plan built from the branch's acceptance.feature (the workflow's planner reads the stale main-dev copy). The LAST block is authoritative.

```sdd-batch-promotion-plan
## Promotion plan - fix-notify-streamalerts-and (feature 378) — CORRECTED 2026-11-30 (main session, operator-approved handling)

Built from acceptance.feature on origin/feature/fix-notify-streamalerts-and (6 scenarios); the workflow's scenario-promoter reads the
main checkout (main-dev), whose copy is the stale triage-era file. The LAST block is authoritative.

### Verdicts
| @AC | target suite (path) | CREATE/APPEND | verdict | note |
|---|---|---|---|---|
| AC-1 | services/xstockstrat-notify/acceptance/fix-notify-streamalerts-and.feature | CREATE | NEW | |
| AC-2 | services/xstockstrat-notify/acceptance/fix-notify-streamalerts-and.feature | CREATE | NEW | |
| AC-3 | services/xstockstrat-notify/acceptance/fix-notify-streamalerts-and.feature | CREATE | NEW | |
| AC-4 | services/xstockstrat-notify/acceptance/fix-notify-streamalerts-and.feature | CREATE | NEW | |
| AC-5 | services/xstockstrat-notify/acceptance/fix-notify-streamalerts-and.feature | CREATE | NEW | |
| AC-6 | services/xstockstrat-notify/acceptance/fix-notify-streamalerts-and.feature | CREATE | NEW | |

### Ready-to-write blocks
--- services/xstockstrat-notify/acceptance/fix-notify-streamalerts-and.feature (CREATE) ---
# Promoted from docs/roadmap/features/378-fix-notify-streamalerts-and/acceptance.feature at integration
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-378` tag.
# Durable business rules xstockstrat-notify already guarantees — a rule enters only by promotion
# from a reviewed feature acceptance.feature, never by hand-authoring.

Feature: fix-notify-streamalerts-and (bug fix)
  Regression guard for defect report docs/reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md: notify StreamAlerts and AcknowledgeAlert trust a body user_id.

  @AC-1 @FR-1 @regression @feature-378
  Scenario: StreamAlerts delivers only the header caller's targeted alerts plus untargeted alerts
    Given an open `StreamAlerts` stream with header `x-user-id: user-a` and an empty body `user_id`
    And a second open `StreamAlerts` stream with header `x-user-id: user-a` and body `user_id: "user-b"`
    When an alert targeted at `user-b` is emitted
    And an alert targeted at `user-a` is emitted
    And an untargeted alert is emitted
    Then neither user-a stream receives the alert targeted at `user-b`
    And both user-a streams receive the alert targeted at `user-a` and the untargeted alert

  @AC-2 @FR-2 @regression @feature-378
  Scenario: StreamAlerts without an x-user-id header is rejected
    When `StreamAlerts` is opened with no `x-user-id` header and body `user_id: "user-a"`
    Then the stream ends with gRPC code 3 and message `x-user-id header required`
    And no subscriber is registered, so a later alert targeted at `user-a` is not delivered on it

  @AC-3 @FR-3 @regression @feature-378
  Scenario: AcknowledgeAlert on an alert not visible to the caller is NOT_FOUND and changes nothing
    Given an unacknowledged alert targeted at `user-b`
    When `AcknowledgeAlert{alert_id: <user-b's alert>, user_id: "user-b"}` is called with header `x-user-id: user-a`
    Then the call fails with gRPC code 5 (`NOT_FOUND`)
    And the alert's `acknowledged` is still false and its `acknowledged_by` is unchanged

  @AC-4 @FR-3 @FR-4 @regression @feature-378
  Scenario: AcknowledgeAlert records the header caller, not the body user_id
    Given an unacknowledged alert targeted at `user-a`
    And an unacknowledged untargeted alert
    When `AcknowledgeAlert` is called for each alert with body `user_id: "anyone"` and header `x-user-id: user-a`
    Then each call returns `success = true`
    And each alert is acknowledged with `acknowledged_by = 'user-a'`

  @AC-5 @FR-5 @regression @feature-378
  Scenario: AcknowledgeAlert without an x-user-id header is rejected
    Given an unacknowledged alert targeted at `user-a`
    When `AcknowledgeAlert{alert_id: <user-a's alert>, user_id: "user-a"}` is called with no `x-user-id` header
    Then the call fails with gRPC code 3 and message `x-user-id header required`
    And the alert's `acknowledged` is still false and its `acknowledged_by` is unchanged

  @AC-6 @FR-3 @regression @feature-378
  Scenario Outline: AcknowledgeAlert on a nonexistent or malformed alert_id is NOT_FOUND and changes nothing
    Given an unacknowledged alert targeted at `user-a`
    When `AcknowledgeAlert{alert_id: <alert_id>, user_id: "user-a"}` is called with header `x-user-id: user-a`
    Then the call fails with gRPC code 5 (`NOT_FOUND`)
    And no alert row is changed, so the alert targeted at `user-a` is still unacknowledged

    Examples:
      | alert_id                               | case        |
      | "00000000-0000-0000-0000-000000000000" | nonexistent |
      | "not-a-uuid"                           | malformed   |

### Notes
- Dedup: notify suites + platform.feature grep for StreamAlerts/AcknowledgeAlert/acknowledged_by — existing hits (pwa-notifications:35, fix-push-untargeted-broadcast:17, notify-commsgun-channel:52/107, fix-notify-stream-contract, signal-map-instrumentation) assert delivery/filtering behaviour this feature preserves; fix-read-path-owner-trust covers ListAlerts only. No overlap, no CHANGE.
- Scenario text is copied verbatim from the branch acceptance.feature; only `@feature-378` is appended to each tag line.

### Coverage check
- Source scenarios: 6. Planned: 6 (NEW 6). Nothing skipped.
```

## Session 2026-12-01 (CI: feature status automation)

- Promotion PR #1674 merged to main
- Feature promoted and committed: 095a942406b4f1011fb4f490b34be692cb669c7b
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-01
