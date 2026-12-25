# Product Spec: identity-go-port

**Created**: 2026-12-25

---

## Problem Statement

The homelab stack runs twelve containers inside a CI-enforced 3072 MiB budget on a 4 GiB VM
(`deploy/homelab/compose.yml`). Each Node.js backend holds a 160 MiB limit; `xstockstrat-identity`
idles at ~78 MiB resident (measured, telemetry on) against ~30 MiB and a 96 MiB limit for the Go
services. Identity needs nothing Node-specific, so its footprint is runtime overhead.

## User Story

As the platform operator, I want `xstockstrat-identity` reimplemented in Go with behavior identical
to the Node.js implementation, so that its memory footprint and homelab memory limit drop without
any caller, issued token or stored row changing (the operator-visible changes are FR-12(n) and
FR-12(u)).

## Functional Requirements

FR-1. The Go service serves the unchanged `xstockstrat.identity.v1.IdentityService` contract on gRPC
port 50058 — all 26 RPCs — with the same status codes, status messages, defaults, field presence,
check order and SQL effects as the Node service. Status codes are part of the contract
(3/5/6/7/9/13/16) and so are the external-identity refusal strings the UI and agent match on.

FR-2. Tokens stay wire-compatible in both directions. Access tokens are HS256 JWTs with header
`{"alg":"HS256","typ":"JWT"}`, claims in the order `user_id, email, roles, issued_at, expires_at[, aud],
iat, exp`, signed with `JWT_SECRET` (raw UTF-8 bytes, env-only, read per call); `aud` is absent on
first-party tokens and present (possibly `""`) on OAuth tokens. Verification pins HS256, has no
leeway, treats `now >= exp` as expired, honours `nbf`, accepts a missing `exp`. A token minted by
either implementation validates on the other, in the UI (`jose`) and in the agent. `RevokeToken`
ignores expiry, never the signature, and answers `success: true` for an unverifiable token.

FR-3. Password hashes stay interoperable with existing rows and `scripts/manage-users.py`: bcrypt
cost 10, `$2b$` prefix, input truncated at 72 bytes; a hash written by Node, Python bcrypt or Go
verifies in all three. Production refuses the committed seed-admin hash (exact string compare).

FR-4. Secrets at rest keep their formats: refresh tokens are UUIDv4 stored as SHA-256 hex; auth
codes are 32 random bytes hex, stored as SHA-256 hex with a 60 s TTL; OAuth client ids are
`oauthc_` + 16 random bytes hex; PKCE is unpadded `base64url(sha256(verifier))`.

FR-5. Single-use semantics hold under concurrency: refresh rotation and auth-code redemption each
run a conditional claim plus the successor insert in one transaction on one connection, so exactly
one of N concurrent presenters wins and a failed insert consumes nothing. The last-admin guard on
`SetUserRoles`/`SetUserActive` stays a single atomic UPDATE.

