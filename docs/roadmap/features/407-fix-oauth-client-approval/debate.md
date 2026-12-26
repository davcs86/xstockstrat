# Debate Register: fix-oauth-client-approval

**State**: in-debate
**Mode**: full
**Rounds run**: 1 (round numbers continue across runs; the mode's 2–5 / 1 bounds count this run only)

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-26 | /sdd-design | 11 | 6 | 2 | 14 | 0 | yes |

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

## Objections

<!-- Status: open → closed @ round N (<how>) | waived @ round N (user) | reopened @ round N (user) -->
| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | The approval page has no framing protection: no `Content-Security-Policy` or `X-Frame-Options` anywhere in the UI (`hooks.server.ts:43-45`); `SameSite` does not cover a same-site sibling host. Require `frame-ancestors 'none'` from the `page` handle for HTML under `/auth/`, with a header test. | yes | open |
| O-2 | 1 | `txn` size is unbounded (`state`, `resource` unchecked at `oauth_server.py:166-167`; JSON escapes non-ASCII names); in `both` the SSO start seals the return address into a cookie (`api/auth/sso/start/+server.ts:55-66`) and fails silently past 4 KB. Require `authorize` to refuse an over-long signed `txn` with `400 invalid_request`, with a boundary test. | yes | open |
| O-3 | 1 | No defined behaviour when the UI's `AGENT_PUBLIC_URL` is unset or invalid (the guard in `oauthCallback.ts:10-11` is deleted). Keep it as a helper that returns null → alert and no form; the agent strips the same trailing slash for the cookie Path. | yes | open |
| O-4 | 1 | An identity outage on the POST becomes a silent loop (`oauth_server.py:223-226` catches everything). Only a missing or invalid session answers 303; `UNAVAILABLE` / `DEADLINE_EXCEEDED` answer 503; neither clears the binding cookie. | yes | open |
| O-5 | 1 | C-16: the wording change to `@AC-32` / `@AC-42` (feature 345, `services/xstockstrat-agent/acceptance/authelia-sso.feature:85,92`) has no recorded owner sign-off. | yes | closed @ round 1 (owner sign-off, context.md 2026-12-26) |
| O-6 | 1 | The kit `Button` `name`/`value` pass-through is unverified (kit not installed in this checkout; fails 2026-12-24). Use two forms, each with hidden `txn` and `decision`. | yes | open |
| O-7 | 1 | Pressing Allow after expiry shows raw JSON. Answer an expired POST with 303 to the approval page (which shows its expired alert), still issuing nothing and counting `expired`. | no | open |
| O-8 | 1 | Keep the shared vector file small (valid, bad signature, expired, non-ASCII name) and put the cross-service literals in it (path, `txn` parameter, `decision` field). | no | open |
| O-9 | 1 | Test gaps: no real-browser run with the binding cookie (name a dev smoke test through the `/agent` ingress, password and SSO); POST without a session keeps the cookie; deny without a session; deny carries `state`; empty clamped name falls back to `client_id`; C-13 fixtures in `tests/conftest.py`, C-12 `INVENTORY.md` row. | no | open |
| O-10 | 1 | Deploy order and rollback are unwritten: both mixed states fail closed but authorization is unavailable until agent and UI match. | no | open |
| O-11 | 1 | Local compose cannot run the flow (`docker-compose.yml:517` gives the UI a container hostname as the form target). Pre-existing; record as a known limit. | no | open |
| O-12 | 1 | Doc misses: `docs/runbooks/mcp-tools.md:112,2073`, `app/tool_metrics.py:50-52`; the rollout note must give the allow-list value, verified on dev for `local`/`both` registration. | no | open |
| O-13 | 1 | Departures to record (fails 2026-08-05): `/auth/oauth-login` is removed (recon's scope kept it; feature 391 design describes it) and "Remember me" now applies when signing in for an authorization. Needs the owner's agreement. | no | closed @ round 1 (owner agreed, context.md 2026-12-26) |
| O-14 | 1 | Small gaps: page behaviour when the mode read errors; mark the name as supplied by the application and give the host more weight; state that a `txn` is reusable within its lifetime in the same browser (the code is single-use). | no | open |

## Reopen Petitions

<!-- Verdict: dropped (evidence not new — already on record at <ID>) | pending user | user reopened | user declined -->
| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
