# Design: fix-sector-override-reset

**Created**: 2026-11-30
**Rounds**: 2 (full; termination: approved) + an independent `design-adversary` review (verdict: sound, approve with changes)
**Approved by**: user @ 2026-11-30 ("Approve with all 4 changes", AskUserQuestion; context.md)
**Grounded in**: recon.md
**Debate register**: debate.md (9 decisions, 2 superseded; 3 rejected alternatives; 10 objections closed; 1 petition granted)

---

## Chosen Approach

Paths are relative to `services/xstockstrat-analysis/` unless they start with `docs/` or `services/`.

**The fix (D-1).** `sector_params.apply_sector` (`app/services/sector_params.py:102-113`) returns a
fully resolved copy: it writes the resolved params into each component, as today, and also clears
`sector_param_overrides` on the copy, the way `variant_definitions` already does (`:126`). The
evaluator's `sector_by_bar is None` branch (`app/services/evaluator.py:363-365`) then finds no
overrides and computes the applied params instead of re-resolving them to the default bucket. A
definition without overrides is still returned unchanged (the same object). One function changes;
no caller changes.

**Who changes behaviour (D-2).** Only the live loop (`app/engine/live_loop.py:742-747`:
`apply_sector`, then `evaluate(...)` with no `sector_by_bar`). Its entry/exit transitions and alerts
for strategies with overrides now come from the sector's params. The six servicer `_sector_definition`
callers (`app/handlers/servicer.py:1484-1501`; callers `:4205`, `:4486`, `:5386`, `:5524`, `:6153`,
`:6548`) reach `evaluate_conditions_traced`, which builds each component through
`_assemble_component_series(comp, …)` and never reads the overrides (`evaluator.py:445-455`,
`:463-474`): their results are unchanged. Feature 369's unmerged evaluation job
(`app/jobs/evaluation_strategy.py:238-262` on `origin/feature/strategy-eval-projection`) takes the
same `apply_sector` → `evaluate_with_series(..., None)` path and is fixed with no change on its branch
(D-3).

**Contract of the copy (D-4, D-10).** The `apply_sector` docstring becomes a two-line constraint:
apply it to the stored definition only; the result carries no overrides. Applying a second sector to
an already-applied copy returns the copy unchanged, and no production code does that (D-4).
`tests/test_sector_params.py:225`, which pins re-application, is replaced by behavioural assertions.
`docs/sector-overrides.md` § Live surfaces gains one sentence: the resolved copy carries no overrides
(O-10).

**Unaffected (adversary-verified).** Fingerprints use the stored `definition_json` on every path
(ANALYSIS-3 untouched); the servicer's sector cache stores the sector number, not the copy
(`servicer.py:1492-1501`); live-loop warm-up is sized on the original definition
(`live_loop.py:605-617`); no materialized readiness or opportunity row was computed through the buggy
path, so nothing needs invalidating; `variant_definitions` stays as is (its own `del` becomes a no-op,
D-5).

**Tests at the scenario's layer (D-8, supersedes D-6).** Red before green; fixtures from
`tests/test_sector_params.py` (`_rsi_definition`, `_echo_stub`, `_day_bars`, `TECH`) and
`tests/conftest.py` (C-13).
- Live loop, through the live loop itself (`real_live_loop`, evaluating one pair by calling its
  per-pair evaluation directly so no universe has to be seeded; the spec names the method):
  `@AC-1` (sector 10), `@AC-2` (sector without an entry → 14), `@AC-3` (lookup failure → 14, the
  evaluation completes), `@AC-7` (no overrides → 14 and `GetCurrentSector.await_count == 0`).
  `@AC-1` is the RED case.
- Servicer: one `EvaluateReadiness` test asserting `ComputeIndicator` `period` 10 (the `_wire` pattern,
  `tests/test_sector_params.py:278-289`) for `@AC-4`, and an opportunity-compute case for `@AC-5`.
  `@AC-4` and `@AC-5` pass before the fix: they are characterization tests (FR-2 is a regression
  guard), recorded as such so the TDD gate does not wait for a failing run.
- Parity `@AC-6`: the live-loop value equals a backtest's `sector_by_bar` value for the same sector.
  It fails before the fix (live 14, backtest 10) and passes after.
- Unit: `apply_sector` returns a copy with no overrides and the sector's value; the original keeps its
  overrides; applying the stored definition for another sector gives that sector's value.

**Consumer surfaces (C-14).** No UI, Agent or Notify code changes. The user-visible change is the
Notify alerts the live loop sends for strategies with overrides, which now fire on the corrected
transitions. Readiness and opportunity views already showed sector-correct results and do not change.

