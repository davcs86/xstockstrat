# SDD Ledger — Fails

Cross-feature memory of **mistakes that recurred**: a wrong assumption, a duplication that slipped
through, a migration/config/header misstep, scope creep. The point is to stop the *same* mistake
from happening a third time — a recurring entry here is a candidate for promotion into a binding
Constitution rule (`docs/sdd/constitution.md`).

**Read** at the front of the pipeline — `/sdd-story` (boot), `/sdd-design` (recon grounds risks;
the grilling adversary cites past fails), `/sdd-spec` (governance read) — so a new feature avoids a
known trap.
**Written** by `/sdd-execute` at deviation-handling when a deviation reveals a mistake that has (or
could) recur. This is the durable arm of Constitution **P-03** (no silent deviation — a recurring
ambiguity is logged here).

## Rules

- **Append newest-at-bottom; periodic lossless curation permitted.** New entries are still appended at the bottom (newest last). A periodic curation pass MAY merge duplicate/near-duplicate entries, normalize categories, and compress superseded entries — but only when every distinct lesson, every distinct piece of evidence, and a `- **Merged from**: …` provenance line are preserved. Curation is destructive-but-lossless; it never drops a unique lesson or citation.
- **One entry, one mistake.** Keep it scannable.
- **Cite evidence.** Point to the deviation, `path:line`, PR, or step.
- **Categories:** `assumption` · `duplication` · `migration` · `config` · `header` · `scope-creep`.

## Schema

```markdown

### <ISO date> — <feature-slug> — <category>
- **Mistake**: <what went wrong and how it recurred>
- **Evidence**: <path:line or PR/step/deviation ref>
- **Rule it implies**: <one line; if it should become binding, propose a Constitution ID>
```

---

<!-- Append entries below. Newest at the bottom. -->

> Curated 2026-09-03: normalized ~49 category labels to the canonical set (`assumptions`→`assumption`; and `test-coverage`/`test-infra`/`correctness`/`ci`/`design`/`execute (Step N)`/`testing (design-caught)`/`build (…)`/`canvas charting rejects oklch tokens` and other description-slot categories → the nearest canonical category, with the descriptive detail already present in each entry body); merged 1 duplicate cluster (the 2026-08-10 shadcn-sidebar pair, where the second entry explicitly "corrects the entry immediately above, same session"); reformatted 1 malformed `##` heading to a `###` schema entry; compressed 0 superseded entries. Lossless — every distinct lesson, evidence citation, and provenance retained. Entry count: 246→246 `### ` headings (the one merge, −1, is offset by promoting the one `##`-level entry to `###`, +1); distinct dated entries 250→249.

### 2026-07-01 — 056-open-positions-ui — duplication
- **Mistake**: Two read paths surface a position's mark-to-market (portfolio `ListPositions` for the Positions table, `ListPortfolios` for the portfolio card). A later feature added the broker's authoritative valuation only to the `ListPortfolios` path (`buildAccountPortfolio` + migrations 005/006); `ListPositions` kept unconditionally recomputing from marketdata mid-quotes, so the Positions table silently disagreed with the broker. 056's own `context.md:59` even documented "Service `ListPositions` does not enrich" as accepted at the time — nobody owned bringing the second path to parity when valuation was added elsewhere.
- **Evidence**: `services/xstockstrat-portfolio/internal/repository/portfolio_repo.go` `ListPositions` (omitted the broker columns); `internal/service/portfolio_service.go` `ListPositions` vs `buildAccountPortfolio`; PR #735.
- **Rule it implies**: **C-10(b)** — a displayed value with an authoritative source must be surfaced by *every* RPC/read path that exposes it, with a parity test across paths.

### 2026-08-09 — shadcn-migration-high-confidence — assumption
- **Mistake**: shadcn's `Breadcrumb`/`BreadcrumbPage` primitive collided with `getByRole`/`getByLabel`
  Playwright locators **twice** in the same feature, each time only caught by a *later* step's
  verification, not the wiring step's own targeted run: (1) the page-level `Breadcrumb`'s default
  `aria-label="breadcrumb"` (lowercase) case-insensitively substring-matched the shell's own
  `aria-label="Breadcrumb"` landmark under `getByLabel`, ambiguating `nav-reachability.spec.ts`
  (caught 2 steps later); (2) `BreadcrumbPage`'s built-in `role="link"` on the current-page crumb
  collided with a real, working nav `Link` of the same accessible name elsewhere on the same page,
  ambiguating an unrelated spec (`backfills.spec.ts`) under `getByRole('link', ...)` (only caught by
  the feature's full-suite closing gate, not any single step). Both are inherent to the primitive
  (not a caller mistake) — every future page that wires a `Breadcrumb` alongside an existing
  labeled/linked nav region risks the same collision, and a step's own narrowly-scoped `-g` e2e run
  will not reliably catch it.
- **Evidence**: feature 120 Deviation Log, Step 28 and Step 35 entries; `docs/roadmap/features/120-shadcn-migration-high-confidence/context.md` Steps 26/28/35.
- **Rule it implies**: when wiring `Breadcrumb` (or any primitive with a built-in implicit role/label
  on a "current"/"active" state — `BreadcrumbPage`'s `role="link"` is the concrete instance so far),
  grep the e2e suite for `getByRole`/`getByLabel` locators matching the same page's other visible
  labels/links *before* declaring the step's e2e risk "none," not just the FR-cited file's own specs
  — and run at least once against a broader `-g` scope (or the full suite) before marking such a step
  done, since the collision surfaces on a *different* spec than the one testing the changed component.
  Relevant to sibling features 121/122/123 (same primitive set, same shell).

### 2026-08-08 — shadcn-migration-medium/low/custom-composites (121/122/123) — assumption
- **Mistake**: Three `/sdd-design` sessions for sibling features were delegated to independently-spawned `general-purpose` subagents in parallel, on the assumption they would have the same tool access as a top-level orchestrator (`Task`/`AskUserQuestion`, per the SDD skill's own P-01/P-02/P-04 requirements). All three reported — correctly and prominently, not silently — that neither tool was available in their execution environment, so each self-ran both the proposer and adversary debate roles internally and self-decided every genuine architecture fork (121's Navigation Menu keep-vs-replace, 122's Form-library scope, 123's chart-library and Questionnaire shell-vs-restructure decisions) instead of running real adversarial debate + a live human gate. When the orchestrating session then surfaced all four forks to the actual user, 3 of 4 self-reasoned recommendations were overridden — confirming the self-run debates, while well-evidenced, converged on different answers than a real human gate produced.
- **Evidence**: `docs/roadmap/features/121-shadcn-migration-medium-confidence/design.md` § Process Note; `docs/roadmap/features/122-shadcn-migration-low-confidence/design.md` header note; `docs/roadmap/features/123-shadcn-migration-custom-composites/design.md` header note — all three dated 2026-08-08.
- **Rule it implies**: a nested subagent (one spawned by another subagent, rather than by the top-level orchestrator) cannot assume it has `Task` (further subagent-spawning) or `AskUserQuestion` tool access even when its agent type nominally grants "all tools." Before delegating an entire `/sdd-design` (or any skill requiring P-04 human gating) to a parallel subagent, the orchestrator must either (a) keep the design phase's genuine architecture-fork decisions and final approval gate at its own level (only delegating recon/mechanical work to the subagent), or (b) explicitly verify the subagent's tool access first and treat any self-run gate as provisional, surfacing every fork to the real user before treating the subagent's output as final — never as a substitute for the live gate.

### 2026-07-01 — 060-screener-engine — assumption
- **Mistake**: Features that add a UI page (058 watchlists, 060 screener) assumed shipping the route + BFF + backend was enough; neither spec mentioned the shared nav, so the pages existed but were unreachable from the sidebar (`PLATFORM_SUBNAV`). The nav is a horizontal surface owned by feature 045, and vertically-scoped feature specs never listed registering into it — and no test asserted nav reachability.
- **Evidence**: `services/xstockstrat-ui/src/components/shared/PlatformHeader.tsx` `PLATFORM_SUBNAV` (missing `screener`/`watchlists`); 058/060 specs contain no `PLATFORM_SUBNAV`/nav reference; PR #735.
- **Rule it implies**: **C-10(a)** — a new UI page/route must be registered in the shared nav with a nav-reachability test.

### 2026-07-01 — 063-fundamentals-scoring-model — assumption
- **Mistake**: The seeded `author="system"` fundamentals formula (depended on by feature 062 via `analysis.fundsignal.scoring_formula_id`) had no protection: `UpdateFormula`/`DeleteFormula` only checked author-match-or-admin, so any admin could edit/delete it and the UI showed full Save/Delete. The spec assumed ordinary author-ownership was sufficient for a shared seeded resource, and introduced the `"system"` sentinel ad hoc ("no system-author convention existed before this feature") without a governance entry.
- **Evidence**: `services/xstockstrat-indicators/app/handlers/servicer.py` `UpdateFormula`/`DeleteFormula`; `app/formulas/fundamentals_value_quality.py` (`AUTHOR = "system"`); 062/063 specs have no read-only/immutability requirement; PR #735.
- **Rule it implies**: **C-10(c)** — a seeded/shared resource another service depends on must be protected from mutation (RPC guard + read-only UI), and any new ownership sentinel recorded as a convention.

### 2026-07-21 — fix-custom-formula-allnone — assumption
- **Mistake**: Design round 3 initially scoped Option A (append `NO_TRADE_REASON_FORMULA_ERROR` to a `NoTradeReason` enum) as "analysis + proto only," treating the UI as a later `/sdd-spec` check. But the frontend maps the enum with an **exhaustive** `Record<NoTradeReason, string>` (`services/xstockstrat-ui/.../BacktestDiagnostics.tsx:18-25`), so regenerating the TS stub with the new value makes `tsc`/`pnpm build` **fail** until the map gains the key — the enum addition hard-couples to a UI edit in the *same* PR. Caught by the design-adversary before implementation, not in CI. Same "shipped the producer, forgot the shared consumer" shape as the 056/060 entries, specialized to proto-enum→TS-exhaustive-map.
- **Evidence**: `packages/proto/analysis/v1/analysis.proto` `NoTradeReason`; `services/xstockstrat-ui/.../BacktestDiagnostics.tsx:18-25` (exhaustive `Record`); feature 067 design.md § UI, context.md round-3.
- **Rule it implies**: **C-10(a/d)** — appending a proto enum value is not "backend-only": grep every exhaustive `Record<Enum, …>` / switch over that enum in TS/Go/Python consumers and update them (with a build/reachability test) in the same feature. Verify with a frontend build in the proto step's paired check.

### 2026-07-21 — fix-custom-formula-allnone — assumption
- **Mistake**: The design specified "normalize `NaN`/`Inf`→`None` and pass an all-`NaN` `len==n` series through as legitimate warm-up." But `google.protobuf.json_format.MessageToDict` (protobuf 6.33.x — the canonical decode used by BOTH `screener.py:261` and the new `evaluator.py` fix) **raises `ValueError` on a `NaN`/`Inf` number_value** ("Fail to serialize NaN for Value.number_value"), so a `NaN` in the response `Struct` can never round-trip; normalization can't run after it. Only surfaced when the paired unit test fed a `NaN` through a real `Struct` and the decode threw. The realistic, JSON-serializable warm-up representation is a `null` (Python `None`) element, which decodes cleanly.
- **Evidence**: `services/xstockstrat-analysis/app/services/evaluator.py` `_compute_component` (`try: MessageToDict(...) except ValueError → raise FormulaExecutionError`); tests `test_nan_output_raises` / `test_all_null_len_n_passes_through_as_warmup`; feature 067 implementation-spec.md Deviation D-1.
- **Rule it implies**: **P-03** — when a design says "decode a protobuf `Struct` and normalize non-finite values," verify the *decoder's* contract first: `MessageToDict`/`json_format` reject `NaN`/`Inf` outright. Model warm-up/absent values as `null`, and treat a genuinely non-finite series as out-of-contract (surface it, don't assume post-decode normalization can catch it).

### 2026-07-27 — 072-backtest-result-attachment — assumption
- **Mistake**: Recorded, in two places, that `BacktestResult.profit_factor` "is legitimately `inf` on
  no-loss runs" — and designed on it. It cannot be. The producer clamps:
  `(gross_profit / gross_loss) if gross_loss > 0 else (1.0 if gross_profit == 0 else 999.0)`, and the
  `<2`-equity-point path returns `1.0`. A green test has pinned `999.0` the whole time. Extending the
  check, **no `double` in `BacktestResult` is reachable as non-finite**. The belief entered via
  feature 068 and was inherited by 072 three rounds later, where it nearly shipped a false
  `"profit_factor": "Infinity"` contract onto `docs/runbooks/mcp-tools.md` — a shared consumer
  surface (the C-10 shape, in documentation form). The **true half survives**: `MessageToDict` really
  does map non-finite doubles to `'NaN'`/`'Infinity'` and int64 to a **string**, and that is still
  what rejected CSV as an attachment format — but the reachable instances are
  `CoverageGap.bars_have`/`bars_need` (`int64`, in the summary) and `volume` (in the attachment),
  never `profit_factor`.
- **Evidence**: `services/xstockstrat-analysis/app/handlers/servicer.py:2202-2208`, `:2176-2183`,
  `:321`, `:2187`, `:2195`; `services/xstockstrat-analysis/tests/test_analysis_helpers.py:77-82`;
  `packages/proto/analysis/v1/analysis.proto:55-56,73`. **Supersedes the producer claim in**
  `insights.md` 2026-07-21 (feature 068, "`profit_factor` is legitimately `inf` on no-loss runs") and
  the `profit_factor → 'Infinity'` example in `insights.md` 2026-07-27 (072 design). Those entries
  stay as written — the ledger is append-only — and their other content remains valid.
- **Rule it implies**: extends **P-03** — *a serializer-contract demonstration is not a
  producer-contract claim*. Executing `MessageToDict` on a hand-built proto proves what the
  serializer does with a value; it proves nothing about whether anything ever produces that value.
  Before writing "field X is legitimately Y" into cross-feature memory, grep the producer's
  assignment — the ledger is append-only, so a wrong entry is load-bearing forever.

### 2026-07-29 — 074-fix-config-write-authz — assumption
- **Mistake**: A test suite that reports `pass` while executing **zero assertions** was trusted as
  coverage. `xstockstrat-config`'s two unit files each wrap their import in
  `try { await import('../x.js') } catch {}` and then early-`return` from every case when the import
  failed — a *passing* skip. `pnpm test` printed "7 tests, 7 pass, 0 skipped" while asserting
  nothing. Three independent blockers all landed in that silent catch: a `.js` specifier for a `.ts`
  source (`ERR_MODULE_NOT_FOUND`), a TS **parameter property** (`constructor(private readonly pool)`)
  that `--experimental-strip-types` cannot compile (`ERR_UNSUPPORTED_TYPESCRIPT_SYNTAX`), and
  extensionless relative imports once Node reparses the file as ESM. Run against compiled output the
  real state appeared: 1 of 2 cases **fails** (stale numeric-enum expectation vs `stringEnums=true`)
  and the other file **hangs** (its case constructs a live `ConfigWatcher` that dials and retries).
  Recurrence shape: same family as 2026-07-27 (072) — a demonstration was accepted as evidence
  without checking that the thing under test was ever actually reached.
- **Evidence**: `services/xstockstrat-config/src/__tests__/configServiceImpl.test.ts:15-22,36,66`;
  `configWatcher.test.ts:24-31`; `services/xstockstrat-config/src/grpc/configServiceImpl.ts:94`;
  `package.json:12-13`; verified by execution in feature 074's `/sdd-design` session (see that
  feature's `context.md` § VERIFIED DEFECT).
- **Rule it implies**: a graceful-skip guard must never be silent — assert the import succeeded, or
  let it throw. More generally: before citing a suite as coverage for a security-bearing change,
  confirm the cases *execute* (non-zero assertion count / deliberately break one and watch it go
  red), don't just confirm the runner exits 0. Candidate promotion: extend **C-08** so a paired test
  step must demonstrate a red before its green (**P-06**) *in the suite it will actually ship in*.

### 2026-07-29 — 079-remove-mcp-sse-transport — assumption
- **Mistake**: A **removal** feature's verification gates were written as substring greps ("no hit for
  `/sse`"), and three separate times the gate failed on *correct* output, because the vocabulary being
  removed legitimately survives in the prose that documents the removal. (1) AC-5 as first written
  demanded zero `/sse|/messages|MCP_SSE_PORT` outside a NOT-changed list — but the 404 branch must name
  the removed paths and the deprecated-env fallback must name the old var. (2) A proposed
  marker-token fix (pipe survivors through `grep -viE 'deprecat|removed|legacy|404'`) false-negatives
  on legitimate survivors carrying no marker word on their own line, and pressures the author to
  contort code to satisfy a grep. (3) At execute time, Step 5's `! grep -n "sse" claude_mcp_config.json`
  failed on the **operator migration note**, which must name `/sse` to tell an operator which saved
  connector URL to change. Each was caught only by *running* the gate.
- **Evidence**: feature 079 `product-spec.md` AC-5 (restated two tiers), `design.md` §4,
  `implementation-spec.md` Deviation D-2; the line a file-granularity allow-list would have exempted
  was `services/xstockstrat-agent/app/main.py:125-128`.
- **Rule it implies**: for a removal feature, gate on **symbols that cease to exist**
  (`build_sse_app|SseServerTransport|handle_post_message` → hard zero, no legitimate survivor
  possible) and on **structured fields** (no server block's `url` contains `/sse`), never on
  vocabulary that documentation must keep using. And run any grep-based acceptance gate against the
  intended post-change tree before adopting it — an unexecuted gate is a claim, not a check. Same
  family as the 2026-07-27 and 2026-07-29 entries, moved from test evidence to gate design.

### 2026-07-29 — 080-fix-backfill-timeframe-enum — assumption
- **Mistake**: A **false premise stated as settled fact in a product spec** steered three consecutive
  adversarial design rounds away from the feature's own central defect. The spec asserted "The write
  path already migrated correctly … Only the **read** path was left behind," citing the two producers
  that *were* correct. In fact `TriggerBackfill` persists `request.timeframe` **raw**
  (`servicer.py:153`) and `_canonical_timeframe` is not reached until `:284`, inside `_run_backfill`;
  since the UI sends `timeframeEnum` with no string (`backfills/page.tsx:112`), **every UI-created row
  already held `timeframe=''`**. The headline fix (derive the enum from that column) would therefore
  have returned `UNSPECIFIED` for the feature's own primary caller, and `_resume_job` was already
  mapping `''` → the `"1d"` default, so a UI-created 15m job silently re-fetched at daily. Rounds 1–3
  each re-derived scope *from* the false sentence and each found a different peripheral site instead.
  The originating evidence looked consistent with the false premise: the staging payload showed
  `timeframe: "1d"` because those were **agent**-created jobs (the agent sends both fields) — a
  UI-created job would have shown `""`. Recurrence: same family as 2026-07-27 (072) "asserting a claim
  without greping the producer", but escalated — here the unverified claim was *load-bearing for the
  design*, not merely decorative.
- **Evidence**: `services/xstockstrat-ingest/app/handlers/servicer.py:153,161,284`;
  `services/xstockstrat-ui/src/app/insights/backfills/page.tsx:112`; feature 080 `design.md` § Why this
  took four rounds; `context.md` § The decisive finding (round 3). Severity was raised SEV-3 → SEV-2 as
  a direct result.
- **Rule it implies**: extends **C-01**/**P-03** — a spec sentence that *narrows scope* ("only X is
  affected", "the other path is already correct", "already migrated") is a **claim about absence** and
  must be grep-verified at the gate exactly like a `path:line` citation. Absence claims are the ones a
  reviewer cannot spot-check by reading the cited line, because the evidence for them is everywhere the
  spec does not point. Practical test: for every "only" / "already correct" / "not affected" in a spec,
  name the grep that establishes it. And when a spec proposes to *derive* a value from stored state,
  verify the **writer** guarantees that state — deriving from a column nothing canonicalizes is how
  this defect existed in the first place.

### 2026-07-29 — 081-qa-capability — assumption
- **Mistake**: A capability was asserted from **advertised metadata** rather than from the producer's
  behavior, and a feature was designed on top of it. The GitHub API reports `has_issues: true` for
  `davcs86/xstockstrat`, so Issues were reported as enabled and `/sdd-qa defect` was designed around
  `gh issue create`. The measured behavior is `POST /issues` → `410 Issues has been disabled` — a
  fact already recorded in six prior features and in `docs/CLAUDE.md`. The product spec's premise
  ("nothing owns defect filing") was also wrong: `docs/reports/` + evidence-direct `/sdd-triage` is
  the documented owner. Caught only by the `/sdd-design` adversary, which returned **BLOCKED** on an
  **F-04** breach; the first `recon.md` draft had compounded it by checking `command -v gh` and
  framing the gap as sandbox tooling. **Third recurrence of this family** — 2026-07-27 (072,
  serializer contract) and 2026-07-29 (074, a suite that never executed) are the prior two.
- **Evidence**: `docs/roadmap/features/067-fix-custom-formula-allnone/context.md:20`;
  `074-fix-config-write-authz/feature.md:7`; same in `075`–`078`; `docs/CLAUDE.md:15`.
  Resolution: FR-5 rewritten — `sdd-qa defect` writes `docs/reports/<ISO-date>-<slug>-defect.md`;
  `/sdd-triage` gained a `--from-report <path>` entry point, skipping T-1's `gh issue view`. Breach
  cleared by re-scoping to the path six prior features already used by hand, not waived — F-11 does
  not block. (081-qa-capability/context.md 2026-07-29 session, "sdd-design" block — design.md itself
  was pruned by /sdd-archiver on 2026-08-06.)
- **Rule it implies**: **exercise the producer, not its advertised state.** A capability flag,
  a config value, a docs claim, or an API's own metadata is a *claim*; the endpoint's response is
  the *contract*. Before designing on a capability, run it once — or cite a recorded run. Promotion
  candidate: this is the third instance of "a demonstration is not a producer contract" and is a
  strong candidate for a binding **P-\*** rule rather than a third ledger entry.

### 2026-07-29 — 081-qa-capability — assumption
- **Mistake**: Feature number allocated by scanning only the **local working tree**, which collided
  with a number already taken on unmerged branches. `/sdd-story` Step 3 computes `max(NNN)+1` from
  `find docs/roadmap/features -maxdepth 1 -type d`, so it saw `079` as the max and allocated `080` —
  while `080-fix-backfill-timeframe-enum` was already live on `claude/backlog-080-backfill-timeframe-enum`
  and `claude/triage-fix-080-8k1q4h`. The skill's own guard (`if [ -d ... ]`) only re-checks the local
  tree, so it cannot catch this. Caught by the user, not by the tooling. This is the documented cause
  of the historical `020`/`052` duplicates, and the skill will repeat it on every feature created
  while another is unmerged.
- **Evidence**: `.claude/skills/sdd-story/SKILL.md` Step 3; directory renamed
  `080-qa-capability` → `081-qa-capability`; collision recorded in
  `081-qa-capability/context.md` § Feature numbering.
- **Rule it implies**: the numbering scan must cover **all remote branches**, not the checkout —
  `for b in $(git ls-remote --heads origin ...); do git ls-tree --name-only "origin/$b" docs/roadmap/features/ ...`.
  More generally: any "next free identifier" computed from local state is wrong in a repo with
  concurrent branches; derive it from the union of every ref. Applies equally to migration `NNN`
  prefixes and proto field numbers.
### 2026-07-30 — 080-fix-backfill-timeframe-enum — assumption
- **Mistake**: The **absence-claim** trap recorded in the entry above recurred **twice more** inside the
  same feature, at the `/sdd-spec` and `/sdd-review impl-spec` gates — which is the evidence that one
  ledger entry did not fix it. (1) The impl spec justified leaving AC-8's sender half untested with
  *"`e2e/mock-backend.ts:306`'s `getBars(...)` handler takes no request argument, so no Playwright test
  can assert the new outbound field."* True of the handler **as written**, but the handler was that very
  step's own file to change, Connect handlers do receive the request, and `chart-panel.spec.ts:110-151`
  already drives the real component against the mock. An observation about the current state had been
  promoted to a constraint on the design, and it would have shipped the feature's own regression class
  untested on the only user-facing surface — `tsc` cannot catch a missing optional field on a
  protobuf-es message-init object. (2) Product-spec FR-10 asserted the `"15m"` literal *"currently
  appears three times in that function"*; it appears **once** (`marketdata_service.go:514`) — the other
  two hits are a comment (`:113`) and a different function (`:661`). A **count** claim is an absence
  claim in disguise ("and nowhere else"). Both were caught only because a later gate re-ran the greps.
- **Evidence**: feature 080 `implementation-spec.md` step 8 (the struck-through recon-Risk-11 claim and
  instructions 5b/5c), step 3's corrected `"15m"` justification; `context.md` § Session 2026-07-30 —
  sdd-review impl-spec (B3, and the corrected-claims table). Round-1 impl-spec review: 4 blockers, 12
  warnings.
- **Rule it implies**: promote the earlier entry's advice into a **mechanical gate**, because advice
  alone demonstrably did not hold. At every review gate, extract every sentence containing *only /
  already / never / no … can / cannot / appears N times / not affected*, and for each either (a) paste
  the command that establishes it, or (b) rewrite it as a statement about the present tree ("the handler
  does not take a request **today**") rather than a constraint on the design. Two specific tells worth
  their own reflex: a **count** ("three times") is an absence claim — run the grep; and *"no test can
  assert X"* is almost never true when the file in question is already in the step's own `**Files**`
  section — check that list before believing it.

### 2026-07-30 — 082-fix-fmp-config-boot-only — assumption
- **Mistake**: A harness-assigned session branch (`claude/082-design-implement-7638at`) and the
  feature's actual SDD `**Development Branch**` (`feature/fix-fmp-config-boot-only`, created earlier
  by `/sdd-triage`) silently diverged. All of `/sdd-review product-spec`, `/sdd-design`, `/sdd-spec`,
  and its own review round landed on the harness branch instead of the SDD dev branch, because that
  was the branch already checked out and the skills never re-verify `**Development Branch**` matches
  `git branch --show-current` before writing. `/sdd-execute`'s own Step B3 boot sequence caught it
  only when `git show origin/feature/fix-fmp-config-boot-only:.../implementation-spec.md` failed with
  "path exists on disk, but not in" that branch — the file simply didn't exist there. The two
  branches' feature-dir content was byte-identical at the fork point (main-dev had squash-merged the
  same triage commit under a different hash), which made the fix a clean non-destructive merge, but a
  less fortunate case (genuine divergent edits on both sides) would have forced a real conflict
  resolution mid-execution.
- **Evidence**: `docs/roadmap/features/082-fix-fmp-config-boot-only/context.md` § Session
  2026-07-30 (/sdd-execute sequential) — the branch-topology-fix note; the `git show` failure that
  surfaced it; PRs #820/#821.
- **Rule it implies**: extends **P-03** — a skill that writes to a feature directory should verify
  early (ideally at its own boot sequence) that the currently-checked-out branch and the feature's
  `**Development Branch**` are the same lineage, not just that both exist. `/sdd-design`'s and
  `/sdd-spec`'s boot sequences currently only read `feature.md`'s `**Lifecycle Status**`; they should
  also warn (not silently proceed) when `git branch --show-current` isn't `**Development Branch**`
  and isn't a normal ancestor/descendant of it — catching this at Phase-0 recon time instead of at
  `/sdd-execute`'s Step B3, several skill-invocations later.

### 2026-07-30 — 082-fix-fmp-config-boot-only — assumption
- **Mistake**: Sequential-mode's stacked-step-PR pattern assumes "GitHub auto-retargets a stacked PR
  to `<dev-branch>` once its base merges" (`reference/sequential-mode.md` §5.5/§5.6) — but GitHub only
  performs that auto-retarget when the **base branch is deleted** after merge. Step branches
  (`feature-steps/<slug>-step-N`) were never deleted post-merge in this run, so the retarget never
  fired: PR #821 (Step 2, base=`step-1`) squash-merged **into the `step-1` branch**, not into
  `feature/fix-fmp-config-boot-only`; PR #822 (Step 3, base=`step-2`) squash-merged **into the
  `step-2` branch**. Only PR #820 (Step 1, base=`<dev-branch>` from the start) ever reached the dev
  branch. All four PRs (#820/#821/#822/#823) reported "merged" via webhook, the feature was marked
  `code-completed`, and the integration PR (#823, `<dev-branch>`→`main-dev`) merged successfully —
  yet `main-dev` ended up with only Step 1's code, missing the paired regression tests (Step 2) and
  doc corrections (Step 3) entirely, undetected until `/promote`'s own state validation compared
  `main-dev`'s actual file content against the feature's tracking docs.
- **Evidence**: `docs/roadmap/features/082-fix-fmp-config-boot-only/context.md` § Session 2026-07-30
  (/promote — backfill missing steps); `git ls-remote` showing `feature-steps/…-step-1` and `-step-2`
  still present on origin post-merge, each carrying a squash commit for the *next* step instead of
  being deleted; PR #823's actual diff (9 files) vs. the expected ~13 (missing `main_test.go`,
  `marketdata_service_test.go`, `CLAUDE.md`, `docs/context-constitution.md`).
- **Rule it implies**: extends **P-03** — sequential mode's step-PR flow (§5.6) must not rely on an
  auto-retarget assumption it cannot verify. After each step PR is reported merged, verify the retarget
  actually happened — `git ls-remote --heads origin feature-steps/<slug>-step-<N>` should return
  **nothing** (branch deleted) before treating the next step's base as `<dev-branch>`; if the branch
  still exists, either delete it explicitly or re-point the next step PR's base via the API before
  merging it. More generally: before opening a **production promotion** PR, diff the feature's actual
  landed file content against what its own `implementation-spec.md`/`context.md` claim is done — a
  lifecycle status of `code-completed` is a claim, not a verified fact about what's on the trunk.
### 2026-08-02 — mcp-tools-alignment-triage — assumption
- **Mistake**: The agent's MCP surface (`tools.py` docstrings), its human runbook (`docs/runbooks/mcp-tools.md`), and the `strat-lab` skill are hand-written prose with almost no executable link to the code they describe, so they silently drift from `app/client.py` + the protos. A full manual audit (report `docs/reports/2026-08-01-mcp-tools-alignment-triage.md`, 13 confirmed findings) was needed to catch it — e.g. feature 070 made `manage_strategy update` a partial merge but the sibling `strat-lab` skill kept teaching the pre-070 full-replace footgun for a whole release cycle (F-12), and `emit_alert`'s documented `{"success": true}` return never matched the real `{"alert_id": …}` (F-12). Same root cause (RC-1) as the hand-written dict→proto request builders that silently drop new proto fields (`RegisterFormulaRequest.outputs/warmup_period` F-3, `EmitAlertRequest.context/tags` F-10).
- **Evidence**: report `docs/reports/2026-08-01-mcp-tools-alignment-triage.md` (RC-1 + meta-cause; F-2/F-3/F-4/F-9/F-10/F-12/F-13); `services/xstockstrat-agent/tests/test_tools_endpoint.py` (only two substring asserts guard the entire tool surface); the one tool that did NOT drift, `run_backtest`, is the descriptor-parity-tested one (`tests/test_backtest_view.py::test_summary_key_set_covers_every_proto_field`).
- **Rule it implies**: a hand-maintained projection or tool-doc that mirrors a proto/contract must be pinned by an executable parity/contract test (mirror `test_backtest_view.py`), and a same-PR rule change to a tool (e.g. feature 070) must update every surface that describes it (docstring + runbook + strat-lab skill) in that PR. Candidate binding rule — extend **C-10** (parity across all surfaces) to tool docs + request/response builders.

### 2026-08-05 — 023-position-sizing-engine — assumption
- **Mistake**: A design round proposed wiring `Opportunity.conviction` (`packages/proto/analysis/v1/analysis.proto:436-442`) as the source for a new "signal confidence" input — the field name matched, it was already fetched and rendered on the exact UI page the feature needed, and it was in the 0.0-1.0 range. All convenient. Its own proto comment says otherwise: "a deterministic ordinal (passing/total leaves + normalized worst-distance-to-threshold), **NOT a probability**." The semantically-correct field, `ExternalSignal.conviction` (`packages/proto/ingest/v1/ingest.proto:110`, "0.0–1.0 confidence"), was never surfaced in the UI at all and would have needed real new plumbing — so the convenient field got proposed first and only caught by a dedicated adversarial round that read both proto comments side by side. Fourth instance of the "demonstration/convenience is not a producer-contract claim" family (2026-07-27/072, 2026-07-29/074, 2026-07-29/081) — this time the trap is a field's *name and range matching* substituting for reading what its doc comment says it actually means.
- **Evidence**: `docs/roadmap/features/023-position-sizing-engine/design.md` § Rejected Alternatives ("Wire `Opportunity.conviction`... rejected after round 5's adversary found this to be a genuine semantic mismatch"); `docs/roadmap/features/023-position-sizing-engine/context.md` § Session 2026-08-05 — sdd-design, round 5.
- **Rule it implies**: extends **C-01**/**P-03** — when wiring a value across a semantic boundary (a UI-visible field into a risk/sizing input), read the *candidate* field's own doc comment for what it claims to represent, not just its name, range, and convenient availability. A field that is already fetched, already rendered, and numerically in-range is exactly the shape a wrong-but-plausible substitution takes — the doc comment is the fastest disqualifying check and should run before proposing the wiring, not after.

### 2026-08-07 — fix-config-ui-env — assumption
- **Mistake**: Design round 1 proposed gating a cross-environment config-write bug by hiding the
  triggering `<Link>` in the discoverable UI (`EnvModeSwitcher`), leaving the actual mutation path
  (`[namespace]/page.tsx`'s `SetConfig` call) completely unguarded and reachable via direct URL,
  bookmark, or a stale open tab — a second recurrence of the 2026-07-01 (063) pattern this ledger
  already promoted to **C-10(c)** ("a resource that must not be mutated needs an RPC/write-path
  guard, not just a read-only UI"), caught only by round-1's adversary re-reading the product spec's
  own Consumer Surface section, which explicitly named the write-path file the proposal had excluded.
  A follow-on round then proposed the correct guard's comparison as an unconditional exact-match
  reject of the proto zero-value (`Environment.UNSPECIFIED`) — plausible in isolation, but wrong: the
  backend's own `resolveEnv`/`ENV_MAP` already treats `UNSPECIFIED` as equivalent to `DEV` (a
  documented platform convention, PROTO-3), so a raw exact-match guard would have silently rejected a
  legitimate write on a dev-native deployment. Caught only because round 3's adversary re-read the
  backend's actual resolution code instead of reasoning about the enum in the abstract.
- **Evidence**: `docs/roadmap/features/115-fix-config-ui-env/design.md` § Rejected Alternatives
  (switcher-only fix; unconditional `UNSPECIFIED` rejection); `context.md` § sdd-design session
  (round 1 and round 3 findings); `services/xstockstrat-config/src/grpc/configServiceImpl.ts:22,87-92`
  (`ENV_MAP`/`resolveEnv`).
- **Rule it implies**: reinforces **C-10(c)** with a second real instance — when a design proposes
  gating a mutation via UI presentation alone, check whether the product spec's own Consumer Surface
  or Reproduction Steps name the actual write call site, and route the guard there first. Extends
  **P-03** to enum sentinels specifically: before writing a guard's comparison against a proto
  zero-value (`*_UNSPECIFIED = 0`), grep the value's *existing* resolution/consumption code (a
  `resolveX`/`*_MAP` function) rather than assuming "unset" should mean "reject" — a zero-value's
  platform-wide meaning is a producer contract, not a guess.

### 2026-08-06 — 100-account-trading-halt-and-kill-switch — config
- **Mistake**: A design round 1 proposal widened the existing `platform.maintenance_mode` config key's `value_type` in place (bool → string) to carry a richer `ACTIVE`/`REDUCE_ONLY`/`HALTED` enum, reasoning it avoided a parallel key and reused the already-enforced gate. Direct code verification of `config.Watcher`'s typed getters found this to be a confirmed fail-open bug, not a hypothetical one: a `GetBool` call against a `ConfigValue` whose oneof is now populated as `string_val` (not `bool_val`) hits the proto3 oneof's documented zero-value-on-mismatch semantics and silently returns `false` — during any rollout window where old (bool-reading) and new (string-writing) code coexist, the kill switch itself goes dark exactly when a halt is in effect. Caught only because the adversary read the getter's implementation, not just its call site.
- **Evidence**: `docs/roadmap/features/100-account-trading-halt-and-kill-switch/design.md` § Rejected Alternatives ("widen `platform.maintenance_mode` in place — rejected, round 1: confirmed fail-open via `Watcher.GetBool` oneof zero-value semantics"); `docs/roadmap/features/100-account-trading-halt-and-kill-switch/context.md` § Session 2026-08-06 — sdd-design, round 1.
- **Rule it implies**: extends **C-10(b)**/**F-11** — never change an existing config key's `value_type` in place. Every reader of that key (across every service, including ones not being touched by the current feature) is typed to the *old* shape, and a proto3 oneof mismatch fails to a silent zero-value, not an error — this is especially dangerous for a bool-typed safety gate, where the zero-value silently disables protection instead of failing loud. Add a parallel key instead and migrate readers deliberately, or add an explicit value-type-version marker if in-place widening is ever truly required. Candidate binding rule for a future Constitution pass: config key `value_type` is immutable once any service reads it.

### 2026-08-05 — add-ikbr-account-support — assumption
- **Mistake**: A documented "follow-up" gap (missing `user_id` in the `account.positions.synced` payload, noted at spec time) was left unfixed and surfaced weeks later as a production bug ("positions out of sync") requiring a dedicated fix session.
- **Evidence**: `docs/roadmap/features/001-add-ikbr-account-support/context.md:145` (original note) and `:402-413` (2026-06-09 fix session).
- **Rule it implies**: A "trivial follow-up" touching a payload consumed by user-facing reconciliation should be fixed before launch, not deferred, since silent placeholder values (`user_id="default"`) fail invisibly.

### 2026-08-05 — add-ikbr-account-support — scope-creep
- **Mistake**: `ListPortfolios` cross-account aggregation was cut mid-implementation ("outside Step 17 scope") without updating or flagging the acceptance criterion (FR-27/AC7) it violated; the shipped code looks correct in isolation but silently fails the documented spec.
- **Evidence**: `docs/roadmap/features/001-add-ikbr-account-support/context.md:384`; implementation-spec.md:1298-1300 Deviation Log (pruned; recoverable via git history).
- **Rule it implies**: When an implementation step narrows scope from what an FR/AC promises, either update the AC or block launch — don't let it ship as an undocumented gap.

### 2026-08-05 — broker-accounts-ui — assumption
- **Mistake**: `implementation-spec.md` prescribed forwarding `trading_mode` into a portfolio API call whose backing proto request had no such field, discovered only during execution.
- **Evidence**: `docs/roadmap/features/002-broker-accounts-ui/` implementation-spec.md L888-891 (pruned; recoverable via git history), `portfolio.proto:109`.
- **Rule it implies**: `/sdd-spec` should grep the actual proto message fields before prescribing request parameters, not just reuse a sibling endpoint's query-string shape.

### 2026-08-05 — formula-management-ui — assumption
- **Mistake**: FR-13/OQ-1 assumed an HTTP-header identity mechanism and HTTP transport, both superseded by concurrent platform-wide migrations (044 client-api-pattern, gRPC-only) before this feature executed.
- **Evidence**: `docs/roadmap/features/003-formula-management-ui/context.md` session 2026-06-01 ("FR-13 corrected").
- **Rule it implies**: When a feature spans multiple sessions/streams, re-verify its spec's transport/infra assumptions against any concurrent platform-wide migration before executing, not just at spec-write time.

### 2026-08-05 — frontend-reverse-proxy — assumption
- **Mistake**: The implementation spec assumed Docker was available for `nginx -t`/`docker build`/`docker compose` verification; the execute sandbox had none, so 3 of 6 steps shipped with only structural (non-runtime) checks.
- **Evidence**: `docs/roadmap/features/005-frontend-reverse-proxy/` implementation-spec.md Deviation Log Steps 1, 2, 6; context.md sessions 2026-05-11 and 2026-05-12 (pruned; recoverable via git history).
- **Rule it implies**: Infra-feature implementation specs must include a non-Docker structural fallback check, not rely solely on Docker-dependent verification commands the execute sandbox may lack.

### 2026-08-05 — frontend-reverse-proxy — assumption
- **Mistake**: A small, unrelated `basePath` change on config-ui was the first build attempt in a while, and it exposed dormant breakage (missing dep, removed library export) that had nothing to do with this feature.
- **Evidence**: `docs/roadmap/features/005-frontend-reverse-proxy/context.md` session 2026-05-12 (late); implementation-spec.md Deviation Log Step 5 (pruned; recoverable via git history).
- **Rule it implies**: Budget for a service's first build-in-a-while to surface unrelated dormant breakage; treat the fix as legitimate in-scope unblocking, not scope creep to reject.

### 2026-08-05 — do-nginx-integration — assumption
- **Mistake**: The implementation spec for a feature depending on another in-flight feature's branch (005) trusted that sibling feature's *spec text* as ground truth for what was actually committed, instead of re-checking the real file.
- **Evidence**: `docs/roadmap/features/006-do-nginx-integration/` implementation-spec.md:373-376 ("Feature 005 committed a minimal Dockerfile with CMD (not ENTRYPOINT)... Without these changes the entrypoint script would exist but never be invoked"); context.md Session 2026-05-18 00:02 (pruned; recoverable via git history).
- **Rule it implies**: When Step N depends on artifacts from a sibling in-progress feature, re-grep the actual current file at execute time, not just cite the sibling's implementation-spec.

### 2026-08-05 — do-nginx-integration — config
- **Mistake**: Unscoped `envsubst` in an nginx entrypoint substitutes nginx's own `$host`/`$remote_addr`/`$scheme` runtime variables to empty strings, breaking the config at startup.
- **Evidence**: `docs/roadmap/features/006-do-nginx-integration/` implementation-spec.md:378-381 (pruned; recoverable via git history).
- **Rule it implies**: Any `envsubst`-templated nginx (or similar) config must pass an explicit variable-name allowlist, never bare `envsubst`.

### 2026-08-05 — signal-source-weighting — duplication
- **Mistake**: Generated proto stubs required `grpcio>=1.80.0` while `uv.lock` across three Python services (analysis, indicators, ingest) was still pinned to `1.78.0`, only surfacing as a hard `RuntimeError` when a test suite happened to import the stubs — not caught by CI or codegen freshness checks.
- **Evidence**: `docs/roadmap/features/007-signal-source-weighting/` implementation-spec.md Deviation Log (Step 4, lines 385-397); context.md 2026-05-24 session (pruned; recoverable via git history).
- **Rule it implies**: When bumping/regenerating proto plugins or stubs, cross-check the minimum grpcio version they require against every Python service's `uv.lock`, not just the service being touched.

### 2026-08-05 — signal-source-registry — assumption
- **Mistake**: Mediated source types were dropped from the migration CHECK constraint, `validate_config_json`, and the noop extractor artifact — twice (once pre-execute, once again during Step 8) — because they were added to one FR but not propagated to sibling spec sections.
- **Evidence**: `docs/roadmap/features/008-signal-source-registry/context.md:55-61,151-153`.
- **Rule it implies**: When a spec defines a value enum with variant subsets (e.g. base + mediated), explicitly cross-check every downstream artifact (migration, validators, extractor stubs, tests) against the full enum list before marking the step done.

### 2026-08-05 — trader-chart-panel — assumption
- **Mistake**: An impl-spec review caught that `mock-backend.ts` needed a new env-derived endpoint mocked, but missed that `playwright.config.ts`'s `webServer.env` needed the same var added — the gap surfaced only during Step 5 execution.
- **Evidence**: `docs/roadmap/features/014-trader-chart-panel/context.md` L38-42 (review) vs L95 (execute-time fix).
- **Rule it implies**: When a review flags a missing mock/env wiring in one test-support file, also check sibling test-support files (playwright config, docker-compose, etc.) that mirror the same env var.

### 2026-08-05 — fix-grafana-otel-variables — assumption
- **Mistake**: A markdown-status-parsing CI step used non-portable/unanchored grep+sed (unescaped `**`, wrong PR-number pattern, unscoped `sed -i` insert) and silently failed to flip feature status on promotion.
- **Evidence**: `docs/roadmap/features/015-fix-grafana-otel-variables/context.md:146-154`.
- **Rule it implies**: CI scripts parsing `feature.md` must be tested against the real merge-commit message format and use anchored (`sed -n`/`awk`-scoped) edits, never a blind whole-file `sed -i`.

### 2026-08-05 — config-ui-weight-validation — assumption
- **Mistake**: Assumed a DB column named `value_type` already carries the semantic type needed for a new feature (validation bounds), when it actually stores an unrelated storage type (`string`/`int`/`float`/…).
- **Evidence**: `docs/roadmap/features/016-config-ui-weight-validation/context.md` Session 2026-06-01T00:02:00Z (sdd-spec finding); implementation-spec.md Step 3 Codebase Evidence (pruned; recoverable via git history).
- **Rule it implies**: Before reusing an existing column/field for new semantics, grep its write-site to confirm what it actually encodes today — a matching name is not proof of matching meaning.
### 2026-08-05 — unified-login-page — assumption
- **Mistake**: `/sdd-spec` generated a concrete implementation spec against an assumed post-dependency codebase state while the dependency feature (045) was still in-flight, producing a spec invalidated by the time execution started.
- **Evidence**: `docs/roadmap/features/019-unified-login-page/context.md:56-57,76-80`.
- **Rule it implies**: For features with a hard merge-order dependency, prefer re-running `/sdd-spec` (not just merging main-dev) immediately before `/sdd-execute` if significant time has passed since spec-ready.

### 2026-08-05 — mpt-portfolio-optimization — assumption
- **Mistake**: Nearly treated an ordinal/conviction score (analysis service's 0–1 signal confidence) as if it were a cardinal expected-return estimate suitable as an optimizer input.
- **Evidence**: `docs/roadmap/features/028-mpt-portfolio-optimization/product-spec.md:16,30-31` (pruned; recoverable via git history).
- **Rule it implies**: Before feeding any existing service's score/metric into a new quantitative model, verify its units and semantics match what the model requires — an ordinal ranking is not a cardinal estimate, even on the same 0–1 scale.

### 2026-08-05 — upgrade-nextjs15 — assumption
- **Mistake**: The spec cited a file for modification that a concurrently-merging feature (044) had already deleted, discovered only at execute time.
- **Evidence**: `docs/roadmap/features/041-upgrade-nextjs15/` implementation-spec.md Deviation Log Step 2; context.md Session 2026-05-30 (4-feature parallel batch) (pruned; recoverable via git history).
- **Rule it implies**: For features spec'd as part of a parallel batch off main-dev, re-verify cited file paths still exist immediately before executing each step, not just at spec time.

### 2026-08-05 — align-frontend-e2e-bff-mocks — duplication
- **Mistake**: `mock-backend.ts` in two separate frontends (trader, insights) independently used the wrong field name `accountId` instead of the actual proto field `id` on `BrokerAccount`, undetected until full suite runs.
- **Evidence**: `docs/roadmap/features/046-align-frontend-e2e-bff-mocks/context.md:92-93,109-111`.
- **Rule it implies**: When copying mock-backend scaffolding between frontends, diff mock response shapes against the proto message definition, not against the sibling mock file.

### 2026-08-05 — strategy-engine — scope-creep
- **Mistake**: `xstockstrat-agent` accumulated ruff violations because it's absent from the CI lint matrix, risking scope creep when later steps touched the same files.
- **Evidence**: `docs/roadmap/features/047-strategy-engine/context.md:193-232`.
- **Rule it implies**: When editing a file in a non-CI-linted service, fix only the lines you touch; do not "clean up" pre-existing drift as a side effect.
### 2026-08-05 — make-repo-public-secure — assumption
- **Mistake**: Feature reached `launched` while product-spec AC-5 (`SECURITY.md` required) was never satisfied — no correcting session recorded it as a gap.
- **Evidence**: `docs/roadmap/features/004-make-repo-public-secure/` product-spec.md AC-5; implementation-spec.md Deviation Log, Step 6 (pruned; recoverable via git history).
- **Rule it implies**: `/sdd-execute`'s completion path should cross-check acceptance criteria against actually-created files before the feature is allowed to flip to `code-completed`.

### 2026-08-05 — make-repo-public-secure — config
- **Mistake**: A later implementation step (Step 11) was absorbed/canceled, and a spec'd secret name (`GITHUB_TOKEN` → `GH_PAT_SCAN`, Step 7) was swapped, mid-execution via ad hoc adjustment rounds instead of re-running `/sdd-spec`, leaving `implementation-spec.md` contradicting the shipped `ci.yml` with no in-code comment explaining the swap.
- **Evidence**: `docs/roadmap/features/004-make-repo-public-secure/` implementation-spec.md Step 7 L475 vs `.github/workflows/ci.yml:671,676`; Step 10/11 order (L578-668); context.md 2026-05-11T02:15:00Z session (pruned; recoverable via git history).
- **Rule it implies**: If execute-time changes cancel/merge a planned step or swap a spec'd credential/config value, re-run `/sdd-spec` (or manually clean the doc) and leave an in-repo comment for secret substitutions before marking the feature complete.

### 2026-08-05 — agent-mcp-server — assumption
- **Mistake**: The implementation spec assumed the lowlevel `mcp.server.Server` class supports a `.tool()` decorator; only `FastMCP` does — caught only at Step 10 unit-test writing.
- **Evidence**: `docs/roadmap/features/009-agent-mcp-server/context.md:245,266`.
- **Rule it implies**: When a design references a specific SDK/class, verify its exact API in the recon/design phase, not at first use during execute.

### 2026-08-05 — remove-n8n-references — duplication
- **Mistake**: The spec assumed one router file per service; execute found a second, unimported, orphaned copy of the same router in 3+ services.
- **Evidence**: `docs/roadmap/features/011-remove-n8n-references/context.md` 2026-05-18T00:00:00Z, T02:00:00Z.
- **Rule it implies**: Grep for near-duplicate/orphaned router or handler files before writing the impl-spec for a cleanup/removal feature.

### 2026-08-05 — remove-n8n-references — assumption
- **Mistake**: `product-spec.md` FR-1 and FR-2 disagreed on notify's `list-alerts` behavior; shipped code followed a decision recorded only in `context.md`, not a spec correction.
- **Evidence**: `docs/roadmap/features/011-remove-n8n-references/product-spec.md:39` vs `:60` (pruned; recoverable via git history); context.md 2026-05-18T01:00:00Z, T06:00:00Z.
- **Rule it implies**: Flag intra-spec contradictions (two FRs disagreeing on the same endpoint's behavior) during `/sdd-review`, not leave them to be silently resolved at execute time.

### 2026-08-05 — remove-n8n-references — assumption
- **Mistake**: `/sdd-spec` ran while `feature.md` was still `draft` (the product-spec review gate had never completed); execution proceeded on "implicit confirmation" with no record in `feature.md`'s Status History.
- **Evidence**: `docs/roadmap/features/011-remove-n8n-references/context.md:175`.
- **Rule it implies**: Skills that require a prior gate must hard-block (not proceed on implicit invocation) when `feature.md` status doesn't match the precondition, and any override must be logged in Status History, not just context.md prose.

### 2026-08-05 — wire-fe-auth — assumption
- **Mistake**: The spec assumed indicators made outbound ingest calls per the service registry; the servicer had zero stubs — the spec was stale versus the actual Phase-3 code.
- **Evidence**: `docs/roadmap/features/012-wire-fe-auth/` implementation-spec.md L828-832 (pruned; recoverable via git history).
- **Rule it implies**: Verify a spec's cross-service call assumptions against the actual servicer code, not just the service registry doc, before relying on them.

### 2026-08-05 — wire-fe-auth — config
- **Mistake**: Adding a second base to `@/*` TypeScript path aliases silently double-prefixes imports; the breakage surfaces only at build time, not at edit time.
- **Evidence**: `docs/roadmap/features/012-wire-fe-auth/` implementation-spec.md L813-821 (pruned; recoverable via git history).
- **Rule it implies**: When adding a second base directory to an existing path alias, run a full build immediately, don't rely on editor-time resolution to catch a double-prefix collision.

### 2026-08-05 — phase-2-data-layer — scope-creep
- **Mistake**: A user-requested "also fix X" (SourceRegistry) was implemented directly mid-session instead of routed through `/sdd-story`.
- **Evidence**: `docs/roadmap/features/013-phase-2-data-layer/context.md` 2026-05-20 "SourceRegistry implemented (scope expansion — skipped SDD flow)".
- **Rule it implies**: Even a small opportunistic in-session fix must get its own `/sdd-story` pass or be explicitly logged as a sanctioned deviation.

### 2026-08-05 — phase-2-data-layer — assumption
- **Mistake**: A broker-API field name (`avgPrice`) was inferred (not confirmed against a live endpoint) and shipped with a caveat buried in `implementation-spec.md`; the unit test mocks the same guessed field name, so it structurally cannot detect a wrong guess.
- **Evidence**: `docs/roadmap/features/013-phase-2-data-layer/` implementation-spec.md:109 (pruned; recoverable via git history); `services/xstockstrat-trading/internal/broker/ibkr.go:281`; `ibkr_test.go:99`.
- **Rule it implies**: When a step's code is written against an inferred (not spec-confirmed) external API field name, the caveat must be promoted into context.md or a tracked follow-up — not left only in implementation-spec.md — since spec files get deleted on archive and a hand-rolled mock test gives false confidence.

### 2026-08-05 — agent-mcp-oauth — scope-creep
- **Mistake**: A feature was carved out and deferred without noting its infra dependencies explicitly, making it harder for a later re-spec to find them.
- **Evidence**: `docs/roadmap/features/018-agent-mcp-oauth/context.md:12-14,44-52`.
- **Rule it implies**: When deferring a carved-out feature, note its infra dependencies explicitly in context.md so a later re-spec finds them fast.

### 2026-08-05 — agent-mcp-oauth — assumption
- **Mistake**: A reviewer flagged a specific design ambiguity (FR-9's two-token conflation) with a concrete recommendation; the impl-spec built a different, simpler shape with no documented rationale for departing from the review.
- **Evidence**: `docs/roadmap/features/018-agent-mcp-oauth/context.md:21`; implementation-spec.md:185-197 (pruned; recoverable via git history).
- **Rule it implies**: When an impl-spec diverges from a prior review's explicit recommendation, record why in context.md at spec time, not leave it implicit.

### 2026-08-05 — ci-docker-registry-deploy — assumption
- **Mistake**: A container registry (DOCR) was chosen purely for auth convenience without checking its repo-count limit against the actual 15-service fleet.
- **Evidence**: `docs/roadmap/features/038-ci-docker-registry-deploy/` product-spec.md L95 vs implementation-spec.md Step 3 (5/15) vs context.md 2026-05-29 (pruned; recoverable via git history).
- **Rule it implies**: For any "pick a managed registry" decision affecting N services, recon must check plan/quota limits against N before locking in the choice.

### 2026-08-05 — ci-docker-registry-deploy — scope-creep
- **Mistake**: The product-spec's Affected Services list omitted a service (`xstockstrat-agent`) that was already present in the target config files (`.do/app*.yaml`), so `/sdd-spec` silently widened scope to cover it with no visibility back into the approved spec.
- **Evidence**: `docs/roadmap/features/038-ci-docker-registry-deploy/context.md` 2026-05-26T00:05 (L45) vs product-spec.md 14-service list (pruned; recoverable via git history).
- **Rule it implies**: When `/sdd-spec` finds an entity in target files that the product-spec's Affected list omits, flag it back to the spec (or note it explicitly) rather than quietly absorbing it.

### 2026-08-05 — client-api-pattern — assumption
- **Mistake**: A `/sdd-story` re-story pass did not re-diff the assumed codebase state against current main-dev.
- **Evidence**: `docs/roadmap/features/044-client-api-pattern/context.md` 2026-05-30T00:00:00Z.
- **Rule it implies**: A re-story pass on an existing feature must re-diff the codebase, not just accept the prior story's assumptions.

### 2026-08-05 — client-api-pattern — assumption
- **Mistake**: An unsafe type cast was justified inline with "no current caller reads this," with no comment explaining the reasoning at the cast site.
- **Evidence**: `services/xstockstrat-ui/src/lib/identity.ts:19`.
- **Rule it implies**: Any unsafe cast justified by "no current caller" reasoning must carry an inline comment stating that reasoning, since it silently becomes wrong the moment a new caller appears.

### 2026-08-05 — client-api-pattern — scope-creep
- **Mistake**: A core FR's chosen library was dropped mid-execution without a Deviation Log entry, surviving only as an unexplained fact in the final pattern doc.
- **Evidence**: `docs/roadmap/features/044-client-api-pattern/` product-spec.md FR-1 vs. context.md Steps 4-6 (pruned; recoverable via git history).
- **Rule it implies**: When a spec names a specific library for a core FR, the step that "completes" that FR should grep for an actual import of it before marking done, and any silent abandonment must get a Deviation Log entry.

### 2026-08-05 — ui-consolidation-nextjs — header
- **Mistake**: `docs/patterns/nextjs-frontends.md` was left describing the pre-consolidation basePath/nginx BFF-key convention after feature 045 shipped the opposite.
- **Evidence**: `docs/patterns/nextjs-frontends.md:3,25,289-297` vs `services/xstockstrat-ui/src/lib/traderBff.ts:157-159`.
- **Rule it implies**: A consolidation/architecture-change feature must update the shared pattern doc, not only the affected service's own CLAUDE.md.

### 2026-08-05 — ui-consolidation-nextjs — assumption
- **Mistake**: Moving an existing flat single-basePath app into a nested route-group segment broke (a) relative component imports (`./ui/*` → `../ui/*`), (b) hardcoded same-app absolute cross-page imports (`@/app/page` → `@/app/trader/page`), and (c) hardcoded top-level navigation hrefs inside shell/nav components — not just shared-lib imports, and not just import statements.
- **Evidence**: `docs/roadmap/features/045-ui-consolidation-nextjs/context.md:111,112,113,114`.
- **Rule it implies**: Any future nesting/consolidation of an existing app must grep for relative imports crossing the new directory boundary, absolute imports pointing at the old top-level page path, AND hardcoded `href`/nav-link literals in shell/layout components that assumed a flat top-level path.

### 2026-08-05 — live-strategy-alert-engine — header
- **Mistake**: Near-miss — nearly forwarded a blanket admin `x-access-scope` from an unauthenticated-for-admin entry point (agent SSE `validate_api_key`).
- **Evidence**: `docs/roadmap/features/048-live-strategy-alert-engine/context.md:89-92`.
- **Rule it implies**: Verify the upstream entry point actually authenticates the elevated privilege level before forwarding it — a near-miss here is a real risk elsewhere.

### 2026-08-05 — live-strategy-alert-engine — assumption
- **Mistake**: Adding a new proto/DB field (`live_enabled`) without updating the row-to-proto mapper (`_row_to_strategy_definition`) in lockstep — the bug was only caught by writing tests, not by type-checking.
- **Evidence**: `docs/roadmap/features/048-live-strategy-alert-engine/context.md:137-139`.
- **Rule it implies**: When adding a field to a response proto backed by a DB row, grep every row-to-proto mapper function for that message and update all call sites in the same step, before writing tests.

### 2026-08-05 — live-strategy-alert-engine — assumption
- **Mistake**: The spec assumed protobuf-es v2 Struct field introspection (`context?.fields?.<key>?.stringVal`) was safe for client-side filtering; shipped code abandoned it for tag-string filtering instead.
- **Evidence**: `docs/roadmap/features/048-live-strategy-alert-engine/context.md:166,174,180-181`.
- **Rule it implies**: Prefer tag/string-based filtering over protobuf-es v2 Struct field introspection in TS clients; don't spec Struct field access as the primary filter mechanism.

### 2026-08-06 — unify-admin-auth-gates — assumption
- **Mistake**: a pre-login-created signed blob (`txn`) plus a client-suppliable flag was initially proposed to carry post-login identity, which is forgeable.
- **Evidence**: context.md "sdd-review impl-spec" session flagging it; fixed in "resolve callback-handoff advisory" session.
- **Rule it implies**: never trust a blob signed before authentication to carry identity established after — always re-derive identity from a fresh, validated credential at point of use.

### 2026-08-06 — strategy-creation-flow — assumption
- **Mistake**: `dispatchConnect` in `insightsBff.ts` let a leaked `application/grpc+proto` content-type collapse real backend error messages into generic "HTTP 400", undetected until deep in E2E authoring.
- **Evidence**: context.md:123-126.
- **Rule it implies**: Audit other BFF `dispatch*` helpers (trader, config-ui) for the same content-type/error-passthrough leak before relying on their error messages in new UI.

### 2026-08-06 — auth2-authorized-apps-ui — assumption
- **Mistake**: First /sdd-spec pass for a feature extending a prior feature's shared token-mint code assumed the existing column/behavior was sufficient without reading the actual insert statement — missed that client_id was never persisted, which would have silently broken the new feature (empty list) post-launch.
- **Evidence**: context.md:109-115, implementation-spec.md:34-42
- **Rule it implies**: when a new feature reads data written by another feature's shared write path, read that write path's exact INSERT/UPDATE columns at spec time, not just the schema.

### 2026-08-06 — durable-observable-backfills — migration
- **Mistake**: Product spec assumed the next migration NNN without listing the actual migrations directory, guessing wrong.
- **Evidence**: context.md sdd-spec session; implementation-spec.md Step 3 Codebase Evidence.
- **Rule it implies**: Always `ls migrations/` before writing a migration number into any spec.

### 2026-08-06 — durable-observable-backfills — assumption
- **Mistake**: Tests manipulated a private internal dict directly instead of the public interface, forcing a full rewrite when internals changed.
- **Evidence**: context.md sdd-spec session; implementation-spec.md Step 10.
- **Rule it implies**: Tests should drive behavior through the public/repo interface, not private attributes, so internal refactors don't break test suites.

### 2026-08-06 — orders-management-ui — assumption
- **Mistake**: A hand-rolled positional-arg WHERE-clause builder (`trading_repo.go` `ListOrders`) had one branch silently missing its arg-index increment; went unnoticed until a later feature extended the function (context.md:59-61).
- **Evidence**: context.md:59-61, 130-133, 160-161.
- **Rule it implies**: Before extending any positional-arg dynamic query builder, verify every existing branch increments its counter — don't assume prior branches are correct.

### 2026-08-06 — orders-management-ui — assumption
- **Mistake**: Product-spec FR-2 grounding asserted `ListOrders` "already supports ... `range`" without confirming the field was actually applied server-side; it was accepted by the proto message but never read by the handler, making the assumed-existing filter a silent no-op until caught mid-implementation.
- **Evidence**: product-spec.md:26-29; implementation-spec.md:413-417.
- **Rule it implies**: When a spec claims an RPC "already supports" a filter/field as grounding for scoping later work as UI-only, verify the field is actually consumed by the service logic (not just present on the proto message) before scoping downstream steps as backend-complete.

### 2026-08-06 — backfill-management-ui — assumption
- **Mistake**: implementing a spec-offered option (DB re-read) without checking it against the existing test suite first, breaking 2 unrelated passing tests.
- **Evidence**: implementation-spec.md:657-661.
- **Rule it implies**: when a spec offers multiple valid implementation branches, run the existing suite before committing to one.

### 2026-08-06 — backfill-management-ui — assumption
- **Mistake**: expecting a full local Playwright green run against `pnpm dev` for a brand-new route; the 10s/test timeout can't survive cold-compile.
- **Evidence**: implementation-spec.md:672-676.
- **Rule it implies**: for new-page E2E, verify statically (tsc/lint/prettier + one diagnosed run) locally and defer the full green run to CI's prebuilt server.

### 2026-08-06 — watchlist-management — assumption
- **Mistake**: pinned `@playwright/test` expects a browser build (chrome-headless-shell) not present in the base image; required an uncommitted local override to run E2E.
- **Evidence**: context.md 2026-06-29 Step 9 Env note.
- **Rule it implies**: fix the base image or document the workaround centrally so it isn't rediscovered per-feature.

### 2026-08-06 — fundamentals-data-source — assumption
- **Mistake**: Assumed an existing alert-emission helper was severity-agnostic; it was hardcoded to one severity, discovered only during Step 8 execution, requiring a new helper mid-implementation.
- **Evidence**: context.md:54-56 (sdd-review impl-spec advisory), context.md:85-86 (execute session).
- **Rule it implies**: Before reusing a helper for a new call site with different parameters (severity, type, etc.), read its full signature/body — don't assume it parameterizes what the new use case needs.

### 2026-08-06 — fundamentals-signal-producer — config
- **Mistake**: a config validator defaulted to fail-open for unrecognized categorical values instead of an explicit allow-list.
- **Evidence**: context.md:109-118.
- **Rule it implies**: new `validate_*` functions over categorical inputs must be fail-closed from the start.

### 2026-08-06 — fundamentals-signal-producer — assumption
- **Mistake**: an "additive CHECK is low-risk because validation already lags the schema" justification (context.md:97-102) was invalidated by a later, unrelated hardening (fail-open→fail-closed fix, context.md:109-118) in the same feature, but the original reasoning was never re-flagged as stale.
- **Evidence**: context.md:97-102 vs 109-118.
- **Rule it implies**: when a later step in the same feature removes the premise behind an earlier risk sign-off, add a note that the sign-off's rationale no longer holds.

### 2026-08-06 — fundamentals-signal-producer — migration
- **Mistake**: concurrent features targeting the same shared numbered-migration directory collided on "next," caught only at impl-spec review.
- **Evidence**: context.md:84-85.
- **Rule it implies**: reserve/announce next-free shared migration numbers at design time.

### 2026-08-06 — cross-stock-score-derivation — assumption
- **Mistake**: an SDD interactive design gate carried forward an unconfirmed "working steer" (exclude zero-trade cells) as if it were user-approved; the gate had actually failed to deliver/record the real decision, only caught when re-asked in a later round (opposite answer).
- **Evidence**: context.md:105-111.
- **Rule it implies**: after any interactive gate, verify the recorded decision against an explicit user utterance before treating a "steer" as confirmed — don't let debate momentum stand in for sign-off.

### 2026-08-06 — trigger-backfill-mcp-tool — assumption
- **Mistake**: A shared discovery doc (`mcp-tools.md`) was missing a section for a prior tool (`set_strategy_live`, feature-048); this feature added its own sections but left the older gap in place.
- **Evidence**: context.md:86-88 (066).
- **Rule it implies**: When touching a shared discovery surface, either fix an unrelated pre-existing gap found there or explicitly flag it as a follow-on — don't silently carry it forward again.

### 2026-08-06 — backtest-result-attachment — assumption
- **Mistake**: three review rounds each fixed only the flagged line, leaving an adjacent identical construct broken.
- **Evidence**: context.md:535-554
- **Rule it implies**: When a code review flags one defective line, grep for structurally identical sibling instances in the same file/PR before closing the review round — don't fix only the named occurrence.

### 2026-08-06 — mcp-config-management — duplication
- **Mistake**: spec fix edited one clause but left a sibling clause stating the old false claim.
- **Evidence**: context.md:274-278.
- **Rule it implies**: grep the whole doc for the corrected term.

### 2026-08-06 — mcp-config-management — assumption
- **Mistake**: an agent stated an unverified technical claim ("SSE requires an in-memory session map") as fact to justify a design decision to the user; only a later recon pass against the installed SDK found it false.
- **Evidence**: recon.md:19-48.
- **Rule it implies**: before citing an SDK/library constraint as justification for a design decision, verify it against the installed source, not memory or a prior session's unchecked claim.

### 2026-08-06 — fix-config-write-authz — assumption
- **Mistake**: SEV-1 fix auto-promoted to `launched` while its own flagged outstanding smoke-test AC was never run.
- **Evidence**: context.md:230-235,247-251; feature.md:59-62,28.
- **Rule it implies**: human must confirm outstanding manual ACs before merging a SEV-1 promotion PR.

### 2026-08-06 — fix-config-value-roundtrip — duplication
- **Mistake**: A prior feature's new lint rule (DRY rails on `src/__tests__/**`) fired on that same feature's own new test file, but lint wasn't re-run after the later step that added the file, so the failure shipped and was only caught incidentally by an unrelated later feature.
- **Evidence**: docs/roadmap/features/075-fix-config-value-roundtrip/context.md:41-46
- **Rule it implies**: Re-run lint after every step that adds new files, not just after steps that touch config/rules — a rule added mid-feature can invalidate files created later in the same feature.

### 2026-08-06 — remove-mcp-sse-transport — assumption
- **Mistake**: `/sdd-review`'s `feature-overlap` subagent read the local git reflog rather than `origin/main-dev` and reported a false blocking merge-order dependency on an already-merged feature.
- **Evidence**: `docs/roadmap/features/079-remove-mcp-sse-transport/context.md:85-91`.
- **Rule it implies**: `feature-overlap` (and any subagent reasoning about merge/branch state) must check the remote ref, not local reflog, before asserting an ordering constraint.

### 2026-08-06 — fix-mcp-strategy-lifecycle — duplication
- **Mistake**: recon.md recommended replicating a consumer's firing-predicate logic (`_symbols_for`) into a new call site instead of extracting it.
- **Evidence**: recon.md:36 vs design.md:21-25
- **Rule it implies**: when recon proposes replicating existing logic into a new code path, treat it as a draft suggestion to be challenged in the design debate for DRY/C-10 risk, not a foregone conclusion.

### 2026-08-06 — fix-mcp-screener-correctness — assumption
- **Mistake**: `coverage_gaps` (a diagnostic derived from the full ranked list) was computed *after* rank/floor truncation, silently dropping entries a caller needed to see.
- **Evidence**: recon.md:17 ("bug — gaps after truncation"), design.md:19-22.
- **Rule it implies**: compute any diagnostic/summary/gap-detail output from the full result set before applying limit/filter truncation, not after.

### 2026-08-06 — fix-mcp-config-key-registry — assumption
- **Mistake**: TS servicer code reading a proto field by its snake_case proto name instead of ts-proto's camelCase silently no-ops (`undefined`, no error).
- **Evidence**: `setConfigAuthz.test.ts:173-178`; fix reads `call.request.createKey ?? call.request.create_key`.
- **Rule it implies**: any new scalar/bool field in a TS-consumed proto request must be read via camelCase (or `??` both) and proven with a wire-level loopback test.

### 2026-08-06 — fix-mcp-writepath-authz — assumption
- **Mistake**: Teardown's mandatory `/context-scrubber scan` was skipped for a launch that edited `context-constitution.md`/CLAUDE.md files, because the context-forge plugin was unavailable in the execute session — noted in the PR but not blocked on.
- **Evidence**: context.md:148-149.
- **Rule it implies**: if context-forge is unavailable when Teardown applies, treat it as a blocking gap to resolve (e.g. a follow-up scan), not a note-and-proceed — plugin absence isn't grounds to skip a mandated gate silently.

### 2026-08-06 — opportunity-universe-unification — assumption
- **Mistake**: UI mock/fixture authors writing Connect-RPC request bodies by hand assumed proto-JSON numeric/native encodings (enum as number, timestamp as epoch) and had to correct to NAME-string enums and RFC3339 timestamp strings.
- **Evidence**: `docs/roadmap/features/097-opportunity-universe-unification/context.md:305`.
- **Rule it implies**: when hand-authoring Connect-JSON request fixtures, enums and well-known types must match `protojson` conventions (enum=NAME string, `Timestamp`=RFC3339 string), not raw proto-binary shapes — verify against a real client call before trusting a mock.

### 2026-08-06 — remove-x-mcp-secret-header — assumption
- **Mistake**: Execute-time steps assumed Docker daemon and the context-forge plugin would be available in the sandboxed execution environment; both were absent, forcing on-the-spot substitutions (docker compose config; manual grep) flagged for a later human/CI pass.
- **Evidence**: context.md:227-235 (Docker daemon), context.md:303-315 (context-scrubber plugin); reinforces existing `fails.md:300` Docker-unavailable family (now a 4th+ recurrence).
- **Rule it implies**: Infra/doc-touching implementation specs should name a non-daemon/non-plugin fallback check up front, not discover the gap at execute time — and record substituted evidence explicitly as "not a live-boot proof" rather than silently treating it as equivalent.

### 2026-08-06 — broker-failure-simulator — assumption
- **Mistake**: A product spec (and feature number) was allocated for chaos-testing infrastructure whose core justification (automated order execution) didn't exist yet in the platform, and whose CI prerequisite (DB service containers) was also absent — both discoverable at story time.
- **Evidence**: docs/roadmap/features/103-broker-failure-simulator/product-spec.md:9-14; context.md:19-24
- **Rule it implies**: Before `/sdd-story` commits an external-review item to spec-ready, grep for the prerequisite runtime/CI capability the story assumes exists; if absent, file it as a dependency-blocked idea rather than a draft spec.

### 2026-08-06 — trading-state-machine-invariants — scope-creep
- **Mistake**: Spec'd hardening/test infrastructure (property-based tests, and separately the feature-103 simulator) for an order-execution path that is still 100% human-initiated, with no unattended caller yet needing the invariant depth proposed.
- **Evidence**: docs/roadmap/features/104-trading-state-machine-invariants/context.md:22-24; feature.md:15
- **Rule it implies**: Before speccing invariant/property-based test suites for a subsystem, confirm the subsystem actually has the concurrency/autonomy profile (multiple unattended callers) that makes example-based tests insufficient — otherwise defer until that capability exists.

### 2026-08-06 — trading-crash-consistency — assumption
- **Mistake**: Product spec for a CI-heavy test suite (crash injection across 3 services) was written without first checking whether CI had the prerequisite infrastructure (ephemeral Postgres/service containers) — a gap already documented in a sibling feature's context.md.
- **Evidence**: docs/roadmap/features/105-trading-crash-consistency/context.md:16-24 (feasibility re-check found the gap same-day, citing 103's context.md as prior knowledge)
- **Rule it implies**: Before `/sdd-story` scopes a CI-infrastructure-dependent test suite, check sibling/dependency features' context.md for known infra gaps — a feasibility check belongs before product-spec drafting, not after.

### 2026-08-06 — market-data-freshness-and-quality-gate — scope-creep
- **Mistake**: Product spec born from an external risk-review checklist item proposed a full new service surface (proto+config+DB) before checking whether an existing code path already covered the cheap, high-value part of the requirement.
- **Evidence**: docs/roadmap/features/106-market-data-freshness-and-quality-gate/context.md:20-26
- **Rule it implies**: Before scoping new infrastructure from an externally-sourced requirement, do a quick grep for an existing enforcement/hook point that could absorb the minimal viable version first.

### 2026-08-06 — live-capital-canary-rollout — scope-creep
- **Mistake**: /sdd-story drafted a full product spec for a safety-control/rollout mechanism whose target capability (automated strategy-to-order execution) does not exist and isn't roadmapped, sourced directly from an external risk-review checklist item rather than a verified codebase gap.
- **Evidence**: docs/roadmap/features/107-live-capital-canary-rollout/context.md:18-26
- **Rule it implies**: When a product spec originates from an external review/list item, /sdd-story (or the gate before /sdd-design) must confirm the capability the control would govern already exists or is actively roadmapped before drafting FRs — a one-line feasibility check, not a full design debate.

### 2026-08-06 — trading-safety-dashboard-slos — assumption
- **Mistake**: A feature's story cited upstream instrumentation features (100–107) by number as its data source without re-verifying, at spec/feasibility time, that those features were still scoped to emit that telemetry — several had been demoted/rescoped by the time of the recheck.
- **Evidence**: docs/roadmap/features/108-trading-safety-dashboard-slos/context.md session 2026-08-04T01:00:00Z; product-spec.md:98-100
- **Rule it implies**: when a feature's FRs depend on named upstream feature numbers, /sdd-design Phase 0 recon must check each cited dependency's current `feature.md` lifecycle status, not assume the roadmap-order description still holds.

### 2026-08-06 — exactly-once-order-intent — assumption
- **Mistake**: Across five design-debate rounds, every SQL fragment for a new table's state column used string literals (`WHERE state = 'pending'`) as narrative shorthand. A later round explicitly confirmed the column's real type — `SMALLINT` mapped to a proto enum, following this service's own `credential_status` precedent — but nothing in that confirmation retroactively corrected the SQL already written against the wrong assumed type. Comparing a `SMALLINT` column to an unknown-type string literal fails at parse time (`invalid input syntax for type smallint: "pending"`), which would have broken the new table's own index creation and every reactive/sweep query if shipped as literally drafted — caught only by a dedicated adversarial round explicitly re-reading the confirmed column type against the accumulated SQL.
- **Evidence**: `docs/roadmap/features/101-exactly-once-order-intent/design.md` § Chosen Approach (integer `IntentState*` constants replacing the string literals) and § Rounds; `docs/roadmap/features/101-exactly-once-order-intent/context.md` § Session 2026-08-06 — sdd-design, rounds 6-7.
- **Rule it implies**: extends **C-01** — when a design round confirms or changes a column's real type mid-debate, that round's synthesis must explicitly re-walk every SQL fragment drafted in prior rounds against the confirmed type, not just record the confirmation as a standalone fact. A type confirmation that doesn't retroactively audit already-written SQL is itself an incomplete fix — the same trap as narrowing-scope "already correct" claims (see the 080/2026-07-30 entry above), just for a column's type instead of a code path's behavior.

### 2026-08-06 — broker-state-reconciliation — assumption
- **Mistake**: A design round added a new audit column to a table's schema and correctly updated both of that table's `AFTER`/`BEFORE` trigger functions to copy the new column through (verified: both build their `INSERT` from an explicit named column list, not a `NEW.*` passthrough, so this part of the reasoning was genuinely careful) — but never checked the *actual write path* that populates the row in the first place. That write path was an `INSERT ... ON CONFLICT (...) DO UPDATE SET <named columns>` statement whose `ON CONFLICT` branch is the one that fires on every runtime call against an already-seeded row — and the new column was absent from both the `INSERT` column list and the `DO UPDATE SET` clause. The schema and both triggers were "done"; the one statement that actually needed the new value never got it, so the column would stay `NULL` forever and the entire audit-trail goal would silently fail to materialize despite every other piece of the design being correct.
- **Evidence**: `docs/roadmap/features/102-broker-state-reconciliation/design.md` § "Critical completeness fix, also folded in directly"; `docs/roadmap/features/102-broker-state-reconciliation/context.md` § Session 2026-08-06, round 3 adversary finding, verified directly against `services/xstockstrat-config/migrations/001_config_tables.up.sql` and `010_config_audit_insert_trigger.up.sql`'s real trigger bodies.
- **Rule it implies**: extends **C-01**/the "verify mechanics, not just surface shape" family (see the 030/2026-08-06 insights.md entry and the 101/2026-08-06 SQL-literal entry above) — when a new column is added for a downstream consumer (a trigger, a report, an audit filter), the design must trace the value **forward from its origin**: which statement actually populates it on every code path that writes the row, not just which statements copy it onward once it exists. Reviewing "does the trigger propagate this" without first confirming "does the base write statement set this" checks the easier half of the chain and misses the half that actually matters.

### 2026-08-06 — backtest-debug-info — assumption
- **Mistake**: Code assumed a proto field named `bar.timestamp` existed on `marketdata_pb2.Bar` for years (six call sites in `xstockstrat-analysis`'s `servicer.py`); the real field is `bar.time`. The bug was invisible because every test built bars with `MagicMock`, which returns a truthy value for *any* attribute access instead of raising `AttributeError` on a nonexistent field — so the type-mismatch never surfaced until this feature mandated real `Bar` proto fixtures for a diagnostics test.
- **Evidence**: `docs/roadmap/features/064-backtest-debug-info/context.md` session "2026-07-09 — sdd-spec" ("Confirmed the latent bar.timestamp bug..."), "Steps 8–11" (fix + real-fixture test).
- **Rule it implies**: `MagicMock`-based proto stand-ins can hide wrong-attribute-name bugs indefinitely; any step that reads/asserts on proto field values should use a real message instance, not a `MagicMock`, in the same step it's introduced.

### 2026-08-06 — fix-backfill-timeframe-enum — migration
- **Mistake**: A step authoring a DB migration (`003_canonicalize_ohlcv_timeframe`) was marked `blocked` on the reasoning that F-05 requires the migration to be executed against a live database in the authoring session to count as verified — this environment had neither `migrate` nor a running Docker daemon. Left uncorrected, this would have permanently stranded the feature: `/sdd-execute` never flips `feature.md` to `code-completed` while a step stays `blocked`, `/promote` harvests only `code-completed` features, and the execute loop's ALL-DONE path would still open the integration PR while the feature sat unshippable in `main-dev`. The user challenged the premise directly; a repo-precedent check (`008-signal-source-registry` step 3 marked `done` on identical review-based verification, no live-DB round trip evidenced) showed the bar had no support anywhere else in this repo's actual practice. Retracted; the step was completed via SQL review against DDL facts, matching `008`'s precedent, with the DBA + service-owner sign-off gate (the actual safety net) left unchanged.
- **Evidence**: `docs/roadmap/features/080-fix-backfill-timeframe-enum/context.md` § "Session 2026-07-30 — step 5 unblocked (user-directed correction)"; `docs/roadmap/features/008-signal-source-registry/implementation-spec.md` step 3.
- **Rule it implies**: F-05 does not require a live database in the authoring session to mark a migration step verified — a documented SQL review against the DDL facts (PK, hypertable/partitioning column, compression status) is this repo's actual, precedented bar. Before marking any migration step `blocked` for lack of a runnable environment, check for repo precedent first — and weigh the severe downstream consequence (the feature can never reach `code-completed`) before applying a stricter bar than the repo has ever actually enforced. Strong candidate for promotion to a binding note near **F-05** in the Constitution, since the mis-application nearly stranded a shipped feature.

### 2026-08-06 — ui-revamp-opportunities-first — assumption
- **Mistake**: A "matches the handoff" fidelity sign-off was made via content-only review, which missed that the Screener's results table was a raw `<table>` (not the shared `<Table>` component that wraps `overflow-auto`) and overflowed the phone viewport, clipping a column. The same mistake pattern recurred immediately after in a different form — the shared header itself (fixed-width `AccountSelector` + a newly added Copilot toggle button) also overflowed the phone frame by 101px on all three `/trader/*` pages, undetected until a dedicated scripted sweep was added.
- **Evidence**: `docs/roadmap/features/083-ui-revamp-opportunities-first/context.md` "Screener mobile responsiveness fix" + "phone-frame overflow sweep (all screens)" sessions; `services/xstockstrat-ui/e2e/mobile-overflow.spec.ts`.
- **Rule it implies**: a "fidelity matches handoff" claim on any UI feature must be backed by an automated mobile-overflow assertion across every route, added at the same step the fidelity claim is made — not deferred to a later sweep.

### 2026-08-06 — ui-revamp-opportunities-first — assumption
- **Mistake**: The Strategies screen's header/stat-tile "N active" count double-counted paused strategies, because it was not using the same `active && live_enabled` derivation the per-row State badge used — a status derived from two independent boolean fields was computed separately on three rendering surfaces (header, stat tile, per-row badges) and drifted apart silently. Fixed by aligning all three surfaces on one derivation.
- **Evidence**: `docs/roadmap/features/083-ui-revamp-opportunities-first/context.md:571-579`, "Handoff-fidelity — second review pass" session.
- **Rule it implies**: a status derived from more than one independent field must be centralized in one place (a shared selector/helper), never recomputed per rendering surface — recomputing invites silent drift between surfaces.

### 2026-08-06 — ui-revamp-opportunities-first — assumption
- **Mistake**: Assumed the Playwright e2e **global-setup preflight** chromium launch would honor the same `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH` override already used by the chromium *project* config in `playwright.config.ts` — it didn't, silently failing e2e only in environments (sandboxes) where the pinned Playwright browser build differs from the pre-installed one (a no-op in CI, where the pinned build matches).
- **Evidence**: `docs/roadmap/features/083-ui-revamp-opportunities-first/context.md` 2026-08-02 session ("Test-infra fix (needed to run e2e in this sandbox)"); `services/xstockstrat-ui/e2e/global-setup.ts`.
- **Rule it implies**: when a test-runner config exposes an env-var override in more than one place (project config + global setup/preflight), verify both paths honor it together — a partial override is a silent, environment-dependent test failure, not a loud one.

### 2026-08-07 — watchlist-screen-improvements — assumption
- **Mistake**: An un-keyed master-detail component with per-piece local state (a strategy picker's selected value, an inline-rename draft) silently carries that state across a list-item switch, because switching selection re-renders the same component instance rather than remounting it. The design debate rediscovered this same leak twice for two different pieces of local state, each time patched with its own hand-rolled `key`-scoped wrapper subcomponent, before recognizing the pattern and closing the whole class in one step (`key={selected.id}` on the parent).
- **Evidence**: `docs/roadmap/features/110-watchlist-screen-improvements/design.md` § Chosen Approach point 4, § Rejected Alternatives (per-piece-of-state keyed subcomponents); `docs/roadmap/features/110-watchlist-screen-improvements/context.md` sdd-design session (rounds 3-5 summary).
- **Rule it implies**: when designing a master-detail UI where the detail pane holds any local state (an in-progress edit, a picker selection, a draft), key the detail component on the selected item's id from the start — don't wait for the leak to surface once per state variable. Verify the remount's cost against the app's actual query `staleTime`/cache config before assuming a whole-component key is too expensive; a componentized fix for each symptom is a sign the systemic fix (the outer key) was skipped.

### 2026-08-07 — exit-cooldown — assumption
- **Mistake**: A 6-round adversarial design debate specified a new upsert method
  (`upsert_entry`) that INSERTs a subset of a table's columns ("touching only the `last_entry_at`
  column") without ever tracing that INSERT against the table's actual `NOT NULL` constraints on
  the OTHER columns. `analysis.strategy_cooldowns.last_exit_at` was `NOT NULL` (migration 009,
  safe when the only writer always supplied a real timestamp) — `upsert_entry` can now INSERT a
  brand-new row for a pair that has never exited (a boot-time backfill, or a live entry with no
  prior exit history), which PostgreSQL rejects outright. Six rounds of architectural debate
  (bar-replay windows, boot-time backfill races, alert suppression) never surfaced this because
  the debate operated entirely at the design-prose level ("touching only X column") without
  re-deriving the actual `INSERT` statement's full column list against the schema.
- **Evidence**: `docs/roadmap/features/116-exit-cooldown/implementation-spec.md` Deviation Log,
  "Step 4"; `services/xstockstrat-analysis/migrations/009_strategy_cooldowns.up.sql:9`
  (`last_exit_at TIMESTAMPTZ NOT NULL`); `012_strategy_cooldowns_last_entry_at.up.sql` (added
  `ALTER COLUMN last_exit_at DROP NOT NULL` mid-Step-4, not part of the original migration
  design).
- **Rule it implies**: when a design adds a new writer (upsert/insert method) to an EXISTING
  table, verify its full `INSERT` column list against every `NOT NULL`/`CHECK` constraint on that
  table — not just the column the writer is described as "touching" — before the design debate
  concludes. A design-prose description of "the SQL only changes column X" is a claim about the
  UPDATE branch of an upsert; the INSERT branch is a different code path with different
  constraints and needs its own check. Same family as the 2026-07-29 (080) "absence claim"
  pattern, applied to schema constraints instead of code assumptions.

### 2026-08-07 — exit-cooldown — assumption
- **Mistake**: Adding a new cross-cutting state-machine mechanism (bar-replay-on-first-seen-key)
  to an already-tested class silently turned one existing, passing test
  (`test_write_cooldown_failure_never_propagates`) into a false-positive green: the test
  hand-seeded `loop._last_state[key] = True` to represent "already in position" without also
  seeding the new `_replayed` set, so the new replay step ran on an empty bar window, reset
  `in_position` back to `False`, and the exit branch the test claimed to exercise (`upsert_exit`,
  the write-failure path under test) never ran at all. The test still asserted "no exception
  propagates," which trivially held for code that was never reached — it kept passing while
  testing nothing.
- **Evidence**: `docs/roadmap/features/116-exit-cooldown/implementation-spec.md` Deviation Log,
  "Step 10/11" ("pre-existing `TestLiveEvaluationLoopCooldown` tests broke under replay");
  `services/xstockstrat-analysis/tests/test_live_loop.py::TestLiveEvaluationLoopCooldown::test_write_cooldown_failure_never_propagates`
  (fix added `repo.upsert_exit.assert_awaited_once()`).
- **Rule it implies**: when a test seeds mock/fixture state to represent an *outcome* of a prior
  code path (e.g. `_last_state[key] = True` standing in for "replay already resolved this key"),
  adding new state-producing machinery upstream of that outcome (a replay step, a hydration step)
  can silently short-circuit the path the test exists to cover. A test whose seeded state
  represents an outcome rather than a cause is fragile to exactly this kind of change — prefer
  seeding the actual precondition state (here, `_replayed.add(key)`) so new upstream logic can't
  quietly bypass the assertion, and add a positive "the thing under test actually ran"
  assertion (a mock call-count check) alongside any negative "no exception" assertion so a
  silent bypass fails loudly instead of passing vacuously.

### 2026-08-08 — screener-data-readiness-polling — assumption
- **Mistake**: a design proposal for a Screener recheck/polling feature narrowed the recheck
  request to only the still-pending symbols to save quota — the same bug class as the
  `fix-mcp-screener-correctness` entry above (`coverage_gaps` computed after truncation), just
  relocated from server-side rank/floor truncation to client-side symbol narrowing. Any
  universe-relative diagnostic (here, `_normalize_universe`'s min-max score, `screener.py:388-416`)
  silently breaks when computed from a truncated/narrowed subset instead of the original full
  scan — in the common one-symbol-still-pending case, `lo == hi` for every criterion and every
  score collapses to a content-free `0.5`. Caught by the design-adversary before implementation,
  not by a later test or review.
- **Evidence**: `docs/roadmap/features/118-screener-data-readiness-polling/design.md` §
  Chosen Approach / Rejected Alternatives; the design-adversary's round-1 objection (context.md
  "sdd-design (quick)" session).
- **Rule it implies**: this generalizes the `fix-mcp-screener-correctness` rule beyond
  truncation specifically — **any value computed relative to a result set's full membership**
  (universe-relative normalization, cross-row ranking, a percentile, a min/max) must be
  recomputed from the *original* full set whenever a "just re-check a subset" optimization is
  proposed, not from the subset alone, regardless of which layer (server truncation vs. client
  narrowing) does the subsetting. Worth promoting to a Constitution ID if this recurs a third
  time in a different feature.

### 2026-08-08 — screener-data-readiness-polling — assumption
- **Mistake**: a `useEffect` meant to fire "once per poll attempt" was keyed on
  `[poll.data, poll.error]` (a TanStack `useQuery` result's data/error fields) instead of
  `[poll.dataUpdatedAt, poll.errorUpdatedAt]`. TanStack Query's structural sharing reuses the
  previous `data` object reference when a new response is deeply equal to the last one — and for
  this feature that's the *normal* case, not an edge case: a still-pending row comes back
  byte-identical on every 60s retry until the underlying data resolves. The effect fired once on
  the first response and then never again for identical-valued retries, freezing the page-level
  attempt counter at 1 forever, even though the query's own internal counter (used inside
  `refetchInterval`) correctly kept incrementing and correctly stopped polling at the cap. Net
  effect: the UI silently claimed "Checking… attempt 1 of 5" forever instead of ever showing
  "Gave up" — a dishonest-status bug in a feature whose entire purpose is honest status. Caught by
  actually running the (not-yet-committed) Step 3 Playwright suite against the real
  implementation as the TDD-gate green run, not by design review or a code read.
- **Evidence**: `docs/roadmap/features/118-screener-data-readiness-polling/implementation-spec.md`
  Deviation Log, "Step 2"; `services/xstockstrat-ui/src/app/insights/screener/page.tsx` (the fixed
  `useEffect`); `e2e/insights/screener.spec.ts`'s two cap-exhaustion tests.
- **Rule it implies**: any effect (or other reference-identity-keyed logic) that must fire once
  **per fetch attempt** on a TanStack `useQuery`/`useInfiniteQuery` result must key on a
  timestamp field (`dataUpdatedAt`/`errorUpdatedAt`) or an explicit counter
  (`dataUpdateCount`/`errorUpdateCount`), never on `data`/`error` object identity — structural
  sharing collapses identical-valued responses to the same reference by design, and "the response
  didn't change" is often the expected, repeated case for a polling/recheck feature, not a rare
  one. A design or spec review reading the hook code in isolation is unlikely to catch this
  because the bug only manifests when a real request/response round-trip actually happens with
  repeated identical payloads — it requires exercising the real behavior, not just reading the
  wiring.

### 2026-08-09 — shadcn-migration-medium-confidence — assumption
- **Mistake**: `design.md` (§ Round 3 override, FR-13) assumed a not-yet-installed shadcn
  primitive's polymorphic-slot API — `NavigationMenuLink render={<Link href="..." />}` — by pattern
  -matching this codebase's `combobox.tsx`, which is a **Base UI** (`@base-ui/react`) compound
  component using the newer `render`-prop convention. `navigation-menu.tsx` is not Base UI: the
  `radix-ui` unified npm package's `navigation-menu` entrypoint is a 3-line re-export of
  `@radix-ui/react-navigation-menu@1.2.22`, which is the **classic** Radix Primitives API —
  `forwardRef`-built, `asChild`-based, zero `render` occurrences anywhere in its compiled source.
  `design.md` itself had already flagged this exact pairing as "not independently confirmed for
  `navigation-menu.tsx` specifically" (a real, useful hedge — recon.md's live `WebFetch` against
  shadcn's docs confirmed *standalone Link usage* but never checked *which prop API* backs it), and
  the implementation-spec's Step 17 instructed verifying it against the CLI-generated file before
  use — which is what caught it before any wiring was written on the wrong assumption.
- **Evidence**: `docs/roadmap/features/121-shadcn-migration-medium-confidence/context.md` Step 17;
  `node_modules/.pnpm/@radix-ui+react-navigation-menu@1.2.22.../dist/index.mjs:372,804` (`forwardRef`
  + `var Link = NavigationMenuLink`); `services/xstockstrat-ui/src/components/shared/
  PlatformHeader.tsx`'s Step 18 `asChild` usage.
- **Rule it implies**: in a shadcn-CLI-based codebase mixing two component families (this app has
  both classic Radix primitives like `select.tsx`/`dialog.tsx` and Base UI compounds like
  `combobox.tsx`/`input-group.tsx`), never assume a not-yet-installed primitive's polymorphic-render
  API from a sibling primitive already in the codebase — the two families use different prop names
  (`asChild` vs `render`) for the same concept, and picking the wrong one silently fails at runtime
  (the child never actually renders as the intended element) rather than at compile time in most
  cases. Confirm the prop against the actual installed package (or the CLI-generated file, once
  added) before writing call-site code, exactly as this step's own instructions already required —
  the win here was following that instruction, not skipping it under time pressure.

### 2026-08-10 — unified-symbol-page — assumption
- **Mistake**: A design that **consolidates several existing per-entity pages into one** inherited
  the narrowest source page's existence-gate as the gate for the *entire consolidated page* — round
  1–3 of the debate kept `/trader/positions/[symbol]`'s original all-or-nothing pattern (no position
  found → render only an `EmptyState`, stop) without questioning it, even though the whole point of
  the new sections being added (Opportunity/Readiness/Fundamentals/Screening/Backtests/Backfill) was
  to serve symbols the user does **not** hold — exactly the case the inherited gate excludes. Three
  rounds of otherwise-rigorous adversarial review (each catching real, unrelated defects) missed
  this because each was scoped to reviewing *changes* to the proposal, not re-deriving the page's
  reachability from the product spec's own Problem Statement. Only round 4's adversary, prompted to
  re-check reachability specifically, caught that the feature's headline content would be
  unreachable for its stated primary audience.
- **Evidence**: `docs/roadmap/features/125-unified-symbol-page/design.md` § Chosen Approach ("Page
  structure — sections gate independently of position existence"), § Rejected Alternatives ("096's
  original all-or-nothing position gate"); `context.md` § Session 2026-08-10 (sdd-design), round 4.
- **Rule it implies**: when a design **reuses an existing page as the base for a consolidation
  feature**, explicitly re-derive which of the base page's existing conditional-render gates still
  make sense once new, differently-scoped sections are added — an entity-existence gate (position
  found/not-found) that was correct for the base page's original narrower purpose can silently
  exclude a *new* section's entire intended audience. A design round should ask "does every new
  section render for the audience its own FR describes, independent of the base page's original
  gate?" as a named check, not rely on catching it incidentally during an unrelated objection pass.

### 2026-08-10 — unified-symbol-page — assumption
- **Mistake**: Within a single design debate, an unverified claim survived from one round into the
  next **twice**, each time used to justify a real architectural decision before being caught by the
  following round's adversary: (1) round 1 proposed reusing `ScreenResult.gap`/`criterion_scores` as
  a "safe" single-symbol screening mitigation without checking those fields actually existed or
  carried the claimed meaning — both were wrong (`gap` is an unrelated backfill date-range;
  `criterion_scores` is fed by the exact broken normalization the mitigation claimed to avoid); (2)
  round 3 justified adopting cross-segment BFF-client reuse partly by citing "`listBacktests` is
  already dual-registered in both `traderBff.ts` and `insightsBff.ts`" as precedent — grep-verified
  false in round 3's own adversary pass (`listBacktests` exists only in `insightsBff.ts`). Both
  false claims were internally generated by the debate's own proposer role (not carried in from
  recon or the product spec), and both survived exactly one round before a dedicated adversarial
  re-verification pass caught them — the debate protocol's structure (adversary attacks the
  proposal, not just the objections) is what caught it, but the claims themselves originated inside
  the "trusted" synthesis a proposer round produces.
- **Evidence**: `docs/roadmap/features/125-unified-symbol-page/design.md` § Rejected Alternatives
  ("Reusing `ScreenResult.gap`/`criterion_scores`..."); `context.md` § Session 2026-08-10
  (sdd-design), round 1→2 and round 2→3 transitions.
- **Rule it implies**: extends the recurring "verify a claim against the actual codebase before
  treating it as ground truth" family (2026-07-27/072, 2026-07-30/080, 2026-08-06/mcp-config-
  management) into the design-debate protocol itself — a proposer round's own citations are not
  exempt from verification just because they originated inside the "trusted" design process rather
  than from an external source; each adversary round should spot-check at least one load-bearing
  factual claim from the *current* proposal against the actual code, not only attack the proposal's
  architecture-level reasoning.

### 2026-08-09 — shadcn-migration-medium-confidence — assumption
- **Mistake**: `implementation-spec.md`'s Step 26 gave a literal code sample wrapping a set of
  full-page-navigation `<Link>`s in `Tabs`/`TabsList`/`TabsTrigger asChild` (`config-ui/page.tsx`'s
  ENV/MODE switcher) to reproduce a segmented-control look. This compiled and looked identical
  visually, but `@radix-ui/react-tabs@1.1.21`'s `TabsTrigger` hardcodes `role: "tab"` on its own
  element (`index.mjs:114`); with `asChild`, Radix's Slot merges that explicit role onto the child
  `<Link>`, overriding its implicit `role="link"` (an explicit ARIA role always wins over an
  implicit one). `e2e/config-ui/env-mode-switcher.spec.ts`'s `getByRole('link', ...)` assertions
  — all correctly written against the pre-migration DOM — failed 4/4 outright (not flaky, not
  timing — "element(s) not found"), because the actual accessible role had silently become "tab".
  Caught only by actually running the e2e suite against the real change (mandated by this step's
  own TDD note: "expected-pass... run unmodified first and record the actual result, don't assume"),
  not by reading `tabs.tsx`'s wrapper code or the shadcn docs, which don't surface Radix's internal
  role hardcoding.
- **Evidence**: `docs/roadmap/features/121-shadcn-migration-medium-confidence/context.md` Steps
  26-27; `node_modules/.pnpm/@radix-ui+react-tabs@1.1.21.../dist/index.mjs:114`
  (`role: "tab"`); `services/xstockstrat-ui/src/app/config-ui/page.tsx`'s reverted markup + inline
  comment.
- **Rule it implies**: a shadcn/Radix primitive whose whole purpose is to express a specific ARIA
  role (`Tabs`→`role="tab"`, `RadioGroup`→`role="radio"`, etc.) will **assert that role on its
  trigger element regardless of `asChild`**, because the role is the primitive's entire semantic
  contract, not an incidental style choice. Wrapping a control in one of these primitives is safe
  only when the control's real interaction model matches that role (client-side panel/option
  switching) — if the control actually does something else (a full navigation, an arbitrary async
  action), styling it to *look* like a tab/radio/etc. via CSS on the plain underlying element (as
  the pre-migration code did) is correct; reaching for the ARIA-role-bearing primitive is not a
  safe "just for the styling" substitution, even though it compiles cleanly and passes a build. This
  generalizes the render-vs-asChild lesson above: verify a primitive's *behavioral* contract against
  the actual use case, not just its *prop* API, before adopting it for a styling-only motive.

### 2026-08-10 — shadcn-sidebar-visual-rewrite — assumption
- **Mistake**: A `test` step's Verification assumed a local Playwright red-before-green run against
  `pnpm dev` was practical in the execute sandbox. It is **not** for the full suite: `xstockstrat-ui`'s
  dev-mode on-demand compiler took **88.6s to compile a single route** (`/config-ui/sources`, 13,610
  modules) on first hit, and `warmup.setup.ts` pre-warms 21 routes serially (regardless of the test's
  own `Promise.allSettled` parallel fetch), so the warmup alone needs many minutes before any assertion
  runs — confirmed genuine compile slowness via `ps`/CPU (4 CPU / 15GB, `next-server` near 100% CPU),
  not a hang or a code defect. **But the first-drafted conclusion — "any live e2e is impractical here,
  fall back to `tsc`/`lint`/`--list` only" — was too pessimistic** (corrected same session): only the
  *untargeted, full-suite warmup* is impractical. A **scoped** run —
  `playwright test <file> --project=chromium --no-deps` (skips the `setup` project's 21-route
  dependency) plus manually pre-warming just the 1–2 routes the target spec visits (a plain `curl` with
  a hand-signed test JWT cookie, ~10–30s/route on first hit) — is fully practical and completed a genuine
  RED (3 real failures, right reasons) then GREEN (9/9) cycle in well under a minute once warm; the step
  was re-verified this way and marked `done` on the real result. Reserve the `tsc --noEmit` +
  `pnpm run lint` + `playwright test --list` substitute (`reference/sequential-mode.md`'s pre-authorized
  fallback — which genuinely does **not** verify runtime DOM/CSS/ARIA behavior: chevron rotation,
  `data-state` transitions, new element presence) only for when even the scoped, pre-warmed run still
  times out. Real full verification still happens when CI runs the suite against a **production** bundle
  (`pnpm build && pnpm start`, no on-demand compilation).
- **Evidence**: `docs/roadmap/features/126-shadcn-sidebar-visual-rewrite/implementation-spec.md` §
  Deviation Log (Step 3, updated with the corrected narrative); `context.md` session
  `sdd-execute (sequential)` step-loop + Step 3 entry.
- **Rule it implies**: before concluding "this sandbox can't run Playwright e2e for this `xstockstrat-ui`
  feature," try the narrow path first — `--project=chromium --no-deps` to skip `warmup.setup.ts`'s full
  route sweep, plus a manual `curl`-with-signed-JWT pre-warm of only the route(s) the target spec visits.
  This generalizes the `fails.md` 2026-08-05 `frontend-reverse-proxy` sandbox-capability-gap pattern
  (there: Docker unavailable) to a second axis — dev-mode compile is too slow for a *full* `pnpm dev`
  Playwright run — while narrowing the fix to the scoped run; use `tsc`+`lint`+`--list` only as the
  last-resort fallback, and treat the integration PR's CI run (production bundle) as the definitive
  red/green signal.
- **Merged from**: 2 entries (both 2026-08-10) — the original "live e2e impractical, fall back to `lint`/`--list`" entry and its same-session correction ("scoped `--project=chromium --no-deps` run IS practical").

### 2026-08-10 — shadcn-sidebar-visual-rewrite — assumption
- **Mistake**: a Playwright assertion checking a Tailwind `rotate-90` utility's effect via
  `expect(locator).toHaveCSS('transform', ...)` silently and consistently read `"none"` in both the
  pre- and post-toggle state — not because the CSS rule wasn't applied, but because **Tailwind v4's
  bare `rotate-*`/`scale-*`/`translate-*` utilities set the standalone CSS `rotate`/`scale`/
  `translate` property directly**, not the composed `transform` property, unless the separate
  `.transform` utility class is also present to fold them in (confirmed by reading the generated
  stylesheet rule directly: `.group-data-[state=open]/menu-button:rotate-90:is(:where(.group/
  menu-button)[data-state="open"] *) { rotate: 90deg; }` — no `transform` property anywhere in that
  rule). The class list and `data-state` attribute were both correct at every step; only the test's
  chosen CSS property to inspect was wrong, which read as a false implementation bug until the
  actual generated CSS was inspected directly (`document.styleSheets` + `getComputedStyle().rotate`).
- **Evidence**: `docs/roadmap/features/126-shadcn-sidebar-visual-rewrite/implementation-spec.md` §
  Deviation Log, Step 3; `services/xstockstrat-ui/e2e/mobile-sidebar.spec.ts`'s chevron test
  (`toHaveCSS('rotate', ...)`, not `'transform'`).
- **Rule it implies**: in this codebase (Tailwind v4), a Playwright/e2e assertion verifying a bare
  rotate/scale/translate utility's effect must check `getComputedStyle`'s own `rotate`/`scale`/
  `translate` property, not `transform` — `transform` only reflects these utilities when the
  element *also* carries the `.transform` class. When a rotation/scale assertion mysteriously stays
  "none"/unset on both sides of a toggle, inspect the actual generated stylesheet rule
  (`document.styleSheets`) before assuming the underlying app code is broken.

### 2026-08-10 — shadcn-sidebar-visual-rewrite — assumption
- **Mistake**: a 3-round design debate (feature 126) approved an implementation of shadcn's
  "Collapsible SidebarMenu" pattern that verified its **visual styling** against the reference
  (`ui.shadcn.com/docs/components/sidebar`) but never checked the reference's **actual DOM
  composition**. The result omitted the `SidebarMenu`/`SidebarMenuItem` wrapper shadcn's own
  pattern always includes, and reused an unrelated `group/menu-button` name for the chevron's
  scope instead of the reference's own `group/collapsible`. Neither `design-proposer` nor
  `design-adversary` fetched the live shadcn docs page in any round — all cited evidence was
  `recon.md`'s codebase citations, which by construction can only describe the *consuming*
  codebase, never the external reference it's supposed to match. The gap surfaced only when the
  user compared a rendered screenshot against the real reference page after implementation.
- **Evidence**: `docs/roadmap/features/126-shadcn-sidebar-visual-rewrite/design.md` § ADDENDUM
  2026-08-10; `context.md` post-checkpoint session entries.
- **Rule it implies**: when a feature's explicit acceptance criterion is "match an external
  reference" (a live docs page, a design system, another product's UI), the design-phase debate
  must ground at least one round's evidence in the **actual reference itself** — a live fetch of
  its real markup/composition, not just its rendered visual description — not only in this
  codebase's own `recon.md` citations. `recon.md` can prove what *our* code does; it can never
  prove what the *reference* does. A future `/sdd-design` round debating an external-reference-match
  feature should include a `WebFetch`/reference-inspection step in Phase 0 Recon, not defer that
  check to a human eyeballing a screenshot after the code already shipped.

### 2026-08-13 — fundamentals-provider-alternative — assumption
- **Mistake**: The design-proposer's first-round approach for swapping a provider behind an
  existing interface (`source.FundamentalsSource`, feature 059's FMP integration) framed the change
  as "add a new client + point construction at it," and its own "PROTO" section correctly caught 3
  provider-named doc-comments needing a text edit — but the proposal never extended that same
  literal-string audit to the *service code itself*: 7 live config-key reads
  (`"marketdata.fmp.enabled"` etc.) plus provider-named error text, alert title/body, and comments
  scattered across `marketdata_service.go`/`main.go` and their tests all reference the old provider
  by name. Left unaddressed, a subsequent "remove the old provider" migration would delete the old
  provider's config rows while the code kept reading the old literal key name — silently disabling
  the feature (config falls through to its Go-coded `false` default) rather than erroring loudly.
  Caught only by the design-adversary explicitly re-reading the cited service-code line ranges
  recon.md had already surfaced, not by the proposer that first drafted the change.
- **Evidence**: `docs/roadmap/features/129-fundamentals-provider-alternative/design.md` § Chosen
  Approach ("Mandatory scope correction" — full list of literal-string sites);
  `context.md` § Session 2026-08-13 — sdd-design (quick), Phase 1 Grilling bullet.
- **Rule it implies**: extends the 2026-07-30 "reinforces C-10(b) — every read path" family — when
  a design swaps *which* provider/backend/implementation serves an existing interface, grep for
  every literal reference to the *old* provider's name across the touched service (config-key
  strings, error/alert text, log messages, comments), not just its primary construction/registration
  site — a provider swap is not done until every string that names the old provider is either
  removed or made provider-agnostic. `recon.md`'s per-line config-read citations are exactly the
  evidence to re-check for this before approving a "replace provider X" design.

### 2026-08-13 — fundamentals-provider-alternative — assumption
- **Mistake**: `/sdd-spec` wrote Step 12's Instructions to require exercising a **fully deployed**
  `xstockstrat-marketdata` instance via `grpcurl` (TimescaleDB + xstockstrat-config + ledger +
  notify all running, `SetConfig` applied, `GetFundamentalsMulti` called against the real
  service) to close product-spec's AC-3. This is an anti-pattern for a spec'd verification step,
  independent of any one environment's limits: it directly contradicts the very insight the step's
  own Codebase Evidence cited as its justification for staying manual
  (`docs/roadmap/ledger/insights.md` 2026-07-30 `082-fix-fmp-config-boot-only` — "compose the proof
  from narrower unit facts plus one written, inspectable argument" instead of a fragile/
  disproportionate live-network end-to-end test). A full-stack deployed-instance smoke test is
  exactly that kind of fragile dependency, just moved from CI to a "manual" step instead of being
  designed away — it requires Docker/DB access most execution environments (including this
  session's sandbox) don't have, and it duplicates what two much narrower checks already prove:
  (a) a direct live call to the *external* API confirms the real data shape/units (what actually
  closed both of design.md's Open Risks here), and (b) the existing fake-backed unit tests
  (Steps 3, 6 — 15 passing tests) already prove the RPC/cache/quota-guard wiring is correct. The
  full-stack layer in between is thin, mechanical wiring the other two checks already cover
  end-to-end in substance, not just in form. The step was still marked `done` here, but only after
  an explicit escalation and a user sign-off accepting the narrower evidence — the spec itself
  should not have required the fragile path as its primary instruction in the first place.
- **Evidence**: `docs/roadmap/features/129-fundamentals-provider-alternative/implementation-spec.md`
  Step 12 Instructions (the `grpcurl`-against-deployed-instance requirement, citing the 082 insight
  in its own Codebase Evidence without fully applying its rule); `context.md` § Session
  2026-08-13 — sdd-execute (sequential), "Step 12 AC-3 smoke test" (the scope-constraint finding,
  the substituted live-API verification, and the `AskUserQuestion` closure).
- **Rule it implies**: extends the 082 insight from "keep a fragile live-network test out of CI"
  to "don't spec a fragile live-network test at all, even as a manual step" — when `/sdd-spec`
  writes an acceptance-criterion-closing verification step for "does this correctly integrate with
  a live external API," default to the **narrowest** live check that actually closes the risk (a
  direct call to the external API/service itself, e.g. via `curl`/the client library in isolation)
  rather than routing it through a fully deployed internal instance. A full-stack smoke test
  belongs to deployment/rollout verification (`docs/runbooks/config-rollout.md`'s gradual
  enablement), not to the implementation spec's own step list, unless the executing environment is
  *known* to have Docker/DB access — which cannot be assumed for every `/sdd-execute` session.

### 2026-08-13 — fundamentals-provider-alternative — scope-creep
- **Mistake**: Step 7's Codebase Evidence and Instructions scoped `FINNHUB_API_KEY`'s deployment
  wiring to exactly the 3 files FMP's own precedent visibly touches —
  `docker-compose.yml`/`.do/app.dev.yaml`/`.do/app.yaml` — because those were the files recon/spec
  actually grepped and cited. That's an incomplete picture of how a vendor credential reaches a
  running service: five more files carry the same key from GitHub Secrets through the deploy
  pipeline (`.github/workflows/deploy.yml`'s reusable `secrets:` input + substitution logic,
  `deploy-dev.yml`/`deploy-prod.yml`'s per-environment secret passthrough,
  `scripts/do-inject-prod-secrets.py`'s prod-recreate injection list used by `prod-up.yml`) plus
  two docs files (`docs/setup/digitalocean.md`'s GitHub Actions secrets table,
  `docs/runbooks/infra-cost-reduction.md`'s prod bring-up secret list) — none of which were in
  Step 7's `**Files**` or cited as Codebase Evidence, so none were touched. The feature merged
  code-completed with a real gap: pushing to `main-dev`/`main` would deploy with
  `FINNHUB_API_KEY` silently empty on every environment, because nothing in CI ever reads a
  `DEV_FINNHUB_API_KEY`/`PROD_FINNHUB_API_KEY` GitHub Secret into it. Caught only by the user
  after the integration PR was already open, not by any review gate — `/sdd-review impl-spec`'s
  overlap/criteria passes don't check "does every file that touched the *previous* instance of
  this pattern get touched again," and recon's own citation search stopped at the files the spec's
  own Instructions happened to name.
- **Evidence**: `docs/roadmap/features/129-fundamentals-provider-alternative/implementation-spec.md`
  Step 7 (`**Files**` list — only 5 entries, 3 of them deployment files, missing all deploy-workflow
  and injection-script files); the fix commit adding `FINNHUB_API_KEY` to
  `.github/workflows/{deploy,deploy-dev,deploy-prod,prod-up}.yml` and
  `scripts/do-inject-prod-secrets.py`; the new `docs/runbooks/add-data-source.md` § "Wiring a New
  Vendor Credential Through Deploy" checklist this mistake prompted.
- **Rule it implies**: when a design/spec step introduces a new vendor credential env var by
  mirroring an existing one's `.do/*.yaml`/`docker-compose.yml` wiring, recon must also grep for
  every other file that references the *existing* credential's name across the whole repo
  (`grep -rn FMP_API_KEY .` would have surfaced all 8 sites immediately, not just the 3 the spec's
  Instructions happened to already know about) — a credential is not "wired" until every file that
  carries its sibling credential from GitHub Secrets to the running container is updated in
  parallel. `docs/runbooks/add-data-source.md`'s new checklist section is the durable fix: future
  features get all 10 files (8 wiring + 2 docs) named up front instead of rediscovering them one
  broken deploy at a time.

### 2026-08-14 — strategy-user-ownership — assumption
- **Mistake**: across a 5-round design debate, every round's proposal contained at least one
  "already handles this"/"fully closed"/"the other three already accept X" claim that the very next
  adversary pass (or an extra verification pass) disproved by direct code read — `set_live_enabled`
  was claimed fixed but its SQL write kept a bare `WHERE strategy_id = $1` (no `user_id`); trading
  was claimed to "already enforce its own user_id-based authorization" when an already-recorded,
  open finding (TRADING-N1) says the opposite; `run_backtest` was claimed to already have a
  `ctx: Context` param (recon's own claim) when it didn't; a "no other consumer besides X" claim
  missed a second BFF call site (`traderBff.ts`) twice, for two different RPCs, in two different
  rounds.
- **Evidence**: `docs/roadmap/features/133-strategy-user-ownership/context.md` Session
  2026-08-14T06:00:00Z (full round-by-round breakdown); `services/xstockstrat-analysis/app/
  repositories/strategies.py:109-120`; `services/xstockstrat-trading/docs/
  context-constitution-findings.md:36`; `services/xstockstrat-agent/app/tools.py:378-384`.
- **Rule it implies**: a closure claim inside a design debate ("this fixes it," "already handles
  it," "no other consumer") is exactly as unverified as a closure claim in an implementation step —
  the adversary must re-grep every such claim in the SAME round it's made, not accept a proposer's
  self-report as evidence. This recurred 4+ times in one debate despite each prior instance being
  caught; treat "the proposer says X is closed" as a hypothesis to disprove, every round, not a fact
  once established in an earlier round.

- **A new proto field on a shared message breaks the agent's descriptor-parity projection test** — `xstockstrat-agent` `list_signal_sources` (and the backtest view) hand-project every field of a proto message and guard it with a `set(DESCRIPTOR.fields_by_name)` parity test. Adding a field to `ingest.SignalSource` / any such message without updating the agent projection fails CI at `test_*_projection.py`. When a `/sdd-spec` C-14 consumer scan enumerates surfaces for a proto change, include the agent's parity-guarded projections, not just the UI/BFF. (feature 134 — `reliability_weight` added to `SignalSource`; caught by CI, not the spec.)

- **A feature specced before a security-model feature lands must be re-owner-scoped at execute time** — feature 131 (live-strategy opportunity attribution) was specced before 133 (strategy ownership) merged; its global `list_live_enabled()` would have attributed another user's live strategy to this user's opportunity queue (IDOR) because `_compute_opportunities` became per-user under 133. When the merge order puts a security/ownership feature *before* a feature that reads the same data, re-verify every new cross-entity read is owner-scoped — don't trust the pre-security spec. (feature 131 D-1 — added a `user_id` owner-scope param to `list_live_enabled`.)

- **Removing a UI behavior (a "genuine replace") leaves an e2e that still asserts the removed behavior** — feature 134's FR-4 dropped `useSignalSources`' `analysis.signals.source_weights` config-blob parse (weight moved onto `SignalSource.reliabilityWeight`), but a separate spec (`value-persists-after-save.spec.ts`) still saved that config key and asserted the Sources weight column reflected it. It passed in isolation while the parse existed and only went red in CI once the parse was gone. When a step *removes* a data path a UI reads, grep the whole e2e suite for the removed key/behavior — the coverage for the removed path is a regression to delete, not just the new path to add. (feature 134 — caught by CI on the stacked 131 branch, not by the Step 8/9 UI work.)

### 2026-08-16 — shadcn-datatable-migration — assumption
- **Mistake**: a shared `DataTable` composite's row-click "interactive target" guard used the CSS
  selector `'a, button, [role="button"], [data-row-click-ignore]'` to detect a nested interactive
  element and skip firing `onRowClick`. But the composite *also* puts `role="button"` on the row
  itself (for a11y, when `onRowClick` is set) — so `.closest()` called from *any* click target inside
  the row, including plain non-interactive cell text, walks up and matches the row itself as the
  nearest `[role="button"]` ancestor-or-self. This made the guard return `true` unconditionally for
  every click in every `onRowClick`-enabled row, permanently short-circuiting `onRowClick` — a
  correctness bug shipped in the composite's first commit but invisible for 12 further migration
  steps because none of them happened to use `onRowClick` yet. Only surfaced when the first
  `onRowClick` consumer (the 13th step) exercised the path and its e2e suite failed 5/10 tests.
- **Evidence**: `docs/roadmap/features/135-shadcn-datatable-migration/context.md` Step 13 entry;
  `docs/roadmap/features/135-shadcn-datatable-migration/implementation-spec.md` Deviation Log "Step
  13 — composite `onRowClick` bug"; `services/xstockstrat-ui/src/components/ui/data-table.tsx`
  (`isInteractiveTarget`); confirmed genuine (not flake) via `git stash`/`pop` isolating the pre-fix
  composite and re-running `e2e/insights/backtest-coverage.spec.ts` — same assertion failure every
  time regardless of retries.
- **Rule it implies**: when a shared interaction guard checks "is this target inside an interactive
  ancestor" via a CSS selector, and the *container itself* is also marked with one of the guard's own
  matched roles/attributes for its own accessibility semantics (row gets `role="button"` for
  keyboard activation, guard also matches `[role="button"]`), the guard will self-match the container
  on its very first use — write a test that clicks a genuinely *non-interactive* cell inside an
  `onRowClick`-enabled row and asserts the row handler *does* fire, not just tests proving the guard
  blocks known interactive element types. A composite step's own unit test (Step 2 here) covered only
  the "blocks a nested interactive element" cases, not the "still fires for a plain click" case — the
  gap that let this ship silently through 12 steps before any code path exercised it.

### 2026-08-16 — shadcn-datatable-migration — assumption
- **Mistake**: recon's inventory (FR-1) claimed "15 sites, all four segments" via a full-repo grep,
  but missed `src/components/trader/SymbolScreening.tsx` — a table-rendering component added by a
  sibling feature (125) that merged mid-session, ahead of this feature's execution. The Steps 21-22
  re-spec gate (triggered by that same sibling merge) ran a fresh 3-agent recon pass, but scoped it to
  *re-verifying the already-known 15 sites'* Codebase Evidence against the post-merge tree — not to
  re-running an unbounded full-repo `<table`/`Table`-import grep from scratch. The missed table sat
  inside a *child component* (`SymbolScreening`) imported by a file the re-spec pass did re-check
  (`positions/[symbol]/page.tsx`) — a line-by-line re-read of that one file's own JSX would not have
  surfaced a table one import-hop away. Not found until Step 33's own final AC-1/AC-2 mechanical
  cross-check, the very last step, several steps after the point (Steps 21-22) where re-grounding
  against the sibling merge would have caught it cheaply.
- **Evidence**: `docs/roadmap/features/135-shadcn-datatable-migration/implementation-spec.md` §
  Re-spec Log, "Steps 34-35 added (Step 33's AC-1 sweep found a 16th table)"; the table now migrated
  as Steps 34-35, `src/components/trader/SymbolScreening.tsx`.
- **Rule it implies**: when a re-spec gate fires because a sibling feature merged mid-execution, the
  re-grounding recon must re-run the *original, unbounded* discovery sweep (e.g. the full-repo grep
  that built the inventory in the first place), not just re-verify the previously-found items against
  the new tree state. A merged sibling feature can add wholly new instances of the thing being
  inventoried, not just move the ones already known — re-verification-only recon is blind to that by
  construction. Candidate for a binding note in the re-spec-gate section of `reference/sequential-mode.md`
  (or the `/sdd-design` Phase 0 recon skill) if this recurs on a future feature.

### 2026-08-16 — signal-time-decay — assumption

- **Mistake**: Assumed that feature scope left the existing `signal_axis` data-model name unchanged; recon falsely concluded that a `decayed_value` column being added to a separate table was the full story. In fact the feature retargeted the entire decay computation to `signal_axis` (created by a prior feature), and the dormant spec-time assumption that "the existing column name is correct" was only caught at execute-time when `signal_axis` was the only write-target in the live schema.
- **Evidence**: `docs/roadmap/features/022-signal-time-decay/context.md` re-spec-gate block; implementation-spec.md Step 1 Deviation Log
- **Rule it implies**: Never assume a column/table name from a product-spec written before a predecessor feature landed; re-verify the live schema during the re-spec gate.

### 2026-08-16 — signal-time-decay — assumption

- **Mistake**: FR-5 referenced `session_end_seconds` as a config-key suffix without verifying whether the config service's WatchConfig stream delivered an integer or a float. At execute time the spec-time assumption of `int` was wrong — the live service yields a float and the code required an explicit `int()` cast.
- **Evidence**: `docs/roadmap/features/022-signal-time-decay/context.md` Step 3 Deviation Log
- **Rule it implies**: Always verify the Go/Python/Node native type returned for a config key at recon time, not just the human-readable semantics; cast explicitly at the call-site.

### 2026-08-16 — signal-time-decay — assumption

- **Mistake**: AC-1 stated the arithmetic as `(now - ingested_at) / half_life` without specifying the rounding behavior; the spec-time assumption that Python's `/` returns a float that can be directly compared against `1.0` was correct, but the assumption that `now_utc` should be captured before the `_drain_active_signals` await was wrong — capturing it before the await introduced a systematic undercount for long-lived signal lists. The fix was to capture `now_utc` after the await.
- **Evidence**: `docs/roadmap/features/022-signal-time-decay/context.md` Step 5 Deviation Log
- **Rule it implies**: In async Python, capture the "current time" sentinel after any significant await that might introduce wall-clock drift, not before.

### 2026-08-16 — signal-time-decay — assumption

- **Mistake**: The test file for the time-decay kernel was inferred from the module path without verifying whether the file was a new file or an existing partial — a pre-existing test stub with different fixture conventions was found at execute time, requiring fixture reconciliation that the spec hadn't budgeted.
- **Evidence**: `docs/roadmap/features/022-signal-time-decay/context.md` Step 6 Deviation Log
- **Rule it implies**: During /sdd-spec, Glob the test file paths explicitly; never infer test-file existence from module naming alone.

### 2026-08-16 — position-sizing-engine — assumption

- **Mistake**: The handler-layer risk guard was designed to call `checkPortfolioRisk` before `ApplySizing` to reject zero-lot orders early; but `req.Qty` is 0 before sizing runs, so `orderNotional = 0 × price = 0` — the guard never fired. The correct order is: size first, then risk-check against the computed lot.
- **Evidence**: `docs/roadmap/features/023-position-sizing-engine/context.md` Step 4 Deviation Log; `services/xstockstrat-trading/internal/service/trade_service.go`
- **Rule it implies**: Risk guards that depend on a computed field (qty, notional) must run after the computation step that produces that field.

### 2026-08-16 — position-sizing-engine — assumption

- **Mistake**: `resolveAccount` was called to find the single account on a single-account deployment, but the resolved account ID was discarded — the downstream call used a hardcoded fallback. The silent discard meant that on multi-account setups the wrong account would be targeted.
- **Evidence**: `docs/roadmap/features/023-position-sizing-engine/context.md` Step 2 Deviation Log
- **Rule it implies**: Any helper that resolves an ID (account, portfolio, strategy) must have its return value threaded through to all downstream calls — discard is never correct.

### 2026-08-16 — position-sizing-engine — assumption

- **Mistake**: `GetLatestQuote` error handling assumed the error would propagate a structured gRPC status; the actual runtime error was an untyped Go error that caused a nil-pointer dereference two layers up. The spec said "return the gRPC error" without verifying the actual error shape.
- **Evidence**: `docs/roadmap/features/023-position-sizing-engine/context.md` Step 3 Deviation Log
- **Rule it implies**: When wrapping an RPC call that can fail, verify the concrete error type and nil-check the result before dereferencing any fields.

### 2026-08-16 — stop-loss-bracket-orders — assumption

- **Mistake**: A goroutine spawned to poll fill results could panic if the broker client returned a nil response during a service restart. The spec-time assumption was that the broker client always returned a non-nil response or a non-nil error; the reality is it can return (nil, nil) during a transient.
- **Evidence**: `docs/roadmap/features/030-stop-loss-bracket-orders/context.md` Step 8 Deviation Log
- **Rule it implies**: In Go, goroutines that call external clients must guard against (nil, nil) returns before dereferencing the response.

### 2026-08-16 — stop-loss-bracket-orders — assumption

- **Mistake**: Fake gRPC clients in tests used `...interface{}` variadic for the `CallOption` trailing arg; the Go gRPC API requires `...grpc.CallOption`. The mismatch compiled but caused a runtime panic in test setup.
- **Evidence**: `docs/roadmap/features/030-stop-loss-bracket-orders/context.md` Step 9 Deviation Log
- **Rule it implies**: Fake/stub gRPC clients must declare `...grpc.CallOption` (not `...interface{}`) as the variadic trailing argument to match the real interface.

### 2026-08-16 — stop-loss-bracket-orders — assumption

- **Mistake**: The `pollFills` dedup gate checked only `OrderId` to detect already-processed fills; it needed to also compare `FilledQty` because partial fills share the same `OrderId` and the gate would suppress the second partial-fill event.
- **Evidence**: `docs/roadmap/features/030-stop-loss-bracket-orders/context.md` Step 7 Deviation Log
- **Rule it implies**: Fill-dedup gates must key on (OrderId, FilledQty) — or a composite that captures partial-fill state — not OrderId alone.

### 2026-08-16 — stop-loss-bracket-orders — assumption

- **Mistake**: The `go.mod` stale-module detection assumed a single-module Go repo; the repo uses a `go.work` workspace and individual services have separate `go.mod` files. Running `go mod tidy` at repo root silently operated on the wrong module.
- **Evidence**: `docs/roadmap/features/030-stop-loss-bracket-orders/context.md` Step 10 Deviation Log
- **Rule it implies**: In a `go.work` workspace, always `cd services/<service> && GOWORK=off go mod tidy` — never `go mod tidy` at repo root.

### 2026-08-16 — position-and-order-detail-pages — assumption

- **Mistake**: CI auto-promote silently skipped the feature because the implementation-spec step statuses were not flipped to `done` before the integration PR was merged; the promote script checked step statuses to determine eligibility and saw unfinished steps.
- **Evidence**: `docs/roadmap/features/096-position-and-order-detail-pages/context.md` post-launch block; `/promote` skill step-status gate
- **Rule it implies**: Before opening the integration PR, flip all implementation-spec steps to `done` status — the auto-promote gate checks them, not the feature.md Status History.

### 2026-08-16 — position-and-order-detail-pages — assumption

- **Mistake**: The BFF route for the new detail page made a gRPC call that had no mock in the e2e test setup; the Playwright tests passed locally (because a real dev backend was running) but failed in CI (which spins a mock server).
- **Evidence**: `docs/roadmap/features/096-position-and-order-detail-pages/context.md` Step 9 Deviation Log
- **Rule it implies**: Any new BFF gRPC call requires a corresponding mock entry in the e2e mock-server setup — verify the mock map before opening the PR.

### 2026-08-16 — account-trading-halt-and-kill-switch — assumption

- **Mistake**: The WatchConfig subscriber in `configServiceImpl.ts` had a structural gap: it read `default_value` from the config row instead of `value_data`, so live config overrides were silently ignored by every consumer that used `configServiceImpl` as its watch adapter.
- **Evidence**: `docs/roadmap/features/100-account-trading-halt-and-kill-switch/context.md` Step 4 Deviation Log; `services/xstockstrat-config/src/service/configServiceImpl.ts`
- **Rule it implies**: When extending a WatchConfig subscriber, verify it reads `value_data` (the live overridden value), not `default_value`.

### 2026-08-16 — account-trading-halt-and-kill-switch — assumption

- **Mistake**: A duplicate `:=` in the spec step for the trading-state setter caused a compile error; the spec cited a line number one off from the actual function body after a prior feature had shifted lines, and the duplicate `:=` shadowed an outer variable.
- **Evidence**: `docs/roadmap/features/100-account-trading-halt-and-kill-switch/context.md` Step 6 Deviation Log
- **Rule it implies**: After any stacked-branch merge, re-verify all line citations in the remaining unexecuted steps before executing them.

### 2026-08-16 — exactly-once-order-intent — assumption

- **Mistake**: An insert-before-landmark instruction referenced a function that had moved three lines in the stacked branch, causing the insert to land inside a different function body. The spec's line-number was correct against the base branch but stale against the stacked head.
- **Evidence**: `docs/roadmap/features/101-exactly-once-order-intent/context.md` Step 11 Deviation Log
- **Rule it implies**: In stacked branches, re-verify function-body line numbers at the moment of insertion, not from the spec's base-branch snapshot.

### 2026-08-16 — exactly-once-order-intent — assumption

- **Mistake**: Playwright mock-backend state was stored in a module-level `Map` that persisted across test cases in the same suite run; a test that wrote an intent-state transition left residual state that caused the next test's initial-state assertion to fail.
- **Evidence**: `docs/roadmap/features/101-exactly-once-order-intent/context.md` Step 17 Deviation Log; `services/xstockstrat-ui/e2e/`
- **Rule it implies**: Playwright mock-server `Map`/object state must be reset in `beforeEach` (or per-request factory) — module-level mutable state is shared across tests in the same worker.

### 2026-08-16 — broker-state-reconciliation — assumption

- **Mistake**: Recon concluded "no bulk ListOrders RPC available" by inspecting only the internal Go interface (`BrokerClient`); the Alpaca and IBKR concrete implementations both had a `ListOrders` method that was not surfaced on the interface. The implementation had to add the method to the interface to use it.
- **Evidence**: `docs/roadmap/features/102-broker-state-reconciliation/context.md` re-spec-gate block; `services/xstockstrat-trading/internal/broker/`
- **Rule it implies**: Recon must inspect concrete broker implementations (alpaca.go, ibkr.go), not just the interface definition — the interface may lag the implementations.

### 2026-08-16 — broker-state-reconciliation — assumption

- **Mistake**: Playwright proto3 JSON oneof fields were mocked in "server-side `create()`-style wrapped shape" (e.g. `{ orderType: { marketOrder: {} } }`), but the actual BFF serializes proto3 JSON in flattened oneof shape (e.g. `{ "market_order": {} }`). Tests passed locally against the real backend but failed in CI against the mock.
- **Evidence**: `docs/roadmap/features/102-broker-state-reconciliation/context.md` Step 22 Deviation Log
- **Rule it implies**: Playwright mocks for proto3 JSON responses must use the flattened oneof wire shape, not the `create()`-style wrapped shape used by the server-side proto-es library.

### 2026-08-16 — broker-state-reconciliation — assumption

- **Mistake**: Feature 101's implementation-spec included a ledger event (`order_intent.late_response_conflict`) but omitted the `EmitEvent` call instruction in the execute steps; feature 102's context picked it up as an open item and added the emit — a cross-feature forward reference that never reached the original feature's spec.
- **Evidence**: `docs/roadmap/features/102-broker-state-reconciliation/context.md` Step 20 Deviation Log; `docs/roadmap/features/101-exactly-once-order-intent/implementation-spec.md`
- **Rule it implies**: Every ledger event named in a spec must have a paired `EmitEvent` call in the same feature's execute steps — no silent forward references to sibling features.

### 2026-08-16 — fix-mcp-target-user-authz — assumption

- **Mistake**: The recon phase audited `emit_alert` and `manage_formula` for caller-supplied identity params but did not check all MCP tool handlers for the same pattern; a third handler (`manage_signal_source`) had a latent copy of the same anti-pattern and was only caught during the design adversary round.
- **Evidence**: `docs/roadmap/features/111-fix-mcp-target-user-authz/context.md` Phase 0 block; `services/xstockstrat-agent/`
- **Rule it implies**: When fixing an auth anti-pattern (caller-supplied identity), grep the entire affected service for all instances of the pattern before scoping the fix — point fixes leave siblings.

### 2026-08-16 — fix-mcp-target-user-authz — assumption

- **Mistake**: The proto doc comment for `target_user_id` stated "deprecated; use OAuth claims" but was not enforced by any generated validation; a caller that ignored the comment and kept sending the field would silently succeed. The fix required making `broadcast` required (no default), which is a breaking schema change not flagged in the proto review checklist.
- **Evidence**: `docs/roadmap/features/111-fix-mcp-target-user-authz/design.md` §4; `docs/runbooks/mcp-tools.md`
- **Rule it implies**: Proto deprecation comments are advisory only — removing or making a field required is the only enforcement. Account for this as a breaking-change at design time.

### 2026-08-16 — fix-mcp-target-user-authz — assumption

- **Mistake**: Defect reports written during the bug-triage phase undercounted the affected callers by one; the test suite for the fixed handler was written against the triage's list, missing a case. The adversary round surfaced the additional case, but the test suite had to be extended after the initial RED phase.
- **Evidence**: `docs/roadmap/features/111-fix-mcp-target-user-authz/context.md` Step 5 Deviation Log
- **Rule it implies**: During `/sdd-spec`, re-derive the affected-callers list from the codebase, never from the triage report's count — triage reports are snapshots and can undercount.

### 2026-08-16 — ingest-signal-dedup — assumption

- **Mistake**: The design document used `self._config` as a placeholder attribute name for the config client; the actual service attribute is `self._cfg`. The spec carried the placeholder through all 14 steps and the error was caught at execute-time Step 1.
- **Evidence**: `docs/roadmap/features/111-ingest-signal-dedup/context.md` Step 1 Deviation Log; `services/xstockstrat-ingest/app/service.py`
- **Rule it implies**: Attribute names referenced in a design document must be verified against the live service class at `/sdd-spec` time, not assumed from the design author's notation.

### 2026-08-16 — ingest-signal-dedup — assumption

- **Mistake**: The blast radius of the mock-shape rewrite (changing how dedup results are returned) was wider than anticipated — 3 additional test files beyond the primary test class required fixture updates, discovered only at the end of the RED-GREEN cycle when the full test run revealed import-time failures.
- **Evidence**: `docs/roadmap/features/111-ingest-signal-dedup/context.md` Step 10 Deviation Log
- **Rule it implies**: Before changing a shared fixture or mock shape, grep for all files that import it — `grep -r "from.*<module> import <symbol>"` — to bound the blast radius before the RED phase.

### 2026-08-16 — watchlist-screen-improvements — assumption

- **Mistake**: The per-symbol row component's `writeInFlight` boolean was instance-local; when the user switched watchlists the component unmounted and the new instance had a fresh `writeInFlight=false`, so an in-flight mutation on the previous watchlist was invisible to the new pane. The root cause was identified only after a race condition surfaced in e2e.
- **Evidence**: `docs/roadmap/features/112-watchlist-screen-improvements/context.md` R5 block; `services/xstockstrat-ui/src/app/insights/watchlists/`
- **Rule it implies**: Local component state that guards a mutation must be lifted to (or coordinated with) the ancestor that controls component lifecycle when the guarded mutation outlives a single component instance.

### 2026-08-16 — watchlist-screen-improvements — assumption

- **Mistake**: The `useWatchlists` hook returned a TypeScript interface that did not declare `isFetching`; the concurrency guard needed `isFetching` from that hook, requiring a retroactive widening of the hook's declared return type. The mismatch was not caught at spec time because the spec described the hook's behavior, not its TypeScript signature.
- **Evidence**: `docs/roadmap/features/112-watchlist-screen-improvements/context.md` Step 7 Deviation Log; `services/xstockstrat-ui/src/hooks/useWatchlists.ts`
- **Rule it implies**: When a spec step depends on a hook's field, verify the hook's TypeScript return type exports that field — absence causes a compile error, not a runtime one, and must be caught at spec time.

### 2026-08-16 — watchlist-screen-improvements — assumption

- **Mistake**: Merging `origin/main-dev` mid-session (to resolve a feature-number collision) caused semantic drift: the flat `strategies` list in `WatchlistDetail.tsx` was split into `allStrategies`/`liveStrategies`/`strategyOptions()` by an unrelated same-day defect fix that landed on `main-dev` after the feature branch was cut. Five steps had to be re-spec'd and six e2e test file references repointed.
- **Evidence**: `docs/roadmap/features/112-watchlist-screen-improvements/context.md` re-spec-gate block (2026-08-07T00:05:00Z)
- **Rule it implies**: When merging main-dev mid-feature, re-run a full recon diff on every touched file before continuing execution — a same-day sibling feature can split a shared data structure and invalidate all downstream step citations.

### 2026-08-16 — daily-bars-only — assumption

- **Mistake**: During `/sdd-design`'s round-2 grilling, the design-proposer subagent proposed shrinking `xstockstrat-ingest`'s and `xstockstrat-agent`'s timeframe alias/lookup tables (`_TF_ALIASES`, `_STR_TO_ENUM`, `_BARS_PER_DAY`) to a literal single entry (`{"1d": "1d"}`) as a DRY fix, framed as "self-evident" and plausible on its face. The round-2 design-adversary caught, by actually grepping the tables and their consumers, that this was concretely wrong: the surviving `"1d"` timeframe has *two* legitimate spellings (`"1d"`, `"1Day"`) that a single-entry table would silently drop, and one of the tables (`_STR_TO_ENUM`) is dual-purposed — it also re-derives `timeframe_enum` for historical/resumed jobs on a read path, not just new-request validation — so shrinking it would have broken 4 existing tests and made every historical `15m`/`1h` job display `timeframe_enum=UNSPECIFIED`. This is the exact same absence/scope-reduction-claim pattern `080-fix-backfill-timeframe-enum` already named in this file (2026-07-29/07-30 entries) — but recurring one layer earlier: inside the design *debate* (an LLM subagent's proposal), not execution or a human-authored spec. The adversarial round caught it before it reached `implementation-spec.md`, which is exactly what the grilling phase exists for — but it demonstrates the trap applies to AI-proposed refactors just as much as human ones.
- **Evidence**: `docs/roadmap/features/143-daily-bars-only/context.md` § Session 2026-08-16 — sdd-design Phase 1; `docs/roadmap/features/143-daily-bars-only/design.md` § Rejected Alternatives ("Shrinking ingest/agent's alias tables to a literal single entry").
- **Rule it implies**: A design-phase claim that narrows or drops entries from an existing lookup table/list must be grep-verified against every consumer of that table (including read/display paths, not just the validation path it's ostensibly about) before being accepted into `design.md` — "single entry" / "just drop X" is exactly the shape of claim `docs/sdd/constitution.md` **C-01**/**P-03** already require evidence for, and the design-adversary role should treat any such claim as guilty until grep-proven innocent, the same way `/sdd-spec` already must.

### 2026-08-16 — fix-config-ui-env — assumption

- **Mistake**: `APPLICATION_ENV` on the DigitalOcean app platform is set to `"development"` (`.do/app.dev.yaml:26`) while the Config UI's `env` query param and the `xstockstrat-config` DB `environment` CHECK constraint use `"dev"` (`migrations/002_config_environment.up.sql:8`). A naive `APPLICATION_ENV === env` comparison never matches on a dev deployment, silently treating it as non-native.
- **Evidence**: `docs/roadmap/features/115-fix-config-ui-env/context.md` sdd-design session (Open design nuance: "`'development'` → `'dev'` normalization required, mirrors Go hotfix"); `.do/app.dev.yaml:26`; `services/xstockstrat-config/migrations/002_config_environment.up.sql:8`
- **Rule it implies**: When comparing DO `APPLICATION_ENV` against config-schema environment strings, normalize `"development"` → `"dev"` before the comparison — the DO platform vocabulary differs from the DB CHECK constraint vocabulary.

### 2026-08-16 — fix-config-ui-env — assumption

- **Mistake**: `APPLICATION_ENV` is not a `NEXT_PUBLIC_*` variable and is therefore absent from the client bundle; reading it inside a Client Component returns `undefined` at runtime with no build-time error.
- **Evidence**: `docs/roadmap/features/115-fix-config-ui-env/context.md` Steps 7-8 design rationale (Server Component wrapper required to safely read the variable); `services/xstockstrat-ui/src/app/config-ui/[namespace]/page.tsx`
- **Rule it implies**: Before reading `process.env.X` in a Next.js component, check whether `X` is `NEXT_PUBLIC_*`; non-public variables read in Client Components are `undefined` at runtime — use a Server Component wrapper to pass the value as a prop.

### 2026-08-16 — exit-cooldown — assumption

- **Mistake**: The test-helper factory for `xstockstrat-analysis` service tests did not include a stub for `get_int_present` (the config accessor for `exit_cooldown_days`). Tests that exercised the exit-cooldown gate path failed with a missing-stub error, not a logical failure — the gap was not caught at spec time because the factory was audited against the more common `get_string`/`get_float` accessors, not the integer-present variant.
- **Evidence**: `docs/roadmap/features/116-exit-cooldown/context.md` sdd-execute session (get_int_present factory gap discovery); `services/xstockstrat-analysis/tests/` helper factories
- **Rule it implies**: When writing a test-helper factory that stubs a service's config client, enumerate all accessor-method variants the service uses (`get_string`, `get_float`, `get_int`, `get_int_present`, `get_bool`) — omitting a less-common variant surfaces only at runtime, not at spec time.

### 2026-08-16 — screener-fundamental-metric-selector — assumption

- **Mistake**: `_validate_fundamental_metrics` in `screener.py` was read as validating only the 11-field `_FUNDAMENTAL_FIELDS` constant set. It actually accepts `_FUNDAMENTAL_FIELDS` **union** any keys present in `extra_metrics` observed in the fetched batch. A UI select built from only the 11 constants would reject valid server-observed `extra_metrics` keys at validation time.
- **Evidence**: `docs/roadmap/features/117-screener-fundamental-metric-selector/context.md` sdd-review session (FR-5 wording corrected); `services/xstockstrat-analysis/app/services/screener.py:31-44` (`_validate_fundamental_metrics`)
- **Rule it implies**: When building a UI select from a backend validation function, read the function body, not just its name — a function named `_validate_*` may accept a superset of the named constant set.

### 2026-08-16 — shadcn-migration-low-confidence — scope-creep

- **Mistake**: `ui/alert.tsx` as installed by shadcn ships only two variants (`default` and `destructive`). When `OrderForm.tsx`/`EditOrderDialog.tsx` were migrated to use `Alert` for success messages, the absence of a `success` variant was discovered at execute time — requiring a custom `className` workaround rather than a standard variant call. This gap was not caught at spec time because the spec assumed the installed component covered the needed variants.
- **Evidence**: `docs/roadmap/features/122-shadcn-migration-low-confidence/context.md` sdd-execute Steps 9-12; `services/xstockstrat-ui/src/components/ui/alert.tsx`
- **Rule it implies**: Before migrating a success/error message to `ui/alert.tsx`, verify which variants the installed file exports — the default shadcn Alert has only `default` and `destructive`; a `success` variant requires a manual addition or a custom class workaround.

### 2026-08-16 — shadcn-sidebar-visual-rewrite — assumption

- **Mistake**: `data-active={isActive}` always renders the `data-active` attribute in the DOM (with value `"false"` when the prop is falsy). Tailwind's bare `data-active:bg-sidebar-accent` variant matches on attribute **presence**, not value — so every nav item was permanently painted with the accent background regardless of state. The fix is `data-active={isActive || undefined}`; `undefined` suppresses attribute rendering. This pattern generalises to any bare `data-*:` Tailwind variant.
- **Evidence**: `docs/roadmap/features/126-shadcn-sidebar-visual-rewrite/context.md` post-checkpoint correction; `services/xstockstrat-ui/src/components/ui/sidebar.tsx` (data-active fix)
- **Rule it implies**: For any bare `data-*:` Tailwind variant, use `data-x={value || undefined}` — `{false}` still renders the attribute and activates presence-based variants. Applies to all vendored shadcn primitives using this pattern.

### 2026-08-16 — shadcn-sidebar-visual-rewrite — assumption

- **Mistake**: Playwright's `fullPage: true` screenshot option extends the capture to the full scroll height of the page; for fixed-position overlays (mobile sidebar, drawers, modals), this makes the overlay appear at the top of a taller-than-viewport image, which visually reads as "not filling the screen" even when it correctly fills the viewport.
- **Evidence**: `docs/roadmap/features/126-shadcn-sidebar-visual-rewrite/context.md` post-checkpoint correction investigation (`fullPage: true` artifact, confirmed non-bug via `boundingBox()` measurement); `docs/roadmap/features/126-shadcn-sidebar-visual-rewrite/design.md` ADDENDUM
- **Rule it implies**: For visual verification of fixed-position overlays, use `fullPage: false` (the default) — `fullPage: true` extends to scroll-content below the fold and can misrepresent overlay dimensions relative to the viewport.

### 2026-08-16 — daily-bars-only — assumption

- **Mistake**: Treating a proto enum-value `[deprecated = true]` as a purely "comment-only, non-breaking" change. It IS non-breaking at the buf/wire level (`buf lint`/`buf breaking` pass), but Go's `staticcheck` (SA1019, enabled in every Go service's `.golangci.yml`) flags **every** remaining reference to that value as a lint error — including legitimate ones you must keep. A spec that lists only the *tests whose assertions invert* will miss this, and the failure surfaces two steps later at the Go-lint verification, not at the proto step whose `buf` check is green.
- **Evidence**: `docs/roadmap/features/143-daily-bars-only/implementation-spec.md` Deviation Log D-1; `services/xstockstrat-marketdata/internal/timeframe/timeframe.go:29,31,64,66` (kept, `//nolint:staticcheck` added) — the permissive `GetDataCoverage`/`Delete` resolve path the design deliberately preserves still references the deprecated values.
- **Rule it implies**: When deprecating a proto enum value that has surviving consumers, grep every language's usages up front (`grep -rn "<Enum>_<VALUE>" services --include=*.go` etc.) and plan a `//nolint:staticcheck` (Go) / equivalent suppression at each legitimate remaining site in the *same* PR. "Comment-only at the buf level" ≠ "no consumer edits needed" — the linter consequence is the real blast radius.

### 2026-08-16 — symbol-page-section-nav — assumption

- **Mistake**: Assuming a shadcn/Radix `ToggleGroup` always renders its items as `role="button"`. It depends on `type`: `type="multiple"` → toggle `button`s (`aria-pressed`); `type="single"` → a `role="radiogroup"` of `role="radio"` items (`aria-checked`). Feature 139's recon cited the `insights/opportunities` exemplar's `getByRole('button')` locator as proof — but that group is `type="multiple"`, so the same locator failed for this feature's `type="single"` nav (the nav landmark was found, but `getByRole('button',{name})` matched nothing; the Playwright aria snapshot showed `radiogroup`→`radio "Overview" [checked]`).
- **Evidence**: `docs/roadmap/features/139-symbol-page-section-nav/implementation-spec.md` Deviation Log D-3; `services/xstockstrat-ui/src/components/ui/toggle-group.tsx`; caught by the first GREEN e2e run (fix: `getByRole('radio', …)` + `toBeChecked()`).
- **Rule it implies**: match the e2e locator to the ToggleGroup's `type` — `type="single"` → `getByRole('radio')` + `toBeChecked()`; `type="multiple"` → `getByRole('button')` + `aria-pressed`/`data-state`. Don't reuse a `getByRole('button')` locator from a `type="multiple"` exemplar for a `type="single"` control. A real e2e run (not just build/lint) is what surfaces this.

### 2026-08-17 — symbol-page-section-nav (amendment) — assumption

- **Mistake**: Two recurring UI-layout traps hit at once when grouping stacked sections into responsive panel clusters (desktop columns / mobile tabbed panel). (1) An `IntersectionObserver` "topmost section intersecting a thin band near the top" scroll-spy silently depends on the page being **taller** than the offset line + the last section — column-grouping shortens the page, so the last section can never scroll under the offset line, and a band observer both fails to highlight it and steals `active` back from a deep-link to it. (2) CSS grid items default to `min-width: auto`, so a wide child (a stat grid / an orders table) forces horizontal page overflow — a block layout doesn't, so the regression appears only after wrapping panels in a `grid`. (3) New mobile-tab labels (`Opportunity`, `Place order`) case-insensitively substring-match existing bare `getByText('…').first()` gates in **sibling** specs; because the `md:hidden` tab bar renders before the columns, `.first()` resolves the hidden tab and fails `toBeVisible` at the desktop viewport.
- **Evidence**: `docs/roadmap/features/139-symbol-page-section-nav/implementation-spec.md` Deviation Log D-5/D-6; `services/xstockstrat-ui/src/components/trader/SymbolSectionNav.tsx` (scroll-spy rewritten to a scroll-position read + bottom-of-page rule), `SymbolPanelGroup.tsx` (`min-w-0` on grid items); `e2e/trader/position-detail.spec.ts:109` + `order-parity.spec.ts:155` (gates scoped to `heading` role / the `<form>` field). All three caught by re-running the **broad** trader+insights+mobile e2e scope, not the changed files' narrow run.
- **Rule it implies**: (a) A band-based `IntersectionObserver` scroll-spy is only correct on a page tall enough to scroll every section (incl. the last) under the offset line; if a layout change can shorten the page, use a scroll-position read ("last section whose top passed the offset line" + an explicit bottom-of-page rule for the final section) instead. (b) Any panel wrapped as a CSS grid item needs `min-w-0` to keep a wide child from causing page overflow (re-check `mobile-overflow.spec.ts` at 390px). (c) A new tab/label string can collide **case-insensitively** with bare `getByText().first()` in sibling specs — grep the label across all specs and scope gates to a role/heading/form, and always re-run the broad e2e scope after adding user-visible labels.

### 2026-08-18 — 140-chart-data-freshness — assumption
- **Mistake**: The feature (and the initial investigation, and design round 1) framed "charts never
  show the latest bars" as an *ingestion-freshness* problem (stale ingester, empty-only live fallback)
  — the true root cause is a **read-path** bug that only surfaced in design round 2: `QueryBars`
  cursors from `start` and returns `ORDER BY time ASC LIMIT pageSize` (`marketdata_repo.go:78,90`), so
  the first page is the **oldest** bars of a window sized `pageSize × interval × 3`
  (`marketdata_service.go:228-238`). Any symbol with more stored `1d` bars than one page renders its
  *oldest* page; the UI fetches only page 1 (ignores `nextToken`). Perfect ingestion would not have
  fixed the symptom. Same "latest ≠ page 1 of an ASC-from-start query" mistake silently mis-fed the
  analysis **screener** (`screener.py:198-206`), which also passes no range and evaluated technicals on
  the oldest ~500 bars. The live loop escaped only because it passes an explicit `_LOOKBACK_DAYS=365`
  range that keeps the bar count under `pageSize`.
- **Evidence**: `services/xstockstrat-marketdata/internal/repository/marketdata_repo.go:74-91`;
  `services/xstockstrat-marketdata/internal/service/marketdata_service.go:158-178,228-238`;
  `services/xstockstrat-analysis/app/services/screener.py:198-206`; feature 140 design.md § ROOT CAUSE
  / FR-7, context.md round-2.
- **Rule it implies**: when a caller wants "the latest N bars/rows," verify the read actually returns
  the newest N — an `ORDER BY <time> ASC LIMIT N` from a wide default window returns the OLDEST N. For
  a "most-recent" read, order DESC + LIMIT then reverse, or size the window to N; and treat a
  paginated read whose consumer only ever fetches page 1 as a red flag. Before attributing a staleness
  symptom to the *write/ingest* side, confirm the *read* returns what the consumer assumes.

### 2026-08-19 — 146-unify-symbol-chart-libraries — assumption
- **Mistake**: Fed theme color tokens (this app's `--chart-*`/`--muted-foreground`/`--border` are
  `oklch(...)`) straight into lightweight-charts (a **canvas** renderer). v5 `createChart`/`addSeries`
  **throws** `Failed to parse color: oklch(...)`, so every chart silently failed to render (no
  `.tv-lightweight-charts`, series never set) — only caught in CI e2e, not by tsc/unit. Worse, the
  first fix attempt (a `getComputedStyle(probe).color` read-back) did NOT convert: **current Chromium
  preserves the color space** in both `getComputedStyle().color` and canvas `fillStyle` serialization,
  returning the oklch string unchanged.
- **Evidence**: `services/xstockstrat-ui/src/lib/chartColors.ts` (feature 146); repro'd with the
  pre-installed Chromium — createChart threw on an oklch textColor; getComputedStyle + fillStyle both
  returned `oklch(...)`; only a **1×1-canvas pixel read-back** (`fillRect` + `getImageData`) yielded
  `rgb()`.
- **Rule it implies**: to hand a CSS custom property to a **canvas** API (charting, `ctx.fillStyle`),
  convert it to `rgb()`/`rgba()` by painting to a 1×1 canvas and reading `getImageData` bytes — do NOT
  trust `getComputedStyle().color` or `fillStyle` read-back to down-convert oklch/oklab/lab. And a
  charting migration that only passes tsc/unit is unverified: run the real browser e2e (prebuilt
  server + the sandbox's Chromium via `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH`) before calling it done.

### 2026-08-19 — shadcn-ui-migration — assumption
- **Mistake**: a design finding ("no shadcn equivalent for combobox, keep the hand-rolled file") was true for *generic* shadcn but wrong for the *specific* user-supplied preset, which ships its own Base-UI compound `Combobox`; the correct migration target was found only by running the actual preset apply, not by reasoning about the library in general.
- **Evidence**: `docs/roadmap/features/119-shadcn-ui-migration/context.md` § Archive Synthesis.
- **Rule it implies**: when a feature names an external library's preset/config-specific artifact, verify against that exact preset (run it), not the library's generic docs.

### 2026-08-19 — shadcn-ui-migration — config
- **Mistake**: `shadcn`'s CLI preflight silently requires a bare `tailwindcss` dep alongside `@tailwindcss/postcss` under v4, and `apply --preset` needs a pre-existing `components.json` plus a piped `y` despite `--yes`; each surfaced only by hitting the hang/failure live.
- **Evidence**: `docs/roadmap/features/119-shadcn-ui-migration/context.md` § Archive Synthesis.
- **Rule it implies**: treat a vendor CLI's non-interactive invocation as a scar to capture in the service CLAUDE.md — do not assume `--yes` is sufficient.

### 2026-08-19 — shadcn-migration-high-confidence — duplication
- **Mistake**: a shared hand-rolled control (`ChartPanel.tsx`'s timeframe switcher) was e2e-risk-classified from the FR-cited file only, but the identical pattern repeats in a sibling non-FR-cited file (`chart-panel.spec.ts` asserted 3 `getByRole('button',…)`), so the migration broke a spec the recon sweep never looked at. Caught only at the step's own verification.
- **Evidence**: `docs/roadmap/features/120-shadcn-migration-high-confidence/context.md` § Archive Synthesis.
- **Rule it implies**: recon's e2e-risk sweep must, for any *shared/repeated* hand-rolled control, grep every file the pattern appears in (not just the FR-cited one) for `getByRole`/`getByText` assertions before classing a site "no e2e-risk."

### 2026-08-19 — shadcn-migration-medium-confidence — duplication
- **Mistake**: a product-spec-named primitive (`Accordion`) was structurally impossible for the target — `AccordionItem` wraps a `<tr>` but `AccordionContent` must render the shared detail panel *outside* the `<table>`; substituted `Collapsible`. A distinct failure mode from the ARIA-role mismatch already logged: here the DOM *structure*, not the role, breaks.
- **Evidence**: `docs/roadmap/features/121-shadcn-migration-medium-confidence/context.md` § Archive Synthesis.
- **Rule it implies**: before adopting a compound primitive (Accordion/Tabs/Table) for a control, check its required parent/child DOM nesting against the target's actual layout (per-item-inline vs one-shared-panel), not just its visual output.

### 2026-08-19 — shadcn-table-actions-responsive — assumption
- **Mistake**: a component hidden via off-screen CSS positioning (negative `left`) rather than `display:none` stays in the accessibility tree and remains Playwright-queryable — shadcn `Sidebar`'s desktop branch left the mobile nav's links live at desktop width, colliding with real nav links AND silently satisfying a pre-existing `getByText(...).first()` that was asserting the wrong element (`toBeVisible()` ignores viewport position). Fixed by `sm:hidden`-wrapping the whole subtree.
- **Evidence**: `docs/roadmap/features/124-shadcn-table-actions-responsive/context.md` § Archive Synthesis.
- **Rule it implies**: hide off-mode UI subtrees with `display:none`/`hidden` (removes them from the a11y tree) — never off-screen positioning alone — before relying on any narrowly-scoped e2e; and tighten any *passing* locator that could match a duplicate/off-screen node.

### 2026-08-19 — shadcn-table-actions-responsive — assumption
- **Mistake**: a new horizontal-overflow test at a desktop (≥`lg`) viewport failed deterministically in CI (~18px) but never locally — the repo ships no bundled webfont so system font-fallback metrics differ between sandbox and CI Chromium, and it was the first overflow test ever exercised at a desktop width, exposing a pre-existing unrelated header-tightness edge case. Two wrong fix attempts (`min-w-0` on grid items) chased the wrong cause.
- **Evidence**: `docs/roadmap/features/124-shadcn-table-actions-responsive/context.md` § Archive Synthesis.
- **Rule it implies**: any e2e assertion measuring layout at a *desktop* width (in a repo with no embedded webfont) must leave px slack for CI-vs-local font-metric drift and target a representative width, not a razor-thin breakpoint minimum.

### 2026-08-19 — fundamentals-provider-alternative — config
- **Mistake**: three governance docs (`CLAUDE.md` §Config Governance, `config-governance.md` Rule 6, `reviewer-registry.md` Security row) asserted a `secret.*`-prefix rule dead since feature 076/migration 009 — a reader following the stated rule would re-commit the exact config-key-for-a-credential mistake migration 009 already reversed. Recon flagged the doc as stale but no gate forced the fix.
- **Evidence**: `docs/roadmap/features/129-fundamentals-provider-alternative/context.md` § Archive Synthesis (recon.md:167-172).
- **Rule it implies**: when recon flags a governance/pattern doc as "aspirational, superseded in practice," fixing the doc is in-scope for the feature that relies on the real precedent — a dead rule left standing is a future fails.md entry waiting to happen.

### 2026-08-19 — user-metadata-management — duplication
- **Mistake**: agent tool count lives in 6 surfaces (5 prose + 1 numeric `COPILOT_MCP_TOOL_COUNT`) and the numeric one had silently drifted to 18 while prose said 22 — an unenforced duplication only a manual grep catches.
- **Evidence**: `services/xstockstrat-ui/src/lib/copilot.ts`; `docs/roadmap/features/130-user-metadata-management/context.md` § Archive Synthesis.
- **Rule it implies**: every agent-tool change must sync all six tool-count surfaces; a single-source-of-truth or CI grep-check should enforce it (overlaps `trigger-backfill-mcp-tool`, `fix-mcp-config-key-registry`).

### 2026-08-19 — user-metadata-management — assumption
- **Mistake**: the impl-spec encoded contracts the codebase did not have — an authz module that throws/returns undefined (it returns `''`), and a class-based agent client `XStockStratClient` (it is module-level functions). Both surfaced only at test time and forced test rewrites.
- **Evidence**: `docs/roadmap/features/130-user-metadata-management/context.md` § Archive Synthesis.
- **Rule it implies**: the spec-writer must confirm helper/client contracts against the actual shipped signature, not an assumed shape, before writing paired tests.

### 2026-08-19 — live-strategy-opportunity-attribution — assumption
- **Mistake**: symbol-key normalization was applied at read sites, so a raw-vs-normalized key mismatch silently no-op'd mixed-case-configured symbols — the same bug recurred three times in one feature (`live_by_symbol`, `held_value_by_symbol`, screener membership test). `signal_params.symbols` has no write-time case validation.
- **Evidence**: `docs/roadmap/features/131-live-strategy-opportunity-attribution/context.md` § Archive Synthesis.
- **Rule it implies**: normalize symbol keys at construction/source, never per read site; when adding a new `*_by_symbol` index, mirror `watchlist_by_symbol`'s normalization exactly.

### 2026-08-19 — live-strategy-opportunity-attribution — assumption
- **Mistake**: 131's spec was authored before feature 133 (strategy ownership) merged; a global `list_live_enabled()` would have cross-attributed another user's live strategy (IDOR) into a now-per-user compute — caught only at execute time and retrofitted with owner scoping.
- **Evidence**: `docs/roadmap/features/131-live-strategy-opportunity-attribution/context.md` § Archive Synthesis.
- **Rule it implies**: when a security/tenancy feature merges between a feature's spec and its execute, re-owner-scope every new query the feature adds before implementing.

### 2026-08-19 — live-strategy-opportunity-attribution — duplication
- **Mistake**: a sibling feature (134) genuinely *removed* a UI behavior (config-blob source-weight parse) but left a stale e2e (`value-persists-after-save.spec.ts:83`) asserting the removed behavior — surfaced as a red CI shard on the stacked base branch, not at removal time.
- **Evidence**: `docs/roadmap/features/131-live-strategy-opportunity-attribution/context.md` § Archive Synthesis (PR #953).
- **Rule it implies**: a deliberate behavior removal must sweep and prune the tests that assert the old behavior in the same PR.

### 2026-08-19 — strategy-symbol-denylist — assumption
- **Mistake**: a per-request flag added to a transition function shared by the live path AND restart-replay, leaked into replay, would reconstruct a held-denied symbol as flat-on-restart, permanently suppressing its exit. Caught in design (round 2), not runtime.
- **Evidence**: `docs/roadmap/features/132-strategy-symbol-denylist/context.md` § Archive Synthesis (`_apply_transition`/`_replay_state`).
- **Rule it implies**: a new flag on a function reached by multiple call paths must default to the *safe* value on every path except the one that needs it; enumerate the callers.

### 2026-08-19 — strategy-symbol-denylist — duplication
- **Mistake**: exempting muted rows from the *UI* conviction filter alone silently re-introduced the "vanish" bug — the backend read query (`opportunities.py:105`) applied its own conviction floor. A filter rule must be applied at *every* layer that filters.
- **Evidence**: `docs/roadmap/features/132-strategy-symbol-denylist/context.md` § Archive Synthesis.
- **Rule it implies**: when a "must never disappear" invariant is added, grep for *all* filters/floors across UI + BFF + DB, not just the visible one.

### 2026-08-19 — strategy-user-ownership — config
- **Mistake**: a migration guard that hard-fails on an unset env var (`db-migrate.sh` `:?` on `SEED_USER_ID`) will break every local `docker compose up` on a fresh DB unless the compose service supplies a *concrete non-empty* default, not an empty pass-through. Also `Dockerfile.migrate` had no `gettext`/`envsubst`, and there was no existing envsubst invocation site to extend — the whole templating path was net-new.
- **Evidence**: `docs/roadmap/features/133-strategy-user-ownership/context.md` § Archive Synthesis.
- **Rule it implies**: when a migration adds a required env var, wire it into all three run sites (compose default, `.do/app*.yaml`, setup-env/.env.example) in the same step, and give local dev a concrete default so the migrator guard doesn't brick `docker compose up`.

### 2026-08-19 — shadcn-datatable-migration — assumption
- **Mistake**: `design.md` predicted the `LiveStrategiesPanel` keyboard defect as a "double-fire"; the RED test written to that prediction didn't reproduce it. The real mechanism (verified against the DOM spec) was a single *mis-fire* — the row's `preventDefault()` on the bubbling keydown cancels the button's native Enter-activation, so only the wrong handler fired. Writing the red test to the design's *assumed* failure mode masked the true one until it was investigated.
- **Evidence**: `docs/roadmap/features/135-shadcn-datatable-migration/context.md` § Archive Synthesis (Step 26).
- **Rule it implies**: when a design predicts a specific failure mechanism, validate the red test against the actual observed/DOM-spec behavior before trusting the prediction — a red that fails for a different reason is not a valid red.

### 2026-08-19 — phase7-observability — assumption
- **Mistake**: product-spec FR-1 asserted the DO app specs wired OTEL only for the collector component; in reality a global `envs:` block already covered all components. The spec was written without grounding, so it shipped a false premise that execute-time discovery had to correct.
- **Evidence**: `docs/roadmap/features/033-phase7-observability/context.md` § Archive Synthesis; `docs/roadmap/phase7-deviations.md` § What already existed.
- **Rule it implies**: story/spec claims about existing infra state must be grounded against the repo, not asserted from memory.

### 2026-08-19 — fmp-key-to-secret-env — config
- **Mistake**: a config key was seeded with a `secret://…` placeholder and a migration comment promising it was "resolved at deploy, never plaintext" — but the resolver was never built, so the only way to make the feature work was to store the real credential as plaintext in a broadcast (`WatchConfig`) table. The aspirational comment masked a live plaintext-secret exposure until a later feature audited it.
- **Evidence**: `docs/roadmap/features/076-fmp-key-to-secret-env/context.md` § Archive Synthesis (feature 059 introduced it, 076 reversed it).
- **Rule it implies**: a credential must never live in `config.config_values` (streamed to all subscribers); vendor API keys go through `type: SECRET` env vars.

### 2026-08-19 — fix-listkeys-wire-encoding — duplication
- **Mistake**: a wire-encoding bug was fixed in one hand-built-proto handler (feature 075: `ConfigSnapshot`) but the identical bug in a sibling handler (`listKeys`) was never swept, shipping a latent duplicate that resurfaced as SEV-2. Same author, same defect class, two features apart.
- **Evidence**: `docs/roadmap/features/077-fix-listkeys-wire-encoding/context.md` § Archive Synthesis.
- **Rule it implies**: when fixing a hand-built-proto encoding bug, audit *every* handler in the service that constructs a proto message by hand in the same PR.

### 2026-08-19 — fix-config-scope-resolution — assumption
- **Mistake**: Node gRPC handlers read decoded proto fields by numeric enum value and/or snake_case name, but ts-proto (`packages/proto/buf.gen.yaml` `stringEnums=true`) delivers string enum constants and camelCase field names — the lookup silently misses and falls through to a default. Recurred identically across features 075, 077, 078.
- **Evidence**: `docs/roadmap/features/078-fix-config-scope-resolution/context.md` § Archive Synthesis.
- **Rule it implies**: in any Node service, decode proto enums by string constant and access fields by their camelCase ts-proto name; never index a numeric map with a decoded enum.

### 2026-08-19 — mcp-python-sdk-v2-upgrade — assumption
- **Mistake**: a design's own live-verification pass can still miss API surface it did not specifically exercise — a return-type shape, a default-parameter side effect. The 085 design verified imports/renames live yet missed `get_tool`'s real location, `call_tool`'s changed return type, and a production-breaking DNS-rebinding 421 default; all three were caught only because /sdd-spec re-ran the same live method against the *specific* call shapes the implementation would use.
- **Evidence**: `docs/roadmap/features/085-mcp-python-sdk-v2-upgrade/context.md` § Archive Synthesis.
- **Rule it implies**: each SDD phase that consumes a prior phase's live-verification must re-run it against the exact call shapes/return values its own step will exercise, not accept the upstream conclusion.

### 2026-08-19 — fix-mcp-server-input-validation — assumption
- **Mistake**: the "obvious" float range check (`c < 0.0 or c > 1.0`) silently admits `NaN`, which then interacts with a `> 0.0` NULL-sentinel to store NULL — a validation guard written the naive way would have re-created the exact silent-NULL bug it was meant to fix.
- **Evidence**: `docs/roadmap/features/094-fix-mcp-server-input-validation/context.md` § Archive Synthesis (caught in the design/adversary round).
- **Rule it implies**: treat NaN as an explicit failure mode in any numeric-range validation; the inverted-range form `not (lo <= x <= hi)` is the cheap fix.

### 2026-08-19 — shadcn-migration-custom-composites — assumption
- **Mistake**: a client-side create-time format rule (`STRATEGY_ID_RE = /^[a-z0-9_]+$/`, no hyphen) was applied to `idValid` *unconditionally*, including edit mode where the Strategy ID field is disabled and holds immutable server-sourced data — so any legacy strategy with a hyphenated id could never advance past Step 1 in edit mode. Latent because no prior test path clicked Next in edit mode; surfaced only when sub-screen navigation became mandatory. Fixed to `mode === 'create' && !idValid`.
- **Evidence**: `docs/roadmap/features/123-shadcn-migration-custom-composites/context.md` § Archive Synthesis (Step 13).
- **Rule it implies**: a create-time input-validation predicate must be scoped to `mode==='create'` when the same field is immutable/server-sourced in edit mode.

### 2026-08-19 — shadcn-migration-custom-composites — config
- **Mistake**: `npx shadcn@latest add <name>` silently rewrites the shared `package.json` dependency version to the registry item's declared version (reset `recharts` `^3.10.1` → `^3.8.0`) and re-prompts to overwrite already-customized primitives (`button.tsx`); both must be caught and reverted/declined in the same step.
- **Evidence**: `docs/roadmap/features/123-shadcn-migration-custom-composites/context.md` § Archive Synthesis (Steps 3, 12).
- **Rule it implies**: after any `shadcn add`, diff `package.json` and the `ui/` tree and restore any version/customization the CLI clobbered before committing.

### 2026-08-19 — shadcn-migration-custom-composites — assumption
- **Mistake**: a `/sdd-design` session run without the Proposer/Adversary `Task` subagents (a tooling gap — self-run debate) asserted a concrete `path:line` citation for evidence that did not yet exist in `recon.md`; it was only later verified via live `WebFetch` and back-filled into recon.
- **Evidence**: `docs/roadmap/features/123-shadcn-migration-custom-composites/context.md` § Archive Synthesis.
- **Rule it implies**: a self-run design debate with no independent adversary subagent must treat every `path:line` citation as unverified until the cited evidence is confirmed to exist.

### 2026-08-19 — fix-signal-detail-readiness-rule — duplication
- **Mistake**: a single user-facing quantity (readiness) was computed by two separate code paths (queue exit-rule trace vs `EvaluateReadiness` entry default) and shown together, so they contradicted (`CONVICTION 100` beside `0/2 conditions`). The rule-blind `EvaluateReadiness` default (`rule="entry"`) silently mismatched the queue's exit trace for held rows.
- **Evidence**: `docs/roadmap/features/138-fix-signal-detail-readiness-rule/context.md` § Archive Synthesis.
- **Rule it implies**: a default argument that silently picks one branch (`rule="entry"`) is a latent contradiction wherever another path picks a different branch for the same display — make the branch explicit at the seam.

### 2026-08-19 — fix-listorders-ambiguous-updated-at — duplication
- **Mistake**: feature 101 added a shared `LEFT JOIN LATERAL` fragment that projected a column (`updated_at`) whose name duplicated one already in the outer SELECTs' range, making every `GetOrder`/`ListOrders`/`ListSubmittedOrders` DB read fail with `SQLSTATE 42702`. A change to a shared SQL const silently broke three callers it never edited.
- **Evidence**: `docs/roadmap/features/140-fix-listorders-ambiguous-updated-at/context.md` § Archive Synthesis (PR #880, 2026-08-06).
- **Rule it implies**: any column projected by a shared/joined SQL fragment must carry a name unique across the joined range (alias it) — proto/DB CI won't catch a name collision; only a live query will.

### 2026-08-19 — fix-listorders-ambiguous-updated-at — assumption
- **Mistake**: the `ListOrders` in-memory fallback was designed for transient DB failures but silently absorbed a *100%*, permanent query bug for ~10 days — masking total DB-read failure as a mere WARN in staging logs; the process-local store also diverges across a multi-replica deploy, so the degradation was silently non-deterministic per replica.
- **Evidence**: `docs/roadmap/features/140-fix-listorders-ambiguous-updated-at/context.md` § Archive Synthesis.
- **Rule it implies**: a silent degradation fallback must escalate/alert when its trigger rate is sustained (not one-off), or a hard failure hides as noise.
### 2026-08-19 — 020-notify-external-fanout — assumption
- **Mistake**: A design gated alert fanout on `alert.context["confidence"]`, a Struct key **no alert producer writes**. A survey of all five `EmitAlert` callers found analysis writes a flat `context` of `{strategy_id, symbol, trigger_type, conviction}` (`conviction`, not `confidence`, and an ordinal not a probability — cf. 023), while trading/marketdata/portfolio set **no** context and ingest sets `{job_id, failed_symbols, error}`. Fail-closed on the missing key would have shipped a 100%-inert feature. Same family as 080 (absence-claim) / 023 & 081 (name+range ≠ producer contract) / 2026-08-02 F-10 (context-builder drift), now on the notify alert `context` Struct.
- **Evidence**: `services/xstockstrat-analysis/app/engine/live_loop.py:567-575`; `services/xstockstrat-trading/internal/service/trading.go` (fill/approval/reconciliation alerts, no Context); `services/xstockstrat-ingest/app/handlers/servicer.py:295`; feature 020 design.md § Rejected Alternatives + context.md round 1.
- **Rule it implies**: reinforces **P-03**/**C-01** — before gating or building a payload on a `context`/`Struct` key an "upstream" service supposedly sets, grep every producer's actual write site for that exact key; a plausible key name (`confidence`) and a persistence path (`JSON.stringify(context)`) prove neither that the key is written nor what it means.
### 2026-08-21 — config-secrets-and-scoping — assumption
- **Mistake**: The design duplicated a **write-authz decision on the client** — a client-side
  `is_secret` write refusal in the agent `set_config` tool plus edit-suppression of secret rows in
  config-ui — on the guess that operators shouldn't set secrets via MCP/UI. The backend admin gate +
  row-authoritative encryption already guard the write, so the client-side refusal was redundant and
  *blocked legitimate admin writes*; the operator reversed it in review (secrets are now writable via
  both MCP and config-ui, encrypted server-side).
- **Evidence**: `docs/roadmap/features/147-config-secrets-and-scoping/context.md` (PR #994 review,
  item 2); reversal in `services/xstockstrat-agent/app/tools.py` `set_config` +
  `services/xstockstrat-ui/src/app/config-ui/[namespace]/NamespaceEditor.tsx`.
- **Rule it implies**: guard a write-authz decision **once**, at the backend edge; a client-side
  re-refusal both drifts from the gate and blocks legitimate callers.

### 2026-08-21 — config-secrets-and-scoping — migration
- **Mistake**: Dropping the `trading_mode` column broke the **config-ui BFF audit route**, which
  directly `SELECT`s the config service's audit table — a runtime break in a *different service*,
  invisible to the migration and to CI, and beyond the two in-schema audit triggers the design's
  completeness sweep already caught.
- **Evidence**: `docs/roadmap/features/147-config-secrets-and-scoping/context.md` (Steps 7–9, audit
  route fix); `services/xstockstrat-ui/src/app/config-ui/api/audit/route.ts`.
- **Rule it implies**: a column-drop completeness sweep must grep **every** reader of the schema —
  including cross-service / BFF direct queries — not just the owning service's code and its triggers.

### 2026-08-25 — 155-watchlist-opportunity-signal-cues — assumption
- **Mistake (caught in design, not shipped)**: The proposed RED for a "stale filter" fix drove the second fetch via `page.reload()` with a swapped mock payload. A reload **remounts** the page and resets the `useState` filter selection (`activeSources` → `[]`), so the stuck-empty-list state the bug depends on can never form — the test would pass **green against unfixed code**, proving nothing (same vacuous-green family as 2026-07-29/074 and 2026-07-30/080). The defect is a *mount-persistent* state (`activeSources`) never reconciled against an *in-place* refetch (`refetchInterval`), so the repro must keep the component mounted.
- **Evidence**: `docs/roadmap/features/155-watchlist-opportunity-signal-cues/design.md` (FR-5, FIX D); `services/xstockstrat-ui/src/app/insights/opportunities/page.tsx:90,129-153`, `src/hooks/useOpportunities.ts:17-23`.
- **Rule it implies**: to reproduce a bug in state that survives a refetch, trigger the refetch **in place** (window `focus` / `refetchQueries`), never a `reload()`/remount — a remount resets the very state under test and yields a vacuous green (P-06 red-before-green must be proven on the mounted component).

### 2026-08-25 — 155-watchlist-opportunity-signal-cues — assumption
- **Mistake**: Added a **value** import of `@phosphor-icons/react` (which calls `React.createContext` at module scope) to `services/xstockstrat-ui/src/lib/opportunityShared.tsx` for the new cue maps. That module is transitively imported by **server** code — `src/lib/traderBff.ts:24` imports copilot stream constants from `src/lib/copilot.ts`, which imports `OPPORTUNITY_ACTION` from `opportunityShared` — so the icon lib landed in the `/trader/api/[...connect]` route's server bundle. `tsc`, lint, unit, and the dev-server e2e all passed; only the **production build** caught it: `TypeError: (0 , d.createContext) is not a function` while "Collecting page data" (CI `Frontend E2E Build`, green on the base branch). Same "shipped it to the client surface, forgot it also rides a server import chain" family as the C-10 shared-consumer entries, specialized to a client-only lib crossing the RSC boundary.
- **Evidence**: `services/xstockstrat-ui/src/lib/opportunityShared.tsx` (phosphor value import, now type-only); `src/lib/copilot.ts:7` → `src/lib/traderBff.ts:24`; fix `src/lib/readinessCue.ts` (the phosphor value import + cue maps, imported only by `'use client'` cue consumers); PR #1012 CI run 32908124461.
- **Rule it implies**: a module imported (even transitively) by a route handler / server plumbing must not statically import a **client-only** library that evaluates React (`createContext`, hooks) at module scope. Keep such value imports in a leaf only client components reach, and verify with a real `next build` (not just tsc/lint/dev-server e2e) — `pnpm build` is the only local check that exercises server-bundle "collect page data". Grep the server import chain (`traderBff`/`*Bff`/`route.ts` → its `@/lib/*` imports) before adding a client lib to a shared `lib/` module.

### 2026-08-26 — fix-signal-screen-crash — assumption
- **Mistake**: The exact `bar.timestamp`-does-not-exist / `MagicMock`-hides-it fail recorded on
  2026-08-06 recurred. Feature 064 fixed the six `servicer.py` sites and added real-`Bar` fixtures there,
  but the signal-blend scorer had been **extracted** to `app/services/scoring.py` (feature 060) with its
  own `MagicMock` bar builder (`tests/test_analysis_helpers.py:_make_bar`), so `scoring.py:17`'s
  `bar.timestamp.ToDatetime()` kept shipping — crashing every signal-weighted `ScreenSymbols` with
  `AttributeError: timestamp`, surfaced only on staging during the feature-154 fundamentals first-cycle
  check. The 2026-08-06 rule was right; it just wasn't applied to the code that moved.
- **Evidence**: `docs/reports/2026-08-26-signal-screen-bar-timestamp-crash-defect.md`;
  `services/xstockstrat-analysis/app/services/scoring.py:17` (`bar.time = 2`, no `timestamp`, per
  `packages/proto/marketdata/v1/marketdata.proto:44`); `tests/test_analysis_helpers.py:163-167`
  (`_make_bar` MagicMock); fix feature 160 (`bar.time` + real-`Bar` reshape of `_make_bar`).
- **Rule it implies**: when a function that reads proto fields is **extracted/copied into a new module**,
  the "real proto instance, not `MagicMock`" rule (2026-08-06) must follow it — audit the NEW module's
  test fixtures for `MagicMock` proto stand-ins, not just the origin's. A field-name typo re-hides in
  every `MagicMock`-fixtured suite the rule didn't reach.

### 2026-08-26 — 159-fix-offline-account-ui-gaps — assumption
- **Mistake**: A design (and its recon) asserted a status-transition path was "guarded" by reading only
  the *broker-call* precondition next to it, not the *local state write*. `CancelOrder` skips the broker
  cancel when `broker_order_id == ""` (`trading.go:1036`) but then sets `order.Status = ORDER_STATUS_CANCELED`
  **unconditionally** (`:1079`) — no offline / terminal-state / empty-`broker_order_id` guard on the local
  transition. So an OFFLINE NEW order (which by design has an empty `broker_order_id` and no broker client)
  can be flipped to CANCELED with no broker involved, silently violating the "offline orders are recorded
  NEW, never broker-CANCELED" guarantee (feature 159 FR-2). The recon's premise ("CANCELED requires a
  non-empty broker_order_id + non-offline client") was true of the broker cancel but false of the local
  write beside it — caught only by a dedicated code-trace after the design-adversary refused the UI-only
  closure. Same shape as the routing half: `PlaceOrder` decides offline solely from the in-memory pool tag
  (`:388`) and never re-reads the persisted account `broker_type`, so a pool/DB divergence misroutes.
- **Evidence**: `services/xstockstrat-trading/internal/service/trading.go:1036,1079` (guarded broker cancel
  vs unguarded local transition); `:285-317,388` (pool-tag-only routing); feature 159 `design.md` § Chosen
  Approach A (both guards), `context.md` § root-cause investigation (trading trace).
- **Rule it implies**: reinforces **C-10(b)**/**P-03** — when auditing whether a state transition is
  "guarded," read the precondition on the **state write itself**, not on an adjacent side-effect (a broker
  call, a notification) that happens to share the branch. A skipped side-effect is not a skipped transition.
  And a routing/authorization decision that reads an in-memory cache (broker pool) must be checked against
  the case where the cache diverges from the authoritative store — prefer reading the persisted value, or
  prove the cache cannot diverge, before calling the path safe.

### 2026-08-26 — notify-external-fanout — migration
- **Mistake**: Feature 020's design artifacts hardcoded a concrete migration number (017), env name
  (`dev`), and `ON CONFLICT` target (`…,trading_mode`); because a schema-reshaping feature (147)
  landed first, the config seed had to be renumbered to 018, re-pointed to `staging`, and rewritten to
  drop `trading_mode` at rebase — churn the artifacts guaranteed the moment they pinned volatile schema facts.
- **Evidence**: `services/xstockstrat-config/migrations/018_notify_fanout.up.sql`; feature 147 `017_config_secrets_and_scoping`; feature 020 context.md 2026-08-21 DEVIATION.
- **Rule it implies**: a config/DB-seed feature that will sit in a queue behind an in-flight
  schema-reshaping feature should treat migration number, env labels, and conflict-target columns as
  bind-at-rebase, not design-time constants — reconfirm them against `main-dev` immediately before execute.

### 2026-08-26 — order-snapshots-pnl-patterns — assumption
- **Mistake**: A cross-service event-string consumer was written matching an *assumed* spelling
  (`order.cancelled`, British) instead of the producer's actual emitted literal (`order.canceled`,
  American). No unit test catches a non-matching event string — the handler simply never fires, so
  cancel snapshots would have silently gone uncaptured. Only grep-verifying the producer's emit sites caught it.
- **Evidence**: producer emits at `services/xstockstrat-trading/internal/handler/trading.go:578,1220,1236,828,1248`; feature 042 context.md 2026-08-20 impl-spec review.
- **Rule it implies**: a consumer's hardcoded event/topic string must be copied from (or asserted
  against) the producer's actual emit site, and a producer↔consumer parity test should pin it — a
  spelling mismatch is invisible to normal tests.

### 2026-08-26 — unified-symbol-page — config
- **Mistake**: Designed a nullable per-bar series as `repeated google.protobuf.DoubleValue` assuming the
  wrapper conveys presence; at implementation this proved unimplementable — repeated wrapper elements
  have no presence, `HasField` raises, and Connect-JSON collapses a gap and a real `0.0` to the same `0`.
- **Evidence**: feature 125 context.md:967-979 (fixed with a per-point `IndicatorValue { optional double value = 1; }`).
- **Rule it implies**: to carry nullable scalars in a *repeated* proto field, wrap each element in a
  message with a proto3 `optional` scalar; `google.protobuf.*Value` only gives presence for a *singular*
  optional field.

### 2026-08-26 — unified-symbol-page — scope-creep
- **Mistake**: A page-retirement/redirect step nearly dropped shipped functionality (feature 132's Mute
  control, 083's Edge(BT) stat) that had landed on the target page *after* recon froze; the spec's
  grep-only inbound sweep also missed 4 later-added e2e specs pointing at the retired route.
- **Evidence**: feature 125 context.md:915-929 (Steps 22-26).
- **Rule it implies**: before retiring/redirecting a page, re-derive its *current* feature surface and
  inbound references against live trunk (not recon) — a consolidation spec written earlier cannot see
  features merged onto its deletion target since.

### 2026-08-26 — unified-symbol-page — assumption
- **Mistake**: Status-automation drift recurred — executing on a harness-pinned `claude/*` branch with a
  squash-merge (no `feature/<slug>` branch to reconcile) plus not flipping step/`status.md` state during
  execute left the feature stuck at "Step 1 / implementation-ready" despite completion; CI auto-promote
  silently skips anything not already `code-completed`. The same root cause hit feature 096.
- **Evidence**: feature 125 feature.md 2026-08-16 correction row; context.md:15-25 (096's identical failure).
- **Rule it implies**: when executing on a harness branch that will squash-merge, advance
  `status.md`/step statuses explicitly during execution — do not rely on CI auto-promotion, which only
  fires for features already at `code-completed`.

### 2026-08-26 — consolidate-watchlist-signal — assumption
- **Mistake**: The product spec named `form4-enhanced-ingest` as the *motivating* flow, but form4 scores
  `direction="watchlist"` signals at conviction 0.30 (< the 0.6 gate) → they land in `skipped_signals`
  and **never call `ingest_signal`** — so form4 triggers this feature exactly zero times. The stated
  driver was recoverable only by reading the skill; grounding (P-03) corrected it at design and the real
  trigger (any explicit `direction="watchlist"` caller) replaced it.
- **Evidence**: `.claude/skills/form4-enhanced-ingest/SKILL.md:59-61`; feature 127 context.md §Session 2026-08-19 (Phase 1 round 1 "PREMISE CORRECTION").
- **Rule it implies**: verify the cited motivating/producer flow actually reaches the code path before
  designing on it (P-03) — a plausible-sounding trigger in a product spec is not evidence.

### 2026-08-26 — consolidate-watchlist-signal — assumption
- **Mistake**: A new proto field on `WatchlistBinding` (`source`) was silently zeroed at insert despite a
  correct migration + insert path, because every portfolio watchlist write funnels through a central
  `normalizeBindings` (`portfolio_service.go:1139`) that reconstructs each binding field-by-field and
  never learned the new field — a runtime data-loss, not a compile error, found only by an execute-phase test.
- **Evidence**: feature 127 implementation-spec.md Step 4 (normalizeBindings preserve source); `services/xstockstrat-portfolio/internal/service/portfolio_service.go:1139`.
- **Rule it implies**: when adding a field to a proto message that passes through a hand-rolled
  normalizer/reconstructor, grep every normalizer on that type's write path and extend it in the same
  change — a field-by-field rebuild silently drops unknown fields.

### 2026-08-26 — symbol-page-section-nav — assumption
- **Mistake**: A `md:grid-flow-col md:auto-cols-fr` panel row overflowed horizontally by 59px at 390px
  because CSS grid items default to `min-width:auto`; the layout looked correct at desktop and only the
  390px `mobile-overflow` guard caught it.
- **Evidence**: feature 139 implementation-spec.md (archived) :508-511; context.md:194-199.
- **Rule it implies**: any CSS grid holding variable-width children needs `min-w-0` on the items, and
  every layout change must be re-run against the 390px overflow guard.

### 2026-08-26 — chart-data-freshness — config
- **Mistake**: A merge/promotion commit whose message did not contain the feature slug caused
  `ci-validate-feature-status.yml` to silently skip flipping the feature to `launched`; it sat at
  `code-completed` despite being live in production, needing manual status reconciliation.
- **Evidence**: feature 140 context.md 2026-08-19; feature.md Status History row 2026-08-19 (PR #981).
- **Rule it implies**: the squash/merge commit for a feature must include its `NNN-slug` (or the status
  automation won't detect promotion) — verify `launched` after promotion rather than assuming CI set it.

### 2026-08-26 — fix-opportunities-bars-fetch-oom — scope-creep
- **Mistake**: Recon and both adversarial grilling rounds scoped only to the function under change
  (`_compute_opportunities`) and never inspected the RPC's own read/return path, so a
  `_DEFAULT_OPP_PAGE_SIZE=50` read cap invalidated a compute-scale test asserting `>=200` (241 rows
  materialized, only 50 returned).
- **Evidence**: feature 141 context.md Step 2 (`servicer.py:109,2245`); fixed with `page_size=300`.
- **Rule it implies**: when a test must observe the output of a fix, ground the full read/return path
  (pagination defaults included), not just the write/compute site.

### 2026-08-26 — fix-opportunities-bars-fetch-oom — assumption
- **Mistake**: Shipped a SEV-2 fix against an unconfirmed root-cause hypothesis (chunk-lock exhaustion
  never validated against a real memory/lock profile); the ≥200-row test scale is a documented
  *substitute* for the unknown real incident size, not a reproduction.
- **Evidence**: feature 141 design.md Open Risks 1-2; context.md sdd-design + execute summary.
- **Rule it implies**: when root cause is unconfirmed, name the substitute proof explicitly in-test and
  pre-commit to an escalation path if the incident recurs.

### 2026-08-26 — daily-bars-only — assumption
- **Mistake**: A TDD "red" test that narrows a validation set can silently be a false-green.
  `pytest.raises(match=...)` is `re.search`, so a narrowed error substring still matches the old message;
  and probing a value invalid under *both* old and new rules (`"1w"`) exercises nothing. Only probing a
  value that flipped accepted→rejected (`15m`/`1h`) yields a genuine red→green.
- **Evidence**: feature 143 implementation-spec.md Deviation Log D-5; `services/xstockstrat-agent/tests/test_client.py`.
- **Rule it implies**: when testing a narrowed validation set, the RED must probe a previously-accepted
  (boundary-flipped) value, never a `match=` substring or a value invalid under both sets.

### 2026-08-26 — daily-bars-only — assumption
- **Mistake**: A ChartPanel e2e that captures the component's *mount* `GetBars` is flaky — the mount
  fetch races the async lightweight-charts series init and is never retried because `seriesRef` is not a
  `fetchBars` effect dependency. The bug only surfaced under a real prebuilt/CI e2e run, not `pnpm dev`.
- **Evidence**: feature 143 implementation-spec.md Deviation Log D-6; context.md Session sdd-execute Step 10 follow-up; `services/xstockstrat-ui/e2e/trader/chart-panel.spec.ts`.
- **Rule it implies**: to assert an outbound `GetBars` in a ChartPanel e2e, wait for `.tv-lightweight-charts`
  readiness then change a real `fetchBars` effect dep (bar-count) as the trigger; don't rely on the mount
  fetch, and run the prebuilt harness not the dev server.

### 2026-08-26 — fix-screener-soft-criterion — duplication
- **Mistake**: The `x / n if n else 0.5` magic-neutral-fallback for missing data recurred across three
  sites (PR #971 hard-filter, this feature's soft-criterion, and the still-unfixed
  `fundsignal_loop.py:294`). Fixing one instance does not clear the platform-wide pattern; the same
  defect keeps resurfacing per code path.
- **Evidence**: feature 144 context.md:86-90; unfixed twin `services/xstockstrat-analysis/app/engine/fundsignal_loop.py:294` (`_builtin_score`).
- **Rule it implies**: when fixing a "neutral default masks missing data" bug, sweep the whole service
  for the identical fallback shape and either fix or explicitly file each sibling.

### 2026-08-26 — symbol-page-panel-refinements — duplication
- **Mistake**: Adding a panel to feature 139's `SymbolPanelGroup` silently creates a hidden mobile
  `role="radio"` tab whose text **equals** the panel's card title, so any pre-existing unscoped
  `getByText('<title>')` starts matching 2 DOM nodes and fails Playwright strict mode on a *different,
  untouched* spec. Same class as the shared-`aria-label` collision (fails.md 2026-08-09): the second
  occurrence is off-screen (`md:hidden`) so it's invisible in the browser but present in the DOM.
- **Evidence**: feature 145 design.md §70; implementation-spec.md Step 3 (`:256`); context.md 2026-08-18 sdd-spec.
- **Rule it implies**: when promoting existing content into a `SymbolPanelGroup` panel, grep the whole
  e2e suite for unscoped `getByText`/`getByLabel` on that text and rescope to `getByRole('heading'|'radio')`
  before closing — the collision surfaces on a spec you didn't touch.

### 2026-08-26 — fix-backtest-annualized-return — assumption
- **Mistake**: `_compute_metrics` assumed `daily_equity` was one continuous daily curve, but the
  *aggregate* backtest path passes N concatenated per-symbol curves, under-scaling the annualization
  exponent ~N×. The assumption held for single-symbol callers and only broke on multi-symbol runs —
  invisible until the numbers looked wrong in staging.
- **Evidence**: feature 149 `servicer.py:522,525-529,571` (concat), `:3630-3632` (consumer); retained defect report.
- **Rule it implies**: a helper that assumes a specific series shape must assert/validate that shape, or
  the caller must pass the semantic quantity (`period_years`) explicitly.

### 2026-08-26 — manage-strategy-accept-object-rules — assumption
- **Mistake**: An MCP tool's strict `str` signature assumed clients send JSON as a *string*, but the
  Claude Code harness pre-parses JSON-object args and delivers a `dict`, so valid strategy registrations
  were rejected at the pydantic boundary — surfaced only by a live 4-strategy registration attempt against staging.
- **Evidence**: feature 149 context.md 2026-08-22; design.md (archived) §15-20.
- **Rule it implies**: for any MCP tool param that can be a structured value, accept `str | dict` — a
  JSON-pre-parsing transport will hand you a dict.

### 2026-08-26 — backtest-portfolio-sizing — assumption
- **Mistake**: A look-ahead/forward-fill RED test built on *ragged start/end* calendars passes green
  while the real look-ahead bug (using a future close to mark a *mid-series* gap) ships. The dangerous
  case is a mid-series gap, not ragged edges.
- **Evidence**: feature 150 design.md (archived) §91-93; Step 6.
- **Rule it implies**: any forward-fill/MTM feature must assert past-only marking with a mid-series-gap
  fixture, not merely ragged calendars.

### 2026-08-26 — backtest-portfolio-sizing — assumption
- **Mistake**: Changing a simulator's return-tuple arity silently breaks every unpacking call site and
  test repo-wide; discovered only when 267 existing tests failed to unpack. Papered with `[:4]` slicing
  helpers + a 5th-`[]` in mocks.
- **Evidence**: feature 150 Step 5 (both per-symbol simulators grew a 5th intent element).
- **Rule it implies**: widening a returned tuple's shape is a cross-cutting signature change — audit all
  unpack sites (or return a named struct) before editing.

### 2026-08-26 — backtest-next-bar-fill — assumption
- **Mistake**: design.md referenced AC-7/AC-8/AC-9 (cooldown/config/decouple) that were never authored
  in `acceptance.feature`; the impl-spec asserted those behaviors in a test body with no `@AC` tag,
  forcing a later append of AC-7..AC-11 to keep C-15 whole. The design invented acceptance IDs the story never created.
- **Evidence**: feature 151 context.md 2026-08-23 sdd-spec + sdd-review.
- **Rule it implies**: `/sdd-design` must not cite `@AC-N` IDs beyond what `acceptance.feature` actually
  contains; new behaviors need a `/sdd-story` acceptance touch, not a design-only reference.

### 2026-08-26 — backtest-next-bar-fill — config
- **Mistake**: A `get_int` config default (`analysis.backtest.default_fill_model`) cannot distinguish
  "key absent" from a configured `0`; this is only safe because both collapse to the legacy sentinel.
  An unwary future edit that adds a meaningful `0` value would silently break the fallback.
- **Evidence**: feature 151 design.md (archived) §86-88; Step 4.
- **Rule it implies**: an int config whose `0` means "unset" must keep `0 ≡ absent ≡ legacy`, and the
  intentional zero-trap must be commented so it isn't "fixed."

### 2026-08-26 — fix-ohlcv-chunk-lock-oom — duplication
- **Mistake**: Feature 141 fixed the ohlcv-bars OOM at only one of several structurally identical
  400-day bars-fetch call sites (`_compute_opportunities`), leaving `EvaluateReadiness` and other sibling
  paths unguarded; the SEV-2 recurred from an unguarded sibling four days later (141 launched 08-19 →
  153 triaged 08-24). 141's own design had named this recurrence as Open Risk 1.
- **Evidence**: feature 153 context.md:22-27; recon.md (archived) §49-58; relates to insights.md:2244 (141 dedup/semaphore).
- **Rule it implies**: when fixing a resource-exhaustion bug, enumerate ALL structurally identical call
  sites and fix at the widest shared layer (schema/cluster/global guard) — a fix scoped to the one
  observed-failing site invites recurrence through its siblings (C-10 blast-radius).

### 2026-08-26 — ui-auth-improvements — assumption
- **Mistake**: The user-reported "not staying signed in" was initially framed as a token-TTL problem;
  recon found the true cause was cookies written with **no `maxAge`** (session cookies dropped on browser
  close), while the server refresh token already lived 30 days. Chasing the reported symptom would have
  driven a needless identity/proto/config change.
- **Evidence**: feature 153 recon.md (archived) §20-22; design.md §12-13.
- **Rule it implies**: for "session doesn't persist" symptoms, verify cookie `maxAge`/expiry *before*
  assuming a server token-lifetime issue — the persistence knob is usually client-side.

### 2026-08-26 — ui-auth-improvements — assumption
- **Mistake**: A proposed FR acceptance test (`604800 ≤ 2592000`) compared two source literals and
  enforced nothing at runtime — a tautological test that would pass forever regardless of behavior;
  caught by the design-adversary and downgraded to a documented coupling comment.
- **Evidence**: feature 153 design.md (archived) §81-82.
- **Rule it implies**: a test asserting a relationship between two compile-time constants is not a test;
  encode such cross-system ceilings as a documented coupling, not a green tautology.

### 2026-08-26 — fix-fundamentals-signal-producer — assumption
- **Mistake**: The impl-spec (and the standing ledger note at fails.md:69-70) cited `PLATFORM_SUBNAV` as
  the config-ui shared-nav registration point, but that array is legacy/inert — `PlatformHeader` renders
  `NAV_GROUPS`. Registering there produced an unreachable page that passed local lint+tsc and failed only
  the CI nav-reachability e2e shard.
- **Evidence**: feature 156 context.md:220-222 (D-3); `services/xstockstrat-ui/src/components/shared/navGroups.tsx`, `PlatformHeader.tsx`; supersedes the stale `PLATFORM_SUBNAV` evidence in fails.md:70.
- **Rule it implies**: register new config-ui nav entries in `NAV_GROUPS` (`navGroups.tsx`), not
  `PLATFORM_SUBNAV`; C-10(a)'s reachability test must run in CI because it's the only gate that catches a
  wrong/dead nav surface.

### 2026-08-26 — offline-account-portfolios — assumption
- **Mistake**: The agent tool-count baseline was taken from a `@server.tool()` grep that missed one
  decorator *form*, yielding 28 when the true count was 29 — and the impl-spec review then mis-attributed
  the docstring's "29" as stale drift. Six inventory surfaces (docstring, decorators, agent CLAUDE.md
  table, `mcp-tools.md`, `test_tools_endpoint.py` name-set, `GET /api/tools`) all pivot on this count, so
  a wrong baseline propagates six ways.
- **Evidence**: feature 157 context.md:194-196 (review assumed drift), :210-212 (execute found true baseline 29).
- **Rule it implies**: verify an inventory count by the authoritative source-of-truth surface (the
  registered name-set / running `GET /api/tools`), never a single decorator grep — decorator forms vary
  and a grep undercounts silently.

### 2026-08-26 — durable-loop-scheduler — assumption
- **Mistake**: The impl-spec assumed `AnalysisServicer` exposed `self._db_pool` (it stores `db_pool`
  only inside repos), which would have hit F-04/C-01 at execute; and its Step-7 Codebase-Evidence
  overstated that a test "already references `run_opportunity_refresh_forever`" (grep: zero matches).
  Both were spec-grounding claims not verified against the tree until the impl-spec review caught them.
- **Evidence**: feature 158 context.md 2026-08-26 sdd-review impl-spec.
- **Rule it implies**: a spec's "already exists / already stored" claims must be grep-confirmed against
  the exact execution tree, not assumed from a sibling helper's shape — an advisory impl-spec review is
  the last cheap place to catch it before F-04 bites at execute.

- **2026-08-31 `ledger-event-export` (021) — `assumption`: Node `--experimental-strip-types --test`
  runs parameter-property services' unit suites VACUOUSLY (green at 0% coverage).** The ledger (and
  any Node service whose impl uses TS parameter properties, e.g. `constructor(private readonly pool)`)
  fails to load under `node --experimental-strip-types` ("parameter property is not supported in
  strip-only mode"); the test file's `try { await import(...) } catch {}` guard swallows it and every
  `if (!Impl) return;` short-circuits, so `pnpm run test:coverage` prints `All files | 0%` and still
  **exits 0** (c8 `--lines 40` passes a zero-file run). CI is green but the assertions never ran — the
  same vacuous-green trap as 2026-07-29 (feature 074).
- **Evidence**: feature 021 context.md + implementation-spec.md Deviation Log (2026-08-31 sdd-execute).
  Real red→green was obtained only by compiling (`pnpm run build`) and running
  `node --test dist/__tests__/*.test.js`.
- **Rule it implies**: for a Node service, never trust a green `--experimental-strip-types --test` run
  as coverage — confirm the impl actually imports (non-zero c8 lines), or run the compiled `dist`
  tests. The configured runner should build-then-`--test` (or use `--experimental-transform-types`
  with extension resolution); until fixed, treat these suites as characterization-only in CI.

### 2026-08-31 — 167-watchlist-single-strategy-update — assumption

- **What happened**: feature 167 added an `UpdateWatchlistBinding` route to `e2e/helpers/watchlistMock.ts`
  as a raw `page.route` handler returning `{ binding, updatedAt: { seconds: '0', nanos: 0 } }`. Unlike
  the `connectNodeAdapter`-backed `mock-backend.ts` (which serializes JS objects to Connect-JSON for
  you), a raw `page.route` body IS the wire response, so it must already be Connect-JSON. A
  `google.protobuf.Timestamp` field encodes as an **RFC3339 string** (`"1970-01-01T00:00:00Z"`), not
  `{seconds,nanos}`. The malformed shape threw on the browser client's response decode → the mutation
  rejected → `onSuccess` never ran → EVERY test that drives that RPC failed (8 in one file), not just
  the new one.
- **Why it hid**: the existing watchlist mock routes never returned a Timestamp (Watchlist's
  created_at/updated_at were simply omitted), so this was the first raw-`page.route` Timestamp in that
  helper; the failure surfaced as "the Select never reflects the pick", masking the decode error.
- **Rule it implies**: in a raw `page.route`/`route.fulfill` mock body, hand-write **Connect-JSON**, not
  the proto wire/JS shape — Timestamps are RFC3339 strings, `bytes` are base64, enums are the name
  string or the integer, `int64` is a decimal string. When a field isn't read by the code under test,
  omit it rather than guess its JSON shape. (Related: also match request URLs on the `/<Method>` segment
  — the connect path is `<pkg>.<Service>/<Method>`, a DOT precedes the service, so a `'/<Service>/'`
  `.includes` never matches.)

### 2026-09-01 — 142-fix-fundamentals-upsert-invalid-json — assumption
- **Mistake**: A `::jsonb` SQL cast was applied to `$14` in `UpsertFundamentals` assuming it would
  override the pgx wire OID for a `[]byte` parameter. Under `QueryExecModeExec` pgx sends `[]byte` as
  `bytea` regardless of the SQL text — `bytea::jsonb` goes through hex-escaped representation and is
  never valid JSON. The cast-only fix (PR #967) was deployed to staging and confirmed broken there,
  wasting a deploy cycle. Only the live-DB repro (Steps 1/3) would have caught this before merge;
  those steps were blocked for lack of Docker in the execute sandbox.
- **Evidence**: feature 142 context.md 2026-08-16 entry ("PR #967 merged and deployed to staging —
  the `::jsonb`-cast-only fix did NOT resolve the bug"); pgx v5 doc comment on QueryExecModeSimpleProtocol
  (shared behavior with Exec mode: "string must be used instead for text type values including json and jsonb").
- **Rule it implies**: a `::jsonb` SQL cast does NOT override the Go wire OID — `[]byte` under
  `QueryExecModeExec` is always `bytea`. Bind JSON as `string`; confirm with a `DB_PGBOUNCER=true`
  integration test against a real Postgres before merging, even without Docker.

### 2026-09-01 — 142-fix-fundamentals-upsert-invalid-json — assumption
- **Mistake**: The mandatory live-DB repro gate (Steps 1 and 3) was marked `blocked` across multiple
  sessions because the execute sandbox lacked Docker, preventing the full PgBouncer stack. This caused
  two incomplete deploys. The repro actually needed only `DB_PGBOUNCER=true` + any real Postgres binary
  — no Docker, no actual PgBouncer. The insight unlocking it (PostgreSQL 16 binaries + Go 1.27 already
  present) was only discovered in the 2026-08-29 session, after the fix had already shipped to production.
- **Evidence**: feature 142 context.md 2026-08-29 entry ("Insight that unblocked it: the bug needs only
  pgx in `QueryExecModeExec` (`DB_PGBOUNCER=true`) against *any* real Postgres"); feature.md Status History.
- **Rule it implies**: a "needs PgBouncer" execution block should immediately re-evaluate whether
  `DB_PGBOUNCER=true` + local Postgres satisfies the repro — PgBouncer mode is a driver flag, not an
  infrastructure requirement.

### 2026-09-01 — 161-surface-signal-weight-decay-config — assumption
- **Mistake**: The `WEIGHT_KEY_REGISTRY` in `configServiceImpl.ts` was indexed by the bare `r.key`
  column value (namespace-stripped `key`) rather than the full `namespace.key` path. This caused
  `SCALAR_BOUNDS_REGISTRY[r.key]` lookups to always return `undefined` in production (the DB `key`
  is the suffix only), making the bounds validation silently never emit — breaking AC-6. The latent
  bug existed for the previous `FLOAT_MAP` path and was masked by non-representative full-path test
  fixtures.
- **Evidence**: feature 161 context.md Session 2026-08-26 sdd-review impl-spec (warning flagged as
  "C-01, load-bearing" for Steps 6/7); `services/xstockstrat-config/src/grpc/configServiceImpl.ts:508`
  (`WEIGHT_KEY_REGISTRY[r.key]` → fixed to `` `${namespace}.${r.key}` ``).
- **Rule it implies**: config-service registry maps must be indexed by the full `namespace.key` path;
  using the bare DB key column is a permanent no-validation bug. Test fixtures must use the split-key
  DB form (not a full-path override) to catch this.

### 2026-09-01 — 161-surface-signal-weight-decay-config — config
- **Mistake**: The original product spec's scope explicitly said "no proto changes," but the chosen
  design (server-side enforced bounds for the decay key) required adding `config.v1.ValueType.VALUE_TYPE_FLOAT_SCALAR=2`.
  This was an operator-approved scope override (Fork 1) but was not anticipated at story time, causing
  a round-trip back to the user during design. The pre-existing `FLOAT_MAP=1` value's removal from
  live code also required careful handling (`[deprecated=true]` retention for enum stability).
- **Evidence**: feature 161 context.md Session 2026-08-26 sdd-design (operator decisions AskUserQuestion
  P-04, Fork 1); `packages/proto/config/v1/config.proto:80-83`.
- **Rule it implies**: any feature touching config validation logic should explicitly gate on "do we
  need new proto enum members?" in the product spec's Constraints section, not assume no-proto by default.

### 2026-09-01 — 163-snapshot-offline-positions — assumption
- **Mistake**: The `SnapshotOfflinePositions` handler initially was designed without acquiring the
  per-account `confirmLock` around persist+recompute+emit — missing that `ConfirmOrder` already holds
  this non-reentrant mutex and that `@AC-10` idempotency requires serialized recompute. Caught only
  in the 3rd round of design adversarial grilling; if shipped without the lock the snapshot handler
  could race with `ConfirmOrder`, producing a lost-update / double-emit.
- **Evidence**: feature 163 context.md Session 2026-08-30 sdd-design (Round-3 blocker); design.md
  § Chosen Approach; `services/xstockstrat-trading/internal/service/trading.go:842-857,912-914`.
- **Rule it implies**: any new request handler that shares a recompute+emit path with an existing
  mutex-protected handler must acquire the same per-account lock around the entire persist→recompute→emit
  sequence; surfacing this in the design (not the execute) phase is why the 3-round full debate paid off.

### 2026-09-01 — 163-snapshot-offline-positions — assumption
- **Mistake**: The initial story proposed using an existing ledger `account.positions.synced` event or
  synthetic fill orders to represent the baseline snapshot. Both were wrong: the ledger's `idempotency_key`
  returns the original row on re-submit (not overwrite), making replace-semantics impossible; synthetic
  sell orders would corrupt realized P&L by registering as closing trades. The correct model (a plain
  mutable `trading.offline_position_baselines` table) was only established during sdd-story's read-only
  recon, before any spec was written.
- **Evidence**: feature 163 context.md Session 2026-08-29 sdd-story ("Storage: offline fills are
  `trading.orders` rows … Decision: the baseline is a **separate table**, NOT synthetic orders — a
  synthetic sell would register as a closing trade and corrupt realized P&L").
- **Rule it implies**: before proposing to "add to the ledger" or "model as orders," verify the ledger's
  idempotency-key semantics and the P&L accumulator's response to synthetic rows — both are non-obvious
  and contraindicated for replace-semantics use cases.

### 2026-09-01 — 163-snapshot-offline-positions — assumption
- **Mistake**: The `account.positions.synced` reconciliation payload shipped in feature 157 was missing
  `user_id` (the add-ikbr-account-support trap from `fails.md`), and the same trap nearly repeated in
  feature 163's baseline audit event. The `fails.md` ledger entry explicitly flagged this trap at
  sdd-story time, which led to the `non-empty user_id` requirement being baked into design.md before
  the execute phase.
- **Evidence**: feature 163 context.md Session 2026-08-29 sdd-story (Known traps folded into product-spec,
  citing 2026-08-05 add-ikbr-account-support fails.md entry); design.md ("non-empty user_id on the shared
  emit (add-ikbr trap)").
- **Rule it implies**: the `account.positions.*` family of reconciliation payloads must always include
  `user_id`; any new emitter of these events must verify `user_id` is set before the first emit (reinforces
  the existing add-ikbr fails.md entry as a repeat class).

### 2026-09-01 — 164-agent-broker-account-tools — assumption
- **Mistake**: The `tests/test_tools_endpoint.py` file asserts the EXACT set of tool names as a set
  literal (`names == {...30 names...}`). This was not in the original recon or the initial design; it
  was caught by `/sdd-spec`'s codebase grounding pass and added to Step 4's instructions before
  execute. Without catching it at spec time, adding two tools would have broken CI with a test failure
  not covered by the impl-spec's listed steps.
- **Evidence**: feature 164 context.md Session 2026-08-27 sdd-spec ("New surface the design missed —
  folded into Step 4: `tests/test_tools_endpoint.py:22-54` asserts the EXACT set of 30 tool names").
- **Rule it implies**: any `/sdd-spec` grounding pass for a new agent tool must check `test_tools_endpoint.py`
  for an exact-set assertion on tool names; missing this surfaces only at CI, not at design time.

### 2026-09-01 — 164-agent-broker-account-tools — config
- **Mistake**: `services/xstockstrat-ui/src/lib/copilot.ts` `COPILOT_MCP_TOOL_COUNT=24` was already
  stale (real count was 30) before feature 164 shipped; the design scoped drift discharge to agent
  surfaces only and left copilot.ts out of scope, but the ledger (fails.md:1530-1532) mandates
  syncing ALL six tool-count surfaces. Fixed as an operator-approved deviation at execute time
  (24→32), but should have been in scope from the design.
- **Evidence**: feature 164 context.md Session 2026-08-27 sdd-execute (Deviation: "also synced
  `services/xstockstrat-ui/src/lib/copilot.ts` `COPILOT_MCP_TOOL_COUNT` 24 → 32");
  `services/xstockstrat-ui/src/lib/copilot.ts:14`.
- **Rule it implies**: the six tool-count surfaces include `COPILOT_MCP_TOOL_COUNT` in copilot.ts;
  any design or spec for a new agent tool must list it in the Files section, regardless of whether
  the UI is the "affected service".

### 2026-09-02 — 021-ledger-event-export — scope-creep
- **Mistake**: Adding a parameter to a shared emit helper (`emitLedgerEvent`) silently broke a second
  call site (`internal/service/order_intent.go:166`) that the design/spec Files list omitted; the
  `service` package would not compile and it was caught only at impl-spec review, not design. 26 total
  call sites had to change.
- **Evidence**: feature 021 `services/xstockstrat-trading/internal/service/{trading.go,order_intent.go}`;
  context.md (2026-08-31 sdd-execute).
- **Rule it implies**: before changing a shared helper's signature, grep **all** call sites and list
  every one in the step's Files — a partial list fails at compile, not review.

### 2026-09-02 — 029-signal-performance-attribution — assumption
- **Mistake**: A spec/design `path:line` reference for an event emit was stale — the fee stamp pointed
  at `trading.go:731-732` (the submit path, which emits `order.broker_submitted`), not the true
  `order.filled` emit sites in `pollFills` (`:1712`/`:1728`).
- **Evidence**: feature 029 implementation-spec Step 5; context.md (sdd-spec session).
- **Rule it implies**: verify the *actual* emit site by grepping the event string, not the nearest
  place the payload struct is populated.

### 2026-09-02 — 031-strategy-performance-dashboard — assumption
- **Mistake**: `/sdd-spec`/design described a **reused** primitive's behavior from memory —
  "`TradingModeBadge` shows nothing in production" — but it actually renders a "live" badge, forcing a
  shipped deviation (a dedicated paper-only `data-testid` span so AC-9/AC-10 had an unambiguous target).
- **Evidence**: feature 031 implementation-spec Deviation Log; context.md.
- **Rule it implies**: verify a reused component's actual render behavior (read the component) before
  writing an AC that depends on its negative/absent state.

### 2026-09-02 — 043-user-management-ui — assumption
- **Mistake**: The design spec set the audit `idempotency_key` to include `Date.now()`, which silently
  defeats ledger dedup — a retry produces a new key and a duplicate event. Caught in impl-review, not by
  tests; shipped `${eventType}:${targetUserId}:${traceId}` (stable) instead.
- **Evidence**: feature 043 context.md; design.md idempotency_key.
- **Rule it implies**: idempotency keys must derive only from stable inputs (event type + target id +
  correlation id), never a timestamp.

### 2026-09-02 — 095-opportunity-live-market-enrichment — assumption
- **Mistake**: Adding read-time side-reads to an existing RPC (`ListOpportunities` gained
  `GetLatestPrice`/`GetBars` calls) silently broke 4 pre-existing tests that asserted the exact set of
  downstream calls — hidden test coupling to call patterns, a real behavior change not a regression.
- **Evidence**: feature 095 context.md (4 re-scoped servicer tests).
- **Rule it implies**: when an RPC gains new downstream reads, expect and re-scope any test asserting
  its exact outbound-call set; treat call-count assertions as brittle coupling.

### 2026-09-02 — 095-opportunity-live-market-enrichment — scope-creep
- **Mistake**: The design flagged a governance note for `signal_params.{target,stop}` as a new
  convention (ad-hoc-sentinel risk, fails 063/C-10(c)), but no execute session confirmed it was written —
  a grep of `config-governance.md` post-launch found it absent, so the convention shipped undocumented.
- **Evidence**: feature 095 design.md Open Risks; `docs/patterns/config-governance.md` (no `signal_params`
  entry).
- **Rule it implies**: a "governance note required" Open Risk must be closed with a cited doc edit before
  launch, or it silently becomes an undocumented convention.

### 2026-09-02 — 110-wire-signal-confidence-to-position-sizing — assumption
- **Mistake**: A "blank means auto-size" input coerced via `parseFloat('')` yields `NaN`; Go's
  `NaN <= 0` is false, so it bypasses the `qty <= 0` sizing gate and sends `NaN` to the broker. Blank
  must be coerced to a real `0`.
- **Evidence**: feature 110 `services/xstockstrat-trading/.../trading.go:457`; `OrderForm.tsx`.
- **Rule it implies**: when a sentinel drives a `<= 0` (or similar) numeric gate, coerce empty input to
  an explicit in-band value; never rely on `NaN` comparisons.

### 2026-09-02 — 110-wire-signal-confidence-to-position-sizing — scope-creep
- **Mistake**: The product-spec named an orphaned, feature-125-superseded component
  (`SignalOrderTicket.tsx`, zero importers) as the consumer surface. Wiring it would have been a silent
  C-14 miss (backend wired, no live consumer). Recon caught it; design retargeted to the live `OrderForm`
  render site and deleted the orphan + redirect stub in-scope.
- **Evidence**: feature 110 recon.md; `trader/positions/[symbol]/page.tsx:342`.
- **Rule it implies**: before wiring a spec-named UI surface, grep-verify it has live importers/routes —
  a spec name is not proof the component is reachable.

### 2026-09-02 — 110-wire-signal-confidence-to-position-sizing — config
- **Mistake**: A deletion-verification guard `grep -rn "insights/market"` over-matched a surviving
  comment in a preserved sibling test, failing CI even on a correct implementation; narrowed to
  `goto('/insights/market` (real navigations only).
- **Evidence**: feature 110 `e2e/nav-reachability.spec.ts`; context.md (sdd-review + sdd-execute).
- **Rule it implies**: scope "absence" verification greps to the specific construct being removed (e.g.
  `goto('/path`), not the bare substring, so surviving comments/siblings don't false-fail.

### 2026-09-02 — 165-pwa-notifications — config
- **Mistake**: Regenerating stubs with a locally-installed toolchain produced an unrelated cosmetic
  `analysis.pb.go` whitespace change from a `protoc-gen-go` version difference vs CI; had to revert it
  and pin the plugin to v1.36.11 to keep the gen diff scoped to the changed proto.
- **Evidence**: feature 165 context.md (buf-on-host regen).
- **Rule it implies**: before committing regenerated stubs, verify `git diff packages/proto/gen/` is
  scoped to your proto and that local plugin pins match CI's — an out-of-scope gen diff means a
  plugin-version mismatch, not a real change.

### 2026-09-02 — 166-mcp-client-signal-source — assumption
- **Mistake**: Design/spec assumed `is_secret` is a field of `SetConfigRequest`; it is on the
  `ConfigValue` message. A write that sets it on the request silently fails to mark the row secret (the
  config backend reads `value.is_secret` on write).
- **Evidence**: feature 166 `services/xstockstrat-config/src/.../configServiceImpl.ts:458`; impl-spec
  Deviation Log.
- **Rule it implies**: when writing a config secret, set `ConfigValue.is_secret`, not a request-level
  flag — verify against `config.proto` before coding.

### 2026-09-02 — 167-watchlist-single-strategy-update — assumption
- **Mistake**: A Connect request-path counter keyed on `.includes('/PortfolioService/<Method>')` never
  matched and read 0 — the Connect path is `...xstockstrat.portfolio.v1.PortfolioService/<Method>` with
  a **dot** before the service name — silently corrupting an AC-6 request-count assertion.
- **Evidence**: feature 167 implementation-spec Deviation Log (e2e mock request counter).
- **Rule it implies**: match Connect request URLs on the unique `/<Method>` segment (or the full dotted
  path), never on `/<ServiceName>/`.

### 2026-09-02 — 167-watchlist-single-strategy-update — assumption
- **Mistake**: Relocating a write to a new mutation hook silently dropped it from the Layer-1 in-flight
  guard — `writeInFlight` only counted the old `updateWatchlist.isPending`; the new hook's `isPending`
  and a delayed-response concurrency-test override both had to be re-pointed or the guard regressed
  unnoticed.
- **Evidence**: feature 167 recon.md; implementation-spec Deviation Log.
- **Rule it implies**: when moving an operation to a new mutation hook, audit every guard/aggregator
  (`writeInFlight`, `useIsMutating` keys, concurrency tests) that referenced the old hook.

### 2026-09-04 — 172-fix-portfolio-max-drawdown-unenforced — assumption
- **Mistake**: A design (and the recon feeding it) assumed a persisted column named `equity` held
  account equity, and scoped a cheap fix ("one repo read, reuse the series") on that basis. Grounding
  the *writer* disproved it: `portfolio.snapshots.equity` is **cashless position mark-to-market**
  (`portfolio_service.go:686-706`, `InsertSnapshot(... equity, cash=0 ...)`), not account equity — the
  authoritative cash+positions figure lives in a **different** table, `account_balances.equity`
  (broker-synced). Computing a drawdown risk control on the cashless column would fire false alerts when
  a user de-risks to cash (position value craters, account equity intact) — the exact "looks wired,
  misleads" state the fix existed to prevent. The "cheap" cost estimate was an artifact of the wrong
  column: the correct basis needs a persisted true-equity high-water-mark (a new migration), turning a
  SEV-3 one-liner into a medium change. Same family as the annualized-return metric computed on a
  misassumed series shape.
- **Evidence**: `services/xstockstrat-portfolio/internal/service/portfolio_service.go:686-706` (cashless
  snapshot writer) vs `internal/repository/portfolio_repo.go:376-398` (broker-authoritative
  `account_balances.equity`); disproven in feature 172's `/sdd-design` R1.
- **Rule it implies**: before reusing a persisted column as the basis for a computed metric (esp. a
  financial/risk one), read the code that WRITES it and confirm it contains the quantity the name implies
  — a column named `equity` is not necessarily account equity. A "cheap because we can reuse X" cost
  estimate is only as good as the verification that X is what you think. Reinforces C-01/P-03, no new ID.

### 2026-09-06 — mcp-user-profile-roles — assumption
- **Mistake**: The `xstockstrat-identity` node:test suite (`src/__tests__/*.test.ts`) is run by `pnpm test`/`test:coverage` via `node --experimental-strip-types`, and each test file guards its target import in a `before()` `try/catch` that silently skips every test if the import throws. On **Node 22** (the repo `.nvmrc`) strip-only mode both rejects TypeScript **parameter properties** (`constructor(private readonly pool: Pool …)`) and does not resolve the tests' `../grpc/*.js` specifiers to `.ts` — so the whole suite reports "N pass, 0 fail" while executing **zero assertions**. CI only escapes this because it pins Node **24** (`.github/workflows/ci.yml` setup-node), where strip-types handles both. A local `pnpm test` on the pinned `.nvmrc` Node 22 is therefore a vacuous green.
- **Evidence**: `services/xstockstrat-identity/package.json` (`test`/`test:coverage` use `--experimental-strip-types`), `.nvmrc` (`22`) vs `.github/workflows/ci.yml` (`node-version: "24"`); the `before()` skip-guard + top-of-file comment in `services/xstockstrat-identity/src/__tests__/identityServiceImpl.test.ts`. Same "green suite, zero assertions" family as 2026-07-29/074.
- **Rule it implies**: to actually execute a Node service's node:test suite off Node 24 (e.g. a Node-22 sandbox), compile first (`tsc -p` incl. tests) and run `node --test dist/**` + `c8` — do not trust a strip-types "N pass" without confirming the target import loaded (`typeof Impl === 'function'`). A red-before-green capture that shows the *same* pass count with and without the implementation is the tell that the suite is skipping.

### 2026-09-09 — 169-mcp-get-positions-tools — assumption
- **Mistake**: Product spec AC-4 specified `PERMISSION_DENIED` for unauthorized position access, but the backend silently returns an empty list via `WHERE user_id=$1` filter — no error is raised. The AC was corrected pre-execution.
- **Evidence**: feature 169 product-spec.md AC-4; `services/xstockstrat-portfolio/internal/repository/portfolio_repo.go` (WHERE user_id=$1).
- **Rule it implies**: verify the backend's actual error behavior before specifying auth-failure error codes in acceptance criteria — a `WHERE user_id=$1` filter returns empty, not PERMISSION_DENIED.

### 2026-09-09 — 170-watchlist-bulk-default-strategy — assumption
- **Mistake**: Playwright `waitForRequest` regex assumed slash-delimited Connect-RPC routes (`/ServiceName/Method`) but the actual paths use dot-delimited fully-qualified names (`.xstockstrat.portfolio.v1.PortfolioService/Method`), causing the intercept to silently never match.
- **Evidence**: feature 170 e2e tests; `services/xstockstrat-ui/e2e/` Playwright test fixtures.
- **Rule it implies**: never assume slash-delimited service paths in Connect-RPC; match on the dot-delimited FQN or use `endsWith('/MethodName')`. Same family as fails.md:2187-2192 (feature 167).

### 2026-09-09 — 171-fix-agent-trading-mode-otel-attr — assumption
- **Mistake**: Node telemetry `buildResource` was designed with deferred `require()` inside the function body, but ledger/identity run their tests via `node --experimental-strip-types` (ESM mode) where `require` is undefined. The design did not account for the two different Node test runners (strip-types ESM vs tsc-first CJS) across the four leaf services. The `.ts` import extension required by ESM then broke the `tsc` production build (`TS5097`), caught only by feature 175's stacked build gate.
- **Evidence**: feature 171 context.md:165 (Step 5 deviation), context.md:191-192 (tsconfig fix follow-up), Deviation Log:401-427.
- **Rule it implies**: when writing cross-service code that touches Node services with different test runners (strip-types ESM vs tsc-first CJS), verify both the test run AND the production `tsc` build in each service — a test-only import style can break the build if `tsconfig.json` compiles test sources.

### 2026-09-09 — 174-fix-config-watcher-client-id — scope-creep
- **Mistake**: A findings entry bundled two distinct defect classes (identity copy-paste + dead `sandbox_*` helpers) in one row. When a fix addressed only one, the teardown risked wholesale-resolving the row and silently dropping the unfixed defect. Required explicit NARROW discipline: strike only the resolved clause, retain the live clause with corrected line numbers.
- **Evidence**: feature 174 design.md:63-68; implementation-spec.md:315-322; context.md 2026-09-04 sdd-design R2.
- **Rule it implies**: when a findings row bundles multiple defect classes and a fix resolves only a subset, NARROW (strike the resolved clause, retain the rest) — never wholesale-resolve.

### 2026-09-09 — 175-fix-dead-code-cleanup-batch — assumption
- **Mistake**: A stale context-constitution-findings entry from feature 043 incorrectly stated identity's `propagation.ts` was "live via ledgerAudit," nearly scoping the deletion to 3 services instead of all 4. Disproved: `ledgerAudit.ts` uses its own inline `PROPAGATED_HEADERS` const over gRPC Metadata, never imports the HTTP-edge module.
- **Evidence**: feature 175 context.md; `services/xstockstrat-identity/src/grpc/ledgerAudit.ts`.
- **Rule it implies**: treat a findings entry's "already investigated" tag as a claim to re-verify, not a fact — a stale finding can propagate a false "already addressed" signal.

### 2026-09-15 — 190-opportunities-server-side-filters — assumption
- **Mistake (caught in design, not shipped)**: pushing user-facing FILTERING (source/action) plus a derived-`_primary_source` SQL predicate into `analysis.ListOpportunities` while the ENTIRE `xstockstrat-analysis` repo SQL surface is fake/mock-verified — `tests/conftest.py` is proto-path-only, there is no testcontainers/live-PG fixture, `scripts/integration-test.sh` is dead and CI-wired to nothing, and `_FakeOppRepo` (`tests/test_analysis_servicer.py:4030`) re-implements the SQL semantics in Python. So no test executes the real `read()`/`available_sources` SQL against Postgres: a subtly-wrong `LATERAL ... WITH ORDINALITY`, `ORDER BY`, or `= ANY($sources)` guard can ship GREEN. SQL-text/bind assertions (`tests/test_opportunities_repo.py`) prove the query string was built, never that Postgres evaluates it as intended.
- **Evidence**: feature 190 design.md § Verification strategy + Open Risk O10; `services/xstockstrat-analysis/tests/conftest.py`, `tests/test_opportunities_repo.py:19-34`, `tests/test_analysis_servicer.py:4030-4091`; `scripts/integration-test.sh:4-11`.
- **Rule it implies**: (1) kill *marker-set drift* by construction — hoist a shared skip-list/enum to one constant and BIND it (`= ANY($n::text[])`), never re-type the literal in both SQL and Python, so the two cannot diverge by edit. (2) SQL-text assertions + a fake that mirrors intended semantics are a vacuous-green cousin of fails.md:577 for *runtime* semantics — pin the pure logic as a unit test, spy on the repo boundary for consumption (don't teach the fake the new logic), and record the residual runtime-`LATERAL`/`ORDER BY` gap explicitly. (3) The durable fix is a **shared analysis conftest real-DB fixture** benefiting every repo query — a platform follow-up, not a per-feature one-off harness (C-18: don't half-build a rotting testcontainers rig inside one feature branch). Any analysis feature that moves *filtering* (not just ranking) server-side should weigh seeding that fixture.
### 2026-09-15 — fix-trading-config-key-mismatch (192) — design trap
- **Mistake (caught in design R3, not shipped):** a data migration that heals a config `key` column from
  namespace-relative to full-dotted fixes every reader keyed on the NEW (full-dotted) form but silently
  breaks every reader still keyed on the OLD (bare) form — and those readers are not only the service that
  owns the namespace. Feature 189's first "atomic edit set" listed the three backend writers
  (`escalateSystemic`, config `authz.ts` allowlist, `SetConfig` enum guard) but omitted a live **frontend**
  reader: `services/xstockstrat-ui/.../trader/positions/page.tsx:120-121` reads bare
  `getConfig(...).values['trading_state']`, which the rename turns to `undefined` → the platform-wide
  restriction banner goes dark. Same class as the config bare-vs-full `namespace.key` seam in
  `fails.md:2005-2016`.
- **Rule it implies:** when a change alters the KEY (or shape) a config value is served under, grep EVERY
  consumer across all languages/services (Go getters, Node/TS `values['<key>']`, Python, e2e fixtures/mocks)
  for both the old and new key string before calling the edit set "atomic" — a key-format migration is a
  cross-service consumer-surface change (C-10/C-14), not a single-service data fix. Its tests' fixtures must
  use the post-migration (server-shaped) key form or they pass vacuously (fails.md:1650/2005).
- **Also (reusable pattern):** a Go WatchConfig consumer that must read keys from a namespace other than its
  own subscribes to MULTIPLE namespaces via one `watchLoop` goroutine per namespace merged under one mutex,
  with a per-namespace SNAPSHOT-scoped replace (delete-by-`ns.`-prefix + insert in one lock) and a
  per-namespace readiness latch — never a single wholesale `w.snapshot = snap.Values` (a second stream would
  clobber the first). Config supports only one namespace per `WatchConfig` request.

### 2026-09-16 — readiness-caching-poll-discipline — migration
- **Mistake**: An in-band sentinel row (a conviction-0 "computed but empty" record in `opportunities`) is filtered out by the consumer's read conviction-floor, so it re-triggers recompute every poll, blocks empty→non-empty transitions, and trips the NOT-NULL multi-consumer INSERT trap (fails.md:757-769). A dedicated state table (`opportunity_compute_state`) is the fix.
- **Evidence**: feature 177 (archived) context.md Archive Synthesis; migration 023_opportunity_compute_state.
- **Rule it implies**: model "computed-empty" as a dedicated compute-state row, never as a filtered-out in-band record.

### 2026-09-16 — readiness-caching-poll-discipline — assumption
- **Mistake**: A multi-writer freshness gate stayed stale because only one of three completion paths (`_kick._run`) stamped it — the cold `_materialize_opportunities` and the daily `_opportunity_refresh_tick` paths did not — so the empty-universe gate silently never engaged (FR-3 unmet).
- **Evidence**: feature 177 (archived) context.md Archive Synthesis; shared `_replace_and_stamp_compute_state` helper.
- **Rule it implies**: when a freshness gate is read on one path, stamp it on EVERY write path that can produce the gated state; centralize in one helper.

### 2026-09-16 — readiness-caching-poll-discipline — config
- **Mistake**: A read-through live-enrichment memo that caches misses/failures suppresses a recovered value or persists a stale price as current (@AC-11) — the memo must be success-only (`last_price is not None AND spark is not None`) and tightly TTL-bounded, with `ttl==0` disabling it.
- **Evidence**: feature 177 (archived) context.md Archive Synthesis.
- **Rule it implies**: memoize only successful reads; never cache an unavailable/failed fetch.

### 2026-09-16 — readiness-caching-poll-discipline — assumption
- **Mistake**: recon.md line-number anchors drifted because a coupled sibling feature (176) merged into the branch mid-flight; the spec had to re-anchor every evidence citation against the post-merge tree before speccing.
- **Evidence**: feature 177 (archived) context.md Archive Synthesis (sdd-spec session).
- **Rule it implies**: re-anchor recon evidence against HEAD whenever a coupled sibling merges before /sdd-spec.

### 2026-09-16 — quote-fanout-batching — assumption
- **Mistake**: The product spec and its source performance-audit both asserted marketdata "already exposes a batch `GetLatestQuotesMulti`" RPC — it was an internal Go helper (`MultiSymbolSource`), never a gRPC RPC. Product-spec review FAILED first pass; the feature scope and the audit report both had to be reworked/corrected.
- **Evidence**: feature 178 (archived) context.md Archive Synthesis (2026-09-04 sdd-review).
- **Rule it implies**: verify any "the RPC already exists" claim against the `.proto` source, not against an internal helper name or a cited audit.

### 2026-09-16 — quote-fanout-batching — assumption
- **Mistake**: Batching a cross-service read silently changed the failure aggregate — one transport error now drops the entire cold set (a different denominator) instead of one symbol, observably changing `checkRiskLimits` concentration, `broadcastSnapshot` equity, `GetPnL` unrealized, and whether `emitRiskAlert` fires on a first-read-under-live-fault. Shipped WAIVED and covered by no partial-failure parity test.
- **Evidence**: feature 178 (archived) context.md Archive Synthesis (design open risk; ROUND 2/3).
- **Rule it implies**: when collapsing N calls into one, state the failure-mode divergence in aggregate terms and either test it or explicitly waive with the bounding rationale.

### 2026-09-16 — ui-resume-halted-account — assumption
- **Mistake**: The shared confirm-menu `RowActionsMenu` keeps its Radix dropdown mounted through the confirm flow (`onSelect` → `preventDefault`) and renders the confirm text in BOTH the AlertDialog and the row behind it — assuming a normal close / single match cost two GREEN-phase test fixes (an `Escape` reset before re-opening, and `alertdialog`-scoped assertions).
- **Evidence**: feature 179 (archived) context.md Archive Synthesis (execute Deviation Log).
- **Rule it implies**: when reusing `RowActionsMenu` with a `confirm:` action, expect the trigger to stay mounted and the confirm text to duplicate — scope assertions to the dialog and reset the menu between interactions.

### 2026-09-16 — ui-resume-halted-account — assumption
- **Mistake**: The product-spec cited `docs/context-constitution-findings.md` as the source recording the admin-vs-operator scope discrepancy; the file does not record it (caught only at recon). The discrepancy was real but undocumented.
- **Evidence**: feature 179 (archived) context.md Archive Synthesis; recon.md:64.
- **Rule it implies**: ground every "resolved Open Question" citation against the named file at recon before treating it as settled.

### 2026-09-16 — watchlist-readiness-precompute — assumption
- **Mistake**: design.md asserted `live_loop._drain_watchlist` returns `(strategy_id→symbols)` bindings suitable for the materializer, but that method collapses each binding to a bare symbol and discards `strategy_id`. The unverified claim about an existing method's return shape propagated from design into the spec and was caught only at /sdd-spec / execute (shipped code reused the servicer's own `_drain_watchlist_bindings` instead).
- **Evidence**: feature 180 (archived) context.md Archive Synthesis (D-1); `live_loop.py`.
- **Rule it implies**: a design/spec claim that an existing method "already returns X" must be grounded by reading that method's return path, not its name or call-site intent.

### 2026-09-16 — watchlist-readiness-list-ux — assumption
- **Mistake**: Swapping a component's backend data source (per-strategy `EvaluateReadiness` fan-out → single `GetWatchlistReadiness`) reddened 5 tests in a pre-existing *sibling* e2e spec (`watchlists.spec.ts`) that still asserted the old call, and silently lost the implicit "refetch-on-rebind" the removed `useQueries` got for free by keying on symbols.
- **Evidence**: feature 181 (archived) context.md Archive Synthesis; `e2e/insights/watchlists.spec.ts`.
- **Rule it implies**: when changing which backend RPC a component calls, grep all existing e2e specs (not just the feature's own) for the old RPC path, and verify the new query key preserves every refetch trigger the old one had.

### 2026-09-16 — readiness-materializer-config-keys — config
- **Mistake**: A shared config lookup (`SCALAR_BOUNDS_REGISTRY`) silently assumed a single `key`-column convention (namespace-stripped). A feature using the other valid convention (full-dotted, required by the reader) computes a double-prefixed lookup key (`analysis.analysis.readiness_materializer.*`), misses, and its bounds **silently do not fire** — no error, passes offline checks. Caught only by adversarial spec-time discovery, not by any gate.
- **Evidence**: feature 182 (archived) context.md Archive Synthesis; `lookupScalarBounds`.
- **Rule it implies**: any config-path-keyed registry must tolerate both the stripped and full-dotted `key`-column forms, or fail loudly when a registered key does not resolve. (Candidate CONFIG-* invariant.)

### 2026-09-16 — readiness-materializer-config-keys — migration
- **Mistake**: A config seed migration that stores a namespace-stripped `key` column creates a silent reader-orphan — the consuming service does an exact-string `values.get("<full.dotted.key>")`, so config-ui edits never reach it. The bug is invisible whenever the seeded value equals the code default (migration 019's decay key has shipped this way and is still unfixed).
- **Evidence**: feature 182 (archived) context.md Archive Synthesis; migration 019 vs 027.
- **Rule it implies**: the seeded `key` column MUST be the exact full-dotted string the consuming service reads; verify with a post-apply read-back against the reader's getter string, never just a row count. (Candidate CONFIG-* invariant.)

### 2026-09-16 — opportunity-compute-robustness — duplication
- **Mistake**: The "exempt the sentinel at every filter layer" rule (fails.md:1547) was known and cited in the spec, yet a **fourth** layer — the UI page's client-side min-conviction slider `useMemo`, which exempted only `muted` — was missed; a `conviction=0` `data_unavailable` row vanished when the user raised the slider, caught only at execute.
- **Evidence**: feature 185 (archived) context.md Archive Synthesis (Deviation Log).
- **Rule it implies**: when adding a filter-exempt sentinel, enumerate *client-side* filters too, not just the backend read-floor + mock + read. (Extends fails.md:1547.)

### 2026-09-16 — opportunity-compute-robustness — assumption
- **Mistake**: Tests drove production compute through an *incidental* path (the cold synchronous `ListOpportunities` read); making that path non-blocking (a sibling FR) silently emptied many unrelated `TestListOpportunitiesMaterialized` assertions, forcing a broad mid-execute test migration (a drain helper with a non-obvious budget of 20000 loop turns for a 240-candidate compute).
- **Evidence**: feature 185 (archived) context.md Archive Synthesis (Deviation Log).
- **Rule it implies**: don't couple behavioral tests to an incidental request path that a sibling FR is about to change; drive the unit under test directly.

### 2026-09-16 — agent-postgres-mcp — config
- **Mistake**: Python `configparser.ConfigParser` cannot parse a supervisord conf that uses `%(ENV_*)s` env-substitution — configparser's own interpolation engine raises `InterpolationMissingOptionError`; the conf-validation test had to switch to `RawConfigParser` to read the file verbatim. The surviving test shows `RawConfigParser` but not why, so a future edit reverting it silently re-triggers the error.
- **Evidence**: feature 169 (archived) context.md Archive Synthesis; `services/xstockstrat-agent/.../test_supervisord_conf.py`.
- **Rule it implies**: parse supervisord / `%(ENV_*)s` INI files with `RawConfigParser` only.

### 2026-09-16 — opportunities-server-side-filters — assumption
- **Mistake (SHIPPED, staging outage)**: A bound query parameter referenced in only ONE conditional `ORDER BY` branch (`$3` signal_rank_weight, used only by the sort=0 blended branch) shipped green through fake-pool unit tests + JS-mock e2e, then aborted asyncpg PREPARE with `IndeterminateDatatypeError` for every request selecting a branch that omits it — here 100% of UI Opportunities loads (CONVICTION/EXPIRY sorts), while the agent tool (always sort=0) masked it. This is the SHIPPED realization of the design-caught runtime-SQL gap logged at fails.md:2253.
- **Evidence**: feature 190 (archived) context.md Archive Synthesis; fix `AND $3::double precision IS NOT NULL` + regression guard `test_read_every_bound_param_is_referenced_in_every_sort_branch`.
- **Rule it implies**: any bound param whose referencing SQL is branch-conditional must be type-anchored unconditionally (e.g. `AND $n::type IS NOT NULL`), and a static test must assert every `$1..$N` appears in every branch's SQL text — the mandatory stopgap until the shared analysis real-DB fixture (fails.md:2253) exists.

### 2026-09-16 — fix-trading-config-key-mismatch — config
- **Mistake**: A config-contract mismatch (consumer reads full-dotted `platform.trading_state`; the trading watcher never even subscribed to the `platform` namespace, so every broadcast reached `subscribers=0`) fails SILENT-CLOSED and defaults every affected read — invisible until the ONE key whose code default diverges from its intended seed surfaces it (here code default `HALTED` vs seed `ACTIVE`; every other key's default happened to equal its seed). The fault sat latent across trading/portfolio/marketdata.
- **Evidence**: feature 192 (archived) context.md Archive Synthesis; trading `config_test.go` read-path gap (fake `WatchConfig` panicked, so no getter was ever exercised against a populated snapshot).
- **Rule it implies**: every config getter needs a read-path test resolving a realistically-keyed populated snapshot; a defaulted read must be observable, not silent. (Complements the migration-side trap at fails.md:2257 and the bare-vs-full key seam at fails.md:2005.)

### 2026-09-16 — fix-trading-config-key-mismatch — migration
- **Mistake**: A blanket key-heal `UPDATE` reactivates ALL previously-dormant seeds in the healed namespaces, not just the intended one — production `trading.risk.bracket_orders_enabled` (false→true, reversing feature-030's deliberate "false pending 103"), `approval.require_above_qty` (500→100), `require_above_notional` (50000→10000), `max_position_pct` (0.05→0.02) all went live alongside the target. Worse, the UP-side blast radius on `portfolio.*`/`marketdata.*` dormant seeds shipped UNVERIFIED because the per-row audit was blocked (postgres-mcp co-process unavailable) — the activated-row set was never enumerated, only smoke-tested post-deploy (feature-172 drawdown + feature-110 sizing were among the silently-restored consumers, with no code change in those services).
- **Evidence**: feature 192 (archived) context.md Archive Synthesis; config migration 029.
- **Rule it implies**: a storage-healing migration must enumerate every row whose *behavior* it changes (not just the rows it targets) and get operator sign-off; when a per-row audit is unavailable the DOWN must be forward-only (a symmetric strip over-reverts pre-existing already-dotted rows).

### 2026-09-16 — fix-trading-config-key-mismatch — duplication
- **Mistake**: The Go config watcher (`internal/config/config.go`) is copy-pasted across trading/portfolio/marketdata with no shared module, so one latent silent-default fault lived in all three; it was fixed only in trading (portfolio/marketdata were healed by migration 029 alone, no code change, because they read no `platform.*` key). The copy-paste watcher is the recurrence vector for this whole bug class.
- **Evidence**: feature 192 (archived) context.md Archive Synthesis; recon.md:147-149.
- **Rule it implies**: duplicated infra (the watcher) is a bug-multiplier — weigh extraction into a shared module when a fix would otherwise be applied N× (C-18/YAGNI tension acknowledged, not auto-binding).

### 2026-09-16 — fix-trading-config-key-mismatch — scope-creep
- **Mistake**: The spec under-scoped the writer-rename's own regression test — `trading_reconciliation_test.go` asserted the bare writer key and was not in any step's Files list, so the rename broke it (`platform.platform.trading_state`) and it was patched as an unplanned Step 3 deviation.
- **Evidence**: feature 192 (archived) context.md Archive Synthesis; implementation-spec.md deviation log.
- **Rule it implies**: a key/literal-rename step must enumerate the tests that assert the old literal among its Files.

### 2026-09-24 — order-time-in-force-enum — tooling-parity
- **Mistake**: When the Docker codegen image can't build (Docker Hub 429 on the base image) and the host-native codegen fallback is used, the host `protoc-gen-go`/gofmt renders multi-line comment continuation-line indentation as **tabs** where the committed CI stubs use **spaces**, producing a spurious non-target-service diff (`analysis.pb.go`) on every `buf-gen.sh` run — even though `protoc-gen-go` is pinned to the same version CI uses. The intended-service stubs (`trading/v1`) were clean, so the fix was to revert the drift, not chase the whitespace.
- **Evidence**: feature 202 implementation-spec.md Deviation Log (Step 2); `git diff packages/proto/gen/go/analysis/v1/analysis.pb.go` showed 14 tab↔space comment lines with `analysis.proto` unchanged.
- **Rule it implies**: on the host-native codegen path, scope the commit to the target service's `gen/` subtree (`git checkout -- <other-service gen>`; confirm `git diff --stat` is limited to the intended service, mirroring CI's stale-stub check) rather than committing a whole-tree regen; also runs for 203/204/205 codegen. `golangci-lint` must be built with a Go ≥ the repo's go.mod target (`GOTOOLCHAIN=go1.27.0`), else it refuses to lint.

### 2026-09-27 — remove-agent-postgres-mcp — scope-creep
- **Mistake**: Allocated a new feature number (`211-remove-agent-postgres-mcp`) from `max(NNN)` computed over the **local working tree only** (a branch restarted from an older `main-dev`). While its docs PR was in flight, sibling sessions merged `211-edgar-fundamentals-enrichment` to `main-dev`/`main`, taking 211 — a directory-number collision that forced a renumber to 214 and a sweep of every 211-referencing cross-link (feature 208 dep, demoted 212's successor pointer, 207/209/210 provenance). Same class as the historical `020`/`052` duplicates the numbering rule warns about, but triggered by cross-**branch** in-flight features, not just gaps.
- **Evidence**: `docs/roadmap/features/214-remove-agent-postgres-mcp/context.md` (2026-09-27 renumber note); `docs/roadmap/features/212-sysadmin-db-write-role/feature.md` (2026-09-27 pointer-correction row); PR #1185 merged only its first commit, stranding the 211 commit.
- **Rule it implies**: compute the next `NNN` as `max` across **all origin branches** (`git for-each-ref` + `ls-tree` per ref), not just the local tree, and re-verify it at execute-start against a fresh fetch — an in-flight sibling on another branch can claim a number before your PR merges. Candidate to fold into `docs/runbooks/feature-workflow.md` § Feature Numbering (the race note there currently covers only concurrent `/sdd-story` runs, not already-merged siblings on other branches).

### 2026-09-28 — remove-agent-postgres-mcp — assumption
- **Mistake**: A removal feature's dep cleanup classified `httpx2` as a **sole-use orphan** of the deleted `app/postgres_mcp_client.py` (design-adversary's claim, folded into recon + the ledger) and predicted it would uninstall and make `test_httpx2_importable` fail at collection. At execute-time `uv tree --invert` showed `httpx2 → mcp → xstockstrat-agent`: `httpx2` is a **transitive dependency of the `mcp` SDK**, so it stayed installed and in `uv.lock`, and the smoke test kept passing. Removing the *redundant direct declaration* from `pyproject.toml` was still correct (no agent code imports it directly), but the "orphan that uninstalls" rationale — and the delete-because-it-fails plan for its test — were wrong. A grep of direct imports is **not** proof a dep will be removed.
- **Evidence**: `services/xstockstrat-agent/uv.lock` (`httpx2` retained, required by `mcp`); `uv tree --invert --package httpx2`; `docs/roadmap/features/214-remove-agent-postgres-mcp/implementation-spec.md` § Deviation Log DEV-1.
- **Rule it implies**: Before classifying a dependency as a removable orphan, run the package manager's **reverse-dependency query** (`uv tree --invert` / `uv pip show <dep>` Required-by / `pnpm why`), not just a source-import grep. A dep with another consumer (esp. a transitive one via a core SDK) will **not** uninstall when you drop its direct declaration — so its `test_<dep>_importable` smoke test will keep passing and must be removed on the "we no longer own this declaration" rationale, not "it fails at collection." Removing a redundant *direct* declaration of a still-transitively-required dep is safe and good hygiene; predicting its uninstall is the error.

### 2026-09-28 — indicators-sandbox-os-isolation — test-infra (subprocess sys.executable)
- **Mistake**: `uv run pytest` resolved a **global uv-tool** pytest (python3.11) instead of the service
  venv, so a sandbox test whose child subprocess uses `sys.executable` ran under an interpreter lacking
  numpy/pyseccomp → every subprocess-spawning test failed with `ModuleNotFoundError` (a false red that
  looks like a code bug).
- **Evidence**: `services/xstockstrat-indicators/tests/test_sandbox_isolation.py`; fix = `uv sync
  --extra dev` then `uv run --extra dev pytest` (or `.venv/bin/python -m pytest`).
- **Rule it implies**: for any test that spawns `sys.executable` (sandbox/subprocess tests), run the
  suite through the **service venv** interpreter, never a global tool pytest — the child inherits the
  parent's interpreter and its site-packages.

### 2026-10-01 — inter-service-mtls — assumption
- **Mistake**: A design round assumed inter-service clients dial the bare service name (`xstockstrat-<svc>:<port>`), so a TLS leaf with `SAN=xstockstrat-<svc>` would verify natively with no authority override. In DigitalOcean App Platform the deploy specs actually dial `${xstockstrat-<svc>.PRIVATE_DOMAIN}:<port>` (`.do/app.yaml:56-67`, `.do/app.dev.yaml:56-67`) — a DO-generated FQDN ≠ the SAN. Native SAN/hostname matching would therefore fail fail-closed on every non-Go dial in DO on mTLS cutover (a platform-wide outage), while compose (bare name) and in-process tests (loopback) would pass — hiding the bug until deploy.
- **Evidence**: feature 210 design.md §Chosen Approach (uniform authority pinning), context.md 2026-10-01 R4 catch; `.do/app.yaml:56-67`; `.do/app.dev.yaml:56-67`.
- **Rule it implies**: For any inter-service TLS/mTLS identity check, pin the client's verification identity (Go `tls.Config.ServerName`, Python/Node `grpc.ssl_target_name_override`, connect-node authority) to the **canonical service name**, never rely on dial-host==SAN — the dial host differs by environment (compose bare name vs DO `PRIVATE_DOMAIN` FQDN). And the handshake negative-test matrix must assert a valid-CA/**wrong-SAN** cert is rejected, not only a wrong-CA cert — that is the only test that proves the SAN is actually checked and would catch this class in-process.

### 2026-10-02 — config-ui-usability — assumption
- **Mistake**: An inline DataTable editor defined its `columns` (with `cell` render functions) inside a
  `useMemo` whose deps included the edit state and an unstable `handleSave`. TanStack `flexRender`
  renders a function cell as a React component, so every keystroke produced a new component *type*:
  the `<Input>`s remounted, and `autoFocus` dragged focus back to the value field while the operator
  typed the reason. Existing e2e used `.fill()`, which writes in one shot and never exposed it.
- **Evidence**: `docs/roadmap/features/219-config-ui-usability/design.md` § Chosen Approach 4;
  `services/xstockstrat-ui/src/app/config-ui/[namespace]/NamespaceEditor.tsx` (pre-218 `columns` deps).
- **Rule it implies**: Editable DataTable cells must have a stable identity — declare columns and cell
  components at module scope and pass edit state through context. Test typing with
  `pressSequentially` plus a DOM-node probe, not `.fill()` plus `toBeFocused` (autoFocus re-steals
  focus on remount, so a focus check alone passes vacuously).

### 2026-10-05 — 2026-08-07-config-ui-value-not-updating-defect — assumption
- **Mistake**: The shared `setConfigPayload()` e2e fixture built its raw-`fetch()` JSON request body
  with protobuf-es's in-memory oneof shape (`{ case, value }`) instead of the Connect JSON wire shape
  (`{ stringVal: '...' }`). The server decoded an empty oneof and still answered 200, so every BFF write
  smoke test using it wrote nothing yet passed — a silent *request-side* vacuous green, unlike the loud
  response-side shape failures at fails.md:1317/1960. Test-only: the real UI encodes via the
  `configClient` SDK, so production was unaffected. Found while writing a read-back regression test.
- **Evidence**: commit `7b774471` (#901), `services/xstockstrat-ui/e2e/config-ui/api-smoke.spec.ts`;
  report pruned 2026-10-05 (`git show 2ce8de0a:docs/reports/2026-08-07-config-ui-value-not-updating-defect.md`).
  Related (casing, not oneof shape): insights.md:1090.
- **Rule it implies**: A write test must prove the write with a read-back, never status alone; build
  request bodies with the real client/SDK, or in Connect JSON wire shape — never the protobuf-es
  in-memory oneof shape. Reinforces C-08/P-06.

### 2026-10-05 — 2026-08-11-ui-middleware-self-refresh-tls-defect — assumption
- **Mistake**: Middleware refreshed tokens with `fetch(new URL('/api/auth/refresh', req.url))` — a
  server-side call to the app's own public `https://…ondigitalocean.app` origin. Per the report's stated
  root cause (not independently re-verified), DO App Platform can route a container's call to its own
  public origin over the internal plain-HTTP network instead of the TLS edge, so the ClientHello hits a
  non-TLS responder → `ERR_SSL_WRONG_VERSION_NUMBER`. Near-expiry refreshes failed intermittently while
  app health stayed HEALTHY, visible only in RUN logs. Feature 128 removed this self-fetch, but the hazard
  covers any route handler/server component/middleware building a URL to itself from `req.url`.
- **Evidence**: commit `33e3799e` (#925) loopback fix; insights.md:2798-2799 (feature 128 removal);
  `docs/patterns/frontend-auth.md` (no self-fetch); report pruned 2026-10-05
  (`git show 2ce8de0a:docs/reports/2026-08-11-ui-middleware-self-refresh-tls-defect.md`).
- **Rule it implies**: Server-side code must never fetch its own public origin — call the logic
  in-process, or loopback `http://127.0.0.1:<PORT>` if a hop is unavoidable. Candidate PLAT-*/UI-*
  invariant for /context-constitution.

### 2026-10-05 — 2026-08-08-screener-fundamental-criteria-silently-inert — assumption
- **Mistake**: Feature 060 FR-5 "graceful degradation" skipped fundamental criteria when fundamentals
  were unavailable; nothing specified the result for a skipped gate, so `passed` kept its default `True`
  and status stayed OK — candidates "passed" hard filters never evaluated. The skip was spec-mandated
  and the existing analysis tests asserted the resulting OK/passed=true, so review and CI were green on
  the bug. Distinct from fails.md:1815 (the neutral `0.5` *score* fallback, fixed by feature 144, #976).
- **Evidence**: commit `bef4258f` (#902) — `services/xstockstrat-analysis/app/services/screener.py`
  fails closed to `SCREEN_RESULT_STATUS_INSUFFICIENT_DATA`, assertions replaced in `tests/test_screener.py`
  (a single symbol missing from an otherwise-fetched batch keeps OK but fails the filter, since it is no
  batch outage); `docs/roadmap/features/060-screener-engine/context.md:19` (FR-5 skip-on-`RpcError`);
  report pruned 2026-10-05 (`git show 2ce8de0a:docs/reports/2026-08-08-screener-fundamental-criteria-silently-inert.md`).
  See also fails.md:132 (a graceful skip must never be silent).
- **Rule it implies**: A degradation requirement that drops work must specify — and surface — the
  output for the skipped work; an unevaluated gate fails closed, never defaults to passed. Before
  accepting a spec'd degradation as correct, read what its tests assert. Reinforces C-08/P-03.

### 2026-10-05 — 2026-08-16-fundamentals-null-treated-as-zero-defect — assumption
- **Mistake**: The 2026-08-08 fail-closed screener fix (`bef4258f`) covered the absence it could see —
  a whole batch unavailable, a whole symbol missing — but not a present symbol with one null field.
  Four upstream layers (Go JSON decode, the repo's `deref`, proto assembly, the Python read) had
  already coerced that null to `0.0`, so the correct guard never fired and a zero-debt-looking value
  passed `lte` filters. A narrower sibling surfaced 8 days later; no field-absent fixture existed
  (the regression test was added with the fix), because the wire could not tell absent from `0.0`.
- **Evidence**: commit `d53753fb` (#971) — `missing_metrics` on `packages/proto/marketdata/v1/marketdata.proto`,
  `test_fundamental_hard_filter_missing_field_fails_closed_not_lte_zero` in
  `services/xstockstrat-analysis/tests/test_screener.py`; MARKETDATA-11; report pruned 2026-10-05
  (`git show 2ce8de0a:docs/reports/2026-08-16-fundamentals-null-treated-as-zero-defect.md`).
  Neighbours: fails.md:2451 (unevaluated gate defaults to passed), insights.md:134 (presence per layer).
- **Rule it implies**: Before closing a "missing data passes as real" bug, enumerate every absence
  granularity (batch / row / field), trace each back to the provider boundary, and add a fixture per
  level — a fail-closed guard is only as good as the upstream layers that preserve absence.

### 2026-10-05 — 2026-09-03-agent-duplicate-user-id-header-defect — header
- **Mistake**: PR #994 (feature 147) made the bound-caller middleware put `x-user-id` into
  `_metadata()` itself. Two call sites still using the older splat idiom
  `[*_metadata(), ("x-user-id", user_id)]` (`ensure_signal_watchlist`, `add_watchlist_symbol`) survived
  #994 unconverted and sent the header twice. The ledger still recommends that idiom as a reuse
  pattern at insights.md:1831 (2026-08-19, predates #994) — this entry supersedes it: use the
  de-duplicating `_metadata(("x-user-id", user_id))` form (AGENT-4). Note the dedup form lets the
  bound context win; a diverging explicit `x-user-id` is silently dropped, not honoured.
- **Evidence**: commit `3d90137` (#1082); `services/xstockstrat-agent/docs/context-constitution.md`
  AGENT-4 and findings (resolved entry); `services/xstockstrat-agent/tests/test_watchlist_client.py`
  (regression binds a caller and counts occurrences; older tests only check membership); report
  pruned 2026-10-05 (`git show 2ce8de0a:docs/reports/2026-09-03-agent-duplicate-user-id-header-defect.md`).
- **Rule it implies**: When a helper starts emitting a header itself, grep for and convert every call
  site that still appends it by hand, and append a ledger entry superseding any entry that recommends
  the old idiom. Header tests run under a bound caller context and assert the header *count*, not
  membership.

### 2026-10-05 — 2026-08-27-insights-signal-ticket-offline-account-flake-defect — assumption
- **Mistake**: An intermittent insights e2e failure cleared on a CI re-run, yet was a real product
  bug: an `OrderForm` mount lacked `allowOfflineRecord={false}`, and `AccountContext`'s auto-select
  of an offline account made the wrong ticket render on some runs. Earlier intermittent failures
  were waved off as flake (119 context.md:20 "attributed as untouched"; 124 feature.md:21
  "self-recovering flake"); 083 and 135 did check the baseline, but a failure that also occurs on
  the baseline only proves it is not a *regression*, not that it is not a product bug.
- **Evidence**: `docs/roadmap/features/162-fix-insights-offline-ticket/context.md:9-11,23-24` (root
  cause); fix `57e40a3` (#1047); the prebuilt harness reproduced it deterministically while CI was
  intermittent (fails.md:1806); report pruned 2026-10-05
  (`git show 2ce8de0a:docs/reports/2026-08-27-insights-signal-ticket-offline-account-flake-defect.md`).
- **Rule it implies**: Classify an intermittent e2e failure before dismissing or narrowing it: the
  same content rendered twice (desktop+mobile copy) is a locator fix (`.filter({ visible: true })`);
  wrong or missing content is a product bug — file it and reproduce on the prebuilt harness
  (`--workers=1 --retries=0`). A green re-run never closes it.

### 2026-10-05 — 2026-09-15-trading-config-namespace-key-mismatch-defect — config
- **Mistake**: The class "the key string a lookup uses ≠ the stored `key` column, in either
  direction → the lookup silently falls back to its code default" recurred at least four times in
  ~3 weeks across languages: config's Node registry indexed by the bare column (feature 161,
  fails.md:2005), ingest's Python getters reading bare keys against full-dotted storage (2026-09-03
  mcp_client report), trading/portfolio/marketdata Go watchers reading full-dotted keys against bare
  storage (feature 192), and the config bounds registry / analysis seed (feature 182, fails.md:2328).
  Every fix stayed local; entries flagged "Candidate CONFIG-* invariant" (fails.md:2331, :2336) were
  never promoted, a shared Go watcher was rejected as YAGNI (192 context.md:19), and CONFIG-9 still
  reads "no fixed convention". Defects surface only where a default differs from its seed.
- **Evidence**: fails.md:2005, :2328-2336, :2358-2371; `docs/roadmap/features/192-fix-trading-config-key-mismatch/context.md:11,19,24`;
  `services/xstockstrat-config/docs/context-constitution.md` CONFIG-9; reports pruned 2026-10-05
  (`git show 2ce8de0a:docs/reports/2026-09-15-trading-config-namespace-key-mismatch-defect.md`,
  `git show 2ce8de0a:docs/reports/2026-09-03-mcp-client-config-keys-unprefixed-defect.md`).
- **Rule it implies**: Once a silent-default class recurs across languages, a per-feature fix plus
  prose is not enough — promote it to a binding rule with a mechanical guard: config readers fail
  loudly (log + metric) when a registered key does not resolve, and/or CI checks every seeded
  `(namespace, key)` against a consumer lookup. Proposed CONFIG-* / Constitution candidate.

### 2026-10-05 — 2026-09-25-reconciliation-false-halt-defect — assumption
- **Mistake**: The reconciliation auto-halt has repeatedly false-fired because a comparator lacked a
  source of truth for platform-originated state. After an earlier production false halt, the order
  side was hardened to ground against `trading.orders` (`KnownBrokerOrderIDs`); nobody audited the
  sibling position comparator ("the unhardened twin", 206 recon.md:53), which kept trusting the
  lagging `portfolio.ListPositions` projection → this SEV-2 false halt (feature 206). The known-ID
  set still covers only `trading.orders`, so broker IDs later stored elsewhere (feature 189 bracket
  leg IDs in `trading.order_brackets`) reopened the class as the open SEV-1
  `docs/reports/2026-10-03-alpaca-bracket-legs-false-halt-defect.md` (also debt-radar NC-3).
- **Evidence**: `services/xstockstrat-trading/CLAUDE.md:212-221,232-244`;
  `docs/roadmap/features/206-fix-reconciliation-false-halt/context.md:21-23`; the 10-03 report;
  report pruned 2026-10-05 (`git show 2ce8de0a:docs/reports/2026-09-25-reconciliation-false-halt-defect.md`). A finding whose
  id is a symbol came from the position comparator; an order UUID from the order side.
- **Rule it implies**: When fixing a false positive in an automated safety gate, enumerate every
  comparator feeding the gate and every persisted home of platform-originated identity (tables,
  projections, broker-side shapes such as un-nested bracket legs); ground each or record why it is
  exempt. Any feature adding a table of broker order IDs must extend the reconciliation known-set.
  Candidate TRADING-* invariant for /context-constitution.

### 2026-10-05 — 2026-09-26-copilotrail-duplicate-listopportunities-rpc-defect — assumption
- **Mistake**: Feature 190 widened the shared `useOpportunities` React Query key to a 5-tuple ending
  in a defaulted `sort`. The Opportunities page passed `CONVICTION`; CopilotRail and three other
  callers relied on the `UNSPECIFIED` default, so the cache split and a second `ListOpportunities`
  RPC fired on every route — no type error, no UI symptom (only a now-stale "share the cache" comment).
  Feature 187's "no separate RPC" criterion had shipped with its test step still pending, so the
  promise was untested when 190 broke it; the 187 QA back-fill found it (2026-09-26).
- **Evidence**: `docs/roadmap/features/187-opportunities-pagination-drain/context.md:51,70-74,97-102`;
  `docs/roadmap/features/213-fix-copilotrail-duplicate-rpc/context.md:19-23,37-38,81,109`; fix
  `5fd9faf8`; report pruned 2026-10-05 (`git show 2ce8de0a:docs/reports/2026-09-26-copilotrail-duplicate-listopportunities-rpc-defect.md`).
  Related, not a dup: fails.md:2326.
- **Rule it implies**: Adding a defaulted parameter to a shared hook's queryKey → grep every caller;
  default-reliant callers must land on the explicit caller's key (fix the default at the hook, one
  source) — and confirm each tolerates the new default's semantics (190 kept `UNSPECIFIED` a
  distinct sort, 190 context.md:11). A "shares the cache / no extra RPC" criterion is unmet until an
  RPC-count e2e assertion exists.

### 2026-10-05 — 2026-09-18-opportunity-queue-ignores-fundamentals-universe-defect — duplication
- **Mistake**: Feature 168's contract — the blend runs on the fundamentals universe "and nowhere
  else" — was enforced in one of three consumers of `resolve_universe` (the live loop); the
  opportunity queue and boot `entry_backfill` took the unrestricted path (fixed by feature 193).
  Beyond the generic "fix at the shared layer" (fails.md:1885, :2284): (a) every 168 acceptance
  scenario was loop-only, so no test covered the other consumers; (b) `signal_eligible: true` was
  inert on the tested loop path but decisive on the untested queue, widening the leak; (c) the
  ledgered 168 design insight (insights.md:3147, "conditional branch inside the shared `_run_cycle`
  loop") recommended the placement that caused it — superseded here (its Evidence names
  `servicer.py`; `_run_cycle` is in `app/engine/live_loop.py`); (d) feature 186 changed the same
  contract (write guards) and also skipped the read-side sweep.
- **Evidence**: `docs/roadmap/features/168-fundamentals-blend-universe/acceptance.feature` (loop-only
  scenarios); `docs/roadmap/features/193-fix-blend-queue-fundamentals-universe/context.md:10-25`;
  report pruned 2026-10-05 (`git show 2ce8de0a:docs/reports/2026-09-18-opportunity-queue-ignores-fundamentals-universe-defect.md`).
- **Rule it implies**: A restriction of the form "X applies only to set S" lives in the shared
  resolver every consumer calls, and needs a negative acceptance scenario for each consumer that
  enumerates the set — not just the one the feature was built around.

### 2026-10-05 — 2026-09-18-opportunity-queue-ignores-fundamentals-universe-defect — assumption
- **Mistake**: The 193 "hoist" chose option A because "a future caller #4 cannot miss it", but it
  shipped opt-in: `resolve_universe(..., blend_id: str = "", fundamentals_universe=None)` restricts
  only when a caller passes both kwargs, and the blend-active gating is re-derived in each caller
  (`live_loop.py`, `entry_backfill.py`, `handlers/servicer.py`). A fourth caller that omits the
  kwargs silently gets the unrestricted path. Compounding: `signal_eligible` is inert for the blend
  only via the identity check `strategy_id == blend_id` while the flag stays true on the row, so
  re-pointing `analysis.engine.fundamentals_blend_strategy_id` silently returns the old blend to the
  cross-user, unfiltered signal pool (no record of clearing the flag or accepting the risk). And the
  queue now resolves the fundamentals universe uncached per compute — the per-request resolution
  168 rejected as a pacing (F-06) violation (insights.md:3147) — with no recorded decision.
- **Evidence**: `services/xstockstrat-analysis/app/engine/live_loop.py:97-98,116-125`;
  `app/engine/entry_backfill.py:86-114`; `app/handlers/servicer.py` (~4342-4357);
  `docs/roadmap/features/193-fix-blend-queue-fundamentals-universe/context.md:16-19`; report pruned
  2026-10-05 (`git show 2ce8de0a:docs/reports/2026-09-18-opportunity-queue-ignores-fundamentals-universe-defect.md`).
  Refines insights.md:3307 (gate on identity, not flags) and insights.md:1966 (fix once at the
  shared fragment).
- **Rule it implies**: A restriction hoisted into a shared resolver must be structural (required
  args, or resolved inside the resolver), not opt-in kwargs with an empty default. When an identity
  check neutralises a flag, also clear the flag in data or record the accepted risk.

### 2026-10-05 — 2026-10-02-alpaca-cancel-422-defect — assumption
- **Mistake**: Trading wrote a terminal local order status from a broker reply that did not confirm
  it. The Alpaca adapter treated `422` on `DELETE /v2/orders/{id}` ("already filled/canceled") as
  success, and `CancelOrder` then recorded `CANCELED` unconditionally. Terminal orders drop out of
  `pollFills`, so the wrong status could never self-heal: the fill was lost, portfolio never booked
  it, and reconciliation later saw an unexplained position. Same class as `done_for_day` → CANCELED
  (trading CLAUDE.md § Order Status Reconciliation) and related to fails.md:1674 (feature 159 flagged
  the unconditional CANCELED write in `CancelOrder`; the shipped 159 guard was the offline-type check).
- **Evidence**: `docs/repo-surveyor/debt-radar-findings.md:42-51,416` (D-03); `services/xstockstrat-trading/CLAUDE.md:27`
  (shipped re-read behaviour); `internal/service/trading_cancel_not_cancelable_test.go`; fix
  `cc3a20c` (#1213); report pruned 2026-10-05 (`git show 2ce8de0a:docs/reports/2026-10-02-alpaca-cancel-422-defect.md`).
- **Rule it implies**: Never persist a terminal order status unless the broker confirmed that exact
  state — a terminal write switches off every self-healing poller, so a wrong one is permanent. On a
  reply that covers several outcomes, re-read broker truth and adopt it through the same path
  `pollFills` uses. Proposed (beyond the report): treat transient/unknown replies the same way and
  audit adapters that map a non-2xx to success. Candidate TRADING-* invariant via /context-constitution.

### 2026-10-05 — 2026-10-02-flatten-rejection-skips-halt-defect — assumption
- **Mistake**: `flattenAndHalt`'s retry loop went through the idempotent order-intent seam and judged
  success by `err == nil`. With the dedup key stable across retries, the seam replays a stored
  terminal failure as `(&stored, nil)` (`order_intent.go:79-80` maps `IntentStateRejected` to
  `intentActionReturnStored`), so a broker REJECTED on one attempt read as "flattened" on the next
  and the protective halt was skipped. Stable keys (fails.md:2119) and replaying the stored outcome
  are each correct; together they turn a stored failure into success for a no-error caller.
- **Evidence**: `docs/repo-surveyor/debt-radar-findings.md:251-257,414` (D-01; :257 notes no metric
  told "flattened" from "stored rejection"); `services/xstockstrat-trading/CLAUDE.md:25`;
  `internal/service/trading.go` re-mint comment; `trading_flatten_rejection_test.go`; fix `cc3a20c`
  (#1213); report pruned 2026-10-05 (`git show 2ce8de0a:docs/reports/2026-10-02-flatten-rejection-skips-halt-defect.md`).
- **Rule it implies**: A caller retrying through an idempotent/dedup seam must check the returned
  status, not just the error. Keep the key after transient or unknown outcomes; mint a new one only
  after a definitive terminal failure; exhausted retries always halt. Candidate TRADING-* companion to
  TRADING-6 via /context-constitution.

### 2026-10-05 — 2026-10-02-opportunity-actions-unimplemented-defect — assumption
- **Mistake**: `opportunities.spec.ts` mocked `SetOpportunityAction` with a browser-level `page.route`,
  which answers before the request reaches the BFF router. The BFF never registered a `forward()`
  for it, yet the e2e suite stayed green while Snooze/Dismiss returned Unimplemented (501) in
  production (SEV-2). The per-page `page.route` isolation recommended at insights.md:1159 is the same
  mechanism; neither it nor fails.md:1279 says a browser-layer mock removes the BFF from the test path.
- **Evidence**: `services/xstockstrat-ui/e2e/insights/opportunities.spec.ts` (the mock);
  `docs/repo-surveyor/feature-gap-findings.md:28,38`; fix `cc3a20c` (#1213) added a router-traversing
  case to `e2e/insights/api-smoke.spec.ts`; report pruned 2026-10-05
  (`git show 2ce8de0a:docs/reports/2026-10-02-opportunity-actions-unimplemented-defect.md`). Related: insights.md:2171 (a new RPC
  needs a BFF `forward()`; a 501 means it is missing).
- **Rule it implies**: Every RPC the browser calls through a BFF needs at least one test that goes
  through the real BFF router (the api-smoke request path, or a gRPC-layer mock below it). A
  `page.route` of that RPC tests the component only and is no evidence the route exists. Same
  vacuous-green family as fails.md:800 and fails.md:2422.

### 2026-10-06 — private-by-default-templates — header
- **Mistake**: The design debate threaded owner headers through a hand-made list of analysis→ingest call sites, and every round found sites the previous one had missed. Round 3 missed `entry_backfill.py:96`, round 4 missed `servicer.py:3458`, and round 5 found that the eight analysis→indicators sites had never been listed. The proposed CI guard (an AST check that each call "passes `metadata=`") would also have accepted `metadata=()`, which is exactly the headerless bug at `main.py:148`.
- **Evidence**: `docs/roadmap/features/224-private-by-default-templates/context.md` (round 3–5 syntheses); `design.md` §3.
- **Rule it implies**: When identity is threaded through outbound calls, enforce it with a runtime client-interceptor test that requires a non-empty `x-user-id` on every stub of every target service. Do not treat a grep list or an AST "argument present" check as proof that the call carries the header.

### 2026-10-07 — 187-opportunities-pagination-drain — assumption
- **Mistake**: The design and `@AC-6` asserted that server-side symbol grouping means "no symbol is split across the page boundary", but pagination is a plain row-offset slice (`rows[offset : offset + page_size]`). Symbol groups are contiguous, not boundary-aligned; staging averaged ~2 rows per symbol (50 rows covered 27 symbols), so a straddle is likely, and the user's "50 symbols" steer shipped as 50 rows. The Step 2 test used `page_size=4` over 2-row groups, which aligns and so cannot detect a split; its docstring still claims "A page boundary never splits a symbol".
- **Evidence**: `services/xstockstrat-analysis/app/handlers/servicer.py:3873-3881`; `services/xstockstrat-analysis/app/repositories/opportunities.py:34-52`; `services/xstockstrat-analysis/tests/test_analysis_servicer.py:5679`; `git show 9a1d3bea:docs/roadmap/features/187-opportunities-pagination-drain/design.md` (rejected-alternatives § client-side grouping).
- **Rule it implies**: Contiguity within a sort is not group-aligned paging; if boundaries must respect groups, paginate on the group key, and test any "not split across the boundary" scenario with a non-aligned page size. `@AC-6` was withheld from promotion for this reason.

### 2026-10-07 — 188-sparkline-ohlc-replacement — assumption
- **Mistake**: A C-16 supersession (095 `@AC-3` 20-bar sparkline, `@AC-4` warm-up gap) was signed off at design, but the durable per-service suite was never edited or promoted at launch: `services/xstockstrat-ui/acceptance/opportunity-live-market-enrichment.feature:24-34` still asserts the removed behavior, there was no `@feature-188` tag anywhere, and 188's own `acceptance.feature` kept stale `useSparklines` / "20 daily bars" wording against the shipped `useOhlcBars` (`pageSize: 2`). The contradiction surfaced only at archive time, where the never-rewrite-a-promoted-scenario rule forced the new scenarios to be withheld.
- **Evidence**: `services/xstockstrat-ui/acceptance/opportunity-live-market-enrichment.feature:24-34`; `docs/roadmap/features/188-sparkline-ohlc-replacement/acceptance.feature:8,24`; `git show 9a1d3bea:docs/roadmap/features/188-sparkline-ohlc-replacement/design.md` § Business Rules Touched (CHANGE @AC-3/@AC-4).
- **Rule it implies**: A signed-off C-16 CHANGE must edit or retire the superseded scenarios in the durable suite in the same launch step, and refresh the feature's own acceptance wording. Propose a C-16 launch checklist item rather than a new ID.

### 2026-10-07 — 188-sparkline-ohlc-replacement — scope-creep
- **Mistake**: FR-6/AC-6 (mobile OHLC card) were added to the product-spec after recon and design. Recon said mobile needed no change, the 8-step implementation spec has no mobile step and no AC-6 coverage line, yet the mobile code shipped (#1136) with no deviation entry, breaking C-15 spec→step traceability.
- **Evidence**: `services/xstockstrat-ui/src/components/mobile/SectionRenderer.tsx:80`; `git show 9a1d3bea:docs/roadmap/features/188-sparkline-ohlc-replacement/recon.md:36` and `implementation-spec.md:23-29`.
- **Rule it implies**: A late-added FR requires re-running `/sdd-design` recon and `/sdd-spec` coverage before execute, and execute must log scope the spec lacked as a deviation.

### 2026-10-07 — 189-screener-preset-criteria — scope-creep
- **Mistake**: The implementation merged to `main-dev` (PR #1139) after design approval but without `/sdd-spec` or the execute loop; the spec and its review were written retroactively, red-before-green (P-06) was unachievable without reverting shipped code, and the Step 4 e2e back-fill passed vacuously against already-correct code (it pins the 5-row, threshold and eps assertions only because #1139's data happens to be right). The earlier design had marked the e2e "optional" and the pre-landed PR shipped none.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/189-screener-preset-criteria/context.md` (sdd-spec, sdd-review, sdd-execute sessions); `git show 9a1d3bea:docs/roadmap/features/189-screener-preset-criteria/implementation-spec.md` Deviation Log; `services/xstockstrat-ui/e2e/insights/screener.spec.ts:340-372`.
- **Rule it implies**: When code pre-lands, record a Deviation Log, flip only the pre-landed steps, and run RED→GREEN on the genuinely missing step; story + design-quick + ledger touch is the Mandatory Entry Point minimum and was met here.

### 2026-10-07 — 193-fix-blend-queue-fundamentals-universe — assumption
- **Mistake**: `services/xstockstrat-analysis/CLAUDE.md:371` documents that with the blend kill-switch off "the governed strategy then resolves its own universe like any other", but the live loop skips the blend entirely (`if not blend_active or not fundamentals_universe: continue`). Feature 168 shipped that doc/code gap; 193 found it only while hoisting the restriction into `resolve_universe`, chose parity with the loop's behavior, and left the contradiction open (consumers written from the doc would have behaved differently from the loop).
- **Evidence**: `services/xstockstrat-analysis/CLAUDE.md:371`; `services/xstockstrat-analysis/app/engine/live_loop.py:372-373`; `services/xstockstrat-analysis/app/engine/entry_backfill.py:92`.
- **Rule it implies**: When aligning consumers to one contract, verify the documented disabled/fallback path against the code first, and record and resolve the discrepancy explicitly rather than inheriting whichever one the code implements.

### 2026-10-07 — 198-historical-fundamentals-backtest — assumption
- **Mistake**: The design paired an insert-only idempotency guard (`ON CONFLICT DO NOTHING`, kept for `@AC-1`) with a one-shot price-join derivation at insert time, so ingestion order became load-bearing: a symbol backfilled before its bars existed got permanently nil price-derived metrics, and `overwrite=true` did not reach the fundamentals write. 198's tests covered no-duplicate (AC-1) but the price-join arithmetic (`market_cap = close × shares`, `pe = close / ttm_eps`), `CloseAt` nearest-before semantics and the missing-OHLCV fail-closed null were never tested (`fakeHistRepo.CloseAt` ignores the date); PIT-from-close was proven only at the analysis-layer filed_date-carry mapping. Fixed by feature 216 (fix pattern at insights.md:3392).
- **Evidence**: `services/xstockstrat-marketdata/internal/service/marketdata_service_test.go:1523-1525`; `services/xstockstrat-marketdata/internal/repository/marketdata_repo.go:610`; `git show 9a1d3bea:docs/roadmap/features/198-historical-fundamentals-backtest/context.md` (Step 5 tests, lines 232-237).
- **Rule it implies**: Any derived-at-write value whose input can arrive later needs a test that writes the row without the input, adds it, re-runs, and asserts recovery; an idempotency guard must document a recovery path for derived columns.

### 2026-10-07 — 199-opportunity-composite-score — assumption
- **Mistake**: The operator's pre-story fork "evidence set = all four" was accepted into the product-spec without checking whether those evidence types exist as distinct axes at the opportunity write path. Fundamentals re-enters as `ExternalSignal`s feeding `signal_axis` (a fundamentals term would double-count) and technical signal sits behind the screener/backtest-only `servicer.py:667` boundary (a new per-symbol RPC would break feature-191 latency). Recon caught it at Phase 0, but it cost an FR change with explicit sign-off, amended `@AC-4`/`@AC-6`, added `@AC-11`/`@AC-12` and a rewritten config-key list (five keys cut to three).
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/199-opportunity-composite-score/recon.md:78` and `design.md:17-25`; `services/xstockstrat-analysis/docs/context-constitution.md` (ANALYSIS-11).
- **Rule it implies**: `/sdd-story` or `/sdd-review` should check each input a story fixes against the producer's real call path (double-count via an existing generic channel; out-of-path boundary). A milder recurrence of fails.md:709 and fails.md:712-714.

### 2026-10-07 — 199-opportunity-composite-score — migration
- **Mistake**: Recon and design declared the `026`/`027`/`028` migration numbers cited in `CLAUDE.md` to be drift ("do not trust it") by comparing a service-local `migrations/` listing with docs. That was a false positive: they are `xstockstrat-config` seed migrations for `analysis.*` keys, a different numbering series from analysis's schema directory (tip 023, next-free 024). It propagated into recon and design before impl-spec review caught it.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/199-opportunity-composite-score/context.md` lines 130-136; `services/xstockstrat-config/migrations/`.
- **Rule it implies**: Before declaring a cited migration number "drift", grep the sibling services' `migrations/` dirs — config-service seeds for `analysis.*` keys use their own series. The inverse error is at fails.md:564 and fails.md:614.

### 2026-10-07 — 200-symbol-opportunity-ranking — config
- **Mistake**: After `git rebase --onto origin/main-dev` plus a PR base retarget, the new head had no `pull_request` CI run and the transient "blocked" status was misread as a failure. The force-push `synchronize` fired while the PR still pointed at the old base, the base-swap `edited` event does not trigger CI, the workflow has no `workflow_dispatch`, and "Update branch" is a no-op when the branch is ahead of main-dev. It was fixed only by pushing a real new commit.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/200-symbol-opportunity-ranking/context.md` (impl-spec review session, lines 348-349); `.github/workflows/ci.yml`.
- **Rule it implies**: After retargeting a rebased PR, push a real commit to get a `synchronize` on the new base; do not diagnose the missing check as a failure. Not a duplicate of the stacked-PR entries at fails.md:282-300.

### 2026-10-07 — 200-symbol-opportunity-ranking — scope-creep
- **Mistake**: A step's `**Files**` omitted the test doubles that must track a new column or enum value: `_FakeOppRepo.replace_symbols` never applied `composite_score` (latent since feature 199) and needed the two new heal methods before the heal-parity test could exercise the real fold, and `e2e/mock-backend.ts` needed a `sort===3` branch listed in neither step. Both surfaced only at execute time.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/200-symbol-opportunity-ranking/implementation-spec.md` Deviation Log (Steps 5, 11); `services/xstockstrat-ui/e2e/mock-backend.ts`.
- **Rule it implies**: When `/sdd-spec` adds a column or enum value, list the in-memory repo fakes and the e2e mock backend in the step's Files. Related: fails.md:399 and fails.md:428.

### 2026-10-07 — 200-symbol-opportunity-ranking — assumption
- **Mistake**: The spec (impl-spec.md:37, :330-331) promised a γ-clamp assertion ("PENNY never overtakes AAPL") and the `test_symbol_score.py` docstring says "the servicer-level test asserts that clamp", but no test touches `symbol_score_decay`; the only γ>1 test is the pure-fold "inversion-doc" test asserting 1.10 at γ=2. The clamp is also re-implemented separately in compute and heal outside the shared fold helper. Execute logged "Deviations: none". Even if tested, the clamp (ceiling 0.99) cannot protect `@AC-3` (see the insights entry on clamp arithmetic).
- **Evidence**: `services/xstockstrat-analysis/tests/test_symbol_score.py:9-11,45-51`; `services/xstockstrat-analysis/app/handlers/servicer.py:4315-4318,4386-4390`; `git show 9a1d3bea:docs/roadmap/features/200-symbol-opportunity-ranking/implementation-spec.md:37,330-331`.
- **Rule it implies**: A spec-promised test must exist or be logged as a deviation, and a docstring claiming a test asserts a property must be grep-verified; duplicated config reads across compute and heal need a parity test, not just a shared fold.

### 2026-10-07 — 2026-08-16-live-loop-stale-daily-ohlcv-defect — assumption
- **Mistake**: Two refresh mechanisms each assumed the other covered the "latest daily bar" case, and neither did. `GetBars`' live-Alpaca fallback fires only on an empty first page (cold cache, never stale), and the always-on poller refreshed a single configured timeframe (default `15m`), never `1d`; after a symbol's first `1d` fetch the live loop and screener technical criteria evaluated indicators on a frozen daily series with no error anywhere (SEV-2). Tests missed it because they covered only pure helpers — `repo` is a concrete `*repository.MarketDataRepo`, so the DB-touching `ingestRecentBars` loop had no unit test — and MARKETDATA-2 overstated the poller's coverage, describing design intent as behavior.
- **Evidence**: commit `d53753fb`; `services/xstockstrat-marketdata/internal/service/marketdata_service.go` (`GetBars` empty-first-page gate, `ingestRecentBars`); `services/xstockstrat-analysis/app/engine/live_loop.py` (`_eval_pair`); `services/xstockstrat-marketdata/docs/context-constitution.md` (MARKETDATA-2). Read-path sibling: fails.md:1441; seam lesson: insights.md:917.
- **Rule it implies**: For every continuously-running reader of a cached/ingested series, list each (consumer, series key) pair and name the one mechanism that keeps it fresh; a fallback gated on "cache empty" covers cold start, not staleness. When diagnosing "data never updates", check both the read path (fails.md:1441) and write/refresh coverage. Reinforces P-03.

### 2026-10-07 — fundamentals-formula-inputs — assumption
- **Mistake**: The design asserted "a partial input dict gives parity with the producer". The producer builds `input_data` from proto3 scalars unconditionally, so an absent metric is passed as `0.0` and `missing_metrics` is never consulted; the seeded formula scores a missing PE as a hard 0. `@AC-4`/`@AC-5` covered neither partial rows. Caught only in design round 4; the operator chose omit-absent, narrowing FR-5 parity to fully-populated rows.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/201-fundamentals-formula-inputs/context.md:206-211`; `services/xstockstrat-analysis/app/engine/fundsignal_loop.py:404-411`; `services/xstockstrat-indicators/app/formulas/fundamentals_value_quality.py:131`.
- **Rule it implies**: Before claiming I/O parity with an existing producer, read the producer's real construction path; a proto3 scalar's zero value masks absence, so "same keys" needs a partial-row test.

### 2026-10-07 — fundamentals-formula-inputs — migration
- **Mistake**: Recon and design said "no proto change / Migration: NONE" for a new formula-declared field that is read at eval time. Persistence needs the repo create/upsert/update/`_to_dict` changes, the Register/Update-mask handling, the `GetFormula` mapper and a migration; without them the routing map is silently empty and every fundamentals formula dies with `FormulaExecutionError`. Caught only in design round 4.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/201-fundamentals-formula-inputs/recon.md:103-106` and `context.md:28-29,216-219`.
- **Rule it implies**: A field that must be read back at eval time is a persistence feature; trace it write-to-read through every mapper before declaring "no migration" (C-01/C-07).

### 2026-10-07 — fundamentals-formula-inputs — assumption
- **Mistake**: A design-identified seam was implemented on only one of two loaders. The impl-spec described the backtest PIT loader `_load_fundamentals` as unchanged and tested only the evaluator and the live snapshot path; a formula-only strategy then got `None`, the formula saw all-`None` epochs, and the backtest ended `ENTRY_NEVER_TRUE` with 0 trades — a silent hold that looks like "correctly no signal". It was fixed after execute with no `context.md` entry (Steps 8/9 said "Deviations: none").
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/201-fundamentals-formula-inputs/design.md:94-99` vs `implementation-spec.md:463-468`; `services/xstockstrat-analysis/app/handlers/servicer.py:1571-1577`; `services/xstockstrat-analysis/tests/test_fundamentals_formula_servicer.py:223-262`.
- **Rule it implies**: When a design says "all N sites change", `/sdd-spec` must list each guard to edit, and a hold/degrade feature needs a positive end-to-end test per surface asserting a non-`None` result. Fixes made after execute must be logged. Related: fails.md:793-800.

### 2026-10-07 — fundamentals-formula-inputs — scope-creep
- **Mistake**: `/sdd-spec` for an additive field on a Register/Update request omitted the cross-service consumer guard: the agent's `manage_formula` builder-parity test failed CI on every run after Step 1, and the step's `**Files**` did not list `test_formula_builders.py`. Fixed with the guard's own `_*_INTENTIONALLY_UNSET` opt-out (feature 205 later removed it).
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/201-fundamentals-formula-inputs/context.md:559-575`; `services/xstockstrat-agent/tests/test_formula_builders.py:16-25`.
- **Rule it implies**: When a step adds a field to a proto request message, grep consumers for descriptor-parity guards and list them in `**Files**`. Adjacent to fails.md:2709-2712.

### 2026-10-07 — fundamentals-formula-inputs — assumption
- **Mistake**: Renumbering left inline "feature N" provenance (by runbook rule, on the premise that identity is slug-keyed), so two different features are both called "feature 200" in the same files: the analysis `CLAUDE.md` config rows for `symbol_score_decay`/`strategy_weight_floor` (symbol-opportunity-ranking) and the "Fundamentals-input formula operand (feature 200)" section (this feature, renumbered 200→201), plus `SKILL.md:106` (200) against `config-governance.md:158` (201). The label is mixed inside single files, so it cannot be decided per file.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/201-fundamentals-formula-inputs/context.md:542-556`; `services/xstockstrat-analysis/CLAUDE.md:275,351,362-363`; `services/xstockstrat-analysis/app/handlers/servicer.py` (~20 hits, 8 ranking and 12 fundamentals).
- **Rule it implies**: After a renumber, grep the touched `CLAUDE.md`s and docs for the old number and slug-key or update the references; a retained old number is safe only where no sibling holds that number.

### 2026-10-07 — fundamentals-formula-inputs — assumption
- **Mistake**: `@AC-5` ("a formula error gives a None hold; the evaluation does not abort") contradicts what shipped: a genuine formula failure raises `FormulaExecutionError` (the backtest skips that symbol with a diagnostic, the opportunities path propagates); only a missing fundamentals row holds `None`. `context.md` recorded `@AC-5` done with "Deviations: none". A promised extension of feature 152 `@AC-4` (a fundamentals-missing coverage case) was never implemented either and has no step. The false `@AC-5` text was withheld from promotion.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/201-fundamentals-formula-inputs/acceptance.feature:37-43`; `services/xstockstrat-analysis/app/services/evaluator.py:132-133,536`; `services/xstockstrat-analysis/tests/test_fundamentals_formula_operand.py:136-155`; `design.md:312` vs `implementation-spec.md:32-41`.
- **Rule it implies**: Before promotion, diff each AC `Then` against the shipped error path; a promised EXTEND needs a spec step. Second recurrence of fails.md:2714-2717.

### 2026-10-07 — order-time-in-force-enum — assumption
- **Mistake**: The design asserted "No agent tool places orders (confirmed)" and justified the offline validation carve-out as "UI always sends a concrete value". The agent's `record_offline_order` (`manage_offline_account`) calls `PlaceOrder` with no `time_in_force`, so it sends `UNSPECIFIED`; it works only because the offline return precedes `validateTIF`. The `OFFLINE` row of `allowedTIFs` is unreachable dead code, and an offline order recorded with `UNSPECIFIED` is stored as `day`.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/202-order-time-in-force-enum/design.md:130-131`; `services/xstockstrat-agent/app/client.py:2142-2150`; `services/xstockstrat-trading/internal/service/trading.go:451-453,472`; `services/xstockstrat-trading/internal/service/tif_validation.go:49-55`.
- **Rule it implies**: A "no other consumer" claim for an RPC needs a repo-wide grep of the generated stub symbol across all languages, including the agent and scripts; extend C-14's consumer survey.

### 2026-10-07 — order-time-in-force-enum — assumption
- **Mistake**: `ReplaceOrder` validates TIF after claiming the intent: `InsertIntent` at `trading.go:1392`, state PENDING at `:1426`, `validateTIF` at `:1436-1438` returning `InvalidArgument` with no `FinalizeIntent` or revert. An identical retry hashes the same and gets "still pending" `FailedPrecondition` until the staleness sweeper reclaims it. `PlaceOrder` validates before hashing. Tests exercised only the pure helpers, so the wiring and its position were never checked although AC-1..AC-3 were marked covered; the Replace dialog has no test either.
- **Evidence**: `services/xstockstrat-trading/internal/service/trading.go:472-478,1392,1426,1436-1438`; `services/xstockstrat-trading/internal/service/tif_validation_test.go:14-93`.
- **Rule it implies**: A validation added to a handler with an idempotency claim goes before the claim, with at least one handler-level test per RPC gate; a helper-only test does not cover an AC that names handler behavior.

### 2026-10-07 — order-time-in-force-enum — config
- **Mistake**: A `# TEMPORARY … remove in the integration PR` CI exclusion (`--exclude-path trading/v1/trading.proto`) was never removed: it silently disables `buf breaking` for all of `trading.proto`. `context.md` asserted the removal that did not happen and no spec step owned it.
- **Evidence**: `.github/workflows/ci.yml:123-126`; `git show 9a1d3bea:docs/roadmap/features/202-order-time-in-force-enum/context.md:217-220`.
- **Rule it implies**: A temporary CI-guard exclusion needs an explicit removal step in the integration-PR scope plus a post-launch grep check; archivers should re-grep `TEMPORARY` markers before closing a feature.

### 2026-10-07 — alert-read-unread-persistence — assumption
- **Mistake**: The design justified a guard by a constraint that does not exist: `WHERE EXISTS` was said to suppress "FK-violating phantom IDs", but the shipped table has no FK to `notify.alerts`. The per-row JOIN only prevents inert orphan rows; a malformed non-UUID id still throws at `$1::uuid[]`.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/203-alert-read-unread-persistence/design.md:36-39` vs `implementation-spec.md:167-168`; `services/xstockstrat-notify/migrations/003_alert_reads.up.sql`.
- **Rule it implies**: When a design justifies a guard by a DB constraint, cite the migration line that creates it (verify the constraint exists before citing it; F-04 corollary).

### 2026-10-07 — alert-read-unread-persistence — assumption
- **Mistake**: The bell badge was refactored from a stream-driven count to a server count fetched once on mount, with no refresh trigger. The Deviation Log said "updates land on the next refetch" but none exists, so marking read in the inbox or receiving a streamed alert leaves the badge stale; "Mark all read" is bounded to the loaded 50 rows; `hasHighSeverity` still comes from session-local streamed alerts, so after a reload an unread CRITICAL renders default-variant.
- **Evidence**: `services/xstockstrat-ui/src/components/trader/AlertStream.tsx:18-31,52`; `services/xstockstrat-ui/src/app/accounts/notifications/AlertInbox.tsx:28,55`; `git show 9a1d3bea:docs/roadmap/features/203-alert-read-unread-persistence/implementation-spec.md:594-595`.
- **Rule it implies**: When replacing a client-derived live count with a server count, specify and test the invalidation trigger (stream event, post-mutation or interval); do not accept "next refetch" unnamed.

### 2026-10-07 — alert-read-unread-persistence — assumption
- **Mistake**: An "intentional security tightening" in design was only partly realised: `ListAlerts` falls back to the body `userId` and then to null, and a null identity matches every row (`$1::text IS NULL OR …`) with `unread_count` equal to the total alert count. The tightening holds only because the BFF injects `x-user-id`; direct gRPC callers with no header are unscoped. `markAlertRead` has no `target_user_id` ownership check either (inert, but it lets a caller probe whether an alert id exists). Neither deviation was logged.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/203-alert-read-unread-persistence/design.md:48-52`; `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts:164-186,192,202,210`; `services/xstockstrat-ui/src/lib/bffShared.ts:38-40,72`.
- **Rule it implies**: A handler that claims header-only identity (C-03) must reject a missing identity (code 3) instead of falling back to the body or running unscoped. Cross-reference insights.md:1826.

### 2026-10-07 — backfilled-data-queryable — assumption
- **Mistake**: A tool docstring and ACs asserted "omit start returns the newest page and `page_token` walks older pages", but `GetBars`' implicit-window path (`QueryRecentBars`) returns no token; a token with no start goes to ascending `QueryBars` over `[end − defaultBarLookback, end]`. The Data Explorer defaults From to empty, so Load More is absent by default. Every e2e and unit test stubs `GetBars`, so it was never checked against the real service. Product-spec also promised `total_count`, which is deliberately 0 (GetBars precedent).
- **Evidence**: `services/xstockstrat-agent/app/tools.py:348-349`; `services/xstockstrat-marketdata/internal/service/marketdata_service.go:225-245,274`; `services/xstockstrat-ui/src/app/insights/data-explorer/page.tsx:104-105`; related fails.md:1441-1452.
- **Rule it implies**: When a new consumer of an existing paginated RPC claims a page-token contract, read the service handler including its implicit-range branches, and require one real-backend smoke test — `page.route`/AsyncMock stubs cannot prove pagination semantics.

### 2026-10-07 — backfilled-data-queryable — assumption
- **Mistake**: A promoted durable acceptance suite carries parameter names (`include_history`, `period_type`, `historical_fundamentals`) that the design had already replaced with `mode`, `period_types` and `periods`, and the display literals (full-ISO timestamps, un-compacted market cap) do not match what the UI renders. The source `acceptance.feature` was never reconciled and the promoter copies verbatim, so drift became a durable wrong contract; the C-16 CHANGE sign-off for the tool-count scenario cited in design has no record either.
- **Evidence**: `services/xstockstrat-agent/acceptance/backfilled-data-queryable.feature:27,28,59,66` vs `services/xstockstrat-agent/app/tools.py:372-373,430`; `services/xstockstrat-ui/src/app/insights/data-explorer/page.tsx:70-74`.
- **Rule it implies**: When design changes a tool's parameter vocabulary, update `acceptance.feature` in the same step (C-15).

### 2026-10-07 — formula-fundamental-inputs-authoring — assumption
- **Mistake**: A durable AC was traced to a test that asserts a weaker property and the downgrade was never recorded. `@AC-7` says the strategy component's numeric output equals `test_formula`'s; design promised a numeric round-trip parity test, the spec traced `@AC-7` to the G6 name-parity test (`test_fundamental_metric_parity.py`, which executes no formula), and the unmatched wording was promoted into `platform.feature` with no deviation entry. Also: the agent `test_formula` fundamentals path is docstring-only, the `FormulaReferencePanel` half of FR-2 never shipped, and the context's "resolves to 52" tool count is stale (43).
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/205-formula-fundamental-inputs-authoring/design.md:97,129` vs `implementation-spec.md:34`; `services/xstockstrat-analysis/tests/test_fundamental_metric_parity.py:21-34`; `docs/sdd/business-rules/platform.feature:203-208`.
- **Rule it implies**: When `/sdd-spec` traces an `@AC-*` to a step that tests less than the `Then` asserts, rewrite the scenario to what is tested before promotion or log an explicit deviation; a promoted rule must never outrun its test.

### 2026-10-07 — fix-reconciliation-false-halt — assumption
- **Mistake**: The fix grounds the position-side check on `NetFilledQtyBySymbol`, an unbounded lifetime sum over `trading.orders`, which equals the broker quantity only if every reduction of the position was itself a tracked order. Bracket-leg fills (ids live only in `trading.order_brackets`, never passed to `UpsertOrder`), dashboard closes, paper resets and corporate actions break that for good, and the design accepted the ghost position because "dashboard-only closes are rare" while bracket orders default on for auto-sized entries. The bracket-leg residual was not in the design's residuals, and `CLAUDE.md:243-245` still points at the pruned `design.md`.
- **Evidence**: `services/xstockstrat-trading/internal/repository/trading_repo.go:173-183`; `services/xstockstrat-trading/internal/service/trading.go:676,1723,1734-1735`; `git show 9a1d3bea:docs/roadmap/features/206-fix-reconciliation-false-halt/design.md:80-86`. Rule family: fails.md:2535-2552.
- **Rule it implies**: Extend fails.md:2548-2552 ("enumerate every persisted home of platform-originated identity") to FILLS, not just ids; a derived ground truth must name every path that can change what it measures.

### 2026-10-07 — extract-tool-ssrf-hardening — assumption
- **Mistake**: The design called its fail-closed identity assertion the guard against a silently absent pin. A later deviation changed the install to assign-then-read on the same private attribute, making the assertion unfalsifiable on a plain-attribute rename, and the test that was meant to simulate a revert never does; the open thread was marked closed. `EgressBlocked("unresolvable host")` is likewise dead code because `getaddrinfo` raises `gaierror` instead of returning `[]`.
- **Evidence**: `services/xstockstrat-agent/app/egress.py:98-103,138-141`; `services/xstockstrat-agent/tests/test_egress.py:139-147`; `git show 9a1d3bea:docs/roadmap/features/207-extract-tool-ssrf-hardening/implementation-spec.md:243-246,445-453`.
- **Rule it implies**: When a deviation changes the mechanism a guard depends on, re-derive whether the guard can still fail; a security assertion must be shown to fail on a simulated regression.

### 2026-10-07 — extract-tool-ssrf-hardening — assumption
- **Mistake**: Design-mandated tests for the cross-origin credential strip and the per-hop scheme redirect check were dropped between design and impl-spec Step 6 and the review gate did not flag it, so the "crux round-2 fix" shipped without a regression test; the strip itself pops only exact-case `Authorization`/`Cookie`/`Host` keys.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/207-extract-tool-ssrf-hardening/design.md:71-75` vs `implementation-spec.md:353-376`; `services/xstockstrat-agent/app/tools.py:2321`.
- **Rule it implies**: `/sdd-spec` and `/sdd-review impl-spec` must map each design "Tests MUST" clause to a spec step; security-sensitive test mandates are traced like `@AC-*` scenarios.

### 2026-10-07 — extract-tool-ssrf-hardening — assumption
- **Mistake**: FR-6 ("no internal hostname leaked, non-enumerating") is breakable through the error channel. A name that resolves to an internal address returns the generic "refused by egress policy", but a name that does not resolve raises a raw `socket.gaierror` out of `_fetch_url` (only `EgressBlocked` is caught), so a prompt-injected caller can enumerate which hostnames exist in internal DNS. The `@AC-7` test covers only the internal-IP case. Found by static trace at archive time, not executed.
- **Evidence**: `services/xstockstrat-agent/app/egress.py:98-103`; `services/xstockstrat-agent/app/tools.py:2334`; `git show 9a1d3bea:docs/roadmap/features/207-extract-tool-ssrf-hardening/product-spec.md:50-52`.
- **Rule it implies**: A non-enumeration requirement needs a negative test for every failure class of the guarded call (unresolvable, refused, timeout), not only the blocked-address case.

### 2026-10-07 — psql-db-role-grant-hardening — assumption
- **Mistake**: A rescope declared a DB role "orphaned" from a consumer inventory (the root `CLAUDE.md` pool table) without checking whether the role had been created. Provisioning was gated on `POSTGRES_MCP_AGENT_PASSWORD`, which was never set, so the role never existed and the whole feature was moot. A pool-table entry says a role would be used, not that it exists; existence was environment state, one grep away in `scripts/db-migrate.sh`.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/208-psql-db-role-grant-hardening/context.md:36-40` vs `:52-60`; `docs/runbooks/operator-db-access.md:67-68`; `docs/roadmap/features/212-sysadmin-db-write-role/context.md:356-360`.
- **Rule it implies**: Before scoping teardown or hardening of an infrastructure object (role, secret, resource), establish that it exists in the target environment; for code-gated provisioning read the gate and check live state. Extends fails.md:179-186.

### 2026-10-07 — indicators-sandbox-os-isolation — assumption
- **Mistake**: A security AC ("reads outside scratch denied") was reinterpreted down at /sdd-spec (P-03) to "secret-exfil containment only", and the design and review accepted "world-readable files stay readable by design", predicated on the import guard holding. That guard was bypassable (attribute traversal reached the real `os`), which produced a SEV-2 four days after launch. The AC tests checked env contents and a cross-UID `/proc/environ` only; no test opened a world-readable canary through an escape.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/209-indicators-sandbox-os-isolation/context.md:109-112,130-133,228-237`; `docs/reports/2026-10-03-indicators-sandbox-os-escape-defect.md`.
- **Rule it implies**: For a security AC that says "denied", write the negative test as an actual escape reaching a harmless canary; never accept a residual that depends on a bypassable guard; escalate an AC narrowing at /sdd-spec as a scope change (extends P-03).

### 2026-10-07 — indicators-sandbox-os-isolation — config
- **Mistake**: The promised runtime-image validation of the real setuid + seccomp + rlimit stack (design verification (e), O-3) was deferred with "do not author a new CI job" and never landed: `.github/workflows` has no runtime-image sandbox job, CI is non-root so the distinct-UID tests skip, and `try/except: pass` around `add_rule` silently drops any allowlisted name the host libseccomp does not know. The filter's structural test checks only the Python tuple.
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/209-indicators-sandbox-os-isolation/implementation-spec.md:298-302`; `services/xstockstrat-indicators/app/services/sandbox.py:288-292`; `.github/workflows/ci.yml:373-379`.
- **Rule it implies**: A security control whose real stack is only verifiable in the runtime image needs an owned follow-up item, not a docstring note.

### 2026-10-07 — inter-service-mtls — config
- **Mistake**: Step 13 added `YOUR_*` secret placeholders to `.do/app*.yaml` for a fail-closed feature, but its Files list omitted `deploy.yml` and the secret provisioning, and verification was only `grep -c` and a YAML parse. The first `main-dev` deploy pushed literal placeholders and DO auto-rolled-back the release (per the runbook author; no logs). The impl-spec review had flagged the deploy-wiring dispersion and dismissed it as noise, and the feature-084 deploy-file re-verify never reached `deploy*.yml`. Fixed post-launch with an `MTLS_CA` secret, a leaf-mint step, a substitution step with an abort guard and `scripts/mtls-provision.sh`.
- **Evidence**: `docs/runbooks/inter-service-mtls-rollout.md:55-59`; `.github/workflows/deploy.yml:67-75,166-198`; `git show 9a1d3bea:docs/roadmap/features/210-inter-service-mtls/context.md:156,159,239`.
- **Rule it implies**: A step that introduces `YOUR_*` placeholders in a deploy spec must, in the same PR, edit the substitution step in `deploy.yml`, provision the secret and carry a fail-closed leftover-placeholder check; verify by running the substitution against the spec, not by grepping it.

### 2026-10-07 — inter-service-mtls — assumption
- **Mistake**: Design promised in-process assertions (HALTED refuses PlaceOrder, a snapshot event self-heals, a stream survives a rotated-leaf reconnect with replay), but the shipped tests assert narrower things (one fail-soft emit; a rotated certificate handshakes on a new connection) and the Deviation Log never recorded the narrowing. Nothing opens any stream under mTLS, and CA expiry (3650 days, no expiry check or alert) is unmonitored although FR-3 required "expiry/rollover handled".
- **Evidence**: `git show 9a1d3bea:docs/roadmap/features/210-inter-service-mtls/design.md:102-108` vs `services/xstockstrat-trading/internal/service/ledger_emit_mtls_test.go:36-58` and `services/xstockstrat-ledger/src/__tests__/mtls.test.ts:149-156`; `scripts/gen-dev-certs.sh:25-26,35`.
- **Rule it implies**: When a design-named assertion cannot be written it must appear in the Deviation Log, otherwise a "Covers: AC-N" tag overstates coverage. Reinforces C-08/P-06.

### 2026-10-10 — block-fundamentals-strategy-on-etf — assumption
- **Mistake**: Both point-in-time fundamentals loaders call `GetHistoricalFundamentals` once and never follow `next_page_token`; marketdata pages at 50 periods oldest-first, so any symbol with >50 stored periods silently loses its newest filings. It went unnoticed because a missing value only made the evaluator hold — a guard that turns "no data" into a refusal would have converted the truncation into false refusals. Caught by the feature-215 round-3 adversary, not by recon.
- **Evidence**: `services/xstockstrat-analysis/app/handlers/servicer.py:1641-1652`, `services/xstockstrat-analysis/app/engine/live_loop.py:626-632`, `services/xstockstrat-marketdata/internal/service/marketdata_service.go:1736`; `docs/roadmap/features/215-block-fundamentals-strategy-on-etf/design.md` Fix 2.
- **Rule it implies**: Before a design reads "absence" from a loader, verify the loader reads the whole result (pagination, caps, swallowed errors) — absence has page, batch, row, field and formula granularity (fails.md:2479), and each needs an outage-vs-absence fixture.

### 2026-10-14 — block-fundamentals-strategy-on-etf — assumption
- **Mistake**: Step 24 specified an `@AC-2` e2e that expects the per-symbol no-trade reason on a refused-only `BACKTEST_STATUS_INSUFFICIENT_DATA` run, but the strategy page rendered `BacktestDiagnostics` only for non-INSUFFICIENT_DATA results and its INSUFFICIENT_DATA card only for a coverage gap, so the run rendered nothing. Feature 067 had already hit the same gate and dodged it by giving its `strat-formula-error-001` sentinel status 1, an unrepresentative status that hid the gap for a second feature.
- **Evidence**: `services/xstockstrat-ui/src/app/insights/strategies/[id]/page.tsx` (status gates); `services/xstockstrat-ui/e2e/mock-backend.ts` (`strat-formula-error-001` vs `strat-fundamentals-etf-001`); 215 Deviation Log "Step 24 … [BLOCKED]" (operator option A, 2026-10-14).
- **Rule it implies**: An e2e sentinel returns the status the real server returns for that case; when a UI test needs a different status to render, the render gate is the defect, not the fixture.

### 2026-10-15 — fix-otel-trace-export — assumption
- **Mistake**: A vitest test asserted on `vi.spyOn(console, …)` calls made inside `beforeAll`. vitest 5.0.3 clears spy call history before each test, so the calls were gone by assertion time. The result was a false RED that looked exactly like the defect under test (hook not registering).
- **Evidence**: `docs/roadmap/features/226-fix-otel-trace-export/implementation-spec.md` Deviation 3; probe `beforeAll calls=1` → `test calls=0`.
- **Rule it implies**: In vitest, never assert on `vi.spyOn` call history recorded in `beforeAll`/`beforeEach`. Either trigger the behaviour inside the test, or record with a plain function you install (and restore) yourself.

### 2026-10-14 — proto-deprecated-field-removal-program — assumption
- **Mistake**: A user steer at the design gate (removal → response-edge omission) left the product-spec, acceptance scenarios and `feature.md` Type on the old premise, so the re-run product-spec review FAILed and a stale "breaking-change" label survived to execute. The defect report's "dead field" inventory was also treated as verified when it was only a candidate list (10 dead, not 12 — indicators `user_id` is a live header-absent fallback).
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/196-proto-deprecated-field-removal-program/context.md:13-16,71-87,141`; `git show 09ec8d9a:docs/roadmap/features/196-proto-deprecated-field-removal-program/recon.md:98-99`.
- **Rule it implies**: After a design-gate steer, reconcile product-spec, acceptance (append-only: tag `@out-of-scope`) and the `feature.md` Type in the same session; treat a report's inventory as candidates until a per-field reader audit confirms it.

### 2026-10-14 — edgar-fundamentals-enrichment — config
- **Mistake**: Making an unknown `provider` config value boot-fatal (`os.Exit`) inside a constructor guarded by an existing always-non-nil canary (`TestNewFundamentalsSource_AlwaysNonNil`). Local verification ran `./internal/...` only and skipped `./cmd/...`, so CI caught it. Fix: WARN plus FMP fallback.
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/211-edgar-fundamentals-enrichment/context.md` ("CI fix 2026-09-27") and the implementation-spec Deviation Log 2026-09-27 (Step 10).
- **Rule it implies**: A change touching `main.go`/`cmd/` wiring is verified with `go test ./...` across all packages; a spec instruction to `os.Exit` on a config typo is first checked against existing tests of that constructor — prefer a loud WARN plus a safe default.

### 2026-10-14 — edgar-fundamentals-enrichment — config
- **Mistake**: Relying on `GetBool(key)` for a gate whose intended default is `true` — a missing key returns `false` and silently disables the path (the feature-100/129 failure shape). `marketdata.edgar.enabled` needs an explicit `true` default, proven by a test that omits the key; disabling a provider also required inventorying every provider-keyed literal (`fundamentalsEnabled()` default, `fundamentalsQuota()`, repo `source==""→"fmp"`, `toProtoFundamentals`).
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/211-edgar-fundamentals-enrichment/design.md:72-74`; `services/xstockstrat-marketdata/internal/service/marketdata_service.go:1457-1458`.
- **Rule it implies**: A boolean gate that must default `true` is read with an explicit default and a test that omits the key; when disabling a provider, audit every provider-keyed literal.

### 2026-10-14 — edgar-fundamentals-enrichment — scope-creep
- **Mistake**: After the feature renumber 207→211, a stale `@feature-207` tag stayed in Steps 15/16 of the implementation spec; the impl-spec review flagged it as a failure because it would corrupt C-16 business-rule traceability. Separate from the collision itself (`fails.md` 2026-09-27).
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/211-edgar-fundamentals-enrichment/context.md` (second sdd-review impl-spec session, 2026-09-26).
- **Rule it implies**: On renumber, grep the old NNN across the whole feature directory including `@feature-NNN` scenario tags, not just paths.

### 2026-10-14 — edgar-fundamentals-enrichment — assumption
- **Mistake**: The spec-time research note claimed a dividend currency guard ("record currency ≠ trading currency → dividend_yield missing") that was never implemented: `alpaca/client.go` hardcodes `Currency: "USD"` and parses only `ex_date`, `payable_date`, `rate`. Four verify rounds also found that the shipped snapshot copies P/E, P/B and market_cap from the stored filing-date period (only `price` is live), that tests asserted less than the specs required, and that the vendor fallback goes inert once both vendors are disabled — none logged in the Deviation Log.
- **Evidence**: `services/xstockstrat-marketdata/internal/alpaca/client.go:212-217,264`; `services/xstockstrat-marketdata/internal/service/marketdata_service.go:1529-1592`; `docs/roadmap/features/211-edgar-fundamentals-enrichment/context.md` Archive Synthesis (verify gaps).
- **Rule it implies**: A research-note guarantee is not a shipped behaviour: before launch, diff each spec-claimed behaviour against the code, and log every divergence in the Deviation Log (reinforces C-08/P-06).

### 2026-10-14 — sysadmin-db-write-role — assumption
- **Mistake**: A core requirement (operator-controlled on/off, "no idle surface") was designed onto DO App Platform without first checking that a component can scale to zero (it cannot: `instance_count` minimum is 1). The check happened after design approval and forced a topology rewrite onto a not-yet-built substrate (084, only `spec-ready`), creating a hard `084→193` dependency. The design also assumed an `xstockstrat_agent` DB role existed; its provisioning was env-gated and never enabled.
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/212-sysadmin-db-write-role/context.md:279-285,315-317,356-360`; `git show 09ec8d9a:docs/roadmap/features/212-sysadmin-db-write-role/design.md:94-97,171-174`.
- **Rule it implies**: Verify platform capability limits for lifecycle requirements (scale-to-zero, on/off) and the live existence of assumed roles/secrets during recon, before the design gate; flag any dependency on an unlanded sibling up front.

### 2026-10-14 — remove-agent-postgres-mcp — assumption
- **Mistake**: A durable C-16 Gherkin scenario (feature 169 `@AC-9`) pinned a literal tool total (42) that was already stale against the live 52, and nothing executable backed it, so the drift went unnoticed until removal.
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/214-remove-agent-postgres-mcp/recon.md:68-69`; `services/xstockstrat-agent/tests/test_tools_endpoint.py` (name-set test is the real guard).
- **Rule it implies**: Durable Gherkin must not hard-code a mutable inventory count; reference the executable name-set guard instead, or it rots silently.

### 2026-10-14 — remove-agent-postgres-mcp — scope-creep
- **Mistake**: Removal sites were under-enumerated at three successive stages: the product-spec review found 6 (supervisord block, client module, three deploy workflows, tests), recon found 2 more test files, and the teardown found `docs/patterns/database.md` still documenting the removed role. A removal that greps only the tool name misses config, deploy, test and doc mirrors.
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/214-remove-agent-postgres-mcp/context.md` (2026-09-27 sdd-review; teardown); `git show 09ec8d9a:docs/roadmap/features/214-remove-agent-postgres-mcp/implementation-spec.md:600-613` (DEV-2).
- **Rule it implies**: For removals, trace the secret/env var and module name across `.github/`, `.do/`, compose, tests, docs and acceptance suites at product-spec time (the `fails.md` 1095 trace discipline) and add a final "grep removed symbols across docs/patterns and docs/runbooks" step.

### 2026-10-14 — fix-historical-fundamentals-price-join — assumption
- **Mistake**: A new fail-closed guard that depends on the wall clock (`windowStart.Before(now − lookbackYears)`) silently turned pre-existing tests with fixed historical dates red, and was then left unexercised: every 216 test sets `backfill_lookback_years: 3` so the guard never fires, and the shipped @AC-2/@AC-5/currency-mismatch tests assert less than the spec required (no nil-bar recovery run, nil `dividendSrc`, stored CNY/fresh CNY instead of stored USD/fresh CNY) — while `context.md` recorded "@AC-1..5 pass" and the Deviation Log was empty.
- **Evidence**: `services/xstockstrat-marketdata/internal/service/marketdata_service.go:1998`; `services/xstockstrat-marketdata/internal/service/marketdata_service_test.go:2212-2239,2313-2336,2340-2367`.
- **Rule it implies**: Tests exercising a `now`-relative window inject a clock or derive dates from it; a test that is weaker than its spec'd assertion is a Deviation Log entry, not a "pass".

### 2026-10-14 — fix-historical-fundamentals-price-join — assumption
- **Mistake**: Design and spec required native P/E and P/B only when stored currency equals the fresh currency; the shipped code gates on the stored currency being USD alone (`storedCurrency == "USD"`), so a stored-"USD" row with a non-USD fresh fetch and no `stockholders_equity_usd` can divide USD market cap by native equity. Unlogged and untested.
- **Evidence**: `services/xstockstrat-marketdata/internal/service/marketdata_service.go:2058,2067,1878,1918`.
- **Rule it implies**: When a design states a guard as a comparison of two values, the implementation review checks both operands are actually compared; an unresolved divergence is recorded as an open thread.

### 2026-10-14 — sector-classification-strategy-params — migration
- **Mistake**: A feature fixed its migration number (007) at /sdd-spec time; sibling 223 then merged 008 first. golang-migrate never applies a version below the current one, so 007 would have been silently skipped on any already-migrated environment. Caught post-review and renumbered to 009, leaving 007 unused.
- **Evidence**: `services/xstockstrat-marketdata/migrations/` (009 present, 007 intentionally absent); `git show 09ec8d9a:docs/roadmap/features/217-sector-classification-strategy-params/implementation-spec.md:732-735`.
- **Rule it implies**: Re-verify the next-free migration number against `main-dev` and `merge-order.md` immediately before merge and renumber if a sibling landed a higher one (candidate C-07 addendum).

### 2026-10-14 — sector-classification-strategy-params — assumption
- **Mistake**: Acceptance scenarios said "RSI oversold threshold" for a per-sector param override, but in the rule grammar that is a rule `rhs` literal, not a component param. The mismatch survived review and needed a C-15 amendment (reworded to the RSI `period` param) at execute; overrides on rule-rhs literals are unsupported.
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/217-sector-classification-strategy-params/implementation-spec.md:727-728`; `git show 09ec8d9a:docs/roadmap/features/217-sector-classification-strategy-params/context.md` (2026-10-06 execute session).
- **Rule it implies**: At /sdd-review or /sdd-spec, check that every AC's overridable target maps to a real field in the proto or grammar.

### 2026-10-14 — config-ui-usability — assumption
- **Mistake**: Shared breadcrumb and nav components were assumed to handle a non-last, href-less crumb and dynamic child routes. In fact such a crumb fell through to `BreadcrumbPage` (a second `aria-current` link) and `/config-ui/<ns>` fell to the wrong nav group; neither was visible because no existing caller exercised the case.
- **Evidence**: `git show 09ec8d9a:docs/roadmap/features/219-config-ui-usability/design.md:94-98,101-104`.
- **Rule it implies**: When a feature adds the first caller of a shared-shell branch (non-link crumb, dynamic child route), read the component's fallthrough and add an e2e assertion on `aria-current`.

### 2026-10-19 — fix-after-hours-positions-priced — assumption
- **Mistake**: Five valuation sites averaged `(ask + bid) / 2` and guarded only the *sum* (or nothing). After the close
  the IEX quote goes one-sided (one side 0), so positions, persisted equity snapshots, concentration and the EDGAR price
  overlay all read at about half value, unnoticed since at least 2026-09. Trading's sizing path already handled
  one-sided quotes, but nobody checked the other consumers against it. The lone surviving side is not a usable
  fallback either: on staging it was 6–11% stale, while the stored 1d close matched the broker.
- **Evidence**: `docs/reports/2026-10-19-after-hours-one-sided-quote-half-price-defect.md`;
  `docs/roadmap/features/231-fix-after-hours-positions-priced/{design.md,context.md}`.
- **Rule it implies**: Never derive a price from a quote without requiring both sides > 0; own the valuation mark in
  one service. A staleness or data-age window that decides *whether* something is valued is policy, so it is a config
  key, not a code invariant (F-07; same ruling as feature 071).

### 2026-10-20 — offline-account-full-pnl — assumption
- **Mistake**: Two design rounds treated code paths as live without tracing them from the RPC registration.
  - Round 4 listed `TradingService.StreamOrderUpdates` as a response site that needed masking. No live
    RPC reaches it: gRPC registers only the handler adapter, and both stream handlers call
    `SubscribeOrderUpdates`.
  - Round 2 put a fixed 2.5s budget on `BatchGetBars` for every caller. That would have permanently
    starved analysis's 400-day cold fetches, because the ingester then marks those symbols warm with
    about 48h of bars.
- **Evidence**: `docs/roadmap/features/240-offline-account-full-pnl/context.md`, design round 2 and
  round 4 gates; `services/xstockstrat-trading/cmd/server/main.go:143`;
  `services/xstockstrat-trading/internal/handler/trading.go:117-134`.
- **Rule it implies**:
  - Before listing a service method as a response site, trace it from gRPC registration through the
    handler.
  - Before changing a shared RPC's failure or budget behaviour, enumerate every caller's request shape
    (window size, deadline) and make the change opt-in when the callers differ.

### 2026-10-21 — fix-push-untargeted-broadcast — header
- **Mistake**: Two design rounds justified relaying `x-access-scope` from notify as "values from mTLS-authenticated
  producers". That reason was wrong:
  - `EmitAlert` is pinned as unauthenticated (`services/xstockstrat-notify/src/__tests__/notifyServiceImpl.test.ts:219-224`).
  - mTLS authenticates the calling service, not the user or the scope it asserts.
- **Evidence**: `docs/roadmap/features/242-fix-push-untargeted-broadcast/design.md` § Chosen Approach item 3,
  `context.md` 2026-10-21 entry.
- **Rule it implies**: A relayed header trio is safe only if the receiver ignores it. Pin that with a test where
  an elevated scope on an allowed peer gives an identical response, and a test where it is denied on a
  disallowed peer. Never cite mTLS as authentication of the forwarded scope.

### 2026-10-21 — fix-push-untargeted-broadcast — assumption
- **Mistake**: A multi-round design debate carried its state only in-band between rounds. A later round then
  claimed an on-disk checkpoint (`seeds/242/state-r3.json`) that never existed.
- **Evidence**: `docs/roadmap/features/242-fix-push-untargeted-broadcast/context.md` 2026-10-21 entry.
- **Rule it implies**: Before citing a checkpoint, check that the path exists. Persist design state durably
  (design.md, the context.md entry) before the status flip, and refuse the flip if those writes fail (P-05).

### 2026-10-20 — fix-sandbox-seed-keys — migration
- **Mistake**: Recon flagged the 029 bare→full-dotted heal as the pattern to reuse, but that shape is unsafe to copy whenever a full-dotted twin may already exist. Two failures follow:
  - The plain `SET key = namespace||'.'||key` aborts on `config_values_scope_uniq`.
  - 029's separate post-rename literal UPDATE cannot tell a healed row from a pre-existing twin, so it overwrites the value that is live today.
- **Evidence**: `docs/roadmap/features/243-fix-sandbox-seed-keys/design.md` (Chosen Approach §1, Rejected Alternatives); `services/xstockstrat-config/migrations/029_heal_config_keys_full_dotted.up.sql:24-28,38-43`; `017_config_secrets_and_scoping.up.sql:101-102`.
- **Rule it implies**: A key-heal migration orders its statements as follows:
  1. Snapshot the pre-state with `CREATE TABLE IF NOT EXISTS … AS`, which is replay-safe, and keep the snapshot in a forward-only down.
  2. DELETE the bare rows that have a twin on the full scope tuple.
  3. Rename and set any value in one UPDATE.

### 2026-10-21 — fix-ibkr-request-signing — assumption
- **Mistake**: A design round proposed one `.gitleaks.toml` allowlist entry with `regexTarget = "match"` and called
  it "consistent with the existing entries". The file has a single `[allowlist]` table whose `regexTarget = "line"`
  applies to every regex in it, so a per-entry target is impossible, and flipping the table re-tests the four
  existing literals against the matched secret text instead of the line.
- **Evidence**: `.gitleaks.toml:33-40`; `docs/roadmap/features/249-fix-ibkr-request-signing/design.md` §10.
- **Rule it implies**: To allowlist a committed test key, either add a unique key-body substring regex to the
  existing `"line"` table, or add a separate `[[allowlists]]` block ANDing `paths` with a regex (needs gitleaks
  >= 8.21; confirm the version bundled by the CI action). Never flip the shared table, never use a bare `paths`
  entry, and verify with a local `gitleaks detect`.

### 2026-10-20 — fix-identity-ledger-test-suites — assumption
- **Mistake**:
  - AC-5 required `TAP summary reports "# fail 0"` and passed `/sdd-review`. The r4-proposed AC-6 required `# pass 0`.
    Both literals were copied from Node 22 output (`.nvmrc`).
  - Since Node v23.0.0 the default `node --test` reporter on non-TTY stdout is `spec`, so CI's Node 24
    (`ci.yml:572`) prints `ℹ fail 0`. A Verification that greps the TAP literal fails on correct code, or is waived.
- **Evidence**:
  - `docs/roadmap/features/252-fix-identity-ledger-test-suites/acceptance.feature:46` (pre-amendment AC-5);
  - `design.md` § Requirement amendment and § Per-step gate (adversary r4, objection 2, mediator-verified against
    the Node 24 docs);
  - related to `fails.md:2223-2226` (Node 22 vs 24 split).
- **Rule it implies**: an AC or step Verification that quotes runner output either pins the reporter
  (`node --test --test-reporter=tap …`) or is worded reporter-neutrally ("0 failed tests"). Capture the evidence on
  CI's Node version and record it. Reinforces C-15 and P-06; no new ID.

### 2026-10-21 — fix-ledger-trimmed-notify-payload — assumption
- **Mistake**: Design round 2 bounded a per-event read by including the `pool.connect()` wait, at ledger
  `DB_POOL_MAX=1`. A `StreamEvents` replay is one unpaged `pool.query` that holds the only connection for its whole
  result set. Portfolio replays history on 5 streams after a restart, so the bound would have ended streams on
  ordinary contention.
  - The fix moved the read to the pg LISTEN client. That brings its own traps (pg@8.20.0 `lib/client.js:608-662`):
    - a transaction on that session holds back NOTIFY delivery;
    - `query_timeout` rejects the promise but leaves the active query on the connection, so the client stays wedged
      until TCP gives up.
- **Evidence**: `docs/roadmap/features/248-fix-ledger-trimmed-notify-payload/design.md` § Rounds (R2 objection 2;
  R3 adopted 1.f); `services/xstockstrat-ledger/src/grpc/ledgerServiceImpl.ts:235-243`; `src/index.ts:44`.
- **Rule it implies**:
  - A time bound on a single-connection pool must exceed its longest legitimate holder. If it cannot, read on a
    different connection.
  - On a pg LISTEN client, run only single-statement autocommit reads bounded by `statement_timeout`.
  - Treat a pg `query_timeout` rejection as fatal to that client: end it and reconnect.

### 2026-10-21 — fix-python-config-zero-trap — assumption
- **Mistake**: A Track C fix reused the slug of launched feature 173 (`fix-python-config-zero-trap`).
  - The orphan cleanup resolves a branch to its feature by a slug glob and takes the first match, which is the launched 173.
  - It then deletes the live `feature/<slug>` branch on every push to `main`.
  - This happened twice in 8 h (2026-10-20T23:30Z, 2026-10-21T06:37Z). Each time, the next skill silently fell back to a base without the prior SDD commits.
- **Evidence**: `.github/workflows/ci-validate-feature-status.yml:167,183`; 244 context.md sessions 2026-10-20 (sdd-review) and 2026-10-21 (sdd-design).
- **Rule it implies**: A new feature or bug slug must be unique across all `docs/roadmap/features/*-<slug>` dirs, including launched ones. When `feature/<slug>` is missing, check the stale local tracking ref before falling back.

### 2026-10-21 — fix-otel-metrics-logs-gap — assumption
- **Mistake**: A design round built an asset-existence guard's "exists" set by running the name regex over the whole asset file. Comments and `delete*` lists in that same file then made a deleted UID count as existing, which silently disabled the dangling-reference check the guard was added for. Caught by the r3 adversary, not by a test.
- **Evidence**: `docs/roadmap/features/250-fix-otel-metrics-logs-gap/design.md` §4 Part 3 (existence set) and §5 (comment-only red case); context.md 2026-10-21 sdd-design entry.
- **Rule it implies**: an existence/absence guard derives its "exists" set from declaration value lines only (e.g. `- uid:`, top-level `"uid":`), never from free text in the same file, and ships a red case proving a comment cannot satisfy existence.

### 2026-10-21 — fix-getpnl-source-service — assumption
- **Mistake**: Debate rounds 6-8 read a stale read-only checkout (`d077dcfe`) and re-raised blocker B6 (follow-up
  reports unfiled) after `d707d239` had filed them, so a discharged blocker held the design gate for three rounds.
- **Evidence**: `docs/roadmap/features/251-fix-getpnl-source-service/context.md` "sdd-design (full) round 9, gate"
  and "halted at gate, round 8" (`:276-278`).
- **Rule it implies**: Before each debate round, refresh the read-only checkout to the feature branch tip and record
  the grounded SHA in the synthesis; a blocker whose evidence is a file's absence is re-verified at that SHA.

### 2026-10-21 — otel-metrics-logs-export — assumption
- **Mistake**: Two design rounds assumed telemetry wrappers measure what their names say. connect-es resolves a server-streaming handler only after the first message (`untilFirst`), so a BFF "duration" wrapper records time-to-first-alert (hours) for an idle stream; and Python `asyncio.CancelledError` (deadline/cancel) is a `BaseException` the gRPC instrumentation never catches, so those calls would record OK (0) where Go records 4/1. Separately, sdk-node 0.52 silently drops its default trace exporter once `spanProcessors` is passed, and `@opentelemetry/api` 1.9.1 has no proxy MeterProvider, so an early-bound histogram is a permanent no-op.
- **Evidence**: `docs/roadmap/features/274-otel-metrics-logs-export/context.md` Round 1–3 checkpoints; `@connectrpc/connect` `protocol-connect/handler-factory.js:277-280`; `opentelemetry/instrumentation/grpc/_aio_server.py:109-116`; `sdk-node@0.52.1 sdk.js:81-84`; `api@1.9.1 api/metrics.js:35-36`.
- **Rule it implies**: Any design that wraps a handler or SDK to record telemetry must read the pinned library's actual resolution/exception/registration path (stream resolution, BaseException handling, default-component replacement, proxy vs no-op globals) before claiming what the number means — and add a test that would fail on the naive assumption.

### 2026-10-22 — fix-marketdata-secret-exposure — assumption
- **Mistake**: The vendor clients redacted the URL on the non-2xx branch only. They `%w`-wrapped the transport error (`http.Client.Do`) and the parse error (`http.NewRequestWithContext`) as-is. Both are `*url.Error` values whose text carries the full request URL, including the `apikey=`/`token=` query key, so the key reached gRPC statuses, logs and OTel (D-39).
- **Evidence**: `services/xstockstrat-marketdata/internal/fmp/fmp_client.go:226`, `:243`; `internal/finnhub/finnhub_client.go:114`, `:118`; `docs/roadmap/features/254-fix-marketdata-secret-exposure/design.md` Step 1.
- **Rule it implies**: any Go HTTP client with a credential in the URL must unwrap `*url.Error` and `%w`-wrap only `ue.Err`, with a cause-free fallback. This keeps `errors.Is(ctx.DeadlineExceeded)` working. Prove it with a test that asserts the key is absent and `errors.As(err, new(*url.Error))` is false.

### 2026-10-22 — fix-ledger-query-pagination — assumption
- **Mistake**: node-postgres returns BIGINT columns (ledger `sequence`) as strings when no `setTypeParser` is registered. `streamEvents` therefore compares string to string, which is lexicographic (`"10" > "9"` is false), so `maxSeq` dedupe and any keyset cursor stall at a digit boundary. Every ledger unit mock passes a numeric `sequence`, so CI could not see it.
- **Evidence**: `services/xstockstrat-ledger/src/grpc/ledgerServiceImpl.ts:191,196,210,256`; `src/__tests__/ledgerServiceImpl.test.ts:66,100,174`; `docs/roadmap/features/257-fix-ledger-query-pagination/recon.md:177-185`, design.md §2/§4.
- **Rule it implies**: Any Node code that compares or encodes a pg BIGINT normalises it through one BigInt helper that accepts number, string and bigint. Its tests use pg-style string values that cross a digit boundary (`"9"`, `"10"`, `"11"`), not numeric mocks.

### 2026-10-22 — fix-python-loop-supervision — assumption
- **Mistake**: A design round reused the read-path classifier `read_budget.is_transient_db_error` to decide when a stream consumer should park (skip) an event. That classifier is an allow-list of transient types and defaults to non-transient, so OutOfMemoryError (53200), class-40 deadlock/serialization and DiskFull would have parked real transient failures within about 2 s and lost P&L data permanently. A wrong answer on the read path costs a 500; on the consumer path it costs data. Caught by the r3 adversary.
- **Evidence**: `services/xstockstrat-analysis/app/repositories/read_budget.py:17-32`; `docs/roadmap/features/259-fix-python-loop-supervision/design.md` §3.2; context.md 2026-10-22 operator decision r3.
- **Rule it implies**: a consumer that drops or parks events on exhaustion classifies with a narrow, consumer-local **positive poison** allow-list (payload/logic errors, SQLSTATE 22/23), and everything unlisted defaults to retry/replay. Never reuse a transient allow-list, whose default points the other way.

### 2026-10-21 — fix-trading-order-state-audit — assumption
- **Mistake**: Two design rounds treated the sweeper's `order_intent.reclaimed_unknown` payload as a known-good template to copy into three new emit sites. That payload holds a `time.Time`, which `structpb.NewStruct` rejects, and `emitLedgerEvent` discards that error (`p, _ :=`), so the event already reaches the ledger with a nil payload. The r3 adversary caught it, not a test.
- **Evidence**: `services/xstockstrat-trading/internal/service/trading.go:3662`; `internal/repository/order_intent_repo.go:31`; `docs/roadmap/features/267-fix-trading-order-state-audit/design.md` § D-62 (b).
- **Rule it implies**: a ledger payload built for `structpb.NewStruct` uses only JSON-native values (timestamps as RFC3339 strings), and every new emit test asserts `req.Payload != nil` plus the field values, not just the event type.
### 2026-10-22 — fix-ui-trader-feedback — assumption
- **Mistake**: A design round proposed a global TanStack `MutationCache.onError` fallback that skipped any mutation whose options set `onError`, treating that as "handled".
  - The no-op hook-level `onError`s (`return err`) in `useBacktest.ts:12-15` and `useScreenSymbols.ts:13-16` would have silently suppressed the fallback.
  - The same round claimed the two target hooks were not built on `useInvalidatingMutation`. They are, and that factory forwards no `meta` (`:17`, `:22`).
  - The r2 adversary caught both.
- **Evidence**: `docs/roadmap/features/270-fix-ui-trader-feedback/design.md` § Chosen Approach 2 and § Rejected Alternatives; context.md 2026-10-22 sdd-design entry.
- **Rule it implies**: A global error fallback opts out only through an explicit marker, such as `meta.errorHandled === true`, set only after every call site is shown to render the error. Never infer "handled" from the presence of a callback. Confirm that any wrapper factory forwards the marker.

### 2026-10-22 — fix-template-update-metadata — assumption
- **Mistake**: A design round proposed a real-PG check that a second RETIRE "advances" `updated_at` and asserted it with `>=`. The check passes even when the fix is missing. Because Postgres `NOW()` is the transaction start time, running the calls inside one `conn.transaction()` would also make them equal by construction.
- **Evidence**: `docs/roadmap/features/269-fix-template-update-metadata/design.md` § Chosen Approach, proof plan (b); context.md 2026-10-22 sdd-design entry.
- **Rule it implies**: A real-DB test that proves a timestamp moved asserts strict `>` against both the prior value and the sibling timestamp. Run each write as its own autocommit statement with a short `pg_sleep` between writes, never inside one transaction.

### 2026-10-22 — fix-backtest-silent-symbol-skip — assumption
- **Mistake**: A client mapped an upstream refusal by a single gRPC status code. Indicators `ExecuteFormula` reports the same refusal ("the owner cannot run this formula") as NOT_FOUND to a non-admin caller and as PERMISSION_DENIED to an admin caller. Analysis `_execute_formula` mapped only NOT_FOUND. As a result, the admin-run case fell through to a catch-all and disappeared, and the round-3 design would have given the two cases different `NoTradeReason` values.
- **Evidence**: `services/xstockstrat-indicators/app/handlers/servicer.py:243-253`; `services/xstockstrat-analysis/app/services/evaluator.py:260-263`; `docs/roadmap/features/275-fix-backtest-silent-symbol-skip/design.md` § Chosen Approach 2 (operator option (a)).
- **Rule it implies**: Before a caller maps an owner-scoped RPC's error, enumerate every status code that RPC can return for one refusal across all caller scopes (admin, owner, system). Map all of them to one outcome, and use only the status code name in client-visible text.

### 2026-10-29 — sdd-batch-execute — tooling
- **Mistake**: The batch executor's branch setup merged `main-dev` into each feature branch with
  `git merge -X ours`. When the branch and `main-dev` had both appended at the end of a ledger file, the conflict
  resolved silently to the branch side and `main-dev`'s newer entries vanished. Later 3-way merges then kept the
  deletion (branch-side change vs unchanged base), so it reached `main-dev` through two squash merges with no
  conflict ever shown: #1336 dropped 12 `fails.md` entries and #1338 dropped 5 `insights.md` entries (restored by
  #1340 and #1341), and 5 more in-flight branches carried the same loss.
- **Evidence**: `.claude/workflows/sdd-batch-execute.js` setup prompt (pre-fix); squash commits `816593e8`
  (−80 lines `fails.md`) and `c5595526` (−55 lines `insights.md`).
- **Rule it implies**: Never merge a shared append-only doc with `-X ours`/`-X theirs`; merge normally and keep both
  sides. A deletion the branch never meant to make is invisible to later merges, so check for it explicitly:
  `scripts/ledger-guard.py` (CI `ledger-guard`, and before any batch merge).

### 2026-10-29 — fix-push-untargeted-broadcast — assumption
- **Mistake**: The 2026-09-06 `mcp-user-profile-roles` entry claims CI escapes the vacuous identity suite because
  Node 24 strip-types "handles both". That is false. On Node 24.20.0 (the CI pin), `--experimental-strip-types`
  still rejects the parameter property in `identityServiceImpl.ts` (`ERR_UNSUPPORTED_TYPESCRIPT_SYNTAX`). It also
  still fails to resolve the `../grpc/*.js` specifier (`ERR_MODULE_NOT_FOUND`). So `identityServiceImpl.test.ts`
  is vacuous in CI as well: 70 pass, with its impl/authz-dependent cases returning early. This corrects that entry.
- **Evidence**: `docs/roadmap/features/242-fix-push-untargeted-broadcast/context.md` 2026-10-29 Step 4 entry
  (direct `import()` of both specifiers on v24.20.0); the `before()` try/catch in
  `services/xstockstrat-identity/src/__tests__/identityServiceImpl.test.ts`.
- **Rule it implies**: In a strip-types Node suite, import the target statically with a `.ts` specifier and
  keep the target free of parameter properties. One example is `adminDirectory.test.ts`. Treat any
  try/catch-guarded import as unexecuted until a load check proves otherwise, on every Node version.

### 2026-11-02 — fix-backtest-silent-symbol-skip — assumption
- **Mistake**: A broad `except Exception: continue` in the `RunBacktest` symbol loop also swallowed test-fixture
  gaps: a bare-`MagicMock` `GetBars` stub is not awaitable, so its `TypeError` was caught and the symbol skipped. Four
  tests asserting an OK run passed for the wrong reason (an OK run with no symbol evaluated, the very defect under
  fix) and went red only when the catch-all was replaced by a surfacing arm.
- **Evidence**: `docs/roadmap/features/275-fix-backtest-silent-symbol-skip/implementation-spec.md` Deviation Log
  (Step 6, operator Option A); `context.md` Step 6 entry; `services/xstockstrat-analysis/tests/test_owner_dimension.py`
  (`_bars()`, `_wired()`).
- **Rule it implies**: When narrowing or surfacing a production catch-all, budget for the tests it was silently
  carrying; a test that asserts an OK/success outcome must also prove the work was actually done (e.g. at least one
  symbol evaluated).

### 2026-11-04 — fix-opportunity-composite-score — assumption
- **Mistake**: Feature 199 reused the strategy-grade `scoreColor` (0.6/0.8 thresholds) for the composite, a 0.5-centred shrunk ordinal bounded ~0.25–0.83; neutral read bearish and green was unreachable. Its own @AC-8 locked the mismatch in, so tests passed while the display was wrong.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/221-fix-opportunity-composite-score/product-spec.md` lines 12-15, 30-31; `docs/roadmap/features/199-opportunity-composite-score/acceptance.feature:70`
- **Rule it implies**: Before reusing a display helper that has semantic thresholds, check the new metric has the same centre and range; an acceptance clause saying "uses the existing X scale" names an implementation, not a behaviour — reject at review (candidate C-15 guidance).

### 2026-11-04 — fix-stored-edgar-periods — assumption
- **Mistake**: Feature 211 changed a stored derived metric and assumed it would reach existing rows, but an idempotency pin (198) and a price-only recovery path (216) meant stored rows never changed; recorded purge + re-backfill only for amendments. Surfaced as a SEV-2 on staging (AXP D/E 8.8 vs 1.73).
- **Evidence**: `git show 1ed63958:docs/roadmap/features/223-fix-stored-edgar-periods/product-spec.md` lines 12-15, 31-32; `.../design.md` lines 9-12
- **Rule it implies**: A design that changes how a persisted column is derived must say how already-stored rows get re-derived (proposed gate: a C-* "stored-derivation reachability" check in /sdd-design).
### 2026-11-04 — fix-stored-edgar-periods — migration
- **Mistake**: Parallel features on the same service (217 vs 223) each claimed the same next migration number and constitution ID, forcing a MARKETDATA-12 → -13 renumber and a late renumber of 217's migration from 007 to 009.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/223-fix-stored-edgar-periods/implementation-spec.md` lines 43-44; `services/xstockstrat-marketdata/migrations/009_symbol_classification.up.sql`
- **Rule it implies**: Check merge-order.md and open sibling PRs before reserving a migration number or `<MODULE>-N` ID.
### 2026-11-04 — fix-edgar-quarterly-roe — assumption
- **Mistake**: A ratio was computed without checking it shared a basis with its siblings on the same row (single-quarter ROE beside TTM P/E); the bias propagated silently into scores and PIT backtests and flipped strategy gate decisions.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/222-fix-edgar-quarterly-roe/product-spec.md` lines 12-18
- **Rule it implies**: Every ratio on a fundamentals row states its period basis (TTM vs single-period); quarterly rows must be commensurable with annual rows and the vendor TTM equivalent.
### 2026-11-04 — fix-edgar-quarterly-roe — assumption
- **Mistake**: An acceptance scenario shipped with placeholder figures flagged "replace during /sdd-spec"; never replaced because the source data was unreachable, so the regression test checks synthetic rather than real values.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/222-fix-edgar-quarterly-roe/implementation-spec.md` lines 30-32; `services/xstockstrat-marketdata/internal/edgar/ttm_roe_test.go`
- **Rule it implies**: A "placeholder — replace later" in `acceptance.feature` must be resolved before code-completed or carried as an explicit deferred follow-on, not only a deviation-log note.

### 2026-11-04 — edgar-fundamentals-enrichment — assumption
- **Mistake**: Two producers fed one ratio with mismatched price bases: adjusted closes (`CloseAt`, `adjustment=all`) divided against as-filed shares/EPS and raw Alpaca dividend rates, so older periods are biased after a later split or dividend. A pre-existing primitive was reused without checking its basis.
- **Evidence**: `services/xstockstrat-marketdata/internal/repo/marketdata_repo.go:822-823`
- **Rule it implies**: When reusing a price primitive in a ratio, state the price basis (adjusted vs raw) and require numerator and denominator to share it.

### 2026-11-04 — private-by-default-templates — migration
- **Mistake**: The CI design (`migration-rerun`) assumed `db-migrate.sh` dirty recovery could replay the whole migration chain from 001, and required every new file to be idempotent against that. When built, about 14 already-applied up-files were not idempotent (for example `indicators/001_formulas.up.sql:3`, `ingest/001_newsletter_signals.up.sql:8`), so the full replay failed before any feature assertion ran, and F-01 forbids editing applied files. The recovery path production relies on had never been exercised against the existing chain. The scope fell back to replaying only the three new files, and the defect was filed as `docs/reports/2026-10-07-db-migrate-dirty-recovery-replay-unsafe-defect.md` (status `open`).
- **Evidence**: `git show 1ed63958:docs/roadmap/features/224-private-by-default-templates/implementation-spec.md` lines 3048-3057 (D-29), 2889-2892 (D-3).
- **Rule it implies**: Before designing a CI gate or a safety claim on a recovery path, run that path once on the real existing chain and record the result (extends the "demonstration is not a producer contract" family). A new migration's idempotency proves nothing about the chain it replays through.

### 2026-11-04 — private-by-default-templates — assumption
- **Mistake**: Design claims of the form "release N reads and writes only owner-keyed structures" were wrong in round 3, even though recon had cited the 133 trap "verify every 'already owner-scoped' claim by reading code" and caught three instances. Missed: `backtest_run_symbols.fetch_eligible` (keyed by `strategy_id` plus fingerprint with no owner, so template instances would pool grades across users and break `@AC-21`), the in-memory `_strategies`/`_recompute_locks`/`hydrate_scores` maps, `backtest_runs.list_by_strategy` (bare `WHERE strategy_id = $1`) behind `ListBacktests` and `GetStrategyAnalytics`, and `_persist_backtest_run`, which had never written `user_id`. Each was found by an adversary reading code, one round at a time.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/224-private-by-default-templates/design.md` lines 31-36; `services/xstockstrat-analysis/app/repositories/backtest_run_symbols.py` (owner-scoped `fetch_eligible`); `docs/roadmap/features/224-private-by-default-templates/context.md` (this synthesis, Scars).
- **Rule it implies**: When a design introduces an owner dimension, derive the affected set by enumerating every query, cache key and in-memory map keyed by the old id (grep the bare-id key patterns), and keep that list in the design. A blanket "everything is owner-keyed" statement is not evidence.

### 2026-11-04 — private-by-default-templates — assumption
- **Mistake**: A step changed `db-migrate.sh` to call a new sibling script (`scripts/render-migrations.sh`), but the step's Files omitted `scripts/Dockerfile.migrate`. The migrator image used by the DO prod and dev PRE_DEPLOY jobs and by compose `db-migrator` copies only `db-migrate.sh`, so every deploy's migrator would have failed. It was found at execute time, not in the spec or review, and fixed with one `COPY` line plus a structural test that pins it.
- **Evidence**: `scripts/Dockerfile.migrate:12`; `git show 1ed63958:docs/roadmap/features/224-private-by-default-templates/implementation-spec.md` lines 2884-2887 (D-2).
- **Rule it implies**: When a shared script gains a new file dependency, list every image or deploy artifact that COPYs that script in the step's Files, and add a test that asserts the COPY.

### 2026-11-04 — private-by-default-enforce-contract — assumption
- **Mistake**: The design asserted that the new raising `owner_metadata` calls in the live-loop drains "sit under the per-pair `try`" (design.md §2 rows #4-#6), citing a line range rather than reading the `try`'s extent. It wraps only `_eval_pair`; the drains run from the record-building loop with only the cycle-level `except` above them, so one ownerless strategy would have aborted every owner's cycle. The claim survived three design rounds (the round-2 adversary even marked it "adv2-verified") and was found at /sdd-spec, then confirmed by the impl-spec review. A second instance of the same class, the template-sweep meta built before the per-intent `try` (so a raise would skip `schedule.advance`), was found by the round-3 adversary.
- **Evidence**: `context.md` Session 2026-10-10 sdd-spec ("Spec-time correction to design.md §2 rows #4-#6") and Session 2026-10-11 sdd-review impl-spec ("Flagged correction CONFIRMED"); `git show 1ed63958:docs/roadmap/features/225-private-by-default-enforce-contract/design.md` §2 table row #4 ("adv2-verified") and "Round-3 adversary fixes" B (lines 254-257); context.md 2026-10-10 sdd-spec (lines 122-125) and 2026-10-11 impl-spec review (132-133); `services/xstockstrat-analysis/app/engine/live_loop.py:325-328,370-382`.
- **Rule it implies**: When converting a fail-open default into a raising helper, open each call site and read the actual `try`/`except` extent (not a cited line range); require a test where an ownerless unit is skipped and the next unit in the same cycle is still processed (and any bookkeeping such as `schedule.advance` still runs).
### 2026-11-04 — private-by-default-enforce-contract — migration
- **Mistake**: Contract migrations were designed with raising down-files and a dirty-recovery guard whose floor was first specified as "the lowest contract version". golang-migrate marks a version dirty before it runs a down, so a refused down lands dirty at the expand version (26 / 13), below that floor; `db-migrate.sh` then ran `force 0` and replayed non-idempotent pre-224 up-files (a wedge), and `psql -f` exit checks were vacuous without `ON_ERROR_STOP`. The operator's literal wording and round-1 draft both missed that the refusal itself manufactures the dirty state; the adversary caught it in rounds 1-2.
- **Evidence**: `context.md` Sessions 2026-10-09 (round-1 adversary item 1) and 2026-10-10 (round-2 open item 1); `git show 1ed63958:docs/roadmap/features/225-private-by-default-enforce-contract/design.md` §6 and "Rejected Alternatives"; `scripts/migration-dirty-guard.sh`; `docs/reports/2026-10-07-db-migrate-dirty-recovery-replay-unsafe-defect.md`.
- **Rule it implies**: Any migration whose down intentionally refuses must ship with (a) a dirty-recovery guard whose floor is the contract's `contract-of` expand version, recovering via raw `migrate force <n-1>` (never `force 0`, never `db-migrate.sh force`), (b) an end-to-end rerun case driving `goto` -> refused -> `up` refused -> `force` -> `up` clean, and (c) the adjacency convention (contract directly follows its expand file) documented.
### 2026-11-04 — private-by-default-enforce-contract — assumption
- **Mistake**: An acceptance scenario's Then asserted persisted state that does not exist: AC-17 said the order snapshot is "stored marked degraded", but `order_snapshots` has no degraded column and the `degraded` flag only selects a ledger event. The claim passed two product-spec reviews, three design rounds, spec and execution (the shipped test asserted less than the Then), and surfaced only when C-16 promotion diffed each Then against its test. A verbatim promotion would have made a durable rule claim more than the code guarantees.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/225-private-by-default-enforce-contract/implementation-spec.md` Deviation Log "Step 19 — C-16 promotion: `@AC-17` not promoted" (lines ~1368-1380); `services/xstockstrat-analysis/app/engine/pnl_pattern_consumer.py:244`; `services/xstockstrat-analysis/tests/test_owner_header_guard.py::test_ac17_ownerless_order_event_issues_no_owner_scoped_call`.
- **Rule it implies**: When a Then names a persisted marker/state ("stored marked X"), grep the schema or emitter for it at /sdd-story or /sdd-review time; and at promotion always diff every Then against the shipped test and hold out or reword any scenario that claims more than the test asserts.

### 2026-11-04 — fix-opportunities-read-hangs — assumption
- **Mistake**: A request path (agent -> analysis -> marketdata/DB) shipped with no deadline at any hop and with errors discarded (`trades, _ = ...GetLatestTradesMulti`, per-symbol fallback and prevClose errors dropped), so a staging hang logged nothing and the stalling dependency (saturated DB vs Alpaca) was still unconfirmed after six design rounds. The same class recurred: 227 itself found ~69 agent call sites with no `timeout=` and a no-deadline `GetConfig` (`client.py:1751`), which spawned 247-fix-agent-getconfig-deadline and 273-fix-agent-client-deadlines.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/227-fix-opportunities-read-hangs/recon.md` lines 23-29, 64-76, 159-161; `git show 1ed63958:docs/roadmap/features/227-fix-opportunities-read-hangs/product-spec.md` lines 29-36; `docs/context-constitution-findings.md:57`.
- **Rule it implies**: Every outbound RPC/DB await on a request path needs a deadline nested inside its caller's, and no error may be dropped with `_` without a log line (symbol count + path taken). Review/recon should grep new request-path code for `, _ =` and for gRPC/asyncpg calls without `timeout=`; proposed Constitution check: "bounded and observable on every hop".

### 2026-11-04 — fix-indicators-sandbox-matrix — scope-creep
- **Mistake**: The `/sdd-triage` Track C product-spec template (`.claude/skills/sdd-triage/reference/track-c-sdd.md`) has no `## Consumer Surface(s)` section, so a Track C spec built from it fails C-14 at `/sdd-review` (first pass FAIL for feature 228, fixed by hand). The gate and the template drifted apart, and it still holds at 1ed63958, so every future Track C spec will hit it.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/228-fix-indicators-sandbox-matrix/context.md` session 2026-10-15 (sdd-review product-spec first pass); `grep -c "Consumer Surface" .claude/skills/sdd-triage/reference/track-c-sdd.md` is 0.
- **Rule it implies**: When a Constitution gate adds a required spec section (C-14), update every spec template that generates specs (`/sdd-story` and the `/sdd-triage` Track C reference) in the same change.

### 2026-11-04 — fix-book-portfolio-page — assumption
- **Mistake**: An outbound gRPC call in a user-facing request path had no deadline and the singleflight closure ran on the first caller's context, so a slow dependency made the page spin forever while every component reported HEALTHY (the UI query neither resolved nor errored; MCP `get_positions` timed out at 60s). It is the same hang class feature 227 had fixed one hop away, and 229's own design still found sibling no-deadline calls (portfolio ledger `QueryEvents`, notify `EmitAlert`) left open.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/229-fix-book-portfolio-page/product-spec.md` lines 39-43; `git show 1ed63958:docs/roadmap/features/229-fix-book-portfolio-page/recon.md` lines 35-36 ("No per-call deadline exists anywhere in the service package"); `design.md` Open Risks (the "Other portfolio calls still have no deadline" bullet).
- **Rule it implies**: when fixing a missing-deadline hang, audit every outbound call in the same service package and detach singleflight closures from the first caller's ctx; a service with no per-call deadline anywhere is a class-level defect (candidate review check for new outbound gRPC calls).

### 2026-11-04 — fix-book-portfolio-page — config
- **Mistake**: `marketdata.retention.quotes_days` was documented in CLAUDE.md as a retention key but read by no code, so `marketdata.quotes` grew unbounded (warm poller every 30s; recon/design estimated ~142 days and ~3,400 chunks per unbounded read on staging, never measured live) until reads starved the 2-connection pool. `marketdata.retention.ohlcv_years` is still documented-but-dead.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/229-fix-book-portfolio-page/recon.md` lines 147-150, 162; `services/xstockstrat-marketdata/docs/context-constitution-findings.md:28`; `services/xstockstrat-marketdata/CLAUDE.md:107-108`.
- **Rule it implies**: any append-only hypertable needs a live retention mechanism (or an explicit tracked gap); a documented "intended" config key with no reader is a latent defect and should be flagged in the owning service's findings, not just labelled "not yet implemented".

### 2026-11-04 — offline-account-full-pnl — assumption
- **Mistake**: The feature-142 rule (a Go `[]byte` argument is `bytea` under `QueryExecModeExec`, so JSON must be bound as `string`) existed in the ledger but was not applied to a brand-new JSONB write: `UpsertOfflineRealized` bound `recent_fills` as `[]byte` into a JSONB column (the pre-fix SQL had no `$8::jsonb`; the fix added the string bind and the cast together, context.md:1084,1091). It passed 5 design rounds, 28 steps, the impl-spec review and CI, because pgxmock cannot model exec mode and the new tests pinned `[]byte` as the expected bind. Staging (portfolio is on the PgBouncer path) failed every offline recompute with SQLSTATE 22P02 and lost the entire state row (realized, fees, carry, fills), surfacing only as a wrong Day P&L.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/240-offline-account-full-pnl/context.md` lines 1074-1092 (staging smoke, deployment `942f5f8d`); fix at `services/xstockstrat-portfolio/internal/repository/portfolio_repo.go:484-494` and pinned in `services/xstockstrat-portfolio/internal/repository/offline_realized_test.go:19` (`$8::jsonb`, string bind). First occurrence: fails.md:1978 (feature 142); that entry's additional lesson that a `::jsonb` cast alone does not override the `[]byte` wire OID is at fails.md:1987.
- **Rule it implies**: Any new Go repo write that binds JSON/JSONB on a `DB_PGBOUNCER` service must bind a `string`, and its mock test must assert the string bind type rather than echo `[]byte`; treat a mock-only green as insufficient proof for driver-mode behaviour and require a staging smoke of the first write. Propose adding this to root PLAT-7 so a spec step that adds a jsonb column names the bind type.

### 2026-11-04 — offline-account-full-pnl — assumption
- **Mistake**: Design recon scanned durable business rules at /sdd-design time; feature 231 then merged before /sdd-spec and added durable rules (`@AC-6`, `@AC-14` of `fix-after-hours-positions-priced.feature`) that directly contradicted FR-5 for offline positions once migration 017's `source` backfill routed every offline position through the new valuation step. Re-anchoring line numbers (the existing lesson) was not enough; the behavioural conflict was caught only because the spec author read the merged `markOf` code, and it required an operator C-16 decision (D-1) that gated Step 19.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/240-offline-account-full-pnl/context.md` lines 304-343 (sdd-spec session, "New design gap, escalated, not guessed (P-03): D-1") and 359-373 (D-1 decision); `services/xstockstrat-portfolio/acceptance/fix-after-hours-positions-priced.feature` (`@feature-240` edits).
- **Rule it implies**: At /sdd-spec, when a sibling feature merged after /sdd-design, re-run the C-16 durable-rule scan (not just citation re-anchoring) against that sibling's new/changed suites and record any CHANGE that needs sign-off before the affected step; see fails.md:2293 for the citation-drift half of the same gap.

### 2026-11-04 — fix-config-audit-author-spoof — assumption
- **Mistake**: The Track C product-spec template emits no `## Functional Requirements` section and no `@FR-N` tags, yet C-15 requires both, so a triaged bug's first `/sdd-review product-spec` warns on it (here: 8-9 warnings, FR-1..FR-4 added by hand) and the gap was only noted in context.md, not fixed upstream. `track-c-sdd.md` still has no FR content.
- **Evidence**: `.claude/skills/sdd-triage/reference/track-c-sdd.md:100-125`; `docs/sdd/constitution.md` C-15; `git show 1ed63958:docs/roadmap/features/241-fix-config-audit-author-spoof/context.md:98-110`.
- **Rule it implies**: Add an FR section and `@FR` tagging to the Track C product-spec/acceptance templates so triaged bugs pass C-15 at the first review.

### 2026-11-04 — fix-push-untargeted-broadcast — assumption
- **Mistake**: /sdd-spec noted that notify's `tsconfig.json` includes tests, so a required 3rd `AdminDirectory` constructor argument forces every `new StubbedDispatcher(...)` in `webPush.test.ts` to change, yet it still split the signature change (Step 7) and the test-site edits (Step 8) into separate steps. At execute time Step 7 could not pass its own `pnpm run build`; the operator had to choose Option B (one commit, Steps 7+8 merged, one red->green on Step 8's tests).
- **Evidence**: `git show 1ed63958:docs/roadmap/features/242-fix-push-untargeted-broadcast/context.md` lines 222-224 (spec session) and 472-474; `git show 1ed63958:docs/roadmap/features/242-fix-push-untargeted-broadcast/implementation-spec.md` lines 828-840 (RED `TS2554` x17; `tests 61, pass 53, fail 8`).
- **Rule it implies**: In a package whose `tsc` build compiles tests, a step that changes a signature, constructor or required argument must include every test call-site edit in the same step; /sdd-spec should grep the call sites and fold them in instead of sequencing production and test steps separately.

### 2026-11-04 — fix-python-config-stored-zero — assumption
- **Mistake**: The product spec's FR-3 inventory of trap-dependent call sites was built by hand from the defect report's static grep and was incomplete in both product-spec reviews (8 warnings, then 6). Each review moved further keys into FR-3, and recon separately found unclassified honour reads that no digest listed (`scoring.sharpe_weight`/`drawdown_weight`/`win_rate_weight`, recon.md:120). The final classification was 34 clamp keys plus 36 honour keys in analysis alone. Only an exhaustive per-call-site classification closed it.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/244-fix-python-config-stored-zero/context.md` lines 44-50 and 96-104 (review warnings on FR-3 inventory); `git show 1ed63958:docs/roadmap/features/244-fix-python-config-stored-zero/recon.md` line 120 (honour reads, not missed clamps); the sets in `services/xstockstrat-analysis/tests/test_config_read_classification.py`.
- **Rule it implies**: A hand-written or recon-written inventory is not enough for an "every call site" fix; freeze the classification in an executable check (see the AST-guard insight above). Note: the requirement that recon write every `get_int`/`get_float`/`get_str` site as FR-3 or honour was added by the product-spec RE-REVIEW (`git show 1ed63958:docs/roadmap/features/244-fix-python-config-stored-zero/context.md` lines 102-103; landed at `product-spec.md` 155-156), not by the operator decision (old context.md@1ed63958:88 only says every trap-relying site gets a clamp), and recon still needed a re-grep (recon.md:120).

### 2026-11-04 — fix-python-config-stored-zero — config
- **Mistake**: Seeded config descriptions in migrations embedded the reader mechanism ("0 is not honored - reads as the 0.3 default (get_float)", "get_int zero-trap collapses it", "get_int, max(1,...)"). When the reader changed they became false, `/config-ui` kept showing them (`NamespaceEditor.tsx:71-76`), and applied migrations 027/028 are immutable (F-01), so a separate description-only migration with `description = <exact old text>` guards and a test that its WHERE text appears verbatim in 027/028 was needed.
- **Evidence**: `services/xstockstrat-config/migrations/032_analysis_zero_trap_descriptions.up.sql`; `services/xstockstrat-config/src/__tests__/zeroTrapDescriptionMigration.test.ts`; `git show 1ed63958:docs/roadmap/features/244-fix-python-config-stored-zero/product-spec.md` lines 86-92 and `design.md` line 199 (rejected "no corrective migration").
- **Rule it implies**: Describe a seeded key's operator-visible effect, not the reader mechanism or function name. (Inference from this feature's cost; no source states it. recon.md:204-205 cites 029 and 016 only as the template for the UPDATE-style SQL of a description-only migration, and recon did not open 016.)

### 2026-11-04 — fix-screener-symbol-isolation — assumption
- **Mistake**: The design's round 2 asserted that logging the degraded scan at ERROR "keeps the error-rate signal" after converting a whole-RPC failure into an OK response. Round 2's adversary disproved it by reading `alert-rules.yaml`: `xstk-error-rate-high` keys on `rpc_server_duration_milliseconds_count`, which feature 250 records as not emitted, and no service exports logs. A claim about alerting coverage had been made without reading the rule or checking the series exists.
- **Evidence**: `packages/otel/alerts/alert-rules.yaml:26-45`; `git show 1ed63958:docs/roadmap/features/245-fix-screener-symbol-isolation/design.md` § Chosen Approach item 5 (retraction (a)-(d)) and § Rejected Alternatives (LogQL rule, metrics counter, span-event alerting).
- **Rule it implies**: any fix that turns a hard failure into a degraded success must name the alert/series that previously caught it and verify that series exists today (read the rule); if it does not, record the lost signal and name a follow-up feature (C-14) instead of claiming the log covers it. Related family (not a duplicate): fails.md:1615-1618 (feature 140), a silent degradation fallback must escalate/alert when its trigger rate is sustained.

### 2026-11-04 — fix-fundsignal-neutral-score — assumption
- **Mistake**: Recurrence of fails.md:3037 (251-fix-getpnl-source-service: "Debate rounds 6-8 read a stale read-only checkout", same rule) with three further instances inside one feature, across three different phases: design rounds 1-3 read the harness tree and claimed missing FRs / `draft` status (all retracted); the impl-spec review read HEAD `38ce1789`, before the gate-write commit `66fb979a`, and returned three C-15 FAILs that cleared at tip `c98b2d91`; and the scenario-promoter read `acceptance.feature` from the working tree and recorded that it did not verify the copy matched the branch. The distinct angle: the failure is not limited to debate rounds, so the 251 rule (refresh before each debate round) did not cover review or promotion agents.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/246-fix-fundsignal-neutral-score/context.md` lines 149-157 (r1-r3 retraction, re-baselined on `origin/feature/...` 14e9244d), 473-482 (impl-spec review FAILs from the stale checkout) and 634 (promoter working-tree read); `fails.md:3037`.
- **Rule it implies**: every SDD agent that consumes artifacts (design, spec review, scenario promotion), not only debate rounds, reads from `origin/feature/<slug>` via `git show` (or `main-dev` if absent) and states the SHA it read; a "missing" or "drifted" finding is re-checked at the branch tip before it is accepted. Extends fails.md:3037.

### 2026-11-04 — fix-fundsignal-neutral-score — duplication
- **Mistake**: Feature 144's neutral-0.5 sweep honoured fails.md:1815 ("fix or explicitly file each sibling") by recording the producer twin only as prose, "left unfixed ... flagged as a candidate follow-up", in a Gotchas bullet of the analysis context-constitution, with a line anchor (`fundsignal_loop.py:294`) that later drifted to `:432`. The twin shipped fabricated 0.5 signals until a defect report dated 2026-10-19 (about eight weeks after the 144 ledger entry of 2026-08-26) sourced from that bullet started this feature. Inference: no tracked owner (defect report or feature) existed for it in between; none is cited in the 144 entry or the bullet.
- **Evidence**: `fails.md:1815-1821` (144 entry, "still-unfixed `fundsignal_loop.py:294`"); `git show 1ed63958:docs/roadmap/features/246-fix-fundsignal-neutral-score/context.md` lines 7-10 (triage sources the bug from the 144 Gotchas bullet); `git show 1ed63958:docs/roadmap/features/246-fix-fundsignal-neutral-score/implementation-spec.md` lines 382-383 (the pre-fix "left unfixed" wording).
- **Rule it implies**: "explicitly file" in a sibling sweep means a tracked defect report with a `.status` sidecar (or a feature), named in the fixing feature's context.md; a prose Gotchas bullet with a line anchor is not an owner. Strengthens fails.md:1820.

### 2026-11-04 — fix-agent-getconfig-deadline — duplication
- **Mistake**: The implementation spec's Step 5 Evidence asserted "No existing report covers these follow-ups" after a clean dedup search (`grep -rln "register_oauth_client\|get_config(" docs/reports/*.md` with no hits, plus `ls docs/reports | grep -i "snapshot\|dcr\|fail-closed"`), and planned a third defect report (`agent-rpc-deadlines`). It was wrong: `docs/reports/2026-10-21-agent-client-deadlines-defect.md` (sidecar `triaged`, `ref: feature:273-fix-agent-client-deadlines`) already covered every agent -> backend RPC except `get_config_value`. The search missed it because the report states coverage at class/stub level ("every other agent -> backend RPC"; `stub.GetConfig(`), which a case-sensitive helper-name grep (`get_config(`) does not match. It was Recorded 2026-10-21, the same day as the spec, so whether it existed at spec time is unrecorded. It surfaced only at execute-time discovery and needed a binding operator decision (Option A), a revised Verification and an out-of-Files cross-reference edit.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/247-fix-agent-getconfig-deadline/implementation-spec.md` lines 522-523 (the clean spec-time grep) and Deviation Log "Step 5 (2026-10-29)" (lines 666-680); `git show 1ed63958:docs/roadmap/features/247-fix-agent-getconfig-deadline/design.md` section 4(c) (lines 74-77); `docs/reports/2026-10-21-agent-client-deadlines-defect.md` lines 3, 9, 66.
- **Rule it implies**: Before a design or spec materializes a follow-up defect report, dedup-grep `docs/reports/*.md` and `*.status` (open/triaged) and in-flight feature directories by RPC/stub name (e.g. `GetConfig`, case-insensitive) and class-level phrasing, not only helper-function names, and re-run the same grep at execute time before creating the file.

### 2026-11-04 — fix-ledger-trimmed-notify-payload — assumption
- **Mistake**: Stale input from the `sdd-batch-execute` launcher hit seven sessions of one feature. In Steps 6, 7, 8, 9 and 11 its discovery digest said earlier steps were missing because it had read a stale tree. In Steps 1 and 2 the task prompt itself carried stale titles ("252 and 243", "config `032`") that the re-spec'd implementation-spec had since superseded (it wanted a 244 row and `033`). Each time the branch tip had the steps `done` and the spec was right. Acting on the digest or prompt would have re-run or re-planned finished steps or used the wrong migration number; the executor caught it only by re-reading the branch and the spec.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/248-fix-ledger-trimmed-notify-payload/context.md:373-374,391-392,539-541,599-601,629-631,653-655,736-738`. Related, different feature: `docs/roadmap/ledger/fails.md:3037` (design rounds reading a stale checkout).
- **Rule it implies**: A launcher digest or task-prompt title is a hint, not evidence. Before treating a step as missing or blocked, the executor re-reads `status` and the step list at `origin/feature/<slug>` tip, and the launcher refreshes its checkout to that tip before building the digest.

### 2026-11-04 — fix-ibkr-request-signing — config
- **Mistake**: The gitleaks lesson at `fails.md:2980-2989` ("never use a bare `paths` entry") was written for committed key PEMs and leaves no route for generated fixture data. Feature 249's generated `vectors.json` (fake OAuth tokens, signatures and an encrypted test secret) trips default rules that a key-body regex cannot cover. The spec scoped only two PEM line regexes, so the gap surfaced at execute (Step 1) and needed an operator decision.
- **Evidence**: `docs/roadmap/features/249-fix-ibkr-request-signing/implementation-spec.md:1190-1197` (Deviation Log, Step 1; `git show 1ed63958:` that path); `.gitleaks.toml:34-46`; refines `fails.md:2980-2989`.
- **Rule it implies**: Key material is allowlisted by a unique key-body regex. Generated test data holding only fake secrets may take an exact-file `paths` entry (never a directory or glob), with the comment naming the generator and stating it holds no real secrets, and a check that a fresh key dropped in the same directory is still detected (`gitleaks dir`, exit 1). Scope the allowlist in the spec's Files for the step that generates the fixture.

### 2026-11-04 — fix-otel-metrics-logs-gap — assumption
- **Mistake**: Second recurrence of the `fails.md:138` family (079-remove-mcp-sse-transport: a gate on documentation vocabulary fails on the prose that must keep using that vocabulary; gate on symbols, run the grep gate against the intended post-change tree). Here a vocabulary-denylist doc guard (generic Part 2 token `metrics.{0,12}logs`) was designed without testing the literals the feature itself must write. The follow-up cite `docs/roadmap/features/274-otel-metrics-logs-export/` and the OTEL-2 retired marker's defect basename both contain `metrics-logs`; both were caught only by two spec re-reviews (2026-10-23). A third instance slipped to execute: the Step 9 Teardown refresh stamp "metrics/logs rows narrowed or resolved" tripped the guard's first real-tree run in Step 11 (8 green cases failed on that one hit), forcing an out-of-Files edit (Deviation 3).
- **Evidence**: `docs/roadmap/ledger/fails.md:138` (079 entry); `git show 1ed63958:docs/roadmap/features/250-fix-otel-metrics-logs-gap/context.md` lines 245-257 (P-0 re-reviews) and 410 (Deviation 3); `git show 1ed63958:docs/roadmap/features/250-fix-otel-metrics-logs-gap/implementation-spec.md` lines 1032-1040.
- **Rule it implies**: Candidate for promotion to a Constitution rule (second recurrence): a gate that bans vocabulary in prose must be run against the intended post-change tree before adoption, and every literal the feature itself must write (follow-up slugs/paths, cites, Teardown stamps, retired markers) goes into the guard's green fixtures or strip-list at spec time; prefer gating on symbols or structured fields over documentation vocabulary.

### 2026-11-04 — fix-getpnl-source-service — scope-creep
- **Mistake**: A full 9-round design made the ledger a fix site for keyset paging (new `queryEventsPage.ts`, cursor on `(recorded_at, event_id)`, a `ledger-pg-test` CI job, a 252 test-file reconciliation) for a defect that a sibling feature was already triaged to own: 257 `fix-ledger-query-pagination` (triaged 2026-10-21 from debt-radar D-13/D-27/D-46) shipped a `sequence`-token keyset and `ledger-db-test` instead. 251's design.md never mentions 257 (it cites only 252), the design explicitly rejected a sequence-only keyset, and at execute time Steps 1-3 were `superseded`, AC-12/AC-13 were re-pointed at 257's tests and AC-9/AC-12 wording had to be amended. 257's own triage had already recorded the coupling ("must merge before or together with 251"). 257's triage asked that a pointer to the constraint be appended to 251's context.md "when 251 is next touched" (`docs/roadmap/features/257-fix-ledger-query-pagination/context.md:23`), but 251's context first mentions 257 only at its 2026-10-30 re-spec (old context.md@1ed63958:688), after the design rounds, so the hand-off was not made before design. Inference: whether 257 was otherwise visible to 251's design rounds is not recorded.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/251-fix-getpnl-source-service/design.md` §1 and Rejected Alternatives (lines 22-54, 244-245); `git show 1ed63958:docs/roadmap/features/251-fix-getpnl-source-service/implementation-spec.md` lines 11-22 (Re-spec 2026-10-30); `docs/roadmap/features/257-fix-ledger-query-pagination/context.md:19-24`; `docs/roadmap/features/merge-order.md:81`.
- **Rule it implies**: Before a design makes another service a fix site for a latent gap, list the in-flight features that own that gap (feature-overlap scan on the gap, not just the files) and depend on them via a hard merge-order row instead of designing a parallel fix; redesign only the consuming side.

### 2026-11-04 — fix-getpnl-source-service — assumption
- **Mistake**: C-16 promotion was declared "verbatim" but the written suites dropped the `Examples:` tables of all four Scenario Outlines (portfolio @AC-7, @AC-8, @AC-16; trading @AC-10), though the recorded promotion plan said "including its Examples table". The promoted outlines now carry placeholders (`<code>`, `<replay>`, `<fills>`, `<broker_status>`) with no values, so as standing business rules they assert nothing concrete. No check caught it; found at archive-drafting time by diffing the suites against the source `acceptance.feature`; these are the only suites under `services/*/acceptance` and `platform.feature` whose Scenario Outline and Examples counts disagree.
- **Evidence**: `services/xstockstrat-portfolio/acceptance/fix-getpnl-source-service.feature` (outlines at lines 53, 60, 97; no `Examples:`), `services/xstockstrat-trading/acceptance/fix-getpnl-source-service.feature:4-11`; source `docs/roadmap/features/251-fix-getpnl-source-service/acceptance.feature:75-78, 86-90, 108-111, 156-159`; plan text in old context.md@1ed63958:805-817 (written once as prose summaries, not copied blocks).
- **Rule it implies**: After any scenario promotion, mechanically verify before commit that (a) every `Scenario Outline` has an `Examples:` block and (b) each promoted scenario body, tags aside, is byte-identical to the source; a promotion plan that summarizes scenarios in prose invites this and should carry the exact blocks.

### 2026-11-04 — fix-identity-ledger-test-suites — assumption
- **Mistake**: All four Node leaves ran `c8 … --lines 40` with no `--check-coverage`, and docs (root `CLAUDE.md`, `ci-overview.md`, `lang-node.md`, `spec-template.md`) said the 40% threshold was enforced. c8 evaluates thresholds only when `checkCoverage` is set (c8 10.1.3 `lib/commands/report.js:43`; `lib/parse-args.js:85-86` defaults it false; both re-verified at execute Step 6), so a zero-file run exited 0 (the symptom was logged at `fails.md:1942-1948` without the cause) and a promoted scenario clause "the 40 percent threshold still passes" held vacuously. Even `c8 check-coverage` passes an empty coverage map, because `'Unknown' < 40` is false (`check-coverage.js:56-59`; cited at design (design.md@1ed63958:85,208) and restated at spec (implementation-spec.md@1ed63958:231) but never shown verified, not in the mediator's re-verified list (design.md@1ed63958:238-245); source-quoted, not re-verifiable at archive, no node_modules). It also prints its aggregate only on a miss and builds its Report without `excludeNodeModules`/`excludeAfterRemap`/`allowExternal`/`src` (`check-coverage.js:22-34,58-66`; impl-spec-review-verified only), so its aggregate can differ from the table and is read by forcing a miss with `--lines 101`.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/252-fix-identity-ledger-test-suites/recon.md` lines 193-198; `git show 1ed63958:docs/roadmap/features/252-fix-identity-ledger-test-suites/context.md` line 297 (enforcement facts re-verified in teardown); `docs/reports/2026-10-28-node-leaf-c8-check-coverage-unenforced-defect.md` (status `open`); `docs/patterns/ci-overview.md:18` (now "declared, not enforced").
- **Rule it implies**: A coverage threshold is evidence only if enforced by an explicit flag. Verify with an explicit `pnpm exec c8 check-coverage --lines N` (its default is 90) run immediately after the wrapped run (it reads `coverage/tmp`, cleaned only before a wrapped run) and never with `--all`/`--src`/`--allowExternal`, a numeric All-files `% Lines` >= N (record the `--lines 101` forced-miss aggregate beside the table's), and non-zero rows for the impl modules; grep doc claims of "enforced" against the actual script flags before restating them. Reinforces C-01; no new ID.

### 2026-11-04 — fix-identity-ledger-test-suites — assumption
- **Mistake**: The batch C-16 promotion plan said its ready-to-write blocks were "verbatim from its reviewed acceptance.feature" but carried the pre-amendment wording for AC-1/AC-4/AC-5 and omitted AC-6, because it was computed before the feature's own C-15 requirement amendment (Step 1) was reflected. Written as-is, durable suites would have encoded a vacuous AC-4 clause and the line-number-anchored AC-1, and left AC-6 unpromoted. The executor caught it only by diffing plan against the current file.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/252-fix-identity-ledger-test-suites/context.md` lines 307-393 (plan at 309-388; deviation recorded at 393); resulting suites: `docs/sdd/business-rules/platform.feature:533,546,555,567`, `services/xstockstrat-identity/acceptance/fix-identity-ledger-test-suites.feature:4`.
- **Rule it implies**: When an SDD feature amends its own scenarios during execute (design makes this routine via the C-15 requirement amendment), generate or re-verify the promotion plan against the branch-authoritative, post-amendment `acceptance.feature` and diff every block (and the `@AC-*` count) before writing to the durable suites. Reinforces C-15/C-16; no new ID.

### 2026-11-04 — fix-edgar-companyfacts-decode — assumption
- **Mistake**: A typed field (`companyFacts.CIK json.Number`) was declared on an external-vendor decode struct although nothing read it, and every test fixture mirrored a single JSON type (numeric `cik`). SEC serves the same field as a zero-padded string for some filers, so the whole companyfacts document failed to decode for CRCL/ELWT/PSKY/RDDT; only a real staging backfill (job `8de93c4c`) exposed it.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/253-fix-edgar-companyfacts-decode/implementation-spec.md` lines 76-78, 114; `services/xstockstrat-marketdata/internal/edgar/edgar_client.go:104-107` (field removed); `services/xstockstrat-marketdata/internal/edgar/edgar_client_test.go:424`.
- **Rule it implies**: Decode structs for third-party payloads declare only the fields code reads (unmapped keys are free in `encoding/json`); where a read field has a loose vendor type, test both JSON forms rather than the one the fixture author happened to copy.

### 2026-11-04 — fix-marketdata-secret-exposure — assumption
- **Mistake**: Recurrence of `fails.md:2668-2671` (188), with a new twist: design AND the operator pre-committed at the 2026-10-22 gate to promote "alongside" the old scenario and "never rewrite" it, a premise copied from the archiver's rule that recon stated in passing (recon.md: "The archiver never rewrites a promoted scenario", while leaving the form open). The change was a TIGHTENING (config feature-147 `@AC-4`: header-only caller gets plaintext, to header plus DNS SAN), so the additive form would have left a true-looking durable scenario beside the new SAN-requiring AC-3/AC-6. The planner flagged "CHANGES EXISTING RULE" but planned additive-only; the standing authorization auto-confirms promotion "unless it changes an existing @AC rule", which routed it to the operator, who amended the scenario in place 2026-10-29 (SAN precondition + `@feature-254` tag), overriding the earlier operator decision.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/254-fix-marketdata-secret-exposure/recon.md` line 106; `.../design.md` lines 119 and 165 (promote alongside, never rewrite); `git show 1ed63958:docs/roadmap/features/254-fix-marketdata-secret-exposure/context.md` lines 227-230 (operator gate), 351-352 and 408 (standing authorization), 616 (planner note), 626 (amendment); resulting scenario `services/xstockstrat-config/acceptance/config-secrets-and-scoping.feature:42-47`.
- **Rule it implies**: Do not carry the archiver's no-rewrite rule into a design's promotion form for a C-16 CHANGE; for a tightening the design's Business Rules Touched should say "amend the existing scenario's preconditions in place (plus a `@feature-NNN` tag)", not "alongside, never rewrite". Extends `fails.md:2668-2671` (edit or retire the superseded scenario in the same launch step); a second occurrence (design time here, launch time in 188) strengthens 188's C-16 launch-checklist proposal and is a constitution candidate under the ledger's recurring-fails rule.

### 2026-11-04 — fix-marketdata-secret-exposure — assumption
- **Mistake**: The design rejected a third inline copy of the shared mTLS PKI test helpers on the ground that `mintLeaf` exceeds the jscpd 100-token floor (`.jscpd.json` `minTokens`). `.jscpd.json` ignores `**/__tests__/**`, `**/*.test.ts` and `**/*_test.go`, so jscpd never scans those files: the tool gate it cited cannot catch test-helper duplication. The spec repeated it for the Go `assertNoKeyLeak` helper ("below the jscpd floor", `.jscpd.json:22` ignores `**/*_test.go`), so it occurred twice. `docs/patterns/dry-guard-rail.md:39,75` already documents the test exclusion: the design did not read the documented rule. The extraction was still right, but it was justified only by C-18 (design.md@1ed63958:153), not by the jscpd gate; the dry-reviewer subagent is the review tool that would catch it.
- **Evidence**: `.jscpd.json` ignore list (`**/*.test.ts`, `**/__tests__/**`, `**/*_test.go`); `git show 1ed63958:docs/roadmap/features/254-fix-marketdata-secret-exposure/design.md` line 127 (the cited ground) and `.../implementation-spec.md` lines 661-667 (Step 4: "`.jscpd.json` ignores `**/__tests__/**`, so the three touched test files are never scanned") and 233-234 (the Go repeat); `docs/patterns/dry-guard-rail.md:39,75`.
- **Rule it implies**: Do not cite jscpd (or the pre-commit duplication hook) as the gate for duplicated TEST code; it excludes test files by design. Justify test-helper extraction by C-18 and the `dry-reviewer` semantic pass, and expect no automated backstop for test duplication.

### 2026-11-04 — fix-marketdata-fundamentals-cache — assumption
- **Mistake**: A known-unproven gate was re-described as CI-covered at integration time. The /sdd-spec session had already written that the env-gated live-DB test (`t.Skip` when `DATABASE_URL` is unset, no build tag) "skips in CI" (old context.md@1ed63958:902), the impl-spec review made a live-DB run record in the step PR mandatory citing fails.md 2026-09-01 (:940), and Step 14 recorded SKIP and "run it against a migrated staging DB before launch" (:1228-1231). The ALL-DONE session then replaced all of that with "CI's database run is its first real proof" (:1440-1441), but the marketdata Go CI job runs a plain `go test ./...` with no `DATABASE_URL` and no Postgres service, so the test SKIPs in CI exactly as it did locally. The only CI-visible pin of the new SQL is a pgxmock regex on the SQL text: it pins the parenthesised seed predicate (it fails if the parentheses are dropped) but proves no runtime semantics: not the `$17::boolean` wire bind under `QueryExecModeExec`, not the COALESCE merge result, not the epoch read-back, not the timestamp/timestamptz comparison. No record was found that the test was ever run against a real database. Recurrence of fails.md:1991-2001 (feature 142); see also :1977-1989.
- **Evidence**: services/xstockstrat-marketdata/internal/repository/fundamentals_livedb_test.go:15-18 (skip); .github/workflows/ci.yml:287-301 (go test step, only `GOWORK=off`) with `DATABASE_URL` set only at :710 and :785 (migrator replay, ledger `test:db`); services/xstockstrat-marketdata/internal/repository/marketdata_repo_test.go:187-209 (regex-only pin, regex at :195); the misleading in-code claim at marketdata_repo_test.go:186 ("semantics are live-DB tested") while that test skips in CI; `git show 1ed63958:docs/roadmap/features/255-fix-marketdata-fundamentals-cache/context.md` lines 902, 940, 1228-1231 and 1440-1441.
- **Rule it implies**: before writing "CI will prove X" for an env-gated test, confirm the CI job actually provisions the gate (here `DATABASE_URL` plus a Postgres service); otherwise record the claim as unproven and require a named manual run record (command, DB, date) in the PR, or add the service to the job (precedent: .github/workflows/ci.yml:436-438 installs postgresql for the analysis `real_pg` tests, so the Go job could do the same). A SKIP is not evidence, and a comment or open thread that says "tested live" is not a record of a run. Relates to insights.md:1961-1963 (pgxmock text pins need a live-DB pairing).

### 2026-11-04 — fix-offline-book-consistency — assumption
- **Mistake**: A pre-launch data-remediation gate lived only as a design Open Risk and an implementation-spec "Dev smoke" bullet, with no acceptance scenario and no owning step: a read-only query for confirmed offline orders holding NaN/Inf fills (re-confirm any hits), and a count of `"event parked"` log lines after the first deploy. The feature was code-completed and auto-promoted to launched by the promote workflow (PR #1387) with neither recorded as run; the staging smoke covered only D-49 INVALID_ARGUMENT, healthy reads and no ERROR lines. Rows already holding NaN keep emitting NaN positions until re-confirmed. The promote path does not read the Dev smoke section, so this holds at SEV-2 as well as SEV-1.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/256-fix-offline-book-consistency/design.md` lines 252-253; `git show 1ed63958:docs/roadmap/features/256-fix-offline-book-consistency/implementation-spec.md` lines 1044-1052; old `context.md` (same commit) lines 1126-1139; feature.md Status History row 2026-10-31 `code-completed` to `launched` by CI workflow. Related, narrower entry: fails.md:641 (SEV-1 only).
- **Rule it implies**: A "re-confirm before launch" data-remediation or log-count gate must be a numbered step or an `@AC-*` scenario with a recorded result, or carry an explicit waiver in context.md before `code-completed`; a bullet in the impl-spec "Dev smoke" section is not enforced by auto-promotion at any severity.

### 2026-11-04 — fix-ledger-query-pagination — assumption
- **Mistake**: A paginated RPC pair was only half-implemented and each side trusted the other. The ledger emitted `next_page_token` but never read `page_token`; the consumer (`GetPnL`) looped on the token, treated a page error as end-of-data (`slog.Warn` + `break`) and returned the duplicated sum as success. Related: insights.md:3799 (the sibling zero-match-filter bug, 251, that masked it), fails.md:2783, :2844.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/257-fix-ledger-query-pagination/product-spec.md` lines 18-31, 63-67; shipped fix `services/xstockstrat-portfolio/internal/service/portfolio_service.go:738,922`; RED fake `services/xstockstrat-portfolio/internal/service/portfolio_pnl_paging_test.go:27-34` (`ignoreToken`, `pagingCallCap`).
- **Rule it implies**: Any consumer that loops on `next_page_token` fails closed (a page error or deadline is an error, never end-of-data) and rejects a token equal to the one it sent; its test runs against a fake that ignores the token. The server side gets its own test that follows the token to the last page.

### 2026-11-04 — fix-config-stream-resilience — assumption
- **Mistake**: The design round-2 proposal ported ledger's `EventNotifier` reconnect loop but changed the try boundary: `pool.connect()` sat outside `connectListener`'s try and the timer callback ended in `.catch(() => {})`. A reconnect attempt made while the DB was still down then threw out of the try, the catch swallowed it, and no further retry was ever scheduled, so one failed attempt during an outage permanently re-created the original bug (config change propagation silently stops). Only the adversary caught it; the reference (`eventNotifier.ts:82-114`@1ed63958; at HEAD `connect()` is `:89-127`, `scheduleReconnect` `:130-136`) keeps connect inside the try, reschedules from the catch, and clears the timer handle before reconnecting.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/258-fix-config-stream-resilience/design.md` lines 29-42, 53-57, 227-228; `git show 1ed63958:docs/roadmap/features/258-fix-config-stream-resilience/context.md` lines 92 and 242; shipped `services/xstockstrat-config/src/grpc/configServiceImpl.ts:188-233` (connect inside try, `scheduleReconnect` single timer).
- **Rule it implies**: When copying a reconnect or retry loop from a reference, copy its failure boundaries too. A `.catch(() => {})` on the retry timer is safe only if every failure path inside the retried function reschedules for itself. The test list must include "the reconnect attempt itself fails N times, then succeeds" (not just "the connection drops once"). No new ID.

### 2026-11-04 — fix-config-stream-resilience — assumption
- **Mistake**: The design made a real-Postgres check a required Verification gate for Step 1 (`pg_terminate_backend` on the LISTEN backend, to prove the pooled client emits `error`/`end` on a real drop) without naming an actor who could run it. /sdd-spec then hardened it to "It is never waived", and the impl-spec review made explicit that Step 1 could not be `done` until it passed, yet still no one could run it: the sdd-execute worktree could not start a database and the operator had "no way to run DB queries". Step 1 sat `blocked` with the PR merge held until the operator chose "B: Post-merge, unit-tested". The substitute (post-merge boot log plus a same-value staging write) never exercised the fault, so the design's own fork (b) trigger, a pooled client that fails to emit `error`/`end` on a half-open socket, was shipped as an accepted, unverified residual risk. Features 254 (Step 9) and 265 (Step 5) had already used the same post-deploy-check downgrade.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/258-fix-config-stream-resilience/design.md` lines 141-142, 191-193; `git show 1ed63958:docs/roadmap/features/258-fix-config-stream-resilience/implementation-spec.md` lines 816-843 (deviations; 821-822 cite the 254/265 precedent) and 830-832 ("cannot be marked `done` until this check has passed"); `git show 1ed63958:docs/roadmap/features/258-fix-config-stream-resilience/context.md` lines 333-335 ("never waived"), 369-370, 780-790, 792-798.
- **Related**: fails.md:1059-1092 (2026-08-13, fundamentals-provider-alternative: a spec'd verification needing Docker/DB access the execute environment lacked, closed by operator sign-off on narrower evidence). Same root; 258's new angle is that the gate was set at design, hardened twice (spec, impl-spec review) while still having no actor, and the substitute check could not reach the named fault.
- **Rule it implies**: A design "required verification" that needs a real database, a forced fault or prod access must name who can run it and where, confirmed at design time; hardening it to "never waived" without an actor only moves the failure to execute. If nobody can, either build the automated version in the feature (CI integration test) or pre-agree the downgrade and its residual-risk statement at the design gate. Reinforces P-03 and PLAT-N1; no new ID.

[DUP:fails.md:115-136] Ledger note (not a new entry): feature 258 is recurrence evidence for the 074 entry's "extend C-08" candidate. Under the pre-252 runner `LedgerServiceImpl` could not load (TS constructor parameter property under `node --experimental-strip-types`, swallowed import), so every ledger case was a silent no-op for ~3 months after 074's config-only fix; 258's own sdd-spec first remedy ("Node 24 precondition") repeated the misdiagnosis until the impl-spec review caught it. Evidence: `git show 1ed63958:docs/roadmap/features/258-fix-config-stream-resilience/implementation-spec.md` lines 64-75; `git show 1ed63958:docs/roadmap/features/258-fix-config-stream-resilience/context.md` lines 352-363.

### 2026-11-04 — fix-python-loop-supervision — assumption
- **Mistake**: A design round reset a stuck-event escalation counter "on any successful `process_event`". Ledger `StreamEvents` replay is inclusive of `from_sequence`, and the consumer reconnects from its own cursor, so the first row after every reconnect is the already-processed cursor row. It takes the `sequence <= cursor` early return, which counts as a success, and zeroes the counter on every reconnect. The ERROR escalation would never fire and a stalled event would stay a WARNING forever, the same silent-degradation shape as fails.md:1616-1618. Caught by the round-2 adversary from the code, not by a test.
- **Evidence**: `services/xstockstrat-ledger/src/grpc/ledgerServiceImpl.ts:254-255,314-321`; `services/xstockstrat-analysis/app/engine/pnl_pattern_consumer.py:190-192`; `git show 1ed63958:docs/roadmap/features/259-fix-python-loop-supervision/context.md` lines 87 and 512; `git show 1ed63958:docs/roadmap/features/259-fix-python-loop-supervision/design.md` lines 50-53 and 112.
- **Nearest prior entry**: insights.md:1970 (feature 042: "resume from cursor+1, not tip"), the pattern the shipped consumer contradicts by streaming `from_sequence=cursor` (`pnl_pattern_consumer.py:185`) into an inclusive replay; fails.md:1616-1618 (silent-degradation escalation, feature 140).
- **Rule it implies**: In a consumer of an inclusive-replay or at-least-once stream, key any retry/escalation counter by the stuck position and reset it only by progress at or past that position (or by a park), never by "any success". Pin it with a fake stream that re-delivers the cursor row on every reconnect.

### 2026-11-04 — fix-fundsignal-emit-accounting — assumption
- **Mistake**: Fourth recorded occurrence of a population-relative value being recomputed over a subset. The same-day retry path (release the failed claim, re-run) processes only the failed symbols, and `_map_directions` computed its quantile cuts over that retry universe. A lone symbol gives `buy_cut == sell_cut`, so it always comes out "buy" (`s >= buy_cut` is tested first). Direction is part of ingest's `(user_id, source, symbol, direction)` conflict key, so the retry would have stored a contradictory sell plus buy pair for the same symbol and day. Recon had already warned of exactly this (recon.md@1ed63958:193-194), yet the r1 design (narrow the skip set, date-anchor `valid_until`) had no reference set: a recon risk was not carried into the proposal. The round-1 design adversary blocked on it, not a test. Shipped fix: widen `_already_emitted` in place to return `{symbol: score}` and compute the cuts over the day's stored scores plus the run's own scores, mapping directions only for the run's symbols.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/260-fix-fundsignal-emit-accounting/design.md` lines 74-86, 203-205 and 325-330; `services/xstockstrat-analysis/app/engine/fundsignal_loop.py:245-247,547-553`; promoted @AC-9 at `services/xstockstrat-analysis/acceptance/fix-fundsignal-emit-accounting.feature:85-96`.
- **Nearest prior entry**: fails.md:803-821 (118, narrowing a recheck to still-pending symbols collapses the min-max score to 0.5), fails.md:660-663 (fix-mcp-screener-correctness, `coverage_gaps` computed after truncation) and insights.md:3456-3459 (187, client-side aggregate over loaded rows; "No Constitution ID proposed"). fails.md:803-821 says to consider a Constitution ID on a third recurrence; this is the fourth, in a different layer (a retry/resume path in a producer loop, with the result persisted downstream). Residual: a boundary direction flip is still possible on retry when `min_conviction_to_emit > 0` or some symbols failed scoring, accepted in design.md@1ed63958:213-218 and exercised by no test (scenario descriptions only, implementation-spec.md@1ed63958:511-513).
- **Rule it implies**: Any retry, resume or subset path that recomputes a quantile, rank, percentile or normalization must take its reference set from the persisted full population, never from the subset it is retrying. Candidate to promote to a Constitution ID (fourth recorded recurrence; `docs/sdd/constitution.md` has no covering rule); the open defect `docs/reports/2026-10-21-analysis-fundsignal-small-cross-section-quantile-defect.md` is the first-run variant of the same collapse.

### 2026-11-04 — fix-fundsignal-emit-accounting — tooling-parity
- **Mistake**: Host-native `buf-gen.sh` rewrapped an unrelated `UpdateStrategy` field-mask comment in `analysis.pb.go` (spaces to tabs, 7 lines) even though the plugin versions matched the pins. The cause was the toolchain that built the plugin: the host `protoc-gen-go` v1.36.11 was built with go1.24.7, while CI's `proto-freshness` builds the pins with Go 1.27. Unlike fails.md:2377-2381 (where `analysis.pb.go` was a non-target service and could be reverted), analysis was this feature's target service, so reverting `gen/` was not possible.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/260-fix-fundsignal-emit-accounting/implementation-spec.md` lines 812-819 (Step 8 Deviation Log).
- **Nearest prior entry**: fails.md:2377-2381 (order-time-in-force-enum, same symptom, cause stated only as "pinned to the same version"). New here: the Go toolchain that built the plugin binary is the cause, and the remedy is to rebuild the three plugins at their pinned versions with `GOTOOLCHAIN=go1.27.0` into a scratch `GOBIN` and re-run, not to revert.
- **Rule it implies**: On a host-native codegen run, a spurious diff in a file that is in scope cannot be reverted; compare the plugin binary's Go toolchain with CI's, rebuild at the pinned versions with a matching `GOTOOLCHAIN`, and confirm the final diff is exactly the intended lines.

### 2026-11-04 — fix-ingest-poller-backfill — assumption
- **Mistake**: Two successive designs for replacing a "first list value wins" result-extraction heuristic each broke an input the old behaviour already handled: round-1 "sole non-empty list / all empty -> []" selected (or emptied) the `tags` list of a bare single-signal object and silently dropped the signal; round-2 "no candidates -> wrap `[d]`" turned silent empty envelopes (`{"items": []}`, `{"results": [], "count": 0}`) into a per-poll extractor warning. Both were caught in debate (round-1 blocking objection; round-2 adversary O-2) rather than by the proposer's own tabulation of the old loop's outputs.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/261-fix-ingest-poller-backfill/design.md` lines 161-164 (both rejected rules); `git show 1ed63958:docs/roadmap/features/261-fix-ingest-poller-backfill/context.md` lines 372-373 and the O-2 objection (r2 block); shipped rule at `services/xstockstrat-ingest/app/engine/mcp_client_loop.py:34` with tests `test_single_signal_object_with_tags_is_wrapped` and `test_all_empty_envelope_returns_no_items_silently`.
- **Rule it implies**: Before changing a shape-sniffing parser (which list/key/field is "the" payload), tabulate what the old heuristic returned for every input class it can see in practice (bare record with list-valued fields, all-empty envelope, multi-list envelope), pin each as a characterization test that is green before and after, and classify any deliberate output change as an EXTEND/CHANGE of the durable `@AC` rule (C-16) rather than finding it in review.

### 2026-11-04 — fix-analysis-owner-scope — assumption
- **Mistake**: The spec'd `@AC-2` test fake filtered `ListOrders` by `req.user_id`, so against the unfixed tree (body `user_id` is `""`) it returned nothing and the test passed. It could not show the RED the step's own TDD line named. The real callee (trading) fails open: an empty `user_id` returns every owner's orders. The fake was corrected to return all orders on an empty `user_id`, after which it went RED then GREEN.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/262-fix-analysis-owner-scope/implementation-spec.md` lines 700-705; `services/xstockstrat-analysis/tests/test_entry_backfill.py:197`; `services/xstockstrat-trading/internal/repository/trading_repo.go:229-232`.
- **Rule it implies**: A test double for a fail-open dependency must reproduce its fail-open behavior (empty filter = all rows); the spec-writer must state it in the step and the executor must run the new test against the pre-fix tree and see it fail before trusting it. Reinforces C-08/P-06; same vacuous-green family as the header-guard entry of 2026-10-06 (private-by-default-templates), fails.md:2656 (which lists fails.md:800 and :2422), and fails.md:2786 (AsyncMock stubs cannot prove RPC semantics).

### 2026-11-04 — fix-analysis-owner-scope — assumption
- **Mistake**: Triage, recon and the sdd-review FR-1 rationale declared per-pair backfill tasks "already safe" because they run under `asyncio.gather(..., return_exceptions=True)`. That isolates them but reports nothing: exceptions raised outside the pair's own `try` (cooldown write, entry-time inference) were dropped unlogged, so the code docstring's "a per-pair failure is logged" was false (the claim lived in the docstring, not in product-spec FR-1). It was found only by the round-1 design adversary.
- **Evidence**: `old context.md@1ed63958:26-27` (triage claim), `:65-66` (sdd-review FR-1 rationale), `recon.md@1ed63958:36` (recon: "already isolates the per-pair tasks") and `old context.md@1ed63958:112` (round-1 objection); shipped results loop `services/xstockstrat-analysis/app/engine/entry_backfill.py:205-208`.
- **Rule it implies**: `gather(..., return_exceptions=True)` protects the caller but swallows the failure; any "never raises" or "logged" claim about gathered tasks requires an explicit results loop that logs each `Exception` (and a test that makes a task raise).

### 2026-11-04 — fix-analysis-owner-scope — config
- **Mistake**: In a batch-execute worktree the pre-commit hook was inert and nothing said so. `core.hooksPath` pointed at `/home/user/xstockstrat/.husky/_`, which did not exist, and the main worktree had no `node_modules` to link. Step commits passed with no hook output even though `--no-verify` was never used; the executor recorded the inertness at Steps 4-8 (presumably also 2-3, where it is not recorded). Outside `services/xstockstrat-ui/` the hook only runs `lint-staged` plus a report-only `DUP_REPORT_ONLY=1` duplication check, so for this Python-only diff no blocking enforcement was actually lost; the lesson is the silent no-op.
- **Evidence**: `old context.md@1ed63958:587-589, 614-615, 627-628, 643-644, 663-664` (Steps 4-8; the Step 2-3 blocks at `:549-572` do not mention it); `.husky/pre-commit:8-12` (hard-block only for staged `services/xstockstrat-ui/`) and `:16-18` (report-only elsewhere); related: `fails.md:3137` (jscpd excludes test files by design).
- **Rule it implies**: An executor that finds the pre-commit hook inert must run the equivalent check by hand (`scripts/check-duplication.sh`, lint) before each commit, and a batch-execute worktree setup should verify `core.hooksPath` resolves and `node_modules` exists before step 1. A silent-no-op gate is indistinguishable from a passing one.

### 2026-11-04 — fix-portfolio-snapshot-surface — assumption
- **Mistake**: The 2026-09-16 trading security audit already listed "`StreamPortfolioUpdates` broadcasts every user's snapshot" (Medium), but the finding was never triaged into a feature. The same audit produced trading's own owner filter on `StreamOrderUpdates` (H-1, trading CLAUDE.md), so the audit was acted on for the service it centred on while its portfolio sibling stayed open until the repo-surveyor debt-radar scan re-found it (D-24, re-verified 2026-10-21, about five weeks later). Why it was skipped is not recorded.
- **Evidence**: `docs/reports/2026-09-16-trading-system-security-audit.md:177`; `old context.md@1ed63958:28-29` ("It was never triaged into a feature"); `recon.md@1ed63958:217-218`; `services/xstockstrat-trading/CLAUDE.md` (H-1 sentence under the `StreamOrderUpdates` exception).
- **Rule it implies**: Triage a multi-service audit per finding, not per service: when one service's findings are fixed, open a triage item (or an explicit wont-fix) for every sibling finding in other services before closing the audit.

### 2026-11-04 — fix-identity-auth-code-race — assumption
- **Mistake**: The debt-radar scan (@ 4535695) predated hotfix `5bd271d`, which is not an ancestor of the scanned commit, so it listed the refresh-rotation half of D-23 and a duplicated refresh SELECT of D-21 as open although both were already fixed on main-dev. Only the triage re-verification against a053b0e excluded the refresh half and narrowed scope to the auth-code half plus the residual `jwt.sign`/INSERT sites.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/265-fix-identity-auth-code-race/context.md:22-27` (triage re-verification; auth-code half still reproduces at the SELECT :481-488 / unconditional UPDATE :503-506 at a053b0e).
- **Rule it implies**: At triage of a scan finding, check whether a sibling hotfix landed after the scanned commit (is the hotfix an ancestor of it?) and re-verify the finding against current HEAD before scoping; a pre-hotfix scan mis-scopes already-fixed findings. Partly overlaps fails.md:2250 (stale findings → re-verify, the opposite direction); the new angle is the hotfix-ancestry check against the scanned SHA.

### 2026-11-04 — fix-db-tls-fail-closed — assumption
- **Mistake**: A security validator's rule order was approved after two design rounds and an operator gate with a bypass in it: the `sslmode=disable` early return preceded the scan of other `ssl*` keys, and a repeated `sslmode` was unseen. pg applies the last duplicate `sslmode`, so `?sslmode=disable&sslmode=no-verify` would have connected unverified while the resolver reported `ssl: false`. It was found by /sdd-spec's P-03 gate, which required reading the packed `pg`/`pg-connection-string` source (the debate had reasoned about the library without node_modules available), and fixed by throwing on a repeated `sslmode`. Impl-review separately moved the `ssl*` key scan ahead of the `disable` return as defensive hardening because the pg source could not be re-read, and added a `?sslmode=disable&ssl=true` throws row.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/266-fix-db-tls-fail-closed/design.md:25-41` vs `git show 1ed63958:docs/roadmap/features/266-fix-db-tls-fail-closed/implementation-spec.md:28-44` (pg line cites there are from the /sdd-spec P-03 read, never re-verified); `services/xstockstrat-ledger/src/dbTls.ts:15-27`.
- **Rule it implies**: When a design's correctness depends on a third-party parser's precedence, the design adversary round must include a source-read of that parser (install it if absent) before approval; do not defer it to /sdd-spec, and test the "early return skips a later check" shape explicitly.

### 2026-11-04 — fix-trading-order-state-audit — assumption
- **Mistake**: In `/sdd-batch-execute`, the discovery digest for Steps 5, 6 and 7 read the main worktree instead of `origin/feature/<slug>`. It reported the previous steps' tests, helpers and commits as missing, and each session had to re-check by hand before concluding "not a blocker". The computed task also doubled the feature-directory prefix (`docs/roadmap/features/docs/roadmap/features/...`) in two sessions.
- **Evidence**: `old context.md@1ed63958` sessions "2026-10-29 ... Step 5", "Step 6", "Step 7" (Discovery notes) and "2026-10-21 sdd-spec" (last Open Thread), recoverable via `git show 1ed63958:docs/roadmap/features/267-fix-trading-order-state-audit/context.md`.
- **Rule it implies**: An execute-phase discovery digest in sequential mode reads the feature branch tip (`git show origin/feature/<slug>:<path>`), not the checked-out worktree. A digest that reports an already-done step as missing is checked against the branch before it is treated as a blocker. Resolve feature paths from the slug, not from a concatenated prefix.
- **Related**: fails.md:3036-3042 (251-fix-getpnl-source-service: a stale read-only checkout re-raised a discharged blocker; same root, design phase; this is a recurrence at execute).

### 2026-11-04 — fix-indicators-formula-correctness — duplication
- **Mistake**: The "pending saga copy is invisible" rule (`pending_intent_id IS NOT NULL` -> NOT_FOUND) lived only in the `_load_formula` read helper; `UpdateFormula` and `DeleteFormula` called the raw `get_by_id` and so let callers mutate rows every read path hides. Each handler re-implemented its own load-and-guard sequence, and the visibility predicate was not part of it; `_load_formula` could not simply be reused since it returns a converted formula and may serve from cache (recon.md@1ed63958:79-80). Recurrence of fails.md:75-78 (063): a second incomplete-guard defect in the same `UpdateFormula`/`DeleteFormula` handlers, which recon.md@1ed63958:165-166 had flagged as the trap.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/268-fix-indicators-formula-correctness/product-spec.md` lines 25-26 (D-54) and 45-46 (FR-5); `services/xstockstrat-indicators/app/handlers/servicer.py` (`_load_formula` predicate, widened guards in `UpdateFormula`/`DeleteFormula`); `services/xstockstrat-indicators/tests/test_private_formulas.py` `TestPendingHiddenMutation`.
- **Rule it implies**: A visibility/ownership predicate that hides rows (pending, soft-deleted, foreign) must be enforced in every handler that loads that row, mutating ones included; when adding or reviewing a mutating RPC, grep every caller of the raw getter and add one test per guard branch, including a "repo.update/delete never called" assertion, not only a test of the read path. This is the second occurrence in these handlers (063, 268), so it is a candidate Constitution rule.

### 2026-11-04 — fix-template-update-metadata — assumption
- **Mistake**: The sdd-batch-execute promotion plan for this feature asserted "no @feature-269 tag exists anywhere yet" and routed all three @AC scenarios to `docs/sdd/business-rules/platform.feature` as NEW, although Step 9 (commit `10f4d61d`) had already promoted them verbatim into `services/xstockstrat-{indicators,analysis,ingest}/acceptance/fix-template-update-metadata.feature`. Applying the plan would have held the same (feature, AC) identity twice. An operator note recorded before writing flagged the conflict (old context.md@1ed63958:518); the ALL-DONE session declined the plan (:587-591).
- **Evidence**: `git show 1ed63958:docs/roadmap/features/269-fix-template-update-metadata/context.md` lines 516-518, 575-577 (plan dedup claim), 587-593 (resolution: plan not applied).
- **Rule it implies**: A promotion plan's dedup must grep `@feature-<NNN>` across `services/*/acceptance/` and `docs/sdd/business-rules/` at plan time and treat any hit as DUP; a promotion rule already named and executed by the feature's own spec step wins over the batch default routing.

### 2026-11-04 — fix-ui-trader-feedback — assumption
- **Mistake**: The opt-out inventory for a global mutation-error fallback was pinned by a count grep scoped to `src/hooks src/app/config-ui/hooks` (== 9 hooks). The pin passed while the audit was incomplete: in-page `useMutation`s in `config-ui/users/page.tsx` and `StrategyWizard`'s `useManageStrategy` render their own errors and double-reported, failing Frontend E2E strict mode on PR #1353 after code-completed.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/270-fix-ui-trader-feedback/context.md` lines 1026-1035 (also 457-459 for the pin's scoping); `git show 1ed63958:docs/roadmap/features/270-fix-ui-trader-feedback/design.md` lines 56-72, 180.
- **Rule it implies**: A count pin guards only the set it counts, not the completeness of the audit that fed it. When a global fallback needs per-site opt-outs, enumerate every mutation call site across all of `src` (hooks, in-page `useMutation`, wrapper factories) and run the full Playwright suite before declaring the inventory done.

### 2026-11-04 — fix-ui-trader-feedback — assumption
- **Mistake**: Changing a shared e2e mock's stream behavior (clean end -> hold open until abort) was verified only against the specs that exercise streams. Unrelated specs that wait on `networkidle` (`mobile-overflow.spec.ts`) then ran to the 30 s test timeout in CI. An earlier probe had already observed that `networkidle` never settles on trader pages; it was recorded with disposition "probe-only" and not acted on.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/270-fix-ui-trader-feedback/context.md` lines 858-859, 1036-1038; `git show 1ed63958:docs/roadmap/features/270-fix-ui-trader-feedback/implementation-spec.md` lines 1223-1224.
- **Rule it implies**: Before changing a shared mock's termination semantics, grep every spec for `networkidle` (and other settle-waits) on the affected routes, and treat a "networkidle never settles" observation as a signal to cap or replace those waits repo-wide, not as probe noise.

### 2026-11-04 — fix-ui-transport-hardening — assumption
- **Mistake**: Recon asserted "there is no unit test for ... middleware.ts" while `src/middleware.test.ts` existed, and its untagged `expect(matches('/api/health')).toBe(false)` (`src/middleware.test.ts:58-62` / `:60` in the pre-Step-9 tree; implementation-spec.md@1ed63958:49) was the only pin on the matcher prefixes the design proposed deleting. The design deferred the check to "re-read the feature-128/165 durable suites", which do not mention health paths, so the real pin surfaced only at /sdd-spec. Same family as the spec-time test-file omission at fails.md:2373.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/271-fix-ui-transport-hardening/recon.md` line 123; `.../design.md` lines 96-98; `.../implementation-spec.md` line 49; `old context.md@1ed63958:484-486`.
- **Rule it implies**: Before a design proposes deleting or changing a behavior, recon must grep for tests of that exact module (a `<module>.test.*` beside it), not only the tagged durable acceptance suites. "No tests exist" claims need a file listing as evidence.
- **Related**: fails.md:2373, fails.md:2674 (another recon "no change needed" miss).

### 2026-11-04 — fix-ui-transport-hardening — assumption
- **Mistake**: The design called a latency measurement (Grafana p99 for the provisional D rows and identity RefreshToken) a "mandatory" spec-time gate but wrote its own escape into the same item ("If telemetry is unavailable, record that in context.md and record the operator's risk acceptance", design.md:80), so the gate could never block. It did degrade: no Grafana query tool was attached at spec time, the spec applied the fallback, and the operator then reclassified the four order mutations to a 60s class (`ORDER_MUTATION_TIMEOUT_MS`) on reasoning rather than data. The D rows for analysis/marketdata/ledger reads shipped unmeasured.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/271-fix-ui-transport-hardening/design.md` lines 78-80, 164; `implementation-spec.md` line 45; `old context.md@1ed63958:497-500` (telemetry unavailable), `:521-522`, `:539-546`.
- **Rule it implies**: A gate with a pre-authorised escape is an accepted risk, not a gate; label it so. If a design gate depends on measured data, name the data source and probe access during the design round, and size the default conservatively.

### 2026-11-04 — fix-agent-client-deadlines — assumption
- **Mistake**: Rounds 1 and 2 of the sdd-batch full design debate grounded on the main-dev working-tree `acceptance.feature` / `product-spec.md`, a stale pre-review draft (AC-1..5, no FRs), instead of the reviewed spec-ready revision on `origin/feature/fix-agent-client-deadlines` (FR-1..5, AC-1..10). Round 1 raised a false blocking objection ("AC-6..10 and FR-1..5 do not exist"); round 2 had to withdraw it and reverse two decisions, so the debate spent a full round on the wrong artifact. The root CLAUDE.md already says SDD skills read authoritative artifacts from `origin/feature/<slug>` via `git show`; the batch design agents did not.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/273-fix-agent-client-deadlines/context.md` lines 94-96 (r1 objection), 228 and 237 (r2 correction), 430 (r3 rationale); `git show 1ed63958:docs/roadmap/features/273-fix-agent-client-deadlines/design.md` lines 192, 220, 295.
- **Rule it implies**: Before any design round, `git show origin/feature/<slug>:<spec>` and compare to the working tree; if a feature branch exists and the files differ, the branch revision is authoritative and the first synthesis must state which revision it grounded on.

### 2026-11-04 — fix-agent-client-deadlines — assumption
- **Mistake**: A sweeping "add kwarg X to every call" change (71 stub calls) was specced without grepping the test tree for hand-written capture stubs that mirror the call signature. Step 3 GREEN showed six `TypeError` failures in three test files (`test_config_tools.py`, `test_signal_source_reliability_weight.py`, `test_template_tools.py`) that were not in the step's Files list, forcing an operator scope-expansion decision mid-step.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/273-fix-agent-client-deadlines/context.md` lines 892-894 and 911; `git show 1ed63958:docs/roadmap/features/273-fix-agent-client-deadlines/implementation-spec.md` line 979.
- **Rule it implies**: When a spec step changes a call signature across many sites, add a grep for `def .*\(req, metadata` (hand-written fakes/stubs) in the tests to the step's Files, and widen them in the same step.

### 2026-11-04 — otel-metrics-logs-export — assumption
- **Mistake**: The spec assumed an explicitly constructed OTel metric reader / log processor behaves like the env-built default. In sdk-metrics 1.25.1 (Node services) and sdk-metrics 2.7 / sdk-logs 0.218 (UI) an explicit `PeriodicExportingMetricReader` / `BatchLogRecordProcessor` ignores `OTEL_METRIC_EXPORT_INTERVAL` / `OTEL_BLRP_SCHEDULE_DELAY`, and the reader's `onShutdown()` exports nothing, so SIGTERM silently dropped unexported metrics. The same class in Go: `ForceFlush` returns export errors instead of reporting through `otel.Handle`, so a failed final flush was swallowed. All three were caught only by tests that exercised shutdown flush and failure visibility, not by design review, and the same class of surprise recurred across Node, the UI, Go and the winston transport (level lost under `colorize()`).
- **Evidence**: `git show 1ed63958:docs/roadmap/features/274-otel-metrics-logs-export/implementation-spec.md` lines 2073-2076 (Dev 3), 2098-2101 (Dev 8), 2103-2106 (Dev 9), 2113-2116 (Dev 11). Recurrence of fails.md:3044 (default-component replacement) and insights.md:3607(2) (flush paths don't report errors) — same class, now in Go, Node 1.25.1 and UI 2.7/0.218.
- **Rule it implies**: When replacing an SDK's default component with an explicit one, re-wire its env knobs yourself and add a shutdown-flush test with the export interval set longer than the test window; test the failure-visibility path, not just the happy export.

### 2026-11-04 — fix-legacy-formula-authors — assumption
- **Mistake**: The implementation spec asserted unverified tooling facts that the codebase contradicted at execute time: a ruff gate over `scripts/` (no CI job lints `scripts/`; cited `ci.yml:324-327` was stale, real `:331-335`; pre-existing findings made the specced command fail), and "no real-Postgres harness" (analysis `local_pg` exists, `ci.yml:400-404`). The ruff gate failed at execute and needed an operator decision (Option C); the harness claim, which originated in design.md:30, was caught at the pre-execute re-spec and left the approach unchanged.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/276-fix-legacy-formula-authors/implementation-spec.md` lines 371-372; `git show 1ed63958:docs/roadmap/features/276-fix-legacy-formula-authors/design.md` line 30; `git show 1ed63958:docs/roadmap/features/276-fix-legacy-formula-authors/context.md` lines 250, 278.
- **Rule it implies**: At /sdd-spec, run each Verification command and grep each "no X exists / CI enforces Y" claim before it enters the spec; a Verification step that fails on pre-existing code must be scoped to added lines or carry a filed cleanup defect.

### 2026-11-04 — fix-ingest-seeded-config-keys — scope-creep
- **Mistake**: Design rounds on a SEV-3 bug fix kept widening scope without a halt to re-scope under a re-reviewed spec. Round 2 was ingest-only (5 keys); round 3 grew to 18 keys across two namespaces under the operator's own 2026-10-23 scope decision; round 4 added, from adversary blockers, a migration-owned log table, a dedicated goto-032 harness pass, a widened product spec (FR-1b, new analysis ACs, re-review) and a per-row pre-deploy sign-off before the main-dev merge. Every round ended with 3-4 blocking objections and design.md was never written; the operator demoted the feature at round 4 and the defect stayed open (report `wont-fix`).
- **Evidence**: `git show 1ed63958:docs/roadmap/features/277-fix-ingest-seeded-config-keys/context.md` lines 205 (ingest only), 358 and 368 (13 analysis keys added per the operator's 2026-10-23 scope decision, not only adversary blockers), 532 (r4 required changes), 711-714 (demotion); `docs/roadmap/features/277-fix-ingest-seeded-config-keys/feature.md:18`; insights.md:1210-1212 (split-vs-whole-family precedent).
- **Rule it implies**: In /sdd-design for a bug, once a round requires widening product-spec (new FR, Affected Service or human gate), halt for an explicit operator re-scope, choosing between fixing the whole family under a re-reviewed spec or redirecting to a mechanical guard, rather than running further rounds. Do not default to splitting (insights.md:1210-1212).

### 2026-11-04 — enforce-config-key-wiring — assumption
- **Mistake**: A static-grep sweep (feature 277's) was used as the size and contents of a CI baseline. The first real run found 150 findings, not the ~26 the sweep listed (recon.md@1ed63958:84-90), and several were extractor blind spots mistaken for dead seeds: keys read through forwarders (`int_positive`, `float_positive`, `str_nonempty`, Go `resolvePositiveInt`, agent `get_config_value`), a module constant (`_ALERT_THRESHOLD_CONFIG_KEY`), and keys built from a closed set (`fundProvider` -> `marketdata.{fmp,finnhub}.*`); 7 `dynamic-read` sites were assignment targets or non-config `values` containers. Baselining before triaging these would have frozen extractor bugs as owned debt. The final baseline was 124 entries (19/5/100/0), the sweep having covered only ingest/analysis/indicators/ledger.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/278-enforce-config-key-wiring/context.md` lines 360-424, 436-440, 450, 474-502; `git show 1ed63958:docs/roadmap/features/278-enforce-config-key-wiring/recon.md` lines 78-92.
- **Rule it implies**: Treat a grep sweep as a lower bound; run the real check first, triage every `unread`/`dynamic` finding as extractor gap vs real defect (fix the extractor or register the forwarder with a reason), and only then freeze a baseline.
### 2026-11-04 — enforce-config-key-wiring — assumption
- **Mistake**: `/sdd-spec` numbered each implementation step before its paired RED test step (1->2, 3->4, 5->6, 7->8) while the service step's Verification runs a test file the later test step creates, and impl-spec review addressed it with prose in Step Dependencies instead of fixing the order. Execution blocked at Step 1; the operator had to rule Option A (author the test and fixtures first, capture red, implement, one red-green commit per pair), then make it standing for every remaining pair. Four Deviation Log entries were needed.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/278-enforce-config-key-wiring/implementation-spec.md` lines 35-36, 754-757, 774-777, 789-792, 816-819; `git show 1ed63958:docs/roadmap/features/278-enforce-config-key-wiring/context.md` lines 184-185, 255-257.
- **Rule it implies**: In `/sdd-spec` and impl-spec review, a test step that covers a service step must precede it (P-06), or the pair must be one step; a prose note that "the test runs first" is a blocker for the executor, not a fix.
### 2026-11-04 — enforce-config-key-wiring — assumption
- **Mistake**: In `sdd-batch-execute`, the discovery digest handed to each step was built from the pre-re-spec tree and numbering after the Step 11 insertion renumbered 11-18 to 12-19. Steps 15, 16, 17, 18 and 19 each logged that the digest described the former numbering or a stale tree; Step 17 became a blocker needing an operator decision. Executors had to follow the spec at the branch tip.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/278-enforce-config-key-wiring/context.md` lines 438-439, 546, 558, 567, 580, 595.
- **Rule it implies**: After any mid-run re-spec that inserts or renumbers steps, regenerate the discovery digest from the branch tip before the next dispatch; executors treat the on-branch spec as authoritative over a digest.

### 2026-11-04 — homelab-compose-deploy — config
- **Mistake**: The pre-SDD WIP compose file for a new deploy target omitted `TRADING_MODE`. The service code still reads it with a safe-for-dev default (`trading.go:2597` broker paper default, marketdata Alpaca `Paper` `main.go:107`, indicators watcher `services/xstockstrat-indicators/app/config/watcher.py:49`), so homelab PRODUCTION would have silently run paper while DO prod sets `live`. Same WIP also bound ui to Docker's container-id `HOSTNAME` (healthcheck never passes, every deploy rolls back) and had no pipefail. Found only because /sdd-design recon diffed the file against what each service reads.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/279-homelab-compose-deploy/recon.md` lines 96-101 (D1, D2; indicators watcher at line 97); `git show 1ed63958:docs/roadmap/features/279-homelab-compose-deploy/context.md` lines 41-44, 91-95 (D1/D2, G1-G4).
- **Rule it implies**: A new deploy target's env must be derived from what every service READS (including defaulted vars), not copied from a sibling target's file; make the pipeline own mode/environment values and assert them for every service in a render test (feature 279's AC-22).

### 2026-11-04 — homelab-compose-deploy — assumption
- **Mistake**: The release pipeline keyed the release name and the shipped compose/scripts off the triggering run's SHA instead of the image's commit. The release name and shipped files came from the triggering run (`design.md` line 61, `${GITHUB_SHA::12}` of the run), and re-run attempts reused the release name (a rollback to itself). Fixed in design for the name (`SHA12-(RUN_ID*100+ATTEMPT)`); the code review made the manual old-tag path check out the image's commit.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/279-homelab-compose-deploy/context.md` lines 94-95, 100-101 (G2, release name), 231 (operator: checkout the image's commit); `git show 1ed63958:docs/roadmap/features/279-homelab-compose-deploy/implementation-spec.md` lines 584-590 (D-4); `git show 1ed63958:docs/roadmap/features/279-homelab-compose-deploy/acceptance.feature` lines 131-136 (AC-19).
- **Rule it implies**: Any redeploy-by-tag path must take every deploy input (compose, scripts, release identity) from the artifact's commit and must be unique per attempt; test the manual-tag path, not just the push path.

### 2026-11-04 — legacy-authors-confirm-resolve — assumption
- **Mistake**: 276's design rejected the DO console as an execution environment ("no file upload and stdout is lost, so plan/result artifacts are not durable") yet left a hand edit of `plan.json` as the only disposition for unmappable authors (OQ-3 "Design decides"). Nine days after that design was approved (and one day after 276 launched), PR #1386 (`bead11de`, 2026-10-31) made the repair console-runnable, which left that disposition unworkable and forced a whole follow-up feature (284, full SDD, 6 steps) to add `confirm --map` and a picker. The operator's real execution environment was ruled out in one artifact and assumed in another.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/276-fix-legacy-formula-authors/design.md` line 39; `git show 1ed63958:docs/roadmap/features/276-fix-legacy-formula-authors/product-spec.md` line 58 (OQ-3 still open); `git show 1ed63958:docs/roadmap/features/284-legacy-authors-confirm-resolve/recon.md` line 64; `git show 1ed63958:docs/roadmap/features/284-legacy-authors-confirm-resolve/product-spec.md` line 9 (hand-edit disposition); commit `bead11de`.
- **Rule it implies**: For an operator-run repair CLI, state where the operator will run it (workstation vs ephemeral console) and check that EVERY disposition path (including "edit this file") works there before approving the design; if the environment can change, make the disposition a CLI input rather than a file edit.

### 2026-11-04 — sops-secrets-migration — assumption
- **Mistake**: The AC-1 `Then` (and design row, spec Step 1/5 item 3) quoted an external tool's error text from memory, `no matching keys`, and the shipped sops 3.13.3 prints `identity did not match any of the recipients`. It was only caught because design Step 1 was made a gating smoke test of the pinned binaries (`secrets[format()]`, `--filename-override`, `age-keygen -y`, compose `$`/`$$` handling, trailing-newline round-trip) before any code was written, and the spec pre-authorised asserting the recorded text. Without that gate the wrong string would have sat in acceptance.feature and the promoted platform.feature rule.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/286-sops-secrets-migration/design.md` line 302; `git show 1ed63958:docs/roadmap/features/286-sops-secrets-migration/implementation-spec.md` lines 1131-1135 (D-1); `git show 1ed63958:docs/roadmap/features/286-sops-secrets-migration/context.md` lines 278 and 281 (compose re-escapes `$` as `$$`); `scripts/sops-secrets.test.sh:350`.
- **Rule it implies**: when a spec's `Then` quotes a third-party tool's output, flags or escaping, verify it against the pinned version at spec time or make a gating smoke-test step 1 that records the real text; reconcile the acceptance scenario before C-16 promotion.
- **Related**: insights.md:3604 (prove an SDK/tool behaviour claim at the pinned version before designing on it).
### 2026-11-04 — sops-secrets-migration — assumption
- **Mistake**: The operator's early answer that the `production` GitHub Environment has "no protection rules that would block binding the DO deploy jobs to it" went into the product spec as a resolved Open Question and into the rollout plan, but was contradicted by the repo itself (the pre-286 `deploy-homelab.yml:19` input description says production "needs the environment's reviewers"). The design adversary (round 1, O3) flagged the contradiction and the operator corrected it at the round-1 gate: production HAS required reviewers, so every main push deploy and every prod-up run pauses for approval; this had to be reworded across FR text, design Risk 8, the rollout and the runbook.
- **Evidence**: `git show 1ed63958:docs/roadmap/features/286-sops-secrets-migration/context.md` lines 33-34, 85-87 and 98-99; `git show 1ed63958:docs/roadmap/features/286-sops-secrets-migration/product-spec.md` lines 184 and 188.
- **Rule it implies**: record operator-asserted infrastructure facts (environment protection rules, branch policies, which secrets exist) as "unverified" until cross-checked against in-repo evidence or a preflight command; a design that changes who can trigger a deploy must list the preflight, not trust the interview answer.
- **Related**: fails.md:1563 (ground story/spec claims about existing infra state against the repo).

### 2026-11-04 — fix-app-specs-omit — assumption
- **Mistake**: Setup docs and the `digitalocean-setup` skill restated resource facts that the declarative app specs own, and drifted: component `db` / `${db.DATABASE_URL}` vs spec `xstockstrat`, cluster `xstockstrat-db` vs `cluster_name: xstockstrat`, PG `--version 15` vs `databases[].version: "18"`, and "doctl cannot attach a DB" vs spec-based attach. The spec-based attach path was unvalidated (the runbook itself carries a "First bring-up needs validation" caveat). The drift was found only incidentally while editing the same docs, and the new fail-closed lookup by spec name would have rejected the skill's own cluster.
- **Evidence**: `docs/roadmap/features/287-fix-app-specs-omit/recon.md@d5cdb712:84-86`; `docs/roadmap/features/287-fix-app-specs-omit/context.md@d5cdb712:61,194,232-239`; `docs/runbooks/infra-cost-reduction.md:66-71` (validation caveat); current `.claude/skills/digitalocean-setup/SKILL.md:291` (`--version 18`).
- **Rule it implies**: when a feature changes a declarative deploy spec, grep the setup guide and skill for every restated literal (component name, cluster name, DB version) and reconcile or point to the spec/workflow instead of copying values; an unexercised spec/CLI path must be treated as unvalidated.
- **Related**: fails.md:306-309 (hand-written docs drift from the contract they mirror), fails.md:2894-2896 (enumerate every site across `.github/`, `.do/`, docs and skills).

### 2026-11-04 — fix-deploy-wait-loop — assumption
- **Mistake**: A polling loop over an external state machine (DO App Platform deployment phase) enumerated only three terminal phases and treated everything else as "keep waiting", so a legitimately terminal fourth phase (`SUPERSEDED`) burned the full 15-minute budget and turned a healthy deploy red. The same false-red was seen post-launch in feature 258, recorded in its context.md and accepted as noise; it was only fixed when it recurred as a SEV-3 defect.
- **Evidence**: `docs/roadmap/features/258-fix-config-stream-resilience/context.md:39`; defect report `git show d5cdb712:docs/reports/2026-11-04-deploy-wait-loop-superseded-defect.md`; fix at `.github/workflows/deploy.yml:126`; related (different mechanism) `docs/roadmap/ledger/fails.md:1618`.
- **Rule it implies**: When a post-launch check shows a CI/deploy result that is red for a systemic reason (not a flake), file it (`docs/reports/` defect plus `/sdd-triage --from-report`) on first sight instead of annotating it as noise; and when writing a poll loop over an external phase, pick an explicit policy per known phase: enumerate every terminal phase, treat a handover phase (e.g. SUPERSEDED) as re-resolve-and-keep-polling as `prod-up.yml:163-165` does, or fail fast on an unknown one.

### 2026-11-04 — 2026-10-03-flatten-reduceonly-position-unscoped-defect — assumption
- **Mistake**: `account_id` was added to portfolio `GetPositionRequest` as an `optional` scope field (multi-account support), and an empty value silently drops the account predicate and falls back to the user's latest-opened row across all accounts. Two trading call sites (`flattenAndHalt`, the REDUCE_ONLY gate) were never migrated; omitting the field compiles, passes single-account tests, and returns a plausible but wrong-account position, so it sized a real closing order from another account's quantity (SEV-1). It stayed latent because brackets were off in production until a config migration flipped them on.
- **Evidence**: `git show 9892b610:docs/reports/2026-10-03-flatten-reduceonly-position-unscoped-defect.md`; `packages/proto/portfolio/v1/portfolio.proto:192`; `services/xstockstrat-portfolio/internal/repository/portfolio_repo.go:124-129`; fix commit `69c8554f38` (call sites now pass `AccountId`, `trading.go:2881-2883,3627-3629`).
- **Rule it implies**: When adding an optional scoping field whose absence widens the query rather than failing, grep every existing caller of that RPC in the same change and either migrate them or make the empty case an error; also test any flag-gated path (brackets) with two accounts holding the same symbol before its flag is flipped on. Related: `docs/roadmap/ledger/fails.md:2554-2568`, `fails.md:2589-2607`.
### 2026-11-04 — 2026-10-03-ibkr-confirmation-prompt-unplaced-order-defect — assumption
- **Mistake**: A broker adapter returned success with an empty `BrokerOrderID` when IBKR answered with a confirmation prompt instead of an order id. Both safety nets that could catch a lost order skip rows with an empty id (the fill poller at `trading.go:1768` and reconciliation at `trading.go:2055`), so the order was never placed and nothing noticed: the failure was invisible by construction. The regression test pins only the IBKR prompt handling, not this blind-spot class.
- **Evidence**: `git show 9892b610:docs/reports/2026-10-03-ibkr-confirmation-prompt-unplaced-order-defect.md` (lines 16-22, 49-54); `services/xstockstrat-trading/internal/service/trading.go:1768`, `:2055`; fix commit `69c8554f38`.
- **Rule it implies**: A safety net keyed on an id turns "empty id" into a permanent blind spot; an adapter must never return success without the broker id (error or surface the unplaced state), and sweeps that skip empty-id rows should log or alert on them instead of silently continuing. Related: `docs/roadmap/ledger/fails.md:2609-2624`.


### 2026-11-04 — 2026-10-03-trading-order-pointer-data-race-defect — assumption
- **Mistake**: In-memory shared state guarded by a mutex was locked only around the map lookup; the `*Order` pointees (trading) and the read-compute-write on a position row (portfolio, two consumer goroutines) were mutated with no lock/transaction. CI already runs `go test ./... -race`, yet both shipped: no test drove the two writers concurrently, and `-race` only reports interleavings a test actually executes. The trading race surfaced only in a debt-radar needs-confirmation pass, the portfolio lost-update only by code reading. Portfolio asymmetry: when an absolute snapshot writer (broker sync) races an incremental accumulator (`realized_accum + $8`), positions self-heal on the next sync but the accumulator keeps the error from a stale cost basis permanently.
- **Evidence**: `git show 9892b610:docs/reports/2026-10-03-trading-order-pointer-data-race-defect.md` (Observed, NC-5 race report) and `git show 9892b610:docs/reports/2026-10-03-portfolio-fill-sync-lost-update-defect.md` (Observed); `.github/workflows/ci.yml:301` (`-race -count=1`); fix tests `services/xstockstrat-trading/internal/service/trading_order_race_test.go`, `services/xstockstrat-portfolio/internal/service/portfolio_fill_sync_race_test.go`; fix commit `69c8554f`.
- **Rule it implies**: A mutex guards the data it is held around, not the container it was declared next to: when a lock-protected collection hands out pointers (or two goroutines upsert the same row with absolute values), review every pointee write and give each shared mutable entity a concurrent test (two writers, one entity) so `-race` has an interleaving to catch; CI `-race` green is not evidence of race-freedom.

### 2026-11-04 — fix-config-audit-author-spoof — assumption
- **Mistake**: Feature 074's design shipped the SetConfig admin gate on the self-asserted `x-access-scope` and rejected binding `author` to `x-user-id` ("option i") because "a caller that can forge the scope header can forge the user header", logging "a scope-asserting direct caller can still forge `author`" as an Open Risk owned by an open, unowned findings line. That treated the exposure as a network-forgery problem. The SEV-2 defect report of 2026-10-19 needed no forgery: any legitimately authorized admin MCP session could pass the agent `set_config` tool's free-text `author` parameter and have it stored as `updated_by` and copied into `config_audit.changed_by`. It was fixed by feature 241 about ten weeks after 074 was archived (2026-08-06), by making attribution come from propagated headers only.
- **Evidence**: `git show f871138:docs/roadmap/features/074-fix-config-write-authz/design.md` § 6 (trust-boundary scope), "Open Risks" (second item, "A scope-asserting direct caller can still forge `author`... Same owner as above") and the rejected "Requiring `x-user-id` for `author` (option i)"; `git show 9892b610:docs/reports/2026-10-19-config-audit-author-caller-spoofable-defect.md` § Observed (agent tool passes `author` straight through; BFFs already stamp `claims.user_id`); `docs/roadmap/features/241-fix-config-audit-author-spoof/context.md` Archive Synthesis, Why bullet 3 ("identity means propagated, not authenticated").
- **Rule it implies**: When a security fix declines to bind a sibling field (audit author, actor, owner) to the verified identity on the grounds that "forgery is possible at this boundary", classify the field by who can reach it with legitimate credentials (agent tool parameters, BFFs), not only by what a forger could do. A free-text field writable by authorized callers is its own defect, and the declined work needs a tracked defect report with a `.status` sidecar, not an Open Risk line (extends fails.md:3239-3242 and fails.md:1328-1330).

### 2026-11-04 — fix-refresh-token-rotation — assumption
- **Mistake**: A check-then-act race in refresh-token rotation sat in the identity findings doc as "security, unverified... Not yet reproduced", and the existing tests could not observe it by construction. The only rotation test (AC-B5) ran against `makeSpyPool`, which returns the same canned rows for every query, and asserted only that some SQL matching `UPDATE identity.refresh_tokens SET revoked_at` was issued, so a missing row lock, an unconditional revoke and an unchecked rowCount all passed. When the hotfix finally ran concurrent refreshes against a real Postgres, more than one successor was minted in 19/20 and 20/20 trials, so "not yet reproduced" described an unrun check, not a rare window. The row also named only `refreshOAuthToken`; the identical first-party `refreshToken` was found only when the report was written, and the same shape in `exchangeAuthCode` survived the hotfix until feature 265.
- **Evidence**: `services/xstockstrat-identity/docs/context-constitution-findings.md:24` (the "unverified" latent row); `git show 5bd271d^:services/xstockstrat-identity/src/__tests__/identityServiceImpl.test.ts` lines 259 (spy pool comment) and 416-417 (SQL-text-only assertion); commit `5bd271d` message (19/20 and 20/20 pre-fix, 0/20 after); `git show 9892b610:docs/reports/2026-10-19-identity-refresh-rotation-not-atomic-defect.md` § Confidence; `git show 9892b610:docs/reports/2026-10-21-identity-auth-code-race-defect.md` (same class, `exchangeAuthCode`).
- **Rule it implies**: A concurrency finding labelled "unverified" is verified at triage with an N-trial concurrent loop against any real Postgres (no Docker needed), before it is ranked. A mock or spy pool that returns canned rows cannot test a lock or a conditional claim, so such a fix names a real-DB loop as its proof, and the sweep covers every same-shape site in the file (extends fails.md:1328-1330; see insights.md:2565-2566 for the Docker-free real-Postgres repro, insights.md:4048-4051 for claim-by-rowcount fake fidelity, and fails.md:3370-3373 for checking whether a sibling hotfix postdates a scan).

### 2026-11-04 — fix-ledger-trimmed-notify-payload — assumption
- **Mistake**: A producer-side degrade branch shipped with no consumer half and no test that crossed it. The NOTIFY trigger has replaced the row with a 5-key stub above 7000 chars since migration `001`, but the fan-out parsed the stub as a full row, so a live event over the threshold reached `call.write` as `payload: undefined` and `occurredAt: Invalid Date`. Nothing failed loudly: the stub is valid JSON, and replay, `QueryEvents` and `GetEvent` returned the same event complete, so only the live path was wrong. Before the fix no ledger test mentioned a size threshold at all (no `7000`, `8000`, `trim` or `stub` in any `src` test file). The gap sat for weeks as an open question ("is the truncated live event intended?") in a findings doc until it was filed as a defect.
- **Evidence**: `services/xstockstrat-ledger/migrations/001_ledger_events_hypertable.up.sql:72-80`; `git show 29820f29^:services/xstockstrat-ledger/src/services/eventNotifier.ts:119-132` (JSON.parse then `onEvent`, no completeness check); `git show 29820f29^:services/xstockstrat-ledger/src/grpc/ledgerServiceImpl.ts:201,379,381` (`rowToEvent`); `git show 29820f29^:services/xstockstrat-ledger/docs/context-constitution-findings.md:36` (open question); `git show 9892b610:docs/reports/2026-10-19-ledger-stream-trimmed-notify-payload-defect.md`. Same feature, different mechanism: `docs/roadmap/ledger/fails.md:3006-3013` (a per-event read bound that ignored the single pooled connection).
- **Rule it implies**: Any size-triggered fallback in a producer (trigger, serializer, truncation) gets a boundary fixture on both sides of the threshold that runs producer output through the consumer. A consumer of a possibly-partial message validates completeness and fails loudly (or re-fetches); it must not rely on typed-undefined fields. When live and replay paths can differ, test that they deliver the same event.

### 2026-11-04 — fix-push-untargeted-broadcast — assumption
- **Mistake**: A new delivery channel copied an "empty target = everyone" selector from a sibling channel without re-asking who the audience is on that channel. Feature 165 FR-3 specified that an alert with empty `target_user_id` goes to all subscriptions, and its AC-4 unit test asserted exactly that, so spec-conformance review and tests all passed while per-user content (portfolio risk breaches, owner-scoped live-loop alerts, all emitted without a target) went to every user's OS-level notifications. In-app `StreamAlerts` broadcast and OS-level device push have different privacy expectations, and nothing in the 165 spec weighed that. The producers that omit the target were never enumerated when the channel was added.
- **Evidence**: `git show 519e730:docs/roadmap/features/165-pwa-notifications/product-spec.md:33-36` (FR-3); `git show 0ba6a8b7^:services/xstockstrat-notify/src/__tests__/webPush.test.ts:147-155` (AC-4 asserts `sent.length === 2` and no `WHERE user_id`); `git show 0ba6a8b7^:services/xstockstrat-notify/src/fanout/webPush.ts:88,99`; `git show 9892b610:docs/reports/2026-10-19-notify-untargeted-push-broadcasts-all-users-defect.md` (producers named at root-cause hypothesis). Same family: `docs/roadmap/ledger/fails.md:3365-3368` (`StreamPortfolioUpdates` broadcasting every user's snapshot).
- **Rule it implies**: A spec that reuses an "empty target/scope = all" rule for a more private channel (device-level push) must re-decide the audience for that channel; an untargeted message there fails closed (skip, or an explicit audience) rather than fanning out to everyone. A test that pins the spec'd broadcast is not evidence the broadcast is safe. The producer-enumeration step for the fix itself is insights.md:3889-3892.

### 2026-11-04 — fix-otel-metrics-logs-gap — assumption
- **Mistake**: A SEV-2 silent-telemetry-loss gap (no `MeterProvider`/`LoggerProvider` anywhere in `services/`, so the RPC error-rate and p99 alerts and the dashboards queried a series nothing produced) sat in the root findings doc under "Documentation that lies" instead of as a monitoring blind spot, and was only escalated when filed as a defect. Feature 226 had settled on traces-only export by operator decision, and the alert rules, dashboards and setup docs that predated it were never swept against that decision, so the narrowing left provisioned consumers unreconciled until a later bug. Feature 250 then closed the gap by narrowing the assets and docs to traces, explicitly accepting that error-rate, p99 and scoring-stall paging went undetected until feature 274 exported the metrics and logs.
- **Evidence**: `git show 9892b610:docs/reports/2026-10-19-otel-metrics-logs-never-exported-defect.md` (Source cites findings § "Documentation that lies" row 2; Observed: the alerts "can never fire"); `git show 9892b610:docs/context-constitution-findings.md:18` (the row, now struck through and marked RESOLVED by 274); `docs/roadmap/features/250-fix-otel-metrics-logs-gap/context.md` Archive Synthesis, "Cross-feature signal" (226 -> 250 -> 274) and the explicit coverage-loss note.
- **Rule it implies**: When a design decision removes a telemetry signal class, sweep every alert, dashboard and setup doc that consumes it in the same change. A findings row that says a provisioned alert or dashboard queries a series nothing produces is a defect to triage by severity, not documentation drift to leave in the drift section. (The produced-signals gate is `scripts/check-otel-produced-signals.sh`; the proof-before-assets sequencing is insights.md:4116.)

### 2026-11-04 — fix-python-config-stored-zero — assumption
- **Mistake**: Feature 184 set the write-edge bound for `analysis.opportunity.signal_rank_weight` to `minValue: 0` under a registry comment asserting "Lower 0 where the getter honors a legitimate 0", but the reader (`servicer.py:4615`) used the trapping `get_float` (`v.float_val or default`, `watcher.py:134`). SetConfig therefore accepted 0 and the reader silently turned it into 0.3, an accepted value that did nothing. The comment was taken as evidence of reader behaviour and the bound was never derived from the consuming call site; it was found only when a defect report read the accessor.
- **Evidence**: `git show 1302e6d:services/xstockstrat-config/src/grpc/configServiceImpl.ts` lines 115-116 and 120 (the comment and the `minValue: 0` entry); `git show 1302e6d:services/xstockstrat-analysis/app/handlers/servicer.py:4615` and `.../app/config/watcher.py:134`; `git show 9892b610:docs/reports/2026-10-19-python-config-zero-trap-defect.md` § Observed and § Evidence.
- **Rule it implies**: Derive a scalar bound's lower value from the accessor the consuming call site actually calls, never from a registry comment or an assumption about the reader; a comment claiming the reader honors 0 is a claim to verify at that call site (applies the case split at insights.md:3105-3110).

### 2026-11-04 — fix-trading-order-state-audit — assumption
- **Mistake**: The trading service enables `errcheck` and CI runs golangci-lint, yet seven order-state writes (`_ = s.repo.UpsertOrder(...)` x4, `_, _, _ = s.orderIntentRepo.ReclaimOrphanIntent(...)` x3) sat in `trading.go` unflagged: errcheck reports a bare call but not an explicit blank assignment unless `check-blank` is set, and the config sets no errcheck options. The discard looked deliberate (a "Best-effort" comment, an explicit `_`), so neither lint nor review saw it, and no test failed because the repo fakes never returned an error. The fix routed the sites through a logging helper but left the lint config untouched, so a new `_ = repo.Write(...)` still passes the gate.
- **Evidence**: `git show 9892b610:docs/reports/2026-10-21-trading-order-state-audit-defect.md` (Evidence: `trading.go:688,703,1367,1550`, `:603` and the "best-effort" comment); `services/xstockstrat-trading/.golangci.yml:4-11` (errcheck enabled, no `settings.errcheck`; `git log` shows no change from feature 267); reproduced with golangci-lint 2.5.0 using that config on a scratch module, where a bare `f()` is reported and `_ = f()` is not (CI pins v2.14.0; not re-run on the pin).
- **Rule it implies**: A lint rule named "errcheck" does not cover explicit blank assignment. On state-write and audit paths ban a silent discard with `check-blank: true` or a grep gate scoped to repo/ledger calls, and read "best-effort" as "log and continue", never "drop". A test that proves the log must use a repo fake that returns an error. Related: fails.md:3180-3182 states the no-silent-`_` rule but nothing enforces it.

### 2026-11-04 — fix-ui-transport-hardening — assumption
- **Mistake**: The auth-middleware matcher exempted `api/health` and `health` only at the root, while all eight real health routes live under segment prefixes, so unauthenticated probes were redirected to `/auth/login`. The only test touching the matcher asserted that the dead root paths were excluded, so it endorsed the stale state, and nothing compared the matcher with the health routes that exist under `src/app/`. The shipped fix has the same shape: `middleware.ts` and `middleware.test.ts` both hand-list the eight paths, so a ninth health route would again sit behind the gate with the suite green.
- **Evidence**: `git show 9892b610:docs/reports/2026-10-21-ui-transport-hardening-defect.md` (D-38 Evidence: matcher `middleware.ts:22`, eight `route.ts` health files, `src/app/api/` holds only `auth/` and `oauth/`); `services/xstockstrat-ui/src/middleware.test.ts:296-311` (`it.each` hand-list) and `services/xstockstrat-ui/src/middleware.ts:28-37` (`PUBLIC_HEALTH_PATHS`, also hand-kept); no filesystem enumeration in either. Recon-side miss of the same test: fails.md:3406-3410. The report hypothesises the routes moved under segment prefixes in the feature 045 consolidation while the matcher kept its root exclusions (unverified).
- **Rule it implies**: A public-path exemption list (auth matcher, CORS, rate-limit bypass) needs a test that derives the exempt set from the route tree (glob the `health/route.ts` files) and asserts each one passes the gate, plus one asserting the matcher has no exemption without a route. A test that pins a path as excluded proves nothing unless that path exists.

### 2026-11-04 — fix-legacy-formula-authors — migration
- **Mistake**: A read-authz fix (`69c8554f`, 2026-10-06) added an owner-equality read guard on `indicators.formulas.author` (`reader == author`) with no census of the stored values. Until then `author` was a display column, so six rows holding the legacy username `davcs86` were harmless; the guard (possibly together with feature 224's `is_public` reset, dated 2026-10-07; whether the rows were public beforehand is unobserved, and `_can_read_formula` lets `is_public` rows through) made them invisible to their owner (absent from `list_formulas`, NOT_FOUND on read) while the admin `author_filter` still returned them. New rows were written with the user id, so the population never self-healed. The only visible symptom was far away: a backtest silently dropped two symbols (feature 275). Feature 224's migration handled legacy NULL-owner rows (backtest runs to `SEED_USER_ID`) and reset `is_public`, but "has an owner" is not "owner is in the caller's identity domain" and a non-NULL username passed that check.
- **Evidence**: `git show 9892b610:docs/reports/2026-10-22-indicators-legacy-username-formula-authors-defect.md` (Observed, Root cause); `git show 69c8554f -- services/xstockstrat-indicators/app/handlers/servicer.py` (guard introduced 2026-10-06; the commit's file list has no migration or data check); `services/xstockstrat-indicators/migrations/007_private_formulas_templates.up.sql:6-13` (only `is_public` rewritten); `docs/roadmap/features/224-private-by-default-templates/context.md:24` (legacy handling limited to ambiguous-owner backtest runs, not formulas); migration 007 is commit `a988b1d6` (2026-10-07).
- **Rule it implies**: Before an authorization guard starts comparing a stored identity column with the caller id, run a read-only census of rows whose value is not in the caller's identity domain (non-UUID, NULL, legacy username) and ship the backfill or a zero-count check in the same change. A guard that answers NOT_FOUND or filters a list makes un-migrated rows look like missing data to the owner, so the census is the only detector.


### 2026-11-04 — fix-ui-trader-feedback — assumption
- **Mistake**: The symbol-page backtest runner copied half of the reference runner's request (`strategyIdRef` without `strategyId`) under a comment claiming parity ("matching the reference runner on /insights/strategies/[id]"). Analysis gates evidence fingerprinting on `strategy_id == strategy_id_ref` and keys history and grade recompute on `strategy_id`, so the run succeeded, earned no evidence and was absent from history: no error, no failing test. The class is a server-side equality coupling between two request fields that degrades silently when one is omitted.
- **Evidence**: `git show 9892b610:docs/reports/2026-10-21-ui-trader-feedback-defect.md` (D-45 evidence and root cause: "copied only half"); `services/xstockstrat-analysis/app/handlers/servicer.py:906-910` (the equality gate); `services/xstockstrat-ui/src/app/trader/positions/[symbol]/page.tsx` and `.../insights/strategies/[id]/page.tsx` (the two runners); `docs/roadmap/features/270-fix-ui-trader-feedback/context.md:8` records only the shipped fix.
- **Rule it implies**: When a call must mirror a sibling caller, pin the request body against the sibling in a test, or make the server reject a ref-without-id request instead of accepting it as a degraded no-op. A parity comment is not a check.

### 2026-11-04 — fix-ingest-seeded-config-keys — observability
- **Mistake**: Ingest's seeded config keys were never read (key-string mismatch, silent fall-back to the code default; the class itself is fails.md:2515-2530), and nothing exposed the effective value, so the inert operator knob was undetectable by operators and tests. The defect report's own repro step 3 stayed inferred ("not observed, because no ingest log or metric exposes the effective timeout").
- **Evidence**: `git show 9892b610:docs/reports/2026-10-22-ingest-seeded-config-keys-never-read-defect.md` (Confidence section, lines 44 and 78-79); related guard insight insights.md:4146.
- **Rule it implies**: A reader that falls back to a code default must log or expose the value it actually resolved, or at least log a miss on first read; otherwise an inert knob is invisible and its end-to-end effect can only be inferred.

### 2026-11-04 — fix-app-specs-omit — deploy
- **Mistake**: A fresh `prod-up` app failed its PRE_DEPLOY migrator with `Operation timed out` on :25060 for two independent causes: the specs had no `vpc:` block (never attached to the cluster VPC) and `doctl apps create --spec` does not add the app as a trusted source, which the DO console does automatically. Staging, which the report's firewall list shows as a trusted source, was most likely attached through the console (not confirmed), and both gaps print the same timeout, so fixing one still looks like failure. `prod-up` makes a new app ID every run, so a one-time manual fix cannot hold.
- **Evidence**: `git show 9892b610:docs/reports/2026-11-04-app-specs-omit-db-vpc-defect.md` (Observed: VPC and trusted-source bullets); `docs/roadmap/features/287-fix-app-specs-omit/context.md:13,71`; sibling doc-drift entry fails.md:3481.
- **Rule it implies**: A manually created environment proves nothing about the create-from-scratch path. Exercise the spec path end to end, and when a connectivity failure has several plausible network layers (VPC, firewall) check each before declaring the first fix a failure.

### 2026-11-04 — fix-otel-trace-export — assumption
- **Mistake**: A fail-open telemetry pipeline was broken end to end in all 12 runtimes (Go handed a full URL to a `host:port` gRPC option; Python used `insecure=True` gRPC against an OTLP/HTTP-only gateway; Node passed `url: endpoint` verbatim; the UI hook sat outside `src/` so it never registered) and nobody noticed, because every layer was silent by construction: OTel init is fail-open, Node/Python had no diag logger, production runs `OTEL_ENABLED=false`, and the only existing tests never sent a span to a receiver. They asserted resource attributes (Go `TestNewResourceOmitsTradingMode`, Node `built Resource omits trading_mode`) and that `init_telemetry()` does not raise when the exporter constructor is monkeypatched to raise (agent `test_init_telemetry_non_blocking_on_error`), which proves fail-open and nothing about delivery. The blind pipeline then cost a second defect its diagnosis: the opportunities-read hang report could not confirm its trigger because trace export was failing on every service. The defect report's own cross-cutting claim (the documented `Basic <token>` header yields no `Authorization`) was inferred from reading docs and was disproved by a recon probe at the pinned SDK versions (`deploy.yml:162-163` already prefixes `Authorization=`), so a wrong premise reached an operator decision before it was checked.
- **Evidence**: `git show 9892b610:docs/reports/2026-10-14-otel-trace-export-broken-defect.md` (Observed, Evidence, `## Correction`); pre-fix tests `git show 3ea5b75b^:services/xstockstrat-agent/tests/test_telemetry.py`, `git show 3ea5b75b^:services/xstockstrat-trading/internal/telemetry/otel_test.go:11`, `git show 3ea5b75b^:services/xstockstrat-ledger/src/__tests__/telemetry.test.ts:6`; `git show 9892b610:docs/reports/2026-10-14-opportunities-read-hangs-defect.md` (Root cause hypothesis: "OTel trace export is failing on every service"); fix commit `3ea5b75b` (PR #1246). Related: `docs/roadmap/ledger/insights.md:3603` (probe with a fake receiver), `docs/roadmap/ledger/fails.md:3180` (errors discarded on the request path).
- **Rule it implies**: A fail-open subsystem (telemetry, best-effort fill, optional exporter) needs one test that drives the real exporter into a local fake receiver and asserts delivery, plus one that asserts a failure is logged; a "does not raise" test is not evidence it works. When a defect report states a root cause inferred from docs, treat it as a hypothesis and probe at the pinned versions before it becomes an operator decision.

### 2026-11-04 — fix-backtest-silent-symbol-skip — assumption
- **Mistake**: In the `RunBacktest` symbol loop, the sibling arms of one `try` were handled inconsistently: `except FormulaExecutionError` appended a `NO_TRADE_REASON_FORMULA_ERROR` row and bumped `formula_errors` (a counter the INSUFFICIENT_DATA gate reads), while the two arms directly beneath it, `except grpc.RpcError` and `except Exception`, only `log.warning(...)` and `continue`. The status gate is an enumerated OR of failure counters, so any path that touches no counter is invisible to it by construction; an all-skipped run ended `BACKTEST_STATUS_OK`, was scored and persisted, and the result carried no diagnostics, so the only trace was one WARN line in the analysis log. The existing rule (`insights.md:1025`, "widen the gate when a branch is added") was applied to the new arm only; nothing prompted an audit of the pre-existing catch-alls next to it. Existing tests could not see it: `TestFormulaErrorSurfacing` covers only `success=false`, `test_unreadable_formula.py` only NOT_FOUND, and (see `fails.md:3114-3120`) bare-`MagicMock` fixtures were themselves being swallowed by the arm. The real trigger (legacy username `author` on six formulas, PERMISSION_DENIED to an admin caller) stayed hidden for as long as it did only because of this hole.
- **Evidence**: `git show a8a3cfdc:services/xstockstrat-analysis/app/handlers/servicer.py` lines 1112-1132 (the three arms) and 1235-1242 (gate); `git show 9892b610:docs/reports/2026-10-15-backtest-silent-symbol-skip-reports-ok-defect.md` (Evidence "Not covered by tests", "Confirmed trigger"); `docs/roadmap/ledger/insights.md:1025` (fix-custom-formula-allnone, the earlier gate widening); `docs/roadmap/ledger/fails.md:3081-3085` (2026-10-22 entry, status-code mapping) and `3114-3120` (2026-10-29 entry, bare-`MagicMock` fixtures).
- **Rule it implies**: When you widen an aggregate status gate for one new failure branch, enumerate every sibling `except`/`continue`/`return` in the same loop and make each one either write a diagnostics row or bump a gate counter; a bare `log.warning(...); continue` inside an aggregation loop is a defect unless the gate provably cannot be satisfied by it. Test each arm with its own injected error, not just the arm you added.

### 2026-11-04 — fix-etf-flag-fill — assumption
- **Mistake**: A best-effort background filler guarded by a quota gate had three exits that all ended without anything operators could see at the normal log level: gate closed (`etfFillAllowed()` false) returned silently, a `FetchIsEtf` error logged only via `slog.DebugContext`, and an empty vendor profile was negative-cached for 30 days as "unset". The likeliest cause was the silent one: the gate's input was seeded from an unfiltered `count(*)` over `marketdata.fundamentals`, so EDGAR and Finnhub rows spent the FMP budget, and an over-count can only close the gate, never open it, so the failure is one-directional and self-hiding. The symptom ("SCHD never gets `FUNDAMENTALS_GAP_ETF`") matched three different causes equally, and the report ended at "cause not observable"; the root cause was still unconfirmed after triage and re-verification, so the feature shipped guards and visibility, not a confirmed fix. Raising the Debug error line to Info would not have helped, because the closed gate (the likeliest live state) logs nothing.
- **Evidence**: `git show a8a3cfdc:services/xstockstrat-marketdata/internal/service/etf_flags.go` lines 121-127 (silent gate return, Debug-only error), 138-140 (`etfFillAllowed`); `git show a8a3cfdc:services/xstockstrat-marketdata/internal/repository/marketdata_repo.go` lines 565-570 (unfiltered count) and `git show a8a3cfdc:services/xstockstrat-marketdata/cmd/server/main.go:129` (boot seed); `git show 9892b610:docs/reports/2026-10-15-etf-flag-fill-never-labels-defect.md` (Root cause hypothesis (1)-(3), "Not observable from this session"). Related: `docs/roadmap/ledger/fails.md:3180` (request-path errors discarded), `docs/roadmap/ledger/insights.md:3967` (255 fundamentals cache: epoch rows fell out of the "today" seed count, so the seed needed an `as_of` arm).
- **Rule it implies**: Any self-gating or best-effort path must emit one rate-limited Info record per distinct skip REASON (gate closed and why, error class, empty result), not only on the error path, so "did not run" is distinguishable from "ran and found nothing" without log-level changes; and a budget or quota counter seeded from a shared table must filter by the vendor it meters.

### 2026-11-04 — fix-agent-client-deadlines — assumption
- **Mistake**: A platform rule (AGENT-5: every gRPC-calling tool maps `AioRpcError` through `_grpc_error_message`) was enforced only by per-tool author discipline, and the gap was a known, documented non-compliance ("the older tools don't have it"). 6 of 45 tools (`list_signal_sources`, `extract_email_content`, `extract_website_content`, `ingest_signal`, `emit_alert`, `screen_symbols`) leaked raw `AioRpcError` text and never got the "retry shortly" message. It stayed open because the absent wrapper is invisible by construction: nothing fails and no call site exists to inspect. Even feature 273's AST guards iterate existing `_grpc_error_message` call sites (they check `deadline_s=` / `write=` on the catches that exist). No test enumerates gRPC-calling tools lacking a catch (`test_six_unmapped_tools_now_map` pins a hardcoded list of the known six, not a population walk), so a new unwrapped tool is still not flagged.
- **Evidence**: `git show 9892b610:docs/reports/2026-10-19-agent-tools-missing-grpc-error-mapping-defect.md` (Observed, Root cause hypothesis); `services/xstockstrat-agent/tests/test_tool_deadlines.py:303-326` (`_mapper_calls` walks mapper calls only) and `:330-348` (its consumer); `:364-402` (`_SIX_UNMAPPED`, `test_six_unmapped_tools_now_map`, a hardcoded list); `docs/roadmap/features/273-fix-agent-client-deadlines/context.md:18,37` (273 added the @AC-10 AST guard because @AC-5 sampled 9 of ~71 sites, but only for client.py stub calls).
- **Rule it implies**: A "every X must be wrapped in Y" convention needs a guard that enumerates the population of X (AST walk over tools that reach the client, or a registry-driven parametrized test) and asserts Y is present. A guard that walks Y sites cannot see a missing Y. Listing the exceptions in a doc is not tracking them; the first guard should have been written when the first exception was written down.

### 2026-11-04 — fix-indicators-sandbox-matrix — config
- **Mistake**: The documented runtime pin (root CLAUDE.md: Python 3.13; CI `setup-python: "3.13"`) is not the interpreter the Python services' tests run on. `services/xstockstrat-{indicators,analysis,ingest}/.python-version` say `3.12`. The defect report observed CI's `uv` using the image's system `/usr/bin/python3.12` (3.12.3), with prod on `python:3.13-slim`, and it recorded this as a "secondary finding (separate)". It was never routed to a fix, and the 228 context lists it only as "separate fix". It then cost three later features: a worktree venv created on 3.12.3 (260), a bare `uv run` building 3.12.3 for a 3.13-specific mutation premise (245), and a Python-3.12-vs-3.13 note (283). The same gap made the sandbox memory baseline (about 75-88 MiB, varying by Python build and wheel) differ between CI and prod, which is part of why a CI-only flake did not predict prod headroom.
- **Evidence**: `git show 9892b610:docs/reports/2026-10-15-indicators-sandbox-blas-memory-flake-defect.md` lines 68-72 (the observation is the report's, from the 2026-10-15 CI log, and was not re-measured by the ledger author); `services/xstockstrat-{indicators,analysis,ingest}/.python-version` (`3.12`); `.github/workflows/ci.yml:411-424` (`setup-python` 3.13 then `uv sync --frozen --extra dev`, no `UV_PYTHON`); `docs/roadmap/features/228-fix-indicators-sandbox-matrix/context.md:59`; `docs/roadmap/features/245-fix-screener-symbol-isolation/context.md:42`; `docs/roadmap/features/260-fix-fundsignal-emit-accounting/context.md:47`; `docs/roadmap/features/283-expose-score-strategy-mcp/context.md:44`.
- **Rule it implies**: A version "pin" is real only if CI asserts it. For uv services, make the interpreter explicit (`UV_PYTHON` / `uv python pin`, or a CI step that fails when `sys.version_info` differs from the pinned minor) and keep `.python-version`, `requires-python`, CI and the Dockerfile base image on one value. A "secondary finding" about environment parity should be filed as its own report at discovery, not left in a paragraph that is later pruned.

### 2026-11-04 — fix-indicators-formula-correctness — assumption
- **Mistake**: `ComputeIndicator` ATR and VWAP shipped computing something other than their names because the 1-D `values` request cannot carry high/low/volume. The registry still advertised "Average True Range" and "Volume Weighted Average Price", and analysis consumed them for strategy evaluation, warm-up sizing, screening and the P&L-pattern consumer. The approximation was admitted only in places no caller reads: the engine docstrings ("approximates using range", "VWAP approximation without volume data") and a screener comment ("ATR is a close-only approximation"). No test pinned the advertised name against the computation, so every consumer scored on a skewed series. The platform ended up with two meanings for "ATR" (trading sizes positions with true Wilder ATR(14)).
- **Evidence**: `git show 9892b610:docs/reports/2026-10-21-indicators-formula-correctness-defect.md` (D-18, lines 85-100, 119); pre-fix docstrings at `git show 9a47dc96^:services/xstockstrat-indicators/app/services/indicators_engine.py` (`_atr`, `_vwap`); `services/xstockstrat-analysis/app/services/screener.py:314` (HEAD; 313 at `9a47dc96^`); `services/xstockstrat-indicators/docs/context-constitution-findings.md:34` (two meanings of ATR, `trading.go#wilderATR`).
- **Rule it implies**: When a request contract cannot carry the inputs a named quantity needs (OHLCV for ATR/VWAP), the output and its registry/API description must carry the approximation in the name or description at introduction, not only in an internal docstring. An implementation docstring that says "approximation" while the public description claims the full definition is a review-time grep signal. Before adding a registry key whose canonical name already exists elsewhere on the platform, check the other implementation and record how the two differ.

### 2026-11-04 — fix-offline-book-consistency — assumption
- **Mistake**: "One bad event never kills the loop" was implemented as skip-and-advance (`ackAlways`; `except Exception: log` followed by a monotonic `GREATEST(...)` cursor) on consumers that have no other path that re-delivers the event. It hit two services independently and was found by the same scan: portfolio's offline `account.positions.synced` consumer (D-47), and analysis's P&L-pattern consumer (D-56, a transient DB error on a `portfolio.position.closed` event permanently lost that seal). Broker accounts survive the same `ackAlways` because the next broker poll rewrites the state. Offline accounts are re-emitted only on the next confirm or snapshot, so for them "best-effort" meant permanent drift. The failure is invisible by construction: the only trace is one WARN, the cursor moves on, health stays green, and the event is never replayed. Feature 240 chose non-fatal handling on the offline paths (`GetOfflineStates` error: WARN + empty map; recompute/emit failure after the fill is persisted: WARN, return success; D-48, D-63) while the fill consumer moved to a retrying handler and the sync consumer kept `ackAlways` (the comment on `ackAlways` reads "best-effort handler that never withholds the cursor").
- **Evidence**: `git show 9892b610:docs/reports/2026-10-21-offline-book-consistency-defect.md` (Root cause hypothesis; D-47, D-48, D-63) and `git show 9892b610:docs/reports/2026-10-21-python-loop-supervision-defect.md` (D-56); `git show 0f7365d9^:services/xstockstrat-analysis/app/engine/pnl_pattern_consumer.py` lines 155-159 and 411 (`except Exception ... one bad event never kills the loop`; `GREATEST`); `git show 9892b610:services/xstockstrat-portfolio/internal/service/portfolio_service.go` lines 181-182 (`ackAlways`, still used for the broker-only bracket/balance consumers at 1463, 1511). The portfolio half of the rationale is also at `docs/roadmap/features/256-fix-offline-book-consistency/context.md:23,46-47`; the cross-service recurrence is not recorded anywhere else. Why tests did not catch it: before 0f7365d9 no test drove `PnLPatternConsumer.run_forever` with a failing event (`git grep run_forever 0f7365d9^ -- services/xstockstrat-analysis/tests` hits only the fundsignal and opportunity-refresh tests), and `test_pnl_pattern_consumer.py:431-437` (HEAD; `:343-349` at `0f7365d9^`) pinned "cursor still advances past a skipped event" only for the self-emission skip.
- **Rule it implies**: Before wrapping a stream handler in `ackAlways` / `except: log; continue`, name what re-delivers the skipped event (a poll, a boot replay from `lastSeq=0`, a sweep). If nothing does, fail closed: retry in place, then park explicitly with an ERROR and an emitted event, never advance past a failure silently. A monotonic cursor (`GREATEST`) turns every skip into permanent loss, so treat "skip" and "advance the cursor" as one decision. Complements `insights.md:3711-3724` (class-aware bounded retry) and `fails.md:3059-3063`; consider promoting if a third consumer recurs.

### 2026-11-04 — fix-python-loop-supervision — assumption
- **Mistake**: Four loops (analysis fundsignal, opportunity refresh, readiness materializer, template-intent sweep) carried a "never let one bad cycle kill the loop" guard around the cycle body only. The schedule bookkeeping (`DurableSchedule.seed` / `next_sleep_seconds` / `advance`, plain DB statements) sat outside any guard, and in the fundsignal loop the `except` branch itself called `_advance_schedule(retry)`, so the very DB outage that failed the cycle also killed the loop from inside its handler. The tasks were started with bare `create_task` and never retained or given a done-callback, and the three `ConfigWatcher._watch` copies caught only `AioRpcError` and kept no task handle, so a dead loop or watcher logged nothing and the service stayed healthy while producers went stale. The existing `run_forever` tests could not see it: they replaced the exact unguarded seams with `AsyncMock` (`_seed_schedule`, `_tick`) and only stopped the loop with a sentinel.
- **Evidence**: `git show 9892b610:docs/reports/2026-10-21-python-loop-supervision-defect.md` (D-07, D-08; the "`live_loop.run_forever` is the counter-example" note); `git show 0f7365d9^:services/xstockstrat-analysis/app/engine/fundsignal_loop.py` lines 158-161 (the `except` handler calling `_advance_schedule(retry)`, DB I/O) and 164-166 (`run_forever` calling `_seed_schedule()` unguarded); `git show 0f7365d9^:services/xstockstrat-analysis/tests/test_fundsignal_loop.py` lines 496-503 and 511-518 (`_seed_schedule` and `_tick` mocked in the only `run_forever` tests). Fix shape is in `docs/roadmap/features/259-fix-python-loop-supervision/context.md:8,84`.
- **Rule it implies**: A survivability guard must wrap the whole loop body including the bookkeeping that runs before, between and inside its own `except` handler. The handler must not do fallible I/O unguarded. Every long-lived background task must be retained and given a done-callback so death is loud. Add a `run_forever` test where the seam raises once then recovers and assert the loop keeps running (a mocked seam cannot raise; see `insights.md` fix-analysis-owner-scope). Related: `fails.md` fix-config-stream-resilience entry (~3315-3318) (copy a reference loop's failure boundaries, not just its shape).

### 2026-11-04 — fix-marketdata-fundamentals-cache — assumption
- **Mistake**: Feature 211 added `marketdata.fundamentals.source` so the EDGAR axis could tell its rows from vendor rows, but taught only the EDGAR reader to use it. The EDGAR cache check tested `cacheAxis(cached.Source) == snapshotSourceEdgar`, while the two vendor cache checks (`found && time.Since(fetchedAt) <= ttl`) and both quota counts (`CountFundamentalsFetchedToday`, `CountFundamentalsFetchedSince`, `SELECT count(*) ... WHERE fetched_at >= $1`) ignored it. After a `snapshot_source` flip, EDGAR rows were served as vendor data until the TTL ran out, and EDGAR snapshot-cache writes were charged against FMP's day budget and Finnhub's rolling window, so quota read as exhausted early and stale data was served. The new column was a shared-table discriminator, but nobody listed the other readers of the table. The feature's own "never closed" list flagged only the column's reliability for self-heal, not its sibling readers.
- **Evidence**: `git show 5bf18403^:services/xstockstrat-marketdata/internal/service/marketdata_service.go` lines 1711, 1769 (vendor checks without `Source`) vs 1885 (edgar check with it); `git show 5bf18403^:services/xstockstrat-marketdata/internal/repository/marketdata_repo.go` lines 659-672 (counts without `source`); `git show 9892b610:docs/reports/2026-10-21-marketdata-fundamentals-cache-defect.md` (D-51, D-52 and their root-cause line); `docs/roadmap/features/211-edgar-fundamentals-enrichment/context.md:24,63`.
- **Rule it implies**: When a change adds a discriminator column to a table that other code paths already cache from or count over, the spec must grep every reader of that table (freshness checks, quota or window counts, seeds) and give each an explicit source filter or an explicit "all sources" justification. Both directions need a test (an other-source row is a miss; an other-source row is not counted). Same family as `fails.md:345` (config `value_type` change) and `fails.md:2258` (key-format migration): every reader of a changed key or column, not just the one the feature touched.

### 2026-11-04 — fix-offline-book-consistency — assumption
- **Mistake**: `ConfirmOrder` guarded `filled_qty` with a bare `< 0` and never checked `filled_avg_price`, while the adjacent `fees` guard and the sibling `SnapshotOfflinePositions` loop both used explicit `math.IsNaN/IsInf`. NaN compares false under every ordering operator, so `FilledQty < 0` admitted NaN and +Inf; `deriveOfflineStatus(NaN, qty)` falls through `default: FILLED` (`filledQty <= 0` and `< qty` are both false). The poisoned fill was persisted, folded into offline net positions and realized P&L and emitted to portfolio, repairable only by a DB edit. The full pattern sat a few lines above the broken one, so the guards were evidently written field by field, not as one finite-and-range check per request.
- **Evidence**: `git show a053b0e:services/xstockstrat-trading/internal/service/trading.go` lines 894-899 (qty `< 0`; fees with `IsNaN/IsInf`), 863-871 (`deriveOfflineStatus`) and 1156-1163 (Snapshot finite guard); `git show 9892b610:docs/reports/2026-10-21-offline-book-consistency-defect.md` (D-49 Observed and Evidence); fix shape (`isFinite` helper rejecting non-finite or negative fills before the order load) in `docs/roadmap/features/256-fix-offline-book-consistency/context.md` "What" paragraph, which records a rejected combined helper but not this class.
- **Rule it implies**: Validate every float request field for finiteness and range in one expression (`!isFinite(x) || x < 0`); a bare `< 0` or `> max` is a no-op against NaN. When one field in a handler already has the full guard, grep the sibling fields and sibling RPCs in the file for the same shape. Tests carry NaN and +/-Inf rows for each float field, not only a negative row. Nearest prior entries (NaN in a comparison gate, found per site): `fails.md` fix-mcp-server-input-validation (2026-08-19) and 110-wire-signal-confidence-to-position-sizing (2026-09-02).

### 2026-11-04 — fix-edge-owner-scope — assumption
- **Mistake**: Two trader hooks called ledger `QueryEvents` with no owner scope and narrowed the rows in the browser. `usePositionLineage` sent no `streamKey` and kept only the rows matching symbol/account/mode, and `useReconciliationStatus` sent `account:<id>` and filtered on `event_type`. Other users' events therefore reached the browser and were simply not rendered, so the UI looked correct and no behavioural test could fail. The gap showed up only in a static scan (debt-radar D-25), not in any test. The trader BFF forwarded the request verbatim, and the ledger read had no owner predicate.
- **Evidence**: `git show a053b0e:services/xstockstrat-ui/src/hooks/usePositionLineage.ts` (no `streamKey`; `resp.events.filter(...)` on symbol/account_id/trading_mode); `git show a053b0e:services/xstockstrat-ui/src/hooks/useReconciliationStatus.ts` (comment "fetch by stream_key and filter client-side"); `git show 9892b610:docs/reports/2026-10-21-edge-owner-scope-defect.md` (D-25 Observed and Evidence); fix in `docs/roadmap/features/263-fix-edge-owner-scope/context.md` Archive Synthesis.
- **Rule it implies**: A client-side `.filter(...)` over a list RPC's response is a signal that the server returned more rows than the caller may see. Review every such filter on a user-facing read for "does the server already restrict this to the caller?". Test owner scoping by seeding a second user's row and asserting it is absent from the response on the wire (or from the SQL), because a rendered-UI assertion passes with or without the leak. Complements `insights.md:602-604` (overwrite ownership fields at the BFF) for the read path.

### 2026-11-04 — fix-config-stream-resilience — assumption
- **Mistake**: A stream-reconnect contract has two halves, and only the client half was hardened earlier. The `fix(node): one guarded, backed-off reconnect per failed WatchConfig stream` sub-bullet inside squash commit `69c8554f38` ("fix: resolve the 8 open 2026-10-03 defects (#1219)") changed the Node `ConfigWatcher` only. The server half was never audited: config's `WatchConfig` dropped a subscriber from its map on a broadcast error and logged only a warning without `err`, and left the call open when the initial snapshot rejected. The LISTEN client had no `error`/`end` handler, so a dropped DB socket produced no signal at all. The client reconnect safety net fires only when the stream ends, so on every one of these server paths it never ran. Config kept serving its in-memory snapshot, `SetConfig` kept persisting without broadcasting, and every watcher stayed stale until config restarted, with nothing erroring or alerting. The same service family had a sibling slip: callback-style async gRPC handlers (config `getConfig`, config `setConfig`, ledger `appendEvent`) awaited the DB outside their `try`, so a rejected promise never reached `callback`; the caller hung to its own deadline (forever if it set none) and the rejection was unhandled, which is fatal by default on Node 24. Tests that stub `pool.query`/`pool.connect` as resolving cannot see it; it was found only by a static scan (debt-radar D-06), and the fix was per-site with no recorded sweep of the other handlers.
- **Evidence**: `git show 69c8554f38` (squash body; client-only change); `git show 9892b610:docs/reports/2026-10-21-config-stream-resilience-defect.md` (D-05, D-06, D-35, D-58 Observed and Evidence; Root cause hypothesis: "client-side reconnect logic (fixed in `69c8554`) never fires" and "D-06 is the same 'await before try' slip in three handlers"); `git show a053b0e:services/xstockstrat-config/src/grpc/configServiceImpl.ts` lines 315-319 and 447-462; `git show a053b0e:services/xstockstrat-ledger/src/grpc/ledgerServiceImpl.ts` lines 74-75; `docs/roadmap/features/258-fix-config-stream-resilience/context.md` Archive Synthesis (records the end-call fix and `69c8554` as a pointer only; D-06 appears only as the fix, "return gRPC code 13 on a DB rejection").
- **Rule it implies**: When fixing a reconnect/resubscribe loop on one side of a long-lived stream, list every server-side path that drops, skips or fails a subscriber and require each to end the call with an error status, with a test that injects the server fault and asserts the call terminates. A client retry that triggers only on stream termination is a silent no-op against a server that fails silently. Give the server's change feed (here the pg LISTEN socket) its own `error`/`end` handling; a feed that dies quietly looks healthy because the service still answers from cache. In a callback-style gRPC handler every awaited call that can reject sits inside a `try` whose `catch` calls `callback` with a gRPC error; give each handler a test whose DB or pool stub rejects and asserts the callback is invoked with an error, and when fixing one handler grep all sibling `async` handlers in the Node leaves.

### 2026-11-05 — fix-analysis-admin-formula-refusal — assumption
- **Mistake**: The initial design marked only `PERMISSION_DENIED` (the admin-scope refusal) as "formula not readable" while keeping `NOT_FOUND` as a silent skip. The daily refresh and readiness materializer use owner-only metadata (no admin bit), so indicators answers `NOT_FOUND` there; they overwrote the marker with a quiet skipped-component row valid ~24 h, non-admin owners never saw it, and with the fundamentals gate ON a refused `GetFormula` (recorded as a fundamentals failure) sent the opportunity/heal paths to `unavailable` before `ExecuteFormula` was ever called — the two stores disagreed. A second near-miss: a fix to a shared helper's cache (`_formula_fundamentals` returns `[]` for a refusal) would have poisoned a cache shared across owners in the boot recompute pass.
- **Evidence**: `docs/roadmap/features/289-fix-analysis-admin-formula-refusal/design.md` § Chosen Approach, § Fundamentals gate; `services/xstockstrat-analysis/app/handlers/servicer.py:1901-1934,3074-3086,5764-5832`.
- **Rule it implies**: map every status code an RPC returns for one refusal across ALL caller scopes (admin, owner, scheduled/owner-only metadata) to one outcome (reinforces 2026-10-22), and when a fix changes how a helper classifies an owner-dependent read, enumerate every caller incl. gate-conditional ones and every cache keyed without the owner.

### 2026-11-05 — fix-config-keys-drift — assumption
- **Mistake**: Two design assumptions survived several rounds.
  - "A periodic server re-send proves client liveness" (round 1). The re-send replays a cached
    payload, so it masks a dead pg LISTEN feed or a wedged query slot. That makes the confirmed
    staging indicators stall undetectable by construction.
  - "A kind-wide REPORTED policy is a harmless way to tolerate known findings" (round 4). It
    silently disabled a promoted rule (`@feature-278 @AC-7`) for every future finding of that kind.
- **Evidence**: 295 context.md, round 1 B2, round 3 M3, round 4 MAJOR-1;
  `docs/sdd/business-rules/platform.feature:840-845`.
- **Rule it implies**:
  - A liveness signal must exercise the component that can fail (the LISTEN socket, the query path),
    not a cache in front of it.
  - To tolerate known findings, enumerate them with an owner in the shrink-only baseline. Never
    relax a whole finding kind.

### 2026-11-02 — filter-otc-symbols — config
- **Mistake**: A design gate counted any `--final` finding on the reader file as a key hit, and was declared safe because
  `scripts/config-wiring.json` had no entry for that file. Baseline entries carry no `file` field (`sameId` accepts a
  file-less entry), while the raw findings do: a `read-unseeded` finding is attributed to the smallest runtime reader
  file. `portfolio_service.go` is that reader for three baselined keys, so the gate would have failed on every run.
  Both the proposer and the round-2 adversary made the same mistake.
- **Evidence**: `scripts/check-config-wiring.mjs:609,637,679,743`; `scripts/config-wiring.json:642-658`;
  `docs/roadmap/features/282-filter-otc-symbols/implementation-spec.md` Step 5 Verification block 4 (feature 282
  design amendment, round 3, 2026-11-02).
- **Rule it implies**: Check a reader-file hit identity against the raw `--final --json` findings of the merge-base,
  never against `scripts/config-wiring.json`, and count a finding on an existing file only if it is new versus the base.

### 2026-11-06 — fix-config-keys-drift — assumption
- **Mistake**: The design retired a shared test seam and made the new model strict ("tokenizer
  retired", "no default namespace"), but recon sized the test blast radius by name only. It listed
  278's `baseline 2/3` and `skill 3` as the owned rewrites and missed every fixture-driven test that
  reaches the old seam indirectly. These are seed 1-9 and baseline 4, which call `buildStoredSet`, and
  join 1-8 and ratchet 1-9, whose migration-only fixture roots have no stored JSON and no receiver
  registry, so every read turns `unattributed`. That is about 27 tests in all. Neither Step 3 (tests)
  nor Step 4 (service) listed them in **Files**, so Step 4's Verification could not pass without an
  unlisted change. The new cases also had to fix interfaces the spec left open: the receiver registry
  shape, the `inputs_sha256` stamping, and the `read-unseeded` id form. Execute halted at Step 3
  (`blocker:3`), and the operator resolved it by running Steps 3 and 4 as one atomic unit.
- **Evidence**: `docs/roadmap/features/295-fix-config-keys-drift/recon.md:314` (R13);
  `design.md:171-175,193`; `implementation-spec.md` Step 3 / Step 4; `scripts/config-wiring.test.mjs`
  (`join *`, `ratchet *`, `baseline 4`, seed tests); 295 context.md, operator decision on blocker:3,
  2026-11-06.
- **Rule it implies**: When a design deletes or tightens a function or file format that tests use,
  recon must grep the test files and fixture roots for callers and for inputs the strict model now
  requires. Each hit is either listed in a step's **Files** or explicitly retired. Any interface a
  test fixture has to construct (registry shape, hash inputs, finding ids) must be pinned in the
  design, not left to the test step.

### 2026-11-07 — fix-config-keys-contract — migration
- **Mistake**: A contract migration that embeds operator-signed data (an allowlist VALUES block) was first designed with the recovery "re-sign and redeploy". Re-signing edits the embedded block after the migration is on `main-dev`, i.e. edits an applied `.up.sql` (F-01). The same design also changed a parking rule to be "symmetric" without checking it against the committed staging report; the rule then made the migration's own two-way oracle raise on the one real row (`scripts/config-heal/report-staging-041.jsonl:25-26`). Both were caught only by the adversary in rounds 2 and 5.
- **Evidence**: `docs/roadmap/features/296-fix-config-keys-contract/context.md` (rounds 2 and 5); `design.md` §0, §3 step 3; `scripts/config-heal/signoff.md:3`.
- **Rule it implies**: For any migration with embedded data, every failure must be cleared by repairing DATA (then `migrate force <n−1>` + `up` with the file unchanged); take the sign-off in a rolled-back rehearsal of the exact file immediately before merge and pin `sha256(file)` in CI. Any rule that selects rows must be run against the committed real data at design time, not only against fixtures.

### 2026-11-08 — fix-config-keys-contract — merge-gate
- **Mistake**: An operator-gated step (Step 16: sign R's embedded allowlist) was left pending while the integration PR was merged. The PR description said "do not merge before Step 16", but nothing mechanical enforced it. R, with an empty allowlist, then ran in the dev deploy's PRE_DEPLOY migrator, refused on the 5 staging twins and left config dirty at 44; every later migrator run (including DO's automated rollback to the pre-merge image) stopped at the dirty guard until the data was repaired by hand.
- **Evidence**: `docs/roadmap/features/296-fix-config-keys-contract/implementation-spec.md` D8; `context.md` (2026-11-08); `scripts/config-heal/signoff.md` ("Feature 296 — R sign-off").
- **Rule it implies**: A change whose migration can refuse on real data must not be mergeable until the operator-gated sign-off is done: open the integration PR as a draft until then, or add a CI check that fails while the embedded allow block is empty and the sign-off section is absent. After a refusal, edit data, never the migration file (F-01), then clear the dirty flag in the same transaction as the repair.

### 2026-11-06 — batch-execute-token-reduction — assumption
- **Mistake**: We assumed `.gitignore`'s `**/node_modules/` hides the `node_modules` symlink that batch-execute writers create in linked worktrees. A pattern ending in `/` matches directories only, and a symlink is not a directory, so the symlink (and a symlinked `.husky/_`, which no pattern covers) shows as untracked and a writer's `git add -A` would commit it. Latent since writerRules item 2 began symlinking `node_modules`.
- **Evidence**: `.gitignore:23` (`**/node_modules/`); `.claude/workflows/sdd-batch-execute.js:126` (symlink step); empirical check in `/sdd-design` round 3 of 301 (`docs/roadmap/features/301-batch-execute-token-reduction/context.md:89`).
- **Rule it implies**: Anything a workflow symlinks into a worktree must be ignored with a non-directory, root-anchored pattern (`/node_modules`, not `node_modules/`); for worktree-local artefacts append it idempotently to `$(git rev-parse --git-common-dir)/info/exclude` rather than editing `.gitignore`.

### 2026-11-08 — batch-execute-token-reduction — assumption
- **Mistake**: We designed workflow writer stages to repair the main checkout from inside their worktrees: install dependencies there, write logs under the shared `.git`, and run `git -C <main checkout>`. We also assumed a broken `core.hooksPath` would fail loudly. None of this holds:
  - A `isolation:'worktree'` agent is refused any operation that targets the main checkout (`cd` into it, `git -C` it, redirects into its `.git`).
  - Writes made through symlinked `node_modules` (`pnpm install`, which also runs husky `prepare` and rewrites the shared `core.hooksPath`) are invisible to that guard.
  - A `core.hooksPath` naming a missing directory makes `git commit` succeed with no hook and no warning.
- **Evidence**: PR-0 spike runs `wf_51d30eaf-c83` and `wf_3f24944b-f87` (`docs/roadmap/features/301-batch-execute-token-reduction/context.md` § "PR-0 spike (FR-9)" and § "PR-0 re-spike (D23)"). The silent-skip check is in the D25 entry there. The resolution is in `docs/roadmap/features/301-batch-execute-token-reduction/design.md` § Chosen Approach (D23–D27).
- **Rule it implies**: Main-checkout state must never be changed by a worktree agent: hook wiring, `node_modules`, `.git/info/exclude`. Make it a precondition the main session satisfies. Preflight checks it read-only, and every committing stage re-checks it. Keep agent logs in a worktree-local excluded directory. Spike any agent-runtime assumption (tool reach, guard rules, hook firing) before designing around it.

### 2026-11-09 — batch-execute-token-reduction — assumption
- **Mistake**: We wrote agent prompts that branch on a command's exit status and assumed the Bash tool reports it. Examples: `test -e`, `grep -q`, `git diff --quiet`, a fully redirected `git commit`. For a command that prints nothing, the tool shows "(Bash completed with no output)" with no error flag on both success and failure, so the agent guessed.
  - Spike run A reported a failing `test -e .husky/_` as exit 0.
  - Run B reported `hook=0` while an `info/exclude` line was absent.
- **Evidence**:
  - `docs/roadmap/features/301-batch-execute-token-reduction/context.md` § "PR-0 spike close, runs A and B (D31)" (`wf_617a0ba5-58a`, `wf_b9d83e65-5be`), and `recon.md` § "Amendment recon 3".
  - Resolution: `design.md` (D32/D34, `RC`). A sibling of the 2026-11-08 entry above: an assumed tool behaviour that a spike disproved.
- **Rule it implies**: Any skill or workflow prompt that branches on an exit status makes the command print that status (`<cmd>; echo "rc=$?"`) and decides by the printed `rc=` line, never by the tool's display. Spike that the worktree guard accepts the form before relying on it.

### 2026-11-09 — config-dead-rows-prune — recon
- **Mistake**: Recon's business-rules scan (`scenario-recon`) ran once at the start and listed one C-16 CHANGE (295 @AC-15). A dependency feature (304, PR #1479) merged to `main-dev` mid-design and added a second durable scenario that asserts the same key stays (304 @AC-12 Then #3, plus a binding comment tied to the baseline owner). It surfaced only in round 3, after the operator had signed off a CHANGE that no longer covered the full set; the operator then declined the second CHANGE and the design lost one signed tuple.
- **Evidence**: `docs/roadmap/features/305-config-dead-rows-prune/context.md` (design round-2/3 gate blocks); `services/xstockstrat-ledger/acceptance/config-keys-relative-consumers.feature:11-17`; `recon.md` § Post-304 refresh.
- **Rule it implies**: When a feature the design depends on or overlaps merges mid-design, re-run `scenario-recon` and the codebase scouts against the merged tree before the next debate round, and ask for every C-16 CHANGE sign-off in one batch up front rather than per discovery.

### 2026-11-10 — config-dead-rows-prune — test-blast-radius
- **Mistake**: The design added a second row to the shared `config.config_markers` table (a replay latch). Recon and the spec listed the gate tests that read the baseline, but not the config-service test that scans every migration for `INSERT INTO config.config_markers` and asserts there is exactly one writer. It failed in the first full suite run (331/332) and blocked the atomic unit until the operator approved a one-test edit outside the step's Files.
- **Evidence**: `services/xstockstrat-config/src/__tests__/dormantAlias.test.ts` ("exactly one migration writes the marker row"); `docs/roadmap/features/305-config-dead-rows-prune/implementation-spec.md` Deviation Log; 306's open question already named `dormantAlias` as a trap but 305's recon did not read it.
- **Rule it implies**: When a design writes to a table that an earlier feature treats as single-writer or fixed-shape, grep the service's tests for that table name and for scans over the migrations directory (`readdirSync(MIGRATIONS_DIR)`), and list every hit in a step's Files before the unit starts — the same recon rule as 2026-11-06, extended from the wiring gate to service tests.

### 2026-11-09 — fix-sandbox-memory-cap — assumption
- **Mistake**: The product spec asserted the design "does not depend on" the open runtime question (O-3) and named a "post-deploy smoke" step of `/sdd-execute` as its owner, while the chosen mechanism read `/proc` fields a userspace kernel may not render and no such step exists. Four debate rounds each found a new way the control could be silently blind (single signal, mis-arming from an inherited limit, a "never armed" false alarm, an unobserved limits file), the same runtime-image gap as 209.
- **Evidence**: `docs/roadmap/features/300-fix-sandbox-memory-cap/context.md` rounds 1-4 gates; `product-spec.md` § Deferred Verification (rewritten).
- **Rule it implies**: When a control's effectiveness depends on a runtime-only fact, write that dependency into the spec, make the startup probe verify it (not just that the fields exist), and name an owner that actually exists, or call the follow-up advisory and say nothing enforces it.

### 2026-11-10 — block-fundamentals-strategy-on-etf — assumption
- **Mistake**: The design mapped a vendor client's "no fundamentals" error to absence (`ErrNoFundamentals` → NotFound). Impl-spec review showed that path is reached ONLY on an outage, because Multi `continue`s past every `fetchOne` error. Following the design would have reclassified default-provider outages as permanent absence and refused real equities. Separately, recon offered (and the operator first picked) ETF detection via a Finnhub `profile2` type field that does not exist.
- **Evidence**: `services/xstockstrat-marketdata/internal/finnhub/finnhub_client.go:67`; `services/xstockstrat-marketdata/internal/finnhub/finnhub_client_test.go:228-238`; `docs/roadmap/features/215-block-fundamentals-strategy-on-etf/context.md` (Archive Synthesis, Scars).
- **Rule it implies**: Before mapping a vendor error or field to a semantic state, trace every control path that reaches it, or confirm the field is in the decoded struct. Do this before offering the option to the operator. Extends the earlier absence-vs-error entries.

### 2026-11-10 — block-fundamentals-strategy-on-etf — assumption
- **Mistake**: The post-deploy proof step specified checks the available tooling could not perform:
  - "SCHD excluded from `evidence_symbols`", but that field is an `int32` count;
  - a `ScoreStrategy` refresh, but no MCP tool existed for it;
  - an opportunity skip row for SCHD, but SCHD was not in the universe;
  - "ETF label set", but the cache is cold on the first read after a deploy.
  
  Launch was held about three weeks over three verification sessions, and needed a new feature (283) to make the score check reachable.
- **Evidence**: `packages/proto/analysis/v1/analysis.proto` (`StrategyScore.evidence_symbols`); `docs/roadmap/features/215-block-fundamentals-strategy-on-etf/context.md` (2026-10-15, 2026-11-02 and 2026-11-04 staging sessions).
- **Rule it implies**: At impl-spec review, check every post-deploy verification item against the concrete tool and response field that will observe it, including cold-cache and universe preconditions. An unreachable check is a spec defect.

### 2026-11-10 — block-fundamentals-strategy-on-etf — config
- **Mistake**: The ETF-label mismatch was diagnosed by ranking hypotheses ("likeliest" quota-seed over-count, a Debug-only error, an empty profile), and two features followed: 255 fixed a real but non-causal over-count, and 230 added the visibility. Once 230's Info records existed, the real cause turned out to be an expired or rejected FMP API key (`/stable/profile` HTTP 401 on every fill), fixed by key rotation with no code change. This extends the feature-230 silent-filler entry, which ended at "root cause unconfirmed".
- **Evidence**: `docs/roadmap/features/215-block-fundamentals-strategy-on-etf/context.md` (2026-10-15 and 2026-11-04 staging sessions).
- **Rule it implies**: When a vendor-backed path silently produces nothing, first verify the credential with one direct authenticated call, or check the error class in logs, before ranking code hypotheses.

### 2026-11-10 — fix-sandbox-seed-keys — assumption
- **Mistake**: The operator-only G1 staging gate was written as "integration PR merge held until the G1 output is recorded".
  - Under batch-execute and merge-train, the migration merged (#1334) before G1 ran, and later migrations (032–034) landed on top.
  - The gate became a post-hoc check, and its pass condition had to be rewritten for the post-migration shape.
  - Related to the earlier missed-manual-gate entry, but here an automated merge overtook a prose gate.
- **Evidence**: `docs/roadmap/features/243-fix-sandbox-seed-keys/context.md` (Archive Synthesis, Scars & Permanent deviations).
- **Rule it implies**: A pre-merge manual gate must block mechanically (a required check, a draft PR, or a merge-train exclusion on the PR carrying the migration), not as prose in context.md. Alternatively, write the gate so it can also be evaluated after the merge.

### 2026-11-10 — fix-sandbox-seed-keys — assumption
- **Mistake**: The first version of the read-only post-migration check FAILed any healed row whose value differed from the migration literal. A legitimate operator edit made after the migration (staging `timeout_ms = 15000`) therefore read as a failed heal.
- **Evidence**: `services/xstockstrat-indicators/app/maintenance/sandbox_keys_check.py` (`evaluate()`).
- **Rule it implies**: A post-migration verifier treats shape (keys, scopes, secret flags) as pass/fail. A value mismatch whose `updated_by` is not the migration sentinel is an operator note, not a failure.

### 2026-11-10 — signal-watchlist-expiry-pruning — migration
- **Mistake**: Migration and feature numbers were chosen by scanning `main-dev`, and collided with unmerged harness branches.
  - The feature number collided (280→281).
  - Config 035 collided with feature 280's 035/036.
  - The result was three operator merge-order rulings, one of them later reversed.
  
  golang-migrate has no out-of-order guard. A lower-numbered migration landing after a higher one is silently skipped in deployed environments, and static checks still pass.
- **Evidence**: `services/xstockstrat-config/migrations/037_portfolio_signal_prune_interval.up.sql`; `docs/roadmap/features/281-signal-watchlist-expiry-pruning/context.md` (Archive Synthesis, Scars).
- **Rule it implies**: Feature numbers are now reserved atomically by `scripts/sdd-allocate-feature-number.sh`, so this rule concerns migration numbers. Before reserving a migration NNN, scan every origin ref (`git log --remotes=origin -- '<dir>/NNN_*'`), and re-check after the final rebase. Candidate Constitution rule: a CI gate that a new migration NNN exceeds the base branch max.

### 2026-11-10 — signal-watchlist-expiry-pruning — config
- **Mistake**: Feature 278's shrink-only `config-wiring` ratchet merged mid-flight and invalidated a design that had been approved with an unseeded config key (the 227-D2 waiver). The fix took a design amendment, a new seed migration and a 3-round re-debate. The step-time checker's `PENDING` never fails, so only `--final --json` against a merge-base baseline caught it.
- **Evidence**: `scripts/check-config-wiring.mjs`; `services/xstockstrat-portfolio/internal/service/signal_prune_test.go` (`TestSignalPrune_IntervalReadsSeededRow`).
- **Rule it implies**: Every new read key ships its seed migration in the same commit as its reader, never before or after. Gate it with `--final`, not the step-time check.

### 2026-11-10 — filter-otc-symbols — assumption
- **Mistake**: The spec put a service step that adds helpers (`markWarmIfServable`, `liveFetchAllowed`) before the step that calls them. A Step-5-only commit fails `golangci-lint` `unused`, because the helpers have no non-test caller until Step 7. Execution halted at Step 5. The operator folded Step 6's tests into the Step 5 commit and marked both steps done together.
- **Evidence**: `docs/roadmap/features/282-filter-otc-symbols/context.md` (Archive Synthesis, Scars).
- **Rule it implies**: A Go step that adds an unexported helper also adds its first production caller, or carries its test in the same step. `/sdd-spec` flags "helper here, caller in a later step" as a lint-red split.

### 2026-11-10 — fix-analysis-admin-formula-refusal — assumption
- **Mistake**: Triage named a culprit without checking it against the refusing predicate, and mis-dated the evidence.
  - The lead formula (`fundsignal.scoring_formula_id`) was `SYSTEM_AUTHOR`, which `_can_read_formula` always allows, so it could never trigger the admin refusal.
  - The burst dates were shifted by a day, because a `[1d]` metric bucket at timestamp T counts the preceding 24 h.
  
  Both errors went into the product spec and the defect report, and had to be corrected append-only at review.
- **Evidence**: `docs/roadmap/features/289-fix-analysis-admin-formula-refusal/context.md` (Archive Synthesis, Scars).
- **Rule it implies**: Before a triage names an object as the cause of a refusal, run it through the server's refusal predicate. Label range-vector counts by the window they cover (T-24h..T), not by the sample timestamp.

### 2026-11-10 — fix-analysis-admin-formula-refusal — assumption
- **Mistake**: Impl-spec review needed 7 rounds, mostly on test construction the spec had not grounded:
  - circular imports between test modules;
  - harness fakes that made assertions vacuous: `make_servicer()` with no pool plus an `except Exception` swallow, and a stock "never awaited" cache;
  - a `_FakeOppRepo` that mirrors the SQL floor/source, must be extended for each new provenance marker, and whose `replace_symbols` drops `action`.
- **Evidence**: `services/xstockstrat-analysis/tests/test_unreadable_formula.py`; `services/xstockstrat-analysis/tests/test_analysis_servicer.py` (`_FakeOppRepo`); `docs/roadmap/features/289-fix-analysis-admin-formula-refusal/context.md` (Archive Synthesis, Scars).
- **Rule it implies**: At `/sdd-spec`:
  - map the import graph of the test modules a step touches, and pick a cycle-free home;
  - list in Files every fake that emulates production filtering (`_FakeOppRepo`, UI `mock-backend.ts` `MARKERS`/floor) whenever a new structural marker is added;
  - pair each "never called" or "written" assertion with a positive `await_count` or row-existence check.

### 2026-11-10 — fix-ctx-cancel-warn-flood — assumption
- **Mistake**: The design required a fixed bound to be "sized from a measured `InsertBars` p99", and the spec escalated this to a BLOCKING pre-PR staging timing. `InsertBars` has no trace span (pgx is untraced), and the executor had no staging DB access, so the gate could not be met. It ended in an operator waiver sized from a proxy (whole-request `GetBars` Tempo ceiling 2.70 s → 5 s), plus an out-of-scope measurement script.
- **Evidence**: `services/xstockstrat-marketdata/internal/service/marketdata_service.go` (`barsCacheWriteGrace`); `scripts/measure-insertbars-cost.py`; `docs/roadmap/features/290-fix-ctx-cancel-warn-flood/context.md` (Archive Synthesis, Permanent deviations).
- **Rule it implies**: Before mandating "size from measured pNN" at design time, confirm the metric exists (a span or `pg_stat_statements`) and that the executing agent can reach it. Otherwise name the proxy measurement and its safety factor up front. Refines the 2026-11-04 fix-ctx-cancel-warn-flood design insight ("size a fixed resource bound from a measured p99").

### 2026-11-10 — fix-ctx-cancel-warn-flood — assumption
- **Mistake**: Two test-authoring errors, both fixed by snapshotting state at call entry:
  - A detached-write deadline test asserted against a `time.Now()` taken before the call. That can never satisfy `deadline <= start + grace`.
  - A store fake read `Timeframe` after return, while `truncateBars` clears the shared slice's deprecated string in place.
- **Evidence**: `services/xstockstrat-marketdata/internal/service/marketdata_service_test.go` (`recordingBarsStore` records `entryTime`/`Timeframe` at `InsertBars` entry); `services/xstockstrat-marketdata/acceptance/fix-ctx-cancel-warn-flood.feature` (@AC-6).
- **Rule it implies**: Recording fakes snapshot every ctx property and mutable argument field at call entry, and deadline bounds are asserted relative to that entry time.

### 2026-11-10 — fix-marketdata-dead-symbol-ingest — migration
- **Mistake**: The config migration number was chosen as "last on `origin/main-dev`"+1 (`035`). `035_smoke_rpc_user_id` and `036_smoke_writes_enabled` already exist in repo history, so the number was unusable even though it was absent from the current tree. It was then overtaken by `037` landing on main-dev and by sibling branches claiming 038–041, and moved to `042`.
- **Evidence**: `services/xstockstrat-config/migrations/042_*`; `docs/roadmap/features/291-fix-marketdata-dead-symbol-ingest/context.md` (Archive Synthesis, Scars).
- **Rule it implies**: When grounding a migration number, check `git log --all -- '<migrations>/NNN*'` and every `origin/feature/*` tail, not just the main-dev tree. The final number is still max(`origin/main-dev`)+1 at merge.

### 2026-11-10 — fix-marketdata-dead-symbol-ingest — assumption
- **Mistake**: The Step 3 migration-shape test copied a precedent helper that splits SQL on every `;`. The new migration's description literal contained a `;`, so the INSERT was truncated and the first GREEN failed on a correct migration. The precedent `retiredPortfolioSnapshotInterval.test.ts` still has the naive split. It stays latent until its migration text contains a `;`.
- **Evidence**: `services/xstockstrat-config/src/__tests__/barIngestBackoffSeedMigration.test.ts` (quote-aware split); `services/xstockstrat-config/src/__tests__/retiredPortfolioSnapshotInterval.test.ts`.
- **Rule it implies**: Migration-file shape tests strip `--` comments and split only outside single-quoted literals. Treat a copied test helper's parsing as an assumption to check against the new input.

### 2026-11-10 — fix-marketdata-dead-symbol-ingest — assumption
- **Mistake**: The spec explicitly ordered every test step before its paired service step (1→3→2→5→4→7→6→8, "execute first" wording added after review). The batch-execute workflow still ran Steps 2, 4 and 6 before their paired tests. RED was recovered only through scratch working-tree tests and reverts, each needing its own Deviation Log entry. The executor followed step numbers, not the declared order. This is a different cause from the spec-order entry for the same symptom.
- **Evidence**: `docs/roadmap/features/291-fix-marketdata-dead-symbol-ingest/context.md` (Archive Synthesis, Scars).
- **Rule it implies**: `/sdd-execute` and `/sdd-batch-execute` honour a spec's Step Dependencies execution order, or the spec numbers its test steps first. An order fixed only in prose does not take effect.

### 2026-11-10 — fix-marketdata-dead-symbol-ingest — config
- **Mistake**: Recon and design both prescribed registering a new key in `scripts/config-wiring.json` (recon: "as `read-unseeded`"). That file is a shrink-only baseline of FINDINGS. A key seeded and read under the identical string produces no finding, so the entry would fail as `STALE`. That was true at ship time; the key form later moved to relative under 296/304. This was caught only at `/sdd-spec`.
- **Evidence**: `scripts/config-wiring.json`; `docs/patterns/config-governance.md` § Wiring check.
- **Rule it implies**: A new key is registered by its seed migration plus its reader, never by a `config-wiring.json` entry. Verify with `check-config-wiring.mjs --keys <key>` and `--final`, both of which should be silent.

### 2026-11-10 — fix-analysis-live-loop-budget-seed — migration
- **Mistake**: Two in-flight features seeded the same config rows: 293's `043` and 295's heal `041`, both at 50/60.
  - 293's overlap scans compared only migration *numbers* and recorded "no duplicate key".
  - The collision surfaced only when PR-2 merged `origin/main-dev`. At that point 043's value-only down would have deleted 041's rows on rollback.
  - The fix restricted the down to rows still carrying `updated_by = 'system:config-migration-043'`, reversing a guard the design had rejected.
- **Evidence**: `services/xstockstrat-config/migrations/043_analysis_live_loop_keys.down.sql:4,11`; `services/xstockstrat-config/migrations/041_heal_config_keys_to_reader_catalog.up.sql`; `docs/roadmap/features/293-fix-analysis-live-loop-budget-seed/acceptance.feature:104` (@AC-13).
- **Rule it implies**:
  - A seed migration's down deletes only rows it can prove it wrote (its own `updated_by` sentinel), never "rows equal to the seeded value".
  - The overlap scan for any config migration greps sibling branches for the same `(namespace, key)` strings, not just migration numbers. Re-run it after every main-dev merge.
  - Candidate F-* rule.

### 2026-11-10 — signal-map-instrumentation — assumption
- **Mistake**: 294 built and tested a throttled reconnect log, a clean-end INFO and a 2 s retry in the indicators config watcher (AC-38, AC-50). Concurrent feature 295 replaced that loop with a byte-identical shared `watch_core.py` (1–30 s jittered backoff, WARN on every end). 294's merge-order rows did not cover 295, so the clash surfaced only at the pre-merge `origin/main-dev` merge. The work and its tests were dropped, and two acceptance scenarios were trimmed (AC-38 to its gauge clause, AC-50 to its portfolio half).
- **Evidence**: `services/xstockstrat-indicators/app/config/watcher.py` (`_apply` override); `services/xstockstrat-indicators/acceptance/signal-map-instrumentation.feature` (`# Superseded by feature 295`).
- **Rule it implies**: Before a test step that changes a shared runtime loop (config watcher, stream consumer), re-run the overlap scan against in-flight features that touch that loop, not just the same files. Treat a byte-identical shared module owned by another feature as a hard stop.

### 2026-11-10 — signal-map-instrumentation — assumption
- **Mistake**: Two environment assumptions failed:
  - The test design assumed an observable gauge reports "no point" once its callback stops observing. Node sdk-metrics 1.25's cumulative storage re-exports the last value, so the assertion carried over from Python could not hold in Node.
  - `golangci-lint --modules-download-mode=mod` silently rewrote `go.mod`, making a test-only `otel/trace` import a direct requirement. That put a file outside the step's Files.
- **Evidence**: `services/xstockstrat-ledger/src/__tests__/` (telemetry gauge tests); `docs/roadmap/features/294-signal-map-instrumentation/context.md` (Archive Synthesis, Scars).
- **Rule it implies**: Assert gauges in the weak form ("never sees a newer value") across runtimes. After any Go lint run with `-mod=mod`, check `git diff go.mod go.sum` before staging.

### 2026-11-10 — fix-config-keys-drift — config
- **Mistake**: Feature 278 shipped a parity gate whose baseline accepted 124 known findings (19 form-mismatch, 5 seeded-unread, 100 read-unseeded) with no fixing owner.
  - The drift the gate was built to catch persisted until it surfaced as a SEV-2: the fundamentals producer ran on code defaults, and the production UI read staging values.
  - The gate also mirrored CONFIG-9's "no convention" stored-form rule, so the documented and enforced contracts disagreed.
- **Evidence**: `scripts/config-wiring.json` (baseline drained 131 → 6 in 295 Step 36); `scripts/check-config-wiring.mjs --doc-check`; `docs/sdd/constitution.md` C-05 row.
- **Rule it implies**: Every gate baseline entry names an existing fixing feature or defect. A gate's rule text and its governing doc are checked against each other mechanically. Proposed Constitution ID: C-19 "no ownerless baseline".

### 2026-11-10 — fix-config-keys-drift — migration
- **Mistake**: Test fixtures were planned as `-- fixture` tuples inside a migration's embedded, operator-signed allowlist. A tuple embedded in a migration is live on every real database.
  - The planned fixture, the operator-unsigned staging `fundsignal.enabled` tuple, could never be signed.
  - A replay assertion said "the latest run deleted nothing". That is false under a latched no-op whose latest run is the first run.
  - Both surfaced only in integration-PR CI.
- **Evidence**: `scripts/migration-assertions/fixtures-pre-041.sql`; `scripts/migration-assertions/config-041.sql`; `scripts/migration-rerun.sh`.
- **Rule it implies**: Fixture rows for an embedded-data migration live only in harness fixture SQL. Replay assertions are scoped to runs after the baseline run (`run_at > run_a`).

### 2026-11-10 — fix-config-keys-drift — assumption
- **Mistake**: C-16 promotion wrote AC-28 into the durable config suite with pre-renumber text (`migrate force 35`, `dirty 036`). The feature's `acceptance.feature` had been reworded to `force 40` / `dirty 041` on 2026-11-06. The only 035→040 mapping lived in design.md and implementation-spec.md, which archival deletes.
- **Evidence**: `services/xstockstrat-config/acceptance/fix-config-keys-drift.feature` (AC-28) vs `docs/roadmap/features/295-fix-config-keys-drift/acceptance.feature` (AC-28).
- **Rule it implies**: Promotion copies scenarios from the branch-tip `acceptance.feature` at land time, never from a plan block written earlier. After any renumber, grep the promoted suites for the old numbers.

### 2026-11-10 — fix-config-keys-contract — assumption
- **Mistake**: The DB replay harness (`migration-rerun.sh` + `config-044.sql`) was written and "verified" with only `bash -n` and an offline `pglast` parse, never against a running database. CI then found one fatal defect per run, each hiding the next:
  - `shasum` missing from the container;
  - a heredoc command substitution that `shfmt` rejects;
  - SIGPIPE (exit 141) from `grep | head` under `pipefail`;
  - psql `\quit 1` exiting 0;
  - `by` reserved in a PL/pgSQL record reference;
  - two rounds of a "no value printed" heuristic matching the SQL that golang-migrate echoes.
  
  Each fix cost a full CI cycle.
- **Evidence**: `scripts/migration-rerun.sh` (`sha256_of`); `scripts/migration-assertions/config-044.sql` (`author` column); `docs/roadmap/features/296-fix-config-keys-contract/context.md` (Archive Synthesis, Scars); pre-archive specs at `2d91b5671335fcce267679b50caa494440205f51`.
- **Rule it implies**: A migration-harness change is run end to end against a scratch Postgres before push, or the spec budgets the CI iterations explicitly. Prove that a secret is absent by grepping for the exact plaintext fixture value, never with a pattern over migrate's error output.

### 2026-11-10 — fix-config-keys-contract — assumption
- **Mistake**: Two promotion-time assumptions failed in one rollout:
  - C-16 promotion of the feature's `@AC-*` scenarios was assumed to happen at integration, or to be flagged by `/promote`. The integration PR merged without it, and `/promote` (#1477) set the feature `launched` without flagging the gap. Promotion landed afterwards as its own change.
  - An integration precondition (the operator confirming that 295's staging window closed) was never confirmed, and the feature launched anyway.
- **Evidence**: `docs/roadmap/features/296-fix-config-keys-contract/context.md` (Archive Synthesis, Permanent deviations).
- **Rule it implies**: `/promote` mechanically fails when a feature's live `@AC-*` IDs are missing from the durable suites, or when a recorded integration precondition is unconfirmed. This is a candidate C-16 tightening.

### 2026-11-10 — fix-sandbox-memory-cap — assumption
- **Mistake**: The approved design claimed one change did two things: "the `returncode is None` guard … also makes the post-reap `finally` sweep real and closes findings :44".
  - The two claims contradict each other: once `communicate()` has reaped the leader, the guard blocks the sweep.
  - Five adversarial rounds missed it. `/sdd-spec` surfaced it as G-2, and impl-spec review carried it.
  - A second "departure" (G-1, whether the child handoff crashes without Rss* fields) turned out to be the spec overreading prose.
  - Both cost an extra review loop and an errata section.
- **Evidence**: `services/xstockstrat-indicators/docs/context-constitution-findings.md` (post-reap sweep row kept open, corrected text); `docs/roadmap/features/300-fix-sandbox-memory-cap/context.md` (Archive Synthesis, Permanent deviations).
- **Rule it implies**: When a design says a change "closes" a findings row or latent bug, the design adversary traces that exact code path (reaped vs unreaped, guard vs sweep) before approval. Any snippet the design describes only in prose is pasted verbatim into design.md, not left in a round proposal.

### 2026-11-10 — batch-execute-token-reduction — assumption
- **Mistake**: Worktree-guard refusals were attributed to the wrong shell construct three times, and each attribution drove a design amendment:
  - Spike run 1 blamed "compound/multi-line" commands.
  - The re-spike blamed targeting the main checkout, and declared compounds allowed.
  - Spike-close run 1 blamed `$( )`, `case`, `${…}` and `{ …; }`.
  
  The transcript showed only `{ …; }` brace groups are refused. `$( )`, `;`, `${…}`, pipes and `[ … ] || ln -s` are allowed.
- **Evidence**: `docs/roadmap/features/301-batch-execute-token-reduction/context.md` (Archive Synthesis, Scars); `.claude/workflows/sdd-batch-execute.js` (writerRules).
- **Rule it implies**: When a tool or guard refuses a call, record the verbatim refused command and message, and reduce it to the minimal refused form, one construct at a time, before amending a design around it. Never generalise a refusal rule from a summary. Candidate addition to the existing spike-first rule.

### 2026-11-10 — flatten-homelab-app-env — scope-creep
- **Mistake**: The design and impl-spec carried a defensive change into the test harness (`no_unprefixed` skipping `LEGACY_*:` lines) without checking whether any line could trigger it. The three new `secrets.*` names do not match `COMMON_RE`, so the skip was dead code. Impl-spec review flagged it (C-18); at execute it was written, then dropped. A design-time "it might collide" guess had become a spec instruction.
- **Evidence**: `docs/roadmap/features/302-flatten-homelab-app-env/context.md` (Archive Synthesis, Permanent deviations); `scripts/sops-secrets.test.sh`.
- **Rule it implies**: Before a spec instructs a defensive skip or guard, show one concrete input that triggers it. If none exists, it is C-18 dead code.

### 2026-11-10 — flatten-homelab-app-env — assumption
- **Mistake**: `feature.md` named `feature/flatten-homelab-app-env` as the Development Branch, but that branch never existed; the feature lived on the harness branch `ccr-9bdbcd90-kgj5ev`. Every phase (review, spec, execute) had to rediscover this and re-resolve the PR base. Following the standard "check out main-dev" freshness rule would have removed the feature directory from the working tree.
- **Evidence**: `docs/roadmap/features/302-flatten-homelab-app-env/feature.md` (Development Branch); `docs/roadmap/features/302-flatten-homelab-app-env/context.md` (Archive Synthesis, Scars).
- **Rule it implies**: When a feature is carried on a harness branch, record that branch as the Development Branch at `/sdd-story` time, and verify tree freshness against it, not main-dev.

### 2026-11-10 — fix-agent-mcp-tools — assumption
- **Mistake**: The spec's flip lists were measured on a scratch copy at spec time. Feature 296 then merged to main-dev and added a test asserting the old exception type on the same surface (`set_config` INVALID_ARGUMENT → `RuntimeError`). The measured list was silently stale, and Step 5 turned the new test red, forcing a Type A scope addition mid-unit.
- **Evidence**: `services/xstockstrat-agent/tests/test_config_tools.py`; `docs/roadmap/features/303-fix-agent-mcp-tools/context.md` (Archive Synthesis, Scars).
- **Rule it implies**: After every main-dev merge into a feature branch, re-grep the old-type assertions (`pytest.raises(<OldType>`) on the touched surface before executing a flip unit. A measured list is valid only for the tree it was measured on.

### 2026-11-10 — config-keys-relative-consumers — assumption
- **Mistake**: The impl-spec's "residual grep prints nothing / only survivors" verification commands were written without being run, and review needed 11 passes to converge. The defects it found:
  - A substring exclusion (`emit`) hid a real read (`fundsignal_loop.py`, `min_conviction_to_emit`).
  - A blanket `analysis.snapshot.` exclusion would have hidden a real key.
  - One fixture asserted "no finding" while storing the very spelling under test (a vacuous AC-10).
  - One guard test would go vacuous after the rewrite.
  - A `cancel` rename in `main.go` would compile and lint clean while breaking shutdown.
- **Evidence**: `docs/roadmap/features/304-config-keys-relative-consumers/context.md` (Archive Synthesis, Scars and Cross-feature signal); `services/xstockstrat-analysis/app/engine/fundsignal_loop.py`.
- **Rule it implies**: Run every "prints nothing" / count oracle against the tree at spec time, and exclude by exact name, never by substring. For each characterization fixture, check that it would fail if the behaviour were wrong.

### 2026-11-10 — config-dead-rows-prune — assumption
- **Mistake**: Design and spec required a live re-probe and a rolled-back rehearsal on four databases: DO dev, DO prod and two homelabs. Only DO dev has a running instance.
  - Nobody checked which environments existed until execute, when the operator narrowed P2/P3 to one DB.
  - The "production" tuples turned out to be production-environment rows inside the staging DB.
  - The Loki evidence could not tell staging deployments apart.
- **Evidence**: `scripts/config-heal/signoff.md` (Feature 305 section); `docs/roadmap/features/305-config-dead-rows-prune/context.md` (Archive Synthesis, Permanent deviations).
- **Rule it implies**: Before a design names per-database operator gates, confirm with the operator which databases and deployments actually run, and write that list into the spec.

### 2026-11-10 — config-keys-alias-removal — assumption
- **Mistake**: A test asserting that no captured stdout line matches `/canonicalis/i` failed against its own title. The node test reporter prints test titles to the same mocked stdout the test captures. This is related to, but distinct from, the reporter-format entry, which is about output format, not self-matching.
- **Evidence**: `services/xstockstrat-config/src/__tests__/setConfigSpelling.test.ts` (titles avoid the word).
- **Rule it implies**: A negative "no log line matches X" assertion over captured stdout uses a pattern that appears in no test title or message in that file, or captures the logger directly instead of process stdout.

### 2026-11-10 — config-keys-alias-removal — assumption
- **Mistake**: The design sized the blast radius of removing a compat exception by the tests named after it, and missed tests and durable scenarios that passed only through it.
  - 294 @AC-54 (`setConfigAuthz.test.ts`) and 241 @AC-2 sent the prefixed key and expected an authz result. Once validation returned `INVALID_ARGUMENT` before authz ran, their error codes would have changed.
  - Recon caught the scenarios (12 CHANGEs beyond the two the product spec named). The design's unit-test list still omitted `setConfigAuthz.test.ts`, which was caught at `/sdd-spec`.
- **Evidence**: `services/xstockstrat-config/src/__tests__/setConfigAuthz.test.ts` (key `trading_state`); read-notes in `services/xstockstrat-config/acceptance/signal-map-instrumentation.feature` and `services/xstockstrat-config/acceptance/fix-config-audit-author-spoof.feature`.
- **Rule it implies**: Before removing a compat exception, grep tests and every `.feature` file for the exact input the exception accepted (here the literal `platform.trading_state`), not for the exception's name. Any hit whose expected outcome comes from a later stage (authz after validation) is a CHANGE.

### 2026-11-10 — config-keys-alias-removal — migration
- **Mistake**: A predecessor's assertion file that checks a row is "still kept" breaks when a later migration deletes that row. `migration-rerun.sh`'s final sweep runs every ≥R / slug-named assertion against the post-latest state, so 305's `config-046.sql` AC-10 had to be narrowed inside 306's atomic unit.
- **Evidence**: `scripts/migration-assertions/config-046.sql` (AC-10 now audit-never only); `scripts/migration-rerun.sh` (final sweep).
- **Rule it implies**: When a migration deletes or changes rows, grep `scripts/migration-assertions/` for those keys and edit any existence assertion in the same atomic unit. Write "not touched by this migration" assertions as audit-never, not as row-existence.

### 2026-11-10 — 2026-10-29-agent-config-snapshot-read-defect — scope-creep
- **Mistake**: Feature 295 moved every agent config read onto the in-memory WatchConfig snapshot, which incidentally resolved this defect report, but the report's sidecar stayed `open` for about 12 days. 295 signed a C-16 CHANGE on 247 @AC-1..5 without reading 247's Deferred follow-ons, which named this report as the snapshot-read remedy. The report never went through `/sdd-triage`, so no feature carried its `ref:` and nothing closed it. The fix shipped a different mechanism (watch snapshot, no per-call RPC) than the report proposed (one `GetConfig` per tool call).
- **Evidence**: `docs/roadmap/features/295-fix-config-keys-drift/context.md:245-246` (C-16 CHANGE on 247's ACs); `docs/roadmap/features/247-fix-agent-getconfig-deadline/context.md:34,62` (report named as the deferred follow-on); fix 149ca1f7 (`services/xstockstrat-agent/app/config/watcher.py:68`, `services/xstockstrat-agent/app/tools.py:2668`).
- **Rule it implies**: A feature that records a C-16 CHANGE against another feature's ACs, or rewrites a code path, greps open/triaged `docs/reports/*.status` and the superseded feature's Deferred follow-ons by symbol/RPC name, and flips any report it resolves to `resolved` / `ref: feature:<NNN-slug>` in the same PR. Closing-side complement to `fails.md:3242` / `fails.md:3510`.

### 2026-11-10 — 2026-10-19-claude-md-drift-defects (batch of 14) — assumption
- **Mistake**: Features that changed a service's RPC surface, dependencies, payloads or concurrency scope (identity 043/183, analysis 029/042/177/185, agent/UI 087/093/128/156/215/224, config 147 + PR #994) shipped without updating that service's CLAUDE.md, and defect fixes never cleared their entries from the CLAUDE.md "open defects" banner — the agent, UI, config and identity banners kept advertising fixed bugs. Backend boilerplate was also copied into a client-only service (the UI's mTLS blurb claimed a gRPC server and fail-closed startup it does not have). No PR gate checks service CLAUDE.md prose against code; all 14 drift reports surfaced only in one constitution sweep at 1302e6d.
- **Evidence**: `git show adf411c3:docs/reports/2026-10-19-agent-ui-claude-md-drift-defect.md` (lines 14, 16-17, 80-81); `git show adf411c3:docs/reports/2026-10-19-config-claude-md-drift-defect.md` (13, 35); `git show adf411c3:docs/reports/2026-10-19-identity-claude-md-drift-defect.md` (15, 47); fix commit adf411c3 (#1504).
- **Rule it implies**: A PR that adds/removes an RPC, outbound dependency or payload field, or fixes a defect listed in a service CLAUDE.md banner, updates that CLAUDE.md (banner, method list, dependency table, diagrams) in the same PR; never copy service-type boilerplate into a service of a different shape. Extends `fails.md:306-309` from agent tool docs to every service CLAUDE.md (related `fails.md:1511`); candidate binding extension of C-10.

### 2026-11-20 — fix-notify-stream-contract — assumption
- **Mistake**: The design debate settled "evict a stalled server-stream subscriber with `call.destroy(err)`" for two rounds on the assumption that it resets the HTTP/2 stream. On `@grpc/grpc-js` 1.14.7 the server call has no `_destroy`, so `destroy()` sends no trailers and no RST: the recovered client hangs with no status and the queued messages are dropped. Bare `call.end()` flushes but reports `grpc-status: 0`. Only `call.emit('error', { code, details })` delivers the queue and then the status, and one `write()` after it kills the status, so the subscriber must leave the fan-out map first.
- **Evidence**: `docs/roadmap/features/316-fix-notify-stream-contract/context.md:602-644` (spike table and verdict); `docs/roadmap/features/316-fix-notify-stream-contract/debate.md` (D-2, D-6 reopened; D-15, R-10, R-11).
- **Rule it implies**: Before a design names a grpc-js teardown call for a server stream, spike it on the installed version against a flow-controlled (zero-window) client and record what reaches the wire; a library call's name is not evidence of its wire behaviour (F-04).

### 2026-11-20 — fix-alert-event-targeting — assumption
- **Mistake**: A design packet framed owner-targeting a per-account halt alert as "admins lose only Web Push". It took two rounds to notice that admins are the only role that can resume a halt and that the untargeted alert's title was their only in-product source of another user's halted account_id, so narrowing the audience removed the remediator's sole signal.
- **Evidence**: `docs/roadmap/features/315-fix-alert-event-targeting/debate.md` R-7, O-5 (round 3); `services/xstockstrat-trading/internal/service/trading.go:3181` (`RequireAdminScope`), `internal/repository/account_repo.go:90`.
- **Rule it implies**: Before narrowing an alert's audience, list who can act on it and how each of them learns the affected id today; if the alert is their only source, pair the change with a replacement signal and state the loss in the C-16 CHANGE row.

### 2026-11-10 — ui-env-themed-bundles — assumption
- **Mistake**: Recon stated "dev and prod build distinct SHAs because `main` gets merge commits", and three design rounds were built on that claim. It was false for `main-dev`: the post-promotion sync (`sync-main-to-maindev.yml:52`) ran `git merge origin/main` without `--no-ff`, fast-forwarding main-dev onto main's merge commit. Both deploys would then build the same `<sha>` image tag with different contents (here, opposite UI themes). Turning on `--no-ff` then broke two more assumptions:
  - the commit-count "nothing to promote" gate (`promote.yml:42`);
  - the self-healing two-sync race, because the retry loop never re-merges.
- **Evidence**: `docs/roadmap/features/307-ui-env-themed-bundles/recon.md` (Risks, corrected); `context.md` sessions for design rounds 3 and 4.
- **Rule it implies**: Before an image, artifact or cache is keyed by commit SHA per environment, check every automation that moves the environment branches (sync, back-merge, promote workflows) for fast-forwards. Then grep for logic that counts or compares the branches before changing their merge mode.

### 2026-11-10 — ui-env-themed-bundles — assumption
- **Mistake**: The design planted, in files Tailwind v4 scans, the very strings its own build guard rejects: palette class names in checker fixtures and trap docs, and an `hsl(var(` ban that matched its own test fixtures. Tailwind v4 auto-detects class names in every non-gitignored file under the service, tests and CLAUDE.md included, so a fixture string becomes emitted CSS.
- **Evidence**: `docs/roadmap/features/307-ui-env-themed-bundles/design.md` (Tailwind scan scope: `source('..')` + `@source not`; round-5 item 1, round-8 F1).
- **Rule it implies**: A build-output guard runs against fixtures and docs that are outside the build's scan scope (`@source not`, or names built by concatenation), and a source-text ban is scoped to exclude the tests that exercise it.

### 2026-11-11 — homelab-otel-host-provider — assumption
- **Mistake**: The product spec and early design summaries said homelab staging and the DO dev app "both report `staging`" without reading how the homelab pipeline derives `APPLICATION_ENV`; `scripts/homelab-release-env.sh:18` renders staging as `development` (pinned by `platform.feature:1196`). Same class as the 2026-11-04 homelab-compose-deploy config trap (derive a new target's env from what the pipeline writes, not from a sibling target). Found by the round-1 design-adversary, not by recon or review.
- **Evidence**: `docs/roadmap/features/332-homelab-otel-host-provider/debate.md` O-1, D-6; `scripts/homelab-release-env.sh:18`; `docs/sdd/business-rules/platform.feature:1196`.
- **Rule it implies**: A spec claim that two targets "share" an environment value or label must cite the pipeline line that sets each side; `/sdd-review` should treat an uncited shared-value claim as a warning.

### 2026-11-12 — metrics-host-provider-label — assumption
- **Mistake**: Round 2 of the design consolidated a plan that edited promoted scenario text in suites headed "Verbatim; do not edit by hand" and kept the documented join unchanged, missing that the new label makes `group_left (host_provider)` error while old and new series coexist. Both were caught only by the round-2 adversary, not by recon or the proposer.
- **Evidence**: `docs/roadmap/features/337-metrics-host-provider-label/debate.md` O-17, O-18, D-12, D-17.
- **Rule it implies**: When a design adds a label that an existing documented query already joins on, evaluate that query across the rollout window (old and new series together), and check promoted-suite headers and precedent supersede comments before planning any change to promoted scenarios.

### 2026-11-15 — fix-symbol-page-alerts-ui — assumption
- **Mistake**: shadcn primitives were added with `data-checked:` / `data-unchecked:` / `data-open:` class variants on the assumption that Tailwind maps them onto Radix `data-state`. That mapping is a set of `@custom-variant`s in `shadcn/tailwind.css`, which `globals.css` never imports, so the variants compile as attribute-presence selectors that never match and a checked switch rendered unchecked.
- **Evidence**: `docs/roadmap/features/339-fix-symbol-page-alerts-ui/recon.md` § Risks (switch root cause); `debate.md` D-4, R-3, R-4, O-12; `services/xstockstrat-ui/src/components/ui/switch.tsx:20,27`.
- **Rule it implies**: When adding or re-applying a shadcn primitive in `xstockstrat-ui`, check that every `data-<name>:` variant it uses is either declared in `globals.css` or written as `data-[state=…]:`, and assert the rendered state by geometry in a test, not by the `checked` attribute alone.

### 2026-11-16 — alpaca-adaptive-rate-limit — assumption
- **Mistake**: Three times in one design debate a new acceptance scenario was written that passed on today's code (a single request on a fresh pacing window; a timeout the client already enforced; a 429 the caller already returned at once), and several Givens could not be set up from the test package that would run them (a client clock seam asserted from a service test; header state "recorded" with only one of three required headers). The product spec's operator-facing bound was also quoted from the config-key formula without reading the code that computes it (15 s stated, 30 s real).
- **Evidence**: `docs/roadmap/features/347-alpaca-adaptive-rate-limit/debate.md` O-16, O-26, O-33, O-40, D-24, D-29, D-30; `services/xstockstrat-trading/internal/service/order_intent.go:91-108`.
- **Nearest prior entry**: fails.md ~L3175 (a Then claiming more than the test asserts).
- **Rule it implies**: For every new scenario, state in the design which test package drives it and through which seam, and run the "does it fail on today's code?" check per scenario; label the ones that cannot as guards with the reason. Quote a derived bound only after reading the function that computes it.

### 2026-11-16 — alpaca-adaptive-rate-limit — assumption
- **Mistake**: The implementation spec stated that reordering `CancelOrder` (CANCELED write and intent finalize ahead of the bracket-leg cancels) and adding a config read to the fill poller "changes no existing expectation". Two pre-existing tests broke: one built its service with a nil config watcher, the other with a nil order repository and swallowed the resulting panic with `recover()`, which silently pinned the old statement order (the panic used to fire after the leg cancels, then fired before them). The claim was written from reading assertions, not from running the package.
- **Evidence**: `docs/roadmap/features/347-alpaca-adaptive-rate-limit/implementation-spec.md` Step 10 Instruction 6 and § Deviation Log (Step 10); `services/xstockstrat-trading/internal/service/trading_bracket_test.go` `TestCancelOrder_CancelsActiveBracketLegs`; `trading_telemetry_test.go` `TestPollFills_TickRecordUsesInjectedClock`.
- **Rule it implies**: When a spec reorders statements in a handler or adds a dependency read to a loop, list the tests whose fixtures leave that dependency nil or that `recover()` around the handler (`grep -n "recover()" <pkg>/*_test.go`), and put those test files in the step's `**Files**`; never assert "no existing expectation changes" without a whole-package run on a prototype of the change.

### 2026-11-16 — authelia-sso — assumption
- **Mistake**: The design assumed that two security properties came from the toolchain, and neither did:
  - D-83 pinned type-level guards in a `*.test.ts` file because "tsconfig includes tests". Next.js `next build` drops diagnostics for `__tests__/` and `*.test.*` files, and no `tsc` ran in CI.
  - The design treated openid-client's discovery as enforcing exact issuer equality. openid-client 6.8.9 compares the normalised `new URL(..).href`, and skips the comparison for issuers containing `/.well-known/`.
  
  Both were caught in round 9.
- **Evidence**: `docs/roadmap/features/345-authelia-sso/debate.md` O-79, O-80, D-89, D-93; `openid-client@6.8.9 build/index.js:264,287`.
- **Rule it implies**: When a design relies on a tool to enforce a guarantee (a type check, an issuer/audience comparison, a lint), cite the line in that tool's source or CI config that performs the check, for the exact files and inputs in question. "The config includes it" or "the library validates it" is not evidence.

### 2026-11-16 — fix-row-menu-stays-open — assumption
- **Mistake**: A row-menu item that opens a confirmation dialog called `preventDefault` in `onSelect` "so the menu's close does not race the dialog opening". No such race was ever observed (the dialog opened 4/4 without it); the call simply kept the modal menu open behind and after the dialog, blocking the page until an extra click. Three sites copied the shape, and the 2026-09-16 ui-resume-halted-account entry recorded the symptom as something to work around ("expect the trigger to stay mounted … reset the menu between interactions") instead of as a defect. That half of that entry is superseded: since feature 350 the menu closes on select and focus returns to the row's trigger. Its other half (the confirm text renders in the row and in the dialog — scope assertions to the dialog) still holds.
- **Evidence**: `docs/reports/2026-11-16-ui-row-menu-stays-open-after-confirm-defect.md`; `services/xstockstrat-ui/src/components/shared/RowActionsMenu.tsx`; `docs/roadmap/features/350-fix-row-menu-stays-open/recon.md` § Browser measurements; its `acceptance.feature` `@AC-1..@AC-3`.
- **Rule it implies**: When a test has to work around a component's behaviour (an extra key press, a reset between interactions), record a defect report rather than a ledger tip; and before keeping a guard that exists "to avoid a race", reproduce the race or delete the guard.

### 2026-11-16 — fix-row-menu-stays-open — assumption
- **Mistake**: Three tables built their `DataTable` `columns` in a memo whose dependencies changed during a row action (a mutation's pending flag, page state, handlers recreated every render). A function `cell` is rendered as a component type, so each rebuild remounted every cell, dropping a cell's open dialog and the element focus should return to. On one table the remount also hid the stuck-menu defect after Confirm, which made a "menu closed" assertion pass on unfixed code.
- **Evidence**: `docs/roadmap/features/350-fix-row-menu-stays-open/debate.md` D-5, D-10, O-1, O-4; `services/xstockstrat-ui/src/components/ui/data-table.tsx` (`columns` comment); `docs/patterns/ui-ux-governance.md` (DataTable row).
- **Rule it implies**: When a table cell holds state (a menu, a dialog, focus), keep the `columns` memo's dependencies stable across the cell's own action or make the `cell` a module-level component; in a test, mark the element before the flow and assert focus on the marked node after waiting for the refresh to render.

### 2026-11-17 — fix-listwatchlists-page-token — process
- **Mistake**: A bug fix whose only Agent consumer surface is a pure passthrough (`list_watchlists` forwards `page_token`/`next_page_token` in one call) spent three design rounds (3–5) hunting a step that would satisfy C-14 without an override. Every candidate failed the enforced gate or was ceremony: an agent code/test step (nothing to change; mocked tests cannot prove token semantics), a `docs` runbook step (`spec-template.md:107-108` wants a `service` step in `services/xstockstrat-agent/`; `impl-spec-criteria.md:31` flags its absence), and a verification bullet in the backend unit (crosses surfaces, `step-constraints.md:62-65`). A named-follow-up deferral would have pointed at invented work.
- **Evidence**: `docs/roadmap/features/354-fix-listwatchlists-page-token/debate.md` O-13, R-10, R-12, R-13, D-20; `design.md` § Constitution Rules Touched (C-14 sign-off).
- **Rule it implies**: When recon shows a named consumer surface is a pure passthrough reached by the backend fix with no code change, take C-14's sign-off path to the user at the first gate (with a factual sign-off text: what the surface forwards, which `@AC-*` guards its contract and what that scenario does not assert, and that it is an override, not a deferral), instead of debating step shapes. Proposed: give `spec-template.md`/`impl-spec-criteria.md` an explicit "passthrough surface — user sign-off" row so the gate recognizes it.

### 2026-11-17 — fix-listwatchlists-page-token — assumption
- **Mistake**: While building a local test database, migrations with `${SEED_USER_ID}` placeholders were rendered with `envsubst < f | psql -v ON_ERROR_STOP=1`, but `envsubst` was not installed. The shell printed "command not found", psql received empty input and exited 0, so the loop reported every file "applied" while none were. The half-applied schema then made unrelated dbtests fail, which could have been misread as a regression.
- **Evidence**: `docs/roadmap/features/354-fix-listwatchlists-page-token/implementation-spec.md` § Deviation Log (harness row); `services/xstockstrat-ingest/migrations/013_signal_ownership_templates.up.sql` (`SEED_USER_ID` guard).
- **Rule it implies**: When piping a rendered SQL file into psql, render to a file first and assert it is non-empty and contains no unrendered `${…}` before applying (or check `command -v` for the renderer); never trust a pipeline's exit status when the producer can fail before psql.

### 2026-11-16 — ensure-signals-watchlist-on-read — assumption
- **Mistake**: The product spec asserted "the system list is not counted against `watchlist.max_per_user`" and "no UI/agent behavior change", and treated the existing keyset-paginated `ListWatchlists` as sound, without reading the count query or the token derivation. Round 1 of the design debate found both wrong: `CountByUser` counts every row (so the ensure-created list takes a manual slot for every user), and `ListByUser` returns the look-ahead row's id as `next_page_token` while the next page filters `> token`, so the boundary row is skipped at every page break (twin bug in `ListPositions`, which also keysets on `symbol` alone for a table unique on four columns).
- **Evidence**: `docs/roadmap/features/351-ensure-signals-watchlist-on-read/debate.md` O-1, O-2, O-3, O-9; `services/xstockstrat-portfolio/internal/repository/watchlist_repo.go:138-141,438-441`; `portfolio_repo.go:162,193-194`; `docs/reports/2026-11-16-portfolio-listwatchlists-page-token-skips-boundary-row-defect.md`.
- **Rule it implies**: When a feature adds rows to a paginated or capped resource, read the repo's token derivation (a keyset token must be the last *returned* row's full ordering key, never the look-ahead row) and the exact count query before writing spec claims about caps or page boundaries; cite them in the spec, and prove paging with a real-backend traversal test — a fake that honors a last-row token is not proof.
### 2026-11-17 — fix-trading-reconcile-reads — assumption
- **Mistake**: A design labelled a gRPC call's deadline failure only with `status.Code(err) == codes.DeadlineExceeded`. The test fake blocked on `ctx.Done()` and returned a plain `ctx.Err()` (`context.DeadlineExceeded`). For that error `status.Code` reports `Unknown`, so the deadline case would have been labelled `rpc_error` and the planned assertion would have gone red. A real client can also surface either form.
- **Evidence**: `docs/roadmap/features/358-fix-trading-reconcile-reads/debate.md` O-20; design.md § Chosen Approach §3.
- **Rule it implies**: Classify a Go deadline as `errors.Is(err, context.DeadlineExceeded) || status.Code(err) == codes.DeadlineExceeded`, and pin both forms with a test row.
### 2026-11-17 — delisted-symbol-handling — assumption
- **Mistake**: The implementation spec added `b.HasField("delisted")` to two analysis drains and listed only the two test files that assert the new behavior. Existing tests in three other files feed those drains `SimpleNamespace` fake bindings, on which `HasField` raises `AttributeError` — 88 failures with the service step alone, so the step could not pass its own verification and its test step could not pass inside its `**Files**`. Five impl-spec review rounds did not catch it because no reviewer ran the suite against the proposed line.
- **Evidence**: `docs/roadmap/features/352-delisted-symbol-handling/implementation-spec.md` § Deviation Log (Steps 26+27); `services/xstockstrat-analysis/tests/test_readiness_materializer.py`, `tests/test_owner_header_guard.py`, `tests/test_analysis_servicer.py` (`_wl`).
- **Rule it implies**: When a step calls a proto-only method (`HasField`, `WhichOneof`, `ListFields`) on a message that code previously only read attributes from, grep the service's tests for non-proto doubles of that message (`SimpleNamespace`, `MagicMock`, dataclasses) and put every builder that reaches the edited code path in the step's `**Files**`, converting it to the generated message.

### 2026-11-17 — delisted-symbol-handling — process
- **Mistake**: The spec fixed ingest migration `017` from the refs visible at spec time. By execute time another in-flight feature's branch had claimed `017`, so the step renumbered to `018` and the number in `design.md`, the reviewer snapshot and the service docs drifted from the spec text.
- **Evidence**: `docs/roadmap/features/352-delisted-symbol-handling/implementation-spec.md` § Deviation Log (Step 17); `docs/roadmap/features/merge-order.md` (355 vs 352 row).
- **Rule it implies**: Write a migration step's file name with the number as a value derived at execute time ("next free number across every `origin/*` ref, `017` at spec time") and have later steps and docs cite the file by its description, so a renumber changes one line instead of four artifacts.

### 2026-11-18 — ui-env-themed-bundles — config
- **Mistake**: The design assumed a webpack alias swap (and a `next.config` `env` change) selects the build variant. Next's persistent `.next/cache` ignores both, so consecutive builds in one tree emitted the previous theme's CSS; a clean `.next` hid the bug and only a value-level check (a) caught it.
- **Evidence**: implementation-spec.md D-3 (pruned); context.md Steps 4+5 V4.
- **Rule it implies**: Any build-time variant switch in `next.config.js` (alias, define, env) must also key `config.cache.version` and be verified by building A → B → A in one tree without a clean.

### 2026-11-18 — ui-env-themed-bundles — assumption
- **Mistake**: The design assumed Tailwind v4 `@theme inline` emits a CSS variable for every declared role. Tailwind 4.3.3 inlines values and prunes variables nothing names (`--color-paper` was already unemitted before this feature); runtime readers (`getComputedStyle`, chart colour resolvers) silently fall back.
- **Evidence**: implementation-spec.md D-2 (pruned); `useCandlestickChart.ts:38-39` fallbacks.
- **Rule it implies**: A CSS variable read at runtime by JS must be declared in a plain (unlayered) `:root` with the `@theme inline` entry as a self-map.

### 2026-11-18 — ui-env-themed-bundles — assumption
- **Mistake**: UI e2e specs are type-checked by nothing in CI (`next build` covers the app only), so two `tsc` errors in `e2e/insights/backfills.spec.ts:135-136` shipped unnoticed and blocked the feature's baseline.
- **Evidence**: implementation-spec.md D-1 (pruned); borderline overlap with insights.md:2946-2949.
- **Rule it implies**: Treat Playwright specs as un-type-checked by CI; run a scoped `tsc` over `e2e/` before relying on a green baseline, or add that gate.

### 2026-11-18 — homelab-otel-host-provider — assumption
- **Mistake**: The spec and earlier design rounds assumed the existing SOPS path delivered OTLP credentials to homelab (FR-4/AC-8); `sops_secrets.py:32-33` scoped them to `(DO,)` ("OTEL: DO only"). The same feature also assumed a resource attribute becomes a series label; only three attributes are promoted. Both were found only by recon and live queries after product-spec approval.
- **Evidence**: context.md 2026-11-11 "warnings addressed, spec re-reviewed"; recon.md:53-57, R-1 (pruned).
- **Rule it implies**: A spec that says a value "reuses the existing path" for a new target must cite the line that scopes that value to the target.

### 2026-11-18 — homelab-otel-host-provider — assumption
- **Mistake**: The new attribute was named `host.provider` although `host.*` is an OTel semconv namespace and the standard attribute is `cloud.provider`; the collision risk was accepted by the operator but recorded only in design.md/context.md, not in the shipped docs, so it was one archive away from being unrecorded.
- **Evidence**: context.md 2026-11-11 rename session; design.md Open Risks (pruned; see Archive Synthesis).
- **Rule it implies**: A deliberate deviation from a standard (semconv) name must be recorded in the shipped docs, not only in the spec artifacts.

### 2026-11-18 — webhook-fanout-callback — assumption
- **Mistake**: The design mandated a per-step verification (run new SQL against a scratch Postgres) that `/sdd-execute` forbids, so the executor would have silently swapped in an offline check; caught only at `/sdd-spec` and upgraded to a CI `migration-assertions` file.
- **Evidence**: 334 design.md O-9 (pruned); context.md sdd-spec "O-9 upgraded, not confirmed"; `scripts/migration-assertions/webhook-fanout-callback.sql`.
- **Rule it implies**: A design mitigation that names a verification method must be checked against the executor's allowed verification actions; DB-statement proof routes to a `migration-assertions/*.sql` file by default.

### 2026-11-18 — webhook-fanout-callback — migration
- **Mistake**: Recon missed that `migration-rerun` hard-codes each service's clean end state (`ingest:14`) and that `config-wiring-stored.json` hashes the generator's own sources; both surfaced late — at spec, then as merge conflicts when main-dev ported those scripts to Python mid-PR (#1517 on `inputs_sha256`; #1520 deleted the edited `.sh`).
- **Evidence**: context.md sdd-spec "Not in recon"; integration merge sessions 1 and 2 (pruned).
- **Rule it implies**: Recon for any new migration greps the gate scripts for the service's current tip literal; on a conflict in a generated gate artifact, regenerate it (never hand-merge) and re-port literal edits into a renamed script.

### 2026-11-18 — webhook-fanout-callback — assumption
- **Mistake**: The impl-spec template's `buf breaking` baseline named the feature branch; once the change is committed that compares the change with itself and passes vacuously.
- **Evidence**: implementation-spec.md Deviation Log Step 1 (pruned); context.md Step 1, review warning.
- **Rule it implies**: `buf breaking` baselines must be `origin/main-dev` (the integration base), never the feature branch.

### 2026-11-18 — seed-curated-templates — assumption
- **Mistake**: A column value that tools could not read (`extractor_module`) was filled with the only plausible value in the repo (`app.extractors.noop`) and seeds written from agent-tool output missed dead keys still in storage (the read path strips them); staging actually stored the column empty. The first parity run found 6 differences.
- **Evidence**: recon.md:86 (pruned); context.md 2026-11-13; Deviation Log "parity gate outcome".
- **Rule it implies**: Tool/API output shows the read-normalized view, not the stored form; seed and parity work starts from a raw DB export and unknown values stay blocked rather than guessed.

### 2026-11-18 — seed-curated-templates — assumption
- **Mistake**: The orchestrator equated "the user created by the migrator" with `SEED_USER_ID`; they differ (`admin@localhost` gets a random id; `SEED_USER_ID` is the operator's literal id), so keying on it would do nothing in staging and create orphan blends on fresh DBs.
- **Evidence**: debate O-15, P-2, D-30 (pruned).
- **Rule it implies**: Resolve a "seed user" by an identity lookup, and confirm with the operator before turning a reading of their words into a decision.

### 2026-11-18 — seed-curated-templates — migration
- **Mistake**: Assertion files run against the final migrated state, so a new seed migration broke predecessors' "has seed rows"/"empty" assertions and a single-file real-PG schema guard.
- **Evidence**: context.md sdd-spec findings (`scripts/migration-rerun.py:1119-1120`; `test_strategy_templates_real_pg.py:27-30`).
- **Rule it implies**: A data migration must edit, in the same commit, every earlier assertion that pins the old table contents.

### 2026-11-18 — seed-curated-templates — assumption
- **Mistake**: The design specified the analysis test's fake `GetFormula` be built from the indicators code module; importing another service's `app.*` inside a Python test run resolves `app.formulas` to the local package, so it could not be done.
- **Evidence**: implementation-spec.md Decisions #5 (pruned); context.md 2026-11-12 sdd-spec.
- **Rule it implies**: A cross-service Python test cannot import another service's `app.*` modules; pin the shared shape through a payload the other service's own test already pins to its module.

### 2026-11-18 — python-otel-instance-id — assumption
- **Mistake**: Feature 332 kept Python's SDK-generated `service.instance.id` as a "preserve" decision (D-7/@AC-21) without verifying where the id came from or whether code could override it; within days 336 reversed a launched business rule, needing a C-16 CHANGE sign-off and re-annotating three 332 scenarios.
- **Evidence**: 336 context.md 2026-11-12 sdd-story ("332 left it unverified") and the sdd-execute integration session (pruned).
- **Rule it implies**: A "keep the library default" decision must cite the pinned library's actual source or a test (the fails.md feature-274 bar); otherwise record it as an open risk, not a settled decision.
### 2026-11-18 — notify-commsgun-channel — assumption
- **Mistake**: The implementation spec's file lists never anticipated that new notify tests built from patterned fake key literals would trip gitleaks' `generic-api-key` rule, so the first CI run on the integration PR failed `Secret scan` and `.gitleaks.toml` had to be edited (three exact-literal entries) outside every step's file list.
- **Evidence**: 338 context.md "integration (sequential mode, ALL-DONE path)" CI paragraph (pruned; see Archive Synthesis); refines `fails.md:3254-3257` (feature 249, generated fixtures) to inline test constants.
- **Rule it implies**: When a step writes secret-shaped test constants, scope the exact-literal `.gitleaks.toml` entries in that step's Files and run gitleaks locally over `origin/main-dev..HEAD` before pushing.

### 2026-11-18 — fix-symbol-page-alerts-ui — assumption
- **Mistake**: The operator-sanctioned `@import 'shadcn/tailwind.css'` (Step 9) added 100-200 ms open/close animations to every dialog, menu, select, sheet and tooltip. Step 10 named only the specs "at risk" and ran a scoped Playwright subset (85 of 86 green with `--timeout=90000`); it missed `trader/orders.spec.ts` `@AC-10` and `trader/account-resume.spec.ts` `@AC-3`, which pressed Escape right after a Confirm and so hit the still-closing dialog, leaving the row menu modal (`body` `pointer-events: none`). They failed only in the integration PR's CI (#1550, 3 failed / 307 passed), together with a stale `shell.aria.yml` snapshot (badge `"2"` vs the by-design `"5"`).
- **Evidence**: 339 context.md session 2026-11-16 "integration PR e2e failures" (pruned, see Archive Synthesis); fixes in `services/xstockstrat-ui/e2e/trader/orders.spec.ts`, `e2e/trader/account-resume.spec.ts` and `e2e/theme/theme-bundle` `shell.aria.yml`.
- **Rule it implies**: After a change that alters global CSS animation or timing, grep every e2e spec for dialog/menu interactions (Escape, click-through after Confirm) and run those, not just the specs that assert the new styling; a step that records "whether existing specs survive" as unverified needs that grep result, and a default-mock change (badge 2 to 5) needs a grep of every ARIA snapshot that embeds it.

### 2026-11-18 — fix-symbol-page-alerts-ui — assumption
- **Mistake**: An operator's numbered multi-item reply ("Approved", "Confirmed", "Sign-off the change, amend it", "There are no production instances. Staging is enough.") was relayed without saying which gate question each item answered, and three sessions (design, spec, impl-spec review) re-recorded it with their own readings; "Choose the one with less friction" was likewise read by the orchestrator as answering the Clear all scope and confirm questions. O-12 (checkbox/field/questionnaire) and O-24 (irreversible bulk mark-read of up to 1,000 alerts) stayed open through design approval and had to be asked directly afterwards, and O-12's answer forced a re-spec of Steps 9-10.
- **Evidence**: 339 context.md header "Operator rulings" and sessions "sdd-review impl-spec" / "operator answers after impl-spec review" (pruned, see Archive Synthesis); `debate.md` O-12, O-24.
- **Rule it implies**: Gate questions to the operator carry stable ids and each answer is echoed back against its id; an unmapped answer approves nothing except what it literally names. Any question about an irreversible or wider-scope action is asked and answered directly before the design is approved, not inferred from a batch reply.

### 2026-11-18 — fix-fundamentals-roe-unit — assumption
- **Mistake**: Impl-spec Verification blocks for Steps 2+3, 4+5 and 6 contained a bare `cd services/xstockstrat-marketdata` (line 1 in Steps 2+3 and 6, line 2 in Steps 4+5) among commands each "run from the repo root"; run as one shell the `cd` carried over and later lines either failed with `No such file or directory` or ran in the wrong directory and matched nothing (Step 6's final grep passed vacuously). The advisory impl-spec review fixed the `GOWORK` export and Step 7's `<repo-root>` placeholder but did not catch the same shape in these blocks.
- **Evidence**: `docs/roadmap/features/340-fix-fundamentals-roe-unit/implementation-spec.md` Deviation Log, entries "Steps 2+3", "Steps 4+5", "Step 6" (pruned; see Archive Synthesis); `context.md` session 2026-11-15 sdd-review impl-spec "Addressed" list.
- **Rule it implies**: A multi-line Verification block must be cd-free (use `-C`, absolute paths) or wrap each `cd` in a subshell, so the block passes when run as one shell; an impl-spec review should scan every Verification block for a bare `cd`.

### 2026-11-18 — fix-indicator-pane-warmup — assumption
- **Mistake**: The orchestrator recorded the operator's reply "Expand that." to a C-16 sign-off question (EXTEND of `@AC-2`/`@AC-4`) as approval, reading "expand" as "extend", and stated the reading back. The operator corrected it the next day ("No, \"expand\" was meant you explained more") and only then signed off ("Sign off").
- **Evidence**: 341 context.md sessions "2026-11-15 operator standing authorization and checkpoint answers" and "2026-11-16 operator sign-off correction" (pruned; see Archive Synthesis).
- **Rule it implies**: A C-16 sign-off must be an explicit affirmative to a yes/no question that names the `@AC` ids; an imperative that can also mean "explain more" is not a sign-off, so re-ask instead of mapping it to approval.

### 2026-11-18 — fix-indicator-pane-warmup — assumption
- **Mistake**: Spec Verification blocks for the UI steps assumed `pnpm exec tsc --noEmit` and Playwright would resolve the branch's new proto field in a batch worktree. The linked `node_modules` resolves `@xstockstrat/proto` to the main checkout's main-dev stubs, so Steps 13-16 failed typecheck on `firstValueBars` and the e2e bundle and mock dropped the field. RED/GREEN needed uncommitted probes and a temporary `tsconfig` `paths` override restored before each commit.
- **Evidence**: 341 implementation-spec Deviation Log, Steps 13, 14, 15, 16 (pruned); context.md Open Threads.
- **Rule it implies**: When a UI step consumes a proto field added earlier in the same feature, `/sdd-spec` must state that batch-worktree verification needs a branch-stub resolution override (or a CI-equivalent run) and name the fallback up front, rather than leave the verbatim block to fail.

### 2026-11-18 — fix-indicator-pane-warmup — assumption
- **Mistake**: Spec Verification blocks were written as separate lines (not `&&`-chained) ending in a grep, so the block's reported exit status was only its last line: a genuinely failing `tsc` printed `exit=0` (Steps 13-15), and success exited 1 when the last line was an expected no-match `grep` (Steps 3+4, 7+8, 10).
- **Evidence**: 341 implementation-spec Deviation Log, Steps 3+4, 7+8, 10, 11+12, 13, 14, 15 (pruned); context.md step sessions.
- **Rule it implies**: Write Verification blocks so every check gates the next (`&&` or `set -e`), express an expected no-match as `! grep ...`, and have the executor read each command's own output rather than the block's final exit status.

### 2026-11-18 — chart-series-palette — assumption
- **Mistake**: Operator sign-offs for a C-16 @AC EXTEND (the colour-blind floors) and the design approval reached a multi-feature batch as unlabeled relayed answers ("Confirmed", "Agreed", "Sign-off the change, amend it", "Staging is enough") with no question text. Rounds 3-5, /sdd-spec, the impl-spec review and execute setup each had to flag that the mapping to this feature was unverifiable, a steer once quoted an answer ("8. Acceptable.") absent from the relayed request, and the CVD >= 5 floor (rounds 2-4) and the normal-vision >= 10 floor (rounds 3-4) were carried as unsigned working numbers. The sign-off was only secured on 2026-11-16 when the orchestrator asked the operator directly ("Accept both (Recommended)"); relayed items that matched nothing in this feature (psql over ssh, shadcn switch; sdd-spec and impl-spec review sessions) suggest, but do not prove, that answers were misrouted across features.
- **Evidence**: feature 342 context.md header (O-24), sdd-batch design gate rounds 3-5, sdd-spec and impl-spec-review sessions, and the 2026-11-16 "operator answers" session (pruned; see Archive Synthesis).
- **Rule it implies**: A batch orchestrator must relay each operator answer with its question text and target feature; a sign-off is recorded in context.md only with the question as sent plus the verbatim answer, and an unlabeled relayed answer is never used as a C-11/C-16 sign-off. Ask the operator directly before the first gated step instead of carrying the open item through every phase.

### 2026-11-18 — chart-series-palette — duplication
- **Mistake**: Design D-1 (identical `--series-*` values in both theme files, enforced by a test) and R-1 (reject a shared `globals.css` declaration) mandated a byte-identical 12-line block in two files, but nobody checked the pre-commit jscpd gate (`scripts/check-duplication.py`, threshold 0) at design or spec time. The first Steps 4+5 commit was rejected as a clone and the fix (`/* jscpd:ignore-start/end */` markers) was an orchestrator decision made mid-execute under a "do not stop at checkpoints" authorization, not an operator one.
- **Evidence**: feature 342 context.md session 2026-11-16 steps 4+5 and implementation-spec Deviation Log "Steps 4+5 - jscpd markers around the --series-* block" (pruned; see Archive Synthesis); markers live at `services/xstockstrat-ui/src/styles/themes/staging.css:33,46`.
- **Rule it implies**: When a design deliberately duplicates a block across files, run `scripts/check-duplication.py` against the planned layout during design/spec, and write the intended-duplicate exemption (ignore markers) into the step with its rationale instead of discovering it at commit time.

### 2026-11-18 — chart-series-palette — assumption
- **Mistake**: D-21 required reference pins to be transcribed from one named published source, but the spec named sources (the Machado authors' page, Lindbloom's CIE calculator) without proving they were reachable or operable from the execution sandbox. The authors' page reset the connection in three sessions and the calculator could not be operated, so Steps 1 and 2 each blocked on a source-substitution decision (colour-science 0.4.7 via PyPI sdist). The 0.01-tolerance gap between colour-science and Lindbloom was predicted at design round 4 (adversary r4, D-21's stated evidence) and only measured at Step 2 (0.0205 for the package default sRGB path); the spec still pinned no exact call (matrix, white point) that reproduces the pins.
- **Evidence**: feature 342 context.md sdd-spec "Published sources" note, Step 1 and Step 2 sessions, and implementation-spec Deviation Log "Step 1 - Machado matrix source (D-21)" and "Step 2 - Lab pin source (D-21)" (pruned; see Archive Synthesis).
- **Rule it implies**: When a design makes a published source mandatory, /sdd-spec must prove each named source can be reached and operated from the executor's egress (prefer a registry-installable package) and must record the exact call (matrix, white point) that reproduces each pin, not just the source name.
### 2026-11-18 — backtest-inline-backfill — assumption
- **Mistake**: The story/product-spec FR-2 fixed the remediation request to the diagnostic's reported gap ("over exactly the missing range") without tracing the retry path. The backtest's `gap` is only the pre-window prefix span (prefix start -> window start), so backfilling exactly it could leave the backtest window empty and a manual re-run could return OK with zero trades on the definition path (and leave a window gap on the SMA path); round 2 kept the exact gap as D-5 and only the operator's round-3 steer widened it to `gap.start` through the window end under GAPS_ONLY (D-8), amending FR-2 and @AC-2 after the spec was already approved.
- **Evidence**: `git show f6ce9e7c:docs/roadmap/features/343-backtest-inline-backfill/debate.md` O-2, D-5, D-8, P-1; `design.md` § Chosen Approach (UI card); related mock-echo trap at insights.md:246-254.
- **Rule it implies**: When a feature requests remediation from a diagnostic's range, the product spec states the range the retry needs (here prefix plus window), checked against how the consumer computes sufficiency; a diagnostic range is evidence of what was missing, not by itself the range to fetch.
### 2026-11-18 — backtest-inline-backfill — config
- **Mistake**: Design rounds 3-4 prescribed raising the homelab `max_locks_per_transaction` to 1024 (and restarting Postgres) as a runbook step, treating the homelab as possibly stock 64, while the operator's infrastructure repo already declared 1024 and 70 (merged, recorded as not yet applied); round 5 had to reopen D-21 (P-2) into D-22 and the final runbook asserts the declared values rather than reading them live, with "now love" read as "live" and never verified.
- **Evidence**: `git show f6ce9e7c:docs/roadmap/features/343-backtest-inline-backfill/debate.md` O-19, D-21, D-22, R-12, R-15, P-2; context.md 2026-11-15 execute directives (quoted in this archive).
- **Rule it implies**: Before a design or runbook prescribes an infrastructure parameter change, read the parameter's declared value in the repo that owns the host and record separately what is declared and what was observed live; a merged infra PR is not an applied one, and a runbook that takes declared values must say so and name the check that would confirm them.

### 2026-11-18 — alert-detail-page — assumption
- **Mistake**: Round 4 pinned two mechanism clauses against a sibling (339) that had no design yet: the bell count as `unreadCount` selected from `listAlerts({ limit: 1 })` (§7) and "the stream `onMessage` path invalidates the count key" (D-24). The design hedged ("adapts to whatever 339 shipped") but kept the clauses as decisions. 339 shipped a merged-list badge with a seq-guard prune, so both were superseded at re-spec: invalidate-on-message would drop a streamed alert the stored-unread list does not return, which the shipped `271 @AC-5` test depends on. The operator answered "Keep as built (Recommended)".
- **Evidence**: 344 context.md "2026-11-16 339 merged; main-dev merged; Steps 17-22 re-specified" (open decisions 1 and 3) and "operator confirmations before the integration PR"; debate D-24 and design §7/§8 (pruned; see Archive Synthesis).
- **Rule it implies**: When a design must interlock with a sibling feature designed in parallel, state the contract as invariants (the badge equals the merged list's length; every mark-read ends in one prefix invalidation; a streamed alert is never lost) and leave the mechanism (invalidate vs derive vs `setQueryData`) to the post-sibling step; do not record the mechanism as a settled decision. The ledger's blocked-until-prerequisite entries (insights.md:597, :652) cover waiting, not this.

### 2026-11-18 — fix-commsgun-email-channel — assumption
- **Mistake**: Feature 338 shipped an outbound email contract against a cross-repo producer without sanitising or capping to the producer's validation limits (subject CR/LF and 998 runes, request 256 KiB, 408 as retryable), so the subject's CR/LF and length rules (permanent 422), the 256 KiB request limit (permanent 413) and 408 (wrongly terminal) later surfaced as defects; the first fix then guessed the subject unit as UTF-8 bytes because the producer source was not readable from the session, and had to be reversed to code points after cloning the public `davcs86/commsgun` repo.
- **Evidence**: `services/xstockstrat-notify/docs/context-constitution-findings.md:48-53` (RESOLVED row); `services/xstockstrat-notify/src/fanout/emailRender.ts` (`emailSubject`, `emailText`); `docs/roadmap/features/346-fix-commsgun-email-channel/context.md` sessions "fix" and "follow-up — producer contract read" (pruned; see Archive Synthesis); commit `02baf05c`.
- **Rule it implies**: Extends the producer-contract family (`fails.md:205-209`, `:336-340`): when a feature writes to another repo's endpoint, read the producer's validation code (limits and their units) before writing the sanitiser; if it cannot be read, record the limit's unit as an open risk rather than picking bytes vs characters.

### 2026-11-18 — alpaca-adaptive-rate-limit — assumption
- **Mistake**: The pure core's result type `Reservation{Wait, Fits}` was specified (spec Step 1) although the throttle WARN belongs only to a hold (design § 4 marks WARN on the two Hold rows; § 2 states it as a general bullet; operator decision 25 later widened it to holds and 429 waits). The two fields cannot tell a hold from a spread slot, so the first marketdata implementation logged a WARN for every non-zero wait (several a minute while quota was merely low). It surfaced only at the Step 4 checkpoint and cost a third field (`Hold`) in both byte-identical copies, their tests, the trading client and an operator decision.
- **Evidence**: `docs/roadmap/features/347-alpaca-adaptive-rate-limit/context.md` Step 3 "Interpretation recorded", Step 4 checkpoint decision 25, and implementation-spec § Deviation Log "Step 1 ... (and Step 3's WARN)" (pruned; see Archive Synthesis); `services/xstockstrat-marketdata/internal/alpacapace/pace.go:41-45,136`.
- **Rule it implies**: When a design lists situations with distinct side effects (a log, a metric, a refusal), the spec must name, for each, the field of the pure core's result that discriminates it, and the core step's RED must include a case per distinct situation, before any client reads the result.

### 2026-11-18 — fix-edgar-historical-fundamentals — assumption
- **Mistake**: The filer-identity guard (match a stored non-zero reported value against any freshly derived period, else fail the symbol) was designed and measured against live SEC payloads and run in the pre-enable audit only on the lane whose stored rows were already own-period values (homelab, version 2). The lane with the oldest shape (DO staging, version 1, where a first-seen comparative-column value could be the only stored row of a recent registrant) never got the audit; the operator's merge-and-enable instruction skipped it. At the live run ADBT and HONA failed the guard as if they were another filer, and the code could not clear them: remedy is a manual delete of their stored rows and a re-run.
- **Evidence**: `docs/roadmap/features/348-fix-edgar-historical-fundamentals/context.md` "DO staging — the 8 failed symbols, diagnosed" and "Step 15 — operator instruction after the lane A report" (pruned; see Archive Synthesis); design D-14/D-18 and Open Risks ("symbols failed by the filer guard stay at their old version").
- **Rule it implies**: A fail-closed guard that compares stored values with freshly derived ones must be rehearsed on every lane's stored-version shape, because the oldest buggy shape is the one least likely to match; if an audit is waived, treat guard failures as expected output and write the per-symbol clear-and-re-run remedy into the procedure before enabling.
### 2026-11-18 — fix-row-menu-stays-open — assumption
- **Mistake**: The "mark the element before the flow, then assert focus on the marked node" rule written into the feature's own columns-remount entry (fails.md:4030) was not sufficient. The orders table remounts once at page load, when the selected account resolves and the list query is re-keyed, so a marker set (or a menu opened) before that remount was silently lost and the confirm test failed once in a full local run, 10 times in 34 under load. The first repair (marking after the menu was open) was also wrong, because an open menu hides its trigger from role lookups.
- **Evidence**: `docs/roadmap/features/350-fix-row-menu-stays-open/context.md` session "after PR #1565 opened (test hardening)" and the implementation-spec Deviation Log "Steps 2, 4, 6, 8" (both pruned/rewritten; see Archive Synthesis, or `git show d0eea65f:docs/roadmap/features/350-fix-row-menu-stays-open/context.md`); `services/xstockstrat-ui/e2e/helpers/rowMenu.ts#openMarkedRowMenu`; `services/xstockstrat-ui/e2e/trader/orders.spec.ts` (feature-350 `beforeEach`).
- **Rule it implies**: A node-identity marker must be set in the same step that interacts through it (tag, then click the tagged node) so a remount in between fails loudly, and a page that remounts on load needs a wait on its first data request before the marker is placed; run a full e2e on the production build under load before opening the PR, since this surfaced only there. A full local run on a prebuilt production bundle (`E2E_PREBUILT=1`) is practical (692 tests) and should precede the PR; the 2026-08-10 entry's impracticality (fails.md, shadcn-sidebar-visual-rewrite) applies to dev-server full runs only, which 350's spec over-applied (impl-spec:128-129).

### 2026-11-18 — ensure-signals-watchlist-on-read — assumption
- **Mistake**: In sequential execute mode, steps were pushed to one PR branch back to back on the assumption that per-step pushes are harmless. Pushing Step 2 before the run for Step 1's head finished made that run's gitleaks step compute its range from the PR's current head (`Invalid revision range 7124942^..c24a73f`, 0 bytes scanned; trufflehog found 0 secrets), so the superseded head went red on "Secret scan" and "CI Gate". It was a stale-run race, not a leak, and was not re-run.
- **Evidence**: `docs/roadmap/features/351-ensure-signals-watchlist-on-read/context.md` session 2026-11-17T01:25:14Z, Accountability bullet 2 (pruned; see Archive Synthesis); PR #1561 commits `7f7e6b6`, `c24a73f`.
- **Rule it implies**: In sequential mode with no per-step PRs, push once at the end of the run or space step pushes until the previous head's Secret scan completes; treat a red Secret scan on a superseded head as a race only after confirming the current head's run is green.

### 2026-11-18 — delisted-symbol-handling — assumption
- **Mistake**: The product-spec scenarios for derived cross-service state were written as if portfolio's refresh and the asset-load day were synchronous with the scenario's steps. Four product-spec review rounds passed; the class first surfaced in design round 3 (O-42: the AC-29 Given had to say the flag alert was sent) and design round 4 found that AC-8 did not hold as written (a quote read re-warms a flagged symbol; the scan clause depends on portfolio's next refresh) and that many scenarios implicitly assumed the refresh had run and the load fell on a trading day. Fixing it cost operator-approved changes to already-approved scenarios (AC-29 Given in round 3; AC-8 and a first Background line in round 4; a second Background line in round 6) plus FR-2/FR-4/FR-12 amendments.
- **Evidence**: feature 352 debate.md O-42, O-52 and context.md round-3/round-4/round-6 gates (pruned; see Archive Synthesis, Governance record); `services/xstockstrat-marketdata/acceptance/delisted-symbol-handling.feature` Background.
- **Rule it implies**: When a scenario's outcome depends on another service's tick, poll or a trading-day clock, state that precondition in the Background at story time and check every Given for the day it implies; product-spec review should ask "which refresh must have run for this Then to hold?" for each cross-service scenario.
### 2026-11-18 — fix-analysis-held-position-drains — assumption
- **Mistake**: The round-1 design named `tests/test_list_opportunities_deadlines.py` as the harness for the AC-5 RED (a failed held drain keeps the previous opportunity queue) without opening its fixtures. That file replaces `_kick_opportunity_recompute` with a MagicMock, so `_run` is unreachable; the nearby alternatives stub `_compute_opportunities` with an AsyncMock; and under `make_servicer` `svc._portfolio` is None, so the real drain returns `{}` at its early exit. Any of those would have made the test green or red for the wrong reason. The adversary found it in round 3 and the operator had to reopen the decision (D-5 → D-12); a round-2 record claim that the daily refresh is "counted as a failed loop-tick item" had the same cause (written without reading `_log_items_tick`).
- **Evidence**: pruned debate.md O-5/P-2/R-9/R-13/D-12 and D-7→D-11 (`git show d0eea65f:docs/roadmap/features/356-fix-analysis-held-position-drains/debate.md`); `services/xstockstrat-analysis/tests/test_analysis_tick_telemetry.py` (`test_ac10_daily_refresh_failed_user_counted_and_queue_kept`, whole-stub `_portfolio`); nearest precedents: fails.md:3792-3800 (2026-11-10, feature 289: the same `make_servicer()` vacuous-harness trap in analysis tests) and the fake-level entry at fails.md:3350-3353; the new angle here is a design naming a RED harness without opening its fixtures.
- **Rule it implies**: A design or spec that names a test file or fixture as the RED harness must cite the fixture lines proving the real callee is reached (nothing on the path mocked, every dependency non-None), and a servicer built by `make_servicer` needs an explicitly assigned stub for each client it calls. A harness the author has not opened is the same vacuous-green risk as a fake that returns nothing.

### 2026-11-18 — fix-trading-reconcile-reads — assumption
- **Mistake**: The round-5 proposal assumed test fixtures run in paper mode "unless a live toggle exists" and planned to derive the expected `TradingMode` from the fake's `IsPaper()`. `fakeReconciliationBroker.isPaper` exists and its zero value maps to `TRADING_MODE_LIVE` in `reconcileTick`, and deriving the expectation from `IsPaper()` would have copied the production mapping into the check meant to pin it.
- **Evidence**: `services/xstockstrat-trading/internal/service/trading_reconciliation_test.go:1093` (`isPaper: true` set explicitly in the 358 fixtures); `services/xstockstrat-trading/internal/service/trading.go` `reconcileTick` TradingMode derivation (`IsPaper()` false -> LIVE); archived debate O-18/R-13 (358 context.md).
- **Rule it implies**: A test double's zero value can silently select the production-risk branch; set the field explicitly in every fixture that asserts a mode/enum and compare against the literal enum, never against a value re-derived from the same double.

### 2026-11-18 — fix-portfolio-signal-expiry-backfill — assumption
- **Mistake**: The batch C-16 promotion plan was generated from the triage-time `acceptance.feature` on main-dev (the scenario-promoter reads the main checkout), so it carried the pre-amendment @AC-1 wording with no `@FR-1`, and missed the design-phase @AC-2/@AC-3 that existed only on `feature/<slug>`. The operator had to issue a corrected plan; the first plan would have encoded a wording that passes on the buggy code. Same root cause as fails.md:3280 (252: plan computed before the feature's own scenario amendment); related to, but a different failure from, fails.md:3392 (269: the plan ignored scenarios the feature had already promoted — a dedup miss). What is new is the cause specific to bug features: the design-phase scenario appends live only on the feature branch, so the main-dev copy is the triage stub.
- **Evidence**: `git show d0eea65f:docs/roadmap/features/359-fix-portfolio-signal-expiry-backfill/context.md` lines 618-702 (first plan 618-655; "operator: corrected C-16 promotion plan" 657-702); resulting suite `services/xstockstrat-portfolio/acceptance/fix-portfolio-signal-expiry-backfill.feature`.
- **Rule it implies**: The scenario-promoter must read `acceptance.feature` from `origin/feature/<slug>` (`git show`), never the working checkout, and compare its `@AC-*` count against the plan before presenting it (reinforces fails.md:3282's rule; no new ID).

### 2026-11-19 — fix-mcp-tools-page — assumption
- **Mistake**: Two design rounds accepted guard tests that could not fail: a `fetch` mock that throws was planned as the proof that a route makes no request, although the route's bare `catch` turns the throw into the expected degraded response; and a spec guard's mutation rows asserted through a different predicate than its positive test, with no baseline, so a broken lookup would still "stop matching".
- **Evidence**: `docs/roadmap/features/360-fix-mcp-tools-page/debate.md` O-3/D-11 and O-15/D-15; `services/xstockstrat-ui/src/app/accounts/api/mcp-tools/route.ts` (bare `catch` → `reachable: false`); precedent done right: `services/xstockstrat-ui/src/lib/dbTlsPlatformGuard.test.ts` (`missingCa` shared by the positive and mutation tests).
- **Rule it implies**: When the code under test swallows errors, prove "no call" by asserting on the mock's call count, never by making the mock throw; a mutation self-check must call the same predicate as the positive test and assert the unmutated baseline first (reinforces the 2026-07-29 vacuous-gate rule; no new ID).

### 2026-11-26 — fix-analysis-per-symbol-isolation — assumption
- **Mistake**: The spec planned a contract reversal (a `FormulaExecutionError` no longer propagates out of `_compute_opportunities`), but its Step Dependencies listed only one of the two tests that pin the old contract. The second test, `test_formula_execution_error_still_propagates`, lived in a file outside the unit's **Files**, so Step 11 could not go green and blocked until the operator widened the scope. This is the same gap as the 2026-11-18 seed-curated-templates entry, where a seed migration broke earlier assertions nobody had listed. Design and spec both enumerated pinning tests by recall instead of by search.
- **Evidence**: `docs/roadmap/features/308-fix-analysis-per-symbol-isolation/implementation-spec.md` Deviation Log "Steps 11+12"; `services/xstockstrat-analysis/tests/test_analysis_servicer.py:5637` at `4b52469c`; fails.md "2026-11-18 — seed-curated-templates — migration".
- **Rule it implies**: When a step reverses a behavior, `/sdd-spec` must find every test that pins it with a repo-wide grep for the old outcome (for example `pytest.raises(<Error>)` near the changed entry point), not only the tests the debate cited, and list them all in the unit's **Files**. Candidate binding rule: extend step-constraints §C row 1.

### 2026-11-24 — authelia-sso — assumption
- **Mistake**: The round-10 design bound a new account action to "the session the handler sees", assuming the UI middleware's
  token refresh makes the refreshed session visible to the route on the same request. It does not: the middleware sets the
  refreshed cookies only on the response and forwards the original request headers, so the handler and server components
  still read the expired access token on the first request after a long idle gap (exactly the landing after an external
  IdP round trip).
- **Evidence**: `services/xstockstrat-ui/src/middleware.ts:56-69` (refresh branch), `:86-111`; `docs/roadmap/features/345-authelia-sso/debate.md` O-85, R-23, D-107.
- **Rule it implies**: A UI step that needs the signed-in user after any idle gap reads it through a session-gated JSON route
  called with `apiFetch` (401 → refresh → retry once), never from a server component or a middleware-exempt route's cookies.

### 2026-11-13 — fix-vendor-key-in-url — assumption
- **Mistake**: The round-1 design said `CheckRedirect` would close the redirect `Location`-parse leak of a query-string key. It cannot: Go's `net/http` `Client.do` parses `Location` before it calls `checkRedirect`, so the parse error, which quotes the key-bearing `Location`, is returned anyway. The same design also missed that a custom auth header (such as `apikey` or `X-Finnhub-Token`) is forwarded on a cross-host redirect, because Go strips only `Authorization`, `WWW-Authenticate`, `Cookie` and `Cookie2`.
- **Evidence**: `docs/roadmap/features/320-fix-vendor-key-in-url/debate.md` O-7 (round 2, blocking), D-4, D-5 and R-5; `services/xstockstrat-marketdata/internal/fmp/fmp_client.go:289-295`.
- **Rule it implies**: Take the key out of the URL; never rely on `CheckRedirect` to protect it. When a secret moves to a custom header, land `CheckRedirect` (`http.ErrUseLastResponse`) in the same step, with a cross-host redirect test written RED first.

### 2026-11-20 — fix-agent-mcp-transport-fallthrough — assumption
- **Mistake**: A design round accepted a subprocess regression test whose stderr assertion matched a token the buggy code already prints: the old fall-back warning and the new fail-closed error both render `MCP_TRANSPORT='htp'`, and `logging.basicConfig` sends the warning to stderr. The claimed RED then rested only on the old path not exiting within the timeout. Caught by the adversary in round 2, before any code.
- **Evidence**: `docs/roadmap/features/331-fix-agent-mcp-transport-fallthrough/debate.md` O-4/R-6; `services/xstockstrat-agent/app/main.py:44,64`.
- **Rule it implies**: When a fix replaces a warning with an error about the same input, the RED assertion must match text only the fixed code emits and assert the old message is absent; an echoed input value is never the discriminator (same family as the 2026-11-19 guard-tests-that-cannot-fail entry; no new ID).
### 2026-11-27 — pipeline-job-graph — assumption
- **Mistake**: A design debate stated a worst-case time bound as a closed-form number three times (170 s, 322 s, about 445 s) and each was wrong, because each sum of worst cases rested on a condition the text did not state (which task releases a slot, where a timeout starts counting, what the previous loop tick was still doing). The same shape recurred for "at most N queued" and "never deleted" claims. A second recurring trap in the same debate: a guard evaluated on an older snapshot than the row lock that follows it (`DELETE … WHERE id IN (SELECT … NOT EXISTS(guard) … FOR UPDATE SKIP LOCKED)` under READ COMMITTED does not re-check the guard when the locked row was only key-share-locked by a transaction that has since committed).
- **Evidence**: `docs/roadmap/features/367-pipeline-job-graph/debate.md` O-28, O-51, O-55, O-64 (bounds); O-74, O-78, O-81 (snapshot versus lock, then twice in the manual recovery SQL written to fix it).
- **Rule it implies**: In a design, state a bound as the invariants that produce it, each testable on its own, and list for every "never / always / at most" claim the condition it depends on. For any select-then-write on a row, say which snapshot evaluates each predicate and re-check under a snapshot taken after the lock.

### 2026-11-28 — pipeline-job-graph — assumption
- **Mistake**: The design specified an asyncpg pool `reset=` callback that raises when a connection is released inside a transaction. On asyncpg 0.31 that check can never fire: `PoolConnectionHolder.release` first runs `Connection._reset()`, which sends `ROLLBACK` for an open transaction (and reports it through the loop's exception handler), and only then calls the `reset=` callback, which sees a clean connection.
- **Evidence**: `docs/roadmap/features/367-pipeline-job-graph/implementation-spec.md` § Deviation Log (Step 6, operator ruling "Adopt asyncpg's behaviour"); `services/xstockstrat-analysis/tests/test_bounded_txn_real_pg.py:test_control_pool_rolls_back_a_stray_in_transaction_release`.
- **Rule it implies**: Before a design leans on a library callback's ordering, read the library's call site (here `asyncpg/pool.py` `release`) or pin it with a test at design time; a `reset=` callback can only add work after asyncpg's own rollback, never refuse a dirty release.

### 2026-11-28 — symbol-data-stage — assumption
- **Mistake**: Three design rounds in a row produced a mechanism that looked right on the happy path and broke under the operator's own remedy or a routine event: a per-job clock check that killed a run in flight when the delay key was raised; an outage breaker keyed on a status code the slow-vendor case never produces; a "nothing is written after done" promise checked in an earlier transaction than the write. Each was found only by walking named incidents hour by hour (a 40-minute outage, a key change mid-run, an operator requeue) and by asking which snapshot evaluates a guard.
- **Evidence**: `docs/roadmap/features/368-symbol-data-stage/debate.md` O-31, O-39, D-62; `services/xstockstrat-marketdata/internal/alpaca/client.go:121`.
- **Rule it implies**: For any guard that reads a config key, a clock or another row, state when it is read and when it is acted on, and re-read it under the lock in the writing transaction. For any failure detector, name the exact error the target failure produces in the callee's code before choosing the signal. Run an "operator on a bad day" walk before the consolidated design is called complete.

### 2026-11-29 — fix-identity-role-enum — assumption
- **Mistake**: PLAT-F1 (ts-proto `stringEnums=true`) recurred a fifth time (077, 078, notify PR #698, 316, now 371): identity's role maps were numeric-keyed, so every outbound `Role` encoded as `-1` (agent `Role.Name(-1)` → SSO 503) and every inbound role was dropped (`SetUserRoles` wrote `'{}'`). The module constitution itself (IDENTITY-9) asserted "the proto Role enum is numeric", and numeric unit fixtures that bypassed the codec encoded the bug and passed.
- **Evidence**: `docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.md`; `services/xstockstrat-identity/src/grpc/identityServiceImpl.ts:41-53` @ `bec844e`; `services/xstockstrat-identity/docs/context-constitution.md:22`; `docs/roadmap/features/371-fix-identity-role-enum/debate.md` D-1, D-15, D-26.
- **Rule it implies**: Pin every hand-written enum mapper in a Node service with real bytes through the generated service definition's `requestDeserialize`/`responseSerialize`, against a golden produced by a different encoder; a constitution claim about an enum's runtime form cites the codegen option (`packages/proto/buf.gen.yaml`), not the `.proto` (extends PLAT-F1; no new ID).

### 2026-12-01 — third-party-sso-oidc — duplication
- **Mistake**: A second feature (345 authelia-sso) was opened for the same capability (SSO) while the draft 280 was still open. 345's recon (R-11) and its product-spec re-review flagged the overlap only as "needs an owner decision", and nobody resolved it until 345's final pre-merge review. Meanwhile the stale draft held `merge-order.md` rows, including a migration-`047` ownership tie with 306, and those rows outlived the cancellation.
- **Evidence**: `docs/roadmap/features/345-authelia-sso/recon.md@a47de0e9:174`; `345-authelia-sso/context.md@a47de0e9:390,477,567,606-608`; `docs/roadmap/features/280-third-party-sso-oidc/context.md` Archive Synthesis; `docs/roadmap/features/merge-order.md` (rows naming 280).
- **Rule it implies**: When recon finds an open draft covering the same capability, get an owner ruling (merge, supersede or cancel) before the design debate, then in the same change move the loser to `demoted/canceled` and clean its `merge-order.md` rows.

### 2026-12-01 — fix-analysis-per-symbol-isolation — assumption
- **Mistake**: The spec planned for e2e fixtures to import the wire token `EVALUATION_FAILED_PROVENANCE` from `src/lib/readinessCue.ts`. Under Playwright's CJS transform, that module's `@phosphor-icons/react` value import throws `exports is not defined in ES module scope`, and the whole suite lists 0 tests. That forced a second TS copy of the token in `e2e/fixtures/opportunities.ts`, against C-18. A phosphor value import in a shared `src/lib` module had already broken the server bundle once (fails.md 2026-08-25 `155-watchlist-opportunity-signal-cues` entry, `opportunityShared.tsx`).
- **Evidence**: `services/xstockstrat-ui/e2e/fixtures/opportunities.ts`; `docs/roadmap/features/308-fix-analysis-per-symbol-isolation/implementation-spec.md@a47de0e9` Deviation Log "Step 16".
- **Rule it implies**: A wire token or constant that e2e fixtures or server code need lives in a `src/lib` module with no client-only (icon or React) value import. Treat `readinessCue.ts` as client-leaf only.

### 2026-12-01 — fix-fundsignal-scoring-correctness — assumption
- **Mistake**: A step checked for a regenerated proto field with `grep -c <field> *_pb2.py`. Generated Python stubs embed the serialized descriptor, and the length byte before the name makes Python escape the field's first character (`\x13\x63onviction_provided`). The grep reported 0 on a correct tree.
- **Evidence**: `docs/roadmap/features/309-fix-fundsignal-scoring-correctness/context.md@a47de0e9:638-643` ("Verification fixes").
- **Rule it implies**: Verify a regenerated proto field through `Message.DESCRIPTOR.fields_by_name[...]`, never by grepping generated bytes.

### 2026-12-01 — fix-fundsignal-scoring-correctness — config
- **Mistake**: Inside a worktree, `buf breaking --against <git-common-dir>#ref=HEAD` resolved the main checkout's HEAD, which was on another branch with a different `ingest.proto`, not the worktree's HEAD. The local feature ref was also stale. The verdict had to be rerun against the explicit synced tip SHA.
- **Evidence**: `docs/roadmap/features/309-fix-fundsignal-scoring-correctness/implementation-spec.md@a47de0e9:700-703`.
- **Rule it implies**: In a worktree, pass `#ref=<explicit sha>` to `buf breaking`. This refines the insights.md entry near :1876 that recommends `#ref=HEAD`.

### 2026-12-01 — fix-fundsignal-scoring-correctness — assumption
- **Mistake**: A durable rule had written the defect into the suite. The old `@AC-8 @feature-201` text ("strategy composite differs from the producer, which passes pe_ratio as 0.0") had been signed off under C-16 as a by-design divergence. The divergence existed only because the producer's wire-zero scored missing P/B and D/E as top, so the defect itself was accepted as a business rule until 309.
- **Evidence**: `docs/roadmap/features/309-fix-fundsignal-scoring-correctness/context.md@a47de0e9:33` (operator decision 2026-11-10); `recon.md@a47de0e9:79-80`; `product-spec.md@a47de0e9:80-81`.
- **Rule it implies**: Before a C-16 sign-off of a "by design" divergence between two components, check whether the divergence comes from a known or suspected defect in either one.

### 2026-12-01 — fix-fundsignal-scoring-correctness — assumption
- **Mistake**: After the retraction migration was dropped, its open gate 2 (confirming the `ingested_at < 2026-10-31` cutoff, taken unverified from 246's feature.md) was declared moot as "a parameter of the dropped migration". The same cutoff was also a parameter of the read-only SELECT whose `(0 rows)` result is the only thing closing @AC-4.
- **Evidence**: `docs/roadmap/features/309-fix-fundsignal-scoring-correctness/context.md@a47de0e9:794`; `implementation-spec.md@a47de0e9:48`; `design.md@a47de0e9:192-193`.
- **Rule it implies**: An evidence query that replaces a dropped mechanism inherits every unverified parameter of that mechanism. Dropping the mechanism does not make those gates moot.

### 2026-12-01 — fix-sandbox-result-contract — assumption
- **Mistake**: The boot self-test reused production `execute_formula`, and the spec judged that it "can only latch the existing once-flags", which it treated as harmless. A blind watchdog tick during the self-test logged CANNOT_OBSERVE, latched the process-global once-flag and zeroed the `indicators.sandbox.memory_watchdog_observable` gauge, overriding the companion probe's verdict. The tick happens only when the ~50 ms run outlives one 50 ms `_TICK_S`, so this would have been intermittent in production. It was caught by Step 4 tests and forced an operator-approved fold (`_self_test_isolated`). That function isolates only the `unobservable` flag; the `oom_score_adj` once-warning can still fire at boot.
- **Evidence**: `services/xstockstrat-indicators/app/services/sandbox_probe.py` (`_self_test_isolated`); `docs/roadmap/features/310-fix-sandbox-result-contract/implementation-spec.md@a47de0e9:909-926`; `context.md@a47de0e9:500,611-616`.
- **Rule it implies**: When a startup self-test drives production code, list every process-global latch, once-flag and gauge that code can set. Isolate and restore each one, or explicitly accept it, and add a regression test asserting the companion probe's outcome is unchanged.

### 2026-12-01 — fix-sandbox-result-contract — assumption
- **Mistake**: The design assigned conditional wording edits to defect-report `.status` sidecars, whose contract allows only a status token and a `ref:` line, so the spec had to move the wording into the findings log. A late operator ruling then stamped the sidecars `resolved` before the integration PR merged, which created an obligation to revert them if the PR were abandoned.
- **Evidence**: `docs/roadmap/features/310-fix-sandbox-result-contract/implementation-spec.md@a47de0e9:874-878,961-966`; `context.md@a47de0e9:695-702`; `.claude/skills/sdd-qa/reference/defect-filing.md` § The status sidecar.
- **Rule it implies**: Before a design edits a structured artifact, check that artifact's format contract. A pre-merge "resolved" stamp needs a named owner for reverting it.

### 2026-12-01 — fix-sandbox-result-contract — assumption
- **Mistake**: The specs split each fix into a service step followed by a separate test step, and the service steps' Verification blocks carried no behaviour assertion. Neither step could show an honest RED: the existing suites passed before and after the service change, and the test step ran only after the service step had landed. RED evidence had to come from uncommitted scratch probes or from temporarily restoring the pre-step file from `<sha>~1`. This recurred in 309 and 310.
- **Evidence**: `docs/roadmap/features/310-fix-sandbox-result-contract/implementation-spec.md@a47de0e9` Deviation Log (:885-941); `docs/roadmap/features/309-fix-fundsignal-scoring-correctness/implementation-spec.md@a47de0e9:710-728`.
- **Rule it implies**: When `/sdd-spec` splits a service change from its tests, the service step's Verification carries a behaviour assertion that fails before the change, or the two land as one unit. The fails.md entry near :4161 has the same symptom (uncommitted probes) with a different cause (worktree stub resolution).

### 2026-12-01 — fix-position-fold-correctness — assumption
- **Mistake**: The ledger `idempotency_key` is a global primary key, but the first design keyed bracket-leg emits on the broker leg id alone (`bracket-leg:<legID>:…`). IBKR leg ids can repeat across accounts, so a second account's exit fill would have been silently dropped. GetPnL's dedup maps had the same bare-id assumption. Fixing both needed an operator reopen and a scope extension.
- **Evidence**: `services/xstockstrat-ledger/migrations/002_idempotency_keys.up.sql`; `docs/roadmap/features/311-fix-position-fold-correctness/context.md@a47de0e9:37,49,1501-1514`.
- **Rule it implies**: An idempotency or dedup key built from an external (broker) id includes every tenant dimension (account, user) that the id is unique within. Related: the fails.md entry on stable key inputs near :2117.

### 2026-12-01 — fix-position-fold-correctness — assumption
- **Mistake**: 311's context.md grew to about 450 KB because every `sdd-batch` design round (11 of them) appended a full JSON synthesis and Open Threads block. Execute steps could not read it in full ("design-round sessions … not read line by line"), and `/sdd-distill` had to run before execute.
- **Evidence**: `docs/roadmap/features/311-fix-position-fold-correctness/context.md@a47de0e9:42-2874` (round state blocks), `:2884`, `:3448`.
- **Rule it implies**: Design-gate state belongs in `debate.md` and a single overwritten round-state block, not re-appended to context.md each round. Execute must never depend on reading a file larger than its read cap.

### 2026-12-01 — fix-position-fold-correctness — assumption
- **Mistake**: Fill events were emitted only by a poller that iterates the in-memory `s.orders` working set. Broker-created child orders (bracket legs) lived only in `trading.order_brackets` and never entered that set, so their fills were never emitted. Brackets are on by default, so every protected position's exit was missing from realized P&L from feature 030 until feature 251 made GetPnL read the fills and the gap surfaced.
- **Evidence**: `services/xstockstrat-trading/internal/service/trading.go:1727` (`for _, o := range s.orders`) at `a47de0e9`; fix `pollBracketLegFills` + `services/xstockstrat-trading/migrations/012_bracket_legs.up.sql`; `docs/roadmap/features/311-fix-position-fold-correctness/context.md` Archive Synthesis.
- **Rule it implies**: When a feature creates broker-side orders outside the main order path (legs, OCO children), its design names the observer that emits their fills, and an AC asserts a ledger fill for them.

### 2026-12-01 — fix-read-path-owner-trust — header
- **Mistake**: An ownership check written as `rec.UserID != callerUserID` passes when both sides are `""`. A headerless caller could update credentials on, deregister, or list an owner-less broker account, and re-insert it into the live broker pool. The bug was latent: `extractUserID` returns `""` when there is no header, and `broker_accounts.user_id` is `NOT NULL` but still accepts `''`. Round 1 missed it; the round-2 adversary found it.
- **Evidence**: `services/xstockstrat-trading/internal/service/trading_broker_owner_gate_test.go`; `docs/roadmap/features/312-fix-read-path-owner-trust/context.md` Archive Synthesis (round-2 O-7).
- **Rule it implies**: Every owner-equality check first rejects an empty caller (`caller == "" → PermissionDenied`). Grep every `!= caller*` comparison and add a headerless test on an empty-owner row.

### 2026-12-01 — fix-read-path-owner-trust — header
- **Mistake**: The trading gRPC server registered only `ChainUnaryInterceptor`, so `FromContext(stream.Context())` was always empty on stream RPCs. The gap stayed invisible because the service-level tests seed the context directly. Once the body read was removed, a header-only resolver would have refused every stream.
- **Evidence**: `services/xstockstrat-trading/cmd/server/main.go` (`ChainStreamInterceptor`); `services/xstockstrat-trading/internal/middleware/propagation_test.go`; `docs/roadmap/features/312-fix-read-path-owner-trust/debate.md@a47de0e9:20-21,45`.
- **Rule it implies**: A Go service that adopts header identity on a streaming RPC must register a stream interceptor that shares the unary extraction helper, and must prove it on the wire over bufconn.

### 2026-12-01 — fix-system-identity-paths — assumption
- **Mistake**: Recon recommended, and round-1 design settled (D-2), minting a per-cycle `x-trace-id` that was passed only as call metadata to ledger "for traceability". Nobody checked whether the receiver reads it, and ledger `appendEvent` reads only `x-user-id` from metadata. The round-2 adversary found it, and the fix cost an operator reopen plus two more rounds.
- **Evidence**: `services/xstockstrat-ledger/src/grpc/ledgerServiceImpl.ts` (appendEvent metadata read); `docs/roadmap/features/313-fix-system-identity-paths/debate.md@a47de0e9:23,90,92`.
- **Rule it implies**: Before a design adds an id or header "for correlation", grep the receiving handler for where it is read and persisted. If it is not, use the persisted request field (`correlation_id`).

### 2026-12-01 — fix-system-identity-paths — assumption
- **Mistake**: A test spy that restated the core function's signature turned a new keyword argument into a `TypeError`. The code under test's per-item `except Exception` swallowed it, so an existing dedup guard test (`@AC-4 @feature-166`) would have kept passing for the wrong reason. It was caught only in design round 4.
- **Evidence**: `services/xstockstrat-ingest/tests/test_mcp_client_loop.py` (spy forwards `**kw`); `docs/roadmap/features/313-fix-system-identity-paths/debate.md@a47de0e9:40,78` (D-19, O-14).
- **Rule it implies**: When changing a function's signature, grep tests for wrappers or spies that restate it. Make them forward `*args, **kw`, and land the signature change and the spy fix as one atomic unit.

### 2026-12-01 — fix-system-identity-paths — assumption
- **Mistake**: The triage-authored AC-2 had two bad Thens. "`_compose` does not raise" names a private method, and because promotion is whole-scenario and never rewritten, it would have frozen an implementation detail into the durable suite. "The order_snapshots row is marked degraded" asserts a column that does not exist; degraded exists only as a ledger event. The second is recurrence #2 of fails.md:3174-3177 on the same consumer, this time produced by the bug template. Recon caught it by reading the ledger.
- **Evidence**: `docs/roadmap/features/313-fix-system-identity-paths/debate.md@a47de0e9:53,74` (R-7, O-10); `recon.md@a47de0e9:149`; `docs/sdd/business-rules/CLAUDE.md`.
- **Rule it implies**: At `/sdd-story` and `/sdd-triage` and at review, reject any Then that names a function or method or asserts unverified persisted state. Thens state consumer-observable outcomes only.

### 2026-12-01 — fix-system-identity-paths — config
- **Mistake**: The feature branch was cut from a base that lacked `scripts/check-duplication.py`. The pre-commit hook printed "can't open file" and still let every spec commit through, so the DRY guard silently did not run until main-dev was merged.
- **Evidence**: `docs/roadmap/features/313-fix-system-identity-paths/context.md` Archive Synthesis (scars).
- **Rule it implies**: A pre-commit hook whose script is missing must fail, not pass. Until it does, merge main-dev before the first commit on a stale branch.

### 2026-12-01 — fix-alert-event-targeting — assumption
- **Mistake**: The spec claimed a new PromQL expression passes the produced-signals guard and told the executor "do not edit the guard", without ever running the guard. Its tokenizer read the `m` of `offset 15m` as a metric identifier, and the guard's own unit test pinned that behaviour. The block surfaced only at Step 5 execute and needed an operator scope expansion.
- **Evidence**: `scripts/check-otel-produced-signals.py` (offset stripping); `docs/roadmap/features/315-fix-alert-event-targeting/implementation-spec.md@a47de0e9:480-483,525-526,648-659`.
- **Rule it implies**: A spec that adds an expression to a CI-guarded asset runs that guard on the exact expression at spec time. "Do not edit the guard" is valid only with that run's output in hand (F-04).

### 2026-12-01 — fix-alert-event-targeting — config
- **Mistake**: Spec Verification blocks wrote `GOWORK=off COVERPKGS=$(…) && go test …`. When the prefix sits before a bare variable assignment, `GOWORK=off` becomes an ordinary shell variable and is exported to nothing, so it never reached `go list` or `go test`. The review missed it, and the impl-spec session caught it by hand. It recurred the same week in feature 323.
- **Evidence**: `docs/roadmap/features/315-fix-alert-event-targeting/implementation-spec.md@a47de0e9:300-303`; `docs/roadmap/features/323-fix-orphaned-code/implementation-spec.md@a47de0e9` (impl-spec review fix).
- **Rule it implies**: In multi-command verification blocks, use `export VAR=…` on its own line, or put the prefix on each command (`COVERPKGS=$(GOWORK=off go list …) && GOWORK=off go test …`).

### 2026-12-01 — fix-notify-stream-contract — assumption
- **Mistake**: The operator's REOPEN ruling (D-2/D-6/R-2/D-7) reached the round-4 session only as text inside the workflow's computed task. The relayed reply ("Yes, resume all together") named no register ID, and neither context.md nor debate.md recorded a ruling. The mediator correctly refused to apply the reopens, so the debate burned a round, and round 5 applied them only under a non-blocking item with a revert clause.
- **Evidence**: `docs/roadmap/features/316-fix-notify-stream-contract/context.md` Archive Synthesis (scars); `context.md@a47de0e9:402,506,725,744`.
- **Rule it implies**: An orchestrator relaying an operator ruling on register IDs writes it verbatim, with a timestamp, to context.md and flips the P-n verdicts in debate.md before the next round starts. Computed task text is never the record. Complements fails.md:4146-4148.

### 2026-12-01 — fix-notify-stream-contract — assumption
- **Mistake**: A long-lived push stream treated `call.write()` as delivery and discarded its `false` return. Node Writables, grpc-js server streams included, never throw on a full buffer, and HTTP/2 flow control caps only the bytes on the wire. A stalled peer therefore grew server memory without bound (reproduced: 299,937 messages queued, RSS 59 → 476 MB). Unit tests could not show it, because mocks return `undefined` from `write` and grpc-js test clients never stall. It was found only by a constitution sweep.
- **Evidence**: `git show a47de0e9:docs/reports/2026-10-19-notify-stream-ignores-backpressure-defect.md`; fix `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts` (writableLength cap).
- **Rule it implies**: Every server-push loop (gRPC server stream, SSE bridge) checks `writableLength` or the `write()` return against a cap and evicts with a status. Review greps for unused `write(` returns in long-lived stream handlers.

### 2026-12-01 — fix-marketdata-miss-path-noise — assumption
- **Mistake**: A pre-registered Loki gate fixed a 7-day window for a bursty log flood. The window read 0 hits (DROP), while the following days had six symbols over the threshold. The operator overrode the gate with out-of-window evidence, and only staging was queried although the gate named staging and production.
- **Evidence**: `docs/roadmap/features/317-fix-marketdata-miss-path-noise/context.md` Archive Synthesis (gate result and query); `design.md@a47de0e9:138-141,172-174`.
- **Rule it implies**: For a bursty signal, gate on the max over a span reaching to now (or at least two burst periods), in every named environment, and state in advance what out-of-window evidence counts.

### 2026-12-01 — fix-marketdata-miss-path-noise — config
- **Mistake**: `check-config-wiring.mjs` treats a reader in a new Go file as `unattributed` until `scripts/config-wiring.json` has a `registry.receivers["<file>:cfg"]` entry, and the parameter must also be named `cfg`. Two re-spec and operator rounds went on reader placement because the fallback's registry cost was not stated up front. fails.md:3832's "no config-wiring.json entry" rule covers `findings` only.
- **Evidence**: `scripts/check-config-wiring.mjs` (receivers attribution); `docs/roadmap/features/317-fix-marketdata-miss-path-noise/context.md` Archive Synthesis.
- **Rule it implies**: When a design adds a config reader, state at design time whether its file already has a `receivers` entry. When offering the operator a fallback, list its registry and placement cost.

### 2026-12-01 — fix-marketdata-miss-path-noise — assumption
- **Mistake**: A repo struct carrying both `pool` and `db` handles (`db: pool` in production) had one method on `r.pool.Exec`. Under the `NewPortfolioRepoWithDB` fake that method nil-panicked, and the panic aborted the test binary and hid later REDs.
- **Evidence**: `services/xstockstrat-portfolio/internal/repository/portfolio_repo.go` (`UpdatePositionBracket`); `docs/roadmap/features/317-fix-marketdata-miss-path-noise/implementation-spec.md@a47de0e9:114-117`.
- **Rule it implies**: Repo methods use the injectable handle (`r.db`). Recon greps for the odd one out before planning a fake-based test.

### 2026-12-02 — fix-retired-surface-proto-cleanup — assumption
- **Mistake**: Removing a positional `string` parameter that sits just before a variadic `...string` left old call sites compiling: the stale argument became the first variadic element, so `NewWatcher(ep, env, cfg.TradingMode, "trading")` subscribed to the namespace `paper`. No `cmd/server` test existed to catch it.
- **Evidence**: `services/xstockstrat-trading/internal/config/config.go` (`NewWatcher`); `services/xstockstrat-trading/cmd/server/main.go`.
- **Rule it implies**: When changing a signature that ends in a same-typed variadic, the spec adds a caller-shape guard (a test or an exit-code check on the real call site), or the variadic changes to a distinct type.

### 2026-12-02 — fix-retired-surface-proto-cleanup — assumption
- **Mistake**: Design decisions rested on code that peer features changed before execute. D-3 kept a "321-owned live consumer" that 321 had removed, and Steps 29/30 edited a config-service watcher that 323 had deleted. Both surfaced only at the execute-setup re-spec (branch 168 commits behind), and the first forced an operator re-decision.
- **Evidence**: `docs/roadmap/features/322-fix-retired-surface-proto-cleanup/context.md@a47de0e9:535-545`; `implementation-spec.md@a47de0e9:1053,1331`.
- **Rule it implies**: Every design decision premised on a peer feature's code is listed as a re-verify item for the execute branch sync. Related: fails.md:3815.

### 2026-12-02 — fix-retired-surface-proto-cleanup — assumption
- **Mistake**: golangci-lint's default `max-same-issues` (3) truncated the SA1019 list, so the rule "add `//nolint` directives only where lint flags" (D-6) undercounted: trading had 5 sites and lint showed 3.
- **Evidence**: `docs/roadmap/features/322-fix-retired-surface-proto-cleanup/implementation-spec.md@a47de0e9` § Deviation Log (Step 13).
- **Rule it implies**: When lint output decides where suppressions go, run with `--max-same-issues=0 --max-issues-per-linter=0`.

### 2026-12-02 — fix-retired-surface-proto-cleanup — assumption
- **Mistake**: `/sdd-batch-execute` wraps every Verification block as `( <fence> ) >log 2>&1`. When a spec fence ends in a `# comment`, the `)` appended to that line is commented out. 322's executor moved the `)` onto its own line by hand in about 20 Deviation Log entries, and the same variant recurred in 308, 310 and 317. It is distinct from fails.md:4166 (a trailing grep owning `exit=`).
- **Evidence**: `.claude/workflows/sdd-batch-execute.js` (Verification wrapper); `docs/roadmap/features/322-fix-retired-surface-proto-cleanup/implementation-spec.md@a47de0e9:1569-1707`; the Archive Synthesis of 308, 310 and 317 (`context.md`).
- **Rule it implies**: Spec Verification fences never end in a trailing `#` comment, or the workflow template puts the closing `)` on its own line.

### 2026-12-02 — fix-orphaned-code — assumption
- **Mistake**: An orphan list verified at triage, review, recon and spec decayed before execute. Peer 355 launched and made two "orphans" live: a prompt file read by its tests and durable @AC-15, and a module path stored on every row. `merge-order.md` had pre-decided "resolve as a delete" without checking 355's tests. It cost two operator rulings, an @AC-2 amendment and a re-review.
- **Evidence**: `docs/roadmap/features/merge-order.md` (323↔355 row); `services/xstockstrat-agent/acceptance/mediated-source-extraction-instructions.feature`; `git show a47de0e9:docs/reports/2026-10-19-orphaned-code-defect.md` (4 of 10 items misclassified by a static scan).
- **Rule it implies**: Re-verify every absence claim at execute preflight against peers launched after the spec stamp, including their tests and durable suites. A merge-order "resolve as delete" note names the peer's readers.

### 2026-12-02 — fix-orphaned-code — assumption
- **Mistake**: `/sdd-batch-execute`'s "pnpm-lock.yaml differs from main-dev" gate blocked the dependency-changing step and every later step on that branch, so 4 of 9 steps ran by hand.
- **Evidence**: `.claude/workflows/sdd-batch-execute.js` (lockfile gate).
- **Rule it implies**: At `/sdd-spec`, put a dependency-changing step last, or plan its trailing steps for hand execution.

### 2026-12-02 — fix-telemetry-startup-log — assumption
- **Mistake**: Markdown table escaping in `debate.md` mangled `|`-bearing code: `||` rendered as `//` in D-2, which cost a whole round-2 clarification (D-7), and recurred in D-12 as `string / undefined`.
- **Evidence**: `docs/roadmap/features/329-fix-telemetry-startup-log/debate.md@a47de0e9:21,26,31`.
- **Rule it implies**: Escape pipes (`\|\|`) in register tables and spell the operator in words; treat `//` and ` / ` inside code spans as suspect.

### 2026-12-02 — fix-telemetry-startup-log — assumption
- **Mistake**: Feature 226 moved endpoint resolution into the SDK by dropping the exporter argument, but kept the orphaned `endpoint` local as the startup log's source, so the log reported a value the system no longer used. It survived because 226's tests asserted only the `[otel] tracing enabled` prefix and never ran the unset case; a findings scan found it, not a test.
- **Evidence**: `git show a47de0e9:docs/reports/2026-10-19-telemetry-startup-log-raw-endpoint-defect.md` (Root cause hypothesis); `docs/roadmap/features/329-fix-telemetry-startup-log/recon.md@a47de0e9:33,149-151`.
- **Rule it implies**: When a refactor removes a value's only functional consumer, grep the remaining readers of that local in the same PR. A diagnostic that echoes an input is asserted on its full value, never a prefix.

### 2026-12-02 — fix-agent-mcp-transport-fallthrough — assumption
- **Mistake**: The design predicted the subprocess regression test's RED as a 20 s timeout and closed O-1 on "the child imports `app.main` without the conftest gen setup". Measured, the buggy child exits 1 in about 1 s on `ModuleNotFoundError: gen`, because pytest-only import paths (`tests/conftest.py`) are absent in a subprocess. `returncode != 0` therefore passed on buggy code; only the unique-token assertion kept the RED.
- **Evidence**: `docs/roadmap/features/331-fix-agent-mcp-transport-fallthrough/implementation-spec.md@a47de0e9:138-144,244-248`; `design.md@a47de0e9:61-64`; `services/xstockstrat-agent/app/config/watcher.py`.
- **Rule it implies**: For a subprocess or entrypoint regression test, measure the RED on today's code with the exact child env before spec approval, and never let the exit code be the discriminator. Family: fails.md:4241, :4266.

### 2026-12-02 — fix-agent-mcp-transport-fallthrough — assumption
- **Mistake**: The design relied on ledger entry fails.md:432 ("agent absent from the CI lint matrix") as a current fact. By spec time the agent was already in `python-lint`.
- **Evidence**: `docs/roadmap/features/331-fix-agent-mcp-transport-fallthrough/implementation-spec.md@a47de0e9:294-297`; `.github/workflows/ci.yml` (`python-lint` agent row).
- **Rule it implies**: Ledger entries are dated observations. Re-verify any ledger claim about CI, config or file layout against the tree before a design depends on it.


### 2026-12-02 — authelia-sso — assumption
- **Mistake**: The design's single-flight plus 30 s cooldown covered the JWKS fetch, but the implemented authenticate path made a separate discovery fetch per request. Every forged bearer during an issuer outage triggered its own outbound GET (40 for 40), and a stale discovery cache returned 503 on a valid key set. An independent security review caught it after all 58 steps were green.
- **Evidence**: `services/xstockstrat-agent/app/jwks.py`, `services/xstockstrat-agent/app/sso_auth.py`; `docs/roadmap/features/345-authelia-sso/context.md@a47de0e9:1174-1177`.
- **Rule it implies**: Every outbound fetch reachable from an unauthenticated request path goes through the same single-flight and cooldown gate, pinned by a test that counts outbound calls for N forged tokens.

### 2026-12-02 — authelia-sso — assumption
- **Mistake**: A 9-round design (D-1..D-100) was debated and approved against a cross-repo upstream SSO spec that was not yet frozen. The upstream re-spec eight days later superseded about 35 decisions plus the recon, spec and a 52-step impl-spec, forcing a second full design run.
- **Evidence**: `docs/roadmap/features/345-authelia-sso/context.md@a47de0e9:352-369`; `debate.md@a47de0e9` P-4.
- **Rule it implies**: A feature whose behaviour is dictated by another repository's spec starts `/sdd-design` only after that spec is owner-approved and final, and records the upstream commit it is grounded on.

### 2026-12-02 — authelia-sso — assumption
- **Mistake**: The e2e stub IdP byte-compared the `client_secret_basic` header, but RFC 6749 § 2.3.1 form-urlencodes the client id and secret (openid-client encodes `-` as `%2D`), so every callback failed on the first real-client run.
- **Evidence**: `docs/roadmap/features/345-authelia-sso/context.md@a47de0e9:1117-1121`.
- **Rule it implies**: A test double for a standards protocol decodes its inputs per the RFC, never by byte equality against a fixture literal.

### 2026-12-02 — authelia-sso — assumption
- **Mistake**: A `'use client'` page imported a shared constants module that transitively pulled `node:crypto` (`ssoErrors.ts` → `ssoTxn.ts`), which failed the build with `UnhandledSchemeError`. It is the mirror image of the 2026-12-01 fix-analysis-per-symbol-isolation entry (a client-only import in a server-shared module).
- **Evidence**: `services/xstockstrat-ui/src/lib/ssoErrorCodes.ts`; `docs/roadmap/features/345-authelia-sso/implementation-spec.md@a47de0e9:2255-2258`.
- **Rule it implies**: Constants that client components need live in a leaf `src/lib` module with no `node:` or server-only imports.

### 2026-12-02 — authelia-sso — assumption
- **Mistake**: The design's RED proof for type-level guards ("remove one `@ts-expect-error` → TS2578") was wrong. Removing it yields TS2345; TS2578 appears only when the guarded typing itself is absent.
- **Evidence**: `docs/roadmap/features/345-authelia-sso/implementation-spec.md@a47de0e9:2240-2243`.
- **Rule it implies**: Prove an `@ts-expect-error` guard by reverting the typing it protects, not by deleting the directive.

### 2026-12-02 — fix-mcp-tools-page — assumption
- **Mistake**: A BFF route reached a sibling component through `*_PUBLIC_URL` (the internet-facing edge) from inside the deployment. It worked on DigitalOcean and failed silently on homelab, where the edge returns 404; the bare `catch` turned the failure into `reachable: false`, and the e2e spec stubbed the BFF, so the real handler was never exercised.
- **Evidence**: `git show a47de0e9:docs/reports/2026-11-19-mcp-tools-page-empty-on-homelab-defect.md`; fix PR #1589 (`51da5e0`). Same family as fails.md:2436.
- **Rule it implies**: Server-side code never reads a `*_PUBLIC_URL` to call a platform component; it uses the internal `_ENDPOINT`. A degrade-to-empty catch path needs a unit test of the real handler.

### 2026-12-02 — fix-a-filtered-listopportunities — assumption
- **Mistake**: Server-side request filters (features 190 and 215) were added to a read whose "no rows" branch triggers a full recompute, without re-auditing that branch. "Nothing matched" became "nothing fresh exists", so a 15 s poll re-kicked a full compute on every poll. Operators then adopted the side effect as an undocumented recompute lever, which turned the fix into a behaviour removal needing an operator ruling.
- **Evidence**: `git show a47de0e9:docs/reports/2026-11-25-analysis-filtered-empty-opportunity-read-kicks-full-recompute-defect.md`; `docs/roadmap/features/365-fix-a-filtered-listopportunities/context.md` Archive Synthesis (D-2). Sibling of fails.md:2278.
- **Rule it implies**: When adding a filter parameter to a read, grep every branch that acts on that read's emptiness or count and re-decide it on unfiltered state.

### 2026-12-02 — fix-a-filtered-listopportunities — assumption
- **Mistake**: Recon trusted a test fake's comment ("does not apply filter kwargs") and planned blanket read-patching. The fake actually filters on 3 of its 6 kwargs, a vacuous-green risk that only the adversary caught.
- **Evidence**: `services/xstockstrat-analysis/tests/test_analysis_servicer.py` (`_FakeOppRepo`).
- **Rule it implies**: Verify a fake's behaviour by reading its body, not its comment, before designing patch-based tests.

### 2026-12-02 — opportunity-live-only-rotation — assumption
- **Mistake**: A test stub emulated only the one WHERE dimension its caller used (`include_expired`). When the caller changed that flag, the stub served rows the real repository filters out by symbol, so the test stayed green while no longer exercising its scenario.
- **Evidence**: `services/xstockstrat-analysis/tests/test_list_opportunities_deadlines.py` (`_symbol_scoped`); `docs/roadmap/features/366-opportunity-live-only-rotation/implementation-spec.md@a47de0e9:854`.
- **Rule it implies**: A repository read stub applies every filter argument the real query applies, or delegates to the real filter. Near fails.md:3351.

### 2026-12-02 — pipeline-job-graph — assumption
- **Mistake**: A virtual-time bound test asserted `virtual_time.now - start <= 8` right after `advance(8)`. That measures the clock, not the operation, and with CI's loop-time origin the float difference was `8.000000000000007`, so the test failed only in CI. A sibling assertion (`now - started <= 14`) was tautological.
- **Evidence**: `docs/roadmap/features/367-pipeline-job-graph/context.md@a47de0e9:710-718` (PR #1639, commit `43bb05e`); `services/xstockstrat-analysis/tests/test_job_graph_worker.py` (`test_a_control_lane_operation_lasts_at_most_eight_seconds`).
- **Rule it implies**: In virtual-clock tests, record the operation's own completion time (a done-callback) and compare that; pin a non-round clock origin locally so float error shows before CI.

### 2026-12-02 — pipeline-job-graph — assumption
- **Mistake**: A migration-number collision (config `060`, 367 versus 345) was "resolved" twice by records the overlap gate does not accept. First a `Blocking Dependencies` row with `Resolved=No`, which would have warned 367's integration PR until 345 launched and contradicted the operator's "neither waits". Then a non-blocking prose note, which the next scan still failed ("Rename one before executing"). Only a renumber closed it.
- **Evidence**: `docs/roadmap/features/367-pipeline-job-graph/context.md@a47de0e9:309-361`; `docs/roadmap/features/merge-order.md:489-498`.
- **Rule it implies**: Resolve a migration-number collision at review by renumbering the later-specced feature; neither a conditional row nor a prose note satisfies the overlap rule.


### 2026-12-02 — symbol-data-stage — assumption
- **Mistake**: The C-16 sweep for scenarios that depended on the `vendor` default grepped for scenarios naming the key and found twelve. It missed `fix-config-keys-drift.feature` `@AC-7 @feature-295`, whose outcome relied on the default without naming it. It surfaced only at execute, because its realizing test needed a pin, and it needed a second operator-signed C-16 CHANGE at integration.
- **Evidence**: `docs/roadmap/features/368-symbol-data-stage/context.md@a47de0e9:541,735,747` (Step 9, OI-1, integration prep); `services/xstockstrat-marketdata/acceptance/fix-config-keys-drift.feature` `@AC-7`.
- **Rule it implies**: When a design changes a default, find the dependent durable scenarios by flipping the default and running the suite, mapping each failing test to its `@AC`. A grep for the key name finds only scenarios that already pin it.

### 2026-12-02 — symbol-data-stage — assumption
- **Mistake**: The spec text restated counts derivable from design invariants ("four indexes", "5 shards" for 2,000 symbols at 500 each). Both were wrong, and each became an execute-time deviation.
- **Evidence**: `docs/roadmap/features/368-symbol-data-stage/implementation-spec.md@a47de0e9:3030-3038`.
- **Rule it implies**: In step text, state the source invariant (the design's DDL, shard size 500) rather than a derived count; if a count is stated, compute it from the invariant.

### 2026-12-02 — strategy-eval-projection — assumption
- **Mistake**: A launch gate was defined on percentiles of histograms whose OTel default bucket boundaries did not fit the seconds-valued observations (0, 5, 10, …), so nearly every observation fell in one or two buckets and p50/p95 were interpolations. That was discovered only while recording the gate. The gate was then satisfied on paper, and production promotion bundled the bucket fix (380) with the feature (#1657), so the "re-measure before production" condition could never be met.
- **Evidence**: `docs/roadmap/features/369-strategy-eval-projection/context.md@a47de0e9:567-584` (O-1 record); `docs/roadmap/features/merge-order.md:134` (Resolved No); `docs/roadmap/features/380-fix-histogram-buckets-wrong/feature.md:25`.
- **Rule it implies**: Before a design names a histogram as a gate or decision metric, check its explicit bucket boundaries against the expected value range. A gate that depends on a fix must not ride in the same promotion as that fix.

### 2026-12-02 — strategy-eval-projection — assumption
- **Mistake**: The shadow feature's "agrees with the live loop" test fed live-loop inputs in test-convenient shapes (a dict `definition_json`). In production the live loop received a JSONB `str` and evaluated every strategy as empty (fixed by 382), so agreement tests passed while the live comparison baseline was broken.
- **Evidence**: `docs/roadmap/features/382-fix-live-loop-evaluates/context.md:14-16`; `services/xstockstrat-analysis/tests/test_evaluation_end_to_end.py` (agreement case).
- **Rule it implies**: A parity test against a legacy path feeds both paths through their real driver-shaped readers (`real_pg` rows), not hand-built dicts. Before trusting a shadow parity report, verify that the legacy side actually evaluates in the target environment.

### 2026-12-02 — fix-sso-review-hardening — assumption
- **Mistake**: A security property inherited from a removed component kept being cited as true. PLAT-4 still says "Nginx/edge strips these [x-user-id/x-access-scope] from external requests" although nginx was removed by feature 045. Meanwhile the UI middleware copied every inbound header (`Object.fromEntries(req.headers)`) to its own handlers, and its public early returns passed them through untouched. Only an independent post-merge security review noticed.
- **Evidence**: `git show a47de0e9:docs/reports/2026-11-28-sso-review-hardening-nits-defect.md` (lines 16-17, 50-51); fix commit `2d80213`; `docs/context-constitution.md:28` (PLAT-4 rationale).
- **Rule it implies**: When a component is removed, grep the constitution and pattern docs for guarantees attributed to it ("nginx strips", "edge enforces") and re-prove or reassign each one in the same PR.

### 2026-12-02 — fix-identity-role-enum — assumption
- **Mistake**: Identity's role-encoding bug lived on `main`, with production `SetUserRoles` wiping roles, and nobody noticed until a staging SSO cutover used a strict decoder (Python `Role.Name`). Every other consumer tolerated the bad value silently: the agent's `_project_user` dropped unknown numbers, `/config-ui` (protobuf-es) decoded `-1` without error, and identity's unit tests called the implementation with numbers. No consumer ever logged an unknown enum value.
- **Evidence**: `git show a47de0e9:docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.md` (§ Observed); `docs/roadmap/features/371-fix-identity-role-enum/context.md@a47de0e9` (2026-11-29 gate after round 3; Step 8 mutation with bytes from `bec844e`).
- **Rule it implies**: A consumer that drops or tolerates an unknown enum value on a security- or permission-bearing field logs it once per value, as the agent's Resolve now does. Complements fails.md:4285, which covers the codec-bypassing tests.

### 2026-12-02 — fix-set-auth-mode-untyped-param — assumption
- **Mistake**: A second shipped `IndeterminateDatatype`. A bind parameter used only as an argument to a polymorphic or `VARIADIC "any"` function (`json_build_object` building a `pg_notify` payload) has no type the server can infer, and psycopg 3 and asyncpg both bind server-side and reject it. `manage-users.py set-auth-mode`, the documented break-glass and only `oidc` recovery path, shipped green because every test mocked psycopg; feature 345's design counted those mocks as coverage of the CTE and notify, and did not apply the existing fix shape (fails.md:2353, feature 190). It surfaced only at the live staging cutover.
- **Evidence**: `git show a47de0e9:docs/reports/2026-11-29-set-auth-mode-untyped-param-defect.md`; `scripts/manage-users.py` (`'environment', %s::text`); `docs/roadmap/features/345-authelia-sso/design.md@a47de0e9:427`; `docs/roadmap/features/345-authelia-sso/context.md@a47de0e9:869-877,1213-1214`; `scripts/tests/test_manage_users_real_pg.py`.
- **Rule it implies**: Every bound parameter in new raw SQL that flows only into a polymorphic, `VARIADIC "any"`, `COALESCE` or conditional-branch position carries an explicit `::type`. New raw SQL, and any recovery or break-glass command above all, runs on real Postgres (the shared `local_pg`) before it ships; a mocked cursor proves parameter order, not types. Second recurrence: candidate Constitution rule.

### 2026-12-02 — fix-set-auth-mode-untyped-param — assumption
- **Mistake**: Impl-spec verification greps with expected counts were written without measuring them and were wrong three times: `%s::text` over-matched `%s::text[]`, a stale-pointer grep missed a backticked pointer and passed vacuously, and a Gherkin grep matched one row of three. Each needed a re-spec or review round.
- **Evidence**: `docs/roadmap/features/372-fix-set-auth-mode-untyped-param/context.md@a47de0e9:119,142,149`.
- **Rule it implies**: Measure every count-asserting verification grep in an impl-spec on the current tree and on a scratch copy with the change applied, and write the measured count next to it. Extends fails.md:2164.


### 2026-12-02 — fix-analysis-virtual-time — assumption
- **Mistake**: The 367 `VirtualTime` fixture took its start time from the real, fractional `loop.time()` and assumed whole-second advances stay exact. For some bases float addition drifts: twelve 5 s advances gave a 60 s window of `59.99999999999977`, which broke `data_stage_ensure`'s strict `mono - checked_at < 60` throttle. 368 shipped a test that passed 8/8 alone and failed up to 14/15 whole-file runs (two more tests shared the cause), and the flake blocked 369's full-suite verification. The 367 reuse rule's "mutation-check" step could not catch a nondeterminism that shows only when the whole file runs.
- **Evidence**: `services/xstockstrat-analysis/tests/conftest.py:927-929` (fix: `float(math.ceil(loop.time()))`); insights.md:4888-4890; `docs/roadmap/features/373-fix-analysis-virtual-time/context.md@a47de0e9:19-46`; `docs/roadmap/features/373-fix-analysis-virtual-time/implementation-spec.md@a47de0e9:45-47`.
- **Rule it implies**: A virtual or test clock starts on an exactly representable (integer) base, and timer-driven test files are run N times as a whole file, not one test alone, before they are called deterministic. Same root as the 2026-12-02 pipeline-job-graph entry (a fractional loop-time origin); that one covers asserting on the operation's own completion time, this one removes the drift at the fixture.

### 2026-12-02 — fix-analysis-virtual-time — assumption
- **Mistake**: The triage-written regression scenario used an example start value (`12345.678901`) that does not drift, so the scenario could never have gone RED; `98765.4321`, `5000.1` and `777.77` do not drift either, while `1234.5678` and `3.7` fail every run. Only measurement at spec time found this. The defect report also understated scope (one test, 4/15 runs) where measurement found three tests and 9/15.
- **Evidence**: `docs/roadmap/features/373-fix-analysis-virtual-time/implementation-spec.md@a47de0e9:38-47,63-69`; `docs/roadmap/features/373-fix-analysis-virtual-time/context.md@a47de0e9:19-34`; `git show a47de0e9:docs/reports/2026-11-30-analysis-virtual-time-float-start-flake-defect.md`.
- **Rule it implies**: A regression scenario's concrete example is shown to fail on the pre-fix tree before it is locked in; a value-dependent defect needs a measured example, not an illustrative one, and the report's blast radius is re-measured at spec time.

### 2026-12-02 — fix-sector-override-reset — assumption
- **Mistake**: Feature 217's durable `@AC-14` promised sector overrides on three live surfaces (readiness, opportunities, live loop), but nothing tested the live loop with overrides. The live loop reaches the evaluator through a different entry point (`evaluate`, `sector_by_bar=None`) from the servicer (`evaluate_conditions_traced`), so the reset shipped and was found only through 369's parity work. The defect report then made the reverse mistake: from one helper-chain probe it claimed every current-sector path was broken, and recon had to measure each caller separately.
- **Evidence**: `docs/roadmap/features/374-fix-sector-override-reset/recon.md@a47de0e9:56-57,104`; `git show a47de0e9:docs/reports/2026-11-30-analysis-sector-override-reset-to-default-defect.md` (lines 12-15); `docs/roadmap/features/374-fix-sector-override-reset/context.md@a47de0e9:30-37`.
- **Rule it implies**: When a scenario lists several surfaces that reach a shared helper through different entry points, cover each entry point with a test. A defect report's scope claim is a hypothesis until each caller is probed (extends C-15).

### 2026-12-02 — fix-indicator-series-sector — assumption
- **Mistake**: Feature 217 added a definition-level transform (per-sector param overrides) and wired it only into the surfaces its spec named. `GetIndicatorSeries`, another handler that builds a `StrategyDefinition` from the stored row and evaluates it for one symbol, was never enumerated, so the chart silently drew stored params for about 7 weeks. It was found by accident during 374's design (R-3), not by tests, review or the 217 durable suite, whose `@AC-14` named a closed surface list.
- **Evidence**: `git show a47de0e9:docs/reports/2026-11-30-analysis-indicator-series-ignores-sector-overrides-defect.md` (lines 40-41); `docs/roadmap/features/374-fix-sector-override-reset/context.md@a47de0e9:42`; `services/xstockstrat-analysis/acceptance/sector-classification-strategy-params.feature:57`; `services/xstockstrat-analysis/app/handlers/servicer.py` (`_sector_definition` callers).
- **Rule it implies**: When a feature adds a transform that must apply wherever a stored entity is evaluated, enumerate every call site of the row→entity loader (`_row_to_strategy_definition`), not the spec's named surfaces, and classify each as applied, exempt or N/A in design. Same family as fails.md:3389 (a predicate enforced in only some loaders) and the 374 entry above (named surfaces untested); with this recurrence, a candidate Constitution rule.

### 2026-12-02 — fix-indicator-series-sector — assumption
- **Mistake**: The shared `_Unavailable` RpcError fixture lacks `.details()`, which `_component_error_text` calls. Reusing it as the component-failure trigger would have failed the test for the wrong reason (an AttributeError inside error formatting) instead of exercising fault isolation; the spec caught it before execute.
- **Evidence**: `docs/roadmap/features/375-fix-indicator-series-sector/implementation-spec.md@a47de0e9:218-221`; `services/xstockstrat-analysis/tests/test_sector_params.py` (`_Unavailable`); `services/xstockstrat-analysis/app/handlers/servicer.py` (`_component_error_text`).
- **Rule it implies**: Before reusing an error fixture for a failure path, check which methods the error-handling code calls on it (`.code()`, `.details()`). Reinforces insights.md:4022; no new ID.

### 2026-12-02 — fix-marketdata-doc-drift — assumption
- **Mistake**: A durable doc (the marketdata CLAUDE.md config table) cited code by bare line number (`marketdata_service.go:1143`). It drifted as the file grew: the function was at 1638 when reported and at 2041 at fix time. The same report also showed that 2 of its 3 bundled items had been silently fixed by an unrelated commit (#1504) before triage, so triage spent effort re-verifying stale claims.
- **Evidence**: `git show a47de0e9:docs/reports/2026-10-19-marketdata-claude-md-drift-defect.md` (lines 16-18, 36-40); `docs/roadmap/features/376-fix-marketdata-doc-drift/implementation-spec.md@a47de0e9:108-110`; `services/xstockstrat-marketdata/acceptance/fix-marketdata-doc-drift.feature:27-32`.
- **Rule it implies**: Durable docs (CLAUDE.md, patterns, constitution) cite code as `path#Symbol`, never `path:NNN`. Distinct from insights.md:5016 and fails.md:1292/1300, which cover transient spec anchors; candidate PLAT norm.

### 2026-12-02 — fix-edgar-fundamentals-have — assumption
- **Mistake**: A regression fixture gave equal values to the inputs whose count the fix changes. AC-9's quarters were all 1e9, so Σ×4/n gave 0.5 both before (n=2) and after (n=4). The spec claimed RED from mental arithmetic, and the scenario promoted to the durable suite still cannot tell the fix apart; only a test companion with 3e9 quarters does. `@AC-7` has the same weakness (it asserts only that net income is absent) and gets its RED from a companion assertion.
- **Evidence**: `docs/roadmap/features/377-fix-edgar-fundamentals-have/implementation-spec.md@a47de0e9:53,759-762`; `services/xstockstrat-marketdata/internal/edgar/fallback_tags_test.go:165-169`; `services/xstockstrat-marketdata/acceptance/fix-edgar-fundamentals-have.feature:52,65-71`.
- **Rule it implies**: For a fix that changes a count, sum or average, give the inputs distinct values so the before and after outputs differ, and check the scenario text against that, not only the test. Extends insights.md:3469 (distinct values per asserted field); reinforces P-06/C-15.

### 2026-12-02 — fix-notify-streamalerts-and — header
- **Mistake**: The `StreamAlerts` owner predicate was `if (sub.userId && alert.targetUserId && alert.targetUserId !== sub.userId) return false`. The truthiness short-circuit treats an empty subscriber id as match-all, so a stream opened with an empty body `user_id` received every user's targeted alerts. The `!= caller` grep from fails.md:4351 does not find this form, and the existing empty-`userId` predicate fixtures stayed green only because their alerts were untargeted.
- **Evidence**: `git show a47de0e9:docs/reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md` (§ Evidence); `docs/roadmap/features/378-fix-notify-streamalerts-and/debate.md@a47de0e9:20` (D-2); `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts` (`matchesSubscriber`).
- **Rule it implies**: Audit owner predicates for `x && …` guards on the identity operand as well as `!=` comparisons; an empty identity must fail closed inside the predicate itself, pinned by a test with a targeted alert. Extends fails.md:4351 and fails.md:2781.

### 2026-12-02 — fix-notify-streamalerts-and — assumption
- **Mistake**: design.md's "Constitution Rules Touched" cited F-01, F-06 and F-07 with meanings that do not match `docs/sdd/constitution.md`. The design gate passed it; only the spec writer noticed (first recorded instance, low weight).
- **Evidence**: `docs/roadmap/features/378-fix-notify-streamalerts-and/design.md@a47de0e9:130-133`; `docs/roadmap/features/378-fix-notify-streamalerts-and/context.md@a47de0e9:76`.
- **Rule it implies**: Before design approval, check each cited Constitution ID's text against the constitution file, not from memory.

### 2026-12-02 — fix-trading-broker-accounts — scope-creep
- **Mistake**: The defect report framed an orphaned-data defect as data-only ("Expected: deactivate or re-own", with a candidate migration), although its own Observed list named a code-path harm, the sole-account cross-poll. That path (`pollFills` treating "not pooled" as "no account") is also reachable with no bad data, through runtime `DeregisterBrokerAccountSvc`, so deactivating the rows alone would have left it in place. Separately, feature 312 introduced the write gate that stranded the owner-less rows without cleaning them up or allocating the cleanup.
- **Evidence**: `git show a47de0e9:docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md` (lines 19-21, 28-29, 56-58); `docs/roadmap/features/379-fix-trading-broker-accounts/acceptance.feature:3`; `docs/roadmap/features/379-fix-trading-broker-accounts/recon.md@a47de0e9:77-80`.
- **Rule it implies**: When a report's symptoms include a behaviour, not just a stale row, triage asks "is this path reachable without the bad data?" and scopes a code guard as well as the cleanup. A write-gate feature that strands existing violating rows ships their cleanup or explicitly allocates it. Related to fails.md:3130.

### 2026-12-02 — fix-trading-broker-accounts — migration
- **Mistake**: The spec put `python3 scripts/check-migration-order.py origin/main-dev` in a Verification block that runs before the step's commit. The gate diffs `origin/main-dev...HEAD`, so it printed "ok — 0 new migration(s)" and proved nothing about 013; a probe `git commit-tree` in a detached worktree reported "1 new migration(s)".
- **Evidence**: `docs/roadmap/features/379-fix-trading-broker-accounts/implementation-spec.md@a47de0e9:587,765-768`.
- **Rule it implies**: A gate that diffs against HEAD runs after the commit or on a probe commit object, and the Verification asserts the new-file count is at least 1, never just "ok".

### 2026-12-02 — fix-trading-broker-accounts — assumption
- **Mistake**: A guard test meant to prove "the new code reads no config" set `cfgW = nil`. It panicked through an unrelated, pre-existing path on the same tick: an ALPACA pooled `GetOrder` → `alpacaCallContext` → `brokerTimeout()` reads `cfgW`, and `config.Watcher` embeds `watchCore` by value.
- **Evidence**: `docs/roadmap/features/379-fix-trading-broker-accounts/implementation-spec.md@a47de0e9:187,750-753`; `services/xstockstrat-trading/internal/service/trading.go:1907`.
- **Rule it implies**: A nil-dependency guard picks inputs where no other path in the tick touches that dependency (here an IBKR sole entry), or uses a counting fake. Trace the whole tick, not only the new function.

### 2026-12-02 — fix-histogram-buckets-wrong — assumption
- **Mistake**: Six seconds-unit histograms in five services (Python, Go and Node), added by separate features, were all created without explicit buckets on the assumption that the SDK default fits any unit. The OTel default ladder is ms-scale, so almost every observation fell in the first buckets and every p50/p95 was a one-bucket interpolation. No test asserted exported bounds, only counts and labels. One in-repo instrument (`analysis.pipeline.db.duration`) already passed explicit edges and was not copied. The signal that should have caught it earlier was mean (sum ÷ count) differing from p50 by multiples.
- **Evidence**: `git show a47de0e9:docs/reports/2026-11-30-histogram-buckets-wrong-for-seconds-unit-metrics-defect.md` (§ Evidence, § Observed); `docs/roadmap/features/380-fix-histogram-buckets-wrong/product-spec.md@a47de0e9:12-18`; `docs/roadmap/features/380-fix-histogram-buckets-wrong/recon.md@a47de0e9:62`.
- **Rule it implies**: A histogram whose unit is not ms passes explicit boundaries, enforced by the per-service guard test; candidate PLAT invariant. The launch-gate half of this incident (a gate read from these quantiles, bundled into the same promotion as the fix) is the 2026-12-02 strategy-eval-projection entry, not repeated here.

### 2026-12-02 — fix-histogram-buckets-wrong — assumption
- **Mistake**: The design's Phase 0 and both debate rounds ran inline in one fork (independent agents unavailable) and closed with "No open objection remains". The independent design-adversary run afterwards forced four substantive changes: sub-ms edges, edges for a cadence that is not a limit, a real-export-path proof in Go and Node, and a recurrence guard. The self-run rounds under-explored the ends of the range and the export paths they could not see working live. The same shape recurred in this batch: 374's inline round missed restart effects, layer-level tests and the hard merge order, and 375's missed the distinct-value fixtures; the independent adversary caught each.
- **Evidence**: `docs/roadmap/features/380-fix-histogram-buckets-wrong/debate.md@a47de0e9:41,62-80`; `docs/roadmap/features/380-fix-histogram-buckets-wrong/context.md@a47de0e9:29-40`.
- **Rule it implies**: When the debate runs inline, "no open objection" is not a pass; an independent adversary round before the approval gate is mandatory. Extends fails.md:1603, which covers only unverified `path:line` citations in a self-run debate.

### 2026-12-02 — fix-live-loop-evaluates — assumption
- **Mistake**: Every live-loop test fed `definition_json` as a decoded dict, while production's raw `fetch` returned asyncpg's default JSONB `str`, and `ParseDict(str, ignore_unknown_fields=True)` silently produced an empty definition. The live loop evaluated every strategy as empty for at least 90 days. insights.md:986 (2026-08-06) already said to assert decode against a literal serialized row and was not applied. The production signal was visible the whole time and nobody watched it: `analysis_live_loop_triggers_total` had no series at all, the loop counted about 687k/225k `pairs{ok}` a day against about 19k/9k indicator calls from all callers, and a 500-pair cycle took 1.3 s.
- **Evidence**: `git show a47de0e9:docs/reports/2026-11-30-analysis-live-loop-empty-strategy-definition-defect.md`; `docs/roadmap/features/382-fix-live-loop-evaluates/context.md@a47de0e9:7-21`; `services/xstockstrat-analysis/tests/test_live_loop_evaluates.py` (driver-shaped rows plus a `real_pg` read-path test).
- **Rule it implies**: A parser fed stored or external data fails closed on the wrong type (`_row_to_strategy_definition` now raises `ParseError` on a non-mapping), never `ignore_unknown_fields` on a non-mapping. A path that should produce side effects gets a ratio check across its counters (work counted vs downstream calls vs triggers); a counter with no series after launch is an alarm, not "quiet". The fixture half (driver-shaped rows, a `real_pg` test) is the 2026-12-02 strategy-eval-projection entry; this is its second recurrence after insights.md:986, so propose a binding Constitution C-rule.

### 2026-12-02 — fix-live-loop-evaluates — assumption
- **Mistake**: The alert throttle compared `time.monotonic()` with a `0.0` default to mean "never alerted". `monotonic()` counts from host boot, so within `engine.alert_throttle_seconds` (300 s) of any restart every first alert was dropped while its state was still recorded. It was latent because the alert path had never run (382's root bug) and surfaced only when CI runners turned the new alert tests red.
- **Evidence**: `docs/roadmap/features/382-fix-live-loop-evaluates/context.md@a47de0e9:167-173`; `services/xstockstrat-analysis/app/engine/live_loop.py:1010-1026`; `services/xstockstrat-analysis/tests/test_live_loop_evaluates.py` (`test_first_alert_is_not_throttled_near_host_boot`).
- **Rule it implies**: Represent "never happened" as absence (a dict miss or `None`), never a zero timestamp on a monotonic clock, and pin it with a test that sets `monotonic()` near zero.

### 2026-12-02 — fix-live-loop-evaluates — assumption
- **Mistake**: Un-gating a path that had been dead for 90 days was treated as a one-line fix rather than a first launch. Round 1 of the quick-mode design (inline, as in the 380 entry above) settled a wrong load model ("the overlap skip and cap bound load", although the lock can never see an overlap and the loop is serial), accepted intraday durable exits and left the apply half unbounded. Three independent adversary passes were needed (O-6..O-23).
- **Evidence**: `docs/roadmap/features/382-fix-live-loop-evaluates/debate.md@a47de0e9` (§ Rounds; D-5, O-6, O-11, O-19); `docs/roadmap/features/382-fix-live-loop-evaluates/context.md@a47de0e9:31-80`.
- **Rule it implies**: A fix that turns on a long-dead path gets a first-launch checklist: a load model derived from the code, every side-effecting call bounded, the durable state that newly firing transitions will write, and post-deploy load checks with thresholds and a rollback ladder. Recurrence of insights.md:3944 (audit everything downstream of a silently empty path as never run).

### 2026-12-02 — eval-parity-opportunities — design
- **Mistake**: The parity comparator was designed to compare the projection (evaluated at session close) with the legacy opportunity queue as stored next morning. Each adversary pass then found a new drift class between the two instants — stale users, rows the rotation carried, healed rows, rows recomputed after midnight, a `computed_at` column with a different meaning than assumed — and each needed a new bucket, a ruling and an amendment to 381's binding text. That took four passes before the model changed.
- **Evidence**: `docs/roadmap/features/385-eval-parity-opportunities/debate.md` D-16, D-25, D-26 (superseded) → D-28; O-14…O-54.
- **Rule it implies**: A parity comparator computes both sides at the same instant from the same inputs: in-process, read-only, and returning the inputs it used. It does not compare one side against the other's stored output at a later time. Any remaining input gap is guarded by drift buckets derived from those returned inputs.

### 2026-12-09 — indicators-warm-sandbox-pool — design
- **Mistake**: The first draft awaited a readiness future with a bare `await` / `asyncio.wait_for`. A cancelled request then cancelled the shared future, and a reader callback in the same loop iteration raised `InvalidStateError` mid-retire, or retired twice and leaked a limiter slot. A later draft released the slot of a retired child before it was reaped, which broke the live-children bound.
- **Evidence**: `docs/roadmap/features/386-indicators-warm-sandbox-pool/debate.md` R-9, D-20, D-22 (P-5..P-8).
- **Rule it implies**: Wait on a future that other callbacks also resolve with `asyncio.wait({fut}, timeout=…)` and resolve it with a guarded `if not fut.done(): set_result`, never `wait_for`. Release a slot that bounds live subprocesses only after that process's single reaper (`communicate()`) has returned, and name exactly one releaser per state transition.

### 2026-12-24 — ui-sveltekit-tenant-kit — assumption
- **Mistake**: The fix for a round-1 objection (redirect signed-out requests to the existing sign-in address) was written without reading how the design system's form helpers detect a signed-out save. They match one literal path, so the fix would have toasted "saved" for a save that never happened. The same round's "ported unchanged" claim missed that a helper read the raw `cookie` header, which a framework cookie API does not rewrite.
- **Evidence**: `docs/roadmap/features/391-ui-sveltekit-tenant-kit/debate.md` O-1, O-5, N-1.
- **Rule it implies**: When a design moves a path, a header or a cookie that a library also reads, grep the library for the literal before writing the resolution, and state which side reads it.

### 2026-12-24 — ui-sveltekit-tenant-kit — test
- **Mistake**: Browser specs for server-rendered pages typed, chose options and clicked sheet links as soon as the heading was visible. Before the page's scripts ran, hydration put a typed value back, dropped a chosen option, and a click on a sheet's link followed the link. Each branch passed alone; three specs failed only in the full run under load, and one had already been "fixed" locally by three different ad hoc waits.
- **Evidence**: `services/xstockstrat-ui/e2e/helpers/test.ts`; `services/xstockstrat-ui/src/routes/+layout.svelte` (`data-hydrated`); `docs/roadmap/features/391-ui-sveltekit-tenant-kit/context.md` (first full run: 793 passed, 5 failed; after the fixture: 809 passed).
- **Rule it implies**: For a server-rendered app, give the test fixture one wait for "the page's scripts run" after every navigation before the first spec is written, and mark that moment in the app; do not let each spec invent its own.

### 2026-12-24 — ui-sveltekit-tenant-kit — assumption
- **Mistake**: Three new files named an indexed local collection `values`. `scripts/check-config-wiring.mjs` reads any `values[` in the UI as a dynamic config read, so the merged tree failed the guard although every branch had passed it before those files existed together.
- **Evidence**: `scripts/check-config-wiring.mjs` (`INDEX_RE`); `services/xstockstrat-ui/src/lib/indexChart.ts`, `src/lib/components/insights/IndexChart.svelte`, `src/lib/components/config-ui/TemplateForm.svelte`.
- **Rule it implies**: In `xstockstrat-ui`, do not index a local named `values`; and run `node scripts/check-config-wiring.mjs --final` on the merged tree, not only per branch.

### 2026-12-24 — live-paper-any-environment — design
- **Mistake**: The design was debated for six rounds as a change to *who may trade what* (mode source, live switch, block). Only when a round asked "can the owner actually close a position, edit an order or register their real account afterwards?" did it surface that the existing paths the rollout note told the owner to use were broken for a first real use: no call halts an account, an Alpaca edit loses the broker order id, an account with outside history is halted on registration, a fractional taken-over position never matches, and a filled standalone stop can make the watchdog sell the rest of a holding. Each cost another round and an owner decision.
- **Evidence**: `docs/roadmap/features/390-live-paper-any-environment/debate.md` D-53..D-59, O-48..O-58 (rounds 6–9).
- **Rule it implies**: When a feature enables a first real use of dormant paths (a first live account, a first production tenant), walk every instruction of its operator note through the code as that user in round 1 of design — register, place, edit, cancel, protect, turn off, recover — and treat each existing defect met on the way as in scope to decide (fix, refuse, or file), before debating the new mechanism.

### 2026-12-24 — live-paper-any-environment — assumption
- **Mistake**: The check that no document still states a retired rule matched the phrases line by line, and passed while "derived from\nenvironment" (wrapped over two lines) was still in a document; the same line-based `grep -rn` is what the step's own verification used.
- **Evidence**: `scripts/tests/test_live_paper_docs_wording.py#test_no_durable_document_states_the_old_rule`; `docs/patterns/config-governance.md` (the feature 147 entry of the registered-keys log); `docs/roadmap/features/390-live-paper-any-environment/context.md` (Step 43).
- **Rule it implies**: A wording check over prose collapses whitespace before matching and compares the hits with an explicit allowlist by equality, so a wrapped phrase is found and an allowlisted one cannot multiply or go stale.

### 2026-12-25 — identity-go-port — assumption
- **Mistake**: A best-effort call was broken in production from the start and nobody noticed. The Node identity service left the `metadata` map out of its `AppendEvent` request, so the ts-proto encoder refused every audit event; the failure was swallowed by design, and the unit tests used a fake client that never encodes. Same root as feature 371 (role enums): a fake client bypasses the codec.
- **Evidence**: `docs/reports/2026-12-25-identity-audit-events-never-delivered-defect.md`; `docs/roadmap/features/394-identity-go-port/implementation-spec.md` DEV-7, DEV-10 (kept, not fixed, by the port); `services/xstockstrat-identity/acceptance/fix-identity-role-enum.feature`.
- **Rule it implies**: A best-effort outbound call needs one test through the real client and serializer to a real (in-process) server that asserts what arrived, and its failure counter needs a first-deploy check that it stays flat on success.

### 2026-12-25 — ingest-go-port — assumption
- **Mistake**: After 15 green steps with replayed transcripts, a mechanical comparison of every log text in the old source with the new one still found wrong lines (a DEBUG line printed the normalized symbol instead of the raw one; two telemetry-setup texts had changed). No test covered them, because the transcripts record RPCs, peer calls and rows, not logs.
- **Evidence**: `docs/roadmap/features/397-ingest-go-port/context.md` (Step 16); `services/xstockstrat-ingest/internal/signals/ingest.go#duplicate`.
- **Rule it implies**: When "unchanged" includes log lines, extract the texts from both sources with a script and compare them; do not rely on the behavioral suite.

### 2026-12-25 — config-go-port — assumption
- **Mistake**: While accounting for the old test cases of a language port, two cases were marked "not applicable" with the reason copied from the previous port ("the rule lists Node and Python services only"). The rule's Examples table names the service being ported, so a guaranteed startup log line was dropped, and golden transcripts could not show it because they record replies, not logs. The C-16 promotion found it after all steps were done.
- **Evidence**: `docs/roadmap/features/396-config-go-port/implementation-spec.md` (DEV-11); `docs/sdd/business-rules/platform.feature` (`@AC-1 @feature-329`).
- **Rule it implies**: A "not applicable" disposition that cites a business rule is checked against that rule's text and Examples rows for *this* service; and a port compares the full list of log messages, not only the wire.

### 2026-12-26 — fix-order-intent-outcomes — assumption
- **Mistake**: Order outcomes were written as binary protobuf into a JSONB column from feature 101 on, so every save failed with a WARN and no test noticed: the in-memory store accepted any bytes. The failed save also hid a second defect (a refused request sent again would have answered success).
- **Evidence**: `docs/reports/2026-12-26-trading-order-intent-outcome-never-saved-defect.md`; `services/xstockstrat-trading/internal/repository/order_intent_dbtest_test.go`.
- **Rule it implies**: A fake store must refuse what the database refuses, and every write path needs one real-database test. Before repairing a write that never worked, check what starts to read it.

### 2026-12-26 — fix-oauth-client-approval — assumption
- **Mistake**: The spec named homelab `staging` for a real-browser check of the built-in OAuth flow without reading that deployment's `identity` / `auth.mode`. It runs `oidc`, where those routes answer 404, so the step could not run and was waived.
- **Evidence**: `docs/roadmap/features/407-fix-oauth-client-approval/implementation-spec.md` Step 19, Deviation Log D-5.
- **Rule it implies**: Before a spec names a deployment for a manual verification, read the config that gates the feature there (here `auth.mode`) and cite the value.
