# Debate Register: fix-histogram-buckets-wrong

Append-only. Rounds were run inline by the orchestrating fork, which could not start the independent
`design-proposer` / `design-adversary` agents; the orchestrator runs an independent
`design-adversary` pass before the approval gate.

## Round 1

**Proposal.** One second-scale boundary list, defined once per service telemetry module as
`DURATION_BUCKETS_S` (Python, Go, Node), passed to every seconds-unit histogram on default buckets;
values pinned across languages by a new `bucket_boundaries_s` key in
`scripts/testdata/rpc-status-vectors.json`.

**Objections.**
- O-1. One list for metrics whose ranges differ by four orders of magnitude (vendor 42 ms mean,
  live loop up to ~1000 s) wastes buckets on each. → Answered: 18 edges cover 5 ms to 600 s; each
  histogram series gains 3 bucket series over today's 15 edges; the label sets are small
  (`exit_reason` ≤ 6, `vendor`×`op`, unlabelled loops). Per-instrument lists would need a per-metric
  test pin and diverge over time.
- O-2. `rpc-status-vectors.json` is named for RPC status; a seconds list there mixes concerns. →
  Accepted as a trade-off: every service test already loads that file, so the pin needs no new
  plumbing; a separate file would need ten new loaders. Recorded as R-2.
- O-3. Changing `analysis.pipeline.db.duration` to the shared list for uniformity would split a
  correct series for no gain. → Accepted: it is left unchanged (D-4).
- O-4. `ingest.source.poll.duration` and `identity.audit.append.duration` have no samples; why touch
  them? → Same defect, one argument each, and leaving them out is the drift the defect came from
  (FR-4 requires a stated reason to exclude; none holds).
- O-5. A View (Node `rpcDurationViews` style) instead of `advice`. → Rejected (R-3): `advice` is the
  wrapper's existing path, scoped to the instrument; a View is MeterProvider-wide wiring in each
  service's init.

## Round 2

- O-6. A sandbox run at exactly 10 s (FR-2) lands on edge 10 (`le="10"` includes it); runs over the
  default bound land in (10, 15]. Covered.
- O-7. Quantiles across the deploy. → Not fixable in code; documented, and 369's O-1 measurement is
  re-taken on a window after the deploy (Open Risk 1).
- O-8. Merge order with 337. → Soft: no semantic dependency; whichever merges second resolves
  textual conflicts. Not recorded as a hard row.

No open objection remains.

## Decisions

- D-1. Boundaries `[0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 7.5, 10, 15, 30, 60, 120, 300, 600]` seconds.
- D-2. Defined once per service as `DURATION_BUCKETS_S` next to `RPC_DURATION_BUCKETS_MS`, passed via the
  existing `buckets=` / `metric.WithExplicitBucketBoundaries` / `{ buckets }`.
- D-3. Scope: the six seconds-unit histograms on default buckets.
- D-4. `analysis.pipeline.db.duration` and all ms histograms unchanged.
- D-5. Cross-language pin: `bucket_boundaries_s` in `scripts/testdata/rpc-status-vectors.json`, asserted by
  each changed service's telemetry test.

## Rejected alternatives

- R-1. Per-instrument boundary lists (O-1).
- R-2. A new vectors file for the seconds list (O-2).
- R-3. A MeterProvider View instead of instrument `advice` (O-5).
- R-4. Exponential (base-2) histograms: would replace the classic `_bucket`/`le` series that every
  existing query (`histogram_quantile` over `le`, including 369's O-1 record) reads, and its support on
  this Grafana Cloud OTLP path was not verified; out of proportion for a SEV-3 fix.

## Independent adversary pass and operator decision (2026-11-30 ~10:10 UTC)

Independent `design-adversary`: SOUND / approve-with-changes, no Floor breach; SDK support per language
and the six-histogram scope verified. Operator: approve with all four changes.

- D-1 amended: edges `0.0005, 0.001` (homelab queue_wait mean 0.0003 s), `0.75`, and `1200, 1800` (the
  live loop's `engine.eval_interval_seconds` is a sleep cadence, not a cycle limit) added — 23 edges.
- D-5 REOPENED and REVERSED: no cross-language JSON pin; each service tests against its own constant
  (recorded as R-5).
- D-6. Recurrence guard: in each affected service's tests, fail when a seconds-unit histogram has no
  explicit buckets.
- D-7. Go (marketdata) and Node (identity) bounds asserted through the real telemetry init/export path;
  post-deploy Grafana `le` verification note.
- D-8. Feature 369 (merged to main-dev as #1655): `analysis.evaluation.formula_call.duration` realigned
  to `DURATION_BUCKETS_S` so the shadow comparison shares edges; 369's O-1 is re-taken after 380 deploys.
- D-9. `analysis.evaluation.run_drain` (369) keeps its explicit hour-scale buckets `[60 … 14400]`:
  `DURATION_BUCKETS_S` stops at 1800 s. Orchestrator-level choice recorded for operator visibility.
- Adversary text fixes applied: recon line for `analysis.live_loop.cycle.duration` is
  `app/telemetry.py:450`; Risks gain the transient union of bucket series and timeouts in (10, 15].
- R-5. Cross-language JSON pin (reversed D-5).
