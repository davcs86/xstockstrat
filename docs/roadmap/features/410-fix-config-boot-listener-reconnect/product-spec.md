# Product Spec: fix-config-boot-listener-reconnect

**Type**: bug
**Severity**: SEV-2
**Created**: 2026-12-27

---

## Problem Statement

`docs/reports/2026-12-25-config-listener-lost-during-boot-never-reconnects-defect.md`. When the connection that carries
`LISTEN config_changed` is lost during the first load and the load succeeds, the service starts and serves without a listener until
it is restarted. Every change, the kill switch `platform.trading_state` included, then reaches subscribers up to 300 s late.

## Functional Requirements

- FR-1. A listener lost at any time after its connection was opened is replaced with the normal backoff (1 s to 30 s), followed by a
  full reload and a re-send.
- FR-2. Only the first session decides whether the boot succeeds. A replacement that fails meanwhile is retried and does not fail it.
- FR-3. A boot whose first connection, `LISTEN` or load fails still fails, and nothing keeps retrying afterwards.

## Affected Services

`xstockstrat-config`. Consumer surface: every `WatchConfig` subscriber; no client change.

## Fix Scope

- [x] No proto changes
- [x] No database migrations
- [x] No config key changes

## Out of Scope

- An alert on `config.listener_up`.
