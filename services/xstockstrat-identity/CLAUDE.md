# xstockstrat-identity — CLAUDE.md

<!-- context-forge:constitution-pointer:start -->
> **Constitution:** non-obvious local invariants (JWT secret env-only not config, SHA-256-hex token storage vs base64url PKCE, reply texts as caller contracts, `aud`-bound OAuth tokens, hand-written JWT payload, handlers detached from caller cancellation, `dbtls` as the only DB-config constructor) live in [`docs/context-constitution.md`](docs/context-constitution.md); defects in [`docs/context-constitution-findings.md`](docs/context-constitution-findings.md). Inherits the root [`PLAT-*` constitution](../../docs/context-constitution.md).
<!-- context-forge:constitution-pointer:end -->

## Role

Go gRPC service for authentication and JWT management. All services validate tokens against this service. Issues short-lived access JWTs and longer-lived refresh tokens, and is the durable OAuth 2.1 state store behind the MCP agent.

## Docker Build Pattern

Go pattern — see `docs/patterns/docker-build.md` for multi-stage builder, static binary compilation (`CGO_ENABLED=0`), and distroless final images.

The image holds only the service binary: no shell, no Python. The compose healthcheck is the exec form
`["CMD", "/app/service", "healthcheck"]` (gRPC health over mTLS on `127.0.0.1:$GRPC_PORT`) in both `docker-compose.yml`
and `deploy/homelab/compose.yml`, and the service takes no `WAIT_FOR` (root PLAT-N2).

## Ports

gRPC-only on `50058` (every `IdentityService` method, see `identity.proto`, plus `grpc.health.v1.Health`; no reflection). `ListAdminUserIds` is SAN-gated to
`xstockstrat-notify` (IDENTITY-12). The four external-identity RPCs (feature 345) are SAN-gated too:
`ResolveExternalIdentity` ← `xstockstrat-ui`, `xstockstrat-agent`; `IssueSessionForUser`, `LinkExternalIdentity`,
`GetExternalIdentityLinks` ← `xstockstrat-ui` (`internal/service/external.go`).

### SSO (feature 345)

`identity` / `auth.mode` (`local` | `both` | `oidc`) is the deployment's login mode: `oidc` refuses `AuthenticateUser`
with `PERMISSION_DENIED` "password login disabled", `LinkExternalIdentity` works only in `both`, and
`ResolveExternalIdentity` / `IssueSessionForUser` refuse in `local` with FAILED_PRECONDITION "sso disabled" (feature 370). The UI's web
client is configured by the `ui/oidc.*` keys and the agent's MCP issuer by `agent/oidc.issuer`; identity reads
neither and never talks to the issuer. Identity owns the links (`identity.external_identities`): Link SSO
(`/accounts/sso`, password-confirmed) writes one, `ResolveExternalIdentity` maps `(issuer, subject)` to the user,
and `IssueSessionForUser` mints the web session. Lifecycle → `docs/runbooks/authelia-sso-cutover.md`.

### OAuth 2.1 backend (feature 049 Part B)

Identity is the durable OAuth state store + token mint behind the MCP agent's stateless OAuth 2.1
HTTP facade. `RegisterOAuthClient` (RFC 7591 DCR, https-only public client) and `GetOAuthClient`
manage `identity.oauth_clients`; `IssueAuthCode`/`ExchangeAuthCode` use `identity.oauth_auth_codes`. The OAuth access token's `aud`-binding
contract is IDENTITY-4 in `docs/context-constitution.md`. The OAuth **refresh token reuses `identity.refresh_tokens`** (rotation
on `RefreshOAuthToken` revokes the presented token and inserts a new one). TTLs reuse
`jwt.access_ttl_seconds` / `jwt.refresh_ttl_seconds` (namespace `identity`).

## Layout

| Package | Holds | Constraint |
|---|---|---|
| `cmd/server` | Boot order, the `healthcheck` subcommand | The port is bound only after the config snapshot and the database check |
| `internal/service` | The 26 RPCs, gates, server options | SQL and row types stay in `repository`; reply code and text are contracts (IDENTITY-3) |
| `internal/repository` | Pool and every SQL statement, the two claim-and-insert transactions | Takes its config from `internal/dbtls` only |
| `internal/token`, `internal/credential` | JWT mint/verify; bcrypt, SHA-256, PKCE, id generators | Byte-compatible with tokens and rows written before the Go port (IDENTITY-19) |
| `internal/caller`, `internal/wire`, `internal/audit` | Header and peer-certificate reads; proto conversions; the audit failure record | |
| `internal/dbtls` | Every database connection config (fail-closed TLS) | Byte-identical to the ledger's (IDENTITY-18) |
| `internal/config`, `internal/mtls`, `internal/telemetry` | `watchcore.go`, `mtls.go`, `shutdown.go`, `logbridge.go`, `hostlabel.go` are byte-identical to xstockstrat-portfolio's | Edit every Go service's copy or none |

## Dependencies

| Dependency | Type | Reason |
|---|---|---|
| xstockstrat-config | gRPC WatchConfig | Live config (token TTLs; the JWT secret is env-only, IDENTITY-1) |
| xstockstrat-ledger | none yet | Audit events of admin mutations and SSO links are **not delivered** (open owner decision): `internal/audit/audit.go` logs and counts each as failed, see [the report](../../docs/reports/2026-12-25-identity-audit-events-never-delivered-defect.md) |
| PostgreSQL | DB (schema: `identity`) | Users, sessions, OAuth clients + auth codes |

## Database / Migrations

