# Context: fix-sso-review-hardening  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (1), fails.md (1) — see the 2026-12-02 entries keyed `fix-sso-review-hardening`.
**Scenario promotion (C-16)**: No durable suite carried `@feature-370`: the archiver creates three new suites from archive/370-promote-*.feature (ui AC-1,2,3,5-9; identity AC-4; agent AC-10).
**Pruned artifacts**: product-spec.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/370-fix-sso-review-hardening/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: `2026-11-28-sso-review-hardening-nits-defect` (`git show a47de0e9:docs/reports/2026-11-28-sso-review-hardening-nits-defect.md`).
**Open threads**: PLAT-4 (and PLAT-5) still credit nginx/edge with stripping identity headers; route to /context-constitution to name the UI middleware as the strip point (matcher-excluded paths uncovered). Items 4, 5, 7 and 8 have no recorded live check, and production Link SSO needs jwt.access_ttl_seconds ≥ 660 at the deferred prod bring-up.

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

Source note: I have no Bash, so I could not run `git show`. I read the working-tree copies under `/home/user/xstockstrat/docs/roadmap/features/370-fix-sso-review-hardening/`. The `@a47de0e9` line cites below are working-tree line numbers. Before you write anything, check that the working tree matches `origin/main-dev`. For the same reason I could not read `origin/ccr-653f19e0-5me0th`, so its 345 ledger entries are unchecked (see Ledger candidates).

