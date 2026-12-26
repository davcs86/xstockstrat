# Design: fix-oauth-client-approval

**Created**: 2026-12-26
**Rounds**: 3 (full; termination: approved)
**Approved by**: user @ 2026-12-26 — standing instruction "loop until the design is clean"; round 3 returned no blocking objection and no Floor breach (context.md)
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

### Flow (D-1, D-2, D-5)

```text
application -> GET  {agent}/oauth/authorize    validate, sign txn, length cap, set binding cookie
            -> 302  {ui}/auth/oauth-approve?txn=…   session-gated; signed out -> /auth/login -> back
            -> page: redirect host, application name, Allow form, Deny form
            -> POST {agent}/oauth/approve (txn, decision)   the only place a code is issued
            -> 303  redirect_uri?code&state   |   redirect_uri?error=access_denied&state
GET {agent}/oauth/callback: signed txn -> 302 to the approval page; no session read, no code
```

Consumer surface (C-14): the UI page `/auth/oauth-approve` (outside the three segments, no `NAV` entry, like
`/auth/login`) and the on-screen steps of `/accounts/authorized-apps`. No MCP tool changes.

### Agent (`services/xstockstrat-agent/app/`)

- **Route**: `POST /oauth/approve`, wrapped in `_legacy_only`, beside the existing routes and before the mount
  (recon: `main.py:215-223,290-295`). In `oidc` it answers 404 (D-10).
- **`get_oauth_client`** also returns `client_name` (recon: `client.py:1567-1578`; `identity.proto:92-97`). No proto
  or identity change (D-3).
- **`txn`** (D-3, D-6, D-7, D-20): fields `client_id`, `redirect_uri`, `code_challenge`, `resource`, `state`,
  `client_name` (strings), `exp` (integer Unix seconds, now + 600), `bind` (64 lowercase hex: SHA-256 of the cookie
  value). `_sign_txn` is unchanged. Name rule: keep printable characters, cut to 80, strip; empty → `client_id`.
  Lifetime 600 s is a module constant (a protocol bound; F-07 not engaged). Time is read through one patchable
  wall-clock function.
- **`authorize`**: after signing, a `txn` longer than 2048 characters answers `400 invalid_request` and sets no
  cookie (D-14). Otherwise it sets the binding cookie and answers 302 to `{UI_BASE_URL}/auth/oauth-approve?txn=…`.
  The `agent_cb` and separate `state` query parameters go.
- **Binding cookie** (D-6): name `oauth_txn_<first 16 hex of bind>`, value `secrets.token_urlsafe(32)`,
  `HttpOnly`, `SameSite=Strict`, `Max-Age=600`, `Secure` when `AGENT_PUBLIC_URL` is https, Path = path of
  `AGENT_PUBLIC_URL` (trailing slashes stripped) + `/oauth/approve`. Deleted with the same name, Path and
  attributes and `Max-Age=0`.
- **`_verify_txn`** stays integrity-only; its `malformed` branch also covers a value that is not text, not ASCII
  or has no dot (D-12, D-20). A bad HMAC still counts as `bad_sig`.
- **`GET /oauth/callback`**: bad `txn` → 400; signed `txn` (expired or not) → 302 to the approval page. The
  `state` comparison and the `state_mismatch` reason go (D-5).
- **`POST /oauth/approve`** (D-12, D-13, D-19, D-20), in this order. `PAGE` = the approval page URL for this `txn`.

  | # | Condition | Status | Body / `Location` | `oauth.txn.rejected` | Cookie cleared |
  |---|---|---|---|---|---|
  | 1 | `txn` missing, not text, not ASCII, no dot / HMAC mismatch / does not decode | 400 | `invalid_request` | `malformed` / `bad_sig` / `decode` | no |
  | 2 | `Origin` absent, `null`, or not the origin of `UI_BASE_URL` | 403 | `access_denied` | `bad_origin` | no |
  | 3 | `exp` missing or `now >= exp` | 303 | `PAGE` | `expired` | no |
  | 4 | binding cookie absent or its SHA-256 differs from `bind` | 403 | `access_denied` | `browser_mismatch` | no |
  | 5 | `decision` missing, not text, or not `allow` / `deny` | 400 | `invalid_request` | – | no |
  | 6 | `deny` | 303 | `redirect_uri` + `error=access_denied` + `state` if non-empty | – | yes |
  | 7a | no (or empty) `access_token` cookie; `ValidateToken` `UNAUTHENTICATED`; empty `user_id`; token payload carries `aud` or does not decode | 303 | `PAGE` | – | no |
  | 7b | `ValidateToken` `UNAVAILABLE` / `DEADLINE_EXCEEDED` | 503 | `server_error` | – | no |
  | 7c | `ValidateToken`, any other failure | 500 | `server_error` | – | no |
  | 8a | `IssueAuthCode` `UNAVAILABLE` / `DEADLINE_EXCEEDED` | 503 | `server_error` | – | no |
  | 8b | `IssueAuthCode`, any other failure | 500 | `server_error` | – | no |
  | 9 | code issued | 303 | `redirect_uri` + `code` + `state` if non-empty | – | yes |

  `user_id` comes only from identity's reply. The outage pair is the tuple already used at `oauth_server.py:252`,
  lifted to a module constant. One helper builds both application redirects.
