# Debate Register: fix-sec-8k-source

**State**: in-debate
**Mode**: quick
**Rounds run**: 1 (round numbers continue across runs; the mode's 2–5 / 1 bounds count this run only)

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-17 | /sdd-design | 9 | 3 | 5 | 9 | 0 | yes |

## Settled Decisions

<!-- Status: settled → superseded by D-m (only after a user-approved REOPEN) -->
| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | Paging is opt-in per source through an optional `config_json.pagination` object; a source without it keeps today's code path and returns exactly `{raw_text}`. | `services/xstockstrat-agent/app/tools.py:786-813`; `fix-agent-getconfig-deadline.feature:18-24` | settled |
| D-2 | 1 | Every page is fetched through `_fetch_url` unchanged; an egress refusal on any page fails the whole call. | `tools.py:2943-3006`; `extract-tool-ssrf-hardening.feature:11-58` | settled |
| D-3 | 1 | `pagination` is validated before any fetch. Numbers must be finite, integral and not bool, then cast with `int()` (Struct numbers decode as floats); `param` must match `^[A-Za-z_]\w{0,31}$` and must not collide with another query key; the page URL is built with urlsplit/parse_qsl/urlencode. Failures raise `INVALID_CONFIG: …` (AGENT-5). | `services/xstockstrat-agent/app/client.py:215`; fails.md:86-88; `services/xstockstrat-agent/CLAUDE.md:40` | settled |
| D-4 | 1 | The page size is the URL's own `count` value; a configured `page_size` that differs from it is `INVALID_CONFIG`. | `services/xstockstrat-ingest/migrations/016_seed_source_templates.up.sql:9` | settled |
| D-5 | 1 | `since` is ISO 8601 with a UTC offset; a value without one raises `INVALID_ARGUMENT`. Unpaged sources ignore `since`. | `services/xstockstrat-agent/pyproject.toml:4` (Python ≥3.12) | settled |
| D-6 | 1 | A paged source called without `since` does not fail: it returns page 0 with `complete: false` and a `PARTIAL: no since given` error, so existing callers keep working. | adversary O-2; `services/xstockstrat-agent/app/prompts/signal_extraction.md:40` | settled |
| D-7 | 1 | `httpx.HTTPStatusError` maps to `FETCH_FAILED: HTTP <code>` in both extract tools; no raw httpx message (which can carry the URL) reaches the caller. | `tools.py:2994`; `tools.py:779` | settled |
| D-8 | 1 | Entries are isolated by string slicing and de-duplicated by exact entry text; no XML parser runs on the untrusted body. Measured 2026-12-17 on homelab staging: one page is 71,627 bytes, 100 entries, sorted newest first with no inversions, spanning 74 minutes (4:13–5:27 PM ET). | live `extract_website_content(sec_edgar_8k)` on homelab staging, 2026-12-17 | settled |
| D-9 | 1 | The UI signal-source edit form keeps unknown `config_json` keys (spread the existing object, then set `url` and `scrape_selector`), so an edit cannot silently drop `pagination` or `request_headers`. | `services/xstockstrat-ui/src/app/insights/signal-sources/page.tsx:161-162` | settled |

## Rejected Alternatives (locked)

<!-- Status: locked → reopened @ round N (user, context.md <ISO>) -->
| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | A per-source `max_pages` in `config_json`. | Lets any source owner raise an egress limit; breaks ssrf @AC-8 (`extract-tool-ssrf-hardening.feature:60`). | locked |
| R-2 | 1 | Hardcode the inter-page delay from SEC's 10 requests/second. | F-07 and ssrf @AC-8. | locked |
| R-3 | 1 | Return a compact per-entry projection instead of the raw feed. | Breaks the "complete, unparsed body" contract of the tool (`tools.py:772`) that every source's extraction_instructions rely on. | locked |

## Objections

<!-- Status: open → closed @ round N (<how>) | waived @ round N (user) | reopened @ round N (user) -->
| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | One merged response is too large for the model: one page is ~72 KB and is already persisted to a file by the client; a 36 h window is many pages (~1 MB). The 5 MB `max_bytes` is an egress guard, not a readability cap. Fork: one merged response vs agent-driven paging (one page per call, `page=k`, `complete` + `next_page`). C-18; product-spec:18. | yes | open |
| O-2 | 1 | Refusing a paged call without `since` breaks current callers (prompt and the account-level ingest skill). C-14, P-03. | yes | closed @ round 1 (D-6) |
| O-3 | 1 | Returning a partial on budget expiry is a CHANGE to ssrf @AC-6; a pre-emptive remaining-time stop could avoid it. C-16. Depends on O-1 (agent-driven paging removes it). | no | open |
| O-4 | 1 | The UI edit form drops `pagination` and silently restores the bug; the post-deploy `manage_signal_source` must carry the real `request_headers`. C-10. | no | closed @ round 1 (D-9; deploy note carried to spec) |
| O-5 | 1 | Feed ordering and `start=` depth are unverified. P-03. Ordering now verified on one live page (D-8); depth still unverified. | no | open |
| O-6 | 1 | Harden `param`, reject bool `page_size`, avoid XML parsing of untrusted bodies, limit amplification. | no | closed @ round 1 (D-3, D-8) |
| O-7 | 1 | `page_size` duplicates the URL's `count`. C-18 DRY. | no | closed @ round 1 (D-4) |
| O-8 | 1 | Migration hygiene: choose config-read over literal defaults; check the 064 gap and in-flight numbers before 066/019; 019 must merge into the template payload (keep `extraction_instructions`, still 4 templates) and its down removes only `pagination`. | no | closed @ round 1 (carried to /sdd-spec as constraints) |
| O-9 | 1 | Spec drift: product-spec Fix Scope says no migrations/keys; no FR list or `@FR-N` tags (C-15); 8-K instructions say 24 h (017:13-14) while runs use 36 h. | no | open |

## Reopen Petitions

<!-- Verdict: dropped (evidence not new — already on record at <ID>) | pending user | user reopened | user declined -->
| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
