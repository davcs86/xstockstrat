# Defect: ListAlerts has no upper bound on limit

**Recorded**: 2026-12-25
**Severity**: SEV-2
**Impact type**: resource-exhaustion
**Environment**: dev (claude/notify-go-port-n7k2; found while porting the service to Go, feature 395)
**Affected service(s)**: xstockstrat-notify
**Config-only fix possible**: no

## Observed

Any `limit` above 0 is used as sent, up to 2,147,483,647. The UI's BFF forwards the browser's request
unchanged, so any signed-in user can ask for the whole alert history. All rows are read into memory, copied
into the response message and serialized before the first byte leaves, on the service's single database
connection. An answer over the 4 MiB gRPC message limit is then rejected by the client, after the cost was
paid. Under the homelab memory limit a few such calls at once can end in an out-of-memory kill; that
was not measured (feature 395's load run excludes it, `docs/roadmap/features/395-notify-go-port/design.md`
section "Memory measurement").

## Expected

`limit` is capped (the UI asks for pages of 50), and larger histories are read by paging.

## Reproduction

1. Store a few thousand alerts with bodies of several KiB for one user.
2. Call `ListAlerts` with `limit: 2147483647` as that user.
3. The service's resident memory rises by a multiple of the stored text; the call fails with RESOURCE_EXHAUSTED at the client.

## Evidence

`services/xstockstrat-notify/internal/service/notify.go:190`
> limit := int64(req.GetLimit())

`services/xstockstrat-notify/internal/service/notify.go:191`
> if limit <= 0 {

`services/xstockstrat-ui/src/lib/server/traderBff.ts:104`
> listAlerts: forward((req, opts) => notifyClient.listAlerts(req, opts)),

The Node.js origin (`git show 1ca6918:services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts`) behaves the same; the port keeps it on purpose (FR-10: no existing bug is fixed).

## Root cause hypothesis

Only the zero default is handled; no maximum was ever defined.

## Confidence

high
