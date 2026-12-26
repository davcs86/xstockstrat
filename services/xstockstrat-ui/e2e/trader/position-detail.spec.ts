import { expect, type Page, type Route } from '@playwright/test';
import { test } from '../helpers/test';
import { BackfillStatus } from '@xstockstrat/proto/ingest/v1/ingest_pb';
import { addAdminCookie, addAuthCookie, BASE_URL } from '../helpers/auth';
import {
  chartReady,
  inkOf,
  openSymbol,
  openTicket,
  panelTab,
  watchlist,
} from '../helpers/symbolPage';
import {
  FUNDAMENTALS_STALL_SYMBOL,
  MYSZ_EVALUATION_FAILED_OPPORTUNITY,
  STRATEGY_DEF_LIVE,
  UI_CHART_HISTORY_VALUES,
  symbolReadiness,
} from '../fixtures';
import { backfillJob, incompleteSymbolResult } from '../fixtures/backfillJobs';
import { historyBarsWire, indicatorSeriesWire } from '../fixtures/indicatorHistory';
import {
  INDICATOR_COMPONENTS_DIP_BUYER_VOL_STOP,
  INDICATOR_COMPONENTS_PALETTE_13,
} from '../fixtures/indicatorSeries';
import { noCriteriaDataRow } from '../fixtures/screenResults';

const fulfillJson = (route: Route, body: unknown) =>
  route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) });

const TRADE = 'Trade panels';
const ANALYSIS = 'Analysis panels';
const readinessCard = (page: Page) => page.getByTestId('signal-readiness');

