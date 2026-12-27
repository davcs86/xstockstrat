# Recon: fix-ledger-first-connect-resync

**Created**: 2026-12-27
**From**: product-spec.md
**Tree**: main-dev@1b2b17691 ≡ origin/main-dev
**Affected services**: xstockstrat-ledger

---

## Objective

Make a client that subscribed before the first `LISTEN` replay what it missed.

## Codebase Map

- **`xstockstrat-ledger`** (Go)
  - `internal/notifier/notifier.go#Start` makes one connect attempt before serving and retries every 2 s
  - `internal/notifier/notifier.go#connect` broadcast the ending only when `connectedOnce` was already set
  - `internal/notifier/stream.go#Stream` turns a plain ending into OK

## Patterns to REUSE

- The ending of a reconnect (`Subscription.end(nil)`), under the lock that `Subscribe` shares

## Existing Business Rules (preserve / extend)

- **EXTEND** `@AC-8 @feature-393` "A listener reconnect ends open streams with OK" (`acceptance/ledger-go-port.feature`) to the first connect
- **PRESERVE** `@AC-18 @feature-393` "A reconnect during replay never skips the unreplayed range"

## Dependencies

- Proto/RPC: none. Migration: none. Config keys: none. Inter-service edges: none. New env vars / ports: none

## Risks / Not-found

- On a normal boot the listener connects before the port is bound, so there is no stream to end
- `fails.md`: no entry about the listener

## Recommended Scope

One step in `internal/notifier`.
