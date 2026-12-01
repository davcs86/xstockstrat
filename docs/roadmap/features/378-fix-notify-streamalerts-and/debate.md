# Debate Register: fix-notify-streamalerts-and

**State**: approved
**Mode**: full
**Rounds run**: 2 (round numbers continue across runs; the mode's 2–5 / 1 bounds count this run only)

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-11-30 | /sdd-batch | 6 | 5 | 0 | 5 | 0 | yes |
| 2 | 2026-11-30 | /sdd-batch | 3 | 2 | 9 | 4 | 0 | yes |

## Settled Decisions

<!-- Status: settled → superseded by D-m (only after a user-approved REOPEN) -->
| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | StreamAlerts rejects a missing x-user-id via synchronous call.emit('error', {code:3, details:'x-user-id header required'}) before subscribers.set; no `message` field, no deferral unless the RED wire test fails. | notifyServiceImpl.ts:132,:180; grpc-js 1.14.7 server-call.js:25-40,:121-124,:152-155; fails.md 2026-11-20 | settled |
| D-2 | 1 | Owner for StreamAlerts and AcknowledgeAlert is header-only; no body userId fallback; matchesSubscriber drops the `sub.userId &&` short-circuit (fail-closed). | notifyServiceImpl.ts:241,:282,:400; fails.md 2026-10-07 rule at fails.md:2781; test.ts:126 | settled |
| D-3 | 1 | AcknowledgeAlert = header check (code 3) → ALERT_ID_RE guard (code 5, zero queries) → single UPDATE with inline (target_user_id = $1 OR target_user_id IS NULL) predicate; rowCount 0 → code 5. | notifyServiceImpl.ts:17,:287,:295; 001_notify_alerts.up.sql:7 | settled |
| D-4 | 1 | Re-acknowledge keeps last-writer overwrite of acknowledged_by/acknowledged_at; COALESCE first-acknowledger not adopted — recorded in design.md as accepted residual. | 001_notify_alerts.up.sql:17-19; @AC-5 @feature-203 PRESERVE | settled |
| D-5 | 1 | Proto change is annotation-only ([deprecated = true] on StreamAlertsRequest.user_id and AcknowledgeAlertRequest.user_id); BFF traderBff.ts:100 spread left in place; no e2e mock change. | notify.proto:91,:99,:107; @AC-5/@AC-9 @feature-196; mock-backend.ts:714; adversary grep of xstockstrat-ui eslint/tsconfig | settled |
| D-6 | 1 | Wire reject test asserts percent-encoded grpc-message (response headers first, then trailers), subscribers.size 0, stream_error evictions 0 and subscribers gauge unchanged; acknowledge tests assert SQL text, params[0]=header, rowCount-0→5, zero queries on malformed/no-header. | notifyServiceImpl.test.ts:1026-1028; webhookWorker.test.ts:757-761 | settled |
| D-7 | 2 | AcknowledgeAlert treats `(result.rowCount ?? 0) === 0` as not-found (code 5), failing closed on an omitted rowCount; acknowledge tests use capturingPool (never makePool) and include a no-rowCount stub → code 5 assertion. | notifyServiceImpl.ts:349; notifyServiceImpl.test.ts:50-56 (makePool lacks rowCount), :531 (capturingPool rowCount); fails.md 2026-10-07 | settled |
| D-8 | 2 | Test migration: registerSubscriber(impl, userId='u-sub') gains metaCall-style metadata and is reused at :730/:784 (same shape at :753-758 and webhookWorker.test.ts:770); the feature-316 raw-http2 test at :952-957 adds 'x-user-id': 'u-wire'; the @AC-2 unit test uses a stalledCall-style (:829-834) listener-dispatching emit mock; the RED signature of the old fixtures is TypeError 'call.emit is not a function'; the :689-717 fixtures are left unchanged. | notifyServiceImpl.test.ts:328-330,:538-543,:689-717,:829-834,:952-957,:975; webhookWorker.test.ts:770; test.ts:126 | settled |
| D-9 | 2 | The RED raw-http2 reject test runs before the handler is written, and the observed grpc-status is recorded in context.md; the reject emit is not wrapped in try/catch. | fails.md:3976-3979 (2026-11-20 fix-notify-stream-contract); notifyServiceImpl.ts:131-135 | settled |

## Rejected Alternatives (locked)

<!-- Status: locked → reopened @ round N (user, context.md <ISO>) -->
| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | call.destroy(err) / call.end() for stream reject | destroy() sends no status on grpc-js 1.14.7; end() sends OK | locked |
| R-2 | 1 | grpc-js server interceptor enforcing x-user-id | Would gate the ungated EmitAlert and the NOTIFY-7 fallback; it needs an allowlist, a larger blast radius | locked |
| R-3 | 1 | SELECT-then-UPDATE acknowledge | Two round-trips on a 1-conn direct pool plus a race window | locked |
| R-4 | 1 | AND acknowledged = false guard returning code 5 | A behavior change beyond the spec that conflates not-visible with already-acknowledged | locked |
| R-5 | 1 | setImmediate/queueMicrotask-deferred stream reject (pre-emptive) | Speculative per C-18; the source shows a synchronous emit is handled. Use it only if the RED test fails | locked |
| R-6 | 2 | Strict `rowCount === 0` check in AcknowledgeAlert | Fails open (success:true) when a driver or stub omits rowCount; `?? 0` matches the :349 precedent and fails closed | locked |
| R-7 | 2 | A third parallel stream-call test helper | Duplicates metaCall and registerSubscriber (C-18); extend registerSubscriber instead | locked |

## Objections

<!-- Status: open → closed @ round N (<how>) | waived @ round N (user) | reopened @ round N (user) -->
| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | Wire assertion on grpc-message must account for percent-encoding (response headers first, then trailers). | no | closed @ round 2 (Proposal r2 specifies the reject test reading response headers then trailers, asserting grpc-status '3' and decodeURIComponent(grpc-message) === 'x-user-id header required' (:1026 precedent).) |
| O-2 | 1 | Reject test must pin stream_error evictions == 0 and the subscribers gauge unchanged (@AC-32 feature-294). | no | closed @ round 2 (The reject test asserts subscribers.size 0, stream_error evictions 0 and the subscribers gauge unchanged (:1027-1028).) |
| O-3 | 1 | Stub-pool acknowledge tests must use the SQL-shape/params/rowCount/zero-query assertions, with an Open Thread that visibility is not proven against a DB. | no | closed @ round 2 (The capturingPool SQL-text, params[0]=header, rowCount-0 → 5 and zero-query assertions are specified, plus a design.md Open Thread on live-DB visibility.) |
| O-4 | 1 | Broadcast re-acknowledge overwrites acknowledged_by; it must be recorded explicitly as an accepted residual or fixed via COALESCE. | no | closed @ round 2 (Accepted as a residual per D-4 and recorded in design.md Accepted Residuals with the stated rationale.) |
| O-5 | 1 | The notify CLAUDE.md:32 header-only bullet must include StreamAlerts and AcknowledgeAlert. | no | closed @ round 2 (Exact CLAUDE.md:32-33 wording given, plus matching NOTIFY-5 (:17) and NOTIFY-7 (:19) edits.) |
| O-6 | 2 | O-6: rowCount === 0 fails open on an undefined rowCount; use (rowCount ?? 0), use capturingPool, and add a no-rowCount → code 5 test. | no | closed @ round 2 (Adopted: (result.rowCount ?? 0) === 0 → code 5, capturingPool-only acknowledge tests, and a no-rowCount stub test.) |
| O-7 | 2 | O-7: Old stream mocks have no metadata or emit, so they fail with a TypeError rather than code 3; the impl-spec must state this RED signature and use an emit-dispatching mock for the @AC-2 unit test. | no | closed @ round 2 (Adopted: the TypeError RED signature is stated in the impl-spec, and the @AC-2 unit test uses a stalledCall-style emit-dispatching mock; no try/catch.) |
| O-8 | 2 | O-8: The feature-316 raw-http2 backpressure test (:952-957) must add the x-user-id header, or it times out at :975. | no | closed @ round 2 (Adopted: ':952-957 adds x-user-id u-wire' is listed explicitly in the impl-spec.) |
| O-9 | 2 | O-9: Header literals across about 6 stream call sites; extend registerSubscriber rather than adding a new helper. | no | closed @ round 2 (Adopted: registerSubscriber is extended with metaCall-style metadata and reused; no new helper.) |

## Reopen Petitions

<!-- Verdict: dropped (evidence not new — already on record at <ID>) | pending user | user reopened | user declined -->
| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
