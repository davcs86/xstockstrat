# xstockstrat-identity — Constitution Findings

Defects and drift surfaced by `/context-constitution` on 2026-07-24; refreshed 2026-09-02 (branch
`claude/loaded-plugins-list-d120nl` @ `82a0549`); re-verified 2026-10-14 (branch `ccr-fe84109f-0lwin8` @ `09ec8d9`); refreshed 2026-10-19 (branch `ccr-c386317f-6vt6t6` @ `a914f69` — line hints re-stamped; all findings re-checked still open); refreshed 2026-11-04 (branch `ccr-d09db3b6-ao7ybn` @ `9892b61` — refresh-rotation row resolved (hotfix #1262), +2 latent bugs (no `is_active` check on the auth-code path, empty `aud` on refresh), `eleven methods` row narrowed, impl-test report's identity half closed); refreshed 2026-11-04 (branch `ccr-d09db3b6-ao7ybn` @ `0a3d508` — +1 doc-lie (JWT secret attributed to config), 1 row resolved); refreshed 2026-11-10 (branch `main-dev` @ `3b0fa6ab` — 5 doc-lie rows resolved (CLAUDE.md Dependencies/Migrations, `package.json`, `authz.ts` header), banner/env row narrowed to the env block; line hints re-stamped); last refreshed 2026-12-02 (`ccr-0ad176f2-oqusnc` @ `4d1acf3`); open rows re-pointed to the Go service 2026-12-25 (feature 394; paths under `src/` in the resolved and older entries are the Node.js service's, last present at `0db7a791`). For triage/fixing, not
governance. Repeated defects (dead `middleware/propagation.ts`, Node-20 drift) live in the root
findings log.

## Documentation that lies (docs claim behavior the code lacks)

*None open.* The env-block row (`LEDGER_ENDPOINT`, `DB_POOL_MAX` missing) was resolved 2026-12-25 by feature 394.

## Latent bugs (looks broken, not merely non-obvious)

| Issue | Impact | Evidence |
|---|---|---|
| **A user deactivated inside the 60 s auth-code window can still redeem the code** (found 2026-11-04) — [`auth-code-redeemable-after-deactivation`](../../../docs/reports/2026-12-25-identity-auth-code-redeemable-after-deactivation-defect.md) | A just-deactivated account receives an access token and a refresh token. | `internal/repository/oauth.go#AuthCode`, `internal/repository/sessions.go#RedeemAuthCode` (no `is_active`); contrast `#RotateRefreshToken` |
| **`RefreshOAuthToken` mints `aud: ""` when `resource` is absent** (found 2026-11-04) — [`refresh-oauth-empty-audience`](../../../docs/reports/2026-12-25-identity-refresh-oauth-empty-audience-defect.md) | A client that omits `resource` on refresh gets a token the agent edge rejects. | `internal/service/oauth.go#RefreshOAuthToken` vs `#ExchangeAuthCode` |
| **`UpdatePassword` leaves the new password in place, unaudited, when the session revocation fails** (found 2026-12-25) — [`update-password-revoke-failure-unaudited`](../../../docs/reports/2026-12-25-identity-update-password-revoke-failure-unaudited-defect.md) | The admin sees INTERNAL, the password has changed, old sessions stay valid and no event records it. | `internal/service/admin.go#UpdatePassword` |
| **An audit append in flight at a shutdown can be lost without a log line** (found 2026-12-26, low; feature 402) | The link audit runs in its own goroutine that nothing waits for, and the 3 s append limit equals the graceful-stop limit. One event of an unlucky deploy is missing; an admin caller can see an error for a committed change. | `internal/service/external.go#LinkExternalIdentity`; `cmd/server/main.go#telemetry.StopServer` |
| **An audit event is filed under the user id as the caller wrote it** (found 2026-12-26, low; feature 402) | PostgreSQL accepts an uppercase or braced UUID, so such a call changes the user but its event has another `stream_key`: a read of `user:<id>` misses it. The UI and the agent send the stored form. | `internal/service/admin.go#SetUserRoles`, `#SetUserActive`, `#UpdatePassword`; `internal/service/metadata.go#AdminUpdateUserMetadata` |
| **`LinkExternalIdentity` compares the owner as raw text** (found 2026-12-25) — [`link-owner-raw-text-comparison`](../../../docs/reports/2026-12-25-identity-link-owner-raw-text-comparison-defect.md) | An upper-case UUID of the account that owns the link is answered `account already linked`. | `internal/repository/links.go#InsertLink` |

## Open questions (unresolved *why* — needs a maintainer)

- Should `AdminUpdateUserMetadata` get `SetUserActive`'s last-admin / token-revoke semantics? It has neither — status: **open**
- `RefreshOAuthToken` bumps `last_used_at` then immediately revokes the row, and the successor does not copy it to the new token — intended? — status: **open**
- `IssueSessionForUser` mints a first-party session for any body `userId` with no server-side proof of a prior `ResolveExternalIdentity`, and does not apply `BlockedDefaultAdmin` (Link does, through `checkPassword`) — is "UI SAN = full impersonation authority" the accepted trust model? (found 2026-12-02; `internal/service/external.go#IssueSessionForUser`) — status: **open**
- In `auth.mode = oidc` the built-in OAuth backend (`IssueAuthCode`, `ExchangeAuthCode`, `RefreshOAuthToken`, `RegisterOAuthClient`) and first-party `RefreshToken` have no mode check — is enforcement agent-side only, and is refresh deliberately left open so SSO-minted sessions can refresh? (found 2026-12-02) — status: **open**

## Resolved

- **Resolved 2026-12-26 (feature 402)** — **admin and link audit events never reached the ledger**, and a stuck ledger would have held admin replies once they did. The Node.js client left the `metadata` map out of `AppendEventRequest`, so its encoder refused every event, and the Go port kept that. The Go client now sends them, with a 3-second limit and no e-mail address. [`audit-events-never-delivered`](../../../docs/reports/2026-12-25-identity-audit-events-never-delivered-defect.md), [`audit-stalled-ledger-parks-handlers`](../../../docs/reports/2026-12-25-identity-audit-stalled-ledger-parks-handlers-defect.md)
- **Resolved 2026-12-25 (feature 394)** — `adminGate`'s INTERNAL "missing metadata" question is moot: grpc-go always gives the handler metadata.

## Resolved (2026-09-16 security audit)

- **Default seed admin (`admin@localhost` / `admin`) authenticated in production.** Migration
  `002_seed_admin` seeds a known bcrypt hash of `"admin"` into **every** environment (the db-migrator
  runs it in prod), and the "rotate in production" comment relied on manual action. Migration 002 is
  applied and immutable, so the fix is a code guard: `authenticateUser` now refuses any account still
  carrying the committed seed hash when `APPLICATION_ENV === 'production'` (`isBlockedDefaultAdmin`),
  forcing an operator to rotate it via `scripts/manage-users.py reset-password` before the default
  admin can log in. Dev/staging keep the convenience login. Covered by
  `internal/credential/password_test.go`; the guard is `internal/credential/password.go#BlockedDefaultAdmin`.
- **RESOLVED 2026-11-04 — `CLAUDE.md` Ports "exposes all **eleven** methods" and lists 11.** The claim is gone: `CLAUDE.md` now says the server exposes "every `IdentityService` method, including …" (`grep -c eleven` = 0 in the file now and at both prior commits).
- **RESOLVED 2026-11-10 — `CLAUDE.md` Dependencies table had no ledger row.** It now lists `xstockstrat-ledger` (`gRPC AppendEvent` via `LEDGER_ENDPOINT`, best-effort admin-mutation audit, `src/grpc/ledgerAudit.ts`).
- **RESOLVED 2026-11-10 — `CLAUDE.md` Database/Migrations stopped at `005_drop_api_keys`.** `CLAUDE.md` now lists `006_user_metadata` (`phone`, `display_name`, `metadata` JSONB).
- **RESOLVED 2026-11-10 — `package.json` description advertised "API key" management.** `services/xstockstrat-identity/package.json` `description` is now "Auth, JWT, OAuth, and user management".
- **RESOLVED 2026-11-10 — `src/grpc/authz.ts` header said body `user_id` is read only by `ListAuthorizedApps`/`RevokeAuthorizedApp`.** The header (~L2-4) now adds "and the admin-gated RPCs, where it names the target user (IDENTITY-10)".
- **RESOLVED 2026-11-10 — ⚠ `CLAUDE.md` Dependencies said config supplies "JWT secrets".** The row now reads "Live config (token TTLs; the JWT secret is env-only, IDENTITY-1)".
- **Resolved 2026-12-02** — row was already marked RESOLVED in place; moved out of the open table. *Was:* **RESOLVED (hotfix #1262, feature 265; verified 2026-11-04) — `rotateRefreshToken` is now transactional and single-use** (`pool.connect` → `BEGIN` → a conditional claim `UPDATE … WHERE rt.revoked_at IS NULL AND expires_at > NOW() AND u.is_active = true` → the successor insert via `issueRefreshToken(…, client)` in the same transaction → `COMMIT`/`ROLLBACK`; report sidecar `resolved`; IDENTITY-13). Original finding: ⚠ **security, unverified** — `refreshOAuthToken` revokes the presented token and inserts the new one in separate non-transactional pool queries; the SELECT has no `FOR UPDATE` and the revoke does not check `revoked_at IS NULL`. — A crash between revoke and insert leaves the user with no refresh token; two concurrent refreshes of one token can both succeed (rotation double-spend). Not yet reproduced. — `src/grpc/identityServiceImpl.ts#refreshOAuthToken`
- **Resolved 2026-12-02** — row was already marked RESOLVED in place; moved out of the open table. *Was:* Config key `identity.jwt.secret` listed as consumed ("resolved from secret store") — Secret comes from `process.env.JWT_SECRET` only; code comments that secrets are NOT in config — `CLAUDE.md` § Config Keys Consumed vs `identityServiceImpl.ts#jwtSecret` (~L112-119) — ✓ **RESOLVED** (2026-08-02 refresh) — CLAUDE.md § Config Keys Consumed (~L77) now states the JWT signing key is read from `JWT_SECRET` env, not a config key (IDENTITY-1)
- **Resolved 2026-12-02** — feature 319 (`2b2dec9`): `src/grpc/identityServiceImpl.ts#revokeToken` calls `verify(token, secret, { ignoreExpiration: true, algorithms: ['HS256'] })`. The report sidecar still reads `triaged`. *Was:* ⚠ **security** — `revokeToken` decodes the token **without verifying the signature** and revokes all refresh tokens for the decoded `user_id`, returning `success:true` for empty/garbage tokens. This allows revoking any known user's sessions from an unsigned/forged token (a logout-DoS). Is accepting an unverified `user_id` to revoke sessions an accepted trade-off, or should it verify (allowing expired-but-signed only)? `identityServiceImpl.ts#revokeToken` (~L279-296) — status: **open** (note: the new `updatePassword`/`setUserActive` sidestep it by revoking on the target `user_id`)
- **Resolved 2026-12-02** — `src/grpc/identityServiceImpl.ts#validateToken` passes `{ algorithms: ['HS256'] }`. *Was:* `jwt.verify(token, secret)` pins no `algorithms` list — intentional reliance on jsonwebtoken's HMAC-only default for string secrets, or should `algorithms:['HS256']` be pinned? `identityServiceImpl.ts#validateToken` (`(jwt as any).verify(` ~L218) — status: **open**

## Filed as defect reports (2026-10-19)

The open rows above were re-verified against `1302e6d` and recorded as `docs/reports/` defects
(status sidecar `open`) for `/sdd-triage --from-report`. A row stays here until its report is resolved.

| Report | Title |
|---|---|
| `2026-10-19-identity-claude-md-drift-defect` (pruned 2026-11-10; `git show adf411c3:docs/reports/2026-10-19-identity-claude-md-drift-defect.md`) | Identity CLAUDE.md and package metadata misdescribe the RPC surface, deps and migrations |
| `2026-10-19-identity-refresh-rotation-not-atomic-defect` (pruned 2026-11-04; git show 9892b610:docs/reports/2026-10-19-identity-refresh-rotation-not-atomic-defect.md) | Refresh-token rotation is not atomic (double-spend and lost-token window) — **resolved (hotfix #1262; verified 2026-11-04)** |
| `2026-10-21-identity-auth-code-race-defect` (pruned 2026-11-04; git show 9892b610:docs/reports/2026-10-21-identity-auth-code-race-defect.md) | ExchangeAuthCode race — fixed in code by `redeemAuthCode` (feature 265); report `triaged` (added to this table 2026-11-04) |
| [`2026-10-19-identity-revoketoken-unverified-decode-defect`](../../../docs/reports/2026-10-19-identity-revoketoken-unverified-decode-defect.md) | RevokeToken trusts an unverified JWT and revokes all of the decoded user's sessions — **resolved (feature 319: RevokeToken verifies the signature, HS256, ignoreExpiration)** |
| `2026-10-20-node-impl-test-suites-never-load-impl-defect` (pruned 2026-11-04; git show 9892b610:docs/reports/2026-10-20-node-impl-test-suites-never-load-impl-defect.md) | identity and ledger unit suites never load the service implementation (impl tests pass vacuously; found 2026-10-20) — **identity half no longer reproduces (verified 2026-11-04: `identityServiceImpl.test.ts` imports the impl in a `before()` and asserts it; triaged, feature 252)** |
| [`2026-10-28-node-leaf-c8-check-coverage-unenforced-defect`](../../../docs/reports/2026-10-28-node-leaf-c8-check-coverage-unenforced-defect.md) | Node-leaf c8 `--lines 40` is declared but never enforced (no `--check-coverage`) → fix: feature 324 |

---
_Surfaced by [context-forge](https://github.com/davcs86/agent-plugins). Defects to action, not rules. Re-run `/context-constitution` to refresh._
