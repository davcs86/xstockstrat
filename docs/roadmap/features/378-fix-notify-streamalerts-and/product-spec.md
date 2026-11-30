# Product Spec: fix-notify-streamalerts-and

**Type**: bug
**GitHub Issue**: n/a (Issues disabled) — defect report `docs/reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-30

---

## Problem Statement

**Who is affected**

- **Traders** (any signed-in `/trader` user): alerts targeted at them (`trade`, `risk`, `indicator`
  categories) can be read live by any other caller of `StreamAlerts` — cross-user alert disclosure.
- **Operators / auditors**: `acknowledged_by` on `notify.alerts` is caller-asserted, so the
  acknowledgement record cannot be trusted, and any caller can silently acknowledge (hide) another
  user's alert.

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

## Functional Requirements

- **FR-1** — `StreamAlerts` resolves the subscriber from the `x-user-id` metadata header only. The
  stream delivers an alert only when its `target_user_id` equals the header caller or is empty
  (untargeted). The body `user_id` is ignored: an empty or foreign body value neither widens nor
  narrows delivery.
- **FR-2** — `StreamAlerts` with a missing or empty `x-user-id` header fails with gRPC code 3
  (`INVALID_ARGUMENT`), message `x-user-id header required`, and registers no subscriber.
- **FR-3** — `AcknowledgeAlert` resolves the caller from the `x-user-id` header only and updates an
  alert only when it is visible to that caller (`target_user_id` equals the caller or is empty) —
  the same visibility predicate as `GetAlert`. A missing, not-visible or malformed `alert_id` returns
  gRPC code 5 (`NOT_FOUND`) and changes no row, so the RPC is not an existence oracle for other
  users' alerts.
- **FR-4** — `AcknowledgeAlert` writes `acknowledged_by` from the `x-user-id` header caller; the body
  `user_id` is ignored.
- **FR-5** — `AcknowledgeAlert` with a missing or empty `x-user-id` header fails with gRPC code 3,
  message `x-user-id header required`, and changes no row.
- **FR-6** — The body `user_id` fields stay on the wire (`StreamAlertsRequest.user_id` = field 1,
  `AcknowledgeAlertRequest.user_id` = field 2) and are marked `[deprecated = true]` with an "ignored;
  owner from the x-user-id header" comment — the feature-312 `ListAlertsRequest.user_id` pattern
  (`notify.proto:107`). The stale `// filter by user; empty = all` comment is replaced.

## Consumer Surface(s)

- **`/trader` (xstockstrat-ui)** — the alert stream (`src/components/shared/AlertStream.tsx` →
  BFF `src/lib/traderBff.ts` `streamAlerts`). Verified on `main-dev`: the BFF already calls
  `requireSession` and forwards `backendHeaders(claims, ctx)` (which carries `x-user-id`), so the
  signed-in trader's stream keeps working with no UI change; the only user-visible effect is that
  another user's targeted alerts no longer appear. Whether the e2e mock-backend `StreamAlerts`
  handler (`services/xstockstrat-ui/e2e/mock-backend.ts`) must mirror the header-only filter is an
  open question settled at `/sdd-design` (recon) and recorded in `design.md`.
- **`AcknowledgeAlert`** — no consumer surface. `grep` over `services/` (excluding generated stubs)
  finds no UI BFF route and no agent MCP tool calling it; the fix is provider-side only.
- **Agent MCP tools** — none; no agent tool calls `StreamAlerts` or `AcknowledgeAlert`.

## Affected Services

xstockstrat-notify (provider); xstockstrat-ui (consumer — `src/components/shared/AlertStream.tsx`, `src/lib/traderBff.ts`, e2e mock-backend)

## Fix Scope

- [x] **Proto touch (additive, non-breaking):** `packages/proto/notify/v1/notify.proto:91,99` — add
  `[deprecated = true]` and an "ignored" comment to the two body `user_id` fields (FR-6). No field is
  removed, renumbered or retyped, so `buf breaking` passes and the breaking-proto approval gate
  (2 owners + platform lead, root `CLAUDE.md` § Approval Flow) is **not** triggered. Precedent:
  feature 312 deprecated `ListAlertsRequest.user_id` the same way. Requires `./scripts/buf-gen.sh`
  and the `proto-freshness` gate. If design instead chooses to remove a field, that is breaking and
  the gate applies.
- [x] No database migrations anticipated
- [x] No config key changes anticipated
- [x] Consumer `xstockstrat-ui` already sends `x-user-id` on `StreamAlerts` via the BFF
  (`traderBff.ts` `backendHeaders`); no UI caller of `AcknowledgeAlert` exists

## Acceptance Criteria

See `acceptance.feature` (`@AC-1`…`@AC-6`, each tagged with the FR it covers) — the regression scenario(s) that must fail on the buggy behavior and pass
after the fix (Constitution **C-15**). Plus: existing tests pass; affected service(s) smoke-tested on
dev.

## Out of Scope

- No change to `ListAlerts`, `GetAlert`, `MarkAlertRead`, `RegisterPushSubscription` or
  `UnregisterPushSubscription` (already header-owned or out of this defect).
- No removal of the body `user_id` fields — deprecation only (FR-6).
- No change to untargeted (broadcast) alert semantics: untargeted alerts still reach every
  subscriber, and `acknowledged` stays a single per-alert flag (not per-user).
- No change to `StreamAlerts` category / severity / `include_acknowledged` filters.
- No new UI for acknowledging alerts and no new agent tool.
