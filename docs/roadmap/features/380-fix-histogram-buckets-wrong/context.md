# Context: fix-histogram-buckets-wrong  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (1), fails.md (2) — see the 2026-12-02 entries keyed `fix-histogram-buckets-wrong`.
**Scenario promotion (C-16)**: All 6 `@AC-*` are DUP (AC-1..4 in services/xstockstrat-indicators/acceptance/fix-histogram-buckets-wrong.feature, AC-5/6 in docs/sdd/business-rules/platform.feature, `@feature-380`); AC-6's "each seconds-unit histogram the design puts in scope" now resolves to every `unit="s"` histogram in the five guarded services (observability.md:24-28), text left unchanged. No writes.
**Pruned artifacts**: product-spec.md, recon.md, debate.md, design.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/380-fix-histogram-buckets-wrong/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: `2026-11-30-histogram-buckets-wrong-for-seconds-unit-metrics-defect` (`git show a47de0e9:docs/reports/2026-11-30-histogram-buckets-wrong-for-seconds-unit-metrics-defect.md`).
**Open threads**: The post-deploy Grafana `le` check (Go and Node export paths) has not been done, and 369's O-1 re-measure after 380 deployed is unrecorded, so merge-order.md row 134 still reads Resolved No although 369 is launched. Quantiles over windows spanning the 2026-11-30 deploy mix old and new edges; D-9 (`run_drain` keeps hour-scale buckets) has no recorded operator acknowledgement.

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

**What (in hindsight)**: Every seconds-unit (`unit="s"`) histogram had been created with no bucket list, so the OTel SDK's default edges applied. Those edges are millisecond-scale (0, 5, 10 … 10000), and p50/p95 for the sandbox, live loop, poll, vendor and audit timings came out as interpolations inside one bucket. The fix shipped one 23-edge second-scale list per service (Python, Go and Node) and a per-service guard test that fails when a seconds histogram has no explicit buckets. It also realigned 369's `formula_call.duration` to the same list. It shipped in promotion PR #1657 together with 369 and 375 (context.md, CI session 2026-11-30).

**Why (irrecoverable rationale)**:
- **Why each edge exists** (design.md@a47de0e9:20-29, debate.md@a47de0e9:67-68). The code holds only the bare list.
  - `0.0005` and `0.001` are there because the homelab `sandbox.queue_wait` mean is 0.0003 s. Without them every homelab wait falls back into the first bucket.
  - `0.75` splits (0.5, 1], where the homelab sandbox mean (0.65 s) sits.
  - `5`, `7.5`, `10` and `15` frame the sandbox bound (timeout 5000 ms + startup grace 5000 ms = 10 s). A run at exactly 10 s lands in `le=10`; a real timeout overruns slightly and lands in (10, 15].
  - `1200` and `1800` are there because `analysis.engine.eval_interval_seconds` is the live loop's sleep cadence, not a cap on cycle length. One 7-day sample fell in (750, 1000], so an overrunning cycle must not drop into `+Inf`.
- **Why one shared list, not one per instrument**: the ranges differ by four orders of magnitude (vendor mean 42 ms, live loop up to about 1000 s). Per-instrument lists would each need their own test pin and would drift apart. The label sets are small, so the extra bucket series are affordable (debate.md@a47de0e9:15-19).
- **Why the two histograms with zero samples were fixed anyway** (`ingest.source.poll.duration`, `identity.audit.append.duration`): leaving them out "is the drift the defect came from" (debate.md@a47de0e9:25-27).
- **Operator rulings, 2026-11-30 ~10:10 UTC** (context.md "design approved", lines 40-42):
  1. "Approve with all four changes": the extra edges; a guard test per service; Go and Node bounds asserted through the real init/export path; no cross-language JSON pin.
  2. On 369 O-1: "re-measure after 380 deploys".
  3. D-9 (`analysis.evaluation.run_drain` keeps its hour-scale `[60 … 14400]` buckets, because the new list stops at 1800 s) was an orchestrator-level choice "flagged for the operator". No explicit operator acknowledgement is recorded.
