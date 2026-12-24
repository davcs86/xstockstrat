import { expect, type Page, type Route } from '@playwright/test';
import { test } from '../helpers/test';
import { readFileSync } from 'node:fs';
import { addAuthCookie } from '../helpers/auth';
import {
  DE_ASSETS_WIRE,
  DE_BARS_AAPL_PAGE1,
  DE_BARS_AAPL_PAGE2,
  DE_BARS_EMPTY,
  DE_HIST_AAPL_PAGE1,
  DE_HIST_AAPL_PAGE2,
  DE_HIST_BABA_PAGE1,
  DE_SNAPSHOT_AAPL,
  DE_SNAPSHOT_BABA,
} from '../fixtures/historicalFundamentals';

/**
 * E2E for the Data Explorer (feature 204). The marketdata reads are stubbed at the browser level via
 * `page.route()` (like backfills/formulas specs) so pagination, empty results, and the missing-metric
 * case are deterministic. Timestamps in the fulfilled bodies are RFC3339 strings — the Connect-JSON
 * wire shape the browser client parses back to `{seconds,nanos}` (see backtest-coverage.spec.ts).
 * The page opens on the first listed asset (AAPL), so most cases never touch the symbol field.
 */

const MarketDataPath = (m: string) => `**/xstockstrat.marketdata.v1.MarketDataService/${m}`;

async function fulfillJson(route: Route, body: unknown) {
  await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) });
}

// Captured page sizes so a test can assert the client's per-page cap (AC-8/AC-20).
type Caps = { bars: number; hist: number };

function reqPage(route: Route): { pageSize: number; pageToken: string } {
  const body = route.request().postDataJSON() as {
    page?: { pageSize?: number; pageToken?: string };
  } | null;
  return { pageSize: body?.page?.pageSize ?? 0, pageToken: body?.page?.pageToken ?? '' };
}

async function setupRoutes(page: Page, caps: Caps) {
  await page.route(MarketDataPath('ListAssets'), (route) => fulfillJson(route, DE_ASSETS_WIRE));
  await page.route(MarketDataPath('GetBars'), (route) => {
    const { pageSize, pageToken } = reqPage(route);
    caps.bars = Math.max(caps.bars, pageSize);
    return fulfillJson(route, pageToken ? DE_BARS_AAPL_PAGE2 : DE_BARS_AAPL_PAGE1);
  });
  await page.route(MarketDataPath('GetFundamentals'), (route) =>
    fulfillJson(route, DE_SNAPSHOT_AAPL),
  );
  await page.route(MarketDataPath('GetHistoricalFundamentals'), (route) => {
    const { pageSize, pageToken } = reqPage(route);
    caps.hist = Math.max(caps.hist, pageSize);
    return fulfillJson(route, pageToken ? DE_HIST_AAPL_PAGE2 : DE_HIST_AAPL_PAGE1);
  });
}

async function openFundamentals(page: Page) {
  await expect(page.getByTestId('data-explorer-page')).toBeVisible({ timeout: 20000 });
  await page.getByRole('tab', { name: 'Fundamentals' }).click();
}

test.describe('Data Explorer — OHLCV tab', () => {
  test('AC-1/AC-8/AC-11/AC-16: table, chart, pagination, last-refresh, CSV', async ({ page }) => {
    await addAuthCookie(page);
    const caps: Caps = { bars: 0, hist: 0 };
    await setupRoutes(page, caps);
    await page.goto('/insights/data-explorer');

    const table = page.getByTestId('de-bars-table');
    await expect(table).toBeVisible({ timeout: 20000 });
    // AC-1: OHLCV columns + a bar value + a chart.
    for (const h of ['Time', 'Open', 'High', 'Low', 'Close', 'Volume']) {
      await expect(table.getByText(h, { exact: true })).toBeVisible();
    }
    await expect(table).toContainText('2024-01-03');
    await expect(table).toContainText('188.1');
    const chart = page.getByTestId('de-bars-chart');
    await expect(chart.getByRole('img', { name: 'Daily close of AAPL' })).toBeVisible();
    await expect(chart.locator('canvas').first()).toBeVisible();

    // AC-11: last-refreshed reflects the newest bar time in the page.
    await expect(page.getByTestId('de-bars-refreshed')).toContainText('2024-01-03');

    // AC-16: with a selected date range, the CSV download is named
    // <symbol>_<timeframe>_<start>_<end>.csv and carries the OHLCV header + a bar row.
    await page.locator('#de-start').fill('2025-01-01');
    await page.locator('#de-end').fill('2025-01-31');
    await expect(table).toContainText('2024-01-03'); // re-query settled
    const [download] = await Promise.all([
      page.waitForEvent('download'),
      page.getByTestId('de-bars-csv').click(),
    ]);
    expect(download.suggestedFilename()).toBe('AAPL_1Day_2025-01-01_2025-01-31.csv');
    const csv = readFileSync(await download.path(), 'utf8');
    expect(csv.split('\n')[0]).toBe('time,open,high,low,close,volume');
    expect(csv).toContain('188.1');

    // AC-8: Load More fetches the next page (≤ 500 bars requested per page).
    await expect(table).not.toContainText('2024-01-04');
    await page.getByTestId('de-bars-loadmore').click();
    await expect(table).toContainText('2024-01-04');
    expect(caps.bars).toBeGreaterThan(0);
    expect(caps.bars).toBeLessThanOrEqual(500);
  });

  test('AC-2: empty OHLCV result shows the empty state', async ({ page }) => {
    await addAuthCookie(page);
    const caps: Caps = { bars: 0, hist: 0 };
    await setupRoutes(page, caps);
    // Override GetBars to an empty page (last-registered route wins).
    await page.route(MarketDataPath('GetBars'), (route) => fulfillJson(route, DE_BARS_EMPTY));
    await page.goto('/insights/data-explorer');

    await expect(page.getByText('No OHLCV data found for the selected criteria')).toBeVisible({
      timeout: 20000,
    });
    await expect(page.getByTestId('de-bars-table')).toHaveCount(0);
  });
});

