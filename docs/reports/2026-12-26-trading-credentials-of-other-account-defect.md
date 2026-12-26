# Defect: credentials of another broker account are accepted for an account

**Recorded**: 2026-12-26
**Severity**: SEV-3
**Impact type**: wrong-account
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-trading
**Config-only fix possible**: no

## Observed

Replacing an account's credentials does not check that the new keys belong to the same broker account. With keys
of another Alpaca account, the first account's open orders are "not found" there, and a cancel then shows them
CANCELED although they still work.

## Expected

Keys of another broker account are refused for an account that already has orders.

## Reproduction

1. Place a limit order on an Alpaca account.
2. Replace the account's credentials with those of another Alpaca account.
3. Cancel the order: it reads CANCELED; in the first account it still works.

Found by reading the code; not reproduced against a broker.

## Evidence

`services/xstockstrat-trading/internal/service/trading.go` (`UpdateBrokerAccountCredentials`)
> if err := s.accountRepo.UpdateCredentials(ctx, accountID, encCreds); err != nil {

No check of the broker's own account number comes before or after it.

## Root cause hypothesis

The broker's own account number is not stored for the account, so there is nothing to compare with.

## Confidence

medium
