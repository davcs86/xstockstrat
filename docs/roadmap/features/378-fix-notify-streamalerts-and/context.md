# Context Log: fix-notify-streamalerts-and

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-30 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md`: notify StreamAlerts and AcknowledgeAlert trust a body user_id
- Severity: SEV-3 (Severity field; single SEV token in report)
- Config-only fix possible: no → not Track B; SEV-3 → routed to SDD path (Track C)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenario), context.md
- Report sidecar stamped `triaged` / `ref: feature:378-fix-notify-streamalerts-and`
- Affected services (from report): xstockstrat-notify (provider); xstockstrat-ui (consumer — `src/components/shared/AlertStream.tsx`, `src/lib/traderBff.ts`, e2e mock-backend)
- Root cause hypothesis: see product-spec.md § Root Cause Hypothesis (from report)
- Recommended design depth: full → `/sdd-design fix-notify-streamalerts-and` (rationale: escalate signal: ≥2 affected services — `xstockstrat-ui` is a named consumer surface (C-14) of both RPCs; also a likely proto touch (`notify.proto:91` comment `empty = all` and the body `user_id` fields become ignored/deprecated) and an authz-bypass impact type)
- Development branch: feature/fix-notify-streamalerts-and
