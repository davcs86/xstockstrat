# Implementation Spec: eval-parity-opportunities

**Status**: `in-progress`
**Created**: 2026-12-02
**Feature**: `docs/roadmap/features/385-eval-parity-opportunities/feature.md`
**Total Steps**: 23
**Feature Branch**: `feature/eval-parity-opportunities`

**Tree**: written at `feature/eval-parity-opportunities@7186304 ≡ origin/feature/eval-parity-opportunities`;
committed as `1820d674` (the delta `7186304..1820d674` touches only `docs/roadmap/features/385-*`)
(⊇ `origin/main-dev@02dfaa6a`). Since recon's tree (`56cfecf2`) only acceptance suites and
`services/xstockstrat-analysis/docs/pipeline-jobs.md` changed under `services/xstockstrat-analysis`,
`packages/proto` and `scripts`, so every recon/design `path:line` is still current; the lines this spec
relies on most were re-read in this tree. Paths below are under `services/xstockstrat-analysis/` unless
stated.

---

## Execution Summary

The schema lands first (one migration plus the `migration-rerun` tip bump), then the additive proto
field with its stubs and the two descriptor-parity guards it turns red (analysis in the same unit; the
agent's guard as its own step at the agent seam). Group 1 (data stage) follows bottom-up: the two
folding drains, then the universe job that writes the signal and binding snapshots. Group 2 then
builds, in dependency order, the pure-DB projection builder, the read-only legacy opportunity compute
(`observe_only` + `LegacyOpportunityPort`), the read-only `LegacyReadinessPort`, the two parity jobs,
and last the ensure enqueue and `app/main.py` wiring that make them run. Documentation and the gate
streak query close the feature.

**Consumer surface (C-14): Agent (mechanical)** — `list_opportunities` projects `session_date`
(empty string until 381 maps it; no new capability; user ruling 1 at impl-spec review, AC-68).
Otherwise this feature is internal evidence for 381's merge gate; 381 FR-7/FR-9 is the named follow-up that serves the builder on `/insights` and
`list_opportunities`. The only agent edit here (Steps 4–5) is the mechanical projection of the new
proto field that the agent's existing descriptor-parity guard forces; it adds no capability (the field
stays empty on the wire until 381 maps it).

### Scenario Coverage (C-15)

| Scenario | Step(s) | Scenario | Step(s) |
|---|---|---|---|
| AC-1 | 7, 9 | AC-36 | 17 |
| AC-2 | 9 | AC-37 | 17 |
| AC-3 | 9 | AC-38 | 11 |
| AC-4 | 9 | AC-39 | 19 |
| AC-5 | 9 | AC-40 | 15, 19 |
| AC-6 | 7, 9 | AC-41 | 19 |
| AC-7 | 7, 9 | AC-42 | 21 |
| AC-8 | 9 | AC-43 | 17, 19 |
| AC-9 | 9 | AC-44 | 17 |
| AC-10 | 9 | AC-45 | 9 |
| AC-11 | 9 | AC-47 | 11 |
| AC-12 | 11 | AC-48 | 17 |
| AC-13 | 22 | AC-49 | 17 |
| AC-14 | 11 | AC-50 | 17 |
| AC-15 | 11, 17 | AC-51 | 17 |
| AC-16 | 5, 11 | AC-52 | 17 |
| AC-17 | 21 | AC-53 | 15, 19 |
| AC-18 | 19 | AC-54 | 19 |
| AC-19 | 19 | AC-55 | 17 |
| AC-20 | 19 | AC-56 | 17 |
| AC-21 | 17 | AC-57 | 17 |
| AC-22 | 17 | AC-58 | 17 |
| AC-23 | 17 | AC-59 | 17 |
| AC-24 | 9 | AC-60 | 17 |
| AC-26 | 19 | AC-61 | 17 |
| AC-28 | 11 | AC-62 | 17 |
| AC-29 | 11 | AC-63 | 17 |
| AC-30 | 17 | AC-64 | 17 |
| AC-31 | 11 | AC-65 | 13 |
| AC-32 | 15, 19 | AC-66 | 17 |
| | | AC-67 | 13, 17 |
| | | AC-68 | 5 |

AC-25, AC-27, AC-33, AC-34, AC-35 and AC-46 are retired in `acceptance.feature` (D-28) and need no step.

## Step Dependencies

- Steps 2+3 land together: a `.proto` edit needs its `proto-gen` step plus the analysis
  descriptor-parity guard it turns red (`tests/test_analysis_servicer.py` `_MAPPED | _INTENTIONALLY_UNSET`,
  `step-constraints.md` §C "edits a `.proto`").
- Steps 4+5 follow Step 3 and are split from it **at the agent surface seam** (§C: a unit must not cross
  surfaces): after Step 3 the agent's `test_opportunity_projection_covers_every_proto_field` is red until
  Step 4 lands. No CI runs between per-step commits on the feature branch (CI runs on PRs to
  `main-dev`/`main`), so the integration PR is green.
- Steps 6, 7 stand alone (new functions, no existing caller changes).
- Steps 8+9 land together: Step 8 adds a required `cfg` keyword to `make_universe_handler`, makes
  `build_registry` register the data-stage kinds only with `cfg`, and changes `_read_owner`/`_read_universe`
  return shapes; the existing callers in `tests/test_data_stage_shard.py:71`,
  `tests/test_data_stage_universe.py:139,384`, `tests/test_pipeline_boot.py:72-81`,
  `tests/test_data_stage_e2e.py:104-106` and `tests/test_evaluation_end_to_end.py:158-167` fail without
  Step 9's edits (§C "changes a signature … every caller and test call-site edit").
- Step 8 requires Step 1 (the new tables and the `signals_truncated` column) and Step 6 (the drains).
- Steps 10/11 require Steps 1 and 8 (snapshot tables are read by the builder).
- Steps 12/13 stand alone (`observe_only` defaults to `False`; no caller changes).
- Steps 14/15 stand alone.
- Step 16 requires Steps 10 and 12; Step 18 requires Step 14; Steps 16 and 18 require Step 1 (report table).
- Steps 20+21 land together: Step 20 changes `_WINDOW_SQL`'s columns, the `window()` session dict and
  `_closing`'s signature; `tests/test_evaluation_ensure.py`'s `FakeEvaluationRuns.window()` (`:86-106`)
  must produce the new keys or every closing test fails (§C signature trigger).
- Step 20 requires Steps 16 and 18 (kinds and handlers) and Steps 12, 14 (ports wired in `app/main.py`).
- Steps 22+23 land together: Step 22's test reads the streak query from the doc block Step 23 writes
  (§C "adds a test that references a symbol a later step creates"); the test is written first so it is
  RED against the doc without the block.
- **Migration number** (`fails.md:4067`): `034` is the next free analysis number across every
  `origin/*` ref at spec time (`git ls-tree` over all 229 remote branches found no analysis `03[4-9]_*`).
  Re-derive it at execute time; later steps cite the migration by its description
  `eval_parity_opportunities`, and `scripts/migration-rerun.py`'s literal follows the number.
- **Merge order**: 381 takes its analysis migration after this one (381 S-4); 330
  `fix-live-enrich-ttl-seed` also touches `xstockstrat-analysis` (review warning 2). Any analysis deploy
  to staging restarts 381's 10-session window (381 § 2.4).
- **C-16 promotion (at integration, not a step; impl-spec review W4)**: the signed D-18 EXTENDs are 385
  AC-3/AC-4 (signal truncation, beside `@AC-3`/`@AC-44`) and AC-10/AC-11 (kept system set, extending
  `@AC-62`); `@AC-3`, `@AC-41` and `@AC-44` stay PRESERVE. 385 AC-1, AC-2, AC-5, AC-6 and AC-7 are
  **new** scenarios (no prior rule) promoted into `acceptance/symbol-data-stage.feature`.
- **C-11 exception lifetime**: the file-keyed lint allowance for
  `app/jobs/evaluation_legacy_opportunity.py` (Step 17) and both ports end with 381's FR-8 deletion list.
- **381 appendix**: already mirrored onto `origin/feature/pipeline-cutover` (381 design rev 27 header,
  "mirrors the user rulings taken at the precursor 385's design gate"); the design Open Risk is closed.

### Spec-time assumptions and gaps (surfaced, not guessed — P-03)

1. **Agent projection (Steps 4–5).** _(Resolved by user ruling 1: product-spec ticks Agent — mechanical `session_date` projection; AC-68.)_ The design records "consumer surface None" but did not account for
   `services/xstockstrat-agent/tests/test_opportunity_projection.py:60-64`, which fails on any new
   non-deprecated `Opportunity` field. The spec takes the minimum: project `session_date` as a plain
   string (like `thesis`) and document it in `docs/runbooks/mcp-tools.md`. It is empty until 381.
2. **`blend_unverified` counter location.** Design § 5c says the counter is incremented "only by the
   comparator in 385"; AC-15's text says it counts when `projection_opportunities` runs. The spec follows
   the design (the builder sets the internal flag; the opportunity job counts flagged rows), and Step 17
   asserts the count after the job runs. Resolved by user ruling 2: AC-15's last line is reworded to the
   comparator's count.
3. **Read session (D-31) in the builder.** The builder takes an explicit `session`; it implements D-31 as
   a guard (returns `[]` unless `evaluation_runs.done_at` is set for `session` and the user's
   `data_stage_users` row is `snapshotted`). Resolving "the newest such S" is 381's serve-time job.
4. **`signal_snapshot{outcome}` mapping.** One count per written `data_stage_users` row after the users
   commit: snapshotted ∧ ¬`signals_truncated` → `ok`; snapshotted ∧ `signals_truncated` → `truncated`;
   not snapshotted → `failed`. AC-24 (u3 left out on held adds no `truncated`) holds.
5. **Readiness aspect budget (user ruling 3; now in design § 5b).** The same invariant as the opportunity aspect: a pair (or redraw) starts only if `elapsed + PER_PAIR_S + 2·HANDLER_BLOCK_CAP_S
   ≤ ATTEMPT_DEADLINE_S − STOP_GRACE_S` (`elapsed ≤ 900 − 10 − 60 − 2·30 = 770 s`, with `started` taken at handler entry so the initial `job.db()` read is inside it); otherwise the row is
   written once with `truncated = true` (final for S, `counts = false`).
6. **Port module for readiness.** D-8 names `LegacyReadinessPort` but not its file; the spec puts it in
   `app/engine/legacy_readiness_port.py`, beside `app/engine/legacy_opportunity_port.py` (design § 5a).
7. **`drain_signal_snapshot` takes the slug** as a keyword (`fundsignal_slug`) — the design's signature
   omits it, but `fundsignal = bool_or(source == slug)` needs it (FR-1).
8. **Data-stage registration needs `cfg`.** Design O-12 passes `cfg` to `make_universe_handler`;
   `fundsignal_source_slug(cfg)` cannot run on `None` (`app/config/watcher.py:73-75`), so
   `build_registry` registers the four data-stage kinds only when `cfg` is also given (production always
   passes it, `app/main.py:258-265`).
9. **`buf breaking` baseline** is `origin/main-dev` (`fails.md:4110`, and CI's own form
   `.github/workflows/ci.yml:243`), not the feature branch named in the skill's static convention.

---

