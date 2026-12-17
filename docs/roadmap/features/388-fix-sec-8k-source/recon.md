# Recon: fix-sec-8k-source

**Created**: 2026-12-17
**From**: product-spec.md
**Tree**: feature/fix-sec-8k-source@7336ce3 (main-dev@bbd3b19 merged in; no agent-service change between af5c4e99 and bbd3b19)
**Affected services**: xstockstrat-agent (primary); xstockstrat-ingest (8-K template seed, only if re-seeded); xstockstrat-config (only if new `agent.*` keys are added)

---

## Objective

`extract_website_content` fetches a source's `config_json.url` once. For `sec_edgar_8k` that URL is
EDGAR's `getcurrent` Atom feed (`count=100`, no date filter), so a run sees only the newest 100
entries of a 24–36 h lookback and still reports success. The fix must let one extraction cover every
8-K entry in the run's lookback window, or report explicitly that it could not reach the window start.

## Codebase Map

- **`xstockstrat-agent`** (Python, FastMCP)
  - Tool: `extract_website_content(source_slug)` — `services/xstockstrat-agent/app/tools.py:764-767`
    (signature), config reads `:786-798` (`url`, credentials guard, optional `request_headers` dict),
    budget + single fetch `:800-812`, return `{"raw_text": text}` `:813`.
  - Budget: `_EXTRACT_CALL_BUDGET_DEFAULT_S = 35.0` `tools.py:2913`; `_extract_call_budget_s`
    `:2916-2923` (reads `agent` / `extract.call_budget_seconds`).
  - Config-read pattern: `_agent_policy(key, default, cast)` `tools.py:2926-2940` →
    `read_config_value("agent", key)` (WatchConfig snapshot; F-07).
  - Fetch: `_fetch_url(url, password, headers)` `tools.py:2943-3006` — egress limits `:2954-2957`,
    pinned SSRF-checked client `:2965`, manual redirect loop `:2971-2993`, `raise_for_status`
    `:2994` (an `httpx.HTTPStatusError` is NOT mapped to a ToolError in either extract tool),
    `extract.max_bytes` cap `:2999-3000`, `EgressBlocked` mapping `:3003-3006`.
  - Source lookup: `_get_source` `tools.py:2856-2866` (returns `config_json` decoded from a
    `google.protobuf.Struct`, so JSON numbers arrive as Python floats: `100` → `100.0`).
  - Partial-result precedent: `extract_email_content` loop `tools.py:672-762` returns
    `{"raw_text", "error": "PARTIAL: N of M URLs not fetched (deadline: a, transport: b)",
    "unfetched_urls"}` when the shared budget expires mid-loop (`:715-762`).
  - Agent prompt: `services/xstockstrat-agent/app/prompts/signal_extraction.md:34-44` (step 2 `:40`
    names the extract call).
  - Service rules: `services/xstockstrat-agent/CLAUDE.md` — tools reference `:32-34`, ToolError
    `CODE: body` rule (AGENT-5) `:40`, Config Keys Consumed `:127-147` (`extract.*` rows `:142-146`).
- **`xstockstrat-ingest`** (Python)
  - `validate_config_json` `services/xstockstrat-ingest/app/signal_sources.py:240-290` checks only
    required keys (`url`, `scrape_selector`) for website types; unknown keys pass through and persist.
  - Update replaces the whole `config_json` (no merge) — `servicer.py:1824-1828`.
  - Template seed: `migrations/016_seed_source_templates.up.sql:9` (8-K URL `count=100`);
    extraction instructions `migrations/017_signal_source_extraction_instructions.up.sql:13-14`
    (8-K instructions say a 24 h recency window). Last migration: `018_backfill_symbol_results`.
- **`xstockstrat-config`** (TS)
  - `extract.call_budget_seconds` seeded by `migrations/057_mcp_deadline_budget.up.sql:7-10`;
    bounds in `configServiceImpl.ts:155`; `extract.*` catalog in migration 041 (generated — never
    hand-edit). Last migration: `065_indicators_sandbox_warm_pool_key` (064 absent). A new key also
    needs `scripts/config-wiring-stored.json`, `scripts/config-heal/catalog.tsv` and the
    migration-assertions.
- **`xstockstrat-ui`** — signal-source edit form rebuilds `config_json` as `{url, scrape_selector}`
  only (`services/xstockstrat-ui/src/app/insights/signal-sources/page.tsx:161-162`), already dropping
  `request_headers`; it would drop any new key too (pre-existing).

## Patterns to REUSE

- Per-source optional config key read defensively → reuse the `request_headers` pattern
  `tools.py:795-798` (type-check, fall back to absent).
