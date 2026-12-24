import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import {
  OPPORTUNITIES,
  SCHD_FUNDAMENTALS_UNAVAILABLE_OPPORTUNITY,
  MYSZ_FORMULA_UNREADABLE_OPPORTUNITY,
  MYSZ_FORMULA_UNREADABLE_HELD_OPPORTUNITY,
  MYSZ_EVALUATION_FAILED_OPPORTUNITY,
} from '../fixtures/opportunities';

/**
 * Decide → Opportunities queue (feature 083 + feature 097).
 * Exercises the real analysis.ListOpportunities call chain (browser analysisClient → insights
 * BFF → mock backend on 9092) against the OPPORTUNITIES fixture: ranked conviction cards, action
 * tags, the "N/M conditions" render, source-chip filtering, and the min-conviction slider.
 *
 * feature 097: snooze/dismiss are now server-persisted (SetOpportunityAction against the stable
 * opportunityKey). The persistence test intercepts ListOpportunities + SetOpportunityAction with
 * per-page `page.route()` state (the watchlistMock.ts pattern) — a per-test stateful mock the
 * shared backend can't provide under Playwright `fullyParallel` without cross-worker pollution.
 */

/**
 * Connect-JSON serialization of a fixture opportunity. The well-known `google.protobuf.Timestamp`
 * encodes as an RFC3339 **string** in Connect-JSON (not a `{seconds, nanos}` object) — sending the
 * object shape makes the browser client fail to parse the whole response.
 */
const toJson = (o: (typeof OPPORTUNITIES)[number]) => ({
  ...o,
  validUntil: new Date(Number(o.validUntil.seconds) * 1000).toISOString(),
});

// feature 190 — Connect-JSON encodes an enum as its NAME string (or omits the 0 default); normalize.
const MARKERS = ['watchlist', 'position', 'denied'];
const ACTION_NAME_TO_NUM: Record<string, number> = {
  OPPORTUNITY_ACTION_TAG_ENTER: 1,
  OPPORTUNITY_ACTION_TAG_ADD: 2,
  OPPORTUNITY_ACTION_TAG_REDUCE: 3,
};
const actionNum = (v: unknown): number =>
  typeof v === 'number' ? v : (ACTION_NAME_TO_NUM[String(v)] ?? 0);
const isExpirySort = (v: unknown): boolean => v === 2 || v === 'OPPORTUNITY_SORT_EXPIRY';
const expirySec = (o: (typeof OPPORTUNITIES)[number]): number =>
  o.validUntil?.seconds ? Number(o.validUntil.seconds) : Infinity;

/** Per-page stateful mock of ListOpportunities + SetOpportunityAction (isolated, survives reload).
 * feature 190 — applies the server-side filters/sort + emits the facet (the client no longer filters). */
async function mockOpportunities(page: Page): Promise<void> {
  const hidden = new Set<string>();
  await page.route('**/xstockstrat.analysis.v1.AnalysisService/ListOpportunities', (route) => {
    const req = JSON.parse(route.request().postData() ?? '{}');
    const min = Number(req.minConviction ?? 0);
    const reqSources: string[] = req.sources ?? [];
    const action = actionNum(req.actionFilter);
    const expiry = isExpirySort(req.sort);
    const visible = OPPORTUNITIES.filter((o) => !hidden.has(o.opportunityKey));
    const rows = visible.filter(
      (o) =>
        // muted/unavailable exempt from the CONVICTION floor only; source/action apply to all.
        (o.muted || o.dataUnavailable || o.conviction >= min) &&
        (reqSources.length === 0 || reqSources.includes(o.source)) &&
        (action === 0 || o.action === action),
    );
    // symbol-grouped sort mirroring the server ORDER BY (group by best member; rows contiguous).
    const key = (sym: string) =>
      expiry
        ? Math.min(...rows.filter((o) => o.symbol === sym).map(expirySec))
        : -Math.max(...rows.filter((o) => o.symbol === sym).map((o) => o.conviction));
    const sorted = [...rows].sort(
      (a, b) =>
        key(a.symbol) - key(b.symbol) ||
        a.symbol.localeCompare(b.symbol) ||
        (expiry ? expirySec(a) - expirySec(b) : b.conviction - a.conviction),
    );
    // facet — distinct real sources over the non-hidden queue, marker/empty excluded, filter-independent.
    const availableSources = [
      ...new Set(visible.map((o) => o.source).filter((s) => s && !MARKERS.includes(s))),
    ].sort();
    return route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ opportunities: sorted.map(toJson), availableSources }),
    });
  });
  await page.route('**/xstockstrat.analysis.v1.AnalysisService/SetOpportunityAction', (route) => {
    const req = JSON.parse(route.request().postData() ?? '{}');
    // Connect-JSON encodes an enum field as its NAME string (not the number), so accept both
    // forms. SNOOZE / DISMISS hide the row on subsequent reads; TAKE leaves it visible.
    const a = req.action;
    const hides =
      a === 1 || a === 2 || a === 'OPPORTUNITY_ACTION_SNOOZE' || a === 'OPPORTUNITY_ACTION_DISMISS';
    if (hides) hidden.add(req.opportunityKey);
    return route.fulfill({ status: 200, contentType: 'application/json', body: '{}' });
  });
}

/** feature 187 — conviction-grouped unique-symbol order (mirrors the server ORDER BY and the default
 * mock's sort: groups ordered by descending best conviction, ties alphabetical). The paginating mock
 * and its page-boundary assertions both derive from this, so they stay in lock-step even if the
 * fixture changes. */
function convictionGroupedSymbols(): string[] {
  const symbols = [...new Set(OPPORTUNITIES.map((o) => o.symbol))];
  const best = (sym: string) =>
    Math.max(...OPPORTUNITIES.filter((o) => o.symbol === sym).map((o) => o.conviction));
  return symbols.sort((a, b) => best(b) - best(a) || a.localeCompare(b));
}

