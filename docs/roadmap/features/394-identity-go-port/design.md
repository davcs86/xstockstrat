# Design: identity-go-port

**Created**: 2026-12-25
**Rounds**: 2 (full; termination: approved)
**Approved by**: session under the operator's autonomy grant (context.md § Standing operator instructions) @ 2026-12-25T10:30Z
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

Internal-only (C-14 "None"): the consumer surface is the unchanged gRPC contract. `I/` =
`services/xstockstrat-identity`, `impl` = `I/src/grpc/identityServiceImpl.ts`, `L@` = the ledger port
(feature 393), `P/` = `services/xstockstrat-portfolio`. Decision IDs refer to debate.md.

**Layout (D-1, D-2).** Module `github.com/xstockstrat/identity`. `I/cmd/server/main.go`;
`I/internal/`: `mtls`, `dbtls` (byte-identical copies), `config` (byte-identical `watchcore.go` +
`config.go`), `token` (JWT), `credential` (bcrypt rules, SHA-256 hex, random ids, PKCE, seed hash),
`caller` (header join, access scope, peer SAN), `wire` (roles, node-pg milliseconds, JS time
arithmetic, Struct JSON), `audit` (ledger client), `repository` (pool, SQL), `service` (the 26
handlers, the detach interceptor, server options), `telemetry` (byte-identical `shutdown`,
`logbridge`, `hostlabel`, `client`; `otel.go` core with service name `identity` and eight
instruments), `testdata` (fixtures, vectors, golden files, test certificates, dbtest database
helper). The coverage gate counts everything except `cmd`, `repository`, `telemetry`, `service`
(recon § Dependencies, `ci.yml:377`).

**Tokens (D-3..D-8).** Hand-rolled HS256. Mint: one clock read; payload text written in the order
`user_id,email,roles,issued_at,expires_at[,aud],iat,exp` with a `JSON.stringify`-compatible quoter;
`roles` always an array; `aud` a `*string`. Verify, in jsonwebtoken's order: three-segment regex →
header (lenient base64, JSON object) → payload JSON parse when `typ == "JWT"` (failure class
`SyntaxError`) → empty signature, `alg` exactly `HS256`, signature compared as base64url text in
constant time → `null` payload (class `TypeError`) → `nbf` then `exp` (JSON numbers when present;
`now >= exp` expired; `exp` skipped for Revoke). Classes map to the label as Node: empty env secret →
`secret_missing`; expired → `expired`; `JsonWebTokenError`/`NotBeforeError` → `invalid`; else `other`.
`ValidateClaims` (ValidateToken only) applies Node's defaults and millisecond truncation; out-of-range
numbers → INTERNAL `Error serializing response`; non-minted JSON types → 16 (FR-12(p)). Revoke reads
only `user_id` (D-7). Missing `JWT_SECRET` per RPC as D-8.

**Passwords (D-9).** `Hash`: truncate to 72 bytes, cost 10, rewrite the prefix to `$2b$`. `Verify`:
false unless 60 characters starting `$2a$`/`$2b$`; truncate; every error is false. Seed-hash refusal
after the inactive check, before bcrypt; WARN only from AuthenticateUser.

**Database (D-10..D-14, D-27, D-29).** pgx default mode; uuid/text/interval/jsonb arguments are Go
strings, `text[]` a non-nil `[]string`; arrays scanned as `[]*string`. Rotation and redemption: Begin →
conditional claim → successor insert → Commit on one connection. Last-admin UPDATE verbatim. Status
mapping and logging are per handler (table below). Timestamps through the node-pg millisecond helper.
Metadata in via a copy of the ledger's `StructJSON`; out always a non-nil Struct, optional fields unset
only when NULL. Pool default 2 (`DB_POOL_MAX` rule of the ledger).

