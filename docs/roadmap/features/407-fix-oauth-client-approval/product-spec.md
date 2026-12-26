# Product Spec: fix-oauth-client-approval

**Type**: bug
**GitHub Issue**: none — private security advisory
**Severity**: SEV-2
**Created**: 2026-12-26

---

## Problem Statement

Applies to `identity` / `auth.mode` `local` and `both`; in `oidc` the built-in OAuth routes answer 404.

Observed, in `services/xstockstrat-agent/app/oauth_server.py`:

- After sign-in, the authorization code is issued on a `GET` and the browser is sent to the application's redirect
  URI. The person is not shown which application asks and is not asked to allow it.
- The signed authorization request (`txn`) carries no lifetime and is not tied to the browser that started it.
- With `agent` / `oauth.allowed_redirect_uris` empty (the seeded value), registration accepts any `https://`
  redirect URI.

Expected:

- A person sees the application's name and the host it will be sent back to, and the code is issued only after
  they allow it, on a same-origin `POST` that carries their session.
- An authorization request is honoured only in the browser that started it, and only for a short time.
- With an empty `oauth.allowed_redirect_uris`, registration is refused.

## Functional Requirements

- **FR-1**: An authorization code is issued only after the signed-in person allows the named application, on a
  same-origin `POST` that carries their session.
- **FR-2**: An authorization request is honoured only in the browser that started it, and only for a short time.
- **FR-3**: With an empty `oauth.allowed_redirect_uris`, registration is refused.

## Reproduction Steps

Withheld from this repository; they are in the private advisory. The regression scenarios in `acceptance.feature`
state the behaviour the fix must show.

## Root Cause Hypothesis

Known, not under investigation: the flow was built without an approval step (feature 018), and the stateless `txn`
blob was signed without an expiry or a browser-held counterpart.

## Affected Services

- `xstockstrat-agent` — the OAuth routes
- `xstockstrat-ui` — a new approval screen under `src/routes/auth/`
- `xstockstrat-config` — a migration for the registration default

## Fix Scope

- [ ] No proto changes anticipated — to confirm in design: the approval screen needs the application's name
- [ ] No database migrations anticipated in `identity`
- Config: `agent` / `oauth.allowed_redirect_uris` changes meaning when empty (refuse, not "any https"); needs a
  config migration and a rollout note for deployments that rely on open registration

(Update after investigation — remove or replace each item as needed)

## Acceptance Criteria

See `acceptance.feature` — the regression scenario(s) that must fail on the buggy behavior and pass
after the fix (Constitution **C-15**). Plus: existing tests pass; affected service(s) smoke-tested on
dev; `docs/oauth.md` (agent) and `docs/runbooks/mcp-tools.md` describe the new flow.

## Out of Scope

- Refactoring unrelated to the bug
- Performance improvements unrelated to the fix
- `auth.mode` `oidc`
- Reviewing or removing OAuth clients already registered in a deployment (an operator action)
- The production deploy defect (`docs/reports/2026-12-25-deploy-digitalocean-step-fails-hotfix-not-rolled-out-defect.md`)
