# Context Log: fix-edgar-fundamentals-have

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-30 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-11-16-marketdata-edgar-tag-coverage-gaps-defect.md`: EDGAR fundamentals have no net income or ROE for filers that report under tags the derivation does not read
- Severity: SEV-3 (Severity field; single SEV token in report)
- Config-only fix possible: no → not Track B; SEV-3 → routed to SDD path (Track C)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenario), context.md
- Report sidecar stamped `triaged` / `ref: feature:377-fix-edgar-fundamentals-have`
- Affected services (from report): xstockstrat-marketdata
- Root cause hypothesis: see product-spec.md § Root Cause Hypothesis (from report)
- Recommended design depth: quick → `/sdd-design fix-edgar-fundamentals-have quick` (rationale: SEV-3, single service, no proto/migration anticipated, but the report states the fix itself is unsettled (which substitute tags — `ProfitLoss`, equity-including-NCI, `ifrs-full` — are economically equivalent is "a design question"), i.e. root cause of *what to read* is under investigation → rubric `quick`; recon may escalate if IFRS/currency handling needs a schema change)
- Development branch: feature/fix-edgar-fundamentals-have

## Session 2026-11-30 — sdd-review product-spec

- Product spec approved. Status: draft → spec-ready. Verdict: PASS WITH WARNINGS (0 fails, 0 Floor breaches).
- Warnings (8), with disposition:
  1. AC-6/AC-7 assert absence (nil `roe`, no `net_income`). Accepted: observable on the derived period. AC-6 already builds the fixture with a real `ifrs-full` `ProfitLoss` fact, which proves FR-4.
  2. FR-1 TTM mixed case and FR-2 D/E / anchor effect were uncovered. **Resolved:** added `@AC-9` (TTM sum across `NetIncomeLoss` and `ProfitLoss` quarters, roe 0.5) and `@AC-10` (D/E from the equity-including-NCI fallback, 2.0; D/E is `total_debt / stockholders_equity` at `edgar_client.go:874-876`).
  3. AC-8 hard-codes `DerivationVersion` 4 (currently `const DerivationVersion = 3`, `edgar_client.go:811`). Consistent. **Carry to design/spec:** `internal/edgar/derivation_version_test.go` needs a new golden hash under version 4.
  4. Only 6 of the 24 audit symbols were checked individually. Accepted: the other 18 are out of scope beyond what the generic FR-1/FR-2 fallbacks cover. The spec does not claim they are all fixed.
  5. Agent tool names (`query_fundamentals`, `screen_symbols`, `run_fundamentals_scan`) not verified against the tool catalog. **Carry to design:** recon to verify.
  6. NCI provenance: stored rows will not record which tag supplied the value. **Resolved:** product-spec Fix Scope now requires `fundamentals.md` to document the two fallbacks and their NCI approximation next to the FR-4 limit.
  7. `flowTags` (line 187) and `instantTags` (line 195) are single-tag maps, so the fix needs a precedence mechanism. **Carry to design.**
  8. Trading-domain checks skipped (non-trading EDGAR derivation fix). No action.
- Overlap findings: PASS — no config-key, proto field-number, migration-NNN or same-source-file collision. Of the 13 live features, only 320 (FMP/Finnhub clients) and 322 (marketdata Paper surface) name xstockstrat-marketdata, and neither touches EDGAR, `DerivationVersion`, `edgar_client.go` or `fundamentals.md`. Historical owners of `DerivationVersion`: 223 and 222 (not live).
- Recommended design depth: quick (single service, no proto, no migration, no overlap finding).

### OPERATOR DECISIONS (binding, recorded 2026-11-30)

- Standing authorization (operator instruction in Claude Code session session_01NpS3HUK8kHaucYF2BrRoae on 2026-11-30: design gate = 'Auto approve, but it should address all warnings in the impl-spec review loop'): the orchestrator auto-approves the design gate once rounds >= 2, no unresolved Floor (F-*) breach and no blocking objection remain, and every CHANGE to an existing @AC business rule is covered by an operator decision below.
- Impl-spec review loop: address EVERY warning (not only clearly-correct/cheap ones); anything that genuinely cannot be addressed must be recorded as an Open Thread with the reason.