### Step 1 — migration: snapshot tables, `signals_truncated`, legacy parity report

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/migrations/034_eval_parity_opportunities.up.sql` — create (number re-derived at execute time)
- `services/xstockstrat-analysis/migrations/034_eval_parity_opportunities.down.sql` — create
- `scripts/migration-rerun.py` — modify

**Reviewers**: DBA — Migration NNN numbering (no gaps, no conflicts), up+down pair present, index correctness, run-order compliance with `scripts/db-migrate.sh`; `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Last migration: `ls services/xstockstrat-analysis/migrations | tail -2` → `033_strategy_eval_projection.{up,down}.sql`; no `origin/*` ref holds an analysis `03[4-9]_*` file (all-remote `git ls-tree` scan, this session).
- Header/style precedent: `migrations/033_strategy_eval_projection.up.sql:1-2` ("-- Migration: … -- Service: …, feature …. Plain tables, no foreign key."), `CREATE TABLE IF NOT EXISTS analysis.…`; down drops in reverse (`033_strategy_eval_projection.down.sql`).
- `data_stage_users` (`migrations/032_symbol_data_stage.up.sql:10-14`): `CHECK (snapshotted = (failed_source IS NULL))`, `failed_source` enum kept (design § 1, O-6).
- Report-table precedent: `analysis.evaluation_parity(session_date date PRIMARY KEY, report jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now())` (`033…up.sql:47-48`).
- `scripts/migration-rerun.py:1114` → `for schema, want in (("ingest", 18), ("analysis", 33), ("config", p.cfg_top)):`; `scripts/tests/test_migration_rerun.py` asserts no analysis tip literal (grep `33` → none).

**TDD**: `N/A (migration — non-code-bearing)`

**Covers**: —

**Instructions**:
1. Up file, header `-- Migration: 034_eval_parity_opportunities.up.sql` / `-- Service: xstockstrat-analysis, feature eval-parity-opportunities. Plain tables, no foreign key.`, then exactly (design § 1):
   - `CREATE TABLE IF NOT EXISTS analysis.data_stage_signals (session_date date NOT NULL, user_id text NOT NULL, symbol text NOT NULL, best_conviction double precision NOT NULL, best_direction text NOT NULL, best_headline text NOT NULL, fundsignal boolean NOT NULL, PRIMARY KEY (session_date, user_id, symbol));`
   - `CREATE TABLE IF NOT EXISTS analysis.data_stage_bindings (session_date date NOT NULL, user_id text NOT NULL, symbol text NOT NULL, strategy_id text NOT NULL, PRIMARY KEY (session_date, user_id, symbol, strategy_id));`
   - `ALTER TABLE analysis.data_stage_users ADD COLUMN IF NOT EXISTS signals_truncated boolean NOT NULL DEFAULT false;`
   - `CREATE TABLE IF NOT EXISTS analysis.evaluation_legacy_parity (session_date date NOT NULL, aspect text NOT NULL CHECK (aspect IN ('readiness','opportunity')), counts boolean NOT NULL, report jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY (session_date, aspect));`
   No extra index: every read is by the PK prefix `(session_date, user_id)` / `(session_date, aspect)`.
2. Down file: `DROP TABLE IF EXISTS analysis.evaluation_legacy_parity;`, `ALTER TABLE analysis.data_stage_users DROP COLUMN IF EXISTS signals_truncated;`, `DROP TABLE IF EXISTS analysis.data_stage_bindings;`, `DROP TABLE IF EXISTS analysis.data_stage_signals;` (reverse of up).
3. `scripts/migration-rerun.py:1114`: change `("analysis", 33)` to `("analysis", 34)` (the re-derived number).

**Verification**:
```bash
ls services/xstockstrat-analysis/migrations/034_eval_parity_opportunities.up.sql services/xstockstrat-analysis/migrations/034_eval_parity_opportunities.down.sql
# read both: each CREATE/ALTER ADD in .up has its DROP in .down, in reverse order
grep -n '("analysis", 34)' scripts/migration-rerun.py
python3 -m pytest scripts/tests/test_migration_rerun.py scripts/tests/test_check_migration_order.py -q
```
After the commit (the gate diffs `origin/main-dev...HEAD`; `fails.md` 2026-12-02 fix-trading-broker-accounts):
`python3 scripts/check-migration-order.py origin/main-dev` must report at least `1 new migration(s)`, never `0`.

---

### Step 2 — proto: `Opportunity.session_date` (field 26)

**Status**: `done`
**Service**: `packages/proto`
**Files**:
- `packages/proto/analysis/v1/analysis.proto` — modify

**Reviewers**: Proto Reviewer — Field number uniqueness per message, no breaking changes without deprecation comment, `buf lint` passes, `buf breaking` passes against dev trunk; `packages/proto` owner — Field number uniqueness, backward compatibility, naming conventions; `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `grep -n "^message Opportunity {" packages/proto/analysis/v1/analysis.proto` → `:603`; highest field in the message is `bool formula_unreadable = 25;` (awk over the message body, this session).
- Date-as-string precedent: `packages/proto/common/v1/common.proto:177` (`first_unservable_date`, `YYYY-MM-DD`; D-20).
- CI baseline form: `.github/workflows/ci.yml:243` → `AGAINST="../../.git#branch=origin/${{ github.base_ref }},subdir=packages/proto"`.

**Lands with**: Step 3

**TDD**: `N/A (proto — non-code-bearing)`

**Covers**: —

**Instructions**:
After `bool formula_unreadable = 25;` in `message Opportunity`, add:
```proto
  // feature 385 — the as-of session of the row's evaluation, "YYYY-MM-DD"; empty on legacy rows.
  string session_date = 26;
```
No other message changes (field 27 `blend_membership_unverified` is 381's, N8).

**Verification**:
```bash
cd packages/proto && buf lint && buf breaking --against "../../.git#branch=origin/main-dev,subdir=packages/proto"
```

---

### Step 3 — proto-gen: regenerate stubs and update the analysis descriptor guard

**Status**: `done`
**Service**: `packages/proto`, `xstockstrat-analysis`
**Files**:
- `packages/proto/gen/` — modify (generated Go, Python and TS stubs)
- `services/xstockstrat-analysis/tests/test_analysis_servicer.py` — modify

**Reviewers**: Proto Reviewer — Field number uniqueness per message, `buf lint`/`buf breaking`; `packages/proto` owner — backward compatibility, naming conventions; `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `tests/test_analysis_servicer.py:6440-6462`: `_MAPPED` set and `_INTENTIONALLY_UNSET: set[str] = {"live_price", "change_pct", "sparkline"}` with `test_mapper_covers_every_proto_field` asserting `self._MAPPED | self._INTENTIONALLY_UNSET == set(analysis_pb2.Opportunity.DESCRIPTOR.fields_by_name)` — turns red on field 26.
- `_row_to_opportunity` (the mapper) is unchanged in 385; 381 maps `session_date` to the wire (design § 4).
- Codegen: root `CLAUDE.md` § Generating Proto Stubs (`./scripts/buf-gen.sh`); host toolchain → `docs/runbooks/codegen-toolchain-host-setup.md`.

**Lands with**: Step 2

**TDD**: `N/A (proto-gen — generated code; the guard edit keeps an existing test green)`

**Covers**: —

**Instructions**:
1. Run `./scripts/buf-gen.sh` from the repo root and commit `packages/proto/gen/` changes.
2. In `tests/test_analysis_servicer.py`, add `"session_date"` to `_INTENTIONALLY_UNSET` with a one-line comment: `# feature 385 — set by 381's builder mapping, not by _row_to_opportunity.`

**Verification**:
```bash
./scripts/buf-gen.sh && git status --porcelain packages/proto/gen | grep -c analysis  # ≥ 1 changed analysis stub
cd services/xstockstrat-analysis && uv run pytest tests/test_analysis_servicer.py -k "covers_every_proto_field or guard_has_teeth" -q && ruff check . && ruff format --check .
```

---

### Step 4 — service: agent projects `Opportunity.session_date`

**Status**: `done`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/app/client.py` — modify
- `docs/runbooks/mcp-tools.md` — modify

**Reviewers**: `xstockstrat-agent` owner — MCP tool contract stability (name, parameters, return shape) and `docs/runbooks/mcp-tools.md` parity

**Codebase Evidence**:
- `services/xstockstrat-agent/app/client.py:892-919`: `_opportunity_to_dict` builds `d` with plain-string fields (`"thesis": o.thesis`, `"source": o.source`) and `"formula_unreadable": o.formula_unreadable`.
- Guard: `services/xstockstrat-agent/tests/test_opportunity_projection.py:60-64` asserts the emitted key set equals every non-deprecated `Opportunity` field — red after Step 3.
- Runbook block for the projection: `docs/runbooks/mcp-tools.md:1292-1308` ("Every opportunity also carries `fundamentals_unavailable` …", "Every opportunity also carries `formula_unreadable` (feature 289)").

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. In `_opportunity_to_dict`, after `"formula_unreadable": o.formula_unreadable,` add `# feature 385 — the row's as-of session (YYYY-MM-DD); empty until 381 serves projection rows.` and `"session_date": o.session_date,`.
2. In `docs/runbooks/mcp-tools.md`, after the `formula_unreadable` paragraph (`:1303-1308`), add: "Every opportunity also carries `session_date` (feature 385): the `YYYY-MM-DD` session the row was evaluated on. It is an empty string on rows served by the legacy queue."

**Verification**:
```bash
cd services/xstockstrat-agent && uv run pytest tests/test_opportunity_projection.py -q && ruff check . && ruff format --check .
```

---

### Step 5 — test: agent projection carries `session_date`

**Status**: `done`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/tests/test_opportunity_projection.py` — modify

**Reviewers**: `xstockstrat-agent` owner — MCP tool contract stability and `docs/runbooks/mcp-tools.md` parity

**Codebase Evidence**:
- `_full_opportunity` (`tests/test_opportunity_projection.py:19-49`) populates every field explicitly (`formula_unreadable=True,  # feature 289`).
- C-13: the value `"2026-12-15"` has one consumer (this file) — inline is compliant.

**TDD**: `red-green required`

**Covers**: `AC-16, AC-68`

**Instructions**:
1. In `_full_opportunity`, add `session_date="2026-12-15",  # feature 385`.
2. Add `test_session_date_is_projected_verbatim()` asserting `_opportunity_to_dict(_full_opportunity(analysis_pb2), analysis_pb2)["session_date"] == "2026-12-15"` (RED before Step 4: `KeyError`).

**Verification**:
```bash
cd services/xstockstrat-agent && uv run pytest --cov=app --cov-fail-under=40 -q && ruff check . && ruff format --check .
grep -n "conftest" tests/test_opportunity_projection.py   # none: single-consumer inline literal (C-13 verdict)
```

---

