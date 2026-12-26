# Product Spec: fix-fill-during-cancel

**Created**: 2026-12-26

## Problem Statement

A confirmed cancel means only that the broker received it. xstockstrat marks the order CANCELED and stops
reading it, so shares that fill before the cancel takes effect are missed and the account halts.

## Functional Requirements

FR-1. After a confirmed cancel the order reads CANCELED at once, as today, and is still read at the broker
until the broker reports its final state. Shares filled until then are recorded, and an order that filled
completely reads FILLED.
FR-2. This also holds when the trading service restarts in between.
FR-3. An order that ended canceled as expected is read no longer, and its cancel is told once.
FR-4. The owner gets a critical alert when shares of an auto-sized entry fill after its cancel, because its
stop may be gone, and when an order still works more than a minute after its confirmed cancel.
FR-5. These reads are bounded: open orders first, at most 5 canceled orders per account and check, and for at
most 4 days (IBKR 10 minutes).

## Out of Scope

- Placing a new stop for shares that filled during a cancel: the owner is alerted (FR-4).
- An IBKR order that IBKR no longer lists: how it ended stays unknown, and a missed fill halts the account.
- An order canceled at the broker's own site: the fill check already reads it.

## Affected Services

- `xstockstrat-trading` — cancel, fill check, start-up

## Consumer Surface(s)

- [x] **UI** — `/trader`: no change in code; a canceled order can change to filled or show filled shares
  within seconds.

## Proto Contract Changes

- [x] No proto changes required

## Config Key Changes

- [x] No new config keys

## Database Changes

- [x] No schema changes

## Acceptance Criteria

See `acceptance.feature`.
