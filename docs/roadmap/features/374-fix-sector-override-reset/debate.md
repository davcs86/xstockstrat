# Debate Register: fix-sector-override-reset

**State**: approved
**Mode**: full
**Rounds run**: 2 (+ independent design-adversary review, 2026-11-30)

Run inline by the orchestrator (a fork that could not spawn `design-proposer` / `design-adversary`):
each round states one proposal, then attacks it against `recon.md`, the Constitution and the
Ledger, and every objection is closed only with evidence read on the tree.

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-11-30 | /sdd-design | 3 | 2 | 4 | 7 | 0 | yes |
| 2 | 2026-11-30 | /sdd-design | 4 | 1 | 6 | 3 | 0 | yes |
| adversary | 2026-11-30 | design-adversary (independent) + operator approval | 3 | 0 | 1 | 0 | 1 | yes |

## Settled Decisions

<!-- Status: settled → superseded by D-m (only after a user-approved REOPEN) -->
| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | Fix at the shared producer: `sector_params.apply_sector` returns a **fully resolved** copy — it writes the resolved params (as today) **and clears `sector_param_overrides` on the copy**, exactly as `variant_definitions` already does after its own apply. The evaluator then has nothing to re-resolve, so `evaluate`/`evaluate_with_series(sector_by_bar=None)` computes the applied params. | `app/services/sector_params.py:102-113`, `:126`; `app/services/evaluator.py:363-365` | settled |
| D-2 | 1 | The only buggy production path is the live loop (`app/engine/live_loop.py:742-747`, `evaluate` with no `sector_by_bar`). The six servicer `_sector_definition` callers reach `evaluate_conditions_traced`, which never reads overrides and already uses the applied params; they are regression-guarded, not changed. Measured: `evaluate` → 14.0 (default), traced → 10.0 (sector). | recon.md § Codebase Map; `app/services/readiness.py:80`; `app/services/evaluator.py:445-447` | settled |
| D-3 | 1 | Feature 369's evaluation job (`app/jobs/evaluation_strategy.py:238-262`, unmerged) calls `apply_sector` then `evaluate_with_series(..., None)`; D-1 fixes it with no change on 369's branch. Because 369's parity compares against the legacy (traced, already correct) readiness, D-1 removes a parity divergence 369 has today for override strategies. | `git show origin/feature/strategy-eval-projection:services/xstockstrat-analysis/app/jobs/evaluation_strategy.py` `:238-262` | settled |
| D-4 | 2 | `tests/test_sector_params.py:225` (`apply_sector(live, ENERGY) is not live`, re-applying a second sector to an already-applied copy) pins the old internal shape, not a business rule: no production caller re-applies (`_sector_definition` and the live loop always apply to the stored definition; 369 applies once). The fix replaces it with behavioural assertions: the applied copy has no overrides, the original keeps them, and applying the stored definition for another sector yields that sector's value. | `app/handlers/servicer.py:1484-1501`; `app/engine/live_loop.py:742-744`; 369 `:238-239` | settled |
| D-5 | 2 | `variant_definitions` (`sector_params.py:116-128`) is left unchanged (its own `del` becomes a no-op): touch only what the fix requires (C-18 YAGNI / root CLAUDE.md "touch only what the task requires"). | `app/services/sector_params.py:116-128`; `app/services/warmup.py:165-171` | settled |
| D-6 | 2 | Tests at two layers, red before green: (1) `tests/test_sector_params.py` — `evaluate` after `apply_sector` computes the sector value for a named sector (`@AC-1`), the default for a sector with no entry (`@AC-2`) and for `UNSPECIFIED` (`@AC-3` fail-safe half), parity with a backtest `sector_by_bar` run (`@AC-6`), traced path unchanged (`@AC-4`, `@AC-5` guard), no overrides → same object and no sector lookup (`@AC-7`); (2) one live-loop case through `tests/conftest.py` `real_live_loop` proving the live loop computes the sector value and degrades to the default on a lookup failure (`@AC-1`, `@AC-3`). Fixtures from `tests/test_sector_params.py` / `conftest.py` (C-13). | recon.md § Patterns to REUSE | superseded by D-8 |
| D-7 | 2 | Merge order: soft row "369 after 374" in `docs/roadmap/features/merge-order.md` — not a build dependency; 369 merges `main-dev` forward and inherits the fix through the shared helper, so its shadow parity is measured against fixed behaviour. | D-3 | superseded by D-9 |
| D-8 | adversary | Tests at the layer each scenario names (operator-approved adversary objection 2): `@AC-1`, `@AC-2`, `@AC-3`, `@AC-7` through the live loop itself (`real_live_loop`, per-pair evaluation called directly; `@AC-7` asserts `GetCurrentSector.await_count == 0`); a servicer-level `EvaluateReadiness` test asserting `ComputeIndicator` `period` 10 (`_wire` pattern, `tests/test_sector_params.py:278-289`) for `@AC-4` and an opportunity-compute case for `@AC-5`, both declared characterization tests (pass before the fix); `@AC-6` live-vs-backtest parity; unit assertions on the applied copy. | design-adversary report; `tests/conftest.py` `real_live_loop`; `tests/test_sector_params.py:278-289` | settled |
| D-9 | adversary | Merge order is HARD: 374 merges before 369 `strategy-eval-projection` (operator-approved adversary objection 3) — 369's evaluation job writes projection rows through the same path, so merging 369 first would persist default-param rows. | D-3; design-adversary report | settled |
| D-10 | adversary | The `apply_sector` docstring states the new contract as a two-line constraint (apply to the stored definition only; the result carries no overrides) — operator-approved adversary objection 4; plus the O-10 doc sentence. | `app/services/sector_params.py:102-104`; `docs/sector-overrides.md:16-18` | settled |