/** feature 187 — a paginating ListOpportunities mock. The hook hard-codes `page.pageSize: 50`, so a
 * page boundary can never arrive from the request size; this per-test override imposes its own
 * boundary of `groupsPerPage` symbol groups, keyed off the `page.pageToken` offset, and emits
 * `page.nextPageToken` until the final page. Deliberately NOT a change to the shared `mock-backend.ts`
 * handler — that handler must stay single-page (it feeds the copilot/mobile-overflow specs). */
async function mockOpportunitiesPaged(page: Page, groupsPerPage: number): Promise<void> {
  const order = convictionGroupedSymbols();
  const availableSources = [
    ...new Set(OPPORTUNITIES.map((o) => o.source).filter((s) => s && !MARKERS.includes(s))),
  ].sort();
  await page.route('**/xstockstrat.analysis.v1.AnalysisService/ListOpportunities', (route) => {
    const req = JSON.parse(route.request().postData() ?? '{}');
    const offset = Number(req.page?.pageToken || 0);
    const pageSyms = order.slice(offset, offset + groupsPerPage);
    const rows = OPPORTUNITIES.filter((o) => pageSyms.includes(o.symbol)).sort(
      (a, b) => order.indexOf(a.symbol) - order.indexOf(b.symbol) || b.conviction - a.conviction,
    );
    const nextOffset = offset + groupsPerPage;
    const nextPageToken = nextOffset < order.length ? String(nextOffset) : '';
    return route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        opportunities: rows.map(toJson),
        availableSources,
        page: { nextPageToken },
      }),
    });
  });
}

// feature 190 — the source filter is a multi-select dropdown (was a ToggleGroup pill row).
async function selectSource(page: Page, name: string): Promise<void> {
  await page.getByRole('button', { name: 'source filter' }).click();
  await page.getByRole('menuitemcheckbox', { name, exact: true }).click();
  await page.keyboard.press('Escape'); // checkbox items keep the menu open (multi-select)
}
async function clearSources(page: Page): Promise<void> {
  await page.getByRole('button', { name: 'source filter' }).click();
  await page.getByRole('menuitem', { name: 'All sources' }).click(); // resets, closes the menu
}

