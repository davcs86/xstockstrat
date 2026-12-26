# Recon: identity-go-port

**Created**: 2026-12-25
**From**: product-spec.md
**Tree**: claude/identity-go-port@f584741 (based on origin/main-dev@0db7a79)
**Affected services**: `xstockstrat-identity` (rewritten), `xstockstrat-ui` (one test file)

Abbreviations: `I/` = `services/xstockstrat-identity`, `P/` = `services/xstockstrat-portfolio`,
`L@` = `services/xstockstrat-ledger` on `origin/claude/friendly-newton-lgk1l3` (feature 393, PR #1718,
not yet on `main-dev`). "Observed" = measured 2026-12-25 against the Node service built from this
tree and run natively (Node 22, PostgreSQL from `docker compose`, real mTLS), by a Node and a Go client.

---

## Objective

Reimplement `xstockstrat-identity` in Go in the same directory, serving the unchanged
`IdentityService` contract (26 RPCs, port 50058), schema, config keys, token and hash formats, so the
homelab container drops from a 160 MiB limit to the measured Go limit. Identical behavior except the
closed list in product-spec FR-12.

## Codebase Map

- **`xstockstrat-identity`** (Node.js today)
  - Entry point: `I/src/index.ts:17-71` — order: `resolveDbConnection` (DB TLS rule) → `ConfigWatcher`
    namespace `identity`, `waitForSnapshot(90_000)` → `watchAuthMode` → `pg.Pool{max: parseInt(DB_POOL_MAX ?? '2')}`
    → `SELECT 1` → `createLedgerAudit()` → `new grpc.Server()` (no options, no health, no reflection)
    → bind `0.0.0.0:${GRPC_PORT ?? 50058}` with mTLS → SIGINT/SIGTERM: telemetry flush + `tryShutdown`, forced after 5 s.
  - Servicer: `I/src/grpc/identityServiceImpl.ts:168-1179` (all 26 RPCs). Helpers: `:35-40`
    validate-failure reasons, `:44-57` role maps, `:64-72` seed-hash block, `:87-104` `sessionResponse`,
    `:125-158` metadata row/SET helpers, `:162-166` `mapDbError` (23505→6, 23514→3, else 13),
    `:348-368` `mintAccessToken`, `:374-387` `issueRefreshToken`, `:393-427` `rotateRefreshToken`,
    `:433-456` `redeemAuthCode`, `:821-832` `auditSafe`, `:835-845` `adminGate`, `:1037-1048`
    `peerGate`/`ssoDisabled`, `:1136-1162` `insertLink` (constraint-name mapping, one retry).
  - Other source: `I/src/grpc/authz.ts` (`first`, `userIdFrom`, `hasAdminAccessScope`),
    `I/src/grpc/adminDirectory.ts` (`peerDnsSans`, `listAdminUserIds`), `I/src/grpc/externalIdentity.ts`
    (refusal strings, constraint names, peer SAN table), `I/src/grpc/ledgerAudit.ts` (audit client),
    `I/src/authMode.ts` (`parseAuthMode`, `readAuthMode`, `watchAuthMode`), `I/src/dbTls.ts` (5 rules),
    `I/src/mtls.ts`, `I/src/services/configWatcher.ts` (`getInt`/`getString` return the default on a
    type mismatch, `:204-214`), `I/src/services/logger.ts` (winston; JSON only when `NODE_ENV=production`),
    `I/src/telemetry.ts:405-474` (allow-listed audit event types, eight instruments, `record*` helpers).
  - Last migration: `007_external_identities.up.sql` (`I/migrations/`). Tables: `users`, `refresh_tokens`,
    `oauth_clients`, `oauth_auth_codes`, `external_identities`.
  - Config-read pattern: `this.config.getInt('jwt.access_ttl_seconds', 900)` (`identityServiceImpl.ts:186`),
    `getInt('jwt.refresh_ttl_seconds', 2592000)` (`:190`), `config.getString('auth.mode', 'local')` (`authMode.ts:23`).
  - Tests: 17 files under `I/src/__tests__/`; `node --test` reports **228 cases** (55 suites, 0 skipped)
    at this tree — N for AC-22. Fixtures: `I/src/__tests__/fixtures/{adminRpc,collectingReader,fakeConfig,otlpReceiver,sanCall,users}.ts` + `INVENTORY.md`. No DB suite.
  - Image: `I/Dockerfile` — node:24-alpine, shell entrypoint (`WAIT_FOR`), plus python3 +
    `scripts/requirements-manage-users.txt` + `/app/scripts/manage-users.py` (`:35-42`).