**Request handling (D-15, D-16).** One unary interceptor detaches handlers from request cancellation.
`caller.First` drops header lines with surrounding space and joins the rest with `", "`; the admin bit
is `parseInt` + int32 wrap + `& 0x04`, non-finite denies. Admin RPCs: gate → validation → database.
SAN-gated RPCs: verified-leaf DNS SAN exact match → fields → `auth.mode` → database.

**Audit (D-17, D-32).** Explicit per-call metadata (non-empty headers only), no deadline, client
keepalive 30 s/10 s; awaited for the five mutating admin RPCs; a goroutine after the handler's work for
Link. Payloads per the table below; lists are `[]any`. Failure: counter with the allow-listed
`event_type` + ERROR whose `error` field is `<code> <NAME>: <details>`.

**Config (D-18).** `config.go` receiver `w`: `AccessTTLSeconds()`, `RefreshTTLSeconds()`, `AuthMode()`;
read per use; `AuthMode` logs `auth_mode_invalid` once per value and is wired to `OnChange`.

**Server (D-19).** Boot: telemetry → dbtls → watcher + 90 s snapshot → auth-mode hook → pool +
`SELECT 1` → audit client → mTLS → bind. Keepalive enforcement `{MinTime: 10s, PermitWithoutStream}`,
parameters `{Time: 30s, Timeout: 10s}`; health service; no reflection; gzip codec imported; shutdown
`StopServer` 2 s + 3 s, bounded pool close. `healthcheck` subcommand = `mtls.Probe`.

**Logging and telemetry (D-25).** The service's own lines keep Node's messages and field names
(`slog.*Context`); the shared copies log in the shared Go form. Eight instruments, Node's labels.

**Verification (D-21..D-24, D-28..D-31, D-36).** Node-generated vectors for token, credential,
caller, wire; pgxmock for SQL text and binds; service tests over a fake repository; dbtests on a
per-test database (8-way rotation and redemption races, failed successor insert, concurrent admin
demotion, link constraints, cancelled caller still commits); golden transcripts recorded from Node
(steps `exec`/`config`/`rows`/`call`, per-step logs and audits with declared counts, per-file counter
totals) replayed over bufconn with real mutual TLS and test-minted peer certificates; an
identity-specific comparator binding each FR-12 letter to the fields it may change;
`ported-cases.tsv` (228 rows) kept up to date package by package; memory by the FR-11 rule applied to
the maximum of three runs, scenario D-24, repeated once in a container at the chosen limit.

**Golden scenario files** (one Node process each): `session` (login, validate, refresh, revoke, forged
/expired/`nbf`/no-`exp` tokens), `oauth` (register, get, issue, exchange incl. replay/expired/PKCE/
redirect mismatch, `resource` omitted/stored/requested, refresh-oauth, authorized apps, `client_name ""`),
`metadata` (self and admin; absent/`{}`/over 8 KiB; `phone ""`), `admin` (gate before validation on all
eight; scope variants; create/list/get/password/roles/active; unknown stored role; `SetUserRoles []`;
last admin; login after each password write; trace id absent/present), `external` (auth.mode
local/both/oidc through `config` steps; peer refusals; link constraints; upper-case UUID), `errors`
(malformed UUID in every uuid position; renamed-table database errors; NUL bytes), `secret_unset`,
`production`, `ledger_down`, `live_config` (TTL change; invalid mode logged once).

**Order and cutover (D-33..D-35).** (1) skeleton + shared copies + config + telemetry + registry rows
(`go.work`, watcher group, jscpd, wiring receiver, go-lint row); (2) `token`, `credential`, `caller`,
`wire`, `dbtls` with vectors; (3) `repository` + dbtests + `identity-db-test`; (4) `audit`; (5)
`service` + `cmd/server`; (6) golden transcripts; (7) ported-case ledger closed + memory measurement;
(8) atomic cutover — precondition: PR #1718 merged and its staging rollout green — delete `I/src`,
Node manifests and `scripts/requirements-manage-users.txt`; Go Dockerfile; compose files +
`render-assert.jq`; `.do`; CI node rows; root lockfile; watcher/jscpd/wiring/produced-signals rows;
bootstrap + its test; UI guard test (keep `DB_SERVICES`, add a Node-only list); verified by image
build, container start and `/app/service healthcheck` in the same step; (9) docs, constitution
entries, behavior note, defect reports. Rollback = revert the PR (no schema, token or hash format
change; sessions survive both ways).