// The unified symbol page `/trader/positions/[symbol]`, over the mock backend: AAPL is held with a resting stop
// (flag STOP_NEAR, unrealized 100.00), MSFT is held with no risk metadata, ZZZZ is not held.
test.describe('Symbol page', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
  });

  test('a held symbol shows its position, its risk and its orders, each in a tab of Trade', async ({
    page,
  }) => {
    await openSymbol(page, '/trader/positions/AAPL');
    await expect(page.getByRole('heading', { level: 1, name: 'AAPL' })).toBeVisible();
    // The same unrealized P&L the Exposure list and the Portfolio report.
    await expect(page.getByText('+$100.00').first()).toBeVisible();
    await expect(page.getByText('Open R')).toBeVisible();

    await panelTab(page, TRADE, 'Risk & exit').click();
    await expect(page.getByRole('heading', { name: 'Risk & exit' })).toBeVisible();
    await expect(page.getByText('Tech', { exact: true })).toBeVisible();
    await expect(page.getByText('Stop near')).toBeVisible();
    await expect(page.getByText('ord-stop-778')).toBeVisible();
    await expect(page.getByText('ord-tp-779')).toBeVisible();
    // The other panels stay mounted behind their tabs.
    await expect(page.locator('h3', { hasText: /^Position$/ })).toBeAttached();
    await expect(page.locator('h3', { hasText: /^Position$/ })).toBeHidden();

    await panelTab(page, TRADE, 'Orders & fills').click();
    await expect(page.getByRole('heading', { name: 'Orders & fills · AAPL' })).toBeVisible();
    const orders = page.getByRole('region', { name: 'Orders & fills · AAPL' });
    await expect(orders.getByRole('link').first()).toHaveAttribute('href', /^\/trader\/orders\/.+/);
  });

  test('a position with no resting stop says so, and makes up no value', async ({ page }) => {
    await openSymbol(page, '/trader/positions/MSFT');
    await panelTab(page, TRADE, 'Risk & exit').click();
    await expect(page.getByText('no stop set')).toBeVisible();
    await expect(page.getByText('Stop order')).toBeVisible();
    await expect(page.getByText('Take-profit order')).toBeVisible();
  });

  test('a symbol that is not held still has its chart, its orders and a way to trade', async ({
    page,
  }) => {
    await openSymbol(page, '/trader/positions/ZZZZ');
    // A notice, not a failure: NotFound is the common case.
    await expect(page.getByText(/position in ZZZZ/)).toBeVisible();
    await expect(page.getByText(/Failed to load position/)).toHaveCount(0);

    await expect(page.getByRole('heading', { name: 'Price · ZZZZ' })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Orders & fills · ZZZZ' })).toBeVisible();
    await expect(page.getByText('No orders for this symbol')).toBeVisible();
    await expect(page.getByRole('link', { name: 'Place order' })).toHaveCount(2);
    await expect(page.getByRole('heading', { name: 'Risk & exit' })).toHaveCount(0);
    await expect(page.getByRole('tablist', { name: TRADE })).toHaveCount(0);
  });

  test('a position that fails to load says so in an alert', async ({ page }) => {
    await page.route('**/xstockstrat.portfolio.v1.PortfolioService/GetPosition', (route) =>
      route.fulfill({
        status: 500,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'internal', message: 'boom' }),
      }),
    );
    await openSymbol(page, '/trader/positions/AAPL');
    await expect(
      page.getByRole('alert').filter({ hasText: 'Failed to load position' }),
    ).toBeVisible({ timeout: 15_000 });
    await expect(page.getByRole('navigation', { name: 'Symbol navigation' })).toHaveCount(0);
  });

  test('a watchlisted symbol shows its opportunity and its readiness', async ({ page }) => {
    await watchlist(page, 'AAPL');
    await openSymbol(page, '/trader/positions/AAPL');
    await expect(page.getByRole('heading', { name: 'Opportunity', exact: true })).toBeVisible();
    await expect(
      readinessCard(page).getByRole('heading', { name: 'Why this fired' }),
    ).toBeVisible();
    await expect(page.getByTestId('symbol-screening')).toHaveCount(0);
  });

  test('a symbol on no watchlist shows its opportunity, and no readiness', async ({ page }) => {
    await openSymbol(page, '/trader/positions/AAPL');
    await expect(page.getByRole('heading', { name: 'Opportunity', exact: true })).toBeVisible();
    await expect(page.getByTestId('symbol-screening')).toBeVisible();
    await expect(page.getByText('Why this fired')).toHaveCount(0);
  });

  test('feature 199: the composite is shown, and is a dash when the opportunity has none', async ({
    page,
  }) => {
    await openSymbol(page, '/trader/positions/AAPL');
    await expect(page.getByTestId('opp-composite').first()).toHaveText('0.732');
    await openSymbol(page, '/trader/positions/TSLA');
    await expect(page.getByTestId('opp-composite').first()).toHaveText('—');
  });

  test('Fundamentals shows a symbol its ratios, on a watchlist or not', async ({ page }) => {
    await openSymbol(page, '/trader/positions/AAPL');
    await expect(page.getByRole('heading', { name: 'Fundamentals' })).toBeVisible();
    await expect(page.getByText('P/E', { exact: true })).toBeVisible();
    await expect(page.getByText('31.40')).toBeVisible();
    await expect(page.getByText('ROE', { exact: true })).toBeVisible();

    await watchlist(page, 'AAPL');
    await page.reload();
    await expect(page.getByText('31.40')).toBeVisible();
  });

  test('Fundamentals says when the provider has none, and makes up no zero', async ({ page }) => {
    await watchlist(page, 'MSFT');
    await openSymbol(page, '/trader/positions/MSFT');
    await expect(page.getByRole('heading', { name: 'Fundamentals' })).toBeVisible();
    await expect(page.getByText(/No fundamentals data for MSFT/)).toBeVisible();
  });

  test('feature 220: a stalled GetFundamentals ends as "no data", not as loading for ever', async ({
    page,
  }) => {
    test.setTimeout(120_000);
    await openSymbol(page, `/trader/positions/${FUNDAMENTALS_STALL_SYMBOL}`);
    await expect(page.getByRole('heading', { name: 'Fundamentals' })).toBeVisible();
    await expect(
      page.getByText(`No fundamentals data for ${FUNDAMENTALS_STALL_SYMBOL}`),
    ).toBeVisible({ timeout: 60_000 });
    await expect(page.getByText('Loading fundamentals…')).toHaveCount(0);
  });

  test('Screening runs one symbol against a criterion and never shows a score', async ({
    page,
  }) => {
    await openSymbol(page, '/trader/positions/AAPL');
    const screening = page.getByTestId('symbol-screening');
    await screening.getByTestId('run-symbol-screen').click();

    const results = screening.getByTestId('symbol-screen-results');
    await expect(results.getByText('42.50')).toBeVisible();
    await expect(results.getByTestId('symbol-screen-row').getByText('Pass')).toBeVisible();
    await expect(screening.getByText('Score', { exact: false })).toHaveCount(0);
  });

  test('feature 245: a row whose score is unavailable reads "Not evaluated"', async ({ page }) => {
    await page.route('**/xstockstrat.analysis.v1.AnalysisService/ScreenSymbols', (route) =>
      fulfillJson(route, { results: [noCriteriaDataRow('AAPL')], coverageGaps: [] }),
    );
    await openSymbol(page, '/trader/positions/AAPL');
    const screening = page.getByTestId('symbol-screening');
    await screening.getByTestId('run-symbol-screen').click();

    await expect(screening.getByTestId('symbol-screen-unevaluated')).toContainText('Not evaluated');
    await expect(screening.getByTestId('symbol-screen-results')).toHaveCount(0);
    await expect(screening.getByTestId('symbol-screen-insufficient')).toHaveCount(0);
  });

  test('a threshold may be negative, and what is not a number is put back', async ({ page }) => {
    let sent: { criteria?: { threshold?: number }[] } | undefined;
    await page.route('**/xstockstrat.analysis.v1.AnalysisService/ScreenSymbols', (route) => {
      sent = route.request().postDataJSON();
      return route.fallback();
    });
    await openSymbol(page, '/trader/positions/AAPL');
    const screening = page.getByTestId('symbol-screening');
    const threshold = screening.getByLabel('threshold');
    await threshold.fill('abc');
    await threshold.blur();
    await expect(threshold).toHaveValue('20');
    // A comma is not read as a decimal point: "1,000" must never become 1.
    await threshold.fill('-1,5');
    await threshold.blur();
    await expect(threshold).toHaveValue('20');
    await threshold.fill('-1.5');
    await threshold.blur();
    await screening.getByTestId('run-symbol-screen').click();
    await expect.poll(() => sent?.criteria?.[0]?.threshold).toBe(-1.5);
  });

  test('Backtests lists the resolved strategy runs that include this symbol, and no other', async ({
    page,
  }) => {
    // strat-history-001 has one AAPL run (15 %) and one MSFT run (-3 %).
    await watchlist(page, 'AAPL', 'strat-history-001');
    await openSymbol(page, '/trader/positions/AAPL');
    const table = page.getByTestId('backtests-table');
    await expect(page.getByTestId('backtest-row')).toHaveCount(1);
    await expect(table.getByText('15.00%')).toBeVisible();
    await expect(table.getByText('-3.00%')).toHaveCount(0);

    // A run of its own ends, and the history is still there.
    await page.getByTestId('run-backtest').click();
    await expect(page.getByTestId('backtest-insufficient')).toBeVisible();
    await expect(page.getByText('Running…')).toHaveCount(0);
    await expect(table).toBeVisible();
  });

  test('Backtests says that no strategy resolves, and still offers the picker', async ({
    page,
  }) => {
    await openSymbol(page, '/trader/positions/ZZZZ');
    await expect(
      page.getByText(/No strategy resolves for ZZZZ — pick a live strategy above/),
    ).toBeVisible();
    await expect(page.getByLabel('Strategy for Backtests', { exact: true })).toBeVisible();
    await expect(page.getByTestId('run-backtest')).toHaveCount(0);
  });

  test('Backfill coverage shows the ingested span of a symbol that has one', async ({ page }) => {
    await openSymbol(page, '/trader/positions/AAPL');
    await panelTab(page, ANALYSIS, 'Backfill coverage').click();
    await expect(page.getByTestId('backfill-coverage')).toContainText('2024-01-01 → 2024-06-01');
  });

  test('Backfill coverage says when nothing is ingested, and offers no start to a non-admin', async ({
    page,
  }) => {
    await openSymbol(page, '/trader/positions/ZZZZ');
    await panelTab(page, ANALYSIS, 'Backfill coverage').click();
    await expect(page.getByTestId('no-backfill')).toContainText('No ingested coverage for ZZZZ');
    await expect(page.getByTestId('trigger-backfill')).toHaveCount(0);
  });

  test('an admin starts a backfill of a symbol with no coverage', async ({ page }) => {
    await addAdminCookie(page);
    let sent: Record<string, unknown> | undefined;
    await page.route('**/xstockstrat.ingest.v1.IngestService/TriggerBackfill', (route) => {
      sent = route.request().postDataJSON();
      return route.fallback();
    });
    await openSymbol(page, '/trader/positions/ZZZZ');
    await panelTab(page, ANALYSIS, 'Backfill coverage').click();
    const start = page.getByTestId('trigger-backfill');
    await expect(start).toBeEnabled();
    await start.click();
    await expect.poll(() => sent).toMatchObject({ symbols: ['ZZZZ'] });
    expect(sent).not.toHaveProperty('range');
    await expect(page.getByTestId('trigger-backfill-error')).toHaveCount(0);
  });

  test('readiness traces the threaded strategy, beside the opportunity and the track record', async ({
    page,
  }) => {
    await watchlist(page, 'AAPL');
    await openSymbol(page, '/trader/positions/AAPL?strategy=strat-live-001');
    const card = readinessCard(page);
    await expect(card.getByText('2/3 conditions')).toBeVisible();
    await expect(card.getByText('sma_fast', { exact: false })).toBeVisible();
    await expect(card.getByText('rsi', { exact: false })).toBeVisible();
    const picker = page.getByLabel('Strategy for Why this fired', { exact: true });
    await expect(picker).toHaveValue('strat-live-001');
    await expect(picker.locator('option:checked')).toHaveText('Live Test Strategy');

    await expect(page.getByText('Conviction', { exact: true })).toBeVisible();
    await expect(page.getByText('Edge (BT)')).toBeVisible();
    await expect(page.getByText(/unusual_whales/)).toBeVisible();

    const record = page.getByTestId('strategy-track-record');
    await expect(record).toContainText('42');
    await expect(record).toContainText('62%');
    await expect(record).toContainText('0.35');
  });

  test('readiness asks for a strategy when none is threaded, and offers live strategies only', async ({
    page,
  }) => {
    await watchlist(page, 'AAPL', '');
    await openSymbol(page, '/trader/positions/AAPL');
    await expect(readinessCard(page).getByText(/Select a strategy to evaluate/)).toBeVisible();
    const options = page
      .getByLabel('Strategy for Why this fired', { exact: true })
      .getByRole('option');
    await expect(options.filter({ hasText: 'Live Test Strategy' })).toHaveCount(1);
    await expect(options.filter({ hasText: 'Inactive Strategy' })).toHaveCount(0);
  });

  test('feature 132: Mute sends a masked update that adds this symbol to the deny list', async ({
    page,
  }) => {
    await watchlist(page, 'AMD');
    let body:
      | { definition?: { strategyId?: string; deniedSymbols?: string[] }; updateMask?: unknown }
      | undefined;
    await page.route('**/xstockstrat.analysis.v1.AnalysisService/ManageStrategy', (route) => {
      body = route.request().postDataJSON();
      return fulfillJson(route, {});
    });
    await openSymbol(page, '/trader/positions/AMD');
    const card = page.getByTestId('mute-for-strategy');
    await expect(card.getByTestId('mute-submit')).toBeDisabled();
    // strat-001 already denies TSLA.
    await expect(
      card.getByRole('option', { name: /Deny List Strategy \(denies 1\)/ }),
    ).toBeAttached();
    await card.getByTestId('mute-strategy-select').selectOption('strat-001');
    await card.getByTestId('mute-submit').click();

    await expect.poll(() => body).toBeDefined();
    expect(body?.definition?.strategyId).toBe('strat-001');
    expect(body?.definition?.deniedSymbols).toEqual(expect.arrayContaining(['TSLA', 'AMD']));
    // Connect-JSON writes a field mask as one camelCase string.
    expect(body?.updateMask).toBe('deniedSymbols');
  });

  test('feature 138: a held opportunity is traced against the exit rule, not the entry rule', async ({
    page,
  }) => {
    await watchlist(page, 'MSFT', 'strat-001');
    await openSymbol(page, '/trader/positions/MSFT?strategy=strat-001');
    await expect(page.getByTestId('readiness-exit-rule')).toBeVisible();
    await expect(readinessCard(page).getByText('exit_z', { exact: false })).toBeVisible();
    await expect(readinessCard(page).getByText('1/1 conditions')).toBeVisible();
    await expect(page.getByText('sma_fast', { exact: false })).toHaveCount(0);
  });

  test('a strategy that no longer exists says so, not "failed"', async ({ page }) => {
    await watchlist(page, 'AAPL');
    await openSymbol(page, '/trader/positions/AAPL?strategy=strat-notfound-readiness-01');
    await expect(page.getByText('This strategy no longer exists — pick another.')).toBeVisible();
    await expect(page.getByText('Failed to evaluate readiness.')).toHaveCount(0);
  });

  test('@AC-13 the "Why this fired" panel shows the firing cue when every condition passes', async ({
    page,
  }) => {
    await watchlist(page, 'AAPL');
    const leaf = (refName: string) => ({
      refName,
      lhsValue: 2,
      threshold: 1,
      fn: '>',
      state: 1,
      distanceToThreshold: 0.5,
    });
    await page.route('**/xstockstrat.analysis.v1.AnalysisService/EvaluateReadiness', (route) =>
      fulfillJson(route, {
        readiness: [
          {
            symbol: 'AAPL',
            conviction: 1,
            passingConditions: 3,
            totalConditions: 3,
            conditions: ['sma_fast', 'rsi', 'vol'].map(leaf),
          },
        ],
      }),
    );
    await openSymbol(page, '/trader/positions/AAPL?strategy=strat-live-001');
    const card = readinessCard(page);
    await expect(card.getByText('3/3 conditions')).toBeVisible();
    await expect(card.getByTestId('readiness-cue-firing')).toHaveText('firing');
  });

  test('picking a strategy in one panel sets the others and the address, and keeps the focus', async ({
    page,
  }) => {
    await watchlist(page, 'AAPL', '');
    await openSymbol(page, '/trader/positions/AAPL');
    await expect(readinessCard(page).getByText(/Select a strategy to evaluate/)).toBeVisible();
    await page
      .getByRole('navigation', { name: 'Symbol navigation' })
      .getByRole('link', { name: 'Analysis' })
      .click();
    const picker = page.getByLabel('Strategy for Backtests', { exact: true });
    await picker.focus();
    await picker.selectOption({ label: 'Live Test Strategy' });

    await expect(readinessCard(page).getByText(/Select a strategy to evaluate/)).toHaveCount(0);
    // The section of the address is kept.
    await expect(page).toHaveURL('/trader/positions/AAPL?strategy=strat-live-001#analysis');
    for (const name of ['Strategy for Why this fired', 'Strategy for Indicators']) {
      await expect(page.getByLabel(name, { exact: true })).toHaveValue('strat-live-001');
    }
    // The select keeps the focus, and the page is not sent back to its top.
    await expect(picker).toBeFocused();
    expect(await page.evaluate(() => scrollY)).toBeGreaterThan(0);
    // The address alone brings the choice back.
    await page.reload();
    await expect(picker).toHaveValue('strat-live-001');
  });

  test('?strategy= resolves Backtests and Indicators for a symbol on no watchlist', async ({
    page,
  }) => {
    await openSymbol(page, '/trader/positions/AMZN?strategy=strat-live-001');
    await expect(page.getByTestId('run-backtest')).toBeVisible();
    await expect(page.getByText(/No strategy resolves for AMZN/)).toHaveCount(0);
  });

  test('@AC-4 a run from the symbol page sends strategyId and strategyIdRef', async ({ page }) => {
    const { strategyId } = STRATEGY_DEF_LIVE;
    let sent: Record<string, unknown> | undefined;
    await page.route('**/xstockstrat.analysis.v1.AnalysisService/RunBacktest', (route) => {
      sent = route.request().postDataJSON();
      return route.fallback();
    });
    await openSymbol(page, `/trader/positions/AMZN?strategy=${strategyId}`);
    await page.getByTestId('run-backtest').click();
    await expect.poll(() => sent).toMatchObject({ strategyId, strategyIdRef: strategyId });
  });

  test('feature 145: several opportunities of one symbol are tabs of one card', async ({
    page,
  }) => {
    await openSymbol(page, '/trader/positions/AMZN');
    const tabs = page.getByRole('tablist', { name: 'Opportunities' });
    await expect(tabs.getByRole('tab')).toHaveText(['strat-live-001', 'strat-001']);
    await expect(page.locator('h3', { hasText: /^Opportunity$/ })).toHaveCount(2);
    const meta = (id: string) => page.locator('p', { hasText: new RegExp(`^${id} ·`) });
    await expect(meta('strat-live-001')).toBeVisible();
    await expect(meta('strat-001')).toBeHidden();
    await tabs.getByRole('tab', { name: 'strat-001' }).click();
    await expect(meta('strat-001')).toBeVisible();
  });

  test('@AC-7 @AC-8 the first crumb leads to the Opportunities queue, never to Exposure', async ({
    page,
  }) => {
    await openSymbol(page, '/trader/positions/MSFT');
    const crumbs = page.getByLabel('Position path', { exact: true });
    await expect(crumbs).toHaveCount(1);
    await expect(crumbs.getByRole('link', { name: 'Opportunities', exact: true })).toHaveAttribute(
      'href',
      '/insights/opportunities',
    );
    await expect(crumbs.getByRole('link', { name: 'Exposure', exact: true })).toHaveCount(0);
    // The page's own crumb is text: no second link is named by the symbol.
    await expect(crumbs.getByText('MSFT', { exact: true })).toHaveAttribute('aria-current', 'page');
    await expect(page.getByRole('link', { name: 'MSFT', exact: true })).toHaveCount(0);
  });
});