- **Why `formula_call.duration` was realigned** (D-8): 369's shadow comparison reads it against `indicators.sandbox.duration`, so both must share edges (design.md@a47de0e9:50).
- **Why the Go and Node checks go through the real export path**: the adversary required it (D-7: "not only an in-memory reader"; debate.md@a47de0e9:73-74, design.md@a47de0e9:75-77). The reason is not recorded. Recon separately logged that the Python advisory was already proven live (`analysis_pipeline_db_duration_seconds_bucket` exports its custom `le` set, recon.md@a47de0e9:26-28); the link between the two is inferred, not stated.

**Rejected alternatives & why**:
- **R-1, a bucket list per instrument**: each would need its own test pin and they would diverge over time (debate.md@a47de0e9:15-19,55).
- **R-3, a MeterProvider View** (the Node `rpcDurationViews` style): a View is MeterProvider-wide wiring in each service's init, while `advice` is the wrapper's existing path and is scoped to the instrument (debate.md@a47de0e9:28-30).
- **R-4, exponential (base-2) histograms**: they would replace the classic `_bucket`/`le` series that every existing `histogram_quantile` query reads (including 369's O-1). Their support on this Grafana Cloud OTLP path was not verified, and the change was out of proportion for a SEV-3 fix (debate.md@a47de0e9:58-60).
- **R-2, a new vectors file** for the seconds list: lost to the plan of reusing `rpc-status-vectors.json`, because every service test already loads that file and a new one would need about ten new loaders (debate.md@a47de0e9:20-22). That plan was itself later reversed (R-5).
- **R-5 / D-5 reversed, a cross-language pin via `bucket_boundaries_s` in `scripts/testdata/rpc-status-vectors.json`**: the operator reversed it, and each service now tests against its own constant (debate.md@a47de0e9:69-70). **The reason for the reversal is not written down anywhere.** The only recorded counter-argument in favour was the round-1 concession that the file is named for RPC status and a seconds list there "mixes concerns" (debate.md@a47de0e9:20-22). Consequence: the five per-service copies of the 23 values have no cross-language equality check.
- **Changing `analysis.pipeline.db.duration` to the shared list**: rejected because it would split an already-correct series for no gain (D-4, debate.md@a47de0e9:23-24).

**Scars & gotchas (build-time)**:
- **Recording RED for a test that imports a constant that does not exist yet.** Such a test fails at collection, not on the behaviour. The fix was to read the constant at runtime so the guard's named failure became the RED (P-06). In Go and Node the behavioural RED needed the constant and the registry to exist first, with only the option left unpassed (context.md Steps 1+2, 7+8, 9+10; impl-review warning, line 55).
- **To enumerate histograms in Go and Node, production code had to gain a registry.** Go got `histograms []*Histogram`, appended by `NewHistogram`; Node got `boundHistograms()`. Python needed no production change because the guard walks `vars(telemetry)` (context.md sdd-spec line 48). Limit: each guard sees only histograms built through that service's wrapper and module.
- **The indicators fork-bomb test is flaky under load.** `test_sandbox_watchdog.py::test_ac8_fork_bomb…` failed once under concurrent machine load, then passed 3 of 3 alone and on a full re-run. It is a real fork-bomb test and unrelated to telemetry (context.md Steps 1+2, line 66).
- **The Node export test adds 4 `no-explicit-any` lint warnings.** This matches the neighbouring OTLP-JSON test and is accepted, not fixed (context.md line 94).
- **Independent agents were unavailable.** The fork ran recon, both debate rounds, the impl-spec review and discovery inline because it could not start `codebase-discovery`, `spec-reviewer`, `design-proposer` or `design-adversary`. The inline debate closed with "No open objection remains" (debate.md@a47de0e9:41). The orchestrator's independent adversary then still produced four substantive changes: sub-millisecond edges, the cadence-is-not-a-limit edges, real-export-path tests, and the per-service guard.

**Permanent deviations (shipped contradicts design)**:
- None between the shipped code and the approved design.md. Every step logged "Deviations: none", and the code matches: 23 edges, `run_drain` unchanged at `services/xstockstrat-analysis/app/telemetry.py:537-541`, Go `otel.go:213-225,392`, Node `telemetry.ts:92,311,438`.
- Design-time reversals that matter once debate.md is gone:
  - Round-1 D-1 specified 18 edges (0.005 … 600). It shipped 23 by operator amendment.
  - D-5 specified a cross-language JSON pin. It shipped without one (R-5).
  - Without this record, a future reader seeing five hand-copied lists and no `bucket_boundaries_s` vector next to `bucket_boundaries_ms` might "fix" that as a DRY or pin omission. It is a deliberate operator choice.

**Cross-feature signal**:
- **369**: its O-1 sandbox launch gate (369 context.md:567-591) was measured on the broken buckets, which is what spawned 380. The ordering rule "re-measure after 380 deploys, before 369 is promoted" (merge-order.md:134) was overtaken because 369, 375 and 380 were promoted together in #1657. 369 reached production with O-1 never re-taken, and the merge-order row is still `Resolved: No`.
- **274's golden-vector pattern** (insights.md:3706-3709, one shared `rpc-status-vectors.json` keeping bucket edges identical across languages) was explicitly *not* extended to the seconds list. It is a known, operator-ruled limit of that pattern.
- **337** (metrics-host-provider-label) edited the same telemetry modules. The order was soft, with only textual conflicts (debate.md@a47de0e9:38-39). 337 is now launched, so this is moot.

**Deferred follow-ons**:
- Re-take 369's O-1 sandbox p50/p95 per host over a window that starts after the #1657 deploy, then close merge-order.md:134.
- Post-deploy Grafana check: the `le` set of `marketdata_vendor_request_duration_seconds_bucket` (and `indicators_sandbox_duration_seconds_bucket`) over a window that starts after the deploy should be the 23 edges plus `+Inf` (docs/patterns/observability.md:24-28). No session records that this was done.
- The guard exists only in indicators, analysis, ingest, marketdata and identity. trading, portfolio, config, ledger, notify, agent and ui have no guard, so a future seconds histogram there can silently ship on the ms default. No follow-on was filed.

#### Unresolved operational follow-ups

**Substantive**:
1. **369 O-1 re-measurement is owed and its gate is dangling.** merge-order.md:134 still reads `No`; the 369 context.md:614-616 note says "before 369 is promoted to production", but 369 is already `launched` (#1657). An operator should re-take O-1 on a post-deploy window, record it in 369's context.md, and flip the row.
2. **The post-deploy `le` check has not been done.** It is unverified live behaviour for the Go `WithExplicitBucketBoundaries` and the Node `advice.explicitBucketBoundaries` paths in production. The design's own live proof covered only the Python path (recon.md@a47de0e9:26-28; context.md:115 "post-deploy: Grafana `le` check").
3. **Quantiles over windows that span the deploy are wrong.** During retention each label set carries the union of old and new edges (36 finite plus `+Inf`), and any `histogram_quantile` spanning the deploy mixes them (design.md@a47de0e9:107-110). Operators reading 7- or 30-day panels near 2026-11-30 should be told.

**Low-weight**:
- D-9 (`run_drain` keeps hour-scale buckets) was flagged for the operator, with no recorded acknowledgement (context.md:42).
- Bucket-series cardinality rose from 16 to 24 per label set (design.md@a47de0e9:111-112). No dashboard, alert or `produced-signals.tsv` row names these series (recon.md@a47de0e9:68-70), so no repo artifact needs an update.
- Dangling pointers from retained files:
  - `feature.md:5,18` and `acceptance.feature:2` name the defect report, which is about to be deleted. This is text only, not a link target.
  - `feature.md:30,32` link `product-spec.md` and `implementation-spec.md`, which are being deleted. Line 32 also still says "not yet generated", which is stale.
  - `feature.md:44` "Next Action" is stale.
  - Grep found no reference into the doomed files or the report from any retained file outside the feature directory. 369 context.md, merge-order.md and observability.md point at the feature, not its files.

#### Ledger candidates

### insights.md
- [NEW] design
  - Pattern: choose histogram bucket edges from measured data, not a generic ladder. Use the live per-host means (an edge just above each, e.g. 0.0005 and 0.001 for a 0.0003 s mean, 0.75 for a 0.65 s mean), the configured hard bound and one edge past it (timeout + grace = 10 s, so `10` and `15`), and separate a sleep cadence from a duration cap, since a cadence is not a limit. Add a guard test that fails when any `unit="s"` histogram has no explicit buckets; in Go and Node that needs a tiny constructor-side registry.
  - Evidence: design.md@a47de0e9:20-29; debate.md@a47de0e9:67-72; `services/xstockstrat-marketdata/internal/telemetry/otel.go:213-225`; `services/xstockstrat-identity/src/telemetry.ts:311`.
  - Rule it implies: a new histogram declares its unit's bucket list explicitly, and each service carries a test that enumerates its histograms and fails on a default-bucket seconds histogram. The pattern doc already states this (observability.md:24-28); a Constitution ID is optional.

### fails.md
- [NEW] assumption
  - Mistake: six seconds-unit histograms in five services (Python, Go and Node), added by separate features, were all created without buckets on the assumption that the SDK default fits any unit. The OTel default is ms-scale, so every p50/p95 was a one-bucket interpolation. It went unnoticed until a launch gate (369 O-1) tried to read the numbers. One in-repo instrument (`analysis.pipeline.db.duration`) had done it right, and the pattern was not copied.
  - Evidence: report Evidence §, citing `indicators/app/telemetry.py:402,405`, `analysis` `_LIVE_LOOP_CYCLE_DURATION` (report said :446; recon corrected it to :450), `ingest :422`, `marketdata otel.go:380` and `identity telemetry.ts:421`; product-spec.md@a47de0e9:12-18; context.md:14-15.
  - Rule it implies: a histogram whose unit is not ms must pass explicit boundaries, enforced by the per-service guard. Candidate PLAT-* (see below).
- [DUP-candidate: 369 archive synthesis, pending] assumption
  - Mistake: a launch-gate percentile was taken with `histogram_quantile` over buckets that did not resolve the range. The exact mean (sum ÷ count) disagreed with p50 by about 4×, for example homelab mean 0.650 s against p50 2.50 s.
  - Evidence: report "Observed" §; 369 context.md:567-584.
  - Status: this is the lesson 369's synthesis proposes for fails.md. Append it once under 369, not here. If 369's entry lands first, tag this one `[DUP:fails.md:<that line>]`. No existing fails.md or insights.md line covers it: grep for histogram, bucket, default and O-1 found nothing.
- [NEW] assumption (nearest prior fails.md:1600-1603, feature 123: self-run debate citations unverified; this extends it)
  - Mistake: the inline, self-run debate closed with "No open objection remains", yet the independent adversary pass forced four substantive changes. Those were sub-ms edges, cadence-is-not-a-limit edges, a real-export-path proof in Go and Node, and a recurrence guard. The self-run rounds under-explored the ends of the range and the export paths of the languages they could not see working live.
  - Evidence: debate.md@a47de0e9:41 against :62-80; context.md:29-40.
  - Rule it implies: when the fork runs a debate inline, "no open objection" is not a pass. The independent adversary before the gate is mandatory, not advisory.

#### Reports

`docs/reports/2026-11-30-histogram-buckets-wrong-for-seconds-unit-metrics-defect.md` (+ `.status`: `triaged`, `ref: feature:380-fix-histogram-buckets-wrong`; the linked feature is `launched`).

- Report lessons: the bug class is "instrument created on SDK defaults whose scale doesn't match its unit". The signal that should have caught it earlier is mean ≠ quantile by multiples, or every observation in `le ≤ 5`. Tests missed it because no test asserted exported bounds for seconds histograms; the tests checked only counts and labels (recon.md@a47de0e9:62).
- Ledger mapping: this is the fails.md [NEW] "assumption" entry above. The quantile-gate half is DUP-candidate with 369. Record it once, here; there is nothing extra from the report.
- Excluded from the report: the PromQL repro, per-host percentages, quantiles, the `path:line` evidence and the root-cause text. These live in the fix commit (#1657), 369 context.md:567-584 and git history.

#### Runtime-invariant discoveries (route OUT → /context-constitution)

- **PLAT candidate**: OTel SDK default histogram buckets are ms-scale in all three languages. Every `unit="s"` histogram must pass the service's `DURATION_BUCKETS_S`/`DurationBucketsS`, and edges are applied via instrument `advice` (Python `explicit_bucket_boundaries_advisory`, Node `advice.explicitBucketBoundaries`, Go `WithExplicitBucketBoundaries`), not Views. Today this lives only in `docs/patterns/observability.md:24-28`; `docs/context-constitution.md` has no histogram entry. Note the guard covers only five services.
- **Borderline module note**: the per-service guards see only histograms built through that service's wrapper (Python module-level `vars(telemetry)`, Go `NewHistogram`, Node `BoundHistogram`). A histogram created outside the wrapper is invisible to them.

#### Excluded

- The 23-edge list values, constant names, file locations and the scope table of which instruments changed. These are recoverable from the code (`services/*/…/telemetry.*`) and observability.md:24-28. Only the exclusions and their reasons are kept above.
- FR-1..FR-4, the C-14 consumer surface, reproduction steps and fix scope are in product-spec, and fully echoed by acceptance.feature and the promoted suites.
- The 11 numbered impl-spec steps with codebase evidence and verify commands are in git history and the #1657 diff.
- The per-step RED/GREEN test counts and coverage percentages are status timeline. The RED technique is kept as a scar.
- The Grafana distribution tables (recon.md@a47de0e9:34-43) are reproducible by PromQL. Only the figures that drove edge choices are kept.
- The SDK version pins (opentelemetry-sdk 1.45.2, otel/metric v1.47.0, sdk-metrics 1.25.1) are in uv.lock, go.mod and the lockfile.
- The C-16 PRESERVE verdict on `signal-map-instrumentation.feature` is in the durable suites.
- The status timeline is in feature.md.

#### Scenario promotion plan

The source `acceptance.feature` has **6** `@AC` tag lines (lines 5, 11, 18, 24, 31, 37). All six are DUP; none are NEW.

- AC-1: DUP, @feature-380 (`services/xstockstrat-indicators/acceptance/fix-histogram-buckets-wrong.feature:4`)
- AC-2: DUP, @feature-380 (`…/fix-histogram-buckets-wrong.feature:10`)
- AC-3: DUP, @feature-380 (`…/fix-histogram-buckets-wrong.feature:17`)
- AC-4: DUP, @feature-380 (`…/fix-histogram-buckets-wrong.feature:23`)
- AC-5: DUP, @feature-380 (`docs/sdd/business-rules/platform.feature:2952`)
- AC-6: DUP, @feature-380 (`docs/sdd/business-rules/platform.feature:2958`)

STALE: none in behaviour. One wording caveat on AC-6 (platform.feature:2960): "each seconds-unit histogram **the design puts in scope**" refers to design.md, which is about to be deleted. The scope survives in the per-service guard tests and observability.md:24-28 (now every `unit="s"` histogram in the five guarded services). Leave the promoted text unchanged (the archiver never rewrites). The scope is recorded here so the reference stays resolvable.

#### Self-verify

I re-read product-spec, recon, debate, design and implementation-spec against the synthesis.

- **Captured**: every edge's rationale; R-1..R-5 and the D-4 reasoning; D-7, D-8 and D-9 with reasons; O-4 (why zero-sample histograms were fixed); open risks 1-3 (union of edges, cardinality, timeouts in (10, 15]); the 337 overlap (now moot); the Python-advisory live proof (its link to D-7 is inferred); the guard registries; the RED technique; the inline-debate gap; the 369 O-1 dependency and its overtaken ordering.
- **Also checked and confirmed recoverable or captured**:
  - recon.md@a47de0e9:92-94: every other `unit="s"` instrument is a gauge, which is why scope stopped at six plus formula_call. It is echoed in design.md@a47de0e9:55, which is also doomed, and it is code-derivable by grepping `unit="s"`. Recoverable; nothing to add.
  - recon.md@a47de0e9:68-70: no dashboard, alert or produced-signals row names the six series. Captured under low-weight follow-ups.
  - impl-spec Step 1.6: the `getattr` guard is superseded by context.md's runtime constant read. Captured.
- **Known gap**: the reason the operator reversed D-5 is absent from all five doomed files and from context.md. It is flagged as unrecorded above rather than guessed.

Verdict: complete. No irrecoverable reasoning in the doomed files is missing from this synthesis.

#### Verify round 1 folds
- Rejected: wrapper-level enforcement (making `NewHistogram` / `Histogram` / `BoundHistogram` refuse a `unit="s"` histogram without buckets). design.md@a47de0e9:69: "The test guard is the approved minimum; no wrapper-level enforcement is added." No further reason was recorded.
