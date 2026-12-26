# Product Spec: fix-order-intent-outcomes

**Type**: bug
**Severity**: SEV-2
**Created**: 2026-12-26

---

## Problem Statement

Trading cannot save the outcome of an order intent, and a request sent again is answered from the saved
outcome even when that is wrong. Today the first fault hides the second: repairing only the write would
make a refused order or edit, sent again, answer success without reaching the broker. The web app keeps
the same client order id for a retry, so this covers placements too.

## Functional Requirements

FR-1. The outcome of a placement, edit and cancel is saved when the broker answers.
FR-2. A request the broker refused, sent again, reaches the broker (edits: every broker; placements: Alpaca,
which refuses a repeated client order id itself). On IBKR a refused placement sent again is refused.
FR-3. An identical edit is answered from the saved result only while the order has not changed since that edit.
FR-4. A saved outcome with no saved order is answered with the current order, never an empty one.
FR-5. A broker error that does not prove a refusal is recorded as uncertain, never as refused.

## Affected Services

- `xstockstrat-trading`

## Consumer Surface(s)

- [x] **UI** — `/trader`: no code change; a retry in the order ticket or edit form now does what it says.

## Fix Scope

No proto, migration or config key change.

## Acceptance Criteria

See `acceptance.feature`.

## Out of Scope

- An edit or cancel whose broker answer timed out stays UNKNOWN until checked at the broker (unchanged).
