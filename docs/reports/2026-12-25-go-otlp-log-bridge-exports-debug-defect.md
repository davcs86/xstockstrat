# Defect: Go services export DEBUG logs to Grafana Cloud although stdout filters them

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: observability
**Environment**: staging (homelab); production has the same code
**Affected service(s)**: xstockstrat-trading, xstockstrat-portfolio, xstockstrat-marketdata, xstockstrat-ledger, xstockstrat-identity
**Config-only fix possible**: no

## Observed

Each Go service writes INFO and above to stdout but sends every level to OTLP. The config watcher logs
one DEBUG line per message, and the config service re-sends every namespace each 10 seconds, so each
watched namespace ships about 8,600 "config snapshot received" lines a day.

Lines in 24 hours on staging (2026-12-25), from Loki:

| Service | That line | All lines | Share |
|---|---|---|---|
| trading (two namespaces) | 17,201 | 71,000 | 24% |
| portfolio | 8,605 | 33,153 | 26% |
| marketdata | 8,605 | 50,272 | 17% |

The Node.js ledger shipped about 100 lines a day in total. After its Go port (feature 393, live on
staging since 2026-12-25 08:48 UTC) it ships this line every 10 seconds, so about 8,700 a day. The
port's list of deliberate differences missed this; it is recorded there now as (x). Each further
service ported with the shared telemetry copy adds the same volume. Identity is the next one (feature 394, difference (v)).

## Expected

The OTLP log pipeline applies the same minimum level as stdout.

## Reproduction

1. Run any Go service with `OTEL_ENABLED=true` against the config service.
2. In Loki, query `{service_name="ledger"} |= "config snapshot received"`: one DEBUG record every 10 s.
3. The same line is absent from the container's stdout.

## Evidence

`services/xstockstrat-ledger/internal/telemetry/logbridge.go` (`WrapLogHandler`), byte-identical in the five services
> return slog.NewMultiHandler(base, otelslog.NewHandler(serviceName()))

`services/xstockstrat-ledger/internal/config/watchcore.go`, byte-identical in the five services
> c.logger().Debug("config snapshot received", "namespace", ns, "update_type", upd.GetUpdateType())

`base` is `slog.NewJSONHandler(os.Stdout, nil)`, whose default level is INFO. The otelslog handler has
no level filter. A fix belongs in the shared `logbridge.go` copies, changed together.
