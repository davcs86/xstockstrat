# SDD Ledger — Insights

Cross-feature memory of **patterns that worked**: a reusable approach, a clean abstraction, an
ordering that paid off, a perf win. This is the durable, cross-feature complement to per-feature
`context.md` (which is scoped to one feature) and the persistent complement to the `dry-reviewer`
agent (which finds duplication live but records nothing).

**Read** at the front of the pipeline — `/sdd-story` (boot), `/sdd-design` (recon + grilling),
`/sdd-spec` (governance read) — so a new feature reuses what already worked.
**Written** by `/sdd-execute` at integration / ALL-DONE when a step surfaced a pattern worth
reusing.

## Rules

- **Append newest-at-bottom; periodic lossless curation permitted.** New entries are still appended at the bottom (newest last). A periodic curation pass MAY merge duplicate/near-duplicate entries, normalize categories, and compress superseded entries — but only when every distinct lesson, every distinct piece of evidence, and a `- **Merged from**: …` provenance line are preserved. Curation is destructive-but-lossless; it never drops a unique lesson or citation.
- **One entry, one lesson.** Keep it scannable.
- **Cite evidence.** Point to a `path:line`, PR, or step so the reader can see the real thing.
- **Categories:** `reuse` · `perf` · `design` · `ordering`.

## Schema

```markdown
### <ISO date> — <feature-slug> — <category>
- **Pattern**: <what worked and why it's reusable>
- **Evidence**: <path:line or PR/step ref>
- **Rule it implies**: <one line; if it should become binding, propose a Constitution ID>
```

---

<!-- Append entries below. Newest at the bottom. -->

> Curated 2026-09-03: normalized 14 category labels to the canonical set (`execute`→`design`/`ordering`; `design round 2`→`design`; `pattern`→`design`; one `assumption` mislabel→`design`; `reuse (candidate follow-up…)`→`reuse`; and description-slot categories — "derive precedence, don't seed it", "align charts on one engine, not two", "proto/fingerprint-stability" — →`design`, with the descriptive detail already present in each entry body); merged 3 duplicate clusters (persist-strategy-scores write-through+hydrate, trigger-backfill five-discovery-surfaces, and the 069 shared-pure-gate-module loose bullet folded into its `###` entry); compressed 0 superseded entries. Lossless — every distinct lesson, evidence citation, and provenance retained. Entry count: 363→361 `### ` headings (two merges removed one duplicate `###` each; the third folded a non-`###` loose bullet).

### 2026-07-08 — backtest-debug-info — design
- **Pattern**: To add a per-bar/observability read to an engine consumed by a live loop, keep the
  hot method's return type frozen and add a sibling (`evaluate_with_series()` beside `evaluate()`),
  the wrapped one delegating — protects mocking tests and the feature-048 caller from a blast-radius
  change while surfacing the extra data.
- **Evidence**: `services/xstockstrat-analysis/app/services/evaluator.py:74`; caller `app/engine/live_loop.py:119`; design.md § Chosen Approach.
- **Rule it implies**: prefer an additive sibling over widening a shared return contract (reinforces C-04/P-03; no new ID needed).

### 2026-07-09 — backtest-debug-info — reuse
- **Pattern**: When a diagnostics/observability read spans two engine paths, funnel per-row assembly
  through one shared builder (`_build_bar_diagnostic`) and a shared finalize pass — both paths satisfy
  the DRY pre-commit (jscpd) gate and the enum-default (C-04) init happens in exactly one place.
- **Evidence**: `services/xstockstrat-analysis/app/handlers/servicer.py` `_build_bar_diagnostic` /
  `_finalize_symbol_diagnostics`; PR #750.
- **Rule it implies**: a cross-path per-item transform gets one builder, not a copy per path.

### 2026-07-09 — backtest-debug-info — ordering
- **Pattern**: A proto→codegen→DB→service→UI feature executes cleanly as stacked step branches
  (`feature-steps/<slug>-step-N` each based on the prior) so the tip carries the cumulative diff and the
  feature branch fast-forwards to it for one integration PR. Provision the codegen toolchain on the host
  from the module proxy (`go install …/buf`) when GitHub-releases egress is blocked, and validate it
  reproduces committed stubs byte-for-byte before touching any `.proto`.
- **Evidence**: PRs #746–753; `Dockerfile.codegen` version pins.
- **Rule it implies**: verify the codegen toolchain against the committed stubs (empty diff) before the first proto edit.

### 2026-07-13 — cross-stock-score-derivation — design
- **Pattern**: When derived data must stay valid only for the *content* that produced it (here:
  backtest evidence valid only for the strategy definition it executed), stamp each row with a
  **canonical content fingerprint** (sha256 of the stored JSONB, non-behavioral keys excluded,
  always hashed from the DB-returned form) and make eligibility a fingerprint-equality predicate —
  not an `updated_at`-style timestamp comparison. Timestamps failed three ways the design debate
  proved concretely: unrelated writers bump them (live-toggle/deactivate), they can't tell *which*
  content an in-flight writer executed (mid-update race), and they can't reject look-alike callers
  (a run keyed to the right id but executing different content).
- **Evidence**: `docs/roadmap/features/065-cross-stock-score-derivation/design.md` § Chosen
  Approach (fingerprint mechanics verified by the round-2 design-adversary);
  `services/xstockstrat-analysis/app/repositories/strategies.py:54-93` (`updated_at` bumped by
  update, set_live_enabled, and deactivate alike).
- **Rule it implies**: content-scoped validity gets a content hash, not a clock; hash only the
  stored (post-JSONB-round-trip) form so every writer sees identical bytes.

### 2026-07-13 — cross-stock-score-derivation — reuse
- **Pattern**: Seeding a **unit-test layer in a large e2e-only frontend** without an unearnable
  coverage floor: set vitest `coverage.all: false` so the threshold applies only to files a unit test
  actually exercises (grows as tests are added), instead of `include: ['src/**']` which counts every
  untested module as 0%. Pairs with node-environment logic-only tests (`src/lib/**`) and an lcov
  reporter matching the existing `node-test` CI artifact contract.
- **Evidence**: `services/xstockstrat-ui/vitest.config.ts` (`all: false`, `src/lib` scope),
  `src/lib/scoreDisplay.test.ts`; `.github/workflows/ci.yml` `node-test` matrix (feature 065 step 13).
- **Rule it implies**: when adding coverage gates to a codebase with large untested surface, gate on
  tested files, not the whole tree — a floor you can't reach on day one gets disabled, not met.

### 2026-07-21 — fix-custom-formula-allnone — reuse
- **Pattern**: Decoding a `google.protobuf.Struct` response field with `dict(resp.field)` +
  `isinstance(raw, (list, tuple))` silently **drops every list value** — `Struct.update()` marshals a
  native list into a proto `ListValue`, which is not a `list`/`tuple`, so the gate skips it and any
  `[None]*n` fallback yields an all-`None` series (here: empty backtest `indicators` → `ENTRY_NEVER_TRUE`).
  Use `json_format.MessageToDict(struct)` for the recursive `ListValue`→native unwrap (already the
  inbound-decode pattern on the indicators side), and NaN/length-normalize the result rather than
  assuming the producer returns full-length series.
- **Evidence**: `services/xstockstrat-analysis/app/services/evaluator.py:185-191` (the buggy gate);
  producer `services/xstockstrat-indicators/app/handlers/servicer.py:171-176` (`Struct().update(...)`),
  `:126` (`MessageToDict` inbound); feature 067 recon.md § Root Cause + design.md.
- **Rule it implies**: never index/`isinstance`-filter a `Struct` field's raw values — recursively
  convert (`MessageToDict`) before use; reinforces P-03 (no silent drop) without a new ID.

### 2026-07-21 — backtest-results-visualization — design
- **Pattern**: "Store what you serve" — for a persisted payload whose only consumer is the RPC
  that returns it verbatim (no SQL ever inspects it), store the serialized proto message itself
  (`SerializeToString()` → BYTEA, `FromString()` on read) instead of JSONB or normalized rows.
  Sidesteps the NaN/Inf JSON round-trip trap (fails.md 2026-07-21 — `profit_factor` is
  legitimately `inf` on no-loss runs), gives byte-exact parity between the fresh response and the
  historical read (C-10(b) for free), and needs zero row↔proto mapping code. Pair it with a FK to
  the summary/list table so payload-exists ⇒ listed-exists stays structural.
- **Evidence**: feature 068 design.md § Chosen Approach + § Rejected Alternatives (JSONB,
  normalized rows); adversary round-1 objection 4 (FK existence-parity).
- **Rule it implies**: byte-serialized proto is the default encoding for read-back-only payload
  columns; JSONB only when SQL must query inside the payload (and then never with non-finite
  floats — fails.md 2026-07-21).

### 2026-07-24 — 069-strategy-reentry-cooldown — design
- **Pattern**: When two code paths must apply the *same* rule via a shared helper (here: backtest and
  live loop both calling `is_cooldown_active`), sharing the *function* is not enough — a cross-cutting
  input invariant (tz-aware-UTC datetimes) will silently drift if it is enforced by a comment at each
  call site. Make the shared piece a single **pure** gate module (`app/services/cooldown.py`, no
  DB/proto/gRPC imports) consumed identically by both engines, and enforce the invariant **inside the
  helper** (raise `ValueError` on a naive datetime) with a direct unit test on the guard, so a third
  call site or a careless edit fails loudly instead of reintroducing the two-paths-drift failure the
  shared helper was meant to prevent (cf. fails 056). This made backtest/live parity (FR-4) directly
  unit-testable. Complements C-10(b): the parity test proves the callers agree; the internal guard
  proves they *can't* feed the helper incompatible inputs. Corollary: feed both call sites the **same**
  time source (bar time), never one wall-clock + one bar-time.
- **Evidence**: `docs/roadmap/features/069-strategy-reentry-cooldown/design.md` § Chosen Approach
  (`cooldown.py` `_require_aware`); 5-round design debate (the naive/aware split was flagged R2, "fix by
  comment" rejected R3, moved inside the helper R4).
- **Rule it implies**: a shared helper reused across paths owns its input-contract enforcement (assert
  inside + a dedicated guard test), not a convention repeated at each call site — reinforces C-10(b), no new ID.
- **Merged from**: 2 entries (both 2026-07-24) — the `### ` design entry and a loose bullet restating the same shared-pure-gate-module lesson (added: the pure/no-imports module detail and the same-time-source corollary).

### 2026-07-24 — 069-strategy-reentry-cooldown — design
- **Pattern**: A proto3 scalar where the zero value is a *meaningful distinct choice* from "unset" (here:
  `cooldown_days = 0` = no cooldown vs. unset = platform default) MUST be declared `optional` (explicit
  presence) — `HasField`/`isFieldSet` is illegal on a plain scalar, and a bare `?? 0` / `x or default` /
  truthy `if x:` read collapses explicit-0 into unset, silently corrupting data (an unset field gets
  written back as an explicit 0 on the next edit). Verified the generated-code contract against Context7
  before designing the UI read: protobuf-es `optional int32` → `field?: number | undefined`, and
  `msg.field = 0` sets presence true. Same trap recurs at three layers — proto declaration, Python
  `get_int` config read (`v.int_val or default`), and the TS `?? 0` seed — each must be handled, not just
  the proto.
- **Evidence**: `design.md` § Chosen Approach (proto `optional`, UI `!== undefined ? String() : ''`,
  omit-on-blank submit); Context7 `/bufbuild/protobuf-es` presence contract; config zero-trap documented
  (not fixed) matching the `analysis.scoring.shrinkage_days` precedent.
- **Rule it implies**: if a scalar's zero is a real choice, declare it `optional` and check presence at
  every read/write layer — never `?? 0`, `x or default`, or a truthy guard; reinforces P-03 (verify the
  decoder/codegen contract), no new ID.

### 2026-07-26 — 071-backtest-time-window — design
- **Pattern**: A "warm-up is verified at runtime, so the constant is safe" defense must be checked
  against **each indicator's actual output contract**, not the warm-up helper's signature. Here
  `_first_resolved_index` infers warm-up from a `None` head, but `ewm(adjust=False)` (EMA/MACD) and
  `cumsum/arange` (VWAP) emit a finite float at index 0 — so the observed warm-up is `0` and any
  `p >= w` guard is *inert precisely for the path-dependent indicators a history prefix affects most*.
  Corollary: for an IIR indicator, `period` is a convention, not a bound (`e^-2 ≈ 13.5%` seed weight
  remains at `period`); use a convergence multiple when "already warm" is a requirement.
- **Evidence**: `services/xstockstrat-indicators/app/services/indicators_engine.py:48-51,62-84,110-118`
  vs `services/xstockstrat-analysis/app/handlers/servicer.py:1582-1588`; feature 071 design.md
  § Rejected Alternatives; adversary round-1 F-07 finding.
- **Rule it implies**: reinforces **P-03** — before relying on a runtime guard, prove it can actually
  fire for every input class it claims to cover; a guard that cannot fail is not a guard.

### 2026-07-26 — 071-backtest-time-window — design
- **Pattern**: Rendering an existing proto enum value or UI affordance **unreachable** is the mirror of
  ledger fail 067 and is strictly more dangerous: appending an enum value breaks `tsc` against an
  exhaustive `Record<Enum,…>`, but making one unreachable is compile-clean and silently leaves dead,
  now-misleading UI copy. Check reachability of what you are about to orphan, not just compilation of
  what you are adding.
- **Evidence**: forcing `warmup_bars = 0` would have orphaned `ACTION_LABEL[BarAction.WARMUP]` and
  `NO_TRADE_MESSAGE[NoTradeReason.ENTIRE_RANGE_WARMUP]`
  (`services/xstockstrat-ui/src/components/insights/BacktestDiagnostics.tsx:9-27,137,153`); feature 071
  design.md § Rejected Alternatives.
- **Rule it implies**: extends **C-10(a/d)** — enum/affordance *reachability* is part of integration
  completeness; pair a change that can orphan a branch with a test that still exercises it.

### 2026-07-26 — 071-backtest-time-window — design
- **Pattern**: A silent pre-existing truncation makes "no behavior change" claims false in the
  *opposite* direction from the one you expect. Analysis never paginated `GetBars`, so marketdata's
  default `pageSize := 500` with `ORDER BY time ASC LIMIT` already truncated every ~504-trading-day
  max-range backtest. Adding correct pagination is therefore itself a behavior change
  (`trading_days` 499 → ~503) that shifts feature-065 evidence weights — the fix and the regression
  arrive together.
- **Evidence**: `services/xstockstrat-marketdata/internal/service/marketdata_service.go:124`,
  `internal/repository/marketdata_repo.go:88-90`; `services/xstockstrat-analysis/app/handlers/servicer.py:357`;
  feature 071 recon.md Risk 1 + design.md § 4.
- **Rule it implies**: when adding pagination to an unpaginated caller, measure the *current* silent
  cap first and state the delta — "correctness fix" and "no behavior change" are rarely both true.

### 2026-07-26 — 070-strategy-partial-update — design
- **Pattern**: Before adding a value to a proto enum, grep the **TypeScript BFF** for an exhaustive
  allow-list over it, not just exhaustive `Record<Enum,…>` render maps. `insightsBff.ts:46-49` gates
  admin scope with `op === REGISTER || op === UPDATE || op === DEACTIVATE`; a new
  `STRATEGY_OPERATION_PATCH = 4` would fall through as *non-mutating* and **skip `requireAdminScope`**,
  silently collapsing defense-in-depth to the backend's own check. A render-map miss is a compile
  error (067); an **authorization** allow-list miss compiles cleanly and is a security regression.
- **Evidence**: `services/xstockstrat-ui/src/lib/insightsBff.ts:46-49` vs
  `services/xstockstrat-analysis/app/handlers/servicer.py:1352`; feature 070 design.md
  § Rejected Alternatives (the decisive argument for FieldMask over a PATCH op).
- **Rule it implies**: extends **C-10(a/d)** — enumerate *authorization* switches over an enum, not
  only display switches; the failure mode is silent and security-relevant.

### 2026-07-26 — 070-strategy-partial-update — design
- **Pattern**: A partial-merge built on `MessageToDict` needs **one uniform rule**, never
  "scalars from the proto object, messages from the dict." `MessageToDict` omits default-valued
  no-presence fields, so a masked `components: []` never reaches the dict and a deliberate clear
  silently no-ops, while reading a masked-unset `Struct` off the proto persists `{}` where the key was
  previously absent — changing the JSONB key set and therefore any content fingerprint. The correct
  shape is AIP-161: `base[p] = full[p]` if present else `base.pop(p, None)`.
  `always_print_fields_with_no_presence=True` is **not** a fix — it targets only no-presence fields and
  injects `params: {}` / `active: false` churn.
- **Evidence**: `services/xstockstrat-analysis/app/handlers/servicer.py:1373-1376,1787-1790`;
  `packages/proto/analysis/v1/analysis.proto:230,236-238,245`; feature 070 design.md § 1.
- **Rule it implies**: reinforces **P-03** — verify the serializer's omission contract before designing
  merge semantics on top of it; presence rules differ per field kind and a two-rule merge will diverge.

### 2026-07-27 — 071-backtest-time-window — design
- **Pattern**: When a value is **read at the top** of a per-item loop but **written at the bottom**,
  memoizing it in a shared cache silently makes item 1 behave differently from items 2+.
  `warmup.required_prefix_bars` reads the declared-formula-warm-up cache before fetching bars, while
  `_compute_evaluated_warmup` fills it after computing series — so the first symbol of a
  formula-using strategy sized its prefix from an empty cache (no prefix, short-warmed) and every
  later symbol got the full one. The result then depends on symbol *order*, which no single-symbol
  test can see. `required_prefix_bars`' own docstring already stated the contract ("must be
  pre-populated by the caller"); nothing enforced it.
- **Evidence**: `services/xstockstrat-analysis/app/handlers/servicer.py` `_prefetch_formula_warmups`
  / `_declared_formula_warmup`; test
  `TestPrefixFormulaCost::test_every_symbol_pays_the_same_prefix`; feature 071 context.md § step 6.
- **Rule it implies**: reinforces **C-08** — a lazily-filled cache read earlier in the same iteration
  than it is written needs a **multi-item** test asserting item 1 and item N behave identically. A
  docstring stating "caller must pre-populate" is a claim, not a guarantee.

### 2026-07-27 — 071-backtest-time-window — design
- **Pattern**: A determinism assertion over a protobuf message must **clear the fields that differ
  per run by construction** (`backtest_id` uuid, `completed_at` stamp) rather than fall back to a
  field-by-field comparison. Left in, byte-identity is vacuously false and the natural next move —
  comparing a hand-picked subset of metrics — is exactly the weaker check that lets a real drift
  through. Likewise, a frozen-clock test needs a paired **teeth test** showing the unfrozen path
  genuinely moves; otherwise an inert patch reads as a passing determinism proof.
- **Evidence**: `services/xstockstrat-analysis/tests/test_analysis_servicer.py` `_canonical`,
  `TestWindowDeterminism::test_the_frozen_clock_test_has_teeth`.
- **Rule it implies**: extends **P-06** — when a test asserts "X does not change Y", add the
  companion assertion that something *does* change Y, so a no-op harness can't masquerade as a pass.

### 2026-07-27 — 071-backtest-time-window — design
- **Pattern**: A mock that **echoes a request field back** as its response cannot distinguish a
  correct consumer from an incorrect one. `mock-backend.ts` returned `req.range` as both
  `requestedRange` and `gap`, so an e2e asserting the backfill action's range would pass whichever
  field the UI read. Only once 071 made the two genuinely differ (the gap is the *pre-window* span)
  did the assertion acquire meaning.
- **Evidence**: `services/xstockstrat-ui/e2e/fixtures/backtests.ts` `prefixGapRange`;
  `e2e/insights/backtest-coverage.spec.ts` "backfill action fills the pre-window warm-up gap".
- **Rule it implies**: reinforces **C-12** — a fixture whose fields are all equal to each other (or
  to the request) tests nothing about which field a consumer picked; make the distinguishing fields
  distinguishable.

### 2026-07-27 — 072-backtest-result-attachment — design
- **Pattern**: When designing an attachment/export format, the fidelity question is decided by the
  **producer's** JSON contract, not by the format's expressiveness. `MessageToDict` maps int64 to a
  JSON **string** and non-finite doubles to `'NaN'`/`'Infinity'` — executed, not inferred:
  `bar_index` → `7` (`int`) but `volume` → `'51234567'` (`str`), `vwap` → `'NaN'`,
  `profit_factor` → `'Infinity'`. Any flat/untyped format (CSV) therefore cannot round-trip, because
  two numeric-looking columns must reconstruct to different Python types and `csv.DictReader` returns
  only `str`; `json_format` also refuses to parse `'nan'` back. The safe shape is to attach the
  producer's own dict verbatim, so fidelity holds *by construction* rather than via a hand-written
  reassembler wearing a fidelity label.
- **Evidence**: `packages/proto/analysis/v1/analysis.proto:121,127`; `json_format.py:315-324`,
  `:1045-1046`; feature 072 design.md § Rejected Alternatives.
- **Rule it implies**: extends the 2026-07-21 **P-03** entry from decode to **encode** — verify the
  serializer's contract in *both* directions before designing a format on top of it.

### 2026-07-27 — 072-backtest-result-attachment — design
- **Pattern**: Choose between two mechanisms by **failure asymmetry**, not by best-case efficiency.
  `ResourceLink` defers bytes (better best case) but its worst case is *unrecoverable*: the agent is
  stateless (no in-memory store, `instance_count > 1` safe), so a dangling link means the data is
  gone and the user re-runs the work. `EmbeddedResource`'s worst case is merely verbose. Decisive
  detail: the producer **cannot know at emit time whether the link would resolve** — feature 068's
  detail write is best-effort and nothing in `BacktestResult` reports whether the row landed, so the
  link is a promise with no means to check it.
- **Evidence**: `services/xstockstrat-analysis/app/handlers/servicer.py:527-528,1398-1399,1403,1412-1413,1513-1515`;
  `services/xstockstrat-agent/CLAUDE.md` § OAuth (FR-B13); feature 072 recon.md § Risks 1-7.
- **Rule it implies**: before designing a reference/pointer to data another feature persists
  best-effort, check whether the referrer can *detect* a failed persist. If it cannot, prefer
  carrying the value over referencing it.

### 2026-07-27 — 072-backtest-result-attachment — design
- **Pattern**: A second grilling round on an **already-approved, already-specced** design is worth
  running when the first round closed on estimates. Round 2 here left the chosen approach untouched
  but still paid for itself: measuring the payload (5 symbols × 504 bars) showed the inline summary
  is **1.0 KB**, not the ~2 KB assumed, and gzip is **103 KB**, not the ~53 KB assumed — a 2× error
  that an approved acceptance criterion was resting on. It also caught an AC-1 test bound
  (`< 8_000` bytes) loose enough to tolerate a ~4× regression, making the guard decorative. Crucially
  it was still *cheap* to act on: **F-09 freezes step bodies only once `/sdd-execute` dispatches**, so
  check `**Status**: pending` on every step before concluding a correction is too late.
- **Evidence**: `docs/roadmap/features/072-backtest-result-attachment/{design.md,product-spec.md,implementation-spec.md}`;
  feature 072 context.md § round 2.
- **Rule it implies**: extends **C-01** — a number that reaches an acceptance criterion must be
  measured, not estimated. If a design closes with figures nobody ran, a follow-up round that only
  measures them is a good trade even when the decision does not change.

### 2026-07-27 — 072-backtest-result-attachment — design
- **Pattern**: When a feature writes a decision rule into the ledger, later rounds of that **same
  feature** must be checked against it. Round 2 proposed swapping the attachment to gzip, which would
  have inverted the failure-asymmetry rule this feature had recorded one day earlier and used to
  reject `ResourceLink`: a truncated gzip stream has no trailer and no CRC, so host truncation or an
  unknown-mime drop is total loss — exactly the "unrecoverable worst case" that disqualified the link,
  whereas compact JSON truncates to a readable head. Citing a rule against one option while ignoring
  it for another is the failure mode to watch for.
- **Evidence**: `insights.md` 2026-07-27 (072 design, failure asymmetry) vs the round-2 gzip proposal;
  feature 072 design.md § Rejected Alternatives.
- **Rule it implies**: reinforces **P-03** — a self-authored ledger rule binds the feature that wrote
  it. Re-read your own entries before adopting a change that trades the same axis.

### 2026-07-27 — 072-backtest-result-attachment — ordering
- **Pattern**: When a step's verification cannot pass standalone because a *later* step adapts the
  test it breaks, the F-05-clean split is to carry **only the minimum adaptation** in the breaking
  step's commit, not to merge the two steps or to commit red. 072's step 3 changed
  `run_backtest`'s return shape, which reddens one assertion in a test step 4 owns; step 3's commit
  carried that single line and step 4's added the nine new tests. One commit per step, every commit
  green, and the pairing stays visible in history instead of being collapsed.
- **Evidence**: feature 072 `implementation-spec.md` § Step Dependencies; commits
  `feat(072): step 3` / `test(072): step 4`.
- **Rule it implies**: refines **F-05** — "commit only when green" does not force merging a
  red-green pair into one commit; it forces the *green-making minimum* to travel with the change
  that broke it.

### 2026-07-29 — 079-remove-mcp-sse-transport — design
- **Pattern**: A grep-based acceptance criterion written to be "mechanical and objective" can be
  **unsatisfiable by the correct implementation**, and the failure is invisible until someone tries to
  run it. Here AC-5 demanded zero repo hits for `/sse|/messages|MCP_SSE_PORT` outside a NOT-changed
  list — but the feature's own 404 branch must name the removed paths, and its own deprecated-env
  fallback must name the old var. Three candidate replacements each failed a different way when
  actually executed: "hard zero repo-wide" fails on `docs/roadmap/features/**` (the SDD pipeline's own
  artifacts name the symbols being removed); a **marker-token filter** (pipe survivors through
  `grep -viE 'deprecat|removed|legacy|404'`) produces false negatives on legitimate survivors carrying
  no marker word on their own line, and pressures the author to contort code to satisfy a grep; and a
  **file-granularity allow-list** is worst of all — allow-listing the one file that legitimately
  survives also exempts the stale comment inside it that the gate existed to catch. What works: two
  tiers — a hard mechanical zero for **symbols that cease to exist** (no legitimate survivor is
  possible, so it catches missed renames), plus a **line-granularity** enumeration for the rest, with
  each survivor justified. Anything that must not hide gets pinned **by name** in a requirement rather
  than left to the gate.
- **Evidence**: feature 079 `product-spec.md` AC-5 (restated), `design.md` §4; the exempted line was
  `services/xstockstrat-agent/app/main.py:125-128` (SSE rationale inside `_authorized`, which survives
  the route deletion — recon Risk 3).
- **Rule it implies**: before writing a grep as an acceptance gate, **run it against the intended
  post-change tree**. A gate that has never been executed is a claim, not a check — the same shape as
  the 2026-07-27/2026-07-29 `fails.md` entries, moved from test evidence to gate design. Prefer
  zero-hit gates on symbols that will not exist over substring gates on vocabulary that legitimately
  survives.

### 2026-07-29 — 079-remove-mcp-sse-transport — design
- **Pattern**: Extracting `main()` out of `if __name__ == "__main__":` is what makes an
  entrypoint-dispatch requirement testable at all. The proposed plan tested `resolve_transport()`'s
  **return value** and called that coverage of "MCP_TRANSPORT=sse still starts a working server" — but
  the string→server dispatch lived in the `__main__` block, which pytest never reaches, so six green
  tests would have proven nothing about the acceptance criterion they were written for. A three-line
  extraction (`def main(): ...` + `if __name__ == "__main__": main()`) leaves `python -m app.main`
  unchanged and lets a test monkeypatch `asyncio.run`/the runners and assert **which** was selected.
- **Evidence**: feature 079 `design.md` §2; `services/xstockstrat-agent/app/main.py:216-227`;
  `services/xstockstrat-agent/Dockerfile:21` (`CMD ["python","-m","app.main"]`).
- **Rule it implies**: when an acceptance criterion is about *what the process does at startup*, check
  where that decision physically lives before writing its test. Logic in `__main__` is unreachable
  from the suite; a one-shot manual run against a real socket is a demonstration, not a regression
  guard (see `fails.md` 2026-07-27). Extract the dispatch instead.

### 2026-07-29 — 080-fix-backfill-timeframe-enum — reuse
- **Pattern**: To prove a deprecated-field migration is *complete*, sweep **producers and readers as
  two separate passes**, and add a third pass for **untyped surfaces**. The producer pass (grep the
  message type name per language) is the one everybody runs; it found 5 of 7 sites. The reader pass
  (grep the *field accessor* — `\.Timeframe\b` / `\.timeframe\b` — not the type) is what surfaced the
  decisive defect, because a reader binds the field to a local at a distance from any type name. The
  untyped pass (ledger `Struct` / `map[string]interface{}` / log + OTel attributes / hand-rolled JSON)
  catches sites where **no generated field and no deprecation lint signal exist at all** — two were
  found this way and would have persisted `""` into an append-only store forever. Bonus heuristic that
  paid off: in a tree that annotates deprecated reads with `//nolint:staticcheck // SA1019`, a hit
  **without** the nolint is a signal to check the field's type rather than assume scope — that is how
  `marketdata_service.go:288,330` was correctly excluded (already `commonv1.Timeframe`).
- **Evidence**: feature 080 `design.md` § Readers sweep (the full classified table, with the
  re-runnable grep method); the sites it found that three producer-oriented rounds missed —
  `services/xstockstrat-ingest/app/handlers/servicer.py:153,161`,
  `services/xstockstrat-marketdata/internal/handler/marketdata_handler.go:258`,
  `internal/service/marketdata_service.go:588-591`.
- **Rule it implies**: reinforces **C-10(b)** — "every read path" includes readers reached through a
  local variable and values copied into untyped payloads. A type-name grep alone systematically
  under-reports, and it under-reports in the direction that looks complete.

### 2026-07-30 — 082-fix-fmp-config-boot-only — design
- **Pattern**: When the true regression test would require an expensive or fragile dependency (here:
  routing a live-toggle test through the real `fmp.Client` would mean an outbound HTTP call to
  FMP's actual API), don't add the fragile end-to-end test — **compose the proof from narrower unit
  facts plus one written, inspectable argument**. This feature proved "the boot-time fix + the
  live-gate behavior together satisfy the acceptance criteria" via three pieces: (1) a canary test
  that the extracted constructor always returns non-nil, (2) a one-line, branch-free passthrough
  assignment verified correct by inspection (`s.fundamentals = fundamentals`), and (3) an existing-
  pattern toggle test proving the live gate is correct given a non-nil source. The design-adversary
  caught two rounds in a row that a single "linking" test either didn't touch the actual bug site or
  would have required real network calls — the fix was to name the composition explicitly in
  `design.md`, not to force a fragile integration test into existence.
- **Evidence**: `docs/roadmap/features/082-fix-fmp-config-boot-only/design.md` § Chosen Approach
  point 5, § Rejected Alternatives ("thread the real fmp.Client..."); 2-round design debate,
  round-1 and round-2 adversary objections (`context.md` § sdd-design session).
- **Rule it implies**: extends **P-06** — when the fully-faithful regression test is disproportionate
  (network calls, real dials), decompose the claim into unit-testable facts plus a named,
  inspectable invariant (a one-line passthrough, an unconditional call site) rather than skipping
  coverage or forcing a fragile end-to-end test. State the composition explicitly so a reviewer can
  audit the chain, not just the individual tests.

### 2026-07-31 — 083-ui-revamp-opportunities-first — design
- **Pattern**: To add durable, per-conversation state (a Copilot chat thread) **without a new DB pool**
  when the F-06 budget is at the 20-connection cap, reuse the **ledger append-only store** instead of
  giving the stateless service its own database: `AppendEvent` with `stream_key="<domain>:{user_id}:{id}"`
  + a schemaless `google.protobuf.Struct` payload + `idempotency_key`, replayed via `QueryEvents(stream_key)`
  (`sequence` monotonic per stream). No new pool, no migration, no new schema. **Precondition:** the data
  must be genuinely append-only — ledger events are immutable, so a UX with edit/delete/clear-history
  cannot use it; confirm that before choosing this home.
- **Evidence**: `packages/proto/ledger/v1/ledger.proto:14-15,33-61`; feature 083 design.md § Chosen Approach
  point 3 (Copilot), verified by the round-2 design-adversary against the proto.
- **Rule it implies**: honors **F-06** — for append-only per-entity state, an existing append-log keyed by
  `stream_key` is a no-new-pool persistence home; prefer it over a new service DB when the pool budget is full.

### 2026-07-31 — 083-ui-revamp-opportunities-first — design
- **Pattern**: Before adding an inter-service edge to read a value, check the **root dependency-graph
  direction** first — the natural reader may already be dialed from the other side, so a new synchronous
  edge would create a gRPC/`WAIT_FOR` **cycle**. Here portfolio needed the resting-STOP price from trading,
  but trading→portfolio already exists; a `portfolio→trading` read edge would have closed a boot-order cycle.
  The non-cyclic fix: portfolio (which already consumes ledger events for position state) learns the stop
  from trading's **ledger order-event** — eventual-consistency on the derived value in exchange for no cycle.
  Corollary caught the same round: a "conviction %" that ranks an **order-opening** queue must have its
  formula pinned at design time (deterministic ordinal), and an action verb (EXIT vs TRIM) must never be
  **synthesized from an undefined threshold** on a trade surface — collapse to the tag the source data
  actually supports and let the human choose.
- **Evidence**: feature 083 design.md § Rejected Alternatives (portfolio→trading, TRIM/EXIT, conviction-%);
  root `CLAUDE.md` § Inter-Service Dependencies (trading→portfolio); `services/xstockstrat-portfolio/internal/service/portfolio_service.go:69-88` (dials ledger/marketdata/notify only).
- **Rule it implies**: reinforces **P-03**/**C-10** — for a new cross-service read, verify the graph
  direction and prefer an existing event channel over a reverse synchronous edge; never manufacture a
  trade-action label or a ranking number from an undefined model on an order surface.

### 2026-08-02 — mcp-tools-alignment-triage — design
- **Pattern**: The durable antidote to MCP-surface drift is a **descriptor-parity / return-shape contract test** over each hand-written dict→proto request builder and each projection, mirroring the one guard that kept `run_backtest` honest: `test_backtest_view.py::test_summary_key_set_covers_every_proto_field` asserts the agent's field set equals `<Message>.DESCRIPTOR.fields_by_name` minus an explicit `_INTENTIONALLY_UNSET` set, so a newly-added proto field fails the test until the builder/projection carries it (or explicitly opts out). Applying the same guard to the `RegisterFormulaRequest`, `ScreenCriterion`, `SignalSource`, and `EmitAlertRequest` builders would have caught F-3/F-4/F-6/F-10 at commit time instead of via a manual audit.
- **Evidence**: `services/xstockstrat-agent/tests/test_backtest_view.py` (the template); report RC-1 + meta-cause (`docs/reports/2026-08-01-mcp-tools-alignment-triage.md`).
- **Rule it implies**: reinforces **C-10** — every agent request builder / response projection that mirrors a proto gets a descriptor-parity test with an explicit opt-out set; new proto fields then fail closed rather than silently dropping off the MCP surface.

### 2026-08-02 — 093-fix-mcp-extract-credentials — design
- **Pattern**: When a "credential/secret handling" bug tempts a quick fix that *reads a secret from
  ordinary config*, check the platform's secret model first — if secrets are `is_secret` **references**
  that the config server **redacts** on read, then a plaintext config credential is both a C-05
  violation AND gets disclosed unredacted by any read tool. The honest minimal fix is often to make the
  broken capability **loudly unsupported** (raise a clear error — the "surface, don't swallow" win)
  rather than entrench the antipattern; defer the real resolver as its own feature. Second lesson
  (RC-1): a config/read helper that projects a **single oneof field** (`v.string_val or None`) silently
  returns `None` for every other type — a `value_type='float'`/`'bool'` key never resolves regardless
  of scope. Stringify the **active** oneof (`WhichOneof` → `str(getattr(...))`) and test the projection
  with a non-string fixture, or the "fix" leaves the key broken for a different reason than the report
  blamed.
- **Evidence**: feature 093 design.md §1–2 + Rejected Alternatives; `services/xstockstrat-agent/app/client.py:693` (string_val-only) vs `:872-876` (the correct WhichOneof projection); `services/xstockstrat-config/CLAUDE.md` invariant #6.
- **Rule it implies**: reinforces **C-05**/**P-03** — never resolve a secret from non-`is_secret` config; and extends the RC-1 antidote to *projection* helpers, not just request builders (test the returned value for a non-string type).
### 2026-08-02 — 092-fix-mcp-writepath-authz — design
- **Pattern**: When an ungated internal RPC is flagged for "missing authz," first enumerate **who
  actually calls it and what each caller sends** before choosing a gate — the caller set decides the
  model. Here every `EmitAlert` caller was unauthenticated/internal (analysis loops send no metadata;
  the agent sends only `x-mcp-secret`), so (a) an admin-bit gate breaks every caller, and (b)
  enforcing `x-mcp-secret` **inverts** the trust boundary — the one *external* caller (the OAuth-gated
  agent) is the only one that sends the secret, while trusted internal callers don't. The correct
  answer for a low-severity, no-admin-semantics RPC behind the private network was an **explicit
  internal-service-caller contract** (documented + tested), not a per-call gate. Corollary: when a
  hardcoded elevated credential is replaced by the caller's real derived scope, that is an intended
  **access reduction** for non-privileged callers — call it out in the product-spec, don't let it
  read as a regression. And "function X is now orphaned → delete it" is an absence claim: grep for
  live refs (tests/docstrings) first — deleting past a test assertion breaks collection.
- **Evidence**: feature 092 design.md §3 + Rejected Alternatives; `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts:30`; caller survey in recon.md.
- **Rule it implies**: reinforces **P-03**/**C-01** — pick an authz model from the verified caller set, not the RPC in isolation; grep-verify every "orphaned/only-affected" absence claim at the design gate.
### 2026-08-02 — 091-fix-mcp-config-key-registry — design
- **Pattern**: To audit **row creation** on a table written via `INSERT … ON CONFLICT DO UPDATE`, add a
  dedicated **`AFTER INSERT`** trigger — never widen an existing `BEFORE UPDATE` audit trigger to
  `BEFORE INSERT OR UPDATE`. Under `ON CONFLICT DO UPDATE` the update path fires the `BEFORE INSERT` arm
  (for every proposed row, `OLD` NULL → a phantom `old_value=NULL` "creation" audit row, even on a no-op
  re-write) *and* the `BEFORE UPDATE` arm → two audit rows per update and an uncorrelatable creation vs
  update log. `AFTER INSERT` fires only for rows *actually* inserted (the conflict/update branch does not
  fire it), so creation is audited exactly once and the update path stays untouched. Second half of the
  same design: a write-time **existence gate must be scoped-EXACT to the table's `ON CONFLICT` conflict
  key** (here `(namespace,key,environment,trading_mode)`), not broadened to mirror a read predicate
  (`… OR trading_mode='all'`) — broadening lets a write "find" a broader row then INSERT a distinct
  narrower one, manufacturing a duplicate the read paths resolve nondeterministically (no `ORDER BY`
  precedence).
- **Evidence**: feature 091 design.md §1–2; `services/xstockstrat-config/migrations/001_config_tables.up.sql:40,49-51`; `services/xstockstrat-config/src/grpc/configServiceImpl.ts:316-325,343`.
- **Rule it implies**: reinforces **F-01**/**C-08** — audit-on-create is an `AFTER INSERT` trigger in a
  new migration, and any existence/dedup gate matches the exact conflict-key grain of the write it guards.
### 2026-08-02 — 086-fix-mcp-formula-lifecycle — design
- **Pattern**: To make a cross-service resource **safely deletable** without a reverse dependency edge, use **soft-delete + a surfaced `deleted` flag + run-time flagging at the existing consumer**, not a hard reference-checked delete that dials the consumer. Here indicators soft-deletes a formula (`deleted_at`, exposed as `FormulaDefinition.deleted`), keeps `get_by_id` deleted-agnostic so strategies already referencing it keep evaluating, and analysis — which already fetches each referenced formula via `GetFormula` at strategy-write (`_fetch_formula_outputs`) and at the backtest warmup prefetch (`_declared_formula_warmup`) — refuses *new* bindings to a deleted formula and appends a user-visible line to a new additive `BacktestResult.warnings` field. Zero new inter-service edges, zero new DB pool. The key move: a "soft delete" is only honest if the deleted state is **surfaced by every read path AND flagged in the run output** — otherwise it silently hides a hard-delete (the adversary's AC-dishonesty objection). Reuse the consumer's *existing* fetch site as the detection point rather than adding `deleted` to the hot-path RPC response (avoids a multi-call-site blast radius).
- **Evidence**: `docs/roadmap/features/086-fix-mcp-formula-lifecycle/design.md` §§ Chosen Approach 2/4, Rejected Alternatives; analysis `_fetch_formula_outputs` (`servicer.py:194-201`), `_declared_formula_warmup` (`servicer.py:1151`); root CLAUDE.md dep graph (analysis→indicators already exists, reverse edge would cycle — ledger 2026-07-31 083).
- **Rule it implies**: extends **C-10(b)** and **F-06** — for a deletable resource another service depends on, prefer soft-delete + surfaced flag + run-flag at the consumer's existing fetch site over a reverse referential-delete edge; and "soft delete" is not honest unless the deleted state is observable in reads and flagged in runs.

### 2026-08-02 — 097-remove-x-mcp-secret-header — design
- **Pattern**: Writing a **removal feature's** replacement doc/comment text is easy to get subtly
  wrong twice, both caught only at execute time, not spec time. First: when a step's own
  `**Verification**` demands a hard zero-count of the removed vocabulary in a set of files, the
  step's *Instructions* must not suggest replacement wording that re-quotes the removed term — even
  in clearly-past-tense "feature N removed X" framing — because the literal string still trips the
  grep. Prefer generic phrasing ("the header" / "its shared-secret header") over naming the removed
  symbol, or the step verifies itself false the moment you follow its own suggested wording. Second:
  a final repo-wide sweep (per the `079-remove-mcp-sse-transport` "hard-zero on symbols, reviewed
  survivors on vocabulary" lesson) reliably surfaces **out-of-scope files no recon pass named** —
  here a root `docs/context-constitution-findings.md` "Open questions" entry describing the
  soon-to-be-false pre-removal behavior as current fact. Treat every sweep survivor as needing a
  hand verdict, not a blanket pass/fail: a doc claim of current/active behavior gets fixed even if
  outside the original file list (P-03 — a known false claim is never left alone because a file
  wasn't named in advance); a **negative test assertion** using the removed literal as its
  comparison target (`assert not any(k == "<removed-header>" ...)`) is the opposite of a stale
  claim — it's the permanent anti-reintroduction guard — and is correctly left alone even though its
  file isn't in any formal exemption list.
- **Evidence**: `docs/roadmap/features/097-remove-x-mcp-secret-header/implementation-spec.md` §
  Deviation Log, Step 3 and Step 5 entries; `docs/context-constitution-findings.md:37` (the
  out-of-scope stale claim, fixed); `services/xstockstrat-agent/tests/test_client.py` (the
  reviewed-and-accepted negative-assertion survivor); reinforces `docs/roadmap/ledger/fails.md`
  2026-07-29 `079-remove-mcp-sse-transport`.
- **Rule it implies**: extends the **P-03** removal-verification-gate lesson from `fails.md` 079 —
  (a) at spec time, never let a step's own suggested replacement text reintroduce the literal string
  its Verification greps for zero of; (b) at execute time, a final sweep's survivors are triaged by
  *what they claim* (current-tense/active → fix regardless of original scope; negative-assertion
  test code → leave), not by whether the file was on the original list.

### 2026-08-02 — 098-screener-watchlist-fidelity — design
- **Pattern**: When a design surface is **scoped by a single upstream choice** (readiness is evaluated
  against **one** strategy for the whole list), render that dimension as a **single caption** ("Evaluated
  against: `<strategy>`"), never a per-row column that repeats the identical value. A repeated column is
  not merely noisy — it visually re-implies a **per-row binding that does not exist** (here a per-symbol
  signal→strategy binding feature 083 explicitly forbids). Complement for derived roll-ups over a
  producer that can return an **empty/degenerate** row: bucket the degenerate case as its own honest
  state (`nodata` = `total_conditions==0`, the evaluator's per-symbol bar-fetch fallback) rather than
  folding it into a real state (`quiet`), and reconcile the roll-up denominator against the **requested
  input set** (count absent symbols as `nodata`) so `sum === requested.length` holds even if a future
  producer drops rows — defends the count-parity invariant beyond the mock's current 1:1 guarantee.
- **Evidence**: `docs/roadmap/features/098-screener-watchlist-fidelity/design.md` §§ 1, 4, Rejected
  Alternatives; `services/xstockstrat-analysis/app/services/evaluator.py:191`,
  `app/handlers/servicer.py:1996-2003` (1:1 append + empty-readiness fallback);
  `services/xstockstrat-ui/src/components/insights/WatchlistReadiness.tsx:34-44` (083 no-fabricated-binding).
- **Rule it implies**: extends **C-10(b)** — a UI dimension fixed by one upstream selection is a caption,
  not a per-row column; and a derived count over a producer with a degenerate-row fallback needs both a
  distinct bucket for the degenerate case and a denominator reconciled to the requested input set.

### 2026-08-03 — opportunity-universe-unification — design
- **Pattern**: When a read surface needs derived-but-expensive data and the service *cannot enumerate its consumers* (analysis has no per-user strategy owner column and no global user-list RPC), prefer **lazy-materialize-on-read + persist(`valid_until`) + stale-while-revalidate + a daily refresh** over a standing background producer loop. A standing loop that can only refresh users already present in its own tables buys freshness that is invisible to anyone not currently looking, grows unbounded without an eviction rule, and (see Evidence) cannot borrow `live_loop`'s cap as a fairness mechanism because that cap truncates rather than round-robins.
- **Evidence**: `docs/roadmap/features/097-opportunity-universe-unification/design.md` § Rejected Alternatives; `services/xstockstrat-analysis/app/engine/live_loop.py:102-110` (SELECT with no ORDER BY + `processed >= max` return = truncation, not round-robin); `migrations/001_strategies.up.sql` (strategies are global, no `user_id`).
- **Rule it implies**: a background materializer is only justified when it can enumerate the full consumer set independently of reads; otherwise lazy-on-read + TTL revalidate is the minimal shape (How-to-Act #2). Candidate design principle.

### 2026-08-06 — 030-stop-loss-bracket-orders — design
- **Pattern**: A safety-critical in-process flag (an automated account halt, a kill switch) proposed as
  a bare `map[string]bool` was caught across two design rounds for the same root cause: process-local
  state silently evaporates on the routine event this platform's CI/CD triggers on every merge — a
  redeploy — not just on a hypothetical multi-replica race. The fix each time was the same: this
  codebase already has the *exact* precedent for "a per-account status that must survive a restart" —
  `xstockstrat-trading`'s `credential_status` column (`migrations/004_broker_accounts_credential_status.up.sql`),
  hydrated into an in-memory map at `LoadBrokerPool` boot (`trading.go:127,155-157`). Reuse that shape
  (persisted column + boot-time hydration) for any new per-account safety state instead of inventing a
  bare map — but reuse the *mechanics*, not just the description: the precedent's own dual-write
  releases its mutex *before* the DB call and does not hold a lock across a Postgres round-trip
  (`validateAndRecordCredential`, `trading.go:1072-1090`). A superficial "follows the same pattern"
  claim that skips this detail reintroduces an unbounded-lock-hold liveness risk on the very read path
  (`PlaceOrder`) the halt is meant to protect.
- **Evidence**: `docs/roadmap/features/030-stop-loss-bracket-orders/design.md` § Chosen Approach
  ("Halt.") + § Rejected Alternatives ("Hold the halt mutex across the DB write"); 5-round design
  debate, round-4 and round-5 adversary findings.
- **Rule it implies**: extends **P-03** — when reusing an existing persistence pattern for new
  safety-critical state, verify the precedent's actual concurrency mechanics (lock scope, write
  ordering, rollback-on-failure direction), not just its surface shape (a column + a boot hydrate). A
  described pattern and its real mechanics can silently diverge, and the diverging detail is often the
  one that matters most under failure.

### 2026-08-05 — add-ikbr-account-support — reuse
- **Pattern**: When a PRE_DEPLOY migrator job lacks a service's runtime secrets, seed env-var-derived default rows in application startup code, not in the migration.
- **Evidence**: `docs/roadmap/features/001-add-ikbr-account-support/context.md:144,214,353-356`.
- **Rule it implies**: Check whether the migrator job has the credentials a seed row needs before putting seed logic in a migration.

### 2026-08-05 — add-ikbr-account-support — design
- **Pattern**: Implementation-spec file/line citations can go stale between spec-generation and execute (proto evolves, tests evolve); execute steps should re-verify via grep instead of trusting the spec.
- **Evidence**: `docs/roadmap/features/001-add-ikbr-account-support/context.md:174,272,188`.
- **Rule it implies**: Treat implementation-spec file/line citations as a starting hint, always re-grep the live file before editing.

### 2026-08-05 — broker-accounts-ui — reuse
- **Pattern**: Radix UI `Select`/`SelectItem` rejects `value=""` at runtime (reserved for empty state); use a non-empty sentinel (e.g. `__all__`) mapped to `""` at the component boundary whenever a Select needs an "all/none" option.
- **Evidence**: `docs/roadmap/features/002-broker-accounts-ui/context.md:154`, implementation-spec.md deviation log L908-911 (pruned; recoverable via git history).
- **Rule it implies**: Use a non-empty sentinel and map to/from `""` at the component boundary for any Select needing an "all/none" option.

### 2026-08-05 — broker-accounts-ui — reuse
- **Pattern**: Playwright browser binary downloads can be blocked in a sandboxed environment; symlinking an already-present compatible version to the expected path plus an inert escape-hatch env var unblocks local E2E without touching CI.
- **Evidence**: `docs/roadmap/features/002-broker-accounts-ui/context.md:138,154`.
- **Rule it implies**: When bumping Playwright/browser versions, expect this workaround to recur in-session; don't try to fix CI's install path.

### 2026-08-05 — broker-accounts-ui — design
- **Pattern**: Adding a new Select/combobox to shared layout (e.g. a global header) can break Playwright strict-mode locators in unrelated, already-passing specs elsewhere on the same page.
- **Evidence**: `docs/roadmap/features/002-broker-accounts-ui/context.md:141`, implementation-spec.md L906 (pruned; recoverable via git history).
- **Rule it implies**: Treat any new interactive element added to shared layout as requiring a full-suite E2E re-run, not just tests for the new component.

### 2026-08-05 — formula-management-ui — ordering
- **Pattern**: Hold execution of a feature whose UI steps target a service another in-flight feature is consolidating/deleting, until that prerequisite merges.
- **Evidence**: `docs/roadmap/features/003-formula-management-ui/context.md` session 2026-06-01 ("re-spec plan confirmed", "stream-2 reorder").
- **Rule it implies**: Before `/sdd-execute` on a UI-touching step, check `merge-order.md` for any in-flight consolidation/refactor of the target service; wait rather than eat a second re-spec.

### 2026-08-05 — formula-management-ui — design
- **Pattern**: A BFF route overwrites a client-supplied ownership field (e.g. `author`) with the trusted server-side identity before forwarding to the backend RPC.
- **Evidence**: `docs/roadmap/features/003-formula-management-ui/` implementation-spec.md Step 7, lines 559-599 (pruned; recoverable via git history).
- **Rule it implies**: Any ownership/identity field accepted from a client request body must be overwritten server-side at the BFF layer, never trusted as-typed.

### 2026-08-05 — frontend-reverse-proxy — design
- **Pattern**: Unifying multiple Next.js apps behind one entry point favored path-based nginx proxy + `basePath` over subdomains/Traefik/`assetPrefix`-only, specifically to avoid DNS/TLS sprawl and keep internal links working. (Historical — this architecture was later superseded by feature 045's consolidated single Next.js UI.)
- **Evidence**: `docs/roadmap/features/005-frontend-reverse-proxy/context.md` session 2026-05-11, decisions 1-3.
- **Rule it implies**: When consolidating frontends, default to path-based routing + Next.js `basePath`, and document why subdomain routing was rejected (TLS/DNS cost) before considering it again.

### 2026-08-05 — frontend-reverse-proxy — reuse
- **Pattern**: New infra components (e.g. a reverse proxy) get their own `services/<name>/Dockerfile` rather than a repo-root `Dockerfile.<x>`, even when a spec suggests root placement.
- **Evidence**: `docs/roadmap/features/005-frontend-reverse-proxy/` implementation-spec.md Deviation Log, Step 2 (pruned; recoverable via git history).
- **Rule it implies**: Default new infra scaffolding to `services/<name>/` for consistency with existing service tooling/CI filters.

### 2026-08-05 — do-nginx-integration — reuse
- **Pattern**: Repo verification steps that assume mikefarah's `yq eval` syntax fail silently/wrong when the host has the Python jq-wrapper `yq` installed instead.
- **Evidence**: `docs/roadmap/features/006-do-nginx-integration/` implementation-spec.md:363-371 Deviation Log; context.md Session 2026-05-18 00:00/00:01 (pruned; recoverable via git history).
- **Rule it implies**: Prefer `python3 -c "import yaml; ..."` (already in this repo's toolchain) as the portable default for YAML spot-checks in impl-specs, or explicitly pin/verify which `yq` flavor is installed before writing verification commands.

### 2026-08-05 — signal-source-weighting — design
- **Pattern**: Structured (dict/JSON) config values can be delivered through the existing `value_type='string'` column plus `get_str()` + `json.loads()` in the consuming service, with clamping/defaulting done at read time — no proto or schema change needed.
- **Evidence**: `docs/roadmap/features/007-signal-source-weighting/` product-spec.md FR-2/FR-4/FR-5; implementation-spec.md Step 2 (servicer.py `RunBacktest` read path); context.md 2026-05-23 session (pruned; recoverable via git history).
- **Rule it implies**: When a feature needs a map/threshold-shaped config value, prefer this JSON-via-string pattern over a proto or DB change before considering alternatives.

### 2026-08-05 — signal-source-registry — reuse
- **Pattern**: A full `/sdd-spec` re-run (not just `/sdd-review`) caught a CHECK-constraint/extractor omission that the first spec pass and its review both missed.
- **Evidence**: `docs/roadmap/features/008-signal-source-registry/context.md:51-61`.
- **Rule it implies**: For specs with large enumerated value sets (e.g. 10-value CHECK constraints), re-run `/sdd-spec` once against the current state before execute, don't trust the first pass's enumeration completeness.

### 2026-08-05 — trader-chart-panel — reuse
- **Pattern**: A spec was written against a library's documented (newer) API before the dependency was actually installed; the installed version resolved to an older major with a different API surface.
- **Evidence**: `docs/roadmap/features/014-trader-chart-panel/` implementation-spec.md L462, L672 — v5 `addSeries(CandlestickSeries,...)` spec'd, v4.2.3 `addCandlestickSeries()` shipped (pruned; recoverable via git history).
- **Rule it implies**: When a spec step adds a new npm dependency, defer exact API-call instructions until after that dependency is actually installed (or pin the version and verify its API before drafting code).

### 2026-08-05 — fix-grafana-otel-variables — design
- **Pattern**: DO App Platform global `envs` cannot reference component-scoped vars, so any attribute needing per-service identity (e.g. `service.name`) must be derived in service code, not composed via env-var interpolation.
- **Evidence**: `docs/roadmap/features/015-fix-grafana-otel-variables/context.md:17-27`.
- **Rule it implies**: Prefer runtime derivation over cross-referencing global/component env vars on DO App Platform.

### 2026-08-05 — fix-grafana-otel-variables — reuse
- **Pattern**: `@opentelemetry/resources@2.x` drops the `Resource` class; `semantic-conventions@1.41+` renames constants and some renames point at a *different* attribute key, not just a renamed constant.
- **Evidence**: `docs/roadmap/features/015-fix-grafana-otel-variables/` implementation-spec.md:607-610 (pruned; recoverable via git history).
- **Rule it implies**: When bumping `@opentelemetry/*`, diff the actual emitted attribute key, not just the constant name, especially for cross-language consistency.

### 2026-08-05 — config-ui-weight-validation — design
- **Pattern**: When a capability needs to generalize to future keys/entities with similar constraints, prefer declaring the rule in the shared contract (proto field) over a client-side heuristic — even though the heuristic is less work now, it doesn't compound for future additions.
- **Evidence**: `docs/roadmap/features/016-config-ui-weight-validation/context.md` Session 2026-06-01T00:01:00Z (Option A vs B resolution).
- **Rule it implies**: At design/review time, when an open question is "detect via heuristic vs. declare in contract," default to the contract declaration unless the heuristic is proven to be a one-off.

### 2026-08-05 — config-ui-weight-validation — ordering
- **Pattern**: A feature whose implementation step targets a service directory owned by an in-flight consolidation/rewrite feature (e.g. 045) should wait for that feature to merge before speccing file paths, not spec against the soon-to-be-deleted path and re-spec later.
- **Evidence**: `docs/roadmap/features/016-config-ui-weight-validation/context.md` Session 2026-06-01 (W3 decision) + Session 2026-06-04 (actual re-spec of Steps 5-6 from `xstockstrat-config-ui` to `xstockstrat-ui`).
- **Rule it implies**: At `/sdd-spec` time, check `merge-order.md` and in-flight feature statuses for the target service directory; if a consolidation feature is `draft`/`in-progress` and targets the same directory, flag it for re-spec-after-merge rather than speccing now.
### 2026-08-05 — unified-login-page — design
- **Pattern**: An implementation spec written before a prerequisite feature (045) fully landed assumed a structure that main-dev no longer matched by execution time, forcing a mid-execution re-spec.
- **Evidence**: `docs/roadmap/features/019-unified-login-page/context.md:76-80`.
- **Rule it implies**: When a feature's spec has a hard "must follow feature X being launched" dependency, re-verify the actual landed structure of X at execute-time (not just at spec-time) before trusting the spec's file list.

### 2026-08-05 — unified-login-page — reuse
- **Pattern**: Next.js auto-redirects a trailing-slash path (e.g. `/config-ui/` → `/config-ui`, 308) before custom middleware auth logic runs, breaking status/location assertions that assume the auth redirect fires first.
- **Evidence**: `docs/roadmap/features/019-unified-login-page/context.md:135-137`.
- **Rule it implies**: E2E assertions on middleware redirects must use the canonical (non-trailing-slash) path, or account for an intermediate 308.

### 2026-08-05 — crypto-exchange-integration — design
- **Pattern**: A proposed feature was demoted at the `idea` stage, before drafting a product-spec, purely by checking new-domain microstructure compatibility (session model, liquidity concentration, signal-integrity, regulatory regime) against existing architectural assumptions.
- **Evidence**: `docs/roadmap/features/027-crypto-exchange-integration/product-spec.md:20-44` (pruned; recoverable via git history).
- **Rule it implies**: For any proposal to add a new asset class/domain, run a microstructure-compatibility check against current session/liquidity/signal assumptions before writing a full product-spec — a fast idea-stage kill is cheaper than a spec-ready rejection.

### 2026-08-05 — mpt-portfolio-optimization — design
- **Pattern**: When a feature's core inputs require estimating a value that is structurally unknowable in advance (e.g. expected forward returns), reject the approach at idea stage rather than building it and discovering estimation instability empirically.
- **Evidence**: `docs/roadmap/features/028-mpt-portfolio-optimization/product-spec.md:21-25` (pruned; recoverable via git history).
- **Rule it implies**: Before designing an optimizer/model feature, name its required inputs explicitly and check whether a reliable estimator exists today — if not, demote or descope to a proxy that doesn't need it (risk parity, equal-weight+cap, etc.).

### 2026-08-05 — options-trading-support — design
- **Pattern**: A proposed feature was recognized at idea stage as belonging to a distinct platform domain (options data model, pricing, broker semantics) rather than an additive extension of the existing equity stack, and demoted before any spec/design investment.
- **Evidence**: `docs/roadmap/features/034-options-trading-support/product-spec.md:19-34`, `feature.md:14` (pruned; recoverable via git history).
- **Rule it implies**: When evaluating a new-capability idea, explicitly check whether it's an extension of the current domain model or a distinct domain requiring its own data model/pricing/broker semantics — recognizing adjacent-domain scope creep before speccing is cheap; discovering it mid-spec is not.

### 2026-08-05 — sec-filing-sentiment — design
- **Pattern**: A feature was demoted at the `idea` stage, before `/sdd-story` produced a full draft, based purely on a documented cost/benefit writeup in product-spec.md.
- **Evidence**: `docs/roadmap/features/035-sec-filing-sentiment/feature.md:12-14`, product-spec.md:19-34 (pruned; recoverable via git history).
- **Rule it implies**: For data-source ideas, write the "why not worth building" timing/signal-quality analysis before investing in design — a text-only demotion at idea stage is valid and cheap.

### 2026-08-05 — portfolio-rebalancing — design
- **Pattern**: An idea borrowed from a different portfolio paradigm (passive/static-target allocation) was checked against this system's actual model (signal-conviction sizing) before any spec/design investment, and rejected because the two paradigms produce opposite trade decisions on the same data (trim winners vs. follow conviction).
- **Evidence**: `docs/roadmap/features/036-portfolio-rebalancing/product-spec.md:20-24` (pruned; recoverable via git history).
- **Rule it implies**: Before speccing an idea imported from a different domain/paradigm (passive investing, other codebases, generic "best practice"), explicitly check whether this system's core allocation/decision model is compatible — a mechanism that's standard elsewhere can be actively harmful here.

### 2026-08-05 — upgrade-nextjs15 — reuse
- **Pattern**: Next.js 15's `PageProps` async-params TypeScript constraint applies to client components too; use `React.use(params)`, not `await`, there.
- **Evidence**: `docs/roadmap/features/041-upgrade-nextjs15/` implementation-spec.md Deviation Log Step 2; context.md Step 5 (config-ui) (pruned; recoverable via git history).
- **Rule it implies**: When migrating to Next 15 async props, grep ALL `params`/`searchParams` type usages including `'use client'` files, not just server components/route handlers.

### 2026-08-05 — upgrade-nextjs15 — design
- **Pattern**: Keep test-mocking exclusively in the E2E harness (`connectNodeAdapter + http2.createServer` for a real gRPC/H2C mock), never branch production client code for tests.
- **Evidence**: `docs/roadmap/features/041-upgrade-nextjs15/` implementation-spec.md Deviation Log Steps 3&6; `docs/patterns/nextjs-frontends.md` §4 (pruned; recoverable via git history).
- **Rule it implies**: Reject any PR step that adds `httpOverride`/test-only env branches to a production `connectClients.ts`.

### 2026-08-05 — align-frontend-e2e-bff-mocks — reuse
- **Pattern**: Frontend e2e mock updates were verified with static grep/import checks in one step, then the actual full-suite run in the next step caught a proto-field bug the static check missed.
- **Evidence**: `docs/roadmap/features/046-align-frontend-e2e-bff-mocks/context.md:109-111` (Step 4 vs Step 5, `xstockstrat-insights`).
- **Rule it implies**: When adding/modifying a mock-backend handler for a frontend e2e suite, verification must include running the affected suite, not just confirming the import/registration exists.

### 2026-08-05 — align-frontend-e2e-bff-mocks — design
- **Pattern**: protobuf-es JSON codec serializes enums as string names and BigInt fields as strings, not numbers — test assertions and mock stub shapes written by spec-writing without checking generated proto types get this wrong.
- **Evidence**: `docs/roadmap/features/046-align-frontend-e2e-bff-mocks/context.md:94,105`.
- **Rule it implies**: Before writing e2e assertions or mock RPC return shapes against connect-web/protobuf-es data, grep the actual generated `_pb` types rather than assuming field types.

### 2026-08-05 — strategy-engine — design
- **Pattern**: After a dependent feature (048) is built, the platform owner asked to retrofit an already-shipped, code-completed feature's auth gate to match — even post-launch.
- **Evidence**: `docs/roadmap/features/047-strategy-engine/context.md:272-286`.
- **Rule it implies**: When two features share a runtime component reused across a boundary (evaluator, auth gate), design review should ask whether the later feature's contract should retroactively replace the earlier one's, not just extend it.

### 2026-08-05 — strategy-engine — ordering
- **Pattern**: Services referenced a peer via `os.environ.get("X_ENDPOINT", ...)` in code without the var ever being added to `docker-compose.yml` or `.do/app*.yaml`.
- **Evidence**: `docs/roadmap/features/047-strategy-engine/context.md:74-78`.
- **Rule it implies**: Whenever a step adds/uses a new outbound `_ENDPOINT` var, grep all three deployment surfaces explicitly — don't infer wiring from code presence.
### 2026-08-05 — make-repo-public-secure — reuse
- **Pattern**: When adding a committable file matched by an earlier broad `.gitignore` pattern, a later wildcard ignore (e.g. `**/.env.*`) can re-shadow the negation; both root and `**/`-prefixed carve-outs are needed.
- **Evidence**: `docs/roadmap/features/004-make-repo-public-secure/` implementation-spec.md Deviation Log, Step 5 (pruned; recoverable via git history).
- **Rule it implies**: Verify new gitignore carve-outs with `git check-ignore -v`, not by inspection.

### 2026-08-05 — make-repo-public-secure — design
- **Pattern**: For a not-yet-live/public repo, prefer `${VAR:?err}`/explicit runtime error over a hardcoded fallback secret string, even when the spec asked for a fallback.
- **Evidence**: `docs/roadmap/features/004-make-repo-public-secure/` implementation-spec.md Deviation Log, Step 1 (pruned; recoverable via git history).
- **Rule it implies**: When hardening secrets pre-launch, default to fail-fast; only add graceful fallback once real users depend on the default path.

### 2026-08-05 — agent-mcp-server — design
- **Pattern**: A behavior threshold (alert conviction cutoff) went through 3 storage choices (hardcode → env var → config service) within one feature before landing on config service.
- **Evidence**: `docs/roadmap/features/009-agent-mcp-server/context.md:180-201`.
- **Rule it implies**: For any tunable business threshold, decide config-service-vs-env-var against the project's config-governance rule at design time, not during execute.

### 2026-08-05 — agent-mcp-server — ordering
- **Pattern**: An explicitly Out-of-Scope item (service-side secret enforcement) was pulled in-scope mid-execute "at operator request," adding permanent middleware to three unrelated services never named in the original feature boundary.
- **Evidence**: `docs/roadmap/features/009-agent-mcp-server/context.md:81-90`.
- **Rule it implies**: A mid-flight Out-of-Scope reversal that touches services outside the original Affected Services list should trigger a fresh `/sdd-review` of the widened scope, not just an implementation-spec patch.

### 2026-08-05 — remove-n8n-references — ordering
- **Pattern**: A "rename" story became a selective-deletion feature only after a per-endpoint caller audit forced by impl-spec review — most endpoints turned out to have zero real callers.
- **Evidence**: `docs/roadmap/features/011-remove-n8n-references/context.md` 2026-05-18T01:00:00Z.
- **Rule it implies**: Don't accept a "rename" framing for legacy-integration cleanup until every endpoint's actual caller set is verified.

### 2026-08-05 — remove-n8n-references — reuse
- **Pattern**: A legacy endpoint (`score-strategy`) was deleted rather than renamed because an identical Connect-RPC path already existed at the same shape.
- **Evidence**: `docs/roadmap/features/011-remove-n8n-references/context.md` 2026-05-18T01:00:00Z.
- **Rule it implies**: Check for an existing equivalent RPC before preserving a legacy shim during a rename/cleanup pass.

### 2026-08-05 — wire-fe-auth — reuse
- **Pattern**: `middleware.ts` and other Edge-runtime code must never import modules that pull in `@connectrpc/connect-node`; inline the needed constant instead.
- **Evidence**: `docs/roadmap/features/012-wire-fe-auth/` implementation-spec.md L803-811 (pruned; recoverable via git history).
- **Rule it implies**: Grep Edge-runtime entry points for transitive imports of Node-only gRPC transport packages before adding a new shared import.

### 2026-08-05 — wire-fe-auth — reuse
- **Pattern**: Extract gRPC request-scoped context (headers/trace IDs) before `asyncio.create_task`; never read it after the parent RPC has returned.
- **Evidence**: `docs/roadmap/features/012-wire-fe-auth/` implementation-spec.md L834-837 (pruned; recoverable via git history).
- **Rule it implies**: Any fire-and-forget async task spawned from an RPC handler must capture request-scoped context synchronously before the task is created, not read it lazily inside the task.

### 2026-08-05 — phase-2-data-layer — design
- **Pattern**: Combined multi-pass event processing (complete-fills then orphaned-partial-fills) assumed a broker-enforced invariant (no simultaneous long+short) instead of sorting by timestamp.
- **Evidence**: `docs/roadmap/features/013-phase-2-data-layer/context.md` 2026-05-20 "partially-filled-then-canceled" session; implementation-spec.md Step 5 test 7 note (pruned; recoverable via git history).
- **Rule it implies**: When pass-ordering substitutes for chronological correctness, explicitly document the domain invariant it relies on and flag it if provider-specific (e.g. IBKR Hedged mode).

### 2026-08-05 — agent-mcp-oauth — design
- **Pattern**: A dormant `implementation-ready` spec (never executed, carved out and deferred) can go stale against the current codebase and CLAUDE.md by the time it's picked back up.
- **Evidence**: `docs/roadmap/features/018-agent-mcp-oauth/feature.md:8-13`; context.md:44-52.
- **Rule it implies**: Re-verify a dormant `implementation-ready` spec's environment assumptions against current CLAUDE.md before executing, don't assume it's still accurate.

### 2026-08-05 — ml-price-prediction — design
- **Pattern**: A feature idea was demoted immediately at brainstorming, before an `/sdd-story` draft, once structural (not tooling) objections were identified — avoiding any spec/design/code investment.
- **Evidence**: `docs/roadmap/features/024-ml-price-prediction/feature.md:14`, product-spec.md:18-33 (pruned; recoverable via git history).
- **Rule it implies**: When an idea's core premise is structurally unsound (no fixable-by-engineering edge, unbounded ongoing operational cost, or unrecoverable auditability), write the rejection rationale directly and demote at idea stage rather than running it through spec-ready/design-approved first.

### 2026-08-05 — realtime-tick-streaming — design
- **Pattern**: An idea was demoted at the idea stage (before draft/design) by explicitly weighing "decision value to the strategy pipeline" against "engineering cost" — including vendor-side constraints (Alpaca feed rate limits) that would make the naive implementation operationally fragile — rather than defaulting to build because the underlying data was already available.
- **Evidence**: `docs/roadmap/features/025-realtime-tick-streaming/product-spec.md:18-39`, feature.md:31 (pruned; recoverable via git history).
- **Rule it implies**: For UI/latency-improvement proposals, first ask whether any human-facing action actually changes at the proposed latency, and whether the upstream vendor feed can even support the proposed fan-out; if not, and the platform's decisions are made by an automated pipeline (not human real-time execution), demote at idea stage rather than proceeding to design.

### 2026-08-05 — social-copy-trading — design
- **Pattern**: Ideas with dominant non-engineering blockers (regulatory classification as investment advice, a core architectural assumption like single-tenancy, or an inherent abuse/gaming surface requiring ongoing monitoring) were demoted at the `idea` stage without spending a draft/design cycle.
- **Evidence**: `docs/roadmap/features/026-social-copy-trading/feature.md:14`, product-spec.md:20-42 (pruned; recoverable via git history).
- **Rule it implies**: When a feature idea's primary blocker is legal/regulatory classification, contradicts a stated platform-wide architectural invariant (e.g. single-tenancy), or has a structural abuse surface needing dedicated ops infrastructure, route it to a demotion rationale before running `/sdd-design`, rather than spending Phase 0/1 effort.

### 2026-08-05 — multi-broker-smart-routing — design
- **Pattern**: Institutional-style optimizations (e.g. smart order routing) can be rejected at idea stage via a simple dollar-value cost/benefit estimate before any design work, when the existing single-provider path already delivers most of the benefit (e.g. IBKR SmartRouting) and the premise itself (comparable quotes across structurally different execution models) doesn't hold.
- **Evidence**: `docs/roadmap/features/037-multi-broker-smart-routing/product-spec.md:20-33` (pruned; recoverable via git history).
- **Rule it implies**: When a proposed feature imports an "institutional practice," first size the expected benefit at this platform's actual scale and verify the underlying comparison is valid before greenlighting design.

### 2026-08-05 — ci-docker-registry-deploy — ordering
- **Pattern**: A container-registry choice baked into design/spec hit an undocumented plan quota only during execution, forcing partial rollout then a full re-migration days later.
- **Evidence**: `docs/roadmap/features/038-ci-docker-registry-deploy/context.md` Step 3 (2026-05-26T00:09), 2026-05-29 GHCR migration.
- **Rule it implies**: Verify managed-service plan quotas against actual fleet size during `/sdd-design` recon, before `/sdd-spec` locks it in.

### 2026-08-05 — client-api-pattern — reuse
- **Pattern**: Use `Parameters<typeof client.method>[0]` for Connect-RPC mutation typing since protobuf-es v2 dropped `PartialMessage<T>`.
- **Evidence**: `docs/roadmap/features/044-client-api-pattern/` implementation-spec.md Steps 4-6 (pruned; recoverable via git history).
- **Rule it implies**: When protobuf-es major versions change generated helper types, grep for the removed type across the codebase before assuming an established pattern still compiles.

### 2026-08-05 — client-api-pattern — design
- **Pattern**: Verify a third-party API surface/version by grep or an install-check, not by familiarity with an older version.
- **Evidence**: `docs/roadmap/features/044-client-api-pattern/` implementation-spec.md Steps 6-7 (pruned; recoverable via git history).
- **Rule it implies**: Before writing code against a third-party library's API, confirm the installed version's actual exports/signatures rather than relying on remembered API shape.

### 2026-08-05 — ui-consolidation-nextjs — design
- **Pattern**: `/sdd-review impl-spec` caught a BFF handler-map/basePath-removal mismatch before any code was written.
- **Evidence**: `docs/roadmap/features/045-ui-consolidation-nextjs/context.md:91-94`.
- **Rule it implies**: When a feature removes a `basePath`/proxy that stripped a path prefix, re-verify every handler-map/route-key convention that assumed it during impl-spec review.

### 2026-08-05 — live-strategy-alert-engine — ordering
- **Pattern**: A feature branched from a not-yet-merged prerequisite should re-verify against the prerequisite's delivered code (including post-merge refactors) at multiple checkpoints, not just once at execute start.
- **Evidence**: `docs/roadmap/features/048-live-strategy-alert-engine/context.md:79-96` (evaluator path/servicer shape diverged), `context.md:209-214` (048 later re-merged 047's admin-gate refactor, reconciling an interim divergence).
- **Rule it implies**: Gate a dependent feature's execute loop with a targeted re-spec against the prerequisite's exact changed files, and re-check again if the prerequisite keeps evolving before the dependent feature ships.

### 2026-08-06 — unify-admin-auth-gates — design
- **Pattern**: cross-service auth-model unification (x-access-scope admin bit) rolled out service-by-service with documented exceptions rather than forced uniformity.
- **Evidence**: feature.md Session 2026-06-05; context.md sdd-spec session.
- **Rule it implies**: unify auth models incrementally per service; document deliberate exceptions instead of erasing genuine differences (e.g. ownership checks).

### 2026-08-06 — unify-admin-auth-gates — design
- **Pattern**: An older feature's design (018) silently assumed a removed architecture (nginx, HTTP port 80xx) after feature 045 removed it; re-grounding via recon caught it before build.
- **Evidence**: context.md 're-spec: merge 018' session, 2026-06-06.
- **Rule it implies**: Before resuming/absorbing a dormant spec, re-verify its architecture premises against current main-dev, especially post-removal features.

### 2026-08-06 — unify-admin-auth-gates — design
- **Pattern**: an edge-auth handoff was initially over-engineered around a (wrong) cross-origin assumption; confirming actual same-origin DO ingress enabled a simpler, non-forgeable session-cookie handoff.
- **Evidence**: context.md "resolve callback-handoff advisory" session.
- **Rule it implies**: verify real deployment topology (origin/routing) before designing cross-service trust handoffs.

### 2026-08-06 — strategy-creation-flow — reuse
- **Pattern**: When a BFF proxy (`*Bff.ts`) forwards gRPC errors to the browser, verify the real Connect/gRPC error message survives — not just a generic HTTP status — by writing an E2E test that triggers a real backend validation failure, not just a mocked one.
- **Evidence**: context.md:114-128 (dispatchConnect content-type leak found only via AC-13 test).
- **Rule it implies**: New BFF proxy methods should include at least one E2E case that asserts on the *message text* of a downstream validation error, not just the status code.

### 2026-08-06 — auth2-authorized-apps-ui — reuse
- **Pattern**: A Next.js server component/layout with no dynamic API calls gets statically prerendered at build time; reading a runtime-only env var (set at deploy, not build) there bakes in a stale/empty value.
- **Evidence**: context.md:278-287 (auth2-authorized-apps-ui post-merge fix, accounts/layout.tsx)
- **Rule it implies**: any server component reading a runtime-only env var must set `export const dynamic = 'force-dynamic'`; verify e2e doesn't set the same var at build time (which would mask the bug).

### 2026-08-06 — durable-observable-backfills — ordering
- **Pattern**: When stacking sequential features that share a proto message, use one integration PR per feature (not per-step stacked PRs) because proto source + generated stubs must commit together.
- **Evidence**: context.md session 2026-06-09.
- **Rule it implies**: For proto-touching stacked features, default PR granularity to per-feature, not per-step.

### 2026-08-06 — durable-observable-backfills — design
- **Pattern**: When a spec finds documented-but-inert config keys promising trust-critical behavior (retries/alerts), default to implementing them over removing them.
- **Evidence**: product-spec.md Problem Statement + Resolved Decisions.
- **Rule it implies**: Treat "docs promise X but code doesn't do X" as a correctness bug, not a docs cleanup.

### 2026-08-06 — durable-observable-backfills — design
- **Pattern**: Put a derived estimate (e.g. expected bar count) in the service that owns the source-of-truth computation, not the consumer.
- **Evidence**: product-spec.md Resolved Decisions "bars_total source".
- **Rule it implies**: Don't duplicate domain calculations (e.g. market calendars) across services for one field.

### 2026-08-06 — resumable-chunked-backfills — ordering
- **Pattern**: When a feature is intentionally branch-stacked on unmerged prerequisite features, proto field numbers/migration NNNs computed at `/sdd-spec` time go stale by execute time.
- **Evidence**: context.md:76-81 (chunks_total 11→13, fill_mode 5→6, ingest migration 003→004).
- **Rule it implies**: Stacked features must run an explicit re-spec/re-ground gate against the actual stacked base immediately before the execute step loop, not rely on the original `/sdd-spec` grounding.

### 2026-08-06 — orders-management-ui — ordering
- **Pattern**: In `/sdd-execute sequential` mode, when a step's isolated change breaks the build or exposes a spec-grounding gap (e.g., widening a shared repo function's signature, or discovering a proto field the spec assumed was already wired isn't), the resolved fix was to update the call site / wire the missing backend logic immediately in the same step rather than deferring — done three times here (Steps 4, 5-pagination, and 9, all user-approved "Option A") (context.md:135-136, 193-194; implementation-spec.md:413-417).
- **Evidence**: context.md:135-136, 193-194; implementation-spec.md:413-417.
- **Rule it implies**: When a sequential-mode step's local change breaks compilation or reveals an incomplete spec-grounding claim, fix it in-step and log it as a deviation rather than leaving the build red or shipping a UI no-op.

### 2026-08-06 — orders-management-ui — reuse
- **Pattern**: When a proto's `PageRequest` is token-based (no offset field) but a spec assumes offset/limit, implement `page_token` as an opaque numeric offset that mirrors an existing sibling service's established convention (`xstockstrat-portfolio`'s `ListPositions`) instead of inventing a new pagination scheme (implementation-spec.md:397).
- **Evidence**: implementation-spec.md:397 (Deviation Log, Step 5).
- **Rule it implies**: Before designing pagination for a new `ListX` RPC, check whether a sibling service already established a token convention on the same `PageRequest`/`PageResponse` shape, and reuse it rather than diverging.

### 2026-08-06 — open-positions-ui — design
- **Pattern**: A product-spec event/field name (`trade.filled`) that doesn't exist in the codebase survived one review layer and was only caught by an independent formal re-review.
- **Evidence**: context.md:47-51 (sdd-spec catch), context.md:80-84 (sdd-review re-catch)
- **Rule it implies**: When a spec cites an event/RPC/field name, grep-confirm the literal emitter string exists before treating it as ground truth, even after an earlier session already "verified" it.

### 2026-08-06 — backfill-management-ui — reuse
- **Pattern**: when service logic depends on concrete/un-mockable repo or config types, extract pure guard/builder functions before writing unit tests rather than deferring coverage to E2E.
- **Evidence**: implementation-spec.md:663-670 (Step 6 deviation, marketdata `resolveDeletePlan`/`buildDeleteBarsQuery`).
- **Rule it implies**: when unit tests can't reach new logic due to unmockable types, refactor for testability (user-approved) instead of shipping untested guards.

### 2026-08-06 — backfill-management-ui — reuse
- **Pattern**: for scoped destructive-delete RPCs, unit-test the SQL builder directly to assert the mandatory predicate is always present and always the first bound param.
- **Evidence**: implementation-spec.md:669 (`TestBuildDeleteBarsQuery`, 4 variants).
- **Rule it implies**: destructive delete code needs a "predicate always present" builder-level test as the actual safety net, not just service-level mocks.

### 2026-08-06 — formula-parameters — design
- **Pattern**: When adding a new semantic category of data to an existing "everything in one generic struct" contract, give it a wholly separate new field/namespace instead of overloading the existing one.
- **Evidence**: `input_params`/`params` kept separate from `input_data`/`data` by explicit user decision (context.md:37-54).
- **Rule it implies**: Don't conflate distinct data categories into a shared map/struct just because one already exists — the extra field is cheap; the ambiguity isn't.

### 2026-08-06 — formula-parameters — reuse
- **Pattern**: Repeated protobuf message fields can't be `json.dumps`'d for JSONB storage.
- **Evidence**: implementation-spec.md:619-623 (Step 7 Deviation Log).
- **Rule it implies**: When persisting proto message lists to JSONB, always `MessageToDict` on write / `json_format.ParseDict` on read — never pass proto objects to `json.dumps`.

### 2026-08-06 — watchlist-management — reuse
- **Pattern**: narrow `.proto` edits can still trigger `buf-gen` to rewrite unrelated WKT files (comment-only refresh).
- **Evidence**: implementation-spec.md Deviation Log Step 2.
- **Rule it implies**: commit incidental WKT diffs rather than reverting; `proto-freshness` CI expects them.

### 2026-08-06 — watchlist-management — ordering
- **Pattern**: pre-assign ascending migration numbers across an entire multi-feature initiative at design time when they share a migration dir/slot, record in merge-order.md.
- **Evidence**: context.md 2026-06-27 impl-spec review.
- **Rule it implies**: don't resolve migration-number collisions reactively per-PR when siblings are known upfront.

### 2026-08-06 — fundamentals-data-source — reuse
- **Pattern**: Config service's `WatchConfig` snapshot map is keyed by the raw `key` column value with no namespace prefix prepended — seed migrations must store the full dotted key the consuming service reads, not a namespace-relative fragment.
- **Evidence**: implementation-spec.md:449-458, context.md:73-77 (fundamentals-data-source Step 5 deviation).
- **Rule it implies**: Before writing a config seed migration, verify against `configServiceImpl.ts` how the snapshot key is constructed — never assume namespace+key are concatenated at read time.

### 2026-08-06 — fundamentals-data-source — reuse
- **Pattern**: Adding a new data-provider integration alongside an existing provider-specific interface (e.g. OHLCV `DataSourceClient`/Alpaca) works cleanly as a sibling interface + sibling package, held as its own service field rather than registered in the existing registry — keeps the existing provider path provably untouched.
- **Evidence**: product-spec.md FR-2; implementation-spec.md Step 6 (source.go:14-20 untouched, `internal/fmp/` new package).
- **Rule it implies**: When a new provider's shape differs from an existing interface, don't force-fit it — add a parallel interface and verify via `git diff` on the untouched files.

### 2026-08-06 — fundamentals-data-source — reuse
- **Pattern**: When a Go service needs unit tests to drive state held in an unexported concrete type (e.g. `*config.Watcher`'s snapshot), splitting the service's dependency on it into small local interfaces (fields typed as interfaces, not the concrete struct) gives the `_test` package a seam to inject fixtures without a live config stream or DB.
- **Evidence**: implementation-spec.md:460-465, context.md:88-90 (fundamentals-data-source Step 8, `fundamentalsConfig`/`fundamentalsRepo` interfaces).
- **Rule it implies**: Before wiring a new feature's logic directly to an existing unexported concrete dependency, check whether its test package can inject state; if not, introduce a small local interface seam rather than deferring the problem to integration-only testing.

### 2026-08-06 — screener-engine — design
- **Pattern**: When a new capability must never regress an existing critical path (backtest), extract the shared math into a pure module with byte-for-byte frozen-value tests *and* keep the full pre-existing suite green, rather than relying on a single before/after diff test that may not be runnable in the execute environment.
- **Evidence**: docs/roadmap/features/060-screener-engine/implementation-spec.md:519-527; context.md Session 2026-06-29 Step 6.
- **Rule it implies**: For an isolation-critical extraction, pair a frozen-value golden test on the extracted pure functions with "full existing suite passes unchanged" as the regression proof, not just one or the other.

### 2026-08-06 — screener-agent-tool — reuse
- **Pattern**: Agent tool count is asserted in 4 separate docs (agent CLAUDE.md, docs/runbooks/mcp-tools.md, docs/runbooks/CLAUDE.md index, tools.py docstring); they had already drifted independently before this feature touched any of them.
- **Evidence**: implementation-spec.md:300-304, context.md:54-56.
- **Rule it implies**: any feature adding/removing an agent tool must grep all four locations for stale counts, not just the file it's editing.

### 2026-08-06 — screener-agent-tool — design
- **Pattern**: A product-spec draft referenced a plausible-but-nonexistent helper (`_admin_metadata()`); sdd-review caught it against real code before implementation-ready.
- **Evidence**: context.md:27-28.
- **Rule it implies**: sdd-review's verification-against-code step is load-bearing for specs written before the implementer greps the target file — keep it mandatory even on `quick`/thin features.

### 2026-08-06 — fundamentals-signal-producer — reuse
- **Pattern**: synthetic/derived signal producers on a budget-capped external API must read only via the owning service's cache RPC and reserve part of the daily cap for interactive callers.
- **Evidence**: context.md:16-19.
- **Rule it implies**: enforce with a "no direct API import" test guard.

### 2026-08-06 — fundamentals-signal-producer — design
- **Pattern**: prefer a reusable generic CHECK/enum value (`derived`) over a single-purpose literal when future similar producers are foreseeable.
- **Evidence**: context.md:89-92.
- **Rule it implies**: extend CHECK allow-lists generically, not per-feature.

### 2026-08-06 — fundamentals-signal-producer — design
- **Pattern**: when a callee RPC lacks a uniqueness constraint, the idempotency guard belongs in the caller's own state table keyed on its natural key.
- **Evidence**: context.md:52-56.
- **Rule it implies**: Design the idempotency key/guard at the state-owning caller layer, not by relying on the callee's uniqueness constraints, when the callee RPC has none.

### 2026-08-06 — fundamentals-signal-producer — ordering
- **Pattern**: when two features touch overlapping domain, record the deliberate scope split in context.md at story time — it lives nowhere else.
- **Evidence**: context.md:12-15.
- **Rule it implies**: Document scope-split decisions between overlapping-domain features in context.md at story time, since no other artifact captures it.

### 2026-08-06 — fundamentals-signal-producer — design
- **Pattern**: when an enhancement is deferred specifically for a paid/higher API tier, record the tier-gating reason explicitly — it won't survive in shipped code.
- **Evidence**: product-spec.md:70,156-157.
- **Rule it implies**: When deferring an enhancement specifically for a paid/higher API tier, record the tier-gating rationale explicitly in the spec, since it won't survive in shipped code.

### 2026-08-06 — fundamentals-scoring-model — reuse
- **Pattern**: When an RPC-based resource-creation path (e.g. `RegisterFormula`) mints a random ID with no uniqueness constraint, and a feature needs that resource pre-populated at startup, add an idempotent startup seeding hook using a deterministic ID (UUIDv5 from a fixed namespace+name) plus a repo `upsert` (`ON CONFLICT ... DO UPDATE`) rather than calling the creation RPC/insert on every boot.
- **Evidence**: implementation-spec.md:59-63, 76-82; context.md:50-58.
- **Rule it implies**: Before seeding any resource at startup, grep for an existing uniqueness constraint/upsert path; if absent, build one rather than re-inserting on restart.

### 2026-08-06 — persist-strategy-scores — design
- **Pattern**: To add DB durability to volatile in-memory service state without changing (and risking)
  the read path, use **write-through + hydrate-at-boot**: keep the in-memory dict as the sole read
  source, add a best-effort DB upsert on write, and hydrate the dict from the DB once at startup. A
  best-effort write (FR-7-style) paired with a read path hitting the *same* store risks a false success
  ack on the next read — the false-success hazard of "best-effort write + read-from-DB" (a swallowed
  write then a DB read → NOT_FOUND for a value the caller was just told succeeded). Keep reads served
  from the in-memory/already-acked state (write-through), not the just-written durable store, unless the
  write is confirmed synchronous.
- **Evidence**: `services/xstockstrat-analysis/app/handlers/servicer.py` (`hydrate_scores`, best-effort
  upsert in `ScoreStrategy`), `app/main.py` boot call; design.md § Chosen Approach (feature 064);
  design.md:12-16, 85-87.
- **Rule it implies**: prefer write-through+hydrate over DB-direct reads when a best-effort write and a
  durable read path must coexist; reuse the existing repo/pool (no new pool — F-06).
- **Merged from**: 2 entries (2026-07-03, 2026-08-06) — the same write-through+hydrate / false-success-ack lesson for feature 064's persist-strategy-scores.

### 2026-08-06 — persist-strategy-scores — reuse
- **Pattern**: DOUBLE PRECISION columns silently accept NaN/Infinity; JSONB columns reject them and fail the write.
- **Evidence**: design.md:109-112; context.md:85-87.
- **Rule it implies**: scope `math.isfinite`-style guards to the JSONB-bound fields only, not scalar float columns — an asymmetric guard here is correct, not a bug.

### 2026-08-06 — persist-strategy-scores — reuse
- **Pattern**: an AsyncMock `fetchrow` whose return value simply echoes its input never exercises decode logic (e.g. `_to_dict`'s JSONB-string parsing), so decode bugs pass silently.
- **Evidence**: design.md:72-73, context.md:43.
- **Rule it implies**: any repo test mocking asyncpg over JSONB/serialized columns must assert the decode function against a literal serialized (string) row, never a mock-echoed dict.

### 2026-08-06 — trigger-backfill-mcp-tool — design
- **Pattern**: An explicit user "build X now" instruction can stand in as recorded P-04 sign-off for a quick-mode design gate when no contested tradeoff survives adversarial synthesis.
- **Evidence**: context.md:61-65 (066).
- **Rule it implies**: Record such standing approvals inline in context.md instead of re-prompting; only prompt when a real unresolved tradeoff remains.

### 2026-08-06 — trigger-backfill-mcp-tool — design
- **Pattern**: A new MCP agent tool has **five** discovery/documentation surfaces, not one: the
  `app/tools.py` module-docstring tool count + enumeration, the agent `CLAUDE.md` tool table, the
  `docs/runbooks/mcp-tools.md` reference (header count + per-tool section), the
  `docs/runbooks/CLAUDE.md` index line, and any **operational runbook** that documents how to do
  the underlying task (e.g. `historical-backfill.md` for a backfill tool). Recon found only four; the
  mandated Phase 1 adversarial round caught the fifth (`historical-backfill.md`) — the operational
  runbook is the surface that makes the capability *findable* by an operator solving a problem, so
  treat recon's own discovery-surface list as provisional, not final. The `/api/tools` catalog itself
  is automatic (FastMCP registration), but its name-set test is the built-in reachability proof.
- **Evidence**: feature 066 design.md § Chosen Approach (Docs — five surfaces); adversary round-1
  C-10(a) finding; `services/xstockstrat-agent/app/main.py:180` (auto catalog);
  `tests/test_tools_endpoint.py:23-35` (name-set test); design.md:72, context.md:53.
- **Rule it implies**: C-10(a) applies to tool/CLI/API additions, not just UI routes — enumerate
  the discovery surfaces (including task-oriented runbooks) at recon time and prove the shared one
  with a test; the adversarial round is a required backstop for doc-surface completeness, so don't
  skip or shortcut it even in quick mode.
- **Merged from**: 2 entries (2026-07-20, 2026-08-06) — the detailed "five discovery surfaces" entry and its re-distillation ("recon's surface list is provisional; the adversarial round is the backstop"), both feature 066.

### 2026-08-06 — trigger-backfill-mcp-tool — reuse
- **Pattern**: `MessageToDict` renders proto int64 fields as strings.
- **Evidence**: context.md:127-128 (066).
- **Rule it implies**: Assert string values for int64 fields in MessageToDict-based tests.

### 2026-08-06 — trigger-backfill-mcp-tool — design
- **Pattern**: When an adversarial design round rejects the low-effort version of a fix (partial refactor / fallback), it can still be recorded as a contingency to fall back to if execution hits trouble, rather than discarded outright.
- **Evidence**: design.md:86-88, context.md:116-121 (066).
- **Rule it implies**: If the full/harder approach ships cleanly, no separate action needed — but note in context.md when a contingency was available and unused, so the reasoning isn't lost once design.md is pruned.

### 2026-08-06 — fix-custom-formula-allnone — design
- **Pattern**: When a per-symbol/per-item loop gains a new failure path, any pre-existing aggregate status gate keyed only on the old failure signals must be widened, or an all-failed run silently reports OK and persists a spurious score.
- **Evidence**: implementation-spec.md:73-81 (feature-053 regression caught in design round 3).
- **Rule it implies**: when adding a new exception/skip branch to an aggregation loop, grep every downstream boolean gate derived from the old accumulators before declaring the change complete.

### 2026-08-06 — fix-custom-formula-allnone — reuse
- **Pattern**: Playwright's `webServer`-managed `next build && next start` can exceed sandbox wall-clock; pre-building with `pnpm build` + `pnpm start` + `reuseExistingServer` gets a real pass instead of a timeout.
- **Evidence**: implementation-spec.md D-3 (context.md:139-141).
- **Rule it implies**: for slow-sandbox e2e runs, pre-build+pre-start the server rather than trusting the in-band `webServer` block.

### 2026-08-06 — fix-custom-formula-allnone — design
- **Pattern**: Don't consolidate two superficially-similar helpers whose failure contracts differ (one truncates, one raises) just because they look duplicative — the divergence is the point, and merging adds hot-path blast radius.
- **Evidence**: design.md:140-142.
- **Rule it implies**: before proposing a DRY refactor of two similar-looking helpers, diff their failure/edge-case semantics, not just their shape.

### 2026-08-06 — backtest-results-visualization — design
- **Pattern**: For a historical/persisted-result read path, prefer DB-only reads over an existing in-memory cache built for a different purpose (unconditional writes for all statuses, key collisions, no eviction) — the cache's shortcuts become correctness bugs once repurposed as a read source.
- **Evidence**: design.md:50-54, 106-108 (analysis `self._backtests` dict rejected as `GetBacktest` source)
- **Rule it implies**: Before reusing an in-memory structure as a new read path, audit its write-time invariants against the new read contract.

### 2026-08-06 — strategy-reentry-cooldown — reuse
- **Pattern**: Before adding a workaround for a suspected protobuf "presence bug" (e.g. post-construction assignment to dodge `field=None`), verify current constructor semantics — Python protobuf already omits `None` kwargs for optional fields correctly.
- **Evidence**: design.md:154-155; context.md:325-329
- **Rule it implies**: verify the decoder/codegen contract before working around it (reinforces P-03).

### 2026-08-06 — strategy-reentry-cooldown — reuse
- **Pattern**: When host tooling lacks CI's exact binaries (golang-migrate, full Playwright build), a scoped fallback (throwaway `initdb` cluster; `tsc`+lint+manual dev-mode drive) still catches real bugs pre-merge if logged explicitly as a Deviation Log entry, not silently skipped.
- **Evidence**: context.md:252-257, 347-350 (D1/D2)
- **Rule it implies**: an unavailable CI tool requires a documented equivalent-fallback, never silent skip.

### 2026-08-06 — strategy-partial-update — design
- **Pattern**: When adding merge/patch semantics to an existing write RPC, audit every caller that constructs the request payload — a client that fabricates full defaults from `None`/empty Python values defeats a server-side partial-merge fix even after the server is correct.
- **Evidence**: `services/xstockstrat-agent/app/tools.py:338-344` (pre-fix); design.md §4; context.md session 2026-07-26 (steps 3-6)
- **Rule it implies**: a "fix the server merge" design must trace every payload-building caller for silent-default fabrication before declaring the bug fixed.

### 2026-08-06 — strategy-partial-update — reuse
- **Pattern**: `AsyncMock`-based repo fakes make `HasField()` on a mocked proto request return truthy by default, so a new proto-presence branch (e.g. FieldMask detection) silently takes the wrong path in every pre-existing test until the fake is replaced with a real proto.
- **Evidence**: context.md:170-171 (test_analysis_servicer.py `_update_req`)
- **Rule it implies**: when adding `HasField`/presence-gated branching to an RPC, replace `MagicMock`/`AsyncMock` request fakes with real proto instances in the same step, not after.

### 2026-08-06 — backtest-time-window — design
- **Pattern**: A debated design's own stated invariant can still contain an arithmetic bug; writing the edge-case test (k>0) before landing plumbing catches what a "looks right" read of the design misses.
- **Evidence**: context.md:173-200.
- **Rule it implies**: when a design's worked example has multiple claims that must jointly hold, test the edge case the design text glosses over before trusting plumbing.

### 2026-08-06 — backtest-result-attachment — reuse
- **Pattern**: use a fixed user-facing error string, not `str(e)`, when an exception repr could embed a large/sensitive payload.
- **Evidence**: context.md:461-465
- **Rule it implies**: When an exception's string representation could embed a large or sensitive payload, always return a fixed generic user-facing error string instead of `str(e)`.

### 2026-08-06 — mcp-config-management — design
- **Pattern**: a "verify, don't reimplement" FR forced code-tracing during review, surfacing two live prod defects unrelated to the reviewed feature.
- **Evidence**: context.md:117-141.
- **Rule it implies**: when a spec claims an existing mechanism "already does X," trace the actual code path.

### 2026-08-06 — mcp-config-management — design
- **Pattern**: gating by "request looks authorized" can be true on a transport meant to be denied; only code-path unreachability is safe.
- **Evidence**: design.md:40-49, context.md:298-303.
- **Rule it implies**: gate via unreachability, not runtime introspection.

### 2026-08-06 — fix-config-write-authz — design
- **Pattern**: cited "platform precedent" doc was backwards from the code it described.
- **Evidence**: `header-propagation.md:36-37` vs `servicer.py:207-220`.
- **Rule it implies**: verify cited cross-service precedent against code directly.

### 2026-08-06 — fix-config-value-roundtrip — reuse
- **Pattern**: When a bug stems from wire-format field-casing mismatches (camelCase ts-proto vs snake_case DB/proto-descriptor), a hand-built test request can accidentally use the "wrong" (but bug-compatible) shape and mask the defect; route such tests over a real gRPC connection to force genuine wire shape.
- **Evidence**: docs/roadmap/features/075-fix-config-value-roundtrip/context.md:33-36
- **Rule it implies**: For any bug involving field-name casing between wire and storage layers, write the regression test against a live client call, not a hand-constructed request object.

### 2026-08-06 — fix-mcp-formula-lifecycle — design
- **Pattern**: When a partial-update tool already uses a None-sentinel (omitted=unchanged) mechanism, don't add a separate `clear_fields` escape hatch for explicit erasure — every field's "clear" is already expressible via its falsy value ([]/""/0/false), and any field needing erasure protection is covered by the existing erasure guard regardless of how the clear was expressed.
- **Evidence**: docs/roadmap/features/086-fix-mcp-formula-lifecycle/context.md:47 (deviation from design.md:46).
- **Rule it implies**: extends the CF-N4 litmus — a "deliberate erasure" param is speculative scaffolding when the sentinel mechanism already covers it; drop it.

### 2026-08-06 — fix-mcp-additive-tools — ordering
- **Pattern**: When several SDD features are spawned from one triage/audit report, they commonly edit the same shared counter files (tool catalogs, doc tool-counts) in parallel; expect a small merge reconciliation rather than treating divergent counts as a defect.
- **Evidence**: context.md:31 (087 vs 086 catalog); insights.md 2026-08-02 entries for sibling features 086/091/092/093 from the same report.
- **Rule it implies**: when triaging a multi-finding report into several features, note shared-file touchpoints in each feature's context.md up front and check merge-order.md before opening the final PR.

### 2026-08-06 — fix-mcp-additive-tools — design
- **Pattern**: When a manual (non-standard) enum/int projection choice is made for model-readability reasons, its rationale and revisit trigger get lost the moment the design doc is deleted unless restated as a code comment or docstring caveat, not just an "Open Risk" bullet.
- **Evidence**: design.md:62-63 (enum name over int, "if a consumer needs the int, revisit"); docs/runbooks/mcp-tools.md:109-110 states the choice but not why.
- **Rule it implies**: when a design.md "Open Risk" documents a deliberate tradeoff with a future revisit condition, carry that condition into a code comment/docstring at the decision site, not only the design doc, so it survives archival.

### 2026-08-06 — fix-mcp-signal-source-verbs — design
- **Pattern**: when one RPC's blind-upsert is split into honest AIP-161 verbs (register/update/mask/reactivate), grep for sibling RPCs with the same shape (single "operation" string dispatch over one upsert) — feature-070's fix did not propagate to this RPC and sat as a live bug until a separate triage report caught it.
- **Evidence**: docs/roadmap/features/088-fix-mcp-signal-source-verbs/recon.md:75-76 (RC-2).
- **Rule it implies**: after any verb-split fix, search the repo for structurally identical RPCs and file them as follow-on bugs rather than assuming the pattern generalized.

### 2026-08-06 — fix-mcp-signal-source-verbs — design
- **Pattern**: the adversarial design round (not the product-spec) discovered that config-ui was itself reproducing the exact bug on the human-facing surface — a maskless caller invisible to the original triage.
- **Evidence**: context.md:28 (R2 finding), design.md §6.
- **Rule it implies**: when fixing a shared-mutation-RPC bug, explicitly enumerate *every* caller (UI, agent, internal producers) during design, not just the ones named in product-spec Affected Services.

### 2026-08-06 — fix-mcp-signal-source-verbs — design
- **Pattern**: converting upsert-style register to strict `ALREADY_EXISTS` breaks any internal "ensure registered on startup" caller unless it's taught to tolerate that specific code.
- **Evidence**: recon.md:68-72; design.md §4 (fundsignal_loop `_ensure_source_registered`).
- **Rule it implies**: before strictening any register verb, grep for internal callers with idempotent-registration retry/try-except patterns and add narrow (not blanket) exception handling for the new ALREADY_EXISTS contract.

### 2026-08-06 — fix-mcp-strategy-lifecycle — ordering
- **Pattern**: several concurrent features (086-089) all edited the agent's `client.py`/`tools.py`/`mcp-tools.md`/strat-lab skill; each required explicit merge-order awareness noted in context.md rather than discovery at merge time.
- **Evidence**: context.md:30
- **Rule it implies**: when a feature touches the MCP agent's shared client/tools/docs surface, check other in-flight features touching the same files and record merge-order in context.md during design, not at PR time.

### 2026-08-06 — fix-mcp-strategy-lifecycle — design
- **Pattern**: reactivation was shipped as its own enum verb (mirroring feature 088's `ManageSignalSource`) with an existence-check + atomic-catch pair for register, rather than an upsert.
- **Evidence**: design.md:11,66-67,70-71
- **Rule it implies**: for "bring back a soft-deleted/deactivated row" bugs, prefer an explicit reactivate verb + `ALREADY_EXISTS` existence-check-plus-unique-violation-catch pair over overloading the create/register verb.

### 2026-08-06 — fix-mcp-screener-correctness — reuse
- **Pattern**: when adding a threshold/filter over a model's output score, reuse the platform's existing normalization transform (`scoring.buy_threshold`) rather than comparing the raw score value.
- **Evidence**: design.md:23-30, context.md execute session.
- **Rule it implies**: any new score-based filter must locate and reuse the canonical score-transform helper, not assume raw score is comparable across contexts.

### 2026-08-06 — fix-mcp-config-key-registry — design
- **Pattern**: a TOCTOU existence-check-then-upsert race was left unlocked because `ON CONFLICT DO UPDATE` demotes the loser to a benign UPDATE.
- **Evidence**: design.md "Open Risks — Concurrency (accepted)"; `configServiceImpl.ts` (context.md 2026-08-02).
- **Rule it implies**: before locking a check-then-write race, verify whether the write's own conflict handling already makes the worst case harmless; document the accepted-risk reasoning since the code carries no trace of it.

### 2026-08-06 — fix-mcp-config-key-registry — design
- **Pattern**: when a fix narrows a proposed AC to only the write path, record *per-surface* rationale (boot safety vs. UX) even when both surfaces keep identical observable behavior (empty-return) — otherwise a later agent sees only uniform behavior and cannot tell it was chosen, not missed.
- **Evidence**: design.md:65-70 vs recon.md:74.
- **Rule it implies**: a design that narrows recon's recommended scope must state the rejected scope and its per-surface reason in context.md/design.md, not just the accepted scope.

### 2026-08-06 — fix-mcp-writepath-authz — reuse
- **Pattern**: Switching a Node test suite from lazy try/catch/strip-types execution to compile-first (`tsc && node --test dist/...`) can surface a real, previously-silent type error immediately upon switching.
- **Evidence**: context.md:131-132 (notify Step 3).
- **Rule it implies**: expect (and welcome) latent-bug failures when applying the 074 compile-first-harness fix elsewhere.

### 2026-08-06 — fix-mcp-extract-credentials — design
- **Pattern**: For a config/read call sitting **after** a commit or **outside** a narrow try-block (post-commit best-effort reads, registration side-reads), use broad `except Exception` rather than a narrow transport-only catch — a non-transport error there must not fail the already-completed primary operation.
- **Evidence**: design.md:39-43,86-87; implementation-spec.md:140-144,148-152; context.md:134-137 (O2)
- **Rule it implies**: when adding error handling to a best-effort/post-commit read, classify it explicitly as best-effort (broad catch + logged default) vs. must-surface (narrow catch + re-raise) — don't default to narrow.

### 2026-08-06 — opportunity-universe-unification — reuse
- **Pattern**: When Playwright e2e tests assert server-persisted mutation state against an in-process mock backend, use per-page `page.route()` isolation rather than a shared mock-server instance, because `fullyParallel` runs pollute shared state across specs.
- **Evidence**: `docs/roadmap/features/097-opportunity-universe-unification/context.md:305`.
- **Rule it implies**: stateful mock-backend fixtures backing parallel e2e specs must be request-scoped (per-page route handlers), not module-level singletons.

### 2026-08-06 — broker-failure-simulator — design
- **Pattern**: When a feature story originates from an external review (not internal backlog), run a lightweight feasibility re-check immediately after `/sdd-story` — reusing a prior feature's re-check method (context.md:19) — verifying prerequisite infra (CI service containers) and prerequisite production behavior (e.g., an automated code path the safety feature would protect) actually exist, before spending `/sdd-design` effort.
- **Evidence**: docs/roadmap/features/103-broker-failure-simulator/context.md:17-26 (and referenced 102 context.md)
- **Rule it implies**: For infra-heavy or safety-net test-tooling features sourced from external reviews, add a feasibility check-before-design step; demote early if a hard prerequisite (CI DB containers, an automated execution path) is absent.

### 2026-08-06 — trading-state-machine-invariants — design
- **Pattern**: A lightweight feasibility re-check right after `/sdd-story` (before investing in `/sdd-design`) caught a spec built on two facts the story text didn't verify: missing tooling in-stack and a nonexistent capability (autonomous order flow) to harden.
- **Evidence**: docs/roadmap/features/104-trading-state-machine-invariants/context.md:17-24
- **Rule it implies**: When a product spec originates from an external review/checklist rather than in-repo need, verify its premises against the current codebase (existing tooling, existing callers) before running `/sdd-design`, not during it.

### 2026-08-06 — market-data-freshness-and-quality-gate — design
- **Pattern**: When a feasibility check shows a proposed feature's valuable subset already fits an existing enforcement point, demote the standalone feature and record the fold-in as a recommendation in the *target* feature's context.md rather than losing the requirement.
- **Evidence**: docs/roadmap/features/106-market-data-freshness-and-quality-gate/context.md:26-29 (folded into 023-position-sizing-engine/context.md)
- **Rule it implies**: On demotion, always write the salvaged scope into the absorbing feature's context.md before archiving.

### 2026-08-06 — trading-safety-dashboard-slos — reuse
- **Pattern**: Before speccing a new `xstockstrat-ui` page for operator-facing metrics/SLOs, check whether the existing Grafana Cloud/OTel dashboard mechanism (`packages/otel/dashboards/`, feature 033) can host it as new panels instead — far cheaper than a new UI surface.
- **Evidence**: docs/roadmap/features/108-trading-safety-dashboard-slos/context.md session 2026-08-04T01:00:00Z
- **Rule it implies**: /sdd-design for any new ops-facing dashboard page must explicitly compare "new UI page" vs "extend existing Grafana/OTel dashboards" before choosing.

### 2026-08-06 — live-trading-game-day — design
- **Pattern**: A product spec adapted from an external best-practice/risk-review source (team-oriented ops cadence: on-call rotations, scheduled ceremonies) can be structurally unworkable for a solo-maintainer repo even when technically sound.
- **Evidence**: docs/roadmap/features/109-live-trading-game-day/context.md:17-22 — demoted within an hour of story creation once checked against `git log` author list / absence of `CODEOWNERS`.
- **Rule it implies**: When `/sdd-story` derives a spec from an external checklist/review, explicitly check the proposed operating cadence (rotations, multi-person ceremonies) against this repo's actual maintainer count before advancing past draft.

### 2026-08-06 — broker-state-reconciliation — design
- **Pattern**: This platform's authz headers (`x-user-id`/`x-access-scope`/`x-trace-id`) carry exactly one trust shape today — a value the external edge injects once after authenticating a real human, then internal services only ever *forward*, never *originate*. A design round proposed reusing `x-access-scope`'s bitmask for a background service to *self-assert* an elevated scope on its own outbound call (no inbound request to forward from) — this looks like a small, natural extension of an existing mechanism, but it's actually a different trust primitive: the check becomes "does this (namespace,key) tuple allow the bit," not "did a real authenticated actor grant this," and since the check has no caller-identity component, *any* code path in the calling service's binary — not just the intended automated caller — can construct the same header. The fix that survived adversarial review was a structurally separate channel (a distinct metadata field + a hardcoded `{caller, resource, allowed-target-values}` allow-list), explicit about trusting network position (the same trust anchor every other backend RPC on this platform already relies on) rather than silently piggybacking on the human-role bitmap.
- **Evidence**: `docs/roadmap/features/102-broker-state-reconciliation/design.md` § "Internal-caller authz for `platform.trading_state`" and § Rejected Alternatives ("Reusing `x-access-scope`'s user-role bitmap for a service self-assertion"); `docs/roadmap/features/102-broker-state-reconciliation/context.md` § Session 2026-08-06, round 2→3.
- **Rule it implies**: when a background/automated process needs to write somewhere normally gated to human operators, do not extend the human-role header — introduce a distinct, purpose-built channel with its own caller-identity check and (for anything safety-critical) a direction/value restriction, so the human-authz path and the service-self-assertion path stay separately auditable and separately revocable. Candidate design principle for a future Constitution pass on internal-caller authz patterns generally.

### 2026-08-06 — backfill-backtest-coverage — design
- **Pattern**: For an RPC that operates over multiple independent items in one call (e.g. a multi-symbol backtest), return a soft structured per-item status (`status` enum + per-item diagnostic messages) instead of a hard gRPC error when some items succeed and others don't — preserves partial results for callers instead of failing the whole call.
- **Evidence**: `docs/roadmap/features/053-backfill-backtest-coverage/product-spec.md` Resolved Decisions "Insufficient-data signaling" (pruned by this archival).
- **Rule it implies**: When a request fans out per-item internally, prefer a soft aggregate status + per-item detail over an all-or-nothing error.

### 2026-08-06 — backfill-backtest-coverage — reuse
- **Pattern**: Marking a proto field `[deprecated = true]` during a one-release deprecation cycle causes `golangci-lint`'s staticcheck (SA1019) to flag every remaining legitimate read of that field in the service that still must support it during the window. Suppress with a scoped `//nolint:staticcheck` + reason comment on the intentional reads rather than prematurely deleting the still-needed reader code.
- **Evidence**: `docs/roadmap/features/053-backfill-backtest-coverage/implementation-spec.md` Deviation Log, Steps 1/3–6 (pruned by this archival); pattern re-used implicitly by 080's readers-sweep (see 2026-07-29 — 080-fix-backfill-timeframe-enum — reuse, above).
- **Rule it implies**: Deprecation-cycle PRs that mark a field `deprecated = true` should proactively run the linter and expect/handle SA1019 on intentional in-window readers, not treat it as a surprise blocker.

### 2026-08-06 — backtest-debug-info — design
- **Pattern**: An "always-included, no opt-in" response-shape decision (vs. a request-gated flag) is not free — it forces a companion resource-bounding contract change (here, a global range cap applied to *every* caller of the RPC, not just the new feature's consumers) that must be scoped and reviewed as part of the same feature, not treated as independent.
- **Evidence**: `docs/roadmap/features/064-backtest-debug-info/product-spec.md` FR-4b (pruned by this archival) / `context.md` session "2026-07-08 — spec refinement" (OQ-2 resolution); `docs/patterns/config-governance.md:90`.
- **Rule it implies**: when a design makes a response field always-included rather than opt-in, explicitly re-check the RPC's existing size/latency contract for *all* callers, not just the new one.

### 2026-08-06 — fix-backfill-timeframe-enum — design
- **Pattern**: When adversarial design review discovers that a reported defect is one instance of a broader producer-family bug spanning multiple services, fix the whole family in one feature rather than splitting it by severity or type — this codebase's history already shows splitting a defect family leads to only part of it getting fixed.
- **Evidence**: `docs/roadmap/features/080-fix-backfill-timeframe-enum/design.md` § Rejected Alternatives, last row ("Split into two features... this family has already demonstrated that failure mode four times"); `product-spec.md` § marketdata (both pruned by this archival).
- **Rule it implies**: at a design gate, when scope-widening is proposed for a defect family, treat "split it to ship the urgent part faster" as the higher-risk option by default in this codebase, not the safer one.

### 2026-08-06 — fix-backfill-timeframe-enum — design
- **Pattern**: An irreversible data-merging migration (e.g. collapsing duplicate-spelling rows like `'1Day'`/`'1d'`) should write its own remediation log table *before* the merge/delete runs, so `.down.sql` can be a faithful reverse instead of the no-op a merge would otherwise force, and so post-hoc audits of what was collapsed remain possible.
- **Evidence**: `docs/roadmap/features/080-fix-backfill-timeframe-enum/context.md` § Decisions ("The FR-14 migration carries a remediation log..."); `services/xstockstrat-marketdata/migrations/003_canonicalize_ohlcv_timeframe.{up,down}.sql`.
- **Rule it implies**: any migration that merges/deletes rows to resolve a duplicate-spelling collision should default to a remediation-log pattern, not a bare no-op `.down.sql`.

### 2026-08-06 — fix-backfill-timeframe-enum — design
- **Pattern**: A migration against a table with a live concurrent writer (e.g. a poller inserting rows every ~60s) needs its own idempotent re-check (e.g. `WHERE NOT EXISTS` inside the `UPDATE`) in addition to any pre-flight quiesce step — a delete-then-update migration that only diffs whole-table counts can have a canonical row committed *between* its delete and update branches, reintroducing the exact PK violation the migration exists to avoid. A quiesce alone depends on an operator remembering a manual step and doesn't close the race window.
- **Evidence**: `docs/roadmap/features/080-fix-backfill-timeframe-enum/implementation-spec.md` § Step 5 Codebase Evidence "Concurrency precondition" (pruned by this archival); `context.md` round-1 review note W9.
- **Rule it implies**: any migration touching a table with a live writer must pair its pre-flight quiesce with an independent idempotent guard inside the write statement itself.

### 2026-08-06 — fix-backfill-timeframe-enum — reuse
- **Pattern**: In this repo's Playwright setup, `page.reload()` is unreliable for asserting a *specific* follow-up network request against a component with a multi-request mount cascade (races completed before/after the assertion's `waitForRequest` unpredictably). A deterministic UI interaction that triggers exactly the request under test (e.g. clicking a timeframe button) is the more reliable substitute, and still proves the same thing.
- **Evidence**: `docs/roadmap/features/080-fix-backfill-timeframe-enum/context.md` § Session — Step 8; `services/xstockstrat-ui/e2e/trader/chart-panel.spec.ts`.
- **Rule it implies**: when an e2e assertion needs to observe a specific outbound request tied to a mount cascade, prefer a targeted interaction over `page.reload()`.

### 2026-08-06 — qa-capability — design
- **Pattern**: When splitting write authority between an advisory subagent and a write-capable skill (P-01), enforce the boundary with a runtime check against **live state** (e.g. any `feature.md` at `in-progress` + its current step's `**Files**`), not with prose policy alone — this is what makes the actor-authority rule falsifiable rather than aspirational.
- **Evidence**: `docs/roadmap/features/081-qa-capability/context.md:16-19` ("The interlock, not the prose, enforces P-01").
- **Rule it implies**: any future P-01-style read/write split should ship a boot-time or pre-write interlock keyed off live orchestration state, not just an `allowed-tools` declaration.

### 2026-08-06 — qa-capability — design
- **Pattern**: For a write-capable tool/skill whose job is authoring test files across many services, express the write boundary as a **file-pattern allowlist** (`**/*_test.go`, `**/*.test.ts`, `**/__tests__/**`, `**/tests/test_*.py`), not a directory denylist (`never edit src/, app/, internal/`) — a directory denylist blocks the core job wherever a language's test files live inside the runtime directory tree.
- **Evidence**: `docs/roadmap/features/081-qa-capability/context.md:30-31`; `product-spec.md:34-36` (pruned by this archival).
- **Rule it implies**: when scoping a write boundary for any tool that must write test code, enumerate the language's actual test-file locations first — don't assume tests live outside the source tree.

### 2026-08-06 — qa-capability — ordering
- **Pattern**: When a feature both deletes a referenced resource and repoints its references, do both in the **same commit**, not deletion-then-repoint across a sequence — an intermediate commit where the delete has landed but a reference hasn't yet is a red CI window for any validator that greps for the reference.
- **Evidence**: `docs/roadmap/features/081-qa-capability/context.md:169-170` (design.md:55, pruned by this archival).
- **Rule it implies**: when a step description says "delete X" and another step says "update references to X," collapse them into one step/commit.

### 2026-08-06 — ui-revamp-opportunities-first — ordering
- **Pattern**: When a user's explicit scope directive contradicts the design's own recommended slicing (e.g. "do it all in one feature, no phased migration"), that must trigger an immediate, in-place **product-spec governance refresh** (scope / proto-DB-config gates / Reviewers) and a re-run of `/sdd-review product-spec` *before* `/sdd-execute` — not just a note left in `design.md`. Otherwise the originally-marked-N/A gates (breaking-proto approval, config-key approval, DB-migration approval) stay silently inactive even though the work now requires them.
- **Evidence**: `docs/roadmap/features/083-ui-revamp-opportunities-first/context.md` 2026-07-31 sdd-design session ("DECISION — user scope override" + "Governance consequence").
- **Rule it implies**: extends **C-11** — a recorded user scope-override is not itself sufficient; the artifacts whose "no change" claims it invalidates must be refreshed and re-reviewed in the same design phase, before spec generation.

### 2026-08-06 — ui-revamp-opportunities-first — design
- **Pattern**: A "matches the handoff" fidelity sign-off based on content/screenshot comparison can miss layout overflow entirely — two independent overflow causes (an unwrapped raw `<table>`, and additive fixed-width header chrome) surfaced only once a scripted per-route `scrollWidth <= clientWidth` sweep at a phone viewport was added, after two separate rounds of "eyeballed" review had already signed off.
- **Evidence**: `docs/roadmap/features/083-ui-revamp-opportunities-first/context.md` "Screener mobile responsiveness fix" and "phone-frame overflow sweep (all screens)" sessions; `services/xstockstrat-ui/e2e/mobile-overflow.spec.ts`.
- **Rule it implies**: for any UI feature claiming visual/handoff fidelity, gate the claim with an automated per-route horizontal-overflow assertion at the target mobile viewport, not a screenshot/content diff alone.

### 2026-08-06 — ui-revamp-opportunities-first — reuse
- **Pattern**: at UI-polish stage, when a spec calls for a new near-duplicate primitive (e.g. a `CardError`), check whether an existing primitive + variant already covers it (`CardNotice variant="error"` + `QueryStateMessages`) before adding one — avoids tripping the DRY guard rail on cosmetic-stage work. Extract a shared formatter/component the moment a second screen needs the same presentation logic, not after a third repeats it.
- **Evidence**: `docs/roadmap/features/083-ui-revamp-opportunities-first/context.md` Steps 29-30 session and the "Handoff-fidelity pass — E: Portfolio (Book) rebuild" / "E screens 3-8" sessions.
- **Rule it implies**: reinforces the DRY guard rail — check for an existing primitive/variant match before adding a new one even at late-stage polish steps.

### 2026-08-06 — ui-revamp-opportunities-first — reuse
- **Pattern**: reusing a segment-scoped component (e.g. a trader-only form) inside a different segment's route requires checking whether that segment's layout provides every context provider the component silently depends on — it may not. The FR-6 order ticket reused the trader-only `OrderForm.tsx` on an `insights/market/[symbol]` route, but the insights layout only provides React Query, not `AccountContext`; the ticket had to explicitly wrap `AccountProvider`.
- **Evidence**: `docs/roadmap/features/083-ui-revamp-opportunities-first/context.md:391-400`, Step 26 session.
- **Rule it implies**: before reusing a component across segments, check the receiving segment's layout for every context provider the component depends on; wrap explicitly if missing, don't assume parity across segments.

### 2026-08-06 — screener-watchlist-fidelity — reuse
- **Pattern**: In a master-detail UI where create-then-select relies on an invalidate-and-refetch mutation, do not set the new selection directly in the mutation's `onSuccess` if a reconcile effect also runs on the refetched list (e.g. "reset selection to first item when the current selection isn't present"). The reconcile effect can win the race and clobber the just-created selection before the refetch lands. Defer the selection through a ref that only commits once the new id is observed in the refetched set.
- **Evidence**: `docs/roadmap/features/098-screener-watchlist-fidelity/implementation-spec.md:265-269` (Deviation Log, pruned by this archival); `services/xstockstrat-ui/src/app/insights/watchlists/page.tsx` (`pendingSelectRef`).
- **Rule it implies**: for any "create → auto-select" flow built on invalidate+refetch mutations, defer the post-create selection assignment until the refetched collection actually contains the new id — never set it synchronously in `onSuccess` if a reconcile/default-selection effect also runs on that same collection.

### 2026-08-07 — exit-cooldown — design
- **Pattern**: An entry-side gate on an edge-triggered state machine (feature 069's re-entry cooldown: `if not in_position and latest.entry:`) is naturally reachable after a restart even when the restart-state default is wrong, because "not in position" is exactly the default. A gate on the *opposite* transition (this feature's exit-side cooldown: `elif in_position and latest.exit:`) is NOT — if the durable "am I in position" state defaults to `False` post-restart, the exit branch becomes permanently unreachable for a genuinely-open pair, silently disabling both the gate and the transition's alert. This asymmetry is invisible until a second gate is added on the transition the first one didn't cover; feature 069 never needed to solve it because its gate was on the "safe by default" side.
- **Evidence**: `docs/roadmap/features/116-exit-cooldown/design.md` § Chosen Approach ("Live loop — bar-replay for the common case"), rounds 1-2 of the design debate (`context.md` 2026-08-07 sdd-design session).
- **Rule it implies**: before adding a gate to the "unsafe by default" side of an edge-triggered restart-state machine (i.e. the branch that requires `in_position`/similar to be `True` to even run), verify the state it reads is actually durable across a restart — an entry-side precedent gating the opposite transition is not evidence the state is durable, only that its own gate didn't need it to be.

### 2026-08-07 — exit-cooldown — reuse
- **Pattern**: When a live-state-reconstruction problem needs to attribute an event to a strategy/owner, check which of the platform's own domain objects actually carries that attribution before designing a backfill — `portfolio.Position` (broker holdings) has no `strategy_id`, but `trading.Order` (the order that created the position) does, because attribution happens at order-placement time, not at position-valuation time. The same "can't attribute a position to a strategy" limitation the codebase already declined to fabricate for feature 083 (`services/xstockstrat-analysis/CLAUDE.md`'s Decide-surface RPCs, "held positions carry no portfolio strategy, so none is fabricated (P-03)") does NOT extend to orders — reaching one layer further back in the data model found real, non-fabricated attribution where the more obvious lookup (the position itself) had none.
- **Evidence**: `docs/roadmap/features/116-exit-cooldown/design.md` § Chosen Approach ("Live loop — boot-time backfill"); `packages/proto/portfolio/v1/portfolio.proto:43-73` (no `strategy_id`) vs. `packages/proto/trading/v1/trading.proto:47` (`Order.strategy_id`); rounds 2-3 of the design debate.
- **Rule it implies**: when P-03 blocks fabricating an attribution from one domain object, check the object one layer upstream/downstream in the data flow (the order that created a position, the signal that created an order, etc.) before accepting the gap — the attribution may exist there even when it's absent at the layer that seemed most direct.

### 2026-08-08 — screener-data-readiness-polling — reuse
- **Pattern**: for a "keep re-checking until it resolves, then merge into a live table" background-poll feature built on TanStack Query, two things paired well: (1) a scan-generation counter (`useState` int bumped on every fresh scan, passed into the poll `useQuery`'s `queryKey`) that orphans an in-flight poll from a superseded scan without any manual cancellation; (2) counting attempts off `dataUpdatedAt`/`errorUpdatedAt` timestamps rather than `data`/`error` object identity, since structural sharing collapses identical-valued retries — see the paired `fails.md` entry (same date) for why identity-keying breaks. Both are small, generic, and reusable by any future "keep polling a mutation-shaped RPC until some rows resolve" feature in this codebase.
- **Evidence**: `services/xstockstrat-ui/src/hooks/useScreenSymbols.ts` (`useScreenSymbolsPoll`), `services/xstockstrat-ui/src/app/insights/screener/page.tsx` (`scanGeneration`, the poll-merge `useEffect`); `docs/roadmap/features/118-screener-data-readiness-polling/design.md` § Chosen Approach.
- **Rule it implies**: for the next "background recheck until resolved" feature on a TanStack-backed page, reach for this pair (generation-keyed `queryKey` + timestamp-keyed effect) directly rather than re-deriving it.

### 2026-08-08 — shadcn-ui-migration — reuse
- **Pattern**: `services/xstockstrat-ui`'s Vitest config (`vitest.config.ts`) never configured `resolve.alias` for the `@/*` path mapping `tsconfig.json` declares — harmless while every unit-testable file used relative imports, but the moment any file in a unit test's import graph switches to `@/...`-style imports (this feature: the shadcn CLI regenerates `src/components/ui/*` with alias imports, replacing the old relative ones), Vitest fails to resolve them even though Next's own bundler (which reads `tsconfig.json` `paths` automatically) is unaffected — the two build tools silently diverge on the exact same source tree. This broke not just the new test files but an unrelated pre-existing test (`copilot.test.ts`) whose import graph happened to touch `badge.tsx`.
- **Evidence**: `services/xstockstrat-ui/vitest.config.ts` (`resolve.alias`); `docs/roadmap/features/119-shadcn-ui-migration/implementation-spec.md` Step 8's Deviation Log.
- **Rule it implies**: any future change that shifts a file under `src/` from relative to `@/...`-alias imports (a codegen regeneration, a refactor, a new generated primitive) should re-run the full Vitest suite, not just the files the change directly touches — the failure surfaces on whichever *other* file's import graph happens to reach the changed one, not on the changed file itself. `vitest.config.ts`'s `resolve.alias` should mirror `tsconfig.json`'s `paths` exactly; verify they haven't drifted before assuming a Vitest resolution failure is a real code bug.

### 2026-08-08 — shadcn-migration-medium-confidence — reuse
- **Pattern**: When two DRY-consolidation targets (here: `AccountsModule.tsx`/`OrderFilters.tsx` filter toolbars) look identical at a glance but differ in real layout details (search box presence, active-filter-count badge, Clear-button placement), resist a `layout: 'modeA'|'modeB'` variant-enum shared component — it collapses into "two components behind a switch," not a real consolidation. Instead build the shared piece as a **slot-based** component that owns only the genuinely-identical inner controls, and let each call site keep owning its own surrounding chrome (Card/CardHeader/etc.), parameterizing only the one or two things that are truly a binary choice.
- **Evidence**: `docs/roadmap/features/121-shadcn-migration-medium-confidence/design.md` § Chosen Approach point 4, § Rejected Alternatives (first bullet).
- **Rule it implies**: reinforces the DRY guard rail — check for an existing primitive/variant match before adding a new one, and prefer a slot-based shared component over a layout-mode-switch when two call sites' chrome genuinely differs.

### 2026-08-08 — shadcn-migration-low-confidence — reuse
- **Pattern**: A product spec named a specific shadcn primitive (`ui/form.tsx` with `Form`/`FormField`/`FormItem`/`FormControl`/`FormMessage`, wired to `useFormContext`) based on documentation current at story-writing time. By the time `/sdd-design` ran, live verification (fetching `https://ui.shadcn.com/docs/components/field` and the react-hook-form integration guide) found shadcn's actual current-recommended primitive had changed to a different, framework-agnostic `ui/field.tsx` family (`Field`/`FieldLabel`/`FieldDescription`/`FieldError`/`FieldGroup`/etc.), combined with `react-hook-form`'s own `Controller`/`useForm` directly rather than a `FormField`-wraps-`useFormContext` indirection layer.
- **Evidence**: `docs/roadmap/features/122-shadcn-migration-low-confidence/design.md` § Round 3, `recon.md` § Round 3 addendum (both citing live `WebFetch` verification, 2026-08-08).
- **Rule it implies**: for any feature naming a specific external library's primitive/component/API by name in its product spec, `/sdd-design` should live-verify that name against the library's current docs/registry before treating it as ground truth — a fast-moving ecosystem (shadcn's registry, in this case) can rename or replace its own recommended pattern between story-writing and design time, and a stale name silently baked into an implementation spec produces code against a primitive that no longer matches upstream guidance.

### 2026-08-08 — shadcn-migration-custom-composites — reuse
- **Pattern**: When a design decision (a shell-vs-restructure fork, here FR-10's Questionnaire shell decision) is later overridden by the user for only *part* of a component, nest the restructured part inside the unchanged outer step-count/heading framing rather than flattening the whole component to match the restructured part's new shape. Nesting keeps existing e2e text-based selectors (`getByText('Step N — ...')`, step-count assertions) valid without a rewrite, at the cost of only rewriting the fill/click *sequencing* inside the restructured part, not the assertions around it.
- **Evidence**: `docs/roadmap/features/123-shadcn-migration-custom-composites/design.md` § Round 3 (Step 1 restructured into 4 nested `Questionnaire.Item` sub-screens inside an unchanged outer "Step 1 — Identity" heading, while Steps 2-4 keep their existing step-number identity).
- **Rule it implies**: when a partial-scope override changes one part of an already-speced component's internal structure, check whether nesting the change inside the unchanged outer framing preserves more of the existing e2e contract than flattening does — the nesting choice is often the lower-e2e-risk option even when it's structurally less "clean."

### 2026-08-08 — shadcn-migration-custom-composites — reuse
- **Pattern**: `useCandlestickChart.ts` hardcodes this app's dark-theme colors as literal hex values (`#22c55e`/`#ef4444`/`#94a3b8`/etc.) rather than reading the app's CSS custom properties, the same way `ui/chart.tsx`'s `ChartContainer`/`ChartConfig` composition does for the `recharts`-based charts. Swapping the hardcoded hex for the CSS variables would get `ChartPanel.tsx` (which stays on `lightweight-charts`, see the FR-5 sanctioned exception in `services/xstockstrat-ui/CLAUDE.md` § Styling) partial visual theming consistency with the rest of the app's charts, without a full chart-library migration.
- **Evidence**: `docs/roadmap/features/123-shadcn-migration-custom-composites/design.md` § Round 2 (FR-5 discussion) and Open Risks; `services/xstockstrat-ui/src/hooks/useCandlestickChart.ts`.
- **Rule it implies**: a candidate low-risk follow-up feature, not a rule to apply now — recorded here so it isn't lost, since it surfaced during design but is explicitly out of this feature's scope.

### 2026-08-09 — shadcn-migration-custom-composites — design
- **Pattern**: A design initially avoided bumping a shared dependency (`recharts` v2→v3) to control blast radius, hand-authoring a new primitive (`ui/chart.tsx`) against the older installed version instead of the shadcn registry's v3-targeted reference file. But this repo's CLI-vendored-primitive convention means that hand-authored file will eventually be silently overwritten by the newer version anyway on a future `apply --preset` re-run (`services/xstockstrat-ui/CLAUDE.md` § Styling) — the "safer, smaller" choice was actually deferring the same work to an unplanned future moment, not avoiding it. When put to the user directly, the tradeoff was surfaced explicitly and the user chose to bump early (closing the gap now, with a scoped recon of the two existing chart files' actual v3-breaking-change exposure) rather than carry it as latent tech debt.
- **Evidence**: `docs/roadmap/features/123-shadcn-migration-custom-composites/design.md` § Round 4 (FR-2's recharts v3 bump); the recon found only one real code fix needed across both existing `recharts` consumers (`CartesianGrid`'s new-required `xAxisId`/`yAxisId` props) — the two v3-specific bits the original hand-authoring plan meant to omit (`initialDimension`, `TooltipValueType`) turned out to be the smaller half of the real exposure, not the whole of it.
- **Rule it implies**: when a design avoids a dependency bump specifically because a CLI-vendored primitive would otherwise need hand-authoring against a newer version, check whether the repo's own re-apply convention (`apply --preset`) means that avoidance is temporary, not permanent — and surface that framing explicitly at the design-fork decision point rather than defaulting to "smaller diff now" without naming the deferred cost.

### 2026-08-09 — shadcn-table-actions-responsive — design
- **Pattern**: A design decision reached verbally between debate rounds (e.g. resolved directly in a
  proposer/adversary round's returned text, or agreed with the user in conversation) is not "settled"
  until it is written into `recon.md`/`context.md`/`design.md`. A later round's adversary subagent —
  or a future `/sdd-spec` session — only ever reads the durable artifacts, never this session's
  transcript. Concretely: Round 3 decided to replace `nav-reachability.spec.ts`'s shared-`Breadcrumb`
  assertion with an `aria-current`-based one (preserving the reachability guarantee for every route
  once the shared breadcrumb was removed), but that mechanism was only ever stated in the round's
  returned text, never written to `recon.md`. Round 4's adversary, reading only `recon.md`, correctly
  flagged the breadcrumb removal as an apparent regression for 15 routes — a false alarm caused
  entirely by the missing checkpoint, not a real design flaw.
- **Evidence**: `docs/roadmap/features/124-shadcn-table-actions-responsive/context.md` § Session
  2026-08-09T23:20:17Z; `recon.md`'s "ADDENDUM 2026-08-09 (Round 4 consolidation)" section, added
  specifically to close this gap before `design.md` was written.
- **Rule it implies**: this is the mid-debate analog of Constitution **P-05** (incremental
  checkpointing "as they happen") — the orchestrator must write each round's mechanism decisions into
  `recon.md`/`context.md` before spawning the next round's subagents, not just carry them forward in
  its own synthesis. A subagent's "regression" finding should first be checked against "was this
  decision actually written down anywhere it could read it?" before being treated as a real design gap.

### 2026-08-10 — shadcn-sidebar-visual-rewrite — design
- **Pattern**: An "ARIA-association" fix (`aria-labelledby` linking a container to its visible
  label) is not a producer-contract claim just because the reference is a syntactically valid,
  non-duplicate IDREF — check the *referencing* element's actual (often implicit) ARIA role first.
  `ui/sidebar.tsx`'s `SidebarGroup` renders a bare `<div>` with no explicit `role`, which resolves
  to the implicit role `generic` — an element excluded from accessible-name computation per
  WAI-ARIA, so `aria-labelledby` on it likely wouldn't reach assistive tech even though the id
  reference itself is perfectly valid HTML. The design round nearly shipped the "valid IDREF"
  check as if it proved the fix worked, until the adversary traced the actual role. The design was
  then simplified further, not just patched: since each interactive child (`SidebarMenuButton`)
  already computes a correct, distinct accessible name from its own visible text, the whole
  `aria-labelledby`/`role="group"` mechanism was dropped rather than fixed — a shared, identical
  accessible name across N sibling containers adds real implementation complexity (id-plumbing, an
  ordering invariant to maintain) for an accessibility improvement that, once actually exposed,
  tells a screen-reader user nothing beyond what they already hear from each interactive child.
- **Evidence**: `docs/roadmap/features/126-shadcn-sidebar-visual-rewrite/context.md` § Session
  2026-08-10T11:00:00Z (Round 3 adversary + orchestrator synthesis); `design.md` § Rejected
  Alternatives (third bullet).
- **Rule it implies**: before treating any `aria-*` wiring onto a shadcn/Radix-vendored primitive
  as "fixed," check the actual rendered element's role (explicit or implicit) — a `<div>`-based
  primitive (`SidebarGroup`, and likely siblings in the same vendored family) needs an explicit
  `role` before an `aria-labelledby`/`aria-describedby` reference onto it means anything to
  assistive tech. And before adding that `role`, ask whether the interactive descendants already
  provide the accessible name a screen-reader user needs — duplicating it at a wrapping-container
  level may be complexity without a real accessibility win. This generalizes the "demonstration is
  not a producer-contract claim" family already in `fails.md` (2026-07-27/29/08-05) to ARIA
  wiring specifically, not just runtime/API behavior.

### 2026-08-10 — shadcn-sidebar-visual-rewrite — reuse
- **Pattern**: a genuine, live-browser Playwright red-before-green cycle IS practical in the
  execute sandbox for `xstockstrat-ui`, even though the default `pnpm exec playwright test <file>`
  invocation is not — the difference is the `setup` project's `warmup.setup.ts`, which pre-fetches
  **21** routes serially (each up to ~90s to compile in dev mode on first hit). The fix: run with
  `--project=chromium --no-deps` (skips the `setup` project dependency entirely) and manually
  pre-warm only the specific route(s) the target spec actually visits via a plain `curl` carrying a
  hand-signed test JWT cookie (same secret/shape as `e2e/helpers/auth.ts`'s `signTestJwt` —
  `jose`'s `SignJWT`, `test-jwt-secret-for-e2e-tests-min32c`). Total cost: ~10-30s per route,
  one-time, then the actual test run completes in well under a minute.
- **Evidence**: `docs/roadmap/features/126-shadcn-sidebar-visual-rewrite/implementation-spec.md` §
  Deviation Log, Step 3 (Attempt 2); `context.md` Step 3 entry — achieved a real RED (3 failures,
  right reasons) then GREEN (9/9 passed in 18.2s) this way, after Attempt 1's full-suite run timed
  out.
- **Rule it implies**: a future `xstockstrat-ui` `test`-step's TDD gate should default to the
  scoped `--project=chromium --no-deps` + targeted-route-pre-warm technique rather than the default
  `playwright test <file>` invocation, whenever the spec under test touches only a handful of
  routes (most single-feature specs do) — reserve the `tsc`+`lint`+`--list` fallback (`fails.md`
  2026-08-10, corrected same-day) for when even the scoped, pre-warmed run still times out, not as
  the first resort.

### 2026-08-10 — unified-symbol-page — design
- **Pattern**: A page rendered under one segment (`/trader`) CAN safely reuse another segment's
  existing browser-client-and-hooks (bound to `/insights/api`) without a new BFF registration,
  verified — not assumed — against four independent facts: (1) the client's `baseUrl` is
  root-relative (`/insights/api`), so a browser `fetch()` from any page resolves same-origin, not
  cross-origin; (2) the DO App Platform ingress has exactly one catch-all rule routing both
  segments' `/api` paths to the same component (`.do/app.yaml`); (3) the session cookie is set with
  `path: '/'`, not segment-scoped (`auth.ts`); (4) the BFF's `requireSession` re-verifies the
  session on every dispatch regardless of which router handled it (`bffShared.ts`). Once all four
  hold, cross-segment reuse is strictly cheaper than dual-registering a one-line `forward()` wrapper
  in the second segment's BFF for every RPC the new page needs.
- **Evidence**: `docs/roadmap/features/125-unified-symbol-page/design.md` § Chosen Approach (BFF
  wiring); design.md round 3's adversary verification against `services/xstockstrat-ui/src/lib/
  bffShared.ts`, `src/lib/auth.ts`, `src/middleware.ts`, `.do/app.yaml`; round 5's adversary
  re-confirmed the same four facts independently before the debate closed.
- **Rule it implies**: before choosing between "dual-register in the new segment's BFF" and "reuse
  the other segment's browser client directly," check these four facts explicitly (root-relative
  baseUrl, single-origin ingress, unscoped session cookie, per-dispatch session re-check) rather than
  defaulting to dual-registration for consistency or assuming cross-segment calls are unsafe by
  default. When adopted, document the exception in the service's own `CLAUDE.md` (the "one client
  per segment" convention) in the same PR, so a future reader has the verified justification instead
  of an unexplained deviation.

### 2026-08-13 — fundamentals-provider-alternative — design
- **Pattern**: When a feature's design-phase acceptance criterion requires citing a **live external
  API/docs source** (not just the codebase), the orchestrator — not `design-proposer`/
  `design-adversary`, which are read-only `Glob`/`Grep`/`Read` subagents with no web tools — must do
  the `WebFetch`/`WebSearch` verification itself, in the main session, before Phase 1, and hand the
  proposer/adversary a written research brief with citations to treat as grounded evidence. This is
  the direct successor to the 2026-08-10 `shadcn-sidebar-visual-rewrite` fails.md entry (external
  reference never fetched, only discovered post-implementation) — applying its rule prevented the
  same gap here. Concretely: researched Finnhub's and Twelve Data's actual free-tier docs
  (rate limits, per-endpoint field/plan gating) via `WebFetch`/`WebSearch` before spawning the
  proposer, which let the proposer immediately disqualify Twelve Data (its free tier categorically
  excludes fundamentals data) with a citable source instead of guessing from training-data
  recollection or carrying forward an un-reverified assumption from an earlier chat turn.
- **Evidence**: `docs/roadmap/features/129-fundamentals-provider-alternative/context.md` § Session
  2026-08-13 — sdd-design (quick), "Live-docs research" bullet (full citation list);
  `docs/roadmap/ledger/fails.md` 2026-08-10 `shadcn-sidebar-visual-rewrite` entry (the rule this
  applies).
- **Rule it implies**: extends the shadcn entry's rule beyond "match a visual reference" to any
  product-spec requirement of the form "verify against live/current external docs, not assumption."
  The orchestrating skill (not a subagent) owns the web-fetch step, synthesizes it into a citable
  brief, and passes that brief — never a bare URL a tool-less subagent can't follow — into the
  proposer/adversary prompts.

### 2026-08-13 — fundamentals-provider-alternative — design
- **Pattern**: When a spec step's open risk can only be closed by a **live call to a
  credential-gated external API** (not just docs research — a design-time `WebFetch`/`WebSearch`
  pass had already exhausted what secondary sources could confirm, per this feature's own
  design.md Open Risk #1), and the agent has no account/credential of its own and cannot sign up
  for one autonomously, the correct move during `/sdd-execute` is to **stop and ask the user for a
  one-time credential**, use it transiently for exactly the verification calls the step specifies,
  and **never** persist it: not in any committed file, not in a spec/context.md write, not in a
  git-tracked scratch location — only the resulting field names/values/behavior go in the record.
  Concretely: the step's own Instructions had already anticipated this exact escalation
  ("if dividend yield is genuinely absent... stop and escalate to the user per P-03"); the actual
  blocker was one level earlier (no way to make the live call at all), handled the same way — an
  `AskUserQuestion` naming the precise gap and what closing it would prove, not a silent skip or a
  best-effort guess. The user supplied a free-tier key; it was used for exactly 3 endpoints across
  3 symbols, referenced only by field-name/value findings in `context.md`, and never appeared in
  any Bash command's `description`, any file write, or any commit.
- **Evidence**: `docs/roadmap/features/129-fundamentals-provider-alternative/context.md` §§
  "Step 2 live field verification" and "Step 12 AC-3 smoke test" sessions (the credential-request
  gate, the live findings, and the two real unit-mismatch bugs — `marketCapitalization` in
  millions, `roeTTM`/`currentDividendYieldTTM` in percentage-points — the live call surfaced that
  no amount of secondary-source research had found).
- **Rule it implies**: extends **P-03** (escalate, never guess) to the credential layer
  specifically — an agent blocked by "I have no account for this external service" is a first-class
  blocker to surface via `AskUserQuestion`, not a reason to ship an unverified guess or silently
  narrow the acceptance criteria. When the user does supply a credential for one-time verification,
  treat it as strictly transient: used only for the specified calls, never written to a
  committed artifact, never echoed in a tool-call description or log line a human reviewer would
  see. This is also the fastest way to catch **unit/shape mismatches between data providers**
  (millions-vs-dollars, percentage-vs-fraction) that no amount of docs-reading finds — real API
  responses are the only reliable source for these, and they are exactly the class of bug a
  same-shape client swap is most likely to introduce silently.

### 2026-08-13 — 134-signal-source-reliability-weight — design
- **Pattern**: A 4-round design debate on a single, apparently-small proto+DB+3-service change
  surfaced three distinct, internally-consistent-but-wrong proposals in a row, each caught only
  because the adversary **re-traced the actual code/DB semantics** instead of accepting the
  proposer's own description of what it did: (1) a plain `double reliability_weight` field —
  proto3's zero-value default is indistinguishable from "explicitly set to 0," so a create form that
  doesn't set the field would silently ship every new row at weight `0.0` instead of the intended
  `1.0`; (2) the round-2 fix ("pass `None` so the DB `DEFAULT` applies") — verified against the real
  repository SQL and found wrong: Postgres does **not** fall through to a column's `DEFAULT` when a
  bound `NULL` parameter is supplied and the column is named in the statement, only when the column
  is omitted entirely — this crashes with `NotNullViolationError` on the common path, not an edge
  case; (3) "config key deprecated" — verified by grepping every consumer, not trusting the label:
  the config blob's only real reader (`ScreenSymbols`) was left untouched, so the fix was a
  description-text relabel while a second, silently-independent number stayed live — exactly the
  anti-pattern the requirement existed to prevent. All three read as complete, reasonable fixes in
  prose; none were, and each needed one more adversarial round specifically aimed at re-deriving the
  claim from the actual system rather than the proposal's self-report.
- **Evidence**: `docs/roadmap/features/134-signal-source-reliability-weight/design.md` § Rejected
  Alternatives (all three); `context.md` § sdd-design session — round-by-round defect log;
  `services/xstockstrat-ingest/app/repositories/signal_sources.py:94-154` (the explicit-column-list
  SQL that makes the `None`/`DEFAULT` bug real, not hypothetical).
- **Rule it implies**: extends **P-03**/**C-01** with a design-debate-specific corollary — when an
  adversary round's remit includes "verify this fix," the verification must trace the *actual*
  runtime/DB semantics the fix depends on (does `None` really fall through to `DEFAULT`? does the
  repointed consumer really stop being called anywhere?), not just check that the proposal's prose
  addresses the previous round's named objection. A proposal that reads as internally consistent and
  directly responsive to the last objection is exactly the shape a plausible-but-wrong fix takes —
  the same family as the 2026-07-27/2026-08-05 "demonstration is not a producer contract" entries,
  now specifically instantiated inside the design-debate loop itself, not just at spec/execute time.

### 2026-08-14 — strategy-user-ownership — design
- **Pattern**: derive a "which RPCs need X" set **mechanically** (grep every request message for the
  relevant field, cross-checked against the service's RPC list) instead of hand-curating it from
  memory/spec text. A hand-curated "8 RPCs" list in round 1 missed `EvaluateReadiness` (a real,
  reachable ownership leak); the mechanical re-derivation in round 2 caught it. The same principle
  caught a second gap the mechanical method itself couldn't reach (`ListStrategyDefinitions`, a list
  RPC with no per-strategy field to grep for) — the fix there was recognizing the method's own blind
  spot (list RPCs need a separate audit pass, not just a request-field grep) rather than trusting a
  clean grep result as proof of completeness.
- **Pattern**: before designing a multi-step rollout that depends on a "pause between step N and
  step N+1" (e.g. a two-migration split bracketing a manual operator action), verify the actual
  deploy/execute tooling has a primitive for that pause. This repo's `/sdd-execute` produces one
  integration PR per feature and `db-migrator` applies every pending migration in one deploy run —
  a design that assumed a pause point existed (round 2/3) was structurally infeasible and had to
  collapse to a single guarded migration (round 4) once verified against `scripts/db-migrate.sh`
  directly.
- **Evidence**: `docs/roadmap/features/133-strategy-user-ownership/design.md` § Chosen Approach
  (points 2-3) and § Rejected Alternatives; `docs/roadmap/features/133-strategy-user-ownership/
  context.md` Session 2026-08-14T06:00:00Z.
- **Rule it implies**: prefer a mechanically-reproducible audit over a hand-curated list wherever the
  codebase makes one possible, but treat the mechanical method's own structural blind spots (e.g. it
  only finds RPCs with a matching request field, not list/browse RPCs) as a named residual risk, not
  a closed question. Separately: a rollout plan that depends on inter-deploy timing must be checked
  against the actual deploy tooling before it's designed, not assumed compatible with "how migrations
  usually work."

### 2026-08-14 — user-metadata-management — reuse
- **Pattern**: When a Node.js backend service needs to read `x-user-id` from gRPC metadata for caller-scoped RPCs, replicate `xstockstrat-config`'s `authz.ts` pattern: a small module exporting `first(md, key)` + `userIdFrom(md)` with a runtime guard on `call.metadata?.get` (the first use of gRPC metadata in identity). Similarly, when a Next.js `/accounts` REST route needs to forward auth headers to a backend, extract a `restBackendHeaders(req)` shared helper rather than inlining the cookie→header plumbing per route — this also DRY-fixes existing routes (authorized-apps) in the same commit.
- **Evidence**: `services/xstockstrat-identity/src/grpc/authz.ts` (Step 4), `services/xstockstrat-ui/src/lib/restBackendHeaders.ts` (Step 7), design.md §R3 decisions.
- **Rule it implies**: when adding self-management RPCs to a backend service, prefer replicating an existing service's `authz.ts` module over inventing a new pattern; for REST routes, extract shared header helpers on first use rather than waiting for the third copy.

- **Superseding (not deleting) a config key** — when a value moves from a config key to a first-class proto/DB field, "genuine replace" beats leaving both live: retain the key, reword its registered description via a *new* migration (never edit the seed migration — F-01), repoint **every** reader onto the new source in the same PR (share one drain/read helper across all read paths), and fix the doc-drift the same PR. The key stays editable-but-inert; a future feature can drop it. (feature 134 — `analysis.signals.source_weights` → `ingest.SignalSource.reliability_weight`.)

- **A shared owner-scoped `resolve_universe(definition, watchlist, held, signals)` helper unifies the live loop, the opportunity compute, and the boot backfill** — when a feature generalizes "which symbols does this strategy cover" (allowlist → watchlist∪held∪signals, minus a deny list), put it in ONE pure NamedTuple-returning helper and have every consumer call it. It kept live/compute/backfill parity structural (not test-asserted), let the entry-only deny live in exactly one place (`universe` vs `deny_entry`), and let the backfill reuse the live loop's own best-effort drains instead of new plumbing. (feature 132 — `live_loop.resolve_universe`; the allowlist-as-override branch made it a drop-in for 131's allowlist-only `strategy_symbols` with no 131-test churn.)

### 2026-08-15 — shadcn-datatable-migration — design
- **Pattern**: A generic `onRowClick` prop on a shared table composite needs exactly one row-level
  guard, not per-cell `stopPropagation()` calls scattered across every interactive cell. The guard —
  `isInteractiveTarget(target)`, walking `.closest('a, button, [role="button"],
  [data-row-click-ignore]')` — must run in **both** the row's `onClick` and `onKeyDown` handlers, not
  just `onClick`: a keyboard user pressing Enter/Space on a nested `<button>` fires a `keydown` that
  bubbles to the row *before* the button's own synthesized click, so a click-only guard still
  double-fires on keyboard activation even when the button's own `onClick` already calls
  `e.stopPropagation()` (that only stops the click event's bubbling, not the keydown's). Typing the
  guard's parameter as a minimal duck-typed interface (`{ closest(selectors: string): Element | null
  }` instead of the full DOM `Element`/`EventTarget`) lets it — and a unit test asserting all its
  branches — run under a node-environment test config with zero new test dependency (no `jsdom`
  needed just to construct a fake DOM element).
- **Evidence**: `docs/roadmap/features/135-shadcn-datatable-migration/design.md` § Chosen Approach
  (Row-click interaction safety) and § Rejected Alternatives; `context.md` § sdd-design Phase 1,
  rounds 3-4 (the click-only guard was caught only on the second adversarial pass, by concretely
  walking through a real component's Enter-key path, not by reasoning about the mechanism
  abstractly).
- **Rule it implies**: any future shared table/list composite that adds a row-click affordance over
  cells that may contain native interactive elements must guard both `click` and `keydown` with the
  same interactive-target predicate — verify by concretely tracing at least one real
  keyboard-activation path through the actual DOM structure, not just reasoning about event bubbling
  in the abstract.

### 2026-08-14 — signal-time-decay — design
- **Pattern**: Any new `google.protobuf.Timestamp` field used in downstream arithmetic must carry a `HasField()` guard + neutral fallback against the zero-value at the consumer. When absent (proto zero-value = epoch 1970), computing an age from it produces ~55 years; a decay or weight multiplier based on that age underflows to 0.0 for every item — a platform-wide blackout, not per-item degradation. `HasField()` + `decay_multiplier = 1.0` (fresh/neutral) is the correct fallback.
- **Evidence**: `docs/roadmap/features/022-signal-time-decay/design.md` § Chosen Approach — finalized decision #2; context.md 2026-08-14T00:30:00Z round 2
- **Rule it implies**: Any new `google.protobuf.Timestamp` field used in cross-service arithmetic must carry a `HasField()` guard + neutral fallback against the proto zero-value at the consumer.

### 2026-08-14 — signal-time-decay — design
- **Pattern**: `ConfigWatcher.get_float` in `xstockstrat-analysis` uses `v.float_val or default` — a stored `0.0` is falsy in Python and silently returns the default. `get_float_present` (mirrors `get_int_present`) uses `HasField("float_val")` to safely read legitimate zeros. Every analysis config key where `0` is a meaningful operator-set value must use `get_float_present`, never `get_float`.
- **Evidence**: `services/xstockstrat-analysis/app/watcher.py:124-130` vs `:103-114`; `docs/roadmap/features/022-signal-time-decay/design.md` § Chosen Approach — Config; `docs/roadmap/features/022-signal-time-decay/recon.md` § Risks — Critical
- **Rule it implies**: `ANALYSIS` config keys where `0` is a meaningful operator-set value use `get_float_present`; never `get_float` for such keys. Propose as `ANALYSIS-WATCHER-1`.

### 2026-08-14 — signal-time-decay — perf
- **Pattern**: `_compute_opportunities`'s signals-merge section is a three-level nested loop (symbol → targets/strategies → signals). Per-signal work placed inside the `targets` loop runs once per (target × signal) — multiplied by the number of watchlist strategies a symbol is bound to. Decay computation, debug logging, and missing-field counting must be hoisted above the `targets` loop into a `sig_contribs` list.
- **Evidence**: `services/xstockstrat-analysis/app/servicer.py:2154-2168`; `docs/roadmap/features/022-signal-time-decay/design.md` § Chosen Approach — nested-loop finding; context.md 2026-08-14T00:30:00Z round 4
- **Rule it implies**: Any new per-signal logic added to `_compute_opportunities` §3 signals-merge must be placed above the `targets` loop, not inside it. Propose as `ANALYSIS-LOOP-1`.

### 2026-08-15 — signal-time-decay — ordering
- **Pattern**: Inter-feature dependency specs must split the behavioral contract (durable across landing-order rebases) from literal code anchors (volatile until sibling features land). Carry an explicit execute-time re-grep instruction in `## Step Dependencies` — the behavioral contract survives intact while literal symbols resolve to the real landed ones. Feature 022's D-1 rebase: behavioral contract survived; `weight_for` resolved to the real `source_weights.get()`.
- **Evidence**: `docs/roadmap/features/022-signal-time-decay/implementation-spec.md` § Step Dependencies — MERGE-ORDER / REBASE CONSTRAINT; context.md 2026-08-15 D-1
- **Rule it implies**: Inter-feature dependency specs must carry an execute-time re-grep instruction and split the behavioral contract from literal code citations.

### 2026-08-05 — position-sizing-engine — design
- **Pattern**: Authoritative-quantity generators (sole source of a computed value for an automated decision) must be fail-closed on missing/insufficient data; advisory-only (warn-log) checks running alongside them can remain fail-open without compromising safety. Mixing the two in the same request handler is valid but the asymmetry must be named explicitly in code (`// warn-only, non-blocking` vs `// fail-closed`) — the decisive test: would a "fail" here mean returning nothing (advisory) or fabricating a value the caller treats as authoritative?
- **Evidence**: `docs/roadmap/features/023-position-sizing-engine/design.md` § Rejected Alternatives ("Fail-open on missing portfolio/price/ATR data — rejected: `ComputePositionSize` is the sole source of quantity"); context.md 2026-08-05 sdd-design session
- **Rule it implies**: When a handler has both advisory and authoritative sub-checks, label each explicitly in code and test them independently — a future feature that changes one must not silently change the other.

### 2026-08-07 — stop-loss-bracket-orders — reuse
- **Pattern**: When only one or two `config.Watcher` booleans/floats make a method untestable in `xstockstrat-trading`, hoist the config-resolved value as an explicit call parameter (`s.cfgW.GetBool("key", default)` at the call site; the resolved value flows as a typed param). This is lighter-weight than the full interface-seam approach and three features in this codebase independently converged on it (100's `checkTradingStateForPlace`, 101's `computeStaleThreshold`, 023's `needSizing`, 030's `bracketOrdersEnabled`).
- **Evidence**: `docs/roadmap/features/030-stop-loss-bracket-orders/implementation-spec.md` Deviation Log Step 9/10; context.md 2026-08-07 execute session ("Three recurring instances of the same testability constraint")
- **Rule it implies**: When a single config read blocks unit-testing a function in `xstockstrat-trading`, prefer hoisting as a named parameter over introducing an interface — reserve the interface-seam approach for cases with multiple config reads or a richer dependency needing injection.

### 2026-08-06 — stop-loss-bracket-orders — design
- **Pattern**: IBKR Client Portal Web API uses linked-array bracket submission, not a client-settable `OCAGroup` string. Submit stop+take-profit together as a JSON array to `POST /iserver/account/{accountId}/orders`, each leg with `isSingleGroup: true`; child leg's `parentId` = parent's client-set `cOID`. The parent's `cOID` must be set explicitly — `ibkr.go`'s `SubmitOrder` did not send one prior to this feature. `OCAGroup` as a client-settable string field does not exist in IBKR's real Client Portal Web API.
- **Evidence**: `docs/roadmap/features/030-stop-loss-bracket-orders/implementation-spec.md` Deviation Log Step 7; context.md 2026-08-06 sdd-spec session ("Key finding — corrects a `design.md` assumption")
- **Rule it implies**: Any future feature touching IBKR bracket or OCA semantics must verify against IBKR's published Client Portal Web API reference (`isSingleGroup`/`parentId`/`cOID` array submission), not assume a field named `OCAGroup` exists.

### 2026-08-06 — stop-loss-bracket-orders — design
- **Pattern**: When a new per-account circuit-breaker (030's `broker_accounts.halted`) and an existing platform-wide gate (100's `platform.maintenance_mode`) coexist in the same gating chain, they are orthogonal: the per-account gate catches a single account's automated failure; the platform-wide gate is operator-driven and manual. Both must persist independently and gate `PlaceOrder`/`ReplaceOrder` in sequence. A future feature must not attempt to unify them.
- **Evidence**: `docs/roadmap/features/030-stop-loss-bracket-orders/design.md` § "Coexistence with feature 100"; context.md 2026-08-06 design session (round 5 final approval)
- **Rule it implies**: Feature 100's `/sdd-design` must record 030's `broker_accounts.halted` as prior art and not reinvent a per-account auto-halt via 100's own schema.

### 2026-08-02 — position-and-order-detail-pages — design
- **Pattern**: When a single-record RPC exists in proto but is not wired through the BFF, add it as an additive BFF handler rather than filtering the equivalent list RPC client-side. Avoids paging edge cases and keeps C-10(b) parity honest (both surfaces read the same authoritative RPC).
- **Evidence**: `docs/roadmap/features/096-position-and-order-detail-pages/design.md` § Rejected Alternatives; `docs/roadmap/features/096-position-and-order-detail-pages/recon.md:63-65`; implementation-spec.md Step 2
- **Rule it implies**: New per-entity pages requiring a single-record RPC must wire through an additive BFF handler, not client-side filtering of the list RPC.

### 2026-08-02 — position-and-order-detail-pages — design
- **Pattern**: A Sheet (quick peek) and a full page serve distinct interaction goals for the same entity and can coexist: Sheet for fast in-list scan, page for bookmarkable deep view. Keep existing Sheets as quick peeks when adding a full page; add an "Open full view →" link rather than removing the Sheet.
- **Evidence**: `docs/roadmap/features/096-position-and-order-detail-pages/design.md` § Open Risks and § Rejected Alternatives
- **Rule it implies**: Adding a full detail page for an entity does not require removing the existing Sheet; both serve distinct interaction patterns and can coexist.

### 2026-08-02 — position-and-order-detail-pages — reuse
- **Pattern**: Second-consumer rule — extract local page helpers to `lib/` the moment a second page needs them, not after.
- **Evidence**: `docs/roadmap/features/096-position-and-order-detail-pages/recon.md` § Patterns to REUSE; implementation-spec.md Step 1
- **Rule it implies**: Extract shared page helpers to `lib/` on the second consumer, not after.

### 2026-08-07 — account-trading-halt-and-kill-switch — reuse
- **Pattern**: When `config.Watcher` has no exported snapshot setter, its zero-value's `GetString`/`GetBool` always returns the `def` argument (nil-map read returns Go zero value). Test live-config-gated logic by testing pure state-parsing helpers independently, then prove fail-closed wiring via the zero-value watcher's `GetString` default (a `&config.Watcher{}` struct literal suffices).
- **Evidence**: `services/xstockstrat-trading/internal/config/config.go:142-150`; context.md 2026-08-07 execute Step 8; `services/xstockstrat-trading/internal/service/trading_state_gate_test.go`
- **Rule it implies**: In `xstockstrat-trading`, test config-gated logic by extracting pure state-parsing helpers and testing them directly; the zero-value `&config.Watcher{}` proves fail-closed wiring.

### 2026-08-07 — account-trading-halt-and-kill-switch — design
- **Pattern**: Config keys that carry safety-critical halt states should be seeded with per-`trading_mode` rows (independent paper/live), not a single `trading_mode='all'` row — halting live trading should not freeze paper testing during an incident.
- **Evidence**: `services/xstockstrat-config/migrations/002_config_environment.up.sql:65-66`; `services/xstockstrat-config/migrations/011_platform_trading_state.up.sql`; context.md 2026-08-05 sdd-review round 1
- **Rule it implies**: Safety-critical halt config keys must seed per-`trading_mode` rows; never a single `trading_mode='all'` row.

### 2026-08-06 — account-trading-halt-and-kill-switch — reuse
- **Pattern**: Before designing a new cross-service audit dependency for config mutations, check the existing `config.config_audit` table written by `010_config_audit_insert_trigger.up.sql` — it already captures every `SetConfig` write with actor, reason, and timestamp synchronously in the same DB transaction.
- **Evidence**: `services/xstockstrat-config/migrations/001_config_tables.up.sql:26-51`; `services/xstockstrat-config/migrations/010_config_audit_insert_trigger.up.sql`; context.md 2026-08-06 round 2
- **Rule it implies**: Config-mutation audit must route to the existing `config.config_audit` table; check it before designing any new cross-service audit dependency.

### 2026-08-06 — exactly-once-order-intent — design
- **Pattern**: `INSERT ... ON CONFLICT (intent_id) DO NOTHING RETURNING *` + staleness-gated optimistic CAS (`UPDATE ... WHERE state=$pending AND updated_at < $threshold RETURNING`) gives correct insert-or-return-existing idempotency at any instance count. Under READ COMMITTED isolation, `EvalPlanQual` means a second concurrent `UPDATE` sees 0 rows without an application mutex. Every `order_intents` operation must remain a single autocommit statement — holding a connection across a synchronous broker HTTP call against a 2-connection pool cap starves all other RPC handlers.
- **Evidence**: `services/xstockstrat-trading/internal/repository/order_intent_repo.go` (`insertIntentSQL`, `reclaimOrphanIntentSQL`, `finalizeIntentSQL`); `docs/roadmap/features/101-exactly-once-order-intent/design.md` § Concurrency — pure DB-only; context.md 2026-08-06 sdd-design round 2
- **Rule it implies**: When a service needs at-most-once semantics for an external side-effect call, prefer a DB-constraint-based insert-or-return-existing over any process-local mutex — the mutex's "single instance" premise is false during a rolling redeploy.

### 2026-08-07 — exactly-once-order-intent — ordering
- **Pattern**: When two features have a `merge-order.md` same-function-overlap dependency, branch feature/B off the unmerged feature/A branch. The integration PR for B targets A's branch; A's code is present via the stack, resolving the manual-merge risk without waiting for A to merge. Step line-numbers must be re-verified against the post-stack function body, not the spec's citations, before each step.
- **Evidence**: context.md 2026-08-07 sdd-execute — "stacked-branch PR strategy" directive; feature.md Status History ("PR #880 targeting `feature/account-trading-halt-and-kill-switch`"); `docs/roadmap/features/merge-order.md` (101 blocked on 100, same-function overlap)
- **Rule it implies**: A `merge-order.md` same-function overlap entry is a trigger for a stacked-branch strategy (feature/B off feature/A), not for blocking execute until A merges.

### 2026-08-07 — exactly-once-order-intent — design
- **Pattern**: When a config-gated computation includes a floor clamp and `config.Watcher` has no exported snapshot setter for tests, factor the pure math into a zero-dependency function (`computeStaleThreshold(floorMs, multiplier)`) and test the clamp/no-clamp cases against it directly. The config-aware wrapper is tested only for "uses the live config defaults correctly." Repeating pattern in `xstockstrat-trading` (features 100 and 101 both).
- **Evidence**: `services/xstockstrat-trading/internal/service/order_intent.go` (`computeStaleThreshold`); context.md 2026-08-07 Step 9+10 deviation note; `docs/roadmap/features/101-exactly-once-order-intent/design.md` § Sweep
- **Rule it implies**: In `xstockstrat-trading`, any new config-gated computation with clamping/floor logic should use the pure-function extraction pattern immediately rather than discovering the `config.Watcher` test limitation at the TDD step.

### 2026-08-06 — exactly-once-order-intent — design
- **Pattern**: When a service's repo layer has zero test files and no DB-mocking library, route behavioral proof of a complex DB idiom through a pure classifier function (`classifyIntentLookup`) with zero DB dependency. The pure function covers all branching logic with full unit tests; the integration script covers real SQL execution. Avoids introducing a DB-mocking library the service does not otherwise use.
- **Evidence**: `services/xstockstrat-trading/internal/service/order_intent.go` (`classifyIntentLookup`); `services/xstockstrat-trading/internal/service/order_intent_test.go`; context.md 2026-08-06 sdd-spec ("zero *_test.go in internal/repository")
- **Rule it implies**: Before routing behavioral proof through a repository unit test in a Go service, grep `internal/repository` for `*_test.go`; if none exist, prefer the pure-function + integration-script proof pattern.

### 2026-08-04 — broker-state-reconciliation — ordering
- **Pattern**: When an initial feasibility check finds a feature depends on a nonexistent automated path, try a lightweight rescoped version (reusing existing clients/infra, no new service) before demoting outright — the cheap version of a safety control can be worth building now even when the expensive version should wait.
- **Evidence**: context.md 2026-08-04T02:00:00Z ("Re-scope before demoting, not just demote"); feature.md Status History (demoted then revived in same session)
- **Rule it implies**: At the demotion gate, always ask "is there a version ≤1 service / no new DB table that is still genuinely useful?" before writing `demoted/canceled`.

### 2026-08-07 — broker-state-reconciliation — ordering
- **Pattern**: In a 5-feature stacked-branch squash-merge chain, after each upstream squash lands on `main-dev`, downstream feature PRs require manual retarget + `git merge origin/main-dev` (not rebase) — rebase rewrites already-integrated content as new commits because the squash creates a synthetic commit with no ancestry to the pre-squash history. Conflicts in shared files resolved by "ours" (verified byte-identical to pre-merge state).
- **Evidence**: context.md 2026-08-07 post-code deviation bullet (stacked chain 100→101→023→030→102, PRs #879→#883)
- **Rule it implies**: For cross-feature stacked chains larger than 2, use `git merge --no-edit origin/main-dev` with "ours" for shared-file conflicts at each retarget step — not `git rebase`.

### 2026-08-07 — fix-mcp-target-user-authz — design
- **Pattern**: When removing a caller-suppliable identity/routing parameter from an API surface, replace it with a **required parameter with no default** (not a flipped default). Fails loudly at schema level, avoids silently re-shipping old default behavior, avoids silent narrowing.
- **Evidence**: `docs/roadmap/features/111-fix-mcp-target-user-authz/design.md` § Rejected Alternatives; context.md 2026-08-07 /sdd-design round 2
- **Rule it implies**: When removing a caller-suppliable identity param, use a required parameter with no default — not a flipped default value.

### 2026-08-07 — fix-mcp-target-user-authz — design
- **Pattern**: Shared claims-primitive helpers should be thin single-purpose wrappers, not a combined tuple return. Deciding test: do any callers actually need both values from a single call? If not, the tuple optimizes for coupling that does not exist.
- **Evidence**: `docs/roadmap/features/111-fix-mcp-target-user-authz/design.md` § Chosen Approach #1; § Rejected Alternatives (merge-into-tuple rejected)
- **Rule it implies**: Design shared auth helper primitives as thin single-purpose wrappers; merge into a tuple only if multiple callers demonstrably need both values in one call.

### 2026-08-07 — fix-mcp-target-user-authz — reuse
- **Pattern**: Test shared security primitives directly (one test class for the helper), not only transitively through one consumer. This covers all N consumers' raise path without touching unrelated test files.
- **Evidence**: `docs/roadmap/features/111-fix-mcp-target-user-authz/implementation-spec.md` Step 2 (TestCallerIdentityHelpers)
- **Rule it implies**: New shared auth primitives get their own test class testing all raise paths directly.

### 2026-08-07 — ingest-signal-dedup — design
- **Pattern**: Sentinel-exception rollback for asyncpg transactions — raise a private sentinel inside `async with conn.transaction():`, catch it before the generic `except Exception` to guarantee rollback. Pin with mock-call-count assertion, not a live-DB row count (when a service has no DB fixtures).
- **Evidence**: `docs/roadmap/features/111-ingest-signal-dedup/design.md:277-312`; context.md 2026-08-07 sdd-design round 2 synthesis
- **Rule it implies**: asyncpg transaction rollback-on-condition must use a private sentinel exception caught before the generic `except Exception` — not a conditional `ROLLBACK` or return-without-commit.

### 2026-08-07 — ingest-signal-dedup — reuse
- **Pattern**: Async-context-manager mock for `self._db.acquire()` / `conn.transaction()` — house in `tests/_helpers.py` when a service introduces its first explicit transaction so all test classes share the construct.
- **Evidence**: `docs/roadmap/features/111-ingest-signal-dedup/design.md:303-318`; context.md:107-115; implementation-spec.md:363-366
- **Rule it implies**: When a Python service introduces its first asyncpg transaction, place the mock async-context-manager helper in `tests/_helpers.py` immediately — not per-class.

### 2026-08-07 — watchlist-screen-improvements — design
- **Pattern**: For a detail component with multiple local state variables, apply `key={itemId}` to the whole component to reset all state on a switch, then verify remount is cheap by checking the app's actual `staleTime`. A `useEffect`-based reset produces a one-paint stale-frame flicker; per-piece keyed subcomponents reproduce the same leak for every new state variable added. Deciding test: if queries cache long enough that a switch within the stale window costs zero refetches, keying the whole component is free and closes the entire local-state leak class.
- **Evidence**: context.md 2026-08-07T00:20:00Z rounds R1-R5; `docs/roadmap/features/112-watchlist-screen-improvements/design.md` §4; `services/xstockstrat-ui/src/lib/queryClient.ts:14`
- **Rule it implies**: Key the whole detail component and verify cheapness via staleTime; do not key subcomponents piecemeal.

### 2026-08-07 — watchlist-screen-improvements — design
- **Pattern**: A `key`-remounted detail component discards its own `writeInFlight` boolean on switch-away. Close the residual cross-instance race with a two-layer guard: (1) local `writeInFlight` boolean for intra-pane races; (2) shared `mutationKey` on relevant mutation hooks + `useIsMutating` at the ancestor that owns the switch control, additionally gated on `isFetching` because `invalidateQueries` in `onSuccess` is not awaited and a mutation can report "done" before its refetch settles.
- **Evidence**: context.md 2026-08-07T00:20:00Z R5-R6; `docs/roadmap/features/112-watchlist-screen-improvements/design.md` §5; `services/xstockstrat-ui/src/hooks/useInvalidatingMutation.ts`
- **Rule it implies**: A key-remounted component requires a two-layer concurrency guard: local `writeInFlight` + ancestor `useIsMutating` || `isFetching`.

### 2026-08-16 — fix-config-ui-env — design
- **Pattern**: When gating a config write to only the native deployment environment, enforce at both (1) the BFF layer (the single choke point all browser writes flow through) and (2) the UI presentation layer (badge + disabled form). BFF-only leaves the UI misleading; UI-only leaves every direct-URL/stale-tab/bookmark access path wide open. The decisive test: identify the single choke point all writes pass through and put the enforcement there, then add UI gating as a clear signal to the user.
- **Evidence**: `docs/roadmap/features/115-fix-config-ui-env/context.md` sdd-design round 1 (switcher-only rejected), round 2 (BFF guard); `services/xstockstrat-ui/src/lib/configUiBff.ts` (setConfig guard); `services/xstockstrat-ui/src/app/config-ui/page.tsx` (EnvModeSwitcher gating)
- **Rule it implies**: Deployment-context writes must be enforced at the BFF-layer choke point; UI gating is complementary, never a substitute.

### 2026-08-16 — fix-config-ui-env — design
- **Pattern**: Use `Code.FailedPrecondition` (→ HTTP 400) for a "wrong deployment configuration" error, not `Code.PermissionDenied` (→ HTTP 403). Topology mismatch is not an authorization failure — the caller has full credentials but has invoked the operation from the wrong deployment. PermissionDenied implies the caller needs different credentials; FailedPrecondition implies the system state must change first.
- **Evidence**: `docs/roadmap/features/115-fix-config-ui-env/context.md` sdd-design round 2 (PermissionDenied rejected by adversary); `docs/roadmap/features/115-fix-config-ui-env/design.md` §Rejected Alternatives
- **Rule it implies**: Map topology-mismatch errors to `Code.FailedPrecondition`, not `Code.PermissionDenied`; reserve PermissionDenied for missing auth scope.

### 2026-08-16 — fix-config-ui-env — design
- **Pattern**: When a Next.js page needs a server-only env var (not `NEXT_PUBLIC_*`) to gate UI behavior, wrap the Client Component in a thin Server Component that reads the env var at request time and passes the computed boolean as a plain prop. Avoids exposing the variable to the client bundle and eliminates the network round-trip a `getServerSideProps`-style API route would introduce.
- **Evidence**: `docs/roadmap/features/115-fix-config-ui-env/context.md` Steps 7-8 (NamespaceEditor.tsx Server/Client split); `services/xstockstrat-ui/src/app/config-ui/[namespace]/page.tsx` (thin Server Component wrapper) and `NamespaceEditor.tsx` (Client Component child receiving `isNativeEnv` prop)
- **Rule it implies**: To gate Client Component behavior on a server-only env var, use a Server Component wrapper that passes the resolved boolean as a prop — never read `process.env.NON_PUBLIC_VAR` inside a Client Component.

### 2026-08-16 — exit-cooldown — design
- **Pattern**: A state-replay fold that reconstructs cooldown anchors (e.g., `_last_entry_at`) from historical bars must start from a **hydrated** initial state drawn from the DB (last known anchors), not from blank identity. Starting from identity silently discards all currently-active cooldowns and treats the first qualifying bar as the anchor — incorrect for positions open before the replay window. The deciding test: does the fold reset or reconstruct? If reconstruct, the identity initial state is wrong.
- **Evidence**: `docs/roadmap/features/116-exit-cooldown/context.md` sdd-design session rounds 3-4 (async-backfill race closure); `services/xstockstrat-analysis/app/engine/live_loop.py` (`_replay_state` fold, `hydrate_cooldowns`); `docs/roadmap/features/116-exit-cooldown/design.md` §Chosen Approach (fold design, skip-until-known guard)
- **Rule it implies**: When designing a state-replay fold that reconstructs prior transitions, seed the fold with the last DB-persisted state, not a blank initial value — folding from identity silently discards active states.

### 2026-08-16 — screener-fundamental-metric-selector — design
- **Pattern**: When a catalog item's default is load-bearing in runtime behavior (the backend validates against it; an unexpected value causes silent validation errors), extract it as a named constant (`DEFAULT_FUNDAMENTAL_METRIC = 'pe_ratio'`) rather than deriving it from array position (`FUNDAMENTAL_METRICS[0].name`). Position-derived defaults break silently if the array is reordered; named constants break loudly in code search. Use array position only when the array's order is genuinely incidental.
- **Evidence**: `docs/roadmap/features/117-screener-fundamental-metric-selector/context.md` sdd-design session (adversary objection 2: "FR-3's correctness is load-bearing on the default staying `pe_ratio`"); `services/xstockstrat-ui/src/lib/strategyCatalog.ts` (`DEFAULT_FUNDAMENTAL_METRIC`)
- **Rule it implies**: Use a named constant for any default that is a business requirement, not a convenience; use array-position derivation only when order is incidental.

### 2026-08-16 — screener-fundamental-metric-selector — design
- **Pattern**: When a UI catalog (`strategyCatalog.ts`) and a backend validator (`screener.py`'s `_FUNDAMENTAL_FIELDS`) share an enumerated value set, extend the existing "keep in sync" doc comment on the catalog to name the backend file. The comment already existed for the Technical indicator catalog — extending it to include a second backend source costs nothing and prevents silent drift when the backend adds a new fundamental metric name.
- **Evidence**: `docs/roadmap/features/117-screener-fundamental-metric-selector/context.md` sdd-review session (FR-5 doc-comment note); `services/xstockstrat-ui/src/lib/strategyCatalog.ts` (`FUNDAMENTAL_METRICS` "keep in sync" comment)
- **Rule it implies**: Every UI catalog that mirrors a backend enum or constant set must carry a "keep in sync with <path>" doc comment naming each backend source — add it when creating the catalog, not retroactively when drift is detected.

### 2026-08-16 — screener-fundamental-metric-selector — reuse
- **Pattern**: In an e2e test for a form with multiple similar rows (e.g., Screener criteria rows), scope selectors to the row's `data-testid` wrapper rather than using `nth()` index or a plain `getByLabel`/`getByRole` call. `nth()` breaks when rows are reordered; unscoped `getByRole('option', ...)` inside a `Select` can match across multiple open `Select` portals.
- **Evidence**: `docs/roadmap/features/117-screener-fundamental-metric-selector/context.md` sdd-design session (adversary objection 4: "`aria-label='metric'` collision risk across mixed-kind multi-criteria rows"); `services/xstockstrat-ui/e2e/insights/screener.spec.ts` (row-wrapper scoping)
- **Rule it implies**: In Screener (and similar multi-row) e2e tests, always scope Radix Select assertions to the criterion row's `data-testid` wrapper, never use bare `getByLabel` or `nth()`.

### 2026-08-16 — shadcn-migration-low-confidence — design
- **Pattern**: In zod v4, `.and()` is deprecated for composing object schemas; use `.merge()` instead. `.merge()` performs a true object merge, preserving all field definitions from both schemas with the right-hand schema taking precedence for shared keys. Using the deprecated `.and()` produces a runtime warning and may break in a future zod release.
- **Evidence**: `docs/roadmap/features/122-shadcn-migration-low-confidence/context.md` sdd-execute steps; `services/xstockstrat-ui/src/components/insights/account-management/AddAccountForm.tsx` (credentialSchema `.merge()` call)
- **Rule it implies**: In zod v4+, use `.merge()` not `.and()` for object schema composition — `.and()` is deprecated and will fail in a future version.

### 2026-08-16 — shadcn-migration-low-confidence — design
- **Pattern**: When a form's validation schema depends on a runtime value that changes (e.g., broker type selection), store the current schema in a React ref and pass a resolver to `useForm` that reads from the ref on each validation call. This avoids resetting the entire form (losing field values) when the schema changes — the ref update is synchronous, so the next validation call sees the new schema without a remount.
- **Evidence**: `docs/roadmap/features/122-shadcn-migration-low-confidence/context.md` sdd-execute steps (ref-based lazy resolver for `AddAccountForm`); `services/xstockstrat-ui/src/components/insights/account-management/AddAccountForm.tsx`
- **Rule it implies**: For forms whose validation schema depends on a changing runtime value, use a ref-based lazy resolver rather than recreating `useForm` or resetting on schema change — this pattern applies to `AddAccountForm` only (where broker type drives schema shape), not to forms with a fixed schema like `EditCredentialsForm`.

### 2026-08-16 — shadcn-migration-low-confidence — reuse
- **Pattern**: When testing form cleanup on dialog close, assert that the form element is removed from the DOM (`not.toBeVisible()` / `not.toBeInTheDocument()`), not that its inputs are empty. An unmounted form cannot have stale values — checking for empty inputs is a weaker assertion that would pass even if the form remounts with stale state.
- **Evidence**: `docs/roadmap/features/122-shadcn-migration-low-confidence/context.md` sdd-design Round 1 (adversary objection b: `EditCredentialsForm` zero e2e parity coverage rationale); `services/xstockstrat-ui/e2e/trader/account-selector.spec.ts:63-92`
- **Rule it implies**: In dialog/form e2e tests, assert removal from the DOM to test cleanup; asserting that inputs are empty is a weaker check that would pass even on a remount with stale state.

### 2026-08-16 — shadcn-migration-low-confidence — ordering
- **Pattern**: After running `npx shadcn add <component>`, audit the diff for collateral installs: shadcn's CLI may add peer primitives (e.g., `label.tsx` alongside `form.tsx`) or update `package.json` with new dependencies (e.g., `react-hook-form`, `@hookform/resolvers`, `zod`). Each collateral addition is a dependency the team must own; verify it is justified by the feature's actual call sites before committing.
- **Evidence**: `docs/roadmap/features/122-shadcn-migration-low-confidence/context.md` sdd-design Rounds 1-2 (react-hook-form/zod dependency sweep; decision to decline `ui/form.tsx` in favor of `ui/field.tsx` to avoid a 2-call-site dependency)
- **Rule it implies**: Treat `npx shadcn add` as a tentative installation; always review and trim collateral installs that the feature's actual call sites don't need before committing the result.

### 2026-08-16 — symbol-page-section-nav — design

- **Pattern**: For same-page section navigation over a long stack of cards, a sticky **anchor-nav**
  (shadcn `ToggleGroup type="single"` + native `scrollIntoView` + an `IntersectionObserver` scroll-spy,
  all sections left mounted) beats `Tabs`/`Accordion` when a large e2e suite already asserts multiple
  sections visible on one `page.goto`: nothing unmounts, so those specs stay green, in-flight
  polls/mutations survive (no FR-7 fetch-lifecycle work), and `?strategy=`-style URL seeds read on mount
  keep working. `ToggleGroupItem` renders a `<button>` (not `role="tab"`), sidestepping the 2026-08-09
  getByRole-substring trap. Two must-dos: put the sticky `top` offset **and** the section `scroll-mt` in
  ONE co-located constants module keyed to the real header height (`PlatformHeader` is `sticky top-0 z-40`
  ~85px/49px responsive), and give the nav an `aria-label` with **no "section" substring** (the header's
  Row-2 nav is `aria-label="Section"`; Playwright name-match is case-insensitive substring).
- **Evidence**: `docs/roadmap/features/139-symbol-page-section-nav/design.md` (2-round debate);
  `services/xstockstrat-ui/src/components/ui/toggle-group.tsx:66`; `PlatformHeader.tsx:205-207,346,348`.
- **Rule it implies**: reach for all-mounted anchor-nav (not Tabs) when hiding sections would break
  existing "multiple sections visible" e2e or drop live queries; always co-locate sticky-offset +
  scroll-margin constants and pick a collision-free nav `aria-label`.

### 2026-08-18 — 145-symbol-page-panel-refinements — design
- **Insight**: When a UI value has a precedence chain of sources (URL query → server-derived binding →
  user pick, default empty), model it as a PURE DERIVATION `effective = picked ?? url ?? bound ?? ''`
  with the user's pick as the only React state — not `useState(seed)` + a `watchlistsLoading`-gated
  one-shot effect + a `seededRef` guard. The effect approach flashes a wrong state (panels not gated on
  the async source paint the empty/"no strategy" branch, then flip when the effect fires) and needs a
  second ref to tell "empty by default" from "user cleared". Derivation recomputes for free when the
  async source resolves — race-free, flash-free, less code. The proposer's own "the seededRef guard is
  load-bearing" was the smell.
- **Evidence**: `docs/roadmap/features/145-symbol-page-panel-refinements/design.md` § "derived, not
  seeded"; contrast with the rejected effect-based seed.
- **Rule it implies**: a precedence chain of read-only sources feeding one user-overridable selection is
  a derivation, not synchronized state; the only state is the override, defaulted `undefined`.

### 2026-08-18 — 146-unify-symbol-chart-libraries — design
- **Insight**: To make two stacked charts share a time axis so a vertical at bar D lines up across all
  of them (a hard "lines up" AC), put them on the SAME rendering engine driven by the SAME time array —
  do not sync two different engines (e.g. lightweight-charts + recharts). Cross-engine tick algorithms
  never align by construction (each maps time→x by its own rule), so the best you get is a tolerance.
  Same-engine collapses the residual to a single bounded variable (per-instance price-scale/left-edge
  width). On lightweight-charts specifically: native multi-pane (one chart, one time scale, one native
  crosshair → true construction guarantee + shared tooltip for free) is a **v5** feature; on **v4** you
  must run N synced chart instances (`subscribeVisibleLogicalRangeChange`) with a PINNED shared
  price-scale width (`minimumWidth` is a floor, not a pin) plus an `isApplying` re-entrancy guard and
  disposal-safe deregistration on teardown — a whole bug class the v5 upgrade removes. Canvas fills
  aren't DOM-inspectable, so the "all colors are theme tokens" AC must be proven by a pure unit-tested
  token→rgb resolver (oklch tokens need a probe-element `getComputedStyle().color` round-trip), and
  "all series drawn" needs a `setData`-invoked-N-times/snapshot seam, not a component-authored
  `data-series-count` attribute (that proves the prop, not the render).
- **Evidence**: `docs/roadmap/features/146-unify-symbol-chart-libraries/design.md` (2-round debate; fork
  (a) v5 chosen at the live human gate); `recon.md` (v4.2.0 has no pane API; `useCandlestickChart.ts:32-34`
  flags the v5 `addSeries` rename).
- **Rule it implies**: for a "charts share one aligned time axis" requirement, choose one engine and
  prefer its native multi-pane; if the pinned version lacks panes, budget for the synced-instances bug
  class (pinned width + re-entrancy + disposal guards) or the major-version upgrade — and verify canvas
  correctness (tokens, drawn-series, monotonic time) off the DOM.

### 2026-08-19 — screener-data-readiness-polling — design
- **Pattern**: Playwright `page.clock.install()/fastForward()` virtualizes only the page's own timers; it does NOT control the real-Node-time resolution of a `page.route` mock handler. A poll/interval test that both fast-forwards virtual time AND relies on a delayed mock response must interleave real `page.waitForTimeout()` waits between `fastForward()` calls, or attempt-count assertions undercount by one.
- **Evidence**: `docs/roadmap/features/118-screener-data-readiness-polling/context.md` § Archive Synthesis; `services/xstockstrat-ui/e2e/insights/screener.spec.ts` cap-exhaustion tests.
- **Rule it implies**: when using `page.clock` to advance a `refetchInterval`/`setInterval` loop whose responses are `page.route`-delayed, add a real wait per iteration so each delayed response resolves before the next virtual jump (test-craft; not binding).

### 2026-08-19 — shadcn-ui-migration — ordering
- **Pattern**: a single vendored-preset regeneration (`shadcn apply --preset`) breaks the whole-repo build in one atomic pass across multiple unrelated primitives (combobox compound API + button/badge cva variant keys), so a whole-repo `pnpm build` is useless as intermediate verification. Sequence the API rewrite immediately after the apply, gate every intermediate step with scoped `grep`/`tsc --noEmit`, and defer the first expected-passing full build to the last reconciling step.
- **Evidence**: `docs/roadmap/features/119-shadcn-ui-migration/context.md` § Archive Synthesis (sdd-spec Sequencing correction).
- **Rule it implies**: when a codegen/vendor step regenerates many files at once, plan step-scoped verification and one deferred full-build checkpoint — never assume a full build can validate an intermediate step.

### 2026-08-19 — shadcn-ui-migration — design
- **Pattern**: when adopting a vendored theme preset under a "full adoption, no hybrid" user decision, do NOT re-impose the old brand's color choices even at call sites where the pre-migration code carried them — re-adding them recreates exactly the hybrid the decision rejected. Re-apply only functional affordances the preset genuinely lacks, and guard them with a mechanical regression test (a Vitest variants assertion), never an attribution comment — a comment does not survive `--overwrite` (the shipped `CardTitle` `<h3>` override is a live example of an UNguarded such fix).
- **Evidence**: `docs/roadmap/features/119-shadcn-ui-migration/context.md` § Archive Synthesis (TableRow non-application; unguarded CardTitle override).
- **Rule it implies**: distinguish brand-value customizations (drop) from functional customizations (re-apply + test-guard) when regenerating from a vendored source.

### 2026-08-19 — shadcn-migration-high-confidence — ordering
- **Pattern**: for a multi-primitive vendored-component migration, interleave each primitive-add with its lowest-risk consumer wire in the same tier (and split every confirmed e2e-risk site into a mandatory red-then-green two-step), rather than batching all primitive-adds first — an integration-fit mismatch then surfaces while that primitive's step is open, not as a late F-09 patch.
- **Evidence**: `docs/roadmap/features/120-shadcn-migration-high-confidence/context.md` § Archive Synthesis.
- **Rule it implies**: prefer add-plus-first-wire interleaving over batch-all-primitives-first when migrating N shared UI primitives at once (reinforces F-09).

### 2026-08-19 — shadcn-migration-high-confidence — design
- **Pattern**: migrating a hand-rolled control to a Radix-backed primitive silently changes its rendered ARIA role, breaking `getByRole` locators: `Tabs.Trigger`→`role="tab"`; single-type `ToggleGroupItem`/Root→`role="radio"`/`"radiogroup"` with `aria-checked` (Radix voids `aria-pressed` for single-type); `Alert` root carries `role="alert"` but `AlertDescription` alone does not.
- **Evidence**: `docs/roadmap/features/120-shadcn-migration-high-confidence/context.md` § Archive Synthesis (confirmed against `@radix-ui/react-toggle-group` source).
- **Rule it implies**: before wiring a Radix primitive over a control an e2e spec targets by role, verify the primitive's actual rendered role and update every `getByRole` locator in the same step.

### 2026-08-19 — shadcn-table-actions-responsive — ordering
- **Pattern**: when grounding a feature's scope against a sibling feature, verify against the current working tree, not the sibling's PR "Merged" badge or its spec text — a stacked-branch PR can read "Merged" on GitHub while its code never reached `main-dev`. Re-merge and re-verify each shared site before locking scope.
- **Evidence**: `docs/roadmap/features/124-shadcn-table-actions-responsive/context.md` § Archive Synthesis (siblings 121/122/123; corrective PR #917).
- **Rule it implies**: `/sdd-design` recon of any cross-feature overlap must ground on `git show origin/main-dev` working-tree reads, treating sibling `feature.md` status (`code-completed` ≠ landed) and the GitHub merge badge as untrusted.

### 2026-08-19 — user-metadata-management — design
- **Pattern**: new self-management RPCs on a leaf auth service (identity) should derive the caller from the propagated `x-user-id` gRPC metadata (C-03), never from a request-body `userId` — the body variant is an IDOR surface. Replicate config's minimal `first`/`userIdFrom` accessor into a small `authz.ts`, and keep a runtime guard (`if (!call.metadata?.get)`) since it may be the service's first `call.metadata` use.
- **Evidence**: `services/xstockstrat-identity/src/grpc/authz.ts`; `docs/roadmap/features/130-user-metadata-management/context.md` § Archive Synthesis.
- **Rule it implies**: self-scoped RPCs identify the caller from propagated auth metadata, not request fields (ties into C-03).

### 2026-08-19 — user-metadata-management — reuse
- **Pattern**: the agent's `[*_metadata(), ("x-user-id", user_id)]` metadata-spread mirrors the existing `x-access-scope` call sites; self-only tools forward only `x-user-id` (no `x-access-scope`, which is reserved for admin-gated tools).
- **Evidence**: `services/xstockstrat-agent/app/client.py`; `docs/roadmap/features/130-user-metadata-management/context.md` § Archive Synthesis.
- **Rule it implies**: self-only agent tools forward `x-user-id` only; `x-access-scope` stays exclusive to admin management tools.

### 2026-08-19 — live-strategy-opportunity-attribution — design
- **Pattern**: when a duplicated fragment is a one-line SQL predicate and one consumer is a tested production loop, extract a shared constant (imported into both inline queries) rather than a shared repo method — single-source-of-truth for the WHERE clause without the blast radius of a shared call site or the emptiness of a re-declared-string parity test.
- **Evidence**: `services/xstockstrat-analysis` `LIVE_ENABLED_PREDICATE_SQL`; `docs/roadmap/features/131-live-strategy-opportunity-attribution/context.md` § Archive Synthesis.
- **Rule it implies**: DRY resolution = single textual source, not necessarily a shared call site; prefer a constant when the shared call site's blast radius is disproportionate (candidate note under C-10(b)).

### 2026-08-19 — live-strategy-opportunity-attribution — ordering
- **Pattern**: for a "top-N then filter for newness" selection reused at two call sites, cap-first-then-filter is the only order that provably bounds a per-key total; exclude-before-cap silently re-opens the ranking window past the cap. Prove composition, don't assume it.
- **Evidence**: `docs/roadmap/features/131-live-strategy-opportunity-attribution/context.md` § Archive Synthesis (`_capped_live` proof).
- **Rule it implies**: a cap-then-filter helper's argument order is load-bearing; document/test it wherever the helper is called with a pre-existing exclude set.

### 2026-08-19 — strategy-symbol-denylist — design
- **Pattern**: to add a proto scalar to a persisted message whose table has fixed INSERT/SELECT column lists, carry it inside an existing JSONB column via a marker (e.g. `Opportunity.muted` ← a `"denied"` entry in the `provenance` JSONB, derived read-side) instead of a migration — but teach every consumer of that JSONB to skip the marker.
- **Evidence**: `docs/roadmap/features/132-strategy-symbol-denylist/context.md` § Archive Synthesis.
- **Rule it implies**: a top-level dict/proto field silently disappears at persist if the repo's INSERT/SELECT columns are hardcoded — route it through JSONB or add the column, never assume it round-trips.

### 2026-08-19 — strategy-symbol-denylist — design
- **Pattern**: when one predicate governs two independent edges (entry vs exit), the resolver must return structured membership — `(universe, deny_entry, union, denied)` — not a single filtered set; a single `union − denied` cannot express "block entry but keep the exit."
- **Evidence**: `docs/roadmap/features/132-strategy-symbol-denylist/context.md` § Archive Synthesis.
- **Rule it implies**: a filter that some downstream paths must partially ignore (replay, exit) needs a per-edge flag defaulting off on the paths that must not see it.

### 2026-08-19 — strategy-symbol-denylist — ordering
- **Pattern**: churn- and restart-safe fair-share rotation over a per-cycle-rebuilt work list uses an identity-keyed resume cursor (`bisect_right` on the last-processed `(created_at, strategy_id, symbol)` tuple) with a zero-guard and clamp, not an integer `% len` cursor (no stable index→item identity, resets to 0 on restart). No persisted cursor column needed.
- **Evidence**: `docs/roadmap/features/132-strategy-symbol-denylist/context.md` § Archive Synthesis.
- **Rule it implies**: prefer deterministic total-order + identity-resume over index-modulo whenever the collection is rebuilt each cycle.

### 2026-08-19 — strategy-symbol-denylist — reuse
- **Pattern**: to get "best-effort readiness" cheaply, reuse an existing component's already-failure-tolerant drains rather than wiring a new `channel_ready()`/retry gate — same accepted-residual contract, zero new constructor deps.
- **Evidence**: `docs/roadmap/features/132-strategy-symbol-denylist/context.md` § Archive Synthesis.
- **Rule it implies**: before adding readiness plumbing, check whether an existing best-effort path already yields the same graceful-degradation contract.

### 2026-08-19 — strategy-user-ownership — design
- **Pattern**: for an ownership/authz feature, return a uniform `PERMISSION_DENIED` on every lookup miss (row absent OR owned by someone else) rather than splitting `NOT_FOUND`-on-absence vs `PERMISSION_DENIED`-on-mismatch. The split leaks existence: a caller learns from the response code whether an id exists under another owner. This deliberately diverged from the `xstockstrat-indicators` formula-ownership precedent (which splits).
- **Evidence**: `docs/roadmap/features/133-strategy-user-ownership/context.md` § Archive Synthesis.
- **Rule it implies**: ownership gates should default to existence-hiding uniform-deny; a `NOT_FOUND`/`PERMISSION_DENIED` split is an IDOR information leak unless deliberately justified (candidate Constitution ID: security/IDOR gate).

### 2026-08-19 — strategy-user-ownership — ordering
- **Pattern**: when a security feature and a data-shaping feature both need one shared owner-scoped builder, thread identity only in the security feature and defer the builder to the feature that owns it — don't half-build a duplicate. 133 owner-keyed the live-loop state dicts + gated the RPCs but deferred the owner-`union(watchlist,held,signals)` firing universe to 132's `resolve_universe`, leaving AC-4 formally unmet by 133 (satisfied by 132) — an acceptable, recorded consequence.
- **Evidence**: `docs/roadmap/features/133-strategy-user-ownership/context.md` § Archive Synthesis.
- **Rule it implies**: a requirement whose mechanism belongs to a sibling feature should be explicitly deferred with a forward-pointer, not partially/duplicatively built; record which ACs are consequently satisfied elsewhere.

### 2026-08-19 — signal-source-reliability-weight — reuse
- **Pattern**: on a freshly-created local feature branch with no commits yet, `buf breaking --against .git#branch=<branch>` fails with a git-remote read error; the working CI-equivalent baseline is `--against .git#ref=HEAD,subdir=packages/proto`.
- **Evidence**: `docs/roadmap/features/134-signal-source-reliability-weight/context.md` § Archive Synthesis (Step 1, 2026-08-15).
- **Rule it implies**: document the HEAD-ref `buf breaking` form for pre-first-commit branches in the proto-versioning runbook (advisory, not Constitution-worthy).

### 2026-08-19 — signal-source-reliability-weight — ordering
- **Pattern**: the `merge-order.md` "renumber the later one" numbering-collision rule resolves by *which colliding feature is already merged to `main-dev`*, not by which `/sdd-story` ran first — here the earlier-storied feature was renumbered to 134 because the feature already merged to trunk held the lower number uncontested.
- **Evidence**: `docs/roadmap/features/134-signal-source-reliability-weight/context.md` § Archive Synthesis (2026-08-14T07:00:00Z).
- **Rule it implies**: interpret the numbering-collision rule against trunk-merge state, not `/sdd-story` timestamps (candidate clarification to `feature-workflow.md` § Feature Numbering).

### 2026-08-19 — shadcn-datatable-migration — reuse
- **Pattern**: when migrating shadcn `Table`-primitive sites to a `ColumnDef`-driven `DataTable`, shared per-cell helpers that return a full `<TableCell>` cannot be reused as a `ColumnDef.cell` (nests `<td>` in `<td>`). Reuse only bare-content exports (badges, inlined link JSX); the full-`<TableCell>` wrappers become dead code and should be removed in the sweep step.
- **Evidence**: `docs/roadmap/features/135-shadcn-datatable-migration/context.md` § Archive Synthesis (Steps 23, 27, 33; `orderShared.tsx`).
- **Rule it implies**: expose cell *content* separately from cell *containers* so both the primitive and the composite can consume it; grep for orphaned `*Cell` wrappers after a table migration.

### 2026-08-19 — shadcn-datatable-migration — design
- **Pattern**: a shared composite that sets `role="button"` on interactive rows overrides the native `row` ARIA role, silently breaking every `getByRole('row', …)` e2e locator on migrated tables; migrate those locators to `getByRole('button', …)`, and disambiguate same-route duplicate headers with a `tableTestId` rather than role/name text tricks.
- **Evidence**: `docs/roadmap/features/135-shadcn-datatable-migration/context.md` § Archive Synthesis (Steps 28, 30).
- **Rule it implies**: when a UI composite reassigns a semantic ARIA role, treat existing role-based test locators as a required migration surface, not incidental.

### 2026-08-19 — shadcn-datatable-migration — reuse
- **Pattern**: migrating a table onto a `ColumnDef`-driven composite makes every cell render independently, so per-row shared state can't survive: a wrapper that fetches once (`useStrategyAnalytics(strategyId)` read across 6 cells) becomes 6 per-cell calls relying on React Query key-dedup to stay one round-trip, and a dynamic per-row className must move onto an inner `<span>` (the composite's `meta.className` is static-per-column, no per-row hook by design).
- **Evidence**: `docs/roadmap/features/135-shadcn-datatable-migration/context.md` § Archive Synthesis (Step 11; Step 29 deviation).
- **Rule it implies**: under a `ColumnDef` migration, re-express per-row shared state per-cell — lean on query-key dedup for a shared fetch and an inner `<span>` for a conditional class.

### 2026-08-19 — phase7-observability — design
- **Pattern**: for time-windowed alerting (e.g. "only page during market hours"), keep the alert rule evaluating 24/7 and gate *paging* with a notification mute timing — off-hours signal stays on dashboards while only pages are suppressed.
- **Evidence**: `packages/otel/alerts/mute-timings.yaml` (`outside-us-market-hours`); `docs/roadmap/phase7-deviations.md` §4.
- **Rule it implies**: alert *visibility* and alert *paging* are separate concerns; encode the schedule in routing, not the rule expression.

### 2026-08-19 — phase7-observability — ordering
- **Pattern**: a roadmap/"phase" feature's product-spec can be largely already-delivered by a prior feature; grounding against current `main-dev` at design/execute time turned FR-1/2/5 from build into verify, shrinking real scope to one gap-fill + artifacts.
- **Evidence**: `docs/roadmap/features/033-phase7-observability/context.md` § Archive Synthesis (feature 015 pre-shipped the OTel substrate); `docs/roadmap/phase7-deviations.md` § What already existed.
- **Rule it implies**: re-ground every FR against HEAD before building; treat product-spec world-models as stale until verified (reinforces design gate C-11 grounding).

### 2026-08-19 — fmp-key-to-secret-env — reuse
- **Pattern**: before permitting a risky new path (plaintext secret) or building new infrastructure (a `secret://` resolver), exhaustively grep for an existing platform mechanism first — the `type: SECRET` env-var path already carried every other credential, making both unnecessary. The user's approval was explicitly conditional on this check.
- **Evidence**: `docs/roadmap/features/076-fmp-key-to-secret-env/context.md` § Archive Synthesis.
- **Rule it implies**: on any "no mechanism exists, so let me add one" fork, prove the negative by repo-wide search before building — the mechanism usually already exists under a different name.

### 2026-08-19 — fix-listkeys-wire-encoding — design
- **Pattern**: verify wire-serialization (encoding) fixes over a *real gRPC connection* — real server + real service definition + generated client, inspecting what the client actually receives — not against the handler's pre-encode object, which passes on exactly the bug it should catch.
- **Evidence**: `docs/roadmap/features/077-fix-listkeys-wire-encoding/context.md` § Archive Synthesis; `services/xstockstrat-config/src/__tests__/listKeysWire.test.ts`.
- **Rule it implies**: proto encoding assertions must run post-encode over the wire, never on the in-process message.

### 2026-08-19 — fix-config-scope-resolution — design
- **Pattern**: for wire *decoding* bugs, assert over a *real gRPC connection*, not hand-built request objects — the shape ts-proto produces (`stringEnums=true` string constants, camelCase names) differs from what handlers naively expect, and hand-built fixtures mask the exact fault under test.
- **Evidence**: `docs/roadmap/features/078-fix-config-scope-resolution/context.md` § Archive Synthesis (a real `ListKeys` probe bound SQL params `["marketdata","dev","all"]`).
- **Rule it implies**: a unit test that constructs the proto message in-process cannot validate a serialization/decoding contract — that class of test needs a live transport.

### 2026-08-19 — mcp-python-sdk-v2-upgrade — design
- **Pattern**: when a library-migration's only evidence is its own migration-guide prose and the environment has package-registry egress, install the real target version in a scratch venv and inspect the actual API (`inspect.signature`/`getsource`, live `uv lock` on a whole-project copy) *during the design phase* — converting a branching hedged design into one concrete diff and letting the adversarial round attack real facts.
- **Evidence**: `docs/roadmap/features/085-mcp-python-sdk-v2-upgrade/context.md` § Archive Synthesis.
- **Rule it implies**: if egress exists, a migration design must verify API shape against the installed package, not the changelog, before the design is approved.

### 2026-08-19 — mcp-python-sdk-v2-upgrade — ordering
- **Pattern**: combine import-coupled edits (`app.main`↔`app.tools`, both importing a renamed symbol) into a single step — any intermediate leaves the whole suite failing at collection and is unreviewable.
- **Evidence**: `docs/roadmap/features/085-mcp-python-sdk-v2-upgrade/context.md` § Archive Synthesis (mirrors feature 079 Deviation D-1).
- **Rule it implies**: reinforces existing 079 D-1 guidance — sequence import-coupled edits as one atomic step.

### 2026-08-19 — fix-mcp-server-input-validation — design
- **Pattern**: validate a float against a closed range with the inverted form `not (lo <= x <= hi)`, never `x < lo or x > hi` — the inverted form additionally rejects `NaN`. Mandatory when a downstream sentinel (`x > 0.0 else None`, coalesce-to-NULL) would silently coerce an out-of-range/NaN value instead of erroring.
- **Evidence**: `docs/roadmap/features/094-fix-mcp-server-input-validation/context.md` § Archive Synthesis; `services/xstockstrat-ingest/app/handlers/servicer.py` conviction guard.
- **Rule it implies**: float range guards use inverted-range comparison so NaN is rejected, not silently coerced.

### 2026-08-19 — shadcn-migration-custom-composites — design
- **Pattern**: a composition primitive whose control state is derived from children *registered inside its own Root* (shadcn `Questionnaire`: `Next`=`total>1 && !last`, `Submit`=`total>0 && last`, `Progress` from `total`) cannot be driven by an externally-owned index (a wizard's own `step` state) without adopting its controlled `item`/`onItemChange`/`FormData` model; use it Progress-only (zero-item Root) or keep your own buttons.
- **Evidence**: `docs/roadmap/features/123-shadcn-migration-custom-composites/context.md` § Archive Synthesis (Steps 13–14; `StrategyWizard.tsx`).
- **Rule it implies**: when a design proposes adopting a third-party primitive's built-in navigation/state, `/sdd-design` must confirm the primitive can model the *existing* ownership of that state from its actual compiled source, not from prose in its docs.

### 2026-08-19 — shadcn-migration-custom-composites — reuse
- **Pattern**: a dependency's declared `peerDependencies` range (`@shadcn/react@0.3.0` → `react >=19`) can be a demo-app default rather than a real runtime constraint; confirm by grepping the installed package's compiled dist for version-gated APIs (`use()`/`useActionState`/`useFormStatus`/`useOptimistic`) before treating the peer warning as a blocker or forced upgrade.
- **Evidence**: `docs/roadmap/features/123-shadcn-migration-custom-composites/context.md` § Archive Synthesis (Step 12).
- **Rule it implies**: a peer-dependency warning is a prompt to verify against compiled source, not automatic grounds to bump the host framework version.

### 2026-08-19 — fix-signal-detail-readiness-rule — design
- **Pattern**: when two surfaces must agree on a derived value, branch both on the *identical* upstream marker rather than parallel-but-equivalent signals — the UI's held-detection reuses the exact `provenance` contains `"position"` marker the analysis queue uses for `is_held → rule="exit"`, making header/panel disagreement structurally impossible.
- **Evidence**: `docs/roadmap/features/138-fix-signal-detail-readiness-rule/context.md` § Archive Synthesis.
- **Rule it implies**: a UI-derived state that must match a server-derived state should key off the server's own decision marker, not re-derive an equivalent one.

### 2026-08-19 — fix-signal-detail-readiness-rule — design
- **Pattern**: when one RPC serves multiple callers with conflicting needs (Signal-detail wants exit-rule, Watchlist wants entry-rule for the same held symbol), add an explicit additive request selector and keep the server default unchanged, instead of inferring behavior server-side.
- **Evidence**: `docs/roadmap/features/138-fix-signal-detail-readiness-rule/context.md` § Archive Synthesis (`EvaluateReadiness` backs both surfaces).
- **Rule it implies**: prefer additive caller opt-in over a server-side behavior flip when an RPC is shared by callers with divergent semantics.

### 2026-08-19 — fix-listorders-ambiguous-updated-at — reuse
- **Pattern**: for a Go repo package with no live-DB CI harness, extract a minimal `dbQuerier`/`queryRower` interface field (`db`, alongside the real `*pgxpool.Pool`; constructor sets `db: pool`) so `pgxmock` can assert the *emitted SQL text shape*; scope the interface to exactly the methods used (`QueryRow` only, or `+Query` for multi-row reads).
- **Evidence**: `docs/roadmap/features/140-fix-listorders-ambiguous-updated-at/context.md` § Archive Synthesis; precedent `services/xstockstrat-portfolio/internal/repository/portfolio_repo.go:18-24`.
- **Rule it implies**: SQL-shape regression tests in Go repos go through a mockable `db` interface + pgxmock text assertion — but pair with a live-DB smoke test, because pgxmock cannot detect real SQL ambiguity.

### 2026-08-19 — fix-listorders-ambiguous-updated-at — design
- **Pattern**: fix a shared-SQL ambiguity at the *source fragment* (alias the projected column once — `updated_at AS intent_updated_at` on the shared `intentLateralJoinSQL` const) rather than at each consumer SELECT — a single-site rename forecloses the bug class for future callers, vs. N-site qualification any new caller can forget.
- **Evidence**: `docs/roadmap/features/140-fix-listorders-ambiguous-updated-at/context.md` § Archive Synthesis; `services/xstockstrat-trading/internal/repository/trading_repo.go`.
- **Rule it implies**: when a shared query fragment projects a column whose name can collide in a joined range, alias it at the fragment, not the call sites.
### 2026-08-19 — 042-order-snapshots-pnl-patterns — design
- **Pattern**: Three reusable moves from a 5-round debate on an event-driven analytics feature. (1) **Incremental per-bucket aggregation is incompatible with data-dependent (quantile) bucket boundaries** — as data arrives the boundaries shift, so an UPSERT keyed on `value_range_*` fragments and the raw samples are gone; for correlation-only v1 store **raw `(value, outcome)` samples and bucket at QUERY time** (also dissolves the NULL-in-UNIQUE problem when some factors have no numeric range). (2) **A value with an authoritative computation must have exactly ONE implementation even across a durable second store** — don't add a parallel formula; extract a shared pure helper both call, add a characterization pin on the real producer (not a mirror test), and record the invariant that the new store is never surfaced to a user who'd reconcile it against the authoritative one (else 056 returns in *durable* form). (3) **Prefer an existing durable ledger event over a new synchronous reverse edge** — enrich the producer's already-emitted close event with the fields the consumer needs (mode/account_id/cumulative P&L) and consume via a persisted stream cursor (resume from `cursor+1`, not tip; `event_ts := recorded_at` for redelivery-stable ON-CONFLICT dedup; advance the cursor in the SAME txn as the writes; compose external reads BEFORE the txn so no pool slot is held across gRPC).
- **Evidence**: `docs/roadmap/features/042-order-snapshots-pnl-patterns/design.md` (§ Chosen Approach, § Rejected Alternatives); context.md rounds 1-5; ledger global-sequence invariant #4 (`ledgerServiceImpl.test.ts:373-402`).
- **Rule it implies**: reinforces **C-10(b)** (one computation per authoritative value, even across durable stores) and **P-03** (verify the producer's actual payload/return before designing on it); no new ID.

### 2026-08-19 — 127-consolidate-watchlist-signal — design
- **Pattern**: To make an agent/system-managed instance of a strictly user-owned resource (here a per-user watchlist), identify it by a **`system_managed` boolean flag on the resource, not by a reserved name** — a name is not reserved at the DB layer (`UNIQUE(user_id, name)` lets a user co-opt it), and find-by-name is rename-fragile. Pair it with: an **atomic find-or-create RPC** (`INSERT ... ON CONFLICT (user_id) WHERE <flag> DO NOTHING RETURNING *`, no TOCTOU); a **partial-unique name constraint** `UNIQUE(user_id, name) WHERE NOT <flag>` so the system row's cosmetic name coexists with the user's own; and the **C-10(c) mutation guard as both an RPC check** (`DeleteWatchlist` → `FAILED_PRECONDITION`, since the caller *owns* it — resource-state refusal, not authz) **and a read-only UI half**. A dedicated create RPC beats a `CreateRequest.<flag>` boolean when the server cannot distinguish the privileged caller (the agent forwards the *user's own* `x-user-id`, indistinguishable from the UI BFF) — decide by atomicity/rename-survivability, not by the (weak) forgeability argument.
- **Evidence**: `docs/roadmap/features/127-consolidate-watchlist-signal/design.md` (§ Chosen Approach, § Rejected Alternatives); ledger C-10(c) lineage 063/115.
- **Rule it implies**: reinforces **C-10(c)** — an agent-managed instance of a user-owned resource gets a flag (not a magic name), an atomic find-or-create, a partial-unique carve-out for its cosmetic name, and a delete-guard at BOTH the RPC and the UI. No new ID.

### 2026-08-20 — config-secrets-and-scoping — design
- **Pattern**: to store a secret safely inside a broadcast/streamed config table, three guards are
  jointly necessary — (1) redact at the **single row→message choke point** so plaintext never enters
  the in-memory broadcast cache, (2) keep the ciphertext column **out of every broadcast/reload/list
  SELECT** (only a dedicated authenticated resolver RPC loads it), and (3) make `is_secret`
  **row-authoritative on write** (read the stored flag, never trust the request), so an admin update
  that omits the flag can't land plaintext. Any one missing → the exact plaintext-in-broadcast leak
  feature 076 banned. Also: a secret-resolver RPC must distinguish "unset" (found=false) from
  "decrypt failed" (INTERNAL) — collapsing them makes a key mismatch look like an empty credential.
- **Evidence**: `docs/roadmap/features/147-config-secrets-and-scoping/design.md` §1–2;
  `services/xstockstrat-config/src/grpc/configServiceImpl.ts:457` (buildConfigValue choke point);
  reuses `services/xstockstrat-trading/internal/repository/account_repo.go:217` AES-256-GCM.
- **Rule it implies**: reverses the "no secrets in config" ban (Rule 6 / C-05) **only** when all three
  guards + the distinct-failure resolver are present and the override is sign-off-recorded in context.md.

### 2026-08-21 — config-secrets-and-scoping — design
- **Pattern**: A config/tooling scope axis **derived from the deployment instance** (here config
  `environment` ← `APPLICATION_ENV`, and paper/live ← environment) must be resolved server-side at
  the edge and never exposed as a caller-selectable tool/RPC parameter. Shipping the agent config
  tools with a caller-facing `environment` arg let a caller target a *different* environment's rows;
  it was reversed in operator review — env is a deployment property, not a caller choice.
- **Evidence**: `docs/roadmap/features/147-config-secrets-and-scoping/context.md` (PR #994 review,
  item 1); shipped removal in `services/xstockstrat-agent/app/tools.py` (`get_config`/
  `list_config_keys`/`set_config` no longer take `environment`, always `_resolve_scope("")`).
- **Rule it implies**: a deployment-derived scope axis is resolved at the edge from the instance,
  never accepted as a request param — candidate **P-\***.

### 2026-08-21 — config-secrets-and-scoping — design
- **Pattern**: When the backend authz is **owner-only self-service** (a per-user write is allowed
  only when the propagated `x-user-id == target user_id`, with **no** admin override), the consumer
  UI must not present a broader scope selector. Clamp the effective scope to the authenticated
  session user **server-side**, so a hand-edited `?user=<other>` collapses to global instead of
  rendering or targeting another user's rows. Shipping a free-form "enter any user id" control first
  contradicted the backend rule and had to be clamped post-launch.
- **Evidence**: `services/xstockstrat-ui/src/app/config-ui/scope.ts` +
  `services/xstockstrat-ui/src/app/config-ui/ScopeControl.tsx` (PR #996); backend gate
  `services/xstockstrat-config/src/grpc/configServiceImpl.ts` `setConfig` (`PER_USER_SCOPE_ERROR`).
- **Rule it implies**: a UI affordance must never expose a scope the backend authz forbids; clamp
  the scope server-side, never trust a client-supplied scope key.

### 2026-08-21 — config-secrets-and-scoping — reuse
- **Pattern**: Give an MCP agent **uniform** outbound propagation of the full header trio
  (`x-user-id`/`x-access-scope`/`x-trace-id`) with **one** `ServerMiddleware` that binds a
  per-request `contextvar` for the duration of each `tools/call`, instead of threading headers
  through every tool. This works only because the MCP SDK's `ServerMiddleware` runs in the handler's
  **own task** (verified `runner.py` `_make_context` → `_compose_server_middleware`), so the
  contextvar reaches every `client.*` call; new tools inherit forwarding for free (no per-tool
  plumbing).
- **Evidence**: `services/xstockstrat-agent/app/tools.py` `CallerPropagationMiddleware`;
  `services/xstockstrat-agent/app/client.py` `_metadata`/`set_caller`/`reset_caller`.
- **Rule it implies**: outbound header propagation at an agent edge is a middleware concern, not
  per-tool boilerplate.

### 2026-08-21 — mcp-watchlist-tools — reuse
- **Pattern**: When wrapping a REPLACE-semantics backend mutation (delete-all-then-reinsert) as an
  agent `manage_<noun> update` verb, implement the tool as a **read-modify-write merge** — fetch the
  current resource, preserve every field the caller didn't supply, resend the full set — so a
  partial update (e.g. rename) doesn't wipe the rest. This makes the agent tool feel like the
  feature-070 `manage_strategy` partial merge even when the backend RPC is a full replace.
- **Evidence**: `xstockstrat-portfolio` `WatchlistRepo.Update` (`internal/repository/watchlist_repo.go`)
  DELETEs all `watchlist_symbols` then re-inserts the request bindings; the `manage_watchlist` agent
  tool (`services/xstockstrat-agent/app/tools.py`) reads via `GetWatchlist` first.
- **Rule it implies**: before wrapping a backend write as a partial-update tool, check whether the
  RPC is replace-vs-merge at the DB layer; a replace RPC needs a read-modify-write shim or it silently
  destroys omitted state (the F-12/RC-1 drift class).

### 2026-08-22 — manage-strategy-accept-object-rules — design
- **Pattern**: For an MCP tool param documented as a JSON-encoded string, accept `str | dict` (not just
  `str`) and `json.dumps` a dict at the tool edge before forwarding. Some MCP clients pre-parse
  JSON-object arguments and deliver a `dict`, which a strict `str` pydantic signature rejects outright
  — the client then cannot call the tool at all. Widening to `str | dict` (a) makes the generated MCP
  input schema `anyOf(string, object)` so lists/scalars are still rejected at the schema boundary, and
  (b) keeps the existing string path byte-for-byte (bare `json.dumps`, no `sort_keys` — sorting would
  make the dict path diverge from the untouched string path). Do NOT model the value as a `TypedDict`
  when a backend service already owns its grammar (here `xstockstrat-analysis` validates the rule
  tree) — that duplicates the grammar and drift-risks it (the F-12/RC-1 mirror class). The agent stays
  a passthrough.
- **Evidence**: `services/xstockstrat-agent/app/tools.py` `manage_strategy` (`entry_rule`/`exit_rule`
  widened to `str | dict`, `json.dumps` before the `supplied`/`mask` build ~:666); feature 149
  design.md § Chosen Approach; the boundary test mirrors `test_tools.py:540`
  (`test_start_and_end_are_exposed_on_the_tool_schema`).
- **Rule it implies**: a JSON-string tool param that real clients hand-encode should accept the parsed
  object too; validate at the schema edge and normalize at the tool edge, but keep grammar validation
  in the single backend owner. Candidate to fold into the `xstockstrat-agent` MCP-tool-contract review
  focus.

### 2026-08-24 — market-regime-benchmark-operand — design
- **Insight**: When adding an OPTIONAL field to a proto message whose serialized JSON feeds a
  definition **fingerprint** (here `StrategyComponent.source_symbol=6` → `definition_json` →
  `_definition_fingerprint`, `services/xstockstrat-analysis/app/handlers/servicer.py:3994`), use a
  **plain** proto3 scalar, NEVER proto3 `optional`. `MessageToDict(preserving_proto_field_name=True)`
  omits an unset plain scalar but EMITS an explicitly-set empty (`"source_symbol":""`) for an
  `optional` field carrying presence — which silently shifts the fingerprint of every pre-existing
  row, invalidating its accumulated evidence/derived grade and breaking a "byte-identical for empty"
  back-compat guarantee. Branch on truthiness (`if comp.source_symbol:`) for the today-path.
- **Evidence**: feature 152 design.md § Chosen Approach / Rejected Alternatives; write path
  `servicer.py:2232-2234`; fingerprint `servicer.py:3991-3994`; caught by the design-adversary in R1.
- **Rule it implies**: an additive proto field on a fingerprinted/hashed message must be plain (not
  `optional`) unless the fingerprint explicitly excludes it; pair the addition with a fingerprint
  byte-identity regression test. Sibling to the C-10 "shared-consumer" family — here the shared
  consumer is the fingerprint.

### 2026-08-24 — fix-ohlcv-chunk-lock-oom — design
- **Pattern**: A DO managed-Postgres server parameter absent from the `db-cluster-get-postgresql-config` response is NOT proof it is unsettable — `get` returns only non-default/overridden values. Check the **`db-cluster-update-psql-config` accepted-config schema** (the real allow-list) before concluding a param can't be tuned. Here `max_locks_per_transaction` was missing from `get` (sat at default 64) yet is fully settable. Corollary for TimescaleDB "out of shared memory" (SQLSTATE 53200): it is **lock-table exhaustion** (chunks-scanned × relations-per-chunk vs `max_locks × (max_connections + max_prepared_transactions)`), and `set_chunk_time_interval` only widens **future** chunks — so raising `max_locks` is the immediate lever for existing chunks, chunk-widening is the durable structural one, and re-chunking existing data is additive-to-the-lock-bump (its copy step itself needs the headroom), never a substitute.
- **Evidence**: `docs/roadmap/features/153-fix-ohlcv-chunk-lock-oom/design.md` (Chosen Approach + Rejected Alternatives); `services/xstockstrat-marketdata/migrations/001_marketdata_hypertables.up.sql:23-28`.
- **Rule it implies**: When a cloud-managed config value looks unsettable, verify against the provider's *update* schema, not just its *get* output, before designing around the limitation (P-03 "exercise the producer, don't guess its advertised state").
### 2026-08-24 — 154-fundsignal-watchlist-universe — design
- **Insight**: When a consumer service must branch on a *frozen-at-boot* selection owned by a producer
  service in a **different config namespace** (here: analysis gating FMP-budget behavior on
  `marketdata.fundamentals.provider`), read it via a **second, boot-frozen `ConfigWatcher(namespace="<producer>")`**
  gated by `wait_for_snapshot` — mirroring the producer's own freeze — rather than (a) a live read (re-creates
  the exact producer/consumer divergence the producer froze against) or (b) a mirror key in the consumer's own
  namespace (state duplication + drift + C-05). WatchConfig is strictly per-namespace, so the consumer's own
  snapshot never carries the producer's keys — a second subscription is the only no-duplication path. Cross-namespace
  subscription is novel (no service did it before this feature; the agent only read foreign namespaces via one-shot
  `GetConfig`), so record it as a governance note.
- **Evidence**: `docs/roadmap/features/154-fundsignal-watchlist-universe/design.md` (R4); `services/xstockstrat-analysis/app/main.py:42-43`, `app/config/watcher.py:35-65`; `services/xstockstrat-marketdata/internal/service/marketdata_service.go:56-60` + `CLAUDE.md:80` (boot-freeze).
- **Rule it implies**: a consumer branching on a producer-owned, boot-frozen config value should consume it with matching freeze semantics; live-reading a value the producer never re-reads is a latent divergence bug.

### 2026-08-25 — 156-fix-fundamentals-signal-producer — design
- **Insight**: For a **single-instance** background scheduler that must survive restarts, a durable
  **"next-due" row written AFTER a cycle completes** beats a distributed **lease** (CAS-claim +
  `process_name` + `LEASE_HOLD` ceiling taken *before* running). At `instance_count:1` the lease's only
  benefit (cross-process fencing) is unreachable — the in-process `asyncio.Lock` already prevents
  overlap — while its cost is real and backwards: leasing before the run means a hard crash (OOM/
  SIGKILL/redeploy mid-cycle) leaves the schedule blocked for the full `LEASE_HOLD` (~1h), the exact
  failure mode a scheduler must recover from. Writing next-due only on completion leaves a crashed
  schedule in the past → the restarted process is immediately due and re-runs promptly. Also:
  compute-sleep-until-due (not poll-the-lease-row), or a zero-DB-traffic `asyncio.sleep` becomes
  perpetual write-churn. Keep the requested `process_name`/`blocked_until_ms` columns as diagnostics/
  forward fence fields, but don't let the design *rely* on fencing nothing uses.
- **Evidence**: `docs/roadmap/features/156-fix-fundamentals-signal-producer/design.md` (R2 Rejected
  Alternatives); `.do/app.yaml:219` (`instance_count: 1`); `services/xstockstrat-analysis/app/engine/fundsignal_loop.py:79` (in-process `_lock`); `pnl_pattern_consumer.py:397` (`ledger_stream_cursor` self-seed precedent).
- **Rule it implies**: don't build multi-instance mutual-exclusion machinery on an `instance_count:1`
  service; the load-bearing requirement is usually a *durable schedule*, and a lease taken before the
  guarded work pessimizes crash recovery — write the durable marker on completion, not on claim.

### 2026-08-25 — 155-watchlist-opportunity-signal-cues — design
- **Insight**: A state→visual encoding shown on several surfaces (readiness firing/watching/quiet/no-data) should have **one bucketer** (`readinessState(r)` in `readinessRollup.ts`) feeding **all** derived outputs — the roll-up counts, every `Progress` variant picker, the text label, and the icon/color cue map — not a per-component copy. Recon found the 4-way branch already duplicated in 4 places (`readinessRollup.rollupReadiness`, `WatchlistReadiness.barVariant`, `opportunities/page.readinessVariant`, `SectionRenderer` inline); a "readiness cue" feature that mirrors the buckets a 5th time is a DRY regression the design must consolidate, and it structurally guarantees icon↔text agreement (AC-4). Store the cue's icon as a **component reference** in the render map (not JSX) so the map stays node-env unit-testable; give the rendered Phosphor svg a `data-testid` + `role="img"`/`aria-label` since Phosphor icons have no accessible name by default (else the "shows the X icon" scenario has no RED-able hook — C-15).
- **Evidence**: `docs/roadmap/features/155-watchlist-opportunity-signal-cues/design.md` (FR-1); `services/xstockstrat-ui/src/lib/readinessRollup.ts:43-51`, `src/lib/opportunityShared.tsx:14-53`.
- **Rule it implies**: consolidate an N-way state classifier into one helper before layering a new render (icon/color) on top of it; a component-reference icon in a pure map keeps the "which cue" logic unit-testable while the "is the icon rendered" check stays an e2e concern.
### 2026-08-26 — 157-offline-account-portfolios — design
- **Insight**: When a downstream position/state pipeline is only *tolerable* because a periodic **absolute snapshot** self-heals an upstream **incremental, non-idempotent fold** (here portfolio's `order.filled`→`processOrderFill` fold, corrected every 300s by the broker `account.positions.synced` snapshot + `DeletePositionsNotInSync`), any new producer that **removes the snapshot** (a manually-tracked "offline" account with no poller) must NOT reuse the incremental fold — an *editable* input re-runs the fold and double-counts / mis-signs with nothing to correct it. Instead have the new producer **recompute the absolute state from its own source of truth on every edit** and emit the *snapshot* event (the self-healing one), never the incremental one. Guard rails that make this safe: a **per-account lock** across persist→recompute→emit (request-driven writes lack the poller's one-goroutine-per-account serialization → lost-update reorder), **emit nothing on a failed recompute** (an empty snapshot makes `DeleteNotInSync` wipe the account — indistinguishable from a legitimate flat), fold in **economic order** (`filled_at`, not insert order — BUY/SELL/BUY is non-commutative), and keep any account-grain accumulator (realized P&L) in a **separate table**, because a per-row accumulator dies when the snapshot legitimately drops that row on close.
- **Evidence**: `docs/roadmap/features/157-offline-account-portfolios/design.md` (Chosen Approach + Rejected Alternatives, R1–R3); `services/xstockstrat-portfolio/internal/service/portfolio_service.go:268` (incremental fold), `:887,:930` (snapshot consumer + `DeletePositionsNotInSync`), `:508-581` (signed `applyFill`/`realizedDelta`).
- **Rule it implies**: before reusing an existing event/consumer for a new producer, ask "what *other* mechanism currently corrects this path's errors, and does my producer still have it?" If the corrector (a reconciling snapshot) is gone, an incremental/non-idempotent consumer is unsafe — switch that producer to absolute-recompute-and-emit-the-snapshot. And when a second service needs a fold that lived as a private func in the first, extract it to a shared `packages/` Go module (both services already `replace` the contracts module) but **host its golden/parity tests in a CI-executed service module** — no CI job runs `go test` under `packages/proto/`.

### 2026-08-26 — 158-durable-loop-scheduler — design
- **Insight**: When generalizing a durable mechanism across N loops, extract only the **narrow
  timing/persistence seams** into a thin helper (`DurableSchedule`: `seed`/`next_sleep_seconds`/
  `advance` over the schedule table) and leave each loop's own `_tick`/`run_forever` (disabled-gate,
  overlap lock, config reads, cycle body) in the loop. A wide "god driver" that injects the enable-gate,
  cycle, retry, and jitter as callables cannot cleanly express structurally-different disabled/guard
  shapes (fundsignal config-gate+full-interval-sleep vs. opportunity startup-None-guard vs. live_loop
  none) and risks regressing the very `@AC-*` it inherits. Also: **not every recurring loop earns a
  durable row** — a ~60s interval loop (`live_loop`) gains nothing from persistence (protects ≤60s of
  cadence for ~1440 writes/day) and a blanket retry cadence slows its recovery; scope it out rather than
  half-migrate it. A wall-clock loop is already largely redeploy-safe via next-hour math — durability
  there only closes the narrow crash-in-fire-window skipped-day gap.
- **Evidence**: `docs/roadmap/features/158-durable-loop-scheduler/design.md` (Chosen Approach + Rejected
  Alternatives); `services/xstockstrat-analysis/app/engine/fundsignal_loop.py:107-186` (the seams);
  `servicer.py:3841-3850` (`_seconds_until_hour_utc`); builds on the 156 no-lease insight above.
- **Rule it implies**: generalize the seams, not the control flow; and pressure-test each candidate
  loop's *actual* interval before granting it a durable schedule — persistence that protects less than
  one redeploy's worth of cadence is churn, not reliability.

### 2026-08-26 — notify-external-fanout — design
- **Pattern**: A best-effort side-channel bolted onto an RPC handler must be dispatched *after* the
  handler's success callback (here via `queueMicrotask`), not merely wrapped in try/catch — the
  side-channel's synchronous prefix (gate read, Map sweep, dedup insert, payload build) can otherwise
  throw an error onto an already-succeeded response and convert a success into an RPC failure.
- **Evidence**: `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts:95`; feature 020 context.md round 2 ("O-ordering").
- **Rule it implies**: isolate a post-commit side effect past the success boundary, not just inside a
  catch — extends the best-effort/verify norm **PLAT-N1**.

### 2026-08-26 — notify-external-fanout — design
- **Pattern**: A content-hash dedup key for heterogeneous events must include the human-facing
  title/body when a subset of producers write no structured context — for those producers title/body
  is the only identity, so excluding it collapses genuinely distinct events (distinct CRITICAL
  reconciliation/approval/fill alerts) into one suppressed key.
- **Evidence**: `services/xstockstrat-notify/src/fanout/fanout.ts` dedup key; feature 020 context.md round 2.
- **Rule it implies**: size a dedup key against the lowest-context producer in the set, not the richest.

### 2026-08-26 — order-snapshots-pnl-patterns — ordering
- **Pattern**: A single broad `StreamEvents` subscription (both filters null) is deliberately chosen
  over N narrow subscriptions when cross-event **ordering** is a correctness requirement — here it
  guarantees the closing `order.filled` snapshot commits before `portfolio.position.closed` seals,
  because the ledger global sequence (`nextval('ledger.global_sequence')`, invariant #4) is monotonic
  only across the *whole* stream, not per stream_key. Narrow per-type subscriptions lose that ordering.
- **Evidence**: feature 042 design.md §2 (archived); context.md round 3; ledger CLAUDE.md invariant #4.
- **Rule it implies**: when an event consumer's correctness depends on inter-event-type ordering,
  subscribe once broadly and gate on the global sequence — do not split by type.

### 2026-08-26 — unified-symbol-page — reuse
- **Pattern**: Cross-segment BFF client reuse works only for RPCs *already forwarded* in the owning
  segment's BFF; a **net-new** RPC still needs a `forward()` registration in the segment whose `/api`
  the browser client routes through. Missing it fails at runtime as a **501 Not Implemented from the
  BFF**, invisible to tsc/lint.
- **Evidence**: feature 125 context.md:995-998 (`getIndicatorSeries` had to be registered in `insightsBff.ts`); builds on the cross-segment-reuse insight recorded 2026-08-10.
- **Rule it implies**: when adopting cross-segment client reuse for a page needing a brand-new RPC,
  register the method in the owning segment's BFF forward block; treat a 501-from-BFF as a missing
  forward, not a service outage.

### 2026-08-26 — unified-symbol-page — design
- **Pattern**: A signature-changing account/tenant-scoping bug fix on a shared repo method must grep
  **all** callers — a read-path scoping bug frequently has a silent write-path twin that corrupts data
  for multi-tenant users.
- **Evidence**: feature 125 context.md:639-648 (`GetPosition` read-path fix surfaced the `portfolio_service.go:257` fill avg-entry write-path twin).
- **Rule it implies**: before landing a scoping fix, enumerate every caller of the changed signature and
  classify each as read or write path; a write-path twin is a data-integrity defect, not a style change.

### 2026-08-26 — unified-symbol-page — ordering
- **Pattern**: recon/spec-quoted code skeletons go stale against features merged in the interim; the
  executor must mirror the **live** handler, not the spec's quoted skeleton (`EvaluateReadiness` gained
  owner-scoping via feature 133 between this feature's recon and its execute).
- **Evidence**: feature 125 context.md:963 (Step 30).
- **Rule it implies**: at execute time, re-read the actual anchor before copying a spec-quoted skeleton;
  assume any handler cited from recon may have been owner-scoped/hardened by a feature merged since.

### 2026-08-26 — consolidate-watchlist-signal — ordering
- **Pattern**: When a design-phase debate expands scope beyond boundaries the product spec explicitly
  asserted (here "no proto / no schema / no UI"), the product spec must be **updated and RE-RUN through
  `/sdd-review product-spec`** — not patched in place — because the expansion pulls in newly-required
  reviewers (proto owner, DBA, UI) and can moot earlier documented rationale (the config-key-rejection
  reasoning became void under find-by-flag).
- **Evidence**: feature 127 context.md §Session 2026-08-19 (round 2) and §COMPLETION (spec updated + re-run → PASS WITH WARNINGS).
- **Rule it implies**: a scope expansion that falsifies a product-spec governance claim re-enters
  `/sdd-review product-spec`; reinforces C-14/C-09.

### 2026-08-26 — symbol-page-section-nav — design
- **Pattern**: When a section must show/hide conditional content (e.g. held-position stats), fold it
  into a mounted **panel** inside a stable section rather than a nav chip that appears/disappears — a
  navigation spine whose entry set is invariant across data state is more predictable for both users
  and e2e locators.
- **Evidence**: feature 139 context.md:170-172, design.md (archived) §155-157.
- **Rule it implies**: prefer a fixed nav/tab spine + conditional panels over data-conditional nav entries.

### 2026-08-26 — symbol-page-section-nav — design
- **Pattern**: Before grouping components into a tab/panel group, verify they can actually co-render.
  Components on mutually-exclusive branches (the FR-11 watchlist split: Fundamentals vs Screener) can
  never be tab-switchable siblings; surface the contradiction (C-11) instead of silently reconciling a
  user's proposed grouping.
- **Evidence**: feature 139 implementation-spec.md (archived, D-4); design.md §174-178.
- **Rule it implies**: a tab/panel group is valid only if all members can be simultaneously present in the DOM.

### 2026-08-26 — chart-data-freshness — design
- **Pattern**: To add missing-data WARN visibility to a shared evaluator that is *also* driven by a
  large background bulk loop, log at the **call sites** with one summarized, sample-bounded WARN per
  cycle/scan and exclude already-logged error symbols — do **not** log inside the shared/parity-frozen
  function (floods + double-logs) and do **not** thread a `symbol` kwarg through a contract-frozen signature.
- **Evidence**: feature 140 design.md (archived) §67-82; implementation-spec.md §55-67 (`live_loop._run_cycle`, `screener.py`, `EvaluateReadiness`).
- **Rule it implies**: observability added to a hot shared path belongs at the discriminated call site as
  an aggregated/sampled emission, not in the shared function.

### 2026-08-26 — chart-data-freshness — design
- **Pattern**: Prefer a **time-cooldown self-healing guard** over a value-changed guard for "is this
  stale enough to refetch" checks — a value-guard ("skip while stored value unchanged") deadlocks and
  re-freezes when the upstream producer is paused; a cooldown recovers on its own once the producer resumes.
- **Evidence**: feature 140 design.md §91-92; context.md 2026-08-18 round 1; shipped `staleCheckDue`.
- **Rule it implies**: staleness/refetch throttles should be driven by elapsed-time cooldowns, not by
  observing a value change that a stalled producer will never deliver.

### 2026-08-26 — fix-opportunities-bars-fetch-oom — ordering
- **Pattern**: When bounding DB/RPC fan-out, remove the redundant work (dedup) **before** adding a
  concurrency limiter — adding a semaphore over still-redundant N× queries can worsen lock pressure, not relieve it.
- **Evidence**: feature 141 recon.md (archived) §65-67 (OQ4); design.md two-piece approach (dedup then semaphore).
- **Rule it implies**: a concurrency limiter is a complement to dedup, never a substitute; sequence dedup-first.

### 2026-08-26 — fix-opportunities-bars-fetch-oom — design
- **Pattern**: Select a concurrency-primitive precedent by its **scope** (process-lifetime `__init__` vs
  per-call), not by matching the surface idiom — a per-call semaphore re-instantiated each RPC silently
  bounds nothing across concurrent users.
- **Evidence**: feature 141 design.md §36-41,136-139 (`servicer.py:151-157` cross-request vs `screener.py:84-86`/`entry_backfill.py:55-57` per-call).
- **Rule it implies**: cross-request bounds require a process-lifetime object; verify the precedent's
  construction site before copying.

### 2026-08-26 — fix-opportunities-bars-fetch-oom — design
- **Pattern**: Size a fan-out semaphore to the *downstream's* real execution capacity (marketdata
  `DB_POOL_MAX=2`), not to a sibling precedent's default — a higher client-side limit only adds queueing
  without raising real concurrent work.
- **Evidence**: feature 141 design.md §64-69,140-142.
- **Rule it implies**: match a limiter's ceiling to the narrowest downstream bottleneck, not to convention.

### 2026-08-26 — daily-bars-only — ordering
- **Pattern**: When removing support for a value across a proto→backend→UI stack, close the
  *authoritative* RPC layer first (not last). Fanning out from consumer surfaces first leaves the RPC
  open longest to callers the feature doesn't enumerate (scripts, `grpcurl`, internal tools) and ignores
  always-on background writers (the poller). Pull any dependent fix (here, the retry-loop guard) forward
  to land no later than the authoritative step.
- **Evidence**: feature 143 context.md Session 2026-08-16 sdd-design Phase 1; design.md §Rejected Alternatives (step-order).
- **Rule it implies**: value-removal step order should be authoritative-RPC-first, with dependent guards
  pulled forward — not consumer-surface-first.

### 2026-08-26 — daily-bars-only — design
- **Pattern**: Before adding a permanent (`INVALID_ARGUMENT`) rejection to a service, audit callers'
  error handling. A broad `except Exception: retry` (ingest's chunk-retry) treats a permanent rejection
  as transient and storms it 3×-with-backoff. The fix is a non-retryable-code branch, sequenced no later
  than the rejection itself.
- **Evidence**: feature 143 context.md Session 2026-08-16 sdd-design Phase 1; design.md §Chosen Approach pt3 (`servicer.py:555` retry loop).
- **Rule it implies**: introducing a permanent error code requires auditing every caller's retry loop
  for a broad-except transient assumption in the same PR.

### 2026-08-26 — fix-screener-soft-criterion — design
- **Pattern**: When "data absent" must be distinguished from a legitimate in-range value, add an
  **orthogonal additive bool** (`score_unavailable`) rather than overloading an existing status enum —
  especially when that enum triggers behavioral side-effects (here a UI re-poll loop) whose semantics
  (transient/retry-eligible) don't fit the new case (permanent absence). Preserve visibility with a
  rank-last sort instead of excluding the row.
- **Evidence**: feature 144 context.md 2026-08-17 implementation session; product-spec.md (archived) :100-102.
- **Rule it implies**: a missing-data marker must not reuse a status whose consumers attach retry/polling
  behavior unless the new case is also genuinely transient.

### 2026-08-26 — fix-screener-soft-criterion — design
- **Pattern**: Before overloading an existing enum/status value, grep its **consumers** (here
  `useScreenSymbolsPoll`/`pendingRows`) and its **pinned tests** — a value's real contract is the
  behavior downstream code hangs off it, not its name.
- **Evidence**: feature 144 context.md:60-66 (the pinned `test_fundamental_hard_filter_missing_for_one_symbol_fails_closed` would have flipped).
- **Rule it implies**: verify a status value's downstream behavioral contract before reusing it for a new case.

### 2026-08-26 — symbol-page-panel-refinements — reuse
- **Pattern**: Place a reused component by its **data coupling**, not its apparent genericity —
  `StrategyPicker` went to `components/insights/` (co-located with `SignalReadiness`) because both depend
  on the `analysisClient`-coupled `useStrategyDefinitions`, *not* into segment-agnostic
  `components/shared/`. Putting it in `shared/` would have hidden a segment coupling behind a "shared" label.
- **Evidence**: feature 145 design.md (archived) §27-31,91-92; implementation-spec.md Step 1.
- **Rule it implies**: a component's home is decided by what it imports, not where it's used; a
  data-coupled picker/widget is not `shared/`.

### 2026-08-26 — unify-symbol-chart-libraries — design
- **Pattern**: A Playwright hover/crosshair assertion against a lightweight-charts canvas silently never
  fires if the mock bars are sparse enough to sit off the visible time range — the hovered time has no
  bar. `chart.timeScale().fitContent()` after `setData` puts every bar on-screen (hoverable), and it is
  simultaneously a real UX improvement.
- **Evidence**: feature 146 context.md 2026-08-19 CI fix; `services/xstockstrat-ui/src/hooks/useCandlestickChart.ts`.
- **Rule it implies**: for any canvas-chart hover/crosshair e2e, call `fitContent()` after data-set; a
  hover test that "passes" without it may be asserting on a readout that never rendered.

### 2026-08-26 — fix-backtest-annualized-return — design
- **Pattern**: When a metric annualizes/normalizes by a *period*, derive that period from wall-clock
  time (the request `range` span), never from `len(series)` — array length silently lies whenever the
  series is a *concatenation* of sub-series (per-symbol curves) rather than a single continuous timeline.
- **Evidence**: feature 149 `services/xstockstrat-analysis/app/handlers/servicer.py` `_compute_metrics` + aggregate call; confirmed by back-solving observed pairs to a constant `n_days≈8170`.
- **Rule it implies**: time-window normalization inputs come from timestamps, not container length.

### 2026-08-26 — fix-backtest-annualized-return — design
- **Pattern**: A metrics bug can be root-caused empirically *without a debugger* by back-solving
  several observed input→output pairs to a single hidden constant — a constant fit confirms the cause
  before any code change.
- **Evidence**: feature 149 three `total→annualized` pairs → constant `n_days≈8170` (retained defect report `docs/reports/2026-08-23-backtest-annualized-return-underscaled-defect.md`).
- **Rule it implies**: prefer a closed-form confirmation of the suspected divisor before patching.

### 2026-08-26 — manage-strategy-accept-object-rules — design
- **Pattern**: For an MCP passthrough tool, widen a param to a union (`str | dict`) rather than model a
  `TypedDict` when the real grammar is owned by a downstream service — the union admits objects at the
  schema edge while still rejecting scalars, and avoids duplicating a recursive grammar that would drift
  against the doc-mirror trio (F-12).
- **Evidence**: feature 149 `services/xstockstrat-agent/app/tools.py` annotation widening.
- **Rule it implies**: don't re-model a downstream service's contract in a passthrough tool; widen the type minimally and coerce.

### 2026-08-26 — manage-strategy-accept-object-rules — design
- **Pattern**: When adding a new input encoding that funnels into an existing serialization path, keep
  the legacy path byte-for-byte identical — coerce the new form (bare `json.dumps`, no `sort_keys`) and
  never canonicalize the pre-existing form, or you silently alter values the backend already tolerates.
- **Evidence**: feature 149 design.md (archived) §29-32,67-69; the coercion in `tools.py`.
- **Rule it implies**: new-encoding coercion must be additive and byte-preserving for the existing path;
  document *why* a canonicalization flag is deliberately absent.

### 2026-08-26 — manage-strategy-accept-object-rules — ordering
- **Pattern**: Sequence doc-mirror edits before the docs-consistency test, and place field coercion
  before the None-mask filter so omitted-vs-empty semantics stay correct (`{}`→`"{}"` enters the mask;
  an omitted `None` still drops).
- **Evidence**: feature 149 implementation-spec.md (archived) §37-46, 89-103.
- **Rule it implies**: order steps so an assertion sees all surfaces it reads, and place value transforms
  relative to filters by intended semantics.

### 2026-08-26 — backtest-portfolio-sizing — design
- **Pattern**: To add an alternate computation mode to an engine, have the existing simulator
  *additively return* the extra signal it already computes (an extra tuple element) and feed the new
  path into the **existing** aggregate metrics function — no parallel/second pass, no forked metrics.
  Single fetch, DRY, divergence-free.
- **Evidence**: feature 150 `servicer.py:995,1004,1017 / 1185,1201`; `_compute_metrics` reused at `:3617`.
- **Rule it implies**: prefer additive intent-return over a second data-fetch pass when a new mode needs
  the same source data (avoids the feature-141 fetch-cap/OOM class).

### 2026-08-26 — backtest-portfolio-sizing — ordering
- **Pattern**: When adding fields to a message whose bytes are persisted verbatim and compared against
  banked goldens, add a canonical-clearing helper (clear the new additive fields) and write the legacy
  byte-for-byte RED *before* the routing edit.
- **Evidence**: feature 150 `_canonical_pre150` helper (clears fields 17/18/19); design.md (archived) §149-154.
- **Rule it implies**: additive-but-persisted proto changes must ship a golden-normalization shim in the
  same step, or every historical run false-fails/mis-renders (extends the feature-068 verbatim-bytes invariant).

### 2026-08-26 — backtest-next-bar-fill — design
- **Pattern**: When a helper must contribute to a per-index array that has a 1:1 alignment invariant
  with another array, have the helper **return** the value and keep the loop the sole writer/appender,
  instead of letting the helper mutate the shared structure. Makes "single writer" syntactically
  enforced, kills clobber-ordering hazards, and keeps the alignment assert trivially true.
- **Evidence**: feature 151 `_apply_fill` returns the action; the loop writes `diags.action` at `servicer.py:1046/1234`, appends `daily_equity` at `:1048/1235`; 1:1 assert `:3291`.
- **Rule it implies**: a shared helper feeding an alignment-invariant array must return its contribution, never mutate the array.

### 2026-08-26 — backtest-next-bar-fill — design
- **Pattern**: Behavior-changing engine options ship as an opt-in enum with `UNSPECIFIED=0` mapping
  byte-for-byte to legacy, resolved to an *effective* value once at entry, then that effective value
  (never the raw request field) is persisted/echoed — so historical records always state the model that
  actually produced them.
- **Evidence**: feature 151 (mirrors commission/slippage resolution at `servicer.py:383-384`).
- **Rule it implies**: persist the resolved-effective option, not the raw request field, whenever comparability of stored results matters.

### 2026-08-26 — backtest-next-bar-fill — ordering
- **Pattern**: Two features editing the same functions/proto message coordinate a pre-reserved
  field-number and migration split via a `merge-order.md` row; the proto field split is order-independent
  but the migration NNN is order-sensitive, so the second-to-land renumbers the migration only.
- **Evidence**: feature 151 (150 took req.8/result 17-19; 151 took req.9/result 20/summary 18, migration 018).
- **Rule it implies**: for concurrent features touching one proto message, reserve the field split up
  front and make second-to-land renumber only the order-sensitive migration.

### 2026-08-26 — market-regime-benchmark-operand — reuse
- **Pattern**: For a cross-symbol/benchmark operand, route **every** component-assembly site through one
  shared per-component compute helper (`_assemble_component_series`) and prove coverage with a
  cross-site parity test — internal compute sites are a "shared consumer" family just like the agent surface.
- **Evidence**: feature 152 implementation-spec.md (archived) steps 2-6; context.md 2026-08-24 execute.
- **Rule it implies**: extends **C-10** beyond the agent request/response surface to internal multi-site
  compute paths (backtest/live/readiness/chart) — a new operand lands behind one shared unit + a parity
  test, not copied per site.

### 2026-08-26 — market-regime-benchmark-operand — design
- **Pattern**: Cross-series indicators must **compute on the source series' own contiguous bars, then
  date-key left-join** onto the consumer timeline (gap→None→hold, no forward-fill, no reindex) — never
  align raw values then compute, because tail-alignment helpers assume a contiguous warm-up head.
- **Evidence**: feature 152 design.md (archived) §19-32,83-84.
- **Rule it implies**: any future multi-symbol/multi-series operand aligns compute-then-join on the
  trading-day date; lookahead-safety and rolling-window integrity are preserved by construction.

### 2026-08-26 — fix-ohlcv-chunk-lock-oom — ordering
- **Pattern**: On a **single-node** DO managed-Postgres cluster, a `db-cluster-update-psql-config` change
  restarts **every database on the node at once** (staging + production together), producing a brief
  cross-environment reconnect ripple — not an isolated, per-environment change. Sequence such a bump into
  a low-traffic window and expect transient `StreamEvents`/reconnect churn on directly-connected services.
- **Evidence**: feature 153 context.md:118-128 (ripple self-healed 21:25→21:25:37, all 12 components HEALTHY).
- **Rule it implies**: treat any server-parameter change on a single-node managed cluster as a
  shared-blast-radius restart across all its databases; gate and schedule accordingly.

### 2026-08-26 — ui-auth-improvements — design
- **Pattern**: For client-side auth-failure handling, "refresh-first, then redirect" (attempt one shared
  `/api/auth/refresh`, redirect only on failure) mirrors what the server middleware already does for
  navigations, so client data-calls and navigations behave identically and a refreshable session is
  never bounced to full re-login on the ~15-min access-TTL boundary.
- **Evidence**: feature 153 design.md (archived) §36-48,74-76.
- **Rule it implies**: client 401/`Unauthenticated` handling must reuse the middleware's refresh+redirect
  contract, not re-implement redirect-only.

### 2026-08-26 — ui-auth-improvements — reuse
- **Pattern**: When N inline transport/client constructions exist, consolidate onto one factory carrying
  the cross-cutting concern (the 401 interceptor) AND add a parity guard test asserting every consumer
  routes through the factory — the test is what closes the "forgot a client" gap, not the factory alone.
  Also grep for protocol divergence *within* the surface (REST vs connect-web vs streaming) — a single
  factory does not cover a consumer speaking a different protocol.
- **Evidence**: feature 153 design.md (archived) §50-64,106-108 (14 inline `createConnectTransport` sites → one factory; `/accounts` REST + swallowing streams needed separate handling).
- **Rule it implies**: shared-consumer refactors ship with a parity/reachability test; audit for mixed
  protocols (REST/unary/stream) before declaring coverage (reinforces the C-10 family).

### 2026-08-26 — fundsignal-watchlist-universe — reuse
- **Pattern**: When `scripts/localenv-setup.sh` (Docker codegen) is unavailable and codegen runs on a
  host `buf` ≠ CI's pin, `buf-gen` re-emits fresh doc-comments on `google/protobuf/*` well-known types;
  scope the commit to your service's `gen/` subtree and `git checkout`-revert the rest, or the
  `proto-freshness` diff carries unrelated noise.
- **Evidence**: feature 154 context.md:160; implementation-spec.md (archived) §409-411 (host buf 1.47.2 re-emitted `google/protobuf/timestamp.ts`).
- **Rule it implies**: pin the host codegen toolchain to `Dockerfile.codegen`'s exact versions and verify
  an empty `git diff packages/proto/gen/` outside the intended service before committing.

### 2026-08-26 — offline-account-portfolios — reuse
- **Pattern**: To add a **client-less variant** of a pooled resource (an offline account = an `s.brokers`
  entry with `client=nil, brokerType=OFFLINE`), reuse the single pool + an existing type discriminant and
  add an explicit `brokerType==OFFLINE` **skip at every site that ranges/keys the pool** (`pollFills`,
  `syncPositions`, `reconcileTick`, `checkCredentialHealth`, `resolveAccount` sole-account fallback,
  `LoadInflightOrders`, bracket watchdog). The impl-spec enumerated all sites rather than trusting
  "natural" guards (`broker_order_id==""`) alone.
- **Evidence**: feature 157 design.md (archived) §19-28; context.md:158-163 (every `s.brokers` site enumerated).
- **Rule it implies**: when adding a null-client member to a shared pool, enumerate every pool-iteration
  site and guard each explicitly — a nil-deref is one un-audited ranging loop away.

### 2026-08-26 — durable-loop-scheduler — ordering
- **Pattern**: When feature B refactors feature A's just-landed code but A isn't merged yet, ground
  B's recon/design/spec on a throwaway local branch that merges A's landed code into the tree, and
  cherry-pick only B's doc commits back to the clean PR branch — so every `path:line` in B's
  artifacts is verified against real code, never against a `main-dev` that lacks A. Re-run grounding
  after A merges.
- **Evidence**: feature 158 context.md 2026-08-26 sdd-design ("design-grounding-157"), sdd-spec
  ("spec-grounding-157") — repeated three times until 156 merged.
- **Rule it implies**: for a stacked/dependent feature, never spec against a base that lacks the
  dependency — build a grounding branch (a workflow tactic, not a binding gate).

### 2026-08-26 — fix-offline-account-ui-gaps — design
- **Pattern**: When a defect spans a shared multi-mount UI component, gate the behavior with an
  explicit intent prop, not an incidentally-shared one. `OrderForm` has 4 mounts; `initialSymbol`
  could NOT distinguish the insights mount from the `/trader` positions mount (both pass it), so an
  explicit `allowOfflineRecord` prop (default true; `SignalOrderTicket` passes false) was required to
  scope the offline Record affordance to `/trader` and satisfy C-10(a).
- **Evidence**: feature 159 context.md 2026-08-26 sdd-spec + Step 5.
- **Rule it implies**: gate cross-mount behavior on a purpose-named prop and enumerate every mount
  before shipping; never overload a data prop (`initialSymbol`) as an implicit surface discriminator.

### 2026-08-26 — fix-offline-account-ui-gaps — design
- **Pattern**: Before gating a "combined/all-accounts" view, verify which component actually renders
  it. `PortfolioPanel`'s combined branch is effectively dead because `AccountContext` auto-selects the
  first active account; the real combined surface is `src/app/trader/portfolio/page.tsx`. Gating only
  the design-named component would have shipped a no-op.
- **Evidence**: feature 159 context.md Step 6 expansion.
- **Rule it implies**: confirm the live render path of a named surface (which branch/route users
  actually hit) during recon, not the first component that name-matches.

### 2026-08-26 — fix-signal-screen-crash — design
- **Pattern**: When writing a RED regression test that must exercise the signal-blend path in
  `ScreenerEngine.screen()`, supply ≥2 bars with `.time` set on at least the last AND assert the
  in-window signal moves the final score off the 0.5 neutral default. Otherwise `_eval_symbol`
  short-circuits to INSUFFICIENT_DATA before the blend (`screener.py:243-251`) and the test passes on
  buggy code, guarding nothing.
- **Evidence**: feature 160 design.md:49-56; context.md sdd-execute Step 2 (screener.py:243-251,265).
- **Rule it implies**: a regression test for a guarded/short-circuiting engine must first prove it
  clears the guard, then assert a discriminating (non-neutral-default) outcome — a "returns OK"
  assertion alone can be satisfied by the very short-circuit that skips the code under test.

### 2026-08-30 — snapshot-offline-positions — design
- **Pattern**: To add a second entry point to a stateful per-account recompute that a mutex already
  serializes, extract the *post-lock* body into a lock-free helper (`recomputeAndEmitOfflinePositions`)
  with a **caller-holds-lock** doc comment, and have the new caller acquire the SAME per-account lock
  around persist+recompute+emit — never have the helper grab the (non-reentrant) mutex itself (deadlocks
  the original caller). Pin the branch with a **producer-level** test that drives the helper, not just
  the pure engine underneath it (`Fold==FoldFrom(nil)` proves the engine, not the branch selection).
- **Evidence**: `services/xstockstrat-trading/internal/service/trading.go:912` (existing `confirmLock`
  before the recompute at `:934-981`); feature 163 design.md § Chosen Approach / Open Risks.
- **Rule it implies**: when two request-driven writers share one absolute-recompute-and-emit path,
  the serialization guarantee (here @AC-10 idempotency) is the caller's, not the extracted helper's;
  and a shared-helper refactor needs a producer-level test, not just an engine-parity test (extends the
  "demonstration ≠ producer contract" ledger family to refactor-extractions).
### 2026-08-27 — agent-broker-account-tools — design
- **Pattern**: When an agent MCP tool merely surfaces an EXISTING backend RPC, do not re-implement
  the authorization or invariant checks client-side — verify what the Go/backend handler already
  enforces and let it be the gate. Here `UpdateBrokerAccountCredentials` already rejects OFFLINE
  accounts (`FailedPrecondition`, trading.go:2267-2270) and validates JSON server-side (2257), and
  `DeregisterBrokerAccount` intentionally supports offline (2754-2761); the tool adds NO offline
  guard or JSON validation — it just forwards `x-user-id` and maps the gRPC error via
  `_grpc_error_message`. Client-side re-validation would be overbuild (behavior #2) AND could drift
  from the backend.
- **Evidence**: feature 164 design.md; `services/xstockstrat-trading/internal/service/trading.go:2256-2270,2736-2761`; `services/xstockstrat-agent/app/tools.py:184-195` (`_grpc_error_message` default branch surfaces FailedPrecondition/InvalidArgument details).
- **Rule it implies**: for an agent tool wrapping an existing RPC, recon the backend handler's own
  rejections first; the tool's job is identity forwarding + error translation, not a second copy of
  the invariant. Adding a new agent tool must also move the tool-count literal across all inventory
  surfaces (CLAUDE.md, tools.py docstring, mcp-tools.md ×2) AND add the full mcp-tools.md reference
  entries in the same PR (ledger RC-1), guarded by a `BrokerAccount`-descriptor-parity test.

### 2026-08-29 — pwa-notifications — design
- **Pattern**: When adding a new best-effort side-channel that shares the "swallow every error to WARN"
  contract (a 3rd fanout channel beside Slack/SendGrid), a credential that is merely *present* is not
  the same as *usable*: `web-push` throws synchronously per send if `vapidDetails.subject` is not a
  `mailto:`/`https:` URL, and inside a full-body try/catch that becomes a silent per-send black-hole
  while the channel still reads "enabled". Validate credential *format* at construction/startup and
  fold it into the `configured` gate (fail-loud/disable), never per-send. Also: keep the new channel a
  **disjoint class**, not an extension of the existing dispatcher — that structural separation is what
  protects the existing channel's `@AC-*` isolation guarantees (C-16) from a future edit.
- **Evidence**: feature 165 design.md Decisions 3 + "Chosen Approach"; mirrors `FanoutDispatcher`
  (`services/xstockstrat-notify/src/fanout/fanout.ts:51-108`).
- **Rule it implies**: a best-effort channel whose failures are swallowed must validate its credentials'
  *shape* up front (not just presence) and surface an invalid-but-present config loudly at startup — a
  present-key/malformed-format combination is the exact case that looks healthy and delivers nothing.

### 2026-09-01 — 142-fix-fundamentals-upsert-invalid-json — design
- **Pattern**: In `pgx` v5 `QueryExecModeExec` (active when `DB_PGBOUNCER=true`), a `[]byte` parameter
  is always wire-encoded as `bytea` OID regardless of a `::jsonb` cast in the SQL text — `bytea::jsonb`
  goes through hex-escaped text representation which is never valid JSON. Bind JSON as `string(yourBytes)`
  so pgx sends the `text` OID and `$N::jsonb` becomes a real text→jsonb parse.
- **Evidence**: `services/xstockstrat-marketdata/internal/repository/marketdata_repo.go` `UpsertFundamentals`
  (`$14::jsonb`+`string(extraJSON)`); feature 142 context.md 2026-08-16 entry; PR #969 (commit `6af00b9d`).
- **Rule it implies**: any pgx param bound against a `jsonb` column under `QueryExecModeExec` must be
  typed `string`, never `[]byte` — a `::jsonb` SQL cast does not override the wire OID. Candidate PLAT-JSONB-1.

### 2026-09-01 — 142-fix-fundamentals-upsert-invalid-json — design
- **Pattern**: A `pgxmock` regression test that pins only the SQL text does NOT catch a `[]byte`→`string`
  type change on a parameter — the mock accepts any argument for an unmatched position. Use a custom
  `isStringArg` matcher on the specific JSON-bound `$N` position to confirm type, not just value.
- **Evidence**: feature 142 context.md 2026-08-16 ("pgxmock regression test strengthened with a custom
  `isStringArg` matcher on the `extra_metrics` argument specifically, so it now catches this exact
  regression (confirmed red against `[]byte`, green against `string`)").
- **Rule it implies**: for JSON-column pgxmock tests, assert the Go type (string vs []byte) of the
  argument via a typed custom matcher, not just the SQL shape.

### 2026-09-01 — 142-fix-fundamentals-upsert-invalid-json — design
- **Pattern**: The mandatory live-DB repro gate (reproduce RED then GREEN against a real Postgres) can be
  satisfied in a sandbox that has no Docker and no PgBouncer — any real Postgres + the `DB_PGBOUNCER=true`
  env var activates `QueryExecModeExec`; the bug is driver-level, not infrastructure-level.
- **Evidence**: feature 142 context.md 2026-08-29 entry (PostgreSQL 16 binaries + Go 1.27, no Docker
  needed; set `DB_PGBOUNCER=true`, run via the real `UpsertFundamentals`).
- **Rule it implies**: a "needs PgBouncer" repro is satisfied by `DB_PGBOUNCER=true`+any-real-Postgres;
  don't block on a full infrastructure setup when the bug is a driver-mode flag.

### 2026-09-01 — 161-surface-signal-weight-decay-config — design
- **Pattern**: A config registry-lookup keyed on `r.key` (the DB `key` column, namespace-stripped) will
  silently return `undefined` and skip validation when the registry map uses the full
  `namespace.key` path as its key. Index the registry with `` `${namespace}.${r.key}` `` and keep the
  fixture in split-key form matching the real DB row.
- **Evidence**: feature 161 context.md Session 2026-08-26 sdd-review impl-spec ("Step 6/7: listKeys
  registry-key mismatch (C-01, load-bearing)"); `services/xstockstrat-config/src/grpc/configServiceImpl.ts:508`.
- **Rule it implies**: config-service registry lookups must use the full `namespace.key` path;
  using the bare `key` column value is a latent no-validation bug masked by full-path test fixtures.

### 2026-09-01 — 161-surface-signal-weight-decay-config — design
- **Pattern**: Server-side scalar bounds enforcement in a `setConfig` handler must parse via the
  all-oneof-shape `extractValueData` helper, NOT via a string-only read path — a `float_val:0` (valid
  lower bound) coerces to `''` and then to `Number('')===0`, passing unchecked through a `!n` zero-trap.
  Always validate via `Number.isNaN || <min || >max`, inclusive of zero.
- **Evidence**: feature 161 context.md Session 2026-08-26 sdd-design (round-3 fail-open catch);
  `services/xstockstrat-config/src/grpc/configServiceImpl.ts:335,383-394,574-585`.
- **Rule it implies**: float range guards in config-service handlers use `extractValueData` for the parse
  and `Number.isNaN||<min||>max` for the check — a `!n` zero-trap is wrong for any range whose minimum
  is zero.

### 2026-09-01 — 161-surface-signal-weight-decay-config — ordering
- **Pattern**: When removing a now-orphaned config value-type (here `FLOAT_MAP`) whose only registered
  key was deleted, retain the proto enum member with `[deprecated=true]` for enum stability while
  removing the runtime registry entry + emit branch + its positive tests — shipping live-but-zero-coverage
  code (C-13) is worse than removing it, and the proto member is non-breaking.
- **Evidence**: feature 161 context.md Session 2026-08-26 sdd-design (Fork 2 operator decision);
  `packages/proto/config/v1/config.proto:80-83` (`FLOAT_MAP=1 [deprecated=true]`, `VALUE_TYPE_FLOAT_SCALAR=2`).
- **Rule it implies**: when a proto enum value loses all its users, `[deprecated=true]` the member and
  remove the live code that emits/checks it — a dormant branch with zero coverage is a maintenance burden,
  not a safety net.

### 2026-09-01 — 163-snapshot-offline-positions — design
- **Pattern**: When adding a second request-path writer to a post-lock recompute+emit body that a
  non-reentrant mutex already serializes, extract the post-lock body as a lock-free helper and have
  the new caller acquire the SAME mutex around persist+helper. The helper MUST NOT grab the mutex
  internally — an internal acquire deadlocks the existing caller (confirmed: `s.confirmLock(accountID)`
  at `trading.go:912`, non-reentrant). This is distinct from a `sync.RWMutex` — the per-account
  confirm lock is an application-level, non-reentrant construct.
- **Evidence**: feature 163 context.md Session 2026-08-30 sdd-spec ("Recompute/emit block to extract:
  `trading.go:934-980`; `confirmLock` non-reentrant at `:842-857`"); design.md Round-3 blocker.
- **Rule it implies**: when extracting a recompute-and-emit helper from a mutex-protected critical
  section, the helper is always lock-free; caller-holds-lock must be documented at the extraction site.

### 2026-09-01 — 163-snapshot-offline-positions — design
- **Pattern**: A shared `positionColumns` SELECT constant that drives all read paths is the correct
  C-10(b) pattern for ensuring new columns (here `source` and `as_of` provenance) appear on every
  read path automatically. One edit to the shared constant + a parity test that pins it closed the
  gap for both `ListPositions` and the `buildAccountPortfolio`/`ListPortfolios` path.
- **Evidence**: feature 163 context.md Session 2026-08-30 sdd-spec ("Portfolio read-path parity (C-10(b)):
  the shared `positionColumns` SELECT constant (`portfolio_repo.go:285`) drives BOTH `ListPositions`
  (`:117`) and `ListPositionsByAccount` (`:498`)").
- **Rule it implies**: shared read-model constants (`positionColumns`, `intentLateralJoinSQL`, etc.) are
  the correct C-10(b) enforcement point for parity; a parity test that pins the constant's column list
  is the guard (reinforces 140-fix-listorders insight).

### 2026-09-01 — 163-snapshot-offline-positions — ordering
- **Pattern**: DELETE+INSERT within a transaction (rather than `ON CONFLICT DO UPDATE`) is the correct
  upsert strategy for a baseline snapshot table whose composite PK represents a complete set
  replacement — `ON CONFLICT DO UPDATE` only updates matching rows and leaves stale rows from a prior
  snapshot silently present.
- **Evidence**: feature 163 design.md:61-63 (UpsertBaselineSnapshot ruling); context.md Session
  2026-08-30 sdd-spec + sdd-execute Step 7 (`offline_baseline_repo.go` `UpsertBaselineSnapshot`).
- **Rule it implies**: for a "replace-the-whole-set" table write, DELETE+INSERT-in-tx is more correct
  than `ON CONFLICT DO UPDATE`; document the replace semantics in the method name.

### 2026-09-01 — 163-snapshot-offline-positions — design
- **Pattern**: `HasUnconfirmedOfflineOrders` must be account-level (not per-symbol) because the
  `filled_at` field is unknown for NEW orders — the warning "you have unconfirmed orders" is meaningful
  only at the account grain where the existence of any NEW orders is itself the advisory trigger.
- **Evidence**: feature 163 design.md:107-110; context.md Session 2026-08-30 sdd-execute Step 7.
- **Rule it implies**: a pre-snapshot warning about unconfirmed orders must be account-level; per-symbol
  granularity assumes filled_at is knowable for NEW orders, which it is not.

### 2026-09-01 — 164-agent-broker-account-tools — design
- **Pattern**: When wrapping existing backend RPCs as MCP tools, the tool's authorization and
  invariant checks should be exactly what the backend enforces — no more, no less. Adding client-side
  guards that duplicate backend FailedPrecondition logic risks client/server drift and masks real
  errors. The tool's job is identity forwarding (`x-user-id` metadata) + error translation via
  `_grpc_error_message`.
- **Evidence**: feature 164 context.md Session 2026-08-27 sdd-design ("Adversary findings resolved
  against the Go backend: UpdateBrokerAccountCredentials rejects OFFLINE (FailedPrecondition,
  trading.go:2267-2270)"); design.md § Chosen Approach.
- **Rule it implies**: for an agent tool wrapping an existing RPC, recon the handler's own rejection
  list first and let it be the gate — client-side re-validation of backend invariants is overbuilding.

### 2026-09-01 — 164-agent-broker-account-tools — reuse
- **Pattern**: Adding new MCP tools requires updating six tool-count surfaces atomically (C-14 / ledger
  RC-1): (1) `tools.py` module docstring count + enumeration lines, (2) agent `CLAUDE.md` tool count +
  table rows, (3) `docs/runbooks/mcp-tools.md` header count, (4) `mcp-tools.md` per-tool reference
  entries, (5) `tests/test_tools_endpoint.py` exact-name set, (6) `services/xstockstrat-ui/src/lib/copilot.ts`
  `COPILOT_MCP_TOOL_COUNT`. A `BrokerAccount`-field-descriptor-parity test guards against future
  field drops on the projection.
- **Evidence**: feature 164 context.md Session 2026-08-27 sdd-spec + sdd-execute (six surfaces listed;
  copilot.ts 24→32 deviation approved by operator; descriptor-parity test in `test_broker_account_client.py`).
- **Rule it implies**: always update all six tool-count surfaces in the same PR as any agent tool
  addition; the parity test is the guard that survives refactors.

### 2026-09-02 — resume-halted-account — design
- **Pattern**: When a service has paired halt/resume operations that span DB + in-memory state, **invert
  the ordering** between the two directions so that the failure mode is always the safer one. `haltAccount`
  uses memory-first (a DB failure after memory-halt still blocks trading until restart re-reads DB).
  `resumeAccount` uses DB-first (a DB failure after memory-clear would let the account trade until restart
  re-halts from the still-halted DB row — so DB-first keeps "stay halted" as the failure mode).
- **Evidence**: `services/xstockstrat-trading/internal/service/trading.go` `resumeAccount` (DB-first)
  vs. `haltAccount` (memory-first); feature 169 `design.md` § Chosen Approach, adversary finding accepted.
- **Rule it implies**: for any paired enable/disable state spanning persistent+volatile stores, choose
  the write order that makes the *failure mode* safe — the two directions will have opposite orderings.

### 2026-09-02 — 021-ledger-event-export — perf
- **Pattern**: For a server-streaming export over an unbounded row set, batch the response message as
  `repeated <Row>` per DB-cursor page rather than one message per row — identical streaming semantics,
  but a 1M-row export becomes thousands of messages instead of millions.
- **Evidence**: feature 021 `ExportEvents` on `xstockstrat-ledger` (streams NDJSON/CSV via `/trader`
  BFF `route.ts`); design chose cursor-page batching over one-event-per-message.
- **Rule it implies**: server-streaming RPCs over large scans batch by cursor page, never one message
  per row.

### 2026-09-02 — 021-ledger-event-export — design
- **Pattern**: A raw Next.js BFF `route.ts` (a plain GET, not a `connectNodeAdapter` handler) owns its
  own gRPC-code→HTTP-status mapping when acceptance codes diverge from the shared `connectCodeToHttp`
  defaults (e.g. `FailedPrecondition`→403 for a config-disabled export, not the mapper's 400); it also
  has no Connect `HandlerContext`, so the propagation headers (`x-user-id`/`x-access-scope`/`x-trace-id`)
  must be rebuilt inline (`rolesToAccessScope`/`generateTraceId`) rather than via `backendHeaders`.
- **Evidence**: feature 021 `services/xstockstrat-ui/src/app/trader/api/ledger/export/route.ts`;
  design specified `connectCodeToHttp` but shipped an explicit map (context.md).
- **Rule it implies**: BFF routes own their status mapping when acceptance codes diverge from
  `connectCodeToHttp`; treat the shared mapper as a default, not a contract.

### 2026-09-02 — 029-signal-performance-attribution — design
- **Pattern**: When a value a feature needs may not exist upstream yet, build the carrier seam
  end-to-end and correct (source → event `Struct` key → DB column → read-time computation), default it
  to `0` where the source is absent, and name the follow-up — rather than blocking on the missing
  source or faking it. The computation becomes exact the moment a real source populates it; unit tests
  inject a value to prove the math today.
- **Evidence**: feature 029 fee seam `broker.BrokerOrder.Fees` → `order.filled` `"fees"` key →
  portfolio `fees_accum` → analysis `fees_total` → `net = realized_pnl - fees_total`; ships subtracting
  a hard 0 in prod (Alpaca exposes no per-fill fee) with a named Activities-API follow-up.
- **Rule it implies**: a seam populated with an honest 0 plus a named follow-up beats redefining the
  acceptance criterion away — provided the absence is grep-established and surfaced in UI/docs, not
  silently papered over (P-03).

### 2026-09-02 — 029-signal-performance-attribution — reuse
- **Pattern**: Realize a new "producer-side" attribution/analytics requirement as a read-only
  aggregation over a *prior launched feature's already-persisted capture*, instead of stamping new
  columns on the upstream producer — avoids duplicate storage and new runtime gRPC edges.
- **Evidence**: feature 029 `GetAttribution` aggregates feature-042's `analysis.pnl_positions` +
  `order_snapshots.signals`; the original producer-side plan (stamp a weight vector on `trading.orders`
  + migration 010) was dropped in design.
- **Rule it implies**: before adding a producer-side attribution column, check whether a sibling
  consumer already seals the needed inputs at query-time granularity (adjacent to C-10(b)).

### 2026-09-02 — 043-user-management-ui — design
- **Pattern**: For a last-of-kind invariant (e.g. "≥1 active admin"), use an atomic conditional
  `UPDATE` guarded by `EXISTS(other qualifying row)` and treat 0-rows-affected as the rejection,
  instead of count-then-write — avoids the TOCTOU where two concurrent mutations both pass a count check.
- **Evidence**: feature 043 identity `setUserRoles`/`setUserActive` last-admin guard.
- **Rule it implies**: last-of-kind guards must be a single guarded write, never read-then-write.

### 2026-09-02 — 043-user-management-ui — reuse
- **Pattern**: A best-effort-after-commit cross-service audit is `await` + try/catch + log-on-failure
  (never roll back — no cross-service transaction exists), with a stable `idempotency_key` derived from
  the correlation id (not a timestamp) and a payload built from an explicit safe-field allow-list
  (never spread the request → no secret leak). This is the correct default when a mutation must be
  audited but the audit sink is a separate service.
- **Evidence**: feature 043 identity admin handlers append a redacted `AppendEvent` to ledger after the
  user mutation commits.
- **Rule it implies**: audit sinks are best-effort post-commit with allow-listed, secret-free payloads
  and correlation-derived idempotency keys.

### 2026-09-02 — 095-opportunity-live-market-enrichment — design
- **Pattern**: To guarantee an enrichment does not perturb a ranked/persisted result, attach the live
  values at **read time, after** the persisted rows are read and ordered — the "unchanged ranking" /
  no-look-ahead property then holds by construction, not by a test you might forget.
- **Evidence**: feature 095 `ListOpportunities` attaches `live_price`/`change_pct`/sparkline after
  `_compute_opportunities` has computed+persisted conviction/`signal_axis`/ORDER BY.
- **Rule it implies**: a no-look-ahead / ranking-frozen invariant should be enforced structurally
  (post-ranking decoration), not just asserted.

### 2026-09-02 — 095-opportunity-live-market-enrichment — design
- **Pattern**: A proto message pinned by an exhaustive mapper-parity test can absorb new fields by
  classifying each into two sets — compute-time-persisted (join `_MAPPED`, carried by the row mapper)
  vs read-time-decorated (join `_INTENTIONALLY_UNSET`, set on the returned message). This satisfies the
  parity guard *and* keeps ranking-neutral fields out of the persisted path.
- **Evidence**: feature 095 `_row_to_opportunity` pinned by `TestOpportunityRowParity`
  (`_MAPPED | _INTENTIONALLY_UNSET == Opportunity.DESCRIPTOR.fields_by_name`); fields 13/14/17 read-time,
  15/16/18 compute-time-persisted.
- **Rule it implies**: when adding a field to a parity-guarded message, decide its set membership
  first; a read-time field must never be added to `_MAPPED`.

### 2026-09-02 — 095-opportunity-live-market-enrichment — reuse
- **Pattern**: When a message is served from a cache/table that lacks the new columns, prefer a
  **dedicated additive RPC** over adding fields — added fields return a fabricated `0` on cache hits,
  indistinguishable from "no data". The "additive fields need no wiring" argument is also false when the
  read is on no BFF yet.
- **Evidence**: feature 095 chose a new marketdata `GetLatestPrice` RPC over adding last-trade/prev-close
  fields to the `marketdata.quotes`-cache-served `Quote`.
- **Rule it implies**: adding fields to a cache-served proto message requires proving the cache can
  populate them, else use a new RPC with explicit presence.

### 2026-09-02 — 110-wire-signal-confidence-to-position-sizing — design
- **Pattern**: Name a new field for its *semantics*, not its surface shape, when siblings share a
  plausible name/range. `signal_confidence` (raw 0–1 probability) was named to be unmistakable against
  the `conviction` ordinal ("NOT a probability") and the decayed×source-weighted `signal_axis`.
- **Evidence**: feature 110 `analysis.Opportunity.signal_confidence` field 19, populated from
  `ExternalSignal.conviction`; three same-shaped 0–1 candidates, only one semantically correct.
- **Rule it implies**: when ≥2 fields on a message share a plausible name/range, disambiguate the new
  one by name — restating an existing collision trap in a comment is not enough.

### 2026-09-02 — 110-wire-signal-confidence-to-position-sizing — design
- **Pattern**: Scope a shared component's new behavior via a dedicated explicit prop
  (`signalConfidence`, mirroring `allowOfflineRecord`), never via an incidental data prop
  (`initialSymbol`) that other mounts also pass — otherwise the behavior leaks into every mount.
- **Evidence**: feature 110 `OrderForm` blank-qty affordance gated on an explicit `signalConfidence`
  prop; scoping on `initialSymbol` would have leaked blank-qty into non-signal `/trader` tickets.
- **Rule it implies**: behavior-scoping props must be purpose-built and presence-checked, not
  overloaded onto data props shared by other call sites.

### 2026-09-02 — 128-ui-middleware-nodejs-runtime — design
- **Pattern**: Moving `middleware.ts` to Next.js's stable Node.js runtime (`config.runtime='nodejs'`)
  lets it import `@connectrpc/connect-node` and call backend gRPC (`refreshSession()`) in-process; a
  real `output:'standalone'` build proved `serverExternalPackages` externalization covers the
  Node-runtime middleware chunk (no `node:http` Edge bundling error, no `next.config.js` change). This
  **supersedes/qualifies** the older Edge-only import ban at `insights.md:777-780` (`wire-fe-auth`) for
  the Node runtime specifically.
- **Evidence**: feature 128 `services/xstockstrat-ui/src/middleware.ts`; the self-referential loopback
  `fetch()` to `/api/auth/refresh` (PR #925 TLS hotfix) and `buildInternalRefreshUrl()` were deleted.
- **Rule it implies**: an Edge-runtime import ban on a Node-only transport is lifted by opting that
  entry point into the Node.js runtime — but prove the standalone/Docker build before relying; treat
  the old "never import" rule as runtime-scoped, not absolute.

### 2026-09-02 — 128-ui-middleware-nodejs-runtime — design
- **Pattern**: Treat a load-bearing feasibility claim (here: Node middleware lifts the bundling ban) as
  a red-before-green **build gate** rather than a doc-supported assumption — docs confirmed runtime
  stability but were silent on the standalone `.nft.json`/`serverExternalPackages` coverage of the
  middleware chunk, which only a real build could prove.
- **Evidence**: feature 128 AC-6 made the standalone build the proof; `/sdd-spec` was not allowed to
  trace acceptance off a doc citation alone.
- **Rule it implies**: when docs support a premise "in principle" but are silent on the exact
  bundling/packaging edge, make the build the gate.

### 2026-09-02 — 165-pwa-notifications — reuse
- **Pattern**: Prove a BFF ownership/IDOR guard by driving the Connect endpoint directly with a spoofed
  identity plus an echo mock, when the browser capability can't be minted in headless Chromium (Push
  API, non-override-able `navigator.serviceWorker`). The mock echoes the received `user_id`; a response
  stamped with the *session* user rather than the spoofed one is a stronger IDOR proof than any
  browser-level assertion.
- **Evidence**: feature 165 push-subscription IDOR e2e drives the `/accounts` BFF Connect endpoint with
  `userId:'attacker-999'`; `callerUserId(ctx)` mock echoes back the session user.
- **Rule it implies**: header-derived identity guards should be verified adversarially at the BFF/RPC
  seam, not only through the happy-path UI.

### 2026-09-02 — 166-mcp-client-signal-source — design
- **Pattern**: Add a new registry "type" (a new `source_type`) with **zero proto change** by riding the
  existing `config_json` `Struct` + a string type governed by a DB CHECK, and keep any credential in
  encrypted config (`credentials_ref` only on the row) rather than adding typed or secret proto fields —
  a proto `bearer_token` field would be a plaintext secret in transit, and `config_json` is returned
  verbatim by `ListSignalSources`.
- **Evidence**: feature 166 `mcp_client` source_type (`ingest` migration `011` CHECK); bearer stored as
  encrypted config secret `ingest.mcp_credential.<slug>`, ingest holds only the `credentials_ref`.
- **Rule it implies**: source-specific/credential config belongs in `config_json` + encrypted config,
  never in new proto fields — proto churn and on-wire plaintext are the failure modes it avoids.

### 2026-09-02 — 166-mcp-client-signal-source — design
- **Pattern**: **Secret-first two-write** to register a credentialed entity — write the encrypted
  `SetConfig(is_secret=true, create_key=true)` first, then register the entity referencing only the key;
  skip the compensating saga because a failed register leaves only a harmless *redacted* orphan secret.
- **Evidence**: feature 166 agent `manage_signal_source` + config-ui `useSignalSourceMutations.ts` both
  write the secret before registering the source.
- **Rule it implies**: order two-write credential registrations secret-first and accept the
  redacted-orphan over saga complexity.

### 2026-09-02 — 167-watchlist-single-strategy-update — design
- **Pattern**: Resolve authz with the existing ownership read (`loadOwned`) before a targeted single-row
  `UPDATE`, rather than folding ownership into the `UPDATE ... FROM` — a joined update returning 0 rows
  collapses absent-parent (`NOT_FOUND`) and wrong-owner (`PERMISSION_DENIED`) into one indistinguishable
  result, losing the per-case error codes siblings guarantee.
- **Evidence**: feature 167 `UpdateWatchlistBinding` reuses `loadOwned` to keep AC-3 `NOT_FOUND` vs
  AC-4 `PERMISSION_DENIED` distinct.
- **Rule it implies**: when adding a targeted mutation, resolve authz with the existing read helper
  rather than a joined update, to preserve per-case error semantics.

### 2026-09-02 — 167-watchlist-single-strategy-update — design
- **Pattern**: A single-column `UPDATE ... RETURNING <untouched-provenance-col>` makes the "provenance
  reset" trap structurally impossible — writing only `strategy_id` and reading `source` back via
  `RETURNING` (instead of reconstructing the row) means provenance can't be clobbered, with no guard
  code.
- **Evidence**: feature 167 `UpdateWatchlistBinding` writes `strategy_id` only and returns the
  untouched `source` (avoids the fails-080 reset class).
- **Rule it implies**: prefer narrow single-column writes with `RETURNING` of the untouched columns over
  read-modify-write of the full row when provenance/flags must survive.

### 2026-09-02 — 167-watchlist-single-strategy-update — perf
- **Pattern**: A non-invalidating `queryClient.setQueryData` cache-patch replaces invalidate-and-refetch
  for single-entry mutations when the RPC's response fully describes the changed entry — a plain
  `useMutation` that patches one list entry avoids the full `listWatchlists` refetch that
  `useInvalidatingMutation` forces.
- **Evidence**: feature 167 rebind hook patches one watchlist binding from the
  `UpdateWatchlistBinding` response instead of invalidating `['watchlists']`.
- **Rule it implies**: when a mutation's response fully describes the changed entry, patch the cache
  instead of invalidating the collection key.

### 2026-09-03 — 170-watchlist-bulk-default-strategy — design
- **Pattern**: To add a surgical single-field write to an existing **replace-all** RPC without a new
  single-purpose RPC and without a clobber footgun, add a `google.protobuf.FieldMask update_mask` and
  gate on mask **presence** (`req.UpdateMask != nil`), not emptiness: mask-absent runs the legacy
  replace-all path **byte-for-byte unchanged** (strongest zero-regression story), mask-present routes to
  a partial-update path that writes only masked columns via a **static `path→column` allowlist map**
  (never interpolate mask strings; unknown path → `InvalidArgument`). Deliberately excluding the new
  field from the legacy SET makes it "preserved-for-free" on every legacy edit (no RMW preserve-set
  needed). Reuses the platform's existing FieldMask precedent (analysis/ingest/indicators servicers).
- **Evidence**: feature 170 UpdateWatchlist gains `update_mask`; Connect-JSON serializes an empty
  FieldMask to a present-but-empty value, so gating on emptiness (not presence) would misroute an
  explicit empty mask into a destructive replace-all — presence-gate + empty-present→`InvalidArgument`.
- **Rule it implies**: when field-masking a replace-all RPC, gate on mask presence and reject
  empty-present + unknown-path + set-field-without-mask loudly; keep the no-mask path literally the old
  code path so every existing `@AC` is preserved with zero new surface.

### 2026-09-03 — 170-watchlist-bulk-default-strategy — design
- **Pattern**: A watchlist/collection "default" that must be **add-time only** (no retroactive rebind,
  no read-time fallback) belongs at the single shared insert chokepoint, applied source-aware: fill the
  child's field only when it is empty AND `source != SIGNAL`, wrapping **every** return branch of the
  normalize helper, with the replace-all caller passing an empty default to opt out. This keeps the fill
  single-sourced (no dual-path divergence, fails-056) while the auto-add/replace paths opt out by
  argument, not by a forked helper.
- **Evidence**: feature 170 `applyDefaultStrategy` wraps both `requestBindings` returns; Create/Add pass
  the default, legacy Update passes `""`; `source==SIGNAL` (system-managed signal auto-adds) skipped.
- **Rule it implies**: implement an add-time default at the one insert chokepoint with a source guard and
  a per-caller default argument, never as a read-time fallback or a second write path.

### 2026-09-04 — 173-fix-python-config-zero-trap — design
- **Pattern**: Fixing a Python config-watcher zero-trap (`v.int_val or default` collapsing a stored 0)
  is a **targeted per-key** switch, not a blanket accessor swap: port the `HasField`-based
  `get_int_present`/`get_str_present` alongside the trapping accessor and re-point only the keys whose 0
  is meaningful. Keys whose 0 is nonsensical (a value feeding `asyncio.Semaphore(N)` — `Semaphore(0)`
  deadlocks) and keys intentionally clamped ≥1 at read must STAY on the trapping accessor, each carrying
  a ≤2-line "zero-trap intentional, cites the real consumer site" comment (fails-151) so the next sweep
  doesn't "fix" them into a hang. A blanket swap silently un-clamps those and widens the blast radius.
- **Evidence**: `services/xstockstrat-ingest/app/config/watcher.py` (route `max_retry_attempts`/
  `dedup_window_hours`, leave `max_concurrent_*` at `servicer.py:191`/`:519`); `ConfigValue` oneof
  `packages/proto/config/v1/config.proto:60-71` makes `HasField` legal; analysis precedent
  `xstockstrat-analysis/app/config/watcher.py:102,131`.
- **Rule it implies**: (a) route only the confirmed 0-meaningful keys through a present-aware accessor;
  annotate every intentional retention. (b) To make an INLINE config-consumer expression RED-provable
  without driving a slow loop (e.g. a `2**attempt` retry backoff), extract it into a named seam that
  becomes the SOLE definition the loop consumes — not a parallel echo (that would re-open fails-074's
  vacuous-green trap); prove wiring with the pre-existing loop tests. Reinforces C-08/P-06, no new ID.

### 2026-09-04 — 171-fix-agent-trading-mode-otel-attr — design
- **Pattern**: A comment-audit item filed as a single-service defect can be a **fleet-wide convention** —
  recon before assuming scope. Here `trading_mode` was flagged as an agent-only stale OTel attribute but
  is emitted identically by all 12 telemetry modules and is redundant with `deployment.environment` 1:1
  in every deploy target. Agent-only "fixing" it creates divergence; the honest fix is fleet-wide or none.
  Also: a removed **OTel resource attribute**'s real consumers are **out-of-repo** Grafana dashboards/alerts
  (grep clears only in-repo dashboards/collector config) — an unavoidable blind spot (fails-1638 analog);
  record it as an examined, accepted residual, de-risked here by `OTEL_ENABLED=false` in both `.do` specs.
- **Evidence**: 12 `**/telemetry.{py,ts},**/otel.go` emit it; `.do/app.yaml:31`/`.do/app.dev.yaml:31`
  (env↔mode 1:1, OTEL off); `packages/otel/dashboards/README.md:40` the only in-repo reference.
- **Rule it implies**: for a "stale attribute/label" bug, grep the fleet for the same emission before
  scoping to one service, and treat out-of-repo observability consumers as an examined residual, not a
  grep-clean all-clear. Reinforces P-03, no new ID.

### 2026-09-04 — 175-fix-dead-code-cleanup-batch — design
- **Pattern**: For a **pure-deletion** feature, three traps recur and each has a cheap guard. (1) A
  "dedicated test" is often a FUNCTION inside a SHARED test file — deleting the *file* nukes live
  regressions. Verify with `grep -c '^func Test'` (here config_test.go held 7/9/15 funcs); the step
  must say "delete the `TestX` function," never the file. (2) The AC "X no longer exists" has NO
  build-RED (a pre-deletion tree is fully green) — the honest RED→GREEN is a **construct-scoped**
  presence assertion (`grep 'func getEnvBool'`, `git ls-files '*/propagation.ts'` empty), living as a
  named `**Covers**: AC-N` impl-spec step, NOT a permanent CI guard (overbuild) and NOT "recorded in
  context.md" (C-15 wants a re-run step). (3) A doc pattern's **"Reference store"** cite (here
  `header-propagation.md:123` → ledger `propagation.ts` + snippet) is a teardown target the deletion
  orphans — recon must list it or `/sdd-spec` misses it (fails-670).
- **Also**: a **`@types/node` major bump** verifies ONLY via a real `tsc` (a service whose CI runs
  `node --experimental-strip-types --test` type-checks NOTHING — fails-021 — so gate on `pnpm build`,
  not `test`); a Next.js service's sole type gate is `next build` (a bare `tsc --noEmit` false-REDs
  because the `next` tsconfig plugin is LSP-only and `.next/types` exist only post-build — fails-155).
  And per-service `pnpm-lock.yaml` can be **vestigial**: check the Dockerfile's actual `COPY … pnpm-lock`
  source before regenerating or gating on them (here all leaf Dockerfiles use the ROOT lock).
- **Evidence**: config_test.go func counts (grep); ledger/identity `package.json` `build`=tsc vs
  `test`=strip-types; `xstockstrat-ui/next.config.js` (no `ignoreBuildErrors`); leaf `Dockerfile:13,17`
  (root lock + `--frozen-lockfile`); `header-propagation.md:123`/`:126-151`.
- **Rule it implies**: a deletion PR's AC discharge is `(construct-scoped presence RED→GREEN as a named
  step) + (the service's REAL compile gate)`; verify the compile gate and lockfile source per service,
  never assume. Reinforces C-08/C-15/P-06 and fails-021/110/155/670; no new ID.

### 2026-09-05 — analysis-concurrency-offload — perf
- **Lesson**: to parallelize a serial async fan-out or move a CPU core off the event loop with
  BYTE-FOR-BYTE output, two patterns paid off. (1) **Optional-semaphore evaluator**: add a
  `component_sem=None` param where `None ⇒ verbatim serial` and a semaphore ⇒ `asyncio.gather` under
  that bound, reassembling from the ORDER-PRESERVING gather result (gather keeps input order) so the
  concurrent path is identical regardless of completion order — no `return_exceptions` (keeps the
  serial per-item exception scope). (2) **Nested-closure CPU offload**: wrap an await-free core in a
  local `def _core(): …` and `await loop.run_in_executor(self._compute_executor, _core)` — the closure
  captures the prologue locals automatically, avoiding the error-prone explicit-param extraction the
  spec sketched, while keeping the core off the loop.
- **Evidence**: `evaluator.py` `evaluate_conditions_traced` branch; `servicer.py` `_backtest_symbol`/
  `_simulate_portfolio` `_core` closures; feature 176 Steps 4/10.
- **Rule it implies**: bound a parallel fan-out with a semaphore DISTINCT from any inner sem the tasks
  re-acquire (feature 176 `_candidates_sem` vs `_bars_fetch_sem`), or a self-reentry deadlocks; prove
  the offload with a peak-counter teeth test (exact bound, not an upper bound) + a head-of-line
  isolation test (a spinning core in the executor must not stall a concurrent reader). No new ID.

### 2026-09-05 — quote-fanout-batching — perf
- **Pattern**: Collapse a serial per-item fan-out (N gRPC or N DB calls) into a batch WITHOUT changing
  the response contract or losing the "missing ≠ zero" discipline. Three shapes landed: (1) an
  **additive batch RPC** mirroring an existing `*Multi` precedent, returning `repeated <Elem>`
  **self-keyed** on the element's own id (an absent item is omitted → null-not-zero, no
  `map<>` needed, buf-breaking-safe); (2) a cache-first batch service method = one batched repo read
  (`DISTINCT ON (key) ... ORDER BY key, ts DESC` over the *existing* per-key index — no migration) +
  one upstream fetch for the cold remainder **coalesced under a `singleflight.Group` keyed on the
  sorted cold set** (concurrent callers share one fetch); (3) a `WHERE key = ANY($1::uuid[])` +
  `ORDER BY key, sub` read that replaces a 1+N loop, grouped into `map[key][]row` preserving per-key
  order. Consumer side: one helper that batches then re-keys by id, where a whole-call RPC error
  returns an empty map so every item is "missing" — the same neutral outcome as N failing singular
  calls (never a fabricated zero).
- **Evidence**: `marketdata.proto` `GetLatestQuotes`; `marketdata_repo.go` `GetLatestQuotesBatch`,
  `marketdata_service.go` `GetLatestQuotes` (+`quoteSingleflight`); `portfolio_service.go`
  `latestQuotesFor` (4 sites); `watchlist_repo.go` `bindingsByWatchlist`; feature 178 Steps 3/5/7.
- **Rule it implies**: (a) batch by mirroring the closest existing `*Multi`/`ANY` precedent, not a new
  shape; (b) a batched "latest per key" repo read is a NEW method (`DISTINCT ON`), never a `LIMIT`ed
  clone of the singular `... LIMIT 1`; (c) key single-flight on the SORTED cold SET so it actually
  coalesces; (d) preserve any per-site formula byte-identical + add a cross-path parity test (PR#735
  scar); (e) for the offline test, a concrete `*pgxpool.Pool` field blocks pgxmock — add the mockable
  `queryRower` seam (as PortfolioRepo already did) rather than a live DB. No new ID.

### 2026-09-05 — ui-resume-halted-account — reuse
- **Pattern**: Adding a confirm-gated privileged row action reuses the canonical `RowActionsMenu`
  (admin-gated action + reason-surfacing `AlertDialog`) rather than a bespoke button. Two e2e
  consequences to plan for: the dropdown stays *mounted* through the confirm flow (Radix
  `onSelect` `preventDefault`), so (a) the halt reason renders in both the dialog and the row behind
  it — scope reason assertions to `getByRole('alertdialog')` to avoid a strict-mode dup; and (b)
  re-opening the row menu after confirm must `Escape`-reset first or the trigger click deadlocks
  against the still-open menu.
- **Evidence**: `services/xstockstrat-ui/src/components/shared/RowActionsMenu.tsx:90-100`;
  `services/xstockstrat-ui/e2e/trader/account-resume.spec.ts` @AC-3/@AC-6; feature 179 Deviation Log.
- **Rule it implies**: reuse `RowActionsMenu` for confirm-gated row actions (C-17); when e2e-testing
  one, scope dialog assertions and reset the menu between interactions — no new Constitution ID.

### 2026-09-05 — ui-resume-halted-account — design
- **Pattern**: An "optimistic clear then refetch" UI mutation reads cleanest as a full-replace context
  mutator (`applyAccountUpdate`, fail-loud on a missing id) fed by the *authoritative* server response,
  followed by a background `refreshAccounts()`. The e2e mock should echo the requested id back mutated
  so the optimistic path is actually exercised, not masked by the refetch.
- **Evidence**: `services/xstockstrat-ui/src/context/AccountContext.tsx` `applyAccountUpdate`;
  `services/xstockstrat-ui/src/components/trader/accountShared.tsx` `handleResume`;
  `services/xstockstrat-ui/e2e/mock-backend.ts` `resumeAccount` (id echo).
- **Rule it implies**: drive an optimistic-then-refetch mutation from the server response, and make the
  mock echo identity so the optimistic frame is under test — no new ID.

### 2026-09-05 — readiness-caching-poll-discipline — perf
- **Pattern**: Cache a decide-surface read WITHOUT ever presenting stale-as-fresh by keying the cache
  entry on the *inputs that must invalidate it* and carrying an explicit `computed_at`. Three shapes
  landed: (1) a per-`(user,strategy,rule,symbol)` FAST/SLOW cache keyed on the **definition
  fingerprint + `bar_epoch`** (`max(evaluated, benchmark)` last-bar) so a FAST hit is byte-identical
  to a fresh compute and a new bar always busts it — never a slow-path `bar_epoch` reuse (a same-
  `time.seconds` intraday 1d update must re-evaluate); (2) a **dedicated compute-state table** (not an
  in-band queue sentinel — the sentinel is eaten by the read's conviction floor and re-kicks every
  poll) that stamps a short TTL only on an **empty** compute, gating redundant recompute while a
  background self-heal covers empty→non-empty; (3) a **success-only** process-lifetime memo for
  read-time live enrichment (a failed/unavailable fetch is never cached, so it drops within the TTL).
  The response `computed_at` = the **oldest** served row's stamp (never fresher than its oldest input).
- **Evidence**: `analysis/app/repositories/{readiness_cache,opportunity_compute_state}.py`; migrations
  `022`/`023`; `servicer.py` `EvaluateReadiness` FAST/SLOW, `_replace_and_stamp_compute_state` (the
  three empty `replace_for_user` sites), `_enrich_opportunities_live` memo; feature 177 Steps 6/8/10.
- **Rule it implies**: when caching a recompute-on-read surface, (a) key the entry on every input that
  must invalidate it (fingerprint + freshest-bar epoch), not wall-clock alone; (b) prefer a dedicated
  state table over an in-band sentinel whenever a read-side filter would hide the sentinel; (c)
  memoize live values **success-only**; (d) always surface an oldest-of `computed_at` so no consumer
  can read the response as fresher than its stalest input. Client mirror: a per-query `staleTime`
  (never a `QueryClient` default — a default forces a whole-list refetch). No new ID.

### 2026-09-05 — watchlist-readiness-precompute — design
- **Pattern**: When a "pre-warm a cache in the background" feature is proposed, the decisive question
  is not *which loop* hosts it but *whether the host loop already fetches the exact keys the reader
  reads*. Here the live loop looked like a free host (it evaluates the same live strategies), but it
  fetches each strategy's **resolved universe** (`allowlist OR (watchlist ∪ held ∪ signals) − denied`,
  `live_loop.py:103-105`), which is neither a subset nor a superset of the watchlist-bound pairs the
  overlay reads — allowlist-override strategies yield **0%** binding coverage. "Reuse the bars the
  loop already has" collapsed under a re-grep. Verify the host's actual key set against the reader's
  key set before trading a dedicated loop away for "free" reuse.
- **Pattern**: A cross-path cache whose freshness must survive a shared gate is safest when the
  bust condition is **data-derived (a stored `bar_epoch` vs the latest bar), not time-derived (TTL)**.
  A per-origin `valid_until` policy under one gate creates two silent freshness semantics on one
  table (a C-16 dishonesty); moving the bust into one pure `is_fresh(row, now, latest_epoch)`
  predicate shared by every read path keeps a single honest semantic and confines the change to a
  reviewable unit. (feature 180 — bar_epoch-aware FAST gate over feature 177's `servicer.py:2780`.)
- **Evidence**: `docs/roadmap/features/180-watchlist-readiness-precompute/design.md` §§ Chosen
  Approach, Option A vs B, @AC-2 reconciliation; `services/xstockstrat-analysis/app/engine/live_loop.py:103-105,341-347`;
  `services/xstockstrat-analysis/app/handlers/servicer.py:2780,2786-2818`.

### 2026-09-05 — watchlist-readiness-precompute — execute
- **Pattern**: A background pre-warm loop and its interactive read path stay honest when they share
  ONE compute unit and ONE freshness predicate. Extracting the SLOW `EvaluateReadiness` body into
  `app/services/readiness.py` (`compute_readiness_row` + pure `is_readiness_row_fresh`) let the new
  `run_readiness_materializer_forever` loop produce byte-identical rows and let the FAST gate become
  `bar_epoch`-aware for both origins with no two-policies-per-table risk — the modularization the
  operator asked for, and the cheapest correctness guarantee (feature 180, Steps 1/3/5).
- **Pattern**: Before adding a "new" helper a spec calls for, grep the target service — feature 180's
  Step 5 was specced to add `_drain_watchlist_bindings`, but the servicer already had exactly that
  method (built for `_compute_opportunities`); reusing it avoided a duplicate. The spec's D-1
  correction (that `live_loop._drain_watchlist` discards `strategy_id`) was right about the *live_loop*
  method but missed the servicer's own binding-aware drain.
- **Evidence**: `services/xstockstrat-analysis/app/services/readiness.py`;
  `app/handlers/servicer.py` (`_readiness_materializer_tick`, `_drain_watchlist_bindings` reuse,
  FAST gate); `docs/roadmap/features/180-watchlist-readiness-precompute/implementation-spec.md` Deviation Log.

### 2026-09-06 — mcp-user-profile-roles — design
- **Pattern**: The hand-maintained-projection parity guard (mirror of `test_backtest_view.py`'s `DESCRIPTOR.fields_by_name` check) has a **TS-service analog** for services whose runtime stub is ts-proto (which has NO field reflection): reflect via **protobuf-es v2** instead — import `<Msg>Schema` from the `_pb` module (`protoc-gen-es` is already generated per `packages/proto/buf.gen.yaml`; `@bufbuild/protobuf` is a dep) and assert `<Msg>Schema.fields.map(f => f.localName)` (camelCase) equals the emitted key set of the row→proto mapper. The mapper must emit every field unconditionally (`x ?? undefined`, never conditional-spread) or the key-set assertion becomes row-dependent. Mild dual-flavor indirection: the service serializes via ts-proto while the guard reflects via protobuf-es, but both derive from the same `.proto`.
- **Evidence**: feature 183 design.md § Chosen Approach (step 2 test plan); `packages/proto/buf.gen.yaml:35` (protoc-gen-es); `services/xstockstrat-identity/package.json:20` (`@bufbuild/protobuf`); Python precedent `services/xstockstrat-agent/tests/test_backtest_view.py:189`.
- **Rule it implies**: a hand-maintained proto projection in a TS/Node service must be pinned by a protobuf-es schema-reflection parity test (the ts-proto stub cannot back one) — extends the F-12/RC-1 "pin projections with a parity test" lesson across languages.

## 2026-09-06 — config write-bounds are write-path only (feature 182)

- **Pattern**: Registering a `SCALAR_BOUNDS_REGISTRY` entry for a config key rejects only out-of-range
  future `SetConfig` writes (`configServiceImpl.ts` write edge) and touches **no read path** — so
  adding bounds does NOT break a "no-runtime-behavior-change" registration contract. A design that
  defers bounds "to stay no-behavior-change" is miscalibrated: the behavior-change fear belongs to the
  *seeded value* (seed == code default = no change), not to the bounds.
- **Rule it implies**: when a feature makes a numeric operational key operator-editable (seeding it so
  config-ui can show it), evaluate write-bounds on their own merits (footgun exposure), not against the
  no-behavior-change contract. Two footgun classes to check at the reader: a `max(1,…)` clamp guards
  only the low side (upper is still an operator lever — e.g. `max_concurrent_bars_fetches` re-opening
  the feature-141 SEV-2), and a key fed to a scheduler/`seconds_until_hour_utc` may have **no** clamp
  (`refresh_hour_utc`). Bound the upper side in the registry, keyed on the FULL dotted key path.
- **Evidence**: `services/xstockstrat-config/src/grpc/configServiceImpl.ts:98-103` (float-only registry
  today — int support is the open verify for a new int-key bound);
  `services/xstockstrat-analysis/app/handlers/servicer.py:454` (`get_int` + low-only `max(1,…)`), `:4075`
  (`refresh_hour_utc`, no clamp); feature 182 design.md.

## 2026-09-07 — config write-bound lower edge is a getter-semantics decision (feature 184)

- **Pattern**: The *lower* bound of a `SCALAR_BOUNDS_REGISTRY` entry is not a free choice — it must be
  read off how the consuming service reads the key. Three cases: (1) a `get_int_present`/`get_float_present`
  reader (HasField) honors a stored `0` as a real value, so a bound that excludes `0` silently makes a
  currently-settable value unsettable = a C-16 regression (needs sign-off) — use lower `0`; (2) a
  zero-trap `get_int`/`get_float` reader (`v.int_val or default`) already collapses a stored `0` to the
  code default, so lower `1` is correct and *documents* that `0` is intentionally unreachable; (3) a
  spec/`@AC` may mandate a lower edge (e.g. a weight `[0,1]`) that overrides (1)/(2). A bounded key whose
  lower edge is a legitimate value (`refresh_hour_utc=0`=midnight) needs its **own** `@AC` asserting that
  value is ACCEPTED — a rejection-only acceptance set leaves the whole lower-bound split unverified (C-15).
- **Rule it implies**: before bounding a numeric config key, read its getter; pick the lower bound per the
  three cases above; and for any bounded key whose lower edge is a documented value, add an @AC that the
  edge is accepted, not just an out-of-range rejection. Also: bound only keys with a cited failure mode or
  precedent (Behavior #2) — under-bounding is a one-line registry edit to reverse, an unjustified ceiling
  is a latent regression; and do not bound a key read by *two* loops (shared reader) unless the single
  bound is sane for both consumers.
- **Evidence**: feature 184 design.md § Bounds registry growth + Rejected Alternatives;
  `docs/roadmap/features/184-opportunity-config-operability/recon.md:94,99`;
  `services/xstockstrat-config/src/grpc/configServiceImpl.ts:100,118-120`; acceptance.feature @AC-8.

## 2026-09-07 — opportunity-compute-robustness — design (feature 185)

- **Pattern**: On a data-source (marketdata) outage, the SCALABLE self-heal for cached per-symbol rows is a
  read-time, cooldown-gated, per-symbol SURGICAL recompute (re-fetch + re-evaluate ONLY the down symbols,
  UPDATE-in-place heal-only, re-stamp unconditionally) — NOT a full-universe recompute per affected user.
  Full-recompute-on-read during an outage is a retry-amplification/thundering-herd (N users × full-universe
  fetches every cooldown) that re-creates the exact multi-user pressure of the feature-141 SEV-2. Bound the
  retry footprint to what actually failed.
- **Rule it implies**: a "retry harder" recovery must scale DOWN its footprint during the dependency outage
  that triggered it (per-symbol, cooldown-gated, deduped), and must restore ALL derived ranking inputs on
  heal (re-drain signals — never leave a computed axis dishonestly zeroed, P-03), UPDATE-in-place heal-only
  to honor the whole-user-replace invariant (no resurrection), and add a unique ORDER BY tiebreak before any
  partial re-INSERT/UPDATE (offset paging dups/skips otherwise). Reuse the existing background semaphore
  bucket rather than minting a third independent [1,5] bars-fetch sem (three sum to 15 > the marketdata pool
  ceiling of 5 = SEV-2 re-open).
- **Evidence**: feature 185 design.md §FR-3/FR-5 + Rejected Alternatives; `services/xstockstrat-analysis/app/repositories/opportunities.py:44-46,107,114`; `app/handlers/servicer.py:448-456,3492-3512,3841-3857`; ledger fails 141/1547.

### 2026-09-09 — opportunities-latency-fix — design
- **Pattern**: For batch queries over TimescaleDB hypertables that need a per-symbol row LIMIT, use `CROSS JOIN LATERAL (SELECT ... WHERE symbol = s.sym ... LIMIT $N) b` with `unnest($1::text[])` — the LATERAL pushes the LIMIT into the per-symbol index scan, while the hypertable's time-based partitioning means lock count is bounded by chunk count (~14 for a 400-day range on 30-day chunks), NOT by symbol count. This avoids the ROW_NUMBER alternative (materializes all rows before filtering) and the flat `WHERE symbol = ANY($1)` without LIMIT (unbounded rows).
- **Evidence**: feature 183 design.md § Step 2; `services/xstockstrat-marketdata/migrations/001_marketdata_hypertables.up.sql:31-32` (index `(symbol, time DESC)`); `docs/runbooks/ohlcv-lock-budget-tuning.md` (`max_locks_per_transaction = 1024`).
- **Rule it implies**: prefer LATERAL JOIN over ROW_NUMBER for per-group LIMIT queries on TimescaleDB hypertables; reserve ROW_NUMBER for cases needing exactly 1 row/group (e.g. prev daily close).

### 2026-09-09 — 168-fundamentals-blend-universe — design
- **Pattern**: Per-strategy universe-override as a conditional branch inside the shared `_run_cycle` loop — force-run a strategy on exactly the qualifying universe while excluding it from every other symbol — rather than a parallel loop (which duplicates fair-share rotation, DRY violation) or a global/platform strategy (which abandons the per-user ownership model). Fundamentals universe resolved once per cycle (platform-global data makes per-user resolution wasteful and a pacing/F-06 violation).
- **Evidence**: `services/xstockstrat-analysis/app/handlers/servicer.py` (`_run_cycle` universe-override branch); feature 168 design.md.
- **Rule it implies**: when a specific strategy needs a derived sub-universe, implement as a conditional branch in the shared orchestration loop, resolving the universe once per cycle; a parallel loop is a DRY violation and per-user fan-out violates pacing (F-06).

### 2026-09-09 — 168-fundamentals-blend-universe — reuse
- **Pattern**: `get_bool`'s `HasField("bool_val")` on proto3 `optional bool` means explicit `false` is honored, distinct from "not set." This makes boolean config keys safe for kill-switches — setting to `false` disables the feature, and the `HasField` presence gate prevents fallback to default.
- **Evidence**: `services/xstockstrat-analysis/app/config/watcher.py` (`get_bool` accessor); feature 168 design.md.
- **Rule it implies**: for any boolean config key intended as a kill-switch, use `HasField("bool_val")` presence gating to distinguish explicit `false` from unset; reinforces the zero-trap pattern (insights-069).

### 2026-09-09 — 169-mcp-get-positions-tools — design
- **Pattern**: Consolidate an old client method into the new one (rename+extend) rather than adding a second wrapper, to avoid a dual-path divergence trap (C-10(b)). First proactive C-10(b) application.
- **Evidence**: `services/xstockstrat-agent/app/clients/portfolio_client.py` (legacy `list_account_positions` consolidated into paginated `list_positions`); feature 169 design.md.
- **Rule it implies**: when adding a new client method that subsumes an existing one, consolidate (rename+extend) rather than adding alongside; a second wrapper creates a dual-path that future callers will pick the wrong one from.

### 2026-09-09 — 169-resume-halted-account — reuse
- **Pattern**: `WithPropagationData` test helper injects `x-user-id`, `x-access-scope`, and `x-trace-id` into a Go `context.Context` for handler-level testing without requiring the full middleware chain.
- **Evidence**: `services/xstockstrat-trading/internal/service/trading_test.go` (WithPropagationData); feature 169 implementation.
- **Rule it implies**: for Go handler tests that need header-propagated values, use this helper instead of constructing raw metadata; it matches the production middleware's key format.

### 2026-09-09 — 169-resume-halted-account — reuse
- **Pattern**: `requireAdminScope` is the first Go-native `ADMIN_SCOPE=0x04` bitmask check, providing admin-only authorization for RPCs without requiring a separate auth middleware.
- **Evidence**: `services/xstockstrat-trading/internal/service/authz.go` (requireAdminScope); feature 169 implementation.
- **Rule it implies**: reuse `requireAdminScope` for future admin-only Go RPCs; the bitmask pattern is extensible to other scope levels.

### 2026-09-09 — 170-watchlist-bulk-default-strategy — reuse
- **Pattern**: Playwright `waitForRequest` must use `endsWith('.ServiceName/MethodName')` for Connect-RPC paths — the path delimiter is a **dot** before the service name (e.g. `.xstockstrat.portfolio.v1.PortfolioService/BulkReassignStrategy`), not a slash.
- **Evidence**: feature 170 e2e tests; `services/xstockstrat-ui/e2e/` Playwright fixtures.
- **Rule it implies**: when intercepting Connect-RPC requests in Playwright, always match on the dot-delimited fully-qualified service name; a slash-delimited `ServiceName/Method` pattern silently never matches. Same family as fails.md:2187-2192 (feature 167).

### 2026-09-09 — 172-fix-portfolio-max-drawdown-unenforced — design
- **Pattern**: When recon advertises a fix as "cheap because column X already exists," verify that the **writer** of X encodes the quantity the name implies — a column named `equity` in one table was cashless mark-to-market, not account equity. The "cheap" cost estimate was an artifact of the wrong column; the correct basis required a new migration, turning a SEV-3 one-liner into a medium change.
- **Evidence**: `services/xstockstrat-portfolio/internal/service/portfolio_service.go:706` (`cash=0` hardcoded in snapshot writer) vs `internal/repository/portfolio_repo.go:376-398` (broker-authoritative `account_balances.equity`); feature 172 design.md R1 adversary.
- **Rule it implies**: a "cheap because we can reuse X" scope estimate is only as good as verifying X's writer — read the write site, not just the column name. Reinforces C-01/P-03.

### 2026-09-09 — 172-fix-portfolio-max-drawdown-unenforced — design
- **Pattern**: For a per-entity risk control on an entity-keyed table, prefer per-entity grain over cross-entity aggregation — SUM inflates drawdown via peak-timing skew (`sum-of-per-entity-peaks >= peak-of-summed-equity` when entities peak at different times), reintroducing the false-positive class the fix exists to prevent.
- **Evidence**: feature 172 design.md R2; `services/xstockstrat-portfolio/internal/service/portfolio_service.go` (per-account `evaluateDrawdowns`).
- **Rule it implies**: default to per-entity grain for entity-keyed risk controls; cross-entity aggregation is safe only when peaks are synchronized.

### 2026-09-09 — 174-fix-config-watcher-client-id — design
- **Pattern**: When testing a config/request-builder fix, prefer a whole-request wire-object seam (`_build_watch_request() -> ProtoMessage`) over a string-source seam (`_client_id() -> str`). The wire-object seam catches a future inline revert that re-hardcodes a value directly on the request construction — a str-source seam stays green because it asserts the accessor, not the call site.
- **Evidence**: feature 174 design.md:31-34; R1 adversary feedback on fails-074 trap.
- **Rule it implies**: for any test guarding a request-field value, assert the built request object, not the intermediate variable. Reinforces C-08/P-06 (non-vacuous).

### 2026-09-16 — readiness-caching-poll-discipline — design
- **Pattern**: Cache-invalidation over daily (1d) bars must key on the *observed* newest bar time across every input series including the benchmark — `bar_epoch = max(evaluated newest, benchmark newest)`. A wall-clock epoch or a same-`time.seconds` JSON reuse both serve stale-as-fresh, because a current-day 1d bar mutates in place (moving OHLC, identical `time.seconds`) until session close.
- **Evidence**: feature 177 (archived) context.md Archive Synthesis; ROUND 1/2/3 objections; `services/xstockstrat-analysis/app/services/readiness.py`.
- **Rule it implies**: for any bar-derived cache, invalidate on the max observed bar time across all input series, never on wall-clock — candidate ANALYSIS-* freshness invariant.

### 2026-09-16 — readiness-caching-poll-discipline — perf
- **Pattern**: Fast-path-only caching (a `valid_until` gate that skips fetch+evaluate) delivered the entire win; the tempting slow-path CPU-trace reuse ("if fingerprint+epoch match, reuse persisted JSON") was a false economy that reintroduced a correctness hole on the in-place-updating 1d bar.
- **Evidence**: feature 177 (archived) context.md Archive Synthesis; ROUND 3 obj-1.
- **Rule it implies**: cache the expensive I/O path, not the cheap pure-CPU recompute — a reuse that saves only CPU rarely justifies the staleness risk.

### 2026-09-16 — readiness-caching-poll-discipline — ordering
- **Pattern**: A served-stale window must be server-bounded below the data's own refresh cadence (`stale_after_seconds < 86400` for 1d bars), enforced at the `SetConfig` write edge via `SCALAR_BOUNDS_REGISTRY`, so a stale serve can never outlive a new bar.
- **Evidence**: feature 177 (archived) context.md Archive Synthesis; `services/xstockstrat-config/src/grpc/configServiceImpl.ts` SCALAR_BOUNDS_REGISTRY.
- **Rule it implies**: bound any staleness/SWR window strictly below the underlying data cadence, enforced at config write, not just documented.

### 2026-09-16 — readiness-caching-poll-discipline — reuse
- **Pattern**: New per-user materialized caches should mirror the existing `OpportunitiesRepository` + migration-011 stack (`read_many`/`upsert_many`, `computed_at`/`valid_until`, fire-and-forget single-flight kick) rather than invent a new SWR mechanism.
- **Evidence**: feature 177 (archived) context.md Archive Synthesis; migration 022_readiness_cache.
- **Rule it implies**: prefer extending the established materialize-on-read SWR template for analysis caches.

### 2026-09-16 — readiness-caching-poll-discipline — design
- **Pattern**: Client freshness must be a per-query `staleTime`, never a `QueryClient` default — a default forces a whole-list refetch and breaks a sibling feature's single-row-patch guarantee (@AC-6/feature-167).
- **Evidence**: feature 177 (archived) context.md Archive Synthesis; `services/xstockstrat-ui` readiness hooks.
- **Rule it implies**: scope React-Query `staleTime` per query when a list patches rows individually.

### 2026-09-16 — quote-fanout-batching — design
- **Pattern**: When batching an N+1 read whose serial version has per-item guards, the batch symbol set is NOT uniform across call sites — `enrichPositions` batches only `CurrentPrice==0` positions (broker mark-to-market is authoritative), while the unconditional loops batch the full set. Collect the exact serial-guarded subset per site.
- **Evidence**: feature 178 (archived) context.md Archive Synthesis; `services/xstockstrat-portfolio` enrich sites.
- **Rule it implies**: a batch refactor must reproduce each call site's *pre-fetch* filter, not just its post-fetch loop.

### 2026-09-16 — quote-fanout-batching — design
- **Pattern**: A set-keyed singleflight (key = sorted-joined cold set) is a legitimate partial-coalescing scope cut when an upstream warm-cache keeps cold sets tiny; it coalesces only identical cold sets and does NOT cover overlapping-but-unequal sets. Document the uncovered case and name per-symbol fan-in as the deferred alternative.
- **Evidence**: feature 178 (archived) context.md Archive Synthesis; `services/xstockstrat-marketdata` GetLatestQuotes cold path.
- **Rule it implies**: record singleflight keying granularity and its uncovered case explicitly, tied to the cache assumption that justifies it.

### 2026-09-16 — quote-fanout-batching — reuse
- **Pattern**: A latest-per-symbol batch read is `DISTINCT ON (symbol) … ORDER BY symbol, time DESC` riding an existing `(symbol, time DESC)` composite index — index-shaped, no sort, no new migration. It is NOT a generalization of the singular `WHERE symbol=$1 … LIMIT 1`.
- **Evidence**: feature 178 (archived) context.md Archive Synthesis; migration 001_marketdata_hypertables.up.sql (idx_quotes_symbol_time).
- **Rule it implies**: before writing a migration for a batch read, check whether an existing composite index already shapes a `DISTINCT ON`.

### 2026-09-16 — ui-resume-halted-account — design
- **Pattern**: Optimistic full-replace + fail-loud from the mutation RPC's returned entity, then a background refetch — closes a swallowed-`catch{}` refetch so the UI clear stands even if the refetch fails. Safe only because the response is always a complete record and the context replaces objects wholesale.
- **Evidence**: feature 179 (archived) context.md Archive Synthesis; `applyAccountUpdate`, `trading.go:2651`.
- **Rule it implies**: when a mutation RPC returns the full updated entity, apply it optimistically with fail-loud on a missing id rather than trusting a fire-and-forget refetch.

### 2026-09-16 — ui-resume-halted-account — design
- **Pattern**: Pick a semantic badge token by collision-avoidance, not just meaning — `warning`/amber for "halted" to keep it distinct from two existing red badges (`destructive` credential + `RECONCILIATION` `role:'sell'`) on the same surface; distinctness = icon + label + color.
- **Evidence**: feature 179 (archived) context.md Archive Synthesis.
- **Rule it implies**: before reusing a status color, inventory the other badges on the same surface to avoid a same-color pile-up that erases the "distinct marker" intent (relates to C-17).

### 2026-09-16 — ui-resume-halted-account — design
- **Pattern**: Render a status indicator in the unconditional block but gate the mutating action — the indicator survives orthogonal state (`halted && !isActive`, a deregistered-while-halted row) while the action stays correctly `isActive`-gated. Rests on the verified `trading.go:2720` contract that `DeregisterBrokerAccountSvc` clears `is_active` without clearing `halted`.
- **Evidence**: feature 179 (archived) context.md Archive Synthesis; `accountShared.tsx`.
- **Rule it implies**: place read-only status where it survives lifecycle deregistration; gate only the action that mutates live state.

### 2026-09-16 — watchlist-readiness-precompute — design
- **Pattern**: A materialized-cache correctness argument that leans on a platform granularity assumption ("benchmark-newer edge self-heals at the next daily bar") must record that assumption *as* the invariant, not just its consequence — the whole `bar_epoch = max(symbol, benchmark)` gate is sound only because bars are 1d. Post-deletion the stamped epoch reads as an unexplained choice.
- **Evidence**: feature 180 (archived) context.md Archive Synthesis; `servicer.py` readiness materializer.
- **Rule it implies**: when a cache-freshness proof depends on a platform-wide granularity (bar interval, poll floor), state the dependency at the predicate so an intraday-bar migration surfaces it. (Extends the same feature's insights.md:3046-3078; ANALYSIS-* context-constitution candidate.)

### 2026-09-16 — watchlist-readiness-list-ux — design
- **Pattern**: When a read-shape/UI feature uncovers a latent correctness bug in a *shared* compute path, surface it as an explicit operator-approved scope deviation rather than silently fixing it or forcing an out-of-scope workaround. The `bar_epoch=-1` sentinel corrected an infinite-`PENDING` trap latent in shipped features 177/180 and landed with same-PR re-verification of 177 @AC-1/@AC-2.
- **Evidence**: feature 181 (archived) context.md Archive Synthesis; `app/services/readiness.py` compute seam.
- **Rule it implies**: a behavior change to a compute path shared by other shipped features requires explicit operator sign-off (C-11/P-03) recorded in context.md AND same-PR regression re-verification of the sibling features' @ACs.

### 2026-09-16 — watchlist-readiness-list-ux — design
- **Pattern**: A new decorating query must live on its own React Query key (`['watchlistReadiness',…]`), disjoint from the sibling feature's cache (`['watchlists']`), and add no `invalidateQueries` on it — preserving feature-167's targeted single-row cache patch (@AC-6).
- **Evidence**: feature 181 (archived) context.md Archive Synthesis; `useWatchlistReadiness.ts`.
- **Rule it implies**: layer a new query on a disjoint key over an existing cache rather than re-keying/invalidating it when a sibling feature guarantees no-full-refetch.

### 2026-09-16 — watchlist-readiness-list-ux — design
- **Pattern**: Compute a polling "keep-alive" predicate from the *rendered* (binding⋈readiness) rows, not from the decorating response alone — otherwise a row added via a mutation that only touches the *other* cache has no readiness entry, is never polled, and hangs on Skeleton forever.
- **Evidence**: feature 181 (archived) context.md Archive Synthesis; `WatchlistReadiness.tsx`.
- **Rule it implies**: poll-alive/loading predicates for a joined view must be derived from the joined render state, not one of the two sources.

### 2026-09-16 — readiness-materializer-config-keys — design
- **Pattern**: Registering config keys for config-ui editability can safely add server-side write-bounds without breaking a "no-behavior-change" contract, because `SCALAR_BOUNDS_REGISTRY` bounds fire only at the `SetConfig` write edge and touch no read path. Use it to gate an operator-editable numeric key that maps to a known operational risk (here `max_concurrent_bars_fetches`, the feature-141 SEV-2 pool-exhaustion lever; and `refresh_hour_utc`, which has no reader-side clamp).
- **Evidence**: feature 182 (archived) context.md Archive Synthesis; `services/xstockstrat-config/src/grpc/configServiceImpl.ts` SCALAR_BOUNDS_REGISTRY; migration 027.
- **Rule it implies**: when a seed migration makes a numeric tuning key operator-editable, add write-bounds in the same feature if the key has any operational blast radius — bounds are write-path-only so they don't violate no-behavior-change.

### 2026-09-16 — readiness-materializer-config-keys — design
- **Pattern**: When one registry/lookup must serve two incompatible config `key`-column conventions (namespace-stripped vs full-dotted), a two-operand fallback lookup (`registry[key] ?? registry[${ns}.${key}]`) bridges both without migrating existing rows or double-prefixing new ones.
- **Evidence**: feature 182 (archived) context.md Archive Synthesis; `lookupScalarBounds` in `configServiceImpl.ts`.
- **Rule it implies**: a config-path-keyed lookup should resolve both the bare and full-dotted key forms rather than assume one convention.

### 2026-09-16 — mcp-user-profile-roles — design
- **Pattern**: When a self-scoped RPC needs an admin cross-user counterpart, add *additive* admin RPCs with a body `user_id` selector and pay DRY below the tool boundary (shared row→proto mapper, SELECT, SET-builder), rather than overloading the self tool with a `target_user_id` arg — this keeps the two authz models (self via `x-user-id`, admin via scope + body selector) from mixing and preserves the self-tool's acceptance guarantees.
- **Evidence**: feature 183 (archived) context.md Archive Synthesis; identity `AdminGetUserMetadata`/`AdminUpdateUserMetadata`.
- **Rule it implies**: admin-vs-self access divergence belongs at the RPC/tool boundary, not inside one overloaded handler (reinforces C-03: subject from `x-user-id`, never body).

### 2026-09-16 — mcp-user-profile-roles — design
- **Pattern**: A cross-language proto projection-parity guard must reflect fields via protobuf-es schema (`Schema.fields`), because ts-proto stubs expose no field reflection — pick the generated flavor that supports reflection for the guard.
- **Evidence**: feature 183 (archived) context.md Archive Synthesis (`UserMetadataSchema.fields`).
- **Rule it implies**: for any TS proto projection/parity test, use the protobuf-es flavor; a ts-proto stub cannot enumerate fields.

### 2026-09-16 — opportunity-config-operability — reuse
- **Pattern**: To run the config-ui Playwright e2e suite in the harness sandbox when the pinned browser build is missing, override `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH` to the provisioned build **and** set `CI=1` — the isCI path builds a prod server with a 30s per-test timeout, whereas dev-mode's 10s timeout dies on the cold SSR warmup compile. This is real e2e matching CI, not the `tsc`+lint last resort. (Recurred verbatim in feature 185 — one shared environment recipe.)
- **Evidence**: feature 184 (archived) context.md Archive Synthesis; also feature 185.
- **Rule it implies**: for sandbox e2e verification of `xstockstrat-ui`, prefer the `CI=1` prod-server path over dev-mode to avoid cold-compile timeouts.

### 2026-09-16 — opportunity-compute-robustness — design
- **Pattern**: New bars-fetch concurrency must join an *existing* background semaphore budget rather than add an independent `[1,5]` semaphore — the sum of all concurrent bars-fetch semaphores must stay ≤ the marketdata PgBouncer pool ceiling (5); three independent `[1,5]` sems = 15 re-opens the feature-141 SEV-2 pool exhaustion.
- **Evidence**: feature 185 (archived) context.md Archive Synthesis; FR-3 operator decision.
- **Rule it implies**: treat concurrent bars-fetch concurrency as one shared budget capped at the marketdata pool ceiling, not per-caller — propose as an ANALYSIS-* runtime invariant.

### 2026-09-16 — opportunity-compute-robustness — perf
- **Pattern**: Read-time recovery from a transient data outage is a per-symbol surgical UPDATE-in-place (heal-only, no resurrection of dropped keys), never a full recompute — a full re-run fanned out per user during an outage is a thundering-herd that recreates the feature-141 multi-user pressure.
- **Evidence**: feature 185 (archived) context.md Archive Synthesis; `replace_symbols` heal-only.
- **Rule it implies**: outage-recovery paths that fan out per user must bound their footprint to the failed subset, never re-run the full unit of work.

### 2026-09-16 — opportunity-compute-robustness — reuse
- **Pattern**: A compute-side marker riding existing `provenance` JSONB plus a bool derived at read (the `muted` → `data_unavailable` template) adds a distinct presentation state with no migration and survives the persistence round-trip.
- **Evidence**: feature 185 (archived) context.md Archive Synthesis; feature-131 `muted` precedent.
- **Rule it implies**: prefer a JSONB provenance marker + read-derived additive bool over a new column/enum for a binary presentation state.

### 2026-09-16 — fundamentals-blend-strategy-restrictions — design
- **Pattern**: Gate a protected/always-on resource by branching on its stable **identity** (`strategy_id == blend_id`), never on mutable enable/state flags — state-based folds and order-sensitive `elif`s both leave a fall-through hole where the resource re-enters the default path when the flag is off.
- **Evidence**: feature 186 (archived) context.md Archive Synthesis; analysis `live_loop.py` blend branch.
- **Rule it implies**: protected-resource execution guards branch on identity, not state — propose as an ANALYSIS-* runtime invariant.

### 2026-09-16 — fundamentals-blend-strategy-restrictions — reuse
- **Pattern**: Place a protected-resource guard **before** the ownership check (anti-IDOR ordering) so non-owners get `FAILED_PRECONDITION` rather than `PERMISSION_DENIED`; this existence leak is acceptable only because the protected ID is itself a config value, not a secret.
- **Evidence**: feature 186 (archived) context.md Archive Synthesis; recon.md:69.
- **Rule it implies**: guard-before-ownership is correct for config-identified protected resources; document the leak tradeoff at the guard.

### 2026-09-16 — agent-postgres-mcp — design
- **Pattern**: An MCP tool with no downstream gRPC service that re-checks scope must enforce the admin gate (`_caller_access_scope` + the `& 0x04` admin bit) *inside its own handler* — the delegate-to-backend pattern used by tools like `trigger_backfill`/`manage_signal_source` (which lean on a gRPC backend to re-enforce) does not apply and silently leaves the tool ungated if copied verbatim.
- **Evidence**: feature 169 (archived) context.md Archive Synthesis; recon.md:112; agent `app/tools.py` `db_*` handlers.
- **Rule it implies**: an agent-side-only MCP tool owns its own authorization gate — propose as an AGENT-* runtime invariant.

### 2026-09-16 — agent-postgres-mcp — design
- **Pattern**: When embedding a third-party co-process for safety-sensitive operations, push the safety boundary into layers you own (the Postgres role's privilege grants + an agent-side confirmation gate) rather than relying on the vendor binary's own restriction flag — this lets you run it "unrestricted" while keeping enforceable control at boundaries you can audit.
- **Evidence**: feature 169 (archived) context.md Archive Synthesis; product-spec.md § safety model.
- **Rule it implies**: never treat a vendor binary's built-in restriction mode as the only guardrail; own the privilege boundary.

### 2026-09-16 — opportunities-server-side-filters — design
- **Pattern**: A react-query value that is BOTH derived from a query result AND fed back into that query's `queryKey` (here a source-facet) oscillates if read live (`data.pages[0].x`): key change → data momentarily `undefined` → facet collapses to `[]` → key changes again → React #185 max-update-depth. Buffer it in component state hydrated by an effect that (a) returns early while the page-0 result is `undefined` (never resets to `[]` mid-refetch) and (b) writes only on a real element-wise change.
- **Evidence**: feature 190 (archived) context.md Archive Synthesis (React #185 render-loop deviation).
- **Rule it implies**: a query-derived value that also participates in its own queryKey must be state-buffered with an in-flight-undefined guard, never read live into dependent selectors.

### 2026-09-19 — 196-proto-deprecated-field-removal-program — design
- **Pattern**: On a **BSR-published** proto module governed by deprecate-don't-delete (PROTO-2, no `reserved`), the low-governance way to stop shipping a genuinely-dead field is **response-edge omission** — keep the `[deprecated=true]` field in the `.proto` (no `buf breaking`, no v1→v2, no BSR schema break) and stop *populating* it at the producer's response-serialization edge (the feature-194 read-edge pattern). It is **reversible** (re-populate is a one-line revert), unlike a schema removal which after `buf push` + number-reservation cannot be walked back for external clients.
- **Caveat that makes or breaks it**: it buys reversibility, **not** gate-freedom. Omitting a response field any external/BSR consumer still reads is a *silent* runtime break (empty string, no error), so it carries the same "prove no external reader" burden as removal. And a "response" edge is only safe if it is a **pure DB→proto read** — an Alpaca-fetch `Bar` (`marketdata client.go:142`) also feeds `InsertBars`→the `ohlcv.timeframe` DB column, so omitting the string there corrupts the store and breaks daily-bar queries (@AC-1/@AC-2/@AC-3). Verify each candidate edge is response-only (not also a persistence input) before classing it omittable.
- **Evidence**: feature 196 design.md/recon.md; `services/xstockstrat-marketdata/internal/alpaca/client.go:142` (excluded), `internal/repository/marketdata_repo.go:71,100,144`, `internal/alpaca/stream.go:247`; `services/xstockstrat-ingest/app/handlers/servicer.py:149`; `packages/proto/docs/context-constitution.md:20` (PROTO-2).
- **Rule it implies**: before "just stop sending the deprecated field," (1) confirm the edge is response-only, not a persistence/consumer input; (2) grep every consumer surface (incl. the TS BFF/UI and agent) for a string-vs-enum read (ledger `fails.md:168`/`:667`); (3) treat a published-module omission as a backward-compat change gated on external-consumer proof, reversible-but-not-free.

### 2026-09-19 — mcp-list-correlation-prompts — design
- **Pattern**: Guidance meant for a *wire-connected* MCP consumer agent must ride a channel the agent actually receives over the protocol, ranked by auto-reliability: (1) **tool descriptions** (docstrings, auto via `tools/list`, scoped per-tool), (2) **server `instructions`** (`MCPServer(instructions=…)` → emitted in the `initialize` result, seen by every client on connect — the only channel a fully-autonomous agent gets without inspecting tools or user-initiating a prompt), (3) **prompts** (`@server.prompt`; typically *user-initiated* in clients, so supplementary/discoverable, not guaranteed auto-consumed). A repo doc (`docs/runbooks/*.md`) is NOT a consumer channel — an agent cannot read the filesystem; it is only a C-10 maintainer parity copy.
- **Evidence**: feature 197 design.md § Chosen Approach (three-channel model); SDK-verified `MCPServer.__init__(instructions=…)` → `_lowlevel_server.create_initialization_options().instructions`; `services/xstockstrat-agent/app/main.py:63-66`, `:100-119` (`/api/tools` is tools-only).
- **Rule it implies**: when documenting cross-tool correlation/usage for MCP consumers, deliver via docstrings + server `instructions` (+ an optional prompt); treat runbooks as maintainer-only parity, and a parity test must assert each **correct per-tool key set** — never the union of all keys on every tool, which would force fabricated joins into docstrings.

### 2026-09-20 — opportunity-composite-score — design
- **Pattern**: To fuse an ordinal axis (e.g. the readiness `conviction`, explicitly "NOT a probability", `analysis.proto:555-557`) with a probability-like axis under an empirical-Bayes prior WITHOUT repeating the `fails.md:313` "ordinal-as-probability" trap: use the **identity map** on the ordinal + **declare the fused output an ordinal ranking device** (a proto doc-comment + a module invariant stating it is never a cardinal sizing/alert input), rather than inventing a false ordinal→probability rescale. A one-sided rescale (`0.5+0.5·x`) is worse than identity — it inflates the low end and discards discrimination. Two corollaries the debate proved: (1) the EB pseudo-count `k` MUST scale to the fusion's weight mass — a `k` inherited from a different fusion (feature-065's `shrinkage_days=250`, weights in trading-days) crushes the range when reused against dimensionless unit weights (k=4 vs Σw=2 caps a perfect score at 0.667; k=1 gives a usable [0.167,0.833]); (2) a direction/agreement discount should stay on the SAME aggregation basis as its sibling axis — multiplicative `max_agree·(1−max_conflict)` is MAX-consistent with `signal_axis` (`servicer.py:4094`), whereas a sum/count `(net+1)/2` fold re-introduces an incommensurable 0.5-neutral scale.
- **Evidence**: `docs/roadmap/features/199-opportunity-composite-score/design.md` (Chosen Approach + Rejected Alternatives); recon `servicer.py:5187-5210` (EB shape), `:4094` (signal_axis MAX), `:667` (technical boundary); `fails.md:313`/`:418` (the ordinal-as-cardinal family this discharges).

### 2026-09-20 — 198-historical-fundamentals-backtest — design
- **Pattern**: For point-in-time (PIT) historical data added beside an existing latest-snapshot path, build a **fully separate lane** at every layer — a new source interface (not extending the snapshot one), a new store, and a source that is **never registered in the snapshot's provider selector** — so provider-keyed gates elsewhere (e.g. a per-provider quota `if provider=="fmp"`) can't silently misfire on the new source's name. Reuse the existing operand seam (feature-152 `source_symbol` `_assemble_component_series`) for a new backtest operand kind, but as a **distinct as-of carry-forward** join (last filing with `filed_date < bar_date` carried forward), explicitly documented as NOT the benchmark none-on-miss join, so "never forward-fill" (feature-152 @AC-3) isn't misread as forbidding carry-forward.
- **Caveat (data-sourceability check)**: before reusing an existing metric vocab (`_FUNDAMENTAL_FIELDS`) for a new source, verify the source can actually supply each metric PIT. EDGAR XBRL gives statement items + eps/roe/debt_to_equity but NOT price-derived metrics (pe/market_cap); a current-snapshot API (FMP `ratios-ttm`) used to fill a historical row is itself look-ahead. Compute price-derived PIT metrics from stored OHLCV at `filed_date`, not from a snapshot API.
- **Trap**: reusing a provider-dispatched quota helper (`fundamentalsQuota()`) for a second path mis-counts — it returns the wrong cap under a different snapshot provider and counts the wrong table. A new consumption path needs its own explicit cap check + counter (extends the ledger-129 two-switch-site family).
- **Evidence**: feature 198 recon.md/design.md; `services/xstockstrat-analysis/app/services/evaluator.py:276,368`; `services/xstockstrat-marketdata/internal/service/marketdata_service.go:1364-1376`; `internal/source/source.go:65`.
- **Rule it implies**: PIT-beside-snapshot = separate lane + provider-selector isolation + per-source cap; validate metric sourceability and price-derived metrics come from a PIT price-join, never a current snapshot.

### 2026-09-21 — symbol-opportunity-ranking — design
- **Pattern**: When a design is PAUSED pending a dependency and resumed later, re-run the adversary against the dependency's **built/merged** shape, not the pre-merge converged notes — round 4 here caught a decision that rounds 1–3 had converged on (per-strategy override as a `analysis.scoring.strategy_weight_overrides` JSON config blob) which silently reincarnated the exact anti-pattern feature 134/161 **deleted** (`analysis.signals.source_weights` → moved onto `SignalSource.reliabilityWeight`, `fails.md:1155/1537`). A convergence reached before a related feature merged is not automatically still correct after it lands.
- **Rule it implies**: per-entity weights belong **on the entity** (a proto field + write path, config-ui-visible, bounds-checkable, per-user-scoped for free), never in a config blob of `{id: weight}` — check `fails.md` for a deleted-key precedent before proposing any `<scope>.<cat>.<key>` that holds per-entity values. And a resumed design re-grounds against the merged tree + re-runs the Floor/ledger adversary pass, never rubber-stamps the pre-pause synthesis.
- **Evidence**: `docs/roadmap/features/200-symbol-opportunity-ranking/design.md` (Chosen Approach + Rejected Alternatives); `fails.md:1155`/`:1537` (deleted source_weights blob); feature-134 `SignalSource.reliabilityWeight` precedent.

### 2026-09-21 — symbol-opportunity-ranking — design
- **Pattern**: A decision made AT a design gate (after that round's adversary already ran) is untested — pressure-test it in a dedicated later round before it reaches /sdd-spec. Round 5 here aimed the adversary solely at the round-4 "override on the strategy entity" decision and found it under-grounded: on a service whose entity is stored as one fingerprinted JSONB `definition_json` blob (`analysis.strategies.definition_json`), adding a **non-scoring tuning field** that rides the blob silently enters `_definition_fingerprint` → **wipes the derived-grade evidence** the field was meant to boost, and the full-replace update path resets it (feature-148 wipe class). A "cheap" entity field on a fingerprinted-blob entity is not cheap.
- **Rule it implies**: before persisting a new field on an entity, check HOW that entity is stored (discrete columns vs a fingerprinted JSONB blob) — a non-scoring/tuning field on a fingerprinted blob needs an explicit `_FINGERPRINT_EXCLUDED_KEYS` entry + `_MASKABLE_PATHS` + full-replace preservation + a bound, or it silently corrupts derived state. When a knob defaults to a no-op and carries a stack of must-fixes, **defer it to a properly-scoped follow-up** rather than bolt it onto the current feature (YAGNI + do-it-right).
- **Evidence**: `docs/roadmap/features/200-symbol-opportunity-ranking/design.md` § Deferred + Rejected Alternatives; `migrations/001_strategies.up.sql:4`; `servicer.py:5643,5658` (`_definition_fingerprint`); feature-148 replace-wipe (`fails.md`).

### 2026-09-23 — symbol-opportunity-ranking — execute
- **Pattern**: Re-verify EVERY reserved id/surface against the CURRENT `main-dev` at execute-start, not spec-time — a sibling feature that merges in the interim can consume one. Here the spec had reserved `ANALYSIS-12` for the `symbol_score` cardinal guard, but the sibling `fundamentals-formula-inputs` (renamed 200→201) merged first and took `ANALYSIS-12`; a pre-execute re-check caught it and moved this feature to `ANALYSIS-13`. Proto field 22 / migration 025 / sort ordinal 3 were re-confirmed free the same way. Also: a shared pure fold helper called by BOTH the compute pass and the surgical heal (`_symbol_score_for_group`) makes heal↔compute determinism parity true by construction — the servicer test asserts equality, but no separate heal re-implementation exists to drift.
- **Rule it implies**: invariant-doc ids (`<MODULE>-N`), proto field numbers, migration `NNN`, and enum ordinals are reserved against a moving `main-dev` — a spec's "next-free" is only free until another feature merges; re-derive them at execute-start (a quick `git show origin/main-dev:<file>` per surface) and bump on any collision, recording it as a pre-execute deviation. For a value re-derived on two paths (compute + a surgical heal), route both through ONE pure helper so parity cannot rot.
- **Evidence**: `docs/roadmap/features/200-symbol-opportunity-ranking/context.md` (2026-09-23 pre-execute reconciliation); `services/xstockstrat-analysis/docs/context-constitution.md` (`ANALYSIS-12` = feature 201, `ANALYSIS-13` = this feature); `servicer.py` (`_symbol_score_for_group` shared by `_compute_opportunities` + `_retry_unavailable_symbols`).

### 2026-09-24 — formula-fundamental-inputs-authoring — design
- **Pattern**: When a closed enum's members map 1:1 across several services' contracts (here the indicators `FundamentalMetric` enum ↔ its snake_case sandbox data-key ↔ the `marketdata.Fundamentals` field name ↔ analysis's hand-authored `_FUNDAMENTAL_METRIC_DATA_KEY`), expose the catalog from the **enum owner** as an additive read-only RPC whose handler **walks the enum descriptor** (so a future member can't be silently omitted) and hand-authors only the irreducible part (the human meaning), deriving the rest mechanically. Then **pin each cross-service leg of the derivation with a contract test in the service that owns that leg** — indicators asserts derived-key == a real `marketdata.Fundamentals` field (test-only `marketdata_pb2` import, already on the gen path); analysis asserts its hand-map == the mechanical derivation. A numeric/fixture round-trip test is NOT the drift guard — it only covers the members a test exercises, where the rule is already correct.
- **Rule it implies**: a mechanical projection of a cross-proto contract (name-strip, case-fold) is only safe if a build-time contract test binds it to the *other* proto's real field set; never let two consumer surfaces each carry an independent hand-maintained projection of the same enum (that is the F-3/F-10 / RC-1 drift family, `fails.md:308`) — a single-source RPC from the enum owner removes both. Watch the two-vocabulary seam: a declare-path enum NAME-string and a test-path snake_case data-key must be wired to different vocabularies, and with no execute-time validation a leaked key reads `None` silently (green run, wrong numbers) — guard it with a numeric round-trip parity test, and prefill missing metrics as **null, never NaN** (`MessageToDict` rejects NaN in a `Struct`, `fails.md:86`).
- **Evidence**: `docs/roadmap/features/205-formula-fundamental-inputs-authoring/design.md` (Chosen Approach + guards G1/G6); `packages/proto/indicators/v1/indicators.proto:136-149`; `services/xstockstrat-analysis/app/services/evaluator.py:144-155`; `packages/proto/marketdata/v1/marketdata.proto:208-228`.

### 2026-09-26 — edgar-fundamentals-enrichment — design
- **Pattern**: When unifying two data sources to make two surfaces agree (here: backtest PIT/EDGAR vs live snapshot/vendor), aligning *some* metric conventions is not parity — every metric must be computed the same way on both surfaces. A single hidden per-metric convention can silently defeat the goal: ROE was `net_income/ending-equity` on EDGAR (~52% for BABA) but TTM/avg-equity on the vendor (~7%), so a "just fix the cheap PIT side" scope still left a large quality-sub-score divergence. The parity-forcing move is to make BOTH surfaces read ONE source, not to reconcile conventions pairwise. Corollary: a currency-consistency fix for one price-derived ratio (P/B) must be applied to every price-derived ratio (P/E), and dimensionless ratios need no per-row currency label while absolute facts do.
- **Evidence**: `docs/roadmap/features/211-edgar-fundamentals-enrichment/design.md` § Rejected Alternatives (PIT-only "(Y)"), § Chosen Approach steps 1/3; `services/xstockstrat-marketdata/internal/edgar/edgar_client.go:335-339` (ROE ending-equity), `:341-346` (D/E), `:317` (hardcoded USD).
- **Rule it implies**: A "make X and Y agree by sharing a source" design must enumerate EVERY field's computation convention on both sides before declaring parity; a per-metric convention mismatch (ROE base, currency basis) is a silent parity blocker. Reinforces C-18 (analyze the real staff-engineer scope, not the cheapest partial one).

### 2026-09-26 — remove-agent-postgres-mcp — design
- **Pattern**: When a remediation's whole design is a *hardened wrapper around a dependency that is itself the risk*, the wrapper is the wrong answer — eliminate the surface. Feature 193 (imported/demoted as 212) spent a full design debate architecting a standalone, per-operator-token, audited psql-MCP whose core was still a proxy over `postgres-mcp` (an arbitrary-SQL server). Once `postgres-mcp` was judged inherently insecure, every gram of that scaffolding (isolated droplet container, on-demand `docker start/stop`, transparent low-level proxy, audit sink, an 084 hard-dep) became effort spent hardening the thing you distrust. The removal that superseded it (feature 214) is strictly *less* code and closes H-5 more completely: no tool, no co-process, no credential, no route. The legitimate operator need (run admin SQL) already had a sanctioned out-of-band answer (direct `psql` as a DB owner via SSH/doctl) — a platform MCP surface for it was never load-bearing.
- **Rule it implies**: before designing a privilege-separation / sandbox / proxy layer around a risky dependency or capability, ask "is this capability load-bearing enough to justify carrying the attack surface at all?" — if an out-of-band or existing path already serves the real need, **delete the surface** rather than wrap it (attack-surface minimization + YAGNI beat defense-in-depth scaffolding). A design whose safety rests entirely on perfectly hardening a component you've labeled untrustworthy is a smell: re-ask whether the component should exist in the product at all. (Nuance still true from the 193/212 arc: for a surface you *do* keep, privilege separation across a trust boundary beats an in-surface, model-satisfiable gate — but "keep it and separate" must lose to "remove it" when nothing needs it.)
- **Evidence**: `docs/roadmap/features/214-remove-agent-postgres-mcp/` (removal, supersedes 212); `docs/roadmap/features/212-sysadmin-db-write-role/` (demoted 2026-09-26, formerly 193); `docs/reports/2026-09-16-trading-system-security-audit.md` H-5/DT-2.

### 2026-09-27 — 217-sector-classification-strategy-params — design
- **Pattern**: For a per-bar parameter axis that is **piecewise-constant with rare breakpoints** (e.g. a symbol's sector over a backtest window), do NOT resolve/recompute per bar. Snapshot the validity intervals once (one batched history RPC per symbol per run), compute the component series **once per distinct resolved-param dict over the full window**, then stitch `out[i] = variant[axis[i]][i]`. Full-window compute per variant keeps indicator warmup correct at a boundary (segmenting the closes does not), the K variants collapse to K=1 (byte-identical) when nothing overrides, and there is no per-bar RPC to reopen a DB lock-budget regression (feature-153). Reuses the existing per-component compute seam + its concurrency sems, so no new guard/key.
- **Evidence**: `docs/roadmap/features/217-sector-classification-strategy-params/design.md` § Group B; `services/xstockstrat-analysis/app/services/evaluator.py:398,587`.

### 2026-09-27 — 217-sector-classification-strategy-params — design
- **Trap (design-caught)**: A SCD `valid_from` **epoch sentinel of `1970-01-01T00:00:00Z` collides with the protobuf/unix-0 wire-default** of an unset `google.protobuf.Timestamp` on any as-of read RPC — an omitted `as_of` then silently resolves as "as-of epoch" and matches the seed row (silent wrong result). Use a negative-unix sentinel (`1900-01-01T00:00:00Z`), which is provably distinct from an unset field, or reject a zero `as_of` with `InvalidArgument`. Prefer the sentinel choice (zero handler code).
- **Trap (design-caught)**: A per-vendor daily API budget enforced by **cloning** an in-memory day-counter per call path yields N×cap true spend (each counter gates the same ceiling independently). Enforce ONE shared counter at the client's single request chokepoint (reserve-before-dispatch, commit-on-2xx, refund-otherwise so an outage doesn't burn the budget), boot-seeded from the durable store so a restart can't re-grant a fresh cap. Same "parallel path vs single gateway" family as `fails.md:1038-1043`.
- **Evidence**: `docs/roadmap/features/217-sector-classification-strategy-params/design.md` § Group A (FMP gateway; epoch sentinel); rounds 2-4 design debate.

### 2026-09-27 — fix-historical-fundamentals-price-join — design
- **Pattern**: To make a per-row DERIVED value recoverable when its input (here: daily bars) can arrive AFTER the row is written, four moves compound: (1) key the re-derivation on the row's OWN stored identity (the stored earliest `filed_date`), never the incoming re-fetch's — recovery then can't be defeated by upstream label/date drift and point-in-time look-ahead becomes structurally impossible; (2) make the write a column-scoped merge (SET only the derived columns, WHERE the natural PK) so an insert-only `ON CONFLICT DO NOTHING` guard that protects as-reported/idempotency invariants stays intact for new rows while existing rows recover in place; (3) do the clobber-vs-fill decision in Go (`existing ?? derived` default, `derived ?? existing` under an operator `overwrite`) feeding a DUMB `UPDATE ... SET`, NOT an SQL `COALESCE` upsert — the merge is then unit-testable in a stateful fake instead of asserted as an un-executed SQL string (retires the fails.md:722/757/727-729 untestable-conflict-SQL family), and it is the only shape that can both keep-existing and set-null per column; (4) keep every mode MONOTONIC (nil→value or value→value′, never value→nil) so a later no-input re-run never wipes good data.
- **Evidence**: `docs/roadmap/features/216-fix-historical-fundamentals-price-join/design.md` § Chosen Approach (unified merge table, Go-merge + dumb SQL); `services/xstockstrat-marketdata/internal/repository/marketdata_repo.go:610` (the DO NOTHING kept for new rows), `:63` (InsertBars upsert shape reused); `internal/service/marketdata_service.go:1824,1844,1849-1851` (one-shot price-join fail-closed).
- **Rule it implies**: A "coverage" proxy that is WALL-CLOCK-relative (a fetch window `[now−N, now]`) silently corrupts derived metrics for old rows — on the write path it fabricates a `0` (empty fetch ÷ price), and under a force-refresh it would WIPE a value that was legitimately covered when first written but is "uncovered" now merely because `now` advanced. Gate the derived write on an EXPLICIT window-coverage check and FAIL CLOSED (leave nil, never fabricate, never value→nil); and when force-recompute crosses a currency/unit boundary, fail closed on mismatch rather than dividing across inconsistent units. Corollary for the gate: an acceptance test whose signed-off capability is "overwrite refreshes an already-populated value (value→value′)" must isolate that transition — a nil→value scenario is also satisfied by the default fill path and does not exercise the override (C-15/C-08).

### 2026-09-28 — remove-agent-postgres-mcp — design
- **Pattern**: A capability *removal* feature runs cleanly as a **subtractive, symbol-disappearance-verified** SDD feature: gate every step on names/symbols ceasing to exist (name-set equality assert, deleted module import-error, `has_section` inverted, `grep -c == 0`) rather than substring-absence of a word that legitimately survives in docs/runbooks/history. Pair each `service` removal with its `test` step as red→green: RED = the presence-assert failing after the production edit; GREEN = deleting (import-at-collection tests) or inverting (structural asserts) it. For C-16, when the capability is gone, **delete-and-promote** beats invert-in-place: delete the old durable suite and promote the new feature's own absence guarantees (tagged `@feature-NNN`) as an explicit verified step.
- **Why it worked**: feature 214 removed 9 MCP tools + a co-process + 3 deps + deploy wiring across 12 steps with the agent suite staying green throughout (442 passed) and no substring-grep false-positives.

### 2026-09-28 — extract-tool-ssrf-hardening — design
- **Pattern**: For SSRF egress control in Python + httpx, DNS-rebind-safe pinning has exactly one correct seam — a custom `httpcore.AsyncNetworkBackend.connect_tcp` (resolve off-thread → reject-if-ANY-resolved-non-public → connect the pinned validated IP) wired into `httpcore.AsyncConnectionPool(network_backend=...)`; httpx's public `AsyncHTTPTransport` exposes no pin hook. Gate IPs on **`not ipaddress.is_global`** (not `is_private`, which is fail-open for CGNAT 100.64/10 and misses ipv4-mapped) with explicit loopback/link-local/metadata as defense-in-depth. `start_tls(server_hostname=...)` is separate from `connect_tcp`, so pinning the TCP IP preserves SNI.
- **Trap (ledger sibling of fails.md:637)**: before hand-rolling redirect handling, check what the HTTP library did for you. httpx's built-in redirect engine strips `Authorization`/`Cookie` on cross-origin hops and does NOT re-check scheme; a manual redirect loop that drops the engine must *re-implement the credential strip* (or it regresses to a credential-exfil vector) while adding the per-hop scheme check the engine lacked. And never call blocking `socket.getaddrinfo` inside an async backend (event-loop stall / DoS) — use `anyio.to_thread.run_sync`. Prefer subclassing the tested transport + a fail-closed identity assertion over a from-scratch `handle_async_request` bridge (which silently drops request-extension timeout/SNI and stream-close semantics).

### 2026-09-28 — extract-tool-ssrf-hardening — design
- **Pattern**: SSRF-safe outbound HTTP in Python = pin the *connection* below httpx. Subclass
  `httpx.AsyncHTTPTransport` and swap `self._pool._network_backend` for a custom
  `httpcore.AsyncNetworkBackend` whose `connect_tcp` resolves off-loop (`anyio.to_thread.run_sync`),
  validates **every** resolved A/AAAA with `not ipaddress.is_global` (+ IPv4-mapped unwrap; closes the
  CGNAT 100.64/10 hole `is_private` misses), rejects-if-any on mixed answers, and connects the pinned IP
  literal — killing the DNS-rebind TOCTOU. Keep `follow_redirects=False` and own a manual redirect loop
  (per-hop scheme + literal-IP re-validation, cross-origin credential strip, streamed byte-cap).
- **Evidence**: `services/xstockstrat-agent/app/egress.py`, `app/tools.py` `_fetch_url`; PR #1200 (207).
- **Rule it implies**: any new caller-supplied-URL fetch path must route through `egress.build_pinned_client`
  + the bounded redirect loop, never a bare `httpx.AsyncClient(follow_redirects=True)`.

### 2026-09-28 — extract-tool-ssrf-hardening — reuse
- **Pattern**: `respx` patches `AsyncHTTPTransport.handle_async_request`, so it intercepts a custom
  pinning transport **above** the connection-layer pin — it cannot exercise the IP block. Split the test
  strategy: respx for happy-path + app-layer redirect/limit assertions; monkeypatch `socket.getaddrinfo`
  + the held `AnyIOBackend.connect_tcp` (AsyncMock, assert-not-called) for the actual IP-pin blocks. Probe
  the wrapping first — `EgressBlocked` from `connect_tcp` propagates unwrapped (not mapped to `ConnectError`),
  which both the `except` and the FR-6 no-leak guarantee depend on.
- **Evidence**: `services/xstockstrat-agent/tests/test_tools.py` (SSRF section), `tests/test_egress.py`.
- **Rule it implies**: when a security control lives below the mock library's patch point, assert it with a
  resolver/backend monkeypatch, and verify the block exception is not silently re-wrapped by the transport.

### 2026-09-28 — indicators-sandbox-os-isolation — design
- **Pattern**: For a Python sandbox seccomp filter, load the allowlist INSIDE the child wrapper AFTER
  importing the trusted heavy libs (numpy/pandas) and right BEFORE `exec(untrusted)` — never via
  `preexec_fn` (unsafe in a multithreaded parent: fork+libc/GIL → deadlock) and never before `execve`
  (forces a huge, FR-4-fragile allowlist). Post-import timing shrinks the allow-set to compute-only and
  lets an `ERRNO(EPERM)`-default allowlist fail CLOSED (compat x86/x32 arches + io_uring + unknown
  syscalls all EPERM automatically), beating a denylist that fails open on a forgotten bypass.
- **Evidence**: `docs/roadmap/features/209-indicators-sandbox-os-isolation/design.md` §§ Chosen Approach
  3, Rejected 3/4; `services/xstockstrat-indicators/app/services/sandbox.py:34-40,116-172,204-210`.
- **Rule it implies**: distinct-UID child (root parent → setuid nobody) is the load-bearing control for
  "escape reaches no secrets" on a managed PaaS without CAP_SYS_ADMIN — seccomp alone on a shared UID
  cannot block cross-process memory/`/proc/environ` reads.

### 2026-09-28 — indicators-sandbox-os-isolation — design
- **Pattern**: FINALIZE a seccomp allow-set from a real `strace` of the actual dependency versions, not
  by reasoning — and trace REALISTICALLY-sized workloads. A 200×200 numpy matmul missed `mbind` (NUMA
  memory policy) that an 800×800 matmul hit; shipping the 200×200 set would have EPERM'd large-array
  formulas in prod. Set `PYTHONDONTWRITEBYTECODE=1` + `HOME`/`TMPDIR`=nonexistent in the child env to
  eliminate compute-time `.pyc`/cache writes wholesale (empirically zero mkdir/rename/openat-O_WRONLY).
- **Evidence**: 209 design.md § Chosen Approach 3-4; strace of numpy 2.4.3/pandas 3.0.1 (session log).
- **Rule it implies**: an allowlist derived on the design host must add defensive read-path members
  (`statx`, `getdents64`) for the runtime image's glibc, and the syscall validation must run inside the
  runtime container (fails.md:369), because trace-host ABI ≠ deploy-image ABI.

### 2026-10-01 — inter-service-mtls — design
- **Pattern**: The DO-App-Platform-compatible inter-service mTLS shape is: one self-signed platform CA → one per-service leaf (SAN = service name, both serverAuth+clientAuth EKUs) → delivered as boot-time env **PEM strings** (`MTLS_CERT`/`MTLS_KEY`/`MTLS_CA_CERT`, keys `type: SECRET`), NEVER over WatchConfig (config can't secure its own inbound channel). DO has no file-mount and no daemonset/socket, so env-PEM is the only mechanism that works on prod AND keeps compose parity — SPIRE/cloud-CA are ruled out, not by preference but by DO's injection model. Verification identity is pinned to the service name on every client (env-independent), and the whole thing needs zero new dependencies (grpcio/grpc-js/Go-stdlib ship TLS). Fail-closed = cert-material presence (absent ⇒ won't start); no permissive/toggle mode avoids an unguardable prod permissive window.
- **Rule it implies**: For a platform-wide transport-credentials change on DO App Platform, default to env-PEM + a self-signed platform CA + service-name authority pinning + a flag-day (no accept-both mode) cutover; reconcile cert material as `type: SECRET` across `docker-compose.yml` + `.do/app*.yaml` using the `DATABASE_CA_CERT` string-env precedent. Verify handshakes in-process (no CI mesh exists), and always include a valid-CA/wrong-SAN negative test.

### 2026-10-07 — 187-opportunities-pagination-drain — design
- **Pattern**: When a list view becomes paginated, audit every client-side aggregate computed over the loaded rows (headline stat tiles, counts). A tile that read "50 of 50 evaluated" on page 1 while 150+ rows sat behind Load More silently misleads, so remove it or move it server-side. Prefer a manual `useInfiniteQuery` + Load More over an auto-drain loop: auto-drain stacks the per-call BFF deadline (N×30s) and needs a max-pages cap. Complements fails.md:662 and fails.md:805 (truncation-before-diagnostic), which cover the server side only.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/187-opportunities-pagination-drain/design.md` (§ stat-grid removal, § Rejected Alternatives); `services/xstockstrat-ui/src/hooks/useOpportunities.ts`.
- **Rule it implies**: Adding pagination to a consumer requires a sweep of its subset-relative aggregates; default to manual paging unless a full-set consumer genuinely needs a drain. No Constitution ID proposed.

### 2026-10-07 — 188-sparkline-ohlc-replacement — design
- **Pattern**: When UI behavior must be unit-tested in the node-only vitest setup scoped to `src/lib/**`, extract the decision as a pure function with an injectable clock (`selectOhlcBar(bars, now?)`) and keep the hook and component thin. The date-boundary edge cases (a daily bar dated today in UTC is skipped; daily `Bar.time` is UTC midnight, so render with `timeZone: 'UTC'`) then get deterministic tests.
- **Evidence**: `services/xstockstrat-ui/src/lib/protoTime.ts` (`selectOhlcBar`); `services/xstockstrat-ui/src/lib/protoTime.test.ts`.
- **Rule it implies**: Put time-dependent selection and format logic in `src/lib` with an injectable `now`.

### 2026-10-07 — 188-sparkline-ohlc-replacement — reuse
- **Pattern**: Before asserting a field-mapping change in e2e, check the mock for degenerate data. The CAPR `getBars` mock returned bars with O=H=L=C, so OHLC assertions would have been vacuously green; the spec caught it and replaced the mock with distinct values per field.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/188-sparkline-ohlc-replacement/implementation-spec.md` (Step 8); `services/xstockstrat-ui/e2e/mock-backend.ts`.
- **Rule it implies**: Fixtures must give each asserted field a distinct value. Same vacuous-green family as fails.md:2657 and insights.md:3189.

### 2026-10-07 — 189-screener-preset-criteria — design
- **Pattern**: For a one-shot "load preset" action behind a Radix `Select`, make the `Select` controlled (`value`) and reset it to `''` after applying, so the same preset can be re-selected, and apply a shallow copy of the shared constant (`.map(c => ({...c}))`) so row edits never mutate it.
- **Evidence**: `services/xstockstrat-ui/src/app/insights/screener/page.tsx`; `services/xstockstrat-ui/src/lib/screenPresets.ts`.
- **Rule it implies**: A one-shot-action `Select` must be controlled and reset after each use.

### 2026-10-07 — 189-screener-preset-criteria — reuse
- **Pattern**: A UI constant that mirrors backend scoring bands needs two things its comment alone did not carry: which end of each band it copies and why (the preset uses the bad endpoint, where the backend's linear interpolation returns 0, so the cut-offs are rank-only and the screener's own normalization does the scoring), and a "keep in sync with <path>" pointer. The unit test checks catalog validity but not the thresholds, so backend-band drift in `fundsignal_loop.py:35-40` is caught by nothing and TS-side drift only by the e2e.
- **Evidence**: `services/xstockstrat-ui/src/lib/screenPresets.ts:12-13`; `services/xstockstrat-analysis/app/engine/fundsignal_loop.py:35-40`.
- **Rule it implies**: Extends insights.md:1713 — a catalog copying backend constants records why that end of the band, plus a keep-in-sync pointer.

### 2026-10-07 — 194-fix-strategy-signal-params-dead-keys — design
- **Pattern**: To remove dead keys from a persisted JSONB that feeds a content fingerprint, strip at the read/serialize edge (and on the inbound write request so new rows are born clean); do not backfill or re-key existing rows. Make the shared row-to-proto mapper strip by default, but have the one persist-building caller opt out (`strip_dead_signal_params=False`) so a masked rename never re-keys stored bytes. A backfill or unconditional write-side strip changes the fingerprint and wipes the derived evidence grade — a real cost for a cosmetic SEV-3.
- **Evidence**: `services/xstockstrat-analysis/app/handlers/servicer.py` (`_row_to_strategy_definition`, `_strip_dead_signal_params`); `git show 9a1d3bea:docs/roadmap/features/194-fix-strategy-signal-params-dead-keys/product-spec.md`; related: insights.md:60-74 (fingerprint-from-stored-form), :204-216 (070), :2065-2079 (152).
- **Rule it implies**: The stored `definition_json` bytes of a fingerprinted strategy change only through a caller's explicit definition change, never through normalization or hygiene passes; check what hashes the stored form before proposing a backfill (extends ANALYSIS-3).

### 2026-10-07 — 195-fix-strategy-detail-definition-render — reuse
- **Pattern**: When a read-only page needs a helper that lives in a heavy client-only editor module (here `RuleEditor.tsx`: Combobox/Select UI), extract the pure parsers into `src/lib/` and re-export them from the editor for back-compat, and hoist the presentational summary to a shared component. This avoids both a DRY duplicate and bundling editor UI into the read-only page.
- **Evidence**: `services/xstockstrat-ui/src/lib/ruleSummary.ts`; `services/xstockstrat-ui/src/components/insights/RuleSummary.tsx`.
- **Rule it implies**: Share logic out of an editor through a lightweight `lib/` module, never by importing the editor module itself.

### 2026-10-07 — 197-mcp-list-correlation-prompts — design
- **Pattern**: After a live staging probe of an auto-surfaced MCP channel, a server `instructions` string that only says "fetch prompt X" was not enough: an autonomous agent needs the instructions to name the prompt and the retrieval method (`prompts/get` / `prompts/list`), and the shipped string restates all three field-path pairings because `instructions` is the only channel an agent gets with no extra action. The design's "short ~4-line pointer" was strengthened after launch. A refinement of the insights.md:3337 three-channel entry.
- **Evidence**: `services/xstockstrat-agent/app/main.py:31-39` (`LIST_CORRELATION_INSTRUCTIONS`); `git show 9a1d3bea:docs/roadmap/features/197-mcp-list-correlation-prompts/design.md` § instructions.
- **Rule it implies**: Validate agent-facing `instructions` wording with a live `initialize` + `prompts/get` probe against a deployed server, and make it self-sufficient (name the artifact and the retrieval method).

### 2026-10-07 — 198-historical-fundamentals-backtest — design
- **Pattern**: When a new optional data input must reach 6+ evaluator consumers (backtest, live loop, readiness SLOW, the materializer, the on-read kick, opportunities + heal, indicator series), route all of them through one preload function. Read the default-OFF gate once there (off returns `None`, so the operand holds uniformly and parity is true by construction), hoist the shared response→model mapping to module-level helpers both the servicer and the live loop import, and extend the pure evaluator with an additive `fundamentals=None` kwarg so existing stubs stay byte-identical.
- **Evidence**: `services/xstockstrat-analysis/app/handlers/servicer.py` (`_load_fundamentals`, `_fundamental_periods_from_response`); `services/xstockstrat-analysis/docs/context-constitution.md` (ANALYSIS-10); `git show 9a1d3bea:docs/roadmap/features/198-historical-fundamentals-backtest/implementation-spec.md` Deviation Log Step 10.
- **Rule it implies**: A per-consumer gate or fetch is a parity hazard — one chokepoint plus a pure-evaluator kwarg. Related to, not a duplicate of, insights.md:3364 (compute vs heal).

### 2026-10-07 — 198-historical-fundamentals-backtest — ordering
- **Pattern**: The RED test for an as-of / availability-lag join must probe the exact boundary bar (filed on D is invisible on bar D, visible on D+1) plus a between-filings gap and a pre-first-filing hold, and prove the boundary value is `None` rather than fabricated. T+1 was chosen because SEC filings are often accepted after the close; the strict `<` was proven by the test failing under `<=` and under a snapshot read.
- **Evidence**: `services/xstockstrat-analysis/tests/test_fundamental_operand.py` (`test_t_plus_1_boundary_strict`, `test_entry_respects_t_plus_1`); `services/xstockstrat-analysis/app/engine/evaluator.py:93`.
- **Rule it implies**: A "no look-ahead" test must probe the boundary bar, not just a date before the first row.

### 2026-10-07 — 198-historical-fundamentals-backtest — design
- **Pattern**: When a new backfill data kind lacks the unit the orchestrator's planner is built around (bars → density chunks), bypassing the planner with one idempotent worker call is reasonable, but it silently forfeits resume: `resume_incomplete_jobs` re-drives only jobs with incomplete rows in `backfill_chunks`, and `_execute_fundamentals_backfill` writes none, so an interrupted FUNDAMENTALS job stays RUNNING and needs a manual re-trigger — contradicting the spec's "resumably". Chunk tables stay kind-specific and `backfill_chunks.data_kind` is vestigial for FUNDAMENTALS.
- **Evidence**: `services/xstockstrat-ingest/app/handlers/servicer.py:365-405` and `:553-577`.
- **Rule it implies**: A new job kind needs an explicit resume and observability check, not just reuse of the bars job lifecycle.

### 2026-10-07 — 199-opportunity-composite-score — design
- **Pattern**: In a multi-axis fusion an axis contributes its weight iff its evidence exists, never by sub-score magnitude. Multiplicative attenuation can legitimately produce `s=0` from present evidence (all-hold, full conflict, fully decayed); keying on `s>0` silently turns an active pull-down into a dropped term that drifts to the neutral prior (0.433 present-contradicted vs 0.650 absent). Separately, data-unavailable forces Σw=0 and persists NULL (computed before the axis-zeroing), so NULL means "nothing to fuse" and 0.5 means "computed neutral".
- **Evidence**: `services/xstockstrat-analysis/app/handlers/servicer.py:4872-4885` (presence predicate on non-empty `_composite_sig_contribs`); `services/xstockstrat-analysis/tests/test_composite_score.py` (AC-3 vs AC-4); `git show 9a1d3bea:docs/roadmap/features/199-opportunity-composite-score/design.md` (round 4 presence-predicate finding).
- **Rule it implies**: Key axis presence on evidence existence, not score value; unavailable is NULL, not a low score.

### 2026-10-07 — 200-symbol-opportunity-ranking — design
- **Pattern**: When a doc or comment claims a config clamp protects a mandated ordering, verify by arithmetic at the clamp boundary. The geometric rank-decay fold `Σ γ^k·t_k` is bounded by `t_max/(1−γ)`, so "< 2·max for any γ<1" holds only for γ ≤ 0.5; with equal strategy weights the AAPL (2×0.80) vs PENNY (6×0.30) ordering inverts near γ≈0.94, and the read-clamp's ceiling of 0.99 does not prevent it. The clamp-protects-the-ordering claim sat in the design, the proto comment, ANALYSIS-13 and the spec unchecked.
- **Evidence**: `services/xstockstrat-analysis/app/handlers/servicer.py:4383-4388,5691-5700`; `packages/proto/analysis/v1/analysis.proto:621-626`; `services/xstockstrat-analysis/tests/test_symbol_score.py:45-51` (pins only γ=0.5).
- **Rule it implies**: A "bounded by X" comment must state the parameter range it holds for, and acceptance orderings should be pinned at the clamp edge, not only at the default (equal weights only; unequal weights shift the crossover).

### 2026-10-07 — 2026-08-16-live-loop-stale-daily-ohlcv-defect — design
- **Pattern**: When a scalar knob becomes a list (one ingest timeframe becoming `"15m,1d"`), every other knob tuned to the old single value must be re-derived per element. The configured 15-minute lookback (default 900000ms) fetches a near-empty window for `1d`, so adding `"1d"` to the list alone fixes nothing; the fix floors each timeframe's lookback at `max(configured, 2 × its own interval)`, and the default list includes only timeframes with a continuously-live consumer (`1h` stays on-demand).
- **Evidence**: `services/xstockstrat-marketdata/internal/service/marketdata_service.go` (`resolveIngestTimeframes`, `minIngestLookback`); `TestMinIngestLookback` in `marketdata_service_test.go`; fix commit `d53753fb`.
- **Rule it implies**: When generalizing a single-value config to a list, enumerate every co-dependent knob (window, interval, batch size) and give each a per-element derivation or floor, with a test at the element that differs most from the old default.

### 2026-10-07 — fundamentals-formula-inputs — design
- **Pattern**: When mixing a time-indexed series input (bars) with a point-in-time scalar input (filings) risks look-ahead, partition formulas into disjoint input kinds so the PIT-fed unit never receives the bar-indexed series, and compose blends at the rule level. That makes the leak unrepresentable instead of asserting it absent. The kind marker must be a declared field on the formula, not an inferred one: the rejected `input_schema` routing signal was empty on the seeded formula, unvalidated, mutable and outside the fingerprint.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/201-fundamentals-formula-inputs/design.md` (§ Rejected Alternatives, lines 205-231); `services/xstockstrat-analysis/app/services/evaluator.py` (`_fundamentals_formula_series`).
- **Rule it implies**: Prefer making a leak unrepresentable over asserting it absent. Before adopting a routing marker, check it for emptiness on seeded data, mutability, validation and fingerprint membership.

### 2026-10-07 — order-time-in-force-enum — design
- **Pattern**: A wire-breaking in-place enum conversion (no dual field) is acceptable when every caller is in-repo and deploys atomically. The one real cost is request-content idempotency hashes (`proto.Marshal` → SHA-256): in-flight intents hashed under the old wire type stop matching. That is bounded by the intent-staleness window and handled with a deploy note and optional cleanup SQL, not a dual-read shim. The consumer survey must include every language, because one caller (the agent's offline-order tool) was initially missed.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/202-order-time-in-force-enum/design.md:83-89,153-155`; `services/xstockstrat-trading/internal/service/order_intent.go:33-40`.
- **Rule it implies**: When changing the wire type of a hashed request proto, add a deploy note bounded by the intent-staleness window; run the consumer survey across all languages, including `xstockstrat-agent/app/client.py`.

### 2026-10-07 — alert-read-unread-persistence — design
- **Pattern**: Per-user state over a mix of broadcast and targeted rows is a `(entity_id, user_id)` marks table where absence means "not yet", read with `LEFT JOIN … AND ar.user_id = $caller`, with unread counts via `NOT EXISTS` on the same table. Writes use `INSERT … ON CONFLICT DO NOTHING`, which also keeps the original `read_at`. A column on the shared row cannot represent "read by A, unread by B".
- **Evidence**: `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts:164-225`; `services/xstockstrat-notify/migrations/003_alert_reads.up.sql`.
- **Rule it implies**: Per-user state on shared or broadcast records goes in a marks table keyed `(entity, user)`, never a column on the shared row.

### 2026-10-07 — alert-read-unread-persistence — design
- **Pattern**: A write-time existence gate in a bulk `INSERT … SELECT unnest($1)` must be a per-row `JOIN` on the parent table. A non-correlated `WHERE EXISTS (SELECT 1 FROM parent WHERE id = …)` gates the whole batch, so a mixed `[valid, phantom]` batch inserts everything. Caught at impl-spec review, shipped as the per-row join.
- **Evidence**: `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts:176-179`; `git show 9a1d3bea:docs/roadmap/features/203-alert-read-unread-persistence/design.md:36-40`.
- **Rule it implies**: Review any `WHERE EXISTS` in bulk-insert SQL for correlation to the unnested row. Related to, not a duplicate of, insights.md:482.

### 2026-10-07 — backfilled-data-queryable — design
- **Pattern**: A keyset cursor over a table whose PK does not include the sort key must be built from a tuple provably unique per partition. Here `(period_end, fiscal_period)` works because `buildPeriod` derives `fiscal_period` from `(fp, fy)` so it fixes `period_type` per symbol, even though the PK is `(symbol, fiscal_period, period_type)`. The cursor is the last row actually returned (not the over-fetched row), compared with strict `>`; filters such as `asOf` are pushed into SQL before `LIMIT` so a short page is never a post-filter artifact; a malformed token resumes from page 1.
- **Evidence**: `services/xstockstrat-marketdata/internal/repository/marketdata_repo.go:716-766,808-820`; `git show 9a1d3bea:docs/roadmap/features/204-backfilled-data-queryable/context.md:105-111,123-140`.
- **Rule it implies**: A keyset cursor tuple must be unique per partition; write the uniqueness argument in the PR (the PK alone does not show it) and apply every filter in SQL before `LIMIT`.

### 2026-10-07 — backfilled-data-queryable — reuse
- **Pattern**: Promoting a feature's `acceptance.feature` verbatim under C-16 acts as a fidelity audit: it surfaced three places where the shipped code or e2e was weaker than the reviewed contract (CSV filename lacked the date range, the e2e asserted the snapshot CSV instead of the historical one, the timestamp rendered date-only). Fix the code, not the contract.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/204-backfilled-data-queryable/context.md:292-303`.
- **Rule it implies**: After promotion, re-read each `Then` against the e2e assertion, not only against the code.

### 2026-10-07 — formula-fundamental-inputs-authoring — design
- **Pattern**: With a protobuf-es typed browser client, carry proto enums as the numeric init type in UI state, hooks and `onSave`; Connect-JSON serializes them to NAME-strings on the wire, so assert NAME-strings only at the network boundary (e2e `page.route` or mock receipt). A spec that models UI state as `string[]` NAME-strings produces code that does not type-check and dead conversion helpers (here `metricNameToDataKey`).
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/205-formula-fundamental-inputs-authoring/context.md:197-200`; `services/xstockstrat-ui/src/lib/fundamentalMetrics.ts:21`.
- **Rule it implies**: When speccing UI enum fields over a typed protobuf-es client, spec the numeric type plus a wire-level NAME-string assertion; grep the generated `_pb` init type first. Extends insights.md:708.

### 2026-10-07 — fix-reconciliation-false-halt — design
- **Pattern**: Before summing over a TimescaleDB hypertable keyed `(id, ts)`, assert the one-row-per-logical-entity assumption. Writers that mint a fresh `created_at` on upsert (`UpsertOrder` when `CreatedAt` is nil) leave several rows per order, so a naive `SUM(filled_qty)` double-counts. Dedup to the latest row per id (`DISTINCT ON (order_id) … ORDER BY order_id, created_at DESC`) first, mirroring `GetOrder`. The one adversarial round caught it before any code existed. Related but distinct: insights.md:2982, 3227 (perf/indexing).
- **Evidence**: `services/xstockstrat-trading/internal/repository/trading_repo.go:47-50,173-183`; `git show 9a1d3bea:docs/roadmap/features/206-fix-reconciliation-false-halt/design.md:28-38`.
- **Rule it implies**: Aggregates over `(id, ts)` hypertables dedup latest-per-id first; consider a TRADING-* invariant.

### 2026-10-07 — extract-tool-ssrf-hardening — design
- **Pattern**: A class-level `monkeypatch.setattr(httpcore.AnyIOBackend, "connect_tcp", AsyncMock)` plus an end-to-end `assert_not_called` is the discriminating guard against a missing connection pin, because the unpinned default backend would invoke it. A construction-time read-back assertion on a private-attribute swap (`self._pool._network_backend = pin; assert self._pool._network_backend is pin`) cannot fail on a plain-attribute rename and so guards nothing.
- **Evidence**: `services/xstockstrat-agent/tests/test_tools.py:2008-2069`; `services/xstockstrat-agent/app/egress.py:138-141`.
- **Rule it implies**: A security pin behind a private-attribute swap needs an end-to-end negative test; name that test as the guard and never rely on a construction-time read-back.

### 2026-10-07 — indicators-sandbox-os-isolation — ordering
- **Pattern**: In a lock-then-exec sandbox, force every lazy, forking or write-probing library behavior before the lockdown: lazy module attributes (numpy `fft`/`rec`/`ma`), `pyseccomp`'s `find_library` fork of `ldconfig` (before `RLIMIT_NPROC`), and `tempfile.gettempdir()` write-probing (before `RLIMIT_FSIZE=0`). Eager import and these probes run as root before `setuid`, which is itself a recorded residual.
- **Evidence**: `services/xstockstrat-indicators/app/services/sandbox.py:212-226,252-258,271`; `services/xstockstrat-indicators/tests/test_sandbox_isolation.py:323-329` (pins only the ldconfig ordering).
- **Rule it implies**: Add a warm-up-before-lockdown phase and pin its order in tests.

### 2026-10-07 — indicators-sandbox-os-isolation — design
- **Pattern**: When a language-level guard (import/builtins blocklist) is bypassable by attribute traversal (`numpy.lib._datasource.os`), deny the capability at the syscall layer after warm-up (all file-open syscalls) instead of chasing an unbounded reachable-object graph with attribute-filtered module proxies. The operator chose the seccomp deny; the reason is not written down.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/209-indicators-sandbox-os-isolation/context.md:228-237`; `services/xstockstrat-indicators/app/services/sandbox.py:59-60`.
- **Rule it implies**: Treat the import/builtins guard as non-boundary; enforce the capability at the syscall layer.

### 2026-10-07 — inter-service-mtls — design
- **Pattern**: When one test-double server fronts N services on one port, mint a superset-SAN server leaf so the real production per-service identity pin (`checkServerIdentity(target)`) runs in e2e, instead of weakening or bypassing it with a test-only flag.
- **Evidence**: `services/xstockstrat-ui/e2e/helpers/devCerts.ts:6`; `git show 9a1d3bea:docs/roadmap/features/210-inter-service-mtls/context.md:217`.
- **Rule it implies**: Never add a test-only verification bypass for a security check; widen the fixture instead.

### 2026-10-07 — inter-service-mtls — design
- **Pattern**: Before promising identity-bound authorization from a transport-auth feature, enumerate the app-layer gates that read forgeable headers (`x-internal-caller` in features 147/154). If wiring peer identity into them changes existing behavior, it is a C-16 CHANGE for another feature: scope down with an explicit `@descoped` scenario and recorded operator sign-off rather than shipping handshake-only auth under an identity-authz name.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/210-inter-service-mtls/context.md:92-93`; `services/xstockstrat-*/acceptance/` (the descoped `@AC-3`, platform.feature header lines 210-213).
- **Rule it implies**: A descoped `@AC` keeps its ID with no covering step (C-15 append-only).

### 2026-10-07 — psql-db-role-grant-hardening — ordering
- **Pattern**: Do not story a dependent defense-in-depth follow-on until its parent feature has merged or has a stable design. 208 was created while 193 was only design-approved with no PR; 193 was then abandoned, forcing a rescope and a cancellation within two days.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/208-psql-db-role-grant-hardening/context.md:9-21,28-41,52-70`.
- **Rule it implies**: A follow-on authored while its parent is unmerged and in design flux belongs as a backlog note on the parent; re-verify its premise whenever the parent changes status. Partly overlaps insights.md:822 (re-verify dormant specs after removals).

### 2026-10-11 — private-by-default-enforce-contract — design
- **Pattern**: An inbound identity gate stays complete when it is a per-RPC decorator that sets a marker attribute, paired with a test that walks the proto service descriptor and asserts `{undecorated methods} == EXEMPT` in both directions. Each gated method is then driven on a bare `Servicer.__new__` instance with a non-raising `abort`, which proves both the status code and that the body was never entered (the decorator must `return` after aborting). The same shape held in analysis, indicators and ingest. The headerless churn it forced exposed tests that had been passing on an `UNAUTHENTICATED` abort for the wrong reason.
- **Evidence**: `services/xstockstrat-{analysis,indicators,ingest}/tests/test_owner_scoped_completeness.py`; `owner_scoped` in each `app/handlers/servicer.py`; feature 225 Steps 8–9, 12–13 and 17–18 in `context.md`.
- **Rule it implies**: Any server-side per-RPC guard (auth, owner scope, admin) ships with a descriptor-walk `EXEMPT`-equality test and a body-not-entered check, so a new RPC fails closed until it is classified. This is the server-side mirror of insights.md:441.

### 2026-10-14 — fix-otel-trace-export — design
- **Pattern**: Configure OTel exporters through the SDK's own spec env handling. Construct the OTLP/HTTP exporter with no endpoint, url or insecure argument, so `OTEL_EXPORTER_OTLP_ENDPOINT` gets `/v1/traces` appended, TLS follows the scheme, and `OTEL_EXPORTER_OTLP_HEADERS` is parsed. An explicit endpoint option overrides all three, and is how 12 services silently exported nothing (Go handed a full URL to a `host:port`-only gRPC option; Node and UI passed a verbatim `url`). A throwaway fake-receiver probe at the exact pinned versions settled the behaviour across Go, Python and both Node SDK lines in minutes, where reading docs would have meant hours of argument.
- **Evidence**: `docs/roadmap/features/226-fix-otel-trace-export/recon.md` § Patterns to REUSE; `context.md` 2026-10-14 Phase 0 probe.
- **Rule it implies**: Never pass an endpoint or url into an OTel exporter constructor; use the spec env vars. Before designing on an SDK behaviour claim, prove it with a local fake receiver at the pinned versions.

### 2026-10-14 — fix-otel-trace-export — design
- **Pattern**: Testing that an OTel JS export failure is visible has three traps. (1) `DiagConsoleLogger` in `@opentelemetry/api` 1.9.x copies the `console.*` methods at module load, so a `console.error` spy only sees diag output if it is installed before the first OTel import (`await import()` the module under test afterwards, one file per process). (2) Only the BatchSpanProcessor *timer* path routes export errors to `globalErrorHandler`/`diag`; `forceFlush`/`shutdown` reject quietly, so set a short `OTEL_BSP_SCHEDULE_DELAY` and poll. (3) Once a diag logger exists, sdk-node 0.52's default async resource detectors log a false `diag.error` on every boot; passing `resourceDetectors: [envDetectorSync, processDetectorSync, hostDetectorSync]` removes it and keeps the same attributes.
- **Evidence**: `node_modules/.pnpm/@opentelemetry+api@1.9.1/.../diag/consoleLogger.js:15-35`; `sdk-trace-base BatchSpanProcessorBase.js` timer vs flush paths; `docs/roadmap/features/226-fix-otel-trace-export/design.md`.
- **Rule it implies**: A test asserting OTel JS diag/log output must install its spy before OTel loads, drive the BSP timer path, and confirm the red→green flip. Otherwise it fails identically before and after the fix.

### 2026-10-14 — proto-deprecated-field-removal-program — design
- **Pattern**: When omitting a field at its "pure" response edges, also trace where the EXCLUDED persistence-path objects flow *after* persistence. `barFromAlpaca` bars are persisted by `InsertBars` (which reads `b.Timeframe`) but are also returned directly by the `BatchGetBars` cold-path singleflight closure and the `GetBars` cache-write-failure fallback, so omitting only at `scanBars` left the string populated intermittently. The fix clears AFTER the write and before the shared map is published.
- **Evidence**: `services/xstockstrat-marketdata/internal/service/marketdata_service.go:341` (`omitDeprecatedTimeframe`); `git show 09ec8d9a:docs/roadmap/features/196-proto-deprecated-field-removal-program/implementation-spec.md:389-399` (D-1).
- **Rule it implies**: For a partial-omission field, enumerate every route a persistence-sourced object takes to a caller; clear only after the write and before any cached/shared map is published (a C-10 completeness corollary). Clearing before persistence reintroduces the store corruption the exclusion existed to prevent.

### 2026-10-14 — proto-deprecated-field-removal-program — design
- **Pattern**: A KEEP-field regression guard must bind to the real producer, not to service-level fakes. The portfolio service fakes copy the `Watchlist.symbols` mirror themselves, so only a guard on the repo-layer producer (`bindingSymbols`) catches an edge omission; prove it red by mutation when no production code changes.
- **Evidence**: `services/xstockstrat-portfolio/internal/repository/watchlist_repo.go:465` (`bindingSymbols`); `git show 09ec8d9a:docs/roadmap/features/196-proto-deprecated-field-removal-program/implementation-spec.md:427-433` (D-6).
- **Rule it implies**: A "do not touch X" guard test must exercise the code that populates X, not a fake that reproduces it; otherwise it stays green while the real edge changes.

### 2026-10-14 — edgar-fundamentals-enrichment — design
- **Pattern**: Verify a design's external-schema guesses (XBRL tags, taxonomy prefixes) with one narrow direct fetch of the real external data before the spec. Here it corrected the debt-tag list (BABA's only recent financial-debt tag is `ConvertibleDebtNoncurrent`; `DebtCurrent`/`ShortTermBorrowings` stop after FY2018/19), dropped an unneeded `ifrs-full:*` branch (BABA/AXP/AAPL all report under us-gaap), and exposed stale acceptance figures.
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/211-edgar-fundamentals-enrichment/implementation-spec.md:216` and the Deviation Log (2026-09-26); `git show 09ec8d9a:docs/roadmap/features/211-edgar-fundamentals-enrichment/design.md:30-37`.
- **Rule it implies**: For any design depending on an external vendor schema or field set, make a direct sample fetch the first spec step and record each resulting design correction (P-03).

### 2026-10-14 — edgar-fundamentals-enrichment — reuse
- **Pattern**: When a feature changes which source serves a read RPC, add a dedicated live-read axis (`snapshot_source`) dispatched at the top of every sibling read RPC, share one builder across the single and multi RPCs, and back it with a write-through cache that self-heals by source. Cutover and rollback become a config flip with no restart. Prefer this over overloading `marketdata.fundamentals.provider`, whose semantics bundle client construction, config namespace and quota shape.
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/211-edgar-fundamentals-enrichment/design.md:58-87,105-108`; `services/xstockstrat-marketdata/internal/service/marketdata_service.go:1529-1592`.
- **Rule it implies**: A new serving lane gets its own axis plus a parity test (C-10(b)); do not overload an existing key whose semantics couple unrelated concerns.

### 2026-10-14 — fix-copilotrail-duplicate-rpc — design
- **Pattern**: When a shared hook's defaulted parameter feeds a React Query key, fix the default at the hook, not at the one caller that exposed the bug. A caller census (5 callers, not the 2 the product-spec assumed) showed pinning CopilotRail would only relocate the duplicate RPC to `/insights/watchlists` and `/trader/positions/[symbol]`.
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/213-fix-copilotrail-duplicate-rpc/design.md:39-41`; `git show 09ec8d9a:docs/roadmap/features/213-fix-copilotrail-duplicate-rpc/recon.md:48`.
- **Rule it implies**: Changing a shared-hook default needs a caller census (grep `hook(`) in recon; the census can overturn the product-spec's scope, so route the widening through the F-10 sign-off. Overlaps `fails.md` 2026-09-26 (key must fold all controls).

### 2026-10-14 — remove-agent-postgres-mcp — ordering
- **Pattern**: In a pure-removal feature that retires a secret flowing through a reusable CI workflow, remove callers first and confirm the workflow input is optional (`required: false`) and callers pass secrets by name, not `secrets: inherit`. The tree then stays deployable at every intermediate commit; the adversary disproved the "atomic single commit" framing by checking exactly this. Verify removal by symbol disappearance (name-set equality, deleted file, failed import, `bash -n`), never a substring `! grep postgres`.
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/214-remove-agent-postgres-mcp/design.md:55-65,79`; `git show 09ec8d9a:docs/roadmap/features/214-remove-agent-postgres-mcp/recon.md:49-51`.
- **Rule it implies**: Caller-first removal plus symbol-based verification for secrets that traverse reusable workflows. Refines `fails.md` 079 and the deploy-pipeline trace discipline.

### 2026-10-14 — fix-historical-fundamentals-price-join — design
- **Pattern**: When a design's prose invariant needs a field (`state.FiledDate`) that its own struct/symbol enumeration omits, the downstream spec resolves the gap the cheaper, wrong way — here by keying on the re-fetch's drift-fragile `p.FiledDate`, the exact path the design rejected. The impl-spec review caught it.
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/216-fix-historical-fundamentals-price-join/design.md:36-40`; `services/xstockstrat-marketdata/internal/service/marketdata_service.go:1897` (`p.FiledDate = state.FiledDate`).
- **Rule it implies**: Before design approval, check that every field a stated invariant depends on appears in the enumerated type or signature (design-to-spec consistency; C-01/P-03).

### 2026-10-14 — sector-classification-strategy-params — design
- **Pattern**: When a new parameter axis must reach several heterogeneous compute branches (builtin, custom formula, fundamentals formula, benchmark), resolve it by producing a sector-resolved component variant BEFORE the existing assembly seam, not by threading params into each branch. One seam covers branches added later; threading through `_compute_component` alone would have missed the early-return fundamentals branch (AC-14).
- **Evidence**: `services/xstockstrat-analysis/app/services/evaluator.py` (`_assemble_sector_resolved`); `git show 09ec8d9a:docs/roadmap/features/217-sector-classification-strategy-params/implementation-spec.md:703-708`.
- **Rule it implies**: When adding a per-component input axis, grep every early-return/branch around the compute seam and prefer variant substitution upstream of it.

### 2026-10-14 — sector-classification-strategy-params — design
- **Pattern**: When a design deliberately relaxes a no-look-ahead guarantee (epoch-seeded sector history), surface it where a human reads the number through an existing channel — `BacktestResult.warnings` plus a `source='seed'` provenance column — instead of a new proto field. This avoids the enum/field consumer fan-out and records the C-16 sign-off at runtime.
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/217-sector-classification-strategy-params/design.md:109-115`.
- **Rule it implies**: A relaxed C-16 guarantee needs a runtime-visible marker, not only a doc note.

### 2026-10-14 — config-ui-usability — design
- **Pattern**: Share one server view across a landing route and a deep-link route instead of redirecting, and key the stateful editor by its full scope tuple (`ns|env|user`) so a scope change remounts atomically and an open draft can never Save into another scope. A redirect would have broken the exact-match Settings › Config `aria-current` and seven `env-mode-switcher` gotos.
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/219-config-ui-usability/design.md:25-49,166-171,188-189`.
- **Rule it implies**: When two URLs must render the same screen and nav highlighting is exact-match, share the component rather than redirect; key stateful editors by their whole scope tuple.

### 2026-10-14 — config-ui-usability — reuse
- **Pattern**: Extend shell nav highlighting with explicit exact-path `aliases` on the item, never `prefix` matching, which would co-activate sibling routes such as `/config-ui/users` and `/config-ui/audit`. Limitation: the aliases come from the hand-maintained `KNOWN_NAMESPACES`, so a DB namespace missing from the list gets no highlight.
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/219-config-ui-usability/design.md:99-104,187`.
- **Rule it implies**: A nav item that owns a dynamic route family lists its known paths as aliases; document what happens for an unlisted path.

### 2026-10-14 — config-ui-usability — design
- **Pattern**: To add a field to a repo method that already resolves a row with `DISTINCT ON` + `ORDER BY` precedence, select the column from the same resolved row — per-user-over-global then holds for the new field with no migration. With no DB harness, prove it by SQL shape and say plainly in the AC trace that the proof is shape-only, since a mocked pool cannot execute `DISTINCT ON`.
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/219-config-ui-usability/design.md:114-134`.
- **Rule it implies**: State in each AC trace whether proof is SQL-shape or behavioural.

### 2026-10-14 — config-ui-usability — reuse
- **Pattern**: Generate Playwright `page.route` stub bodies with `toJson(XSchema, create(XSchema, …))` from a fixture-home helper and use per-spec stateful stubs rather than mutating shared mock state — avoiding hand-written Connect-JSON errors and `fullyParallel` races. A global stamp in the shared mock raced `value-persists-after-save.spec.ts`.
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/219-config-ui-usability/design.md:142-148,180-186`; `fails.md` 2026-08 (hand-written Connect-JSON).
- **Rule it implies**: Save-then-refresh behaviour gets a spec-local stateful stub; the shared mock stays immutable (C-12/C-13).

### 2026-10-20 — fix-after-hours-positions-priced — design
- **Pattern**: When a derived value (a valuation mark) is computed wrongly in several downstream consumers, compute it once at the upstream chokepoint as an additive `optional` proto field, and keep a narrow consumer fallback (the old safe subset: two-sided mid only) for deploy skew. One rule replaces N copies, and either service can deploy first.
- **Evidence**: `services/xstockstrat-marketdata/internal/service/marketdata_service.go#withMark`; `services/xstockstrat-portfolio/internal/service/portfolio_service.go#markOf`; `packages/proto/marketdata/v1/marketdata.proto` `mark_price = 8`.
- **Rule it implies**: Prove the concurrency of a "runs alongside" lookup with a two-way handshake test that fails under a serial mutation (231 AC-12), not with timing.

### 2026-10-20 — offline-account-full-pnl — design
- **Pattern**: A consumer service needed a time-varying derived value (Day P&L, where the session rolls
  over with no event) from data owned upstream, and a reverse RPC edge would create a boot cycle. The
  design that worked:
  - The producer pushes a calendar-free, bounded superset of raw inputs (fills from the last 10 days)
    on its existing absolute-snapshot event.
  - The consumer owns all time and calendar interpretation and computes the value at read time.
  - Session-cutting by the producer at emit time was rejected: it couples the producer to the calendar,
    to its clock, and to the version of the cutting logic it runs.
- **Evidence**: `docs/roadmap/features/240-offline-account-full-pnl/design.md` (Chosen Approach §2.5,
  §4.4–4.5; Rejected Alternatives).
- **Rule it implies**: Push raw, bounded inputs and interpret them where the clock lives. Size the
  window from the worst-case gap (here ~4.5 days) with slack, and record it as a fixed invariant.

### 2026-10-20 — fix-agent-getconfig-deadline — design
- **Pattern**: Before adding a deadline to a read whose callers fall back with `except Exception`,
  check what each fallback *permits*. A hang can be an accidental fail-closed control. In DCR, a
  stalled config used to block `/oauth/register`. Once the read is deadlined, the fallback
  registers clients anyway, bypassing `registration_enabled=false` and the allowlist.
  The design labels this a security posture change and materializes a follow-up. It also
  corrects the comment that claimed identity enforced the allowlist.
- **Evidence**: `docs/roadmap/features/247-fix-agent-getconfig-deadline/design.md` (§4(b));
  `services/xstockstrat-agent/app/oauth_server.py:87-110`.
- **Rule it implies**: In a timeout or deadline fix, enumerate the fallbacks that open a security
  gate when the read fails. Record each one as a posture change, not as a plain fallback.
### 2026-10-21 — otel-metrics-logs-export — design
- **Pattern**: When a language's gRPC instrumentation emits spans but no RPC metric, derive the metric in-process from SERVER spans with a SpanProcessor (`on_end`) instead of adding a second interceptor stack. It reuses the status code the instrumentation already computed, needs no server-wiring edit, and one shared golden-vector file (`scripts/testdata/rpc-status-vectors.json`) keeps the per-language status rule and bucket boundaries identical to Go's native `otelgrpc`.
- **Evidence**: `docs/roadmap/features/274-otel-metrics-logs-export/design.md` § PR-A; recon.md § SDK capability probe (py instrumentation-grpc 0.63b1 and node 0.52.1 have no meter code).
- **Rule it implies**: Probe the pinned instrumentation for metric support before designing an RPC alert; when it is span-only, a span-derived recorder plus shared vectors beats per-language interceptors — but it inherits the span's blind spots (sampling, BaseException cancels), so pin those as explicit vectors.

### 2026-10-22 — 256-fix-offline-book-consistency — design
- **Pattern**: To give a ledger `StreamEvents` consumer a bounded retry, park according to the class of the
  error, not after a fixed count or time.
  - Deterministic errors (pgconn SQLSTATE class 22 or 23) park after N attempts.
  - Transient errors (connection, deadline, or SQLSTATE 08/40/53/57) never park.
  - Only unclassified errors fall back to the count AND elapsed bound.
  - An error-blind bound drops events during any outage longer than the bound. It also stalls the shared stream
    for the whole bound on a poison event.
  - The wrapper sits around the handler, keyed by `event.Sequence`, so the shared reconnect loop is left as it
    is.
  - Because `lastSeq` starts at 0 on boot, every deploy replays parked events, and an absolute (idempotent)
    handler self-heals on that replay.
- **Evidence**: `docs/roadmap/features/256-fix-offline-book-consistency/design.md` §3;
  `services/xstockstrat-portfolio/internal/service/portfolio_service.go:186`, `:205-209`.
- **Rule it implies**: A retry bound on an event consumer must not park transient failures. Document the
  recovery path for parked events, such as a boot replay or a sweep.

### 2026-10-22 — fix-identity-auth-code-race — ordering
- **Pattern**: In a claim-then-issue redemption (a conditional `UPDATE … RETURNING` claim plus a same-transaction
  successor INSERT), do any step that can throw but writes nothing, such as minting a JWT, *before* the claim
  transaction. Return the result only *after* COMMIT. A throw after a durable claim burns the single-use
  credential and leaves an orphan successor row. Minting first costs only signatures the losing racers throw away,
  and needs no callback coupling between the transaction helper and the JWT minting.
- **Evidence**: `docs/roadmap/features/265-fix-identity-auth-code-race/design.md` §1 Phase B (the `jwtSecret`
  getter throws when `JWT_SECRET` is unset, IDENTITY-1). The RED test runs with `JWT_SECRET` unset and asserts
  code 13, `consumedAt` null and 0 inserts.
- **Rule it implies**: For every single-use claim, list which post-claim steps can throw. Move each one before the
  claim or inside the transaction, or record it as an accepted residual.

### 2026-10-22 — fix-agent-client-deadlines — design
- **Pattern**: Deadlining an inbound token-validation call means the backend's slowness now reaches the
  auth edge. If that failure maps to the existing 401 with `WWW-Authenticate`, an OAuth client re-authorizes.
  The re-auth goes through the same stalled identity service, so the user is effectively logged out.
  The design gives the validator a three-way result instead: claims, invalid, or backend-unavailable.
  The validator still never raises. Backend-unavailable (`DEADLINE_EXCEEDED`/`UNAVAILABLE`) maps to
  503 *without* `WWW-Authenticate`; only a genuinely invalid token gets the 401 with the re-auth pointer.
- **Evidence**: `docs/roadmap/features/273-fix-agent-client-deadlines/design.md` (§3);
  `services/xstockstrat-agent/app/main.py:164-174`, `app/auth.py:58-61`.
- **Rule it implies**: When an auth-path dependency becomes able to fail fast, keep "cannot verify" separate
  from "verified invalid". Fail closed with a retryable 5xx, not a credential-revoking 401.

### 2026-10-27 — homelab-compose-deploy — design
- **Pattern**: Re-pull every sibling repo the feature deploys into before approving the design, and recon its newest
  infrastructure code as the contract. Round 6's pull of homelab-edge found the provisioned database/role names
  (`xstockstrat-<env>` / `xstockstrat_<env>`) differed from the names the design had hardcoded from an earlier answer,
  and that its Gatus probed a UI path that did not exist — both would have failed every deploy or alerted forever.
- **Evidence**: `docs/roadmap/features/279-homelab-compose-deploy/recon.md` "Addendum 2026-10-27" (E1, R6-1);
  homelab-edge `inventories/prod/group_vars/all/main.yml:118-133`, `roles/stack/templates/gatus-config.yaml.j2:77,95`.
- **Rule it implies**: For cross-repo infra features, the other repo's provisioning code outranks an earlier verbal
  value; re-read it at the last design gate and record which commit the design was grounded in.

### 2026-10-31 — signal-watchlist-expiry-pruning — design
- **Pattern**: When an operator tool decides a destructive action from another service's data (here: portfolio entries
  vs `ingest.newsletter_signals`), recompute the decision from that data **inside each write statement**, not from a
  precomputed plan — a check-then-act across two services' commits has no shared lock, so a signal ingested between the
  report and the write otherwise gets its entry removed. Pair it with "the tool only marks; the owning service's one
  existing deleter removes", which also avoids a second deleter, lock-order inversions, and giving a CLI the service's
  mTLS/ledger identity.
- **Evidence**: `docs/roadmap/features/281-signal-watchlist-expiry-pruning/design.md` §5 (APPLY recompute, mark-then-prune);
  round-3/4 adversary findings recorded in its `context.md`.
- **Rule it implies**: re-check foreign-schema state in the write statement; one deleter per resource; a destructive
  operator path takes an expected-count bound and lists the exact rows for the reviewer.

### 2026-11-02 — legacy-authors-confirm-resolve — design
- **Pattern**: When an operator CLI gains an interactive prompt, make it validate-all-then-write-once (one write site after every prompt), load its input file lazily and strictly, and write each acceptance scenario's answer sequence against the real prompt count — a scripted `y` that lands on an earlier prompt otherwise fails silently with exit 0. Pair it with an explicit non-interactive path (`--yes` plus explicit flags) and a one-line "not confirmed" notice instead of a TTY switch.
- **Evidence**: `docs/roadmap/features/284-legacy-authors-confirm-resolve/design.md` (flow, rejected TTY gate); round-1 adversary finding that `@AC-8`/`@AC-17` answer sequences mismatched the prompt count.
- **Rule it implies**: count the prompts in every interactive scenario's `When`; a twin of a library predicate that cannot be imported (frozen file) gets a parity test, not a comment alone.

### 2026-11-03 — sops-secrets-migration — design
- **Pattern**: Binding a reusable workflow's job to a GitHub Environment (to read an env-scoped key such as `SOPS_AGE_KEY`) makes any same-named environment secret silently override the secret its caller passed. The homelab `MTLS_CA` env secret would have replaced DO's `DEV_/PROD_MTLS_CA` and re-minted every leaf off a foreign CA, with no error, because the formats match. The fix makes shadowing structurally impossible: callers pass `secrets: inherit`, and the job reads fallbacks only under prefixed names that no environment secret uses (`secrets[format('{0}_K', P)]`, with `P` built from literal operands and never `cond && secrets.A || secrets.B`, which falls through on empty). A static test pins the right-hand side of every fallback line, so a crossed mapping can't be seeded permanently into the new store.
- **Evidence**: `docs/roadmap/features/286-sops-secrets-migration/design.md` (C4, AC-22 static rules, Rejected Alternatives); round-1 adversary blocker O1 and round-3 major (RHS pinning) in its `context.md`.
- **Rule it implies**: before adding `environment:` to a job that receives caller-passed secrets, list the environment's secret names and never read a caller value under a name an environment secret could hold; pin secret-mapping lines with a static test whenever a migration snapshots their values.

### 2026-11-04 — fix-opportunity-composite-score — design
- **Pattern**: When a score's colour bands are a judgement call, put the band edges to the operator as one explicit question with concrete numbers (±0.05 / ±0.08 / 5-tier), calibrated to the metric's reachable range and a named reference point ("one maxed axis must read positive"), instead of an open-ended adversarial round.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/221-fix-opportunity-composite-score/design.md` lines 3-4, 16-19; `services/xstockstrat-ui/src/lib/scoreDisplay.test.ts:78`
- **Rule it implies**: Threshold or band choices for a derived score must be justified against that score's reachable range and at least one named reference value, not inherited from another metric.

### 2026-11-04 — fix-stored-edgar-periods — design
- **Pattern**: For tables that keep only the first write (`ON CONFLICT DO NOTHING`), stamp each row with a derivation version; upgrade only the derived columns with a `version < $new` guard in SQL (idempotent, race-safe), leave as-reported/identity columns alone; pin a golden hash of the builder's output over a fixture per version so changing semantics without a bump fails CI.
- **Evidence**: `services/xstockstrat-marketdata/internal/edgar/derivation_version_test.go`; `services/xstockstrat-marketdata/docs/context-constitution.md:29` (MARKETDATA-13); `git show 1ed63958:docs/roadmap/features/223-fix-stored-edgar-periods/design.md` lines 17-25
- **Rule it implies**: Any change to how a pinned/idempotent row's value is computed ships with a version bump and an upgrade path; never rely on a manual purge.
### 2026-11-04 — fix-stored-edgar-periods — ordering
- **Pattern**: When stacked bug fixes share one derivation version, ship them together and run one combined re-derivation (one purge/re-backfill, not two).
- **Evidence**: `docs/roadmap/features/223-fix-stored-edgar-periods/feature.md` Next Action; `docs/roadmap/features/merge-order.md:75`
- **Rule it implies**: Coordinate data re-derivation across stacked fixes before execute, not after deploy.
### 2026-11-04 — fix-edgar-quarterly-roe — design
- **Pattern**: Group defects that need the same stored-data repair so one shared mechanism (`derivation_version` + conditional upsert) and one re-backfill heal them all; ship the semantics fix first, then the re-derivation.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/222-fix-edgar-quarterly-roe/design.md` lines 5-6; `git show 1ed63958:docs/roadmap/features/222-fix-edgar-quarterly-roe/implementation-spec.md` lines 33-34
- **Rule it implies**: When a fix changes the semantics of persisted derived data, find sibling defects on the same table and share one re-derivation pass.
### 2026-11-04 — fix-edgar-quarterly-roe — design
- **Pattern**: Key XBRL flow facts by the fact's own period (start/end), never the filing's fy/fp — a 10-Q's comparative column carries the same fy/fp as the current period.
- **Evidence**: `services/xstockstrat-marketdata/internal/edgar/edgar_client.go:354-356`; `services/xstockstrat-marketdata/internal/edgar/ttm_roe_test.go:13,28`
- **Rule it implies**: Any new EDGAR flow-metric derivation keys on fact period and includes a comparative-column trap test (possible MARKETDATA-* candidate).

### 2026-11-04 — edgar-fundamentals-enrichment — perf
- **Pattern**: To serve "latest row as-of T" from an append-only history whose list RPC pages oldest-first, add a dedicated single-row `ORDER BY … DESC LIMIT 1 WHERE filed_date < asOf` read. Do not reuse the paged list (full scan) or a bounded lookback (misses slow filers); the no-look-ahead guard moves into SQL.
- **Evidence**: `services/xstockstrat-marketdata/internal/repo/marketdata_repo.go:773-780`; `git show 1ed63958:docs/roadmap/features/211-edgar-fundamentals-enrichment/implementation-spec.md` lines 658-660
- **Rule it implies**: A "latest-as-of" read gets its own indexed DESC LIMIT 1 query; when history mixes period granularities (annual and quarterly) decide the period-type preference explicitly.

### 2026-11-04 — private-by-default-templates — ordering
- **Pattern**: A change that both threads a new identity through many callers and then enforces it was split into two releases. Release N (224) accepts and honors the owner headers but still tolerates headerless calls, with expand-only schema. Enforcement and contract (fail-closed, bypass removal, NOT NULL, trigger and old-table drops) became a separately numbered follow-up feature (225), gated by a `merge-order.md` row and a CI `migration-contract-gate` (`-- contract-of:` header; the expand file must already be on `origin/main`, never in the same PR). A rolling deploy or an analysis-only rollback otherwise sends headerless calls that darken the fundamentals blend and reject fundsignal.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/224-private-by-default-templates/design.md` lines 208-209 (rejected big-bang), 258-260 (follow-up); `scripts/check-migration-contract.sh`; `docs/roadmap/features/merge-order.md:73`.
- **Rule it implies**: For any change that makes existing callers newly required to carry identity or a column, ship a tolerant release first and enforce in a named follow-up feature (C-14 deferral form) with a CI gate. Never enforce in the same release that starts sending the data.

### 2026-11-04 — private-by-default-templates — design
- **Pattern**: A rollback-compat shim for ownership data must resolve the owner exactly or fail closed, never default into a convenient owner. The ingest N-1 `BEFORE INSERT` trigger on `newsletter_signals` fills `user_id` from the slug's unique holder and otherwise RAISEs. The rejected first design ("system, else `SEED_USER_ID`") would have filed other users' private signals under the seed user on a rollback. The trigger is created only in the one-shot "column absent" branch so a post-contract dirty replay cannot re-create it.
- **Evidence**: `services/xstockstrat-ingest/migrations/013_signal_ownership_templates.up.sql:35-56`; `git show 1ed63958:docs/roadmap/features/224-private-by-default-templates/design.md` lines 23, 214-215.
- **Rule it implies**: N-1 compatibility triggers and defaults on tenant-owned tables must raise when the owner is ambiguous. An N-1 failure is acceptable during a rollback window, and a silent mis-owned row is not.

### 2026-11-04 — private-by-default-templates — design
- **Pattern**: Cross-service atomic copy without a distributed transaction: the orchestrator writes an intent row; the owning service inserts the copies as pending-hidden rows (never cached) in one batched transaction; the business row and the compare-and-swap `PENDING→COMMITTED` share one transaction; abort goes `PENDING→ABORTING`, hard-deletes the copies and evicts the cache; a periodic sweep resolves stranded intents (idempotent resolve call). Only the sweep and the request path may call the resolve RPC, via a dedicated SAN-bound caller id.
- **Evidence**: `services/xstockstrat-analysis/app/repositories/template_intents.py:26` (`cas`); `services/xstockstrat-analysis/app/handlers/servicer.py:353,6208` (`_INTENT_STALE_SECONDS`, sweep); `git show 1ed63958:docs/roadmap/features/224-private-by-default-templates/design.md` lines 136-141.
- **Rule it implies**: When one user action must create rows in two services, use an intent table with CAS transitions plus hidden-until-committed rows and a reconcile sweep. Do not make the second service's rows visible before the owning transaction commits.

### 2026-11-04 — private-by-default-enforce-contract — ordering
- **Pattern**: When tightening a provider's inbound identity gate (headerless -> `UNAUTHENTICATED`) in a multi-service platform, sequence the work so every in-repo consumer's outbound header construction is made fail-closed and tested first, and only then land the providers' gates. Here analysis `owner_metadata` (Steps 6-7) preceded the indicators (12-13) and ingest (17-18) gates, so the live loop, P&L consumer, fundsignal producer and template saga never sent a headerless call to a provider that had begun rejecting it. The dependency was written into the spec's Step Dependencies ("Steps 6-7 must precede Steps 12 and 17").
- **Evidence**: `git show 1ed63958:docs/roadmap/features/225-private-by-default-enforce-contract/implementation-spec.md` lines 15-17 and 69 (Execution Summary phase 3; Step Dependencies); `services/xstockstrat-analysis/app/identity.py`.
- **Rule it implies**: Order a fail-open -> fail-closed rollout consumer-side first (builder + containment + tests), provider-side gate second; encode it as an explicit step dependency, not an assumption.

### 2026-11-04 — fix-otel-trace-export — ordering
- **Pattern**: In a dependency-swap bug fix (old client library replaced by a new one), install the NEW dependency before capturing the RED and remove the OLD one only after it. Otherwise the RED fails on `MODULE_NOT_FOUND`/import, which looks red but proves nothing about the defect. It also pulls adjacent test patch-targets (here the agent `test_telemetry.py` repoint from `proto.grpc` to `proto.http`) into the service step, because that suite breaks the moment the old package is uninstalled. When such a file is shared with the test step, stage only the one hunk.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/226-fix-otel-trace-export/implementation-spec.md:21-26` (Red-before-green ordering) and `:44-46`; feature 226 `context.md` 2026-10-14 sdd-spec session.
- **Rule it implies**: A spec for a library swap orders `add new dep -> RED on behaviour -> change code -> remove old dep`, and its RED capture must quote a behavioural failure (e.g. "no POST /v1/traces"), not an import error.

### 2026-11-04 — fix-opportunities-read-hangs — design
- **Pattern**: To bound an asyncpg read on a saturated small pool, do not wrap each await in `asyncio.wait_for`: cancelling a query triggers a shielded, unbounded connection release/reset plus a CancelRequest against the already-saturated DB, and a fixed per-await timeout fails slow-but-completing reads. Use one request-scoped budget instead: `pool.acquire(timeout=remaining)`, an unmanaged short read transaction with `SET LOCAL statement_timeout = <remaining ms>` re-armed before every statement (server-side abort), a hard backstop (`budget + grace`) over acquire/BEGIN/body/COMMIT only, bounded rollback+release, and terminate on backstop/cancel. A managed `async with conn.transaction()` is wrong here (its cancel-time ROLLBACK blocks and masks the original error).
- **Evidence**: `services/xstockstrat-analysis/app/repositories/read_budget.py:12-13,62-110`; rejected-alternatives rationale only in `git show 1ed63958:docs/roadmap/features/227-fix-opportunities-read-hangs/design.md` lines 78-99, 309-315.
- **Rule it implies**: Reuse `budgeted_read` / `is_transient_db_error` for any new analysis read that must have a hard latency bound; do not add per-await `wait_for` or a service-wide `command_timeout` (it aborts legitimate backtest/materializer queries).
### 2026-11-04 — fix-opportunities-read-hangs — ordering
- **Pattern**: A deadline fix cannot be proven red by simply running the new test on the buggy tree: the pre-fix code has no bound, so the RED run hangs instead of failing (P-06 unmeetable). Every stall-injection test carries its own outer guard (`asyncio.wait_for(..., 10)`; Go: goroutine + `select` on `time.After(5s)` -> `t.Fatal`) so the red failure is the guard tripping, and the green run proves the real bound fired well inside it. In 227 the observed reds were exactly these guard trips (AC-1, AC-4, G5 stalls, Go AC-3/G10). An AC-2 style test must also assert the stalled handler was actually entered, or it passes vacuously.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/227-fix-opportunities-read-hangs/design.md` line 257; `git show 1ed63958:docs/roadmap/features/227-fix-opportunities-read-hangs/context.md` lines 108, 136, 157, 164.
- **Rule it implies**: In /sdd-spec for any timeout/deadline/stall test, require a hang guard in the test itself and (for cross-process stalls) an assertion that the stalled dependency was reached; reject a red step whose failure mode is a runner timeout.

### 2026-11-04 — fix-indicators-sandbox-matrix — design
- **Pattern**: When a resource cap (here `RLIMIT_DATA`) bounds a counter that already includes a host-dependent baseline (interpreter plus numpy/pandas imports, about 75-88 MiB, varying by host, Python build and wheel), define the configured limit as headroom above a baseline measured in the child right before the cap is set, fail-closed if the probe fails. An absolute cap leaves a user budget of `cap - baseline`, so raising it only moves a flake. The suspected cause (`OPENBLAS_CORETYPE`) was refuted by bisecting the minimum passing cap across variables (coretype, CPU affinity, thread pinning, arena count) before any design was chosen.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/228-fix-indicators-sandbox-matrix/recon.md:15-47` (measured table); `services/xstockstrat-indicators/app/services/sandbox.py:61,283-288`; `services/xstockstrat-indicators/tests/test_sandbox_isolation.py:205-250` (`TestMemoryHeadroom`, `TestBaselineProbe`).
- **Rule it implies**: For a flaky limit failure, bisect the minimum passing limit per suspected variable first, and prefer a measured-baseline-relative limit over a bigger absolute number.

### 2026-11-04 — fix-book-portfolio-page — perf
- **Pattern**: A latest-row-per-key batch read over a time-partitioned hypertable should be `unnest($1::text[]) CROSS JOIN LATERAL (… WHERE key = s.sym AND time >= $cutoff ORDER BY time DESC LIMIT 1)`, not `DISTINCT ON (key) … ORDER BY key, time DESC` plus a window. The LATERAL form reads ~1 tuple per key (Apache TimescaleDB has no SkipScan, so DISTINCT ON still reads every in-window row), and because it is the same shape as the singular `LIMIT 1` reader, batch == serial parity holds by construction. Pair it with per-query `pgx.QueryExecModeExec` so the cutoff is constant-folded and chunks are excluded at plan time.
- **Evidence**: `services/xstockstrat-marketdata/internal/repository/marketdata_repo.go:389-398` (`latestQuotesBatchSQL`); `git show 1ed63958:docs/roadmap/features/229-fix-book-portfolio-page/design.md` lines 31-37 and 211-212. Supersedes the 2026-09-16 quote-fanout-batching reuse entry ("DISTINCT ON … NOT a generalization of the singular LIMIT 1").
- **Rule it implies**: for latest-per-key reads on hypertables, bound the time range and use LATERAL `LIMIT 1`; verify chunk exclusion and lock count with staging EXPLAIN/`pg_locks` (shape-only unit tests do not prove it).

### 2026-11-04 — fix-book-portfolio-page — design
- **Pattern**: Bounding a read with a recency window and pruning with retention is not enough: every WRITE path into the same table needs an age guard (`cacheQuote` skips nil, no-time and out-of-window quotes yet still returns them to the caller). Otherwise halted/delisted symbols re-create dropped chunks every poll, and a zero-valued timestamp from an ignored parse error creates a year-0001 chunk. Apply the helper at every insert site and prove it with a grep (`s.repo.InsertQuote` count = 0).
- **Evidence**: `services/xstockstrat-marketdata/internal/service/marketdata_service.go:1079-1087`; `git show 1ed63958:docs/roadmap/features/229-fix-book-portfolio-page/design.md` lines 57-64; adversary round 2 in context.md (2026-10-17).
- **Rule it implies**: a design that adds a read window or retention to a table must enumerate every insert site and state the write-side guard; retention without a write guard is not self-limiting.

### 2026-11-04 — fix-book-portfolio-page — design
- **Pattern**: For a batch RPC that fans in per-item upstream fetches, a cold-fetch failure should return the warm subset and OMIT failed items (never zero-priced) with a WARN carrying the count and error, and each correctness-critical consumer then fails closed on its own (GetPnL returns `UNAVAILABLE` via exported `ErrQuotesUnavailable` when a needed symbol is missing; the snapshot writer skips when nothing was priced). Mapping the new status needs a handler classifier plus a `toGRPCError` case, since no other portfolio RPC emitted Unavailable.
- **Evidence**: `services/xstockstrat-portfolio/internal/service/portfolio_service.go:729-757`; `services/xstockstrat-portfolio/internal/handler/portfolio_handler.go:424-427`; `git show 1ed63958:docs/roadmap/features/229-fix-book-portfolio-page/design.md` lines 70-76, 153-172.
- **Rule it implies**: omit-never-fail on the producer side only works with an explicit fail-closed rule on each consumer where a missing item would otherwise become a silent 0; record both halves in the design.

### 2026-11-04 — fix-etf-flag-fill — design
- **Pattern**: When a request-triggered handler hands work to an in-process background worker through a dedup'd queue, carry the trace id as a plain string on the queue item (`etfFillItem{sym, traceID}`), read once before the lock via `middleware.FromContext(ctx).TraceID`. The pending-dedup admits exactly one enqueuer per key, so that enqueuer is the single origin; the worker keeps its own loop ctx for cancellation (the request ctx dies when the RPC returns). This satisfies the no-C-03-waiver rule without tying the fetch to the request lifetime.
- **Evidence**: `services/xstockstrat-marketdata/internal/service/etf_flags.go:31-32,79,105`; test routed through the real interceptor at `services/xstockstrat-marketdata/internal/service/etf_flags_test.go:578-583` because `FromContext` reads the unexported `propKey{}` (`internal/middleware/propagation.go:10,21`); design rounds in `git show 1ed63958:docs/roadmap/features/230-fix-etf-flag-fill/design.md` (Chosen Approach 1, Rejected Alternatives 1-2).
- **Rule it implies**: Background work fed by a request carries the trace-id string on its queue item, never the request ctx and never a "no originating request" claim; trace tests must go through `UnaryServerInterceptor`, not a bare `metadata.NewIncomingContext`. Extends the C-03 / trace-propagation norm (cf. insights.md:755 for the Python create_task variant).
### 2026-11-04 — fix-etf-flag-fill — ordering
- **Pattern**: When a regression-guard test already passes on trunk (fix owned by a predecessor, P-06 waiver) or the RED must be shown without committing a broken tree, capture RED without touching tracked files: `go test -overlay` swapping in the pre-change source (or an untracked probe test), and for a pure guard a temporary mutation (e.g. negative-cache the closed-gate skip -> `source calls = 0, want 1`) reverted before commit. Record both the waiver and the RED evidence in context.md.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/230-fix-etf-flag-fill/context.md` Step 3 (RED probe via overlay, zero Info records), Step 4 (committed suite run against overlaid pre-Step-3 `etf_flags.go`), Step 5 (mutation RED); resulting test `services/xstockstrat-marketdata/internal/service/etf_flags_test.go:186`.
- **Rule it implies**: A P-06 waiver is acceptable only with a non-vacuity proof (overlay RED or mutation RED) recorded at execute; extends P-06 / insights.md:243,404.

### 2026-11-04 — offline-account-full-pnl — design
- **Pattern**: An unverified data-format assumption that every downstream calculation depended on (what instant a stored daily bar's timestamp encodes, hence which session date it belongs to) was closed by sampling real staging rows through the read-only `query_bars` MCP tool at /sdd-spec time, then pinning the sampled timestamps as golden test vectors before any Day P&L code was written. The sample straddled EDT, EST and a DST boundary, and it also exposed an unexpected fact (the still-forming bar is stored during the live session) that justified an acceptance scenario. The design had only reasoned about candidate mappings ("+12h UTC", "NY date of t") and rejected two of them.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/240-offline-account-full-pnl/implementation-spec.md` lines 36-47 ("Blocking design risk resolved"); `services/xstockstrat-portfolio/internal/marketsession/marketsession_test.go:19` (`TestSessionDate_GoldenStagingBars`).
- **Rule it implies**: When a design depends on an external timestamp/format convention, make "verify against real rows and pin them as golden vectors" a blocking step that precedes the code consuming it; do not settle the convention by argument alone.

### 2026-11-04 — fix-config-audit-author-spoof — design
- **Pattern**: When a proto field is deprecated in place and the production caller stops setting it, assert its absence in Go tests through descriptor reflection (`req.ProtoReflect().Descriptor().Fields().ByName("author")` then `Has`) instead of reading `req.Author`. The reflection read names no deprecated Go symbol, so there is no SA1019 and no `nolint`; it also gives a genuine RED when the field is re-inserted.
- **Evidence**: `services/xstockstrat-trading/internal/service/trading_reconciliation_test.go:795-797`; `git show 1ed63958:docs/roadmap/features/241-fix-config-audit-author-spoof/context.md` (sdd-spec session, "P-06 RED" decision; Step 5/6 sessions).
- **Rule it implies**: Complements insights.md:1200 and fails.md:1424: assert absence of a deprecated field by reflection, not by reading the deprecated accessor.

### 2026-11-04 — fix-config-audit-author-spoof — design
- **Pattern**: Before adding an earlier guard that returns an already-used status code, grep the existing rejection tests that assert only the code (no message) and make them `assert.match` their own message; otherwise they keep passing on the new guard and stop proving what they claim. Here, `MISSING_AUTHOR_ERROR` (code 3) was placed before the enum/bounds checks, so four code-only INVALID_ARGUMENT tests (including `intVal 56`, found at spec time) would have passed vacuously.
- **Evidence**: `services/xstockstrat-config/src/__tests__/setConfigScalarBounds.test.ts:100,109,118`; `services/xstockstrat-config/src/__tests__/tradingStateValidation.test.ts`; `git show 1ed63958:docs/roadmap/features/241-fix-config-audit-author-spoof/design.md:139-144`.
- **Rule it implies**: A new guard that shares a status code with existing guards must come with a message-level assertion sweep of the tests behind the older guards (extends fails.md:801).

### 2026-11-04 — fix-push-untargeted-broadcast — design
- **Pattern**: When a bug fix narrows the default audience of an empty-target/broadcast path, enumerate every producer that emits through that path and classify each as per-owner (set the target at the source) or system-wide (admin/default audience is intended). Product-spec review found the callers the triage had missed (trading per-account CRITICAL halt/reconciliation alerts, agent `emit_alert broadcast=true`, marketdata/ingest/fundsignal alerts), and the split kept the fix bounded: portfolio + analysis targeted in-feature, trading filed as a C-14 defect report, systemic alerts left admin-only.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/242-fix-push-untargeted-broadcast/context.md` lines 96-99 (re-review warning 3) and 654-666 (Step 16); `git show 1ed63958:docs/roadmap/features/242-fix-push-untargeted-broadcast/design.md` lines 207-212.
- **Rule it implies**: In /sdd-story and /sdd-design for any audience-narrowing fix, list all producers of the default-audience path in the Consumer Surface, mark each per-owner or system-wide, and file a defect report with a `.status` sidecar for any per-owner producer left out of scope (C-14) before merge.

### 2026-11-04 — fix-python-config-stored-zero — design
- **Pattern**: Cross-cutting normalization of config reads (clamp a stored 0 to the default) is a module-level function that takes `cfg` and calls `cfg.get_*` (`int_positive(cfg, key, default)`), not a method on the watcher class. The design rejected the method form because un-spec'd `MagicMock` doubles swallow a new attribute and cut off per-test `side_effect` overrides, including the test behind feature-186 @AC-8. The default literal stays the single existing argument at each read, so no new constant is added.
- **Evidence**: `services/xstockstrat-analysis/app/config/watcher.py:142-155` (`int_positive`/`float_positive`/`str_nonempty`); `git show 1ed63958:docs/roadmap/features/244-fix-python-config-stored-zero/design.md` lines 193 (rejected watcher-method clamp) and 24 (overrides still reach the read).
- **Rule it implies**: When adding behaviour to every read of a mocked collaborator, put it in a free function that calls the collaborator's existing accessors, so existing doubles and overrides keep working (reinforces C-08/P-06, no new ID).

### 2026-11-04 — fix-python-config-stored-zero — design
- **Pattern**: Flipping a shared accessor's semantics across many call sites is guarded by a per-service AST scan that freezes an exhaustive per-key classification, not by comments or a hand inventory. Rules: keys are string literals; the read-key set equals `HONOUR_KEYS` and the clamp-key set equals `FR3_KEYS`, checked in both directions; the two sets are disjoint; each key has exactly one default across all readers; an honour key whose name matches a hazard regex needs a `ZERO_IS_LEGIT` reason; every `FR3_KEYS` member appears as a literal in a non-guard test. The design calls it "a tripwire, not proof" and pairs it with real-snapshot runtime rows.
- **Evidence**: `services/xstockstrat-analysis/tests/test_config_read_classification.py` (34/36/8 keys), the ingest and indicators copies of the same file; `git show 1ed63958:docs/roadmap/features/244-fix-python-config-stored-zero/design.md` lines 86-103.
- **Rule it implies**: A change that alters the meaning of a widely used accessor ships with a machine-checked classification of every call site, and a new call site must be added to a set to pass CI.

### 2026-11-04 — fix-python-config-stored-zero — ordering
- **Pattern**: When a fix is "flip the semantics, then add guards that restore today's result", the guard tests are RED only against the flipped tree (under the old behaviour the default already comes back). So the flip step must precede the guard step, and a test step that lands after its service step shows RED by checking out the prior step's app files (`git checkout <sha> -- <files>`, restored before GREEN) or by an uncommitted scratch test.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/244-fix-python-config-stored-zero/context.md` lines 229-230 (/sdd-spec) and 406-408 (Step 4 RED: 8 failed, 133 passed); `git show 1ed63958:docs/roadmap/features/244-fix-python-config-stored-zero/implementation-spec.md` lines 156-157.
- **Rule it implies**: In /sdd-spec, order steps by the tree on which each test is RED, and say so in Step Dependencies; a guard written before the flip cannot be proven.

### 2026-11-04 — fix-screener-symbol-isolation — design
- **Pattern**: To isolate one item's failure inside an `asyncio.gather` fan-out, wrap the per-item coroutine in a helper that catches `except Exception` and returns `(row, exc_or_None)`, instead of `gather(return_exceptions=True)` plus an isinstance split. `CancelledError` (BaseException) passes through by construction so an outer deadline still cancels the scan; the failing item's identity comes back with the pair so no symbol recovery or re-raise branch is needed. Carry the "failed" fact as a flag on the row created at failure time and zip it into the sort key, not as a closure set of failed ids: the input list is not deduped, so an id set mis-sorts a healthy duplicate.
- **Evidence**: `services/xstockstrat-analysis/app/services/screener.py:240-246` (`_eval_symbol_isolated`), `:170` (flag zipped into sort pairs); `git show 1ed63958:docs/roadmap/features/245-fix-screener-symbol-isolation/design.md` § Chosen Approach item 1-2, § Rejected Alternatives (`gather(return_exceptions=True)`, `failed_syms` set).
- **Rule it implies**: reuse this wrapper shape for the two open sibling gathers (`servicer.py:3983`, `:5776`); a per-item failure flag lives on the item's own row, never in a side set keyed by an input that may repeat.

### 2026-11-04 — fix-screener-symbol-isolation — design
- **Pattern**: A test of the outer deadline (servicer `wait_for` → DEADLINE_EXCEEDED) is blind to an inner handler that wrongly swallows `CancelledError`: on CPython 3.13 `gather` still propagates the cancel via `_cancel_requested`, so the outer test stays green under an `except BaseException` mutation. Prove cancellation passthrough with an engine-level test where one child raises `CancelledError` and `screen()` must raise it, then run the mutation to confirm the test goes red.
- **Evidence**: `services/xstockstrat-analysis/tests/test_screener.py:844` (`test_cancelled_error_in_symbol_eval_propagates`) vs `services/xstockstrat-analysis/tests/test_analysis_servicer.py:1322` (`test_scan_deadline_aborts_deadline_exceeded`); mutation (a) result in `git show 1ed63958:docs/roadmap/features/245-fix-screener-symbol-isolation/context.md` Session 2026-10-28 Step 3.
- **Rule it implies**: when a fix adds a catch-all around concurrent work, the cancellation guard needs its own engine-level test, and a preservation test is only credited with teeth after a mutation run shows it fail.

### 2026-11-04 — fix-fundsignal-neutral-score — design
- **Pattern**: When a producer has no real data for a record, encode that as absence (do not emit or store it), not as an in-band neutral value. The candidate placeholders each failed a downstream round trip: conviction 0.0 is stored as NULL by ingest and read back as 0.0, and `compute_signal_score` turns conviction 0 into 0.5; a repeated 0.5 is not caught by ingest dedup because `valid_until` moves daily. Only skipping the record survived the trace, so the fix leaves a symbol out of `scores` (skip by omission) and logs one aggregated WARN.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/246-fix-fundsignal-neutral-score/recon.md` lines 260-264 (risk 8); `services/xstockstrat-ingest/app/handlers/servicer.py:1024` and `:1270`; `services/xstockstrat-analysis/app/services/scoring.py:31`; `services/xstockstrat-analysis/app/engine/fundsignal_loop.py:240-241`.
- **Rule it implies**: before choosing a "no data" representation (neutral score, zero, hold), trace it through storage and every consumer; if any hop re-maps it to a real-looking value, the only safe encoding is not producing the record.

### 2026-11-04 — fix-fundsignal-neutral-score — ordering
- **Pattern**: When production code is about to read a new attribute that existing test doubles (`SimpleNamespace`) lack, order the test step first and make its opening change a behaviour-neutral migration of the doubles to a real proto-message factory with an empty default for the new field, followed by the RED tests. The migration passes on the unfixed tree (74 pre-existing tests green), so the 13 new RED tests are the only failures (1276 passed, 13 failed), and the later production change cannot raise `AttributeError` in unrelated tests. This avoids both a defensive `getattr(..., ())` in production and a repo-wide fixture rewrite.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/246-fix-fundsignal-neutral-score/implementation-spec.md` lines 38-41 (why the test step goes first), 87-91 (Step Dependencies) and 192-199 (behaviour-neutral consumer migration); `git show 1ed63958:docs/roadmap/features/246-fix-fundsignal-neutral-score/context.md` lines 520-527 and 541-543; `services/xstockstrat-analysis/tests/conftest.py` (`fundamentals_row`).
- **Rule it implies**: in a TDD pair where the service step adds a read of a field the fixtures do not carry, put the fixture migration in the test step ahead of the RED tests, keep it behaviour-neutral, and bound its blast radius to the consumers found by grep (see fails.md:1352, fails.md:726).

### 2026-11-04 — fix-ledger-trimmed-notify-payload — design
- **Pattern**: When an ordered, synchronous fan-out (LISTEN/NOTIFY → per-stream flush) needs an async enrichment step for some events, resolve once in the notifier through one serial FIFO, not per subscriber or per stream. The bypass for already-complete rows must also test that nothing is draining and the queue is empty. Per-subscriber awaits put an `await` into the synchronous LEDGER-2 flush and let later events overtake the resolved one, which `maxSeq` dedup then drops.
- **Evidence**: `services/xstockstrat-ledger/src/services/eventNotifier.ts:148` (`!this.draining && this.queue.length === 0 && row.payload !== undefined`); `git show 1ed63958:docs/roadmap/features/248-fix-ledger-trimmed-notify-payload/design.md:175-176,336-338,187-190` (round-2 objection 1, rejected per-subscriber resolve).
- **Rule it implies**: Any async step added to an ordered live fan-out keeps one global FIFO, makes the fast-path predicate `!draining && queue empty && no enrichment needed`, and guards against a stale in-flight drain after a generation bump. Order-sensitive consumers (`@AC-2 @feature-042` seal ordering) are the regression check.

### 2026-11-04 — fix-ibkr-request-signing — design
- **Pattern**: To test a signed or crypto-handshake protocol with no live account, commit known-answer vectors produced by an independent reference implementation (generator script with pinned SHA, date and run command in its header, regeneration checked byte-identical) and make the test fake REPLAY them by string equality. A fake that re-implements the DH/RSA/HMAC server side shares the client's guesses and can only echo them back. Here the strict `IBKRAuthHandler` rejected the legacy signature (RED `GetOrder: status 401`) and passed only for the vector signature (GREEN).
- **Evidence**: `git show 1ed63958:docs/roadmap/features/249-fix-ibkr-request-signing/design.md` lines 169-176, 228-229; `services/xstockstrat-trading/internal/testdata/ibkr/gen_vectors.py:1-9`; `services/xstockstrat-trading/internal/testdata/ibkr.go:95-114`.
- **Rule it implies**: Known-answer vectors come from a pinned external reference, never from the code under test; the fixture header records SHA, date and generator command. Note it proves self-consistency only, not that the real service accepts the shape (`fails.md:481-484` still applies; schedule a paper smoke).

### 2026-11-04 — fix-ibkr-request-signing — design
- **Pattern**: For retrying a non-idempotent broker write after a session-token 401, split outcomes by "was anything sent". Errors raised before the POST (session mint, handshake, conid lookup) are flattened (`%v`) so the order path records a definite REJECTED. A 401 is retried once, guarded by session generation (a call that just minted the session does not retry), and a resend that then fails returns a sentinel (`broker.ErrOutcomeUncertain`) that the existing uncertain-outcome predicate treats like a timeout, never REJECTED. Writes without an idempotency key (bracket legs, no `cOID`) are excluded from resend and fall to the existing alerted FAILED path.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/249-fix-ibkr-request-signing/design.md` lines 81-116; `services/xstockstrat-trading/internal/broker/broker.go:12-14`; `services/xstockstrat-trading/internal/broker/ibkr_session.go:362,430`; `services/xstockstrat-trading/internal/service/trading.go:2520`.
- **Rule it implies**: Any retry wrapper around a non-idempotent write must (a) resend only keyed writes, (b) classify a post-resend failure as uncertain, and (c) leave pre-send failures definite; an unkeyed write is never resent.

### 2026-11-04 — fix-getpnl-source-service — design
- **Pattern**: When a bug makes a read path silently return nothing (a wrong exact-match filter), treat everything downstream of that filter as never-yet-executed code and audit it in recon before accepting the one-line fix. Here the wrong `source_service` literal hid three more defects: unsigned sell qty with no `side` (sell folds as a buy), a ledger that emits `nextPageToken` but never reads `page_token` (GetPnL would replay page 1), and a silent `slog.Warn` + `break` on query error (short fold). Recon declared "FR-1 cannot ship safely without addressing" the paging gap, so the scope was set up front instead of discovered after the literal shipped.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/251-fix-getpnl-source-service/recon.md` lines 224-242 (latent paging loop, silent short fold) and `git show 1ed63958:docs/roadmap/features/251-fix-getpnl-source-service/product-spec.md` lines 27-38, 118-123 ("Defect 1 hid this, since the fold always ran over an empty set").
- **Rule it implies**: A recon for a "wrong filter / always empty" bug lists each downstream stage (sign/units of the payload, paging, error handling, user scoping) and states whether it has ever run on real data; the spec carries an FR and a RED test for each stage the fix will newly exercise.

### 2026-11-04 — fix-identity-ledger-test-suites — ordering
- **Pattern**: To harden a swallowed-failure test guard (`before()` try/catch + `if (!impl) return`), split the fix in two and keep the swallow through the first half. Step A makes the subject loadable (compile-then-test runner) with the catch KEPT; the RED for "an unloadable subject must fail the run" is then taken by deleting the built subject (`rm dist/grpc/<impl>.js`) and running `node --test --test-reporter=tap <compiled_test>`: it still exits 0 with the unchanged `# pass N`. Step B removes the catch and the same command goes GREEN (exit 1, `# pass 0`, `# fail 0`, `# cancelled N`). A bogus-specifier mutation cannot serve as the RED once the suite is compiled, because `tsc` rejects it (TS2307) before any test runs, identically with and without the hardening.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/252-fix-identity-ledger-test-suites/design.md` (Step A item 4 and 6, rejected "Relying on tsc TS2307 alone", rejected "Counting the buggy-base control step as AC-6's RED"); `git show 1ed63958:docs/roadmap/features/252-fix-identity-ledger-test-suites/context.md` lines 250, 252, 261-262 (identity Steps 2-3) and 277, 288 (ledger Steps 4-5).
- **Rule it implies**: For any vacuous-green fix, order the runner change before the hardening and capture the discriminating RED by removing the built artifact after load is possible, never by a bogus import path. Complements `fails.md:2223-2226` (same-pass-count tell); no new Constitution ID.

### 2026-11-04 — fix-marketdata-secret-exposure — ordering
- **Pattern**: When a security tightening (a SAN/identity binding) also forces existing tests onto a stricter transport harness, split it into three ordered commits: (1) switch the harness (mTLS server and per-identity client leaves) and show the whole suite green under the OLD loose grant; (2) add the valid-CA wrong-identity negative and record it RED against the old grant; (3) change the grant together with the unit-test flip, so that, in the wire suite, only the negative changes state (the new unit test also goes red then green at this step). Harness failures stay separable from behavior change, and the RED evidence is real rather than synthetic.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/254-fix-marketdata-secret-exposure/context.md` lines 436-446 (harness green, 182/182), 455-459 (wire AC-3 RED, `actual: null`, only `AC-3 (254)` failing), 474-477 (after grant, 183/183, only AC-3 changed); `services/xstockstrat-config/src/__tests__/secretsAndScope.test.ts:97` (`ingestClient` on the ingest leaf).
- **Rule it implies**: For any authz/mTLS-identity tightening that needs a transport-harness change, order it harness-green -> recorded RED negative -> grant+unit flip; never combine the harness switch with the behavior change. Reinforces C-08/P-06 and the F-05 same-commit rule for tests that encode the old behavior; complements the RED-capture ordering at `insights.md:3805-3807`.

### 2026-11-04 — fix-marketdata-secret-exposure — design
- **Pattern**: For a change whose failure mode is warn-and-continue (a denied `GetSecret` at boot is a WARN, empty credentials, green health), prove it post-deploy with POSITIVE evidence of success, not a zero-match error-string grep. The designed grep (zero matches of `resolving vendor credential from config failed`) could not even run, because the log sink held no marketdata streams, and would have passed vacuously; the check that worked was a Tempo count of `ConfigService/GetSecret` spans with `rpc.grpc.status_code=0` on the new config pod plus zero spans with `status_code != 0` in the boot window.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/254-fix-marketdata-secret-exposure/design.md` lines 109-115 (Step 5 grep, "pre-config-deploy boot passes vacuously" at 134; it narrowed the product-spec ask at `product-spec.md` lines 92-93, "confirm marketdata logs a **successful** vendor-credential resolve at boot", to a zero-match grep, though that sentence glosses it as "no `PERMISSION_DENIED` from `GetSecret`", so the narrowing is softer than it looks); `git show 1ed63958:docs/roadmap/features/254-fix-marketdata-secret-exposure/context.md` lines 629-634 (result and the no-Loki-streams finding).
- **Rule it implies**: A smoke for a soft-failing change must name an observable that exists only on success (a status-0 span or a positive log line with a count > 0) and confirm the sink returns data for that service at all; "0 matches" is acceptable only alongside a non-zero positive control. Relates to `fails.md:799-801` and `insights.md:243-244` (the same positive "it actually ran" assertion, there for tests).

### 2026-11-04 — fix-marketdata-fundamentals-cache — design
- **Pattern**: When a TTL-gated cache sits behind a budget-limited refetch and the fetch returns a degraded success (core data fetched, an optional enrichment failed), persist the row but make it pre-expired in the freshness column (here `fetched_at = 'epoch'` selected by `CASE WHEN $17::boolean ... END`, with the enrichment columns COALESCE-merged from a same-source prior row) instead of skipping the write. The current call serves it, the next call with budget re-fetches, and a call at the cap still has a stale row to serve, so "data, never ResourceExhausted" holds. A computed backdate was rejected because the SQL hardcoded `now()` (signature change), and a retry window because it needs a tunable.
- **Evidence**: services/xstockstrat-marketdata/internal/repository/marketdata_repo.go:606-614 (`UpsertFundamentals`); `git show 1ed63958:docs/roadmap/features/255-fix-marketdata-fundamentals-cache/design.md` lines 94-140 and 209-211; `git show 1ed63958:docs/roadmap/features/255-fix-marketdata-fundamentals-cache/context.md` lines 108-112.
- **Rule it implies**: refines fails.md:2290 ("memoize only successful reads"): "not fresh" belongs in the freshness field, not in skipping the write, whenever a re-fetch spends a bounded budget or may be unavailable; before skipping a write, check whether the next at-cap call would then fail where today it serves stale data. Tension with fails.md:2278-2280 (an in-band sentinel is dropped by the consumer's read filter): the epoch `fetched_at` hit exactly that trap (epoch rows fell out of the "today" seed count, so the seed needed an `as_of` arm, old context.md@1ed63958:514). An in-band freshness sentinel is acceptable only because `fetched_at` is repo-only and off the wire, and every reader that filters on the sentinel column must be audited.

### 2026-11-04 — fix-offline-book-consistency — design
- **Pattern**: When a batched read mixes healthy and unhealthy entities (here offline plus broker accounts through one `GetOfflineStates` call), do not fail the whole call and do not infer "degraded" from a proxy such as `bal == nil`. Decode per entity so one corrupt row isolates to its own id, expose an explicit per-entity failure set (`readValuation.unavailable`, `offline_valuation.go:29-36`, `:117-147`), and surface it as an additive bool on both the aggregate message and the child message (`Portfolio.offline_state_unavailable = 17`, `Position.offline_state_unavailable = 26`, `portfolio.proto:70`, `:124`). A degraded entity zeroes its figures, is excluded from aggregate sums, and forces the aggregate's percentage to unset. Every sibling read path (GetPortfolio scoped and aggregate, ListPortfolios both branches, GetPosition, ListPositions) must keep succeeding, so healthy entities and downstream callers that read only Qty or equity are unaffected. Whole-call UNAVAILABLE was rejected because it hides healthy rows and turns standing cross-entity business rules into an uncovered CHANGE.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/256-fix-offline-book-consistency/design.md` lines 110-143 and 200-209; `services/xstockstrat-portfolio/internal/service/offline_valuation.go:29-36`, `:117-147`; `services/xstockstrat-portfolio/internal/service/portfolio_service.go:653-663`.
- **Nearest prior entry**: insights.md:2280-2288 (feature 144, additive `score_unavailable` bool instead of overloading a status enum). New here: per-entity isolation inside a batched read (per-row decode so one corrupt row marks only its own id) plus explicit failure tracking, not an inferred proxy.
- **Rule it implies**: For a degrade on a shared multi-entity read, add a per-entity wire marker plus per-entity failure tracking instead of whole-call errors or inferred proxies, and make "zeroed" distinguishable from a real zero in the field comment so consumers gate on the marker (C-10 blast radius, C-18 one concept one site).

### 2026-11-04 — fix-offline-book-consistency — ordering
- **Pattern**: A service step that changes a signature or return shape (here `processPositionSync` to return `error`, `GetOfflineStates` to a 3-value return, `applyAccountPnL`/`buildAccountPortfolio` taking `degraded`, and the new `PortfolioTotals.incomplete` key) cannot reach a green build or lint on its own when existing tests or call sites that must change live in the next, test-only step. In this feature four of eight service-then-test pairs (7+8, 9+10, 11+12, 13+14) had to be executed as one lint-green commit with one red-to-green cycle, under the operator's standing rule "Merge pairs + standing rule". This is the opposite resolution to insights.md:318 (feature 072), which carried only the minimum test adaptation in the breaking step instead of merging. Closer execute-time precedent: insights.md:860 (feature 055, sequential mode: fix the broken call site in-step and log a deviation).
- **Evidence**: `git show 1ed63958:docs/roadmap/features/256-fix-offline-book-consistency/implementation-spec.md` Deviation Log lines 1114-1119, 1130-1136, 1144-1149, 1162-1171; feature.md Status History rows for 2026-10-29 steps 7-14 (`docs/roadmap/features/256-fix-offline-book-consistency/feature.md:31-34`).
- **Rule it implies**: When `/sdd-spec` writes a service step whose signature or return-shape change breaks existing callers or tests, either list those call-site and test edits in that same step's Files or fold the next test step into it, so that step's own verification (build, lint, targeted tests) can pass without an operator-time merge decision.

### 2026-11-04 — fix-config-stream-resilience — design
- **Pattern**: A recon verdict of "already covered / regression pin" for an error path on a pooled client was wrong, and the adversarial design round caught it. Recon said ledger AC-10 (a query rejecting inside the idempotent transaction) was covered by the existing catch/finally; design found that `finally { client.release() }` with no argument hands a client that broke mid-transaction back to the `DB_POOL_MAX=1` pool, so one failure can poison every later `AppendEvent`. The fix releases with the caught error (`client?.release(failure instanceof Error ? failure : undefined)`), which makes pg-pool destroy the client, and the RED test asserts `release` received an `Error`.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/258-fix-config-stream-resilience/recon.md` lines 67-68 (verdict "already covered by the existing catch/finally ... regression pin") vs `git show 1ed63958:docs/roadmap/features/258-fix-config-stream-resilience/design.md` lines 87-93 and 258-260; shipped `services/xstockstrat-ledger/src/grpc/ledgerServiceImpl.ts:116,154,159`.
- **Rule it implies**: Treat a recon "already guarded" verdict on any pooled-client path as a hypothesis until someone checks what the guard does to the client (released healthy, released with the error, or ended). Any handler that acquires a `pg` pool client must release it with the caught error on failure; add a test that asserts the release argument, not only the callback status. Note the promoted durable ledger `@AC-10` only pins "the acquired pool client is released", so it does not guard destroy-on-failure; only the feature's unit test asserts the `Error` argument.

### 2026-11-04 — fix-config-stream-resilience — ordering
- **Pattern**: The spec ordered each service step before its paired test step, which made P-06 red-before-green retroactive in 8 of 9 steps (Steps 1, 3, 5, 7 used an uncommitted throwaway probe against compiled `dist/`; Steps 2, 4, 6, 8 temporarily restored the pre-step source with `git show <pre-step-commit>:<file>`, compiled, ran the new suite, then restored and confirmed an empty diff). It worked and every RED failed for the predicted reason, but each step needed its own Deviation Log entry saying so.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/258-fix-config-stream-resilience/implementation-spec.md` lines 845-851, 866-873, 876-888, 890-898, 900-912, 914-926, 928-938, 940-951 (the "paired test step follows its service step in the spec's order" reason repeats).
- **Rule it implies**: When /sdd-spec pairs a service step with a test step on shared code, either order the test step first (natively red) or state in the service step the sanctioned RED procedure (restore the pre-step source from its commit, compile, run, restore, verify no diff) so execute does not log eight near-identical deviations. Reinforces P-06 and C-08; no new ID.

### 2026-11-04 — fix-python-loop-supervision — ordering
- **Pattern**: Wrapping an existing `while True` loop in a catch-all supervisor (`except Exception`: log, back off, continue) silently changes how its tests stop it. Any test that ends the loop by raising an `Exception` subclass no longer exits and spins forever, so the failure mode is a hung suite, not a red test. Here the design predicted it, yet the spec put the sentinel conversion in the test step after the wrapper step, so the wrapper step's full-suite run had to deselect the two `@AC-7 @feature-156` jitter tests. Resolution that held: stop sentinels are `BaseException` subclasses, the backoff `sleep` sits outside the `try`, and a sentinel raised from the sleep itself stays valid.
- **Evidence**: `services/xstockstrat-analysis/app/supervision.py:49-56`; `services/xstockstrat-analysis/tests/test_fundsignal_loop.py:434` (`_StopLoop(BaseException)`); `services/xstockstrat-analysis/tests/test_config_watcher.py:49`; `git show 1ed63958:docs/roadmap/features/259-fix-python-loop-supervision/context.md` lines 672-674 and 699-700; `git show 1ed63958:docs/roadmap/features/259-fix-python-loop-supervision/design.md` lines 86 and 139.
- **Nearest prior entry**: insights.md:3805-3808 (feature 256, a service step breaking tests that live in the next step). New here: the breakage is a hang rather than a failure, so the step's own verification cannot even run. Related: fails.md:3112-3122 (feature 275, narrowing a catch-all exposes the tests it was silently carrying).
- **Rule it implies**: When `/sdd-spec` writes a step that adds a catch-all around an existing loop, that same step's Files lists every existing test that stops the loop with an `Exception` subclass (grep the loop's tests), converting them to `BaseException` with the sleep outside the `try`; otherwise its Verification must name the tests to deselect.

### 2026-11-04 — fix-python-loop-supervision — design
- **Pattern**: To keep a retry/park pipeline from stalling silently on pool exhaustion or a hung query, bound each DB wait at the driver rather than around the unit of work: `pool.acquire(timeout=N)` plus asyncpg's per-call `timeout=N` on every attempt-path query, with N above the DB-health probe's timeout. asyncpg cancels a timed-out query server-side and the `async with` transaction rolls back, so nothing is cancelled mid-transaction at the Python level (no `asyncio.wait_for` around the attempt). The resulting `TimeoutError` is non-poison and flows into retry -> replay -> probe, so a hang becomes WARNING/ERROR logs. The cost is a keyword-only `timeout: float | None = None` pass-through on each repository method the attempt calls (six methods across three repositories here), default unchanged for other callers. The /sdd-spec first judged this unnecessary ("no per-attempt timeout", C-18); the operator overrode it on 2026-10-22.
- **Evidence**: `services/xstockstrat-analysis/app/engine/pnl_pattern_consumer.py:52-58,349,415,557`; `git show 1ed63958:docs/roadmap/features/259-fix-python-loop-supervision/implementation-spec.md` lines 64-70; `git show 1ed63958:docs/roadmap/features/259-fix-python-loop-supervision/context.md` lines 559-560 (spec call), 605-613 (operator decision), 906-917 (repository pass-through).
- **Related prior entry**: fails.md:3011-3014,3017-3021 (feature 248): a pg `query_timeout` rejects the promise but leaves the query running on the connection, unlike asyncpg's per-call `timeout=`. The claim here that asyncpg cancels server-side and the transaction rolls back is a spec assertion (impl-spec@1ed63958:67-69), not demonstrated: Step 14's 6c tests only a fake pool's `acquire(timeout=...)` and a recording stub, never real asyncpg.
- **Rule it implies**: A "survives any exception" loop is not supervised against a hang: an unbounded `acquire`/query await stalls it with no exception for a done-callback or retry to see. Bound the per-event awaits with driver-level timeouts and route the timeout into the same retry path; do not wrap a transaction-holding coroutine in `asyncio.wait_for`.

### 2026-11-04 — fix-fundsignal-emit-accounting — design
- **Pattern**: When a pre-act claim row guards a fallible side effect (here the `fundsignal_emitted` claim INSERT before `IngestSignal`), release it from a `confirmed`-flag `try/finally`: set `confirmed = True` only after the scoped confirm UPDATE has run, and release only when `not confirmed`. The success path then costs zero extra round-trips (C-18, PgBouncer-pooled), while `None` returns, `_SystemWriteRejected`, other exceptions and `CancelledError` all release. Scope both the release DELETE and the confirm UPDATE by the claiming run's id plus `signal_id IS NULL`, so a stale run can never touch a concurrent run's re-claim or a confirmed row. The release swallows only `Exception`, never `BaseException`, so it cannot mask the exit that triggered it. Keep the claim INSERT `ON CONFLICT DO NOTHING` as the in-flight fence; a `DO UPDATE ... WHERE signal_id IS NULL` takeover was rejected because the manual `RunFundamentalsScan` does not take the loop's lock. The unconditional `finally` (a wasted DELETE per success) and except-only release (misses `CancelledError`) lost.
- **Evidence**: `services/xstockstrat-analysis/app/engine/fundsignal_loop.py:274-300`, `:427-438`; `git show 1ed63958:docs/roadmap/features/260-fix-fundsignal-emit-accounting/design.md` lines 40-62 and 184-192.
- **Nearest prior entry**: insights.md:1620-1623 (101, staleness-gated CAS reclaim; 260 rejected an un-gated `DO UPDATE ... WHERE signal_id IS NULL` takeover), insights.md:3728-3738 (265, claim-then-issue ordering) and fails.md:2689-2691 (198, an insert-only guard needs a documented recovery path; here it is the next `as_of_date` or `force`). New here: a confirmed-flag release, owner-scoped release and confirm, and no takeover while a caller bypasses the lock.
- **Rule it implies**: For claim-then-act guards, use a success-flag `finally` with owner-scoped release and confirm; do not use takeover (`DO UPDATE`) while any caller bypasses the in-process lock, and count a unit of work only after it is confirmed.

### 2026-11-04 — fix-fundsignal-emit-accounting — design
- **Pattern**: To make a retry idempotent through a downstream dedup that keys on `valid_until`, derive the key input from a stable date anchor on the automatic path (`as_of_date` 00:00 UTC + `valid_days`), but leave the operator `force` path wall-clock-anchored, because force's contract is "redo" and a deterministic key would turn its same-day re-emit into a dedup no-op. Pin the asymmetry with a mandatory acceptance scenario (@AC-10, promoted to the analysis suite) plus a short constraint comment, so a later "unification" is caught by the C-16 guard instead of silently disabling force. State the dedup guarantee conditionally in the scenario (holds only while the dedup window is greater than 0 and conviction is unchanged) so a promoted rule does not over-promise.
- **Evidence**: `services/xstockstrat-analysis/app/engine/fundsignal_loop.py:179-182`; `services/xstockstrat-analysis/acceptance/fix-fundsignal-emit-accounting.feature:70-83,98-107`; `git show 1ed63958:docs/roadmap/features/260-fix-fundsignal-emit-accounting/design.md` lines 87-101, 178-180, 209-212 and 327-335.
- **Nearest prior entry**: fails.md:2117-2122 (043, idempotency keys from stable inputs, never a timestamp) and fails.md:2626-2640 (check the returned dedup status). New here: the stable-key rule applies per run mode, and the override mode must keep its wall-clock anchor.
- **Rule it implies**: When making a path idempotent with a deterministic key, do not extend it to an explicit force/override path; pin the asymmetry with an acceptance scenario that fails if the modes are unified.

### 2026-11-04 — fix-ingest-poller-backfill — design
- **Pattern**: To make a cancel/terminal-state guard durable without a schema change or a compare-and-set rewrite, check an in-memory "canceled" set synchronously immediately before each guarded write (no `await` between check and write; an awaited DB re-read in between reopens the missed-cancel window), consult persisted status only on the restart path where the set is empty, and enforce the invariant the set relies on (sole writer, set-add before the terminal write, single instance) with a guard test whose repo fake asserts the precondition INSIDE the write call. Its RED is obtained by temporarily reordering production code, because the test passes on the correct tree.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/261-fix-ingest-poller-backfill/design.md` lines 70-92 (guards, why the set is authoritative), 165-170 (rejected `_is_canceled` helper and compare-and-set); `git show 1ed63958:docs/roadmap/features/261-fix-ingest-poller-backfill/context.md` lines 724-726 (O-3 RED: set-add moved after the CANCELED write -> `assert [False] == [True]`); `services/xstockstrat-ingest/tests/test_ingest_servicer.py:842`; `services/xstockstrat-ingest/docs/context-constitution.md` INGEST-10. Nearest prior: fails.md:1688-1693 (prefer the persisted value or prove the cache cannot diverge); this adds the how-to-prove (invariant assertion at the write plus a manufactured RED) and the no-await-between-check-and-write constraint.
- **Rule it implies**: When a guard reads process-local state to protect a persisted write, put the check synchronously adjacent to the write, document the single-instance / sole-writer premise as a constitution invariant, and add a test that fails if the premise is reordered or a second writer appears; escalate to a persisted compare-and-set only when the service scales past one instance.

### 2026-11-04 — fix-analysis-owner-scope — design
- **Pattern**: A "never raises / isolate each owner" guard needs its RED test to drive the real raising component, not an `AsyncMock` that cannot raise. Round 1 of the 262 design caught that `_fake_live_loop`'s mocked drains never raise and today's `_backfill_pair` never called `owner_metadata`, so an `@AC-3` test built on them would pass both before and after the fix. The test was built on the real `LiveEvaluationLoop` (helper moved to `tests/conftest.py` as `real_live_loop` once it had a second consumer) and went RED with the real `ValueError: owner-scoped call needs a real owner, got 'system'`. Copying the raising line into a mock side effect was rejected because the copy goes stale silently.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/262-fix-analysis-owner-scope/design.md` lines 127-128 (rejected copy); `old context.md@1ed63958:96, 597-599`; `services/xstockstrat-analysis/tests/conftest.py:90`.
- **Rule it implies**: For any failure-isolation or "never raises" fix, write the RED test against the real component that raises and confirm the failure message before the fix; a mock that cannot raise is not evidence. Reinforces C-08/P-06. Narrows the general rule at insights.md:3617 ("a guard must exercise the code that populates X, not a fake that reproduces it") to the failure-isolation case; see also insights.md:986 (an echoing AsyncMock never exercises decode).

### 2026-11-04 — fix-analysis-owner-scope — design
- **Pattern**: Before writing line-level rename rules for retargeting test mocks after deleting a dead method, grep whether each site already sets the replacement on the next line. In 262 every one of ~26 single-line `get_by_id` mocks was already followed by an explicit `get_by_owner_and_id`, so the round-2 rename rules would have produced duplicate assignments where the later silently wins. The deletion-first rule (delete the dead line, rename only the 2 multi-line aliases) changed no test behavior. Because the repo under test is a bare `AsyncMock`, a dead or resurrected mock line is inert and never fails, so a strict `grep ... = 0` acceptance check is the only gate. Fix the rule before the step body is approved, since step bodies are immutable (F-09).
- **Evidence**: `git show 1ed63958:docs/roadmap/features/262-fix-analysis-owner-scope/design.md` lines 73-85 (Step 3 rule) and 113-116 (rejected rename); `old context.md@1ed63958:245-250, 267, 629-640`.
- **Rule it implies**: A spec step that mass-edits test mocks must be written deletion-first after verifying neighbor lines, and must carry a grep-count acceptance check, because `AsyncMock` attributes auto-create and nothing else will flag a leftover. Related to insights.md:1060-1062 (AsyncMock attributes default truthy); the deletion-first / check-the-next-line rule is the new part.

### 2026-11-04 — fix-edge-owner-scope — design
- **Pattern**: When the server rebinds a request identity instead of refusing (non-admin foreign `user_id` replaced by the verified caller), every client that echoes the request field now mislabels the result with the foreign id, and nothing leaks so no test fails. The round-2 design adversary raised it as a blocking objection and the proposer's "agent unchanged" claim was withdrawn (`design.md@1ed63958:280-283`); the fix was to echo the *effective* id computed with the same rule from the already-bound caller context (no proto change), pinned by a parametrized test over non-admin foreign / own / admin foreign / no caller / empty id.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/263-fix-edge-owner-scope/design.md` (D-31, "agent echo fix"); `services/xstockstrat-agent/app/client.py:2147` `_effective_config_user_id`, uses at `:2182`/`:2204`; `services/xstockstrat-agent/tests/test_config_tools.py` `TestConfigReadEchoesEffectiveUserId`.
- **Rule it implies**: A "bind, don't refuse" server change must list every echoing client in the same design and assert the echoed identity in a test; "client unchanged" is a claim to disprove, not assume. Reinforces P-03 (no silent gaps) and PLAT-4/PLAT-5.

### 2026-11-04 — fix-edge-owner-scope — design
- **Pattern**: To owner-scope a shared backend read that has both browser-facing edges and internal callers over rows with historically NULL `user_id`, add a typed opt-in request field set by the user-facing edge (`QueryEventsRequest.owner_only`, additive proto) and keep the predicate in one helper shared with the existing scoped RPC (`callerUserId` for `exportEvents` + `queryEvents`); prove the flag-absent SQL is byte-identical with a SQL-capture test. Presence-of-header keying, per-stream `user_id` filters and BFF post-filtering each failed on a verified consumer (NULL-owned `order.filled` for portfolio GetPnL, NULL-owned reconciliation rows, short/empty pages).
- **Evidence**: `git show 1ed63958:docs/roadmap/features/263-fix-edge-owner-scope/recon.md` lines 201-215 (Risks / Not-found: blanket predicate breaks internal callers); `git show 1ed63958:docs/roadmap/features/263-fix-edge-owner-scope/design.md` § Rejected Alternatives; `packages/proto/ledger/v1/ledger.proto:69`; `services/xstockstrat-ledger/src/__tests__/ledgerServiceImpl.test.ts` `describe('queryEvents')` owner cases (c) flag absent.
- **Rule it implies**: Before adding an owner predicate to a shared read RPC, grep every caller and every writer of the rows (do they stamp `user_id`?). The flag fails open by default, so the design must name the compensating controls (proto comment <= 2 lines, per-module CLAUDE.md invariant, edge unit + e2e tests) and log the residual as a P-03 finding.

### 2026-11-04 — fix-portfolio-snapshot-surface — design
- **Pattern**: When reusing a sibling service's owner-scoped subscriber/fan-out pattern, audit the sibling's empty-owner semantics instead of copying them. Trading's `broadcastOrder` skips only when `sub.userID != "" && owner != sub.userID`, so an empty owner means "receive everything"; portfolio copied the struct shape but used strict equality (an empty owner receives nothing) and made the gRPC adapter reject an empty `x-user-id` before `Subscribe`, so an anonymous caller is never registered. The leak was latent (live producer, no consumer yet), which is why the scan called it latent ("no client caller"); the producer-side filter closes it for every future consumer.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/264-fix-portfolio-snapshot-surface/recon.md` (Patterns to REUSE, "Deviation" bullet); `services/xstockstrat-trading/internal/service/trading.go:421` (sibling still empty-means-all); `services/xstockstrat-trading/internal/handler/trading.go:204-207` (gRPC adapter keyed on `req.UserId`).
- **Rule it implies**: Per-user fan-out registries filter by strict owner equality at the producer and reject an empty/absent caller identity before registration; never port an `owner != "" &&` exemption unless the service has a trusted internal cross-user subscriber (trading's documented case, services/xstockstrat-trading/CLAUDE.md). Candidate to cite in `/sdd-design` recon when a "Patterns to REUSE" entry is a subscriber map.
### 2026-11-04 — fix-portfolio-snapshot-surface — reuse
- **Pattern**: Extends the local-interface-seam entry at insights.md:915 (2026-08-06 fundamentals-data-source). When the handler package cannot construct the concrete service (unexported `broadcastSnapshot`, constructor dials mTLS deps, `newQuoteSvc` lives in a `package service` _test file), the seam is an unexported consumer-side interface (`snapshotHub{Subscribe, Unsubscribe}`) plus a test-local fake. Two additions: (1) do NOT export a test-only accessor to prove "never registered" (`SubscriberCount()` was rejected under C-18); count `Subscribe` calls on the fake instead; (2) do NOT use a nil-service panic as the RED proof, because on RED it crashes the whole `internal/handler` test binary instead of failing one named test. Producer isolation is tested in `package service`, wiring/identity in `package handler`.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/264-fix-portfolio-snapshot-surface/design.md` (Chosen Approach > Tests; Rejected Alternatives); `services/xstockstrat-portfolio/internal/handler/portfolio_stream_test.go` (`fakeHub`, `fakeGRPCStream`).
- **Rule it implies**: Prefer an unexported consumer-side interface + test-local fake over exporting a test-only symbol; never use a nil-receiver panic as a RED proof.

### 2026-11-04 — fix-identity-auth-code-race — design
- **Pattern**: When a check-then-act is fixed by adding a conditional claim but the old validation lines are kept as reject-only pre-filters, the pre-filters mask the claim: tests whose scenario exits through a pre-filter (consumed, expired) pass identically before and after the fix and prove nothing about the claim. Pin the claim itself with (1) an N-way concurrent test and (2) a test that makes the stored row stale (valid at validation read, expired at claim time). Build the test fake so the claim UPDATE is conditional only when the SQL text carries every predicate, and unconditional otherwise, so deleting a predicate as "redundant" turns a test RED.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/265-fix-identity-auth-code-race/design.md` §1 Phase A and §3 (fidelity rules (a)-(e), RED table); RED run 86 tests / 4 fail at `git show 1ed63958:docs/roadmap/features/265-fix-identity-auth-code-race/context.md:390-391,404-406`.
- **Rule it implies**: For any "claim by row count" fix, record which predicates are load-bearing in the feature context and require at least one test that fails when each predicate is removed; do not count early-out tests as claim coverage.

### 2026-11-04 — fix-db-tls-fail-closed — design
- **Pattern**: When a guard validates a connection string and then hands it to a driver, make the guard throw on any URL key the driver reads for that property (an allow-list: only an exact `sslmode=disable` opts out, no other `ssl*`/`uselibpqcompat` key may be present), and have the resolver return an explicit options object with those keys removed. Stripping is rejected because it silently discards operator intent (`sslrootcert`) while reporting verification on. With no `ssl*` key left in the URL the result is safe under either driver merge precedence.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/266-fix-db-tls-fail-closed/design.md:25-33,178-181`; `services/xstockstrat-ledger/src/dbTls.ts:15-30`.
- **Rule it implies**: For security options that a library can also derive from a URL, reject (do not strip or trust order) every key the library maps to that option, and add a test row per key plus a repeated-key row.

### 2026-11-04 — fix-db-tls-fail-closed — design
- **Pattern**: Duplicating a security helper per service (when Docker build contexts rule out a shared package) is acceptable only with three enforcers together: a SHA-256 equality check across the copies, a static wiring scan proving every call site uses the resolver output (`dbConn` captures only, with `dbTls.ts` itself excluded and a short explicit allow-list), and a narrowly scoped DRY exemption naming the exact files. Unit tests of the helper alone cannot catch a service that kept an inline `rejectUnauthorized: !!caCert`.
- **Evidence**: `services/xstockstrat-ui/src/lib/dbTlsPlatformGuard.test.ts:37-84`; `docs/patterns/dry-guard-rail.md:80-86`; `git show 1ed63958:docs/roadmap/features/266-fix-db-tls-fail-closed/design.md:94-120`.
- **Rule it implies**: A copy-per-service exemption in dry-guard-rail.md must name the files and the enforcing guard test; never grant it for security code without both a hash guard and a wiring scan.

### 2026-11-04 — fix-db-tls-fail-closed — ordering
- **Pattern**: A guard test that parses files outside its own service (here `.do/app*.yaml`, checked from the UI vitest suite) only protects PRs that trigger that suite; check the CI paths-filter at design time. `ci.yml` had no `.do/**` entry, so a `.do`-only PR, the one most likely to drop a binding, skipped the AC-5 guard. Fix: add the path to the owning filter (`'.do/**'` on `xstockstrat-ui`) and ship a negative fixture row proving the guard fails when the binding is removed.
- **Evidence**: `.github/workflows/ci.yml:63`; `git show 1ed63958:docs/roadmap/features/266-fix-db-tls-fail-closed/context.md:239-242,266`.
- **Rule it implies**: Every new cross-file guard test lists its trigger paths in the design and the same PR extends the paths-filter for them.

### 2026-11-04 — fix-trading-order-state-audit — design
- **Pattern**: To prove a `Background()` -> `WithoutCancel(ctx)` conversion, drive the call with a trace-carrying parent ctx that is already cancelled and assert on what the downstream fake sees: `Background()` yields trace id `""`, the raw ctx yields `ctx.Err() != nil`, `WithoutCancel` yields the trace id set and `ctx.Err() == nil`. One test form separates all three cases, and the real client interceptor run through a fake invoker covers the ctx-value -> outgoing-metadata path without a bufconn wire test. `ctx.Err() == nil` alone is tautological under `WithoutCancel`. Drive a table of grep-enumerated sites (32 rows, 12 `TestTrace_*` drivers), commit it RED first, then convert mechanically.
- **Evidence**: `services/xstockstrat-trading/internal/service/trading_order_state_audit_test.go:75` (`tracedCancelledCtx`), `:361` (`outgoingTraceID`); `implementation-spec.md@1ed63958:614-617` (D1-4: pre-cancelled ctx shipped; the cancel-after-return fallback was not needed) and `design.md@1ed63958:177-178` (`ctx.Err()==nil` alone is tautological); the rejected cancel-after-return form is `design.md@1ed63958:173-175`.
- **Rule it implies**: A ctx-conversion test asserts both the propagated value (trace id) and that the parent was cancelled before the call ran. Where a site is hidden behind a fake that ignores ctx, assert through its downstream emit or alert.

### 2026-11-04 — fix-indicators-formula-correctness — design
- **Pattern**: For untrusted-code runners, infer "success" from positive evidence at the parent/process boundary (an output marker that was seen and parsed), not from the child's exit code and not by patching the child's builtins. Here the child could exit 0 via `SystemExit(0)`, `os._exit(0)` or frame-traversal exits and still be reported `success=True, output={}`; the parent-side check after the existing rc!=0 classification (one local `_fail` closure keeping stdout/stderr, because /insights `FormulaRunResult.tsx:92-98` and agent `tools.py:1486` render them; the timeout branch is deliberately not routed through it) covered every path, whereas stripping `SystemExit` from builtins and a wrapper-only catch each left `os._exit`/traversal holes.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/268-fix-indicators-formula-correctness/design.md` lines 41-60 and 151-160; `services/xstockstrat-indicators/app/services/sandbox.py` (marker print `:316`, parse loop and `_fail` closure `:400-434`); `services/xstockstrat-indicators/tests/test_sandbox.py` `TestSandboxNoOutputFails`.
- **Rule it implies**: When a boundary reports success on behalf of code you do not trust, require a positive, parent-verified artifact for success and put the check at the process boundary after more specific failure classifications, so it can only add a label and never relabel an earlier one (timeout, memory, blocked import). Do not rely on removing capabilities from the child as the detection mechanism.

### 2026-11-04 — fix-template-update-metadata — reuse
- **Pattern**: To get real-Postgres proof for one repository without running the service's whole migration chain (which depends on seeds and earlier tables), the analysis real-PG test creates the schema and executes only the target table's DDL read from the owning migration: a regex anchored on `CREATE TABLE IF NOT EXISTS <schema>.<table>` ending at the first `\n);` (a lazy `\)` truncates at `DEFAULT NOW()`), plus assertions that the statement was found and that no other `migrations/*.up.sql` mentions the table, so a later ALTER fails the test loudly instead of drifting silently. It reuses the existing session `local_pg` fixture and per-call autocommit pool, adding no new fixture home.
- **Evidence**: `services/xstockstrat-analysis/tests/test_strategy_templates_real_pg.py:17,26-33,43`; `git show 1ed63958:docs/roadmap/features/269-fix-template-update-metadata/design.md` lines 40-52 and 85-86.
- **Rule it implies**: A real-DB repo test derives its schema from the owning migration (anchored extract, found-assertion, sole-mention guard) rather than inlining DDL or replaying all migrations.

### 2026-11-04 — fix-ui-trader-feedback — design
- **Pattern**: A reconnect loop for a server stream that is meant to run forever must treat a clean (OK) non-abort end as a disconnect, not only an error. Pair it with: retryable-code gating (terminal on PermissionDenied/InvalidArgument), never reconnect on unmount/abort, and an indicator that clears on the first item OR a stable window rather than on connect headers (the BFF opens the backend stream lazily, so headers prove nothing). Round 1 had rejected "clean end reconnects"; round 2 reversed it.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/270-fix-ui-trader-feedback/design.md` lines 118-136, 161-163; `git show 1ed63958:docs/roadmap/features/270-fix-ui-trader-feedback/context.md` lines 152, 264.
- **Rule it implies**: Design any long-lived stream consumer so that "stream ended" and "stream errored" both surface and retry; a clean end on a forever-stream is the silent stop. The e2e mock for such a stream holds it open until abort, otherwise tests loop.

### 2026-11-04 — fix-ui-transport-hardening — design
- **Pattern**: When adding a platform-wide default limit (here a gRPC deadline in the shared transport), a tight default plus a hand-kept opt-in list of long callers drifts silently: every future heavy RPC breaks unless its author remembers to opt in, and the first enumeration was already incomplete (it missed the destructive `deleteBackfilledData`). The design that survived two rounds used a generous default with precedent (30s), one explicit short bound on the single known hang site (`refreshSession`, 10s), a short explicit long-call list, and a leaf constants module. The default was applied only in the unary wrapper, leaving streams byte-for-byte untouched.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/271-fix-ui-transport-hardening/design.md` lines 22-33, 147-148; `old context.md@1ed63958:68-76` (round-1 blocking objections), `:415` (round-2 rationale); `services/xstockstrat-ui/src/lib/deadlines.ts`.
- **Rule it implies**: Choose the default so that unclassified callers keep working; bound the known failure site explicitly; do not rely on an opt-in list for correctness. Qualifies fails.md:2946-2950: that rule says make a changed shared budget opt-in when callers differ, but a hang-bound fix cannot be opt-in (unlisted callers would stay unbounded), so a generous global default was chosen deliberately here.
- **Related**: fails.md:2946-2950.

### 2026-11-04 — fix-ui-transport-hardening — reuse
- **Pattern**: A preservation guard (a test that is already green on the pre-fix tree, e.g. "streams are not cut off by the new default") has no natural RED. Prove it by temporarily mutating the production code the guard protects (e.g. make the `stream` wrapper apply the default), record the failing assertion in context.md, then revert and byte-compare against the committed file. The mutation check also exposed a vacuous assertion: vitest clears mock call history before each test, so `expect(x).not.toHaveBeenCalled()` inside a test passed even when the mutation built the transport eagerly; snapshotting `mock.calls.length` after the import in `beforeAll` made it fail (`expected 10 to be +0`).
- **Evidence**: `git show 1ed63958:docs/roadmap/features/271-fix-ui-transport-hardening/implementation-spec.md` lines 68, 196, 647-651; `old context.md@1ed63958:581-587`, `:610-614`.
- **Rule it implies**: Every guard whose pre-fix state is green must carry a recorded RED-via-mutation (reinforces C-08/P-06); treat a guard that survives its own mutation as vacuous.
- **Related**: insights.md:2919, fails.md:1649 (same vacuous-green family).

### 2026-11-04 — fix-analysis-backtest-bounds — design
- **Pattern**: To put a wall-clock bound on a handler that has a persistence tail, rename the body to `_x(request, context, disarm)` behind a thin wrapper that runs it under `asyncio.timeout(limit or None)`, and have the body call a narrow `disarm()` (`cm.reschedule(None)`) at the single commit point just before the first state write. The wrapper maps `TimeoutError` to the abort only when `cm.expired()`. This bounds compute without ever half-persisting a run, avoids re-indenting a ~500-line body (low rebase churn against peers editing it), and never hands the Timeout object to the body. The rejected whole-body `asyncio.wait_for` (the screener's idiom) can cancel between evidence write and the `completed` event.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/272-fix-analysis-backtest-bounds/design.md` lines 68-97, 186-187, 195-199; `services/xstockstrat-analysis/app/handlers/servicer.py:812,1339-1340`; guard `services/xstockstrat-analysis/tests/test_backtest_bounds.py` (`test_deadline_after_disarm_still_persists`).
- **Rule it implies**: bound the compute, not the commit — place the disarm immediately before the first persistence write, pin it with a commit-point test, and discriminate the abort on `cm.expired()` so inner timeouts are not misreported.

### 2026-11-04 — fix-analysis-backtest-bounds — ordering
- **Pattern**: When design lists a test-blast-radius risk of a guard change as an estimate (here "~102 `GetBars = AsyncMock` sites may return a truthy MagicMock token"), retire it at spec time with a throwaway prototype of the guard run against the full suite instead of carrying the estimate into execute. The prototype turned exactly one test red (the bug-locking one), so the step could be scoped and TDD-ordered with confidence, and the full suite was kept as the step's tripwire.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/272-fix-analysis-backtest-bounds/context.md` lines 529-532 (prototype result, 1272 tests, 1 red), design.md@1ed63958:227-228 (the estimate), old context.md@1ed63958:654-655 (final: 1455 passed).
- **Rule it implies**: at /sdd-spec, convert any "N mock sites may break" risk into a measured number via a scratch run of the full suite; keep the full suite as the step's verification either way.

### 2026-11-04 — fix-agent-client-deadlines — design
- **Pattern**: Giving a client call a deadline turns "failed" into "unknown" for writes. A client-side `DEADLINE_EXCEEDED` does not prove the server did not commit, and the shared error mapper's existing "retry shortly" text becomes reachable for the first time on non-idempotent tools (offline orders, template copies, backfills, alerts, signal ingest). The design adds a keyword-only `write` flag to the mapper that swaps the tail for "outcome unknown, verify before retrying" (the text still says "within {N}s"), derives it from the verb (`operation not in <read set>`), and guards only that mutating tools pass `write=` explicitly rather than asserting a hand-kept per-row idempotency table in CI. A conservative default (any unproven verb counts as a write) avoids needing path:line proof of replay safety.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/273-fix-agent-client-deadlines/design.md` lines 47-50 (mapper `write` branch) and the write-classification table; `git show 1ed63958:docs/roadmap/features/273-fix-agent-client-deadlines/context.md` lines 99 (r1 blocking objection), 285 and 483 (r3 C-18 simplification); `services/xstockstrat-agent/app/tools.py` `_grpc_error_message`.
- **Rule it implies**: In any change that adds timeouts/deadlines to a client, classify the write paths and make the timeout message say "outcome unknown, verify before retrying" there; default unclassified verbs to write; police the flag with a catch-site-passes-it guard, not a CI-coupled idempotency table.

### 2026-11-04 — otel-metrics-logs-export — ordering
- **Pattern**: When alerts/dashboards depend on series or label names produced by a pipeline that cannot be reproduced locally (OTLP -> Grafana Cloud label promotion), split the work into runtime PR -> deploy to dev -> a fixed, pre-written query set whose answers are recorded verbatim (gate G1) -> an asset PR built only on the proven names. G1 caught three mismatches that would have shipped dead alerts/panels: UI exported `service_name="xstockstrat-ui"` (not `ui`), dev reported `deployment_environment="development"` (not `staging`), and Loki exposes only `service_name`/`deployment_environment` as stream labels while `platform`, `detected_level`, `trace_id` are structured metadata (so pre-250 `{platform=...} | json | level=~` panels could not work).
- **Evidence**: `git show 1ed63958:docs/roadmap/features/274-otel-metrics-logs-export/context.md` lines 441-448 (G1 q1-q7), 462 (per-panel decision table); `git show 1ed63958:docs/roadmap/features/274-otel-metrics-logs-export/design.md` lines 196-211, 282.
- **Rule it implies**: Never author alert/dashboard assets against designed telemetry names; gate them behind a recorded dev-environment proof of the exact series and labels, and make a contradicting answer stop the next PR (re-point under a superseding AC).

### 2026-11-04 — otel-metrics-logs-export — design
- **Pattern**: Before turning on any log export bridge, run a per-site egress audit of every log call and record a verdict table, with each FIX landing in the owning service step with a RED/GREEN regression test. Logs that were harmless on stdout become third-party egress: the audit found notify `webPush.ts` logging the push `endpoint` URL (embeds a capability token) and identity logging the seed-admin email, and the notify file was missing from the spec step's Files list.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/274-otel-metrics-logs-export/context.md` lines 283-294; `git show 1ed63958:docs/roadmap/features/274-otel-metrics-logs-export/implementation-spec.md` lines 2108-2111 (Deviation 10).
- **Rule it implies**: Any change that routes logs/telemetry to a new sink needs a precondition audit step (grep every log site, read every hit) before the sink merges; log ids (`subscription_id`, `user_id`) never URLs, tokens or emails.

### 2026-11-04 — otel-metrics-logs-export — reuse
- **Pattern**: To retrofit a convention across hundreds of call sites (Go `slog.X` -> `slog.XContext(ctx, ...)`), enable the linter rule first and use its issue count as the RED, rewrite mechanically from the lint report, and prove behaviour neutrality by normalising `XContext(ctx, ` back to `X(` in the diff and checking every deleted line pairs with an identical added line. The linter's flagged set (96 + 32 + 47) was far smaller than the spec's grep inventory (120 / 73 "call sites"), because only calls with a context in scope are flagged.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/274-otel-metrics-logs-export/context.md` lines 315, 339-340, 364-365.
- **Rule it implies**: Size and verify mechanical retrofits from the enforcing linter's report, not from a grep count in the spec, and keep the linter rule enabled so the convention cannot regress.

### 2026-11-04 — fix-backtest-silent-symbol-skip — design
- **Pattern**: When a silent per-item catch-all is replaced by one broad surfacing arm, make the pass-through set explicit and pin it: enumerate every exception reachable from the loop body on the merged tree (here only `_BarFetchError` and `CancelledError` must propagate; `CancelledError` is a `BaseException`, so `except Exception` already lets it through), keep each deliberate re-raise above the arm, and add a test asserting the sentinel still escapes (`_BarFetchError` -> FAILED_PRECONDITION with no run persisted). This kept a single inline arm (no second `grpc.RpcError` arm, no helper) while making a future swallowed sentinel visible in review. Inside the arm, read request metadata with `.get(..., "")`: a `KeyError` in an except arm escapes the loop.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/275-fix-backtest-silent-symbol-skip/design.md` lines 59-60, 104-105, 157-161, 182-184, 189-190; `git show 1ed63958:docs/roadmap/features/275-fix-backtest-silent-symbol-skip/implementation-spec.md` lines 134-143 (inventory step) and 559 (test (e)); `services/xstockstrat-analysis/app/handlers/servicer.py` (`except _BarFetchError: raise` directly above the surfacing `except Exception`).
- **Related**: insights.md:1666 (sentinel caught before the generic except), not DUP.
- **Rule it implies**: A broad `except Exception` in a loop ships with (1) a written inventory of the exceptions that must pass through, re-grepped on the merged tree, (2) each such `raise` ordered above the arm, and (3) one test per pass-through sentinel; code inside the arm must not be able to raise (use `.get`, no subscripts).

### 2026-11-04 — fix-legacy-formula-authors — design
- **Pattern**: For an operator-edited plan/manifest driving a data rewrite, treat the integrity digest as proof the file is unchanged only, and enforce safety at the write: put the invariant guard (system/UUID exclusion) inside the UPDATE's own WHERE alongside a compare-and-set on the old value, and re-derive the write set as plan ∩ live detection so a hand edit can never widen it. Authority stays process (DB credential plus change record), stated as such in the AC.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/276-fix-legacy-formula-authors/design.md` lines 24, 28; `services/xstockstrat-indicators/app/maintenance/legacy_authors.py` `REWRITE_SQL`; `test_hand_widened_plan_cannot_extend_write_set` in `services/xstockstrat-indicators/tests/test_legacy_authors.py`.
- **Rule it implies**: A confirmation digest is integrity, not authorization; any hand-editable input to a shared-row mutation needs the guard in the SQL plus DB-side re-derivation of targets (C-10(c)).

### 2026-11-04 — fix-legacy-formula-authors — ordering
- **Pattern**: When a one-off DB repair sits behind a service with a no-TTL in-memory read cache, the runbook must order apply, restart every instance, re-run report, then verify through the owning read RPC (Get/Execute as the owner). A DB-backed list RPC passes on a stale cache and gives false assurance. A stale-cache negative test documents the restart requirement.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/276-fix-legacy-formula-authors/design.md` line 26; `git show 1ed63958:docs/roadmap/features/276-fix-legacy-formula-authors/context.md` lines 346, 363; `services/xstockstrat-indicators/tests/test_legacy_authors_read_path.py::test_stale_cache_requires_restart`.
- **Rule it implies**: Before specifying a data-repair verification step, grep the service's read path for caches (`self._formulas`-style) and verify via a cache-backed RPC, never solely a DB-backed list.

### 2026-11-04 — fix-ingest-seeded-config-keys — design
- **Pattern**: The mechanical seed-vs-reader guard that fails.md:2515-2530 proposed for the recurring silent-default config-key class was finally built (feature 278, `scripts/config-wiring.json`) after 277's per-namespace re-key failed to converge: its migration kept re-opening the same twin-row / reversible-DOWN / audit-trail / harness-ordering design problems across four design rounds without a design.md, and the operator redirected. The 18 findings 277 swept (5 ingest, 12 `analysis fundsignal.*`, 1 analysis decay key) ship as the guard's baseline.
- **Evidence**: fails.md:2515-2530 (the proposed guard); `scripts/config-wiring.json:319-424` (18 `form-mismatch` baseline entries, owner feature 278); `git show 1ed63958:docs/roadmap/features/277-fix-ingest-seeded-config-keys/recon.md` lines 86-103 (sweep table); `git show 1ed63958:docs/roadmap/features/277-fix-ingest-seeded-config-keys/context.md` lines 711-719; fails.md:2970-2978 (243 heal pitfalls).
- **Rule it implies**: When the ledger already proposes a mechanical guard for a recurring silent-default class, build the guard and seed its baseline from the sweep rather than writing another per-namespace heal migration; only hand-heal what the guard cannot cover.

### 2026-11-04 — enforce-config-key-wiring — design
- **Pattern**: A new gate added to the execute loop must work on impl-specs written before the gate existed. 278 first designed a per-key `--final` at "last step touching K" (needs step bodies to quote the key), but F-09 freezes step bodies once dispatched and 243/244/261 were already written. The adversary's fix was a split: step time checks only what is decidable from the tree for declared keys (`form-mismatch`, `dynamic-read`, unmodelled-rewrite), missing-side legs are `PENDING:`, and one `--final` runs at the completion/integration-PR gate and in CI. Two-step fixtures (seed then reader, reader then seed) pass at step time and fail under `--final` when a leg is missing.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/278-enforce-config-key-wiring/design.md` lines 28, 43; `git show 1ed63958:docs/roadmap/features/278-enforce-config-key-wiring/context.md` lines 47, 111; shipped at `.claude/skills/sdd-execute/SKILL.md` Phase 3 (`grep -n check-config-wiring`).
- **Rule it implies**: Gate on tree state at a completion point, not on conventions in step bodies; a gate that needs a convention in immutable specs cannot be adopted by in-flight features.
### 2026-11-04 — enforce-config-key-wiring — design
- **Pattern**: When a static check models migration history (replay `*.up.sql`), make the model closed and fail-closed: classify only the statement shapes it can interpret, trip `unmodelled-rewrite` on any other `UPDATE`/`DELETE`/non-plain `INSERT` against the table, and allow-list a known exception only by migration file plus content hash of the statement, never by shape or NNN. Pin each shape (comments, `$$` bodies, `''`/`;` in literals, trigger DDL, 017 rename, 029/031 heals) with one fixture; extend the model with a fixture when a new shape appears, never weaken the trigger. On the real tree (000-034) this ran with 0 unmodelled and an empty allow-list.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/278-enforce-config-key-wiring/design.md` lines 17-21, 55; `git show 1ed63958:docs/roadmap/features/278-enforce-config-key-wiring/implementation-spec.md` lines 764-767; `git show 1ed63958:docs/roadmap/features/278-enforce-config-key-wiring/context.md` lines 214, 234-236, 414-415; `scripts/check-config-wiring.mjs` (`buildStoredSet`).
- **Rule it implies**: A migration-replay model that silently skips what it cannot interpret reports a wrong stored set; fail closed and extend by fixture.

### 2026-11-04 — homelab-compose-deploy — design
- **Pattern**: Test a generated deploy artifact by running the SAME script the pipeline runs, then assert it with an independently written oracle that cannot pass on empty input. Here `scripts/homelab-release-env.sh` builds the release `.env` for both the workflow and the CI `homelab-render` job, and `deploy/homelab/render-assert.jq` restates the target mapping on purpose, projects the render to values-free shape, and must print `[]` only when every rendered app is classified (pooled/direct/agent), reaches `db-migrator`, and matches the restated mapping (jq `all()` is vacuously true on an empty set, and `//` swallows errors, so counts and probes are asserted explicitly). A hand-written fixture `.env` was rejected because it cannot catch a workflow that forgets a value.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/279-homelab-compose-deploy/design.md` lines 50-60 (release-env script + oracle), 93 (fixture rejected); `git show 1ed63958:docs/roadmap/features/279-homelab-compose-deploy/implementation-spec.md` lines 592-593 (D-4: oracle derives the app set from the render, `deploy/homelab/render-assert.jq:23`, no exact service count); `git show 1ed63958:docs/roadmap/features/279-homelab-compose-deploy/context.md` lines 63-70, 76-79, 96-97 (adversary rounds 2-4).
- **Rule it implies**: A CI test for a generated config must execute the production generator, and its oracle must be written separately from it and fail on empty/non-object input (assert a non-`[]` result for each seeded mutation).

### 2026-11-04 — homelab-compose-deploy — design
- **Pattern**: When a rollback re-runs an OLDER tool against state a NEWER release already advanced, enumerate the matrix (clean/dirty x state ahead/behind the tool's own files) before choosing semantics. Rollback restores images, not schema, so the old migrator hit golang-migrate `versionExists` failing for a DB version newer than its files (clean-ahead: skip with `[ahead]`, exit 10). Dirty-and-ahead was the trap: the old release's contract guard computes its floor from its own files only, so the newer contract file is invisible and it would `force 0` and replay, the exact path feature 225 forbids. The design fails closed (exit 4, before any `force 0`) and calls the checker BEFORE the dirty `case` so a checker crash also fails closed.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/279-homelab-compose-deploy/context.md` lines 45-48 (D3 found), 63-66 (dirty-and-ahead), 71-73 (operator: refuse, fail closed), 77-79 (exit codes, ordering); `git show 1ed63958:docs/roadmap/features/279-homelab-compose-deploy/design.md` lines 35-42.
- **Rule it implies**: Any tool that a rollback may re-run must define behaviour for "state newer than my files" in both clean and dirty cases, with a refusal as the default for the ambiguous one, and the new check must run ahead of the existing destructive branch.

### 2026-11-04 — homelab-compose-deploy — design
- **Pattern**: Assume a config-tool's parse error quotes the input, then filter its stderr to an allow-list of known-safe lines. A compose dotenv parse error quotes the offending line, and an unclosed quote quotes the rest of the file (here runtime-minted mTLS private keys), so CI logs and the gate's output would print secrets unmasked. `homelab-render-check.sh` (and the homelab-edge gate, H1b) print only `required variable ... is missing a value` lines plus a fixed "details suppressed" notice; acceptance scenarios seed a `SECRETPROBE` value and assert it never appears.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/279-homelab-compose-deploy/context.md` lines 105-108, 110-111 (H1, unclosed-quote fold-in); `git show 1ed63958:docs/roadmap/features/279-homelab-compose-deploy/design.md` lines 55-57, 79; `git show 1ed63958:docs/roadmap/features/279-homelab-compose-deploy/acceptance.feature` lines 218-228 (AC-31, AC-32).
- **Related**: `docs/roadmap/ledger/fails.md:3049-3050` (a credential reaching logs through wrapped error text).
- **Rule it implies**: Never pass a parser's stderr through when its input contains secrets; allow-list the lines you print, and test with a seeded probe value that must not appear.

### 2026-11-04 — expose-score-strategy-mcp — ordering
- **Pattern**: When a design depends on a cross-service channel with no in-repo precedent (here a success-path gRPC trailer through aio server, `_CancelStatusInterceptor`, OTel `GrpcAioInstrumentorServer`/`Client`, owner_scoped and mTLS), make a real-wire loopback test THROUGH the production instrumentation stack the first execute steps, as explicit go/no-go gates, with the fallback and the escalation to the operator written into the design up front. Sub-step 0 reads the installed instrumentor source to confirm symbols and install-order. Both gates passed (client via `GrpcAioInstrumentorClient`, server via `server_interceptors()` plus `GrpcAioInstrumentorServer`), and the no-proto decision held without relitigation.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/283-expose-score-strategy-mcp/design.md` line 21 (gate and fallback); `git show 1ed63958:docs/roadmap/features/283-expose-score-strategy-mcp/context.md` lines 330-338 and 345-354 (gate outcomes, 0.66b1 findings); lines 300 and 345 (test fixtures `otel_reset` that no-op `instrument()` must not be reused, and the server instrumentor must install before `grpc.aio.server`).
- **Rule it implies**: a new wire-level channel is proven under the production interceptor/instrumentor stack before anything is built on it; a unit test that fakes the call object proves nothing about delivery. Extends fails.md:668.

### 2026-11-04 — sops-secrets-migration — design
- **Pattern**: When a rendering step substitutes values and mints non-deterministic artifacts (here 12 mTLS leaf cert/key pairs re-minted per deploy), prove parity with a permanent reverse-substitution identity test instead of golden files. Render the real spec with fixed-width delimited sentinels (`__S286_NN__`) and a fixture CA, assert each sentinel is absent from the sed-only output, diff against the sed-only render (every differing line must be a placeholder line), map sentinels / exact CA PEM / leaf PEMs back to their placeholders, and require the mapped-back output to be byte-equal to the sed-only output. Leaves are checked structurally (PEM shape, SAN `xstockstrat-<sfx>`, `openssl verify` against the fixture CA, key/cert pubkey match). Goldens go tautological after the first spec edit; this test follows the real `.do/app*.yaml`.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/286-sops-secrets-migration/design.md` lines 322-346 and 384; `scripts/sops-secrets.test.sh:442` (REVMAP heredoc); `git show 1ed63958:docs/roadmap/features/286-sops-secrets-migration/design.md` lines 396-397 (Risks 1-2: one-time old-vs-new parity recorded in context.md because old code was deleted).
- **Rule it implies**: for a template-substitution script with per-run randomness, assert `reverse(render(x)) == simple_render(x)` against the real template rather than checking in expected outputs; run the old-vs-new comparison once before deleting the old path and record it as a grep-able line.
### 2026-11-04 — sops-secrets-migration — design
- **Pattern**: Any workflow step that decrypts a secret itself (rather than receiving it as `secrets.*`) must emit `::add-mask::` BEFORE any other output, once per line AND once for the whole value, and must escape the command data (`%`->`%25`, `\r`->`%0D`, `\n`->`%0A`) because the runner unescapes it; otherwise a value containing `%` (for example percent-encoded `OTEL_EXPORTER_OTLP_HEADERS`) registers the wrong mask and stays visible. Error messages name keys only; sops stderr is replaced by a fixed message. Prove it with a canary-value leak test and a mutation check.
- **Evidence**: `scripts/sops_secrets.py:85-95`; `git show 1ed63958:docs/roadmap/features/286-sops-secrets-migration/context.md` lines 311-312 and 309 (mutation checks); `git show 1ed63958:docs/roadmap/features/286-sops-secrets-migration/design.md` lines 38-40 (masking rule and 4-char floor).
- **Rule it implies**: a masking helper is only correct if it round-trips through the runner's command-data unescape; test it with values containing `%`, `\r`, `\n`, and never log a decrypted value outside `::add-mask::` lines.

### 2026-11-04 — fix-app-specs-omit — design
- **Pattern**: In a teardown/cleanup workflow where a dependent resource (a DB firewall trusted-source rule) must be removed after the primary resource (the app) is irreversibly deleted, delete the primary first and make the secondary cleanup best-effort (`continue-on-error`) with a conditional step-summary that names the stranded resource ID and the manual remediation. Untrust-first leaves a live app without DB access if the delete then fails; hard-failing the cleanup invites a re-run that finds "already down" and can no longer discover the stale rule.
- **Evidence**: `.github/workflows/prod-down.yml:60,68,75` (continue-on-error on db/untrust, `id: summary`); `docs/roadmap/features/287-fix-app-specs-omit/design.md@d5cdb712:190-191` (rejected untrust-before-delete and hard-fail untrust), `:94` (summary `if` and "cluster lookup failed" branch); `scripts/sops-secrets.test.sh:1032` (`group_proddown`).
- **Rule it implies**: for destroy-then-cleanup workflows, order irreversible primary deletion first, keep secondary cleanup non-fatal but loud (summary names the leftover ID), and refuse any cleanup that could empty or open a shared access list.
### 2026-11-04 — fix-app-specs-omit — reuse
- **Pattern**: Test GitHub workflow steps hermetically by extracting a step's `run:` with `yq`, selecting steps by `id`, and executing it under `env -i PATH="$work/stub:$PATH" … bash -e` against argv-logging stub CLIs (doctl, sleep), then asserting the call log; pair it with a static assert that no extracted `run:` contains `${{` (values only via step `env:`) so the extracted script is exactly what the runner executes. One harness (`scripts/sops-secrets.test.sh`, from feature 286) was extended with `dbnet`, `proddown` and prod-up wait/report lifecycle cases instead of a new framework.
- **Evidence**: `scripts/sops-secrets.test.sh:785` (`step_idx`), `:790` (`wait_stub`), `:827` (`wrun`), `:859` (no-`${{` assert), `:1032` (`group_proddown`); `docs/roadmap/features/287-fix-app-specs-omit/design.md@d5cdb712:161-162,169`.
- **Rule it implies**: new workflow logic with branching (waits, retries, gated cleanup) goes into an `id`-addressable step with env-only inputs so it can be stub-run; add the `id`s in the same spec step that the order/wiring tests depend on.

### 2026-11-04 — fix-deploy-wait-loop — reuse
- **Pattern**: To test the logic of a GitHub Actions step without a runner, extract the real step's `run:` script from the workflow with mikefarah `yq` (select by `.name` when the step has no `id:`), write it to a temp file and run it under `env -i` with stub `doctl` and `sleep` binaries first on `PATH`; iterate one run per external-state value (here SUPERSEDED/ACTIVE/ERROR/CANCELED/BUILDING) asserting rc, poll count and output. A stub `sleep` that records calls lets a 60 x 15 s timeout path run instantly and lets the test assert "exited on that poll, nothing slept".
- **Evidence**: `scripts/sops-secrets.test.sh:709-` (`group_deploy` wait-step harness); precedent `resolve-app-id` stub-doctl harness in the same function.
- **Rule it implies**: Pin workflow script behavior by executing the shipped step text against stubs in `scripts/*.test.sh` (already run by the CI `sops-secrets` job on any `deploy*.yml` change) rather than grepping the YAML; include a regression row for every pre-existing terminal state and for the timeout path.
### 2026-11-04 — fix-ctx-cancel-warn-flood — design
- **Pattern**: Before designing a fix for a log flood attributed to "context canceled", prove in Loki whether the process's OWN ctx was done at flood time (first flood line vs the `shutting down … service` line on the same process, events handled per ms). Here the portfolio flood was shutdown draining ~39 buffered events through a handler that acked nil, while the marketdata flood was client-cancelled request contexts with the process alive — two different mechanisms behind one symptom. When detaching a write from a canceled request (`context.WithoutCancel`), bound it ONLY after the client leaves (`context.AfterFunc` + grace) and cap departed-client writers (non-blocking single slot): a plain `WithTimeout(WithoutCancel(ctx), N)` also cuts live callers' writes (a silently truncated page with an empty next-page token reads as end-of-data downstream) and N×grace of held pooled conns starves a 2-conn pool during cancel bursts.
- **Evidence**: `docs/roadmap/features/290-fix-ctx-cancel-warn-flood/design.md` and `context.md` (round-1 Loki evidence, round-2 adversary finding on the live-path truncation); cancel-burst shape max 27/min across distinct symbols.
- **Rule it implies**: size a fixed resource bound from a measured p99 and state N×bound worst case; characterize a negative control (live ctx + driver-reported cancel still WARNs) so the stop test keys on ctx state, not error text.

### 2026-11-04 — fix-marketdata-dead-symbol-ingest — design
- **Pattern**: A per-symbol negative cache inside an ingester that batches all symbols into ONE vendor request saves no vendor calls — it only removes log noise and adds staleness risk; say so in design.md before choosing it. A hold keyed to cycle counts carries no information over a lookback window wider than the cycle; make it wall-clock/informative-cycle based, gate accrual on a strict-majority-of-peers rule, and give every "no hold" test a positive control so a never-holds implementation cannot pass.
- **Evidence**: `docs/roadmap/features/291-fix-marketdata-dead-symbol-ingest/design.md` (round-1 BLOCKED on F-07 + false positives; round-2 honest-value statement and freshness table).
- **Rule it implies**: any window that decides how stale a stored series may get is a config key with `SetConfig` bounds and a snapshot-built reader test, never an "operator-approved F-07 exception" (F-11: a Floor cannot be waived).

### 2026-11-05 — fix-analysis-live-loop-budget-seed — reuse
- **Pattern**: To seed a key that a runtime `SetConfig create_key=true` may already have created, use `INSERT … ON CONFLICT … DO NOTHING` (the only INSERT shape the config-wiring checker models) plus a metadata-only `UPDATE … COALESCE(NULLIF(col,''), seed)` guarded by `NULLIF(col,'') IS NULL OR …` (runtime rows hold NULL, not `''`); verify it in the real-Postgres `scripts/migration-assertions/` harness (config migrations do have one — the earlier "no harness" claim was wrong), with fixtures that probe the down's AND/OR precedence using per-user rows holding the seeded value.
- **Evidence**: `docs/roadmap/features/293-fix-analysis-live-loop-budget-seed/design.md`; `scripts/migration-assertions/config-031.sql`; `services/xstockstrat-config/migrations/032_analysis_zero_trap_descriptions.up.sql`.
- **Rule it implies**: when several in-flight features each add a config migration, fix the number at merge as max(`origin/main-dev`)+1 in BOTH directions (renumber down too) and grep the OLD number across all embedded sites; a hard merge-order dependency is the wrong remedy for the lower-version-skip hazard.

### 2026-11-05 — fix-analysis-admin-formula-refusal — reuse
- **Pattern**: To degrade ONE component of an evaluator instead of aborting, thread a private keyword-only per-call `sink: set | None = None` through the private helpers and make the traced entry point create it locally and intersect it with the rule's own references (`referenced_refs(parsed_rule) & sink`): no public signature change, no constructor flag, no instance state (an evaluator is shared across concurrently gathered candidates), real errors from other components still propagate, and callers that pass no sink are byte-identical.
- **Evidence**: `docs/roadmap/features/289-fix-analysis-admin-formula-refusal/design.md` § Producer; `services/xstockstrat-analysis/app/services/evaluator.py:383,256,958-964`.
- **Rule it implies**: prefer a per-call sink over an opt-in constructor flag when every traced caller wants the behaviour; put `sink.add` outside any log-dedupe block, and test two candidates sharing the refused component.


### 2026-11-05 — fix-config-keys-drift — migration
- **Pattern**: An env-dependent data heal shipped as one immutable migration. The migration embeds
  only env-invariant inputs (a code-generated reader catalog, plus a signed allowlist of
  `(ns, key, env, sha256(value))` tuples) and decides every row through SQL predicates over the
  actual rows. Deletes require predicate ∩ signed tuple, so a row that is new or has changed since
  the inventory survives (fail-safe). All mutations sit inside one latched `DO` block, which makes
  replay a no-op. The operator signs an exact dry-run: the real migration SQL runs on a scratch
  Postgres loaded from the committed hash inventory, and a sentinel guard fails if any decision
  touches an unrevealed value.
- **Evidence**: `docs/roadmap/features/295-fix-config-keys-drift/design.md` §1–2; rounds 2–3 in
  context.md (BLOCKER-1/2 resolved).
- **Reuse when**: a migration must clean up data whose live state differs per environment and
  cannot be fully seen at authoring time.

### 2026-11-06 — fix-ctx-cancel-warn-flood — reuse
- **Pattern**: To let a request-path DB write outlive a client cancel without giving a live caller a new deadline, split on `ctx.Err()` at write start. If the client has already left, use `WithTimeout(WithoutCancel(ctx), grace)`, which gives a real `Deadline()` a test can assert. If it is still live, use `WithCancel(WithoutCancel(ctx))` + `context.AfterFunc(ctx, func(){ time.AfterFunc(grace, cancel) })`, so the write has no deadline unless the client leaves mid-write. Cap departed writers with a struct-field `atomic.Bool` `CompareAndSwap` slot: it is zero-value usable in `&Svc{...}` test literals, while a nil channel in a non-blocking `select` would silently skip every write.
- **Evidence**: `services/xstockstrat-marketdata/internal/service/marketdata_service.go#cacheLiveBars` (~L365); tests `marketdata_service_test.go` `TestFetchAndCacheBars_AC{6,7,9,12}_*` (feature 290 Steps 3-4).
- **Rule it implies**: a detached write's bound applies only after the requester leaves (a deadline on a live caller can truncate its result); prefer zero-value-safe concurrency primitives for service-struct fields that test literals construct.

### 2026-11-07 — fix-config-keys-contract — design
- **Pattern**: Split a contract change that spans a hard CI precondition and a long consumer rewrite into separate features: the contract PR (migrations, server rejection, gate kind with a generated shrink-only baseline owned by the next feature, contract docs flipped with a "readers may still use the old spelling via the alias until <feature> is empty" caveat), then a consumer-rewrite feature that drains the baseline, then evidence-gated cleanup and alias removal. Narrow any gate "cover the partner spelling" hoist to the direction that is safe, so an unsafe direction (a read the alias cannot yet serve) stays visible.
- **Evidence**: `docs/roadmap/features/296-fix-config-keys-contract/design.md` §1, §6; `scripts/check-config-wiring.mjs:610-619`.
- **Rule it implies**: A multi-week gated rollout should not be one `/sdd-execute` run on one harness branch; give each separately gated landing its own feature (spec, integration PR, C-16 promotion, merge-order row).

### 2026-11-07 — fix-agent-mcp-tools — design
- **Pattern**: When an SDK masks every exception that is not its own "anticipated failure" type (mcp `ToolError`), converting the raise sites is only half the fix: the proof must go through the SDK's dispatch (`server.call_tool`) and assert the exact type (`type(exc) is ToolError`, because the crash wrapper subclasses it), and a source-level AST guard ("every `raise` in the tool module is the SDK type, minus an exact-count allowlist") plus a set-equality sweep over the registered tool list (never a literal count) keeps new tools honest. Tests that call the raw tool function never see the masking, which is why this stayed green.
- **Evidence**: `docs/roadmap/features/303-fix-agent-mcp-tools/design.md`; defect report `docs/reports/2026-11-07-agent-mcp-tool-error-details-masked-defect.md`; `services/xstockstrat-agent/tests/test_tool_deadlines.py:303-322` (reusable AST walker).
- **Rule it implies**: collapse backend error detail to fixed hints by default and allow-list exact message strings per call site (not per tool or per code); pair every cross-service string contract with an anchored drift test plus a CI path-filter entry so the consumer suite runs when the producer changes. When a durable business-rule Then is reworded, make the feature's replacement scenario's Then byte-identical so launch-time promotion classifies it as a duplicate.

### 2026-11-09 — config-keys-relative-consumers — design
- **Pattern**: When a service reads a safety-critical key from a second namespace, give it a SEPARATE single-namespace watcher whose constructor argument is REQUIRED (error on nil) instead of one multi-namespace watcher or a nil-safe accessor. First-hit-wins lookup across namespaces lets a same-named row in the first namespace shadow the safety key at runtime (no static gate sees runtime rows), and a zero-value watcher never WARNs, so a missed wiring silently serves the code default.
- **Evidence**: `docs/roadmap/features/304-config-keys-relative-consumers/design.md` (Trading under S1); `services/xstockstrat-trading/internal/config/watchcore.go:352-365`; `services/xstockstrat-analysis/app/main.py:49` (second-watcher precedent).
- **Rule it implies**: A dependency that gates an order/halt path is a required constructor parameter that fails boot on nil; test doubles for it reject any key spelled with a namespace prefix (`MustSnapshotWatcher`), so a stale fixture cannot match a code default.

### 2026-11-09 — fix-sandbox-memory-cap — design
- **Pattern**: To enforce a resource cap a runtime may silently ignore, sample from the parent in the calling thread: `Popen.communicate(timeout=tick)` is resumable and is the only reaper, so every sample and kill happens before reap (no pid-reuse window, no thread/lock/pidfd). Arm it from a child-written handoff line on an inherited `pass_fds` pipe, written before the seccomp filter loads and closed before `exec` (trusted, unforgeable; threshold = the child's own read-back minus the headroom seam value). Count forked group members growth-only, and add an absolute resident rule (anon+shmem vs baseline+headroom+stack) for memory the VmData counter evades.
- **Evidence**: `docs/roadmap/features/300-fix-sandbox-memory-cap/design.md` § Chosen Approach, § Rejected Alternatives; adversary rounds 2-5 in that feature's `context.md`.
- **Rule it implies**: A guard that depends on observing another process must itself be probed for observability at startup (the fields exist AND move), with a gauge for "cannot observe", so a blind guard on one runtime is an alertable state rather than a silent gap.

### 2026-11-10 — block-fundamentals-strategy-on-etf — design
- **Pattern**: When the classification a story asks for (here "is ETF") cannot be detected reliably, enforce on the observable root cause instead ("zero executable epochs for the declared metrics"). Compute that availability with the same helper the evaluator uses (`component_would_execute` / `fundamental_component_inputs`). Keep the classification only as a best-effort label that can never change the decision. This catches the whole class (ETFs, non-filers, un-backfilled symbols) with no list to drift and no cross-language copy.
- **Evidence**: `services/xstockstrat-analysis/app/services/fundamentals_guard.py`; `services/xstockstrat-analysis/app/services/evaluator.py` (`component_would_execute`); `docs/roadmap/features/215-block-fundamentals-strategy-on-etf/context.md` (Archive Synthesis, Why).
- **Rule it implies**: A guard's availability predicate is derived from the consumer's own execution helper, never from a copied field list.

### 2026-11-10 — block-fundamentals-strategy-on-etf — design
- **Pattern**: Make a data-availability guard error-distinct. Its states are NOT_REQUIRED / NOT_ASSESSED / AVAILABLE / UNAVAILABLE / UNKNOWN / DISABLED, with precedence UNAVAILABLE > UNKNOWN > DISABLED > AVAILABLE.
  - Refuse only on proven absence.
  - UNKNOWN (outage, page cap, timeout) degrades to warn and keep.
  - DISABLED (kill switch) and NOT_ASSESSED (no bars) keep today's path.
  - On live surfaces, deny entry rather than skip evaluation, so exits still fire.
- **Evidence**: `services/xstockstrat-analysis/app/services/fundamentals_guard.py:21-31`; `services/xstockstrat-analysis/app/engine/live_loop.py` (`_fund_unavailable`, `deny_entry`).
- **Rule it implies**: A fail-closed guard needs an "unknown" state that never fails closed, and live enforcement acts on entries only.

### 2026-11-10 — block-fundamentals-strategy-on-etf — design
- **Pattern**: To drop bad evidence from a derived score, exclude it at derivation time instead of doing a write-time DELETE or adding a marker-column migration. Read every cell under the fingerprint, run the guard on each cell's window, filter, then apply the existing dedup order. The result is reversible and needs no DBA gate. A symbol with one refused and one eligible window keeps the eligible one. Any UNKNOWN raises and keeps the old grade.
- **Evidence**: `services/xstockstrat-analysis/app/handlers/servicer.py:2796` (`_exclude_refused_cells`); `services/xstockstrat-analysis/app/repositories/backtest_run_symbols.py` (`fetch_all_for_fingerprint`, `_ELIGIBILITY_ORDER`).
- **Rule it implies**: Prefer non-destructive read-side exclusion over deleting persisted evidence, and filter before dedup, never after.

### 2026-11-10 — fix-sandbox-seed-keys — reuse
- **Pattern**: Some states must not persist in the shared migration-rerun DB, for example a twin row that would fail another AC's read-back. To test a migration's conflict policy against such states, put the fixtures inside `BEGIN; … ROLLBACK;` in the assertion file:
  - take a TEMP baseline;
  - re-apply the up-file with `\ir`;
  - assert, including an `EXCEPT` both ways against the baseline for the untouched rows.
  
  No `migration-rerun.sh` edit is needed. It does require every statement in the migration to be re-runnable.
- **Evidence**: `scripts/migration-assertions/config-031.sql` (block 3, `\ir` replay); `docs/roadmap/features/243-fix-sandbox-seed-keys/context.md` (Archive Synthesis, Rejected alternatives).
- **Rule it implies**: Prefer an in-file BEGIN…ROLLBACK `\ir` replay over shared harness fixtures for conflict-path migration tests. Record the permanent coupling: a later schema or row change must update or retire the file.

### 2026-11-10 — fix-sandbox-seed-keys — design
- **Pattern**: A config data migration attributes its writes with `updated_by = 'system:config-migration-<NNN>'` and also sets `caller_identity = NULL`. The BEFORE UPDATE trigger copies `NEW.caller_identity` into `config_audit`, so a stale value mis-attributes the audit row. The sentinel also lets a later check tell migration-written rows from operator edits. Set it on every statement, including an INSERT, where the AFTER INSERT trigger would otherwise record `changed_by` NULL, and a description-only rewrite, where ListKeys would otherwise credit an operator with the migration's edit.
- **Evidence**: `services/xstockstrat-config/migrations/031_heal_indicators_sandbox_keys_full_dotted.up.sql:41-43`; `services/xstockstrat-indicators/app/maintenance/sandbox_keys_check.py` (`evaluate()`).
- **Rule it implies**: Every config-migration write sets the sentinel and clears `caller_identity`. Candidate addendum to the config-governance author-sentinel row.

### 2026-11-10 — signal-watchlist-expiry-pruning — design
- **Pattern**: Use this for a background sweep that shares tables with request-path writers taking locks in a different order (here `UpdateBinding` locks child then parent, while adds lock parent then child). The sweep stays out of every deadlock cycle if it:
  - makes every step `SKIP LOCKED` (parent, due rows, child rows);
  - deletes only the set actually locked;
  - commits per parent even when nothing was removed, so orphan cleanup persists;
  - emits events only for rows actually deleted.
  
  Skipped rows are retried on the next tick, and correctness stops depending on `instance_count: 1`.
- **Evidence**: `services/xstockstrat-portfolio/internal/repository/signal_expiry_repo.go` (`pruneListTx`, `lockDueExpiryTx`); `TestPrune_ConcurrencyNeverWaits` in `services/xstockstrat-portfolio/internal/repository/signal_expiry_prune_dbtest_test.go`.
- **Rule it implies**: A background deleter never waits on a lock. Its DELETE targets the `SKIP LOCKED`-returned set, never the requested set. Prove this with a real-DB test under `lock_timeout`, so a wait fails deterministically.

### 2026-11-10 — signal-watchlist-expiry-pruning — design
- **Pattern**: During rollout an older client cannot send a new linking field. Make the field's absence fail safe: a provenance-less add untracks the entry, so it is never pruned and never pruned early. Deploy order stops mattering, and a pause or kill-switch config key becomes unnecessary.
- **Evidence**: `services/xstockstrat-portfolio/internal/service/portfolio_service.go` (`expiryIntentFor`); `TestAddPath_Untrack` in `services/xstockstrat-portfolio/internal/repository/watchlist_signal_expiry_add_dbtest_test.go`.
- **Rule it implies**: An additive field that enables a destructive behaviour defaults, when absent, to the non-destructive state.

### 2026-11-10 — signal-watchlist-expiry-pruning — reuse
- **Pattern**: Real-DB tests against a global classifier or global tick, which scans every row in the shared test DB:
  - filter results to the test's own rows;
  - take bounds from a live REPORT (`live - 1`), not literal 0/1;
  - use DB-`now()`-relative times and sequence ids, never fixed dates or ids, which rot as the CI clock advances.
  
  For interleaving tests, park one side on a known lock (polled via `pg_stat_activity`) instead of looping a race. A test that must wait needs its own pool without the harness `lock_timeout`.
- **Evidence**: `services/xstockstrat-portfolio/internal/repository/signal_expiry_backfill_dbtest_test.go` (`TestBackfill_IngestInterleavingSkipsChanged`, `TestBackfill_IngestRaceNeverLeavesEntryRemovable`).
- **Rule it implies**: No fixed calendar dates or fixed ids in real-DB fixtures. Concurrency tests are deterministic (lock-parked), and any race variant is kept only as an invariant check.

### 2026-11-10 — filter-otc-symbols — design
- **Pattern**: Gate a "stop wasting work on X" filter at the ADD sites of a shared cache (the warm set), never at its readers.
  - Leave one read path ungated, so legitimate holders re-add the entry.
  - Prune once, on the first authoritative load, not on every refresh. Per-refresh pruning was rejected in round 4: it creates permanent data holes (bar gaps, `MARK_SOURCE_NONE`) for held entries that only the ungated path keeps alive.
- **Evidence**: `services/xstockstrat-marketdata/internal/service/asset_servability.go` (`markWarmIfServable`); `services/xstockstrat-marketdata/docs/context-constitution.md` (MARKETDATA-16); `docs/roadmap/features/282-filter-otc-symbols/context.md` (Archive Synthesis, Why).
- **Rule it implies**: Before filtering a shared cache, list every consumer that relies on its membership. Gate inserts only, and keep at least one ungated re-add path for consumers that must survive the filter.

### 2026-11-10 — filter-otc-symbols — design
- **Pattern**: When a singleflight-coalesced batch call filters part of its request, key the flight on the FULL request and filter only inside the closure. If the key is the filtered set, callers that differ only in filtered members share the leader's side results (here, the previous-close map).
- **Evidence**: `services/xstockstrat-marketdata/internal/service/marketdata_service_test.go` (`TestBatchGetLatestPrice_AC13_FlightKeyCoversUnservable`).
- **Rule it implies**: A singleflight key covers every input that shapes any part of the shared result, not only the part that does the expensive fetch.

### 2026-11-10 — fix-analysis-admin-formula-refusal — design
- **Pattern**: A permanent refusal (permission or visibility) gets its own terminal degraded state. Never fold it into the retryable "unavailable" state or the UNKNOWN sentinel.
  - Folded into `unavailable`, the 300 s heal re-stamped the refused row forever.
  - The `bar_epoch=-1` sentinel would have re-kicked it every 300 s.
  
  The fix is a RESOLVED 0/0 verdict with a real `bar_epoch >= 0`. It carries its own provenance token / `readiness_json` key, which the retry selector (keyed on `"unavailable"` only) never matches. It clears only on a normal recompute (daily refresh, new bar or TTL).
- **Evidence**: `services/xstockstrat-analysis/CLAUDE.md` (formula_unreadable sections); `services/xstockstrat-analysis/app/handlers/servicer.py` (heal selector); `docs/roadmap/features/289-fix-analysis-admin-formula-refusal/acceptance.feature` `@AC-9`, `@AC-24`.
- **Rule it implies**: When adding a degraded-row state, state explicitly whether every retry/heal selector picks it up. A cause that cannot change without operator action must never match a retry selector.

### 2026-11-10 — fix-analysis-admin-formula-refusal — design
- **Pattern**: To reclassify a refusal from RPC A (`GetFormula`) because RPC B (`ExecuteFormula`) will refuse too:
  - prove A-refused ⇒ B-refused by reading both server handlers down to their shared predicate (`_load_formula` + `_can_read_formula`);
  - enumerate the reverse case (an admin's audited `GetFormula` of a foreign formula succeeds while `ExecuteFormula` refuses) and leave it untouched;
  - keep outages (UNAVAILABLE, including admin-audit UNAVAILABLE) on their old path.
- **Evidence**: `services/xstockstrat-analysis/app/handlers/servicer.py` (`_formula_fundamentals`); `services/xstockstrat-analysis/CLAUDE.md` (fundamentals gate section); `docs/roadmap/features/289-fix-analysis-admin-formula-refusal/context.md` (Archive Synthesis, Why).
- **Rule it implies**: Any change that classifies one RPC's error by what a second RPC will do cites the shared server-side predicate and lists the asymmetric caller class.

### 2026-11-10 — fix-ctx-cancel-warn-flood — ordering
- **Pattern**: Use this when a spec splits a fix and its paired tests into separate steps (P-06 RED-first) and the fix adds a new symbol the tests reference:
  - capture RED by temporarily swapping in the pre-fix file (`git show <sha>~1:<path>`) plus a throwaway stub file that declares the new symbol;
  - run each test alone (`-run '<Test>$'`);
  - restore the file and prove byte-identity with `cmp` before committing.
  
  Without the stub, RED is a package-wide compile failure that proves nothing per test. Expect panics instead of assertion failures where test literals leave a concrete dependency nil. A panic inside a goroutine aborts the binary with no `--- FAIL` line.
- **Evidence**: `services/xstockstrat-marketdata/internal/service/marketdata_service_test.go` (`TestFetchAndCacheBars_AC*`); `services/xstockstrat-portfolio/internal/service/portfolio_sync_cancel_test.go`; `docs/roadmap/features/290-fix-ctx-cancel-warn-flood/context.md` (Archive Synthesis, Scars).
- **Rule it implies**: A split test step's RED note names the stub-the-new-symbol method and, per test, the predicted failure mode (assertion vs nil-dependency panic).

### 2026-11-10 — fix-marketdata-dead-symbol-ingest — reuse
- **Pattern**: When RED must be captured after the implementation has landed, use targeted working-tree mutants, then revert them:
  - one "feature disabled" mutant (here `resolveBarIngestBackoff`→0, i.e. the old request-everything behaviour) must fail EVERY test, including every positive control, while the pre-existing tests pass;
  - one boundary mutant per hand-picked threshold (`hits*2 >= active` instead of `>`) must be caught by a named boundary case.
  
  Pre-tree compile failures only prove that the symbols exist.
- **Evidence**: `services/xstockstrat-marketdata/internal/service/bar_hold_test.go` (`TestBarHold_PartialOutageNeverHolds/exactly_half_is_not_informative`); `docs/roadmap/features/291-fix-marketdata-dead-symbol-ingest/context.md` (Archive Synthesis, Scars).
- **Rule it implies**: Retroactive RED for a threshold rule needs a disabled-feature mutant plus one off-by-one mutant per threshold. This reinforces P-06/C-08.

### 2026-11-10 — fix-analysis-live-loop-budget-seed — design
- **Pattern**: To quiet a steady-state over-budget WARN without losing signal, latch on the *effective budget* in one nullable instance field:
  - WARN only when the latch differs from the current budget, then set the latch.
  - Clear it on any under-budget cycle and on the zero-records early return.
  - Keep the metric counter unconditional, and keep the WARN text byte-identical so Loki queries keep matching.
  - A pair-count latch re-warns on drift. A time-window throttle adds a knob and still re-warns.
- **Evidence**: `services/xstockstrat-analysis/app/engine/live_loop.py:318,443,455-456,474`; `services/xstockstrat-analysis/tests/test_live_loop.py` `test_overflow_warn_once_per_state`; `docs/roadmap/features/293-fix-analysis-live-loop-budget-seed/acceptance.feature:11` (@AC-2).
- **Rule it implies**: Dedupe a steady-state log on the operator-controlled input that defines the state, not on the drifting measurement. Clear the latch on every early-return arm, and assert the counter's exact call list so the dedupe cannot swallow the metric.

### 2026-11-10 — fix-analysis-live-loop-budget-seed — design
- **Pattern**: Size a `SetConfig` upper bound from the alert the value can trip, not from a guessed capacity.
  - Here, interval + budget-scaled cycle duration must stay under the 1800 s `xstk-analysis-no-scoring` heartbeat window.
  - The registry comment names the alert uid and the joint condition, so changing the alert cannot silently invalidate the bound.
  - A maximum below today's fleet size (400 < 690 pairs) is a trap: the overflow state could never be cleared through config.
- **Evidence**: `services/xstockstrat-config/src/grpc/configServiceImpl.ts:137-138` (and the comment above it); `docs/roadmap/features/293-fix-analysis-live-loop-budget-seed/context.md` (Archive Synthesis, Why).
- **Rule it implies**: A bound comment names the alert or invariant it protects. Check every proposed maximum against today's observed value before adopting it.

### 2026-11-10 — signal-map-instrumentation — design
- **Pattern**: To add metrics to 12 services without a cross-language library, put a provider-rebinding accessor in each service's existing telemetry module:
  - Go caches per (`otel.GetMeterProvider()` identity, `meterGen` bumped in `Init`).
  - Python rebinds on `metrics.get_meter_provider()` identity, and is a no-op while the API proxy provider is installed.
  - Node caches per `metrics.getMeterProvider()`.
  - Every record call is wrapped so it never raises.
  
  Test readers installed after import see the instruments, there is no duplicate-instrument warning, and `OTEL_ENABLED` unset stays a no-op. Close it out with one allowlist test per service. The test drives every `Record*` helper and fails on any non-constant or identifier/secret label key. Its RED is adding a `symbol` attribute to one call.
- **Evidence**: `services/xstockstrat-trading/internal/telemetry/otel.go` (`meterGen`); `services/xstockstrat-analysis/app/telemetry.py`; per-service `telemetry_allowlist_test.go` / `test_telemetry_allowlist.py` / `telemetryAllowlist.test.ts`.
- **Rule it implies**: New OTel instruments go through the module's rebinding accessor, never a create-once module global. Register gauges after telemetry init. Every service with custom instruments keeps a label-allowlist test.

### 2026-11-10 — signal-map-instrumentation — design
- **Pattern**: A "signals only, no behaviour change" scope is enforced by splitting each finding into a signal half (in scope) and a behaviour half. Behaviour halves go to a numbered Deferred table that an acceptance scenario checks (AC-44), so a deferral cannot silently vanish. When a security gate needs attribution, add a log-only classifier (`secretDenialReason`), keep the boolean authoritative, and parity-test the two over a combinatorial sweep.
- **Evidence**: `docs/sdd/business-rules/platform.feature` (@AC-44 @feature-294); `services/xstockstrat-config/src/__tests__/secretCallerAuthz.test.ts`; `docs/roadmap/features/294-signal-map-instrumentation/context.md` (Archive Synthesis, Deferred follow-ons).
- **Rule it implies**: Observability features never change control flow, and every split-off behaviour fix is recorded in a checked table. Attribution on a security decision is log-only, with a parity test against the gate.

### 2026-11-10 — signal-map-instrumentation — reuse
- **Pattern**: Define loop liveness per loop, not globally.
  - The denominator is "items that reached the fallible call".
  - No record when that count is > 0 and all of them failed; `idle` when there were 0 items; `skipped` when items existed but none reached the call.
  - Gated-off loops write `state=disabled|paused|budget`.
  - Event-driven consumers write on a 60 s leading edge.
  - A loop that already writes a per-tick cycle record keeps it (KEPT) rather than adding a second one.
  - The tick helper takes a duration, not a start time, so the caller's clock seam controls `duration_ms`.
- **Evidence**: `services/xstockstrat-trading/CLAUDE.md` and `services/xstockstrat-portfolio/CLAUDE.md` § Observability (feature 294).
- **Rule it implies**: Before adding a liveness signal, write each loop's success and failure rule in a table, and reuse an existing cycle record rather than adding a parallel one.

### 2026-11-10 — fix-config-keys-drift — design
- **Pattern**: Before adding a liveness or heartbeat message to a long-lived stream, check how every deployed old client applies a message. Old Python/Node config watchers replace their whole snapshot on any message, so a new `HEARTBEAT` type with empty values would wipe them. The compatible signal was a full-namespace DELTA re-send of the cached payload. That proves only transport liveness, so it was paired with a heartbeat on the LISTEN socket itself.
- **Evidence**: `services/xstockstrat-config/src/grpc/configServiceImpl.ts` (10 s re-send, `config_heartbeat` LISTEN); `docs/roadmap/features/295-fix-config-keys-drift/context.md` (Archive Synthesis, Rejected alternatives).
- **Rule it implies**: A new stream message type must be a no-op under the oldest deployed client's apply logic; otherwise, reuse an existing type with a full payload.

### 2026-11-10 — fix-config-keys-drift — ordering
- **Pattern**: When a data-heal migration ships beside a schema marker that a later contract feature anchors on, number the marker BELOW the heal (marker N, heal N+1). golang-migrate never applies a version below the current one, so a dev or compose DB already past a higher-numbered marker would silently skip a lower-numbered heal. Numbering the heal above the marker also keeps it above the later feature's `contract-of` floor.
- **Evidence**: `services/xstockstrat-config/migrations/040_config_markers.up.sql`; `services/xstockstrat-config/migrations/041_heal_config_keys_to_reader_catalog.up.sql`.
- **Rule it implies**: Number a heal above every marker or floor migration it ships with.

### 2026-11-10 — fix-config-keys-drift — design
- **Pattern**: To prove a config row dead, combine static analysis with runtime read evidence.
  - Each watcher logs `config.read_key` on first read.
  - Each watcher re-emits its cumulative read set every 6 h, alongside a `config.read_coverage` heartbeat.
  - Silence over a release window means "unread" only for (service, ns) pairs that logged coverage in every window.
  - UI-read namespaces can never be proven dead this way.
- **Evidence**: `services/xstockstrat-trading/internal/config/watchcore.go`; `services/xstockstrat-analysis/app/config/watch_core.py`; `services/xstockstrat-ledger/src/services/configWatcher.ts`; `packages/otel/produced-signals.tsv`.
- **Rule it implies**: Never delete a "dead" row on extractor evidence alone. Require runtime evidence whose absence is itself observed.

### 2026-11-10 — fix-config-keys-drift — reuse
- **Pattern**: Make an executor pool live-resizable by putting a resizable gate in front of a fixed-size pool. The gate is a limiter whose `limit_fn` is re-read and woken from the config watcher's `on_change`.
  - Free a slot from a done-callback on an `asyncio.shield`-ed executor future, so a caller timeout never frees a still-running thread.
  - Use a deque of waiter futures, not `asyncio.Condition`, which cannot be notified from a synchronous hook.
  - Swap-and-drain would break the concurrency bound.
- **Evidence**: `services/xstockstrat-analysis/app/config/live_limits.py`; `services/xstockstrat-analysis/app/services/compute_pool.py`; `services/xstockstrat-analysis/tests/test_compute_pool.py`.
- **Rule it implies**: Register the limiter `wake` in the servicer constructor and route every compute call through the pool. A grep test forbids `run_in_executor(self._compute_executor`.

### 2026-11-10 — fix-config-keys-contract — reuse
- **Pattern**: When read-based review keeps finding test-blast-radius gaps, measure instead:
  - in a throwaway worktree, install the one service;
  - run its suite to get a green baseline;
  - apply only the behaviour-changing step and re-run;
  - map every red test to a step's Files.
  
  Three review cycles each missed files. One 8-second install plus two suite runs gave the exact radius: 84 red tests in 7 files, none outside the listed Files. The run also showed that a log-literal change was load-bearing for an unrelated AC.
- **Evidence**: `docs/roadmap/features/296-fix-config-keys-contract/context.md` (Archive Synthesis, Scars); `services/xstockstrat-config/src/__tests__/`.
- **Rule it implies**: A behaviour change that tightens a shared request path records a measured blast radius (red count per file from a worktree run) in the impl-spec before execute. A grep-estimated count does not satisfy the test-blast-radius check.

### 2026-11-10 — fix-config-keys-contract — design
- **Pattern**: Writes that race a rename migration can create twins. To resolve them, use last-writer-wins on `updated_at`. This works only if the rename migration disables any audit trigger that rewrites `updated_at = NOW()`, so a renamed row keeps its original write time. Treat rows whose author is NULL or `system:%` as migration-seeded, and let them always lose, because the API path always writes a non-empty author. Delete and rename in separate statements when a non-deferrable unique index is involved.
- **Evidence**: `services/xstockstrat-config/migrations/045_config_keys_relative_check.up.sql`; `services/xstockstrat-config/migrations/044_config_keys_relative.up.sql` (DISABLE TRIGGER); `docs/roadmap/features/296-fix-config-keys-contract/context.md` (Archive Synthesis, Why).
- **Rule it implies**: A migration that rewrites keys under live writers names the writer's probe/upsert transaction boundary and picks a value-preserving resolution rule. Never use "new spelling always wins" when the API's probe and write are separate autocommit statements.

### 2026-11-10 — fix-sandbox-memory-cap — reuse
- **Pattern**: To test a backstop for a control that a production runtime may silently ignore, add exactly one seam that lifts only the kernel layer: `_child_headroom` → `2**40` raises the child's RLIMIT_DATA.
  - The backstop keeps enforcing the real threshold. A unit test pins that its threshold is identical with the seam on and off.
  - The RED is then honest. With the seam on and the backstop missing, the reported bug reproduces on CI: the 400 MiB formula ends `success`.
  - The same seam powers the "not enforced" startup-probe test.
- **Evidence**: `services/xstockstrat-indicators/tests/test_sandbox_watchdog.py` (seam on/off threshold test); `services/xstockstrat-indicators/acceptance/fix-sandbox-memory-cap.feature`.
- **Rule it implies**: When a fix exists because a runtime ignores a kernel control, the spec names the single seam that emulates that runtime on CI, plus a test proving the seam does not shift the backstop's own threshold.

### 2026-11-10 — batch-execute-token-reduction — perf
- **Pattern**: A workflow-internal `agentType` with a minimal `tools:` list cuts an agent's fixed first-turn context from about 100K tokens to about 23.6K (checker) to 28.3K (writer, including a ~13 KB spike prompt). The 100K comes from the default subagent's 56 tool schemas, about 700 deferred MCP names, the skill listing and the root CLAUDE.md. The scoped type composes with `isolation:'worktree'`, and a deferred MCP tool stays reachable through a ToolSearch select. Fixed context is paid again on every turn (60–145 turns per step agent), so it dominates cost.
- **Evidence**: `.claude/agents/sdd-batch-checker.md`; `.claude/agents/sdd-batch-writer.md`; `docs/roadmap/features/301-batch-execute-token-reduction/context.md` (Archive Synthesis, token baseline; first-turn 23597/28309).
- **Rule it implies**: Any workflow `agent()` call that runs many turns gets a scoped agent type carrying only the tools its stage needs. The default subagent type is for one-shot stages only.

### 2026-11-10 — flatten-homelab-app-env — design
- **Pattern**: In a layered secret/config table (a shared `common` layer plus per-target namespaces), treat a same-named key in the target's own namespace as an override, not a collision.
  - One merged accessor (`keys_for(target)`) returns one entry per name: own namespace first, then `common`. An overridden name keeps its `common` position.
  - `required` is the OR of the merged rows, so an override can never make a required base key optional.
  - An empty override falls through like any empty value.
  - Only names declared in both layers can be overridden.
  - The only table checks are "a non-common row targets only its own namespace's target" and "no namespace declares a name twice".
  
  This replaced a "map may not contain common keys" guard. The single merged view replaced a proposed raw-plus-merged pair that would have drifted.
- **Evidence**: `scripts/sops_secrets.py` (`keys_for`); `scripts/sops-secrets.test.sh` (cases 14-18).
- **Rule it implies**: Layered config gets exactly one merged accessor, with own-first precedence and OR'd `required`. Never a collision guard, and never a second derived view.

### 2026-11-10 — flatten-homelab-app-env — reuse
- **Pattern**: To test a rule before any real data uses it (here, namespace overrides with no override row shipped):
  - keep the declarative table read at call time, and derive nothing from it at import;
  - have the test harness inject hypothetical rows through an env-var prelude (`T_KEYS_EXTRA`, `ast.literal_eval`, appended to `s.KEYS`) that production never reads;
  - pair it with an anti-vacuity flip: inverting the precedence made case 14 fail.
- **Evidence**: `scripts/sops-secrets.test.sh` (`T_KEYS_EXTRA` prelude, cases 14-18).
- **Rule it implies**: A rule that ships ahead of its first use is tested through injected table rows, which requires that no module-level cache is derived from the table.

### 2026-11-10 — flatten-homelab-app-env — design
- **Pattern**: When an output set is defined by exclusion (VM `.env` = every resolved homelab key except the CI-only `HOMELAB_EXPORTS`), a new deploy-only key ships to the target silently. The operator accepted that model over an allow-list or a compose-derived list. The mitigation is a test that pins a reviewed literal list of the keys the exclusion produces (`DB_PASSWORD APP_URL SEED_USER_ID`). Adding any key then forces a reviewed diff that names the stray key.
- **Evidence**: `scripts/sops-secrets.test.sh` (VM `.env` literal-list test).
- **Rule it implies**: Every exclusion-defined secret export has a literal-list tripwire test.

### 2026-11-10 — fix-agent-mcp-tools — reuse
- **Pattern**: When an exception type must change at a surface while the layer below still catches the old built-in internally, give the new class both bases (`ClientArgumentError(ToolError, ValueError)`).
  - Internal `except ValueError` catches and the unmodified lower-layer tests stay green.
  - The surface still forwards the text.
  - Per-call-site translation clauses become unnecessary; 15 per-tool `except ValueError` clauses were dropped.
  - Use a plain type only at the outermost layer, where no internal catcher exists and one rule is worth the one-time test flip.
- **Evidence**: `services/xstockstrat-agent/app/client.py` (`ClientArgumentError`); `services/xstockstrat-agent/tests/test_tool_errors.py`.
- **Rule it implies**: Retyping an exception for a consumer must not change the behaviour of existing internal catch sites. Wherever the old type is still caught, add the new type as a base; do not replace the old one.

### 2026-11-10 — fix-agent-mcp-tools — design
- **Pattern**: Once a tool forwards error text to its caller, any conversion error built from caller input becomes an echo channel. `int("12abc")` and protobuf int64-overflow assignment messages both include the value, which may be a secret.
  - Wrap the whole conversion chain in one `try` that raises fixed text (`value is not a valid <type>`). The chain includes the protobuf field assignment, not just `int()`/`float()`.
  - Test it with a too-large-integer row as well as a non-numeric one, with the stub mocked so the real conversion runs.
- **Evidence**: `services/xstockstrat-agent/tests/test_tool_errors.py` (rows `12abc`, `99999999999999999999`).
- **Rule it implies**: Audit an error path for input echo before removing its masking. Refuse conversion failures with fixed text.

### 2026-11-10 — config-keys-relative-consumers — ordering
- **Pattern**: To drain a shrink-only ratchet baseline whose entries carry no `file` across per-family commits, delete each entry in the commit of the LAST reader of that id.
  - Deleting it earlier is RED (the finding is still produced). Keeping it later is STALE.
  - Before planning commits, derive the multi-reader id table twice, independently.
  - Accept the mid-sequence non-blocking `readers-disagree` lines.
  
  This took 180 → 0 entries in 12 commits with no intermediate red commit.
- **Evidence**: `scripts/check-config-wiring.mjs` (ratchet, `sameId`); `docs/roadmap/features/304-config-keys-relative-consumers/context.md` (Archive Synthesis, Scars).
- **Rule it implies**: When a baseline is drained across commits, name the draining commit per id (the last reader), not per service.

### 2026-11-10 — config-keys-relative-consumers — reuse
- **Pattern**: To force every stale test call site onto a newly guarded double:
  - Rename the Go constructor (`NewSnapshotWatcher` → `MustSnapshotWatcher(ns, values)`), so every old call is a compile error. Do not add a second constructor that leaves an unguarded path.
  - Where a durable assertion checks a WARN that names the key, split the key constant into a relative read key and a separate `…FQN` display constant, so the assertion cannot pass on a substring.
  - Guard only doubles that model stored values. A default-returning stub returns the same for either spelling, so a guard there asserts nothing.
- **Evidence**: `services/xstockstrat-trading/internal/config/config.go` (`MustSnapshotWatcher`); `services/xstockstrat-trading/internal/config/config_test.go` (`brokerTimeoutFQN`).
- **Rule it implies**: Make a test-seam tightening break the build at stale call sites. Give WARN-text assertions their own FQN constant. Spend guard effort only on doubles that can tell the spellings apart.

### 2026-11-10 — config-dead-rows-prune — design
- **Pattern**: Write a destructive data migration as ONE top-level data-modifying CTE that is both renumber-safe and replay-safe.
  - No lock and no data-dependent RAISE.
  - A latch marker gates every CTE, including the marker's own INSERT.
  - The actor and the content name no migration number, so a merge-time renumber only renames files and the rehearsed file sha survives.
- **Evidence**: `services/xstockstrat-config/migrations/046_config_dead_rows_prune.up.sql`; `services/xstockstrat-config/src/__tests__/deadRowsMigration.test.ts`.
- **Rule it implies**: A config migration that deletes or rewrites rows uses a single latched statement with a number-free actor (`system:config-migration-feature-<slug>`), never `LOCK TABLE` retries. This is a candidate CONFIG-* invariant.

### 2026-11-10 — config-dead-rows-prune — reuse
- **Pattern**: Prove "no reader" from logs with a positive control.
  - For each (service, ns) pair, the distinct read-hit keys in the export must be ≥ the `keys=N` that service last logged.
  - Add sibling-key controls that must come back `kept:read-hit`.
  - Add a free-text sweep.
  
  Together these catch an export that silently drops keys, which an absence-based verdict cannot detect on its own.
- **Evidence**: `scripts/check-config-wiring.mjs` (`loadEvidence` / `deadRowVerdict`); `scripts/config-heal/dead-row-evidence.tsv`.
- **Rule it implies**: Any verdict built on absence of log evidence needs a per-pair positive control that exercises the export itself. Known blind spot: a key logged under an unexpected namespace.

### 2026-11-10 — config-dead-rows-prune — reuse
- **Pattern**: When `/sdd-execute` forbids a local database, parse every migration file, DO body, heredoc and harness-built SQL string with `pglast` (the real PostgreSQL grammar) before pushing. Let CI on the integration PR be the live run. This catches syntax and statement-shape errors offline at no cost.
- **Evidence**: `scripts/migration-rerun.sh` (pass 2d); `services/xstockstrat-config/migrations/046_config_dead_rows_prune.up.sql`; `scripts/migration-assertions/config-046.sql`.
- **Rule it implies**: A migration authored without a database is pglast-parsed in full before push, and the impl-spec names CI as the live check.

### 2026-11-10 — config-keys-alias-removal — design
- **Pattern**: Inline SQL test fakes should throw on any query text they do not recognise, not fall through to `{ rows: [] }`.
  - When 306 changed the SetConfig probe from `key IN ($2,$3)` to `key = $2`, the fall-through fake in `perUserSecrets.test.ts` would have answered "no rows" and stayed green.
  - Making `setConfigSpelling.test.ts`'s fake throw on `key IN` is what turned the old probe RED.
  - When many fakes route on a literal SELECT text, change only the WHERE and the bind order, never the select list.
- **Evidence**: `services/xstockstrat-config/src/__tests__/perUserSecrets.test.ts` (`makeStorePool`); `services/xstockstrat-config/src/__tests__/setConfigSpelling.test.ts` (`selectRows`).
- **Rule it implies**: A pool/SQL fake throws `unrecognised SELECT` for any query it does not explicitly model. When changing a query that fakes route on by text, freeze the matched substring and the parameter positions. Candidate under C-13.

### 2026-11-10 — config-keys-alias-removal — ordering
- **Pattern**: Before removing a compat shim whose "still used" WARN fires only on a rare path (here, only inside a systemic escalation), use three pieces of evidence:
  - (a) a zero count of the WARN;
  - (b) a non-zero positive-control count on the same selector and window;
  - (c) `git merge-base --is-ancestor <consumer-fix merge sha> <deployed image sha>`, plus a read of the consumer code at the deployed sha.
  
  The zero count alone is near-vacuous. (c) is what proves no caller still needs the shim. This extends the existing positive-control rule.
- **Evidence**: `docs/roadmap/features/306-config-keys-alias-removal/acceptance.feature` (@AC-7, amended Then); `docs/roadmap/features/306-config-keys-alias-removal/context.md` (Archive Synthesis, Why).
- **Rule it implies**: A shim-removal earliest-start gate requires deployed-image ancestry of the consumer fix, in addition to a log zero-count with a positive control.

### 2026-11-20 — fix-mcp-deadline-budget — design
- **Pattern**: A heal migration that casts a text config value in its WHERE must put the cast inside `CASE WHEN value_data ~ re THEN value_data::numeric > N ELSE false END`. Postgres does not guarantee qual evaluation order, so `value_data ~ re AND value_data::numeric > N` can abort the migration on one non-numeric row.
- **Evidence**: `docs/roadmap/features/314-fix-mcp-deadline-budget/debate.md` (O-20); `docs/roadmap/features/314-fix-mcp-deadline-budget/design.md` § 4.
- **Rule it implies**: Guard every cast of `config.config_values.value_data` in a migration predicate with `CASE`, and test a non-numeric row.

### 2026-11-11 — homelab-otel-host-provider — design
- **Pattern**: Before freezing a documented query or label design, interrogate the live datasource instead of the docs: three read-only Grafana checks falsified the spec's premise ("resource attributes land on `target_info` only"), showed Go/Node series carry no `instance`, and found per-restart duplicate `target_info` rows that make a bare `group_left` join error for ~5 minutes after any redeploy; the fix (a `group by` wrapper and `deployment_environment` in the join keys) came from those facts.
- **Evidence**: `docs/roadmap/features/332-homelab-otel-host-provider/recon.md` § Live Grafana Cloud facts; `debate.md` D-3, D-9, D-14, D-20.
- **Rule it implies**: Verify label promotion and join cardinality against the live datasource (including across a restart) before documenting a join query.

### 2026-11-11 — homelab-otel-host-provider — reuse
- **Pattern**: To keep a documented query honest, put it in a fenced block with a machine-readable info string (`promql otel-guard:host-provider`) and have the existing CI guard parse exactly those blocks. The guard checks exactly-one, balanced, registered, and the required matchers. Unlike a PromQL parser, it needs no new dependency. Without it, prose queries silently rot when a label or series changes.
- **Evidence**: `scripts/check-otel-produced-signals.py` Part 6 (`check_query_blocks`, `selector_lacks`); `docs/patterns/observability.md` § Separating DO and homelab; `scripts/tests/test_check_otel_produced_signals.py` AC-10/AC-11 cases (Steps 15–16).

### 2026-11-11 — webhook-fanout-callback — design
- **Pattern**: When a side effect must follow "every terminal transition" and the terminal writes are spread over several unfunneled sites (ingest backfills: seven sites in five paths, one of them a bulk restart reconcile that emits nothing), give the side effect ONE path that selects by persisted state and builds its payload from the row, and let each write site only wake that path (an `asyncio.Event`). Coverage then holds by construction, the write path never makes the outbound call, and there is a single payload builder instead of a live one and a retry one that can disagree.
- **Evidence**: `docs/roadmap/features/334-webhook-fanout-callback/recon.md` (terminal-write table T1–T7); `debate.md` D-11, D-12, R-7, R-8, O-1, O-2.
- **Rule it implies**: For an at-least-once hand-off after a multi-site state transition, prefer "select by state + wake-up" over an inline call per site (C-10); publish once per entity when a known defect can re-drive the state.

### 2026-11-12 — seed-curated-templates — design
- **Pattern**: When seed data must be proven equal to a live environment, make the reference a raw machine export (a committed read-only SQL whose output is committed unedited) and never an agent's transcription of tool output: a transcribed snapshot and the hand-written seed can share one copy error and still agree. Compare long text by hash and small JSON structurally, and derive any id-rewrite map from the export instead of trusting a hand-written one.
- **Evidence**: `docs/roadmap/features/335-seed-curated-templates/debate.md` O-1, O-3, D-9, D-21.
- **Rule it implies**: A parity check is only as independent as its reference; if the same hand produced both sides, it proves agreement, not correctness.

### 2026-11-12 — metrics-host-provider-label — design
- **Pattern**: When a "label on every metric" requirement meets SDKs whose Views can only filter attributes, wrap the metric EXPORTER (one construction site per runtime) instead of touching instruments: the label is added after aggregation, so existing in-memory-reader allowlist tests stay green unedited and need no C-16 rewrite of instrument-level rules. Read each pinned SDK's exporter contract first (selector binding, aliasing of datapoint attributes, frozen dataclasses) and prove it with a wire test that decodes the real OTLP body.
- **Evidence**: `docs/roadmap/features/337-metrics-host-provider-label/recon.md` Mechanism matrix; `debate.md` D-4, D-5, D-8, D-12.
- **Rule it implies**: A new constant label that coexists with old unlabelled series makes any documented `group_left` join error for one lookback window; pre-aggregate the left operand (`sum without (<label>)`) and pin it in the doc guard.

### 2026-11-12 — metrics-host-provider-label — ordering
- **Pattern**: Query the live datasource for the cheap falsifiable facts (label names, a `group_left` over an already-present label, the usage series for a baseline) during recon, and make the first implementation step a gating smoke test that exercises the third-party behavior (label ingestion, query error) before any 12-runtime rollout.
- **Evidence**: `docs/roadmap/features/337-metrics-host-provider-label/recon.md` Live Grafana facts; `debate.md` D-9, D-19.
- **Rule it implies**: A Then that quotes third-party output (label names, error text) is verified or smoke-tested before it is promoted into a durable suite.

### 2026-11-12 — python-otel-instance-id — design
- **Pattern**: When one runtime deviates from a documented per-runtime contract (here Python kept an SDK-generated `service.instance.id` while Go/Node/UI set `<host.provider>-<service.name>`), converge it by flipping the existing preserve-assertion test-first, asserting the exact value on every signal over the wire (traces, metrics, logs), and recording the observed RED failure mode; that answers the "where does the library default come from" question without installing the library. Put the new doc text outside the CI guard's fenced blocks so the guard stays byte-identical, and protect the new doc contract with strings in the existing guard test.
- **Evidence**: `docs/roadmap/features/336-python-otel-instance-id/debate.md` D-4, D-6, D-7, D-22; `services/xstockstrat-ingest/tests/test_telemetry.py:172-218`.
- **Rule it implies**: Treat an unverified third-party default as a risk to be proven by the wire test, with a stop-and-return-to-design condition, never as a given.

### 2026-11-13 — notify-commsgun-channel — design
- **Pattern**: A consumer that reacts to the config watcher's `'update'` event must gate on the snapshot `version`, not on the event: the config service re-sends each subscriber's last payload on every 10 s liveness tick, so "refresh on update" is a 10 s poll. The content version already folds in each secret row's `updated_at`, so a version-gated `GetSecret` still sees a rotation; add a dirty flag for an update that lands mid-resolve.
- **Evidence**: `services/xstockstrat-config/src/grpc/configServiceImpl.ts:197`, `:205-214`, `:283-298`; `services/xstockstrat-notify/src/services/configWatcher.ts:97-107`; `docs/roadmap/features/338-notify-commsgun-channel/debate.md` D-12, O-1.
- **Rule it implies**: Treat the watcher `'update'` as "a snapshot arrived", never as "something changed"; compare versions before doing work.

### 2026-11-16 — alpaca-adaptive-rate-limit — design
- **Pattern**: An in-client retry or wait added to a broker/vendor adapter changes every caller's time budget and error class at once. The design only converged after it enumerated, per call site, (a) the context and deadline the call runs under, (b) how its error is classified upstream (definite vs uncertain), and (c) what persistent state is already in flight (a PENDING intent, a loop tick). Three rules came out of that table: a refusal must be a typed, definite error that never wraps a context error; a call bounded by one timeout must still send its zero-wait first attempt ("only a non-zero wait is fit-tested"); and a dedup row may be deleted only while PENDING and only after a definite non-processing reply.
- **Evidence**: `docs/roadmap/features/347-alpaca-adaptive-rate-limit/debate.md` D-7, D-12, D-17, D-25, D-28; `services/xstockstrat-trading/internal/service/trading.go:2565-2569`; `services/xstockstrat-trading/internal/service/order_intent.go:79-108`.
- **Rule it implies**: Before adding a retry, wait or timeout inside a shared client, build the per-call-site table (context, upstream classification, in-flight state) in recon, and state the zero-wait rule explicitly in the client's contract.

### 2026-11-16 — fix-edgar-historical-fundamentals — design
- **Pattern**: Vendor metadata that describes the document (SEC companyfacts `fy`/`fp`, copied from each filing's cover page) is not an identity for the facts inside it. The design converged once identity was taken from the facts themselves (form class and the filing's own balance-sheet date) and every candidate rule was run against real payloads before it was debated: 14 filers showed the quarter tag is wrong too, sized the repair (most rows carry a cover-page period end) and produced the counter-example (a 10-KT year-end change) that broke the first label rule.
- **Evidence**: `docs/roadmap/features/348-fix-edgar-historical-fundamentals/recon.md` § Data findings; `debate.md` D-1, D-2, D-10, O-3; `services/xstockstrat-marketdata/internal/edgar/edgar_client.go:370`, `:424-436`.
- **Rule it implies**: Before keying stored rows on a vendor field, check on real payloads whether the field describes the record or its container; prototype an identity or label rule on real data outside the repo and put the measurements in recon before the debate starts.

### 2026-11-16 — fix-row-menu-stays-open — reuse
- **Pattern**: Every confirm-gated row action goes through `RowActionsMenu`, which now closes its menu on select and returns focus to the row's trigger (or to the page's main region when the trigger is gone); the orders and strategies tables adopted it instead of keeping their own menu-plus-dialog copies. This supersedes consequence (b) of the 2026-09-05 ui-resume-halted-account entry — no `Escape` reset is needed before re-opening a row menu after a confirm; consequence (a) (scope dialog-text assertions to the `alertdialog`) still holds. Confirm-flow specs share `e2e/helpers/rowMenu.ts`: a "settled" check (no menu, no dialog, page not blocked, nothing hidden from assistive technology) and a marker that proves focus is on the same trigger node.
- **Evidence**: `services/xstockstrat-ui/src/components/shared/RowActionsMenu.tsx`; `services/xstockstrat-ui/e2e/helpers/rowMenu.ts`; `services/xstockstrat-ui/e2e/trader/orders.spec.ts` and `e2e/trader/account-resume.spec.ts` (feature-350 blocks).
- **Rule it implies**: Reuse `RowActionsMenu` for a confirm-gated row action and `e2e/helpers/rowMenu.ts` for its tests; count menus with a CSS role locator, because an open dialog hides the menu from role queries.

### 2026-11-16 — fix-listpositions-nextpagetoken-skips — design
- **Pattern**: When a keyset token replaces a single bound string arg, bind ONE typed array (`$c::text[]`, empty non-nil on page 1) in the same slot: one SQL shape and every pgxmock pin keeps its arg count, instead of adding args that ripple through ~40 pins. A typed bind that behaves differently under `QueryExecModeExec` (PgBouncer) must be run in a dbtest subtest with that exec mode, since the production pool never goes through the dbtest pool.
- **Evidence**: `docs/roadmap/features/353-fix-listpositions-nextpagetoken-skips/debate.md` D-7, D-8, O-1, O-7; `services/xstockstrat-portfolio/internal/repository/pool.go:29-32`.
- **Rule it implies**: Before changing a query's arg shape, count pins per query (the `FROM portfolio.positions` regex matches several queries); prefer a same-slot same-count bind; require an Exec-mode dbtest for any new typed bind (fails.md:1977-2001).

### 2026-11-16 — ensure-signals-watchlist-on-read — design
- **Pattern**: To guarantee a per-user system row on a read RPC without taxing the steady state, list first, then ensure only when the loaded first page lacks the row, then re-list once — and skip the re-list when the ensured id provably sorts after the last returned id (compare ids, never the token, so a later token fix cannot break it). Reuse the existing race-safe ensure (a partial unique index as the `ON CONFLICT` target); fail open with a WARN that carries the original error and is silent on a cancelled context. Where a landing order depends on another session's fix, make the gate a numbered, verified build step that fails if the fix is absent (checking the code, the real-backend test and the defect status), and word the merge-order row "merge order only — need not be launched".
- **Evidence**: `docs/roadmap/features/351-ensure-signals-watchlist-on-read/debate.md` D-1, D-2, D-3, D-10, D-11; `services/xstockstrat-portfolio/internal/service/portfolio_service.go:2246-2265,2206-2216,568-581`.
- **Rule it implies**: A cheap check on data you already loaded beats a new store method or an unconditional write on a polled read path; and a landing gate is only a gate if a numbered step can fail on it (fails.md 2026-07 landing-gate entry), never a note written already marked resolved.

### 2026-11-17 — delisted-symbol-handling — design
- **Pattern**: When one service derives state from another service's data, give the state exactly one decider. The debate stalled for two rounds on ordering columns, wall-clock assumptions and deadlock handling while portfolio's sync and marketdata's asset-load hook both wrote the per-symbol profile; it converged once the hook became the only writer and the sync was reduced to handing over an input (the watchlist symbol union, persisted) and reading results. The same shape kept the removal in the owning service's existing never-waiting deleter and made alert delivery a claim, a lease and an acknowledgement.
- **Evidence**: `docs/roadmap/features/352-delisted-symbol-handling/debate.md` D-19, D-20, D-21, D-22, D-25, O-9, O-24, O-44; `services/xstockstrat-portfolio/internal/repository/signal_expiry_repo.go:61-146`; `services/xstockstrat-marketdata/internal/service/asset_servability.go:135`.
- **Rule it implies**: Before designing cross-service derived state, name the single decider and make every other party supply inputs or read outputs; if two code paths write the same state rows, redesign before adding ordering columns. A new background deleter beside an existing one copies its lock order and SKIP LOCKED shape exactly.

### 2026-11-17 — mediated-source-extraction-instructions — design
- **Pattern**: Prose that an LLM agent will execute (seeded extraction instructions, a default instruction text) was treated as a contract and checked three ways before approval: against a live read-only fetch of what the tool really returns (`extract_website_content` returns the whole body — `scrape_selector` is never applied; the SEC feeds carry no ticker and no buy/sell), against the write path's dedup rule (one slot per user/source/symbol/direction, re-won when `conviction` or `valid_until` differs, `valid_from` ignored), and against truncation of a rolling feed. Each check changed the text; none was visible from the repo's docs.
- **Evidence**: `docs/roadmap/features/355-mediated-source-extraction-instructions/debate.md` (D-21, D-22, D-25, D-27; O-15, O-25..O-27, O-37, O-43); `services/xstockstrat-ingest/app/handlers/servicer.py` dedup claim; `services/xstockstrat-agent/app/tools.py` `_fetch_url`.
- **Rule it implies**: Before shipping instructions for an agent, fetch the real input once and trace every value the downstream write compares; make each compared value a fixed choice or a function of the content, never of the run.

### 2026-11-17 — delisted-symbol-handling — execute
- **Pattern**: After the contract steps (proto + codegen, shared package move) landed, the remaining 28 steps ran as six chains in isolated git worktrees — one per service — each committing one commit per step; the orchestrator cherry-picked them onto the feature branch, did all spec/context bookkeeping itself, and re-ran every service's gate on the integrated tree. No cherry-pick conflicted.
- **Evidence**: `docs/roadmap/features/352-delisted-symbol-handling/implementation-spec.md` § Step Dependencies and § Deviation Log ("parallel chains"); `context.md` "feature end".
- **Why it worked**: The spec's § Step Dependencies stated which steps need only the contract steps, each chain's `**Files**` were disjoint by service, and workers were forbidden to touch the spec, context and ledger files — the only files every step shares.

### 2026-11-18 — ui-env-themed-bundles — design
- **Pattern**: For a per-variant build guard, make the check symmetric over every variant and run it in the build that always runs. Any non-token colour equal to a theme-specific token of either theme fails the always-run staging build, so the production-only failure surface is caught at PR time without widening path filters.
- **Evidence**: `docs/roadmap/features/307-ui-env-themed-bundles/context.md` (round 6 F3, round 7 item 4); design.md §1 B "Theme-independence" (pruned; see Archive Synthesis).
- **Rule it implies**: A guard that protects a non-default build variant must also fail the default, always-run build; otherwise PRs outside the narrow filter merge and break the variant's deploy.

### 2026-11-18 — ui-env-themed-bundles — design
- **Pattern**: Classify CSS declarations by property name, not value, because minifiers rewrite values but never names; re-verify a build guard against artifacts extracted from the final image, not the build log, because cache hits skip the build step.
- **Evidence**: design.md Rejected Alternatives R6/R8 (pruned); `ui-prod-image-build` job (context.md Steps 6+7 V3).
- **Rule it implies**: Assert on the shipped artifact, never on a log line a cache hit can skip.

### 2026-11-18 — ui-env-themed-bundles — ordering
- **Pattern**: When impl-spec review keeps finding the same defect classes (self-matching scans, cwd ambiguity, unbounded server loops, host vs container e2e), fix them once in a shared "Verification conventions" block every step inherits. Review converged (iteration 4: 14 warnings → iteration 9: 0).
- **Evidence**: context.md impl-review iterations 4–9 (pruned; see Archive Synthesis).
- **Rule it implies**: On the second occurrence of a verification-defect class, add a spec-wide convention instead of patching per step.

### 2026-11-18 — ui-env-themed-bundles — ordering
- **Pattern**: When a new artifact is required by downstream guards, sequence the producer step before every guard that requires it (here the image label at Step 6 before the deploy-path guards at Steps 15–18), so no intermediate commit is deployable-but-rejected.
- **Evidence**: implementation-spec.md step order (pruned; see Archive Synthesis).
- **Rule it implies**: Order steps so a guard never lands before the thing it requires exists.

### 2026-11-18 — homelab-otel-host-provider — design
- **Pattern**: When a deterministic instance id is shared across environments (homelab staging and prod both `homelab-<svc>`), add the environment label to the join keys (`on (job, instance, deployment_environment)`), not only to the selector, so the join cannot leak across environments if a reader drops a matcher; aggregation wraps the whole join, never the left operand.
- **Evidence**: `docs/roadmap/features/332-homelab-otel-host-provider/context.md` (debate O-29, P-3, D-14, D-20 — pruned; see Archive Synthesis).
- **Rule it implies**: A join key must include every label the right-hand id is not unique across.

### 2026-11-18 — homelab-otel-host-provider — ordering
- **Pattern**: A feature editing `scripts/*.sh` collided at merge-train with a concurrent bash→Python port (#1516) that deleted those files. Recovery: accept the deletion, hand-port the logic into the `.py` file, run the new cases RED against main-dev's ported guard before GREEN.
- **Evidence**: context.md § sdd-execute merge train 2026-11-11.
- **Rule it implies**: While a script-tooling port is in flight, overlap scans should WARN-list the files being ported for any feature that edits them.

### 2026-11-18 — webhook-fanout-callback — ordering
- **Pattern**: When a config seed must land before its readers across separate units (reader-first fails `read-unseeded`; a unit is capped at four steps), add one temporary `seeded-unread` baseline entry per key (owner = this feature) and delete each in the commit that adds that key's reader. The checker's `STALE` rule enforces the removals and the final tree carries none.
- **Evidence**: 334 implementation-spec Deviation Log "Step 3" (pruned); context.md Step 5 (STALE observed with an entry left in), Steps 9 and 16.
- **Rule it implies**: Bridge a seed-before-reader gap with self-expiring baseline entries, never by reordering into `read-unseeded`. Complements insights.md:4512.

### 2026-11-18 — webhook-fanout-callback — reuse
- **Pattern**: For a trigger-time guarantee that depends on another service's policy, add a `validate_only` mode to the same RPC instead of a second RPC or second parser; fail closed (`UNAVAILABLE` with a fixed "no job was created" detail), allow-list that exact detail in the agent so it is not reported as "outcome unknown", and pin the string with a test against the backend source.
- **Evidence**: debate D-1, D-2, R-1..R-3, O-5 (pruned); `services/xstockstrat-ingest/app/handlers/servicer.py` `CALLBACK_URL_UNVALIDATED_DETAIL`; `services/xstockstrat-agent/app/tools.py` `_BACKFILL_UNAVAILABLE_PASS`.
- **Rule it implies**: A synchronous cross-service precondition reuses the enforcing RPC in validate mode, and its fail-closed detail is allow-listed and source-pinned in every consumer.

### 2026-11-18 — seed-curated-templates — ordering
- **Pattern**: When a pre-merge gate depends on an external input (here the operator's staging export), commit the gate's test red with a recorded deviation so CI blocks the merge mechanically instead of relying on a note someone must remember.
- **Evidence**: implementation-spec.md Deviation Log "Step 23 committed with its parity test failing by design" (pruned); context.md 2026-11-13.
- **Rule it implies**: An externally gated check should be a failing CI test, not a checklist item.

### 2026-11-18 — seed-curated-templates — design
- **Pattern**: A migration down may delete only rows it can prove it wrote. When a seeded row is indistinguishable from user-created state, make the down a commented no-op; evolve the catalog by version-guarded `UPDATE`/`retired_at`, never `DELETE`.
- **Evidence**: debate D-19, D-35, R-7 (pruned).
- **Rule it implies**: Seeded user-state rows are never reversed by down; catalog evolution happens by forward migration only.

### 2026-11-18 — python-otel-instance-id — design
- **Pattern**: Weigh a per-instance discriminator (container-id or random suffix) against measured replica reality before adopting it. Live `target_info` showed one instance per job per provider, so the suffix bought nothing; its cost was a 12-runtime change, a new series per container recreate, churn on non-hex hosts and superseding a launched feature's exact-id rules. Trace/span ids are no substitute (request-scoped; metric series carry none).
- **Evidence**: `docs/roadmap/features/336-python-otel-instance-id/context.md` sessions 2026-11-12 "operator revision" and "suffix dropped" (pruned; see Archive Synthesis).
- **Rule it implies**: Do not add a per-process telemetry discriminator until a service actually runs more than one replica per stack; record the deferred design as a ready follow-on.
### 2026-11-18 — notify-commsgun-channel — design
- **Pattern**: Keep a dependency's "never resolved" state distinct from its "resolved: not configured" state (a three-valued secret: `key` / `absent` / `unknown`). A transient boot-time `GetSecret` error mapped to "not configured" would make a background worker reroute every pending outbox row to the fallback provider after one config outage at restart. Treat `unknown` as not-ready for new dispatch but have the worker hold, and raise a separate stalled-key incident only after two consecutive failed resolves.
- **Evidence**: `services/xstockstrat-notify/src/services/commsgunSecret.ts`; `services/xstockstrat-notify/src/fanout/emailProvider.ts` (`workerRoute`); `docs/roadmap/features/338-notify-commsgun-channel/debate.md` O-11, R-5, D-11, D-41 (pruned; see Archive Synthesis).
- **Rule it implies**: When a background drain can reroute work based on a config/secret read, the read must be able to say "I don't know"; collapsing unknown into absent turns a transient error into a mass fallback.

### 2026-11-18 — notify-commsgun-channel — design
- **Pattern**: Split guarantees by side effect when a fallback has no idempotency key: decide the outcome with one guarded `UPDATE … WHERE state='pending'` and run side effects only when `rowCount = 1` (email stays at-most-once, no send-then-update), but derive alerts from table state (an `escalated_at` stamp plus a partial index whose predicate is exactly "requires an alert and has none") so alerts are at-least-once and survive a crash between the UPDATE and the alert. Order per terminal kind (undelivered: alert then send; rerouted: send then a sweep-raised aggregated alert) and stamp only after the alert persisted.
- **Evidence**: `services/xstockstrat-notify/migrations/005_email_outbox.up.sql`; `services/xstockstrat-notify/src/fanout/commsgunWorker.ts`; `docs/roadmap/features/338-notify-commsgun-channel/debate.md` D-5, D-15→D-39, D-28, D-35, D-43, R-4 (pruned).
- **Rule it implies**: Never send-then-update for a non-idempotent external call; make the alert a function of durable state, not of an in-memory counter.

### 2026-11-18 — notify-commsgun-channel — design
- **Pattern**: For any provider-selection state machine (mode × configuration × secret state), enumerate the table of "what happens to rows already pending" for every transition (mode switch, config loss, key unknown/absent, SendGrid disabled) before approving. Four of this feature's five debate rounds were spent on silent-loss cases the spec left undefined (pinned mode unconfigured, deliberate switch with SendGrid off, drain alerts that can never repeat, stalled key); each needed an operator decision recorded as a gate steer.
- **Evidence**: `docs/roadmap/features/338-notify-commsgun-channel/debate.md` O-2, O-3, O-13, O-19, O-22, P-1, P-2; context.md round 1-4 gate steers (pruned; see Archive Synthesis).
- **Rule it implies**: Related to `fails.md:1615-1618` (feature 140, silent fallback must escalate when sustained), which this applies to a multi-mode provider; put the pending-rows-per-transition table and the "who is alerted, how often, and can the repeat ever fire" column into the first design proposal, and ask the operator for each undefined cell instead of guessing (P-03).

### 2026-11-18 — notify-commsgun-channel — reuse
- **Pattern**: A scripted-pool unit test cannot prove a worker's SQL satisfies the table's CHECK constraints, so ship a `scripts/migration-assertions/<feature>.sql` of `PREPARE` copies of the worker's statements with explicit CHECK-violation cases, run by the existing `migration-rerun` job, and prove the assertions are live by dropping one CHECK locally and seeing the file fail.
- **Evidence**: `scripts/migration-assertions/notify-commsgun-channel.sql`; 338 context.md Step 20 (first run found a column-named PL/pgSQL variable defect); precedent `scripts/migration-assertions/webhook-fanout-callback.sql`.
- **Rule it implies**: Refines `fails.md:4086-4089` (feature 334, which routes DB-statement proof to a migration-assertions file); new here: prove the assertions are live by dropping a CHECK, and the PREPARE copies can drift. Any feature adding a table with CHECKs and a worker gets a SQL assertion file; pin the statement text on the source side too, because the PREPARE copies can drift.

### 2026-11-18 — fix-symbol-page-alerts-ui — design
- **Pattern**: Before widening a UI fix to a global stylesheet import, compile the stylesheet and diff the resulting rule set against the current one to enumerate every other variant, utility and keyframe it changes, then show that list to the operator. Here a PostCSS compile showed `@import 'shadcn/tailwind.css'` rewrote six more variants in use and visibly changed about ten components, which turned a "one switch" fix into an operator-sanctioned scope expansion (FR-11, `@AC-11`, `@AC-12`) with a compiled-CSS Vitest guard as proof where no browser run exists.
- **Evidence**: 339 context.md session "re-spec of Steps 9-10" (2026-11-15; pruned, see Archive Synthesis); `services/xstockstrat-ui/src/components/ui/checkedVariants.test.ts`; `services/xstockstrat-ui/src/app/globals.css:3`.
- **Rule it implies**: A change to `globals.css` or any shared design-token/variant file is sized by a compiled-output diff and a repo-wide grep of every affected variant, not by reading the one component that revealed the problem; the diff goes to the operator before the scope decision.

### 2026-11-18 — fix-fundamentals-roe-unit — design
- **Pattern**: Anchor every instant fact in an EDGAR period to a balance-sheet-native date (max `end` across all units of the equity, assets and liabilities tags, excluding `dei`/share counts), select per unit at that one date with equality, keep flows only at the same date when an anchor exists, and yield nil (never a first-seen fallback) on a miss. A flow-derived anchor was rejected because it is zero for instant-only buckets and breaks on 52/53-week offsets; this is the instant-fact counterpart of the flow-keying rule.
- **Evidence**: `docs/roadmap/features/340-fix-fundamentals-roe-unit/design.md` Step 1 and R-2/R-3/R-6 (pruned; see Archive Synthesis); `services/xstockstrat-marketdata/docs/fundamentals.md` own-period paragraph; root cause LYFT 3.6634 = 2,809,866,000 / 767,016,000 (2024-12-31 comparative) vs 2,980,873,000.
- **Rule it implies**: Any EDGAR derivation that divides two facts must pick both at one balance-sheet instant; add a comparative-column trap test with a real-filing fixture for instants as well as flows.

### 2026-11-18 — fix-fundamentals-roe-unit — ordering
- **Pattern**: Repairing stored rows by a version-bump re-derive that overwrites in place needs, before the build reaches a lane: a pre-export keyed on the table's PK with a per-key completeness gate, a freeze of the only writer's enable flag (here `marketdata.fundamentals.history.enabled=false`, because any backfill call re-derives stale rows after the bump and a `main-dev` push deploys both stagings), then per-lane enablement, a canary, a small ramp chunk, and a per-chunk check that the symbols at the new version are a subset of the symbols already processed (new-version symbols ⊆ processed symbols; only that direction detects a foreign writer). The audit's independent invariants surfaced a separate pre-existing defect (period_end after filed_date) that the repair itself would not have revealed.
- **Evidence**: `docs/roadmap/features/340-fix-fundamentals-roe-unit/audit-lane-a-homelab.md` (362 symbols, v2, Q-v1 0 rows, the set of version-2 symbols equalled the processed set after every chunk); `context.md` sessions 2026-11-16 Step 10 dry run/freeze/pre-exports; debate D-19, D-29, D-32, D-36 (pruned).
- **Rule it implies**: Plan the freeze and the pre-export as the first steps of any in-place re-derive, record the pre-freeze flag value, and take the pre-export after the freeze; one taken minutes before it leaves a gap that only the post-deploy Q-pre re-run can reveal.

### 2026-11-18 — fix-fundamentals-roe-unit — design
- **Pattern**: Operator SQL written in design but never executed was reviewed adversarially and then dry-run read-only on one lane before any freeze. The mediator's corrections (O-38) were: server-side `COPY ... TO STDOUT` instead of `\copy` with a psql variable (psql does no variable interpolation inside `\copy`; this rested on documented behaviour and was never run), `LEFT JOIN` in Q-ttm so symbols with no quarters report as skipped, `-v syms` inside the ssh command string, the SOPS-read password on the fallback, plus `count(t.symbol)` for nil quarters and an `s=0` skip; all four queries then exited 0 on first execution.
- **Evidence**: debate R-20, O-38, D-34 (pruned); `context.md` 2026-11-16 "dry run and freeze" session (`q-pre/q-export-full/q-export-chunk/q-ttm exit=0`; the dry run passed with no design.md text fix).
- **Rule it implies**: Mark unexecuted SQL as unexecuted in the design, make the first execution a read-only dry run before any irreversible step, and prefer server-side `COPY ... TO STDOUT` over `\copy` when the filter is a psql variable.

### 2026-11-18 — fix-indicator-pane-warmup — design
- **Pattern**: When the operator wants a different value per deployment, first check what actually distinguishes the deployments before choosing the axis. Here DigitalOcean (shared managed DB) and the homelab (own DB) both run `APPLICATION_ENV` staging, so environment scoping, an env var and `HOST_PROVIDER` branching all failed (the first cannot tell them apart; the others put a per-deployment value in source). The design seeded one global key at the safe default (200), bounded the write at the operator-signed ceiling (1000), computed the resource inequality per deployment instead of shrinking the value everywhere, and made the raise a manual `set_config` runbook launch step.
- **Evidence**: `docs/roadmap/features/341-fix-indicator-pane-warmup/context.md` operator rulings rounds 3-5 and "Settled design" (D-18, R-12, R-13, R-14, R-16, pruned; see Archive Synthesis); `services/xstockstrat-config/src/grpc/configServiceImpl.ts` `SCALAR_BOUNDS_REGISTRY` entry `ui.chart.indicator_history_bars`.
- **Rule it implies**: A fix delivered by a per-deployment config raise does not reach that deployment on deploy; record the launch as a tracked operator checkpoint (the feature is not effective there until it runs), and cap the write bound at the signed-off ceiling because the bound cannot tell deployments apart.

### 2026-11-18 — chart-series-palette — design
- **Pattern**: When an acceptance threshold depends on a numeric property of a hand-picked data set (colour-distance and contrast floors on a 12-colour palette), put a re-runnable feasibility gate between the verified maths helper and the data commit. One verbatim command embeds the candidates, prints every minimum against its floor plus a collision check against the existing build guard, prints a hard pass/fail, and records the exact bytes; failure escalates to the operator with no per-theme fallback and no lowered floor, and only a reorder of the same values is allowed. The 49-test reference suite for the helper gates the gate, so the numbers mean something. It passed first time and showed the binding constraint was contrast (smallest ratio 3.34 vs 3.0), not the colour-blind floors (2x headroom).
- **Evidence**: feature 342 sessions 2026-11-15 sdd-design D-23 (round 4), D-29 and O-25 (round 5) and sdd-execute Step 3 (2026-11-16), pruned; see Archive Synthesis.
- **Rule it implies**: Gate data-dependent acceptance floors with a recorded, re-runnable pass/fail command before any value is committed, include every downstream build guard the data must also pass (here `nonSharedTokens` collisions) in that command, and state the escalation path for failure at design time.
### 2026-11-18 — backtest-inline-backfill — design
- **Pattern**: When a concurrency raise is justified by a lock or capacity invariant, state it with the target environment's own parameter values and bound it by the tightest code-enforced limiter and the largest single statement class, not by the feature's own cap. Here the first proofs used the DigitalOcean lock figure for a homelab target and the self-serve span's L = 248 for every scanner class; the settled bound was `marketdata connections (pool 2) x replicas x L_stmt_max (analysis fetch 348, uncapped admin scan 1,000) x databases` against `max_locks_per_transaction x (max_connections + max_prepared_transactions)`, with PgBouncer pool size kept as backstop only.
- **Evidence**: `git show f6ce9e7c:docs/roadmap/features/343-backtest-inline-backfill/debate.md` O-19 (rounds 3-5), D-23, R-14; `docs/runbooks/config-rollout.md` § "Homelab: self-serve backfill capacity (feature 343)" step 3.
- **Rule it implies**: A capacity or lock-budget argument names the environment's actual values, bounds concurrency by whatever code pins the connection count (pool cap, forbidden `DB_POOL_MAX`, replica count) and takes the per-statement worst case from the biggest query class including uncapped admin paths; list the assumptions that would silently invalidate the bound next to the inequality.
### 2026-11-18 — backtest-inline-backfill — reuse
- **Pattern**: An authorization envelope with N conditions should deny with the first failed condition as a fixed token (`self-serve backfill denied: <token>`), because one generic denial message misreported seven of eight conditions, and the token set should be pinned by one checked-in JSON fixture loaded by every language's test (ingest conftest, UI vitest, agent parity) instead of two independently pinned literal sets. The fixture crosses service trees, so each consuming CI job's path filter gets the fixture path (existing rule at insights.md:4064 applies; here the agent filter was missed until /sdd-review impl-spec).
- **Evidence**: `git show f6ce9e7c:docs/roadmap/features/343-backtest-inline-backfill/debate.md` D-18, D-25, R-10, R-13, O-23, O-27; `services/xstockstrat-ingest/tests/fixtures/self_serve_denial.json`; `.github/workflows/ci.yml` UI and agent filters.
- **Rule it implies**: For a string-token wire contract with more than one consumer, define the tuple and formatter once at the producer, pin it with a single shared test fixture rather than per-consumer literals, show unknown tokens as one generic sentence in the UI, and add the fixture path to every consuming job's CI filter in the same step; note that no repo check reads those filter entries (they were verified by one-off greps), so a moved or renamed fixture silently drops out of them.

### 2026-11-18 — alert-detail-page — design
- **Pattern**: A race test for a delayed first response must be seeded so the stale answer differs from the not-yet-loaded state. The specced case seeded one unread alert and asserted "no badge" after the mark; "no badge" also holds before any `ListAlerts` has answered, so it could not fail. Seeding two unread alerts and asserting badge `1` (the stale answer shows `2`) made it fail for the reason it exists, and it exposed the in-flight-fetch defect in `invalidateQueries`.
- **Evidence**: 344 implementation-spec Deviation Log "Step 20" items (2) and (4); context.md Step 20 TDD line (`Expected: "1"` / `Received: "2"`) (pruned; see Archive Synthesis).
- **Rule it implies**: Before accepting a race or delayed-response e2e, check that its assertion value differs between the stale state and the empty/not-yet-loaded state; an assertion the empty state already satisfies proves nothing. Related to, but not the same as, the vacuous-green family at fails.md:2419 (focus checked on a remounted page).

### 2026-11-18 — alert-detail-page — design
- **Pattern**: When a feature adds an element to a shared header, put a width check at the narrow breakpoints in the design and measure the unmodified tree at the same widths first. At 640px the pages scrolled 43px with no bell and 83px with it, so the Primary nav row, not the new bell, did not fit; the fix (icon-only nav labels between 640px and 768px) became an explicit operator-approved scope expansion on the shared header rather than a workaround inside the bell.
- **Evidence**: 344 context.md Step 18 session (red logs v-1 pre-Step-17, v-2 with bell, operator "Fix the header now (Recommended)") and implementation-spec Deviation Log "Step 18" (pruned; see Archive Synthesis); `services/xstockstrat-ui/src/components/shared/PlatformHeader.tsx`.
- **Rule it implies**: Baseline-measure a layout check on the pre-change tree before attributing an overflow to the new element; an overflow already present there belongs to the shared surface and needs an operator scope decision, not a fix hidden in the feature's own component.

### 2026-11-18 — alpaca-adaptive-rate-limit — design
- **Pattern**: A client that takes an injected clock must build every context timeout from durations measured on that seam (`WithTimeout(ctx, end.Sub(start))`), never from a seam timestamp (`WithDeadline(fakeNow+X)`): the `context` package reads the real clock, so a frozen or far-past fake time makes the context expire immediately or never. The 90 s no-deadline bound must itself be checked against the seam so a fake clock can reach it.
- **Evidence**: `docs/roadmap/features/347-alpaca-adaptive-rate-limit/debate.md` D-22, D-30, O-42 (pruned; see Archive Synthesis); `services/xstockstrat-trading/internal/broker/alpaca.go:115,127` (`WithTimeout` from `end.Sub(...)`).
- **Rule it implies**: In a fake-clock client design, state "contexts from durations, not timestamps" next to the seam definition, and add a test that runs under a fake time far from the real clock.

### 2026-11-18 — alpaca-adaptive-rate-limit — reuse
- **Pattern**: To share a pure package between separately built Go modules (`GOWORK=off`), copy it byte-identical and register one `check-watcher-copies` group for the source and a second for its test; the test must be an in-package test (`package alpacapace`), because an external `_test` package imports a per-module path and the two copies could no longer be byte-identical. Add the jscpd ignore and a named exemption in `dry-guard-rail.md` in the same change. A shared module was rejected: `replace` directives plus Docker build-context changes in two services.
- **Evidence**: `scripts/check-watcher-copies.py` groups `go-alpacapace`, `go-alpacapace-test`; `services/xstockstrat-marketdata/internal/alpacapace/pace_test.go:1`; `docs/patterns/dry-guard-rail.md:100-106`; debate.md R-1, D-1.
- **Rule it implies**: Choose per-module byte-identical copies with a CI hash group over a new shared module, and write the copy's tests in-package from the start.

### 2026-11-18 — alpaca-adaptive-rate-limit — ordering
- **Pattern**: Reader-first ordering for a new config kill switch (reader in Steps 3 and 7, seed in Step 11) passed CI when each reader step added one temporary `read-unseeded` entry to `scripts/config-wiring.json` and Step 11 removed it; `check-config-wiring --final` stayed at exit 0 at every step and the final tree carried none (precedent 341). Feature 347 had no seed-first constraint, but it shows that the premise of insights.md:4681 ("reader-first fails `read-unseeded`") no longer holds once a temporary baseline entry is added for the reader.
- **Evidence**: `docs/roadmap/features/347-alpaca-adaptive-rate-limit/context.md` Steps 3, 7, 11 and implementation-spec spec-time decision 11 (pruned; see Archive Synthesis); `scripts/config-wiring.json` entries kind `read-unseeded`.
- **Rule it implies**: Qualifies insights.md:4681-4683 (premise at :4681, quoted Rule at :4683 "never by reordering into `read-unseeded`"): that warning covers a seed that must land before its readers; where a reader lands first, a self-expiring `read-unseeded` baseline entry per reader (removed by the seed step, enforced by `STALE`) keeps `--final` green, so choose the order by which unit can land first and delete each entry in the commit that closes the gap.

### 2026-11-18 — fix-edgar-historical-fundamentals — design
- **Pattern**: A no-write audit that must predict a destructive repair has to run the same planner code with the same parameters the repair will use, including its range. The audit first planned over an open range while the repair ran from the lane's minimum `period_end`; for a symbol whose stored rows were all correct, the open-range audit planned older SEC periods as inserts (the repair's insert rule only reaches inside its range), so the post-repair "plans nothing" verdict failed although the repair did what it was asked. Found while writing the verdict test and fixed with `-from`/`-to` flags, not with a looser verdict.
- **Evidence**: `docs/roadmap/features/348-fix-edgar-historical-fundamentals/implementation-spec.md` Deviation Log, Step 10 (pruned; see Archive Synthesis); `services/xstockstrat-marketdata/internal/fundaudit/audit.go`; `docs/runbooks/historical-backfill.md` § repair after the version-3 deploy.
- **Rule it implies**: When a repair has a write-scope parameter (range, type filter), the audit's pass condition must take the same parameter; test it with a fixture where the stored set is already correct but the source's history is longer than the repair's scope.

### 2026-11-18 — fix-edgar-historical-fundamentals — design
- **Pattern**: After a test is green, mutate the new code and re-run: a mutation that survives names a test that asserts too little. Three survived or were masked here: a pgxmock negative case that asserted only "an error" (pgxmock's own "unexpected Exec" error satisfied it, so loosening the one-row delete rule still passed; the case now asserts the error text `removed N rows, want 1`, which also proves no insert ran), an audit test that passed with the left-out list dropped from the planner call until it gained a stored row matching a left-out period, and a service fake that overwrote a whole stored row where the SQL updates five columns.
- **Evidence**: `docs/roadmap/features/348-fix-edgar-historical-fundamentals/context.md` Steps 4, 6, 7, 8, 10 (pruned; see Archive Synthesis); `services/xstockstrat-marketdata/internal/repository/marketdata_repo_test.go` `TestReplaceHistoricalFundamentals_feature348`.
- **Rule it implies**: For a transactional write with guards, give each negative-path mock case an assertion on the specific error and run one mutation per guard; a fake repository must change exactly the columns the real statement changes.
### 2026-11-18 — ensure-signals-watchlist-on-read — design
- **Pattern**: When a code path's correctness rests on "Go string order equals the database's sort order" (here a uuid compared as text to skip a re-list), prove it with a real-backend test that seeds explicit ids on both sides of the range in non-ascending insertion order, and make the unit fake's ids the same shape as production's. Random `gen_random_uuid()` seeds pass an ordering regression about 1 time in 4, and the fake's `wl-<n>` ids sort after every hex uuid, so the fake could not exercise both branches of the skip until it got an `ensureID` hook with uuid-shaped ids.
- **Evidence**: `docs/roadmap/features/351-ensure-signals-watchlist-on-read/debate.md` O-10, O-23, D-9(b), D-12(a) (pruned; see Archive Synthesis); `services/xstockstrat-portfolio/internal/repository/watchlist_ensure_dbtest_test.go` (`TestListByUser_OrdersByWatchlistIDAfterEnsure`).
- **Rule it implies**: A test that vouches for a sort or compare assumption must fail deterministically on the regression it guards (fixed non-ascending ids on both sides), and a fake store must reproduce the key shape the assumption depends on.

### 2026-11-18 — ensure-signals-watchlist-on-read — reuse
- **Pattern**: A landing-gate step that tells the executor to drop a duplicate helper named after the gated fix can miss the duplicate: the one that mattered came from a different sibling (353's `testPool(t, opts ...)` options) that merged alongside the gated fix (354's `seedNamedWatchlist`, which could not replace 351's explicit-id INSERT). Running the dry-reviewer over the whole merged `origin/main-dev` diff at the gate found it; 351's `testPoolWithLockTimeout` was replaced by a `testPool` option and the helper file ended byte-identical to main-dev.
- **Evidence**: `docs/roadmap/features/351-ensure-signals-watchlist-on-read/implementation-spec.md` § Deviation Log "Step 5 — the equivalent helper came from 353"; context.md Step 5 (pruned; see Archive Synthesis); `services/xstockstrat-portfolio/internal/repository/watchlist_ensure_dbtest_test.go`.
- **Rule it implies**: At a landing gate, scope the duplicate-helper review to everything that merged since the step's helpers were written (not only the feature the gate waits on), and keep test-pool and seeding helpers option-based so a later caller overrides a default (`lock_timeout`) instead of forking the helper.

### 2026-11-18 — delisted-symbol-handling — design
- **Pattern**: To get a local RED for a repository method that opens its own transaction from a pool, split the statements into a function that takes the transaction (`removeDelistedInTx(ctx, tx pgx.Tx, …)`) and drive it through pgxmock's `ExpectBegin`. The first spec had no real RED for the removal because `WatchlistRepo` transactions use `r.pool.Begin`, which pgxmock cannot substitute; the earlier workaround (assert only the list query's bound symbols) proved nothing about the delete statements.
- **Evidence**: `services/xstockstrat-portfolio/internal/repository/delisted_removal_repo.go:93`; `services/xstockstrat-portfolio/internal/repository/delisted_removal_repo_test.go:36`; feature 352 context.md impl-spec review rounds 1–2 (pruned; see Archive Synthesis, Scars).
- **Rule it implies**: When a step writes a new transactional repository method, shape it as an outer `Begin`/`Commit` wrapper plus an inner tx-taking function in the first spec, so each statement can be asserted RED locally rather than only in the CI real-database job.

### 2026-11-18 — fix-listpositions-nextpagetoken-skips — design
- **Pattern**: Choose the malformed-page-token policy from what the paging consumer does with a restarted traversal, not from the nearest cursor precedent. Marketdata's cursor resumes page 1 on a bad token; for positions that would make a summing drain (`_drain_held_symbols` adds `abs(market_value)` per symbol) double-count silently, so the token is rejected before any query and mapped to `InvalidArgument`, and legacy bare-symbol tokens get no fallback.
- **Evidence**: `services/xstockstrat-portfolio/internal/repository/portfolio_repo.go:213-228`; `services/xstockstrat-portfolio/internal/handler/portfolio_handler.go` (`classifyListPositionsError`); fails.md:3309-3312; `docs/roadmap/features/353-fix-listpositions-nextpagetoken-skips/debate.md` D-4, R-3, R-5 (pruned; see Archive Synthesis).
- **Rule it implies**: When copying a keyset-cursor pattern, re-decide the bad-token behaviour per consumer: reject when any consumer accumulates across pages, resume only when every consumer is idempotent, and record the departure in the code comment above the decoder.
### 2026-11-18 — fix-listwatchlists-page-token — design
- **Pattern**: When a cursor off-by-one is fixed by repointing the token at the last returned row and the token FORMAT is unchanged (bare unique-PK value, strict `>`), the mixed-fleet window is asymmetric and benign: an old token sent to a new server skips one row once (the pre-fix loss), a new token sent to an old server resumes correctly. That justified no shim, no version-tagged token and no legacy-token rejection; those are warranted only when the key itself changes (sibling 353's composite cursor). The dev smoke must be run only after the rollout completes and with `limit` below the list count, or it cannot discriminate.
- **Evidence**: `docs/roadmap/features/354-fix-listwatchlists-page-token/debate.md` D-7, D-19 (pruned; `git show d0eea65f:…`); smoke recorded at `git show f0ec13f9`; contrast `docs/roadmap/features/353-fix-listpositions-nextpagetoken-skips/context.md` Archive Synthesis, Why (R-3 / D-4 legacy-token rejection; composite cursor), and `git show d0eea65f:docs/roadmap/features/353-fix-listpositions-nextpagetoken-skips/debate.md`.
- **Rule it implies**: For a token-semantics fix, decide the mixed-fleet shim by whether the token's format or key changes, state the old->new / new->old asymmetry in the design, and schedule the post-rollout smoke with a page size below the row count.

### 2026-11-18 — fix-listwatchlists-page-token — design
- **Pattern**: Keyset-pagination requirements need qualified guarantees. "Every row exactly once" is false for rows created mid-traversal (random-UUID keys can land before the cursor) and during a mixed-version rollout; stating it unqualified cost two extra confirmation passes (D-22 qualified FR-1 to lists "that exist throughout the traversal"; D-23 declared FR-1/FR-2 as describing the fully rolled-out fix). Pass 2 found D-21's new FR-1 wording contradicting a locked rejected alternative (R-12); pass 3 found D-22's fix incomplete (it missed the D-7 window); pass 1 found the original O-8 recording gap and pass 4 found nothing.
- **Evidence**: `docs/roadmap/features/354-fix-listwatchlists-page-token/debate.md` D-21, D-22, D-23, R-12 (pruned; `git show d0eea65f:…`); FR text preserved in this feature's Archive Synthesis.
- **Rule it implies**: Write a pagination FR as "each row that exists throughout the traversal exactly once, on the fully rolled-out version", and check any newly written requirement or sign-off text against locked rejected alternatives before the next confirmation pass.

### 2026-11-18 — mediated-source-extraction-instructions — design
- **Pattern**: To change data in seed rows that an earlier migration's down and assertion pin by version (here 016's `DELETE … WHERE version = 1` and `ingest-016.sql`'s `version = 1`), ship the change as an additive payload-key overlay in the migration that also adds the column and the validation: one `UPDATE` guarded by `IS DISTINCT FROM` (so a replay touches no row), `updated_at = NOW()` so catalog metadata stays truthful, and a down that removes only the key. The price of not bumping `version` is that existing instances never show `update_available`; it was bridged at read time by a default text that names the instance's `origin` template and where its curated text lives.
- **Evidence**: `services/xstockstrat-ingest/migrations/017_signal_source_extraction_instructions.{up,down}.sql`; `scripts/migration-assertions/ingest-017.sql`; 355 debate D-3/D-14/R-2 and recon Risks (pruned; see Archive Synthesis). Feature 335's archived context.md:48 records this as a departure from its D-19 version-guarded rule; whether it is one is unresolved.
- **Rule it implies**: When a later migration edits seeded catalog rows, decide bump versus overlay explicitly against the predecessor's assertions and down, state the cost to existing instances, and give them a read-time path to the new content; record the choice where the earlier feature's rule can see it.

### 2026-11-18 — fix-analysis-held-position-drains — design
- **Pattern**: When a shared fail-closed helper adds a typed failure to a loop whose caller already has `except ValueError` meaning "skip this ownerless strategy", make the new type a direct `Exception` subclass and give it its own `except` before the `ValueError` one, with a per-cycle failed-owner set so the owner is drained and counted once. Keep the helper's `try` around only the page body so its own guard errors (repeated token, cap) are not re-wrapped, and keep the metric in the drain so every caller (including the entry backfill) counts it once.
- **Evidence**: `services/xstockstrat-analysis/app/handlers/servicer.py:393` (`class _PositionsPageError(Exception)`), `:6703-6732` (`_drain_positions_paged`: `try` around the page body only; the cap raise is at `:6730-6732`); `services/xstockstrat-analysis/app/engine/live_loop.py:395-421` (`failed_owners`, `except _PositionsPageError` before `except ValueError`), `:577-587` (`_drain_held` counts then re-raises); pruned recon "ValueError collision" risk and debate D-2/D-3/D-4/D-6 (`git show d0eea65f:docs/roadmap/features/356-fix-analysis-held-position-drains/debate.md`).
- **Rule it implies**: Before adding a raise to a function called inside an existing `try`, list the exception types that `try` already catches and what each means; choose a type outside those families when the new failure means something different from what the existing catcher handles, and decide where the failure is counted so it fires once per failed unit of work. Do not read this against insights.md:4496-4503 (2026-11-10, fix-agent-mcp-tools: add the old built-in as a base when an exception is only retyped for a consumer and internal `except ValueError` sites must keep working): that is a retype with the same meaning; here the new failure means something different from the `ValueError` skip, so it must not inherit from it.

### 2026-11-18 — fix-trading-reconcile-reads — design
- **Pattern**: In a loop that applies several fail-closed guards per iteration, order the guards so each is reachable on its own and pin each with a direct-helper test asserting its exact error text. Here the token guards (empty page with a token, repeated `next_page_token`) run before the symbol merge, and the duplicate-symbol guard last. The first draft merged first, so on an ignore-token fake the duplicate guard fired first and the repeated-token guard could be deleted with every test still green. Cause-specific sentinels wrapped with `%w` (classified by `errors.Is`, never by message text) keep the strings stable for the pinning rows.
- **Evidence**: `services/xstockstrat-trading/internal/service/trading.go:2111-2123` (guard order), `:2134-2142` (`errors.Is` classification); `services/xstockstrat-trading/internal/service/trading_reconciliation_test.go:1294` (`TestListAccountPlatformPositions_358_Guards`); archived debate D-9/R-7/O-6 (see 358 context.md Archive Synthesis).
- **Rule it implies**: For every guard in a drain/validation loop, name the test that goes red when only that guard is deleted; if an earlier guard can fire first on the test fake, reorder the guards (fresh data per guard in the fake alone was rejected: it leaves the production order unspecified) and keep the direct-helper row.

### 2026-11-18 — fix-trading-reconcile-reads — design
- **Pattern**: When a single RPC call becomes a per-page loop, everything that was set up once per call (`x-user-id` metadata on a fresh timeout context, `AccountId`/`TradingMode` request fields, the deadline) must be re-established and asserted on every iteration. A fake that serves by token alone passes a drain that drops identity or filters on page 2+. The paging fake logs `{PageToken, x-user-id, AccountId, TradingMode, ctx.Deadline()}` at call entry, the log is reset per tick, expected values are named constants/literal enums, and per-page timeouts are proven by strictly increasing entry deadlines (not by "page-1 ctx still live", which a shared deadline also satisfies).
- **Evidence**: `services/xstockstrat-trading/internal/service/trading_reconciliation_test.go:1017` (`reconcile358Pager`), `:1078` (`takeLog`); `services/xstockstrat-trading/internal/service/trading.go:2097-2110` (per-page `WithTimeout` + `x-user-id`); archived debate D-3/D-11/D-15/D-17/R-8 (see 358 context.md).
- **Rule it implies**: Converting a call into a loop adds a test fake that records identity, filters and deadline per call and asserts them per iteration and per tick; never assert only the aggregate call count.

### 2026-11-18 — fix-portfolio-signal-expiry-backfill — design
- **Pattern**: When a statement's correctness depends on a snapshot (`INSERT … SELECT … WHERE NOT EXISTS (…) ON CONFLICT DO NOTHING`) and a concurrent writer serializes on a parent-row lock, take that lock in a SEPARATE earlier statement of the same short READ COMMITTED tx. A single-statement `WITH l AS (SELECT … FOR NO KEY UPDATE) INSERT …` does not help: the snapshot is fixed before the lock wait is granted and EvalPlanQual re-checks only the locked row, not the `NOT EXISTS` subquery. Pair it with a forced-interleave test (side tx parks an uncommitted conflicting row, then a lock waiter is detected via `pg_stat_activity`) so RED is deterministic, with APPLY and add on pools whose `lock_timeout` is pinned.
- **Evidence**: `services/xstockstrat-portfolio/internal/repository/signal_expiry_backfill.go` (`backfillLockSQL`, `applyBackfillRow`); `git show d0eea65f:docs/roadmap/features/359-fix-portfolio-signal-expiry-backfill/debate.md` R-1, D-2, D-8, D-9. Caveat: R-1's snapshot argument is design reasoning; the RED/GREEN CI proof was deferred (P-06 waiver) and never recorded.
- **Rule it implies**: Lock in its own statement before any snapshot-dependent INSERT-SELECT; prove the ordering with a lock-parked forced-interleave test, not an N-iteration race loop (extends the lock-parked precedent at insights.md 2026-11-10 signal-watchlist-expiry-pruning).

### 2026-11-18 — fix-portfolio-signal-expiry-backfill — design
- **Pattern**: Adding a second behaviour change to a bug fix can blind the fix's own regression guards. FR-3 (mark due `now()+72h` instead of `now()`) made the frozen race test `:443` and the scenario's original Then clauses ("valid_until in the future", "prune removes nothing") pass on lock-less code, because a race-lost mark was no longer due. The adversary caught it at round 3 (O-10 blocking, O-11); the fix was to amend @AC-1/FR-1 to name the live signal's `signal_id`/`valid_until`, keep strict-equality assertions in the new tests, and list the new tests as must-not-weaken.
- **Evidence**: `git show d0eea65f:docs/roadmap/features/359-fix-portfolio-signal-expiry-backfill/debate.md` O-10, O-11, R-5; `services/xstockstrat-portfolio/acceptance/fix-portfolio-signal-expiry-backfill.feature` @AC-1 Then clauses.
- **Rule it implies**: Whenever scope is added to a fix, re-ask for every existing guard and every scenario Then "does this still fail on the unfixed code?" (C-08/C-15 non-vacuity); amend the scenario text, not just the test, when the answer is no.

### 2026-11-19 — fix-mcp-tools-page — testing
- **Pattern**: A brand-new module cannot give a behavioural red on its own: the first run fails on the import. Writing a behaviour-free skeleton first (functions exist, return empty results, enforce nothing) inside the same atomic unit, capturing red against it, then replacing it before the unit's single commit turned 19 agent tests and 8 telemetry tests into assertion failures ("0 == 45", "DID NOT RAISE", "0 == 1") instead of `ModuleNotFoundError`.
- **Evidence**: `docs/roadmap/features/360-fix-mcp-tools-page/context.md` Steps 3–7 (red/green captures); `debate.md` D-34; `.claude/skills/sdd-execute/reference/tdd-gate.md` (forbids an import-error red, names no new-module shape); precedent `insights.md` 2026-08 feature 226 (install the dependency before capturing red).
- **Rule it implies**: For a step that creates a new module, name the skeleton in the step's `**TDD**` line, keep it uncommitted, and list its files under the paired service step; propose adding this shape to `tdd-gate.md`.

### 2026-11-13 — fix-grpc-status-mapping — design
- **Pattern**: A Go handler's connect→gRPC translator decides DEADLINE_EXCEEDED/CANCELLED from the inbound caller ctx, `toGRPCError(ctx, err)`. It does not use `errors.Is(err, context.*)` or `status.FromContextError(err)`. The branch order is:
  1. A numeric cast for any connect code other than Internal/Unknown.
  2. Inbound `ctx.Err()`, mapped to the context code with fixed text.
  3. INTERNAL.

  Why not `errors.Is`: an Internal wrapper hides the context error from a connect-first switch, while an `errors.Is` that sees through the wrapper reclassifies detached `context.WithoutCancel` budget timeouts as the caller's deadline. Fixed text keeps a wrapped vendor URL's `apikey=` out of the status. Pin it with an R-2 row: a live ctx plus `CodeInternal` wrapping `context.DeadlineExceeded` must give INTERNAL. Changing the signature makes the compiler catch every call site.
- **Evidence**: `docs/roadmap/features/326-fix-grpc-status-mapping/design.md` (Chosen Approach §1; R-1, R-2, R-4); `services/xstockstrat-marketdata/internal/handler/marketdata_handler.go:513-532`; `classification_service.go:171` (Internal wrap).

### 2026-11-27 — fix-agent-bearer-secret-orphan — execute
- **Pattern**: When a design accepts a redacted orphan instead of a compensating saga (secret-first two-write), pair the acceptance with
  an operator-run reclaim (a heal SQL with a grace window, an audit row and a `config_changed` notify) so the orphan stays bounded.
- **Evidence**: feature 328 `scripts/config-heal/mcp-credential-orphan-sweep.sql` reclaims per-user `ingest` / `mcp_credential.*` secrets
  that no same-owner `signal_sources.credentials_ref` references; the 166 secret-first order is unchanged.
- **Rule it implies**: record the reclaim path in the writer's docstring and runbook; never rewrite another feature's ledger entry to
  say so (the ledger guard forbids it) — add your own entry.

### 2026-11-27 — pipeline-job-graph — design
- **Pattern**: A design debate converges faster when each round gets a different lens than the last: mechanism review, then an audit of the consolidated document, then a full row-lock conflict matrix, then a (phase, event) table for the stateful object, then a sweep of every numeric and "never / at most" claim, then reading the document as the spec author, the test writer and the operator. Each lens found defects the previous ones could not, and the round in which neither side found substance came only after all of them had run. Asking both reviewers to classify every finding as substance or wording made the convergence signal explicit.
- **Evidence**: `docs/roadmap/features/367-pipeline-job-graph/debate.md` § Rounds (12 rounds; substance in rounds 1–11, none in 12); `docs/roadmap/features/367-pipeline-job-graph/context.md` round entries.
- **Rule it implies**: For a concurrency-heavy design, plan the lenses up front instead of repeating "attack the proposal"; keep the consolidated design on disk as the thing under review so nothing settled lives only in a round's transcript.

### 2026-11-28 — pipeline-job-graph — reuse
- **Pattern**: A function-scoped async fixture that replaces the running loop's `time` with a virtual clock and exposes `await advance(seconds)`, which fires each due `loop._scheduled` timer in order, makes `call_later` timers, `asyncio.timeout`, `wait_for` and `asyncio.sleep` deterministic without a custom event loop; pair it with an in-memory repository on the same clock and inject that clock as the code's `monotonic`.
- **Evidence**: `services/xstockstrat-analysis/tests/conftest.py` (`VirtualTime`, `virtual_time`, `FakeJobRepo`); `tests/test_job_graph_worker.py` runs 70+ virtual seconds of lease takeover, a 300 s give-up and the lane invariants in under 0.2 s.
- **Rule it implies**: For timer-driven asyncio code, inject `monotonic` and test on a virtual clock instead of sleeping; mutation-check such tests (break the guard, see red) because a fast green run proves nothing by itself.

### 2026-11-28 — symbol-data-stage — design
- **Pattern**: Recon that reads the callee's code, not only its proto, changed four requirements before the debate started: a "refresh" RPC that never fetches from its source on the selected path, a backfill RPC no background identity may call, a parent job that cannot record the outcome of a child that blocks it, and a "default" whose stored rows make a code-default change inert. Each was put to the operator as a product fork with its costs before round 2, and none had to be reopened later. The four petitions that were granted all came from a later operator decision invalidating the premise of an earlier one (an unconditional fetch made a child job pointless; retry passes made a per-run job count blind).
- **Evidence**: `docs/roadmap/features/368-symbol-data-stage/recon.md` § Risks; `docs/roadmap/features/368-symbol-data-stage/debate.md` (D-9 to D-15 at the round-1 gate; P-1 to P-4).
- **Rule it implies**: Before round 1, list every requirement that leans on another service's behaviour and check that behaviour in the callee's code; put the mismatches to the operator as forks first. After each gate decision, re-read the settled decisions it touches and file the petition in the same round instead of letting a proposer "refine" around them.

### 2026-11-29 — strategy-eval-projection — design
- **Pattern**: After the debate converged, two audit rounds run against the consolidated design.md on disk (not against a round's transcript), each with lenses the earlier rounds had not used, still found real defects: 18, then 14, falling in severity. The first audit caught liveness holes introduced by the final rewrite itself (a job never enqueued once its trigger row left the query window; a row change and its enqueue in separate transactions). The second caught a decision taken at the previous gate that would have silently widened another feature's behaviour (benchmark symbols stored under a scope the consumer evaluates for every user).
- **Evidence**: `docs/roadmap/features/369-strategy-eval-projection/debate.md` § Rounds (rounds 3 and 4), D-32, D-40; `docs/roadmap/features/368-symbol-data-stage/debate.md` D-68.
- **Rule it implies**: Treat the consolidated design as new text that needs its own audit: walk every "X is enqueued when Y" claim through a crash and through the query window that selects Y. When a gate decision changes what an upstream feature stores, check every downstream query that reads that store before wording the decision, and prefer a storage shape the consumer must opt into.

### 2026-11-29 — fix-identity-role-enum — design
- **Pattern**: A cross-language proto golden (Python `identity_pb2` → ts-proto / protobuf-es) is byte-identical only when every repeated field is non-empty and Timestamps are whole seconds: ts-proto always writes an empty packed field (`1a 00`) while Python omits it, and both omit zero `seconds`/`nanos`.
- **Evidence**: `docs/roadmap/features/371-fix-identity-role-enum/debate.md` D-22; `packages/proto/gen/ts/identity/v1/identity.ts:2789-2793,5200-5204`.
- **Rule it implies**: Build shared wire goldens from an independent encoder with no empty repeated fields, and record the encoder command next to the hex.

### 2026-11-29 — fix-set-auth-mode-untyped-param — reuse
- **Pattern**: A psycopg real-PG test on the shared `local_pg` cluster needs its own `CREATE DATABASE … TEMPLATE template0 ENCODING 'UTF8'`: the cluster's initdb runs under the C locale, so it is `SQL_ASCII` and psycopg returns text columns as `bytes` (asyncpg negotiates UTF-8, which is why the analysis suite never saw it). A sentinel `NOTIFY` committed after the statement bounds a listener drain to "exactly N notifications" with no timeout wait, and a fixture `pytest.skip` under `xfail(strict=True, raises=…)` still reports SKIPPED in pytest 9.2 (a fixture `pytest.fail` stays ERROR), so a strict-xfail RED step is safe on hosts without Postgres.
- **Evidence**: `docs/roadmap/features/372-fix-set-auth-mode-untyped-param/design.md` § Chosen Approach; `debate.md` D-4, D-11, D-7 (orchestrator measurements recorded in `context.md` 2026-11-29).
- **Rule it implies**: Give every psycopg real-PG test database an explicit UTF8 encoding instead of changing the shared cluster, prove notification counts with a sentinel, and land RED as strict xfail on the exact driver exception.

### 2026-12-01 — fix-analysis-per-symbol-isolation — design
- **Pattern**: When a fix turns a hard failure into a degraded response, check what every downstream surface used to show for the old error path. 308 made `EvaluateReadiness` return an empty 0-of-0 row for a failing symbol. The Signal-detail card had said "Failed to evaluate readiness" and would now have said "no entry conditions to evaluate". The fix keys the UI arm on the fault marker AND an empty payload (`evalFailed && noConditions`), so a stale marker cannot hide real conditions.
- **Evidence**: `services/xstockstrat-ui/src/components/insights/SignalReadiness.tsx` (the `readiness-evaluation-failed` arm); `docs/roadmap/features/308-fix-analysis-per-symbol-isolation/context.md` Archive Synthesis (operator rulings of 2026-11-26 and 2026-11-27).
- **Rule it implies**: A degrade-instead-of-raise design lists every consumer of the old error path and states what each one shows for the new degraded payload. Do this at design time, not after execute.

### 2026-12-01 — fix-analysis-per-symbol-isolation — design
- **Pattern**: Classify faults as transient or terminal on a typed proto enum carried on the exception (`FormulaExecutionError.exit_reason`), and tag every load-driven producer at its source (the indicators deadline refusal sets `TIMEOUT`). Do not infer from error text or from an UNSPECIFIED value. Text never matched in production (`str(e)` is prefixed). It missed the second producer, and analysis CI cannot catch an indicators reword. UNSPECIFIED also covers the sandbox `other` arm, so treating it as transient over-heals.
- **Evidence**: `services/xstockstrat-analysis/app/services/evaluator.py` (`_is_transient_formula_error`); `services/xstockstrat-indicators/app/handlers/servicer.py:354` (refusal `exit_reason=SANDBOX_EXIT_REASON_TIMEOUT`); `docs/roadmap/features/308-fix-analysis-per-symbol-isolation/debate.md@a47de0e9` R-6, R-7.
- **Rule it implies**: A cross-service fault classifier keys only on enum values, and every producer of the transient class must set that enum. This reinforces C-04; no new ID.

### 2026-12-01 — fix-fundsignal-scoring-correctness — ordering
- **Pattern**: Before debating a data-remediation or cutover mechanism, run the read-only candidate query in every in-scope environment and check the environment list against what is actually live. 309 spent three debate rounds, three spec steps, a cross-schema exception, a guard fixture and post-deploy checks on a retraction whose candidate set was empty everywhere. The report's "dev and production" premise was also false. 311 spent design rounds 6-7 on a trigger/`application_name` write fence that collapsed to a one-time stop-then-start once "production never launched" surfaced.
- **Evidence**: `docs/roadmap/features/309-fix-fundsignal-scoring-correctness/context.md` Archive Synthesis (operator Gate 1, "Drop 16-18"); `309-…/implementation-spec.md@a47de0e9:671-692`; `docs/roadmap/features/311-fix-position-fold-correctness/context.md@a47de0e9:1535-1541,2136-2143`; `311-…/debate.md@a47de0e9` R-23, R-24.
- **Rule it implies**: The triage/recon of any data-remediation or cutover feature records a deployed-environment census (which environments are live, plus the candidate-row count per environment) before `/sdd-design` debates mechanisms. This is a candidate Constitution rule, adjacent to C-01.

### 2026-12-01 — fix-fundsignal-scoring-correctness — design
- **Pattern**: Calibrate a minimum-sample constant with a property test over a range: for every n in 5..50 the labels have a hold band and ≤40% buy, and n−1 violates it. Do not use a test that the constant is "distinct" at n. Nearest-rank quantile properties are non-monotone at small n (n=3 has a hold band, n=4 does not), so a distinct-cut-ranks test cannot tell 5 from 4.
- **Evidence**: `services/xstockstrat-analysis/docs/fundsignal.md` (`_MIN_CROSS_SECTION`); `docs/roadmap/features/309-fix-fundsignal-scoring-correctness/design.md@a47de0e9:55-61`; `debate.md@a47de0e9:46` (R-7).
- **Rule it implies**: A test that justifies a threshold constant must fail at threshold − 1.

### 2026-12-01 — fix-fundsignal-scoring-correctness — design
- **Pattern** (unproven: designed, then dropped before build because the candidate set was empty): a one-off cross-schema remediation migration needs three things.
  - A `to_regclass` guard can no-op silently while golang-migrate still records the version as applied. Pair it with a per-environment post-deploy check that compares the RAISE NOTICE count to the scoping SELECT.
  - The migration-assertions fixture must INSERT into the other schema's table, not CREATE it, because the harness migrates marketdata before ingest. A RENAME-then-apply scenario proves the guard branch is not vacuous.
  - Match retracted rows on business identity (`user_id, source, symbol, valid_from::date`), not `signal_id`, because a force rerun leaves orphans with new ids.
- **Evidence**: `docs/roadmap/features/309-fix-fundsignal-scoring-correctness/design.md@a47de0e9:104-131,194-195`; `debate.md@a47de0e9:32,71` (D-13, O-18).
- **Rule it implies**: Any guarded cross-schema data migration ships with a post-deploy count check and a non-vacuity fixture scenario, and keys on business identity.

### 2026-12-01 — fix-sandbox-result-contract — design
- **Pattern**: To have an untrusted child report its outcome, print one status line on stdout tagged with a per-run `secrets.token_hex(16)` nonce.
  - Emit it from a handler chain around exec and serialization ordered by exception type (`_ImportBlocked` → `MemoryError` → `BaseException`), each handler ending in a bare re-raise.
  - The emitter is total (`try/except BaseException: pass`).
  - The parent strips the line and the one injected newline.
  - Kernel evidence (`-SIGKILL` plus a rise in the oom counter) ranks above any non-specific child status. Old stderr markers survive only as the no-status fallback.
  - A second post-exec pipe is no harder to forge, and exit codes collide with `SystemExit`/`os._exit`.
- **Evidence**: `services/xstockstrat-indicators/app/services/sandbox.py` (`_split_status`); `docs/roadmap/features/310-fix-sandbox-result-contract/design.md@a47de0e9:21-74`; `debate.md@a47de0e9:20-26,42-45`.
- **Rule it implies**: An untrusted runner classifies outcomes from an unguessable per-run in-band tag plus kernel evidence, never from free-text stderr, and documents the self-forgery residual it accepts.

### 2026-12-01 — fix-sandbox-result-contract — design
- **Pattern**: Measure a sandboxed child's peak memory from the leader's `VmHWM`, read through a `/proc/self/status` fd opened before seccomp loads.
  - `getrusage(RUSAGE_SELF).ru_maxrss` is wrong after vfork/exec: rusage survives `execve` and folds in the spawner's peak.
  - Parent `RUSAGE_CHILDREN` is process-wide and races under concurrency.
  - Test with a two-run comparison against a control (touched `numpy.ones`, the same `allowed_imports` in both runs), not an absolute `> 0`. Calloc'd zero pages are never touched, and the import baseline is about 50 MB.
- **Evidence**: `docs/roadmap/features/310-fix-sandbox-result-contract/debate.md@a47de0e9:40,44`; `recon.md@a47de0e9:69,126`; `services/xstockstrat-indicators/CLAUDE.md` (memory_used_bytes definition).
- **Rule it implies**: A per-process memory metric names the inheritance semantics of its source, and its test discriminates against a control run with the same baseline.

### 2026-12-01 — fix-position-fold-correctness — design
- **Pattern**: Make an event-sourced fold exactly-once with an applied-row table keyed on business identity `(consumer, user, account, order)`. Write it in the same transaction as the fold (INSERT ON CONFLICT, `pg_advisory_xact_lock`, `FOR UPDATE`), and handle history with a floor stamped at boot. Each alternative fails:
  - A sequence cursor: sequences gap, and late commits fall below it.
  - An `event_id` key: producer duplicates get fresh uuids.
  - A migration-stamped floor: the old binary is still folding.
  - Seeded historical applied rows: needs a completion marker.
- **Evidence**: `services/xstockstrat-portfolio/internal/repository/fill_apply_repo.go`; `docs/roadmap/features/311-fix-position-fold-correctness/debate.md@a47de0e9:28,84,85,91,111`.
- **Rule it implies**: An idempotent consumer dedups on a stable business key inside the fold's own transaction, and its cutover floor is stamped by the new binary at boot, never by the migration.

### 2026-12-01 — fix-position-fold-correctness — design
- **Pattern**: A broker list cannot prove an order is absent. Retire or tombstone only on a definitive single-order not-found sentinel (Alpaca 404 → `ErrOrderNotFound`, for 3 consecutive ticks) or on absence from a list that is provably complete (non-empty, and below the page limit for Alpaca). An IBKR `GetOrder` must match the requested id rather than return `Orders[0]`.
- **Evidence**: `services/xstockstrat-trading/internal/broker/{broker,alpaca,ibkr}.go`; `docs/roadmap/features/311-fix-position-fold-correctness/debate.md@a47de0e9:93-94,120` (R-10, R-11, R-37).
- **Rule it implies**: An absence-driven state transition needs a definitive not-found signal or a completeness proof. An empty, truncated or erroring response proves nothing.

### 2026-12-01 — fix-position-fold-correctness — design
- **Pattern**: Keep the emit cursor (`filled_qty`, advanced only after a nil keyed ledger append) separate from the observed quantity (`observed_filled_qty`, written on every sighting), and have reconciliation read the observed quantity. A ledger outage then delays events without making reconciliation diverge from broker truth and halting the account. The same clear-only-on-nil-emit outbox (`pending_closed`) protects `position.closed`.
- **Evidence**: `services/xstockstrat-trading/migrations/012_bracket_legs.up.sql`; `docs/roadmap/features/311-fix-position-fold-correctness/debate.md@a47de0e9:110` (R-27); `design.md@a47de0e9:27` (D-21).
- **Rule it implies**: When one quantity both drives event emission and feeds a safety check, store the emission cursor and the observed value separately.

### 2026-12-01 — fix-read-path-owner-trust — design
- **Pattern**: The defect report and product spec asked for a PROTO-10 admin body selector on order reads. Every live caller already sent a body `user_id` equal to the header (ui `traderBff.ts`, agent `client.py`, analysis `entry_backfill.py` and `servicer.py`). So the selector was dropped. The fields were deprecated, the body is ignored for every scope including ADMIN, and the contract change went to the operator as a C-16 sign-off rather than being settled inside the debate.
- **Evidence**: `services/xstockstrat-trading/CLAUDE.md` (header-only order reads); `docs/roadmap/features/312-fix-read-path-owner-trust/debate.md@a47de0e9:26,47` (D-7, R-4); `312-…/context.md` Archive Synthesis (operator D-7, 2026-11-20).
- **Rule it implies**: Before building an admin or cross-user selector a spec asks for, list the live callers. If none sends a value different from the header, deprecate and ignore the field (C-18). Add a separate admin RPC (insights.md:3277) only when a named consumer appears.

### 2026-12-01 — fix-read-path-owner-trust — reuse
- **Pattern**: Wire-level AC proof for a Go service that has unexported state and an mTLS-dialing constructor, where `package service` cannot import `handler` without a cycle:
  - `internal/service/export_test.go` (`package service`) holds exactly two functions: a constructor and a broadcast shim.
  - An external `package service_test` serves `handler.GRPCHandler()` over bufconn behind the production unary and stream interceptor chains.
  - Identity is sent only through outgoing metadata, and the repo is seeded with pgxmock.
- **Evidence**: `services/xstockstrat-trading/internal/service/export_test.go`; `services/xstockstrat-trading/internal/service/trading_owner_scope_test.go`.
- **Rule it implies**: Prove a header-scoping AC through the production interceptor chain over bufconn. Never seed the context directly, which passes vacuously. Keep the shim to a constructor and a broadcast hook so later tests cannot bypass the chain.

### 2026-12-01 — fix-read-path-owner-trust — ordering
- **Pattern**: When a feature both stops reading a proto field and marks it `[deprecated = true]`, put the deprecation and regen after the code steps that remove the readers. Doing the proto step first makes staticcheck SA1019 fire at every remaining read site and blocks lint. Grep `_test.go` files for hand-copied filters that read the field too: one in `trading_helpers_test.go` needed an operator-approved scope expansion.
- **Evidence**: `docs/roadmap/features/312-fix-read-path-owner-trust/implementation-spec.md@a47de0e9:59-64,1287,1291`.
- **Rule it implies**: Order proto deprecations after reader removals, and include test-file readers in the step's Files. Complements insights.md:1200.

### 2026-12-01 — fix-system-identity-paths — design
- **Pattern**: Observe each Then at the layer that owns the effect, with inputs that get past every earlier gate. Before any code, the design adversary caught three test shapes that would have passed vacuously:
  - "no retry backoff" driven through `process_event`, although sleep is only awaited in `_process_with_retry`;
  - an AppendEvent Then driven through an AsyncMock-stubbed core that never reaches the emit;
  - an AC-3 Given with duplicate signals, where dedup skips the second emit.
- **Evidence**: `docs/roadmap/features/313-fix-system-identity-paths/debate.md@a47de0e9:54,56,70` (R-8, R-10, O-6); `services/xstockstrat-analysis/tests/test_pnl_pattern_consumer.py`; `services/xstockstrat-ingest/tests/test_mcp_client_loop.py`.
- **Rule it implies**: For each Then, name the function where the asserted effect happens (sleep, emit, write) and drive the test through it with inputs that pass every earlier gate. Extends insights.md:3617 and :4022.

### 2026-12-01 — fix-system-identity-paths — design
- **Pattern**: A promoted Then whose guarantee is executed only by another service's tests can be kept verbatim if the delegation is written down. Here the ingest test comment and the scenario comment both name ledger `@AC-11 @feature-021` and its test. This let the operator keep confirmed scenario text without rewording.
- **Evidence**: `services/xstockstrat-ingest/tests/test_mcp_client_loop.py` (delegation comment); `services/xstockstrat-ingest/acceptance/fix-system-identity-paths.feature`.
- **Rule it implies**: A Then that no test in the feature executes is promoted only with a named cross-service delegation in both the test and the scenario comment. Otherwise hold it out (fails.md:3177).

### 2026-12-01 — fix-alert-event-targeting — design
- **Pattern**: A Grafana/Prometheus alert on "any emit" of an OTel counter needs two arms: `increase(x[W]) > 0 or (x unless x offset W) > 0`. The first emit after a process start creates the series, and `increase()` cannot see that sample. Check the exported series name (the `_total` suffix) and validate the expression read-only against the live datasource before committing it.
- **Evidence**: `packages/otel/alerts/alert-rules.yaml` (`xstk-trading-account-halt`); `docs/roadmap/features/315-fix-alert-event-targeting/implementation-spec.md@a47de0e9:474-475,505-511`.
- **Rule it implies**: Every counter-based "fires on first occurrence" rule carries the `unless … offset` arm, plus a live-datasource parse check recorded in the spec.

### 2026-12-01 — fix-alert-event-targeting — ordering
- **Pattern**: When the spec writer's tree is behind main-dev, an Anchor Table with one column per tree (feature tree and main-dev) turns drift into named facts before execute. Here it surfaced a second `haltAccount` call site and a guard ported from `.sh` to Python, neither of which the design had seen.
- **Evidence**: `docs/roadmap/features/315-fix-alert-event-targeting/implementation-spec.md@a47de0e9:62-101`; failure-side sibling fails.md:3037.
- **Rule it implies**: A docs-only spec writer that cannot merge main-dev reads every anchor on both trees and re-greps by symbol, never by line number.

### 2026-12-01 — fix-notify-stream-contract — design
- **Pattern**: Read a dependency's installed source under `node_modules/.pnpm/<pkg>@<ver>/` before debating its behaviour or proposing a spike. In 316, two debate rounds rested on the false claim "no grpc-js source on host (searched)". Once read, the source answered the message-vs-byte unit question outright and predicted the `destroy()` failure a round before the spike confirmed it.
- **Evidence**: `docs/roadmap/features/316-fix-notify-stream-contract/debate.md@a47de0e9:28,68` (D-7, O-2).
- **Rule it implies**: Evidence that a dependency's source is absent must name the path searched, including `node_modules/.pnpm`.

### 2026-12-01 — fix-notify-stream-contract — design
- **Pattern**: When a fix depends on unstated third-party wire behaviour, pin it in three places:
  1. a real-library CI test: an in-process server plus a raw `node:http2` client with no `'data'` listener, asserting what reaches the wire;
  2. a module invariant saying "verified on version X; a bump re-runs the spike";
  3. a hand-written mock for exact counts.
- **Evidence**: `services/xstockstrat-notify/src/__tests__/notifyServiceImpl.test.ts` ("StreamAlerts backpressure over real grpc-js (feature 316)"); `services/xstockstrat-notify/docs/context-constitution.md` (NOTIFY-18).
- **Rule it implies**: Extends insights.md:1916 (real-connection tests for encoding) from codec shape to library teardown and flow-control semantics.

### 2026-12-01 — fix-notify-stream-contract — reuse
- **Pattern**: Model a stalled gRPC stream consumer with a raw `node:http2` client that attaches no `'data'` listener (or calls `pause()`), or with a grpc-js client in a child process frozen by SIGSTOP. An in-process grpc-js client that never reads keeps decoding into its own buffer, so the server never sees backpressure.
- **Evidence**: `services/xstockstrat-notify/src/__tests__/notifyServiceImpl.test.ts`; `docs/roadmap/features/316-fix-notify-stream-contract/context.md` Archive Synthesis (scars).
- **Rule it implies**: Backpressure and flow-control tests drive the stall at the HTTP/2 layer, never through a non-reading library client.

### 2026-12-01 — fix-notify-stream-contract — ordering
- **Pattern**: A spike's verdict applies only to the dependency version it ran on. The feature branch locked grpc-js 1.14.5 while the spike ran on 1.14.7, so dependent steps were gated on the branch lockfile resolving the spiked version, and the lockfile was re-checked before writing the invariant that cites it.
- **Evidence**: `docs/roadmap/features/316-fix-notify-stream-contract/debate.md@a47de0e9:40` (D-19); `implementation-spec.md@a47de0e9:47,507`.
- **Rule it implies**: Any design resting on a spike records the spiked version and gates on the lockfile resolving it.

### 2026-12-01 — fix-marketdata-miss-path-noise — design
- **Pattern**: A negative cache with a kill switch, built as follows:
  1. Write an entry only on a confirmed outcome: no error, ctx still live.
  2. Use a single writer that deletes the entry on success and sweeps expired entries under its lock. The hit path stays lock-free, and the sweep is the only bound on map growth.
  3. Check the cache without reserving the slot, and state that concurrent misses can stampede.
  4. A window `<= 0` skips the writer and clears state, restoring pre-fix behaviour including logging.
- **Evidence**: `services/xstockstrat-marketdata/internal/service/bars_miss.go`; `docs/roadmap/features/317-fix-marketdata-miss-path-noise/debate.md@a47de0e9:22-23,36`.
- **Rule it implies**: A config kill switch for a dedupe or back-off restores pre-fix behaviour completely (fetch and log), and the disabled control is tested on both.

### 2026-12-01 — fix-marketdata-miss-path-noise — ordering
- **Pattern**: When part of a design hangs on an operator gate, land the parts that don't depend on it ahead of the gate, so a no-decision parks only the gated part. In 317, the portfolio cancel-quiet change shipped ahead of the Loki-gated negative cache.
- **Evidence**: `docs/roadmap/features/317-fix-marketdata-miss-path-noise/debate.md@a47de0e9:26` (D-7).
- **Rule it implies**: Order build steps so gate-independent work never waits on an operator decision.

### 2026-12-02 — fix-retired-surface-proto-cleanup — design
- **Pattern**: When an enum sibling is added beside a string field, the server reads the enum first and falls back to the string, and every producer sends both for the whole deprecation window, because the deploy is not atomic. Each deprecation comment states that field's real migration status: where no caller will switch, it says "accepted but ignored by the server", never a false "once all callers migrate".
- **Evidence**: `packages/proto/marketdata/v1/marketdata.proto` (`BatchGetBarsRequest`); `packages/proto/indicators/v1/indicators.proto` (`ComputeIndicatorRequest`); `docs/roadmap/features/322-fix-retired-surface-proto-cleanup/debate.md@a47de0e9:20-21,32,40-41,48`.
- **Rule it implies**: Dual-send during the window, enum-first read on the server, and a per-field comment that tells the truth about who migrates. Extends insights.md:368 and fails.md:1334.

### 2026-12-02 — fix-retired-surface-proto-cleanup — reuse
- **Pattern**: An agent descriptor-parity guard keys on non-deprecated fields (`not field.GetOptions().deprecated`) and adds an explicit "the deprecated field is never projected" test, so deprecating a field neither breaks parity nor lets it leak back into a projection.
- **Evidence**: `services/xstockstrat-agent/tests/test_opportunity_projection.py` (`_non_deprecated_fields`, `test_deprecated_sparkline_is_never_projected`).
- **Rule it implies**: Parity guards filter deprecated fields by descriptor option and pin their absence with a dedicated test.

### 2026-12-02 — fix-retired-surface-proto-cleanup — reuse
- **Pattern**: `packages/proto` has no test harness, so proto deprecations and new fields were pinned with a descriptor-only pytest in a consuming service (`fields_by_name`, `GetOptions().deprecated`), which gives a real red→green. Message-level `option deprecated = true;` passes `buf lint` and `buf breaking` under the default config. The test's home (indicators asserting trading, analysis and common descriptors) was accepted only for want of a better owner; that question is open.
- **Evidence**: `services/xstockstrat-indicators/tests/test_proto_deprecations.py`; `docs/roadmap/features/322-fix-retired-surface-proto-cleanup/context.md@a47de0e9` (2026-11-20 impl-spec review).
- **Rule it implies**: Give a proto-only step a TDD red through a descriptor test in a consuming service, and record the ownership compromise.

### 2026-12-02 — fix-retired-surface-proto-cleanup — reuse
- **Pattern**: ts-proto's `useOptionals=messages` makes enum and scalar fields required in bare request literals, so dropping a deprecated field from a literal fails to compile. Build the request with `<Msg>.fromPartial({...})` and omit the field.
- **Evidence**: `services/xstockstrat-{identity,ledger,notify}/src/services/configWatcher.ts`; `packages/proto/buf.gen.yaml`.
- **Rule it implies**: Node callers stop sending a deprecated field through `fromPartial`, not by casting or sending a zero value.

### 2026-12-02 — fix-orphaned-code — design
- **Pattern**: In a dead-code removal, a dotted module path or file name stored in data is a live reference even when nothing imports it. 323 kept `app.extractors.noop` because feature 355 stores it on every mediated source row, and pinned it with a test (`import_module(CONST).Cls is Cls`).
- **Evidence**: `services/xstockstrat-ingest/tests/test_noop_extractor.py`; `services/xstockstrat-ingest/app/handlers/servicer.py` (`_MEDIATED_EXTRACTOR_MODULE`).
- **Rule it implies**: Orphan checks grep for string and data references (DB columns, seeds, fixtures, durable scenarios), not only imports. Extends insights.md:470-473.

### 2026-12-02 — fix-orphaned-code — ordering
- **Pattern**: For a pnpm-workspace dependency removal, write the expected `pnpm why -r <pkg>` output and the expected lock-diff shape into the step before regenerating (`--lockfile-only`, then `--frozen-lockfile`). The diff must be removal-only: importer lines plus the transitive closure shown as unshared. Any added line, or any removal outside the closure, is drift. 323's diff was 87 deletions and 0 additions.
- **Evidence**: `docs/context-constitution-findings.md` (323 lock rows); `docs/roadmap/features/merge-order.md` (323↔324 note); `docs/roadmap/features/323-fix-orphaned-code/debate.md@a47de0e9:26` (D-7).
- **Rule it implies**: A lockfile regeneration is checked against a predicted shape, not eyeballed. Extends fails.md:2388-2390 and insights.md:2950.

### 2026-12-02 — fix-telemetry-startup-log — design
- **Pattern**: When a log must name a value that a third-party SDK resolves internally, log a literal sentinel (`SDK default`) for the absent case instead of re-deriving the SDK's resolution. Pin absent-versus-empty semantics per runtime with an explicit test, so a `||`→`??` or `or`→`is None` refactor fails loudly.
- **Evidence**: `docs/roadmap/features/329-fix-telemetry-startup-log/debate.md@a47de0e9:20-21,29,41,43` (D-1, D-2, D-10, R-1, R-3); the per-service telemetry startup-log tests under `services/xstockstrat-*/`.
- **Rule it implies**: A diagnostic never re-implements a dependency's resolution logic. Reinforces fails.md:3571.

### 2026-12-02 — fix-telemetry-startup-log — reuse
- **Pattern**: To test "env var unset" through a child-process harness that hard-codes the var and spreads `process.env`, widen the existing `extraEnv` to `Record<string, string | undefined>` and pass `{VAR: undefined}`; spawn drops undefined keys, removing both copies. Exit init-only children with `process.stdout.write('', () => process.exit(0))`, not `setImmediate`, because macOS pipe writes are async.
- **Evidence**: `docs/roadmap/features/329-fix-telemetry-startup-log/implementation-spec.md@a47de0e9:107,119-129`; `services/xstockstrat-{config,identity,ledger,notify}/src/__tests__/telemetry.export.test.ts` (`INIT_ONLY_CHILD`).
- **Rule it implies**: Remove a variable from a child's env by passing `undefined`, and flush stdout before exiting. Same vacuous-green family as fails.md:4229.

### 2026-12-02 — fix-telemetry-startup-log — reuse
- **Pattern**: In vitest, tear down `process.on('SIGTERM', () => sdk.shutdown())` by snapshotting `process.listeners('SIGTERM')` before init, awaiting the single added listener (it returns the shutdown promise), then removing it. Never `process.emit('SIGTERM')`. Pair it with per-signal endpoints at a local receiver.
- **Evidence**: `services/xstockstrat-ui/src/telemetry.startupLog.test.ts`; `docs/roadmap/features/329-fix-telemetry-startup-log/design.md@a47de0e9:86-88,154-156`.
- **Rule it implies**: Tests that init an SDK with signal handlers call the added handler directly and remove it.

### 2026-12-02 — metrics-host-provider-label — ordering
- **Pattern**: A gating smoke test that must run inside the deployed platform (so the operator never handles a credential) ships as a tested maintenance module through the feature's own PR, merged early, and is removed after launch. A precedence question uses distinct values on the two sides (resource `unknown` versus datapoint `homelab`), because equal values cannot show which one wins.
- **Evidence**: `docs/roadmap/features/337-metrics-host-provider-label/implementation-spec.md@a47de0e9:662-666`; `context.md@a47de0e9:164,183-188,196`.
- **Rule it implies**: Ship in-platform probes as reviewed code with a removal step, and design every precedence probe with distinguishable inputs.

### 2026-12-02 — metrics-host-provider-label — design
- **Pattern**: Verification diffs that `/sdd-execute` runs before committing must diff the working tree against `$(git merge-base HEAD origin/main-dev)`. A three-dot diff sees only committed content and passes vacuously; a two-dot diff against the moving tip false-fails when others land. Append-only checks use the regex `^-($|[^-])`, and promoted-scenario counts count tag lines only. It took 3 impl-spec review rounds to get there.
- **Evidence**: `docs/roadmap/features/337-metrics-host-provider-label/context.md@a47de0e9:110-111,139,145-147`; `implementation-spec.md@a47de0e9:568-573`.
- **Rule it implies**: Pre-commit verification diffs use the working tree against the merge-base. Nearest prior: fails.md:4107.


### 2026-12-02 — authelia-sso — design
- **Pattern**: Before `/sdd-spec`, run the real third-party IdP binary (pinned release, checksum-verified) in the sandbox with a throwaway config and script the flows; then re-run the parameter-sensitive cases on the deployed edge before cutover. The local spike found five protocol deltas that the spec-text design had wrong, and the edge spike S17 found that `max_age=0` deadlocks consent.
- **Evidence**: `docs/roadmap/features/345-authelia-sso/context.md@a47de0e9:237-270,680-697`; `debate.md@a47de0e9` D-95..D-98, D-139.
- **Rule it implies**: Design against a running IdP, not its documentation, and repeat the sensitive cases on the real edge. Extends the 2026-12-01 fix-notify-stream-contract ordering entry (spike verdicts are version-bound).

### 2026-12-02 — authelia-sso — design
- **Pattern**: Ship an auth-provider migration as a per-deployment three-value mode in one global config key: `local` (unchanged default), `both` (linking window) and `oidc`. A no-login operator command writes the key through an always-notify CTE for break-glass and rollback, and every intermediate build state behaves as `local`. Staging went `local` → `both` → `oidc` → `local` → `oidc` without a login.
- **Evidence**: `docs/runbooks/authelia-sso-cutover.md`; `docs/roadmap/features/345-authelia-sso/design.md@a47de0e9:49-72`; `debate.md@a47de0e9` D-101, D-108, D-109.
- **Rule it implies**: A login-path migration needs a mode key whose default is today's behaviour and a recovery path that does not require logging in.

### 2026-12-02 — authelia-sso — design
- **Pattern**: Explicit account linking requires an authenticated session, password re-entry, IdP `prompt=login`, and an RP-side check that `auth_time` ≥ the transaction's `created_at` minus skew. The RP check, not the IdP parameter, is the enforcement: oauth4webapi requires `auth_time` only when `maxAge` is passed.
- **Evidence**: `docs/roadmap/features/345-authelia-sso/debate.md@a47de0e9` D-111, D-127, D-139; `services/xstockstrat-ui/src/lib/ssoTxn.ts`.
- **Rule it implies**: Never treat an IdP request parameter as proof of fresh authentication; verify the claim on the relying party.

### 2026-12-02 — authelia-sso — ordering
- **Pattern**: e2e cases that mutate a shared mock's global state (auth mode) live in one `describe.configure({ mode: 'serial' })` file inside a dedicated Playwright project (`workers: 1`, `fullyParallel: false`, `dependencies: ['chromium']`). Every parallel project, including conditional ones, gets `testIgnore` for that directory, and a per-shard `--list` sum proves no case is dropped. Cost: a hard chromium failure skips the serial project.
- **Evidence**: `docs/roadmap/features/345-authelia-sso/implementation-spec.md@a47de0e9:79-81`; `services/xstockstrat-ui/playwright.config.ts`.
- **Rule it implies**: Isolate global-state e2e cases in their own serial project and prove the case count across shards.

### 2026-12-02 — fix-mcp-tools-page — design
- **Pattern**: When a gated operator check has an offline variant and a credentialed one, automate both. 360 runs `doctl apps spec validate --schema-only` in PR CI with no secrets, and server-side `doctl apps propose` in the deploy workflow before `apps update`, so a rejected spec stops the deploy and leaves the running app untouched. A static test pins the step's presence and order. This replaced a prose "operator runs doctl before merge" gate, and its first real run proved the unknown dual-port shape.
- **Evidence**: `.github/workflows/ci.yml` (`do-spec-validate`); `.github/workflows/deploy.yml` (propose step); `scripts/sops-secrets.test.sh`.
- **Rule it implies**: Turn manual pre-merge infra checks into CI and deploy steps pinned by a test. Positive counterpart of fails.md:3755.

### 2026-12-02 — fix-mcp-tools-page — design
- **Pattern**: When a process serves a new fail-closed listener beside an HTTP port that already has a healthcheck, start the new listener before the HTTP server in the same coroutine. Missing credentials then kill the process before the healthchecked port listens, so the existing healthcheck covers both. Don't hang it on a framework lifespan that test clients also run.
- **Evidence**: `services/xstockstrat-agent/app/main.py` (`_run_http`); `docs/roadmap/features/360-fix-mcp-tools-page/debate.md@a47de0e9:43,74` (D-21, R-10).
- **Rule it implies**: Order startup so a new listener's failure is visible to the healthcheck you already have.

### 2026-12-02 — fix-a-filtered-listopportunities — design
- **Pattern**: When a read's emptiness drives a side effect (here a background recompute), decide the side effect on unfiltered state (`has_fresh`) and use the filtered result only for serving. Never gate on whether a filter is present, which would suppress legitimate cold or stale revalidation.
- **Evidence**: `services/xstockstrat-analysis/app/handlers/servicer.py` (`_read_opportunity_queue`, branch v); `docs/roadmap/features/365-fix-a-filtered-listopportunities/context.md` Archive Synthesis (D-1, R-2).
- **Rule it implies**: Separate "what to serve" (filtered) from "what to trigger" (unfiltered) in any read with side effects.

### 2026-12-02 — opportunity-live-only-rotation — design
- **Pattern**: When an SQL read orders by window aggregates over a partition, each branch serves rows from a read whose WHERE matches that branch. Post-filtering in Python reorders groups, and mirroring the ORDER BY in Python drifts; a second sequential read is cheaper than either.
- **Evidence**: `docs/roadmap/features/366-opportunity-live-only-rotation/debate.md@a47de0e9:35,54-55` (D-14, R-11, R-12); `services/xstockstrat-analysis/app/repositories/opportunities.py` (`_SORT_ORDER_BY`).
- **Rule it implies**: Filter in SQL before window-ordered output; never filter it afterwards in application code.

### 2026-12-02 — opportunity-live-only-rotation — design
- **Pattern**: To add state to a table whose existing row doubles as a gate (the empty-universe freshness gate), first-insert the gate column with a value that can never suppress the gate, and `ON CONFLICT` update only the new column. `to_timestamp(0)` is tz-aware and decodes cleanly in asyncpg, unlike `'-infinity'`. Pin both properties with a real-PG decode test and a no-clobber test.
- **Evidence**: `services/xstockstrat-analysis/app/repositories/opportunity_compute_state.py` (`write_cursor`); `services/xstockstrat-analysis/tests/test_opportunity_rotation_real_pg.py`; `docs/roadmap/features/366-opportunity-live-only-rotation/debate.md@a47de0e9:34,49`.
- **Rule it implies**: A new column on a gate row must not change the gate's meaning on first insert or on update.

### 2026-12-02 — pipeline-job-graph — design
- **Pattern**: An earlier ledger rule ("no lease on an `instance_count:1` service", insights.md:2112) was safely reversed. Its cited failure, a pre-run lease wedging work for its whole ~1 h hold, is specific to long, unrenewed holds. A short heartbeated lease (45–600 s, renewed every 7.5 s), fenced by a token and reaped on expiry, bounds the wedge to about `lease_seconds` + 10 s, which makes leasing correct once multi-instance is a goal.
- **Evidence**: `docs/roadmap/features/367-pipeline-job-graph/product-spec.md@a47de0e9:146-151`; `context.md@a47de0e9:16-19`; `services/xstockstrat-analysis/docs/pipeline-jobs.md` § Timing.
- **Rule it implies**: When reversing a ledger rule, restate the failure it cited and show that the new mechanism bounds that exact failure. insights.md:2112 still stands for long, unrenewed, single-instance holds.


### 2026-12-02 — symbol-data-stage — reuse
- **Pattern**: Before a spec fixes atomic-unit boundaries, probe-and-revert the risky change one half at a time. In 368, flipping the code default alone panicked the test package, so code and pins had to be one unit; flipping only the seeded value left the guard green, so the two could land apart. The probe produced the unit boundaries and exposed a guard gap in minutes.
- **Evidence**: `docs/roadmap/features/368-symbol-data-stage/context.md@a47de0e9:285-291` (2026-11-28T09:30Z sdd-spec).
- **Rule it implies**: When a spec changes a default or another shared value, run a reverted probe of each half alone and record which guards notice; cut atomic units from that result, not from intuition.

### 2026-12-02 — symbol-data-stage — design
- **Pattern**: When every read RPC has a side effect (marketdata reads mark a symbol warm), a background job gets what it needs from an additive response field on the write it already makes (`BackfillBars.return_bars`, capped at 7 days). That beat a new read RPC or a "no-warm" flag on `GetBars`. Likewise, suppressing a system caller's ledger noise reused the existing SAN-bound `internalCallerAllowlist` grant instead of a new RPC.
- **Evidence**: `docs/roadmap/features/368-symbol-data-stage/debate.md@a47de0e9:70,81,121` (D-48, D-59, R-25); `services/xstockstrat-marketdata/CLAUDE.md` § Data-stage calls.
- **Rule it implies**: Before adding a read path for a background consumer, list the side effects of every existing read; prefer an additive field on the call already being made, and reuse the SAN-bound internal-caller grant for per-caller behaviour switches.

### 2026-12-02 — strategy-eval-projection — design
- **Pattern**: A shadow path that writes immutable rows by reusing a shared live code path found a latent defect in that path during build (374, the sector reset). The defect was fixed as its own bug feature and made a hard merge-before for the shadow feature, instead of diverging from the live path or shipping and fixing later. Parity semantics were kept, and wrong rows were never persisted.
- **Evidence**: `docs/roadmap/features/369-strategy-eval-projection/context.md@a47de0e9` (Steps 19+20 OPEN item; 2026-11-30 decisions, 374 hard merge-before 369); `docs/roadmap/features/merge-order.md` (row 369 ← 374).
- **Rule it implies**: A defect found in a shared path that a new immutable or append-only writer depends on is fixed in its own feature, and that feature merges first.

### 2026-12-02 — fix-sso-review-hardening — design
- **Pattern**: To bind a short-lived transaction (the 600 s link txn) to a session whose tokens rotate, seal a hash of the current refresh token. At start, pre-rotate when the remaining access life is below txn window + refresh threshold, and refuse closed if the configured TTL cannot cover window + threshold. On that request path, middleware rotation also rewrites the forwarded request's cookies so the handler sees the rotated token. This avoided a stable-session-id migration and the 10–20 % false refusals of a plain hash.
- **Evidence**: `docs/roadmap/features/370-fix-sso-review-hardening/context.md@a47de0e9:20-23` (2026-11-28 Decisions); `implementation-spec.md@a47de0e9:90`; `services/xstockstrat-ui/src/lib/ssoTxn.ts`, `src/app/accounts/api/sso/link/route.ts`, `src/middleware.ts`.
- **Rule it implies**: Binding to a rotating credential needs (a) pre-rotation against a computed lower bound, (b) a fail-closed TTL guard and (c) the rotated credential visible to the handler on the same request. State the TTL coupling in the TTL key's docs. This also updates the mechanism described in fails.md:4251 (the forwarded `cookie` header now carries the rotated tokens); that entry's `apiFetch` rule still stands.

### 2026-12-02 — fix-identity-role-enum — design
- **Pattern**: For a Node grpc-js service with no server interceptors, the generated service definition's `responseSerialize`/`requestDeserialize`, fed the handler's real callback output, is exactly the codec grpc-js runs. It gives a decode/encode contract test the same proof as a live transport, with no sockets or PKI.
- **Evidence**: `docs/roadmap/features/371-fix-identity-role-enum/debate.md@a47de0e9:46,83,92` (D-26, O-16, P-1); `@grpc/grpc-js/src/server.ts:517-518`; `services/xstockstrat-identity/src/__tests__/roleWire.test.ts`.
- **Rule it implies**: Use a live socket only when interceptors or transport behaviour are in scope; otherwise assert through the generated service-definition codec and state the equivalence in the design. Refines insights.md:1923 ("needs a live transport"); fails.md:4288 already prescribes the mechanism.

### 2026-12-02 — fix-identity-role-enum — ordering
- **Pattern**: When only the producer of a cross-service wire contract changes, each consumer surface gets a test-kind contract pin against one shared golden file (`scripts/testdata/*-vectors.json`). The pins pass from the start (`N/A-escape`), and the producer's serializer step against the same golden carries the RED. That covered C-14 with no UI or agent code changes; a mutation run against the old bytes is supplementary evidence only.
- **Evidence**: `docs/roadmap/features/371-fix-identity-role-enum/debate.md@a47de0e9:37-38,40` (D-17, D-18, D-20); `context.md@a47de0e9` Steps 8–9 (owner C-14 decision).
- **Rule it implies**: For consumer surfaces that need no code change, pin each one to the shared golden and name the producer step as the RED; Verification must show the pinned cases executed (P-06).

### 2026-12-02 — fix-set-auth-mode-untyped-param — reuse
- **Pattern**: Share a pytest fixture across two independent test trees as a plain module loaded by file path: `importlib.util.spec_from_file_location` in one conftest and the existing `load_script` in the other, registered with a plain assignment (`local_pg = _mod.local_pg`). This avoids packaging, lock changes and per-service copies. `from x import y` after `sys.path.insert` fails ruff I001, and the auto-fix breaks the import.
- **Evidence**: `scripts/local_pg.py`; `scripts/tests/conftest.py`; `services/xstockstrat-analysis/tests/conftest.py`; `docs/patterns/script-tooling.md:38-41`; `docs/roadmap/features/372-fix-set-auth-mode-untyped-param/debate.md@a47de0e9` D-3, R-2, R-5.
- **Rule it implies**: To reuse a test fixture across services or trees, move it once into a path-loaded shared module with its own test and a carve-out line in `script-tooling.md`; never copy it per service (fails.md:2253 rule 3).

### 2026-12-02 — fix-set-auth-mode-untyped-param — design
- **Pattern**: Pin a fixture's "fail under CI, skip locally" contract with a subprocess pytest over a temporary project, using an allowlisted environment and `PYTEST_DISABLE_PLUGIN_AUTOLOAD=1`. Assert `pytest.ExitCode`, the `--junitxml` errors/skipped counts and the fixture's own message prefix, not printed summary strings, which change between pytest versions.
- **Evidence**: `scripts/tests/test_local_pg.py`; `docs/roadmap/features/372-fix-set-auth-mode-untyped-param/debate.md@a47de0e9` D-16, D-25; `context.md@a47de0e9:129,132,138`.
- **Rule it implies**: Assert test-framework outcomes through structured exit codes and reports, never terminal text.


### 2026-12-02 — fix-analysis-virtual-time — reuse
- **Pattern**: When a timing bug's real-world RED is probabilistic (a whole-file flake), build the class under test on a stub that has only the attributes it reads. `VirtualTime` reads only `loop.time()` and `loop._scheduled`, so `SimpleNamespace(time=lambda: 1234.5678, _scheduled=[])` constructs and advances it with no real loop. Then assert the invariant over every window (`zip(seen, seen[12:])`), because the throttle's `checked_at` is taken mid-sequence. That gives a RED on every run. Candidate fixes were measured through a temporary pytest plugin outside the repo, so no tracked file changed before the RED was captured.
- **Evidence**: `services/xstockstrat-analysis/tests/test_data_stage_ensure.py:302-309`; `docs/roadmap/features/373-fix-analysis-virtual-time/implementation-spec.md@a47de0e9:35-51,66-68,98-99`.
- **Rule it implies**: A flake fix needs a deterministic RED built from the minimum stub the code reads; keep the N-run loop as secondary evidence only.

### 2026-12-02 — fix-sector-override-reset — design
- **Pattern**: When a producer resolves an input (sector overrides → concrete params), it returns a fully resolved object with the raw inputs stripped. 374's `apply_sector` kept the overrides on the applied copy, so the live loop's evaluator (`sector_by_bar=None`) resolved them again and reset every applied value to `default_value`. One line at the producer fixed every current and future consumer. The rejected options were passing extra context at each caller (R-1, duplicates the rule) and redefining the consumer's fail-safe default (R-2, weakens it: base `params` 5 vs `default_value` 14). The sibling `variant_definitions` already stripped them (archivist's reading; no session recorded noticing the inconsistency).
- **Evidence**: `services/xstockstrat-analysis/app/services/sector_params.py:102-114`; `docs/roadmap/features/374-fix-sector-override-reset/debate.md@a47de0e9:24,40-41`.
- **Rule it implies**: Fix a half-resolved object at the producer and state "result carries no X" as its contract; never teach each consumer to skip re-resolution.

### 2026-12-02 — fix-sector-override-reset — design
- **Pattern**: Before shipping a decision-logic fix to an edge-triggered loop with restart replay, list the restart residue by where each piece of state comes from. Persisted side state (cooldown rows written under the wrong decisions) survives and can block correct transitions for up to its window (about 2026-12-31 for the 31-day default). Replay-derived state (in-position) is rebuilt from the corrected decisions only, which orphans exits for positions opened on wrong alerts. 374 recorded both as open risks plus a release note, and stated whether an alert storm was possible.
- **Evidence**: `docs/roadmap/features/374-fix-sector-override-reset/design.md@a47de0e9:89-101`; `docs/roadmap/features/374-fix-sector-override-reset/debate.md@a47de0e9:56,65` (P-1).
- **Rule it implies**: Any live-loop behaviour fix records persisted-vs-replayed restart effects in the design's Open Risks and carries an owner-facing instruction into the shipped doc, not only the PR body (374's `sector-overrides.md:25-27` omits the "review positions" instruction). Extends P-03; related to insights.md:1272 and fails.md:1541, which do not cover residue left by a fix.

### 2026-12-02 — fix-indicator-series-sector — ordering
- **Pattern**: 375 stacked on 374 while 374 was editing the shared `tests/test_sector_params.py`. 375 put its regression tests in a new file (`test_indicator_series_sector.py`) that imports the shared fixtures, instead of appending to the shared module, and merged with conflicts only in docs and status files.
- **Evidence**: `docs/roadmap/features/375-fix-indicator-series-sector/context.md@a47de0e9:50,81` (S-1); `services/xstockstrat-analysis/tests/test_indicator_series_sector.py`.
- **Rule it implies**: Parallel or stacked features touching one service add their tests in a feature-owned file that imports the shared fixtures (C-13), not in a module a sibling is editing.

### 2026-12-02 — fix-marketdata-doc-drift — design
- **Pattern**: A "Resolved" or audit record dated the day the fix lands must not be checked against a date literal fixed at design time, because execute can run on a later day. 376 dated the record with `date -u` at edit time and made the check self-anchored: exactly one bullet in the section matches the date pattern plus the feature's unique tokens, its date is at or after a floor, and it equals `date -u` only inside the executing step. Rejected: storing the date as a pass input (stateful, two rules) and `git log %cs` (moves on unrelated edits).
- **Evidence**: `docs/roadmap/features/376-fix-marketdata-doc-drift/debate.md@a47de0e9:33,48-49,68`; `docs/roadmap/features/376-fix-marketdata-doc-drift/implementation-spec.md@a47de0e9:193-206,224-227`.
- **Rule it implies**: Verification for dated records uses a floor plus an in-step equality, never a design-time date literal or stored state.

### 2026-12-02 — fix-marketdata-doc-drift — design
- **Pattern**: When a fix moves a row from a findings table to a "Resolved" bullet, a "0 hits" check for the row text defeats itself if the new bullet reuses that text, and so does action text shared by sibling rows ("Fix the comment"). 376 bounded the grep to the source section with prefix-matched headings, forbade the new record from reusing the row title, and made the wording check case-insensitive (`grep -ciE`, so "Removed"/"Not stored" cannot slip past).
- **Evidence**: `docs/roadmap/features/376-fix-marketdata-doc-drift/recon.md@a47de0e9:52`; `docs/roadmap/features/376-fix-marketdata-doc-drift/debate.md@a47de0e9:25,27,31,34` (D-5, D-7, D-11, D-14).
- **Rule it implies**: Text-absence checks are section-bounded, case-insensitive and anchored on unique row text, and the replacement record must not contain that text.

### 2026-12-02 — fix-marketdata-doc-drift — design
- **Pattern**: A stale comment inside an applied migration is resolved by leave-and-record: a "historical and superseded, kept because of F-01" note in the paragraph agents read first (the service CLAUDE.md), worded against the durable rule ("not part of the stored set", not "removed"). This beat a `COMMENT ON` migration (needs DBA approval, out of proportion) and a note in a constitution cell (read less often, dilutes a binding rule).
- **Evidence**: `docs/roadmap/features/376-fix-marketdata-doc-drift/debate.md@a47de0e9:21-22,41-44`; `services/xstockstrat-marketdata/CLAUDE.md:17`.
- **Rule it implies**: Drift in an applied migration's comment is recorded in the service CLAUDE.md, never edited in place (reinforces F-01; no new ID).

### 2026-12-02 — fix-edgar-fundamentals-have — design
- **Pattern**: 377 added rank-2 fallback XBRL tags under existing quantities and put the new guard (us-gaap taxonomy only) on the fallback entries alone. Widening it to every entry would have silently dropped a working population (BMO's IFRS CAD rows, then ErrFreshEmpty). Rank and guard come from one set, and every pick site compares through one comparator taking named-struct arguments, because positional (rank, time) arguments still compile when swapped. The v4 re-derive is safe for 348's filer guard: primary tags keep rank 1 and the guard passes on any single match, so fallbacks can add matches but never remove one (the one exception is a bounded anchor move).
- **Evidence**: `docs/roadmap/features/377-fix-edgar-fundamentals-have/debate.md@a47de0e9:20-25,40`; `docs/roadmap/features/377-fix-edgar-fundamentals-have/design.md@a47de0e9:125,150`; `services/xstockstrat-marketdata/internal/edgar/edgar_client.go:213-214,260-266,460`.
- **Rule it implies**: Scope a new filter to the entries it was introduced for, and centralize precedence in one typed comparator (reinforces C-18; no new ID).

### 2026-12-02 — fix-notify-streamalerts-and — design
- **Pattern**: An owner-scoped mutation is one UPDATE that carries the read path's visibility predicate (`… AND (target_user_id = $1 OR target_user_id IS NULL)`), runs after a regex guard on the UUID id, and treats `(rowCount ?? 0) === 0` as NOT_FOUND. That hides existence with no SELECT race and fails closed if a driver or stub omits `rowCount`. 378 proved it with a capturing pool (SQL text plus `params[0]` = the header identity) and a stub with no `rowCount` that must return code 5.
- **Evidence**: `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts#acknowledgeAlert`; `services/xstockstrat-notify/src/__tests__/notifyServiceImpl.test.ts` (`describe('acknowledgeAlert (feature 378)')`); `docs/roadmap/features/378-fix-notify-streamalerts-and/debate.md@a47de0e9:21,25,36,39` (D-3, D-7, R-3, R-6).
- **Rule it implies**: An owner-scoped write tests `(rowCount ?? 0)` and includes a pool stub without `rowCount`; never use a mock pool that lacks it. Complements insights.md:1868 (uniform deny). No test has yet run the predicate UPDATE against real Postgres (378 O-3).

### 2026-12-02 — fix-notify-streamalerts-and — ordering
- **Pattern**: 378 put the proto `[deprecated = true]` step first because every consumer of the field is a TS package with no deprecation lint rule, and `tsc` does not error on `@deprecated`. insights.md:4990's "deprecate after removing the readers" applies where staticcheck SA1019 (Go) is in play. Caveat: in the batch worktree the local consumer lint and typecheck resolved the main checkout's stubs, not the regenerated ones (fails.md:4161), so the order was never really exercised locally; CI `proto-freshness` was the real gate.
- **Evidence**: `docs/roadmap/features/378-fix-notify-streamalerts-and/implementation-spec.md@a47de0e9:18-21,90,525`; `docs/roadmap/features/378-fix-notify-streamalerts-and/context.md@a47de0e9:125,130`.
- **Rule it implies**: Choose the proto-deprecation step's position from the consumer linters' config (SA1019 or not), not by habit, and name the gate that actually sees the regenerated stubs.

### 2026-12-02 — fix-trading-broker-accounts — design
- **Pattern**: A "sole resource" fallback that adopts the only pool entry for an unresolved key must tell "unknown key" (legacy or default, which adopts) apart from "known but excluded" (inactive, OFFLINE or skipped, which is skipped). 379 does it with an existence lookup that has three verdicts: `ErrNoRows` adopts, a row skips, any other error skips (fail closed). The lookup runs only when the fallback would fire (a 1-entry pool and an unpooled order), once per distinct id per tick, after every lock is released, under one batch deadline from the existing timeout key, with a tick-local map and no cache. Skips count toward neither polled nor failed. The guard sits at the consumer, not the loader, because runtime `DeregisterBrokerAccountSvc` bypasses hydration (R-4). Accepted cost: a legacy `alpaca-default` order in a 1-account pool costs one primary-key lookup every tick, with no negative cache (O-3).
- **Evidence**: `services/xstockstrat-trading/internal/service/trading.go:1881-1947`; `docs/roadmap/features/379-fix-trading-broker-accounts/debate.md@a47de0e9:19-28,35-42,51` (D-1, D-3, D-6, D-7; R-2, R-4, R-5, R-7, R-8; O-3).
- **Rule it implies**: Never let "absent from the in-memory pool" stand for "has no account". Guard the fallback at the consumer and gate the extra I/O so the common path makes zero calls, proved by a counting fake.

### 2026-12-02 — fix-trading-broker-accounts — migration
- **Pattern**: For an irreversible data-cleanup migration with a no-op down (013), a read-only id capture per environment, taken before apply and recorded in `context.md`, is the rollback source. It gates the merge that ships the migration to each environment, not the commit. An unreachable environment records `not captured — <reason>`, which blocks only its named merge; an environment with no instance records `not applicable` with the operator's statement. The down's comment points at the capture section.
- **Evidence**: `docs/roadmap/features/379-fix-trading-broker-accounts/debate.md@a47de0e9:22` (D-4); `docs/roadmap/features/379-fix-trading-broker-accounts/implementation-spec.md@a47de0e9:61-69`; `docs/roadmap/features/379-fix-trading-broker-accounts/context.md@a47de0e9:126-137,279-286` (kept as § "Pre-migration id capture (D-4)" in the archived context.md); `services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.down.sql:3`.
- **Rule it implies**: A no-op-down data migration ships only with a per-environment pre-apply id capture and a rollback `UPDATE`, recorded where the down's comment points, and that record must survive archival. Extends insights.md:4701, which covers only the down.

### 2026-12-02 — fix-histogram-buckets-wrong — design
- **Pattern**: 380 chose histogram bucket edges from measured data instead of a generic ladder. It put an edge just above each live per-host mean (0.0005 and 0.001 for a 0.0003 s mean, 0.75 for a 0.65 s mean), placed the configured hard bound and one edge past it (timeout + grace = 10 s, so `10` and `15`), and treated a sleep cadence as distinct from a duration cap, since a cadence is not a limit. Each guarded service carries a test that fails when any `unit="s"` histogram has no explicit buckets; in Go and Node that needed a small constructor-side registry. Wrapper-level enforcement (refusing a bucketless seconds histogram) was rejected as beyond the approved minimum, so a histogram built outside the wrapper is invisible to the guard.
- **Evidence**: `docs/roadmap/features/380-fix-histogram-buckets-wrong/design.md@a47de0e9:20-29,69`; `docs/roadmap/features/380-fix-histogram-buckets-wrong/debate.md@a47de0e9:67-72`; `services/xstockstrat-marketdata/internal/telemetry/otel.go:213-225`; `services/xstockstrat-identity/src/telemetry.ts:311`; `docs/patterns/observability.md:24-28`.
- **Rule it implies**: A new histogram declares its unit's bucket list explicitly, with edges derived from measured means and configured bounds, and each service enumerates its histograms in a test that fails on a default-bucket seconds histogram.

### 2026-12-02 — fix-live-loop-evaluates — design
- **Pattern**: To bound a `grpc.aio` call so the server frees its work, pass `timeout=` (a real deadline). `asyncio.wait_for` cancels only the client, so the server's `context.time_remaining()` clamp never fires and its sandbox slot stays held until the thread ends. 382 scoped the deadline to one caller with an opt-in constructor keyword (`call_timeout_s`, default `None` sends no `timeout` kwarg at all), so every other caller and every fixed-signature test fake stayed byte-identical, and kept `wait_for` only as an outer backstop for calls that carry no deadline.
- **Evidence**: `docs/roadmap/features/382-fix-live-loop-evaluates/debate.md@a47de0e9` (O-17, D-11 corrected, D-17, P-3); `services/xstockstrat-indicators/app/handlers/servicer.py:320-328`; `services/xstockstrat-analysis/app/services/evaluator.py` (`call_timeout_s`).
- **Rule it implies**: Bound a gRPC call with a real deadline derived from the callee's own measured limits; a client-side `wait_for` never frees callee resources. The gRPC sibling of insights.md:3837 (asyncpg); PLAT candidate.

### 2026-12-02 — fix-live-loop-evaluates — design
- **Pattern**: When a legacy path must reach parity with a new path (381 will measure the live loop against 369's projection), align the legacy path's admission cutoff to the new path's real gate, here the data-stage run's `done_at`, not just its data source. "Same closed-session source" was not "same cutoff" (D-15 → D-23). The literal `time > day_start` rule would also have kept the bar it meant to drop, because daily bars are stamped at `day_start`, so the shipped `ClosedBarCutoff` uses an exclusive `keep_before` bound.
- **Evidence**: `docs/roadmap/features/382-fix-live-loop-evaluates/debate.md@a47de0e9` (D-15, D-23); `docs/roadmap/features/382-fix-live-loop-evaluates/implementation-spec.md@a47de0e9` (S-1); `services/xstockstrat-analysis/app/engine/live_loop.py` (`ClosedBarCutoff`).
- **Rule it implies**: For a time cutoff over bucket-stamped bars, state where the stamp sits in its interval before writing the comparison, and prefer an exclusive upper bound; a parity baseline aligns cutoffs, not only sources.

### 2026-12-09 — eval-parity-comparator-alignment — execute
- **Pattern**: When a parity check recomputes a stored projection later, have the projection store a per-series digest of the inputs it read, and the recompute return the digest of its own inputs. Compare first, then bucket only a mismatch whose digests differ as `not_comparable` and redraw it. A digest-equal mismatch stays a behaviour difference, and a row with no digest is compared as before and counted. This replaced timing heuristics with a check that cannot misattribute a real defect.
- **Evidence**: `services/xstockstrat-analysis/app/jobs/evaluation_inputs.py` (`input_identity`, `IDENTITY_KEY`); `services/xstockstrat-analysis/app/jobs/evaluation_legacy_readiness.py` (`identity_diff`, `Redraw("bar")`); `docs/roadmap/features/387-eval-parity-comparator-alignment/design.md` (D-6/D-7/D-10/D-12); `tests/test_evaluation_legacy_readiness.py::test_ac12_a_close_upserted_after_evaluation_is_bar_on_the_real_port`.
- **Rule it implies**: A parity mismatch is classified by evidence carried with both sides, never inferred from when the data might have changed. Hash in received order with `float.hex()` so equal inputs always hash alike.

### 2026-12-24 — ui-sveltekit-tenant-kit — design
- **Pattern**: Each adversarial round was told to read the framework's installed source and cite `path:line` instead of arguing from memory, and each later round was given a different job (semantics, then verification of the fixes, then a completeness audit of every page, handler, form, module and test file). Blockers went 5, 2, 0, 0, 0; the audit round found the gaps the semantic rounds could not (a metric recording 500 on success, a sheet losing its config scope, a `load` that would mark an alert read on hover).
- **Evidence**: `docs/roadmap/features/391-ui-sveltekit-tenant-kit/debate.md` rounds 2 to 5.
- **Rule it implies**: For a framework migration, give the adversary the framework's source to cite, and make one round an inventory audit against the old code rather than another reading of the design.

### 2026-12-24 — ui-sveltekit-tenant-kit — execute
- **Pattern**: A rewrite of 40 pages was ported in parallel, one git worktree per segment, each with its own install and its browser runs in its own network namespace (so every tree binds the same ports). What made the branches merge with two small conflicts was the order: the shell, the shared components, every data hook and one fully tested reference set of pages (list, row menu, forms in sheets) landed first, and one written brief named which files were shared and not to be touched. The cross-cutting sweeps (navigation reachability, axe in both themes, the 44 px layout floor) were written before the pages were merged and found defects in the shared parts on their first run.
- **Evidence**: `docs/roadmap/features/391-ui-sveltekit-tenant-kit/implementation-spec.md` (Deviation Log); `services/xstockstrat-ui/e2e/{nav-reachability,a11y,targets}.spec.ts`, `services/xstockstrat-ui/e2e/helpers/pages.ts`; `services/xstockstrat-ui/src/routes/(app)/(workspace)/trader/orders/`.
- **Rule it implies**: Before fanning a port out, land the shared layer and one reference slice with its tests, write down the shared files, and write the whole-app sweeps first; run the repository's own guards again on the merged tree, since each branch passing alone does not show the merge does.

### 2026-12-24 — live-paper-any-environment — reuse
- **Pattern**: When an RPC starts work that outlives the request (a detached sync, a background tick), test it inside a `testing/synctest` bubble: `synctest.Wait()` returns when that work has finished or is durably blocked, so "ran once", "still waiting after the RPC returned" and "never started" are asserted without sleeps or polling.
- **Evidence**: `services/xstockstrat-trading/internal/service/trading_register_sync_test.go`; `services/xstockstrat-trading/internal/service/trading_watchdog_restart_test.go`; `docs/roadmap/features/390-live-paper-any-environment/context.md` (Steps 20 and 22).
- **Rule it implies**: A test of detached work asserts on "the background work is done", never on elapsed time; and such work must not read a process-wide value a later test swaps (`http.DefaultTransport`).

### 2026-12-25 — ledger-go-port — design
- **Pattern**: A language port was specified as "identical behavior" plus a **closed, lettered list of deliberate differences** (FR-10 (a)–(v)). Every difference found later had to take a letter through the Deviation Log or be treated as a defect of the port, and the parity test binds each letter to the response fields it may change. The list grew from 17 to 22 entries during execution; none arrived silently.
- **Evidence**: `docs/roadmap/features/393-ledger-go-port/product-spec.md` (FR-10), `debate.md` (D-16, D-17), `implementation-spec.md` (Deviation Log DEV-1, DEV-3, DEV-4); `services/xstockstrat-ledger/internal/service/golden_compare_test.go`.
- **Rule it implies**: For a rewrite, write the allowed differences as an enumerated closed set before coding, and make the parity test reject any difference without a letter.

### 2026-12-25 — ledger-go-port — reuse
- **Pattern**: Parity was proven by **golden transcripts recorded from the old implementation before its sources were deleted** and replayed against the new one in the real-database CI job. What makes a recording replayable on an append-only table and a shared database: a per-run `{{run}}` token in every key, user and idempotency key; `$id/$seq/$rec` symbols instead of literal ids, sequences and timestamps; every read scoped by a run-namespaced filter; explicit timestamps for anything a window depends on. The recorder shares the comparator's normalization and is never committed.
- **Evidence**: `services/xstockstrat-ledger/internal/testdata/golden/{main,export_disabled}.json`, `internal/service/golden_dbtest_test.go`; `docs/roadmap/features/393-ledger-go-port/implementation-spec.md` Step 11.
- **Rule it implies**: Record the old service's wire behavior as normalized transcripts while it still runs; expected values that come from the old runtime (timestamp rounding, JSON text, wire bytes) are generated by running it, never written by hand.

### 2026-12-25 — ledger-go-port — ordering
- **Pattern**: The Go service was built **beside** the old sources in the same directory, one package pair (code + tests) per commit, with the old service still deployed and CI-covered; one atomic unit then removed the old sources and switched Dockerfile, compose files, CI, lockfile, registries and the guards that key on the language. A traceability table gave every old test case a disposition (`ported` / `changed:<letter>` / `not-applicable:<reason>`), and writing it honestly found 11 cases no new test covered.
- **Evidence**: `docs/roadmap/features/393-ledger-go-port/implementation-spec.md` (Steps 1–15), `ported-cases.tsv`, `context.md` § Ported-case dispositions.
- **Rule it implies**: Port bottom-up beside the old code, cut over atomically, and account for every old test case by name before deleting it.

### 2026-12-25 — ledger-go-port — perf
- **Pattern**: The container memory limit was chosen by a **pass line fixed before measuring** (worst-case load: concurrent full replays, an export, a stalled subscriber, appends) and then confirmed inside a container at that limit. The measurement showed `GOMEMLIMIT` never binding and ~21 MiB of the resident peak being the file-backed binary — facts a guess would have missed — and the rule selected 128 MiB where the hoped-for 96 MiB missed by 0.2 MiB.
- **Evidence**: `docs/roadmap/features/393-ledger-go-port/debate.md` (D-18), `context.md` (Step 13 table, Step 14 in-container run); `deploy/homelab/render-assert.jq` (ledger assertion).
- **Rule it implies**: Decide a resource limit with a numeric rule written before the run, apply it as written, and assert the chosen value in the deploy oracle.

### 2026-12-25 — ingest-go-port — design
- **Pattern**: One Go harness both **recorded and replayed** the golden transcripts: it serves scripted peers (marketdata, ledger, notify, config, an MCP server), runs the steps, and dumps answers, peer calls and rows; only the subject differs (the old service in a child process, or the new one). A difference can then only come from the subject, and each accepted one is stored beside the recorded value with the letter of the spec's closed list, checked by a test. It also recorded defects of the old service nobody had looked for (a restart loses the chunk in flight and the job still reports COMPLETED).
- **Evidence**: `services/xstockstrat-ingest/internal/testdata/golden/cancel_and_restart.json`; `docs/roadmap/features/397-ingest-go-port/implementation-spec.md` (Deviation Log DEV-5); `docs/reports/2026-12-25-ingest-resume-skips-chunk-left-running-defect.md`.
- **Rule it implies**: For a language port, script the peers once and run both implementations under the same harness; include a restart in the middle of work.

### 2026-12-25 — notify-go-port — testing
- **Pattern**: Matching the old test cases one by one did not catch a broken durable rule: the case "wrong CA is rejected with a verification error" was marked ported by a package test, while the running service logged `database unavailable` at boot. Re-reading each `@AC-*` scenario against what the built process prints, while editing the suite, found it.
- **Evidence**: `docs/sdd/business-rules/platform.feature` (`@AC-2 @feature-266`), `services/xstockstrat-notify/cmd/server/main_test.go#TestBoot_UntrustedDatabaseCertificateIsNamed`, feature 395 `context.md`.
- **Rule it implies**: In a port, check every PRESERVE scenario at the level its `Then` observes (process output, wire, database), not at the level of the nearest unit test.

### 2026-12-25 — notify-go-port — perf
- **Pattern**: A runtime change lowered idle memory but not the container limit. The limit follows the worst case, which here is data the service must hold (alerts queued for stalled subscribers, large outbound bodies), not the runtime. The pass line fixed beforehand selected the old limit, and it was kept.
- **Evidence**: feature 395 `context.md` (step 25 table), `design.md` § Memory measurement, `deploy/homelab/render-assert.jq`.
- **Rule it implies**: Estimate the bounded queues and body sizes first; they, not the language, decide whether a port can lower `mem_limit`.

### 2026-12-25 — config-go-port — design
- **Pattern**: Before debating a language port, the old service was **run and probed at its edges** (unparseable and out-of-range values, padded and duplicated headers, malformed bytes, a failing stream) with clients in both runtimes. The probes found wire behavior no reading of the source shows — a deprecated enum sent as `-1`, one bad `int` row failing the whole response, header fields dropped by the HTTP/2 layer, a stream ended without a status — and each became a settled decision or a lettered difference instead of an execution-time surprise.
- **Evidence**: `docs/roadmap/features/396-config-go-port/recon.md` (§ Node runtime facts 1–11), `debate.md` (D-4, D-5, D-8, D-12).
- **Rule it implies**: For a rewrite, measure the old implementation's wire behavior at its input edges during recon, with a client written in the *new* runtime as well as the old one; treat source reading as a hypothesis until a probe confirms it.
