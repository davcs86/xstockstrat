# Product Spec: fix-notify-streamalerts-and

**Type**: bug
**GitHub Issue**: n/a (Issues disabled) — defect report `docs/reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-30

---

## Problem Statement

**Observed**

`StreamAlerts` takes its subscriber filter from the request body `user_id` and never reads the
`x-user-id` header. An empty body `user_id` subscribes to every user's targeted alerts, and a body
`user_id` naming another user subscribes to that user's alerts. `AcknowledgeAlert` updates any
`alert_id` with no owner check and writes `acknowledged_by` from the body `user_id`, so any caller
can acknowledge another user's alert under any (or an empty) name.

Feature 312 scoped only `ListAlerts` (now header-only, code 3 when the header is absent). These two
RPCs were left out of 312 on purpose (design D-11) and are filed here.

**Expected**

Both RPCs take the owner from the trusted `x-user-id` header only, on the NOTIFY-5 model already used
by `ListAlerts`, `GetAlert` and `RegisterPushSubscription`: a missing header returns code 3
(`x-user-id header required`) and the body `user_id` is ignored. `StreamAlerts` delivers only alerts
targeted at the caller plus untargeted alerts. `AcknowledgeAlert` updates only an alert the caller
may see, and `acknowledged_by` is the header caller.

## Reproduction Steps

1. Open `StreamAlerts` with `x-user-id: user-a` and an empty body `user_id`.
2. Emit an alert with `target_user_id = user-b`.
3. The user-a stream receives user-b's alert.
4. Call `AcknowledgeAlert{alert_id: <user-b's alert>, user_id: "anyone"}` with `x-user-id: user-a`.
5. The alert is acknowledged with `acknowledged_by = 'anyone'`.

## Root Cause Hypothesis

Pre-PLAT-11 body filters left in place. `matchesSubscriber` skips the owner check when the
subscriber `userId` is empty, and `acknowledgeAlert` was never given a header read or owner predicate.

Evidence (path:line as recorded in the report): see `docs/reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md` § Evidence.

## Affected Services

xstockstrat-notify (provider); xstockstrat-ui (consumer — `src/components/shared/AlertStream.tsx`, `src/lib/traderBff.ts`, e2e mock-backend)

## Fix Scope

- [ ] **Likely proto touch:** `packages/proto/notify/v1/notify.proto:91,99` — body `user_id` semantics change (comment / `deprecated`); breaking-ness to be settled in design
- [x] No database migrations anticipated
- [x] No config key changes anticipated
- [ ] Consumer `xstockstrat-ui` must send `x-user-id` on both calls (verify BFF already does)

(Update after investigation — remove or replace each item as needed)

## Acceptance Criteria

See `acceptance.feature` — the regression scenario(s) that must fail on the buggy behavior and pass
after the fix (Constitution **C-15**). Plus: existing tests pass; affected service(s) smoke-tested on
dev.

## Out of Scope

- Refactoring unrelated to the bug
- Performance improvements unrelated to the fix
