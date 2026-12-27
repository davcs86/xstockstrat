# Recon: fix-bracket-legs-unknown

**Created**: 2026-12-27
**From**: product-spec.md
**Tree**: main-dev with feature 413
**Affected services**: xstockstrat-trading

---

## Objective

Let reconciliation see which entry a listed leg belongs to.

## Codebase Map

- **`xstockstrat-trading`** (Go)
- `internal/service/trading.go`: `maybeSubmitBracket` creates the bracket row at the first fill; `reconcileTick` asks `KnownBrokerOrderIDs` about
  every order it does not hold in memory and halts after the grace period
- `internal/broker/alpaca.go`: `GetOrder` and `ListOrders` did not ask for nested legs

## Alpaca's documentation (read 2026-12-27)

- "Each order of the group is reported as an independent order in GET /v2/orders endpoint."
- With `nested=true` the legs are rolled up under `legs` of the entry, one level deep, in the list and in the read by id.
- "The second and third orders won't be active until the first order is completely filled."
- **Not stated**: whether the list limit of 500 counts legs.

## Patterns to REUSE

- The database check of unmatched orders, `KnownBrokerOrderIDs`

## Existing Business Rules (preserve / extend)

- **PRESERVE** `live-paper-any-environment.feature` `@AC-147`, `@AC-149`..`@AC-153` and `@AC-157` (which unknown orders halt), and the leg rules of
  `alpaca-adaptive-rate-limit.feature`
- **EXTEND** with `fix-bracket-legs-unknown.feature`

## Dependencies

- Proto/RPC: none. Migration: none. Config keys: none. Inter-service edges: none. New env vars / ports: none

## Risks / Not-found

- `fails.md` (2026-08-05): vendor behaviour inferred, and mocks that repeat the guess

## Recommended Scope

One step in the trading service.