- **Registration** (D-9): a redirect URI not in `oauth.allowed_redirect_uris` answers `400 invalid_redirect_uri`
  ("redirect_uri not in allowlist"); an empty list refuses all. The earlier 400 / 503 / 403 checks keep their order
  (recon: `oauth_server.py:88-137`).
- **Reject reasons** documented at `tool_metrics.py:50-52`: `malformed | bad_sig | decode | expired | bad_origin |
  browser_mismatch`.

### UI (`services/xstockstrat-ui/src/`)

- **`lib/server/oauthApproval.ts`** (D-11, D-16): `readOauthTxn(raw, now)` checks the HMAC with `JWT_SECRET`
  (timing-safe), then `exp` (`now >= exp` is expired), and returns the application name and
  `new URL(redirect_uri).host`, or `expired` / `invalid`. `agentApproveUrl(AGENT_PUBLIC_URL)` returns
  `${base}/oauth/approve`, or null for an unset or non-http(s) value (the rule of `oauthCallback.ts:10-11`).
- **`routes/auth/oauth-approve/+page.server.ts`** (load only): 404 in `oidc`; a mode-read error still renders;
  status `ok` | `expired` | `invalid` | `unavailable`, HTTP 200 in each case; only `ok` carries `txn` and the
  approve URL. The route is not in `PUBLIC_PREFIXES`, so the session handle gates it and returns a signed-out
  person after sign-in (recon: `sessionHandle.ts:21-38,82-83`).
- **`+page.svelte`**: the standalone card layout; the redirect host is the emphasized fact; the name is labelled as
  supplied by the application; two plain forms (`method="POST" action={approveUrl}`), each with hidden `txn` and
  `decision`, kit `Button type="submit"`; any other status shows an `Alert` and no form. Works without JavaScript.
- **`hooks.server.ts`** `page` handle: HTML under `/auth/` carries
  `Content-Security-Policy: frame-ancestors 'none'` (D-15).
- **`safeRedirect.ts`** gains exactly the prefix `/auth/oauth-approve?` (D-2).
- **Removed** (D-18): `routes/auth/oauth-login/` (three files), `lib/server/oauthCallback.ts` and its test,
  `e2e/oauth-login.spec.ts`, the `auth/oauth-login` entry in `PUBLIC_PREFIXES`.
- **Texts**: `routes/(app)/accounts/authorized-apps/+page.svelte:200` ("Sign in if asked, then choose Allow; …"),
  the comment at `lib/server/passwordSignIn.ts:52`.

### Config

- Migration `068_agent_redirect_allowlist_description.{up,down}.sql`: guarded description-only `UPDATE` for
  `agent` / `oauth.allowed_redirect_uris` (recon: pattern `052_…up.sql:21-25`). New text: "Comma-separated exact
  redirect URIs that may register; empty = registration is refused". No value or default change.
- Regenerate `scripts/config-wiring-stored.json`; `scripts/config-heal/catalog.tsv` stays (frozen catalog).

### Shared vectors (D-17)

`scripts/testdata/oauth-txn-vectors.json`: `key`, `now`, the literals `/oauth/approve`, `/auth/oauth-approve`, `txn`,
`decision`, `allow` / `deny`, `2048`, and four cases (valid, bad signature, expired, non-ASCII name). Each suite uses
the file's own `key` and `now`. Both CI path filters include the file (recon: `ci.yml:65,70`).

### Tests