test.describe('Symbol page: the chart', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
  });

  test('the candles and every indicator are one chart, a pane per component', async ({ page }) => {
    // strat-live-001 has a three-series macd and a component that fails.
    await watchlist(page, 'AAPL');
    await openSymbol(page, '/trader/positions/AAPL');

    const panels = page.getByTestId('indicator-panels');
    const macd = page.getByTestId('indicator-panel');
    await expect(macd).toHaveCount(1);
    await expect(macd).toHaveAttribute('data-series-count', '3');
    await expect(macd).toHaveAttribute('data-series', 'value,signal,histogram');
    await expect(panels.getByTestId('indicator-panel-error')).toContainText(
      'Couldn’t compute this indicator — formula f-broken failed: sandbox timeout',
    );

    const plot = await chartReady(page);
    await expect(page.getByRole('img', { name: 'Price of AAPL' })).toHaveCount(1);
    // 260 px of price and 120 px for the one indicator pane.
    await expect.poll(async () => (await plot.boundingBox())?.height).toBe(380);
    await expect(page.getByRole('list', { name: 'Series' }).getByRole('listitem')).toHaveText([
      'price',
      'macd.value',
      'macd.signal',
      'macd.histogram',
    ]);
    // One crosshair over every pane: each series' value at the bar under the pointer.
    await plot.hover({ position: { x: 200, y: 40 } });
    const readout = page.locator('[data-slot="chart-readout"]');
    await expect(readout).toContainText('price');
    await expect(readout).toContainText('macd.value');
    // The app draws through the kit alone.
    await expect(page.locator('.tv-lightweight-charts')).toHaveCount(1);
  });

  test('no strategy: the chart is the price alone, and Indicators says why', async ({ page }) => {
    let asked = false;
    await page.route('**/xstockstrat.analysis.v1.AnalysisService/GetIndicatorSeries', (route) => {
      asked = true;
      return route.fallback();
    });
    await openSymbol(page, '/trader/positions/ZZZZ');
    await expect(page.getByTestId('indicator-panels-empty')).toContainText(
      'No strategy resolves for ZZZZ',
    );
    const plot = await chartReady(page);
    await expect.poll(async () => (await plot.boundingBox())?.height).toBe(260);
    await expect(page.getByTestId('indicator-panel')).toHaveCount(0);
    expect(asked).toBe(false);
  });

  test('@AC-13 an open chart follows a change of theme without a reload', async ({
    context,
    page,
  }) => {
    await context.addCookies([{ name: 'tenantkit_theme', value: 'dark', url: BASE_URL }]);
    await page.emulateMedia({ colorScheme: 'dark' });
    await page.setViewportSize({ width: 1280, height: 900 });
    await openSymbol(page, '/trader/positions/AAPL');
    await expect(page.locator('html')).toHaveAttribute('data-resolved', 'dark');
    await chartReady(page);
    await page.evaluate(() => ((window as unknown as { kept: boolean }).kept = true));
    const tokens = ['--buy', '--sell'];
    const value = (token: string) =>
      page.evaluate(
        (name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim(),
        token,
      );
    const dark = { buy: await value('--buy'), sell: await value('--sell') };
    await expect
      .poll(() => page.evaluate(inkOf, tokens))
      .toEqual([expect.any(Number), expect.any(Number)]);
    const before = await page.evaluate(inkOf, tokens);
    expect(before[0], 'candles drawn in the dark --buy').toBeGreaterThan(0);

    await page.getByRole('button', { name: 'Change theme' }).click();
    const sheet = page.getByRole('dialog', { name: 'Change theme' });
    await sheet.getByRole('radio', { name: 'Light' }).check();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');

    expect(await value('--buy')).not.toBe(dark.buy);
    expect(await value('--sell')).not.toBe(dark.sell);
    // The candles are in the light values now, and none is left in the dark ones.
    await expect.poll(async () => (await page.evaluate(inkOf, tokens))[0]).toBeGreaterThan(0);
    await page.evaluate(({ buy, sell }) => {
      const root = document.documentElement;
      root.style.setProperty('--was-buy', buy);
      root.style.setProperty('--was-sell', sell);
    }, dark);
    expect(await page.evaluate(inkOf, ['--was-buy', '--was-sell'])).toEqual([0, 0]);
    expect(await page.evaluate(() => (window as unknown as { kept?: boolean }).kept)).toBe(true);
  });

  // feature 342: the series colours are the palette's tokens, in the order the series are listed.
  const seriesNames = (components: { refName: string; series: { name: string }[] }[]) =>
    components.flatMap((c) => c.series.map((s) => `${c.refName}.${s.name}`));
  const legendMarks = (page: Page) =>
    page
      .getByRole('list', { name: 'Series' })
      .getByRole('listitem')
      .evaluateAll((items) =>
        items.slice(1).map((li) => ({
          name: li.textContent?.trim(),
          token: li
            .querySelector<HTMLElement>('span[aria-hidden]')
            ?.style.getPropertyValue('--chart-mark'),
        })),
      );

  test('@AC-2 @AC-3 five series of four indicators are drawn in palette entries 1 to 5, as the legend marks them', async ({
    page,
  }) => {
    await openSymbol(page, '/trader/positions/LYFT?strategy=dip_buyer_vol_stop');
    const names = seriesNames(INDICATOR_COMPONENTS_DIP_BUYER_VOL_STOP);
    expect(names).toHaveLength(5);
    await chartReady(page);
    await expect(page.getByTestId('indicator-panel')).toHaveCount(4);
    await expect
      .poll(() => legendMarks(page))
      .toEqual(names.map((name, k) => ({ name, token: `var(--series-${k + 1})` })));

    const tokens = names.map((_, k) => `--series-${k + 1}`);
    await expect
      .poll(async () => (await page.evaluate(inkOf, tokens)).every((pixels) => pixels > 0))
      .toBe(true);
    // Nothing is drawn in a colour of the palette that no series has.
    expect(await page.evaluate(inkOf, ['--series-6'])).toEqual([0]);
  });

  test('@AC-6 a thirteenth series takes the first colour again', async ({ page }) => {
    await openSymbol(page, '/trader/positions/LYFT?strategy=series_palette_13');
    const names = seriesNames(INDICATOR_COMPONENTS_PALETTE_13);
    await chartReady(page);
    await expect(page.getByTestId('indicator-panel')).toHaveCount(13);
    const marks = await legendMarks(page);
    expect(marks.map((mark) => mark.name)).toEqual(names);
    expect(new Set(marks.slice(0, 12).map((mark) => mark.token)).size).toBe(12);
    expect(marks[12].token).toBe(marks[0].token);
    expect(marks[12].token).toBe('var(--series-1)');
  });

  type HistoryRequests = {
    getBars?: Record<string, unknown>;
    series?: { closes?: unknown[]; times?: unknown[] };
  };

  /** Captures the symbol's GetBars and GetIndicatorSeries; `depth` is the configured history, `bars` what exists. */
  async function routeIndicatorHistory(
    page: Page,
    symbol: string,
    opts: { depth?: number; bars?: number; periods?: readonly number[] } = {},
  ): Promise<HistoryRequests> {
    const captured: HistoryRequests = {};
    const { depth, bars, periods = [] } = opts;
    if (depth !== undefined) {
      await page.route('**/xstockstrat.config.v1.ConfigService/GetConfig', (route) => {
        const req = route.request().postDataJSON() as { namespace?: string };
        if (req.namespace !== 'ui') return route.fallback();
        return fulfillJson(route, {
          namespace: 'ui',
          version: '1',
          values: UI_CHART_HISTORY_VALUES.wire(depth),
        });
      });
    }
    await page.route('**/xstockstrat.marketdata.v1.MarketDataService/GetBars', (route) => {
      const req = route.request().postDataJSON() as Record<string, unknown>;
      if (req.symbol !== symbol) return route.fallback();
      captured.getBars = req;
      return bars === undefined
        ? route.fallback()
        : fulfillJson(route, historyBarsWire(symbol, bars));
    });
    if (bars !== undefined) {
      await page.route('**/xstockstrat.analysis.v1.AnalysisService/GetIndicatorSeries', (route) => {
        captured.series = route.request().postDataJSON() as HistoryRequests['series'];
        return fulfillJson(route, indicatorSeriesWire(bars, periods));
      });
    }
    return captured;
  }

  // feature 341: one newest page of the configured depth; all of it goes to the series, the chart draws its tail.
  test('the default history depth is asked for when the key is absent', async ({ page }) => {
    await watchlist(page, 'AAPL');
    const requests = await routeIndicatorHistory(page, 'AAPL');
    await openSymbol(page, '/trader/positions/AAPL');
    await chartReady(page);
    expect(requests.getBars).toMatchObject({ page: { pageSize: 200 } });
    expect(requests.getBars).not.toHaveProperty('range');
  });

  test('@AC-1 the configured depth is fetched and all of it is sent to the series', async ({
    page,
  }) => {
    await watchlist(page, 'AAPL');
    const requests = await routeIndicatorHistory(page, 'AAPL', {
      depth: 1000,
      bars: 400,
      periods: [200],
    });
    await openSymbol(page, '/trader/positions/AAPL');
    await chartReady(page);
    expect(requests.getBars).toMatchObject({ page: { pageSize: 1000 } });
    expect(requests.getBars).not.toHaveProperty('range');
    await expect.poll(() => requests.series?.closes?.length).toBe(400);
    expect(requests.series?.times).toHaveLength(400);
    await expect(page.getByTestId('indicator-panel')).toContainText('sma200');
    await expect(page.getByTestId('indicator-panel-error')).toHaveCount(0);
    // The chart draws the latest 200 bars of the 400.
    await page.getByText('Chart data', { exact: true }).click();
    const table = page.getByRole('region', { name: 'Chart data: Price of AAPL' });
    await expect(table.getByRole('row')).toHaveCount(201);
  });

  test('@AC-3 a history exactly as long as the lookback draws the pane', async ({ page }) => {
    await watchlist(page, 'AAPL');
    await routeIndicatorHistory(page, 'AAPL', { depth: 1000, bars: 200, periods: [200] });
    await openSymbol(page, '/trader/positions/AAPL');
    await chartReady(page);
    await expect(page.getByTestId('indicator-panel')).toContainText('sma200');
    await expect(page.getByTestId('indicator-panel-error')).toHaveCount(0);
    await expect(page.getByText('Not enough history')).toHaveCount(0);
  });

  test('@AC-2 an indicator whose lookback is longer than the history says so', async ({ page }) => {
    await watchlist(page, 'AAPL');
    await routeIndicatorHistory(page, 'AAPL', { depth: 1000, bars: 150, periods: [200] });
    await openSymbol(page, '/trader/positions/AAPL');
    const notice = page.getByTestId('indicator-panel-insufficient');
    await expect(notice).toHaveCount(1);
    await expect(notice).toContainText('sma200');
    await expect(notice).toContainText('Not enough history');
    await expect(page.getByTestId('indicator-panel')).toHaveCount(0);
    await expect(page.getByTestId('indicator-panel-error')).toHaveCount(0);
    // No pane and no series for it: the chart is the price alone.
    const plot = await chartReady(page);
    await expect.poll(async () => (await plot.boundingBox())?.height).toBe(260);
  });

  test('@AC-4 only the indicator that lacks history says so; the others are drawn', async ({
    page,
  }) => {
    await watchlist(page, 'AAPL');
    await routeIndicatorHistory(page, 'AAPL', { depth: 1000, bars: 150, periods: [200, 20] });
    await openSymbol(page, '/trader/positions/AAPL');
    await expect(page.getByTestId('indicator-panel-insufficient')).toContainText('sma200');
    const drawn = page.getByTestId('indicator-panel');
    await expect(drawn).toHaveCount(1);
    await expect(drawn).toContainText('sma20');
    await expect(drawn).toHaveAttribute('data-series-count', '1');
    const plot = await chartReady(page);
    await plot.hover({ position: { x: 200, y: 40 } });
    const readout = page.locator('[data-slot="chart-readout"]');
    await expect(readout).toContainText('sma20.value');
    await expect(readout).not.toContainText('sma200.value');
  });

  test('a full page at the default depth shows no notice, even for a longer lookback', async ({
    page,
  }) => {
    await watchlist(page, 'AAPL');
    await routeIndicatorHistory(page, 'AAPL', { bars: 200, periods: [250] });
    await openSymbol(page, '/trader/positions/AAPL');
    await expect(page.getByTestId('indicator-panel')).toContainText('sma250');
    await expect(page.getByTestId('indicator-panel-insufficient')).toHaveCount(0);
  });
});

