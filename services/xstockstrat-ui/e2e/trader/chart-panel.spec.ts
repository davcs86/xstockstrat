import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';

/**
 * E2E tests for the MarketDataService BFF paths and ChartPanel component.
 *
 * API tests call the BFF via page.evaluate to avoid the undici Transfer-Encoding
 * quirk. Component tests load the trading dashboard and assert DOM rendering.
 */

test.describe('Connect BFF — MarketDataService/GetBars data contract', () => {
  test('returns bars array with required OHLCV fields', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/auth/login');

    const result = await page.evaluate(async () => {
      const res = await fetch('/trader/api/xstockstrat.marketdata.v1.MarketDataService/GetBars', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({
          symbol: 'AAPL',
          timeframe: '1Day',
          timeframeEnum: 'TIMEFRAME_1DAY',
          limit: 100,
        }),
      });
      return { status: res.status, body: (await res.json()) as Record<string, unknown> };
    });

    expect(result.status).toBe(200);
    const body = result.body;
    expect(body).toHaveProperty('bars');
    expect(Array.isArray(body.bars)).toBe(true);
    expect((body.bars as unknown[]).length).toBeGreaterThan(0);

    const bar = (body.bars as Record<string, unknown>[])[0];
    expect(bar).toHaveProperty('symbol');
    expect(bar).toHaveProperty('open');
    expect(bar).toHaveProperty('high');
    expect(bar).toHaveProperty('low');
    expect(bar).toHaveProperty('close');
    // BigInt fields serialize as string in protobuf-es JSON
    expect(typeof bar.volume).toBe('string');
  });

  test('returns auth error when not authenticated', async ({ page }) => {
    // No auth cookie — middleware redirects to login page (HTML) or BFF returns Connect error.
    // Either way the response body must not contain bar data.
    await page.goto('/auth/login');
    const result = await page.evaluate(async () => {
      const res = await fetch('/trader/api/xstockstrat.marketdata.v1.MarketDataService/GetBars', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({
          symbol: 'AAPL',
          timeframe: '1Day',
          timeframeEnum: 'TIMEFRAME_1DAY',
          limit: 100,
        }),
      });
      const text = await res.text();
      return { hasValidData: text.includes('"bars"') };
    });
    expect(result.hasValidData).toBe(false);
  });
});

test.describe('Connect BFF — MarketDataService/ListAssets data contract', () => {
  test('returns assets array for the symbol selector', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/auth/login');

    const result = await page.evaluate(async () => {
      const res = await fetch(
        '/trader/api/xstockstrat.marketdata.v1.MarketDataService/ListAssets',
        {
          method: 'POST',
          headers: { 'content-type': 'application/json' },
          body: '{}',
        },
      );
      return { status: res.status, body: (await res.json()) as Record<string, unknown> };
    });

    expect(result.status).toBe(200);
    const assets = result.body.assets as Array<{
      symbol: string;
      exchange: string;
      assetClass: string;
    }>;
    expect(Array.isArray(assets)).toBe(true);
    expect(assets.length).toBeGreaterThan(0);
    for (const asset of assets) {
      expect(typeof asset.symbol).toBe('string');
      expect(asset.symbol.length).toBeGreaterThan(0);
    }
    expect(assets.map((a) => a.symbol)).toContain('AAPL');
  });

  test('returns auth error when not authenticated', async ({ page }) => {
    await page.goto('/auth/login');
    const result = await page.evaluate(async () => {
      const res = await fetch(
        '/trader/api/xstockstrat.marketdata.v1.MarketDataService/ListAssets',
        {
          method: 'POST',
          headers: { 'content-type': 'application/json' },
          body: '{}',
        },
      );
      const text = await res.text();
      return { hasValidData: text.includes('"assets"') };
    });
    expect(result.hasValidData).toBe(false);
  });
});

