# Design: eval-parity-comparator-alignment

**Created**: 2026-12-09
**Rounds**: 5 (full; termination: approved)
**Approved by**: user @ 2026-12-09
**Grounded in**: recon.md
**Debate register**: debate.md (D-1..D-4, D-6..D-18; D-5 superseded by D-10; R-1..R-6; all O closed; P-1..P-3 accepted)

Paths are relative to `services/xstockstrat-analysis/` unless they start with `docs/`.

---

## Chosen Approach

Internal-only (C-14): the change reaches the 381 cutover gate through the parity report rows
(`analysis.evaluation_legacy_parity`, `analysis.evaluation_parity`) and the Loki WARN/report lines. There is no UI or agent surface.
Root cause (D-1): `marketdata.ohlcv` upserts `close` after the data-stage capture
(`marketdata_repo.go:88-93`, written by the always-on `StartBarIngestPoller`), so the next-morning legacy recompute can read a
revised close. The approach is A2: store a per-series input identity, then compare first.

- **Compare first, then check input identity (D-10).**
  - At evaluation, the projection writes a per-series `input_identity` into the readiness jsonb (D-6, D-7).
  - The legacy port computes the same identity over the bars it read and returns it inside its dict (D-11).
  - Only a mismatch whose identities differ is redrawn as `bar` (D-12).
- **Tolerance:** `threshold` goes through `_close`. `PARITY_TOLERANCE` changes from 1e-9 to relative 1e-8 (D-2, D-3).
- No proto, migration or config change.

**Handler flow** (`app/jobs/evaluation_legacy_readiness.py:209-261`):
1. Finality `adjusted` → `buckets["not_comparable.finality"]` (:213-215). This runs before compute.
2. Inside the existing `try`/`asyncio.timeout` (:217-229), call `legacy = await port.compute(...)`. It returns `{**readiness_json, IDENTITY_KEY: identity}`.
3. Still inside the `try`:
   - Set `stored = p.readiness.get(IDENTITY_KEY)`. If `stored` is not a valid identity, `unchecked_identity += 1` (report-only).
   - Set `equal = readiness_equal(p.readiness, legacy)`. `readiness_equal` reads named keys only (:102-127).
   - If not `equal` and `diff := identity_diff(stored, legacy.get(IDENTITY_KEY))` is non-empty:
     - emit the WARN `evaluation legacy parity bar` with `{session, user_id, strategy_id, symbol, rule, series:[{series, "projection input identity (stored at evaluation)", "legacy input identity", last_bar_differs}]}`;
     - `raise Redraw("bar")`.
4. The existing except path (:230-244) handles the redraw: `redraws`, `reasons["bar"]`, the redraw WARN, `REDRAW_CAP`, then `next_in`. It gains one branch, `if reason == "bar"`, which adds to `buckets["not_comparable.bar"]`, `per_strategy_bar[u/s]` and `per_fn_bar[fn] for fn in p.fns`. So `buckets["not_comparable.bar"]` always equals `redraw_reasons.bar`.
5. Otherwise the existing :245-261 runs, using `equal` (no second call).
6. Report (:263-279) adds:
   - `unchecked_identity`;
   - `per_strategy_bar` and `per_fn_bar`, nonzero entries only;
   - `bar_only_strategies`: sorted `u/s` keys where `per_strategy == 0 ∧ per_strategy_bar > 0`.

   These four keys are **always emitted** (int; dicts possibly `{}`; list possibly `[]`) (D-17). None of these feed `counts` (:263). `Counter` reads do not insert keys, so `buckets` gets a `not_comparable.bar` key only when it is nonzero.
7. The results map (:284-291) gains `"not_comparable_bar": buckets["not_comparable.bar"]`.

### Symbols
- **`app/jobs/evaluation_inputs.py`**
  - New `IDENTITY_KEY = "input_identity"`.
  - New `input_identity(symbol, bars, benchmark_bars)`, placed next to `_read_bars` (:104-115).
  - It returns `{"P": {...}, "B:<src>": {...}}`. Each value is `{digest, last_epoch, last_close}`, with `digest = sha256("".join(f"{b.time.seconds}|{b.close.hex()}\n" for b in series))` in received order.
  - Empty benchmark series are skipped.
- **`app/jobs/evaluation_strategy.py`**
  - `StrategyOutcome` (:80-103) gets `input_identity: dict | None = None`.
  - It is computed next to `all_series` (:279) and set only on the ok return (:315-331).
  - The import line :22 gains `input_identity`.