## Behavior tables (D-26)

Corrections applied after round 2: both OAuth token RPCs reply `token_type: "Bearer"` and
`expires_in` = access TTL; "DB13(x)" = ERROR log `x failed` + status 13 whose message is the raw error
text; RevokeToken with a falsy `user_id` succeeds with no UPDATE and no log; in LinkExternalIdentity a
23505 on an unknown constraint or a second owner miss → `link.failures{internal}`, ERROR, 13
`link failed`; a NULL element in `roles`/`redirect_uris` follows D-27.

### Audit payloads (`I/src/grpc/ledgerAudit.ts:38-55`)

Same for every event:
- `source_service="xstockstrat-identity"`, `stream_key="user:"+target`, `correlation_id=First(x-trace-id)`.
- `idempotency_key` = `type:target:trace`, or `""` when there is no trace id.
- `x-user-id`, `x-access-scope` and `x-trace-id` are forwarded only when non-empty (`:42-45`).
- `user_id`, `occurred_at` and `metadata` of the ledger request stay unset.
- `acting` = `First(x-user-id)`. The key is present even when `""`.

| Event | target | Payload keys → source | Evidence |
|---|---|---|---|
| `identity.user.metadata_updated` | request `user_id` | `acting_admin_user_id`, `target_user_id`(req), `updated_fields` = ordered subset of `phone`,`displayName`,`metadata` | `impl:798-805` |
| `identity.user.created` | **row** `user_id` | `acting_admin_user_id`, `target_user_id`(row), `target_email`(row) | `:862-866` |
| `identity.user.password_updated` | request | `acting_admin_user_id`, `target_user_id`(req), `target_email`(RETURNING) | `:923-927` |
| `identity.user.roles_updated` | request | as above + `roles` = the **filtered strings written** (`[]` possible) | `:965-970` |
| `identity.user.activated` / `.deactivated` | request | as password_updated + `active` bool | `:1014-1023` |
| `identity.external.linked` | request | `user_id`(req), `issuer`, `outcome:"linked"`; no `acting…`, no subject | `:1122-1126` |

**Trap:** "request" means the raw text. An upper-case UUID matches the row but is audited as sent.

### Per-RPC behavior

Notation:
- `code "msg"`.
- **DB13(x)** = ERROR `x failed {error}`, then 13 with the same text.
- **Gate** = 7 `admin scope required`.
- **mode** = one `AuthMode()` read.
- Counters: L=`login.failures`, V=`token.validate_failures`, X=`oauth.exchange_failures`, R=`refresh.rejections`, K=`link.failures`.
- Every string test is `== ""`, with no trimming.
- `13 "missing metadata"` (`:709,731,836`) cannot occur over the wire, so its case is `not-applicable`.

**Tokens and login**

1. **AuthenticateUser** `:216-253`
   - Email or password empty → L`missing_fields`, 3 `email and password required`. Then mode `oidc` → L`password_login_disabled`, 7 `password login disabled`.
   - SELECT by email. No row or inactive → L`unknown_or_inactive`. Seed hash in production → WARN (`:232`) `{user_id}` + L`blocked_default_admin`. bcrypt false → L`bad_password`. All four answer 16 `invalid credentials`.
   - Mint (access TTL) → INSERT refresh (refresh TTL, `client_id` NULL) → INFO `User authenticated {userId}`.
   - Error → L`internal` + DB13(authenticateUser).
   - *Trap:* the WARN field is `user_id`, the INFO field is `userId`.
