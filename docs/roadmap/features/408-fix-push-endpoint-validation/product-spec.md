# Product Spec: fix-push-endpoint-validation

**Type**: bug
**Severity**: SEV-2
**Created**: 2026-12-27

---

## Problem Statement

`docs/reports/2026-12-25-notify-push-endpoint-unvalidated-defect.md`. A signed-in user can register any host and port as a push
endpoint. notify then opens a connection to it from inside the platform's network for every alert that reaches that user.

## Functional Requirements

- FR-1. `RegisterPushSubscription` answers INVALID_ARGUMENT and stores nothing unless the endpoint is a normalized `https` URL
  of at most 2048 characters whose host is a name (not an address, no trailing dot) on port 443, without credentials.
- FR-2. A push is never sent to an address that is not public, whatever the endpoint's name resolves to at that moment. The
  send fails with outcome `error` and the log line `network: address not allowed`; the endpoint is not logged.
- FR-3. A row stored before this change that breaks FR-1 is kept, and its sends fail with outcome `error`.

## Affected Services

`xstockstrat-notify`. Consumer surface: the UI's notification switch, which passes on what the browser issued; no UI change.

## Fix Scope

- [x] No proto changes
- [x] No database migrations
- [x] No config key changes

## Out of Scope

- A fixed list of push services (design.md, R-1).
- A public host that answers without end: `docs/reports/2026-12-27-notify-push-answer-unbounded-defect.md`.