test.describe('Opportunities queue', () => {
  const card = (page: Page, sym: string) =>
    page.getByTestId('opportunity-card').filter({ hasText: sym });

  test.beforeEach(async ({ page }) => {
    await addAuthCookie(page);
    await mockOpportunities(page);
    await page.goto('/insights/opportunities');
    await expect(card(page, 'AAPL')).toBeVisible({ timeout: 8000 });
  });

  test('renders ranked cards with action tags, real readiness, and strategy', async ({ page }) => {
    for (const sym of ['AAPL', 'MSFT', 'TSLA', 'NVDA']) {
      await expect(card(page, sym)).toBeVisible();
    }
    // Action tags from the OpportunityActionTag render map — scoped to the visible desktop cards.
    await expect(card(page, 'AAPL').getByText('Enter', { exact: true })).toBeVisible();
    await expect(card(page, 'MSFT').getByText('Add', { exact: true })).toBeVisible();
    await expect(card(page, 'TSLA').getByText('Reduce', { exact: true })).toBeVisible();
    // feature 097: an attributed row carries REAL passing/total (4/5) and its strategyId — not 0/0.
    await expect(card(page, 'AAPL').getByText('4/5')).toBeVisible();
    await expect(card(page, 'AAPL').getByText('strat-001')).toBeVisible();
  });

  test('min-conviction slider filters low-conviction cards', async ({ page }) => {
    await page.getByLabel('Minimum conviction').fill('80');
    await expect(card(page, 'AAPL')).toBeVisible(); // 0.90
    await expect(card(page, 'NVDA')).toBeVisible(); // 0.85
    await expect(card(page, 'MSFT')).toBeHidden(); // 0.75 filtered
    await expect(card(page, 'TSLA')).toBeHidden(); // 0.60 filtered
  });

  test('source dropdown narrows the queue to one source', async ({ page }) => {
    await selectSource(page, 'marketwatch');
    await expect(card(page, 'MSFT')).toBeVisible();
    await expect(card(page, 'AAPL')).toBeHidden();
  });

  test.describe('Row menu confirm flow (feature 350)', () => {
    test('@AC-7 ticking a source keeps the filter menu open', async ({ page }) => {
      await page.getByRole('button', { name: 'source filter' }).click();
      const source = page.getByRole('menuitemcheckbox', { name: 'marketwatch', exact: true });
      await source.click();

      await expect(page.getByRole('menu')).toBeVisible();
      await expect(source).toBeChecked();
      await page.keyboard.press('Escape');
    });
  });

  test('feature 132: a muted row renders muted, has no Snooze/Dismiss, and links to the deny editor', async ({
    page,
  }) => {
    const amd = card(page, 'AMD');
    await expect(amd).toBeVisible();
    await expect(amd).toHaveAttribute('data-muted', 'true');
    await expect(page.getByTestId('muted-badge-AMD')).toBeVisible();
    // Action buttons are suppressed; only a "Manage deny list" link remains.
    await expect(page.getByTestId('snooze-AMD')).toHaveCount(0);
    await expect(page.getByTestId('dismiss-AMD')).toHaveCount(0);
    await expect(page.getByTestId('manage-deny-AMD')).toBeVisible();
  });

  test('feature 132: a muted 0/0 row survives the min-conviction filter', async ({ page }) => {
    await page.getByLabel('Minimum conviction').fill('80');
    await expect(card(page, 'MSFT')).toBeHidden(); // 0.75 — filtered out
    // GME is a muted, conviction-0 placeholder — it must NOT vanish behind the floor.
    await expect(card(page, 'GME')).toBeVisible();
    await expect(page.getByTestId('muted-badge-GME')).toBeVisible();
  });

  test('Snooze persists server-side across a reload', async ({ page }) => {
    await expect(card(page, 'AAPL')).toBeVisible();
    await page.getByTestId('snooze-AAPL').click();
    await expect(card(page, 'AAPL')).toBeHidden(); // dropped after the invalidated refetch
    await expect(card(page, 'NVDA')).toBeVisible(); // other cards remain
    // The disposition is server-persisted (SetOpportunityAction), not transient client state:
    // a full reload re-fetches and AAPL is still gone.
    await page.reload();
    await expect(card(page, 'NVDA')).toBeVisible({ timeout: 8000 });
    await expect(card(page, 'AAPL')).toBeHidden();
  });

  test('@AC-5 a failed Snooze shows an error', async ({ page }) => {
    await page.route('**/xstockstrat.analysis.v1.AnalysisService/SetOpportunityAction', (route) =>
      route.fulfill({
        status: 503,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'unavailable', message: 'opportunity action unavailable' }),
      }),
    );
    await page.getByTestId(`snooze-${OPPORTUNITIES[0].symbol}`).click();
    await expect(
      page.getByRole('alert').filter({ hasText: 'opportunity action unavailable' }),
    ).toBeVisible();
  });

  test('Dismiss persists server-side across a reload', async ({ page }) => {
    await page.getByTestId('dismiss-MSFT').click();
    await expect(card(page, 'MSFT')).toBeHidden();
    await page.reload();
    await expect(card(page, 'AAPL')).toBeVisible({ timeout: 8000 });
    await expect(card(page, 'MSFT')).toBeHidden();
  });

  test('each card shows its source as a Badge (FR-7)', async ({ page }) => {
    await expect(card(page, 'MSFT').getByText('marketwatch')).toBeVisible();
  });

  test('the source dropdown trigger reflects the selection count (FR-8)', async ({ page }) => {
    const trigger = page.getByRole('button', { name: 'source filter' });
    await expect(trigger).toHaveText(/All sources/);
    await selectSource(page, 'marketwatch');
    await expect(trigger).toHaveText(/1 source/);
    await clearSources(page);
    await expect(trigger).toHaveText(/All sources/);
  });

  // feature 155 (FR-1, AC-3) — every listed opportunity is in the ranked queue, so its card carries
  // the shared in-queue cue (icon + info color + text) — the same IN_QUEUE_CUE the Watchlists panel
  // renders (Step 4 asserts the watchlists half).
  test('an in-queue card shows the shared in-queue cue icon (AC-3)', async ({ page }) => {
    const badge = card(page, 'CAPR').getByTestId('opportunity-in-queue');
    await expect(badge).toBeVisible();
    await expect(badge).toHaveText('in queue');
    await expect(badge.locator('svg')).toHaveAttribute('aria-hidden', 'true');
  });

  // feature 155/190 (FR-5) — the source filter reflects and applies the current selection.
  // Re-pointed off 'watchlist' (a structural marker excluded from the server facet) to a real source.
  test('selecting a source narrows the queue immediately (AC-11)', async ({ page }) => {
    await selectSource(page, 'dividendology');
    await expect(card(page, 'TSLA')).toBeVisible(); // TSLA is the dividendology-sourced symbol
    await expect(card(page, 'AAPL')).toBeHidden(); // unusual_whales — filtered out
  });

  // AC-12 — the effective-source intersection RED (design.md FIX D, ledger 074/080): the refetch is
  // driven IN PLACE by the Snooze mutation's ['opportunities'] invalidation, NEVER page.reload()
  // (a reload remounts and resets activeSources, so the stuck state could never form → vacuous green).
  test('a source that vanishes on an in-place refetch does not strand the queue (AC-12)', async ({
    page,
  }) => {
    // marketwatch has exactly one row (MSFT). Select it → only MSFT remains.
    await selectSource(page, 'marketwatch');
    await expect(card(page, 'MSFT')).toBeVisible();
    await expect(card(page, 'AAPL')).toBeHidden();
    // Snooze MSFT → the mutation invalidates ['opportunities'] and refetches IN PLACE (no reload);
    // MSFT is now hidden, so 'marketwatch' vanishes from the server facet while activeSources holds it.
    await page.getByTestId('snooze-MSFT').click();
    // The effectiveSources = activeSources ∩ availableSources intersection drops the orphaned source
    // → the request sends [] → the server returns the remaining rows (no strand, feature 190 @AC-12).
    await expect(card(page, 'AAPL')).toBeVisible({ timeout: 8000 });
    await expect(page.getByRole('button', { name: 'source filter' })).toHaveText(/All sources/);
    // 'marketwatch' is no longer offered in the dropdown (dropped from the server facet).
    await page.getByRole('button', { name: 'source filter' }).click();
    await expect(
      page.getByRole('menuitemcheckbox', { name: 'marketwatch', exact: true }),
    ).toHaveCount(0);
  });

  // feature 190 (@AC-6/@AC-7) — the action filter is applied server-side.
  test('the action filter narrows to a single action (AC-6/AC-7)', async ({ page }) => {
    await expect(card(page, 'AAPL')).toBeVisible(); // ENTER
    await expect(card(page, 'TSLA')).toBeVisible(); // REDUCE
    await page.getByLabel('action filter').selectOption({ label: 'Reduce' });
    await expect(card(page, 'TSLA')).toBeVisible();
    await expect(card(page, 'AAPL')).toBeHidden(); // ENTER filtered out server-side
  });

  // feature 190 (@AC-11) — the source facet is independent of the active filters, so the chip menu
  // stays complete even when a floor + source selection reduce the queue to nothing.
  test('the source facet stays complete under an active floor + source filter (AC-11)', async ({
    page,
  }) => {
    await page.getByLabel('Minimum conviction').fill('80');
    await selectSource(page, 'marketwatch'); // MSFT (0.75) is below the floor → empty result
    await page.getByRole('button', { name: 'source filter' }).click();
    // The facet lists every real source in the queue regardless of the active floor/source filter.
    for (const s of ['dividendology', 'marketwatch', 'unusual_whales']) {
      await expect(page.getByRole('menuitemcheckbox', { name: s, exact: true })).toBeVisible();
    }
  });

  // feature 190 (@AC-10) — conviction sort (the default) orders symbol groups by best conviction;
  // the client renders the server order directly (no client re-sort, @AC-15).
  test('conviction sort orders symbol groups by best conviction (AC-10/AC-15)', async ({
    page,
  }) => {
    const texts = await page.getByTestId('opportunity-card').allInnerTexts();
    const idx = (sym: string) => texts.findIndex((t) => t.includes(sym));
    expect(idx('AAPL')).toBeGreaterThanOrEqual(0); // 0.90
    expect(idx('AAPL')).toBeLessThan(idx('TSLA')); // 0.90 group precedes the 0.60 group
  });

  // feature 200 — symbol_score sort + group-header render.
  test('feature 200: symbol-score sort orders groups by server symbol_score and renders the header value (AC-8)', async ({
    page,
  }) => {
    // The symbol-score value is NOT shown under the default (conviction) sort.
    await expect(card(page, 'AAPL').getByTestId('symbol-score-AAPL')).toHaveCount(0);

    await page.getByLabel('sort', { exact: true }).selectOption({ label: 'Sort · Symbol score' });

    // Server-returned order (symbol_score DESC NULLS LAST): AAPL (1.2) group precedes MSFT (1.0);
    // the client renders the server order and never re-sorts locally (@AC-8/@AC-15).
    const texts = await page.getByTestId('opportunity-card').allInnerTexts();
    const idx = (sym: string) => texts.findIndex((t) => t.includes(sym));
    expect(idx('AAPL')).toBeGreaterThanOrEqual(0);
    expect(idx('AAPL')).toBeLessThan(idx('MSFT'));

    // The group header shows the plain 3-decimal symbol_score only under this sort.
    await expect(card(page, 'AAPL').getByTestId('symbol-score-AAPL')).toHaveText('1.200');
    await expect(card(page, 'MSFT').getByTestId('symbol-score-MSFT')).toHaveText('1.000');
    // A symbol with no symbol_score renders the em-dash (NULLS-LAST group).
    await expect(card(page, 'TSLA').getByTestId('symbol-score-TSLA')).toHaveText('—');
  });

  // feature 095/188 — live-market enrichment on the queue card.
  test('the CAPR card shows live price, change%, previous day OHLC, and a condition chip', async ({
    page,
  }) => {
    const capr = card(page, 'CAPR');
    // AC-1 (f095) — live price from the enriched Opportunity.
    await expect(capr.getByTestId('opp-live-price-CAPR').first()).toHaveText('$12.34');
    await expect(capr.getByTestId('opp-change-CAPR').first()).toContainText('%');
    // AC-1 (f188) — OHLC text block with date and four price labels.
    const ohlc = capr.getByTestId('opp-ohlc-CAPR').first();
    await expect(ohlc).toBeVisible();
    await expect(ohlc).toContainText('O $');
    await expect(ohlc).toContainText('H $');
    await expect(ohlc).toContainText('L $');
    await expect(ohlc).toContainText('C $');
    // No sparkline bar chart (feature 188 — replaced by OHLC text).
    await expect(capr.locator('[aria-hidden] > span')).toHaveCount(0);
    // AC-5 (f095) — the blocking-condition chip.
    await expect(capr.getByTestId('opp-condition-CAPR')).toBeVisible();
  });

  test('a symbol with no live quote omits the price stat (AC-11)', async ({ page }) => {
    // AAPL carries no enrichment fields → the live-price stat is omitted, never fabricated.
    await expect(card(page, 'AAPL').getByTestId('opp-live-price-AAPL')).toHaveCount(0);
  });

  // feature 185 FR-2 (@AC-3) — a data-unavailable row renders an explicit "unavailable" cue via the
  // shared C-17 primitives, never a "quiet" 0/0 verdict.
  test('feature 185: a data-unavailable row shows an explicit unavailable cue, not a quiet 0/0', async ({
    page,
  }) => {
    await expect(card(page, 'PLTR')).toBeVisible();
    const cue = page.getByTestId('opportunity-unavailable-PLTR');
    await expect(cue).toBeVisible();
    await expect(cue).toContainText('unavailable');
    await expect(card(page, 'PLTR').getByText('no conditions')).toHaveCount(0); // not a quiet verdict
  });

  test('feature 185: a data-unavailable row survives the min-conviction floor', async ({
    page,
  }) => {
    await page.getByLabel('Minimum conviction').fill('80');
    await expect(card(page, 'MSFT')).toBeHidden(); // 0.75 — filtered out
    // PLTR is a data-unavailable, conviction-0 row — it must NOT vanish behind the floor.
    await expect(card(page, 'PLTR')).toBeVisible();
    await expect(page.getByTestId('opportunity-unavailable-PLTR')).toBeVisible();
  });

  // feature 199 — composite_score render on the queue card.
  // feature 221 supersedes 199 @AC-8's scoreColor clause (C-16 CHANGE): centred diverging bands.
  test('feature 221: the composite renders muted near neutral and coloured on the tails (AC-1/AC-2)', async ({
    page,
  }) => {
    const cell = card(page, 'AAPL').getByTestId('opp-composite-AAPL').first();
    await expect(cell).toHaveText('0.732');
    await expect(cell).toHaveClass(/text-buy/); // 0.732 > 0.58 → positive tail
    const msft = card(page, 'MSFT').getByTestId('opp-composite-MSFT').first();
    await expect(msft).toHaveText('0.512');
    await expect(msft).toHaveClass(/text-muted-foreground/); // within ±0.08 of 0.5 → neutral
    await expect(msft).not.toHaveClass(/text-destructive/);
  });

  test('feature 199: server order is authoritative — the composite cell never re-sorts the queue (AC-8)', async ({
    page,
  }) => {
    // AAPL precedes MSFT on the server-returned order; rendering a composite must not re-sort.
    const texts = await page.getByTestId('opportunity-card').allInnerTexts();
    const idx = (sym: string) => texts.findIndex((t) => t.includes(sym));
    expect(idx('AAPL')).toBeLessThan(idx('MSFT'));
  });

  test('feature 199: a NULL/data-unavailable composite renders an em-dash, never 0.000 (AC-11)', async ({
    page,
  }) => {
    // PLTR is data-unavailable (no composite) and TSLA simply has none → em-dash on both.
    await expect(card(page, 'PLTR').getByTestId('opp-composite-PLTR').first()).toHaveText('—');
    await expect(card(page, 'TSLA').getByTestId('opp-composite-TSLA').first()).toHaveText('—');
    await expect(card(page, 'PLTR').getByText('0.000')).toHaveCount(0);
  });

  // feature 187 (@AC-5) — a queue that fits in one page shows every row and NO Load More control.
  // The default mock returns no page.nextPageToken, so hasNextPage is false. Characterization guard
  // on the shipped hasNextPage gate (page.tsx:367) — no spurious button on a single-page queue.
  test('feature 187: a single-page queue shows no Load More control (AC-5)', async ({ page }) => {
    await expect(card(page, 'AAPL')).toBeVisible();
    await expect(page.getByTestId('load-more-opportunities')).toHaveCount(0);
  });

  // feature 187 (@AC-8) — the headline stat grid (Actionable now / Expiring < 90m / Exit-trim flags /
  // Fresh entries / Deployable) was removed with the pagination conversion (its tiles counted only
  // loaded pages). Regression guard against the grid ever returning.
  test('feature 187: the headline stat grid is gone (AC-8)', async ({ page }) => {
    await expect(card(page, 'AAPL')).toBeVisible();
    await expect(
      page.getByText(
        /Actionable now|Expiring < 90m|Exit \/ [Tt]rim flags|Fresh entries|Deployable/,
      ),
    ).toHaveCount(0);
  });

  // feature 187 (@AC-2) — Load More progressively retrieves the next page (manual, no auto-drain).
  // A per-test paginating mock splits the conviction-grouped queue into exactly two pages; page-2
  // symbols stay hidden until Load More is clicked.
  test('feature 187: Load More appends the next page (AC-2)', async ({ page }) => {
    const order = convictionGroupedSymbols();
    const gpp = Math.ceil(order.length / 2); // exactly two pages
    const page1First = order[0];
    const page2First = order[gpp];
    await mockOpportunitiesPaged(page, gpp);
    await page.reload();

    // Page 1 only: a page-1 symbol renders, a page-2 symbol does not, and Load More is offered.
    await expect(card(page, page1First)).toBeVisible({ timeout: 8000 });
    await expect(card(page, page2First)).toHaveCount(0);
    const loadMore = page.getByTestId('load-more-opportunities');
    await expect(loadMore).toBeVisible();

    // Load More appends page 2 in place: the page-2 symbol appears, page-1 rows are retained, and
    // the button disappears on the final page (empty nextPageToken).
    await loadMore.click();
    await expect(card(page, page2First)).toBeVisible({ timeout: 8000 });
    await expect(card(page, page1First)).toBeVisible(); // page 1 not reset
    await expect(page.getByTestId('load-more-opportunities')).toHaveCount(0);
  });

  // feature 187 (@AC-3) — the 15s poll refetches ALL loaded pages, so a background refetch after
  // Load More must not drop page 2. Driven with page.clock (never lower refetchInterval — product
  // code). Regression guard on useOpportunities' refetchInterval:15_000 over the infinite query.
  test('feature 187: the 15s poll keeps all loaded pages (AC-3)', async ({ page }) => {
    const order = convictionGroupedSymbols();
    const gpp = Math.ceil(order.length / 2);
    const page2First = order[gpp];
    await page.clock.install();
    await mockOpportunitiesPaged(page, gpp);
    await page.reload();

    await expect(card(page, order[0])).toBeVisible({ timeout: 8000 });
    await page.getByTestId('load-more-opportunities').click();
    await expect(card(page, page2First)).toBeVisible({ timeout: 8000 });

    // Advance past the 15s interval — v5 infinite refetch re-fetches page 1 AND page 2.
    const refetch = page.waitForResponse(
      '**/xstockstrat.analysis.v1.AnalysisService/ListOpportunities',
    );
    await page.clock.fastForward('00:16');
    await refetch;

    // Page 2 survives the refetch — the loaded pages are not dropped back to page 1.
    await expect(card(page, page2First)).toBeVisible();
  });

  // feature 185 FR-4 — cold "computing", terminal "compute-failed", and the legitimately-empty
  // distinctness, driven by a per-test ListOpportunities response shape (LIFO route precedence).
  const routeList = (page: Page, body: object) =>
    page.route('**/xstockstrat.analysis.v1.AnalysisService/ListOpportunities', (route) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) }),
    );

  test('feature 185: a cold queue renders a computing state (FR-4 @AC-6)', async ({ page }) => {
    await routeList(page, { opportunities: [], computing: true });
    await page.reload();
    await expect(page.getByTestId('opportunities-computing-desktop')).toBeVisible({
      timeout: 8000,
    });
    await expect(page.locator('[data-slot="empty-state"]')).toHaveCount(0); // not the plain empty state
  });

  test('feature 185: a persistently-failed compute renders a terminal error (FR-4 @AC-7)', async ({
    page,
  }) => {
    await routeList(page, { opportunities: [], computeFailed: true });
    await page.reload();
    await expect(page.getByTestId('opportunities-compute-failed-desktop')).toBeVisible({
      timeout: 8000,
    });
  });

  test('feature 185: a legitimately-empty universe shows the plain empty state, not computing (FR-4 distinctness)', async ({
    page,
  }) => {
    await routeList(page, { opportunities: [] });
    await page.reload();
    await expect(page.getByText('No opportunities match the filter').last()).toBeVisible({
      timeout: 8000,
    });
    await expect(page.getByTestId('opportunities-computing-desktop')).toHaveCount(0);
    await expect(page.getByTestId('opportunities-compute-failed-desktop')).toHaveCount(0);
  });
});

