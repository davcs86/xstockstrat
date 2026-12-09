# Debate Register: eval-parity-comparator-alignment

**State**: in-debate
**Mode**: full
**Rounds run**: 1

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-09 | /sdd-design | 5 | 3 | 0 | 11 | 0 | yes |

## Settled Decisions

<!-- Status: settled → superseded by D-m (only after a user-approved REOPEN) -->
| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | Root cause (FR-3): the projection's "stored_only" input is **mutable after the data-stage capture**. `marketdata.ohlcv` upserts `DO UPDATE SET close=EXCLUDED.close` from four writers. The dominant one is the always-on `StartBarIngestPoller` (5 min, no market-hours gate, `1d`, lookback ≥2 days, every warm symbol). Legacy, run the next morning, reads a later version of the same session bar. The finality refetch is **not** the CRI writer: a close-only refetch would have logged `data stage finality drift`, and none was logged. This corrects context.md "not vendor revisions". | `marketdata_repo.go:88-93`; `marketdata_service.go:1341-1373,1409-1415,1472,1496`; `data_stage.py:978-988,1072-1080`; recon M2 | settled |
| D-2 | 1 | FR-2 (opportunity same-bar) is dropped. The opportunity aspect is reached only through the FR-1 gate, so a different-bar pair never reaches it. The FR-5 tolerance is `PARITY_TOLERANCE` relative 1e-8 (the spec default). RHP 1.7e-9 is **not** float-order noise, because every field is a proto `double`. Its cause is recorded as **unknown, probably a tiny input difference**, and the design does not claim "no input drift". | `evaluator.py:1147-1156`; adversary r1 O-9 | settled |
| D-3 | 1 | FR-4: `threshold` goes through the same `_close` tolerance helper. This is safe because thresholds are always floats, with 0.0 as the sentinel. 369 @AC-18/@AC-29 are **EXTEND**, not CHANGE. 369 @AC-57/@AC-66 (`window`) and `_READINESS_REASONS` are untouched. | `evaluator.py:1147-1156`; scenario-recon | settled |
| D-4 | 1 | Precedence: finality is checked first. 385's in-slot `finality` semantics are preserved. A bar-identity mismatch raises `Redraw("bar")` through the existing `except (Redraw, TimeoutError)` path. The pair is counted in `buckets["not_comparable"]["bar"]` and in `redraw_reasons`, which are **documented as overlapping, not additive**. | `evaluation_legacy_readiness.py:230-243` | settled |
| D-5 | 1 | The bar check runs **inside `port.compute`** right after the primary and benchmark loads, with the expected identity passed in. It never runs after the full legacy compute, so no fundamentals or indicator spend is wasted on a pair that will be redrawn. The `port.compute` return type is unchanged. | `legacy_readiness_port.py:88-105`; `evaluation_legacy_readiness.py:32-35,217-229` | settled |

## Rejected Alternatives (locked)

<!-- Status: locked → reopened @ round N (user, context.md <ISO>) -->
| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Use `analysis.symbol_bar.close` as a proxy for the projection's close | `symbol_bar` is frozen at the data stage's first capture (`data_stage.py:899-902` `ON CONFLICT DO NOTHING`). The projection reads `ohlcv`, which the poller may already have overwritten. The pair is then same-input but classed `bar`, which **hides real mismatches from the 381 gate**. The bias is toward warm, i.e. traded, symbols. | locked |
| R-2 | 1 | Splice the captured `symbol_bar` session bar into both sides | Contradicts 385 D-24 ("no fresh fetch and no splice"). Changes projection production semantics, which is out of scope. | locked |
| R-3 | 1 | `"parity_rules": "387"` report key | The streak query (`docs/evaluation.md:172-185`) never reads it. It adds a second start rule that conflicts with the § 2.4 deploy freeze. A feature-number version tag has to be bumped on every later change. C-18. | locked |

## Objections

<!-- Status: open → closed @ round N (<how>) | waived @ round N (user) | reopened @ round N (user) -->
| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | Where the projection's **input identity** is persisted. A1: nullable migration-035 columns (`bar_close`, `input_digest`) written at `evaluation_symbol.py:95-98`; needs a DBA gate and a user ruling, because the spec says "no schema changes". A2: the same identity inside the existing readiness jsonb (`"inputs"` sub-object); needs every consumer of that payload verified. A3: same-instant projection recompute; doubles indicator load on DO. Decide which, with evidence. | yes | open |
| O-2 | 1 | The identity must cover the **benchmark session closes and the history window**, not only primary `bars[-1]`. Benchmarks are read through a per-process LRU (`evaluation_inputs.py:159-172`) and the poller rewrites S-1. Proposed: a digest over (time, close) of every series used, computed identically on both sides. Define the canonical serialization (UTC epoch, float repr) so the two sides hash the same. | yes | open |
| O-3 | 1 | Expected `bar` rate. Unknown until measured (P-03). No read-only DB access is available. Either find a measurement path, or ship the WARN and report-count observability and record the rate as an open risk with a soak gate. | yes | open |
| O-4 | 1 | Override basis: P-03 escalation plus explicit user sign-off recorded in context.md (**not** C-11). Show the user the poller evidence. fails.md:4648-4651 predicted this class. | yes | open |
| O-5 | 1 | `REDRAW_CAP=100` is shared with timeouts and `bars` misses (`:34,:240-242`). A revision-heavy session truncates to `counts=false`. Nothing limits the `bar` share, and warm-symbol bias skews the compared sample. State the cap interaction in the 381 amendment, and add a bar-share ceiling or a per-strategy bar rate. | no | open |
| O-6 | 1 | Compare tz-aware UTC on both sides (asyncpg `timestamptz` vs `_bar_dt`). Keep `bar_epoch`, which catches a missing benchmark session bar. `bar_time` equality is implied by `has_session_bar`. | no | open |
| O-7 | 1 | C-13 fixture churn. Add a per-symbol identity/closes parameter to `seed_session` in conftest (the canonical home). No inline INSERTs. The projection side stays `real_pg` (`seed_result`), per fails.md:4540. | no | open |
| O-8 | 1 | The FR-6 WARN must label each side by provenance: "projection input identity (stored at evaluation)" vs "legacy input identity". Never "projection close" if it comes from a proxy. | no | open |
| O-9 | 1 | Effectiveness starts at the first post-deploy session. State this in the § 2.4 amendment, together with the deploy freeze; no second start rule (R-3). | no | open |
| O-10 | 1 | OQ-1 asked for RHP to be reproduced on both paths, and that was not done. Record it as an open risk (D-2), or reproduce it if A1/A2 makes the inputs observable. | no | open |
| O-11 | 1 | The 381 § 2.2/2.3/2.4 amendment text has to be rewritten for the identity-digest bucket, the cap interaction and the bar share, then mirrored onto `feature/pipeline-cutover` (FR-8). | no | open |

## Reopen Petitions

| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
