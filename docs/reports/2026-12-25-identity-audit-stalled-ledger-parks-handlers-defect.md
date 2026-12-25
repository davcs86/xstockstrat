# Defect: A ledger that accepts and never answers holds admin replies and their handlers

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: availability
**Environment**: dev (branch claude/identity-go-port, Go service). Not reachable in effect on the Node.js service at 0db7a791, see Observed
**Affected service(s)**: xstockstrat-identity
**Config-only fix possible**: no

## Observed

The audit `AppendEvent` call has no deadline, and the six admin mutations wait for it before they reply. When
the ledger accepts the call and never answers, each caller waits until its own deadline although the change is
already stored. Handlers run detached from their caller, so the handler stays parked after the caller has left,
until the ledger answers or its connection dies.

Measured on 2026-12-25 (feature 394, step 13): 64 admin mutations against such a ledger. 64 of 64 callers
waited to their own 8-second deadline and 64 events were parked at the ledger. Resident memory did not grow
measurably from 64 parked handlers. A ledger that is down (connection refused) does not cause this: the call
fails at once. A ledger host that vanished is detected by the client keepalive after about 40 seconds.

The Node.js source had the same missing deadline, but no audit call ever left the process
(`2026-12-25-identity-audit-events-never-delivered-defect.md`), so the same run answered all 64 callers within
117 ms. **The exposure became real with the Go port.**

`LinkExternalIdentity` is not affected for its caller: it reports after replying.

## Expected

A bound on how long a best-effort audit can delay an admin's reply. This needs a decision, not only code: a
durable business rule says the audit call has no deadline (`@AC-24 @feature-294`,
`services/xstockstrat-identity/acceptance/signal-map-instrumentation.feature`).

## Reproduction

1. Point `LEDGER_ENDPOINT` at an mTLS gRPC server whose `AppendEvent` never returns.
2. Call `CreateUser` with admin scope and an 8-second deadline: DEADLINE_EXCEEDED, and the user exists.

## Evidence

- `services/xstockstrat-identity/internal/audit/audit.go` `append`: `context.WithoutCancel(ctx)`, no timeout.
- `services/xstockstrat-identity/internal/service/admin.go` `auditAdmin`: waits for the ledger.
- `docs/roadmap/features/394-identity-go-port/context.md`, step 13.

## Root cause hypothesis

The rule to leave the call without a deadline was written when it could not have an effect.

## Confidence

High: measured.
