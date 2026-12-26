# Defect: Once audit events are sent, a ledger that never answers will hold admin replies and their handlers

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: availability
**Environment**: dev (a build of branch claude/identity-go-port that sent audit events, commit 0635aa7). **Latent**: neither the Node.js service nor the merged Go service sends any
**Affected service(s)**: xstockstrat-identity
**Config-only fix possible**: no

## Observed

The Node.js source gives the audit `AppendEvent` call no deadline, and the six admin event types are awaited before
the reply. It has no effect today: no event is ever sent
(`2026-12-25-identity-audit-events-never-delivered-defect.md`), so nothing waits. It becomes real on the day
delivery is turned on with the same shape: when the ledger accepts the call and never answers, each caller waits
until its own deadline although the change is already stored, and the handler stays parked after the caller has left.

Measured on 2026-12-25 (feature 394, step 13) with a build that sent the events: 64 admin mutations against such a
ledger. 64 of 64 callers waited to their own 8-second deadline and 64 events were parked at the ledger. Resident
memory did not grow measurably. The Node.js service answered all 64 callers within 117 ms in the same run. A ledger
that is down (connection refused) does not cause this: the call fails at once.

`LinkExternalIdentity` is not affected for its caller: it reports after replying.

## Expected

A bound on how long a best-effort audit can delay an admin's reply. This needs a decision, not only code: a
durable business rule says the audit call has no deadline (`@AC-24 @feature-294`,
`services/xstockstrat-identity/acceptance/signal-map-instrumentation.feature`).

**Decided by the owner, 2026-12-26**: add a time limit and a log line for a stuck ledger, in the same change that turns
delivery on; see `2026-12-25-identity-audit-events-never-delivered-defect.md`.

## Reproduction

1. Build identity from commit `0635aa7` (pull request #1736) and point `LEDGER_ENDPOINT` at an mTLS gRPC server
   whose `AppendEvent` never returns.
2. Call `CreateUser` with admin scope and an 8-second deadline: DEADLINE_EXCEEDED, and the user exists.

## Evidence

- `git show 0db7a791:services/xstockstrat-identity/src/grpc/ledgerAudit.ts`: `appendEvent` without a deadline.
- `docs/roadmap/features/394-identity-go-port/context.md`, step 13.

## Root cause hypothesis

The rule to leave the call without a deadline was written when it could not have an effect.

## Confidence

High: measured on the build that sent events.