- **`xstockstrat-ui`** (SvelteKit) — test-only
  - `services/xstockstrat-ui/src/lib/server/dbTlsPlatformGuard.test.ts`: `DB_SERVICES` (`:13`) drives both
    the `.do` CA-binding check (platform `@AC-5 @266`) and a `services/<svc>/src` scan (`:100`);
    `DBTLS_COPIES` (`:22`) and `ENTRY_FILES` (`:30`) list identity's `dbTls.ts`/`index.ts`; titles say "five" (`:106`, `:165`).

## Observed Node behavior (the parity targets)

- **bcrypt** (bcrypt 5.1.1): hashes are `$2b$10$…`, 60 chars; input beyond 72 bytes is ignored
  (72×`a` verifies against the hash of 80×`a`; 71 does not); NUL bytes are significant; an empty
  password hashes and verifies. `compare` never throws: a malformed, truncated, over-long or `$2y$`/`$2x$`/`$2$`
  hash returns false; `$2a$` verifies.
- **JWT mint** (jsonwebtoken 9): header `{"alg":"HS256","typ":"JWT"}`; payload is `JSON.stringify` of
  `user_id,email,roles,issued_at,expires_at[,aud],iat,exp` — no HTML escaping, U+2028 raw; `iat = floor(now/1000)`,
  `exp = iat + ttl`; TTL 0 or negative is accepted; a non-integer TTL throws (cannot come from `getInt`);
  an empty `JWT_SECRET` fails in the getter (`JWT_SECRET environment variable is required but not set. See .env.example.`) → code 13 after the password check.
- **JWT verify**: token must match `^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*$` (surrounding space,
  `=` padding, `+`/`/` → rejected); header must be a JSON object with `alg` exactly `HS256`; `typ` is not
  required and extra header fields are ignored; the signature is compared as base64url **text**
  (a non-canonical last character is rejected); `nbf` is checked before `exp`; `exp`/`nbf` present but
  not a JSON number (string, null, bool) → rejected; `now >= exp` → expired; a missing `exp` is accepted;
  `iat` is never checked. Payload: with `typ:"JWT"` it must be JSON (`null` → rejected, a number/array/string
  → accepted with every claim defaulted); without `typ` a non-JSON payload is accepted with defaults.
  Duplicate keys: last wins; a `__proto__` key is inert.
- **ValidateToken reply**: `user_id`/`email`/`aud` default `""`; `roles` default `[]`;
  `issued_at = issued_at ?? now`; `expires_at = expires_at ?? exp ?? 0`; numbers become
  `Date(seconds*1000)` truncated toward zero to the millisecond (1.9995 → 1 s 999 ms; −1.5 → seconds −1,
  nanos −500000000); a value beyond ±8.64e15 ms or NaN → INTERNAL `Error serializing response`.
  Claims of other JSON types are coerced by the ts-proto encoder (`5` → `"5"`, `"admin"` → five
  one-letter roles, `{}` roles → INTERNAL, `true` issued_at → 1 s, `"abc"` → INTERNAL).
- **RevokeToken**: any verification failure (incl. `nbf` in the future) → `success: true`, WARN
  `RevokeToken: unverifiable token ignored` with `errorName`; a verified token with a non-UUID
  `user_id` → code 13 with the server's uuid error.
