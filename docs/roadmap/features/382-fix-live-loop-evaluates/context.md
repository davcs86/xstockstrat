# Context Log: fix-live-loop-evaluates

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-30 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md` (Issues disabled): the live loop evaluates every strategy as an empty definition
- Severity: SEV-2
- Routed to SDD path (Track C): SEV-2 in dev/staging (production is not running)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenario), context.md
- Affected services (from report): xstockstrat-analysis
- Root cause (proven, not a hypothesis): `live_loop.py:375` raw-fetches `analysis.strategies`; asyncpg returns JSONB `definition_json` as `str` (local_pg probe); `_row_to_strategy_definition` (`servicer.py:7972-7974`) `ParseDict`s the string with `ignore_unknown_fields=True` and returns an empty definition. Reproduction on `real_live_loop`: dict row → 1 GetBars, 1 ComputeIndicator, state True; string row → 1 GetBars, 0 ComputeIndicator, state False.
- 369's evaluation job and every other strategies reader decode through `StrategiesRepository._to_dict`; unaffected.
- Why tests missed it: every live-loop test (incl. 369's `test_the_symbol_job_agrees_with_the_live_loop_on_final_bars`) feeds `definition_json` as a dict.
- Operator decision 2026-11-30: "Full fix pipeline now" (fix the live loop before 381, to restore staging alerts and a real transition baseline).
- Slug deviation: derived from the title's first three content words ("the" dropped).
- Recommended design depth: quick → `/sdd-design fix-live-loop-evaluates quick` (rationale: SEV-2; single service; no proto/migration/config; cause proven)
- Development branch: feature/fix-live-loop-evaluates
