# Defect: SEC 8-K source sees only the newest 100 filings of its lookback window

**Recorded**: 2026-12-15
**Severity**: SEV-2
**Impact type**: silent-truncation
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-agent
**Config-only fix possible**: no

## Observed

The weekday signal-ingest run extracts `sec_edgar_8k` with `extract_website_content`, which fetches
`config_json.url` once. That URL is EDGAR's `getcurrent` Atom feed with `count=100`, so each run sees
only the newest 100 entries. A snapshot on 2026-12-12 covered Fri 2026-12-11 4:15 to 5:30 PM ET
(100 entries, 99 unique filings); every 8-K filed earlier in the 36 h lookback was never seen. The
run reports success, so the gap is silent.

## Expected

One extraction returns every 8-K entry whose `<updated>` falls inside the run's lookback window, or
says explicitly that it could not reach the start of the window.

## Reproduction

1. `list_signal_sources()` on staging: `sec_edgar_8k` has `count=100` and `extractor_tool` =
   `extract_website_content`.
2. `extract_website_content(source_slug="sec_edgar_8k")` on a weekday afternoon.
3. Compare the oldest `<updated>` in `raw_text` with the lookback start (now minus 36 h): it is
   hours later.

## Evidence

`services/xstockstrat-agent/app/tools.py:804`
> text = await _fetch_url(url, password=None, headers=request_headers)

`services/xstockstrat-ingest/migrations/016_seed_source_templates.up.sql:9`
> "url": "https://www.sec.gov/cgi-bin/browse-edgar?action=getcurrent&type=8-K&...&count=100&output=atom"

`.claude/skills/form4-enhanced-ingest/scripts/form4_ingest.py:416`
> # feed has no date-range query param, so filtering happens here rather than at fetch time.

## Root cause hypothesis

The `getcurrent` feed caps a page at 100 entries and has no date filter; the tool has no way to
request older pages (`start=` offset), so coverage is bounded by one page. The Form 4 source shares
the cause, but a day of Form 4 runs to thousands of entries, so it needs a different fix and is out
of scope here.

## Confidence

high