- **Inbound metadata** (`first`): the value is all header lines joined with `", "`; a header line with a
  leading or trailing space is dropped by the Node HTTP/2 layer (`x-access-scope: " 4"` → denied;
  `x-user-id: "id "` → `x-user-id header required`). `x-access-scope` goes through `parseInt(v || '0', 10)`
  and `& 0x04` on the int32: `7abc`, `+4`, `-4`, `4294967300`, `4,0` grant; `0x4`, `abc`, `0,4`, `""`, absent deny.
- **Database errors**: parameters are untyped text, so a malformed UUID yields code 13 with the
  server's `invalid input syntax for type uuid: "zzz"`. pgx v5.9.2 with Go `string` arguments yields the
  same `PgError.Message` in the default, exec and simple modes (probe, 2026-12-25); an `int64`
  argument to `($3 || ' seconds')::interval` fails to encode in the default mode — it must be a string.
- **SAN gates**: peer `xstockstrat-ui` on `ListAdminUserIds` → 7 `peer not authorized for ListAdminUserIds`
  even with `x-access-scope: 4`; peer `xstockstrat-notify` without headers → the admin ids.
- **Timestamps from the database**: node-pg builds a JS `Date` as `1000 * parseFloat("0.<fraction>")`
  truncated — millisecond precision with float truncation, not rounding.
- **Logs**: dev shape is colorized text; production shape is winston JSON. `service` field `identity:impl` etc.

## Patterns to REUSE

- Service skeleton, boot order, `healthcheck` subcommand, keepalive enforcement, shutdown, pool close
  → `L@/cmd/server/main.go` (keepalive `:33-37`, `run` `:54-130`, `newServer`, `healthcheck`).
- mTLS → byte-identical copy of `P/internal/mtls/mtls.go` (`ServerConfig`, `ClientConfig(target)`, `Probe`).
- Config watcher → byte-identical `P/internal/config/watchcore.go` (`GetInt(key, def int64)` `:393`,
  `GetString` `:380`, `OnChange` `:143`, `WaitForSnapshot` `:198`) + a service `config.go` modeled on
  `P/internal/config/config.go:53-71` (`NewWatcher`, client id `go-<svc>-<pid>`, `MustSnapshotWatcher` test fake).
  Go and Node typed reads agree: a type mismatch returns the default.
- Telemetry → byte-identical `P/internal/telemetry/{shutdown,logbridge,hostlabel,client}.go`; `otel.go`
  core with service name `identity` and the eight instruments (`NewCounter`/`NewHistogram` pattern
  `P/internal/telemetry/otel.go:331-352`; seconds-histogram model `services/xstockstrat-marketdata/internal/telemetry/otel.go:215,392`).
- DB TLS → byte-identical copy of `L@/internal/dbtls/{dbtls.go,dbtls_test.go,guard_test.go}` (the Go port
  of `dbTls.ts`; the only constructor of DB configs). Pool → `L@/internal/repository/pool.go` with default 2.
- Struct → JSON text matching `JSON.stringify`, millisecond time helpers → `L@/internal/event/{json.go,time.go}`.
- Peer SAN read → `services/xstockstrat-marketdata/internal/service/authz.go` `verifiedPeerDNSNames`
  (verified chain leaf `DNSNames`); its test fake `authz_test.go:16-29`. Identity's gates need the SAN
  only, no `x-internal-caller` header.
- Outbound client → `services/xstockstrat-trading/internal/service/trading.go:214-240`
  (`mtls.ClientConfig("xstockstrat-ledger")`, keepalive 30 s/10 s/PermitWithoutStream, `telemetry.ClientStatsHandler()`).
- Header propagation → `P/internal/middleware/propagation.go` (server interceptor stores the first
  value of each header; client interceptor appends all three when any is set).
- Tests: `//go:build dbtest` + `<SVC>_DB_TEST_URL` (`ci.yml:1106-1154` `portfolio-db-test`), `pgxmock.NewPool()`,
  bufconn with real mTLS (`P/internal/mtls/mtls_test.go:92-116`), fakes embedding the generated client
  interface; golden transcript replay → `L@/internal/service/golden_{compare,dbtest}_test.go`, `L@/internal/testdata/golden/`.