// feature 095: CAPR is in the queue with a live price of 12.34, a target of 14.00 and a stop of 11.50; ZZZZ is not
// in the queue, and its only live context is GetLatestPrice.
test.describe('Symbol page: live-market enrichment', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
  });

  test('a queued symbol shows its price and change, its levels on the chart, and R:R in the ticket', async ({
    page,
  }) => {
    await openSymbol(page, '/trader/positions/CAPR');
    await expect(page.getByTestId('detail-live-price')).toHaveText('$12.34');
    await expect(page.getByTestId('detail-change')).toHaveText('+2.07%');
    await expect(page.getByTestId('detail-ohlc')).toBeVisible();

    await expect(page.getByTestId('legend-target')).toContainText('target $14.00');
    await expect(page.getByTestId('legend-signal-stop')).toContainText('signal stop $11.50');
    await chartReady(page);
    await page.getByText('Chart data', { exact: true }).click();
    await expect(
      page.getByRole('list', { name: 'Reference lines' }).getByRole('listitem'),
    ).toHaveText(['target: 14', 'signal stop: 11.5']);

    // Reward 1.66 against risk 0.84 a share.
    const sheet = await openTicket(page);
    await expect(sheet.getByTestId('rr-ratio')).toHaveText('2.0:1');
    await expect(sheet.getByTestId('rr-sizing')).toContainText('$12.34');
    await expect(sheet.getByTestId('rr-sizing')).toContainText('$11.50');
    await expect(sheet.getByTestId('rr-sizing')).toContainText('$14.00');
    expect(Number(await sheet.getByTestId('suggested-shares').innerText())).toBeGreaterThan(0);
  });

  test('@AC-13 a symbol outside the queue shows its price alone: no level and no R:R is made up', async ({
    page,
  }) => {
    await openSymbol(page, '/trader/positions/ZZZZ');
    await expect(page.getByTestId('detail-live-price')).toHaveText('$9.87');
    await expect(page.getByTestId('detail-change')).toHaveCount(0);
    await expect(page.getByTestId('detail-ohlc')).toHaveCount(1);
    await expect(page.getByTestId('chart-legend')).toHaveCount(0);

    const sheet = await openTicket(page);
    await expect(sheet.getByLabel('Symbol')).toHaveValue('ZZZZ');
    await expect(sheet.getByTestId('rr-sizing')).toHaveCount(0);
  });
});