### Step 6 — service: folding drains `drain_signal_snapshot` and `drain_watchlist_bindings`

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/engine/universe_reads.py` — modify

**Reviewers**: `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `app/engine/universe_reads.py:10-11` (`DRAIN_PAGES = 50`, `DRAIN_PAGE_SIZE = 1000`), `:14-21` (`UniverseReadError(partial, reason)`), `:24-25` (`_call_kwargs`), `:28-51` (`drain_signals` paging loop, `raise UniverseReadError(out, "rpc")` / `"page_cap"`), `:54-79` (`drain_watchlist`: `bindings` minus `HasField("delisted")`, else flat `symbols`).
- Set drains stay — the live loop uses them (`app/engine/live_loop.py`, 9 references; R-1).
- Legacy fold to mirror (`app/handlers/servicer.py:6004-6008`): `if sig.conviction > c["_best_sig_conv"]` with initial `-1.0` (`:5828`), direction from the same signal; `ExternalSignal` fields `source=1`, `direction=3` (string), `conviction=4`, `headline=7` (`packages/proto/ingest/v1/ingest.proto`).
- Normalizer: `_normalize_symbol` imported at `universe_reads.py:8`.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Add `@dataclass(frozen=True) class Best: conviction: float; direction: str; headline: str; fundsignal: bool`.
2. Add `async def drain_signal_snapshot(ingest, meta, scope, *, fundsignal_slug, timeout=None) -> tuple[dict[str, Best], bool]` reusing `drain_signals`' request/paging loop verbatim. Per signal, `sym = _normalize_symbol(s.symbol)`; keep a running best that starts at conviction `-1.0` and is replaced only when `s.conviction > best` (strict `>`, drain order), taking `direction` and `headline` from that signal; fold `fundsignal |= (s.source == fundsignal_slug)` over **every** active signal of the symbol, separately from the best. Return `(folded, False)` on the last page; on the page cap return `(folded, True)`; on an RPC exception `raise UniverseReadError(folded, "rpc") from e` (`partial` is then the partial fold dict).
3. Add `async def drain_watchlist_bindings(portfolio, meta, *, timeout=None) -> tuple[set, set]` reusing `drain_watchlist`'s loop. In one pass build `symbols` and `bindings`: for a watchlist with `bindings`, each non-delisted binding adds `n = _normalize_symbol(b.symbol)` to `symbols` and `(n, b.strategy_id)` to `bindings`; otherwise each flat `wl.symbols` entry adds `n` to `symbols` and `(n, "")` to `bindings`. Normalize before the set insert so cross-watchlist and casing duplicates collapse; bindings ⊆ symbols by construction. Errors raise `UniverseReadError(symbols, reason)` as `drain_watchlist` does.
4. Do not change `drain_signals` or `drain_watchlist`.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_universe_reads.py -q && ruff check . && ruff format --check .
```

---

### Step 7 — test: folding drains

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_universe_reads.py` — modify

**Reviewers**: `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `tests/test_universe_reads.py` already drives `drain_signals`/`drain_watchlist` (18 references) with stub ingest/portfolio responses; reuse its stub helpers.
- `ingest_pb2.ExternalSignal` / `portfolio_pb2.WatchlistBinding(symbol, strategy_id, delisted)` (generated messages — not `SimpleNamespace`, `fails.md` 2026-11-17 `HasField` entry).

**TDD**: `red-green required`

**Covers**: `AC-1, AC-6, AC-7`

**Instructions**:
Add tests (RED: `ImportError`/`AttributeError` until Step 6):
- AC-1 fold: signals on `AAPL` in drain order `(0.4,"A")`, `(0.7,"B")`, `(0.7,"C")` with one of them `source="fundamentals"` → `Best(0.7, …, "B", fundsignal=True)`; a symbol whose fundamentals signal is not the best still gets `fundsignal=True`.
- Page cap → `(partial, True)`; RPC error → `UniverseReadError` whose `partial` is the fold so far.
- AC-6: watchlists `W1` binding `("aapl","sma-cross")`, `W2` bindings `("AAPL","sma-cross")`, `("TSLA","")` → bindings exactly `{("AAPL","sma-cross"), ("TSLA","")}`, symbols `{"AAPL","TSLA"}`; a delisted binding is excluded.
- AC-7: a watchlist with `symbols=["NVDA","AMD"]` and no bindings → `{("NVDA",""), ("AMD","")}`.
- `drain_signals`/`drain_watchlist` return values unchanged for the same inputs.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest --cov=app --cov-fail-under=40 -q && ruff check . && ruff format --check .
grep -n "def .*fixture\|from .conftest\|conftest" tests/test_universe_reads.py   # literals single-consumer (C-13)
```

---

### Step 8 — service: universe job writes signal and binding snapshots, soft truncation, kept system set

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/jobs/data_stage.py` — modify
- `services/xstockstrat-analysis/app/jobs/__init__.py` — modify
- `services/xstockstrat-analysis/app/telemetry.py` — modify

**Reviewers**: `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `app/jobs/data_stage.py:23` imports `drain_signals, drain_watchlist`; `:78-85` `_SESSION_TABLES`; `:130-145` `_read_owner` (held → `drain_watchlist` → `drain_signals(SIGNAL_SCOPE_OWN)`, raising `_OwnerReadError(source)`); `:154-192` `_read_universe` (system drain `:162-172` → `failed[SYSTEM_IDENTITY] = "system_signals"` on the last attempt; budget `TimeoutError` `:184-191` blanks `system`); `:206-234` `make_universe_handler(settings, *, portfolio, ingest, monotonic=…)`; `:252-304` `_snapshot` (universe chunks `:272-291`, users insert `:292-302` = commit point, `record_data_stage_snapshot_user` `:303-304`).
- `app/jobs/__init__.py:20-31`: `build_registry(settings, *, marketdata=None, portfolio=None, ingest=None, indicators=None, cfg=None)` registers the stage kinds `if marketdata is not None and portfolio is not None and ingest is not None` and calls `make_universe_handler(settings, portfolio=portfolio, ingest=ingest)`.
- `fundsignal_source_slug(cfg)` → `str_nonempty(cfg, "fundsignal.source_slug", "fundamentals")` (`app/engine/fundsignal_loop.py:44-46`); `str_nonempty` calls `cfg.get_str` (`app/config/watcher.py:73-75`).
- Telemetry precedent: `_DATA_STAGE_SNAPSHOT_USERS = Counter("analysis.data_stage.snapshot_users", …)` (`app/telemetry.py:499-501`), `record_data_stage_snapshot_user(outcome)` → `.add(1, {KEY_OUTCOME: outcome})` (`:690-692`).
- Header propagation: the drains reuse `_read_owner`'s `meta = [*owner_metadata(owner), trace]` (`data_stage.py:132`) and the system read's `[*SYSTEM_READ_META, trace]` (`:165`) — no new call path.
- `snapshotted` readers (`fails.md:1540-1548`): `UNIVERSE_SQL` (`app/jobs/evaluation.py:37-48`) and 369 parity `in_snapshot` (`app/jobs/evaluation_parity.py:64-66`) — unchanged code; a truncated user now counts as snapshotted (design § 2).

**Lands with**: Step 9

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Imports: add `drain_signal_snapshot, drain_watchlist_bindings` and `from app.engine.fundsignal_loop import fundsignal_source_slug`.
2. `_SESSION_TABLES`: add `"data_stage_signals"` and `"data_stage_bindings"` (before `"data_stage_universe"`).
3. `_read_owner(portfolio, ingest, owner, trace, *, slug, last)` returns `(held, watch_symbols, bindings, own_fold, truncated)`:
   held as today; watchlist via `drain_watchlist_bindings` (failure → `_OwnerReadError("watchlist")` as today); signals via `drain_signal_snapshot(ingest, meta, SIGNAL_SCOPE_OWN, fundsignal_slug=slug, timeout=READ_PAGE_TIMEOUT_S)` — a page cap returns `truncated=True` on any attempt; a `UniverseReadError` (RPC) raises `_OwnerReadError("signals")` when `not last`, and on the last attempt keeps `e.partial` with `truncated=True`.
4. `_read_universe(portfolio, ingest, owners, *, last, slug)` returns `(snapshot, failed, system_fold, bindings, folds, truncated)`, where `snapshot[owner]` is `{symbol: held}` over `held ∪ watch_symbols ∪ keys(own_fold)` (unchanged set), `bindings[owner]`, `folds[owner]` (own fold) and `truncated[user]` (including `SYSTEM_IDENTITY`). System drain: page cap → keep the fold, `truncated[SYSTEM_IDENTITY]=True`; RPC error → re-raise when `not last`, else keep `e.partial`, truncated. Set a local `system_complete = True` immediately after the system drain returns (full or truncated). On budget `TimeoutError` with `last`: unread owners → `"budget"` as today; `SYSTEM_IDENTITY` is marked `"budget"` and `system_fold = {}` **only if not `system_complete`** (FR-5). Never write `failed_source = 'system_signals'` or `'signals'` any more (O-6).
5. `make_universe_handler(settings, *, portfolio, ingest, cfg, monotonic=time.monotonic)`; in `_snapshot` read `slug = fundsignal_source_slug(cfg)` once per job (O-12).
6. `_snapshot` writes, in order, each block-chunked delete-then-insert exactly like the universe loop (`:272-291`, `SNAPSHOT_BLOCK_ROWS`, delete only in chunk 0, `unnest` insert):
   a) `data_stage_universe` (unchanged rows);
   b) `data_stage_signals` rows `(user, symbol, best.conviction, best.direction, best.headline, best.fundsignal)` for every snapshotted owner's fold plus `SYSTEM_IDENTITY` rows from `system_fold` (once, not per user);
   c) `data_stage_bindings` rows `(user, symbol, strategy_id)` for every snapshotted owner;
   d) last, the `data_stage_users` insert with the extra `signals_truncated` column (`$6::boolean[]`; `false` for failed users).
   `marked` (`:217-224`) is unchanged, so a crash before (d) leaves the session unmarked and the retry rewrites a)–c) (AC-8; `@AC-41` PRESERVE).
7. After the users insert, keep `record_data_stage_snapshot_user` and add `telemetry.record_data_stage_signal_snapshot(outcome)` per written users row: snapshotted ∧ ¬truncated → `"ok"`, snapshotted ∧ truncated → `"truncated"`, not snapshotted → `"failed"`.
8. `app/telemetry.py`: add `_DATA_STAGE_SIGNAL_SNAPSHOT = Counter("analysis.data_stage.signal_snapshot", description="Data-stage signal snapshots per signal source")` beside `:499-501` and `def record_data_stage_signal_snapshot(outcome: str) -> None: """outcome: ok | truncated | failed."""` using `KEY_OUTCOME`.
9. `app/jobs/__init__.py`: register the four data-stage kinds only when `marketdata`, `portfolio`, `ingest` **and** `cfg` are given; pass `cfg=cfg` to `make_universe_handler`.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_data_stage_universe.py tests/test_data_stage_shard.py tests/test_pipeline_boot.py tests/test_data_stage_e2e.py tests/test_evaluation_end_to_end.py tests/test_telemetry_allowlist.py -q && ruff check . && ruff format --check .
grep -n "owner_metadata\|SYSTEM_READ_META" app/jobs/data_stage.py   # drains reuse the propagating meta
```

---

### Step 9 — test: universe snapshot, soft truncation, kept system set, signal_snapshot counter

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_data_stage_universe.py` — modify
- `services/xstockstrat-analysis/tests/test_data_stage_shard.py` — modify
- `services/xstockstrat-analysis/tests/test_pipeline_boot.py` — modify
- `services/xstockstrat-analysis/tests/test_data_stage_e2e.py` — modify
- `services/xstockstrat-analysis/tests/test_evaluation_end_to_end.py` — modify
- `services/xstockstrat-analysis/tests/test_telemetry_allowlist.py` — modify