- **`app/jobs/evaluation_symbol.py`:** `_column` (:132-136) merges the identity into `_JSON_COLUMNS` (:103) only when the trace is truthy and the identity is not None. `{}` and `_unreadable` traces stay unchanged.
- **`app/engine/legacy_readiness_port.py`**
  - Add `input_identity` and `IDENTITY_KEY` to the lazy import (:78-83).
  - Compute the identity after :105 from `bars` and `benchmark_bars`.
  - :150 returns `{**staged["readiness_json"], IDENTITY_KEY: identity}`.
- **`evaluation_legacy_readiness.py`:** new `identity_diff(stored, legacy) -> list`.
  - It is total: a non-dict side, or a series entry missing `digest`, counts as None, and a None side returns `[]`.
  - Over the union of series keys, a key present on only one side is a difference.
  - `last_bar_differs` compares `last_epoch` and `float.hex(last_close)` exactly, and is `true` for a series present on one side only.
- **`app/jobs/evaluation_parity.py`**
  - :27 becomes `PARITY_TOLERANCE = 1e-8`.
  - The :103 docstring becomes "values within PARITY_TOLERANCE (relative)".
  - :119-124 becomes `(state, fn)` equality plus `_close(threshold)`.
  - `evaluation_legacy_opportunity.py:26,165` inherits the change with no edit.
- **`app/telemetry.py:771-777` docstring:** add `not_comparable_bar` to the 385 result list and append "`not_comparable_bar` and `redraw` are overlapping, not additive."
- **`tests/conftest.py` `seed_result` (:713-759):** pop `input_identity` before `row.update` (:744):

```python
    row["computed_at"] = None
    identity = fields.pop("input_identity", None)
    row.update(fields)
    if identity is not None:
        for col in ("entry_readiness", "exit_readiness"):
            if isinstance(row[col], dict) and row[col]:
                row[col] = {**row[col], IDENTITY_KEY: identity}
```

  `IDENTITY_KEY` is imported **locally inside `seed_result`** from `app.jobs.evaluation_inputs` (avoids E402 and loading `app/jobs` at conftest import; D-17).
- **Benchmark parity:** both sides use the sorted, pre-sector `source_symbol` set and skip empty series (`evaluation_strategy.py:232-236`; `legacy_readiness_port.py:96-104`).

### docs/evaluation.md edits (done at execute)
All anchors are verified in `services/xstockstrat-analysis/docs/evaluation.md`.
- **:155.** "…compares with `readiness_equal` first."
  - A mismatch whose per-series `input_identity` differs from the stored one is `not_comparable{bar}` and is redrawn. It counts against the cap and in `redraw_reasons.bar`; the two overlap rather than add.
  - A row with no stored identity is compared as before and counted in `unchecked_identity`.
- **:157.** Finality is "checked before identity".
- **:159.** Append: "`unchecked_identity`, `per_strategy_bar`, `per_fn_bar` and `bar_only_strategies` are report-only."
- **:160-161.** "…compared counts including zeros (except the readiness `per_strategy_bar`/`per_fn_bar`, nonzero only)".
- **:208.** The redraw meaning gains "or reason `bar`: inputs differed on a mismatch". Name `bar` explicitly as distinct from the port's `bars`/`bars_error` (`legacy_readiness_port.py:90,92,149`); T1 reads `redraw_reasons.bar` exactly (D-17).
- **New row after :208.** "`evaluation legacy parity bar` | WARN | a mismatch on differing input identity, per series and side | verify the closes in the WARN; no action unless soak triggers T1–T4 fire; on T2 grep for `B:*` series".
- **:237.** "…relative 1e-8 (`PARITY_TOLERANCE`: conviction, lhs_value, threshold)".

### Tests
- **AC-1, 2, 13, 14, 15, 16:** `tests/test_evaluation_legacy_readiness.py` (real_pg, `seed_result`).
  - `FakePort` (:78) returns dicts that carry an identity.
  - Add a test that 100 bar redraws give `truncated` (`REDRAW_CAP` :34).
- **AC-12:** same file, with the real `LegacyReadinessPort` and the fake marketdata from `test_legacy_readiness_port.py:47,56`.
- **AC-11:**
  - `test_evaluation_inputs.py`: golden digest and the empty-benchmark skip.
  - `test_legacy_readiness_port.py`: the whole-dict asserts at :125 and :178 compare with `IDENTITY_KEY` popped.