test.describe('Chart panel — trading dashboard', () => {
  const GET_BARS = '**/xstockstrat.marketdata.v1.MarketDataService/GetBars';
  const plot = (page: Page) =>
    page.getByTestId('chart-container').locator('[data-slot=chart-plot]');

  test.beforeEach(async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/trader');
  });

  test('renders the Chart card on the dashboard, with no timeframe selector', async ({ page }) => {
    // Only 1d is supported platform-wide (feature 143): there is no timeframe choice at all.
    await expect(page.getByRole('heading', { name: 'Chart', exact: true })).toBeVisible();
    await expect(page.getByRole('tab')).toHaveCount(0);
  });

  test('offers 50, 100 and 200 bars, 100 by default', async ({ page }) => {
    const bars = page.getByLabel('Bars');
    await expect(bars).toHaveValue('100');
    await expect(bars.getByRole('option')).toHaveText(['50 bars', '100 bars', '200 bars']);
  });

  test('draws the candles of the first listed symbol, with their data in a table', async ({
    page,
  }) => {
    await expect(page.getByLabel('Chart symbol')).toHaveValue('AAPL');
    await expect(plot(page)).toHaveAttribute('data-state', 'ready');
    await expect(page.getByRole('img', { name: 'AAPL daily candles' })).toBeVisible();
    const chart = page.getByTestId('chart-container');
    await expect(chart.getByText(/AAPL: \d+ daily bars, the last closing at/)).toBeVisible();
    await chart.getByText('Chart data').click();
    await expect(
      chart.getByRole('region', { name: 'Chart data: AAPL daily candles' }),
    ).toContainText('AAPL close');
  });

  test('a listed symbol typed in the symbol field becomes the chart’s symbol', async ({ page }) => {
    const seen: string[] = [];
    page.on('request', (request) => {
      if (request.url().endsWith('/GetBars')) seen.push(request.postDataJSON().symbol);
    });
    await expect(plot(page)).toHaveAttribute('data-state', 'ready');
    await page.getByLabel('Chart symbol').fill('msft');
    await expect.poll(() => seen).toContain('MSFT');
    await expect(page.getByRole('img', { name: 'MSFT daily candles' })).toBeVisible();
    // What is not a listed symbol changes nothing.
    await page.getByLabel('Chart symbol').fill('ZZ');
    await expect(page.getByRole('img', { name: 'MSFT daily candles' })).toBeVisible();
    expect(seen).not.toContain('ZZ');
  });

  test('sends timeframeEnum on the outbound GetBars request (AC-8)', async ({ page }) => {
    // 'TIMEFRAME_1DAY' is written out here, never read from TIMEFRAME_ENUM, so this cannot assert the
    // map against itself (feature 080 AC-8).
    const bodies: Record<string, unknown>[] = [];
    page.on('request', (request) => {
      if (request.url().endsWith('/GetBars')) bodies.push(request.postDataJSON());
    });
    await expect(plot(page)).toHaveAttribute('data-state', 'ready');
    await page.getByLabel('Bars').selectOption('200');
    await expect
      .poll(() => bodies.find((body) => (body.page as { pageSize?: number })?.pageSize === 200))
      .toMatchObject({ symbol: 'AAPL', timeframeEnum: 'TIMEFRAME_1DAY' });
  });

  test('a failed read says why in the card', async ({ page }) => {
    await page.route(GET_BARS, (route) =>
      route.fulfill({
        status: 503,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'unavailable', message: 'bars unavailable' }),
      }),
    );
    await expect(page.getByLabel('Chart symbol')).toHaveValue('AAPL');
    await page.getByLabel('Bars').selectOption('50');
    await expect(page.getByTestId('chart-container').getByRole('alert')).toContainText(
      'bars unavailable',
    );
  });
});

test('Chart panel: with no symbol list the card says so', async ({ page }) => {
  await addAuthCookie(page);
  await page.route('**/xstockstrat.marketdata.v1.MarketDataService/ListAssets', (route) =>
    route.fulfill({
      status: 503,
      contentType: 'application/json',
      body: JSON.stringify({ code: 'unavailable', message: 'assets down' }),
    }),
  );
  await page.goto('/trader');
  await expect(page.getByTestId('chart-container').getByRole('alert')).toHaveText(
    'Symbol list unavailable',
    { timeout: 15000 },
  );
  await expect(page.getByLabel('Chart symbol')).toHaveCount(0);
});

test.describe('Chart panel — daily auto-refresh (feature 140, FR-1)', () => {
  test('reads GetBars again after the daily poll interval, with no reload', async ({ page }) => {
    // The clock is virtual from before the page loads, so the poll's timer is a fake one.
    await page.clock.install();
    await addAuthCookie(page);
    let calls = 0;
    page.on('request', (request) => {
      if (request.url().endsWith('/GetBars')) calls++;
    });
    await page.goto('/trader');
    await expect(page.getByLabel('Chart symbol')).toHaveValue('AAPL');
    await expect.poll(() => calls).toBeGreaterThan(0);
    const before = calls;

    // Past the 5-minute poll interval.
    await page.clock.fastForward('05:10');
    await expect.poll(() => calls, { timeout: 10000 }).toBeGreaterThan(before);
  });
});