**Reviewers**: `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `tests/test_data_stage_universe.py:1-80`: `pytestmark = pytest.mark.real_pg`, `_Routed` stub routing by `x-user-id`, `_positions`, `_watchlists`, `make_universe_handler(settings or _settings(), portfolio=portfolio, ingest=ingest)` at `:139` and `:384`; `metric_sum` from `tests/test_live_loop_telemetry.py`; `StageJob`, `snapshot_watcher`, `aio_rpc_error` from `tests/conftest.py` (`:61, :150, :508`).
- Other call sites: `tests/test_data_stage_shard.py:71` `make_universe_handler(settings, portfolio=RecordingStub(), ingest=RecordingStub())`; `tests/test_pipeline_boot.py:69-81` (`_STAGE_KINDS`, three stubs); `tests/test_data_stage_e2e.py:104-106` `build_registry(self.settings, marketdata=…, portfolio=…, ingest=…)` (the class holds `self.watcher`); `tests/test_evaluation_end_to_end.py:158-167` (`for missing in ("indicators", "cfg")` then asserts `{UNIVERSE_KIND, FINALITY_KIND} <= set(partial.kinds())`).
- Allowlist: `tests/test_telemetry_allowlist.py:33-60` `MIN_INSTRUMENTS`, `_drive()` `:63-98`.

**Lands with**: Step 8

**TDD**: `red-green required`

**Covers**: `AC-1, AC-2, AC-3, AC-4, AC-5, AC-6, AC-7, AC-8, AC-9, AC-10, AC-11, AC-24, AC-45`

**Instructions**:
1. Call-site edits: pass `cfg=snapshot_watcher()` at `test_data_stage_universe.py:139,384` and `test_data_stage_shard.py:71`; add `"cfg": snapshot_watcher()` to the stubs dict in `test_pipeline_boot.py:73` (the `for missing in stubs` loop then also proves cfg is required); pass `cfg=self.watcher` at `test_data_stage_e2e.py:104`; in `test_evaluation_end_to_end.py:165-167` assert `UNIVERSE_KIND not in partial.kinds()` when `missing == "cfg"` and keep the existing assertion for `"indicators"`.
2. New real-PG tests in `test_data_stage_universe.py` (session `2026-12-16`, scenario names in the test docstring):
   - AC-1/AC-2: per-user row `(2026-12-16,"u1","AAPL")` `best_conviction 0.7`, `best_headline "B"`, `fundsignal true`; exactly one `MSFT` row under `SYSTEM_IDENTITY` with users `u1`,`u2`.
   - AC-3: a signals page cap on attempt 1 → `snapshotted true`, `signals_truncated true`, rows for the two pages' symbols, `signal_snapshot{outcome="truncated"}` = 1.
   - AC-4: UNAVAILABLE on every attempt, `max_attempts` 5 → attempts 1–4 raise (no users row), attempt 5 writes `snapshotted true`, `signals_truncated true`.
   - AC-5: held fails on the last attempt → `snapshotted false`, `failed_source "held"`.
   - AC-6/AC-7/AC-45: bindings rows as in the scenarios; every bindings symbol has a `data_stage_universe` row for (S, u1).
   - AC-8: an `after_block` hook (`StageJob.after_block`, `conftest.py:533`) raises before the users block → no users row; the retry deletes and re-inserts signals/bindings, then writes users.
   - AC-9: rows older than retention are pruned with that session's universe rows (`_retention_plan` covers both tables).
   - AC-10: system drain completes with 0 signals, then the budget expires → `SYSTEM_IDENTITY` row `snapshotted true`; unreached users `failed_source "budget"`.
   - AC-11: budget expires while the system drain is paging → `SYSTEM_IDENTITY` `snapshotted false`, `failed_source "budget"`.
   - AC-24: u1 ok, u2 truncated, u3 failed on held → counts `ok` 1, `truncated` 1 (u3 adds none), and the data points carry only `KEY_OUTCOME`.
3. `test_telemetry_allowlist.py`: add `"analysis.data_stage.signal_snapshot"` to `MIN_INSTRUMENTS` and `telemetry.record_data_stage_signal_snapshot("ok")` to `_drive()`.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest --cov=app --cov-fail-under=40 -q && ruff check . && ruff format --check .
grep -n "from tests.conftest import" tests/test_data_stage_universe.py   # fixtures from the canonical home (C-13)
```

---

### Step 10 — service: projection opportunity builder

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/engine/projection_opportunities.py` — create

**Reviewers**: `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- **Not found** — no builder exists; created from scratch (design § 3, 381 § 4.2 rules 1–7, rev 27).
- `live_coverage(definition, symbol, *, held, in_snapshot, in_watchlist, blend_id)` (`app/jobs/evaluation_parity.py:130-149`): blend → `"not_covered"` (`:132-133`); deny checks at `:135-144`. Unchanged (381 § 3).
- `_action_for(direction, held)` (`app/handlers/servicer.py:7049-7062`) returns `None` for sell ∧ ¬held and for hold/watchlist; legacy exit-fires = exit readiness `total > 0 and passing == total` (`servicer.py:6265-6269`); readiness rule `"exit" if c["is_held"] else "entry"` (`:6231-6232`); muted rides the `"denied"` marker (`:6021-6028`).
- `_opportunity_key(user_id, symbol, strategy_id)` (`servicer.py:7262`); `blend_strategy_id(cfg)` (`servicer.py:384-386`); `_row_to_strategy_definition` (`servicer.py:7965`); `_to_dict` (`app/repositories/strategies.py`).
- Schema: `strategy_eval_results` (`migrations/033…up.sql:16-35`: `failure`, `defer_reason`, `decision`, `in_position`, `entry_denied ∈ {deny_list, fundamentals_unavailable}`, `first_bar_time`, `bar_epoch`, `def_fingerprint`, `entry_readiness`, `exit_readiness`, `computed_at`); canonical-row order `DISTINCT ON (user_id, strategy_id, symbol) … ORDER BY …, computed_at, fingerprint` (`evaluation_parity.py:52-57`); `evaluation_runs.done_at` (`033…up.sql:7`); `data_stage_users`, `data_stage_universe.held` (`032…up.sql:10-18`); Step 1's snapshot tables.
- Handler contract: called as `projection_opportunities(..., conn=conn)` inside `job.db()` — `passes_conn` check (`tests/test_job_handler_contract.py:106-109`).
- ANALYSIS-14: zero RPC calls — the module imports no stub and takes no stub argument.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `@dataclass(frozen=True) class ProjectionRow` with: `user_id, strategy_id, symbol, session_date: str` (the row's `bar_date.isoformat()`), `action: int`, `conviction: float`, `passing_conditions: int`, `total_conditions: int`, `readiness: dict`, `muted: bool`, `provenance: tuple[str, ...]`, `signal_confidence: float | None`, `best_direction: str`, `thesis: str`, `blend_unverified: bool`, `held: bool`, `failure: str | None`, `defer_reason: str | None`, `def_fingerprint: str`, `first_bar_time`, `bar_epoch`, `from_fallback: bool`; property `key = _opportunity_key(user_id, symbol, strategy_id)`.
2. `def live_coverage_pre_deny(definition, symbol, *, held, in_snapshot, in_watchlist, blend_id) -> str`: copy the definition, `ClearField("denied_symbols")`, return `live_coverage(copy, symbol, …)` (D-27). **Import `live_coverage` lazily inside the function** (`from app.jobs.evaluation_parity import live_coverage`; precedent `live_loop.py:315`): a module-level import creates an `app.engine` ↔ `app.jobs` cycle once `app/jobs/__init__.py` imports `evaluation_legacy_opportunity` (impl-spec review W1).
3. `async def projection_opportunities(user_id, session, *, conn, blend_id, blend_enabled, retention_days) -> list[ProjectionRow]`, using only `conn` (no RPC, no write):
   a) **Read-session guard (D-31)**: return `[]` unless `evaluation_runs.done_at` is set for `session` and the user's `data_stage_users` row for `session` is `snapshotted`.
   b) **Rows (fallback predicate, 381 § 4.2)** for the user's currently `active` strategies: the canonical S row (`bar_date = session`) is served when it exists and `failure` is NULL, `evaluation_failed`, `data_unavailable` or `formula_unreadable`; only when the S row is absent or `failure = 'deferred'`, serve the newest row with `failure IS NULL AND bar_date <= session AND bar_date >= session − max(30, retention_days)` ordered `bar_date DESC, (def_fingerprint = current fingerprint) DESC, computed_at, def_fingerprint` (exactly one per pair; `from_fallback = True`); otherwise the deferred S row.
   c) **Snapshot inputs for (session, user)**: `held` set from `data_stage_universe` (user rows, `held`); bindings set from `data_stage_bindings`; user and `SYSTEM_IDENTITY` rows of `data_stage_signals`; the system users row (`snapshotted`, `signals_truncated`, or absent) → `fail_open = truncated ∨ ¬snapshotted ∨ absent` (N5).
   d) **Rule 1 pair filter**: keep a row iff `bound ∨ covered`; `bound = (symbol, strategy_id) ∈ bindings`; non-blend `covered = live_enabled ∧ live_coverage_pre_deny(definition, symbol, held=held, in_snapshot=symbol ∈ user-or-system universe, in_watchlist=symbol ∈ bound symbols, blend_id=blend_id) == "covered" ∧ (held ∨ a signal row exists for the symbol)`; blend `covered = live_enabled ∧ blend_enabled ∧ (system row fundsignal ∨ fail_open)`, no `¬denied` conjunct.
   e) **Rule 2**: never emit `strategy_id = ""`.
   f) **Rule 3**: `entry_denied = 'deny_list'` → `muted = True`, provenance `denied`; muted ∧ ¬held → readiness `{passing 0, total 0}` placeholder and conviction 0.0 (D-22(b)); held ∧ denied keeps its exit trace.
   g) **Rule 4**: signal fields = max conviction over the user row ∪ system row, user row wins a tie (D-15); `thesis = best_headline`; `fundsignal` from the system row only.
   h) **Rule 5 (blend read filter)**: keep a blend row only if the system row marks the symbol `fundsignal` and `entry_denied` is not `fundamentals_unavailable`; if `fail_open` and the symbol has no system row, keep it with `blend_unverified = True` (never dropped).
   i) **Rule 6**: `REDUCE` if held ∧ exit fires (exit readiness `total > 0 ∧ passing == total`); else `_action_for(direction, held)` when a signal exists and it is not `None`; else `ADD` if held; else `ENTER`.
   j) **Rule 7**: readiness/conviction from `exit_readiness` when snapshot-held, else `entry_readiness` (keys on snapshot `held`, not `in_position`); `signal_confidence` = best conviction (None without a signal); provenance `position` when held, `denied` when muted; `session_date` from the served row's `bar_date`. No live-quote overlay and no `opportunity_actions` filter (381 applies them at serve time).
   Sort the result by `(strategy_id, symbol)` for deterministic output. Add the module docstring "Feature 385 — pure-DB projection opportunity builder (381 § 4.2); not wired to any RPC."

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_projection_opportunities.py -q && ruff check . && ruff format --check .
! grep -n "Stub\|grpc\|_ingest\|_portfolio" app/engine/projection_opportunities.py   # ANALYSIS-14: fails on any match
uv run python -I -c "import app.engine.projection_opportunities, app.jobs"   # W1: fresh-interpreter import, no cycle
```

---

### Step 11 — test: projection builder rules

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_projection_opportunities.py` — create

**Reviewers**: `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Fixtures in `tests/conftest.py`: `evaluation_pg` (`:549`), `seed_session` (`:596`), `seed_strategy` (`:680`), `seed_result(pool, user_id, strategy_id, symbol, bar_date, **fields)` (`:709`), `eval_strategy_row` (`:860`); real-PG style as `tests/test_evaluation_parity.py:20-31` (`pytestmark = pytest.mark.real_pg`).
- Descriptor test precedent: `insights.md:5066` (descriptor-only pytest in a consuming service).

**TDD**: `red-green required`

**Covers**: `AC-12, AC-14, AC-15, AC-16, AC-28, AC-29, AC-31, AC-38, AC-47`

**Instructions**:
Real-PG tests calling `projection_opportunities(user, S, conn=conn, blend_id=…, blend_enabled=…, retention_days=7)` on an `evaluation_pg` connection, seeding snapshot rows with plain `INSERT`s:
- AC-12: bound `("sma-cross","AAPL")` kept with `session_date "2026-12-16"`; unbound/unheld/unsignalled `IBM` dropped; pass `RecordingStub()` nowhere — assert the module source contains no stub use (no RPC possible).
- AC-14: held `AAPL` with firing exit → `REDUCE`, provenance contains `position`; unheld `TSLA` with a `buy` signal → `ENTER`.
- AC-15: `SYSTEM_IDENTITY` users row `signals_truncated true`, blend row on `XOM` with no system signal row → kept, `blend_unverified True`.
- AC-16: a row for session `2026-12-15` carries `session_date "2026-12-15"`; `analysis_pb2.Opportunity.DESCRIPTOR.fields_by_name["session_date"]` has number 26 and type string.
- AC-28: unheld bound `NFLX` with a `sell` signal → `ENTER`.
- AC-29: denied unheld `TSLA`, `entry_denied "deny_list"` with a full trace → muted, provenance `denied`, passing 0 of total 0.
- AC-31: live blend, `blend_enabled=True`, system row `XOM fundsignal true` → row; `blend_enabled=False` → no row.
- AC-38: allowlist `["AAPL","TSLA"]`, denies `TSLA`, unheld → muted 0/0 row; `live_coverage(...)` for `TSLA` is still `"not_covered"`.
- AC-47: snapshot-held `AAPL`, `in_position false`, entry 3/4, exit 1/2 → readiness 1 of 2, conviction from exit.
- Fallback: S row `deferred` with a good row 3 days earlier → served with `from_fallback True` and the older `session_date`; a row dated after S is never served; read-session guard returns `[]` for a not-snapshotted user.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest --cov=app --cov-fail-under=40 -q && ruff check . && ruff format --check .
grep -n "from tests.conftest import" tests/test_projection_opportunities.py   # C-13 canonical home
```