// feature 343: the sentinel strategy reports a gap before the window; GetBackfillStatus answers COMPLETED unless routed.
test.describe('Symbol page: backfill from the Backtests panel', () => {
  const RUN_BACKTEST = '**/xstockstrat.analysis.v1.AnalysisService/RunBacktest';
  const TRIGGER_BACKFILL = '**/xstockstrat.ingest.v1.IngestService/TriggerBackfill';
  const BACKFILL_STATUS = '**/xstockstrat.ingest.v1.IngestService/GetBackfillStatus';
  const STRATEGY = 'strat-insufficient-001';

  /** Runs the sentinel backtest as a non-admin and returns the backfill action. */
  async function runInsufficient(page: Page) {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
    await openSymbol(page, `/trader/positions/ZZZZ?strategy=${STRATEGY}`);
    await page.getByTestId('run-backtest').click();
    await expect(page.getByTestId('backtest-insufficient')).toBeVisible();
    return page.getByTestId('backtest-backfill-action');
  }

  /** Every RunBacktest body; from the second call on, `rerun` answers it when given. */
  async function captureRuns(page: Page, rerun?: unknown) {
    const runs: Record<string, unknown>[] = [];
    await page.route(RUN_BACKTEST, (route) => {
      runs.push(route.request().postDataJSON() as Record<string, unknown>);
      return rerun === undefined || runs.length === 1
        ? route.fallback()
        : fulfillJson(route, rerun);
    });
    return runs;
  }

  const routeJob = (page: Page, over: Record<string, unknown>) =>
    page.route(BACKFILL_STATUS, (route) =>
      fulfillJson(route, backfillJob({ jobId: 'job-e2e-1', symbols: ['ZZZZ'], ...over })),
    );

  test('@AC-1 a symbol without data says so, with the gap and a backfill action', async ({
    page,
  }) => {
    const action = await runInsufficient(page);
    const notice = page.getByTestId('backtest-insufficient');
    await expect(notice).toContainText('Insufficient data');
    await expect(notice).toContainText('has 53, needs 200 bars');
    await expect(action).toBeEnabled();
  });

  test('@AC-2 the backfill asks for the gap start through the window end, gaps only', async ({
    page,
  }) => {
    const runs = await captureRuns(page);
    let backfill: Record<string, unknown> | undefined;
    await page.route(TRIGGER_BACKFILL, (route) => {
      backfill = route.request().postDataJSON() as Record<string, unknown>;
      return route.fallback();
    });
    await (await runInsufficient(page)).click();
    await expect.poll(() => backfill).toBeDefined();
    const runRange = runs[0].range as { start: string; end: string };
    const range = backfill!.range as { start: string; end: string };
    expect(Date.parse(range.start)).toBeLessThan(Date.parse(runRange.start));
    expect(range.end).toBe(runRange.end);
    expect(backfill!.fillMode).toBe('FILL_MODE_GAPS_ONLY');
    expect(backfill!.overwrite).toBeFalsy();
    expect(backfill!.symbols).toEqual(['ZZZZ']);
  });

  test('@AC-7 a non-admin may start it, and sees its status', async ({ page }) => {
    await (await runInsufficient(page)).click();
    await expect(page.getByTestId('backtest-backfill-status')).toBeVisible();
    await expect(page.getByTestId('backtest-backfill-error')).toHaveCount(0);
  });

  test('@AC-3 a running job shows its bars and disables the action', async ({ page }) => {
    await routeJob(page, {
      status: BackfillStatus.RUNNING,
      barsProcessed: '120',
      barsTotal: '200',
    });
    const action = await runInsufficient(page);
    await action.click();
    await expect(page.getByTestId('backtest-backfill-status')).toHaveText(
      'Backfilling… 120 / 200 bars',
    );
    await expect(action).toBeDisabled();
  });

  test('@AC-4 a completed job says "Data ready" and offers a re-run, which it does not start itself', async ({
    page,
  }) => {
    const runs = await captureRuns(page);
    await (await runInsufficient(page)).click();
    await expect(page.getByTestId('backtest-backfill-status')).toHaveText('Data ready');
    await expect(page.getByTestId('backtest-rerun')).toBeVisible();
    expect(runs).toHaveLength(1);
  });

  test('@AC-5 the re-run replaces the insufficient result and keeps the strategy reference', async ({
    page,
  }) => {
    const runs = await captureRuns(page, {
      backtestId: 'bt-rerun-ok',
      strategyId: STRATEGY,
      status: 1, // BACKTEST_STATUS_OK
      totalReturn: 0.05,
      totalTrades: 3,
    });
    await (await runInsufficient(page)).click();
    await page.getByTestId('backtest-rerun').click();
    await expect(page.getByTestId('backtest-ok')).toContainText('5.00% return over 3 trades');
    await expect(page.getByTestId('backtest-insufficient')).toHaveCount(0);
    expect(runs).toHaveLength(2);
    expect(runs[1]).toMatchObject({ strategyId: STRATEGY, strategyIdRef: STRATEGY });
  });

  test('@AC-13 the same gap after a completed backfill reads "no vendor data"', async ({
    page,
  }) => {
    await (await runInsufficient(page)).click();
    await page.getByTestId('backtest-rerun').click();
    await expect(page.getByTestId('backtest-no-vendor-data')).toContainText('No vendor data for');
    await expect(page.getByTestId('backtest-backfill-action')).toHaveCount(0);
  });

  test('@AC-5 a partial job that only lacks vendor sessions says so and offers the re-run', async ({
    page,
  }) => {
    await routeJob(page, {
      status: BackfillStatus.PARTIAL,
      chunksCompleted: 5,
      chunksTotal: 5,
      symbolResults: [incompleteSymbolResult('ZZZZ')],
    });
    await (await runInsufficient(page)).click();
    await expect(page.getByTestId('backtest-backfill-status')).toHaveText(
      'Backfill finished: vendor has no bars for some sessions of ZZZZ',
    );
    await page.getByTestId('backtest-rerun').click();
    await expect(page.getByTestId('backtest-no-vendor-data')).toContainText('No vendor data for');
    await expect(page.getByTestId('backtest-backfill-action')).toHaveCount(0);
  });

  test('@AC-6 a failed job shows its error and offers the action again', async ({ page }) => {
    await routeJob(page, { status: BackfillStatus.FAILED, error: 'vendor rate limit exceeded' });
    const action = await runInsufficient(page);
    await action.click();
    await expect(page.getByTestId('backtest-backfill-status')).toHaveText(
      'Backfill failed: vendor rate limit exceeded',
    );
    await expect(action).toBeEnabled();
  });

  test('@AC-11 a backfill already under way for the symbol is reported, and the action stays', async ({
    page,
  }) => {
    await page.route(TRIGGER_BACKFILL, (route) =>
      route.fulfill({
        status: 409,
        contentType: 'application/json',
        body: JSON.stringify({
          code: 'already_exists',
          message: 'a backfill for ZZZZ is already queued or running',
        }),
      }),
    );
    const action = await runInsufficient(page);
    await action.click();
    await expect(page.getByTestId('backtest-backfill-error')).toHaveText(
      'A backfill for ZZZZ is already queued or running. Try again when it finishes.',
    );
    await expect(action).toBeEnabled();
  });
});