2. **ValidateToken** `:258-283`
   - Empty → V`missing_token`, 3 `token required`. Failure → V`reason`, 16 `invalid or expired token`. ERROR `ValidateToken: JWT secret missing` once.
   - *Traps:* `??` is null-only, so `issued_at:0`, `expires_at:0` and `aud:""` are kept. `expires_at` falls back to `exp`, then 0. Read the secret before parsing.
3. **RefreshToken** `:288-310`
   - Empty → 3 `refreshToken required` (camelCase).
   - Rotate tx `:399-419`. No row → R`first_party`, 16 `invalid or expired refresh token`.
   - Mint after COMMIT, without aud. INFO `Token refreshed {userId}`. DB13(refreshToken), **no counter**.
4. **RevokeToken** `:315-340`
   - Empty → success. Secret missing → 13, silent. Unverifiable → `revoke.unverifiable`, WARN `{errorName}`, success.
   - UPDATE → INFO `Tokens revoked {userId}` **even with 0 rows**. Database error → 13, **no log**.

**OAuth**

5. **RegisterOAuthClient** `:461-491`
   - No URIs → 3 `at least one redirect_uri is required`. First non-`https://` (case-sensitive) → 3 `redirect_uris must use https`.
   - INSERT; `client_name ""` → **NULL**, but the reply echoes `""`. INFO `OAuth client registered {clientId}`. DB13(registerOAuthClient).
6. **GetOAuthClient** `:496-515`: empty → 3 `client_id required`; none → 5 `client not found`; NULL name → `""`. Error 13, no log.
7. **IssueAuthCode** `:521-550`
   - Any of user_id, client_id, redirect_uri, code_challenge empty → 3 `user_id, client_id, redirect_uri, code_challenge required`.
   - SELECT client → 5 `client not found`. Exact list membership, else 3 `redirect_uri does not match a registered uri`.
   - INSERT; `resource ""` → **NULL**. INFO `OAuth auth code issued {clientId,userId}`. DB13(issueAuthCode); a malformed user id fails here, *after* the client checks.
8. **ExchangeAuthCode** `:556-611`
   - Only `code` and `code_verifier` required → X`missing_fields`, 3 `code and code_verifier required`.
   - SELECT join → X in order: `unknown_code`, `replay`, `expired` (`<=` now), `client_or_redirect_mismatch`, `pkce_mismatch`. Each is 16 `invalid_grant`.
   - aud = first non-empty of request resource, stored resource, `""` (always present). Mint **before** the claim; redeem tx → X`redeem_race` 16.
   - INFO `OAuth code exchanged {clientId,userId}`. Error → X`internal` + DB13(exchangeAuthCode).
   - *Trap:* `is_active` is not checked (preserved finding).
9. **RefreshOAuthToken** `:617-639`
   - Empty → 3 `refresh_token required` (snake_case). Rotate also sets `last_used_at`. None → R`oauth`, 16 `invalid_grant`.
   - aud = `resource`, `""` still written. INFO `OAuth token refreshed {userId}`. DB13(refreshOAuthToken).

**Apps and own metadata**

10. **ListAuthorizedApps** `:647-679`: 3 `userId required`; one grouped SELECT, no ORDER BY; NULL name → client id; `last_used_at` unset when NULL. DB13(listAuthorizedApps).
11. **RevokeAuthorizedApp** `:685-702`: 3 `userId and clientId required`; UPDATE; INFO `Authorized app revoked {userId,clientId}`; success even with 0 rows. DB13(revokeAuthorizedApp).
12. **GetUserMetadata** `:708-724`: 3 `x-user-id header required`; SELECT; 5 `user not found`. Error: ERROR `getUserMetadata failed`, then the mapped code (23505→6, 23514→3 `metadata exceeds 8KB limit`, else 13).
13. **UpdateUserMetadata** `:730-756`: header check, then 3 `at least one field required`. One UPDATE sets phone, display_name, metadata in that order plus `metadata_updated_at`; 5 `user not found`. **ERROR `updateUserMetadata failed` is logged for code 3 too.** No audit.