---

### Step 12 — service: read-only legacy opportunity compute (`observe_only`) and `LegacyOpportunityPort`

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/handlers/servicer.py` — modify
- `services/xstockstrat-analysis/app/engine/legacy_opportunity_port.py` — create

**Reviewers**: `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `_compute_opportunities(self, user_id, propagation_meta) -> tuple[list[dict], str | None]` (`servicer.py:5701-5703`); drains gathered at `:5718-5723`; bindings normalized `:5745-5747`; `live_by_symbol`/`created_at_by_strategy` `:5764-5800`; `_capped_live` `:5805-5809`; live-only pool/chunk and `self._log_live_only_shortfall(...)` `:5885-5904`; evaluator `StrategyEvaluator(..., component_sem=self._component_series_sem)` and `range_msg = _recent_range(_READINESS_LOOKBACK_DAYS)` `:6046-6050`; `session_end_seconds = 0` `:6071`; fallback to now `:6389-6392`; `return rows, new_cursor` `:6423`.
- Callers that must stay byte-identical (AC-65): kick `:5248` and refresh `:6509` (`rows, cursor = await self._compute_opportunities(...)`), then `_replace_and_stamp_compute_state(..., cursor=cursor)` (`:5212-5236`).
- Degradation branches to flag: `_drain_watchlist_bindings` `except grpc.RpcError … return out` (`:6464-6466`); `_drain_active_signals` `except grpc.RpcError … return out` (`:6852-6854`).
- `_READINESS_LOOKBACK_DAYS = 400` (`servicer.py:341`); `_recent_range` (`:7007-7015`).
- Header propagation: the port builds `[*owner_metadata(user_id), ("x-trace-id", trace)]` exactly as `app/jobs/evaluation_parity.py:262` does; `owner_metadata` (`app/identity.py:11-16`).

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. In `app/engine/legacy_opportunity_port.py`, define `@dataclass(frozen=True) class Observation` (impl-spec review W5); `servicer.py` imports it from there. Fields: with `signal_symbols: frozenset`, `best_signal: dict` (symbol → `(conviction, direction)`), `held: frozenset`, `bindings: frozenset` (normalized `(symbol, strategy_id)`), `live_by_symbol_capped: dict` (symbol → tuple of strategy ids from `_capped_live(sym)`), `pool: tuple`, `chunk: tuple`, `range_start: int`, `session_end_seconds: int`, `drain_degraded: bool`.
2. `_drain_active_signals(self, propagation_meta, *, degraded=None)` and `_drain_watchlist_bindings(self, propagation_meta, *, degraded=None)`: in the `except grpc.RpcError` branch, `if degraded is not None: degraded.append("<signals|bindings>")` before the unchanged WARN and `return out`.
3. `_compute_opportunities(self, user_id, propagation_meta, *, observe_only=False)`: with `observe_only` pass a local `degraded: list` to both drains; skip `self._log_live_only_shortfall(...)`; build the evaluator with `component_sem=None` instead of `self._component_series_sem`; return `(rows, Observation(...))` built from the compute's own locals (normalized bindings, `held_norm`, `signals_by_symbol` and its raw-conviction best, `{s: tuple(_capped_live(s)) for s in live_by_symbol}`, `pool`, `chunk`, `range_msg.start.seconds`, `session_end_seconds` before the now-fallback, `bool(degraded)`) instead of `(rows, new_cursor)`. With `observe_only=False` the code path, return value and logs are unchanged.
4. Create `app/engine/legacy_opportunity_port.py`: `class LegacyOpportunityPort` taking the servicer; `async def compute_legacy(self, user_id, trace) -> tuple[list[dict], Observation]` calling `self._svc._compute_opportunities(user_id, [*owner_metadata(user_id), ("x-trace-id", trace)], observe_only=True)`. Module docstring states the C-11 exception (read-only; ends with 381).

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_legacy_opportunity_compute.py tests/test_opportunity_rotation.py tests/test_opportunity_refresh.py -q && ruff check . && ruff format --check .
grep -n "owner_metadata" app/engine/legacy_opportunity_port.py   # header trio reuse
```

---

### Step 13 — test: `observe_only` compute and port

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_legacy_opportunity_compute.py` — create

**Reviewers**: `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Harness: `tests/test_opportunity_rotation.py:1-40` drives the real `_compute_opportunities` via `_materialized_svc`, `_sig`, `_wl`, `_strat_row`, `_StampedComputeState` from `tests/test_analysis_servicer.py` (`_materialized_svc` `:4796-4821` mocks `QuerySignals` etc.).
- Shortfall INFO text: `"opportunity live-only rotation shortfall: user=%s …"` (`servicer.py:5202-5210`).

**TDD**: `red-green required`

**Covers**: `AC-65, AC-67`

**Instructions**:
- AC-65: a live-only pool larger than one chunk and stored cursor `MSFT` → the kick path still returns `(rows, cursor)`, writes the cursor and logs the shortfall INFO (pin today's behaviour).
- `observe_only=True` on the same inputs: returns `(rows, Observation)` with the same `rows` as the non-observe call, `chunk`/`pool` equal to the rotation's, no `write_cursor`, no `replace_for_user`, no shortfall INFO, and the evaluator constructed with `component_sem=None` (patch `StrategyEvaluator` and assert the kwarg).
- `Observation.bindings` are normalized (`("aapl","s")` → `("AAPL","s")`); `range_start` = now − 400 d (± clock); `session_end_seconds` = the newest bar's seconds, `0` when no bars were fetched.
- AC-67: `QuerySignals` raising an `aio_rpc_error` mid-drain → `Observation.drain_degraded is True`; a failing `ListWatchlists` likewise; with `observe_only=False` the same failure returns `(rows, cursor)` as today.
- `LegacyOpportunityPort.compute_legacy("u1", "t")` forwards `[("x-user-id","u1"),("x-trace-id","t")]` and `observe_only=True`.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest --cov=app --cov-fail-under=40 -q && ruff check . && ruff format --check .
grep -n "from tests.test_analysis_servicer import\|from tests.conftest import" tests/test_legacy_opportunity_compute.py   # shared harness reuse (C-13)
```

---

### Step 14 — service: `LegacyReadinessPort` (stored-only legacy readiness inputs)

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/engine/legacy_readiness_port.py` — create

**Reviewers**: `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `compute_readiness_row(symbol, *, fetch_bars, bars_sem, evaluator, definition, range_msg, propagation_meta, benchmark_bars, rule, fingerprint, strategy_id, user_id, now, valid_until, benchmark_epoch, fundamentals=None, formula_fundamentals=None, formula_fundamentals_data=None)` (`app/services/readiness.py:37-56`) swallows a bars error (`:64-71`).
- Interactive assembly to reproduce (`servicer.py:4112-4230`): `_formula_fundamentals(definition, meta)` (`:1964`), `_load_fundamentals(symbol, definition, meta, *, sem, cache, formula_fund_map, failures)` (`:1900-1910`), `_load_fundamentals_snapshot(definition, symbol, meta, formula_fund_map, *, sem, cache, failures)` (`:2014-2024`), `_sector_definition(definition, symbol, meta)` (`:1493`), `StrategyEvaluator` (`app/services/evaluator.py`); background sem `_readiness_materializer_bars_sem` (`servicer.py:635`).
- Stored-only loaders to reuse (D-24): `load_primary_bars(marketdata, symbol, day_start, day_end, meta)` raises `InputOutage("bars")` on RPC error (`app/jobs/evaluation_inputs.py:118-122`), `_bars_request(..., stored_only=True)` over `WINDOW_DAYS = 400` (`:19, :92-101`), `has_session_bar(bars, day_start, day_end)` (`:125-126`); `BenchmarkBars.get(...)` returns `[]` for an empty stored benchmark and raises `InputOutage("benchmark")` for an RPC error or a non-empty series missing S's bar (`:159-185`).
- Inputs predicate: `sector_params.has_overrides(definition)` (`app/services/sector_params.py:34`); `fundamental_inputs` via `_formula_fundamentals` (`servicer.py:1997`).
- Header propagation: the port's calls carry `[*owner_metadata(user), ("x-trace-id", trace)]` (`evaluation_parity.py:262` pattern).

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `class Redraw(Exception)` with a `reason` (`bars | benchmark | fundamentals | bars_error`).
2. `class LegacyReadinessPort` taking the servicer; all methods RPC-only (D-8; no repo, no pool):
   - `async def has_inputs(self, user_id, definition, trace) -> bool`: `sector_params.has_overrides(definition)`, or — only when the definition has a custom-formula component — `bool(await svc._formula_fundamentals(definition, meta))`; a formula-read outage raises `InputsUnknown`, which Step 18 buckets as `not_comparable{inputs}` (W2).
   - `async def compute(self, user_id, definition, symbol, rule, *, fingerprint, strategy_id, day_start, day_end, trace) -> dict`:
     primary bars via `load_primary_bars(svc._marketdata, symbol, day_start, day_end, meta)` (`InputOutage` → `Redraw("bars")`; `not has_session_bar` → `Redraw("bars")`); per benchmark `source_symbol` in the definition's components, a per-call `BenchmarkBars().get(svc._marketdata, src, session, day_start, day_end, meta)` (`InputOutage` → `Redraw("benchmark")`; `[]` → no benchmark entry, **not** a redraw); fundamentals via `svc._load_fundamentals(..., sem=svc._readiness_materializer_bars_sem, failures=failures)` and the snapshot loader on the same sem — any recorded failure → `Redraw("fundamentals")`; evaluator `StrategyEvaluator(svc._indicators, meta, component_sem=None)`; then `compute_readiness_row(symbol, fetch_bars=<wrapper returning the already-read primary bars and recording any exception>, bars_sem=svc._readiness_materializer_bars_sem, …, definition=await svc._sector_definition(definition, symbol, meta), range_msg=<TimeRange day_end − 400 d … day_end>, …)`; a recorded wrapper exception → `Redraw("bars_error")`. Return the staged row's `readiness_json`.
   - No call may build a `GetBarsRequest` without `stored_only=True`.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_legacy_readiness_port.py -q && ruff check . && ruff format --check .
grep -n "owner_metadata" app/engine/legacy_readiness_port.py   # header trio reuse
```

---

### Step 15 — test: `LegacyReadinessPort`

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_legacy_readiness_port.py` — create

