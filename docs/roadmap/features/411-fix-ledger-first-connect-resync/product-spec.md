# Product Spec: fix-ledger-first-connect-resync

**Type**: bug
**Severity**: SEV-2
**Created**: 2026-12-27

---

## Problem Statement

`docs/reports/2026-12-25-ledger-listener-first-connect-no-resync-defect.md`. The ledger serves although its listener's first connect
failed. Events appended before the listener connects never reach a stream that is already open, and the stream is not ended, so its
client moves its resume position past them.

## Functional Requirements

- FR-1. Every successful listener connect, the first included, ends all open streams with OK.
- FR-2. A stream opened after a connect is not ended by it.
- FR-3. The first connect is still not counted or logged as a reconnect, and a failed first connect still does not fail the boot.

## Affected Services

`xstockstrat-ledger`. Consumer surface: portfolio's five consumers and analysis's one already resume from their last sequence after OK.

## Fix Scope

- [x] No proto changes
- [x] No database migrations
- [x] No config key changes

## Out of Scope

- Until the listener connects, an open stream delivers nothing new and looks live. `ledger.notify.listener_up` is 0 in that time.