// feature 155 (FR-4) — a phone shows the same cards as a wide window (feature 391: one markup at every
// width), so the grouping and the strategy/source/expiry tags are asserted on them.
test.describe('Opportunities mobile parity (feature 155)', () => {
  test.use({ viewport: { width: 375, height: 800 } });

  test.beforeEach(async ({ page }) => {
    await addAuthCookie(page);
    await mockOpportunities(page);
    await page.goto('/insights/opportunities');
    await expect(page.getByTestId('opportunity-card').first()).toBeVisible({ timeout: 8000 });
  });

  const caprCard = (page: Page) => page.getByTestId('opportunity-card').filter({ hasText: 'CAPR' });

  test('AC-9: groups a multi-strategy symbol into one mobile card', async ({ page }) => {
    const group = caprCard(page);
    await expect(group).toBeVisible();
    // Both CAPR signals live inside the ONE grouped card — not two separate top-level rows.
    await expect(group).toContainText('2 signals');
    // Exact match — the caption "Momentum building" also contains "momentum".
    await expect(group.getByText('quality-dip-buy', { exact: true })).toBeVisible();
    await expect(group.getByText('momentum', { exact: true })).toBeVisible();
  });

  test('AC-10: mobile signal shows strategy id, source chip, and expiry', async ({ page }) => {
    const group = caprCard(page);
    const capr = OPPORTUNITIES.find((o) => o.symbol === 'CAPR')!;
    const expiry = new Date(Number(capr.validUntil.seconds) * 1000).toTimeString().slice(0, 5);
    await expect(group.getByText('quality-dip-buy', { exact: true })).toBeVisible(); // strategy id tag
    await expect(group.getByText('watchlist', { exact: true }).first()).toBeVisible(); // source chip
    await expect(group.getByText(`expires ${expiry}`).first()).toBeVisible(); // expiry tag
  });

  // feature 188 — previous-day OHLC visible in mobile card header, underneath the symbol name.
  test('feature 188: mobile card shows previous-day OHLC block', async ({ page }) => {
    const ohlc = page.getByTestId('opp-ohlc-CAPR').first();
    await expect(ohlc).toBeVisible();
    await expect(ohlc).toContainText('O $');
    await expect(ohlc).toContainText('H $');
    await expect(ohlc).toContainText('L $');
    await expect(ohlc).toContainText('C $');
  });

  // feature 185 FR-2 — the mobile companion row also renders the explicit unavailable cue (not 0/0).
  test('feature 185: a data-unavailable row shows the mobile unavailable cue', async ({ page }) => {
    await expect(page.getByTestId('opportunity-unavailable-PLTR')).toBeVisible();
  });
});