// SCHD and MYSZ are not in the queue fixture: their cues can only come from the request filtered by symbol.
test.describe('Symbol page: rows that cannot be acted on', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
  });

  const filteredRequest = (page: Page, symbol: string) =>
    page.waitForRequest(
      (req) =>
        req.url().includes('AnalysisService/ListOpportunities') &&
        (req.postDataJSON() as { symbol?: string } | null)?.symbol === symbol,
    );

  /** Answers MYSZ's filtered ListOpportunities with the evaluation-failed row. */
  async function routeEvaluationFailedRow(page: Page): Promise<void> {
    await page.route('**/xstockstrat.analysis.v1.AnalysisService/ListOpportunities', (route) => {
      const req = route.request().postDataJSON() as { symbol?: string } | null;
      if (req?.symbol !== 'MYSZ') return route.fallback();
      const row = MYSZ_EVALUATION_FAILED_OPPORTUNITY;
      return fulfillJson(route, {
        opportunities: [
          { ...row, validUntil: new Date(Number(row.validUntil.seconds) * 1000).toISOString() },
        ],
        availableSources: [],
      });
    });
  }

  test('@AC-15 feature 215: fundamentals unavailable is said on the opportunity and in the readiness', async ({
    page,
  }) => {
    await watchlist(page, 'SCHD', 'fundamentals_macd_blend');
    const filtered = filteredRequest(page, 'SCHD');
    await openSymbol(page, '/trader/positions/SCHD?strategy=fundamentals_macd_blend');
    await filtered;
    await expect(page.getByTestId('detail-fundamentals-unavailable')).toHaveText(
      'Fundamentals unavailable (ETF)',
    );
    await expect(page.getByTestId('readiness-fundamentals-unavailable')).toBeVisible();
  });

  test('@AC-7 feature 289: a formula that is not readable is said on the opportunity and in the readiness', async ({
    page,
  }) => {
    await watchlist(page, 'MYSZ');
    const filtered = filteredRequest(page, 'MYSZ');
    await openSymbol(page, '/trader/positions/MYSZ?strategy=strat-live-001');
    await filtered;
    await expect(page.getByTestId('detail-formula-unreadable')).toContainText(
      'formula not readable',
    );
    await expect(page.getByTestId('readiness-formula-unreadable')).toContainText(
      'readable by your account',
    );
  });

  test('feature 308: an evaluation that failed has its own cue, not the unreadable one', async ({
    page,
  }) => {
    await watchlist(page, 'MYSZ');
    await routeEvaluationFailedRow(page);
    await openSymbol(page, '/trader/positions/MYSZ?strategy=strat-live-001');
    await expect(page.getByTestId('detail-evaluation-failed')).toContainText('evaluation failed');
    await expect(page.getByTestId('detail-formula-unreadable')).toHaveCount(0);
  });

  test('feature 308: the readiness says "Evaluation failed" for a row with no conditions', async ({
    page,
  }) => {
    await watchlist(page, 'MYSZ');
    await routeEvaluationFailedRow(page);
    await page.route('**/xstockstrat.analysis.v1.AnalysisService/EvaluateReadiness', (route) =>
      fulfillJson(route, {
        readiness: [
          {
            ...symbolReadiness('MYSZ'),
            conviction: 0,
            passingConditions: 0,
            totalConditions: 0,
            conditions: [],
          },
        ],
      }),
    );
    await openSymbol(page, '/trader/positions/MYSZ?strategy=strat-live-001');
    await expect(page.getByTestId('readiness-evaluation-failed')).toContainText(
      'Evaluation failed for MYSZ',
    );
    await expect(page.getByTestId('readiness-formula-unreadable')).toHaveCount(0);
    await expect(page.getByText('conditions to evaluate')).toHaveCount(0);
  });

  test('feature 308: real conditions are kept although the row is marked evaluation-failed', async ({
    page,
  }) => {
    await watchlist(page, 'MYSZ');
    await routeEvaluationFailedRow(page);
    await page.route('**/xstockstrat.analysis.v1.AnalysisService/EvaluateReadiness', (route) =>
      fulfillJson(route, { readiness: [symbolReadiness('MYSZ')] }),
    );
    await openSymbol(page, '/trader/positions/MYSZ?strategy=strat-live-001');
    await expect(readinessCard(page).getByText('2/3 conditions')).toBeVisible();
    await expect(page.getByTestId('readiness-evaluation-failed')).toHaveCount(0);
    await expect(page.getByTestId('readiness-formula-unreadable')).toHaveCount(0);
  });
});
