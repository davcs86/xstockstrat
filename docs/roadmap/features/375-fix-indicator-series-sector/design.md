# Design: fix-indicator-series-sector

**Created**: 2026-11-30
**Rounds**: 2 (full; termination: awaiting approval)
**Approved by**: _pending — operator approval gate (P-04)_
**Grounded in**: recon.md
**Debate register**: debate.md

> DRAFT for the approval gate. `status.md` stays `spec-ready` until the operator approves.

---

## Chosen Approach

**Resolve the symbol's current sector once per RPC (D-2).** In `GetIndicatorSeries`
(`app/handlers/servicer.py:4673-4800`), replace `definition = _row_to_strategy_definition(row)`
(`:4698`) with
`definition = await self._sector_definition(_row_to_strategy_definition(row), request.symbol, propagation_meta)`.
Every later use — `_formula_fundamentals` (`:4706`), `eval_dates` (`:4713`), the fundamentals
loaders (`:4728-4732`), the component loop (`:4733`) with all four branches, and
`warmup.first_value_bars` (`:4786`) — then reads the resolved components, whose overridden params
already hold the current sector's value (`apply_sector`, `sector_params.py:102-113`). One line of
production code plus a docs sentence.

**Why the requirements hold (D-3–D-5).**
- FR-1: `_sector_definition` writes the override value of the current sector into
  `components[ref].params`; the default branch computes `_compute_component(comp, closes)` with it.
- FR-2: a sector without an entry resolves to `default_value`; a lookup failure resolves to
  `UNSPECIFIED` → `default_value` and logs a WARN without raising (`sector_params.py:179-189`).
- FR-3: a definition without overrides is returned unchanged with no RPC (`servicer.py:1488-1489`).
- FR-4: `first_value_bars` reads `comp.params` (`warmup.py:136`).
- FR-5: the call sits before the loop and never raises on `grpc.RpcError`; the per-component
  `except Exception` is untouched (`:4791-4797`).

**Consistency with the page (C-14).** The Symbol page shows this chart beside the readiness verdict
for the same strategy; both now resolve the current sector through the same `_sector_definition` and
its 10-minute per-process cache, so within one page load they use the same sector. The UI needs no
code change; its react-query cache refreshes on the next bar or reload.

**Docs.** `services/xstockstrat-analysis/docs/sector-overrides.md` § Live surfaces lists the chart
(`GetIndicatorSeries`) among the current-sector surfaces (O-2).

**Tests (O-5, to be planned by /sdd-spec).** At the RPC layer, reusing `_wire` and the RSI override
fixtures (`tests/test_sector_params.py:278`) and the `TestGetIndicatorSeries` setup
(`tests/test_analysis_servicer.py:7127`): `@AC-1` the `ComputeIndicator` call for `rsi` carries
`period` 10 (RED today: 14); `@AC-2` an `ENERGY` symbol → 14; `@AC-3` `GetCurrentSector` raising an
`RpcError` → 14 and the `rsi` component has no error; `@AC-4` no overrides → 14 and
`GetCurrentSector.await_count == 0` (characterization, passes today); `@AC-5` `first_value_bars`
equals that of `rsi` period 10 (RED today); `@AC-6` a failing formula component carries an error
while `rsi` uses 10.

**Merge order (D-6).** No functional dependency on 374, but this branch is stacked on
`feature/fix-sector-override-reset` (the defect report lives there), so it merges after 374: a
`merge-order.md` row "375 after 374 — branch topology (stacked)".

## Rejected Alternatives

- `R-1` Per-bar as-of sectors over `request.times` — rejected: an uncached `GetSectorHistory` per
  chart load, a rework of all four loop branches through `_assemble_sector_resolved`, and no single
  answer for FR-4 on a stitched component; the chart pairs with the current-sector readiness verdict.
- `R-2` Resolve per component inside the loop — rejected: duplicates `_sector_definition`'s cache,
  degrade and no-RPC guard (DRY).
- `R-3` Use or extend 374's new `apply_sector` contract here — rejected: unnecessary (the loop reads
  `comp.params` directly) and would overlap 374's files.

## Open Risks

- [ ] For a symbol reclassified inside the charted window, bars before the reclassification are drawn
  with the current sector's params, so they can differ from the backtest (which resolves per bar).
  Accepted; stated in `docs/sector-overrides.md` § Live surfaces — at the fix step.
- [ ] A non-`RpcError` failure of the marketdata stub inside `_sector_definition` would fail the RPC
  instead of one component. Accepted as out of scope (the stub is always constructed,
  `servicer.py:565`; the same holds on every other `_sector_definition` caller).
- [ ] The design debate was run inline by one session (no independent proposer/adversary agents) —
  an independent adversary pass before approval is recommended.

## Constitution Rules Touched

- `C-10` — honored by: the chart joins the other current-sector live surfaces through the same
  resolver, and the doc lists it.
- `C-14` — honored by: the consumer surface (UI chart) is named; values-only change, no UI code.
- `C-15` — honored by: `@AC-1..@AC-6` each tagged `@FR-*`; RPC-layer tests planned per scenario.
- `C-16` — honored by: feature-217 durable scenarios PRESERVE (recon.md § Existing Business Rules);
  this feature's scenarios are promoted at launch.
- `P-06` / `C-08` — honored by: `@AC-1` / `@AC-5` fail before the fix; `@AC-2..@AC-4` are
  characterization tests recorded as such.
- Floor (`F-*`) — no breach found.

## Business Rules Touched (C-16)

- PRESERVE: `@feature-217 @AC-6`, `@AC-7`, `@AC-8`, `@AC-10`, `@AC-13`, `@AC-14`.
- CHANGE: none.