// feature 213 — CopilotRail must share the Opportunities page-1 query cache instead of issuing a
// second ListOpportunities RPC with a different sort. This block sets up its own counting mock
// BEFORE navigating (the shared beforeEach above navigates), so it observes the initial fan-out.
test.describe('Opportunities — single page-1 ListOpportunities RPC (feature 213 @AC-1)', () => {
  test('CopilotRail shares the page-1 cache: exactly one ListOpportunities RPC on load', async ({
    page,
  }) => {
    await addAuthCookie(page);
    // Working data mock (registered first).
    await mockOpportunities(page);
    // Counting shim registered last → runs first (Playwright LIFO); records each request's sort,
    // then falls back to the data mock so the page still renders. CopilotRail's useOpportunities
    // runs on every route (its hook is above the `showCopilot` guard) and is mounted globally in
    // PlatformHeader, so a page-1 sort mismatch surfaces here as a second RPC.
    const sorts: string[] = [];
    await page.route('**/xstockstrat.analysis.v1.AnalysisService/ListOpportunities', (route) => {
      const req = JSON.parse(route.request().postData() ?? '{}');
      // sort=UNSPECIFIED (0) is omitted from Connect-JSON, so an absent field means the pre-fix
      // CopilotRail default; a present CONVICTION means the page's key.
      sorts.push(String(req.sort ?? 'OPPORTUNITY_SORT_UNSPECIFIED'));
      return route.fallback();
    });
    await page.goto('/insights/opportunities');
    await expect(page.getByTestId('opportunity-card').filter({ hasText: 'AAPL' })).toBeVisible({
      timeout: 8000,
    });
    // Both the page hook and CopilotRail's hook mount together; let any second-key fetch fire. The
    // 15s refetch poll is far off, so this count is the initial page-1 fan-out.
    await page.waitForTimeout(1500);
    // Post-fix: exactly one page-1 read (both consumers share the CONVICTION-sorted key). Pre-fix:
    // two (page CONVICTION + CopilotRail UNSPECIFIED).
    expect(sorts).toHaveLength(1);
  });
});

