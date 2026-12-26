# Defect: A non-numeric conviction is coerced to 0 and suppresses the alert

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: alert-not-delivered
**Environment**: dev (claude/notify-go-port-n7k2; found while porting the service to Go, feature 395)
**Affected service(s)**: xstockstrat-notify
**Config-only fix possible**: no

## Observed

`fanout.min_confidence_threshold` is documented as applying only when an alert carries a numeric `conviction`.
The value is converted with JavaScript `Number()` rules, under which an empty or blank string, `false` and an
empty list become 0 and `true` becomes 1. An alert whose `context.conviction` is `""` or `false` is therefore
read as conviction 0, falls below the default threshold 0.7, and reaches neither Slack nor email. A text such
as `"high"` is not numeric and passes, as documented. No current producer is known to send such a value.

## Expected

Only a JSON number (or, if wanted, a string that is a number) is compared with the threshold; every other value is treated as absent.

## Reproduction

1. Emit a WARNING alert with `context: {"conviction": ""}`.
2. The metric counts `gated_conviction`; no channel is called.
3. Emit it without `conviction`: the channels are called.

## Evidence

`services/xstockstrat-notify/internal/delivery/fanout.go:106`
> conviction, err := jscompat.ToNumber(raw)

`services/xstockstrat-notify/internal/delivery/fanout.go:86`
> if conviction != nil && *conviction < f.cfg.GetFloat("fanout.min_confidence_threshold", 0.7) {

`services/xstockstrat-notify/internal/jscompat/coerce.go:23`
> case *structpb.Value_BoolValue:

`services/xstockstrat-notify/CLAUDE.md:79`
> | `fanout.min_confidence_threshold` | float | `0.7` | Minimum `context.conviction` (analysis readiness ordinal) required to fan out — applied only when the alert carries a numeric `conviction`; conviction-less alerts are gated by `min_severity` alone (feature 020) |

The Node.js origin (`git show 1ca6918:services/xstockstrat-notify/src/fanout/fanout.ts`) behaves the same; the port keeps it on purpose (FR-10: no existing bug is fixed).

## Root cause hypothesis

The guard tests the result of the conversion for finiteness instead of testing the type of the input.

## Confidence

high
