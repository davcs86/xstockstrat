# Product Spec: fix-link-recovered-order

**Created**: 2026-12-26

## Problem Statement

When Alpaca accepts an order and its answer is lost, xstockstrat later finds the order at Alpaca but does
not keep its broker order id. Its fills are not tracked, a cancel is marked done without reaching Alpaca,
and the account halts over an order it placed itself.

## Functional Requirements

FR-1. When reconciliation finds an Alpaca order whose placement outcome was unknown, the platform order
gets its broker order id, saved before the outcome is marked known.
FR-2. That happens before the account's orders are compared, so neither the found order nor its
position halt the account, nor, once it is
filled, its bracket legs.
FR-3. A cancel of an Alpaca order that has no broker order id yet asks Alpaca first. Found: it is linked and
the cancel is sent. Not found while the placement may still be under way, or Alpaca cannot be read: the
cancel is refused with the reason and can be repeated. Not found after that: it is canceled here, as today.
FR-4. The placement's own late answer never overwrites a link, and an accepted order that could not be
saved is recovered the same way.

## Out of Scope

- IBKR: it does not return the client order id, so a lost answer cannot be matched.
- A cancel that Alpaca answers with an error or not at all: shown CANCELED, as today (filed apart).
- Bracket legs of an entry that is not filled yet (filed apart).
- An order canceled here that Alpaca shows only later: the account halts with an alert, as today.

## Affected Services

- `xstockstrat-trading` — reconciliation and cancel

## Consumer Surface(s)

- [x] **UI** — `/trader`: no change in code; order status, fills and cancel become right, and a refused
  cancel shows the service's sentence.

## Proto Contract Changes

- [x] No proto changes required

## Config Key Changes

- [x] No new config keys

## Database Changes

- [x] No schema changes

## Acceptance Criteria

See `acceptance.feature`.