**Admin (Gate first on all eight)**

14. **AdminGetUserMetadata** `:762-774`: 3 `user_id required`; then as 12, under its own log name.
15. **AdminUpdateUserMetadata** `:781-811`: `user_id required`, then `at least one field required`; as 13 + audit.
16. **CreateUser** `:847-873`: 3 `email and password required`. No valid role → `{trader}`. Hash → INSERT → audit. 23505 → 6 `user already exists`. ERROR `createUser failed` **only for code 13**.
17. **ListUsers** `:875-886`: ORDER BY `created_at`. DB13(listUsers).
18. **GetUser** `:888-903`: 3 `user_id required`; 5 `user not found`. DB13(getUser).
19. **UpdatePassword** `:905-933`: 3 `user_id and new_password required`; hash **before** the lookup; UPDATE; 5 `user not found`; revoke UPDATE; audit. A failed revoke leaves the password changed and unaudited. DB13(updatePassword).
20. **SetUserRoles** `:935-976`: 3 `user_id required`. Empty roles store `{}` (**not** trader). Guarded UPDATE; 0 rows → existence SELECT → 5 `user not found` or 9 `cannot remove last admin`; audit. No token revocation. DB13(setUserRoles).
21. **SetUserActive** `:978-1030`: as 20; revoke only when `active=false`; audit. DB13(setUserActive).

**SAN-gated (7 `peer not authorized for <Rpc>`)**

22. **ListAdminUserIds** (notify; `I/src/grpc/adminDirectory.ts:37-54`): 13 `admin directory lookup failed`, **no log**.
23. **ResolveExternalIdentity** (ui, agent) `:1050-1069`: 3 `issuer and subject required`; mode `local` → 9 `sso disabled`; JOIN; 9 `not linked`; 9 `account inactive`. No INFO. Error: ERROR `resolveExternalIdentity failed` + 13 `resolve failed`.
24. **IssueSessionForUser** (ui) `:1071-1094`: 3 `userId required`; 9 `sso disabled`; **5** `user not found`; 9 `account inactive`; mint; insert. **No success log.** ERROR + 13 `session issue failed`.
25. **LinkExternalIdentity** (ui) `:1096-1162`
    - 3 `userId, issuer, subject and password required`. Mode other than `both` → K`link_disabled`, 9 `link disabled`.
    - Password check by user_id: inactive → K`inactive`, 9 `account inactive`. **Unknown, bad password and blocked seed** → K`invalid_credentials`, 9 `invalid credentials` (no WARN).
    - Insert: `already linked to this issuer` → K`already_linked_issuer`; `account already linked` → K`already_linked`.
    - Reply, then audit. Error → K`internal`, ERROR, 13 `link failed`.
    - *Trap:* the owner comparison is raw text (`:1160`). An upper-case request UUID that owns the subject gets `account already linked`.
26. **GetExternalIdentityLinks** (ui) `:1164-1178`: 3 `userId required`; ORDER BY issuer; no mode check. ERROR + 13 `link lookup failed`.


## Rejected Alternatives

- `R-1` A JWT library (`golang-jwt`) — every observed jsonwebtoken rule would need overriding.
- `R-2` Reproducing ts-proto coercions of non-minted claim types — JS semantics in an auth path for inputs no signer produces.
- `R-3` The generic propagation interceptor for the audit call — forwards the first raw value and empty headers; Node forwards the joined value, non-empty only.
- `R-4` `QueryExecModeExec` / simple protocol — no gain in error text; default matches the ledger port.
- `R-5` Handlers under the request context — aborts mutations and audit Node completes.
- `R-6` Not importing the gzip codec — Node accepts gzip requests.
- `R-7` Go CI rows only at cutover — eight commits without CI lint/test.
- `R-8` Golden logs compared per transcript — hides ordering defects.