// The OHLC strip must be ONE BatchGetBars for every row, never a per-row GetBars fan-out: a
// page-sized GetBars burst starves marketdata's DB pool and 504s the Symbol page's chart.
test.describe('Opportunities — OHLC strip is a single batched bars read', () => {
  test('one BatchGetBars and zero GetBars on load, and the CAPR OHLC still renders', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockOpportunities(page);
    const calls = { batch: 0, single: 0 };
    page.on('request', (req) => {
      const url = req.url();
      if (url.endsWith('/xstockstrat.marketdata.v1.MarketDataService/BatchGetBars')) calls.batch++;
      if (url.endsWith('/xstockstrat.marketdata.v1.MarketDataService/GetBars')) calls.single++;
    });
    await page.goto('/insights/opportunities');
    const ohlc = page
      .getByTestId('opportunity-card')
      .filter({ hasText: 'CAPR' })
      .getByTestId('opp-ohlc-CAPR')
      .first();
    await expect(ohlc).toBeVisible({ timeout: 8000 });
    await expect(ohlc).toContainText('C $');
    expect(calls.batch).toBe(1);
    expect(calls.single).toBe(0);
  });
});

// @AC-4 (feature 215): the skip row is appended to the queue fixture by route, never added to it.
async function routeWithSkipRow(page: Page): Promise<void> {
  const skip = SCHD_FUNDAMENTALS_UNAVAILABLE_OPPORTUNITY;
  await page.route('**/xstockstrat.analysis.v1.AnalysisService/ListOpportunities', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        opportunities: [
          ...OPPORTUNITIES.map(toJson),
          { ...skip, validUntil: new Date(Number(skip.validUntil.seconds) * 1000).toISOString() },
        ],
        availableSources: [],
      }),
    }),
  );
}