test.describe('Data Explorer — Fundamentals tab', () => {
  test('AC-3/AC-12: snapshot card, last-refresh from as_of, snapshot CSV', async ({ page }) => {
    await addAuthCookie(page);
    const caps: Caps = { bars: 0, hist: 0 };
    await setupRoutes(page, caps);
    await page.goto('/insights/data-explorer');
    await openFundamentals(page);

    // AC-3: snapshot metrics.
    const snap = page.getByTestId('de-fund-snapshot');
    await expect(snap).toBeVisible({ timeout: 20000 });
    await expect(snap).toContainText('P/E');
    await expect(snap).toContainText('31.4');
    await expect(snap).toContainText('Market Cap');

    // AC-12: last-refreshed from as_of (2024-05-01).
    await expect(page.getByTestId('de-fund-refreshed')).toContainText('2024-05-01');

    // Snapshot CSV export (a convenience beyond AC-17's historical export).
    const [download] = await Promise.all([
      page.waitForEvent('download'),
      page.getByTestId('de-fund-csv').click(),
    ]);
    expect(download.suggestedFilename()).toBe('AAPL_fundamentals_snapshot.csv');
    const csv = readFileSync(await download.path(), 'utf8');
    expect(csv.split('\n')[0]).toContain('symbol,as_of');
  });

  test('AC-4/AC-15/AC-17/AC-20/AC-22: historical table, chart, CSV, pagination, missing metric', async ({
    page,
  }) => {
    await addAuthCookie(page);
    const caps: Caps = { bars: 0, hist: 0 };
    await setupRoutes(page, caps);
    await page.goto('/insights/data-explorer');
    await openFundamentals(page);
    await page.getByRole('tab', { name: 'Historical' }).click();

    const table = page.getByTestId('de-hist-table');
    // AC-4: rows for multiple periods.
    await expect(table).toBeVisible({ timeout: 20000 });
    await expect(table).toContainText('Q1-2024');
    await expect(table).toContainText('Q2-2024');

    // AC-15: the chart's data is there; one period with a P/E is no line yet (Q1-2024 has none).
    const chart = page.getByTestId('de-hist-chart');
    await expect(chart).toContainText('There is not enough data to draw a chart yet.');
    await chart.getByText('Chart data', { exact: true }).click();
    const chartData = chart.getByRole('region', { name: /^Chart data: P\/E of AAPL/ });
    await expect(chartData.getByRole('row', { name: /Q2-2024/ })).toContainText('30.2');
    await expect(chartData.getByRole('row', { name: /Q1-2024/ })).toContainText('—');

    // AC-22: the Q1-2024 period is missing pe_ratio → its cell renders `—`.
    const q1Row = table.locator('tr', { hasText: 'Q1-2024' });
    await expect(q1Row).toContainText('—');
    // The full-data Q2-2024 row shows its P/E value, not a dash-for-everything artifact.
    await expect(table.locator('tr', { hasText: 'Q2-2024' })).toContainText('30.2');

    // AC-20: Load More fetches the next page (≤ 50 periods requested per page).
    await expect(table).not.toContainText('FY2023');
    await page.getByTestId('de-hist-loadmore').click();
    await expect(table).toContainText('FY2023');
    // With a second period that has a P/E the line is drawn.
    await expect(chart.getByRole('img', { name: /^P\/E of AAPL/ })).toBeVisible();
    expect(caps.hist).toBeGreaterThan(0);
    expect(caps.hist).toBeLessThanOrEqual(50);

    // AC-17: the historical fundamentals CSV is named <symbol>_fundamentals_<periodType>.csv and
    // carries the expected columns. Selecting a period type re-queries (back to page 1).
    await page.getByLabel('Period type').selectOption({ label: 'Quarterly' });
    await expect(table).toContainText('Q1-2024');
    const [download] = await Promise.all([
      page.waitForEvent('download'),
      page.getByTestId('de-hist-csv').click(),
    ]);
    expect(download.suggestedFilename()).toBe('AAPL_fundamentals_quarterly.csv');
    const csv = readFileSync(await download.path(), 'utf8');
    expect(csv.split('\n')[0]).toContain('symbol,fiscal_period,period_type,period_end,filed_date');
  });
});