- **AC-5/6:** `test_evaluation_parity.py:381-390`, plus the pin `readiness_equal(x, {**x, IDENTITY_KEY: y}) is True`.
- **AC-7/8:** `test_evaluation_legacy_opportunity.py`.
- **AC-4/9:** existing tests. AC-9 gains the key assertion if P-3 is accepted.
- **Writer:** `test_evaluation_strategy.py` and `test_evaluation_symbol_job.py`. The identity is written only into non-empty ok traces; `_unreadable` and `{}` traces get none.
- **AC-10:** manual mirror diff.
- **D-17 test notes:**
  - AC-12 uses `daily_bars(date(2026,12,3), 2, closes=[46.95, 47.17])` (`conftest.py:576-593`) + `eval_marketdata_stub` (`:783`), wired as in `_port` (`test_legacy_readiness_port.py:56-67`). The seeded `definition_json` carries a real `px` component; the `_seed` default `{"note": …}` (`test_evaluation_legacy_readiness.py:104`) does not.
  - Bar cases (AC-1, AC-15) pass identity-bearing dicts through `FakePort` `outcomes`. The default `self.stored.get(symbol)` (:94) carries no identity, so it can never reach `bar`.
  - The AC-11 golden digest was recomputed by the orchestrator in Python (2026-12-09); the test still recomputes it before pinning.

### Assumptions
- `IDENTITY_KEY = "input_identity"`. `"inputs"` was rejected because it collides with `not_comparable.inputs`.
- `bar_only_strategies` is a sorted list of `u/s` keys. The `not_comparable_bar` telemetry key is plumbing only.
- The AC-11 digest was computed by the orchestrator (D-14). Running no code, I could not recompute the SHA-256.
- AC-1 pins the fn kind as "<"; this is a fixture value. The stratum outcome is compared=1, bar=1 whichever pair hashes first (`Draw` :73-116), including when a pair spans several fn strata.
- AC-12 uses 46.95 as the S-1 close: distinct from the stored S-1 close 47.17.
- Hygiene, not policy: the D-7 row still says "only the last bar" (D-15(a) governs), and D-4's nested key is annotated as the flat key (:214).

## Rejected Alternatives

- `R-1` Use `analysis.symbol_bar.close` as a proxy for the projection close: it is frozen at the data stage's first capture (`ON CONFLICT DO NOTHING`), while the projection reads `ohlcv`.
- `R-2` Splice the captured session bar into both sides: contradicts 385 D-24 ("no fresh fetch and no splice") and changes projection semantics.
- `R-3` A `"parity_rules": "387"` report key: the streak query never reads it, and it adds a second start rule that conflicts with the § 2.4 freeze.
- `R-4` A1, new nullable migration columns for the identity: analysis 034 is taken on main-dev, 381 plans its own 034/035, and the 381 D-63 migration freeze applies.
- `R-5` MCP `query_bars` sampling to measure the pre-deploy `bar` rate: not `stored_only`; it marks symbols warm and can live-refetch and upsert.
- `R-6` Narrow the digest window to the indicator lookback: recursive warm-up and arbitrary formulas depend on the full loaded series.
- Also superseded (not an R-n): D-5, identity check before compute, replaced by compare-first (D-10, P-1), because a revised benchmark would otherwise send every pair to `bar` and exhaust `REDRAW_CAP`.

## Open Risks

| Risk | Target |
|---|---|
| Soak T1–T4 (the operator records the deploy timestamp) | post-deploy soak |
| O-10: RHP cause unknown | soak |
| Report size growth from identities in `details`, bounded by `PARITY_DETAIL_LIMIT` = 100 (`evaluation_parity.py:26`) | handler step |
| A future whole-dict comparator would see `input_identity` (guarded by the pin test) | comparator step |
| **Benchmark LRU:** out of scope per D-8/D-16. Overnight benchmark revisions land after evaluation, so no cache keying can make the stored digest match legacy's fresh read. A revision only turns already-mismatching SPY-benchmarked pairs into `bar` (D-10). The T2 `B:*` grep and T4 make it visible. | soak (no change) |

Mirror each into context.md Open Threads.

## Constitution Rules Touched

