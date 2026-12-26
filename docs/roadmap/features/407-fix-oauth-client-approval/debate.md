# Debate Register: fix-oauth-client-approval

**State**: approved
**Mode**: full
**Rounds run**: 3 (round numbers continue across runs; the mode's 2–5 / 1 bounds count this run only)

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-26 | /sdd-design | 11 | 6 | 2 | 14 | 0 | yes |
| 2 | 2026-12-26 | /sdd-design | 7 | 1 | 16 | 6 | 0 | yes |
| 3 | 2026-12-26 | /sdd-design | 2 | 1 | 4 | 4 | 0 | yes |

## Settled Decisions

<!-- Status: settled → superseded by D-m (only after a user-approved REOPEN) -->
| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | The agent issues an authorization code in one place only: a new `POST /oauth/approve`, wrapped in `_legacy_only`. | `services/xstockstrat-agent/app/main.py:215-223,290-293`; `app/oauth_server.py:232` | settled |
| D-2 | 1 | The person chooses on a new session-gated UI page `/auth/oauth-approve` (not in `PUBLIC_PREFIXES`); a signed-out person goes through `/auth/login` and back, so `safeRedirect` gains exactly the `/auth/oauth-approve?` prefix. | `services/xstockstrat-ui/src/lib/server/sessionHandle.ts:82-83,145-162`; `src/lib/server/safeRedirect.ts:2-12` | settled |
| D-3 | 1 | The application name and redirect URI shown on the page travel inside the signed `txn`, and the form submits that same `txn`. The agent adds a clamped `client_name` from `GetOAuthClient`; no proto or identity change. | `packages/proto/identity/v1/identity.proto:92-97`; `services/xstockstrat-agent/app/client.py:1567-1578` | settled |
| D-4 | 1 | `POST /oauth/approve` requires an `Origin` header equal to the origin of `UI_BASE_URL`; no new env var. | `.do/app.yaml:394-397`; `deploy/homelab/compose.yml:347-349`; `docker-compose.yml:575-577` | settled |
| D-5 | 1 | `GET /oauth/callback` reads no session and issues nothing; a valid `txn` answers 302 to the approval page. The separate `state` comparison goes (`state` is inside the signature). | `services/xstockstrat-agent/app/oauth_server.py:200-245` | settled |
| D-6 | 1 | Browser binding: `/oauth/authorize` sets one cookie per request (`oauth_txn_<16 hex of bind>`, random value, `HttpOnly`, `SameSite=Strict`, `Max-Age` = lifetime, `Secure` on https, Path = path of `AGENT_PUBLIC_URL` + `/oauth/approve`); the `txn` carries `bind` = SHA-256 of the value. | `services/xstockstrat-ui/src/lib/server/ssoTxn.ts:51-57,112-114`; `.do/app.yaml:13-23` | settled |
| D-7 | 1 | The `txn` carries a signed `exp`; lifetime 600 s as a module constant (a protocol bound, not an operator setting — F-07 not engaged). `_verify_txn` stays integrity-only so a bad HMAC still counts as `bad_sig`. | `services/xstockstrat-agent/app/jwks.py:23,28`; `services/xstockstrat-ui/src/lib/server/ssoTxn.ts:7` | settled |
| D-8 | 1 | Deny answers 303 to the signed `redirect_uri` with `error=access_denied` and `state`; it needs origin and binding but no session. Every redirect after the POST is 303. | RFC 6749 §4.1.2.1 | settled |
| D-9 | 1 | Registration: a redirect URI not in `oauth.allowed_redirect_uris` is refused `400 invalid_redirect_uri`, so an empty list refuses all; the existing 503 / 403 checks keep their order. Config migration `068` is a guarded description-only update with a `.down.sql`; `scripts/config-wiring-stored.json` is regenerated; `scripts/config-heal/catalog.tsv` is left as the frozen catalog. | `services/xstockstrat-agent/app/oauth_server.py:88-137`; `services/xstockstrat-config/migrations/052_alpaca_adaptive_rate_limit_keys.up.sql:21-25`; `scripts/check-config-wiring.mjs:833-836` | settled |
| D-10 | 1 | In `oidc` the new agent route answers 404 and the approval page answers 404. | `services/xstockstrat-agent/tests/test_sso_routes.py:147-162` | settled |
| D-11 | 1 | The UI checks the `txn` HMAC (with its existing `JWT_SECRET`) and `exp` before rendering, so the app's origin never renders unsigned text; a small shared vector file pins the format for both suites. | `docker-compose.yml:510,575`; `scripts/testdata/oidc-issuer-vectors.json` | settled |
| D-12 | 2 | `POST /oauth/approve` check order: `txn` integrity (400; `malformed`/`bad_sig`/`decode`; a non-text or non-ASCII `txn` is `malformed`) → `Origin` (403 `bad_origin`) → `exp` (303 to the approval page, `expired`; a missing `exp` is expired) → binding cookie (403 `browser_mismatch`) → `decision` in `allow`/`deny` (400) → deny → session → code. No expired, unbound or denied request reaches identity. | `services/xstockstrat-agent/app/oauth_server.py:59-74`; `app/tool_metrics.py:50-52` | settled |
| D-13 | 2 | Session on the POST: no `access_token` cookie, `UNAUTHENTICATED`, an empty `user_id`, or a token that carries an `aud` claim (present, even empty) is not a session → 303 to the approval page, no code. `UNAVAILABLE` / `DEADLINE_EXCEEDED` → 503; any other failure → 500. The binding cookie is cleared only on deny and on a successful allow. The `aud` claim is read from the token payload after identity verified it (PyJWT, already a dependency); no proto or identity change. | `services/xstockstrat-identity/internal/service/tokens.go:94-122`; `services/xstockstrat-agent/app/client.py:1603-1623`; `services/xstockstrat-ui/src/lib/server/auth.ts:36-37`; `services/xstockstrat-agent/pyproject.toml:19` | settled |
| D-14 | 2 | `authorize` refuses a signed `txn` longer than 2048 characters with `400 invalid_request` and sets no cookie; the bound keeps the SSO-sealed return address under the 4,096-byte cookie limit (about 3,303 bytes at the cap). `state` is echoed only when non-empty and is no longer a separate query parameter. | `services/xstockstrat-ui/src/routes/api/auth/sso/start/+server.ts:55-66`; `src/lib/server/ssoTxn.ts:67-71` | settled |
| D-15 | 2 | HTML under `/auth/` carries `Content-Security-Policy: frame-ancestors 'none'`, set in the `page` handle (the sign-in document reaches the approval page by client navigation, so both need it). Other pages are unchanged. | `services/xstockstrat-ui/src/hooks.server.ts:43-45`; `src/routes/auth/login/+page.svelte:36` | settled |
| D-16 | 2 | The page draws two plain forms (Allow, Deny), each with hidden `txn` and `decision`, posting to an approve URL built by a UI helper that returns null for an unset or invalid `AGENT_PUBLIC_URL` (→ alert, no form). The redirect host is the emphasized fact; the name is labelled as supplied by the application. A mode-read error still renders the page. | `services/xstockstrat-ui/src/routes/(app)/accounts/authorized-apps/+page.svelte:133-141`; `src/lib/server/oauthCallback.ts:10-11`; `src/routes/auth/login/+page.server.ts:15-19` | settled |
| D-17 | 2 | `scripts/testdata/oauth-txn-vectors.json` holds four cases (valid, bad signature, expired, non-ASCII name) and the cross-service literals (`/oauth/approve`, `/auth/oauth-approve`, `txn`, `decision`, `allow`/`deny`, 2048); both suites assert against it and both CI path filters include it. | `.github/workflows/ci.yml:65,70` | settled |
| D-18 | 2 | Removed with `/auth/oauth-login`: its three route files, `oauthCallback.ts` and test, `e2e/oauth-login.spec.ts`, the `auth/oauth-login` public entry. Verification includes a named dev smoke test through the `/agent` ingress (password and SSO sign-in, allow, deny, cookie attributes). Rollout: set the allow-list first, deploy agent and UI together (agent first if not), roll back both together. | `services/xstockstrat-ui/src/lib/server/sessionHandle.ts:34`; `docs/runbooks/mcp-tools.md:105` | settled |
| D-19 | 3 | Session rule in code: after `ValidateToken` succeeds, the agent parses the same token's payload without re-checking the signature (PyJWT, as `sso_auth.py:60-64`) and refuses when an `aud` key is present or the payload does not decode; `user_id` comes only from identity's reply. Every first-party mint writes no `aud`. An empty `access_token` cookie counts as absent. | `services/xstockstrat-identity/internal/token/token.go:59-61`; `internal/service/tokens.go:81,138`; `internal/service/external.go:112`; `internal/service/oauth.go:123,153`; `services/xstockstrat-agent/app/sso_auth.py:60-64` | settled |
| D-20 | 3 | Pinned facts: `txn` fields `client_id`, `redirect_uri`, `code_challenge`, `resource`, `state`, `client_name` (strings), `exp` (integer Unix seconds), `bind` (64 lowercase hex); the agent reads wall-clock time through one patchable function; both sides treat `now >= exp` as expired; the malformed guard sits in `_verify_txn`'s `malformed` branch; `GET /oauth/callback` answers 400 for a bad `txn` and 302 to the page for a signed one (expiry is counted only on the POST); the page answers 200 with an alert for `expired`, `invalid` and `unavailable`; the cookie is deleted with the same name, Path and attributes and `Max-Age=0`; identity refusing `IssueAuthCode` for any non-outage reason answers 500 with no redirect. | `services/xstockstrat-agent/app/oauth_server.py:59-74,139-143`; `app/sso_auth.py:49-50`; `services/xstockstrat-ui/src/lib/server/ssoTxn.ts:84` | settled |

## Rejected Alternatives (locked)

<!-- Status: locked → reopened @ round N (user, context.md <ISO>) -->
| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Keep the public `/auth/oauth-login` page and add the choice to it | A public path has no `locals.session` and no refresh (`sessionHandle.ts:82-83`); a password every time; no SSO in `both`; a second sign-in form stays | locked |
| R-2 | 1 | The agent renders the approval page | Owner decision (SvelteKit screen, kit components); C-17; the agent has no HTML layer | locked |
| R-3 | 1 | The UI action issues the code by calling identity | New inter-service edge; moves authorization-server logic out of the agent; verification duplicated | locked |
| R-4 | 1 | Keep the signed request in a cookie and pass a short id in the URL | Needs a cookie at a wider Path sent on every request; cookie limits still apply; a length cap is cheaper | locked |
| R-5 | 1 | A config key for the `txn` lifetime | A seed, bound and validator for a value nobody asked to tune (C-18) | locked |
| R-6 | 1 | The UI renders the `txn` fields without checking the signature | Unsigned text would render on the app's own origin | locked |
| R-7 | 2 | Have identity report whether the token carries an audience | Needs a proto and identity change, excluded by the owner; would not run against the identity on `main` | locked |
| R-8 | 3 | Sign the `txn` JSON with `ensure_ascii=False` to leave more room for `state` | Matters only for non-Latin names near the cap; an over-long request already gets a clear 400; keeps `_sign_txn` unchanged (C-18) | locked |

## Objections

<!-- Status: open → closed @ round N (<how>) | waived @ round N (user) | reopened @ round N (user) -->
| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | The approval page has no framing protection: no `Content-Security-Policy` or `X-Frame-Options` anywhere in the UI (`hooks.server.ts:43-45`); `SameSite` does not cover a same-site sibling host. Require `frame-ancestors 'none'` from the `page` handle for HTML under `/auth/`, with a header test. | yes | closed @ round 2 (D-15) |
| O-2 | 1 | `txn` size is unbounded (`state`, `resource` unchecked at `oauth_server.py:166-167`; JSON escapes non-ASCII names); in `both` the SSO start seals the return address into a cookie (`api/auth/sso/start/+server.ts:55-66`) and fails silently past 4 KB. Require `authorize` to refuse an over-long signed `txn` with `400 invalid_request`, with a boundary test. | yes | closed @ round 2 (D-14) |
| O-3 | 1 | No defined behaviour when the UI's `AGENT_PUBLIC_URL` is unset or invalid (the guard in `oauthCallback.ts:10-11` is deleted). Keep it as a helper that returns null → alert and no form; the agent strips the same trailing slash for the cookie Path. | yes | closed @ round 2 (D-16) |
| O-4 | 1 | An identity outage on the POST becomes a silent loop (`oauth_server.py:223-226` catches everything). Only a missing or invalid session answers 303; `UNAVAILABLE` / `DEADLINE_EXCEEDED` answer 503; neither clears the binding cookie. | yes | closed @ round 2 (D-13) |
| O-5 | 1 | C-16: the wording change to `@AC-32` / `@AC-42` (feature 345, `services/xstockstrat-agent/acceptance/authelia-sso.feature:85,92`) has no recorded owner sign-off. | yes | closed @ round 1 (owner sign-off, context.md 2026-12-26) |
| O-6 | 1 | The kit `Button` `name`/`value` pass-through is unverified (kit not installed in this checkout; fails 2026-12-24). Use two forms, each with hidden `txn` and `decision`. | yes | closed @ round 2 (D-16) |
| O-7 | 1 | Pressing Allow after expiry shows raw JSON. Answer an expired POST with 303 to the approval page (which shows its expired alert), still issuing nothing and counting `expired`. | no | closed @ round 2 (D-12) |
| O-8 | 1 | Keep the shared vector file small (valid, bad signature, expired, non-ASCII name) and put the cross-service literals in it (path, `txn` parameter, `decision` field). | no | closed @ round 2 (D-17) |
| O-9 | 1 | Test gaps: no real-browser run with the binding cookie (name a dev smoke test through the `/agent` ingress, password and SSO); POST without a session keeps the cookie; deny without a session; deny carries `state`; empty clamped name falls back to `client_id`; C-13 fixtures in `tests/conftest.py`, C-12 `INVENTORY.md` row. | no | closed @ round 2 (D-18, test list in design.md) |
| O-10 | 1 | Deploy order and rollback are unwritten: both mixed states fail closed but authorization is unavailable until agent and UI match. | no | closed @ round 2 (D-18) |
| O-11 | 1 | Local compose cannot run the flow (`docker-compose.yml:517` gives the UI a container hostname as the form target). Pre-existing; record as a known limit. | no | closed @ round 2 (recorded as a known limit in design.md) |
| O-12 | 1 | Doc misses: `docs/runbooks/mcp-tools.md:112,2073`, `app/tool_metrics.py:50-52`; the rollout note must give the allow-list value, verified on dev for `local`/`both` registration. | no | closed @ round 2 (doc list in design.md) |
| O-13 | 1 | Departures to record (fails 2026-08-05): `/auth/oauth-login` is removed (recon's scope kept it; feature 391 design describes it) and "Remember me" now applies when signing in for an authorization. Needs the owner's agreement. | no | closed @ round 1 (owner agreed, context.md 2026-12-26) |
| O-14 | 1 | Small gaps: page behaviour when the mode read errors; mark the name as supplied by the application and give the host more weight; state that a `txn` is reusable within its lifetime in the same browser (the code is single-use). | no | closed @ round 2 (D-16; reuse statement in docs) |
| O-15 | 2 | The session check on the POST accepted any token identity validates; a token issued to an application must not count as the person's session (`client.py:1618-1623`; `ui/src/lib/server/auth.ts:36-37`). | yes | closed @ round 2 (D-13) |
| O-16 | 2 | Stale references the change list missed: `client.py:1606-1607` docstring, `passwordSignIn.ts:52` comment, `authorized-apps/+page.svelte:200` on-screen steps, product-spec.md Fix Scope and a missing `## Consumer Surface(s)` (C-14). | no | closed @ round 2 (added to the change list in design.md) |
| O-17 | 2 | Rollout wording must describe behaviour after the fix only: "Old agent + new UI: authorization cannot complete until the agent is updated"; "deploy the agent first" without a reason. | no | closed @ round 2 (wording adopted) |
| O-18 | 2 | Several abandoned SSO starts each leave a sealed cookie for 600 s; at the 2048 cap about five reach Node's default header limit (`ssoTxn.ts:112-121`). | no | open |
| O-19 | 2 | A non-text or non-ASCII `txn` field could answer 500 (`oauth_server.py:66-67`). | no | closed @ round 2 (D-12: counted `malformed`, 400) |
| O-20 | 2 | A failed SSO attempt loses the return address (`ssoErrors.ts:67-68`); the person restarts from the application. Pre-existing. | no | open |
| O-21 | 3 | The runbook's registration sentence must not claim the agent refuses a listed `http://` URI: the agent checks the list only; identity refuses a non-https URI (`identity/internal/service/oauth.go:24-27`). | no | closed @ round 3 (runbook text corrected in design.md) |
| O-22 | 3 | Rollout text: mark the Claude.ai URIs as to be confirmed on dev; say the list is checked at registration only; rollback leaves the list as it is. | no | closed @ round 3 (text adopted) |
| O-23 | 3 | `docs/runbooks/authelia-sso-cutover.md:150` says going back to `local` restores the built-in server at once; add a pointer to the allow-list step. | no | closed @ round 3 (added to the doc list) |
| O-24 | 3 | Facts `/sdd-spec` would otherwise guess (field types, clock, expiry boundary, vector clock, cookie deletion, empty cookie, GET callback on an expired `txn`, page statuses). | no | closed @ round 3 (D-20) |

## Reopen Petitions

<!-- Verdict: dropped (evidence not new — already on record at <ID>) | pending user | user reopened | user declined -->
| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
