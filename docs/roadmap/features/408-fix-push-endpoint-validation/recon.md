# Recon: fix-push-endpoint-validation

**Created**: 2026-12-27
**From**: product-spec.md
**Tree**: main-dev@faa34eae8 ≡ origin/main-dev
**Affected services**: xstockstrat-notify

---

## Objective

Stop a caller-supplied push endpoint from reaching hosts inside the platform's network.

## Codebase Map

- **`xstockstrat-notify`** (Go)
  - Handler: `internal/service/notify.go#RegisterPushSubscription` — checks only that the three fields are not empty
  - Send: `internal/push/dispatcher.go#post` — `webpush.CheckEndpoint`, seal, `outbound.Push.Post`
  - Rule: `internal/webpush/endpoint.go#CheckEndpoint` — https and normalized text; any host and port
  - Transport: `internal/outbound/push.go#NewPush` — plain `net.Dialer`
  - Error text: `internal/outbound/errors.go#errorCode`

## Patterns to REUSE

- URL rule without an allowlist → `internal/urlrule/rule.go#CheckHTTPS` (length, whitespace, scheme, userinfo, trailing dot)
- One endpoint rule → `CheckEndpoint`, already used at send
- Failure text that names no URL → `outbound.Failure`

## Existing Business Rules (preserve / extend)

- **PRESERVE** `@AC-20 @feature-395` "Deliberate differences behave as enumerated" (`acceptance/notify-go-port.feature`) — a stored malformed
  endpoint fails its send and the row is kept
- **PRESERVE** the registration scenarios of `acceptance/pwa-notifications.feature`
- **EXTEND** both with the refusal at registration and the address check at send

## Dependencies

- Proto/RPC: none. Migration: none. Config keys: none. Inter-service edges: none. New env vars / ports: none

## Risks / Not-found

- The Node.js recording `internal/testdata/golden/main.json` step `sub-not-a-url` stores "not a url"
- Two transport tests use a loopback receiver, which the new rule refuses
- `fails.md`: no entry about push endpoints

## Recommended Scope

One step: rule, handler, dial guard and their tests.
