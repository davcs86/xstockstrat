# Product Spec: fix-sec-8k-source

**Type**: bug
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-12-15-sec-8k-feed-sees-only-newest-100-defect.md`
**Severity**: SEV-2
**Created**: 2026-12-15

---

## Problem Statement

Observed: the weekday signal-ingest run extracts `sec_edgar_8k` with `extract_website_content`,
which fetches `config_json.url` once. That URL is EDGAR's `getcurrent` Atom feed with `count=100`,
so each run sees only the newest 100 entries. A snapshot on 2026-12-12 covered Fri 2026-12-11
4:15 to 5:30 PM ET (100 entries, 99 unique filings); every 8-K filed earlier in the 36 h lookback
was never seen, and the run reports success.

Expected: one extraction returns every 8-K entry whose `<updated>` falls inside the run's lookback
window, or says explicitly that it could not reach the start of the window.

## Reproduction Steps

1. `list_signal_sources()` on staging: `sec_edgar_8k` has `count=100` and `extractor_tool` =
   `extract_website_content`.
2. `extract_website_content(source_slug="sec_edgar_8k")` on a weekday afternoon.
3. Compare the oldest `<updated>` in `raw_text` with the lookback start (now minus 36 h): it is
   hours later.

## Root Cause Hypothesis

The `getcurrent` feed caps a page at 100 entries and has no date filter; the tool has no way to
request older pages (`start=` offset), so coverage is bounded by one page.

## Affected Services

xstockstrat-agent

## Fix Scope

- [ ] No proto changes anticipated
- [ ] No database migrations anticipated
- [ ] No config key changes anticipated

(Update after investigation — remove or replace each item as needed)

## Acceptance Criteria

See `acceptance.feature` — the regression scenario(s) that must fail on the buggy behavior and pass
after the fix (Constitution **C-15**). Plus: existing tests pass; affected service(s) smoke-tested on
dev.

## Out of Scope

- Refactoring unrelated to the bug
- Performance improvements unrelated to the fix
- `sec_edgar_form4` coverage: same cause, but a day of Form 4 runs to thousands of entries, so it
  needs a different fix
