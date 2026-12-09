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
     (relative ≈ 1.7e-9).

Each such row sets `counts=false`, which resets the 10-session streak although nothing in strategy
behaviour diverged.

## User Story

As the platform operator running the 381 cutover gate, I want a parity mismatch to be reported only
when the two paths decide differently on the same inputs, so that a session counts unless there is a
real behaviour difference and the streak measures cutover readiness rather than input timing and
float noise.

## Functional Requirements

FR-1. **Same-bar comparison (readiness aspect).** A sampled pair is compared only when the legacy
value and the projection row were evaluated on the same session bar with the same inputs. A pair
whose two sides read different bar data is classified into a new explained bucket
(`not_comparable.bar`), never `compared`, and is replaced by a redraw from the same stratum (D-17
round-robin), so the 100-pair sample size still holds.

FR-2. **Same-bar comparison (opportunity aspect).** The same rule applies to the opportunity aspect's
`compared` pairs: a pair whose two sides read different bar data is an explained bucket, not an
unexplained mismatch. The add-up invariant (AC-23 of 385) includes the new bucket on both sides.

FR-3. **Root cause is named.** Recon identifies why `legacy_readiness_port.compute` (window
`day_start`/`day_end`) and the projection bar record differ for the cited pairs. If the cause is a
defect in either path (e.g. an off-by-one session window), it is fixed in that path rather than
bucketed away, and the bucket stays for genuine timing differences only.

FR-4. **Threshold tolerance.** `readiness_equal` compares `threshold` with the same relative tolerance
as `lhs_value`, for every caller (369 transition parity and 385 readiness parity).

FR-5. **Float-noise tolerance for conviction.** A conviction difference attributable to float
evaluation order is not an unexplained mismatch, but any difference larger than that is. The exact
threshold (relative, absolute, or ULP-based) is decided at `/sdd-design` from measured differences
(Open Question 1).

FR-6. **Reports stay auditable.** Each report counts the new bucket(s), and the WARN detail for every
`not_comparable.bar` pair shows both sides' bar identifiers (session date and bar epoch or close), so
an operator can verify the classification from Loki alone.

FR-7. **Gate history is not rewritten.** Reports already written for sessions before this feature are
unchanged. The streak counts from the first session reported under the new rules.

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
  `app/jobs/evaluation_legacy_readiness.py`, `app/jobs/evaluation_legacy_opportunity.py`,
  `app/engine/legacy_readiness_port.py`, `app/engine/legacy_opportunity_port.py`, and
  `services/xstockstrat-analysis/docs/evaluation.md`.

## Consumer Surface(s)

_Constitution **C-14**._

- [ ] **UI**
- [ ] **Agent**
- [x] **None** — internal/platform-only. The parity reports are operator evidence in Loki
  (`evaluation legacy parity report`) and the `analysis.evaluation_parity_reports` rows consumed by
  the 381 gate. No end-user surface reads them.

## Proto Contract Changes

- [x] No proto changes required

## Config Key Changes

- [x] No new config keys

## Database Changes

- [x] No schema changes (report JSON gains bucket names; the column is JSON)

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

- [ ] **OQ-1 Tolerance value (FR-5).** Is the RHP difference (relative 1.7e-9) float-order noise or a
  real input drift (e.g. a fundamentals value read at a different time by the blend)? Recon
  reproduces RHP 12-03 on both paths before a threshold is chosen. If it is input drift, it belongs
  to FR-2, not FR-5.
- [ ] **OQ-2 Bar identity.** Which field proves "same bar": the data-stage bar record's epoch, the
  close price, or the full OHLCV of the last bar plus window start? Legacy's `_recent_range(400)`
  start skew is already a known 385 risk (design § Open Risks).
- [ ] **OQ-3 381 binding input.** 385's design is a binding input of 381 (§ 2.2, § 2.3). A new bucket
  amends 381 § 2.3's add-up rule; the amendment text must be mirrored onto
  `feature/pipeline-cutover` (as D-16/D-25 were).
- **Known trap (ledger `fails.md:4648-4651`, feature 385):** "A parity comparator computes both sides
  at the same instant from the same inputs: in-process, read-only, and returning the inputs it used.
  It does not compare one side against the other's stored form." The readiness aspect compares a
  fresh legacy recompute against a **stored** projection row (385 D-24, "stored-only + redraw").
  FR-1 must be designed against this rule.
- **Known trap (ledger `fails.md:4540`):** parity tests feed both paths through real driver-shaped
  readers (`real_pg` rows), not hand-built dicts.