**Reviewers**: `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Stubs: `eval_marketdata_stub(*, bars=None, filings=None, sector=None, errors=None)` and `eval_indicators_stub(...)` (`tests/conftest.py:779, 812`), `daily_bars(session, n, …)` (`:572`), `make_servicer()` (used by `_materialized_svc`, `tests/test_analysis_servicer.py:4811`).

**TDD**: `red-green required`

**Covers**: `AC-32, AC-40, AC-53`

**Instructions**:
- Every `GetBars` request the stub records has `stored_only == True` (AC-32, AC-40 "no GetBars call is made without stored_only").
- AC-40 legs: no S bar → `Redraw("bars")`; `_load_fundamentals` failure recorded → `Redraw("fundamentals")`.
- AC-32: benchmark RPC error → `Redraw("benchmark")`; non-empty benchmark missing S's bar → `Redraw("benchmark")`.
- AC-53: empty stored `SPY` benchmark → readiness computed without a benchmark, no `Redraw`.
- A full pair returns a `readiness_json` equal to what `compute_readiness_row` produces for the same bars (determinism), and the evaluator was built with `component_sem=None`.
- `has_inputs` is true for a definition with sector overrides or a `fundamental_inputs` formula, false otherwise.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest --cov=app --cov-fail-under=40 -q && ruff check . && ruff format --check .
grep -n "from tests.conftest import" tests/test_legacy_readiness_port.py   # C-13
```

---

### Step 16 — service: `evaluation.legacy_parity_opportunity` job

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/jobs/evaluation.py` — modify
- `services/xstockstrat-analysis/app/jobs/evaluation_legacy_report.py` — create
- `services/xstockstrat-analysis/app/jobs/evaluation_legacy_opportunity.py` — create
- `services/xstockstrat-analysis/app/jobs/__init__.py` — modify
- `services/xstockstrat-analysis/app/telemetry.py` — modify

**Reviewers**: `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Kinds/run ids: `PARITY_KIND = "evaluation.parity"` (`app/jobs/evaluation.py:18`), `parse_session_epoch` (`:164-168`), `aux_run_id(kind, session)` → `f"evaluation_{kind.split('.', 1)[1]}:{session.isoformat()}"` (`:179-180`).
- Handler shape to mirror: `make_parity_handler` (`app/jobs/evaluation_parity.py:252-324`) — `if not settings.evaluation_enabled(): return Succeeded()`, insert-once `ON CONFLICT DO NOTHING RETURNING` (`:87-90`), INFO report + capped WARN details (`PARITY_DETAIL_LIMIT = 100`, `:26`), `readiness_equal`/`_close` with `PARITY_TOLERANCE = 1e-9` (`:27, :96-127`).
- Budgets: `ATTEMPT_DEADLINE_S = 900.0`, `STOP_GRACE_S = 10.0`, `HANDLER_BLOCK_CAP_S = 30.0` (`app/engine/job_graph.py:32-33, 43`); lint forbids `wait_for`/`timeout` around a `.db(` block (`tests/test_job_handler_contract.py:85-92`).
- Registry: `registry.register(evaluation.PARITY_KIND, make_parity_handler(settings, portfolio=portfolio, cfg=cfg))` inside the all-stubs block (`app/jobs/__init__.py:113-136`).
- Telemetry: `record_evaluation_parity(aspect, result, n=1)` (`app/telemetry.py:752-755`); counter pattern `:499-501`.
- Inputs: `data_stage_runs.done_at`/`closed_at` (`032…up.sql:4-9`), `evaluation_runs.closed_at` (`033…up.sql:10`), `strategies.created_at`/`definition_json`, `_definition_fingerprint(definition_json)` (`servicer.py:7816`), carried-row discriminator `computed_at` (`app/repositories/opportunities.py:142-154`), muted = `"denied"` in provenance (`servicer.py:6028`), zeroed markers `unavailable`/`fundamentals_unavailable`/non-held `formula_unreadable`/`evaluation_failed` (`servicer.py:6324-6338`), legacy row keys `opportunity_key, symbol, strategy_id, action, conviction, readiness_json, provenance` (`servicer.py:6356-6366`).

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `app/jobs/evaluation.py`: add `LEGACY_OPPORTUNITY_KIND = "evaluation.legacy_parity_opportunity"` and `LEGACY_READINESS_KIND = "evaluation.legacy_parity_readiness"` after `PARITY_KIND`.
2. `app/jobs/evaluation_legacy_report.py` (shared by both aspects): `EXISTS_SQL = "SELECT 1 FROM analysis.evaluation_legacy_parity WHERE session_date = $1 AND aspect = $2"`, `INSERT_SQL = "INSERT INTO analysis.evaluation_legacy_parity (session_date, aspect, counts, report) VALUES ($1, $2, $3, $4::jsonb) ON CONFLICT DO NOTHING RETURNING session_date"`, and `async def write_report(job, session, aspect, counts, report) -> bool` (one `job.db(HANDLER_BLOCK_CAP_S)` block; logs INFO `evaluation legacy parity report` on insert).
3. `app/jobs/evaluation_legacy_opportunity.py` — `make_legacy_opportunity_handler(settings, *, port, cfg, monotonic=time.monotonic, utc_now=…)`; constants `PER_USER_COMPUTE_S = 300`, `START_LIMIT_S = ATTEMPT_DEADLINE_S − STOP_GRACE_S − PER_USER_COMPUTE_S − 4·HANDLER_BLOCK_CAP_S` (= 470), `WINDOW_HOURS = 3`. Handler:
   a) evaluation off → `Succeeded()`; read `EXISTS` for `(S,"opportunity")` → `Succeeded()` if present (AC-44); read `evaluation_runs.closed_at`, `data_stage_runs.done_at`, and the users with a `data_stage_users` row for S (skip `SYSTEM_IDENTITY`); if `now() >= closed_at + 3 h` log WARN `legacy parity skipped: outside window: session=%s aspect=opportunity` and return `Succeeded()` without a row (AC-60).
   b) For each user sequentially: if `monotonic() − started > START_LIMIT_S` stop, `truncated = True`. Not snapshotted → per-user `not_snapshotted`. Else `rows, obs = await asyncio.wait_for(port.compute_legacy(user, trace), PER_USER_COMPUTE_S)` outside any `job.db()` (timeout or exception → `compute_failed`; `obs.drain_degraded` → `compute_failed`); then one `job.db(HANDLER_BLOCK_CAP_S)` block calls `projection_opportunities(user, S, conn=conn, blend_id=blend_strategy_id(cfg), blend_enabled=cfg.get_bool("engine.fundamentals_blend_enabled", True), retention_days=settings.retention_days())` and reads the user's live strategies (`strategy_id, active, live_enabled, created_at, definition_json`) and snapshot held/bindings/signal symbols for S.
   c) Legacy-session guard: `obs.session_end_seconds != max(bar_epoch)` of the user's S-evaluated projection rows (incl. `0`), or `obs.range_start > min(first_bar_time)` of those rows → `legacy_session`.
   d) Classify with a pure `classify_user(...)` following design § 5a exactly: per-user buckets first; rows by key in the order unattributed → markers/sentinels (projection partner `paired_with_marker`) → `rotation_carried` (non-null `computed_at`) → `definition` (current fingerprint ≠ projection `def_fingerprint`) → drift (`held_changed`; `legacy_only{signal_snapshot_diff|binding_changed|strategy_after_run}` with `created_at > done_at`; `projection_only{held_changed|binding_changed}`) → `projection_unevaluated`/`fallback` → `compared` (+ `changed{action}`) → `changed{binding_not_live}` → `legacy_only{binding_unevaluable|membership}` → `projection_only{blend_unverified|held_changed|binding_changed|uncapped_live|rotation_not_due|signal_snapshot_diff|fallback|other}` precedence. A compared pair mismatches when conviction differs beyond `_close` (1e-9), `passing`/`total` differ, or `muted` differs.
   e) Report (design § 5c): denominators (`compared + projection_unevaluated + fallback + membership`), every bucket, both add-up sums (legacy rows returned; projection rows), compared/mismatch counts, mismatch details capped at `PARITY_DETAIL_LIMIT`, per live strategy and per leaf `fn` its compared count including zeros, `truncated`, the session's `signals_truncated` users, and `counts = sums add up ∧ ¬truncated ∧ ratio ≥ 0.8 ∧ compared ≥ 50 ∧ unexplained == 0`. Either sum off → `counts = false` and WARN `evaluation legacy parity buckets do not add up: session=%s aspect=opportunity side=%s off_by=%d` (AC-23). Write once via `write_report`; WARN `evaluation legacy parity mismatch` per detail; `record_evaluation_parity("legacy_opportunity", result, n)` per non-zero bucket; `record_opportunity_blend_unverified(n)` for flagged projection rows.
4. `app/telemetry.py`: add `_OPPORTUNITY_BLEND_UNVERIFIED = Counter("analysis.opportunity.blend_unverified", …)` and `record_opportunity_blend_unverified(n: int = 1)` (no labels); update `record_evaluation_parity`'s docstring with aspects `legacy_readiness | legacy_opportunity` and the design § 5c result values.
5. `app/jobs/__init__.py`: add keyword `legacy_opportunity=None` to `build_registry`; inside the all-stubs block register `LEGACY_OPPORTUNITY_KIND` with `make_legacy_opportunity_handler(settings, port=legacy_opportunity, cfg=cfg)` only when `legacy_opportunity is not None`.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_evaluation_legacy_opportunity.py tests/test_job_handler_contract.py tests/test_pipeline_boot.py -q && ruff check . && ruff format --check .
```

---

### Step 17 — test: opportunity aspect, C-11 lint, write-freedom

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_evaluation_legacy_opportunity.py` — create
- `services/xstockstrat-analysis/tests/test_job_handler_contract.py` — modify
- `services/xstockstrat-analysis/tests/test_telemetry_allowlist.py` — modify

