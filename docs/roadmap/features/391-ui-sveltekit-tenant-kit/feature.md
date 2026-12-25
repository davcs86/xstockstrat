# Feature: ui-sveltekit-tenant-kit

**Development Branch**: `claude/admiring-hopper-6ibvyz` (harness-assigned; PR into `main-dev`)
**Created**: 2026-12-24
**Last Updated**: 2026-12-24
**Committed to main**: f0fa9bc601a770c74b1a0c087d41c0c384b79841
**Launched date**: 2026-12-25

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-24 | `idea` → `draft` | /sdd-story | Product spec generated |
| 2026-12-24 | `draft` → `design-approved` | /sdd-design | Five adversarial rounds (`debate.md`); owner approved the design |

| 2026-12-25 | `code-completed` → `launched` | CI workflow | Promoted via PR #1721; committed f0fa9bc601a770c74b1a0c087d41c0c384b79841 |
---

## Artifacts

- [Product Spec](product-spec.md) — requirements and governance
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- [Implementation Spec](implementation-spec.md) — _not yet generated — run `/sdd-spec ui-sveltekit-tenant-kit`_
- [Recon](recon.md), [Design](design.md), [Debate](debate.md) — the grounded dossier, the approved design and its five adversarial rounds
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Rewrite `xstockstrat-ui` from Next.js/React/shadcn to SvelteKit on the homelab tenant kit's design system
(`@hom3lab/tenant-kit-ui`, `@hom3lab/tenant-kit-server`), porting the staging and production palettes to the kit's
palette contract and adding a light theme. Backend contracts, the BFF URL surface and the auth behaviour do not change.

## Reviewers

_(Auto-populated from docs/runbooks/reviewer-registry.md based on affected services and
change types. Override as needed for this feature. Snapshot finalized at /sdd-spec time —
re-run /sdd-spec if the registry changes.)_

| Role | Review Focus |
|---|---|
| `xstockstrat-ui` service owner | Trading UI correctness, analytics display accuracy, config mutation safety, Connect-RPC call safety, environment (`production`/`staging`) scope correctness, no secret values rendered in UI, no direct DB access (except audit log) |
| Security | Session cookies, refresh, SSO/OIDC flows, identity-header stripping and scope gates behave as before the rewrite |
| Platform Lead | Service registry row, port 3000, deploy specs and CI job contract after the framework change |

## Next Action

`/sdd-spec ui-sveltekit-tenant-kit`, then `/sdd-execute` step 1 (foundation)
