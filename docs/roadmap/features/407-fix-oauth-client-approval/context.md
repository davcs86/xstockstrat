# Context Log: fix-oauth-client-approval

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-12-26 (/sdd-triage)

- Bug reported by a code review, handed over from another session; confirmed by reading
  `services/xstockstrat-agent/app/oauth_server.py` (identical on `main` and `main-dev`). Not exercised against a
  running system; no incident known.
- Severity: SEV-2 (assigned at triage; the finding carried none)
- Routed to SDD path (Track C)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenarios), context.md
- Affected services: xstockstrat-agent, xstockstrat-ui, xstockstrat-config
- Root cause hypothesis: known — see product-spec.md
- Recommended design depth: full → `/sdd-design fix-oauth-client-approval` (rationale: three affected services,
  two of them the named consumer surfaces; a config-key change)
- Development branch: feature/fix-oauth-client-approval

### Owner decisions (2026-12-26, in session)

- **Route**: Track C on `main-dev`, shipped to `main` by promotion. T-4 would route a production SEV-2 to Track A;
  the owner chose Track C. A `hotfix/*` branch is the fallback only if the promotion stalls.
- **Closed defaults**: taken — an empty `oauth.allowed_redirect_uris` refuses registration; config migration and
  rollout note required.
- **UI**: the approval screen is built in the SvelteKit UI (feature 391), under `src/routes/auth/`.

### Deviations

- **No defect report file.** `/sdd-triage` expects `--from-report docs/reports/<…>-defect.md`. None was written:
  the repository is public and the finding is tracked in a private security advisory. There is no `.status`
  sidecar to stamp (T-5 skipped).
- **Disclosure rule for every later artifact, commit and PR of this feature**: state what the code does after the
  fix; do not describe how the earlier behaviour could be used.

### Carry into design

- Design goal: no proto or `identity` change, so the fix runs against the Node identity on `main` and the Go
  identity on `main-dev`. Unverified: whether the agent's existing client lookup returns the application's name.
- Browser binding and expiry alone do not meet AC-1; the approval step or the closed allow-list does.
- The config migration number can collide with open PR #1726 (config service Go rewrite).
- Open PR #1748 touches the UI from the rewrite's branch; the screen may need to be built on top of it.
- Pieces to build on: `src/routes/auth/oauth-login/`, `src/lib/server/sameOrigin.ts`, `src/lib/server/oauthCallback.ts`.

## Session 2026-12-26 — sdd-design (in progress)

- Branch: `feature/fix-oauth-client-approval` created from the triage commit (the triage PR #1754 into `main-dev`
  carries the same four files).
- Phase 0 Recon: wrote recon.md (agent, ui, config; identity read-only).
- Phase 1 round 1: register in debate.md (D-1..D-11, R-1..R-6, O-1..O-14).

### Owner decisions at the round-1 gate (2026-12-26)

- **Run round 2** with the round-1 objections folded in.
- **Remove `/auth/oauth-login`** (closes O-13): a signed-out person signs in at `/auth/login` (password or SSO,
  "Remember me" included) and returns to the approval page. This departs from recon's Recommended Scope item 4 and
  from what feature 391 built for that page; reason: a public path has no session refresh and no SSO (R-1).
- **C-16 sign-off (closes O-5)**: the owner signs off changing agent `@AC-32` and `@AC-42` (feature 345,
  `services/xstockstrat-agent/acceptance/authelia-sso.feature:85,92`): each gains the precondition that
  `oauth.allowed_redirect_uris` holds the client's redirect URI and the step that the person allows the
  application; the token outcome stays.
- Phase 1 round 2: D-12..D-18, R-7; O-1..O-14 closed except none; O-15..O-20 raised (O-18, O-20 open, non-blocking).
- Round-2 gate (owner, 2026-12-26): **run round 3** so the round-2 additions (D-12, D-13, wording) are attacked too.
- Owner instruction during round 3 (2026-12-26): "Loop until the design is clean" — taken as the approval
  condition: rounds continue without a gate until the adversary returns no blocking objection, within the five-round
  cap. *(Orchestrator's reading; the owner did not word it as an approval.)*
- Phase 1 round 3: D-19, D-20, R-8; O-21..O-24 raised and closed (text and precision edits). Adversary verdict:
  clean, no Floor breach, no register violation.

## Session 2026-12-26 — sdd-design

- Phase 0 Recon: wrote recon.md (services: agent, ui, config; identity read-only; key reuse patterns: the signed
  `txn` helpers, the UI's SSO transaction cookie pattern).
- Phase 1 Grilling: 3 rounds (full). Chosen approach: a session-gated UI page `/auth/oauth-approve` and one
  same-origin `POST /oauth/approve` on the agent as the only code issuer, with a per-request binding cookie and a
  600 s signed lifetime. Rejected: keeping the public sign-in page; agent-rendered page; UI-issued code.
- Constitution rules touched: C-01, C-05, C-07, C-08, C-10, C-12..C-18, F-01, F-04, F-07, P-01, P-02, P-04, P-06.
  Floor breaches: none.
- Status: draft → design-approved.

### Open Threads (from design.md Open Risks)

- Real-browser verification on dev through the ingress (password and SSO) — final step.
- Allow-list value for Claude.ai confirmed on dev — rollout step 1.
- O-18, O-20, deactivated-user window, `aud` reliance on identity, Starlette version, local compose, migration
  number — accepted and documented; see design.md.