**Reviewers**: `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Lint harness: `violations(source)` (`tests/test_job_handler_contract.py:48-111`), `_OFFENDING` (`:129-153`), `test_every_handler_module_honours_the_contract` over `JOBS_DIR.rglob("*.py")` (`:165-167`) — file-scoped, no job-kind notion.
- Real-PG job tests: `StageJob` (`tests/conftest.py:508-532`), `seed_session`/`seed_strategy`/`seed_result`; `metric_sum` (`tests/test_live_loop_telemetry.py`); real repos `OpportunitiesRepository` (`app/repositories/opportunities.py:79`), `OpportunityComputeStateRepository` (`app/repositories/opportunity_compute_state.py:13`).

**TDD**: `red-green required`

**Covers**: `AC-15, AC-21, AC-22, AC-23, AC-30, AC-36, AC-37, AC-43, AC-44, AC-48, AC-49, AC-50, AC-51, AC-52, AC-55, AC-56, AC-57, AC-58, AC-59, AC-60, AC-61, AC-62, AC-63, AC-64, AC-66, AC-67`

**Instructions**:
1. Lint (AC-51): in `test_job_handler_contract.py` add `_LEGACY_PORT_NAMES = {"LegacyOpportunityPort", "compute_legacy"}` and `_LEGACY_PORT_FILE = "evaluation_legacy_opportunity.py"  # feature 385 C-11 exception; ends with 381`; a `port_violations(path, source)` that reports any `ast.Name`/`ast.Attribute`/import alias in that set in any `app/jobs/` file other than `_LEGACY_PORT_FILE`; parametrize it over `JOBS_DIR.rglob("*.py")`; add an offending-source case naming a fake module path (fails) and the allowed file (passes).
2. Classifier unit tests (pure `classify_user`, fake `Observation`/rows): AC-21 (60 comparable, 5 unattributed, 2 non-live binding → denominator 60), AC-22 (action-only → compared + `changed{action}`, no mismatch), AC-23 (legacy sum off by 1 → `counts false` + WARN naming session and off-by), AC-30, AC-36, AC-37, AC-49, AC-50, AC-55, AC-56, AC-57, AC-58, AC-59 (`session_end_seconds 0`), AC-62 (sixth strategy beyond the cap → `uncapped_live`), AC-63 (`ZM` not in chunk → `rotation_not_due`), AC-64 (`other`, both sums hold), AC-66 (`range_start` after the earliest `first_bar_time` → `legacy_session`), AC-67 (`drain_degraded` → `compute_failed`, no `signal_snapshot_diff`).
3. Handler tests (fake port, real PG): AC-43 (evaluation off → `Succeeded`, no row), AC-44 (readiness row present → only the opportunity row written), AC-52 (u2 compute exceeds `PER_USER_COMPUTE_S` → its rows `compute_failed`, next user compared; patch the constant small), AC-60 (retry at `closed_at + 3 h 20 min` → no row, WARN once), AC-61 (three users of 360 s each on a fake monotonic → two compared, row written once with `truncated true`, `counts false`; a re-run writes nothing), AC-15 (one `blend_unverified` projection row → `analysis.opportunity.blend_unverified` counts 1).
4. AC-48 (`real_pg`): a servicer from `make_servicer()` wired with real `OpportunitiesRepository`/`OpportunityComputeStateRepository`/`StrategiesRepository` on the `evaluation_pg` pool, stored opportunity rows and a compute-state row with `live_only_cursor "MSFT"` and a pool larger than one chunk; run the handler through a real `LegacyOpportunityPort`; assert both tables are byte-identical (`SELECT … ORDER BY` before/after), no shortfall INFO, and a `(S,"opportunity")` row exists.
5. `test_telemetry_allowlist.py`: add `"analysis.opportunity.blend_unverified"` to `MIN_INSTRUMENTS` and `telemetry.record_opportunity_blend_unverified()` to `_drive()`.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest --cov=app --cov-fail-under=40 -q && ruff check . && ruff format --check .
grep -n "from tests.conftest import" tests/test_evaluation_legacy_opportunity.py   # C-13
```

---

### Step 18 — service: `evaluation.legacy_parity_readiness` job

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/jobs/evaluation_legacy_readiness.py` — create
- `services/xstockstrat-analysis/app/jobs/__init__.py` — modify

**Reviewers**: `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- Canonical S rows: `DISTINCT ON (user_id, strategy_id, symbol) … WHERE bar_date = $1 … ORDER BY user_id, strategy_id, symbol, computed_at, fingerprint` (`app/jobs/evaluation_parity.py:50-58`); join `analysis.strategies` (`:81`).
- Readiness equality: `readiness_equal(new, legacy)` compares passing/total, `formula_unreadable`, conviction within 1e-9, leaf `state`/`fn`/`threshold`/`lhs_value` (`evaluation_parity.py:102-127`).
- Finality table: `analysis.data_stage_finality(session_date, symbol, result ∈ {match, drift, adjusted, unavailable}, …)` (`migrations/032…up.sql:53-57`).
- Window: `data_stage_runs.day_start`/`day_end` (`032…up.sql:5`).
- Shared report writer: Step 16's `app/jobs/evaluation_legacy_report.py`.

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `make_legacy_readiness_handler(settings, *, port, monotonic=time.monotonic)`; constants `PER_PAIR_S = 60`, `SAMPLE_SIZE = 100`, `REDRAW_CAP = 100`, `START_LIMIT_S = ATTEMPT_DEADLINE_S − STOP_GRACE_S − PER_PAIR_S − 2·HANDLER_BLOCK_CAP_S` (= 770; assumption 5).
2. Handler: evaluation off → `Succeeded()`; `(S,"readiness")` row exists → `Succeeded()`; one `job.db()` block reads candidates (S's canonical rows with `failure IS NULL`, active strategy, non-empty readiness, `user_id <> SYSTEM_IDENTITY`), the strategies' `definition_json`, `day_start`/`day_end`, and `data_stage_finality` rows with `result = 'adjusted'` for S.
3. Bucket before sampling: current `_definition_fingerprint(definition_json)` ≠ row `def_fingerprint` → `not_comparable{definition}` (checked first, AC-54); else the `inputs` decision, taken **once per (user, strategy)** (it depends only on the definition; impl-spec review W2): `GetFormula` (through `port.has_inputs`) only when the definition has a custom-formula component, else `has_overrides` alone; the phase checks `monotonic() − started` against `START_LIMIT_S` per strategy; an `UNKNOWN`/outage from the formula read is **not** "no inputs" — that strategy's pairs are `not_comparable{inputs}`; else `await port.has_inputs(...)` → `not_comparable{inputs}`; else candidate. Compared rule: `exit` when `in_position`, else `entry`; leaf `fn` kinds from that rule's readiness conditions only.
4. Pure `draw(candidates, session)`: hash `sha256(f"{session}|{user}|{strategy}|{symbol}")`; a pair belongs to every `(user, strategy, fn)` stratum of its compared rule; strata visited in order of their first (lowest) hash; each visit takes the stratum's next not-yet-taken pair in hash order (take-once); stop at `SAMPLE_SIZE` or exhaustion. Expose it for tests.
5. Per drawn pair (outside `job.db()`): if `monotonic() − started > START_LIMIT_S` stop with `truncated`; a finality-`adjusted` symbol → `not_comparable{finality}`; else `async with asyncio.timeout(PER_PAIR_S): legacy = await port.compute(...)`; `Redraw` or `TimeoutError` → count a redraw, log it, and take the same stratum's next pair; at `REDRAW_CAP` stop with `truncated`. Compare with `readiness_equal(stored rule readiness, legacy)`; mismatches are unexplained.
6. Report: compared, mismatches (details capped), every bucket, redraws, per strategy and per leaf `fn` compared counts incl. zeros, `truncated`, `counts = ¬truncated ∧ compared ≥ 50 ∧ mismatches == 0`; write once with `write_report(job, S, "readiness", …)`; `record_evaluation_parity("legacy_readiness", result, n)` for `match`, `mismatch`, `not_comparable_inputs|finality|definition`, `redraw`.
7. `app/jobs/__init__.py`: keyword `legacy_readiness=None`; register `LEGACY_READINESS_KIND` in the all-stubs block only when it is given.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_evaluation_legacy_readiness.py tests/test_job_handler_contract.py -q && ruff check . && ruff format --check .
```

---

### Step 19 — test: readiness aspect

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_evaluation_legacy_readiness.py` — create

**Reviewers**: `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- As Step 17 (`StageJob`, `seed_result`, `seed_strategy`, `metric_sum`); `Redraw` from Step 14.

**TDD**: `red-green required`

**Covers**: `AC-18, AC-19, AC-20, AC-26, AC-32, AC-39, AC-40, AC-41, AC-43, AC-53, AC-54`

**Instructions**:
- `draw` unit tests: AC-18 (400 pairs, 5 strategies × 3 fns → identical twice, every stratum ≥ 1), AC-26 (120 + 20 in two strata → exactly 100: all 20 `rsi-dip`, 80 `sma-cross`, each in hash order; identical on re-run).
- Handler tests with a fake port: AC-19 (finality `adjusted` for `AAPL` → `not_comparable{finality}`, not a mismatch), AC-20 (legacy 0.61 vs projection 0.62 → 1 unexplained mismatch), AC-32 (first `AAPL` raises `Redraw("benchmark")` → `MSFT` compared, 1 redraw), AC-39 (edited `sma-cross` → `definition`, `fund-blend` → `inputs`, neither sampled), AC-40 (`AAPL`/`MSFT`/`NVDA` → `bars`/`fundamentals`/timeout, `AMD` compared, 3 redraws; patch `PER_PAIR_S` small), AC-41 (every pair redraws → row `truncated true`, `counts false` after 100 redraws; a pre-existing opportunity row unchanged), AC-43 (evaluation off → no row), AC-53 (empty benchmark → compared, 0 redraws), AC-54 (overrides removed → `definition`, not `inputs`).

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest --cov=app --cov-fail-under=40 -q && ruff check . && ruff format --check .
grep -n "from tests.conftest import" tests/test_evaluation_legacy_readiness.py   # C-13
```

---

### Step 20 — service: ensure enqueues both aspects; `app/main.py` wires the ports

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/engine/evaluation_ensure.py` — modify
- `services/xstockstrat-analysis/app/main.py` — modify

**Reviewers**: `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `_WINDOW_SQL` (`app/engine/evaluation_ensure.py:38-50`) keeps a session while its `evaluation_parity` row is missing; `window()` builds `{"session_date", "run", "parity"}` (`:138-154`); `aux_job(kind, session)` (`:119-122`); `enqueue_parity` (`:232-234`); `_warn_once` (`:264-267`); `tick` calls `self._closing(s["session_date"], s["run"], s["parity"])` (`:287-289`); `_closing` (`:339-352`) returns at `if parity: return` (`:346-347`), else `count_by_run(aux_run_id(PARITY_KIND, session))` (`:348-352`).
- `app/main.py:249-265`: `build_registry(pipeline_settings, marketdata=servicer._marketdata, portfolio=servicer._portfolio, ingest=servicer._ingest, indicators=servicer._indicators, cfg=cfg_watcher)`.

**Lands with**: Step 21

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `_WINDOW_SQL`: add columns `legacy_opportunity` / `legacy_readiness` (`EXISTS` of the `(S, aspect)` row), `opp_window` (`e.closed_at IS NOT NULL AND now() < e.closed_at + interval '3 hours'`), `opp_skip` (`now() >= e.closed_at + interval '3 hours' AND now() < e.closed_at + interval '27 hours'`), `ready_window` (`now() >= ((d.session_date + 1) + time '07:00') AT TIME ZONE 'America/New_York' AND now() < ((d.session_date + 1) + time '13:00') AT TIME ZONE 'America/New_York'`), `ready_skip` (`now()` between the 13:00 end and 24 h after it); keep a session while `(SELECT count(*) FROM analysis.evaluation_legacy_parity q WHERE q.session_date = d.session_date) < 2` as well. `window()` copies these into each session dict.
2. `EvaluationRuns.enqueue_aux(kind, session)` (one bounded txn enqueuing `aux_job(kind, session)`); keep `enqueue_parity` as a caller of it or unchanged.
3. `tick` passes the session dict to `_closing(session, run, s)`. In `_closing`, after the `closed_at is None` branch and **before** `if parity: return`, for each `(kind, aspect, row, window, skip)` of the two aspects: if `row` skip; `total, unfinished = await self._repo.count_by_run(aux_run_id(kind, session))`; `total == 0` and `window` → enqueue (and remember in `self._enqueued`); `total == 0` and `skip` → `_warn_once(("legacy_skip", aspect), "legacy parity skipped: outside window: session=%s aspect=" + aspect, session)`; `total > 0 and unfinished == 0` → `_warn_once` `evaluation legacy parity not written: session=%s aspect=…`. Gate all of it on `settings.evaluation_enabled()` (already checked at `tick` entry).
4. `app/main.py`: build `LegacyOpportunityPort(servicer)` and `LegacyReadinessPort(servicer)` and pass `legacy_opportunity=…, legacy_readiness=…` to `build_registry`.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_evaluation_ensure.py tests/test_pipeline_boot.py tests/test_evaluation_end_to_end.py -q && ruff check . && ruff format --check .
```

---

### Step 21 — test: enqueue windows

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_evaluation_ensure.py` — modify

**Reviewers**: `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `FakeEvaluationRuns` (`tests/test_evaluation_ensure.py:44-120`) with `seed_run(..., closed=…)` and `window()` (`:86-106`) returning `{"session_date", "run", "parity"}`; `virtual_time` fixture (`tests/conftest.py:922-955`); real-PG window tests (`:580-650`, `evaluation_pg`).

