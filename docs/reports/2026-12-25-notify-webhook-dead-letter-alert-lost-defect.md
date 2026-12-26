# Defect: The alert for a dead webhook delivery is lost when it cannot be stored

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: alert-not-delivered
**Environment**: dev (claude/notify-go-port-n7k2; found while porting the service to Go, feature 395)
**Affected service(s)**: xstockstrat-notify
**Config-only fix possible**: no

## Observed

When a webhook delivery is given up, the row is first set to `dead` and then an alert is raised, once. If storing
that alert fails (database error, or the process ends between the two), nothing raises it again: the row is
terminal, and no sweep looks for dead rows without an alert. What remains is the metric and one ERROR log
line. The email outbox of the same service solves this with `escalated_at` and a sweep.

## Expected

A dead webhook delivery is announced at least once, also after a failure or a restart, as undelivered emails are.

## Reproduction

1. Let a webhook delivery reach its last attempt while `INSERT INTO notify.alerts` fails (for example, revoke INSERT on that table).
2. The row becomes `dead`; the log shows `webhook dead-letter alert failed`.
3. Restore the permission and restart the service: no alert appears.

## Evidence

`services/xstockstrat-notify/internal/delivery/webhook.go:156`
> ended, err := w.store.WebhookDead(ctx, row.ID, addAttempts, lastError)

`services/xstockstrat-notify/internal/delivery/webhook.go:169`
> slog.ErrorContext(ctx, "webhook dead-letter alert failed", "idempotencyKey", row.IdempotencyKey, "error", errorText(err))

`services/xstockstrat-notify/internal/repository/outbox.go:38`
> WHERE escalated_at IS NULL AND (state = 'undelivered' OR (state = 'rerouted' AND (reroute_reason = 'lost_config' OR fallback_sent_at IS NULL)))

The Node.js origin (`git show 1ca6918:services/xstockstrat-notify/src/fanout/webhookWorker.ts`) behaves the same; the port keeps it on purpose (FR-10: no existing bug is fixed).

## Root cause hypothesis

`notify.webhook_deliveries` has no column that records whether the alert was raised, so a sweep has nothing to select on.

## Confidence

high