- **P-03:** override of fails.md:4651, with user sign-off 2026-12-09 in context.md.
- **C-01/F-04:** every path above is verified.
- **C-11:** the decisions are recorded in D-1..D-16.
- **C-13:** `seed_result`/`seed_session`, real_pg (fails.md:4540).
- **C-14:** none.
- **C-15:** every AC is tagged and FR-1..FR-8 are all covered:
  - FR-1: AC-1, 2, 11–16
  - FR-2: AC-7
  - FR-3: AC-4, 12
  - FR-4: AC-5, 6
  - FR-5: AC-7, 8
  - FR-6: AC-1, 11, 15
  - FR-7: AC-9
  - FR-8: AC-10
  - AC-3 is retired per the 385:227 precedent.
- **C-16:** 369 EXTEND (D-3).
- **C-18:** reuses `_read_bars`, `_close` and the except path; no columns, no narrowing.
- **F-07:** the tolerance is a code constant.
- `P-03` (round 5 addition): AC-9 amended through REOPEN P-3, accepted by the user (D-18).
- Floor breaches: none.

## Business Rules Touched (C-16)

- PRESERVE 369 `@AC-18/19/55/56/68/58/41/70/9/22/15/16` (`A/strategy-eval-projection.feature`): the 369 transition comparator is unchanged except the tolerance. `@AC-58` (one report per session) backs FR-7.
- PRESERVE 369 `@AC-57`/`@AC-66` reason `window`: `not_comparable.bar` is a 385 readiness bucket only, and 369's `window` is not relabelled.
- EXTEND 369 `@AC-29` readiness section: `threshold` goes through `_close`, and `PARITY_TOLERANCE` is relative 1e-8 (D-3).
- PRESERVE the job-graph rules (`A/pipeline-job-graph.feature`): parity stays a job kind; `host.provider` is unchanged.
- EXTEND (new) 385 readiness/opportunity parity: the `bar` bucket, report-only keys and tolerance (AC-1..16). 385's own acceptance.feature is the only prior home.

---

## Appendix: 381 design amendment (FR-8; mirrored onto `feature/pipeline-cutover`)

Anchors were verified against `feature/pipeline-cutover` `docs/roadmap/features/381-pipeline-cutover/design.md` on 2026-12-09: :141 reads "`conviction` within 1e-9", :181 ends §2.3, and :193 ends §2.4.
- **§2.2, :141.** Replace "`conviction` within 1e-9" with "`conviction`, leaf `threshold` and `lhs_value` within `PARITY_TOLERANCE` = relative 1e-8 (387 D-2/D-3)".
- **§2.2, new bullet "Input identity (387 D-6/D-7/D-10/D-12)".**
  - The ok projection row stores `input_identity` per series (`P`, `B:<src>`): a SHA-256 over `{epoch}|{close.hex()}\n` across the full 400-day series, plus `last_epoch` and `last_close`. Legacy returns the same identity.
  - Compare first. A match counts as compared.
  - A mismatch where any series differs is `not_comparable{bar}` and is redrawn from its stratum. A series on one side only also differs. The redraw counts against the cap of 100 and in `redraw_reasons.bar`.
  - A mismatch with an equal or missing identity is unexplained.
  - Finality is checked first.
  - **Cap property: a session that counts under 385 counts under 387.** A bar requires a 387 mismatch, 387 mismatches are a subset of 385 mismatches, and the runs are identical up to the first bar.
  - Report-only keys, always emitted: `unchecked_identity`, `per_strategy_bar`/`per_fn_bar` (nonzero entries only), `bar_only_strategies`.
- **§2.3, after :181.** "(Amended by 387 D-2.) Conviction is equal within PARITY_TOLERANCE = relative 1e-8. The opportunity aspect gains no bar bucket (387 FR-2 dropped). Its add-up and denominator are unchanged."
- **§2.4, after :193.** "(Amended by 387 D-9/D-13/D-15.)"
  - The 387 deploy restarts the window under the freeze; there is no second start rule.
  - Coverage: a strategy in `bar_only_strategies`, or a leaf fn kind with nonzero `per_fn_bar` and 0 in `per_fn`, has the written explanation automatically.
  - Soak runs over the first 10 post-deploy sessions per host, where `bar` = `buckets["not_comparable.bar"]` = `redraw_reasons.bar`. Findings go to the user and never change `counts`:
    - T1: `truncated ∧ redraw_reasons.bar ≥ 50`
    - T2: `bar ≥ 25` in ≥3 sessions. When T2 fires, grep the `evaluation legacy parity bar` WARN for series `B:*` to separate a benchmark revision from a primary one.
    - T3: `unchecked_identity > 0` on a session whose `min(computed_at)` is after the deploy timestamp in context.md
    - T4: the same `bar_only_strategies` key in ≥3 sessions