FR-6. Authorization is unchanged: the admin gate (ADMIN bit `0x04` of `x-access-scope`, parsed as
Node's `parseInt` does) runs before validation on all eight admin RPCs, reads included; the self
metadata RPCs take the user from `x-user-id`; `ListAuthorizedApps`/`RevokeAuthorizedApp` take it
from the body; `ListAdminUserIds` and the four external-identity RPCs authorize by exact mTLS peer
DNS SAN only, before any header or database access.

FR-7. Outbound behavior is unchanged: one `WatchConfig` subscription for namespace `identity`
(`jwt.access_ttl_seconds`, `jwt.refresh_ttl_seconds`, `auth.mode`, each read per use); best-effort
ledger `AppendEvent` audit for the five mutating admin RPCs — six event types — (awaited before the reply) and for
`LinkExternalIdentity` (sent after the reply), forwarding `x-user-id`/`x-access-scope`/`x-trace-id`,
with `stream_key = user:<target>`, the same safe-field payloads and idempotency key, and never
failing or rolling back the mutation.

FR-8. Boot and platform contracts are unchanged: fail-closed mTLS from `MTLS_CERT`/`MTLS_KEY`/
`MTLS_CA_CERT`; the fail-closed DB TLS rules for `DATABASE_URL` + `DATABASE_CA_CERT`; config
snapshot within 90 s before serving; `SELECT 1` at boot; direct DB route with `DB_POOL_MAX` default
2 (budget row unchanged); OTel off unless `OTEL_ENABLED=true` and never fatal; the eight produced
`identity.*` instruments, their label sets and the load-bearing log lines keep their registry
entries.

FR-9. The container exposes readiness through an exec-form healthcheck (`/app/service healthcheck`,
gRPC health over mTLS) in every compose file, and accepts the 30 s keepalive pings existing clients
send without a stream.

FR-10. Every artifact outside the service that is coupled to its language is updated in the same
change so all CI gates stay green: CI job matrix (Go lint/test/coverage and a Go `identity-db-test`),
`go.work`, the pnpm workspace lockfile, `docker-compose.yml`, `deploy/homelab/compose.yml` +
`render-assert.jq`, `.do/app*.yaml`, `scripts/check-watcher-copies.py`, `scripts/config-wiring.json`,
`packages/otel/produced-signals.tsv`, `scripts/bootstrap.py`, the UI `dbTlsPlatformGuard` test,
`.jscpd.json`, and the docs that describe identity as Node.js or cite its TypeScript paths.

FR-11. The homelab memory limit for identity drops from 160 MiB to the value the recorded load
measurement selects (rule fixed in design before measuring): `mem_limit: 96m` with
`GOMEMLIMIT: 72MiB` when the scenario peaks at ≤ 80 MiB resident, otherwise `128m` with `96MiB`
when it peaks at ≤ 108 MiB; above that the limit stays `160m` (with `GOMEMLIMIT: 120MiB`) and the
excess is reported as a defect of this feature. The selected literal pair is written here and into AC-20 once measured,
is asserted by `render-assert.jq`, and the stack total still holds. **Selected: `mem_limit: 96m`, `GOMEMLIMIT: 72MiB`** (measured 2026-12-25, context.md)

FR-12. Deliberate differences are closed and enumerated; anything else that differs from Node is a
defect of this feature. The set (extended only through the implementation spec's Deviation Log):
  (a) **Log line shape** is slog JSON (`time`,`level`,`msg`) like the other Go services, not winston
  JSON (`timestamp`,`level`,`message`,`service`). The service's own messages and field names are kept;
  lines emitted by the shared config-watcher and telemetry copies take the shared Go form.
  (b) **Database and transport error text**: server-raised database errors keep the server's primary
  message (same text as Node); client-side and connection-level errors are worded by pgx; the audit
  failure log keeps the `<code> <NAME>: ` prefix with transport details worded by grpc-go. Codes are
  unchanged.
  (c) **Invalid UTF-8 in a string field** is rejected by the gRPC runtime.
  (d) **A database server certificate without a subjectAltName** is rejected (Go ignores the CN).
  (e) **The gRPC health service** is served (additive; used by the exec healthcheck).
  (f) **An idle database connection error** is recovered in-process instead of ending the process.
  (g) **Keepalive** (30 s ping, 10 s timeout) closes server connections to peers that vanished; the
  audit client pings too, so a vanished ledger peer fails the audit call after ~40 s instead of at
  the TCP timeout.
  (h) **`DB_POOL_MAX` empty, `0` or not a plain positive integer** yields 2 (node-pg would fall
  back to 10 or accept a numeric prefix such as `3abc`).
  (i) **Config `client_id`** is `go-identity-<pid>` instead of `node-identity-<pid>`.
  (j) **Idle pooled connections stay open** instead of closing after ~10 s idle.
  (k) **Runtime metrics and SDK resource attributes** are Go's; registered signal names are unchanged.
  (l) **A metadata key named `__proto__`** is stored; the Node decoder drops it.
  (m) **`DATABASE_URL` lexical edges at boot**: `;` or a malformed `%` escape in the query and an
  upper-case scheme are rejected; a multi-host URL with ports is accepted (fully verified).
  (n) **The container image ships only the service binary.** Python and
  `/app/scripts/manage-users.py` leave the image, so the `docker exec` path that
  `services/xstockstrat-identity/docs/operations.md` mentions is gone; the script is run from a
  checkout with `uv run` (as `docs/runbooks/authelia-sso-cutover.md` already does). This is an
  operator-visible change; the docs are updated in this feature.
  (o) **Status text of calls cut at the shutdown deadline** is the Go runtime's.
  (p) **Correctly signed tokens whose claims have a JSON type identity never mints**: ValidateToken
  answers UNAUTHENTICATED `invalid or expired token` (Node coerced them through its encoder);
  RevokeToken with a truthy non-string `user_id` answers INTERNAL `invalid user_id claim`. No signer in
  the platform produces such a token.
  (q) **Stored values no RPC can write** (hand-written SQL only): a `users.metadata` that is not a
  JSON object reads as `{}`; a NULL element inside `roles` or `redirect_uris` is dropped from the token
  `roles` claim, the session claims and `redirect_uris` replies.
  (r) **Compression**: deflate-compressed requests are refused (grpc-go has no deflate codec); replies
  to gzip-compressed requests are gzip-compressed.
  (s) **Runtime-worded statuses** (unknown method, undecodable request bytes): same codes, Go wording.
  (t) **A `$2a$` hash checked against a password of 255 bytes or more**: Go truncates at 72 bytes;
  Node's length wrapped as an 8-bit value.
  (u) **Audit events reach the ledger.** The Node service left the required `metadata` map out of its
  `AppendEvent` request, so its own encoder refused every audit event before sending it
  (`13 INTERNAL: Request message serialization failure: …`, logged and counted as a failed audit). The
  Go service sends the event Node built, as FR-7 and `@AC-8 @feature-043` require; Go's encoder has no
  such failure to reproduce. Consequences: the seven audit event types (which carry the target's
  e-mail address) appear in the ledger, `identity.audit.failures` stops counting successful mutations,
  and an admin reply now waits for a real ledger round trip.
  (v) **DEBUG log records are exported over OTLP.** The Node service exported INFO and above. The shared
  Go log bridge has no level filter, so identity also ships one `config snapshot received` line per config
  message, about 8,700 a day. Stdout is unaffected
  (`docs/reports/2026-12-25-go-otlp-log-bridge-exports-debug-defect.md`).
  ((u) was found in Step 11 — implementation-spec.md DEV-7; (v) in Step 16 — DEV-9. (p)–(t) and the widened (a), (b), (g) were added by the design debate — debate.md.)
Each caller-visible item is reported as a behavior note under `docs/reports/`; no existing bug is
fixed. Known findings that are preserved: a deactivated user can redeem an auth code inside its 60 s
window; `RefreshOAuthToken` mints `aud: ""` when `resource` is omitted.

## Out of Scope

- Any proto, schema, migration or config-key change.
- Fixing identity defects, beyond what the Go runtime makes unavoidable (FR-12).
- Extracting shared Go packages (mTLS, config watcher, telemetry, dbtls) out of per-service copies.
- `scripts/manage-users.py` itself (stays Python; only its place in the image changes).
- The other services (separate features: notify, ingest, config).

## Affected Services

Exact service names from CLAUDE.md Service Registry:
- `xstockstrat-identity` — reimplemented in Go.
- `xstockstrat-ui` — test-only: `src/lib/server/dbTlsPlatformGuard.test.ts` enumerates the Node
  `dbTls.ts` copies and entry files and must stop expecting identity's.

## Consumer Surface(s)

- [ ] **UI** — none.
- [ ] **Agent** — none.
- [x] **None** — internal/platform-only. Identity is consumed by the UI BFF, the agent and notify
  over the unchanged gRPC contract; a successful port is one no consumer can observe.

## Proto Contract Changes

- [x] No proto changes required

## Config Key Changes

- [x] No new config keys

The three existing keys are unchanged (namespace `identity`, stored key namespace-relative, C-05):

| Stored key | Type | Code default | Seed migration | Reader today | Live mechanism |
|---|---|---|---|---|---|
| `jwt.access_ttl_seconds` | int | `900` | config `041` (made namespace-relative by `044`/`045`, feature 296) | `src/grpc/identityServiceImpl.ts:accessTtlSeconds` | read per mint from the watcher |
| `jwt.refresh_ttl_seconds` | int | `2592000` | config `041` (same) | `src/grpc/identityServiceImpl.ts:refreshTtlSeconds` | read per refresh-token insert |
| `auth.mode` | string | `local` | config `060` | `src/authMode.ts:readAuthMode` | read per login / link / SSO call and on every watcher update |

The Go readers keep the same per-use read (PLAT-6); their `path:symbol` is fixed in design.
`scripts/config-wiring.json` receiver entries for identity's TypeScript readers move to the Go
files. `scripts/config-heal/catalog.tsv` and applied config migration `041` cite the TypeScript
reader paths and stay as they are (frozen catalog; F-01).

## Database Changes

- [x] No schema changes

## Feature Workflow Notes

Branch to create: `claude/identity-go-port` (session branch based on `main-dev`, PR into `main-dev`;
used instead of `feature/identity-go-port` per the program's one-branch-per-session rule).
Approval gates required (per docs/runbooks/feature-workflow.md):
- [x] 1 service owner approval (no proto or config change; language change of one service)
- [ ] 2 service owners + platform lead (breaking proto change)
- [ ] DBA review + service owner (schema migration)

## Acceptance Criteria

See `acceptance.feature` (scenarios `@AC-*`) — the single source of acceptance truth (Constitution
**C-15**). Each `FR-N` above is covered by ≥1 tagged scenario there.

## Open Questions

All four are closed as decision rules the design must apply (answers recorded in recon.md / debate.md):

- [x] `ValidateToken` on a correctly signed token whose claims have unexpected JSON types (the agent
  signs other blobs with `JWT_SECRET`). Rule: design records what Node answers by running it; the Go
  service reproduces every answer for claim types identity mints; other types are refused —
  FR-12(p), decided in design (debate.md D-6, D-7, R-2) and signed off in context.md.
- [x] Parameter typing. node-pg sends every parameter as untyped text, so a malformed UUID is
  rejected by the server with its own message (code 13). Rule: design picks the pgx execution mode
  that keeps server-side typing; FR-12(b) covers only what cannot be kept.
- [x] Inbound metadata edges (`x-user-id`/`x-access-scope` with a comma, duplicate values or
  surrounding space). Rule: as for the first item — observe Node, reproduce, letter the remainder.
- [x] Client cancellation. A Node handler runs to completion after the client cancels. Rule: the Go
  handlers run their database work and audit detached from request cancellation.
- [x] Source of shared Go files — byte-identical per-service copies (`mtls.go`, `watchcore.go`,
  telemetry core, the ledger's `dbtls`), as feature 393 decided; a shared module was rejected in
  feature 347.
- [x] Known trap (`docs/roadmap/ledger/fails.md`, 2026-09-06 `mcp-user-profile-roles` and 2026-10-20
  `fix-identity-ledger-test-suites`): identity's node:test suite once ran zero assertions. The Go
  suite must fail when the subject is absent. The unit of the ported-case ledger is one case as
  reported by `node --test` at the base commit (loops expanded); the count is recorded in recon.md.
