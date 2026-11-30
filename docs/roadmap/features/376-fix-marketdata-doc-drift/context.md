# Context Log: fix-marketdata-doc-drift

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-30 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md`: marketdata doc drift (migration 001 timeframe comment, handler Connect-RPC comment, stale CLAUDE.md line cite)
- Severity: SEV-3 (Severity field; single SEV token in report)
- Config-only fix possible: no → not Track B; SEV-3 → routed to SDD path (Track C)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenario), context.md
- Report sidecar stamped `triaged` / `ref: feature:376-fix-marketdata-doc-drift`
- Affected services (from report): xstockstrat-marketdata
- Root cause hypothesis: see product-spec.md § Root Cause Hypothesis (from report)
- Recommended design depth: quick → `/sdd-design fix-marketdata-doc-drift quick` (rationale: SEV-3, single service, no proto/config, clear root cause would rubric to `skip`; raised to `quick` because item 1 edits the comment of an already-applied migration (`001`), which the root CLAUDE.md § Database forbids ("Never edit an applied migration") — whether to edit it, leave it and record the drift, or correct it elsewhere is an unresolved design fork that needs one adversarial round)
- Development branch: feature/fix-marketdata-doc-drift

## Session 2026-11-30 — sdd-review product-spec

- Product spec approved. Status: draft → spec-ready. Criteria: PASS WITH WARNINGS (0 fails, 0 floor breaches).
- Warnings:
  - [ ] Criterion 8: the last `Then` of @AC-1 (migrations dir byte-identical, F-01) is a negative guard, not a test of the new note. @AC-1 also names two docs as alternatives: the service `CLAUDE.md` § Timeframe vocabulary and `docs/context-constitution.md`. **Carried to design:** `/sdd-design` must pick ONE doc for the FR-2 note, then narrow the `When`/`Then` of @AC-1 to that doc before `/sdd-spec`.
  - [x] Criterion 8: FR-4 and FR-5 are regression guards that HEAD already meets, so @AC-2 and @AC-3 cannot fail against the buggy docs (C-15). Both checked at HEAD: `internal/handler/marketdata_handler.go` says "served only over native gRPC", and the CLAUDE.md `fmp.enabled` row names `fundamentalsEnabled`. Resolved this session: product-spec § Acceptance Criteria now says @AC-1 is the only scenario that must fail first and then pass. @AC-2 and @AC-3 are guards that pass now and must keep passing.
  - [x] Criterion 8 (cosmetic): the acceptance.feature header listed all three drift items as open. Resolved this session: the header now marks item 1 as open and items 2 and 3 as already fixed and only guarded.
  - [x] Problem Statement: the persona is "AI agents and developers", with a concrete example. This is enough for a SEV-3 doc fix, so no edit.
  - [x] Findings-table note: `services/xstockstrat-marketdata/docs/context-constitution-findings.md:12` still says "Fix the comment" for migration 001, which confirms that FR-3 is a real edit. The service `CLAUDE.md` has a `Timeframe vocabulary` section, so the primary FR-2 target exists. No spec edit needed.
- Overlap findings: none (overlap PASS, no collisions with the peer batch features fix-edgar-fundamentals-have, fix-notify-streamalerts-and and fix-trading-broker-accounts).
- Recommended design depth: quick (single service, docs only, no proto/config/DB gates, no consumer surface; one adversarial round settles where the FR-2 note goes).

### OPERATOR DECISIONS (binding, recorded 2026-11-30)

- Standing authorization (operator instruction in Claude Code session session_01NpS3HUK8kHaucYF2BrRoae on 2026-11-30: design gate = 'Auto approve, but it should address all warnings in the impl-spec review loop'): the orchestrator auto-approves the design gate once rounds >= 2, no unresolved Floor (F-*) breach and no blocking objection remain, and every CHANGE to an existing @AC business rule is covered by an operator decision below.
- Impl-spec review loop: address EVERY warning (not only clearly-correct/cheap ones); anything that genuinely cannot be addressed must be recorded as an Open Thread with the reason.