**What (in hindsight)**: An independent security review of feature 345 (Authelia SSO, PR #1637) left five "nit, not exploitable today" items. The owner asked for all of them to be fixed on 2026-11-28. They shipped as one Track C bug fix: one harness branch (`claude/345-sso-security-nits`), one PR to `main-dev` (#1641 / `2d80213`), promoted in #1648 on 2026-11-30 (context.md 2026-11-28 triage; 371 implementation-spec.md:101). The UI middleware now drops forged identity headers and passes rotated cookies on to the handler. Identity's SSO RPCs refuse in `local`. Link SSO is bound to the live session. SSO cookie hygiene is fixed, and the agent's JWKS skips keys whose `use` is not `sig`. The only change with real design weight was item 6.

**Why (irrecoverable rationale, including operator rulings)**:
- **Item 6 was decided by the coordinator on 2026-11-28, under the owner's standing authority. No design phase ran** (context.md 2026-11-28 triage, lines 16, 20). The link txn seals SHA-256 of the session's `refresh_token`. At link start, a session whose access token has less than 600 + 60 s left is rotated first. If the access-token TTL is under 660 s, link start fails closed, with **no weaker fallback**. Why this approach: no session id survives `RefreshToken` rotation (both tokens rotate and the JWT has no `sid`), so the refresh-token hash is the only per-session handle that needs no identity migration (context.md sdd-spec, line 33).
- **TTL coupling**: the guarantee holds only if access TTL ≥ `TXN_TTL_S` (600) + `ACCESS_TOKEN_REFRESH_THRESHOLD_SECONDS` (60) = 660 s. The default is 900 (context.md:22).
- **The TTL is read from the token itself, not from config**: link start computes `expires_at − issued_at` from the access token rather than reading `identity/jwt.access_ttl_seconds`. This is why the fix needed no config-key change (product-spec.md@a47de0e9:47-48).
- **The middleware passes rotated cookies on (own call, needed by item 6)**: without it, a request in the last 60 s of a token reaches the link handler carrying the refresh token that identity has just revoked, and the link's pre-rotation fails (context.md:23). That is why Step 1 had to come before Step 3 (implementation-spec.md@a47de0e9:14-15, 24).
- **Item 4 scope**: identity headers are stripped on every middleware path that forwards a request, including the public early returns (SSO, logout, health, login page). Paths the matcher excludes (`api/auth/login`, `api/auth/refresh`, `api/oauth`, `.well-known`, static assets) are out of scope because middleware does not run there and no handler there reads those headers (context.md:24; product-spec.md@a47de0e9:60-61).
- **Item 7**: `sso_link` cookies set with `Path=/` before the deploy were accepted as harmless, because they expire within 600 s. No cleanup was shipped (context.md:25).
- **Process exceptions, recorded rather than silent**: the rubric recommended full design (≥2 services) but it was skipped (Track C step 3 is optional, and the coordinator settled the fork). Product-spec review was skipped because it is not a Track C gate. The coordinator's brief (one branch, one PR, coordinator merges) stood in for the sequential-execute confirmation (context.md:16, 29, 37).

**Rejected alternatives & why**:
- Hashing the refresh token without pre-rotation — rejected because a middleware rotation inside the 600 s window would refuse the link: an estimated 10–20 % false refusals (context.md:21).
- A stable session id (a `sid` claim plus a `refresh_tokens` column carried across rotation) — rejected because it needs an identity migration, which is out of proportion for a nit (context.md:21).
- A weaker fallback when the TTL is under 660 s — explicitly rejected in favour of a 503 fail-closed (context.md:20).
- Mapping every IssueSession FAILED_PRECONDITION to `inactive` (the spec's original plan: "neither is reachable in `local`", implementation-spec.md@a47de0e9:66) — rejected during execution. D-123 declares the refusal sets to be the only FAILED_PRECONDITION details, and during a mode-change window the old mapping would show users "account inactive" (implementation-spec.md@a47de0e9:152).

**Scars & gotchas (build-time)**:
- Ten existing identity Resolve/Issue tests had silently relied on the absent-`auth.mode` default, which is `local`. They broke as soon as `local` began refusing, and now set `auth.mode` to `both` explicitly (implementation-spec.md@a47de0e9:153).
- Atomic-unit miss: link start now needs a `refresh_token` cookie, but the e2e helpers sent only the access cookie. `addSessionCookies` / `TEST_REFRESH_TOKEN` landed one commit after Step 3, so the e2e suite was red between those two commits (implementation-spec.md@a47de0e9:154; context.md:50).
- The `[WebServer] ECONNRESET` lines in the UI Playwright log are pre-existing noise: an unmodified `main-dev` build logs 62 of them over the same specs. Do not chase them (context.md:49).
- Middleware tests check the forwarded request through Next's `x-middleware-request-*` / `x-middleware-override-headers` response headers (implementation-spec.md@a47de0e9:47). This is borderline recoverable from `middleware.test.ts`.

**Permanent deviations (shipped contradicts the spec)**: there was no `design.md`, so these are measured against the implementation spec and product spec.
- The spec said the UI maps an IssueSession FAILED_PRECONDITION to `inactive` and leaves the refusal sets alone. What shipped: `sso disabled` joined the `resolve` and `session` refusal sets in all four mirrors (identity `EXTERNAL_IDENTITY_REFUSALS`, `scripts/testdata/oidc-issuer-vectors.json`, UI `SSO_REFUSALS`, agent `RESOLVE_REFUSALS`), and a new `sessionRefusalCode` maps it. The reason is D-123's closed set plus the mode-change-window message above (implementation-spec.md@a47de0e9:66 vs :152).
- The spec said every post-txn failure goes through `fail(..., clearTxnCookie)`. What shipped: the resolve/issue failures keep `loginFail` (login-only codes) with `clearTxnCookie`, because `fail` is typed on codes valid for both purposes (implementation-spec.md@a47de0e9:110 vs :155).

**Cross-feature signal**:
- 370 changed the mechanism behind ledger `fails.md:4251-4259` (345, 2026-11-24). That entry says the middleware "sets the refreshed cookies only on the response and forwards the original request headers". Since 370, the forwarded `cookie` header carries the rotated tokens (`docs/patterns/frontend-auth.md:129`). The entry's `apiFetch` rule still stands, but its stated mechanism is now partly stale.
- The `PLAT-4` rationale (`docs/context-constitution.md:28`) still says "Nginx/edge strips these from external requests". Nginx was removed by 045, and until 370 nothing stripped them before the UI's own handlers (report:16-17). Routed out below.
- A security review after the feature caught five gaps that roughly ten design rounds of 345 did not. It was a defense-in-depth sweep, not a functional review.

**Deferred follow-ons**:
- Production Link SSO needs `identity/jwt.access_ttl_seconds` ≥ 660. Production bring-up is deferred by the owner (345 context.md:1219). The runbook already carries this pre-check (`docs/runbooks/authelia-sso-cutover.md:60`).
- No other follow-ons were recorded.

**Failure post-mortem**: n/a (launched).

#### Unresolved operational follow-ups

Substantive:
- **Retained pointer into this context.md**: `345-authelia-sso/context.md:1197` says "Details and the middleware cookie-forwarding call → 370 `context.md`". The rewritten context.md must keep the item-6 decision, the rejected options, the TTL coupling and the cookie-forwarding rationale above, or that pointer will dangle.
- **Live verification is partial.** The product spec requires "affected service(s) smoke-tested on dev" (product-spec.md@a47de0e9:53-54), but 370's context.md has no smoke record. The only live evidence is the homelab staging cutover on 2026-11-29 (345 context.md:1199-1212): Link SSO worked, a second link was refused, and the TTL guard pre-check passed (staging TTL 3600). Items 4 (header strip), 5 (`local` refusal), 7 (txn-cookie clearing) and 8 (JWKS `use`) have no recorded live check. They are covered by unit and e2e tests only.

Low weight:
- `345-authelia-sso/context.md:1196` names the defect report path, which is about to be pruned. The feature ref `370-fix-sso-review-hardening` there still resolves.
- `fails.md:4251` has a stale mechanism (see Cross-feature signal). Consider an addendum line in a later ledger entry. Ledger files are append-only, so do not edit it.
- `371-fix-identity-role-enum/implementation-spec.md:101` mentions 370's merge `2d80213`. This is informational and does not dangle.

#### Ledger candidates

### insights.md
- [NEW — first check `origin/ccr-653f19e0-5me0th` for a 2026-12-01 345 entry on link/session binding; I could not read that ref] design
  - Pattern: to bind a short-lived transaction (here the 600 s link txn) to a session whose tokens rotate, seal a hash of the current refresh token. At start, pre-rotate when remaining access life < txn window + refresh threshold, and refuse closed if the configured TTL cannot cover window + threshold. On that request path, middleware rotation must also rewrite the forwarded request's cookies. This avoids a stable-session-id migration and avoids the 10–20 % false refusals of a plain hash.
  - Evidence: 370 context.md 2026-11-28 Decisions (lines 20-23); implementation-spec.md@a47de0e9:90; `services/xstockstrat-ui/src/lib/ssoTxn.ts`, `src/app/accounts/api/sso/link/route.ts`, `src/middleware.ts`.
  - Rule it implies: binding to a rotating credential needs (a) pre-rotation against a computed lower bound, (b) a fail-closed TTL guard, and (c) the rotated credential visible to the handler on the same request. State the TTL coupling in the TTL key's docs.

### fails.md
- [DUP:docs/roadmap/ledger/fails.md:4246-4249] assumption
  - Mistake: a new precondition or refusal broke fixtures that the spec had not listed: ten identity tests relying on the absent-key `local` default, and e2e helpers sending no refresh cookie. The e2e suite was red between commits (implementation-spec.md@a47de0e9:153-154).
  - This is the same class as the 308 and seed-curated-templates entries: pinning tests are enumerated by recall, not by search. At most, cite it as a further occurrence.
- [NEW] assumption (from the report; written once, here)
  - Mistake: a security property inherited from a removed component kept being cited as true. `PLAT-4` still says "Nginx/edge strips these [x-user-id/x-access-scope] from external requests" after nginx was removed (feature 045). Meanwhile the UI middleware copied every inbound header (`Object.fromEntries(req.headers)`) to its own handlers, and its public early returns passed them through untouched. Only an independent post-merge review noticed.
  - Evidence: `docs/reports/2026-11-28-sso-review-hardening-nits-defect.md:16-17,50-51` (being pruned; the fix commit is `2d80213`); `docs/context-constitution.md:28` (PLAT-4 rationale); root `CLAUDE.md` § Header Propagation ("middleware injects/strips them at the edge").
  - Rule it implies: when a component is removed, grep the constitution and pattern docs for guarantees attributed to it ("nginx strips", "edge enforces"), and re-prove or reassign each one in the same PR. Candidate: extend `PLAT-4` to name the UI middleware as the strip point.

#### Reports

#### Report lessons — 2026-11-28-sso-review-hardening-nits-defect.md (triaged, feature:370-fix-sso-review-hardening)
- One lesson: the `[NEW]` fails.md entry above (a guarantee inherited from removed nginx was never reassigned). It is recorded once, under 370.
- Items 5, 7 and 8 are plain defense-in-depth omissions, and their symptoms, repro, evidence and fixes are all recoverable from `2d80213`, the tests and `frontend-auth.md`. Nothing generalizable beyond the above.
- Sidecar `.status` (`triaged`, ref feature:370) goes with the report. The ref target survives.

#### Runtime-invariant discoveries (route OUT → /context-constitution)
- **PLAT-4 rationale fix**: name the strip point. The `xstockstrat-ui` middleware deletes inbound `x-user-id` / `x-access-scope` on every forwarded path, including the public early returns (feature 370). Matcher-excluded paths (`api/auth/login`, `api/auth/refresh`, `api/oauth`, `.well-known`, static) are **not** covered, so a handler added there must never trust those headers. Replace the stale "Nginx/edge strips" wording at `docs/context-constitution.md:28`; `PLAT-5` at line 35 has similar "edge injects/strips" wording.
- UI module candidate: middleware rotation rewrites the forwarded request's `cookie` header to the rotated tokens. A handler always sees a live refresh token, and Link SSO's session binding depends on this. It is documented in `frontend-auth.md:129` but not in `services/xstockstrat-ui/docs/context-constitution.md`.
- Identity module candidate (low): in `ResolveExternalIdentity` / `IssueSessionForUser` the SAN gate runs before the `auth.mode` check. So a non-allowed caller gets PERMISSION_DENIED in every mode (keeps 345 identity `@AC-27` / `@AC-38` valid), and the refusals sit in the shared D-123 four-mirror refusal set.

#### Scenario promotion plan
- Source has **10** `@AC` tag lines (`@AC-1`…`@AC-10`, all `@regression`). No durable suite contains `@feature-370` (searched `docs/sdd/business-rules/platform.feature` and every `services/*/acceptance/*.feature`).
- **NEW → `services/xstockstrat-ui/acceptance/fix-sso-review-hardening.feature`**: AC-1, AC-2, AC-3 (middleware), AC-5, AC-6, AC-7 (link binding / TTL), AC-8, AC-9 (cookie hygiene).
- **NEW → `services/xstockstrat-identity/acceptance/fix-sso-review-hardening.feature`**: AC-4.
- **NEW → `services/xstockstrat-agent/acceptance/fix-sso-review-hardening.feature`**: AC-10.
- **DUP**: none.
- **STALE**: none found.
  - 345 ui `@AC-68` (stale or foreign confirm refused) is consistent; 370 AC-5 extends it to a second session of the same user.
  - 345 identity `@AC-27` / `@AC-38` (SAN gate) and `@AC-31` (missing mode reads `local`) are unaffected.
  - 345 agent JWKS scenarios (`agent/acceptance/authelia-sso.feature:116-128`) do not contradict AC-10.

#### Excluded (proof the filter was applied)
- Five item descriptions, expected behaviour and repro → `acceptance.feature` (promoted), `frontend-auth.md:126-159`, identity/ui `CLAUDE.md`, `authelia-sso-cutover.md:60,128`.
- Six numbered steps, file lists, `Codebase Evidence` line numbers and verification commands → git history (`2d80213`) and the code.
- Per-step RED → GREEN counts and final suite totals (context.md:39-48) → CI history. Only the ECONNRESET baseline was kept.
- Cookie paths, the `TXN_TTL_S` / threshold constants, the `sso_link_refused` log shape, the JWKS `use` skip and the `local` refusal message → code, tests and service `CLAUDE.md` files.
- Status timeline and promotion SHAs → `feature.md` / `status.md` / CHANGELOG.md:64.
- The defect report's Observed / Expected / Evidence / Repro → the fix commit and the docs above.
#### Verify round 1 folds
- Why the item-5 `local` refusal is safe to add: no legitimate caller breaks — the UI callback already returns 404 in `local`, and the agent's `_handle_oidc` runs only in `oidc`. Before 370 only the UI and the agent enforced the mode, behind the SAN gate (implementation-spec.md@a47de0e9:63; report:18-19).
- Citation corrections: the #1648 promotion (2026-11-30) is recorded in context.md's 2026-11-30 CI session (lines 55-58), not the 11-28 triage; the TTL pre-check is `authelia-sso-cutover.md:59-60`.
