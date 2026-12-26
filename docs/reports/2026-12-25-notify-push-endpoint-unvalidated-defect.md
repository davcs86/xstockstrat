# Defect: A Web Push subscription endpoint is stored without validation

**Recorded**: 2026-12-25
**Severity**: SEV-2
**Impact type**: server-side-request-forgery
**Environment**: dev (claude/notify-go-port-n7k2; found while porting the service to Go, feature 395)
**Affected service(s)**: xstockstrat-notify
**Config-only fix possible**: no

## Observed

`RegisterPushSubscription` checks only that `endpoint`, `p256dh` and `auth` are not empty. The stored endpoint is
later the target of an HTTPS POST from inside the platform's network, for every alert that reaches that user.
A signed-in user can therefore register any host and port, internal ones included, and trigger requests to it.
The request is blind (the caller sees no answer), always a POST with an encrypted body, and TLS is verified against
the system roots, so a host without a publicly trusted certificate only sees a handshake. Webhook URLs in the
same service go through an allowlist for this reason; push endpoints do not.

## Expected

The endpoint is an `https` URL on the default port whose host belongs to a known push service (or at least does not resolve to a private address); anything else is refused with INVALID_ARGUMENT.

## Reproduction

1. As a signed-in user call `RegisterPushSubscription` with `endpoint: "https://10.0.0.5:8443/x"` and any valid key pair.
2. It is accepted. Emit an alert of severity WARNING targeted at that user.
3. notify opens a TLS connection to 10.0.0.5:8443.

## Evidence

`services/xstockstrat-notify/internal/service/notify.go:233`
> if s.Endpoint == "" || s.P256dh == "" || s.Auth == "" {

`services/xstockstrat-notify/internal/service/notify.go:236`
> id, err := n.store.UpsertSubscription(ctx, owner, s, req.GetUserAgent())

`services/xstockstrat-notify/internal/outbound/push.go:33`
> DialTLSContext:     d.tls,

The Node.js origin (`git show 1ca6918:services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts`) behaves the same; the port keeps it on purpose (FR-10: no existing bug is fixed).

## Root cause hypothesis

The endpoint is treated as opaque data from the browser's push API instead of as a caller-supplied URL.

## Confidence

high
