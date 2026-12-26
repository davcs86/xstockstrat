# Input: `docker compose config --format json`; output: failed-check labels ([] passes).
# Values are projected away first, so no secret can reach the output or a jq error.
def want: {production: {appenv: "production", db: "xstockstrat-production", user: "xstockstrat_production"},
           staging: {appenv: "staging", db: "xstockstrat-staging", user: "xstockstrat_staging"}} | .[$target];
def pooled: ["xstockstrat-marketdata","xstockstrat-portfolio","xstockstrat-indicators",
  "xstockstrat-ingest","xstockstrat-trading","xstockstrat-analysis"];
def direct: ["db-migrator","xstockstrat-config","xstockstrat-ledger","xstockstrat-identity",
  "xstockstrat-notify","xstockstrat-ui"];
def dsn: if type == "string" then (capture("^postgresql://(?<user>[^:@/]+):[^@]*@(?<tail>[^@]+)$") // null) else null end;
# A failed migration fails --wait only for services that (transitively) depend on db-migrator.
def reach($s; $k; $seen): if $k == "db-migrator" then true elif ($seen | index([$k])) then false
  else any($s[$k].deps[]?; reach($s; .; $seen + [$k])) end;
def pem: type == "string" and startswith("-----BEGIN");
def authz: type == "string" and startswith("Authorization=");
def project: (if type == "object" and (.services | type) == "object" then .services else {} end) | with_entries(.value |= {
  image: ((.image | type == "string") and (.image | test("@sha256:[0-9a-f]{64}$"))),
  bv: (has("build") or ((.volumes // []) | length > 0)),
  hc: (.healthcheck.test != null),
  deps: ((.depends_on // {}) | keys),
  ports: [(.ports // [])[] | (.published | tostring)],
  mem: (.mem_limit | tostring),
  swap: (.memswap_limit | tostring),
  env: ((.environment // {}) | {APPLICATION_ENV, LIVE_TRADING_ENABLED, OTEL_ENABLED, HOST_PROVIDER, HOSTNAME, DB_PGBOUNCER, AGENT_ENDPOINT, IDENTITY_ENDPOINT, GRPC_PORT, GOMEMLIMIT, pool: .DB_POOL_MAX,
        otlp: ((.OTEL_EXPORTER_OTLP_ENDPOINT | type == "string" and length > 0) and (.OTEL_EXPORTER_OTLP_HEADERS | authz)),
        legacy_mode: has("TRADING_MODE"),  # reported below: no service carries it
        db: (.DATABASE_URL | dsn), mtls: ((.MTLS_CERT | pem) and (.MTLS_KEY | pem)), dbca: (.DATABASE_CA_CERT | pem)})
});
project as $s | want as $w | ($s | keys - ["db-migrator"]) as $apps | [
  (if $w == null then "target" else empty end),
  (if ($host | test("^[a-z0-9.-]+$")) | not then "db-host" else empty end),
  (if ($s | has("db-migrator")) | not then "services" else empty end),
  # Every app must be classified, so a new service cannot skip the DB-route checks.
  (($apps - pooled - direct - ["xstockstrat-agent"])[] | "unclassified:\(.)"),
  ($apps[] | select(reach($s; .; []) | not) | "depends-migrator:\(.)"),
  ($s | to_entries[] | .key as $k | .value |
    (if .image | not then "image:\($k)" else empty end),
    (if .bv then "build-or-volumes:\($k)" else empty end),
    (if $k != "db-migrator" and (.hc | not) then "healthcheck:\($k)" else empty end)),
  ($apps[] as $k | ($s[$k].env // {}) |
    (if .APPLICATION_ENV != $w.appenv then "application-env:\($k)" else empty end),
    (if .OTEL_ENABLED != "true" or .otlp != true then "otel:\($k)" else empty end),
    (if .HOST_PROVIDER != "homelab" then "host-provider:\($k)" else empty end),
    (if .mtls != true then "mtls:\($k)" else empty end)),
  # The live switch reaches trading only, as exactly "true" or "false"; no service carries TRADING_MODE.
  ($s | to_entries[] | .key as $k | (.value.env // {}) |
    (if (if $k == "xstockstrat-trading" then (.LIVE_TRADING_ENABLED | IN("true", "false") | not) else .LIVE_TRADING_ENABLED != null end)
     then "live-trading:\($k)" else empty end),
    (if .legacy_mode then "legacy-trading-mode:\($k)" else empty end)),
  (pooled[] as $k | ($s[$k].env // {}) | if .db != {user: $w.user, tail: "\($host):6432/\($w.db)?sslmode=require"} or .DB_PGBOUNCER != "true" then "pooled:\($k)" else empty end),
  (direct[] as $k | ($s[$k].env // {}) | if .db != {user: $w.user, tail: "\($host):5432/\($w.db)?sslmode=require"} or .DB_PGBOUNCER != null then "direct:\($k)" else empty end),
  (direct[] | select(. != "db-migrator") as $k | if ($s[$k].env.dbca // false) != true then "db-ca:\($k)" else empty end),
  # 7 explicit direct slots + ledger's LISTEN connection = the 8 homelab-edge sizes each role for (a floor, not a cap).
  (if ([direct[] | select(. != "db-migrator") as $k | ($s[$k].env.pool | tonumber?) // 99] | add // 99) > 7 then "pool-budget" else empty end),
  (pooled[] as $k | if $s[$k].env.pool != null then "pool-budget:\($k)" else empty end),
  (if ($s["xstockstrat-indicators"].mem != "805306368" or $s["xstockstrat-indicators"].swap != "805306368")
   then "mem-limit:xstockstrat-indicators" else empty end),
  (if ($s["xstockstrat-ledger"].mem != "134217728" or $s["xstockstrat-ledger"].env.GOMEMLIMIT != "96MiB")
   then "mem-limit:xstockstrat-ledger" else empty end),
  (if ($s["xstockstrat-identity"].mem != "100663296" or $s["xstockstrat-identity"].env.GOMEMLIMIT != "72MiB")
   then "mem-limit:xstockstrat-identity" else empty end),
  (if ($s["xstockstrat-ingest"].mem != "100663296" or $s["xstockstrat-ingest"].env.GOMEMLIMIT != "72MiB")
   then "mem-limit:xstockstrat-ingest" else empty end),
  (if ($s["xstockstrat-notify"].mem != "167772160" or $s["xstockstrat-notify"].env.GOMEMLIMIT != "128MiB")
   then "mem-limit:xstockstrat-notify" else empty end),
  (if ($s["xstockstrat-config"].mem != "100663296" or $s["xstockstrat-config"].env.GOMEMLIMIT != "72MiB")
   then "mem-limit:xstockstrat-config" else empty end),
  # Without it notify boots healthy but sends no Web Push for an alert that names no user.
  (if $s["xstockstrat-notify"].env.IDENTITY_ENDPOINT != "xstockstrat-identity:50058" then "notify-identity" else empty end),
  # Every app is capped and the caps total <= 3 GiB (4 GiB VM less ~0.9 GiB of host daemons; no swap).
  ($apps[] | select(($s[.].mem | tonumber? // 0) <= 0) | "mem-limit:\(.)"),
  (if ([$apps[] | $s[.].mem | tonumber? // 0] | add // 0) > 3221225472 then "mem-budget" else empty end),
  (if $s["xstockstrat-agent"].env.db != null then "agent-db" else empty end),
  (if $s["xstockstrat-ui"].env.HOSTNAME != "0.0.0.0" then "ui-hostname" else empty end),
  # The UI reads the tool catalog on the agent's internal gRPC port: its endpoint must name that port.
  ($s["xstockstrat-agent"].env.GRPC_PORT as $p | if ($p | type) != "string" or ($p | length) == 0 or $s["xstockstrat-ui"].env.AGENT_ENDPOINT != "xstockstrat-agent:\($p)" then "agent-endpoint" else empty end),
  (if ([$s | to_entries[] | select(.value.ports | length > 0) | "\(.key)=\(.value.ports | join(","))"] | sort) != ["xstockstrat-agent=9000","xstockstrat-ui=3000"] then "ports" else empty end)
]
