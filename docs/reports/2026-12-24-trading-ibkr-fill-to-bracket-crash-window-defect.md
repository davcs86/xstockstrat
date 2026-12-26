# Defect: a crash between a stored IBKR fill and its bracket row leaves the position unprotected and unreported

**Recorded**: 2026-12-24
**Severity**: SEV-3
**Impact type**: latent-unprotected-position
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-trading
**Config-only fix possible**: no

## Observed

For an IBKR entry the stop and take-profit are sent after the fill is seen. The fill poll first
stores the order as filled, and only then creates the bracket row and sends the two legs. If the
service stops between those two writes:

- the order is stored as FILLED, so boot does not load it again and the fill poll never revisits it;
- no bracket row exists, so the protection watchdog has nothing to expire;
- no stop and no take-profit exist at the broker.

The position stays open without protection, and nothing halts the account or alerts the owner.

This is latent today: IBKR fills are not recognised by the fill poll (trading findings, row 36), so
IBKR automatic brackets do not open at all. It becomes real when that is fixed. The level above is
the design's final list for feature 390; an earlier design round had proposed one level higher.

On Alpaca the stop and take-profit are attached to the entry order itself, so the same crash leaves
the position protected at the broker.

## Expected

A filled auto-sized entry is never left without either a bracket row the watchdog can act on or an
alert. The intent to protect the entry is stored no later than the fill is, so a restart finds it.

## Reproduction

1. With IBKR fills recognised, place an auto-sized entry on an IBKR account.
2. Stop xstockstrat-trading after the fill poll stored the fill and before the bracket row is
   written.
3. Start it again. The order is FILLED, `trading.order_brackets` has no row for it, the broker has
   no stop for the position, and no alert was sent.

## Evidence

`services/xstockstrat-trading/internal/service/trading.go:2537`
> if err := s.repo.UpsertOrder(ctx, order); err != nil {

`services/xstockstrat-trading/internal/service/trading.go:2562`
> s.maybeSubmitBracket(context.WithoutCancel(ctx), order, entry, brokerOrder, order.StopPrice, order.FilledAvgPrice,

`services/xstockstrat-trading/internal/service/trading.go:4573`
> if err := s.bracketRepo.CreateBracket(ctx, rec); err != nil {

`services/xstockstrat-trading/internal/service/trading.go:4592`
> resp, err := accountEntry.client.SubmitBracketLegs(ctx, order.BrokerOrderId, order.ClientOrderId, broker.BracketLegsRequest{

`services/xstockstrat-trading/internal/repository/trading_repo.go:328`
> WHERE status IN ('new', 'partially_filled')

## Root cause hypothesis

The fill and the bracket row are two separate writes with a broker call after them, and nothing at
boot looks for a filled auto-sized entry that has no bracket row.

## Confidence

high
