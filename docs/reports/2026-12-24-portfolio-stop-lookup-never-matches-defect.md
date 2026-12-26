# Defect: the portfolio stop lookup has never matched, so stop-based risk fields are always empty

**Recorded**: 2026-12-24
**Severity**: SEV-3
**Impact type**: missing-risk-data
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-portfolio
**Config-only fix possible**: no

## Observed

Portfolio learns the resting stop price of a position from fill events and keeps it in memory,
keyed by user, symbol and trading mode. On a read, risk enrichment looks the stop up with the
position's own mode.

- Before feature 390 a position read from the database carried no mode, so the lookup key never
  equalled a stored key. `stop_price`, `stop_distance_pct`, `risk_at_stop`, `exit_rule` and the
  near-stop flag have been empty on every position, on every read.
- Feature 390 sets the mode on positions. Left alone, that would have switched the lookup on for
  the first time, with a key that has no account in it: two accounts of one user and one mode
  holding the same symbol would show each other's stop.
- Feature 390 therefore keeps the lookup off on purpose (the stop store is passed as nil). The
  stop-based fields stay empty, as they always were.

## Expected

A position shows the stop that protects it: the stop of its own account, symbol and mode, and
nothing when that account has no resting stop.

## Reproduction

1. Let an auto-sized entry fill on an account so that its fill event carries a stop price.
2. Call `ListPositions` or `GetPortfolio` for that account.
3. The position's `stop_price` is 0 and `exit_rule` is empty.

## Evidence

`services/xstockstrat-portfolio/internal/service/portfolio_service.go:88`
> type stopKey struct {

`services/xstockstrat-portfolio/internal/service/portfolio_service.go:436`
> s.stops.set(stopKey{user: fill.UserID, symbol: fill.Symbol, mode: mode}, fill.StopPrice)

`services/xstockstrat-portfolio/internal/service/portfolio_service.go:801`
> if stop, ok := stops.get(stopKey{user: userID, symbol: p.Symbol, mode: p.TradingMode}); ok {

`services/xstockstrat-portfolio/internal/service/portfolio_service.go:788`
> enrichPositionRisk(p, userID, factorMap, nil)

`services/xstockstrat-portfolio/internal/repository/portfolio_repo.go:266`
> TradingMode:       storedTradingMode(modeStr),

## Root cause hypothesis

The position scan read the stored mode but never put it on the position, so the lookup key and the
stored key could not be equal. The key also lacks the account, which was harmless only because the
lookup never matched. A fix adds the account to the key (and to the fill event's stop record), then
passes the stop store again.

## Confidence

high
