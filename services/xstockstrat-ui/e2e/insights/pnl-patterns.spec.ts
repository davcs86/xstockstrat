import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_LIVE } from '../fixtures';
import { PNL_PATTERNS_RSI_14 } from '../fixtures/pnlPatterns';

const ACCOUNTS = '**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts';
const routeAccounts = (page: Page, accounts: object[]) =>
  page.route(ACCOUNTS, (route) =>
    route.fulfill({ contentType: 'application/json', body: JSON.stringify({ accounts }) }),
  );

/** One choice of the page's Paper / Live control. */
const mode = (page: Page, name: 'Paper' | 'Live') =>
  page.getByRole('group', { name: 'Trading mode' }).getByRole('radio', { name, exact: true });

/**
 * P&L Patterns view (feature 042, AC-4) — the ranked positive/negative attribution factor cards
 * render from the QueryPnLPatterns fixture (PNL_PATTERNS_AAPL, served by the mock backend). Distinct
 * fixture values prove the UI reads the right fields.
 */
test.describe('P&L Patterns (insights)', () => {
  test('renders ranked positive and negative factor cards', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/insights/pnl-patterns');

    await expect(page.getByTestId('pnl-patterns-page')).toBeVisible({ timeout: 8000 });
    await expect(page.getByRole('heading', { name: 'P&L Patterns' })).toBeVisible();

    // Positive column: the RSI 20–32 indicator (+142.50) and the unusual_whales signal (+61.25).
    const positive = page.getByTestId('pnl-positive');
    await expect(positive.getByText('RSI').first()).toBeVisible({ timeout: 5000 });
    await expect(positive.getByText('unusual_whales')).toBeVisible();
    await expect(positive.getByText('+142.50')).toBeVisible();
    await expect(positive.getByText('20.00 – 32.00 · 7 samples')).toBeVisible();

    // Negative column: the RSI 68–79 indicator (-97.40).
    const negative = page.getByTestId('pnl-negative');
    await expect(negative.getByText('-97.40')).toBeVisible();
    await expect(negative.getByText('68.00 – 79.00 · 8 samples')).toBeVisible();

    // FR-5 snapshot timeline placeholder present.
    await expect(page.getByTestId('pnl-timeline-placeholder')).toBeVisible();
  });

  test('the symbol is upper-cased as typed and read again from the service', async ({ page }) => {
    const asked: string[] = [];
    page.on('request', (request) => {
      if (request.url().endsWith('/QueryPnLPatterns')) asked.push(request.postDataJSON().symbol);
    });
    await addAuthCookie(page);
    await page.goto('/insights/pnl-patterns');
    await expect(page.getByTestId('pnl-positive').getByText('RSI').first()).toBeVisible();
    await page.getByLabel('Symbol').fill('msft');
    await expect(page.getByLabel('Symbol')).toHaveValue('MSFT');
    await expect.poll(() => asked.includes('MSFT')).toBe(true);
  });

  test('@AC-97 the factors are those of the chosen mode only', async ({ page }) => {
    await addAuthCookie(page);
    await routeAccounts(page, [BROKER_ACCOUNT_LIVE, BROKER_ACCOUNT_ALPACA]);
    const modes: string[] = [];
    await page.route('**/xstockstrat.analysis.v1.AnalysisService/QueryPnLPatterns', (route) => {
      const { tradingMode } = route.request().postDataJSON();
      modes.push(tradingMode);
      const body = PNL_PATTERNS_RSI_14[tradingMode === 'TRADING_MODE_LIVE' ? 'live' : 'paper'];
      return route.fulfill({ contentType: 'application/json', body: JSON.stringify(body) });
    });
    await page.goto('/insights/pnl-patterns');
    const positive = page.getByTestId('pnl-positive');
    const negative = page.getByTestId('pnl-negative');
    await expect(mode(page, 'Live')).toBeChecked();
    await expect(positive.getByText('+100.00')).toBeVisible();
    await expect(negative.getByText('No negative factors yet.')).toBeVisible();

    await mode(page, 'Paper').click();
    await expect(negative.getByText('-300.00')).toBeVisible();
    await expect(positive.getByText('No positive factors yet.')).toBeVisible();
    expect(new Set(modes)).toEqual(new Set(['TRADING_MODE_LIVE', 'TRADING_MODE_PAPER']));
  });

  for (const list of ['loading', 'failed'] as const) {
    test(`@AC-95 with the accounts ${list} no mode is chosen and nothing is read until one is`, async ({
      page,
    }) => {
      const reads: unknown[] = [];
      page.on('request', (request) => {
        if (request.url().endsWith('/QueryPnLPatterns')) reads.push(request.postDataJSON());
      });
      await page.route(ACCOUNTS, (route) =>
        list === 'failed' ? route.fulfill({ status: 500 }) : new Promise<void>(() => {}),
      );
      await addAuthCookie(page);
      const asked = page.waitForRequest(ACCOUNTS);
      await page.goto('/insights/pnl-patterns');
      await asked;
      await expect(page.getByText('Choose Paper or Live')).toBeVisible();
      await expect(mode(page, 'Paper')).not.toBeChecked();
      await expect(mode(page, 'Live')).not.toBeChecked();
      expect(reads).toEqual([]);
      await mode(page, 'Paper').click();
      await expect(page.getByTestId('pnl-positive').getByText('RSI').first()).toBeVisible();
      await expect(page.getByText('Choose Paper or Live')).toHaveCount(0);
    });
  }

  test('a failed read is said on the page', async ({ page }) => {
    await page.route('**/xstockstrat.analysis.v1.AnalysisService/QueryPnLPatterns', (route) =>
      route.fulfill({
        status: 500,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'internal', message: 'boom' }),
      }),
    );
    await addAuthCookie(page);
    await page.goto('/insights/pnl-patterns');
    await expect(page.getByTestId('pnl-patterns-error')).toContainText(
      'Failed to load P&L patterns.',
      { timeout: 15000 },
    );
  });
});
