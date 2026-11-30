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

## Session 2026-11-30 — sdd-review product-spec

- Product spec approved. Status: draft → spec-ready. Criteria verdict: PASS WITH WARNINGS (0 fails, 0 Floor breaches).
- Warnings (4) and their disposition:
  1. C-15: FR-3 promises NOT_FOUND for a nonexistent or malformed `alert_id`, with no scenario. **Resolved:** added `@AC-6` (Scenario Outline, nonexistent and malformed `alert_id` rows) to `acceptance.feature`; product-spec AC range updated to `@AC-1`…`@AC-6`.
  2. C-15 (advisory): FR-1 "neither widens nor narrows" lacks a case showing an empty or caller-naming body does not narrow delivery. **Already covered, no edit:** in `@AC-1` the empty-body stream and the foreign-body (`user-b`) stream both must receive user-a's targeted alert and the untargeted alert, so neither body value narrows delivery. A body naming the caller equals the header, so it cannot differ in outcome.
  3. C-14: whether the e2e mock-backend `StreamAlerts` handler (`services/xstockstrat-ui/e2e/mock-backend.ts`) must mirror the header-only filter was unresolved. **Deferred to design:** product-spec Consumer Surface now states it is an open question settled at `/sdd-design` recon and recorded in `design.md`. Open thread for `/sdd-design`.
  4. Criterion 5: proto change stated only conditionally for a field removal. **No action:** the additive `[deprecated = true]` path is explicitly non-breaking and does not trigger the 2-owners + platform-lead gate; removal stays out of scope.
- Overlap findings: CLEAN — no collision with any live feature. Low-risk shared context only: notify service dir shared with 324-fix-ci-enforcement-gaps (`package.json`) and 322-fix-retired-surface-proto-cleanup (`configWatcher.ts`, trading.proto only), different files; xstockstrat-ui shared with 325/330/337/357, none touching `AlertStream.tsx`, `traderBff.ts` or the mock-backend `StreamAlerts` handler. Peer batch features 376/377/379 share no resource. No merge-order entry needed.
- Recommended design depth: full (2 affected services with a named UI consumer surface (C-14), an additive proto touch on `notify.proto`, authz-bypass impact).

### OPERATOR DECISIONS (binding, recorded 2026-11-30)

- Standing authorization (operator instruction in Claude Code session session_01NpS3HUK8kHaucYF2BrRoae on 2026-11-30: design gate = 'Auto approve, but it should address all warnings in the impl-spec review loop'): the orchestrator auto-approves the design gate once rounds >= 2, no unresolved Floor (F-*) breach and no blocking objection remain, and every CHANGE to an existing @AC business rule is covered by an operator decision below.
- Impl-spec review loop: address EVERY warning (not only clearly-correct/cheap ones); anything that genuinely cannot be addressed must be recorded as an Open Thread with the reason.
