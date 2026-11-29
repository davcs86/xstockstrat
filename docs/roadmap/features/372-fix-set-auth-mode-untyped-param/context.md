# Context Log: fix-set-auth-mode-untyped-param

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-29 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-11-29-set-auth-mode-untyped-param-defect.md` (Issues disabled): set-auth-mode untyped param in its notify payload
- Severity: SEV-3 (owner-confirmed; production still `local`, raw-SQL workaround exists)
- Routed to SDD path (Track C)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenario), context.md
- Affected services (from report): scripts (manage-users.py)
- Root cause hypothesis: untyped `$4` in `json_build_object` (`VARIADIC "any"`); `%s::text` verified on homelab staging
- Recommended design depth: skip → `/sdd-spec fix-set-auth-mode-untyped-param` (rationale: SEV-3, single area, no proto/migration/config, clear root cause)
- Development branch: feature/fix-set-auth-mode-untyped-param
- Owner decisions (chat, 2026-11-29): Track C; real-DB fixture = `local_pg` ported into a shared importable module used by both the analysis and scripts suites (2b); schema = real config migration up-files fed to `psql` (3b); slug overridden to `fix-set-auth-mode-untyped-param`
- Found during the homelab SSO P2 staging cutover