## Open Risks

- [ ] The DigitalOcean managed-PostgreSQL certificate's SAN is uninspected (FR-12(d)); that deploy path is not live. Check before a DigitalOcean environment runs the Go image — noted in the PR (step 9).
- [ ] Hand-rolled JWT verification: an unrecorded jsonwebtoken rule becomes an auth defect — mitigated by the Node-generated verify vectors incl. mutated valid tokens (step 2) and the golden `session` file (step 6).
- [ ] The memory measurement may select 128m instead of 96m — decided at step 7.
- [ ] A stalled (accepting, never answering) ledger accumulates detached handlers, as in Node (no deadline, `@AC-52 @294`) — measured at step 7, reported as an existing defect at step 9, not fixed.
- [ ] Sibling ports (ledger, notify, ingest, config) edit the same registry files — resolved by merging `main-dev` before the cutover and before the PR merge.
- [ ] A cached pgx plan can fail once after a column-type migration (R-4) — noted in the service docs at step 9.

## Constitution Rules Touched

- `C-01` / `F-04` — honored: claims cite recon or code; runtime claims rest on probes recorded in recon § Observed.
- `C-03` — honored: the audit call forwards the header trio explicitly (D-17).
- `C-05` / `F-07` — honored: three existing keys, read per use from the watcher.
- `C-08` / `P-06` — honored: each code step has a paired test step; RED captured against a naive implementation.
- `C-10` — honored: every language-coupled surface in recon § Dependencies is updated (D-33, D-34).
- `C-13` — honored: Go fixtures in `internal/testdata/`.
- `C-14` — internal-only, stated in the product spec.
- `C-15` — honored: AC-1..AC-23 each map to a test step.
- `C-16` — see below; CHANGE items carry the sign-off.
- `C-18` — honored: copies follow the existing convention; no recorder committed; no speculative abstraction.
- `P-04` — gates approved by the session under the operator's recorded grant.
- `F-01` — honored: no migration edited; `catalog.tsv` and config migration `041` untouched.
- `F-05` — honored: the cutover step verifies its own image and healthcheck before commit.
- `F-06` — honored: direct pool stays 2.
- `F-08` — honored: registry edits are listed in the step that needs them.

## Business Rules Touched (C-16)

Sign-off for every CHANGE: session under the operator's autonomy grant, 2026-12-25 (context.md) —
changes that follow necessarily from replacing the Node runtime.

- CHANGE `@AC-1 @252` (`I/acceptance/fix-identity-ledger-test-suites.feature`) — the suite is the Go suite; the mutation check (removing single-use revocation on OAuth refresh fails a test) is kept by the rotation dbtest.
- CHANGE `@AC-3,4,5,6 @252` (`platform.feature`) — identity leaves the Node harness rules; "no test deleted" is honored by `ported-cases.tsv`.
  Non-`ported` dispositions: context.md § Ported-case dispositions.
- CHANGE `@AC-3 @175` (`platform.feature`) — identity leaves the Node leaf list.
- CHANGE `@AC-11 @274` (`platform.feature`) — logger row `winston` → `log/slog`; trace correlation kept.
- CHANGE `@AC-5 @337`, `@AC-13 @337` (`platform.feature`) — identity moves to the Go telemetry seam.
- EXTEND `@AC-6,7,21 @279`, `@AC-15 @337`, `@AC-9 @300` (`platform.feature`) — identity joins the Go healthcheck, label-wrapper and render-oracle rules.
- PRESERVE — every other rule in recon § Existing Business Rules; notably `@AC-52 @294` (no audit deadline), `@AC-1..6 @265`, `@AC-13,20 @274`, `@AC-5 @266` (UI guard keeps identity in `DB_SERVICES`), `@AC-22..24 @294` (reason labels, D-4/D-5).