- `000_schema`, `001_identity_tables` (`users`, `api_keys`, `refresh_tokens`), `002_seed_admin`.
  `002_seed_admin` seeds `admin@localhost`/`admin` in every env; production login is refused until it is
  rotated (`BlockedDefaultAdmin`; `scripts/manage-users.py reset-password`).
- `003_oauth` (feature 049 Part B) — adds `identity.oauth_clients` + `identity.oauth_auth_codes`;
  OAuth refresh tokens reuse `identity.refresh_tokens` (no new table).
- `004_refresh_token_client` (feature 051) — tags `refresh_tokens` with `client_id`/`last_used_at`
  so `ListAuthorizedApps`/`RevokeAuthorizedApp` can list and revoke per-user OAuth grants.
- `005_drop_api_keys` — drops `identity.api_keys`; the API-key RPCs were removed and nothing
  consumes API keys anymore.
- `006_user_metadata` — adds `phone`, `display_name`, `metadata` JSONB (≤ 8 KiB) and
  `metadata_updated_at` to `identity.users` for the profile-metadata RPCs.
- `007_external_identities` (feature 345) — `identity.external_identities` (SSO links): PK `(issuer, subject)`,
  `UNIQUE (issuer, user_id)`.

See `migrations/*.up.sql` for exact columns/constraints/indexes.

## Config Keys Consumed

Namespace: `identity`

| Key | Type | Default | Description |
|---|---|---|---|
| `jwt.access_ttl_seconds` | int | `900` | Access token TTL (15 min). Link SSO needs ≥ 660 (the UI's 600 s link window + 60 s refresh threshold); below that the UI refuses link start (feature 370) |
| `jwt.refresh_ttl_seconds` | int | `2592000` | Refresh token TTL (30 days) |
| `auth.mode` | string | `local` | `local` \| `both` \| `oidc` (feature 345). Read globally from the watcher snapshot at login, at Link, and on every watcher update; any other value reads `local` with WARN `auth_mode_invalid` once per value (`internal/config/config.go`). Set with `manage-users.py set-auth-mode`. |

> The JWT signing key's env-only sourcing (never config) is IDENTITY-1 in `docs/context-constitution.md`.

## Observability (feature 294-signal-map-instrumentation)

- No `loop tick ok` (no tick loops).
- Instruments: `identity.login.failures{reason}`, `identity.token.validate_failures{reason missing_token|secret_missing|expired|invalid|other}`, `identity.oauth.exchange_failures{reason}`, `identity.refresh.rejections{kind first_party|oauth}`, `identity.revoke.unverifiable` (label-free; not a forgery signal on its own — a `JWT_SECRET` rotation makes legitimate logouts of pre-rotation tokens increment it), `identity.audit.failures{event_type}` and `identity.audit.append.duration` (the six `user.*` audit types and `identity.external.linked`, else `other`), `identity.link.failures{reason}` (feature 345). `identity.login.failures` gains reason `password_login_disabled` (`oidc`).
- Load-bearing log: ERROR `ValidateToken: JWT secret missing`, once per process. No token, email or hash is ever logged or labelled.
- Logs are `slog` JSON on stdout (`time`, `level`, `msg`), bridged to OTLP when `OTEL_ENABLED=true`.

## Testing

```bash
cd services/xstockstrat-identity
GOWORK=off go test ./... -race -count=1                      # unit suites, no database
GOWORK=off golangci-lint run --modules-download-mode=mod

# Real-PostgreSQL suites (//go:build dbtest) — need a migrated TimescaleDB
IDENTITY_DB_TEST_URL='postgres://xstockstrat:devpassword@localhost:5432/xstockstrat?sslmode=disable' \
  GOWORK=off go test -tags dbtest -race -count=1 -p 1 ./internal/...
```

- With `IDENTITY_DB_TEST_URL` unset the dbtest suites **skip**; under `CI=true` they fail instead. Check the output for `SKIP`.
- **Golden transcripts** (`internal/testdata/golden/*.json`, replayed by `TestGoldenReplay_*`) hold what the Node.js
  service answered. The recording can no longer be re-made; rules for a deliberate change → IDENTITY-22.

## Environment Variables

> mTLS: requires `MTLS_CERT`/`MTLS_KEY`/`MTLS_CA_CERT` (fail-closed) — see root `CLAUDE.md` § Environment Variable Naming Convention.

```text
GRPC_PORT=50058
CONFIG_ENDPOINT=xstockstrat-config:50060
LEDGER_ENDPOINT=xstockstrat-ledger:50057   # set by the deploy files, not read: no audit event is sent
DB_POOL_MAX=2                          # anything but a plain positive integer → 2
JWT_SECRET=<secret>                    # .env — generate: openssl rand -hex 32
APPLICATION_ENV=development            # .env.local
DATABASE_CA_CERT=<PEM>                 # required unless sslmode=disable — docs/patterns/database.md; the service needs the DB to boot (SELECT 1 probe)
GOMEMLIMIT=72MiB                       # homelab only (deploy/homelab/compose.yml, paired with mem_limit: 96m; both asserted by render-assert.jq)
```

## Operations

User management (`scripts/manage-users.py` create-user / reset-password / list-users, run from a checkout with `uv run`) and the deploy-time `JWT_SECRET` wiring (`common.JWT_SECRET` in `secrets/<env>.enc.yaml`, legacy `DEV_JWT_SECRET`/`PROD_JWT_SECRET` fallback → `.do/app*.yaml`) live on-demand in this service's `docs/` folder (**`operations.md`**).