test.describe('Opportunities — fundamentals skip row (feature 215)', () => {
  test('@AC-4: the skip row shows the ETF badge and no act buttons', async ({ page }) => {
    await addAuthCookie(page);
    await routeWithSkipRow(page);
    await page.goto('/insights/opportunities');

    const badge = page.getByTestId('fundamentals-unavailable-SCHD');
    await expect(badge).toBeVisible({ timeout: 15000 });
    await expect(badge).toHaveText('Fundamentals unavailable (ETF)');
    await expect(page.getByTestId('snooze-SCHD')).toHaveCount(0);
    await expect(page.getByTestId('dismiss-SCHD')).toHaveCount(0);
  });
});

test.describe('Opportunities — fundamentals skip row, mobile (feature 215)', () => {
  test.use({ viewport: { width: 375, height: 800 } });

  test('@AC-4: the mobile skip row shows the ETF badge', async ({ page }) => {
    await addAuthCookie(page);
    await routeWithSkipRow(page);
    await page.goto('/insights/opportunities');

    const badge = page.getByTestId('fundamentals-unavailable-SCHD');
    await expect(badge).toBeVisible({ timeout: 15000 });
    await expect(badge).toHaveText('Fundamentals unavailable (ETF)');
  });
});

// @AC-7/@AC-27 (feature 289): the unreadable row is appended by route, never added to OPPORTUNITIES.
// The route applies the conviction floor so the row's exemption is exercised, as the backend does.
async function routeWithUnreadableRow(
  page: Page,
  row: typeof MYSZ_FORMULA_UNREADABLE_OPPORTUNITY,
): Promise<void> {
  await page.route('**/xstockstrat.analysis.v1.AnalysisService/ListOpportunities', (route) => {
    const min = Number(JSON.parse(route.request().postData() ?? '{}').minConviction ?? 0);
    const queue = OPPORTUNITIES.filter((o) => o.muted || o.dataUnavailable || o.conviction >= min);
    return route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        opportunities: [
          ...queue.map(toJson),
          { ...row, validUntil: new Date(Number(row.validUntil.seconds) * 1000).toISOString() },
        ],
        availableSources: [],
      }),
    });
  });
}

test.describe('Opportunities — formula not readable (feature 289)', () => {
  const card = (page: Page) => page.getByTestId('opportunity-card').filter({ hasText: 'MYSZ' });

  test('@AC-7: the unreadable row shows its own cue, not unavailable or a 0/0 verdict', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await routeWithUnreadableRow(page, MYSZ_FORMULA_UNREADABLE_OPPORTUNITY);
    await page.goto('/insights/opportunities');

    const cue = page.getByTestId('opportunity-formula-unreadable-MYSZ');
    await expect(cue).toBeVisible({ timeout: 15000 });
    await expect(cue).toContainText('formula not readable');
    await expect(cue).toHaveAttribute('aria-label', 'Formula not readable for MYSZ');
    await expect(page.getByTestId('opportunity-unavailable-MYSZ')).toHaveCount(0);
    await expect(card(page).getByText('0/0')).toHaveCount(0);
    await expect(card(page).getByText('no conditions')).toHaveCount(0);
    await expect(page.getByTestId('snooze-MYSZ')).toHaveCount(0); // non-held: not actionable
  });

  test('@AC-7: the unreadable row survives a raised min-conviction floor', async ({ page }) => {
    await addAuthCookie(page);
    await routeWithUnreadableRow(page, MYSZ_FORMULA_UNREADABLE_OPPORTUNITY);
    await page.goto('/insights/opportunities');
    await expect(page.getByTestId('opportunity-formula-unreadable-MYSZ')).toBeVisible({
      timeout: 15000,
    });

    await page.getByLabel('Minimum conviction').fill('80');
    await expect(page.getByTestId('opportunity-card').filter({ hasText: 'MSFT' })).toBeHidden();
    await expect(page.getByTestId('opportunity-formula-unreadable-MYSZ')).toBeVisible();
  });

  test('@AC-27: a held REDUCE row shows the Reduce badge and the formula-not-readable cue', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await routeWithUnreadableRow(page, MYSZ_FORMULA_UNREADABLE_HELD_OPPORTUNITY);
    await page.goto('/insights/opportunities');

    await expect(card(page)).toBeVisible({ timeout: 15000 });
    await expect(card(page).getByText('Reduce', { exact: true })).toBeVisible();
    // Header cue beside the action badge + the readiness-cell cue.
    await expect(card(page).getByText('formula not readable', { exact: true })).toHaveCount(2);
    await expect(page.getByTestId('opportunity-formula-unreadable-MYSZ')).toBeVisible();
    await expect(page.getByTestId('opportunity-unavailable-MYSZ')).toHaveCount(0);
  });
});