| Scenario | Agent pytest | UI |
|---|---|---|
| AC-1 | `GET /oauth/callback` with a session: 302 to the page, `issue_auth_code` not awaited | Playwright: host, name, both buttons |
| AC-2 | authorize then approve: 303 with `code` and `state` | Playwright (also without JavaScript): Allow posts `txn`, `decision=allow` |
| AC-3 | deny: `error=access_denied` and `state`, no code; also without a session | Playwright: Deny posts `decision=deny` |
| AC-4 | cookie absent, and cookie of another request: 403 | – |
| AC-5 | clock past `exp`: 303 to the page, `expired` counted, no code | vitest and Playwright: expired alert, no form |
| AC-6 | `Origin` absent, `null`, foreign: 403 | – |
| AC-7 | empty list: 400, `register_oauth_client` not awaited | – |

Further agent tests: one case per row of the approve table (status, error, reason counter, `Set-Cookie` presence,
`issue_auth_code` await count); `aud` of `""`, the agent URL and null refused, no `aud` accepted with identity's
`user_id`; malformed `txn` on POST and GET; name clamp and fallback; length boundary 2045 accepted / 2049 refused;
two concurrent requests; cookie attributes for a public URL with and without a trailing slash; `bad_sig` still
counted; the new route in the `oidc` 404 list; register → authorize → approve → token in `local` and `both`.
Fixtures (C-13) in `tests/conftest.py`: the example client, a start-an-authorization helper, a `session_token`
helper.

Further UI tests: vitest — vectors, `agentApproveUrl`, load in `oidc` and with a mode-read error, `safeRedirect`
accept and reject cases, the sealed SSO cookie for a 2048-character `txn` stays under 4,096 bytes. Playwright — the
signed-out round trip, the frame header on `/auth/login` and `/auth/oauth-approve`, axe and 390 px checks moved to
the new page, `nojs.spec.ts` rewritten. Fixtures (C-12): `signOauthTxn` in `e2e/helpers/auth.ts` with an
`INVENTORY.md` row.

Named verification on dev, through the `/agent` ingress: password sign-in from signed out (connect, allow, call a
tool); SSO sign-in on a deployment in `both`; deny once; the cookie has Path `/agent/oauth/approve` and `Secure`.

### Docs

- Agent: `docs/oauth.md` (routes, flow, "five `/oauth/*` routes", a `txn` is reusable within 600 s in the same
  browser while each code is single-use), `CLAUDE.md` (OAuth section, key row), `docs/context-constitution.md`
  (AGENT-6), module and `validate_token` docstrings.
- `docs/runbooks/mcp-tools.md`: route row, flow steps 2–4, the route count, the Claude Code refusal text, the key
  table row, and a rollout subsection:
  1. Set `agent` / `oauth.allowed_redirect_uris` first, to the exact https redirect URIs in use. The list is checked
     at registration only. The Claude.ai URIs documented for `oidc` connectors are the candidate; confirm them on
     dev (compare with `SELECT DISTINCT unnest(redirect_uris) FROM identity.oauth_clients;`, then register a
     connector and expect 201).
  2. Deploy the agent and the UI together; if that is not possible, the agent first. With mixed versions
     authorization cannot complete until both are updated.
  3. Check: registration answers 201, the page names the application and its host, Allow connects, a tool call
     succeeds; repeat with Deny.
  4. Restart an authorization that was in progress during the deploy from the application.
  5. Rollback: both together; leave the allow-list as it is; the migration can stay.
  Limits: local `docker compose` cannot run this flow; if single sign-on fails during an authorization, start again
  from the application.
- `docs/runbooks/authelia-sso-cutover.md:150`: a pointer to the allow-list step.
- UI: `CLAUDE.md`, `docs/patterns/frontend-auth.md`, `docs/patterns/nextjs-frontends.md`.
- `docs/patterns/config-governance.md:1281` (the new description, verbatim).
- `product-spec.md`: Fix Scope settled; `## Consumer Surface(s)` added.

## Rejected Alternatives

- `R-1` Keep the public `/auth/oauth-login` page and add the choice to it — no session or refresh on a public path,
  a password every time, no SSO in `both`.
- `R-2` The agent renders the approval page — owner decision (SvelteKit, kit components), C-17, no HTML layer.
- `R-3` The UI action issues the code by calling identity — new edge, authorization-server logic leaves the agent.
- `R-4` Signed request in a cookie, short id in the URL — wider cookie Path, limits still apply; a cap is cheaper.
- `R-5` A config key for the `txn` lifetime — a seed, bound and validator nobody asked for (C-18).
- `R-6` The UI renders `txn` fields without checking the signature — unsigned text on the app's origin.
- `R-7` Identity reports whether the token carries an audience — proto and identity change, excluded.
- `R-8` Sign the JSON with `ensure_ascii=False` — no shown need; keeps `_sign_txn` unchanged.