## Rejected Alternatives (locked)

<!-- Status: locked → reopened @ round N (user, context.md <ISO>) -->
| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Pass `sector_by_bar=[sector] * len(bars)` at each current-sector caller (the live loop, and 369's job) instead of fixing `apply_sector`. | Two resolution mechanisms for one concept (applied copy for the traced path, per-bar list for the decision path) — a duplicated rule every new caller must remember (C-18 DRY, C-10); 369 would need its own change on an unmerged branch; leaves `apply_sector` returning an object that silently misleads the evaluator. | locked |
| R-2 | 1 | Change the evaluator so `sector_by_bar=None` means "definition already resolved" (skip `_assemble_sector_resolved`). | Changes the evaluator's documented fail-safe contract (`evaluator.py:363-365`: no per-bar sectors → overrides resolve to their **defaults**); a future caller passing an unapplied definition would silently get the base `params` instead of `default_value` (they differ: `tests/test_sector_params.py:64-80` uses `params` 5 vs default 14). Fixes the consumer instead of the producer of the inconsistent object. | locked |
| R-3 | 2 | Fold the `GetIndicatorSeries` chart path (`app/handlers/servicer.py` `GetIndicatorSeries`, computes `definition.components` with stored `params`, no sector resolution) into this fix. | Different defect and surface (chart series, not alert/readiness decisions), different expected value to define (current sector vs per-bar as-of for a historical chart) — a scope expansion for the operator to decide, not a silent rider (root CLAUDE.md "touch only what the task requires"). Recorded as an open risk. | locked |

## Objections

<!-- Status: open → closed @ round N (<how>) | waived @ round N (user) | reopened @ round N (user) -->
| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | Something downstream of the applied copy may read `sector_param_overrides` (cooldowns, deny list, alerts, fingerprint) and change behaviour once they are cleared. | yes | closed @ round 1 (live loop reads `has_overrides` only before the apply, `live_loop.py:742`; servicer callers pass the copy only into the evaluator; fingerprints use the stored `definition_json`, e.g. `_definition_fingerprint(row["definition_json"])` at the `servicer.py:5524` block) |
| O-2 | 1 | Warm-up sizing on the applied copy would shrink from "hungriest variant" to this sector only and change readiness windows on the already-correct traced path. | yes | closed @ round 1 (no warm-up runs on the applied copy: live loop sizes on the original at `live_loop.py:605-617`; `compute_readiness_row` receives a precomputed `range_msg`, `app/services/readiness.py:38-80`) |
| O-3 | 1 | `tests/test_sector_params.py:225` asserts re-application keeps overrides; clearing them breaks it. | no | closed @ round 2 (D-4) |
| O-4 | 1 | Simpler: change the evaluator instead (R-2). | no | closed @ round 1 (R-2) |
| O-5 | 1 | C-16: is restoring the live loop's behaviour a CHANGE to `@feature-217 @AC-14` needing sign-off? | yes | closed @ round 1 (PRESERVE: the scenario already promises the override on the live loop; the fix makes it true without rewording) |
| O-6 | 1 | 369's tests or parity could pin the buggy default-bucket result for a named sector. | no | closed @ round 2 (369 context: "the named-sector case is untested"; its `@AC-49` covers only the fallback to the default bucket, which D-1 keeps; D-7) |
| O-7 | 1 | C-10: `GetIndicatorSeries` also evaluates override strategies without the current sector — integration incomplete. | no | closed @ round 2 (R-3; carried as an open risk for an operator scope decision) |
| O-8 | 2 | After deploy, the first live cycle may fire an entry/exit alert the buggy params suppressed. | no | reopened @ adversary (user, context.md 2026-11-30) → closed @ adversary (design Open Risks record leftover cooldown blocks and orphaned exit alerts, plus a release note; no alert storm) |
| O-9 | 2 | ANALYSIS-3 (definition-fingerprint eligibility) could shift if the fingerprint were taken from the applied copy. | yes | closed @ round 2 (fingerprints are computed from the stored `definition_json` on every path, O-1 evidence) |
| O-10 | 2 | `docs/sector-overrides.md:16-18` says the live surfaces apply the current sector via `apply_sector`; the doc must state the resolved copy carries no overrides so a future caller does not re-resolve. | no | closed @ round 2 (one doc line in the fix's docs step) |

## Reopen Petitions

<!-- Verdict: dropped (evidence not new — already on record at <ID>) | pending user | user reopened | user declined -->
| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
| P-1 | adversary | O-8 | In-position state rebuilt at restart starts from `False` and comes only from corrected decisions (`live_loop.py:263`, `:768-780`), while cooldown timestamps are hydrated from rows the buggy params wrote (`:324-339`) and block transitions inside `[anchor, anchor+cooldown_days)` (`cooldown.py:42-57`) | user reopened (resolved: Open Risks + release note, no code change) |
