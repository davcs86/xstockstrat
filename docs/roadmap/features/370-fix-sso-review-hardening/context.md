# Context Log: fix-sso-review-hardening

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-28 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-11-28-sso-review-hardening-nits-defect.md` (Issues disabled): SSO review hardening nits on shipped feature 345.
- Source: the independent security review of PR #1637 (345). Owner request 2026-11-28: "fix all nits" (items 4–8), relayed by the coordinating session.
- Severity: SEV-3 (environment dev: 345 is `code-completed`, not promoted). Config-only: no.
- Routed to SDD path (Track C): `docs/runbooks/bug-triage.md` § Quick-Start, "found via code review".
- Created: feature.md, product-spec.md, acceptance.feature (AC-1..AC-10), context.md, status.md (`draft`).
- Affected services: xstockstrat-ui, xstockstrat-identity, xstockstrat-agent.
- Root cause hypothesis: defense-in-depth checks omitted in 345; each is local. Every item was re-verified against `origin/main-dev@df9532c` before triage.
- Recommended design depth: **full** → `/sdd-design fix-sso-review-hardening` (rubric: ≥2 affected services). The runbook makes the design step optional (Track C step 3). It was not run: the coordinator specified each fix, and item 6's design fork was decided by the coordinator (below).
- Development branch: `claude/345-sso-security-nits`, not `feature/<slug>` — the brief requires one harness branch and one PR to `main-dev`.

### Decisions
- **Item 6 binding (coordinator decision 2026-11-28 under the owner's standing authority)**: the link txn seals SHA-256 of the session's `refresh_token` (identity's `token_hash`). At `/accounts/api/sso/link`, a session with fewer than 600 + 60 s left on its access token is rotated first and the rotated cookies are set on the response; confirm compares the hash in constant time against the live `refresh_token`. Guard: if the access-token TTL (`expires_at − issued_at`, i.e. `identity/jwt.access_ttl_seconds`) is under 660 s, link start fails closed (`503 {"error":"failed"}`, log `sso_link_refused` reason `access_ttl_too_short`); no weaker fallback.
  - Rejected: plain hash with no pre-rotation (a middleware rotation inside the 600 s window refuses the link: 10–20 % false refusals); a stable session id (`sid` claim + `refresh_tokens` column carried across rotation: identity migration, disproportionate for a nit).
  - **TTL coupling**: the guarantee needs access TTL ≥ `TXN_TTL_S` + `ACCESS_TOKEN_REFRESH_THRESHOLD_SECONDS` (660 s; default 900 s).
- **Middleware rotation forwards the new cookies (own call, needed by item 6)**: when the middleware rotates a session, the forwarded request's `cookie` header carries the rotated `access_token`/`refresh_token`. Otherwise the handler sees the revoked refresh token and the link start's pre-rotation fails for a request in the last 60 s of the token.
- **Item 4 scope**: identity headers are stripped on every middleware path that forwards, including the public early returns (SSO, logout, health, login page). Matcher-excluded paths are out of scope (middleware does not run there).
- **Item 7 path**: `sso_link` → `Path=/accounts/api/sso`. Cookies set with `Path=/` before deploy expire within 600 s.

## Session 2026-11-28 — sdd-spec

- Generated implementation-spec.md with 6 steps. Status draft → implementation-ready (product-spec review and design not run: neither is a Track C gate in `docs/runbooks/bug-triage.md`; recorded here).
- Key codebase findings:
  - The three header-copy sites are `middleware.ts:72,113,129`; four early returns forward the request untouched.
  - Only `GET /accounts/api/sso` and `POST /accounts/api/sso/confirm` read `sso_link`.
  - No session id survives `RefreshToken` rotation (both tokens rotate; the JWT carries no `sid`), hence the pre-rotation design.

## Session 2026-11-28 — sdd-execute (sequential, one integration PR)

- Mode entry: the coordinator's brief (one branch, one PR to `main-dev`, coordinator merges) stands in for the sequential confirmation.
- Pass condition (stated before Step 1): every item has a test that fails on `origin/main-dev@df9532c` and passes after its fix. Then green UI typecheck, lint, `lint:dup`, test:unit and Playwright `chromium` + `chromium-sso`; identity `pnpm test` + lint; agent `pytest` + ruff.
- RED → GREEN per step:
  - Step 1: 10 failed (forged headers forwarded on every path, rotated cookies not forwarded) → middleware 49/49.
  - Step 2: 4 failed (`local`/absent served both RPCs); UI callback "sso disabled" → `inactive` failed → identity 219/219; UI 55/55.
  - Step 3: 9 failed (link/confirm) + 3 failed (callback carry) → 125/125.
  - Step 4: 11 failed (txn cookie kept on failure, `sso_link` `Path=/`) → 800/800.
  - Step 5: 3 failed (`use` `enc`/""/`SIG` accepted) → agent 1038 passed.
- Final runs:
  - UI: tsc clean; lint 0 errors; jscpd 0 clones; vitest 1144 passed / 2 skipped; `pnpm build` ok; Playwright `chromium` + `chromium-sso` 756 passed.
  - Identity: 219/219, lint 0 errors.
  - Agent: 1038 passed, ruff clean.
- `[WebServer] ECONNRESET` lines appear throughout the e2e log. They are pre-existing: an unmodified `main-dev` build logs 62 over the same specs.
- Deviations: see the implementation-spec Deviation Log. That includes the e2e fixture change landing one commit after Step 3.
- Durable suites (C-16): no existing `@AC-*` contradicts the fixes; AC-1..AC-10 are promoted at launch by `/sdd-archiver`.

## Session 2026-11-30 (CI: feature status automation)

- Promotion PR #1648 merged to main
- Feature promoted and committed: f2ec333aa1bb6888af655faf03c1dee359627234
- Status updated: `code-completed` → `launched`
- Launched date: 2026-11-30