- Shared wire vectors (PLAT-23): `scripts/testdata/identity-role-wire-vectors.json` (hex goldens of four
  messages), `scripts/testdata/oidc-issuer-vectors.json` (`mode`, `refusals`), `scripts/testdata/rpc-status-vectors.json`
  (`bucket_boundaries_ms`). The CI path filter for identity already lists the first two (`ci.yml:62`).
- Fixture home (C-13): Go `internal/testdata/` (port of `I/src/__tests__/fixtures`).

## Existing Business Rules (preserve / extend)

`ID/` = `I/acceptance/`, `UI/` = `services/xstockstrat-ui/acceptance/`, `PF` = `docs/sdd/business-rules/platform.feature`.

- **CHANGE** `@AC-1 @252` "the identity suite executes against the real IdentityServiceImpl" (`ID/fix-identity-ledger-test-suites.feature`) — the suite becomes the Go suite; the mutation check stays (removing single-use revocation on OAuth refresh must fail a test).
- **CHANGE** `@AC-3`, `@AC-4`, `@AC-5`, `@AC-6` `@252` (PF) — identity leaves the Node harness rules (c8, compiled-JS subject); "no existing test is deleted" is honored by `ported-cases.tsv`.
- **CHANGE** `@AC-3 @175` (PF) — identity leaves the Node leaf list.
- **CHANGE** `@AC-11 @274` (PF) — identity's logger row `winston` → `log/slog`; WARN-inside-span trace correlation stays (log with the request context).
- **CHANGE** `@AC-5 @337`, `@AC-13 @337` (PF) — identity moves from the Node telemetry seam to the Go one.
- **EXTEND** `@AC-6`, `@AC-7`, `@AC-21` `@279` (PF, Go healthcheck), `@AC-15 @337` (Go label wrapper), `@AC-9 @300` (render oracle memory assertion) — identity joins.
- **PRESERVE** identity suites: `ID/authelia-sso` `@AC-16,17,25,27,28,31,38,70,73,75 @345`; `ID/fix-auth-trust-hardening` `@AC-2 @319`;
  `ID/signal-map-instrumentation` `@AC-22,23,24,52 @294` (reason labels, log-once, AppendEvent has **no deadline**);
  `ID/fix-identity-role-enum` `@AC-1..4 @371`; `ID/fix-push-untargeted-broadcast` `@AC-9,10 @242`;
  `ID/fix-identity-auth-code-race` `@AC-1..6 @265`; `ID/fix-sso-review-hardening` `@AC-4 @370`;
  `ID/otel-metrics-logs-export` `@AC-13,20 @274` (no secret in logs; the seed refusal logs the user id, not the email);
  `ID/user-management-ui` `@AC-1..8,10,11 @043`; `ID/mcp-user-profile-roles` `@AC-10 @183`.
- **PRESERVE** UI suites: `UI/authelia-sso` `@345` (identity-backed flows), `UI/fix-sso-review-hardening` `@AC-5..8 @370`,
  `UI/fix-identity-role-enum` `@AC-7 @371`, `UI/fix-ui-transport-hardening` `@AC-2 @271`, `UI/ui-middleware-nodejs-runtime` `@AC-2..4 @128`,
  `UI/ui-auth-improvements` `@AC-2,4 @153`, `UI/signal-map-instrumentation` `@AC-33,34 @294`, `UI/fix-db-tls-fail-closed` `@AC-4,7,8 @266`.
- **PRESERVE** PF: DB TLS `@AC-1,2,5 @266`; mTLS `@AC-1,2,4,5,6 @210`; telemetry `@AC-1,2 @171`, `@AC-1,3,4 @226`, `@AC-2,19 @274`,
  `@AC-1..5,12,13 @332`, `@AC-2,8,21 @337`, `@AC-41,42 @294`, `@AC-5,6 @380` (`identity.audit.append.duration` in seconds);
  homelab `@AC-1,3,4,9,13,22,36,43 @279`, `@AC-6,7 @332`; config `@AC-10,11,19,27 @295`, `@AC-6 @296`, `@AC-2,7,11 @304`;
  auth ops `@AC-36,44,50,71 @345`, `@AC-1,2 @372` (these run `manage-users.py` from a checkout); hygiene `@AC-2 @175`, `@AC-2 @323`, `@AC-8 @147`, `@AC-24 @286`.
