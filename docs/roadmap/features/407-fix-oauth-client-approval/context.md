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
