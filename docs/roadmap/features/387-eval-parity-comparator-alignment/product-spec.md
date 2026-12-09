# Product Spec: eval-parity-comparator-alignment

**Created**: 2026-12-09

---

## Problem Statement

The 385 legacy parity gate needs 0 unexplained mismatches per session (D-21, 10-session streak).
Between 2026-12-01 and 2026-12-08, **six sessions failed on one or two rows each** that are not
behaviour differences between the legacy path and the projection:

1. **Different bar on each side (readiness aspect).** Legacy readiness recomputed by
   `legacy_readiness_port` and the stored projection row read different closing data for the same
   session. Examples: DO 12-03 BAC `px` 47.17 vs 47.49 and RSI 30.96 vs 32.12; homelab 12-02 CRI `px`
   36.35 vs 36.6; DO 12-01 LRCX/ODFL `macd.histogram` 1.7498 vs 1.7709; homelab 12-03 OTEX `vts`
   −1.0 vs 1.0 (exit state flipped). No `data stage finality drift` was logged for these symbols, so
   the only bar-difference filter (`_ADJUSTED_SQL`, finality `result='adjusted'`) cannot catch them.
2. **Float noise.**
   - `readiness_equal` (`app/jobs/evaluation_parity.py:119-124`) compares `threshold` with exact
     `!=`, while `conviction` and `lhs_value` get a relative 1e-9. On DO 12-04 the 369 report listed 14+
     readiness mismatches whose only difference was thresholds such as `216.67614999999998` vs
     `216.67615`.
   - The opportunity aspect (design § 5a, conviction within relative 1e-9) failed homelab 12-03 on
     `fundamentals_macd_blend`/RHP: conviction `0.872260572156325` vs `0.8722605736685058`
     (relative ≈ 1.7e-9) (D-2: not shown to be float-order noise; covered by the FR-5 tolerance).

Each such row sets `counts=false`, which resets the 10-session streak although nothing in strategy
behaviour diverged.

## User Story

As the platform operator running the 381 cutover gate, I want a parity mismatch to be reported only
when the two paths decide differently on the same inputs, so that a session counts unless there is a
real behaviour difference and the streak measures cutover readiness rather than input timing and
float noise.

## Functional Requirements

FR-1. **Same-bar comparison (readiness aspect).** A sampled pair is compared first. A pair whose
readiness matches counts as `compared`. A pair whose readiness mismatches is counted as a mismatch
only when the identities are equal or the stored identity is missing (D-9). A pair with no stored
input identity is compared as under 385 and counted in `unchecked_identity` (report-only). If the projection's stored input identity differs
from the legacy side's, the pair is classified into a new explained bucket (`not_comparable.bar`),
never `mismatch`, and is replaced by a redraw from the same stratum (D-17 round-robin), so the
100-pair sample size still holds. (Amended 2026-12-09, user ruling at the /sdd-design gate:
compare-first.)

FR-2. **Same-bar comparison (opportunity aspect): dropped at /sdd-design (D-2).** OQ-1 found no
different-bar opportunity pair; RHP's relative 1.7e-9 has an unknown cause, probably a tiny input
difference, and is inside the FR-5 tolerance. The opportunity aspect gains no bucket; AC-3 is
retired and AC-7 asserts no `not_comparable.bar` key on the opportunity report.

FR-3. **Root cause is named (D-1).** `marketdata.ohlcv` upserts with `DO UPDATE SET close`
(`marketdata_repo.go:88-93`); the dominant writer is the always-on `StartBarIngestPoller`
(`marketdata_service.go:1341-1373`). The projection evaluates at close; legacy re-reads the next
morning. Both read every stored bar ≤ day_end and require `bars[-1]` ∈ [day_start, day_end]
(`evaluation_inputs.py:104-126`) through the shared `load_primary_bars` (`evaluation_symbol.py:20`;
`legacy_readiness_port.py:88-92`). There is no path defect; the `bar` bucket covers this timing only.

FR-4. **Threshold tolerance.** `readiness_equal` compares `threshold` with the same relative tolerance
as `lhs_value`, for every caller (369 transition parity and 385 readiness parity).

FR-5. **Tolerance for conviction.** Conviction (opportunity aspect) and every value
`readiness_equal` compares use one tolerance `PARITY_TOLERANCE`. It is set at `/sdd-design` from the
measured differences (OQ-1) and is **no looser than relative 1e-6**. Any difference above it stays an
unexplained mismatch. Set at design to relative 1e-8 (D-2), which covers RHP's relative 1.7e-9. `PARITY_TOLERANCE` is a code constant (`app/jobs/evaluation_parity.py:27`), never a
config key: the gate's evidence must not be tunable at runtime.

FR-6. **Reports stay auditable.** The readiness report counts `buckets["not_comparable.bar"]`
(equal to `redraw_reasons.bar`; the two overlap, they do not add) and always emits the report-only
keys `unchecked_identity`, `per_strategy_bar`, `per_fn_bar` and `bar_only_strategies`. The WARN
`evaluation legacy parity bar` shows the session and, for each differing series, `last_epoch` and
`last_close` per side labelled by provenance, plus `last_bar_differs`, so an operator can verify
the classification from Loki alone.

