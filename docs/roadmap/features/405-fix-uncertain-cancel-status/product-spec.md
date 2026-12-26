# Product Spec: fix-uncertain-cancel-status

**Created**: 2026-12-26

## Problem Statement

When the broker answers a cancel with an error or not at all, xstockstrat shows the order as CANCELED
although it may still work. It is no longer watched, a second cancel is refused, and a later fill halts the
account.

## Functional Requirements

FR-1. An order is shown CANCELED only when the broker confirmed the cancel, reports the order canceled or
does not have it, or when its account was removed here (FR-3). After any other failed cancel the order is read at the broker: a finished order
takes its real status, a working one keeps it.
FR-2. A cancel that was not confirmed can always be sent again, also when its outcome was recorded as unknown.
FR-3. An order on a registered account that xstockstrat has no connection to is not canceled here: the
cancel is refused and the order is unchanged. On an account that was removed it is canceled here, as today.
FR-4. A fill is recorded once, and is not lost: not when a cancel and the fill check read it at the same
time, and not when the order was canceled or expired after a part of it filled.

## Out of Scope

- A placement or an edit with an unknown outcome: never sent again, as today.
- An old order without an account id: its cancel fails, as today (an intent needs an account id).
- Shares filled between the last fill check and a cancel the broker confirms at once (filed apart).
- The order page hides Cancel while an outcome is unknown; the order list offers it.
- Failed cancels of bracket legs after their order was canceled.

## Affected Services

- `xstockstrat-trading` — cancel

## Consumer Surface(s)

- [x] **UI** — `/trader`: no change in code; a refused cancel shows the service's sentence.

## Proto Contract Changes

- [x] No proto changes required

## Config Key Changes

- [x] No new config keys

## Database Changes

- [x] No schema changes

## Acceptance Criteria

See `acceptance.feature`.
