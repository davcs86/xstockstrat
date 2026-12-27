# Recon: fix-config-boot-listener-reconnect

**Created**: 2026-12-27
**From**: product-spec.md
**Tree**: main-dev@faa34eae8 ≡ origin/main-dev
**Affected services**: xstockstrat-config

---

## Objective

Replace a listener that is lost while the first load runs.

## Codebase Map

- **`xstockstrat-config`** (Go)
  - Boot: `internal/feed/feed.go#Start` waits for the first outcome on `boot`
  - Listener: `internal/feed/listener.go#runListener` (one session after another), `#listen` (one session), `#reload` (the load that follows each LISTEN)
  - Reconnect: `#schedule`, armed by `#drop`; it did nothing before the first successful load (`connectedOnce`)
  - Jobs run on one ordered queue, so the first load always ends before a replacement's reload

## Patterns to REUSE

- The existing backoff, reload and re-send of a reconnect; no second mechanism
- `config.listener_reconnects`, counted by the reload that follows a reconnect

## Existing Business Rules (preserve / extend)

- **PRESERVE** `@AC-9 @feature-396` "A lost listener reconnects and resyncs every subscriber" (`acceptance/config-go-port.feature`)
- **PRESERVE** the boot refusals of the same suite
- **EXTEND** `@AC-9` to the boot: `fix-config-boot-listener-reconnect.feature`

## Dependencies

- Proto/RPC: none. Migration: none. Config keys: none. Inter-service edges: none. New env vars / ports: none

## Risks / Not-found

- The listener and the reload share the pool of 2 (CONFIG-16): the replacement waits for a slot while the first load runs, which is not a
  deadlock because the lost session has released its own
- `fails.md`: no entry about listeners

## Recommended Scope

One step in `internal/feed`.
