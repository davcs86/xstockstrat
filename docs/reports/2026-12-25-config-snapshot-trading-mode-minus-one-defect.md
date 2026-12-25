# Defect: config snapshots carry `trading_mode = -1` where the contract says UNSPECIFIED

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: contract-mismatch
**Environment**: all
**Affected service(s)**: xstockstrat-config
**Config-only fix possible**: no

## Observed

Every `ConfigSnapshot` and every `ConfigKeyMeta` is sent with the deprecated `trading_mode` field set
to `-1`, which is not a member of the `TradingMode` enum.

## Expected

`TRADING_MODE_UNSPECIFIED` (0, so absent on the wire), as the comments on both fields say: "always
UNSPECIFIED".

## Reproduction

1. Call `GetConfig` for any namespace with a client that shows raw enum numbers.
2. `trading_mode` is `-1`.

## Evidence

`services/xstockstrat-config/internal/value/row.go#TradingModeUnset`
> const TradingModeUnset = commonv1.TradingMode(-1)

`packages/proto/config/v1/config.proto:57`, `:165`
> // deprecated (feature 147): always UNSPECIFIED

No reader of the field was found in the repository, so nothing misbehaves today; a client that
validates enum members would refuse every snapshot.

## Root cause hypothesis

The Node.js code did not set the field in the form its generated encoder expects, and the encoder turns
an unknown enum value into `-1`. The Go port reproduces the number, because clients had only ever seen
that one.

## Confidence

high