test.describe('Data Explorer — enriched metrics + currency + source (feature 211 @AC-8)', () => {
  // A CNY-reporting EDGAR filer: the page auto-selects the first listed asset, so ListAssets returns
  // BABA first and the snapshot/historical routes serve the enriched CNY/edgar fixtures.
  async function setupBaba(page: Page) {
    await page.route(MarketDataPath('ListAssets'), (route) =>
      fulfillJson(route, {
        assets: [{ symbol: 'BABA', exchange: 'NYSE', assetClass: 'us_equity' }],
      }),
    );
    await page.route(MarketDataPath('GetFundamentals'), (route) =>
      fulfillJson(route, DE_SNAPSHOT_BABA),
    );
    await page.route(MarketDataPath('GetHistoricalFundamentals'), (route) =>
      fulfillJson(route, DE_HIST_BABA_PAGE1),
    );
  }

  test('@AC-8: historical D/E, P/B, div-yield populated; currency + source per period; CSV carries them', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await setupBaba(page);
    await page.goto('/insights/data-explorer');
    await openFundamentals(page);

    // Snapshot provenance: reporting currency + source render.
    await expect(page.getByTestId('de-fund-currency')).toHaveText('CNY', { timeout: 20000 });
    await expect(page.getByTestId('de-fund-source')).toHaveText('edgar');
    // Absolute USD fields carry the "USD" hint in a non-USD (CNY) row.
    await expect(page.getByTestId('de-fund-snapshot')).toContainText('USD');

    await page.getByRole('tab', { name: 'Historical' }).click();
    const table = page.getByTestId('de-hist-table');
    await expect(table).toBeVisible({ timeout: 20000 });

    // FY2026 carries the enriched metrics (not "—") + its provenance.
    const fy = table.locator('tr', { hasText: 'FY2026' });
    await expect(fy).toContainText('CNY'); // reporting currency column (@AC-8)
    await expect(fy).toContainText('edgar'); // source column (@AC-8)
    await expect(fy).toContainText('2.1'); // pb_ratio populated
    await expect(fy).toContainText('0.05'); // debt_to_equity populated (financial-debt convention)

    // AC-22 preserved: Q3-2026 omits roe → "—", but its populated P/B still renders (not all-dashed).
    const q3 = table.locator('tr', { hasText: 'Q3-2026' });
    await expect(q3).toContainText('—');
    await expect(q3).toContainText('2.05');

    // CSV export includes the currency + source columns and the CNY/edgar values (@AC-8, EXTENDS AC-17).
    const [download] = await Promise.all([
      page.waitForEvent('download'),
      page.getByTestId('de-hist-csv').click(),
    ]);
    const csv = readFileSync(await download.path(), 'utf8');
    expect(csv.split('\n')[0]).toContain('filed_date,currency,source');
    expect(csv).toContain('CNY');
    expect(csv).toContain('edgar');
  });
});

test.describe('Data Explorer — symbol field', () => {
  test('suggests the listed symbols and looks up only a listed one', async ({ page }) => {
    await addAuthCookie(page);
    const caps: Caps = { bars: 0, hist: 0 };
    await setupRoutes(page, caps);
    const asked: string[] = [];
    page.on('request', (request) => {
      if (request.url().endsWith('/GetBars')) asked.push(request.postDataJSON().symbol);
    });
    await page.goto('/insights/data-explorer');
    const field = page.locator('#de-symbol');
    await expect(field).toHaveValue('AAPL');
    // The list offers what matches the text: the one symbol shown, and every symbol for none.
    await expect(page.locator('datalist option')).toHaveCount(1);
    await field.fill('');
    await expect(page.locator('datalist option')).toHaveCount(DE_ASSETS_WIRE.assets.length);
    const other = DE_ASSETS_WIRE.assets[1].symbol;
    await field.fill(other.slice(0, 2).toLowerCase());
    await field.fill(other.toLowerCase());
    await expect.poll(() => asked.at(-1)).toBe(other);
    // Half a symbol was never asked for.
    expect(asked.every((symbol) => symbol === 'AAPL' || symbol === other)).toBe(true);
  });
});

test.describe('Data Explorer — navigation (AC-10)', () => {
  test('reachable from the navigation', async ({ page }) => {
    await addAuthCookie(page);
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/insights/strategies');
    const link = page.getByRole('link', { name: 'Data Explorer' }).first();
    await expect(link).toBeVisible();
    await link.click();
    await expect(page).toHaveURL(/\/insights\/data-explorer/);
    await expect(page.getByRole('heading', { level: 1, name: 'Data Explorer' })).toBeVisible();
    await expect(link).toHaveAttribute('aria-current', 'page');
  });
});
