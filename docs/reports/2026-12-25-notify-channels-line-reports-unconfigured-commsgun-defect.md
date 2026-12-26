# Defect: The startup line lists commsgun as enabled when it is not configured

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: misleading-diagnostics
**Environment**: dev (claude/notify-go-port-n7k2; found while porting the service to Go, feature 395)
**Affected service(s)**: xstockstrat-notify
**Config-only fix possible**: no

## Observed

With `notify.fanout.email_provider = commsgun`, the startup line `delivery channels` lists `commsgun` under
`enabled` whatever else is set. When the enqueue URL, the app id, the recipient or the app key is missing, no
email can be sent (dispatch counts `unconfigured`, or the queued row fails), yet the line an operator reads
to check the channels says the opposite. In `auto` mode the line is correct.

## Expected

`commsgun` is listed as enabled only when its three settings and its app key are present, in every mode.

## Reproduction

1. Set `notify.fanout.email_provider` to `commsgun` and leave `commsgun.enqueue_url` empty.
2. Start notify: the line reads `enabled=...commsgun`.
3. Emit a WARNING alert: no email is sent or queued; the metric counts `commsgun`/`unconfigured`.

## Evidence

`services/xstockstrat-notify/internal/delivery/channels.go:19`
> {"commsgun", f.commsgun.Route() == email.RouteAttempt},

`services/xstockstrat-notify/internal/email/provider.go:87`
> case mode == ModeCommsgun:

The Node.js origin (`git show 1ca6918:services/xstockstrat-notify/src/fanout/deliveryChannels.ts`) behaves the same; the port keeps it on purpose (FR-10: no existing bug is fixed).

## Root cause hypothesis

The line reuses the worker's route, and the pinned mode always routes to an attempt so that a failing row ends with an alert; that is a routing decision, not a statement about configuration.

## Confidence

high