## Open Risks

- [ ] The real-browser path (the `Strict` cookie on the form post after a sign-in round trip, through the ingress)
  is proven only by the named dev verification — final step.
- [ ] The allow-list value for Claude.ai is unverified for `local` / `both` registration — rollout step 1 on dev.
- [ ] O-18: several abandoned SSO starts within ten minutes can exceed the request-header limit (about five at the
  2048 cap, about eleven for an ordinary request); recovers by itself — accepted, documented.
- [ ] O-20: a failed SSO attempt loses the return address; the person restarts from the application — accepted,
  documented in the rollout limits.
- [ ] A person deactivated while their access token is still valid can approve until it expires (existing identity
  behaviour: neither `ValidateToken` nor `IssueAuthCode` reads the active flag); identity is out of scope here.
- [ ] The session rule relies on identity never writing `aud` into a first-party token (pinned by identity's tests
  and `@AC-1 @feature-394`); the identity on `main` was not read.
- [ ] Starlette form behaviour was read at a newer version than the locked one; the malformed-input tests settle it.
- [ ] Local compose cannot run the flow (`docker-compose.yml:517`); pre-existing, unchanged.
- [ ] Migration number `068` may be taken first by PR #1726; use the next free number at merge.

## Constitution Rules Touched

- `C-01` / `F-04` — honored by: every claim cites recon or code read in the debate; D-20 pins what the spec would
  otherwise guess.
- `C-05` — honored by: no new key; the existing key's description changes through a new migration.
- `C-07` / `F-01` — honored by: migration `068`, `041` untouched.
- `C-08` / `P-06` / `C-15` — honored by: every `@AC-1..7` has a failing-first test at the layer that owns it.
- `C-10` — honored by: the page is reached by redirect, not from the shell; every reference to the removed page is
  on the change list.
- `C-12` / `C-13` — honored by: fixtures in `e2e/helpers/auth.ts` + `INVENTORY.md`, and `tests/conftest.py`.
- `C-14` — honored by: `## Consumer Surface(s)` names the page; it has its own steps.
- `C-16` — honored by: see below; the change is signed off.
- `C-17` — honored by: kit components only, tokens only, two labelled buttons, axe and 390 px checks.
- `C-18` — honored by: one new route per side, one helper module, no new key, env var, edge or proto.
- `F-07` — honored by: the 600 s lifetime and 2048 cap are protocol bounds, like the existing JWKS and code
  lifetimes; no operator setting is hardcoded.
- `P-01` / `P-02` / `P-04` — honored by: three mediated rounds; register in debate.md; approval recorded.

## Business Rules Touched (C-16)

- CHANGE `@AC-32` "Both mode keeps the built-in OAuth server for MCP"
  (`services/xstockstrat-agent/acceptance/authelia-sso.feature:85`) — gains the allow-list precondition and the
  allow step; signed off by user @ 2026-12-26 (context.md).
- CHANGE `@AC-42` "Local-mode MCP keeps the built-in OAuth server" (`…/authelia-sso.feature:92`) — same; signed off
  by user @ 2026-12-26 (context.md).
- EXTEND `@AC-43` "Oidc mode rejects legacy tokens and routes" — the new route and page answer 404 in `oidc`.
- EXTEND `@AC-9` (feature 147) "The agent OAuth txn round-trips signed with JWT_SECRET" — same key and format, more
  fields.
- EXTEND `@AC-47` (feature 294) "OAuth transaction rejects … are recorded" — `bad_sig` unchanged; `expired`,
  `bad_origin`, `browser_mismatch` added; `state_mismatch` no longer occurs.
- EXTEND `@AC-20` (feature 345, platform) "MCP connector setup is documented" — gains the allow-list and approval.
- PRESERVE `@AC-3` (319), `@AC-4` (247) — the 503 checks stay ahead of the list check.
- PRESERVE `@AC-5` / `@AC-10` (273) — no new stub call; existing deadlines kept.
- PRESERVE `@AC-41` (294) — the new reasons are a closed set with no identifier.
- PRESERVE `@AC-57` / `@AC-58` / `@AC-59` (345, ui) — the shared origin helper is not changed.
- PRESERVE `@AC-9` (394), `@AC-4` / `@AC-5` (265) — identity is unchanged.