test.describe('Opportunities — evaluation failed (feature 308)', () => {
  test('a non-held evaluation_failed row shows its cue and no act controls', async ({ page }) => {
    await addAuthCookie(page);
    await routeWithUnreadableRow(page, MYSZ_EVALUATION_FAILED_OPPORTUNITY);
    await page.goto('/insights/opportunities');

    const cue = page.getByTestId('opportunity-evaluation-failed-MYSZ');
    await expect(cue).toBeVisible({ timeout: 15000 });
    await expect(cue).toContainText('evaluation failed');
    await expect(page.getByTestId('snooze-MYSZ')).toHaveCount(0);
    await expect(page.getByTestId('opportunity-unavailable-MYSZ')).toHaveCount(0);
    await expect(page.getByTestId('opportunity-formula-unreadable-MYSZ')).toHaveCount(0);
  });
});

test.describe('Opportunities — evaluation failed, mobile (feature 308)', () => {
  test.use({ viewport: { width: 375, height: 800 } });

  test('the mobile row shows the evaluation-failed cue, not unreadable or unavailable', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await routeWithUnreadableRow(page, MYSZ_EVALUATION_FAILED_OPPORTUNITY);
    await page.goto('/insights/opportunities');

    const cue = page.getByTestId('opportunity-evaluation-failed-MYSZ');
    await expect(cue).toBeVisible({ timeout: 15000 });
    await expect(cue).toContainText('evaluation failed');
    await expect(cue).toHaveAttribute('aria-label', 'Evaluation failed for MYSZ');
    await expect(page.getByTestId('opportunity-formula-unreadable-MYSZ')).toHaveCount(0);
    await expect(page.getByTestId('opportunity-unavailable-MYSZ')).toHaveCount(0);
  });
});

test.describe('Opportunities — formula not readable, mobile (feature 289)', () => {
  test.use({ viewport: { width: 375, height: 800 } });

  test('@AC-7: the mobile row shows the formula-not-readable cue, not unavailable', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await routeWithUnreadableRow(page, MYSZ_FORMULA_UNREADABLE_OPPORTUNITY);
    await page.goto('/insights/opportunities');

    const cue = page.getByTestId('opportunity-formula-unreadable-MYSZ');
    await expect(cue).toBeVisible({ timeout: 15000 });
    await expect(cue).toContainText('formula not readable');
    await expect(page.getByTestId('opportunity-unavailable-MYSZ')).toHaveCount(0);
  });
});

// From the old top-level mobile.spec.ts: a phone gets the cards themselves, not a second markup.
test.describe('Opportunities on a phone (feature 083, FR-16)', () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test('the queue renders its conviction cards at phone width without scrolling sideways', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await page.goto('/insights/opportunities');
    const aapl = page.getByTestId('opportunity-card').filter({ hasText: 'AAPL' });
    await expect(aapl).toBeVisible({ timeout: 10000 });
    await expect(page.getByTestId('mobile-sections')).toHaveCount(0);
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).toBe(true);
  });
});

// From the old top-level non-happy-states.spec.ts (feature 083, FR-17/18).
test.describe('Opportunities — non-happy states', () => {
  const LIST_OPPS = '**/xstockstrat.analysis.v1.AnalysisService/ListOpportunities';

  test.beforeEach(async ({ page }) => {
    await addAuthCookie(page);
  });

  test('shows a loading skeleton before data arrives', async ({ page }) => {
    await page.route(LIST_OPPS, async (route) => {
      await new Promise((r) => setTimeout(r, 800));
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          opportunities: [
            {
              symbol: 'AAPL',
              action: 1,
              conviction: 0.8,
              passingConditions: 3,
              totalConditions: 4,
              thesis: 'x',
              strategyId: '',
              source: 'screener',
            },
          ],
        }),
      });
    });
    await page.goto('/insights/opportunities');
    await expect(page.getByTestId('opportunities-loading-desktop')).toBeVisible({ timeout: 5000 });
    await expect(page.getByTestId('opportunity-card').first()).toBeVisible({ timeout: 10000 });
    await expect(page.getByTestId('opportunities-loading-desktop')).toBeHidden();
  });

  test('shows the empty state when no opportunities match', async ({ page }) => {
    await page.route(LIST_OPPS, (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ opportunities: [] }),
      }),
    );
    await page.goto('/insights/opportunities');
    const empty = page.locator('[data-slot="empty-state"]');
    await expect(empty).toBeVisible({ timeout: 10000 });
    await expect(empty).toContainText('No opportunities match the filter');
  });

  test('shows an error when the RPC fails', async ({ page }) => {
    await page.route(LIST_OPPS, (route) =>
      route.fulfill({
        status: 500,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'internal', message: 'boom' }),
      }),
    );
    await page.goto('/insights/opportunities');
    await expect(
      page.getByRole('alert').filter({ hasText: 'Failed to load opportunities.' }),
    ).toBeVisible({ timeout: 15000 });
  });
});