- Trap: removing identity from `DB_SERVICES` in the UI guard test silently drops `@AC-5 @266` coverage for identity — split the lists.

## Dependencies

- Proto/RPC: none changed. `packages/proto/identity/v1/identity.proto` (26 RPCs, `optional` on `phone`,
  `display_name`, `metadata`); outbound `ledger.v1.LedgerService/AppendEvent`, `config.v1` WatchConfig. Go stubs exist under the contracts module.
- Migration: none. Constraint names `external_identities_pkey`, `external_identities_issuer_user_key` (`007`), CHECK `users_metadata_size` (`006`).
- Config keys: existing `identity/jwt.access_ttl_seconds`, `identity/jwt.refresh_ttl_seconds`, `identity/auth.mode`.
- Inter-service edges (unchanged): identity → config (WatchConfig), identity → ledger (AppendEvent);
  callers UI (`connectClients.ts:105-108`, deadlines 10–30 s), agent (`app/client.py`, 10 s), notify (`adminDirectory.ts:48`, 2 s).
- Caller contracts that must hold: UI rejects a first-party token with any `aud` (`auth.ts:37`) and verifies
  with `jose` using no options; UI maps login 7→403, 16→401, else 503; SSO refusal strings (`ssoRefusals.ts:2-12`,
  agent `sso_auth.py:29`); agent `HasField` on `phone`/`display_name`/`metadata_updated_at`/`created_at`
  (`client.py:1717-1722,1782`); agent maps `user not found` and passes status details through; e2e expects `cannot remove last admin`.
- Direct DB readers of `identity.users` (unaffected): analysis migration `029`, `indicators/app/maintenance/legacy_authors_ops.py:26`, `scripts/manage-users.py`.
- Env vars: none new. `WAIT_FOR` and `NODE_OPTIONS` go away with the shell entrypoint.
- Language-coupled surfaces to change at cutover:
  - `.github/workflows/ci.yml`: path filter `:62` (keep), node-lint `:537,550` and node-test `:777,790` (remove),
    go-lint matrix `:321-338` (add, threshold 40; coverage exclusion `:377` = `cmd|handler|repository|telemetry|service`),
    `config-wiring` watchcore filter `:196-199` (add), a new `identity-db-test` job modeled on `:1106-1154` + `ci-gate` needs `:1548-1551` and echo `:1583-1586`.
  - `docker-compose.yml:181-214` (drop `WAIT_FOR` `:196`; healthcheck `:203-205` → `["CMD","/app/service","healthcheck"]`;
    ingest `:366`, ui `:542`, agent `:592` depend on identity `service_healthy`).
  - `deploy/homelab/compose.yml:89-110` (`mem_limit` `:92`, `WAIT_FOR` `:100`, `NODE_OPTIONS` `:103`, healthcheck `:107`; add `GOMEMLIMIT`);
    `deploy/homelab/render-assert.jq` (`direct` list `:7` keeps identity; pool budget `:48` is exactly 7; memory total `:54` is exactly 3072 MiB; no per-service memory assertion today).
  - `.do/app.yaml:485-486`, `.do/app.dev.yaml:483-484` (`WAIT_FOR`).
  - `go.work` (add); `pnpm-lock.yaml:149-260` (importer removed); `I/{package.json,pnpm-lock.yaml,tsconfig.json,.eslintrc.json,.prettierrc,.pre-commit-config.yaml}`.
  - `scripts/check-watcher-copies.py:32` (node → go group `:14-18`); `.jscpd.json:51` (→ Go form `:39-41`);
    `scripts/config-wiring.json:45,99,100` (Go receiver form `:125-130`; reads must be `<recv>.GetInt("literal", …)` — `check-config-wiring.mjs:267,349-367,548`);
    `packages/otel/produced-signals.tsv:19` (→ `internal/telemetry/otel.go` + `return "identity"`) and `:24,25` (comma lists; stale paths pass silently);
    `scripts/bootstrap.py:23` + `scripts/tests/test_bootstrap.py:181` (pnpm install count 4 → 3); `xstockstrat.code-workspace:40`.
  - Docs: root `CLAUDE.md:106,210,224,313`; `docs/patterns/{docker-build,dry-guard-rail,database,ci-overview,config-governance,config-startup,header-propagation,inter-service-mtls,test-data-inventory}.md`;
    `docs/context-constitution.md:25,28,35,45,47,73,94`; `docs/context-constitution-findings.md`; `I/CLAUDE.md`, `I/docs/*` (TypeScript paths throughout; `operations.md:24` `docker exec`);
    `services/xstockstrat-{agent,ui,notify,config}/docs/context-constitution.md` identity citations; `.claude/` skill references that list identity as Node
    (`agents/codebase-discovery.md:31`, `agents/qa-tester.md:44`, `skills/sdd-qa/SKILL.md:32`, `skills/sdd-qa/reference/lang-node.md:3,24`, `skills/sdd-execute/reference/tooling-setup.md:30`, `skills/sdd-spec/reference/{spec-template.md:163,step-constraints.md:39}`, `skills/sdd-spec/SKILL.md:98`, `skills/onboard/SKILL.md:166`); `PF:181,551-600,627-662,766`.
  - Frozen, not edited: `scripts/config-heal/catalog.tsv:84-85`, config migration `041:122-123` (F-01).

