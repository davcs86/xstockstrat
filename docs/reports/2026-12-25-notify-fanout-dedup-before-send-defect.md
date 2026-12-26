# Defect: An alert counts as sent for deduplication before any channel accepted it

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: alert-not-delivered
**Environment**: dev (claude/notify-go-port-n7k2; found while porting the service to Go, feature 395)
**Affected service(s)**: xstockstrat-notify
**Config-only fix possible**: no

## Observed

The fan-out records an alert's content hash as seen before it calls Slack or email. When every channel then
fails, a repeat of the same alert within `fanout.dedup_window_seconds` (default 300) is dropped as a
duplicate, although nobody received the first one. Slack and SendGrid have no retry, so a producer that
re-emits after a short outage of either is suppressed. (An email queued for commsgun is retried by its worker
and is not affected.)

## Expected

An alert is a duplicate only when a channel accepted the earlier one, or each channel is deduplicated on its own success.

## Reproduction

1. Configure Slack only, and let the webhook URL answer HTTP 500.
2. Emit a WARNING alert: `fanout channel error` is logged. Let the URL answer 200.
3. Emit the same alert again within 300 s: the metric counts `deduped` and Slack receives nothing.

## Evidence

`services/xstockstrat-notify/internal/delivery/fanout.go:144`
> f.dedup[key] = now

`services/xstockstrat-notify/internal/delivery/fanout.go:150`
> f.slack.send(ctx, p, a.GetAlertId())

`services/xstockstrat-notify/internal/delivery/fanout.go:94`
> if f.seen(key, float64(f.cfg.GetInt("fanout.dedup_window_seconds", 300))*1000) {

The Node.js origin (`git show 1ca6918:services/xstockstrat-notify/src/fanout/fanout.ts`) behaves the same; the port keeps it on purpose (FR-10: no existing bug is fixed).

## Root cause hypothesis

The hash is stored in the same step that checks it, which is what keeps two concurrent repeats from both being sent; the failure path never removes it.

## Confidence

high
