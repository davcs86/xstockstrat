# Recon: fix-rejected-replacement-fill

**Created**: 2026-12-27
**From**: product-spec.md
**Tree**: main-dev@10fb1ff85 ≡ origin/main-dev
**Affected services**: xstockstrat-trading

---

## Objective

Trace a rejected replacement back to the order it was to replace.

## Codebase Map

- **`xstockstrat-trading`** (Go), `internal/service/trading.go`: `ReplaceOrder` adopts the new broker id; `pollFills`, `pollFollowedCancel` and
  `reconcileFailedCancel` each read only that id; `linkReplacedOrder` follows an order forward; `applyBrokerOrderStatus` is the single
  fill path; `ignorableUnmatchedOrder` filters the reconciliation
- `internal/broker/alpaca.go#AlpacaOrder` decodes `replaced_by` but not `replaces`

## Alpaca's documentation (read 2026-12-27)

- If the original fills first, "the replacing (new) order is rejected". `replaces` is "The order ID that this order replaces", nullable.
- The status the original shows afterwards is **not stated**, and nobody has observed it on a paper account.

## Patterns to REUSE

- `linkReplacedOrder`'s guarded re-link, extracted as `followBrokerOrder`; `recordFillBeforeEnd`; the owner alert of feature 406

## Existing Business Rules (preserve / extend)

- **CHANGE** `live-paper-any-environment.feature` `@AC-157 @feature-390`: "a rejected replacement whose original filled halts the account"
- **PRESERVE** `@AC-147`, `@AC-149`..`@AC-153` (which unknown orders halt), and the rules of features 405 and 406
- **EXTEND** with `fix-rejected-replacement-fill.feature`

## Dependencies

- Proto/RPC: none. Migration: none. Config keys: none. Inter-service edges: none. New env vars / ports: none

## Risks / Not-found

- `fails.md` (2026-08-05): vendor behaviour inferred, and mocks that repeat the guess
- Feature 390 `debate.md` R-23 and D-57(c) kept the halt until a follow-up; see debate.md here, D-1

## Recommended Scope

One step in the trading service.
