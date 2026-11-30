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
