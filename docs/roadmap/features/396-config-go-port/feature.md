# Feature: config-go-port

**Development Branch**: `claude/config-go-port-k7m2q9`
**Created**: 2026-12-25
**Last Updated**: 2026-12-25

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-25 | `idea` → `draft` | /sdd-story | Product spec generated |
| 2026-12-25 | `draft` → `spec-ready` | /sdd-review | Product spec approved (2 warnings, addressed in the spec) |
| 2026-12-25 | `spec-ready` → `design-approved` | /sdd-design | Design debated (2 rounds, full) and approved; recon.md + debate.md + design.md written |
| 2026-12-25 | `design-approved` → `implementation-ready` | /sdd-spec | Implementation spec generated with 22 steps |
| 2026-12-25 | `implementation-ready` → `in-progress` | /sdd-execute | Sequential execution started (one commit per step on the development branch) |
| 2026-12-25 | `in-progress` → `code-completed` | /sdd-execute | All 22 steps done; `check-config-wiring.mjs --final` exit 0; scenarios promoted (C-16) |

---

## Artifacts

- [Product Spec](product-spec.md) — requirements and governance
- [Acceptance Scenarios](acceptance.feature) — Gherkin `@AC-*` scenarios (single source of acceptance truth, C-15)
- [Recon](recon.md) — grounded codebase dossier
- [Debate Register](debate.md) — settled decisions, rejected alternatives, objections
- [Design](design.md) — approved architecture
- [Implementation Spec](implementation-spec.md)
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

Reimplement `xstockstrat-config` — the platform's configuration hub — in Go, in place, with behavior
identical to the Node.js service apart from a closed, lettered list of runtime-level differences, to
cut its resident memory (measured idle 76 MiB → ~30 MiB class) and its homelab `mem_limit`. Last of
the per-service Go ports; template is feature 393 `ledger-go-port`.

## Reviewers

_(Snapshot finalized by /sdd-spec 2026-12-25 from the steps' `**Reviewers**` lines — re-run /sdd-spec if
the registry changes.)_

| Role | Review Focus |
|---|---|
| Service owner — `xstockstrat-config` | Config key naming, environment / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability |
| Security | Secrets encrypted at rest (AES-256-GCM under `CONFIG_SECRETS_ENCRYPTION_KEY`), redacted at every read edge, decryptable only via `GetSecret` gated by the `x-internal-caller` allow-list + mTLS peer SAN, `is_secret` row-authoritative on write |
| Service owner — `xstockstrat-ui` | No direct DB access (except audit log) — the `dbTlsPlatformGuard` test edit |
| Service owner — `xstockstrat-agent` | Tests that read the config bounds registry by path keep a source of truth |
| Platform Lead | Service registry consistency (language column), inter-service dependency graph unchanged, CI job matrix |

## Next Action

Merge PR #1726 into `main-dev` after the identity, notify and ingest ports, then run the
`## Post-merge rollout check` in context.md
