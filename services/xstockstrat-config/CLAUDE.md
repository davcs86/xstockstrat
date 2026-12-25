# xstockstrat-config — CLAUDE.md

<!-- context-forge:constitution-pointer:start -->
> **Constitution:** non-obvious local invariants (DELTA carries the full namespace + wholesale replace, defaults from call-site not DB `default_value`, enum→scope-string maps, pg_notify env+user_id scope requirement, `feed.mu` released only at I/O, the JavaScript-exact version hash, the listener's pool connection) live in [`docs/context-constitution.md`](docs/context-constitution.md); defects (listener lost during the boot load, unbounded subscriber queue, one unparseable int row fails its namespace, unvalidated notification `environment`, migration `031` overwrite) in [`docs/context-constitution-findings.md`](docs/context-constitution-findings.md). Inherits the root [`PLAT-*` constitution](../../docs/context-constitution.md).
<!-- context-forge:constitution-pointer:end -->

## Role

Go gRPC service that is the **central configuration authority** for the entire platform. Provides a `WatchConfig` server-streaming RPC that all services subscribe to at startup. Config changes propagate live to all subscribers via the persistent gRPC stream.

## Docker Build Pattern

Go pattern — see `docs/patterns/docker-build.md` for multi-stage builder, static binary compilation (`CGO_ENABLED=0`), and distroless final images.

The image has no shell, so the compose healthcheck is the exec form `["CMD", "/app/service", "healthcheck"]` (gRPC health over mTLS on `127.0.0.1:$GRPC_PORT`) in both `docker-compose.yml` and `deploy/homelab/compose.yml`. `GOMEMLIMIT` is set only in `deploy/homelab/compose.yml`, the deployment with a container memory limit; `render-assert.jq` pins the pair.

## Ports

| Port | Protocol | Usage |
|---|---|---|
| `50060` | gRPC (HTTP/2) | Internal WatchConfig stream + all config reads/writes (`WatchConfig`, `GetConfig`, `ListKeys`, `SetConfig`, and the secret-only `GetSecret` RPC — feature 147) |

This service is **gRPC-only**. config-ui reaches it over gRPC `50060` (`services/xstockstrat-ui/src/lib/server/connectClients.ts`).

## Layout

| Package | Holds | Constraint |
|---|---|---|
| `cmd/server` | Boot order, server options, the `healthcheck` subcommand | The port is bound only after the secrets key, the TLS material, the database and the first load |
| `internal/service` | The five RPCs | I/O order and status mapping only; decisions live in `rules`, `authz`, `value` |
| `internal/feed` | Listener, job queue, snapshot cache, subscribers, the two intervals | No pgx import; CONFIG-15 |
| `internal/rules` | `SetConfig`/`GetSecret` decisions, bounds registry, cross-key order, `ListKeys` metadata | Pure; the order of the checks is part of the contract |
| `internal/authz` | Caller identity, write and secret grants | The only place a grant is declared |
| `internal/value` | Rows to snapshots, version hash, value types | CONFIG-17 |
| `internal/jsvalue` | ECMAScript number, string and JSON semantics | Change only with new Node vectors (CONFIG-17) |
| `internal/secret` | AES-256-GCM blobs | The stored blob layout is shared with existing rows |
| `internal/repository` | All SQL, the pool, the listener connection | Takes its config from `internal/dbtls` only |
| `internal/mtls`, `internal/dbtls`, `internal/telemetry` | Copies shared with the other Go services | Edit every service's copy or none |
| `migration-checks/` | `node --test` checks of the migration SQL | Run by the `config-wiring` CI job |

The `go-lint` coverage gate (40%) does not count `cmd`, `repository`, `telemetry` or `service`.

```bash
cd services/xstockstrat-config
GOWORK=off go test -race ./...                                       # unit and wire suites
CONFIG_DB_TEST_URL=<migrated database URL> GOWORK=off go test -tags dbtest -race -p 1 ./...
(cd ../.. && node --test services/xstockstrat-config/migration-checks/*.test.ts)
```

## Critical Invariants

1. **This service does NOT subscribe to itself** — it is the config source.
2. **All other services must call WatchConfig at startup** and block until they receive the initial SNAPSHOT before accepting traffic. They must pass `environment` (and, where a per-user value is needed, an optional `user_id`) in the request.
3. **Config values are scoped** environment × global/per-user (root `CLAUDE.md` § Config Governance Rules); a per-user value overrides the global value on both `GetConfig` and `WatchConfig`. The deprecated `ENVIRONMENT_DEV` maps to the `staging` scope.
4. **Config changes trigger pg_notify** → reloads namespace in memory → broadcasts DELTA to all active WatchConfig subscribers (same env scope; per-user values override the global value for a subscriber that passed a matching `user_id`). The LISTEN client issues `LISTEN` before the boot load, and all notification/reload work runs on one ordered queue (reconnect: § WatchConfig Flow).
5. **`SetConfig` is scope-gated (global → admin; per-user → owner-only); reads are not.** The write gate branches on the target's scope (`internal/rules/decision.go`, feature 074 + PR #994):
   - **Global write** (`user_id` empty): rejected `PERMISSION_DENIED` ("admin scope required") unless the propagated `x-access-scope` carries the ADMIN bit (`0x04`) **or** an internal-caller write is authorized (invariant #7).
   - **Per-user write** (`user_id` set): **self-service** — allowed only when the propagated `x-user-id` **equals** the target `user_id`, otherwise `PERMISSION_DENIED` ("per-user config is self-service…"). An ADMIN bit grants **no** override here: admins reach only globals and their own per-user rows, never another user's (operator decision, PR #994). No admin bit is required for an owner's own per-user write. Secrets **may be per-user** (feature 224, an operator override of feature 147, which allowed global secrets only): an owner may write their own `is_secret` row under the same self-service gate, and it is encrypted exactly like a global secret (the `is_secret` flag falls back to the global row's when no exact-scope row exists).

   Either branch also rejects `INVALID_ARGUMENT` when a write has no propagated identity — no `x-user-id` and no authorized `x-internal-caller`; `request.author` is ignored (feature 241). Identity is propagated, not authenticated. `GetConfig`/`ListKeys`/`WatchConfig` are deliberately **open**: every service boots by subscribing to `WatchConfig` unauthenticated, and its first message is a full namespace snapshot, so gating reads would break platform startup without hiding anything `WatchConfig` doesn't already serve.

   Reads are open but **bound** (feature 263): on `GetConfig`/`ListKeys`, a non-admin caller that propagates `x-user-id` and asks for a different non-empty body `user_id` is read at its own `x-user-id` instead (`BoundReadUserID`, `internal/authz/authz.go`) — bound, not refused. Admins and header-less callers keep the body id; an empty body id stays global. `WatchConfig` and `GetSecret` are **unbound**. A future internal reader must therefore not forward a user's `x-user-id` while asking about another user — send it header-less or admin-scoped.
6. **Secrets are encrypted at rest (feature 147)** per root `CLAUDE.md` § Config Governance Rules (AES-256-GCM `is_secret` rows, redacted at every read edge, plaintext only via `GetSecret`, `is_secret` row-authoritative on write). Service-specific: the service **fails to boot** without `CONFIG_SECRETS_ENCRYPTION_KEY`. `GetSecret` is gated by `secretGrants` (`internal/authz/authz.go`, the grant list): every grant carries a `peerSAN`, so the header alone never suffices (`SecretDenialReason`).
7. **`SetConfig` also accepts an internal-caller write, additive to the admin-scope gate** (feature
   102): a background/automated process (e.g. `xstockstrat-trading`'s reconciliation poller) may
   write a normally human-operator-gated key by propagating `x-internal-caller`
   (`headerInternalCaller`, `internal/authz/caller.go`) instead of `x-access-scope`. This is a **structurally separate**
   metadata channel — never an extension of `x-access-scope`'s human-role bitmap — checked against
   a hardcoded `internalWriteGrants` list of caller, namespace, key, allowed target values and `peerSAN`
   grants. Fails closed (an absent header, an unlisted `callerID`, or a `targetValue` outside that
   caller's allowed set are all denied) and is **direction-restricted per grant** — e.g.
   `trading-reconciliation-poller` (namespace `platform`, key `trading_state`, matched by exact
   equality) may only write `REDUCE_ONLY`/`HALTED`, never back to `ACTIVE`, so a bug or compromised caller cannot silently clear a
   human-set halt. The `trading-reconciliation-poller` grant also requires the mTLS peer certificate
   to carry DNS SAN `xstockstrat-trading` (`peerSAN`, checked by `InternalWriteGranted`
   against the verified peer certificate), so the header alone never suffices. An authorized internal-caller write
   also persists `caller_identity` (the propagated `x-internal-caller` value) on both
   `config.config_values` and `config.config_audit`; it is `NULL` whenever the internal-caller grant
   did not authorize the write, even if the header was sent (every ordinary human/admin write), so an
   investigator can `WHERE`-filter "an automated process
   wrote this" instead of grepping `reason`; with no propagated `x-user-id`, the audit `changed_by` is
   the grant `callerID` (feature 241) (see the Author-sentinel conventions
   table in `docs/patterns/config-governance.md`).

## Dependencies

| Dependency | Type | Reason |
|---|---|---|
| TimescaleDB/PostgreSQL | DB (schema: `config`) | Config store + audit log |

## WatchConfig Flow

```text
Service startup
  └── ConfigWatcher.WaitForSnapshot()
        └── gRPC WatchConfig(namespace="<service>") → streams ConfigSnapshot
              ├── Registration: the subscriber is registered pending BEFORE its snapshot read; a change
              │     broadcast meanwhile is recorded and sent as a catch-up DELTA right after the SNAPSHOT
              ├── First message: update_type=SNAPSHOT (full config dump)
              └── Subsequent messages: update_type=DELTA (carries the FULL namespace — `changed_keys` lists every key — a wholesale replace, not just changed keys)

Config change (via SetConfig RPC)
  └── existence gate (feature 091): unregistered key → NOT_FOUND unless create_key=true
        (scope rules: CONFIG-6)
  └── INSERT/UPDATE config.config_values
        └── pg_notify('config_changed', {namespace, key, environment, user_id})
              └── internal/feed receives LISTEN notification
                    └── Reloads namespace from DB
                          └── Broadcasts DELTA to all WatchConfig subscribers

LISTEN connection lost (error/end)
  └── release client with the error → reconnect with backoff (1 s → 30 s cap)
        └── LISTEN before the full load → re-broadcast DELTA to every subscribed (namespace, environment)

Every 10 s   └── re-send each subscriber's last payload (PLAT-20) and check the listener's own heartbeat (30 s deadline)
Every 300 s  └── backstop: reload everything, DELTA only to subscribers whose version changed (CONFIG-12)
```

A snapshot or broadcast failure ends that subscriber's call with `INTERNAL` (13), so the client's
reconnect path runs; a client cancel or transport error only unregisters the subscriber.

Known limitations of the LISTEN recovery (feature 258) are logged in this service's `docs/` folder (**`context-constitution-findings.md`**).

## Config Keys Managed

> `SetConfig`, `create_key` and `GetSecret` reject a key that begins with its namespace (`INVALID_ARGUMENT`);
> migration `045` adds the matching DB CHECK.

Seeds live across `migrations/*.up.sql`; the reader↔seed baseline is `scripts/config-wiring.json`.

## Observability (feature 294-signal-map-instrumentation)

- No `loop tick ok`, and the 10 s re-send logs nothing: the OTLP log bridge exports every level.
- Instruments: `config.watch.terminated{reason client_error|server_error}`, `config.listener_up`, `config.listener_reconnects`, `config.last_reload_timestamp`.
- `GetSecret` denial logs carry `reason` (`SecretDenialReason`, log-only), a truncated `callerId` and `hadPeerSan`.
- The `SetConfig` internal-caller denial log (ERROR) also carries `hadPeerSan` and a truncated `peerSan` (the peer's first DNS SAN).
- Load-bearing logs: INFO `GetSecret served` (`found`), ERROR `GetSecret DB error`, WARN `WatchConfig subscriber error`. No secret value is ever logged.

## Environment Variables

> mTLS: requires `MTLS_CERT`/`MTLS_KEY`/`MTLS_CA_CERT` (fail-closed) — see root `CLAUDE.md` § Environment Variable Naming Convention.

```text
GRPC_PORT=50060
APPLICATION_ENV=development  # telemetry resource attribute only (deployment.environment) — not a config scope
DATABASE_CA_CERT=<PEM>                 # required unless sslmode=disable — docs/patterns/database.md
CONFIG_SECRETS_ENCRYPTION_KEY=<hex, 32 bytes>  # required (feature 147) — AES-256-GCM master key for secret rows; service FAILS TO BOOT if unset. Same custody as BROKER_ACCOUNTS_ENCRYPTION_KEY
```
