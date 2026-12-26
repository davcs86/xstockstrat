# Defect: after a restart the bracket watchdog cannot flatten an unprotected position

**Recorded**: 2026-12-24
**Severity**: SEV-2
**Impact type**: unprotected-position
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-trading
**Config-only fix possible**: no

## Observed

When a bracket's protection window expires, the watchdog closes the position at market. It can do
that only while the entry order is in memory. After a restart a filled entry order is not in memory
(boot loads working orders only), so the watchdog cannot tell what the entry bought.

Feature 390 put a stopgap in place for that case: the watchdog sends no order, halts the account,
marks the bracket row FAILED and alerts the owner once. Before the stopgap it logged one WARN per
tick and did nothing. The position is still not closed or protected automatically; a person has to
do it.

Known limits of the stopgap:

- It halts also when the position is already closed.
- If the boot load of working orders fails, every expired bracket halts its account instead of
  being flattened, including brackets whose entry order is still working.
- A live account is skipped while live trading is off, and is halted, not flattened, on the first
  tick after live trading is turned on.
- An alert lost to a notify outage is not retried. The halt and the row's fail reason remain.
- xstockstrat cannot cancel the legs of a FAILED bracket (nor, for a filled Alpaca entry, of an
  ACTIVE one). The operator cancels a stop or take-profit that still works at the broker.
- When the leg ids were never stored (the usual case for an expired Alpaca row), reconciliation can
  halt the account again within about two minutes of a resume, even if nothing was placed.
- To verify: whether the legs of an unfilled Alpaca bracket entry exist at the broker, and what
  happens to them when the entry is canceled.

The in-memory path has a second weakness the long-term fix must not copy: it sells the whole
position for the symbol, not the quantity the entry bought.

## Expected

After a restart the watchdog still protects the position on its own. It first proves the position
is unprotected (the entry is filled, and no stop for it works at the broker), then closes at most
the quantity the entry bought, and does not send a second closing order while one is working for
the same account and symbol. It halts only when that fails.

## Reproduction

1. Place an auto-sized entry on an Alpaca paper account and let it fill, with the bracket row left
   in a non-terminal, non-ACTIVE state (for example the leg activation write fails).
2. Restart xstockstrat-trading before the protection deadline passes.
3. After the deadline the account is halted with halt source `HALT_SOURCE_BRACKET_PROTECTION`, the
   owner gets one CRITICAL alert, the bracket row is FAILED, and no closing order was sent.

## Evidence

`services/xstockstrat-trading/internal/service/trading.go:3875`
> order, orderOK := s.orders[bracket.OrderID]

`services/xstockstrat-trading/internal/service/trading.go:3880`
> s.haltForLostEntryOrder(ctx, bracket, accountEntry.userID)

`services/xstockstrat-trading/internal/service/trading.go:3907`
> qty := position.Qty

`services/xstockstrat-trading/internal/repository/trading_repo.go:328`
> WHERE status IN ('new', 'partially_filled')

`services/xstockstrat-trading/internal/repository/bracket_repo.go:334`
> WHERE status IN (0, 1, 2, 4) AND protection_deadline < $1

## Root cause hypothesis

The flatten needs the entry order's symbol and owner and takes them from the in-memory order map,
which boot fills with working orders only. Nothing reads the stored order, asks the broker whether
a stop is working, or bounds the closing quantity by the entry's filled quantity.

## Confidence

high