- Whole-call budget across several fetches → reuse the single `asyncio.timeout(budget)` scope
  `tools.py:800-812` (as `extract_email_content` does across its URL loop `:672-762`).
- Every page fetch → `_fetch_url` `tools.py:2943-3006` unchanged (SSRF gate, redirect policy,
  byte cap, header passthrough).
- Agent policy scalars (delay, page ceiling, if made config) → `_agent_policy` `tools.py:2926-2940`
  plus a seeded config migration (C-05), as 057 did for the budget.
- Partial-coverage signalling → the `extract_email_content` PARTIAL shape `tools.py:715-762`.
- Tests → `tests/test_tools.py` helpers `_make_server` `:33-36`, `_tool_fn` `:39-40`, `_SOURCES`
  `:77-102`; website tests `:336-399` (request_headers `:354-381`); SSRF section `:2354-2523`,
  `_website_source` `:2361-2371`, max_bytes `:2488-2500` (`install_watcher(monkeypatch, "agent",
  **{"extract.max_bytes": 10})`); budget tests `tests/test_extract_call_budget.py` (`scaled_budget`
  `:38-47`, `_Trickle` `:25-35`, website budget `:168-191`).

## Existing Business Rules (preserve / extend)

- **PRESERVE** `@AC-1..@AC-7` (`services/xstockstrat-agent/acceptance/extract-tool-ssrf-hardening.feature`)
  — every fetch, including each extra page, must pass the egress gate.
- **PRESERVE / EXTEND** `@AC-6` (same file, `:46`) — whole-call budget raises DEADLINE_EXCEEDED.
  Preserved for unpaged sources; returning partial results with `complete: false` for a paged source
  when the budget expires would be a **CHANGE** (needs user sign-off, C-16).
- **EXTEND** `@AC-8` (same file, `:60`) — egress policy comes from config, not literals; a page delay
  or page ceiling is egress policy.
- **PRESERVE** `@AC-2` (`services/xstockstrat-agent/acceptance/fix-agent-getconfig-deadline.feature:18-24`)
  — an unpaged website source returns exactly `{raw_text: <the page text>}` (`:24`); adding fields to unpaged responses would conflict.
- **REFERENCE** `@AC-1` (`services/xstockstrat-agent/acceptance/fix-mcp-deadline-budget.feature:13`) —
  email PARTIAL precedent.
- **PRESERVE / EXTEND** ingest `@AC-6` `:8`, `@AC-7` `:15` (`seed-curated-templates.feature`) and
  `@AC-2` `:19`, `@AC-16` `:55` (`mediated-source-extraction-instructions.feature`) — only if the 8-K
  template is re-seeded with pagination.
- `docs/sdd/business-rules/platform.feature` — nothing relevant.

## Dependencies

- Proto/RPC: none (`config_json` is a `Struct`; the tool's MCP signature gains an optional arg).
- Migration: agent none; ingest `019` only if the 8-K template is updated; config `066` only if new
  `agent.*` keys are added.
- Config keys: existing `agent` `extract.call_budget_seconds`, `extract.max_bytes`; candidates
  `extract.page_delay_ms`, `extract.max_pages` (new).
- Inter-service edges: agent → ingest `GetSignalSource` (existing, unchanged).
- New env vars / ports: none.

## Risks / Not-found

- EDGAR `getcurrent` paging depth with `start=` is **not verified live** (sec.gov is unreachable from
  this workspace); SEC fair access allows 10 req/s.
- 24 h (template 017:13-14) vs 36 h (account-level ingest skill) lookback mismatch — the repo only
  knows 24 h.
- `Struct` numbers are floats: `page_size`/`max_pages` must be cast with `int()` or the URL becomes
  `start=100.0`.
- fails.md: `Struct` decode trap (fails.md:86-88) — verify decoder contract, not post-decode
  normalization.
- The 35 s budget bounds how many pages fit (each EDGAR page is ~100 entries, ~60–90 KB).
- Recon deviation: the repo's `codebase-discovery` and `scenario-recon` agents are not installed in
  this environment; recon ran on `design-buddy:area-discovery` and `Explore` subagents with the
  same read-only brief.

## Recommended Scope

1. Agent: optional `config_json.pagination` + optional `since` argument on `extract_website_content`;
   page through `start=` under the existing budget; report coverage. Tests (red first).
2. Agent docs: tool docstring, `docs/runbooks/mcp-tools.md` (`:294-321`, `:1973-1990`),
   `signal_extraction.md:40`, agent `CLAUDE.md` config table if keys are added.
3. Config migration only if delay / page ceiling become `agent.*` keys.
4. Ingest 8-K template re-seed — optional; live source updated by `manage_signal_source` after deploy.
