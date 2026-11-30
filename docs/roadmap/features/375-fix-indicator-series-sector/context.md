# Context Log: fix-indicator-series-sector

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-30 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect.md` (Issues disabled): GetIndicatorSeries charts a strategy's base params and ignores per-sector overrides
- Severity: SEV-3
- Routed to SDD path (Track C)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenario), context.md
- Affected services (from report): xstockstrat-analysis; consumer surface xstockstrat-ui (chart)
- Root cause hypothesis: the chart path builds components from `definition.components` and never calls `sector_params`
- Recommended design depth: full → `/sdd-design fix-indicator-series-sector` (rationale: the rubric counts the named consumer surface xstockstrat-ui as a second service; the report leaves current-sector vs per-bar resolution as a design decision)
- Operator: "Start working in 'strategy chart ignoring sector overrides' in parallel if possible" (2026-11-30). Branch stacked on `feature/fix-sector-override-reset` (374): the report lives only there, and the fix may use 374's `apply_sector` contract.
- Development branch: feature/fix-indicator-series-sector
