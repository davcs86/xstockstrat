# Product Spec: broker-account-adoption-baseline

**Created**: 2026-12-24

---

## Problem Statement

Feature 390 (`live-paper-any-environment`) made it possible to register a live broker account that
already has order history and positions, but only with stopgaps: an Alpaca-only time rule for old
orders, no handling of old orders that are still working, no IBKR coverage, two kinds of order edit
refused, and a loud account halt when an edit's outcome cannot be followed. The owner of such an
account has to cancel everything at the broker first and work around the refusals by hand.

## User Story

As the owner of a broker account that already has history, I want xstockstrat to take the account
over completely, so that it does not halt for things that existed before registration and does not
lose track of an edited order.

## Functional Requirements

FR-1. When an Alpaca or IBKR account is registered, xstockstrat stores a starting point for it: every
order the broker lists at that moment and every position it holds. Reconciliation treats an order in
the starting point as known. The Alpaca time rule of feature 390 stays as the fallback for orders the
starting point does not hold (for example beyond the broker's list window).

FR-2. An IBKR account with orders placed outside xstockstrat before registration does not halt for
those orders.

FR-3. An order from before the registration that is still working does not halt the account. It is
listed in xstockstrat as an order of that account and can be cancelled there.

FR-4. Until the account's first position sync has succeeded, the position check does not halt it.

FR-5. For a symbol held at registration, the position check accepts the starting quantity plus
xstockstrat's own fills, so a lagging portfolio projection does not halt the account.

FR-6. An order edit whose outcome xstockstrat could not see is resolved from the broker's own record
without a halt: an edit that timed out but was applied, and a replacement the broker rejected because
the original filled first (the original's fill is recorded on the order).

FR-7. A repeated edit — the same change asked for again later, or retried after the broker rejected
it — either reaches the broker or tells the caller that nothing was sent. It is never answered as a
success from a stored result.

FR-8. Editing a partly filled Alpaca order and an unfilled auto-sized Alpaca entry order is allowed
again, once the behaviour of Alpaca for both has been observed on a paper account and recorded. Until
that record exists this requirement is not started.

FR-9. A protective bracket opens only for an order that was auto-sized. A market or limit order that
merely carries a stop price opens none, on either broker.

## Out of Scope

- The automatic emergency flatten of an expired bracket after a restart (defect report
  `docs/reports/2026-12-24-bracket-watchdog-restart-no-flatten-defect.md`, filed by feature 390): its
  own fix.
- Recognising IBKR parent fills (trading finding row 36). FR-9 must be safe both before and after
  that is fixed, but does not fix it.
- Stops for positions taken over at registration: the owner places them.
- Changing an account's mode, the live-trading switch, the trading permission: unchanged from
  feature 390.

## Affected Services

Exact service names from CLAUDE.md Service Registry:
- `xstockstrat-trading` — registration, reconciliation, the fill poller, `ReplaceOrder`,
  `CancelOrder`, order intents, bracket creation; owns the new starting-point data.
- `xstockstrat-portfolio` — only if FR-3's adopted orders or FR-5 need a projection change; recon
  decides.
- `xstockstrat-ui` — `/trader` order list and edit sheet.

## Consumer Surface(s)

_Constitution **C-14**._

- [x] **UI** — `xstockstrat-ui` segment `/trader`: the orders list shows orders adopted at
  registration (FR-3) and lets the owner cancel them; the edit sheet no longer shows the two refusals
  of feature 390 (FR-8); a repeated edit that was not sent says so (FR-7).
- [ ] **Agent** — no tool change expected; recon confirms.
- [ ] **None**

## Proto Contract Changes

- To be decided in design. Likely none or additive only: an adopted order may need a marker on
  `trading.v1.Order`; FR-7 may need a distinct error detail.

## Config Key Changes

- [x] No new config keys

## Database Changes

- `xstockstrat-trading`: a new migration for the registration starting point (orders and positions
  per account) and for a persisted "auto-sized" marker on orders (FR-9). Exact shape in design.

## Feature Workflow Notes

Branch to create: `feature/broker-account-adoption-baseline` (branch from `main-dev`)
Approval gates required (per docs/runbooks/feature-workflow.md):
- [x] 1 service owner approval (non-breaking proto or config change)
- [ ] 2 service owners + platform lead (breaking proto change)
- [x] DBA review + service owner (schema migration)

Preconditions: feature 390 launched; its paper-account observations recorded in its `context.md`
(broker order ids after an edit, the answer to cancelling a replaced order, `filled_qty` on a
replacement, leg ids after editing a bracket entry).

## Acceptance Criteria

See `acceptance.feature` (scenarios `@AC-*`) — the single source of acceptance truth (Constitution
**C-15**). Each `FR-N` above is covered by ≥1 tagged scenario there.

## Open Questions

- [ ] FR-3: are pre-registration working orders adopted as full xstockstrat orders (with fills and
  P&L), or only listed and cancellable? Decide in design.
- [ ] FR-7 changes the identical-replay rule `@AC-3 @feature-349` (durable, C-16): needs the owner's
  sign-off in design.
- [ ] FR-8 depends on observations that do not exist yet; if Alpaca's behaviour turns out unsafe, the
  refusals stay and FR-8 is dropped.
- [ ] Known trap (ledger `fails.md` 2026-08-05 and 2026-12-24): do not encode a guessed broker
  behaviour in code and mocks; walk every operator instruction through the code in round 1 of design.
- [ ] Defect reports this feature is expected to close (filed by feature 390's steps): the repeated
  edit answered from the stored result, the rejected replacement that loses the original fill, the
  stray stop price that opens a bracket.