**Lands with**: Step 20

**TDD**: `red-green required`

**Covers**: `AC-17, AC-42`

**Instructions**:
1. `FakeEvaluationRuns`: add a `legacy: set[(session, aspect)]` and compute `opp_window`/`opp_skip`/`ready_window`/`ready_skip` from `self.now()` and the run's `closed_at` with the same rules (NY via `zoneinfo.ZoneInfo("America/New_York")`); add `enqueue_aux`.
2. AC-17: `closed_at` 2026-12-16T22:10Z, two ticks at 22:11Z → exactly one `evaluation.legacy_parity_opportunity` job (run id `evaluation_legacy_parity_opportunity:2026-12-16`); two ticks at 2026-12-17T07:00 America/New_York → exactly one `evaluation.legacy_parity_readiness` job.
3. AC-42: closed 22:10Z, worker down until 2026-12-17T14:00 NY → no legacy job; WARN `legacy parity skipped: outside window` logged once for `opportunity` and once for `readiness`.
4. A real-PG `_WINDOW_SQL` test: a session with one legacy row stays in the window; with both rows (and the 369 parity row) it leaves.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest --cov=app --cov-fail-under=40 -q && ruff check . && ruff format --check .
```

---

### Step 22 — test: the documented gate streak query evaluates 381's merge gate

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_evaluation_legacy_gate_query.py` — create

**Reviewers**: `xstockstrat-analysis` owner — Backtest reproducibility, strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- **Not found** — no streak query exists (D-21, R-4: SQL in `services/xstockstrat-analysis/docs/evaluation.md`, no streak code).
- `docs/evaluation.md` § "Parity report" (`:104`) is where the block goes (Step 23).

**Lands with**: Step 23

**TDD**: `red-green required`

**Covers**: `AC-13`

**Instructions**:
Real-PG test: read `docs/evaluation.md`, extract the fenced ```sql block that follows the marker line `<!-- legacy-parity-streak-query -->` (RED: marker absent), seed `evaluation_legacy_parity` rows for 11 sessions where session 5's opportunity row has `counts false`, run the query, and assert it returns the 10-session streak only when all 10 consecutive sessions have `counts = true` on both aspects (and reports the shorter streak otherwise).

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_evaluation_legacy_gate_query.py -q && ruff check . && ruff format --check .
```

---

### Step 23 — docs: legacy parity reports, gate query, snapshot tables, observability

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/docs/evaluation.md` — modify
- `services/xstockstrat-analysis/docs/data-stage.md` — modify
- `services/xstockstrat-analysis/CLAUDE.md` — modify

**Reviewers**: none

**Codebase Evidence**:
- `docs/evaluation.md` sections: `## Parity report` (`:104`), `## Logs and what to do` (`:132`), `## Fixed invariants` (`:165`); tables line `:14` ("Tables: analysis migration `033`").
- `docs/data-stage.md:196` instruments table row `analysis.data_stage.snapshot_users`.
- `CLAUDE.md` § Observability bullets "Symbol data stage (feature 368)" and "Strategy evaluation (feature 369)".

**Lands with**: Step 22

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. `docs/evaluation.md`: a `## Legacy parity (feature 385)` section after `## Parity report`: the two jobs and their windows, the report columns and buckets, `counts`, the C-11 exception and its end with 381, the marker line `<!-- legacy-parity-streak-query -->` followed by the streak query (10 consecutive sessions per host with `counts = true` on both aspects, gaps break the streak), and that deploy-hold start/end live in 381's `context.md`; add the new log lines under `## Logs and what to do`, the constants (`PER_USER_COMPUTE_S`, `PER_PAIR_S`, start limits, caps) under `## Fixed invariants`, and migration `034` beside `033` at `:14`.
2. `docs/data-stage.md`: the two snapshot tables, `signals_truncated`, soft truncation, the kept system set, the write order, and the `analysis.data_stage.signal_snapshot{outcome ok|truncated|failed}` row in the instruments table.
3. `CLAUDE.md` § Observability: add `analysis.data_stage.signal_snapshot{outcome}` to the feature-368 bullet and, to the feature-369 bullet, `analysis.opportunity.blend_unverified`, the `legacy_readiness`/`legacy_opportunity` parity aspects and the INFO/WARN `evaluation legacy parity …` and `legacy parity skipped: outside window` lines.

**Verification**:
```bash
cd services/xstockstrat-analysis && uv run pytest tests/test_evaluation_legacy_gate_query.py -q
grep -n "legacy-parity-streak-query\|signal_snapshot\|blend_unverified" docs/evaluation.md docs/data-stage.md CLAUDE.md
```

---

## Deviation Log

_Populated by /sdd-execute as implementation proceeds._

### D1 — Steps 2+3: host-native codegen instead of the Docker codegen image
- **Spec said**: `./scripts/buf-gen.sh` (Docker path via `scripts/localenv-setup.py` preferred by the skill).
- **Actual**: the Docker image build failed on Docker Hub `429 Too Many Requests` for `golang:1.27-trixie`. Used the
  host-native toolchain per `docs/runbooks/codegen-toolchain-host-setup.md`, pinned to `Dockerfile.codegen` (buf 1.72.0,
  protoc-gen-go v1.36.11 built with go1.27.0, protoc-gen-go-grpc v1.6.2, protoc-gen-connect-go v1.19.2, ts-proto 2.11.8,
  protoc-gen-es 2.12.0, protoc-gen-connect-es 1.7.0, grpcio-tools 1.80.0). Validated first: a run on the unedited proto
  produced an empty `packages/proto/gen` diff (after rebuilding protoc-gen-go with go1.27.0 — a go1.24-built binary
  reformats doc comments).
- **Disposition**: CI-equivalent fallback (proto-freshness).

### D2 — Steps 8+9: `tests/conftest.py` `data_stage_pg` applies migration 034
- **Spec said**: Step 9's **Files** list the six test files only.
- **Actual**: the `data_stage_pg` real-PG fixture applies migrations up to 033; the universe job now writes
  `data_stage_signals`/`data_stage_bindings` and the `signals_truncated` column, so the fixture also runs 034
  (down then up, as for the earlier migrations). Four added lines, no behavior change for other consumers.
- **Disposition**: in-scope test-harness change required for the step's real-PG tests to run (not skip).

### D3 — Step 9: pre-385 universe tests updated to the D-24 / FR-5 behavior
- **Spec said**: Step 9's instructions list the new AC-1..AC-11/AC-24 tests.
- **Actual**: three existing assertions encoded the superseded behavior and were updated in the same commit:
  `test_a_failed_system_read_on_the_last_attempt_soft_truncates_system` now asserts the system row soft-truncates
  (`snapshotted true`, `failed_source NULL`, `0` symbols); the at-scale block-count expectation adds the signals and
  bindings blocks; the retention test's `_SESSION_TABLES` copy and `_seed_session` include the two new tables.
  Handler call sites gained the `cfg=` argument (new required keyword).
- **Disposition**: behavior per approved design D-24 / FR-5; no scope change.

### D4 — Step 10: fresh-interpreter import check run with the proto `gen` path registered
- **Spec said**: `uv run python -I -c "import app.engine.projection_opportunities, app.jobs"`.
- **Actual**: under `-I` neither the service root nor the proto `gen` namespace is importable (the service relies on
  `tests/conftest.py#_setup_gen_path`; the command fails with `No module named 'gen'` on unmodified `app.jobs` too).
  Ran the same check in an isolated interpreter that first registers the service root and `gen` exactly as the conftest
  does, importing in both orders (`projection_opportunities, app.jobs` and `app.jobs, projection_opportunities`): both pass.
- **Disposition**: equivalent verification of W1 (no import cycle); no code change.

### D5 — Step 16: classifier interpretations and two report/log additions
- **Spec said**: classify "following design § 5a exactly", precedence string `… → compared (+ changed{action}) →
  changed{binding_not_live} → legacy_only{binding_unevaluable|membership} → …`.
- **Actual** (each forced by the row-walk table or an AC, no new behavior beyond the report):
  1. `changed{binding_not_live}` is tested **before** `projection_unevaluated`/`fallback`/`compared`: the table puts
     the projection partner in the same bucket and AC-21 requires those pairs outside the denominator, which is
     impossible if `compared` matched first.
  2. `held_changed` applies to a legacy row whether or not a projection partner exists (classification-order item 6
     lists it without the table's "both present"); a legacy-only held change is drift, not `membership`.
  3. Legacy rows of a `compute_failed` / `legacy_session` user are not "legacy rows returned" (they are discarded,
     and the add-up formula has no legacy-side bucket for them); their projection rows carry the user bucket.
  4. A missing `evaluation_runs.closed_at` is treated as outside the window (same WARN, no row).
  5. Additions: the report carries `users` (per-status user counts) and `add_up`; a failed or timed-out legacy compute
     logs WARN `evaluation legacy parity compute failed: session=%s user=%s error=%r` (the exception is otherwise
     swallowed into the bucket). `markers` has no telemetry result value (design § 5c lists none).
- **Disposition**: in-scope interpretation; no design change. Flagged for review in the integration PR.

### D6 — Step 18: readiness handler edge decisions
- **Spec said**: Step 18 instructions 2–6.
- **Actual**: (1) a missing `data_stage_runs` row for S (no `day_start`/`day_end`) returns `Succeeded()` with WARN
  `legacy parity skipped: no data stage run: session=%s aspect=readiness` and no row; (2) the per-strategy
  `port.has_inputs` call runs under `asyncio.timeout(PER_PAIR_S)` (outside any `job.db()`), a timeout counting as an
  unknown inputs read (`not_comparable{inputs}`); (3) a redraw whose stratum is exhausted ends that sample slot; (4) a
  pair whose compared-rule readiness has no leaf `fn` is placed in stratum `(user, strategy, "")` rather than dropped;
  (5) the candidate query selects the compared rule's readiness only (`CASE WHEN in_position …`), keeping the single
  read narrow; (6) the report adds `candidates` and `redraw_reasons`.
- **Disposition**: in-scope edge handling; no design change.

### D7 — Steps 20+21: end-to-end test wires legacy ports; window test extended
- **Spec said**: Step 21 **Files** lists only `tests/test_evaluation_ensure.py`.
- **Actual**: `tests/test_evaluation_end_to_end.py` (in Step 20's verification) now passes stand-in legacy ports to
  `build_registry`, as `app/main.py` does in production: the ensure now enqueues the opportunity aspect at close, and
  without a registered handler that job stayed `ready`, failing the test's "every job succeeded" assertion. The existing
  real-PG window test inserts both legacy rows for its fully-reported session, and two extra real-PG tests pin the
  readiness window expressions (07:00–13:00 New York on S+1) and the "both legacy rows" retention.
- **Disposition**: test-harness change following the new production wiring; no behavior change.

### D8 — Feature end: config-wiring registry entry for the new job's `cfg` receiver
- **Spec said**: no step lists `scripts/config-wiring.json`.
- **Actual**: `node scripts/check-config-wiring.mjs --final` failed (exit 1) with
  `evaluation_legacy_opportunity.py:cfg:engine.fundamentals_blend_enabled:unattributed` — the job reads the existing
  `analysis` key through a receiver named `cfg`, which the registry did not attribute. Added
  `"services/xstockstrat-analysis/app/jobs/evaluation_legacy_opportunity.py:cfg": "analysis"` beside the
  `evaluation_symbol.py:cfg` entry; the gate then exits 0. No config key is added or changed.
- **Disposition**: gate-required registry entry (F-09).