FR-7. **Gate history is not rewritten.** Reports already written for sessions before this feature are
unchanged. The streak counts from the first session reported under the new rules.

FR-8. **381 binding input mirrored.** Any new bucket or tolerance amends 381 design § 2.2/§ 2.3
(385 is a binding input of 381). The exact amendment text is written in this feature's `design.md`
appendix and mirrored onto `feature/pipeline-cutover`, as 385 did for D-16/D-25.

## Out of Scope

- The DO legacy compute timeout → feature 386 `indicators-warm-sandbox-pool`.
- The roughly 50% of readiness candidates in `not_comparable.inputs` (sector overrides / fundamentals
  inputs): unchanged.
- The homelab 369 readiness `compared: 0` (all 378 in `not_comparable.window`): a separate timing
  question, not investigated here.
- The 369 transition mismatches `live=neither new=entry`: unchanged.
- Changing `MIN_RATIO`, `MIN_COMPARED` or the D-21 streak length.

## Affected Services

- `xstockstrat-analysis` — `app/jobs/evaluation_parity.py` (`readiness_equal`, `_close`),
  `app/jobs/evaluation_legacy_readiness.py`, `app/jobs/evaluation_legacy_opportunity.py` (tolerance
  via `_close`, no code change), `app/engine/legacy_readiness_port.py`,
  `app/jobs/evaluation_inputs.py`, `app/jobs/evaluation_strategy.py`, `app/jobs/evaluation_symbol.py`,
  `app/telemetry.py`, and `services/xstockstrat-analysis/docs/evaluation.md`.

## Consumer Surface(s)

_Constitution **C-14**._

- [ ] **UI**
- [ ] **Agent**
- [x] **None** — internal/platform-only. The parity reports are operator evidence in Loki
  (`evaluation legacy parity report`) and the `analysis.evaluation_legacy_parity` and `analysis.evaluation_parity` rows consumed by
  the 381 gate. No end-user surface reads them.

## Proto Contract Changes

- [x] No proto changes required

## Config Key Changes

- [x] No new config keys

## Database Changes

- [x] No schema changes (the report JSON gains keys and the readiness jsonb gains `input_identity`; both are JSON columns)

## Feature Workflow Notes

Branch to create: `feature/eval-parity-comparator-alignment` (branch from `main-dev`)
Approval gates required (per docs/runbooks/feature-workflow.md):
- [x] 1 service owner approval (analysis)
- [ ] 2 service owners + platform lead (breaking proto change)
- [ ] DBA review + service owner (schema migration)

## Acceptance Criteria

See `acceptance.feature` (scenarios `@AC-*`), the single source of acceptance truth (Constitution
**C-15**). Each `FR-N` above is covered by ≥1 tagged scenario there.

## Open Questions

Both are **DEFERRED to `/sdd-design`** as design-gate rulings, with the default stated, following
385's precedent (`385 context.md`, 2026-12-01 review: Open Questions deferred to design under the
user's "go all the SDD pipeline" instruction; here "All the sdd pipeline until fixing them",
2026-12-09).

- [x] **OQ-1 Tolerance value (FR-5) and FR-2 trigger.** DEFERRED to `/sdd-design`. Recon reproduces RHP
  12-03 on both paths: float-order noise → FR-5 (default relative 1e-8); input drift → FR-2 applies.
  **Resolved at design (D-2): relative 1e-8; FR-2 dropped.**
- [x] **OQ-3 (round 1) 381 mirror** → promoted to FR-8 (a deliverable, not a question).
- [x] **OQ-2 Bar identity (FR-1) and precedence.** DEFERRED to `/sdd-design`. Default: the data-stage
  bar record's bar epoch **and** close of session S on both sides. Legacy's `_recent_range(400)` start
  skew (385 design § Open Risks) is in scope for the identity check. Precedence default: a pair whose
  symbol has finality `adjusted` stays `not_comparable.finality` (385, checked first); `not_comparable.bar`
  applies only to the rest, so no pair lands in both buckets.
  **Resolved at design (D-6/D-7/D-10/D-15): per-series `input_identity` (SHA-256 over the full
  400-day series, plus `last_epoch`/`last_close`), compare-first, finality checked first.**

### Known traps
- **Ledger `fails.md:4648-4651` (feature 385):** "A parity comparator computes both sides at the same
  instant from the same inputs: in-process, read-only, and returning the inputs it used. It does not
  compare one side against the other's stored form." The readiness aspect compares a fresh legacy
  recompute against a **stored** projection row (385 D-24, "stored-only + redraw"). The FR-1 design
  must satisfy this rule or record a user override (C-11) — overridden under P-03 with user
  sign-off 2026-12-09 (context.md).
- **Ledger `fails.md:4540`:** parity tests feed both paths through real driver-shaped readers
  (`real_pg` rows), not hand-built dicts.
