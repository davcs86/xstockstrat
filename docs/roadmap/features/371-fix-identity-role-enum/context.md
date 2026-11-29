# Context Log: fix-identity-role-enum

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-29 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.md` (Issues disabled): identity role enum vs ts-proto stringEnums.
- Found in the homelab SSO P2 staging cutover (homelab-edge P2, Task 6: Claude.ai connector in `auth.mode` `oidc`); blocks it.
- Severity: SEV-3 (owner decision 2026-11-29). The mapping also ships on `main` (`SetUserRoles` role wipe live in prod); the owner chose Track C over a hotfix. Config-only: no.
- Routed to SDD path (Track C).
- Created: feature.md, product-spec.md, acceptance.feature (AC-1..AC-6), context.md, status.md (`draft`).
- Affected services: xstockstrat-identity, xstockstrat-agent.
- Root cause: confirmed at runtime (codec probe, Python decode reproduces the staging `ValueError`); see product-spec.
- Deployed image: not inspectable from this session; `git diff 2d80213 main-dev` is empty for `services/xstockstrat-identity` and `packages/proto`.
- Recommended design depth: **full** → `/sdd-design fix-identity-role-enum` (rubric: ≥2 affected services). Owner chose full.
- Development branch: `feature/fix-identity-role-enum`.

### Decisions (owner, 2026-11-29)
- Fix both directions in identity (outbound -1 and inbound role drop) in this feature.
- Agent: an unknown role number is dropped (fail closed), one WARNING per distinct value per process.
- Staging verification (connector + `list_strategies`) is run by the owner after deploy.