**Merge order (D-9, supersedes D-7).** Hard: 374 merges to `main-dev` before 369
`strategy-eval-projection`. 369's evaluation job writes projection rows through this same path; if 369
merged and deployed first it would persist rows computed with default params. 369 merges `main-dev`
forward and inherits the fix. Recorded in `docs/roadmap/features/merge-order.md`.

## Rejected Alternatives

- `R-1` Pass `sector_by_bar=[sector] * len(bars)` at each current-sector caller — rejected because it
  creates two resolution mechanisms for one concept that every new caller must remember (C-18, C-10),
  needs its own change on 369's unmerged branch, and leaves `apply_sector` returning an object that
  misleads the evaluator.
- `R-2` Make `sector_by_bar=None` mean "already resolved" in the evaluator — rejected because it
  changes the evaluator's documented fail-safe (no per-bar sectors → defaults, `evaluator.py:363-365`)
  and fixes the consumer instead of the producer.
- `R-3` Fold the `GetIndicatorSeries` chart path into this fix — rejected as a different defect and
  surface; filed separately by operator decision
  (`docs/reports/2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect.md`).

## Open Risks

- [ ] **Leftover cooldown blocks after deploy** (O-8 reopened by the adversary, resolved by the
  operator). Live-loop cooldown timestamps are hydrated at boot from `analysis.strategy_cooldowns`
  rows written under the wrong params (`live_loop.py:324-339`). An exit or entry recorded there within
  the last `cooldown_days` (31 by default) still blocks a correct transition inside
  `[anchor, anchor + cooldown_days)` (`app/services/cooldown.py:42-57`). Self-heals within one
  cooldown window. — addressed by the release note in the integration PR and `docs/sector-overrides.md`.
- [ ] **Orphaned exit alerts.** The in-position state is rebuilt at restart from the corrected
  decisions only, starting from `False` (`live_loop.py:263`). A position a user opened on a
  wrong-param entry alert may never get its matching exit alert. — addressed by the release note,
  which tells owners of live strategies with overrides to review open positions taken on those alerts.
- [ ] **No alert storm** (recorded so it is not re-litigated): bar replay emits nothing and only the
  newest bar can trigger, so each (strategy, symbol) pair sends at most one alert on the first cycle,
  as on any restart (`live_loop.py:768-792`).
- [ ] **369 parity window.** Until 374 is merged into 369's branch, 369's job keeps the defect; D-9
  makes the order hard. — enforced by `merge-order.md`.
- [ ] **Chart path** (`GetIndicatorSeries`, `servicer.py:4740-4766`) still charts base params for
  override strategies. — separate defect report (open), not this feature.

## Constitution Rules Touched

- `C-08` / `P-06` — honored by: each unit's test fails first on the current tree (`@AC-1`, `@AC-6`);
  `@AC-4`/`@AC-5` are declared characterization tests, not red/green.
- `C-10` — honored by: one shared producer fix reaches every current-sector consumer; the chart gap is
  recorded and filed, not left silent.
- `C-13` — honored by: fixtures reused from `tests/test_sector_params.py` and `tests/conftest.py`.
- `C-14` — honored by: consumer surfaces stated (Notify alerts change; UI and Agent unchanged).
- `C-15` — honored by: every FR has a scenario, every scenario is tested at the layer it names.
- `C-16` — honored by: PRESERVE `@feature-217 @AC-14`, restored without rewording (below).
- `C-18` — honored by: one-line change at the single producer; no new parameter, option or guard.
- `P-03` — honored by: the restart effects are recorded as open risks with a release note.
- `F-01`, `F-04`, `F-08` — honored: no migration; every claim is cited on the tree; staging stays
  within each step's files.

## Business Rules Touched (C-16)

- PRESERVE `@feature-217 @AC-14` "Per-sector overrides reach a fundamentals-input custom formula's
  params" (`services/xstockstrat-analysis/acceptance/sector-classification-strategy-params.feature`) —
  its "the same override applies on the live-snapshot surfaces (readiness, opportunities, live loop)"
  is violated today for the live loop; the fix makes it true without changing its wording.
- PRESERVE the backtest scenarios of the same suite (as-of resolution, no look-ahead, unclassified
  fallback, epoch seed) — backtests pass `sector_by_bar` and are untouched.
- PRESERVE "An unclassified symbol falls back to the default bucket without failing" — a lookup
  failure still yields `SECTOR_UNSPECIFIED` → `default_value` (`@AC-3`).
- PRESERVE `docs/sdd/business-rules/platform.feature` `@feature-217 @AC-9` — not on this path.
