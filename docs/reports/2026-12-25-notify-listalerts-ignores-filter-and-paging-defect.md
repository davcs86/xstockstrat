# Defect: ListAlerts ignores categories and page_token

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: wrong-data-displayed
**Environment**: dev (claude/notify-go-port-n7k2; found while porting the service to Go, feature 395)
**Affected service(s)**: xstockstrat-notify
**Config-only fix possible**: no

## Observed

`ListAlertsRequest.categories` and `page_token` are accepted and never read, and `next_page_token` is never
set. The strategy panel of the UI asks for `categories: ['strategy'], limit: 50` and filters the answer by
tag in the browser: it gets the newest 50 alerts of **any** category. Once 50 newer alerts of other
categories exist, a strategy's own alerts disappear from its panel although they are stored.

## Expected

The list holds only the requested categories, and a caller can page past the first `limit` rows; or the two fields are removed from the contract.

## Reproduction

1. Emit one alert with category `strategy` and tag `strategy_id:x`, then 50 alerts of category `system`.
2. Call `ListAlerts` with `categories: ["strategy"], limit: 50`.
3. The answer holds the 50 `system` alerts and not the `strategy` one; `next_page_token` is empty.

## Evidence

`packages/proto/notify/v1/notify.proto:110`
> string page_token = 4;

`services/xstockstrat-notify/internal/service/notify.go:190`
> limit := int64(req.GetLimit())

`services/xstockstrat-notify/internal/repository/alerts.go:108`
> batch.Queue(list+` ORDER BY a.created_at DESC LIMIT $2`, userID, limit).Query(func(rows pgx.Rows) error {

`services/xstockstrat-ui/src/lib/client/useLiveStrategies.ts:29`
> const resp = await notifyClient.listAlerts({ categories: ['strategy'], limit: 50 });

The Node.js origin (`git show 1ca6918:services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts`) behaves the same; the port keeps it on purpose (FR-10: no existing bug is fixed).

## Root cause hypothesis

The handler reads only `limit` and `unread_only`; the SQL has no category condition and no cursor.

## Confidence

high