## Risks / Not-found

- Not found: any Go JWT or bcrypt helper in the repo; any Go direct-route service or `DATABASE_CA_CERT`
  handling on this tree (exists only on the ledger branch); an in-repo alert or dashboard matching identity
  log text (Grafana Cloud rules outside the repo unchecked); a `docker compose exec`/`doctl` instruction that runs `manage-users.py` in the container.
- Go `x/crypto/bcrypt` differs from Node bcrypt: emits `$2a$`, rejects passwords over 72 bytes on hash, and
  accepts any minor-version character on compare (`$2y$`, `$2x$`) — each needs an explicit rule and Node-generated vectors.
- `encoding/json` escapes `<`, `>`, `&`, U+2028/2029; `JSON.stringify` does not — the JWT payload needs its own string quoter.
- Node drops header lines with surrounding space and joins duplicates; grpc-go delivers both as sent.
- The DigitalOcean managed-PostgreSQL certificate's SAN is unverified (FR-12(d)); the homelab generator issues one.
- The reference port is not merged: code is copied from the ledger branch and re-synced after #1718 merges.
- Three sibling ports (notify, ingest, config) and the ledger edit the same registry files — merge-time conflicts.
- Homelab memory and direct-pool budgets are exactly at their caps: identity's pool stays 2 and its limit can only go down.
- `fails.md` 2026-09-06 / 2026-10-20: identity's suite once ran zero assertions (silent skip on an unloadable subject) — a Go test binary fails to compile instead; no skip guard may be ported.

## Recommended Scope

1. Go module + byte-identical shared copies (mtls, watchcore, telemetry core, dbtls) + config + instruments; tests.
2. Pure logic in counted packages: JWT mint/verify, password (bcrypt rules), secrets/hashes/PKCE, roles,
   access-scope and metadata reading, auth mode, time and JSON helpers; tests with Node-generated vectors.
3. Repository (pool, all SQL, the two transactions, link insert mapping); pgxmock + dbtest suites.
4. Audit client (ledger AppendEvent, header forwarding); tests with a fake ledger.
5. gRPC service (26 handlers, gates, status mapping) + `cmd/server`; bufconn mTLS tests.
6. Golden transcripts recorded from Node, replayed on Go in `identity-db-test`.
7. `ported-cases.tsv` (228 rows) and the tests it finds missing.
8. Memory measurement (pass line fixed first).
9. Atomic cutover (delete Node sources; Dockerfile, compose files, CI, registries, UI guard test).
10. Docs, constitution entries, behavior note and defect reports.
