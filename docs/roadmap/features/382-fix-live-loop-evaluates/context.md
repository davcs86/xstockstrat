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

## Session 2026-11-30 — sdd-review product-spec

- Run by a worker fork that cannot spawn the `spec-reviewer` / `feature-overlap` subagents: the criteria and the overlap scan were applied inline, so this review is not independent.
- Round 1 failed criteria 1 (no persona), 2 (no numbered FRs), 8 (scenarios without `@FR` tags, FR coverage) and 11 (no `## Consumer Surface(s)`). Fixed in place: persona, FR-1..FR-3, consumer surface `None` with justification, `@AC-1..@AC-3` each tagged `@FR-n` with concrete values. Re-check: all core criteria pass; trading-domain checks skipped (non-trading).
- Product spec approved. Status: draft → spec-ready.
- Warnings: none.
- Overlap findings: no config key, migration or proto collision. WARN: 381 `pipeline-cutover` (draft) retires `app/engine/live_loop.py`; 382 must merge before 381 (record the merge-order row at design/spec). 330 touches `servicer.py` at `:4827` only.
- Recommended design depth: quick (SEV-2 bug, one service, no proto/migration/config, root cause proven).

## Session 2026-11-30 — sdd-design (quick) — stopped at the approval gate

- Phase 0 Recon: wrote recon.md inline (no `codebase-discovery`/`scenario-recon` subagents available to a worker fork). Measured parser behaviour: JSONB text left as `str` and a JSONB string value both parse to an empty definition with no error; array → ParseError; number/boolean → TypeError. Only the live loop reads `analysis.strategies` without `_to_dict`.
- Post-Recon escalation check (design-depth rubric): no proto/migration/config, single service → keep quick.
- Phase 1: one round, proposer and adversary run inline (not independent). Draft approach: D-1 live loop reads via `StrategiesRepository.list_live_enabled()`; D-2 `_row_to_strategy_definition` raises `ParseError` on a non-mapping `definition_json`; D-3 per-row skip with WARN; D-4 driver-shaped regression tests; D-5 no throttle change, post-deploy load measurement; D-6 merge before 381. Rejected R-1 pool JSONB codec, R-2 decode in the parser, R-3 wrap raw rows, R-4 repo-wide raw-SELECT guard.
- Objection O-2 (alert burst on deploy) refuted from code: replay seeds `in_position` from `bars[:-1]` (`live_loop.py:764-777`).
- C-15 amendment: @AC-3's Given changed from "text is not json" (impossible in a JSONB column) to a JSONB string value, matching D-2.
- design.md written as a DRAFT; status stays `spec-ready`. Awaiting: an independent design-adversary pass (orchestrator) and operator approval.
