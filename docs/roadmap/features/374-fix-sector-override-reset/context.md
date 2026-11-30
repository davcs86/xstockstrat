# Context Log: fix-sector-override-reset

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-30 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-11-30-analysis-sector-override-reset-to-default-defect.md` (Issues disabled): live and readiness evaluation reset per-sector param overrides to their defaults
- Severity: SEV-3 (operator decision 2026-11-30: "SEV-3 → SDD fix (Track C)"; production is affected, but alerts are advisory and no orders are placed)
- Routed to SDD path (Track C)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenario), context.md
- Affected services (from report): xstockstrat-analysis
- Root cause hypothesis: `apply_sector` keeps `sector_param_overrides` on its copy; the evaluator re-resolves them to the default bucket when `sector_by_bar` is None. Measured with a throwaway probe on main-dev: applied 50.0 → evaluated 20.0.
- Found during feature 369 Steps 21+22; operator chose to keep 369 in parity with the live loop and fix the shared path here.
- Recommended design depth: quick → `/sdd-design fix-sector-override-reset quick` (rationale: SEV-3, single service, but production behaviour changes for live strategies and there are two fix options — clear overrides in `apply_sector` vs pass `sector_by_bar` at each caller)
- Development branch: feature/fix-sector-override-reset
